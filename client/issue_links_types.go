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
	issueLinkTypesAPIPath    = "api/issueLinkTypes"
	issueLinkTypeFieldsParam = "fields=id,name,sourceToTarget,targetToSource,directed,aggregation,readOnly,localizedName,localizedSourceToTarget,localizedTargetToSource,$type"
	allIssueLinkTypesPath    = pathWithFieldsFormat
	issueLinkTypePagePath    = "%s/%s?%s&$top=%d&$skip=%d"
	issueLinkTypePageSize    = 100
	// resourceByIDWithFieldsFormat addresses a single entity by ID with a
	// fields query: host, API path, ID, query. It is shared by several
	// resources rather than specific to issue link types.
	resourceByIDWithFieldsFormat = "%s/%s/%s?%s"

	errMarshalIssueLinkType         = "failed to marshal issue link type: %w"
	errGetIssueLinkTypes            = "failed to get issue link types: %w"
	errCreateGetIssueLinkTypesReq   = "failed to create get issue link types request: %w"
	errUnmarshalIssueLinkTypesReply = "failed to unmarshal issue link types response: %w"
)

// IssueLinkType represents a YouTrack issue link type.
type IssueLinkType struct {
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	SourceToTarget string `json:"sourceToTarget,omitempty"`
	TargetToSource string `json:"targetToSource,omitempty"`
	// Directed and Aggregation are left out of the JSON when false, so that
	// UpdateIssueLinkType with a partial struct keeps them. Use
	// ReplaceIssueLinkType to turn either flag off.
	Directed                bool   `json:"directed,omitempty"`
	Aggregation             bool   `json:"aggregation,omitempty"`
	ReadOnly                bool   `json:"readOnly,omitempty"`
	LocalizedName           string `json:"localizedName,omitempty"`
	LocalizedSourceToTarget string `json:"localizedSourceToTarget,omitempty"`
	LocalizedTargetToSource string `json:"localizedTargetToSource,omitempty"`
	Type                    string `json:"$type,omitempty"`
}

// issueLinkTypeWritePayload is the body of a write that sends the whole link
// type: unlike IssueLinkType, it keeps directed and aggregation when false.
type issueLinkTypeWritePayload struct {
	Name                    string `json:"name,omitempty"`
	SourceToTarget          string `json:"sourceToTarget,omitempty"`
	TargetToSource          string `json:"targetToSource,omitempty"`
	Directed                bool   `json:"directed"`
	Aggregation             bool   `json:"aggregation"`
	LocalizedName           string `json:"localizedName,omitempty"`
	LocalizedSourceToTarget string `json:"localizedSourceToTarget,omitempty"`
	LocalizedTargetToSource string `json:"localizedTargetToSource,omitempty"`
}

func newIssueLinkTypeWritePayload(t IssueLinkType) issueLinkTypeWritePayload {
	return issueLinkTypeWritePayload{
		Name:                    t.Name,
		SourceToTarget:          t.SourceToTarget,
		TargetToSource:          t.TargetToSource,
		Directed:                t.Directed,
		Aggregation:             t.Aggregation,
		LocalizedName:           t.LocalizedName,
		LocalizedSourceToTarget: t.LocalizedSourceToTarget,
		LocalizedTargetToSource: t.LocalizedTargetToSource,
	}
}

// GetAllIssueLinkTypes returns all issue link types.
func (c *Client) GetAllIssueLinkTypes(ctx context.Context) ([]IssueLinkType, error) {
	req, err := http.NewRequestWithContext(ctx, httpMethodGet,
		fmt.Sprintf(allIssueLinkTypesPath, c.HostURL, issueLinkTypesAPIPath, issueLinkTypeFieldsParam), nil)
	if err != nil {
		return nil, fmt.Errorf(errCreateGetIssueLinkTypesReq, err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf(errGetIssueLinkTypes, err)
	}

	var issueLinkTypes []IssueLinkType
	if err := json.Unmarshal(body, &issueLinkTypes); err != nil {
		return nil, fmt.Errorf(errUnmarshalIssueLinkTypesReply, err)
	}

	return issueLinkTypes, nil
}

// GetIssueLinkTypeByName returns the issue link type whose name is exactly
// name. It pages through every link type, so an instance with more than one
// page of them is searched completely. Unlike the bundle lookups, a name that
// differs only in case is not a match, because callers take the result over
// (and update it): the error satisfies IsNotFound when there is no exact match.
func (c *Client) GetIssueLinkTypeByName(ctx context.Context, name string) (*IssueLinkType, error) {
	match, err := lookupByNamePaginated(ctx, issueLinkTypePageSize, name, c.getIssueLinkTypePage, issueLinkTypeName)
	if err != nil {
		return nil, fmt.Errorf(errGetIssueLinkTypes, err)
	}
	if match == nil || match.Name != name {
		return nil, notFoundf("issue link type with name %q", name)
	}

	return match, nil
}

func issueLinkTypeName(t IssueLinkType) string { return t.Name }

func (c *Client) getIssueLinkTypePage(ctx context.Context, skip int) ([]IssueLinkType, error) {
	return fetchAndDecodePage(
		ctx,
		c,
		pageFetchConfig{
			PathFormat: issueLinkTypePagePath,
			HostURL:    c.HostURL,
			APIPath:    issueLinkTypesAPIPath,
			Fields:     issueLinkTypeFieldsParam,
			PageSize:   issueLinkTypePageSize,
			ErrCreate:  errCreateGetIssueLinkTypesReq,
			ErrFetch:   errGetIssueLinkTypes,
		},
		skip,
		func(body []byte) ([]IssueLinkType, error) {
			var items []IssueLinkType
			if err := json.Unmarshal(body, &items); err != nil {
				return nil, fmt.Errorf(errUnmarshalIssueLinkTypesReply, err)
			}

			return items, nil
		},
	)
}

// GetIssueLinkTypeByID returns a specific issue link type by ID.
func (c *Client) GetIssueLinkTypeByID(ctx context.Context, id string) (*IssueLinkType, error) {
	req, err := http.NewRequestWithContext(ctx, httpMethodGet,
		fmt.Sprintf(resourceByIDWithFieldsFormat, c.HostURL, issueLinkTypesAPIPath, url.PathEscape(id), issueLinkTypeFieldsParam), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get issue link type request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get issue link type: %w", err)
	}

	var issueLinkType IssueLinkType
	if err := json.Unmarshal(body, &issueLinkType); err != nil {
		return nil, fmt.Errorf("failed to unmarshal issue link type response: %w", err)
	}

	return &issueLinkType, nil
}

// CreateIssueLinkType creates a new issue link type. It sends directed and
// aggregation even when false, so the link type gets exactly the given flags.
func (c *Client) CreateIssueLinkType(ctx context.Context, issueLinkType IssueLinkType) (*IssueLinkType, error) {
	rb, err := json.Marshal(newIssueLinkTypeWritePayload(issueLinkType))
	if err != nil {
		return nil, fmt.Errorf(errMarshalIssueLinkType, err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost,
		fmt.Sprintf(allIssueLinkTypesPath, c.HostURL, issueLinkTypesAPIPath, issueLinkTypeFieldsParam), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create create issue link type request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create issue link type: %w", err)
	}

	var created IssueLinkType
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, fmt.Errorf("failed to unmarshal created issue link type: %w", err)
	}

	return &created, nil
}

// UpdateIssueLinkType updates an existing issue link type by ID. Fields left at
// their zero value are not sent, so YouTrack keeps them: a partial struct
// changes only what it sets, and directed or aggregation can be turned on but
// never off. Use ReplaceIssueLinkType to set both flags exactly.
func (c *Client) UpdateIssueLinkType(ctx context.Context, id string, issueLinkType IssueLinkType) (*IssueLinkType, error) {
	return c.writeIssueLinkType(ctx, id, IssueLinkType{
		Name:                    issueLinkType.Name,
		SourceToTarget:          issueLinkType.SourceToTarget,
		TargetToSource:          issueLinkType.TargetToSource,
		Directed:                issueLinkType.Directed,
		Aggregation:             issueLinkType.Aggregation,
		LocalizedName:           issueLinkType.LocalizedName,
		LocalizedSourceToTarget: issueLinkType.LocalizedSourceToTarget,
		LocalizedTargetToSource: issueLinkType.LocalizedTargetToSource,
	})
}

// ReplaceIssueLinkType updates an existing issue link type by ID and always
// sends directed and aggregation, so false turns a flag off. Empty strings are
// still not sent. Pass the complete desired link type, for example one read
// with GetIssueLinkTypeByID and then changed: a bare struct turns both flags off.
func (c *Client) ReplaceIssueLinkType(ctx context.Context, id string, issueLinkType IssueLinkType) (*IssueLinkType, error) {
	return c.writeIssueLinkType(ctx, id, newIssueLinkTypeWritePayload(issueLinkType))
}

func (c *Client) writeIssueLinkType(ctx context.Context, id string, payload any) (*IssueLinkType, error) {
	rb, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf(errMarshalIssueLinkType, err)
	}

	req, err := http.NewRequestWithContext(ctx, httpMethodPost,
		fmt.Sprintf(resourceByIDWithFieldsFormat, c.HostURL, issueLinkTypesAPIPath, url.PathEscape(id), issueLinkTypeFieldsParam), bytes.NewReader(rb))
	if err != nil {
		return nil, fmt.Errorf("failed to create update issue link type request: %w", err)
	}

	body, err := c.doRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update issue link type: %w", err)
	}

	var updated IssueLinkType
	if err := json.Unmarshal(body, &updated); err != nil {
		return nil, fmt.Errorf("failed to unmarshal updated issue link type: %w", err)
	}

	return &updated, nil
}

// DeleteIssueLinkType deletes a specific issue link type by ID.
func (c *Client) DeleteIssueLinkType(ctx context.Context, id string) error {
	return deleteByID(ctx, c, id, deleteConfig{
		APIPath:   issueLinkTypesAPIPath,
		ErrCreate: "failed to create delete issue link type request: %w",
		ErrFetch:  "failed to delete issue link type: %w",
	})
}
