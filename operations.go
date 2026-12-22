package centreon

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// ParentRef identifies a parent host for a service resource. Only ID is sent
// on the wire because the monitoring endpoints reject additional fields in the
// parent object (e.g. "type" or nested "parent").
type ParentRef struct {
	ID int `json:"id"`
}

// ResourceRef identifies a monitoring resource.
type ResourceRef struct {
	Type string `json:"type"` // "host", "service" or "metaservice"
	ID   int    `json:"id"`
	// Parent is the host of a service. Leave it nil for a host or a meta-service.
	Parent *ParentRef `json:"parent"`
}

// AcknowledgeRequest is the request body for acknowledging resources.
type AcknowledgeRequest struct {
	Resources           []ResourceRef
	Comment             string
	IsNotifyContacts    bool
	IsPersistentComment bool
	IsSticky            bool

	// WithServices also acknowledges the services of each host in Resources. Nil
	// leaves the choice to the server setting monitoring_ack_svc, which is on in
	// a stock install, so nil usually acknowledges the services too. Set it to
	// new(false) to acknowledge the host alone (seen on Centreon Web 25.10.20 and
	// 26.10.2).
	WithServices *bool
	// ForceActiveChecks makes the server check the acknowledged resources at
	// once. Nil leaves the choice to the server setting
	// monitoring_ack_active_checks, which is on in a stock install too.
	ForceActiveChecks *bool
}

// DisacknowledgeRequest is the request body for removing the acknowledgements of
// resources.
type DisacknowledgeRequest struct {
	Resources []ResourceRef
	// WithServices also removes the acknowledgements of the services of each host
	// in Resources.
	WithServices bool
}

// DowntimeRequest is the request body for scheduling downtime on resources.
type DowntimeRequest struct {
	Resources []ResourceRef
	Comment   string
	StartTime time.Time
	EndTime   time.Time
	Fixed     bool
	Duration  int
	// WithServices also schedules the downtime on the services of each host in
	// Resources.
	WithServices bool
}

// CheckRequest is the request body for forcing checks on resources.
type CheckRequest struct {
	Resources []ResourceRef
}

// SubmitResource is a single resource result to submit.
type SubmitResource struct {
	Type string `json:"type"` // "host", "service" or "metaservice"
	ID   int    `json:"id"`
	// Parent is the host of a service. Leave it nil for a host or a meta-service.
	Parent   *ParentRef `json:"parent"`
	Status   int        `json:"status"`
	Output   string     `json:"output"`
	PerfData string     `json:"performance_data,omitempty"`
}

// SubmitResultRequest is the request body for submitting check results.
type SubmitResultRequest struct {
	Resources []SubmitResource `json:"resources"`
}

// CommentRequest is the request body for adding comments to resources.
type CommentRequest struct {
	Resources []ResourceRef
	Comment   string
}

// Wire-format types for JSON serialization.

type acknowledgeBody struct {
	Resources       []ResourceRef    `json:"resources"`
	Acknowledgement acknowledgeParam `json:"acknowledgement"`
}
type acknowledgeParam struct {
	Comment             string `json:"comment"`
	IsNotifyContacts    bool   `json:"is_notify_contacts"`
	IsPersistentComment bool   `json:"is_persistent_comment"`
	IsSticky            bool   `json:"is_sticky"`
	WithServices        *bool  `json:"with_services,omitempty"`
	ForceActiveChecks   *bool  `json:"force_active_checks,omitempty"`
}

type disacknowledgeBody struct {
	Resources          []ResourceRef       `json:"resources"`
	Disacknowledgement disacknowledgeParam `json:"disacknowledgement"`
}
type disacknowledgeParam struct {
	WithServices bool `json:"with_services"`
}

type downtimeBody struct {
	Resources []ResourceRef `json:"resources"`
	Downtime  downtimeParam `json:"downtime"`
}
type downtimeParam struct {
	Comment      string    `json:"comment"`
	StartTime    time.Time `json:"start_time"`
	EndTime      time.Time `json:"end_time"`
	IsFixed      bool      `json:"is_fixed"`
	Duration     int       `json:"duration"`
	WithServices bool      `json:"with_services,omitempty"`
}

type checkBody struct {
	Resources []ResourceRef `json:"resources"`
	Check     checkParam    `json:"check"`
}
type checkParam struct {
	IsForced bool `json:"is_forced"`
}

type commentResource struct {
	Type    string     `json:"type"`
	ID      int        `json:"id"`
	Parent  *ParentRef `json:"parent"`
	Comment string     `json:"comment"`
	Date    time.Time  `json:"date"`
}
type commentBody struct {
	Resources []commentResource `json:"resources"`
}

// OperationsService provides monitoring operations (acknowledge,
// disacknowledge, downtime, check, submit, comment).
//
// For a user who is not an administrator, Acknowledge, Disacknowledge and Downtime
// skip a resource the user may not change, and ignore WithServices when the user
// may not act on services. Neither is an error
// (AcknowledgementController.php:708-727 and :768-785, DowntimeController.php:685-692
// in Centreon Web 25.10.20; NOT MEASURED live).
type OperationsService struct {
	client *Client
}

// Acknowledge acknowledges one or more resources. For a host, the server usually
// acknowledges its services too; see AcknowledgeRequest.WithServices. The server
// skips a resource it cannot acknowledge, for example one that does not exist,
// and still reports success (seen on Centreon Web 25.10.20 and 26.10.2). A nil
// Resources is normalized to an empty array: the endpoint rejects a null resources with HTTP 500
// ("[resources] NULL value found, but an array is required") and accepts an
// empty array as a no-op (HTTP 204). The wire body is a fresh struct, so req is
// not mutated.
func (s *OperationsService) Acknowledge(ctx context.Context, req *AcknowledgeRequest) error {
	if req == nil {
		return errors.New("centreon: nil AcknowledgeRequest")
	}
	body := acknowledgeBody{
		Resources: nilToEmpty(req.Resources),
		Acknowledgement: acknowledgeParam{
			Comment:             req.Comment,
			IsNotifyContacts:    req.IsNotifyContacts,
			IsPersistentComment: req.IsPersistentComment,
			IsSticky:            req.IsSticky,
			WithServices:        req.WithServices,
			ForceActiveChecks:   req.ForceActiveChecks,
		},
	}
	return s.client.post(ctx, "/monitoring/resources/acknowledge", body, nil)
}

// Disacknowledge removes the acknowledgements of one or more resources. The
// server skips a resource that does not exist and handles the rest, so a nil
// error does not prove that an acknowledgement was removed. For an administrator,
// a type the server does not know is an *APIError with HTTP 500 (seen on Centreon
// Web 25.10.20 and 26.10.2). A nil Resources is normalized to an empty array (see
// Acknowledge).
func (s *OperationsService) Disacknowledge(ctx context.Context, req *DisacknowledgeRequest) error {
	if req == nil {
		return errors.New("centreon: nil DisacknowledgeRequest")
	}
	body := disacknowledgeBody{
		Resources:          nilToEmpty(req.Resources),
		Disacknowledgement: disacknowledgeParam{WithServices: req.WithServices},
	}
	return s.client.do(ctx, http.MethodDelete, "/monitoring/resources/acknowledgements", body, nil)
}

// Downtime schedules downtime for one or more resources. A nil Resources is
// normalized to an empty array (the endpoint rejects a null resources with HTTP
// 500; see Acknowledge). StartTime and EndTime are truncated to whole seconds:
// this endpoint accepts a fractional second, but the per-host and per-service
// downtime endpoints (DowntimeService.CreateForHost/CreateForService) reject
// them with HTTP 500, so normalizing here keeps all downtime-scheduling paths
// consistent. The wire body is a fresh struct, so req is not mutated.
func (s *OperationsService) Downtime(ctx context.Context, req *DowntimeRequest) error {
	if req == nil {
		return errors.New("centreon: nil DowntimeRequest")
	}
	body := downtimeBody{
		Resources: nilToEmpty(req.Resources),
		Downtime: downtimeParam{
			Comment:   req.Comment,
			StartTime: req.StartTime.Truncate(time.Second),
			EndTime:   req.EndTime.Truncate(time.Second),
			IsFixed:   req.Fixed,
			Duration:  req.Duration,

			WithServices: req.WithServices,
		},
	}
	return s.client.post(ctx, "/monitoring/resources/downtime", body, nil)
}

// Check forces an immediate check for one or more resources. A nil Resources is
// normalized to an empty array (the endpoint rejects a null resources with HTTP
// 500; see Acknowledge).
func (s *OperationsService) Check(ctx context.Context, req *CheckRequest) error {
	if req == nil {
		return errors.New("centreon: nil CheckRequest")
	}
	body := checkBody{
		Resources: nilToEmpty(req.Resources),
		Check:     checkParam{IsForced: true},
	}
	return s.client.post(ctx, "/monitoring/resources/check", body, nil)
}

// Submit submits passive check results for one or more resources. A nil Resources
// is normalized to an empty array (the endpoint rejects a null resources with
// HTTP 500; see Acknowledge). Normalization is applied to a copy so the caller's
// request struct is left unmodified.
func (s *OperationsService) Submit(ctx context.Context, req *SubmitResultRequest) error {
	if req == nil {
		return errors.New("centreon: nil SubmitResultRequest")
	}
	body := *req
	body.Resources = nilToEmpty(body.Resources)
	return s.client.post(ctx, "/monitoring/resources/submit", &body, nil)
}

// Comment adds a comment to one or more resources.
func (s *OperationsService) Comment(ctx context.Context, req *CommentRequest) error {
	if req == nil {
		return errors.New("centreon: nil CommentRequest")
	}
	// Truncate to whole seconds, matching the downtime-scheduling paths. This
	// endpoint accepts a fractional second, but the per-host and per-service
	// downtime endpoints do not; normalizing the comment date keeps them
	// consistent.
	now := time.Now().Truncate(time.Second)
	resources := make([]commentResource, len(req.Resources))
	for i, r := range req.Resources {
		resources[i] = commentResource{
			Type:    r.Type,
			ID:      r.ID,
			Parent:  r.Parent,
			Comment: req.Comment,
			Date:    now,
		}
	}
	return s.client.post(ctx, "/monitoring/resources/comments", commentBody{Resources: resources}, nil)
}
