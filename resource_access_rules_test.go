package centreon

import (
	"errors"
	"net/http"
	"reflect"
	"testing"
)

const rulesTestPath = "/centreon/api/latest/administration/resource-access/rules"

func TestResourceAccessRuleService_List(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+rulesTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []any{map[string]any{"id": 3, "name": "rule_one", "description": "d", "is_enabled": true}},
			"meta":   map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})
	resp, err := c.ResourceAccessRules.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []ResourceAccessRule{{ID: 3, Name: "rule_one", Description: "d", IsEnabled: true}}
	if !reflect.DeepEqual(resp.Result, want) {
		t.Errorf("Result = %+v, want %+v", resp.Result, want)
	}
}

// TestResourceAccessRuleService_GetToUpdate reads a rule and writes it back. A
// filter or an All flag lost on the way would change the access the rule gives.
func TestResourceAccessRuleService_GetToUpdate(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+rulesTestPath+"/3", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": 3, "name": "rule_one", "description": "d", "is_enabled": true,
			"contacts":       map[string]any{"values": []any{map[string]any{"id": 1, "alias": "admin"}}, "all": true},
			"contact_groups": map[string]any{"values": []any{map[string]any{"id": 5, "name": "Guest"}}, "all": false},
			"dataset_filters": []any{
				map[string]any{
					"type": "hostgroup", "resources": []any{map[string]any{"id": 7, "name": "hg"}},
					"dataset_filter": map[string]any{
						"type": "host", "resources": []any{map[string]any{"id": 8, "name": "h1"}, map[string]any{"id": 9, "name": nil}},
						"dataset_filter": map[string]any{
							"type": "servicegroup", "resources": []any{}, "dataset_filter": nil,
						},
					},
				},
				map[string]any{"type": "all", "resources": []any{}, "dataset_filter": nil},
			},
		})
	})
	var body map[string]any
	mux.HandleFunc("PUT "+rulesTestPath+"/3", func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		w.WriteHeader(http.StatusNoContent)
	})

	got, err := c.ResourceAccessRules.Get(t.Context(), 3)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := &ResourceAccessRuleDetail{
		ID: 3, Name: "rule_one", Description: "d", IsEnabled: true,
		Contacts:      ResourceAccessRuleContacts{Values: []ResourceAccessRuleContact{{ID: 1, Alias: "admin"}}, All: true},
		ContactGroups: ResourceAccessRuleContactGroups{Values: []NamedRef{{ID: 5, Name: "Guest"}}},
		DatasetFilters: []DatasetFilter{
			{
				Type: "hostgroup", Resources: []NamedRef{{ID: 7, Name: "hg"}},
				DatasetFilter: &DatasetFilter{
					Type: "host", Resources: []NamedRef{{ID: 8, Name: "h1"}, {ID: 9}},
					DatasetFilter: &DatasetFilter{Type: "servicegroup", Resources: []NamedRef{}},
				},
			},
			{Type: "all", Resources: []NamedRef{}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Get = %+v, want %+v", got, want)
	}

	if err := c.ResourceAccessRules.Update(t.Context(), 3, got.ToUpdateRequest()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	// Numbers decode as float64.
	wantBody := map[string]any{
		"name": "rule_one", "description": "d", "is_enabled": true,
		"contacts":       map[string]any{"ids": []any{1.0}, "all": true},
		"contact_groups": map[string]any{"ids": []any{5.0}, "all": false},
		"dataset_filters": []any{
			map[string]any{
				"type": "hostgroup", "resources": []any{7.0},
				"dataset_filter": map[string]any{
					"type": "host", "resources": []any{8.0, 9.0},
					"dataset_filter": map[string]any{
						"type": "servicegroup", "resources": []any{}, "dataset_filter": nil,
					},
				},
			},
			map[string]any{"type": "all", "resources": []any{}, "dataset_filter": nil},
		},
	}
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("PUT body = %v, want %v", body, wantBody)
	}
}

// TestResourceAccessRuleService_NilSlices checks that nil lists go out as empty
// arrays, which the API requires, and that the request is not modified.
func TestResourceAccessRuleService_NilSlices(t *testing.T) {
	mux, c := newTestMux(t)
	var body map[string]any
	mux.HandleFunc("POST "+rulesTestPath, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		writeJSON(w, http.StatusCreated, map[string]any{"id": 4, "name": "r"})
	})
	mux.HandleFunc("PUT "+rulesTestPath+"/4", func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	wantBody := map[string]any{
		"name": "r", "description": "", "is_enabled": false,
		"contacts":        map[string]any{"ids": []any{}, "all": false},
		"contact_groups":  map[string]any{"ids": []any{}, "all": false},
		"dataset_filters": []any{map[string]any{"type": "all", "resources": []any{}, "dataset_filter": nil}},
	}

	create := func() *CreateResourceAccessRuleRequest {
		return &CreateResourceAccessRuleRequest{Name: "r", DatasetFilters: []DatasetFilterRequest{{Type: "all"}}}
	}
	created := create()
	id, err := c.ResourceAccessRules.Create(t.Context(), created)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	wantInt(t, "id", id, 4)
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("POST body = %v, want %v", body, wantBody)
	}
	if !reflect.DeepEqual(created, create()) {
		t.Errorf("Create changed the request to %+v", created)
	}

	update := func() *UpdateResourceAccessRuleRequest {
		return &UpdateResourceAccessRuleRequest{Name: "r", DatasetFilters: []DatasetFilterRequest{{Type: "all"}}}
	}
	updated := update()
	if err := c.ResourceAccessRules.Update(t.Context(), 4, updated); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("PUT body = %v, want %v", body, wantBody)
	}
	if !reflect.DeepEqual(updated, update()) {
		t.Errorf("Update changed the request to %+v", updated)
	}
}

// TestResourceAccessRuleService_RefusesNilResources checks that a filter whose
// Resources was left out is refused at any level, because the server takes an
// empty list as every object of the type.
func TestResourceAccessRuleService_RefusesNilResources(t *testing.T) {
	c := newNoRequestClient(t)
	cases := map[string][]DatasetFilterRequest{
		"outer": {{Type: "hostgroup"}},
		"nested": {{
			Type: "hostgroup", Resources: []int{1},
			DatasetFilter: &DatasetFilterRequest{Type: "host"},
		}},
		"from a rule whose Resources was emptied": (&ResourceAccessRuleDetail{
			DatasetFilters: []DatasetFilter{{Type: "hostgroup"}},
		}).ToUpdateRequest().DatasetFilters,
	}
	for name, filters := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := c.ResourceAccessRules.Create(t.Context(), &CreateResourceAccessRuleRequest{DatasetFilters: filters}); err == nil {
				t.Error("Create error = nil, want an error for nil Resources")
			}
			if err := c.ResourceAccessRules.Update(t.Context(), 4, &UpdateResourceAccessRuleRequest{DatasetFilters: filters}); err == nil {
				t.Error("Update error = nil, want an error for nil Resources")
			}
		})
	}
}

func TestResourceAccessRuleService_Patch(t *testing.T) {
	mux, c := newTestMux(t)
	var body map[string]any
	mux.HandleFunc("PATCH "+rulesTestPath+"/3", func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	for _, tt := range []struct {
		req  PatchResourceAccessRuleRequest
		want map[string]any
	}{
		{PatchResourceAccessRuleRequest{}, map[string]any{}},
		{PatchResourceAccessRuleRequest{Name: new("n")}, map[string]any{"name": "n"}},
		{
			PatchResourceAccessRuleRequest{Description: new(""), IsEnabled: new(false)},
			map[string]any{"description": "", "is_enabled": false},
		},
	} {
		if err := c.ResourceAccessRules.Patch(t.Context(), 3, tt.req); err != nil {
			t.Fatalf("Patch: %v", err)
		}
		if !reflect.DeepEqual(body, tt.want) {
			t.Errorf("body = %v, want %v", body, tt.want)
		}
	}
}

// TestResourceAccessRuleService_DeleteMany checks that the entries of this route,
// which name the rule under "self", give results with an ID.
func TestResourceAccessRuleService_DeleteMany(t *testing.T) {
	mux, c := newTestMux(t)
	serveBulk(t, mux, rulesTestPath+"/_delete", `{"ids":[5,9999]}`, `{"results":[
		{"self":"/centreon/api/latest/administration/resource-access/rules/5","status":204,"message":null},
		{"self":"/centreon/api/latest/administration/resource-access/rules/9999","status":404,"message":"Resource access rule not found"}]}`)

	results, err := c.ResourceAccessRules.DeleteMany(t.Context(), 5, 9999)
	missing := BulkResult{ID: 9999, Href: rulesTestPath + "/9999", Status: 404, Message: "Resource access rule not found"}
	want := []BulkResult{{ID: 5, Href: rulesTestPath + "/5", Status: 204}, missing}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("results = %+v, want %+v", results, want)
	}
	bulkErr, ok := errors.AsType[*BulkError](err)
	if !ok {
		t.Fatalf("error = %v, want a *BulkError", err)
	}
	if !reflect.DeepEqual(bulkErr.Failed, []BulkResult{missing}) || bulkErr.Total != 2 {
		t.Errorf("BulkError = %+v, want the missing rule out of 2", bulkErr)
	}
}

func TestResourceAccessRuleService_AllAndDelete(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+rulesTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []any{map[string]any{"id": 1}, map[string]any{"id": 2}},
			"meta":   map[string]any{"page": 1, "limit": 100, "total": 2},
		})
	})
	var deleted []string
	mux.HandleFunc("DELETE "+rulesTestPath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleted = append(deleted, r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	for rule, err := range c.ResourceAccessRules.All(t.Context()) {
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		if err := c.ResourceAccessRules.Delete(t.Context(), rule.ID); err != nil {
			t.Fatalf("Delete(%d): %v", rule.ID, err)
		}
	}
	wantStrSlice(t, "deleted", deleted, []string{"1", "2"})
}
