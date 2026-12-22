package centreon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// AuthenticationProviderService provides read and full-replace update access to
// the four authentication providers exposed as singletons under
// /administration/authentication/providers: the built-in local password policy,
// OpenID Connect, SAML, and Web-SSO.
//
// Each provider has a GET (read) and a PUT (full-object replace). An empty-body
// PUT is rejected with the provider's required-field set, so the write body is
// the whole object: a caller reads the provider, mutates it, and writes it back.
// POST and DELETE return HTTP 405; the /ldap provider and the bare providers
// root are absent (404). OpenID additionally accepts PATCH for a partial update,
// but the writable partial subset is not modeled here, so UpdateOpenID uses the
// full-replace PUT. All routes and verbs verified live against Centreon Web
// 25.10.16.
type AuthenticationProviderService struct {
	client *Client
}

const authProvidersBase = "/administration/authentication/providers"

// ---- local ----

// LocalProvider is the built-in local authentication provider
// (GET/PUT /administration/authentication/providers/local). Unlike the other
// three providers it has no is_active/is_forced flags: local is always the
// fallback. The fields below are modeled from the live 25.10.16 shape.
type LocalProvider struct {
	PasswordSecurityPolicy LocalPasswordSecurityPolicy `json:"password_security_policy"`
}

// LocalPasswordSecurityPolicy is the local provider's password policy.
//
// Attempts, BlockingDuration and DelayBeforeNewPassword are pointers, a breaking
// change from the int used through v2.6.0. Nil means the setting is switched
// off, and is sent as null. The server refuses 0 for each of them.
type LocalPasswordSecurityPolicy struct {
	PasswordMinLength   int  `json:"password_min_length"`
	HasUppercase        bool `json:"has_uppercase"`
	HasLowercase        bool `json:"has_lowercase"`
	HasNumber           bool `json:"has_number"`
	HasSpecialCharacter bool `json:"has_special_character"`
	// Attempts is the number of failed logins before the user is blocked.
	Attempts *int `json:"attempts"`
	// BlockingDuration is how long a user stays blocked, in seconds.
	BlockingDuration   *int                    `json:"blocking_duration"`
	PasswordExpiration LocalPasswordExpiration `json:"password_expiration"`
	CanReusePasswords  bool                    `json:"can_reuse_passwords"`
	// DelayBeforeNewPassword is how long a user must wait before changing the
	// password again, in seconds.
	DelayBeforeNewPassword *int `json:"delay_before_new_password"`
}

// LocalPasswordExpiration is the password-expiration sub-policy of the local
// provider.
type LocalPasswordExpiration struct {
	// ExpirationDelay is the lifetime of a password in seconds. Nil means
	// passwords do not expire, and is sent as null. It is a pointer, a breaking
	// change from the int used through v2.6.0; the server refuses 0.
	ExpirationDelay *int     `json:"expiration_delay"`
	ExcludedUsers   []string `json:"excluded_users"`
}

// GetLocal returns the local password-policy provider.
func (s *AuthenticationProviderService) GetLocal(ctx context.Context) (*LocalProvider, error) {
	var r LocalProvider
	if err := s.client.get(ctx, authProvidersBase+"/local", &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// UpdateLocal replaces the local password-policy provider (PUT, full replace).
func (s *AuthenticationProviderService) UpdateLocal(ctx context.Context, req *LocalProvider) error {
	if req == nil {
		return errors.New("centreon: nil LocalProvider")
	}
	// Normalize on a copy so the caller's struct is left unmodified.
	body := *req
	expiration := &body.PasswordSecurityPolicy.PasswordExpiration
	expiration.ExcludedUsers = nilToEmpty(expiration.ExcludedUsers)
	return s.client.put(ctx, authProvidersBase+"/local", &body)
}

// ---- mapping relations ----

// AuthenticationRoleRelation gives an access group to the users whose role claim
// has ClaimValue. It is one entry of the Relations of an OpenID or SAML roles
// mapping, a breaking change from the []json.RawMessage used there through
// v2.6.0. Priority orders the relations, lowest first.
type AuthenticationRoleRelation struct {
	ClaimValue string `json:"claim_value"`
	// AccessGroup is the access group. An update uses its ID and ignores its name.
	AccessGroup NamedRef `json:"access_group"`
	Priority    int      `json:"priority"`
}

// AuthenticationGroupRelation gives a contact group to the users whose group
// claim has GroupValue. It is one entry of the Relations of an OpenID or SAML
// groups mapping, a breaking change from the []json.RawMessage used there
// through v2.6.0.
type AuthenticationGroupRelation struct {
	GroupValue string `json:"group_value"`
	// ContactGroup is the contact group. An update uses its ID and ignores its name.
	ContactGroup NamedRef `json:"contact_group"`
}

// roleRelationBody is the PUT form of an AuthenticationRoleRelation: the server
// reads the access group from access_group_id, not from the object it returns.
type roleRelationBody struct {
	ClaimValue    string `json:"claim_value"`
	AccessGroupID int    `json:"access_group_id"`
	Priority      int    `json:"priority"`
}

// groupRelationBody is the PUT form of an AuthenticationGroupRelation.
type groupRelationBody struct {
	GroupValue     string `json:"group_value"`
	ContactGroupID int    `json:"contact_group_id"`
}

// roleRelationBodies converts relations to their PUT form. The result is never
// nil, because the API rejects a null array. A relation without an access group
// ID is an error: the server would drop it and still report success.
func roleRelationBodies(relations []AuthenticationRoleRelation) ([]roleRelationBody, error) {
	out := make([]roleRelationBody, len(relations))
	for i, r := range relations {
		if r.AccessGroup.ID <= 0 {
			return nil, fmt.Errorf("centreon: roles mapping relation %d (claim value %q) has no access group ID", i, r.ClaimValue)
		}
		out[i] = roleRelationBody{ClaimValue: r.ClaimValue, AccessGroupID: r.AccessGroup.ID, Priority: r.Priority}
	}
	return out, nil
}

// groupRelationBodies is roleRelationBodies for the groups mapping.
func groupRelationBodies(relations []AuthenticationGroupRelation) ([]groupRelationBody, error) {
	out := make([]groupRelationBody, len(relations))
	for i, r := range relations {
		if r.ContactGroup.ID <= 0 {
			return nil, fmt.Errorf("centreon: groups mapping relation %d (group value %q) has no contact group ID", i, r.GroupValue)
		}
		out[i] = groupRelationBody{GroupValue: r.GroupValue, ContactGroupID: r.ContactGroup.ID}
	}
	return out, nil
}

// ---- openid ----

// OpenIDProvider is the OpenID Connect provider
// (GET/PUT/PATCH /administration/authentication/providers/openid).
//
// ClientSecret is a credential and the GET endpoint returns it in cleartext, so
// OpenIDProvider redacts it from its String, GoString, and slog output (see
// String and LogValue). json.Marshal of an OpenIDProvider still writes the
// secret, so do not marshal one into logs. It writes the form GetOpenID reads,
// which can be stored and loaded again but is not the PUT body: UpdateOpenID
// converts the mapping relations.
//
// The nullable scalars (base_url, the endpoint URLs, login_claim, client_id,
// client_secret, the bind attributes, redirect_url) are pointers so a null on
// the wire is distinct from an empty string.
type OpenIDProvider struct {
	IsActive                   bool                           `json:"is_active"`
	IsForced                   bool                           `json:"is_forced"`
	BaseURL                    *string                        `json:"base_url"`
	AuthorizationEndpoint      *string                        `json:"authorization_endpoint"`
	TokenEndpoint              *string                        `json:"token_endpoint"`
	IntrospectionTokenEndpoint *string                        `json:"introspection_token_endpoint"`
	UserinfoEndpoint           *string                        `json:"userinfo_endpoint"`
	EndsessionEndpoint         *string                        `json:"endsession_endpoint"`
	ConnectionScopes           []string                       `json:"connection_scopes"`
	LoginClaim                 *string                        `json:"login_claim"`
	ClientID                   *string                        `json:"client_id"`
	ClientSecret               *string                        `json:"client_secret"`
	AuthenticationType         string                         `json:"authentication_type"`
	VerifyPeer                 bool                           `json:"verify_peer"`
	AutoImport                 bool                           `json:"auto_import"`
	ContactTemplate            *NamedRef                      `json:"contact_template"`
	EmailBindAttribute         *string                        `json:"email_bind_attribute"`
	FullnameBindAttribute      *string                        `json:"fullname_bind_attribute"`
	RolesMapping               OpenIDRolesMapping             `json:"roles_mapping"`
	AuthenticationConditions   OpenIDAuthenticationConditions `json:"authentication_conditions"`
	GroupsMapping              OpenIDGroupsMapping            `json:"groups_mapping"`
	RedirectURL                *string                        `json:"redirect_url"`
}

// OpenIDEndpoint selects where a mapping resolves its claim. It is shared by the
// three OpenID mappings. CustomEndpoint is a pointer because it is "" inside
// roles_mapping.endpoint but null inside authentication_conditions.endpoint and
// groups_mapping.endpoint; the pointer preserves that "" vs null distinction.
type OpenIDEndpoint struct {
	Type           string  `json:"type"`
	CustomEndpoint *string `json:"custom_endpoint"`
}

// OpenIDRolesMapping maps OpenID claims to Centreon access groups.
type OpenIDRolesMapping struct {
	IsEnabled          bool                         `json:"is_enabled"`
	ApplyOnlyFirstRole bool                         `json:"apply_only_first_role"`
	AttributePath      string                       `json:"attribute_path"`
	Endpoint           OpenIDEndpoint               `json:"endpoint"`
	Relations          []AuthenticationRoleRelation `json:"relations"`
}

// OpenIDAuthenticationConditions gates login on a claim value and client
// address. Unlike the SAML counterpart it carries an endpoint object plus the
// trusted/blacklisted client-address lists.
type OpenIDAuthenticationConditions struct {
	IsEnabled                bool           `json:"is_enabled"`
	AttributePath            string         `json:"attribute_path"`
	Endpoint                 OpenIDEndpoint `json:"endpoint"`
	AuthorizedValues         []string       `json:"authorized_values"`
	TrustedClientAddresses   []string       `json:"trusted_client_addresses"`
	BlacklistClientAddresses []string       `json:"blacklist_client_addresses"`
}

// OpenIDGroupsMapping maps OpenID claims to Centreon contact groups.
type OpenIDGroupsMapping struct {
	IsEnabled     bool                          `json:"is_enabled"`
	AttributePath string                        `json:"attribute_path"`
	Endpoint      OpenIDEndpoint                `json:"endpoint"`
	Relations     []AuthenticationGroupRelation `json:"relations"`
}

// openIDProviderBody is the PUT body: an OpenIDProvider with the relations of
// both mappings in their PUT form. The outer fields win over the embedded ones
// with the same JSON name, so a field added to OpenIDProvider is sent without a
// change here. The embedded String, GoString and LogValue keep it redacted.
type openIDProviderBody struct {
	OpenIDProvider
	RolesMapping  openIDRolesMappingBody  `json:"roles_mapping"`
	GroupsMapping openIDGroupsMappingBody `json:"groups_mapping"`
}

type openIDRolesMappingBody struct {
	OpenIDRolesMapping
	Relations []roleRelationBody `json:"relations"`
}

type openIDGroupsMappingBody struct {
	OpenIDGroupsMapping
	Relations []groupRelationBody `json:"relations"`
}

// newOpenIDProviderBody builds the PUT body from a copy of p.
func newOpenIDProviderBody(p *OpenIDProvider) (*openIDProviderBody, error) {
	roles, err := roleRelationBodies(p.RolesMapping.Relations)
	if err != nil {
		return nil, err
	}
	groups, err := groupRelationBodies(p.GroupsMapping.Relations)
	if err != nil {
		return nil, err
	}
	body := &openIDProviderBody{
		OpenIDProvider: *p,
		RolesMapping:   openIDRolesMappingBody{p.RolesMapping, roles},
		GroupsMapping:  openIDGroupsMappingBody{p.GroupsMapping, groups},
	}
	body.ConnectionScopes = nilToEmpty(body.ConnectionScopes)
	conditions := &body.AuthenticationConditions
	conditions.AuthorizedValues = nilToEmpty(conditions.AuthorizedValues)
	conditions.TrustedClientAddresses = nilToEmpty(conditions.TrustedClientAddresses)
	conditions.BlacklistClientAddresses = nilToEmpty(conditions.BlacklistClientAddresses)
	return body, nil
}

// String implements fmt.Stringer and redacts ClientSecret so that formatting an
// OpenIDProvider with "%v" or "%s" cannot leak the credential. Access the
// ClientSecret field directly when the secret is genuinely needed.
//
//nolint:gocritic // hugeParam: value receiver mirrors String so "%#v" redacts OpenIDProvider values, not only pointers.
func (p OpenIDProvider) String() string {
	return fmt.Sprintf("centreon.OpenIDProvider{IsActive:%t, BaseURL:%s, ClientID:%s, ClientSecret:%s, AuthenticationType:%q}",
		p.IsActive, quoteStrPtr(p.BaseURL), quoteStrPtr(p.ClientID),
		redactedSecret(derefStr(p.ClientSecret)), p.AuthenticationType)
}

// GoString implements fmt.GoStringer so the Go-syntax verb "%#v" redacts
// ClientSecret as well. Without it, "%#v" reflects the struct directly and
// prints the cleartext secret, bypassing String.
//
//nolint:gocritic // hugeParam: value receiver mirrors String so "%#v" redacts OpenIDProvider values, not only pointers.
func (p OpenIDProvider) GoString() string { return p.String() }

// LogValue implements slog.LogValuer so structured logging of an OpenIDProvider
// redacts ClientSecret rather than emitting it. The receiver is a value so
// logging an OpenIDProvider value (not only a pointer) still redacts.
//
//nolint:gocritic // hugeParam: the value receiver is required for slog.LogValuer to redact OpenIDProvider values.
func (p OpenIDProvider) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("is_active", p.IsActive),
		slog.String("base_url", derefStr(p.BaseURL)),
		slog.String("client_id", derefStr(p.ClientID)),
		slog.String("client_secret", redactedSecret(derefStr(p.ClientSecret))),
		slog.String("authentication_type", p.AuthenticationType),
	)
}

// GetOpenID returns the OpenID Connect provider. The returned ClientSecret is in
// cleartext; OpenIDProvider redacts it from String/slog output, but treat the
// field itself as a secret.
func (s *AuthenticationProviderService) GetOpenID(ctx context.Context) (*OpenIDProvider, error) {
	var r OpenIDProvider
	if err := s.client.get(ctx, authProvidersBase+"/openid", &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// UpdateOpenID replaces the OpenID Connect provider (PUT, full replace). The
// endpoint also accepts PATCH for a partial update, but that subset is not
// modeled here.
//
// The relations of both mappings are sent by group ID. A relation without an ID
// is an error and nothing is sent. Centreon drops a relation whose ID names no
// group and still reports success (checked live on 25.10.20), so read the
// provider back when an ID may be stale.
func (s *AuthenticationProviderService) UpdateOpenID(ctx context.Context, req *OpenIDProvider) error {
	if req == nil {
		return errors.New("centreon: nil OpenIDProvider")
	}
	body, err := newOpenIDProviderBody(req)
	if err != nil {
		return err
	}
	return s.client.put(ctx, authProvidersBase+"/openid", body)
}

// ---- saml ----

// SAMLProvider is the SAML provider
// (GET/PUT /administration/authentication/providers/saml).
//
// Certificate is a credential; SAMLProvider redacts it from its String,
// GoString, and slog output while json.Marshal still writes it. As with
// OpenIDProvider, json.Marshal writes the form GetSAML reads, not the PUT body.
// The SAML mappings have NO endpoint object (unlike OpenID) and
// authentication_conditions omits the client-address lists, so those nested
// types are distinct from their OpenID counterparts and must not be shared. The
// relations have the same shape on both providers.
type SAMLProvider struct {
	IsActive                        bool                         `json:"is_active"`
	IsForced                        bool                         `json:"is_forced"`
	EntityIDURL                     string                       `json:"entity_id_url"`
	RemoteLoginURL                  string                       `json:"remote_login_url"`
	Certificate                     string                       `json:"certificate"`
	UserIDAttribute                 string                       `json:"user_id_attribute"`
	RequestedAuthnContext           bool                         `json:"requested_authn_context"`
	RequestedAuthnContextComparison string                       `json:"requested_authn_context_comparison"`
	LogoutFrom                      bool                         `json:"logout_from"`
	LogoutFromURL                   *string                      `json:"logout_from_url"`
	AutoImport                      bool                         `json:"auto_import"`
	ContactTemplate                 *NamedRef                    `json:"contact_template"`
	EmailBindAttribute              *string                      `json:"email_bind_attribute"`
	FullnameBindAttribute           *string                      `json:"fullname_bind_attribute"`
	RolesMapping                    SAMLRolesMapping             `json:"roles_mapping"`
	AuthenticationConditions        SAMLAuthenticationConditions `json:"authentication_conditions"`
	GroupsMapping                   SAMLGroupsMapping            `json:"groups_mapping"`
}

// SAMLRolesMapping maps SAML attributes to Centreon access groups.
type SAMLRolesMapping struct {
	IsEnabled          bool                         `json:"is_enabled"`
	ApplyOnlyFirstRole bool                         `json:"apply_only_first_role"`
	AttributePath      string                       `json:"attribute_path"`
	Relations          []AuthenticationRoleRelation `json:"relations"`
}

// SAMLAuthenticationConditions gates login on a SAML attribute value. Unlike the
// OpenID counterpart it has no endpoint object and no client-address lists.
type SAMLAuthenticationConditions struct {
	IsEnabled        bool     `json:"is_enabled"`
	AttributePath    string   `json:"attribute_path"`
	AuthorizedValues []string `json:"authorized_values"`
}

// SAMLGroupsMapping maps SAML attributes to Centreon contact groups.
type SAMLGroupsMapping struct {
	IsEnabled     bool                          `json:"is_enabled"`
	AttributePath string                        `json:"attribute_path"`
	Relations     []AuthenticationGroupRelation `json:"relations"`
}

// samlProviderBody is the PUT body, built like openIDProviderBody.
type samlProviderBody struct {
	SAMLProvider
	RolesMapping  samlRolesMappingBody  `json:"roles_mapping"`
	GroupsMapping samlGroupsMappingBody `json:"groups_mapping"`
}

type samlRolesMappingBody struct {
	SAMLRolesMapping
	Relations []roleRelationBody `json:"relations"`
}

type samlGroupsMappingBody struct {
	SAMLGroupsMapping
	Relations []groupRelationBody `json:"relations"`
}

// newSAMLProviderBody builds the PUT body from a copy of p.
func newSAMLProviderBody(p *SAMLProvider) (*samlProviderBody, error) {
	roles, err := roleRelationBodies(p.RolesMapping.Relations)
	if err != nil {
		return nil, err
	}
	groups, err := groupRelationBodies(p.GroupsMapping.Relations)
	if err != nil {
		return nil, err
	}
	body := &samlProviderBody{
		SAMLProvider:  *p,
		RolesMapping:  samlRolesMappingBody{p.RolesMapping, roles},
		GroupsMapping: samlGroupsMappingBody{p.GroupsMapping, groups},
	}
	conditions := &body.AuthenticationConditions
	conditions.AuthorizedValues = nilToEmpty(conditions.AuthorizedValues)
	return body, nil
}

// String implements fmt.Stringer and redacts Certificate so that formatting a
// SAMLProvider with "%v" or "%s" cannot leak the credential.
//
//nolint:gocritic // hugeParam: value receiver mirrors String so "%#v" redacts SAMLProvider values, not only pointers.
func (p SAMLProvider) String() string {
	return fmt.Sprintf("centreon.SAMLProvider{IsActive:%t, EntityIDURL:%q, RemoteLoginURL:%q, Certificate:%s}",
		p.IsActive, p.EntityIDURL, p.RemoteLoginURL, redactedSecret(p.Certificate))
}

// GoString implements fmt.GoStringer so "%#v" redacts Certificate as well.
//
//nolint:gocritic // hugeParam: value receiver mirrors String so "%#v" redacts SAMLProvider values, not only pointers.
func (p SAMLProvider) GoString() string { return p.String() }

// LogValue implements slog.LogValuer so structured logging of a SAMLProvider
// redacts Certificate rather than emitting it.
//
//nolint:gocritic // hugeParam: the value receiver is required for slog.LogValuer to redact SAMLProvider values.
func (p SAMLProvider) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("is_active", p.IsActive),
		slog.String("entity_id_url", p.EntityIDURL),
		slog.String("remote_login_url", p.RemoteLoginURL),
		slog.String("certificate", redactedSecret(p.Certificate)),
	)
}

// GetSAML returns the SAML provider. The returned Certificate is in cleartext;
// SAMLProvider redacts it from String/slog output, but treat the field itself as
// a secret.
func (s *AuthenticationProviderService) GetSAML(ctx context.Context) (*SAMLProvider, error) {
	var r SAMLProvider
	if err := s.client.get(ctx, authProvidersBase+"/saml", &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// UpdateSAML replaces the SAML provider (PUT, full replace). Mapping relations
// are handled as in UpdateOpenID, including the ones Centreon drops.
func (s *AuthenticationProviderService) UpdateSAML(ctx context.Context, req *SAMLProvider) error {
	if req == nil {
		return errors.New("centreon: nil SAMLProvider")
	}
	body, err := newSAMLProviderBody(req)
	if err != nil {
		return err
	}
	return s.client.put(ctx, authProvidersBase+"/saml", body)
}

// ---- web-sso ----

// WebSSOProvider is the Web SSO (reverse-proxy header) provider
// (GET/PUT /administration/authentication/providers/web-sso). It carries no
// credential, so it needs no redaction methods.
type WebSSOProvider struct {
	IsActive                 bool     `json:"is_active"`
	IsForced                 bool     `json:"is_forced"`
	TrustedClientAddresses   []string `json:"trusted_client_addresses"`
	BlacklistClientAddresses []string `json:"blacklist_client_addresses"`
	LoginHeaderAttribute     string   `json:"login_header_attribute"`
	PatternMatchingLogin     *string  `json:"pattern_matching_login"`
	PatternReplaceLogin      *string  `json:"pattern_replace_login"`
}

// GetWebSSO returns the Web SSO provider.
func (s *AuthenticationProviderService) GetWebSSO(ctx context.Context) (*WebSSOProvider, error) {
	var r WebSSOProvider
	if err := s.client.get(ctx, authProvidersBase+"/web-sso", &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// UpdateWebSSO replaces the Web SSO provider (PUT, full replace).
func (s *AuthenticationProviderService) UpdateWebSSO(ctx context.Context, req *WebSSOProvider) error {
	if req == nil {
		return errors.New("centreon: nil WebSSOProvider")
	}
	// Normalize on a copy so the caller's struct is left unmodified.
	body := *req
	body.TrustedClientAddresses = nilToEmpty(body.TrustedClientAddresses)
	body.BlacklistClientAddresses = nilToEmpty(body.BlacklistClientAddresses)
	return s.client.put(ctx, authProvidersBase+"/web-sso", &body)
}
