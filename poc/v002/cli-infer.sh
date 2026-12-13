#!/bin/sh
# Documented qodercli invocation for the Worker MCP Qoder adapter (v0.0.2 measurement).
# Modes: --print-env-names | --offline-check | (default) inference with a PAT in the caller's environment.
# Only documented flags are used; the child environment is built from an explicit allowlist via env -i.
set -eu

BASE=/opt/v002
CLI=/opt/qodercli
SETTINGS=$BASE/settings.pinned.json
PIN=$BASE/qoder-pin.json

MODEL=""
EFFORT="disabled"
MAX_OUTPUT_TOKENS="4096"
OUTPUT_FORMAT="json"
THINKING=""
MODE="infer"
DEBUG="no"
PROMPT=""

while [ $# -gt 0 ]; do
  case "$1" in
    --print-env-names) MODE="envnames"; shift ;;
    --offline-check) MODE="offline"; shift ;;
    --debug) DEBUG="yes"; shift ;;
    --model) MODEL="${2:-}"; shift 2 ;;
    --effort) EFFORT="${2:-}"; shift 2 ;;
    --thinking) THINKING="${2:-}"; shift 2 ;;
    --output-format) OUTPUT_FORMAT="${2:-}"; shift 2 ;;
    --max-output-tokens) MAX_OUTPUT_TOKENS="${2:-}"; shift 2 ;;
    *) PROMPT="$1"; shift ;;
  esac
done

env_names() {
  printf '%s\n' PATH HOME XDG_CONFIG_HOME XDG_CACHE_HOME XDG_STATE_HOME LANG \
    QODER_CONFIG_DIR QODER_WORKING_DIR QODER_MODEL QODER_SUBAGENT_MODEL \
    QODER_PERMISSION_MODE QODER_PROGRAM_STATUS QODER_FEATURE_WORKFLOWS_DISABLE
  if [ "$MODE" = "infer" ]; then
    printf '%s\n' QODER_PERSONAL_ACCESS_TOKEN
  fi
  return 0
}

if [ "$MODE" = "envnames" ]; then
  env_names | sort
  exit 0
fi

if [ -z "$MODEL" ] || [ -z "$PROMPT" ]; then
  echo "usage: cli-infer.sh [--offline-check] [--debug] --model <id> [--effort <level>] [--thinking <mode>] [--output-format <fmt>] [--max-output-tokens <n>] <prompt>" >&2
  exit 64
fi

HOME_DIR=${QODER_HOME:-/tmp/qoder-home}
CONFIG_DIR=${QODER_CONFIG_DIR:-/tmp/qoder-config}
WORK_DIR=${QODER_WORKING_DIR:-/tmp/qoder-work}
DIAG_DIR=${QODER_DIAG_DIR:-/tmp/qoder-diag}

mkdir -p "$HOME_DIR/config" "$HOME_DIR/cache" "$HOME_DIR/state" "$CONFIG_DIR" "$WORK_DIR" "$DIAG_DIR"
chmod 700 "$HOME_DIR" "$CONFIG_DIR" "$WORK_DIR" "$DIAG_DIR"

if [ -n "$(ls -A "$WORK_DIR" 2>/dev/null)" ]; then
  echo "working directory is not empty: $WORK_DIR" >&2
  exit 65
fi

EXPECTED=$(node -e "process.stdout.write(require('$PIN').cli.binarySha256)")
if ! printf '%s  %s\n' "$EXPECTED" "$CLI" | sha256sum -c - >/dev/null 2>&1; then
  echo "pinned qodercli checksum mismatch" >&2
  exit 70
fi

set -- \
  "PATH=/usr/local/bin:/usr/bin:/bin" \
  "HOME=$HOME_DIR" \
  "XDG_CONFIG_HOME=$HOME_DIR/config" \
  "XDG_CACHE_HOME=$HOME_DIR/cache" \
  "XDG_STATE_HOME=$HOME_DIR/state" \
  "LANG=C.UTF-8" \
  "QODER_CONFIG_DIR=$CONFIG_DIR" \
  "QODER_WORKING_DIR=$WORK_DIR" \
  "QODER_MODEL=$MODEL" \
  "QODER_SUBAGENT_MODEL=$MODEL" \
  "QODER_PERMISSION_MODE=dont_ask" \
  "QODER_PROGRAM_STATUS=0" \
  "QODER_FEATURE_WORKFLOWS_DISABLE=1"

if [ "$MODE" = "infer" ]; then
  if [ -z "${QODER_PERSONAL_ACCESS_TOKEN:-}" ]; then
    echo "QODER_PERSONAL_ACCESS_TOKEN is not set in the caller environment" >&2
    exit 66
  fi
  set -- "$@" "QODER_PERSONAL_ACCESS_TOKEN=$QODER_PERSONAL_ACCESS_TOKEN"
fi

set -- "$@" \
  "$CLI" \
  --print \
  --output-format "$OUTPUT_FORMAT" \
  --model "$MODEL" \
  --reasoning-effort "$EFFORT" \
  --max-turns 1 \
  --max-output-tokens "$MAX_OUTPUT_TOKENS" \
  --max-model-request-retries 0 \
  --permission-mode dont_ask \
  --tools "" \
  --disallowed-tools '*' \
  --strict-mcp-config \
  --mcp-config '{"mcpServers":{}}' \
  --setting-sources "" \
  --settings "$SETTINGS" \
  --no-session-persistence \
  --cwd "$WORK_DIR" \
  --config-dir "$CONFIG_DIR"

if [ "$DEBUG" = "yes" ]; then
  set -- "$@" --debug
fi

if [ -n "$THINKING" ]; then
  set -- "$@" --thinking "$THINKING"
fi

set -- "$@" "$PROMPT"

# The process start directory determines the manifest project id, so it must be the empty work dir.
cd "$WORK_DIR"

exec env -i "$@" 2>>"$DIAG_DIR/cli-stderr.log"
