# Administration

Values that hold a secret (`Token`, `ProxyConfiguration`, `OpenIDProvider`, `SAMLProvider`) redact it when printed or logged with `slog`. `json.Marshal` still writes it, so do not log them as JSON.

## Platform

| Method | Returns |
|--------|---------|
| `Platform.Versions` | Versions of Centreon Web, modules and widgets |
| `Platform.InstallationStatus` | Whether Centreon is installed and has an upgrade pending |
| `Platform.Features` | Feature flags, and whether this is Centreon Cloud |

See [Supporting several Centreon versions](client.md#supporting-several-centreon-versions) for how to use them.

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

The `Relations` of role and group mappings are raw JSON, because their format has not been confirmed against a live server.

## Proxy

`Proxy.Get` and `Proxy.Update` manage the proxy Centreon uses for outbound connections. An update replaces the whole configuration, and a nil field clears that setting.

`Protocol` is read-only. Centreon 25.10 fails with a 500 when it is sent, so `Update` leaves it out.

## Monitoring defaults

`AdministrationParameters.Get` returns the default downtime and acknowledgement settings and the refresh intervals. The API does not allow changing them. `IsAdditiveInheritanceEnabled` and `MonitoringIntervalLength` exist on Centreon 26.10 and later, and are nil on earlier versions.
