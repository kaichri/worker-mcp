#!/usr/bin/env python3
"""One worker_execute order against a running worker-mcp core.

Used by the offline container qualification. The script performs initialize,
tools/call and prints the answer object of the tool call as one JSON line, so
that the caller can inspect status, usage and error fields of a refused order
as well. It never contacts a provider by itself; the configured route decides.
"""

import argparse
import json
import sys
import urllib.error
import urllib.request


def post(url, token, payload, session_id=None):
    body = json.dumps(payload).encode("utf-8")
    request = urllib.request.Request(url, data=body, method="POST")
    request.add_header("Content-Type", "application/json")
    request.add_header("Accept", "application/json, text/event-stream")
    request.add_header("Authorization", "Bearer " + token)
    if session_id:
        request.add_header("Mcp-Session-Id", session_id)
    try:
        with urllib.request.urlopen(request, timeout=300) as response:
            raw = response.read().decode("utf-8")
            return response.status, dict(response.headers), json.loads(raw) if raw else None
    except urllib.error.HTTPError as err:
        raw = err.read().decode("utf-8")
        return err.code, dict(err.headers), json.loads(raw) if raw else None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", required=True)
    parser.add_argument("--token", required=True)
    parser.add_argument("--request-id", required=True)
    parser.add_argument("--task", required=True)
    parser.add_argument("--context", default=None)
    parser.add_argument("--data-class", default="synthetic")
    parser.add_argument("--timeout-ms", type=int, default=None)
    parser.add_argument("--max-output-tokens", type=int, default=None)
    parser.add_argument("--format", default=None)
    args = parser.parse_args()

    arguments = {
        "request_id": args.request_id,
        "task": args.task,
        "cloud_allowed": True,
        "data_class": args.data_class,
    }
    for key, value in (("context", args.context), ("timeout_ms", args.timeout_ms),
                       ("max_output_tokens", args.max_output_tokens), ("format", args.format)):
        if value is not None:
            arguments[key] = value

    status, headers, body = post(args.url, args.token, {
        "jsonrpc": "2.0", "id": 1, "method": "initialize",
        "params": {"protocolVersion": "2025-06-18", "capabilities": {},
                   "clientInfo": {"name": "worker-mcp-qualification", "version": "1"}},
    })
    if status != 200:
        print(json.dumps({"protocol_error": "initialize", "status": status}))
        return 2
    session_id = headers.get("Mcp-Session-Id") or headers.get("mcp-session-id")
    post(args.url, args.token, {"jsonrpc": "2.0", "method": "notifications/initialized"},
         session_id=session_id)

    status, _, body = post(args.url, args.token, {
        "jsonrpc": "2.0", "id": 2, "method": "tools/call",
        "params": {"name": "worker_execute", "arguments": arguments},
    }, session_id=session_id)
    if status != 200 or body is None or "result" not in body:
        print(json.dumps({"protocol_error": "tools/call", "status": status, "body": body}))
        return 2
    result = body["result"]
    try:
        answer = json.loads(result["content"][0]["text"])
    except (KeyError, IndexError, ValueError):
        print(json.dumps({"protocol_error": "answer", "result": result}))
        return 2
    print(json.dumps(answer, separators=(",", ":")))
    return 0


if __name__ == "__main__":
    sys.exit(main())
