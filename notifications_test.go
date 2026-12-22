package centreon

import (
	"errors"
	"maps"
	"net/http"
	"reflect"
	"testing"
)

const notificationsTestPath = "/centreon/api/latest/configuration/notifications"

func TestNotificationService_List(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+notificationsTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []any{map[string]any{
				"id": 1, "is_activated": true, "name": "notif one", "user_count": 2,
				"channels": []any{"Email", "Slack"},
				"resources": []any{
					map[string]any{"type": "hostgroup", "count": 3},
					map[string]any{"type": "servicegroup", "count": 4},
				},
				"timeperiod": map[string]any{"id": 5, "name": "24x7"},
			}},
			"meta": map[string]any{"page": 1, "limit": 10, "total": 1},
		})
	})
	resp, err := c.Notifications.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []Notification{{
		ID: 1, Name: "notif one", IsActivated: true, UserCount: 2,
		Channels:   []string{"Email", "Slack"},
		Resources:  []NotificationResourceCount{{Type: "hostgroup", Count: 3}, {Type: "servicegroup", Count: 4}},
		TimePeriod: NamedRef{ID: 5, Name: "24x7"},
	}}
	if !reflect.DeepEqual(resp.Result, want) {
		t.Errorf("Result = %+v, want %+v", resp.Result, want)
	}
}

// notificationDetailJSON is a deactivated notification on a host group. The
// server also returns an empty entry for the resource type that is not used.
func notificationDetailJSON() map[string]any {
	return map[string]any{
		"id": 1, "name": "notif one", "timeperiod": map[string]any{"id": 5, "name": "24x7"}, "is_activated": false,
		"messages":      []any{map[string]any{"channel": "Email", "subject": "subj", "message": "raw", "formatted_message": "<p>raw</p>"}},
		"users":         []any{map[string]any{"id": 2, "alias": "admin"}},
		"contactgroups": []any{map[string]any{"id": 3, "name": "Guest"}},
		"resources": []any{
			map[string]any{
				"type": "hostgroup", "events": 5, "ids": []any{map[string]any{"id": 7, "name": "hg"}},
				"extra": map[string]any{"event_services": 6},
			},
			map[string]any{"type": "servicegroup", "events": 0, "ids": []any{}},
		},
	}
}

func wantNotificationDetail() *NotificationDetail {
	return &NotificationDetail{
		ID: 1, Name: "notif one", TimePeriod: NamedRef{ID: 5, Name: "24x7"},
		Messages:      []NotificationMessage{{Channel: "Email", Subject: "subj", Message: "raw", FormattedMessage: "<p>raw</p>"}},
		Users:         []NotificationUser{{ID: 2, Alias: "admin"}},
		ContactGroups: []NamedRef{{ID: 3, Name: "Guest"}},
		Resources: []NotificationResource{
			{
				Type: "hostgroup", Events: NotificationHostUp | NotificationHostUnreachable,
				IDs:   []NamedRef{{ID: 7, Name: "hg"}},
				Extra: &NotificationResourceExtra{EventServices: NotificationServiceWarning | NotificationServiceCritical},
			},
			{Type: "servicegroup", IDs: []NamedRef{}},
		},
	}
}

// TestNotificationService_GetToUpdate reads a notification and writes it back.
// The server activates a notification whose update leaves is_activated out.
func TestNotificationService_GetToUpdate(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+notificationsTestPath+"/1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, notificationDetailJSON())
	})
	var body map[string]any
	mux.HandleFunc("PUT "+notificationsTestPath+"/1", func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		w.WriteHeader(http.StatusNoContent)
	})

	got, err := c.Notifications.Get(t.Context(), 1)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if want := wantNotificationDetail(); !reflect.DeepEqual(got, want) {
		t.Errorf("Get = %+v, want %+v", got, want)
	}
	req := got.ToUpdateRequest()
	if err := c.Notifications.Update(t.Context(), 1, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	// Numbers decode as float64.
	wantBody := map[string]any{
		"name": "notif one", "timeperiod_id": 5.0, "is_activated": false,
		"messages":      []any{map[string]any{"channel": "Email", "subject": "subj", "message": "raw", "formatted_message": "<p>raw</p>"}},
		"users":         []any{2.0},
		"contactgroups": []any{3.0},
		"resources": []any{
			map[string]any{"type": "hostgroup", "events": 5.0, "ids": []any{7.0}, "extra": map[string]any{"event_services": 6.0}},
			map[string]any{"type": "servicegroup", "events": 0.0, "ids": []any{}},
		},
	}
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("PUT body = %v, want %v", body, wantBody)
	}

	active := *got
	active.IsActivated = true
	if !active.ToUpdateRequest().IsActivated {
		t.Error("ToUpdateRequest of an active notification deactivates it")
	}

	// Changing the request must not change the notification it came from.
	req.Messages[0].Subject = "changed"
	req.Resources[0].Extra.EventServices = NotificationServiceUnknown
	if want := wantNotificationDetail(); !reflect.DeepEqual(got, want) {
		t.Errorf("notification after changing the request = %+v, want %+v", got, want)
	}
}

// TestNotificationEvents pins the bit of each event.
func TestNotificationEvents(t *testing.T) {
	got := []NotificationEvents{
		NotificationHostUp, NotificationHostDown, NotificationHostUnreachable,
		NotificationServiceOK, NotificationServiceWarning, NotificationServiceCritical, NotificationServiceUnknown,
	}
	if want := []NotificationEvents{1, 2, 4, 1, 2, 4, 8}; !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

// TestNotificationService_WriteBodies checks the bodies of requests with fields
// left out: a nil list is sent as an empty array, which the API requires, and
// the caller's request keeps the nil.
func TestNotificationService_WriteBodies(t *testing.T) {
	emptyLists := func(extra map[string]any) map[string]any {
		body := map[string]any{
			"name": "n", "timeperiod_id": 1.0, "users": []any{}, "contactgroups": []any{}, "messages": []any{},
			"resources": []any{map[string]any{"type": "hostgroup", "events": 0.0, "ids": []any{}}},
		}
		maps.Copy(body, extra)
		return body
	}
	resources := []NotificationResourceRequest{{Type: "hostgroup"}}
	create := func(isActivated *bool) func(*testing.T, *Client) error {
		return func(t *testing.T, c *Client) error {
			t.Helper()
			req := &CreateNotificationRequest{Name: "n", TimePeriodID: 1, IsActivated: isActivated, Resources: resources}
			id, err := c.Notifications.Create(t.Context(), req)
			wantInt(t, "id", id, 4)
			if req.Users != nil || req.ContactGroups != nil || req.Messages != nil {
				t.Errorf("Create changed the request to %+v", req)
			}
			return err
		}
	}
	tests := []struct {
		name string
		call func(*testing.T, *Client) error
		want map[string]any
	}{
		{"create", create(nil), emptyLists(nil)},
		{"create deactivated", create(new(false)), emptyLists(map[string]any{"is_activated": false})},
		{"update", func(t *testing.T, c *Client) error {
			t.Helper()
			req := &UpdateNotificationRequest{Name: "n", TimePeriodID: 1, Resources: resources}
			err := c.Notifications.Update(t.Context(), 4, req)
			if req.Users != nil || req.ContactGroups != nil || req.Messages != nil {
				t.Errorf("Update changed the request to %+v", req)
			}
			return err
		}, emptyLists(map[string]any{"is_activated": false})},
		{"patch nothing", func(t *testing.T, c *Client) error {
			t.Helper()
			return c.Notifications.Patch(t.Context(), 4, PatchNotificationRequest{})
		}, map[string]any{}},
		{"patch", func(t *testing.T, c *Client) error {
			t.Helper()
			return c.Notifications.Patch(t.Context(), 4, PatchNotificationRequest{IsActivated: new(false)})
		}, map[string]any{"is_activated": false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			var body map[string]any
			mux.HandleFunc("POST "+notificationsTestPath, func(w http.ResponseWriter, r *http.Request) {
				body = decodeBody(t, r)
				writeJSON(w, http.StatusCreated, map[string]any{"id": 4, "name": "n"})
			})
			write := func(w http.ResponseWriter, r *http.Request) {
				body = decodeBody(t, r)
				w.WriteHeader(http.StatusNoContent)
			}
			mux.HandleFunc("PUT "+notificationsTestPath+"/4", write)
			mux.HandleFunc("PATCH "+notificationsTestPath+"/4", write)
			if err := tt.call(t, c); err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			if !reflect.DeepEqual(body, tt.want) {
				t.Errorf("body = %v, want %v", body, tt.want)
			}
			if resources[0].IDs != nil {
				t.Error("the call changed the caller's resources")
			}
		})
	}
}

func TestNotificationService_AllAndDelete(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+notificationsTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"result": []any{map[string]any{"id": 1}, map[string]any{"id": 2}},
			"meta":   map[string]any{"page": 1, "limit": 100, "total": 2},
		})
	})
	var deleted []string
	mux.HandleFunc("DELETE "+notificationsTestPath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		deleted = append(deleted, r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	for n, err := range c.Notifications.All(t.Context()) {
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		if err := c.Notifications.Delete(t.Context(), n.ID); err != nil {
			t.Fatalf("Delete(%d): %v", n.ID, err)
		}
	}
	wantStrSlice(t, "deleted", deleted, []string{"1", "2"})
}

func TestNotificationService_DeleteMany(t *testing.T) {
	mux, c := newTestMux(t)
	serveBulk(t, mux, notificationsTestPath+"/_delete", `{"ids":[3,9999]}`, `{"results":[
		{"href":"/centreon/api/latest/configuration/notifications/3","status":204,"message":null},
		{"href":"/centreon/api/latest/configuration/notifications/9999","status":404,"message":"Notification not found"}]}`)

	results, err := c.Notifications.DeleteMany(t.Context(), 3, 9999)
	want := []BulkResult{
		{ID: 3, Href: notificationsTestPath + "/3", Status: 204},
		{ID: 9999, Href: notificationsTestPath + "/9999", Status: 404, Message: "Notification not found"},
	}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("results = %+v, want %+v", results, want)
	}
	if bulkErr, ok := errors.AsType[*BulkError](err); !ok || len(bulkErr.Failed) != 1 {
		t.Errorf("error = %v, want a *BulkError with the missing notification", err)
	}
}

// TestNotificationService_FlagOff checks that the calls report the missing route
// of a server whose notification feature flag is off.
func TestNotificationService_FlagOff(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 0, "message": `No route found for "` + r.Method + ` ` + r.URL.Path + `"`})
	}))
	calls := map[string]func() error{
		"Get":    func() error { _, err := c.Notifications.Get(t.Context(), 1); return err },
		"Create": func() error { _, err := c.Notifications.Create(t.Context(), &CreateNotificationRequest{}); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); !IsRouteNotFound(err) {
				t.Errorf("error = %v, want one that satisfies IsRouteNotFound", err)
			}
		})
	}
}
