package centreon

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
)

const notificationsPath = "/configuration/notifications"

// NotificationEvents is a set of events, one bit each. Combine the constants
// with |. What a bit means depends on the field: Events of a hostgroup resource
// takes the NotificationHost constants, Events of a servicegroup resource and
// EventServices take the NotificationService ones. The server refuses bits the
// field does not have.
type NotificationEvents int

// Host events.
const (
	NotificationHostUp NotificationEvents = 1 << iota
	NotificationHostDown
	NotificationHostUnreachable
)

// Service events.
const (
	NotificationServiceOK NotificationEvents = 1 << iota
	NotificationServiceWarning
	NotificationServiceCritical
	NotificationServiceUnknown
)

// Notification is a row of NotificationService.List. Get returns the messages,
// the recipients and the resources, as a NotificationDetail.
type Notification struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	IsActivated bool   `json:"is_activated"`
	// UserCount is the number of contacts in NotificationDetail.Users. Members of
	// the contact groups are not counted.
	UserCount int `json:"user_count"`
	// Channels lists the channels the notification has a message for.
	Channels   []string                    `json:"channels"`
	Resources  []NotificationResourceCount `json:"resources"`
	TimePeriod NamedRef                    `json:"timeperiod"`
}

// NotificationResourceCount is how many resources of a type a notification
// watches.
type NotificationResourceCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// NotificationDetail is the full notification returned by
// NotificationService.Get. ToUpdateRequest converts it for an update.
type NotificationDetail struct {
	ID            int                    `json:"id"`
	Name          string                 `json:"name"`
	TimePeriod    NamedRef               `json:"timeperiod"`
	IsActivated   bool                   `json:"is_activated"`
	Messages      []NotificationMessage  `json:"messages"`
	Users         []NotificationUser     `json:"users"`
	ContactGroups []NamedRef             `json:"contactgroups"`
	Resources     []NotificationResource `json:"resources"`
}

// NotificationMessage is what a notification sends on one channel.
type NotificationMessage struct {
	// Channel is Email, Sms or Slack.
	Channel string `json:"channel"`
	// Subject and Message must not be empty.
	Subject string `json:"subject"`
	Message string `json:"message"`
	// FormattedMessage is the message with markup, and may be empty.
	FormattedMessage string `json:"formatted_message"`
}

// NotificationUser is a contact a notification is sent to. The API gives its
// alias, not its name.
type NotificationUser struct {
	ID    int    `json:"id"`
	Alias string `json:"alias"`
}

// NotificationResource is the set of watched resources of one type, and the
// events that trigger the notification. Get also returns an entry, with no
// events and no IDs, for a type the notification does not use.
type NotificationResource struct {
	// Type is hostgroup or servicegroup.
	Type   string             `json:"type"`
	Events NotificationEvents `json:"events"`
	IDs    []NamedRef         `json:"ids"`
	// Extra is set only on a hostgroup resource that also notifies on services.
	Extra *NotificationResourceExtra `json:"extra,omitzero"`
}

// NotificationResourceExtra adds the services of the hosts in a hostgroup
// resource: EventServices holds the service events that trigger the
// notification.
type NotificationResourceExtra struct {
	EventServices NotificationEvents `json:"event_services"`
}

// NotificationResourceRequest is the write form of a NotificationResource. The
// server skips an entry without IDs, and keeps only the last of two entries with
// the same Type.
type NotificationResourceRequest struct {
	// Type is hostgroup or servicegroup.
	Type   string             `json:"type"`
	Events NotificationEvents `json:"events"`
	IDs    []int              `json:"ids"`
	// Extra applies to a hostgroup resource only.
	Extra *NotificationResourceExtra `json:"extra,omitempty"`
}

// CreateNotificationRequest is the request body for creating a notification. It
// needs at least one user or contact group, one message, and one resource with
// IDs. The server keeps only the last of two messages for the same channel.
//
// Do not rely on ContactGroups alone. For a notification with a contact group
// and no Users, GET /configuration/notifications/{id}/rules, which gives the
// recipients of the email, lists none, although the group has members (checked
// live on Centreon 25.10.20 and 26.10.2).
type CreateNotificationRequest struct {
	Name         string `json:"name"`
	TimePeriodID int    `json:"timeperiod_id"`
	// IsActivated nil leaves the server's default, activated.
	IsActivated   *bool                         `json:"is_activated,omitempty"`
	Users         []int                         `json:"users"`
	ContactGroups []int                         `json:"contactgroups"`
	Messages      []NotificationMessage         `json:"messages"`
	Resources     []NotificationResourceRequest `json:"resources"`
}

// UpdateNotificationRequest is the request body for replacing a notification
// (PUT). Every field is sent, so set each one you want to keep, IsActivated
// included; NotificationDetail.ToUpdateRequest fills them from a notification
// that was read. The needs are those of CreateNotificationRequest.
type UpdateNotificationRequest struct {
	Name          string                        `json:"name"`
	TimePeriodID  int                           `json:"timeperiod_id"`
	IsActivated   bool                          `json:"is_activated"`
	Users         []int                         `json:"users"`
	ContactGroups []int                         `json:"contactgroups"`
	Messages      []NotificationMessage         `json:"messages"`
	Resources     []NotificationResourceRequest `json:"resources"`
}

// PatchNotificationRequest activates or deactivates a notification (PATCH), the
// only change the route takes. A nil IsActivated changes nothing.
type PatchNotificationRequest struct {
	IsActivated *bool `json:"is_activated,omitempty"`
}

// ToUpdateRequest converts a notification from NotificationService.Get into the
// request that replaces it with the same content, for changing part of it. The
// request shares no memory with n.
func (n *NotificationDetail) ToUpdateRequest() *UpdateNotificationRequest {
	userIDs := make([]int, len(n.Users))
	for i, u := range n.Users {
		userIDs[i] = u.ID
	}
	resources := make([]NotificationResourceRequest, len(n.Resources))
	for i, r := range n.Resources {
		resources[i] = NotificationResourceRequest{Type: r.Type, Events: r.Events, IDs: namedRefIDs(r.IDs)}
		if r.Extra != nil {
			resources[i].Extra = new(*r.Extra)
		}
	}
	return &UpdateNotificationRequest{
		Name:          n.Name,
		TimePeriodID:  n.TimePeriod.ID,
		IsActivated:   n.IsActivated,
		Users:         userIDs,
		ContactGroups: namedRefIDs(n.ContactGroups),
		Messages:      slices.Clone(n.Messages),
		Resources:     resources,
	}
}

// notificationResourceBodies returns a copy of resources in which no IDs is nil,
// because the API rejects a null array.
func notificationResourceBodies(resources []NotificationResourceRequest) []NotificationResourceRequest {
	out := make([]NotificationResourceRequest, len(resources))
	for i, r := range resources {
		r.IDs = nilToEmpty(r.IDs)
		out[i] = r
	}
	return out
}

// NotificationService manages notifications (/configuration/notifications):
// who is told, on which channel, about which events of which resources. It is
// not NotificationPolicyService, which reports who is notified about a host or
// service under the classic notification settings.
//
// The routes exist only when the notification feature flag is on, which
// PlatformService.Features reports. Without it every request fails with an error
// that satisfies IsRouteNotFound. Checked live on Centreon 25.10.20 and 26.10.2
// with an administrator's token.
type NotificationService struct {
	client *Client
}

// List returns a paginated list of notifications. The server searches on name
// only and refuses a search on another field. It ignores WithSort and promises
// no order.
func (s *NotificationService) List(ctx context.Context, opts ...ListOption) (*ListResponse[Notification], error) {
	var resp ListResponse[Notification]
	err := s.client.list(ctx, notificationsPath, opts, &resp)
	return &resp, err
}

// All returns an iterator over all notifications.
func (s *NotificationService) All(ctx context.Context, opts ...ListOption) iter.Seq2[*Notification, error] {
	return all(ctx, s.List, opts)
}

// Get returns the notification with the given ID, including its messages,
// recipients and resources.
func (s *NotificationService) Get(ctx context.Context, id int) (*NotificationDetail, error) {
	var n NotificationDetail
	if err := s.client.get(ctx, fmt.Sprintf(notificationsPath+"/%d", id), &n); err != nil {
		return nil, err
	}
	return &n, nil
}

// Create creates a notification and returns its ID. A name that is already used
// is an *APIError with HTTP 400, not 409.
func (s *NotificationService) Create(ctx context.Context, req *CreateNotificationRequest) (int, error) {
	if req == nil {
		return 0, errors.New("centreon: nil CreateNotificationRequest")
	}
	// Normalize on a copy so the caller's request is left unmodified.
	body := *req
	body.Users = nilToEmpty(body.Users)
	body.ContactGroups = nilToEmpty(body.ContactGroups)
	body.Messages = nilToEmpty(body.Messages)
	body.Resources = notificationResourceBodies(body.Resources)
	var result struct {
		ID int `json:"id"`
	}
	if err := s.client.post(ctx, notificationsPath, &body, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// Update replaces the notification with the given ID (PUT). Use Patch to only
// activate or deactivate it. The request carries no version check, so a change
// made between a Get and the Update is lost.
//
// For a user who is not an administrator, Get returns only the contacts, contact
// groups and resources that user can see. An update then removes the contacts in
// Users that the user cannot see, and keeps such contact groups and resources
// (UpdateNotification.php:141-142, :164 and :187 in Centreon 25.10.20; NOT
// MEASURED live).
func (s *NotificationService) Update(ctx context.Context, id int, req *UpdateNotificationRequest) error {
	if req == nil {
		return errors.New("centreon: nil UpdateNotificationRequest")
	}
	// Normalize on a copy so the caller's request is left unmodified.
	body := *req
	body.Users = nilToEmpty(body.Users)
	body.ContactGroups = nilToEmpty(body.ContactGroups)
	body.Messages = nilToEmpty(body.Messages)
	body.Resources = notificationResourceBodies(body.Resources)
	return s.client.put(ctx, fmt.Sprintf(notificationsPath+"/%d", id), &body)
}

// Patch activates or deactivates a notification and leaves the rest alone.
func (s *NotificationService) Patch(ctx context.Context, id int, req PatchNotificationRequest) error {
	return s.client.patch(ctx, fmt.Sprintf(notificationsPath+"/%d", id), req)
}

// Delete deletes a notification by ID.
func (s *NotificationService) Delete(ctx context.Context, id int) error {
	return s.client.delete(ctx, fmt.Sprintf(notificationsPath+"/%d", id))
}

// DeleteMany deletes the notifications with the given IDs. With no IDs it
// returns an error before sending any request.
//
// The server answers HTTP 200 with one entry per requested ID, and DeleteMany
// always returns all of them; an entry's ID is the notification its Href names.
// Entry statuses are 204 for a deleted notification, 404 for one that does not
// exist and 500 for a failure (DeleteNotificationsPresenter.php:82-84 in
// Centreon 25.10.20). When any entry is not 2xx the error is a *BulkError listing those
// entries, so a nil error means every notification was deleted.
func (s *NotificationService) DeleteMany(ctx context.Context, ids ...int) ([]BulkResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("centreon: no notification IDs to delete")
	}
	return s.client.postBulk(ctx, notificationsPath+"/_delete", "delete notifications", idsRequest{ids}, idFromPath)
}
