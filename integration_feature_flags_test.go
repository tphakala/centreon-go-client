//go:build integration

package centreon

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"
)

// skipIfRouteMissing skips the test when err says that the route does not exist,
// which is the case while the named feature flag is off.
func skipIfRouteMissing(t *testing.T, err error, flag string) {
	t.Helper()
	if IsRouteNotFound(err) {
		t.Skipf("the server has no such route; it needs the %s feature flag", flag)
	}
}

// cleanupDelete deletes an object after the test. It accepts a 404, because the
// test may have deleted the object already.
func cleanupDelete(t *testing.T, what string, id int, del func(context.Context, int) error) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := cleanupContext(t)
		defer cancel()
		err := del(ctx, id)
		if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.HTTPStatus == http.StatusNotFound {
			return
		}
		if err != nil {
			t.Errorf("cleanup: delete %s %d: %v", what, id, err)
		}
	})
}

// TestIntegration_ResourceAccessRules creates a disabled rule, writes it back
// unchanged, patches it and deletes it.
func TestIntegration_ResourceAccessRules(t *testing.T) {
	c := newIntegrationClient(t)
	ctx := t.Context()
	_, err := c.ResourceAccessRules.List(ctx, WithLimit(1))
	skipIfRouteMissing(t, err, "resource_access_management")
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	suffix := time.Now().Format("150405.000")
	groupID, err := c.HostGroups.Create(ctx, CreateHostGroupRequest{Name: "it-rule-hg-" + suffix})
	if err != nil {
		t.Fatalf("HostGroups.Create: %v", err)
	}
	cleanupDelete(t, "host group", groupID, c.HostGroups.Delete)

	serviceGroupID, err := c.ServiceGroups.Create(ctx, CreateServiceGroupRequest{Name: "it-rule-sg-" + suffix, Alias: "it"})
	if err != nil {
		t.Fatalf("ServiceGroups.Create: %v", err)
	}
	cleanupDelete(t, "service group", serviceGroupID, c.ServiceGroups.Delete)

	name := "it-rule-" + suffix
	id, err := c.ResourceAccessRules.Create(ctx, &CreateResourceAccessRuleRequest{
		Name: name, Description: "created by a test",
		Contacts: ResourceAccessRuleTargets{All: true},
		DatasetFilters: []DatasetFilterRequest{{
			Type: "hostgroup", Resources: []int{groupID},
			DatasetFilter: &DatasetFilterRequest{Type: "servicegroup", Resources: []int{serviceGroupID}},
		}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupDelete(t, "rule", id, c.ResourceAccessRules.Delete)

	created, err := c.ResourceAccessRules.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := &ResourceAccessRuleDetail{
		ID: id, Name: name, Description: "created by a test",
		Contacts:      ResourceAccessRuleContacts{Values: []ResourceAccessRuleContact{}, All: true},
		ContactGroups: ResourceAccessRuleContactGroups{Values: []NamedRef{}},
		DatasetFilters: []DatasetFilter{{
			Type: "hostgroup", Resources: []NamedRef{{ID: groupID, Name: "it-rule-hg-" + suffix}},
			DatasetFilter: &DatasetFilter{Type: "servicegroup", Resources: []NamedRef{{ID: serviceGroupID, Name: "it-rule-sg-" + suffix}}},
		}},
	}
	requireRule := func(step string, want *ResourceAccessRuleDetail) {
		t.Helper()
		got, err := c.ResourceAccessRules.Get(ctx, id)
		if err != nil {
			t.Fatalf("Get %s: %v", step, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("rule %s = %+v, want %+v", step, got, want)
		}
	}
	requireRule("after Create", want)

	if err := c.ResourceAccessRules.Update(ctx, id, created.ToUpdateRequest()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	requireRule("after writing it back", want)

	if err := c.ResourceAccessRules.Patch(ctx, id, PatchResourceAccessRuleRequest{Description: new("")}); err != nil {
		t.Fatalf("Patch: %v", err)
	}
	want.Description = ""
	requireRule("after Patch", want)

	requireAbsent(t, "resource access rule", bulkMissingID, func(ctx context.Context, id int) error {
		_, err := c.ResourceAccessRules.Get(ctx, id)
		return err
	})
	results, err := c.ResourceAccessRules.DeleteMany(ctx, id, bulkMissingID)
	if _, ok := errors.AsType[*BulkError](err); !ok {
		t.Errorf("DeleteMany error = %v, want a *BulkError for the missing rule", err)
	}
	if len(results) != 2 || results[0].ID != id || results[0].Status != http.StatusNoContent ||
		results[1].ID != bulkMissingID || results[1].Status != http.StatusNotFound {
		t.Errorf("DeleteMany results = %+v, want 204 for %d and 404 for %d", results, id, bulkMissingID)
	}
}
