# Test a receiver

## Run locally

Start in a clean checkout with Go 1.24 or newer. The mock and compatibility tests use only the Go standard library.

```sh
go test -count=1 ./...
go run ./cmd/mock
```

The disposable mock listens on `127.0.0.1:8080`. It accepts only the public example pair, stores no telemetry and prints a sequence number and response status for valid heartbeats. It is a test fixture. Never configure a real server with its credentials.

In another terminal run the following from the same directory. On Windows use `curl.exe`.

```sh
curl -i -H "Content-Type: application/json" --data-binary @examples/heartbeat.json http://127.0.0.1:8080/api/v1/heartbeat
```

| File | Expected result |
| --- | --- |
| [heartbeat.json](../examples/heartbeat.json) | 204 with no body |
| [bad-key.json](../examples/bad-key.json) | 401 despite a valid schema |
| [invalid-interval.json](../examples/invalid-interval.json) | 400 for an interval below five seconds |

## Exercise the mod

For a real mod test use HTTPS. Supply a certificate chain trusted by the game server and a matching private key outside the checkout. Choose an address reachable only from the test network. For example, replace the address and file paths below.

```sh
go run ./cmd/mock -listen 192.0.2.10:8443 -cert /path/to/chain.pem -key /path/to/key.pem
```

Point the mod at the HTTPS origin matching the certificate, including the port. Use the disposable pair from the valid fixture. Stop and restart the mock to test connection loss. Add `-failures 3 -status 503` to fail the first three valid requests and then recover automatically. Repeat with `-status 429` to simulate throttling. Confirm the game keeps running, attempts slow down and the next fresh snapshot succeeds without a backlog.

## Check an independent backend

The [compatibility suite](../compatibility_test.go) normally starts a temporary mock. To target another implementation set `DSG_CHECK_URL` to a test origin with no path or query. For a separate mock process use the following PowerShell commands.

```powershell
$env:DSG_CHECK_URL = "http://127.0.0.1:8080"
go test -count=1 -v -run '^TestCompatibility$' .
Remove-Item Env:DSG_CHECK_URL
```

For a different backend, use HTTPS with a trusted certificate. Set `DSG_CHECK_ID` and `DSG_CHECK_KEY` through the environment with a disposable pair provisioned by that backend. Never commit it. Clear all three variables after testing. The suite refuses redirects and allows plain HTTP only on numeric loopback addresses with the mock pair.

Use an isolated server record. The suite writes a snapshot twice, then checks rejection of a wrong key, invalid interval, malformed JSON, excessive size, wrong media type and unknown version. Allow eight requests in a burst for the suite. Separately verify that revocation takes effect immediately and rejected requests leave last contact unchanged. Run fault and recovery checks in a controlled environment.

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

The validator checks OpenAPI structure and each JSON example against the request schema. Go tests check wire behavior and constraints such as player count versus capacity. Formatting passes when `gofmt -l .` prints nothing.
