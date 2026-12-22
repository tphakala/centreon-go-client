package centreon

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestServiceService_List(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/services", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":   2755,
					"name": "Broker-Stats",
					"hosts": []map[string]any{
						{"id": 10246, "name": "AAAAAAProbe-template"},
					},
					"service_template":        map[string]any{"id": 666, "name": "App-Monitoring-Centreon-Broker-Stats-Poller-custom"},
					"check_timeperiod":        nil,
					"notification_timeperiod": nil,
					"severity":                nil,
					"categories":              []map[string]any{},
					"groups":                  []map[string]any{},
					"normal_check_interval":   nil,
					"retry_check_interval":    nil,
					"is_activated":            true,
				},
				{
					"id":   2800,
					"name": "CPU",
					"hosts": []map[string]any{
						{"id": 10246, "name": "AAAAAAProbe-template"},
					},
					"service_template":        nil,
					"check_timeperiod":        nil,
					"notification_timeperiod": nil,
					"severity":                nil,
					"categories":              []map[string]any{},
					"groups":                  []map[string]any{},
					"normal_check_interval":   5,
					"retry_check_interval":    1,
					"is_activated":            true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
		})
	})

	resp, err := c.Services.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
	}

	svc := resp.Result[0]
	if svc.Name != "Broker-Stats" {
		t.Errorf("Result[0].Name = %q, want %q", svc.Name, "Broker-Stats")
	}
	if len(svc.Hosts) != 1 || svc.Hosts[0].ID != 10246 {
		t.Errorf("Result[0].Hosts = %+v, want [{ID:10246 Name:AAAAAAProbe-template}]", svc.Hosts)
	}
	if svc.ServiceTemplate == nil || svc.ServiceTemplate.ID != 666 {
		t.Errorf("Result[0].ServiceTemplate = %+v, want &{ID:666}", svc.ServiceTemplate)
	}
	if !svc.IsActivated {
		t.Error("Result[0].IsActivated = false, want true")
	}

	svc2 := resp.Result[1]
	if svc2.NormalCheckInterval == nil || *svc2.NormalCheckInterval != 5 {
		t.Errorf("Result[1].NormalCheckInterval = %v, want 5", svc2.NormalCheckInterval)
	}
	if svc2.RetryCheckInterval == nil || *svc2.RetryCheckInterval != 1 {
		t.Errorf("Result[1].RetryCheckInterval = %v, want 1", svc2.RetryCheckInterval)
	}
}

func TestServiceService_ListByHost(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/services", func(w http.ResponseWriter, r *http.Request) {
		search := r.URL.Query().Get("search")
		if search == "" {
			t.Error("expected search parameter, got empty")
		}
		// Verify the search parameter contains host.id filter
		if search != `{"host.id":{"$eq":10246}}` {
			t.Errorf("search = %q, want host.id eq filter", search)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":   2755,
					"name": "Broker-Stats",
					"hosts": []map[string]any{
						{"id": 10246, "name": "AAAAAAProbe-template"},
					},
					"service_template":        nil,
					"check_timeperiod":        nil,
					"notification_timeperiod": nil,
					"severity":                nil,
					"categories":              []map[string]any{},
					"groups":                  []map[string]any{},
					"normal_check_interval":   nil,
					"retry_check_interval":    nil,
					"is_activated":            true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.Services.ListByHost(t.Context(), 10246)
	if err != nil {
		t.Fatalf("ListByHost: %v", err)
	}
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	if len(resp.Result[0].Hosts) != 1 || resp.Result[0].Hosts[0].ID != 10246 {
		t.Errorf("Hosts = %+v, want [{ID:10246 ...}]", resp.Result[0].Hosts)
	}
}

// TestServiceService_ListByHost_KeepsCallerSearch pins that a caller's WithSearch
// narrows the host's services instead of being replaced by the host filter, and
// that the caller's option slice is left as it was.
func TestServiceService_ListByHost_KeepsCallerSearch(t *testing.T) {
	mux, c := newTestMux(t)

	var search, limit string
	mux.HandleFunc("GET /centreon/api/latest/configuration/services", func(w http.ResponseWriter, r *http.Request) {
		search = r.URL.Query().Get("search")
		limit = r.URL.Query().Get("limit")
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{},
			"meta":   map[string]any{"page": 1, "limit": 5, "total": 0},
		})
	})

	// Spare capacity: an append to opts would write into this backing array.
	opts := make([]ListOption, 0, 4)
	opts = append(opts, WithLimit(5), WithSearch(Lk("name", "%ping%")))
	if _, err := c.Services.ListByHost(t.Context(), 7, opts...); err != nil {
		t.Fatalf("ListByHost: %v", err)
	}

	if want := `{"$and":[{"host.id":{"$eq":7}},{"name":{"$lk":"%ping%"}}]}`; search != want {
		t.Errorf("search = %s, want %s", search, want)
	}
	if limit != "5" {
		t.Errorf("limit = %q, want 5", limit)
	}
	if spare := opts[:3][2]; spare != nil {
		t.Error("ListByHost wrote into the spare capacity of the caller's option slice")
	}
}

func TestServiceService_Create(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("POST /centreon/api/latest/configuration/services", func(w http.ResponseWriter, r *http.Request) {
		var req CreateServiceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if req.Name != "new-service" {
			t.Errorf("Name = %q, want %q", req.Name, "new-service")
		}
		if req.HostID != 10 {
			t.Errorf("HostID = %d, want 10", req.HostID)
		}
		writeJSON(w, http.StatusCreated, map[string]int{"id": 99})
	})

	id, err := c.Services.Create(t.Context(), &CreateServiceRequest{
		HostID: 10,
		Name:   "new-service",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != 99 {
		t.Errorf("id = %d, want 99", id)
	}
}

func TestServiceService_Update(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("PATCH /centreon/api/latest/configuration/services/42", func(w http.ResponseWriter, r *http.Request) {
		var req UpdateServiceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if req.Name == nil || *req.Name != "updated-service" {
			t.Errorf("Name = %v, want %q", req.Name, "updated-service")
		}
		w.WriteHeader(http.StatusNoContent)
	})

	name := "updated-service"
	err := c.Services.Update(t.Context(), 42, &UpdateServiceRequest{Name: &name})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
}

func TestServiceService_Delete(t *testing.T) {
	mux, c := newTestMux(t)

	var called bool
	mux.HandleFunc("DELETE /centreon/api/latest/configuration/services/42", func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	err := c.Services.Delete(t.Context(), 42)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func checkServiceCreateRelations(t *testing.T, req *CreateServiceRequest) {
	t.Helper()
	if req.Name != "svc-with-template" {
		t.Errorf("Name = %q, want %q", req.Name, "svc-with-template")
	}
	if req.HostID != 5 {
		t.Errorf("HostID = %d, want 5", req.HostID)
	}
	if req.ServiceTemplateID != 100 {
		t.Errorf("ServiceTemplateID = %d, want 100", req.ServiceTemplateID)
	}
	if len(req.ServiceCategories) != 2 || req.ServiceCategories[0] != 7 || req.ServiceCategories[1] != 8 {
		t.Errorf("ServiceCategories = %v, want [7 8]", req.ServiceCategories)
	}
	if len(req.ServiceGroups) != 1 || req.ServiceGroups[0] != 4 {
		t.Errorf("ServiceGroups = %v, want [4]", req.ServiceGroups)
	}
	if len(req.Macros) != 1 || req.Macros[0].Name != "WARNING" || req.Macros[0].Value != "80" {
		t.Errorf("Macros = %+v, want [{Name:WARNING Value:80}]", req.Macros)
	}
}

func TestServiceService_Create_WithTemplateAndCategories(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("POST /centreon/api/latest/configuration/services", func(w http.ResponseWriter, r *http.Request) {
		var req CreateServiceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode body: %v", err)
		}
		checkServiceCreateRelations(t, &req)
		writeJSON(w, http.StatusCreated, map[string]int{"id": 55})
	})

	id, err := c.Services.Create(t.Context(), &CreateServiceRequest{
		HostID:            5,
		Name:              "svc-with-template",
		ServiceTemplateID: 100,
		ServiceCategories: []int{7, 8},
		ServiceGroups:     []int{4},
		Macros:            []Macro{{Name: "WARNING", Value: "80"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != 55 {
		t.Errorf("id = %d, want 55", id)
	}
}

func TestServiceService_Update_WithRelationshipFields(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("PATCH /centreon/api/latest/configuration/services/20", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		for _, key := range []string{"service_categories", "service_template_id", "macros"} {
			if _, ok := body[key]; !ok {
				t.Errorf("expected %q key in PATCH body", key)
			}
		}
		if _, ok := body["name"]; ok {
			t.Error("unexpected 'name' key in PATCH body")
		}
		w.WriteHeader(http.StatusNoContent)
	})

	tmplID := 200
	err := c.Services.Update(t.Context(), 20, &UpdateServiceRequest{
		ServiceTemplateID: &tmplID,
		ServiceCategories: &[]int{9, 10},
		Macros:            &[]Macro{{Name: "CRITICAL", Value: "95"}},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
}

// realisticServiceDetailJSON returns a full GET /configuration/services/{id}
// detail payload (Centreon 25.10+) for service 7 on host 42, exercising
// nullable fields and both a plain and a password (null-value) macro. Note the
// service macro shape has no "id" key, unlike the host macro shape. Its key set
// is that of GetServiceOnPremPresenter.php (centreon/centreon develop at
// 481128429fca), which sends every toggle and flag.
func realisticServiceDetailJSON() map[string]any {
	return map[string]any{
		"id":                                    7,
		"name":                                  "service-07",
		"host_id":                               42,
		"geo_coords":                            "",
		"comment":                               "",
		"service_template_id":                   12,
		"check_command_id":                      nil,
		"check_command_args":                    []string{"80", "90"},
		"check_timeperiod_id":                   nil,
		"max_check_attempts":                    3,
		"normal_check_interval":                 nil,
		"retry_check_interval":                  nil,
		"active_check_enabled":                  2,
		"passive_check_enabled":                 2,
		"volatility_enabled":                    2,
		"notification_enabled":                  2,
		"is_contact_additive_inheritance":       false,
		"is_contact_group_additive_inheritance": false,
		"notification_interval":                 nil,
		"notification_timeperiod_id":            1,
		"notification_type":                     nil,
		"first_notification_delay":              nil,
		"recovery_notification_delay":           nil,
		"acknowledgement_timeout":               nil,
		"freshness_checked":                     2,
		"freshness_threshold":                   nil,
		"flap_detection_enabled":                2,
		"low_flap_threshold":                    nil,
		"high_flap_threshold":                   nil,
		"event_handler_enabled":                 2,
		"event_handler_command_id":              nil,
		"event_handler_command_args":            []string{},
		"graph_template_id":                     nil,
		"note":                                  "",
		"note_url":                              "",
		"action_url":                            "",
		"icon_id":                               nil,
		"icon_alternative":                      "",
		"severity_id":                           nil,
		"is_activated":                          true,
		"categories":                            []map[string]any{{"id": 1, "name": "svc-cat"}},
		"groups":                                []map[string]any{{"id": 2, "name": "svc-grp"}},
		"macros": []map[string]any{
			{"name": "USER1", "value": "/usr/lib/nagios/plugins", "is_password": false, "description": "plugin path"},
			{"name": "SERVICEPASSWORD", "value": nil, "is_password": true, "description": nil},
		},
	}
}

func TestServiceService_Get(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/services/7", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, realisticServiceDetailJSON())
	})

	svc, err := c.Services.Get(t.Context(), 7)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if svc.ID != 7 {
		t.Errorf("ID = %d, want 7", svc.ID)
	}
	if svc.HostID != 42 {
		t.Errorf("HostID = %d, want 42", svc.HostID)
	}
	if svc.ServiceTemplateID == nil || *svc.ServiceTemplateID != 12 {
		t.Errorf("ServiceTemplateID = %v, want 12", svc.ServiceTemplateID)
	}
	if svc.CheckCommandID != nil {
		t.Errorf("CheckCommandID = %v, want nil", svc.CheckCommandID)
	}
	wantIntPtr(t, "ActiveCheckEnabled", svc.ActiveCheckEnabled, 2)
	wantIntPtr(t, "PassiveCheckEnabled", svc.PassiveCheckEnabled, 2)
	wantIntPtr(t, "VolatilityEnabled", svc.VolatilityEnabled, 2)
	wantIntPtr(t, "NotificationEnabled", svc.NotificationEnabled, 2)
	wantBoolPtr(t, "IsContactAdditiveInheritance", svc.IsContactAdditiveInheritance, false)
	wantBoolPtr(t, "IsContactGroupAdditiveInheritance", svc.IsContactGroupAdditiveInheritance, false)
	wantIntPtr(t, "FlapDetectionEnabled", svc.FlapDetectionEnabled, 2)
	wantBoolPtr(t, "IsActivated", svc.IsActivated, true)

	t.Run("macros", func(t *testing.T) {
		if len(svc.Macros) != 2 {
			t.Fatalf("len(Macros) = %d, want 2", len(svc.Macros))
		}
		if svc.Macros[0].Name != "USER1" {
			t.Errorf("Macros[0].Name = %q, want USER1", svc.Macros[0].Name)
		}
		if svc.Macros[0].Value == nil || *svc.Macros[0].Value != "/usr/lib/nagios/plugins" {
			t.Errorf("Macros[0].Value = %v, want plugin path", svc.Macros[0].Value)
		}
	})

	t.Run("password_macro_null_value", func(t *testing.T) {
		if len(svc.Macros) != 2 {
			t.Fatalf("len(Macros) = %d, want 2", len(svc.Macros))
		}
		pw := svc.Macros[1]
		if !pw.IsPassword {
			t.Errorf("Macros[1].IsPassword = false, want true")
		}
		if pw.Value != nil {
			t.Errorf("Macros[1].Value = %q, want nil (password masked)", *pw.Value)
		}
	})
}

func TestServiceService_Get_NotFound(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/services/999", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "Service not found"})
	})

	svc, err := c.Services.Get(t.Context(), 999)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if svc != nil {
		t.Errorf("expected nil service, got %+v", svc)
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != 404 {
		t.Errorf("APIError.HTTPStatus = %d, want 404", apiErr.HTTPStatus)
	}
}

// newServiceResolveMux serves service 1 (direct macros svcMacros, service
// template svcTpl, 0 for none) and the given service templates, each with at
// most one parent.
func newServiceResolveMux(t *testing.T, svcMacros []map[string]any, svcTpl int, tpls map[int]templateFixture) (*Client, map[int]int, *sync.Mutex) {
	t.Helper()
	for id, fx := range tpls {
		if len(fx.parents) > 1 {
			t.Fatalf("service template %d has %d parents, want at most 1", id, len(fx.parents))
		}
	}
	mux, c := newTestMux(t)
	mux.HandleFunc("GET /centreon/api/latest/configuration/services/1", func(w http.ResponseWriter, _ *http.Request) {
		var tpl any
		if svcTpl != 0 {
			tpl = svcTpl
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": 1, "name": "svc-1", "host_id": 42, "macros": svcMacros, "service_template_id": tpl,
		})
	})
	counts, mu := serveTemplateFixtures(t, mux, "GET /centreon/api/latest/configuration/services/templates/{id}", tpls,
		func(fx templateFixture) (string, any) {
			if len(fx.parents) == 0 {
				return "service_template_id", nil
			}
			return "service_template_id", fx.parents[0]
		})
	return c, counts, mu
}

func TestServiceService_ResolveMacros_Order(t *testing.T) {
	tpls := map[int]templateFixture{
		10: {macros: []map[string]any{macroFx("x", "t10", false), macroFx("Y", "t10", false)}, parents: []int{20}},
		20: {macros: []map[string]any{macroFx("y", "t20", false), macroFx("Z", "t20", false), macroFx("P", nil, true)}, parents: []int{30}},
		30: {macros: []map[string]any{macroFx("W", "t30", false)}},
	}
	c, counts, mu := newServiceResolveMux(t, []map[string]any{macroFx("X", "svc", false)}, 10, tpls)
	eff, err := c.Services.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	want := []string{"X@1", "Y@10i", "Z@20i", "P@20i(pw)", "W@30i"}
	if got := effectiveSummary(eff); !slices.Equal(got, want) {
		t.Errorf("effective = %v, want %v", got, want)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, id := range []int{10, 20, 30} {
		if counts[id] != 1 {
			t.Errorf("template %d fetched %d times, want 1", id, counts[id])
		}
	}
}

func TestServiceService_ResolveMacros_CycleTerminates(t *testing.T) {
	tests := []struct {
		name string
		tpls map[int]templateFixture
		want []string
	}{
		{"self parent", map[int]templateFixture{
			10: {macros: []map[string]any{macroFx("A", "v", false)}, parents: []int{10}},
		}, []string{"A@10i"}},
		{"two template loop", map[int]templateFixture{
			10: {macros: []map[string]any{macroFx("A", "v", false)}, parents: []int{20}},
			20: {macros: []map[string]any{macroFx("B", "v", false)}, parents: []int{10}},
		}, []string{"A@10i", "B@20i"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, counts, mu := newServiceResolveMux(t, nil, 10, tt.tpls)
			eff, err := c.Services.ResolveMacros(t.Context(), 1)
			if err != nil {
				t.Fatalf("ResolveMacros: %v", err)
			}
			if got := effectiveSummary(eff); !slices.Equal(got, tt.want) {
				t.Errorf("effective = %v, want %v", got, tt.want)
			}
			mu.Lock()
			defer mu.Unlock()
			for id, n := range counts {
				if n != 1 {
					t.Errorf("template %d fetched %d times, want 1", id, n)
				}
			}
		})
	}
}

func TestServiceService_ResolveMacros_DepthLimit(t *testing.T) {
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
			c, _, _ := newServiceResolveMux(t, nil, 1, chainFixtures(tt.depth))
			eff, err := c.Services.ResolveMacros(t.Context(), 1)
			if errors.Is(err, ErrTemplateChainTooDeep) != tt.wantErr {
				t.Fatalf("err = %v, want too-deep = %v", err, tt.wantErr)
			}
			if !tt.wantErr && len(eff) != tt.depth {
				t.Errorf("len(eff) = %d, want %d", len(eff), tt.depth)
			}
		})
	}
}

func TestServiceService_ResolveMacros_TemplateRouteMissing(t *testing.T) {
	tpls := map[int]templateFixture{10: {macros: []map[string]any{macroFx("A", "v", false)}, parents: []int{20}}}
	c, _, _ := newServiceResolveMux(t, []map[string]any{macroFx("D", "v", false)}, 10, tpls)
	eff, err := c.Services.ResolveMacros(t.Context(), 1)
	if !IsRouteNotFound(err) {
		t.Fatalf("err = %v, want a route-not-found APIError", err)
	}
	if !strings.Contains(err.Error(), "get service template 20") {
		t.Errorf("error %q does not name the failing template", err)
	}
	if eff != nil {
		t.Errorf("eff = %v, want nil on error", eff)
	}
}

func TestServiceService_ResolveMacros_NoMacrosIsNonNil(t *testing.T) {
	c, _, _ := newServiceResolveMux(t, nil, 0, nil)
	eff, err := c.Services.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	if eff == nil || len(eff) != 0 {
		t.Errorf("eff = %#v, want an empty non-nil slice", eff)
	}
}

func TestServiceService_ResolveMacros_CarriesFields(t *testing.T) {
	direct := macroFx("DIRECT", "dv", false)
	direct["description"] = "svc-desc"
	inherited := macroFx("INH", "iv", false)
	inherited["description"] = "tpl-desc"
	tpls := map[int]templateFixture{10: {macros: []map[string]any{inherited, macroFx("TPW", nil, true)}}}
	c, _, _ := newServiceResolveMux(t, []map[string]any{direct, macroFx("DPW", nil, true)}, 10, tpls)

	eff, err := c.Services.ResolveMacros(t.Context(), 1)
	if err != nil {
		t.Fatalf("ResolveMacros: %v", err)
	}
	str := func(s string) *string { return &s }
	want := []EffectiveMacro{
		{Name: "DIRECT", Value: str("dv"), Description: "svc-desc", Source: NamedRef{ID: 1, Name: "svc-1"}},
		{Name: "DPW", IsPassword: true, Source: NamedRef{ID: 1, Name: "svc-1"}},
		{Name: "INH", Value: str("iv"), Description: "tpl-desc", Inherited: true, Source: NamedRef{ID: 10, Name: "tpl-10"}},
		{Name: "TPW", IsPassword: true, Inherited: true, Source: NamedRef{ID: 10, Name: "tpl-10"}},
	}
	// reflect.DeepEqual dereferences Value, so a nil password value differs from
	// an empty string.
	if !reflect.DeepEqual(eff, want) {
		t.Errorf("effective = %+v, want %+v", eff, want)
	}
}

func TestServiceService_ResolveMacros_ServiceGetFailure(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET /centreon/api/latest/configuration/services/1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "No route found for \"GET /x\""})
	})
	eff, err := c.Services.ResolveMacros(t.Context(), 1)
	if !IsRouteNotFound(err) || eff != nil {
		t.Errorf("ResolveMacros = %v, %v; want nil and a route-not-found APIError", eff, err)
	}
}

func TestServiceService_DeleteMany(t *testing.T) {
	const path = "/centreon/api/latest/configuration/services/_delete"

	t.Run("partial failure returns every result and a BulkError", func(t *testing.T) {
		mux, c := newTestMux(t)
		serveBulk(t, mux, path, `{"ids":[5,6,9999]}`,
			`{"results":[{"href":"https:\/\/centreon.example.com\/centreon\/main.php?p=60201&o=w&service_id=5","status":204,"message":null},`+
				`{"href":"https:\/\/centreon.example.com\/centreon\/main.php?p=60201&o=w&service_id=6","status":204,"message":null},`+
				`{"href":"https:\/\/centreon.example.com\/centreon\/main.php?p=60201&o=w&service_id=9999","status":404,"message":"Service not found"}]}`)

		results, err := c.Services.DeleteMany(t.Context(), 5, 6, 9999)
		bulkErr, ok := errors.AsType[*BulkError](err)
		if !ok {
			t.Fatalf("DeleteMany error = %v, want *BulkError", err)
		}
		wantInt(t, "Total", bulkErr.Total, 3)
		wantInt(t, "len(Failed)", len(bulkErr.Failed), 1)
		wantInt(t, "Failed[0].ID", bulkErr.Failed[0].ID, 9999)
		wantInt(t, "Failed[0].Status", bulkErr.Failed[0].Status, http.StatusNotFound)
		wantStr(t, "Failed[0].Message", bulkErr.Failed[0].Message, "Service not found")
		wantInt(t, "len(results)", len(results), 3)
		for i, want := range []struct {
			id int
			ok bool
		}{{5, true}, {6, true}, {9999, false}} {
			wantInt(t, "results[i].ID", results[i].ID, want.id)
			wantBool(t, "results[i].OK()", results[i].OK(), want.ok)
		}
	})

	t.Run("all deleted returns nil error", func(t *testing.T) {
		mux, c := newTestMux(t)
		serveBulk(t, mux, path, `{"ids":[5,6]}`,
			`{"results":[{"href":"http:\/\/h\/centreon\/main.php?p=60201&o=w&service_id=5","status":204,"message":null},`+
				`{"href":"http:\/\/h\/centreon\/main.php?p=60201&o=w&service_id=6","status":204,"message":null}]}`)

		results, err := c.Services.DeleteMany(t.Context(), 5, 6)
		if err != nil {
			t.Fatalf("DeleteMany: %v", err)
		}
		wantInt(t, "len(results)", len(results), 2)
	})
}

func TestServiceService_Deploy(t *testing.T) {
	const path = "/centreon/api/latest/configuration/hosts/3/services/deploy"

	t.Run("created", func(t *testing.T) {
		mux, c := newTestMux(t)
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength != 0 || r.Header.Get("Content-Type") != "" {
				t.Errorf("request has a body: length %d, Content-Type %q", r.ContentLength, r.Header.Get("Content-Type"))
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"services":[{"id":4,"name":"cgc107-st","host_id":3,"geo_coords":null,"comment":null,"service_template_id":3,"check_command_id":null,"check_command_args":[],"active_check_enabled":2,"passive_check_enabled":2,"volatility_enabled":2,"notification_enabled":2,"freshness_checked":2,"flap_detection_enabled":2,"event_handler_enabled":2,"is_activated":true}]}`)
		})

		services, err := c.Services.Deploy(t.Context(), 3)
		if err != nil {
			t.Fatalf("Deploy: %v", err)
		}
		wantInt(t, "len(services)", len(services), 1)
		wantInt(t, "ID", services[0].ID, 4)
		wantStr(t, "Name", services[0].Name, "cgc107-st")
		wantInt(t, "HostID", services[0].HostID, 3)
		wantIntPtr(t, "ServiceTemplateID", services[0].ServiceTemplateID, 3)
		wantIntPtr(t, "ActiveCheckEnabled", services[0].ActiveCheckEnabled, 2)
		wantBoolPtr(t, "IsActivated", services[0].IsActivated, true)
		wantNilIntPtr(t, "NotificationInterval", services[0].NotificationInterval)
	})

	t.Run("nothing to deploy", func(t *testing.T) {
		mux, c := newTestMux(t)
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		services, err := c.Services.Deploy(t.Context(), 3)
		if err != nil {
			t.Fatalf("Deploy: %v", err)
		}
		if services != nil {
			t.Errorf("services = %+v, want nil", services)
		}
	})
}
