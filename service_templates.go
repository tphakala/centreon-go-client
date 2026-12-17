package centreon

import (
	"context"
	"fmt"
	"iter"
)

// ServiceTemplate represents a Centreon service template configuration resource.
//
// On Centreon Cloud the list returns a reduced field set
// (FindServiceTemplatesSaasPresenter.php against
// FindServiceTemplatesOnPremPresenter.php, centreon/centreon develop at
// 481128429fca). The toggles and flags that only an on-premises server sends
// are pointers (ActiveCheckEnabled, PassiveCheckEnabled, VolatilityEnabled,
// NotificationEnabled, FlapDetectionEnabled, EventHandlerEnabled,
// IsContactAdditiveInheritance and IsContactGroupAdditiveInheritance) and read
// nil when the server did not send them. For the integer toggles 0 means no, 1
// yes and 2 the inherited default. Comment and IconAlternative read "" (an
// empty value from an on-premises server also reads ""), and CheckCommandArgs
// and EventHandlerCommandArgs read nil when the server did not send them.
//
// EventHandlerEnabled is a pointer here, unlike on ServiceDetail, because the
// Cloud service template presenters leave it out and the Cloud service
// presenter does not.
type ServiceTemplate struct {
	ID                  int    `json:"id"`
	Name                string `json:"name"`
	Alias               string `json:"alias,omitzero"`
	CheckCommandID      *int   `json:"check_command_id"`
	CheckTimeperiodID   *int   `json:"check_timeperiod_id"`
	MaxCheckAttempts    *int   `json:"max_check_attempts"`
	NormalCheckInterval *int   `json:"normal_check_interval"`
	RetryCheckInterval  *int   `json:"retry_check_interval"`

	CheckCommandArgs []string `json:"check_command_args,omitzero"`

	ServiceTemplateID *int `json:"service_template_id"`
	SeverityID        *int `json:"severity_id"`

	// HostTemplates holds the IDs of the host templates this service template
	// is attached to, as returned by /configuration/services/templates. The
	// wire shape is a JSON array of bare integer IDs (e.g. [87, 88, 1053]),
	// verified live against Centreon Web 24.10.29; an empty relationship
	// arrives as [] and decodes to an empty slice. See issue #22.
	HostTemplates []int `json:"host_templates,omitzero"`

	ActiveCheckEnabled  *int `json:"active_check_enabled"`
	PassiveCheckEnabled *int `json:"passive_check_enabled"`
	VolatilityEnabled   *int `json:"volatility_enabled"`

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

	EventHandlerEnabled     *int     `json:"event_handler_enabled"`
	EventHandlerCommandID   *int     `json:"event_handler_command_id"`
	EventHandlerCommandArgs []string `json:"event_handler_command_args,omitzero"`

	GraphTemplateID *int   `json:"graph_template_id"`
	NoteURL         string `json:"note_url,omitzero"`
	Note            string `json:"note,omitzero"`
	ActionURL       string `json:"action_url,omitzero"`
	IconID          *int   `json:"icon_id"`
	IconAlternative string `json:"icon_alternative,omitzero"`
	Comment         string `json:"comment,omitzero"`

	IsLocked bool `json:"is_locked"`
}

// ServiceTemplateDetail is the full service template configuration returned by
// ServiceTemplateService.Get (GET /configuration/services/templates/{id}) on
// Centreon 25.10+. It carries every field of the list representation
// (ServiceTemplate) plus the categories, service groups, and custom macros that
// the list endpoint omits. Unlike a host template, a service template has no
// parent-templates relationship object (only the scalar ServiceTemplateID). The
// fields are redeclared flat (rather than embedding ServiceTemplate) to match
// HostDetail/ServiceDetail and to insulate the detail model from any future
// drift in the list endpoint.
//
// On Centreon Cloud the read returns a reduced field set
// (GetServiceTemplateSaasPresenter.php against
// GetServiceTemplateOnPremPresenter.php, centreon/centreon develop at
// 481128429fca). The toggles and flags that only an on-premises server sends
// are pointers (see ServiceTemplate for the list) and read nil when the server
// did not send them. Comment and IconAlternative read "" and
// EventHandlerCommandArgs reads nil in that case. EventHandlerEnabled is a
// pointer here, unlike on ServiceDetail, because the Cloud service template
// presenters leave it out and the Cloud service presenter does not.
type ServiceTemplateDetail struct {
	ID                  int    `json:"id"`
	Name                string `json:"name"`
	Alias               string `json:"alias,omitzero"`
	CheckCommandID      *int   `json:"check_command_id"`
	CheckTimeperiodID   *int   `json:"check_timeperiod_id"`
	MaxCheckAttempts    *int   `json:"max_check_attempts"`
	NormalCheckInterval *int   `json:"normal_check_interval"`
	RetryCheckInterval  *int   `json:"retry_check_interval"`

	CheckCommandArgs []string `json:"check_command_args,omitzero"`

	ServiceTemplateID *int `json:"service_template_id"`
	SeverityID        *int `json:"severity_id"`

	HostTemplates []int `json:"host_templates,omitzero"`

	ActiveCheckEnabled  *int `json:"active_check_enabled"`
	PassiveCheckEnabled *int `json:"passive_check_enabled"`
	VolatilityEnabled   *int `json:"volatility_enabled"`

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

	EventHandlerEnabled     *int     `json:"event_handler_enabled"`
	EventHandlerCommandID   *int     `json:"event_handler_command_id"`
	EventHandlerCommandArgs []string `json:"event_handler_command_args,omitzero"`

	GraphTemplateID *int   `json:"graph_template_id"`
	NoteURL         string `json:"note_url,omitzero"`
	Note            string `json:"note,omitzero"`
	ActionURL       string `json:"action_url,omitzero"`
	IconID          *int   `json:"icon_id"`
	IconAlternative string `json:"icon_alternative,omitzero"`
	Comment         string `json:"comment,omitzero"`

	IsLocked bool `json:"is_locked"`

	Categories []NamedRef     `json:"categories,omitzero"`
	Groups     []NamedRef     `json:"groups,omitzero"`
	Macros     []ServiceMacro `json:"macros,omitzero"`
}

// CreateServiceTemplateRequest is the request body for creating a service template.
//
// Centreon requires both Name and Alias (required: [name, alias] in
// AddServiceTemplateOnPremSchema.json:6-9, branch dev-25.10.x at 9bf32708cf,
// under Centreon's centreon/src/Core/ServiceTemplate/Infrastructure/API/AddServiceTemplate).
// An empty Alias is omitted from the body, and Centreon then answers HTTP 400.
type CreateServiceTemplateRequest struct {
	Name  string `json:"name"`
	Alias string `json:"alias,omitzero"`
	// Comment is sent only when non-empty. Centreon Cloud's service template schema
	// (AddServiceTemplateSaasSchema.json) defines no comment and refuses unknown fields,
	// so leave it empty there.
	Comment        string `json:"comment,omitzero"`
	CheckCommandID int    `json:"check_command_id,omitzero"`
	// CheckCommandArgs are the check command arguments, in $ARG1$ order.
	CheckCommandArgs []string `json:"check_command_args,omitzero"`
	// ServiceTemplateID is the parent service template; 0 means none.
	ServiceTemplateID int `json:"service_template_id,omitzero"`
	// HostTemplates are the host templates this service template is attached
	// to. Centreon does not drop a repeated ID here (NewServiceTemplateFactory.php:97
	// passes the list through and linkHostTemplates inserts each ID,
	// DbWriteServiceTemplateRepository.php:702-723, under Centreon's
	// centreon/src/Core/ServiceTemplate, branch dev-25.10.x at 9bf32708cf), and
	// whether a repeat fails is NOT MEASURED, so send each ID once.
	HostTemplates []int `json:"host_templates,omitzero"`
	// ServiceCategories are the service category IDs.
	ServiceCategories []int   `json:"service_categories,omitzero"`
	Macros            []Macro `json:"macros,omitzero"`
}

// UpdateServiceTemplateRequest is the request body for updating a service template (PATCH).
type UpdateServiceTemplateRequest struct {
	Name  *string `json:"name,omitempty"`
	Alias *string `json:"alias,omitempty"`
	// Comment replaces the template comment; nil leaves it untouched and a pointer
	// to "" sends an empty comment. Centreon Cloud's PartialUpdateServiceTemplateSaasSchema.json
	// defines no comment and refuses unknown fields, so leave it nil there.
	Comment             *string `json:"comment,omitempty"`
	CheckCommandID      *int    `json:"check_command_id,omitempty"`
	CheckTimeperiodID   *int    `json:"check_timeperiod_id,omitempty"`
	MaxCheckAttempts    *int    `json:"max_check_attempts,omitempty"`
	NormalCheckInterval *int    `json:"normal_check_interval,omitempty"`
	RetryCheckInterval  *int    `json:"retry_check_interval,omitempty"`
	// IsLocked is not accepted by Centreon's PATCH schema.
	//
	// Deprecated: PartialUpdateServiceTemplateOnPremSchema.json:5 sets
	// additionalProperties to false and lists no is_locked property (branch
	// dev-25.10.x at 9bf32708cf, under Centreon's
	// centreon/src/Core/ServiceTemplate/Infrastructure/API/PartialUpdateServiceTemplate),
	// so a request that sets it fails schema validation. Kept for compatibility.
	IsLocked *bool `json:"is_locked,omitempty"`
	// CheckCommandArgs replaces the check command arguments. A pointer to an
	// empty or nil slice clears them; nil leaves them untouched.
	CheckCommandArgs *[]string `json:"check_command_args,omitempty"`
	// ServiceTemplateID replaces the parent service template. Centreon accepts
	// null to remove the parent (PartialUpdateServiceTemplateOnPremSchema.json:19-24,
	// same directory and commit as IsLocked), but this field cannot send null:
	// nil omits the key.
	ServiceTemplateID *int `json:"service_template_id,omitempty"`
	// HostTemplates replaces the host templates this service template is
	// attached to: Centreon unlinks the current ones, then links the list
	// (PartialUpdateServiceTemplate.php:158-176, in Centreon's
	// centreon/src/Core/ServiceTemplate/Application/UseCase/PartialUpdateServiceTemplate,
	// branch dev-25.10.x at 9bf32708cf). A pointer to an empty or nil slice
	// detaches all of them; nil leaves them untouched.
	HostTemplates *[]int `json:"host_templates,omitempty"`
	// ServiceCategories replaces the service categories. For a non-admin user
	// Centreon compares the new list with the categories that user can see, so
	// categories the user cannot see are neither listed nor removed
	// (PartialUpdateServiceTemplate.php:183-220, same file and commit as
	// HostTemplates). A pointer to an empty or nil slice removes every visible
	// category; nil leaves them untouched.
	ServiceCategories *[]int `json:"service_categories,omitempty"`
	// Macros replaces the full set of macros defined directly on the template.
	// The rules are those of UpdateHostRequest.Macros: Centreon runs the same
	// MacroDifference computation (PartialUpdateServiceTemplate.php:336-344
	// in Centreon's src/Core/ServiceTemplate/Application/UseCase/PartialUpdateServiceTemplate,
	// commit a7025e41, tag 25.10-latest). Leave Macros nil to keep the current
	// macros untouched. The update carries no version check, so a macro another
	// writer adds, changes or deletes between your Get and this update is
	// undone.
	Macros *[]Macro `json:"macros,omitempty"`
}

// ServiceTemplateService provides service template configuration operations.
type ServiceTemplateService struct {
	client *Client
}

// List returns a paginated list of service templates.
func (s *ServiceTemplateService) List(ctx context.Context, opts ...ListOption) (*ListResponse[ServiceTemplate], error) {
	var resp ListResponse[ServiceTemplate]
	err := s.client.list(ctx, "/configuration/services/templates", opts, &resp)
	return &resp, err
}

// All returns an iterator over all service templates.
func (s *ServiceTemplateService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*ServiceTemplate, error] {
	return all(ctx, s.List, opts)
}

// GetByID returns the service template with the given ID using a filtered list lookup.
// Returns *NotFoundError if not found.
func (s *ServiceTemplateService) GetByID(ctx context.Context, id int) (*ServiceTemplate, error) {
	return getByID(ctx, s.List, "service template", id)
}

// Get returns the full service template configuration for the given ID using a
// direct GET request, including categories, service groups, and custom macros.
// A macro's Value is nil when its IsPassword is true because the API masks
// password values on read.
//
// This requires Centreon 25.10 or later; earlier versions have no
// single-resource GET route for templates and return an *APIError with HTTP
// status 404. For a version-independent lookup of the list representation
// (without the extra detail fields), use GetByID.
func (s *ServiceTemplateService) Get(ctx context.Context, id int) (*ServiceTemplateDetail, error) {
	var t ServiceTemplateDetail
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/services/templates/%d", id), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// Create creates a new service template and returns its ID.
//
//nolint:gocritic // hugeParam: the exported signature takes the request by value; a pointer would break existing callers.
func (s *ServiceTemplateService) Create(ctx context.Context, req CreateServiceTemplateRequest) (int, error) {
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, "/configuration/services/templates", req, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update updates an existing service template using PATCH.
// A slice field set to a pointer to a nil slice is sent as an empty array,
// because Centreon rejects null for these fields with HTTP 400; it clears the
// field like a pointer to an empty slice. The caller's request is not modified.
//
//nolint:gocritic // hugeParam: the exported signature takes the request by value; a pointer would break existing callers.
func (s *ServiceTemplateService) Update(ctx context.Context, id int, req UpdateServiceTemplateRequest) error {
	req.CheckCommandArgs = ptrNilToEmpty(req.CheckCommandArgs)
	req.HostTemplates = ptrNilToEmpty(req.HostTemplates)
	req.ServiceCategories = ptrNilToEmpty(req.ServiceCategories)
	req.Macros = ptrNilToEmpty(req.Macros)
	return s.client.patch(ctx, fmt.Sprintf("/configuration/services/templates/%d", id), req)
}

// Delete deletes a service template by ID.
func (s *ServiceTemplateService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf("/configuration/services/templates/%d", id))
}
