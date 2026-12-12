package centreon

import "context"

// AdministrationParameters is the response of GET /administration/parameters on
// Centreon Web: the global monitoring default parameters shown on the
// administration parameters page. The 25.10 fields are plain ints and bools,
// always present and never null (live-verified against 25.10.16). The two fields
// added in 26.10 are pointers, and nil means the server did not send them
// (Centreon 25.10 and earlier). Durations and intervals are in seconds.
type AdministrationParameters struct {
	MonitoringDefaultDowntimeDuration                 int  `json:"monitoring_default_downtime_duration"`
	MonitoringDefaultRefreshInterval                  int  `json:"monitoring_default_refresh_interval"`
	StatisticsDefaultRefreshInterval                  int  `json:"statistics_default_refresh_interval"`
	MonitoringDefaultAcknowledgementPersistent        bool `json:"monitoring_default_acknowledgement_persistent"`
	MonitoringDefaultAcknowledgementSticky            bool `json:"monitoring_default_acknowledgement_sticky"`
	MonitoringDefaultAcknowledgementNotify            bool `json:"monitoring_default_acknowledgement_notify"`
	MonitoringDefaultAcknowledgementWithServices      bool `json:"monitoring_default_acknowledgement_with_services"`
	MonitoringDefaultAcknowledgementForceActiveChecks bool `json:"monitoring_default_acknowledgement_force_active_checks"`
	MonitoringDefaultDowntimeFixed                    bool `json:"monitoring_default_downtime_fixed"`
	MonitoringDefaultDowntimeWithServices             bool `json:"monitoring_default_downtime_with_services"`
	IsResourceStatusFullSearchEnabled                 bool `json:"is_resource_status_full_search_enabled"`

	// IsAdditiveInheritanceEnabled and MonitoringIntervalLength are sent by
	// Centreon 26.10 and later (live 26.10.2: false and 60). The unit of
	// MonitoringIntervalLength is NOT MEASURED; it is the engine interval
	// length unit.
	IsAdditiveInheritanceEnabled *bool `json:"is_additive_inheritance_enabled"`
	MonitoringIntervalLength     *int  `json:"monitoring_interval_length"`
}

// AdministrationParametersService provides read-only access to the global
// administration parameters (GET /administration/parameters). The endpoint is
// read-only on Centreon Web 25.10.x: it is a GET-only route, so POST/PUT/PATCH/
// DELETE all return HTTP 405 (live-verified against 25.10.16). There is no update
// method.
type AdministrationParametersService struct {
	client *Client
}

// Get returns the global administration parameters.
func (s *AdministrationParametersService) Get(ctx context.Context) (*AdministrationParameters, error) {
	var result AdministrationParameters
	if err := s.client.get(ctx, "/administration/parameters", &result); err != nil {
		return nil, err
	}
	return &result, nil
}
