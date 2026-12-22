package centreon

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
)

// ResourceStatus represents the monitoring status of a resource.
type ResourceStatus struct {
	Code         int    `json:"code"`
	Name         string `json:"name"`
	SeverityCode int    `json:"severity_code"`
}

// MonitoringResourceParent represents the parent resource (typically a host for a service).
type MonitoringResourceParent struct {
	ID     int            `json:"id"`
	Name   string         `json:"name"`
	Type   string         `json:"type"`
	Status ResourceStatus `json:"status"`
}

// MonitoringResource represents a unified monitoring resource (host, service or
// meta-service).
type MonitoringResource struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"` // "host", "service" or "metaservice"
	Alias string `json:"alias,omitzero"`
	FQDN  string `json:"fqdn,omitzero"`
	// HostID is the host's own ID on a host row and the parent host's ID on a
	// service row. On a metaservice row List returns the ID of an internal
	// Centreon service here, not a host ID (seen on Centreon Web 25.10.20 and
	// 26.10.2), so ignore it and use ID. GetMetaService leaves it zero.
	HostID               int                       `json:"host_id,omitzero"`
	ServiceID            int                       `json:"service_id,omitzero"`
	MonitoringServerName string                    `json:"monitoring_server_name,omitzero"`
	Parent               *MonitoringResourceParent `json:"parent"`
	Status               ResourceStatus            `json:"status"`
	IsInDowntime         bool                      `json:"is_in_downtime"`
	IsAcknowledged       bool                      `json:"is_acknowledged"`
	IsInFlapping         bool                      `json:"is_in_flapping"`
	Information          string                    `json:"information,omitzero"`
	Tries                string                    `json:"tries,omitzero"`
	Duration             string                    `json:"duration,omitzero"`
	// LastCheck on /monitoring/resources is a humanized elapsed string (e.g.
	// "1h 6m"), not an RFC3339 timestamp, matching this file's convention of
	// modeling realtime timestamps as strings.
	LastCheck               string  `json:"last_check,omitzero"`
	LastStatusChange        string  `json:"last_status_change,omitzero"`
	PerformanceData         *string `json:"performance_data"`
	HasActiveChecksEnabled  bool    `json:"has_active_checks_enabled"`
	HasPassiveChecksEnabled bool    `json:"has_passive_checks_enabled"`
	NotificationEnabled     bool    `json:"is_notification_enabled"`

	// Severity and Icon are objects, or nil when the server sends null or
	// nothing. They are raw JSON because they were added before a populated
	// object had been seen, and changing the type would break callers. The
	// pointer (rather than a bare json.RawMessage) keeps MonitoringResource
	// comparable.
	//
	// Severity holds id, name, level, type (the number 0 for a service, 1 for a
	// host) and icon. Its id is internal to the monitoring database, not the
	// configuration ID that MonitoringHostSeverities and
	// MonitoringServiceSeverities return (seen on Centreon Web 25.10.20 and
	// 26.10.2). A populated Icon has not been seen.
	Severity *json.RawMessage `json:"severity"`
	Icon     *json.RawMessage `json:"icon"`
}

// MonitoringResourceService provides access to the unified monitoring resources endpoint.
type MonitoringResourceService struct {
	client *Client
}

// List returns a paginated list of monitoring resources.
func (s *MonitoringResourceService) List(ctx context.Context, opts ...ListOption) (*ListResponse[MonitoringResource], error) {
	var resp ListResponse[MonitoringResource]
	err := s.client.list(ctx, "/monitoring/resources", opts, &resp)
	return &resp, err
}

// All returns an iterator over all monitoring resources.
func (s *MonitoringResourceService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*MonitoringResource, error] {
	return all(ctx, s.List, opts)
}

// MonitoringResourceCount is the result of MonitoringResourceService.Count.
type MonitoringResourceCount struct {
	// Count is the number of resources that match the filters.
	Count int `json:"count"`
	// Total is the number of all resources the user can see.
	Total int `json:"total"`
}

// Count returns how many monitoring resources match the filters, without
// fetching them. It takes the same options as List. WithPage, WithLimit and
// WithSort do not change a count, so they are ignored.
//
// The count is always exact. Centreon also has a faster mode, but it stops
// counting at 1000, so Count does not use it. By Centreon's own estimate an
// exact count with a free-text search can take 10 to 15 seconds
// (DbReadResourceRepository.php:55-62, Centreon Web 25.10.20).
//
// As with List, Centreon ignores a search on a field it does not know, and the
// count then covers every resource. A type it does not know gives an *APIError
// with HTTP 500 (seen on Centreon Web 25.10.20 and 26.10.2).
func (s *MonitoringResourceService) Count(ctx context.Context, opts ...ListOption) (*MonitoringResourceCount, error) {
	o := applyOptions(opts)
	o.Page, o.Limit, o.SortBy = 0, 0, nil
	q, err := o.queryParams()
	if err != nil {
		return nil, err
	}
	// Both parameters are required; Centreon answers HTTP 422 without them.
	if !q.Has("search") {
		q.Set("search", "{}")
	}
	q.Set("all_pages", "true")

	var resp struct {
		Count int  `json:"count"`
		Meta  Meta `json:"meta"`
	}
	if err := s.client.get(ctx, "/monitoring/resources/count?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	return &MonitoringResourceCount{Count: resp.Count, Total: resp.Meta.Total}, nil
}

// monitoringResourceDetail is the wire shape of the per-id detail endpoints
// GET /monitoring/resources/hosts/{id}, .../services/{sid} and
// /monitoring/resources/metaservices/{id}. On Centreon 25.10.x the detail body
// differs from the list payload: it sends "in_downtime" and "acknowledged" (not
// "is_in_downtime"/"is_acknowledged"), "flapping", "active_checks" and
// "passive_checks" (not "is_in_flapping" and "has_..._checks_enabled"), and
// omits "host_id", "service_id", and "is_notification_enabled" at the top level.
// For hosts and services the caller fills HostID and ServiceID from the request
// arguments. "last_check" is left out on purpose: it is a timestamp here, while
// the list sends elapsed time such as "1h 6m" under the same name.
type monitoringResourceDetail struct {
	ID                   int                       `json:"id"`
	Name                 string                    `json:"name"`
	Type                 string                    `json:"type"`
	Alias                string                    `json:"alias"`
	FQDN                 string                    `json:"fqdn"`
	MonitoringServerName string                    `json:"monitoring_server_name"`
	Parent               *MonitoringResourceParent `json:"parent"`
	Status               ResourceStatus            `json:"status"`
	InDowntime           bool                      `json:"in_downtime"`
	Acknowledged         bool                      `json:"acknowledged"`
	Information          string                    `json:"information"`
	Tries                string                    `json:"tries"`
	LastStatusChange     string                    `json:"last_status_change"`
	Flapping             bool                      `json:"flapping"`
	ActiveChecks         bool                      `json:"active_checks"`
	PassiveChecks        bool                      `json:"passive_checks"`
	Duration             string                    `json:"duration"`
	PerformanceData      *string                   `json:"performance_data"`
}

// toResource maps a decoded detail payload onto a MonitoringResource. HostID and
// ServiceID are left zero here; for hosts and services the caller sets them from
// the request arguments because the detail endpoint omits them at the top level.
func (d *monitoringResourceDetail) toResource() *MonitoringResource {
	return &MonitoringResource{
		ID:                   d.ID,
		Name:                 d.Name,
		Type:                 d.Type,
		Alias:                d.Alias,
		FQDN:                 d.FQDN,
		MonitoringServerName: d.MonitoringServerName,
		Parent:               d.Parent,
		Status:               d.Status,
		IsInDowntime:         d.InDowntime,
		IsAcknowledged:       d.Acknowledged,
		Information:          d.Information,
		Tries:                d.Tries,
		LastStatusChange:     d.LastStatusChange,
		IsInFlapping:         d.Flapping,
		Duration:             d.Duration,
		PerformanceData:      d.PerformanceData,

		HasActiveChecksEnabled:  d.ActiveChecks,
		HasPassiveChecksEnabled: d.PassiveChecks,
	}
}

// GetHost returns the monitoring resource for a specific host.
//
// On Centreon 25.10.x the per-id detail endpoint returns a different top-level
// JSON shape than List: it sends "in_downtime" and "acknowledged" (mapped here
// to IsInDowntime and IsAcknowledged) and omits "host_id" and
// "is_notification_enabled". HostID is therefore populated from the hostID
// argument. NotificationEnabled is not reported by this endpoint and stays
// false, and LastCheck stays empty because the endpoint sends it in another
// format; use List when either is needed.
func (s *MonitoringResourceService) GetHost(ctx context.Context, hostID int) (*MonitoringResource, error) {
	var detail monitoringResourceDetail
	if err := s.client.get(ctx, fmt.Sprintf("/monitoring/resources/hosts/%d", hostID), &detail); err != nil {
		return nil, err
	}
	res := detail.toResource()
	res.HostID = hostID
	return res, nil
}

// GetService returns the monitoring resource for a specific service on a host.
//
// See GetHost for the detail-endpoint caveats. HostID and ServiceID are
// populated from the hostID and serviceID arguments because the detail body
// omits them at the top level, and NotificationEnabled stays false because the
// endpoint does not report it.
func (s *MonitoringResourceService) GetService(ctx context.Context, hostID, serviceID int) (*MonitoringResource, error) {
	var detail monitoringResourceDetail
	if err := s.client.get(ctx, fmt.Sprintf("/monitoring/resources/hosts/%d/services/%d", hostID, serviceID), &detail); err != nil {
		return nil, err
	}
	res := detail.toResource()
	res.HostID = hostID
	res.ServiceID = serviceID
	return res, nil
}

// GetMetaService returns the monitoring resource for a specific meta-service.
//
// See GetHost for the detail-endpoint caveats. HostID and ServiceID stay zero
// and Parent stays nil, because a meta-service has no host.
func (s *MonitoringResourceService) GetMetaService(ctx context.Context, metaID int) (*MonitoringResource, error) {
	var detail monitoringResourceDetail
	if err := s.client.get(ctx, fmt.Sprintf("/monitoring/resources/metaservices/%d", metaID), &detail); err != nil {
		return nil, err
	}
	return detail.toResource(), nil
}

// The With* filters below apply to MonitoringResourceService.List, All and
// Count. The parameter names were checked on Centreon Web 25.10.20 and 26.10.2,
// and the allowed values are those of FindResourcesRequestValidator.php:87-111
// in both versions. A type, status, status type or state outside them gives an
// *APIError with HTTP 500.

// WithResourceTypes filters monitoring resources by type. It emits the "types"
// query parameter. Allowed values: host, service, metaservice.
func WithResourceTypes(types ...string) ListOption {
	return WithArrayFilter("types", types...)
}

// WithStatuses filters monitoring resources by status. It emits the "statuses"
// query parameter. Allowed values: OK, UP, WARNING, DOWN, CRITICAL,
// UNREACHABLE, UNKNOWN, PENDING.
func WithStatuses(statuses ...string) ListOption {
	return WithArrayFilter("statuses", statuses...)
}

// WithStatusTypes filters monitoring resources by status type. It emits the
// "status_types" query parameter. Allowed values: hard, soft.
func WithStatusTypes(statusTypes ...string) ListOption {
	return WithArrayFilter("status_types", statusTypes...)
}

// WithStates filters monitoring resources by state. It emits the "states" query
// parameter. Allowed values: unhandled_problems, resources_problems,
// in_downtime, acknowledged, in_flapping. For resources in any state, leave the
// option out.
func WithStates(states ...string) ListOption {
	return WithArrayFilter("states", states...)
}

// WithHostGroupNames filters monitoring resources by host group name. It emits
// the "hostgroup_names" query parameter. Services match through their host.
func WithHostGroupNames(names ...string) ListOption {
	return WithArrayFilter("hostgroup_names", names...)
}

// WithServiceGroupNames filters monitoring resources by service group name. It
// emits the "servicegroup_names" query parameter.
func WithServiceGroupNames(names ...string) ListOption {
	return WithArrayFilter("servicegroup_names", names...)
}

// WithHostCategoryNames filters monitoring resources by host category name. It
// emits the "host_category_names" query parameter. Services match through their
// host.
func WithHostCategoryNames(names ...string) ListOption {
	return WithArrayFilter("host_category_names", names...)
}

// WithServiceCategoryNames filters monitoring resources by service category
// name. It emits the "service_category_names" query parameter.
func WithServiceCategoryNames(names ...string) ListOption {
	return WithArrayFilter("service_category_names", names...)
}

// WithHostSeverityNames filters monitoring resources by host severity name. It
// emits the "host_severity_names" query parameter. Services match through their
// host.
func WithHostSeverityNames(names ...string) ListOption {
	return WithArrayFilter("host_severity_names", names...)
}

// WithServiceSeverityNames filters monitoring resources by service severity
// name. It emits the "service_severity_names" query parameter.
func WithServiceSeverityNames(names ...string) ListOption {
	return WithArrayFilter("service_severity_names", names...)
}

// WithMonitoringServerNames filters monitoring resources by monitoring server
// (poller) name. It emits the "monitoring_server_names" query parameter.
func WithMonitoringServerNames(names ...string) ListOption {
	return WithArrayFilter("monitoring_server_names", names...)
}
