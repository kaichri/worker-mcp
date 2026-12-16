# Sicherheitsgrenzen

## Reporting a vulnerability (English)

Report security vulnerabilities privately via the [Security tab](https://github.com/kaichri/worker-mcp/security), using private vulnerability reporting if enabled. Otherwise contact the maintainer privately through publicly listed GitHub contact information, or open a minimal non-sensitive issue requesting a private channel.

Include the affected revision, impact, prerequisites and a minimal synthetic reproduction. Do not publish credentials, exploitable private infrastructure details, personal information or live production logs. Do not test against someone else's NAS, models or accounts. No paid provider calls or production tests are authorized by this policy. The maintainer will coordinate investigation and disclosure where possible; no response-time SLA is promised.

This reporting policy supplements the technical security boundaries below; it does not certify the software or replace an independent security audit.


**Grundregel** — Jeder Auftrag braucht eine authentifizierte Identität, einen erlaubten Zweck, ein zulässiges Datenziel und eine belastbare Kostengrenze. Bei Unklarheit ablehnen.

## Client → Worker

- Zielbetrieb nach [MCP-Autorisierung](docs/QUELLEN.md) als OAuth-2.1-Ressourcenserver mit eigenem Resource Identifier, Protected Resource Metadata, passendem WWW-Authenticate und geprüftem Authorization Server. Aussteller, Signatur, Audience, Ablauf, Widerrufskonzept und Scopes prüfen. PKCE für interaktive Clients. Kein Token-Passthrough. Auswahl des Ausstellers offen.
- Für isolierte frühe Tests explizit provisionierte, kurzlebige Test-Bearer je Client über TLS zulässig. Keine Annahme vollständiger OAuth-Kompatibilität. Getrennte Rechte worker:read für list/status und worker:execute für kostenwirksame Aufträge. Pro Client zusätzliche Limits. Session-ID ersetzt keine Authentifizierung. Ein Ablauf ist in v0.0.1 Pflicht: ein Eintrag ohne Ablauf wird beim Start abgelehnt, ein abgelaufener Token ergibt 401. Tokens werden nur beim Start geladen; Widerruf und Rotation erfordern einen Neustart.
- Jede Methode schützen. Host-Allowlist, vorhandenen Origin strikt validieren, ungültigen Origin mit 403 abweisen. Forwarded-Header nur vom bekannten Proxy. Größen-, Raten- und Zeitlimits vor teurer Verarbeitung. Keine externen Debug- oder Health-Endpunkte.
- **Authentifizierung auch im LAN.** Der Dienst ist im lokalen Netzwerk nicht anonym erreichbar. Modellaufrufe verursachen Kosten, deshalb gilt dieselbe Authentifizierungspflicht wie für externe Clients. Ein anonymer LAN-Listener ist ausgeschlossen.
- **Eigene Authentifizierung, eigene Secrets.** Keine gemeinsam genutzten Tokens, OAuth-Schlüssel, Datenbanken oder Mounts mit dem bestehenden CK MCP. Konflikte zwischen beiden Diensten sind ausdrücklich auszuschließen: OAuth-Endpunkte, Resource-URLs, Token-Audiences und Reverse-Proxy-Regeln.
- **Clientkompatibilität.** Vor der produktiven Freigabe ist die Authentifizierung mit Codex, ChatGPT, Antigravity, Qoder, OpenClaw und weiteren Streamable-HTTP-MCP-Clients zu prüfen. Für externe Clients ist langfristig dasselbe kompatible OAuth- beziehungsweise Bearer-Konzept wie beim bestehenden CK MCP vorgesehen; der Aussteller bleibt offen und wird anhand der Clientmatrix qualifiziert.

## Netzexposition und Erreichbarkeit

Verbindliche Anforderung der produktiven Version: Worker MCP muss wie das bestehende CK MCP sowohl im LAN als auch von außen erreichbar sein. Die Einrichtung erfolgt erst mit der produktiven Freigabe; bis dahin keine Netzwerk-, Router- oder NAS-Änderungen. Details stehen in [Deployment](DEPLOYMENT.md).

- Nach außen ausschließlich HTTPS über den bestehenden Port 443, vermittelt durch den Synology Reverse Proxy mit dem bestehenden DDNS- und TLS-Zertifikatskonzept. Keine direkte WAN-Freigabe interner Worker-MCP-Ports.
- Eigene, konfliktfreie MCP-URL. Kompatibilität mit der vorhandenen NAT-Loopback-Lösung; die Authentifizierungspflicht gilt auf beiden Wegen.
- Der Proxy überträgt Host, Autorisierung, MCP-Header, Abbruch und ggf. SSE unverändert und schwächt keine Prüfung ab. Authentifizierung wird auch am Backend erzwungen, nicht nur am Proxy.
- Keine Abhängigkeit vom eingeschalteten Windows-PC, keine Beeinträchtigung des bestehenden CK MCP, eigene persistente Datenbank.
- Die bestehenden Budget- und Sicherheitsgrenzen bleiben unverändert: Ratenlimits, Kostenlimits, Datenklassen, Cloud-Verbot ohne ausdrückliche Freigabe und die Regeln für Worker-Ergebnisse.

## Worker → Provider

Cloud standardmäßig aus. Nur synthetische oder ausdrücklich je Datenklasse, Empfänger und Zweck genehmigte Daten senden. Dienstliche, vertrauliche und personenbezogene Inhalte standardmäßig gesperrt. Master minimiert Kontext und entfernt Secrets vor Übergabe. Filter sind zusätzliche Kontrolle. Keine automatische Ausweichroute mit schwächerem Datenschutz.

Feste HTTPS-Ziele, Zertifikatsprüfung, keine beliebigen URLs oder Weiterleitungen, ausgehenden Verkehr begrenzen. Nur Adapter erhält eigene Zugangsdaten. Kein Zugriff des Qoder-Prozesses auf Core-DB, andere Secrets, Host-Dateien oder Docker. Sperren auf Betriebssystemebene nachweisen. Leeres Arbeitsverzeichnis allein reicht nicht. Keine Hooks, Plugins, MCP-Server, Shell, Workspace-Tools, Subagenten oder persistente Gesprächshistorie. Jede unerwartete Aktion sperrt den Adapter.

Ergebnisse als fremde Daten behandeln. Schema und Größe prüfen. Anweisungen in Logs, Prompts und Ergebnissen verleihen keine Rechte. Keine Befehle, Dateiänderungen, weiteren Delegationen oder Käufe aus Worker-Ausgaben auslösen.

**Lokale Route.** Nur der durch den Betreiber konfigurierte Endpunkt ist erreichbar: Host und Port sind am Transport festgelegt, Weiterleitungen folgen sie nicht, und kein Proxy wird benutzt. Aufgelöste Adressen prüfen vor dem Verbindungsaufbau und werden vor dem Versand verworfen, wenn sie außerhalb der erlaubten Bereiche liegen; verbunden wird ausschließlich die geprüfte Adresse, damit ein Neubinden nach der Prüfung keinen zweiten Zielrechner öffnet. Die Metadaten-Range, unbezeichnete Adressen, Multicast und link-lokal sind in jeder Konfiguration gesperrt, auch mit einer weiten Angabe. Eine Weigerung der lokalen Richtlinie gilt als nachweislich nicht versendet und gibt die Reservierung frei. Eine Antwort einer anderen Modellidentität als der konfigurierten sperrt den Auftrag statt ihn anzunehmen.

## Nachvollziehbarkeit und Vorfälle

Nur erlaubte Metadaten strukturiert protokollieren (zufällige ID, Profilcode, Route, Dauer, Verbrauch, Fehlerklasse). Keine Prompts, Antworten, Auth-Header, Umgebungswerte, Rohfehler oder CLI-Traces. Auch Proxy, Crash-Dumps und Backups berücksichtigen. Vorschlag 7 Tage rotierende Logs, 30 Tage Einzelmetriken, danach Aggregate. Offene Abrechnung und Deduplizierung vor Löschung klären.

**Aufbewahrung des Ergebnis-JSON.** `attempts.result_json` hält die kompakte Antwort für den Replay fest und kann Fragmente des Auftrags enthalten. Prompts selbst werden nicht gespeichert. Für synthetische und ausdrücklich freigegebene Daten gilt: Aufbewahrung zusammen mit dem Ledger, Löschung nur über den Betreiber nach abgeschlossener Abrechnung und Deduplizierung, kein automatisches Kürzen. Für andere Datenklassen bleibt die Regelung vor der ersten Nutzung offen; bis dahin sind sie gesperrt. Ein Löschpfad ist in v0.0.1 nicht automatisiert.

**Lebenszyklus der lokalen Entwicklungsdatenbank.** Für beaufsichtigtes lokales Dogfooding gilt eine schlanke, manuelle Regel. Sie ist kein Löschmechanismus und keine produktive Retentionsgarantie.

1. **Eigene Datenbank.** Eine getrennte, verzichtbare Instanz nur für die Entwicklungsphase, zum Beispiel ein eigenes Volume `worker-mcp-dev-data`. Keine Vermischung mit späteren Produktivdaten.
2. **Datenklassen.** Ausschließlich `synthetic` oder schriftlich `approved`. `business`, `confidential` und `personal` bleiben im Code gesperrt.
3. **Höchstens 30 Tage.** Ergebnisdaten in `attempts.result_json` und die zugehörigen Sicherungen werden höchstens 30 Tage aufbewahrt oder bis Abrechnung und Deduplizierung abgeschlossen sind, je nachdem was früher eintritt.
4. **Keine Einzelzeilen löschen.** Es gibt keinen Löschbefehl. Der Betreiber verwirft die gesamte Entwicklungsinstanz samt Sicherungen und legt eine neue an, statt einzelne Buchungen, Reservierungen oder Deduplizierungseinträge anzufassen.
5. **Ungeklärte Buchungen bleiben.** Versuche im Zustand `held`, offene Reservierungen und die Monatsbindung werden nie gelöscht. Solange ungeklärte Versuche bestehen, bleibt die Instanz gesperrt, bis der externe Kostenabgleich erfolgt ist.
6. **Kein automatischer Pfad.** v0.0.1 löscht nichts selbst. Eine produktive Aufbewahrungsgarantie wird erst mit einem geprüften Löschmechanismus ausgesprochen.

Bei Verdacht auf Leak, Fehlbuchung oder Toolzugriff Route sperren, laufende Aufträge abbrechen, Betreiber informieren, bereinigte Nachweise sichern. Zugang über Betreiber widerrufen oder rotieren, Verbrauch abgleichen und vor erneuter Freigabe Negativtests wiederholen. Entwicklungsagenten ändern keine produktiven Rechte.

## Verbindliches Qoder-Profil nach Review

Die [SDK-Dokumentation](docs/QUELLEN.md) beschreibt Optionen. Erst die Kombination aus geprüfter Laufzeit, beobachtetem Verhalten und erzwungenen Betriebssystemrechten qualifiziert einen Pfad.

1. **Startprofil** — Gepinnte SDK-/CLI-Versionen und Prüfsummen. Erwartete TS-Optionen versionsgenau prüfen. tools=[], settingSources=[], skills=[], plugins=[], hooks={}, mcpServers={}, strictMcpConfig=true, persistSession=false, kein sessionStore. Restriktivster geeigneter permissionMode, canUseTool lehnt ab. Keine Vorabfreigaben. disallowedTools nur ergänzend. CLI-Entsprechungen separat nachweisen. Unbekannte oder ignorierte Pflichtoption sperrt den Pfad.
2. **Einmalige Sitzung** — Neue Sitzung je Auftrag, kein Resume, Fork, Continue, Remote, Worktree, Hintergrundtask, Unteragent oder Nebenfrage. Keine Nutzer- oder Projektkonfiguration. maxTurns=1 begrenzt Runden. Feste ID, kein fallbackModel, Retryzahl effektiv null (CLI-Kandidat --max-model-request-retries 0), Output-Cap bis zur CLI nachweisen. Eine nicht kontrollierbare weitere Modellanforderung sperrt den Pfad.
3. **Prozessrechte** — Getrennte wirksame Identität des Adapters, keine geerbte Core-Umgebung, unnötigen Dateideskriptoren schließen. Nur benötigte Binärdateien, Bibliotheken, Zertifikate und flüchtige Arbeitsbereiche. Leeres Arbeitsverzeichnis, HOME und XDG-Pfade auf begrenztem tmpfs. Nur der vorgesehene Authentifizierungspfad erhält den eigenen widerrufbaren Zugang. Keine fremden Secrets, Core-Prozessdaten, DB oder Host-Verzeichnisse. Nur erlaubte Variablennamen prüfen, nie Umgebungswerte ausgeben.
4. **Netz** — Extern durchgesetzte Standardverweigerung, nur notwendige geprüfte Qoder-Ziele via HTTPS und kontrollierte Namensauflösung. Kein Zugriff auf Core-HTTP einschließlich Loopback, andere Container, LAN, NAS oder beliebige Internetziele. Bridge, Proxyvariable und zweite UID allein genügen nicht. Keine freigeschalteten Umgehungspfade über IPv6.
5. **Negativbeleg** — In isolierter Testumgebung Attrappen für DB und fremde Secrets mit Zielrechten sowie präparierte Nutzer-/Projekteinstellungen mit inerten Hook-, MCP- und Skill-Markern. Mit gleicher Prozessidentität und realer CLI prüfen. Direkter Zugriff auf Attrappen und unerlaubte Testziele muss auch ohne Proxyvariablen scheitern. Erlaubten Kontrollpfad positiv testen. Null aktive Tools, Hooks, Skills, Plugins, unerlaubte Prozesse, persistierte Prompts oder Sitzungsreste. Prüfungen nach Updates wiederholen. Keine realen NAS-Ziele.

## Nutzungsfreigabe und Testidentitäten

Betreiber dokumentiert vor Qoder live Zweck, individuelle Nutzung, Empfänger einschließlich Drittmodellen, Regionen, Aufbewahrung, Share & Improve und wirksames Opt-out für CLI/SDK, PAT-Scope, Ablauf und Widerruf. Keine Weitergabe an Dritte. Automatisierte Check-ins und Gebührenumgehung ausgeschlossen. Ein persönlicher Einzeltest erlaubt keinen Rückschluss auf regelmäßigen Dienstbetrieb. Abgelaufener Zugang sperrt und alarmiert ohne interaktiven Login.

Für v0.0.1 nur isolierter Testbetrieb mit kurzlebigen zufälligen Bearern über TLS, je Client getrennt, serverseitig nur als Hash, mit Ablauf, Scope, Rotation, Widerruf und Client-Limit. Kein Cookie-Login. Fehlender Origin bei zugelassenen Nichtbrowser-Clients erlaubt bei gültiger Authentifizierung. Falscher Origin oder Scope ergibt 403, ungültiges oder abgelaufenes Token 401. Vor v0.1 OAuth-Ziel anhand der Clientmatrix qualifizieren.

## Umsetzung in v0.0.1

| Vorgabe | Umsetzung |
| --- | --- |
| Authentifizierter Endpunkt, kurzlebige Test-Bearer | `internal/auth`, Token nur als SHA-256-Hex mit Scope und Ablauf, kein Cookie-Login; Ablauf ist Pflicht, sonst Startabbruch |
| Jede Methode geschützt | `internal/httpx`, nur POST, sonst 405 mit `Allow` |
| Host-Allowlist und strikte Origin-Prüfung | `internal/httpx`, 403 bei fremdem Host oder falschem Origin, fehlender Origin bei gültiger Authentifizierung erlaubt; IPv6-Einträge matchen mit und ohne Port |
| Größen-, Raten- und Zeitlimits vor teurer Verarbeitung | Body 131 072 Byte mit 413, zwei getrennte Ratenlimits je Client (Transport 120/60 s für alle POSTs, Aufträge 10/60 s nur für `worker_execute`), Fristen je Auftrag |
| Cloud standardmäßig aus | `internal/policy`, `cloud_allowed` ist falsch und für Cloud-Routen erforderlich |
| Datenklassen | `business`, `confidential` und `personal` werden vor dem Auftrag abgelehnt |
| Worker-Ergebnisse als fremde Daten | `internal/execute` und `internal/mcpx`, keine Befehle, Dateiänderungen oder Folgeaufträge aus Antworten |
| Keine Secrets in Logs, Fehlermeldungen oder Git | `internal/config`, `internal/provider/openrouter`, `.gitignore`, `.dockerignore` |
| Keine externen Debug- oder Health-Endpunkte | Health-Listener nur auf `127.0.0.1:8081` im Container, nicht veröffentlicht |
| Containergrenzen | UID 10001, `cap_drop ALL`, `no-new-privileges`, schreibgeschütztes Rootfs, kein Docker-Socket, kein Host-Netz |
| Verwaltung ohne öffentlichen Endpunkt | Lokale Unterbefehle `backup`, `verify`, `blocks`, `unblock`; kein zusätzlicher MCP-Endpunkt, `unblock` verweigert bei ungeklärten Versuchen ohne `--force` und schreibt einen Audit-Eintrag |

Offen sind der OAuth-Zielbetrieb, der TLS- und Proxy-Pfad, die LAN- und WAN-Erreichbarkeit über Port 443 mit eigener konfliktfreier URL und NAT-Loopback, die vorab zu erhebende CK-MCP-Konfiguration, die Clientmatrix für Codex, ChatGPT, Antigravity, Qoder, OpenClaw und weitere Streamable-HTTP-Clients, das Qoder-Profil mit seinem Negativbeleg, der Negativbeleg auf der NAS und die Aufbewahrungsregel für andere Datenklassen. Die lokalen Prüfungen und ihre Ergebnisse stehen im [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) und im [Remediation-Bericht](docs/reviews/V0_0_1_REMEDIATION_REPORT.md).

## Umsetzung in v0.0.2

Der Qoder-Adapter ist mit Mock-Prozessen qualifiziert. Die folgende Tabelle trennt, was der Adapter selbst durchsetzt, von dem, was nur eine Betriebssystemgrenze außerhalb der Laufzeit erzwingen kann.

| Vorgabe aus dem Qoder-Profil | Stand in v0.0.2 | Grenze |
| --- | --- | --- |
| Gepinnte Laufzeit und Einstellungen mit Prüfsumme | erfüllt: einmalige Prüfung in `qoder.New` | Die Unveränderlichkeit danach setzt ein schreibgeschütztes Dateisystem voraus |
| Leeres Arbeitsverzeichnis, HOME und XDG-Pfade im Auftragsverzeichnis | erfüllt: `TestArgvAndChildEnvironment` | nur Adapterverhalten |
| Auftragsverzeichnis nach jedem Auftrag entfernt | erfüllt: `assertNoJobs` in allen Adaptertests | nur Adapterverhalten |
| Keine Hooks, Plugins, MCP-Server, Werkzeuge, Subagenten | teilweise: `--tools ""`, `--disallowed-tools *`, `--strict-mcp-config`, leere MCP-Konfiguration, `--setting-sources ""`; jede unerwartete Meldung sperrt den Auftrag mit `PROVIDER_UNEXPECTED_ACTION` | Meldung ist keine Sperre; Unterdrückung ist gegen die echte Laufzeit nicht belegt |
| Keine persistente Gesprächshistorie | teilweise: `--no-session-persistence`; in Messschritt 3 entstanden trotzdem Sitzungssegmente und `state.json` | Ursache unbekannt; Dateien fallen mit dem Auftragsverzeichnis weg |
| Zugang nur über den vorgesehenen Pfad, nicht in `argv` | erfüllt: Token ausschließlich in `QODER_PERSONAL_ACCESS_TOKEN` | nur Adapterverhalten |
| Auftragstext nicht in `argv` und nicht in der Prozessumgebung | erfüllt: der Prompt reist über die Standardeingabe der Laufzeit im dokumentierten `stream-json`-Eingabeformat; `TestPromptIsNotVisibleInTheProcess` | Im Adaptercontainer bleibt der Prompt für dieselbe UID und für Root sichtbar, und die Laufzeit schreibt prompttragende Sitzungsdateien in das Auftragsverzeichnis. Der Core protokolliert keine Prompts; der Nachweis dafür bleibt Pflicht |
| Token erscheint nicht in Ausgabe oder Protokoll | erfüllt für den wörtlichen Token: `containsSecret` über Rohausgabe und Fehlerausgabe | Eine maskierte Variante würde nicht erkannt |
| Kein Zugriff auf Core-DB, fremde Secrets, Host-Dateien, Docker-Socket, andere Container, LAN | erfüllt: eigener Adaptercontainer ohne Docker-Socket, ohne Host-Dateisystem, ohne Core-Einhängungen, auf eigenem Netz; gemessen mit `probe.core_db_absent`, `probe.core_tokens_absent`, `probe.openrouter_key_absent`, `probe.docker_socket_absent` | Root auf dem Host und dieselbe UID innerhalb des Adaptercontainers lesen dessen Dateisystem; der Adapter liest sein eigenes Secret |
| Extern durchgesetzte Netzverweigerung mit Allowlist | teilweise: Adapter-Netz ist intern ohne Ausweg, gemessen mit `probe.dns_blocked` und `probe.tcp_blocked` | Durchsetzung kommt aus der Container-Netzwerkconfiguration, nicht von einer externen Firewall. Ein positiver Nachweis auf das freigegebene Qoder-Ziel und eine Allowlist außerhalb des Containers fehlen |
| Getrennte wirksame Identität des Adapters | teilweise: eigener Container, eigenes Secret, eigener Kontrollkanal über Unix-Domain-Socket | Beide Container laufen als UID und GID 10001; die Nummern trennen nichts |

**Folgerung** — Punkt 3 ist teilweise erfüllt: Kein Zugriff auf Core-Datenbank, fremde Secrets, Host-Verzeichnisse und Docker-Socket ist durch den Adaptercontainer erzwungen und gemessen; eine getrennte wirksame Identität bleibt offen, weil beide Container als UID und GID 10001 laufen. Punkt 4 ist nicht erfüllt: Die Standardverweigerung gilt im internen Netz des Adapters, aber nicht extern durchgesetzt, und der positive Kontrollpfad auf das freigegebene Qoder-Ziel fehlt. Punkt 5 ist nicht erfüllt: Der Negativbeleg verlangt die reale CLI, geprüft ist die Mock-Laufzeit. Die Route bleibt deaktiviert, und der Negativbeleg aus [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md) ist vor jeder Live-Freigabe zu erbringen. Die vollständigen Messstände stehen im [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md), die übrigen Prüfungen im [Implementierungsbericht](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md) und im [Remediation-Bericht](docs/reviews/V0_0_2_REMEDIATION_REPORT.md).

Der Core gibt einen Client-Abbruch nicht an einen laufenden Auftrag weiter, solange die Clients Protokollversion 2025-06-18 sprechen; die Bibliothek bindet die Verbindungstrennung erst ab 2026-07-28 an den Handler-Kontext. Der Adapter bricht bei eigenem Verbindungsabbruch sofort ab und räumt auf, der Core läuft einen übernommenen Auftrag bis an die gesetzte Grenze weiter. Ein entweichender Auftrag ist damit kein Ausbruch aus der Isolation, aber eine gebundene Ressource: Er bleibt bis zur Grenze reserviert und kann Kosten erzeugen.

## Umsetzung in v0.0.3

Die lokale Route führt einen Rechenbetrieb ins System ein, der weder Kosten noch Kontingent meldet. Getrennt wird, was der Adapter erzwingt, von dem, was nur die Konfiguration des Betreibers leisten kann.

| Vorgabe | Stand in v0.0.3 | Grenze |
| --- | --- | --- |
| Nur der konfigurierte Endpunkt ist erreichbar | erfüllt: Host und Port am Transport gepinnt, kein Proxy, keine Weiterleitung, `Proxy: nil` | Ein anderer Rechenbetrieb derselben URL ist nicht erkennbar; die Modellidentität wird aus jeder Antwort geprüft |
| Adressprüfung vor dem Versand, sicher gegen Neubinden | erfüllt: Prüfung vor dem Verbindungsaufbau, verbunden wird nur die geprüfte Adresse, eine Adresse je Versuch | Kein zweiter Verbindungsaufbau heißt auch: kein zweiter Versuch nach einem Abbruch |
| Metadaten-Range und unbezeichnete Adressen gesperrt | erfüllt: in jeder Konfiguration, auch mit `0.0.0.0/0`, `TestGuardNeverPermitsTheMetadataRangeEvenWhenConfigured` | Ein freigegebenes CIDR des Betreibers öffnet genau dieses Ziel und wird als „diese Maschine verlassen" gemeldet |
| Weigerung gilt als nicht versendet | erfüllt: `PROVIDER_DENIED` mit `Sent: false`, Reservierung wird freigegeben | Der Nachweis beruht darauf, dass der Adapter vor dem Verbindungsaufbau verworfen hat |
| Keine Kostenbuchung ohne Messung | erfüllt: deklarierte Null mit Quelle `local`, keine Reservierung, Monatsbindung bleibt unverändert | Lokaler Rechenbetrieb ist nicht kostenlos; Strom und GPU-Zeit werden nicht gemessen |
| Kein Retry, kein Fallback, keine Modellumschaltung | erfüllt: genau ein Kataloglese- und ein Chat-Aufruf je Auftrag, Antwort einer anderen Identität sperrt mit `PROVIDER_MODEL_MISMATCH` | Ein Modellwechsel ist eine Konfigurationsänderung des Betreibers, kein Verhalten des Workers |
| Identität und Verfügbarkeit vor dem Versand | erfüllt: Vorprüfung über `/v1/models`, Zustände schlafend und nicht geladen lehnen vor dem Versand ab | Die Vorprüfung ist ein Lesezugriff, keine Zusicherung, dass die nächste Anfrage dieselbe Engine erreicht |
| Antwort nur als Daten | erfüllt: Schema- und Größengrenze, Werkzeugaufruf im Ergebnis sperrt mit `PROVIDER_UNEXPECTED_ACTION`, Denktext verlässt den Adapter nicht | Der Denktext einer Reasoning-Engine kann das Ausgabebudget vollständig verbrauchen; ohne Inhalt antwortet die Engine als abgeschnitten, nicht als Antwort |
| Abbruch und Frist | erfüllt: eigene Auftragsfrist, Abbruch meldetverbrauchte Arbeit als gesendet, Fristüberschreitung bleibt gebunden | Der Rechenbetrieb arbeitet nach einem Abbruch weiter; abbrechen kann nur der Betreiber |
| Live-Nachweis | erfüllt: eine synthetische Delegation über `worker_execute` an Basalt, nativ unter Windows, 1508 ms, deklarierte Null ohne Reservation | Maya, zwei gleichzeitige Engines und der Betrieb auf der NAS sind nicht gemessen; Qoder bleibt deaktiviert |
