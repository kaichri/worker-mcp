# Gezielte Nachprüfung der v0.0.1-Remediation · DeepSeek Flash

**Stand 13.12.2026 · unabhängige Zweitprüfung.** Grundlage sind der unveränderte [Review](V0_0_1_DEEPSEEK_REVIEW.md) (`ecd4674`), die Korrekturen in `c12f4f4` und die Betriebsdokumente in `952ec89` über der Basis `6c6919f`. Geprüft wurde der vollständige Diff `6c6919f..952ec89` (28 Dateien, +1987/−121). Keine Änderung am Anwendungscode, keine echten Provider-Aufrufe, kein Auslesen produktiver Zugangsdaten, keine NAS-Änderung, kein Commit, kein Push. Dieses Dokument ist die einzige erzeugte Datei.

## 1. Ergebnisüberblick

| Befund | Status | Kernbeleg |
| --- | --- | --- |
| H-1 | **CLOSED** | Siedlung in `settleCtx()` (5 s, `context.Background()`), `releaseUnsent` nur vor Übertragung, `Sent`-Flag konservativ, `held` ohne gespeicherte Antwort. Fünf Regressionstests scheitern nachweislich am alten Code und laufen am neuen grün. |
| H-2 | **CLOSED** | `go.mod` 1.27.5, Builder-Digest `116c17d8…` im erfolgreichen Pull/Build bestätigt, `go.sum` unverändert, `govulncheck` „No vulnerabilities found.“ |
| M-1 | **CLOSED** | Transportgrenze im Guard (120/60 s, 429 + `Retry-After`), Auftragsgrenze im Tool-Handler vor `Service.Execute` (10/60 s, `RATE_LIMITED` mit `retry_after_ms`). Tests und Containerwerte plausibel, hier per Test nachvollzogen. |
| M-2 | **CLOSED** | Bound zählt `json.Marshal`-Bytes der Nutzlast + Overhead, Default 64, erzwungenes Minimum 32, Startabbruch darunter, `BUDGET_UNVERIFIED` ohne verifizierbaren Bound, Ausweis als Reservierung. |
| M-3 | **CLOSED** | `unblock` verweigert bei `held` ohne `--force`, schreibt Audit-Eintrag, lässt Versuche und Reservierungen unangetastet (Test: 1.000.000 Nano unverändert). |
| M-4 | **CLOSED** | [Restore-Runbook](../runbooks/RESTORE.md) vollständig und mit dem Schreibrechte-Absatz korrekt; Befehlsfolge lokal nachvollziehbar. |
| L-1 bis L-8 | **CLOSED** | Je Befund ein grüner Regressionstest; siehe Abschnitt 2. |
| L-9 | **DEFERRED** | Vertretbar für Entwicklung und lokalen Betrieb; Entscheidung vor Produktion offen. |
| L-10 | **PARTIALLY CLOSED** | Für `synthetic`/`approved` dokumentiert und für lokales Dogfooding ausreichend; andere Klassen gesperrt; automatisierter Löschpfad fehlt (bewusst). |
| **N-1 (neu)** | **OPEN (Dokumentation)** | [Erste Delegation](../V0_0_1_FIRST_DELEGATION.md) prüft `verify`/`blocks` mit `:ro`-Mount; das schlägt reproduzierbar fehl. Vor dem ersten echten Aufruf zu korrigieren. |

## 2. Befunde im Detail

### H-1 · CLOSED

**Mechanik.** Jeder abschließende Ledger-Schreibvorgang läuft in `settleCtx()` mit eigenem 5-s-Timeout ohne Client-Bezug ([service.go:405](../../internal/execute/service.go#L405), [service.go:431](../../internal/execute/service.go#L431)). Das gilt für `Reserve`, `MarkSent`, `Settle`, `releaseUnsent` und die Routensperre bei Overrun. `releaseUnsent` greift nur, wenn der Auftragskontext vor jeder Übertragung endete; der Versuch wird `released` und bleibt mit derselben `request_id` wiederholbar ([service.go:411](../../internal/execute/service.go#L411), [ledger.go:275](../../internal/ledger/ledger.go#L275)).

**Zustandsübergänge.** `MarkSent` ist ein bedingtes `UPDATE … WHERE state='reserved'` mit `RowsAffected==1`-Prüfung; ein fehlgeschlagener Sendemarker wird `released` ohne Provideraufruf ([ledger.go:362](../../internal/ledger/ledger.go#L362)). `Settle` akzeptiert nur `reserved`/`sent` als Ausgangszustand und setzt Buchung, Reservierung und Request-Status in einer Transaktion ([ledger.go:398](../../internal/ledger/ledger.go#L398)). Nach Providerfehlern entscheidet ausschließlich `provider.Error.Sent`: `true` → `held` ohne gespeicherte Antwort, `false` → `released` mit Antwort ([service.go:278](../../internal/execute/service.go#L278)).

**Sent-Flag.** `contextError` liefert `not sent` nur, wenn der Kontext schon vor dem POST beendet war ([openrouter.go:453](../../internal/provider/openrouter/openrouter.go#L453)). `transportError` setzt `sent=false` ausschließlich bei DNS-, Zertifikats- und Dial-Fehlern, also nachweislich vor der Übertragung; alles andere bleibt `sent=true` ([openrouter.go:435](../../internal/provider/openrouter/openrouter.go#L435)). Damit existiert kein Pfad, auf dem ein möglicherweise abgerechneter Versuch als `released` endet oder erneut versendet wird. `held` speichert bewusst keine Antwort; ein Replay meldet `UNRESOLVED_BILLING` mit `duplicate=true` ([service.go:382](../../internal/execute/service.go#L382)).

**Trennschärfe der fünf Tests.** In einer isolierten Kopie außerhalb des Repos (`D:\tmp\review-h1`) habe ich `internal/execute/service.go` auf den Stand `6c6919f` zurückgesetzt und die neuen Tests laufen lassen. Alle fünf scheitern mit genau dem Symptom aus Probe A:

```
TestExecuteCancelAfterSendSettlesWithoutRestart: attempt stayed open: {attempt:sent reservation:open request:in_progress}
TestExecuteCancelBeforeSendReleasesAndAllowsRetry: {"status":"error", ... "send marker failed"}
TestExecuteCancelAfterResultStillBooks: {attempt:sent reservation:open request:in_progress}
TestExecuteCancelDuringSettlementStillClosesTheAttempt: "the settlement ended with the client context"
TestExecuteShutdownWithOrderInFlightSettles: {attempt:sent reservation:open request:in_progress}
```

Auf dem korrigierten Stand laufen alle fünf grün. Die Tests unterscheiden also die fehlerhafte von der korrigierten Fassung.

**Wenn die Siedlung selbst fehlschlägt oder in ihr Timeout läuft.** Das habe ich mit einem nicht eingecheckten Test in derselben Kopie geprüft, der die Siedlungstransaktion über eine zweite Verbindung länger als 5 s blockiert. Ergebnis nach 5,05 s: `attempt=sent`, `reservation=open`, `request=in_progress`; das Replay liefert `IN_PROGRESS` mit `duplicate=true` und löst keinen zweiten Provideraufruf aus; `Recover` markiert danach genau einen Versuch `held` (released=0). Das Verhalten ist sicher, aber vorübergehend unbuchbar, bis der Prozess neu startet. Es ist als Restrisiko dokumentiert und kein Release-Blocker.

**Shutdown.** Nach der Grace-Zeit folgt ein zweites Fenster in Höhe von `SettleTimeout()` ([main.go:225](../../cmd/worker-mcp/main.go#L225)); `WaitIdle` über den Slot-Mechanismus funktioniert im Test. Ein Auftrag, der den Annahmecheck passiert hat, aber noch keinen Slot hält, kann theoretisch vom ersten `WaitIdle` übersehen werden; dann greift die Wiederherstellung beim nächsten Start. Kein Doppelversand, keine stille Freigabe.

**Restrisiko.** Stromausfall zwischen Provideraufruf und Siedlung bleibt ein Fall für `Recover`; die Speicherdauerhaftigkeit ist nur prozessseitig geprüft.

### H-2 · CLOSED

`go.mod` steht auf 1.27.5; der Builder ist auf `golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1` gepinnt, das Laufzeitimage unverändert. Der Digest wurde durch den erfolgreichen Race-Build tatsächlich aufgelöst, nicht nur dokumentiert. `git diff 6c6919f..952ec89 -- go.sum` ist leer; das Binary der beiden Builds `v0.0.1-a` und `v0.0.1-b` ist byte-identisch (`c8989e6b06e29fc107d32aa5931a6f2451c4534f505c5bb212b8ff924f76ec73`, 13.787.296 Byte, Revision `c12f4f4`). `govulncheck` endet mit Exit 0 und „No vulnerabilities found.“. Die Dokumentation nennt 1.27.5 konsistent ([DEPLOYMENT.md:15](../../DEPLOYMENT.md#L15)).

### M-1 · CLOSED

Zwei getrennte Limiter: Der Guard begrenzt alle authentifizierten POSTs (Default 120/60 s, 429 mit `Retry-After`, [guard.go:68](../../internal/httpx/guard.go#L68)); der Tool-Handler begrenzt `worker_execute` (Default 10/60 s) **vor** `Service.Execute` und damit vor jeder Reservierung und jedem Provideraufruf ([server.go:66](../../internal/mcpx/server.go#L66)). Discovery zählt nur im Transportzähler. Ein Duplikat-Replay zählt mit, löst aber keine neue Abrechnung aus. Nachvollzogen mit `TestTenConsecutiveSessionsEachRunAnOrder` (10 Aufträge, 10 Provideraufrufe), `TestOrderLimitRejectsFurtherOrdersWithoutBilling` (3. Auftrag `RATE_LIMITED`, `requests=2`, Provider 2 Aufrufe) und `TestTransportLimitReturns429WithRetryAfter`. Unauthentifizierte Flut bleibt Aufgabe des Proxys (unverändert dokumentiert).

### M-2 · CLOSED

Der Input-Bound ist `len(json.Marshal(payload))` plus Overhead ([openrouter.go:120](../../internal/provider/openrouter/openrouter.go#L120)). Default 64, erzwungenes Minimum 32, kleinerer Wert bricht den Start ab ([config.go:252](../../internal/config/config.go#L252)). `Verified` ist nur mit ausreichendem Overhead wahr ([openrouter.go:152](../../internal/provider/openrouter/openrouter.go#L152)); `Service.Execute` lehnt einen unverifizierten Bound vor der Reservierung als `BUDGET_UNVERIFIED` ab ([service.go:168](../../internal/execute/service.go#L168)). `TestEstimateProducesEnforceableBound` weist nach, dass die kodierte Nutzlast länger ist als Aufgabe plus Kontext, und der Begründungstext enthält „not a guaranteed cost cap“. Reasoning erfordert ein positives Ausgabebound. Ein Bound ohne Overhead ist nicht mehr möglich.

### M-3 · CLOSED

`unblock` verlangt Provider, Modell und Begründung, verweigert bei ungeklärten Versuchen ohne `--force` ([main.go:430](../../cmd/worker-mcp/main.go#L430), [main.go:458](../../cmd/worker-mcp/main.go#L458)) und schreibt eine Auditzeile `unblocked: <Grund>` mit `active=0`; Versuche und Reservierungen werden nicht angefasst ([ledger.go:622](../../internal/ledger/ledger.go#L622)). `TestUnblockKeepsAttemptsAndRecordsTheReason` bestätigt: Versuch bleibt `held`, Monatsbindung bleibt 1.000.000 Nano, Auditgrund korrekt. Es gibt keinen automatischen Entsperrpfad und keine SQL-Empfehlung.

### M-4 · CLOSED

Das [Runbook](../runbooks/RESTORE.md) deckt Sollwerte, neues Volume mit Eigentümer 10001 und 0700/0600, Prüfung vor dem Start, isolierten Start ohne Provider, Duplikatschutz, Freigabe/Rollback und den gemessenen Drill ab. Der Schreibrechte-Absatz ist korrekt und deckt sich mit meinem Nachtest (Abschnitt 3). Die im Bericht genannten Messwerte des Drills sind plausibel und stichprobenartig bestätigt (Binary, Paketsatz, Wiedergabe des Duplikatschutzes im Test). Die Restore-Probe auf der NAS bleibt offen und ist kein Bestandteil der lokalen Freigabe.

### L-1 bis L-8 · CLOSED

| ID | Beleg |
| --- | --- |
| L-1 | `TestGuardMatchesIPv6WithAndWithoutPort`: `[::1]`, `[::1]:8080`, mit und ohne Port; Fremdhosts abgelehnt. |
| L-2 | `TestFingerprintSeparatesTaskFromContext`: die früher kollidierende Aufgaben-/Kontextgrenze erzeugt verschiedene Fingerprints (Version `v2`, Längenpräfixe). |
| L-3 | `TestEndpointRejectsOversizedBody`: 413 bei >131.072 Byte, kein Provideraufruf. |
| L-4 | `TestParseCountsBytesNotCharacters` und Schematext nennen die Byte-Grenze; Serververhalten unverändert. |
| L-5 | `TestParseEntry`, `TestStoreRejectsIncompleteEntries`, `TestLoadFile`, `TestGuardRejectsExpiredToken`: Ablauf ist Pflicht, Ablaufzeitpunkt selbst wird abgelehnt. Die Neustartpflicht nach Rotation ist dokumentiert. |
| L-6 | `TestReserveAfterReleasedAttemptAllowsRetry`, `TestExecuteRetryAfterReleasedRejection`: nach `released` legt dieselbe ID einen neuen Versuch an, auch wenn eine Antwort gespeichert ist; kein Doppelversand. |
| L-7 | `TestExecuteFlagsResultThatIsNotJSON`: Unsicherheit „format: requested json, result is not valid JSON“. |
| L-8 | `config.env.example` nutzt `azure`; Messblatt enthält Modell-ID, Endpunkt-Slug und Preise. |

### L-9 · DEFERRED, vertretbar

Die Laufzeitpakete wandern mit dem per Digest gepinnten Basisimage; ein zusätzlicher Paket-Pin würde das Image ohne Binary-Änderung altern lassen. Stichprobe am gebauten Image: Alpine 3.23.8, `ca-certificates-20261020-r0`, `tzdata-2026f-r0`; beide Builds tragen dasselbe Binary. Für Entwicklung und lokalen Betrieb ist die Verschiebung vertretbar. Vor Produktion bleibt es eine Betreiberentscheidung, ob die Paketebene zusätzlich gepinnt oder per Image-Neuaufbau aktuell gehalten wird.

### L-10 · PARTIALLY CLOSED, für lokales Dogfooding ausreichend

`SECURITY.md` regelt die Aufbewahrung von `attempts.result_json` für `synthetic` und ausdrücklich `approved`; `business`, `confidential` und `personal` sind im Code gesperrt ([policy.go:177](../../internal/policy/policy.go#L177)). Ein automatisierter Löschpfad fehlt bewusst. Für lokales Dogfooding ist das mit der Regel in Abschnitt 6 ausreichend; für Produktion bleibt die Regelung anderer Datenklassen offen.

### N-1 · Neuer Dokumentationsfehler (offen)

[Erste Delegation](../V0_0_1_FIRST_DELEGATION.md#L115) führt die Prüfung vor und nach dem Aufruf mit schreibgeschütztem Mount aus:

```bash
docker run --rm -v worker-mcp-data:/data:ro … verify /data/worker.sqlite3
docker run --rm -v worker-mcp-data:/data:ro … blocks /data/worker.sqlite3
```

Reproduziert mit dem Image `worker-mcp:v0.0.1-a`:

```
verify /data/worker.sqlite3  → ledger: schema_version: unable to open database file (14)
verify <datei> mit :ro       → ledger: schema_version: attempt to write a readonly database (8)
blocks <datei> mit :ro       → ledger: schema_version: attempt to write a readonly database (8)
verify <datei> ohne :ro      → schema_version=1, journal_mode=wal, integrity=ok, Exit 0
```

Ursache ist dieselbe, die der Restore-Drill aufgedeckt hat: `ledger.Open` setzt `journal_mode(WAL)` und braucht ein beschreibbares Verzeichnis. Das Runbook wurde korrigiert, diese Befehlsfolge nicht; sie wurde erst in `952ec89` ergänzt. **Behebung:** Mount ohne `:ro` und Dienst gestoppt, wie in [RESTORE.md](../runbooks/RESTORE.md). **Wirkung:** Der dokumentierte Vor-/Nachweis des ersten echten Aufrufs ist so nicht ausführbar; das ist eine Freigabebedingung für den ersten Live-Aufruf, aber kein Codefehler.

## 3. Unabhängig ausgeführte Prüfungen

Alle Befehle am Stand `952ec89` mit sauberem Arbeitsbaum, ausschließlich Mock-Provider und lokale Testserver.

| Prüfung | Ergebnis |
| --- | --- |
| `gofmt -l .` | keine Ausgabe, Exit 0 |
| `go vet ./...` | keine Befunde, Exit 0 |
| `go test -count=1 ./...` | alle 13 Pakete `ok`; 124 Testfunktionen, 218 ausgeführte Tests (selbst gezählt) |
| `go test ./internal/execute -run '…Cancel…|…Shutdown…|…RetryAfterReleased…|…FlagsResult…'` | alle grün, inkl. `TestExecuteCancelDuringSettlementStillClosesTheAttempt` (0,27 s) |
| `go test ./internal/ledger -run 'Unblock|Backup|ReserveAfterReleased|Recover'` | alle grün |
| `go test ./internal/mcpx -run 'TenConsecutive|OrderLimit|TransportLimit|Oversized'` | alle grün |
| `go test ./internal/{httpx,config,auth,policy,provider/openrouter}` gezielt | L-1 bis L-8 und M-2 grün |
| Alte Siedlung in isolierter Kopie | fünf H-1-Tests scheitern mit dem Symptom aus Probe A |
| Siedlungs-Timeout (nicht eingecheckter Test) | nach 5,05 s `sent/open/in_progress`, Replay `IN_PROGRESS`, `Recover` → `held=1` |
| `docker build --target race --no-cache-filter race` | alle Pakete `ok` unter `-race`, Exit 0, 23,3 s |
| `govulncheck ./...` | „No vulnerabilities found.“, Exit 0 |
| `git diff 6c6919f..952ec89 -- go.sum` | leer |
| Image-Stichprobe `v0.0.1-a`/`-b` | gleiches Binary `c8989e6b…`, 13.787.296 Byte, Revision `c12f4f4`; Alpine 3.23.8, `ca-certificates-20261020-r0`, `tzdata-2026f-r0` |
| Admin-Befehle mit `:ro` und `:rw` | `:ro` scheitert mit (14)/(8); `:rw` liefert `integrity=ok` |

Keine echten Provideraufrufe, keine NAS-Änderungen, keine produktiven Zugangsdaten gelesen. Die Docker- und Container-Endabnahme aus dem Remediation-Bericht habe ich nicht vollständig wiederholt; der Diff rechtfertigte nur den frischen Race-Lauf und die Stichproben. Die dort dokumentierten Containerwerte sind mit den hier gemessenen Werten konsistent.

## 4. Neue Regressionen

Im Anwendungscode habe ich keine neue Regression gefunden. Die bewussten Verhaltensänderungen sind dokumentiert und durch Tests abgedeckt:

- Transportlimit von 30 auf 120 pro Minute erhöht; Auftragslimit 10 pro Minute neu.
- Ablaufdatum im Token ist Pflicht; bestehende Token-Dateien ohne Ablauf verhindern den Start; Rotation erfordert Neustart.
- Input-Overhead mindestens 32; Konfigurationen darunter starten nicht mehr.
- Jeder `released`-Versuch ist wiederholbar, auch mit gespeicherter Antwort. Das ist beabsichtigt und deckt nur nachweislich unversendete Versuche ab.

Der einzige neue Defekt ist N-1 und betrifft ausschließlich die Dokumentation der ersten Delegation.

## 5. Restrisiken (bekannt, keine Blocker für lokale Nutzung)

1. **Fehlgeschlagene Siedlung:** Versuch bleibt bis zum Neustart `sent`/`open`; Replay meldet `IN_PROGRESS`, kein Doppelversand; `Recover` markiert `held`. Vor einem erneuten Versand nach Neustart den Kontoabgleich abwarten.
2. **Stromausfall zwischen Provideraufruf und Siedlung:** `Recover` → `held`, wie bisher; Dauerhaftigkeit nur prozessseitig geprüft.
3. **Shutdown-Randfall:** Ein Auftrag zwischen Annahmecheck und Slot kann vom ersten `WaitIdle` übersehen werden; Wiederherstellung beim Start greift. Kein Doppelversand.
4. **Unauthentifizierte Flut:** nicht durch den Client-Limiter abgedeckt; vorgelagerter Proxy bleibt zuständig.
5. **Echter Provider:** Quota-Endpunkt, exakte Modell-ID, Endpunkt-Slug und Preise sind am Versuchstag zu prüfen; ohne endliches Schlüssellimit blockiert `BUDGET_UNVERIFIED`.
6. **L-9:** Paketebene des Laufzeitimages nicht gepinnt; für Produktion entscheiden.
7. **L-10:** Andere Datenklassen gesperrt; kein automatisierter Löschpfad.

## 6. Minimale Aufbewahrungsregel für lokales Dogfooding

Vorschlag, bewusst schlank und ohne neuen Code:

- **Datenklassen:** ausschließlich `synthetic` oder schriftlich `approved`. `business`, `confidential`, `personal` bleiben gesperrt (Code). Für `approved` gelten die dokumentierte Empfänger-/Drittmodellfreigabe und eine Löschbestätigung.
- **Eigenes, verzichtbares Volume:** eine separate `worker-mcp-data`-Instanz nur für die Dogfooding-Phase; keine Vermischung mit späteren Produktivdaten. Am Ende der Phase Volume samt Backups verwerfen (Betreiberentscheidung).
- **Aufbewahrung:** `attempts.result_json` und Sicherungen höchstens 30 Tage **oder** bis Abrechnung und Deduplizierung abgeschlossen sind, je nachdem was früher eintritt. Löschung durch den Betreiber; kein automatisches Kürzen nötig.
- **Zugriff:** Ledger `0700`/Datei `0600`, Backups außerhalb des Repos und außerhalb von Git, gleiche Zugriffsbeschränkung wie das Ledger.
- **Kein Prompt-Speicher:** es bleibt bei der bestehenden Regel, dass Prompts nicht gespeichert werden; `result_json` kann Fragmente enthalten und wird deshalb wie das Ledger behandelt.

Damit braucht es vor dem Dogfooding keinen zusätzlichen Löschdienst; ein dokumentierter Verzicht auf Volume und Backups am Phasenende genügt.

## 7. Freigabeempfehlungen

Bewertet getrennt; fehlendes OAuth und ausstehende NAS-Tests sind für isolierten lokalen Betrieb keine automatischen Blocker.

### 7.1 Erster überwachter echter OpenRouter-Aufruf — **CONDITIONAL GO**

Bedingungen:

1. N-1 beheben oder die Vor-/Nachprüfung mit beschreibbarem Mount und gestopptem Dienst ausführen.
2. Frischer, widerrufbarer Schlüssel mit endlichem Limit und kurzer Ablaufzeit; exakte Modell-ID, Endpunkt-Slug und Preise am Versuchstag prüfen.
3. Über Loopback oder einen bereits geprüften Pfad aufrufen; der Produktions-Hostname aus dem Entwurf setzt den ungeprüften TLS-/Proxy-Pfad voraus.
4. Budget 0,01 USD, Monatslimit 1 USD, Abbruchregeln und „kein zweiter POST“ unverändert anwenden.
5. Vor und nach dem Aufruf `verify` und `blocks`, danach Kontoabgleich und Schlüsselwiderruf.

Die Codebefunde stehen dem nicht entgegen; ohne die Bedingungen ist der dokumentierte Ablauf nicht durchführbar.

### 7.2 Begrenztes lokales Dogfooding mit synthetischen oder freigegebenen Daten — **CONDITIONAL GO**

Bedingungen: Aufbewahrungsregel aus Abschnitt 6, eigenes verzichtbares Volume, Default-Ratengrenzen beibehalten, `verify`/`blocks` korrekt gemountet, kein unbeaufsichtigter Dauerbetrieb, Sichtprüfung von Ledger und Logs nach jeder Sitzung, keine anderen Datenklassen. Fehlendes OAuth ist für isolierten lokalen Betrieb mit kurzlebigen Bearern kein Blocker.

### 7.3 Start der Qoder-Integration in v0.0.2 — **GO (nur Umsetzungsstart)**

Der Umsetzungsstart ist freigegeben; die Remediation ist konsistent und getestet. Das Qoder-Profil bleibt bis zu seinem PoC mit Negativbeleg und separater Freigabe deaktiviert. Keine Produktionsfreigabe, keine Aussage zur Premium-Token-Einsparung.

### 7.4 Produktiver Synology-Betrieb — **NO-GO**

Offen und freigaberelevant: TLS-/Proxy-Pfad, Zugriff aus zweitem LAN-Gerät und gesperrtem Netz, IPv6, Restore-Probe mit Prüfsummen und Zeilenzahlen, Lastprofile mit einem und zwei Aufträgen, 24-Stunden-Beobachtung, Portkonflikt 18082, Proxy-Verhalten bei Abbruch/SSE sowie die Entscheidungen zu L-9 und L-10. Zusätzlich N-1 vorher beheben.

## 8. Grenzen dieser Nachprüfung

- Keine echten Provideraufrufe, keine Bewertung von Modellqualität oder Anbieterabrechnung.
- Keine NAS- oder Netzänderungen; TLS, Proxy, zweites LAN-Gerät und gesperrtes Netz ungeprüft.
- Kein vollständiger erneuter Container-Drill; Containerwerte stichprobenartig und über Tests bestätigt.
- Die Siedlungs-Timeout- und Trennschärfe-Prüfungen liefen in einer temporären Kopie außerhalb des Repos; die Kopien und das Race-Image wurden nach der Prüfung entfernt.
- N-1 habe ich mit dem gebauten Image reproduziert; die Korrektur ist eine Dokumentationsänderung und nicht Teil dieser Prüfung.

## 9. Verweise

- [Unabhängiger Review](V0_0_1_DEEPSEEK_REVIEW.md) · [Remediation-Bericht](V0_0_1_REMEDIATION_REPORT.md) · [Nachprüfungsauftrag](V0_0_1_DEEPSEEK_FOLLOWUP.md)
- [Restore-Runbook](../runbooks/RESTORE.md) · [Erste Delegation](../V0_0_1_FIRST_DELEGATION.md) · [Sicherheit](../../SECURITY.md) · [Deployment](../../DEPLOYMENT.md)
