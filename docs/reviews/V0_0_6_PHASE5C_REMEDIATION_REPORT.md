# Worker MCP v0.0.6 – Remediation-Bericht zum 5c-Review

**Stand 15.12.2026 · lokal korrigiert, Testsuite grün (Windows und Linux-Race-Lauf), Gegenproben wiederholt.** Grundlage ist der unveränderte [5c-Review](V0_0_6_PHASE5C_REPORT.md). Die Korrekturen liegen als lokale Arbeitskopie (27 geänderte Dateien, 2 neue Prüfundateien, noch kein Commit). Kein Push, kein Deployment, kein NAS-Zugriff, kein kostenpflichtiger Aufruf. Die formale Offline-Qualifikation der neuen Stufe steht aus (Abschnitt 5). Die Deployment-Voraussetzungen (F1, F2, F6, F7, F10, P0-2-CK-Seite, P0-4(1)/(2)) sind Codeänderungen außerhalb dieses Repositories bzw. Betreiberschritte und bleiben offen; ihre Behandlung steht am Ende.

## 1. Ergebnisüberblick

| ID | Befund | Status | Kern der Korrektur | Regressionstest |
| --- | --- | --- | --- | --- |
| F3 | Bestätigtes Output-Limit von 5 Tokens ließ 12 durch; Precheck ohne Grenzprüfung | FIXED | Routen-Output-Limit wird geladen, als `Capabilities().MaxOutputTokens` gemeldet, im Payload auf `min(req, routeLimit)` gedeckelt; `Suitability` und `Precheck` prüfen `max_output_tokens` und Größen gegen die Grenzen und lehnen strukturiert ab | `TestLocalOutputLimitBindsOrders`, `TestPrecheckRejectsOrderBeyondGlobalLimits`, `TestDynamicRouteFieldsAreEffectivelyRead`, `TestSuitabilityMirrorsTheSelection`, `TestSuitabilitySelectionAgreement` |
| F4 | Dynamische Preisänderung blieb wirkungslos (`OR_`-/`QODER_`-Schreibweisen) | FIXED | Feldinventar je Kind mit der exakten, vom Loader gelesenen Schlüsselform (`OR_`-Unterprefixedynamik, `QODER_`-Timeoutdynamik); jede Schreibweise, die der Loader nie liest, wird als `INVALID_FIELD` mit benannter wirksamer Form abgelehnt statt als Neustartfeld quittiert | `TestRouteFieldClassificationIsCanonical`, `TestDynamicRouteFieldsAreEffectivelyRead`, `TestApplyRefusesWrongFormRouteFields`, `TestDynamicPriceChangeReachesTheWire` |
| F5 + P1-3(a) | Konfigurationsänderung mit abgebrochenem Kontext ohne Audit-Ereignis | FIXED | `Apply` prüft `ctx.Err()` vor jeder Zustandsänderung (`CANCELLED`); Audit läuft mit eigenem, zeitbegrenzten Kontext vor der Zustandsänderung; Audit-Fehler bricht den Apply mit `AUDIT_FAILED` ab, statt still zu ändern; scheitert der Apply *nach* dem Audit (Persistenz oder Runtime-Tausch), dokumentiert ein kompensierendes `config_apply_failed`-Ereignis mit derselben Revision den Nicht-Commit | `TestCancelledContextChangesNothing`, `TestAuditFailureAbortsTheApply`, `TestFailedApplyIsNotRecordedAsApplied` |
| P1-3(b) | Fremder Override ging bei `Apply` verloren | FIXED | Die Override-Datei wird vor dem Merge geladen; fremde Schlüssel und deren Revision werden übernommen, die Revisionsprüfung bleibt der Nebenläufigkeits-Token | `TestForeignOverrideSurvivesTheApply`, `TestFileSaveDetectsConcurrentChange` |
| P1-3(c) | `LoadStartup` akzeptierte Dateiversion 99 und Neustart-/Geheimnis-Schlüssel | FIXED | Dateiversion wird beim Laden gegen die erwartete Version geprüft; der Start nimmt nur Laufzeit-applyierbare Schlüssel an und lehnt Neustartfelder (`WORKER_OR_API_KEY` u. a.) mit Fehler ab | `TestStartupRefusesForeignOverrideFile`, `TestStartupRefusesUnknownStoredKey` |
| P1-3(d) | `retireAfter` folgte nicht dem Timeoutwechsel; HTTP-`WriteTimeout` blieb am Startwert | FIXED | `Apply` setzt die Nachsorgefrist aus den neuen Grenzen neu; die Schreibfrist des MCP-Listeners folgt dem commitierten Maximum pro Anfrage über eine Middleware mit atomarem Wert (`http.NewResponseController.SetWriteDeadline`) — der ursprüngliche Entwurf (Feldmutation an `http.Server`) war selbst ein Data-Race und wurde vom Race-Detektor abgefangen; bestehende Verbindungen behalten ihre Frist, neue übernehmen den neuen Wert | `TestRetireGraceFollowsTheTimeoutChange`, `TestRetireGraceCoversMaxOrder`, `TestListenerTimeoutFollowsTheTimeoutChange`, `TestWriteDeadlineMarginFollowsTheCommittedTimeout`, `TestWriteDeadlineAdoptionAfterACommittedChange` |
| P1-3(e) | `finishShutdown` schloss den Startpool statt des aktuellen | FIXED | Der Shutdown fragt den aktuell gesetzten Pool ab (`admin.CurrentPool`) und schließt genau diesen | `TestFinishShutdownSettlesAnOrderThatWasAlreadySent` (angepasste Signatur) |
| P1-3(g) | DB-Ausfall nach Versand: unklare Buchung unsichtbar | FIXED | `settle` gibt den Fehler zurück; nach dem Versand wird eine nicht geschlossene Buchung als Unsicherheit in der Antwort benannt („billing not settled“) | `TestCreditOrderWithoutReportedCreditsKeepsTheReservation` (Pfad bleibt), neue Unsicherheitsaussage in der Antwort |
| P1-1 | Modellwechsel: Antwort eines anderen erlaubten Modells erschien als `complete` | FIXED | `provider.Result.ModelSwitched` markiert den Wechsel; `classifyResult` stuft `stop` eines gewechselten Modells auf `unconfirmed` mit Entwurf und Begründung ab | `TestEngineSwapBetweenProbeAndInfer` (erweitert), `TestSwitchedModelAnswerStaysUnconfirmed` |
| P0-4(3) | Namensmischung `worker_status`/`worker_precheck` in Master-Texten | FIXED | Server-Instructions und Tool-Beschreibung nennen den normalen Vorabcheck konsequent `worker_precheck` (Scope `worker:read`); `worker_status` bleibt der Admin-View | `TestInstructionsCarryDelegationStrategy`, `TestToolDescriptionCarriesDelegationGuidance` |
| P1-2(a) | Unbegrenzte Precheck-Längen (Speicher-DoS über lesenden Scope) | FIXED | Precheck- und Statusaufträge laufen durch dieselbe Größenvalidierung wie Execute-Aufträge; die Schema-Maxima der Order-Felder folgen der wirksamen Konfiguration | `TestPrecheckIsBoundedAndSeparatelyScoped`, `TestPrecheckSchemaBoundsSizes`, `TestPrecheckRejectsOrderBeyondGlobalLimits` |
| P1-2(e) | Gepinnte Route mit frisch fehlgeschlagener Probe oder aktiver Sperre wurde versprochen bzw. gewählt | FIXED | Die gepinnte Auflösung wertet frische Probezustände und Sperren wie die dynamische Stufe aus: `Suitability` meldet die Route ineligible mit Grund (`unavailable`/`blocked`), die gepinnte Auswahl verweigert statt zu reservieren; ein veralteter Negativzustand bleibt wählbar und wird per Auftrag verifiziert | `TestPinnedUnavailableRouteIsRefusedAndReported`, `TestSelectSkipsBlockedRoutes` (erweitert um Begründungsaussage), `TestStatusFillsCostRankAndBlocked` |
| P1-3(d) Schema | Nach Limitwechsel verhandelte Discovery einen veralteten Wert | FIXED | Der Schema-Sync-Rückruf erhält die Grenzen des commitierten Stands und ersetzt Order-, Precheck- und Statusschema | `TestSchemaFollowsDynamicLimitChange`, `TestExecuteSchemaResyncAfterConfigUpdate`, `TestPrecheckSchemaBoundsSizes` |
| F9 | A/B-Auswerter meldete wirtschaftliche Gültigkeit trotz abgelehnter B-Variante | FIXED | Wirtschaftliche Gültigkeit verlangt zusätzlich Akzeptanz auf B-Seite mindestens wie auf A-Seite und null fehlgeschlagene, abgebrochene oder abgelaufene Delegationen; Akzeptanz, Arbeiterergebnisse und Mittel stammen nur aus vollständigen Paaren; einzelne B-Datensätze sind eine getrennte Diagnose; der Text nennt den Grund | `TestRejectedBIsNotEconomicallyValid`, `TestUnpairedBChangesNoPairValues`, `TestAAControlYieldsExactlyZero` (unverändert 0 %) |
| R1 (Race-Detektor) | Retire-Goroutine las `retireAfter` ohne Mutex gegen parallelen Apply | FIXED | Frist wird bei Goroutine-Start unter dem Admin-Mutex gefasst | Race-Warnung `TestConcurrentUpdatesApplyBoth`, danach warnungsfrei; Suite mit `-race` grün |
| R2 (Race-Detektor) | Schreibfrist-Entwurf mutierte `http.Server.WriteTimeout` gegen ungesperrte Leser in net/http | FIXED | Schreibfrist pro Anfrage über Middleware und atomaren Wert (`http.NewResponseController.SetWriteDeadline`); Serverfeld bleibt beim Startwert | Race-Warnung im Adoptions-Nachweistest, danach warnungsfrei; Suite mit `-race` grün |

## 2. Klassifikation der Routenfelder im Detail

Die Feldinventare je Kind (`dynamicRouteFields` in `internal/admin/update.go`) sind jetzt vollständig aus dem Loader abgeleitet und in drei Kategorien geteilt:

- **Dynamisch** ist genau die Schlüsselform, die `config.Load` zur Laufzeit liest: bei lokal direkt unterm Routenpräfix, bei OpenRouter unter `OR_`, bei Qoder unter `QODER_` für die Timeouts.
- **Identität** sind die weiteren gelesenen Formen (Basis-URL, Modell, Netzpfad, Anmeldedaten, Qoder-Handshake) — Neustartfelder, niemals Laufzeitfelder.
- **Ungültig** ist jede andere Schreibweise: fehlendes Kind-Unterkennzeichen (`PRICE_INPUT_NANO_PER_MTOK` auf einer OpenRouter-Route), überzähliges (`OR_QUALITY`), fremdes (`OR_MODELS` auf einer lokalen Route) oder schlicht nie gelesenes Feld (`QODER_MAX_OUTPUT_TOKENS` wird als Identitätsform korrekt als Neustartfeld geführt, `QT_DIAL_TIMEOUT_MS` dagegen als `INVALID_FIELD` abgelehnt).

Damit ist kein akzeptiertes Feld mehr wirkungslos, und jede Ablehnung nennt die wirksame Form, wenn es sie gibt.

## 3. Prüfung nach der Korrektur

| Prüfung | Ergebnis |
| --- | --- |
| `go build ./...` | ohne Befund |
| `go vet ./...` | ohne Befund |
| `gofmt -l` | ohne Befund (zwei Arbeitskopie-Dateien mit CRLF-Zeilenenden auf LF normalisiert, Inhaltsänderung: keine) |
| `go test -count=1 ./...` (Windows) | 23 Pakete, 437 Prüfungen bestanden, 0 fehlgeschlagen, 5 übersprungen (Unix-abhängige Prozessprüfungen) |
| `go test -race -count=1 ./...` (Linux-Container, Go 1.27.5) | 23 Pakete, 442 Prüfungen bestanden (inklusive der 5 Unix-Prüfungen), 0 fehlgeschlagen, 0 Race-Warnungen |

Der erste Race-Lauf fand zwei echte Befunde, beide behoben und erneut gelaufen:

- **R1 — `retireAfter`-Goroutine:** Die Retire-Goroutine las `s.retireAfter` erst nach Freigabe des Admin-Mutex, während ein paralleler Apply die Frist neu schrieb (`apply.go`). Die Frist wird jetzt bei Goroutine-Start unter dem Mutex in eine lokale Kopie gefasst. Nachweis: Race-Warnung in `TestConcurrentUpdatesApplyBoth`, nach der Korrektur warnungsfrei.
- **R2 — Schreibfrist-Mutation:** Der ursprüngliche Entwurf der Schreibfrist-Nachführung schrieb `http.Server.WriteTimeout` im Apply-Pfad, während net/http-Verbindungsgoroutinen das Feld ungesperrt lesen — der Befund galt auch in Produktion, nicht nur im Test. Ersetzt durch die Middleware mit atomarem Wert (Zeile P1-3(d) oben). Nachweis: Race-Warnung im Adoptions-Nachweistest, nach der Korrektur warnungsfrei.

## 3a. Gegenproben des Betreibers (erneut ausgeführt)

| Gegenprobe | Nachweis | Ergebnis |
| --- | --- | --- |
| Tatsächlich wirksame dynamische Preisänderung | `TestDynamicPriceChangeReachesTheWire`: laufender Server über Stub-OpenRouter-Endpunkt, gepinnter Cloud-Auftrag; `provider.max_price` des gesendeten Payloads trägt vor dem Patch 1/2 USD pro MTok, nach dem commitierten Patch `OR_PRICE_INPUT_NANO_PER_MTOK=2e9` trägt der nächste Payload 2/2 — ohne Neustart | bestanden |
| Gepinnte Route frisch nicht verfügbar | `TestPinnedUnavailableRouteIsRefusedAndReported`: frisch fehlgeschlagene Probe ⇒ ineligible mit Grund `unavailable`, gepinnte Auswahl verweigert, Erholung macht wieder wählbar | bestanden |
| Gepinnte Route gesperrt | `TestSelectSkipsBlockedRoutes` (erweitert): gepinnte Auswahl verweigert (`ErrNoRoute`), `Suitability` meldet Grund `blocked`; Status-Sichtbarkeit über `TestStatusFillsCostRankAndBlocked` | bestanden |
| F3-Grenzfälle 5 gegen 12 | `TestLocalOutputLimitBindsOrders`: dynamischer Auftrag über dem Routenlimit ⇒ `NO_ELIGIBLE_MODEL`, `not_sent`, kein POST; gepinnter Auftrag ⇒ `PROVIDER_INVALID_REQUEST` vor dem Draht; Auftrag innerhalb ⇒ Payload trägt `max_tokens=5`; Retune auf 7 wirksam für den nächsten Auftrag | bestanden |
| Precheck-DoS-Grenze | `TestPrecheckRejectsOrderBeyondGlobalLimits`: `max_output_tokens=2049` (Maximum 2048), negative Werte, `task_length`/`context_length` 1.000.000 ⇒ alle Routen ineligible mit den Gründen der Auftragsablehnung; kein Input-Text synthetisiert | bestanden |
| Audit-Ehrlichkeit bei Scheitern nach dem Audit | `TestFailedApplyIsNotRecordedAsApplied`: Persistenz scheitert nach dem `config_applied`-Ereignis ⇒ kompensierendes `config_apply_failed` mit derselben Revision, `committed=false`, Stage `persistence`; Laufzeitstand unverändert | bestanden |
| Schreibfrist-Wirksamkeit | `TestWriteDeadlineAdoptionAfterACommittedChange` an echtem Listener: Antwort über der aktuellen Frist wird abgeschnitten, nach dem Erhöhen der Frist läuft eine Anfrage auf neuer Verbindung durch | bestanden |

## 4. Offen — außerhalb dieses Repositories oder Betreiberschritte

| ID | Befund | Ort | Nächster Schritt |
| --- | --- | --- | --- |
| P0-2 (CK-Seite) | `data_class="synthetic"` als Signaturdefault des Gateways | CK-Checkout `server.py:1279` | Default entfernen, sofern der Auftrag die Klasse nicht ausdrücklich setzt; Worker-Seite wehrt implizite Klassen bereits ab (`routePermissionViolation` verlangt `DataClassExplicit`) |
| P0-4(2) | Generischer Fehler nach Aufrufbeginn als `UNAVAILABLE`/`not_sent` | CK-Checkout `worker_admin.py:186–190` | Dispatch-Klassifikation an den Aufrufbeginn koppeln; worker-seitig bleibt der echte Dispatchzustand in der Antwort |
| P0-4(1) / F8 | Zwei Grants mit gleichem `sub`/`client_id` teilen Operatorrechte | CK-Checkout `listeners.py:206` | Identität um ein Grantmerkmal erweitern oder Admin bis zur Trennung gesperrt lassen; Betreiberentscheidung |
| F1 / F10 | Rezeptbindung und NAS-Verwaltungswechsel | `nas-admin/local_cli.py`, NAS-Seite | Kontrollierter Rezept-/Verwaltungswechsel mit Backup und Rückweg nach Betreiberfreigabe |
| F2 | CRLF-Abweichung der CK-Image-Dateien, fehlendes Revisionslabel | CK-Checkout, Build | Image aus Git-Blobs mit `eol=lf` bauen, OCI-Label setzen |
| F6 | Falsche CK-Image-ID im Rückweg-Rezept | `DEPLOYMENT.md` | Aktive IDs belegen und Doku korrigieren |
| F7 | 47 HIGH ohne Fix im CK-Scan | Risikoentscheidung | Betroffenheit je CVE dokumentieren, Filter begründen |
| P1-3(f) | Wartende Aufträge behalten alten Runtime-Stand | akzeptierte Grenze | Steht so in der Review-Matrix (Zeile 8); Schema-Sync ersetzt keine Neubewertung vor Versand |
| P1-3(g) Zusatz | Weitere kostenpflichtige Aufträge werden bei DB-Ausfall nicht gesperrt | Entscheidungsrest | Die unklare Buchung ist jetzt sichtbar; ob bei Ausfall des Ledgers neue Aufträge gesperrt werden, ist eine Betreiberentscheidung über die Verfügbarkeit |

## 5. Abgrenzung

Keine Prüfung entfernt, keine Grenze gelockert. Die Worker-seitige Cloud-Abweisung bleibt vollständig erhalten; Cloud-Routen bleiben gesperrt, bis der Herkunftsnachweis vorliegt. Die Qoder-Route bleibt deaktiviert. Der Commit und die Offline-Qualifikation der neuen Stufe stehen aus; bis dahin gilt der NO-GO-Stand des 5c-Reviews unverändert.
