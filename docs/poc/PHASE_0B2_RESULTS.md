# 0B.2 · Echte Qoder-Runtime offline und Vorbereitung 0B.3

Stand 12.12.2026. Ausgangscommit e8ebd0b. **Keine authentifizierte Providerabfrage, keine Live-Inferenz, keine NAS-Arbeit.** Die bisherigen Live-Befehle aus 0B.1 sind durch die untenstehenden ersetzt.

## Ergebnis

| Pfad | Urteil | Grund |
| --- | --- | --- |
| Qoder Linux AMD64, Prozessstart | GO für den getesteten Offline-Betrieb | Verifizierte CLI, SDK-Handshake, leere Sitzungsliste und erneuter Start funktionieren. |
| Qoder SDK-Query mit bisherigem Profil | NO-GO | SDK 1.0.62 verweigert dontAsk bei Daemon-Queries. Kein automatischer Wechsel auf schwächere Rechte. |
| Qoder Einzelversuch über CLI | CONDITIONAL GO ausschließlich nach ausdrücklicher Risikoannahme und Prüfung des Zugangs | Ein fester Auftrag vorbereitet. Keine belastbare 20-Credit-Garantie. |
| OpenRouter über Azure | CONDITIONAL GO nach separater Freigabe und Schlüsselprüfung | Konkreter günstiger ZDR-Endpunkt im öffentlichen Katalog, kein Qoder erforderlich. |
| Unbeaufsichtigte Produktion | NO-GO | Erzwungener Shutdown, fehlende Live-Nachweise und offene Zielhardware- und Sicherheitsprüfung. |

## Installierte Artefakte

Lokale Images für Docker Desktop, kein Host-SDK. [Qoder.Dockerfile](../../poc/Qoder.Dockerfile) erhält nur seine eigene Definition über stdin. Öffentliche Downloads im Build. npm mit deaktivierten Installationsskripten und expliziter nativer CLI. Der SDK-Modus process benötigt die separate Worker-Thread-Runtime nicht. Der Test verwendet die echte CLI, keinen Stub.

| Gegenstand | Beleg |
| --- | --- |
| Node 24.24.0, Bookworm Slim | Basis-Digest im Dockerfile, Linux x64 |
| @qoder-ai/qoder-agent-sdk 1.0.62 | npm-Integrität und Abgleich mit dem in [0B.1](PHASE_0B1_RESULTS.md) gesicherten SHA-512. zod 4.1.12. |
| Native CLI 1.1.111 | Archiv gegen [SHA-256](https://download.qoder.com/qodercli/releases/1.1.111/qodercli-linux-x64.tar.gz.sha256) geprüft, --version nativ und emuliert erfolgreich. |
| Installierte CLI SHA-256 | c9c4043b73cf5d36f9afa7d425b1647913564bfc1b6ac035d42ef9f74fb045ef |
| Im Testimage erzeugtes package-lock.json SHA-256 | 80b5f192bbd936f5614646f1416583fc09f1036b88501873437cb9c61c042ae4 |
| Testimage worker-poc:qoder-1062, lokal geprüfte Docker-Image-ID | sha256:77d2c34a681ba3b9d384437cf8c5594c69b7f61f004afcf9c110cea9bb83f010 |

Keine Herausgebersignatur geprüft. Die transitive Auflösung erfolgt beim Testbuild. Ein späterer Neubau kann abweichen. Vor einem Live-Versuch dieselbe Image-ID bestätigen oder neu qualifizieren. Keine produktive Buildfreigabe.

## Messungen

[Messskript](../../poc/runtime.mjs) mit UID/GID 10001, Capabilities leer, no-new-privileges, Init-Prozess, Rootfs read-only, tmpfs 32 MiB ohne Ausführungsrecht, 64 PIDs, 1 CPU, 512 MiB. Nur Loopback, keine Host-Volumes. Frisches leeres /tmp geprüft. Keine persönliche Anmeldung, keine Übernahme bestehender Benutzerverzeichnisse.

| Messreihe | SDK-Import ab Node-Start | startDaemon bis ready | cgroup aktiv | Peak je Container | shutdownDaemon bis Prozessende |
| --- | ---: | ---: | ---: | ---: | ---: |
| Nativ A, zwei Starts | 147 ms | 464 / 382 ms | 167,6 / 173,3 MiB | 179,2 MiB | 4019 / 4017 ms |
| Nativ B, mit Exit-Signalbeobachtung | 208 ms | 386 / 348 ms | 254,7 / 251,6 MiB | 268,5 MiB | 4022 / 4019 ms |
| Nativ C, 6 s Leerlauf | 179 ms | 397 ms | 172,2 MiB | 182,3 MiB | 4017 ms |
| QEMU nur für CLI | 240 ms | 10.018 ms | 510,7 MiB | 512 MiB | 4082 ms |

Zeit ohne Docker-Start und ohne Inferenz. cgroup memory.current nach rund 350 ms bzw. 6 s, memory.peak einschließlich Dateicache. Keine Addition der RSS-Werte. Fünf native Starts mit Median 386 ms. 512 MiB genügten im nativen Leerlauf. Keine Hochrechnung für Inferenz, Dauerlast oder freie NAS-Ressourcen.

**Lifecycle** — Zwei aufeinanderfolgende Start-/Stoppzyklen im gleichen Node-Prozess ergaben verschiedene CLI-PIDs (15 und 29), jeweils ready, listSessions() leer und nach shutdownDaemon keine direkten Kinder. Keine wiederaufgenommene Sitzung. Das SDK meldete stopped. Die instrumentierten Läufe B, C und QEMU endeten jedoch alle mit SIGKILL. Im SDK-Code folgt nach einer Wartephase SIGTERM, dann bei weiter ausbleibendem Exit SIGKILL. Auch nach sechs Sekunden Leerlauf kein sauberer Exit. Der Abschaltpfad ist zeitlich begrenzt, Graceful Shutdown bleibt offen.

**Flüchtiger Zustand** — Auch ohne Prompt entstanden im tmpfs CLI- und Daemon-Logs, Maschinenkennung, Plugin- und Hook-Dateien. Dateinamen beobachtet, keine Zugangsdaten gelesen. Dies belegt weder ausgeführte Hooks noch vollständige Toolfreiheit. Kein persistentes Volume. Vor Produktion tatsächliche Log-Inhalte mit synthetischen Markern prüfen und Core-Zugriff ausschließen.

## CPU-Frage

Der native Docker-Host meldete AVX2. Das Baseline-Archiv qodercli-linux-x64-baseline.tar.gz lieferte HTTP 404. Die universelle x64-CLI aus dem geprüften Archiv startete zusätzlich unter QEMU 7.2.22 mit CPU-Modell Nehalem ohne AVX/AVX2, einschließlich echtem Daemon-Handshake und Sitzungsliste. [Legacy.Dockerfile](../../poc/Legacy.Dockerfile) dient nur diesem Test.

**Kein J4125-Nachweis.** Node lief nativ, nur die CLI emuliert. Linux /proc/cpuinfo meldete weiterhin die Host-Flags. Nehalem bildet den [J4125](https://www.intel.com/content/www/us/en/products/sku/197305/intel-celeron-processor-j4125-4m-cache-up-to-2-70-ghz/specifications.html) nicht vollständig ab. Nicht ausgeführte Inferenz- oder Bibliothekspfade können weitere Instruktionen benötigen. Weder QEMU-Zeit noch QEMU-RAM als Synology-Bedarf verwenden. Ein separat freigegebener Test auf echter Zielhardware bleibt nötig. Kein Windows-Dienst für den späteren Betrieb vorgesehen.

## Kostenlose Reproduktion in PowerShell 7

```powershell
Get-Content -Raw -Encoding UTF8 poc/Qoder.Dockerfile | docker build --platform linux/amd64 --progress plain --tag worker-poc:qoder-1062 -
Get-Content -Raw -Encoding UTF8 poc/Legacy.Dockerfile | docker build --platform linux/amd64 --progress plain --tag worker-poc:noavx -
$offline = @('--pull=never','--rm','--init','-i','--platform','linux/amd64','--network','none','--read-only','--tmpfs','/tmp:rw,noexec,nosuid,size=32m','--user','10001:10001','--cap-drop','ALL','--security-opt','no-new-privileges','--pids-limit','64','--memory','512m','--cpus','1')
Get-Content -Raw poc/runtime.mjs | docker run @offline worker-poc:qoder-1062
Get-Content -Raw poc/runtime.mjs | docker run @offline worker-poc:noavx node --input-type=module - legacy
Get-Content -Raw poc/probe.mjs | docker run @offline worker-poc:qoder-1062 node --input-type=module - offline-init
Get-Content -Raw poc/qoder-once.mjs | docker run @offline worker-poc:qoder-1062 node --input-type=module - offline
node poc/probe.mjs selftest
```

offline-init reproduziert absichtlich den Fehler zu dontAsk (Exit 2). Die CLI-Probe erwartet AUTH_REQUIRED. Die übrigen Skripte wurden auch über den unten verwendeten Node-Aufruf mit -e in netzlosen Containern getestet. Phase 0B.1 bleibt im lokalen Commit gesichert.

## Qoder · kleinster Test zur Entscheidung

**Praktischer Befund** — Der echte SDK-Query-Pfad akzeptiert das geplante dontAsk nicht. Eine reine Offline-Diagnose mit default brauchte Authentifizierung. Mit ungültigem synthetischem Platzhalter endete sie an der erwarteten Netzsperre. Keine Freigabe dieses Modus. Die direkte CLI akzeptierte den vorbereiteten Aufruf bis zur Meldung der fehlenden Anmeldung. --list-models allein meldete fehlende Anmeldung und wurde nach 6 s beendet.

[Einzelprobe](../../poc/qoder-once.mjs) verwendet den SDK-Daemon ohne Query nur für getModels mit fetchStrategy live, getUsageInfo und listSessions. Katalog und tatsächliche Nutzung können vom persönlichen Konto abhängen. Die Inferenz erfolgt in genau einem separaten CLI-Prozess. Die Argumente setzen eine feste ID, dont_ask, leere Tools, leere Einstellungsquellen, strikte leere MCP-Konfiguration, keine Fortsetzung oder Sitzungspersistenz, null Modell-Retries, eine Runde und 32 Output-Tokens. Kein automatischer Modellwechsel vorgesehen. [CLI-Referenz](https://docs.qoder.com/cli/cli-reference). Der Login-Fehler belegt nur den erreichten Prüfpunkt. Die CLI kann weitere interne Anfragen auslösen. IDs, vollständige Umsetzung der Flags und das JSON-Format sind noch nicht im angemeldeten Zustand bestätigt.

**Vorgeschlagene ausdrückliche Ausnahme nur für diesen Versuch** — Frischer Wegwerfcontainer ohne fremde Daten oder Mounts, ausschließlich synthetische Addition. Der eigene PAT ist im CLI-Kindprozess verfügbar. Für die Dauer des Versuchs werden im Container SDK und CLI unter gemeinsamer UID betrieben. Keine Garantie gegen unbemerkte Hilfsaufrufe, integrierte Plugins oder nachträgliche Abrechnung. Die Prüfung hinterher kann eine bereits erfolgte Aktion nicht zurücknehmen. Kein Zugriff auf produktives LAN zulässig. Ohne isolierten Internetzugang oder ohne Akzeptanz dieser Restunsicherheit bleibt der Versuch gesperrt. Die Produktionsvorgaben bleiben unverändert.

**Budget** — 2 Credits für Start und Discovery sowie 6 für den Einzelauftrag sind Planwerte ohne gemessenen Erwartungswert. Vorgeschlagen insgesamt höchstens 20 vorhandene Lite-Credits und keine Zusatzkosten. Die CLI erzwingt keinen belegten absoluten Credit-Deckel. Bei beispielsweise 100 nutzbaren Credits können bei fehlender wirksamer Sperre bis zu 80 Credits über dem gewünschten Rahmen exponiert sein. Ohne deaktivierte Nachzahlung oder automatische Aufladung wäre auch 0 USD nicht abgesichert. Ist die 20er-Grenze zwingend, kein authentifizierter Test. Keine zweite Inferenz bei Fehlern.

**Manuell vor Freigabe** — Persönliche Nutzung anhand [Bedingungen](https://qoder.com/product-service) und [PAT-Regeln](https://docs.qoder.com/cli/sdk/authentication) bestätigen, Datenfreigabe und Opt-out prüfen. Alle Zukäufe, Pay-as-you-go und Aufladung ausschließen. Keine konkurrierende Nutzung, kein Reset im Zeitfenster. Frischen, separat widerrufbaren PAT nur lokal bereitstellen. Unabhängigen Plan-/Add-on-Stand vor und nach jedem Prozess unter Settings → Usage festhalten. Keine Secrets in Chat, Repo oder Befehlsargumenten. Die Probe sperrt bei fehlender eindeutiger Credit-Einheit, unklarem Status, Add-on-Guthaben oder fehlender bestätigter ID.

## Befehle nach separater Freigabe

PowerShell 7 aus dem Projektverzeichnis. Für den beaufsichtigten Versuch auf einem von produktiven Netzen getrennten Testsystem. Das jeweilige Docker-Netz muss bereits separat geprüft und auf die erforderlichen Anbieterziele beschränkt sein. Die Namen unten sind Platzhalter. Kein automatischer Netzaufbau. Kein Rückfall auf die Standard-Bridge. Die maskierte Eingabe gelangt über stdin zum Prozess. Keine Transkription oder Terminalaufzeichnung verwenden.

```powershell
$limits = @('--pull=never','--rm','--init','-i','--platform','linux/amd64','--read-only','--tmpfs','/tmp:rw,noexec,nosuid,size=32m','--user','10001:10001','--cap-drop','ALL','--security-opt','no-new-privileges','--pids-limit','64','--memory','512m','--cpus','1','--log-driver','none')
$q = Get-Content -Raw -Encoding UTF8 poc/qoder-once.mjs
$qi = 'sha256:77d2c34a681ba3b9d384437cf8c5594c69b7f61f004afcf9c110cea9bb83f010'
Read-Host 'Test-PAT' -MaskInput | docker run @limits --network qoder-test-egress $qi node --input-type=module -e $q - catalog --approved-once-residual-risk
```

Nach dem Katalog stoppen und Konto abgleichen. Nur wenn MiMo V2.6 Pro eindeutig verfügbar und wirtschaftlich geeignet ist, seine exakte freigegebene ID aus dem Katalog einsetzen. Sonst neue Entscheidung. Keine Alias- oder Auto-Auswahl. Erst nach Freigabe der Einzelinferenz einmal ausführen.

```powershell
$model = Read-Host 'Exakte freigegebene MiMo-ID'
Read-Host 'Test-PAT' -MaskInput | docker run @limits --network qoder-test-egress $qi node --input-type=module -e $q - once --approved-once-residual-risk $model
```

CLI-Frist 15 s, Prozesswächter 45 s. Erfolg verlangt exakt ein JSON-Objekt mit sum gleich 5, erwartete Modell-ID, eine Runde, keine Websuche, höchstens 32 Output-Tokens und eindeutige Plan-Abbuchung passend zu den gemeldeten Credits. Tatsächliche Anzahl der Modellanfragen, Toolfreiheit, fehlende Sessionreste und Nutzung vor/nach unabhängig abgleichen. Ist das nicht möglich, gilt das Ergebnis als unvollständig. Selbst bei Fehler oder verzögerter Buchung keine Wiederholung. PAT widerrufen.

## OpenRouter · unabhängiger Einzelversuch

Der [öffentliche Endpunktkatalog](https://openrouter.ai/api/v1/models/openai/gpt-4.1-nano/endpoints) und die [ZDR-Liste](https://openrouter.ai/api/v1/endpoints/zdr) enthielten am Prüftag openai/gpt-4.1-nano über Azure (Slug azure). Unterstützt wird max_completion_tokens. Die aktualisierte [Probe](../../poc/probe.mjs) verwendet dieses Feld. Kein Qoder, keine CK-Konfiguration und keine Management-Berechtigung.

Preisbeobachtung je Million Tokens 0,10 USD Input und 0,40 USD Output. Bei 100 Input- und 32 Output-Tokens rechnerisch 0,0000228 USD, bei 4096 und 32 rund 0,0004224 USD. Kein garantierter Endpreis. Modell und Anbieter vor dem Versuch nochmals bestätigen. Preisfilter im Skript 1 bzw. 2 USD je Million, Requestpauschale 0. [Routing](https://openrouter.ai/docs/guides/routing/provider-selection) nur Azure, allow_fallbacks=false, require_parameters=true, data_collection=deny, zdr=true. Ein POST ohne clientseitigen Retry, keine Ausweichroute, 15 s je HTTP-Aufruf. Backend-interne Abrechnung lässt sich erst nachher bestätigen.

**Manuell** — Auf [OpenRouter](https://openrouter.ai/settings/keys) unbenutzten Inferenzschlüssel mit 0,08 USD Limit ohne Reset und kurzer Ablaufzeit einrichten. Keine Nachladung, BYOK oder Managementrechte. Wenn nicht einstellbar, stoppen. Nur ein Auftrag innerhalb des vorgeschlagenen 0,25-USD-Gesamtrahmens. Bei fehlender belastbarer Kostengrenze keine Freigabe. Die Probe verlangt vollen Restbetrag und eindeutige Zusatzlimits. Frisches Node-Image ohne Qoder verwenden. Nur die oben definierte Variable $limits wird benötigt.

```powershell
$r = Get-Content -Raw -Encoding UTF8 poc/probe.mjs
$node = 'node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8'
Read-Host 'OpenRouter-Testschlüssel' -MaskInput | docker run @limits --network openrouter-test-egress $node node --input-type=module -e $r - router --approved-isolated-budget-verified openai/gpt-4.1-nano azure Azure
```

Abnahme nur bei bestätigtem Modell, Azure, korrekter Addition, höchstens 32 Ausgabetokens, usage.cost und stimmigem Key-Delta. Bei 401/402/403/429, Timeout, Preis- oder Nutzungsabweichung abbrechen, im Konto klären und keinen zweiten POST senden. Nach Versuch Schlüssel widerrufen. Kein automatischer Wechsel zu Qoder.

**STOP.** Die beiden lokalen Testimages bleiben für die Reproduktion erhalten. Keine laufenden Testdienste, keine Live-Freigabe, keine Synology-Installation.
