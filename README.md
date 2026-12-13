# Worker MCP

**v0.0.3 implementiert und qualifiziert: lokale Modelle über einen statischen Endpunkt.** [Implementierungsbericht v0.0.3](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md) · [Übergabe](HANDOFF.md) · [Nachprüfung v0.0.2](docs/reviews/V0_0_2_LOCAL_FOLLOWUP_REVIEW.md) · [Providerentscheidung](docs/poc/PHASE_0B4.md) · [Roadmap](ROADMAP.md).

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

Dieses lokale Repository enthält die Implementierung von v0.0.1, die gesicherte Planung und isolierte Testprogramme für Phase 0B. Kein Remote eingerichtet, kein Release und keine NAS-Prüfung. Die freigegebenen Kontozugriffe für A und C sind abgeschlossen. Keine Beispielwerte als Messergebnisse verwenden. Ohne neuen Auftrag endet die Arbeit hier.
