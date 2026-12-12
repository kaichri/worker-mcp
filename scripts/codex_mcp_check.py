#!/usr/bin/env python3
"""Codex compatibility check against a running worker-mcp endpoint.

The check starts `codex app-server` in an isolated CODEX_HOME, discovers the
worker tool and calls it twice through the app-server protocol. It never sends
turn/start, so no model call and no premium quota is used. The worker provider
must be the local mock.

Usage:
    python scripts/codex_mcp_check.py --url http://127.0.0.1:18083/mcp --token "$TOKEN"
"""

import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
import threading
import uuid
from pathlib import Path


def tool_answer(result):
    """Return the decoded worker answer from an app-server tool call result."""
    for item in result.get("content", []):
        if item.get("type") == "text":
            return json.loads(item["text"])
    raise RuntimeError("tool result carried no text content")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", required=True)
    parser.add_argument("--token", required=True)
    parser.add_argument("--codex", default="codex")
    args = parser.parse_args()

    exe = shutil.which(args.codex)
    if not exe:
        print("codex executable not found")
        return 2

    with tempfile.TemporaryDirectory() as folder:
        home = Path(folder)
        (home / "config.toml").write_text(f'''model_provider = "offline"
[model_providers.offline]
name = "offline"
base_url = "http://127.0.0.1:1/v1"
wire_api = "responses"
[features]
plugins = false
[analytics]
enabled = false
[mcp_servers.worker]
url = "{args.url}"
bearer_token_env_var = "WORKER_BEARER"
''', encoding="utf-8")

        env = {k: os.environ[k] for k in ("SystemRoot", "PATH", "WINDIR") if k in os.environ}
        env.update(
            HTTPS_PROXY="http://127.0.0.1:1",
            HTTP_PROXY="http://127.0.0.1:1",
            NO_PROXY="127.0.0.1,localhost",
            GIT_CONFIG_NOSYSTEM="1",
            CODEX_HOME=str(home),
            HOME=str(home),
            USERPROFILE=str(home),
            TEMP=str(home),
            TMP=str(home),
            WORKER_BEARER=args.token,
        )
        process = subprocess.Popen(
            [exe, "app-server"], env=env, cwd=home, stdin=subprocess.PIPE,
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, encoding="utf8")
        timer = threading.Timer(40, process.kill)
        timer.start()

        def rpc(method, params, idx=None):
            data = {"jsonrpc": "2.0", "method": method, "params": params}
            if idx is not None:
                data["id"] = idx
            process.stdin.write(json.dumps(data) + "\n")
            process.stdin.flush()
            if idx is None:
                return None
            for line in process.stdout:
                try:
                    message = json.loads(line)
                except json.JSONDecodeError:
                    continue
                if message.get("id") == idx and "method" not in message:
                    if "error" in message:
                        raise RuntimeError(f"{method}: {message['error']}")
                    return message["result"]
            raise RuntimeError(f"{method}: no response")

        try:
            rpc("initialize", {"clientInfo": {"name": "worker-mcp-check", "version": "0.1"},
                               "capabilities": {"experimentalApi": True}}, 1)
            rpc("initialized", {})
            thread = rpc("thread/start", {"ephemeral": True, "cwd": str(home),
                                          "approvalPolicy": "never", "sandbox": "read-only"}, 2)
            thread_id = thread["thread"]["id"]

            status = rpc("mcpServerStatus/list", {"threadId": thread_id}, 3)
            listed = json.dumps(status)
            if "worker_execute" not in listed:
                print("discovery failed: worker_execute not listed")
                print(listed[:800])
                return 1
            print("discovery ok: worker_execute listed by codex")

            arguments = {"request_id": f"codex-{uuid.uuid4().hex[:12]}",
                         "task": "Return the word ok.", "cloud_allowed": True}
            first = rpc("mcpServer/tool/call", {"threadId": thread_id, "server": "worker",
                                                "tool": "worker_execute", "arguments": arguments}, 4)
            answer = tool_answer(first)
            if answer.get("result") != "mock worker result" or answer.get("duplicate", False):
                print("first call did not return a fresh mock result")
                print(json.dumps(first)[:800])
                return 1
            print(f"call ok: status={answer.get('status')} result={answer.get('result')!r} "
                  f"cost_usd={answer.get('usage', {}).get('cost_usd')} "
                  f"duplicate={answer.get('duplicate', False)}")

            second = rpc("mcpServer/tool/call", {"threadId": thread_id, "server": "worker",
                                                 "tool": "worker_execute", "arguments": arguments}, 5)
            replay = tool_answer(second)
            if replay.get("duplicate") is not True:
                print("second call was not replayed as a duplicate")
                print(json.dumps(second)[:800])
                return 1
            print("replay ok: identical request_id was not sent twice")
            print("no turn/start was issued, so no model call and no premium quota was used")
            return 0
        except Exception as err:  # noqa: BLE001 - the check reports any protocol failure
            print(f"codex check failed: {err}")
            return 1
        finally:
            timer.cancel()
            try:
                process.stdin.close()
            except OSError:
                pass
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


if __name__ == "__main__":
    sys.exit(main())
