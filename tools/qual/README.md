# Qualification Tool: Resource and Recovery Measurement

Reproducible setup for measuring resources and testing crash recovery of the
actual Linux binary with its built-in mock provider. Reference measurement:
[Phase 3 report](../../docs/reviews/V0_0_6_PHASE3_REPORT.md), Sections 9 and 4.
The tool runs offline with synthetic data: no real inference, no paid
providers, no network address outside the container.

## Build

    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o worker-mcp ./cmd/worker-mcp
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o driver-bin ./tools/qual

## Generate a Token

The tool requires a client token with the scope `worker:execute`. Generate a
test token using the worker's `token` subcommand; the inline entry has the
form `klient|<sha256-hex>|worker:execute|<RFC3339-Ablauf>`. Credentials do
not belong in this repository.

## Resource Measurement (One Container)

    docker run --rm -v "$PWD":/m:ro --entrypoint sh golang:1-alpine -c '
      cp /m/worker-mcp /worker-mcp && cp /m/driver-bin /driver-bin &&
      chmod +x /worker-mcp /driver-bin &&
      WORKER_TOKENS="..." LOAD_TOKEN="..." sh /m/tools/qual/measure.sh'

Procedure: start, wait for `/ready`, sample idle RSS for 30 seconds, then
60 seconds of load with 8 concurrent MCP sessions (`IDLE_SECONDS`,
`LOAD_SECONDS`, `CONCURRENCY` can be overridden). Output: IDLE_RSS,
LOAD_RSS and the `DRIVER_RESULT` line with orders, errors, throughput and
latency percentiles. The driver returns a nonzero exit code (3) if errors
occur, allowing harnesses to fail.

## Crash Recovery Test (Two Containers, Shared Database Path)

1. Start the worker detached (`docker run -d`, database on a bind mount),
   wait for `/ready`, run the load driver.
2. Run `docker kill -s KILL` **while** orders are in flight.
3. Restart with the same database path and verify:
   - log line `recovered interrupted attempts` with `held >= 1` and
     `released=0` (reservation remains held: no silent release, no double
     booking),
   - `worker-mcp verify <db>` reports `integrity=ok` and the booked totals,
   - further orders run normally afterwards.

## Reference Values from 2026-12-15 (Phase 3, 8 Concurrent Sessions, 60 s)

| Measurement | Value |
| --- | --- |
| Idle RSS | 14,940 kB, stable |
| RSS under load | mean 26,182 kB, peak 28,092 kB |
| Throughput | 72.7 orders/s, 0 errors |
| Latency | mean 110.1 ms, p95 119.5 ms |

Latency is dominated by the mock provider; the measurement demonstrates
stability and memory behavior, not real inference latency.
