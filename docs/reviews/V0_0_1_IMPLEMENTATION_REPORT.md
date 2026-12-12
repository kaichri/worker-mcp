# v0.0.1 · Implementierungsbericht

**Stand 12.12.2026.** Ausgangscommit `236b709`, Code-Abschlusscommit `b5e1b7f`. Dieser Bericht beschreibt den geprüften Stand des Codes. Der Dokumentationscommit folgt auf `b5e1b7f` und ändert keinen Anwendungscode.

## Ergebnis

v0.0.1 ist vollständig im vereinbarten Umfang implementiert und lokal qualifiziert. Es gab keinen abrechenbaren Provideraufruf, kein Deployment, keinen Push und keine Änderung an fremden Systemen. Der OpenRouter-Adapter ist ausschließlich gegen lokale HTTP-Testserver geprüft.

**Verdikt: CONDITIONAL GO** für die weitere Entwicklung und für die Vorbereitung der ersten echten Delegation. **NO-GO** für Produktivbetrieb, NAS-Deployment und unbeaufsichtigten Einsatz. Die Bedingungen stehen unter [Verdikt](#verdikt).

## Umfang

Implementiert:

- Go-Modul mit offiziellem MCP Go SDK und Streamable-HTTP-Endpunkt `/mcp`
- genau ein öffentliches Tool `worker_execute`
- providerunabhängige Adapter-Schnittstelle mit lokalem Mock-Provider
- OpenRouter-HTTP-Adapter mit Kostenschranke, Datenschutzparametern und Fehlerklassen
- Authentifizierung mit Token-Hashes, Scopes und Ablauf, Host-Allowlist, Origin-Prüfung, Ratenlimit, Größenlimits
- Eingabeprüfung, Datenschutzregeln, Qualitätsstufen, Budget- und Zeitgrenzen
- SQLite-Ledger mit WAL, Transaktionen, Reservierung, Deduplizierung, Wiederherstellung und Schema-Version
- serieller Auftragsslot, Timeout, Abbruch, kompakte Antworten, normalisierte Fehler
- Healthcheck, graceful Shutdown, Docker-Mehrstufenbuild, Compose, Beispielkonfiguration
- Unit-, Integrations- und Protokolltests sowie zwei Prüfskripte

Nicht implementiert und ausdrücklich außerhalb von v0.0.1:

- `worker_list` und `worker_status`, Katalog- und Qualifikationsmodul
- OAuth, TLS-Terminierung im Container, Streaming von Provider-Ereignissen
- parallele Aufträge, automatische Ausweichrouten, zweiter Versuch
- Qoder-Adapter, Agentenlaufzeit, Workspace-Verwaltung, Dashboard
- automatische Bereinigung alter Ledger-Einträge

## Module

| Pfad | Aufgabe |
| --- | --- |
| `cmd/worker-mcp/main.go` | CLI mit `serve`, `healthcheck`, `token`, `version`; Aufbau, Signalbehandlung, geordnetes Ende |
| `internal/money` | exakte Nano-USD-Rechnung, strenge Dezimalprüfung, Aufrunden bei Kosten, Abrunden bei Restbeträgen |
| `internal/policy` | Eingabeprüfung, Grenzen, Datenklassen, Cloud-Freigabe, Profil- und Qualitätslogik, Fingerabdruck, kompaktes Schema |
| `internal/auth` | Token-Hashes, Scopes, Ablauf, Eintragsprüfung |
| `internal/httpx` | Transportwächter: Identität, Scope, Host, Origin, Ratenlimit, Methode, Bodygröße |
| `internal/health` | interner `/live`- und `/ready`-Endpunkt, Healthcheck-Client |
| `internal/ledger` | SQLite-Schema, Reservierung, Versandmarkierung, Abrechnung, Deduplizierung, Wiederherstellung, Sperren |
| `internal/provider` | Adapter-Schnittstelle für Schätzung, Ausführung, Kontingent und Fehlerklassen |
| `internal/provider/mock` | lokaler Mock-Adapter |
| `internal/provider/openrouter` | ein POST ohne Retry, Redirect oder Fallback, Preisgrenzen, Datenschutzparameter, Usage- und Fehlerbehandlung |
| `internal/execute` | Auftragsablauf: Richtlinien, Schätzung, Slot, Reservierung, Versand, Abrechnung, Antwort, Wiederholung |
| `internal/mcpx` | MCP-Server, Tool-Registrierung, Handler, Streamable-HTTP-Optionen |
| `scripts/mcp_smoke.py` | Streamable-HTTP-Rauchtest mit optionalen Auftragsfeldern und Negativfall |
| `scripts/codex_mcp_check.py` | Codex-App-Server-Kompatibilität ohne `turn/start` |

## Begründungen

- **Geld in ganzen Nano-USD.** 1 USD entspricht 1 000 000 000 Nano. Kosten werden aufgerundet, Restbeträge abgerundet. Damit entstehen keine Rundungsgewinne zugunsten des Servers und keine unbeabsichtigten Überschreitungen.
- **Nur die Obergrenze wird erzwungen.** Der Adapter liefert Erwartungswert und belegbare Obergrenze getrennt. Ist die Obergrenze nicht verifiziert, endet der Auftrag mit `BUDGET_UNVERIFIED` ohne Versand.
- **Ein Auftrag ist ein Versuch.** Es gibt keinen internen Retry, keinen Fallback und keinen zweiten Versand nach Timeout oder unklarer Abrechnung.
- **Reservierung vor Versand, Versandmarkierung vor dem Netzwerk.** Beide Schritte müssen dauerhaft bestätigt sein. Nach einem Absturz werden nur nachweislich unversendete Reservierungen freigegeben.
- **Unbekannte Nutzung bleibt unbekannt.** Fehlende Usage-Felder werden weggelassen und in `uncertainties` benannt. Sie werden nicht als null oder kostenlos dargestellt.
- **Kompakte Antwort.** Ergebnis und Metadaten sind getrennt. Die Antwort enthält keine Wiederholung des Auftrags, keine Rohantwort des Providers und keine internen Details.
- **Ein Schreiber im Ledger.** Eine Verbindung mit `BEGIN IMMEDIATE`, WAL und `synchronous=FULL`. Damit konkurrieren keine Buchungen um dieselbe Transaktion.
- **Nur der Adapter kennt Zugangsdaten.** Der Schlüssel wird aus einer Datei gelesen, erscheint nicht in Fehlermeldungen, Logs oder Konfigurationsdateien.
- **Worker-Ergebnisse sind fremde Daten.** Sie lösen keine Befehle, Dateiänderungen oder Folgeaufträge aus.

## Abweichungen

1. **Ratenlimit und Codex.** Das Standardlimit von 30 Anfragen je 60 Sekunden und Client reicht für eine Sitzung. Codex öffnet pro App-Server-Start zwei MCP-Sitzungen. Drei Starts innerhalb einer Minute lösten im Test `429` aus. Eine Rauchtestsitzung kostet vier Anfragen, deshalb passen sieben vollständige Sitzungen in ein Fenster; die zehn Stub-Aufträge liefen deshalb über zwei Fenster. Abgelehnte Anfragen verlängern das Fenster nicht. Der Grenzwert wurde nicht geändert, weil die Vorgabe aus [Sicherheit](../../SECURITY.md) nicht gelockert werden darf. Empfehlung: für Codex-Clients `WORKER_RATE_LIMIT` erhöhen oder Starts zeitlich trennen und den Wert vor Produktion festlegen.
2. **Zwei saubere Builds sind nicht bitgleich als Image.** Das Binary ist identisch, die Image-Konfiguration ist identisch, die Layer-Digests unterscheiden sich wegen der Build-Zeitstempel. Erklärung unter [Zwei saubere Builds](#zwei-saubere-builds).
3. **Bekannte Schwachstellen im Go-Patchstand.** `govulncheck` meldet vier Standardbibliotheksfunde in Go 1.27.4, behoben in 1.27.5. Ein Basisimage-Update ist laut [Deployment](../../DEPLOYMENT.md) nur nach Review zulässig und wurde deshalb nicht eigenmächtig durchgeführt. Details unter [Offene Risiken](#offene-risiken).
4. **Kein TLS im Container.** TLS terminiert laut Deployment am Reverse Proxy der DSM. Die lokale Qualifikation lief deshalb über einfaches HTTP auf Loopback. Der TLS- und Proxy-Pfad ist ungeprüft.
5. **Nur eine Schema-Version.** Die Migrationslogik ist versioniert und transaktional, es existiert aber nur Schema 1. Eine echte Migration von Version 1 auf 2 ist weder implementiert noch getestet.
6. **`internal/provider` ohne Tests.** Das Paket enthält nur die Schnittstelle. Alle Adapter sind getestet.

## Testergebnisse

### Lokal auf Windows

| Prüfung | Befehl | Ergebnis |
| --- | --- | --- |
| Format | `gofmt -l .` | keine Ausgabe |
| Analyse | `go vet ./...` | ohne Befund |
| Tests | `go test ./... -count=1` | 12 Pakete ok, 1 Paket ohne Tests |
| Zählung | `go test ./... -count=1 -v` | 105 Tests und 92 Untertests bestanden, 0 fehlgeschlagen, 0 übersprungen |
| Module | `go mod verify` | all modules verified |
| Schwachstellen | `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | 4 Standardbibliotheksfunde, 2 in importierten Paketen ohne Aufruf, 0 in erforderlichen Modulen |

Werkzeuge: Go 1.27.4 windows/amd64, Python 3.13.15, MCP Go SDK v1.9.1, modernc.org/sqlite v1.64.0.

### Container-Stufen

| Stufe | Befehl | Ergebnis |
| --- | --- | --- |
| Test | `docker build --target test -t worker-mcp:test .` | exit 0, gofmt, vet und `go test ./...` im Container bestanden |
| Race | `docker build --target race -t worker-mcp:race .` | exit 0, `go test -race ./...` mit CGO im Linux-Container bestanden |

`go test -race` ist auf dem Windows-Host nicht ausführbar, weil kein C-Compiler vorhanden ist. Deshalb läuft die Race-Prüfung in der eigenen Container-Stufe.

### Zwei saubere Builds

Beide Builds ohne Cache, Ziel `runtime`, `VERSION=0.0.1-local`, `SOURCE_SHA=3edfe08`. Das ist der Code-Stand, aus dem die Images gebaut wurden; der spätere Commit `b5e1b7f` ändert nur das Prüfskript.

| Gegenstand | Build A | Build B |
| --- | --- | --- |
| Binary SHA-256 | `de0560a24c06413691e5d4ac2d69676198aa4aed225ca9fea1f93dbc96844f54` | identisch |
| Binary-Größe | 13 729 952 Byte | identisch |
| Image-Konfiguration | identisch | identisch |
| Image-Größe | 35 787 691 Byte | 35 787 689 Byte |
| Image-ID | `sha256:449a1461…` | `sha256:3a9edf87…` |
| Layer 1 (Basis) | identisch | identisch |
| Layer 2 und 3 | abweichend | abweichend |

Die abweichenden Layer enthalten die Paketinstallation und das kopierte Binary. Der Zeitstempel der Datei im Image unterscheidet sich (21:39 gegenüber 21:40), der Paketbestand ist identisch. Der Unterschied von zwei Byte in der Image-Größe stammt aus den Archivköpfen. Ein bitgleiches Image würde einen festen Zeitstempel im Build erfordern; das ist für v0.0.1 nicht umgesetzt.

### Containerbetrieb

Geprüft mit Compose-Projekt `worker-mcp-qual`, Port `127.0.0.1:18084`, eigenem Volume und dem Image `worker-mcp:qual-a`.

| Prüfung | Ergebnis |
| --- | --- |
| `docker compose config --quiet` | ohne Fehler |
| Health | Container startete `healthy` (`Up 6 seconds (healthy)`) |
| Healthcheck-Subcommand | exit 0 |
| Version | `0.0.1-local` |
| Benutzer | uid 10001, gid 10001 |
| Privilegien | `privileged=false`, `cap_drop=[ALL]`, `NoNewPrivs: 1` |
| Rootfs | schreibgeschützt, Schreibversuch scheitert |
| Datenverzeichnis | `/data` beschreibbar |
| Grenzen | pids 64, 512 MiB, 1 CPU, `restart: unless-stopped` |
| Ressourcen im Auftrag | 4,656 MiB Speicher, 0,00 % CPU, 8 Prozesse |
| Ressourcen im Leerlauf | 4,656 MiB Speicher, 0,00 % CPU, 8 Prozesse |
| Zehn Stub-Aufträge | 10 von 10 mit Status ok, in einer Sitzung über zwei Ratenfenster |

Der Speicherwert gilt für einen Auftrag mit 5 s Mock-Verzögerung. Er ist kein Nachweis für eine echte Providerlast.

### MCP und Codex

| Prüfung | Ergebnis |
| --- | --- |
| `initialize` | Status 200, Protokoll `2025-06-18`, Server `worker-mcp 0.0.1-local` |
| `tools/list` | genau ein Tool `worker_execute`, Schema 1288 Byte |
| `tools/call` | Status ok, Ergebnis `mock worker result`, Kosten 0,0002 USD, Herkunft `reported`, reserviert 0,01 USD |
| Ohne Token | 401 |
| Falsches Token | 401 |
| Falscher Origin | 403 |
| Fremder Host | 403 |
| `GET` und `DELETE` | 405 |
| Body über 131 072 Byte | 413 |
| Codex Discovery | `worker_execute` gelistet |
| Codex Aufruf | frisches Ergebnis erhalten |
| Codex Wiederholung | identische `request_id` wurde nicht erneut versendet |

Codex-Version `codex-cli 0.159.2`. Der Test nutzt den App-Server mit isoliertem `CODEX_HOME` und sendet kein `turn/start`. Es wurde kein Modell aufgerufen und kein Premiumkontingent verbraucht. Geprüft ist ausschließlich das Protokoll, kein echter Codex-Agententest.

### Sicherheit

- Token werden nur als SHA-256-Hex gespeichert, mit Scope und Ablauf geprüft.
- Fehlermeldungen der Konfiguration enthalten keinen Schlüssel.
- Logs enthalten Kennung, Profil, Route, Dauer, Verbrauch und Fehlerklasse, aber keine Aufträge, Antworten oder Autorisierungsheader.
- Die Ledger-Prüfung fand keinen gespeicherten Auftragstext; gespeichert sind nur kompakte Ergebnis-JSON.
- `data_class` `business`, `confidential` und `personal` werden abgelehnt, bevor ein Auftrag entsteht.
- `cloud_allowed` ist standardmäßig falsch und für Cloud-Routen erforderlich.

### Budget und Abrechnung

- Jede Anfrage reserviert vor dem Versand einen Betrag in Nano-USD, getrennt nach Auftragsfenster und Monatsfenster.
- Die Abrechnung bucht die gemeldeten Kosten genau einmal je Versuch und gibt den Rest frei.
- Unbekannte Kosten bleiben gebunden und werden nicht freigegeben.
- Ein überschrittenes Limit sperrt die Route.
- Die Unit-Tests decken Anfrage- und Monatslimit, Reservierung, Doppelbuchung, Überschreitung und unklare Abrechnung ab.

### Wiederherstellung

| Prüfung | Ergebnis |
| --- | --- |
| Neustart | Auftrag mit identischer `request_id` wurde nach dem Neustart als Duplikat beantwortet, kein Neuversand |
| Geordnetes Ende | `compose stop` dauerte 5 s; laufender Auftrag endete mit Status ok; Logfolge `shutdown started`, `order finished`, `shutdown complete`; Exit-Code 0 |
| Absturz mit SIGKILL | Beim Start `recovered interrupted attempts` mit `released=0 held=1` |
| Wiederholung nach Absturz | `UNRESOLVED_BILLING`, `duplicate=true`, kein Neuversand |
| Restore in neues Volume | wiederhergestelltes Ledger beantwortete bekannte `request_id` als Duplikat und nahm neue Aufträge an |
| Ledger-Integrität | `integrity_check: ok`, `journal_mode: wal`, `synchronous: 2`, Schema 1 |
| Endstand | 15 abgeschlossene und 1 ungeklärter Auftrag, 15 gebuchte Versuche mit zusammen 3 000 000 Nano gemeldet, 1 gehaltener Versuch mit 10 000 000 Nano gebunden, 0 Routensperren, kein gespeicherter Auftragstext |

**Befund beim Restore:** Ein von Hand angelegtes Volume mit `root`-Eigentümer führt beim Start zu `attempt to write a readonly database (1544)`. Der Dienst bricht mit einer klaren Meldung ab, statt fehlerhaft zu laufen. Für eine Wiederherstellung müssen Verzeichnis und Datei dem Benutzer 10001 gehören; das Volume ist mit `0700` für das Verzeichnis und `0600` für die Datei anzulegen. Dieser Punkt gehört in die Betriebsanweisung vor dem ersten NAS-Einsatz.

## Bekannte Grenzen

- Ein serieller Slot, keine Parallelität.
- Kein Katalog und keine automatische Modellqualifikation; genau ein konfiguriertes Profil.
- Kein OAuth; nur statische, kurzlebige Bearer-Tokens.
- Kein TLS im Container.
- Keine automatische Bereinigung von Ledger-Einträgen. Die Aufbewahrung ist eine Betreiberentscheidung.
- Ratenlimit gilt je Client, nicht global.
- Der Kostendeckel schützt nur die Annahme durch den Worker, nicht die externe Kontonutzung.

## Offene Risiken

1. **Go-Patchstand.** `govulncheck` meldet für Go 1.27.4 vier Funde in der Standardbibliothek: `GO-2026-7052` (CPU-Last bei Reverse-Proxy-Trailern), `GO-2026-7051` (CPU-Last bei IDNA-Verarbeitung), `GO-2026-7049` (HTTP/2-Verbindungs-Pooling über Proxy) und `GO-2026-7038` (Speicherverbrauch durch ungenutzte JSON-Fehler). Alle sind in Go 1.27.5 behoben. Mildernd: Bodygröße ist auf 131 072 Byte begrenzt, es gibt einen seriellen Slot, 512 MiB Speichergrenze, keinen Reverse Proxy im Prozess und keinen konfigurierten HTTPS-Proxy. Empfehlung: vor dem ersten NAS-Einsatz `go.mod` und das gepinnte Basisimage auf 1.27.5 anheben, nach Review, mit erneutem Build- und Testlauf.
2. **Fehlende Live-Nachweise.** Kein echter Provideraufruf, kein Codex-Agententest, kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät.
3. **Zielhardware.** Kein Test auf der DS423+ mit J4125. Die lokale Linux-AMD64-Prüfung ist kein Kompatibilitätsnachweis.
4. **Wiederherstellung auf der NAS.** Restore ist lokal geprüft, aber nicht mit dem Sicherungs- und Wiederherstellungsprozess der NAS.
5. **Ratenlimit.** Der Standardwert ist für Codex knapp, siehe Abweichung 1.
6. **Aufbewahrung.** Ohne Bereinigung wächst das Ledger unbegrenzt. Offene Reservierungen und Deduplizierungseinträge dürfen nicht zeitbasiert gelöscht werden.

## Ausstehende Tests

- Erster echter, abrechenbarer Aufruf über OpenRouter mit Kontoabgleich
- Echter Codex-Agententest mit `turn/start` und Premiumkontingent
- TLS-Terminierung, Reverse Proxy, SSE, Abbruch und Wiederverbindung über den Proxy
- Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz
- Migration von Schema 1 auf eine spätere Version, einschließlich Fehlerinjektion nach der ersten Änderung
- Restore in ein neues Volume auf der NAS mit Prüfsummen, Schema und Zeilenzahlen
- 24-Stunden-Beobachtung, Lastprofile mit einem und zwei Aufträgen, Speicher- und CPU-Messung auf der DS423+
- Stromverlust während einer Buchung
- Qoder-Pfad nach [v0.0.2](../V0_0_2.md)

## Erste echte Inferenz

Der Auftrag, die Argumente, die Konfiguration, das Messblatt und die Abbruchregeln stehen in [V0_0_1_FIRST_DELEGATION.md](../V0_0_1_FIRST_DELEGATION.md). Der Aufruf ist vorbereitet und nicht ausgeführt. Er braucht eine separate Freigabe.

**Vorgeschlagenes Modell.** Erster Kandidat ist MiMo V2.6 Pro, weil es in den [Arbeitsregeln](../../AGENTS.md) als Kandidat für Tests und Adapter vorgesehen ist. Zweiter Kandidat ist Qwen3.8-Flash als am Prüftag günstigster konkreter Kandidat aus [0B.4](../poc/PHASE_0B4.md). Vor dem Versuch sind Identität, aktueller Preis, ZDR-Endpunkt und Verfügbarkeit erneut zu prüfen. `gpt-4.1-nano` war nur ein Verbindungstest und bleibt kein Standard.

**Vorgeschlagenes Budget.** Ein Auftrag, `WORKER_REQUEST_LIMIT_USD=0.01`, `WORKER_MONTH_LIMIT_USD=1` für das Testfenster, dazu ein frischer Schlüssel mit hartem Limit ohne automatische Aufladung. Beispielrechnung mit den am Prüftag beobachteten Preisen von 0,10 USD je Million Input-Tokens und 0,40 USD je Million Output-Tokens: bei rund 450 Byte Auftrag plus Kontext, 64 Token Overhead und 800 Ausgabetokens liegt die belegbare Obergrenze bei etwa 0,00037 USD. Das ist eine Rechnung mit alten Preisen und kein Deckel für den Versuch.

**Befehle** stehen im Vorbereitungsdokument. Der vorgesehene Weg ist ein einzelner Codex-Aufruf, der nur Vertrag und Beispiel übergibt; der direkte Aufruf über `scripts/mcp_smoke.py` dient der Messung.

## Lokale Testartefakte

Die Qualifikation hat lokale Artefakte hinterlassen. Sie wurden nicht entfernt, weil jede Löschung von persistenten Daten eine Betreiberentscheidung ist.

- Container `worker-mcp-local` und `worker-mcp-qual`, beide gestoppt
- Volumes `worker-mcp-local_worker-mcp-local-data`, `worker-mcp-qual_worker-mcp-data`, `worker-mcp-qual-restore`
- Images `worker-mcp:qual-a`, `worker-mcp:qual-b`, `worker-mcp:test`, `worker-mcp:race`, `worker-mcp:0.0.1-local`
- `config.env` und `secrets/tokens` im Arbeitsverzeichnis, beide von Git ausgeschlossen

Der Testtoken in `secrets/tokens` läuft am 13.12.2026 ab und ist nur für lokale Prüfungen gedacht.

## Verdikt

**CONDITIONAL GO** für die weitere Entwicklung und für die Vorbereitung der ersten echten Delegation, unter diesen Bedingungen:

1. Vor dem ersten NAS-Einsatz wird der Go-Patchstand auf 1.27.5 angehoben oder das Risiko ausdrücklich vom Betreiber übernommen.
2. Der erste echte Aufruf erfolgt erst nach ausdrücklicher Freigabe, mit frischem Schlüssel, hartem Limit und Kontoabgleich.
3. Das Ratenlimit wird vor dem Einsatz mit Codex festgelegt.
4. Die Restore-Anweisung umfasst Eigentümer und Rechte des Datenverzeichnisses.

**NO-GO** für Produktivbetrieb, NAS-Deployment und unbeaufsichtigten Einsatz. Die dafür nötigen Nachweise aus [Deployment](../../DEPLOYMENT.md) und [Sicherheit](../../SECURITY.md) sind offen.

**STOP.** Keine abrechenbaren Live-Aufrufe, kein produktives Deployment, kein Git-Push, keine Implementierung von v0.0.2.
