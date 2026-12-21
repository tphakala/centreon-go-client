//go:build integration

package centreon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

// requireBulkRoutes skips the test below Centreon 25.10, where the bulk routes
// are untested.
func requireBulkRoutes(t *testing.T, client *Client) {
	t.Helper()
	v, err := client.Platform.Versions(t.Context())
	if err != nil {
		t.Fatalf("Platform.Versions: %v", err)
	}
	if !v.AtLeast(25, 10) {
		t.Skipf("bulk routes are untested on Centreon %s (needs 25.10+)", v.Web.Version)
	}
}

// bulkMissingID is an ID the bulk tests send expecting a 404 entry.
const bulkMissingID = 999999999

// requireAbsent fails the test, before it changes anything, unless get answers
// a resource 404 for id. The bulk tests send bulkMissingID expecting a 404
// entry, so on a server that holds that ID the call would delete or copy a
// real object.
func requireAbsent(t *testing.T, what string, id int, get func(context.Context, int) error) {
	t.Helper()
	err := get(t.Context(), id)
	if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.HTTPStatus == http.StatusNotFound && !apiErr.IsRouteNotFound() {
		return
	}
	t.Fatalf("%s %d must not exist on the test server, Get returned %v", what, id, err)
}

// cleanupContext returns a context that outlives the test, because t.Context()
// is cancelled before cleanups run.
func cleanupContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.WithoutCancel(t.Context()), 30*time.Second)
}

// TestIntegration_ServiceDeployAndDeleteMany links a service template to a host
// template, deploys it onto a host that uses that template, deploys again (no
// change), then deletes the new service together with an ID that does not exist.
func TestIntegration_ServiceDeployAndDeleteMany(t *testing.T) {
	client := newIntegrationClient(t)
	requireBulkRoutes(t, client)
	requireAbsent(t, "service", bulkMissingID, func(ctx context.Context, id int) error {
		_, err := client.Services.Get(ctx, id)
		return err
	})
	ctx := t.Context()
	token := fmt.Sprintf("go-it-deploy-%d", time.Now().UnixNano())
	pollerID := defaultMonitoringServerID(t, client)
	checkCommandID, parentTemplateID := serviceCreatePrereq(t, client)

	// Cleanups run last in first out: services, host, service template, host template.
	htID, err := client.HostTemplates.Create(ctx, CreateHostTemplateRequest{Name: token, Alias: token})
	if err != nil {
		t.Fatalf("HostTemplates.Create: %v", err)
	}
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()
		if err := client.HostTemplates.Delete(cctx, htID); err != nil {
			t.Errorf("cleanup: HostTemplates.Delete(%d): %v", htID, err)
		}
	})
	stID, err := client.ServiceTemplates.Create(ctx, CreateServiceTemplateRequest{
		Name: token, Alias: token, HostTemplates: []int{htID},
		CheckCommandID: checkCommandID, ServiceTemplateID: parentTemplateID,
	})
	if err != nil {
		t.Fatalf("ServiceTemplates.Create: %v", err)
	}
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()
		if err := client.ServiceTemplates.Delete(cctx, stID); err != nil {
			t.Errorf("cleanup: ServiceTemplates.Delete(%d): %v", stID, err)
		}
	})
	hostID, err := client.Hosts.Create(ctx, &CreateHostRequest{
		MonitoringServerID: pollerID, Name: token + "-host", Address: "127.0.0.1", Templates: []int{htID},
	})
	if err != nil {
		t.Fatalf("Hosts.Create: %v", err)
	}
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()
		if err := client.Hosts.Delete(cctx, hostID); err != nil {
			t.Errorf("cleanup: Hosts.Delete(%d): %v", hostID, err)
		}
	})

	deployed, err := client.Services.Deploy(ctx, hostID)
	if err != nil {
		t.Fatalf("Services.Deploy: %v", err)
	}
	if len(deployed) != 1 {
		t.Fatalf("Deploy returned %d services, want 1: %+v", len(deployed), deployed)
	}
	svc := &deployed[0]
	t.Cleanup(func() {
		// DeleteMany below normally removes the service already.
		cctx, cancel := cleanupContext(t)
		defer cancel()
		if err := client.Services.Delete(cctx, svc.ID); err != nil {
			if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusNotFound {
				t.Errorf("cleanup: Services.Delete(%d): %v", svc.ID, err)
			}
		}
	})
	wantInt(t, "deployed HostID", svc.HostID, hostID)
	wantIntPtr(t, "deployed ServiceTemplateID", svc.ServiceTemplateID, stID)
	wantStr(t, "deployed Name", svc.Name, token)

	again, err := client.Services.Deploy(ctx, hostID)
	if err != nil || again != nil {
		t.Fatalf("second Deploy = %+v, %v; want nil, nil", again, err)
	}

	results, err := client.Services.DeleteMany(ctx, svc.ID, bulkMissingID)
	bulkErr, ok := errors.AsType[*BulkError](err)
	if !ok {
		t.Fatalf("DeleteMany error = %v, want *BulkError", err)
	}
	wantInt(t, "len(Failed)", len(bulkErr.Failed), 1)
	if len(results) != 2 {
		t.Fatalf("DeleteMany results = %+v, want 2", results)
	}
	wantInt(t, "results[0].ID", results[0].ID, svc.ID)
	wantBool(t, "results[0].OK()", results[0].OK(), true)
	wantInt(t, "results[1].ID", results[1].ID, bulkMissingID)
	wantInt(t, "results[1].Status", results[1].Status, http.StatusNotFound)
}

// TestIntegration_HostGroupDuplicateAndDeleteMany duplicates a host group twice
// (with an ID that does not exist beside it), then deletes the group and both
// copies in one call.
func TestIntegration_HostGroupDuplicateAndDeleteMany(t *testing.T) {
	client := newIntegrationClient(t)
	requireBulkRoutes(t, client)
	requireAbsent(t, "host group", bulkMissingID, func(ctx context.Context, id int) error {
		_, err := client.HostGroups.Get(ctx, id)
		return err
	})
	ctx := t.Context()
	token := fmt.Sprintf("go-it-hg-%d", time.Now().UnixNano())

	hgID, err := client.HostGroups.Create(ctx, CreateHostGroupRequest{Name: token, Alias: token})
	if err != nil {
		t.Fatalf("HostGroups.Create: %v", err)
	}
	listByName := func(ctx context.Context, pattern string) []HostGroup {
		t.Helper()
		resp, err := client.HostGroups.List(ctx, WithSearch(Lk("name", pattern)), WithLimit(50))
		if err != nil {
			t.Fatalf("HostGroups.List(%s): %v", pattern, err)
		}
		return resp.Result
	}
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()
		resp, err := client.HostGroups.List(cctx, WithSearch(Lk("name", token+"%")), WithLimit(50))
		if err != nil {
			t.Errorf("cleanup: HostGroups.List: %v", err)
			return
		}
		for i := range resp.Result {
			if err := client.HostGroups.Delete(cctx, resp.Result[i].ID); err != nil {
				t.Errorf("cleanup: HostGroups.Delete(%d): %v", resp.Result[i].ID, err)
			}
		}
	})

	results, err := client.HostGroups.Duplicate(ctx, []int{hgID, bulkMissingID}, 2)
	bulkErr, ok := errors.AsType[*BulkError](err)
	if !ok {
		t.Fatalf("Duplicate error = %v, want *BulkError", err)
	}
	wantInt(t, "len(Failed)", len(bulkErr.Failed), 1)
	if len(results) != 2 {
		t.Fatalf("Duplicate results = %+v, want 2", results)
	}
	wantInt(t, "results[0].ID", results[0].ID, hgID)
	wantBool(t, "results[0].OK()", results[0].OK(), true)
	wantInt(t, "results[1].ID", results[1].ID, bulkMissingID)
	wantInt(t, "results[1].Status", results[1].Status, http.StatusNotFound)

	copies := listByName(ctx, token+"_%")
	var names []string
	ids := []int{hgID}
	for i := range copies {
		names = append(names, copies[i].Name)
		ids = append(ids, copies[i].ID)
	}
	slices.Sort(names)
	if want := []string{token + "_1", token + "_2"}; !slices.Equal(names, want) {
		t.Fatalf("copies = %v, want %v", names, want)
	}

	deleted, err := client.HostGroups.DeleteMany(ctx, ids...)
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if len(deleted) != len(ids) {
		t.Fatalf("DeleteMany results = %+v, want %d", deleted, len(ids))
	}
	for i := range deleted {
		wantInt(t, "deleted[i].ID", deleted[i].ID, ids[i])
		wantBool(t, "deleted[i].OK()", deleted[i].OK(), true)
	}
	if left := listByName(ctx, token+"%"); len(left) != 0 {
		t.Errorf("host groups left after DeleteMany: %+v", left)
	}
}
