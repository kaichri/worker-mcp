# Messschritt 2 · Pinning, Testumgebung und kontrollierte Prozessumgebung

**13.12.2026 · Ausgangscommit `a84b9bd` · Messschritt 1 gesichert in `d41bab2`.** Dieser Schritt enthält keine Anmeldung bei Qoder, keinen abrechenbaren Provider-Aufruf, keine Änderung am qualifizierten v0.0.1-Core, keine NAS- oder Netzwerkänderung und keinen Git-Push. Alle Messungen liefen offline (`--network none`) mit einem Platzhalter-Token, der nicht authentifizieren kann.

Grundlage: [Messschritt 1](V0_0_2_STEP1_DISCOVERY.md), [v0.0.2](V0_0_2.md), [Sicherheit](../../SECURITY.md).

## 1 Gepinnte Versionen und Prüfsummen

| Gegenstand | Wert |
| --- | --- |
| Basis-Image | `node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8` (`node:24-bookworm-slim`, Node v24.24.0, linux/amd64) |
| SDK | `@qoder-ai/qoder-agent-sdk` 1.0.62, Registry-Integrität `sha512-S0k1zotvH/6s1MgRk/lxgAxm39/16fVr660/aNszjLoNAw122c3hnoGZ4wIXZiTbUHK+Z+g+2g4ksjsOsl1JMw==` |
| Lockdatei | `poc/v002/package-lock.json`, sha256 `80b5f192bbd936f5614646f1416583fc09f1036b88501873437cb9c61c042ae4`, lockfileVersion 3, 97 Einträge |
| `package.json` | sha256 `80bb2415315de239d320f181b68007620f4a49cac9f105098c917a870c8b34b2` |
| zod | 4.1.12, `sha512-JInaHOamG8pt5+Ey8kGmdcAcg3OL9reK8ltczgHTAwNhMys/6ThXHityHxVV2p3fkw/c+MAvBHFVYHFZDmjMCQ==` |
| CLI | 1.1.111, Tarball sha256 `639dd8a726beef13d1373bc76728db7c94435522f82a651293f420653f0a3777` (identisch mit Hersteller-Sidecar), Binärdatei sha256 `c9c4043b73cf5d36f9afa7d425b1647913564bfc1b6ac035d42ef9f74fb045ef`, installiert als `/opt/qodercli`, Modus 0555 |
| Worker-Runtime | 1.1.111, tgz sha256 `aa2f0c445dcb9de3e1d9ae458f02f41518b821f225c9d7e083dbb02b86666427` (identisch mit Sidecar), Commit `b29921cd81f670f4b63552db0105ed067e778d04`, in der Testumgebung **nicht** installiert |
| Protokoll | Wire-Protokoll 1.5.0, `DEFAULT_RUNTIME_TRANSPORT="worker"` |
| Baseline-Artefakt | `qodercli-linux-x64-baseline.tar.gz` für 1.1.111 existiert nicht (Sidecar HTTP 404); das SDK-Postinstall fällt auf das einheitliche `linux-x64`-Archiv zurück |

Der SDK-Postinstall wird mit `npm ci --ignore-scripts` unterdrückt; die CLI stammt ausschließlich aus dem gepinnten Download und wird im Image zweifach per `sha256sum -c` geprüft (Tarball und Binärdatei). Alle Werte stehen in [qoder-pin.json](../../poc/v002/qoder-pin.json) und werden im Image zur Laufzeit erneut gegen die Datei geprüft.

## 2 Reproduzierbarkeit der Testumgebung

| Prüfung | Ergebnis |
| --- | --- |
| Build | `docker build -f poc/v002/Dockerfile -t worker-poc:qoder-1062-v002 poc/v002` |
| Image-Digest (Build A) | `sha256:ac5b50781617a8d9de78d697ece95010b24c362fb74f09afeedc5e5f239b6798` |
| Image-Digest (Build B, `--no-cache`) | `sha256:17cdfd248fcc0b4ea9576d7ea565ca880663a5fe8640c350037ae343b0166fd9` |
| `/opt`-Baum (beide Builds) | identisch: sha256 `4417a40fe5a0dc390d26096ad977258b6b6129e005659b5cbcb76e1986d975e4` über 3579 Dateien |
| `/opt/qodercli` (beide Builds) | identisch: `c9c4043b73cf5d36f9afa7d425b1647913564bfc1b6ac035d42ef9f74fb045ef` |
| Zeilenenden | `.gitattributes` erzwingt `text eol=lf` für `poc/v002/**`; Lockdatei-Hash bleibt damit byte-stabil |
| Schritt-1-Image | `worker-poc:qoder-1062`, Digest `sha256:77d2c34a681ba3b9d384437cf8c5594c69b7f61f004afcf9c110cea9bb83f010`, unverändert erhalten |

Die Reproduzierbarkeit ist **inhaltlich** belegt, nicht digestgleich: Layer-Metadaten und Zeitstempel unterscheiden sich zwischen den Builds. Die Verfügbarkeit von Registry und Download-Server über die Zeit ist nicht abgesichert; es existiert kein lokaler Spiegel.

Laufbedingungen aller Messungen: `--network none --read-only --tmpfs /tmp:rw,noexec,nosuid --user 10001:10001 --cap-drop ALL --security-opt no-new-privileges`, zusätzlich `--pids-limit`, `--memory` und `--cpus 1`. Gemessen wurde auf linux/amd64 des Windows-Hosts, **nicht** auf der Zielhardware.

## 3 Verifizierte Sicherheitskonfiguration

Alle Werte unten sind offline gemessen; Quelle sind [probe-cli-offline.sh](../../poc/v002/probe-cli-offline.sh) und [probe-sdk-offline.mjs](../../poc/v002/probe-sdk-offline.mjs).

**Automatische Updates.** `general.enableAutoUpdate=false` in [settings.pinned.json](../../poc/v002/settings.pinned.json). `resolveSettings({settingSources:['user']})` liest genau `<config-dir>/settings.json` und meldet `enableAutoUpdate=false` sowie `privacy.usageStatisticsEnabled=false`; mit `settingSources: []` ist die effektive Menge leer. Ein Köder in `~/.qoder/settings.json` mit `enableAutoUpdate: true` wurde nicht übernommen.

**Kontrollierte Prozessumgebung (CLI-Pfad).** Der Wrapper [cli-infer.sh](../../poc/v002/cli-infer.sh) startet mit `env -i` und genau 13 Namen: `PATH, HOME, XDG_CONFIG_HOME, XDG_CACHE_HOME, XDG_STATE_HOME, LANG, QODER_CONFIG_DIR, QODER_WORKING_DIR, QODER_MODEL, QODER_SUBAGENT_MODEL, QODER_PERMISSION_MODE, QODER_PROGRAM_STATUS, QODER_FEATURE_WORKFLOWS_DISABLE` (im Inferenzmodus zusätzlich `QODER_PERSONAL_ACCESS_TOKEN`). Verbotene Namen (`QODER_SESSION_ID`, `QODER_APPEND_SYSTEM_PROMPT`, `QODER_MEMORY*`, Proxy- und Zertifikatsvariablen, `NODE_OPTIONS`, `QODER_CLI_MIRROR`, `QODER_SKIP_CHECKSUM`, `QODER_INSTALL_BUNDLED_CLI` u. a.) waren in keinem Lauf vorhanden.

**Kontrollierte Prozessumgebung (SDK-Pfad).** Der Daemon wird als `qodercli --sdk` gestartet und übernimmt die 13 Namen unverändert (`QODER_MODEL=qfmodel`, `QODER_PERMISSION_MODE=dont_ask`, `QODER_WORKING_DIR`, `QODER_CONFIG_DIR`, `HOME`). Das SDK ergänzt vier eigene Namen: `QODER_AGENT_SDK_DAEMON=1`, `QODER_AGENT_SDK_ENTRYPOINT=sdk-ts`, `QODER_AGENT_SDK_VERSION=1.0.62`, `QODER_SDK_AUTH_PAYLOAD_FILE`. Der Token erscheint weder in `argv` noch in der Umgebung.

**Auth-Payload.** Das SDK legt den Token in `/tmp/qoder-sdk-auth-<zufällig>/payload.json` ab (Modus 600, 70 Byte, enthält den Token) und entfernt die Datei bei `close()`. `/tmp` muss deshalb ein privates tmpfs pro Job sein und darf weder protokolliert noch gemeinsam gemountet werden.

**Diagnosepfade.** Einzige Schreibziele sind `<config-dir>/logs/runs/<run_id>/manifest.json` und `qodercli.log` sowie `.auth/.credential-transaction` (0 Byte). Das Manifest enthält `argv` einschließlich des Prompts (`manifest_argv_contains_prompt=true`), `cwd`, `project_id`, `env_flags` (nur Booleans), `cli_version`, `node_version`, `pid`, `ppid`, `run_id`. Diagnosen sind damit **prompttragend** und müssen flüchtig behandelt werden. Der Platzhalter-Token wurde in Manifest, Log und privaten Verzeichnissen nicht gefunden.

**Keine Sitzungsübernahme.** `--no-session-persistence`; nach fünf Läufen keine `*.jsonl`, kein `state.json`, kein `projects`-Pfad; Arbeitsverzeichnis leer. `--continue`, `--resume`, `--session-id`, `--fork-session`, `--worktree` werden nicht verwendet.

**Keine Übernahme fremder MCP-Konfiguration.** Köder-`.mcp.json` im Projekt und Köder-`settings.json` des Benutzers mit je einem MCP-Server wurden mit `--strict-mcp-config --mcp-config '{"mcpServers":{}}' --setting-sources ""` nicht gestartet (beide Markierungspunkte abwesend). Das ist ein Vorabnachweis; der vollständige Negativbeleg ist Messschritt 4.

**Schreibschutz.** `/opt` und `/opt/qodercli` sind nicht schreibbar, das Root-Dateisystem ist `ro`, schreibbar sind nur `/tmp` und `/dev/shm`. Nach allen Läufen blieben keine Prozesse zurück.

**Arbeitsverzeichnis.** `project_id` und Manifest-`cwd` folgen dem **Startverzeichnis des Prozesses**, nicht `--cwd`; `--cwd` hat Vorrang vor `QODER_WORKING_DIR`. Der Wrapper wechselt deshalb vor `exec` in das leere Arbeitsverzeichnis (Ergebnis: `manifest_cwd=/tmp/qoder-work`, `project_id=-tmp-qoder-work`).

**Unbekannte Schlüssel.** Ein unbekannter Einstellungsschlüssel führt offline zu keinem Fehler, sondern zum normalen Authentifizierungsabbruch. Unbekannte oder ignorierte Pflichtoptionen müssen daher vom Adapter als Sperre des Pfads behandelt werden, nicht als Erfolg.

## 4 Offiziell unterstützte Schnittstellen

Verwendet: dokumentierte CLI-Flags (`--print`, `--output-format json`, `--model`, `--reasoning-effort`, `--max-turns`, `--max-output-tokens`, `--max-model-request-retries`, `--permission-mode`, `--tools`, `--disallowed-tools`, `--strict-mcp-config`, `--mcp-config`, `--settings`, `--setting-sources`, `--no-session-persistence`, `--cwd`, `--config-dir`, `--debug`, `--version`, `--list-models`) sowie dokumentierte SDK-Funktionen (`resolveSettings`, `query`, `startup`, `accessToken`, `close` und die Query-Methoden `initializationResult`, `accountInfo`, `getAvailableModels`, `getUsageInfo`, `getContextUsage`, `supportedCommands`, `mcpServerStatus`).

Nicht verwendet, weil undokumentiert oder nur im Typbestand: `startDaemon`, `shutdownDaemon`, `transport`, `spawnQoderCLIProcess`, `closeGraceMs`, `applyFlagSettings`, `daemon`, `onCloseDiagnostic`; ebenfalls nicht verwendet wird das undokumentierte Feld `total_cost_usd`.

## 5 Antworten auf die vier offenen Fragen

**5.1 Discovery und Usage ohne `startDaemon`/`shutdownDaemon`.** Die Methoden sind am Query-Objekt vorhanden und ohne Lifecycle-Aufrufe aufrufbar. Offline liefern `getAvailableModels()` ein leeres Array, `getUsageInfo()` `null`, `mcpServerStatus()` ein leeres Array; `initializationResult`, `accountInfo` und `supportedCommands` scheitern am DNS, `getContextUsage` meldet „Not logged in“. Sie sind also nur mit authentifizierter Netzwerkverbindung nutzbar. Der Query selbst läuft über einen **prozessweiten Daemon**, den dokumentierte Methoden nicht beenden können (siehe 5.2). Ergebnis: ohne undokumentierte Lifecycle-Methoden ist der SDK-Pfad für einen pro Job isolierten Worker nicht sauber betreibbar.

**5.2 Kontrolle und Beendigung des CLI-Prozesses.** CLI-Pfad: ein Prozess pro Auftrag, direkter `exec`, Exit-Code beobachtbar, in fünf Läufen keine Reste. SDK-Pfad: `close()` kehrt erfolgreich zurück, der Daemon (pid 19) lebt weiter, und Node beendet sich nicht (Exit 124 unter `timeout`). SIGTERM beendet ihn, aber nicht innerhalb von 3 s (nach 3 s noch vorhanden, nach 10 s beendet); SIGKILL wirkt sofort. Nach dem Tod des Daemons beendet sich Node mit Code 0, es bleiben keine Prozesse. Ein zweiter Query im selben Node-Prozess verwendet denselben Daemon (pid 19, 62 ms statt 647 ms).

**5.3 Prozess-Overhead.** Das gehärtete Flag-Set kostet nichts Messbares: Median der Variante „alle Flags“ 279 ms gegenüber 275 ms für die Minimalvariante (Mediane aller Einzelvarianten 269–285 ms). Der Startup-Trace des CLI summiert 73 ms über 14 Schritte. Der Wrapper-Overhead von rund 340 ms pro Lauf ist die SHA-256-Prüfung der 212 MB großen Binärdatei (Median 343 ms aus 345/338/349/343/335 ms). Empfehlung: Pin-Prüfung einmal beim Container- oder Adapterstart, nicht pro Auftrag. Der Daemon-Wiederverbrauch ist mit 62 ms zwar schneller, aber nicht pro Job isoliert und offline nicht initialisierbar (`startup()` scheiterte nach 63 ms am DNS). `--list-models` benötigt Authentifizierung und brach offline nach 7456 ms ab.

**5.4 Vereinbarkeit mit den Nutzungsbedingungen.** Aus Messschritt 1 gelten die Einschränkungen 3.2.6–3.2.13 (keine Umgehung, keine Modifikation, kein Auslesen oder Destillieren von Ausgaben durch Skripte, Agenten oder Werkzeuge, keine Gebührenvermeidung), 4.2 (nicht übertragbare Lizenz, Nutzung nur nach diesen Bedingungen), 5.1 und 8.3 (keine Geheimhaltungspflicht, Weitergabe an Drittanbieter-Modelle), Zusatz-Credits „for personal use only“, das Fehlen einer Klausel 2.3 sowie die Empfehlung eines Service-Accounts für produktive Automatisierung. Die vorgesehene Nutzung — ein dauerhaft laufender persönlicher Dienst, der dokumentierte CLI-Ausgaben für die eigene Buchführung parst und mit einem PAT automatisiert läuft — lässt sich daraus nicht eindeutig ableiten. Eine Umgehung wurde nicht versucht. Die konkreten Herstellerfragen stehen in Abschnitt 8.

## 6 Modellerkennung

Vorgesehene Kette, damit eine stille Substitution nie als Erfolg mit dem angeforderten Modell gebucht wird:

1. Katalog-Vorprüfung über `--list-models` beziehungsweise `getAvailableModels()` mit `isEnabled`, `isFree`, `priceFactor`, `serverModel`.
2. Anfrage mit `--model` **und** `QODER_MODEL`, ohne `resolveModel`, ohne `fallbackModel`, ohne Tier-Aliase, wenn Identität gefordert ist.
3. Nachprüfung: Schlüssel von `modelUsage` genau gleich dem angeforderten Modell, `init.model`, `model_queue_status.model_key`, Kontingentprüfung über `isQuotaExceeded`.
4. Abweichung ist eine harte Fehlerklasse, keine Buchung; `credits_history_incomplete` gilt als unbekannt, nicht als 0.

Offline ist diese Kette **nicht** verifizierbar, weil kein Initialisierungs- und kein Ergebnisnachricht auftritt. Sie ist Gegenstand von Messschritt 3.

## 7 Credits und USD

Credits und USD bleiben getrennte Einheiten. Es findet keine Umrechnung von Qoder-Credits in USD statt. Das undokumentierte Feld `total_cost_usd` wird nicht verwendet. Die Ledger-Semantik aus v0.0.1 (USD in ganzzahligen Nano-USD, getrennte Maxima, `credits_history_incomplete` als unbekannt) bleibt unverändert.

## 8 Vertragliche Prüfung: konkrete Herstellerklärung

Vor einem produktiven Einsatz sind folgende Punkte schriftlich beim Hersteller zu klären:

1. Ist der automatisierte Einsatz eines PAT durch einen selbst betriebenen persönlichen Dienst auf einem NAS, der ausschließlich den eigenen MCP-Clients des Kontoinhabers dient, von der vorgesehenen Nutzung der CLI und des SDK gedeckt (4.2, 3.2.6–3.2.13)? Ist dafür ein Service-Account vorgesehen oder erforderlich?
2. Sind Zusatz-Credits „for personal use only“ mit einem dauerhaft laufenden Dienst vereinbar, der nur dem Kontoinhaber dient?
3. Ist das Parsen der dokumentierten Ausgabe von `--output-format json` für die eigene Buchführung mit 3.2.x vereinbar, insbesondere mit dem Verbot des Auslesens oder Destillierens von Ausgaben durch Skripte oder Werkzeuge?
4. Welcher Authentifizierungsweg ist für Headless-Container vorgesehen, und ist die Übergabe per Umgebungsvariable und die Ablage der Auth-Payload unter `/tmp` Teil des unterstützten Pfads?
5. Gibt es eine dokumentierte Möglichkeit, den SDK-Daemon zu beenden oder einen Nicht-Daemon-Query zu verwenden, sowie einen dokumentierten Berechtigungsmodus, der `dont_ask` entspricht?
6. Gibt es ein offizielles Artefakt für linux-x64 ohne AVX2 (Intel J4125 der DS423+) für 1.1.111 oder eine offiziell unterstützte Betriebsweise auf dieser Hardware?
7. Welche Raten- und Kontingentgrenzen gelten für automatisierte Läufe, und ist dafür ein anderer Tarif vorgesehen?

## 9 Verbleibende Blocker

**Technisch**

- **T-1** Der SDK-Query-Pfad lehnt `dontAsk` ab und lässt sich mit dokumentierten Methoden nicht beenden. Er ist für die geforderte Isolation pro Auftrag nicht geeignet; der CLI-Pfad ist der bevorzugte Inferenzpfad.
- **T-2** Für 1.1.111 existiert kein Baseline-Artefakt ohne AVX2. Die Zielhardware DS423+ (Intel J4125) ist ungeprüft; gemessen wurde nur auf linux/amd64 mit AVX2.
- **T-3** Modellidentität, Nutzungs- und Credit-Felder sind offline nicht verifizierbar.
- **T-4** Diagnosen enthalten den Prompt; eine Aufbewahrungs- und Löschregel ist festzulegen.
- **T-5** `/tmp` muss ein privates tmpfs pro Job sein, weil dort während des Laufs die Auth-Payload liegt.
- **T-6** Die Reproduzierbarkeit ist inhaltlich, nicht digestgleich; es gibt keinen lokalen Spiegel für Registry und Download.
- **T-7** Unbekannte Einstellungsschlüssel werden still ignoriert und müssen vom Adapter als Sperre behandelt werden.
- **T-8** Der vollständige Negativbeleg gegen Köder-Konfigurationen steht aus (Messschritt 4).

**Vertraglich**

- **C-1** Die Fragen 1 bis 3 aus Abschnitt 8 sind offen; ohne Antwort ist die Zulässigkeit des automatisierten PAT-Betriebs und der Ausgabeverarbeitung nicht eindeutig festgestellt.
- **C-2** Die Fragen 4 bis 7 betreffen unterstützte Authentifizierung, Daemon-Lebenszyklus, Zielhardware und Kontingentgrenzen.

## 10 Konkreter nächster Messschritt

Messschritt 3: **genau ein authentifizierter, eng begrenzter Lauf über den gepinnten CLI-Pfad.**

- Manuelle Authentifizierung durch den Betreiber; der Token bleibt außerhalb von Git, Protokollen und Berichten.
- Ein Auftrag, ein Versuch, kein Retry, kein Fallback, kleine Ausgabegrenze (`--max-output-tokens` im niedrigen Bereich), keine Kontingenterschöpfung.
- Zu prüfen: Exit-Code, Schema des JSON-Ergebnisses, Modellidentität (`modelUsage`-Schlüssel, `init.model`), Nutzungs- und Credit-Felder getrennt von USD, keine Sitzungsreste, keine Restprozesse, Token taucht in Manifest, Log und privaten Verzeichnissen nicht auf, Laufzeit mit echter Netzwerkverbindung.
- Bei abweichender Modellidentität: harte Fehlerklasse, keine Buchung.

Der Schritt erfordert eine ausdrückliche Freigabe und die manuelle Bereitstellung des Zugangs.

## 11 Notwendige manuelle Authentifizierung

In Messschritt 2 wurde nichts angemeldet. Der Platzhalter-Token kann nicht authentifizieren, und der Container hatte kein Netz. Für Messschritt 3 muss der Betreiber den Zugang manuell bereitstellen; welcher Weg für Headless-Container unterstützt ist, ist Gegenstand von Frage 4 in Abschnitt 8.

## 12 Empfehlung

**CONDITIONAL GO für Messschritt 3, beschränkt auf den CLI-Pfad**, unter folgenden Auflagen:

1. Ausschließlich der gepinnte CLI-Pfad; der SDK-Query-Pfad bleibt gesperrt, bis eine dokumentierte Beendigung und ein dokumentierter restriktiver Berechtigungsmodus vorliegen.
2. Pin-Prüfung einmal beim Container- oder Adapterstart statt pro Auftrag.
3. `/tmp` als privates tmpfs pro Job; Diagnosen als prompttragend und flüchtig behandeln.
4. Zugang manuell durch den Betreiber, ein Lauf, ein Versuch, kleine Tokengrenze.
5. Abweichende Modellidentität ist ein harter Fehler und wird nicht gebucht.
6. Vor jedem produktiven oder NAS-Einsatz sind die Herstellerfragen aus Abschnitt 8 beantwortet und die Zielhardware geprüft.

**NO-GO** für den SDK-Daemon-Pfad, für jede NAS- oder Netzwerkänderung und für jeden produktiven Einsatz. Keine Aussage wird zu Messschritt 4, zur Zielhardware und zu authentifizierten Läufen getroffen; diese Punkte sind ungeprüft.
