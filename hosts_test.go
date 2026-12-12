package centreon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestNamedRef_JSON(t *testing.T) {
	orig := NamedRef{ID: 4, Name: "probe-05"}

	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var got NamedRef
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if got != orig {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, orig)
	}
}

// realisticHostListJSON returns a two-host JSON fixture that mirrors the live
// Centreon API response shape, including null-valued optional fields.
func realisticHostListJSON() map[string]any {
	return map[string]any{
		"result": []map[string]any{
			{
				"id":                      1,
				"name":                    "host-01",
				"alias":                   "Host 01",
				"address":                 "10.0.0.1",
				"monitoring_server":       map[string]any{"id": 4, "name": "poller-01"},
				"templates":               []map[string]any{{"id": 684, "name": "Ping_only"}},
				"normal_check_interval":   nil,
				"retry_check_interval":    nil,
				"notification_timeperiod": nil,
				"check_timeperiod":        nil,
				"severity":                nil,
				"categories":              []map[string]any{{"id": 29, "name": "Managed_VPN"}},
				"groups":                  []map[string]any{{"id": 1310, "name": "test-group"}},
				"is_activated":            true,
			},
			{
				"id":                      2,
				"name":                    "host-02",
				"alias":                   "",
				"address":                 "10.0.0.2",
				"monitoring_server":       map[string]any{"id": 4, "name": "poller-01"},
				"templates":               []map[string]any{},
				"normal_check_interval":   5,
				"retry_check_interval":    1,
				"notification_timeperiod": nil,
				"check_timeperiod":        map[string]any{"id": 2, "name": "24x7"},
				"severity":                nil,
				"categories":              []map[string]any{},
				"groups":                  []map[string]any{},
				"is_activated":            true,
			},
		},
		"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
	}
}

func checkHostWithNullIntervals(t *testing.T, h *Host) {
	t.Helper()
	if h.MonitoringServer.ID != 4 {
		t.Errorf("MonitoringServer.ID = %d, want 4", h.MonitoringServer.ID)
	}
	if h.Name != "host-01" {
		t.Errorf("Name = %q, want %q", h.Name, "host-01")
	}
	if len(h.Templates) != 1 || h.Templates[0].ID != 684 {
		t.Errorf("Templates = %+v, want [{684 Ping_only}]", h.Templates)
	}
	if len(h.Categories) != 1 || h.Categories[0].ID != 29 {
		t.Errorf("Categories = %+v, want [{29 Managed_VPN}]", h.Categories)
	}
	if len(h.Groups) != 1 || h.Groups[0].ID != 1310 {
		t.Errorf("Groups = %+v, want [{1310 test-group}]", h.Groups)
	}
	if h.NormalCheckInterval != nil {
		t.Errorf("NormalCheckInterval = %v, want nil", h.NormalCheckInterval)
	}
	if !h.IsActivated {
		t.Error("IsActivated = false, want true")
	}
}

func checkHostWithPopulatedIntervals(t *testing.T, h *Host) {
	t.Helper()
	if h.NormalCheckInterval == nil || *h.NormalCheckInterval != 5 {
		t.Errorf("NormalCheckInterval = %v, want 5", h.NormalCheckInterval)
	}
	if h.RetryCheckInterval == nil || *h.RetryCheckInterval != 1 {
		t.Errorf("RetryCheckInterval = %v, want 1", h.RetryCheckInterval)
	}
	if h.CheckTimeperiod == nil || h.CheckTimeperiod.ID != 2 {
		t.Errorf("CheckTimeperiod = %v, want {2 24x7}", h.CheckTimeperiod)
	}
}

func TestHostService_List(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, realisticHostListJSON())
	})

	resp, err := c.Hosts.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
	}

	t.Run("host_with_null_intervals", func(t *testing.T) {
		checkHostWithNullIntervals(t, &resp.Result[0])
	})

	t.Run("host_with_populated_intervals", func(t *testing.T) {
		checkHostWithPopulatedIntervals(t, &resp.Result[1])
	})
}

func TestHostService_List_WithSearch(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("search") == "" {
			t.Error("expected search query param")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":                      1,
					"name":                    "host-01",
					"address":                 "10.0.0.1",
					"monitoring_server":       map[string]any{"id": 1, "name": "Central"},
					"templates":               []map[string]any{},
					"normal_check_interval":   nil,
					"retry_check_interval":    nil,
					"notification_timeperiod": nil,
					"check_timeperiod":        nil,
					"severity":                nil,
					"categories":              []map[string]any{},
					"groups":                  []map[string]any{},
					"is_activated":            true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.Hosts.List(t.Context(), WithSearch(Eq("name", "host-01")))
	if err != nil {
		t.Fatalf("List with search: %v", err)
	}
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
}

func TestHostService_GetByID_Found(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":                      42,
					"name":                    "host-42",
					"alias":                   "Host 42",
					"address":                 "10.0.0.42",
					"monitoring_server":       map[string]any{"id": 1, "name": "Central"},
					"templates":               []map[string]any{{"id": 10, "name": "Tmpl-A"}},
					"normal_check_interval":   nil,
					"retry_check_interval":    nil,
					"notification_timeperiod": nil,
					"check_timeperiod":        nil,
					"severity":                map[string]any{"id": 5, "name": "Critical"},
					"categories":              []map[string]any{{"id": 3, "name": "Linux"}},
					"groups":                  []map[string]any{},
					"is_activated":            true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	host, err := c.Hosts.GetByID(t.Context(), 42)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if host.ID != 42 {
		t.Errorf("ID = %d, want 42", host.ID)
	}
	if host.Name != "host-42" {
		t.Errorf("Name = %q, want %q", host.Name, "host-42")
	}
	if host.MonitoringServer.ID != 1 {
		t.Errorf("MonitoringServer.ID = %d, want 1", host.MonitoringServer.ID)
	}
	if len(host.Templates) != 1 || host.Templates[0].ID != 10 {
		t.Errorf("Templates = %+v, want [{10 Tmpl-A}]", host.Templates)
	}
	if host.Severity == nil || host.Severity.ID != 5 {
		t.Errorf("Severity = %v, want {5 Critical}", host.Severity)
	}
	if len(host.Categories) != 1 || host.Categories[0].Name != "Linux" {
		t.Errorf("Categories = %+v, want [{3 Linux}]", host.Categories)
	}
	if !host.IsActivated {
		t.Error("IsActivated = false, want true")
	}
}

func TestHostService_GetByID_NotFound(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, ListResponse[Host]{
			Result: []Host{},
			Meta:   Meta{Page: 1, Limit: 10, Total: 0},
		})
	})

	_, err := c.Hosts.GetByID(t.Context(), 999)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	nfe, ok := errors.AsType[*NotFoundError](err)
	if !ok {
		t.Fatalf("expected *NotFoundError, got %T: %v", err, err)
	}
	if nfe.ID != 999 {
		t.Errorf("NotFoundError.ID = %d, want 999", nfe.ID)
	}
}

func TestHostService_Create(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("POST /centreon/api/latest/configuration/hosts", func(w http.ResponseWriter, r *http.Request) {
		var req CreateHostRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if req.Name != "new-host" {
			t.Errorf("Name = %q, want %q", req.Name, "new-host")
		}
		if req.MonitoringServerID != 1 {
			t.Errorf("MonitoringServerID = %d, want 1", req.MonitoringServerID)
		}
		if req.Address != "10.0.0.99" {
			t.Errorf("Address = %q, want %q", req.Address, "10.0.0.99")
		}
		writeJSON(w, http.StatusCreated, map[string]int{"id": 99})
	})

	id, err := c.Hosts.Create(t.Context(), &CreateHostRequest{
		Name:               "new-host",
		MonitoringServerID: 1,
		Address:            "10.0.0.99",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != 99 {
		t.Errorf("id = %d, want 99", id)
	}
}

func TestHostService_Update(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("PATCH /centreon/api/latest/configuration/hosts/42", func(w http.ResponseWriter, r *http.Request) {
		var req UpdateHostRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if req.Name == nil || *req.Name != "updated-host" {
			t.Errorf("Name = %v, want %q", req.Name, "updated-host")
		}
		w.WriteHeader(http.StatusNoContent)
	})

	name := "updated-host"
	err := c.Hosts.Update(t.Context(), 42, &UpdateHostRequest{Name: &name})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
}

func TestHostService_Delete(t *testing.T) {
	mux, c := newTestMux(t)

	var called bool
	mux.HandleFunc("DELETE /centreon/api/latest/configuration/hosts/42", func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	err := c.Hosts.Delete(t.Context(), 42)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func checkHostCreateFields(t *testing.T, req *CreateHostRequest) {
	t.Helper()
	if req.Name != "host-with-relations" {
		t.Errorf("Name = %q, want %q", req.Name, "host-with-relations")
	}
	if req.MonitoringServerID != 2 {
		t.Errorf("MonitoringServerID = %d, want 2", req.MonitoringServerID)
	}
	if req.SNMPCommunity != "public" || req.SNMPVersion != "2c" {
		t.Errorf("SNMP = (%q, %q), want (public, 2c)", req.SNMPCommunity, req.SNMPVersion)
	}
}

func checkHostCreateSlices(t *testing.T, req *CreateHostRequest) {
	t.Helper()
	if len(req.Templates) != 2 || req.Templates[0] != 10 || req.Templates[1] != 20 {
		t.Errorf("Templates = %v, want [10 20]", req.Templates)
	}
	if len(req.Groups) != 1 || req.Groups[0] != 5 {
		t.Errorf("Groups = %v, want [5]", req.Groups)
	}
	if len(req.Categories) != 1 || req.Categories[0] != 3 {
		t.Errorf("Categories = %v, want [3]", req.Categories)
	}
	if len(req.Macros) != 2 {
		t.Errorf("len(Macros) = %d, want 2", len(req.Macros))
		return
	}
	if req.Macros[0].Name != "COMMUNITY" || req.Macros[0].Value != "public" {
		t.Errorf("Macros[0] = %+v, want {Name:COMMUNITY Value:public}", req.Macros[0])
	}
	if req.Macros[1].Name != "PASSWORD" || !req.Macros[1].IsPassword {
		t.Errorf("Macros[1] = %+v, want {Name:PASSWORD IsPassword:true}", req.Macros[1])
	}
}

func TestHostService_Create_WithTemplatesGroupsMacros(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("POST /centreon/api/latest/configuration/hosts", func(w http.ResponseWriter, r *http.Request) {
		var req CreateHostRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
		}
		checkHostCreateFields(t, &req)
		checkHostCreateSlices(t, &req)
		writeJSON(w, http.StatusCreated, map[string]int{"id": 101})
	})

	id, err := c.Hosts.Create(t.Context(), &CreateHostRequest{
		Name:               "host-with-relations",
		MonitoringServerID: 2,
		Address:            "192.168.1.10",
		SNMPCommunity:      "public",
		SNMPVersion:        "2c",
		Templates:          []int{10, 20},
		Groups:             []int{5},
		Categories:         []int{3},
		Macros: []Macro{
			{Name: "COMMUNITY", Value: "public"},
			{Name: "PASSWORD", IsPassword: true},
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != 101 {
		t.Errorf("id = %d, want 101", id)
	}
}

func TestHostService_Update_WithRelationshipFields(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("PATCH /centreon/api/latest/configuration/hosts/10", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		for _, key := range []string{"templates", "macros", "snmp_community"} {
			if _, ok := body[key]; !ok {
				t.Errorf("expected %q key in PATCH body", key)
			}
		}
		if _, ok := body["name"]; ok {
			t.Error("unexpected 'name' key in PATCH body")
		}
		// Raw bytes: a struct decode turns null into "" and cannot see it.
		const wantMacros = `[{"name":"ENV","value":"prod","is_password":false,"description":""},` +
			`{"name":"PW","value":null,"is_password":true,"description":""}]`
		if got := string(body["macros"]); got != wantMacros {
			t.Errorf("macros = %s, want %s", got, wantMacros)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	community := "private"
	err := c.Hosts.Update(t.Context(), 10, &UpdateHostRequest{
		SNMPCommunity: &community,
		Templates:     &[]int{100, 200},
		Macros: &[]Macro{
			{Name: "ENV", Value: "prod"},
			{Name: "PW", IsPassword: true, KeepStoredPassword: true},
		},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
}

// realisticHostDetailJSON returns a full GET /configuration/hosts/{id} detail
// payload (Centreon 25.10+) for host 42, exercising nullable fields and both a
// plain and a password (null-value) macro. Its key set is that of
// GetHostOnPremPresenter.php (centreon/centreon develop at 481128429fca), which
// sends every toggle and flag.
func realisticHostDetailJSON() map[string]any {
	return map[string]any{
		"id":                          42,
		"monitoring_server_id":        4,
		"name":                        "host-42",
		"address":                     "10.0.0.42",
		"alias":                       "Host 42",
		"snmp_version":                "2c",
		"snmp_community":              "public",
		"geo_coords":                  "48.10,12.5",
		"timezone_id":                 nil,
		"severity_id":                 1,
		"check_command_id":            1,
		"check_command_args":          []string{"0", "OK"},
		"check_timeperiod_id":         nil,
		"max_check_attempts":          3,
		"normal_check_interval":       5,
		"retry_check_interval":        1,
		"active_check_enabled":        2,
		"passive_check_enabled":       2,
		"notification_enabled":        2,
		"notification_options":        nil,
		"notification_interval":       nil,
		"notification_timeperiod_id":  1,
		"add_inherited_contact_group": false,
		"add_inherited_contact":       false,
		"first_notification_delay":    nil,
		"recovery_notification_delay": nil,
		"acknowledgement_timeout":     nil,
		"freshness_checked":           0,
		"freshness_threshold":         nil,
		"flap_detection_enabled":      0,
		"low_flap_threshold":          nil,
		"high_flap_threshold":         nil,
		"event_handler_enabled":       0,
		"event_handler_command_id":    nil,
		"event_handler_command_args":  []string{},
		"note_url":                    "",
		"note":                        "",
		"action_url":                  "",
		"icon_id":                     nil,
		"icon_alternative":            "",
		"comment":                     "",
		"is_activated":                true,
		"categories":                  []map[string]any{{"id": 29, "name": "Managed_VPN"}},
		"groups":                      []map[string]any{{"id": 1310, "name": "test-group"}},
		"templates":                   []map[string]any{{"id": 684, "name": "Ping_only"}},
		"macros": []map[string]any{
			{"id": 101, "name": "WARNINGTHRESHOLD", "value": "80", "is_password": false, "description": "warn level"},
			{"id": 102, "name": "SNMPPASSWORD", "value": nil, "is_password": true, "description": nil},
		},
	}
}

func TestHostService_Get(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts/42", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, realisticHostDetailJSON())
	})

	h, err := c.Hosts.Get(t.Context(), 42)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if h.ID != 42 {
		t.Errorf("ID = %d, want 42", h.ID)
	}
	if h.MonitoringServerID != 4 {
		t.Errorf("MonitoringServerID = %d, want 4", h.MonitoringServerID)
	}
	if h.CheckTimeperiodID != nil {
		t.Errorf("CheckTimeperiodID = %v, want nil", h.CheckTimeperiodID)
	}
	if h.MaxCheckAttempts == nil || *h.MaxCheckAttempts != 3 {
		t.Errorf("MaxCheckAttempts = %v, want 3", h.MaxCheckAttempts)
	}
	wantIntPtr(t, "ActiveCheckEnabled", h.ActiveCheckEnabled, 2)
	wantIntPtr(t, "PassiveCheckEnabled", h.PassiveCheckEnabled, 2)
	wantIntPtr(t, "NotificationEnabled", h.NotificationEnabled, 2)
	wantIntPtr(t, "FlapDetectionEnabled", h.FlapDetectionEnabled, 0)
	wantBoolPtr(t, "AddInheritedContactGroup", h.AddInheritedContactGroup, false)
	wantBoolPtr(t, "AddInheritedContact", h.AddInheritedContact, false)
	if len(h.Templates) != 1 || h.Templates[0].ID != 684 {
		t.Errorf("Templates = %+v, want [{ID:684 ...}]", h.Templates)
	}

	checkHostDetailMacros(t, h.Macros)
}

// checkHostDetailMacros verifies the plain and password macros decoded from a
// host detail response, including the nil Value on a masked password macro.
func checkHostDetailMacros(t *testing.T, macros []HostMacro) {
	t.Helper()

	t.Run("macros", func(t *testing.T) {
		if len(macros) != 2 {
			t.Fatalf("len(Macros) = %d, want 2", len(macros))
		}
		if macros[0].ID != 101 {
			t.Errorf("Macros[0].ID = %d, want 101", macros[0].ID)
		}
		if macros[0].Value == nil || *macros[0].Value != "80" {
			t.Errorf("Macros[0].Value = %v, want \"80\"", macros[0].Value)
		}
		if macros[0].Description != "warn level" {
			t.Errorf("Macros[0].Description = %q, want %q", macros[0].Description, "warn level")
		}
	})

	t.Run("password_macro_null_value", func(t *testing.T) {
		if len(macros) != 2 {
			t.Fatalf("len(Macros) = %d, want 2", len(macros))
		}
		pw := macros[1]
		if !pw.IsPassword {
			t.Errorf("Macros[1].IsPassword = false, want true")
		}
		if pw.Value != nil {
			t.Errorf("Macros[1].Value = %q, want nil (password masked)", *pw.Value)
		}
		if pw.Description != "" {
			t.Errorf("Macros[1].Description = %q, want empty", pw.Description)
		}
	})
}

func TestHostService_Get_NotFound(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts/999", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "Host not found"})
	})

	h, err := c.Hosts.Get(t.Context(), 999)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if h != nil {
		t.Errorf("expected nil host, got %+v", h)
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != 404 {
		t.Errorf("APIError.HTTPStatus = %d, want 404", apiErr.HTTPStatus)
	}
}

func TestMacro_MarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		macro   Macro
		want    string
		wantErr bool
	}{
		{
			name:  "empty value and description are still sent",
			macro: Macro{Name: "A"},
			want:  `{"name":"A","value":"","is_password":false,"description":""}`,
		},
		{
			name:  "all fields",
			macro: Macro{Name: "B", Value: "v", IsPassword: true, Description: "d"},
			want:  `{"name":"B","value":"v","is_password":true,"description":"d"}`,
		},
		{
			name:  "keep stored password sends null",
			macro: Macro{Name: "PW", IsPassword: true, KeepStoredPassword: true, Description: "d"},
			want:  `{"name":"PW","value":null,"is_password":true,"description":"d"}`,
		},
		{
			name:    "keep without IsPassword is an error",
			macro:   Macro{Name: "PW", KeepStoredPassword: true},
			wantErr: true,
		},
		{
			name:    "keep with a value is an error",
			macro:   Macro{Name: "PW", IsPassword: true, KeepStoredPassword: true, Value: "x"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.macro)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Marshal = %s, want an error", got)
				}
				if !strings.Contains(err.Error(), `"PW"`) {
					t.Errorf("error %q does not name the macro", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("Marshal = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestMacroConverters_ToMacro(t *testing.T) {
	val := "80"
	empty := ""
	tests := []struct {
		name string
		got  Macro
		want Macro
	}{
		{
			name: "host password with nil value keeps the stored password",
			got:  HostMacro{ID: 1, Name: "PW", IsPassword: true, Description: "d"}.ToMacro(),
			want: Macro{Name: "PW", IsPassword: true, Description: "d", KeepStoredPassword: true},
		},
		{
			name: "host plain copies the value",
			got:  HostMacro{ID: 2, Name: "WARN", Value: &val, Description: "w"}.ToMacro(),
			want: Macro{Name: "WARN", Value: "80", Description: "w"},
		},
		{
			name: "host plain with nil value becomes empty",
			got:  HostMacro{Name: "X"}.ToMacro(),
			want: Macro{Name: "X"},
		},
		{
			name: "host password with a non-nil value copies it",
			got:  HostMacro{Name: "PW", IsPassword: true, Value: &empty}.ToMacro(),
			want: Macro{Name: "PW", IsPassword: true},
		},
		{
			name: "service password with nil value keeps the stored password",
			got:  ServiceMacro{Name: "PW", IsPassword: true}.ToMacro(),
			want: Macro{Name: "PW", IsPassword: true, KeepStoredPassword: true},
		},
		{
			name: "service plain copies the value",
			got:  ServiceMacro{Name: "WARN", Value: &val}.ToMacro(),
			want: Macro{Name: "WARN", Value: "80"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("ToMacro = %+v, want %+v", tt.got, tt.want)
			}
		})
	}
}

// templateFixture describes one host or service template served by
// newResolveMux or newServiceResolveMux; a service template uses at most one
// parent.
type templateFixture struct {
	macros  []map[string]any
	parents []int
}

// macroFx builds a macro fixture; a nil value models a masked password.
func macroFx(name string, value any, password bool) map[string]any {
	return map[string]any{"name": name, "value": value, "is_password": password, "description": nil}
}

// newResolveMux serves host 1 (direct macros hostMacros, templates hostTpls)
// and the given templates. The returned counts map records GETs per template
// id and is guarded by the returned mutex.
func newResolveMux(t *testing.T, hostMacros []map[string]any, hostTpls []int, tpls map[int]templateFixture) (*Client, map[int]int, *sync.Mutex) {
	t.Helper()
	mux, c := newTestMux(t)
	refs := func(ids []int) []map[string]any {
		out := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			out = append(out, map[string]any{"id": id, "name": fmt.Sprintf("tpl-%d", id)})
		}
		return out
	}
	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts/1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": 1, "name": "host-1", "macros": hostMacros, "templates": refs(hostTpls),
		})
	})
	counts, mu := serveTemplateFixtures(t, mux, "GET /centreon/api/latest/configuration/hosts/templates/{id}", tpls,
		func(fx templateFixture) (string, any) { return "templates", refs(fx.parents) })
	return c, counts, mu
}

// serveTemplateFixtures registers pattern (ending in {id}) to serve tpls, each
// as id, name tpl-<id>, macros, and the parent key and value from parent. An
// unknown id gets a route-not-found 404. The returned counts map records GETs
// per template id and is guarded by the returned mutex.
func serveTemplateFixtures(t *testing.T, mux *http.ServeMux, pattern string, tpls map[int]templateFixture,
	parent func(templateFixture) (string, any),
) (map[int]int, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	counts := map[int]int{}
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			t.Errorf("bad template id %q", r.PathValue("id"))
		}
		mu.Lock()
		counts[id]++
		mu.Unlock()
		fx, ok := tpls[id]
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "No route found for \"GET /x\""})
			return
		}
		key, val := parent(fx)
		writeJSON(w, http.StatusOK, map[string]any{
			"id": id, "name": fmt.Sprintf("tpl-%d", id), "macros": fx.macros, key: val,
		})
	})
	return counts, &mu
}

// effectiveSummary renders each entry as name@source[!] (inherited flag as
// "i"), with a "(pw)" suffix for a password macro, for exact-sequence asserts.
func effectiveSummary(eff []EffectiveMacro) []string {
	out := make([]string, 0, len(eff))
	for _, e := range eff {
		s := fmt.Sprintf("%s@%d", e.Name, e.Source.ID)
		if e.Inherited {
			s += "i"
		}
		if e.IsPassword {
			s += "(pw)"
			if e.Value != nil {
				s += "!value"
			}
		}
		out = append(out, s)
	}
	return out
}

func TestHostService_ResolveMacros_Order(t *testing.T) {
	tpls := map[int]templateFixture{
		10: {macros: []map[string]any{macroFx("X", "t10", false), macroFx("y", "t10", false)}, parents: []int{30}},
		20: {macros: []map[string]any{macroFx("Y", "t20", false), macroFx("W", "t20", false), macroFx("P", nil, true)}, parents: []int{30, 40}},
		30: {macros: []map[string]any{macroFx("Y", "t30", false), macroFx("Z", "t30", false)}},
		40: {macros: []map[string]any{macroFx("V", "t40", false)}},
	}
	tests := []struct {
		name     string
		hostTpls []int
		want     []string
	}{
		{
			name:     "pre-order over templates in attach order",
			hostTpls: []int{10, 20},
			want:     []string{"X@1", "y@10i", "Z@30i", "W@20i", "P@20i(pw)", "V@40i"},
		},
		{
			name:     "attach order decides",
			hostTpls: []int{20, 10},
			want:     []string{"X@1", "Y@20i", "W@20i", "P@20i(pw)", "Z@30i", "V@40i"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, counts, mu := newResolveMux(t, []map[string]any{macroFx("X", "host", false)}, tt.hostTpls, tpls)
			eff, err := c.Hosts.ResolveMacros(t.Context(), 1)
			if err != nil {
				t.Fatalf("ResolveMacros: %v", err)
			}
			got := effectiveSummary(eff)
			if !slices.Equal(got, tt.want) {
				t.Errorf("effective = %v, want %v", got, tt.want)
			}
			mu.Lock()
			defer mu.Unlock()
			if counts[30] != 1 {
				t.Errorf("template 30 fetched %d times, want 1", counts[30])
			}
			if eff[0].Inherited || eff[0].Source.Name != "host-1" {
				t.Errorf("direct macro = %+v, want not inherited, source host-1", eff[0])
			}
		})
	}
}

func TestHostService_ResolveMacros_CarriesFields(t *testing.T) {
	direct := macroFx("DIRECT", "dv", false)
	direct["description"] = "host-desc"
	inherited := macroFx("INH", "iv", false)
	inherited["description"] = "tpl-desc"
	tpls := map[int]templateFixture{10: {macros: []map[string]any{inherited}}}
	c, _, _ := newResolveMux(t, []map[string]any{direct}, []int{10}, tpls)

	eff, err := c.Hosts.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	if len(eff) != 2 {
		t.Fatalf("len(eff) = %d, want 2", len(eff))
	}
	tests := []struct {
		idx       int
		desc      string
		inherited bool
		source    NamedRef
	}{
		{0, "host-desc", false, NamedRef{ID: 1, Name: "host-1"}},
		{1, "tpl-desc", true, NamedRef{ID: 10, Name: "tpl-10"}},
	}
	for _, tt := range tests {
		got := eff[tt.idx]
		if got.Description != tt.desc || got.Inherited != tt.inherited || got.Source != tt.source {
			t.Errorf("eff[%d] = {Description:%q Inherited:%v Source:%+v}, want {Description:%q Inherited:%v Source:%+v}",
				tt.idx, got.Description, got.Inherited, got.Source, tt.desc, tt.inherited, tt.source)
		}
	}
}

func TestHostService_ResolveMacros_PasswordValueIsNil(t *testing.T) {
	c, _, _ := newResolveMux(t,
		[]map[string]any{macroFx("DPW", nil, true), macroFx("PLAIN", "v", false)}, nil, nil)
	eff, err := c.Hosts.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	if len(eff) != 2 || eff[0].Value != nil || !eff[0].IsPassword {
		t.Fatalf("eff = %+v, want a nil-valued password first", eff)
	}
	if eff[1].Value == nil || *eff[1].Value != "v" {
		t.Errorf("plain value = %v, want v", eff[1].Value)
	}
}

func TestHostService_ResolveMacros_NoMacrosIsNonNil(t *testing.T) {
	c, _, _ := newResolveMux(t, nil, nil, nil)
	eff, err := c.Hosts.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	if eff == nil || len(eff) != 0 {
		t.Errorf("eff = %#v, want an empty non-nil slice", eff)
	}
}

// chainFixtures returns templates 1..n where each template i has parent i+1.
func chainFixtures(n int) map[int]templateFixture {
	tpls := make(map[int]templateFixture, n)
	for i := 1; i <= n; i++ {
		fx := templateFixture{macros: []map[string]any{macroFx(fmt.Sprintf("M%d", i), "v", false)}}
		if i < n {
			fx.parents = []int{i + 1}
		}
		tpls[i] = fx
	}
	return tpls
}

func TestHostService_ResolveMacros_CycleTerminates(t *testing.T) {
	tpls := map[int]templateFixture{
		10: {macros: []map[string]any{macroFx("A", "v", false)}, parents: []int{20}},
		20: {macros: []map[string]any{macroFx("B", "v", false)}, parents: []int{10}},
	}
	c, counts, mu := newResolveMux(t, nil, []int{10}, tpls)
	eff, err := c.Hosts.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	if got := effectiveSummary(eff); !slices.Equal(got, []string{"A@10i", "B@20i"}) {
		t.Errorf("effective = %v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if counts[10] != 1 || counts[20] != 1 {
		t.Errorf("fetch counts = %v, want one each", counts)
	}
}

func TestHostService_ResolveMacros_DepthLimit(t *testing.T) {
	tests := []struct {
		name    string
		depth   int
		wantErr bool
	}{
		{"chain at the maximum depth resolves", maxTemplateDepth, false},
		{"chain deeper than the maximum fails", maxTemplateDepth + 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _, _ := newResolveMux(t, nil, []int{1}, chainFixtures(tt.depth))
			eff, err := c.Hosts.ResolveMacros(t.Context(), 1)
			if errors.Is(err, ErrTemplateChainTooDeep) != tt.wantErr {
				t.Fatalf("err = %v, want too-deep = %v", err, tt.wantErr)
			}
			if !tt.wantErr && len(eff) != tt.depth {
				t.Errorf("len(eff) = %d, want %d", len(eff), tt.depth)
			}
		})
	}
}

func TestHostService_ResolveMacros_TemplateRouteMissing(t *testing.T) {
	c, _, _ := newResolveMux(t, nil, []int{10}, map[int]templateFixture{})
	_, err := c.Hosts.ResolveMacros(t.Context(), 1)
	if err == nil {
		t.Fatal("ResolveMacros returned nil error")
	}
	if !IsRouteNotFound(err) {
		t.Errorf("IsRouteNotFound(%v) = false, want true", err)
	}
	if !strings.Contains(err.Error(), "get host template 10") {
		t.Errorf("error %q does not name the failing template", err)
	}
}

func TestHostService_ResolveMacros_HostGetFailure(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET /centreon/api/latest/configuration/hosts/1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "No route found for \"GET /x\""})
	})
	_, err := c.Hosts.ResolveMacros(t.Context(), 1)
	if !IsRouteNotFound(err) {
		t.Errorf("err = %v, want a route-not-found APIError", err)
	}
}
