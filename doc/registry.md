# Capability and extension registry

The baseline is a one-way status report. The operator chooses the backend. Implementers can read this registry offline. No registry lookup, DSG account, vendor domain or negotiation service is needed.

## Capabilities

A current report carries 1–32 unique names in `capabilities`. Names match `^[a-z][a-z0-9_]{0,63}$`. Order has no meaning. Always include `reports_status`. Reject a missing baseline, duplicates, malformed names and values of the wrong type. Ignore unfamiliar valid names when choosing behavior.

Each fresh structured snapshot replaces the entire advertised set. Advertise a feature only when the reporter implements it and the operator has enabled it locally. A removed capability immediately ceases to be available. Never infer capabilities from a version string. An implementation that understands a feature must still check operator consent and permissions independently. Billing and subscription decisions belong to the backend.

Use `reports_` for data a peer can supply and `accepts_` for input it can process. An independent backend can always implement just the baseline and return `{}`. Optional support is negotiated during provisioning. No discovery request, response field or secondary connection is defined.

| Name | Direction | Meaning in 0.2.0-pre.3 |
| --- | --- | --- |
| `reports_status` | Reporter to receiver | Required. The reporter sends a complete status snapshot. |
| `accepts_status` | Reserved | No effect. A receiver always accepts valid baseline reports from enrolled servers. |
| `reports_performance` | Reporter to receiver | Optional. Requires a current `extensions.performance` measurement in this same report. |
| `accepts_performance` | Receiver to operator at provisioning only | This destination accepts the optional measurement for this registration. Listing this name in a heartbeat conveys no authority. |
| `reports_inventory` | Reporter to receiver | Requires an approved mod list or a reference in `extensions.inventory`. |
| `accepts_inventory` | Receiver to operator at provisioning only | Permits inventory for this registration. |
| `reports_shutdown` | Reporter to receiver | Requires `extensions.shutdown` on this final report. |
| `accepts_shutdown` | Receiver to operator at provisioning only | Permits the mission finish indication for this registration. |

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

## Independent permissions

Every optional feature starts disabled. The receiver must explicitly provision its corresponding `accepts_` name for the exact HTTP or HTTPS origin and registration. The operator must separately enable the corresponding `reports_` feature locally for that same pair. Changing the scheme, host, port or registration requires new consent. For example, permission for `https://admin.example.com` never authorizes `http://admin.example.com` or vice versa. Review [transport risks](contract.md#transport-safety) before enabling HTTP. Use trusted provisioning outside the heartbeat. No acknowledgment, version, other permission or advertised capability conveys consent. Missing or conflicting settings disable only the affected feature.

Withdraw locally by omitting the pair from the next attempt. A receiver withdrawing permission immediately clears the corresponding data, stops retention and notifies the operator separately. An in-flight request cannot be recalled. Restrict access to the receiving operator. Never log these payloads.

For each recognized feature require its capability and object together or neither. Reject invalid pairs, extra members, duplicate names and malformed values with HTTP 400, including stale or unprovisioned submissions. Discard valid unprovisioned data and process status normally. Only a fresh, authorized snapshot may replace current data. Fresh omission, including a legacy report, clears that feature. Ignore provisional, repeated, conflicting and failed requests for this purpose. Treat data as stale once contact expires. Keep the 8,192-byte total limit. Omit any pair that cannot fit intact.

## Server performance

The [complete synthetic report](../examples/performance.json) adds one server-side observation to a normal structured heartbeat.

```json
{
  "capabilities": ["reports_status", "reports_performance"],
  "extensions": {"performance": {"server_fps": 42}}
}
```

### Measurement and validation

- Take a current server frame-rate reading while building the snapshot. Use server frames per second, never a player's rendering FPS. Round a finite reading within 0–1000 to the nearest whole number, rounding exact halves up. No averaging window is specified. Omit the pair if the source is unavailable, stale, nonfinite, outside that range before rounding or would exceed the request budget. Never clamp, reuse an earlier sample or synthesize a zero.
- Include `reports_status` as usual. Include `reports_performance` **if and only if** `extensions.performance` is present. Its only member is the required decimal integer `server_fps` from 0 through 1000 inclusive. Reject missing partners, extra members, duplicates, incorrect types, fractions, exponent notation and out-of-range values with HTTP 400, including on stale requests.
- A receiver recognizing this schema validates it even when acceptance is disabled. In that case discard a valid measurement and process the baseline normally. Older baseline-only receivers treat the capability and extension as unknown and still process status. Neither path logs the payload.
- Only a fresh, authorized snapshot replaces the current measurement. A fresh report without it, including a legacy report, clears it. Replayed, provisional, conflicting and failed reports cannot update or clear it. Once contact expires, mark any last reading stale. A measured zero is distinct from missing data. Absent or stale measurements leave game health unknown. No single FPS value establishes a crash or overall health.

FPS can reveal server load. Disclose this optional field and restrict access to the receiving operator. The performance extension adds no extra requests, player identifiers, inventory, historical series or commands. Keep the same interval, failure handling and nonblocking shutdown. Actual measurement support and overhead require testing on each target runtime.

## Approved mod inventory

The [full example](../examples/inventory.json) sends `{"revision":3,"mods":["Example Mod","Demo_2.0-Beta"]}` in `extensions.inventory`. The [reference](../examples/inventory-reference.json) sends only `{"revision":3}` for an unchanged list. Both require `reports_inventory`.

- Require a local operator allowlist of at most 32 distinct names. Send only names that match the current server inventory exactly, in allowlist order. DayZ reporters match `GetModInfos()` entries by `ModInfo.GetName()`. Use case-sensitive ASCII names of 1–64 characters. Start with a letter or digit. Subsequent characters can also include spaces, periods, underscores and hyphens. No trailing space. Never send unapproved names, paths, versions, authors, Workshop IDs, launch arguments or player data. Names may reveal private deployments. Validate the allowlist before enabling the feature.
- A full list contains 0–32 unique strings under those rules. An empty array means a successful observation with no approved matches. Omit the entire pair for unavailable or incomplete observations, missing consent or insufficient request budget. Never truncate a list or turn a failed read into an empty list.
- `revision` is the decimal integer sequence number of the first attempted report of this list in this run, from 1 through the current sequence. On a new run, a change or resuming after omission, send a full list with the current sequence as a new revision. Repeat a full list on each of the first two attempts of a run, after a failed delivery and every twentieth attempt. Keep the revision unchanged for repairs of the same list. Otherwise omit `mods` and send only the revision, strictly less than the current sequence. No extra requests. An HTTP 200 can acknowledge a provisional report without populating the cache.
- Resolve references only against the latest accepted inventory for this registration, credential generation, run and revision. Missing matches mean unknown. A subsequent full refresh can repair a missing list, including after receiver re-enrollment. Never borrow from another run, a provisional report or cleared data. A full refresh of a known revision must preserve its ordered list. A different revision in the same uninterrupted inventory stream must exceed the preceding accepted sequence. On inconsistent reuse or a backdated change, preserve baseline status, drop the list and treat inventory as unknown until a new revision after the previous accepted sequence or a cache reset. This state conflict leaves the normal HTTP 200 acknowledgment unchanged.

## Mission finish

The [final example](../examples/shutdown.json) pairs `reports_shutdown` with `extensions.shutdown` containing only `{"mission_finish":true}`. It discloses the timing of an orderly mission finish callback. It cannot establish process termination, successful shutdown, crash, operator intent or an outage.

Only on mission finish, an enabled reporter with an idle transport may attempt one final fresh asynchronous heartbeat using the usual run, next sequence, configured interval and endpoint. Skip it if busy, unavailable, missing permission or unable to build a valid report. Never wait for completion, retry, cancel a pending call to make room, send a separate message or delay shutdown. Delivery is best effort. All other features still require their own consent.

Apply ordinary validation, order, run confirmation and receipt-time rules. An accepted indication refreshes contact exactly like any other snapshot. Never force offline, terminate a run or alter confirmation deadlines because of this field. A subsequent fresh report without the indicator clears it. Absence conveys no shutdown information.

## Proposing an addition

Document the name, direction, purpose, schema, limits, privacy implications and behavior when unsupported. Include interoperable examples and tests. Receivers must validate recognized extensions against their published schemas. A new optional feature must leave the baseline useful for independent implementations. Breaking changes to stable fields or authentication need a new major route and a migration plan.
