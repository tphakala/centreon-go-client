package centreon

import (
	"context"
	"iter"
)

// Connector represents a Centreon connector (for example the Perl or SSH
// connector) as returned by GET /configuration/connectors. It resolves the
// connector reference carried by commands.
type Connector struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	CommandLine string  `json:"command_line"`
	Description *string `json:"description"`
	// Commands is sent by Centreon 25.10 lists only; it is nil on 26.10.
	Commands    []ConnectorCommand `json:"commands,omitzero"`
	IsActivated bool               `json:"is_activated"`
}

// ConnectorCommand is a lightweight reference to a command that uses a
// connector, as returned in Connector.Commands. Type is the Centreon command
// type (for example CommandTypeCheck).
type ConnectorCommand struct {
	ID   int         `json:"id"`
	Type CommandType `json:"type"`
	Name string      `json:"name"`
}

// ConnectorService provides read-only connector operations. The Centreon Web
// v2 API has no write route for connectors (POST returns HTTP 405). Get uses the
// per-id route on Centreon 26.10 and later, and a filtered list lookup on
// earlier versions.
type ConnectorService struct {
	client *Client
}

// List returns a paginated list of connectors.
//
// On Centreon 26.10 the endpoint filters on "id" (Eq, In) and "name" (Eq, In,
// and Lk as a %...% pattern), combined with And using at most one Eq or In and
// one Lk per field, and has no sort. Anything else returns an error wrapping
// ErrUnsupportedListOption before a request is sent, because the server would
// otherwise ignore it and return every connector. On 26.10 Meta.Limit is the
// WithLimit value when it is positive, and 0 otherwise. On 26.10, All keeps
// asking for the next page while the response links one and fewer rows than
// a positive Meta.Total have arrived, instead of computing the page count from
// the WithLimit value. See "Commands and connectors on Centreon 26.10" in
// doc/querying.md.
func (s *ConnectorService) List(ctx context.Context, opts ...ListOption) (*ListResponse[Connector], error) {
	return listCollection[Connector](ctx, s.client, "/configuration/connectors", connectorsCollection, opts)
}

// Get returns one connector by ID. A missing connector is a *NotFoundError on
// every Centreon version.
func (s *ConnectorService) Get(ctx context.Context, id int) (*Connector, error) {
	return getVersioned[Connector](ctx, s.client, "/configuration/connectors", id, "connector")
}

// All returns an iterator over all connectors.
func (s *ConnectorService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*Connector, error] {
	return allCollection[Connector](ctx, s.client, "/configuration/connectors", connectorsCollection, opts)
}
