# Worker MCP v0.0.1 – Unabhängiger Code- und Security-Review

**Prüfer:** DeepSeek Flash (unabhängig von der Umsetzung durch MiniMax/Astra)
**Datum:** 12.12.2026
**Basis:** `236b709` (Planung) bis `6c6919f` (Implementierungsstand), Branch `main`
**Prüfgegenstand:** vollständiger Diff `236b709..6c6919f` (46 Dateien, 7.400 Zeilen), Anwendungscode, Tests, Skripte, Docker-/Compose-Artefakte und Dokumentation
**Arbeitsbaum:** beim Prüfbeginn sauber (`git status --short` leer); es wurden keine Anwendungsdateien geändert.

Dieser Review ersetzt weder die Freigabe durch Astra noch die Betreiberfreigabe. Er ist kein Benchmark und kein Nachweis für Wirtschaftlichkeit. Es wurden keine abrechenbaren Provider-Aufrufe, keine NAS-Zugriffe, keine Änderungen an Fremdsystemen und keine Git-Commits oder Pushes durchgeführt. Es wurde ausschließlich diese Datei erstellt.

## 1. Ergebnisüberblick

| Bereich | Urteil | Kurzbegründung |
| --- | --- | --- |
| Lokale Weiterentwicklung | **GO** | Suite, Vet, Race und Prozess-Smoke grün; Befunde sind für Mock-Betrieb nicht blockierend. |
| Erster überwachter Live-Aufruf | **CONDITIONAL GO** | Auftrag, Budget und Abbruchregeln sind sauber vorbereitet; Bedingungen: Overhead-Konfiguration, exakte Modell-/Endpunktprüfung am Versuchstag, Schlüssel- und Kontoabgleich, Go-Patch empfehlenswert. |
| Dogfooding (regelmäßige Nutzung, synthetische/freigegebene Daten) | **CONDITIONAL GO** | Erst nach Behebung von H-1, M-1, M-2 und Go-1.27.5; M-3 (Entsperrpfad) sollte vorher geklärt sein. |
| v0.0.2 | **CONDITIONAL GO für Planung/Spezifikation** | Architektur ist erweiterbar; Implementierungsstart erst nach H-1/H-2 und Auswertung des ersten Live-Aufrufs. |
| Produktivbetrieb auf der Synology | **NO-GO** | TLS-/Proxy-Pfad, NAS-Restore, 24-h-Test, Hardware-/Kernel-Prüfung, Go-Patch und Betriebsrunbooks fehlen; identisch mit den offenen Punkten des Berichts. |

**Kein CRITICAL-Befund.** Doppelversand, Doppelbuchung, Budgetumgehung, unauthentifizierter Zugriff und Secret-Abfluss konnten nicht nachgewiesen werden; die entsprechenden Negativtests und Probes bestätigen die Schutzwirkung. Die schwersten Befunde betreffen die dauerhafte Siedlung nach Abbruch (H-1) und den veralteten Go-Patchstand (H-2).

## 2. Prüfmethode: selbst ausgeführt vs. nur gesichtet

### 2.1 Selbst ausgeführt

| Prüfung | Ergebnis |
| --- | --- |
| `git status`, `git log`, Diff `236b709..6c6919f` | Arbeitsbaum sauber, 46 Dateien vollständig gelesen |
| `gofmt -l .` | leer |
| `go vet ./...` | ohne Befund |
| `go test ./... -count=1` (Windows-Host, Go 1.27.4) | alle Pakete grün (Provider-Paket ohne eigene Tests) |
| Docker `--target race` mit `--no-cache-filter race` (Linux, CGO) | `go test -race ./...` frisch ausgeführt, 23,4 s, Exit 0 |
| `govulncheck ./...` (frisch) | Exit 3: 4 erreichbare Standardbibliothek-Lücken; 2 weitere in importierten Paketen ohne erreichbaren Aufruf; 0 in benötigten Modulen |
| Mock-Proben A–F in isolierter Kopie (`D:\tmp\review-src`) | siehe Abschnitt 3; Abbruch-, Overrun-, Monatsbindungs-, Größen-, IPv6- und Limiter-Verhalten belegt |
| Prozess-Smoke mit Mock-Provider (`127.0.0.1:18084`, außerhalb des Repos gebaut) | `/ready` = ready; 401 ohne Token; `initialize`/`tools/list`/`tools/call` ok; identischer Retry `duplicate=true`, `attempts=1`; 200.068-Byte-POST → **413**; Serverlog ohne Fehler |
| Web-Prüfungen | OpenRouter-Doku (`usage.include` veraltet/ohne Wirkung, `usage.cost` immer enthalten; `max_price` in USD je 1 Mio. Token), `golang:1.27.5-alpine` Digests, musl-1.2.5-Release-Notes (keine neuen Kernel-Anforderungen) |

Mock-Proben (nur Mock-Provider, keine echten Aufrufe), jeweils als temporäre Tests außerhalb des Repos:

- **A – Abbruch nach Send:** Antwort `PROVIDER_CANCELLED` mit Unsicherheit; DB danach `attempt=sent`, Monatsreservierung `open`, Request `in_progress`; Duplikat `IN_PROGRESS`; `Recover` → `released=0 held=1`; Duplikat danach `UNRESOLVED_BILLING`; Provider-Aufrufe = 1.
- **B – Overrun:** gemeldete Kosten 0,02 USD > reservierte 0,01 USD; Antwort `ok` mit Unsicherheit; Route blockiert; zweiter Auftrag `ROUTE_BLOCKED`; Monat mit 0,02 USD belastet; Provider-Aufrufe = 1.
- **C – Unbekannte Nutzung:** Versuch bleibt `held`, Monat mit dem Bound belastet; zweiter Auftrag `BUDGET_EXCEEDED` (Monat); Provider-Aufrufe = 1.
- **D – Größen:** `policy.Schema()` 1.346 B (formatierter Rohtext), `ToolDescription()` 561 B, typische Erfolgsantwort 307 B, typische Fehlerantwort 120 B.
- **E – IPv6:** `[::1]` erlaubt, `[::1]:8080` mit Default-Allowlist abgelehnt.
- **F – Limiter:** abgelehnte Anfragen verlängern das Fenster nicht; Reset exakt an der Fenstergrenze.

Der Prozess-Smoke bestätigt zusätzlich den vom Bericht genannten Wert `schema_bytes=1288` für das tatsächlich ausgelieferte `tools/list`-Schema (siehe 4.1).

### 2.2 Nur gesichtet, nicht ausgeführt

- Echter OpenRouter-Aufruf (verboten), Kontoabgleich, Schlüsselprüfung gegen den Anbieter.
- TLS-Terminierung/Reverse Proxy, SSE, Abbruch und Wiederverbindung über den Proxy.
- Zugriff von einem zweiten LAN-Gerät und aus einem gesperrten Netz.
- Synology-Hardware (DS423+, J4125, DSM-Kernel, Container-Manager-Compose), 24-h-Beobachtung.
- Restore-Probe auf der NAS mit echten Daten, Migrationstest mit Fehlerinjektion.
- Codex mit `turn/start` und Premiumkontingent, Qoder-Pfad.

## 3. Befunde

### H-1 (HIGH, Blocker für Dogfooding/Produktion): Siedlung nach Client-Abbruch oder Shutdown-Timeout geht verloren

**Dateien:** `internal/execute/service.go:253`, `:271-274`, `:340`, `:367-372`; `internal/ledger/ledger.go:405-408`, `:418-420`; `cmd/worker-mcp/main.go:204-217`

**Beschreibung.** `prov.Infer` läuft mit `orderCtx`, das aus dem Client-Kontext abgeleitet ist (`service.go:169`). Bricht der Client ab, wird `orderCtx` abgebrochen. Die anschließende Siedlung `s.settle(orderCtx, ...)` öffnet die Transaktion mit dem bereits abgebrochenen Kontext (`ledger.go:405`), scheitert und wird nur geloggt (`service.go:367-372`). Der Versuch bleibt dauerhaft auf `sent`, die Reservierung auf `open`, der Request auf `in_progress`, bis der Prozess neu startet und `Recover` den Zustand auf `held` setzt. Beim Shutdown ist es dasselbe Muster, wenn `srv.Shutdown` nach 20 s `srv.Close()` auslöst und damit den Handler-Kontext beendet.

**Wirkung.** Kein Geldverlust und kein Doppelversand: die Reservierung bleibt gebunden, der Monat bleibt belastet. Aber die zugesagte Idempotenz-Semantik „ein Duplikat liefert den Endzustand“ gilt erst nach Neustart: Vorher antwortet derselbe `request_id` mit `IN_PROGRESS` („order still in flight“), obwohl kein Auftrag mehr läuft. Ein Neustart ist operativ nötig, um `UNRESOLVED_BILLING` zu erhalten. Das ist ein Konsistenz- und Betriebsfehler im Kernversprechen, kein Buchungsfehler.

**Reproduktion.** Probe A (Mock, Delay 200 ms, Abbruch direkt nach Send): `attempt=sent`, `request_reservation=open`, `request_status=in_progress`; Duplikat `IN_PROGRESS`; nach `Recover` `released=0 held=1`; Duplikat `UNRESOLVED_BILLING`; Provider-Aufrufe 1. Der Bericht deckt den SIGKILL-Fall ab (`released=0 held=1`), nicht diesen Client-Abbruch-Fall.

**Kleinste sinnvolle Korrektur.** Siedlung nach dem Senden mit einem vom Client entkoppelten Kontext ausführen (`context.WithoutCancel(ctx)` plus kurzer eigener Timeout) bzw. `settle` immer mit einem Server-Kontext aufrufen; die Siedlung ist die letzte, kurze DB-Operation. Alternativ `Recover`-Logik zusätzlich online anstoßen ist nicht nötig, wenn die Siedlung robust ist. `Recover` bleibt als Absturz-Fallback unverändert.

**Erforderliche Regressionstests.** (1) Abbruch während `Infer` → Versuch `held`, Request `unresolved`, Duplikat ohne Neustart `UNRESOLVED_BILLING`, kein zweiter Provider-Aufruf. (2) Shutdown mit laufendem Auftrag jenseits der Grace-Zeit → gleicher Endzustand nach Beendigung; kein `sent`/`open`/`in_progress` als Endstand. (3) Bestehender SIGKILL-/`Recover`-Test bleibt grün.

**Einstufung.** Blocker für Dogfooding und Produktion; nicht blockierend für lokale Entwicklung und den einen überwachten Live-Aufruf (dort greift notfalls der dokumentierte Neustart).

### H-2 (HIGH, Blocker für NAS/Produktion): Vier erreichbare Standardbibliothek-Lücken in Go 1.27.4

**Dateien:** `Dockerfile:3-4` (Go-Basisimage `golang:1.27.4-alpine@sha256:70bd7dde…`), `go.mod:3` (`go 1.27.4`)

**Beschreibung.** Frisches `govulncheck` (Exit 3) bestätigt die vier Meldungen des Berichts mit erreichbaren Pfaden:

| ID | Thema | Beispielpfade | Behoben in |
| --- | --- | --- | --- |
| GO-2026-7052 | HTTP/2-Trailer-CPU-Verbrauch | `internal/mcpx/server.go:10`, `internal/health/health.go:63-64` | go1.27.5 |
| GO-2026-7051 | IDNA-CPU-Verbrauch in `net/http` | `internal/health/health.go:59` | go1.27.5 |
| GO-2026-7049 | HTTPS-Proxy-HTTP/2-Pooling | `internal/health/health.go:59` | go1.27.5 |
| GO-2026-7038 (CVE-2026-97050) | Speicherlast durch ungenutzte JSON-Fehler | `internal/policy/policy.go:119`, `internal/execute/service.go:68`, `internal/health/health.go:49`, `internal/provider/openrouter/openrouter.go:330` | go1.27.5 |

Zusätzlich meldet der Scan zwei Lücken in importierten Paketen ohne erreichbaren Aufruf und keine in benötigten Modulen; das deckt sich mit dem Bericht.

**Wirkung.** Für den lokalen Loopback-Betrieb mit einem Client ist die Exposition klein: Die JSON-Dekodierung erfolgt erst nach Authentifizierung, der Body ist auf 131.072 B begrenzt, und die HTTP/2-Clientpfade sprechen nur den festen OpenRouter-Endpunkt. Für einen dauerhaft erreichbaren Dienst hinter TLS/Proxy ist die Lage anders (CPU-/Speicher-DoS über Anfragepfade, Proxy-Pooling); dort ist der Patchstand ein Produktionsblocker. Der Patch selbst ist ein Minor-Update und für einen statischen Build risikoarm.

**Reproduktion.** `govulncheck ./...` mit Go 1.27.4, Ausgabe wie oben; die Trace-Zeilen sind im Scan enthalten.

**Kleinste sinnvolle Korrektur.** `GO_IMAGE` auf `golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1` (Manifest-Liste; linux/amd64-Manifest `sha256:8880bf9b77fb0f31eaf36b526f5a11eeaa808318e3d54468af6ec8771f2229fb`) anheben, `go.mod` auf `go 1.27.5` setzen, neu bauen und die Suite wiederholen. Das Laufzeit-Image (`alpine:3.23`) muss dafür nicht geändert werden, weil das Binary statisch ist; die Digest-Pin-Strategie bleibt erhalten. Das Basisimage wurde im Review bewusst nicht geändert.

**Erforderliche Regressionstests.** Vollständige Suite inkl. Race frisch; `govulncheck` Exit 0; Reproduzierbarkeitsvergleich des neuen Binaries; Doku/Labels (`VERSION`, `SOURCE_SHA`) unverändert korrekt.

**Einstufung.** Blocker für NAS/Produktion; vor Dogfooding empfohlen; für den einzelnen überwachten Live-Aufruf per direktem Endpunkt vertretbar, aber billig vermeidbar (siehe Urteile).

### M-1 (MEDIUM, vor Dogfooding): Ein einziges Ratenlimit zählt Protokoll- und Discovery-Verkehr mit

**Dateien:** `internal/httpx/guard.go:68-74` (Limit nach Auth für jeden POST), `:126-168` (festes Fenster), `internal/config/config.go:88-94` (Default 30/60 s)

**Beschreibung.** Nach Host-, Origin-, Auth- und Scope-Prüfung wird jeder authentifizierte POST gezählt, bevor der MCP-Handler ihn interpretiert: `initialize`, `notifications/initialized`, `tools/list`, `tools/call`, Pings, sogar fehlerhaftes JSON. Der Prozess-Smoke zeigt vier gezählte POSTs pro Sitzung; ein Codex-Start mit zwei Sessions verbraucht entsprechend mehr. Der Bericht dokumentiert die daraus entstandenen 429-Fehler. Abgelehnte Anfragen verlängern das Fenster nicht (Probe F), und das Limit wird pro Token geführt; mehrere Clients mit eigenen Tokens stören sich nicht.

**Wirkung.** Kein Sicherheitsverlust, aber Verfügbarkeitsproblem und falsche Anreize: Discovery wird bestraft, während die eigentlich kostenwirksame Operation keine eigene, strengere Grenze hat. Die Geldgrenzen (Auftragsbudget, Monatslimit, Key-Quota, serieller Slot) bleiben davon unberührt.

**Kleinste sinnvolle Korrektur.** Zwei Stufen, beide konfigurierbar: Transportlimit für alle POSTs pro Client (z. B. 120/min, Default anheben) und Auftragslimit nur für `tools/call` auf `worker_execute` (z. B. 10/min). Kein Entfernen der Limits; die vorhandene Struktur kann um einen zweiten Zähler im Tool-Handler ergänzt werden. Unauthentifizierte Flut bleibt Aufgabe des Proxys; dort zusätzlich Verbindungs-/Ratenlimits vorsehen.

**Erforderliche Regressionstests.** Limiter-Tests für beide Stufen (Discovery zählt nur Transport, Auftrag zählt beides); 429-Verhalten mit `Retry-After`; Smoke mit zwei Sitzungen und mehreren Discovery-Aufrufen; Nachweis, dass abgelehnte Aufträge kein Budget verbrauchen.

**Einstufung.** Kein Blocker für lokale Entwicklung/Live-Aufruf; vor Dogfooding beheben oder den Transportwert bewusst und dokumentiert anheben.

### M-2 (MEDIUM, vor Live-Aufruf): Input-Bound unterschätzt ohne konfigurierten Overhead

**Dateien:** `internal/provider/openrouter/openrouter.go:117-152` (Bound = Aufgaben-/Kontextbytes + `InputOverheadTokens`), `internal/config/config.go:220-222` (Default 0), `config.env.example:56` (Beispiel 64), `docs/V0_0_1_FIRST_DELEGATION.md:71` (setzt 64)

**Beschreibung.** Der erzwungene Input-Bound zählt nur die Nutzbytes plus konfigurierten Overhead. Der Adapter sendet zusätzlich Systemanweisungen und Nachrichtenrahmen; deren Tokens fehlen bei Default 0 im Bound. Die vorbereitete Delegation setzt 64, der Code-Default ist 0. Bei einem Reasoning-Modell kommt hinzu, dass `WORKER_OR_REASONING_OUTPUT_BOUND` ebenfalls default 0 ist.

**Wirkung.** Bei fehlender Konfiguration ist der Deckel zu klein. Ein gemeldeter Kostenwert oberhalb des Bounds löst den Overrun-Pfad aus: Route wird blockiert, Monat wird mit den gemeldeten Kosten belastet, Differenz zum eigentlichen Monatsziel bleibt begrenzt, aber vorhanden. Für den vorbereiteten Aufruf mit 64 ist der Effekt klein; der Default bleibt eine Falle.

**Kleinste sinnvolle Korrektur.** Für den OpenRouter-Provider einen Mindestwert erzwingen (z. B. 64) oder den System-Prompt-Anteil automatisch mitzählen; `ReasoningOutputBound` bei Reasoning-Modellen verpflichtend dokumentieren und im Delegationsblatt aufnehmen. Keine Änderung der Bound-Logik selbst nötig.

**Erforderliche Regressionstests.** Estimate-Test, der den Bound inklusive Overhead prüft; Konfigurationstest, der 0 für OpenRouter ablehnt oder auf das Minimum hebt; Overrun-Test bleibt grün.

**Einstufung.** Vor Live-Aufruf konfigurieren (Dokument tut das); Code-Default vor Dogfooding korrigieren.

### M-3 (MEDIUM, Betrieb): Eine blockierte Route hat keinen Entsperrpfad

**Dateien:** `internal/ledger/ledger.go:574-587` (`Block`/`ClearBlocks`), `:288-295` (Prüfung), `internal/execute/service.go:327-330` (Block bei Overrun)

**Beschreibung.** `ClearBlocks` hat keinen Aufrufer in `cmd` oder `internal`. Nach einem Overrun bleibt die Kombination Provider/Modell dauerhaft blockiert; die einzige Abhilfe ist eine manuelle SQLite-Änderung. Ein dokumentierter Befehl oder Runbook-Schritt fehlt.

**Wirkung.** Ein einzelner Overrun kann den Dienst bis zum manuellen Eingriff lahmlegen. Das ist konservativ beabsichtigt, aber operativ unvollständig; besonders relevant auf der NAS, wo niemand schnell eine DB-Konsole öffnet.

**Kleinste sinnvolle Korrektur.** Kleiner CLI-Unterbefehl (z. B. `worker-mcp unblock --provider … --model …`) mit Bestätigung und Audit-Log, oder ein dokumentierter, getesteter SQLite-Befehl plus Runbook. Die Sperre selbst bleibt bestehen.

**Erforderliche Regressionstests.** Block → Auftrag abgelehnt; Clear → nächster Auftrag läuft; Audit-/Logeintrag vorhanden.

**Einstufung.** Vor Dogfooding klären, spätestens vor Produktion; kein Blocker für lokale Entwicklung.

### M-4 (MEDIUM, vor NAS-Produktion): Restore-Prozess ist beschrieben, aber nicht als sichere Befehlsfolge operationalisiert

**Dateien:** `DEPLOYMENT.md:13` (Eigentümer-/Rechte-Voraussetzung, Symptom `1544`), `:42` (Restore-Probe mit `integrity_check`), `Dockerfile:59-62` (`/data 0700`, UID 10001), `docker-compose.yml` (benanntes Volume)

**Beschreibung.** Die Voraussetzung ist korrekt dokumentiert: Ein restauriertes Datenverzeichnis muss UID 10001 gehören, Verzeichnis `0700`, DB `0600`; sonst bricht der Start mit `attempt to write a readonly database (1544)` ab, statt fehlerhaft zu laufen. Was fehlt, ist ein kopierbarer Runbook-Ablauf mit Preflight (Ownership prüfen, `PRAGMA integrity_check`, Schema-Version, Zeilenzahlen, offene Reservierungen), und die NAS-Restore-Probe selbst (`DEPLOYMENT.md:15` listet sie als offen).

**Wirkung.** Ein erfahrener Betreiber kann den Fehler beheben; unter Zeitdruck ist die Fehlermeldung kryptisch, und ein übersehener Preflight kann zu einem falschen „leeren“ Ledger oder einem Startabbruch führen. Für einen Produktionsdienst ist die Anweisung gut, aber nicht ausreichend betriebssicher.

**Kleinste sinnvolle Korrektur.** Runbook-Abschnitt mit konkreten Befehlen (Stopp, Volume kopieren, `chown -R 10001:10001`, Rechte setzen, Integritäts-/Zählimpulse, Start ohne Provider, Abgleich), zusätzlich Startwarnung bei nicht schreibbarem Datenverzeichnis. Keine Codeänderung an der Datenbank nötig.

**Erforderliche Regressionstests.** Lokaler Restore-Drill nach Runbook (neues Volume, Ownership-Fehlerfall, Integrität, Zeilenzahlen, Duplikat-Replay, neuer Auftrag); NAS-Drill bleibt separat.

**Einstufung.** Produktionsblocker auf der NAS; für lokale Entwicklung nicht relevant.

### L-1 (LOW): IPv6-Allowlist-Eintrag matcht nur ohne Port

**Dateien:** `internal/httpx/guard.go:79-91`, `internal/config/config.go:83`

`net.SplitHostPort("[::1]:8080")` liefert `::1`, die Allowlist enthält aber `[::1]` mit Klammern; `[::1]:8080` wird deshalb abgelehnt (Probe E). Ein IPv6-Zugriff mit Port scheitert trotz dokumentierter Allowlist. **Korrektur:** beim Vergleich Klammern normalisieren oder beide Formen prüfen; **Test:** `hostAllowed` mit `[::1]`, `[::1]:8080`, `localhost:8080`.

### L-2 (LOW): Fingerprint-Trennzeichen ist mehrdeutig

**Datei:** `internal/policy/policy.go:246-252`

Der Hash verkettet `task=`/`context=` mit `\n`. Die Paare `task="x\ncontext=y", context=""` und `task="x", context="y\ncontext="` ergeben denselben Fingerprint. Ein identischer `request_id` mit anderer Aufteilung wird dann als Duplikat repliziert statt als `DUPLICATE_REQUEST_MISMATCH` abgelehnt. Kein zweiter Provider-Aufruf, kein Geldverlust, aber die Mismatch-Zusage ist in diesem konstruierten Fall durchbrochen. **Korrektur:** Längenpräfix oder JSON-Kodierung im Hash; **Test:** das kollidierende Paar.

### L-3 (LOW): 413 ist nicht in der automatisierten Suite

**Datei:** `internal/mcpx/server.go:45-52` (`MaxRequestBodyBytes`)

Die Grenze wirkt (Prozess-Smoke: 200.068-B-POST → 413), aber die Offline-Suite enthält keinen 413-Test; der Nachweis stammt aus der manuellen Container-Qualifikation. **Korrektur/Test:** httptest-Fall mit 131.073 B gegen den Guard-/MCP-Pfad.

### L-4 (LOW): Schema nennt Zeichen, der Server prüft Bytes

**Datei:** `internal/policy/policy.go:228-244` (Byte-Prüfung) vs. `:261-263` (`maxLength` in Zeichen)

Ein Task mit vielen Mehrbyte-Zeichen kann innerhalb von `maxLength` liegen und trotzdem mit `VALIDATION_FAILED` abgelehnt werden. **Korrektur:** Beschreibung auf Bytes umstellen oder Schema an die Byte-Grenze angleichen; **Test:** Mehrbyte-Eingabe an der Grenze.

### L-5 (LOW): Tokens ohne Ablaufdatum werden akzeptiert; Rotation erfordert Neustart

**Dateien:** `internal/auth/auth.go:83-112` (leeres Ablaufdatum erlaubt), `:55-73` (keine Pflichtprüfung), `SECURITY.md:39` (Ablauf gefordert)

Die Anforderung „kurzlebige Test-Bearer mit Ablauf“ wird unterstützt, aber nicht erzwungen; eine handgeschriebene Zeile ohne Ablauf wäre unbegrenzt gültig. Zudem werden Tokens nur beim Start geladen; Widerruf/Rotation erfordert einen Neustart. **Korrektur:** Ablauf für den Produktivbetrieb verpflichtend machen oder beim Start warnen; Neustart-Anforderung dokumentieren; **Test:** `NewStore` mit ablauf- und ablaufosem Eintrag.

### L-6 (LOW): Identischer Retry nach Versand-freier Ablehnung repliziert den Fehler

**Dateien:** `internal/ledger/ledger.go:266-280` (Retry nur bei `released` ohne gespeicherte Antwort), `internal/execute/service.go:213-251`

Nach einer Pre-Send-Ablehnung (z. B. Quota) wird die Antwort gespeichert und der Versuch freigegeben; derselbe `request_id` liefert den gespeicherten Fehler statt eines neuen Versuchs. Das ist konservativ und dokumentierbar, aber für Clients überraschend. **Korrektur:** entweder dokumentieren (neue `request_id`) oder Retry erlauben, wenn kein Send-Marker gesetzt wurde; **Test:** Retry nach Quota-Ablehnung.

### L-7 (LOW): `format=json` ist nur ein Hinweis

**Dateien:** `internal/provider/openrouter/openrouter.go:453-458`, `internal/execute/service.go:278-289`

Die Antwort meldet `format=json`, ohne zu prüfen, ob der Inhalt gültiges JSON ist; der Master muss selbst validieren. **Korrektur:** bei `format=json` optional validieren und eine Unsicherheit setzen; **Test:** nicht-JSON-Antwort bei `format=json`.

### L-8 (LOW): Beispiel-Subprovider in der Konfigurationsvorlage großgeschrieben

**Datei:** `config.env.example:52` (`# WORKER_OR_SUBPROVIDER=Azure`)

OpenRouter-Slugs sind kleingeschrieben; ein wörtliches Übernehmen kann die Routing-Prüfung scheitern lassen (kein billiger Fehlaufruf, aber ein vermeidbarer Fehlversuch). **Korrektur:** `azure` oder Platzhalter verwenden; Messblatt um Modell-ID/Slug/Preise ergänzen.

### L-9 (LOW): Runtime-Pakete im Image nicht versioniert

**Datei:** `Dockerfile:56` (`apk add --no-cache ca-certificates tzdata`)

Der Build ist über die Basis-Digests reproduzierbar, die apk-Pakete werden aber bei jedem Build frisch aufgelöst. **Korrektur:** Versionen pinnen oder dokumentieren, dass der Runtime-Layer bewusst mitwandert; **Test:** Reproduzierbarkeitsvergleich dokumentieren.

### L-10 (LOW, Governance): Ergebnis-JSON wird gespeichert; Retention ist offen

**Dateien:** `internal/ledger/ledger.go:143`, `:422-429`, `SECURITY.md:21`

Prompts werden nicht gespeichert (nur der SHA-256-Fingerprint; Tasks/Context haben keine Spalte). Der Ergebnisinhalt wird für Replay absichtlich in `attempts.result_json` abgelegt und kann Prompt-Fragmente enthalten. `SECURITY.md:21` fordert, Retention und Deduplizierung vor Löschung zu klären; das ist weiterhin offen. Für synthetische/freigegebene Daten unkritisch; vor anderen Datenklassen Regelung und Löschpfad nötig. Keine unbeabsichtigte Prompt-Speicherung gefunden.

## 4. Prüfung der Aussagen des Implementierungsberichts

### 4.1 Bestätigt

- **Sicherheitsmodell:** Bearer-Hashes mit konstantzeitigem Vergleich über alle Einträge, Ablauf, Scopes, Host-Allowlist, strikter Origin, POST-only, Größen-/Zeitlimits vor teurer Verarbeitung, Health nur auf Loopback, keine Prompts im Ledger.
- **Budget:** Reserve → MarkSent → Settle in Transaktionen; Monatsfenster zählt `open`/`booked`/`held`; unbekannte Nutzung bleibt gebunden; Overrun blockiert die Route (Proben B/C).
- **Provider:** genau ein POST, keine Redirects, kein Retry/Fallback, `Proxy: nil`, feste Privatsphäre-Parameter (`only`, `allow_fallbacks:false`, `require_parameters:true`, `data_collection:"deny"`, `zdr:true`, `max_price`), Modellabgleich, Tool-Call-Ablehnung, 1-MiB-Antwortdeckel.
- **Idempotenz:** identischer Retry ruft den Provider nicht erneut auf (Probe A/Smoke, `attempts=1`).
- **Testlage:** Suite, Vet, frischer Race-Lauf und Prozess-Smoke grün; der Bericht nennt keine erfundenen Testergebnisse.
- **Offene Punkte:** Die im Bericht gelisteten Restpunkte (Go-Patch, TLS/Proxy, zweites Gerät, Restore auf NAS, 24 h, Migration) decken sich mit diesem Review.

### 4.2 Präzisiert, nicht widerlegt

- **Schema-Größe:** Der Bericht nennt 1.288 B. Das ist exakt die vom Client gemessene, servierte `inputSchema` (`tools/list`, normalisiert); der formatierte Rohtext von `policy.Schema()` misst 1.346 B. Beide Werte sind korrekt, je nach Messpunkt; kein Fehler.
- **`usage.include`:** Die frühere Annahme, es fehle im Payload, ist kein Befund: Der Parameter ist laut OpenRouter-Doku veraltet/ohne Wirkung, `usage.cost` wird immer geliefert. Der Adapter verlässt sich zu Recht darauf.
- **`max_price`-Einheiten:** USD je 1 Mio. Token, Umrechnung aus Nano-USD stimmt; bestätigt.
- **Testzahlen:** Die Suite ist grün; die genaue Zahl „105 Tests/92 Subtests“ wurde nicht erneut ausgezählt (nicht erforderlich für das Urteil).
- **J4125/AVX2:** `GOAMD64=v1`, CGO aus, `modernc.org/sqlite` rein Go, `segmentio/asm` mit Laufzeit-Dispatch; keine AVX2-Anforderung im Code erkennbar. Ein Hardware-Nachweis auf der DS423+ bleibt offen. musl 1.2.5 (Alpine 3.23) nennt in den Release-Notes keine neuen Kernel-Anforderungen; DSM 7.2 nutzt auf älteren Modellen Kernel 4.4.302, das ist ein Restrisiko, kein belegter Blocker. Container-Manager-Compose muss `name:`, `cpus`, `pids_limit` unterstützen; vor Ort prüfen.

## 5. Wirtschaftlichkeit und Token-Effizienz

Gemessen: serviertes Schema 1.288 B, Beschreibung 561 B, Instruktionen rund 250–300 B, also etwa 2,1–2,2 KB pro Sitzung an Werkzeug-Overhead; eine typische Erfolgsantwort 307 B, eine typische Fehlerantwort 120 B. Die Antwort wiederholt den Auftrag nicht, enthält keine Rohantwort und keine internen Details. Das ist für das Ziel „kompakte Ergebnisse“ plausibel effizient.

Die geforderten ≥20 % (Ziel 35 %) Netto-Einsparung sind aus dem Code **nicht beweisbar**. Sie hängen am Verhältnis von delegierter Aufgabe zu Overhead und am Premium-Verbrauch des Masters; dafür ist der A/B-Versuch nötig. Der vorbereitete Einzelaufruf ist ausdrücklich kein Benchmark und kein Einsparnachweis (`docs/V0_0_1_FIRST_DELEGATION.md:141-146`); das ist korrekt so. Urteil: Wirtschaftlichkeit derzeit **nicht bewertbar**, Mechanik sparsam, Nachweis offen.

## 6. Ratenlimit-Analyse im Detail

- **Was zählt:** jeder authentifizierte POST nach Auth/Scope, also `initialize`, `notifications/initialized`, `tools/list`, `tools/call`, Pings und fehlerhafte Anfragen. Nicht gezählt werden unauthentifizierte Anfragen (401 davor), GET/DELETE (405) und der Health-Port.
- **Was nicht getrennt wird:** Discovery/Tools-Liste und kostenwirksame Aufträge teilen sich ein Budget. Es gibt keine eigene Auftragsgrenze; die Geldgrenzen liegen im Ledger, nicht im Limiter.
- **Codex-Wirkung:** Ein Start mit zwei Sessions erzeugt mehrere POSTs; 30/min ist knapp, 429-Fehler sind dokumentiert. Ein Neustart des Clients verbraucht erneut Fensterbudget.
- **Missbrauch:** Der Limiter ist eine Verfügbarkeitsbremse, keine Geldbremse; Geld schützen Budget, Monatslimit, Key-Quota und der serielle Slot. Entfernen wäre falsch. Unauthentifizierte Flut begrenzt nur der Proxy; dort Verbindungs- und Ratenlimits vorsehen.
- **Mehrere Clients:** Limits sind pro Token; getrennte Tokens pro Client sind vorgesehen und sinnvoll.
- **Einfachste sichere Korrektur:** zwei Stufen (Transport z. B. 120/min pro Client für alle POSTs, Auftrag z. B. 10/min pro Client nur für `worker_execute`), beide konfigurierbar, abgelehnte Anfragen verlängern kein Fenster, `Retry-After` bleibt. Keine pauschale Entfernung.

## 7. Docker-/Synology-Bewertung

**Positiv geprüft:** Digest-gepinnte Basisimages, mehrstufiger Build, `gofmt`/`vet`/`test` im Test-Target, separater Race-Target, statischer Build mit `-trimpath`, Laufzeit als UID 10001, `/data` 0700, read-only Rootfs, `cap_drop: ALL`, `no-new-privileges`, 64 PIDs, 512 MiB, 1 CPU, `stop_grace_period: 30s`, Loopback-Portbindung, benanntes Volume, Secrets read-only, Logrotation, Healthcheck über das Binary. Compose- und Docker-Smoke sind dokumentiert; der Race-Lauf wurde frisch wiederholt.

**Restrisiken und offene Punkte:**

- TLS/Proxy, SSE, Abbruch und Wiederverbindung sind nicht geprüft; der Produktivbetrieb braucht diesen Nachweis.
- Hardware-/Kernel-Prüfung auf der DS423+ (J4125, Kernel 4.4.302, Container-Manager-Compose-Features) steht aus; ein lokaler AMD64-Test ersetzt sie nicht.
- Restore auf der NAS inklusive UID-10001-Ownership, `integrity_check`, Schema und Zeilenzahlen steht aus (M-4); lokal ist der Ablauf beschrieben und die Voraussetzung korrekt dokumentiert.
- Migrationen sind vorwärtsgerichtet; `migrate` lehnt eine neuere Schema-Version ab (`internal/ledger/ledger.go:77-107`). Ein Rollback nach Schemawechsel benötigt daher ein Restore, nicht nur ein altes Image; das sollte im Rollback-Runbook stehen.
- Der 24-h-Lauf mit Nachbarlast und die Portkonfliktprüfung (18082) fehlen.
- Secrets sind sauber getrennt (Datei, read-only, kein Echo); Token-Rotation erfordert einen Neustart (L-5).

**Urteil:** Für die NAS derzeit **NO-GO**; die Bedingungen decken sich mit `DEPLOYMENT.md:15` und dem Bericht.

## 8. Bewertung der vorbereiteten ersten echten Delegation

- **Auftrag:** gut abgegrenzt, synthetisch, deterministisch prüfbar, Master führt Tests selbst aus, keine Datei-/Netzrechte für den Worker. Annahmen und Abbruchregeln sind klar; `request_id`-Regeln korrekt.
- **Budget/Modell:** 0,01 USD Auftrag, 1 USD Monat, 800 Output-Tokens, Timeout 60 s; bei den im Dokument genannten Beispielpreisen liegt der Bound deutlich unter 0,01 USD. Modell-ID, Subprovider-Slug, Preise und ZDR sind am Versuchstag erneut zu prüfen; das Dokument verlangt das zu Recht. Für einen Reasoning-Kandidaten ist `WORKER_OR_REASONING_OUTPUT_BOUND` zu setzen, sonst kann der Output-Bound zu klein sein (M-2).
- **Datenschutz:** synthetisch, `cloud_allowed=true`, ZDR und `data_collection:"deny"` im Adapter; Schlüssel frisch, mit Limit und Ablauf, danach widerrufen. Kein Secret im Repo.
- **Messbarkeit:** Messblatt und Kontoabgleich sind vorhanden; Modell-ID/Slug/Preis sollten als Felder ergänzt werden. Der Aufruf belegt Funktion und Abrechnung, **nicht** die 20/35-%-Einsparung; das Dokument stellt das selbst klar.
- **Urteil:** als einzelner funktionaler Nachweis geeignet; **CONDITIONAL GO** unter den Bedingungen in Abschnitt 9.

## 9. Urteile mit Bedingungen

1. **Lokale Weiterentwicklung: GO.** Mock-Suite, Vet, Race und Prozess-Smoke sind grün; H-1 sollte zeitnah behoben werden, blockiert aber die lokale Arbeit nicht.
2. **Erster überwachter Live-Aufruf: CONDITIONAL GO.** Bedingungen: `WORKER_OR_INPUT_OVERHEAD_TOKENS=64` (oder korrigierter Default) aktiv; exakte Modell-ID, Subprovider-Slug, Preise und ZDR am Versuchstag geprüft; frischer Schlüssel mit hartem Limit und Ablauf, kein Management-Key; Budget 0,01/1 USD; eine `request_id`, kein Retry, Abbruchregeln; Konto vor/nach abgleichen und dokumentieren; für Reasoning-Modelle `ReasoningOutputBound` setzen. Go-1.27.5-Anhebung wird vor dem Aufruf empfohlen; ohne sie ist eine ausdrückliche Risikoakzeptanz für den direkten Loopback-Endpunkt nötig. Kein Einsparnachweis aus diesem Aufruf.
3. **Dogfooding: CONDITIONAL GO.** Erst nach H-1 (Siedlung nach Abbruch), M-1 (getrennte Limits), M-2 (Overhead erzwungen/konfiguriert), Go-1.27.5 und einem dokumentierten Entsperrpfad (M-3). Nur synthetische/freigegebene Daten, ein Slot, wöchentlicher Abgleich Monatsbuchung gegen Anbieterkonto.
4. **v0.0.2: CONDITIONAL GO für Planung/Spezifikation.** Die Provider-Schnittstelle und der Ledger sind adapterfähig; Qoder muss `Estimate` und eine verifizierbare Quota liefern oder als `BUDGET_UNVERIFIED` abgelehnt werden. Implementierungsstart erst nach H-1/H-2 und Auswertung des ersten Live-Aufrufs; die reine v0.0.2-Planung ist davon nicht blockiert.
5. **Produktivbetrieb auf der Synology: NO-GO.** Aufhebbar erst nach: TLS-/Proxy-Test inkl. SSE/Abbruch; Zugriff aus zweitem LAN und gesperrtem Netz; NAS-Restore-Drill (UID 10001, `integrity_check`, Schema, Zeilenzahlen, offene Reservierungen); 24-h-Lauf auf der DS423+ mit Nachbarlast; Container-Manager-Compose-Prüfung; Go 1.27.5; M-1/M-2/M-3; Backup-/Retention-/Rotationsregeln. Ein lokaler Linux-AMD64-Test ersetzt die NAS-Hardwareprüfung nicht.

## 10. Abgrenzung und Reproduktion

- Die Proben liegen außerhalb des Repositories in `D:\tmp\review-src` (`internal/reviewprobe/probe_test.go`, `internal/httpx/reviewprobe_test.go`, gebautes Prüfbinary, Smoke-DB und Log). Sie sind temporär und können gelöscht werden; im Repository wurde nur diese Datei angelegt.
- Der Prozess-Smoke lief mit `WORKER_PROVIDER=mock` auf `127.0.0.1`, mit einem nur lokal erzeugten Testtoken; es gab keinen Netzwerkaufruf zu einem Anbieter.
- Nicht durchgeführt: echter Provider-Aufruf, TLS/Proxy, zweites LAN-Gerät, NAS-Zugriff, Hardware-/24-h-Test, Codex-Turn, Qoder. Aussagen dazu sind ausdrücklich als offen markiert.
- Keine Anwendungscode-Änderung, keine Fehlerkorrektur, keine Änderung von Sicherheitsanforderungen, keine Änderung des Basisimages, keine Git-Commits oder Pushes.

**STOP.** Dieses Review ist damit abgeschlossen.
