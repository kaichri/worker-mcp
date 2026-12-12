#!/usr/bin/env python3
"""Minimal MCP streamable HTTP smoke test for worker-mcp.

Usage:
    python scripts/mcp_smoke.py --url http://127.0.0.1:18083/mcp --token "$TOKEN"

The script performs initialize, tools/list and one worker_execute call and
prints one compact line per step. It never contacts a billable provider by
itself; the configured provider decides that.
"""

import argparse
import json
import sys
import urllib.error
import urllib.request


def post(url, token, payload, session_id=None, expect_error=False):
    body = json.dumps(payload).encode("utf-8")
    request = urllib.request.Request(url, data=body, method="POST")
    request.add_header("Content-Type", "application/json")
    request.add_header("Accept", "application/json, text/event-stream")
    if token:
        request.add_header("Authorization", "Bearer " + token)
    if session_id:
        request.add_header("Mcp-Session-Id", session_id)
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            raw = response.read().decode("utf-8")
            return response.status, dict(response.headers), json.loads(raw) if raw else None
    except urllib.error.HTTPError as err:
        if not expect_error:
            raise
        return err.code, dict(err.headers), None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", required=True)
    parser.add_argument("--token", default="")
    parser.add_argument("--request-id", default="smoke-1")
    parser.add_argument("--task", default="Return the word ok.")
    parser.add_argument("--negative", action="store_true",
                        help="expect the call to be rejected before any tool runs")
    args = parser.parse_args()

    status, headers, body = post(args.url, args.token, {
        "jsonrpc": "2.0", "id": 1, "method": "initialize",
        "params": {"protocolVersion": "2025-06-18", "capabilities": {},
                   "clientInfo": {"name": "worker-mcp-smoke", "version": "1"}},
    }, expect_error=args.negative)
    if args.negative:
        print(f"initialize status={status}")
        return 0 if status in (401, 403) else 1
    if status != 200:
        print(f"initialize failed status={status}")
        return 1
    session_id = headers.get("Mcp-Session-Id") or headers.get("mcp-session-id")
    print(f"initialize status={status} protocol={body['result']['protocolVersion']} "
          f"server={body['result']['serverInfo']['name']} {body['result']['serverInfo']['version']}")

    post(args.url, args.token, {"jsonrpc": "2.0", "method": "notifications/initialized"},
         session_id=session_id)

    status, _, body = post(args.url, args.token, {"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
                           session_id=session_id)
    tools = body["result"]["tools"]
    print(f"tools/list status={status} tools={[tool['name'] for tool in tools]} "
          f"schema_bytes={len(json.dumps(tools[0]['inputSchema']))}")

    status, _, body = post(args.url, args.token, {
        "jsonrpc": "2.0", "id": 3, "method": "tools/call",
        "params": {"name": "worker_execute", "arguments": {
            "request_id": args.request_id, "task": args.task, "cloud_allowed": True}},
    }, session_id=session_id)
    result = body["result"]
    answer = json.loads(result["content"][0]["text"])
    print(f"tools/call status={status} is_error={result.get('isError', False)} "
          f"answer_status={answer['status']} result={answer.get('result', '')!r} "
          f"cost_usd={answer.get('usage', {}).get('cost_usd')} "
          f"duplicate={answer.get('duplicate', False)}")
    if answer["status"] != "ok":
        print(json.dumps(answer, separators=(",", ":")))
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
