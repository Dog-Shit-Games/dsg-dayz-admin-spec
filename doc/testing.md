# Test a receiver

## Run locally

Start in a clean checkout with Go 1.24 or newer. The mock and compatibility tests use only the Go standard library.

```sh
go test -count=1 ./...
go run ./cmd/mock
```

The disposable mock listens on `127.0.0.1:8080`. It accepts only the public example pair, keeps one latest snapshot and up to eight run watermarks in memory and prints an attempt count, status and fixed outcome for valid reports. Restarting clears all state. It never logs request bodies, keys or extension contents. It is a test fixture. Never configure a real server with its credentials.

Start the mock with `-performance` to provision its disposable registration for in-memory FPS retention. Without this flag it validates the recognized pair and discards the reading. Restart without the flag to withdraw permission and clear state. The [performance example](../examples/performance.json) uses synthetic data and sequence 2 for the same run as the baseline fixture. Post it in place of `heartbeat.json` after the first report and expect HTTP 200 with `{}` in either mode.

Add `-inventory` or `-shutdown` independently to retain approved names or a mission finish indication for the mock registration. Both default off. Restart without a flag to withdraw that permission. Use synthetic fixtures and disposable credentials for mock checks. Provision each feature separately for the configured HTTP or HTTPS origin and registration.

After sequence 2, submit [inventory](../examples/inventory.json), [reference](../examples/inventory-reference.json) and [shutdown](../examples/shutdown.json) in order. Each returns HTTP 200 with `{}`. Verify the in-memory list survives the reference only when enabled, then clears on the final report. The finish indicator requires its own permission and leaves the standard contact deadline intact. The [optional feature tests](../optional_test.go) exercise loss, run changes, conflicting revisions, repairs, invalid payloads and all eight combinations of receiver permissions. The external compatibility suite sends neither of these new features.

In another terminal run the following from the same directory. On Windows use `curl.exe`.

```sh
curl -i -H "Content-Type: application/json" --data-binary @examples/heartbeat.json http://127.0.0.1:8080/api/v1/heartbeat
```

| File | Expected result |
| --- | --- |
| [heartbeat.json](../examples/heartbeat.json) | 200 with `Content-Type: application/json` and `{}` |
| [bad-key.json](../examples/bad-key.json) | 401 despite a valid schema |
| [invalid-interval.json](../examples/invalid-interval.json) | 400 for an interval below five seconds |

The same filenames under [legacy/](../examples/legacy/) exercise the original format and produce the same status codes. Repeating the current fixture acknowledges the duplicate without refreshing contact. Repeating the legacy fixture refreshes contact. Both return the same JSON object.

## Exercise the mod

For HTTP testing, use `http://127.0.0.1:8080` and the disposable fixture pair with the mock above. Enable each feature independently. To isolate a scheme change, restart the mock with the same feature flags and TLS on the **same** host and port. Change only the scheme to `https://127.0.0.1:8080` without editing the grants. Verify that no optional fields are sent until the new origin is explicitly approved. Repeat in the opposite direction. Test a different registration separately with a receiver that supports it. HTTP exposes the entire report and credentials. DayZDiag 1.30.164484.93 accepted an invalid certificate for a different hostname. Never use real credentials directly in that runtime. Review the [transport recommendations](contract.md#transport-safety) before deployment.

For HTTPS testing, use the public example pair and a literal HTTPS loopback target. Run this on the same host as DayZ. Supply a test certificate covering the loopback address and its matching private key outside the checkout.

```sh
go run ./cmd/mock -listen 127.0.0.1:8080 -cert /path/to/chain.pem -key /path/to/key.pem
```

Point the mod at the HTTPS origin matching the certificate, including the port. Use the disposable pair from the valid fixture. Stop and restart the mock to test connection loss. Add `-failures 3 -status 503` to fail the first three valid requests and then recover automatically. Repeat with `-status 429` to simulate throttling. Confirm the game keeps running, attempts slow down and the next fresh snapshot succeeds without a backlog.

## Check an independent backend

The [compatibility suite](../compatibility_test.go) normally starts a temporary mock. To target another implementation set `DSG_CHECK_URL` to a test origin with no path or query. For a separate mock process use the following PowerShell commands.

```powershell
$env:DSG_CHECK_URL = "http://127.0.0.1:8080"
go test -count=1 -v -run '^TestCompatibility$' .
Remove-Item Env:DSG_CHECK_URL
```

The external test harness limits custom credentials to HTTPS with a trusted certificate. This safeguard applies only to the harness. HTTP implementations can run the fixture checks above. Set `DSG_CHECK_ID` and `DSG_CHECK_KEY` through the environment with a disposable pair provisioned by that backend. Never commit it. Clear all three variables after testing. The suite refuses redirects and allows plain HTTP only on numeric loopback addresses with the mock pair. These test-tool limits impose no restriction on configured HTTP origins in the protocol.

Use an isolated server record. Each default invocation generates one UUID v4 for the structured cases and sends 19 requests, including a rejection case that copies the registration ID into `instance_id`. Use a v4 registration to exercise the cross-field check independently of UUID format. Allow this burst on the isolated target. It exercises both shapes, repeated and delayed attempts, gaps, future vocabulary, bad credentials, invalid intervals, a mixed report, a missing baseline, duplicate nested names, malformed JSON, excessive size, wrong media type and an unknown route version.

For an extension-aware test registration, explicitly provision acceptance first. Set `DSG_CHECK_PERFORMANCE=1` only for that test invocation and clear it before changing destinations. This mode sends **24** requests. Between sequences 1 and 3 it sends a valid sample at 2, repeats it and expects HTTP 400 for the missing extension, missing capability and out-of-range FPS cases. The default **19** requests never send performance fields or require support for them. Use the default for independent status-only backends.

HTTP 200 alone cannot demonstrate ordering. Observe the receiver's local state with a controlled clock and disposable credentials. The [mock ordering tests](../history_test.go) show the same cases without requiring an administration API.

| Attempt | Expected observation |
| --- | --- |
| Run A sends sequence 1 and then 3 | The latest snapshot and receipt time advance on both. |
| Run A repeats 3 or sends 2 with a changed interval | Acknowledge each. The saved interval, snapshot and receipt time remain unchanged. |
| Run B starts at 1 while A is online | B is provisional. Keep A and its receipt time. |
| A sends 4, then B sends 2 | A stays current. B's advance signals a possible shared profile. |
| A falls silent for three intervals | No timer promotes B. A duplicate B2 still cannot refresh contact. |
| B sends 3 and then 5 within three B intervals after A expires | B3 starts confirmation. B5 takes over. |
| Legacy fixture arrives twice | Both refresh contact. B's independent sequence and freshness deadline stay unchanged. |
| B repeats 5 after the legacy report | Acknowledge without replacing the displayed legacy snapshot. |
| B sends 6 | B's snapshot becomes current again. |

Run the suite twice without clearing the registration. After each invocation the snapshot must show a distinct structured run at sequence 3. On the second invocation sequence 1 is provisional. Its repeat cannot confirm it. By default sequence 3 confirms the switch and neither the repeat nor the lower sequence can refresh its receipt time.

With performance enabled, sequence 2 confirms a switched run. Verify the latest value is 42, the repeat does not refresh contact, malformed reports cannot change state and sequence 3 removes the measurement. Check that receiver withdrawal immediately clears the sample and prevents retention. When the reporter opts out, verify its next request omits both fields. Compare the same host under similar player load with reporting disabled, healthy and during an extended outage. Record FPS, frame times, CPU, memory, retry volume, log growth and shutdown behavior. The mock cannot establish DayZ measurement availability or overhead.

On the dedicated server compare approved names against the actual runtime list. Verify no unapproved metadata leaves the host. Drop a full report and confirm a later full repairs it. Disable inventory, remove a grant and simulate unavailability. Check omission, cache clearing and a new revision when reporting resumes. Exercise mission finish with an idle and a busy transport, during an outage and with a delayed callback. Confirm at most one idle final attempt, no retry, no overlapping calls and no shutdown delay.

Separately verify immediate revocation and that malformed, unauthorized, throttled and failed requests leave state unchanged. Confirm discarded extension data never appears in logs or storage. Run fault and recovery checks in a controlled environment.

## Validate the specification

Run the same checks as [public CI](../.github/workflows/check.yml). Use Python 3.12 or later in a virtual environment for schema validation. On Windows replace `.verify/bin/python` with `.verify\Scripts\python.exe`.

```sh
python3 -m venv .verify
.verify/bin/python -m pip install -r scripts/requirements.txt
.verify/bin/python scripts/validate.py
gofmt -l .
go vet ./...
go test -count=1 ./...
```

The validator checks OpenAPI structure, the empty acknowledgment, both fixture families, their exact schema branches and selected boundary cases. Go tests check wire behavior and constraints such as player count versus capacity. Formatting passes when `gofmt -l .` prints nothing.
