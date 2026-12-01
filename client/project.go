// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package youtrack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

const (
	projectsAPIPath    = "api/admin/projects"
	projectFields      = "id,name,shortName,description,leader(id,login,name),archived,template,fromEmail,replyToEmail,plugins(helpDeskSettings(enabled)),$type"
	projectFieldsParam = "fields=" + projectFields

	projectCustomFieldsSubPath = "customFields"
	projectCustomFieldFields   = "fields=id,field(id,name),bundle(id,name,$type),defaultValues(id,name,$type),canBeEmpty,emptyFieldText,isPublic,$type"
	projectCustomFieldByIDFmt  = "%s/%s/%s/%s/%s?%s"
	projectCustomFieldsListFmt = "%s/%s/%s/%s?%s"

	projectTimeTrackingSubPath = "timeTrackingSettings"
	projectTimeTrackingFields  = "fields=id,enabled,estimate(id,field(id,name)),timeSpent(id,field(id,name)),$type"
	projectTimeTrackingFmt     = "%s/%s/%s/%s?%s"

	projectTemplateQueryParam = "template"

	errMarshalProject             = "failed to marshal project: %w"
	errMarshalProjectCustomField  = "failed to marshal project custom field: %w"
	errMarshalProjectTimeTracking = "failed to marshal project time tracking settings: %w"
)

// Project templates a project can be created from with CreateProjectFromTemplate.
// A template only sets the project up when it is created: it cannot be applied
// to an existing project, and only a helpdesk project can be told apart
// afterwards (Project.IsHelpdesk).
const (
	// ProjectTemplateDefault is the template CreateProject uses.
	ProjectTemplateDefault = "default"
	// ProjectTemplateScrum sets the project up for Scrum, with sprints.
	ProjectTemplateScrum = "scrum"
	// ProjectTemplateKanban sets the project up for Kanban, with stages.
	ProjectTemplateKanban = "kanban"
	// ProjectTemplateHelpdesk creates a helpdesk project, with reporters,
	// channels and customer groups. Helpdesk cannot be enabled on a project
	// created otherwise. The template attaches Priority, Type and State with
	// bundles of their own, and the Assignee field.
	ProjectTemplateHelpdesk = "helpdesk"
)

// UserRef represents a minimal reference to a YouTrack user.
type UserRef struct {
	ID    string `json:"id,omitempty"`
	Login string `json:"login,omitempty"`
	Name  string `json:"name,omitempty"`
	Type  string `json:"$type,omitempty"`
}

// Project represents a YouTrack project.
type Project struct {
	ID           string   `json:"id,omitempty"`
	Name         string   `json:"name,omitempty"`
	ShortName    string   `json:"shortName,omitempty"`
	Description  string   `json:"description,omitempty"`
	Leader       *UserRef `json:"leader,omitempty"`
	Archived     bool     `json:"archived,omitempty"`
	Template     bool     `json:"template,omitempty"`
	FromEmail    string   `json:"fromEmail,omitempty"`
	ReplyToEmail string   `json:"replyToEmail,omitempty"`
	// Plugins carries the project's helpdesk setting. It is read-only: helpdesk
	// is chosen when the project is created (ProjectTemplateHelpdesk).
	Plugins *ProjectPlugins `json:"plugins,omitempty"`
	Type    string          `json:"$type,omitempty"`
}

// ProjectPlugins holds the per-project settings of optional YouTrack features.
type ProjectPlugins struct {
	HelpDeskSettings *ProjectHelpDeskSettings `json:"helpDeskSettings,omitempty"`
}

// ProjectHelpDeskSettings tells whether a project is a helpdesk project.
type ProjectHelpDeskSettings struct {
	Enabled bool `json:"enabled"`
}

// IsHelpdesk reports whether the project is a helpdesk project.
func (p *Project) IsHelpdesk() bool {
	return p != nil && p.Plugins != nil && p.Plugins.HelpDeskSettings != nil && p.Plugins.HelpDeskSettings.Enabled
}

// ProjectCreatePayload is the request body for creating a project.
type ProjectCreatePayload struct {
	Name        string   `json:"name"`
	ShortName   string   `json:"shortName"`
	Description string   `json:"description,omitempty"`
	Leader      *UserRef `json:"leader"`
	Template    *bool    `json:"template,omitempty"`
}

// ProjectUpdatePayload is the request body for updating a project.
type ProjectUpdatePayload struct {
	Name         string   `json:"name,omitempty"`
	Description  string   `json:"description,omitempty"`
	Leader       *UserRef `json:"leader,omitempty"`
	Archived     *bool    `json:"archived,omitempty"`
	FromEmail    string   `json:"fromEmail,omitempty"`
	ReplyToEmail string   `json:"replyToEmail,omitempty"`
}

// CustomFieldIDRef is a minimal reference to a global CustomField (used in ProjectCustomField.Field).
type CustomFieldIDRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	Type string `json:"$type,omitempty"`
}

// ProjectCustomFieldValueRef is a minimal reference to a project custom field default value.
type ProjectCustomFieldValueRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	Type string `json:"$type,omitempty"`
}

// ProjectCustomField represents a custom field attached to a project.
type ProjectCustomField struct {
	ID             string                       `json:"id,omitempty"`
	Field          *CustomFieldIDRef            `json:"field,omitempty"`
	Bundle         *BundleRef                   `json:"bundle,omitempty"`
	DefaultValues  []ProjectCustomFieldValueRef `json:"defaultValues,omitempty"`
	CanBeEmpty     bool                         `json:"canBeEmpty,omitempty"`
	EmptyFieldText string                       `json:"emptyFieldText,omitempty"`
	IsPublic       bool                         `json:"isPublic,omitempty"`
	Type           string                       `json:"$type,omitempty"`
}

// ProjectCustomFieldUpsertPayload is the request body for attaching or updating a project custom field.
type ProjectCustomFieldUpsertPayload struct {
	Field          *CustomFieldIDRef            `json:"field,omitempty"`
	Bundle         *BundleRef                   `json:"bundle,omitempty"`
	DefaultValues  []ProjectCustomFieldValueRef `json:"defaultValues,omitempty"`
	CanBeEmpty     *bool                        `json:"canBeEmpty,omitempty"`
	EmptyFieldText string                       `json:"emptyFieldText,omitempty"`
	IsPublic       *bool                        `json:"isPublic,omitempty"`
	Type           string                       `json:"$type,omitempty"`
}

// ProjectCustomFieldTimeRef is a reference to a ProjectCustomField used in time tracking settings.
type ProjectCustomFieldTimeRef struct {
	ID    string            `json:"id,omitempty"`
	Field *CustomFieldIDRef `json:"field,omitempty"`
	Type  string            `json:"$type,omitempty"`
}

// ProjectTimeTrackingSettings represents the time tracking settings for a project.
type ProjectTimeTrackingSettings struct {
	ID        string                     `json:"id,omitempty"`
	Enabled   bool                       `json:"enabled,omitempty"`
	Estimate  *ProjectCustomFieldTimeRef `json:"estimate,omitempty"`
	TimeSpent *ProjectCustomFieldTimeRef `json:"timeSpent,omitempty"`
	Type      string                     `json:"$type,omitempty"`
}

// ProjectTimeTrackingUpdatePayload is the request body for updating project time tracking settings.
type ProjectTimeTrackingUpdatePayload struct {
	Enabled   bool                       `json:"enabled"`
	Estimate  *ProjectCustomFieldTimeRef `json:"estimate,omitempty"`
	TimeSpent *ProjectCustomFieldTimeRef `json:"timeSpent,omitempty"`
}

// CreateProject creates a new project in YouTrack, from the default template.
func (c *Client) CreateProject(ctx context.Context, payload ProjectCreatePayload) (*Project, error) {
	return c.CreateProjectFromTemplate(ctx, "", payload)
}

// CreateProjectFromTemplate creates a new project from one of the
// ProjectTemplate* templates; an empty template is the default one. YouTrack
// answers an unknown template with 404.
func (c *Client) CreateProjectFromTemplate(ctx context.Context, template string, payload ProjectCreatePayload) (*Project, error) {
	rb, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf(errMarshalProject, err)
	}

	query := fieldsQuery(projectFields)
	if template != "" {
		query.Set(projectTemplateQueryParam, template)
	}
	endpoint := c.buildURL(projectsAPIPath, nil, query)
	req, err := http.NewRequestWithContext(ctx, httpMethodPost, endpoint, bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create project request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create project: %w", err)
	}

	var created Project
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, fmt.Errorf("failed to unmarshal create project response: %w", err)
	}

	return &created, nil
}

// ListProjects returns projects and supports optional pagination via top/skip.
// Pass 0 for top and skip to use the default server-side pagination.
func (c *Client) ListProjects(ctx context.Context, top, skip int) ([]Project, error) {
	query := withPagination(projectFields, top, skip)
	endpoint := fmt.Sprintf(pathWithFieldsFormat, c.HostURL, projectsAPIPath, query)

	req, err := http.NewRequestWithContext(ctx, httpMethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create list projects request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list projects: %w", err)
	}

	var projects []Project
	if err := json.Unmarshal(body, &projects); err != nil {
		return nil, fmt.Errorf("failed to unmarshal projects response: %w", err)
	}

	return projects, nil
}

// GetProject reads a specific project by its entity ID.
func (c *Client) GetProject(ctx context.Context, id string) (*Project, error) {
	endpoint := fmt.Sprintf(resourceByIDWithFieldsFormat, c.HostURL, projectsAPIPath, url.PathEscape(id), projectFieldsParam)
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get project request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get project: %w", err)
	}

	var project Project
	if err := json.Unmarshal(body, &project); err != nil {
		return nil, fmt.Errorf("failed to unmarshal project response: %w", err)
	}

	return &project, nil
}

// UpdateProject updates a specific project.
func (c *Client) UpdateProject(ctx context.Context, id string, payload ProjectUpdatePayload) (*Project, error) {
	rb, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf(errMarshalProject, err)
	}

	endpoint := fmt.Sprintf(resourceByIDWithFieldsFormat, c.HostURL, projectsAPIPath, url.PathEscape(id), projectFieldsParam)
	req, err := http.NewRequestWithContext(ctx, httpMethodPost, endpoint, bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create update project request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update project: %w", err)
	}

	var updated Project
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal update project response: %w", err)
	}

	return &updated, nil
}

// DeleteProject deletes a specific project.
func (c *Client) DeleteProject(ctx context.Context, id string) error {
	endpoint := fmt.Sprintf("%s/%s/%s", c.HostURL, projectsAPIPath, url.PathEscape(id))
	req, err := http.NewRequestWithContext(ctx, httpMethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("failed to create delete project request: %w", err)
	}

	_, err = c.doRequest(req)
	if err != nil && !IsNotFoundError(err) {
		return fmt.Errorf("failed to delete project: %w", err)
	}

	return nil
}

// GetProjectCustomFields returns all custom fields attached to a project.
func (c *Client) GetProjectCustomFields(ctx context.Context, projectID string) ([]ProjectCustomField, error) {
	endpoint := fmt.Sprintf(projectCustomFieldsListFmt, c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectCustomFieldsSubPath, projectCustomFieldFields)
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get project custom fields request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get project custom fields: %w", err)
	}

	var fields []ProjectCustomField
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, fmt.Errorf("failed to unmarshal project custom fields response: %w", err)
	}

	return fields, nil
}

// GetProjectCustomFieldByName returns the project custom field attachment with the given global field name.
func (c *Client) GetProjectCustomFieldByName(ctx context.Context, projectID, fieldName string) (*ProjectCustomField, error) {
	fields, err := c.GetProjectCustomFields(ctx, projectID)
	if err != nil {
		return nil, err
	}

	for i := range fields {
		if fields[i].Field != nil && fields[i].Field.Name == fieldName {
			return &fields[i], nil
		}
	}

	return nil, notFoundf("project custom field with name %q in project %q", fieldName, projectID)
}

// GetProjectCustomField reads a specific custom field attachment in a project.
func (c *Client) GetProjectCustomField(ctx context.Context, projectID, fieldID string) (*ProjectCustomField, error) {
	endpoint := fmt.Sprintf(projectCustomFieldByIDFmt, c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectCustomFieldsSubPath, url.PathEscape(fieldID), projectCustomFieldFields)
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get project custom field request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get project custom field: %w", err)
	}

	var field ProjectCustomField
	if err := json.Unmarshal(body, &field); err != nil {
		return nil, fmt.Errorf("failed to unmarshal project custom field response: %w", err)
	}

	return &field, nil
}

// projectCustomFieldDefaultsReset is the body that clears the default values
// of a project custom field. Unlike ProjectCustomFieldUpsertPayload, it sends
// an empty defaultValues list instead of leaving the field out.
type projectCustomFieldDefaultsReset struct {
	DefaultValues []ProjectCustomFieldValueRef `json:"defaultValues"`
	Type          string                       `json:"$type,omitempty"`
}

// clearDefaultsBeforeBundleSwitch clears the default values of current when
// payload moves it to another bundle. YouTrack otherwise copies the old default
// value into the new bundle (checked on 2026.2 and 2026.3, even when the same
// request sets other default values), so a bundle managed elsewhere — a helpdesk
// project's Priority moved off the "Normal" default of its template bundle, for
// instance — would gain a value nobody asked for. current is nil when the field
// is not attached yet.
func (c *Client) clearDefaultsBeforeBundleSwitch(ctx context.Context, projectID string, current *ProjectCustomField, payload ProjectCustomFieldUpsertPayload) error {
	if current == nil || payload.Bundle == nil || current.Bundle == nil ||
		current.Bundle.ID == payload.Bundle.ID || len(current.DefaultValues) == 0 {
		return nil
	}

	reset := projectCustomFieldDefaultsReset{DefaultValues: []ProjectCustomFieldValueRef{}, Type: current.Type}
	endpoint := c.buildURL(projectsAPIPath, []string{projectID, projectCustomFieldsSubPath, current.ID}, fieldsQuery("id"))
	if _, err := sendJSON(ctx, c, httpMethodPost, endpoint, reset, "clear project custom field default values"); err != nil {
		return err
	}

	return nil
}

// attachedProjectCustomField returns the attachment of the global custom field
// fieldID to the project, or nil when it is not attached.
func (c *Client) attachedProjectCustomField(ctx context.Context, projectID, fieldID string) (*ProjectCustomField, error) {
	fields, err := c.GetProjectCustomFields(ctx, projectID)
	if err != nil {
		return nil, err
	}

	for i := range fields {
		if fields[i].Field != nil && fields[i].Field.ID == fieldID {
			return &fields[i], nil
		}
	}

	return nil, nil
}

// AddProjectCustomField attaches a custom field to a project. A field that is
// already attached, as by a project template, is updated in place: YouTrack
// keeps the attachment and its ID. When that moves the field to another
// bundle, its default values are cleared first (see UpdateProjectCustomField).
func (c *Client) AddProjectCustomField(ctx context.Context, projectID string, payload ProjectCustomFieldUpsertPayload) (*ProjectCustomField, error) {
	if payload.Bundle != nil && payload.Field != nil {
		current, err := c.attachedProjectCustomField(ctx, projectID, payload.Field.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to add project custom field: %w", err)
		}
		if err := c.clearDefaultsBeforeBundleSwitch(ctx, projectID, current, payload); err != nil {
			return nil, fmt.Errorf("failed to add project custom field: %w", err)
		}
	}

	rb, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf(errMarshalProjectCustomField, err)
	}

	endpoint := fmt.Sprintf(projectCustomFieldsListFmt, c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectCustomFieldsSubPath, projectCustomFieldFields)
	req, err := http.NewRequestWithContext(ctx, httpMethodPost, endpoint, bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create add project custom field request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to add project custom field: %w", err)
	}

	var created ProjectCustomField
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, fmt.Errorf("failed to unmarshal add project custom field response: %w", err)
	}

	return &created, nil
}

// UpdateProjectCustomField updates a custom field attachment in a project.
//
// When payload moves the field to another bundle, the field's default values
// are cleared before the switch: YouTrack would otherwise copy the old default
// value into the new bundle. The defaults in payload, if any, then apply. Values
// that issues of the project already use are still carried over by YouTrack.
func (c *Client) UpdateProjectCustomField(ctx context.Context, projectID, fieldID string, payload ProjectCustomFieldUpsertPayload) (*ProjectCustomField, error) {
	if payload.Bundle != nil {
		current, err := c.GetProjectCustomField(ctx, projectID, fieldID)
		if err != nil {
			return nil, fmt.Errorf("failed to update project custom field: %w", err)
		}
		if err := c.clearDefaultsBeforeBundleSwitch(ctx, projectID, current, payload); err != nil {
			return nil, fmt.Errorf("failed to update project custom field: %w", err)
		}
	}

	rb, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf(errMarshalProjectCustomField, err)
	}

	endpoint := fmt.Sprintf(projectCustomFieldByIDFmt, c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectCustomFieldsSubPath, url.PathEscape(fieldID), projectCustomFieldFields)
	req, err := http.NewRequestWithContext(ctx, httpMethodPost, endpoint, bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create update project custom field request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update project custom field: %w", err)
	}

	var updated ProjectCustomField
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal update project custom field response: %w", err)
	}

	return &updated, nil
}

// RemoveProjectCustomField removes a custom field attachment from a project.
func (c *Client) RemoveProjectCustomField(ctx context.Context, projectID, fieldID string) error {
	endpoint := fmt.Sprintf("%s/%s/%s/%s/%s", c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectCustomFieldsSubPath, url.PathEscape(fieldID))
	req, err := http.NewRequestWithContext(ctx, httpMethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("failed to create remove project custom field request: %w", err)
	}

	_, err = c.doRequest(req)
	if err != nil && !IsNotFoundError(err) {
		return fmt.Errorf("failed to remove project custom field: %w", err)
	}

	return nil
}

// GetProjectTimeTrackingSettings reads the time tracking settings for a project.
func (c *Client) GetProjectTimeTrackingSettings(ctx context.Context, projectID string) (*ProjectTimeTrackingSettings, error) {
	endpoint := fmt.Sprintf(projectTimeTrackingFmt, c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectTimeTrackingSubPath, projectTimeTrackingFields)
	req, err := http.NewRequestWithContext(ctx, httpMethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get project time tracking settings request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get project time tracking settings: %w", err)
	}

	var settings ProjectTimeTrackingSettings
	if err := json.Unmarshal(body, &settings); err != nil {
		return nil, fmt.Errorf("failed to unmarshal project time tracking settings response: %w", err)
	}

	return &settings, nil
}

// UpdateProjectTimeTrackingSettings updates the time tracking settings for a project.
func (c *Client) UpdateProjectTimeTrackingSettings(ctx context.Context, projectID string, payload ProjectTimeTrackingUpdatePayload) (*ProjectTimeTrackingSettings, error) {
	rb, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf(errMarshalProjectTimeTracking, err)
	}

	endpoint := fmt.Sprintf(projectTimeTrackingFmt, c.HostURL, projectsAPIPath, url.PathEscape(projectID), projectTimeTrackingSubPath, projectTimeTrackingFields)
	req, err := http.NewRequestWithContext(ctx, httpMethodPost, endpoint, bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create update project time tracking settings request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update project time tracking settings: %w", err)
	}

	var updated ProjectTimeTrackingSettings
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal update project time tracking settings response: %w", err)
	}

	return &updated, nil
}
