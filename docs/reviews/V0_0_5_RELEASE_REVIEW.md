# Worker MCP v0.0.5 · Gesamtreview und Deployment-Qualifikation

Ausgangsbasis des Gesamtreviews waren Worker MCP `dcc5609` und CK MCP `4306e28`. Der Betreiber meldet den unabhängigen Review durch GLM 5.3 Flash als abgeschlossen, ohne kritische Befunde. Die Abschlussänderungen zu H2/M4 und die Laborsimulation sind im [Paket- und Rückbauplan](../runbooks/V0_0_5_PACKAGES.md) nachvollziehbar. Der lokale Basispfad wurde mit Basalt 0.7.2, Qwen3.8-Flash-Next NVIDIA-NVFP4, einem Slot und 262.144 Kontexttokens gemessen.

**Abschluss 13.12.2026.** Die Deployment-Qualifikation ist abgeschlossen und der gesonderte
Produktionsentscheid ist erfolgt: Umschaltung im Lauf `v005-20261213-184006-c3` auf Worker
`07063f3` und CK `55fccc7`, beide Container danach laut Betreiber `healthy`, Sicherungen,
Wiederherstellungsprüfungen und die Abnahme über ChatGPT und Codex laut Betreiber
erfolgreich. Das Restrisiko aus Abschnitt „Einschränkung der Vollständigkeitsprüfung“ wird
bewusst getragen: delegiert werden abgrenzbare Entwürfe und Analysen, deren fachliche
Vollständigkeit das Master-Modell vor einer Übernahme prüft. Als Betriebsgrenze ist für
verwaltete Clients konservativ 2.000 Ausgabetokens und 30 Sekunden ausdrücklich zu setzen.
Die Punkte 1 bis 3 der Deployment-Qualifikation unten sind damit abgearbeitet; offen bleiben
Provider-Capability-Vertrag und Behandlung des Basalt-Abbruchs in v0.0.6.
[Umschaltung und Rückweg](../../DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

## Einschränkung der Vollständigkeitsprüfung

Basalt 0.7.2 kann bei Chat Completions einen regulären Abschluss und einen internen Abbruch als `finish_reason=stop` ausgeben. Im kontrollierten SSE-Versuch mit einem eigenen Auftrag protokollierte Basalt nach 26 generierten Tokens `end=cancelled`, während die API HTTP 200, `stop` und `[DONE]` zurückgab. Streaming und nicht-streamende Chat Completions verwenden den gleichen Mapper für den Abschlussgrund. Die Laufzeitbeobachtung stammt aus SSE.

Der Worker erkennt ein gemeldetes `length` und weist syntaktisch ungültiges JSON ab. Ein `stop` allein beweist weder das Ende der Generierung noch die inhaltliche Vollständigkeit. Ein zufällig parsebarer JSON-Präfix oder plausibel wirkender Teiltext kann als vollständig erscheinen. Auch intaktes JSON muss auf die fachlich erwarteten Einträge geprüft werden.

Der Basalt-Abbruch und der generische Vertrag für Provider-Fähigkeiten werden in v0.0.6 behandelt. v0.0.5 enthält dafür keinen Engine-Workaround. Die separate Produktionsfreigabe muss das verbleibende Risiko ausdrücklich erfassen, die zugelassenen Aufgaben nennen und festhalten, welche nachgelagerte fachliche Prüfung der Betreiber voraussetzt. [Roadmap](../../ROADMAP.md)

## Vorläufige Profile aus 24 Läufen

Phase 2 verglich je eine synthetische Aufgabe für Testentwurf, Loganalyse und Review mit vier Reasoning-Stufen und 2.000 beziehungsweise 4.096 Gesamtausgabetokens. 19 von 24 Antworten waren syntaktisch gültiges JSON. Die fünf ungültigen Antworten kamen alle von `low` und lagen unter 1.150 Tokens. Alle sechs Antworten je `minimal`, `medium` und `high` waren parsebar. 27.273 Gesamtausgabetokens enthielten 21.269 gemeldete Reasoning-Tokens, also 78 % aggregiert über genau diese Stichprobe. `minimal` hatte in diesen Läufen kein gemeldetes Reasoning. Der Gesamtanteil ist keine Vorhersage je Modus oder Aufgabe.

| Aufgabentyp | Vorläufige Stufe | Vorläufige Einstellung für die damals gemessene kleine Aufgabe | Beobachtung |
| --- | --- | --- | --- |
| Testentwurf | `medium` | explizit 2.000 / 30 s | Jeweils 8 von 8 Sollwerten. `minimal` eignet sich für kurze, mechanisch prüfbare Fälle. |
| Loganalyse | `medium` | explizit 2.000 / 25 s | Vollständige Ursachen-, Trigger- und Idempotenzbewertung in beiden Armen. |
| Code-Review | `high` | explizit 2.000 / 30 s | Fünf von fünf Fehlerklassen. Für mehr Umfang zunächst größeres Budget und eigene Frist wählen. |

`low` ist anhand dieser Stichprobe kein empfohlener JSON-Standard. Die kleinen Einstellungen dienen dem bewussten Auftrag mit kleinem Umfang. Der vorgesehene allgemeine Standard ist 8.192. Ein größeres Fenster ist kein Grund, den Reasoning-Aufwand oder die Frist bei jeder kurzen Aufgabe zu erhöhen.

## Budgetziel und Grenzen

| Einstellung | Ziel für v0.0.5 | Stand im geprüften Code |
| --- | --- | --- |
| Standard für lokale Delegation | 8.192 Gesamtausgabetokens einschließlich Reasoning | Der lokale Worker veröffentlicht standardmäßig 8.192. CK verwendet den gültigen Schema-Default für Discovery und Dispatch. Für ältere Worker ohne gültigen Wert bleibt der Rückfall auf 2.000 innerhalb der bekannten Obergrenze. |
| Umfangreiche Aufgaben | bis 16.384 | Beide Obergrenzen auf 16.384 konfigurieren. CK verhandelt den kleineren bekannten Höchstwert und weist explizite größere Aufträge ab. |
| Kurze Aufgaben | kleinere Limits, etwa 2.000 oder 4.096 | Explizit wählbar. |
| Perspektive | 32.768 und 65.536 | Heute durch beide Dienste auf 16.384 begrenzt. Vor einer Anhebung Provider-Kontext, tatsächliche Gesamtausgabe, Antwortgrößen, Speicher, Laufzeiten und Client-/Proxy-Transport separat belegen. |

Der lokale, nicht metrierte Provider führt den Verbrauch im Ledger aus den gemeldeten Werten und erzeugt bei deklarierter Null keine USD-Kostenreservierung. Token-, Kontext-, Zeit-, Größen- und Ratenlimits bleiben wirksam. Die Konfigurationsvalidierung erwartet weiterhin positive allgemeine USD-Werte. Diese Vorgabe ist keine Kostenbremse auf dem lokalen Nullkostenpfad. USD- und Credit-Abrechnung, Preisgrenzen, Datenschutz- und Cloud-Freigaben werden separat beibehalten. Aus einem höheren lokalen Limit folgt keine Erhöhung der freigegebenen Cloud-Budgets.

Für schwere Aufgaben verwenden Worker-Auftragsfrist, Provider-Call-Deadline, Gateway-Deadline und Client-/Proxy-Frist abgestimmte Werte. Die Gateway-Frist muss zusätzlich Verbindungsaufbau und Antworttransport aufnehmen. Der lokale Durchsatz und die vermessene Warteschlange bestimmen die Freigabe je Engine. Die Laborwerte sind kein Produktionsstandard.

## Nachmessung mit größeren Coding-Aufträgen

Zwei feste synthetische Aufgaben wurden vor der H2-/M4-Korrektur über die isolierte CK-OAuth-/MCP-Anwendung, einen lokalen Worker mit eigenem Ledger und den laufenden Basalt geprüft: eine Python-Implementierung für einen Ereignisprojektor samt Tests sowie ein portabler JSON-Referenzkatalog mit 168 vollständig aufgelisteten Fällen. In der Vergleichsmatrix blieb der Effort `high` und das gewünschte Budget wurde über CK jeweils ausdrücklich gesetzt. Worker und CK nutzten 240 s Auftragsgrenze und 270 s Gateway-Deadline. Der damalige CK-Stand meldete beim Weglassen des Budgets noch 2.000. Die Abschlussqualifikation prüft die geänderte Default-Übernahme mit einem isolierten Stub.

| Aufgabe | Effort | Budget | Input | Gesamtausgabe | Reasoning | Zeit über CK | Ergebnis |
| --- | --- | ---: | ---: | ---: | ---: | ---: | --- |
| Projektor und Tests | `high` | 8.192 | 492 | 8.192 | 6.143 | 52,8 s | `length`, kein Teilinhalt ausgeliefert |
| Projektor und Tests | `high` | 16.384 | 492 | 16.295 | 12.287 | 103,5 s | `stop`, gültiges JSON mit Quellcode und Tests |
| JSON-Referenzkatalog | `high` | 8.192 | 314 | 8.192 | 6.143 | 37,5 s | `length`, kein Teilinhalt ausgeliefert |
| JSON-Referenzkatalog | `high` | 16.384 | 314 | 16.384 | 12.287 | 71,2 s | `length`, kein Teilinhalt ausgeliefert |
| Projektor und Tests | `minimal` | 8.192 | 456 | 3.228 | 0 | 20,6 s | `stop`, gültiges JSON mit Quellcode und Tests |
| JSON-Referenzkatalog | `minimal` | 16.384 | 278 | 6.838 | 0 | 24,6 s | `stop`, alle 168 Referenzfälle stimmen exakt |

Der vollständige Projektor bestand nach Sichtprüfung 25 mitgelieferte Tests. Eine unabhängige Prüfung mit 67 gültigen und 18 ungültigen Fällen fand einen Vertragsfehler: Ein nicht hashbarer Ereignistyp erzeugt `TypeError` statt `ValueError`. Das JSON- und Transportergebnis ist damit brauchbar für einen Review, die generierte Implementierung braucht vor einer Übernahme eine Korrektur. Der erfolgreiche 16K-Arm benötigte mehr als 100 s und belegt, dass eine 60-s-Frist für vergleichbare Aufgaben zu kurz ist.

Die beiden gezielten Vergleichsläufe mit `minimal` schlossen die zuvor abgeschnittenen Aufgaben ab. Der 8K-Projektor bestand dieselben 85 unabhängigen Prüfungen. Einer seiner 21 mitgelieferten Tests erwartete allerdings fälschlich einen Versand ohne Reservierung. Der Katalog lieferte 168 von 168 korrekten Fällen in der geforderten Reihenfolge. Die 6.838 tatsächlich erzeugten Tokens stammen aus dem 16K-Arm. Einen 8K-Katalog mit `minimal` gab es in dieser Messung nicht.

Die drei isolierten Ledger verbuchten insgesamt sechs lokale Einzelversuche und null USD-Reservierungszeilen bei einem konfigurierten USD-Rahmen von 0,000001 USD pro Auftrag und Monat. Alle drei meldeten `integrity_check=ok`. Die größte erfolgreich über CK übertragene Nutzantwort umfasste 21.810 Bytes. Das ist keine Aussage über die Grenzen des produktiven Transports. Die Befunde stützen 8.192 als Standardfenster und 16.384 als erweiterte Wahl. Für überwiegend mechanische Ausgabe kann ein niedrigerer Effort wirksamer sein als mehr Gesamtausgabetokens. Für entsprechend schwere Aufgaben sind 90 s bei 8K und 180 s bei 16K vorläufige Laborstartwerte auf dieser Engine; die äußere Gateway- und Client-Frist braucht zusätzliche Reserve.

## Übergabe an den unabhängigen Reviewer

- Die Änderungen seit dem bisherigen Produktionsstand prüfen, besonders Ergebnisstatus gegen Providerstatus, gemeldete Usage bei Qualitätsfehlern, Duplikatschutz und den Unterschied zwischen Gateway- und Provider-Versand. Einen bereits verbuchten Auftrag mit gleicher ID und einen geänderten Effort mit gleicher ID nachstellen. Keine zweite Inferenz.
- Tool-Discovery und tatsächliche Validierung für die vier CK-/Worker-Versionskombinationen prüfen. Den abweichenden CK-Default als eigenen Entscheidpunkt behandeln. Ein ausdrücklich gesetztes 8K-/16K-Budget darf weder heruntergeregelt noch automatisch wiederholt werden. Die lokale Nullkostenroute und die unveränderten Cloud-/Credit-Grenzen separat prüfen.
- Das bekannte `stop`-Restrisiko gegen die vorgesehenen Nutzungsszenarien prüfen. Der Reviewer beurteilt die veröffentlichte Aussagekraft von `complete` und die Kriterien für die später getrennte Produktionsentscheidung. Ein Engine-Umbau gehört hier nicht zum Reviewauftrag.

## Deployment-Qualifikation vor einer Freigabe

1. Über einen autorisierten Lesezugang laufende NAS-Images und Revisionen, Worker-/CK-Grenzen, DSM-Proxy-Fristen und Tool-Discovery erfassen. Nur freigegebene Konfigurationsfelder ausgeben. Effektive Produktionswerte für die ganze Kette liegen noch nicht vor.
2. Isoliert denselben freizugebenden Stand mit eigenem Ledger, eigener Konfiguration und Testidentitäten prüfen. 8K und 16K durch Gateway, Proxy und Zielclient messen. Größenobergrenzen mit serialisiertem Ergebnis samt Escaping prüfen und Fristen oberhalb von 60 s für ChatGPT und Codex getrennt nachweisen. Die zuvor gemessene lokale CK-Größe beweist den Produktionspfad nicht.
3. Die [Deployment-Abnahme und den Rückbau](../../DEPLOYMENT.md#update-in-zwölf-schritten) mit getrenntem Sicherungs-/Restore-Nachweis und ohne Produktionsumschaltung vorbereiten. Offene Abweichungen sowie den weiterhin mehrdeutigen Abschlussgrund für den Betreiber festhalten. Erst eine gesonderte Freigabe bestimmt, ob und für welche Aufgaben der fragliche Stand produktiv eingesetzt wird.
