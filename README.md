# Worker MCP

## English overview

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

## Deutsche Projektdokumentation

**v0.0.6 ist seit 16.12.2026 produktiv gesetzt und minimal abgenommen.** Worker `919caec` (NAS-Image `sha256:4327f31e…`, Container `c865f71a…`) und CK `d455e6d` (NAS-Image `sha256:b36e313a…`, Container `60e03cc9…`) laufen healthy; OpenClaw blieb unverändert. Die **freie Provider-Reihenfolge** ist aktiv: `qwen` und `glm` lokal mit Priorität 10, `openrouter` mit Priorität 20 (`deepseek/deepseek-v4.1-flash-1214` über `deepinfra`, ZDR, fester Pin), Qoder deaktiviert. Cloud-Gates (`ENABLED=true` + `POOL=true`, `cloud_allowed=true`, explizite `data_class`), Budget/Kontingent, Capability-Filter, Blöcke und `operator_release` bleiben unverändert; keine Ersatzinferenz, kein Retry und keine Doppelbuchung nach Dispatch. Budgets: 0,05 USD pro Request, 10 USD Monat; OpenRouter-Key-Limit 20 USD mit täglichem Reset. Die administrative Freischaltung (ChatGPT Admin-Read/Write, Codex nur Ausführung/Precheck) bleibt **deaktiviert**. **Bekannte Einschränkungen:** lokale Antworten sind wegen der konservativen `stop`-Semantik formal `OUTPUT_UNCONFIRMED` (Inhalt korrekt; Master prüft Vollständigkeit); Codex-Abnahme ist mangels Credits ausstehend; OpenRouter nutzt einen festen Modell-Pin (Preset `worker-cloud` wird nicht konsumiert); Qoder bleibt aus; eine reale Codex-Credit-Einsparung ist nicht nachgewiesen. [Deployment](DEPLOYMENT.md) · [Release Notes](docs/reviews/V0_0_6_RELEASE_NOTES.md) · [Änderungsgeschichte](CHANGELOG.md) · [Übergabe](HANDOFF.md) · [Roadmap](ROADMAP.md) · [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) · [Provider-Order-Qualifikation](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md) · [Abschlussbericht](docs/reviews/V0_0_6_FINAL_COMPLETION_REPORT.md).

v0.0.3 brachte die lokale Modellintegration über einen statischen Endpunkt mit Modellidentität aus der Antwort und ohne Abrechnung in USD oder Credits. v0.0.4 brachte das erste Synology-Deployment und den Zugang ausschließlich über CK MCP.

Worker MCP dient primär der messbaren Reduktion des Codex-Credit-Verbrauchs bei gleichbleibender Entwicklungsqualität; ChatGPT bleibt ein zusätzlicher Anwendungsfall. Geeignete Aufgaben werden früh delegiert. Worker liefern Entwürfe und Analysen. Dateien, Befehle, Tests, Integration und Freigabe bleiben beim Master. Auch ein erfolgreicher Worker-Aufruf ist kein Auftrag zur Ausführung seiner Vorschläge.

**Projektziel** — Mindestens 20 % tatsächliche Codex-Credit-Einsparung bei gleichbleibender Entwicklungsqualität, Ziel 35 %, ambitioniertes Ziel 50 %; möglichst kein zusätzlicher manueller Aufwand; keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen. Die bisherigen ChatGPT-Tests A–E belegen ausschließlich die qualitative Akzeptanz der Delegationsstrategie; tatsächliche Einsparungen sind noch nicht nachgewiesen. Technische Machbarkeit und wirtschaftlicher Nachweis werden getrennt bewertet.

**Kleinster technischer Nachweis** — Codex delegiert einen synthetischen Testentwurf über `worker_execute` an genau ein manuell qualifiziertes Modell. Ein Auftrag, ein Versuch, ein Kostenrahmen. Qoder und OpenRouter bleiben optionale Worker-Provider, nicht Master-Clients; beide können aus Sicherheits- oder Kostengründen gesperrt bleiben. Der erste echte Aufruf ist [dokumentiert](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md) und erfolgt.

## Historischer Stand v0.0.1

Ein Go-Prozess stellt genau ein MCP-Tool bereit: `worker_execute`. Der Endpunkt ist Streamable HTTP unter `/mcp`, authentifiziert, mit Host- und Origin-Prüfung. Ein Auftrag ist ein serieller Versuch mit reserviertem Kostenrahmen in einem SQLite-Ledger. Der Core kennt keine Modellnamen; der Provider ist konfiguriert, in der Qualifikation der Mock.

Kein abrechenbarer Aufruf, kein Deployment, kein Push. Der OpenRouter-Adapter ist nur gegen lokale Testserver geprüft.

**Route in v0.0.3** — Gebaut sind `mock`, `local`, `openrouter` und `qoder`. `local` spricht genau einen statischen OpenAI-kompatiblen Endpunkt an, prüft die Modellidentität aus der Antwort, rechnet weder in USD noch in Credits ab und fällt nicht auf eine Cloud-Route zurück. Qoder bleibt deaktiviert, OpenRouter unverändert.

| Prüfung | Befehl |
| --- | --- |
| Format, Analyse, Tests | `gofmt -l .`, `go vet ./...`, `go test ./...` |
| Race | `docker build --target race .` |
| Container | `docker compose up -d --build` |
| Lokale Route nativ | `WORKER_PROVIDER=local worker-mcp serve`, danach `python scripts/mcp_smoke.py --url http://127.0.0.1:18083/mcp --token "$TOKEN" --data-class synthetic --max-output-tokens 512` |
| Protokoll | `python scripts/mcp_smoke.py --url http://127.0.0.1:18082/mcp --token "$TOKEN"` |
| Codex-Protokoll | `python scripts/codex_mcp_check.py --url http://127.0.0.1:18082/mcp --token "$TOKEN"` |

Ein Client-Token entsteht mit `docker run --rm --entrypoint /usr/local/bin/worker-mcp worker-mcp:<Tag> token <client> [stunden] [scopes]`. Die Zeile `entry=...` gehört in die Token-Datei unter `secrets/`, das Token selbst nicht ins Repository.

Ein Zugang, ein Worker: Erreichbar ist der Worker im Netz `ck-worker-internal` unter `http://worker-mcp:8080/mcp` und auf `127.0.0.1:18082` der NAS; eine öffentliche Adresse hat er nicht. Aktive Master-Clients sind ausschließlich Codex und ChatGPT; ChatGPT bleibt an CK MCP angebunden und ruft über CK MCP als internen Client das einzige Werkzeug auf. DeepSeek Harness, Qoder, Antigravity und OpenClaw benötigen keine Worker-Client-Integration. Einzelheiten in [Deployment](DEPLOYMENT.md), Abschnitt „Gemeinsamer Zugang über CK MCP“.

| Leserfrage | Dokument |
| --- | --- |
| Wie wird entschieden und abgerechnet? | [Architektur](ARCHITECTURE.md) und [Entscheidungen](docs/adr/0001-kern.md) |
| Welche Grenzen gelten? | [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) |
| Was muss auf der DS423+ funktionieren? | [Deployment und Wiederherstellung](DEPLOYMENT.md) |
| Was ist umgesetzt und geprüft? | [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) und [Review-Auftrag](docs/reviews/V0_0_1_DEEPSEEK_HANDOFF.md) |
| Was prüfen wir als Nächstes? | [Roadmap](ROADMAP.md), [offene Fragen](docs/OPEN_QUESTIONS.md) und [A/B-Versuch](docs/benchmarks/AB.md) |
| Wann ist die Version gut genug? | [Roadmap](ROADMAP.md) und [A/B-Versuch](docs/benchmarks/AB.md) |
| Wie wurden die 16 Befunde bewertet? | [DeepSeek Flash](docs/reviews/PHASE_0A_DEEPSEEK_REVIEW.md) und [Entscheidungen](docs/reviews/PHASE_0A_REVIEW_RESOLUTION.md) |
| Was wird übergeben? | [Übergabe](HANDOFF.md) und [Quellen](docs/QUELLEN.md) |

Dieses Repository enthält die Implementierung bis v0.0.6 (produktiv gesetzt am 16.12.2026), die gesicherte Planung und isolierte Testprogramme für Phase 0B. Die produktiven Launcher, Nachweise und Rückbauanleitungen liegen bewusst nicht hier, sondern dauerhaft in der privaten Ablage des Betreibers (siehe [Deployment](DEPLOYMENT.md), Abschnitt „Produktivstand v0.0.6“). Die freigegebenen Kontozugriffe für A und C sind abgeschlossen. Keine Beispielwerte als Messergebnisse verwenden. Ohne ausdrücklichen Auftrag keine Implementierung, keine Live-Tests, keine Provider-Aufrufe, keine Veröffentlichung und keine NAS-Arbeiten.
### Ergebnisvertrag ab v0.0.5 Phase 1

`status: ok` setzt `result_status: complete` und einen bestätigten Abschluss (`finish_reason: stop`) voraus. Bei `format: json` muss `result` außerdem genau einen syntaktisch gültigen JSON-Wert enthalten. Das Feld bleibt ein String.

`result_status` ist bei einem unbrauchbaren Modellergebnis `truncated` (Limit erreicht), `invalid` (leerer Inhalt oder ungültiges JSON) oder `unconfirmed` (Abschlussgrund fehlt oder bestätigt keinen vollständigen Abschluss, oder die tatsächliche Ausgabelänge ist nicht durch gemeldete Output-Tokens bestätigt). Diese Ergebnisse haben `status: error`; `unconfirmed` bewahrt den Text nur als `draft`. Ein Provider- oder Validierungsfehler kann ohne `result_status` vorliegen.

`provider_dispatch` bezieht sich auf die Zustellung an den Provider. `not_sent` bedeutet, dass kein Inferenzauftrag zugestellt wurde. `possibly_sent` kennzeichnet unbestätigte Zustellung nach einem Versandversuch. `sent` kennzeichnet einen bestätigten Versand. Für Altaufträge oder laufende Duplikate kann der Status `unknown` sein. Berichteter Verbrauch bleibt von der Ergebnisqualität getrennt. Bei einem Duplikat beziehen sich Verbrauch und Versand auf den ursprünglichen Auftrag.
Details zu den konfigurierbaren Limits, zum Template-Abgleich und zum geplanten isolierten Benchmark stehen im [Phase-2-Protokoll](docs/benchmarks/V0_0_5_PHASE2.md).
