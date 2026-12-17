package youtrack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// groupDeletePollTimeout bounds the wait for a group delete to be applied,
// which took up to 5 seconds on YouTrack 2026.2 and 2026.3.
const groupDeletePollTimeout = 15 * time.Second

const (
	youtrackUsersAPIPath  = "api/users"
	youtrackGroupsAPIPath = "api/groups"
	allUsersGroupFields   = "id,ringId,name,allUsersGroup"
	nestedGroupFields     = "fields=id,name,description,ownUsers(id,login),subGroups(id,name),requireTwoFactorAuthentication,viewers(id,name,login,$type),updaters(id,name,login,$type),autoJoin,autoJoinDomain,ringId,icon,allUsersGroup,usersCount,users(id,login),isCustomerGroup"
	allYoutrackUsers      = pathWithFieldsFormat
	allYoutrackGroups     = pathWithFieldsFormat
	specificYoutrackGroup = "%s/%s/%s?%s"

	// groupIDKind names a group id in the error of requireID.
	groupIDKind = "group"
	// groupUsersSegment is the sub-resource of a group that lists its members.
	groupUsersSegment = "users"
	// groupUserFields are the user attributes ListGroupUsers reads, so a caller
	// can act on the members (email, banned) without reading each user again.
	groupUserFields = "id,ringId,login,fullName,email,banned"

	// userGroupLookupPageSize is the page size used when paging through users/groups
	// to find an exact match by login or name.
	userGroupLookupPageSize = 100
)

func withPagination(fields string, top, skip int) string {
	values := url.Values{}
	values.Set("fields", fields)
	if top > 0 {
		values.Set("$top", strconv.Itoa(top))
	}
	if skip > 0 {
		values.Set("$skip", strconv.Itoa(skip))
	}

	return values.Encode()
}

// ListUsers returns users and supports optional pagination via top/skip.
// Pass 0 for top and skip to use the default server-side pagination.
func (c *Client) ListUsers(ctx context.Context, top, skip int) ([]Holder, error) {
	query := withPagination("id,ringId,name,login,$type", top, skip)
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, fmt.Sprintf(allYoutrackUsers, c.HostURL, youtrackUsersAPIPath, query), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create list users request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}

	var users []Holder
	err = json.Unmarshal(body, &users)
	if err == nil {
		return users, nil
	}

	var response struct {
		Users []Holder `json:"users"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal list users response: %w", err)
	}

	return response.Users, nil
}

// ListGroups returns groups and supports optional pagination via top/skip.
// Pass 0 for top and skip to use the default server-side pagination.
func (c *Client) ListGroups(ctx context.Context, top, skip int) ([]Holder, error) {
	query := withPagination("id,ringId,name,description,$type", top, skip)
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, fmt.Sprintf(allYoutrackGroups, c.HostURL, youtrackGroupsAPIPath, query), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create list groups request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list groups: %w", err)
	}

	var groups []Holder
	err = json.Unmarshal(body, &groups)
	if err == nil {
		return groups, nil
	}

	var response struct {
		Groups []Holder `json:"usergroups"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal list groups response: %w", err)
	}

	return response.Groups, nil
}

// GetUserByLogin - Returns a user by login (username), matched case-insensitively,
// paging through all users if the login isn't found on the first page.
func (c *Client) GetUserByLogin(ctx context.Context, login string) (*Holder, error) {
	fetchPage := func(ctx context.Context, skip int) ([]Holder, error) {
		return c.ListUsers(ctx, userGroupLookupPageSize, skip)
	}

	match, err := lookupByNamePaginated(ctx, userGroupLookupPageSize, login, fetchPage, func(h Holder) string { return h.Login })
	if err != nil {
		return nil, fmt.Errorf("failed to get users: %w", err)
	}
	if match == nil {
		return nil, notFoundf("user with login %q", login)
	}

	return match, nil
}

// GetUserGroupByName - Returns a user group by name (case-insensitive), paging
// through all groups if the name isn't found on the first page.
func (c *Client) GetUserGroupByName(ctx context.Context, name string) (*Holder, error) {
	fetchPage := func(ctx context.Context, skip int) ([]Holder, error) {
		return c.ListGroups(ctx, userGroupLookupPageSize, skip)
	}

	match, err := lookupByNamePaginated(ctx, userGroupLookupPageSize, name, fetchPage, func(h Holder) string { return h.Name })
	if err != nil {
		return nil, fmt.Errorf("failed to get user groups: %w", err)
	}
	if match == nil {
		return nil, notFoundf("user group with name %q", name)
	}

	return match, nil
}

// CreateGroup creates a new YouTrack group.
func (c *Client) CreateGroup(ctx context.Context, group NestedGroup) (*NestedGroup, error) {
	rb, err := json.Marshal(group)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal group payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost, fmt.Sprintf(allYoutrackGroups, c.HostURL, youtrackGroupsAPIPath, nestedGroupFields), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create create group request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create group: %w", err)
	}

	var created NestedGroup
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, fmt.Errorf("failed to unmarshal created group: %w", err)
	}

	return &created, nil
}

// GetGroupByID returns a YouTrack group by ID.
func (c *Client) GetGroupByID(ctx context.Context, groupID string) (*NestedGroup, error) {
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, fmt.Sprintf(specificYoutrackGroup, c.HostURL, youtrackGroupsAPIPath, url.PathEscape(groupID), nestedGroupFields), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get group request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get group: %w", err)
	}

	var group NestedGroup
	if err := json.Unmarshal(body, &group); err != nil {
		return nil, fmt.Errorf("failed to unmarshal group: %w", err)
	}

	return &group, nil
}

// ListGroupUsers returns one page of the members of a group, including the
// members of its subgroups, with their email and banned status. Pass 0 for top
// and skip to use the server's default pagination; ListAllGroupUsers reads
// every page.
//
// It reads the documented /api/groups/{id}/users sub-resource, which pages with
// $top and $skip; the users field of GetGroupByID is a nested collection that
// cannot be paged.
func (c *Client) ListGroupUsers(ctx context.Context, groupID string, top, skip int) ([]User, error) {
	if err := requireID(groupIDKind, groupID); err != nil {
		return nil, err
	}

	endpoint := c.buildURL(youtrackGroupsAPIPath, []string{groupID, groupUsersSegment}, paginatedQuery(groupUserFields, top, skip))
	users, err := sendAndDecode[[]User](ctx, c, httpMethodGet, endpoint, nil, "list group users")
	if err != nil {
		return nil, err
	}

	return *users, nil
}

// UpdateGroup updates an existing YouTrack group by ID. group.IsCustomerGroup
// is not sent, since a group's kind is fixed at creation.
func (c *Client) UpdateGroup(ctx context.Context, groupID string, group NestedGroup) (*NestedGroup, error) {
	group.IsCustomerGroup = false
	rb, err := json.Marshal(group)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal update group payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost, fmt.Sprintf(specificYoutrackGroup, c.HostURL, youtrackGroupsAPIPath, url.PathEscape(groupID), nestedGroupFields), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create update group request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update group: %w", err)
	}

	var updated NestedGroup
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal updated group: %w", err)
	}

	return &updated, nil
}

// GetAllUsersGroup returns the built-in "All Users" group which is used as a
// required successor when deleting any other group. Pages through all groups
// if necessary, since the all-users group isn't guaranteed to be on the first page.
func (c *Client) GetAllUsersGroup(ctx context.Context) (*NestedGroup, error) {
	for skip := 0; ; skip += userGroupLookupPageSize {
		query := withPagination(allUsersGroupFields, userGroupLookupPageSize, skip)
		req, err := http.NewRequestWithContext(ctx, httpMethodGet, fmt.Sprintf(allYoutrackGroups, c.HostURL, youtrackGroupsAPIPath, query), nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create get all-users group request: %w", err)
		}

		body, err := c.doRequest(req)
		if err != nil {
			return nil, fmt.Errorf("failed to get groups: %w", err)
		}

		var groups []NestedGroup
		if err := json.Unmarshal(body, &groups); err != nil {
			return nil, fmt.Errorf("failed to unmarshal groups: %w", err)
		}

		for i := range groups {
			if groups[i].AllUsersGroup {
				return &groups[i], nil
			}
		}

		if len(groups) < userGroupLookupPageSize {
			break
		}
	}

	return nil, notFoundf("all-users group")
}

// isRetryableMembershipEndpointError reports whether a Hub or YouTrack group endpoint
// answered 404 or 405, meaning the next endpoint variant should be tried.
func isRetryableMembershipEndpointError(err error) bool {
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		return false
	}

	return httpErr.StatusCode == http.StatusNotFound || httpErr.StatusCode == http.StatusMethodNotAllowed
}

// DeleteGroup deletes a YouTrack group by ID. The successorID is the ID of
// the group that will receive the users of the deleted group; the YouTrack API
// requires this parameter for a standard group.
//
// YouTrack acknowledges the delete before applying it, and keeps the group's
// name reserved until then (a create with the same name answers 409), so
// DeleteGroup returns once the group reads as gone, waiting up to
// groupDeletePollTimeout.
func (c *Client) DeleteGroup(ctx context.Context, groupID, successorID string) error {
	attempts := []string{
		fmt.Sprintf("%s/%s/%s?successor=%s", c.HostURL, hubRestUserGroupsAPIPath, url.PathEscape(groupID), url.QueryEscape(successorID)),
		fmt.Sprintf("%s/%s/%s?successor=%s", c.HostURL, hubUserGroupsAPIPath, url.PathEscape(groupID), url.QueryEscape(successorID)),
		fmt.Sprintf("%s/%s/%s?successor=%s", c.HostURL, youtrackGroupsAPIPath, url.PathEscape(groupID), url.QueryEscape(successorID)),
	}

	var lastErr error
	for _, endpoint := range attempts {
		req, err := http.NewRequestWithContext(ctx, httpMethodDelete, endpoint, nil)
		if err != nil {
			return fmt.Errorf("failed to create delete group request: %w", err)
		}

		_, err = c.doRequest(req)
		if err == nil {
			return awaitAsyncProcessingWithin(ctx, groupDeletePollTimeout, func(attemptCtx context.Context) bool {
				_, getErr := c.GetGroupByID(attemptCtx, groupID)
				return IsNotFoundError(getErr)
			})
		}

		if isRetryableMembershipEndpointError(err) {
			lastErr = err
			continue
		}

		return fmt.Errorf("failed to delete group: %w", err)
	}

	if lastErr != nil {
		return fmt.Errorf("failed to delete group: %w", lastErr)
	}

	return fmt.Errorf("failed to delete group: no endpoint attempts were made")
}
