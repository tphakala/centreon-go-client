package centreon

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDowntimeService_List(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":                1,
					"host_id":           10,
					"author_id":         nil,
					"author_name":       "Downtime cycle",
					"comment":           "[Downtime cycle #1]",
					"is_fixed":          true,
					"start_time":        "2024-01-15T08:00:00Z",
					"end_time":          "2024-01-15T10:00:00Z",
					"actual_start_time": "2024-01-15T08:00:00Z",
					"actual_end_time":   "2024-01-15T10:00:01Z",
					"duration":          7200,
					"poller_id":         1,
					"is_cancelled":      false,
					"is_started":        true,
				},
				{
					"id":           2,
					"host_id":      10,
					"service_id":   5,
					"author_id":    42,
					"author_name":  "admin",
					"comment":      "Service downtime",
					"is_fixed":     false,
					"start_time":   "2024-01-15T08:00:00Z",
					"end_time":     "2024-01-15T10:00:00Z",
					"duration":     3600,
					"poller_id":    1,
					"is_cancelled": true,
					"is_started":   false,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
		})
	})

	resp, err := c.Downtimes.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
	}
	if resp.Result[0].Comment != "[Downtime cycle #1]" {
		t.Errorf("Result[0].Comment = %q, want %q", resp.Result[0].Comment, "[Downtime cycle #1]")
	}
	if resp.Result[1].ServiceID == nil || *resp.Result[1].ServiceID != 5 {
		t.Errorf("Result[1].ServiceID = %v, want 5", resp.Result[1].ServiceID)
	}
}

func TestDowntimeService_List_NullAuthorID(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{{
				"id":                1,
				"host_id":           10,
				"author_id":         nil,
				"author_name":       "Downtime cycle",
				"comment":           "[Downtime cycle #1]",
				"is_fixed":          true,
				"start_time":        "2024-01-15T08:00:00Z",
				"end_time":          "2024-01-15T10:00:00Z",
				"actual_start_time": "2024-01-15T08:00:00Z",
				"actual_end_time":   "2024-01-15T10:00:01Z",
				"duration":          7200,
				"poller_id":         1,
				"is_cancelled":      false,
				"is_started":        true,
			}},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.Downtimes.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	dt := resp.Result[0]
	if dt.AuthorID != nil {
		t.Errorf("AuthorID = %v, want nil", dt.AuthorID)
	}
	if dt.ActualStartTime == nil {
		t.Fatal("ActualStartTime is nil, want non-nil")
	}
	if dt.ActualEndTime == nil {
		t.Fatal("ActualEndTime is nil, want non-nil")
	}
	if dt.IsCancelled {
		t.Error("IsCancelled = true, want false")
	}
	if !dt.IsStarted {
		t.Error("IsStarted = false, want true")
	}
}

func TestDowntimeService_List_CancelledDowntime(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{{
				"id":           2,
				"host_id":      10,
				"service_id":   5,
				"author_id":    42,
				"author_name":  "admin",
				"comment":      "Service downtime",
				"is_fixed":     false,
				"start_time":   "2024-01-15T08:00:00Z",
				"end_time":     "2024-01-15T10:00:00Z",
				"duration":     3600,
				"poller_id":    1,
				"is_cancelled": true,
				"is_started":   false,
			}},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.Downtimes.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	dt := resp.Result[0]
	if dt.AuthorID == nil || *dt.AuthorID != 42 {
		t.Errorf("AuthorID = %v, want 42", dt.AuthorID)
	}
	if dt.ActualStartTime != nil {
		t.Errorf("ActualStartTime = %v, want nil", dt.ActualStartTime)
	}
	if dt.ActualEndTime != nil {
		t.Errorf("ActualEndTime = %v, want nil", dt.ActualEndTime)
	}
	if !dt.IsCancelled {
		t.Error("IsCancelled = false, want true")
	}
	if dt.IsStarted {
		t.Error("IsStarted = true, want false")
	}
}

func TestDowntimeService_Get(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/downtimes/42", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id":                42,
			"host_id":           10,
			"author_id":         nil,
			"author_name":       "Downtime cycle",
			"comment":           "Planned maintenance",
			"is_fixed":          true,
			"start_time":        "2024-01-15T08:00:00Z",
			"end_time":          "2024-01-15T10:00:00Z",
			"actual_start_time": "2024-01-15T08:00:00Z",
			"actual_end_time":   nil,
			"duration":          7200,
			"poller_id":         1,
			"is_cancelled":      false,
			"is_started":        true,
		})
	})

	dt, err := c.Downtimes.Get(t.Context(), 42)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if dt.ID != 42 {
		t.Errorf("ID = %d, want 42", dt.ID)
	}
	if dt.Comment != "Planned maintenance" {
		t.Errorf("Comment = %q, want %q", dt.Comment, "Planned maintenance")
	}
	if dt.AuthorID != nil {
		t.Errorf("AuthorID = %v, want nil", dt.AuthorID)
	}
	if dt.ActualStartTime == nil {
		t.Fatal("ActualStartTime is nil, want non-nil")
	}
	if dt.ActualEndTime != nil {
		t.Errorf("ActualEndTime = %v, want nil", dt.ActualEndTime)
	}
	if !dt.IsStarted {
		t.Error("IsStarted = false, want true")
	}
	if dt.IsCancelled {
		t.Error("IsCancelled = true, want false")
	}
}

func TestDowntimeService_Cancel(t *testing.T) {
	mux, c := newTestMux(t)

	var called bool
	mux.HandleFunc("DELETE /centreon/api/latest/monitoring/downtimes/7", func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.Downtimes.Cancel(t.Context(), 7); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestDowntimeService_ListForHost(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/10/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id":           1,
					"host_id":      10,
					"author_id":    1,
					"author_name":  "admin",
					"comment":      "Host maintenance",
					"is_fixed":     true,
					"start_time":   "2024-01-15T08:00:00Z",
					"end_time":     "2024-01-15T10:00:00Z",
					"duration":     7200,
					"poller_id":    1,
					"is_cancelled": false,
					"is_started":   true,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	resp, err := c.Downtimes.ListForHost(t.Context(), 10)
	if err != nil {
		t.Fatalf("ListForHost: %v", err)
	}
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	if resp.Result[0].HostID != 10 {
		t.Errorf("Result[0].HostID = %d, want 10", resp.Result[0].HostID)
	}
}

func TestDowntimeService_ListForService(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/10/services/5/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, ListResponse[Downtime]{
			Result: []Downtime{{ID: 1, HostID: 10, ServiceID: new(5), Comment: "svc downtime"}},
			Meta:   Meta{Page: 1, Limit: 10, Total: 1},
		})
	})

	resp, err := c.Downtimes.ListForService(t.Context(), 10, 5)
	if err != nil {
		t.Fatalf("ListForService: %v", err)
	}
	if len(resp.Result) != 1 {
		t.Fatalf("len(Result) = %d, want 1", len(resp.Result))
	}
	if resp.Result[0].ServiceID == nil || *resp.Result[0].ServiceID != 5 {
		t.Error("expected ServiceID 5")
	}
}

func TestDowntimeService_CreateForHost(t *testing.T) {
	mux, c := newTestMux(t)

	start := time.Date(2024, 1, 15, 8, 0, 0, 0, time.UTC)
	end := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	var called bool

	mux.HandleFunc("POST /centreon/api/latest/monitoring/hosts/10/downtimes", func(w http.ResponseWriter, r *http.Request) {
		called = true
		var req CreateHostDowntimeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if req.Comment != "Host maintenance" {
			t.Errorf("Comment = %q, want %q", req.Comment, "Host maintenance")
		}
		if !req.IsFixed {
			t.Error("IsFixed should be true")
		}
		if !req.StartTime.Equal(start) {
			t.Errorf("StartTime = %v, want %v", req.StartTime, start)
		}
		if !req.EndTime.Equal(end) {
			t.Errorf("EndTime = %v, want %v", req.EndTime, end)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	err := c.Downtimes.CreateForHost(t.Context(), 10, &CreateHostDowntimeRequest{
		Comment:   "Host maintenance",
		StartTime: start,
		EndTime:   end,
		IsFixed:   true,
		Duration:  7200,
	})
	if err != nil {
		t.Fatalf("CreateForHost: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestDowntimeService_CreateForService(t *testing.T) {
	mux, c := newTestMux(t)

	start := time.Date(2024, 1, 15, 8, 0, 0, 0, time.UTC)
	end := time.Date(2024, 1, 15, 9, 0, 0, 0, time.UTC)
	var called bool

	mux.HandleFunc("POST /centreon/api/latest/monitoring/hosts/10/services/5/downtimes", func(w http.ResponseWriter, r *http.Request) {
		called = true
		var req CreateServiceDowntimeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if req.Comment != "Service maintenance" {
			t.Errorf("Comment = %q, want %q", req.Comment, "Service maintenance")
		}
		if req.IsFixed {
			t.Error("IsFixed should be false")
		}
		if req.Duration != 3600 {
			t.Errorf("Duration = %d, want 3600", req.Duration)
		}
		if !req.StartTime.Equal(start) {
			t.Errorf("StartTime = %v, want %v", req.StartTime, start)
		}
		if !req.EndTime.Equal(end) {
			t.Errorf("EndTime = %v, want %v", req.EndTime, end)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	err := c.Downtimes.CreateForService(t.Context(), 10, 5, &CreateServiceDowntimeRequest{
		Comment:   "Service maintenance",
		StartTime: start,
		EndTime:   end,
		IsFixed:   false,
		Duration:  3600,
	})
	if err != nil {
		t.Fatalf("CreateForService: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
}

func TestDowntimeService_CreateForHost_WithServices(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("POST /centreon/api/latest/monitoring/hosts/10/downtimes", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["with_services"] != true {
			t.Errorf("with_services = %v, want true", body["with_services"])
		}
		w.WriteHeader(http.StatusNoContent)
	})

	err := c.Downtimes.CreateForHost(t.Context(), 10, &CreateHostDowntimeRequest{
		Comment:      "test",
		StartTime:    time.Now(),
		EndTime:      time.Now().Add(time.Hour),
		IsFixed:      true,
		WithServices: true,
	})
	if err != nil {
		t.Fatalf("CreateForHost: %v", err)
	}
}

func TestDowntimeService_CancelForHost(t *testing.T) {
	mux, c := newTestMux(t)

	var cancelledIDs []string

	// List endpoint returns 2 downtimes (1 active, 1 already cancelled)
	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/10/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{"id": 1, "host_id": 10, "comment": "dt1", "is_fixed": true,
					"start_time": "2024-01-15T08:00:00Z", "end_time": "2024-01-15T10:00:00Z",
					"duration": 7200, "poller_id": 1, "is_cancelled": false, "is_started": true,
					"author_name": "admin"},
				{"id": 2, "host_id": 10, "comment": "dt2", "is_fixed": true,
					"start_time": "2024-01-15T08:00:00Z", "end_time": "2024-01-15T10:00:00Z",
					"duration": 7200, "poller_id": 1, "is_cancelled": true, "is_started": false,
					"author_name": "admin"},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
		})
	})

	// Cancel endpoint — only downtime 1 should be cancelled (2 is already cancelled)
	mux.HandleFunc("DELETE /centreon/api/latest/monitoring/downtimes/1", func(w http.ResponseWriter, r *http.Request) {
		cancelledIDs = append(cancelledIDs, "1")
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.Downtimes.CancelForHost(t.Context(), 10); err != nil {
		t.Fatalf("CancelForHost: %v", err)
	}
	if len(cancelledIDs) != 1 {
		t.Fatalf("cancelled %d downtimes, want 1", len(cancelledIDs))
	}
	if cancelledIDs[0] != "1" {
		t.Errorf("cancelled ID = %q, want %q", cancelledIDs[0], "1")
	}
}

func TestDowntimeService_CancelForService(t *testing.T) {
	mux, c := newTestMux(t)

	var cancelledIDs []string

	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/10/services/5/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{"id": 3, "host_id": 10, "service_id": 5, "comment": "svc dt",
					"is_fixed": true, "start_time": "2024-01-15T08:00:00Z",
					"end_time": "2024-01-15T10:00:00Z", "duration": 3600,
					"poller_id": 1, "is_cancelled": false, "is_started": true,
					"author_name": "admin"},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})

	mux.HandleFunc("DELETE /centreon/api/latest/monitoring/downtimes/3", func(w http.ResponseWriter, r *http.Request) {
		cancelledIDs = append(cancelledIDs, "3")
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.Downtimes.CancelForService(t.Context(), 10, 5); err != nil {
		t.Fatalf("CancelForService: %v", err)
	}
	if len(cancelledIDs) != 1 {
		t.Fatalf("cancelled %d downtimes, want 1", len(cancelledIDs))
	}
	if cancelledIDs[0] != "3" {
		t.Errorf("cancelled ID = %q, want %q", cancelledIDs[0], "3")
	}
}

// TestDowntimeService_Cancel_RepeatedPage pins that CancelForHost and
// CancelForService return an error wrapping ErrRepeatedPage when the list
// answers every page request with the same page and reports no total, and
// that the first page's downtime was cancelled once before the error.
func TestDowntimeService_Cancel_RepeatedPage(t *testing.T) {
	downtime := map[string]any{
		"id": 1, "host_id": 10, "service_id": 5, "comment": "dt",
		"is_fixed": true, "start_time": "2024-01-15T08:00:00Z",
		"end_time": "2024-01-15T10:00:00Z", "duration": 3600,
		"poller_id": 1, "is_cancelled": false, "is_started": true,
		"author_name": "admin",
	}
	tests := []struct {
		name     string
		listPath string
		cancel   func(*Client) error
	}{
		{
			name:     "CancelForHost",
			listPath: "/monitoring/hosts/10/downtimes",
			cancel:   func(c *Client) error { return c.Downtimes.CancelForHost(t.Context(), 10) },
		},
		{
			name:     "CancelForService",
			listPath: "/monitoring/hosts/10/services/5/downtimes",
			cancel:   func(c *Client) error { return c.Downtimes.CancelForService(t.Context(), 10, 5) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			var lists, cancels atomic.Int32
			mux.HandleFunc("GET /centreon/api/latest"+tt.listPath, func(w http.ResponseWriter, r *http.Request) {
				if lists.Add(1) > 3 {
					t.Error("iterator kept paging")
					writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "stop"})
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"result": []map[string]any{downtime},
					"meta":   map[string]any{"page": 1, "limit": 10},
				})
			})
			mux.HandleFunc("DELETE /centreon/api/latest/monitoring/downtimes/1", func(w http.ResponseWriter, r *http.Request) {
				cancels.Add(1)
				w.WriteHeader(http.StatusNoContent)
			})

			err := tt.cancel(c)
			if !errors.Is(err, ErrRepeatedPage) {
				t.Fatalf("error = %v, want one wrapping ErrRepeatedPage", err)
			}
			wantInt(t, "list requests", int(lists.Load()), 2)
			wantInt(t, "cancelled downtimes", int(cancels.Load()), 1)
		})
	}
}

func TestDowntimeService_CancelForHost_NoneActive(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/10/downtimes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{},
			"meta":   map[string]any{"page": 1, "limit": 10, "total": 0},
		})
	})

	if err := c.Downtimes.CancelForHost(t.Context(), 10); err != nil {
		t.Fatalf("CancelForHost: %v", err)
	}
}

// assertWholeSecondRFC3339 fails unless raw is a JSON string holding an RFC3339
// timestamp with no fractional-second component. That is the only form the
// per-host and per-service downtime create endpoints accept; a fractional second
// is rejected with HTTP 500 ("Invalid datetime ..., expected the format
// Y-m-d\TH:i:sP") on Centreon 25.10.16. The no-dot check is load-bearing:
// time.Parse tolerates a trailing fraction even when the layout omits it, so a
// parse alone would not catch the bug.
func assertWholeSecondRFC3339(t *testing.T, field string, raw json.RawMessage) {
	t.Helper()
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("%s: not a JSON string: %v (raw=%s)", field, err, raw)
	}
	if strings.Contains(s, ".") {
		t.Errorf("%s = %q, want no fractional seconds (endpoint rejects fractional with HTTP 500)", field, s)
	}
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		t.Errorf("%s = %q, not valid RFC3339: %v", field, s, err)
	}
}

func TestDowntimeService_CreateForHost_TruncatesFractionalSeconds(t *testing.T) {
	mux, c := newTestMux(t)

	// Non-zero nanoseconds in a non-UTC zone mirror the live failure
	// (2026-08-18T14:58:33.736823+03:00). Without the fix, start_time/end_time
	// marshal with a ".NNN" fraction and the endpoint returns HTTP 500.
	loc := time.FixedZone("EEST", 3*60*60)
	start := time.Date(2026, 8, 18, 14, 58, 33, 736823000, loc)
	end := start.Add(time.Hour)
	var called bool

	mux.HandleFunc("POST /centreon/api/latest/monitoring/hosts/10/downtimes", func(w http.ResponseWriter, r *http.Request) {
		called = true
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		assertWholeSecondRFC3339(t, "start_time", raw["start_time"])
		assertWholeSecondRFC3339(t, "end_time", raw["end_time"])
		// The whole second must survive truncation (not be over-truncated).
		if got, want := string(raw["start_time"]), `"2026-08-18T14:58:33+03:00"`; got != want {
			t.Errorf("start_time = %s, want %s", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	req := &CreateHostDowntimeRequest{Comment: "frac", StartTime: start, EndTime: end, IsFixed: true}
	if err := c.Downtimes.CreateForHost(t.Context(), 10, req); err != nil {
		t.Fatalf("CreateForHost: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
	// Truncation must be on a copy: the caller's request keeps its precision.
	if req.StartTime.Nanosecond() == 0 {
		t.Error("CreateForHost mutated caller's req.StartTime; truncation must be on a copy")
	}
}

func TestDowntimeService_CreateForService_TruncatesFractionalSeconds(t *testing.T) {
	mux, c := newTestMux(t)

	loc := time.FixedZone("EEST", 3*60*60)
	start := time.Date(2026, 8, 18, 14, 58, 33, 736823000, loc)
	end := start.Add(time.Hour)
	var called bool

	mux.HandleFunc("POST /centreon/api/latest/monitoring/hosts/10/services/5/downtimes", func(w http.ResponseWriter, r *http.Request) {
		called = true
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		assertWholeSecondRFC3339(t, "start_time", raw["start_time"])
		assertWholeSecondRFC3339(t, "end_time", raw["end_time"])
		// The whole second must survive truncation (not be over-truncated).
		if got, want := string(raw["start_time"]), `"2026-08-18T14:58:33+03:00"`; got != want {
			t.Errorf("start_time = %s, want %s", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	req := &CreateServiceDowntimeRequest{Comment: "frac", StartTime: start, EndTime: end, Duration: 3600}
	if err := c.Downtimes.CreateForService(t.Context(), 10, 5, req); err != nil {
		t.Fatalf("CreateForService: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
	if req.StartTime.Nanosecond() == 0 {
		t.Error("CreateForService mutated caller's req.StartTime; truncation must be on a copy")
	}
}
