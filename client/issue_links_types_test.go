package youtrack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"testing"
)

const (
	testIssueLinkTypeIDClient             = "80-1"
	testIssueLinkTypeNameClient           = "Depend"
	testIssueLinkTypeSourceToTargetClient = "is required for"
	testIssueLinkTypeTargetToSourceClient = "depends on"
	testCaseServerFailure                 = "returns error on server failure"
)

func TestGetAllIssueLinkTypes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		handler http.HandlerFunc
		wantLen int
		wantErr bool
	}{
		{
			name: "returns issue link type list",
			handler: func(w http.ResponseWriter, r *http.Request) {
				encodeJSON(t, w, []IssueLinkType{{ID: testIssueLinkTypeIDClient, Name: testIssueLinkTypeNameClient}})
			},
			wantLen: 1,
		},
		{
			name: "returns error on invalid JSON",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(testInvalidJSON))
			},
			wantErr: true,
		},
		{
			name: "returns error on server error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, tc.handler)
			defer server.Close()

			got, err := client.GetAllIssueLinkTypes(context.Background())
			if checkErr(t, err, tc.wantErr) {
				return
			}
			if len(got) != tc.wantLen {
				t.Fatalf("got %d issue link types, want %d", len(got), tc.wantLen)
			}
		})
	}
}

func TestGetIssueLinkTypeByID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		handler http.HandlerFunc
		wantID  string
		wantErr bool
	}{
		{
			name: "returns issue link type by id",
			handler: func(w http.ResponseWriter, r *http.Request) {
				encodeJSON(t, w, IssueLinkType{ID: testIssueLinkTypeIDClient, Name: testIssueLinkTypeNameClient})
			},
			wantID: testIssueLinkTypeIDClient,
		},
		{
			name: "returns error on not found",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, tc.handler)
			defer server.Close()

			got, err := client.GetIssueLinkTypeByID(context.Background(), testIssueLinkTypeIDClient)
			if checkErr(t, err, tc.wantErr) {
				return
			}
			if got.ID != tc.wantID {
				t.Fatalf(fmtUnexpectedID, got.ID, tc.wantID)
			}
		})
	}
}

func TestCreateIssueLinkType(t *testing.T) {
	t.Parallel()

	created := IssueLinkType{ID: testIssueLinkTypeIDClient, Name: testIssueLinkTypeNameClient}

	tests := []struct {
		name    string
		input   IssueLinkType
		handler http.HandlerFunc
		wantID  string
		wantErr bool
	}{
		{
			name:  "creates issue link type",
			input: IssueLinkType{Name: testIssueLinkTypeNameClient, SourceToTarget: testIssueLinkTypeSourceToTargetClient, TargetToSource: testIssueLinkTypeTargetToSourceClient},
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf(errUnexpectedMethod, r.Method)
				}
				encodeJSON(t, w, created)
			},
			wantID: testIssueLinkTypeIDClient,
		},
		{
			name:  testCaseServerFailure,
			input: IssueLinkType{Name: testIssueLinkTypeNameClient},
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, tc.handler)
			defer server.Close()

			got, err := client.CreateIssueLinkType(context.Background(), tc.input)
			if checkErr(t, err, tc.wantErr) {
				return
			}
			if got.ID != tc.wantID {
				t.Fatalf(fmtUnexpectedID, got.ID, tc.wantID)
			}
		})
	}
}

func TestUpdateIssueLinkType(t *testing.T) {
	t.Parallel()

	updated := IssueLinkType{ID: testIssueLinkTypeIDClient, Name: testUpdatedName}

	tests := []struct {
		name    string
		handler http.HandlerFunc
		wantID  string
		wantErr bool
	}{
		{
			name: "updates issue link type",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf(errUnexpectedMethod, r.Method)
				}
				encodeJSON(t, w, updated)
			},
			wantID: testIssueLinkTypeIDClient,
		},
		{
			name: testCaseServerFailure,
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, tc.handler)
			defer server.Close()

			got, err := client.UpdateIssueLinkType(context.Background(), testIssueLinkTypeIDClient, IssueLinkType{Name: testUpdatedName})
			if checkErr(t, err, tc.wantErr) {
				return
			}
			if got.ID != tc.wantID {
				t.Fatalf(fmtUnexpectedID, got.ID, tc.wantID)
			}
		})
	}
}

func TestDeleteIssueLinkType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		statusCode int
		wantErr    bool
	}{
		{name: "deletes issue link type", statusCode: http.StatusOK},
		{name: "ignores not found", statusCode: http.StatusNotFound},
		{name: testCaseServerFailure, statusCode: http.StatusInternalServerError, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf(errUnexpectedMethod, r.Method)
				}
				w.WriteHeader(tc.statusCode)
			})
			defer server.Close()

			err := client.DeleteIssueLinkType(context.Background(), testIssueLinkTypeIDClient)
			if tc.wantErr {
				if err == nil {
					t.Fatal(errExpectedError)
				}
				return
			}
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
		})
	}
}

func issueLinkTypePageHandler(t *testing.T, all []IssueLinkType) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/"+issueLinkTypesAPIPath {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("fields"); got == "" {
			t.Errorf("request has no fields parameter: %s", r.URL.RawQuery)
		}
		top, _ := strconv.Atoi(r.URL.Query().Get("$top"))
		skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
		if skip > len(all) {
			skip = len(all)
		}
		end := min(skip+top, len(all))
		encodeJSON(t, w, all[skip:end])
	}
}

func TestGetIssueLinkTypeByName(t *testing.T) {
	t.Parallel()

	manyOthers := make([]IssueLinkType, 0, issueLinkTypePageSize+1)
	for i := range issueLinkTypePageSize {
		manyOthers = append(manyOthers, IssueLinkType{ID: fmt.Sprintf("80-%d", i), Name: fmt.Sprintf("Other %d", i)})
	}
	exactlyOnePage := append([]IssueLinkType{}, manyOthers[:issueLinkTypePageSize]...)
	onLaterPage := append(append([]IssueLinkType{}, manyOthers...), IssueLinkType{ID: testIssueLinkTypeIDClient, Name: testIssueLinkTypeNameClient})

	tests := []struct {
		name         string
		handler      http.HandlerFunc
		lookup       string
		wantID       string
		wantErr      bool
		wantNotFound bool
	}{
		{
			name:    "returns the exact match",
			handler: issueLinkTypePageHandler(t, []IssueLinkType{{ID: "80-0", Name: "Relates"}, {ID: testIssueLinkTypeIDClient, Name: testIssueLinkTypeNameClient}}),
			lookup:  testIssueLinkTypeNameClient,
			wantID:  testIssueLinkTypeIDClient,
		},
		{
			name:    "finds a match on a later page",
			handler: issueLinkTypePageHandler(t, onLaterPage),
			lookup:  testIssueLinkTypeNameClient,
			wantID:  testIssueLinkTypeIDClient,
		},
		{
			name:    "prefers the exact match over a case-insensitive one",
			handler: issueLinkTypePageHandler(t, []IssueLinkType{{ID: "80-0", Name: "depend"}, {ID: testIssueLinkTypeIDClient, Name: testIssueLinkTypeNameClient}}),
			lookup:  testIssueLinkTypeNameClient,
			wantID:  testIssueLinkTypeIDClient,
		},
		{
			name:         "does not match a name that differs only in case",
			handler:      issueLinkTypePageHandler(t, []IssueLinkType{{ID: "80-0", Name: "depend"}}),
			lookup:       testIssueLinkTypeNameClient,
			wantErr:      true,
			wantNotFound: true,
		},
		{
			name:         "reports not found after a full page and an empty one",
			handler:      issueLinkTypePageHandler(t, exactlyOnePage),
			lookup:       testIssueLinkTypeNameClient,
			wantErr:      true,
			wantNotFound: true,
		},
		{
			name:         "reports not found when there is no such link type",
			handler:      issueLinkTypePageHandler(t, []IssueLinkType{{ID: "80-0", Name: "Relates"}}),
			lookup:       testIssueLinkTypeNameClient,
			wantErr:      true,
			wantNotFound: true,
		},
		{
			name:    testCaseServerFailure,
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
			lookup:  testIssueLinkTypeNameClient,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, tc.handler)
			defer server.Close()

			got, err := client.GetIssueLinkTypeByName(context.Background(), tc.lookup)
			if checkErr(t, err, tc.wantErr) {
				if IsNotFound(err) != tc.wantNotFound {
					t.Fatalf("IsNotFound(%v) = %t, want %t", err, IsNotFound(err), tc.wantNotFound)
				}
				return
			}
			if got.ID != tc.wantID {
				t.Fatalf("got ID %q, want %q", got.ID, tc.wantID)
			}
		})
	}
}

// TestIssueLinkTypeWriteFlags checks which writes send directed and
// aggregation: create and replace always do, so false turns a flag off, while
// update leaves out a false flag, so a partial update keeps it.
func TestIssueLinkTypeWriteFlags(t *testing.T) {
	t.Parallel()

	type write func(*Client, IssueLinkType) error
	create := func(c *Client, lt IssueLinkType) error {
		_, err := c.CreateIssueLinkType(context.Background(), lt)
		return err
	}
	update := func(c *Client, lt IssueLinkType) error {
		_, err := c.UpdateIssueLinkType(context.Background(), testIssueLinkTypeIDClient, lt)
		return err
	}
	replace := func(c *Client, lt IssueLinkType) error {
		_, err := c.ReplaceIssueLinkType(context.Background(), testIssueLinkTypeIDClient, lt)
		return err
	}

	tests := []struct {
		name        string
		call        write
		flag        bool
		wantPresent bool
	}{
		{name: "create false", call: create, flag: false, wantPresent: true},
		{name: "create true", call: create, flag: true, wantPresent: true},
		{name: "update false keeps the flags", call: update, flag: false, wantPresent: false},
		{name: "update true", call: update, flag: true, wantPresent: true},
		{name: "replace false", call: replace, flag: false, wantPresent: true},
		{name: "replace true", call: replace, flag: true, wantPresent: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var sent map[string]any
			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read body: %v", err)
				}
				if err := json.Unmarshal(raw, &sent); err != nil {
					t.Errorf("decode body %s: %v", raw, err)
				}
				encodeJSON(t, w, IssueLinkType{ID: testIssueLinkTypeIDClient})
			})
			defer server.Close()

			lt := IssueLinkType{Name: testIssueLinkTypeNameClient, Directed: tc.flag, Aggregation: tc.flag}
			if err := tc.call(client, lt); err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			for _, key := range []string{"directed", "aggregation"} {
				value, ok := sent[key]
				if ok != tc.wantPresent || (ok && value != tc.flag) {
					t.Errorf("body %v: %s = %v (present: %t), want present %t with %t", sent, key, value, ok, tc.wantPresent, tc.flag)
				}
			}
		})
	}
}
