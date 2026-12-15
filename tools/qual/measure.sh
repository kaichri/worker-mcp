#!/bin/sh
# Resource measurement of a real worker-mcp Linux binary: idle RSS sampling,
# then a synthetic load phase through the MCP HTTP endpoint with the built-in
# mock provider, sampling the worker process RSS throughout. Runs INSIDE a
# Linux container; see README.md in this directory for the full procedure.
#
# Expected layout inside the container:
#   /worker-mcp    statically built worker binary (GOOS=linux)
#   /driver-bin    statically built load driver (go build ./tools/qual)
# Required environment (no defaults, no credentials in this repository):
#   WORKER_TOKENS  inline token entry, e.g. qual|<sha256>|worker:execute|<RFC3339>
#   LOAD_TOKEN     the plaintext bearer token matching that entry
# Optional: IDLE_SECONDS (30), LOAD_SECONDS (60), CONCURRENCY (8)
set -u
: "${WORKER_TOKENS:?WORKER_TOKENS is required}"
: "${LOAD_TOKEN:?LOAD_TOKEN is required}"
export WORKER_PROVIDER=mock
export WORKER_MOCK_DELAY_MS=0
export WORKER_MOCK_COST_USD=0.000001
export WORKER_MOCK_BOUND_USD=0.000001
export WORKER_MOCK_QUOTA_REMAINING_USD=1000
export WORKER_REQUEST_LIMIT_USD=0.001
export WORKER_MONTH_LIMIT_USD=1000
export WORKER_DB_PATH=/tmp/qual.db
export WORKER_LISTEN_ADDR=127.0.0.1:8080
export WORKER_HEALTH_ADDR=127.0.0.1:8081
export WORKER_RATE_LIMIT=100000
export WORKER_ORDER_RATE_LIMIT=100000
export WORKER_ALLOWED_HOSTS=localhost,127.0.0.1
IDLE_SECONDS=${IDLE_SECONDS:-30}
LOAD_SECONDS=${LOAD_SECONDS:-60}
CONCURRENCY=${CONCURRENCY:-8}

/worker-mcp serve >/tmp/worker.log 2>&1 &
WPID=$!
i=0
until wget -q -T 1 -O /dev/null http://127.0.0.1:8081/ready 2>/dev/null; do
  i=$((i+1))
  if [ "$i" -gt 150 ]; then echo "worker did not become ready"; cat /tmp/worker.log; exit 1; fi
  sleep 0.2
done
echo "== worker ready (pid $WPID)"

rss() { awk '/VmRSS/ {print $2}' "/proc/$1/status" 2>/dev/null; }
summarize() { echo "$1 min=$(sort -n "$2" | head -n1) max=$(sort -n "$2" | tail -n1) avg=$(awk '{s+=$1;n++} END{if(n>0) printf "%d", s/n; else print 0}' "$2") samples=$(wc -l < "$2")"; }

: > /tmp/idle_rss.txt
end=$(( $(date +%s) + IDLE_SECONDS ))
while [ "$(date +%s)" -lt "$end" ]; do
  r=$(rss $WPID); [ -n "$r" ] && echo "$r" >> /tmp/idle_rss.txt
  sleep 2
done
summarize IDLE_RSS /tmp/idle_rss.txt

DRIVER_EXIT=0
TARGET=http://127.0.0.1:8080/mcp TOKEN="$LOAD_TOKEN" DURATION_MS=$((LOAD_SECONDS*1000)) CONCURRENCY=$CONCURRENCY /driver-bin >/tmp/driver.txt 2>&1 &
DPID=$!
: > /tmp/load_rss.txt
while kill -0 $DPID 2>/dev/null; do
  r=$(rss $WPID); [ -n "$r" ] && echo "$r" >> /tmp/load_rss.txt
  sleep 2
done
wait $DPID || DRIVER_EXIT=$?
summarize LOAD_RSS /tmp/load_rss.txt
echo "== driver (exit $DRIVER_EXIT):"
cat /tmp/driver.txt
echo "== worker alive after load: $(kill -0 $WPID 2>/dev/null && echo yes || echo no)"
echo "== worker log tail:"
tail -n 5 /tmp/worker.log
