package centreon

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
)

// connectorsLDBody is a 26.10 connector collection: JSON-LD, with no commands
// key on its members.
func connectorsLDBody() map[string]any {
	return ldCollection(7, map[string]any{
		"@id": "/centreon/api/configuration/connectors/1", "@type": "Connector", "id": 1, "name": "Perl Connector",
		"command_line": "perl", "description": "", "is_activated": true,
	})
}

func TestConnectorService_List(t *testing.T) {
	mux, c := newTestMux(t)
	serveVersion(t, mux, "25", "10")

	mux.HandleFunc("GET /centreon/api/latest/configuration/connectors", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":           1,
					"name":         "Perl Connector",
					"command_line": "centreon_connector_perl --log-file=/var/log/centreon-engine/connector-perl.log",
					"description":  nil,
					"commands":     []any{},
					"is_activated": true,
				},
				{
					"id":           4,
					"name":         "Telegraf",
					"command_line": "opentelemetry --processor=nagios_telegraf",
					"description":  "Telegraf",
					"commands": []map[string]any{
						{"id": 93, "type": 2, "name": "check_something"},
					},
					"is_activated": true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
		})
	})

	resp, err := c.Connectors.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
	}

	// Pin the plain scalar tags so a retag of id/name/is_activated cannot hide.
	wantInt(t, "Result[0].ID", resp.Result[0].ID, 1)
	wantStr(t, "Result[0].Name", resp.Result[0].Name, "Perl Connector")
	wantBool(t, "Result[0].IsActivated", resp.Result[0].IsActivated, true)
	wantInt(t, "Result[1].ID", resp.Result[1].ID, 4)
	wantStr(t, "Result[1].Name", resp.Result[1].Name, "Telegraf")

	// A null description decodes to a nil pointer, distinct from an empty string.
	if resp.Result[0].Description != nil {
		t.Errorf("Result[0].Description = %v, want nil", *resp.Result[0].Description)
	}
	if resp.Result[0].CommandLine == "" {
		t.Error("Result[0].CommandLine = empty, want the Perl connector command line")
	}
	if len(resp.Result[0].Commands) != 0 {
		t.Errorf("len(Result[0].Commands) = %d, want 0", len(resp.Result[0].Commands))
	}

	// A present description decodes to a non-nil pointer.
	if resp.Result[1].Description == nil || *resp.Result[1].Description != "Telegraf" {
		t.Errorf("Result[1].Description = %v, want %q", resp.Result[1].Description, "Telegraf")
	}
	if len(resp.Result[1].Commands) != 1 {
		t.Fatalf("len(Result[1].Commands) = %d, want 1", len(resp.Result[1].Commands))
	}
	if got := resp.Result[1].Commands[0]; got.ID != 93 || got.Type != CommandTypeCheck || got.Name != "check_something" {
		t.Errorf("Result[1].Commands[0] = %+v, want {ID:93 Type:Check Name:check_something}", got)
	}
}

func TestConnectorService_List_APIPlatform(t *testing.T) {
	mux, c := newTestMux(t)
	serveVersion(t, mux, "26", "10")
	mux.HandleFunc("GET /centreon/api/latest/configuration/connectors", func(w http.ResponseWriter, r *http.Request) {
		wantStr(t, "Accept", r.Header.Get("Accept"), "application/ld+json")
		wantStrSlice(t, "id[eq]", r.URL.Query()["id[eq]"], []string{"1"})
		writeJSON(w, http.StatusOK, connectorsLDBody())
	})

	resp, err := c.Connectors.List(t.Context(), WithSearch(Eq("id", 1)))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	wantStr(t, "Name", resp.Result[0].Name, "Perl Connector")
	if resp.Result[0].Commands != nil {
		t.Errorf("Commands = %v, want nil on 26.10", resp.Result[0].Commands)
	}
	wantInt(t, "Meta.Total", resp.Meta.Total, 7)
	// No WithLimit: Meta.Limit stays 0 and Meta.Page is the first page.
	wantInt(t, "Meta.Limit", resp.Meta.Limit, 0)
	wantInt(t, "Meta.Page", resp.Meta.Page, 1)
}

// TestConnectorService_All_CappedServer pins that Connectors.All pages by the
// 26.10 next link: the server serves one connector a page whatever WithLimit
// asks for.
func TestConnectorService_All_CappedServer(t *testing.T) {
	mux, c := newTestMux(t)
	serveVersion(t, mux, "26", "10")

	var calls atomic.Int32
	mux.HandleFunc("GET /centreon/api/latest/configuration/connectors", func(w http.ResponseWriter, r *http.Request) {
		if n := int(calls.Add(1)); n > 5 {
			t.Errorf("request %d: iterator kept paging", n)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "stop"})
			return
		}
		wantStr(t, "itemsPerPage", r.URL.Query().Get("itemsPerPage"), "50")
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		member := map[string]any{
			"@type": "Connector", "id": page, "name": "connector" + strconv.Itoa(page),
			"command_line": "perl", "description": "", "is_activated": true,
		}
		writeJSON(w, http.StatusOK, withView(ldCollection(3, member), ldView("/configuration/connectors", page, 3)))
	})

	var ids []int
	for conn, err := range c.Connectors.All(t.Context(), WithLimit(50)) {
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		ids = append(ids, conn.ID)
	}
	if !slices.Equal(ids, []int{1, 2, 3}) {
		t.Errorf("ids = %v, want [1 2 3]", ids)
	}
	if got := int(calls.Load()); got != 3 {
		t.Errorf("data requests = %d, want 3", got)
	}
}

func TestConnectorService_Get(t *testing.T) {
	tests := []struct {
		name         string
		major, minor string
		serve        func(t *testing.T, w http.ResponseWriter, r *http.Request)
		wantNotFound bool
	}{
		{
			name: "26.10 per-id route", major: "26", minor: "10",
			serve: func(t *testing.T, w http.ResponseWriter, r *http.Request) {
				t.Helper()
				wantStr(t, "path", r.URL.Path, "/centreon/api/latest/configuration/connectors/1")
				writeJSON(w, http.StatusOK, map[string]any{"id": 1, "name": "Perl Connector", "command_line": "perl", "description": "", "is_activated": true})
			},
		},
		{
			name: "26.10 missing connector", major: "26", minor: "10", wantNotFound: true,
			serve: func(_ *testing.T, w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "Resource not found."})
			},
		},
		{
			name: "25.10 filtered list", major: "25", minor: "10",
			serve: func(t *testing.T, w http.ResponseWriter, r *http.Request) {
				t.Helper()
				wantStr(t, "path", r.URL.Path, "/centreon/api/latest/configuration/connectors")
				wantStr(t, "search", r.URL.Query().Get("search"), `{"id":{"$eq":1}}`)
				writeJSON(w, http.StatusOK, map[string]any{
					"result": []map[string]any{{"id": 1, "name": "Perl Connector", "command_line": "perl", "description": nil, "commands": []any{}, "is_activated": true}},
					"meta":   map[string]any{"page": 1, "limit": 10, "total": 1},
				})
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			serveVersion(t, mux, tc.major, tc.minor)
			handler := func(w http.ResponseWriter, r *http.Request) { tc.serve(t, w, r) }
			mux.HandleFunc("GET /centreon/api/latest/configuration/connectors", handler)
			mux.HandleFunc("GET /centreon/api/latest/configuration/connectors/1", handler)

			got, err := c.Connectors.Get(t.Context(), 1)
			if tc.wantNotFound {
				nf, ok := errors.AsType[*NotFoundError](err)
				if !ok {
					t.Fatalf("Get error = %v, want *NotFoundError", err)
				}
				wantStr(t, "Resource", nf.Resource, "connector")
				wantInt(t, "ID", nf.ID, 1)
				return
			}
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			wantStr(t, "Name", got.Name, "Perl Connector")
		})
	}
}
