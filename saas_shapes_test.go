package centreon

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// cloudDefaults holds a decodable value for each key a Centreon Cloud presenter
// can emit, so the fixtures below can be written as the exact key list of the
// presenter they mirror.
var cloudDefaults = map[string]any{
	"id": 1, "name": "n", "alias": "a", "address": "10.0.0.1",
	"host_id": 10, "monitoring_server_id": 1, "service_template_id": 5,
	"check_timeperiod_id": 2, "max_check_attempts": 3,
	"normal_check_interval": 5, "retry_check_interval": 1,
	"note": "note", "note_url": "http://note", "action_url": "http://action",
	"geo_coords": "1,2", "icon_id": 4, "severity_id": 6,
	"check_command_id": 7, "check_command_args": []string{"!a"},
	"freshness_checked": 1, "freshness_threshold": 60,
	"event_handler_enabled": 1, "event_handler_command_id": 8,
	"event_handler_command_args": []string{"!b"},
	"snmp_version":               "2c", "snmp_community": "public",
	"timezone_id": 9, "is_locked": false, "is_activated": true,
	"host_templates": []int{87, 88},
	"categories":     []map[string]any{}, "groups": []map[string]any{},
	"templates": []map[string]any{}, "macros": []map[string]any{},
	"host":              []map[string]any{{"id": 10246, "name": "h1"}},
	"service_template":  map[string]any{"id": 5, "name": "tpl"},
	"check_timeperiod":  map[string]any{"id": 2, "name": "24x7"},
	"severity":          map[string]any{"id": 6, "name": "sev"},
	"monitoring_server": map[string]any{"id": 1, "name": "Central"},
}

// cloudFixture builds a response object holding exactly the given keys.
func cloudFixture(t *testing.T, keys string) map[string]any {
	t.Helper()
	obj := make(map[string]any)
	for k := range strings.FieldsSeq(keys) {
		v, ok := cloudDefaults[k]
		if !ok {
			t.Fatalf("no default for fixture key %q", k)
		}
		obj[k] = v
	}
	return obj
}

// checkAbsentKeysNil requires every exported field of the struct v points at
// whose JSON key is neither in present nor in skip to be a pointer or a slice
// holding nil: a key the server did not send must never decode to a made-up
// zero value such as 0 ("No") or false.
func checkAbsentKeysNil(t *testing.T, v any, present map[string]any, skip ...string) {
	t.Helper()
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	for sf, fv := range rv.Fields() {
		if !sf.IsExported() {
			continue
		}
		key, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if key == "" || key == "-" {
			continue
		}
		if _, ok := present[key]; ok {
			continue
		}
		if slices.Contains(skip, key) {
			continue
		}
		switch fv.Kind() {
		case reflect.Pointer, reflect.Slice:
			if !fv.IsNil() {
				t.Errorf("%s.%s (key %q not sent) = %v, want nil", rv.Type().Name(), sf.Name, key, fv.Interface())
			}
		default:
			t.Errorf("%s.%s (key %q not sent) is a plain %s that decodes to a made-up zero value, want a pointer or slice", rv.Type().Name(), sf.Name, key, fv.Kind())
		}
	}
}

// cloudShapeCase is one Cloud presenter fixture: the route it is served on,
// the top-level keys the presenter sends, and the public call that decodes it.
type cloudShapeCase struct {
	name  string
	path  string
	list  bool
	keys  string
	skip  []string
	fetch func(context.Context, *Client) (any, error)
	check func(*testing.T, any)
}

// cloudShapeCases returns one case per Cloud presenter fixture.
func cloudShapeCases() []cloudShapeCase {
	strs := []string{"comment", "icon_alternative"}
	return []cloudShapeCase{
		{
			name: "ServiceDetail",
			path: "/configuration/services/1",
			keys: "id name host_id service_template_id check_timeperiod_id max_check_attempts normal_check_interval retry_check_interval note note_url action_url geo_coords icon_id severity_id check_command_id check_command_args freshness_checked freshness_threshold event_handler_enabled event_handler_command_id categories groups macros",
			skip: strs,
			fetch: func(ctx context.Context, c *Client) (any, error) {
				return c.Services.Get(ctx, 1)
			},
			check: func(t *testing.T, v any) {
				t.Helper()
				d, ok := v.(*ServiceDetail)
				if !ok {
					t.Fatalf("got %T, want *ServiceDetail", v)
				}
				if d.IsActivated != nil {
					t.Errorf("IsActivated = %v, want nil when the server does not send is_activated", *d.IsActivated)
				}
			},
		},
		{
			name: "Service",
			path: "/configuration/services",
			list: true,
			keys: "id name host service_template check_timeperiod severity categories groups normal_check_interval retry_check_interval is_activated",
			skip: []string{"hosts"},
			fetch: func(ctx context.Context, c *Client) (any, error) {
				resp, err := c.Services.List(ctx)
				if err != nil {
					return nil, err
				}
				return &resp.Result[0], nil
			},
			check: func(t *testing.T, v any) {
				t.Helper()
				svc, ok := v.(*Service)
				if !ok {
					t.Fatalf("got %T, want *Service", v)
				}
				hosts := svc.Hosts
				if len(hosts) != 1 || hosts[0].ID != 10246 || hosts[0].Name != "h1" {
					t.Errorf("Hosts = %+v, want the one host sent under the host key", hosts)
				}
			},
		},
		{
			name: "HostDetail",
			path: "/configuration/hosts/1",
			keys: "id monitoring_server_id name address snmp_version snmp_community geo_coords icon_id alias max_check_attempts normal_check_interval retry_check_interval note_url note action_url timezone_id severity_id check_timeperiod_id freshness_checked freshness_threshold event_handler_enabled event_handler_command_args check_command_id check_command_args categories groups templates macros is_activated",
			skip: strs,
			fetch: func(ctx context.Context, c *Client) (any, error) {
				return c.Hosts.Get(ctx, 1)
			},
		},
		{
			name: "Host",
			path: "/configuration/hosts",
			list: true,
			keys: "id name alias address monitoring_server templates normal_check_interval retry_check_interval check_timeperiod severity categories groups is_activated",
			fetch: func(ctx context.Context, c *Client) (any, error) {
				resp, err := c.Hosts.List(ctx)
				if err != nil {
					return nil, err
				}
				return &resp.Result[0], nil
			},
		},
		{
			name: "HostTemplateDetail",
			path: "/configuration/hosts/templates/1",
			keys: "id name alias snmp_version snmp_community timezone_id severity_id check_command_id check_command_args check_timeperiod_id max_check_attempts normal_check_interval retry_check_interval note_url note action_url icon_id is_locked categories templates freshness_checked freshness_threshold event_handler_enabled event_handler_command_id macros",
			skip: strs,
			fetch: func(ctx context.Context, c *Client) (any, error) {
				return c.HostTemplates.Get(ctx, 1)
			},
		},
		{
			name: "HostTemplate",
			path: "/configuration/hosts/templates",
			list: true,
			keys: "id name alias snmp_version max_check_attempts normal_check_interval retry_check_interval timezone_id severity_id check_timeperiod_id note_url note action_url icon_id freshness_checked freshness_threshold is_locked",
			skip: append([]string{"snmp_community"}, strs...),
			fetch: func(ctx context.Context, c *Client) (any, error) {
				resp, err := c.HostTemplates.List(ctx)
				if err != nil {
					return nil, err
				}
				return &resp.Result[0], nil
			},
		},
		{
			name: "ServiceTemplateDetail",
			path: "/configuration/services/templates/1",
			keys: "id name alias service_template_id check_timeperiod_id check_command_id check_command_args max_check_attempts normal_check_interval retry_check_interval note note_url action_url icon_id severity_id freshness_checked freshness_threshold host_templates is_locked categories macros groups",
			skip: strs,
			fetch: func(ctx context.Context, c *Client) (any, error) {
				return c.ServiceTemplates.Get(ctx, 1)
			},
		},
		{
			name: "ServiceTemplate",
			path: "/configuration/services/templates",
			list: true,
			keys: "id name alias service_template_id check_timeperiod_id max_check_attempts normal_check_interval retry_check_interval icon_id note note_url action_url severity_id freshness_checked freshness_threshold host_templates is_locked",
			skip: strs,
			fetch: func(ctx context.Context, c *Client) (any, error) {
				resp, err := c.ServiceTemplates.List(ctx)
				if err != nil {
					return nil, err
				}
				return &resp.Result[0], nil
			},
		},
	}
}

// TestCloudResponses_OmittedTogglesDecodeNil pins that the fields the Centreon
// Cloud presenters leave out decode to nil, not to a value that reads as "No"
// or false. Each fixture carries exactly the top-level keys of the matching
// Cloud presenter (centreon/centreon develop at 481128429fca):
// GetServiceSaasPresenter, FindServicesSaasPresenter, GetHostSaasPresenter,
// FindHostsSaasPresenter, GetHostTemplateSaasPresenter,
// FindHostTemplatesSaasPresenter, GetServiceTemplateSaasPresenter and
// FindServiceTemplatesSaasPresenter.
//
// comment and icon_alternative are exempt (plain strings that read "" when not
// sent, which is also what an empty value reads on-premises), and so is
// snmp_community on HostTemplate, which no presenter sends.
func TestCloudResponses_OmittedTogglesDecodeNil(t *testing.T) {
	for _, tt := range cloudShapeCases() {
		t.Run(tt.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			obj := cloudFixture(t, tt.keys)
			mux.HandleFunc("GET /centreon/api/latest"+tt.path, func(w http.ResponseWriter, r *http.Request) {
				if tt.list {
					writeJSON(w, http.StatusOK, map[string]any{
						"result": []map[string]any{obj},
						"meta":   map[string]any{"page": 1, "limit": 10, "total": 1},
					})
					return
				}
				writeJSON(w, http.StatusOK, obj)
			})

			got, err := tt.fetch(t.Context(), c)
			if err != nil {
				t.Fatalf("fetch: %v", err)
			}
			checkAbsentKeysNil(t, got, obj, tt.skip...)
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
