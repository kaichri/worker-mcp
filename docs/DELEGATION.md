# Delegationsstrategie für Worker MCP

Stand: 15.12.2026 (Projektziel-Bereinigung). **Projektziel:** Worker MCP dient
primär der messbaren Reduktion des Codex-Credit-Verbrauchs bei gleichbleibender
Entwicklungsqualität. ChatGPT bleibt ein zusätzlicher Anwendungsfall.
Ausschließlich Codex und ChatGPT sind aktive Master-Clients. Die verbindlichen
Delegationsanweisungen sind bereits in deren persönlichen Einstellungen
hinterlegt.

Das Repository und der MCP-Server enthalten keine zusätzlichen
Delegationspflichten: weder globale oder projektspezifische `AGENTS.md`-Dateien
noch installierte oder kanonische Worker-Delegation-Skills noch
MCP-Server-Instructions noch MCP-Tool-Beschreibungen tragen eine
Delegationspflicht. Sachliche Werkzeugbeschreibungen, Sicherheitsregeln und
Hinweise zur Ergebnisvalidierung bleiben erhalten. DeepSeek Harness, Qoder,
Antigravity und OpenClaw benötigen keine Worker-Client-Integration. Qoder und
OpenRouter bleiben als optionale Worker-Provider vorgesehen, nicht als
Master-Clients. Die OAuth-Erweiterung im separaten Feature-Branch bleibt
zurückgestellt; für v0.0.6 gilt ein strikter Feature-Freeze. Messplan und
A/B-Auswerter bleiben erhalten.

## Aktueller Stand

| Client / Rolle | Aktive Delegationsregel | Kanal |
| --- | --- | --- |
| Codex (primärer Nutzenfall) | ja, manuell hinterlegt | persönliche Einstellungen |
| ChatGPT (zusätzlicher Anwendungsfall) | ja, manuell hinterlegt | persönliche Einstellungen |
| DeepSeek Harness, Qoder, Antigravity, OpenClaw, lokale Agenten | keine; keine Worker-Client-Integration erforderlich | keine zusätzliche Delegationsanweisung |
| Qoder, OpenRouter (nur Worker-Provider) | keine; optionale Worker-Provider, keine Master-Clients | nicht anwendbar |

Die Bereinigung und ihre Prüfung betreffen ausschließlich diese Kanäle und die
zugehörige Dokumentation. Andere Agentenregeln, Skills, die persönlichen
ChatGPT- und Codex-Einstellungen sowie Routing, Provider-Integration, Ledger,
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

### Prüfung der Bereinigung (15.12.2026)

Read-only geprüft wurden das Worker-Repository, das CK-MCP-Repository
(`D:\mcp-server`) sowie globale Agenten- und Skill-Dateien. Die persönlichen
ChatGPT-/Codex-Einstellungen wurden nicht verändert; die Dateiprüfung erfasst
die globalen Agenten- und Skill-Dateien. Ergebnis:

| Bereich | Befund |
| --- | --- |
| Worker MCP | `AGENTS.md` ohne Delegationspflicht (nur Sicherheits- und Betriebsregeln); keine `SKILL.md` und kein kanonischer Worker-Skill; `internal/mcpx/server.go` setzt keine Server-Instructions; `policy.ToolDescription()` und die Admin-Tool-Beschreibungen enthalten nur sachliche Nutzungshinweise, Sicherheitsregeln, Parameter und Hinweise zur Ergebnisvalidierung |
| CK MCP | `AGENTS.md` ohne Delegationsabschnitt; `server.mcp.instructions` ist leer; `worker_execute` und `worker_status` enthalten nur sachliche Hinweise; `tests/test_worker_delegation.py` pinnt die Abwesenheit der Delegationsstrategie und die sachlichen Hinweise. „Delegation“ bleibt als Funktionsname (Worker-Delegation) erhalten |
| Global | `~/.codex/AGENTS.md` enthält nur NAS-Regeln; `~/.dsh/AGENTS.md` und `~/.agents/AGENTS.md` sind entfernt; in `~/.codex/skills`, `~/.agents/skills`, `~/.qoder/skills` und `~/.gemini/config/skills` liegt kein Worker-Delegation-Skill |

Vollständig bereinigt sind damit die Kanäle `AGENTS.md`, installierte und
kanonische Skills, MCP-Server-Instructions und MCP-Tool-Beschreibungen in
Worker MCP und CK MCP. Keine Delegationspflicht verbleibt in diesen Kanälen.

Die bei der Prüfung gefundene Doku-Drift in `README.md` (ältere
Projektbeschreibung, „Qoder erhält Vorrang“, erster echter Aufruf als „nicht
freigegeben“), `docs/benchmarks/AB.md` (früherer Messabsatz zu
Antigravity/Hydrogen), `ARCHITECTURE.md` und `DEPLOYMENT.md` (alte
Clientlisten) wurde im selben Arbeitspaket bereinigt. Offen bleiben nur das
leere Verzeichnis `docs/integrations/` (Überbleibsel ohne Datei, von Git nicht
getrackt) und der [Phase-4-Bericht](reviews/V0_0_6_PHASE4_REPORT.md), der den
ursprünglichen Umfang mit Skills und Server-Instructions historisch beschreibt;
der bereinigte Stand steht in diesem Dokument. Der neue Regressionstest
`TestServerInstructionsCarryNoDelegationRule` in
`internal/mcpx/instructions_test.go` hält leere Server-Instructions fest; im
CK-Repository übernimmt das `test_server_instructions_carry_no_delegation_strategy`.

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

Die bisherigen ChatGPT-Tests A–E belegen **ausschließlich die qualitative
Akzeptanz der Delegationsstrategie**. Sie belegen **keine tatsächlichen
Codex-Credit- oder Token-Einsparungen**, keine quantitative Delegations- oder
Akzeptanzquote und keinen wirtschaftlichen Nutzen; tatsächliche Einsparungen
sind noch nicht nachgewiesen. Die Tests liefen mit v0.0.5; die Texte zur
Bereinigung sind lokal und noch nicht produktiv. Die quantitative Abnahme
bleibt dem gesondert freizugebenden [A/B-Pilot](benchmarks/AB.md) vorbehalten.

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

## OAuth-Erweiterung und Feature-Freeze

Die OAuth-Erweiterung im separaten Feature-Branch bleibt zurückgestellt. Für
v0.0.6 gilt ein strikter Feature-Freeze. Qoder und OpenRouter bleiben als
optionale Worker-Provider vorgesehen, nicht als Master-Clients; DeepSeek
Harness, Qoder, Antigravity und OpenClaw benötigen keine Worker-Client-Integration.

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

Erfolgskriterien: mindestens 20 % tatsächliche Codex-Credit-Einsparung, Ziel
35 %, ambitioniertes Ziel 50 %; keine relevante Verschlechterung der
Ergebnisqualität; möglichst kein zusätzlicher manueller Aufwand; keine
unautorisierten Cloud-Aufrufe oder Doppelbuchungen.

| Messgröße | Quelle |
| --- | --- |
| Delegationsquote geeigneter Teilaufgaben (Ziel ≥ 80 %) | Aufgabenaufzeichnung (JSONL), Felder `delegation_eligible`/`delegated` |
| Akzeptanzquote der Worker-Ergebnisse (Ziel ≥ 90 %) | `worker_results_accepted`/`worker_results_total`, gegenprüfbar mit `worker_history` |
| Tatsächliche Codex-Credit-Einsparung (mindestens 20 %, Ziel 35 %, ambitioniert 50 %) | gepaarte Aufzeichnung A/B; Auswerter rechnet Master-Tokens und Codex-Credits getrennt über Paare mit bekannten Werten der jeweiligen Metrik, sonst ausdrücklich „unknown“, und behauptet wirtschaftliche Gültigkeit nur bei erfüllten Bedingungen (siehe [A/B-Plan](benchmarks/AB.md)) |
| Zusätzlicher manueller Aufwand des Masters (möglichst keiner) | `master_correction_min`, `master_duration_s` |
| Fehler, Timeouts, abgebrochene Delegationen | `worker_orders_failed`, `worker_orders_timed_out`, `delegations_aborted`; Diagnose über `worker_history` |
| Unerlaubte Cloud-Aufträge (Ziel 0) | Ledger-Auswertung gegen Freigaben und Datenklassen |
| Doppelbuchungen (Ziel 0) | Ledger-Auswertung je Auftrags-ID |
| Worker-Tokens, Kosten, Laufzeiten | Ledger, `worker_usage_get`, `worker_history` |
| Master-Credits | überwiegend nicht gemeldet; ausdrücklich als unbekannt geführt, keine Umrechnung |

Auswertung: `go run ./tools/ab [-json] aufzeichnung.jsonl`. Das
Aufzeichnungsformat steht in [A/B](benchmarks/AB.md). Der Pilot und die
Hauptserie brauchen eine separate Freigabe des Betreibers; keine fiktiven
Einsparungen, keine Ableitung der Master-Ersparnis aus Worker-Tokenzahlen. Die
Tests A–E sind ausschließlich qualitative Akzeptanznachweise und ersetzen weder
diese Messung noch die quantitativen Zielwerte; tatsächliche
Codex-Credit-Einsparungen sind noch nicht nachgewiesen.
