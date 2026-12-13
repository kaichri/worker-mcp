# v0.0.2 · Implementierungs- und Qualifikationsbericht

**Stand 13.12.2026.** Ausgangscommit `a8eecd0`, Arbeitsstand nach lokaler Mock-Qualifikation des Qoder-Adapters. Kein abrechenbarer Provider-Aufruf, kein Auslesen produktiver Zugangsdaten, keine NAS- oder Netzwerkänderung, kein Push, keine Implementierung von v0.0.3. Die verbleibenden Live-Sicherheitstests sind in [Messschritt 4](../poc/V0_0_2_STEP4_TEST_PLAN.md) vorbereitet und nicht ausgeführt.

## 1 Implementierte Funktionen

### 1.1 Qoder-Adapter (`internal/provider/qoder`)

| Datei | Inhalt |
| --- | --- |
| `qoder.go` | Konfiguration, einmalige Prüfsummenprüfung in `New`, `Infer`, `Estimate`, `Quota`, `Close`, Argumentvektor, Kindumgebung, Auftragsverzeichnis |
| `run.go` | Prozesslebenszyklus, Ausgabesenke, Beobachtung, Validierung, Modellidentität, Fehlerklassifikation, Terminierung |
| `stream.go` | Nachrichten-Allowlist, Creditregeln, Tokenregeln, Vermerke |
| `process_unix.go`, `process_windows.go` | Prozessgruppe, Signalbaum, Nachklang-Kill |

Eigenschaften:

- **Ein Prozess je Auftrag.** Ausschließlich dokumentierte CLI-Flags: `--print`, `--output-format stream-json`, `--model`, `--reasoning-effort`, `--max-turns 1`, `--max-output-tokens`, `--max-model-request-retries 0`, `--permission-mode dont_ask`, `--tools ""`, `--disallowed-tools *`, `--strict-mcp-config`, `--mcp-config {"mcpServers":{}}`, `--setting-sources ""`, `--settings <gepinnt>`, `--no-session-persistence`, `--cwd`, `--config-dir`. Keine SDK-Daemon-Inferenz, keine undokumentierten Lifecycle-Schnittstellen.
- **Kindumgebung** aus 14 festen Einträgen. Das Zugangstoken steht nur in `QODER_PERSONAL_ACCESS_TOKEN`, nie in `argv`, nie in Protokollen.
- **Auftragsverzeichnis** je Auftrag mit Arbeits-, Home-, Konfigurations- und Diagnoseverzeichnis. Es wird nach jedem Auftrag vollständig entfernt; schlägt die Entfernung fehl, gilt der Auftrag als fehlgeschlagen.
- **Deny by default.** Erlaubt sind nur `system/init`, `artifacts_update`, `hook_diagnostics`, Assistentennachrichten mit Text- oder Thinking-Blöcken und `result`. Werkzeugaufrufe, Agentennachrichten, MCP-Server, Plugins, Artefaktmeldungen, Hook-Ausführungen, Berechtigungsverweigerungen, zweite `init`- oder `result`-Nachrichten, unbekannte Typen und unbekannte Inhaltsblöcke führen zu `PROVIDER_UNEXPECTED_ACTION`.
- **Modellidentität.** `init.model`, genau ein Schlüssel aus `modelUsage` und alle Assistentenmodelle müssen dem konfigurierten Namen oder der bekannten Modell-ID entsprechen. Fehlende Identität, mehrere abgerechnete Modelle oder Abweichung führen zu `PROVIDER_MODEL_MISMATCH`; die gemeldeten Credits werden trotzdem verbucht.
- **Credits.** Quellen `reported`, `reported_model_usage`, `contradictory`, `incomplete`, `unknown`, ergänzt um `,request_level_differs` bei abweichender Anfrageebene. Unbekannt bleibt `nil` und wird nie zu null.
- **Kontingent.** `Quota` liefert `PROVIDER_QUOTA_UNVERIFIED`; `Estimate` reserviert die Creditgrenze mit `Enforced: false`.
- **Laufzeitintegrität.** Prüfsumme von CLI und Einstellungsdatei wird einmal bei der Erstellung geprüft, nicht je Auftrag.

### 1.2 Prozessverwaltung

Der Adapter wartet immer auf das reguläre Prozessende und gibt keine Antwort vor dem belegten Ende zurück. Die Bedingungen für eine frühere Rückgabe aus dem Auftrag sind geprüft:

| Bedingung | Stand |
| --- | --- |
| Vollständiges Ergebnis | erfüllt: ohne `result`-Nachricht endet der Auftrag mit Fehler |
| Validierte Modellidentität | erfüllt |
| Hinreichend vollständige Abrechnung | **nicht zuverlässig erfüllt**: Credits können unbekannt, widersprüchlich oder unvollständig sein; dann bleibt die Reservierung gebunden und der Auftrag schlägt fehl |
| Persistente korrekte Verbuchung | erfüllt für gemeldete Credits, auch bei fehlgeschlagenem Auftrag |
| Verbleibender Prozess weiterhin kontrolliert | **nicht belegt**: Ursache der rund 12 s Nachlaufphase aus Messschritt 3 ist unbekannt |
| Ressourcen- und Auftragsgrenzen nicht umgangen | **nicht belegt** für eine frühere Rückgabe |
| Serverabschaltung erfasst alle Prozesse | erfüllt: lebende Prozesse werden bei `Close` beendet; ein Start während der Abschaltung wird sofort terminiert und der Auftrag schlägt fehl |

Wegen der beiden offenen Bedingungen bleibt es beim Warten auf das Prozessende. Es gibt keine vorschnelle Optimierung.

Weitere Punkte: `WaitDelay` entspricht der Killfrist; nach dem Prozessende wird die Prozessgruppe nachgesendet; Zeitlimit, Aufräumfrist, Abbruch, nicht reagierender Prozess und Nachfahren sind behandelt.

### 1.3 Gemeinsamer Provider-Vertrag

Neu in `internal/provider/provider.go`:

- `CreditUsage{Amount *int64, Source, Rounds, Incomplete, Reported}`
- `CreditEstimate{Expected, Bound, Enforced, Basis}`
- `Usage.Credits`, `Estimate.Credits`, `QuotaState.RemainingNanoCredits`
- Fehlercodes `PROVIDER_MODEL_MISMATCH`, `PROVIDER_QUOTA_UNVERIFIED`, `PROVIDER_UNEXPECTED_ACTION`

`Error.Usage` trägt Verbrauch, der trotz Fehler gemeldet wurde, damit eine Modellsubstitution oder eine gesperrte Aktion dennoch verbucht wird.

### 1.4 Credits als eigene Einheit

- `internal/money`: `NanoPerCredit`, `ParseCredits` (rundet auf), `FormatCredits`. Keine Umrechnung zwischen USD und Credits.
- `internal/policy`: `budget.credits` kann die Servergrenze nur senken; der Fingerabdruck `v3` enthält das Creditbudget; das Schema weist die Einheit als getrennt aus.
- `internal/config`: `WORKER_REQUEST_LIMIT_CREDITS`, `WORKER_MONTH_LIMIT_CREDITS`, `WORKER_QODER_CREDIT_BOUND`. USD-Grenzen bleiben unverändert.
- `internal/execute`: Creditaufträge werden nur angenommen mit durchsetzbarer Creditgrenze, konfiguriertem Creditlimit und ohne gleichzeitige USD-Bindung. Unbekannte oder widersprüchliche Credits lassen die Reservierung gebunden. Ein fehlgeschlagener Auftrag mit gemeldeten Credits wird verbucht und bleibt fehlgeschlagen.

### 1.5 Ledger und SQLite-Migration

SchemaVersion 2:

- `attempts` erhält `bound_credits`, `reported_credits`, `credits_source`.
- `reservations` wird neu aufgebaut mit `UNIQUE(attempt_pk, window, unit)`; Einheiten `nano_usd` und `nano_credit`; bestehende Zeilen werden unverändert übernommen.
- Grenzen werden je Einheit geprüft; eine Einheit ohne Bindung wird nie durch die andere begrenzt.
- Verbuchen verlangt je gebundener Einheit einen gemeldeten Betrag.
- Keine Reservierungszeilen mit Betrag null.

Geprüft sind Upgrade von Schema 1, keine Wiederholung der Migration beim erneuten Öffnen, Backup und Restore mit Creditdaten sowie die Wiederherstellung nach Abbruch mit gebundenen Creditreservierungen gesendeter Versuche.

### 1.6 Konfiguration und Verdrahtung

Die Qoder-Route ist standardmäßig deaktiviert. `WORKER_PROVIDER=qoder` verlangt zusätzlich `WORKER_QODER_ENABLED=true`, eine lesbare Token-Datei, zwei 64-stellige Prüfsummen, ein Modell, eine in `WORKER_QODER_EFFORTS` enthaltene Aufwandstufe und eine positive Creditgrenze. Fehlermeldungen geben das Token nie aus. `cmd/worker-mcp/main.go` erzeugt den Adapter über `qoder.New`.

## 2 Tests und Messstände

Nur gemessene Werte; nicht ausgeführte Prüfungen sind als solche gekennzeichnet.

| Prüfung | Umgebung | Ergebnis |
| --- | --- | --- |
| `gofmt -l`, `go vet ./...` | Docker-Stufe `test`, golang:1.27.5-alpine | Build erfolgreich, beide Prüfungen bestanden |
| `go test ./...` | lokal, Windows amd64, Go 1.27.5 | 377 Ausführungen: 373 bestanden, 4 übersprungen, 0 fehlgeschlagen |
| `go test ./...` | Docker-Stufe `test`, `--network none` | 377 Ausführungen: 377 bestanden, 0 übersprungen, 0 fehlgeschlagen |
| `go test -race ./...` | Docker-Stufe `race`, `CGO_ENABLED=1` | alle 13 Testpakete erfolgreich, keine Race-Warnung, Qoder-Paket 37,3 s |
| `govulncheck` v1.11.0, DB 2026-12-11 | Wegwerfcontainer aus dem Test-Image | `No vulnerabilities found.` |
| `go test -race` | lokal, Windows | **nicht ausgeführt**: kein C-Toolchain vorhanden |

Die vier lokal übersprungenen Tests sind unix-spezifisch und laufen im Container: `TestInferTerminatesAnUnresponsiveProcess`, `TestInferEndsLeftoverDescendants`, `TestCloseTerminatesLiveProcesses`, `TestCloseDuringProcessStartLeavesNoProcess`.

Neue Testdateien: `internal/config/qoder_test.go`, `internal/execute/credit_test.go`, `internal/ledger/credit_test.go`, `internal/money/credit_test.go`, `internal/policy/credit_test.go`, `internal/provider/qoder/` (Adaptertests mit Mock-Laufzeit als Hilfsprozess).

**Im Verlauf gefunden und behoben:**

1. **Data Race beim Abschalten.** `Close` las `cmd.Process`, während `Start` es schrieb, weil die Registrierung vor dem Start erfolgte. Ein Abschalten zwischen Registrierung und Start konnte einen Prozess überleben lassen. Behoben: Registrierung erst nach dem Start, `register` meldet den Adapterzustand, ein bereits geschlossener Adapter terminiert den soeben gestarteten Prozess und der Auftrag schlägt fehl. Regressionstest `TestCloseDuringProcessStartLeavesNoProcess`.
2. **Wiederholung eines verbuchten, fehlgeschlagenen Creditauftrags.** Ein verbuchter Versuch mit fehlgeschlagenem Auftrag wurde als „noch in Arbeit“ wiederholt. Behoben: Die gespeicherte Antwort wird für jeden Zustand außer `held` hinterlegt.

## 3 Sicherheitsarchitektur

Der Adapter läuft in v0.0.2 im Prozess des Core. Der Qoder-Prozess erbt damit UID, Dateisystem, Netzwerk-Namespace und Umgebung des Core. **Die in [SECURITY](../../SECURITY.md) geforderten Grenzen sind in dieser Topologie nicht erzwungen.** Der Einzelcontainer kann sie nicht erzwingen, weil der Qoder-Prozess im selben Container wie Datenbank, Secrets und Netzwerk des Core liegt.

Das ist eine gezielte Architekturentscheidung: Eine produktive Qoder-Route benötigt einen **isolierten Adaptercontainer**. Er ist in v0.0.2 nicht implementiert. Anforderungen an ihn: keine privilegierten Rechte, `cap_drop ALL`, `no-new-privileges`, schreibgeschütztes Rootfs, kein Docker-Socket, kein Host-Dateisystem, kein gemeinsames Netz mit dem Core, Allowlist nur für die Qoder-Ziele, begrenztes tmpfs für das Auftragsverzeichnis.

Solange der Adaptercontainer fehlt, belegt ein Negativtest nur das Verhalten der Laufzeit und keine erzwungene Grenze. Die Qoder-Route bleibt daher deaktiviert.

**Fortschreibung 13.12.2026** — Dieser Abschnitt beschreibt den Stand vor `d42dbfc`. Seither läuft der Adapter als eigener Container `worker-mcp-qoder` mit eigenem Netz ohne Ausweg, ohne Core-Mounts und ohne Docker-Socket; der Kontrollkanal ist ein Unix-Domain-Socket. Nachweise, Messwerte und die offenen Grenzen stehen im [Isolationsbericht](V0_0_2_ISOLATION_REPORT.md). An der Aktivierung ändert das nichts: die Route bleibt deaktiviert, bis der Egress auf ein freigegebenes Ziel durchgesetzt und nachgewiesen ist.

## 4 Offene technische und vertragliche Blocker

| Nr. | Blocker | Wirkung |
| --- | --- | --- |
| T-1 | Kein isolierter Adaptercontainer | Sicherheitsgrenzen nicht erzwungen; Stufe B und C aus Messschritt 4 nicht durchführbar |
| T-2 | Werkzeug-, Agenten-, Skill- und Slash-Kommando-Oberfläche nicht unterdrückbar belegt | Fähigkeiten werden gemeldet; Unterdrückung nur über `--tools ""` und `--disallowed-tools *` versucht |
| T-3 | Sitzungssegmente und `state.json` trotz `--no-session-persistence` | Entstehen im Auftragsverzeichnis und werden mit ihm entfernt; Ursache unbekannt |
| T-4 | Prompttragende Diagnosedateien | Werden mit dem Auftragsverzeichnis entfernt und nie protokolliert; die Tokenprüfung sucht den wörtlichen Token, eine maskierte Variante würde nicht erkannt |
| T-5 | Telemetrieversuch aus Messschritt 3 | Herkunft unbekannt; im Einzelcontainer nicht verhinderbar |
| T-6 | Rund 12 s Nachlaufphase | Ursache unbekannt; verhindert eine frühere Rückgabe |
| T-7 | Tokens und Kontingent headless nicht abrufbar | `PROVIDER_QUOTA_UNVERIFIED`; Kontingent darf nicht als unbegrenzt behandelt werden |
| T-8 | `total_cost_usd` wird nicht erfasst | Creditpfad ist maßgeblich; USD bleibt für Qoder unbekannt |
| T-9 | Nur ein gemessener Lauf aus Messschritt 3 | Keine Statistik über mehrere Läufe, keine Aussage zur Streuung |
| T-10 | Hardware DS423+ (J4125, kein AVX2) ungetestet | CPU-Bedarf der eigenständigen CLI auf dem NAS nicht gemessen |
| T-11 | tmpfs `/tmp` in `docker-compose.yml`: 16 MiB, `noexec`, Speichergrenze 512 MiB | Messschritt 3 lief mit 128 MiB tmpfs, 1024 MiB Speicher und `pids-limit 128`; ob 16 MiB für ein Auftragsverzeichnis genügen, ist nicht verifiziert. Nicht geändert |
| T-12 | Restrisiko PID-Wiederverwendung beim Nachklang-Kill | Theoretisch; im Container durch Prozessgruppen begrenzt |
| T-13 | Windows kann Nachfahren nicht beenden | Produktivziel ist Linux; Verhalten ist dokumentiert |
| V-1 | Vertragliche Zulässigkeit des automatischen, unbeaufsichtigten Betriebs mit persönlichem Zugang ungeklärt | Kein produktiver Dauerbetrieb |
| V-2 | Kontingentgrenzen für automatischen Betrieb headless nicht abrufbar | Keine belastbare Kosten- und Kontingentplanung |

## 5 Negativtests für Messschritt 4

Vollständig vorbereitet in [V0_0_2_STEP4_TEST_PLAN.md](../poc/V0_0_2_STEP4_TEST_PLAN.md): Stufe A offline mit Mock-Prozessen, Stufe B mit zehn einzeln freizugebenden authentifizierten Aufrufen und synthetischen Daten, Stufe C für technisch erzwungene Sperren im Adaptercontainer, dazu Abbruch- und Stop-Kriterien.

## 6 Budgetvorschlag für Live-Tests

Obergrenze zur Entscheidung, keine Festlegung. Zahlenbasis ist der einzige gemessene Wert aus Messschritt 3: `0,02496357142857143` Credits für einen einfachen Auftrag.

| Posten | Vorschlag |
| --- | --- |
| Abrechenbare Aufrufe | höchstens 10, einer je Zeile B1 bis B10 |
| Creditdeckel je Auftrag | `WORKER_QODER_CREDIT_BOUND=0.1` |
| Creditdeckel je Auftrag (Server) | `WORKER_REQUEST_LIMIT_CREDITS=0.1` |
| Creditdeckel für das Testfenster | `WORKER_MONTH_LIMIT_CREDITS=1.0` |
| Erwartete Summe bei gleichem Verbrauch wie in Messschritt 3 | rund 0,25 Credits |
| Wiederholungen, Creditkäufe | keine |

Der lokale Deckel ist eine Reservierung und kein vom Anbieter garantierter Kostendeckel. Maßgeblich ist der unabhängige Kontoabgleich.

## 7 Voraussetzungen für beaufsichtigtes Dogfooding

1. Isolierter Adaptercontainer implementiert und Stufe C bestanden.
2. Stufe B vollständig ausgeführt, jeder Aufruf einzeln freigegeben, kein Abbruchkriterium ausgelöst.
3. V-1 und V-2 geklärt oder ausdrücklich vom Betreiber als Risiko übernommen.
4. Unabhängiger Kontoabgleich vor und nach jedem Aufruf möglich.
5. Creditgrenze je Auftrag und Monatsgrenze gesetzt; keine automatischen Wiederholungen, kein Modell-Fallback.
6. Betreiber ist während jedes Auftrags anwesend; ein Auftrag, ein Versuch.
7. Route bleibt standardmäßig deaktiviert und wird je Auftrag freigeschaltet.

## 8 Voraussetzungen für produktiven Dauerbetrieb

1. Alle Punkte aus Abschnitt 7 erfüllt.
2. Messreihe über mehrere Läufe auf der Zielhardware mit Latenz-, Credit- und Fehlerstatistik.
3. Größe des tmpfs für das Auftragsverzeichnis auf dem NAS verifiziert.
4. Beaufsichtigter Dauerlauf mit Ledger- und Kontoabgleich ohne Befund.
5. Backup- und Restore-Übung des Ledgers auf dem NAS.
6. Erreichbarkeit über den bestehenden Synology Reverse Proxy mit HTTPS, Authentifizierung auch im LAN, keine zusätzliche WAN-Portfreigabe.
7. Vertragliche Fragen aus V-1 und V-2 beantwortet.
8. Die dynamische Provider-Auswahl bleibt v0.0.3 vorbehalten und ist nicht Teil dieser Freigabe.

## 9 Abgrenzung

Nicht ausgeführt: echte Qoder-Inferenz über Messschritt 3 hinaus, abrechenbare Aufrufe, Auslesen produktiver Zugangsdaten, NAS- oder Netzwerkänderungen, Git-Pushes, Implementierung von v0.0.3, Tests auf der DS423+, Dauerlauf, `go test -race` lokal unter Windows.
