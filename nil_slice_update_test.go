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
			keys: []string{"macros"},
			call: func(ctx context.Context, c *Client) error {
				return c.HostTemplates.Update(ctx, 1, UpdateHostTemplateRequest{Macros: &nilMacros})
			},
		},
		{
			name: "ServiceTemplates.Update",
			path: "/centreon/api/latest/configuration/services/templates/1",
			keys: []string{"macros"},
			call: func(ctx context.Context, c *Client) error {
				return c.ServiceTemplates.Update(ctx, 1, UpdateServiceTemplateRequest{Macros: &nilMacros})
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
