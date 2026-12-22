# Client setup

Pass `NewClient` the root URL of the Centreon server. The client adds `/centreon/api/<version>` itself.

## Authentication

**Username and password.** Call `Login` once. When a session expires and the API answers 401, the client logs in again and retries the request.

```go
client, err := centreon.NewClient("https://centreon.example.com",
	centreon.WithCredentials("admin", "password"),
)
if err != nil {
	log.Fatal(err)
}
if err := client.Login(ctx); err != nil {
	log.Fatal(err)
}
defer client.Logout(ctx)
```

**API token.** Pass an existing token. No login call is needed.

```go
client, err := centreon.NewClient("https://centreon.example.com",
	centreon.WithAPIToken("your-token"),
)
```

## Options

| Option | Purpose |
|--------|---------|
| `WithCredentials(user, password)` | Session login |
| `WithAPIToken(token)` | Use an existing token |
| `WithVersion(version)` | API version, for example `"v24.04"`. Defaults to `latest`; pin it to avoid breaking changes. On Centreon 26.10.2 the commands route exists only under `latest`; the connectors route was not checked. |
| `WithTimeout(duration)` | HTTP timeout, 30 seconds by default |
| `WithHTTPClient(client)` | Use your own `*http.Client` |
| `WithInsecureTLS()` | Skip certificate verification, for test servers only |
| `WithLogger(logger)` | Log through a `*slog.Logger`, off by default |

Options apply in order, and `WithTimeout` and `WithInsecureTLS` change the HTTP client that is set at that point. Put `WithHTTPClient` before them.

## Logging

With `WithLogger` set, the client logs every request at debug level, session renewal at info, and failures at error. Request bodies and successful response bodies are never logged. A logged `*APIError` can carry the raw error response body in its message, when that body does not decode as a Centreon error (for example, an HTML page from a proxy).

Use `WithToolName` to tag the requests made with a context, so you can trace them back to the operation that caused them:

```go
ctx = centreon.WithToolName(ctx, "nightly-sync")
```

## Errors

```go
_, err := client.Hosts.GetByID(ctx, hostID)

// The API answered with an error status.
if apiErr, ok := errors.AsType[*centreon.APIError](err); ok {
	fmt.Printf("HTTP %d: %s\n", apiErr.HTTPStatus, apiErr.Message)
}

// A GetByID lookup found nothing.
if notFound, ok := errors.AsType[*centreon.NotFoundError](err); ok {
	fmt.Printf("%s %d not found\n", notFound.Resource, notFound.ID)
}

// A bulk call where some entries failed. The results are returned too.
if bulkErr, ok := errors.AsType[*centreon.BulkError](err); ok {
	fmt.Printf("%s: %d of %d failed\n", bulkErr.Op, len(bulkErr.Failed), bulkErr.Total)
}

// A list option the endpoint cannot apply with the meaning you gave it.
if errors.Is(err, centreon.ErrUnsupportedListOption) {
	fmt.Println("use a filter this endpoint supports")
}

// The endpoint does not exist on this Centreon version.
if centreon.IsRouteNotFound(err) {
	fmt.Println("not available on this Centreon version")
}

// A list endpoint answered a page request with the page before it.
if errors.Is(err, centreon.ErrRepeatedPage) {
	fmt.Println("the server ignored the page number; the listing may be incomplete")
}

// The call was refused before the operation's request was sent, because the
// Centreon is too old for it, for example Commands.Update before 26.10.
if errors.Is(err, centreon.ErrRequiresNewerCentreon) {
	fmt.Println("upgrade Centreon to use this")
}
```

Centreon answers 404 both for a missing resource and for a missing endpoint. `IsRouteNotFound` is true only for a missing endpoint.

## Supporting several Centreon versions

Check the version before calling an endpoint that only newer releases have:

```go
versions, err := client.Platform.Versions(ctx)
if err == nil && versions.AtLeast(25, 10) {
	// Hosts.Get and other 25.10 endpoints are available.
}
```

The commands and connectors endpoints changed in Centreon 26.10, so the client reads the version itself before using them. It requests `GET /platform/versions` once and caches the result, and a successful `Platform.Versions` call fills the cache too. A failed request for the version is not cached. A commands or connectors response in the wrong format for the cached version, a routing 404 from `Get`, `Update`, `Delete` or `Duplicate`, and a 400 from `Create` each drop it, so the next call requests it again. Before refusing an operation that needs a newer Centreon, the client requests the version again, so a server upgraded under a running client is not refused from the old value.

Use `AtLeast` rather than comparing the version fields yourself. They are strings, and `"9"` sorts after `"10"`. An unknown version counts as too old.

Some endpoints exist only when a feature flag is on:

```go
features, err := client.Platform.Features(ctx)
if err == nil && features.IsEnabled("notification") {
	// The notification endpoints are available.
}
```

An unknown flag counts as disabled. `Notifications` needs `notification`, `ResourceAccessRules` needs `resource_access_management`, and `Vault` needs `vault`.
