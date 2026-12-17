package youtrack

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testGroupID         = "group-1"
	testGroupName       = "Dev Team"
	testUserLogin       = "alice"
	testUserID          = "user-1"
	testOtherUserID     = "user-2"
	testOtherUserLogin  = "bob"
	testUserFullName    = "Alice Doe"
	testUserEmail       = "alice@example.com"
	testAllUsersGroupID = "group-all"
	testDevelopersGroup = "Developers"
)

// --- GetUserByLogin ---

func TestGetUserByLogin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		responseBody any
		lookupLogin  string
		wantID       string
		wantErr      bool
	}{
		{
			name:         "plain array format",
			responseBody: []Holder{{Id: testUserID, Login: testUserLogin}, {Id: testOtherUserID, Login: testOtherUserLogin}},
			lookupLogin:  testUserLogin,
			wantID:       testUserID,
		},
		{
			name:         "wrapped users format",
			responseBody: map[string]any{"users": []Holder{{Id: testUserID, Login: testUserLogin}}},
			lookupLogin:  testUserLogin,
			wantID:       testUserID,
		},
		{
			name:         "not found",
			responseBody: []Holder{{Id: testOtherUserID, Login: testOtherUserLogin}},
			lookupLogin:  testUserLogin,
			wantErr:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				encodeJSON(t, w, tc.responseBody)
			})
			defer server.Close()

			got, err := client.GetUserByLogin(context.Background(), tc.lookupLogin)
			if tc.wantErr {
				if err == nil {
					t.Fatal(errExpectedError)
				}
				return
			}
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if got.Id != tc.wantID {
				t.Fatalf(fmtUnexpectedID, got.Id, tc.wantID)
			}
		})
	}
}

// --- GetUserGroupByName ---

func TestGetUserGroupByName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		responseBody any
		lookupName   string
		wantID       string
		wantErr      bool
	}{
		{
			name:         "case-insensitive match",
			responseBody: []Holder{{Id: testGroupID, Name: "DEV TEAM"}},
			lookupName:   "dev team",
			wantID:       testGroupID,
		},
		{
			name:         "wrapped usergroups format",
			responseBody: map[string]any{"usergroups": []Holder{{Id: testGroupID, Name: testGroupName}}},
			lookupName:   testGroupName,
			wantID:       testGroupID,
		},
		{
			name:         "not found",
			responseBody: []Holder{{Id: "group-2", Name: "Other Team"}},
			lookupName:   testGroupName,
			wantErr:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				encodeJSON(t, w, tc.responseBody)
			})
			defer server.Close()

			got, err := client.GetUserGroupByName(context.Background(), tc.lookupName)
			if tc.wantErr {
				if err == nil {
					t.Fatal(errExpectedError)
				}
				return
			}
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if got.Id != tc.wantID {
				t.Fatalf(fmtUnexpectedID, got.Id, tc.wantID)
			}
		})
	}
}

// --- GetAllUsersGroup ---

func TestGetAllUsersGroup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		groups  []NestedGroup
		wantID  string
		wantErr bool
	}{
		{
			name: "returns the all-users group",
			groups: []NestedGroup{
				{ID: "group-regular", Name: testDevelopersGroup, AllUsersGroup: false},
				{ID: testAllUsersGroupID, Name: "All Users", AllUsersGroup: true},
			},
			wantID: testAllUsersGroupID,
		},
		{
			name:    "errors when no all-users group present",
			groups:  []NestedGroup{{ID: testGroupID, Name: testDevelopersGroup, AllUsersGroup: false}},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				encodeJSON(t, w, tc.groups)
			})
			defer server.Close()

			got, err := client.GetAllUsersGroup(context.Background())
			if tc.wantErr {
				if err == nil {
					t.Fatal(errExpectedError)
				}
				return
			}
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if got.ID != tc.wantID {
				t.Fatalf(fmtUnexpectedID, got.ID, tc.wantID)
			}
		})
	}
}

// --- DeleteGroup ---

// newDeleteGroupHandler answers the DELETE with statusCode, then a read of the
// group with 200 readsBeforeGone times and 404 after that, counting the reads.
func newDeleteGroupHandler(t *testing.T, statusCode int, deleteCalled *bool, readsBeforeGone int, reads *int) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			*reads++
			if *reads <= readsBeforeGone {
				encodeJSON(t, w, map[string]string{"id": testGroupID})
				return
			}
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method != http.MethodDelete {
			t.Errorf(errUnexpectedMethod, r.Method)
		}
		if r.URL.Query().Get("successor") == "" {
			t.Error("expected successor query parameter")
		}
		*deleteCalled = true
		w.WriteHeader(statusCode)
	}
}

func TestDeleteGroup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		statusCode      int
		readsBeforeGone int
		wantDeleteCall  bool
		wantReads       int
		wantErr         bool
	}{
		{
			name:           "success sends DELETE with successor param",
			statusCode:     http.StatusOK,
			wantDeleteCall: true,
			wantReads:      1,
			wantErr:        false,
		},
		{
			// YouTrack applies the delete after acknowledging it.
			name:            "waits until the group reads as gone",
			statusCode:      http.StatusOK,
			readsBeforeGone: 2,
			wantDeleteCall:  true,
			wantReads:       3,
		},
		{
			name:           "404 returns error when no endpoint variant accepts delete",
			statusCode:     http.StatusNotFound,
			wantDeleteCall: true,
			wantErr:        true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			deleteCalled := false
			reads := 0

			client, server := newTestClient(t, newDeleteGroupHandler(t, tc.statusCode, &deleteCalled, tc.readsBeforeGone, &reads))
			defer server.Close()

			err := client.DeleteGroup(context.Background(), testGroupID, testAllUsersGroupID)
			if tc.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if tc.wantDeleteCall && !deleteCalled {
				t.Fatal("expected DELETE request to be called")
			}
			if reads != tc.wantReads {
				t.Fatalf("group reads = %d, want %d", reads, tc.wantReads)
			}
		})
	}
}

// --- ListUsers ---

func TestListUsers(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}
		query := r.URL.Query()
		if query.Get("$top") != "25" {
			t.Fatalf("unexpected $top: got %q, want %q", query.Get("$top"), "25")
		}
		if query.Get("$skip") != "50" {
			t.Fatalf("unexpected $skip: got %q, want %q", query.Get("$skip"), "50")
		}
		if !strings.Contains(query.Get("fields"), "login") {
			t.Fatalf("unexpected fields: %q", query.Get("fields"))
		}

		encodeJSON(t, w, []Holder{{Id: testUserID, Login: testUserLogin}})
	})
	defer server.Close()

	users, err := client.ListUsers(context.Background(), 25, 50)
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	if len(users) != 1 {
		t.Fatalf("unexpected number of users: got %d, want 1", len(users))
	}
	if users[0].Id != testUserID {
		t.Fatalf(fmtUnexpectedID, users[0].Id, testUserID)
	}
}

// --- ListGroups ---

func TestListGroups(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}
		query := r.URL.Query()
		if query.Get("$top") != "10" {
			t.Fatalf("unexpected $top: got %q, want %q", query.Get("$top"), "10")
		}
		if query.Get("$skip") != "" {
			t.Fatalf("unexpected $skip: got %q, want empty", query.Get("$skip"))
		}

		encodeJSON(t, w, []Holder{{Id: testGroupID, Name: testGroupName}})
	})
	defer server.Close()

	groups, err := client.ListGroups(context.Background(), 10, 0)
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	if len(groups) != 1 {
		t.Fatalf("unexpected number of groups: got %d, want 1", len(groups))
	}
	if groups[0].Id != testGroupID {
		t.Fatalf(fmtUnexpectedID, groups[0].Id, testGroupID)
	}
}

// --- CreateUser ---

func TestCreateUser(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("failed to read request body: %v", err)
		}
		if !strings.Contains(string(body), testUserLogin) {
			t.Fatalf("request body does not contain login %q: %s", testUserLogin, string(body))
		}

		encodeJSON(t, w, User{ID: testUserID, Login: testUserLogin, FullName: testUserFullName, Email: testUserEmail})
	})
	defer server.Close()

	created, err := client.CreateUser(context.Background(), User{Login: testUserLogin, FullName: testUserFullName, Email: testUserEmail})
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	if created.ID != testUserID {
		t.Fatalf(fmtUnexpectedID, created.ID, testUserID)
	}
}

// --- GetUserByID ---

func TestGetUserByID(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/api/users/"+testUserID) {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if fields := r.URL.Query().Get("fields"); !strings.Contains(fields, "email") || !strings.Contains(fields, "banned") {
			t.Fatalf("fields param does not request email and banned: %q", fields)
		}

		encodeJSON(t, w, User{ID: testUserID, Login: testUserLogin, FullName: testUserFullName, Email: testUserEmail, Banned: true})
	})
	defer server.Close()

	user, err := client.GetUserByID(context.Background(), testUserID)
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	want := User{ID: testUserID, Login: testUserLogin, FullName: testUserFullName, Email: testUserEmail, Banned: true}
	if *user != want {
		t.Fatalf("unexpected user: got %+v, want %+v", *user, want)
	}
}

func TestGetUserByIDNotFound(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer server.Close()

	_, err := client.GetUserByID(context.Background(), "missing-user")
	if !IsNotFoundError(err) {
		t.Fatalf("IsNotFoundError = false for a 404; got error: %v", err)
	}
}

// --- UpdateUser ---

func TestUpdateUser(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/api/users/"+testUserID) {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		encodeJSON(t, w, User{ID: testUserID, Login: testUserLogin, FullName: "Alice Updated", Email: testUserEmail})
	})
	defer server.Close()

	updated, err := client.UpdateUser(context.Background(), testUserID, User{FullName: "Alice Updated"})
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	if updated.FullName != "Alice Updated" {
		t.Fatalf("unexpected fullName: got %q, want %q", updated.FullName, "Alice Updated")
	}
}

func TestBanUser(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/api/users/"+testUserID) {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("failed to read request body: %v", err)
		}
		if !strings.Contains(string(body), `"banned":true`) {
			t.Fatalf("expected banned=true in request body, got %s", string(body))
		}

		encodeJSON(t, w, User{ID: testUserID, Login: testUserLogin, Banned: true})
	})
	defer server.Close()

	updated, err := client.BanUser(context.Background(), testUserID)
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	if !updated.Banned {
		t.Fatal("expected banned user response")
	}
}

// newSetBannedHandler asserts the request writes exactly the wanted banned value and
// answers with a user carrying it. wantBody is matched verbatim so that an unban, whose
// whole point is that "banned":false survives marshalling, cannot pass on a body that
// omitted the field.
func newSetBannedHandler(t *testing.T, wantBody string, banned bool) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/api/users/"+testUserID) {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("failed to read request body: %v", err)
		}
		if !strings.Contains(string(body), wantBody) {
			t.Fatalf("expected %s in request body, got %s", wantBody, string(body))
		}

		encodeJSON(t, w, User{ID: testUserID, Login: testUserLogin, Banned: banned})
	}
}

func TestUnbanUser(t *testing.T) {
	t.Parallel()

	client, server := newTestClient(t, newSetBannedHandler(t, `"banned":false`, false))
	defer server.Close()

	updated, err := client.UnbanUser(context.Background(), testUserID)
	if err != nil {
		t.Fatalf(fmtUnexpectedError, err)
	}
	if updated.Banned {
		t.Fatal("expected an unbanned user response")
	}
}

func TestSetUserBanned(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		banned   bool
		wantBody string
	}{
		{name: "ban", banned: true, wantBody: `"banned":true`},
		{name: "unban", banned: false, wantBody: `"banned":false`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, newSetBannedHandler(t, tc.wantBody, tc.banned))
			defer server.Close()

			updated, err := client.SetUserBanned(context.Background(), testUserID, tc.banned)
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if updated.Banned != tc.banned {
				t.Fatalf("banned = %t, want %t", updated.Banned, tc.banned)
			}
		})
	}
}

// --- DeleteUser ---

func newDeleteUserHandler(t *testing.T, statusCode int, validateDeleteRequest bool, readsBeforeGone int32) http.HandlerFunc {
	t.Helper()

	var reads atomic.Int32

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			serveDeleteUserRead(t, w, r, func() bool { return reads.Add(1) <= readsBeforeGone })
			return
		}

		if r.Method != http.MethodDelete {
			t.Fatalf(errUnexpectedMethod, r.Method)
		}

		if validateDeleteRequest {
			assertDeleteUserRequest(t, r)
		}

		w.WriteHeader(statusCode)
	}
}

// serveDeleteUserRead answers the guest successor lookup, and the read-back of
// the deleted user with the user while stillPresent reports true, then with 404.
func serveDeleteUserRead(t *testing.T, w http.ResponseWriter, r *http.Request, stillPresent func() bool) {
	t.Helper()

	switch {
	case !strings.HasSuffix(r.URL.Path, "/api/users/"+testUserID):
		encodeJSON(t, w, []Holder{{Id: "guest-id", Login: "guest"}})
	case stillPresent():
		encodeJSON(t, w, User{ID: testUserID})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func assertDeleteUserRequest(t *testing.T, r *http.Request) {
	t.Helper()

	if !strings.HasSuffix(r.URL.Path, "/api/users/"+testUserID) {
		t.Fatalf("unexpected path: %s", r.URL.Path)
	}
	if r.URL.Query().Get("successor") == "" {
		t.Fatal("expected successor query parameter")
	}
}

func TestDeleteUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                  string
		statusCode            int
		validateDeleteRequest bool
		readsBeforeGone       int32
	}{
		{
			name:                  "success",
			statusCode:            http.StatusNoContent,
			validateDeleteRequest: true,
		},
		{
			name:            "waits until hub has processed the delete",
			statusCode:      http.StatusNoContent,
			readsBeforeGone: 2,
		},
		{
			name:       "404 is ignored",
			statusCode: http.StatusNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, newDeleteUserHandler(t, tc.statusCode, tc.validateDeleteRequest, tc.readsBeforeGone))
			defer server.Close()

			if err := client.DeleteUser(context.Background(), testUserID); err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
		})
	}
}

// --- AddUserToGroup / RemoveUserFromGroup ---

const (
	membershipYTGroupID  = "4-241"
	membershipYTUserID   = "1-7"
	membershipHubGroupID = "22c600f0-a829-45ee-941e-411236e364cf"
	membershipHubUserID  = "3484732c-7dc8-41d3-a386-46b0e2c28729"
)

// membershipCall is one request a membership test server received.
type membershipCall struct {
	method string
	path   string
	body   string
}

// newMembershipTestClient records every request and answers it with the status
// respond returns for it (200 with an empty JSON object when respond is nil or
// returns 0). A GET of a user answers with that user's YouTrack id.
func newMembershipTestClient(t *testing.T, respond func(r *http.Request) int) (*Client, *[]membershipCall) {
	t.Helper()

	calls := &[]membershipCall{}
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, membershipCall{method: r.Method, path: r.URL.Path, body: string(body)})

		if respond != nil {
			if status := respond(r); status != 0 {
				w.WriteHeader(status)
				return
			}
		}
		if r.Method == http.MethodGet {
			encodeJSON(t, w, map[string]string{"id": membershipYTUserID, "ringId": membershipHubUserID})
			return
		}
		encodeJSON(t, w, map[string]string{})
	})
	t.Cleanup(server.Close)

	return client, calls
}

func TestAddUserToGroup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		groupID  string
		userID   string
		status   int
		wantPath string
		wantBody string
		wantErr  bool
	}{
		{
			name: "youtrack ids", groupID: membershipYTGroupID, userID: membershipYTUserID,
			wantPath: "/api/groups/" + membershipYTGroupID + "/ownUsers", wantBody: `{"id":"` + membershipYTUserID + `"}`,
		},
		{
			name: "hub user id is sent as ringId", groupID: membershipYTGroupID, userID: membershipHubUserID,
			wantPath: "/api/groups/" + membershipYTGroupID + "/ownUsers", wantBody: `{"ringId":"` + membershipHubUserID + `"}`,
		},
		{
			name: "hub group id is used in the path", groupID: membershipHubGroupID, userID: membershipYTUserID,
			wantPath: "/api/groups/" + membershipHubGroupID + "/ownUsers", wantBody: `{"id":"` + membershipYTUserID + `"}`,
		},
		{
			name: "unknown group is an error", groupID: membershipYTGroupID, userID: membershipYTUserID, status: http.StatusNotFound,
			wantPath: "/api/groups/" + membershipYTGroupID + "/ownUsers", wantBody: `{"id":"` + membershipYTUserID + `"}`, wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, calls := newMembershipTestClient(t, func(*http.Request) int { return tc.status })

			err := client.AddUserToGroup(context.Background(), tc.groupID, tc.userID)
			if tc.wantErr != (err != nil) {
				t.Fatalf("AddUserToGroup error = %v, want error: %v", err, tc.wantErr)
			}

			want := []membershipCall{{method: http.MethodPost, path: tc.wantPath, body: tc.wantBody}}
			if !reflect.DeepEqual(*calls, want) {
				t.Fatalf("requests = %+v, want %+v", *calls, want)
			}
		})
	}
}

func TestRemoveUserFromGroup(t *testing.T) {
	t.Parallel()

	deletePath := "/api/groups/" + membershipYTGroupID + "/ownUsers/" + membershipYTUserID
	lookup := membershipCall{method: http.MethodGet, path: "/api/users/" + membershipHubUserID}
	remove := membershipCall{method: http.MethodDelete, path: deletePath}

	tests := []struct {
		name         string
		userID       string
		lookupStatus int
		deleteStatus int
		want         []membershipCall
		wantErr      bool
	}{
		{name: "youtrack user id", userID: membershipYTUserID, want: []membershipCall{remove}},
		{name: "hub user id is resolved first", userID: membershipHubUserID, want: []membershipCall{lookup, remove}},
		{name: "not a member is ignored", userID: membershipYTUserID, deleteStatus: http.StatusNotFound, want: []membershipCall{remove}},
		{name: "unknown hub user is ignored", userID: membershipHubUserID, lookupStatus: http.StatusNotFound, want: []membershipCall{lookup}},
		{name: "lookup error is returned", userID: membershipHubUserID, lookupStatus: http.StatusInternalServerError, want: []membershipCall{lookup}, wantErr: true},
		{name: "delete error is returned", userID: membershipYTUserID, deleteStatus: http.StatusForbidden, want: []membershipCall{remove}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, calls := newMembershipTestClient(t, func(r *http.Request) int {
				if r.Method == http.MethodGet {
					return tc.lookupStatus
				}
				return tc.deleteStatus
			})

			err := client.RemoveUserFromGroup(context.Background(), membershipYTGroupID, tc.userID)
			if tc.wantErr != (err != nil) {
				t.Fatalf("RemoveUserFromGroup error = %v, want error: %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(*calls, tc.want) {
				t.Fatalf("requests = %+v, want %+v", *calls, tc.want)
			}
		})
	}
}

// --- Customer groups ---

func TestCustomerGroupKind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		call         func(*Client) (*NestedGroup, error)
		wantInBody   bool
		wantResponse bool
	}{
		{
			name: "create sends the kind",
			call: func(c *Client) (*NestedGroup, error) {
				return c.CreateGroup(context.Background(), NestedGroup{Name: "Customer", IsCustomerGroup: true})
			},
			wantInBody: true, wantResponse: true,
		},
		{
			// YouTrack rejects isCustomerGroup in any update, even unchanged.
			name: "update never sends the kind",
			call: func(c *Client) (*NestedGroup, error) {
				return c.UpdateGroup(context.Background(), testGroupID, NestedGroup{Description: "d", IsCustomerGroup: true})
			},
			wantInBody: false, wantResponse: true,
		},
		{
			name:       "get reads the kind",
			call:       func(c *Client) (*NestedGroup, error) { return c.GetGroupByID(context.Background(), testGroupID) },
			wantInBody: false, wantResponse: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if got := strings.Contains(string(body), "isCustomerGroup"); got != tc.wantInBody {
					t.Errorf("isCustomerGroup in body = %v, want %v: %s", got, tc.wantInBody, body)
				}
				if !strings.Contains(r.URL.Query().Get("fields"), "isCustomerGroup") {
					t.Errorf("fields do not request isCustomerGroup: %s", r.URL.RawQuery)
				}
				encodeJSON(t, w, map[string]any{"id": testGroupID, "isCustomerGroup": true})
			})
			defer server.Close()

			group, err := tc.call(client)
			if err != nil {
				t.Fatalf(fmtUnexpectedError, err)
			}
			if group.IsCustomerGroup != tc.wantResponse {
				t.Fatalf("IsCustomerGroup = %v, want %v", group.IsCustomerGroup, tc.wantResponse)
			}
		})
	}
}

// --- ListGroupUsers ---

func TestListGroupUsers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		top, skip int
		wantTop   string
		wantSkip  string
	}{
		{name: "explicit page", top: 10, skip: 20, wantTop: "10", wantSkip: "20"},
		{name: "server default page", top: 0, skip: 0, wantTop: "", wantSkip: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != httpMethodGet {
					t.Errorf(fmtUnexpectedMethod, r.Method, httpMethodGet)
				}
				if want := "/" + youtrackGroupsAPIPath + "/" + testGroupID + "/" + groupUsersSegment; r.URL.Path != want {
					t.Errorf(fmtUnexpectedPath, r.URL.Path)
				}
				q := r.URL.Query()
				if q.Get("$top") != tc.wantTop || q.Get("$skip") != tc.wantSkip {
					t.Errorf("unexpected pagination: %s", r.URL.RawQuery)
				}
				if q.Get("fields") != groupUserFields {
					t.Errorf(fmtUnexpectedFields, q.Get("fields"))
				}
				encodeJSON(t, w, []User{{ID: testUserID, Login: testUserLogin, Email: testUserEmail, Banned: true}})
			})
			defer server.Close()

			got, err := client.ListGroupUsers(context.Background(), testGroupID, tc.top, tc.skip)
			if checkErr(t, err, false) {
				return
			}
			want := []User{{ID: testUserID, Login: testUserLogin, Email: testUserEmail, Banned: true}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestListGroupUsersErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		groupID      string
		status       int
		wantNotFound bool
		wantRequest  bool
	}{
		{name: "empty group id", groupID: " "},
		{name: "missing group", groupID: testGroupID, status: http.StatusNotFound, wantNotFound: true, wantRequest: true},
		{name: "server error", groupID: testGroupID, status: http.StatusInternalServerError, wantRequest: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var requests int32
			client, server := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				atomic.AddInt32(&requests, 1)
				w.WriteHeader(tc.status)
			})
			defer server.Close()

			_, err := client.ListGroupUsers(context.Background(), tc.groupID, 0, 0)
			if err == nil {
				t.Fatal(errExpectedError)
			}
			if got := IsNotFoundError(err); got != tc.wantNotFound {
				t.Errorf("IsNotFoundError = %v, want %v (%v)", got, tc.wantNotFound, err)
			}
			if got := atomic.LoadInt32(&requests) > 0; got != tc.wantRequest {
				t.Errorf("request sent = %v, want %v", got, tc.wantRequest)
			}
		})
	}
}

func TestListAllGroupUsers(t *testing.T) {
	t.Parallel()

	const total = defaultPageSize + 5
	var requests int32
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		if !strings.HasSuffix(r.URL.Path, "/"+testGroupID+"/"+groupUsersSegment) {
			t.Errorf(fmtUnexpectedPath, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != strconv.Itoa(defaultPageSize) {
			t.Errorf("unexpected $top: %s", r.URL.RawQuery)
		}
		skip := 0
		if v := q.Get("$skip"); v != "" {
			var err error
			if skip, err = strconv.Atoi(v); err != nil || skip != defaultPageSize {
				t.Errorf("unexpected $skip: %s", r.URL.RawQuery)
			}
		}
		page := []User{}
		for i := skip; i < skip+defaultPageSize && i < total; i++ {
			page = append(page, User{ID: "1-" + strconv.Itoa(i)})
		}
		encodeJSON(t, w, page)
	})
	defer server.Close()

	got, err := client.ListAllGroupUsers(context.Background(), testGroupID)
	if checkErr(t, err, false) {
		return
	}
	if len(got) != total {
		t.Errorf("got %d users, want %d", len(got), total)
	}
	if n := atomic.LoadInt32(&requests); n != 2 {
		t.Errorf("sent %d requests, want 2", n)
	}
}
