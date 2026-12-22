package centreon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"unicode/utf8"
)

const vaultConfigurationPath = "/administration/vaults/configurations"

// vaultCredentialMaxLength is the longest RoleID or SecretID the server takes,
// in characters.
const vaultCredentialMaxLength = 255

// VaultConfiguration is the HashiCorp Vault that Centreon stores its secrets in,
// as returned by VaultConfigurationService.Get. The API does not return the
// credentials.
type VaultConfiguration struct {
	Address  string `json:"address"`
	Port     int    `json:"port"`
	RootPath string `json:"root_path"`
}

// UpdateVaultConfigurationRequest is the request body for setting the vault. The
// server requires all five fields on every update, so changing one means giving
// the credentials again.
//
// RoleID and SecretID are credentials, so UpdateVaultConfigurationRequest
// redacts them from its String, GoString and slog output. json.Marshal still
// writes them; do not marshal one into logs.
type UpdateVaultConfigurationRequest struct {
	// Address is an IPv4 address or host name, without a scheme. Centreon
	// connects with HTTPS.
	Address string `json:"address"`
	Port    int    `json:"port"`
	// RootPath may hold letters, digits, "_", "+", "-" and "/", at most 50.
	RootPath string `json:"root_path"`
	// RoleID and SecretID are the vault's AppRole credentials, at most 255
	// characters each.
	RoleID   string `json:"role_id"`
	SecretID string `json:"secret_id"`
}

// String implements fmt.Stringer and redacts RoleID and SecretID, so formatting
// a request with "%v" or "%s" cannot leak them.
//
//nolint:gocritic // hugeParam: the value receiver redacts UpdateVaultConfigurationRequest values, not only pointers.
func (r UpdateVaultConfigurationRequest) String() string {
	return fmt.Sprintf("centreon.UpdateVaultConfigurationRequest{Address:%q, Port:%d, RootPath:%q, RoleID:%s, SecretID:%s}",
		r.Address, r.Port, r.RootPath, redactedSecret(r.RoleID), redactedSecret(r.SecretID))
}

// GoString implements fmt.GoStringer so "%#v" redacts the credentials as well.
//
//nolint:gocritic // hugeParam: the value receiver redacts UpdateVaultConfigurationRequest values, not only pointers.
func (r UpdateVaultConfigurationRequest) GoString() string { return r.String() }

// LogValue implements slog.LogValuer so structured logging of a request redacts
// the credentials.
//
//nolint:gocritic // hugeParam: the value receiver redacts UpdateVaultConfigurationRequest values, not only pointers.
func (r UpdateVaultConfigurationRequest) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("address", r.Address),
		slog.Int("port", r.Port),
		slog.String("root_path", r.RootPath),
		slog.String("role_id", redactedSecret(r.RoleID)),
		slog.String("secret_id", redactedSecret(r.SecretID)),
	)
}

// VaultConfigurationService manages the connection to the HashiCorp Vault that
// Centreon stores its secrets in (/administration/vaults/configurations). There
// is one configuration, so the methods take no ID. Only an administrator may use
// it; the server answers anyone else with HTTP 403 (from the 25.10.20 source).
//
// The routes exist only when the vault feature flag is on, which
// PlatformService.Features reports. Without it every request fails with an error
// that satisfies IsRouteNotFound. Checked live on Centreon 25.10.20 and 26.10.2
// with an administrator's token and a stand-in for the vault's login endpoint.
type VaultConfigurationService struct {
	client *Client
}

// Get returns the vault configuration. While none is set, the error is an
// *APIError with HTTP 404 that does not satisfy IsRouteNotFound.
func (s *VaultConfigurationService) Get(ctx context.Context) (*VaultConfiguration, error) {
	var v VaultConfiguration
	if err := s.client.get(ctx, vaultConfigurationPath, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// Update sets the vault configuration, whether or not one exists (PUT). The
// server first logs in to the vault with it. If that fails, for whatever reason,
// it answers HTTP 400 "Vault configuration is invalid" and keeps what it had.
//
// A RoleID or SecretID longer than 255 characters is an error and nothing is
// sent, because the server's error for it quotes the value.
func (s *VaultConfigurationService) Update(ctx context.Context, req *UpdateVaultConfigurationRequest) error {
	if req == nil {
		return errors.New("centreon: nil UpdateVaultConfigurationRequest")
	}
	if utf8.RuneCountInString(req.RoleID) > vaultCredentialMaxLength {
		return fmt.Errorf("centreon: vault RoleID is longer than %d characters", vaultCredentialMaxLength)
	}
	if utf8.RuneCountInString(req.SecretID) > vaultCredentialMaxLength {
		return fmt.Errorf("centreon: vault SecretID is longer than %d characters", vaultCredentialMaxLength)
	}
	return s.client.put(ctx, vaultConfigurationPath, req)
}

// Delete removes the vault configuration. While none is set, the error is that
// of Get.
func (s *VaultConfigurationService) Delete(ctx context.Context) error {
	return s.client.delete(ctx, vaultConfigurationPath)
}
