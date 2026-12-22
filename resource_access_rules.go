package centreon

import (
	"context"
	"errors"
	"fmt"
	"iter"
)

const resourceAccessRulesPath = "/administration/resource-access/rules"

// ResourceAccessRule is a row of ResourceAccessRuleService.List. Get returns the
// contacts and the dataset filters too, as a ResourceAccessRuleDetail.
type ResourceAccessRule struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsEnabled   bool   `json:"is_enabled"`
}

// ResourceAccessRuleDetail is the full rule returned by
// ResourceAccessRuleService.Get: the contacts and contact groups in it may see
// the resources its dataset filters select. ToUpdateRequest converts it for an
// update.
type ResourceAccessRuleDetail struct {
	ID             int                             `json:"id"`
	Name           string                          `json:"name"`
	Description    string                          `json:"description"`
	IsEnabled      bool                            `json:"is_enabled"`
	Contacts       ResourceAccessRuleContacts      `json:"contacts"`
	ContactGroups  ResourceAccessRuleContactGroups `json:"contact_groups"`
	DatasetFilters []DatasetFilter                 `json:"dataset_filters"`
}

// ResourceAccessRuleContacts lists the contacts of a rule. When All is true the
// rule applies to every contact, and Values still holds the ones stored with it.
type ResourceAccessRuleContacts struct {
	Values []ResourceAccessRuleContact `json:"values"`
	All    bool                        `json:"all"`
}

// ResourceAccessRuleContact is a contact of a rule. The API gives its alias, not
// its name.
type ResourceAccessRuleContact struct {
	ID    int    `json:"id"`
	Alias string `json:"alias"`
}

// ResourceAccessRuleContactGroups lists the contact groups of a rule. All works
// as in ResourceAccessRuleContacts.
type ResourceAccessRuleContactGroups struct {
	Values []NamedRef `json:"values"`
	All    bool       `json:"all"`
}

// DatasetFilter selects resources by type, and may hold another filter in it.
// DatasetFilterRequest describes the types, what an empty Resources means, and
// what a nested filter gives access to, which is not the overlap of the two.
//
// An object deleted after the rule was written stays in Resources with an empty
// Name (checked live on Centreon 25.10.20 and 26.10.2).
type DatasetFilter struct {
	Type          string         `json:"type"`
	Resources     []NamedRef     `json:"resources"`
	DatasetFilter *DatasetFilter `json:"dataset_filter"`
}

// ResourceAccessRuleTargets says which contacts, or which contact groups, a rule
// applies to: the ones in IDs, or every one when All is true.
type ResourceAccessRuleTargets struct {
	IDs []int `json:"ids"`
	All bool  `json:"all"`
}

// DatasetFilterRequest is the write form of a DatasetFilter.
//
// A nested filter does not narrow the one around it. The server gives access to
// what the innermost filter selects, and stores the filters around it without
// applying them. Only when the innermost filter and the one directly around it
// both have a group or category type does it link the objects of both. So a
// hostgroup filter with a nested host filter whose Resources is empty gives
// access to every host, not to the hosts of the group. To give access to the
// hosts of a group, use the hostgroup filter alone. (Checked in the database of
// Centreon 25.10.20 and 26.10.2; AddRule.php:286-330 in 25.10.20.)
//
// Type is one of these. A nested filter must have a type listed after the arrow:
//
//	all               every resource, takes no Resources and no nested filter
//	hostgroup         -> host, host_category, servicegroup, service_category, service
//	host_category     -> host, hostgroup, servicegroup, service_category, service
//	host              -> servicegroup, service_category, service
//	servicegroup      -> service_category, service
//	service_category  -> servicegroup, service
//	meta_service, image_folder, service
//
// Centreon 25.10.20 and 26.10.2 list the type service but refuse the ID of every
// service with HTTP 500 (checked live).
type DatasetFilterRequest struct {
	Type string `json:"type"`
	// Resources holds the IDs of the selected objects. An empty slice selects
	// every object of the type for host, hostgroup, servicegroup and
	// image_folder, and is refused by the server for the other types except all.
	// A nil slice is an error unless Type is "all", so that a forgotten list does
	// not give access to everything.
	Resources     []int                 `json:"resources"`
	DatasetFilter *DatasetFilterRequest `json:"dataset_filter"`
}

// CreateResourceAccessRuleRequest is the request body for creating a rule. It
// needs at least one contact, contact group or All flag, and at least one
// dataset filter. The server trims Name and replaces its spaces with
// underscores. IsEnabled is always sent, so leaving it out creates a disabled
// rule.
type CreateResourceAccessRuleRequest struct {
	Name           string                    `json:"name"`
	Description    string                    `json:"description"`
	IsEnabled      bool                      `json:"is_enabled"`
	Contacts       ResourceAccessRuleTargets `json:"contacts"`
	ContactGroups  ResourceAccessRuleTargets `json:"contact_groups"`
	DatasetFilters []DatasetFilterRequest    `json:"dataset_filters"`
}

// UpdateResourceAccessRuleRequest is the request body for replacing a rule (PUT).
// Every field is sent, so set each one you want to keep;
// ResourceAccessRuleDetail.ToUpdateRequest fills them from a rule that was read.
// The rules for the fields are those of CreateResourceAccessRuleRequest.
type UpdateResourceAccessRuleRequest struct {
	Name           string                    `json:"name"`
	Description    string                    `json:"description"`
	IsEnabled      bool                      `json:"is_enabled"`
	Contacts       ResourceAccessRuleTargets `json:"contacts"`
	ContactGroups  ResourceAccessRuleTargets `json:"contact_groups"`
	DatasetFilters []DatasetFilterRequest    `json:"dataset_filters"`
}

// PatchResourceAccessRuleRequest changes single fields of a rule (PATCH). A nil
// field is left alone, and a pointer to "" clears Description. The route takes
// no other fields.
type PatchResourceAccessRuleRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	IsEnabled   *bool   `json:"is_enabled,omitempty"`
}

// ToUpdateRequest converts a rule from ResourceAccessRuleService.Get into the
// request that replaces it with the same content, for changing part of it.
//
// It keeps the IDs of objects that no longer exist, and Update refuses those
// with HTTP 500. Take such an ID out of Resources before the update.
//
// When it is the last ID of a filter, replace the whole entry in DatasetFilters
// with one that selects what the rule should still give access to. Leaving
// Resources empty can select every object of the type, removing only that filter
// can give more or less access than before, because the innermost filter is the
// one that counts (see DatasetFilterRequest), and removing the entry takes away
// what its other filters gave. The server refuses a rule with no entry left.
func (r *ResourceAccessRuleDetail) ToUpdateRequest() *UpdateResourceAccessRuleRequest {
	contactIDs := make([]int, len(r.Contacts.Values))
	for i, c := range r.Contacts.Values {
		contactIDs[i] = c.ID
	}
	filters := make([]DatasetFilterRequest, len(r.DatasetFilters))
	for i := range r.DatasetFilters {
		filters[i] = *r.DatasetFilters[i].toRequest()
	}
	return &UpdateResourceAccessRuleRequest{
		Name:           r.Name,
		Description:    r.Description,
		IsEnabled:      r.IsEnabled,
		Contacts:       ResourceAccessRuleTargets{IDs: contactIDs, All: r.Contacts.All},
		ContactGroups:  ResourceAccessRuleTargets{IDs: namedRefIDs(r.ContactGroups.Values), All: r.ContactGroups.All},
		DatasetFilters: filters,
	}
}

// toRequest converts f and the filters nested in it; nil stays nil.
func (f *DatasetFilter) toRequest() *DatasetFilterRequest {
	if f == nil {
		return nil
	}
	req := &DatasetFilterRequest{Type: f.Type, DatasetFilter: f.DatasetFilter.toRequest()}
	// A nil Resources stays nil, so that Update refuses it. The server never
	// sends one.
	if f.Resources != nil {
		req.Resources = namedRefIDs(f.Resources)
	}
	return req
}

// datasetFilterAll is the filter type that selects every resource.
const datasetFilterAll = "all"

// datasetFilterBodies returns a copy of filters that is safe to send: no slice
// in it is null, which the API rejects at every level. A nil Resources is an
// error except for the type all, because an empty one can select everything.
func datasetFilterBodies(filters []DatasetFilterRequest) ([]DatasetFilterRequest, error) {
	out := make([]DatasetFilterRequest, len(filters))
	for i := range filters {
		body, err := filters[i].body()
		if err != nil {
			return nil, err
		}
		out[i] = *body
	}
	return out, nil
}

// body is datasetFilterBodies for one filter and the ones nested in it.
func (f *DatasetFilterRequest) body() (*DatasetFilterRequest, error) {
	if f.Resources == nil && f.Type != datasetFilterAll {
		return nil, fmt.Errorf("centreon: dataset filter of type %q has nil Resources; list the IDs, or pass an empty slice to ask for every object of the type", f.Type)
	}
	out := *f
	out.Resources = nilToEmpty(f.Resources)
	if f.DatasetFilter != nil {
		nested, err := f.DatasetFilter.body()
		if err != nil {
			return nil, err
		}
		out.DatasetFilter = nested
	}
	return &out, nil
}

// ResourceAccessRuleService manages resource access rules
// (/administration/resource-access/rules), which give contacts and contact
// groups access to sets of resources.
//
// The routes exist only when the resource_access_management feature flag is on,
// which PlatformService.Features reports. Without it every request fails with an
// error that satisfies IsRouteNotFound. Checked live on Centreon 25.10.20 and
// 26.10.2 with an administrator's token.
type ResourceAccessRuleService struct {
	client *Client
}

// List returns a paginated list of rules. The server searches on name and
// description and sorts on them; it refuses a search on another field and
// ignores a sort on one.
func (s *ResourceAccessRuleService) List(ctx context.Context, opts ...ListOption) (*ListResponse[ResourceAccessRule], error) {
	var resp ListResponse[ResourceAccessRule]
	err := s.client.list(ctx, resourceAccessRulesPath, opts, &resp)
	return &resp, err
}

// All returns an iterator over all rules.
func (s *ResourceAccessRuleService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*ResourceAccessRule, error] {
	return all(ctx, s.List, opts)
}

// Get returns the rule with the given ID, including its contacts, contact groups
// and dataset filters.
func (s *ResourceAccessRuleService) Get(ctx context.Context, id int) (*ResourceAccessRuleDetail, error) {
	var r ResourceAccessRuleDetail
	if err := s.client.get(ctx, fmt.Sprintf(resourceAccessRulesPath+"/%d", id), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Create creates a rule and returns its ID. A dataset filter with nil Resources
// is an error and nothing is sent, see DatasetFilterRequest. A name that is
// already used is an *APIError with HTTP 409.
func (s *ResourceAccessRuleService) Create(ctx context.Context, req *CreateResourceAccessRuleRequest) (int, error) {
	if req == nil {
		return 0, errors.New("centreon: nil CreateResourceAccessRuleRequest")
	}
	filters, err := datasetFilterBodies(req.DatasetFilters)
	if err != nil {
		return 0, err
	}
	// Normalize on a copy so the caller's request is left unmodified.
	body := *req
	body.Contacts.IDs = nilToEmpty(body.Contacts.IDs)
	body.ContactGroups.IDs = nilToEmpty(body.ContactGroups.IDs)
	body.DatasetFilters = filters
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, resourceAccessRulesPath, &body, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update replaces the rule with the given ID (PUT). An empty Description clears
// it. Errors are those of Create. The request carries no version check, so a
// change made between a Get and the Update is lost. Use Patch to change only the
// name, the description or the enabled state.
func (s *ResourceAccessRuleService) Update(ctx context.Context, id int, req *UpdateResourceAccessRuleRequest) error {
	if req == nil {
		return errors.New("centreon: nil UpdateResourceAccessRuleRequest")
	}
	filters, err := datasetFilterBodies(req.DatasetFilters)
	if err != nil {
		return err
	}
	// Normalize on a copy so the caller's request is left unmodified.
	body := *req
	body.Contacts.IDs = nilToEmpty(body.Contacts.IDs)
	body.ContactGroups.IDs = nilToEmpty(body.ContactGroups.IDs)
	body.DatasetFilters = filters
	return s.client.put(ctx, fmt.Sprintf(resourceAccessRulesPath+"/%d", id), &body)
}

// Patch changes the name, the description or the enabled state of a rule and
// leaves the rest alone.
func (s *ResourceAccessRuleService) Patch(ctx context.Context, id int, req PatchResourceAccessRuleRequest) error {
	return s.client.patch(ctx, fmt.Sprintf(resourceAccessRulesPath+"/%d", id), req)
}

// Delete deletes a rule by ID.
func (s *ResourceAccessRuleService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf(resourceAccessRulesPath+"/%d", id))
}

// DeleteMany deletes the rules with the given IDs. With no IDs it returns an
// error before sending any request.
//
// The server answers HTTP 200 with one entry per requested ID, and DeleteMany
// always returns all of them; an entry's ID is the rule its Href names. Entry
// statuses are 204 for a deleted rule, 404 for a rule that does not exist and
// 500 for a failure (DeleteRulesPresenter.php:78-85 in Centreon 25.10.20). When
// any entry is not 2xx the error is a *BulkError listing those entries, so a nil
// error means every rule was deleted.
func (s *ResourceAccessRuleService) DeleteMany(ctx context.Context, ids ...int) ([]BulkResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("centreon: no resource access rule IDs to delete")
	}
	// This route names the rule under "self" where the other bulk routes use
	// "href".
	var resp struct {
		Results []struct {
			Self    string `json:"self"`
			Status  int    `json:"status"`
			Message string `json:"message"`
		} `json:"results"`
	}
	if err := s.client.post(ctx, resourceAccessRulesPath+"/_delete", idsRequest{ids}, &resp); err != nil {
		return nil, err
	}
	results := make([]BulkResult, len(resp.Results))
	for i, e := range resp.Results {
		results[i] = BulkResult{Href: e.Self, Status: e.Status, Message: e.Message}
	}
	return results, finishBulk("delete resource access rules", results, idFromPath)
}
