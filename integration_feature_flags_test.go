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

// TestIntegration_Notifications creates a deactivated notification on an empty
// host group, writes it back unchanged, activates it and deletes it. Nothing is
// sent, because the group has no hosts.
func TestIntegration_Notifications(t *testing.T) {
	c := newIntegrationClient(t)
	ctx := t.Context()
	_, err := c.Notifications.List(ctx, WithLimit(1))
	skipIfRouteMissing(t, err, "notification")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	users, err := c.Users.List(ctx, WithLimit(1))
	if err != nil {
		t.Fatalf("Users.List: %v", err)
	}
	periods, err := c.TimePeriods.List(ctx, WithLimit(1))
	if err != nil {
		t.Fatalf("TimePeriods.List: %v", err)
	}
	if len(users.Result) == 0 || len(periods.Result) == 0 {
		t.Skip("needs a user and a time period")
	}
	user, period := users.Result[0], periods.Result[0]

	suffix := time.Now().Format("150405.000")
	groupID, err := c.HostGroups.Create(ctx, CreateHostGroupRequest{Name: "it-notif-hg-" + suffix})
	if err != nil {
		t.Fatalf("HostGroups.Create: %v", err)
	}
	cleanupDelete(t, "host group", groupID, c.HostGroups.Delete)

	name := "it-notif-" + suffix
	message := NotificationMessage{Channel: "Email", Subject: "subject", Message: "text", FormattedMessage: "<p>text</p>"}
	id, err := c.Notifications.Create(ctx, &CreateNotificationRequest{
		Name: name, TimePeriodID: period.ID, IsActivated: new(false), Users: []int{user.ID},
		Messages: []NotificationMessage{message},
		Resources: []NotificationResourceRequest{{
			Type: "hostgroup", Events: NotificationHostDown, IDs: []int{groupID},
			Extra: &NotificationResourceExtra{EventServices: NotificationServiceCritical},
		}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupDelete(t, "notification", id, c.Notifications.Delete)

	created, err := c.Notifications.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := &NotificationDetail{
		ID: id, Name: name, TimePeriod: NamedRef{ID: period.ID, Name: period.Name},
		Messages:      []NotificationMessage{message},
		Users:         []NotificationUser{{ID: user.ID, Alias: user.Alias}},
		ContactGroups: []NamedRef{},
		Resources: []NotificationResource{
			{
				Type: "hostgroup", Events: NotificationHostDown, IDs: []NamedRef{{ID: groupID, Name: "it-notif-hg-" + suffix}},
				Extra: &NotificationResourceExtra{EventServices: NotificationServiceCritical},
			},
			{Type: "servicegroup", IDs: []NamedRef{}},
		},
	}
	requireNotification := func(step string, want *NotificationDetail) {
		t.Helper()
		got, err := c.Notifications.Get(ctx, id)
		if err != nil {
			t.Fatalf("Get %s: %v", step, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("notification %s = %+v, want %+v", step, got, want)
		}
	}
	requireNotification("after Create", want)

	if err := c.Notifications.Update(ctx, id, created.ToUpdateRequest()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	requireNotification("after writing it back", want)

	if err := c.Notifications.Patch(ctx, id, PatchNotificationRequest{IsActivated: new(true)}); err != nil {
		t.Fatalf("Patch: %v", err)
	}
	want.IsActivated = true
	requireNotification("after Patch", want)

	requireAbsent(t, "notification", bulkMissingID, func(ctx context.Context, id int) error {
		_, err := c.Notifications.Get(ctx, id)
		return err
	})
	results, err := c.Notifications.DeleteMany(ctx, id, bulkMissingID)
	if _, ok := errors.AsType[*BulkError](err); !ok {
		t.Errorf("DeleteMany error = %v, want a *BulkError for the missing notification", err)
	}
	if len(results) != 2 || results[0].ID != id || results[0].Status != http.StatusNoContent ||
		results[1].ID != bulkMissingID || results[1].Status != http.StatusNotFound {
		t.Errorf("DeleteMany results = %+v, want 204 for %d and 404 for %d", results, id, bulkMissingID)
	}
}

// TestIntegration_Vault checks the calls that need no vault: on a server without
// a configuration, Get and Delete say so and an update that cannot log in is
// refused. It changes nothing, and skips when a vault is configured.
func TestIntegration_Vault(t *testing.T) {
	c := newIntegrationClient(t)
	ctx := t.Context()
	_, err := c.Vault.Get(ctx)
	skipIfRouteMissing(t, err, "vault")
	if err == nil {
		t.Skip("the server has a vault configuration; the test does not touch it")
	}
	requireStatus := func(call string, err error, want int) {
		t.Helper()
		if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != want {
			t.Fatalf("%s error = %v, want an *APIError with HTTP %d", call, err, want)
		}
	}
	requireStatus("Get", err, http.StatusNotFound)
	requireStatus("Delete", c.Vault.Delete(ctx), http.StatusNotFound)
	requireStatus("Update", c.Vault.Update(ctx, &UpdateVaultConfigurationRequest{
		Address: "127.0.0.1", Port: 1, RootPath: "it", RoleID: "it", SecretID: "it",
	}), http.StatusBadRequest)
	_, err = c.Vault.Get(ctx)
	requireStatus("Get after a refused update", err, http.StatusNotFound)
}
