# DSG Admin heartbeat specification

Build a backend for the [DayZ server mod](https://github.com/Dog-Shit-Games/dsg-dayz-admin-client) using the [OpenAPI contract](openapi.yaml) and [example requests](examples/). No DSG account or private package is required.

**Pre-Alpha candidate `0.2.0-pre.5`.** [Server FPS, mod inventory and a mission finish indication](doc/registry.md) are controlled by the client’s `config.json`. Receivers process supported features automatically when reported. Baseline receivers stay compatible and every success still returns `200 {}`. The [migration guide](doc/contract.md#compatibility) covers both request shapes. Examples are synthetic. Validate measurements and delivery on the target runtime.

Use disposable credentials for direct DayZ tests. DayZDiag 1.30.164484.93 accepted an invalid certificate for the wrong hostname. HTTP exposes credentials and telemetry in cleartext. We recommend [verified HTTPS](doc/contract.md#transport-safety) on public or untrusted networks. TLS is optional for every feature.

With Go 1.24 or newer, run `go test ./...` or start a disposable receiver with `go run ./cmd/mock`.

See the [implementation and testing guides](doc/), [change log](CHANGELOG.md) and [MIT license](LICENSE).
