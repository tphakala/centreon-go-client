package centreon

import (
	"context"
	"errors"
	"fmt"
)

const platformTopologyPath = "/platform/topology"

// PlatformTopology is the tree of platforms (central, remote servers, pollers)
// returned by PlatformTopologyService.Get.
type PlatformTopology struct {
	// Nodes holds the platforms by platform ID, the ID that Delete takes.
	Nodes map[int]PlatformNode `json:"nodes"`
	// Edges links each platform to its parent. For a user who is not an
	// administrator, a parent may be missing from Nodes (Centreon 25.10.20 source,
	// PlatformTopologyService.php:184-229; NOT MEASURED live).
	Edges []PlatformEdge `json:"edges"`
}

// PlatformNode is one platform of a PlatformTopology.
type PlatformNode struct {
	// Type is central, remote, poller, map or mbi.
	Type string `json:"type"`
	// Label is the name of the platform.
	Label    string               `json:"label"`
	Metadata PlatformNodeMetadata `json:"metadata"`
}

// PlatformNodeMetadata holds the details of a PlatformNode.
type PlatformNodeMetadata struct {
	// Pending is true for a platform that is registered but not yet set up in
	// Centreon. It can be linked to a monitoring server all the same, so check
	// MonitoringServerID before you delete a pending platform.
	Pending bool `json:"pending,string"`
	// MonitoringServerID is the ID of the linked monitoring server, as in
	// MonitoringServerService.List, or 0 without one. It is not the platform ID.
	MonitoringServerID int `json:"centreon-id,string,omitzero"`
	// Hostname is empty when the platform has none.
	Hostname string `json:"hostname,omitzero"`
	Address  string `json:"address"`
}

// PlatformEdge links a platform to its parent. Source and Target are platform
// IDs.
type PlatformEdge struct {
	Source int `json:"source,string"` // the child
	// Relation is normal or peer_retention.
	Relation string `json:"relation"`
	Target   int    `json:"target,string"` // the parent
}

// RegisterPlatformRequest is the request body for registering a platform. Every
// field except ParentAddress and Hostname is required.
type RegisterPlatformRequest struct {
	Name string `json:"name"`
	// Type is central, remote, poller, map or mbi.
	Type    string `json:"type"`
	Address string `json:"address"`
	// ParentAddress is the address of the central or remote server the platform
	// connects to, which must be registered already. When you register a remote,
	// the server does not look the address up and always uses the top level
	// platform. Leave it nil only for the top level platform itself; nil is sent as
	// null, because the server answers HTTP 500 when the key is missing.
	ParentAddress *string `json:"parent_address"`
	Hostname      string  `json:"hostname,omitempty"`
}

// PlatformTopologyService reads and changes the platform topology
// (/platform/topology): which central, remote servers and pollers exist and how
// they are connected. Checked live on Centreon Web 25.10.20 and 26.10.2 with an
// administrator's token.
type PlatformTopologyService struct {
	client *Client
}

// Get returns the platform topology. When no platform is registered, the error is
// an *APIError with HTTP 404 that does not satisfy IsRouteNotFound.
func (s *PlatformTopologyService) Get(ctx context.Context) (*PlatformTopology, error) {
	var resp struct {
		Graph PlatformTopology `json:"graph"`
	}
	if err := s.client.get(ctx, platformTopologyPath, &resp); err != nil {
		return nil, err
	}
	return &resp.Graph, nil
}

// Register adds a platform to the topology as pending. It does not create a
// monitoring server. The API does not return the new ID; find the platform in Get
// by its Label.
//
// These are an *APIError with HTTP 400: a name or address that is already
// registered, an unknown type, a parent that is not a central or a remote, and a
// parent for a central. For a poller, map or mbi, a ParentAddress that is nil or
// names no platform is HTTP 404.
//
// A platform without a parent (a central, or a remote on its own) is linked to the
// local monitoring server at once, and its Name must be the name of that server
// (PlatformTopologyService.php:91-107 and :554-571 in Centreon Web 25.10.20; NOT
// MEASURED live).
func (s *PlatformTopologyService) Register(ctx context.Context, req *RegisterPlatformRequest) error {
	if req == nil {
		return errors.New("centreon: nil RegisterPlatformRequest")
	}
	return s.client.post(ctx, platformTopologyPath, req, nil)
}

// Delete removes the platform with the given platform ID from the topology.
//
// When the platform is linked to a monitoring server (MonitoringServerID is not
// 0), Centreon deletes that monitoring server and its configuration too.
//
// The children of the platform move to the top level platform. When the platform is
// itself the top level one (normally the central; it is the Source of no edge),
// every other platform is removed from the topology with it.
//
// An ID that does not exist is an *APIError with HTTP 403, not 404, so it looks
// the same as a missing permission.
func (s *PlatformTopologyService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf(platformTopologyPath+"/%d", id))
}
