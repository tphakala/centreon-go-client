# Monitoring

## Real-time status

| Service | Methods |
|---------|---------|
| `Monitoring` (hosts, services and meta-services together) | `List`, `All`, `Count`, `GetHost`, `GetService`, `GetMetaService` |
| `MonitoringHosts` | `List`, `All`, `Get`, `StatusCounts`, `Services`, `Timeline` |
| `MonitoringServices` | `List`, `All`, `StatusCounts`, `Timeline`, `Metrics`, `MetricHistory` |
| `MonitoringMetaServices` | `Metrics`, `Timeline` |
| `MonitoringServerStatus` (poller health) | `List`, `All` |
| `MonitoringHostCategories`, `MonitoringServiceCategories`, `MonitoringHostGroups`, `MonitoringServiceGroups`, `MonitoringHostSeverities`, `MonitoringServiceSeverities`, `MonitoringServiceNames` | `List`, `All` |
| `NotificationPolicies` | `GetForHost`, `GetForService`, `GetForMetaService` |

To list only problems, or only some groups, see [Resource status filters](querying.md#resource-status-filters).

Behavior to know about, seen on Centreon 25.10:

- `GetHost`, `GetService` and `GetMetaService` do not report `NotificationEnabled`, which stays false. They also leave `LastCheck` and extra fields such as `Severity` and `Icon` empty. Use `List` when you need them.
- `Severity` and `Icon` are raw JSON. `Severity` holds `id`, `name`, `level`, `type` (0 for a service, 1 for a host) and `icon`. Its `id` is not the configuration ID of the severity. The format of `Icon` has not been confirmed against a live server.
- `MonitoringServices.Metrics` returns an empty result for a service without performance data. Centreon gives the same answer for a host or service that does not exist, so the two cannot be told apart.
- `CheckAttempt` is an `int` on `MonitoringHost` and a `string` on `MonitoringService`, as the API sends it.
- `MonitoringServerStatus.LastAlive` is a Unix timestamp, and 0 when the poller has never reported.
- Notification policy reads can fail with a 500 or 404 on some hosts. This is a Centreon defect.

To count resources without fetching them, use `Count`. It takes the same filters as `List`:

```go
problems, err := client.Monitoring.Count(ctx, centreon.WithStatuses("DOWN", "CRITICAL"))
```

The count is always exact, while `Meta.Total` from `Monitoring.List` stops at 1000. Paging and sort options are ignored.

To read past performance values, use `MetricHistory`:

```go
end := time.Now()
history, err := client.MonitoringServices.MetricHistory(ctx, hostID, serviceID, end.Add(-24*time.Hour), end)
if err != nil {
	log.Fatal(err)
}
for _, metric := range history {
	for _, sample := range metric.Samples {
		if sample.Value != nil { // nil: nothing recorded for this step
			fmt.Println(metric.Name, sample.Time, *sample.Value, metric.Unit)
		}
	}
}
```

Centreon chooses the step between samples. It is at least as long as the check interval of the service and grows with the range, up to two hours for 30 days. Each value is the average over its step. A virtual metric can be wrong when its formula uses a metric that Centreon draws below the axis, such as `traffic_in`. A service without performance data gives an empty result, and a host or service that does not exist gives a 404.

The lookup lists (`MonitoringHostCategories` to `MonitoringServiceNames` in the table) return what is in use on monitored resources, not everything that is configured. Filters such as `WithHostGroupNames` and `WithHostSeverityNames` take the names of categories, groups and severities. The IDs are the configuration IDs. A severity without an icon is not listed.

For meta-services, seen on Centreon 25.10 and 26.10:

- To list them with their status, use `Monitoring.List` with `WithResourceTypes("metaservice")`. `HostID` on these rows is not a host ID, so ignore it.
- `MonitoringMetaServices.Metrics` returns one page of the metrics attached to the meta-service, each with its service and host. Disabled metrics are included, and nothing marks them. The rows are sorted by metric ID unless you pass `WithSort`. `WithSearch` does not work here: Centreon answers it with a 500. A meta-service ID that does not exist gives a 500 too, not a 404.
- `NotificationPolicies.GetForMetaService` gives a 404 for a meta-service that is not activated or not yet exported to the poller.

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
| Cancel | `CancelForHost`, `CancelForService`, or [`Operations.Disacknowledge`](#bulk-actions) for several at once |

## Bulk actions

`Operations` acts on several hosts, services and meta-services in one request. A service needs its host as `Parent`; a host or a meta-service (type `metaservice`) has none:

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
| `Disacknowledge` | Remove acknowledgements |
| `Downtime` | Schedule downtime |
| `Check` | Force a check now |
| `Submit` | Submit passive check results |
| `Comment` | Add a comment |

`Acknowledge` on a host usually acknowledges the services of that host too. When `WithServices` is nil, the server uses its own setting, which is on in a stock install. To acknowledge the host alone, set it to false:

```go
err := client.Operations.Acknowledge(ctx, &centreon.AcknowledgeRequest{
	Resources:    []centreon.ResourceRef{{Type: "host", ID: hostID}},
	Comment:      "Investigating",
	WithServices: new(false),
})
```

`ForceActiveChecks` works the same way: nil follows the server setting, which normally checks the acknowledged resources again at once. `Disacknowledge` and `Downtime` include the services of a host only when `WithServices` is true. `Acknowledgements.CreateForHost` always sends its `WithServices`, so there false means the host alone.

`Acknowledge` and `Disacknowledge` skip resources that do not exist, without an error. The same goes for resources that the user has no right to change.
