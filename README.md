# retryget-cli

Retrying HTTP GET runner with capped exponential backoff.

## Quick start

```sh
git clone https://github.com/iger07uk/retryget-cli
cd retryget-cli
go build -o retryget .
./retryget urls.txt --attempts 4
```

`urls.txt` contains one absolute URL per line. Blank lines and lines beginning with `#` are skipped.

```text
https://status.test/health
https://api.test/v1/items
# comment lines are ignored
```

Sample output:

```text
OK https://status.test/health status=200 attempts=1
OK https://api.test/v1/items status=200 attempts=3
```

Exit code is `0` when every URL returns a 2xx response, `1` when any URL fails, and `2` for usage or input errors.

## How it works

The runner opens the URL file, expects each non-comment line to be an absolute `http` or `https` URL, and issues GET requests with the configured timeout. Network errors and HTTP `429` or `5xx` responses are retried. Other `4xx` responses are reported immediately.

The wait between retries follows a capped exponential schedule. With the default settings the delays are `200ms`, `400ms`, `800ms`, then `1.6s`, never exceeding `3s`. The final failed attempt is reported without another wait.

## Options

| Flag | Default | Meaning |
| --- | --- | --- |
| `--attempts` | `4` | Total attempts per URL, from 1 to 10 |
| `--base-delay` | `200ms` | First backoff delay |
| `--max-delay` | `3s` | Upper bound for any backoff delay |
| `--timeout` | `10s` | Per-request HTTP timeout |

Flags may appear before or after the URL file. The URL file is required.

## Output format

Each line is prefixed with `OK` or `FAIL`. Successful lines include the URL, status code, and attempt count. Failed lines include either the status code or the transport error.

```text
FAIL https://api.test/missing status=404 attempts=1
FAIL https://slow.test/health attempts=4 error=context deadline exceeded
```

## Project layout

- `main.go` contains argument parsing, file loading, and reporting.
- `retry.go` contains the retry policy and request loop.
- `retry_test.go` covers backoff caps, retry limits, and non-retryable statuses.

## Development and tests

```sh
go test ./...
go vet ./...
```

The module uses only the Go standard library. No external dependencies or code generation are required.

## Limitations and license

The runner is sequential; it does not pool or rate-limit requests across URLs. It does not follow redirect chains beyond the `net/http` default policy. Released under the MIT License.
