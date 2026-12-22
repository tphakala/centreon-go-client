package centreon

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestNilRequestGuards checks that every write method taking a pointer request
// returns an error for a nil request instead of panicking, and sends nothing.
func TestNilRequestGuards(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))

	tests := []struct {
		name string
		call func(context.Context) error
	}{
		{"Acknowledgements.CreateForHost", func(ctx context.Context) error {
			return c.Acknowledgements.CreateForHost(ctx, 1, nil)
		}},
		{"Acknowledgements.CreateForService", func(ctx context.Context) error {
			return c.Acknowledgements.CreateForService(ctx, 1, 2, nil)
		}},
		{"AdditionalConnectorConfigurations.Create", func(ctx context.Context) error {
			_, err := c.AdditionalConnectorConfigurations.Create(ctx, nil)
			return err
		}},
		{"AdditionalConnectorConfigurations.Update", func(ctx context.Context) error {
			return c.AdditionalConnectorConfigurations.Update(ctx, 1, nil)
		}},
		{"AgentConfigurations.Create", func(ctx context.Context) error {
			_, err := c.AgentConfigurations.Create(ctx, nil)
			return err
		}},
		{"AgentConfigurations.Update", func(ctx context.Context) error {
			return c.AgentConfigurations.Update(ctx, 1, nil)
		}},
		{"Authentication.UpdateLocal", func(ctx context.Context) error {
			return c.Authentication.UpdateLocal(ctx, nil)
		}},
		{"Authentication.UpdateOpenID", func(ctx context.Context) error {
			return c.Authentication.UpdateOpenID(ctx, nil)
		}},
		{"Authentication.UpdateSAML", func(ctx context.Context) error {
			return c.Authentication.UpdateSAML(ctx, nil)
		}},
		{"Authentication.UpdateWebSSO", func(ctx context.Context) error {
			return c.Authentication.UpdateWebSSO(ctx, nil)
		}},
		{"Commands.Update", func(ctx context.Context) error {
			_, err := c.Commands.Update(ctx, 1, nil)
			return err
		}},
		{"CurrentUser.UpdateParameters", func(ctx context.Context) error {
			return c.CurrentUser.UpdateParameters(ctx, nil)
		}},
		{"Dashboards.Create", func(ctx context.Context) error {
			_, err := c.Dashboards.Create(ctx, nil)
			return err
		}},
		{"Dashboards.Update", func(ctx context.Context) error {
			return c.Dashboards.Update(ctx, 1, nil)
		}},
		{"Dashboards.UpdateShares", func(ctx context.Context) error {
			return c.Dashboards.UpdateShares(ctx, 1, nil)
		}},
		{"Downtimes.CreateForHost", func(ctx context.Context) error {
			return c.Downtimes.CreateForHost(ctx, 1, nil)
		}},
		{"Downtimes.CreateForService", func(ctx context.Context) error {
			return c.Downtimes.CreateForService(ctx, 1, 2, nil)
		}},
		{"Hosts.Create", func(ctx context.Context) error {
			_, err := c.Hosts.Create(ctx, nil)
			return err
		}},
		{"Hosts.Update", func(ctx context.Context) error {
			return c.Hosts.Update(ctx, 1, nil)
		}},
		{"Medias.Create", func(ctx context.Context) error {
			_, err := c.Medias.Create(ctx, nil)
			return err
		}},
		{"Operations.Acknowledge", func(ctx context.Context) error {
			return c.Operations.Acknowledge(ctx, nil)
		}},
		{"Operations.Disacknowledge", func(ctx context.Context) error {
			return c.Operations.Disacknowledge(ctx, nil)
		}},
		{"Operations.Downtime", func(ctx context.Context) error {
			return c.Operations.Downtime(ctx, nil)
		}},
		{"Operations.Check", func(ctx context.Context) error {
			return c.Operations.Check(ctx, nil)
		}},
		{"Operations.Submit", func(ctx context.Context) error {
			return c.Operations.Submit(ctx, nil)
		}},
		{"Operations.Comment", func(ctx context.Context) error {
			return c.Operations.Comment(ctx, nil)
		}},
		{"Notifications.Create", func(ctx context.Context) error {
			_, err := c.Notifications.Create(ctx, nil)
			return err
		}},
		{"Notifications.Update", func(ctx context.Context) error {
			return c.Notifications.Update(ctx, 1, nil)
		}},
		{"PlatformTopology.Register", func(ctx context.Context) error {
			return c.PlatformTopology.Register(ctx, nil)
		}},
		{"Proxy.Update", func(ctx context.Context) error {
			return c.Proxy.Update(ctx, nil)
		}},
		{"ResourceAccessRules.Create", func(ctx context.Context) error {
			_, err := c.ResourceAccessRules.Create(ctx, nil)
			return err
		}},
		{"ResourceAccessRules.Update", func(ctx context.Context) error {
			return c.ResourceAccessRules.Update(ctx, 1, nil)
		}},
		{"Services.Create", func(ctx context.Context) error {
			_, err := c.Services.Create(ctx, nil)
			return err
		}},
		{"Services.Update", func(ctx context.Context) error {
			return c.Services.Update(ctx, 1, nil)
		}},
		{"TimePeriods.Create", func(ctx context.Context) error {
			_, err := c.TimePeriods.Create(ctx, nil)
			return err
		}},
		{"TimePeriods.Update", func(ctx context.Context) error {
			return c.TimePeriods.Update(ctx, 1, nil)
		}},
		{"Tokens.Create", func(ctx context.Context) error {
			_, err := c.Tokens.Create(ctx, nil)
			return err
		}},
		{"Vault.Update", func(ctx context.Context) error {
			return c.Vault.Update(ctx, nil)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call(t.Context())
			if err == nil {
				t.Fatal("expected an error for a nil request, got nil")
			}
			if !strings.HasPrefix(err.Error(), "centreon: nil ") {
				t.Errorf("error = %q, want a %q prefix", err, "centreon: nil ")
			}
		})
	}
}
