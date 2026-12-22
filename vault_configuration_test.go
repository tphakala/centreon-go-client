package centreon

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const vaultTestPath = "/centreon/api/latest/administration/vaults/configurations"

func testVaultRequest() *UpdateVaultConfigurationRequest {
	return &UpdateVaultConfigurationRequest{
		Address: "vault.example.com", Port: 8200, RootPath: "centreon",
		RoleID: "role-credential", SecretID: "secret-credential",
	}
}

func TestVaultConfigurationService(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+vaultTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"address": "vault.example.com", "port": 8200, "root_path": "centreon"})
	})
	var body map[string]any
	mux.HandleFunc("PUT "+vaultTestPath, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	deleted := false
	mux.HandleFunc("DELETE "+vaultTestPath, func(w http.ResponseWriter, _ *http.Request) {
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})

	got, err := c.Vault.Get(t.Context())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if want := (VaultConfiguration{Address: "vault.example.com", Port: 8200, RootPath: "centreon"}); *got != want {
		t.Errorf("Get = %+v, want %+v", *got, want)
	}

	if err := c.Vault.Update(t.Context(), testVaultRequest()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	// The credentials must reach the server although they are redacted in logs.
	wantBody := map[string]any{
		"address": "vault.example.com", "port": 8200.0, "root_path": "centreon",
		"role_id": "role-credential", "secret_id": "secret-credential",
	}
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("PUT body = %v, want %v", body, wantBody)
	}

	if err := c.Vault.Delete(t.Context()); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !deleted {
		t.Error("Delete sent no request")
	}
}

// TestVaultConfigurationService_NotConfigured checks that a server without a
// vault configuration is told apart from one whose feature flag is off.
func TestVaultConfigurationService_NotConfigured(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+vaultTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "Vault configuration not found"})
	})
	_, err := c.Vault.Get(t.Context())
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("Get error = %v, want an *APIError with HTTP 404", err)
	}
	if IsRouteNotFound(err) {
		t.Error("IsRouteNotFound = true for a missing configuration, want false")
	}
}

func TestUpdateVaultConfigurationRequest_RedactsCredentials(t *testing.T) {
	req := testVaultRequest()
	// The JSON handler does not fall back to String, so it also needs LogValue.
	var text, jsonPointer, jsonValue bytes.Buffer
	slog.New(slog.NewTextHandler(&text, nil)).Info("vault", "pointer", req, "value", *req)
	slog.New(slog.NewJSONHandler(&jsonPointer, nil)).Info("vault", "req", req)
	slog.New(slog.NewJSONHandler(&jsonValue, nil)).Info("vault", "req", *req)

	for name, out := range map[string]string{
		"%v pointer": fmt.Sprintf("r=%v", req), "%v value": fmt.Sprintf("r=%v", *req),
		"%+v": fmt.Sprintf("r=%+v", *req), "%#v": fmt.Sprintf("r=%#v", *req), "slog text": text.String(),
		"slog JSON pointer": jsonPointer.String(), "slog JSON value": jsonValue.String(),
	} {
		if strings.Contains(out, "credential") {
			t.Errorf("%s output leaks a credential: %s", name, out)
		}
		if !strings.Contains(out, "vault.example.com") || !strings.Contains(out, "<redacted>") {
			t.Errorf("%s output = %s, want the address and <redacted>", name, out)
		}
	}
}

// TestVaultConfigurationService_Update_RefusesLongCredential checks that a
// credential the server would refuse, and quote in its error, is not sent, and
// that the client's error does not contain it. The limit counts characters.
func TestVaultConfigurationService_Update_RefusesLongCredential(t *testing.T) {
	c := newNoRequestClient(t)
	long := strings.Repeat("x", vaultCredentialMaxLength+1)
	roleID, secretID := testVaultRequest(), testVaultRequest()
	roleID.RoleID, secretID.SecretID = long, long
	for name, req := range map[string]*UpdateVaultConfigurationRequest{"RoleID": roleID, "SecretID": secretID} {
		err := c.Vault.Update(t.Context(), req)
		if err == nil {
			t.Fatalf("Update with a long %s: error = nil, want an error", name)
		}
		if !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "xxx") {
			t.Errorf("error = %q, want one that names %s and leaves out its value", err, name)
		}
	}

	mux, c := newTestMux(t)
	mux.HandleFunc("PUT "+vaultTestPath, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	longest := testVaultRequest()
	longest.RoleID = strings.Repeat("é", vaultCredentialMaxLength)
	longest.SecretID = longest.RoleID
	if err := c.Vault.Update(t.Context(), longest); err != nil {
		t.Errorf("Update with credentials of the longest length: %v", err)
	}
}

func TestVaultConfigurationService_ReturnsServerErrors(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Vault configuration is invalid"})
	}))
	for name, err := range map[string]error{
		"Update": c.Vault.Update(t.Context(), testVaultRequest()), "Delete": c.Vault.Delete(t.Context()),
	} {
		if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusBadRequest {
			t.Errorf("%s error = %v, want an *APIError with HTTP 400", name, err)
		}
	}
}
