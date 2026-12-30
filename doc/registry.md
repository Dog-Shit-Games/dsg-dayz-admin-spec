# Capability and extension registry

The baseline is a one-way status report. The operator chooses the backend. Implementers can read this registry offline. No registry lookup, DSG account, vendor domain or negotiation service is needed.

## Capabilities

A current report carries 1–32 unique names in `capabilities`. Names match `^[a-z][a-z0-9_]{0,63}$`. Order has no meaning. Always include `reports_status`. Reject a missing baseline, duplicates, malformed names and values of the wrong type. Ignore unfamiliar valid names when choosing behavior.

Each fresh structured snapshot replaces the entire advertised set. Advertise a feature only when the reporter implements it and the operator has enabled it locally. A removed capability immediately ceases to be available. Never infer capabilities from a version string. An implementation that understands a feature must still check operator consent and permissions independently. Billing and subscription decisions belong to the backend.

Use `reports_` for data a peer can supply and `accepts_` for input it can process. An independent backend can always implement just the baseline and return `{}`. Features that require the other peer to act must wait for an explicit, mutually supported negotiation mechanism. There is no such mechanism in this candidate.

| Name | Direction | Meaning in 0.2.0-pre.1 |
| --- | --- | --- |
| `reports_status` | Reporter to receiver | Required. The reporter sends a complete status snapshot. |
| `accepts_status` | Reserved for a future receiver declaration | Would state that a receiver can accept status snapshots. No response field or negotiation exists today. |

A report carrying only `accepts_status` fails because `reports_status` is missing. Listing both has the same baseline effect as listing only `reports_status`. It does not opt in to a different acknowledgment, change permissions or authorize a receiver to send commands. Every successful response is HTTP 200 with the JSON object `{}`.

## Extensions

No extension names are registered. The optional `extensions` object contains at most 16 entries. Keys follow the same naming rule as capabilities and each value must be an object. Duplicate property names are invalid even inside otherwise ignored objects and arrays. All content counts toward the 8,192-byte request limit.

An illustrative fragment of a report from a future implementation follows.

```json
{
  "capabilities": ["reports_status", "example_future"],
  "extensions": {
    "example_future": {"sample": 3}
  }
}
```

The receiver still validates the complete baseline and the extension envelope. It ignores the unfamiliar capability and discards the extension without logging or storing its contents. It never treats these values as identity, authorization, a baseline override or executable instructions. Reporters should omit unused extension data. No sensitive information or player identifiers belong in this map.

## Proposing an addition

Document the name, direction, purpose, schema, limits, privacy implications and behavior when unsupported. Include interoperable examples and tests. Receivers must validate recognized extensions against their published schemas. A new optional feature must leave the baseline useful for independent implementations. Breaking changes to stable fields or authentication need a new major route and a migration plan.
