# Changelog

All notable changes to Worker MCP, most recent first. The “service state”
column describes the state on the DS423+, not the working branch. Detailed
evidence is in the linked reports; figures are listed only where measured.

## v0.0.6 — deployed to production and MVP acceptance completed (December 16, 2026)

**Production state.** Worker MCP `919caec` was built from the commit (NAS image
`sha256:4327f31eb2afc008c2956a74b4dde701461ea25c6bdf157186e4bc49934f8d49`,
container `c865f71a…`, healthy, 0 restarts); CK MCP `d455e6d` runs as
NAS image `sha256:b36e313a…` (container `60e03cc9…`, healthy, OAuth
`[401,200,200]`). NAS management was updated with `b08c5579…` (commit
`d5ada50`); `integrity/qualified=true`, `pending=null`. OpenClaw remained
unchanged.

**Providers and operations.** Active providers are `qwen` (Basalt, priority 10)
and `glm` (Project Maya, priority 10), as well as `openrouter` (priority 20,
fixed pin `deepseek/deepseek-v4.1-flash-1214` via `deepinfra`, ZDR). Qoder is
disabled. Budgets: USD 0.05 per request, USD 10 per month; OpenRouter key limit
USD 20 with a daily reset. Admin/precheck activation remains off.

**Minimum acceptance.** ChatGPT → CK → Worker: Qwen returned `QWEN_OK`, GLM
`GLM_OK` (one attempt each, USD 0); the Qwen → GLM switch occurred without a
Worker/CK restart. OpenRouter returned `CLOUD_OK` (`status=ok`, `complete`,
DeepInfra, 1 attempt, `cost_usd=0.000014308`, identical OpenRouter usage delta).
An order with `cloud_allowed=false` and no local models was rejected in a
controlled manner with `NO_ELIGIBLE_MODEL`/`not_sent`/0 attempts. No duplicate
billing or replacement inference; ledger `completed 18`, `failed 9`,
`attempts booked 24 / released 3`, `reservations booked 2` (monthly and
per-request windows for the single cloud order). Codex acceptance is pending
due to exhausted credits.

**Known limitations.** Local responses are formally `OUTPUT_UNCONFIRMED` due to
conservative `stop` semantics (content correct); OpenRouter's model pin is fixed;
Qoder and administrative ChatGPT control remain disabled; actual Codex credit
savings have not been proven; time-limited CK security risk acceptance
(47 HIGH/0 CRITICAL/0 secrets in the NAS image, no new HIGH compared with the
local reference) and token rotation before January 12, 2027 remain documented
operational items.
[DEPLOYMENT.md](DEPLOYMENT.md) · [HANDOFF.md](HANDOFF.md) · [ROADMAP.md](ROADMAP.md)

## v0.0.6 final candidate — configurable provider ordering and runtime control (historical working branch state before deployment, December 16, 2026)

Historical intermediate state; the deployed and accepted state is described
in the section above. [Final review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md);
[Admin activation](docs/reviews/V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md);
[Provider ordering qualification](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md);
[Completion report](docs/reviews/V0_0_6_FINAL_COMPLETION_REPORT.md).
Final candidate Worker `919caec` (image `sha256:e39c0aac…`, config digest
`sha256:f08c7960…`, payload `2ae11011…`/98 files, Dockerfile `05ea2026…`
unchanged, labels `revision=919caec…`, `version=git-919caec2b692`,
`worker-mcp.ledger-downgrade=3-to-2`); CK unchanged at
`d455e6d`/`834087b4…`. Previous Worker candidate `ec4abac`/`ba361dbb…`
has been superseded.

**Configurable provider ordering.** The hard local-before-cloud tier in
`SelectOrder`/`Suitability` has been removed; local, OpenRouter and Qoder routes
form one candidate list sorted by ascending `PRIORITY`, ascending
`COST_RANK`, descending quality and name. Without explicit
`WORKER_ROUTE_<NAME>_PRIORITY`, the loader uses default priorities
local 10, OpenRouter 20, Qoder 30; any explicit priority freely overrides
them, and cloud-first is configuration only. Cloud gates (`ENABLED=true` +
`POOL=true`, `cloud_allowed=true`, explicit `data_class`), budget/quota,
capability filters, route blocks and `operator_release` remain unchanged;
higher priority never bypasses `cloud_allowed=false`. Exactly one selection
per order before dispatch; no replacement inference, retry or duplicate booking
after confirmed or uncertain dispatch. `Suitability`, precheck and execute
use the same candidate set and ordering.

**Runtime control.** The existing admin API (no new tools) allows individual
routes to be disabled/reactivated, all routes disabled, reactivation from
the all-disabled state, and arbitrary ordering including cloud-first;
dynamic fields take effect without restart. With a configured writable
`WORKER_CONFIG_FILE`, changes persist across restarts (`persisted:true`),
otherwise `persisted:false`. With all routes disabled, MCP/status/admin remain
functional; `worker_execute` ends before dispatch with `NO_ELIGIBLE_MODEL`.
Qoder remains off in the first deployment; pre-existing W-P2-8 (Qoder probe
`unavailable` in the real process) is a documented runtime limitation,
not part of this patch.

**Tests and scan.** `go test ./...`: 23 packages OK, 2 without tests, 0 errors.
New pool/config/execute scenarios (defaults 10/20/30, OpenRouter → local →
Qoder, Qoder → OpenRouter → local, cloud-first, cloud gate without
`cloud_allowed`, all routes off, precheck/execute consistency, no fallback or
duplicate booking) passed. Linux race suite (full canonical export
`919caec`, Docker `golang:1.27.5`, `--network none`): 23 packages OK, with 2
without tests; 526 top-level + 470 subtest checks passed, 0 failures,
**0 race warnings** (47.36 s). Unfiltered Trivy scan of new image `e39c0aac…`:
**0 vulnerabilities / 0 secrets**; CycloneDX SBOM 38 components;
Worker Docker smoke 10/10. Docker downgrade test passed with the new image
(schema 3 → 2, backup/integrity, v0.0.5 reads schema 2, `held` exit 1 without
backup/change); ledger/downgrade code unchanged, 17/17 proofs remain valid.
Runtime qualification through the actual Worker process and existing admin API:
[Provider ordering qualification](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md)
— GREEN against `919caec` **23/23 checks passed** (exit 0, 8.6 s), RED against
`136a9c9` **14/23 with 9 expected red checks**; loopback stubs, two actual
restarts, no paid calls.

**Administration and scope.** Administrative activation (ChatGPT admin
read/write, Codex execution/precheck only) is **prepared, not executed**;
admin write stays off; configuration path for CK secret mounts/environment
and the ChatGPT connector's OAuth admin grant capability remain open.
No weakening of OAuth/security boundaries. **Reduced delivery scope:**
Qoder/OpenRouter live qualification and actual Codex credit savings are
not delivered; v0.0.5 remains in production, deployment and real acceptance
are pending.

**Documentation corrections (Final Review §3.2).** Consolidated in
[DEPLOYMENT.md](DEPLOYMENT.md) as the authoritative source: H_w/H_prom_w is a
schema 2 backup; a missing downgrade label skips conversion (only a different
label value causes an abort); backup checks only `sent`/`reserved` (separate
read-only ledger check mandatory); Stage 0 acceptance via exit 0 + `nas status`;
precheck in first deployment `NOT_CONFIGURED`; container labels inherit from
predecessor; stale evidence (`555b4192…`, 62-character hash, obsolete snapshot).
AP E/AP D reports contain clearly marked addenda; historical reports remain
preserved.

## v0.0.6 final remediation — Work package E (working branch, December 16, 2026)

Not deployed to production; [AP E report](docs/reviews/V0_0_6_AP_E_REPORT.md).
Actual production state was recorded exclusively through read-only central NAS
management (Worker `07063f3`/`5b412765…`, current CK `b5701f14…` with
unsuitable predecessor `f03c96e5…`, model status `unavailable`,
backup `3bd2ef92…`). Recipes are separated into current and archived v0.0.5
bindings; CK carries revision labels; `status` reports installed artifact
hashes; `build`/`deploy`/`promote`/`rollback` refuse outdated management.
The one-time NAS management update `19d2c4e3…` (previous installation
`492195ea…`) is prepared with backup, integrity baseline and automatic rollback,
but **not executed**. Final images were built from canonical LF Git exports:
Worker `ec4abac` = `ba361dbb…`, CK `d455e6d` = `834087b4…`; CK 16/16
application files byte-identical. Unfiltered scans: Worker 0 HIGH/CRITICAL/secrets;
CK **48 HIGH** (47 from Phase 5c + CVE-2026-91094 in `dpkg`), 0 CRITICAL,
0 secrets, 0 fixes. 81 NAS tests, 695 CK tests (3 platform skips), Worker Go
suite and Linux race suite, Docker smoke tests 26/26 and 10/10, gateway E2E
150/150, 17/17 ledger proofs and 3/3 rollback simulations passed. **GO for
work package E; no production approval**: v0.0.5 remains in production; NAS
update, operator approvals, model status `available`, risk decision for the
48 unpatched HIGH findings and another scan of the actual NAS-built images
are pending. No push, deployment, NAS write operation or paid calls;
work package F not started.

## v0.0.6 final remediation — Work packages A, B and C (working branch, December 15, 2026)

Not deployed to production; [AP A report](docs/reviews/V0_0_6_FINALE_REMEDIATION_REPORT.md),
[AP B report](docs/reviews/V0_0_6_AP_B_REPORT.md),
[AP C report](docs/reviews/V0_0_6_AP_C_REPORT.md),
[P2 triage](docs/reviews/V0_0_6_FINALE_P2_TRIAGE.md). Strict feature freeze;
all known Worker-side P1 findings W-P1-1..W-P1-8 are closed; the overall
v0.0.6 release remains NO-GO.

**Work package A — Audit, revisions, external configuration (W-P1-1..W-P1-3).**
Configuration changes run as a durable attempt with a unique `attempt_id`,
intent recorded before the first state change and completion after file and
runtime updates; startup reconciliation resolves open attempts against the
file. The file revision is the concurrency baseline shared by the response,
audit, `ConfigGet` and status; failed attempts consume no revision. External
overrides are classified before adoption; unknown, restart-required and
secret keys are discarded and not persisted.

**Work package B — Profile quality, suitability, output limits (W-P1-4..W-P1-6).**
`WORKER_PROFILE_QUALITY` is explicitly rejected in route mode
(`INVALID_FIELD`) instead of being silently overridden; an inherited
single-provider override is counted and discarded at startup and cleaned
up by the next apply. Pinned and dynamic suitability use the same filter
for quality, effort, context, output limit, availability, route blocks and
cloud authorization; context checking queries the adapter for the same
serialized requirement it enforces before sending. After dispatch, the
specific order limit and route limit are checked against the reported
output token count; missing output usage leads to `result_status: unconfirmed`
with a draft rather than `complete`; contract violations never yield
`complete`. Valid reported tokens and costs are booked exactly once,
even for errors or unconfirmed results; negative values are discarded and
never booked negatively. No resend, replacement inference or duplicate booking.

**Work package C — Worker history and economic A/B evaluation
(W-P1-7, W-P1-8).** `worker_history` no longer fails on `duration_ms IS NULL`
for open (`reserved`/`sent`) attempts and attempts closed after `Recover`
(`released`/`held`); unknown duration is explicitly serialized as `null`,
a measured duration of `0` remains `0`. Nullable fields were audited,
filtering (including `status=in_progress`) and limit-based pagination work
with open bookings, the result access restriction and `request_id`/`client`
contract are enforced in the ledger; no schema or accounting data change.
The A/B evaluator reports economically valid savings per metric (master
tokens and Codex credits separately) only for complete comparable pairs,
known master values, pairwise accepted results, passed quality gate without
degradation, pairwise meaningful delegation, positive net savings and
explicit clean integrity evidence (no unauthorized cloud calls or duplicate
bookings). Arithmetic, comparability, quality, integrity and economic
validity are reported separately; negative values remain visible; credits
are never derived from tokens or Worker values. Implementation `06dfd65`;
qualification, independent cross-checks and residual limitations in the
[AP C report](docs/reviews/V0_0_6_AP_C_REPORT.md). **GO for work package C**;
**overall v0.0.6 release still NO-GO** (CK/NAS/deployment items, missing
real credit measurement, P2 residual findings, pending `-race` evidence for
the final state). No push, deployment, NAS work or paid calls; work package D
not started.

**Work package D — CK authorization and gateway contracts (P0-2, P0-4, F8).**
CK implementation `1a06517`, follow-up fixes `b5ef943` (admin authorization
before write gate) and `3e84be1` (timeout-unwind classification, execute
resend warning), CK documentation `deb59f5`;
[AP D report](docs/reviews/V0_0_6_AP_D_REPORT.md).
`worker_execute` no longer fills `data_class` with a gateway default;
an omitted class remains implicit and is not reported as explicit to Worker
MCP, explicit cloud consent and data class are forwarded unchanged,
previous replay identity is retained. Administrative Worker tools require
dedicated, unadvertised OAuth scopes `mcp:admin:read`/`mcp:admin:write`,
issued only with `mcp:read`; regular `mcp:read`/`mcp:write` grants confer
no admin permissions, ordinary master clients see only `worker_execute`
and `worker_status` (precheck). Admin read/write are separated by scope, token
and allowlist; admin write remains disabled by default and requires
`WORKER_MCP_ALLOW_ADMIN_WRITE=true`. Identity comes exclusively from
verified claims; grants for the same `(sub, client_id)` are assessed according
to their actual scope boundary (residual limitation documented). P0-4(2) was
already fixed on the baseline and hardened for the timeout-unwind edge case.
Gateway contracts for the nine tool names were checked against Worker
`46d19aa`; nullable `duration_ms`, `status=in_progress`, error classification
and timeouts match. CK suite 685 tests passed (3 platform skips), Docker
smoke 26/26, E2E with actual sockets 150/150 checks; independent
cross-checks: **GO**. **GO for work package D**; **overall v0.0.6 release
remains NO-GO** (CK/NAS/deployment items, actual cloud/Qoder runtime, real
Codex credit measurement, P2 residual findings). No push, deployment, NAS
work or paid calls; work package E not started.

## v0.0.6 Phase 1 — Pool and capability contract (working branch, December 14, 2026)

Not deployed to production; [Phase 1 report](docs/reviews/V0_0_6_PHASE1_REPORT.md).

**Generic provider capability contract.** Adapters can declare confirmed
finish reasons with semantics (unambiguous or ambiguous), context and
output limits, reasoning levels and usage fields; unconfirmed capabilities
are explicitly named as unknown. An ambiguous `stop` (Basalt finding) makes
an empty response classify as truncation rather than an empty result;
non-empty responses remain usable (`status: ok`, v0.0.5-compatible) but
carry explicit uncertainty that interruption cannot be ruled out. Routes
without a contract retain the v0.0.5 behavior. The local adapter treats
`stop` as ambiguous by default.

**Dynamic routing across multiple endpoints.** New route mode through
`WORKER_ROUTES`: multiple local endpoints with individual profiles, priorities,
cost ranks and quality levels; selection is a deterministic function of
the order and pool snapshot (100 repetitions in the test). Model allowlists
support changing engines at the same endpoint, particularly Basalt and
Maya; the probe selects the loaded permitted model, inference checks the
response against the allowlist. In allowlist mode, the smaller of the configured
context and catalog-reported context is binding. Background probes and
fail-fast detect powered-off computers and stopped engines; stale
“available” states do not block selection, the order's preflight aborts
before sending. Ledger route blocks are respected by the pool and released
again after clearance. Cloud routes (OpenRouter, Qoder) are recognized in
route mode but cannot be activated and are never in the dynamic pool.
The v0.0.5 single provider remains as one pinned, unchanged route. Race
qualification ran in the local Linux Docker test container (`-race`, all 20
packages passed) and found a real data race in pool selection, which was fixed.

## v0.0.5 — December 13, 2026

Service state after cutover: source `07063f3`, image
`sha256:5b4127650ffa…`, production run `v005-20261213-184006-c3`. CK MCP
simultaneously on source `55fccc7`, image `sha256:f03c96e5d00b…`.
[Cutover and rollback](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

**Phase 1 — Result contract.** `status: ok` requires a complete result with
confirmed completion; `format: json` additionally requires valid syntax.
Unusable model results appear in machine-readable form as `truncated`,
`invalid` or `unconfirmed`, without partial text and with `status: error`.
`provider_dispatch` distinguishes `not_sent`, `possibly_sent`, `sent` and
`unknown`. Reported usage remains booked, and the same order ID triggers
no second attempt for a booked result.
[Result contract](README.md#ergebnisvertrag-ab-v005-phase-1) · commit `d031b67`

**Phase 2 — Budgets and reasoning.** Local default is 8,192 total output
tokens, maximum 16,384, both configurable; smaller budgets remain explicitly
selectable. Reasoning effort can be set per order. CK adopts valid Worker
defaults from discovery, negotiates smaller limits and forwards explicitly
set values unchanged or rejects them before sending. Without a valid schema
default, 2,000 tokens and 60,000 ms remain the fallback within the known upper
limits. The ledger fingerprint includes resolved values; changed values
under the same ID yield `DUPLICATE_REQUEST_MISMATCH` without second inference.
Commits `dcc5609`, `07063f3`

**Accounting on the local route.** No provider measurement or USD cost
reservation when zero is declared. Token, context, time, size and rate
limits remain effective; cloud and credit limits are unchanged.

**Qualification.** Overall review reported no critical findings. Regression:
665 Go tests and subtests in 19 packages, 534 CK tests, `go vet` and CK schema
comparison passed; five Go and three CK checks skipped on this host due to
platform limitations. Isolated laboratory simulation with model stubs for
cutover and rollback, evidence for the 210/240/270 s deadline chain,
duplicate protection across both services and `integrity_check=ok`.
[Overall review](docs/reviews/V0_0_5_RELEASE_REVIEW.md) ·
[Package and rollback plan](docs/runbooks/V0_0_5_PACKAGES.md) ·
[Phase 2 protocol](docs/benchmarks/V0_0_5_PHASE2.md)

**Deployment.** First production cutover through prepared packages with a
restore rehearsal, backed-up data volumes and retained predecessor images.
Both containers `healthy` after cutover. Rollback through recorded images
`worker-mcp:0.0.4` (`sha256:682279990e91…`) and
`mcp-server-mcp-server:12543c426842` (`sha256:e7c2b2f53316…`). Launchers,
evidence and rollback instructions are retained permanently outside the
repositories in the operator's private v0.0.5 deployment storage.

**Client profile.** Managed clients use a conservative explicit order
limit of 2,000 output tokens and 30 seconds; budgets are never omitted.
The larger Worker window remains a deliberate choice for extensive orders.

**Open after this stage.** Basalt's ambiguous finish reason `stop` and
the generic provider capability contract move into v0.0.6. Rotate both Worker
client tokens before January 12, 2027.

## v0.0.4 — December 13, 2026

First Synology deployment on the DS423+: separate container in continuous
operation, own persistent ledger database, own bearer tokens, binding
`127.0.0.1:18082`, no public address and no second reverse proxy rule.
Shared access through CK MCP (variant B): CK MCP becomes the internal MCP
client of Worker on network `ck-worker-internal`, with its own client identity
and sole scope `worker:execute`. First production delegation from ChatGPT
through CK MCP to Basalt: one attempt, 216 input and 2,000 output tokens,
14,309 ms, USD 0, no cloud fallback. Resource binding correction: DS423+
cannot set CPU quota or process limit (`646e819`).
[Initial installation](DEPLOYMENT.md#erstinstallation-auf-der-ds423-v004) ·
[Shared access](DEPLOYMENT.md#gemeinsamer-zugang-über-ck-mcp-v004) ·
[Operational evidence](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt)

## v0.0.3 — December 13, 2026

Local model integration through one static OpenAI-compatible endpoint per
instance (`/v1/models` and `/v1/chat/completions`), model identity confirmed
from response, without USD or credit accounting, retry, fallback or model
switching. SSRF protection restricted to the configured origin, metadata
range blocked. A synthetic delegation ran natively on Windows against
Basalt. Two engines running simultaneously require two instances.
[Implementation report](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md) ·
[Follow-up review](docs/reviews/V0_0_3_LOCAL_FOLLOWUP_REVIEW.md)

## v0.0.2 — December 13, 2026

Credits, Qoder adapter and isolated adapter container with Unix domain
socket as a separate container; offline qualification with 193 of 193
checks. The Qoder route remains disabled by default: egress evidence,
confirmation of the actual runtime and stage B are pending.
[Implementation](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md) ·
[Remediation](docs/reviews/V0_0_2_REMEDIATION_REPORT.md) ·
[Isolation](docs/reviews/V0_0_2_ISOLATION_REPORT.md)

## v0.0.1 — December 12, 2026

Core with exactly one tool `worker_execute`: Streamable HTTP at `/mcp`,
Host and Origin checks, short-lived client bearer tokens with scope and expiry,
one serial attempt per order, SQLite ledger with cost limit, container as
UID 10001 with read-only root filesystem. Crash, restore, shutdown and
settlement tests passed; finding N-1 fixed.
[Implementation](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) ·
[Remediation](docs/reviews/V0_0_1_REMEDIATION_REPORT.md) ·
[Follow-up review](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md)
