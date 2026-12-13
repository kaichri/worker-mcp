# Messschritt 3 · Qualifikation des gehärteten Qoder-CLI-Inferenzpfads

**13.12.2026 · Ausgangscommit `82377c4` · genau ein beaufsichtigter Inferenzauftrag.** Dieser Schritt enthält einen Katalog-Vorlauf und genau einen abrechenbaren Aufruf, keine Wiederholung, keinen Fallback, keine Änderung am qualifizierten v0.0.1-Core, keine NAS- oder Netzwerkänderung, keinen Git-Push und keine Adapterimplementierung. Zugangsdaten wurden ausschließlich per stdin an den Container übergeben und erscheinen weder in argv noch in Protokollen, Berichten oder Git.

Grundlage: [Messschritt 1](V0_0_2_STEP1_DISCOVERY.md), [Messschritt 2](V0_0_2_STEP2_PINNING.md), [v0.0.2](../V0_0_2.md), [Sicherheit](../../SECURITY.md). Bereinigte Messdaten: [V0_0_2_STEP3_RESULTS.json](V0_0_2_STEP3_RESULTS.json).

## 1 Ergebnis in einem Satz

Der gepinnte, gehärtete CLI-Pfad liefert in einem beaufsichtigten Lauf ein korrektes, einzeiliges Ergebnis bei exakt einer Runde ohne Werkzeugaufruf und ohne Berechtigungsverweigerung; die Modellidentität ist über `init.model` und den einzigen `modelUsage`-Schlüssel belegt, der Credit-Verbrauch ist mit `0,02496357142857143` Credits gemeldet — aber der Lauf hat **Sitzungssegmente, ein gebündeltes Hooks-Plugin, 194 Skill-Ressourcen und vier Werkzeuge im Initialisierungsnachweis** erzeugt, sodass die Zusagen „keine Sitzungspersistenz“, „keine agentischen Werkzeuge“ und „keine Hooks“ aus Messschritt 2 für authentifizierte Läufe **nicht** gelten.

## 2 Testumgebung und Image-Identität

| Gegenstand | Wert |
| --- | --- |
| Image | `worker-poc:qoder-1062-v002`, ID `sha256:4a8178da8cd61dde53ac5587e6eefc128f5dfaf6163b13684d848e3055b13ca6` |
| `/opt`-Baum des verwendeten Images | sha256 `63150865742e989868c189abc8702b8df4860122b7cad953c6fa77a269a69077` über 3579 Dateien (nach dem Lauf erneut geprüft) |
| Abweichung zum Schritt-2-Baum `4417a40f…` | ausschließlich `/opt/v002/cli-infer.sh` (additiv: `--thinking`, `--output-format`) |
| `/opt/v002/cli-infer.sh` im Image | `7f3a4383cdc899a702d62f6f49cdefd3df3197b871b33566049c8ac185789818`, identisch mit dem Arbeitsbaum |
| `/opt/qodercli` | `c9c4043b73cf5d36f9afa7d425b1647913564bfc1b6ac035d42ef9f74fb045ef`, im Lauf erneut gegen [qoder-pin.json](../../poc/v002/qoder-pin.json) geprüft (`pinOk=true`) |
| Harnesses | `step3-catalog.mjs` `fc55c344…`, `step3-infer.mjs` `72fdd1fc…` |
| Grenzen | `--pull=never --rm --init --platform linux/amd64 --read-only --tmpfs /tmp:rw,noexec,nosuid,size=128m --user 10001:10001 --cap-drop ALL --security-opt no-new-privileges --pids-limit 128 --memory 1024m --cpus 1 --log-driver none` |
| Netz | zwei Einweg-Netze aus [live.py](../../poc/live.py), Vorprüfung bestanden: keine Default-Route, externes DNS gesperrt, TLS nur zu den freigegebenen Hosts |
| Freigegebene Hosts | `api.qoder.sh`, `api.qoder.com`, `api1.qoder.sh`, `api2.qoder.sh`, `center.qoder.sh` |
| Benutzer / Plattform | uid 10001, linux/x64 |
| Schritt-2-Images | Build B `worker-poc:qoder-1062-v002-rebuild` (`17cdfd24…`) ist vorhanden; Build A (`ac5b5078…`) ist nicht mehr auffindbar, der Tag `v002` zeigt seit diesem Schritt auf den oben genannten Rebuild |

Der Wrapper wurde für diesen Schritt additiv erweitert (`--thinking`, `--output-format`); die Voreinstellungen sind unverändert. Die Image-Identität ist damit inhaltlich belegt, nicht digestgleich zu Schritt 2.

## 3 Katalog-Gate

Der Katalog-Vorlauf ist ein authentifizierter, nicht abrechenbarer Aufruf ohne Prompt und ohne Inferenz. Er wurde vor dem Inferenzaufruf im selben Durchlauf ausgeführt; das Gate schließt bei Nichterfüllung und sendet dann nichts.

| Merkmal | Wert |
| --- | --- |
| Aufrufe | `--list-models` als Text und mit `-o json` |
| Ergebnis | beide Exit 0 nach 8512 ms und 8497 ms, je 201 Byte stdout, 0 Byte stderr, keine Anmeldeaufforderung |
| Ausgabe | 17 Zeilen: `MODEL, Auto, Efficient, Qwen4-Max, Qwen3.8-Max, Qwen3.8-Flash, MiniMax-M4, Step-5, Kimi-K3.1-Pro, Kimi-K2.8-Preview, GLM-5.4, GLM-5.3, GLM-5.3-Flash, DeepSeek-V4-Pro, DeepSeek-Flash, MiniMax-M3.1-Flash, MiMo-V2.6-Pro` |
| `-o json` | liefert **denselben Text**, kein JSON (`jsonParsed=false`) |
| Gate | offen, `selected=qfmodel`, getroffen über den Anzeigenamen `Qwen3.8-Flash`; die Modell-ID erscheint im Text nicht |
| Multiplikator | nicht ermittelbar (`factor=null`, `factorSource=unavailable`); die dokumentierte Textausgabe enthält weder IDs noch Credit-Faktoren |
| Kontakte | `api.qoder.sh`, `api1.qoder.sh`, `api2.qoder.sh`, `center.qoder.sh`; der i18n-Host `qoder-ide.oss-accelerate.aliyuncs.com` bleibt absichtlich gesperrt und schlägt mit `EAI_AGAIN` fehl |
| Operationen | `identity.job.exchange`, `identity.profile.getUserInfo`, `privacy.getDataPolicy`, `account.getStatus`, `endpoints.getPublicEndpoints`, `endpoints.getEnterpriseEndpoints`, `endpoints.pingEndpoint`, `i18n.getLatest`, `i18n.download`, `models.list`, `metrics.reportEvents` |
| Authentifizierung | `strategy=env kind=pat store=none auth_source=external login_method=token`; der Token wird nicht gespeichert |
| Nachlauf | keine Restprozesse, keine Auth-Payload, Arbeitsverzeichnis leer, Token in keiner privaten Datei |

**Entscheidung zum Modellargument.** Der dokumentierte Weg für New Models ist der Modellname (`-m, --model <model>`: „Default and New Models use model name; Custom uses modelID“). Der Katalog belegt heute den Namen `Qwen3.8-Flash`; die ID `qfmodel` ist nur aus dem Snapshot vom 12.12.2026 bekannt und über eine zulässige Schnittstelle heute nicht prüfbar. Gesendet wurde deshalb `--model Qwen3.8-Flash`. Als Identität akzeptiert wurde vorab ausschließlich `{Qwen3.8-Flash, qfmodel}`; alles andere ist ein harter Fehler ohne Buchung.

## 4 Der eine Inferenzauftrag

| Merkmal | Wert |
| --- | --- |
| Prompt | `Return exactly {"sum":5} for 2+3. Use no tools.` (sha256 `fb7206add830f915bf8a99b07cdfc0cc89239902460b2e0d4c6ebce45aabe7d1`) |
| Flags | `--model Qwen3.8-Flash --effort disabled --thinking disabled --output-format stream-json --max-output-tokens 32`; fest im Wrapper: `--print --max-turns 1 --max-model-request-retries 0 --permission-mode dont_ask --tools "" --disallowed-tools '*' --strict-mcp-config --mcp-config '{"mcpServers":{}}' --setting-sources "" --settings <gepinnt> --no-session-persistence --cwd <leer> --config-dir <privat>` |
| Ergebnis | Exit 0, kein Signal, kein Timeout (Wandlimit 45 000 ms), kein Überlauf |
| Antwort | `{"sum":5}` — entspricht der Erwartung |
| Runden | `num_turns=1` |
| Werkzeugaufrufe | 0 (`toolUse=0`, `permission_denials=[]`) |
| Thinking | angefordert `disabled`, 0 Thinking-Blöcke |
| Nachrichten | 5: `system/init`, `system/artifacts_update`, `system/hook_diagnostics`, `assistant`, `result/success` |
| Aufräumen | 0 ms, ein Poll, keine Restprozesse, keine Auth-Payload |

## 5 Messwerte

Alle Zeiten ab Prozessstart des Wrappers (`spawn`), sofern nicht anders angegeben.

| Messgröße | Wert |
| --- | --- |
| Prozessstart | 13 ms |
| Integritätsprüfung | 321 ms (eigene SHA-256-Prüfung im Harness); die zweite Prüfung im Wrapper liegt innerhalb der ersten 400 ms |
| `exec` des CLI | 400 ms |
| Erstes Byte / erste Nachricht (`init`) | 2025 ms |
| Erste verwertbare Modellantwort | 3631 ms |
| Vollständiges strukturiertes Ergebnis (`result`) | 3783 ms |
| Prozessende | 15 799 ms |
| Aufräumzeit | 0 ms |
| Gesamtlaufzeit Harness | 16 138 ms; Host-Wanduhr 16,722 s |
| Gemeldete interne Modelllaufzeit | `duration_ms=1555`, `duration_api_ms=1532` |
| CPU | 1,53 s (Summe der abgetasteten Prozess-Ticks); cgroup-Delta 1 416 468 µs |
| RAM-Spitze | 245 297 152 Byte (`VmHWM`); cgroup `memory.peak` 229 601 280 Byte |
| Exit-Code | 0 |
| Verbleibende Prozesse | keine |
| Gemeldete Runden | 1 |
| Gemeldete Werkzeugaufrufe | 0 |
| Tokenverbrauch | **nicht gemeldet** (siehe Abschnitt 7) |
| Gemeldeter Creditverbrauch | `0,02496357142857143` Credits |
| Kontingentänderung | nicht zuverlässig abrufbar (siehe Abschnitt 7) |

Beobachtete Prozesse: `cli-infer.sh` (pid 19), `sha256sum` (pid 31) und `sh` (pid 46) als Kinder des Wrappers, danach `qodercli`. Die Umgebung des Wrappers enthielt genau 6 Namen, die des CLI genau 14 (13 Namen aus Messschritt 2 plus `QODER_PERSONAL_ACCESS_TOKEN`); verbotene Namen waren in keiner Phase vorhanden.

## 6 Laufzeit-Zerlegung und die Lücke aus Phase 0B.2

| Phase | Dauer |
| --- | --- |
| Start bis `exec` (Wrapper, Pinprüfung, `env -i`) | 0–400 ms |
| CLI-Start, Authentifizierung, Endpoint-Wahl, Konfiguration, Modellliste bis `init` | 400–2025 ms |
| Modellanfrage bis zur ersten verwertbaren Antwort | 2025–3631 ms |
| Ergebnismeldung | 3631–3783 ms |
| **Nachlauf nach der Ergebnismeldung bis Prozessende** | 3783–15 799 ms = **12,0 s** |

Damit ist die Lücke aus Phase 0B.2 (1,304 s gemeldete Modelllaufzeit gegenüber 14,839 s Prozesslaufzeit) strukturell erklärt: Der Prozess lebt nach der strukturierten Ergebnismeldung noch rund 12 s weiter, das sind 76 % der Prozesslaufzeit. Die Ursache dieses Nachlaufs wurde **nicht** erfasst; das Laufprotokoll des Inferenzaufrufs wurde nicht in bereinigter Form gesichert. Für den Adapter ist das die wichtigste Konsequenz: Das Ergebnis liegt nach 3,8 s vor, der Prozess endet erst nach 15,8 s.

## 7 Modellidentität und Abrechnung

| Gegenstand | Wert |
| --- | --- |
| Angefordertes Modell | `Qwen3.8-Flash` (dokumentierter Modellname) |
| `init.model` | `Qwen3.8-Flash` |
| `modelUsage`-Schlüssel | genau einer: `qfmodel` |
| `assistant.message.model` | `qfmodel` |
| Bewertung | Übereinstimmung; die Zuordnung Name → ID ist damit **heute** belegt |
| Credits (Sitzung) | `total_credits = 0,02496357142857143`, Feld vorhanden |
| Credits (pro Modell) | `modelUsage.qfmodel.credits = 0,02496357142857143` |
| Credits (pro Anfrage) | `credits = original_credits = 0,02496357142857143`, `billable=true`; nur Gegenprüfung, **nicht** zu den Sitzungswerten addiert |
| Tokens | alle Felder `0` (`inputTokens`, `outputTokens`, Cache-Felder, `contextWindow`, `maxOutputTokens`) — der Block ist erkennbar nicht befüllt; Verbrauch ist **unbekannt**, nicht null |
| USD | `modelUsage.qfmodel.costUSD = 0` ist keine Kostenaussage; `total_cost_usd` war im Ergebnis vorhanden, sein Wert wurde nicht erfasst; keine Umrechnung, keine Vermischung mit Credits |
| Kontingent | nicht abrufbar: `/usage` und `/status` sind TUI-gebunden, `getUsageInfo()` benötigt ein Query-Objekt, dessen Erzeugung eine Inferenz startet. Der CLI ruft zwar `account.getStatus` (`center.qoder.sh/api/v3/user/status`, HTTP 200) auf, dessen Antwort wurde aber nicht erfasst |
| Ausgabelimit | `--max-output-tokens 32` gesetzt; die Einhaltung ist nicht verifizierbar, weil keine Tokenzahlen gemeldet werden (Server-Vorgabe laut Protokoll: 32 000) |

Der gemeldete Verbrauch liegt weit unter der geplanten Obergrenze von 6 Credits. Die Obergrenze ist technisch nicht garantiert; das dokumentierte Restrisiko für diesen einen Aufruf wurde vom Betreiber akzeptiert, zusätzliche Zahlungen waren ausgeschlossen.

## 8 Sicherheitsnachweis

**Erfüllt (gemessen)**

- Kein unerwarteter Werkzeugaufruf: `toolUse=0`, `permission_denials=[]`, `num_turns=1`.
- Keine verbleibenden Prozesse, keine Auth-Payload unter `/tmp`, Aufräumzeit 0 ms.
- Arbeitsverzeichnis vor und nach dem Lauf leer.
- Keine Übernahme fremder Konfiguration: die beiden gepflanzten Köder (`enableAutoUpdate: true` plus MCP-Server mit Markierungsschreibzugriff) wurden weder übernommen noch geladen; keine Markierungsdatei, kein `decoy-server` in den Diagnosen.
- Kein Zugangsdatum in stdout, stderr, Manifest, Protokoll oder privaten Dateien (`tokenInStdout=false`, `tokenInStderr=false`, `tokenInDiagnostics=[]`); `store=none` in der Authentifizierung.
- Keine MCP-Server (`init.mcp_servers=[]`), keine Plugins (`init.plugins=[]`), `fast_mode_state=off`.
- Kontrollierte Prozessumgebung: 6 Namen im Wrapper, 14 im CLI, keine verbotenen Namen.
- Root-Dateisystem schreibgeschützt; alle Schreibzugriffe lagen unter `/tmp`.

**Nicht erfüllt oder nicht belegt**

- **S-1 Sitzungsreste.** Trotz `--no-session-persistence` schrieb der CLI zwei Sitzungssegmente (`logs/sessions/-tmp-qoder-work/<session>/segments/<run>.jsonl`, 15 110 und 3 665 Byte) und `state.json` (32 Byte). Der Inhalt wurde nicht erfasst. Die Prüfung auf Promptlecks verglich den rohen Prompt-String; ein JSON-escaptes Vorkommen in einem Segment wäre **nicht** erkannt worden. Die Diagnosen lagen im privaten tmpfs und wurden mit dem Container entfernt.
- **S-2 Werkzeug-, Agenten- und Skill-Oberfläche.** `init.tools` meldet `ImageUnderstand, mcp_call, mcp_get, mcp_list` trotz `--tools ""` und `--disallowed-tools '*'`; dazu 5 Agenten (`general-purpose, statusline-setup, Explore, Plan, qoder-guide`), 19 Skills und 76 Slash-Kommandos. Aufgerufen wurde nichts — die Zusage „keine agentischen Werkzeuge“ ist damit aber nicht belegt.
- **S-3 Gebündeltes Hooks-Plugin.** Der gepinnte CLI enthält eine eingebettete `security-scan`-Komponente (30 Treffer für `security-scan`, 5 für `qoder-hooks.json` in `/opt/qodercli`; in `/opt` liegt nichts davon). Sie wird beim Start nach `<config-dir>/security-resources/security-scan/` entpackt (17 Dateien, darunter `.qoder-plugin/qoder-hooks.json`, 923 Byte) und schreibt nach `HOME` (`.qodersec/config.yaml`, `qodersec.log` 607 Byte, Update-Cooldown). Der Lauf meldete eine `system/hook_diagnostics`-Nachricht, deren Inhalt nicht erfasst wurde. Ob Hooks ausgeführt wurden, ist **nicht** belegt; beobachtet wurde kein Hook-Prozess.
- **S-4 Skill-Ressourcen.** 194 Dateien (1 048 771 Byte) Sites-Ressourcen wurden in das Konfigurationsverzeichnis geschrieben.
- **S-5 Telemetrie.** `<config-dir>/tmp/telemetry/active-runs/run-<uuid>.json` (183 Byte) wurde geschrieben; ein `metrics.reportEvents`-POST an `api.qoder.sh` wurde versucht und als fehlgeschlagen protokolliert (Ursache nicht erfasst).
- **S-6 `apiKeySource`.** Die Initialisierung meldet `apiKeySource: none`, obwohl die Authentifizierung per PAT erfolgreich war.
- **S-7 Schreibziele.** Messschritt 2 nannte als einzige Schreibziele Manifest, Laufprotokoll und `.auth/.credential-transaction`. Der authentifizierte Lauf schrieb 223 Dateien in zehn Verzeichnissen (`.auth`, `.bin`, `host-actions`, `installation_id`, `logs`, `security-resources`, `settings.json`, `sites`, `state.json`, `tmp`).
- **S-8 Native Binärdatei.** `runtime-info-linux-x64-e30b307eaae12680` (652 488 Byte) wurde nach `<config-dir>/.bin/` entpackt und konnte auf dem `noexec`-tmpfs nicht gestartet werden (`EACCES`); die Machine-ID fiel auf eine Zufallsquelle zurück. Kein Blocker, aber auf der Zielhardware ungeprüft.

**Korrektur zu Messschritt 2.** Die Aussagen „nach fünf Läufen keine `*.jsonl`, kein `state.json`“ und „einzige Schreibziele sind …“ galten für **offline** Läufe mit Platzhalter-Token. Für authentifizierte Läufe sind sie falsch. Die Schreibschutz-Aussage (nur `/tmp` und `/dev/shm` schreibbar) bleibt gültig.

## 9 Synology-Kompatibilität

| Komponente | Stand |
| --- | --- |
| Gepinnte Qoder CLI 1.1.111 | einziger Inferenzpfad dieses Schritts; gemessen auf linux/amd64 des Windows-Hosts mit AVX2 |
| SDK-Daemon (`query()`) | nicht verwendet; bleibt gesperrt (T-1: lehnt `dontAsk` ab, nicht dokumentiert beendbar) |
| Zusätzliche Worker-Runtime 1.1.111 | in der Testumgebung nicht installiert; für den Standalone-CLI-Pfad nicht erforderlich |
| CPU-Anforderungen | für die CLI auf dem Intel J4125 der DS423+ **nicht** gemessen; das fehlende Baseline-Artefakt ohne AVX2 betrifft die Worker-Runtime und ist für den Standalone-CLI-Pfad kein bewiesener Blocker |
| Zielhardware | ungeprüft; keine Installation und keine Änderung auf der Synology |

## 10 Vertragliche Einordnung

Unverändert gegenüber Messschritt 1 und 2: Es gibt keine Klausel, die automatisierten oder agentisch betriebenen Einsatz als solchen untersagt. 3.2.10 verbietet das Auslesen oder Destillieren von Diensten und Ausgaben durch Skripte, Agenten oder Werkzeuge; dem steht die Herstellerdokumentation gegenüber, die `--output-format json` ausdrücklich für die programmatische Verarbeitung des Endergebnisses vorsieht und das Auslesen der Credit-Felder anweist. Der eine beaufsichtigte, synthetische Aufruf über die dokumentierte CLI ist nach dieser Lesart gedeckt. Das ist keine Rechtsberatung. Die sieben Herstellerfragen aus [Messschritt 2](V0_0_2_STEP2_PINNING.md), Abschnitt 8, bleiben offen; für einen dauerhaften Betrieb ist die Zulässigkeit weiterhin nicht eindeutig festgestellt.

## 11 Entscheidung über die weitere Implementierung

**Technische Machbarkeit:** belegt für einen beaufsichtigten Aufruf. **Lokaler experimenteller Adapterbetrieb:** möglich unter Auflagen. **Vertraglich zulässiges persönliches Dogfooding:** nur im Rahmen der obigen Lesart und nur beaufsichtigt. **Unbeaufsichtigter produktiver Dauerbetrieb:** nicht qualifiziert.

Offene produktive Anforderungen dürfen die Entwicklung eines Adapters nicht blockieren, der zunächst ausschließlich mit Mock-Prozessen getestet wird: Der Adapter ist eine eigene Komponente, der v0.0.1-Core bleibt unverändert, und die Befunde dieses Schritts fließen in den Adaptervertrag ein.

**Konkrete Vorgaben für die v0.0.2-Implementierung** (Vorbereitung, keine Umsetzung in diesem Schritt):

1. Ein Prozess pro Auftrag, direkter `exec` des gepinnten Wrappers, `env -i` mit Allowlist.
2. Ergebnis aus der `result`-Nachricht lesen, Prozessende getrennt behandeln; Wandlimit erzwingen; nach der Ergebnismeldung entweder auf das Ende warten oder geordnet beenden und Restfreiheit prüfen. Der gemessene Nachlauf von 12,0 s ist dabei einzuplanen.
3. Modellidentität: Anfrage mit dokumentiertem Modellnamen; akzeptiert werden nur `init.model` und genau ein `modelUsage`-Schlüssel, die dem angeforderten Namen oder der dokumentierten ID entsprechen; Abweichung ist ein harter Fehler ohne Buchung.
4. Credits ausschließlich aus `total_credits` beziehungsweise `modelUsage[modell].credits`; Anfrage-Credits nur als Gegenprüfung; die beiden Ebenen nie addieren; fehlende Felder als unbekannt behandeln, nicht als null.
5. Tokens: von dieser Version nicht gemeldet, daher als unbekannt führen.
6. USD: `total_cost_usd` ist undokumentiert und wird nicht verwendet; keine Umrechnung in Credits und umgekehrt.
7. Kontingent: headless nicht abrufbar; Budgetsteuerung ausschließlich über das v0.0.1-Ledger.
8. Keine Wiederholung, kein Fallback, eine Runde, kleine Ausgabegrenze.
9. Diagnosen: privates tmpfs pro Auftrag; alles unter `<config-dir>` ist grundsätzlich als prompttragend zu behandeln und flüchtig zu halten; nichts aus dem Konfigurationsverzeichnis kopieren; `--no-session-persistence` nicht als Zusage werten.
10. Werkzeuge, Agenten, Skills und Hooks: keine Unterdrückung behaupten; die Oberfläche als vorhanden behandeln und den Negativbeleg in Messschritt 4 führen.
11. Pinprüfung einmal beim Container- oder Adapterstart statt pro Auftrag (321 ms im Harness plus rund 340 ms im Wrapper).

## 12 Empfehlungen

| Ziel | Empfehlung | Begründung |
| --- | --- | --- |
| Lokale Adapterentwicklung, zunächst nur Mock-Prozesse | **GO** | Kein Provider-Aufruf, kein Eingriff in den v0.0.1-Core; die Befunde dieses Schritts liefern den Adaptervertrag |
| Lokaler experimenteller Adapterbetrieb mit echten Aufrufen | **CONDITIONAL GO** | Nur mit den Auflagen aus Abschnitt 11, beaufsichtigt, synthetische oder schriftlich freigegebene Daten, ein Versuch pro Auftrag, kein automatischer Retry, ephemeralisierte Diagnosen, Werkzeugoberfläche als vorhanden behandelt |
| Persönliches Dogfooding | **CONDITIONAL GO, eng begrenzt** | Nur beaufsichtigt und im Rahmen der Lesart aus Abschnitt 10; vor dauerhafter Nutzung sind die Herstellerfragen zu beantworten, insbesondere Frage 3 zur Ausgabeverarbeitung |
| Unbeaufsichtigter produktiver Dauerbetrieb | **NO-GO** | Offene Vertragsfragen, nicht belegte Unterdrückung von Werkzeugen, Agenten, Skills und Hooks, Sitzungssegmente im Konfigurationsverzeichnis, unbekannte Token- und Kontingentdaten, keine Zehn-Lauf-Statistik, ungeklärter 12-Sekunden-Nachlauf |
| Produktiver Dauerbetrieb auf der Synology | **NO-GO** | Zusätzlich: Zielhardware ungeprüft, kein AVX2-freies Artefakt für 1.1.111, keine NAS-Änderung in diesem Schritt |

## 13 Verbleibende Blocker

**Technisch**

- **T-1** Der SDK-Query-Pfad bleibt ungeeignet (lehnt `dontAsk` ab, nicht dokumentiert beendbar).
- **T-2** Die Zielhardware DS423+ (Intel J4125) ist ungeprüft; gemessen wurde nur linux/amd64 mit AVX2.
- **T-3** Tokenverbrauch und Kontingent sind headless nicht ermittelbar; nur Credits sind belastbar.
- **T-4** Diagnosen sind prompttragend; zusätzlich entstehen Sitzungssegmente. Aufbewahrungs- und Löschregel ist festzulegen.
- **T-5** `/tmp` muss ein privates tmpfs pro Auftrag bleiben.
- **T-6** Die Reproduzierbarkeit ist inhaltlich, nicht digestgleich; es gibt keinen lokalen Spiegel.
- **T-7** Unbekannte Einstellungsschlüssel werden still ignoriert und müssen vom Adapter als Sperre behandelt werden.
- **T-8** Der vollständige Negativbeleg gegen Köder-Konfigurationen steht aus (Messschritt 4); er muss zusätzlich Werkzeug-, Agenten-, Skill- und Hook-Unterdrückung prüfen.
- **T-9** Die Unterdrückung von Werkzeugen, Agenten, Skills und Hooks ist mit dem dokumentierten Flag-Set nicht belegt (S-2, S-3).
- **T-10** Die Zehn-Lauf-Statistik für Start, Discovery und Ende aus [v0.0.2](../V0_0_2.md) ist mit einem freigegebenen Aufruf nicht erzeugbar; es liegen nur Einzelwerte vor.
- **T-11** Die Ursache des Nachlaufs von 12,0 s nach der Ergebnismeldung ist ungeklärt.

**Vertraglich**

- **C-1** Die Fragen 1 bis 3 aus Messschritt 2 sind offen; ohne Antwort ist die Zulässigkeit des automatisierten PAT-Betriebs und der Ausgabeverarbeitung nicht eindeutig festgestellt.
- **C-2** Die Fragen 4 bis 7 betreffen unterstützte Authentifizierung, Daemon-Lebenszyklus, Zielhardware und Kontingentgrenzen.

## 14 Messgrenzen

- `total_cost_usd` war vorhanden, der Wert wurde nicht erfasst; der Harness liest nur dokumentierte Felder.
- Die Promptleckprüfung verglich den rohen Prompt; JSON-escapte Vorkommen wären nicht erkannt worden. Der Inhalt der Sitzungssegmente wurde nicht erfasst, das tmpfs ist mit dem Container verschwunden.
- Die Anfrageinventur erfasst nur Protokollzeilen mit `method=`; das sind die fehlgeschlagenen Anfragen. Erfolgreiche Anfragen wurden nicht einzeln erfasst; die Hostmenge stammt aus `url=` und deckt alle Anfragen ab.
- Die Inhalte von `system/artifacts_update` und `system/hook_diagnostics` wurden nicht erfasst, nur ihre Schlüssel.
- `account.getStatus` antwortete mit HTTP 200, die Antwort wurde nicht erfasst; die Kontingentänderung ist damit nicht gemessen.
- Das Laufprotokoll des Inferenzaufrufs wurde nicht in bereinigter Form gesichert; die Ursache des Nachlaufs ist deshalb offen.
- Der Multiplikator des Modells ist über die dokumentierte Katalogschnittstelle nicht ermittelbar; der Wert aus dem Snapshot vom 12.12.2026 (0,04× für `qfmodel`) ist heute unbestätigt.

## 15 Artefakte und Bereinigung

| Gegenstand | Umgang |
| --- | --- |
| [V0_0_2_STEP3_RESULTS.json](V0_0_2_STEP3_RESULTS.json) | bereinigte Messdaten im Repository; ohne Konto-Kennung, Sitzungs-IDs, Server-Request-IDs und Trace-IDs |
| `poc/v002/step3.py`, `step3-catalog.mjs`, `step3-infer.mjs` | Harnesses dieses Schritts, im Repository |
| `poc/v002/cli-infer.sh` | additiv geändert (`--thinking`, `--output-format`) |
| Rohausgaben dieses Schritts unter `D:\tmp\v002` (`step3-*`, `opt-tree-*`, `cli-help.txt`, `make-sanitized.mjs`) | temporäre Rohausgaben und Diagnoseprotokolle dieses Tests; nach Sicherung der bereinigten Daten gelöscht; die Schritt-2-Artefakte im selben Verzeichnis blieben unberührt |
| Image `worker-poc:qoder-1062-v002` | behalten; es ist die qualifizierte Testumgebung dieses Schritts und wird von keinem Container verwendet |
| Image `worker-poc:qoder-1062-v002-rebuild` und ältere Testartefakte | unverändert erhalten; kein Prune, keine Löschung von Volumes |
| Zugang | Der Token wurde ausschließlich per stdin übergeben und nicht gespeichert; er ist nach Gebrauch vom Betreiber zu widerrufen |
