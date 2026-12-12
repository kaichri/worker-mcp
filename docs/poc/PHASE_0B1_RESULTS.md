# Phase 0B.1 · Kostenlose Vorprüfung am 12.12.2026

**Qoder · CONDITIONAL GO für die isolierte Vorstufe, NO-GO für einen abrechenbaren Lauf unter dem derzeit verlangten garantierten Limit. OpenRouter · CONDITIONAL GO für einen beaufsichtigten Einzelversuch.** Keine Freigabe erteilt, keine Inferenz ausgeführt. Qoder bleibt wirtschaftlich bevorzugt. OpenRouter ist aktuell der kürzere Weg zum ersten Codex-Nachweis.

Lokaler Planungscommit `9e869ff59405f69106dd07cd941cc2d3b31b4546` auf main mit 14 Dokumenten. Die Versuche dieser Phase liegen getrennt davon. [Prüfplan](PROVIDER.md) und [Sicherheitsanforderungen](../../SECURITY.md) gelten weiter.

## Was tatsächlich geprüft wurde

| Gegenstand | Beobachtung | Grenze der Aussage |
| --- | --- | --- |
| npm | [SDK 1.0.62](https://registry.npmjs.org/@qoder-ai%2fqoder-agent-sdk/1.0.62) abgerufen, SHA-512 gegen Registry geprüft. README, Lizenz, Manifest, Installationsskript und TypeScript-Deklarationen gelesen. [CLI 1.1.111](https://registry.npmjs.org/@qoder-ai%2fqodercli/1.1.111) als Paketmetadaten geprüft. | Kein Installationsskript ausgeführt, keine Qoder-Anmeldung, keine Laufzeitgarantie. |
| OpenRouter | Anonymer GET auf [öffentlichen Katalog](https://openrouter.ai/api/v1/models) lieferte 466 Einträge mit u. a. id, context_length, pricing und supported_parameters. | Momentaufnahme ohne Aussage über persönliche Berechtigungen oder Endanbieter. |
| Windows | Go 1.27.4 windows/amd64, Node 25.7.0. [Selbsttest](../../poc/probe.mjs) bestanden. | Keine echte Providerantwort. |
| Linux AMD64 | Lokales Docker Desktop, Client und Engine 29.8.0. Node 24.24.0 auf Debian Bookworm Slim. Derselbe Test unter UID 10001, read-only, tmpfs, ohne Netzwerk, Host-Mounts oder Capabilities, 1 CPU und 512 MiB bestanden. | Weder echtes SDK noch Go-Core im Container. Kein Kapazitäts- oder NAS-Nachweis. |
| Codex | [Lokaler Test](../../poc/codex_stub.py) mit codex-cli 0.159.2, temporärem CODEX_HOME, eigener Test-CA und synthetischem Bearer bestanden. | CLI-App-Server geprüft. Desktop-Oberfläche, OAuth-Anmeldung, DSM-Proxy und proaktive Toolwahl offen. |

### Reproduktion ohne Zugang oder Modell

Im Projektverzeichnis in PowerShell mit Python 3, OpenSSL, Codex CLI, Node und bereits lokalem Image. Der Codex-Test erzeugt flüchtige TLS-Schlüssel und ein eigenes Testprofil. Er ändert keinen Windows-Zertifikatsspeicher.

```powershell
python poc/codex_stub.py
node poc/probe.mjs selftest
Get-Content -Raw -Encoding UTF8 poc/probe.mjs | docker run --pull=never --rm -i --platform linux/amd64 --network none --read-only --tmpfs /tmp:rw,noexec,nosuid,size=32m --user 10001:10001 --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --memory 512m --cpus 1 node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 node --input-type=module - selftest
```

Der Selbsttest prüft sieben ungültige Schlüsselsituationen, 100 Wiederholungen der lokalen Auswahlregel samt zweiter Anfrage und Nebenaufgabe, unbekannte Quota, Fehlerklassifikation, einen simulierten Erfolg, drei Sperren vor Versand und Timeout ohne Retry. Keine dieser Wiederholungen startet das SDK. Das Basisimage bleibt lokal verfügbar, der Testcontainer wurde automatisch entfernt.

## Qoder · Paketbefund

SDK verlangt Node ab 18, die separate npm-CLI ab 20.9. Das SDK nennt @modelcontextprotocol/sdk ^1.27.1 und zod als Peer für Toolschemata. Für Tests Node 24 mit glibc verwenden. Keine Abhängigkeiten über latest zur Laufzeit beziehen. Die [SDK-Distribution](https://registry.npmjs.org/@qoder-ai/qoder-agent-sdk/-/qoder-agent-sdk-1.0.62.tgz) hat folgende geprüfte Integrität.

```text
sha512-S0k1zotvH/6s1MgRk/lxgAxm39/16fVr660/aNszjLoNAw122c3hnoGZ4wIXZiTbUHK+Z+g+2g4ksjsOsl1JMw==
```

**Laufzeit** — dist/runtime-manifest.json nennt CLI 1.1.111, Standardtransport worker und Installationsdownload. Laut Paket-README nutzt query einen prozessweiten Daemon. Bereits gestartete Instanzen können neue Prozess-, Auth- und Umgebungsoptionen ignorieren. Für den Test pro Versuch einen frischen Node-Prozess mit eigenem startDaemon, launchMode process, absolutem CLI-Pfad und expliziter Daemon-Bindung verwenden. Keine geteilte Sitzung. shutdownDaemon und Ende des gesamten Testcontainers überwachen.

| Frage | Tatsächliche Schnittstelle in 1.0.62 | Was noch zu beweisen ist |
| --- | --- | --- |
| Accountmodelle | initializationResult().models und getAvailableModels({fetchStrategy:'live'}) → ModelInfo[] mit value, optional modelId, source und isEnabled | Szenenabhängige Sicht mit Konto vergleichen. Fehlende Felder nicht als Freigabe interpretieren. |
| Modellbindung | Options.model oder resolveModel mit purpose, availableModels und turnIndex | Probe lässt dynamisch genau eine fest vorgegebene System-ID für main zu. Kein auto. Ergebnis-ID, modelUsage und Abrechnung müssen passen. |
| Verbrauch | getUsageInfo() kann null sein. userQuota, addOnQuota, isQuotaExceeded, session sowie message.message.usage, result.total_credits und result.modelUsage | Einheiten und Aktualität im Konto prüfen. Session- und Requestwerte nicht summieren. |
| Toolfreiheit | tools=[], canUseTool verweigert, permissionMode dontAsk, strictMcpConfig, mcpServers={}, settingSources=[], leere agents, hooks, plugins, extensions und skills | Effektive Inventare, Betriebssystemzugriffe, Hooks und Netzziele beobachten. Leere allowedTools allein reicht nicht. |
| Persistenz | persistSession=false, enableFileCheckpointing=false, memory={}, kein Resume, keine Folgeaufträge | Auch bei Absturz keine Session- oder Auth-Reste. SDK-Typen beschreiben temporäre Auth-Payload-Dateien. |
| Abbruch | abortController, shutdownDaemon, äußerer Prozessstopp | Probe bricht nach 20 s lokal ab, nach 25 s erzwungener Exit. Externer Wächter muss die gesamte Prozessgruppe erfassen. Abrechnung kann nachlaufen. |

Quellen für die Interpretation sind [Model Policy](https://docs.qoder.com/cli/sdk/model-policy), [SDK-Typen](https://docs.qoder.com/cli/sdk/references-typescript), [Usage](https://docs.qoder.com/cli/sdk/cost-usage) und [CLI-Flags](https://docs.qoder.com/cli/cli-reference). Der Test weist fehlende Pflichtinformationen zurück. Er kann bereits an eingebauten Commands oder fehlenden Bestätigungsfeldern stoppen. Das Init-Ereignis mit dem Toolinventar kann erst nach Promptfreigabe eintreffen. Deshalb vor jedem Live-Prompt unabhängiger Offline-Nachweis mit echter Runtime und inerten Attrappen. Ein nachträglicher Abbruch schützt den ersten Aufruf nicht.

### Kosten und Berechtigung

- Im geprüften Options-Typ fehlt ein hartes Credit-Budget für gewöhnliche query-Aufträge. creditsBudget gehört zu setGoal und damit einer anderen Ausführungsart. maxOutputTokens erscheint bei Modellinformationen, nicht als direktes Options-Feld. Die Probe reicht die [CLI-Parameter](https://docs.qoder.com/cli/cli-reference) für 32 Output-Tokens und null Retries über extraArgs weiter. Wirksamkeit im Daemon offen. maxTurns=1 begrenzt keine Utility-Aufrufe.
- **Konkretes Risiko** — Auch nach lokalem Stopp kann der Anbieter mehrere erfolgreiche Modellanfragen abrechnen. Bei beispielsweise 100 nutzbaren Credits und ohne weitere wirksame Grenze wären bis zu 80 Credits über dem gewünschten 20er-Rahmen im vorhandenen Pool exponiert. Dies ist ein Rechenbeispiel, keine Kontomessung. Bei Nachladung, Reset oder kostenpflichtiger Weiternutzung fehlt selbst diese Poolgrenze. Frühere Messwerte garantieren keinen Höchstverbrauch.
- [Qoder Credits](https://docs.qoder.com/Credits) beschreibt Verbrauch nach Verfallsdatum. Bei gleichem Ablauf haben Plan-Credits Vorrang. Ein positives Gesamtdelta allein beweist daher keinen Lite-Abzug. Keine Zusatzpakete oder automatische Nachladung zulassen. Der erste Test verlangt explizit einen leeren Add-on-Pool. Unklare Bucket-Einheiten, Gratisaktion oder Null-Delta ergeben keinen Lite-Nachweis.
- Die [Bedingungen](https://qoder.com/product-service) beschränken die persönliche Kontonutzung und regeln die Datenverarbeitung. [SDK-Authentifizierung](https://docs.qoder.com/cli/sdk/authentication) beschreibt PAT-Automatisierung mit Limits und empfiehlt Service Accounts für laufende Dienste. Keine ausdrückliche Bestätigung für den persönlichen Lite-Dauerbetrieb gefunden. Keine Weitergabe, keine automatisierten Check-ins. Lizenz des Pakets verweist bereits für Installation und Nutzung auf die Bedingungen. Betreiber muss diese vor Installation akzeptieren und Testzweck, Opt-out, Drittanbieter und Tarif klären. Bei Unklarheit schriftliche Anbieterauskunft.

### Linux, DS423+ und kleinste Prozessumgebung

Die [DS423+](https://global.download.synology.com/download/Document/Hardware/HIG/DiskStation/23-year/DS423%2B/enu/DS423p_HIG_enu.pdf) verwendet den [J4125](https://www.intel.com/content/www/us/en/products/sku/197305/intel-celeron-processor-j4125-4m-cache-up-to-2-70-ghz/specifications.html). Intel führt SSE4.2 auf. AVX2 darf nicht vorausgesetzt werden. Das Installationsskript unterscheidet linux-x64, linux-x64-baseline und musl. Für die native Baseline-Prüfsumme kam HTTP 404. Bei fehlendem Baseline-Archiv kennt der Installer einen Rückfall auf das einheitliche x64-Archiv. Das beweist weder Inkompatibilität noch erfolgreiche Ausführung.

Öffentliche Prüfsummen vom [CLI-Server](https://download.qoder.com/qodercli/releases/1.1.111/qodercli-linux-x64.tar.gz.sha256) und für die [Worker-Runtime](https://download.qoder.com/qodercli/releases/1.1.111/qodercli-worker-runtime-linux-x64.tgz.sha256) waren abrufbar. Die Binärdateien selbst wurden nicht installiert oder getestet.

```text
CLI x64       639dd8a726beef13d1373bc76728db7c94435522f82a651293f420653f0a3777
Worker x64    aa2f0c445dcb9de3e1d9ae458f02f41518b821f225c9d7e083dbb02b86666427
```

**Ein Container** ist für Go mit OpenRouter plausibel. Für Go mit Qoder ist eine gemeinsame UID ungeeignet. Ein eigener Daemon braucht getrennte Rechte, keine Core-DB oder Fremdsecrets, erlaubte Umgebung ohne geerbte Zugangsdaten, flüchtiges HOME/XDG/TMP, ausschließlich lesbare Runtime, keine Projektmounts und extern erzwungene Egress-Zielregeln. tmpfs auch für Auth-Dateien. Vor Live-Zugang mit Attrappen für DB, Schlüssel und Testnetz prüfen. Ein Go-Prozess ohne zusätzliche Rechte kann nicht einfach beliebig die UID wechseln. Keine neuen Privilegien für dieses Ziel. Erst nach dokumentiertem Fehlschlag eine getrennte Adapterlösung vergleichen.

Vor Produktivbetrieb den nativen Prozess auf einer CPU ohne AVX2 und anschließend separat freigegeben auf dem Zielsystem testen. Start, Peak-RAM, OOM, Ende aller Nachfahren und Betrieb ohne Windows-PC belegen. 18 GB Gesamtspeicher sind keine Containerzusage. [CK-Betriebsregeln](../../DEPLOYMENT.md) bleiben unverändert.

## OpenRouter · unabhängiger Pfad

| Zweck | Prüfung |
| --- | --- |
| GET /api/v1/models | Öffentlicher Katalog erfolgreich. Vor Versand exakte ID, Endanbieter, max_tokens und Preise erneut prüfen. |
| GET /api/v1/key | [Eigener Schlüssel](https://openrouter.ai/docs/api/api-reference/api-keys/get-current-api-key) vor und nach dem Auftrag. Endliches Limit, Rest, Ablauf, kein Reset und wirksame Zusatzgrenzen prüfen. Keine Interpretation von null als unbegrenzt. |
| POST /api/v1/chat/completions | [Inferenz](https://openrouter.ai/docs/api/api-reference/chat/create-a-chat-completion) einmal ohne Streaming. [Routing](https://openrouter.ai/docs/guides/routing/provider-selection) auf einen freigegebenen Anbieter beschränken, allow_fallbacks=false, require_parameters=true, data_collection=deny, zdr=true. Kein Tool oder Plugin. |
| Usage | [usage.cost](https://openrouter.ai/docs/cookbook/administration/usage-accounting), Modell, Endanbieter und Tokens mit Key-Delta abgleichen. Bei Verzögerung manuell nachprüfen. GET /api/v1/generation?id=… höchstens zur nachträglichen Klärung. [Gesamtguthaben](https://openrouter.ai/docs/api/api-reference/credits/get-remaining-credits) erfordert Management-Rechte und bleibt außerhalb der Probe. |

Je HTTP-Aufruf 15 s, keine Redirects oder automatischen Wiederholungen. 401 Zugang sperren, 402 Guthaben klären, 403 Richtlinie prüfen, 429 Retry-After respektieren, 5xx Verfügbarkeit prüfen. Die Probe zeigt numerisches Retry-After, andere Formen bleiben manuell zu prüfen. Bei Timeout nach Versand, abweichender Antwort oder fehlender Usage bleibt der Verbrauch ungeklärt. [Abbruch kann weiterhin Kosten verursachen](https://openrouter.ai/blog/insights/reliability-failover/).

Preisfilter im Skript maximal 1 USD pro Million Eingabe- und 2 USD pro Million Ausgabetokens, keine Requestpauschale. Bei 4.096 Eingabe- und 32 Ausgabetokens wären das 0,004160 USD ohne Zuschläge. Die Eingabezahl ist eine Rechenannahme und nachträgliche Prüfung. Vor Versand die echte obere Schranke einschließlich Reasoning, Zusatzgebühren, Kontoeinstellungen und Subanbieter prüfen. max_price ist ein Einheitenfilter. Kein Nachweis absolut verzögerungsfreier Abrechnung an der Schlüsselgrenze.

**CK-Wiederverwendung** — [openrouter.py](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/openrouter.py) am lokalen Referenzcommit gelesen. Wiederverwendbar sind das feste API-Ziel, ausgeschaltete Redirects, Feldfilter, Fehlerzuordnung und das Schema der Generation-Auswertung. Keine Übernahme des Python-Verwaltungsclients, dessen Zugang oder Konfiguration in den Go-Pfad.

## Codex und A/B-Messung

Der [MCP-Transport](https://developers.openai.com/codex/mcp/) funktionierte im echten lokalen App-Server über HTTPS und bearer_token_env_var. initialize, tools/list und zwei direkte mcpServer/tool/call für worker_execute lieferten die Stub-Antwort auch nach Listener-Neustart. Kein turn/start. Separate HTTP-Kontrollen am Stub ergaben 401 ohne und mit widerrufenem Token, 403 für Leserecht oder fremden Origin und 429 nach zwei Aufrufen. Das testet den Prüfaufbau, nicht die künftige Worker-Implementierung.

Beim ersten Test startete Codex im temporären Profil einen Plugin-Klon. Eine Dateisperre unterbrach die automatische Bereinigung. Das erste temporäre Profil wurde anschließend vollständig entfernt und seine Entfernung geprüft. Die endgültige Probe deaktiviert Plugins und setzt externe Proxyziele auf einen geschlossenen lokalen Port. Keine realen Kontodaten abgefragt.

Lokale Schemaerzeugung mit codex app-server generate-json-schema, keine Account-RPCs. Der [App-Server](https://developers.openai.com/codex/app-server/) der geprüften Version definiert folgende Signale.

| Signal | Felder und Testnutzen |
| --- | --- |
| ThreadTokenUsageUpdatedNotification | last und total mit Input, Cached Input, Cache Write, Output, Reasoning Output und Gesamtzahl je Turn oder Thread. Keine doppelte Addition von Teilmengen. |
| account/usage/read | threadUsage mit estimatedUsageCreditsMicros und estimatedUsageUsdMicros sowie Gruppen nach Modell, Reasoning-Aufwand und Tokenarten. Ausdrücklich Schätzwerte. |
| account/rateLimits/read | primary und secondary mit usedPercent, resetsAt und windowDurationMins, ggf. Credits und Individualgrenzen. Verfügbarkeit und Auflösung je Tarif offen. |

**Kleinste Delegation** — Nach dem JSON-Verbindungstest einen einzelnen Randfall-Test für eine reine Funktion auf einer leeren Liste aus knappem Vertrag und Beispielen entwerfen lassen. Astra prüft und führt ihn selbst aus. Für [A/B](../benchmarks/AB.md) isolierte Threads, gleiche Aufgabe, Vorher-/Nachherstände im selben Fenster und sämtliche Nacharbeit erfassen. Ohne trennbare Quota-Deltas keine belegten 20 % oder 35 %.

## Zur Freigabe vorgelegte Einzelversuche

**Derzeit freigegeben und verbraucht für Live-Inferenz jeweils 0.** Die folgenden Befehle sind für einen späteren isolierten Linux-Testprozess gedacht. Kein Geheimnis als Argument, im Repo, im Chat oder im Image. Die Eingabe erfolgt ausschließlich nach manueller Bereitstellung über einen flüchtigen, nur für diesen Versuch zugänglichen Dateideskriptor. Der Schalter dokumentiert die Bestätigung des Betreibers. Er erzeugt keine technische Kosten- oder Netzwerkgrenze.

### 0B.2 · Qoder

1. Zunächst nur die isolierte Installation nach Akzeptanz der Bedingungen freigeben. SDK 1.0.62 in separatem Verzeichnis mit geprüfter Lockdatei neben probe.mjs bereitstellen, CLI 1.1.111 unter /opt/qodercli gegen Prüfsumme verifizieren. Keine nachgeladenen Pakete bei Programmstart. Echte Runtime zunächst ohne PAT und ohne Netz auf AMD64 prüfen. Keine fremden Dateien, unerlaubten Prozesse oder Sessionreste. Wirksamkeit beider extraArgs und Toolfreiheit vor Prompt nachweisen.
2. Erst nach belegter Kostenbegrenzung und Nutzungsfreigabe im eigenen Qoder-Konto manuell dedizierten widerrufbaren PAT erzeugen. Kontostand, Plan, Add-ons und Ablauf unabhängig erfassen. Maximal 2 Credits insgesamt für Start und Katalog, dann zunächst ein Einzelauftrag bis 6 Credits. Gesamtrahmen einschließlich weiterer separat genehmigter Versuche höchstens 20 vorhandene Lite-Credits und 0 USD extra. Auch wiederholte Starts mitzählen. Ohne technische Deckung kein authentifizierter Test.
3. Jeweils frischer Wegwerfprozess mit äußerer Zeitgrenze, eigener Identität, erlaubten Providerzielen und bereitgestelltem stdin. Katalog zuerst. Erst nach manueller Prüfung der Ausgabe Modell-ID setzen.

```sh
node /opt/probe.mjs catalog --approved-isolated-budget-verified < /run/secrets/test-pat
node /opt/probe.mjs qoder --approved-isolated-budget-verified "$MODEL_ID" < /run/secrets/test-pat
```

Die Umleitung erfolgt durch den isolierten Teststarter. Dem Kind keine weiteren Secret-Dateien zugänglich machen. Nur die freigegebene ID, genau eine Antwort mit sum gleich 5, keine Werkzeuge, keine weiteren Modellanfragen, bestätigter Lite-Abzug, keine Zusatzkosten und sauberer Prozessabschluss bestehen. Account-Sicht und Auth-Reste vor und nach jedem Versuch separat prüfen. Kontrollierten Abbruch zunächst mit Testdouble prüfen. Keine kostenpflichtige Wiederholung zum Debuggen. PAT widerrufen.

### 0B.3 · OpenRouter

1. Im [Schlüsselbereich](https://openrouter.ai/settings/keys) manuell neuen reinen Inferenzschlüssel für den Test erstellen. [Limit](https://openrouter.ai/docs/api/api-reference/api-keys/create-keys) für den ersten Einzelversuch vorzugsweise 0,08 USD ohne Reset, kurze Ablaufzeit mit mehr als einer Minute Restlaufzeit, keine Aufladung, keine BYOK- oder Managementrechte. Wenn nicht einstellbar, stoppen. Keine CK-Konfiguration ändern. Über alle Versuche höchstens 0,25 USD. Kein weiterer Aufruf ohne geklärte Buchung.
2. Ohne Qoder, mit derselben gepinnten Node-Laufzeit und nur probe.mjs im Wegwerfprozess. Modell, Subanbieter-Slug und den exakten erwarteten Anzeigenamen manuell prüfen. Preis, ZDR, Parameter, Schlüssellimit und Gesamtexposition vorab belegen. Über alle vier HTTP-Aufrufe äußere Frist von 65 s setzen.
3. Genau einmal ausführen und Schlüssel danach widerrufen.

```sh
node /opt/probe.mjs router --approved-isolated-budget-verified "$MODEL_ID" "$PROVIDER_SLUG" "$PROVIDER_NAME" < /run/secrets/test-key
```

Abnahme erfordert genau eine Inferenz, korrekten JSON-Wert, bestätigten Anbieter, Modell, Preise, Tokens und stimmige Kosten. Bei Abweichung, Exit 2 oder 3, Timeout oder fehlender Rückmeldung keine automatische Wiederholung. Abgleich beim Betreiber. Die Programme ersetzen weder unabhängige Isolationstests noch ein dauerhaftes Ledger.

**STOP nach 0B.1.** Beide Live-Pfade sind ungetestet. Unbeaufsichtigter Betrieb bleibt gesperrt.
