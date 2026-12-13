# Übergabe · v0.0.1 und v0.0.2 nach der Adapterqualifikation

**13.12.2026 · STOP nach Container-Isolation und teilweise ausgeführter Offline-Qualifikation.** Stand: `ee1a40b` (unabhängiger DeepSeek-Review, unverändert), `71ed02e` (Review-Remediation), `5851c37` (Adapter über internen UDS-Kontrollkanal), `d42dbfc` (Adaptercontainer, Compose-Isolation, Offline-Qualifikationsskript) und dieser Commit (Übergabe). Seit Messschritt 3 kein weiterer abrechenbarer Aufruf, kein produktives Deployment, kein Git-Push, keine NAS- oder Netzwerkänderung, keine Implementierung von v0.0.3. Die Qoder-Route bleibt deaktiviert. Die Berichte und Betriebsdokumente zu v0.0.2 sind noch nicht geschrieben; die offenen Punkte stehen im Abschnitt „Offen“. Die früheren Stände aus Phase 0B.4 bleiben in [PHASE_0B4](docs/poc/PHASE_0B4.md) und [LIVE_RESULTS](docs/poc/LIVE_RESULTS.md) erhalten.

## Stand nach der Adapterqualifikation

Vollständig im [Implementierungs- und Qualifikationsbericht](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md), Negativtests in [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md).

| Merkmal | Wert |
| --- | --- |
| Umfang | Qoder-Adapter mit Mock-Prozessen, Credits als eigene Einheit im Vertrag, in Policy, Konfiguration, Ledger (SchemaVersion 2) und Execute; OpenRouter unverändert |
| Vertrag | `CreditUsage`, `CreditEstimate`, `Usage.Credits`, `Estimate.Credits`, `QuotaState.RemainingNanoCredits`; neu `PROVIDER_MODEL_MISMATCH`, `PROVIDER_QUOTA_UNVERIFIED`, `PROVIDER_UNEXPECTED_ACTION` |
| Adapter | ein Prozess je Auftrag, nur dokumentierte Flags, 14 feste Umgebungseinträge, Token nur in der Umgebung, Auftragsverzeichnis je Auftrag, deny by default, Warten auf das reguläre Prozessende |
| Tests | 377 Ausführungen: lokal 373 bestanden, 4 unix-spezifisch übersprungen, 0 fehlgeschlagen; im Linux-Test-Image 377 bestanden, 0 übersprungen |
| Race | `go test -race ./...` im Container ohne Warnung; lokal nicht ausgeführt, da kein C-Toolchain vorhanden ist |
| Sicherheit | `govulncheck` v1.11.0, DB 2026-12-11, ohne Befund |
| Gefunden und behoben | Data Race und Überlebensrisiko eines Prozesses beim Abschalten während des Starts; Wiederholung eines verbuchten, fehlgeschlagenen Creditauftrags als „in Arbeit“ |
| Nicht erzwungen | Sicherheitsgrenzen für den Qoder-Prozess: er erbt UID, Dateisystem und Netzwerk-Namespace des Core. Ein isolierter Adaptercontainer ist erforderlich und nicht implementiert |
| Freigaben | Aus Messschritt 4 ist nur A-offline (A1–A4, A9–A11) offline ausführbar; A-container (A5–A8, A12) sowie Stufe B und C erfordern den Adaptercontainer. Jeder abrechenbare Aufruf ist einzeln freizugeben |

Überholt: Die Zeilen „Nicht erzwungen“ und „Freigaben“ beschreiben den Stand vor `d42dbfc`. Der isolierte Adaptercontainer ist seit `d42dbfc` implementiert; siehe den folgenden Abschnitt.

## Stand nach der Container-Isolation

Vollständig implementiert, aber ohne Berichtsdokument: Der Adapter läuft als zweiter Container `worker-mcp-qoder` im selben Compose-Projekt. Nur der Core veröffentlicht einen Port, der Adapter hat keinen, hängt an einem internen Netz ohne Egress, nutzt eigene Secret-Pfade (`secrets`, `secrets.shared`, `secrets.qoder`), läuft als UID 10001 mit schreibgeschütztem Rootfs, `cap_drop ALL`, `no-new-privileges`, `pids_limit 128` und `mem_limit 768m`. Das Compose-Profil `qoder` hält die Standardbereitstellung unverändert. Der Kontrollkanal bleibt der UDS im gemeinsamen Socket-Volume.

Die Offline-Qualifikation erfolgte ausschließlich mit Mock-Prozessen und lokalen Testendpunkten, ohne abrechenbaren Aufruf und ohne produktive Zugangsdaten.

| Lauf | Ergebnis |
| --- | --- |
| Lauf 2, vollständig | 171 Prüfungen bestanden, 8 fehlgeschlagen |
| Lauf 3, abgebrochen | 174 Prüfungen bestanden, 0 fehlgeschlagen bis zum Abschnitt „restart, outage and recovery“ |

Die 8 Fehlschläge aus Lauf 2 sind vollständig zugeordnet: vier waren falsche Erwartungen im Skript (Docker meldet eine leere Portbindung als `{}` statt `null`; JSON-Booleans erscheinen als `False`/`True`), vier waren Folgen davon, dass der Adaptercontainer nach `docker kill` nicht neu startete und die anschließenden Prüfungen gegen einen stehenden Container liefen. Die Erwartungen sind korrigiert und in Lauf 3 bestätigt; der Ausfall- und Wiederherstellungsabschnitt ist nach der Korrektur nicht mehr durchgelaufen.

Belegt in Lauf 2 und Lauf 3: Containerform des Adapters, Kontrollkanal mit 401, 404, 405, 400 und 409, Negativmodi der Mock-Laufzeit, Abrechnungszustände, Prozesssicht ohne Prompt in `argv` und Umgebung, Sonden auf Core-Datenbank, Token, OpenRouter-Schlüssel und Docker-Socket, blockiertes DNS und TCP, Sitzungs- und Diagnosedateien nur im Auftragsverzeichnis, Neustart und Duplikatschutz.

Nicht belegt: automatischer Neustart nach unerwartetem Prozessabbruch, der neue Ausfall-, Wiederherstellungs- und Abbruchabschnitt, jede Aussage über die echte Qoder-Laufzeit.

## Stand nach Messschritt 3

1. **Code.** Der unabhängige [DeepSeek-Review](docs/reviews/V0_0_1_DEEPSEEK_REVIEW.md) ist unverändert in Commit `ecd4674` gesichert. Die Korrekturen liegen in Commit `c12f4f4`; Bericht und Betriebsdokumente in `952ec89`. Die gezielte [Nachprüfung](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) ist unverändert gesichert. Seit dem Aufruf wurde ausschließlich Dokumentation geändert.
2. **Befunde.** H-1, H-2, M-1 bis M-4 und L-1 bis L-8 sind behoben und in der Nachprüfung unabhängig als geschlossen bestätigt. L-9 ist begründet verschoben, L-10 teilweise. N-1 (`verify` und `blocks` mit schreibgeschütztem Mount) ist korrigiert und mit isoliertem Testvolume geprüft.
3. **Prüfung.** Format, Analyse, 124 Testfunktionen mit 218 ausgeführten Tests, frischer Linux-Race-Lauf, `govulncheck` ohne Befund, zwei saubere Builds mit identischem Binary, Containerbetrieb, Protokoll, Codex-Protokoll, Ratengrenzen, Absturzwiederherstellung, Duplikatschutz sowie Sicherung und Restore sind lokal geprüft und im [Remediation-Bericht](docs/reviews/V0_0_1_REMEDIATION_REPORT.md) mit gemessenen Werten festgehalten. Für die erste Delegation wurde keine erneute Testqualifikation durchgeführt, da ausschließlich Dokumentation geändert wurde.
4. **Erste echte Delegation.** Durchgeführt und vollständig gemessen, siehe [Ergebnisse](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md). Ein Auftrag, ein Versuch, kein Retry, kein Fallback, kein direkter OpenRouter-Aufruf.
5. **Aufbewahrung.** Für die lokale Entwicklungsdatenbank gilt eine manuelle Regel: eigene Instanz, nur `synthetic` oder schriftlich `approved`, Ergebnisdaten höchstens 30 Tage, keine Einzelzeilen löschen, ungeklärte Buchungen bleiben. Siehe [Sicherheit](SECURITY.md). Ein Löschmechanismus existiert nicht; eine produktive Aufbewahrungsgarantie wird nicht ausgesprochen.
6. **Nicht geprüft.** Kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, keine Zielhardware, keine 24-Stunden-Beobachtung, keine Restore-Probe auf der NAS, kein Dauerbetrieb.

## Erste echte Delegation in Kürze

| Merkmal | Wert |
| --- | --- |
| Auftrag | `request_id=live-1`, `data_class=synthetic`, `cloud_allowed=true`, Budget 0,01 USD |
| Modell / Endpunkt | `deepseek/deepseek-v4-flash` über `azure`, ZDR, `safety_retention: false`, keine Fallbacks |
| Tokens | 133 Input, 88 Output |
| Kosten | 0,00007721 USD gemeldet, 77 210 Nano-USD im Ledger gebucht, `cost_source=reported` |
| Laufzeit | 1435 ms im Ledger |
| Ledger | ein Versuch `booked`, keine offene Reservierung, keine Routensperre, `integrity=ok` |
| Fachliches Ergebnis | Test kompiliert, `go vet` ohne Befund, `go test` PASS, Mutationsprobe schlägt bei falscher Implementierung an |
| Nachbearbeitung | ein Zeichen: fehlendes abschließendes Zeilenende, deshalb `gofmt -l` |

Der Aufruf belegt die erste der drei Nachweise: erfolgreiche MCP-Inferenzdelegation. Er belegt nicht den Codex-Agententest (weiterhin mit Mock-Provider erbracht) und keine Astra-Token-Einsparung.

**Einschränkung Kostenabgleich.** Der Zähler des Testschlüssels und der Kontozähler zeigten nach dem Aufruf keine Veränderung, obwohl der Anbieter 0,00007721 USD gemeldet hat und das Ledger den Betrag gebucht hat. Der externe Abgleich ist damit über den Zähler nicht eindeutig; es wurde kein weiterer abrechenbarer Aufruf zur Klärung durchgeführt. Die Buchung bleibt als `booked` gebunden.

## Messschritt 2 von v0.0.2 in Kürze

Vollständig in [Messschritt 2](docs/poc/V0_0_2_STEP2_PINNING.md). Messschritt 1 ist unverändert in Commit `d41bab2` gesichert.

| Merkmal | Wert |
| --- | --- |
| Gepinnt | SDK 1.0.62, CLI 1.1.111, Basis-Image per Digest, Lockdatei und Tarball per sha256 |
| Testumgebung | `worker-poc:qoder-1062-v002`; zwei Builds mit identischem `/opt`-Baum (sha256 `4417a40f…`, 3579 Dateien) |
| Läufe | ausschließlich offline, `--network none`, Platzhalter-Token, kein Login, kein abrechenbarer Aufruf |
| Sicherheit | 13 Umgebungsnamen per `env -i`, keine verbotenen Namen, keine Sitzungsreste, Köder-MCP-Server nicht gestartet, Root-Dateisystem schreibgeschützt |
| Overhead | gehärtetes Flag-Set ohne messbaren Aufpreis (279 ms gegenüber 275 ms); rund 340 ms pro Lauf entfallen auf die SHA-256-Pinprüfung |
| SDK-Pfad | daemonbasiert, lehnt `dontAsk` ab, `close()` beendet den Daemon nicht; für Isolation pro Auftrag nicht geeignet |
| Empfehlung | CONDITIONAL GO für Messschritt 3, beschränkt auf den CLI-Pfad; NO-GO für SDK-Daemon-Pfad, NAS- und Netzwerkänderungen |

## Messschritt 3 von v0.0.2 in Kürze

Vollständig in [Messschritt 3](docs/poc/V0_0_2_STEP3_CLI_QUALIFICATION.md); bereinigte Messdaten in [V0_0_2_STEP3_RESULTS.json](docs/poc/V0_0_2_STEP3_RESULTS.json).

| Merkmal | Wert |
| --- | --- |
| Aufrufe | ein Katalog-Vorlauf (nicht abrechenbar) und genau ein Inferenzauftrag, kein Retry, kein Fallback |
| Modell | angefordert `Qwen3.8-Flash`; `init.model` = `Qwen3.8-Flash`, einziger `modelUsage`-Schlüssel `qfmodel` |
| Ergebnis | Exit 0, eine Runde, 0 Werkzeugaufrufe, 0 Berechtigungsverweigerungen, Antwort `{"sum":5}` |
| Credits | `0,02496357142857143` Credits gemeldet; Tokens nicht gemeldet; Kontingent headless nicht abrufbar; USD nicht verwendet |
| Laufzeit | Ergebnis nach 3,8 s, Prozessende nach 15,8 s; 12,0 s Nachlauf nach der Ergebnismeldung, Ursache ungeklärt |
| Ressourcen | 1,53 s CPU, RAM-Spitze rund 245 MB |
| Sicherheit erfüllt | keine Restprozesse, keine Auth-Payload, Arbeitsverzeichnis leer, Köder nicht übernommen, kein Token in Ausgaben oder Diagnosen, keine MCP-Server, keine Plugins |
| Sicherheit nicht erfüllt | Sitzungssegmente und `state.json` trotz `--no-session-persistence`; `init.tools` meldet vier Werkzeuge, dazu 5 Agenten, 19 Skills, 76 Slash-Kommandos; gebündeltes `security-scan`-Plugin mit Hooks-Definition entpackt und nach `HOME` schreibend; 194 Skill-Ressourcen im Konfigurationsverzeichnis; Telemetrieversuch protokolliert |
| Korrektur zu Schritt 2 | Die Aussagen zu fehlenden Sitzungsresten und zu den einzigen Schreibzielen galten nur für offline Läufe mit Platzhalter-Token |
| Empfehlung | GO für Adapterentwicklung mit Mock-Prozessen; CONDITIONAL GO für beaufsichtigten lokalen Adapterbetrieb und eng begrenztes Dogfooding; NO-GO für unbeaufsichtigten Dauerbetrieb und für die Synology |

## Offen

1. **Testschlüssel.** Der Schlüssel ist im OpenRouter-Dashboard zu widerrufen; die lokale Schlüsseldatei unter `D:\tmp\live\secrets` ist danach zu entfernen. Der Schlüssel läuft am 2026-12-14T00:10:00Z ohnehin ab und ist auf 0,10 USD begrenzt.
2. **Entwicklungsinstanz.** Das Volume `worker-mcp-dev-data` enthält den Beleg dieser Delegation. Es gilt die manuelle Regel aus [Sicherheit](SECURITY.md), höchstens 30 Tage; ein Löschen ist eine Betreiberentscheidung.
3. **NAS-Einsatz.** TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe mit Prüfsummen und Zeilenzahlen, Lastprofile, 24-Stunden-Beobachtung und Portkonfliktprüfung für 18082 stehen aus.
4. **LAN- und WAN-Erreichbarkeit.** Verbindliche Anforderung der produktiven Version, keine optionale Erweiterung: Worker MCP muss wie das bestehende CK MCP im LAN und von außen über HTTPS erreichbar sein. Vorgaben, Vorbereitungsschritt und Abnahmekriterien stehen in [Deployment](DEPLOYMENT.md), die Sicherheitsregeln in [Sicherheit](SECURITY.md). Vor der Umsetzung ist die tatsächlich vorhandene CK-MCP-Netzwerk-, Authentifizierungs- und Reverse-Proxy-Konfiguration unter `/volume1/NAS/docker/mcp-server` und im [Referenzrepository](https://github.com/kaichri/synology-mcp-server) zu analysieren. Bevorzugte Richtung mit Entscheidungsvorbehalt: einheitliche externe HTTPS-URL für LAN- und WAN-Clients über den Synology Reverse Proxy und Port 443 mit dem bestehenden NAT-Loopback-Konzept, einheitliche OAuth-Resource-URL und Token-Audience, kein zusätzlicher LAN-Port, sofern technisch nicht erforderlich, keine Beeinträchtigung bestehender NAS-Dienste. Es wurden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt; die lokale Qualifikation von v0.0.1 ist davon nicht betroffen.
5. **Sicherheitszielbetrieb.** OAuth-Zielbetrieb, Qoder-Profil mit Negativbeleg und die Retention für andere Datenklassen sind offen.
6. **Go-Patchstand.** 1.27.5 ist eingespielt und im Image gepinnt. Vor dem NAS-Einsatz ist `govulncheck` erneut auszuführen.
7. **Migrations-Test.** Erledigt für Schema 2: Upgrade von Schema 1, keine Wiederholung beim erneuten Öffnen, Backup und Restore mit Creditdaten sowie Wiederherstellung nach Abbruch sind geprüft. Ein Rollback auf Schema 1 ist nicht vorgesehen; vor einem Einsatz auf der NAS ist die Restore-Probe mit dem neuen Schema zu wiederholen.
8. **Qoder-Zugang.** In Messschritt 3 wurde ein PAT manuell durch den Betreiber bereitgestellt und ausschließlich per stdin an den Container übergeben; es wurde nicht gespeichert und erscheint nicht in Git, Protokollen oder Berichten. Das PAT ist nach Gebrauch zu widerrufen.
9. **Herstellerklärung.** Sieben konkrete Fragen zu automatisiertem PAT-Betrieb, Zusatz-Credits, Ausgabeverarbeitung, Headless-Authentifizierung, Daemon-Lebenszyklus, Zielhardware und Kontingentgrenzen stehen in [Messschritt 2](docs/poc/V0_0_2_STEP2_PINNING.md), Abschnitt 8. Ohne Antwort ist die Zulässigkeit nicht eindeutig festgestellt.
10. **Zielhardware.** Für 1.1.111 existiert kein Artefakt ohne AVX2; die DS423+ mit Intel J4125 ist ungeprüft. Gemessen wurde ausschließlich auf linux/amd64 mit AVX2.
11. **Werkzeug-, Agenten-, Skill- und Hook-Oberfläche.** Der authentifizierte Lauf meldet vier Werkzeuge, fünf Agenten, 19 Skills und 76 Slash-Kommandos und entpackt ein gebündeltes `security-scan`-Plugin mit Hooks-Definition. Eine Unterdrückung ist mit dem dokumentierten Flag-Set nicht belegt; der Negativbeleg gehört in Messschritt 4.
12. **Sitzungssegmente und Diagnosen.** Trotz `--no-session-persistence` entstehen Sitzungssegmente und `state.json` im Konfigurationsverzeichnis. Der Inhalt wurde nicht erfasst, die Promptleckprüfung ist gegenüber JSON-escapten Vorkommen blind. Aufbewahrungs- und Löschregel sind festzulegen; das Konfigurationsverzeichnis ist grundsätzlich als prompttragend zu behandeln.
13. **Nachlauf.** Der Prozess endet erst rund 12 s nach der strukturierten Ergebnismeldung; die Ursache ist ungeklärt und für das Zeitbudget eines Adapters einzuplanen.
14. **Statistik.** Die Zehn-Lauf-Statistik für Start, Discovery und Ende aus [v0.0.2](docs/V0_0_2.md) ist mit einem freigegebenen Aufruf nicht erzeugbar; es liegen nur Einzelwerte vor.
15. **Verbrauchsdaten.** Tokenverbrauch und Kontingent sind headless nicht ermittelbar; belastbar ist allein der gemeldete Creditwert.

### Offen aus der Container-Isolation

16. **Qualifikationslauf.** Der letzte Abschnitt von `scripts/container_isolation_check.sh` (Ausfall, Wiederherstellung, Abbruch) ist nach der Korrektur nicht durchgelaufen; der Lauf wurde beendet. Vor jeder Freigabe erneut ausführen und die Ergebnisse prüfen.
17. **Automatischer Neustart.** `docker kill` ist eine Betreiberaktion und löst die Restart-Policy `unless-stopped` nicht aus (gemessen: `RestartCount` 0, Exit 137); ein Signal an die Init des Containers aus dessen eigenem PID-Namespace wird vom Kernel ignoriert. Der automatische Neustart nach unerwartetem Prozessabbruch ist damit nicht gemessen, die Wiederherstellung nach Betreiberkill ist vorgesehen, aber nicht bestätigt.
18. **Berichte und Betriebsdokumente.** `docs/reviews/V0_0_2_REMEDIATION_REPORT.md` und `docs/reviews/V0_0_2_ISOLATION_REPORT.md` sind nicht erstellt. ARCHITECTURE.md, SECURITY.md, DEPLOYMENT.md, AGENTS.md, ROADMAP.md und `docs/poc/V0_0_2_STEP4_TEST_PLAN.md` sind nicht auf den Stand von `d42dbfc` gebracht; Zwei-Container-Topologie, neue Secret-Pfade, Migrationsgrenzen v0.0.1↔v0.0.2 und der reduzierte Live-Plan fehlen dort.
19. **Regression.** Nach `d42dbfc` wurden gofmt, go vet, `go test -count=1 ./...`, der frische Linux-Race-Lauf, govulncheck, die Linux-AMD64-Builds und die übrigen Prüfungen des Auftrags nicht erneut ausgeführt. Für `testdata/mockcli` und `testdata/udsdial` liegen vor: gofmt ohne Befund, go vet ohne Befund, Build für linux/amd64 erfolgreich.
20. **Live-Testschritte.** Die vier verbleibenden Schritte (drei abrechenbare Negativtests und ein nicht abrechenbarer Test) sind nicht als Freigabevorlage mit Prompts, Reihenfolge, Abbruchkriterien, erwarteten Credits und Restrisiko ausgearbeitet.
21. **Egress der echten Route.** Das qualifizierte Netz ist ohne Egress; die echte Laufzeit benötigt api.qoder.sh. Ein durchsetzender Mechanismus für ein freigegebenes Ziel ist weder entworfen noch geprüft. Die Qoder-Route bleibt gesperrt.
22. **Reasoning-Stufe.** Der Adapter nimmt nur die konfigurierte Stufe `WORKER_QODER_EFFORT` an; der Handshake meldet die Liste aus `WORKER_QODER_EFFORTS`. Ob der Core aus dieser Liste wählt, ist vor den Live-Tests zu prüfen.
23. **`control_response`.** In Messschritt 3 wurde keine `control_response` beobachtet, weil der Prompt als Argument übergeben wurde; der Adapter verlangt sie nicht. Ob die gepinnte CLI im stream-json-stdin-Modus eine sendet, ist ein offenes Annahmekriterium des Live-Tests.
24. **Speichergrenze des Adapters.** `mem_limit 768m` ist eine Hypothese; die Adapterleistung mit der echten Laufzeit ist nicht gemessen.

## Nächste Schritte nach Freigabe

1. Testschlüssel widerrufen und lokale Schlüsseldatei entfernen.
2. Für weiteres lokales Dogfooding die Auflagen aus der [Empfehlung](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md) einhalten: beaufsichtigt, nur `synthetic` oder schriftlich `approved`, eigene Instanz, kein zweiter Versuch bei Fehlern, Kostenabgleich über die Kontoabrechnung.
3. TLS- und Proxy-Pfad, zweites LAN-Gerät und gesperrtes Netz prüfen.
4. Vor einem NAS-Einsatz die Schritte aus [Deployment](DEPLOYMENT.md) abarbeiten, einschließlich Restore-Probe nach [Runbook](docs/runbooks/RESTORE.md) und 24-Stunden-Beobachtung.
5. Vor der Netzkonfiguration die CK-MCP-Konfiguration analysieren und die [Netzabnahme](DEPLOYMENT.md) vollständig bestehen.
6. Für v0.0.2 sind die Messschritte 1, 2 und 3 aus [v0.0.2](docs/V0_0_2.md) abgeschlossen und der Adapter ist mit Mock-Prozessen qualifiziert. Messschritt 4 ist vorbereitet: nur A-offline (A1–A4, A9–A11) ist offline ausführbar; A-container (A5–A8, A12) sowie Stufe B und C erfordern zuerst den isolierten Adaptercontainer. Jeder abrechenbare Aufruf ist einzeln freizugeben.
7. Vor jeder Live-Freigabe der Qoder-Route: der Adaptercontainer ist seit `d42dbfc` implementiert; die Offline-Qualifikation ist teilweise belegt und noch nicht abgeschlossen (siehe „Offen aus der Container-Isolation“), Stufe C ist mit der echten Laufzeit nicht geprüft, danach folgt Stufe B mit den Voraussetzungen aus [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md).

## Betreiberentscheidungen

- Umgang mit dem Volume `worker-mcp-dev-data` und den temporären Messartefakten unter `D:\tmp\live`
- Zeitpunkt des NAS-Einsatzes
- Externe MCP-URL (Hostname und Pfad), OAuth-Aussteller und Audience-Konzept sowie Reverse-Proxy-Regel für Worker MCP, konfliktfrei zum bestehenden CK MCP
- Umgang mit Retention und Löschpfad für andere Datenklassen
- Start der Qoder-Anbindung nach [v0.0.2](docs/V0_0_2.md), je Messschritt einzeln
- Widerruf des in Messschritt 3 verwendeten Qoder-PAT
- Freigabe von Messschritt 4 und Art der Bereitstellung des Qoder-Zugangs
- Entscheidung zum isolierten Qoder-Adaptercontainer: seit `d42dbfc` umgesetzt; offen sind Egress-Konzept für die echte Route, Ressourcengrenzen und Zeitpunkt der Produktivsetzung
- Entscheidung zum Budgetvorschlag für Stufe B aus [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md), Abschnitt 8
- Zeitpunkt und Inhalt der Herstelleranfrage aus [Messschritt 2](docs/poc/V0_0_2_STEP2_PINNING.md), Abschnitt 8

Keine Entscheidung wird durch diesen Stand vorweggenommen. Testzugänge sind nach Gebrauch beim Betreiber zu widerrufen. Kein Zugriff auf produktives CK MCP. Die Regeln aus [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) gelten unverändert.
