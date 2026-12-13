# v0.0.2 · Messschritt 1 · Qoder SDK-/CLI-Discovery

**13.12.2026 · Ergebnisdokument zu [v0.0.2](V0_0_2.md), Reihenfolge Schritt 1.** Kein Auftrag, keine Implementierung, kein Adapter, keine Änderung an v0.0.1, kein Push. In diesem Schritt wurde kein Modellaufruf durchgeführt, keine Anmeldung vorgenommen und keine Zugangsdaten gelesen. Bestehende Messartefakte und Testvolume sind unverändert.

Dieses Dokument beantwortet die sieben Fragen aus dem Auftrag: offiziell unterstützte Schnittstellen und Modellselektoren, Authentifizierung über bestehende Abonnements, Credit-, Token-, Usage- und Abrechnungsfelder, nichtinteraktiver Betrieb mit Timeout, Cancellation und Prozessisolation, Eignung als austauschbarer Worker-MCP-Provider, Einhaltung der offiziellen Nutzungsbedingungen, Möglichkeiten zur späteren Messung tatsächlicher Astra-Token-Einsparungen. Es endet mit einem begründeten GO/NO-GO für Messschritt 2.

## 1. Evidenzklassen und Methodik

| Klasse | Bedeutung | Herkunft |
| --- | --- | --- |
| **A** | Am gepinnten Artefakt offline gemessen oder aus dem Artefakt gelesen | Image `worker-poc:qoder-1062`, aus dem Image extrahierte Typdefinitionen, Parser-Experimente ohne Netz und ohne Anmeldung, npm-Registry-Metadaten |
| **B** | Offizielle Dokumentation, am 13.12.2026 abgerufen | `docs.qoder.com`, `qoder.com/product-service`, `qoder.com/privacy-policy` |
| **C** | Frühere Messung, hier nicht wiederholt | [0B.2](PHASE_0B2_RESULTS.md), [LIVE_RESULTS](LIVE_RESULTS.md), [v0.0.2](V0_0_2.md) |

Der Testcontainer lief wie in [0B.2](PHASE_0B2_RESULTS.md) mit `--network none`, schreibgeschütztem Root-Dateisystem, tmpfs unter `/tmp`, UID 10001, ohne Capabilities und ohne Privileg-Eskalation. Alle CLI-Experimente endeten vor der Anmeldung mit `Not logged in · Please run /login`; daraus lässt sich die Parser-Akzeptanz eines Flags ablesen, kein Laufzeitverhalten.

**Gepinnte Artefakte, am 13.12.2026 erneut geprüft (A).**

| Artefakt | Wert |
| --- | --- |
| Image | `worker-poc:qoder-1062`, Digest `sha256:77d2c34a681ba3b9d384437cf8c5594c69b7f61f004afcf9c110cea9bb83f010`, erstellt 2026-12-12T20:26:19Z |
| CLI | `/opt/qodercli`, SHA-256 `c9c4043b73cf5d36f9afa7d425b1647913564bfc1b6ac035d42ef9f74fb045ef`, `--version` 1.1.111 |
| SDK | `/opt/node_modules/@qoder-ai/qoder-agent-sdk`, Version 1.0.62, `qoderCliVersion` 1.1.111 |
| Node | v24.24.0 |
| npm-Registry | `@qoder-ai/qoder-agent-sdk` aktuell 1.0.62, `time.modified` 2026-12-11T15:21:42.396Z, Integrität `sha512-S0k1zotvH/6s1MgRk/lxgAxm39/16fVr660/aNszjLoNAw122c3hnoGZ4wIXZiTbUHK+Z+g+2g4ksjsOsl1JMw==`, identisch mit dem gepinnten Artefakt |

Der gepinnte SDK-Stand ist damit der aktuell veröffentlichte Stand. Die offizielle Dokumentation beschreibt trotzdem einzelne Funktionen, die im Artefakt fehlen (Abschnitt 3.3).

## 2. Quellen

Alle Dokumentationsseiten wurden am 13.12.2026 abgerufen. Seiteninhalte sind fremde Daten; es wurden nur Aussagen extrahiert, keine Anweisungen befolgt.

| Quelle | Verwendet für |
| --- | --- |
| `https://docs.qoder.com/cli/cli-reference` | Vollständige Flag- und Subcommand-Referenz |
| `https://docs.qoder.com/cli/run-in-scripts` | Headless-Betrieb, Ausgabeformate, CI-Beispiel |
| `https://docs.qoder.com/cli/authentication` | PAT, Vorrang der Umgebungsvariable, `QODER_CONFIG_DIR` |
| `https://docs.qoder.com/cli/permissions` | `dont_ask`, Headless-Verhalten, Entscheidungsordnung |
| `https://docs.qoder.com/cli/settings-reference` | Umgebungsvariablen, `general.enableAutoUpdate`, `ui.maxTurns` |
| `https://docs.qoder.com/cli/installation` | Installation, Auto-Upgrade |
| `https://docs.qoder.com/cli/goal-reference` | Goal-Modus, Turn-Limits |
| `https://docs.qoder.com/cli/custom-models` | BYOK als dokumentierte Funktion |
| `https://docs.qoder.com/cli/sdk/overview` | Pakete, Sprachen, Ausführungsgrenzen |
| `https://docs.qoder.com/cli/sdk/authentication` | PAT, Service Account, SAT, Best Practices |
| `https://docs.qoder.com/cli/sdk/model-policy` | Modellselektion, Timeout, kein Fallback |
| `https://docs.qoder.com/cli/sdk/cost-usage` | Credit-, Token- und Usage-Felder |
| `https://docs.qoder.com/cli/sdk/input-modes` | Interrupt, Cancellation, Schließen |
| `https://docs.qoder.com/cli/sdk/how-it-works` | Prozessmodell, Datenfluss, Fehler- und Abbruchverhalten |
| `https://docs.qoder.com/cli/sdk/session-control` | Sitzungsfelder, Nutzerdatenverzeichnis |
| `https://docs.qoder.com/cli/sdk/permissions` | `dontAsk`, `canUseTool`, Laufzeitwechsel |
| `https://docs.qoder.com/cli/sdk/references-typescript` | Options-Tabelle, Query-Methoden, Typen |
| `https://docs.qoder.com/cli/sdk/references` | Sprachübergreifende Zuordnung, Sprachunterschiede |
| `https://docs.qoder.com/cli/sdk/troubleshooting` | `debugFile`, `daemon`-Option, bekannte Symptome |
| `https://docs.qoder.com/Credits` | Credit-Regeln, Abzugsreihenfolge, Fehlerverhalten |
| `https://docs.qoder.com/account/pricing` | Pläne, Credit Packs, Verhalten bei Erschöpfung |
| `https://qoder.com/product-service` | Nutzungsbedingungen |
| `https://qoder.com/privacy-policy` | Aufbewahrung, internationale Übermittlung |
| npm-Registry | Aktuelle SDK-Version und Integrität |

Die Datei `https://docs.qoder.com/llms.txt` wurde abgerufen, lag aber komprimiert vor und wurde nicht ausgewertet. Die Seitenliste stammt aus der Navigation der Referenzseite und aus [QUELLEN](../QUELLEN.md).

## 3. Offiziell unterstützte Schnittstellen

### 3.1 SDK

Das SDK ist laut `sdk/overview` ausdrücklich als offene Schnittstelle für produktive Agenten beschrieben. Die TypeScript- und Python-Pakete enthalten eine kompatible CLI-Runtime; wer die Runtime selbst verwaltet, zeigt laut Dokumentation mit `pathToQoderCLIExecutable` auf eine bestimmte `qodercli`-Datei. Pakete und Laufzeitvoraussetzungen sind `@qoder-ai/qoder-agent-sdk` mit Node.js 18+, `qoder-agent-sdk` mit Python 3.10+ und `com.qoder.sdk:qoder-agent-sdk` mit JRE 8+ (B).

**Dokumentierte Options der TypeScript-Referenz (B, Options-Tabelle):** `abortController`, `additionalDirectories`, `agent`, `agents`, `allowDangerouslySkipPermissions`, `allowedTools`, `auth`, `canUseTool`, `continue`, `customContext`, `cwd`, `disallowedTools`, `enableFileCheckpointing`, `env`, `executable`, `executableArgs`, `experimentalCloudAgent`, `extraArgs`, `fallbackModel`, `forkSession`, `goalMaxTurns`, `hooks`, `includeHookEvents`, `includePartialMessages`, `loadTimeoutMs`, `maxTurns`, `mcpServers`, `model`, `pathToQoderCLIExecutable`, `permissionMode`, `permissionPromptToolName`, `persistSession`, `plugins`, `promptSuggestions`, `proxy`, `resolveModel`, `resolveModelTimeoutMs`, `resume`, `resumeDropsTurn`, `resumeSessionAt`, `sessionId`, `sessionStore`, `sessionStoreFlush`, `settings`, `settingSources`, `skills`, `spawnQoderCLIProcess`, `strictMcpConfig`, `systemPrompt`, `toolConfig`, `tools`.

**Dokumentierte Query-Methoden (B):** `interrupt`, `askSideQuestion`, `cancelAsyncMessage`, `backgroundTasks`, `stopTask`, `setGoalMaxTurns`, `initializationResult`, `accountInfo`, `setModel`, `getAvailableModels`, `supportedCommands`, `reloadSkills`, `getContextUsage`, `getUsageInfo`. Dazu aus `sdk/input-modes` das Schließen über `close()` oder `AbortController` und das Schreiben weiterer Nachrichten über einen asynchronen Generator. `setPermissionMode` ist in `sdk/permissions` dokumentiert, `mcpServerStatus()` in der sprachübergreifenden Referenz, `debugFile` in `sdk/troubleshooting`, `modelRequestPatches` in der sprachübergreifenden Referenz.

**Nur in den Typdefinitionen von 1.0.62, in der offiziellen Dokumentation nicht gefunden (A gegen B):** `closeGraceMs`, `sessionOpenTimeoutMs`, `onCloseDiagnostic`, `onElicitation`, `resolveSessionArtifacts`, `hostActions`, `vpcEndpoint`, `extraHeaders`, `allowedMcpServerNames`, `mcpClientCapabilities`, `asyncUserInteraction`, `evolution`, `setGoal` mit `creditsBudget`, `clearGoal`, `resumeGoal`, `getGoal`, `setPlanMode`, `getPlanMode`, die Objekt-API `q.mcp` sowie `startDaemon` und `shutdownDaemon`. `controlRequestTimeoutMs` erscheint nur als Satz in `sdk/authentication`, nicht in der Options-Tabelle. `streamInput` kommt in der Dokumentation nicht unter diesem Namen vor.

**Folgerung für Worker MCP.** Die Daemon-Schnittstelle, mit der [0B.2](PHASE_0B2_RESULTS.md) Katalog- und Nutzungsantworten geprüft hat, ist nicht Teil der dokumentierten öffentlichen Oberfläche. Für einen Adapter ist nur der Schnitt aus dokumentierten `query()`-Options und dokumentierten Query-Methoden zulässig. Alles Übrige bleibt gesperrt, auch wenn es im Paket exportiert wird.

### 3.2 CLI

Die Referenz `cli/cli-reference` dokumentiert unter anderem `--print`/`-p`, `--output-format` mit `text`, `json`, `stream-json`, `--input-format` mit `text`, `stream-json`, `--max-turns`, `--max-output-tokens`, `--no-session-persistence`, `--permission-mode` mit `default`, `plan`, `auto`, `bypass_permissions`, `accept_edits`, `dont_ask`, `--yolo`, `--dangerously-skip-permissions`, `--tools`, `--allowed-tools`, `--disallowed-tools`, `--mcp-config`, `--strict-mcp-config`, `--allowed-mcp-server-names`, `--max-model-request-retries`, `--model`, `--reasoning-effort`, `--context-window`, `--list-models`, `--output-style`, `--cwd`, `--config-dir`, `--add-dir`, `--worktree`, `--attachment`, `--system-prompt`, `--append-system-prompt`, `--agent`, `--agents`, `--settings`, `--setting-sources`, `--plugin-dir`, `--session-id`, `--resume`, `--continue`, `--fork-session`, `--name`, `--list-sessions`, `--delete-session`, `--acp`, `--remote`, `--remote-session` sowie die Subcommands (B).

**Parser-Experiment am gepinnten CLI 1.1.111 (A).** Ohne Netz und ohne Anmeldung, jeweils mit `-p "x"`:

| Ergebnis | Flags |
| --- | --- |
| Vom Parser akzeptiert, danach `Not logged in`, Exit 1 | `--max-turns 1`, `--reasoning-effort low`, `--context-window 200000`, `--thinking-budget 100`, `--thinking disabled`, `--output-format json`, `--input-format stream-json`, `--max-output-tokens 32`, `--max-model-request-retries 0`, `--permission-mode dont_ask`, `--permission-mode yolo`, `--permission-mode plan`, `--permission-mode accept_edits`, `--permission-mode default`, `--tools ""`, `--setting-sources ""`, `--no-session-persistence`, `--strict-mcp-config`, `--dangerously-skip-permissions` |
| Abgelehnt mit `error: unknown option` | `--max-budget-usd`, `--fallback-model`, `--timeout`, `--max-thinking-tokens`, Kontrollflag `--bogus-flag-xyz` |

Daraus folgt: Der gepinnte CLI kennt **kein** USD-Budgetlimit, **kein** Fallback-Modell, **kein** Wanduhr-Timeout und **kein** Thinking-Token-Limit als Flag. `--max-turns` und `--max-output-tokens` existieren und sind dokumentiert. Die Parser-Akzeptanz von `yolo` und `plan` sagt nichts über das Laufzeitverhalten aus; das wurde nicht geprüft, weil kein Aufruf erfolgte.

**Headless-Semantik (B).** In `cli/permissions` und `cli/run-in-scripts` gilt: Im Headless-Betrieb wird `ask` zu `deny`. `dont_ask` bedeutet „keine interaktiven Nachfragen; alles, was normalerweise fragen würde, wird verweigert“. `--tools ""` schaltet alle eingebauten Werkzeuge ab. Genau diese Kombination hat der beaufsichtigte Einzelversuch aus [0B.2](PHASE_0B2_RESULTS.md) verwendet (C).

**Umgebungsvariablen mit Konfigurationswirkung (B).** `cli/settings-reference` nennt `QODER_MODEL`, `QODER_SUBAGENT_MODEL`, `QODER_PERMISSION_MODE`, `QODER_WORKING_DIR`, `QODER_CONFIG_DIR`, `QODER_APPEND_SYSTEM_PROMPT`, `QODER_MEMORY`, `QODER_MEMORY_USER`, `QODER_MCP_LAZY`, `QODER_FEATURE_WORKFLOWS_DISABLE`, `QODER_FEATURE_PLUGIN_SKILL_OVERRIDES`, `QODER_SESSION_ID`, `QODER_SESSION_NAME`, `QODER_PROGRAM_STATUS`, `QODER_ASR_URL` und `QODER_PERSONAL_ACCESS_TOKEN`. Modell, Berechtigungsmodus und Arbeitsverzeichnis lassen sich also über die Umgebung überschreiben. Ein Adapter muss diese Variablen setzen oder leeren, statt sie zu erben.

**Auto-Upgrade (B).** `cli/installation` nennt Auto-Upgrade als Standardverhalten; abschalten über `general.enableAutoUpdate: false` in `~/.qoder/settings.json`, Standardwert `true` laut `cli/settings-reference`. Für einen gepinnten Container ist das eine Pflichteinstellung, sonst ändert sich die Runtime ohne Freigabe. `ui.maxTurns` wirkt laut `cli/settings-reference` ausdrücklich nicht auf `-p`/`--print`.

### 3.3 Abweichungen zwischen Dokumentation und Artefakt

| Beobachtung | Dokumentation (B) | Artefakt 1.0.62 / CLI 1.1.111 (A) |
| --- | --- | --- |
| `fallbackModel` als Query-Option | dokumentiert, „Fallback model when the main model fails“ | in `Options` nicht vorhanden; nur `SideQuestionRefusalFallback.fallbackModel` |
| `--max-turns` | dokumentiert | vorhanden, aber nicht in `--help` von 1.1.111 |
| `--acp`, Subcommand `wiki` | dokumentiert | nicht in `--help` von 1.1.111 |
| `--thinking`, `--thinking-budget` | in der Online-Referenz nicht aufgeführt | in `--help` von 1.1.111 vorhanden |
| `initializeTimeoutMs` | 60000 ms für `query()` und `WarmQuery` | 30000 ms in `StartDaemonOptions` |
| `total_cost_usd` | in der TypeScript-Referenz nicht erwähnt | in `SDKResultSuccess` vorhanden |

Die Dokumentation ist damit an mehreren Stellen weiter als das veröffentlichte Artefakt. Für Worker MCP gilt der Schnitt aus beiden; eine Funktion, die nur in der Dokumentation steht, wird nicht verwendet, und eine Funktion, die nur im Typ steht, ebenfalls nicht.

## 4. Modellselektoren

**Zwei dokumentierte Wege (B).** `sdk/model-policy` beschreibt einen festen Modus über `model` und einen dynamischen Modus über `resolveModel`. Beide schließen sich aus: Sobald der Callback gesetzt ist, wird die feste Einstellung ignoriert. Der Callback wird vor jedem LLM-Aufruf aufgerufen und erhält Zweck, Sitzungsinformationen und die aktuell verfügbaren Modelle. Die Zweckwerte lauten laut Typdefinition (A) `main`, `plan`, `task`, `compact`, `title`, `suggestion`, `generate`, `hook_prompt`, `subagent`, `web_fetch`, `image_gen`, `compression`, `utility`.

**Kein stiller Wechsel (B).** Der dynamische Modus hat ausdrücklich keinen automatischen Fallback: Ein Callback, der eine Zeitüberschreitung hat, einen Fehler wirft oder ein leeres Modell liefert, lässt die Anfrage scheitern. Der Callback-Timeout `resolveModelTimeoutMs` hat den Standardwert 500 ms. Das passt zur Regel aus [SECURITY](../SECURITY.md), dass es keinen Fallback und keinen zweiten Versuch gibt.

**Rückgabewerte des Callbacks (A, Typen).** `ModelPolicyResult` kann `model`, `parameters` mit `contextWindow`, `reasoningEffort` und `outerProvider`, eine `taskId` für den Inferenzkörper sowie `subTask` für Abrechnung und Analytik enthalten. Die Dokumentation nennt nur Modell und `parameters`; `taskId` und `subTask` sind nicht dokumentiert und bleiben ungenutzt.

**Verfügbarkeit ist planabhängig (B).** `account/pricing` nennt für den Lite-Plan „curated models“ und für Pro, Pro+ und Ultra die volle Modellliste. Ein gepinntes Modell kann also durch eine Planänderung oder eine Katalogänderung verschwinden. `getAvailableModels()` und `--list-models` sind die dokumentierten Wege, die Verfügbarkeit zu prüfen; ein fehlendes Modell muss ein harter Fehler sein.

**Erschöpfung des Kontingents (B).** `Credits` und `account/pricing` sagen übereinstimmend: Wenn die Credits aufgebraucht sind, wird weiter mit kostenlosen Basismodellen bedient, begrenzt durch tägliche und monatliche Limits. Das ist eine stille Modellsubstitution durch den Anbieter. Ein Adapter muss deshalb je Lauf das tatsächlich verwendete Modell aus der Antwort prüfen und `isQuotaExceeded` als Stoppbedingung behandeln.

**Was nicht verwendet wird.** `fallbackModel` wird nie gesetzt, auch wenn es in einer künftigen SDK-Version verfügbar sein sollte. `askSideQuestion` wird nicht verwendet, weil das Ergebnis laut Typdefinition ein `refusalFallback` mit einem anderen Modell enthalten kann. BYOK und eigene Modelle sind dokumentiert (`cli/custom-models`, `ModelInfo.source = custom`), bleiben aber außerhalb des MVP. Die in [0B.2](PHASE_0B2_RESULTS.md) gemessenen Modellwerte und Preisfaktoren stammen aus der Katalogantwort (C); sie werden nach [v0.0.2](V0_0_2.md) nicht in Code oder Konfiguration festgeschrieben, sondern zur Laufzeit mit Zeitstempel und Herkunft gelesen.

## 5. Authentifizierung über bestehende Abonnements

**Drei dokumentierte Methoden (B, `sdk/authentication`).**

| Methode | Identität | Dokumentierter Einsatz |
| --- | --- | --- |
| Personal Access Token | Qoder-Nutzer | Skripte, CI, Host-Anwendungen, die Rechte und Daten des Nutzers brauchen |
| Service Account | Organisations-Workload | Backend-Dienste, CI, geplante Aufträge, die nicht von einem persönlichen Konto abhängen sollen |
| Lokale `qodercli`-Anmeldung | aktuell angemeldeter Nutzer | Entwicklerarbeitsplatz; ausdrücklich nicht für zustandsloses CI oder Produktionsdienste |

Die dritte Methode scheidet für Worker MCP aus. Der beaufsichtigte Versuch aus 0B.2 hat einen PAT über `QODER_PERSONAL_ACCESS_TOKEN` verwendet (C), also die dokumentierte Automatisierungsmethode.

**PAT (B).** Erstellung unter `https://qoder.com/account/integrations` mit Auswahl von Berechtigungen und Ablaufdatum; der Wert ist nach dem Schließen der Seite nicht wieder einsehbar. Die Dokumentation empfiehlt getrennte PATs für lokale Skripte, CI und Produktion, damit sie unabhängig widerrufen oder rotiert werden können. Das SDK erneuert PATs nicht; nach Ungültigkeit wird eine neue Sitzung mit neuem `auth` erzeugt. `onAuthExpired` wird höchstens einmal je Sitzung ausgelöst. Sind PAT-Umgebungsvariable und `/login`-Anmeldung gleichzeitig vorhanden, hat der PAT Vorrang.

**Grenzen des PAT für Dauerbetrieb (B).** `sdk/authentication` sagt wörtlich, dass bei Nutzung eines PAT für Hintergrund-Agenten oder automatisierte Abläufe Nutzungslimits gelten und dass bei Erreichen eines Limits weitere Modellaufrufe fehlschlagen und die Aufgabe unterbrechen können. Für produktive Agenten, geplante Aufträge und regelmäßig oder dauerhaft laufende Automatisierung wird ein Service Account empfohlen, den ein Qoder-Organisationsadministrator anlegen muss.

**Service Account (B).** Der Schlüssel kommt aus einem Secret Manager in einen vertrauenswürdigen Backend-Prozess. SDK und `qodercli` beschaffen daraus ein kurzlebiges Service-Account-Token für die Sitzung. Für den hostseitigen Austausch nennt die Dokumentation `https://openapi.qoder.sh/api/v1/serviceToken/exchange` mit `grant_type: client_credentials`, `audience: qoder`, `scope` und `ttl_seconds`; Beispiel-Scopes sind `models.read` und `chat.completions`. Kann kein gültiges Token beschafft werden, soll der Callback `null` liefern oder einen Fehler werfen, damit die Sitzung ausdrücklich scheitert.

**Umgang mit Zugangsdaten (B).** `sdk/how-it-works` beschreibt, dass die Authentifizierung getrennt vom Nachrichtenstrom über ein temporäres Payload an `qodercli` übergeben wird, das das SDK wieder entfernt. Die Typdefinitionen und die frühere Messung zeigen dasselbe Bild: ein einmalig geschriebenes Payload, das der CLI liest und löscht (A, C). Das Verzeichnis dafür muss privat sein. Die Best Practices nennen außerdem: Zugangsdaten aus einem Secret Manager, keine PATs, Schlüssel oder SATs in Logs, Fehlerobjekten oder Debug-Ausgaben, in automatisierten Umgebungen PAT oder Service Account ausdrücklich konfigurieren und nach einer Rotation eine neue Sitzung erzeugen.

**Nicht geklärt.** Ob für das Konto ein Organisationsadministrator existiert, der einen Service Account anlegen kann, und welche Berechtigungen und Ablaufzeiten für einen PAT wählbar sind, lässt sich ohne Anmeldung nicht feststellen. Das ist eine Betreiberentscheidung vor dem ersten authentifizierten Schritt.

## 6. Credit-, Token-, Usage- und Abrechnungsfelder

**Credits sind die Abrechnungseinheit (B).** `Credits` beschreibt Credits als Ressourcenkontingent für KI-Modelle in allen Qoder-Produkten, einschließlich CLI. Abgezogen wird zuerst, was am frühesten abläuft; bei gleichem Ablauf zuerst das Plankontingent, dann Add-on-Credits. Plankontingent verfällt am Ende des Abrechnungszeitraums und wird nicht übertragen. **Fehlgeschlagene Qoder-Modellanfragen führen nicht zu einem Credit-Abzug; belastet wird nur ein erfolgreicher Modellaufruf.** Add-on-Credits sind laut `Credits` „for personal use only“.

**Dokumentierte Preise (B, `account/pricing`).** Lite 10 USD pro Monat mit 1.000 Credits, Pro 20 USD mit 2.000, Pro+ 60 USD mit 6.000, Ultra 200 USD mit 20.000. Credit Packs kosten 20 USD für 1.500 Credits, sind prepaid, stapelbar, einen Monat gültig und nicht erstattbar. Eine Umrechnung in USD je Credit wird hier bewusst nicht gebildet; nach [v0.0.2](V0_0_2.md) ist für die Credit-Abrechnung keine Umrechnung in USD zulässig, und Preise werden zur Laufzeit aus der Quelle des Anbieters gelesen.

**Dokumentierte Felder (B, `sdk/cost-usage`).**

| Ebene | Felder |
| --- | --- |
| Konto und Sitzung, `getUsageInfo()` | `userQuota` mit `total`, `used`, `remaining`, `percentage`, `unit`; `addOnQuota` mit `detailUrl`; `orgResourcePackage`; `totalUsagePercentage`; `isQuotaExceeded`; `session.total_credits`; `session.model_usage` |
| Einzelne Modellanfrage, aus Assistant-Nachrichten | `message.message.usage.credits` nach Rabatt, `original_credits` vor Rabatt, `billable` |
| Sitzungssumme, aus der Result-Nachricht | `total_credits`, `modelUsage[modell].credits` |

Dazu kommen die Tokenfelder aus den Typdefinitionen (A): `input_tokens`, `output_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`, `cache_creation.ephemeral_1h_input_tokens`, `cache_creation.ephemeral_5m_input_tokens`, `iterations`, `server_tool_use`, `service_tier`, `speed`, `request_id`, `inference_geo`, `context_usage_ratio` sowie je Modell `inputTokens`, `outputTokens`, `cacheReadInputTokens`, `cacheCreationInputTokens`, `webSearchRequests`, `contextWindow`, `maxOutputTokens`.

**Verbindliche Kompatibilitätsregeln (B).** Alle Credit-Felder sind optional; ein fehlender Wert ist nicht `0`. `total_credits` ist ein Sitzungswert und darf nicht über mehrere Result-Nachrichten addiert werden. Anfragebezogene Credits und Sitzungssummen sind verschiedene Ebenen derselben Verbrauchsgröße und dürfen nicht addiert werden. Der verbleibende Kontostand wird aus den Quota-Feldern gelesen, nicht aus Nachrichten geschätzt. Ein `null`-Ergebnis bedeutet, dass weder Kontoquota noch Sitzungscredits verfügbar waren, zum Beispiel bei fehlender Anmeldung, alter CLI-Version, fehlgeschlagener Kontrollanfrage oder vorübergehend nicht erreichbarem Dienst. Das Java-SDK hat keine dieser Abfragen und keine typisierten Credit-Felder.

**Nicht dokumentiert (A gegen B).** `total_cost_usd` steht im Typ `SDKResultSuccess`, kommt aber in der TypeScript-Referenz nicht vor. Dasselbe gilt für `credits_history_incomplete`. Ein providergemeldeter USD-Betrag ist für Qoder damit nicht belegbar; die frühere OpenRouter-Buchung aus der ersten Delegation bleibt ein anderes Providerverhalten.

**Gemessene Einschränkung (C).** Im beaufsichtigten Versuch aus 0B.2 blieben beide Pools unverändert, während die Sitzung 0,01319257 Credits meldete, und die Tokenfelder des Modells waren 0. Ein unabhängiger Abgleich über die Kontostände ist damit nicht gelungen. Die offizielle Regel, dass nur erfolgreiche Aufrufe belastet werden, erklärt das nicht. Dieser Punkt bleibt bis Schritt 5 der Reihenfolge aus [v0.0.2](V0_0_2.md) offen.

## 7. Nichtinteraktiver Betrieb, Timeout, Cancellation und Prozessisolation

**Prozessmodell (B).** `sdk/how-it-works`: Alle drei SDKs führen den Agenten in einem lokalen `qodercli`-Prozess aus. Eine Laufzeitsitzung gehört zu genau einem Prozess. Eine `query()` mit Zeichenketten-Prompt schließt die Sitzung normalerweise nach dem letzten Ergebnis. Der Prozess übernimmt das konfigurierte Arbeitsverzeichnis und die konfigurierte Umgebung. Die Anwendung soll die typisierten SDK-Nachrichten verwenden und nicht die Prozessausgabe selbst parsen. Für Skripte ist `--output-format json` als einzelnes JSON-Objekt der dokumentierte Weg.

**Timeout (A gegen B).** Es gibt keine dokumentierte Wanduhr-Timeout-Option für eine Inferenz und kein CLI-Flag `--timeout`. Die einzigen dokumentierten Zeitlimits sind `resolveModelTimeoutMs` für den Modell-Callback, `initializeTimeoutMs` für den Start, `loadTimeoutMs`, Hook-Timeouts mit 60 s Standardwert und der Timeout des Shell-Werkzeugs. Die Typdefinitionen enthalten zusätzlich `controlRequestTimeoutMs`, `sessionOpenTimeoutMs` und `closeGraceMs`; `closeGraceMs` wird laut Typkommentar ignoriert. Der dokumentierte Weg für ein Gesamtlimit ist ein `AbortController`, dessen `abort()` die gesamte Sitzung schließt. Die Zeitsteuerung liegt damit vollständig bei Worker MCP, ergänzt um das Beenden des Kindprozesses.

**Cancellation (B).** `interrupt()` bittet `qodercli`, den aktiven Zug zu stoppen, und hält eine langlebige Sitzung offen. Erfolg bedeutet nur, dass die Anfrage angenommen wurde; der Zug endet erst mit seiner Result-Nachricht. Wartende Nachrichten bleiben in der Warteschlange und müssen einzeln mit `cancelAsyncMessage(uuid)` storniert werden; die Rückgabe ist `true` oder `false`. Nach dem Schließen einer Sitzung ist kein weiterer Versand möglich. Anwendungen sollen Nachrichten konsumieren, bis eine `result`-Nachricht eintrifft oder der Iterator einen Fehler wirft.

**Beenden des Prozesses (B gegen C).** Die Dokumentation sagt: Schließen oder Abbrechen schließt den Transport, der Prozess-Transport versucht zuerst ein geordnetes Ende und eskaliert, wenn `qodercli` nicht beendet. Die Messung aus 0B.2 zeigt, dass die Läufe mit SIGKILL endeten, rund 4 s bis Prozessende, ohne sauberen Exit, auch nach 6 s Leerlauf. Ein Startfehler, eine ungültige Protokollnachricht, eine verlorene Runtime oder ein Initialisierungs-Timeout werden als SDK-Fehler gemeldet, nicht als Agent-Ergebnis.

**Isolation (B).** `sdk/overview` und `sdk/how-it-works` nennen Arbeitsverzeichnis, Werkzeugfreigaben, Berechtigungsregeln, Hooks, Sandboxing und Infrastrukturisolierung als sich ergänzende Kontrollen. Berechtigungsmodi, die alle Rückfragen überspringen, sind nur in Umgebungen mit einer äußeren Isolationsgrenze angemessen. Das Modell selbst öffnet keine Dateien und startet keine Prozesse; es schlägt Werkzeugaufrufe vor, die `qodercli` unter der konfigurierten Richtlinie prüft und ausführt.

**Datenfluss und Egress (B).** `qodercli` sendet dem Modelldienst den für die Inferenz nötigen Aufgabenkontext, der Prompt-Inhalte, Dateiauszüge und Werkzeugergebnisse enthalten kann. Die Nutzungsbedingungen nennen zusätzlich, dass Nutzerinhalte zur Erzeugung von Ausgaben an Drittanbieter weitergegeben werden können. Bei abgeschalteten Werkzeugen bleibt der Egress auf Prompt und Sitzungskontext begrenzt.

**Diagnosedateien (A, B).** Ohne `debug`, `debugFile` oder `QODER_AGENT_SDK_DEBUG` schreibt das SDK laut Typdefinition standardmäßig eine Diagnosedatei in das Logverzeichnis der CLI. `debugFile` ist in `sdk/troubleshooting` als Option dokumentiert. Für einen wiederholbaren Betrieb muss dieser Pfad festgelegt oder abgeschaltet werden, damit keine unerwarteten Dateien entstehen. In 0B.2 entstanden im tmpfs CLI- und Daemon-Logs, eine Maschinenkennung sowie Plugin- und Hook-Dateien (C).

**Berechtigungen (B).** `sdk/permissions`: `dontAsk` erzeugt keine interaktiven Nachfragen; Operationen, die nicht vorab autorisiert oder durch Regeln erlaubt sind, werden verweigert. `canUseTool` erlaubt eine Laufzeitentscheidung des Hosts. `yolo` entspricht `bypass_permissions`. Verweigerungen erscheinen als Nachrichten und eignen sich für ein Audit-Protokoll. Die in [v0.0.2](V0_0_2.md) festgehaltene Messung, dass SDK 1.0.62 `dontAsk` bei Daemon-Queries verweigert, bleibt bestehen und ist mit der dokumentierten Semantik nicht vereinbar (C). Der genaue Umfang dieser Verweigerung ist ungeklärt.

**Ressourcen (C).** Start 348 bis 464 ms nativ, 10,018 s unter QEMU; Spitzenverbrauch 179,2 bis 268,5 MiB nativ im Leerlauf; der QEMU-Lauf mit 512 MiB ist kein Synology-Bedarf. Der J4125 der DS423+ ist nicht nachgewiesen, die Nehalem-Emulation bildet ihn nicht vollständig ab.

## 8. Eignung als austauschbarer Worker-MCP-Provider

**Was zum Vertrag aus [ARCHITECTURE](../ARCHITECTURE.md) und [SECURITY](../SECURITY.md) passt.**

- Ein serieller Auftrag ohne Wiederholung und ohne Fallback lässt sich über die dokumentierten Flags `--max-model-request-retries 0` und einen festen Modellwert abbilden; der dynamische Modellmodus hat ohnehin keinen automatischen Fallback.
- Werkzeugfreiheit lässt sich dokumentiert herstellen: `--tools ""`, `--permission-mode dont_ask`, `--strict-mcp-config`, `--setting-sources ""`.
- Ein Ausgabedeckel existiert als `--max-output-tokens`; ein Turn-Deckel als `--max-turns`.
- Ergebnis und Metadaten kommen als einzelnes JSON-Objekt (`--output-format json`) oder als typisierte SDK-Nachrichten.
- Ein Auftrag endet ohne Sitzungsspuren mit `--no-session-persistence`, nur gültig unter `--print`.
- Fehlgeschlagene Modellanfragen belasten laut Anbieter keine Credits.

**Was fehlt oder abweicht.**

| Anforderung | Befund |
| --- | --- |
| Kostenlimit beim Anbieter | nicht vorhanden; `--max-budget-usd` existiert nicht, ein Credit-Budget über `setGoal` ist undokumentiert. Das Limit bleibt bei Worker MCP. |
| Wanduhr-Timeout | nicht vorhanden; nur `AbortController` plus Prozessbeendigung |
| Ausgabedeckel im SDK | nicht vorhanden; nur als CLI-Flag |
| Providergemeldete Kosten in USD | nicht dokumentiert; `total_cost_usd` ist undokumentiert |
| Kostenabgleich über Kontostände | in 0B.2 nicht gelungen |
| Versionsfestigkeit | Auto-Upgrade ist standardmäßig aktiv |
| Modell- und Modusbindung | über Umgebungsvariablen überschreibbar; Katalog ist planabhängig |
| Stille Modellsubstitution | bei erschöpftem Kontingent werden Basismodelle bedient |
| Geordnetes Prozessende | gemessen endet der Prozess mit SIGKILL |
| SDK-Inferenzpfad | durch die `dontAsk`-Verweigerung gesperrt; Daemon-API undokumentiert |

**Empfohlene Adapterform.** Zwei dokumentierte Wege sind möglich. Erstens ein kleiner Node- oder TypeScript-Begleitprozess, der das offizielle SDK mit den dokumentierten `query()`-Options und Methoden verwendet; das ist der Weg, den die Dokumentation für typisierte Nachrichten, Nutzungsfelder und Abbruch vorsieht. Zweitens der direkte CLI-Aufruf mit den dokumentierten Flags und `--output-format json`; das ist der dokumentierte Skriptweg. Der zweite Weg ist der einzige, der nach dem gemessenen Stand schon einmal gelaufen ist. Eine Implementierung ist nicht Teil dieses Schritts; die Entscheidung zwischen beiden Wegen gehört in die Adapterplanung und braucht die Messungen aus Schritt 3 und 4.

**Austauschbarkeit.** Der Providervertrag muss Credits als Kosteneinheit akzeptieren und darf kein providerseitiges Budget und kein providerseitiges Timeout verlangen. Der Modellselektor ist der Qoder-Modellwert aus dem Katalog; BYOK, `fallbackModel` und `askSideQuestion` sind ausgeschlossen. Ein Providerwechsel ist damit möglich, ohne die Regeln aus [SECURITY](../SECURITY.md) zu lockern.

## 9. Einhaltung der offiziellen Nutzungsbedingungen

Abruf am 13.12.2026 von `https://qoder.com/product-service`. Die Auswertung ist eine technische Einordnung, keine Rechtsberatung.

**Konto (Abschnitt 2).** 2.1 und 2.2 regeln Registrierung, Sanktionen und Kontosicherheit. Der Nutzer ist allein verantwortlich für die Geheimhaltung seiner Zugangsdaten und haftet für alle Aktivitäten über das Konto, auch für nicht autorisierte. **Ein Abschnitt 2.3 existiert in der abgerufenen Fassung nicht.** Der Verweis in [QUELLEN](../QUELLEN.md) auf einen Abschnitt 2.3 ist damit nicht belegbar und sollte korrigiert werden; das ist in diesem Schritt nicht geändert worden.

**Verbotene Nutzungen (Abschnitt 3.2), soweit einschlägig.**

| Klausel | Inhalt | Folge für Worker MCP |
| --- | --- | --- |
| 3.2.6 | Sicherheits- oder Authentifizierungsmaßnahmen umgehen | Keine Umgehung von Berechtigungen, keine abgeschwächten Modi |
| 3.2.7 | Dienst stören, „jailbreak“, Prompt-Injektionen | Worker-Ergebnisse bleiben fremde Daten; keine Weiterdelegation, keine Ausführung |
| 3.2.8 | Software der Dienste verändern, manipulieren, reparieren oder abgeleitete Werke erstellen | Kein Patchen des CLI oder SDK, kein Eingriff in die Laufzeit |
| 3.2.9 | Reverse Engineering, Disassemblieren, Dekompilieren | Keine Analyse des Binaries über das Lesen mitgelieferter Typdefinitionen hinaus |
| 3.2.10 | Informationen, Daten oder Inhalte der Dienste einschließlich Ausgaben mit Skripten, Engines, Werkzeugen, Agenten oder automatisiert abgreifen, abbauen oder destillieren | Nur der dokumentierte SDK- oder CLI-Weg; keine Ernte von Ausgaben über den Auftragszweck hinaus |
| 3.2.11 | Dienste so nutzen, dass Gebühren vermieden werden | Keine Umgehung der Messung, keine Nutzung undokumentierter Pfade |
| 3.2.13 | Dienste oder Ausgaben missbrauchen oder ihre Integrität und Leistung stören | Last- und Ratengrenzen bleiben eng |

**Lizenz und Inhalte (Abschnitte 4 und 5).** 4.2 gewährt ein nicht ausschließliches, beschränktes, nicht übertragbares, nicht unterlizenzierbares und widerrufliches Nutzungsrecht „solely in accordance with these Terms“. 4.3 erlaubt die Beendigung der Lizenz und die Entfernung von Nutzerinhalten bei Verstoß oder „for any other reason“ mit schriftlicher Ankündigung. 5.1 hält fest, dass der Nutzer seine Rechte an Eingaben behält und die Rechte an Ausgaben zugewiesen bekommt, dass er die Rechte an seinen Eingaben zusichert, dass **keine Geheimhaltungspflicht für Nutzerinhalte besteht, sofern nichts anderes vereinbart ist**, und dass von personenbezogenen, gesundheitsbezogenen oder sonst sensiblen Daten abgeraten wird. 5.3 schließt eine Datensicherung durch den Anbieter aus. 8.3 nennt die Weitergabe von Nutzerinhalten an Drittanbieter, etwa an ein Drittanbieter-LLM. 13.6 erlaubt Änderungen, Aussetzen oder Einschränkung der Verfügbarkeit.

**Datenschutz (`https://qoder.com/privacy-policy`, Abruf 13.12.2026).** Die Aufbewahrungstabelle nennt für Kontoverwaltung „for as long as you have an account with us“; allgemein werden Daten gelöscht oder deidentifiziert, wenn kein legitimer Bedarf mehr besteht. Daten werden in Singapur gespeichert und können an Drittanbieter und verbundene Unternehmen übermittelt werden. Eine ausdrückliche Aussage zur Verwendung von Prompts oder Ausgaben für das Training von Modellen wurde im abgerufenen Text nicht gefunden.

**Einordnung.** Der Betrieb eines eigenen Automatisierungswerkzeugs über die dokumentierten SDK- und CLI-Schnittstellen mit einem eigenen Abonnement steht nicht im Widerspruch zu den abgerufenen Klauseln, solange die Verbote aus 3.2 eingehalten werden. Nicht zulässig oder nicht ratsam sind: das Anbieten von Worker MCP für Dritte, das Patchen oder Dekompilieren der Runtime, das Umgehen der Messung, das Ernten von Ausgaben über den Auftragszweck hinaus und das Senden personenbezogener oder sensibler Daten. Add-on-Credits sind laut `Credits` nur für den persönlichen Gebrauch bestimmt. Eine schriftliche Bestätigung des Anbieters, dass ein persönliches Abonnement einen dauerhaft laufenden selbst gehosteten Dienst trägt, liegt nicht vor.

## 10. Möglichkeiten zur späteren Messung tatsächlicher Astra-Token-Einsparungen

**Was messbar ist.** Auf Worker-Seite die Tokenfelder aus Abschnitt 6, die Credit-Felder auf Anfrage- und Sitzungsebene, das tatsächlich verwendete Modell, `isQuotaExceeded` und die Quota-Felder vor und nach dem Lauf, außerdem Wanduhrzeiten getrennt nach letztem Ergebnisbyte, Prozessende und Ende der Aufräumphase, wie in [v0.0.2](V0_0_2.md) gefordert. Auf Astra-Seite die Tokenzahl des Masters, wie in [A/B](benchmarks/AB.md) vorgesehen.

**Messkonzept.** Identischer Auftragssatz, zwei Arme: nur Astra und Astra mit Delegation. Netto-Einsparung ist die Differenz der Astra-Tokens abzüglich der Worker-Tokens, bei unveränderter Qualität nach dem Akzeptanzkriterium des jeweiligen Auftrags. Die wirtschaftliche Abnahme verlangt laut [ROADMAP](../../ROADMAP.md) mindestens 20 % belegte Netto-Einsparung, Ziel 35 %.

**Hindernisse.**

- Eine direkte Kontingentmessung für Astra ist nicht verfügbar; nach [ROADMAP](../../ROADMAP.md) bleibt der wirtschaftliche Nachweis ohne sie offen.
- Der Credit-Abgleich über die Kontostände ist in 0B.2 nicht gelungen.
- Credits und USD sind verschiedene Einheiten; eine Umrechnung ist nach Projektregel nicht zulässig. Der Vergleich muss in Credits und Token geführt werden, mit Preisen als Laufzeitquelle.
- Plankontingent verfällt am Periodenende; der Grenzkostenbegriff ist damit nicht trivial.
- Eine stille Bedienung mit Basismodellen bei erschöpftem Kontingent würde Läufe entwerten; jeder Lauf muss Modell und `isQuotaExceeded` protokollieren.

**Mindestinstrumentierung für spätere Schritte.** Je Lauf: angeforderter und tatsächlich verwendeter Modellwert, `modelUsage`-Schlüssel, Input- und Output-Tokens einschließlich Cache-Feldern, Credits auf Anfrage- und Sitzungsebene, Quota-Felder vor und nach dem Lauf, Dauer, Exit-Grund, Prüfsumme des Ergebnisses. Keine Zugangsdaten, keine personenbezogenen Daten.

## 11. Einschränkungen

1. In diesem Schritt erfolgte kein authentifizierter und kein abrechenbarer Aufruf. Alle Aussagen über das Laufzeitverhalten des SDK stammen aus Typdefinitionen, Dokumentation und früheren Messungen, nicht aus einer neuen Sitzung.
2. Die Parser-Experimente zeigen nur, ob ein Flag syntaktisch akzeptiert wird. Ob ein Wert zur Laufzeit wirkt, ist offen.
3. Die Dokumentation ist an mehreren Stellen weiter als das Artefakt (Abschnitt 3.3). Beide Stände können sich unabhängig ändern.
4. Frühere Messungen aus 0B.2 wurden zitiert, nicht wiederholt: `dontAsk`-Verweigerung, SIGKILL-Ende, fehlgeschlagener Pool-Abgleich, QEMU- und J4125-Grenzen.
5. Die Nutzungsbedingungen und die Datenschutzerklärung sind abgerufene Texte vom 13.12.2026 und können sich ändern. Die Einordnung ist keine Rechtsberatung.
6. Die Seitenliste ist nicht vollständig, weil `llms.txt` komprimiert vorlag; sie deckt die in [QUELLEN](../QUELLEN.md) genannten und die über die Navigation erreichbaren Seiten ab.
7. Die Preise und Credit-Mengen sind Beobachtungen mit Quelle und Datum, keine Konfiguration.

## 12. Offene Fragen

1. Gibt es im Konto einen Organisationsadministrator, der einen Service Account anlegen kann, und welche Berechtigungen und Ablaufzeiten sind für einen PAT wählbar?
2. Welcher Plan bestimmt die Modellverfügbarkeit, und bleibt der benötigte Modellwert dauerhaft verfügbar?
3. Reproduziert sich die `dontAsk`-Verweigerung des SDK mit dem aktuellen CLI- und SDK-Paar, und betrifft sie nur Daemon-Queries oder auch `query()`? Das braucht einen kontrollierten Aufruf und gehört in einen späteren, freigegebenen Schritt.
4. Sind `controlRequestTimeoutMs`, `sessionOpenTimeoutMs`, `setGoal` mit `creditsBudget`, `total_cost_usd` und die Daemon-Schnittstelle offiziell unterstützt? Ohne offizielle Aussage bleiben sie gesperrt.
5. Wie verhält sich ein bezahlter Plan bei erschöpftem Kontingent: Fehler oder stille Bedienung mit Basismodellen?
6. Welche Aufbewahrung gilt für Prompts und Ausgaben beim Anbieter, und werden sie für das Training verwendet? Im abgerufenen Datenschutztext steht dazu nichts.
7. Ist `--max-turns` über Versionen hinweg stabil, obwohl es in `--help` fehlt?
8. Wie wird die Auto-Upgrade-Abschaltung und die Versionsprüfung im Container dauerhaft abgesichert?
9. Welche Regel gilt für die Credit-Buchung im Ledger, wenn eine Sitzung mehrere Modellanfragen enthält und nur ein Teil erfolgreich ist?
10. Bestätigt der Anbieter schriftlich, dass ein persönliches Abonnement einen dauerhaft laufenden selbst gehosteten Dienst trägt?

## 13. GO/NO-GO für Messschritt 2

Messschritt 2 laut [v0.0.2](V0_0_2.md): „Offiziell unterstützte Schnittstelle und Versionen pinnen, Prüfsummen und Lockdateien sichern“, mit dem Nachweis „CLI-Referenz und SDK-Version pinnen, Prüfsummen sichern, Flags im angemeldeten Zustand bestätigen. Kein undokumentierter Aufruf.“

**GO für Messschritt 2, unter den Auflagen A1 bis A9.**

- Die offiziell unterstützte Schnittstelle ist identifiziert und von der undokumentierten getrennt (Abschnitt 3).
- Die zu pinnenden Artefakte sind vorhanden, erneut geprüft und stimmen mit dem aktuellen Registry-Stand überein (Abschnitt 1).
- Das Pinnen, die Prüfsummen und die Lockdatei sind lokale, umkehrbare Schritte ohne Modellaufruf und ohne Zugangsdaten.

**Auflagen.**

- **A1.** Gepinnt wird SDK 1.0.62 mit CLI 1.1.111, mit Prüfsummen für Image, CLI-Binary und SDK-Integrität. Jede Abweichung ist ein Fehler, kein Anlass für ein Update.
- **A2.** `general.enableAutoUpdate` wird auf `false` gesetzt. Die Konfiguration ist Teil des gepinnten Artefakts.
- **A3.** Die Umgebungsvariablen mit Konfigurationswirkung werden gesetzt oder geleert, insbesondere `QODER_MODEL`, `QODER_SUBAGENT_MODEL`, `QODER_PERMISSION_MODE`, `QODER_WORKING_DIR`, `QODER_CONFIG_DIR`, `QODER_MCP_LAZY`, `QODER_MEMORY` und `QODER_APPEND_SYSTEM_PROMPT`.
- **A4.** `QODER_CONFIG_DIR` zeigt auf ein privates Verzeichnis. Der Pfad für Diagnosedateien wird festgelegt oder abgeschaltet.
- **A5.** Verwendet wird nur der Schnitt aus dokumentierter CLI-Referenz und dokumentierten `query()`-Options und Query-Methoden. Die Daemon-Schnittstelle, `setGoal` mit `creditsBudget`, `fallbackModel`, `askSideQuestion`, `modelRequestPatches` und BYOK bleiben gesperrt.
- **A6.** Der Inferenzpfad ist der dokumentierte CLI-Weg mit `-p`, `--output-format json`, `--max-turns`, `--max-output-tokens`, `--permission-mode dont_ask`, `--tools ""`, `--strict-mcp-config`, `--setting-sources ""`, `--no-session-persistence` und `--max-model-request-retries 0`. Der SDK-Inferenzpfad bleibt gesperrt, solange die `dontAsk`-Verweigerung nicht in einem freigegebenen Schritt geklärt ist.
- **A7.** Budget, Wanduhr-Timeout, Modellprüfung und Abbruch liegen bei Worker MCP. Credits bleiben die Kosteneinheit; keine Umrechnung in USD; Plan- und Add-on-Pool werden getrennt geführt.
- **A8.** Die Bestätigung der Flags im angemeldeten Zustand ist ein eigener, separat freizugebender Teilschritt mit frischem, widerrufbarem Zugang und ohne abrechenbaren Modellaufruf, soweit das ohne Inferenz möglich ist. Sie ist nicht Teil des Pinnings.
- **A9.** Keine Änderung an v0.0.1, kein Adapter, kein NAS-Deployment, keine Netz- oder Routeränderung, kein Push, bestehende Messartefakte und Testvolume bleiben erhalten. Die Verbote aus Abschnitt 9 gelten unverändert.

**NO-GO für alles Übrige.** Kein undokumentierter Aufruf, keine abgeschwächten Berechtigungen, kein Fallback, kein zweiter Versuch, keine Ausweitung auf den SDK-Inferenzpfad, keine Umrechnung von Credits in USD, kein automatischer Neuversand, kein unbeaufsichtigter Betrieb, kein Hardwaretest auf der DS423+.

**Was Messschritt 2 nicht klärt.** Prozess-Overhead und Antwortlatenz (Schritt 3), Kindprozessbeendigung und Isolationsnegativtests (Schritt 4), Credit-Abrechnung mit unabhängigem Kontoabgleich (Schritt 5), den beaufsichtigten Entwicklungsversuch (Schritt 6), den unbeaufsichtigten Betrieb (Schritt 7) und den J4125-Test (Schritt 8). Die offenen Fragen 3, 5 und 9 aus Abschnitt 12 bleiben bis dahin offen.

## 14. Was dieser Schritt belegt und was nicht

**Belegt.** Die offiziell unterstützte Schnittstellenmenge und ihre Abgrenzung zu undokumentierten Funktionen; die dokumentierten Modellselektoren und ihre Fehlschlagregeln; die drei Authentifizierungswege mit ihren Grenzen für Dauerbetrieb; die dokumentierten Credit-, Token- und Usage-Felder samt Kompatibilitätsregeln; Timeout-, Abbruch- und Prozessmodell; die Einschlägigkeit der Nutzungsbedingungen; die Identität und Aktualität der zu pinnenden Artefakte.

**Nicht belegt.** Das Laufzeitverhalten des SDK in einer neuen authentifizierten Sitzung; die Wirkung der akzeptierten Flag-Werte; die tatsächliche Credit-Belastung und ihre Rückmeldung; die Verfügbarkeit eines Service Account; die Leistung auf der Zielhardware; die wirtschaftliche Einsparung gegenüber Astra.
