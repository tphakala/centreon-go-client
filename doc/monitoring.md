# Monitoring

## Real-time status

| Service | Methods |
|---------|---------|
| `Monitoring` (hosts and services together) | `List`, `All`, `GetHost`, `GetService` |
| `MonitoringHosts` | `List`, `All`, `Get`, `StatusCounts`, `Services`, `Timeline` |
| `MonitoringServices` | `List`, `All`, `StatusCounts`, `Timeline`, `Metrics` |
| `MonitoringServerStatus` (poller health) | `List`, `All` |
| `NotificationPolicies` | `GetForHost`, `GetForService` |

To list only problems, or only some groups, see [Resource status filters](querying.md#resource-status-filters).

Behavior to know about, seen on Centreon 25.10:

- `GetHost` and `GetService` do not report `NotificationEnabled`, which stays false, or extra fields such as `Severity` and `Icon`. Use `List` when you need them.
- `Severity` and `Icon` are raw JSON, because their format has not been confirmed against a live server.
- `Metrics` returns an empty result for a service without performance data. Centreon gives the same answer for a host or service that does not exist, so the two cannot be told apart.
- `CheckAttempt` is an `int` on `MonitoringHost` and a `string` on `MonitoringService`, as the API sends it.
- `MonitoringServerStatus.LastAlive` is a Unix timestamp, and 0 when the poller has never reported.
- Notification policy reads can fail with a 500 or 404 on some hosts. This is a Centreon defect.

## Downtimes

```go
err := client.Downtimes.CreateForHost(ctx, hostID, &centreon.CreateHostDowntimeRequest{
	Comment:   "Scheduled maintenance",
	StartTime: time.Now(),
	EndTime:   time.Now().Add(2 * time.Hour),
	IsFixed:   true,
})
```

| Action | Methods |
|--------|---------|
| Read | `List`, `All`, `Get`, `ListForHost`, `ListForService` |
| Schedule | `CreateForHost`, `CreateForService` |
| Cancel | `Cancel` (by downtime ID), `CancelForHost`, `CancelForService` |

Start and end times are cut to whole seconds, because Centreon rejects fractions.

## Acknowledgements

```go
err := client.Acknowledgements.CreateForService(ctx, hostID, serviceID,
	&centreon.CreateServiceAcknowledgementRequest{
		Comment:             "Known issue, fix in progress",
		IsSticky:            true,
		IsPersistentComment: true,
	})
```

| Action | Methods |
|--------|---------|
| Read | `List`, `All`, `Get`, `ListForHost`, `ListForService` |
| Acknowledge | `CreateForHost`, `CreateForService` |
| Cancel | `CancelForHost`, `CancelForService` |

## Bulk actions

`Operations` acts on several hosts and services in one request. A service needs its host as `Parent`:

```go
err := client.Operations.Acknowledge(ctx, &centreon.AcknowledgeRequest{
	Resources: []centreon.ResourceRef{
		{Type: "host", ID: hostID},
		{Type: "service", ID: serviceID, Parent: &centreon.ParentRef{ID: hostID}},
	},
	Comment: "Investigating",
})
```

| Method | Action |
|--------|--------|
| `Acknowledge` | Acknowledge problems |
| `Downtime` | Schedule downtime |
| `Check` | Force a check now |
| `Submit` | Submit passive check results |
| `Comment` | Add a comment |
