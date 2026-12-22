package centreon

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// MetricHistory is the recorded history of one performance metric of a service.
type MetricHistory struct {
	// ID is the metric's ID, as in Metric.ID. It is 0 for a virtual metric.
	ID   int    `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"`
	// IsVirtual is true for a metric that Centreon computes from others by a
	// formula, instead of one the check returned.
	IsVirtual bool `json:"is_virtual"`
	// The thresholds are the current ones, not those at the time of a sample.
	// They are nil when the metric has none.
	WarningHighThreshold  *float64 `json:"warning_high_threshold"`
	WarningLowThreshold   *float64 `json:"warning_low_threshold"`
	CriticalHighThreshold *float64 `json:"critical_high_threshold"`
	CriticalLowThreshold  *float64 `json:"critical_low_threshold"`
	// Samples are in time order, at a fixed step.
	Samples []MetricSample `json:"samples"`
}

// MetricSample is one point of a MetricHistory.
type MetricSample struct {
	Time time.Time `json:"time"`
	// Value is nil when Centreon recorded nothing for this step.
	Value *float64 `json:"value"`
}

// metricGraph is the part of the graph data body that MetricHistory reads. The
// other fields style the graph or summarize the samples, rounded to two
// decimals.
type metricGraph struct {
	Metrics []metricCurve `json:"metrics"`
	Times   []string      `json:"times"` // Unix seconds, one per entry of each Data
}

type metricCurve struct {
	MetricID     int      `json:"metric_id"` // absent on a virtual metric
	Metric       string   `json:"metric"`
	Unit         string   `json:"unit"`
	Virtual      int      `json:"virtual"` // 0 or 1
	Warning      *float64 `json:"warn"`
	WarningLow   *float64 `json:"warn_low"`
	Critical     *float64 `json:"crit"`
	CriticalLow  *float64 `json:"crit_low"`
	CurveOptions struct {
		Invert string `json:"ds_invert"` // "1", "0" or null
	} `json:"ds_data"`
	Data []*float64 `json:"data"`
}

// isNegated reports whether the server multiplied the samples by -1. It does so
// for a real metric whose curve template has the invert option, to draw it below
// the axis (centreonGraphNg.class.php:1121-1123, Centreon Web 25.10.20 and
// 26.10.2, and seen on both).
func (c *metricCurve) isNegated() bool {
	return c.Virtual == 0 && c.CurveOptions.Invert == "1"
}

// samples pairs the curve's values with times and restores their sign.
func (c *metricCurve) samples(times []time.Time) ([]MetricSample, error) {
	if len(c.Data) != len(times) {
		return nil, fmt.Errorf("centreon: metric %q has %d values for %d times", c.Metric, len(c.Data), len(times))
	}
	samples := make([]MetricSample, len(times))
	for i, v := range c.Data {
		if v != nil && c.isNegated() {
			v = new(0 - *v) // not -*v, which turns 0 into a negative zero
		}
		samples[i] = MetricSample{Time: times[i], Value: v}
	}
	return samples, nil
}

// history converts the graph data into one MetricHistory per curve.
func (g *metricGraph) history() ([]MetricHistory, error) {
	times := make([]time.Time, len(g.Times))
	for i, s := range g.Times {
		sec, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("centreon: metric history time: %w", err)
		}
		times[i] = time.Unix(sec, 0).UTC()
	}

	history := make([]MetricHistory, len(g.Metrics))
	for i := range g.Metrics {
		c := &g.Metrics[i]
		samples, err := c.samples(times)
		if err != nil {
			return nil, err
		}
		history[i] = MetricHistory{
			ID:                    c.MetricID,
			Name:                  c.Metric,
			Unit:                  c.Unit,
			IsVirtual:             c.Virtual != 0,
			WarningHighThreshold:  c.Warning,
			WarningLowThreshold:   c.WarningLow,
			CriticalHighThreshold: c.Critical,
			CriticalLowThreshold:  c.CriticalLow,
			Samples:               samples,
		}
	}
	return history, nil
}

// MetricHistory returns the recorded values of the performance metrics of a
// service between start and end, without the metrics hidden in Centreon. Both
// times are sent in whole seconds, and end must fall in a later second than
// start.
//
// Centreon chooses the step between samples. For an hour it was one minute for
// a service checked every minute and five minutes for one checked every five;
// for 30 days it was two hours (seen on Centreon Web 25.10.20 and 26.10.2). Each
// value is an average over its step, so a short peak is flattened in a long
// range. The last sample can be up to one step later than end.
//
// A curve template can tell Centreon to draw a metric below the axis, as the
// stock one for traffic_in does. The API then sends its values with the opposite
// sign. MetricHistory turns them back, so they compare with
// Metric.CurrentValue and the thresholds. It cannot do that for a virtual
// metric: Centreon computes its formula from the values with the opposite sign,
// so a virtual metric that uses such a metric can be wrong (seen on Centreon Web
// 25.10.20 and 26.10.2).
//
// A service without performance data gives an empty result. Unlike Metrics, a
// host or service that does not exist gives an *APIError with HTTP 404.
func (s *MonitoringServiceService) MetricHistory(ctx context.Context, hostID, serviceID int, start, end time.Time) ([]MetricHistory, error) {
	// Centreon answers a reversed range with HTTP 200 and no samples, and reads a
	// start of 0 as the current time (seen on Centreon Web 25.10.20).
	if start.Unix() <= 0 || start.Unix() >= end.Unix() {
		return nil, errors.New("centreon: metric history start must be after 1970-01-01 and in an earlier second than end")
	}
	path := fmt.Sprintf("/monitoring/hosts/%d/services/%d/metrics/start/%d/end/%d", hostID, serviceID, start.Unix(), end.Unix())
	var graph metricGraph
	if err := s.client.get(ctx, path, &graph); err != nil {
		return nil, err
	}
	return graph.history()
}
