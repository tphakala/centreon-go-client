package centreon

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"reflect"
	"testing"
	"time"
)

// metricHistoryBody is captured from Centreon Web 25.10.20, cut to three
// samples. The curve template of rta has the invert option, so the server sends
// its values and its minimum with the opposite sign. The real values were
// around 0.07 ms.
const metricHistoryBody = `{"global":{"host_name":"Centreon-Server","service_description":"Ping","title":"Ping graph on Centreon-Server","start":1797930463,"end":1797931363,"vertical-label":"Value","base":1000,"width":550,"height":140,"scaled":1,"multiple_services":false},
"metrics":[
{"index_id":1,"metric_id":4,"metric":"pl","metric_legend":"pl","unit":"%","hidden":0,"min":0.0,"max":null,"virtual":0,"ds_data":{"compo_id":2,"ds_name":"pl","ds_order":1,"ds_invert":null,"ds_legend":"Packet Loss"},"legend":"Packet Loss","stack":0,"warn":20.0,"warn_low":0.0,"crit":60.0,"crit_low":0.0,"ds_order":1,"data":[0.0,0.0,null],"prints":[["Max:0.00"],["Average:0.00"]],"last_value":0.0,"minimum_value":null,"maximum_value":0.0,"average_value":0.0},
{"index_id":1,"metric_id":3,"metric":"rta","metric_legend":"rta","unit":"ms","hidden":0,"min":-0.0,"max":null,"virtual":0,"ds_data":{"compo_id":23,"ds_name":"rta","ds_order":1,"ds_invert":"1","ds_legend":"Round-Trip Average Time"},"legend":"Round-Trip Average Time","stack":0,"warn":100.0,"warn_low":0.0,"crit":500.0,"crit_low":0.0,"ds_order":1,"data":[-0.068583333333,-0.063833333333,null],"prints":[["Last:0.06"],["Average:0.07"]],"last_value":0.06,"minimum_value":null,"maximum_value":null,"average_value":-0.07}],
"times":["1797931260","1797931320","1797931380"]}`

// serveMetricHistory answers the history route of host 1, service 1 for the
// range the tests ask for, and fails the test on any other range.
func serveMetricHistory(t *testing.T, body string) (c *Client, start, end time.Time) {
	t.Helper()
	mux, c := newTestMux(t)
	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/1/services/1/metrics/start/{start}/end/{end}", func(w http.ResponseWriter, r *http.Request) {
		wantStr(t, "start", r.PathValue("start"), "1797930463")
		wantStr(t, "end", r.PathValue("end"), "1797931363")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	})
	// A zone and a fraction of a second, neither of which may reach the path.
	start = time.Unix(1797930463, 999_000_000).In(time.FixedZone("UTC+2", 2*60*60))
	return c, start, time.Unix(1797931363, 0)
}

func TestMonitoringServiceService_MetricHistory(t *testing.T) {
	c, start, end := serveMetricHistory(t, metricHistoryBody)

	got, err := c.MonitoringServices.MetricHistory(t.Context(), 1, 1, start, end)
	if err != nil {
		t.Fatalf("MetricHistory: %v", err)
	}
	samples := func(values ...*float64) []MetricSample {
		return []MetricSample{
			{Time: time.Date(2026, 12, 22, 9, 21, 0, 0, time.UTC), Value: values[0]},
			{Time: time.Date(2026, 12, 22, 9, 22, 0, 0, time.UTC), Value: values[1]},
			{Time: time.Date(2026, 12, 22, 9, 23, 0, 0, time.UTC), Value: values[2]},
		}
	}
	want := []MetricHistory{
		{
			ID: 4, Name: "pl", Unit: "%",
			WarningHighThreshold: new(20.0), WarningLowThreshold: new(0.0),
			CriticalHighThreshold: new(60.0), CriticalLowThreshold: new(0.0),
			Samples: samples(new(0.0), new(0.0), nil),
		},
		{
			ID: 3, Name: "rta", Unit: "ms",
			WarningHighThreshold: new(100.0), WarningLowThreshold: new(0.0),
			CriticalHighThreshold: new(500.0), CriticalLowThreshold: new(0.0),
			Samples: samples(new(0.068583333333), new(0.063833333333), nil),
		},
	}
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)   //nolint:errchkjson // test output
		wantJSON, _ := json.Marshal(want) //nolint:errchkjson // test output
		t.Errorf("MetricHistory =\n%s\nwant\n%s", gotJSON, wantJSON)
	}
}

// TestMetricCurve_Samples covers what the captured body does not have: a zero
// on an inverted curve, the invert option written as "0", and the option on a
// virtual metric, where the server does not apply it.
func TestMetricCurve_Samples(t *testing.T) {
	cases := []struct {
		name string
		body string
		want float64
	}{
		{"zero on an inverted curve", `{"metric_id":7,"metric":"traffic_in","virtual":0,"ds_data":{"ds_invert":"1"},"data":[0.0]}`, 0},
		{"invert is off", `{"metric_id":7,"metric":"traffic_out","virtual":0,"ds_data":{"ds_invert":"0"},"data":[-5]}`, -5},
		{"virtual metric", `{"vmetric_id":2,"metric":"traffic_sum","virtual":1,"ds_data":{"ds_invert":"1"},"data":[-5]}`, -5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var c metricCurve
			if err := json.Unmarshal([]byte(tc.body), &c); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			got, err := c.samples([]time.Time{time.Unix(1797931260, 0)})
			if err != nil {
				t.Fatalf("samples: %v", err)
			}
			if v := *got[0].Value; v != tc.want || (v == 0 && math.Signbit(v)) {
				t.Errorf("value = %v, want %v", v, tc.want)
			}
		})
	}
}

// TestMonitoringServiceService_MetricHistory_VirtualMetric uses a virtual metric
// captured from Centreon Web 25.10.20, cut to one sample. It has no metric_id
// and no low thresholds.
func TestMonitoringServiceService_MetricHistory_VirtualMetric(t *testing.T) {
	c, start, end := serveMetricHistory(t, `{"metrics":[{"index_id":1,"vmetric_id":1,"metric":"rt_double","metric_legend":"rt_double","unit":"ms","hidden":0,"warn":null,"crit":null,"def_type":"CDEF","rpn_function":"v3,2,*","virtual":1,"ds_data":{"ds_order":1,"ds_invert":null,"ds_legend":null},"legend":"rt_double","ds_order":1,"data":[-0.10706666667],"prints":[["Last:-0.18"],["Min:-0.18"],["Max:-0.11"],["Average:-0.13"]],"last_value":-0.18,"minimum_value":-0.18,"maximum_value":-0.11,"average_value":-0.13}],"times":["1797931260"]}`)

	got, err := c.MonitoringServices.MetricHistory(t.Context(), 1, 1, start, end)
	if err != nil {
		t.Fatalf("MetricHistory: %v", err)
	}
	want := []MetricHistory{{
		Name: "rt_double", Unit: "ms", IsVirtual: true,
		Samples: []MetricSample{{Time: time.Unix(1797931260, 0).UTC(), Value: new(-0.10706666667)}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MetricHistory = %+v, want %+v", got, want)
	}
}

// TestMonitoringServiceService_MetricHistory_NoData uses the body Centreon Web
// 25.10.20 and 26.10.2 send for a service without performance data.
func TestMonitoringServiceService_MetricHistory_NoData(t *testing.T) {
	c, start, end := serveMetricHistory(t, `{"global":{"host_name":null,"service_description":null,"title":" graph on ","multiple_services":false},"metrics":[],"times":[]}`)

	got, err := c.MonitoringServices.MetricHistory(t.Context(), 1, 1, start, end)
	if err != nil {
		t.Fatalf("MetricHistory: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("MetricHistory = %#v, want an empty, non-nil slice", got)
	}
}

func TestMonitoringServiceService_MetricHistory_BadResponse(t *testing.T) {
	cases := map[string]string{
		"fewer values than times":  `{"metrics":[{"metric_id":1,"metric":"time","data":[1]}],"times":["1797931260","1797931320"]}`,
		"more values than times":   `{"metrics":[{"metric_id":1,"metric":"time","data":[1,2]}],"times":["1797931260"]}`,
		"a time that is no number": `{"metrics":[],"times":["2026-12-22T09:21:00+00:00"]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c, start, end := serveMetricHistory(t, body)
			got, err := c.MonitoringServices.MetricHistory(t.Context(), 1, 1, start, end)
			if err == nil || got != nil {
				t.Errorf("MetricHistory = %+v, %v, want nil and an error", got, err)
			}
		})
	}
}

// TestMonitoringServiceService_MetricHistory_InvalidRange checks that a range
// Centreon would misread fails without a request.
func TestMonitoringServiceService_MetricHistory_InvalidRange(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request to %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	})

	now := time.Unix(1797931363, 0)
	cases := map[string]struct{ start, end time.Time }{
		"zero start":              {time.Time{}, now},
		"epoch start":             {time.Unix(0, 0), now},
		"reversed":                {now, now.Add(-time.Hour)},
		"less than a full second": {now, now.Add(999 * time.Millisecond)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := c.MonitoringServices.MetricHistory(t.Context(), 1, 1, tc.start, tc.end); err == nil || got != nil {
				t.Errorf("MetricHistory = %+v, %v, want nil and an error", got, err)
			}
		})
	}
}

func TestMonitoringServiceService_MetricHistory_NotFound(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET /centreon/api/latest/monitoring/hosts/1/services/99/metrics/start/{start}/end/{end}", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": "Service 99 not found"})
	})

	end := time.Unix(1797931363, 0)
	got, err := c.MonitoringServices.MetricHistory(t.Context(), 1, 99, end.Add(-time.Hour), end)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusNotFound || got != nil {
		t.Errorf("MetricHistory = %+v, %v, want nil and an *APIError with HTTP 404", got, err)
	}
}
