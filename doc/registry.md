# Capability and extension registry

The baseline is a one-way status report. The operator chooses the backend. Implementers can read this registry offline. No registry lookup, DSG account, vendor domain or negotiation service is needed.

## Capabilities

A current report carries 1–32 unique names in `capabilities`. Names match `^[a-z][a-z0-9_]{0,63}$`. Order has no meaning. Always include `reports_status`. Reject a missing baseline, duplicates, malformed names and values of the wrong type. Ignore unfamiliar valid names when choosing behavior.

Each fresh structured snapshot replaces the entire advertised set. Advertise a feature only when the reporter implements it and the operator has enabled it locally. A removed capability immediately ceases to be available. Never infer capabilities from a version string. An implementation that understands a feature must still check operator consent and permissions independently. Billing and subscription decisions belong to the backend.

Use `reports_` for data a peer can supply and `accepts_` for input it can process. An independent backend can always implement just the baseline and return `{}`. Optional performance support is negotiated during provisioning. No discovery request, response field or secondary connection is defined.

| Name | Direction | Meaning in 0.2.0-pre.2 |
| --- | --- | --- |
| `reports_status` | Reporter to receiver | Required. The reporter sends a complete status snapshot. |
| `accepts_status` | Reserved | No effect. A receiver always accepts valid baseline reports from enrolled servers. |
| `reports_performance` | Reporter to receiver | Optional. Requires a current `extensions.performance` measurement in this same report. |
| `accepts_performance` | Receiver to operator at provisioning only | This destination accepts the optional measurement for this registration. Listing this name in a heartbeat conveys no authority. |

A report carrying only `accepts_status` fails because `reports_status` is missing. Listing both has the same baseline effect as listing only `reports_status`. It does not opt in to a different acknowledgment, change permissions or authorize a receiver to send commands. Every successful response is HTTP 200 with the JSON object `{}`.

## Extensions

The optional `extensions` object contains at most 16 entries. Keys follow the same naming rule as capabilities and each value must be an object. Duplicate property names are invalid even inside otherwise ignored objects and arrays. All content counts toward the 8,192-byte request limit.

An illustrative fragment of a report from a future implementation follows.

```json
{
  "capabilities": ["reports_status", "example_future"],
  "extensions": {
    "example_future": {"sample": 3}
  }
}
```

The receiver still validates the complete baseline and the extension envelope. It ignores the unfamiliar capability and discards the extension without logging or storing its contents. It never treats these values as identity, authorization, a baseline override or executable instructions. Reporters should omit unused extension data. No credentials or player identifiers belong in this map.

## Server performance

The [complete synthetic report](../examples/performance.json) adds one server-side observation to a normal structured heartbeat.

```json
{
  "capabilities": ["reports_status", "reports_performance"],
  "extensions": {"performance": {"server_fps": 42}}
}
```

### Provision and withdraw

1. **Default off.** A receiver supporting this feature explicitly declares `accepts_performance` for the chosen HTTPS origin and registration through trusted provisioning, for example alongside its operator instructions. The receiver enables acceptance for that registration. No central service or standard provisioning API is required.
2. **Confirm locally.** The operator separately opts into sending performance for that exact origin and registration in the reporter profile. Require both decisions. Changing the destination or registration requires a new agreement. An HTTP 200, a version string or a capability sent by the reporter cannot establish receiver consent. With absent, unknown or conflicting settings, send only baseline status.
3. **Stop immediately on local withdrawal.** Omit both fields from the next and all subsequent attempts until re-enabled. The receiver must stop using and clear its current reading immediately on withdrawal of its own permission. Notify the reporter operator out of band to disable sending too. An in-flight request cannot be recalled and the acknowledgment cannot communicate a policy change.

### Measurement and validation

- Take a current server frame-rate reading while building the snapshot. Use server frames per second, never a player's rendering FPS. Round a finite reading within 0–1000 to the nearest whole number, rounding exact halves up. No averaging window is specified. Omit the pair if the source is unavailable, stale, nonfinite, outside that range before rounding or would exceed the request budget. Never clamp, reuse an earlier sample or synthesize a zero.
- Include `reports_status` as usual. Include `reports_performance` **if and only if** `extensions.performance` is present. Its only member is the required decimal integer `server_fps` from 0 through 1000 inclusive. Reject missing partners, extra members, duplicates, incorrect types, fractions, exponent notation and out-of-range values with HTTP 400, including on stale requests.
- A receiver recognizing this schema validates it even when acceptance is disabled. In that case discard a valid measurement and process the baseline normally. Older baseline-only receivers treat the capability and extension as unknown and still process status. Neither path logs the payload.
- Only a fresh, authorized snapshot replaces the current measurement. A fresh report without it, including a legacy report, clears it. Replayed, provisional, conflicting and failed reports cannot update or clear it. Once contact expires, mark any last reading stale. A measured zero is distinct from missing data. Absent or stale measurements leave game health unknown. No single FPS value establishes a crash or overall health.

FPS can reveal server load. Disclose this optional field and restrict access to the receiving operator. No extra requests, player identifiers, inventory, historical series, disconnect message or commands are defined. Keep the same interval, failure handling and nonblocking shutdown. Actual measurement support and overhead require testing on each target runtime.

## Proposing an addition

Document the name, direction, purpose, schema, limits, privacy implications and behavior when unsupported. Include interoperable examples and tests. Receivers must validate recognized extensions against their published schemas. A new optional feature must leave the baseline useful for independent implementations. Breaking changes to stable fields or authentication need a new major route and a migration plan.
