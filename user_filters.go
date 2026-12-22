package centreon

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
)

// UserFilter represents a Centreon user filter.
type UserFilter struct {
	ID       int              `json:"id"`
	Name     string           `json:"name"`
	Criteria []FilterCriteria `json:"criterias"` // server key is plural on 25.10.x
	Order    int              `json:"order"`
}

// FilterCriteria represents a single criterion in a user filter. The fields were
// checked live on Centreon Web 25.10.20 and 26.10.2.
type FilterCriteria struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Value is a string, an integer, an object, an array or null. The server
	// refuses a boolean with HTTP 500.
	Value      any    `json:"value"`
	ObjectType string `json:"object_type,omitzero"`
	// SearchData is nil when the criterion has none. Update replaces the whole
	// filter, so leaving it out there erases what was stored.
	SearchData *FilterSearchData `json:"search_data,omitzero"`
}

// FilterSearchData is the search data stored with a criterion.
type FilterSearchData struct {
	Field string `json:"field"`
	ID    string `json:"id"`
	Type  string `json:"type"`
	// Values holds the selected values. The server requires the keys "id" (a
	// string), "value" (a string) and "valueId" (an integer) in each, and stores
	// any other key as it is.
	Values []map[string]any `json:"values"`
}

// MarshalJSON writes nil Values as an empty array, because the server refuses
// null.
func (d FilterSearchData) MarshalJSON() ([]byte, error) {
	type wire FilterSearchData // without this method, which would call itself
	d.Values = nilToEmpty(d.Values)
	return json.Marshal(wire(d))
}

// CreateUserFilterRequest is the request body for creating a user filter.
type CreateUserFilterRequest struct {
	Name     string           `json:"name"`
	Criteria []FilterCriteria `json:"criterias"`
}

// UpdateUserFilterRequest is the request body for replacing a user filter (PUT).
type UpdateUserFilterRequest struct {
	Name     string           `json:"name"`
	Criteria []FilterCriteria `json:"criterias"`
}

// PatchUserFilterRequest reorders a user filter within the events-view list.
// On Centreon 25.10.x the PATCH /users/filters/events-view/{id} route is a
// reorder operation: it requires "order" and forbids "name". To rename a
// filter, use Update (PUT).
type PatchUserFilterRequest struct {
	Order int `json:"order"`
}

// UserFilterService provides user filter operations.
type UserFilterService struct {
	client *Client
}

// List returns a paginated list of user filters.
func (s *UserFilterService) List(ctx context.Context, opts ...ListOption) (*ListResponse[UserFilter], error) {
	var resp ListResponse[UserFilter]
	err := s.client.list(ctx, "/users/filters/events-view", opts, &resp)
	return &resp, err
}

// All returns an iterator over all user filters.
func (s *UserFilterService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*UserFilter, error] {
	return all(ctx, s.List, opts)
}

// Get returns the user filter with the given ID.
func (s *UserFilterService) Get(ctx context.Context, id int) (*UserFilter, error) {
	var uf UserFilter
	if err := s.client.get(ctx, fmt.Sprintf("/users/filters/events-view/%d", id), &uf); err != nil {
		return nil, err
	}
	return &uf, nil
}

// Create creates a new user filter and returns its ID.
func (s *UserFilterService) Create(ctx context.Context, req CreateUserFilterRequest) (int, error) {
	req.Criteria = nilToEmpty(req.Criteria)
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, "/users/filters/events-view", req, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update replaces an existing user filter using PUT.
func (s *UserFilterService) Update(ctx context.Context, id int, req UpdateUserFilterRequest) error {
	req.Criteria = nilToEmpty(req.Criteria)
	return s.client.put(ctx, fmt.Sprintf("/users/filters/events-view/%d", id), req)
}

// Patch reorders a user filter within the events-view list using PATCH.
// On Centreon 25.10.x this route only reorders (it requires "order" and rejects
// "name"); use Update to rename a filter.
func (s *UserFilterService) Patch(ctx context.Context, id int, req PatchUserFilterRequest) error {
	return s.client.patch(ctx, fmt.Sprintf("/users/filters/events-view/%d", id), req)
}

// Delete deletes a user filter by ID.
func (s *UserFilterService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf("/users/filters/events-view/%d", id))
}
