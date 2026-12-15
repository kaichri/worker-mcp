# Worker MCP v0.0.6 · Unabhängige Gegenprüfung Arbeitspaket B (W-P1-4..W-P1-6)

Datum: 15.12.2026. Gegenstand: die lokalen Commits `662f372` (Implementierung AP B),
`6d18c53` (Nachbesserung F1/F2) und `3e2c696` (Nachbesserung F2′) gegen den
Ausgangsstand `67cd936` und die [Projektziel-Bereinigung `9f093b2`](../DELEGATION.md).
Verbindliche Quellen: [Phase-5c-Nachprüfung](V0_0_6_PHASE5C_WORKER_REVIEW.md),
[AP-A-Bericht](V0_0_6_FINALE_REMEDIATION_REPORT.md),
[P2-Triage](V0_0_6_FINALE_P2_TRIAGE.md). Geprüft wurde der tatsächliche Code in
isolierten Klonen (LF-Checkout, gemeinsame Test-Helfer), nicht der Abschlussbericht.
Keine Änderung am Hauptcheckout, kein Commit, kein Push, keine Netz-/NAS-/Provider-Aufrufe
(nur Loopback-Stubs; Suite mit Blackhole-Proxy), kein Docker, keine `-race`-Aussage.

**Entscheidung: GO für Arbeitspaket B auf `3e2c696`.** Die zugewiesenen P1-Kernfälle
W-P1-4 (Profilqualität im Routenmodus), W-P1-5 (gepinnte Eignung/Precheck gegen Execute)
und W-P1-6 (tatsächliche Outputlimits, fehlende Usage, Abrechnung) sind reproduzierbar
behoben. Die ursprünglich gefundenen Restbefunde F1 (Kontextgrenze) und F2 (negative
Werte) wurden mit `6d18c53`, F2′ (Kosten-/Credit-Quelle) mit `3e2c696` behoben und im
Clone bestätigt. Keine P0- oder neue P1-Regression; AP-A-Verträge, Offline-Suite,
`go vet` und `gofmt` grün. **Der Gesamtrelease v0.0.6 bleibt unabhängig davon NO-GO**,
solange die außerhalb von AP B liegenden P1-Befunde W-P1-7 und W-P1-8 offen sind.

## 1 · Befunde

| ID | Schwere | Status | Befund | Nachweis |
|---|---|---|---|---|
| F1 | P1 (AP-B-Rest) | **behoben in `6d18c53`, bestätigt** | Pool-Kontextschätzung (`len(task)+len(context)+64+maxOutput`) unterschätzte den serialisierten Adapter-Payload; Status/Precheck meldeten near-boundary Orders `eligible/selected=true`, Execute lehnte mit `PROVIDER_INVALID_REQUEST` ab. Reproduziert lokal 700/1024 (pinned+dynamisch) und OpenRouter 1300/2048. | `pool.go` `contextFits`/`ContextSizer`; `TestContextEligibilityMatchesAdapterGuard`; GREEN: ineligible `reasons=[context]`, Execute `NO_ELIGIBLE_MODEL`, `not_sent`, 0 Chats/Posts; Kontrollen 600/1024 bzw. 900/2048 `sent` mit 1 Chat/Post. |
| F2 | P2 (AP-B-rest) | **behoben in `6d18c53`, bestätigt** | Negative Input-Tokens wurden akzeptiert; negative Output-Tokens wurden als Negativwert gebucht; negative Kosten/Credits nicht geprüft. | `Usage.NegativeTokenField`, Adapter-/Service-Guard, `sanitizeUsage`; negative Input/Output/Reasoning/Kosten/Credits → Fehler, negatives Feld entfernt, gültige Felder/Kosten gebucht, keine negativen Ledger-Werte, 1 Call, Replay ohne Resend. |
| F2′ | P2 (Metadaten) | **behoben in `3e2c696`, bestätigt** | Nach Verwerfen negativer Kosten/Credits blieb `cost_source="reported"` ohne Betrag. | `3e2c696` setzt die Quelle auf `unknown`; Probe: `cost_source="unknown"`, `reported_nano=NULL`, `held/unresolved`, Monat gebunden; `TestNegativeCostAndCreditsAreSanitized` 2/2 grün. |
| F1′ | P2 (Grenze) | offen, dokumentiert | Status/Precheck kennen nur Task-/Kontextlängen, keinen Inhalt und kein `format`; JSON-Escaping oder `format=json` kann eine Grenzorder erst im Adapter scheitern lassen (kein Versand, keine Kosten). | Repro: `format=json`, Task 570 B, Limit 64, Kontext 1024 → Precheck eligible, Execute `NO_ELIGIBLE_MODEL`, 0 Chats; Task aus 600 `"`-Zeichen analog. |
| F2″ | Info | offen, dokumentiert | Negative `reasoning_tokens` im Provider-Breakdown werden von `provider.ReportedReasoning` auf `unknown` verworfen; die Antwort bleibt bei sonst gültiger Usage `complete`. Service-Ebene/Adapters mit negativem `Usage.ReasoningTokens` lehnen dagegen ab. | `provider.go` `ReportedReasoning`; kein negativer Wert gebucht; Claim im Bericht präzisiert. |
| F5 | P2/Info | offen, dokumentiert | Vor AP B gespeicherte `ok/complete`-Antworten ohne bestätigte/saubere Output-Usage werden beim Replay unverändert ausgeliefert; neue Aufträge sind abgedeckt, Altdaten nicht migriert. | Code-Inspektion `replay`; keine Migration in AP B. |
| F3/F4 | P2 | außerhalb AP B | W-P2-2-Reste (`max_output_tokens=0`, leeres `reasoning_effort`) und W-P2-7 (`MODELS` bei festem `MODEL`) bleiben wie in der Triage `später/v0.0.7`; `min_quality`/`data_class` sind geschlossen. | F3: Status/Precheck eligible vs. Execute `VALIDATION_FAILED`; F4: `ConfigGet.Models=[u2 u3]`, Payload bleibt `unit-1`. |
| Doku | P2 (vor Abschluss) | behoben/offen | Auf `662f372` widersprach `ARCHITECTURE.md` (Header-Pfad) dem Deployment; `AB.md` nannte Creditbelastung als Primärgröße, obwohl der Auswerter über Master-Tokens gate't; HANDOFF-Commitzahl/Status, ROADMAP-Status und CHANGELOG fehlten. | Im Abschluss-Doku-Commit korrigiert (CK-MCP-Pfad in `ARCHITECTURE.md`, Credit-Auswertung in `AB.md` qualifiziert, ROADMAP/HANDOFF/CHANGELOG nachgezogen). |

## 2 · Unabhängige RED/GREEN-Nachweise (`67cd936` → `662f372`/`6d18c53`/`3e2c696`)

| Probe | RED `67cd936` | GREEN |
|---|---|---|
| Routen + `WORKER_PROFILE_QUALITY` `low`/`standard`/`high` | `config.Load` `err=<nil>` | `config: WORKER_PROFILE_QUALITY is not used in routes mode; …` |
| Routen-Apply `QUALITY=low` | `err=<nil>`, `Status:ok`, Revision 1, Override/Datei/Audit, effektiv unverändert | `INVALID_FIELD`, keine Revision, keine Override/Datei/Audit, effektiv unverändert |
| Geerbter Single-Provider-Override | bleibt in `Overrides`/Datei, `DroppedProfileQuality=0`, nächster Apply `rejected=0` | `dropped_profile_quality=1`, nicht wirksam, nächster Apply `rejected=1`, Datei bereinigt |
| Pinned Eignung (Qualität/Effort/Kontext/Output) | Status/Precheck `eligible/selected`, Reasons `[]`; Execute lehnt ab | ineligible mit passendem Reason; Execute `NO_ELIGIBLE_MODEL`/`VALIDATION_FAILED`, `not_sent`, 0 Chats |
| Pinned vs. dynamische Pool-Matrix | Pinned `eligible/selected`, dynamisch ineligible | beide ineligible mit identischen Reasons; Kontrolle beide selektiert |
| Lokal Route 5 ohne Usage (Lead-Probe 7) | `ok/complete`, `output_tokens=unknown` | `error/unconfirmed`, Draft, `output_tokens=unknown`, `booked/failed`, 1 Chat, Replay ohne Resend |
| Lokal 5@2048, Engine 12 (Lead-Probe 8) | `ok/complete`, `output_tokens=12` | `error`, `PROVIDER_INVALID_RESPONSE`, 12 Tokens gebucht, `booked/failed`, 1 Chat, Replay ohne Resend |
| OpenRouter 12@5 / 2048@Order 5 | `ok/complete`, 12 Tokens, `booked/completed` | `error`, 12 Tokens + Kosten einmal gebucht, 1 POST/1 Key, Replay ohne Resend |
| OpenRouter ohne Completion, Kosten gemeldet | `ok/complete`, Kosten gebucht | `error/unconfirmed`, Draft, `output=NULL`, Kosten gebucht |
| Missing Usage + unbekannte Kosten | `ok/complete` | `error`, `held`, Replay `UNRESOLVED_BILLING`, 1 Call |
| Negative Input-/Output-/Kosten-/Credit-Werte | akzeptiert bzw. negativ gebucht | Fehler, negatives Feld entfernt, gültige Felder/Kosten gebucht, keine negativen Ledger-Werte |
| Kontextgrenze lokal 700/1024, OR 1300/2048 | (auf `662f372`) Precheck eligible, Execute `PROVIDER_INVALID_REQUEST`, 0 Chats | (ab `6d18c53`) ineligible `reasons=[context]`; Execute `NO_ELIGIBLE_MODEL`, `not_sent`, 0 Chats/Posts |

Klassifikationsreihenfolge bestätigt: `length` → `truncated` (auch ohne Usage),
unbekannter Finish → `unconfirmed`, leer → `invalid`, ungültiges JSON → `invalid`,
nutzbare Antwort ohne Usage → `unconfirmed`/Draft. In allen Fällen genau ein
Chat/POST/Call; Replay ohne erneute Anfrage oder Doppelbuchung.

## 3 · Bestätigte positive Nachweise

- **W-P1-4:** Routenmodus lehnt das Feld bei Laden und Patch laut ab; keine Seiteneffekte;
  geerbter Override wird gezählt verworfen und vom nächsten Apply bereinigt;
  Single-Provider-Modus unverändert wirksam.
- **W-P1-5:** Gemeinsamer Filter für Pinned/Dynamik/Suitability/Status/Precheck; Precheck
  bleibt bei 10-MB-Längen begrenzt (0 Chats, `task_length`/`context_length`); keine
  Inferenz; Kontrollaufträge selektieren und exekutieren.
- **W-P1-6:** Post-Dispatch-Guard für lokale, OpenRouter- und generische Provider;
  `min(Auftrag, Route)`; fehlende Output-Usage → `unconfirmed`; Vertragsverletzungen nie
  `complete`; Verbrauch einmalig gebucht, kein Resend/keine Ersatzinferenz.
- **AP-A/Invarianten:** Crash-/Recovery-/Audit-/Fremdkonfigurationstests,
  Schema-Sync, Replay/Duplicate/Unknown-Usage/Credit/Modellwechsel und die volle Suite
  grün.
- **Qualifikation `3e2c696`:** `go test ./... -count=1` → 23 Testpakete ok, 2 ohne Tests,
  Exit 0; `go vet ./...` Exit 0; `gofmt -l .` leer (LF-Checkout).
- **Delegationsbereinigung:** Worker- und CK-Repo sowie globale Agenten-/Skill-Dateien
  stichprobenartig geprüft; keine Delegationspflicht in den definierten Kanälen; die
  persönlichen ChatGPT-/Codex-Einstellungen wurden nicht gelesen/verändert
  (Verifikationsgrenze).

## 4 · Grenzen

- Keine `-race`-Wiederholung durch den Gegenprüfer; der Linux-Race-Lauf ist im
  [AP-B-Bericht](V0_0_6_AP_B_REPORT.md) durch den Lead belegt.
- Keine echte Cloud-/Qoder-Laufzeit, kein Deployment, keine NAS-Prüfung, keine
  persönlichen Einstellungen.
- F1′, F2″, F5 sowie W-P2-7/W-P2-19 und die übrigen P2-Punkte bleiben dokumentierte
  Restpunkte außerhalb des AP-B-Kerns. W-P1-7 und W-P1-8 blockieren den Gesamtrelease.

**STOP.**
