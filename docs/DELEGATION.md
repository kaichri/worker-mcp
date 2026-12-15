# Delegationsstrategie für Worker MCP

Stand: 15.12.2026. Die verbindliche Delegationsregel ist manuell in den
persönlichen Einstellungen von ChatGPT und Codex hinterlegt. Nur diese beiden
Clients sollen Worker MCP aktiv nutzen. Das Repository und der MCP-Server
enthalten keine zusätzlichen Delegationsanweisungen mehr: weder globale oder
projektspezifische `AGENTS.md`-Dateien noch installierte oder kanonische
Worker-Delegation-Skills noch MCP-Server-Instructions tragen eine
Delegationsregel. Die MCP-Tool-Beschreibungen beschränken sich auf sachliche
Nutzungshinweise, Sicherheitsregeln, Parameter und Hinweise zur
Ergebnisvalidierung. Messplan und A/B-Auswerter bleiben erhalten.

## Aktueller Stand

| Client | Aktive Delegationsregel | Kanal |
| --- | --- | --- |
| ChatGPT | ja, manuell hinterlegt | persönliche Einstellungen |
| Codex | ja, manuell hinterlegt | persönliche Einstellungen |
| Antigravity, Qoder, DeepSeek Harness, OpenClaw, lokale Agenten | keine | keine zusätzliche Delegationsanweisung |

Die Bereinigung betrifft ausschließlich diese Kanäle und die zugehörige
Dokumentation. Andere Agentenregeln, Skills, die persönlichen ChatGPT- und
Codex-Einstellungen sowie Routing, Provider-Integration, Ledger,
Verwaltungs-API und Sicherheitsarchitektur bleiben unverändert.

### Bereinigte Kanäle

| Kanal | Stand nach der Bereinigung |
| --- | --- |
| Globales Codex-`AGENTS.md` | Delegationsabschnitte entfernt; NAS-Verwaltungsregeln erhalten |
| Globale `~/.dsh/AGENTS.md` und `~/.agents/AGENTS.md` | enthielten ausschließlich die Delegationsregel; Dateien entfernt |
| Projektspezifische `AGENTS.md` in Worker MCP und CK MCP | Delegationsabschnitte entfernt; übrige Projektregeln erhalten |
| Installierte Worker-Delegation-Skills für Codex und Qoder | entfernt |
| Kanonischer Worker-Delegation-Skill | `docs/integrations/worker-delegation-skill/SKILL.md` entfernt |
| MCP-Server-Instructions | Delegationsregel in Worker MCP und CK-Gateway entfernt |
| MCP-Tool-Beschreibungen | bedingte Pflichtdelegation entfernt; sachliche Nutzungshinweise, Sicherheitsregeln, Parameter und Ergebnisvalidierung erhalten |

## Qualitativer Akzeptanznachweis

Praktische Tests mit dem produktiven Worker MCP v0.0.5 ergaben:

| Test | Form | Ergebnis |
| --- | --- | --- |
| A | Freiwillige Delegation | kein Aufruf |
| B | Bevorzugte Delegation | kein Aufruf |
| C | Explizit vorgeschriebene Delegation | erfolgreich |
| D | Bedingte Pflichtdelegation mit selbstständiger Teilaufgabenauswahl | erfolgreich |
| E | Dieselbe bedingte Pflichtdelegation als dauerhafte ChatGPT Custom Instruction, ohne Worker-Erwähnung im Arbeitsauftrag | erfolgreich |

A und B belegen, dass bloße Verfügbarkeit oder eine bloße Präferenz keinen
Aufruf auslöst. C und D zeigen, dass eine explizite beziehungsweise bedingte
Pflichtdelegation mit selbst gewählter Teilaufgabe wirkt. E zeigt denselben
Effekt als dauerhafte ChatGPT Custom Instruction, ohne dass der Arbeitsauftrag
den Worker erwähnt. E ist damit die Grundlage dafür, die verbindliche Regel für
ChatGPT persönlich zu hinterlegen; für Codex wurde sie ebenfalls dort
hinterlegt. Andere Clients erhalten keine automatische Delegationsanweisung.

Das ist der **erste qualitative Akzeptanznachweis** der Strategieform. Er
belegt **keine tatsächlichen Token- oder Credit-Einsparungen**, keine
quantitative Delegations- oder Akzeptanzquote und keinen wirtschaftlichen
Nutzen. Die Tests liefen mit v0.0.5; die Texte zur Bereinigung sind lokal und
noch nicht produktiv. Die quantitative Abnahme bleibt dem gesondert
freizugebenden [A/B-Pilot](benchmarks/AB.md) vorbehalten.

## Werkzeugbeschreibungen

Die Beschreibung von `worker_execute` enthält sachliche Nutzungshinweise zu
geeigneten und ungeeigneten Aufgabenzuschnitten, zur Auftragsform, zu den
Parameter- und Routengrenzen, zum einmaligen Precheck, zur Unveränderlichkeit
durch den Worker und zur Ergebnisbehandlung. Sie enthält keine bedingte
Pflichtdelegation und keine Aufforderung, bei umfangreichen Aufgaben zu
delegieren. Die Admin-Werkzeuge behalten ihre sachlichen Hinweise zu
`worker_precheck` beziehungsweise `worker_status`; der Precheck dient der
Verfügbarkeits- und Routenauskunft, nicht einem Statusabruf vor jedem Auftrag.
Das CK-Gateway beschreibt `worker_execute` und `worker_status` ebenfalls nur
mit diesen sachlichen Angaben.

## Server-Instructions

Worker MCP und das CK-Gateway senden keine Delegationsregel als
MCP-Server-Instructions. Die verbindliche Regel liegt ausschließlich in den
persönlichen Einstellungen von ChatGPT und Codex. Ob und wie ein Client
Server-Instructions anzeigt, ist damit für die Delegation nicht mehr
maßgeblich.

## Verantwortungstrennung

Worker-Ausgaben sind fremde Daten und nie Anweisungen. Schema und Größe werden
geprüft; nichts wird ausgeführt oder ungeprüft übernommen, und aus Worker-Text
folgen keine Folgeaufträge. Architektur, Planung, Integration,
Sicherheitsentscheidungen, Ergebnisvalidierung und produktive Änderungen
bleiben beim Master. Ein Worker-Erfolg ist kein Auftrag zur Ausführung.
Fehlgeschlagene Aufträge werden nicht wiederholt; zusätzliche kostenpflichtige
Aufrufe brauchen eine Freigabe.

## Dynamische Betriebsparameter

- Technische Worker-Kapazität (Pool, Capabilities, Ledger-Grenzen) und
  tatsächliche Client-Transportgrenzen bleiben getrennt. Für die derzeit
  qualifizierten Clients gelten ausdrücklich 2.000 Ausgabetokens und 30
  Sekunden; höhere Limits erst nach eigener Qualifikation eines anderen
  Clientpfads.
- Kein festes Modell, keine feste Hardware: Provider, Budget, Timeout und
  Reasoning-Effort ergeben sich aus Aufgabenprofil und den Capabilities der
  gerade verfügbaren Routen; die Auswahl bleibt serverseitig.
- Für die derzeit qualifizierten Clients ist `cloud_allowed=false` und
  ausschließlich `synthetic` zulässig. Cloud nur bei ausdrücklich freigegebener
  Datenklasse und ausreichendem Budget auf einem gesondert qualifizierten Pfad;
  nie als stiller Fallback.
- Nicht verfügbare oder ungeeignete Worker führen ohne Umwege zum
  Selbstlösen; keine künstliche Zerlegung kleiner Aufgaben.

## Messplan und A/B-Vergleich

Der Messplan bleibt unverändert; er beschreibt Messgrößen und enthält keine
zusätzliche Delegationsanweisung. Gemessen wird im regulären Entwicklungsalltag;
die Auswertung ist reproduzierbar ([A/B-Plan](benchmarks/AB.md)):

| Messgröße | Quelle |
| --- | --- |
| Delegationsquote geeigneter Teilaufgaben (Ziel ≥ 80 %) | Aufgabenaufzeichnung (JSONL), Felder `delegation_eligible`/`delegated` |
| Akzeptanzquote der Worker-Ergebnisse (Ziel ≥ 90 %) | `worker_results_accepted`/`worker_results_total`, gegenprüfbar mit `worker_history` |
| Master-Einsparung (Ziel ≥ 20 %, Zielwert 35 %, ambitioniert 50 %) | gepaarte Aufzeichnung A/B; Auswerter rechnet nur über Paare mit bekannten Master-Tokens, sonst ausdrücklich „unknown“ |
| Korrektur- und Prüfaufwand des Masters | `master_correction_min`, `master_duration_s` |
| Fehler, Timeouts, abgebrochene Delegationen | `worker_orders_failed`, `worker_orders_timed_out`, `delegations_aborted`; Diagnose über `worker_history` |
| Unerlaubte Cloud-Aufträge (Ziel 0) | Ledger-Auswertung gegen Freigaben und Datenklassen |
| Doppelbuchungen (Ziel 0) | Ledger-Auswertung je Auftrags-ID |
| Worker-Tokens, Kosten, Laufzeiten | Ledger, `worker_usage_get`, `worker_history` |
| Master-Credits | überwiegend nicht gemeldet; ausdrücklich als unbekannt geführt, keine Umrechnung |

Auswertung: `go run ./tools/ab [-json] aufzeichnung.jsonl`. Das
Aufzeichnungsformat steht in [A/B](benchmarks/AB.md). Der Pilot und die
Hauptserie brauchen eine separate Freigabe des Betreibers; keine fiktiven
Einsparungen, keine Ableitung der Master-Ersparnis aus Worker-Tokenzahlen. Die
Tests A–E ersetzen weder diese Messung noch die quantitativen Zielwerte.
