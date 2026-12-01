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

// --- Bundle switch of a project custom field ---

const (
	testSwitchProject  = "0-9"
	testSwitchAttached = "200-1"
	testSwitchField    = "169-0"
	testSwitchOld      = "171-3"
	testSwitchNew      = "171-9"
	testSwitchPath     = "/api/admin/projects/" + testSwitchProject + "/customFields"
)

// newBundleSwitchServer serves one project whose Priority attachment uses
// bundle current (no attachment when current is empty) with the given default
// values, and records every request as "METHOD path body".
func newBundleSwitchServer(t *testing.T, current string, defaults []string) (*Client, *[]string) {
	t.Helper()

	requests := &[]string{}
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*requests = append(*requests, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))

		attached := map[string]any{
			"id": testSwitchAttached, "$type": "EnumProjectCustomField",
			"field":  map[string]string{"id": testSwitchField},
			"bundle": map[string]string{"id": current},
		}
		values := make([]map[string]string, 0, len(defaults))
		for _, d := range defaults {
			values = append(values, map[string]string{"name": d})
		}
		attached["defaultValues"] = values

		switch {
		case r.Method == http.MethodGet && r.URL.Path == testSwitchPath:
			if current == "" {
				encodeJSON(t, w, []any{})
				return
			}
			encodeJSON(t, w, []any{attached})
		case r.Method == http.MethodGet:
			encodeJSON(t, w, attached)
		default:
			encodeJSON(t, w, map[string]string{"id": testSwitchAttached})
		}
	})
	t.Cleanup(server.Close)

	return client, requests
}

func TestProjectCustomFieldBundleSwitchClearsDefaults(t *testing.T) {
	t.Parallel()

	wantClearRequest := "POST " + testSwitchPath + "/" + testSwitchAttached + ` {"defaultValues":[],"$type":"EnumProjectCustomField"}`
	payload := ProjectCustomFieldUpsertPayload{
		Field:  &CustomFieldIDRef{ID: testSwitchField},
		Bundle: &BundleRef{ID: testSwitchNew, Type: "EnumBundle"},
		Type:   "EnumProjectCustomField",
	}

	tests := []struct {
		name      string
		add       bool
		current   string
		defaults  []string
		payload   ProjectCustomFieldUpsertPayload
		wantClear bool
	}{
		{name: "update to another bundle", current: testSwitchOld, defaults: []string{"Normal"}, payload: payload, wantClear: true},
		{name: "update within the same bundle", current: testSwitchNew, defaults: []string{"Normal"}, payload: payload},
		{name: "update without defaults", current: testSwitchOld, payload: payload},
		{name: "update without a bundle", current: testSwitchOld, defaults: []string{"Normal"}, payload: ProjectCustomFieldUpsertPayload{Type: "EnumProjectCustomField"}},
		{name: "add over a template attachment", add: true, current: testSwitchOld, defaults: []string{"Normal"}, payload: payload, wantClear: true},
		{name: "add a field not attached yet", add: true, payload: payload},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, requests := newBundleSwitchServer(t, tc.current, tc.defaults)

			var err error
			if tc.add {
				_, err = client.AddProjectCustomField(context.Background(), testSwitchProject, tc.payload)
			} else {
				_, err = client.UpdateProjectCustomField(context.Background(), testSwitchProject, testSwitchAttached, tc.payload)
			}
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}

			cleared := -1
			for i, req := range *requests {
				if strings.HasPrefix(req, "POST") && strings.Contains(req, `"defaultValues":[]`) {
					cleared = i
				}
			}
			if (cleared >= 0) != tc.wantClear {
				t.Fatalf("defaults cleared = %v, want %v; requests: %q", cleared >= 0, tc.wantClear, *requests)
			}
			if tc.wantClear && ((*requests)[cleared] != wantClearRequest || cleared != len(*requests)-2) {
				t.Fatalf("clear request %q must come just before the switch; requests: %q", (*requests)[cleared], *requests)
			}
		})
	}
}
