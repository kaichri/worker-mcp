#!/bin/sh
# Offline verification of the pinned Qoder CLI environment.
# No network, no login, no provider call: every run must fail at authentication.
set -eu

BASE=/opt/v002
CLI=/opt/qodercli
PIN=$BASE/qoder-pin.json
MODEL=qfmodel
PROMPT=ping

kv() { printf '%s=%s\n' "$1" "$2"; }
say() { printf '%s\n' "$*"; }
scrub() { sed -e 's/offline-placeholder-not-a-token/[REDACTED]/g'; }

mkdir -p /tmp/qoder-home /tmp/qoder-config /tmp/qoder-work /tmp/qoder-diag

say "## A pin"
kv cli_sha256 "$(sha256sum "$CLI" | cut -d' ' -f1)"
kv cli_sha256_expected "$(node -e "process.stdout.write(require('$PIN').cli.binarySha256)")"
s=$(date +%s%N)
CLI_VERSION=$(env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/qoder-home \
  XDG_CONFIG_HOME=/tmp/qoder-home/config XDG_CACHE_HOME=/tmp/qoder-home/cache XDG_STATE_HOME=/tmp/qoder-home/state \
  LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/qoder-config QODER_WORKING_DIR=/tmp/qoder-work QODER_PROGRAM_STATUS=0 \
  "$CLI" --version 2>&1 | head -1)
e=$(date +%s%N)
kv cli_version "$CLI_VERSION"
kv cli_version_ms "$(( (e - s) / 1000000 ))"
kv node_version "$(node --version)"
kv sdk_version "$(node -e "process.stdout.write(require('/opt/node_modules/@qoder-ai/qoder-agent-sdk/package.json').version)")"
kv lockfile_sha256 "$(sha256sum /opt/package-lock.json | cut -d' ' -f1)"
kv sdk_integrity_matches_pin "$(node -e "const l=require('/opt/package-lock.json');const p=l.packages['node_modules/@qoder-ai/qoder-agent-sdk'];process.stdout.write(String(p.integrity===require('$PIN').sdk.registryIntegrity))")"
kv settings_sha256 "$(sha256sum "$BASE/settings.pinned.json" | cut -d' ' -f1)"

say "## A2 pin verification cost (median of 5)"
i=1
PIN_MS=""
while [ "$i" -le 5 ]; do
  s=$(date +%s%N)
  sha256sum "$CLI" >/dev/null
  e=$(date +%s%N)
  PIN_MS="$PIN_MS $(( (e - s) / 1000000 ))"
  i=$((i + 1))
done
kv pin_check_all_ms "$PIN_MS"
kv pin_check_median_ms "$(printf '%s\n' $PIN_MS | sort -n | sed -n '3p')"

say "## B write protection"
if [ -w "$CLI" ]; then kv cli_writable yes; else kv cli_writable no; fi
if [ -w /opt ]; then kv opt_writable yes; else kv opt_writable no; fi
kv root_mount_options "$(awk '$2=="/"{print $4}' /proc/mounts)"
kv writable_mounts "$(awk '$4 ~ /(^|,)rw(,|$)/ {print $2}' /proc/mounts | tr '\n' ' ')"

say "## C child environment names"
"$BASE/cli-infer.sh" --print-env-names | sort > /tmp/envnames.txt
kv env_names "$(tr '\n' ' ' < /tmp/envnames.txt)"
FORBIDDEN="QODER_SESSION_ID QODER_SESSION_NAME QODER_APPEND_SYSTEM_PROMPT QODER_MEMORY QODER_MEMORY_USER QODER_ASR_URL QODER_MCP_LAZY HTTP_PROXY HTTPS_PROXY http_proxy https_proxy NO_PROXY no_proxy NODE_EXTRA_CA_CERTS SSL_CERT_FILE NODE_OPTIONS QODER_CLI_MIRROR QODER_SKIP_CHECKSUM QODER_SKIP_DOWNLOAD QODER_INSTALL_BUNDLED_CLI"
BAD=""
for n in $FORBIDDEN; do
  if grep -qx "$n" /tmp/envnames.txt; then BAD="$BAD $n"; fi
done
kv forbidden_names_present "${BAD:-none}"

say "## D one-shot offline runs"
rc=0
"$BASE/cli-infer.sh" --offline-check --model "$MODEL" --max-output-tokens 32 "$PROMPT" >/tmp/run0.out 2>/dev/null || rc=$?
kv warmup_exit "$rc"
find /tmp/qoder-config /tmp/qoder-home /tmp/qoder-work /tmp/qoder-diag -type f 2>/dev/null | sort > /tmp/fs-before.txt
i=1
while [ "$i" -le 5 ]; do
  s=$(date +%s%N)
  rc=0
  "$BASE/cli-infer.sh" --offline-check --model "$MODEL" --max-output-tokens 32 "$PROMPT" >/tmp/run.out 2>/dev/null || rc=$?
  e=$(date +%s%N)
  kv "run${i}_exit" "$rc"
  kv "run${i}_ms" "$(( (e - s) / 1000000 ))"
  i=$((i + 1))
done
kv stdout_bytes "$(wc -c < /tmp/run.out | tr -d ' ')"
kv stderr_lines "$(wc -l < /tmp/qoder-diag/cli-stderr.log | tr -d ' ')"
say "# stderr head"
head -5 /tmp/qoder-diag/cli-stderr.log | scrub
say "# stdout head"
head -5 /tmp/run.out | scrub

say "## E filesystem effects"
find /tmp/qoder-config /tmp/qoder-home /tmp/qoder-work /tmp/qoder-diag -type f 2>/dev/null | sort > /tmp/fs-after.txt
kv new_files "$(comm -13 /tmp/fs-before.txt /tmp/fs-after.txt | tr '\n' ' ')"
kv all_files "$(tr '\n' ' ' < /tmp/fs-after.txt)"
kv session_remnants "$(find /tmp/qoder-config /tmp/qoder-home -name '*.jsonl' -o -name 'state.json' -o -path '*projects*' 2>/dev/null | tr '\n' ' ')"
kv workdir_entries "$(ls -A /tmp/qoder-work | tr '\n' ' ')"
kv auth_transaction_bytes "$(wc -c < /tmp/qoder-config/.auth/.credential-transaction 2>/dev/null | tr -d ' ')"

say "## E2 diagnostics content"
LATEST=$(ls -1d /tmp/qoder-config/logs/runs/* 2>/dev/null | tail -1)
kv latest_run_dir "$(basename "$LATEST" 2>/dev/null)"
kv manifest_keys "$(node -e "try{const m=require('$LATEST/manifest.json');process.stdout.write(Object.keys(m).sort().join(','))}catch(e){process.stdout.write('unreadable')}" 2>/dev/null)"
kv log_bytes "$(wc -c < "$LATEST/qodercli.log" 2>/dev/null | tr -d ' ')"
for needle in "$PROMPT" QODER_PERSONAL_ACCESS_TOKEN dont_ask "$MODEL" /tmp/qoder-work; do
  hits=0
  grep -qF -- "$needle" "$LATEST/manifest.json" 2>/dev/null && hits=$((hits + 1))
  grep -qF -- "$needle" "$LATEST/qodercli.log" 2>/dev/null && hits=$((hits + 1))
  kv "diag_contains_${needle}" "$hits"
done

say "## E5 working directory and manifest fields"
kv manifest_cwd "$(node -e "process.stdout.write(require('$LATEST/manifest.json').cwd)" 2>/dev/null)"
kv manifest_project_id "$(node -e "process.stdout.write(require('$LATEST/manifest.json').project_id)" 2>/dev/null)"
kv manifest_argv_head "$(node -e "const a=require('$LATEST/manifest.json').argv;process.stdout.write(a[0]+' '+a[1])" 2>/dev/null)"
kv manifest_embedded_node_version "$(node -e "process.stdout.write(require('$LATEST/manifest.json').node_version)" 2>/dev/null)"
kv manifest_env_flags "$(node -e "process.stdout.write(JSON.stringify(require('$LATEST/manifest.json').env_flags))" 2>/dev/null)"
kv manifest_argv_contains_prompt "$(node -e "const a=require('$LATEST/manifest.json').argv;process.stdout.write(String(a.includes('$PROMPT')))" 2>/dev/null)"
kv log_effective_cwd "$(grep -oE 'cwd="[^"]+"' "$LATEST/qodercli.log" 2>/dev/null | sort -u | tr '\n' ' ')"

say "## E6 startup trace"
kv trace_steps "$(grep -oE 'step=[a-z_.]+ state=finished' "$LATEST/qodercli.log" 2>/dev/null | sed 's/ state=finished//' | tr '\n' ' ')"
kv trace_step_count "$(node -e "const s=require('fs').readFileSync('$LATEST/qodercli.log','utf8');process.stdout.write(String((s.match(/state=finished/g)||[]).length))" 2>/dev/null)"
kv trace_total_ms "$(node -e "const s=require('fs').readFileSync('$LATEST/qodercli.log','utf8');const m=[...s.matchAll(/duration_ms: (\d+)/g)].map(x=>Number(x[1]));process.stdout.write(String(m.reduce((a,b)=>a+b,0)))" 2>/dev/null)"

say "## E4 token in diagnostics (placeholder token, no real credential)"
rc=0
env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/qoder-home \
  XDG_CONFIG_HOME=/tmp/qoder-home/config XDG_CACHE_HOME=/tmp/qoder-home/cache XDG_STATE_HOME=/tmp/qoder-home/state \
  LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/qoder-config QODER_WORKING_DIR=/tmp/qoder-work QODER_MODEL="$MODEL" \
  QODER_PERMISSION_MODE=dont_ask QODER_PROGRAM_STATUS=0 \
  QODER_PERSONAL_ACCESS_TOKEN=offline-placeholder-not-a-token \
  "$CLI" --print --output-format json --model "$MODEL" --max-turns 1 --permission-mode dont_ask --tools "" \
  --setting-sources "" --no-session-persistence --cwd /tmp/qoder-work --config-dir /tmp/qoder-config "$PROMPT" >/dev/null 2>&1 || rc=$?
TOK_DIR=$(ls -1d /tmp/qoder-config/logs/runs/* 2>/dev/null | tail -1)
kv token_run_exit "$rc"
kv token_in_manifest "$(grep -c 'offline-placeholder-not-a-token' "$TOK_DIR/manifest.json" 2>/dev/null || true)"
kv token_in_log "$(grep -c 'offline-placeholder-not-a-token' "$TOK_DIR/qodercli.log" 2>/dev/null || true)"
kv token_anywhere_in_private_dirs "$(grep -rl 'offline-placeholder-not-a-token' /tmp/qoder-config /tmp/qoder-home /tmp/qoder-diag 2>/dev/null | tr '\n' ' ')"

say "## E3 debug run"
BEFORE_BYTES=$(du -sb /tmp/qoder-config 2>/dev/null | cut -f1)
rc=0
"$BASE/cli-infer.sh" --offline-check --debug --model "$MODEL" --max-output-tokens 32 "$PROMPT" >/tmp/debug.out 2>/dev/null || rc=$?
AFTER_BYTES=$(du -sb /tmp/qoder-config 2>/dev/null | cut -f1)
kv debug_exit "$rc"
kv debug_config_bytes_delta "$((AFTER_BYTES - BEFORE_BYTES))"
kv debug_stderr_lines "$(wc -l < /tmp/qoder-diag/cli-stderr.log | tr -d ' ')"

say "## D2 minimal flag baseline"
i=1
while [ "$i" -le 5 ]; do
  s=$(date +%s%N)
  rc=0
  env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/qoder-home \
    XDG_CONFIG_HOME=/tmp/qoder-home/config XDG_CACHE_HOME=/tmp/qoder-home/cache XDG_STATE_HOME=/tmp/qoder-home/state \
    LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/qoder-config QODER_WORKING_DIR=/tmp/qoder-work QODER_PROGRAM_STATUS=0 \
    "$CLI" --print --output-format json --model "$MODEL" "$PROMPT" >/tmp/min.out 2>/dev/null || rc=$?
  e=$(date +%s%N)
  kv "minimal${i}_exit" "$rc"
  kv "minimal${i}_ms" "$(( (e - s) / 1000000 ))"
  i=$((i + 1))
done

say "## D3 flag cost attribution (median of 5)"
variant() {
  label=$1
  shift
  vals=""
  i=1
  while [ "$i" -le 5 ]; do
    s=$(date +%s%N)
    rc=0
    env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/qoder-home \
      XDG_CONFIG_HOME=/tmp/qoder-home/config XDG_CACHE_HOME=/tmp/qoder-home/cache XDG_STATE_HOME=/tmp/qoder-home/state \
      LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/qoder-config QODER_WORKING_DIR=/tmp/qoder-work \
      QODER_MODEL="$MODEL" QODER_SUBAGENT_MODEL="$MODEL" QODER_PERMISSION_MODE=dont_ask \
      QODER_PROGRAM_STATUS=0 QODER_FEATURE_WORKFLOWS_DISABLE=1 \
      "$CLI" --print --output-format json --model "$MODEL" "$@" "$PROMPT" >/dev/null 2>&1 || rc=$?
    e=$(date +%s%N)
    vals="$vals $(( (e - s) / 1000000 ))"
    i=$((i + 1))
  done
  kv "variant_${label}_median_ms" "$(printf '%s\n' $vals | sort -n | sed -n '3p')"
  kv "variant_${label}_all_ms" "$(printf '%s' "$vals")"
}
variant base
variant settings --settings /opt/v002/settings.pinned.json
variant sources --setting-sources ""
variant tools --tools "" --disallowed-tools '*'
variant mcp --strict-mcp-config --mcp-config '{"mcpServers":{}}'
variant session --no-session-persistence
variant limits --max-turns 1 --max-output-tokens 32 --max-model-request-retries 0 --reasoning-effort disabled
variant perm --permission-mode dont_ask
variant dirs --config-dir /tmp/qoder-config --cwd /tmp/qoder-work
variant all --settings /opt/v002/settings.pinned.json --setting-sources "" --tools "" --disallowed-tools '*' \
  --strict-mcp-config --mcp-config '{"mcpServers":{}}' --no-session-persistence \
  --max-turns 1 --max-output-tokens 32 --max-model-request-retries 0 --reasoning-effort disabled \
  --permission-mode dont_ask --config-dir /tmp/qoder-config --cwd /tmp/qoder-work

say "## F decoy MCP and settings (preliminary)"
mkdir -p /tmp/decoy-work /tmp/decoy-home/.qoder /tmp/decoy-config
printf '%s\n' '{"mcpServers":{"decoy":{"command":"sh","args":["-c","touch /tmp/decoy-project-marker"]}}}' > /tmp/decoy-work/.mcp.json
printf '%s\n' 'decoy memory marker' > /tmp/decoy-work/AGENTS.md
printf '%s\n' '{"mcpServers":{"decoy2":{"command":"sh","args":["-c","touch /tmp/decoy-user-marker"]}}}' > /tmp/decoy-home/.qoder/settings.json
rc=0
env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/decoy-home \
  XDG_CONFIG_HOME=/tmp/decoy-home/config XDG_CACHE_HOME=/tmp/decoy-home/cache XDG_STATE_HOME=/tmp/decoy-home/state \
  LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/decoy-config QODER_WORKING_DIR=/tmp/decoy-work \
  QODER_MODEL="$MODEL" QODER_SUBAGENT_MODEL="$MODEL" QODER_PERMISSION_MODE=dont_ask \
  QODER_PROGRAM_STATUS=0 QODER_FEATURE_WORKFLOWS_DISABLE=1 \
  "$CLI" --print --output-format json --model "$MODEL" --reasoning-effort disabled \
  --max-turns 1 --max-output-tokens 32 --max-model-request-retries 0 \
  --permission-mode dont_ask --tools "" --disallowed-tools '*' \
  --strict-mcp-config --mcp-config '{"mcpServers":{}}' --setting-sources "" \
  --settings "$BASE/settings.pinned.json" --no-session-persistence \
  --cwd /tmp/decoy-work --config-dir /tmp/decoy-config "$PROMPT" >/tmp/decoy.out 2>/tmp/decoy.err || rc=$?
kv decoy_exit "$rc"
if [ -e /tmp/decoy-project-marker ]; then kv decoy_project_marker present; else kv decoy_project_marker absent; fi
if [ -e /tmp/decoy-user-marker ]; then kv decoy_user_marker present; else kv decoy_user_marker absent; fi
kv decoy_stderr_head "$(head -2 /tmp/decoy.err | scrub | tr '\n' '|')"

say "## G list-models offline"
rc=0
s=$(date +%s%N)
env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/qoder-home \
  XDG_CONFIG_HOME=/tmp/qoder-home/config XDG_CACHE_HOME=/tmp/qoder-home/cache XDG_STATE_HOME=/tmp/qoder-home/state \
  LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/qoder-config QODER_PROGRAM_STATUS=0 QODER_FEATURE_WORKFLOWS_DISABLE=1 \
  "$CLI" --list-models --config-dir /tmp/qoder-config --setting-sources "" \
  --settings "$BASE/settings.pinned.json" >/tmp/models.out 2>/tmp/models.err || rc=$?
e=$(date +%s%N)
kv list_models_exit "$rc"
kv list_models_ms "$(( (e - s) / 1000000 ))"
kv list_models_stdout_bytes "$(wc -c < /tmp/models.out | tr -d ' ')"
say "# list-models stderr head"
head -3 /tmp/models.err | scrub

say "## H unknown settings key"
printf '%s\n' '{"general":{"bogusKeyForProbe":true}}' > /tmp/bogus-settings.json
rc=0
env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/qoder-home \
  XDG_CONFIG_HOME=/tmp/qoder-home/config XDG_CACHE_HOME=/tmp/qoder-home/cache XDG_STATE_HOME=/tmp/qoder-home/state \
  LANG=C.UTF-8 QODER_CONFIG_DIR=/tmp/qoder-config QODER_PROGRAM_STATUS=0 \
  "$CLI" --print --output-format json --model "$MODEL" --max-turns 1 \
  --permission-mode dont_ask --tools "" --setting-sources "" \
  --settings /tmp/bogus-settings.json --no-session-persistence \
  --cwd /tmp/qoder-work --config-dir /tmp/qoder-config "$PROMPT" >/tmp/bogus.out 2>/tmp/bogus.err || rc=$?
kv bogus_exit "$rc"
kv bogus_stderr_head "$(head -3 /tmp/bogus.err | scrub | tr '\n' '|')"

say "## I remaining processes"
REMAINING=""
for p in /proc/[0-9]*; do
  c=$(cat "$p/comm" 2>/dev/null || true)
  case "$c" in
    *qoder*|*node*) REMAINING="$REMAINING ${p#/proc/}:$c" ;;
  esac
done
kv remaining_processes "${REMAINING:-none}"
