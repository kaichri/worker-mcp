# Assumptions and Open Decisions

The following practical evidence is outstanding. [Review assessment](reviews/PHASE_0A_REVIEW_RESOLUTION.md). No account, hardware or production checks in 0A.

| Timing and owner | To clarify | Until then |
| --- | --- | --- |
| Before live PoC · operator | Is forwarding personal tasks through a persistent MCP service with Lite and PAT permitted? Are automation limits applicable, is an organization account required, and may the CLI be included in the private image? | Keep Qoder offline |
| 0B · operator and Astra | Verify user assumptions: USD 4.90 in the first month, approximately 4,000 credits including check-ins, MiniMax M4 0.16× and MiMo V2.6 Pro 0.10×, other IDs, expiration and deduction order. Can the absence of overages be proven? | No pricing or model defaults in the core |
| 0B · Astra | Is a fresh catalog available without inference? Can actual model ID, ancillary calls, remaining quota, hard cost ceiling and cancellation be verified? | Block uncertain routes |
| 0B · Astra and independent review | Are SDK tool prohibitions and OS isolation sufficient under DSM? Do CLI, libc, SDK and ephemeral HOME work in the AMD64 image? | Test only the independent OpenRouter path |
| 0B · operator | Which OpenRouter targets, budgets, key limits and privacy conditions are permitted? Is minimal billing read access available? | No cloud usage without evidence |
| 0B.1 through v0.0.1 · Astra | Define Codex stub with TLS, bearer and reconnect, SDK and protocol version, SQLite driver, schema, deadlines, token calculation and test identities | Prepare version matrix and offline tests |
| Before v0.1 · operator | Confirm repository visibility, NAS path, available port, engine/Compose version, DNS, certificates, OAuth issuer, scopes and reachability from all three clients | No production changes |
| Before v0.1 · operator and Astra | Define RAM reserve, maintenance window, retention, backup destination, permissible data loss and recovery time. Can premium quota be measured in isolation? | Treat resource and savings objectives as hypotheses |

Before 0B.2 and 0B.3, clarify how the proposed [cost limits](poc/PROVIDER.md), including ancillary calls, are technically enforced for each path. Unknown total cost rules out live tests. Before the main measurement, define quota resolution, independent reviewers and a representative task mix.

If neither provider is qualified, stop live development and review the causes. No automatic expansion of privileges or costs.
