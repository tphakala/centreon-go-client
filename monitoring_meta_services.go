package centreon

import (
	"context"
	"fmt"
)

// MetaServiceMetric is a metric attached to a meta-service.
type MetaServiceMetric struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"`
	// Value is the metric's current value. Centreon casts it to a float
	// (MetaServiceMetricFactoryRdb.php:48, Centreon Web 25.10.20), so a metric
	// without a current value reads as 0.
	Value float64 `json:"value"`
	// Resource is the service the metric belongs to. Its Parent is the host.
	Resource MetaServiceMetricResource `json:"resource"`
}

// MetaServiceMetricResource identifies the service a MetaServiceMetric belongs
// to, or that service's host. The API sends the full resource object here but
// fills only these fields.
type MetaServiceMetricResource struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // "service", or "host" for the parent
	// Parent is the host of a service, and nil on the host itself.
	Parent *MetaServiceMetricResource `json:"parent"`
}

// MonitoringMetaServiceService provides access to the real-time meta-service
// endpoints. To list live meta-services and their status, use
// MonitoringResourceService.List with WithResourceTypes("metaservice").
type MonitoringMetaServiceService struct {
	client *Client
}

// Metrics returns one page of the metrics attached to a meta-service. Unlike
// MonitoringServiceService.Metrics, this endpoint is paginated. A metric that is
// disabled in the meta-service's own list is returned too, and nothing in the
// row marks it as disabled.
//
// Rows are sorted by metric ID unless opts has a WithSort. Centreon's own order
// is by metric name alone (MetaServiceMetricRepositoryRDB.php:149 and :230,
// Centreon Web 25.10.20 and 26.10.2), and metrics of different services often
// share a name, so rows could repeat or go missing between pages.
//
// WithSearch does not work here: Centreon answers any search with an *APIError
// carrying HTTP 500, so filter the rows on the client side. A meta-service ID
// that does not exist also gives HTTP 500, not 404. All of this was seen on
// Centreon Web 25.10.20 and 26.10.2.
func (s *MonitoringMetaServiceService) Metrics(ctx context.Context, metaID int, opts ...ListOption) (*ListResponse[MetaServiceMetric], error) {
	// Prepended, so a WithSort from the caller replaces it.
	opts = append([]ListOption{WithSort(map[string]string{"id": "ASC"})}, opts...)
	var resp ListResponse[MetaServiceMetric]
	err := s.client.list(ctx, fmt.Sprintf("/monitoring/metaservices/%d/metrics", metaID), opts, &resp)
	return &resp, err
}

// Timeline returns a paginated list of timeline events for a given meta-service.
func (s *MonitoringMetaServiceService) Timeline(ctx context.Context, metaID int, opts ...ListOption) (*ListResponse[TimelineEvent], error) {
	var resp ListResponse[TimelineEvent]
	// The path has the singular "metaservice"; the metrics path has the plural.
	err := s.client.list(ctx, fmt.Sprintf("/monitoring/metaservice/%d/timeline", metaID), opts, &resp)
	return &resp, err
}
