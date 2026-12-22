package centreon

import (
	"errors"
	"net/http"
	"slices"
	"testing"
)

// TestMetaServiceService_List decodes the wire shape seen on Centreon Web
// 25.10.20 and 26.10.2. The second row mixes null and empty strings, which the
// API sends for unset fields, and which must stay distinguishable.
func TestMetaServiceService_List(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/metaservices", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{
				{
					"id": 1, "name": "max-rta", "is_activated": true, "output": "max %s",
					"calculation_type": "maximum", "data_source_type": "counter", "meta_select_mode": 2,
					"regexp_string": "Pin%", "metric": "rta", "warning": "100", "critical": "200",
				},
				{
					"id": 2, "name": "sum-list", "is_activated": false, "output": nil,
					"calculation_type": "sum", "data_source_type": "gauge", "meta_select_mode": 1,
					"regexp_string": nil, "metric": "", "warning": "", "critical": nil,
				},
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 2},
		})
	})

	resp, err := c.MetaServices.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("len(Result) = %d, want 2", len(resp.Result))
	}

	full := resp.Result[0]
	wantInt(t, "ID", full.ID, 1)
	wantStr(t, "Name", full.Name, "max-rta")
	wantBool(t, "IsActivated", full.IsActivated, true)
	wantStrPtr(t, "Output", full.Output, "max %s")
	wantStr(t, "CalculationType", full.CalculationType, "maximum")
	wantStr(t, "DataSourceType", full.DataSourceType, "counter")
	wantInt(t, "MetaSelectMode", full.MetaSelectMode, 2)
	wantStrPtr(t, "RegexpString", full.RegexpString, "Pin%")
	wantStrPtr(t, "Metric", full.Metric, "rta")
	wantStrPtr(t, "Warning", full.Warning, "100")
	wantStrPtr(t, "Critical", full.Critical, "200")

	sparse := resp.Result[1]
	wantBool(t, "sparse IsActivated", sparse.IsActivated, false)
	wantNilStrPtr(t, "sparse Output", sparse.Output)
	wantNilStrPtr(t, "sparse RegexpString", sparse.RegexpString)
	wantStrPtr(t, "sparse Metric", sparse.Metric, "")
	wantStrPtr(t, "sparse Warning", sparse.Warning, "")
	wantNilStrPtr(t, "sparse Critical", sparse.Critical)
}

// TestMetaServiceService_All walks two pages and checks that the caller's
// options reach every request.
func TestMetaServiceService_All(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/metaservices", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("limit"); got != "1" {
			t.Errorf("limit = %q, want 1", got)
		}
		id := 1
		if r.URL.Query().Get("page") == "2" {
			id = 2
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []map[string]any{{"id": id, "name": "ms"}},
			"meta":   map[string]any{"page": id, "limit": 1, "total": 2},
		})
	})

	var ids []int
	for ms, err := range c.MetaServices.All(t.Context(), WithLimit(1)) {
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		ids = append(ids, ms.ID)
	}
	if !slices.Equal(ids, []int{1, 2}) {
		t.Errorf("ids = %v, want [1 2]", ids)
	}
}

// TestMetaServiceService_Get_NotFound serves the 404 body Centreon Web 25.10.20
// and 26.10.2 send for a missing ID. Its code is 0, like a routing 404, but the
// route exists.
func TestMetaServiceService_Get_NotFound(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/metaservices/99", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "Meta service configuration (99) not found"})
	})

	ms, err := c.MetaServices.Get(t.Context(), 99)
	if ms != nil {
		t.Errorf("Get = %+v, want nil", *ms)
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("error = %v, want *APIError", err)
	}
	wantInt(t, "HTTPStatus", apiErr.HTTPStatus, http.StatusNotFound)
	wantBool(t, "IsRouteNotFound", apiErr.IsRouteNotFound(), false)
}

// TestMetaServiceService_Get pins the "result" wrapper: decoding the bare body
// would return a zero MetaService and no error.
func TestMetaServiceService_Get(t *testing.T) {
	mux, c := newTestMux(t)

	mux.HandleFunc("GET /centreon/api/latest/configuration/metaservices/3", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"id": 3, "name": "avg-load", "is_activated": true, "output": nil,
				"calculation_type": "average", "data_source_type": "gauge", "meta_select_mode": 1,
				"regexp_string": nil, "metric": nil, "warning": "5", "critical": nil,
			},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 0},
		})
	})

	ms, err := c.MetaServices.Get(t.Context(), 3)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	wantInt(t, "ID", ms.ID, 3)
	wantStr(t, "Name", ms.Name, "avg-load")
	wantStr(t, "CalculationType", ms.CalculationType, "average")
	wantStrPtr(t, "Warning", ms.Warning, "5")
}
