package centreon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
)

// checkLookup serves rows, a JSON array, on path and checks that list returns
// want. An unexpected path gets the mux's 404 and fails the List call.
func checkLookup[T comparable](
	t *testing.T,
	mux *http.ServeMux,
	path, rows string,
	list func(context.Context, ...ListOption) (*ListResponse[T], error),
	want []T,
) {
	t.Helper()
	mux.HandleFunc("GET /centreon/api/latest"+path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"result":%s,"meta":{"page":1,"limit":10,"search":{},"sort_by":{},"total":%d}}`, rows, len(want))
	})

	resp, err := list(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !slices.Equal(resp.Result, want) {
		t.Errorf("Result = %+v, want %+v", resp.Result, want)
	}
	wantInt(t, "Meta.Total", resp.Meta.Total, len(want))
}

// TestMonitoringLookups_List checks the path and the element decoding of every
// lookup field on Client. The rows are captured from Centreon Web 25.10.20.
func TestMonitoringLookups_List(t *testing.T) {
	mux, c := newTestMux(t)

	t.Run("host categories", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/hosts/categories",
			`[{"id":1,"name":"rt-hc-a"},{"id":2,"name":"rt-hc-b"}]`,
			c.MonitoringHostCategories.List,
			[]MonitoringCategory{{ID: 1, Name: "rt-hc-a"}, {ID: 2, Name: "rt-hc-b"}})
	})
	t.Run("service categories", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/services/categories",
			`[{"id":5,"name":"rt-sc-a"},{"id":6,"name":"rt-sc-b"}]`,
			c.MonitoringServiceCategories.List,
			[]MonitoringCategory{{ID: 5, Name: "rt-sc-a"}, {ID: 6, Name: "rt-sc-b"}})
	})
	t.Run("host groups", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/hostgroups",
			`[{"id":1,"name":"rt-hg-a"},{"id":2,"name":"rt-hg-b"}]`,
			c.MonitoringHostGroups.List,
			[]MonitoringHostGroup{{ID: 1, Name: "rt-hg-a"}, {ID: 2, Name: "rt-hg-b"}})
	})
	t.Run("service groups", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/servicegroups",
			`[{"id":1,"name":"rt-sg-a"},{"id":2,"name":"rt-sg-b"}]`,
			c.MonitoringServiceGroups.List,
			[]MonitoringServiceGroup{{ID: 1, Name: "rt-sg-a"}, {ID: 2, Name: "rt-sg-b"}})
	})
	t.Run("host severities", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/severities/host",
			`[{"id":3,"name":"rt-hs","level":2,"type":"host","icon":{"id":1,"name":"rt-icon","url":"rt\/rt-icon.png"}}]`,
			c.MonitoringHostSeverities.List,
			[]MonitoringSeverity{{
				ID: 3, Name: "rt-hs", Level: 2, Type: "host",
				Icon: MonitoringSeverityIcon{ID: 1, Name: "rt-icon", URL: "rt/rt-icon.png"},
			}})
	})
	t.Run("service severities", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/severities/service",
			`[{"id":7,"name":"rt-ss","level":3,"type":"service","icon":{"id":1,"name":"rt-icon","url":"rt\/rt-icon.png"}}]`,
			c.MonitoringServiceSeverities.List,
			[]MonitoringSeverity{{
				ID: 7, Name: "rt-ss", Level: 3, Type: "service",
				Icon: MonitoringSeverityIcon{ID: 1, Name: "rt-icon", URL: "rt/rt-icon.png"},
			}})
	})
	t.Run("service names", func(t *testing.T) {
		checkLookup(t, mux, "/monitoring/services/names",
			`[{"name":"HTTP"},{"name":"Ping"}]`,
			c.MonitoringServiceNames.List,
			[]MonitoringServiceName{{Name: "HTTP"}, {Name: "Ping"}})
	})
}

// TestMonitoringLookups_All checks that All forwards the caller's options and
// asks for the second page.
func TestMonitoringLookups_All(t *testing.T) {
	mux, c := newTestMux(t)
	first, second := MonitoringHostGroup{ID: 1, Name: "rt-hg-a"}, MonitoringHostGroup{ID: 2, Name: "rt-hg-b"}
	mux.HandleFunc("GET /centreon/api/latest/monitoring/hostgroups", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		wantStr(t, "limit", q.Get("limit"), "1")
		row := first
		switch page := q.Get("page"); page {
		case "1":
		case "2":
			row = second
		default:
			t.Errorf("unexpected page %q", page)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []MonitoringHostGroup{row},
			"meta":   map[string]any{"limit": 1, "total": 2},
		})
	})

	var got []MonitoringHostGroup
	for g, err := range c.MonitoringHostGroups.All(t.Context(), WithLimit(1)) {
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		got = append(got, *g)
	}
	if want := []MonitoringHostGroup{first, second}; !slices.Equal(got, want) {
		t.Errorf("All = %+v, want %+v", got, want)
	}
}

// TestMonitoringSeverityIcon_NullName pins that a null icon name decodes to an
// empty string.
func TestMonitoringSeverityIcon_NullName(t *testing.T) {
	var got MonitoringSeverityIcon
	if err := json.Unmarshal([]byte(`{"id":1,"name":null,"url":"rt/rt-icon.png"}`), &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if want := (MonitoringSeverityIcon{ID: 1, URL: "rt/rt-icon.png"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
