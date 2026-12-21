package centreon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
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
//   - Connector, Comment and Macros come from a 26.10 Get or Create, and
//     Connector and Comment only when set.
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
// CommandService.Get and Create on Centreon 26.10. Type is "host" or "service".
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
type CreateCommandRequest struct {
	Name        string      `json:"name"`
	Type        CommandType `json:"type"`
	CommandLine string      `json:"command_line"`
	IsShell     bool        `json:"is_shell"`
}

// apiPlatformCreateCommandBody is the Centreon 26.10 create body.
type apiPlatformCreateCommandBody struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	CommandLine    string `json:"command_line"`
	IsShellEnabled bool   `json:"is_shell_enabled"`
}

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
	return listCollection[Command](ctx, s.client, "/configuration/commands", commandsCollection, opts)
}

// All returns an iterator over all commands.
func (s *CommandService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*Command, error] {
	return allCollection[Command](ctx, s.client, "/configuration/commands", commandsCollection, opts)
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
	return getVersioned[Command](ctx, s.client, "/configuration/commands", id, "command")
}

// Create creates a new command and returns it.
//
// Unlike the other Create methods in this package, which return only the new
// ID, Create returns the full Command decoded from the API response, which
// spares callers a lookup to recover what they just created. Get reads a
// command back by ID on every version. Centreon 26.10 also has per-id PATCH and
// DELETE routes that this client does not wrap yet. Centreon 25.10 has no
// per-id route (GET, PUT, PATCH, and DELETE on /configuration/commands/{id} all
// return 404), so there a created command cannot be changed or removed through
// this client.
func (s *CommandService) Create(ctx context.Context, req CreateCommandRequest) (*Command, error) {
	used, modern, err := s.client.apiPlatformCollections(ctx)
	if err != nil {
		return nil, err
	}
	// Centreon 25.10 takes the request as it is: CommandType marshals as an integer.
	var body any = req
	if modern {
		name, ok := req.Type.apiName()
		if !ok {
			return nil, fmt.Errorf("centreon: unknown command type %d", int(req.Type))
		}
		body = apiPlatformCreateCommandBody{
			Name: req.Name, Type: name, CommandLine: req.CommandLine, IsShellEnabled: req.IsShell,
		}
	}

	var cmd Command
	if err := s.client.post(ctx, "/configuration/commands", body, &cmd); err != nil {
		// A stale cached version sends the wrong body shape, which 26.10 answers
		// with 400. A genuine validation 400 costs one extra probe.
		if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.HTTPStatus == http.StatusBadRequest {
			s.client.forgetServerVersion(used)
		}
		return nil, err
	}
	return &cmd, nil
}
