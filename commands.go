package centreon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// CommandType is the type of a Centreon command. Centreon 25.10 and earlier
// send and accept it as an integer, and Centreon 26.10 as the name ("Check").
// CommandType decodes either form. It marshals as an integer, the 25.10 form,
// and Create converts it to the name on 26.10.
type CommandType int

// Command types. The values are the 25.10 integers.
const (
	// CommandTypeUnknown is the zero value. It is what a 26.10 type name this
	// client does not know decodes to, so a type added in a later Centreon
	// release does not fail a whole list.
	CommandTypeUnknown       CommandType = 0
	CommandTypeNotification  CommandType = 1
	CommandTypeCheck         CommandType = 2
	CommandTypeMiscellaneous CommandType = 3
	CommandTypeDiscovery     CommandType = 4
)

// commandTypeNames are the Centreon 26.10 names, which are the case names of
// its CommandTypeEnum.
var commandTypeNames = map[CommandType]string{
	CommandTypeNotification:  "Notification",
	CommandTypeCheck:         "Check",
	CommandTypeMiscellaneous: "Miscellaneous",
	CommandTypeDiscovery:     "Discovery",
}

// apiName returns the Centreon 26.10 name of t, and false for a value that has
// none.
func (t CommandType) apiName() (string, bool) {
	name, ok := commandTypeNames[t]
	return name, ok
}

// String returns the Centreon 26.10 name of t, or "CommandType(n)" for any
// other value.
func (t CommandType) String() string {
	if name, ok := t.apiName(); ok {
		return name
	}
	return fmt.Sprintf("CommandType(%d)", int(t))
}

// UnmarshalJSON decodes the integer form (kept as sent, so an integer this
// client does not know survives) and the name form (an unknown name becomes
// CommandTypeUnknown). null leaves t unchanged.
func (t *CommandType) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	switch {
	case bytes.Equal(data, []byte("null")):
		return nil
	case len(data) > 0 && data[0] == '"':
		var name string
		if err := json.Unmarshal(data, &name); err != nil {
			return fmt.Errorf("centreon: decode command type %s: %w", data, err)
		}
		*t = CommandTypeUnknown
		for known, knownName := range commandTypeNames {
			if knownName == name {
				*t = known
			}
		}
		return nil
	default:
		var n int
		if err := json.Unmarshal(data, &n); err != nil {
			return fmt.Errorf("centreon: command type %s is neither an integer nor a name", data)
		}
		*t = CommandType(n)
		return nil
	}
}

// Command represents a Centreon check command.
//
// One model covers every Centreon version. A field a version does not send is
// a pointer (or a nil slice), and nil means the server did not send it, not
// that the value is false or zero:
//   - IsShell is sent as is_shell by 25.10 and as is_shell_enabled by 26.10, but
//     not in 26.10 lists; IsLocked is sent by 25.10 only.
//   - IsFromMonitoringConnector and the Used*Count fields are sent by 26.10
//     lists; the counts are not in a 26.10 Get.
//   - Connector, Comment and Macros come from a 26.10 Get, Create or Update, and
//     Connector and Comment only when set. A 25.10 Create returns Connector as
//     {id, name} (checked live on 25.10.20), so only ID and Name are filled.
type Command struct {
	ID          int         `json:"id"`
	Name        string      `json:"name"`
	Type        CommandType `json:"type"`
	CommandLine string      `json:"command_line"`
	IsShell     *bool       `json:"is_shell"`
	IsLocked    *bool       `json:"is_locked"`
	IsActivated bool        `json:"is_activated"`

	IsFromMonitoringConnector *bool `json:"is_from_monitoring_connector"`

	UsedHostsCount            *int `json:"used_hosts_count"`
	UsedHostTemplatesCount    *int `json:"used_host_templates_count"`
	UsedServicesCount         *int `json:"used_services_count"`
	UsedServiceTemplatesCount *int `json:"used_service_templates_count"`

	Connector *Connector     `json:"connector"`
	Comment   *string        `json:"comment"`
	Macros    []CommandMacro `json:"macros,omitzero"`
}

// UnmarshalJSON decodes a command, taking IsShell from is_shell_enabled when it
// is present and not null, and from is_shell otherwise. Marshaling is unchanged
// and always uses is_shell.
func (c *Command) UnmarshalJSON(data []byte) error {
	type plain Command
	var aux struct {
		plain
		IsShellEnabled *bool `json:"is_shell_enabled"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.IsShellEnabled != nil {
		aux.IsShell = aux.IsShellEnabled
	}
	*c = Command(aux.plain)
	return nil
}

// CommandMacro is a macro declared on a command, as returned by
// CommandService.Get, Create and Update on Centreon 26.10. Type is "host" or "service".
// ID is nil when the macro is not stored.
type CommandMacro struct {
	ID   *int   `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// CreateCommandRequest is the request body for creating a command.
//
// Type is one of the CommandType constants. Name, Type, and CommandLine are
// required by the API. Create sends Type as an integer on Centreon 25.10 and as
// its name on 26.10, and sends IsShell as is_shell on 25.10 and as
// is_shell_enabled on 26.10, where the API requires it.
//
// ConnectorID is sent as connector_id on 25.10 and as a connector IRI on 26.10.
// Comment is a 26.10 field: on an older server a non-empty Comment makes Create
// return an error wrapping ErrRequiresNewerCentreon before any request to the
// commands routes.
type CreateCommandRequest struct {
	Name        string      `json:"name"`
	Type        CommandType `json:"type"`
	CommandLine string      `json:"command_line"`
	IsShell     bool        `json:"is_shell"`
	// ConnectorID is the connector the command runs through; 0 means none. A
	// negative value is refused before anything is sent.
	ConnectorID int `json:"connector_id,omitzero"`
	// Comment is the command's comment; "" means none. Centreon 25.10.20 refuses
	// the key with HTTP 400 (checked live), which is why Create refuses it first
	// on a server older than 26.10.
	Comment string `json:"comment,omitzero"`
}

// apiPlatformCreateCommandBody is the Centreon 26.10 create body.
type apiPlatformCreateCommandBody struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	CommandLine    string `json:"command_line"`
	IsShellEnabled bool   `json:"is_shell_enabled"`
	Connector      string `json:"connector,omitzero"`
	Comment        string `json:"comment,omitzero"`
}

// UpdateCommandRequest is a partial update for CommandService.Update. A nil
// field is left unchanged. The type of a command cannot be changed (Centreon
// 26.10.2 answers HTTP 400, checked live), so there is no Type field.
type UpdateCommandRequest struct {
	// Name is trimmed by the server, and inner whitespace becomes "_" (checked
	// live on 26.10.2); the returned Command carries the stored name. A name
	// another command already uses is HTTP 409.
	Name        *string
	CommandLine *string
	IsShell     *bool
	IsActivated *bool
	// Comment replaces the comment; a pointer to "" clears it.
	Comment *string
	// ConnectorID sets the connector; a pointer to 0 removes it. A negative
	// value is refused before anything is sent.
	ConnectorID *int
}

// apiPlatformUpdateCommandBody is the Centreon 26.10 merge-patch body. A nil
// pointer is omitted; Connector is the literal null to remove the connector, and
// a quoted IRI to set it.
type apiPlatformUpdateCommandBody struct {
	Name        *string         `json:"name,omitempty"`
	CommandLine *string         `json:"command_line,omitempty"`
	IsShell     *bool           `json:"is_shell_enabled,omitempty"`
	IsActivated *bool           `json:"is_activated,omitempty"`
	Comment     *string         `json:"comment,omitempty"`
	Connector   json.RawMessage `json:"connector,omitempty"`
}

// body converts r to the merge-patch body. The connector IRI is digits and
// slashes only, so quoting it needs no escaping.
func (r *UpdateCommandRequest) body() apiPlatformUpdateCommandBody {
	b := apiPlatformUpdateCommandBody{
		Name: r.Name, CommandLine: r.CommandLine, IsShell: r.IsShell, IsActivated: r.IsActivated, Comment: r.Comment,
	}
	switch {
	case r.ConnectorID == nil:
	case *r.ConnectorID == 0:
		b.Connector = json.RawMessage("null")
	default:
		b.Connector = json.RawMessage(strconv.Quote(connectorIRI(*r.ConnectorID)))
	}
	return b
}

// CommandDuplicateResult is the outcome for one entry of CommandService.Duplicate.
type CommandDuplicateResult struct {
	// ID is the new command's ID, taken from IRI; 0 when the copy failed.
	ID int `json:"-"`
	// IRI is the new command's IRI as the server sent it; "" when the copy failed.
	IRI string `json:"command"`
	// Status is the status of this entry: 204 for a copy, 404 for a missing
	// source and 403 for a source the user may not duplicate (the codes
	// DuplicateCommandsProcessor.php:129-165 emits in Centreon 26.10.2).
	Status  int    `json:"status"`
	Message string `json:"message"`
}

// OK reports whether the entry is a successful copy (a 2xx Status).
func (r *CommandDuplicateResult) OK() bool {
	return r.Status >= http.StatusOK && r.Status < http.StatusMultipleChoices
}

// CommandDuplicateError is returned by CommandService.Duplicate, together with
// the full results, when one or more entries were not copied. Test for it with
// errors.AsType.
type CommandDuplicateError struct {
	// Failed holds the entries that were not copied, in server order.
	Failed []CommandDuplicateResult
	// Total is the number of entries the server answered with.
	Total int
}

func (e *CommandDuplicateError) Error() string {
	msgs := make([]string, 0, len(e.Failed))
	for i := range e.Failed {
		msgs = append(msgs, e.Failed[i].Message)
	}
	return fmt.Sprintf("centreon: duplicate commands: %d of %d failed: %s", len(e.Failed), e.Total, strings.Join(msgs, "; "))
}

// commandsBasePath is the commands collection route.
const commandsBasePath = "/configuration/commands"

// CommandService provides command operations. List, All, Get and Create work on
// every supported Centreon version; Update, Delete and Duplicate need 26.10 or
// later and, on an older server, return an error wrapping
// ErrRequiresNewerCentreon before any request to the commands routes.
type CommandService struct {
	client *Client
}

// List returns a paginated list of commands.
//
// On Centreon 26.10 the endpoint takes a smaller set of options than the
// search syntax offers, and anything outside it returns an error wrapping
// ErrUnsupportedListOption before a request is sent, because the server would
// otherwise ignore it and return every command. The supported set is: Eq, In
// and Lk (as a %...% pattern) on "name"; Eq and In on "type" (with CommandType
// values); And of conditions with at most one Eq or In and one Lk per field;
// sorting by "name" or "type"; and page and limit. On 26.10 Meta.Limit is the
// WithLimit value when it is positive, and 0 otherwise. On 26.10, All keeps
// asking for the next page while the response links one and fewer rows than
// a positive Meta.Total have arrived, instead of computing the page count from
// the WithLimit value. See "Commands and connectors on Centreon 26.10" in
// doc/querying.md.
func (s *CommandService) List(ctx context.Context, opts ...ListOption) (*ListResponse[Command], error) {
	return listCollection[Command](ctx, s.client, commandsBasePath, commandsCollection, opts)
}

// All returns an iterator over all commands.
func (s *CommandService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*Command, error] {
	return allCollection[Command](ctx, s.client, commandsBasePath, commandsCollection, opts)
}

// Get returns one command by ID. A missing command is a *NotFoundError on every
// Centreon version.
//
// Centreon 26.10 and later have a per-id route, so the result also carries
// Macros and IsShell, plus Connector and Comment when set. Earlier versions have
// no per-id route (GET /configuration/commands/{id} is a routing 404 on
// 25.10.20, checked live), so Get filters the list by ID and returns the list
// fields only.
func (s *CommandService) Get(ctx context.Context, id int) (*Command, error) {
	return getVersioned[Command](ctx, s.client, commandsBasePath, id, "command")
}

// Create creates a new command and returns it.
//
// Unlike the other Create methods in this package, which return only the new
// ID, Create returns the full Command decoded from the API response, which
// spares callers a lookup to recover what they just created. Get reads a
// command back by ID on every version.
//
// Update, Delete and Duplicate exist from Centreon 26.10. Centreon 25.10 has no
// per-id route (GET, PUT, PATCH, and DELETE on /configuration/commands/{id} all
// return 404), so there a created command cannot be changed or removed through
// this client.
//
// On 26.10, a ConnectorID that names no connector is HTTP 404 "Resource not
// found." (checked live on 26.10.2), returned as an *APIError.
func (s *CommandService) Create(ctx context.Context, req CreateCommandRequest) (*Command, error) {
	if req.ConnectorID < 0 {
		return nil, fmt.Errorf("centreon: invalid connector ID %d", req.ConnectorID)
	}
	used, modern, err := s.client.apiPlatformCollections(ctx)
	if err != nil {
		return nil, err
	}
	if !modern && req.Comment != "" {
		if used, err = s.client.requireAPIPlatform(ctx, "CreateCommandRequest.Comment"); err != nil {
			return nil, err
		}
		modern = true
	}
	body, err := createCommandBody(req, modern)
	if err != nil {
		return nil, err
	}

	var cmd Command
	if err := s.client.post(ctx, commandsBasePath, body, &cmd); err != nil {
		// A stale cached version sends the wrong body shape, which 26.10 answers
		// with 400. A genuine validation 400 costs one extra probe.
		if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.HTTPStatus == http.StatusBadRequest {
			s.client.forgetServerVersion(used)
		}
		return nil, err
	}
	return &cmd, nil
}

// createCommandBody builds the create body for the detected dialect. Centreon
// 25.10 takes the request as it is: CommandType marshals as an integer and
// ConnectorID as connector_id.
func createCommandBody(req CreateCommandRequest, modern bool) (any, error) {
	if !modern {
		return req, nil
	}
	name, ok := req.Type.apiName()
	if !ok {
		return nil, fmt.Errorf("centreon: unknown command type %d", int(req.Type))
	}
	body := apiPlatformCreateCommandBody{
		Name: req.Name, Type: name, CommandLine: req.CommandLine, IsShellEnabled: req.IsShell, Comment: req.Comment,
	}
	if req.ConnectorID > 0 {
		body.Connector = connectorIRI(req.ConnectorID)
	}
	return body, nil
}

// connectorIRI is the IRI Centreon 26.10 takes for a connector. It does not
// depend on the client's base URL or API version: the server accepted
// /api/configuration/connectors/{id} on POST and on PATCH (checked live on
// 26.10.2), and its API Platform router strips a leading base URL from an IRI
// and matches the rest against routes under /api
// (api-platform/core Symfony/Routing/Router.php:67-73 in that release). A
// Centreon installed under a base other than /centreon is NOT MEASURED.
func connectorIRI(id int) string {
	return "/api/configuration/connectors/" + strconv.Itoa(id)
}

// commandPath is the per-id route of a command.
func commandPath(id int) string {
	return commandsBasePath + "/" + strconv.Itoa(id)
}

// Update changes the fields of command id that req sets and returns the stored
// command. It needs Centreon 26.10 or later; on an older server it returns an
// error wrapping ErrRequiresNewerCentreon before any request to the commands
// routes. It sends a JSON merge patch (Content-Type
// application/merge-patch+json, the only type
// Centreon 26.10.2 accepts, checked live).
//
// A missing command is a *NotFoundError, except when req sets a connector: a 404
// then may be the connector that is missing (HTTP 404 "Resource not found.",
// checked live on 26.10.2), so it is returned as the *APIError and its message
// says which object it was: the server resolves the command first, so a missing
// command still answers "Command resource not found" (checked live). A name
// another command already uses is HTTP 409.
func (s *CommandService) Update(ctx context.Context, id int, req *UpdateCommandRequest) (*Command, error) {
	if req == nil {
		return nil, errors.New("centreon: nil UpdateCommandRequest")
	}
	if req.ConnectorID != nil && *req.ConnectorID < 0 {
		return nil, fmt.Errorf("centreon: invalid connector ID %d", *req.ConnectorID)
	}
	used, err := s.client.requireAPIPlatform(ctx, "CommandService.Update")
	if err != nil {
		return nil, err
	}
	var cmd Command
	if err := s.client.mergePatch(ctx, commandPath(id), req.body(), &cmd); err != nil {
		return nil, s.perIDError(err, used, id, req.ConnectorID != nil && *req.ConnectorID > 0)
	}
	return &cmd, nil
}

// Delete removes command id. It needs Centreon 26.10 or later; on an older
// server it returns an error wrapping ErrRequiresNewerCentreon before any
// request to the commands routes. A missing command is a *NotFoundError.
// Centreon 26.10 refuses (HTTP 400) a command that comes from a monitoring
// connector (IsFromMonitoringConnector); that case is NOT MEASURED live.
func (s *CommandService) Delete(ctx context.Context, id int) error {
	used, err := s.client.requireAPIPlatform(ctx, "CommandService.Delete")
	if err != nil {
		return err
	}
	if err := s.client.delete(ctx, commandPath(id)); err != nil {
		return s.perIDError(err, used, id, false)
	}
	return nil
}

// perIDError maps the error of a per-id write. A routing 404 means the cached
// version is wrong: it is forgotten and err is returned as is. Any other 404 is a
// *NotFoundError for the command, except when the request carried a connector
// IRI (sentIRI): then the missing object may be the connector, so err is
// returned unchanged.
func (s *CommandService) perIDError(err error, used ComponentVersion, id int, sentIRI bool) error {
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok || apiErr.HTTPStatus != http.StatusNotFound {
		return err
	}
	if apiErr.IsRouteNotFound() {
		s.client.forgetServerVersion(used)
		return err
	}
	if sentIRI {
		return err
	}
	return &NotFoundError{Resource: "command", ID: id}
}

// Duplicate copies the commands with the given IDs. It needs Centreon 26.10 or
// later. On an older server it returns an error wrapping ErrRequiresNewerCentreon
// before any request to the commands routes; with no IDs it returns an error
// before sending any request.
//
// The server answers HTTP 200 with one entry per outcome, and Duplicate always
// returns all of them. When any entry is not a copy, the error is a
// *CommandDuplicateError listing those entries, so a nil error means every
// command was copied. The server names a copy itself (the source name plus a
// unique suffix, checked live on 26.10.2). The entries do not say which source
// each came from: Centreon 26.10.2 lists the copies first, then the missing
// sources (404), then the sources the user may not duplicate (403)
// (DuplicateCommandsProcessor.php:114-165 in Centreon 26.10.2), and a repeated ID
// is copied once with no failure entry, because the missing IDs are
// array_diff(requested, found) (DuplicateCommandsCommandHandler.php:70 there).
func (s *CommandService) Duplicate(ctx context.Context, ids ...int) ([]CommandDuplicateResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("centreon: no command IDs to duplicate")
	}
	used, err := s.client.requireAPIPlatform(ctx, "CommandService.Duplicate")
	if err != nil {
		return nil, err
	}
	var results []CommandDuplicateResult
	if err := s.client.post(ctx, commandsBasePath+"/_duplicate", struct {
		IDs []int `json:"ids"`
	}{ids}, &results); err != nil {
		if IsRouteNotFound(err) {
			s.client.forgetServerVersion(used)
		}
		return nil, err
	}

	var failed []CommandDuplicateResult
	for i := range results {
		r := &results[i]
		if !r.OK() {
			failed = append(failed, *r)
			continue
		}
		// An IRI that does not end in an ID leaves ID 0; the copy exists and the
		// IRI still names it.
		if id, err := strconv.Atoi(path.Base(r.IRI)); err == nil {
			r.ID = id
		}
	}
	if len(failed) > 0 {
		return results, &CommandDuplicateError{Failed: failed, Total: len(results)}
	}
	return results, nil
}
