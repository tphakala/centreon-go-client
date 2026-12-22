# Administration

Values that hold a secret (`Token`, `ProxyConfiguration`, `OpenIDProvider`, `SAMLProvider`, `UpdateVaultConfigurationRequest`) redact it when printed or logged with `slog`. `json.Marshal` still writes it, so do not log them as JSON.

## Platform

| Method | Returns |
|--------|---------|
| `Platform.Versions` | Versions of Centreon Web, modules and widgets |
| `Platform.InstallationStatus` | Whether Centreon is installed and has an upgrade pending |
| `Platform.Features` | Feature flags, and whether this is Centreon Cloud |

See [Supporting several Centreon versions](client.md#supporting-several-centreon-versions) for how to use them.

### Platform topology

| Method | Action |
|--------|--------|
| `PlatformTopology.Get` | Read the central, remote servers and pollers, and how they connect |
| `PlatformTopology.Register` | Add a platform as pending |
| `PlatformTopology.Delete` | Remove a platform |

```go
topology, err := client.PlatformTopology.Get(ctx)
if err != nil {
	log.Fatal(err)
}
for id, node := range topology.Nodes {
	fmt.Println(id, node.Type, node.Label, node.Metadata.Address)
}
```

**`Delete` also deletes the monitoring server the platform is linked to**, with its configuration. `Metadata.MonitoringServerID` is not 0 for such a platform, and that can be the case for a pending platform too.

**Deleting the top level platform, normally the central, removes every platform from the topology.** For any other platform the children move to the top level one.

- `Nodes` is keyed by platform ID, which `Delete` takes. It is not the monitoring server ID.
- `Register` does not return an ID. Find the new platform in `Get` by its `Label`.
- The parent given to `Register` must be a central or a remote. When you register a remote, Centreon does not look that address up and always uses the top level platform.
- `Delete` answers an ID that does not exist with a 403, not a 404.
- `Get` answers with a 404 when no platform is registered.

## API tokens

`Tokens` has `List`, `All`, `Create` and `Delete`, and needs Centreon 25.10 or later.

- The secret is in `Token.Value`, and only `Create` returns it. Store it then, because it cannot be read again.
- Tokens have no numeric ID, so `Delete` takes the token name.

## Current user

| Method | Returns or changes |
|--------|--------------------|
| `CurrentUser.GetParameters` | Profile and interface preferences |
| `CurrentUser.UpdateParameters` | Theme and interface density, the only two settings the API lets you change |
| `CurrentUser.GetACLActions` | Allowed real-time actions for each object type |
| `CurrentUser.GetACLPermissions` | Granted permissions; a missing key means not granted |

## Authentication providers

`Authentication` reads and updates the four providers: `GetLocal`, `GetOpenID`, `GetSAML`, `GetWebSSO`, and the matching `Update` methods. An update replaces the whole provider, so read it, change it and write it back:

```go
provider, err := client.Authentication.GetOpenID(ctx)
if err != nil {
	log.Fatal(err)
}
provider.IsActive = true
err = client.Authentication.UpdateOpenID(ctx, provider)
```

In the local password policy, `Attempts`, `BlockingDuration`, `DelayBeforeNewPassword` and `ExpirationDelay` are pointers. Nil means the setting is switched off; Centreon refuses 0. Up to v2.6.0 they were plain integers, and updating a policy with one of them switched off failed.

The `Relations` of a role mapping tie a claim value to an access group, those of a group mapping to a contact group:

```go
provider.GroupsMapping.Relations = append(provider.GroupsMapping.Relations, centreon.AuthenticationGroupRelation{
	GroupValue:   "monitoring-admins",
	ContactGroup: centreon.NamedRef{ID: contactGroupID},
})
```

An update sends the group's ID and ignores its name. A relation without an ID is an error. A relation whose ID names no group is not: Centreon drops it and still reports success.

Up to v2.6.0 `Relations` were raw JSON, and writing back a provider as it was read failed when it had any. A provider you stored as JSON in the form it was read still loads. If you stored or wrote the relations in the form the API takes, with `access_group_id` and `contact_group_id`, change them to `"access_group": {"id": 1}` and `"contact_group": {"id": 3}`: the old keys are ignored when the JSON is loaded, and the update then fails for want of an ID.

## Proxy

`Proxy.Get` and `Proxy.Update` manage the proxy Centreon uses for outbound connections. An update replaces the whole configuration, and a nil field clears that setting.

`Protocol` is read-only. Centreon 25.10 fails with a 500 when it is sent, so `Update` leaves it out.

## Vault

`Vault.Get`, `Vault.Update` and `Vault.Delete` manage the connection to the HashiCorp Vault that Centreon stores its secrets in. The endpoints exist only when the `vault` feature flag is on; without it every request fails with an error that satisfies `IsRouteNotFound`. They need an administrator; anyone else gets a 403. While no vault is configured, `Get` and `Delete` fail with a plain 404.

```go
err := client.Vault.Update(ctx, &centreon.UpdateVaultConfigurationRequest{
	Address:  "vault.example.com", // no scheme, Centreon uses HTTPS
	Port:     8200,
	RootPath: "centreon",
	RoleID:   os.Getenv("VAULT_ROLE_ID"),
	SecretID: os.Getenv("VAULT_SECRET_ID"),
})
```

An update creates or replaces the configuration, and always needs the credentials, which `Get` does not return. Centreon logs in to the vault first and answers 400 if that fails.

## Monitoring defaults

`AdministrationParameters.Get` returns the default downtime and acknowledgement settings and the refresh intervals. The API does not allow changing them. `IsAdditiveInheritanceEnabled` and `MonitoringIntervalLength` exist on Centreon 26.10 and later, and are nil on earlier versions.
