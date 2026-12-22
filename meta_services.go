package centreon

import (
	"context"
	"fmt"
	"iter"
)

// MetaService is the configuration of a Centreon meta-service: a virtual
// service whose value is computed from the metrics of other services.
//
// Pointer fields are nil when the API returns JSON null. The API also returns
// an empty string for some unset fields, so check for both.
type MetaService struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	IsActivated bool   `json:"is_activated"`
	// Output is the format of the output text, for example "avg %s".
	Output *string `json:"output"`
	// CalculationType is "average", "minimum", "maximum" or "sum".
	CalculationType string `json:"calculation_type"`
	// DataSourceType is "gauge", "counter", "derive" or "absolute".
	DataSourceType string `json:"data_source_type"`
	// MetaSelectMode is 1 when the metrics are picked from a list, and 2 when
	// they are the metrics named Metric on the services whose description
	// matches the SQL LIKE pattern in RegexpString
	// (MetaServiceMetricRepositoryRDB.php:221-224, Centreon Web 25.10.20).
	MetaSelectMode int     `json:"meta_select_mode"`
	RegexpString   *string `json:"regexp_string"`
	Metric         *string `json:"metric"`
	// Warning and Critical are the thresholds, sent as strings, for example "100".
	Warning  *string `json:"warning"`
	Critical *string `json:"critical"`
}

// MetaServiceService provides read-only access to meta-service configuration.
// The Centreon Web v2 API has no write route for it.
type MetaServiceService struct {
	client *Client
}

// List returns a paginated list of meta-services.
func (s *MetaServiceService) List(ctx context.Context, opts ...ListOption) (*ListResponse[MetaService], error) {
	var resp ListResponse[MetaService]
	err := s.client.list(ctx, "/configuration/metaservices", opts, &resp)
	return &resp, err
}

// All returns an iterator over all meta-services.
func (s *MetaServiceService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*MetaService, error] {
	return all(ctx, s.List, opts)
}

// Get returns the meta-service with the given ID.
func (s *MetaServiceService) Get(ctx context.Context, id int) (*MetaService, error) {
	// Unlike the other per-id routes, this one wraps the object in "result".
	var body struct {
		Result MetaService `json:"result"`
	}
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/metaservices/%d", id), &body); err != nil {
		return nil, err
	}
	return &body.Result, nil
}
