package centreon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strings"
)

// Macro represents a custom macro in a create or update request for a host,
// service, host template or service template.
//
// Marshaling always emits all four keys (name, value, is_password,
// description), because Centreon's request schemas require them: an empty Value
// or Description is sent as "", not omitted. When KeepStoredPassword is set,
// value is emitted as null instead, which tells Centreon to keep the password
// already stored for the macro with this name. That is valid only together with
// IsPassword and an empty Value; any other combination makes marshaling fail.
type Macro struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	IsPassword  bool   `json:"is_password"`
	Description string `json:"description"`

	// KeepStoredPassword sends "value": null so Centreon keeps the stored
	// password of the macro with this name. Use it for password macros that are
	// read back with a nil Value (see HostMacro.ToMacro); a password macro with
	// a new secret sets Value instead. A create request has no stored macro to
	// keep: Centreon then uses the password inherited under this name, or an
	// empty one (HostMacroFactory.php:50-56 in Centreon's
	// src/Core/HostTemplate/Application/UseCase/AddHostTemplate, commit
	// a7025e41, tag 25.10-latest; the AddHost, AddService and
	// AddServiceTemplate factories do the same).
	KeepStoredPassword bool `json:"-"`
}

// MarshalJSON emits name, value, is_password and description, with value null
// when KeepStoredPassword is set. It returns an error when KeepStoredPassword is
// combined with IsPassword false or a non-empty Value, so a misuse fails loudly
// instead of silently sending an empty value or dropping the given one.
func (m Macro) MarshalJSON() ([]byte, error) {
	var value *string
	if m.KeepStoredPassword {
		if !m.IsPassword || m.Value != "" {
			return nil, fmt.Errorf("centreon: macro %q: KeepStoredPassword requires IsPassword true and an empty Value", m.Name)
		}
	} else {
		value = &m.Value
	}
	return json.Marshal(struct {
		Name        string  `json:"name"`
		Value       *string `json:"value"`
		IsPassword  bool    `json:"is_password"`
		Description string  `json:"description"`
	}{m.Name, value, m.IsPassword, m.Description})
}

// HostMacro is a custom macro as returned by HostService.Get
// (GET /configuration/hosts/{id}) on Centreon 25.10+. Value is nil when
// IsPassword is true because the API masks password values on read.
type HostMacro struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Value       *string `json:"value"`
	IsPassword  bool    `json:"is_password"`
	Description string  `json:"description,omitzero"`
}

// ToMacro converts a macro read from the API into a request Macro for a
// read-modify-write update. A password macro (whose Value is nil because the
// API masks it) becomes a Macro with KeepStoredPassword set, so resending it
// does not overwrite the stored secret. Any other macro copies its Value, using
// "" when it is nil.
func (m HostMacro) ToMacro() Macro {
	return toMacro(m.Name, m.Value, m.IsPassword, m.Description)
}

// toMacro is the shared body of HostMacro.ToMacro and ServiceMacro.ToMacro.
func toMacro(name string, value *string, isPassword bool, description string) Macro {
	out := Macro{Name: name, IsPassword: isPassword, Description: description}
	switch {
	case value != nil:
		out.Value = *value
	case isPassword:
		out.KeepStoredPassword = true
	}
	return out
}

// NamedRef is a lightweight reference to a named Centreon resource.
// The Centreon API uses {"id": N, "name": "..."} objects for relationships
// such as templates, categories, groups, and monitoring servers.
type NamedRef struct {
	ID   int    `json:"id"`
	Name string `json:"name,omitzero"`
}

// Host represents a Centreon host configuration resource.
type Host struct {
	ID                  int        `json:"id"`
	MonitoringServer    NamedRef   `json:"monitoring_server"`
	Name                string     `json:"name"`
	Address             string     `json:"address"`
	Alias               string     `json:"alias,omitzero"`
	NormalCheckInterval *int       `json:"normal_check_interval"`
	RetryCheckInterval  *int       `json:"retry_check_interval"`
	CheckTimeperiod     *NamedRef  `json:"check_timeperiod"`
	NotifTimeperiod     *NamedRef  `json:"notification_timeperiod"`
	Severity            *NamedRef  `json:"severity"`
	Templates           []NamedRef `json:"templates,omitzero"`
	Categories          []NamedRef `json:"categories,omitzero"`
	Groups              []NamedRef `json:"groups,omitzero"`
	IsActivated         bool       `json:"is_activated"`
}

// HostDetail is the full host configuration returned by HostService.Get
// (GET /configuration/hosts/{id}), including custom macros.
//
// This endpoint requires Centreon 25.10 or later; earlier versions have no
// GET route for a single host and return an *APIError with HTTP status 404
// (use GetByID for a version-independent, macro-free lookup). Unlike Host
// (the list shape), references other than categories, groups and templates
// are raw IDs. Per the Centreon 25.10 API, Macros lists only macros defined
// directly on the host; macros inherited from parent templates or commands
// are not returned.
//
// On Centreon Cloud the read returns a reduced field set
// (GetHostSaasPresenter.php against GetHostOnPremPresenter.php,
// centreon/centreon develop at 481128429fca). The toggles and flags that only
// an on-premises server sends are pointers (ActiveCheckEnabled,
// PassiveCheckEnabled, NotificationEnabled, FlapDetectionEnabled,
// AddInheritedContact and AddInheritedContactGroup) and read nil when the
// server did not send them. For the integer toggles 0 means no, 1 yes and 2 the
// inherited default. Comment and IconAlternative read "" (an empty value from
// an on-premises server also reads "").
type HostDetail struct {
	ID                 int    `json:"id"`
	MonitoringServerID int    `json:"monitoring_server_id"`
	Name               string `json:"name"`
	Address            string `json:"address"`
	Alias              string `json:"alias,omitzero"`

	SNMPVersion   string `json:"snmp_version,omitzero"`
	SNMPCommunity string `json:"snmp_community,omitzero"`

	GeoCoords  string `json:"geo_coords,omitzero"`
	TimezoneID *int   `json:"timezone_id"`
	SeverityID *int   `json:"severity_id"`

	CheckCommandID      *int     `json:"check_command_id"`
	CheckCommandArgs    []string `json:"check_command_args,omitzero"`
	CheckTimeperiodID   *int     `json:"check_timeperiod_id"`
	MaxCheckAttempts    *int     `json:"max_check_attempts"`
	NormalCheckInterval *int     `json:"normal_check_interval"`
	RetryCheckInterval  *int     `json:"retry_check_interval"`
	ActiveCheckEnabled  *int     `json:"active_check_enabled"`
	PassiveCheckEnabled *int     `json:"passive_check_enabled"`

	NotificationEnabled       *int  `json:"notification_enabled"`
	NotificationOptions       *int  `json:"notification_options"`
	NotificationInterval      *int  `json:"notification_interval"`
	NotificationTimeperiodID  *int  `json:"notification_timeperiod_id"`
	AddInheritedContactGroup  *bool `json:"add_inherited_contact_group"`
	AddInheritedContact       *bool `json:"add_inherited_contact"`
	FirstNotificationDelay    *int  `json:"first_notification_delay"`
	RecoveryNotificationDelay *int  `json:"recovery_notification_delay"`
	AcknowledgementTimeout    *int  `json:"acknowledgement_timeout"`

	FreshnessChecked   int  `json:"freshness_checked"`
	FreshnessThreshold *int `json:"freshness_threshold"`

	FlapDetectionEnabled *int `json:"flap_detection_enabled"`
	LowFlapThreshold     *int `json:"low_flap_threshold"`
	HighFlapThreshold    *int `json:"high_flap_threshold"`

	EventHandlerEnabled     int      `json:"event_handler_enabled"`
	EventHandlerCommandID   *int     `json:"event_handler_command_id"`
	EventHandlerCommandArgs []string `json:"event_handler_command_args,omitzero"`

	NoteURL         string `json:"note_url,omitzero"`
	Note            string `json:"note,omitzero"`
	ActionURL       string `json:"action_url,omitzero"`
	IconID          *int   `json:"icon_id"`
	IconAlternative string `json:"icon_alternative,omitzero"`
	Comment         string `json:"comment,omitzero"`
	IsActivated     bool   `json:"is_activated"`

	Categories []NamedRef  `json:"categories,omitzero"`
	Groups     []NamedRef  `json:"groups,omitzero"`
	Templates  []NamedRef  `json:"templates,omitzero"`
	Macros     []HostMacro `json:"macros,omitzero"`
}

// CreateHostRequest is the request body for creating a host.
type CreateHostRequest struct {
	// Required
	MonitoringServerID int    `json:"monitoring_server_id"`
	Name               string `json:"name"`
	Address            string `json:"address"`

	// Optional basic
	Alias       string `json:"alias,omitzero"`
	Comment     string `json:"comment,omitzero"`
	GeoCoords   string `json:"geo_coords,omitzero"`
	IsActivated *bool  `json:"is_activated,omitempty"`

	// Monitoring config
	CheckCommandID      int      `json:"check_command_id,omitzero"`
	CheckCommandArgs    []string `json:"check_command_args,omitzero"`
	CheckTimeperiodID   int      `json:"check_timeperiod_id,omitzero"`
	MaxCheckAttempts    int      `json:"max_check_attempts,omitzero"`
	NormalCheckInterval int      `json:"normal_check_interval,omitzero"`
	RetryCheckInterval  int      `json:"retry_check_interval,omitzero"`

	// SNMP
	SNMPCommunity string `json:"snmp_community,omitzero"`
	SNMPVersion   string `json:"snmp_version,omitzero"`

	// Check toggles (0=Disabled, 1=Enabled, 2=Inherit)
	ActiveCheckEnabled  int `json:"active_check_enabled,omitzero"`
	PassiveCheckEnabled int `json:"passive_check_enabled,omitzero"`

	// Freshness
	FreshnessChecked   int `json:"freshness_checked,omitzero"`
	FreshnessThreshold int `json:"freshness_threshold,omitzero"`

	// Flap detection
	FlapDetectionEnabled int `json:"flap_detection_enabled,omitzero"`
	LowFlapThreshold     int `json:"low_flap_threshold,omitzero"`
	HighFlapThreshold    int `json:"high_flap_threshold,omitzero"`

	// Event handler
	EventHandlerEnabled     int    `json:"event_handler_enabled,omitzero"`
	EventHandlerCommandID   int    `json:"event_handler_command_id,omitzero"`
	EventHandlerCommandArgs string `json:"event_handler_command_args,omitzero"`

	// Notifications
	NotificationEnabled       int `json:"notification_enabled,omitzero"`
	NotificationOptions       int `json:"notification_options,omitzero"`
	NotificationInterval      int `json:"notification_interval,omitzero"`
	NotificationTimeperiodID  int `json:"notification_timeperiod_id,omitzero"`
	FirstNotificationDelay    int `json:"first_notification_delay,omitzero"`
	RecoveryNotificationDelay int `json:"recovery_notification_delay,omitzero"`
	AcknowledgementTimeout    int `json:"acknowledgement_timeout,omitzero"`

	// References
	TimezoneID int `json:"timezone_id,omitzero"`
	SeverityID int `json:"severity_id,omitzero"`
	IconID     int `json:"icon_id,omitzero"`

	// Descriptive
	Note            string `json:"note,omitzero"`
	NoteURL         string `json:"note_url,omitzero"`
	ActionURL       string `json:"action_url,omitzero"`
	IconAlternative string `json:"icon_alternative,omitzero"`

	// Relationships
	Templates  []int   `json:"templates,omitzero"`
	Groups     []int   `json:"groups,omitzero"`
	Categories []int   `json:"categories,omitzero"`
	Macros     []Macro `json:"macros,omitzero"`
}

// UpdateHostRequest is the request body for updating a host (PATCH).
type UpdateHostRequest struct {
	Name                      *string   `json:"name,omitempty"`
	Alias                     *string   `json:"alias,omitempty"`
	Address                   *string   `json:"address,omitempty"`
	Comment                   *string   `json:"comment,omitempty"`
	GeoCoords                 *string   `json:"geo_coords,omitempty"`
	IsActivated               *bool     `json:"is_activated,omitempty"`
	CheckCommandID            *int      `json:"check_command_id,omitempty"`
	CheckCommandArgs          *[]string `json:"check_command_args,omitempty"`
	CheckTimeperiodID         *int      `json:"check_timeperiod_id,omitempty"`
	MaxCheckAttempts          *int      `json:"max_check_attempts,omitempty"`
	NormalCheckInterval       *int      `json:"normal_check_interval,omitempty"`
	RetryCheckInterval        *int      `json:"retry_check_interval,omitempty"`
	ActiveCheckEnabled        *int      `json:"active_check_enabled,omitempty"`
	PassiveCheckEnabled       *int      `json:"passive_check_enabled,omitempty"`
	FreshnessChecked          *int      `json:"freshness_checked,omitempty"`
	FreshnessThreshold        *int      `json:"freshness_threshold,omitempty"`
	FlapDetectionEnabled      *int      `json:"flap_detection_enabled,omitempty"`
	LowFlapThreshold          *int      `json:"low_flap_threshold,omitempty"`
	HighFlapThreshold         *int      `json:"high_flap_threshold,omitempty"`
	EventHandlerEnabled       *int      `json:"event_handler_enabled,omitempty"`
	EventHandlerCommandID     *int      `json:"event_handler_command_id,omitempty"`
	SNMPCommunity             *string   `json:"snmp_community,omitempty"`
	SNMPVersion               *string   `json:"snmp_version,omitempty"`
	NotificationEnabled       *int      `json:"notification_enabled,omitempty"`
	NotificationOptions       *int      `json:"notification_options,omitempty"`
	NotificationInterval      *int      `json:"notification_interval,omitempty"`
	NotificationTimeperiodID  *int      `json:"notification_timeperiod_id,omitempty"`
	FirstNotificationDelay    *int      `json:"first_notification_delay,omitempty"`
	RecoveryNotificationDelay *int      `json:"recovery_notification_delay,omitempty"`
	AcknowledgementTimeout    *int      `json:"acknowledgement_timeout,omitempty"`
	TimezoneID                *int      `json:"timezone_id,omitempty"`
	SeverityID                *int      `json:"severity_id,omitempty"`
	IconID                    *int      `json:"icon_id,omitempty"`
	Note                      *string   `json:"note,omitempty"`
	NoteURL                   *string   `json:"note_url,omitempty"`
	ActionURL                 *string   `json:"action_url,omitempty"`
	IconAlternative           *string   `json:"icon_alternative,omitempty"`
	Templates                 *[]int    `json:"templates,omitempty"`
	Groups                    *[]int    `json:"groups,omitempty"`
	Categories                *[]int    `json:"categories,omitempty"`
	// Macros replaces the full set of macros defined directly on the host:
	// a direct macro missing from the list is deleted
	// (MacroDifference.php:100-106 in Centreon's src/Core/Macro/Domain/Model,
	// develop branch at 9165df98).
	// Centreon also drops a sent macro whose name, value and password flag equal
	// the inherited one, and a non-password macro with an empty value that the
	// check command defines (same file, :130 and :143, :189-199). Send password
	// macros you are not changing with KeepStoredPassword (see
	// HostMacro.ToMacro). Leave Macros nil to keep the current macros untouched.
	// The update carries no version check, so a macro another writer adds,
	// changes or deletes between your Get and this update is undone.
	Macros *[]Macro `json:"macros,omitempty"`
}

// EffectiveMacro is one macro in the effective set of a host or a service, as
// returned by HostService.ResolveMacros and ServiceService.ResolveMacros.
type EffectiveMacro struct {
	Name string `json:"name"`
	// Value is nil for a password macro, because the API masks password values
	// on read.
	Value       *string `json:"value"`
	IsPassword  bool    `json:"is_password"`
	Description string  `json:"description,omitzero"`
	// Inherited is false for a macro defined directly on the host or service.
	Inherited bool `json:"inherited"`
	// Source is the host or service itself when Inherited is false, else the
	// template that owns the winning definition.
	Source NamedRef `json:"source"`
}

// ErrTemplateChainTooDeep is returned by HostService.ResolveMacros and
// ServiceService.ResolveMacros when a template chain is deeper than the
// resolver's limit of 32 levels.
var ErrTemplateChainTooDeep = errors.New("centreon: template chain exceeds the maximum depth")

// maxTemplateDepth is the deepest template level ResolveMacros follows. The
// templates of the host or service itself are level 1.
const maxTemplateDepth = 32

// HostService provides host configuration operations.
type HostService struct {
	client *Client
}

// List returns a paginated list of hosts.
func (s *HostService) List(ctx context.Context, opts ...ListOption) (*ListResponse[Host], error) {
	var resp ListResponse[Host]
	err := s.client.list(ctx, "/configuration/hosts", opts, &resp)
	return &resp, err
}

// All returns an iterator over all hosts.
func (s *HostService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*Host, error] {
	return all(ctx, s.List, opts)
}

// GetByID returns the host with the given ID using a filtered list lookup.
// Returns *NotFoundError if not found.
func (s *HostService) GetByID(ctx context.Context, id int) (*Host, error) {
	return getByID(ctx, s.List, "host", id)
}

// Get returns the full configuration of the host with the given ID via a
// direct GET request, including custom macros defined directly on the host
// (template- and command-inherited macros are not included).
//
// This requires Centreon 25.10 or later; earlier versions return an *APIError
// with HTTP status 404. For a version-independent lookup of the list
// representation (without macros), use GetByID.
func (s *HostService) Get(ctx context.Context, id int) (*HostDetail, error) {
	var h HostDetail
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/hosts/%d", id), &h); err != nil {
		return nil, err
	}
	return &h, nil
}

// Create creates a new host and returns its ID.
func (s *HostService) Create(ctx context.Context, req *CreateHostRequest) (int, error) {
	if req == nil {
		return 0, errors.New("centreon: nil CreateHostRequest")
	}
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, "/configuration/hosts", req, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update updates an existing host using PATCH.
// A slice field set to a pointer to a nil slice is sent as an empty array,
// because Centreon rejects null for these fields with HTTP 400; it clears the
// field like a pointer to an empty slice. The caller's request is not modified.
func (s *HostService) Update(ctx context.Context, id int, req *UpdateHostRequest) error {
	if req == nil {
		return errors.New("centreon: nil UpdateHostRequest")
	}
	body := *req
	body.CheckCommandArgs = ptrNilToEmpty(body.CheckCommandArgs)
	body.Templates = ptrNilToEmpty(body.Templates)
	body.Groups = ptrNilToEmpty(body.Groups)
	body.Categories = ptrNilToEmpty(body.Categories)
	body.Macros = ptrNilToEmpty(body.Macros)
	return s.client.patch(ctx, fmt.Sprintf("/configuration/hosts/%d", id), &body)
}

// Delete deletes a host by ID.
func (s *HostService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf("/configuration/hosts/%d", id))
}

// ResolveMacros returns the effective custom macros of a host: the macros
// defined directly on it first (Inherited false, in the order the API returns
// them), then the macros it inherits from its templates.
//
// Templates are walked depth first in pre-order, in the order the API lists
// them (HostDetail.Templates, HostTemplateDetail.Templates), and the first
// definition of a name wins, with names compared upper-cased. A template
// reached twice is expanded only at its first visit, so a diamond or a cycle
// does not loop. Centreon's InheritanceManager::findInheritanceLine
// (src/Core/Host/Application/InheritanceManager.php:47-65) sorts parents by
// their order and recurses in pre-order, and Macro::resolveInheritance
// (src/Core/Macro/Domain/Model/Macro.php:158-182) keeps the first owner of each
// name along that line, with names upper-cased by the Macro constructor
// (src/Core/Macro/Domain/Model/Macro.php:66, Centreon develop branch at
// 9165df98). That match comes from reading the code and is NOT MEASURED against
// a live server, nor is the order of templates with equal order values, nor is
// whether non-ASCII names upper-case the same way in Centreon and here.
// An inherited macro shadowed by a macro of the same name that comes earlier is
// omitted. Command macros are not included.
//
// A password macro has a nil Value: the API masks it on read, and the resolver
// never tries to recover it.
//
// The call costs one GET for the host plus one per distinct template, run one
// after another. It needs the per-host and per-template detail routes: on a
// Centreon that lacks them the returned error satisfies IsRouteNotFound. A
// failing template GET is wrapped (with %w) and names the template. A chain
// deeper than 32 levels fails with ErrTemplateChainTooDeep rather than being
// truncated, since a truncated result would misattribute macros.
func (s *HostService) ResolveMacros(ctx context.Context, id int) ([]EffectiveMacro, error) {
	host, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	r := &macroResolver{
		svc:     s,
		hostID:  host.ID,
		set:     newEffectiveMacroSet(len(host.Macros)),
		visited: map[int]bool{},
	}
	self := NamedRef{ID: host.ID, Name: host.Name}
	r.add(host.Macros, self, false)
	if err := r.walk(ctx, host.Templates, 1); err != nil {
		return nil, err
	}
	return r.set.out, nil
}

// macroResolver holds the state of one ResolveMacros call.
type macroResolver struct {
	svc     *HostService
	hostID  int
	set     *effectiveMacroSet
	visited map[int]bool // template ids already expanded
}

// add adds every macro to the effective set.
func (r *macroResolver) add(macros []HostMacro, src NamedRef, inherited bool) {
	for _, m := range macros {
		r.set.add(m.Name, m.Value, m.IsPassword, m.Description, src, inherited)
	}
}

// effectiveMacroSet collects the effective macros of one ResolveMacros call in
// the order they are added. The first macro added under a name owns it, with
// names compared upper-cased.
type effectiveMacroSet struct {
	seen map[string]bool // upper-cased macro names already owned
	out  []EffectiveMacro
}

// newEffectiveMacroSet returns an empty set sized for n macros. Its out slice
// is non-nil even when nothing is added.
func newEffectiveMacroSet(n int) *effectiveMacroSet {
	return &effectiveMacroSet{seen: make(map[string]bool, n), out: make([]EffectiveMacro, 0, n)}
}

// add appends the macro unless its upper-cased name is already owned.
func (e *effectiveMacroSet) add(name string, value *string, isPassword bool, description string, src NamedRef, inherited bool) {
	key := strings.ToUpper(name)
	if e.seen[key] {
		return
	}
	e.seen[key] = true
	e.out = append(e.out, EffectiveMacro{
		Name:        name,
		Value:       value,
		IsPassword:  isPassword,
		Description: description,
		Inherited:   inherited,
		Source:      src,
	})
}

// walk expands parents in slice order, each one before the next sibling.
func (r *macroResolver) walk(ctx context.Context, parents []NamedRef, depth int) error {
	for _, p := range parents {
		if r.visited[p.ID] {
			continue
		}
		r.visited[p.ID] = true
		if depth > maxTemplateDepth {
			return fmt.Errorf("centreon: resolve macros for host %d: %w", r.hostID, ErrTemplateChainTooDeep)
		}
		tpl, err := r.svc.client.HostTemplates.Get(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("centreon: resolve macros for host %d: get host template %d: %w", r.hostID, p.ID, err)
		}
		r.add(tpl.Macros, NamedRef{ID: tpl.ID, Name: tpl.Name}, true)
		if err := r.walk(ctx, tpl.Templates, depth+1); err != nil {
			return err
		}
	}
	return nil
}
