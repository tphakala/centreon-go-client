package centreon

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// TestUpdateNilSlicePointersSendEmptyArrays checks that an update request whose
// slice field is a non-nil pointer to a nil slice sends an empty array for it,
// not null, which Centreon rejects with HTTP 400 ("NULL value found, but an
// array is required").
func TestUpdateNilSlicePointersSendEmptyArrays(t *testing.T) {
	var (
		nilStrings []string
		nilInts    []int
		nilMacros  []Macro
	)
	tests := []struct {
		name string
		path string
		keys []string
		call func(context.Context, *Client) error
	}{
		{
			name: "Hosts.Update",
			path: "/centreon/api/latest/configuration/hosts/1",
			keys: []string{"check_command_args", "templates", "groups", "categories", "macros"},
			call: func(ctx context.Context, c *Client) error {
				return c.Hosts.Update(ctx, 1, &UpdateHostRequest{
					CheckCommandArgs: &nilStrings,
					Templates:        &nilInts,
					Groups:           &nilInts,
					Categories:       &nilInts,
					Macros:           &nilMacros,
				})
			},
		},
		{
			name: "Services.Update",
			path: "/centreon/api/latest/configuration/services/1",
			keys: []string{"check_command_args", "service_categories", "service_groups", "macros"},
			call: func(ctx context.Context, c *Client) error {
				return c.Services.Update(ctx, 1, &UpdateServiceRequest{
					CheckCommandArgs:  &nilStrings,
					ServiceCategories: &nilInts,
					ServiceGroups:     &nilInts,
					Macros:            &nilMacros,
				})
			},
		},
		{
			name: "HostTemplates.Update",
			path: "/centreon/api/latest/configuration/hosts/templates/1",
			keys: []string{"check_command_args", "categories", "templates", "macros"},
			call: func(ctx context.Context, c *Client) error {
				return c.HostTemplates.Update(ctx, 1, UpdateHostTemplateRequest{
					CheckCommandArgs: &nilStrings,
					Categories:       &nilInts,
					Templates:        &nilInts,
					Macros:           &nilMacros,
				})
			},
		},
		{
			name: "ServiceTemplates.Update",
			path: "/centreon/api/latest/configuration/services/templates/1",
			keys: []string{"check_command_args", "host_templates", "service_categories", "macros"},
			call: func(ctx context.Context, c *Client) error {
				return c.ServiceTemplates.Update(ctx, 1, UpdateServiceTemplateRequest{
					CheckCommandArgs:  &nilStrings,
					HostTemplates:     &nilInts,
					ServiceCategories: &nilInts,
					Macros:            &nilMacros,
				})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			mux.HandleFunc("PATCH "+tt.path, func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode body: %v", err)
				}
				for _, k := range tt.keys {
					if got := string(body[k]); got != "[]" {
						t.Errorf("%s = %s, want []", k, got)
					}
				}
				w.WriteHeader(http.StatusNoContent)
			})
			if err := tt.call(t.Context(), c); err != nil {
				t.Fatalf("Update: %v", err)
			}
		})
	}
	if nilStrings != nil || nilInts != nil || nilMacros != nil {
		t.Error("Update modified the caller's slices")
	}
}

// TestUpdateDoesNotModifyCallerRequest checks that HostService.Update and
// ServiceService.Update normalize a copy: the caller's request keeps its
// pointers to nil slices after the call.
func TestUpdateDoesNotModifyCallerRequest(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("PATCH /centreon/api/latest/configuration/hosts/1", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("PATCH /centreon/api/latest/configuration/services/1", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	var macros []Macro
	var ints []int
	hostReq := &UpdateHostRequest{Macros: &macros, Templates: &ints}
	hostMacros, hostTemplates := hostReq.Macros, hostReq.Templates
	if err := c.Hosts.Update(t.Context(), 1, hostReq); err != nil {
		t.Fatalf("Hosts.Update: %v", err)
	}
	if hostReq.Macros != hostMacros || hostReq.Templates != hostTemplates || *hostReq.Macros != nil || *hostReq.Templates != nil {
		t.Error("Hosts.Update modified the caller's request")
	}

	svcReq := &UpdateServiceRequest{Macros: &macros, ServiceGroups: &ints}
	svcMacros, svcGroups := svcReq.Macros, svcReq.ServiceGroups
	if err := c.Services.Update(t.Context(), 1, svcReq); err != nil {
		t.Fatalf("Services.Update: %v", err)
	}
	if svcReq.Macros != svcMacros || svcReq.ServiceGroups != svcGroups || *svcReq.Macros != nil || *svcReq.ServiceGroups != nil {
		t.Error("Services.Update modified the caller's request")
	}
}

// TestUpdateTemplateRequestsStayComparable keeps the template update requests
// comparable with ==: callers compare a request against its zero value to
// detect "no changes". Adding a slice, map or func field to either type turns
// the comparisons below into a compile error; use a pointer to the slice
// instead.
func TestUpdateTemplateRequestsStayComparable(t *testing.T) {
	var host UpdateHostTemplateRequest
	var svc UpdateServiceTemplateRequest
	if host != (UpdateHostTemplateRequest{}) || svc != (UpdateServiceTemplateRequest{}) {
		t.Error("a zero request differs from the zero value")
	}
}
