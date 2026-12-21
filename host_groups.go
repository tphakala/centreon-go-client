package centreon

import (
	"context"
	"errors"
	"fmt"
	"iter"
)

// HostGroup represents a Centreon host group configuration resource.
type HostGroup struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Alias       string `json:"alias,omitzero"`
	IsActivated bool   `json:"is_activated"`
}

// CreateHostGroupRequest is the request body for creating a host group.
type CreateHostGroupRequest struct {
	Name  string `json:"name"`
	Alias string `json:"alias,omitzero"`
}

// UpdateHostGroupRequest is the request body for updating a host group (PUT).
type UpdateHostGroupRequest struct {
	Name  string `json:"name"`
	Alias string `json:"alias,omitzero"`
}

// HostGroupService provides host group configuration operations.
type HostGroupService struct {
	client *Client
}

// List returns a paginated list of host groups.
func (s *HostGroupService) List(ctx context.Context, opts ...ListOption) (*ListResponse[HostGroup], error) {
	var resp ListResponse[HostGroup]
	err := s.client.list(ctx, "/configuration/hosts/groups", opts, &resp)
	return &resp, err
}

// All returns an iterator over all host groups.
func (s *HostGroupService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*HostGroup, error] {
	return all(ctx, s.List, opts)
}

// Get returns the host group with the given ID using a direct GET request.
func (s *HostGroupService) Get(ctx context.Context, id int) (*HostGroup, error) {
	var hg HostGroup
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/hosts/groups/%d", id), &hg); err != nil {
		return nil, err
	}
	return &hg, nil
}

// Create creates a new host group and returns its ID.
func (s *HostGroupService) Create(ctx context.Context, req CreateHostGroupRequest) (int, error) {
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, "/configuration/hosts/groups", req, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update replaces an existing host group using PUT.
func (s *HostGroupService) Update(ctx context.Context, id int, req UpdateHostGroupRequest) error {
	return s.client.put(ctx, fmt.Sprintf("/configuration/hosts/groups/%d", id), req)
}

// Delete deletes a host group by ID.
func (s *HostGroupService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf("/configuration/hosts/groups/%d", id))
}

// DeleteMany deletes the host groups with the given IDs. With no IDs it returns
// an error before sending any request.
//
// The server answers HTTP 200 with one entry per requested ID, in request order,
// and DeleteMany always returns all of them; an entry's ID is the group its
// href, an API path, names. Entry statuses are 204 for a deleted group, 404 for
// a group that does not exist and 500 for a failure
// (BulkHostGroupsStatusResponseNormalizer.php:102-107 in Centreon 25.10.20).
// When any entry is not 2xx the error is a *BulkError listing those entries, so
// a nil error means every group was deleted. A 404 entry also covers a group
// deleted by an earlier call, so repeating a call fails.
func (s *HostGroupService) DeleteMany(ctx context.Context, ids ...int) ([]BulkResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("centreon: no host group IDs to delete")
	}
	return s.client.postBulk(ctx, "/configuration/hosts/groups/_delete", "delete host groups", idsRequest{ids}, idFromPath)
}

// Duplicate copies each host group with the given IDs count times. With no IDs
// or a count below 1 it returns an error before sending any request.
//
// The server answers HTTP 200 with one entry per requested ID, and Duplicate
// always returns all of them. An entry's ID is the source group its href names;
// the response does not say which groups are the copies. When any entry is not
// 2xx the error is a *BulkError listing those entries, so a nil error means
// every group was copied. Entry statuses are 204 for a copied group and 404 for
// a group that does not exist (live, Centreon 25.10.20).
//
// Checked live on Centreon 25.10.20: a copy is named "<name>_<n>" with the
// smallest n from 1 that is not taken, and keeps the source's alias and host
// links. To find the copies one call made, compare the groups listed before
// and after it; a search on the name also returns earlier copies. Calling
// Duplicate again makes further copies. The server copies one group at a time
// with no transaction (DuplicateHostGroups.php:61-111 in Centreon 25.10.20), so
// an entry that fails may leave some of its copies behind.
func (s *HostGroupService) Duplicate(ctx context.Context, ids []int, count int) ([]BulkResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("centreon: no host group IDs to duplicate")
	}
	if count < 1 {
		return nil, fmt.Errorf("centreon: duplicate count %d, want 1 or more", count)
	}
	return s.client.postBulk(ctx, "/configuration/hosts/groups/_duplicate", "duplicate host groups", struct {
		IDs          []int `json:"ids"`
		NbDuplicates int   `json:"nb_duplicates"`
	}{ids, count}, idFromPath)
}
