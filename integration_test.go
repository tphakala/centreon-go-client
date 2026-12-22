//go:build integration

package centreon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Integration tests require a live Centreon instance.
// Run with: CENTREON_URL=https://... CENTREON_TOKEN=... CENTREON_INSECURE=1 go test -tags integration -v ./...
//
// Required environment variables:
//   CENTREON_URL       - Base URL (e.g., https://centreon.example.com)
//   CENTREON_USERNAME  - Login username
//   CENTREON_PASSWORD  - Login password
//
// Optional:
//   CENTREON_VERSION   - API version (default: latest)
//   CENTREON_TOKEN     - Use API token instead of username/password
//   CENTREON_INSECURE  - Set to skip TLS certificate verification

func newIntegrationClient(t *testing.T) *Client {
	t.Helper()

	baseURL := os.Getenv("CENTREON_URL")
	if baseURL == "" {
		t.Skip("CENTREON_URL not set, skipping integration test")
	}

	var opts []Option
	if os.Getenv("CENTREON_INSECURE") != "" {
		opts = append(opts, WithInsecureTLS())
	}
	if token := os.Getenv("CENTREON_TOKEN"); token != "" {
		opts = append(opts, WithAPIToken(token))
	} else {
		username := os.Getenv("CENTREON_USERNAME")
		password := os.Getenv("CENTREON_PASSWORD")
		if username == "" || password == "" {
			t.Skip("CENTREON_USERNAME/CENTREON_PASSWORD not set, skipping integration test")
		}
		opts = append(opts, WithCredentials(username, password))
	}

	if v := os.Getenv("CENTREON_VERSION"); v != "" {
		opts = append(opts, WithVersion(v))
	}

	client, err := NewClient(baseURL, opts...)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	if client.username != "" {
		if err := client.Login(context.Background()); err != nil {
			t.Fatalf("login: %v", err)
		}
		t.Cleanup(func() { client.Logout(context.Background()) })
	}

	return client
}

// --- Configuration endpoints ---

func TestIntegration_ListHosts(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Hosts.List(t.Context(), WithLimit(5))
	if err != nil {
		t.Fatalf("Hosts.List: %v", err)
	}
	t.Logf("Found %d hosts (total: %d)", len(resp.Result), resp.Meta.Total)
	for _, h := range resp.Result {
		t.Logf("  %d: %s (%s)", h.ID, h.Name, h.Address)
	}
}

func TestIntegration_ListServices(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Services.List(t.Context(), WithLimit(5))
	if err != nil {
		t.Fatalf("Services.List: %v", err)
	}
	t.Logf("Found %d services (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListTimePeriods(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.TimePeriods.List(t.Context())
	if err != nil {
		t.Fatalf("TimePeriods.List: %v", err)
	}
	t.Logf("Found %d time periods", len(resp.Result))
	for _, tp := range resp.Result {
		t.Logf("  %d: %s", tp.ID, tp.Name)
	}
}

func TestIntegration_ListHostGroups(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.HostGroups.List(t.Context())
	if err != nil {
		t.Fatalf("HostGroups.List: %v", err)
	}
	t.Logf("Found %d host groups (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListHostCategories(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.HostCategories.List(t.Context())
	if err != nil {
		t.Fatalf("HostCategories.List: %v", err)
	}
	t.Logf("Found %d host categories (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListHostTemplates(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.HostTemplates.List(t.Context())
	if err != nil {
		t.Fatalf("HostTemplates.List: %v", err)
	}
	t.Logf("Found %d host templates (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListServiceTemplates(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.ServiceTemplates.List(t.Context())
	if err != nil {
		t.Fatalf("ServiceTemplates.List: %v", err)
	}
	t.Logf("Found %d service templates (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListServiceGroups(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.ServiceGroups.List(t.Context())
	if err != nil {
		t.Fatalf("ServiceGroups.List: %v", err)
	}
	t.Logf("Found %d service groups (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListCommands(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Commands.List(t.Context(), WithLimit(5))
	if err != nil {
		t.Fatalf("Commands.List: %v", err)
	}
	// Every install ships commands. A zero total here would mean the 26.10
	// JSON-LD totalItems was not mapped.
	if len(resp.Result) == 0 {
		t.Fatal("Commands.List returned no commands, want at least one")
	}
	if resp.Meta.Total < len(resp.Result) {
		t.Errorf("Meta.Total = %d, want >= %d (the page length)", resp.Meta.Total, len(resp.Result))
	}
	t.Logf("Found %d commands (total: %d)", len(resp.Result), resp.Meta.Total)
}

// TestIntegration_CommandsFilters pins, against the live server, that the
// options the client accepts for commands return the rows they should on each
// Centreon version. The 26.10 server ignores filters it does not understand, so
// a wrong translation would not fail, it would return everything.
func TestIntegration_CommandsFilters(t *testing.T) {
	client := newIntegrationClient(t)
	ctx := t.Context()

	first, err := client.Commands.List(ctx, WithLimit(5))
	if err != nil {
		t.Fatalf("Commands.List: %v", err)
	}
	if len(first.Result) == 0 {
		t.Skip("no commands to filter")
	}
	n := first.Result[0].Name
	if len(n) < 3 {
		t.Skipf("command name %q too short to build a substring pattern", n)
	}

	eq, err := client.Commands.List(ctx, WithSearch(Eq("name", n)))
	if err != nil {
		t.Fatalf("Eq name: %v", err)
	}
	if len(eq.Result) == 0 {
		t.Errorf("Eq name %q returned no rows", n)
	}
	requireCommands(t, "Eq name", eq.Result, func(c *Command) bool { return c.Name == n })

	lk, err := client.Commands.List(ctx, WithSearch(Lk("name", "%"+n[1:len(n)-1]+"%")), WithLimit(200))
	if err != nil {
		t.Fatalf("Lk name: %v", err)
	}
	if !slices.ContainsFunc(lk.Result, func(c Command) bool { return c.Name == n }) {
		t.Errorf("Lk name containing %q did not return %q", n[1:len(n)-1], n)
	}

	notif, err := client.Commands.List(ctx, WithSearch(Eq("type", CommandTypeNotification)), WithLimit(200))
	if err != nil {
		t.Fatalf("Eq type: %v", err)
	}
	requireCommands(t, "Eq type Notification", notif.Result, func(c *Command) bool { return c.Type == CommandTypeNotification })

	sorted, err := client.Commands.List(ctx, WithSort(map[string]string{"name": "DESC"}), WithLimit(200))
	if err != nil {
		t.Fatalf("sort name DESC: %v", err)
	}
	for i := 1; i < len(sorted.Result); i++ {
		if strings.ToLower(sorted.Result[i-1].Name) < strings.ToLower(sorted.Result[i].Name) {
			t.Errorf("sort name DESC: %q comes before %q", sorted.Result[i-1].Name, sorted.Result[i].Name)
		}
	}

	// Only 26.10 translates the search, so only it can refuse an operator.
	if isAPIPlatformServer(t, client) {
		if _, err := client.Commands.List(ctx, WithSearch(Neq("name", n))); !errors.Is(err, ErrUnsupportedListOption) {
			t.Errorf("Neq name error = %v, want ErrUnsupportedListOption", err)
		}
	}
}

// requireCommands reports every command in got that does not satisfy ok.
func requireCommands(t *testing.T, what string, got []Command, ok func(*Command) bool) {
	t.Helper()
	for i := range got {
		if !ok(&got[i]) {
			t.Errorf("%s returned %q (type %v)", what, got[i].Name, got[i].Type)
		}
	}
}

// isAPIPlatformServer reports whether the integration server is Centreon 26.10
// or later.
func isAPIPlatformServer(t *testing.T, client *Client) bool {
	t.Helper()
	v, err := client.Platform.Versions(t.Context())
	if err != nil {
		t.Fatalf("Platform.Versions: %v", err)
	}
	return v.AtLeast(apiPlatformMajor, apiPlatformMinor)
}

func TestIntegration_ListMonitoringServers(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.MonitoringServers.List(t.Context())
	if err != nil {
		// Some API tokens may not have permission for this endpoint
		t.Skipf("MonitoringServers.List: %v (may require admin permissions)", err)
	}
	t.Logf("Found %d monitoring servers", len(resp.Result))
	for _, s := range resp.Result {
		t.Logf("  %d: %s (default=%v)", s.ID, s.Name, s.IsDefault)
	}
}

// TestIntegration_MonitoringServerLastRestart verifies the last_restart field
// added for issue #48 against a live instance. The decode is pinned offline by
// TestMonitoringServer_LastRestartShapes; this test confirms the live RFC3339
// wire value parses into a real timestamp on a restarted poller. last_restart
// is null on a never-restarted poller, so the test skips if no poller reports a
// non-null value.
func TestIntegration_MonitoringServerLastRestart(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.MonitoringServers.List(t.Context())
	if err != nil {
		// Skip only when the token genuinely lacks permission (401/403); a
		// decode or transport error must fail, since catching a live decode
		// regression on last_restart is the point of this test.
		if apiErr, ok := errors.AsType[*APIError](err); ok &&
			(apiErr.HTTPStatus == http.StatusUnauthorized || apiErr.HTTPStatus == http.StatusForbidden) {
			t.Skipf("MonitoringServers.List: %v (token lacks permission)", err)
		}
		t.Fatalf("MonitoringServers.List: %v", err)
	}
	if len(resp.Result) == 0 {
		t.Skip("no monitoring servers returned")
	}

	var found bool
	for _, s := range resp.Result {
		if s.LastRestart == nil {
			t.Logf("poller %d (%s): last_restart null (engine not yet restarted)", s.ID, s.Name)
			continue
		}
		found = true
		if s.LastRestart.IsZero() {
			t.Errorf("poller %d (%s): last_restart present but parsed to the zero time", s.ID, s.Name)
		}
		t.Logf("poller %d (%s): last_restart = %s", s.ID, s.Name, s.LastRestart.Format(time.RFC3339))
	}
	if !found {
		t.Skip("no poller reported a non-null last_restart (no engine restarted); wire value unverified live this run")
	}
}

// TestIntegration_ListMonitoringServerStatus exercises the real-time
// /monitoring/servers endpoint added for issue #86, distinct from the
// configuration endpoint above: it reports live poller health (is_running,
// last_alive Unix seconds, running version). The last_alive int64 decode is
// pinned offline by TestMonitoringServerStatus_Decode; this test is an
// opportunistic live smoke check that logs the live values and skips (rather
// than fails) when no running poller reports a heartbeat, so it never flakes on
// an environment without a live engine.
func TestIntegration_ListMonitoringServerStatus(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.MonitoringServerStatus.List(t.Context())
	if err != nil {
		// Skip only on a genuine permission error; a decode or transport
		// error must fail, since catching a live decode regression on
		// last_alive is the point of this test.
		if apiErr, ok := errors.AsType[*APIError](err); ok &&
			(apiErr.HTTPStatus == http.StatusUnauthorized || apiErr.HTTPStatus == http.StatusForbidden) {
			t.Skipf("MonitoringServerStatus.List: %v (token lacks permission)", err)
		}
		t.Fatalf("MonitoringServerStatus.List: %v", err)
	}
	t.Logf("Found %d monitoring server statuses (total: %d)", len(resp.Result), resp.Meta.Total)

	var runningWithHeartbeat bool
	for _, s := range resp.Result {
		t.Logf("  %d: %s (running=%v, last_alive=%d, version=%s)", s.ID, s.Name, s.IsRunning, s.LastAlive, s.Version)
		if s.IsRunning && s.LastAlive > 0 {
			runningWithHeartbeat = true
		}
	}
	if len(resp.Result) > 0 && !runningWithHeartbeat {
		t.Skip("no running poller reported a non-zero last_alive; Unix-int wire value unverified live this run")
	}
}

// --- User/contact endpoints (fixed in #28) ---

func TestIntegration_ListUsers(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Users.List(t.Context(), WithLimit(5))
	if err != nil {
		t.Fatalf("Users.List: %v", err)
	}
	t.Logf("Found %d users (total: %d)", len(resp.Result), resp.Meta.Total)
	for _, u := range resp.Result {
		t.Logf("  %d: %s (admin=%v)", u.ID, u.Name, u.IsAdmin)
	}
}

func TestIntegration_ListContactGroups(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.ContactGroups.List(t.Context())
	if err != nil {
		t.Fatalf("ContactGroups.List: %v", err)
	}
	t.Logf("Found %d contact groups (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListContactTemplates(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.ContactTemplates.List(t.Context())
	if err != nil {
		t.Fatalf("ContactTemplates.List: %v", err)
	}
	t.Logf("Found %d contact templates (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListUserFilters(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.UserFilters.List(t.Context())
	if err != nil {
		t.Fatalf("UserFilters.List: %v", err)
	}
	t.Logf("Found %d user filters (total: %d)", len(resp.Result), resp.Meta.Total)
}

// --- Monitoring endpoints ---

func TestIntegration_MonitoringStatus(t *testing.T) {
	client := newIntegrationClient(t)

	hostCounts, err := client.MonitoringHosts.StatusCounts(t.Context())
	if err != nil {
		t.Fatalf("MonitoringHosts.StatusCounts: %v", err)
	}
	t.Logf("Host status: UP=%d DOWN=%d Unreachable=%d Pending=%d",
		hostCounts.Up.Total, hostCounts.Down.Total, hostCounts.Unreachable.Total, hostCounts.Pending.Total)

	svcCounts, err := client.MonitoringServices.StatusCounts(t.Context())
	if err != nil {
		t.Fatalf("MonitoringServices.StatusCounts: %v", err)
	}
	t.Logf("Service status: OK=%d Warning=%d Critical=%d Unknown=%d Pending=%d",
		svcCounts.OK.Total, svcCounts.Warning.Total, svcCounts.Critical.Total, svcCounts.Unknown.Total, svcCounts.Pending.Total)
}

func TestIntegration_ListMonitoringHosts(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.MonitoringHosts.List(t.Context(), WithLimit(3))
	if err != nil {
		t.Fatalf("MonitoringHosts.List: %v", err)
	}
	t.Logf("Found %d monitoring hosts (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListMonitoringServices(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.MonitoringServices.List(t.Context(), WithLimit(3))
	if err != nil {
		t.Fatalf("MonitoringServices.List: %v", err)
	}
	t.Logf("Found %d monitoring services (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListMonitoringResources(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Monitoring.List(t.Context(), WithLimit(3))
	if err != nil {
		t.Fatalf("Monitoring.List: %v", err)
	}
	t.Logf("Found %d resources (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListDowntimes(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Downtimes.List(t.Context())
	if err != nil {
		t.Fatalf("Downtimes.List: %v", err)
	}
	t.Logf("Found %d downtimes (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListAcknowledgements(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Acknowledgements.List(t.Context())
	if err != nil {
		t.Fatalf("Acknowledgements.List: %v", err)
	}
	t.Logf("Found %d acknowledgements (total: %d)", len(resp.Result), resp.Meta.Total)
}

// --- Search/filter ---

func TestIntegration_SearchFilter(t *testing.T) {
	client := newIntegrationClient(t)

	// Configuration endpoint uses "name" not "host.name"
	resp, err := client.Hosts.List(t.Context(),
		WithSearch(Lk("name", "%")),
		WithLimit(3),
	)
	if err != nil {
		t.Fatalf("Hosts.List with search: %v", err)
	}
	t.Logf("Search returned %d hosts (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_SearchMonitoringResources(t *testing.T) {
	client := newIntegrationClient(t)

	// Monitoring endpoint uses "host.name" prefix
	resp, err := client.Monitoring.List(t.Context(),
		WithSearch(Lk("host.name", "%")),
		WithLimit(3),
	)
	if err != nil {
		t.Fatalf("Monitoring.List with search: %v", err)
	}
	t.Logf("Search returned %d resources (total: %d)", len(resp.Result), resp.Meta.Total)
}

// --- Notification policies ---

func TestIntegration_NotificationPolicy(t *testing.T) {
	client := newIntegrationClient(t)

	// Get a host ID to query notification policy
	hosts, err := client.Hosts.List(t.Context(), WithLimit(1))
	if err != nil {
		t.Fatalf("Hosts.List: %v", err)
	}
	if len(hosts.Result) == 0 {
		t.Skip("no hosts found")
	}
	hostID := hosts.Result[0].ID

	np, err := client.NotificationPolicies.GetForHost(t.Context(), hostID)
	if err != nil {
		t.Skipf("NotificationPolicies.GetForHost(%d): %v", hostID, err)
	}
	t.Logf("Host %d notification policy: enabled=%v, contacts=%d, groups=%d",
		hostID, np.IsNotificationEnabled, len(np.Contacts), len(np.ContactGroups))
}

// --- Configuration write lifecycle: custom macro round-trip (#36, #13) ---
//
// These create real objects and clean them up with t.Cleanup (which runs even
// after a t.Fatalf), so they are safe to run repeatedly. They exercise the
// detail GET read path (HostService.Get / ServiceService.Get) that is the only
// way to read custom macros back; the list endpoints do not return macros.
//
// Cleanup calls use context.Background(), not t.Context(), because t.Context()
// is canceled before cleanup functions run, which would cancel the Delete.

// defaultMonitoringServerID returns the default poller ID, or the first one.
// It skips the test when the endpoint is unavailable or returns nothing.
func defaultMonitoringServerID(t *testing.T, client *Client) int {
	t.Helper()
	resp, err := client.MonitoringServers.List(t.Context())
	if err != nil {
		t.Skipf("MonitoringServers.List: %v (may require admin permissions)", err)
	}
	if len(resp.Result) == 0 {
		t.Skip("no monitoring servers available")
	}
	for i := range resp.Result {
		if resp.Result[i].IsDefault {
			return resp.Result[i].ID
		}
	}
	return resp.Result[0].ID
}

// serviceCreatePrereq returns either a check command ID or a service template
// ID for creating a service (exactly one is non-zero). A service requires one
// of the two, and this helper does not create fixtures it could not remove on
// Centreon 25.10 (no command delete route), so the test is skipped when the
// instance has neither.
func serviceCreatePrereq(t *testing.T, client *Client) (checkCommandID, serviceTemplateID int) {
	t.Helper()
	cmds, err := client.Commands.List(t.Context(), WithLimit(200))
	if err != nil {
		t.Skipf("Commands.List: %v", err)
	}
	for i := range cmds.Result {
		if cmds.Result[i].Type == CommandTypeCheck && cmds.Result[i].IsActivated {
			return cmds.Result[i].ID, 0
		}
	}
	tmpls, err := client.ServiceTemplates.List(t.Context(), WithLimit(1))
	if err == nil && len(tmpls.Result) > 0 {
		return 0, tmpls.Result[0].ID
	}
	t.Skip("no check command (type 2) or service template available to create a service")
	return 0, 0
}

func findHostMacro(macros []HostMacro, name string) *HostMacro {
	for i := range macros {
		if macros[i].Name == name {
			return &macros[i]
		}
	}
	return nil
}

func findServiceMacro(macros []ServiceMacro, name string) *ServiceMacro {
	for i := range macros {
		if macros[i].Name == name {
			return &macros[i]
		}
	}
	return nil
}

// wantMacroValue asserts a *string macro value equals want, printing the actual
// value rather than a pointer address on failure. Serves both HostMacro and
// ServiceMacro, whose Value fields are both *string.
func wantMacroValue(t *testing.T, macroName string, got *string, want string) {
	t.Helper()
	switch {
	case got == nil:
		t.Errorf("macro %s value = nil, want %q", macroName, want)
	case *got != want:
		t.Errorf("macro %s value = %q, want %q", macroName, *got, want)
	}
}

// wantMaskedMacro asserts a password macro reads back masked: IsPassword true
// and Value nil. Centreon masks secret macro values on read, so this pins the
// masking contract that a plain-macro assertion (is_password == false, the bool
// zero value) cannot.
func wantMaskedMacro(t *testing.T, macroName string, isPassword bool, value *string) {
	t.Helper()
	if !isPassword {
		t.Errorf("macro %s is_password = false, want true", macroName)
	}
	if value != nil {
		t.Errorf("macro %s value = %q, want nil (password masked on read)", macroName, *value)
	}
}

// wantFieldsSet fails for each named field of the struct v points at that is
// nil. On-premises Centreon sends every toggle and flag these tests pass, so a
// nil one means the key was dropped or sent as null.
func wantFieldsSet(t *testing.T, label string, v any, fields ...string) {
	t.Helper()
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	for _, name := range fields {
		f := rv.FieldByName(name)
		if !f.IsValid() {
			t.Errorf("%s: no field %s", label, name)
			continue
		}
		if f.Kind() != reflect.Pointer || f.IsNil() {
			t.Errorf("%s.%s is not set (nil or not a pointer), want the on-premises value", label, name)
		}
	}
}

func TestIntegration_HostMacroLifecycle(t *testing.T) {
	client := newIntegrationClient(t)
	serverID := defaultMonitoringServerID(t, client)

	name := fmt.Sprintf("go-it-host-%d", time.Now().UnixNano())
	hostID, err := client.Hosts.Create(t.Context(), &CreateHostRequest{
		MonitoringServerID: serverID,
		Name:               name,
		Address:            "127.0.0.1",
		Macros: []Macro{
			{Name: "GOITMACRO", Value: "roundtrip", IsPassword: false, Description: "integration test"},
			{Name: "GOITSECRET", Value: "s3cret", IsPassword: true, Description: "secret"},
		},
	})
	if err != nil {
		t.Fatalf("Hosts.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Hosts.Delete(context.Background(), hostID); err != nil {
			t.Logf("cleanup: delete host %d: %v", hostID, err)
		}
	})
	t.Logf("created host %d (%s)", hostID, name)

	h, err := client.Hosts.Get(t.Context(), hostID)
	if err != nil {
		t.Fatalf("Hosts.Get(%d): %v", hostID, err)
	}

	wantFieldsSet(t, "HostDetail", h,
		"ActiveCheckEnabled", "PassiveCheckEnabled", "NotificationEnabled", "FlapDetectionEnabled",
		"AddInheritedContact", "AddInheritedContactGroup")

	m := findHostMacro(h.Macros, "GOITMACRO")
	if m == nil {
		t.Fatalf("macro GOITMACRO not found in %d returned macro(s)", len(h.Macros))
	}
	wantMacroValue(t, "GOITMACRO", m.Value, "roundtrip")
	if m.IsPassword {
		t.Errorf("macro GOITMACRO is_password = true, want false")
	}
	if m.Description != "integration test" {
		t.Errorf("macro GOITMACRO description = %q, want %q", m.Description, "integration test")
	}

	secret := findHostMacro(h.Macros, "GOITSECRET")
	if secret == nil {
		t.Fatalf("macro GOITSECRET not found in %d returned macro(s)", len(h.Macros))
	}
	wantMaskedMacro(t, "GOITSECRET", secret.IsPassword, secret.Value)
	t.Logf("host macro round-trip OK: %d macro(s) returned", len(h.Macros))
}

func TestIntegration_ServiceMacroLifecycle(t *testing.T) {
	client := newIntegrationClient(t)
	serverID := defaultMonitoringServerID(t, client)
	checkCommandID, serviceTemplateID := serviceCreatePrereq(t, client)

	hostName := fmt.Sprintf("go-it-svchost-%d", time.Now().UnixNano())
	hostID, err := client.Hosts.Create(t.Context(), &CreateHostRequest{
		MonitoringServerID: serverID,
		Name:               hostName,
		Address:            "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Hosts.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Hosts.Delete(context.Background(), hostID); err != nil {
			t.Logf("cleanup: delete host %d: %v", hostID, err)
		}
	})

	req := &CreateServiceRequest{
		HostID: hostID,
		Name:   fmt.Sprintf("go-it-svc-%d", time.Now().UnixNano()),
		Macros: []Macro{
			{Name: "GOITSVCMACRO", Value: "roundtrip", IsPassword: false, Description: "integration test"},
			{Name: "GOITSVCSECRET", Value: "s3cret", IsPassword: true, Description: "secret"},
		},
	}
	if checkCommandID != 0 {
		req.CheckCommandID = checkCommandID
	} else {
		req.ServiceTemplateID = serviceTemplateID
	}
	svcID, err := client.Services.Create(t.Context(), req)
	if err != nil {
		t.Fatalf("Services.Create: %v", err)
	}
	// Registered after the host cleanup so LIFO deletes the service first.
	t.Cleanup(func() {
		if err := client.Services.Delete(context.Background(), svcID); err != nil {
			t.Logf("cleanup: delete service %d: %v", svcID, err)
		}
	})
	t.Logf("created service %d (%s) on host %d", svcID, req.Name, hostID)

	svc, err := client.Services.Get(t.Context(), svcID)
	if err != nil {
		t.Fatalf("Services.Get(%d): %v", svcID, err)
	}

	wantFieldsSet(t, "ServiceDetail", svc,
		"ActiveCheckEnabled", "PassiveCheckEnabled", "VolatilityEnabled", "NotificationEnabled",
		"FlapDetectionEnabled", "IsContactAdditiveInheritance", "IsContactGroupAdditiveInheritance", "IsActivated")

	// The list path decodes through Service.UnmarshalJSON; an on-premises
	// server sends the hosts under "hosts".
	byHost, err := client.Services.ListByHost(t.Context(), hostID)
	if err != nil {
		t.Fatalf("Services.ListByHost(%d): %v", hostID, err)
	}
	if !slices.ContainsFunc(byHost.Result, func(s Service) bool {
		return s.ID == svcID && slices.ContainsFunc(s.Hosts, func(h NamedRef) bool { return h.ID == hostID })
	}) {
		t.Errorf("ListByHost(%d) has no service %d with host %d in Hosts", hostID, svcID, hostID)
	}

	m := findServiceMacro(svc.Macros, "GOITSVCMACRO")
	if m == nil {
		t.Fatalf("macro GOITSVCMACRO not found in %d returned macro(s)", len(svc.Macros))
	}
	wantMacroValue(t, "GOITSVCMACRO", m.Value, "roundtrip")
	if m.IsPassword {
		t.Errorf("macro GOITSVCMACRO is_password = true, want false")
	}
	if m.Description != "integration test" {
		t.Errorf("macro GOITSVCMACRO description = %q, want %q", m.Description, "integration test")
	}

	secret := findServiceMacro(svc.Macros, "GOITSVCSECRET")
	if secret == nil {
		t.Fatalf("macro GOITSVCSECRET not found in %d returned macro(s)", len(svc.Macros))
	}
	wantMaskedMacro(t, "GOITSVCSECRET", secret.IsPassword, secret.Value)
	t.Logf("service macro round-trip OK: %d macro(s) returned", len(svc.Macros))
}

// --- Operations (bulk monitoring actions) body-format validation ---

// syntheticResourceID is an assumed-nonexistent host ID used by the operations
// body-format tests. Centreon assigns small sequential host IDs, so this large
// sentinel is far above any real ID and will not collide on a live instance; on
// a fresh box (0 configured hosts) nothing exists at all. The operations
// therefore act on no real resource: acknowledge/check/comments no-op (204) and
// downtime/submit fail the resource lookup (404).
const syntheticResourceID = 999000001

// schemaValidationMarkers are lowercased substrings that the Centreon JSON
// schema validator emits when a request body has the wrong shape. They appear
// in the HTTP 500 response to a malformed operations body, e.g.
// "[acknowledgement] The property acknowledgement is required / The property
// comment is not defined and the definition does not allow additional
// properties". A resource-not-found body ("Host not found") contains none of
// them, so a 404 is not misclassified as a schema error.
var schemaValidationMarkers = []string{
	"is required",
	"additional properties",
	"not defined",
	"does not allow",
}

// isSchemaValidationError reports whether apiErr is a request-body JSON schema
// rejection: the signal that a bulk-operation body has the wrong shape. Only
// the negative control uses it, to confirm that a deliberately malformed body
// is rejected for the expected reason. The positive assertion below deliberately
// does NOT depend on message matching (see assertBodyFormatAccepted).
func isSchemaValidationError(apiErr *APIError) bool {
	switch apiErr.HTTPStatus {
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusInternalServerError:
		msg := strings.ToLower(apiErr.Message)
		for _, marker := range schemaValidationMarkers {
			if strings.Contains(msg, marker) {
				return true
			}
		}
	}
	return false
}

// assertBodyFormatAccepted verifies that the live API accepted the request body
// STRUCTURE that an OperationsService method produced. A well-formed request is
// either applied (HTTP 204 -> nil error) or passes schema validation and then
// fails the resource-existence lookup for the absent synthetic target (HTTP
// 404). Any other status fails the test: 401/403 as an auth/permission error
// that blocks validation (fatal), and everything else (a 400/422/500 schema
// rejection) as a wrong nested-vs-flat wire format. Keying on 204/404 rather
// than on matching a schema-error message avoids a false pass when a broken
// body yields an error message this test does not recognize.
func assertBodyFormatAccepted(t *testing.T, op string, err error) {
	t.Helper()
	if err == nil {
		t.Logf("%s: body accepted (HTTP 204 no-op)", op)
		return
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("%s: non-API error (transport/network?): %v", op, err)
	}
	switch apiErr.HTTPStatus {
	case http.StatusNotFound:
		// Body passed schema validation; only the resource lookup failed
		// (expected on an engine-less box where nothing is monitored).
		t.Logf("%s: body accepted by schema, resource lookup failed as expected (HTTP 404): %s",
			op, apiErr.Message)
	case http.StatusUnauthorized, http.StatusForbidden:
		t.Fatalf("%s: auth/permission error (HTTP %d): %s; cannot validate body format",
			op, apiErr.HTTPStatus, apiErr.Message)
	default:
		t.Errorf("%s: body rejected (HTTP %d): %s; want 204 or 404, so the nested-vs-flat wire format is wrong",
			op, apiErr.HTTPStatus, apiErr.Message)
	}
}

// TestIntegration_OperationsBodyFormat validates that the OperationsService
// methods send the request body the Centreon API expects, answering the open
// nested-vs-flat question in issue #13. Submit and comments embed their
// parameters into each element of the "resources" array (submit -> status/output,
// comments -> comment/date); the others nest them in a sibling object next to the
// resource list (acknowledge -> "acknowledgement", disacknowledge ->
// "disacknowledgement", check -> "check", downtime -> "downtime"). In every case the parameters are NOT flat at the
// top level, which is the shape a flat (wrong) body would use.
//
// Verified live behavior (local podman Centreon Web 25.10.16, 2026-08-17), with
// the synthetic target absent (0 configured hosts on a fresh instance):
//   - acknowledge, check, comments: the correct body returns HTTP 204 (accepted,
//     applied as a no-op against the absent resource).
//   - downtime, submit: the correct body returns HTTP 404 "Host not found". The
//     server validates the request body schema before it resolves the target
//     resource, so a 404 (resource missing) means the body was schema-accepted.
//     That ordering is proven by TestIntegration_OperationsRejectsMalformedBody,
//     which shows a malformed body on these same endpoints is rejected with an
//     HTTP 500 schema error, not a 404.
//   - disacknowledge: HTTP 204 as well (Centreon Web 25.10.20 and 26.10.2).
//
// The test asserts only that the body STRUCTURE is accepted (204 or 404, both
// portable across instances), not that downtime and submit are applied
// end-to-end against a monitored resource (that needs a running monitoring
// engine, which a fresh box does not have).
func TestIntegration_OperationsBodyFormat(t *testing.T) {
	client := newIntegrationClient(t)
	uniq := fmt.Sprintf("go-it-bodyfmt-%d", time.Now().UnixNano())
	ref := ResourceRef{Type: "host", ID: syntheticResourceID}

	t.Run("acknowledge", func(t *testing.T) {
		err := client.Operations.Acknowledge(t.Context(), &AcknowledgeRequest{
			Resources: []ResourceRef{ref},
			Comment:   uniq,
			IsSticky:  true,
			// The schema refuses unknown keys, so acceptance proves the names.
			WithServices:      new(true),
			ForceActiveChecks: new(false),
		})
		assertBodyFormatAccepted(t, "acknowledge", err)
	})

	t.Run("disacknowledge", func(t *testing.T) {
		err := client.Operations.Disacknowledge(t.Context(), &DisacknowledgeRequest{
			Resources:    []ResourceRef{ref},
			WithServices: true,
		})
		assertBodyFormatAccepted(t, "disacknowledge", err)
	})

	t.Run("check", func(t *testing.T) {
		err := client.Operations.Check(t.Context(), &CheckRequest{
			Resources: []ResourceRef{ref},
		})
		assertBodyFormatAccepted(t, "check", err)
	})

	t.Run("comment", func(t *testing.T) {
		err := client.Operations.Comment(t.Context(), &CommentRequest{
			Resources: []ResourceRef{ref},
			Comment:   uniq,
		})
		assertBodyFormatAccepted(t, "comment", err)
	})

	t.Run("downtime", func(t *testing.T) {
		now := time.Now()
		err := client.Operations.Downtime(t.Context(), &DowntimeRequest{
			Resources: []ResourceRef{ref},
			Comment:   uniq,
			StartTime: now,
			EndTime:   now.Add(time.Hour),
			Fixed:     true,
			Duration:  3600,

			WithServices: true,
		})
		assertBodyFormatAccepted(t, "downtime", err)
	})

	t.Run("submit", func(t *testing.T) {
		err := client.Operations.Submit(t.Context(), &SubmitResultRequest{
			Resources: []SubmitResource{{
				Type:   "host",
				ID:     syntheticResourceID,
				Status: 0,
				Output: uniq,
			}},
		})
		assertBodyFormatAccepted(t, "submit", err)
	})
}

// TestIntegration_OperationsRejectsMalformedBody is the negative control for
// TestIntegration_OperationsBodyFormat: it proves the 204/404 acceptance signal
// is not vacuous by sending a deliberately malformed body to each of the three
// wire shapes and asserting the live API rejects it as a JSON schema error. It
// deliberately covers the two operations whose accept signal is a 404 (downtime
// and submit), so a malformed body on those endpoints is shown to fail with a
// schema error rather than the same 404 the positive test treats as accepted.
// The three malformed shapes:
//   - acknowledge: the "acknowledgement" sibling wrapper removed, its fields
//     hoisted to the top level.
//   - downtime: the "downtime" sibling wrapper removed, its fields hoisted.
//   - submit: the per-resource status/output hoisted to the top level instead
//     of embedded in each "resources" element.
//
// Verified live (Centreon 25.10.16, 2026-08-17): all three return HTTP 500 with
// a schema message, which confirms the server validates the request body schema
// before it resolves the target resource.
func TestIntegration_OperationsRejectsMalformedBody(t *testing.T) {
	client := newIntegrationClient(t)

	ref := map[string]any{"type": "host", "id": syntheticResourceID, "parent": nil}
	now := time.Now().UTC()
	cases := []struct {
		name string
		path string
		body map[string]any
	}{
		{
			name: "acknowledge_flat",
			path: "/monitoring/resources/acknowledge",
			body: map[string]any{
				"resources":             []map[string]any{ref},
				"comment":               "go-it-malformed-negative-control",
				"is_notify_contacts":    false,
				"is_persistent_comment": false,
				"is_sticky":             true,
			},
		},
		{
			name: "downtime_flat",
			path: "/monitoring/resources/downtime",
			body: map[string]any{
				"resources":  []map[string]any{ref},
				"comment":    "go-it-malformed-negative-control",
				"start_time": now.Format(time.RFC3339),
				"end_time":   now.Add(time.Hour).Format(time.RFC3339),
				"is_fixed":   true,
				"duration":   0,
			},
		},
		{
			name: "submit_hoisted",
			path: "/monitoring/resources/submit",
			body: map[string]any{
				"resources": []map[string]any{ref},
				"status":    0,
				"output":    "go-it-malformed-negative-control",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// client.post runs the full request path (auth header, 401 re-auth,
			// body close) and returns the parsed *APIError.
			err := client.post(t.Context(), tc.path, tc.body, nil)
			if err == nil {
				t.Fatalf("%s: malformed body was ACCEPTED (nil error); the accept signal is vacuous", tc.name)
			}
			apiErr, ok := errors.AsType[*APIError](err)
			if !ok {
				t.Fatalf("%s: expected *APIError, got %v", tc.name, err)
			}
			if !isSchemaValidationError(apiErr) {
				t.Errorf("%s: malformed body rejected but not as a schema error (HTTP %d): %s; expected a JSON schema validation failure",
					tc.name, apiErr.HTTPStatus, apiErr.Message)
			}
			t.Logf("%s: correctly rejected as schema error (HTTP %d): %s", tc.name, apiErr.HTTPStatus, apiErr.Message)
		})
	}
}

// TestIntegration_OperationsNilResourcesAccepted proves the fix for issue #80:
// the resource-posting operations send an empty array (not null) for a nil
// Resources so the request is accepted (Comment via make(), the others via
// nilToEmpty). Verified live (Centreon 25.10.16): a body with "resources": null returns HTTP 500 ("[resources] NULL value found, but an array
// is required"), while "resources": [] is accepted as a no-op (HTTP 204). Each
// subtest sends a request with a nil Resources; with the normalization the wire
// carries [] and the live box returns 204, so assertBodyFormatAccepted passes.
// Without the fix the body carries null and returns 500, which
// assertBodyFormatAccepted reports as a rejected body, so these subtests fail
// pre-fix and pass post-fix. The paired unit tests in operations_test.go pin the
// [] wire bytes deterministically; this test confirms the live server accepts it.
func TestIntegration_OperationsNilResourcesAccepted(t *testing.T) {
	client := newIntegrationClient(t)
	uniq := fmt.Sprintf("go-it-nilres-%d", time.Now().UnixNano())

	t.Run("acknowledge", func(t *testing.T) {
		err := client.Operations.Acknowledge(t.Context(), &AcknowledgeRequest{Comment: uniq})
		assertBodyFormatAccepted(t, "acknowledge_nil_resources", err)
	})

	t.Run("disacknowledge", func(t *testing.T) {
		err := client.Operations.Disacknowledge(t.Context(), &DisacknowledgeRequest{})
		assertBodyFormatAccepted(t, "disacknowledge_nil_resources", err)
	})

	t.Run("check", func(t *testing.T) {
		err := client.Operations.Check(t.Context(), &CheckRequest{})
		assertBodyFormatAccepted(t, "check_nil_resources", err)
	})

	t.Run("downtime", func(t *testing.T) {
		now := time.Now()
		err := client.Operations.Downtime(t.Context(), &DowntimeRequest{
			Comment:   uniq,
			StartTime: now,
			EndTime:   now.Add(time.Hour),
			Fixed:     true,
			Duration:  3600,
		})
		assertBodyFormatAccepted(t, "downtime_nil_resources", err)
	})

	t.Run("submit", func(t *testing.T) {
		err := client.Operations.Submit(t.Context(), &SubmitResultRequest{})
		assertBodyFormatAccepted(t, "submit_nil_resources", err)
	})

	t.Run("comment", func(t *testing.T) {
		err := client.Operations.Comment(t.Context(), &CommentRequest{Comment: uniq})
		assertBodyFormatAccepted(t, "comment_nil_resources", err)
	})
}

// --- Configuration CRUD lifecycle for #57 (commands) and #58 (service
// categories / groups). Categories and groups have a delete route, so they
// round-trip Create -> Get -> Update -> Get and clean up. Commands have a delete
// route on 26.10 only: the command test there deletes what it creates, and on
// 25.10 it reuses a stable name instead. ---

func TestIntegration_ServiceCategoryLifecycle(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-svccat-%d", time.Now().UnixNano())
	id, err := client.ServiceCategories.Create(t.Context(), CreateServiceCategoryRequest{
		Name:  name,
		Alias: "GO IT category",
	})
	if err != nil {
		t.Fatalf("ServiceCategories.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.ServiceCategories.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete service category %d: %v", id, err)
		}
	})

	cat, err := client.ServiceCategories.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("ServiceCategories.Get: %v", err)
	}
	if cat.ID != id {
		t.Errorf("Get ID = %d, want %d", cat.ID, id)
	}
	if cat.Name != name {
		t.Errorf("Get Name = %q, want %q", cat.Name, name)
	}

	const newAlias = "GO IT category updated"
	if err := client.ServiceCategories.Update(t.Context(), id, UpdateServiceCategoryRequest{
		Name:  name,
		Alias: newAlias,
	}); err != nil {
		t.Fatalf("ServiceCategories.Update: %v", err)
	}

	cat2, err := client.ServiceCategories.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("ServiceCategories.Get (after update): %v", err)
	}
	if cat2.Alias != newAlias {
		t.Errorf("Alias after update = %q, want %q", cat2.Alias, newAlias)
	}
}

func TestIntegration_ServiceGroupLifecycle(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-svcgrp-%d", time.Now().UnixNano())
	id, err := client.ServiceGroups.Create(t.Context(), CreateServiceGroupRequest{
		Name:  name,
		Alias: "GO IT group",
	})
	if err != nil {
		t.Fatalf("ServiceGroups.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.ServiceGroups.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete service group %d: %v", id, err)
		}
	})

	sg, err := client.ServiceGroups.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("ServiceGroups.Get: %v", err)
	}
	if sg.ID != id {
		t.Errorf("Get ID = %d, want %d", sg.ID, id)
	}
	if sg.Name != name {
		t.Errorf("Get Name = %q, want %q", sg.Name, name)
	}

	const newAlias = "GO IT group updated"
	if err := client.ServiceGroups.Update(t.Context(), id, UpdateServiceGroupRequest{
		Name:  name,
		Alias: newAlias,
	}); err != nil {
		t.Fatalf("ServiceGroups.Update: %v", err)
	}

	sg2, err := client.ServiceGroups.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("ServiceGroups.Get (after update): %v", err)
	}
	if sg2.Alias != newAlias {
		t.Errorf("Alias after update = %q, want %q", sg2.Alias, newAlias)
	}
}

const (
	itCommandName = "go-it-check-command"
	itCommandType = CommandTypeCheck
	itCommandLine = "/usr/lib/nagios/plugins/check_ping -H $HOSTADDRESS$ -w 100,20% -c 500,60% -p 5"
)

func TestIntegration_CommandCreate(t *testing.T) {
	client := newIntegrationClient(t)
	connectorID := firstITConnectorID(t, client)

	if isAPIPlatformServer(t, client) {
		testITCommandCreate2610(t, client, connectorID)
		return
	}

	// Centreon 25.10 has no command delete route, so this test reuses a stable
	// name rather than creating a fresh object every run.
	id := existingITCommandID(t, client)
	if id == 0 {
		id = createITCommand(t, client, connectorID)
	}

	// Both the reuse path and the create path end with Get, so Get is exercised
	// on every version.
	got, err := client.Commands.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("Commands.Get(%d): %v", id, err)
	}
	if got.Name != itCommandName {
		t.Errorf("Get Name = %q, want %q", got.Name, itCommandName)
	}
	if got.Type != itCommandType {
		t.Errorf("Get Type = %v, want %v", got.Type, itCommandType)
	}
	if got.CommandLine != itCommandLine {
		t.Errorf("Get CommandLine = %q, want %q", got.CommandLine, itCommandLine)
	}

	// A comment is a 26.10 field: the refusal sends no create request, so it
	// leaves no state.
	_, err = client.Commands.Create(t.Context(), CreateCommandRequest{
		Name: itCommandName + "-comment", Type: itCommandType, CommandLine: itCommandLine, Comment: "x",
	})
	if !errors.Is(err, ErrRequiresNewerCentreon) {
		t.Errorf("Create with Comment error = %v, want it to wrap ErrRequiresNewerCentreon", err)
	}
}

// firstITConnectorID returns the ID of the first connector the server lists, or
// 0 when there is none.
func firstITConnectorID(t *testing.T, client *Client) int {
	t.Helper()
	conns, err := client.Connectors.List(t.Context(), WithLimit(1))
	if err != nil {
		t.Fatalf("Connectors.List: %v", err)
	}
	if len(conns.Result) == 0 {
		t.Log("the server has no connector; the connector fields are not exercised")
		return 0
	}
	return conns.Result[0].ID
}

// deleteITCommand deletes a command a test created. It uses a context that
// survives the end of the test, because t.Context() is cancelled before
// cleanups run, and ignores a command that is already gone.
func deleteITCommand(t *testing.T, client *Client, id int) {
	t.Helper()
	ctx, cancel := cleanupContext(t)
	defer cancel()
	if err := client.Commands.Delete(ctx, id); err != nil {
		if _, gone := errors.AsType[*NotFoundError](err); !gone {
			t.Errorf("cleanup: Commands.Delete(%d): %v", id, err)
		}
	}
}

// testITCommandCreate2610 creates a uniquely named command with a connector and
// a comment, reads it back, and deletes it. The ConnectorID here is the live
// check that the connector IRI the client builds is accepted on POST.
func testITCommandCreate2610(t *testing.T, client *Client, connectorID int) {
	t.Helper()
	const comment = "go-it comment"
	name := fmt.Sprintf("%s-%d", itCommandName, time.Now().UnixNano())
	cmd, err := client.Commands.Create(t.Context(), CreateCommandRequest{
		Name: name, Type: itCommandType, CommandLine: itCommandLine, ConnectorID: connectorID, Comment: comment,
	})
	if err != nil {
		t.Fatalf("Commands.Create: %v", err)
	}
	t.Cleanup(func() { deleteITCommand(t, client, cmd.ID) })

	got, err := client.Commands.Get(t.Context(), cmd.ID)
	if err != nil {
		t.Fatalf("Commands.Get(%d): %v", cmd.ID, err)
	}
	for what, c := range map[string]*Command{"Create": cmd, "Get": got} {
		if c.Name != name || c.Type != itCommandType || c.CommandLine != itCommandLine {
			t.Errorf("%s returned %q type %v line %q", what, c.Name, c.Type, c.CommandLine)
		}
		if c.Comment == nil || *c.Comment != comment {
			t.Errorf("%s Comment = %v, want %q", what, c.Comment, comment)
		}
		if connectorID != 0 && (c.Connector == nil || c.Connector.ID != connectorID) {
			t.Errorf("%s Connector = %+v, want ID %d", what, c.Connector, connectorID)
		}
	}
}

// existingITCommandID returns the ID of the reserved test command, or 0 when a
// prior run has not created it yet.
func existingITCommandID(t *testing.T, client *Client) int {
	t.Helper()
	existing, err := client.Commands.List(t.Context(), WithSearch(Eq("name", itCommandName)))
	if err != nil {
		t.Fatalf("Commands.List: %v", err)
	}
	for i := range existing.Result {
		c := &existing.Result[i]
		if c.Name != itCommandName {
			continue
		}
		// The reserved test name is already taken (a prior run created it).
		// Reuse it only when it matches the fixture; otherwise a wrong command
		// would let this test pass without ever exercising Create, and it can
		// neither be recreated (duplicate name) nor deleted (no delete route on 25.10).
		if c.Type != itCommandType || c.CommandLine != itCommandLine {
			t.Fatalf("command %q exists but does not match the fixture (type=%v, command_line=%q); cannot reuse, recreate, or delete it on 25.10",
				itCommandName, c.Type, c.CommandLine)
		}
		t.Logf("command %q already exists (id %d, type %v); reusing", itCommandName, c.ID, c.Type)
		return c.ID
	}
	return 0
}

// createITCommand creates the reserved test command, checks the Create result
// and a List readback, and returns the new ID. A non-zero connectorID is the
// live check of the connector_id key on 25.10.
func createITCommand(t *testing.T, client *Client, connectorID int) int {
	t.Helper()
	cmd, err := client.Commands.Create(t.Context(), CreateCommandRequest{
		Name:        itCommandName,
		Type:        itCommandType,
		CommandLine: itCommandLine,
		ConnectorID: connectorID,
	})
	if err != nil {
		t.Fatalf("Commands.Create: %v", err)
	}
	if cmd.ID == 0 {
		t.Fatal("Create returned a command with zero ID")
	}
	if cmd.Name != itCommandName || cmd.Type != itCommandType || cmd.CommandLine != itCommandLine {
		t.Errorf("Create returned %q type %v line %q, want %q type %v line %q",
			cmd.Name, cmd.Type, cmd.CommandLine, itCommandName, itCommandType, itCommandLine)
	}
	if connectorID != 0 && (cmd.Connector == nil || cmd.Connector.ID != connectorID) {
		t.Errorf("Create returned Connector %+v, want ID %d", cmd.Connector, connectorID)
	}

	back, err := client.Commands.List(t.Context(), WithSearch(Eq("name", itCommandName)))
	if err != nil {
		t.Fatalf("Commands.List (readback): %v", err)
	}
	if !slices.ContainsFunc(back.Result, func(c Command) bool { return c.Name == itCommandName && c.Type == itCommandType }) {
		t.Errorf("created command %q (type %v) not found on readback", itCommandName, itCommandType)
	}
	return cmd.ID
}

// TestIntegration_CommandWriteRoutes exercises Update, Delete and Duplicate. A
// server older than 26.10 must refuse all three before their request is sent.
// On 26.10 the test creates a command under a per-run token, and removes it and
// every copy whose name carries the token.
func TestIntegration_CommandWriteRoutes(t *testing.T) {
	client := newIntegrationClient(t)
	ctx := t.Context()

	if !isAPIPlatformServer(t, client) {
		_, updErr := client.Commands.Update(ctx, 1, &UpdateCommandRequest{Comment: new("x")})
		delErr := client.Commands.Delete(ctx, 1)
		_, dupErr := client.Commands.Duplicate(ctx, 1)
		for what, err := range map[string]error{"Update": updErr, "Delete": delErr, "Duplicate": dupErr} {
			if !errors.Is(err, ErrRequiresNewerCentreon) {
				t.Errorf("%s error = %v, want it to wrap ErrRequiresNewerCentreon", what, err)
			}
		}
		t.Skip("Update, Delete and Duplicate need Centreon 26.10 or later")
	}

	token := fmt.Sprintf("go-it-cmd-%d", time.Now().UnixNano())
	created, err := client.Commands.Create(ctx, CreateCommandRequest{Name: token, Type: itCommandType, CommandLine: "/bin/true"})
	if err != nil {
		t.Fatalf("Commands.Create: %v", err)
	}
	t.Cleanup(func() { sweepITCommands(t, client, token) })
	t.Cleanup(func() { deleteITCommand(t, client, created.ID) })

	checkITCommandUpdates(t, client, created.ID, token)
	checkITCommandDuplicateAndDelete(t, client, created.ID)
}

// sweepITCommands deletes every command whose name contains token, which
// includes the server-named copies Duplicate makes.
func sweepITCommands(t *testing.T, client *Client, token string) {
	t.Helper()
	ctx, cancel := cleanupContext(t)
	defer cancel()
	found, err := client.Commands.List(ctx, WithSearch(Lk("name", "%"+token+"%")), WithLimit(200))
	if err != nil {
		t.Errorf("cleanup: Commands.List: %v", err)
		return
	}
	for i := range found.Result {
		deleteITCommand(t, client, found.Result[i].ID)
	}
}

// checkITCommandUpdates runs the Update cases against command id, whose name is
// token.
func checkITCommandUpdates(t *testing.T, client *Client, id int, token string) {
	t.Helper()
	ctx := t.Context()
	connectorID := firstITConnectorID(t, client)

	upd := &UpdateCommandRequest{CommandLine: new("/bin/false"), IsActivated: new(false), Comment: new("c")}
	if connectorID != 0 {
		upd.ConnectorID = &connectorID
	}
	got, err := client.Commands.Update(ctx, id, upd)
	if err != nil {
		t.Fatalf("Commands.Update: %v", err)
	}
	wantStr(t, "CommandLine", got.CommandLine, "/bin/false")
	wantBool(t, "IsActivated", got.IsActivated, false)
	wantStrPtr(t, "Comment", got.Comment, "c")
	if connectorID != 0 && (got.Connector == nil || got.Connector.ID != connectorID) {
		t.Errorf("Connector = %+v, want ID %d", got.Connector, connectorID)
	}

	got, err = client.Commands.Update(ctx, id, &UpdateCommandRequest{Comment: new(""), ConnectorID: new(0)})
	if err != nil {
		t.Fatalf("Commands.Update (clear): %v", err)
	}
	if got.Comment != nil || got.Connector != nil {
		t.Errorf("after clearing, Comment = %v and Connector = %+v, want both nil", got.Comment, got.Connector)
	}

	// The server trims the name and turns inner whitespace into "_"; the token
	// stays a substring, so the cleanup sweep still finds the command.
	got, err = client.Commands.Update(ctx, id, &UpdateCommandRequest{Name: new("  " + token + " renamed  ")})
	if err != nil {
		t.Fatalf("Commands.Update (rename): %v", err)
	}
	wantStr(t, "Name", got.Name, token+"_renamed")

	// A connector that does not exist is a 404 on the connector, not on the command.
	_, err = client.Commands.Update(ctx, id, &UpdateCommandRequest{ConnectorID: new(999999)})
	if _, isCmd := errors.AsType[*NotFoundError](err); isCmd {
		t.Errorf("Update with a missing connector = %v, must not be a *NotFoundError", err)
	}
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("Update with a missing connector error = %v, want an *APIError with HTTP 404", err)
	}
}

// checkITCommandDuplicateAndDelete duplicates command id together with an ID
// that does not exist, then deletes the copy twice.
func checkITCommandDuplicateAndDelete(t *testing.T, client *Client, id int) {
	t.Helper()
	ctx := t.Context()

	results, err := client.Commands.Duplicate(ctx, id, 999999999)
	if _, ok := errors.AsType[*BulkError](err); !ok {
		t.Fatalf("Duplicate error = %v, want *BulkError", err)
	}
	if len(results) != 2 || !results[0].OK() || results[1].OK() {
		t.Fatalf("Duplicate results = %+v, want one copy and one failure", results)
	}
	copyID := results[0].ID
	if copyID <= 0 {
		t.Fatalf("copy ID = %d from IRI %q, want a positive ID", copyID, results[0].Href)
	}
	if err := client.Commands.Delete(ctx, copyID); err != nil {
		t.Fatalf("Commands.Delete(copy %d): %v", copyID, err)
	}
	if _, ok := errors.AsType[*NotFoundError](client.Commands.Delete(ctx, copyID)); !ok {
		t.Errorf("second Delete of %d is not a *NotFoundError", copyID)
	}
}

// TestIntegration_UserFilterLifecycle exercises the events-view user filter CRUD
// round-trip that mock unit tests could not reach: Create and Update must send
// the plural "criterias" array (25.10.x rejects the singular key with HTTP 500),
// Get must decode "criterias" and "order", and Patch reorders (it sends "order",
// not "name"). This is the first live round-trip for this service (#71). The
// criteria must survive Get followed by Update, search_data included.
func TestIntegration_UserFilterLifecycle(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-filter-%d", time.Now().UnixNano())
	criteria := []FilterCriteria{
		{
			Name:  "resource_types",
			Type:  "multi_select",
			Value: []any{map[string]any{"id": "host", "name": "Host"}},
			SearchData: &FilterSearchData{
				Field: "type", ID: "resource_types", Type: "multi_select",
				// "extra" is not in the schema of a value, which allows other keys.
				Values: []map[string]any{{"id": "host", "value": "Host", "valueId": 1.0, "extra": "kept"}},
			},
		},
		{Name: "search", Type: "text", Value: "abc"},
	}
	id, err := client.UserFilters.Create(t.Context(), CreateUserFilterRequest{Name: name, Criteria: criteria})
	if err != nil {
		t.Fatalf("UserFilters.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.UserFilters.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete user filter %d: %v", id, err)
		}
	})

	uf, err := client.UserFilters.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("UserFilters.Get: %v", err)
	}
	if uf.ID != id {
		t.Errorf("Get ID = %d, want %d", uf.ID, id)
	}
	if uf.Name != name {
		t.Errorf("Get Name = %q, want %q", uf.Name, name)
	}
	if !reflect.DeepEqual(uf.Criteria, criteria) {
		t.Errorf("Get Criteria = %+v, want %+v", uf.Criteria, criteria)
	}

	newName := name + "-upd"
	if err := client.UserFilters.Update(t.Context(), id, UpdateUserFilterRequest{Name: newName, Criteria: uf.Criteria}); err != nil {
		t.Fatalf("UserFilters.Update (PUT): %v", err)
	}
	uf2, err := client.UserFilters.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("UserFilters.Get (after update): %v", err)
	}
	if uf2.Name != newName {
		t.Errorf("Name after update = %q, want %q", uf2.Name, newName)
	}
	if !reflect.DeepEqual(uf2.Criteria, criteria) {
		t.Errorf("Criteria after update = %+v, want %+v", uf2.Criteria, criteria)
	}

	// Patch is a reorder-only route: sending the filter's current order is a safe
	// no-op that still proves the "order" body is accepted and "name" is not
	// required.
	if err := client.UserFilters.Patch(t.Context(), id, PatchUserFilterRequest{Order: uf2.Order}); err != nil {
		t.Fatalf("UserFilters.Patch (reorder to current order %d): %v", uf2.Order, err)
	}
}

// TestIntegration_TimePeriodUpdateExceptions proves the #72 fix live: PUT
// /configuration/timeperiods/{id} requires the exceptions field on 25.10.x, so
// Update must always send it (a nil Exceptions slice is normalized to []). A
// pre-fix Update omitted exceptions and got HTTP 400 "[exceptions] required".
func TestIntegration_TimePeriodUpdateExceptions(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-tp-%d", time.Now().UnixNano())
	id, err := client.TimePeriods.Create(t.Context(), &CreateTimePeriodRequest{
		Name:  name,
		Alias: "GO IT time period",
		Days:  []TimePeriodDay{{Day: 1, TimeRange: "08:00-17:00"}},
	})
	if err != nil {
		t.Fatalf("TimePeriods.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.TimePeriods.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete time period %d: %v", id, err)
		}
	})

	const newAlias = "GO IT time period updated"
	// No Exceptions set: the client must still send "exceptions":[] or the server
	// rejects the update with HTTP 400 "[exceptions] required".
	if err := client.TimePeriods.Update(t.Context(), id, &UpdateTimePeriodRequest{
		Name:  name,
		Alias: newAlias,
		Days:  []TimePeriodDay{{Day: 1, TimeRange: "09:00-18:00"}},
	}); err != nil {
		t.Fatalf("TimePeriods.Update: want success (no HTTP 400 for missing exceptions), got %v", err)
	}

	tp, err := client.TimePeriods.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("TimePeriods.Get (after update): %v", err)
	}
	if tp.Alias != newAlias {
		t.Errorf("Alias after update = %q, want %q", tp.Alias, newAlias)
	}
}

func TestIntegration_TimePeriodExceptionRoundTrip(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-tp-exc-%d", time.Now().UnixNano())
	id, err := client.TimePeriods.Create(t.Context(), &CreateTimePeriodRequest{
		Name:  name,
		Alias: "GO IT exception round-trip",
		Days:  []TimePeriodDay{{Day: 1, TimeRange: "08:00-17:00"}},
	})
	if err != nil {
		t.Fatalf("TimePeriods.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.TimePeriods.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete time period %d: %v", id, err)
		}
	})

	// Update with a typed exception; the client sends only day_range/time_range
	// (TimePeriodExceptionRequest has no id field).
	if err := client.TimePeriods.Update(t.Context(), id, &UpdateTimePeriodRequest{
		Name:  name,
		Alias: "GO IT exception round-trip",
		Days:  []TimePeriodDay{{Day: 1, TimeRange: "08:00-17:00"}},
		Exceptions: []TimePeriodExceptionRequest{
			{DayRange: "january 1", TimeRange: "00:00-00:00"},
		},
	}); err != nil {
		t.Fatalf("TimePeriods.Update with exception: %v", err)
	}

	tp, err := client.TimePeriods.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("TimePeriods.Get (after update): %v", err)
	}
	if len(tp.Exceptions) != 1 {
		t.Fatalf("len(Exceptions) after update = %d, want 1", len(tp.Exceptions))
	}
	exc := tp.Exceptions[0]
	if exc.DayRange != "january 1" {
		t.Errorf("Exceptions[0].DayRange = %q, want %q", exc.DayRange, "january 1")
	}
	if exc.TimeRange != "00:00-00:00" {
		t.Errorf("Exceptions[0].TimeRange = %q, want %q", exc.TimeRange, "00:00-00:00")
	}
	// The server assigns a read-only id on write; decoding a non-zero id back
	// confirms the read side models it (TimePeriodException.ID).
	if exc.ID == 0 {
		t.Errorf("Exceptions[0].ID = 0, want a server-assigned non-zero id")
	}
	t.Logf("exception round-trip ok: id=%d day_range=%q time_range=%q", exc.ID, exc.DayRange, exc.TimeRange)
}

func TestIntegration_HostTemplateGet(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-htpl-%d", time.Now().UnixNano())
	id, err := client.HostTemplates.Create(t.Context(), CreateHostTemplateRequest{
		Name:  name,
		Alias: "GO IT host template",
	})
	if err != nil {
		t.Fatalf("HostTemplates.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.HostTemplates.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete host template %d: %v", id, err)
		}
	})

	detail, err := client.HostTemplates.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("HostTemplates.Get(%d): %v", id, err)
	}
	if detail.ID != id {
		t.Errorf("Get ID = %d, want %d", detail.ID, id)
	}
	if detail.Name != name {
		t.Errorf("Get Name = %q, want %q", detail.Name, name)
	}
	wantFieldsSet(t, "HostTemplateDetail", detail,
		"ActiveCheckEnabled", "PassiveCheckEnabled", "NotificationEnabled", "FlapDetectionEnabled",
		"AddInheritedContact", "AddInheritedContactGroup")
	listed, err := client.HostTemplates.GetByID(t.Context(), id)
	if err != nil {
		t.Fatalf("HostTemplates.GetByID(%d): %v", id, err)
	}
	wantFieldsSet(t, "HostTemplate", listed,
		"ActiveCheckEnabled", "PassiveCheckEnabled", "NotificationEnabled", "FlapDetectionEnabled",
		"EventHandlerEnabled", "AddInheritedContact", "AddInheritedContactGroup")
	// A freshly created bare template carries no relationships; asserting the
	// detail decodes cleanly is the point here. The populated-relationship
	// decode is pinned by the unit test, and template macros by
	// TestIntegration_TemplateMacros.
	t.Logf("host template %d detail OK: %d categories, %d parent templates, %d macros",
		id, len(detail.Categories), len(detail.Templates), len(detail.Macros))
}

func TestIntegration_ServiceTemplateGet(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-stpl-%d", time.Now().UnixNano())
	id, err := client.ServiceTemplates.Create(t.Context(), CreateServiceTemplateRequest{
		Name:  name,
		Alias: "GO IT service template",
	})
	if err != nil {
		t.Fatalf("ServiceTemplates.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.ServiceTemplates.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete service template %d: %v", id, err)
		}
	})

	detail, err := client.ServiceTemplates.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("ServiceTemplates.Get(%d): %v", id, err)
	}
	if detail.ID != id {
		t.Errorf("Get ID = %d, want %d", detail.ID, id)
	}
	if detail.Name != name {
		t.Errorf("Get Name = %q, want %q", detail.Name, name)
	}
	svcTplFields := []string{
		"ActiveCheckEnabled", "PassiveCheckEnabled", "VolatilityEnabled", "NotificationEnabled",
		"FlapDetectionEnabled", "EventHandlerEnabled", "IsContactAdditiveInheritance", "IsContactGroupAdditiveInheritance",
	}
	wantFieldsSet(t, "ServiceTemplateDetail", detail, svcTplFields...)
	listed, err := client.ServiceTemplates.GetByID(t.Context(), id)
	if err != nil {
		t.Fatalf("ServiceTemplates.GetByID(%d): %v", id, err)
	}
	wantFieldsSet(t, "ServiceTemplate", listed, svcTplFields...)
	t.Logf("service template %d detail OK: %d categories, %d groups, %d macros",
		id, len(detail.Categories), len(detail.Groups), len(detail.Macros))
}

// TestIntegration_TemplateMacros creates a host template and a service
// template with a plain and a password macro, then replaces the set: the plain
// macro is dropped, a new one added, and the password macro sent back with
// KeepStoredPassword. Get needs Centreon 25.10+.
func TestIntegration_TemplateMacros(t *testing.T) {
	client := newIntegrationClient(t)
	v, err := client.Platform.Versions(t.Context())
	if err != nil {
		t.Fatalf("Platform.Versions: %v", err)
	}
	if !v.AtLeast(25, 10) {
		t.Skipf("Centreon %s has no per-id template detail route (needs 25.10+)", v.Web.Version)
	}
	t.Run("host template", func(t *testing.T) {
		get, update := hostTemplateMacroFixture(t, client)
		checkTemplateMacroRoundTrip(t, get, update)
	})
	t.Run("service template", func(t *testing.T) {
		get, update := serviceTemplateMacroFixture(t, client)
		checkTemplateMacroRoundTrip(t, get, update)
	})
}

// templateMacrosInitial is the macro set TestIntegration_TemplateMacros
// creates its templates with.
func templateMacrosInitial() []Macro {
	return []Macro{
		{Name: "GOIT_PLAIN", Value: "one", Description: "plain"},
		{Name: "GOIT_SECRET", Value: "s3cr3t", IsPassword: true},
	}
}

// hostTemplateMacroFixture creates a host template with templateMacrosInitial
// and returns functions that read its macros and replace them.
func hostTemplateMacroFixture(t *testing.T, client *Client) (get func() []Macro, update func([]Macro)) {
	t.Helper()
	name := fmt.Sprintf("go-it-htpl-macros-%d", time.Now().UnixNano())
	id, err := client.HostTemplates.Create(t.Context(), CreateHostTemplateRequest{
		Name: name, Alias: "GO IT host template macros", Macros: templateMacrosInitial(),
	})
	if err != nil {
		t.Fatalf("HostTemplates.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.HostTemplates.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete host template %d: %v", id, err)
		}
	})
	get = func() []Macro {
		t.Helper()
		d, err := client.HostTemplates.Get(t.Context(), id)
		if err != nil {
			t.Fatalf("HostTemplates.Get(%d): %v", id, err)
		}
		return toMacros(d.Macros)
	}
	update = func(macros []Macro) {
		t.Helper()
		if err := client.HostTemplates.Update(t.Context(), id, UpdateHostTemplateRequest{Macros: &macros}); err != nil {
			t.Fatalf("HostTemplates.Update: %v", err)
		}
	}
	return get, update
}

// serviceTemplateMacroFixture is hostTemplateMacroFixture for a service
// template.
func serviceTemplateMacroFixture(t *testing.T, client *Client) (get func() []Macro, update func([]Macro)) {
	t.Helper()
	name := fmt.Sprintf("go-it-stpl-macros-%d", time.Now().UnixNano())
	id, err := client.ServiceTemplates.Create(t.Context(), CreateServiceTemplateRequest{
		Name: name, Alias: "GO IT service template macros", Macros: templateMacrosInitial(),
	})
	if err != nil {
		t.Fatalf("ServiceTemplates.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.ServiceTemplates.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete service template %d: %v", id, err)
		}
	})
	get = func() []Macro {
		t.Helper()
		d, err := client.ServiceTemplates.Get(t.Context(), id)
		if err != nil {
			t.Fatalf("ServiceTemplates.Get(%d): %v", id, err)
		}
		return toMacros(d.Macros)
	}
	update = func(macros []Macro) {
		t.Helper()
		if err := client.ServiceTemplates.Update(t.Context(), id, UpdateServiceTemplateRequest{Macros: &macros}); err != nil {
			t.Fatalf("ServiceTemplates.Update: %v", err)
		}
	}
	return get, update
}

// toMacros converts macros read back from a Get into write-side Macros.
func toMacros[M interface{ ToMacro() Macro }](macros []M) []Macro {
	out := make([]Macro, 0, len(macros))
	for _, m := range macros {
		out = append(out, m.ToMacro())
	}
	return out
}

// checkTemplateMacroRoundTrip asserts the macros created by
// TestIntegration_TemplateMacros read back, then replaces them and asserts the
// replace semantics.
func checkTemplateMacroRoundTrip(t *testing.T, get func() []Macro, update func([]Macro)) {
	t.Helper()
	byName := func(macros []Macro) map[string]Macro {
		m := make(map[string]Macro, len(macros))
		for _, mac := range macros {
			m[mac.Name] = mac
		}
		return m
	}

	got := byName(get())
	if p, ok := got["GOIT_PLAIN"]; !ok || p.Value != "one" || p.Description != "plain" {
		t.Errorf("after create, GOIT_PLAIN = %+v (present %v), want value one, description plain", p, ok)
	}
	secret, ok := got["GOIT_SECRET"]
	if !ok || !secret.IsPassword || !secret.KeepStoredPassword {
		t.Fatalf("after create, GOIT_SECRET = %+v (present %v), want a masked password macro", secret, ok)
	}

	update([]Macro{secret, {Name: "GOIT_NEW", Value: "two"}})

	got = byName(get())
	if _, ok := got["GOIT_PLAIN"]; ok {
		t.Error("after update, GOIT_PLAIN still present, want it deleted by the replace")
	}
	if n, ok := got["GOIT_NEW"]; !ok || n.Value != "two" {
		t.Errorf("after update, GOIT_NEW = %+v (present %v), want value two", n, ok)
	}
	if s, ok := got["GOIT_SECRET"]; !ok || !s.IsPassword {
		t.Errorf("after update, GOIT_SECRET = %+v (present %v), want the password macro kept", s, ok)
	}
}

// TestIntegration_TemplateLinks links templates through the create and update
// requests: a host template gets a parent host template, then loses it; a
// service template gets a parent service template and a host template, then
// loses the host template. Get needs Centreon 25.10+.
func TestIntegration_TemplateLinks(t *testing.T) {
	client := newIntegrationClient(t)
	v, err := client.Platform.Versions(t.Context())
	if err != nil {
		t.Fatalf("Platform.Versions: %v", err)
	}
	if !v.AtLeast(25, 10) {
		t.Skipf("Centreon %s has no per-id template detail route (needs 25.10+)", v.Web.Version)
	}
	stamp := time.Now().UnixNano()

	createHostTemplate := func(name string, parents []int) int {
		t.Helper()
		id, err := client.HostTemplates.Create(t.Context(), CreateHostTemplateRequest{
			Name:      fmt.Sprintf("go-it-link-%s-%d", name, stamp),
			Alias:     "GO IT template links",
			Templates: parents,
		})
		if err != nil {
			t.Fatalf("HostTemplates.Create(%s): %v", name, err)
		}
		t.Cleanup(func() {
			if err := client.HostTemplates.Delete(context.Background(), id); err != nil {
				t.Logf("cleanup: delete host template %d: %v", id, err)
			}
		})
		return id
	}
	createServiceTemplate := func(name string, parent int, hostTemplates []int) int {
		t.Helper()
		id, err := client.ServiceTemplates.Create(t.Context(), CreateServiceTemplateRequest{
			Name:              fmt.Sprintf("go-it-link-%s-%d", name, stamp),
			Alias:             "GO IT template links",
			ServiceTemplateID: parent,
			HostTemplates:     hostTemplates,
		})
		if err != nil {
			t.Fatalf("ServiceTemplates.Create(%s): %v", name, err)
		}
		t.Cleanup(func() {
			if err := client.ServiceTemplates.Delete(context.Background(), id); err != nil {
				t.Logf("cleanup: delete service template %d: %v", id, err)
			}
		})
		return id
	}

	// Cleanups run last in first out, so children are deleted before parents.
	parentHost := createHostTemplate("hp", nil)
	childHost := createHostTemplate("hc", []int{parentHost})
	parentService := createServiceTemplate("sp", 0, nil)
	childService := createServiceTemplate("sc", parentService, []int{childHost})

	hostDetail, err := client.HostTemplates.Get(t.Context(), childHost)
	if err != nil {
		t.Fatalf("HostTemplates.Get(%d): %v", childHost, err)
	}
	if len(hostDetail.Templates) != 1 || hostDetail.Templates[0].ID != parentHost {
		t.Errorf("host template parents = %+v, want [%d]", hostDetail.Templates, parentHost)
	}
	if err := client.HostTemplates.Update(t.Context(), childHost, UpdateHostTemplateRequest{Templates: &[]int{}}); err != nil {
		t.Fatalf("HostTemplates.Update(%d): %v", childHost, err)
	}
	hostDetail, err = client.HostTemplates.Get(t.Context(), childHost)
	if err != nil {
		t.Fatalf("HostTemplates.Get(%d) after update: %v", childHost, err)
	}
	if len(hostDetail.Templates) != 0 {
		t.Errorf("host template parents after clearing = %+v, want none", hostDetail.Templates)
	}

	svcDetail, err := client.ServiceTemplates.Get(t.Context(), childService)
	if err != nil {
		t.Fatalf("ServiceTemplates.Get(%d): %v", childService, err)
	}
	if svcDetail.ServiceTemplateID == nil || *svcDetail.ServiceTemplateID != parentService {
		t.Errorf("service template parent = %v, want %d", svcDetail.ServiceTemplateID, parentService)
	}
	if !slices.Equal(svcDetail.HostTemplates, []int{childHost}) {
		t.Errorf("service template host templates = %v, want [%d]", svcDetail.HostTemplates, childHost)
	}
	if err := client.ServiceTemplates.Update(t.Context(), childService, UpdateServiceTemplateRequest{HostTemplates: &[]int{}}); err != nil {
		t.Fatalf("ServiceTemplates.Update(%d): %v", childService, err)
	}
	svcDetail, err = client.ServiceTemplates.Get(t.Context(), childService)
	if err != nil {
		t.Fatalf("ServiceTemplates.Get(%d) after update: %v", childService, err)
	}
	if len(svcDetail.HostTemplates) != 0 {
		t.Errorf("service template host templates after clearing = %v, want none", svcDetail.HostTemplates)
	}
}

func TestIntegration_ListConnectors(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Connectors.List(t.Context())
	if err != nil {
		t.Fatalf("Connectors.List: %v", err)
	}
	if len(resp.Result) == 0 {
		t.Fatal("Connectors.List returned no connectors, want at least one")
	}
	t.Logf("Found %d connectors (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ConnectorGet(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.Connectors.List(t.Context(), WithLimit(1))
	if err != nil {
		t.Fatalf("Connectors.List: %v", err)
	}
	if len(resp.Result) == 0 {
		t.Skip("no connectors to fetch")
	}
	want := resp.Result[0]
	got, err := client.Connectors.Get(t.Context(), want.ID)
	if err != nil {
		t.Fatalf("Connectors.Get(%d): %v", want.ID, err)
	}
	if got.Name != want.Name {
		t.Errorf("Get Name = %q, want %q", got.Name, want.Name)
	}
}

func TestIntegration_ListAccessGroups(t *testing.T) {
	client := newIntegrationClient(t)

	resp, err := client.AccessGroups.List(t.Context())
	if err != nil {
		t.Fatalf("AccessGroups.List: %v", err)
	}
	// The built-in "ALL" access group exists on every Centreon install, so this
	// asserts real decoded content rather than only that the call succeeded.
	found := false
	for _, g := range resp.Result {
		if g.Name == "ALL" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected the built-in \"ALL\" access group among %d result(s)", len(resp.Result))
	}
	t.Logf("Found %d access groups (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_ListIcons(t *testing.T) {
	client := newIntegrationClient(t)

	// A stock Centreon install has an empty media library (view_img), so the
	// list is often empty; the test asserts only that the call succeeds and the
	// response decodes.
	resp, err := client.Icons.List(t.Context())
	if err != nil {
		t.Fatalf("Icons.List: %v", err)
	}
	t.Logf("Found %d icons (total: %d)", len(resp.Result), resp.Meta.Total)
}

func TestIntegration_AgentConfigurationLifecycle(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-agentcfg-%d", time.Now().UnixNano())
	conf := json.RawMessage(`{"otel_public_certificate":"/etc/pki/pub.crt","otel_ca_certificate":"/etc/pki/ca.crt","otel_private_key":"/etc/pki/priv.key","conf_server_port":1443,"conf_certificate":"/etc/pki/conf.crt","conf_private_key":"/etc/pki/conf.key"}`)

	id, err := client.AgentConfigurations.Create(t.Context(), &CreateAgentConfigurationRequest{
		Type: "telegraf", Name: name, ConnectionMode: "secure",
		PollerIDs: []int{1}, Configuration: conf,
	})
	if err != nil {
		t.Fatalf("AgentConfigurations.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.AgentConfigurations.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete agent configuration %d: %v", id, err)
		}
	})

	ac, err := client.AgentConfigurations.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("AgentConfigurations.Get: %v", err)
	}
	if ac.ID != id {
		t.Errorf("Get ID = %d, want %d", ac.ID, id)
	}
	if ac.Name != name {
		t.Errorf("Get Name = %q, want %q", ac.Name, name)
	}
	if ac.Type != "telegraf" {
		t.Errorf("Get Type = %q, want telegraf", ac.Type)
	}
	if ac.ConnectionMode != "secure" {
		t.Errorf("Get ConnectionMode = %q, want secure", ac.ConnectionMode)
	}
	if len(ac.Configuration) == 0 {
		t.Error("Get Configuration is empty, want the telegraf config object")
	}

	if err := client.AgentConfigurations.Update(t.Context(), id, &UpdateAgentConfigurationRequest{
		Type: "telegraf", Name: name + "-upd", ConnectionMode: "no-tls",
		PollerIDs: []int{1}, Configuration: conf,
	}); err != nil {
		t.Fatalf("AgentConfigurations.Update: %v", err)
	}

	ac2, err := client.AgentConfigurations.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("AgentConfigurations.Get after update: %v", err)
	}
	if ac2.Name != name+"-upd" {
		t.Errorf("after update Name = %q, want %q", ac2.Name, name+"-upd")
	}
	if ac2.ConnectionMode != "no-tls" {
		t.Errorf("after update ConnectionMode = %q, want no-tls", ac2.ConnectionMode)
	}
}

func TestIntegration_AdditionalConnectorConfigurationLifecycle(t *testing.T) {
	client := newIntegrationClient(t)

	name := fmt.Sprintf("go-it-acc-%d", time.Now().UnixNano())
	createParams := json.RawMessage(`{"port":5700,"vcenters":[{"name":"vc1","url":"https://vc1/sdk","username":"user","password":"pass"}]}`)

	id, err := client.AdditionalConnectorConfigurations.Create(t.Context(), &CreateAdditionalConnectorConfigurationRequest{
		Type: "vmware_v6", Name: name, Description: "GO IT connector",
		Pollers: []int{1}, Parameters: createParams,
	})
	if err != nil {
		t.Fatalf("AdditionalConnectorConfigurations.Create: %v", err)
	}
	t.Cleanup(func() {
		if err := client.AdditionalConnectorConfigurations.Delete(context.Background(), id); err != nil {
			t.Logf("cleanup: delete additional connector configuration %d: %v", id, err)
		}
	})

	acc, err := client.AdditionalConnectorConfigurations.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("AdditionalConnectorConfigurations.Get: %v", err)
	}
	if acc.ID != id || acc.Name != name {
		t.Errorf("Get = {ID:%d Name:%q}, want {ID:%d Name:%q}", acc.ID, acc.Name, id, name)
	}
	if acc.Type != "vmware_v6" {
		t.Errorf("Get Type = %q, want vmware_v6", acc.Type)
	}
	if len(acc.Parameters) == 0 {
		t.Error("Get Parameters is empty, want the vmware_v6 parameters object")
	}

	// The read masks vcenter passwords and assigns each vcenter an id, which the
	// update must echo back (else 25.10.x returns HTTP 500 for vcenters[].id).
	var params struct {
		Vcenters []struct {
			ID int `json:"id"`
		} `json:"vcenters"`
	}
	if err := json.Unmarshal(acc.Parameters, &params); err != nil {
		t.Fatalf("decode parameters: %v", err)
	}
	if len(params.Vcenters) != 1 {
		t.Fatalf("len(vcenters) = %d, want 1", len(params.Vcenters))
	}
	vcID := params.Vcenters[0].ID

	updateParams := json.RawMessage(fmt.Sprintf(`{"port":5701,"vcenters":[{"id":%d,"name":"vc1","url":"https://vc1/sdk","username":"user","password":"pass"}]}`, vcID))
	if err := client.AdditionalConnectorConfigurations.Update(t.Context(), id, &UpdateAdditionalConnectorConfigurationRequest{
		Type: "vmware_v6", Name: name + "-upd", Description: "GO IT connector updated",
		Pollers: []int{1}, Parameters: updateParams,
	}); err != nil {
		t.Fatalf("AdditionalConnectorConfigurations.Update: %v", err)
	}

	acc2, err := client.AdditionalConnectorConfigurations.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("AdditionalConnectorConfigurations.Get after update: %v", err)
	}
	if acc2.Name != name+"-upd" {
		t.Errorf("after update Name = %q, want %q", acc2.Name, name+"-upd")
	}
	if acc2.Description != "GO IT connector updated" {
		t.Errorf("after update Description = %q, want %q", acc2.Description, "GO IT connector updated")
	}
	var updatedParams struct {
		Port int `json:"port"`
	}
	if err := json.Unmarshal(acc2.Parameters, &updatedParams); err != nil {
		t.Fatalf("decode updated parameters: %v", err)
	}
	if updatedParams.Port != 5701 {
		t.Errorf("after update port = %d, want 5701", updatedParams.Port)
	}
}

// TestIntegration_TokenLifecycle creates, lists, and deletes an API token
// against a live instance (issue #65). It never logs the secret.
func TestIntegration_TokenLifecycle(t *testing.T) {
	client := newIntegrationClient(t)
	ctx := t.Context()

	// Resolve a user id to own the token.
	users, err := client.Users.List(ctx, WithLimit(1))
	if err != nil {
		t.Skipf("Users.List: %v (cannot resolve a user id for the token)", err)
	}
	if len(users.Result) == 0 {
		t.Skip("no users available to own a token")
	}
	uid := users.Result[0].ID

	name := fmt.Sprintf("centreon-go-client-it-%d", time.Now().UnixNano())
	// Register cleanup before Create so the token is removed even if a later
	// assertion fails. Uses context.Background() because t.Context() is already
	// cancelled by the time cleanups run.
	t.Cleanup(func() {
		if err := client.Tokens.Delete(context.Background(), name); err != nil {
			t.Logf("cleanup: Delete(%q): %v", name, err)
		}
	})

	tok, err := client.Tokens.Create(ctx, &CreateTokenRequest{Name: name, Type: "api", UserID: uid})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Never log the secret; assert only that one was returned.
	if len(tok.Value) == 0 {
		t.Error("Create returned an empty token secret, want non-empty")
	}
	if tok.Name != name {
		t.Errorf("Create Name = %q, want %q", tok.Name, name)
	}
	if tok.Type != "api" {
		t.Errorf("Create Type = %q, want api", tok.Type)
	}

	// The token must appear in the list, without the secret.
	var found *Token
	for tk, err := range client.Tokens.All(ctx) {
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		if tk.Name == name {
			cp := *tk
			found = &cp
			break
		}
	}
	if found == nil {
		t.Fatalf("token %q not found in list after Create", name)
	}
	if found.Value != "" {
		t.Error("list token carries a non-empty Value, want empty (list omits the secret)")
	}
	if found.IsRevoked {
		t.Error("new token IsRevoked = true, want false")
	}
	if found.User.ID != uid {
		t.Errorf("token User.ID = %d, want %d", found.User.ID, uid)
	}

	// Delete and confirm it is gone.
	if err := client.Tokens.Delete(ctx, name); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	for tk, err := range client.Tokens.All(ctx) {
		if err != nil {
			t.Fatalf("All after delete: %v", err)
		}
		if tk.Name == name {
			t.Errorf("token %q still present after Delete", name)
		}
	}
}

// TestIntegration_MonitoringEnrichmentDecode proves the enriched monitoring
// structs (issue #68) decode against the live wire, including the check_attempt
// string/int asymmetry and the json.RawMessage severity/icon fields.
func TestIntegration_MonitoringEnrichmentDecode(t *testing.T) {
	client := newIntegrationClient(t)
	ctx := t.Context()

	// MonitoringResource List must decode, including the *json.RawMessage
	// severity/icon fields and the added string/pointer enrichments. A non-empty
	// result is required so the decode is actually exercised, not vacuously
	// green on an empty instance.
	res, err := client.Monitoring.List(ctx, WithLimit(5))
	if err != nil {
		t.Fatalf("Monitoring.List: %v", err)
	}
	if len(res.Result) == 0 {
		t.Skip("no monitoring resources on this instance; enrichment decode not exercised")
	}
	t.Logf("decoded %d unified resources", len(res.Result))

	// MonitoringService List must decode with check_attempt as a JSON string; a
	// successful decode of a non-empty result is the live proof that the field is
	// correctly typed string (an int field would fail on the quoted value).
	svcs, err := client.MonitoringServices.List(ctx, WithLimit(5))
	if err != nil {
		t.Fatalf("MonitoringServices.List: %v", err)
	}
	if len(svcs.Result) == 0 {
		t.Skip("no monitoring services on this instance; service enrichment decode not exercised")
	}
	for _, s := range svcs.Result {
		t.Logf("service %d check_attempt=%q duration=%q", s.ID, s.CheckAttempt, s.Duration)
		break
	}

	// MonitoringHost Get (host id 1 is the seeded host on the test box) must
	// decode the enriched fields; skip if the host is absent.
	host, err := client.MonitoringHosts.Get(ctx, 1)
	if err != nil {
		if ae, ok := errors.AsType[*APIError](err); ok && ae.HTTPStatus == http.StatusNotFound {
			t.Skip("host id 1 not present; skipping host decode")
		}
		t.Fatalf("MonitoringHosts.Get(1): %v", err)
	}
	t.Logf("host %d check_attempt=%d display_name=%q", host.ID, host.CheckAttempt, host.DisplayName)
}

// --- Platform metadata and 404 classification (#85, #91, #92) ---

func TestIntegration_PlatformVersions(t *testing.T) {
	client := newIntegrationClient(t)

	v, err := client.Platform.Versions(t.Context())
	if err != nil {
		t.Fatalf("Platform.Versions: %v", err)
	}
	if v.Web.Version == "" {
		t.Error("Web.Version is empty")
	}
	t.Logf("web %s (major=%s minor=%s fix=%s), %d modules, %d widgets, AtLeast(25,10)=%v",
		v.Web.Version, v.Web.Major, v.Web.Minor, v.Web.Fix, len(v.Modules), len(v.Widgets), v.AtLeast(25, 10))
}

func TestIntegration_PlatformInstallationStatus(t *testing.T) {
	client := newIntegrationClient(t)

	st, err := client.Platform.InstallationStatus(t.Context())
	if err != nil {
		t.Fatalf("Platform.InstallationStatus: %v", err)
	}
	t.Logf("is_installed=%v has_upgrade_available=%v", st.IsInstalled, st.HasUpgradeAvailable)
}

func TestIntegration_RouteNotFound(t *testing.T) {
	client := newIntegrationClient(t)

	// PATCH /configuration/users/{id} is not a registered route on 25.10.x, so
	// it returns a routing 404 (body code 0, "No route found for ..."). This is
	// the live stand-in for a 25.10-only endpoint hit on an older Centreon.
	err := client.Users.Update(t.Context(), 1, UpdateUserRequest{})
	if err == nil {
		t.Fatal("expected a routing 404 from Users.Update, got nil")
	}
	if !IsRouteNotFound(err) {
		t.Fatalf("IsRouteNotFound(err) = false, want true; err = %v", err)
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("HTTPStatus = %d, want 404", apiErr.HTTPStatus)
	}
}

func TestIntegration_ResourceNotFound_NotRoute(t *testing.T) {
	client := newIntegrationClient(t)

	// The per-id detail GET route exists only on Centreon 25.10+. Gate on the
	// live platform version (dogfooding the new PlatformService): below 25.10 the
	// route is absent, so the resource-404 case this test targets cannot be
	// exercised. This makes the negative invariant below a hard assertion on
	// 25.10+ rather than something a stray skip could mask.
	v, err := client.Platform.Versions(t.Context())
	if err != nil {
		t.Fatalf("Platform.Versions: %v", err)
	}
	if !v.AtLeast(25, 10) {
		t.Skipf("Centreon %s has no per-id host detail route (needs 25.10+)", v.Web.Version)
	}

	// On 25.10+ the route exists, so a missing host must surface as a resource
	// 404 (body code 404, "Host not found"), which must NOT be classified as a
	// routing 404. Together with TestIntegration_RouteNotFound this proves the
	// two 404 shapes are distinguished on a live box.
	_, err = client.Hosts.Get(t.Context(), 999999)
	if err == nil {
		t.Fatal("expected a 404 from Hosts.Get for a missing host, got nil")
	}
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("HTTPStatus = %d, want 404", apiErr.HTTPStatus)
	}
	if IsRouteNotFound(err) {
		t.Errorf("resource 404 misclassified as a routing 404: %v", apiErr.Message)
	}
	t.Logf("resource 404 correctly not classified as a routing 404: %v", apiErr.Message)
}

// TestIntegration_CollectionsAllPages drains Commands.All, Connectors.All and
// ServiceCategories.All over several small pages, fails on a repeated ID, and
// compares the row count with the server's total. It checks the real wire shape
// (on 26.10 the view and its next link, on older versions the legacy meta), so
// a server change that makes the client read a non-last page as the last one
// shows up as missing rows. On Centreon 25.10.20 and 26.10.2 the service
// categories endpoint ignores page and limit and returns every row (checked
// live), so it also covers a server that serves more rows than asked. It does
// not reproduce #137: no live endpoint has been seen to serve fewer rows than
// asked.
func TestIntegration_CollectionsAllPages(t *testing.T) {
	client := newIntegrationClient(t)
	ctx := t.Context()

	type collection struct {
		name  string
		total func() (int, error)
		count func() (int, error)
	}
	collections := []collection{
		{
			name: "Commands",
			total: func() (int, error) {
				resp, err := client.Commands.List(ctx, WithLimit(1))
				if err != nil {
					return 0, err
				}
				return resp.Meta.Total, nil
			},
			count: func() (int, error) {
				ids := map[int]bool{}
				for cmd, err := range client.Commands.All(ctx, WithLimit(2)) {
					if err != nil {
						return 0, err
					}
					if ids[cmd.ID] {
						return 0, fmt.Errorf("command %d yielded twice", cmd.ID)
					}
					ids[cmd.ID] = true
				}
				return len(ids), nil
			},
		},
		{
			name: "Connectors",
			total: func() (int, error) {
				resp, err := client.Connectors.List(ctx, WithLimit(1))
				if err != nil {
					return 0, err
				}
				return resp.Meta.Total, nil
			},
			count: func() (int, error) {
				ids := map[int]bool{}
				for conn, err := range client.Connectors.All(ctx, WithLimit(2)) {
					if err != nil {
						return 0, err
					}
					if ids[conn.ID] {
						return 0, fmt.Errorf("connector %d yielded twice", conn.ID)
					}
					ids[conn.ID] = true
				}
				return len(ids), nil
			},
		},
		{
			name: "ServiceCategories",
			total: func() (int, error) {
				resp, err := client.ServiceCategories.List(ctx, WithLimit(1))
				if err != nil {
					return 0, err
				}
				return resp.Meta.Total, nil
			},
			count: func() (int, error) {
				ids := map[int]bool{}
				for cat, err := range client.ServiceCategories.All(ctx, WithLimit(2)) {
					if err != nil {
						return 0, err
					}
					if ids[cat.ID] {
						return 0, fmt.Errorf("service category %d yielded twice", cat.ID)
					}
					ids[cat.ID] = true
				}
				return len(ids), nil
			},
		},
	}
	for _, col := range collections {
		t.Run(col.name, func(t *testing.T) {
			total, err := col.total()
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if total < 3 {
				t.Skipf("total %d is too small to span pages of 2", total)
			}
			got, err := col.count()
			if err != nil {
				t.Fatalf("All: %v", err)
			}
			if got != total {
				t.Errorf("All returned %d distinct rows, want the total %d", got, total)
			}
		})
	}
}
