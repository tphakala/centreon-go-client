# Listing and searching

Every service with a `List` method also has `All`, and both take the same options.

## Pagination

`All` fetches pages as you iterate:

```go
for host, err := range client.Hosts.All(ctx) {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(host.Name)
}
```

`All` asks for the next page until a page comes back empty, the rows received reach a positive, exact `Meta.Total`, or, on Centreon 26.10, the response links no next page. It never infers the last page from the page size, so the number of rows a server serves per page does not change when it stops. With no positive total, or a total marked as approximate, and no 26.10 view saying there is no next page, it asks for one page past the last and stops at the empty one. If a page holds exactly the rows of the page before it, `All` yields an error wrapping `centreon.ErrRepeatedPage` instead of those rows and stops; the rows yielded until then may not be the whole collection.

`List` returns one page:

```go
resp, err := client.Hosts.List(ctx,
	centreon.WithPage(1),
	centreon.WithLimit(50),
	centreon.WithSort(map[string]string{"name": "ASC"}),
)
if err != nil {
	log.Fatal(err)
}
fmt.Println(len(resp.Result), "of", resp.Meta.Total)
```

`Monitoring.List` counts no further than 1000 resources. Above that, `Meta.Total` is 1000 and `Meta.IsApproximate` is true (seen on Centreon 25.10.20 and 26.10.2). The pages after the first 1000 resources are still served, and `All` reads them.

`ServiceCategories.List` is an exception: Centreon ignores `WithPage` and `WithLimit` there and returns every category in each response, and it answers `WithSort` with a 500 (seen on 25.10.20 and 26.10.2). Use `All`, or call `List` once, and sort on your side. `WithSearch` works.

`Notifications.List` ignores `WithSort` and returns the rows in no promised order (seen on 25.10.20 and 26.10.2).

## Search filters

```go
filter := centreon.And(
	centreon.Lk("name", "prod-%"),
	centreon.Or(
		centreon.Eq("address", "10.0.0.1"),
		centreon.Eq("address", "10.0.0.2"),
	),
)
resp, err := client.Hosts.List(ctx, centreon.WithSearch(filter))
```

| Operators | Meaning |
|-----------|---------|
| `Eq`, `Neq` | equal, not equal |
| `Lt`, `Le`, `Gt`, `Ge` | less than, at most, greater than, at least |
| `Lk`, `Nk` | like, not like (`%` is the wildcard) |
| `In`, `Ni` | in list, not in list |
| `Rg` | regular expression |
| `And`, `Or` | combine filters |

Commands and connectors on Centreon 26.10 accept only a subset of these, described [below](#commands-and-connectors-on-centreon-2610). Field names depend on the endpoint. For example, `Hosts.List` takes `name`, while `Monitoring.List` takes `host.name`. With a name the endpoint does not know, `Hosts.List` returns an error, but `Monitoring.List` and `Monitoring.Count` ignore the condition and return unfiltered results. The [Centreon API documentation](https://docs-api.centreon.com/api/centreon-web/) lists the fields for each endpoint.

## Resource status filters

`Monitoring.List`, `Monitoring.All` and `Monitoring.Count` also accept filters by name:

```go
resp, err := client.Monitoring.List(ctx,
	centreon.WithResourceTypes("host", "service"),
	centreon.WithStatuses("DOWN", "CRITICAL", "UNKNOWN"),
	centreon.WithHostGroupNames("ESX-Paris"),
)
```

Prefer these to searching by numeric status code, because hosts and services share codes: 1 is both a `DOWN` host and a `WARNING` service.

| Option | Values |
|--------|--------|
| `WithResourceTypes` | `host`, `service`, `metaservice` |
| `WithStatuses` | `OK`, `UP`, `WARNING`, `DOWN`, `CRITICAL`, `UNREACHABLE`, `UNKNOWN`, `PENDING` |
| `WithStatusTypes` | `hard`, `soft` |
| `WithStates` | `unhandled_problems`, `resources_problems`, `in_downtime`, `acknowledged`, `in_flapping` |
| `WithHostGroupNames`, `WithServiceGroupNames` | group names |
| `WithHostCategoryNames`, `WithServiceCategoryNames` | category names |
| `WithHostSeverityNames`, `WithServiceSeverityNames` | severity names |
| `WithMonitoringServerNames` | poller names |

Calling the same option again adds values. `WithArrayFilter(key, values...)` sends any other filter of this kind.

Centreon answers a type, status or state that is not in this table with an error. The [real-time lookup lists](monitoring.md#real-time-status) return the group, category and severity names in use.

## Commands and connectors on Centreon 26.10

Centreon 26.10 reads filters from different query parameters on these two endpoints, and it ignores any filter it does not know and returns every row. So the client translates the options it can translate exactly, and returns an error for the rest before sending a request. The error wraps `centreon.ErrUnsupportedListOption`:

```go
_, err := client.Commands.List(ctx, centreon.WithSearch(centreon.Neq("name", "check_ping")))
if errors.Is(err, centreon.ErrUnsupportedListOption) {
	// Filter on the client side instead.
}
```

What is supported:

| Endpoint | Filters | Sort |
|----------|---------|------|
| `Commands` | `name`: `Eq`, `In`, `Lk`. `type`: `Eq`, `In`, with `CommandType` values. | `name`, `type` |
| `Connectors` | `id`: `Eq`, `In`. `name`: `Eq`, `In`, `Lk`. | none |

Combine filters with `And`, with at most one `Eq` or `In` per field (they share one parameter) and at most one `Lk` per field. `Or`, `Neq`, other operators, other fields and `WithArrayFilter` are not supported. A sort direction is `ASC` or `DESC`.

`Lk` must be a pattern that starts and ends with `%`, such as `%ping%`. Centreon 26.10 wraps every value in `%` itself, while 25.10 uses the value as given, so a pattern without the wrapping would match different rows on the two versions. The `%` signs are real wildcards on both.

The same calls work on Centreon 25.10 and earlier, where they are sent as a regular search. On 26.10, `Meta.Limit` is the value given to `WithLimit` when it is positive, and 0 otherwise. On 26.10, `All` also stops at a page whose response links no next page.
