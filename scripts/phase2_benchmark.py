#!/usr/bin/env python3
"""Print the v0.0.5 benchmark plan or run one arm against an isolated loopback stack."""

import argparse
import json
import os
import time
import urllib.request
import uuid


PORTS = {"worker": 19082, "gateway": 19083}
BUDGETS = (2000, 4096, 8192, 16384)
EFFORTS = ("default", "none", "low", "medium", "high")
ROWS = 1200
READ_LIMIT = 2 * 1024 * 1024


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def request(opener, url, headers, method, ident=None, params=None, timeout=220):
    data = {"jsonrpc": "2.0", "method": method}
    if ident is not None:
        data["id"] = ident
    if params is not None:
        data["params"] = params
    req = urllib.request.Request(url, data=json.dumps(data).encode(), headers=headers)
    with opener.open(req, timeout=timeout) as response:
        if ident is None:
            return response.headers, None
        if response.headers.get_content_type() == "text/event-stream":
            remaining = READ_LIMIT
            event = []
            while remaining > 0:
                line = response.readline(remaining + 1)
                if not line:
                    break
                remaining -= len(line)
                if remaining < 0:
                    break
                if line.startswith(b"data:"):
                    event.append(line[5:].strip())
                if not line.strip() and event:
                    decoded = json.loads(b"\n".join(event))
                    if decoded.get("id") == ident:
                        return response.headers, decoded
                    event.clear()
            raise ValueError("No matching MCP response within the benchmark size limit")
        raw = response.read(READ_LIMIT + 1)
        if len(raw) > READ_LIMIT:
            raise ValueError("MCP response exceeded the benchmark size limit")
        return response.headers, json.loads(raw)


def benchmark(args):
    token = os.environ.get("PHASE2_LAB_TOKEN")
    if not token:
        raise SystemExit("Set PHASE2_LAB_TOKEN to a token for the isolated stack.")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    url = f"http://127.0.0.1:{PORTS[args.route]}/mcp"
    headers = {"Authorization": f"Bearer {token}", "Content-Type": "application/json",
               "Accept": "application/json, text/event-stream"}
    metadata, init = request(opener, url, headers, "initialize", 1, {
        "protocolVersion": "2025-11-25", "capabilities": {},
        "clientInfo": {"name": "phase2-lab", "version": "1"},
    })
    headers["Mcp-Protocol-Version"] = init["result"]["protocolVersion"]
    if metadata.get("Mcp-Session-Id"):
        headers["Mcp-Session-Id"] = metadata["Mcp-Session-Id"]
    request(opener, url, headers, "notifications/initialized")
    _, discovery = request(opener, url, headers, "tools/list", 2)
    schema = next(tool["inputSchema"] for tool in discovery["result"]["tools"] if tool["name"] == "worker_execute")
    print(json.dumps({"route": args.route, "schema": schema}), flush=True)
    order = {"request_id": "p2-" + uuid.uuid4().hex,
             "task": f"Return only a JSON array with exactly {args.rows} pairs [i,i*i], in order from i=0.",
             "data_class": "synthetic", "cloud_allowed": False, "format": "json",
             "max_output_tokens": args.budget, "timeout_ms": args.timeout_ms}
    if args.effort != "default":
        order["reasoning_effort"] = args.effort
    started = time.monotonic()
    try:
        _, reply = request(opener, url, headers, "tools/call", 3,
                           {"name": "worker_execute", "arguments": order}, args.timeout_ms / 1000 + 20)
    except (OSError, ValueError) as error:
        print(json.dumps({"request_id": order["request_id"], "route": args.route,
                          "wall_ms": round((time.monotonic() - started) * 1000),
                          "client_error": type(error).__name__, "dispatch": "unknown"}), flush=True)
        raise SystemExit(1) from None
    response = reply["result"]
    envelope = json.loads(response["content"][0]["text"])
    worker = envelope.get("worker") or envelope
    result = worker.get("result")
    quality = None
    if result is not None:
        try:
            quality = json.loads(result) == [[n, n * n] for n in range(args.rows)]
        except ValueError:
            quality = False
    print(json.dumps({
        "request_id": order["request_id"], "route": args.route, "requested_tokens": args.budget,
        "effort": args.effort, "timeout_ms": args.timeout_ms, "wall_ms": round((time.monotonic() - started) * 1000),
        "result_status": worker.get("result_status"), "finish_reason": worker.get("finish_reason"),
        "provider_dispatch": worker.get("provider_dispatch"), "attempts": worker.get("attempts"),
        "result_bytes": len(result.encode()) if result is not None else None, "quality_ok": quality,
        "usage": worker.get("usage"), "error": worker.get("error"), "mcp_error": response.get("isError", False),
    }), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", action="store_true", help="Run one separately approved lab arm")
    parser.add_argument("--route", choices=PORTS, default="worker")
    parser.add_argument("--budget", type=int, choices=(*BUDGETS, 16385), default=2000)
    parser.add_argument("--effort", choices=(*EFFORTS, "minimal", "max"), default="default")
    parser.add_argument("--rows", type=int, choices=(8, ROWS), default=ROWS)
    parser.add_argument("--timeout-ms", type=int, default=60000)
    args = parser.parse_args()
    if not 1 <= args.timeout_ms <= 580000:
        parser.error("--timeout-ms must be in 1..580000")
    if args.run:
        benchmark(args)
    else:
        print(json.dumps({"ports": PORTS, "budgets": BUDGETS, "efforts": EFFORTS, "rows": [8, ROWS],
                          "negative_budget": 16385, "runs_without_flag": 0}, indent=2))


if __name__ == "__main__":
    main()
