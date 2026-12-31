# Change log

## 0.2.0-pre.5 (candidate)

- Accept server FPS across the full non-negative signed 32-bit range. Upgrade receivers before agents that report more than 1000 FPS.

## 0.2.0-pre.4

- Enable optional telemetry through [client configuration](doc/registry.md#client-configuration). Receivers automatically process supported pairs on fresh authenticated reports. Review clients before upgrading. The heartbeat format is unchanged.
- Report the first 32 distinct eligible mod names in engine order. Enabling inventory may now expose previously excluded private names.
- Remove the mock's `-performance`, `-inventory` and `-shutdown` flags and corresponding `Mock.Accept*` fields. Start with `go run ./cmd/mock`.

## 0.2.0-pre.3

- Allow HTTP and HTTPS for all three optional features with separate consent per exact origin and registration. Scheme changes require fresh consent. HTTP exposes credentials and reports. Verified HTTPS is recommended on public networks. The wire format is unchanged.
- Add independently provisioned [approved mod inventory](doc/registry.md#mod-inventory) and a [best-effort mission finish indication](doc/registry.md#mission-finish). Both are off by default. Keep the FPS, baseline and legacy rules, contact expiry, ordering and acknowledgment unchanged.
- Migrate private uses of `reports_inventory`, `reports_shutdown`, `extensions.inventory` and `extensions.shutdown` before upgrading. Receivers now validate both pairs even when retention is disabled.
- Add synthetic fixtures and independent `-inventory` and `-shutdown` mock flags. Keep the external compatibility suite unchanged.

## 0.2.0-pre.2

- Register [optional server performance](doc/registry.md#server-performance) with explicit per-destination provisioning. Send `reports_performance` and the bounded `extensions.performance.server_fps` together or omit both.
- Before upgrading a receiver, migrate private uses of either new name. Pre.1 accepted them independently with arbitrary extension object contents. Pre.2 validates the pair even when collection is off. Unrelated unknown vocabulary, baseline and legacy reports, transport, ordering, size limits and acknowledgments are unchanged.
- Add a synthetic [example](examples/performance.json), mock opt-in and optional compatibility cases. The default external test remains baseline-only.

## 0.2.0-pre.1

- Upgrade receivers first. During migration the same endpoint accepts either the exact legacy body or the new report. Mixed shapes fail validation. See [migration and rollback](doc/contract.md#compatibility).
- Group agent, server and status fields. Require a per-run UUID v4, an attempt sequence and the `reports_status` capability. Keep the existing credentials, route, 8,192-byte limit and HTTP 200 `{}` acknowledgment.
- Require distinct registration and run IDs. Suppress repeated and lower retained sequences. Confirm a switch with two increasing reports and allow displaced reporters to recover after expiry. Cross-run ordering is best effort. See [ordering](doc/contract.md#order-reports). Legacy retries still refresh contact.
- Publish the [capability and extension registry](doc/registry.md). Discard unknown extension data. No response negotiation or commands are enabled.
- Update the mock and compatibility suite for both shapes. Preserve [legacy fixtures](examples/legacy/) for independent implementations.

## 0.1.0-pre.1

- Define HTTPS `POST /api/v1/heartbeat`, eight telemetry fields and JSON credentials.
- Require HTTP 200 with `Content-Type: application/json` and `{}` on success. DayZDiag 1.30.164484.93 reported an empty 204 as a failure.
- Document a direct DayZ test that accepted an invalid certificate for the wrong hostname and the original guidance on TLS verification.
- Send the configured interval with every snapshot so receivers can detect three missed intervals.
- Supply public examples, a local test receiver and a compatibility suite for independent implementations.
