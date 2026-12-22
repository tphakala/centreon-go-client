package centreon

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

// checkMonitoringResource asserts all fields of a MonitoringResource against expected values.
func checkMonitoringResource(t *testing.T, label string, got, want *MonitoringResource) {
	t.Helper()
	checkMonitoringResourceIdentity(t, label, got, want)
	checkMonitoringResourceState(t, label, got, want)
	checkMonitoringResourceParent(t, label, got.Parent, want.Parent)
}

// checkMonitoringResourceIdentity asserts identity and metadata fields.
func checkMonitoringResourceIdentity(t *testing.T, label string, got, want *MonitoringResource) {
	t.Helper()
	if got.ID != want.ID {
		t.Errorf("%s.ID = %d, want %d", label, got.ID, want.ID)
	}
	if got.Name != want.Name {
		t.Errorf("%s.Name = %q, want %q", label, got.Name, want.Name)
	}
	if got.Type != want.Type {
		t.Errorf("%s.Type = %q, want %q", label, got.Type, want.Type)
	}
	if got.Alias != want.Alias {
		t.Errorf("%s.Alias = %q, want %q", label, got.Alias, want.Alias)
	}
	if got.FQDN != want.FQDN {
		t.Errorf("%s.FQDN = %q, want %q", label, got.FQDN, want.FQDN)
	}
	if got.HostID != want.HostID {
		t.Errorf("%s.HostID = %d, want %d", label, got.HostID, want.HostID)
	}
	if got.ServiceID != want.ServiceID {
		t.Errorf("%s.ServiceID = %d, want %d", label, got.ServiceID, want.ServiceID)
	}
	if got.MonitoringServerName != want.MonitoringServerName {
		t.Errorf("%s.MonitoringServerName = %q, want %q", label, got.MonitoringServerName, want.MonitoringServerName)
	}
}

// checkMonitoringResourceState asserts status and operational state fields.
func checkMonitoringResourceState(t *testing.T, label string, got, want *MonitoringResource) {
	t.Helper()
	if got.Status != want.Status {
		t.Errorf("%s.Status = %+v, want %+v", label, got.Status, want.Status)
	}
	if got.IsInDowntime != want.IsInDowntime {
		t.Errorf("%s.IsInDowntime = %v, want %v", label, got.IsInDowntime, want.IsInDowntime)
	}
	if got.IsAcknowledged != want.IsAcknowledged {
		t.Errorf("%s.IsAcknowledged = %v, want %v", label, got.IsAcknowledged, want.IsAcknowledged)
	}
	if got.Information != want.Information {
		t.Errorf("%s.Information = %q, want %q", label, got.Information, want.Information)
	}
	if got.Tries != want.Tries {
		t.Errorf("%s.Tries = %q, want %q", label, got.Tries, want.Tries)
	}
	if got.LastStatusChange != want.LastStatusChange {
		t.Errorf("%s.LastStatusChange = %q, want %q", label, got.LastStatusChange, want.LastStatusChange)
	}
	if got.IsInFlapping != want.IsInFlapping {
		t.Errorf("%s.IsInFlapping = %v, want %v", label, got.IsInFlapping, want.IsInFlapping)
	}
	if got.HasActiveChecksEnabled != want.HasActiveChecksEnabled {
		t.Errorf("%s.HasActiveChecksEnabled = %v, want %v", label, got.HasActiveChecksEnabled, want.HasActiveChecksEnabled)
	}
	if got.HasPassiveChecksEnabled != want.HasPassiveChecksEnabled {
		t.Errorf("%s.HasPassiveChecksEnabled = %v, want %v", label, got.HasPassiveChecksEnabled, want.HasPassiveChecksEnabled)
	}
	if got.Duration != want.Duration {
		t.Errorf("%s.Duration = %q, want %q", label, got.Duration, want.Duration)
	}
	if got.LastCheck != want.LastCheck {
		t.Errorf("%s.LastCheck = %q, want %q", label, got.LastCheck, want.LastCheck)
	}
	if !reflect.DeepEqual(got.PerformanceData, want.PerformanceData) {
		t.Errorf("%s.PerformanceData = %v, want %v", label, got.PerformanceData, want.PerformanceData)
	}
	if got.NotificationEnabled != want.NotificationEnabled {
		t.Errorf("%s.NotificationEnabled = %v, want %v", label, got.NotificationEnabled, want.NotificationEnabled)
	}
}

// checkMonitoringResourceParent asserts parent fields or nil-ness.
func checkMonitoringResourceParent(t *testing.T, label string, got, want *MonitoringResourceParent) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s.Parent = %+v, want nil", label, got)
		}
		return
	}
	if got == nil {
		t.Fatalf("%s.Parent is nil, want %+v", label, want)
	}
	if *got != *want {
		t.Errorf("%s.Parent = %+v, want %+v", label, *got, *want)
	}
}

func TestMonitoringResourceService_List(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/resources", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":                      1,
					"name":                    "host-01",
					"type":                    "host",
					"alias":                   "Primary host",
					"fqdn":                    "host-01.example.com",
					"host_id":                 1,
					"monitoring_server_name":  "Central",
					"parent":                  nil,
					"status":                  map[string]any{"code": 0, "name": "UP", "severity_code": 5},
					"is_in_downtime":          false,
					"is_acknowledged":         false,
					"information":             "OK - 10.0.0.1 rta 0.5ms lost 0%",
					"tries":                   "1/3 (H)",
					"last_status_change":      "2026-04-01T20:10:45+03:00",
					"is_notification_enabled": true,
				},
				{
					"id":                     5447,
					"name":                   "DB Content",
					"type":                   "service",
					"alias":                  nil,
					"fqdn":                   nil,
					"host_id":                5643,
					"service_id":             5447,
					"monitoring_server_name": "Central",
					"parent": map[string]any{
						"id":     5643,
						"name":   "Report_test_server",
						"type":   "host",
						"status": map[string]any{"code": 0, "name": "UP", "severity_code": 5},
					},
					"status":                  map[string]any{"code": 2, "name": "CRITICAL", "severity_code": 1},
					"is_in_downtime":          false,
					"is_acknowledged":         true,
					"information":             "CRITICAL - Unexpected output",
					"tries":                   "2/2 (H)",
					"last_status_change":      "2026-03-27T15:44:27+02:00",
					"is_notification_enabled": true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
		})
	})

	resp, err := c.Monitoring.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
	}

	checkMonitoringResource(t, "Result[0]", &resp.Result[0], &MonitoringResource{
		ID: 1, Name: "host-01", Type: "host",
		Alias: "Primary host", FQDN: "host-01.example.com",
		HostID: 1, MonitoringServerName: "Central",
		Status:              ResourceStatus{Code: 0, Name: "UP", SeverityCode: 5},
		Information:         "OK - 10.0.0.1 rta 0.5ms lost 0%",
		Tries:               "1/3 (H)",
		LastStatusChange:    "2026-04-01T20:10:45+03:00",
		NotificationEnabled: true,
	})

	checkMonitoringResource(t, "Result[1]", &resp.Result[1], &MonitoringResource{
		ID: 5447, Name: "DB Content", Type: "service",
		HostID: 5643, ServiceID: 5447, MonitoringServerName: "Central",
		Parent: &MonitoringResourceParent{
			ID: 5643, Name: "Report_test_server", Type: "host",
			Status: ResourceStatus{Code: 0, Name: "UP", SeverityCode: 5},
		},
		Status:              ResourceStatus{Code: 2, Name: "CRITICAL", SeverityCode: 1},
		IsAcknowledged:      true,
		Information:         "CRITICAL - Unexpected output",
		Tries:               "2/2 (H)",
		LastStatusChange:    "2026-03-27T15:44:27+02:00",
		NotificationEnabled: true,
	})
}

func TestMonitoringResourceService_GetHost(t *testing.T) {
	mux, c := newTestMux(t)

	// The per-id detail endpoint uses a different top-level shape than List: it
	// sends "in_downtime"/"acknowledged" (no is_ prefix) and omits "host_id" and
	// "is_notification_enabled". Both flags are set true so a decode against the
	// list-shaped keys (the original bug) would fail this test.
	mux.HandleFunc("GET /centreon/api/latest/monitoring/resources/hosts/42", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id":                     42,
			"name":                   "host-42",
			"type":                   "host",
			"fqdn":                   "host-42.example.com",
			"monitoring_server_name": "Central",
			"parent":                 nil,
			"status":                 map[string]any{"code": 0, "name": "UP", "severity_code": 5},
			"in_downtime":            true,
			"acknowledged":           true,
			"information":            "OK - host-42 rta 0.2ms lost 0%",
			"tries":                  "1/2 (H)",
			"last_status_change":     "2026-04-01T12:00:00+03:00",
		})
	})

	resource, err := c.Monitoring.GetHost(t.Context(), 42)
	if err != nil {
		t.Fatalf("GetHost: %v", err)
	}

	checkMonitoringResource(t, "host", resource, &MonitoringResource{
		ID: 42, Name: "host-42", Type: "host",
		FQDN: "host-42.example.com", HostID: 42,
		MonitoringServerName: "Central",
		Status:               ResourceStatus{Code: 0, Name: "UP", SeverityCode: 5},
		IsInDowntime:         true,
		IsAcknowledged:       true,
		Information:          "OK - host-42 rta 0.2ms lost 0%",
		Tries:                "1/2 (H)",
		LastStatusChange:     "2026-04-01T12:00:00+03:00",
		// NotificationEnabled stays false: the detail endpoint omits it.
	})
}

func TestMonitoringResourceService_GetService(t *testing.T) {
	mux, c := newTestMux(t)

	// Detail shape: "acknowledged" true, and no host_id/service_id or
	// is_notification_enabled. HostID and ServiceID must be filled from the call
	// arguments (10 and 5), not from the wire.
	mux.HandleFunc("GET /centreon/api/latest/monitoring/resources/hosts/10/services/5", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id":                     5,
			"name":                   "Ping",
			"type":                   "service",
			"monitoring_server_name": "Central",
			"parent": map[string]any{
				"id":     10,
				"name":   "web01",
				"type":   "host",
				"status": map[string]any{"code": 0, "name": "UP", "severity_code": 5},
			},
			"status":             map[string]any{"code": 0, "name": "OK", "severity_code": 5},
			"in_downtime":        false,
			"acknowledged":       true,
			"information":        "OK - rta 0.5ms lost 0%",
			"tries":              "1/3 (H)",
			"last_status_change": "2026-04-01T08:00:00+03:00",
			"flapping":           false,
			"active_checks":      false,
			"passive_checks":     true,
		})
	})

	resource, err := c.Monitoring.GetService(t.Context(), 10, 5)
	if err != nil {
		t.Fatalf("GetService: %v", err)
	}

	checkMonitoringResource(t, "service", resource, &MonitoringResource{
		ID: 5, Name: "Ping", Type: "service",
		HostID: 10, ServiceID: 5, MonitoringServerName: "Central",
		Parent: &MonitoringResourceParent{
			ID: 10, Name: "web01", Type: "host",
			Status: ResourceStatus{Code: 0, Name: "UP", SeverityCode: 5},
		},
		Status:           ResourceStatus{Code: 0, Name: "OK", SeverityCode: 5},
		IsAcknowledged:   true,
		Information:      "OK - rta 0.5ms lost 0%",
		Tries:            "1/3 (H)",
		LastStatusChange: "2026-04-01T08:00:00+03:00",
		// NotificationEnabled stays false: the detail endpoint omits it.
		HasPassiveChecksEnabled: true,
	})
}

func TestMonitoringResourceService_GetMetaService(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/resources/metaservices/7", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"uuid":                   "m7",
			"id":                     7,
			"name":                   "avg-load",
			"type":                   "metaservice",
			"monitoring_server_name": "Central",
			"parent":                 nil,
			"status":                 map[string]any{"code": 3, "name": "UNKNOWN", "severity_code": 3, "type": 0},
			"in_downtime":            true,
			"acknowledged":           true,
			"information":            "no data",
			"tries":                  "1/3(S)",
			"last_status_change":     "2026-12-22T08:47:22+00:00",
			"calculation_type":       "average",
			"flapping":               true,
			"active_checks":          true,
			"passive_checks":         false,
			"duration":               "9m 45s",
			"performance_data":       "value=1",
			"last_check":             "2026-12-22T08:48:07+00:00",
		})
	})

	resource, err := c.Monitoring.GetMetaService(t.Context(), 7)
	if err != nil {
		t.Fatalf("GetMetaService: %v", err)
	}

	// HostID and ServiceID stay 0: a meta-service has neither. LastCheck stays
	// empty: the detail endpoint sends it in another format than List.
	perfData := "value=1"
	checkMonitoringResource(t, "metaservice", resource, &MonitoringResource{
		ID: 7, Name: "avg-load", Type: "metaservice", MonitoringServerName: "Central",
		Status:           ResourceStatus{Code: 3, Name: "UNKNOWN", SeverityCode: 3},
		IsInDowntime:     true,
		IsAcknowledged:   true,
		Information:      "no data",
		Tries:            "1/3(S)",
		LastStatusChange: "2026-12-22T08:47:22+00:00",

		IsInFlapping:           true,
		HasActiveChecksEnabled: true,
		Duration:               "9m 45s",
		PerformanceData:        &perfData,
	})
}

// TestMonitoringResource_RoundTrip verifies that the struct deserializes
// correctly from the exact JSON the live Centreon API returns.
func TestMonitoringResource_RoundTrip(t *testing.T) {
	apiJSON := `{
		"uuid": "h5643-s5447",
		"id": 5447,
		"type": "service",
		"name": "DB Content",
		"alias": null,
		"fqdn": null,
		"host_id": 5643,
		"service_id": 5447,
		"monitoring_server_name": "Central",
		"parent": {
			"uuid": "h5643",
			"id": 5643,
			"name": "Report_test_server",
			"type": "host",
			"short_type": "h",
			"status": {"code": 0, "name": "UP", "severity_code": 5},
			"alias": "test report server",
			"fqdn": "10.204.74.23"
		},
		"status": {"code": 2, "name": "CRITICAL", "severity_code": 1},
		"is_in_downtime": false,
		"is_acknowledged": true,
		"is_in_flapping": false,
		"has_active_checks_enabled": true,
		"has_passive_checks_enabled": true,
		"last_status_change": "2026-03-27T15:44:27+02:00",
		"tries": "2/2 (H)",
		"information": "CRITICAL - Unexpected output: ...",
		"is_notification_enabled": true,
		"severity": null
	}`

	var r MonitoringResource
	if err := json.Unmarshal([]byte(apiJSON), &r); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	checkMonitoringResource(t, "resource", &r, &MonitoringResource{
		ID: 5447, Name: "DB Content", Type: "service",
		HostID: 5643, ServiceID: 5447, MonitoringServerName: "Central",
		Parent: &MonitoringResourceParent{
			ID: 5643, Name: "Report_test_server", Type: "host",
			Status: ResourceStatus{Code: 0, Name: "UP", SeverityCode: 5},
		},
		Status:                  ResourceStatus{Code: 2, Name: "CRITICAL", SeverityCode: 1},
		IsAcknowledged:          true,
		Information:             "CRITICAL - Unexpected output: ...",
		Tries:                   "2/2 (H)",
		LastStatusChange:        "2026-03-27T15:44:27+02:00",
		NotificationEnabled:     true,
		HasActiveChecksEnabled:  true,
		HasPassiveChecksEnabled: true,
	})
}

// TestTypedResourceFilters covers every typed /monitoring/resources array-filter
// helper: each must accumulate its values under the exact query-param key
// Centreon expects.
func TestTypedResourceFilters(t *testing.T) {
	cases := []struct {
		name    string
		option  ListOption
		wantKey string
		wantVal []string
	}{
		{"WithResourceTypes", WithResourceTypes("host", "service"), "types", []string{"host", "service"}},
		{"WithStatuses", WithStatuses("OK", "WARNING"), "statuses", []string{"OK", "WARNING"}},
		{"WithStatusTypes", WithStatusTypes("hard"), "status_types", []string{"hard"}},
		{"WithStates", WithStates("unhandled_problems"), "states", []string{"unhandled_problems"}},
		{"WithHostGroupNames", WithHostGroupNames("ESX-Paris"), "hostgroup_names", []string{"ESX-Paris"}},
		{"WithServiceGroupNames", WithServiceGroupNames("SG-Web"), "servicegroup_names", []string{"SG-Web"}},
		{"WithHostCategoryNames", WithHostCategoryNames("Linux"), "host_category_names", []string{"Linux"}},
		{"WithServiceCategoryNames", WithServiceCategoryNames("Ping"), "service_category_names", []string{"Ping"}},
		{"WithMonitoringServerNames", WithMonitoringServerNames("Central"), "monitoring_server_names", []string{"Central"}},
		{"WithHostSeverityNames", WithHostSeverityNames("Gold"), "host_severity_names", []string{"Gold"}},
		{"WithServiceSeverityNames", WithServiceSeverityNames("P1"), "service_severity_names", []string{"P1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := &ListOptions{}
			tc.option(opts)
			if len(opts.ArrayFilters) != 1 {
				t.Fatalf("ArrayFilters has %d keys, want exactly 1: %v", len(opts.ArrayFilters), opts.ArrayFilters)
			}
			wantStrSlice(t, tc.wantKey, opts.ArrayFilters[tc.wantKey], tc.wantVal)
		})
	}
}

// TestMonitoringList_ArrayFilterOnWire confirms a typed filter reaches the wire
// as a JSON-scalar query param through List -> queryParams -> get.
func TestMonitoringList_ArrayFilterOnWire(t *testing.T) {
	mux, c := newTestMux(t)
	var gotQuery string
	mux.HandleFunc("GET /centreon/api/latest/monitoring/resources", func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []MonitoringResource{},
			"meta":   map[string]any{"page": 1, "limit": 10, "total": 0},
		})
	})

	_, err := c.Monitoring.List(t.Context(), WithStatuses("OK", "WARNING"), WithResourceTypes("host"))
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	// RawQuery is percent-encoded; decode before asserting on the JSON payload.
	vals, err := url.ParseQuery(gotQuery)
	if err != nil {
		t.Fatalf("ParseQuery(%q): %v", gotQuery, err)
	}
	if got, want := vals.Get("statuses"), `["OK","WARNING"]`; got != want {
		t.Errorf("statuses = %q, want %q", got, want)
	}
	if got, want := vals.Get("types"), `["host"]`; got != want {
		t.Errorf("types = %q, want %q", got, want)
	}
}

// TestMonitoringResourceService_Count checks the whole query, because Centreon
// answers HTTP 422 without search or all_pages and stops counting at 1000
// without all_pages=true, and that Count and Total are not swapped.
func TestMonitoringResourceService_Count(t *testing.T) {
	cases := []struct {
		name string
		opts []ListOption
		want url.Values
	}{
		{
			name: "no options",
			want: url.Values{"all_pages": {"true"}, "search": {"{}"}},
		},
		{
			name: "filters are sent, paging and sort are not",
			opts: []ListOption{
				WithResourceTypes("service"), WithPage(2), WithLimit(5),
				WithSort(map[string]string{"name": "ASC"}),
			},
			want: url.Values{"all_pages": {"true"}, "search": {"{}"}, "types": {`["service"]`}},
		},
		{
			name: "the caller's search is sent",
			opts: []ListOption{WithSearch(Lk("name", "%Ping%"))},
			want: url.Values{"all_pages": {"true"}, "search": {`{"name":{"$lk":"%Ping%"}}`}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			mux.HandleFunc("GET /centreon/api/latest/monitoring/resources/count", func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query(); !reflect.DeepEqual(got, tc.want) {
					t.Errorf("query = %v, want %v", got, tc.want)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"count":2,"is_approximate":false,"meta":{"search":{},"total":3}}`)
			})

			got, err := c.Monitoring.Count(t.Context(), tc.opts...)
			if err != nil {
				t.Fatalf("Count: %v", err)
			}
			if want := (MonitoringResourceCount{Count: 2, Total: 3}); *got != want {
				t.Errorf("Count = %+v, want %+v", *got, want)
			}
		})
	}
}

// TestMonitoringResourceService_Count_Errors checks that a refused filter value
// surfaces as an *APIError, and that a search that cannot be encoded fails
// before a request.
func TestMonitoringResourceService_Count_Errors(t *testing.T) {
	mux, c := newTestMux(t)
	var requests int
	mux.HandleFunc("GET /centreon/api/latest/monitoring/resources/count", func(w http.ResponseWriter, _ *http.Request) {
		requests++
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 2, "message": "Value provided for types parameter is not supported (was: bogus)",
		})
	})

	got, err := c.Monitoring.Count(t.Context(), WithSearch(Eq("name", func() {})))
	if err == nil || got != nil {
		t.Errorf("Count with an unencodable search = %+v, %v, want nil and an error", got, err)
	}
	wantInt(t, "requests after the unencodable search", requests, 0)

	got, err = c.Monitoring.Count(t.Context(), WithResourceTypes("bogus"))
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusInternalServerError || got != nil {
		t.Errorf("Count with an unknown type = %+v, %v, want nil and an *APIError with HTTP 500", got, err)
	}
}

// TestMonitoringResource_Decode_EnrichedFields covers the fields added for #68
// on the unified resource: the flapping flag, duration, last_check, the check
// toggles, and performance_data, plus severity/icon as *json.RawMessage
// decoding a JSON null to a nil pointer.
func TestMonitoringResource_Decode_EnrichedFields(t *testing.T) {
	raw := `{
		"id": 1, "name": "Centreon-Server", "type": "host",
		"is_in_downtime": false, "is_acknowledged": false, "is_in_flapping": true,
		"duration": "22h 49m", "last_check": "1h 6m",
		"performance_data": "rta=0.2ms;;;0",
		"has_active_checks_enabled": true, "has_passive_checks_enabled": false,
		"is_notification_enabled": true,
		"severity": null, "icon": null,
		"status": {"code": 1, "name": "DOWN", "severity_code": 1}
	}`
	var r MonitoringResource
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	wantBool(t, "IsInFlapping", r.IsInFlapping, true)
	wantStr(t, "Duration", r.Duration, "22h 49m")
	wantStr(t, "LastCheck", r.LastCheck, "1h 6m")
	wantStrPtr(t, "PerformanceData", r.PerformanceData, "rta=0.2ms;;;0")
	wantBool(t, "HasActiveChecksEnabled", r.HasActiveChecksEnabled, true)
	wantBool(t, "HasPassiveChecksEnabled", r.HasPassiveChecksEnabled, false)
	// A JSON null nested object decodes into a nil pointer for a *json.RawMessage.
	if r.Severity != nil {
		t.Errorf("Severity = %s, want nil (null in JSON)", *r.Severity)
	}
	if r.Icon != nil {
		t.Errorf("Icon = %s, want nil (null in JSON)", *r.Icon)
	}
}

// TestMonitoringResource_Decode_NullAndAbsent pins that a null performance_data
// and an absent one both decode to a nil pointer, that null/absent severity and
// icon keys leave the *json.RawMessage nil, and that a present severity object
// decodes to a non-nil pointer to its raw bytes.
func TestMonitoringResource_Decode_NullAndAbsent(t *testing.T) {
	nullPerf := `{"id": 1, "name": "h", "type": "host", "performance_data": null, "severity": null}`
	var r1 MonitoringResource
	if err := json.Unmarshal([]byte(nullPerf), &r1); err != nil {
		t.Fatalf("Unmarshal null: %v", err)
	}
	wantNilStrPtr(t, "PerformanceData (null)", r1.PerformanceData)
	if r1.Severity != nil {
		t.Errorf("Severity = %s, want nil (null in JSON)", *r1.Severity)
	}

	absent := `{"id": 1, "name": "h", "type": "host"}`
	var r2 MonitoringResource
	if err := json.Unmarshal([]byte(absent), &r2); err != nil {
		t.Fatalf("Unmarshal absent: %v", err)
	}
	wantNilStrPtr(t, "PerformanceData (absent)", r2.PerformanceData)
	if r2.Severity != nil {
		t.Errorf("Severity = %s, want nil (key absent)", *r2.Severity)
	}
	if r2.Icon != nil {
		t.Errorf("Icon = %s, want nil (key absent)", *r2.Icon)
	}

	// The severity object is captured from Centreon Web 25.10.20.
	present := `{"id":1,"name":"Ping","type":"service","severity":{"id":1,"name":"rt-ss","level":3,"type":0,"icon":{"id":1,"name":"rt-icon","url":"/centreon/img/media/rt/rt-icon.png"}}}`
	var r3 MonitoringResource
	if err := json.Unmarshal([]byte(present), &r3); err != nil {
		t.Fatalf("Unmarshal present: %v", err)
	}
	if r3.Severity == nil {
		t.Fatal("Severity = nil, want non-nil for a present object")
	}
	var sev struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Level int    `json:"level"`
		Type  int    `json:"type"`
	}
	if err := json.Unmarshal(*r3.Severity, &sev); err != nil {
		t.Fatalf("decode severity raw bytes: %v", err)
	}
	wantInt(t, "severity.id", sev.ID, 1)
	wantStr(t, "severity.name", sev.Name, "rt-ss")
	wantInt(t, "severity.level", sev.Level, 3)
	wantInt(t, "severity.type", sev.Type, 0)
}
