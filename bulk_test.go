package centreon

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// serveBulk answers POST pattern with HTTP 200 and the raw response. It fails the test
// unless the request body is wantBody.
func serveBulk(t *testing.T, mux *http.ServeMux, pattern, wantBody, response string) {
	t.Helper()
	mux.HandleFunc("POST "+pattern, func(w http.ResponseWriter, r *http.Request) {
		got, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if strings.TrimSpace(string(got)) != wantBody {
			t.Errorf("request body = %s, want %s", got, wantBody)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, response)
	})
}

func TestBulkCallsRefuseBeforeSending(t *testing.T) {
	c := newNoRequestClient(t)
	ctx := t.Context()
	cases := []struct {
		name string
		call func() error
	}{
		{"Services.DeleteMany with no ids", func() error { _, err := c.Services.DeleteMany(ctx); return err }},
		{"HostGroups.DeleteMany with no ids", func() error { _, err := c.HostGroups.DeleteMany(ctx); return err }},
		{"HostGroups.Duplicate with no ids", func() error { _, err := c.HostGroups.Duplicate(ctx, nil, 1); return err }},
		{"HostGroups.Duplicate with count 0", func() error { _, err := c.HostGroups.Duplicate(ctx, []int{1}, 0); return err }},
		{"Notifications.DeleteMany with no ids", func() error { _, err := c.Notifications.DeleteMany(ctx); return err }},
		{"ResourceAccessRules.DeleteMany with no ids", func() error { _, err := c.ResourceAccessRules.DeleteMany(ctx); return err }},
		{"Services.Deploy with host 0", func() error { _, err := c.Services.Deploy(ctx, 0); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); err == nil {
				t.Error("error = nil, want an error and no request")
			}
		})
	}
}

func TestBulkCallsReturnRequestFailure(t *testing.T) {
	mux, c := newTestMux(t)
	fail := func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 0, "message": "boom"})
	}
	mux.HandleFunc("POST /centreon/api/latest/configuration/services/_delete", fail)
	mux.HandleFunc("POST /centreon/api/latest/configuration/hosts/3/services/deploy", fail)

	results, err := c.Services.DeleteMany(t.Context(), 5)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("DeleteMany error = %v, want an *APIError with HTTP 500", err)
	}
	if results != nil {
		t.Errorf("DeleteMany results = %+v, want nil", results)
	}

	services, err := c.Services.Deploy(t.Context(), 3)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusInternalServerError {
		t.Errorf("Deploy error = %v, want an *APIError with HTTP 500", err)
	}
	if services != nil {
		t.Errorf("Deploy services = %+v, want nil", services)
	}
}

func TestBulkHrefParsing(t *testing.T) {
	cases := []struct {
		name        string
		href        string
		wantPath    int
		wantService int
	}{
		{"api path", "/centreon/api/latest/configuration/hosts/groups/7", 7, 0},
		{"query does not hide the path ID", "/groups/7?x=1", 7, 0},
		{"legacy service URL", "http://h/centreon/main.php?p=60201&o=w&service_id=9", 0, 9},
		{"empty", "", 0, 0},
		{"not a URL", "%zz", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantInt(t, "idFromPath", idFromPath(tc.href), tc.wantPath)
			wantInt(t, "serviceIDFromHref", serviceIDFromHref(tc.href), tc.wantService)
		})
	}
}
