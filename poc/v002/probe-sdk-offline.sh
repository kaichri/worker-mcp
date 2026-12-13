#!/bin/sh
# Offline run of the documented SDK probe under a hard wall-clock limit.
# Reports the node exit code and any remaining runtime processes before the container exits.
set -u

kv() { printf '%s=%s\n' "$1" "$2"; }

rc=0
timeout 300 node /opt/v002/probe-sdk-offline.mjs || rc=$?
kv node_exit "$rc"

REMAINING=""
for p in /proc/[0-9]*; do
  c=$(cat "$p/comm" 2>/dev/null || true)
  case "$c" in
    *qoder*|*node*|*bun*) REMAINING="$REMAINING ${p#/proc/}:$c" ;;
  esac
done
kv remaining_processes "${REMAINING:-none}"
