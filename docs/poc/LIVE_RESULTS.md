# Live-Qualifikation · 12.12.2026

## A · Qoder Lite

Der authentifizierte Abruf mittels [Discovery](../../poc/discovery.mjs) und SDK 1.0.62 dauerte einschließlich CLI-Vergleich und Shutdown 14,996 s. Eine vollständige SDK-Messung, keine Inferenz. Alle 16 gelieferten Systemeinträge waren aktiviert. Die Faktoren sind Account-Metadaten zum Abrufzeitpunkt. Ein Faktor gibt keine absolute Anzahl Credits pro Anfrage vor.

| Pool | Gesamt | Verbraucht | Verbleibend vorher und nachher |
| --- | ---: | ---: | ---: |
| Plan | 1.000 | 0 | 1.000 |
| Zusatz | 1.100 | 1.009 | 91 |
| Summe | 2.100 | 1.009 | 1.091 |

Beobachtete Differenz 0 Credits, isQuotaExceeded=false. Das SDK meldete zusätzlich totalUsagePercentage=33. Dieser Wert lässt sich aus den beiden Pools nicht direkt rekonstruieren. Keine Hochrechnung. expiresAt=1799856000000 entspricht 13.01.2027, 17 Uhr in Wien. Das Feld gilt für den Usage-Datensatz. Einzelne Verfallsdaten der Zusatzpakete sind damit nicht belegt.

| Modell | ID | Faktor | Reasoning | Standard | Aus möglich | Max. Input | Hinweise |
| --- | --- | ---: | --- | --- | --- | ---: | --- |
| Auto | `auto` | 0,3× | – | – | – | 200.000 | C4 |
| Efficient | `efficient` | 0× | – | – | – | 200.000 | kostenlos, ursprünglich 0,1×, C4 |
| Qwen4-Max | `qmodel_latest` | 0,4× | xhigh, high, low | high | ja | 1.000.000 | enterprise-safety |
| Qwen3.8-Max | `qmodel_38max` | 0,2× | xhigh, low, medium | medium | ja | 180.000 | Aktion aktiv, enterprise-safety |
| Qwen3.8-Flash | `qfmodel` | 0,04× | xhigh, low, medium | medium | ja | 180.000 | Aktion aktiv, enterprise-safety |
| MiniMax-M4 | `mmodel_latest` | 0,16× | xhigh, high, low, max, medium | xhigh | – | 180.000 | ursprünglich 0,2×, new, C4 |
| Step-5 | `jmodel` | 0,18× | xhigh, high, max, low, medium | xhigh | ja | 1.000.000 | ursprünglich 0,3×, new, C4 |
| Kimi-K3.1-Pro | `kmodel_latest` | 1× | high, low, max | high | – | 180.000 | C4 |
| Kimi-K2.8-Preview | `kmodel` | 0,8× | high, low, max | high | – | 200.000 | retiring, C4 |
| GLM-5.4 | `gmodel_latest` | 0,8× | high, low, max | high | – | 180.000 | new, C4 |
| GLM-5.3 | `gmodel` | 0,8× | high, low, max | high | – | 180.000 | C4 |
| GLM-5.3-Flash | `gfmodel` | 0,1× | high, max | max | – | 1.000.000 | C4 |
| DeepSeek-V4-Pro | `dmodel` | 0,5× | high, max | max | ja | 1.000.000 | C4 |
| DeepSeek-Flash | `dfmodel` | 0,1× | high, max, low | high | ja | 1.000.000 | C4 |
| MiniMax-M3.1-Flash | `mmodel` | 0,1× | xhigh, high, low, max, medium | xhigh | – | 180.000 | C4 |
| MiMo-V2.6-Pro | `xmodel` | 0,1× | high, low, medium | medium | ja | 1.000.000 | new, C4 |

Strich bedeutet nicht gemeldet. Die canonical IDs stimmten mit den Auswahlwerten überein. Kein explizites Output-Limit gemeldet. C4 bedeutet für diesen Snapshot die Strategie C4 mit enabled=false und codeSafeModelReason. Bei den drei Qwen-Einträgen war enterprise-safety aktiviert. Diese Strategien sind von der generellen Account-Freischaltung getrennt. Keine Freigabe für vertrauliche Daten ableiten.

Qwen3.8-Max und Qwen3.8-Flash meldeten 60 % Off-Peak-Rabatt von 22 bis 08 Uhr in Asia/Singapore, am Messtag 15 bis 01 Uhr in Wien. Den gemeldeten Faktor nicht erneut rabattieren. Kein Enddatum belegt. Bei Efficient sind isFree=true und das Tag free gesetzt. Die feste Identität des darunter genutzten Modells ist offen.

**CLI-Vergleich** — Der erste Aufruf --list-models mit JSON-Ausgabe endete ohne auswertbare JSON-Modellliste. Keine SDK-ID war im ersten stdout-Abgleich eindeutig erkennbar. Daraus folgt kein Ausschluss eines Modells in der CLI. Beim zweiten Abruf ohne JSON-Option ergab der normalisierte Textvergleich für alle 16 SDK-Einträge einen Treffer über Anzeigename oder ID. Das SDK lieferte unveränderte Modellfelder. Kein erkennbarer fehlender SDK-Eintrag, aber keine unabhängige Bestätigung der exakten CLI-IDs, zusätzlicher CLI-Modelle oder sämtlicher Reasoning-Stufen. Der zweite Durchlauf dauerte 14,719 s. Beide Vorher-/Nachherstände waren identisch. 2 von 2 Katalogabfragen erfolgreich. Keine Qoder-Inferenz.

## B · Ein beaufsichtigter Versuch am 12.12.2026

**Fachlich richtig, Kostenabgleich nicht bestanden.** Die einmalige Freigabe umfasste beide vorhandenen Pools und das Risiko höherer Nutzung ohne Zusatzkäufe. Sie ist verbraucht. Keine Wiederholung. [Bereinigtes Messprotokoll](test-b.json) · [Providerentscheidung](PHASE_0B4.md).

Unmittelbar vor Versand lieferte der Live-Katalog Qwen3.8-Flash als aktiviertes Systemmodell qfmodel mit deaktivierbarem Thinking, aktiver Aktion und dem niedrigsten positiven Faktor der zugelassenen Kandidaten (0,04×). Kein hart codiertes Rabattfenster. Eine feste ID war gefordert, daher keine Auswahl von Auto oder Efficient. Kein automatischer Wechsel zu MiMo.

Der [Starter](../../poc/live.py) verwendete den isolierten Qoder-Pfad aus Test A. TLS-Test, kein Default-Route-Eintrag, keine allgemeine externe DNS-Auflösung, keine Host-Mounts. SDK 1.0.62 las Katalog und Kontingente. Eine separate native CLI 1.1.111 erhielt genau einen synthetischen Auftrag zur Addition 2 + 3. Optionen der [Einzelprobe](../../poc/qoder-once.mjs) waren Thinking aus, 32 Output-Tokens, leere Tools, strikte leere MCP-Konfiguration, keine Sitzungspersistenz, keine Modell-Retries, eine Runde und 15 s CLI-Frist. Kein Fallback im Starter.

| Beobachtung | Messwert |
| --- | --- |
| Ausgabe und Modell | Exakt `{"sum":5}` gemäß Strukturprüfung. modelUsage enthält ausschließlich qfmodel. |
| Aktivität | Eine CLI-Ausführung, eine gemeldete Runde, null Websuchen. Keine weitere Inferenz gestartet. |
| Input und Output | Beide ausgewerteten Modellfelder meldeten 0. Trotz sichtbarer Antwort keine belastbare Tokenzahl. Tatsächliche Einhaltung des 32er-Limits dadurch nicht separat nachweisbar. |
| Planpool | Vorher 1.000 verfügbar und 0 genutzt. Nachher identisch. Beobachtetes Delta 0. |
| Zusatzpool | Vorher 91 verfügbar und 1.009 genutzt. Nachher identisch. Beobachtetes Delta 0. |
| Sitzung | 0,013192571428571427 Credits laut CLI. Nachträgliche oder gerundete Poolanzeige denkbar, Ursache unbekannt. Kein Nachweis, welcher Pool belastet wurde. |
| Zeit | CLI-interne duration_ms 1.304 ms. Vom Start bis zum CLI-Prozessende 14.839 ms, nur 161 ms Reserve. Gesamte Node-Probe 21.173 ms einschließlich Vorprüfung und Daemon-Stopp. |
| Ressourcen | Container vor CLI 170,86 MiB, Spitze 307,24 MiB von 512 MiB laut cgroup einschließlich Dateicache. CPU-Zeit 2.093 ms, kein OOM-Kill. Ohne Netzweiterleiter und Go-Core. |
| Prozessende | CLI Exit 0, kein Signal. Nach dem Aufruf keine gelistete Sitzung. SDK-Daemon nach 4.019 ms per SIGKILL gestoppt, keine direkten Kinder übrig. |

Die unmittelbar anschließende Usage-Abfrage ergab keine passende Differenz. Der Test stoppte deshalb in reconcile, vor der abschließenden verify-Stufe. Der Python-Starter meldete für die Ausgabe des Messprotokolls Exit 0 und übernahm den Fehlerstatus des inneren Prüfers nicht. Maßgeblich ist das gemeldete Stadium. Der Starter reicht den inneren Fehlerstatus seit der anschließenden Korrektur weiter. Diese Änderung wurde nur offline geprüft. Kein Beleg für kostenlose Nutzung, einen fehlerfreien Graceful Shutdown oder die Abwesenheit sämtlicher interner Modellaufrufe. Das schmale Protokoll erfasst keine vollständige Toolspur. Kein Nachkauf oder Upgrade durch den Test.

## C · Genau eine Inferenz, Abgleich offen

Der [Teststarter](../../poc/live.py) verwendet getrennte Wegwerfnetze. Kein Host-Workspace, kein produktiver Schlüssel, kein veröffentlichtes Portmapping. Der Testcontainer hat keine Standardroute. Ein kurzlebiger TCP-Weiterleiter je erlaubtem Ziel verbindet nur zum vorher aufgelösten öffentlichen Ziel auf Port 443. TLS endet beim Provider. Für A wurden api.qoder.sh und api.qoder.com zugelassen, für C nur openrouter.ai. Der netzinterne DNS-Test blockierte example.com. Die Eingabe erfolgte lokal maskiert über stdin. Keine Ablage von Schlüsseln in Git oder Docker-Logs. Temporäre Container und Netze nach den Läufen entfernt.

Die authentifizierten Vorprüfungen stoppten bei 1 USD Limit und später bei 0,08 USD ohne Ablaufzeit vor dem POST. Erst der neue unbenutzte Inferenzschlüssel mit 0,08 USD Rest, gültiger Ablaufzeit, ohne Reset und mit ausreichendem wirksamen Budget bestand. [Öffentliche Modellliste](https://openrouter.ai/api/v1/models) und [ZDR-Liste](https://openrouter.ai/api/v1/endpoints/zdr) lieferten im isolierten Aufbau HTTP 200. Azure meldete safety_retention=false. Vor Versand nochmals geprüft, da [ZDR allein Ausnahmen erlauben kann](https://openrouter.ai/docs/guides/routing/provider-selection).

| Messwert | Ergebnis |
| --- | --- |
| Modell und bestätigter Provider | openai/gpt-4.1-nano über Azure, ausschließlich azure |
| Parameter | zdr=true, data_collection=deny, allow_fallbacks=false, require_parameters=true, höchstens 32 Completion-Tokens |
| Aufgabe | 2 + 3 als JSON, keine Tools |
| Ergebnis | `{"sum":5}`, reguläres Ende |
| Inferenzdauer | 1.632 ms für HTTP-Anfrage und Antwort einschließlich JSON-Auswertung, ohne Vorprüfungen |
| Verbrauch | 24 Input, 6 Output, 30 Tokens insgesamt |
| Gemeldete Kosten | 0,0000048 USD. Gegenrechnung zu den beobachteten Preisen 24 × 0,10 / 1.000.000 + 6 × 0,40 / 1.000.000. |
| Schlüsselabgleich | Vorher 0, unmittelbar nachher 0, nachgelagertes separates GET /key ebenfalls usage=0 und limit_remaining=0,08 USD. |
| Zuverlässigkeit | 1 von 1 Inferenzantworten korrekt. Kein weiterer POST, kein Retry. Keine belastbare Aussage über Serienbetrieb. |

Der [Prüfer](../../poc/probe.mjs) meldete wegen des fehlenden Schlüssel-Deltas ok=false. Die Antwort war fachlich korrekt. usage.cost als Verbrauch ansetzen und nicht als kostenlos buchen. Ob Rundung oder Nachlauf den Unterschied erklärt, ist offen. Keine weitere Inferenz zum Abgleich. Testschlüssel nach Gebrauch widerrufen.

**Empfehlung** — OpenRouter ist der erste praktisch bestätigte Inferenzpfad für v0.0.1. Vor automatisierter Nutzung Abrechnungsdifferenz klären und ungeklärte Reservierungen beibehalten. Qoder bleibt wirtschaftlich bevorzugt, sobald eine feste, nachweisbar kontrollierbare Route qualifiziert ist. Keine Produktionsfreigabe. Kein Nachweis der Astra-Kontingentersparnis.
