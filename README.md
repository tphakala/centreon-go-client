# centreon-go-client

[![CI](https://github.com/tphakala/centreon-go-client/actions/workflows/ci.yml/badge.svg)](https://github.com/tphakala/centreon-go-client/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/tphakala/centreon-go-client/v2.svg)](https://pkg.go.dev/github.com/tphakala/centreon-go-client/v2)
[![codecov](https://codecov.io/gh/tphakala/centreon-go-client/branch/main/graph/badge.svg)](https://codecov.io/gh/tphakala/centreon-go-client)
[![Go Version](https://img.shields.io/github/go-mod/go-version/tphakala/centreon-go-client)](go.mod)
[![Latest tag](https://img.shields.io/github/v/tag/tphakala/centreon-go-client?sort=semver&label=release)](https://github.com/tphakala/centreon-go-client/tags)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/tphakala/centreon-go-client/badge)](https://scorecard.dev/viewer/?uri=github.com/tphakala/centreon-go-client)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
[![Sponsor](https://img.shields.io/github/sponsors/tphakala?logo=githubsponsors&color=ea4aaa&label=Sponsor)](https://github.com/sponsors/tphakala)

Go client for the [Centreon Web REST API](https://docs-api.centreon.com/api/centreon-web/).

The Centreon API takes some getting used to: updates are PATCH on one resource and PUT on the next, some routes exist only on newer releases, and a few return credentials in cleartext. This library handles those differences behind one typed Go API, so your code works with hosts, services and downtimes instead of endpoints.

- **Broad coverage:** hosts, services, templates, groups, dashboards, tokens, downtimes, acknowledgements and real-time status.
- **Easy listing:** iterators that fetch pages on demand, and search filters you can combine.
- **Session handling:** logs in again when a session expires, or uses an API token.
- **Version aware:** detects the Centreon version and tells a missing endpoint from a missing resource.
- **Careful with secrets:** API tokens, proxy passwords, login provider credentials and vault credentials are redacted when printed or logged.
- **Standard library only:** no third-party runtime dependencies.

## Install

```bash
go get github.com/tphakala/centreon-go-client/v2
```

Requires Go 1.27 or later. Some endpoints need Centreon 25.10 or later; the documentation marks them. Centreon 26.10 is supported, including its changed commands and connectors endpoints.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	centreon "github.com/tphakala/centreon-go-client/v2"
)

func main() {
	client, err := centreon.NewClient("https://centreon.example.com",
		centreon.WithAPIToken(os.Getenv("CENTREON_TOKEN")),
	)
	if err != nil {
		log.Fatal(err)
	}

	prod := centreon.WithSearch(centreon.Lk("name", "prod-%"))
	for host, err := range client.Hosts.All(context.Background(), prod) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%d: %s (%s)\n", host.ID, host.Name, host.Address)
	}
}
```

To log in with a username and password instead, see [Authentication](doc/client.md#authentication).

## Documentation

- [Client setup](doc/client.md): authentication, options, logging, errors, supporting several Centreon versions
- [Listing and searching](doc/querying.md): pagination, search filters, resource status filters
- [Configuration](doc/configuration.md): supported resources, updates, custom macros, applying changes
- [Monitoring](doc/monitoring.md): real-time status, downtimes, acknowledgements, bulk actions
- [Administration](doc/administration.md): platform information and topology, tokens, authentication providers, proxy
- [API reference](https://pkg.go.dev/github.com/tphakala/centreon-go-client/v2) on pkg.go.dev

Contributions are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Sponsor

centreon-go-client is maintained in my own time. If it is useful to you or your project, you can support continued maintenance through GitHub Sponsors; sponsorship is entirely optional and never gates any feature.

[![Sponsor on GitHub](https://img.shields.io/github/sponsors/tphakala?logo=githubsponsors&color=ea4aaa&label=Sponsor%20%40tphakala)](https://github.com/sponsors/tphakala)

## License

Apache License 2.0. See [LICENSE](LICENSE).
