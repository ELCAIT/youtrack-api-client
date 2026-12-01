package youtrack

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

const testTemplateProjectID = "0-7"

func TestCreateProjectFromTemplate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		create       func(*Client) (*Project, error)
		helpdesk     bool
		wantTemplate string
	}{
		{
			name: "default project has no template parameter",
			create: func(c *Client) (*Project, error) {
				return c.CreateProject(context.Background(), ProjectCreatePayload{Name: "P", ShortName: "P"})
			},
		},
		{
			name:     "helpdesk template",
			helpdesk: true,
			create: func(c *Client) (*Project, error) {
				return c.CreateProjectFromTemplate(context.Background(), ProjectTemplateHelpdesk, ProjectCreatePayload{Name: "P", ShortName: "P"})
			},
			wantTemplate: ProjectTemplateHelpdesk,
		},
		{
			name: "scrum template",
			create: func(c *Client) (*Project, error) {
				return c.CreateProjectFromTemplate(context.Background(), ProjectTemplateScrum, ProjectCreatePayload{Name: "P", ShortName: "P"})
			},
			wantTemplate: ProjectTemplateScrum,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/"+projectsAPIPath {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				query := r.URL.Query()
				if got := query.Get(projectTemplateQueryParam); got != tc.wantTemplate {
					t.Errorf("template = %q, want %q", got, tc.wantTemplate)
				}
				if !strings.Contains(query.Get("fields"), "plugins(helpDeskSettings(enabled))") {
					t.Errorf("fields do not request the helpdesk setting: %s", query.Get("fields"))
				}
				// The template is a query parameter, never part of the body,
				// where "template" means a template project.
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "template") {
					t.Errorf("body mentions template: %s", body)
				}
				encodeJSON(t, w, map[string]any{
					"id":      testTemplateProjectID,
					"plugins": map[string]any{"helpDeskSettings": map[string]any{"enabled": tc.helpdesk}},
				})
			})
			defer server.Close()

			project, err := tc.create(client)
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if project.IsHelpdesk() != tc.helpdesk {
				t.Fatalf("IsHelpdesk() = %v, want %v", project.IsHelpdesk(), tc.helpdesk)
			}
		})
	}
}

func TestCreateProjectFromUnknownTemplate(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer server.Close()

	_, err := client.CreateProjectFromTemplate(context.Background(), "bogus", ProjectCreatePayload{Name: "P", ShortName: "P"})
	if !IsNotFoundError(err) {
		t.Fatalf("error = %v, want a not found error", err)
	}
}

func TestProjectIsHelpdesk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		project *Project
		want    bool
	}{
		{name: "nil project"},
		{name: "no plugins", project: &Project{}},
		{name: "no helpdesk settings", project: &Project{Plugins: &ProjectPlugins{}}},
		{name: "standard project", project: &Project{Plugins: &ProjectPlugins{HelpDeskSettings: &ProjectHelpDeskSettings{}}}},
		{name: "helpdesk project", project: &Project{Plugins: &ProjectPlugins{HelpDeskSettings: &ProjectHelpDeskSettings{Enabled: true}}}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.project.IsHelpdesk(); got != tc.want {
				t.Fatalf("IsHelpdesk() = %v, want %v", got, tc.want)
			}
		})
	}
}
