# Worker MCP

**v0.0.4 vorbereitet: erstes Synology-Deployment.** [Erstinstallation und Abnahmetests](DEPLOYMENT.md) · [Übergabe](HANDOFF.md) · [Nachprüfung v0.0.3](docs/reviews/V0_0_3_LOCAL_FOLLOWUP_REVIEW.md) · [Implementierungsbericht v0.0.3](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md) · [Providerentscheidung](docs/poc/PHASE_0B4.md) · [Roadmap](ROADMAP.md).

v0.0.3 ist implementiert und qualifiziert: lokale Modelle über einen statischen Endpunkt, Modellidentität aus der Antwort, keine Abrechnung in USD oder Credits.

Astra soll geeignete Aufgaben früh delegieren und bei gleicher Qualität weniger Premium-Kontingent verbrauchen. Worker liefern Entwürfe und Analysen. Dateien, Befehle, Tests, Integration und Freigabe bleiben beim Master. Auch ein erfolgreicher Worker-Aufruf ist kein Auftrag zur Ausführung seiner Vorschläge.

**Projektziel** — Bei unveränderter Ergebnisqualität mindestens 20 % weniger Astra-Premium-Kontingent, Hauptziel 35 %. Technische Machbarkeit und wirtschaftlicher Nachweis werden getrennt bewertet.

**Kleinster technischer Nachweis** — Codex delegiert einen synthetischen Testentwurf über `worker_execute` an genau ein manuell qualifiziertes Modell. Ein Auftrag, ein Versuch, ein Kostenrahmen. Qoder erhält bei nachgewiesener Eignung Vorrang. OpenRouter kann allein starten. Beide können aus Sicherheits- oder Kostengründen gesperrt bleiben. Der erste echte Aufruf ist [vorbereitet](docs/V0_0_1_FIRST_DELEGATION.md) und nicht freigegeben.

## Stand v0.0.1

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

Ein Zugang, ein Worker: Erreichbar ist der Worker im Netz `ck-worker-internal` unter `http://worker-mcp:8080/mcp` und auf `127.0.0.1:18082` der NAS; eine öffentliche Adresse hat er nicht. ChatGPT bleibt an CK MCP angebunden und ruft über CK MCP als internen Client das einzige Werkzeug auf. Clients mit Header-Zugang (Codex, Antigravity, OpenClaw) haben in dieser Ausbaustufe keinen eigenen Weg zum Worker. Einzelheiten in [Deployment](DEPLOYMENT.md), Abschnitt „Gemeinsamer Zugang über CK MCP“.

| Leserfrage | Dokument |
| --- | --- |
| Wie wird entschieden und abgerechnet? | [Architektur](ARCHITECTURE.md) und [Entscheidungen](docs/adr/0001-kern.md) |
| Welche Grenzen gelten? | [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) |
| Was muss auf der DS423+ funktionieren? | [Deployment und Wiederherstellung](DEPLOYMENT.md) |
| Was ist umgesetzt und geprüft? | [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) und [Review-Auftrag](docs/reviews/V0_0_1_DEEPSEEK_HANDOFF.md) |
| Was prüfen wir als Nächstes? | [Provider-PoC](docs/poc/PROVIDER.md), [offene Fragen](docs/OPEN_QUESTIONS.md) und [Qoder-Folgeplan](docs/V0_0_2.md) |
| Wann ist die Version gut genug? | [Roadmap](ROADMAP.md) und [A/B-Versuch](docs/benchmarks/AB.md) |
| Wie wurden die 16 Befunde bewertet? | [DeepSeek Flash](docs/reviews/PHASE_0A_DEEPSEEK_REVIEW.md) und [Entscheidungen](docs/reviews/PHASE_0A_REVIEW_RESOLUTION.md) |
| Was wird übergeben? | [Übergabe](HANDOFF.md) und [Quellen](docs/QUELLEN.md) |

Dieses lokale Repository enthält die Implementierung bis v0.0.3, die gesicherte Planung und isolierte Testprogramme für Phase 0B. Kein Remote eingerichtet, kein Release, keine NAS-Installation und keine Netzwerkänderung; die Erstinstallation liegt zur Freigabe vor. Die freigegebenen Kontozugriffe für A und C sind abgeschlossen. Keine Beispielwerte als Messergebnisse verwenden. Ohne die Freigaben aus [Deployment](DEPLOYMENT.md) endet die Arbeit hier.
### Ergebnisvertrag ab v0.0.5 Phase 1

`status: ok` setzt `result_status: complete` und einen bestätigten Abschluss (`finish_reason: stop`) voraus. Bei `format: json` muss `result` außerdem genau einen syntaktisch gültigen JSON-Wert enthalten. Das Feld bleibt ein String.

`result_status` ist bei einem unbrauchbaren Modellergebnis `truncated` (Limit erreicht), `invalid` (leerer Inhalt oder ungültiges JSON) oder `unconfirmed` (Abschlussgrund fehlt oder bestätigt keinen vollständigen Abschluss). Diese Ergebnisse haben `status: error` und enthalten keinen Teiltext. Ein Provider- oder Validierungsfehler kann ohne `result_status` vorliegen.

`provider_dispatch` bezieht sich auf die Zustellung an den Provider. `not_sent` bedeutet, dass kein Inferenzauftrag zugestellt wurde. `possibly_sent` kennzeichnet unbestätigte Zustellung nach einem Versandversuch. `sent` kennzeichnet einen bestätigten Versand. Für Altaufträge oder laufende Duplikate kann der Status `unknown` sein. Berichteter Verbrauch bleibt von der Ergebnisqualität getrennt. Bei einem Duplikat beziehen sich Verbrauch und Versand auf den ursprünglichen Auftrag.
Details zu den konfigurierbaren Limits, zum Template-Abgleich und zum geplanten isolierten Benchmark stehen im [Phase-2-Protokoll](docs/benchmarks/V0_0_5_PHASE2.md).
