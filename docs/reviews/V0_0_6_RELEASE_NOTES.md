# Worker MCP v0.0.6 — Release Notes (December 16, 2026)

**Status:** deployed to production and minimum acceptance testing completed. The `v0.0.6` tag marks the final state of this release; the actual deployed Worker implementation is **`919caec2b692ee27fc117ac7a9fde2d4ec030fdf`** (subsequent documentation and release commits do not change the application code).

## Deployed

| Service | Revision | NAS image | Container |
|---|---|---|---|
| Worker MCP | `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` | `sha256:4327f31eb2afc008c2956a74b4dde701461ea25c6bdf157186e4bc49934f8d49` | `c865f71a89ff…` |
| CK MCP | `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` | `sha256:b36e313aafa68cce4373999b9a9862a54e97adbd904ba4cc5a8ca0fc022c9c7a` | `60e03cc9b56b…` |

Both services are healthy with 0 restarts; OpenClaw remained unchanged. NAS management update: `b08c5579…` (CK commit `d5ada50`), `integrity/qualified=true`, `pending=null`. Image labels: Worker `revision=919caec…`, `version=git-919caec2b692`, `worker-mcp.ledger-downgrade=3-to-2`; CK `revision=d455e6d…`, `version=git-d455e6da4fb8`.

## Features

- **Configurable provider ordering:** Qwen/Basalt (local, priority 10), GLM/Project Maya (local, priority 10), OpenRouter (priority 20) in one candidate list; Qoder completely disabled.
- **OpenRouter:** `deepseek/deepseek-v4.1-flash-1214` via `deepinfra` (ZDR), fixed model pin, key file `/run/secrets/openrouter_api_key` (0400), key limit USD 20 with a daily reset.
- **Safeguards:** cloud gates (`cloud_allowed=true`, explicit `data_class`), budgets (USD 0.05 per request, USD 10 per month), capability and context checks, no retry/fallback after dispatch, replay protection, ledger schema 3.
- **Administrative ChatGPT control and precheck:** remain disabled.

## Acceptance

- Qwen (ChatGPT): `QWEN_OK`, `local`/`basalt`, 1 attempt, USD 0; formally `OUTPUT_UNCONFIRMED`.
- GLM (ChatGPT): `GLM_OK`, `local`, 1 attempt, USD 0; Qwen → GLM switch without restarting Worker or CK; formally `OUTPUT_UNCONFIRMED`.
- OpenRouter fallback (ChatGPT, local models off): `status=ok`, `result_status=complete`, `CLOUD_OK`, `openrouter`/`DeepInfra`, 1 attempt, `cost_usd=0.000014308`; identical OpenRouter usage delta.
- `cloud_allowed=false` without local models: `NO_ELIGIBLE_MODEL`, `not_sent`, 0 attempts, no costs.
- No duplicate billing or replacement inference; ledger `completed 18`, `failed 9`, `attempts booked 24 / released 3`, `reservations booked 2` (monthly and per-request windows for the single cloud order), `active_blocks=0`.

## Security

- NAS images scanned without filtering (Trivy 0.77.0, DB `2026-12-15T19:06:38Z`): Worker **0 vulnerabilities / 0 secrets**, 38 SBOM components; CK **47 HIGH / 0 CRITICAL / 0 secrets**, 192 findings, 18 HIGH packages, 0 HIGH fixes; no new HIGH/CRITICAL findings compared with the local reference. Time-limited CK HIGH risk acceptance by the operator was documented.
- Backups and restore rehearsals for schemas 2 and 3 completed; rollback targets: Worker `3d864f56c7a1…` (v0.0.5 image with route environment variables) and CK `b849b41b83e0…` (v0.0.5 image).

## Known limitations and exclusions

- Local responses are formally `OUTPUT_UNCONFIRMED` due to the conservative `stop` semantics (content is correct; the master checks completeness).
- **Codex acceptance is pending** (credits exhausted; ChatGPT delegation demonstrated).
- The OpenRouter model pin is fixed; the `worker-cloud` preset is not consumed in the MVP.
- Qoder and administrative ChatGPT control remain disabled; no proven Codex credit savings; 24-hour observation and token rotation before January 12, 2027 remain pending.

Evidence, raw scan data and acceptance records are retained in the operator's private storage (not in Git). Operational documentation: [DEPLOYMENT.md](../../DEPLOYMENT.md), [CHANGELOG.md](../../CHANGELOG.md), [HANDOFF.md](../../HANDOFF.md), [ROADMAP.md](../../ROADMAP.md).
