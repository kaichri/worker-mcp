# Synology-Betriebsplan

**Nur Planung für den NAS-Betrieb.** Alle Schritte gelten für spätere, freigegebene Arbeiten. Keine Feststellung über den laufenden NAS-Zustand. Projektvorschlag auf der DS423+ mit 18 GB RAM unter `/volume1/NAS/docker/worker-mcp`. Eigenes GitHub-Repository, eigener Compose-Projektname und Container `worker-mcp`, 24/7 mit `restart: unless-stopped`. Linux AMD64, Synology Container Manager und Docker Compose. Compose-Datei als einzige Betriebsdefinition, keine parallele Pflege im GUI.

**Verbindlich für die produktive Version:** Worker MCP muss wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über HTTPS erreichbar sein. Das ist keine optionale Erweiterung; siehe Abschnitt „LAN und WAN über HTTPS“. Aktuell werden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt, und die lokale Qualifikation von v0.0.1 wird dadurch nicht unterbrochen.

## Stand v0.0.1

Die lokale Implementierung ist abgeschlossen und im [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) mit tatsächlichen Werten dokumentiert. Sie ersetzt keine NAS-Prüfung.

Vorhanden sind `Dockerfile`, `docker-compose.yml`, `.dockerignore`, `.gitignore` und `config.env.example`. Der Container läuft als UID 10001 mit schreibgeschütztem Rootfs, ohne Capabilities, mit `no-new-privileges`, 64 Prozessen, 512 MiB und 1 CPU. Der Port ist `127.0.0.1:18082` auf Container-Port 8080, das Volume `worker-mcp-data` liegt an `/data`, die Token-Datei wird schreibgeschützt unter `/run/secrets` eingebunden, `stop_grace_period` beträgt 30 s.

Lokal geprüft sind Build, Compose-Konfiguration, Healthcheck, Nicht-Root-Betrieb, Persistenz, Neustart, geordnetes Ende mit laufendem Auftrag, Absturzwiederherstellung, Restore in ein neues Volume, Ressourcen im Leerlauf und im Auftrag sowie das MCP- und Codex-Protokoll. Seit dem Review zusätzlich geprüft: Siedlung nach Client-Abbruch vor, während und nach dem Provideraufruf sowie während des Settlements, zwei getrennte Ratenlimits, erzwungener Input-Overhead, Token-Ablauf und der lokale Restore-Drill nach [Runbook](docs/runbooks/RESTORE.md).

**Restore-Voraussetzung.** Ein wiederhergestelltes Datenverzeichnis muss dem Benutzer 10001 gehören, das Verzeichnis mit `0700` und die Datenbank mit `0600`. Ein von Hand angelegtes Volume mit `root`-Eigentümer führt beim Start zu `attempt to write a readonly database (1544)`; der Dienst bricht ab, statt fehlerhaft zu laufen. Die ausführbare Befehlsfolge steht im [Restore-Runbook](docs/runbooks/RESTORE.md).

Offen für den NAS-Einsatz sind TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe auf der NAS mit Prüfsummen und Zeilenzahlen, Lastprofile mit einem und zwei Aufträgen, 24-Stunden-Beobachtung sowie Portkonfliktprüfung für 18082. Der Go-Patchstand ist seit dem Review auf 1.27.5 angehoben. Zusätzlich offen und verbindlich ist die LAN- und WAN-Erreichbarkeit über den bestehenden HTTPS-Port 443 samt Reverse Proxy, DDNS- und Zertifikatskonzept, NAT-Loopback, eigener konfliktfreier MCP-URL und der vorab zu erhebenden CK-MCP-Konfiguration.

## Stand v0.0.2

Der Qoder-Adapter ist mit Mock-Prozessen implementiert und als eigener Container offline qualifiziert; siehe [Implementierungsbericht](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md), [Remediation-Bericht](docs/reviews/V0_0_2_REMEDIATION_REPORT.md) und [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md). Die Qoder-Route ist standardmäßig deaktiviert; aktiviert wird sie erst nach dem Egress-Nachweis auf das freigegebene Ziel. Kein abrechenbarer Aufruf, keine NAS-Installation, keine Netzwerkänderung.

**Modellidentität.** Für die gepinnte CLI 1.1.111 sind die beobachteten Werte `WORKER_QODER_MODEL=Qwen3.8-Flash` und `WORKER_QODER_MODEL_ID=qfmodel`. Ohne `WORKER_QODER_MODEL_ID` schlägt die Identitätsprüfung sicher mit `PROVIDER_MODEL_MISMATCH` fehl.

**Prompt-Sichtbarkeit.** Der Auftragstext steht nicht in `argv` und nicht in der Prozessumgebung; er reist über die Standardeingabe der Laufzeit. Innerhalb des Adaptercontainers bleibt er für dieselbe UID und für Root sichtbar, und die Laufzeit schreibt prompttragende Sitzungsdateien in das Auftragsverzeichnis, das nach jedem Auftrag entfernt wird. Der Core protokolliert keine Prompts.

**Topologie.** Zwei Container im selben Compose-Projekt. Der Core `worker-mcp` hält den Ledger und veröffentlicht ausschließlich `127.0.0.1:18082 → 8080`. Der Adapter `worker-mcp-qoder` läuft hinter dem Compose-Profil `qoder`: kein veröffentlichter Port, internes Netz ohne Ausweg, schreibgeschütztes Rootfs, `cap_drop ALL`, `no-new-privileges`, 128 Prozesse, 768 MiB Speicher, eigene Ressourcenbegrenzung, keine Core-Mounts, kein Docker-Socket, kein Host-Dateisystem. Der Kontrollkanal zum Core ist ein Unix-Domain-Socket auf dem Volume `worker-mcp-qoder-socket` unter `/run/worker-qoder`; nur dieses Volume ist geteilt, der Core bleibt alleiniger Schreiber des Ledger. Die frühere Option „Sidecar nur nach gesondertem Entscheid“ ist entschieden: Der Einzelcontainer reicht für das Qoder-Profil nicht aus und ist ersetzt.

Secrets liegen getrennt: `./secrets` mit `worker_token` für den Core, `./secrets.shared/worker_qoder_adapter` als Kanalgeheimnis für beide Container und `./secrets.qoder/worker_qoder_token` als Qoder-Token. Die Verzeichnisse werden schreibgeschützt eingebunden; der Core sieht den Qoder-Token nicht, der Adapter weder Core-Token noch OpenRouter-Schlüssel — gemessen mit `core.no_qoder_token_mount` und `adapter.no_core_secrets`. Die Dateirechte setzt der Betreiber vor dem Start: Eigentum der Dienst-UID, keine Gruppen- oder Weltlesbarkeit. Im Core-Protokoll erscheinen nur Digests. Die Verzeichnisse bleiben außerhalb des Build-Kontexts und enthalten in der Auslieferung keine Beispiele mit echten Werten.

**Update und Rückstand zusammen.** Bild und Compose-Datei gehören zu einem Stand: Der Kontrollkanal trägt eine Protokollversion, und der Adapter lehnt jede abweichende Version vor dem Auftrag ab. Darum beide Teile gemeinsam einspielen und gemeinsam zurückrollen. Vor dem Update Aufträge abwarten oder abbrechen und den Ledger sichern; nach dem Update `GET /v1/hello` und einen Auftrag mit unbrauchbarer Kennung prüfen, der nicht abgerechnet wird. Die Datenbank wandert beim ersten Start in einem Schritt von Schema 1 auf Schema 2. Ein Zurückrollen auf v0.0.1 mit einer Datenbank im Schema 2 scheitert absichtlich an der Prüfung „neuer als unterstützt“; der Rückweg ist die Sicherung vor dem Update.

**CPU-Bedarf der drei Laufzeitformen.**

| Form | Stand | CPU-Bedarf |
| --- | --- | --- |
| Eigenständige CLI | einziger qualifizierter Pfad; Messschritt 3 | auf der Zielhardware nicht gemessen |
| SDK-Daemon | gesperrt: das SDK verweigert `dontAsk` bei Daemon-Queries ([0B.2](docs/poc/PHASE_0B2_RESULTS.md)) | nicht relevant, solange der Pfad gesperrt bleibt |
| Zusätzliche Worker-Laufzeit | nicht Teil von v0.0.2 | entfällt |

Messschritt 3 lief auf linux/amd64 des Entwicklungsrechners mit `--cpus 1`, nicht auf dem Intel Celeron J4125 der DS423+ ohne AVX2. Der Hardwaretest bleibt offen und ist vor einer NAS-Freigabe zu erbringen.

**Ressourcengrenzen.** Messschritt 3 verwendete `--tmpfs /tmp:rw,noexec,nosuid,size=128m`, `--memory 1024m`, `--pids-limit 128`. Die Compose-Definition setzt für den Core 16 MiB `/tmp`, 512 MiB Speicher und 64 Prozesse, für den Adapter 256 MiB `/tmp` ohne Ausführbarkeit, 768 MiB Speicher, 128 Prozesse und je 1 CPU. Ob 256 MiB für ein Auftragsverzeichnis mit Arbeits-, Home-, Konfigurations- und Diagnoseverzeichnis genügen und ob 768 MiB die Laufzeit tragen, ist nicht gemessen; 768 MiB sind eine Annahme. Die Werte werden hier nicht geändert; die Prüfung gehört zur Freigabe des Qoder-Profils.

## Stand v0.0.3

Die lokale Inferenzroute ist implementiert und qualifiziert; Messwerte und Grenzen stehen im [Implementierungsbericht](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md). Kein NAS-Zugriff, keine Netzwerk-, Firewall- oder Routeränderung, kein Push.

**Ein Endpunkt je Instanz.** `WORKER_PROVIDER=local` bindet genau einen OpenAI-kompatiblen Endpunkt und genau eine Modellidentität. Betreiben zwei Engines denselben URL und Port abwechselnd, bleibt das eine Instanz; zwei gleichzeitige Engines brauchen zwei Instanzen mit eigenen Ports, eigenen Profilen und eigenen Tokens. Eine automatische Modellumschaltung gibt es nicht.

**Qualifikation nativ unter Windows.** Für die einzelne synthetische Delegation läuft der Core als native Binärdatei, weil die Engines auf dem Entwicklungsrechner liegen. Die geprüfte Folge ist: Binärdatei bauen, Token anlegen, mit `WORKER_PROVIDER=local` starten, Health-Prüfung, ein Auftrag über `worker_execute`, Ledger prüfen. Der Behälterpfad bleibt die Auslieferung; die native Ausführung ist ein Qualifikationsschritt, kein Betriebsmodell.

**Reichweite im Container.** `127.0.0.1:8080` ist die Engine auf dem eigenen Rechner, nicht die Engine des Wirts. Ein Container erreicht den lokalen Rechenbetrieb nur über eine ausdrücklich freigegebene Adresse des Wirts oder des LAN, und diese Adresse gehört als CIDR in `WORKER_LOCAL_ALLOWED_NETS`. Die Entscheidung über die konkrete Abbildung fällt mit dem ersten NAS-Deployment; bis dahin bleibt die Container-Reichweite ungeprüft.

**Vorbereitung auf die DS423+.** Für v0.0.4 gilt: Worker MCP als eigenständiger Container, lokale Inferenzserver über abgesicherte LAN-Verbindungen, Qoder bleibt deaktiviert. Sämtliche bestehenden CK-MCP-Regeln bleiben verbindlich — HTTPS über den bestehenden Port 443, Reverse Proxy, Authentifizierung auch im LAN, Backup, Rollback und konfliktfreie MCP-URL. Eine Engine auf dem Windows-PC ist im NAS-Betrieb nur über das LAN erreichbar; ob sie dort überhaupt laufen soll, entscheidet der Betreiber vor der Umsetzung.

## Abgleich mit CK MCP

[Referenzdateien und Stand](docs/QUELLEN.md). Das Referenzverzeichnis auf der NAS bleibt unberührt. Die zwölf Update-Schritte unten übernehmen die Betreiberanforderung. Das CK-README selbst zeigt einen kombinierten Build und Start.

| In CK geprüft | Folgerung für Worker |
| --- | --- |
| Python-Slim, explizite Kopierliste, CA-Zertifikate, UID/GID 10001, HOME in /tmp, separater Healthcheck | Kopierliste und Non-Root übernehmen, Go in mehreren Stufen bauen. Eigenen Benutzer und Schreibrechte isoliert prüfen. |
| Compose mit config.env, zusätzlicher .env für Interpolation, Secret-Datei, benanntem /data-Volume, 512 MiB, alle Capabilities entfernt | Eigenes Volume und eigene Secrets. 512 MiB als Messhypothese. Konfiguration vereinfachen. |
| Anonymer LAN-Listener 8000, authentifiziertes Proxy-Backend auf Loopback 8001, OAuth-Scopes, statische Alt-Tokens nur lesend | Beide Ports meiden. Ein authentifizierter Worker-Listener. Keine CK-Tokens, Datenbanken, OAuth-Schlüssel oder gemeinsam genutzten Mounts. |
| .dockerignore, Offline-Suite einschließlich Transport, Schemaabgleich, reine Dokumentation ohne Redeployment | Vor Build Kontext prüfen und Offline-Suite übernehmen. Kein Deployment für Phase 0A. |

## Build und Laufzeit

Ab erster Implementierung Dockerfile, docker-compose.yml, .dockerignore, .gitignore, config.env.example ohne Zugangsdaten und Lockdateien versionieren. Builder mit festem Go-Patchstand (1.27.5), Basisimages per Digest, go.mod/go.sum und Modulprüfung. Tests in eigener Stufe, reproduzierbare Buildflags, Quell-SHA als Image-Label und unveränderlicher Release-Tag. Nur explizite Quellen kopieren. Produktionsstufe mit Binary, CA-Bundle, erforderlichen Laufzeitbibliotheken und ggf. Zeitzonendaten. Keine Compiler, Git-Historie, Testdaten oder Konfiguration. Zwei saubere Builds für AMD64 vergleichen und Abweichungen an Binary, Abhängigkeiten und Image-Metadaten erklären. Basisupdates nur per Review. Die apk-Pakete der Laufzeitstufe (`ca-certificates`, `tzdata`) werden bewusst nicht versioniert: sie wandern mit dem per Digest gepinnten Basisimage mit. Der Reproduzierbarkeitsvergleich deckt daher das Go-Binary ab, nicht die Paketebene des Laufzeitimages.

Standardprofil ohne Qoder muss allein funktionieren. Qoder-Profil nur nach [PoC](docs/poc/PROVIDER.md) mit gepinnter CLI samt Prüfsumme, ggf. Node und SDK mit Lockdatei. Native Linux-x86_64-Bibliotheken, libc, Zertifikate, DNS, nicht interaktiven Start und Updateverhalten im finalen Image prüfen. Keine Downloads oder Selbstupdates beim Start. Kein Windows-Dienst oder PC-Token-Refresh. Keine Projektverzeichnisse einbinden. Die Topologie für das Qoder-Profil ist entschieden und gebaut (Abschnitt „Stand v0.0.2“, Topologie): isolierter Adaptercontainer, Kontrollkanal zum Core ausschließlich über Unix-Domain-Socket, internes Netz ohne Ausweg, kein veröffentlichter Port, keine Core-Mounts; beide Container laufen als UID und GID 10001. Ein erneutes Abwägen eines Sidecars findet nicht statt. Aktiviert wird die Route erst nach dem Egress-Nachweis auf das freigegebene Ziel.

Privilegien entziehen (cap_drop ALL, no-new-privileges, kein privileged, kein Docker-Socket, kein Host-Netz). Read-only Rootfs, begrenztes tmpfs für /tmp und flüchtiges HOME, eigener Bridge-Bereich, begrenzte Prozesszahl und rotierende Logs. DSM-Unterstützung und tatsächliche Wirksamkeit vor Betrieb prüfen.

## Konfiguration und Persistenz

- `config.env` lokal beim Betreiber, im Dienst über env_file. Nur Laufzeitoptionen wie Provider-Aktivierung, Fristen, Log-Level und Dateiverweise. Für Compose-Interpolation bei Bedarf explizit dieselbe Datei via --env-file bei jedem Compose-Aufruf angeben. env_file allein befüllt keine Compose-Platzhalter. Alternativ feste sichere Bindung ohne Interpolation. Keine Ausgabe aufgelöster Werte. Betreibergrenzen haben Vorrang vor SQLite-Profilen.
- Eigene Secret-Dateien außerhalb des Build-Kontexts, restriktive ACL, read-only unter /run/secrets. Zugriff als Dienst-UID testen. Beispiele enthalten nur Platzhalter. Keine Geheimnisse in Build-Argumenten, Labels oder Kommandozeilen.
- Adapter getrennt konfigurieren: Core-Umgebung über `WORKER_ENV_FILE` (Vorgabe `config.env`), Adapter-Umgebung über `WORKER_ADAPTER_ENV_FILE` (Vorgabe `config.adapter.env`). Secret-Verzeichnisse sind getrennt: `WORKER_SECRET_DIR` (Vorgabe `./secrets`) für `worker_token`, `WORKER_SHARED_SECRET_DIR` (`./secrets.shared`) für das Kanalgeheimnis `worker_qoder_adapter`, `WORKER_QODER_SECRET_DIR` (`./secrets.qoder`) für `worker_qoder_token`. Das Compose-Profil `qoder` startet den Adapter nur mit Adapterdatei und seinen beiden Secret-Dateien; `docker compose config` ohne Profil bleibt ohne sie gültig. Im Core muss `WORKER_QODER_ENABLED` ausdrücklich `true` sein, sonst bleibt die Route gesperrt. Der Qoder-Token gehört ausschließlich in den Adapter; der Core erhält ihn nicht.
- Eigenes benanntes lokales Volume `worker-mcp-data` an /data für worker.sqlite3 samt Journal, Schema, Reservierungen und Metriken. Keine SMB/NFS-Datenbank. Volume-Identität vor Update prüfen. Bei unerwartet leerem Bestand Start abbrechen. Erstanlage nur beim ausdrücklich freigegebenen Erststart.
- Vor jedem Update und vorgeschlagen täglich konsistent sichern. Aufträge sperren und abschließen, dann `worker-mcp backup` (konsistente Einzeldatei) oder nach sauberem Stopp das komplette Datenverzeichnis sichern. `backup` und `verify` öffnen das Ledger mit `journal_mode(WAL)` und brauchen deshalb ein beschreibbares Verzeichnis bei gestopptem Dienst; die ausführbare Befehlsfolge steht im [Restore-Runbook](docs/runbooks/RESTORE.md). Keine einzelne Live-Datei bei WAL kopieren. Konfiguration, Secret-Dateien getrennt verschlüsselt, ACL, SHA, Schema, Image-ID und Compose-Definition demselben Sicherungsstand zuordnen. Prüfsummen, zugriffsbeschränkte Kopie außerhalb der NAS, sieben Tagesstände und letzten qualifizierten Stand vorhalten. Aufbewahrung durch Betreiber bestätigen.
- Rücksicherung vor Erstfreigabe und vor Schemawechsel in neues isoliertes Volume nach [Restore-Runbook](docs/runbooks/RESTORE.md) proben, `verify` mit `integrity_check = ok`, Schema, Zeilenzahlen, gebundenen Beträgen und offenen Reservierungen vergleichen. Ohne Providerzugriff starten. Wiederherstellungszeit messen. Bei verlorenem Buchungszeitraum Ausführung bis zum externen Kostenabgleich sperren.

## LAN und WAN über HTTPS

**Verbindliche Anforderung der produktiven Version, keine optionale Erweiterung.** Worker MCP muss später wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über das Internet erreichbar sein. Die Einrichtung erfolgt erst im Rahmen der produktiven Freigabe. Bis dahin werden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt; die lokale Qualifikation von v0.0.1 bleibt unverändert.

### Vorgaben

| Vorgabe | Festlegung |
| --- | --- |
| Container | eigenständig, 24/7, `restart: unless-stopped`, eigener Compose-Projektname, kein eingeschalteter Windows-PC als Voraussetzung |
| LAN | Zugriff über die lokale NAS-IP, authentifiziert |
| WAN | ausschließlich HTTPS über den bestehenden Port 443; keine direkte WAN-Freigabe interner Worker-MCP-Ports |
| Reverse Proxy | Synology Reverse Proxy, bestehendes DDNS- und TLS-Zertifikatskonzept |
| NAT-Loopback | kompatibel mit der vorhandenen Lösung; LAN-Clients erreichen denselben Dienst über die externe URL |
| URL | eigene, konfliktfreie MCP-URL ohne Überschneidung mit der CK-MCP-URL; Hostname und Pfad sind bei der Vorbereitung festzulegen |
| Authentifizierung | eigene Identitäten, eigene Secrets, eigenes Token- und OAuth-Konzept; auch im LAN verpflichtend, weil Modellaufrufe Kosten verursachen |
| Datenbank | eigene persistente Instanz, getrennt von CK MCP |
| Nachbardienst | keine Beeinträchtigung des bestehenden CK MCP |

Vorschlag für die interne Bindung: DSM-Reverse-Proxy auf `127.0.0.1:18082` → Container-Port 8080. 18082 ist ungeprüft; ein Konflikt erfordert eine neue Zuordnung vor dem Start. Vor Festlegung sind Host-Listener, Docker-Bindungen, DSM-Regeln und reservierte Ports zu vergleichen. Docker vor 28 kann Loopback-Ports im selben L2-Netz erreichbar machen.

**Offener Punkt LAN-Bindung.** Die aktuelle Bindung `127.0.0.1:18082` ist aus dem LAN nicht erreichbar. Für den geforderten LAN-Zugriff über die NAS-IP muss die Bindung bei der Vorbereitung neu festgelegt werden. Bevorzugt ist ein DSM-Reverse-Proxy-Eintrag, über den auch LAN-Clients die externe URL nutzen; ein zusätzlicher LAN-Listener nur, wenn technisch erforderlich. Diese Entscheidung fällt bei der Vorbereitung; jetzt wird nichts geändert. In keinem Fall wird ein interner Port direkt im WAN freigegeben.

### Bevorzugte Netzwerkarchitektur mit Entscheidungsvorbehalt

Bevorzugt wird eine einheitliche externe HTTPS-URL, über die LAN- und WAN-Clients denselben Dienst erreichen:

- Synology Reverse Proxy über den bestehenden Port 443.
- Nutzung des bestehenden NAT-Loopback-Konzepts.
- Einheitliche OAuth-Resource-URL und Token-Audience für beide Zugriffswege.
- Kein zusätzlicher LAN-Port, sofern technisch nicht erforderlich.
- Keine Beeinträchtigung bestehender NAS-Dienste.

Das ist eine Zielrichtung, keine Festlegung. Die endgültige Entscheidung fällt erst nach der Analyse der tatsächlichen CK-MCP-Infrastruktur: Netzwerk- und Portbindung, Authentifizierung, Reverse-Proxy-Regeln, Zertifikats- und DDNS-Konzept sowie OAuth-Endpunkte, Resource-URLs und Token-Audiences. Erzwingt die CK-MCP-Konfiguration einen anderen Weg, wird die Abweichung begründet dokumentiert. Die verbindlichen Anforderungen oben gelten unverändert.

### Vorbereitungsschritt vor der Umsetzung

Vor jeder Netzkonfiguration ist die tatsächlich vorhandene CK-MCP-Konfiguration zu analysieren: Netzwerk- und Portbindung, Authentifizierung, Reverse-Proxy-Regeln, Zertifikats- und DDNS-Konzept sowie OAuth-Endpunkte, Resource-URLs und Token-Audiences. Quellen sind der bestehende Dienst unter `/volume1/NAS/docker/mcp-server` und das [Referenzrepository](https://github.com/kaichri/synology-mcp-server). Bewährte Konventionen werden übernommen, soweit sie für Worker MCP geeignet sind; Abweichungen werden begründet dokumentiert. Das Referenzverzeichnis auf der NAS bleibt unberührt.

Konflikte zwischen beiden Diensten sind ausdrücklich zu prüfen und auszuschließen: OAuth-Endpunkte, Resource-URLs, Token-Audiences, Reverse-Proxy-Regeln, Ports und Zertifikate. Keine gemeinsam genutzten Tokens, OAuth-Schlüssel, Datenbanken oder Mounts.

### Clientkompatibilität

Vor der Freigabe ist die Authentifizierung mit Codex, ChatGPT, Antigravity, Qoder, OpenClaw und weiteren Streamable-HTTP-MCP-Clients zu prüfen. Für externe Clients ist langfristig dasselbe kompatible OAuth- beziehungsweise Bearer-Konzept wie beim bestehenden CK MCP vorgesehen; die Auswahl des Ausstellers bleibt offen und wird anhand der Clientmatrix qualifiziert. Siehe [Sicherheit](SECURITY.md).

### Proxy-Anforderungen

Proxy muss Host, Autorisierung, MCP-Header, Abbruch und ggf. SSE korrekt übertragen. Keine Pufferung langer Antworten, Proxy-Frist über Anwendungsfrist. Authentifizierung auch am Backend erzwingen. Erst DNS, TLS und Pfad, danach [Authentifizierung](SECURITY.md) testen. Direktzugriff aus zweitem LAN-Gerät sowie nicht erlaubtem Netz negativ testen, bei unerlaubter Erreichbarkeit Freigabe stoppen. Keine Änderung an DNS, Netzwerk, Zertifikaten, Firewall, Proxy oder Login ohne Freigabe.

### Produktive Netzabnahme

| Kriterium | Nachweis |
| --- | --- |
| MCP-Zugriff aus dem LAN | autorisierter `tools/list`- und Testaufruf von einem zweiten LAN-Gerät |
| MCP-Zugriff aus einem externen Netz | derselbe Nachweis aus einem gesperrten Netz über Port 443 |
| Gültiges HTTPS-Zertifikat | vollständige Kette, Hostname, Ablaufdatum |
| Korrekte Authentifizierung | gültige Zugangsdaten ergeben 200 |
| Ablehnung fehlender oder ungültiger Zugangsdaten | 401 ohne Token, 403 bei falschem Scope oder Origin, kein Provideraufruf |
| Keine direkte externe Erreichbarkeit interner Ports | Negativtest auf 18082 und den Container-Port von außen |
| Funktionierende NAT-Loopback-Lösung | LAN-Client erreicht die externe URL |
| Zugriff bei ausgeschaltetem Windows-PC | Nachweis ohne Beteiligung des Entwicklungsrechners |
| Unveränderte Funktion des bestehenden CK MCP | CK-MCP-Prüfung vor und nach der Einrichtung |
| Einhaltung aller bisherigen Budget- und Sicherheitsanforderungen | unveränderte Grenzen aus [Sicherheit](SECURITY.md) |

## Update in zwölf Schritten

1. Im Worker-Verzeichnis Ist-Zustand mit Git-Status, Branch, HEAD, laufender Image-ID samt Revision, Compose-Version, Mounts, Schema und Health dokumentieren. Abweichungen oder lokale Änderungen klären. Beim Erststart fehlenden Vorgänger vermerken.
2. Sicherung wie oben verifizieren. Altes Image lokal mit eindeutigem Tag erhalten. Bei längerer Entwicklungszeit unmittelbar vor Umschaltung erneut sichern und Änderungen seit Schritt 1 prüfen.
3. Auf Windows entwickeln, Offline-, Integrations-, Transport-, Migrations-, Restore- und Linux-AMD64-Tests durchführen. Experimente unter separatem Projektnamen mit eigenen Ports, Volumes, Konfigurationen, Testidentitäten und Budgets.
4. Diff, Abhängigkeiten, Tests und Rollback reviewen. Erst nach Freigabe auf GitHub veröffentlichen. Produktionsfreigabe getrennt dokumentieren, Ziel-SHA festhalten.
5. Nur Worker-Repository auf NAS aktualisieren. Nach git fetch geprüften Ziel-Commit mit `git merge --ff-only <freigegebene-SHA>` übernehmen, HEAD vergleichen. Bei Divergenz stoppen.
6. Bestehende config.env, Secrets, Rechte und Volume erhalten. Neue Pflichtfelder nur als geprüfte Ergänzung durch Betreiber. `docker compose config --quiet` und Release-Zuordnung prüfen.
7. `docker compose build --pull` ausführen, mit demselben Profil wie im Betrieb. Digest-Pins, freien Speicher und neue Image-IDs von Core und Adapter prüfen. Bei Fehler Altbetrieb erhalten.
8. Neue Aufträge sperren, laufende abwickeln, finalen Backupstand bestätigen. `docker compose up -d` nur für Worker. Versionierte Migrationen unter exklusiver Sperre. Keine automatische destruktive Migration.
9. `docker compose ps`, Health, Restart-Zähler, Ressourcen und begrenzte bereinigte Logs prüfen. Mounts und Revision mit Soll vergleichen. Bei aktivem Profil zusätzlich die Gesundheitsprüfung des Adapters und den Kontrollkanal prüfen.
10. MCP- und Provider-Smokes gemäß Tabelle durchführen. Kostenpflichtige Tests nur mit eigenem genehmigten Rahmen.
11. Codex, Antigravity und OpenClaw einzeln prüfen. Bei Schemaänderung Discovery erneuern. Cloud-Pfad von unabhängigem Client bei ausgeschaltetem Windows-PC verifizieren. Erst nach Erfolg für normale Aufträge öffnen.
12. Bei fehlerhafter Migration, Exposition, Datenabweichung, instabilem Health, beeinträchtigten Nachbardiensten oder fehlgeschlagener Pflichtprüfung zurückrollen. Ergebnis und Zeit dokumentieren.

**Rollback** — Worker-Zulauf schließen, nur Worker stoppen, Fehlerstand und seit Backup entstandene Buchungen sichern. Bei kompatiblem Schema altes verifiziertes Image per vorab getesteter separater Compose-Definition mit gleichem Projektnamen, explizitem Image-Tag und --no-build --pull never starten. Image-ID prüfen. Bei Inkompatibilität zuvor Sicherung nach [Restore-Runbook](docs/runbooks/RESTORE.md) in neues Volume und passende Konfiguration in separaten Pfad wiederherstellen. Keine widerrufenen Secrets reaktivieren. Ledger und externe Nutzung abgleichen. Schritte 9–11 wiederholen. Git bleibt auf neuem Stand, Abweichung markieren und später per geprüftem Revert-Commit und Fast-forward angleichen. Ohne qualifizierten Vorgänger Worker abgeschaltet lassen.

**Verboten** sind `docker compose down -v`, unkontrolliertes Löschen, Force-Pull, destruktiver Reset, Überschreiben der Konfiguration und Änderungen an CK, OpenClaw, Plex oder JDownloader.

## Betriebsabnahme

| Prüfung | Soll |
| --- | --- |
| Health | Interner Binary-Subcommand ohne curl, alle 30 s, 5 s Timeout, 20 s Anlauf, 3 Fehler. Lokales /live prüft Prozess, /ready zusätzlich Schema, DB-Lesezugriff und offene Annahme. Docker prüft /ready. Keine Inferenz, keine Detailausgabe. Provider-Ausfall als eingeschränkt melden. Unhealthy alarmieren, Neustart nicht voraussetzen. |
| Shutdown | SIGTERM an PID 1, readiness aus, keine neuen Aufträge, bis 20 s abwickeln, dann Abbruch samt Kindprozessen, unklare Kosten sichern, DB schließen. Compose-Frist 30 s. Neustart ohne Doppelversand testen. |
| MCP | TLS, Versionsaushandlung, tools/list und autorisierter Testaufruf pro Client. Ohne Token 401, falscher Scope oder ungültiger Origin 403, kein Provideraufruf. |
| Provider | Lokaler Stub prüft Erfolg, Timeout, leere Quote und Fallback. Pro aktivem Provider zusätzlich genehmigter synthetischer Mini-Aufruf mit Modell- und Verbrauchsabgleich. Ausstehende Tests als offen markieren. |
| Ressourcen | Startversuch 1 CPU, 512 MiB RAM, ein Auftrag. Keine zugesicherte Kapazität. Auf DS423+ vorab Basislast, dann 15 min Leerlauf, 30 min Stub-Last mit 1 und 2 Anfragen, anschließend 24 h Beobachtung. Docker stats und DSM für Peak-RAM, CPU, I/O, freien Speicher, P95-Latenz und Neustarts je Profil erfassen. |

Vorläufige Grenze unter Last unter 80 % des RAM-Limits, keine OOMs, keine ungeplanten Neustarts, keine Störung anderer NAS-Dienste. Bei Engpässen Test beenden, Parallelität reduzieren oder Qoder sperren. Limits erst nach Review ändern. Messprotokoll mit SHA, Lastprofil, Start-/Endzeit und Vergleich zur Basislast hinterlegen.

## Ergänzende Freigabeprüfungen nach Review

- **Ab v0.0.1** — Compose stop_grace_period ausdrücklich 30s, pids_limit festlegen. PID 1 muss Signale weiterleiten und verwaiste Kinder einsammeln. Nach maximal 20 s Drain Adapter-Prozessgruppe abbrechen, binnen 5 s beenden und auf Nachfahren warten. Restzeit für Ledger und DB. Direktes SIGTERM und Compose-Stopp während eines Auftrags prüfen. Keine Zombies, verbliebenen DB-Sperren oder Wiederholung nach Neustart.
- **Migration** — Vorher und nachher integrity_check, versionierte Änderungen in einer Transaktion. Fehler nach erster Änderung injizieren. Rollback und Restore in neues Testvolume mit Schema, Buchungen und Zeilenzahlen prüfen. [Crash-Matrix](ARCHITECTURE.md) vor Freigabe durchlaufen. Prozessabbruch ersetzt keinen Nachweis der Speicherdauerhaftigkeit bei Stromverlust.
- **Qoder-Topologie** — Der Core wird zuerst ohne Qoder qualifiziert; das Standardprofil funktioniert allein. Das optionale Qoder-Profil läuft im isolierten Adaptercontainer: eigene Ressourcenbegrenzung, Kontrollkanal ausschließlich über Unix-Domain-Socket, eigenes Netz, kein veröffentlichter Port, keine Core-Mounts. Die Entscheidung dafür ist gefallen (Abschnitt „Stand v0.0.2“, Topologie); ein erneutes Abwägen eines Sidecars findet nicht statt. Die Containerform, der Kontrollkanal und die Isolation sind offline nachgewiesen (193 von 193 Prüfungen). Offen bleiben der erzwungene Egress gemäß [Sicherheitsprofil](SECURITY.md) auf das freigegebene Ziel und die externen Negativtests auf der NAS; bis zu diesen Nachweisen bleibt die Route deaktiviert. Offene Trennung: beide Container teilen UID und GID 10001.
- **Speicher** — 512 MiB als Startwert für Core allein. Qoder separat mit 512, 768 und 1024 MiB in isolierter Umgebung vergleichen, nur soweit sicher und erforderlich. Stub-Last und freigegebenen echten Minimallauf getrennt ausweisen. OOM nur isoliert mit Stub simulieren, kein Live-Wiederholungsversuch. Vor Produktion 24 h auf der DS423+ mit Nachbarlast vergleichen. Keine automatische Anhebung.
- **Netz** — DSM-, Engine-, Compose-Build und relevante Herstellerkorrekturen erfassen. IPv4 und IPv6 jeweils aus zweitem LAN-Gerät und gesperrtem Netz prüfen. Fehlende IPv6-Bindung dokumentieren. Unerlaubter Direktzugriff muss scheitern. SSE, lange Antworten, Abbruch und Wiederverbindung nach Neustart des isolierten Testproxys prüfen. Keine Störung bestehender Dienste. Bei ungeklärtem Schutz keine Freigabe.
