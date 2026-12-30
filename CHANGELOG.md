# Change log

## 0.1.0-pre.1 (candidate)

- Define HTTPS `POST /api/v1/heartbeat`, eight telemetry fields and JSON credentials.
- Require HTTP 200 with `Content-Type: application/json` and `{}` on success. DayZDiag 1.30.164484.93 reported an empty 204 as a failure.
- Document the TLS verification requirement after a direct DayZ test accepted an invalid certificate for the wrong hostname.
- Send the configured interval with every snapshot so receivers can detect three missed intervals.
- Supply public examples, a local test receiver and a compatibility suite for independent implementations.

This candidate can change after the dedicated server test. See [compatibility and release rules](doc/contract.md#compatibility).
