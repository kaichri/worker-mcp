# Phase 4 · Aktive Delegation und Client-Integration — Bericht

Datum: 15.12.2026. Abschluss der Phasen von v0.0.6; Grundlage ist
[ROADMAP.md](../../ROADMAP.md) und [Delegationsstrategie](../DELEGATION.md).
Hauptziel: tatsächliche Reduktion des Token- und Credit-Verbrauchs der
Master-Modelle bei gleichbleibender Qualität — die Messung ist aufgebaut, die
ersten Messwerte entstehen erst im A/B-Pilot nach Betreiberfreigabe.

> **Nachtrag 15.12.2026:** Nach praktischen Tests mit dem produktiven v0.0.5
> wurde die Regel auf bedingte Pflichtdelegation umgestellt; kanonisch ist
> [DELEGATION](../DELEGATION.md). Dieser Bericht beschreibt den Phase-4-Stand
> vor diesem Nachtrag.

## Umfang

| Bereich | Umsetzung |
| --- | --- |
| Werkzeugbeschreibung | `worker_execute` trägt Einsatzempfehlung (günstiger zu prüfen als selbst zu lösen), geeignete/ungeeignete Aufgabentypen, Auftragsform (Ziel, Vertrag, Beispiel, Format, Akzeptanzkriterien, kleinster Kontext, neue `request_id`, `data_class`, Cloud-Gate), Capability-Parameter (`timeout_ms`, `max_output_tokens` aus den Routen-Capabilities; `worker_status(order)` als sendefreier Precheck) und Ergebnisbehandlung (untrusted data, keine blinde Wiederholung, Selbstweiterarbeit ohne Worker). Unter 900 Bytes, festgenagelt in `internal/policy` |
| Server-Instructions | Worker (`internal/mcpx/server.go`) und CK-Gateway (`server.py`) senden dieselbe Strategie: Entscheidungsregel, einmaliger Verfügbarkeits-Precheck vor umfangreichen Aufgaben (nie vor jedem Auftrag), Verantwortungstrennung, Verbot rekursiver Delegation und wiederholter abgelehnter Aufträge, Cloud-Gate. Festgenagelt in beiden Repositories |
| Admin-Werkzeuge | `worker_status`, `worker_providers_list`, `worker_usage_get`, `worker_history` mit Nutzungshinweisen (Verfügbarkeit, Capability-Größe, Messquelle, Fehlerdiagnose) |
| Client-Integration | Skills `worker-delegation` für Codex (`~/.codex/skills/`) und Qoder (`~/.qoder/skills/`), kanonisch in `docs/integrations/worker-delegation-skill/`; globale `~/.codex/AGENTS.md` um Verfügbarkeits- und Messregeln ergänzt; Projekt-`AGENTS.md` auf den Stand der Phase-3-Werkzeuge gebracht |
| Messbarkeit | JSONL-Aufzeichnungsformat mit ausdrücklicher Unbekannt-Markierung, Auswerter `tools/ab` (Delegationsquote, Akzeptanzquote, Fehler/Timeouts/Abbrüche, Qualität unter Mindestschwelle, Dauer und Korrekturaufwand, Netto-Master-Einsparung), Worker-Gegenwerte aus dem Ledger über `worker_usage_get`/`worker_history` |
| Abnahme | [Minimalplan ChatGPT/Codex](V0_0_6_PHASE4_ACCEPTANCE_PLAN.md), ausführbar nach dem Deployment |

## Client-Matrix (nur nachgewiesene Mechanismen)

| Client | Mechanismus | Nachweis |
| --- | --- | --- |
| ChatGPT | Werkzeugbeschreibungen über den CK-MCP-Connector; CK-Server-Instructions | Connector funktioniert (produktive Delegation seit 13.12.2026); Anzeige der Server-Instructions in ChatGPT ist nicht nachgewiesen und wird in der Abnahme (C-Szenarien) geprüft |
| Codex Desktop/CLI | Werkzeugbeschreibungen, globale `~/.codex/AGENTS.md`, Skill `worker-delegation` | Skill-Mechanismus durch `skill-creator` in `~/.codex/skills/.system` nachgewiesen |
| Antigravity | Projekt-`AGENTS.md`, Werkzeugbeschreibungen | `AGENTS.md`-Laden in den Harnesses ist bestehender Betrieb |
| Qoder | Projekt-`AGENTS.md`, Skill `worker-delegation` (`~/.qoder/skills/`), Werkzeugbeschreibungen | Skill-Verzeichnis mit bestehenden Beispielskills; der installierte Skill war unmittelbar nach dem Anlegen sichtbar |
| OpenClaw | Werkzeugbeschreibungen über CK MCP; keine Zusatzmechanismen behauptet | weiterhin nur explizit erlaubte Auftragsarten und Datenklassen |
| Lokale Coding-Agenten | Projekt-`AGENTS.md`, Werkzeugbeschreibungen | bestehender Betrieb |

Nicht behauptet: Instructions-Anzeige je Client, SKILL.md-Unterstützung in
ChatGPT, zusätzliche OpenClaw- oder Antigravity-Mechanismen.

## Dynamische Auftragsparameter

Provider, Kontextumfang, Tokenbudget, Timeout und Reasoning-Effort folgen dem
Aufgabenprofil und den Capabilities der verfügbaren Routen; die Auswahl bleibt
serverseitig. Keine dauerhafte Beschränkung auf einzelne Modelle oder
Hardware. Der verwaltete Client-Konsens (2.000 Ausgabetokens, 30 Sekunden,
ausdrücklich gesetzt) bleibt für ChatGPT- und Codex-Connectoren bindend, bis
höhere Limits für den Pfad qualifiziert sind. Cloud-Freigaben, Datenklassen
und Kostenlimits sind unverändert strikt.

## Messung und A/B-Vergleich

- **Aufzeichnung:** JSONL, ein Objekt je Aufgabe und Variante (`A` Master
  allein, `B` mit Delegation); Format in [A/B-Plan](../benchmarks/AB.md).
  `master_tokens_unknown` und `master_credits_unknown` markieren fehlende
  Master-Verbrauchsdaten ausdrücklich; solche Paare sind für Einsparungen
  nicht messbar und werden nie imputiert.
- **Auswertung:** `go run ./tools/ab [-json] aufzeichnung.jsonl`; meldet
  Delegationsquote, Akzeptanzquote, Fehler, Timeouts, abgebrochene
  Delegationen, Qualität unter Mindestschwelle je Variante, Mittelwerte von
  Dauer und Korrekturaufwand sowie Netto-Master-Einsparung ausschließlich
  über Paare mit bekannten Master-Tokens beider Varianten.
- **Worker-Gegenwerte:** Ledger über `worker_usage_get` und `worker_history`
  (Tokens, Kosten, Laufzeiten, Status je Auftrag).
- **Erfolgskriterien:** Delegationsquote ≥ 80 %, Akzeptanz ≥ 90 %,
  Netto-Einsparung ≥ 20 % (Ziel 35 %, ambitioniert 50 %), keine relevante
  Qualitätsverschlechterung, keine unautorisierten Cloud-Aufrufe, keine
  Doppelbuchungen — gemessen wird im vorab freigegebenen Pilot gemäß
  [A/B-Plan](../benchmarks/AB.md), nicht in dieser Phase.
- **Keine fiktiven Werte:** es liegen keine Master-Einsparungsmesswerte vor;
  Master-Credits sind überwiegend nicht gemeldet und bleiben unbekannt.

## Prüfung

| Lauf | Ergebnis |
| --- | --- |
| `gofmt -l`, `go vet ./...` (Worker) | ohne Befund |
| Windows-Suite `go test ./...` | 23 Pakete, 381 Tests, 0 Fehlschläge (davor 374; neu: Beschreibungs-Inhaltstest, Instructions-Test, 5 Auswertertests) |
| CK-Suite `pytest tests/` | 648 bestanden, 3 übersprungen (davor 645; neu: 3 Festnageltests für Instructions und Beschreibungen), inklusive der unverändert laufenden fremden `test_nas_deployment.py` mit 67 Tests |
| Auswerter-Smoke | Demo-Aufzeichnung ergibt erwartete Summen und Prozentwerte |

Die Race-Suite wurde für Phase 4 nicht erneut ausgeführt: die Änderungen
berühren keine nebenläufigen Pfade (nur Konstanten, Beschreibungen, ein
einfacher sequenzieller Auswerter, Dokumentation). Der letzte grüne
Race-Lauf ist im [Phase-3-Bericht](V0_0_6_PHASE3_REPORT.md) belegt.

## Grenzen und offene Punkte

1. **Keine Live-Messwerte.** Delegationsquote, Akzeptanzquote und Einsparung
   sind ohne den freigegebenen A/B-Pilot unbekannt; die Kanäle sind nur auf
   Wirksamkeit in der Abnahme prüfbar, nicht auf Ersparnis.
2. **Master-Verbrauchsdaten.** ChatGPT meldet keine Sitzungstokens; Codex
   meldet Sitzungstokens. Paare mit unbekannter A- oder B-Seite bleiben
   unbewertet. Master-Credits bleiben ohne Quelle.
3. **Instructions-Anzeige.** Ob ChatGPT, Codex oder Antigravity die
   MCP-Server-Instructions darstellen, ist nicht nachgewiesen und nur in der
   Abnahme beobachtbar. Die Werkzeugbeschreibungen tragen die Strategie
   deshalb redundant.
4. **Abhängig vom Deployment.** Alle Verhaltensänderungen werden erst mit dem
   v0.0.6-Deployment sichtbar (Worker zuerst, dann CK, gemeinsame Release-
   Reihenfolge); vorher bleibt das Produktivsystem v0.0.5 unverändert.
5. **OAuth-Feature-Zweig.** Der CK-Feature-Zweig und `ck-oauth-work/` sind
   unangetastet; die Integration ist auf `main` beider Repositories.

## Commits

| Repository | Commit | Inhalt |
| --- | --- | --- |
| worker-mcp | *(dieser Commit)* | Beschreibung, Instructions, Admin-Hinweise, `tools/ab`, Skill-Kanonik, Dokumentation, Tests |
| mcp-server | `b18646a` | Gateway-Instructions, `worker_execute`- und `worker_status`-Beschreibung, Festnageltests; hunkspezifisch gestagt, der parallel entstandene fremde OpenClaw-Arbeitsstand blieb ungestagt |
