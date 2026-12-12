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

## B · Nur vorbereitet, Freigabe ausstehend

Empfehlung für die erste **namentlich überprüfbare** Einzelinferenz ist Qwen3.8-Flash (qfmodel), sofern der Katalog unmittelbar davor weiterhin 0,04× und die aktive Aktion bestätigt. Das sind 60 % weniger als der MiMo-Faktor bei sonst identischer Bemessung. MiMo-V2.6-Pro (xmodel, 0,10×) bleibt bevorzugte Alternative nach der Aktion. Keine automatische Umschaltung. Efficient ist der günstigste Eintrag, aber keine belegte feste Modellidentität. Eine kostenlose Antwort würde zudem keine Credit-Abbuchung qualifizieren.

Der erste Test prüft eine kurze Addition. Kein Nachweis der Eignung für Codegenerierung. [Einzelprobe](../../poc/qoder-once.mjs) in einem frischen, isolierten Prozess mit --thinking disabled, leerer Toolliste, strikter leerer MCP-Konfiguration, keine Sitzungsfortsetzung oder Persistenz, null Modell-Retries, eine Runde, maximal 32 Ausgabetokens. CLI-Zeitlimit 15 s. Ergebnis, tatsächliche Modell-ID, Toolfreiheit und Abrechnung unabhängig prüfen. Der [bisherige Aufbau](PHASE_0B2_RESULTS.md) bleibt maßgeblich.

Die bisherige Probe bricht bei Zusatzguthaben absichtlich ab. 91 Zusatzcredits sind vorhanden. Diese weder ausgeben, um die Prüfung zu umgehen, noch als Planverbrauch zählen. Für diesen einen Versuch ist eine gesondert zu genehmigende Option vorbereitet, die vorhandene Plan- **und** Zusatzcredits zulässt und beide Differenzen getrennt erfasst. [Qoder](https://docs.qoder.com/Credits) priorisiert das früher verfallende Guthaben. Ein reiner Add-on-Abzug belegt keine Nutzung des Planpools.

Nur nach expliziter Freigabe für beide vorhandenen Pools, manuellem Ausschluss von Zusatzkosten und bestätigter Isolation lautet der Aufruf innerhalb des Testcontainers mit manuell über stdin zugeführtem PAT:

```sh
node /opt/qoder-once.mjs once --approved-once-both-included-pools qfmodel
```

Der Befehl setzt die Bereitstellung des Skripts unter /opt im Wegwerfcontainer voraus. Der A/C-Starter bietet bewusst keinen B-Modus. Kein Test B durchgeführt. 6 Credits pro Einzelauftrag und 20 insgesamt sind Planwerte. Weder der Faktor noch das Tokenlimit deckeln den Verbrauch garantiert. Von rechnerisch 1.091 vorhandenen Credits könnten bei fehlender wirksamer Begrenzung bis zu 1.071 über dem 20er-Rahmen exponiert sein. Dies ist ein Risikoszenario, keine Verbrauchsprognose. Keine automatische Nachladung, keine Pay-as-you-go-Freigabe. Bei unbekannter Buchung stoppen.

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
