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

Field names depend on the endpoint. For example, `Hosts.List` takes `name`, while `Monitoring.List` takes `host.name`. With a name the endpoint does not know, `Hosts.List` returns an error, but `Monitoring.List` ignores the condition and returns unfiltered results. The [Centreon API documentation](https://docs-api.centreon.com/api/centreon-web/) lists the fields for each endpoint.

## Resource status filters

`Monitoring.List` and `Monitoring.All` also accept filters by name:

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
| `WithStates` | `unhandled_problems`, `resources_problems`, `in_downtime`, `acknowledged`, `in_flapping`, `all` |
| `WithHostGroupNames`, `WithServiceGroupNames` | group names |
| `WithHostCategoryNames`, `WithServiceCategoryNames` | category names |
| `WithMonitoringServerNames` | poller names |

Calling the same option again adds values. `WithArrayFilter(key, values...)` sends any other filter of this kind.

These filters follow the Centreon source code and have not yet been confirmed against a live server.
