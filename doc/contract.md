# Implement a heartbeat receiver

The operator chooses a backend and gives each game server a separate credential pair. Generate a random UUID and a high-entropy opaque key for each server. Provide the operator with `api_url` (the HTTP or HTTPS origin), `client_id` and `api_key` for the mod's `$profile:DSGAdmin/config.json`. Store a key verifier and support rotation and revocation. The protocol has no dependency on a particular login or account system.

The operator controls the destination and can switch to an independent implementation. Send reports only to the configured origin. Never fall back to a vendor endpoint, discover another receiver or contact a registry. A valid report needs no DSG account, proprietary library or secondary service.

## Transport safety

**Never send a real key directly through DayZDiag 1.30.164484.93.** A live test with disposable credentials accepted an invalid certificate for the wrong hostname. An HTTPS URL alone does not establish that this runtime authenticated the receiver.

The operator can explicitly choose HTTP or HTTPS for baseline reports and all three optional features. TLS support is optional for both reporters and receivers. Never follow redirects or switch schemes automatically.

HTTP exposes the client ID, API key and complete report, including reported mod names. Anyone on the network path could read or change the traffic and reuse the key. We recommend reserving HTTP for isolated, trusted paths and using verified HTTPS on public or untrusted networks.

For HTTPS, we recommend verifying the certificate chain and configured hostname. Confirm rejection of untrusted certificates and name mismatches with disposable credentials on the intended installation. If these checks fail or remain unverified, use only disposable test data on that transport. Never disable certificate checks.

## Build the report

Send a complete [current snapshot](../examples/heartbeat.json) on each attempt. Use exactly these fields. The [OpenAPI schema](../openapi.yaml) defines the limits.

| Field | Meaning |
| --- | --- |
| `auth` | Existing `client_id` and `api_key` pair. Credentials go only in this object. |
| `instance_id` | Public lowercase UUID v4 generated once per reporter lifetime. A restart generates a new UUID. It MUST differ from `auth.client_id`. Never copy it into an operator profile or use it to identify an owner. |
| `sequence_number` | Integer starting at 1 for the first attempted POST. Consume one number per attempt, even on timeout. Gaps are valid. Start a new run before exceeding 2,147,483,647. |
| `capabilities` | Unique names including `reports_status`. See the [registry](registry.md). |
| `agent` | Reporting software's `name` and `version`. Both are nonblank strings up to 64 characters. Independent agents use their own names. |
| `server` | Display `name`, `game_version`, `map` and `max_players`. |
| `status` | `uptime_seconds`, aggregate `player_count` and configured `heartbeat_interval_seconds`. |
| `extensions` | Optional map of named JSON objects. Omit it when unused. [Each optional feature](registry.md#client-configuration) is enabled locally by the operator. |

Never include player identifiers, remote commands or tenant IDs. Validate all fields even on stale reports. Never depend on optional capabilities or extension contents to interpret the baseline snapshot.

Leave each feature off unless the operator enables it in `config.json`. Pair each advertised capability with its corresponding object. See [server FPS](registry.md#server-performance), [mod inventory](registry.md#mod-inventory) and [mission finish](registry.md#mission-finish). Never use an extra request, retry or acknowledgment to discover support.

## Receive a snapshot

1. Accept `POST /api/v1/heartbeat` at the configured HTTP or HTTPS origin with `Content-Type: application/json`. Decode one UTF-8 JSON object up to 8,192 bytes. Reject duplicate names at every depth, including inside arrays in ignored extensions. Match decoded names with exact case. Use decimal integers without fractions or exponents for defined integer fields.
2. Select exactly one complete body shape. Reject hybrids and extra fields outside the extension map. Apply the schema and require `player_count <= max_players`. Reject a structured report with `instance_id == auth.client_id` with HTTP 400 before authentication or any state change. Enforce [recognized extension schemas and pairing](registry.md#client-configuration). Discard unknown extension contents without logging or storing them.
3. Authenticate the pair and resolve the server and owner from it. Never put secrets in URLs, logs or responses. Disable body logging at the proxy and application. Treat display fields as untrusted text.
4. Apply [ordering](#order-reports) atomically for that server and credential generation. Store the fresh snapshot, interval and receiver receipt time together. Process supported features directly from the reported capabilities and extensions. Clear omitted current values on each fresh replacement. Errors and stale reports leave the snapshot unchanged.
5. For every successful acknowledgment return **HTTP 200**, `Content-Type: application/json` and `{}`. This is the only success body. It confirms receipt even when the snapshot did not advance.

DayZDiag 1.30.164484.93 treated HTTP 204 with an empty body as a REST failure. The same test succeeded with the JSON acknowledgment. Keep the response object empty to avoid returning commands or data to the mod.

| HTTP status | Meaning |
| --- | --- |
| 400 | Invalid JSON, shape or values, including malformed or missing credentials |
| 401 | Well-formed credential pair is unknown, incorrect or revoked |
| 404 | Unsupported API path or version |
| 405 | Wrong method for this path |
| 413 | Body exceeds 8,192 bytes |
| 415 | Missing or incorrect media type |
| 429 | Too many requests |
| 503 | Service temporarily unavailable |

Clients ignore error bodies. Limit request rates without preventing a normal server from checking in every five seconds. Allow a small burst for tests and restarts.

## Order reports

A sequence orders attempts within one run. UUIDs cannot establish which process started first. Switching runs is best effort. One delayed first delivery cannot displace a running reporter, but two delayed, increasing reports can look like a restart. No operator action is required for a single surviving reporter to recover.

Keep the current structured run and a bounded history per credential generation, separate from the displayed snapshot. For each remembered ID store the highest valid authenticated sequence observed, including provisional and conflicting attempts. The mock keeps the current ID and seven others. Insert new IDs and displaced current IDs at the front of the other IDs, dropping the oldest on overflow. Remove a promoted ID from that list. Document your retention limit. An evicted ID looks new.

Apply the **first matching rule** using receiver receipt time. Every row returns HTTP 200 with `{}`. Only an acceptance or a legacy update changes the displayed snapshot, interval and last contact.

| Report | Receiver action |
| --- | --- |
| Exact legacy snapshot | Refresh contact. Preserve all structured state, including deadlines. |
| First structured report for this credential generation | Accept immediately, even if the sequence starts above one. |
| Equal or lower sequence for any remembered ID | Ignore. Preserve all state, even after expiry. |
| Higher sequence from the current run | Accept immediately. |
| Previously unseen ID | Remember as provisional. |
| Higher sequence for an unexpired provisional ID | Accept this new report and make its run current. Gaps are valid. |
| Other advancing ID while the current run is fresh | Update only that ID's watermark, clear its expired confirmation and flag a possible shared profile locally. |
| Other advancing ID after current expiry | Remember as provisional, even for a displaced run. |

A provisional report opens a confirmation window of three times **its own** reported interval. Each ID has its own window. Every structured acceptance cancels **all** pending confirmations, preserves retained watermarks and sets current freshness to three times the accepted interval. Both windows end at the exact threshold. Expiry alone never publishes a stored report. A run that lost its confirmation must wait until current expiry and send two further increasing reports within a new window to take over.

- B1 arrives before a delayed A1. B2 advances normally and cancels A's provisional status. Further A advances while B stays fresh signal possible overlap. Check for copied profiles and give distinct credentials to separate servers.
- After a restart, C1 starts confirmation and C3 takes over if no structured acceptance intervenes and the window is still open. The dashboard usually changes one interval after the first report.
- If B is actually still running and C goes silent, B can recover. Once C expires, B must send a sequence above its retained watermark and then another higher sequence within the window. Only that second report restores contact. Replays never count.

## Detect lost contact

Report **Never connected** until the first snapshot update. Report **Online** while elapsed time is less than three times the last accepted `heartbeat_interval_seconds`. At the threshold report **Offline**. The next fresh snapshot restores **Online** immediately. Offline indicates lost contact. It cannot prove the game stopped.

| Last accepted interval | Last contact | First offline time |
| --- | --- | --- |
| 15 seconds (default) | 12:00:00 | 12:00:45 |
| 60 seconds | 12:00:00 | 12:03:00 |

The configured interval stays in the range 5â€“3,600 seconds during failures. Only the next attempt is delayed. Use one asynchronous request at a time, finite timeouts, bounded backoff with jitter and limited logs. Discard missed snapshots. Gameplay, startup and shutdown must continue even if the receiver is unavailable for a week. Do not block the game thread, replay a backlog or enable remote commands.

## Compatibility

`0.2.0-pre.5` keeps the provisional `/api/v1/heartbeat` route. The [0.1.0-pre.1 body](../examples/legacy/heartbeat.json) remains a complete flat alternative during migration. It contains `auth`, `server_name`, `map`, `game_version`, `mod_version`, `player_count`, `max_players`, `uptime_seconds` and `heartbeat_interval_seconds`. It has no run identifier, sequence or capabilities. Do not synthesize ordering information for it.

Upgrade receivers to `0.2.0-pre.5` before enabling FPS on updated agents. Earlier receivers can reject the entire heartbeat above 1000 FPS. Older agents remain compatible.

Starting with `0.2.0-pre.4`, receivers automatically process supported telemetry, including valid reports from older agents. Review older clients before upgrading the receiver. Disable any unwanted reporting at its source. To migrate the DayZ mod, replace the previous text grants with [local JSON options](registry.md#client-configuration). Existing profiles without those options keep sending baseline status. Inventory now exposes eligible names beyond any previous allowlist. Remove obsolete grants to prevent accidental reuse on rollback.

Before upgrading from earlier candidates, migrate private uses of `reports_inventory`, `reports_shutdown`, `extensions.inventory` and `extensions.shutdown`. Candidate `0.2.0-pre.2` treated these names as unknown. If upgrading from `0.2.0-pre.1`, also check `reports_performance` and `extensions.performance`. Current receivers validate every recognized pair. Other unknown names retain their previous behavior. Disable affected features before rolling back.

1. **Upgrade receivers first.** Keep existing reporters running. Test both fixture families, rejection of mixed shapes and preservation of contact on repeated or lower retained sequences.
2. **Upgrade reporters after verifying compatibility.** Pin the candidate revision. Send only the new shape. Never retry a rejection by switching formats or changing credentials. Review the [transport recommendations](#transport-safety) and test with disposable data.
3. **Roll back reporters first if needed.** Dual readers still accept exact legacy reports. Keep them deployed until no new reporters depend on them. Announce any future retirement of the legacy shape before removing it.

[Bohemia's REST API](https://github.com/BohemiaInteractive/DayZ-Script-Diff/blob/806f1085c4f350b96ea2adfb314d16738f634659/scripts/3_game/http/restapi.c#L108-L128) documents setting Content-Type. The DayZDiag probe confirmed that `SetHeader` only sets Content-Type. Keep authentication in the JSON body.

Before tagging a stable contract, verify the transport and all telemetry fields on the target dedicated server. Record the result without including credentials or request bodies.

Pre-releases can change. After v1 is stable, patch versions clarify existing behavior. Minor versions preserve compatibility with existing senders and receivers. Adding a field to a closed request object breaks older receivers, so change the major route for such additions, renamed fields, stricter validation or a new authentication format. Keep the prior route available while clients migrate. Record changes in the [change log](../CHANGELOG.md).
