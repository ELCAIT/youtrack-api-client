package youtrack

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	helpdeskTestProject = "0-32"
	helpdeskTestGroup   = "4-12"
	helpdeskTestBase    = "/api/admin/projects/" + helpdeskTestProject + "/plugins/helpDeskSettings/"
)

// helpdeskRequest is one request a helpdesk test server received.
type helpdeskRequest struct {
	method string
	path   string
	query  string
	body   string
}

// newHelpdeskTestClient records every request and answers it with status (200
// when 0) and, for a 2xx GET, with response.
func newHelpdeskTestClient(t *testing.T, status int, response any) (*Client, *[]helpdeskRequest) {
	t.Helper()

	requests := &[]helpdeskRequest{}
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*requests = append(*requests, helpdeskRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body)})

		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if r.Method == http.MethodGet {
			encodeJSON(t, w, response)
			return
		}
		encodeJSON(t, w, HelpdeskGroup{ID: helpdeskTestGroup})
	})
	t.Cleanup(server.Close)

	return client, requests
}

func TestListHelpdeskGroups(t *testing.T) {
	t.Parallel()

	groups := []HelpdeskGroup{{ID: helpdeskTestGroup, Name: "Customer – Client A", RingID: "22c600f0-a829-45ee-941e-411236e364cf"}}

	tests := []struct {
		name     string
		list     func(*Client, context.Context, string) ([]HelpdeskGroup, error)
		wantPath string
	}{
		{name: "customer groups", list: (*Client).ListHelpdeskCustomerGroups, wantPath: helpdeskTestBase + "allowedCcGroups"},
		{name: "auto-shared groups", list: (*Client).ListHelpdeskAutoSharedGroups, wantPath: helpdeskTestBase + "autoCCedGroups"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, requests := newHelpdeskTestClient(t, 0, groups)

			got, err := tc.list(client, context.Background(), helpdeskTestProject)
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if !reflect.DeepEqual(got, groups) {
				t.Fatalf("groups = %+v, want %+v", got, groups)
			}

			req := (*requests)[0]
			if len(*requests) != 1 || req.method != http.MethodGet || req.path != tc.wantPath {
				t.Fatalf("requests = %+v, want one GET %s", *requests, tc.wantPath)
			}
			// The whole list is needed, not the server's default first page.
			if !strings.Contains(req.query, "%24top=-1") || !strings.Contains(req.query, "fields=id%2Cname%2CringId") {
				t.Fatalf("query = %q, want $top=-1 and the group fields", req.query)
			}
		})
	}
}

func TestListHelpdeskGroupsErrors(t *testing.T) {
	t.Parallel()

	t.Run("empty project id", func(t *testing.T) {
		t.Parallel()

		client, requests := newHelpdeskTestClient(t, 0, nil)
		if _, err := client.ListHelpdeskCustomerGroups(context.Background(), " "); err == nil {
			t.Fatal(errExpectedError)
		}
		if len(*requests) != 0 {
			t.Fatalf("requests = %+v, want none", *requests)
		}
	})

	t.Run("server error", func(t *testing.T) {
		t.Parallel()

		client, _ := newHelpdeskTestClient(t, http.StatusInternalServerError, nil)
		if _, err := client.ListHelpdeskAutoSharedGroups(context.Background(), helpdeskTestProject); err == nil {
			t.Fatal(errExpectedError)
		}
	})
}

func TestAddHelpdeskGroups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		add      func(*Client, context.Context, string, string) error
		status   int
		wantPath string
		wantErr  bool
	}{
		{name: "add customer group", add: (*Client).AddHelpdeskCustomerGroup, wantPath: helpdeskTestBase + "allowedCcGroups"},
		{name: "enable auto-share", add: (*Client).EnableHelpdeskAutoShare, wantPath: helpdeskTestBase + "autoCCedGroups"},
		// YouTrack answers a standard group in the catalog, or an auto-share of a
		// group outside it, with 400.
		{name: "rejected group", add: (*Client).AddHelpdeskCustomerGroup, status: http.StatusBadRequest, wantPath: helpdeskTestBase + "allowedCcGroups", wantErr: true},
		// A project that is not a helpdesk project answers with 403.
		{name: "not a helpdesk project", add: (*Client).EnableHelpdeskAutoShare, status: http.StatusForbidden, wantPath: helpdeskTestBase + "autoCCedGroups", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, requests := newHelpdeskTestClient(t, tc.status, nil)

			err := tc.add(client, context.Background(), helpdeskTestProject, helpdeskTestGroup)
			if tc.wantErr != (err != nil) {
				t.Fatalf("error = %v, want error: %v", err, tc.wantErr)
			}

			req := (*requests)[0]
			if len(*requests) != 1 || req.method != http.MethodPost || req.path != tc.wantPath {
				t.Fatalf("requests = %+v, want one POST %s", *requests, tc.wantPath)
			}
			if req.body != `{"id":"`+helpdeskTestGroup+`"}` {
				t.Fatalf("body = %s, want the group id only", req.body)
			}
		})
	}
}

func TestRemoveHelpdeskGroups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		remove   func(*Client, context.Context, string, string) error
		status   int
		wantPath string
		wantErr  bool
	}{
		{name: "remove customer group", remove: (*Client).RemoveHelpdeskCustomerGroup, wantPath: helpdeskTestBase + "allowedCcGroups/" + helpdeskTestGroup},
		{name: "disable auto-share", remove: (*Client).DisableHelpdeskAutoShare, wantPath: helpdeskTestBase + "autoCCedGroups/" + helpdeskTestGroup},
		{name: "absent group is ignored", remove: (*Client).RemoveHelpdeskCustomerGroup, status: http.StatusNotFound, wantPath: helpdeskTestBase + "allowedCcGroups/" + helpdeskTestGroup},
		{name: "server error is returned", remove: (*Client).DisableHelpdeskAutoShare, status: http.StatusForbidden, wantPath: helpdeskTestBase + "autoCCedGroups/" + helpdeskTestGroup, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, requests := newHelpdeskTestClient(t, tc.status, nil)

			err := tc.remove(client, context.Background(), helpdeskTestProject, helpdeskTestGroup)
			if tc.wantErr != (err != nil) {
				t.Fatalf("error = %v, want error: %v", err, tc.wantErr)
			}
			if len(*requests) != 1 || (*requests)[0].method != http.MethodDelete || (*requests)[0].path != tc.wantPath {
				t.Fatalf("requests = %+v, want one DELETE %s", *requests, tc.wantPath)
			}
		})
	}
}

func TestHelpdeskGroupsRequireIDs(t *testing.T) {
	t.Parallel()

	calls := map[string]func(*Client) error{
		"add without project":    func(c *Client) error { return c.AddHelpdeskCustomerGroup(context.Background(), "", helpdeskTestGroup) },
		"add without group":      func(c *Client) error { return c.EnableHelpdeskAutoShare(context.Background(), helpdeskTestProject, "") },
		"remove without project": func(c *Client) error { return c.DisableHelpdeskAutoShare(context.Background(), "", helpdeskTestGroup) },
		"remove without group": func(c *Client) error {
			return c.RemoveHelpdeskCustomerGroup(context.Background(), helpdeskTestProject, " ")
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, requests := newHelpdeskTestClient(t, 0, nil)
			if err := call(client); err == nil {
				t.Fatal(errExpectedError)
			}
			if len(*requests) != 0 {
				t.Fatalf("requests = %+v, want none", *requests)
			}
		})
	}
}
