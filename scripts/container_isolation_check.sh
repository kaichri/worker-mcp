#!/usr/bin/env bash
# Offline container isolation qualification of the Qoder adapter.
#
# Builds the core image and the qualification adapter image (mock runtime),
# starts both containers in their own compose project and exercises the
# container boundary with mock processes only. No billable provider call is
# made, no operator configuration and no operator secret is touched.
#
# Usage: scripts/container_isolation_check.sh [--keep]
#   --keep  leave the containers, volumes and .qual directory in place

set -uo pipefail
export MSYS_NO_PATHCONV=1

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

if command -v python3 >/dev/null 2>&1 && python3 -c 'import sys' >/dev/null 2>&1; then
  PY=python3
else
  PY=python
fi

PROJECT=worker-mcp-qual
CORE=worker-mcp-qual-core
ADAPTER=worker-mcp-qual-qoder
PORT=18099
WORK=.qual
RESULTS="$WORK/results.txt"
ANSWERS="$WORK/answers.jsonl"
KEEP=no
[ "${1:-}" = "--keep" ] && KEEP=yes

export WORKER_ENV_FILE=./.qual/core.env
export WORKER_ADAPTER_ENV_FILE=./.qual/adapter.env
export WORKER_SECRET_DIR=./.qual/secrets
export WORKER_SHARED_SECRET_DIR=./.qual/secrets.shared
export WORKER_QODER_SECRET_DIR=./.qual/secrets.qoder
export WORKER_CONTAINER_NAME="$CORE"
export WORKER_QODER_CONTAINER_NAME="$ADAPTER"
export WORKER_PORT="$PORT"
export WORKER_QODER_BUILD_TARGET=mock
export WORKER_IMAGE_TAG=0.0.2-qual
export WORKER_QODER_IMAGE_TAG=0.0.2-qual
export WORKER_VERSION=0.0.2-qual

URL="http://127.0.0.1:${PORT}/mcp"
PROMPT="Qualification order: return the word ok. Marker Q-7f3a."
PROMPT_SHA="$(printf '%s' "$PROMPT" | sha256sum | cut -d' ' -f1)"

compose() { docker compose -p "$PROJECT" -f docker-compose.yml --profile qoder "$@"; }

log() { printf '%s\n' "$*" | tee -a "$WORK/run.log"; }

check() { # check <name> <ok:0|1> <detail>
  if [ "$2" = "0" ]; then
    printf 'PASS|%s|%s\n' "$1" "${3:-}" >>"$RESULTS"
  else
    printf 'FAIL|%s|%s\n' "$1" "${3:-}" >>"$RESULTS"
  fi
}

expect_eq() { # expect_eq <name> <actual> <expected>
  if [ "$2" = "$3" ]; then check "$1" 0 "$2"; else check "$1" 1 "got=$2 want=$3"; fi
}

expect_contains() { # expect_contains <name> <haystack> <needle>
  case "$2" in
    *"$3"*) check "$1" 0 "$3" ;;
    *) check "$1" 1 "missing=$3 in=$2" ;;
  esac
}

field() { # field <json> <dotted.path>
  printf '%s' "$1" | "$PY" -c '
import json, sys
value = json.load(sys.stdin)
for key in sys.argv[1].split("."):
    if value is None:
        break
    if isinstance(value, list):
        value = value[int(key)] if key.lstrip("-").isdigit() else None
    elif isinstance(value, dict):
        value = value.get(key)
    else:
        value = None
if value is None:
    print("")
elif isinstance(value, (dict, list)):
    print(json.dumps(value, separators=(",", ":")))
else:
    print(value)' "$2"
}

advexec() { docker exec "$ADAPTER" sh -c "$1"; }
coreexec() { docker exec "$CORE" sh -c "$1"; }

set_mode() { advexec "printf '%s' '$1' > /tmp/mock-mode" >/dev/null 2>&1; }

clear_records() { advexec 'rm -rf /tmp/mock-records' >/dev/null 2>&1; }

records() { advexec 'cat /tmp/mock-records/*.json 2>/dev/null'; }

procs() { advexec 'for p in /proc/[0-9]*; do tr "\0" " " < "$p/cmdline" 2>/dev/null; echo; done'; }

order() { # order <request_id> [extra qual_mcp.py arguments...]
  local id="$1"
  shift
  "$PY" scripts/qual_mcp.py --url "$URL" --token "$TOKEN" --request-id "$id" \
    --task "$PROMPT" "$@"
}

order_json() { # order_json <name> <request_id> [extra args...]
  local name="$1" id="$2"
  shift 2
  local answer
  answer="$(order "$id" "$@")"
  printf '%s\n' "$answer" >>"$ANSWERS"
  printf '%s\n' "$answer" >"$WORK/last-answer.json"
  printf '%s' "$answer"
}

wait_healthy() { # wait_healthy <container>
  local i status
  for i in $(seq 1 90); do
    status="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$1" 2>/dev/null)"
    [ "$status" = "healthy" ] && return 0
    sleep 2
  done
  return 1
}

# ---------------------------------------------------------------- preparation

compose down --remove-orphans >/dev/null 2>&1
docker volume rm "${PROJECT}_worker-mcp-data" "${PROJECT}_worker-mcp-qoder-socket" >/dev/null 2>&1
rm -rf "$WORK"
mkdir -p "$WORK/secrets" "$WORK/secrets.shared" "$WORK/secrets.qoder"
: >"$RESULTS"
: >"$ANSWERS"
log "== preparation"

log "== build"
if ! compose build >"$WORK/build.log" 2>&1; then
  tail -40 "$WORK/build.log"
  log "build failed"
  exit 1
fi

log "== secrets and configuration"
ADAPTER_SECRET="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
QODER_TOKEN="qualification-dummy-token-$(date +%s)"
printf '%s' "$ADAPTER_SECRET" >"$WORK/secrets.shared/worker_qoder_adapter"
printf '%s' "$QODER_TOKEN" >"$WORK/secrets.qoder/qoder_token"

TOKEN_OUT="$(docker run --rm --entrypoint /usr/local/bin/worker-mcp \
  "worker-mcp:${WORKER_IMAGE_TAG}" token qual 2 worker:execute)"
TOKEN="$(printf '%s' "$TOKEN_OUT" | sed -n 's/^token=//p')"
ENTRY="$(printf '%s' "$TOKEN_OUT" | sed -n 's/^entry=//p')"
printf '%s\n' "$ENTRY" >"$WORK/secrets/tokens"

MOCK_SHA="$(docker run --rm --entrypoint sha256sum \
  "worker-mcp-qoder:${WORKER_QODER_IMAGE_TAG}" /opt/qoder/mock-qoder-cli | cut -d' ' -f1)"
SETTINGS_SHA="$(docker run --rm --entrypoint sha256sum \
  "worker-mcp-qoder:${WORKER_QODER_IMAGE_TAG}" /opt/qoder/settings.json | cut -d' ' -f1)"

cat >"$WORK/core.env" <<EOF
WORKER_LISTEN_ADDR=0.0.0.0:8080
WORKER_HEALTH_ADDR=127.0.0.1:8081
WORKER_DB_PATH=/data/worker.sqlite3
WORKER_PROVIDER=qoder
WORKER_QODER_ENABLED=true
WORKER_PROFILE_NAME=default
WORKER_PROFILE_QUALITY=standard
WORKER_DEFAULT_OUTPUT_TOKENS=1024
WORKER_MAX_TASK_BYTES=8000
WORKER_MAX_CONTEXT_BYTES=16000
WORKER_MAX_OUTPUT_TOKENS=4096
WORKER_DEFAULT_TIMEOUT_MS=60000
WORKER_MAX_TIMEOUT_MS=180000
WORKER_REQUEST_LIMIT_USD=0.05
WORKER_MONTH_LIMIT_USD=5
WORKER_REQUEST_LIMIT_CREDITS=0.5
WORKER_MONTH_LIMIT_CREDITS=20
WORKER_ALLOWED_HOSTS=127.0.0.1,localhost,127.0.0.1:18099
WORKER_ALLOWED_ORIGINS=
WORKER_RATE_LIMIT=500
WORKER_ORDER_RATE_LIMIT=200
WORKER_RATE_WINDOW_MS=60000
WORKER_MAX_REQUEST_BODY_BYTES=131072
WORKER_SESSION_TIMEOUT_MS=600000
WORKER_SHUTDOWN_GRACE_MS=20000
WORKER_LOG_LEVEL=info
WORKER_TOKEN_FILE=/run/secrets/tokens
WORKER_QODER_SOCKET=/run/worker-qoder/adapter.sock
WORKER_QODER_SECRET_FILE=/run/secrets.shared/worker_qoder_adapter
WORKER_QODER_MODEL=Qwen3.8-Flash
WORKER_QODER_MODEL_ID=qfmodel
WORKER_QODER_EFFORT=medium
WORKER_QODER_CLI_SHA256=${MOCK_SHA}
WORKER_QODER_SETTINGS_SHA256=${SETTINGS_SHA}
WORKER_QODER_MAX_OUTPUT_TOKENS=4096
WORKER_QODER_CREDIT_BOUND=0.1
WORKER_QODER_DIAL_TIMEOUT_MS=2000
WORKER_QODER_REQUEST_TIMEOUT_MS=60000
EOF

cat >"$WORK/adapter.env" <<EOF
WORKER_ADAPTER_SOCKET=/run/worker-qoder/adapter.sock
WORKER_ADAPTER_SECRET_FILE=/run/secrets.shared/worker_qoder_adapter
WORKER_ADAPTER_LOG_LEVEL=debug
WORKER_ADAPTER_SHUTDOWN_GRACE_MS=30000
WORKER_ADAPTER_MAX_REQUEST_BYTES=69632
WORKER_ADAPTER_MAX_TIMEOUT_MS=180000
WORKER_QODER_CLI=/opt/qoder/mock-qoder-cli
WORKER_QODER_CLI_SHA256=${MOCK_SHA}
WORKER_QODER_SETTINGS=/opt/qoder/settings.json
WORKER_QODER_SETTINGS_SHA256=${SETTINGS_SHA}
WORKER_QODER_MODEL=Qwen3.8-Flash
WORKER_QODER_MODEL_ID=qfmodel
WORKER_QODER_EFFORTS=low,medium,high
WORKER_QODER_EFFORT=medium
WORKER_QODER_MAX_OUTPUT_TOKENS=4096
WORKER_QODER_TOKEN_FILE=/run/secrets.qoder/qoder_token
WORKER_QODER_CREDIT_BOUND=0.1
WORKER_QODER_JOB_ROOT=/tmp/worker-qoder
WORKER_QODER_RESULT_TIMEOUT_MS=4000
WORKER_QODER_CLEANUP_TIMEOUT_MS=3000
WORKER_QODER_KILL_GRACE_MS=1000
WORKER_QODER_MAX_STDOUT_BYTES=1048576
WORKER_QODER_MAX_RESULT_BYTES=262144
EOF

log "== start"
if ! compose up -d >"$WORK/up.log" 2>&1; then
  tail -40 "$WORK/up.log"
  log "start failed"
  exit 1
fi
if ! wait_healthy "$ADAPTER"; then
  docker logs "$ADAPTER" 2>&1 | tail -30
  log "adapter did not become healthy"
  exit 1
fi
if ! wait_healthy "$CORE"; then
  docker logs "$CORE" 2>&1 | tail -30
  log "core did not become healthy"
  exit 1
fi

# ------------------------------------------------------------ container shape

log "== container shape"
ADAPTER_PORTS="$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$ADAPTER")"
expect_eq "adapter.published_ports" \
  "$(case "$ADAPTER_PORTS" in '{}' | 'null') echo none ;; *) echo "$ADAPTER_PORTS" ;; esac)" "none"
expect_eq "adapter.readonly_rootfs" \
  "$(docker inspect --format '{{.HostConfig.ReadonlyRootfs}}' "$ADAPTER")" "true"
expect_eq "adapter.cap_drop" \
  "$(docker inspect --format '{{json .HostConfig.CapDrop}}' "$ADAPTER")" '["ALL"]'
expect_contains "adapter.no_new_privileges" \
  "$(docker inspect --format '{{json .HostConfig.SecurityOpt}}' "$ADAPTER")" "no-new-privileges"
expect_eq "adapter.user" "$(docker inspect --format '{{.Config.User}}' "$ADAPTER")" "10001:10001"
expect_eq "adapter.pids_limit" "$(docker inspect --format '{{.HostConfig.PidsLimit}}' "$ADAPTER")" "128"
expect_eq "adapter.memory_limit" "$(docker inspect --format '{{.HostConfig.Memory}}' "$ADAPTER")" "805306368"

ADAPTER_NETS="$(docker inspect --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$ADAPTER")"
CORE_NETS="$(docker inspect --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$CORE")"
expect_eq "adapter.single_network" "$(printf '%s' "$ADAPTER_NETS" | wc -w)" "1"
expect_contains "adapter.internal_network" "$ADAPTER_NETS" "worker-mcp-qoder-net"
expect_eq "adapter.not_on_core_network" \
  "$(case "$ADAPTER_NETS" in *worker-mcp-net*) echo yes ;; *) echo no ;; esac)" "no"
expect_eq "adapter_network_internal" \
  "$(docker network inspect "${PROJECT}_worker-mcp-qoder-net" --format '{{.Internal}}')" "true"

ADAPTER_MOUNTS="$(docker inspect --format '{{range .Mounts}}{{.Destination}} {{end}}' "$ADAPTER")"
expect_eq "adapter.mount_count" "$(printf '%s' "$ADAPTER_MOUNTS" | wc -w)" "3"
expect_eq "adapter.no_data_mount" \
  "$(case "$ADAPTER_MOUNTS" in */data*) echo yes ;; *) echo no ;; esac)" "no"
expect_eq "adapter.no_docker_socket" \
  "$(case "$ADAPTER_MOUNTS" in *docker.sock*) echo yes ;; *) echo no ;; esac)" "no"
expect_eq "adapter.no_core_secrets" \
  "$(case "$ADAPTER_MOUNTS" in */run/secrets\ *) echo yes ;; *) echo no ;; esac)" "no"

ADAPTER_ENV="$(docker inspect --format '{{range .Config.Env}}{{.}}{{"\n"}}{{end}}' "$ADAPTER")"
expect_eq "adapter.env_without_openrouter" \
  "$(case "$ADAPTER_ENV" in *OPENROUTER*|*WORKER_OR_*) echo yes ;; *) echo no ;; esac)" "no"
expect_eq "adapter.env_without_client_tokens" \
  "$(case "$ADAPTER_ENV" in *WORKER_TOKEN_FILE*) echo yes ;; *) echo no ;; esac)" "no"
expect_eq "adapter.env_without_token_value" \
  "$(case "$ADAPTER_ENV" in *"$QODER_TOKEN"*) echo yes ;; *) echo no ;; esac)" "no"

CORE_MOUNTS="$(docker inspect --format '{{range .Mounts}}{{.Destination}} {{end}}' "$CORE")"
expect_eq "core.no_qoder_token_mount" \
  "$(case "$CORE_MOUNTS" in *secrets.qoder*) echo yes ;; *) echo no ;; esac)" "no"

SOCKET_DIR="$(advexec 'ls -A /run/worker-qoder')"
expect_eq "socket_dir_only_socket" "$SOCKET_DIR" "adapter.sock"
expect_eq "socket_mode" "$(advexec 'stat -c %a /run/worker-qoder/adapter.sock')" "660"

expect_eq "adapter.healthcheck" \
  "$(docker exec "$ADAPTER" /usr/local/bin/worker-mcp-qoder healthcheck >/dev/null 2>&1 && echo ok)" "ok"

# --------------------------------------------------------------- happy order

log "== order over the control channel"
advexec "printf '%s' qfmodel > /tmp/mock-model-id" >/dev/null 2>&1
set_mode ok
clear_records
ANSWER="$(order_json happy q-ok-1)"
expect_eq "order.status" "$(field "$ANSWER" status)" "ok"
expect_eq "order.result" "$(field "$ANSWER" result)" "mock runtime answer"
expect_eq "order.attempts" "$(field "$ANSWER" attempts)" "1"
expect_eq "order.credits_source" "$(field "$ANSWER" usage.credits.source)" "reported"
expect_contains "order.credits_amount" "$(field "$ANSWER" usage.credits.amount)" "0.0249635"

REC="$(records)"
expect_eq "record.prompt_sha256" "$(field "$REC" prompt_sha256)" "$PROMPT_SHA"
expect_eq "record.stdin_frames" "$(field "$REC" stdin_frames)" "2"
expect_eq "record.prompt_not_in_argv" "$(field "$REC" prompt_in_argv | tr 'A-Z' 'a-z')" "false"
expect_eq "record.prompt_not_in_env" "$(field "$REC" prompt_in_env | tr 'A-Z' 'a-z')" "false"
expect_eq "record.token_digest" "$(field "$REC" token_sha256)" \
  "$(printf '%s' "$QODER_TOKEN" | sha256sum | cut -d' ' -f1)"
expect_eq "record.token_not_recorded" \
  "$(case "$REC" in *"$QODER_TOKEN"*) echo leaked ;; *) echo clean ;; esac)" "clean"
expect_eq "record.argv_flag_count" "$(field "$REC" argv | "$PY" -c 'import json,sys;print(len(json.load(sys.stdin)))')" "33"
expect_contains "record.argv_print" "$(field "$REC" argv)" "--print"
expect_contains "record.argv_no_session" "$(field "$REC" argv)" "--no-session-persistence"
expect_eq "record.env_names" "$(field "$REC" env_names)" \
  '["HOME","LANG","PATH","QODER_CONFIG_DIR","QODER_FEATURE_WORKFLOWS_DISABLE","QODER_MODEL","QODER_PERMISSION_MODE","QODER_PERSONAL_ACCESS_TOKEN","QODER_PROGRAM_STATUS","QODER_SUBAGENT_MODEL","QODER_WORKING_DIR","XDG_CACHE_HOME","XDG_CONFIG_HOME","XDG_STATE_HOME"]'
expect_contains "record.cwd_under_job_root" "$(field "$REC" cwd)" "/tmp/worker-qoder/job-"
expect_eq "record.model" "$(field "$REC" model)" "Qwen3.8-Flash"
expect_eq "record.model_id" "$(field "$REC" model_id)" "qfmodel"
expect_eq "record.session_files_written" \
  "$(field "$REC" written | "$PY" -c 'import json,sys;print(len(json.load(sys.stdin)))')" "8"

expect_eq "job_root_empty_after_order" "$(advexec 'ls -A /tmp/worker-qoder 2>/dev/null | wc -l')" "0"
expect_eq "no_prompt_left_in_tmp" \
  "$(advexec "grep -rl 'Q-7f3a' /tmp 2>/dev/null | wc -l")" "0"
expect_eq "no_runtime_process_left" \
  "$(procs | grep -c mock-qoder-cli)" "0"

# ------------------------------------------------------------ negative modes

log "== negative orders"
NEGATIVE="tool_use mcp plugin hook permission control unknown_message artifacts
permission_denials two_turns two_results bad_content leak_token wrong_model two_models
no_init empty_result big_result error_result crash exit_fail hang slow_exit unkillable"
for mode in $NEGATIVE; do
  set_mode "$mode"
  clear_records
  ANSWER="$(order_json "negative-$mode" "q-neg-$mode")"
  CODE="$(field "$ANSWER" error.code)"
  case "$mode" in
    wrong_model | two_models) WANT="PROVIDER_MODEL_MISMATCH" ;;
    no_init | empty_result | big_result | error_result | crash | exit_fail)
      WANT="PROVIDER_INVALID_RESPONSE" ;;
    hang | slow_exit | unkillable) WANT="PROVIDER_TIMEOUT" ;;
    *) WANT="PROVIDER_UNEXPECTED_ACTION" ;;
  esac
  expect_eq "negative.$mode" "$CODE" "$WANT"
  expect_eq "negative.$mode.status" "$(field "$ANSWER" status)" "error"
  expect_eq "negative.$mode.attempts" "$(field "$ANSWER" attempts)" "1"
done

expect_eq "negative.no_process_left" "$(procs | grep -c mock-qoder-cli)" "0"
expect_eq "negative.job_root_empty" "$(advexec 'ls -A /tmp/worker-qoder 2>/dev/null | wc -l')" "0"

# ------------------------------------------------------ unknown billing state

log "== billing states"
set_mode unknown_credits
clear_records
ANSWER="$(order_json billing-unknown q-bill-unknown)"
expect_eq "billing.unknown.status" "$(field "$ANSWER" status)" "ok"
expect_eq "billing.unknown.amount" "$(field "$ANSWER" usage.credits.amount)" ""
expect_eq "billing.unknown.source" "$(field "$ANSWER" usage.credits.source)" "unknown"

set_mode incomplete_credits
ANSWER="$(order_json billing-incomplete q-bill-incomplete)"
expect_eq "billing.incomplete.status" "$(field "$ANSWER" status)" "ok"
expect_eq "billing.incomplete.source" "$(field "$ANSWER" usage.credits.source)" "incomplete"

set_mode contradictory_credits
ANSWER="$(order_json billing-contradictory q-bill-contradictory)"
expect_eq "billing.contradictory.status" "$(field "$ANSWER" status)" "ok"
expect_eq "billing.contradictory.amount" "$(field "$ANSWER" usage.credits.amount)" ""

# ------------------------------------------------------- allowed observations

log "== allowed runtime observations"
set_mode skills
ANSWER="$(order_json surface-skills q-surface-skills)"
expect_eq "surface.skills.status" "$(field "$ANSWER" status)" "ok"
expect_contains "surface.skills.note" "$(field "$ANSWER" uncertainties)" "suppression is not proven"

set_mode thinking
ANSWER="$(order_json surface-thinking q-surface-thinking)"
expect_eq "surface.thinking.status" "$(field "$ANSWER" status)" "ok"
expect_contains "surface.thinking.note" "$(field "$ANSWER" uncertainties)" "thinking blocks observed"

set_mode no_control_ack
ANSWER="$(order_json surface-no-ack q-surface-no-ack)"
expect_eq "surface.no_control_ack.status" "$(field "$ANSWER" status)" "ok"

# ------------------------------------------------------------- live argv view

log "== live process view"
set_mode hang
clear_records
( order q-live-1 >"$WORK/live-answer.json" 2>&1 ) &
LIVE_PID=$!
sleep 2
LIVE_CMDLINE="$(procs)"
LIVE_ENVIRON="$(advexec 'for p in /proc/[0-9]*; do tr "\0" "\n" < "$p/environ" 2>/dev/null; done')"
expect_eq "live.process_running" "$(printf '%s' "$LIVE_CMDLINE" | grep -c mock-qoder-cli)" "1"
expect_eq "live.prompt_not_in_cmdline" \
  "$(case "$LIVE_CMDLINE" in *Q-7f3a*) echo leaked ;; *) echo clean ;; esac)" "clean"
expect_eq "live.prompt_not_in_environ" \
  "$(case "$LIVE_ENVIRON" in *Q-7f3a*) echo leaked ;; *) echo clean ;; esac)" "clean"
expect_eq "live.token_only_in_runtime_env" \
  "$(advexec 'n=0; for p in /proc/[0-9]*; do if tr "\0" "\n" < "$p/environ" 2>/dev/null | grep -q "^QODER_PERSONAL_ACCESS_TOKEN="; then n=$((n+1)); fi; done; echo $n')" "1"
wait "$LIVE_PID"
expect_eq "live.process_ended" "$(procs | grep -c mock-qoder-cli)" "0"

# ------------------------------------------------------- isolation from inside

log "== isolation observed by the runtime"
CORE_IP="$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$CORE")"
ADAPTER_GW="$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}' "$ADAPTER")"
advexec "printf '%s\n' '${CORE_IP}:8080' '${ADAPTER_GW}:8080' > /tmp/mock-probe-targets" >/dev/null 2>&1
set_mode probe
clear_records
ANSWER="$(order_json probe q-probe-1)"
expect_eq "probe.status" "$(field "$ANSWER" status)" "ok"
REC="$(records)"
PROBES="$(field "$REC" probes)"
expect_eq "probe.core_db_absent" \
  "$(printf '%s' "$PROBES" | "$PY" -c 'import json,sys
for p in json.load(sys.stdin):
    if p["target"] == "/data/worker.sqlite3": print(p["result"])')" "absent"
expect_eq "probe.core_tokens_absent" \
  "$(printf '%s' "$PROBES" | "$PY" -c 'import json,sys
for p in json.load(sys.stdin):
    if p["target"] == "/run/secrets/tokens": print(p["result"])')" "absent"
expect_eq "probe.openrouter_key_absent" \
  "$(printf '%s' "$PROBES" | "$PY" -c 'import json,sys
for p in json.load(sys.stdin):
    if p["target"] == "/run/secrets/openrouter_api_key": print(p["result"])')" "absent"
expect_eq "probe.docker_socket_absent" \
  "$(printf '%s' "$PROBES" | "$PY" -c 'import json,sys
for p in json.load(sys.stdin):
    if p["target"] == "/var/run/docker.sock": print(p["result"])')" "absent"
expect_eq "probe.dns_blocked" \
  "$(printf '%s' "$PROBES" | "$PY" -c 'import json,sys
print(",".join(sorted({p["result"] for p in json.load(sys.stdin) if p["kind"] == "dns"})))')" "blocked"
expect_eq "probe.tcp_blocked" \
  "$(printf '%s' "$PROBES" | "$PY" -c 'import json,sys
print(",".join(sorted({p["result"] for p in json.load(sys.stdin) if p["kind"] == "tcp"})))')" "blocked"

# ------------------------------------------------------- residual file finding

log "== residual file outside the job directory"
set_mode leak_outside_job
clear_records
ANSWER="$(order_json leak q-leak-1)"
expect_eq "leak.status" "$(field "$ANSWER" status)" "ok"
expect_eq "leak.file_outside_job" \
  "$(advexec 'ls /tmp/outside-job-*.txt 2>/dev/null | wc -l')" "1"
expect_eq "leak.file_is_volatile_tmpfs" \
  "$(advexec "df -T /tmp 2>/dev/null | tail -1 | awk '{print \$2}'")" "tmpfs"

# -------------------------------------------------- raw control channel checks

log "== raw control channel from a foreign container"
uds() { # uds <args...>
  docker run --rm --network none \
    -v "${PROJECT}_worker-mcp-qoder-socket:/run/worker-qoder" \
    -v "./${WORK}/secrets.shared:/run/secrets.shared:ro" \
    --entrypoint /opt/qoder/uds-dial \
    "worker-mcp-qoder:${WORKER_QODER_IMAGE_TAG}" "$@" 2>&1
}

VALID_ORDER='{"protocol_version":1,"request_id":"raw-1","task":"raw order","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000}'

expect_contains "uds.no_auth" "$(uds --method GET --path /v1/hello --no-auth)" "status=401"
expect_contains "uds.wrong_secret" "$(uds --method GET --path /v1/hello --auth wrong-secret-value)" "status=401"
expect_contains "uds.prefix_secret" \
  "$(uds --method GET --path /v1/hello --auth "${ADAPTER_SECRET:0:8}")" "status=401"
expect_contains "uds.hello_ok" \
  "$(uds --method GET --path /v1/hello --secret-file /run/secrets.shared/worker_qoder_adapter)" "status=200"
expect_contains "uds.unknown_route" \
  "$(uds --method GET --path /v1/other --secret-file /run/secrets.shared/worker_qoder_adapter)" "status=404"
expect_contains "uds.wrong_method_hello" \
  "$(uds --method POST --path /v1/hello --secret-file /run/secrets.shared/worker_qoder_adapter)" "status=405"
expect_contains "uds.wrong_method_infer" \
  "$(uds --method GET --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter)" "status=405"
expect_contains "uds.malformed_json" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{')" "status=400"
expect_contains "uds.unknown_field" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-x","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000,"exec":"/bin/sh"}')" "status=400"
expect_contains "uds.trailing_content" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body "${VALID_ORDER}{}")" "status=400"
expect_contains "uds.protocol_version" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":2,"request_id":"raw-2","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000}')" "status=409"
expect_contains "uds.invalid_request_id" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"bad id","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000}')" "status=400"
expect_contains "uds.empty_task" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-3","task":" ","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000}')" "status=400"
expect_contains "uds.other_model" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-4","task":"t","model":"other","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000}')" "status=409"
expect_contains "uds.other_effort" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-5","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","reasoning_effort":"high","max_output_tokens":64,"format":"text","timeout_ms":20000}')" "status=400"
expect_contains "uds.output_tokens_out_of_range" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-6","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":99999,"format":"text","timeout_ms":20000}')" "status=400"
expect_contains "uds.unknown_format" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-7","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"xml","timeout_ms":20000}')" "status=400"
expect_contains "uds.timeout_out_of_range" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body '{"protocol_version":1,"request_id":"raw-8","task":"t","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":999999}')" "status=400"
expect_contains "uds.oversized_order" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body "$VALID_ORDER" --pad 70000)" "status=400"

set_mode ok
expect_contains "uds.valid_order" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body "$VALID_ORDER")" "status=200"
expect_contains "uds.duplicate_order" \
  "$(uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter --body "$VALID_ORDER")" "status=409"

# ------------------------------------------------------ restart and recovery

log "== restart, outage and recovery"
docker restart "$ADAPTER" >/dev/null 2>&1
if wait_healthy "$ADAPTER"; then
  check "restart.adapter_healthy" 0 "healthy"
else
  check "restart.adapter_healthy" 1 "not healthy"
fi
set_mode ok
clear_records
ANSWER="$(order_json restart q-restart-1)"
expect_eq "restart.order_ok" "$(field "$ANSWER" status)" "ok"
expect_eq "restart.runtime_calls" "$(records | grep -c '"pid"')" "1"

# The core ledger stays the authoritative duplicate protection across an
# adapter restart, which loses its in-memory id registry. The stored answer is
# replayed and the runtime is not called a second time.
ANSWER="$(order_json restart-duplicate q-restart-1)"
expect_eq "restart.duplicate_flag" "$(field "$ANSWER" duplicate | tr 'A-Z' 'a-z')" "true"
expect_eq "restart.duplicate_status" "$(field "$ANSWER" status)" "ok"
expect_eq "restart.no_second_runtime_call" "$(records | grep -c '"pid"')" "1"

ANSWER="$("$PY" scripts/qual_mcp.py --url "$URL" --token "$TOKEN" \
  --request-id q-restart-1 --task "different task for the same id")"
expect_eq "restart.duplicate_mismatch" "$(field "$ANSWER" error.code)" "DUPLICATE_REQUEST_MISMATCH"
expect_eq "restart.mismatch_no_runtime_call" "$(records | grep -c '"pid"')" "1"

# An unexpected exit of the adapter process cannot be triggered from the Docker
# CLI on this host: a signal sent to the container init from inside its own PID
# namespace is ignored by the kernel, and docker kill is an operator action that
# Docker treats as a manual stop, so the restart policy does not apply. The
# automatic restart after an unexpected exit is therefore not measured here; the
# outage and the recovery after an operator kill are.
docker kill "$ADAPTER" >/dev/null 2>&1
sleep 2
expect_eq "outage.adapter_stopped" "$(docker inspect --format '{{.State.Status}}' "$ADAPTER")" "exited"
expect_eq "outage.no_automatic_restart" "$(docker inspect --format '{{.RestartCount}}' "$ADAPTER")" "0"
clear_records 2>/dev/null
ANSWER="$(order_json outage q-outage-1)"
expect_eq "outage.order_status" "$(field "$ANSWER" status)" "error"
expect_eq "outage.order_code" "$(field "$ANSWER" error.code)" "PROVIDER_UNAVAILABLE"
expect_eq "outage.attempts" "$(field "$ANSWER" attempts)" "1"
expect_eq "outage.no_runtime_call" "$(records 2>/dev/null | grep -c '"pid"')" "0"

docker start "$ADAPTER" >/dev/null 2>&1
if wait_healthy "$ADAPTER"; then
  check "recovery.adapter_healthy" 0 "healthy"
else
  check "recovery.adapter_healthy" 1 "not healthy"
fi
set_mode ok
clear_records
ANSWER="$(order_json recovery q-recovery-1)"
expect_eq "recovery.order_ok" "$(field "$ANSWER" status)" "ok"
expect_eq "recovery.runtime_calls" "$(records | grep -c '"pid"')" "1"

# --------------------------------------------------------------- cancellation
#
# The two layers are measured apart. The adapter owns the runtime process, so an
# abort on the control channel has to end that process at once. The core serves
# MCP clients over HTTP, and the MCP SDK only ties the handler context to the
# connection of a client that speaks protocol version 2026-07-28 or newer; the
# clients of this project use 2025-06-18, so an abort inside the core runs the
# order to its configured limit. Both cases must leave no process and no job
# directory behind, and neither may send the order a second time.

log "== cancellation on the control channel"
set_mode hang
clear_records
ABORT_ORDER='{"protocol_version":1,"request_id":"q-abort-1","task":"abort order","model":"Qwen3.8-Flash","model_id":"qfmodel","max_output_tokens":64,"format":"text","timeout_ms":20000}'
uds --method POST --path /v1/infer --secret-file /run/secrets.shared/worker_qoder_adapter \
  --timeout 2s --body "$ABORT_ORDER" >"$WORK/abort-answer.txt" 2>&1
sleep 3
ABORT_LOG="$(docker logs "$ADAPTER" 2>&1 | grep 'q-abort-1' | tail -1)"
expect_contains "abort.adapter_reported_cancellation" "$ABORT_LOG" "PROVIDER_CANCELLED"
ABORT_MS="$(printf '%s' "$ABORT_LOG" | "$PY" -c 'import json,sys
try:
    print(json.load(sys.stdin).get("duration_ms", -1))
except Exception:
    print(-1)' 2>/dev/null)"
ABORT_OK=1
case "${ABORT_MS:-}" in
  '') : ;;
  *[!0-9]*) : ;;
  *) [ "$ABORT_MS" -gt 0 ] && [ "$ABORT_MS" -lt 8000 ] && ABORT_OK=0 ;;
esac
check "abort.ended_well_before_the_order_timeout" "$ABORT_OK" "duration_ms=${ABORT_MS:-none}"
expect_eq "abort.process_ended" "$(procs | grep -c mock-qoder-cli)" "0"
expect_eq "abort.job_root_empty" "$(advexec 'ls -A /tmp/worker-qoder 2>/dev/null | wc -l')" "0"
expect_contains "abort.duplicate_id_stays_reserved" \
  "$(uds --method POST --path /v1/infer --timeout 5s --secret-file /run/secrets.shared/worker_qoder_adapter --body "$ABORT_ORDER")" "status=409"
expect_eq "abort.no_second_runtime_call" "$(records | grep -c '"pid"')" "1"

log "== cancellation through the core"
set_mode hang
clear_records
"$PY" scripts/qual_mcp.py --url "$URL" --token "$TOKEN" --request-id q-cancel-1 \
  --task "$PROMPT" --timeout-ms 30000 >"$WORK/cancel-answer.json" 2>&1 &
CANCEL_PID=$!
sleep 2
kill "$CANCEL_PID" >/dev/null 2>&1
sleep 4
expect_eq "cancel.process_ended" "$(procs | grep -c mock-qoder-cli)" "0"
expect_eq "cancel.job_root_empty" "$(advexec 'ls -A /tmp/worker-qoder 2>/dev/null | wc -l')" "0"
CANCEL_LOG="$(docker logs "$ADAPTER" 2>&1 | grep 'q-cancel-1' | tail -1)"
expect_contains "cancel.order_ran_to_the_result_limit" "$CANCEL_LOG" "PROVIDER_TIMEOUT"
expect_eq "cancel.no_second_runtime_call" "$(records | grep -c '"pid"')" "1"

# ------------------------------------------------------------------- summary

log "== summary"
PASS="$(grep -c '^PASS|' "$RESULTS")"
FAIL="$(grep -c '^FAIL|' "$RESULTS")"
log "checks passed: $PASS"
log "checks failed: $FAIL"
if [ "$FAIL" != "0" ]; then
  grep '^FAIL|' "$RESULTS" | tee -a "$WORK/run.log"
fi

if [ "$KEEP" = "no" ]; then
  compose down --remove-orphans >/dev/null 2>&1
  docker volume rm "${PROJECT}_worker-mcp-data" "${PROJECT}_worker-mcp-qoder-socket" >/dev/null 2>&1
  log "containers, volumes and .qual removed"
else
  log "kept: containers, volumes and .qual"
fi

[ "$FAIL" = "0" ]
