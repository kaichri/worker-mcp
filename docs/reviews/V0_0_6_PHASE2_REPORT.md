# Implementierungsbericht v0.0.6 Phase 2 — Aktive Cloud-Delegation

Stand: 14.12.2026, Arbeitszweig, **nicht produktiv gesetzt**. Kein NAS-Eingriff,
kein Deployment, keine Cloud-Aktivierung, keine Live-Tests. Umfang gemäß
ROADMAP v0.0.6 „Aktive Nutzung, Cloud, Verwaltung, Gesamtqualifikation“,
beschränkt auf Phase 2 (aktive Delegation mit freigegebenen Cloud-Routen,
Reasoning je Auftrag, vollständiger Capability-Vertrag, Abnahme-Szenarien).

## Geliefert

### Zweistufige Pool-Auswahl (`internal/pool/pool.go`)

- Lokale Kandidaten gewinnen immer; Cloud-Kandidaten (Qoder, OpenRouter) kommen
  nur in Betracht, wenn der Auftrag `cloud_allowed` trägt und keine lokale
  Route passt. Filter (Qualität, Reasoning-Level, Kontextpassung,
  Ausgabegrenze, Verfügbarkeit, Ledger-Sperren) gelten in beiden Stufen
  gleich; Ordnung nach Priorität, Kostenrang, Name.
- Die Auswahl läuft genau einmal vor dem Dispatch. Nach einem gesendeten oder
  unklaren Auftrag gibt es keinen erneuten Auswahl- oder Fallback-Lauf.
- Nachweise: `TestSelectPrefersLocalBeforeCloud`,
  `TestSelectNeverUsesUnreleasedCloudRoutes`, `TestSelectAppliesCloudFilters`.

### Konfiguration (`internal/config/config.go`)

- `WORKER_PROVIDER=openrouter|qoder` im Einzelmodus; im Routenmodus sind die
  Kinds `openrouter` und `qoder` freischaltbar. Eine Cloud-Route bleibt
  standardmäßig deaktiviert (`ENABLED` fehlt → Route entfällt); die
  Aktivierung ist die ausdrückliche Betreiberfreigabe. Jeder Auftrag braucht
  zusätzlich `cloud_allowed` und eine erlaubte Datenklasse.
- Gemeinsame Builder `loadOpenRouter` und `loadQoder` für Einzel- und
  Routenmodus (`WORKER_OR_*` bzw. `WORKER_ROUTE_<N>_OR_*` /
  `..._QODER_*`); der Pool-Effort-Verbund umfasst die OpenRouter-Freigaben.
- Nachweis: `TestRoutesModeDefaultsCloudRoutesToDisabled`.

### Adapter und Verdrahtung

- Reasoning je Auftrag wird an allen Stellen gegen Allowlists geprüft:
  Policy-Profil → Pool-Filter (`SupportsEffort`) → Adapter
  (`internal/provider/openrouter/openrouter.go`,
  `internal/provider/qoderclient/client.go`,
  `internal/provider/qoder/qoder.go`). Ohne Auftragseffort gilt der gepinnte
  Routenwert.
- Capability-Vertrag vollständig belegt: Finish-Reasons, `ContextTokens`,
  `MaxOutputTokens`, `ReasoningEfforts`; OpenRouter lehnt Aufträge jenseits
  von Kontext und Output-Limit vor dem Versand ab (scope `context`/`output`);
  `UnknownList` ersetzt die hartcodierte Liste.
- OpenRouter bestätigt den Subprovider aus der Antwort (normierter Vergleich,
  Opt-out `VERIFY_SUBPROVIDER=false`); qoderclient prüft im Handshake
  zusätzlich die gemeldete Effort-Liste und verifiziert die Identität vor
  jedem Auftrag erneut.
- `cmd/worker-mcp/main.go` baut gepinnte Profile je Route und verdrahtet den
  Pool als `Selector` des Execute-Service.

### Abnahme-Szenarien (`internal/execute/cloud_scenarios_test.go`)

11 Szenarien über den echten Execute-Service mit Pool-Selector: lokal
bevorzugt, Priorität und Kostenrang, PC-aus autorisiert Cloud, Cloud ohne
`cloud_allowed` nie, Qoder vor OpenRouter nach Priorität, Kontingent
erschöpft (kein Fallback, Replay `UNRESOLVED_BILLING`), OpenRouter mit
USD-Abrechnung, alles unavailable (0 Versuche), unklarer Dispatch mit
Replay-Schutz, keine Doppelbuchung nach Fehlversuch, kein Fallback nach
Dispatch bei lokalem Fehler.

## Qoder: Credit- und Kontingentprüfung — tatsächlicher Stand

- Kreditgrenzen sind reine Konfigurationssache. Eine Qoder-Route wird ohne
  `WORKER_REQUEST_LIMIT_CREDITS` und `WORKER_MONTH_LIMIT_CREDITS` gar nicht
  angenommen; `WORKER_QODER_CREDIT_BOUND` muss unterhalb des Auftragslimits
  liegen, das Monatslimit oberhalb davon. Ohne diese Grenzen: kein Auftrag.
- `Estimate` reserviert die vom Adapter im Handshake gemeldete
  `CreditBoundNano` als lokale Reservierung. Die Reservierung ist ausdrücklich
  **keine Anbietergarantie**: die Runtime erzwingt selbst keine Kostenober-
  grenze (`Enforced: false`, Basis „operator-configured reservation per
  order, not a provider guarantee“). Der harte Rahmen ist die Ein-Turn-Laufzeit
  mit Output-Limit, nicht der Creditwert.
- `Quota` gibt es nicht: `Quota()` antwortet mit `QUOTA_UNVERIFIED` scope
  `credits` („no headless quota interface“). Der Execute-Service behandelt
  das nie als unbegrenzt — die Antwort trägt die Unsicherheit
  „quota: not retrievable, the local credit limit is the only bound“, und die
  lokalen Limits bleiben die einzige Schranke.
- Vor dem Versand bucht `Ledger.Reserve` mit `BoundNanoCredits`,
  `RequestLimitNanoCredits` und `MonthLimitNanoCredits`; Überschreitung des
  Auftrags- oder Monatslimits endet mit `BUDGET_EXCEEDED` (scope `request`
  bzw. `month`), ohne dass etwas gesendet wird.
- Gebucht wird nach dem Lauf nur, was die Runtime meldet
  (`usage.credits` mit `source`, `rounds`, `incomplete`). Ohne Meldung bleibt
  die Reservierung gebunden („credits: unknown, reservation stays bound“).
  Eine Meldung oberhalb der Reservierung wird als Overrun gebucht, als
  Unsicherheit vermerkt und sperrt die Route.

## OpenRouter: Kostenlimits, Budgetreservierung und Abrechnung

- Einheitenreinheit: eine OpenRouter-Route rechnet ausschließlich in USD.
  Vermischung wird abgelehnt („usd and credits must not be mixed“); ein
  Auftrag mit `budget.usd` auf einer Kreditroute wird abgelehnt, statt
  stille eine andere Einheit abzurechnen.
- Kostenobergrenze vor dem Versand: serialisierte Request-Bytes plus
  `INPUT_OVERHEAD_TOKENS` (Minimum 32, Standard 64) als Input-Bound,
  `MaxOutputTokens` plus `REASONING_OUTPUT_BOUND` als Output-Bound, multipliziert
  mit den konfigurierten Preisen (`PRICE_INPUT_NANO_PER_MTOK`,
  `PRICE_OUTPUT_NANO_PER_MTOK`, `PRICE_REQUEST_NANO`). Unterhalb des
  Overhead-Minimums gibt es keinen erzwingbaren Bound — der Auftrag wird mit
  `BUDGET_UNVERIFIED` abgelehnt, nicht mit Schätzung gefahren.
- Erzwingung im Request selbst: `require_parameters` ist gepinnt, `max_price`
  setzt die konfigurierten Preise durch, `max_completion_tokens` begrenzt die
  Ausgabe. Ein POST, kein Retry, kein Fallback.
- Budgetreservierung im Ledger (`BoundNano`, `RequestLimitNano`,
  `MonthLimitNano`) vor jeder weiteren Prüfung; Duplikate, Mismatches,
  Routensperren und Limitüberschreitungen werden dort entschieden.
- Kontingentprüfung vor dem Versand: `GET /key` akzeptiert nur einen
  Inferenz-Key mit endlichem Limit; `Remaining` und `EffectiveBudget`
  begrenzen gemeinsam. Verfügbarmittlung unterhalb des Bounds endet mit
  `BUDGET_EXCEEDED` scope `key`, ohne Versand. Management-Key, fehlendes
  Limit, 401/403/429 und 5xx werden als eigene Fehlerklassen abgelehnt, die
  Reservierung freigegeben.
- Abrechnung: die gemeldeten Kosten (`usage.cost`, Quelle „reported“) werden
  gebucht und als `cost_usd` mit `reserved_usd` ausgewiesen. Oberhalb des
  Bounds: Overrun-Vermerk und Routensperre. Fehlende Kostenmeldung:
  „cost: unknown, reservation stays bound“.

## Qoder-Runtime-Isolation und Schutz vor rekursiver Delegation

- Genau ein Runtime-Prozess je Auftrag: gepinntes CLI mit
  `CLI_SHA256`/`SETTINGS_SHA256`-Prüfung, Auftrag per stdin, Argumente
  enthalten `--reasoning-effort` und das Output-Limit.
- Deny-by-default-Umgebung: der Prozess erbt nichts. `env` setzt genau eine
  feste Liste — eingeschränktes `PATH`, eigene `HOME`/XDG-Verzeichnisse je
  Auftrag, `QODER_CONFIG_DIR`, `QODER_PERMISSION_MODE=dont_ask`,
  `QODER_FEATURE_WORKFLOWS_DISABLE=1` und das Token. Server-Umgebung und
  Zugangsdaten des Betreibers sind nicht sichtbar.
- Prozessgruppe und Begrenzungen: SIGTERM → Gnadenfrist → SIGKILL auf den
  ganzen Baum; Registrierung vor der Nutzung, damit Shutdown keinen halb
  gestarteten Prozess sieht; Adapter-Close terminiert Laufende. `ResultTimeout`,
  `CleanupTimeout`, `KillGrace`, `MaxStdoutBytes` und `MaxResultBytes` enden
  in definierten Fehlerklassen, nie in einem hängenden Prozess.
- Validate ist deny-by-default: Token im Output (`UNEXPECTED_ACTION` scope
  `secret`), Permission-Denials, mehr als eine Runde, falsche
  Modellidentität (init, model_usage, assistant), nicht-`success`-Subtyp und
  Ergebnis jenseits des Output-Limits führen zur Ablehnung. Ein Lauf ist ein
  Ein-Turn-Lauf ohne Werkzeuggebrauch über die erste Antwort hinaus.
- Variante B (qoderclient): Unix-Domain-Socket im dedizierten Netz
  `ck-worker-internal`, einziger Scope `worker:execute`, keine öffentliche
  Adresse; Handshake prüft Modell, Modell-ID, CLI-/Settings-Hash, Efforts und
  Credit-Bound, vor jedem Auftrag erneut.
- Rekursionsschutz: die MCP-Oberfläche des Workers stellt genau ein Werkzeug
  bereit (`worker_execute`, `internal/mcpx/server.go`). Die Adapter besitzen
  keinerlei Werkzeug, Klienten oder Route, um selbst Aufträge an den Worker
  oder Dritte zu senden; ein Worker-Auftrag kann keinen weiteren
  `worker_execute`-Aufruf auslösen. Ergebnisse werden nie weiterdelegiert:
  Auswahl einmal vor dem Dispatch, danach kein Fallback und kein zweiter
  Versand; die Antwort geht nur an den aufrufenden Klienten zurück.

## Verhalten bei erschöpften Credits und unbekannten Kontingenten

- **Vor dem Versand erkannt** (Key-Limit unterhalb des Bounds, konfigurierte
  Grenzen überschritten): Ablehnung mit `BUDGET_EXCEEDED`, Reservierung
  freigegeben, nichts gesendet, nichts gebucht.
- **Während des Laufs gemeldet** (Runtime-Phrasen wie „insufficient credits“,
  „quota exceeded“ → `BUDGET_BLOCKED` scope `credits`, `Sent: true`): der
  Auftrag ist möglicherweise gesendet und die Abrechnung unklar. Der Status
  bleibt `StateHeld`, die Antwort trägt `ProviderDispatch: "possibly_sent"`,
  `attempts: 1`, keinen Fallback und keinen zweiten Versuch. Ein Replay
  endet mit `UNRESOLVED_BILLING` („billing unresolved, no automatic
  resend“), `ProviderDispatch: "unknown"`; die Auflösung ist eine
  Betreiberentscheid, kein Automatismus.
- **Fehlgeschlagener Auftrag mit gemeldeten Credits**: die Meldung wird
  gebucht, der Auftrag bleibt failed („credits booked although the order
  failed“); ohne Meldung bleibt die Reservierung gebunden. Doppelbuchung ist
  ausgeschlossen: der Ledger bucht je Attempt genau einmal
  (`TestScenarioNoDoubleBookingAfterFailure`).
- **Unbekanntes Kontingent** (qoderclient ohne Kopfloseschnittstelle): wird
  nie als unbegrenzt behandelt — Unsicherheitsvermerk in der Antwort, lokale
  Limits bleiben die einzige Schranke. OpenRouter-Quota-Fehler vor dem
  Versand geben die Reservierung mit dem Provider-Code frei.

## Noch offene Sicherheits- und Live-Qualifikationen

- **Keine Live-Qualifikation der Cloud-Routen.** Alle Nachweise sind offline
  (Stubs, Container-Suite). Der erste echte Qoder-Lauf und der erste echte
  OpenRouter-Call stehen aus; Vorbereitung unten, Ausführung braucht einen
  eigenen Auftrag.
- **Egress-Nachweis** aus v0.0.2 (Stufe B, isolierter Adaptercontainer) ist
  weiter ausständig; für den Kernprozess-Qoder-Adapter existiert kein
  Egress-Nachweis.
- **Basalt**: der mehrdeutige Abschlussgrund `stop` ist implementiert
  (Phase 1), aber nicht live an einer echten Engine bestätigt.
- **Provider-Capability-Vertrag**: Kontext- und Output-Grenzen der
  Cloud-Routen sind operator-konfiguriert (`CONTEXT_TOKENS`,
  `MAX_OUTPUT_TOKENS`), keine Live-Bestätigung der Herstellerwerte; der
  Vertrag ist als Inhalt von v0.0.6 benannt.
- **Subprovider-Verifikation**: offline gegen Fixture geprüft; das live
  gemeldete Anzeigeformat ist noch nicht bestätigt.
- **Kreditmeldungen der Qoder-Runtime** (`source`, `rounds`, `incomplete`)
  sind offline definiert, live noch nicht beobachtet.
- **Variante B live**: nur `ck-worker-internal`, kein neuer Port, keine
  öffentliche Adresse — nach dem Deployment von außen zu verifizieren.
- **Betriebsreste aus v0.0.5**: Token-Rotation vor dem 12. Januar 2027 und
  die 24-Stunden-Beobachtung unter Nachbarlast.

## Vorbereitete minimale Live-Tests (nicht ausgeführt)

Beide Tests sind Einzeltests im Einzelprovider-Modus gegen die lokale
Binärdatei. Gemeinsame Regeln: genau ein Auftrag, synthetische Datenklasse
`synthetic`, `cloud_allowed: true`, `max_output_tokens: 32`,
`timeout_ms: 60000`, kein Retry — jeder nicht erwartete Fehlercode beendet
den Test. Zugangsdaten bleiben in lokalen Dateien des Betreibers und gehen
nicht in Git.

### Qoder (Variante B, qoderclient)

- Umgebung: `WORKER_PROVIDER=qoder`, `WORKER_QODER_ENABLED=true`,
  `WORKER_QODER_SOCKET`, `WORKER_QODER_SECRET_FILE`, `WORKER_QODER_MODEL`,
  `WORKER_QODER_MODEL_ID`, `WORKER_QODER_CLI_SHA256`,
  `WORKER_QODER_SETTINGS_SHA256`, `WORKER_QODER_EFFORT` (gepinnt),
  `WORKER_QODER_MAX_OUTPUT_TOKENS=32`,
  `WORKER_REQUEST_LIMIT_CREDITS=0.005`, `WORKER_MONTH_LIMIT_CREDITS=0.005`,
  `WORKER_QODER_CREDIT_BOUND=0.004` (Werte in Credits; Nano-Umrechnung durch
  die Konfiguration).
- Ablauf: Server starten → Health und `tools/list` prüfen → Probe muss den
  Handshake bestätigen (Modell, Hashes, Efforts, Credit-Bound) → genau einen
  `worker_execute`-Auftrag senden (`task`: „Antworte mit genau dem Wort:
  bereit.“, ohne `reasoning_effort` → gepinnter Effort) → Antwort prüfen →
  dieselbe `request_id` erneut senden → Server stoppen.
- Erwartungen: `status: ok`, `provider: qoder`, Modellidentität wie
  konfiguriert, `usage.credits` mit Quelle und Reservierung, Unsicherheit
  „quota: not retrievable, the local credit limit is the only bound“,
  Replay liefert identische Antwort mit `duplicate: true`.
- Kostenrahmen: ein Ein-Turn-Lauf mit 32 Output-Tokens bei gepinntem Effort;
  lokal reservierte Obergrenze 0,004 Credit je Auftrag und 0,005 Credit im
  Monat. Die Runtime erzwingt selbst kein Cost-Cap — der finanzielle
  Restrahmen ist die Differenz zwischen tatsächlicher Laufzeitabrechnung und
  Reservierung; Überlauf wird gebucht, vermerkt und sperrt die Route.

### OpenRouter

- Umgebung: `WORKER_PROVIDER=openrouter`, `WORKER_OR_API_KEY_FILE` (lokale
  Datei), `WORKER_OR_MODEL` und `WORKER_OR_SUBPROVIDER` (gepinnt),
  `WORKER_OR_PRICE_INPUT_NANO_PER_MTOK` / `..._OUTPUT_...` /
  `..._PRICE_REQUEST_NANO` von der Modellseite,
  `WORKER_OR_INPUT_OVERHEAD_TOKENS=64`, `WORKER_OR_CONTEXT_TOKENS` und
  `WORKER_OR_MAX_OUTPUT_TOKENS=32` vom Modellblatt, `CALL_TIMEOUT_MS=30000`,
  `WORKER_REQUEST_LIMIT_USD=0.01`, `WORKER_MONTH_LIMIT_USD=0.05`. Kein
  `REASONING_EFFORT` und keine `ALLOWED_REASONING_EFFORTS` im ersten Test —
  der Reasoning-Bind bleibt außen vor.
- Ablauf: Server starten → Preflight `GET /key` muss einen Inferenz-Key mit
  endlichem Limit melden → genau einen Auftrag senden (wie oben, ohne
  `budget`) → Antwort prüfen → Replay → Server stoppen.
- Erwartungen: `status: ok`, `subprovider` identisch mit der Konfiguration
  (Verifikation aktiv), `cost_usd` mit Quelle „reported“ und `reserved_usd`
  gleich dem Bound, `attempts: 1`, Finish `stop` → `distinct`, Replay
  identisch.
- Kostenrahmen: ein POST mit `max_completion_tokens=32` und auf die
  konfigurierten Preise gepinntem `max_price`, kein Retry und kein Fallback.
  Harte Obergrenze ist der Bound (Request-Bytes + 32 Output-Tokens +
  Request-Preis) sowie die lokalen Limits; meldet der Anbieter mehr, wird
  der Overrun vermerkt und die Route gesperrt.

## Teststand

- Windows-Suite: 21 Pakete, 356 Top-Level-Tests (707 mit Subtests), 0 Fehler.
- Race-Suite im Linux-Container (`golang:1.27.4-alpine`, `-race -count=1`):
  alle 18 Testpakete grün. Der einzige Race-Befund betraf einen Testzugriff
  in `TestSelectAppliesCloudFilters` (ungeschützte Map im Test), nicht den
  Produktionscode; behoben mit mutex-geschütztem `blockMap.clear()`.
