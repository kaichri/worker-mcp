# Worker MCP v0.0.6 · Arbeitspaket B (W-P1-4..W-P1-6) — Implementierung und Qualifikation

**Stand 15.12.2026 · lokal qualifiziert, nicht produktiv.** Ausgangscommit `67cd936`.
Projektziel-Bereinigung `9f093b2`; Implementierung `662f372`; Nachbesserung aus der
unabhängigen Gegenprüfung `6d18c53`; Metadaten-Nachbesserung `3e2c696`; diese
Abschlussdokumentation im folgenden Commit. Verbindliche Quellen:
[Phase-5c-Nachprüfung](V0_0_6_PHASE5C_WORKER_REVIEW.md),
[AP-A-Bericht](V0_0_6_FINALE_REMEDIATION_REPORT.md),
[P2-Triage](V0_0_6_FINALE_P2_TRIAGE.md). Umgesetzt wurde ausschließlich Arbeitspaket B
(W-P1-4 bis W-P1-6). W-P1-7, W-P1-8 und Arbeitspaket C wurden nicht begonnen. Kein Push,
kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Worker-/Provider-Aufrufe.

## 1 · Ergebnis

| ID | Status | Kern der Korrektur | Nachweise |
|---|---|---|---|
| W-P1-4 Qualitätsprofil | **behoben** | `WORKER_PROFILE_QUALITY` ist im Routenmodus kein dynamisches Feld mehr: `config.Load` lehnt ein gesetztes Feld laut ab, `classifyKey`/`Apply` antworten mit `INVALID_FIELD` und Handlungsanweisung (keine Revision, kein Override, keine Datei, kein Audit-Ereignis). Ein geerbter Single-Provider-Override wird beim Start gezählt verworfen (`DroppedProfileQuality`), nicht wirksam und vom nächsten Apply mit `rejected_field_count` aus der Datei entfernt; kein Start-Sackgassen-Effekt. Single-Provider-Modus bleibt dynamisch wirksam. | `TestRoutesModeRejectsExplicitProfileQuality`, `TestRoutesModeRefusesProfileQualityPatch`, `TestLoadStartupDropsProfileQualityInRoutesMode`, `TestNextApplyCleansInheritedProfileQuality`, `TestProfileQualityStaysDynamicWithoutRoutes` |
| W-P1-5 Precheck/Execute | **behoben** | Pinned und dynamisch nutzen denselben Filter (`routeReasons`) in `SelectOrder` und `Suitability`: Qualität, Effort, Kontext, Outputlimit, frische negative Verfügbarkeit, Sperren und Cloud-Autorisierung. Pinned `SelectOrder` liefert bei jedem Reason `ErrNoRoute`; Status/Precheck/Execute stimmen überein. Die Kontextprüfung fragt lokal/OpenRouter über `ContextSizer.ContextRequirement` nach demselben serialisierten Payload und Overhead, den der Adapter vor dem Draht durchsetzt. `min_quality`/`data_class`-Ausschlüsse werden als Order-Violations markiert. Precheck bleibt geklemmt, ohne Inferenz. | `TestPinnedAndDynamicEligibilityAgree`, `TestPinnedSelectionAppliesTierFiltersAndFreshHealth`, `TestPinnedPrecheckAndExecuteAgree`, `TestContextEligibilityMatchesAdapterGuard`, `TestOrderViolationsMarkInvalidQualityAndDataClass`, angepasste `TestLocalOutputLimitBindsOrders`/`TestStatusAndProvidersAndConfig` |
| W-P1-6 Outputlimits | **behoben** | Nach dem Dispatch prüft der Service das konkrete Auftragslimit und das Routenlimit gegen die gemeldete Output-Tokenzahl (plus negative Tokens/Kosten/Credits); Adapter haben denselben Post-Dispatch-Guard. Fehlende Output-Usage wird `status:error`/`result_status:unconfirmed` mit Draft, nie `complete`. Vertragsverletzungen nie `complete`. Gültige gemeldete Tokens und Kosten werden auch bei Fehler/Unconfirmed einmalig gebucht; negative Werte werden verworfen und nie negativ gebucht (Quelle `unknown`). Kein Resend, keine Ersatzinferenz, keine Doppelbuchung. | `TestLocalRouteWithoutReportedUsageIsUnconfirmedAndBooked`, `TestLocalRouteReportingOverTheOrderLimitFailsAndBooksUsage`, `TestServiceGuardEnforcesOrderLimitForAnyProvider`, `TestServiceGuardEnforcesRouteCapabilityLimit`, `TestServiceGuardRejectsNegativeOutputTokens`, `TestNegativeInputTokensNeverCompleteOrBookNegative`, `TestNegativeCostAndCreditsAreSanitized`, `TestOpenRouterRouteReportingOverTheLimitFailsAndBooksUsage`, `TestUnconfirmedOutputStillBooksReportedCost`, `TestOutputUnverifiedKeepsTheClassificationOrder`, `TestEngineAnswerBeyondTheOrderLimitFails`, `TestEngineAnswerBeyondTheRouteOrOrderLimitFails` |

## 2 · Projektziel-Bereinigung

`ROADMAP.md`, `docs/DELEGATION.md` und `HANDOFF.md` verankern die verbindlichen Ziele:
Worker MCP dient primär der messbaren Reduktion des Codex-Credit-Verbrauchs bei
gleichbleibender Entwicklungsqualität; ChatGPT bleibt ein zusätzlicher Anwendungsfall.
Ausschließlich Codex und ChatGPT sind aktive Master-Clients; die verbindlichen
Delegationsanweisungen liegen nur in deren persönlichen Einstellungen. Keine
zusätzlichen Delegationspflichten in AGENTS.md, Skills, MCP-Server-Instructions oder
Tool-Beschreibungen; sachliche Werkzeugbeschreibungen, Sicherheitsregeln und
Ergebnisvalidierung bleiben. DeepSeek Harness, Qoder, Antigravity und OpenClaw benötigen
keine Worker-Client-Integration; Qoder und OpenRouter bleiben optionale Worker-Provider,
keine Master-Clients. OAuth-Erweiterung zurückgestellt; strikter Feature-Freeze für
v0.0.6. Wirtschaftliche Ziele: mindestens 20 % tatsächliche Codex-Credit-Einsparung, Ziel
35 %, ambitioniertes Ziel 50 %, keine relevante Qualitätsverschlechterung, möglichst kein
zusätzlicher manueller Aufwand, keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen.
Die bisherigen ChatGPT-Tests A–E belegen ausschließlich die qualitative Akzeptanz;
tatsächliche Einsparungen sind nicht nachgewiesen.

Die read-only-Prüfung der Bereinigung (Worker-Repo, CK-Repo `D:\mcp-server`, globale
Agenten-/Skill-Dateien; persönliche Einstellungen unverändert) fand keine
Delegationspflicht mehr in den Client-Kanälen. Die dabei gefundene Doku-Drift in
`README.md`, `ARCHITECTURE.md`, `DEPLOYMENT.md` und `docs/benchmarks/AB.md` wurde im
selben Arbeitspaket bereinigt; `internal/mcpx/instructions_test.go` pinnt leere
Server-Instructions. Offen bleiben nur das leere Verzeichnis `docs/integrations/` und der
historische [Phase-4-Bericht](V0_0_6_PHASE4_REPORT.md). `CHANGELOG.md` und `ROADMAP.md`
wurden auf den AP-A/AP-B-Stand nachgezogen.

## 3 · Änderungsvertrag (kompakt)

### W-P1-4 · `WORKER_PROFILE_QUALITY` im Routenmodus

- `internal/config/config.go`: `config.Load` lehnt ein gesetztes `WORKER_PROFILE_QUALITY`
  bei aktivem Routenmodus mit `ProfileQualityRoutesDetail` ab; im Single-Provider-Modus
  gilt weiter die bisherige Prüfung.
- `internal/admin/update.go` (`classifyKey`) und `apply.go`: der Schlüssel ist im
  Routenmodus kein Konfigurationsfeld dieses Servers; `Apply` liefert `INVALID_FIELD` mit
  der Handlungsanweisung, `WORKER_ROUTE_<NAME>_QUALITY` zu verwenden. Klassifikation
  passiert vor Datei/Audit/Versuch.
- `internal/admin/startup.go`, `admin.go`: ein geerbter Override wird beim Start gezählt
  verworfen und geloggt; der nächste Apply bereinigt die Datei und meldet
  `rejected_field_count`; gültige Fremdwerte bleiben.
- `internal/mcpx/admin_tools.go`: Tool-Beschreibung nennt Profilqualität ausdrücklich nur
  für den Single-Provider-Modus.

### W-P1-5 · Einheitliche Eignung

- `internal/pool/pool.go`: gemeinsame `routeReasons` für Pinned- und Dynamik-Selektion,
  Suitability, Status und Precheck; `SelectOrder` im Pinned-Zweig liefert bei Reasons > 0
  `ErrNoRoute`; `Suitability` setzt `Eligible`/`Selected` aus derselben Antwort.
- Kontext: `provider.ContextSizer`; lokaler Adapter und OpenRouter berechnen den Bedarf
  aus demselben serialisierten Payload und Overhead wie ihr Pre-Wire-Guard; Provider ohne
  Sizer behalten die konservative Byte-Schätzung als Fallback.
- `internal/admin/admin.go`: `orderViolations` markiert zusätzlich ungültige
  `min_quality` und nicht zulässige `data_class`-Werte; leere Felder bleiben Defaults.
- Die Precheck-Klemmung und der Verzicht auf Inferenz bleiben unverändert.

### W-P1-6 · Tatsächliche Outputlimits

- `internal/execute/service.go`: `usageContractViolation` prüft negative Input-, Output-
  und Reasoning-Tokens sowie negative Kosten/Credits und das Outputlimit
  `min(Auftrag, Route)`. Vertragsverletzungen laufen in den bestehenden Fehlerpfad
  (gemeldete Verbräuche werden gebucht, Antwort nie `complete`). `sanitizeProviderError`/
  `sanitizeUsage` entfernen negative Werte vor Buchung/Antwort; `sanitizeUsage` setzt die
  Quelle auf `unknown`. `classifyResult` stuft eine nutzbare Antwort ohne gemeldete
  Output-Tokens als `unconfirmed` mit Draft ein; `length`, unbekannter Finish, leerer
  Inhalt und ungültiges JSON behalten ihre Priorität. Das konkrete Auftragslimit wird
  zusätzlich zum Routenlimit geprüft.
- `internal/provider/local/local.go`, `internal/provider/openrouter/openrouter.go`:
  Post-Dispatch-Guard gegen `min(Auftrag, Route)` plus Negativwertprüfung; negative
  Input- und Output-Tokens werden als Vertragsverletzung abgelehnt; negative
  Reasoning-Breakdowns verwirft `provider.ReportedReasoning` zu `unknown` (F2″).
- Kein Retry, kein zweiter Versuch, kein Fallback; Duplikat-/Replay-Pfade senden nicht
  erneut. Verbrauch wird unabhängig von der Ergebnisqualität einmalig gebucht.

## 4 · RED-Nachweise auf `67cd936`

Unabhängige Reproduktion durch den Umsetzer und den Gegenprüfer im isolierten Clone.

| Probe | Ist auf `67cd936` |
|---|---|
| W-P1-4 `config.Load` Routen + QUALITY `low`/`standard`/`high` | `err=<nil>`; Wert wird still überschrieben |
| W-P1-4 Routen-Apply `QUALITY=low` | `Status:ok`, `Revision:1`, `Applied:[WORKER_PROFILE_QUALITY]`, Override/Datei/Audit geschrieben, effektiv bleibt die Pool-Qualität |
| W-P1-4 geerbter Override | bleibt in `Overrides`, `DroppedProfileQuality=0`, nächster Apply `rejected=0`, Datei behält `QUALITY=low` |
| W-P1-5 Pinned `min_quality`/Effort/Kontext/Output | Status/Precheck `eligible=true selected=true reasons=[]`; Execute lehnt mit `NO_ELIGIBLE_MODEL`/`VALIDATION_FAILED`/`PROVIDER_INVALID_REQUEST` (0 Chats) ab |
| W-P1-5 Near-Boundary-Kontext (lokal 700/1024, OR 1300/2048) | Precheck eligible/selected; Execute `PROVIDER_INVALID_REQUEST`, `not_sent`, 0 Chats |
| W-P1-6 Lokal 5@2048, Engine 12 (Lead-Probe 8) | `status=ok/result_status=complete`, `result="42"`, `output_tokens=12`, `booked/completed` |
| W-P1-6 Lokal Route 5 ohne Usage (Lead-Probe 7) | `status=ok/result_status=complete`, `output_tokens=unknown` |
| W-P1-6 OpenRouter 12@5 / 2048@Order 5 | `ok/complete`, `output_tokens=12`, `booked/completed` |
| W-P1-6 Service-Provider 12@5, Route-Cap 5, negativ, Missing-Usage | `ok/complete`; negative Werte akzeptiert/gebucht; fehlende Usage ohne Unconfirmed |
| W-P1-5 `min_quality=ultra`/`data_class=business` | Status/Precheck eligible, Execute `VALIDATION_FAILED`/`DATA_CLASS_BLOCKED` |

## 5 · GREEN-Nachweise

- **Gezielt:** alle in Abschnitt 1 genannten Tests grün; zusätzlich die Anpassungen an
  `TestExecuteUnknownUsageKeepsTheBoundAndFlagsIt`, `TestInferReturnsOnlyTheAnswerOfAReasoningEngine`,
  `TestLocalOutputLimitBindsOrders`, `TestStatusAndProvidersAndConfig` sowie den
  Credit-/Local-Fixtures. `TestRuntimeSwapFailure…`, `TestCrashAtApplyTransactionBoundaries`,
  `TestFailedPersistenceNeverRecordsConfigApplied`, `TestAuditFailureAbortsTheApply`,
  `TestForeign…`, `TestReconciliation…` und die übrigen AP-A-Verträge bleiben grün.
- **Vollständige Go-Regression:** `go test ./... -count=1` → 23 Testpakete `ok`, 2 Pakete
  ohne Tests, Exit 0. `go vet ./...` ohne Befund; `gofmt -l .` leer (LF-Checkout).
- **Linux-Race-Suite im vorhandenen Docker-Target:** `docker build --target race -t
  worker-mcp:apb-race .` auf dem finalen Implementierungsstand → Exit 0; 22 Testpakete
  `ok`, 1 Paket ohne Tests, keine Race-Warnung; Image `sha256:5565f1f5…`, Laufzeit ca.
  65 s (längstes Paket `internal/provider/qoder` ca. 42 s). Das Dockerfile kopiert
  `cmd`/`internal`, daher enthält der Containerlauf 22 statt 23 Testpakete.
- **Unabhängige Gegenprüfung:** isolierter Clone, eigene Proben; Ergebnis und
  Restbefunde in [Gegenprüfung](V0_0_6_AP_B_COUNTER_CHECK.md). Kernaussage: GO für AP B
  auf `6d18c53`; F1 (Kontextgrenze) und F2 (negative Werte) bestätigt behoben; F2′ wurde
  anschließend mit `3e2c696` nachgezogen. Verbleibende P2/Info-Punkte: F1′
  (Precheck-Längenmodell ohne Task-Inhalt/Format), F2″ (negative Reasoning-Breakdowns
  werden auf `unknown` verworfen) und F5 (Altantworten vor AP B im Replay).

## 6 · Grenzen und verbleibende Release-Blocker

- **Arbeitspaket B:** GO. **Gesamtrelease v0.0.6:** weiter NO-GO, solange die
  außerhalb von AP B liegenden P1-Befunde **W-P1-7** (`worker_history` bei
  NULL-`duration_ms`) und **W-P1-8** (A/B-Wirtschaftlichkeitsbedingung) offen sind.
  Arbeitspaket C wurde nicht begonnen.
- **Bekannte P2/Info-Restpunkte:** F1′ (Status/Precheck kennen nur Task-/Kontextlängen,
  keinen Task-Inhalt und kein `format`; JSON-Escaping oder `format=json` kann nahe der
  Grenze erst im Adapter auffallen – kein Versand, keine Kosten); F2″ (negative
  Reasoning-Breakdowns werden von `ReportedReasoning` auf `unknown` verworfen, nicht als
  Vertragsverletzung abgelehnt); F5 (vor AP B gespeicherte `ok/complete`-Antworten ohne
  bestätigte Output-Usage werden beim Replay unverändert ausgeliefert; neue Aufträge sind
  abgedeckt; keine Migration von Altdaten); W-P2-7 (`MODELS` bei festem `MODEL`),
  W-P2-19 (Timeout-Klemmung) und die übrigen P2-Punkte laut Triage bleiben außerhalb von
  AP B.
- **Nicht ausgeführt:** Live-Cloud-/Qoder-Qualifikation, Deployment, NAS-Arbeit, Push,
  tatsächliche Codex-Credit-Messung. Qoder bleibt deaktiviert; vor Aktivierung sind
  Usage-Reporting und W-P2-8/9 zu prüfen. Mock mit `HasUsage=false` und Qoder ohne
  Token-Usage liefern jetzt `unconfirmed`, was der Vertragsregel entspricht.
- **Grenzen der Prüfung:** Die persönlichen ChatGPT-/Codex-Einstellungen wurden nicht
  gelesen oder verändert; die Dateiprüfung erfasst die globalen Agenten-/Skill-Dateien.
  Der Race-Lauf ist kein Unabhängigkeitsnachweis einzelner Pakete; die
  Gegenprüfung basiert auf Code, gezielten Proben und der Offline-Suite.

## 7 · Schlussentscheidung

**GO für Arbeitspaket B (W-P1-4..W-P1-6)** auf dem qualifizierten Stand
`662f372` + `6d18c53` + `3e2c696`. **NO-GO für den Gesamtrelease v0.0.6**, solange
W-P1-7 und W-P1-8 offen sind. Kein Deployment, kein Push, kein NAS-Eingriff.

**STOP.**
