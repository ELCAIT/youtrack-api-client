package youtrack

import (
	"context"
	"net/url"
)

// Helpdesk customer groups (YouTrack 2026.2+).
//
// A customer group is a group created with NestedGroup.IsCustomerGroup set. A
// helpdesk project lists the customer groups its tickets can be shared with in
// its catalog (the UI's "Customer groups" tab, "allowed CC groups" in the API),
// and auto-shares new tickets of a member with the whole group when auto-share
// is on for that group.
//
// These endpoints are the ones YouTrack's web UI uses; they are not in the
// public REST API documentation. Their behaviour was checked on YouTrack 2026.2
// (build 19862) and 2026.3 (build 21046):
//   - projectID may be the project's database ID or its short name;
//   - only customer groups can be added to the catalog (400 otherwise), and
//     only groups in the catalog can be auto-shared (400 otherwise);
//   - adding a group that is already present succeeds;
//   - removing a group from the catalog also turns its auto-share off;
//   - a project that is not a helpdesk project answers writes with 403;
//   - a deleted group leaves the catalog a few seconds after the delete.
const (
	helpdeskSettingsPlugin       = "plugins"
	helpdeskSettingsSegment      = "helpDeskSettings"
	helpdeskCustomerGroupsList   = "allowedCcGroups"
	helpdeskAutoSharedGroupsList = "autoCCedGroups"
	helpdeskGroupFields          = "id,name,ringId"
	helpdeskListAll              = "-1"
)

// HelpdeskGroup is a group in a helpdesk project's customer group catalog or
// auto-share list.
type HelpdeskGroup struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	RingID string `json:"ringId,omitempty"`
}

// helpdeskGroupsURL returns the URL of a helpdesk group list of a project, or
// of one group in it when groupID is not empty.
func (c *Client) helpdeskGroupsURL(projectID, list, groupID string, query url.Values) string {
	segments := []string{projectID, helpdeskSettingsPlugin, helpdeskSettingsSegment, list}
	if groupID != "" {
		segments = append(segments, groupID)
	}

	return c.buildURL(projectsAPIPath, segments, query)
}

func (c *Client) listHelpdeskGroups(ctx context.Context, projectID, list, action string) ([]HelpdeskGroup, error) {
	if err := requireID("project", projectID); err != nil {
		return nil, err
	}

	query := fieldsQuery(helpdeskGroupFields)
	query.Set("$top", helpdeskListAll)
	groups, err := sendAndDecode[[]HelpdeskGroup](ctx, c, httpMethodGet, c.helpdeskGroupsURL(projectID, list, "", query), nil, action)
	if err != nil {
		return nil, err
	}

	return *groups, nil
}

func (c *Client) addHelpdeskGroup(ctx context.Context, projectID, list, groupID, action string) error {
	if err := requireID("project", projectID); err != nil {
		return err
	}
	if err := requireID(groupIDKind, groupID); err != nil {
		return err
	}

	endpoint := c.helpdeskGroupsURL(projectID, list, "", fieldsQuery(helpdeskGroupFields))
	_, err := sendJSON(ctx, c, httpMethodPost, endpoint, HelpdeskGroup{ID: groupID}, action)
	return err
}

// removeHelpdeskGroup removes a group from a helpdesk list. A group that is not
// in the list, or no longer exists, is not an error.
func (c *Client) removeHelpdeskGroup(ctx context.Context, projectID, list, groupID, action string) error {
	if err := requireID("project", projectID); err != nil {
		return err
	}
	if err := requireID(groupIDKind, groupID); err != nil {
		return err
	}

	_, err := sendJSON(ctx, c, httpMethodDelete, c.helpdeskGroupsURL(projectID, list, groupID, nil), nil, action)
	if IsNotFoundError(err) {
		return nil
	}

	return err
}

// ListHelpdeskCustomerGroups returns the customer groups in the catalog of a
// helpdesk project. A project that is not a helpdesk project has none.
func (c *Client) ListHelpdeskCustomerGroups(ctx context.Context, projectID string) ([]HelpdeskGroup, error) {
	return c.listHelpdeskGroups(ctx, projectID, helpdeskCustomerGroupsList, "list helpdesk customer groups")
}

// AddHelpdeskCustomerGroup adds a customer group to the catalog of a helpdesk
// project. Adding a group that is already in the catalog succeeds.
func (c *Client) AddHelpdeskCustomerGroup(ctx context.Context, projectID, groupID string) error {
	return c.addHelpdeskGroup(ctx, projectID, helpdeskCustomerGroupsList, groupID, "add helpdesk customer group")
}

// RemoveHelpdeskCustomerGroup removes a customer group from the catalog of a
// helpdesk project, which also turns its auto-share off. Removing a group that
// is not in the catalog succeeds.
func (c *Client) RemoveHelpdeskCustomerGroup(ctx context.Context, projectID, groupID string) error {
	return c.removeHelpdeskGroup(ctx, projectID, helpdeskCustomerGroupsList, groupID, "remove helpdesk customer group")
}

// ListHelpdeskAutoSharedGroups returns the customer groups of a helpdesk
// project that new tickets of their members are shared with automatically.
func (c *Client) ListHelpdeskAutoSharedGroups(ctx context.Context, projectID string) ([]HelpdeskGroup, error) {
	return c.listHelpdeskGroups(ctx, projectID, helpdeskAutoSharedGroupsList, "list helpdesk auto-shared groups")
}

// EnableHelpdeskAutoShare turns auto-share on for a customer group of a
// helpdesk project. The group must already be in the project's catalog (see
// AddHelpdeskCustomerGroup). Enabling it again succeeds.
func (c *Client) EnableHelpdeskAutoShare(ctx context.Context, projectID, groupID string) error {
	return c.addHelpdeskGroup(ctx, projectID, helpdeskAutoSharedGroupsList, groupID, "enable helpdesk auto-share")
}

// DisableHelpdeskAutoShare turns auto-share off for a customer group of a
// helpdesk project. Disabling it when it is already off succeeds.
func (c *Client) DisableHelpdeskAutoShare(ctx context.Context, projectID, groupID string) error {
	return c.removeHelpdeskGroup(ctx, projectID, helpdeskAutoSharedGroupsList, groupID, "disable helpdesk auto-share")
}
