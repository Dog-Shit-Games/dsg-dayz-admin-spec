# Implement a heartbeat receiver

The operator chooses a backend and gives each game server a separate credential pair. Generate a random UUID and a high-entropy opaque key for each server. Provide the operator with `api_url` (the HTTPS origin), `client_id` and `api_key` for the mod's `$profile:DSGAdmin/config.json`. Store a key verifier and support rotation and revocation. The protocol has no dependency on a particular login or account system.

## Transport safety

**Never send a real key directly through DayZDiag 1.30.164484.93.** A live test with disposable credentials accepted an invalid certificate for the wrong hostname. An HTTPS URL alone does not establish that this runtime authenticated the receiver.

Use a transport that checks the certificate chain, matches the configured hostname and refuses redirects before sending real credentials. Confirm rejection of untrusted certificates and name mismatches with disposable credentials on the intended installation. If these checks fail or remain unverified, keep real credentials out of the mod and use only disposable test data. Never disable certificate checks.

## Receive a snapshot

1. Accept `POST /api/v1/heartbeat` over trusted HTTPS with `Content-Type: application/json`. Decode one UTF-8 JSON object up to 8,192 bytes. Match the exact field names in the [example](../examples/heartbeat.json). Reject duplicates, unknown fields and invalid types. Integer fields use decimal notation without fractions or exponents.
2. Validate the [OpenAPI constraints](../openapi.yaml). Also enforce `player_count <= max_players`. The candidate requires all eight telemetry fields. Counts are aggregate. Never include player identifiers, remote commands or a tenant ID.
3. Check `auth.client_id` and `auth.api_key` as one pair. Resolve the server and its owner from that pair. Never put secrets in URLs, logs or responses. Disable request body logging at the proxy and application. Treat all display fields as untrusted text.
4. For a valid request, save the latest snapshot, the configured interval and the receiver's receipt time together. A repeated snapshot refreshes contact. Return **HTTP 200**, `Content-Type: application/json` and the body `{}`. A rejected request leaves the previous snapshot and time unchanged.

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

## Detect lost contact

Report **Never connected** until the first valid request. Report **Online** while elapsed time is less than three times the last accepted `heartbeat_interval_seconds`. At the threshold report **Offline**. The next valid snapshot restores **Online** immediately. Offline indicates lost contact. It cannot prove the game stopped.

| Last accepted interval | Last contact | First offline time |
| --- | --- | --- |
| 15 seconds (default) | 12:00:00 | 12:00:45 |
| 60 seconds | 12:00:00 | 12:03:00 |

The configured interval stays in the range 5–3,600 seconds during failures. Only the next attempt is delayed. Use one asynchronous request at a time, finite timeouts, bounded backoff with jitter and limited logs. Discard missed snapshots. Gameplay, startup and shutdown must continue during extended outages.

## Compatibility

`0.1.0-pre.1` identifies this candidate. Pin the same revision in the mod and receiver. The `v1` route is provisional. [Bohemia's REST API](https://github.com/BohemiaInteractive/DayZ-Script-Diff/blob/806f1085c4f350b96ea2adfb314d16738f634659/scripts/3_game/http/restapi.c#L108-L128) documents setting Content-Type. The DayZDiag probe confirmed that `SetHeader` only sets Content-Type. Send both credentials in the JSON `auth` object only. Never retry with a different credential format.

Before tagging a stable contract, verify the transport and all telemetry fields on the target dedicated server. Record the result without including credentials or request bodies.

Pre-releases can change. After v1 is stable, patch versions clarify existing behavior. Minor versions preserve compatibility with existing senders and receivers. Adding a field to a closed request object breaks older receivers, so change the major route for such additions, renamed fields, stricter validation or a new authentication format. Keep the prior route available while clients migrate. Record changes in the [change log](../CHANGELOG.md).
