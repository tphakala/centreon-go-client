package centreon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ldCommand is a 26.10 command list member, copied from the live shape.
func ldCommand(id int, name string) map[string]any {
	return map[string]any{
		"@id":                          "/centreon/api/list_command_resources/" + name,
		"@type":                        "ListCommandResource",
		"used_hosts_count":             1,
		"used_host_templates_count":    0,
		"used_services_count":          2,
		"used_service_templates_count": 3,
		"id":                           id,
		"name":                         name,
		"type":                         "Check",
		"command_line":                 "$USER1$/check_ping -H $HOSTADDRESS$",
		"is_activated":                 true,
		"is_from_monitoring_connector": false,
	}
}

// ldCollection wraps members in the 26.10 JSON-LD collection body.
func ldCollection(total int, members ...map[string]any) map[string]any {
	return map[string]any{
		"@type":      "Collection",
		"totalItems": total,
		"member":     members,
	}
}

func TestCommandService_List(t *testing.T) {
	mux, c := newTestMux(t)
	serveVersion(t, mux, "25", "10")

	var query map[string][]string
	var accept string
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		accept = r.Header.Get("Accept")
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{"id": 1, "name": "check_ping", "type": 2, "command_line": "/usr/lib/nagios/plugins/check_ping -H $HOSTADDRESS$", "is_shell": true, "is_locked": false, "is_activated": true},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.Commands.List(t.Context(), WithLimit(5), WithSearch(Eq("name", "check_ping")))
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	// 25.10 gets the legacy query (limit, search) and the plain JSON Accept.
	wantStr(t, "Accept", accept, "application/json")
	wantStrSlice(t, "limit", query["limit"], []string{"5"})
	wantStrSlice(t, "search", query["search"], []string{`{"name":{"$eq":"check_ping"}}`})
	if _, ok := query["itemsPerPage"]; ok {
		t.Errorf("itemsPerPage was sent on 25.10: %v", query["itemsPerPage"])
	}

	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	cmd := resp.Result[0]
	wantStr(t, "Name", cmd.Name, "check_ping")
	if cmd.Type != CommandTypeCheck {
		t.Errorf("Type = %v, want %v", cmd.Type, CommandTypeCheck)
	}
	wantStr(t, "CommandLine", cmd.CommandLine, "/usr/lib/nagios/plugins/check_ping -H $HOSTADDRESS$")
	wantBoolPtr(t, "IsShell", cmd.IsShell, true)
	wantBoolPtr(t, "IsLocked", cmd.IsLocked, false)
	wantBool(t, "IsActivated", cmd.IsActivated, true)
}

func TestCommandService_List_APIPlatform(t *testing.T) {
	mux, c := newTestMux(t)
	serveVersion(t, mux, "26", "10")

	var hits atomic.Int32
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		wantStr(t, "Accept", r.Header.Get("Accept"), "application/ld+json")
		q := r.URL.Query()
		wantStrSlice(t, "itemsPerPage", q["itemsPerPage"], []string{"2"})
		wantStrSlice(t, "page", q["page"], []string{"1"})
		wantStrSlice(t, "name[lk]", q["name[lk]"], []string{"%ping%"})
		if _, ok := q["limit"]; ok {
			t.Errorf("legacy limit was sent on 26.10: %v", q["limit"])
		}
		writeJSON(w, http.StatusOK, ldCollection(9, ldCommand(1, "check_ping"), ldCommand(2, "check_ping6")))
	})

	t.Run("translated", func(t *testing.T) {
		resp, err := c.Commands.List(t.Context(), WithPage(1), WithLimit(2), WithSearch(Lk("name", "%ping%")))
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(resp.Result) != 2 {
			t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
		}
		if resp.Meta != (Meta{Page: 1, Limit: 2, Total: 9}) {
			t.Errorf("Meta = %+v, want page 1, limit 2, total 9", resp.Meta)
		}
		cmd := resp.Result[0]
		wantStr(t, "Name", cmd.Name, "check_ping")
		if cmd.Type != CommandTypeCheck {
			t.Errorf("Type = %v, want %v", cmd.Type, CommandTypeCheck)
		}
		if cmd.IsShell != nil {
			t.Errorf("IsShell = %v, want nil on a 26.10 list", *cmd.IsShell)
		}
		if cmd.IsLocked != nil {
			t.Errorf("IsLocked = %v, want nil on 26.10", *cmd.IsLocked)
		}
		wantIntPtr(t, "UsedHostsCount", cmd.UsedHostsCount, 1)
		wantIntPtr(t, "UsedHostTemplatesCount", cmd.UsedHostTemplatesCount, 0)
		wantIntPtr(t, "UsedServicesCount", cmd.UsedServicesCount, 2)
		wantIntPtr(t, "UsedServiceTemplatesCount", cmd.UsedServiceTemplatesCount, 3)
		wantBoolPtr(t, "IsFromMonitoringConnector", cmd.IsFromMonitoringConnector, false)
	})

	t.Run("unsupported option sends nothing", func(t *testing.T) {
		before := hits.Load()
		_, err := c.Commands.List(t.Context(), WithSearch(Neq("name", "x")))
		if !errors.Is(err, ErrUnsupportedListOption) {
			t.Fatalf("List error = %v, want ErrUnsupportedListOption", err)
		}
		if got := hits.Load(); got != before {
			t.Errorf("data requests after a translation error = %d, want %d", got, before)
		}
	})
}

// ldView is the 26.10 PartialCollectionView of page out of last pages, as the
// server sends it: first and last only when there is more than one page,
// previous after the first page, next before the last.
func ldView(path string, page, last int) map[string]any {
	iri := func(p int) string { return fmt.Sprintf("/centreon/api/latest%s?itemsPerPage=2&page=%d", path, p) }
	view := map[string]any{"@id": iri(page), "@type": "PartialCollectionView"}
	if last > 1 {
		view["first"] = iri(1)
		view["last"] = iri(last)
	}
	if page > 1 {
		view["previous"] = iri(page - 1)
	}
	if page < last {
		view["next"] = iri(page + 1)
	}
	return view
}

// withView returns body with its view set, or unchanged when view is nil.
func withView(body, view map[string]any) map[string]any {
	if view != nil {
		body["view"] = view
	}
	return body
}

const commandsPath = "/configuration/commands"

// allPagingCase is one server behaviour for the Commands.All paging test.
type allPagingCase struct {
	name         string
	major, minor string
	opts         []ListOption
	wantLimit    string // itemsPerPage (limit on 25.10) the client must send, "" when none
	pages        map[int]map[string]any
	ignoresPage  bool // the server answers every request with pages[1]
	wantIDs      []int
	wantCalls    int
	wantErrIs    error // the error All must end with, nil for none
}

func allPagingCases() []allPagingCase {
	cmds := func(ids ...int) []map[string]any {
		out := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			out = append(out, ldCommand(id, fmt.Sprintf("cmd%d", id)))
		}
		return out
	}
	// legacyPage is a 25.10 page of a collection with meta.limit 2 and total 4.
	legacyPage := func(ids ...int) map[string]any {
		result := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			result = append(result, map[string]any{"id": id, "name": fmt.Sprintf("cmd%d", id), "type": 2})
		}
		return map[string]any{"result": result, "meta": map[string]any{"page": 1, "limit": 2, "total": 4}}
	}

	return []allPagingCase{
		{
			name: "26.10 server serves fewer rows than WithLimit", major: "26", minor: "10",
			opts: []ListOption{WithLimit(100)}, wantLimit: "100",
			pages: map[int]map[string]any{
				1: withView(ldCollection(5, cmds(1, 2)...), ldView(commandsPath, 1, 3)),
				2: withView(ldCollection(5, cmds(3, 4)...), ldView(commandsPath, 2, 3)),
				3: withView(ldCollection(5, cmds(5)...), ldView(commandsPath, 3, 3)),
			},
			wantIDs: []int{1, 2, 3, 4, 5}, wantCalls: 3,
		},
		{
			name: "26.10 full last page without next stops", major: "26", minor: "10",
			opts: []ListOption{WithLimit(100)}, wantLimit: "100",
			pages: map[int]map[string]any{
				1: withView(ldCollection(4, cmds(1, 2)...), ldView(commandsPath, 1, 2)),
				2: withView(ldCollection(4, cmds(3, 4)...), ldView(commandsPath, 2, 2)),
			},
			wantIDs: []int{1, 2, 3, 4}, wantCalls: 2,
		},
		{
			name: "26.10 view without next stops before the total is reached", major: "26", minor: "10",
			opts: []ListOption{WithLimit(2)}, wantLimit: "2",
			pages: map[int]map[string]any{
				1: withView(ldCollection(5, cmds(1, 2)...), ldView(commandsPath, 1, 1)),
			},
			wantIDs: []int{1, 2}, wantCalls: 1,
		},
		{
			name: "26.10 single page with a bare view", major: "26", minor: "10",
			opts: []ListOption{WithLimit(10)}, wantLimit: "10",
			pages: map[int]map[string]any{
				1: withView(ldCollection(3, cmds(1, 2, 3)...), ldView(commandsPath, 1, 1)),
			},
			wantIDs: []int{1, 2, 3}, wantCalls: 1,
		},
		{
			name: "26.10 no view, whole collection", major: "26", minor: "10",
			pages: map[int]map[string]any{
				1: ldCollection(3, cmds(1, 2, 3)...),
			},
			wantIDs: []int{1, 2, 3}, wantCalls: 1,
		},
		{
			name: "26.10 no view stops once the total is received", major: "26", minor: "10",
			pages: map[int]map[string]any{
				1: ldCollection(5, cmds(1, 2, 3)...),
				2: ldCollection(5, cmds(4, 5)...),
			},
			wantIDs: []int{1, 2, 3, 4, 5}, wantCalls: 2,
		},
		{
			name: "26.10 server ignoring page ends with ErrRepeatedPage", major: "26", minor: "10",
			opts: []ListOption{WithLimit(2)}, wantLimit: "2", ignoresPage: true,
			pages: map[int]map[string]any{
				1: withView(ldCollection(5, cmds(1, 2)...), ldView(commandsPath, 1, 50)),
			},
			wantIDs: []int{1, 2}, wantCalls: 2, wantErrIs: ErrRepeatedPage,
		},
		{
			name: "26.10 next linked without a total is followed past a short page", major: "26", minor: "10",
			opts: []ListOption{WithLimit(3)}, wantLimit: "3",
			pages: map[int]map[string]any{
				1: withView(ldCollection(0, cmds(1, 2)...), ldView(commandsPath, 1, 2)),
				2: withView(ldCollection(0, cmds(3)...), ldView(commandsPath, 2, 2)),
			},
			wantIDs: []int{1, 2, 3}, wantCalls: 2,
		},
		{
			name: "26.10 next still linked on the page that completes the total", major: "26", minor: "10",
			opts: []ListOption{WithLimit(100)}, wantLimit: "100",
			pages: map[int]map[string]any{
				1: withView(ldCollection(4, cmds(1, 2)...), ldView(commandsPath, 1, 3)),
				2: withView(ldCollection(4, cmds(3, 4)...), ldView(commandsPath, 2, 3)),
			},
			wantIDs: []int{1, 2, 3, 4}, wantCalls: 2,
		},
		{
			name: "26.10 empty page ends iteration even with next", major: "26", minor: "10",
			opts: []ListOption{WithLimit(2)}, wantLimit: "2",
			pages: map[int]map[string]any{
				1: withView(ldCollection(100, cmds(1, 2)...), ldView(commandsPath, 1, 50)),
				2: withView(ldCollection(100, cmds()...), ldView(commandsPath, 2, 50)),
			},
			wantIDs: []int{1, 2}, wantCalls: 2,
		},
		{
			name: "25.10 legacy stops on the total", major: "25", minor: "10",
			opts: []ListOption{WithLimit(2)}, wantLimit: "2",
			pages: map[int]map[string]any{
				1: legacyPage(1, 2),
				2: legacyPage(3, 4),
			},
			wantIDs: []int{1, 2, 3, 4}, wantCalls: 2,
		},
	}
}

// handler serves tc.pages and checks the limit the client sends. Past
// wantCalls+2 requests it fails the test and answers 500, so a regressed
// iterator stops instead of paging forever.
func (tc *allPagingCase) handler(t *testing.T, calls *atomic.Int32) http.HandlerFunc {
	t.Helper()
	limitKey := "itemsPerPage"
	if tc.major == "25" {
		limitKey = "limit"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if n := int(calls.Add(1)); n > tc.wantCalls+2 {
			t.Errorf("request %d: iterator kept paging", n)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "stop"})
			return
		}
		q := r.URL.Query()
		wantStr(t, limitKey, q.Get(limitKey), tc.wantLimit)
		page, _ := strconv.Atoi(q.Get("page"))
		if tc.ignoresPage {
			page = 1
		}
		body, ok := tc.pages[page]
		if !ok {
			t.Errorf("unexpected request for page %d", page)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "no such page"})
			return
		}
		writeJSON(w, http.StatusOK, body)
	}
}

// drainCommandIDs collects the command IDs All yields and returns at the first error.
func drainCommandIDs(ctx context.Context, c *Client, opts []ListOption) ([]int, error) {
	var ids []int
	for cmd, err := range c.Commands.All(ctx, opts...) {
		if err != nil {
			return ids, err
		}
		ids = append(ids, cmd.ID)
	}
	return ids, nil
}

func TestCommandService_All_Paging(t *testing.T) {
	for _, tt := range allPagingCases() {
		t.Run(tt.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			serveVersion(t, mux, tt.major, tt.minor)
			var calls atomic.Int32
			mux.HandleFunc("GET /centreon/api/latest"+commandsPath, tt.handler(t, &calls))

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			ids, err := drainCommandIDs(ctx, c, tt.opts)
			if !errors.Is(err, tt.wantErrIs) {
				t.Fatalf("All error = %v, want %v", err, tt.wantErrIs)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("ids = %v, want %v", ids, tt.wantIDs)
			}
			if got := int(calls.Load()); got != tt.wantCalls {
				t.Errorf("data requests = %d, want %d", got, tt.wantCalls)
			}
		})
	}
}

type createCommandCase struct {
	name         string
	major, minor string
	req          CreateCommandRequest
	wantBody     map[string]any
	response     map[string]any
	check        func(t *testing.T, cmd *Command)
	wantErr      bool
	wantErrIs    error
}

func TestCommandService_Create(t *testing.T) {
	tests := []createCommandCase{
		{
			name:  "25.10 sends the integer type and is_shell",
			major: "25", minor: "10",
			req:      CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check -H $HOSTADDRESS$"},
			wantBody: map[string]any{"name": "go-check", "type": float64(2), "command_line": "/check -H $HOSTADDRESS$", "is_shell": false},
			// Mirror the live 25.10 response: HTTP 201 with the full object.
			response: map[string]any{"id": 42, "name": "go-check", "type": 2, "command_line": "/check -H $HOSTADDRESS$", "is_shell": false, "is_locked": false, "is_activated": true},
			check:    checkLegacyCreated,
		},
		{
			name:  "26.10 sends the type name and is_shell_enabled",
			major: "26", minor: "10",
			req:      CreateCommandRequest{Name: "go-check", Type: CommandTypeMiscellaneous, CommandLine: "/check", IsShell: true},
			wantBody: map[string]any{"name": "go-check", "type": "Miscellaneous", "command_line": "/check", "is_shell_enabled": true},
			response: map[string]any{
				"id": 43, "name": "go-check", "type": "Miscellaneous", "command_line": "/check",
				"is_shell_enabled": true, "is_activated": true, "is_from_monitoring_connector": false,
				"macros":    []map[string]any{{"id": 1, "name": "FOO", "type": "host"}},
				"connector": map[string]any{"id": 5, "name": "Perl Connector", "command_line": "perl", "description": "", "is_activated": true},
				"comment":   "made by a test",
			},
			check: checkAPIPlatformCreated,
		},
		{
			name:  "26.10 sends is_shell_enabled false for the default request",
			major: "26", minor: "10",
			req:      CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check"},
			wantBody: map[string]any{"name": "go-check", "type": "Check", "command_line": "/check", "is_shell_enabled": false},
			response: map[string]any{"id": 44, "name": "go-check", "type": "Check", "command_line": "/check", "is_shell_enabled": false, "is_activated": true},
			check:    checkAPIPlatformShellOff,
		},
		{
			name:  "26.10 rejects an unknown type before sending",
			major: "26", minor: "10",
			req:     CreateCommandRequest{Name: "x", Type: CommandType(9), CommandLine: "/x"},
			wantErr: true,
		},
		{
			name:  "25.10 sends connector_id",
			major: "25", minor: "10",
			req:      CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check", ConnectorID: 3},
			wantBody: map[string]any{"name": "go-check", "type": float64(2), "command_line": "/check", "is_shell": false, "connector_id": float64(3)},
			response: map[string]any{"id": 45, "name": "go-check", "type": 2, "command_line": "/check", "is_activated": true, "connector": map[string]any{"id": 3, "name": "Perl Connector"}},
			check:    checkConnectorID(45, 3),
		},
		{
			name:  "26.10 sends the connector IRI and comment",
			major: "26", minor: "10",
			req: CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check", ConnectorID: 3, Comment: "c"},
			wantBody: map[string]any{
				"name": "go-check", "type": "Check", "command_line": "/check", "is_shell_enabled": false,
				"connector": "/api/configuration/connectors/3", "comment": "c",
			},
			response: map[string]any{"id": 46, "name": "go-check", "type": "Check", "command_line": "/check", "is_activated": true, "connector": map[string]any{"id": 3, "name": "Perl Connector"}},
			check:    checkConnectorID(46, 3),
		},
		{
			name:  "25.10 refuses a comment without a POST",
			major: "25", minor: "10",
			req:       CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check", Comment: "c"},
			wantErr:   true,
			wantErrIs: ErrRequiresNewerCentreon,
		},
		{
			name:  "negative connector is refused before sending",
			major: "26", minor: "10",
			req:     CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check", ConnectorID: -1},
			wantErr: true,
		},
	}
	for i := range tests {
		tc := &tests[i]
		t.Run(tc.name, func(t *testing.T) { runCreateCommandCase(t, tc) })
	}
}

// checkConnectorID returns a check for a created command with the given ID and
// connector ID.
func checkConnectorID(id, connectorID int) func(t *testing.T, cmd *Command) {
	return func(t *testing.T, cmd *Command) {
		t.Helper()
		wantInt(t, "ID", cmd.ID, id)
		if cmd.Connector == nil {
			t.Fatal("Connector = nil, want the connector")
		}
		wantInt(t, "Connector.ID", cmd.Connector.ID, connectorID)
	}
}

func runCreateCommandCase(t *testing.T, tc *createCommandCase) {
	t.Helper()
	mux, c := newTestMux(t)
	serveVersion(t, mux, tc.major, tc.minor)
	var posts atomic.Int32
	mux.HandleFunc("POST /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if !reflect.DeepEqual(body, tc.wantBody) {
			t.Errorf("body = %v, want %v", body, tc.wantBody)
		}
		writeJSON(w, http.StatusCreated, tc.response)
	})

	cmd, err := c.Commands.Create(t.Context(), tc.req)
	if tc.wantErr {
		if err == nil {
			t.Fatal("Create error = nil, want an error")
		}
		if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
			t.Errorf("Create error = %v, want it to wrap %v", err, tc.wantErrIs)
		}
		if got := posts.Load(); got != 0 {
			t.Errorf("POST requests = %d, want 0", got)
		}
		return
	}
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	tc.check(t, cmd)
}

func checkAPIPlatformShellOff(t *testing.T, cmd *Command) {
	t.Helper()
	wantInt(t, "ID", cmd.ID, 44)
	wantBoolPtr(t, "IsShell", cmd.IsShell, false)
}

func checkLegacyCreated(t *testing.T, cmd *Command) {
	t.Helper()
	wantInt(t, "ID", cmd.ID, 42)
	wantStr(t, "Name", cmd.Name, "go-check")
	if cmd.Type != CommandTypeCheck {
		t.Errorf("Type = %v, want %v", cmd.Type, CommandTypeCheck)
	}
	wantStr(t, "CommandLine", cmd.CommandLine, "/check -H $HOSTADDRESS$")
	wantBoolPtr(t, "IsShell", cmd.IsShell, false)
	wantBool(t, "IsActivated", cmd.IsActivated, true)
}

func checkAPIPlatformCreated(t *testing.T, cmd *Command) {
	t.Helper()
	wantInt(t, "ID", cmd.ID, 43)
	if cmd.Type != CommandTypeMiscellaneous {
		t.Errorf("Type = %v, want %v", cmd.Type, CommandTypeMiscellaneous)
	}
	wantBoolPtr(t, "IsShell", cmd.IsShell, true)
	if len(cmd.Macros) != 1 {
		t.Fatalf("len(Macros) = %d, want 1", len(cmd.Macros))
	}
	wantIntPtr(t, "Macros[0].ID", cmd.Macros[0].ID, 1)
	wantStr(t, "Macros[0].Name", cmd.Macros[0].Name, "FOO")
	wantStr(t, "Macros[0].Type", cmd.Macros[0].Type, "host")
	if cmd.Connector == nil {
		t.Fatal("Connector = nil, want the connector")
	}
	wantInt(t, "Connector.ID", cmd.Connector.ID, 5)
	wantStrPtr(t, "Comment", cmd.Comment, "made by a test")
}

func TestCommandService_Get(t *testing.T) {
	tests := []struct {
		name         string
		minor        string
		major        string
		serve        func(t *testing.T, w http.ResponseWriter, r *http.Request)
		wantNotFound bool
	}{
		{
			name: "26.10 per-id route", major: "26", minor: "10",
			serve: func(t *testing.T, w http.ResponseWriter, r *http.Request) {
				t.Helper()
				wantStr(t, "path", r.URL.Path, "/centreon/api/latest/configuration/commands/7")
				writeJSON(w, http.StatusOK, map[string]any{
					"id": 7, "name": "check_x", "type": "Discovery", "command_line": "/x", "is_shell_enabled": true,
					"is_activated": true, "macros": []map[string]any{{"id": 2, "name": "BAR", "type": "service"}},
				})
			},
		},
		{
			name: "26.10 missing command", major: "26", minor: "10", wantNotFound: true,
			serve: func(_ *testing.T, w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "Command resource not found"})
			},
		},
		{
			name: "25.10 filtered list", major: "25", minor: "10",
			serve: func(t *testing.T, w http.ResponseWriter, r *http.Request) {
				t.Helper()
				wantStr(t, "path", r.URL.Path, "/centreon/api/latest/configuration/commands")
				wantStr(t, "search", r.URL.Query().Get("search"), `{"id":{"$eq":7}}`)
				writeJSON(w, http.StatusOK, map[string]any{
					"result": []map[string]any{{"id": 7, "name": "check_x", "type": 4, "command_line": "/x", "is_shell": true, "is_locked": false, "is_activated": true}},
					"meta":   map[string]any{"page": 1, "limit": 10, "total": 1},
				})
			},
		},
		{
			name: "25.10 empty list", major: "25", minor: "10", wantNotFound: true,
			serve: func(_ *testing.T, w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusOK, map[string]any{"result": []any{}, "meta": map[string]any{"page": 1, "limit": 10, "total": 0}})
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			serveVersion(t, mux, tc.major, tc.minor)
			handler := func(w http.ResponseWriter, r *http.Request) { tc.serve(t, w, r) }
			mux.HandleFunc("GET /centreon/api/latest/configuration/commands", handler)
			mux.HandleFunc("GET /centreon/api/latest/configuration/commands/7", handler)

			cmd, err := c.Commands.Get(t.Context(), 7)
			if tc.wantNotFound {
				nf, ok := errors.AsType[*NotFoundError](err)
				if !ok {
					t.Fatalf("Get error = %v, want *NotFoundError", err)
				}
				wantStr(t, "Resource", nf.Resource, "command")
				wantInt(t, "ID", nf.ID, 7)
				return
			}
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			wantInt(t, "ID", cmd.ID, 7)
			wantStr(t, "Name", cmd.Name, "check_x")
			if cmd.Type != CommandTypeDiscovery {
				t.Errorf("Type = %v, want %v", cmd.Type, CommandTypeDiscovery)
			}
			wantBoolPtr(t, "IsShell", cmd.IsShell, true)
		})
	}
}

func TestCommandService_StaleVersionRecovers(t *testing.T) {
	// A routing 404 on a per-id or _duplicate route, or a 400 on Create, means the cached
	// version no longer matches the server, so the next call must probe again.
	tests := []struct {
		name string
		call func(t *testing.T, c *Client) error
	}{
		{"get routing 404", func(t *testing.T, c *Client) error {
			t.Helper()
			_, err := c.Commands.Get(t.Context(), 7)
			return err
		}},
		{"create 400", func(t *testing.T, c *Client) error {
			t.Helper()
			_, err := c.Commands.Create(t.Context(), CreateCommandRequest{Name: "x", Type: CommandTypeCheck, CommandLine: "/x"})
			return err
		}},
		{"update routing 404", func(t *testing.T, c *Client) error {
			t.Helper()
			_, err := c.Commands.Update(t.Context(), 7, &UpdateCommandRequest{CommandLine: new("/x")})
			return err
		}},
		{"delete routing 404", func(t *testing.T, c *Client) error {
			t.Helper()
			return c.Commands.Delete(t.Context(), 7)
		}},
		{"duplicate routing 404", func(t *testing.T, c *Client) error {
			t.Helper()
			_, err := c.Commands.Duplicate(t.Context(), 7)
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			hits := serveVersion(t, mux, "26", "10")
			mux.HandleFunc("GET /centreon/api/latest/configuration/commands/7", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "No route found for \"GET /centreon/api/latest/configuration/commands/7\""})
			})
			mux.HandleFunc("POST /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"code": 0, "message": "Invalid body"})
			})
			routeMissing := func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "No route found for \"" + r.Method + " " + r.URL.Path + "\""})
			}
			mux.HandleFunc("PATCH /centreon/api/latest/configuration/commands/7", routeMissing)
			mux.HandleFunc("DELETE /centreon/api/latest/configuration/commands/7", routeMissing)
			mux.HandleFunc("POST /centreon/api/latest/configuration/commands/_duplicate", routeMissing)

			if err := tc.call(t, c); err == nil {
				t.Fatal("first call error = nil, want an error")
			}
			if err := tc.call(t, c); err == nil {
				t.Fatal("second call error = nil, want an error")
			}
			if got := hits.Load(); got != 2 {
				t.Errorf("version probes = %d, want 2 (the failed call drops the cached version)", got)
			}
		})
	}
}

func TestCommandType_DecodeAndString(t *testing.T) {
	tests := []struct {
		in      string
		want    CommandType
		wantErr bool
	}{
		{in: `2`, want: CommandTypeCheck},
		{in: `"Notification"`, want: CommandTypeNotification},
		{in: `"Check"`, want: CommandTypeCheck},
		{in: `"Miscellaneous"`, want: CommandTypeMiscellaneous},
		{in: `"Discovery"`, want: CommandTypeDiscovery},
		{in: `"Bogus"`, want: CommandTypeUnknown},
		{in: `7`, want: CommandType(7)},
		{in: `true`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			var got CommandType
			err := json.Unmarshal([]byte(tc.in), &got)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Unmarshal(%s) error = nil, want an error", tc.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("Unmarshal(%s): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("Unmarshal(%s) = %d, want %d", tc.in, int(got), int(tc.want))
			}
		})
	}

	// null leaves the value alone, as encoding/json does for a plain field.
	kept := CommandTypeCheck
	if err := json.Unmarshal([]byte(`null`), &kept); err != nil || kept != CommandTypeCheck {
		t.Errorf("Unmarshal(null) = %v, %v, want Check kept", kept, err)
	}
	// A truncated string is an error, not CommandTypeUnknown.
	if err := kept.UnmarshalJSON([]byte(`"Chec`)); err == nil {
		t.Error("UnmarshalJSON of a truncated string: error = nil, want an error")
	}
	// An item-level decode error surfaces from the Command decoder.
	var cmd Command
	if err := json.Unmarshal([]byte(`{"id":"x"}`), &cmd); err == nil {
		t.Error("Unmarshal of a Command with a string id: error = nil, want an error")
	}

	wantStr(t, "String(Miscellaneous)", CommandTypeMiscellaneous.String(), "Miscellaneous")
	wantStr(t, "String(Discovery)", CommandTypeDiscovery.String(), "Discovery")
	wantStr(t, "String(7)", CommandType(7).String(), "CommandType(7)")
}

func TestCommandService_VersionProbe(t *testing.T) {
	mux, c := newTestMux(t)
	var probes, data atomic.Int32
	mux.HandleFunc("GET /centreon/api/latest/platform/versions", func(w http.ResponseWriter, _ *http.Request) {
		if probes.Add(1) == 1 {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 0, "message": "boom"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"web": map[string]any{"version": "26.10.2", "major": "26", "minor": "10", "fix": "2"}})
	})
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, _ *http.Request) {
		data.Add(1)
		writeJSON(w, http.StatusOK, ldCollection(1, ldCommand(1, "a")))
	})

	_, err := c.Commands.List(t.Context())
	if _, ok := errors.AsType[*APIError](err); !ok {
		t.Fatalf("first List error = %v, want *APIError from the probe", err)
	}
	if got := data.Load(); got != 0 {
		t.Errorf("data requests after a failed probe = %d, want 0", got)
	}

	if _, err := c.Commands.List(t.Context()); err != nil {
		t.Fatalf("second List: %v", err)
	}
	if got := probes.Load(); got != 2 {
		t.Errorf("probes after the retry = %d, want 2 (a failure is not cached)", got)
	}

	if _, err := c.Commands.List(t.Context()); err != nil {
		t.Fatalf("third List: %v", err)
	}
	if got := probes.Load(); got != 2 {
		t.Errorf("probes after the third List = %d, want 2 (a success is cached)", got)
	}
}

func TestCommandService_VersionProbe_PrimedByPlatformVersions(t *testing.T) {
	mux, c := newTestMux(t)
	hits := serveVersion(t, mux, "26", "10")
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, ldCollection(1, ldCommand(1, "a")))
	})

	if _, err := c.Platform.Versions(t.Context()); err != nil {
		t.Fatalf("Versions: %v", err)
	}
	if _, err := c.Commands.List(t.Context()); err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("probes = %d, want 1 (Platform.Versions primes the cache)", got)
	}
}

func TestCommandService_List_ShapeMismatch(t *testing.T) {
	tests := []struct {
		name         string
		major, minor string
		body         any
	}{
		{"26.10 server sends the legacy body", "26", "10", map[string]any{"result": []any{}, "meta": map[string]any{"total": 0}}},
		{"25.10 server sends a bare array", "25", "10", []any{}},
		{"26.10 server ignores the JSON-LD Accept and sends a bare array", "26", "10", []any{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			hits := serveVersion(t, mux, tc.major, tc.minor)
			mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusOK, tc.body)
			})

			if _, err := c.Commands.List(t.Context()); err == nil {
				t.Fatal("first List error = nil, want a decode error")
			}
			if _, err := c.Commands.List(t.Context()); err == nil {
				t.Fatal("second List error = nil, want a decode error")
			}
			if got := hits.Load(); got != 2 {
				t.Errorf("probes = %d, want 2 (a shape mismatch drops the cached version)", got)
			}
		})
	}
}

func TestCommandService_List_ConcurrentFirstUse(t *testing.T) {
	mux, c := newTestMux(t)
	var probes atomic.Int32
	mux.HandleFunc("GET /centreon/api/latest/platform/versions", func(w http.ResponseWriter, _ *http.Request) {
		probes.Add(1)
		// Hold the probe open so the other callers reach the semaphore.
		time.Sleep(50 * time.Millisecond)
		writeJSON(w, http.StatusOK, map[string]any{"web": map[string]any{"version": "26.10.2", "major": "26", "minor": "10", "fix": "2"}})
	})
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, ldCollection(1, ldCommand(1, "a")))
	})

	const callers = 4
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Go(func() {
			_, err := c.Commands.List(t.Context())
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("List: %v", err)
		}
	}
	if got := probes.Load(); got != 1 {
		t.Errorf("probes = %d, want 1 (concurrent first calls share one probe)", got)
	}
}

func TestCommandService_ServerErrorsKeepTheVersion(t *testing.T) {
	// An API error from a data request says nothing about the version, so it is
	// returned as is and the cached version stays.
	mux, c := newTestMux(t)
	hits := serveVersion(t, mux, "26", "10")
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 0, "message": "boom"})
	})
	mux.HandleFunc("GET /centreon/api/latest/configuration/commands/7", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 0, "message": "boom"})
	})

	_, listErr := c.Commands.List(t.Context())
	if apiErr, ok := errors.AsType[*APIError](listErr); !ok || apiErr.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("List error = %v, want a 500 *APIError", listErr)
	}
	_, getErr := c.Commands.Get(t.Context(), 7)
	if apiErr, ok := errors.AsType[*APIError](getErr); !ok || apiErr.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("Get error = %v, want a 500 *APIError, not *NotFoundError", getErr)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("version probes = %d, want 1", got)
	}
}

func TestCommandService_VersionProbeFailureStopsEveryCall(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET /centreon/api/latest/platform/versions", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 0, "message": "boom"})
	})

	_, getErr := c.Commands.Get(t.Context(), 7)
	_, createErr := c.Commands.Create(t.Context(), CreateCommandRequest{Name: "x", Type: CommandTypeCheck, CommandLine: "/x"})
	for name, err := range map[string]error{"Get": getErr, "Create": createErr} {
		if _, ok := errors.AsType[*APIError](err); !ok {
			t.Errorf("%s error = %v, want the probe's *APIError", name, err)
		}
	}
}

func TestCommandService_VersionProbeHonorsContext(t *testing.T) {
	_, c := newTestMux(t)
	c.versionSem <- struct{}{} // another caller holds the probe
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := c.Commands.List(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("List error = %v, want context.Canceled", err)
	}
}

type updateCommandCase struct {
	name     string
	req      *UpdateCommandRequest
	wantBody map[string]any
	status   int
	response map[string]any
	check    func(t *testing.T, cmd *Command, err error)
}

func TestCommandService_Update(t *testing.T) {
	stored := map[string]any{
		"id": 7, "name": "renamed", "type": "Check", "command_line": "/new", "is_shell_enabled": true,
		"is_activated": false, "comment": "x", "connector": map[string]any{"@id": nil, "id": 4, "name": "Perl Connector"},
	}
	notFound := map[string]any{"code": 0, "message": "Command resource not found"}
	tests := []updateCommandCase{
		{
			name: "sets fields",
			req: &UpdateCommandRequest{
				Name: new("renamed"), CommandLine: new("/new"), IsShell: new(true), IsActivated: new(false),
				Comment: new("x"), ConnectorID: new(4),
			},
			wantBody: map[string]any{
				"name": "renamed", "command_line": "/new", "is_shell_enabled": true, "is_activated": false,
				"comment": "x", "connector": "/api/configuration/connectors/4",
			},
			status: http.StatusOK, response: stored,
			check: func(t *testing.T, cmd *Command, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("Update: %v", err)
				}
				wantStr(t, "Name", cmd.Name, "renamed")
				wantBoolPtr(t, "IsShell", cmd.IsShell, true)
				wantBool(t, "IsActivated", cmd.IsActivated, false)
				wantStrPtr(t, "Comment", cmd.Comment, "x")
				if cmd.Connector == nil {
					t.Fatal("Connector = nil, want connector 4")
				}
				wantInt(t, "Connector.ID", cmd.Connector.ID, 4)
			},
		},
		{
			name:     "clears comment and connector",
			req:      &UpdateCommandRequest{Comment: new(""), ConnectorID: new(0)},
			wantBody: map[string]any{"comment": "", "connector": nil},
			status:   http.StatusOK, response: map[string]any{"id": 7, "name": "c", "type": "Check", "command_line": "/x"},
			check: func(t *testing.T, cmd *Command, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("Update: %v", err)
				}
				if cmd.Comment != nil || cmd.Connector != nil {
					t.Errorf("Comment = %v, Connector = %v, want both nil", cmd.Comment, cmd.Connector)
				}
			},
		},
		{
			name:     "empty request sends an empty object",
			req:      &UpdateCommandRequest{},
			wantBody: map[string]any{},
			status:   http.StatusOK, response: stored,
			check: func(t *testing.T, _ *Command, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("Update: %v", err)
				}
			},
		},
		{
			name:     "missing command",
			req:      &UpdateCommandRequest{CommandLine: new("/x")},
			wantBody: map[string]any{"command_line": "/x"},
			status:   http.StatusNotFound, response: notFound,
			check: func(t *testing.T, _ *Command, err error) {
				t.Helper()
				nf, ok := errors.AsType[*NotFoundError](err)
				if !ok {
					t.Fatalf("Update error = %v, want *NotFoundError", err)
				}
				wantStr(t, "Resource", nf.Resource, "command")
				wantInt(t, "ID", nf.ID, 7)
			},
		},
		{
			name:     "missing command while removing the connector",
			req:      &UpdateCommandRequest{ConnectorID: new(0)},
			wantBody: map[string]any{"connector": nil},
			status:   http.StatusNotFound, response: map[string]any{"code": 0, "message": "Resource not found."},
			check: func(t *testing.T, _ *Command, err error) {
				t.Helper()
				// No connector IRI was sent, so a 404 can only be the command.
				if _, ok := errors.AsType[*NotFoundError](err); !ok {
					t.Fatalf("Update error = %v, want *NotFoundError", err)
				}
			},
		},
		{
			name:     "missing connector stays an APIError",
			req:      &UpdateCommandRequest{ConnectorID: new(999)},
			wantBody: map[string]any{"connector": "/api/configuration/connectors/999"},
			status:   http.StatusNotFound, response: map[string]any{"code": 0, "message": "Resource not found."},
			check: func(t *testing.T, _ *Command, err error) {
				t.Helper()
				if _, ok := errors.AsType[*NotFoundError](err); ok {
					t.Fatalf("Update error = %v, a missing connector must not be reported as a missing command", err)
				}
				apiErr, ok := errors.AsType[*APIError](err)
				if !ok {
					t.Fatalf("Update error = %v, want *APIError", err)
				}
				wantInt(t, "HTTPStatus", apiErr.HTTPStatus, http.StatusNotFound)
			},
		},
	}
	for i := range tests {
		tc := &tests[i]
		t.Run(tc.name, func(t *testing.T) { runUpdateCommandCase(t, tc) })
	}
}

func runUpdateCommandCase(t *testing.T, tc *updateCommandCase) {
	t.Helper()
	mux, c := newTestMux(t)
	serveVersion(t, mux, "26", "10")
	mux.HandleFunc("PATCH /centreon/api/latest/configuration/commands/7", func(w http.ResponseWriter, r *http.Request) {
		wantStr(t, "Content-Type", r.Header.Get("Content-Type"), "application/merge-patch+json")
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if !reflect.DeepEqual(body, tc.wantBody) {
			t.Errorf("body = %v, want %v", body, tc.wantBody)
		}
		writeJSON(w, tc.status, tc.response)
	})
	cmd, err := c.Commands.Update(t.Context(), 7, tc.req)
	tc.check(t, cmd, err)
}

// newNoRequestClient returns a client whose server fails the test on any request.
func newNoRequestClient(t *testing.T) *Client {
	t.Helper()
	return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
}

func TestCommandService_Update_RejectsNegativeConnectorBeforeSending(t *testing.T) {
	c := newNoRequestClient(t)
	if _, err := c.Commands.Update(t.Context(), 7, &UpdateCommandRequest{ConnectorID: new(-1)}); err == nil {
		t.Fatal("Update error = nil, want an error for a negative ConnectorID")
	}
}

func TestCommandService_Delete(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   map[string]any
		check  func(t *testing.T, err error)
	}{
		{"deleted", http.StatusNoContent, nil, func(t *testing.T, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("Delete: %v", err)
			}
		}},
		{"missing command", http.StatusNotFound, map[string]any{"code": 0, "message": "Command resource not found"}, func(t *testing.T, err error) {
			t.Helper()
			nf, ok := errors.AsType[*NotFoundError](err)
			if !ok {
				t.Fatalf("Delete error = %v, want *NotFoundError", err)
			}
			wantInt(t, "ID", nf.ID, 7)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			serveVersion(t, mux, "26", "10")
			var deletes atomic.Int32
			mux.HandleFunc("DELETE /centreon/api/latest/configuration/commands/7", func(w http.ResponseWriter, _ *http.Request) {
				deletes.Add(1)
				if tc.body == nil {
					w.WriteHeader(tc.status)
					return
				}
				writeJSON(w, tc.status, tc.body)
			})
			tc.check(t, c.Commands.Delete(t.Context(), 7))
			if got := deletes.Load(); got != 1 {
				t.Errorf("DELETE requests = %d, want 1", got)
			}
		})
	}
}

func TestCommandService_Duplicate(t *testing.T) {
	copied := map[string]any{"command": "/centreon/api/configuration/commands/92", "status": 204, "message": "Command duplicated successfully"}
	missing := map[string]any{"status": 404, "message": "Command with ID 999 not found"}

	t.Run("partial failure returns every result and an error", func(t *testing.T) {
		results, err := runDuplicate(t, []int{7, 999}, []map[string]any{copied, missing})
		dupErr, ok := errors.AsType[*BulkError](err)
		if !ok {
			t.Fatalf("Duplicate error = %v, want *BulkError", err)
		}
		wantInt(t, "len(Failed)", len(dupErr.Failed), 1)
		wantInt(t, "Total", dupErr.Total, 2)
		wantInt(t, "Failed[0].Status", dupErr.Failed[0].Status, http.StatusNotFound)
		wantStr(t, "err.Error()", err.Error(), "centreon: duplicate commands: 1 of 2 failed: Command with ID 999 not found")
		wantInt(t, "len(results)", len(results), 2)
		wantInt(t, "results[0].ID", results[0].ID, 92)
		wantStr(t, "results[0].Href", results[0].Href, "/centreon/api/configuration/commands/92")
		wantBool(t, "results[0].OK()", results[0].OK(), true)
		wantBool(t, "results[1].OK()", results[1].OK(), false)
		wantInt(t, "results[1].ID", results[1].ID, 0)
	})

	t.Run("all copied", func(t *testing.T) {
		results, err := runDuplicate(t, []int{7}, []map[string]any{copied})
		if err != nil {
			t.Fatalf("Duplicate: %v", err)
		}
		wantInt(t, "len(results)", len(results), 1)
	})

	t.Run("no ids sends nothing", func(t *testing.T) {
		c := newNoRequestClient(t)
		if _, err := c.Commands.Duplicate(t.Context()); err == nil {
			t.Fatal("Duplicate error = nil, want an error for no ids")
		}
	})
}

// runDuplicate calls Duplicate on a 26.10 server that checks the request body
// is {"ids": ids} and answers with the bare array the server sends for
// Accept: application/json.
func runDuplicate(t *testing.T, ids []int, response []map[string]any) ([]BulkResult, error) {
	t.Helper()
	mux, c := newTestMux(t)
	serveVersion(t, mux, "26", "10")
	mux.HandleFunc("POST /centreon/api/latest/configuration/commands/_duplicate", func(w http.ResponseWriter, r *http.Request) {
		var body map[string][]int
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if !reflect.DeepEqual(body, map[string][]int{"ids": ids}) {
			t.Errorf("body = %v, want ids %v", body, ids)
		}
		writeJSON(w, http.StatusOK, response)
	})
	return c.Commands.Duplicate(t.Context(), ids...)
}

// writeRoutesBefore2610 are the command operations that need Centreon 26.10.
func writeRoutesBefore2610() []struct {
	name string
	call func(ctx context.Context, c *Client) error
} {
	type route = struct {
		name string
		call func(ctx context.Context, c *Client) error
	}
	return []route{
		{"Update", func(ctx context.Context, c *Client) error {
			_, err := c.Commands.Update(ctx, 7, &UpdateCommandRequest{CommandLine: new("/x")})
			return err
		}},
		{"Delete", func(ctx context.Context, c *Client) error { return c.Commands.Delete(ctx, 7) }},
		{"Duplicate", func(ctx context.Context, c *Client) error {
			_, err := c.Commands.Duplicate(ctx, 7)
			return err
		}},
		{"Create with Comment", func(ctx context.Context, c *Client) error {
			_, err := c.Commands.Create(ctx, CreateCommandRequest{Name: "x", Type: CommandTypeCheck, CommandLine: "/x", Comment: "c"})
			return err
		}},
	}
}

func TestCommandService_WriteRoutesNeedCentreon2610(t *testing.T) {
	for _, tc := range writeRoutesBefore2610() {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			probes := serveVersion(t, mux, "25", "10")
			var commandRequests atomic.Int32
			count := func(http.ResponseWriter, *http.Request) { commandRequests.Add(1) }
			mux.HandleFunc("/centreon/api/latest/configuration/commands", count)
			mux.HandleFunc("/centreon/api/latest/configuration/commands/", count)

			err := tc.call(t.Context(), c)
			if !errors.Is(err, ErrRequiresNewerCentreon) {
				t.Fatalf("error = %v, want it to wrap ErrRequiresNewerCentreon", err)
			}
			if got := commandRequests.Load(); got != 0 {
				t.Errorf("requests to the commands routes = %d, want 0", got)
			}
			if got := probes.Load(); got != 2 {
				t.Errorf("version probes = %d, want 2 (the cached version is probed again before refusing)", got)
			}
		})
	}
}

// serveUpgradedAfterFirstProbe registers GET /platform/versions answering
// Centreon 25.10 to the first request and 26.10 to every later one, as a server
// upgraded under a running client does, and returns the request counter.
func serveUpgradedAfterFirstProbe(mux *http.ServeMux) *atomic.Int32 {
	var probes atomic.Int32
	mux.HandleFunc("GET /centreon/api/latest/platform/versions", func(w http.ResponseWriter, _ *http.Request) {
		major := "25"
		if probes.Add(1) > 1 {
			major = "26"
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"web":     map[string]any{"version": major + ".10.0", "major": major, "minor": "10", "fix": "0"},
			"modules": map[string]any{}, "widgets": map[string]any{},
		})
	})
	return &probes
}

func TestCommandService_WriteRoutesRecheckVersion(t *testing.T) {
	// The server is upgraded from 25.10 to 26.10 after the client cached 25.10.
	mux, c := newTestMux(t)
	serveUpgradedAfterFirstProbe(mux)
	var patches atomic.Int32
	mux.HandleFunc("PATCH /centreon/api/latest/configuration/commands/7", func(w http.ResponseWriter, _ *http.Request) {
		patches.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"id": 7, "name": "c", "type": "Check", "command_line": "/x"})
	})
	if _, err := c.Platform.Versions(t.Context()); err != nil {
		t.Fatalf("Versions: %v", err)
	}

	if _, err := c.Commands.Update(t.Context(), 7, &UpdateCommandRequest{CommandLine: new("/x")}); err != nil {
		t.Fatalf("Update after the upgrade: %v", err)
	}
	if got := patches.Load(); got != 1 {
		t.Errorf("PATCH requests = %d, want 1", got)
	}
}

func TestCommandService_CreateWithCommentRechecksVersion(t *testing.T) {
	// A comment needs 26.10. The cache says 25.10 and the server is now 26.10,
	// so Create must probe again and send the 26.10 body, not refuse or send the
	// 25.10 body.
	mux, c := newTestMux(t)
	probes := serveUpgradedAfterFirstProbe(mux)
	wantBody := map[string]any{"name": "go-check", "type": "Check", "command_line": "/check", "is_shell_enabled": false, "comment": "c"}
	var posts atomic.Int32
	mux.HandleFunc("POST /centreon/api/latest/configuration/commands", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if !reflect.DeepEqual(body, wantBody) {
			t.Errorf("body = %v, want %v", body, wantBody)
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": 50, "name": "go-check", "type": "Check", "command_line": "/check", "comment": "c"})
	})
	if _, err := c.Platform.Versions(t.Context()); err != nil {
		t.Fatalf("Versions: %v", err)
	}

	cmd, err := c.Commands.Create(t.Context(), CreateCommandRequest{Name: "go-check", Type: CommandTypeCheck, CommandLine: "/check", Comment: "c"})
	if err != nil {
		t.Fatalf("Create after the upgrade: %v", err)
	}
	wantInt(t, "ID", cmd.ID, 50)
	wantInt(t, "POST requests", int(posts.Load()), 1)
	wantInt(t, "version probes", int(probes.Load()), 2)
}
