# Worker MCP v0.0.6 — Release Notes (16.12.2026)

**Status:** produktiv gesetzt und minimal abgenommen. Der Tag `v0.0.6` kennzeichnet den Abschlussstand dieses Releases; die tatsächlich deployte Worker-Implementierung ist **`919caec2b692ee27fc117ac7a9fde2d4ec030fdf`** (die nachfolgenden Dokumentations- und Release-Commits ändern den Anwendungscode nicht).

## Deployed

| Dienst | Revision | NAS-Image | Container |
|---|---|---|---|
| Worker MCP | `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` | `sha256:4327f31eb2afc008c2956a74b4dde701461ea25c6bdf157186e4bc49934f8d49` | `c865f71a89ff…` |
| CK MCP | `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` | `sha256:b36e313aafa68cce4373999b9a9862a54e97adbd904ba4cc5a8ca0fc022c9c7a` | `60e03cc9b56b…` |

Beide Dienste laufen healthy mit 0 Restarts; OpenClaw blieb unverändert. NAS-Verwaltungsupdate: `b08c5579…` (CK-Commit `d5ada50`), `integrity/qualified=true`, `pending=null`. Image-Labels: Worker `revision=919caec…`, `version=git-919caec2b692`, `worker-mcp.ledger-downgrade=3-to-2`; CK `revision=d455e6d…`, `version=git-d455e6da4fb8`.

## Funktionen

- **Freie Provider-Reihenfolge:** Qwen/Basalt (lokal, Priorität 10), GLM/Project Maya (lokal, Priorität 10), OpenRouter (Priorität 20) in einer Kandidatenliste; Qoder vollständig deaktiviert.
- **OpenRouter:** `deepseek/deepseek-v4.1-flash-1214` über `deepinfra` (ZDR), fester Modell-Pin, Key-Datei `/run/secrets/openrouter_api_key` (0400), Key-Limit 20 USD mit täglichem Reset.
- **Schutzmechanismen:** Cloud-Gates (`cloud_allowed=true`, explizite `data_class`), Budgets (0,05 USD/Request, 10 USD/Monat), Capability-/Kontextprüfung, kein Retry/Fallback nach Dispatch, Replay-Schutz, Ledger Schema 3.
- **Administrative ChatGPT-Steuerung und Precheck:** weiterhin deaktiviert.

## Abnahme

- Qwen (ChatGPT): `QWEN_OK`, `local`/`basalt`, 1 Versuch, 0 USD; formal `OUTPUT_UNCONFIRMED`.
- GLM (ChatGPT): `GLM_OK`, `local`, 1 Versuch, 0 USD; Wechsel Qwen→GLM ohne Worker-/CK-Neustart; formal `OUTPUT_UNCONFIRMED`.
- OpenRouter-Fallback (ChatGPT, lokale Modelle aus): `status=ok`, `result_status=complete`, `CLOUD_OK`, `openrouter`/`DeepInfra`, 1 Versuch, `cost_usd=0.000014308`; OpenRouter-Usage-Delta identisch.
- `cloud_allowed=false` ohne lokale Modelle: `NO_ELIGIBLE_MODEL`, `not_sent`, 0 Versuche, keine Kosten.
- Keine Doppelabrechnung/Ersatzinferenz; Ledger `completed 18`, `failed 9`, `attempts booked 24 / released 3`, `reservations booked 2` (Monats-/Request-Fenster des einen Cloud-Auftrags), `active_blocks=0`.

## Sicherheit

- NAS-Images ungefiltert gescannt (Trivy 0.77.0, DB `2026-12-15T19:06:38Z`): Worker **0 Vulnerabilities / 0 Secrets**, 38 SBOM-Komponenten; CK **47 HIGH / 0 CRITICAL / 0 Secrets**, 192 Findings, 18 HIGH-Pakete, 0 HIGH-Fixes; kein neues HIGH/CRITICAL gegenüber der lokalen Referenz. Befristete CK-HIGH-Risikoakzeptanz durch den Betreiber dokumentiert.
- Backups und Restore-Proben für Schema 2 und Schema 3 ausgeführt; Rollback-Ziele Worker `3d864f56c7a1…` (v0.0.5-Image mit Routen-Env) und CK `b849b41b83e0…` (v0.0.5-Image).

## Bekannte Einschränkungen / nicht enthalten

- Lokale Antworten sind wegen der konservativen `stop`-Semantik formal `OUTPUT_UNCONFIRMED` (Inhalt korrekt; Master prüft Vollständigkeit).
- **Codex-Abnahme ausstehend** (Credits aufgebraucht; ChatGPT-Delegation belegt).
- OpenRouter-Modell-Pin ist fest; Preset `worker-cloud` wird im MVP nicht konsumiert.
- Qoder und administrative ChatGPT-Steuerung bleiben deaktiviert; keine nachgewiesene Codex-Credit-Einsparung; 24-h-Beobachtung und Token-Rotation vor 12.01.2027 offen.

Nachweise, Scan-Rohdaten und Abnahmeprotokoll liegen in der privaten Betreiberablage `D:\worker-ck-deployment\v0.0.6\mvp` (nicht in Git). Betriebsdokumentation: [DEPLOYMENT.md](../../DEPLOYMENT.md), [CHANGELOG.md](../../CHANGELOG.md), [HANDOFF.md](../../HANDOFF.md), [ROADMAP.md](../../ROADMAP.md).
