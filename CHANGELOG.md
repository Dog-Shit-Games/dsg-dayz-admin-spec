# Change log

## 0.2.0-pre.2 (candidate)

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
- Document the TLS verification requirement after a direct DayZ test accepted an invalid certificate for the wrong hostname.
- Send the configured interval with every snapshot so receivers can detect three missed intervals.
- Supply public examples, a local test receiver and a compatibility suite for independent implementations.
