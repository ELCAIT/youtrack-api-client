package youtrack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	hubUserGroupsAPIPath     = "api/usergroups"
	hubRestUserGroupsAPIPath = "hub/api/rest/usergroups"
	hubRestUsersAPIPath      = "hub/api/rest/users"
	hubUserLifecycleFields   = "fields=id,ringId,login,fullName,email,banned,$type"
	hubAllUsersNoFields      = "%s/%s"
	hubSpecificUserPath      = "%s/%s/%s?%s"
	groupOwnUsersPathFormat  = "%s/%s/%s/ownUsers"
	groupOwnUserPathFormat   = "%s/%s/%s/ownUsers/%s"
)

// groupMemberRef is the body of a group membership add: a user given by its
// YouTrack id or, when only the Hub id is known, by its ringId.
type groupMemberRef struct {
	ID     string `json:"id,omitempty"`
	RingID string `json:"ringId,omitempty"`
}

// isYouTrackEntityID reports whether id has the shape of a YouTrack database id,
// "<type>-<number>" such as "4-241", as opposed to a Hub id, which is a UUID.
func isYouTrackEntityID(id string) bool {
	typ, num, found := strings.Cut(id, "-")
	return found && isDigits(typ) && isDigits(num)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// CreateUser creates a user using Hub-style lifecycle semantics.
func (c *Client) CreateUser(ctx context.Context, user User) (*User, error) {
	// #nosec G117 -- password is intentionally sent to the Hub API when creating users.
	rb, err := json.Marshal(user)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal user payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost, fmt.Sprintf(allYoutrackUsers, c.HostURL, youtrackUsersAPIPath, hubUserLifecycleFields), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create create user request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	var created User
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, fmt.Errorf("failed to unmarshal created user: %w", err)
	}

	return &created, nil
}

// GetUserByID returns a single user, including the lifecycle fields (email, banned)
// that the paginated user listing does not carry.
func (c *Client) GetUserByID(ctx context.Context, userID string) (*User, error) {
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, fmt.Sprintf(hubSpecificUserPath, c.HostURL, youtrackUsersAPIPath, url.PathEscape(userID), hubUserLifecycleFields), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get user request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	var user User
	if err := json.Unmarshal(body, &user); err != nil {
		return nil, fmt.Errorf("failed to unmarshal user: %w", err)
	}

	return &user, nil
}

// UpdateUser updates a user using Hub-style lifecycle semantics.
func (c *Client) UpdateUser(ctx context.Context, userID string, user User) (*User, error) {
	// #nosec G117 -- password is intentionally sent to the Hub API when updating users.
	rb, err := json.Marshal(user)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal update user payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost, fmt.Sprintf(hubSpecificUserPath, c.HostURL, youtrackUsersAPIPath, url.PathEscape(userID), hubUserLifecycleFields), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create update user request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}

	var updated User
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal updated user: %w", err)
	}

	return &updated, nil
}

// bannedPayload carries the banned flag on its own, without omitempty, which is what
// lets an unban reach the wire at all: User.Banned is omitempty, so a false there is
// dropped from the JSON and Hub is asked to change nothing.
type bannedPayload struct {
	Banned bool `json:"banned"`
}

// SetUserBanned bans or unbans a user using Hub-style lifecycle semantics.
//
// Hub has no separate unban endpoint -- both directions are a write of the account's
// banned flag -- so this is the single call for either, and the only one that can
// express banned=false.
func (c *Client) SetUserBanned(ctx context.Context, userID string, banned bool) (*User, error) {
	rb, err := json.Marshal(bannedPayload{Banned: banned})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal set user banned payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost, fmt.Sprintf(hubSpecificUserPath, c.HostURL, youtrackUsersAPIPath, url.PathEscape(userID), hubUserLifecycleFields), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create set user banned request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to set user banned: %w", err)
	}

	var updated User
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal set user banned response: %w", err)
	}

	return &updated, nil
}

// BanUser bans a user using Hub-style lifecycle semantics.
//
// It is SetUserBanned(ctx, userID, true); use SetUserBanned directly to unban.
func (c *Client) BanUser(ctx context.Context, userID string) (*User, error) {
	updated, err := c.SetUserBanned(ctx, userID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to ban user: %w", err)
	}

	return updated, nil
}

// UnbanUser lifts a ban using Hub-style lifecycle semantics.
func (c *Client) UnbanUser(ctx context.Context, userID string) (*User, error) {
	updated, err := c.SetUserBanned(ctx, userID, false)
	if err != nil {
		return nil, fmt.Errorf("failed to unban user: %w", err)
	}

	return updated, nil
}

// DeleteUser deletes a user and passes a successor as required by Hub semantics.
func (c *Client) DeleteUser(ctx context.Context, userID string) error {
	guest, err := c.GetUserByLogin(ctx, "guest")
	if err != nil {
		return fmt.Errorf("failed to resolve delete user successor: %w", err)
	}

	endpoint := fmt.Sprintf(hubAllUsersNoFields+"/%s?successor=%s", c.HostURL, youtrackUsersAPIPath, url.PathEscape(userID), url.QueryEscape(guest.Id))
	req, err := http.NewRequestWithContext(ctx, httpMethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("failed to create delete user request: %w", err)
	}

	_, err = c.doRequest(req)
	if err != nil {
		if IsNotFoundError(err) {
			return nil
		}
		return fmt.Errorf("failed to delete user: %w", err)
	}

	// Hub acknowledges the delete before applying it, so the user stays readable
	// for a moment afterwards; wait until it is gone so a read-back reports 404.
	return awaitAsyncProcessing(ctx, func(attemptCtx context.Context) bool {
		_, getErr := c.GetUserByID(attemptCtx, userID)
		return IsNotFoundError(getErr)
	})
}

// AddUserToGroup adds a user to the own users of a group with YouTrack's documented
// /api/groups/{id}/ownUsers endpoint.
//
// groupID may be a YouTrack id ("4-241") or a Hub id (ringId): YouTrack resolves both
// in the path. userID may also be either; a Hub id is sent as ringId, since YouTrack
// only accepts its own id format in "id". Adding a user who is already a member
// succeeds. The change is visible to the next group read, without waiting.
func (c *Client) AddUserToGroup(ctx context.Context, groupID, userID string) error {
	ref := groupMemberRef{ID: userID}
	if !isYouTrackEntityID(userID) {
		ref = groupMemberRef{RingID: userID}
	}

	rb, err := json.Marshal(ref)
	if err != nil {
		return fmt.Errorf("failed to marshal add user to group payload: %w", err)
	}

	endpoint := fmt.Sprintf(groupOwnUsersPathFormat, c.HostURL, youtrackGroupsAPIPath, url.PathEscape(groupID))
	req, err := http.NewRequestWithContext(ctx, httpMethodPost, endpoint, bytes.NewReader(rb))
	if err != nil {
		return fmt.Errorf("failed to create add user to group request: %w", err)
	}

	if _, err := c.doRequest(req); err != nil {
		return fmt.Errorf("failed to add user to group: %w", err)
	}

	return nil
}

// RemoveUserFromGroup removes a user from the own users of a group with YouTrack's
// documented /api/groups/{id}/ownUsers/{userID} endpoint.
//
// groupID and userID may be YouTrack ids or Hub ids. The endpoint only knows the
// user by its YouTrack id, so a Hub user id is resolved first. Removal is idempotent:
// a user who is not a member, or does not exist, is not an error.
func (c *Client) RemoveUserFromGroup(ctx context.Context, groupID, userID string) error {
	ytUserID := userID
	if !isYouTrackEntityID(userID) {
		user, err := c.GetUserByID(ctx, userID)
		if IsNotFoundError(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to remove user from group: failed to resolve user %q: %w", userID, err)
		}
		ytUserID = user.ID
	}

	endpoint := fmt.Sprintf(groupOwnUserPathFormat, c.HostURL, youtrackGroupsAPIPath, url.PathEscape(groupID), url.PathEscape(ytUserID))
	req, err := http.NewRequestWithContext(ctx, httpMethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("failed to create remove user from group request: %w", err)
	}

	if _, err := c.doRequest(req); err != nil && !IsNotFoundError(err) {
		return fmt.Errorf("failed to remove user from group: %w", err)
	}

	return nil
}
