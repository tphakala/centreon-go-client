package centreon

import (
	"context"
	"iter"
)

// MonitoringCategory is a host or service category in use on a monitored
// resource.
type MonitoringCategory struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// MonitoringHostGroup is a host group that contains a monitored host.
type MonitoringHostGroup struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// MonitoringServiceGroup is a service group that contains a monitored service.
type MonitoringServiceGroup struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// MonitoringSeverity is a host or service severity known to the monitoring
// engine.
type MonitoringSeverity struct {
	ID    int                    `json:"id"`
	Name  string                 `json:"name"`
	Level int                    `json:"level"`
	Type  string                 `json:"type"` // "host" or "service"
	Icon  MonitoringSeverityIcon `json:"icon"`
}

// MonitoringSeverityIcon is the icon of a MonitoringSeverity.
type MonitoringSeverityIcon struct {
	ID int `json:"id"`
	// Name is empty when the server sends null.
	Name string `json:"name"`
	// URL is relative to Centreon's media directory, for example "dir/icon.png".
	URL string `json:"url"`
}

// MonitoringServiceName is a distinct name among the monitored services.
type MonitoringServiceName struct {
	Name string `json:"name"`
}

// MonitoringLookupService provides read-only access to one of the real-time
// lookup lists. Client has one field per list, for example
// Client.MonitoringHostGroups. Filters such as WithHostGroupNames and
// WithHostSeverityNames take the names of categories, groups and severities.
//
// IDs are the configuration IDs. A category, group or severity is listed only
// when a monitored resource uses it. WithSearch takes the fields "name" and
// "id", and only "name" for Client.MonitoringServiceNames. A field the endpoint
// does not know gives an *APIError with HTTP 500. All of this was seen on
// Centreon Web 25.10.20 and 26.10.2.
//
// A severity without an icon is not listed either
// (DbReadSeverityRepository.php, Centreon Web 25.10.20).
type MonitoringLookupService[T any] struct {
	client *Client
	path   string
}

// List returns one page of the lookup list.
func (s *MonitoringLookupService[T]) List(ctx context.Context, opts ...ListOption) (*ListResponse[T], error) {
	var resp ListResponse[T]
	err := s.client.list(ctx, s.path, opts, &resp)
	return &resp, err
}

// All returns an iterator over the whole lookup list.
func (s *MonitoringLookupService[T]) All(ctx context.Context, opts ...ListOption) iter.Seq2[*T, error] {
	return all(ctx, s.List, opts)
}
