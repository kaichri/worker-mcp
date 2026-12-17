# Roadmap with acceptance criteria

[v0.0.1 qualified locally](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) · [Follow-up review](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) · [Qoder follow-up plan](docs/V0_0_2.md) · [0B.4](docs/poc/PHASE_0B4.md).

Each stage requires its own documented test baseline. All figures are proposed acceptance thresholds. Live tests require approval. Previous tests remain mandatory.

| Stage | Deliverables | Evidence for completion |
| --- | --- | --- |
| 0A | Planning | Documents linked, risks and questions recorded, DeepSeek review consolidated. Stop here. |
| 0B.1 | [Free preliminary assessment](docs/poc/PROVIDER.md) | Versions, license, security profile, AMD64, container and Codex stub assessed. |
| 0B.2 | Isolated Qoder test | Permissions, absence of tools, egress, model binding, Lite consumption, cancellation and resources demonstrated or the route blocked. |
| 0B.3 | Independent OpenRouter test | Limited key, data protection, model, usage and error cases demonstrated with Qoder disabled, or the route blocked. |
| 0B.4 | Selection | Eight criteria documented. Qoder if suitable, otherwise qualified OpenRouter alone. No live MVP without a safe route. |
| v0.0.1 | Codex, execute, one model, SQLite, authentication, cost limit and Docker foundation | Only worker_execute with one serial attempt, TLS and short-lived client bearer. Crash, restore, migration and shutdown tests passed. One accepted test draft from Codex, ten successful stub orders. Missing permission, cloud prohibition, duplicate and insufficient budget generate zero additional calls. Restart preserves bookings. |
| v0.0.2 | Common adapter, discovery, profiles and list | Two adapters tested against the same contract, potentially one as a stub only. New model remains blocked. An unavailable optional provider does not block the other. Multi-provider live operation requires two approvals. |
| v0.0.3 | Local LLM integration through one static OpenAI-compatible endpoint | One provider with `/v1/models` and `/v1/chat/completions`, model identity confirmed from the response, no credit or USD booking, no retry and no fallback, SSRF protection restricted to the configured origin. See the [implementation report](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md) for offline and live evidence. |
| v0.0.4 | Successfully integrated and functionally qualified | Production delegation from ChatGPT through CK MCP and Worker MCP to Basalt on the local route. [Acceptance](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt). Root inventory recheck pending. |
| v0.0.5 · Phase 1 | Result contract, finish reason, dispatch diagnostics and accounting for unusable results — **delivered** | Worker and CK report complete, truncated, invalid and unconfirmed responses in machine-readable form. JSON requires confirmed completion and valid syntax. Reported usage remains booked; the same order ID triggers no additional attempt for a booked result. Offline evidence for all adapters and MCP. [Changelog](CHANGELOG.md) |
| v0.0.5 · Phase 2 | Flexible output limits up to 16,384, order-specific reasoning and understandable MCP parameters — **delivered and deployed** | Target: 8,192 total output tokens as the default, 16,384 for extensive orders, and smaller explicit budgets. Assess the target independently of the tested software state. Independent overall review, deployment qualification and a separate production decision with documented residual risk. [Review and approval document](docs/reviews/V0_0_5_RELEASE_REVIEW.md). [Cutover](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026) |
| v0.0.6 | Dynamic routing, pinned profiles, quotas and dynamic model selection — **deployed and MVP-accepted (December 16, 2026)** | Deployed `919caec` (NAS image `sha256:4327f31e…`, container `c865f71a…`): configurable provider ordering (Qwen/GLM local 10, OpenRouter 20; Qoder off), runtime control retained in code, admin API disabled. OpenRouter is live-qualified with a fixed pin (`deepseek/deepseek-v4.1-flash-1214`/DeepInfra); Qoder activation, Codex acceptance, real A/B credit measurement and 24-hour observation remain open. No data races or duplicate bookings after interruption and restart. [Phase 1 report](docs/reviews/V0_0_6_PHASE1_REPORT.md) · [Final review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) |
| v0.0.6 · Provider contract — **Phase 1 in the working branch** | Generic contract for actually confirmed provider capabilities | Describe consistently which finish reasons can be distinguished reliably, which output and context limits apply, which reasoning parameters and usage fields are supported and how transport interruptions are reported. Mark unknown capabilities explicitly and test providers against the same contract cases. Basalt's ambiguous `stop` is classified as truncation starting in Phase 1; admit 32K and 64K only after proving context, runtime, response size, budget and transport for each route. |
| v0.1 | Full production qualification and dogfooding | Independent review without open blockers; only the active master clients Codex and ChatGPT tested (no client integration for DeepSeek Harness, Qoder, Antigravity and OpenClaw); [NAS acceptance](DEPLOYMENT.md) including restore and 24-hour test passed. Separate operator decision for technical operation. |
| v0.1 · Network | LAN and WAN access like the existing CK MCP | Mandatory requirement, not an optional extension. [Network acceptance](DEPLOYMENT.md) completed: access from LAN and external network through port 443, valid HTTPS certificate, correct authentication, rejection of missing or invalid credentials, no direct external access to internal ports, functioning NAT loopback, access with the Windows PC switched off, unchanged functionality of the existing CK MCP and unchanged budget and security limits. |
| v0.1 · Benefit | [A/B](docs/benchmarks/AB.md) | No relevant degradation of result quality and at least 20% proven actual Codex credit savings, target 35%, stretch target 50%; as little additional manual effort as possible; no unauthorized cloud calls or duplicate bookings. Without evidence, no economic acceptance or expansion of routine operation. |

<a id="aktiver-versionsplan-ab-v006"></a>

## Active version plan starting with v0.0.6

**As of December 16, 2026:** The v0.0.6 MVP is in production and published. Operations, Codex trials and actual credit savings now take priority. The following intermediate versions are a needs-based plan, not delivery dates or approval to implement immediately. The historical work packages and evidence below remain preserved; in the event of conflicting older statements, the current status here prevails.

| Version | Focus | Planned scope and acceptance |
| --- | --- | --- |
| v0.0.6 | Production MVP and operations | Qwen/Basalt, GLM/Project Maya, automatic model switching, OpenRouter/DeepInfra with fixed DeepSeek-1214 pin, cloud prohibition and cost accounting verified in production. Pending: 24-hour observation, Codex live acceptance once credits become available, initial practical credit measurement. Local answers are formally `OUTPUT_UNCONFIRMED` and must be checked as drafts. |
| v0.0.7 | Usability | OpenRouter preset `@preset/worker-cloud` and secure model switching through CK MCP; retain existing model, capability, cost and privacy checks. Securely enable the existing management API for ChatGPT: provider ordering (local-first/cloud-first), enable/disable individual or all routes, usage and history. Precheck for ChatGPT and Codex. No administrative write permissions for Codex; demonstrate actual OAuth grant separation and typed NAS configuration before activation. |
| v0.0.8 | Quality and efficiency | Improve local completion semantics (`OUTPUT_UNCONFIRMED`) only based on demonstrated provider capabilities; qualify larger output budgets and longer client timeouts as needed; evaluate 32K/64K orders only with demonstrated route and client suitability. Reduce delegation overhead based on real usage. |
| v0.0.9 | Optional providers and hardware | Activate Qoder only if benefit is demonstrated and after W-P2-8 is fixed and quota, egress, hardware and live qualification completed. Integrate additional local OpenAI-compatible endpoints (Mac Studio M5 Ultra and DGX Spark) only when available and needed; reuse existing adapters. |
| v0.1.0 | Production and economic acceptance | Meet existing v0.1 acceptance criteria for operation, network, restore, security and dogfooding. Prove actual Codex credit savings using comparable A/B tasks: at least 20%, target 35%, stretch target 50%, without relevant quality degradation. Delegation rate ≥ 80% and technically acceptable results ≥ 90% as target measurements; no unauthorized cloud calls or duplicate bookings. |

<a id="prioritäten-und-feature-freeze"></a>

### Priorities and feature freeze

- For now, use only v0.0.6 in production, complete 24-hour observation and Codex live acceptance, and conduct initial economic measurements. Initially adjust personal delegation instructions only in Codex; no additional AGENTS rules or skills.
- Review the time-limited CK security risk acceptance in due time; rotate Worker client tokens before January 12, 2027. Essential security and operational maintenance remains permitted.
- Do not start a new feature version until practical experience and initial reliable measurements justify the next development effort. Presets and administrative control take priority among optional enhancements.
- Qoder remains disabled and lower priority; additional hardware only when available. No new master clients, generic NAS admin permissions or further architecture redesign.
- Approve each enhancement separately, implement minimally and qualify it with focused tests. No further extensive reviews without a specific reason. Economic measurement begins during v0.0.6 operation and is not postponed to v0.1.0.

<a id="v006--verbindliche-erweiterung-aktive-nutzung-cloud-verwaltung-gesamtqualifikation"></a>

## v0.0.6 · Mandatory extension: active use, cloud, management and overall qualification

**Finding of December 14, 2026:** `worker_execute` is installed and functional via CK MCP in ChatGPT and Codex, but is rarely used in ordinary development work. Availability of an MCP tool alone is insufficient. An active delegation strategy is therefore a mandatory extension of v0.0.6. **Project goal:** Worker MCP primarily aims to measurably reduce Codex credit consumption while maintaining development quality; ChatGPT remains an additional use case. Codex and ChatGPT are the only active master clients. The binding delegation instructions are already configured in their personal settings; the other channels have been cleaned up. Status, limits and test results are documented in the [delegation strategy](docs/DELEGATION.md).

| Phase | Deliverables | Evidence for completion |
| --- | --- | --- |
| v0.0.6 · Phase 2 — Cloud providers | Qualify Qoder and OpenRouter for production: available models, credits, quotas and costs per route; configurable provider priorities; configurable ordering including cloud-first; cloud orders only with a permitted data class, operator approval and sufficient budget. **Delivered in v0.0.6:** OpenRouter live qualification and activation with a fixed model pin (`deepseek/deepseek-v4.1-flash-1214`/DeepInfra), plus cloud blocking without approval. **Not delivered in v0.0.6:** Qoder activation and actual A/B credit savings; both remain separate tasks requiring explicit approval. | OpenRouter tested against the same capability contract (finish reasons, limits, reasoning, usage, transport interruptions); Qoder remains off until separate live qualification. Activation per route through configuration with explicit operator approval. No unsolicited cloud fallback: dynamic selection considers a cloud route only if it is approved (`ENABLED=true` and `POOL=true`), is a pool member, and the order is marked `cloud_allowed=true` with explicit `data_class`; selection remains cloud-free without consent, and cloud routes not approved for the pool remain pinned. **Ordering (deployed `919caec`):** local, OpenRouter and Qoder routes form a shared candidate list sorted by ascending `PRIORITY`, ascending `COST_RANK`, descending quality and name; without explicit priority, defaults are local 10, OpenRouter 20, Qoder 30; any explicit priority overrides them (cloud-first is configuration only). Higher cloud priority never bypasses `cloud_allowed=false`, missing data class, budget/quota, capability filters, route blocks or `operator_release`. After confirmed or uncertain dispatch there is no second attempt, replacement inference or switching. Qoder remains off. Cost limits and quotas demonstrably effective. |
| v0.0.6 · Phase 3 — Management API | Administration through the existing authenticated CK MCP plugin: status and availability, provider and model overview, enable/disable providers, routing priorities, default budgets, timeouts and reasoning profiles, cloud cost limits and quotas, order overview and error diagnosis, usage and consumption statistics | **Implemented on December 14, 2026, overall offline qualification completed on December 15, 2026.** Seven tools (`worker_status`, `worker_providers_list`, `worker_provider_update`, `worker_config_get`, `worker_config_update`, `worker_usage_get`, `worker_history`) through the existing MCP path; read and write authorized separately (`worker:admin:read` / `worker:admin:write`), no implicit read access, write does not imply read. Every change is auditable (ledger event with client, before/after, approval text; CK-side log per write operation). No secrets in responses. No additional public endpoints. Dynamic allowlist takes effect without restart; all other fields are rejected with `RESTART_REQUIRED_FIELD`, unknown ones with `INVALID_FIELD`. Cost limit increases, cloud activation and cloud pool admission require `operator_release`; persistence in `WORKER_CONFIG_FILE` precedes runtime switching, and on restart the file takes precedence. Loaded model, runtime family and queried context window of local endpoints appear in status without approval. Suitability assessment for an order route (`worker_status` with `order`) mirrors dynamic selection (differential test), sends nothing. CK MCP gateway with two separately provisioned tokens, redaction, one attempt without retry; 22 Go packages / 374 tests and the race suite passed, CK suite 645 tests passed; SIGKILL restart with held reservation and resource measurements in the report. [Phase 3 report](docs/reviews/V0_0_6_PHASE3_REPORT.md) |
| v0.0.6 · Phase 4 — Integration and overall qualification | Active delegation strategy exclusively for the two active master clients Codex and ChatGPT: binding instructions only in their personal settings; no client integration for DeepSeek Harness, Qoder, Antigravity or OpenClaw; no dynamic AGENTS.md rules, MCP server instructions or plugin skills; MCP tool descriptions contain only factual usage guidance, security rules and result validation guidance; measure usage in ordinary development work: token consumption, provider costs, success rate, runtimes, delegation frequency; actual Codex credit savings from comparable tasks with and without Worker | **Originally implemented on December 15, 2026, qualified offline; on December 15, 2026 restricted to the manual personal settings of ChatGPT and Codex and removed from the other channels (local, not production).** Tool descriptions for `worker_execute` and `worker_status` contain only factual usage guidance, security rules, parameters and result validation guidance; MCP server instructions and the Worker delegation skills for Codex and Qoder, including their canonical file, were removed; delegation sections in global and project `AGENTS.md` removed, other rules preserved. Read-only verification on December 15, 2026: no remaining delegation mandate in Worker or CK repositories, global agent rules or installed skills. Live acceptance after deployment; actual savings not yet proven (A–E qualitative only). Measurement: JSONL recording format and `tools/ab` evaluator (delegation and acceptance rates, errors, actual Codex credit savings separated from master tokens and only across pairs with known master credits, otherwise explicitly unknown, with economic validity reported separately); Worker comparison values from ledger through `worker_usage_get`/`worker_history`. A/B pilot requires separate operator approval. [Delegation strategy](docs/DELEGATION.md), [A/B plan](docs/benchmarks/AB.md), [ChatGPT/Codex acceptance plan](docs/reviews/V0_0_6_PHASE4_ACCEPTANCE_PLAN.md) |

**December 16, 2026 · v0.0.6 deployed and minimum acceptance completed.**
Worker `919caec` (commit) runs on the NAS as image `sha256:4327f31e…`
(container `c865f71a…`), CK `d455e6d` as image `sha256:b36e313a…` (container
`60e03cc9…`), both healthy and without restarts. Active: Qwen/Basalt (10),
GLM/Project Maya (10), OpenRouter/DeepInfra (20, fixed pin
`deepseek/deepseek-v4.1-flash-1214`, key limit USD 20 with daily reset);
Qoder disabled; admin/precheck disabled. ChatGPT delegation, local
Qwen → GLM switching without restart, OpenRouter fallback (`cloud_allowed=true`,
`data_class=synthetic`, 1 attempt, USD 0.000014308) and blocking with
`cloud_allowed=false` were tested in production. **Known limitations:**
local responses formally `OUTPUT_UNCONFIRMED` (content correct), Codex acceptance
pending due to exhausted credits, fixed OpenRouter model pin, Qoder/admin off,
no proven Codex credit savings, time-limited CK HIGH risk acceptance and token
rotation before January 12, 2027. Evidence in private operator storage;
summary in [DEPLOYMENT.md](DEPLOYMENT.md), [HANDOFF.md](HANDOFF.md) and
[CHANGELOG.md](CHANGELOG.md).

**December 16, 2026 · Historical final candidate state before production deployment; configurable provider ordering implemented.**
The final candidate Worker `919caec` (image `sha256:e39c0aac…`, payload
`2ae11011…`, config digest `f08c7960…`) replaces the previous candidate
`ec4abac`/`ba361dbb…`; CK remains unchanged at `d455e6d`/`834087b4…`, and the
Worker Dockerfile remains `05ea2026…`. The hard local-before-cloud tier has
been removed: local, OpenRouter and Qoder routes form one candidate list
sorted by ascending `PRIORITY`, ascending `COST_RANK`, descending quality and name;
default priorities local 10, OpenRouter 20, Qoder 30, freely overridden by
any explicit `WORKER_ROUTE_<NAME>_PRIORITY` (cloud-first, e.g. OpenRouter 5/10
before local 30). Cloud gates (`ENABLED=true` + `POOL=true`, `cloud_allowed=true`,
explicit `data_class`), budget/quota, capability filters, route blocks and
`operator_release` remain unchanged; no replacement inference or retry after
confirmed or uncertain dispatch, no duplicate booking. Individual routes, all
routes and arbitrary ordering can be controlled through the existing admin API
without restart; persistent across restarts with `WORKER_CONFIG_FILE`; with all
routes off, `worker_execute` ends with `NO_ELIGIBLE_MODEL` without dispatch while
MCP/status/admin remain functional. Qoder stays off in the first deployment;
pre-existing W-P2-8 (Qoder probe `unavailable`) is a documented runtime
limitation and not part of this patch. Administrative activation (ChatGPT
admin read/write, Codex execution/precheck only) is **prepared, not executed**;
admin write remains off, the configuration path and OAuth admin grant capability
are open. v0.0.5 remains in production; deployment, operator approvals,
model status `available`, security decision on the 48 unpatched CK HIGH
findings and actual acceptance are pending. **Reduced delivery scope:**
Qoder/OpenRouter live qualification and actual Codex credit savings are not
delivered and remain separate tasks. [Final review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md).

**December 15, 2026 · Final remediation in the working branch (not in production).** Work package A
(W-P1-1..W-P1-3) implemented and qualified with `5de33b0`
([report](docs/reviews/V0_0_6_FINALE_REMEDIATION_REPORT.md)); work package B
(W-P1-4..W-P1-6) qualified locally with `662f372`, `6d18c53` and `3e2c696`
([report](docs/reviews/V0_0_6_AP_B_REPORT.md)); work package C (W-P1-7, W-P1-8)
qualified locally and independently cross-checked with `06dfd65`
([report](docs/reviews/V0_0_6_AP_C_REPORT.md)). All known Worker-side P1
findings W-P1-1..W-P1-8 are thus closed. The overall v0.0.6 release
remains NO-GO: CK/NAS/deployment items outside this package, missing real Codex
credit measurement, P2 residual findings and pending `-race` evidence for the
final state; v0.0.6 is still not in production, strict feature freeze applies.
Work package D (CK-side authorization and gateway contracts: P0-2, P0-4, F8)
qualified locally and independently cross-checked with CK `1a06517`,
`b5ef943` and `3e84be1` (implementation) and `deb59f5` (CK documentation)
([report](docs/reviews/V0_0_6_AP_D_REPORT.md)); **GO for work package D**.
Work package E (NAS, release and deployment prerequisites) qualified locally
with Worker `ec4abac…`, CK `d455e6d…`, update bundle `19d2c4e3…` and final
images `ba361dbb…`/`834087b4…` ([report](docs/reviews/V0_0_6_AP_E_REPORT.md));
**GO for work package E**, but **no production approval**: v0.0.5 remains
active, NAS update and operator approvals are pending, the 48 unpatched CK
HIGH findings are presented for the operator's decision. Work package F
has not been started.

<a id="delegationsstrategie-stand-15122026"></a>

### Delegation strategy (as of December 15, 2026)

- **Project goal:** Worker MCP primarily aims at measurable reduction of
  Codex credit consumption while maintaining development quality. ChatGPT
  remains an additional use case.
- **Active master clients:** Codex and ChatGPT are the only active master
  clients. Binding delegation instructions are already configured in their
  personal settings.
- **Channels:** No additional delegation mandates in AGENTS.md, skills,
  MCP server instructions or tool descriptions. Factual tool descriptions,
  security rules and result validation guidance remain.
- **No client integration:** DeepSeek Harness, Qoder, Antigravity and OpenClaw
  do not need Worker client integration. Qoder and OpenRouter remain intended
  as optional worker providers, not master clients.
- **OAuth and scope:** The OAuth extension in the separate feature branch
  remains deferred. v0.0.6 is subject to a strict feature freeze.
- Separation of responsibilities, safe parameters and cloud rules remain as
  factual security and operational rules. No change to routing, provider
  integration, ledger, management API or security architecture.
- Practical ChatGPT tests A–E with production v0.0.5 remain the first
  qualitative acceptance evidence: A (voluntary) and B (preferred)
  triggered no call, C–E (mandatory or conditionally mandatory delegation,
  finally as a persistent ChatGPT custom instruction without mentioning
  Worker) succeeded. They demonstrate only qualitative acceptance of the
  delegation strategy; actual savings are not yet proven. Details in
  the [delegation strategy](docs/DELEGATION.md#qualitativer-akzeptanznachweis).
- The measurement plan and A/B evaluator remain unchanged; the pilot requires
  separate operator approval.

<a id="erfolgskriterien-v006-angestrebte-noch-zu-qualifizierende-zielwerte"></a>

### v0.0.6 success criteria (target values still to be qualified)

| Criterion | Target | Measurement |
| --- | --- | --- |
| Delegation of suitable subtasks | ≥ 80% | Count delegable tasks against actual delegations during the measurement period |
| Technically acceptable Worker results | ≥ 90%; no relevant degradation in result quality | Master assessment per result, documented in the measurement plan |
| Actual Codex credit savings | At least 20%, target 35%, stretch target 50% | Comparable tasks with and without Worker; do not infer savings from Worker token counts alone |
| Additional manual effort | As little as possible | Master review and correction effort per task |
| Unauthorized cloud orders | 0 | Ledger analysis: cloud calls without authorization/data class/budget |
| Duplicate inference bookings | 0 | Ledger analysis per order ID |
| Artificial delegations / unnecessary master token consumption | 0 measurable | Master token consumption with Worker no higher than without Worker for trivial tasks |

**Scope clarification (December 16, 2026):** These targets are intended
measurements still to be qualified and **not a delivery promise for v0.0.6**.
The v0.0.6 delivery includes routing/pool, capability contract, management API,
delegation strategy, remediation and configurable provider ordering;
**not delivered** are actual Qoder/OpenRouter qualification, actual Codex
credit savings (A/B pilot), administrative activation and Qoder/OpenRouter/cloud
live operation. These items remain separate tasks requiring explicit
approval; the operator confirms the reduced delivery scope.

<a id="deployment-und-infrastruktur"></a>

### Deployment and infrastructure

- The newly installed central passwordless NAS management is mandatory:
  no new project-specific SSH/sudo procedures; shared management CLI;
  observe existing NAS deployment rules and AGENTS.md.
- The future v0.0.6 deployment will be the first regular practical test of the
  new NAS management. No artificial production container switches for testing;
  qualification runs offline and in the local test container.

**December 15, 2026 · Phase 3 of v0.0.6 completed in the working branch and qualified offline.**
Management API complete: seven tools with correct names, CK MCP gateway with
separate admin tokens, scope separation without implicit read access, auditable
changes behind `operator_release`, persistence before switching with “file
wins” on restart, suitability and selection consistency, handshake-preserving
reuse of Qoder clients, ledger v3 without data loss. Windows suite 22 packages /
374 tests passed; race suite in the Linux Docker test container passed; CK suite
645 tests passed. Isolated Docker verification of the actual binary: 4,363
orders without errors, idle RSS 14.9 MB, peak under load 28.1 MB;
SIGKILL during active orders results in a held reservation after restart
without duplicate booking. Not executed: live cloud qualification,
deployment, NAS changes, commits. [Phase 3 report](docs/reviews/V0_0_6_PHASE3_REPORT.md).

**December 14, 2026 · Phase 2 of v0.0.6 completed in the working branch.** Active
cloud delegation: the pool always selects local routes first, approved
cloud routes (Qoder, OpenRouter) only with `cloud_allowed` and without a
local alternative; selection once before dispatch, no fallback afterwards.
*(Historical state of December 14, 2026; superseded by configurable provider
ordering in final candidate `919caec` — see the December 16, 2026 entry above.)*
Order-specific reasoning checked throughout, capability contract with context
and output limits fully demonstrated, OpenRouter confirms the subprovider,
Qoder reserves credits without inventing a quota interface. Eleven acceptance
scenarios through the actual execute service. Windows suite 21 packages /
356 tests passed; race suite in Linux Docker test container passed. No live
qualification of cloud routes; minimum live tests prepared, not executed.
Not deployed to production. [Phase 2 report](docs/reviews/V0_0_6_PHASE2_REPORT.md).

**December 14, 2026 · Phase 1 of v0.0.6 completed in the working branch.** Capability
contract, ambiguous `stop` (empty → truncation, usable → `complete` with explicit
uncertainty), model allowlists with model-specific context limit, deterministic
route pool with background probes, fail-fast, pool blocks and engine-switch
handling. Windows suite 20 packages / 338 tests passed; race suite in local
Linux Docker test container passed, during which a real data race in pool
selection was found and fixed. Not deployed to production.
[Phase 1 report](docs/reviews/V0_0_6_PHASE1_REPORT.md).

**December 13, 2026 · v0.0.5 delivered and deployed.** Result contract, negotiated
budgets and order-specific reasoning run on the DS423+; Worker source `07063f3`,
CK source `55fccc7`, run `v005-20261213-184006-c3`. Both containers `healthy`
after switching, backups, restore checks and ChatGPT/Codex acceptance successful
according to the operator. Local default remains 8,192 with 16,384 as maximum;
**managed clients receive a conservative explicit limit of 2,000 tokens and
30 seconds.** The documented residual risk remains Basalt's ambiguous `stop`
and moves into v0.0.6 with the provider capability contract. Evidence, launcher
and rollback: [Deployment](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

**Next infrastructure priority:** passwordless NAS management without manual
PowerShell interaction — read status, health and desired/actual release, apply
approved operations, with separate roles and signed individual approval per
write operation. Concept and security review are in the CK MCP repository
(`docs/nas-deployment-management.md`); installation and production operation
require separate approval, DSM compatibility has not yet been tested on the
target device.

**December 13, 2026 · v0.0.4 successfully integrated and functionally qualified.**
The first production delegation from ChatGPT through CK MCP to Worker MCP and
Basalt succeeded. The ledger confirms exactly one local attempt for the first
ChatGPT order with `Qwen3.8-Flash-Next NVIDIA-NVFP4`, 216 input and 2,000 output
tokens, 14,309 ms and USD 0 without cloud fallback. All 14 Java 17 test cases
passed according to the operator. The reasoning ended at the output limit.
The root inventory recheck remains open. **Rotate both Worker client tokens
before January 12, 2027.** [Maintenance procedure](DEPLOYMENT.md#betrieb-nach-abschluss-von-v004).
[Operational evidence](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt).
Local inference requires the Basalt PC to be reachable. Maya and direct OAuth
in Worker remain separate projects.

**v0.0.3 status** — Local LLM integration implemented and qualified: one
static OpenAI-compatible endpoint per instance through `/v1/models` and
`/v1/chat/completions`, model identity confirmed from response, no credit or
USD booking, no retry and no fallback. A synthetic delegation ran natively
on Windows against Basalt. Not part of this stage: multiple endpoints per
instance, routing, fallback, model switching and GPU control. See the
[implementation report](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md).

**v0.0.2 status** — Credits, Qoder adapter and isolated adapter container
with Unix domain socket implemented and qualified offline; the Qoder route
remains disabled by default and was not changed in v0.0.3. Not part of this
stage: `worker_list`, catalog discovery, qualification binding and fallback.
The adapter was tested against the mock runtime, not the actual runtime.
See the [isolation report](docs/reviews/V0_0_2_ISOLATION_REPORT.md).

Without direct quota measurement, economic evidence remains open. Report
token results separately. Previous ChatGPT A–E tests only demonstrate
qualitative acceptance of the delegation strategy; actual Codex credit savings
are not yet proven. If client compatibility is missing, explicitly report the
scope that remains open.

<a id="verbindliche-lan--und-wan-anforderungen"></a>

## Mandatory LAN and WAN requirements

In the production version, Worker MCP must be reachable over HTTPS both
in the local network and externally, like the existing CK MCP. This is
mandatory, not an optional extension.

- Standalone container running 24/7, own persistent database, own
  authentication and secrets, own conflict-free MCP URL.
- LAN access through the local NAS IP, external access exclusively via HTTPS
  and the existing port 443, mediated by the Synology reverse proxy with the
  existing DDNS and TLS certificate approach.
- No direct WAN exposure of internal Worker MCP ports, compatibility with
  existing NAT loopback, no dependency on the Windows PC being switched on,
  no disruption of the existing CK MCP.
- Authentication in LAN as well, because model calls can incur costs. For
  active master clients Codex and ChatGPT, in the long term use the same compatible
  OAuth or bearer approach as existing CK MCP, tested with Codex and ChatGPT.
  The OAuth extension in the separate feature branch remains deferred;
  DeepSeek Harness, Qoder, Antigravity and OpenClaw do not require Worker client integration.
- Before implementation, analyze the actual CK MCP network, authentication and
  reverse proxy configuration; adopt proven conventions where appropriate
  for Worker MCP. Rule out conflicts involving OAuth endpoints, resource URLs,
  token audiences and reverse proxy rules.
- Decision following the CK MCP analysis of December 13, 2026, revised the same
  day: no separate origin address and no second reverse proxy rule for Worker MCP.
  A separate address was considered because CK's rule occupies the entire base
  address; it was not approved. Worker has no public address and is reachable
  only on `ck-worker-internal` and at `127.0.0.1:18082` on the NAS.
  Authentication is handled in the application using separate bearer tokens,
  including in the LAN.
- Second decision on the same day (variant B): clients without header access
  — ChatGPT — reach Worker through CK MCP. CK MCP becomes an internal
  MCP client of Worker via the dedicated `ck-worker-internal` network,
  with its own Worker client identity and sole scope `worker:execute`.
  Worker remains a separate project with its own database, secrets, budget
  and providers; no new public address, second reverse proxy rule or second
  port. Accounting is under this one Worker client, not per OAuth user —
  accepted for personal operation. OAuth in Worker itself therefore remains
  a later stage; the extension in the separate feature branch is deferred.
  Evidence: [Deployment](DEPLOYMENT.md), section “Shared access through CK MCP”
  (original heading: “Gemeinsamer Zugang über CK MCP”).

Requirements, preparation, initial installation and acceptance criteria are
in [Deployment](DEPLOYMENT.md); security rules in [Security](SECURITY.md).
As of December 13, 2026: initial installation has been worked through apart
from approvals; no network, router or NAS change has occurred.

<a id="stand-v001"></a>

## v0.0.1 status

| Criterion | Status |
| --- | --- |
| Only `worker_execute`, one serial attempt | Met |
| Short-lived client bearer with scope and expiry | Met |
| Ten successful stub orders | Met |
| Missing permission, cloud prohibition, duplicate and insufficient budget generate zero additional calls | Met |
| Restart preserves bookings | Met |
| Crash test with recovery | Met |
| Shutdown test with an active order | Met |
| Restore to a new volume | Met locally, NAS pending |
| Migration test | Pending, only schema 1 exists |
| TLS | Pending, proxy termination untested |
| Independent follow-up review of remediation | Met, all HIGH and MEDIUM findings closed |
| Documented procedure for first delegation is executable | Met, N-1 fixed and tested with isolated test volume |
| Accepted test draft from Codex | Pending; the first real call has been [performed](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md), but used the MCP test client rather than Codex |

v0.0.1 has not received economic acceptance. Without direct quota measurement,
the benefit remains open.

Later, as needed, reassess local OpenAI-compatible inference on RTX 5090,
Mac Studio or DGX, automatic qualification and data-driven routing. A custom
agent runtime, remote files, GPU control, worktrees at runtime, session
migration, distributed inference, OpenCode, gateway, dashboard, Redis,
Kafka and Kubernetes remain outside the MVP.
