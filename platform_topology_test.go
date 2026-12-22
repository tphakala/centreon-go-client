package centreon

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
)

const platformTopologyTestPath = "/centreon/api/latest/platform/topology"

func TestPlatformTopologyService_Get(t *testing.T) {
	mux, c := newTestMux(t)
	// The body Centreon Web 25.10.20 and 26.10.2 send: IDs and flags are strings,
	// and a node leaves out the metadata it has no value for.
	mux.HandleFunc("GET "+platformTopologyTestPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"graph":{"label":"centreon-topology","metadata":{"version":"1.0.0"},
			"nodes":{
				"1":{"type":"central","label":"Central","metadata":{"pending":"false","centreon-id":"7","hostname":"centreon-web","address":"127.0.0.1"}},
				"2":{"type":"poller","label":"poller-a","metadata":{"pending":"true","address":"10.0.0.5"}}},
			"edges":[{"source":"2","relation":"normal","target":"1"}]}}`)
	})

	got, err := c.PlatformTopology.Get(t.Context())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := &PlatformTopology{
		Nodes: map[int]PlatformNode{
			1: {Type: "central", Label: "Central", Metadata: PlatformNodeMetadata{
				MonitoringServerID: 7, Hostname: "centreon-web", Address: "127.0.0.1",
			}},
			2: {Type: "poller", Label: "poller-a", Metadata: PlatformNodeMetadata{
				Pending: true, Address: "10.0.0.5",
			}},
		},
		Edges: []PlatformEdge{{Source: 2, Relation: "normal", Target: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Get = %+v, want %+v", got, want)
	}
}

func TestPlatformTopologyService_GetEmpty(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("GET "+platformTopologyTestPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "No Platform Topology found."})
	})

	_, err := c.PlatformTopology.Get(t.Context())
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("Get error = %v, want an *APIError with HTTP 404", err)
	}
	if IsRouteNotFound(err) {
		t.Error("IsRouteNotFound = true for an empty topology, want false")
	}
}

func TestPlatformTopologyService_Register(t *testing.T) {
	tests := []struct {
		name string
		req  RegisterPlatformRequest
		want map[string]any
	}{
		{
			name: "all fields",
			req: RegisterPlatformRequest{
				Name: "poller-a", Type: "poller", Address: "10.0.0.5",
				ParentAddress: new("127.0.0.1"), Hostname: "poller-a.example.com",
			},
			want: map[string]any{
				"name": "poller-a", "type": "poller", "address": "10.0.0.5",
				"parent_address": "127.0.0.1", "hostname": "poller-a.example.com",
			},
		},
		{
			// Centreon answers HTTP 500 when the parent_address key is missing.
			name: "no parent and no hostname",
			req:  RegisterPlatformRequest{Name: "central", Type: "central", Address: "10.0.0.1"},
			want: map[string]any{
				"name": "central", "type": "central", "address": "10.0.0.1", "parent_address": nil,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, c := newTestMux(t)
			var got map[string]any
			mux.HandleFunc("POST "+platformTopologyTestPath, func(w http.ResponseWriter, r *http.Request) {
				got = decodeBody(t, r)
				w.WriteHeader(http.StatusCreated) // no body, as the server answers
			})

			if err := c.PlatformTopology.Register(t.Context(), &tt.req); err != nil {
				t.Fatalf("Register: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("body = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlatformTopologyService_Delete(t *testing.T) {
	mux, c := newTestMux(t)
	mux.HandleFunc("DELETE "+platformTopologyTestPath+"/2", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	// The server answers HTTP 403 without a body to an ID it does not know.
	mux.HandleFunc("DELETE "+platformTopologyTestPath+"/3", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	if err := c.PlatformTopology.Delete(t.Context(), 2); err != nil {
		t.Errorf("Delete(2): %v", err)
	}
	err := c.PlatformTopology.Delete(t.Context(), 3)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.HTTPStatus != http.StatusForbidden {
		t.Errorf("Delete(3) error = %v, want an *APIError with HTTP 403", err)
	}
}
