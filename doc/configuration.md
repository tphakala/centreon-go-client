# Configuration

## Supported resources

Every resource below also has `List` and `All`.

| Service | Read one | Create | Update | Delete |
|---------|----------|--------|--------|--------|
| `Hosts` | `Get` (25.10+), `GetByID` | yes | PATCH | yes |
| `HostTemplates` | `Get` (25.10+), `GetByID` | yes | PATCH | yes |
| `HostGroups` | `Get` | yes | PUT | yes |
| `HostCategories` | `Get` | yes | PUT | yes |
| `HostSeverities` | `Get` | yes | PUT | yes |
| `Services` | `Get` (25.10+) | yes | PATCH | yes |
| `ServiceTemplates` | `Get` (25.10+), `GetByID` | yes | PATCH | yes |
| `ServiceGroups` | `Get` | yes | PUT | yes |
| `ServiceCategories` | `Get` | yes | PUT | yes |
| `ServiceSeverities` | - | yes | PUT | yes |
| `TimePeriods` | `Get` | yes | PUT | yes |
| `Commands` | `Get` (all versions; more fields on 26.10+) | yes | PATCH (26.10+) | yes (26.10+) |
| `AgentConfigurations` (25.10+) | `Get` | yes | PUT | yes |
| `AdditionalConnectorConfigurations` (25.10+) | `Get` | yes | PUT | yes |
| `Dashboards` (25.10+) | `Get` | yes | full replace | yes |
| `Medias` | `Get` | yes | - | yes |
| `UserFilters` | `Get` | yes | PUT, and `Patch` to reorder | yes |
| `Users` | - | - | PATCH, see [Users](#users) | - |
| `Connectors` | `Get` (all versions) | - | - | - |
| `MetaServices` | `Get` | - | - | - |
| `Notifications` ([feature flag](client.md#supporting-several-centreon-versions)) | `Get` | yes | PUT, and `Patch` to activate or deactivate | yes |
| `ResourceAccessRules` ([feature flag](client.md#supporting-several-centreon-versions)) | `Get` | yes | PUT, and `Patch` for the name, description and enabled state | yes |
| `MonitoringServers`, `Icons`, `GraphTemplates`, `AccessGroups`, `ContactGroups`, `ContactTemplates` | - | - | - | - |

`Get` on hosts, services and their templates returns the full configuration, including custom macros. On versions before 25.10 it fails with a 404; use `GetByID` for the shorter list form, or `Services.ListByHost` for services.

`Services`, `HostGroups`, `Notifications` and `ResourceAccessRules` also have bulk operations, see [Bulk operations](#bulk-operations).

On Centreon Cloud these reads and the template lists return fewer fields. The check, notification and inheritance toggles that only an on-premises server sends are pointers, and read nil there.

## Updating

**PATCH** changes only the fields you set. Those fields are pointers:

```go
err := client.Hosts.Update(ctx, hostID, &centreon.UpdateHostRequest{
	Alias: new("updated alias"),
})
```

**PUT** replaces the whole object, so set every field you want to keep:

```go
err := client.HostGroups.Update(ctx, groupID, centreon.UpdateHostGroupRequest{
	Name:  "linux-servers",
	Alias: "All Linux servers",
})
```

### Template links

On host templates, `Templates` is the ordered list of parent templates. On service templates, `HostTemplates` is the list of host templates the service template is attached to. In an update request both replace the whole list: a pointer to an empty or nil slice clears it, and a nil pointer leaves it alone. Parent order is kept as you give it, and Centreon ignores a repeated parent ID on host templates. `Categories` (and `ServiceCategories` on service templates) are replaced within the categories the calling user can see, so categories the user cannot see are kept. The parent ID of a service template (`ServiceTemplateID`) can be set to another template but cannot be sent as null to remove it.

### Comments and aliases

Service, host template and service template requests take `Comment`. Centreon Cloud's service and template schemas do not define it and refuse a request that sends it, so leave it unset on Cloud. Services have no alias in Centreon's schemas: `CreateServiceRequest.Alias` and `UpdateServiceRequest.Alias` are deprecated, and setting either fails with HTTP 400.

## Applying changes

Configuration changes take effect once the poller reloads:

```go
err := client.MonitoringServers.GenerateAndReload(ctx, serverID) // one poller
err = client.MonitoringServers.GenerateAndReloadAll(ctx)         // all pollers
```

## Bulk operations

`Services.DeleteMany`, `HostGroups.DeleteMany`, `Notifications.DeleteMany`, `ResourceAccessRules.DeleteMany`, `HostGroups.Duplicate` and `Commands.Duplicate` act on several objects in one request. The server answers HTTP 200 with one entry per outcome, so a failure in one entry does not fail the call. Each method returns one `BulkResult` per entry, in the order the server sent them, and a `*BulkError` when any entry was not successful. A nil error means every entry succeeded. `Status` is the entry's own HTTP status, and `OK` reports whether it is 2xx.

```go
results, err := client.Services.DeleteMany(ctx, 41, 42, 43)
if bulkErr, ok := errors.AsType[*centreon.BulkError](err); ok {
	for _, f := range bulkErr.Failed {
		fmt.Printf("service %d: %d %s\n", f.ID, f.Status, f.Message)
	}
} else if err != nil {
	return err // the request itself failed
}
_ = results // every entry, including the failed ones
```

`ID` is the object the entry's `Href` names. For the `DeleteMany` methods and `HostGroups.Duplicate` that is the object you asked about, so you can match a result to your input. For `Commands.Duplicate` it is the new copy, and 0 for an entry that is not a copy. An entry whose `Href` carries no ID has ID 0.

An empty ID list, and a `HostGroups.Duplicate` count below 1, return an error before any request is sent. A 404 entry in a delete means the object does not exist, which includes one an earlier call already deleted, so repeating a `DeleteMany` fails.

`HostGroups.Duplicate(ctx, ids, count)` makes `count` copies of each group. The response does not return the copies' IDs. On Centreon 25.10.20 a copy is named `<name>_<n>` with the smallest free `n` from 1, and keeps the alias and the host links. To find the copies one call made, compare the groups `HostGroups.All` yields before the call with those it yields after: a search on the name also returns copies an earlier call made, and in an `Lk` pattern `_` matches any character. Calling `Duplicate` again makes further copies.

The bulk and deploy calls on services, host groups, notifications and resource access rules were checked on Centreon 25.10.20 and 26.10.2. `Commands.Duplicate` needs Centreon 26.10 or later.

### Deploying services

`Services.Deploy(ctx, hostID)` creates, on a host, a service for each service template linked to the host's templates that the host does not have yet, and returns the created services. It returns nil and a nil error when nothing was created, which Centreon also answers for a host ID that does not exist (checked on 25.10.20), so a nil result does not prove the host exists. Calling it again is safe: a second call finds nothing to create. The returned services do not carry `NotificationInterval`, `Categories`, `Groups` or `Macros`; call `Services.Get` for those.

## Custom macros

Setting `Macros` in an update replaces all macros defined directly on the host, service, host template or service template. A macro missing from the list is deleted, so read the current set, change it, and send all of it back:

```go
detail, err := client.Hosts.Get(ctx, hostID)
if err != nil {
	log.Fatal(err)
}
macros := make([]centreon.Macro, 0, len(detail.Macros))
for _, m := range detail.Macros {
	macros = append(macros, m.ToMacro())
}
// Change macros here.
err = client.Hosts.Update(ctx, hostID, &centreon.UpdateHostRequest{Macros: &macros})
```

The update carries no version check, so a macro another writer adds, changes or deletes between your read and your update is undone.

Centreon hides password values on read. `ToMacro` handles that by setting `KeepStoredPassword`, which tells Centreon to keep the stored password. Use it only with `IsPassword` and an empty `Value`; any other combination is an error.

Centreon also drops a macro that is identical to the one the host, service or template inherits.

Templates work the same way. The macros that `HostTemplates.Get` and `ServiceTemplates.Get` return convert with `ToMacro`, `UpdateHostTemplateRequest.Macros` and `UpdateServiceTemplateRequest.Macros` take the full list, and the create requests take a plain `Macros` list.

### Inherited macros

`Get` returns only the macros defined directly on the object. `ResolveMacros` also follows its templates and returns the effective set, each macro tagged with where it came from:

```go
macros, err := client.Hosts.ResolveMacros(ctx, hostID)
```

- It needs Centreon 25.10 or later and makes one request for the object plus one per template.
- Macros inherited from commands are not included.
- `Services.ResolveMacros` returns `$_SERVICE*$` macros only. For the `$_HOST*$` macros a check command may also use, call `Hosts.ResolveMacros` with the service's `HostID`.

## Notes by resource

### Commands

`Create` returns the whole `*Command` instead of an ID. `Get` returns a missing command as a `*NotFoundError` on every version. On Centreon 26.10 and later it reads the per-id route, which adds `Macros`, `IsShell`, and `Connector` and `Comment` when they are set. Before 26.10 there is no per-id route, so `Get` filters the list and returns the list fields only.

`Update`, `Delete` and `Duplicate` need Centreon 26.10 or later. On an older server they return an error wrapping `ErrRequiresNewerCentreon` before any request to the commands routes, and so does `Create` with a non-empty `Comment`. Before refusing, the client requests the server version again, so a Centreon upgraded under a running client is not refused from a stale cache.

`Create` takes `ConnectorID` (0 means none), which the client sends as `connector_id` on 25.10 and as a connector IRI on 26.10, and `Comment` (26.10 and later). A `ConnectorID` that names no connector is an `*APIError` (HTTP 404 on 26.10).

#### Commands and connectors on 26.10

Centreon 26.10 changed the commands and connectors endpoints, and the client picks the right request format by reading the server version and caching it. One `Command` type covers both:

- `Type` is a `CommandType`. It decodes the integer that 25.10 sends and the name that 26.10 sends (`"Check"`). A name the client does not know decodes to `CommandTypeUnknown`.
- A field one version does not send is a pointer, and nil means the server did not send it. `IsShell` is nil in a 26.10 list, and `IsLocked` is nil on 26.10. The 26.10 list adds `IsFromMonitoringConnector` and the `Used*Count` fields.
- A 26.10 connector has no `Commands` list.
- `Update` sends a JSON merge patch and returns the stored command. A nil field of `UpdateCommandRequest` is left unchanged, a pointer to `""` clears `Comment`, and a pointer to 0 removes the connector. The server trims a name and turns inner whitespace into `_`, and refuses a different command type, so there is no `Type` field. A 404 is a `*NotFoundError`, except when the request sets a connector: then it stays an `*APIError`, because the connector may be the missing object.
- `Duplicate` returns one `BulkResult` per entry the server answers with, plus a `*BulkError` when any entry failed, so a nil error means every command was copied. The server names the copies, and the results do not say which source each came from.

26.10 accepts fewer list filters than the search syntax offers. See [Commands and connectors on Centreon 26.10](querying.md#commands-and-connectors-on-centreon-2610).

### Time periods

Exceptions are read as `[]TimePeriodException` and written as `[]TimePeriodExceptionRequest`, which leaves out the ID the server assigns.

### Agent and connector configurations

- The settings that depend on the type are raw JSON (`json.RawMessage`): `Configuration` for agents (`telegraf`, `centreon-agent`) and `Parameters` for connectors (`vmware_v6`). Only `Get` returns them.
- When updating a `vmware_v6` connector, each entry in `vcenters` needs the `id` the server gave it, or `null` for a new one.

### Notifications

`Notifications` manages the notifications that Centreon sends about events on host groups and service groups. The endpoints exist only when the `notification` feature flag is on; without it every request fails with an error that satisfies `IsRouteNotFound`. `NotificationPolicies` is something else: it reports who is notified about one host or service.

```go
id, err := client.Notifications.Create(ctx, &centreon.CreateNotificationRequest{
	Name:         "linux servers down",
	TimePeriodID: timePeriodID,
	Users:        []int{contactID},
	Messages: []centreon.NotificationMessage{
		{Channel: "Email", Subject: "Host problem", Message: "A Linux server has a problem."},
	},
	Resources: []centreon.NotificationResourceRequest{{
		Type:   "hostgroup",
		IDs:    []int{hostGroupID},
		Events: centreon.NotificationHostDown | centreon.NotificationHostUnreachable,
		// Also notify on the services of those hosts.
		Extra: &centreon.NotificationResourceExtra{EventServices: centreon.NotificationServiceCritical},
	}},
})
```

`Events` takes the `NotificationHost` constants on a `hostgroup` and the `NotificationService` ones on a `servicegroup`. A new notification is active unless `IsActivated` points to false.

List the contacts to notify in `Users`. With only `ContactGroups` set, Centreon lists no email recipients for the notification, even when the group has members (seen on 25.10.20 and 26.10.2).

To change one, read it and convert it with `ToUpdateRequest`, as for [resource access rules](#resource-access-rules). `UpdateNotificationRequest.IsActivated` is always sent, so a request you build yourself deactivates the notification unless you set it.

### Resource access rules

A rule gives contacts and contact groups access to the resources its dataset filters select. The endpoints exist only when the `resource_access_management` feature flag is on; without it every request fails with an error that satisfies `IsRouteNotFound`.

`Get` returns contacts and resources with their names, and `Update` takes IDs. `ToUpdateRequest` converts one to the other:

```go
rule, err := client.ResourceAccessRules.Get(ctx, ruleID)
if err != nil {
	log.Fatal(err)
}
req := rule.ToUpdateRequest()
req.Contacts.IDs = append(req.Contacts.IDs, contactID)
err = client.ResourceAccessRules.Update(ctx, ruleID, req)
```

Two things in a `DatasetFilterRequest` can give more access than you meant:

- An empty `Resources` selects **every** object of the type for `host`, `hostgroup`, `servicegroup` and `image_folder`. To catch a forgotten list, `Create` and `Update` return an error for a nil `Resources`, except with the type `all`; to select every object, pass `[]int{}`.
- A nested filter does **not** narrow the one around it. Centreon gives access to what the innermost filter selects. A `hostgroup` filter with a nested `host` filter whose `Resources` is empty gives access to every host, not to the hosts of the group. For those, use the `hostgroup` filter alone.

On the versions this was checked on (25.10.20 and 26.10.2), an object that was deleted after the rule was written stays in the rule with an empty name, and `Update` fails with a 500 until its ID is taken out. If it is the last ID of a filter, replace the whole entry in `DatasetFilters` with one that selects what the rule should still give access to: an emptied list, or a filter taken out of the middle, can change what the rule grants.

### Dashboards

- `List` leaves out `Panels` and `Refresh`. Use `Get` for those.
- `UpdateShares` replaces the list of contacts and contact groups a dashboard is shared with. `Update` does not change shares.
- Panel `WidgetSettings` is raw JSON, because its shape depends on the widget. Pass a JSON object for both create and update.

### Media

- `Create` uploads the image bytes to a directory, which is required and is created if it does not exist.
- There is no download endpoint. Fetch the image from the `URL` that `List` returns.
- `ListFolders` and `AllFolders` list the directories.

### Users

Centreon 25.10 has no endpoint for changing users, so `Users.Update` fails there with a 404 that satisfies `IsRouteNotFound`. Creating and deleting users is not supported by the API.

### User filters

`Update` replaces a filter, including its name and all criteria, so start from the criteria that `Get` returned. `Patch` only changes its position in the list.

`SearchData` holds what some filters store next to the value of a criterion. An update without it erases it. Up to v2.6.0 the client did not read this field, so writing back a filter as it was read erased it.
