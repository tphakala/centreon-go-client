//go:build integration

package centreon

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Integration tests for the read-only configuration/platform/admin endpoints
// added for issues #87, #90, #97, #98, #99, #103, #105, #106. Each exercises the live decode
// path against a real Centreon instance.

func TestIntegration_PlatformFeatures(t *testing.T) {
	client := newIntegrationClient(t)
	f, err := client.Platform.Features(t.Context())
	if err != nil {
		t.Fatalf("Platform.Features: %v", err)
	}
	// The feature-flag map is always present (possibly empty). IsEnabled must be
	// nil-safe and consistent with the map contents.
	t.Logf("is_cloud_platform=%v feature_flags=%v", f.IsCloudPlatform, f.FeatureFlags)
	for name, enabled := range f.FeatureFlags {
		if got := f.IsEnabled(name); got != enabled {
			t.Errorf("IsEnabled(%q) = %v, want %v (map value)", name, got, enabled)
		}
	}
	if f.IsEnabled("this-flag-does-not-exist") {
		t.Error("IsEnabled returned true for an absent flag")
	}
}

func TestIntegration_AdministrationParameters(t *testing.T) {
	client := newIntegrationClient(t)
	p, err := client.AdministrationParameters.Get(t.Context())
	if err != nil {
		t.Fatalf("AdministrationParameters.Get: %v", err)
	}
	// Refresh intervals are positive on any real instance; a zero here would
	// signal a wire-key mismatch (all fields decoding to their zero value).
	if p.MonitoringDefaultRefreshInterval <= 0 {
		t.Errorf("MonitoringDefaultRefreshInterval = %d, want > 0 (possible tag mismatch)", p.MonitoringDefaultRefreshInterval)
	}
	// The two fields added in 26.10 are sent by 26.10 and later.
	if isAPIPlatformServer(t, client) {
		if p.IsAdditiveInheritanceEnabled == nil {
			t.Error("IsAdditiveInheritanceEnabled = nil on 26.10, want a value")
		}
		if p.MonitoringIntervalLength == nil {
			t.Error("MonitoringIntervalLength = nil on 26.10, want a value")
		}
	}
	t.Logf("downtime_duration=%d refresh=%d", p.MonitoringDefaultDowntimeDuration, p.MonitoringDefaultRefreshInterval)
}

func TestIntegration_GraphTemplates(t *testing.T) {
	client := newIntegrationClient(t)
	resp, err := client.GraphTemplates.List(t.Context())
	if err != nil {
		t.Fatalf("GraphTemplates.List: %v", err)
	}
	if len(resp.Result) == 0 {
		t.Skip("no graph templates on this instance")
	}
	// A stock instance ships named templates; assert more than just Name so a
	// renamed/retyped grid/base/id key surfaces instead of silently zeroing.
	for i := range resp.Result {
		g := resp.Result[i]
		if g.ID == 0 {
			t.Errorf("graph template %q has zero ID (possible tag mismatch)", g.Name)
		}
		if g.Name == "" {
			t.Errorf("graph template %d has empty Name (possible tag mismatch)", g.ID)
		}
		if g.Base <= 0 {
			t.Errorf("graph template %q has Base=%d, want > 0 (possible grid/base tag mismatch)", g.Name, g.Base)
		}
	}
	t.Logf("graph templates: %d", len(resp.Result))
}

func TestIntegration_Proxy(t *testing.T) {
	client := newIntegrationClient(t)
	p, err := client.Proxy.Get(t.Context())
	if err != nil {
		t.Fatalf("Proxy.Get: %v", err)
	}
	// Protocol always decodes to a non-empty default (e.g. "http://").
	if p.Protocol == "" {
		t.Error("Proxy.Protocol is empty, want a default such as http://")
	}
	// Formatting the config must never leak a configured password.
	if s := p.String(); p.Password != nil && strings.Contains(s, *p.Password) {
		t.Error("Proxy.String() leaked the configured password")
	}
	t.Logf("proxy: %s", p)
}

func TestIntegration_CurrentUser(t *testing.T) {
	client := newIntegrationClient(t)

	params, err := client.CurrentUser.GetParameters(t.Context())
	if err != nil {
		t.Fatalf("CurrentUser.GetParameters: %v", err)
	}
	if params.Name == "" {
		t.Error("CurrentUser.GetParameters returned empty Name (possible tag mismatch)")
	}
	t.Logf("current user: id=%d name=%q admin=%v", params.ID, params.Name, params.IsAdmin)

	actions, err := client.CurrentUser.GetACLActions(t.Context())
	if err != nil {
		t.Fatalf("CurrentUser.GetACLActions: %v", err)
	}
	t.Logf("acl actions host.check=%v service.comment=%v", actions.Host.Check, actions.Service.Comment)

	perms, err := client.CurrentUser.GetACLPermissions(t.Context())
	if err != nil {
		t.Fatalf("CurrentUser.GetACLPermissions: %v", err)
	}
	t.Logf("acl permissions: %d keys", len(perms))
}

// TestIntegration_MetaServices reads every configured meta-service, checks that
// Get returns the same values as the list, and reads its metrics.
func TestIntegration_MetaServices(t *testing.T) {
	client := newIntegrationClient(t)

	found := 0
	for ms, err := range client.MetaServices.All(t.Context(), WithLimit(1)) {
		if err != nil {
			t.Fatalf("MetaServices.All: %v", err)
		}
		found++
		if ms.Name == "" || ms.CalculationType == "" || ms.DataSourceType == "" {
			t.Errorf("meta-service %d has an empty required field: %+v", ms.ID, *ms)
		}
		if ms.MetaSelectMode != 1 && ms.MetaSelectMode != 2 {
			t.Errorf("meta-service %d MetaSelectMode = %d, want 1 or 2", ms.ID, ms.MetaSelectMode)
		}

		got, err := client.MetaServices.Get(t.Context(), ms.ID)
		if err != nil {
			t.Fatalf("MetaServices.Get(%d): %v", ms.ID, err)
		}
		if !reflect.DeepEqual(got, ms) {
			t.Errorf("Get(%d) = %+v, want the list row %+v", ms.ID, *got, *ms)
		}

		metrics, err := client.MonitoringMetaServices.Metrics(t.Context(), ms.ID)
		if err != nil {
			t.Fatalf("MonitoringMetaServices.Metrics(%d): %v", ms.ID, err)
		}
		t.Logf("%d: %s, %d metrics", ms.ID, ms.Name, metrics.Meta.Total)
		for i := range metrics.Result {
			m := &metrics.Result[i]
			if m.ID == 0 || m.Resource.Type != "service" {
				t.Errorf("metric %+v, want a non-zero ID and a service resource", *m)
			}
			if p := m.Resource.Parent; p == nil || p.Type != "host" || p.ID == 0 {
				t.Errorf("metric %d parent = %+v, want a host with an ID", m.ID, p)
			}
		}
	}
	if found == 0 {
		t.Skip("no meta-service configured on the server")
	}
}

// TestIntegration_MonitoringMetaServices reads one monitored meta-service
// through its real-time routes and its notification policy.
func TestIntegration_MonitoringMetaServices(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Monitoring.List(t.Context(), WithResourceTypes("metaservice"), WithLimit(1))
	if err != nil {
		t.Fatalf("Monitoring.List: %v", err)
	}
	if len(resp.Result) == 0 {
		t.Skip("no monitored meta-service on the server")
	}
	id := resp.Result[0].ID

	res, err := client.Monitoring.GetMetaService(t.Context(), id)
	if err != nil {
		t.Fatalf("Monitoring.GetMetaService(%d): %v", id, err)
	}
	if res.ID != id || res.Type != "metaservice" || res.HostID != 0 {
		t.Errorf("GetMetaService(%d) = ID %d, Type %q, HostID %d, want ID %d, metaservice, 0", id, res.ID, res.Type, res.HostID, id)
	}
	// Both routes describe the same resource, so the flags must agree.
	if row := resp.Result[0]; res.HasActiveChecksEnabled != row.HasActiveChecksEnabled || res.HasPassiveChecksEnabled != row.HasPassiveChecksEnabled {
		t.Errorf("checks enabled = active %v, passive %v, want %v, %v as in the list",
			res.HasActiveChecksEnabled, res.HasPassiveChecksEnabled, row.HasActiveChecksEnabled, row.HasPassiveChecksEnabled)
	}
	if _, err := client.MonitoringMetaServices.Timeline(t.Context(), id); err != nil {
		t.Errorf("MonitoringMetaServices.Timeline(%d): %v", id, err)
	}
	if _, err := client.NotificationPolicies.GetForMetaService(t.Context(), id); err != nil {
		t.Errorf("NotificationPolicies.GetForMetaService(%d): %v", id, err)
	}
}

// checkLookupRows lists a real-time lookup and passes each row to check. It
// skips when the server has none.
func checkLookupRows[T any](t *testing.T, list func(context.Context, ...ListOption) (*ListResponse[T], error), check func(*T) bool) {
	t.Helper()
	resp, err := list(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(resp.Result) == 0 {
		t.Skip("the list is empty on this server")
	}
	for i := range resp.Result {
		if !check(&resp.Result[i]) {
			t.Errorf("row %d has an empty or wrong field: %+v", i, resp.Result[i])
		}
	}
}

func TestIntegration_MonitoringLookups(t *testing.T) {
	client := newIntegrationClient(t)

	category := func(c *MonitoringCategory) bool { return c.ID != 0 && c.Name != "" }
	severity := func(kind string) func(*MonitoringSeverity) bool {
		return func(s *MonitoringSeverity) bool {
			return s.ID != 0 && s.Name != "" && s.Type == kind && s.Icon.ID != 0 && s.Icon.URL != ""
		}
	}
	t.Run("host categories", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringHostCategories.List, category)
	})
	t.Run("service categories", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringServiceCategories.List, category)
	})
	t.Run("host groups", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringHostGroups.List, func(g *MonitoringHostGroup) bool { return g.ID != 0 && g.Name != "" })
	})
	t.Run("service groups", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringServiceGroups.List, func(g *MonitoringServiceGroup) bool { return g.ID != 0 && g.Name != "" })
	})
	t.Run("host severities", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringHostSeverities.List, severity("host"))
	})
	t.Run("service severities", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringServiceSeverities.List, severity("service"))
	})
	t.Run("service names", func(t *testing.T) {
		checkLookupRows(t, client.MonitoringServiceNames.List, func(n *MonitoringServiceName) bool { return n.Name != "" })
	})
}

// TestIntegration_MonitoringCount compares Count with the rows All yields, for
// everything and for one type.
func TestIntegration_MonitoringCount(t *testing.T) {
	client := newIntegrationClient(t)

	for name, opts := range map[string][]ListOption{
		"all resources": nil,
		"hosts":         {WithResourceTypes("host")},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := client.Monitoring.Count(t.Context(), opts...)
			if err != nil {
				t.Fatalf("Count: %v", err)
			}
			rows := 0
			for _, err := range client.Monitoring.All(t.Context(), append(opts, WithLimit(500))...) {
				if err != nil {
					t.Fatalf("All: %v", err)
				}
				rows++
			}
			wantInt(t, "Count", got, rows)
		})
	}
}

// TestIntegration_MonitoringNameFilters takes a name from each lookup list and
// checks that the matching filter finds a resource, and that a name nothing
// uses finds none.
func TestIntegration_MonitoringNameFilters(t *testing.T) {
	client := newIntegrationClient(t)

	count := func(t *testing.T, opt ListOption) int {
		t.Helper()
		n, err := client.Monitoring.Count(t.Context(), opt)
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		return n
	}
	checkFilter := func(name string, filter func(...string) ListOption, firstName func(*testing.T) string) {
		t.Run(name, func(t *testing.T) {
			inUse := firstName(t)
			if inUse == "" {
				t.Skip("the lookup list is empty on this server")
			}
			if got := count(t, filter(inUse)); got == 0 {
				t.Errorf("filter on %q matches nothing, want at least one resource", inUse)
			}
			if got := count(t, filter("no-such-name-in-use")); got != 0 {
				t.Errorf("filter on an unused name matches %d resources, want 0", got)
			}
		})
	}
	checkFilter("host category", WithHostCategoryNames, firstLookupName(client.MonitoringHostCategories, func(c *MonitoringCategory) string { return c.Name }))
	checkFilter("service category", WithServiceCategoryNames, firstLookupName(client.MonitoringServiceCategories, func(c *MonitoringCategory) string { return c.Name }))
	checkFilter("host group", WithHostGroupNames, firstLookupName(client.MonitoringHostGroups, func(g *MonitoringHostGroup) string { return g.Name }))
	checkFilter("service group", WithServiceGroupNames, firstLookupName(client.MonitoringServiceGroups, func(g *MonitoringServiceGroup) string { return g.Name }))
	checkFilter("host severity", WithHostSeverityNames, firstLookupName(client.MonitoringHostSeverities, func(s *MonitoringSeverity) string { return s.Name }))
	checkFilter("service severity", WithServiceSeverityNames, firstLookupName(client.MonitoringServiceSeverities, func(s *MonitoringSeverity) string { return s.Name }))
}

// firstLookupName returns a function that reads the name of the first row of a
// lookup list, or "" when the list is empty.
func firstLookupName[T any](s *MonitoringLookupService[T], name func(*T) string) func(*testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		resp, err := s.List(t.Context(), WithLimit(1))
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(resp.Result) == 0 {
			return ""
		}
		return name(&resp.Result[0])
	}
}

// TestIntegration_MetricHistory reads the last hour of the first service that
// has metrics. It checks the metric names against Metrics and the sample times,
// not the values.
func TestIntegration_MetricHistory(t *testing.T) {
	client := newIntegrationClient(t)
	end := time.Now()
	start := end.Add(-time.Hour)

	hostID, serviceID, metrics := firstServiceWithMetrics(t, client)
	history, err := client.MonitoringServices.MetricHistory(t.Context(), hostID, serviceID, start, end)
	if err != nil {
		t.Fatalf("MetricHistory(%d, %d): %v", hostID, serviceID, err)
	}
	if len(history) == 0 {
		t.Errorf("MetricHistory(%d, %d) is empty, want the %d metrics that Metrics returns", hostID, serviceID, len(metrics))
	}
	names := make(map[int]string, len(metrics))
	for i := range metrics {
		names[metrics[i].ID] = metrics[i].Name
	}
	for i := range history {
		h := &history[i]
		if !h.IsVirtual && names[h.ID] != h.Name {
			t.Errorf("metric %d is %q, want %q as in Metrics", h.ID, h.Name, names[h.ID])
		}
		checkSampleTimes(t, h, start, end)
	}

	_, err = client.MonitoringServices.MetricHistory(t.Context(), hostID, 999999999, start, end)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("MetricHistory of a missing service = %v, want an *APIError with HTTP 404", err)
	}
}

// firstServiceWithMetrics looks for a service with performance data among the
// first monitored services, and skips the test when there is none.
func firstServiceWithMetrics(t *testing.T, client *Client) (hostID, serviceID int, metrics []Metric) {
	t.Helper()
	services, err := client.MonitoringServices.List(t.Context(), WithLimit(20))
	if err != nil {
		t.Fatalf("MonitoringServices.List: %v", err)
	}
	for i := range services.Result {
		s := &services.Result[i]
		metrics, err := client.MonitoringServices.Metrics(t.Context(), s.Host.ID, s.ID)
		if err != nil {
			t.Fatalf("Metrics(%d, %d): %v", s.Host.ID, s.ID, err)
		}
		if len(metrics) > 0 {
			return s.Host.ID, s.ID, metrics
		}
	}
	t.Skip("none of the first services has performance data")
	return 0, 0, nil
}

// checkSampleTimes checks that the samples of h are in order and inside the
// range, give or take one step at the end.
func checkSampleTimes(t *testing.T, h *MetricHistory, start, end time.Time) {
	t.Helper()
	if len(h.Samples) < 2 {
		t.Errorf("metric %q has %d samples for an hour, want more", h.Name, len(h.Samples))
		return
	}
	latest := end.Add(h.Samples[1].Time.Sub(h.Samples[0].Time))
	prev := start
	for _, s := range h.Samples {
		if !s.Time.After(prev) || s.Time.After(latest) {
			t.Errorf("metric %q has a sample at %v, want it after %v and not after %v", h.Name, s.Time, prev, latest)
		}
		prev = s.Time
	}
}
