# Worker MCP

## Overview

Worker MCP is a self-hosted Go service for bounded inference delegation from an MCP client to an explicitly configured model provider. A coordinating agent delegates focused drafts or analyses and independently verifies the result. The worker does not execute commands, edit files, control GPUs or recursively delegate work.

- **Protocol:** one authenticated Streamable HTTP MCP tool, `worker_execute`, with explicit limits, request identifiers and bounded responses.
- **Providers:** a configured local OpenAI-compatible endpoint (Qwen via Basalt and GLM via Project Maya, both priority 10) and OpenRouter (priority 20, pinned `deepseek/deepseek-v4.1-flash-1214` via DeepInfra, ZDR). Qoder is disabled. No automatic retries or fallback.
- **Accounting:** SQLite ledger, per-request limits and separate accounting units where applicable.
- **Deployment:** separate Docker service with optional integration through [Synology MCP Server](https://github.com/kaichri/synology-mcp-server) on a dedicated network. The documented NAS deployment has no independent public Worker endpoint.

**Status:** v0.0.6 is deployed (Worker `919caec`, CK `d455e6d`). Qwen and GLM work locally, and OpenRouter works via DeepInfra. Local answers are formally `OUTPUT_UNCONFIRMED` because `stop` is treated conservatively; OpenRouter uses a fixed model pin. Qoder and administrative ChatGPT control remain disabled. The intended reduction in premium-model usage is a project goal; actual Codex credit savings are not yet demonstrated.

### Get started safely

Use the Go version declared in [go.mod](go.mod). In an isolated checkout, run:

```bash
go vet ./...
go test ./...
```

Dependencies may require an initial download. Use synthetic data, the mock provider, a dedicated expiring test token and separate data volumes for initial evaluation. Follow [DEPLOYMENT.md](DEPLOYMENT.md) and [config.env.example](config.env.example); never reuse production credentials or ledgers.

Read [ARCHITECTURE.md](ARCHITECTURE.md), [SECURITY.md](SECURITY.md), and [ROADMAP.md](ROADMAP.md) for details. Contributions are welcome: [contribution guidelines](CONTRIBUTING.md), [license](LICENSE), and [public release checklist](docs/public-release-checklist.md).

---

<a id="deutsche-projektdokumentation"></a>

## Project documentation

**v0.0.6 has been deployed to production and has passed minimum acceptance testing since December 16, 2026.** Worker `919caec` (NAS image `sha256:4327f31e…`, container `c865f71a…`) and CK `d455e6d` (NAS image `sha256:b36e313a…`, container `60e03cc9…`) are healthy; OpenClaw remained unchanged. **Configurable provider ordering** is active: local `qwen` and `glm` with priority 10, `openrouter` with priority 20 (`deepseek/deepseek-v4.1-flash-1214` via `deepinfra`, ZDR, fixed model pin), and Qoder disabled. Cloud gates (`ENABLED=true` + `POOL=true`, `cloud_allowed=true`, explicit `data_class`), budgets and quotas, capability filters, route blocks and `operator_release` remain unchanged; no replacement inference, retry or duplicate booking after dispatch. Budgets: USD 0.05 per request, USD 10 per month; OpenRouter key limit USD 20 with a daily reset. Administrative access (ChatGPT admin read/write, Codex execution/precheck only) remains **disabled**. **Known limitations:** local responses are formally `OUTPUT_UNCONFIRMED` because of the conservative interpretation of `stop` (content is correct; the master checks completeness); Codex acceptance is pending due to exhausted credits; OpenRouter uses a fixed model pin (the `worker-cloud` preset is not consumed); Qoder remains disabled; actual Codex credit savings have not been demonstrated. [Deployment](DEPLOYMENT.md) · [Release notes](docs/reviews/V0_0_6_RELEASE_NOTES.md) · [Changelog](CHANGELOG.md) · [Handoff](HANDOFF.md) · [Roadmap](ROADMAP.md) · [Final review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) · [Provider ordering qualification](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md) · [Completion report](docs/reviews/V0_0_6_FINAL_COMPLETION_REPORT.md).

v0.0.3 introduced local model integration through a static endpoint, using the model identity from the response without billing in USD or credits. v0.0.4 introduced the first Synology deployment and access exclusively through CK MCP.

Worker MCP primarily aims to measurably reduce Codex credit consumption while maintaining development quality; ChatGPT remains an additional use case. Suitable tasks are delegated early. Workers deliver drafts and analyses. Files, commands, tests, integration and approval remain the responsibility of the master. Even a successful worker call is not an instruction to execute its suggestions.

**Project goal** — At least 20% actual Codex credit savings at unchanged development quality; target 35%, stretch target 50%; as little additional manual effort as possible; no unauthorized cloud calls or duplicate bookings. The previous ChatGPT tests A–E establish only qualitative acceptance of the delegation strategy; actual savings have not yet been demonstrated. Technical feasibility and economic evidence are evaluated separately.

**Smallest technical proof** — Codex delegates a synthetic test draft through `worker_execute` to exactly one manually qualified model. One order, one attempt, one cost limit. Qoder and OpenRouter remain optional worker providers, not master clients; both can remain blocked for security or cost reasons. The first actual call has taken place and is [documented](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md).

<a id="historischer-stand-v001"></a>

## Historical state of v0.0.1

A Go process provides exactly one MCP tool: `worker_execute`. The endpoint uses Streamable HTTP at `/mcp`, with authentication and Host and Origin checks. An order is a single serial attempt with a reserved cost limit in a SQLite ledger. The core has no knowledge of model names; the provider is configured, and the mock provider is used for qualification.

No billable call, deployment or push. The OpenRouter adapter was tested only against local test servers.

**Routing in v0.0.3** — The implemented providers are `mock`, `local`, `openrouter` and `qoder`. `local` contacts exactly one static OpenAI-compatible endpoint, checks the model identity in the response, bills neither USD nor credits, and does not fall back to a cloud route. Qoder remains disabled and OpenRouter unchanged.

| Check | Command |
| --- | --- |
| Formatting, analysis, tests | `gofmt -l .`, `go vet ./...`, `go test ./...` |
| Race detector | `docker build --target race .` |
| Container | `docker compose up -d --build` |
| Native local route | `WORKER_PROVIDER=local worker-mcp serve`, then `python scripts/mcp_smoke.py --url http://127.0.0.1:18083/mcp --token "$TOKEN" --data-class synthetic --max-output-tokens 512` |
| Protocol | `python scripts/mcp_smoke.py --url http://127.0.0.1:18082/mcp --token "$TOKEN"` |
| Codex protocol | `python scripts/codex_mcp_check.py --url http://127.0.0.1:18082/mcp --token "$TOKEN"` |

Generate a client token with `docker run --rm --entrypoint /usr/local/bin/worker-mcp worker-mcp:<Tag> token <client> [stunden] [scopes]`. The `entry=...` line belongs in the token file under `secrets/`; the token itself must not be committed to the repository. The command's `[stunden]` argument denotes hours.

One access path, one worker: the worker is reachable on the `ck-worker-internal` network at `http://worker-mcp:8080/mcp` and on the NAS at `127.0.0.1:18082`; it has no public address. Active master clients are exclusively Codex and ChatGPT; ChatGPT remains connected to CK MCP and calls the execution tool through CK MCP as an internal client. DeepSeek Harness, Qoder, Antigravity and OpenClaw need no worker client integration. See the [deployment guide](DEPLOYMENT.md), section “Shared access through CK MCP” (original heading: “Gemeinsamer Zugang über CK MCP”).

| Reader's question | Document |
| --- | --- |
| How are decisions made and usage accounted for? | [Architecture](ARCHITECTURE.md) and [decisions](docs/adr/0001-kern.md) |
| What limits apply? | [Security](SECURITY.md) and [working rules](AGENTS.md) |
| What must work on the DS423+? | [Deployment and recovery](DEPLOYMENT.md) |
| What has been implemented and tested? | [Implementation report](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) and [review assignment](docs/reviews/V0_0_1_DEEPSEEK_HANDOFF.md) |
| What do we examine next? | [Roadmap](ROADMAP.md), [open questions](docs/OPEN_QUESTIONS.md) and [A/B experiment](docs/benchmarks/AB.md) |
| When is the version good enough? | [Roadmap](ROADMAP.md) and [A/B experiment](docs/benchmarks/AB.md) |
| How were the 16 findings evaluated? | [DeepSeek Flash](docs/reviews/PHASE_0A_DEEPSEEK_REVIEW.md) and [decisions](docs/reviews/PHASE_0A_REVIEW_RESOLUTION.md) |
| What is handed over? | [Handoff](HANDOFF.md) and [sources](docs/QUELLEN.md) |

This repository contains the implementation through v0.0.6 (deployed to production on December 16, 2026), the recorded planning and isolated test programs for Phase 0B. The production launchers, evidence and rollback instructions are deliberately not included here; they are retained permanently in the operator's private storage (see [Deployment](DEPLOYMENT.md), section “Production state of v0.0.6” (original heading: “Produktivstand v0.0.6”)). The authorized account access for A and C has been completed. Do not treat example values as measurement results. Without explicit authorization, do not implement changes, run live tests, invoke providers, publish changes or perform NAS operations.

<a id="ergebnisvertrag-ab-v005-phase-1"></a>

### Result contract starting with v0.0.5 Phase 1

`status: ok` requires `result_status: complete` and confirmed completion (`finish_reason: stop`). With `format: json`, `result` must also contain exactly one syntactically valid JSON value. The field remains a string.

For an unusable model response, `result_status` is `truncated` (limit reached), `invalid` (empty content or invalid JSON), or `unconfirmed` (the finish reason is absent or does not confirm complete output, or the actual output length is not confirmed by reported output tokens). These results have `status: error`; `unconfirmed` preserves the text only as a `draft`. A provider or validation error may occur without a `result_status`.

`provider_dispatch` describes delivery to the provider. `not_sent` means that no inference request was delivered. `possibly_sent` indicates unconfirmed delivery after a send attempt. `sent` indicates confirmed dispatch. For legacy orders or in-progress duplicates, the status may be `unknown`. Reported usage remains separate from response quality. For a duplicate, usage and dispatch refer to the original order.
Details on configurable limits, template matching and the planned isolated benchmark are documented in the [Phase 2 protocol](docs/benchmarks/V0_0_5_PHASE2.md).
