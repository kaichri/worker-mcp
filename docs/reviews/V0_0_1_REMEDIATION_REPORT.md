# Worker MCP v0.0.1 – Remediation-Bericht zum unabhängigen Review

**Stand 12.12.2026 · lokal qualifiziert.** Grundlage ist der unveränderte [DeepSeek-Review](V0_0_1_DEEPSEEK_REVIEW.md), gesichert in Commit `ecd4674`. Die Korrekturen liegen in Commit `c12f4f4` (Code und Tests) sowie in dem Commit, der diesen Bericht und die Betriebsdokumente enthält. Kein abrechenbarer Provider-Aufruf, kein Deployment, kein Git-Push, keine Implementierung von v0.0.2 und kein Qoder-Adapter.

## 1. Ergebnisüberblick

| ID | Befund | Status | Kern der Korrektur |
| --- | --- | --- | --- |
| H-1 | Siedlung nach Client-Abbruch oder Shutdown-Timeout geht verloren | FIXED | Siedlung in vom Client entkoppeltem, befristetem Kontext; fünf Regressionstests |
| H-2 | Vier erreichbare Standardbibliothek-Lücken in Go 1.27.4 | FIXED | Go 1.27.5 mit gepinntem Digest; `govulncheck` ohne Befund |
| M-1 | Ein einziges Ratenlimit zählt Protokoll- und Discovery-Verkehr mit | FIXED | Getrennte Grenzen: Transport 120/60 s, Aufträge 10/60 s |
| M-2 | Input-Bound unterschätzt ohne konfigurierten Overhead | FIXED | Overhead-Default 64, erzwungenes Minimum 32, Bound zählt Anfragebytes |
| M-3 | Blockierte Route hat keinen Entsperrpfad | FIXED | Lokale Unterbefehle `backup`, `verify`, `blocks`, `unblock` mit Audit-Eintrag |
| M-4 | Restore nicht als sichere Befehlsfolge operationalisiert | FIXED | [Restore-Runbook](../runbooks/RESTORE.md), lokal vollständig durchgeführt |
| L-1 | IPv6-Allowlist matcht nur ohne Port | FIXED | Klammern werden beim Vergleich normalisiert |
| L-2 | Fingerprint-Trennzeichen mehrdeutig | FIXED | Längenpräfixe im Hash (Version `v2`) |
| L-3 | 413 nicht in der automatisierten Suite | FIXED | Automatisierter Test und Container-Negativtest |
| L-4 | Schema nennt Zeichen, Server prüft Bytes | FIXED | Schemabeschreibung nennt die Byte-Grenze |
| L-5 | Tokens ohne Ablauf werden akzeptiert | FIXED | Ablauf ist Pflicht; Start bricht sonst ab |
| L-6 | Retry nach versandfreier Ablehnung repliziert den Fehler | FIXED | Nach `released` darf dieselbe `request_id` einen neuen Versuch anlegen |
| L-7 | `format=json` ist nur ein Hinweis | FIXED | Antwort setzt eine Unsicherheit, wenn der Inhalt kein JSON ist |
| L-8 | Beispiel-Subprovider großgeschrieben | FIXED | Kleingeschriebenes Beispiel, Messblatt um Modell-ID, Slug und Preise ergänzt |
| L-9 | Runtime-Pakete im Image nicht versioniert | DEFERRED | Bewusst nicht gepinnt, dokumentiert und gemessen |
| L-10 | Ergebnis-JSON ohne geklärte Retention | PARTIALLY FIXED | Regel für synthetische und freigegebene Daten dokumentiert; andere Klassen bleiben gesperrt |

## 2. Befunde im Detail

### H-1 · FIXED

**Änderung.** `internal/execute/service.go` führt jeden abschließenden Ledger-Schreibvorgang in einem eigenen, vom Client unabhängigen Kontext aus: `settleCtx()` erzeugt `context.WithTimeout(context.Background(), SettleTimeout)`, Standard 5 s. Das gilt für `Reserve`, `MarkSent`, `Settle` und die Routensperre bei Overrun. `releaseUnsent` schließt einen reservierten Versuch als `released`, wenn der Auftragskontext vor jeder Übertragung endete; ein solcher Versuch ist nachweislich nicht versendet und bleibt wiederholbar. Versuche im Zustand `held` speichern bewusst keine Antwort, damit ein Replay `UNRESOLVED_BILLING` meldet statt einen vorübergehenden Providerfehler zu wiederholen. `cmd/worker-mcp/main.go` wartet beim Shutdown erst die Grace-Zeit und danach ein zweites Fenster in Höhe von `SettleTimeout()` ab.

**Geänderte Dateien.** `internal/execute/service.go`, `internal/execute/service_test.go`, `internal/ledger/ledger.go`, `internal/ledger/ledger_test.go`, `cmd/worker-mcp/main.go`.

**Regressionstests.** `TestExecuteCancelAfterSendSettlesWithoutRestart`, `TestExecuteCancelBeforeSendReleasesAndAllowsRetry`, `TestExecuteCancelAfterResultStillBooks`, `TestExecuteCancelDuringSettlementStillClosesTheAttempt`, `TestExecuteShutdownWithOrderInFlightSettles`. Der vierte Test blockiert die Settlement-Transaktion mit einer zweiten Verbindung und bricht den Client-Kontext währenddessen ab.

**Beobachtetes Ergebnis.** Alle fünf Tests sind grün. In einer isolierten Kopie des Repos ohne `.git` wurde die alte, clientgebundene Siedlung wiederhergestellt; dort schlagen genau diese fünf Tests fehl und zeigen den Zustand aus Probe A des Reviews (`attempt=sent`, `reservation=open`, `request=in_progress`, beim Vor-Sende-Fall `attempt=reserved`, beim Settlement-Fall „the settlement ended with the client context“). Die Tests unterscheiden also die korrigierte von der fehlerhaften Fassung.

**Restrisiko.** Ein Stromverlust zwischen Provideraufruf und Siedlung bleibt ein Fall für `Recover`; die Speicherdauerhaftigkeit ist nur prozessseitig geprüft. `held` bleibt bewusst gebunden, bis der Betreiber den Kostenabgleich durchgeführt hat.

### H-2 · FIXED

**Änderung.** `go.mod` auf `go 1.27.5`, `Dockerfile` auf `golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1`. Das Laufzeit-Image `alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2` blieb unverändert. `go.sum` ist unverändert; es gab keine weiteren Abhängigkeitsupdates.

**Beobachtetes Ergebnis.** `govulncheck ./...` endet mit Exit 0 und „No vulnerabilities found.“. Die vier IDs GO-2026-7052, GO-2026-7051, GO-2026-7049 und GO-2026-7038 (CVE-2026-97050) sind nicht mehr enthalten. Das gebaute Binary meldet `go1.27.5`.

**Restrisiko.** Der Patchstand ist nur so gut wie die Vuln-Datenbank am Prüftag; vor dem NAS-Einsatz ist der Scan zu wiederholen.

### M-1 · FIXED

**Änderung.** Zwei getrennte Zähler je Client: `httpx.Guard` begrenzt alle authentifizierten POSTs (Default 120 je 60 s, HTTP 429 mit `Retry-After`), der Tool-Handler begrenzt zusätzlich `worker_execute` (Default 10 je 60 s, Tool-Fehler `RATE_LIMITED` mit `retry_after_ms`). Der Auftragszähler greift vor `Service.Execute`, also vor jeder Reservierung und vor jedem Provideraufruf. Beide Werte sind über `WORKER_RATE_LIMIT` und `WORKER_ORDER_RATE_LIMIT` konfigurierbar.

**Geänderte Dateien.** `internal/config/config.go`, `internal/httpx/guard.go`, `internal/mcpx/server.go`, `cmd/worker-mcp/main.go`, `config.env.example`, Tests in `internal/config`, `internal/httpx`, `internal/mcpx`.

**Regressionstests.** `TestTenConsecutiveSessionsEachRunAnOrder`, `TestOrderLimitRejectsFurtherOrdersWithoutBilling`, `TestTransportLimitReturns429WithRetryAfter`.

**Beobachtetes Ergebnis.** Gegen den laufenden Container: zehn vollständige MCP-Sitzungen mit je einem Auftrag erzeugen zehn Provideraufrufe. Nach zehn gezählten `worker_execute`-Aufrufen lehnt der elfte mit `RATE_LIMITED` ab, `attempts=0`, kein Provideraufruf, `retry_after_ms` gesetzt. Von 125 schnellen POSTs werden 120 angenommen; der 121. endet mit 429 und `Retry-After: 42`. Ein Duplikat-Replay löst keine neue Abrechnung aus.

**Restrisiko.** Unauthentifizierte Flut bleibt Aufgabe des vorgelagerten Proxys.

### M-2 · FIXED

**Änderung.** Der Input-Bound zählt die tatsächlich übertragenen Anfragebytes einschließlich Systemanweisung und Nachrichtenrahmen (`json.Marshal` der Nutzlast) plus `WORKER_OR_INPUT_OVERHEAD_TOKENS`. Der Default ist 64, das erzwungene Minimum 32; ein kleinerer Wert bricht den Start ab. Ein Reasoning-Modell benötigt zusätzlich ein positives `WORKER_OR_REASONING_OUTPUT_BOUND`. Der Bound wird in der Antwort als Reservierung ausgewiesen, nicht als garantierter Kostendeckel.

**Geänderte Dateien.** `internal/provider/openrouter/openrouter.go`, `internal/config/config.go`, `config.env.example`, Tests in beiden Paketen.

**Regressionstests.** `TestEstimateProducesEnforceableBound`, `TestEstimateRefusesUnenforceableBound`, `TestLoadOpenRouterEnforcesOverheadAndReasoningBound`.

**Beobachtetes Ergebnis.** Der Estimate-Test weist nach, dass die Nutzlast länger ist als Aufgabe plus Kontext und dass der Begründungstext „not a guaranteed cost cap“ enthält. Bei Overhead 0 ist der Bound nicht verifizierbar und die Antwort lautet `BUDGET_UNVERIFIED`.

**Restrisiko.** Der Overhead ist eine begründete Obergrenze, keine bewiesene. Ein gemeldeter Betrag oberhalb des Bounds löst weiterhin den Overrun-Pfad mit Routensperre aus.

### M-3 · FIXED

**Änderung.** Lokale Unterbefehle ohne zusätzlichen MCP-Endpunkt: `backup <ziel>` (`VACUUM INTO`, Ziel darf nicht existieren), `verify [db]`, `blocks [db]`, `unblock <provider> <model> <reason> [--force]`. `unblock` verweigert bei ungeklärten Versuchen ohne `--force` und schreibt einen Audit-Eintrag mit Grund. Es gibt keinen automatischen Entsperrpfad und keine Empfehlung, die Datenbank direkt per SQL zu manipulieren.

**Geänderte Dateien.** `cmd/worker-mcp/main.go`, `internal/ledger/ledger.go`, `internal/ledger/ledger_test.go`, `SECURITY.md`.

**Regressionstests.** `TestUnblockKeepsAttemptsAndRecordsTheReason`.

**Beobachtetes Ergebnis.** Im Container: `blocks` meldet „no active route blocks“; `verify` gibt Schema, Journalmodus, Integrität, Zähler und Bindungen aus und endet mit Fehler, wenn `integrity` nicht `ok` ist.

**Restrisiko.** Die Entsperrung bleibt eine Betreiberentscheidung nach dem Kostenabgleich.

### M-4 · FIXED

**Änderung.** Neues [Restore-Runbook](../runbooks/RESTORE.md) mit sieben Schritten: Sollwerte, neues Volume mit Eigentümer 10001 und Rechten 0700/0600, Prüfung vor dem Start, isolierter Start ohne Providerzugriff, Duplikatschutz und Buchungen, Freigabe und Rollback, lokal verifizierter Ablauf. `DEPLOYMENT.md` verweist an allen betroffenen Stellen darauf.

**Beobachtetes Ergebnis.** Der Drill wurde lokal mit Mock-Provider durchgeführt; die Werte stehen in Abschnitt 7 des Runbooks und in Abschnitt 3 dieses Berichts. Der Drill hat zwei Fehler in der ersten Fassung des Runbooks aufgedeckt: `backup` und `verify` sind mit schreibgeschütztem Mount nicht ausführbar (`unable to open database file (14)` beziehungsweise `attempt to write a readonly database (8)`), weil das Ledger mit `journal_mode(WAL)` geöffnet wird. Die Befehle wurden auf beschreibbare Mounts bei gestopptem Dienst korrigiert.

**Restrisiko.** Die Restore-Probe auf der NAS mit Prüfsummen und Zeilenzahlen bleibt offen.

### L-1 bis L-8 · FIXED

| ID | Änderung | Test |
| --- | --- | --- |
| L-1 | `internal/httpx/guard.go` normalisiert IPv6-Einträge mit und ohne Port | `TestGuardMatchesIPv6WithAndWithoutPort` |
| L-2 | `internal/policy/policy.go` hasht mit Längenpräfixen (`task_bytes`, `context_bytes`, Version `v2`) | `TestFingerprintSeparatesTaskFromContext` |
| L-3 | Automatisierter 413-Test im MCP-Pfad | `TestEndpointRejectsOversizedBody` |
| L-4 | Schemabeschreibung nennt die Byte-Grenze; Serververhalten unverändert | `TestParseCountsBytesNotCharacters` |
| L-5 | `internal/auth` verlangt ein Ablaufdatum, sonst Startabbruch; Ablaufprüfung `!now.Before(ExpiresAt)`; Neustartanforderung dokumentiert | `TestGuardRejectsExpiredToken`, `TestStoreRejectsIncompleteEntries`, `TestParseEntry`, `TestLoadFile` |
| L-6 | `Ledger.Reserve` legt nach einem `released`-Versuch einen neuen Versuch an; alle anderen Zustände werden repliziert | `TestReserveAfterReleasedAttemptAllowsRetry`, `TestExecuteRetryAfterReleasedRejection` |
| L-7 | `internal/execute/service.go` setzt die Unsicherheit „format: requested json, result is not valid JSON“ | `TestExecuteFlagsResultThatIsNotJSON` |
| L-8 | `config.env.example` verwendet `azure`; Messblatt der ersten Delegation um Modell-ID, Slug und Preise ergänzt | Konfigurationsprüfung beim Start |

**Beobachtetes Ergebnis.** Gegen den laufenden Container: ohne Token 401, falscher Token 401, fremder Origin 403, fremder Host 403, `GET` 405, Body mit 131.073 Byte 413.

### L-9 · DEFERRED

**Begründung.** Die apk-Pakete der Laufzeitstufe (`ca-certificates`, `tzdata`) werden bewusst nicht gepinnt und wandern mit dem per Digest gepinnten Basisimage mit. Ein Pin auf eine Paketversion würde das Image bei jeder Sicherheitskorrektur der Pakete manuell altern lassen, ohne das Binary zu berühren.

**Nachweis statt Pin.** Zwei saubere Builds am selben Tag ergaben denselben Paketsatz (`ca-certificates-20261020-r0`, `tzdata-2026f-r0`, Alpine 3.23.8) und ein identisches Binary. Die Abweichung der Image-IDs erklärt sich vollständig aus Zeitstempeln; siehe Abschnitt 3. `DEPLOYMENT.md` hält fest, dass der Reproduzierbarkeitsvergleich das Go-Binary abdeckt, nicht die Paketebene des Laufzeitimages.

### L-10 · PARTIALLY FIXED

**Änderung.** `SECURITY.md` dokumentiert die Aufbewahrung von `attempts.result_json`: Prompts selbst werden nicht gespeichert, für synthetische und ausdrücklich freigegebene Daten gilt die Aufbewahrung zusammen mit dem Ledger, die Löschung erfolgt nur über den Betreiber nach abgeschlossener Abrechnung und Deduplizierung, und ein automatischer Löschpfad existiert in v0.0.1 nicht.

**Offen.** Für `business`, `confidential` und `personal` bleibt die Regelung vor der ersten Nutzung offen; diese Klassen sind im Code gesperrt. Ein automatisierter Löschpfad ist nicht implementiert.

## 3. Requalifikation

Alle Werte stammen vom 12.12.2026 und wurden gegen den Stand `c12f4f4` gemessen. Verwendet wurden ausschließlich der Mock-Provider und lokale HTTP-Testserver.

| Prüfung | Ergebnis |
| --- | --- |
| `gofmt -l .` | keine Ausgabe |
| `go vet ./...` | keine Befunde |
| `go test -count=1 ./...` | alle 13 Pakete ok; 124 Testfunktionen, 218 ausgeführte Tests einschließlich Untertests |
| Frischer Linux-Race-Lauf | `docker build --target race --no-cache-filter race`: alle Pakete ok, 23,8 s, Exit 0 |
| `govulncheck ./...` | „No vulnerabilities found.“, Exit 0 |
| Zwei saubere Builds | Exit 0 jeweils; Binary identisch: `sha256 c8989e6b06e29fc107d32aa5931a6f2451c4534f505c5bb212b8ff924f76ec73`, 13.787.296 Byte, `go1.27.5` |
| Bildvergleich | Image-IDs unterscheiden sich; Ursache sind Zeitstempel in `/var/log/apk.log` und die mtime des Binaries. Paketsatz und Dateiinhalte sind identisch, abgesehen von den zur Laufzeit erzeugten Dateien `/etc/hostname` und `/etc/hosts` |
| Docker-Sicherheit | UID 10001:10001, schreibgeschütztes Rootfs, `cap_drop ALL`, `no-new-privileges`, 64 Prozesse, 512 MiB, 1 CPU, Bridge-Netz, Secrets schreibgeschützt |
| Healthcheck | Exit 0; Image-Healthcheck meldet `healthy`, kein Neustart |
| MCP-Smoke | `initialize` 200, `tools/list` mit `worker_execute`, `tools/call` `status=ok`, Kosten 0,0002 USD, `attempts=1` |
| Duplikatschutz | identischer Replay `duplicate=true`, `attempts` unverändert; abweichender Text `DUPLICATE_REQUEST_MISMATCH`, `attempts=0` |
| Ratengrenzen | Auftragsgrenze: 10 gezählte Aufrufe, danach `RATE_LIMITED` mit `retry_after_ms`. Transportgrenze: 120 POSTs angenommen, der 121. mit 429 und `Retry-After` |
| Auth-Negativtests | 401 ohne und mit falschem Token, 403 bei fremdem Origin und Host, 405 bei `GET`, 413 bei 131.073 Byte |
| Absturzwiederherstellung | SIGKILL während eines laufenden Auftrags; Neustart meldet `recovered interrupted attempts released=0 held=1`; Replay `UNRESOLVED_BILLING` ohne zweiten Provideraufruf; Ledger `attempts_held=1`, `reservations_held=2`, Bindung 10.000.000 Nano |
| Geordnetes Ende | `docker stop` protokolliert `shutdown started` und `shutdown complete`; Neustart ohne Doppelversand |
| Sicherung und Restore | vollständiger Drill nach Runbook; Werte in Abschnitt 7 des Runbooks |
| Codex-Protokoll | Discovery ok, Aufruf ok, identischer Replay nicht erneut versendet, kein `turn/start`, kein Premium-Kontingent |

## 4. Nicht geprüft und weiterhin offen

- Kein echter Provideraufruf; Preise, Modell-ID und Slug sind am Versuchstag erneut zu prüfen.
- Kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, kein gesperrtes Netz, kein IPv6-Pfad auf der NAS.
- Keine Restore-Probe auf der NAS, kein Lastprofil mit einem und zwei Aufträgen, keine 24-Stunden-Beobachtung.
- Kein OAuth-Zielbetrieb; v0.0.1 nutzt kurzlebige Test-Bearer mit Ablauf.
- Kein Qoder-Adapter und kein Negativbeleg dafür.
- Retention für andere Datenklassen und ein automatisierter Löschpfad (L-10).

## 5. Verweise

- [Unabhängiger Review](V0_0_1_DEEPSEEK_REVIEW.md) · unverändert, Commit `ecd4674`
- [Implementierungsbericht](V0_0_1_IMPLEMENTATION_REPORT.md) · Stand vor der Remediation
- [Restore-Runbook](../runbooks/RESTORE.md) · [Sicherheit](../../SECURITY.md) · [Deployment](../../DEPLOYMENT.md) · [Erste Delegation](../V0_0_1_FIRST_DELEGATION.md)
