package centreon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"slices"
)

// Service represents a Centreon service configuration resource.
//
// On Centreon Cloud the list sends a service's hosts under the key "host"
// instead of "hosts" (FindServicesSaasPresenter.php:55 against
// FindServicesOnPremPresenter.php:55, centreon/centreon develop at
// 481128429fca); UnmarshalJSON fills Hosts from either key.
type Service struct {
	ID                  int        `json:"id"`
	Name                string     `json:"name"`
	Hosts               []NamedRef `json:"hosts,omitzero"`
	ServiceTemplate     *NamedRef  `json:"service_template"`
	CheckTimeperiod     *NamedRef  `json:"check_timeperiod"`
	NotifTimeperiod     *NamedRef  `json:"notification_timeperiod"`
	Severity            *NamedRef  `json:"severity"`
	Categories          []NamedRef `json:"categories,omitzero"`
	Groups              []NamedRef `json:"groups,omitzero"`
	NormalCheckInterval *int       `json:"normal_check_interval"`
	RetryCheckInterval  *int       `json:"retry_check_interval"`
	IsActivated         bool       `json:"is_activated"`
}

// UnmarshalJSON decodes a service, taking Hosts from the "hosts" key when it is
// present and not null, and from the "host" key otherwise. Marshaling is
// unchanged and always uses "hosts".
func (s *Service) UnmarshalJSON(data []byte) error {
	type plain Service
	var aux struct {
		plain
		Host []NamedRef `json:"host"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.Hosts == nil {
		aux.Hosts = aux.Host
	}
	*s = Service(aux.plain)
	return nil
}

// ServiceMacro is a custom macro as returned by ServiceService.Get
// (GET /configuration/services/{id}) on Centreon 25.10+. Unlike HostMacro it
// carries no ID. Value is nil when IsPassword is true because the API masks
// password values on read.
type ServiceMacro struct {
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
func (m ServiceMacro) ToMacro() Macro {
	return toMacro(m.Name, m.Value, m.IsPassword, m.Description)
}

// ServiceDetail is the full service configuration returned by
// ServiceService.Get (GET /configuration/services/{id}), including custom
// macros.
//
// This endpoint requires Centreon 25.10 or later; earlier versions have no
// GET route for a single service and return an *APIError with HTTP status
// 404. Unlike Service (the list shape), references other than categories and
// groups are raw IDs. Macros lists only the macros defined directly on the
// service; macros inherited from service templates or commands are not
// returned. Centreon reads them with findByServiceIds on the service's own id
// only (src/Core/Service/Application/UseCase/GetService/GetService.php:95 and
// :111, develop branch at 9165df98).
//
// On Centreon Cloud the read returns a reduced field set
// (GetServiceSaasPresenter.php against GetServiceOnPremPresenter.php, chosen at
// GetServiceController.php:52, centreon/centreon develop at 481128429fca). The
// toggles and flags that only an on-premises server sends are pointers
// (ActiveCheckEnabled, PassiveCheckEnabled, VolatilityEnabled,
// NotificationEnabled, FlapDetectionEnabled, IsContactAdditiveInheritance,
// IsContactGroupAdditiveInheritance and IsActivated) and read nil when the
// server did not send them. For the integer toggles 0 means no, 1 yes and 2 the
// inherited default. Comment and IconAlternative read "" (an empty value from
// an on-premises server also reads ""), and EventHandlerCommandArgs reads nil
// when the server did not send it.
type ServiceDetail struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	HostID    int    `json:"host_id"`
	GeoCoords string `json:"geo_coords,omitzero"`
	Comment   string `json:"comment,omitzero"`

	ServiceTemplateID *int `json:"service_template_id"`

	CheckCommandID      *int     `json:"check_command_id"`
	CheckCommandArgs    []string `json:"check_command_args,omitzero"`
	CheckTimeperiodID   *int     `json:"check_timeperiod_id"`
	MaxCheckAttempts    *int     `json:"max_check_attempts"`
	NormalCheckInterval *int     `json:"normal_check_interval"`
	RetryCheckInterval  *int     `json:"retry_check_interval"`
	ActiveCheckEnabled  *int     `json:"active_check_enabled"`
	PassiveCheckEnabled *int     `json:"passive_check_enabled"`
	VolatilityEnabled   *int     `json:"volatility_enabled"`

	NotificationEnabled               *int  `json:"notification_enabled"`
	IsContactAdditiveInheritance      *bool `json:"is_contact_additive_inheritance"`
	IsContactGroupAdditiveInheritance *bool `json:"is_contact_group_additive_inheritance"`
	NotificationInterval              *int  `json:"notification_interval"`
	NotificationTimeperiodID          *int  `json:"notification_timeperiod_id"`
	NotificationType                  *int  `json:"notification_type"`
	FirstNotificationDelay            *int  `json:"first_notification_delay"`
	RecoveryNotificationDelay         *int  `json:"recovery_notification_delay"`
	AcknowledgementTimeout            *int  `json:"acknowledgement_timeout"`

	FreshnessChecked   int  `json:"freshness_checked"`
	FreshnessThreshold *int `json:"freshness_threshold"`

	FlapDetectionEnabled *int `json:"flap_detection_enabled"`
	LowFlapThreshold     *int `json:"low_flap_threshold"`
	HighFlapThreshold    *int `json:"high_flap_threshold"`

	EventHandlerEnabled     int      `json:"event_handler_enabled"`
	EventHandlerCommandID   *int     `json:"event_handler_command_id"`
	EventHandlerCommandArgs []string `json:"event_handler_command_args,omitzero"`

	GraphTemplateID *int   `json:"graph_template_id"`
	Note            string `json:"note,omitzero"`
	NoteURL         string `json:"note_url,omitzero"`
	ActionURL       string `json:"action_url,omitzero"`
	IconID          *int   `json:"icon_id"`
	IconAlternative string `json:"icon_alternative,omitzero"`
	SeverityID      *int   `json:"severity_id"`
	IsActivated     *bool  `json:"is_activated"`

	Categories []NamedRef     `json:"categories,omitzero"`
	Groups     []NamedRef     `json:"groups,omitzero"`
	Macros     []ServiceMacro `json:"macros,omitzero"`
}

// CreateServiceRequest is the request body for creating a service.
type CreateServiceRequest struct {
	// Required
	HostID int    `json:"host_id"`
	Name   string `json:"name"`

	// Optional basic

	// Alias is not accepted by Centreon.
	//
	// Deprecated: Centreon's service create schemas (AddServiceOnPremSchema.json and
	// AddServiceSaasSchema.json, under centreon/src/Core/Service/Infrastructure/API/AddService,
	// branch dev-25.10.x) define no alias property and set additionalProperties to
	// false, so a request that sets Alias fails validation with HTTP 400. An empty
	// Alias is omitted from the body. Kept for compatibility.
	Alias string `json:"alias,omitzero"`
	// Comment is sent only when non-empty. Centreon Cloud's service schema
	// (AddServiceSaasSchema.json) defines no comment and refuses unknown fields,
	// so leave it empty there.
	Comment     string `json:"comment,omitzero"`
	GeoCoords   string `json:"geo_coords,omitzero"`
	IsActivated *bool  `json:"is_activated,omitempty"`

	// Template
	ServiceTemplateID int `json:"service_template_id,omitzero"`

	// Monitoring config
	CheckCommandID      int      `json:"check_command_id,omitzero"`
	CheckCommandArgs    []string `json:"check_command_args,omitzero"`
	CheckTimeperiodID   int      `json:"check_timeperiod_id,omitzero"`
	MaxCheckAttempts    int      `json:"max_check_attempts,omitzero"`
	NormalCheckInterval int      `json:"normal_check_interval,omitzero"`
	RetryCheckInterval  int      `json:"retry_check_interval,omitzero"`

	// Check toggles (0=Disabled, 1=Enabled, 2=Inherit)
	ActiveCheckEnabled  int `json:"active_check_enabled,omitzero"`
	PassiveCheckEnabled int `json:"passive_check_enabled,omitzero"`
	VolatilityEnabled   int `json:"volatility_enabled,omitzero"`

	// Freshness
	FreshnessChecked   int `json:"freshness_checked,omitzero"`
	FreshnessThreshold int `json:"freshness_threshold,omitzero"`

	// Flap detection
	FlapDetectionEnabled int `json:"flap_detection_enabled,omitzero"`
	LowFlapThreshold     int `json:"low_flap_threshold,omitzero"`
	HighFlapThreshold    int `json:"high_flap_threshold,omitzero"`

	// Notifications
	NotificationEnabled       int `json:"notification_enabled,omitzero"`
	NotificationInterval      int `json:"notification_interval,omitzero"`
	NotificationTimeperiodID  int `json:"notification_timeperiod_id,omitzero"`
	FirstNotificationDelay    int `json:"first_notification_delay,omitzero"`
	RecoveryNotificationDelay int `json:"recovery_notification_delay,omitzero"`

	// Inheritance
	IsContactAdditiveInheritance      bool `json:"is_contact_additive_inheritance,omitzero"`
	IsContactGroupAdditiveInheritance bool `json:"is_contact_group_additive_inheritance,omitzero"`

	// References
	SeverityID      int `json:"severity_id,omitzero"`
	GraphTemplateID int `json:"graph_template_id,omitzero"`
	IconID          int `json:"icon_id,omitzero"`

	// Descriptive
	Note            string `json:"note,omitzero"`
	NoteURL         string `json:"note_url,omitzero"`
	ActionURL       string `json:"action_url,omitzero"`
	IconAlternative string `json:"icon_alternative,omitzero"`

	// Relationships
	ServiceCategories []int   `json:"service_categories,omitzero"`
	ServiceGroups     []int   `json:"service_groups,omitzero"`
	Macros            []Macro `json:"macros,omitzero"`
}

// UpdateServiceRequest is the request body for updating a service (PATCH).
type UpdateServiceRequest struct {
	Name *string `json:"name,omitempty"`
	// Alias is not accepted by Centreon.
	//
	// Deprecated: Centreon's service PATCH schemas (PartialUpdateServiceOnPremSchema.json
	// and PartialUpdateServiceSaasSchema.json, under
	// centreon/src/Core/Service/Infrastructure/API/PartialUpdateService, branch
	// dev-25.10.x) define no alias property and set additionalProperties to false,
	// so a request that sets Alias fails validation with HTTP 400. A nil Alias is
	// omitted from the body. Kept for compatibility.
	Alias *string `json:"alias,omitempty"`
	// Comment replaces the service comment; nil leaves it untouched and a pointer
	// to "" sends an empty comment. Centreon Cloud's PartialUpdateServiceSaasSchema.json
	// defines no comment and refuses unknown fields, so leave it nil there.
	Comment                           *string   `json:"comment,omitempty"`
	IsActivated                       *bool     `json:"is_activated,omitempty"`
	ServiceTemplateID                 *int      `json:"service_template_id,omitempty"`
	CheckCommandID                    *int      `json:"check_command_id,omitempty"`
	CheckCommandArgs                  *[]string `json:"check_command_args,omitempty"`
	CheckTimeperiodID                 *int      `json:"check_timeperiod_id,omitempty"`
	MaxCheckAttempts                  *int      `json:"max_check_attempts,omitempty"`
	NormalCheckInterval               *int      `json:"normal_check_interval,omitempty"`
	RetryCheckInterval                *int      `json:"retry_check_interval,omitempty"`
	ActiveCheckEnabled                *int      `json:"active_check_enabled,omitempty"`
	PassiveCheckEnabled               *int      `json:"passive_check_enabled,omitempty"`
	VolatilityEnabled                 *int      `json:"volatility_enabled,omitempty"`
	FreshnessChecked                  *int      `json:"freshness_checked,omitempty"`
	FreshnessThreshold                *int      `json:"freshness_threshold,omitempty"`
	FlapDetectionEnabled              *int      `json:"flap_detection_enabled,omitempty"`
	LowFlapThreshold                  *int      `json:"low_flap_threshold,omitempty"`
	HighFlapThreshold                 *int      `json:"high_flap_threshold,omitempty"`
	NotificationEnabled               *int      `json:"notification_enabled,omitempty"`
	NotificationInterval              *int      `json:"notification_interval,omitempty"`
	NotificationTimeperiodID          *int      `json:"notification_timeperiod_id,omitempty"`
	FirstNotificationDelay            *int      `json:"first_notification_delay,omitempty"`
	RecoveryNotificationDelay         *int      `json:"recovery_notification_delay,omitempty"`
	IsContactAdditiveInheritance      *bool     `json:"is_contact_additive_inheritance,omitempty"`
	IsContactGroupAdditiveInheritance *bool     `json:"is_contact_group_additive_inheritance,omitempty"`
	SeverityID                        *int      `json:"severity_id,omitempty"`
	GraphTemplateID                   *int      `json:"graph_template_id,omitempty"`
	IconID                            *int      `json:"icon_id,omitempty"`
	Note                              *string   `json:"note,omitempty"`
	NoteURL                           *string   `json:"note_url,omitempty"`
	ActionURL                         *string   `json:"action_url,omitempty"`
	IconAlternative                   *string   `json:"icon_alternative,omitempty"`
	ServiceCategories                 *[]int    `json:"service_categories,omitempty"`
	ServiceGroups                     *[]int    `json:"service_groups,omitempty"`
	// Macros replaces the full set of macros defined directly on the service:
	// a direct macro missing from the list is deleted
	// (MacroDifference.php:100-106 in Centreon's src/Core/Macro/Domain/Model,
	// develop branch at 9165df98).
	// Centreon also drops a sent macro that equals the inherited one (same file,
	// :189-195). Send password macros you are not changing with
	// KeepStoredPassword (see ServiceMacro.ToMacro). Leave Macros nil to keep
	// the current macros untouched. The update carries no version check, so a
	// macro another writer adds, changes or deletes between your Get and this
	// update is undone.
	Macros *[]Macro `json:"macros,omitempty"`
}

// ServiceService provides service configuration operations.
type ServiceService struct {
	client *Client
}

// List returns a paginated list of services.
func (s *ServiceService) List(ctx context.Context, opts ...ListOption) (*ListResponse[Service], error) {
	var resp ListResponse[Service]
	err := s.client.list(ctx, "/configuration/services", opts, &resp)
	return &resp, err
}

// All returns an iterator over all services.
func (s *ServiceService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*Service, error] {
	return all(ctx, s.List, opts)
}

// ListByHost returns a paginated list of services for the given host ID.
// This is the recommended way to find services since the services endpoint
// does not support search by service ID. A WithSearch in opts narrows the list
// further: only services of the host that also match it are returned.
func (s *ServiceService) ListByHost(ctx context.Context, hostID int, opts ...ListOption) (*ListResponse[Service], error) {
	// onHost runs after the caller's options, so o.Search holds the caller's
	// WithSearch, if there was one.
	onHost := func(o *ListOptions) {
		search := Eq("host.id", hostID)
		if o.Search != nil {
			search = And(search, o.Search)
		}
		o.Search = search
	}
	// Concat copies, so the caller's slice is not written to.
	return s.List(ctx, slices.Concat(opts, []ListOption{onHost})...)
}

// Get returns the full configuration of the service with the given ID via a
// direct GET request, including the custom macros defined directly on the
// service (template- and command-inherited macros are not included).
//
// This requires Centreon 25.10 or later; earlier versions return an *APIError
// with HTTP status 404.
func (s *ServiceService) Get(ctx context.Context, id int) (*ServiceDetail, error) {
	var svc ServiceDetail
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/services/%d", id), &svc); err != nil {
		return nil, err
	}
	return &svc, nil
}

// ResolveMacros returns the effective custom macros of a service: the macros
// defined directly on it first (Inherited false, in the order the API returns
// them), then the macros it inherits along its service template chain, nearest
// template first.
//
// A service and each service template have at most one parent template
// (ServiceDetail.ServiceTemplateID, ServiceTemplateDetail.ServiceTemplateID), so
// the chain is a single line. The first definition of a name wins, with names
// compared upper-cased. A template reached twice ends the walk, so a template
// that names itself or a loop of templates does not loop. An inherited macro
// shadowed by a macro of the same name that comes earlier is omitted. Centreon
// builds the same line when it saves a service's macros
// (ServiceInheritance::createInheritanceLine in
// src/Core/Service/Domain/Model/ServiceInheritance.php:70-84, called from
// src/Core/Service/Application/UseCase/PartialUpdateService/PartialUpdateService.php:577-580),
// and Macro::resolveInheritance (src/Core/Macro/Domain/Model/Macro.php:158-182)
// keeps the first owner of each name along it, with names upper-cased by the
// Macro constructor (src/Core/Macro/Domain/Model/Macro.php:66, Centreon develop
// branch at 9165df98). That match comes from reading the code and is NOT
// MEASURED against a live server, nor is whether non-ASCII names upper-case the
// same way in Centreon and here.
//
// The result holds $_SERVICE*$ macros only. A check command can also use the
// $_HOST*$ macros of the service's host; get those with
// HostService.ResolveMacros on ServiceDetail.HostID. Command macros are not
// included.
//
// A password macro has a nil Value: the API masks it on read, and the resolver
// never tries to recover it.
//
// The call costs one GET for the service plus one per template in the chain,
// run one after another. It needs the per-service and per-service-template
// detail routes, which Centreon declares for API version 25.10 and later; on a
// Centreon that lacks them the returned error satisfies IsRouteNotFound. For a
// user who is not an admin, Centreon looks a service template up within the
// user's access groups
// (src/Core/ServiceTemplate/Application/UseCase/GetServiceTemplate/GetServiceTemplate.php:92-101),
// so a template outside them also fails with a not-found error. A failing
// template GET is wrapped (with %w) and names the template, and no partial
// result is returned. A chain deeper than 32 levels fails with
// ErrTemplateChainTooDeep rather than being truncated, since a truncated result
// would misattribute macros.
func (s *ServiceService) ResolveMacros(ctx context.Context, id int) ([]EffectiveMacro, error) {
	svc, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	set := newEffectiveMacroSet(len(svc.Macros))
	addServiceMacros(set, svc.Macros, NamedRef{ID: svc.ID, Name: svc.Name}, false)
	visited := map[int]bool{}
	for depth, next := 1, svc.ServiceTemplateID; next != nil; depth++ {
		tplID := *next
		if visited[tplID] {
			break
		}
		visited[tplID] = true
		if depth > maxTemplateDepth {
			return nil, fmt.Errorf("centreon: resolve macros for service %d: %w", svc.ID, ErrTemplateChainTooDeep)
		}
		tpl, err := s.client.ServiceTemplates.Get(ctx, tplID)
		if err != nil {
			return nil, fmt.Errorf("centreon: resolve macros for service %d: get service template %d: %w", svc.ID, tplID, err)
		}
		addServiceMacros(set, tpl.Macros, NamedRef{ID: tpl.ID, Name: tpl.Name}, true)
		next = tpl.ServiceTemplateID
	}
	return set.out, nil
}

// addServiceMacros adds every macro to set.
func addServiceMacros(set *effectiveMacroSet, macros []ServiceMacro, src NamedRef, inherited bool) {
	for _, m := range macros {
		set.add(m.Name, m.Value, m.IsPassword, m.Description, src, inherited)
	}
}

// Create creates a new service and returns its ID.
func (s *ServiceService) Create(ctx context.Context, req *CreateServiceRequest) (int, error) {
	if req == nil {
		return 0, errors.New("centreon: nil CreateServiceRequest")
	}
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, "/configuration/services", req, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update updates an existing service using PATCH.
// A slice field set to a pointer to a nil slice is sent as an empty array,
// because Centreon rejects null for these fields with HTTP 400; it clears the
// field like a pointer to an empty slice. The caller's request is not modified.
func (s *ServiceService) Update(ctx context.Context, id int, req *UpdateServiceRequest) error {
	if req == nil {
		return errors.New("centreon: nil UpdateServiceRequest")
	}
	body := *req
	body.CheckCommandArgs = ptrNilToEmpty(body.CheckCommandArgs)
	body.ServiceCategories = ptrNilToEmpty(body.ServiceCategories)
	body.ServiceGroups = ptrNilToEmpty(body.ServiceGroups)
	body.Macros = ptrNilToEmpty(body.Macros)
	return s.client.patch(ctx, fmt.Sprintf("/configuration/services/%d", id), &body)
}

// Delete deletes a service by ID.
func (s *ServiceService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf("/configuration/services/%d", id))
}

// DeleteMany deletes the services with the given IDs. With no IDs it returns an
// error before sending any request.
//
// The server answers HTTP 200 with one entry per requested ID, in request order,
// and DeleteMany always returns all of them; an entry's ID is the service its
// href names. Entry statuses are 204 for a deleted service, 404 for a service
// that does not exist and 500 for a failure
// (DeleteServicesStatusResponseNormalizer.php:96-101 in Centreon 25.10.20). When
// any entry is not 2xx the error is a *BulkError listing those entries, so a nil
// error means every service was deleted. A 404 entry also covers a service
// deleted by an earlier call, so repeating a call fails.
func (s *ServiceService) DeleteMany(ctx context.Context, ids ...int) ([]BulkResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("centreon: no service IDs to delete")
	}
	return s.client.postBulk(ctx, "/configuration/services/_delete", "delete services", idsRequest{ids}, serviceIDFromHref)
}

// Deploy creates, on the host with the given ID, a service for each service
// template linked to the host's templates that the host does not have yet, and
// returns the created services. A host ID below 1 returns an error before any
// request is sent.
//
// Checked live on Centreon 25.10.20: the server answers HTTP 201 with the new
// services, named after the template's alias, and Deploy returns nil with a nil
// error for HTTP 204, which the server sends when there is nothing to create and
// also for a host ID that does not exist. The returned values carry no
// NotificationInterval, Categories, Groups or Macros, because the deploy
// response omits those keys; call Get for them.
func (s *ServiceService) Deploy(ctx context.Context, hostID int) ([]ServiceDetail, error) {
	if hostID < 1 {
		return nil, fmt.Errorf("centreon: invalid host ID %d", hostID)
	}
	var resp struct {
		Services []ServiceDetail `json:"services"`
	}
	if err := s.client.post(ctx, fmt.Sprintf("/configuration/hosts/%d/services/deploy", hostID), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Services, nil
}
