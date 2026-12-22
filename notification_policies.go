package centreon

import (
	"context"
	"fmt"
)

// NotificationPolicy represents the notification policy for a host, service or
// meta-service.
type NotificationPolicy struct {
	IsNotificationEnabled bool           `json:"is_notification_enabled"`
	Contacts              []User         `json:"contacts,omitzero"`
	ContactGroups         []ContactGroup `json:"contact_groups,omitzero"`
}

// NotificationPolicyService provides notification policy read operations.
//
// On Centreon Web 25.10.x the underlying endpoint is unreliable for some hosts.
// GET /configuration/hosts/{id}/notification-policy has been observed to return
// HTTP 500 ("ExtendedHost::setId: The value cannot be null") on some existing
// hosts and HTTP 404 ("Host not found") on freshly configured hosts. This is a
// server-side defect, not a client error; the client surfaces it as an *APIError
// carrying the corresponding HTTP status, so callers should tolerate 500 and 404
// from these reads on 25.10.x.
type NotificationPolicyService struct {
	client *Client
}

// GetForHost returns the notification policy for the given host ID.
//
// On Centreon Web 25.10.x this may return an *APIError with HTTP 500 or 404 for
// some hosts; see NotificationPolicyService for details.
func (s *NotificationPolicyService) GetForHost(ctx context.Context, hostID int) (*NotificationPolicy, error) {
	var np NotificationPolicy
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/hosts/%d/notification-policy", hostID), &np); err != nil {
		return nil, err
	}
	return &np, nil
}

// GetForService returns the notification policy for the given host and service IDs.
//
// On Centreon Web 25.10.x this may return an *APIError with HTTP 500 or 404 for
// some hosts or services; see NotificationPolicyService for details.
//
// For a service that is deactivated, Centreon answers HTTP 500. The legacy
// recipient lookup behind this route reads the service only when
// service_activate is '1' and passes the missing row on as null to a function
// that requires an array (www/class/config-generate/service.class.php:195-198
// and :418-429, abstract/service.class.php:213 and :226, called from
// src/Core/Infrastructure/Configuration/NotificationPolicy/Repository/LegacyReadServiceNotificationRepository.php:115-119,
// Centreon develop branch at 481128429fca). Observed on Centreon Web 25.10.20
// as an admin: the message is "AbstractService::getContactGroups(): Argument #1
// ($service) must be of type array, null given". For a user who is not an
// admin, the access check (FindServiceNotificationPolicy.php:204-221) can
// answer 404 before that lookup runs; that path is NOT MEASURED.
func (s *NotificationPolicyService) GetForService(ctx context.Context, hostID, serviceID int) (*NotificationPolicy, error) {
	var np NotificationPolicy
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/hosts/%d/services/%d/notification-policy", hostID, serviceID), &np); err != nil {
		return nil, err
	}
	return &np, nil
}

// GetForMetaService returns the notification policy for the given meta-service ID.
//
// Centreon answers HTTP 404 ("Meta service not found") for a meta-service that
// is not activated or not yet exported to the monitoring engine, the same as for
// one that does not exist (seen on Centreon 25.10.20 and 26.10.2).
func (s *NotificationPolicyService) GetForMetaService(ctx context.Context, metaID int) (*NotificationPolicy, error) {
	var np NotificationPolicy
	if err := s.client.get(ctx, fmt.Sprintf("/configuration/metaservices/%d/notification-policy", metaID), &np); err != nil {
		return nil, err
	}
	return &np, nil
}
