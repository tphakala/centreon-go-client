//go:build integration

package centreon

import (
	"reflect"
	"strings"
	"testing"
)

// Integration tests for the read-only configuration/platform/admin endpoints
// added for issues #87, #98, #99, #103, #105, #106. Each exercises the live decode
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
