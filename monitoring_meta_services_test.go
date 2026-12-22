package centreon

import (
	"net/http"
	"testing"
	"time"
)

func TestMonitoringMetaServiceService_Metrics(t *testing.T) {
	mux, c := newTestMux(t)

	var gotLimit, gotSort string
	mux.HandleFunc("GET /centreon/api/latest/monitoring/metaservices/7/metrics", func(w http.ResponseWriter, r *http.Request) {
		gotLimit = r.URL.Query().Get("limit")
		gotSort = r.URL.Query().Get("sort_by")
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id": 3, "name": "rta", "unit": "ms", "value": 0.075,
					"resource": map[string]any{
						"id": 21, "name": "Ping", "type": "service", "status": nil,
						"parent": map[string]any{"id": 11, "name": "web01", "type": "host", "parent": nil, "status": nil},
					},
				},
			},
			"meta": map[string]any{"page": 1, "limit": 2, "total": 1},
		})
	})

	resp, err := c.MonitoringMetaServices.Metrics(t.Context(), 7, WithLimit(2))
	if err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	wantStr(t, "limit", gotLimit, "2")
	wantStr(t, "default sort_by", gotSort, `{"id":"ASC"}`)
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}

	m := resp.Result[0]
	wantInt(t, "ID", m.ID, 3)
	wantStr(t, "Name", m.Name, "rta")
	wantStr(t, "Unit", m.Unit, "ms")
	if m.Value != 0.075 {
		t.Errorf("Value = %v, want 0.075", m.Value)
	}
	wantInt(t, "Resource.ID", m.Resource.ID, 21)
	wantStr(t, "Resource.Name", m.Resource.Name, "Ping")
	wantStr(t, "Resource.Type", m.Resource.Type, "service")
	host := m.Resource.Parent
	if host == nil {
		t.Fatal("Resource.Parent is nil, want the host")
	}
	wantInt(t, "Parent.ID", host.ID, 11)
	wantStr(t, "Parent.Name", host.Name, "web01")
	wantStr(t, "Parent.Type", host.Type, "host")

	if _, err := c.MonitoringMetaServices.Metrics(t.Context(), 7, WithSort(map[string]string{"name": "DESC"})); err != nil {
		t.Fatalf("Metrics with WithSort: %v", err)
	}
	wantStr(t, "caller's sort_by", gotSort, `{"name":"DESC"}`)
}

// TestMonitoringMetaServiceService_Timeline registers only the singular
// "metaservice" path, the one Centreon serves.
func TestMonitoringMetaServiceService_Timeline(t *testing.T) {
	mux, c := newTestMux(t)

	var gotLimit string
	mux.HandleFunc("GET /centreon/api/latest/monitoring/metaservice/7/timeline", func(w http.ResponseWriter, r *http.Request) {
		gotLimit = r.URL.Query().Get("limit")
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{"id": 26, "type": "event", "date": "2026-12-22T08:48:01Z", "content": "no data"},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.MonitoringMetaServices.Timeline(t.Context(), 7, WithLimit(5))
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	wantStr(t, "limit", gotLimit, "5")
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	want := TimelineEvent{ID: 26, Type: "event", Content: "no data", Date: time.Date(2026, 12, 22, 8, 48, 1, 0, time.UTC)}
	if resp.Result[0] != want {
		t.Errorf("event = %+v, want %+v", resp.Result[0], want)
	}
}
