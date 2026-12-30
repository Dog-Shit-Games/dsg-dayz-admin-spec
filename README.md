# DSG Admin heartbeat specification

Build a backend for the [DayZ server mod](https://github.com/Dog-Shit-Games/dsg-dayz-admin-client) using the [OpenAPI contract](openapi.yaml) and [example requests](examples/). No DSG account or private package is required.

**Pre-Alpha candidate `0.2.0-pre.1`. Upgrade receivers first. The [migration guide](doc/contract.md#compatibility) covers both accepted request shapes and the [registry](doc/registry.md) explains which capabilities affect behavior.** Use disposable credentials for direct DayZ tests. DayZDiag 1.30.164484.93 accepted an invalid certificate for the wrong hostname. Real credentials require a [transport that verifies TLS](doc/contract.md#transport-safety).

With Go 1.24 or newer, run `go test ./...` or start a disposable receiver with `go run ./cmd/mock`.

See the [implementation and testing guides](doc/), [change log](CHANGELOG.md) and [MIT license](LICENSE).
