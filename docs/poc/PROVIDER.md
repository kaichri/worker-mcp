# Phase 0B · Vier getrennte Prüfungen

**Phase 0B abgeschlossen.** [Messwerte A bis C](LIVE_RESULTS.md) und [Entscheidung](PHASE_0B4.md). Der folgende Prüfplan dokumentiert die ursprünglichen Ziele. Keine weiteren Inferenzaufrufe freigegeben. Keine Ausnahme vom Budget ohne ausdrückliche Risikoannahme für den beaufsichtigten Einzelfall. Keine Produktionsausnahme. Testzugänge, Live-Kosten und NAS-Arbeiten separat freigeben. Ein blockierter Pfad hält den anderen nicht auf. [Quellen](../QUELLEN.md) · [Entscheidungen](../reviews/PHASE_0A_REVIEW_RESOLUTION.md).

## Budgetvorschlag für die gesamte Phase

| Pfad | Beantragtes Maximum | Aufteilung einschließlich Fehlversuchen |
| --- | --- | --- |
| 0B.1 und 0B.4 | 0 USD und 0 Credits | Dokumentation, lokale Stubs und Auswertung vorhandener Ergebnisse |
| 0B.2 Qoder | 20 vorhandene Lite-Credits, 0 USD Zusatzkosten | Bis 2 für Start und Discovery, bis 18 für höchstens drei serielle Inferenzaufträge mit je höchstens 6 Credits |
| 0B.3 OpenRouter | 0,25 USD | Kostenlose Metadaten, höchstens drei serielle Inferenzaufträge zu je maximal 0,08 USD, 0,01 USD bleibt ungenutzt |

Das sind vorgeschlagene Freigabegrenzen, keine Preisprognosen oder Zusagen des Anbieters. **Keine weiteren Aufrufe freigegeben.** Keine Umbuchung, Nachkäufe, Overage, automatische Aufladung oder stillen Wiederholungen. Vorab technisch belegte Begrenzung je Schritt und für die Gesamtexposition einschließlich Nebenaufrufen, verzögerter Abrechnung und Reset verlangen. Fehlt diese, nur offline prüfen und die Lücke dokumentieren. Lokaler Zähler, vergangene Messwerte und ein nachträglicher Abbruch allein genügen nicht. Keine Abhängigkeit von schon bezahltem größeren Restpool als vermeintlichem Testlimit.

Jeder Versuch reserviert vor Versand, genau ein Auftrag gleichzeitig. Vor dem nächsten Versuch Verbrauch abgleichen. Bei unbekannter Buchung, Modellwechsel, Zusatzanfrage, unerwartetem Zugriff oder Fristablauf sofort stoppen, offene Reservierung halten und Betreiber informieren. Fehler, Parallelität und Grenzüberschreitung mit Attrappen testen. Keine realen Quoten leeren.

## 0B.1 · Kostenlose Vorprüfungen

Je Zeile Version, Beleg und Ergebnis bestanden / offen / gesperrt erfassen.

1. SDK-, CLI- und Linux-AMD64-Artefakte, Prüfsummen, Lizenz, Runtime, libc und erforderliche Schreiborte abgleichen. Versionierte Optionen gegen [Sicherheitsprofil](../../SECURITY.md) und CLI-Hilfe prüfen. Fehlende Entsprechungen ausdrücklich markieren.
2. Betreiber dokumentiert getrennt die Zulässigkeit des persönlichen Tests und eines 24/7-Dienstes, Datenempfänger, PAT-Grenzen, Opt-out und Ausschluss von Zusatzkosten. Keine Kontoanmeldung durch den Agenten. Keine Annahme kostenloser Session-Eröffnung. Katalog-, Model-Policy- und Usage-Felder mit Fixtures abgleichen.
3. Containeranforderungen auf Papier und anhand vorhandener lokaler Testmöglichkeiten prüfen. Non-Root, read-only, tmpfs, isolierte Identitäten, ausgehende Zielbeschränkung und Prozessende müssen testbar sein. Keine produktive Netzänderung. Fehlende Testumgebung als offen führen.
4. Codex-Version und Unterstützung für Remote-MCP über Streamable HTTP, TLS, Bearer und OAuth dokumentieren. Mit kostenlosem lokalem Testserver und synthetischer Identität ohne Modellaufruf Versionsaushandlung, tools/list, worker_execute-Stub, 401 ohne gültiges Token, 403 bei falschem Scope oder Origin, gültigen nichtbrowserbasierten Client ohne Origin, Rotation, Widerruf, Client-Limit und Wiederverbindung nach Testproxy-Neustart nachweisen. Ablehnungen verursachen null Provideraufrufe. Falls nur mit kostenpflichtigem Turn möglich, offen lassen. Keine automatische Bridge oder Änderung des Primärclients.

**Abschluss** — je Provider begründete Entscheidung über den isolierten Test. Fehlende Codex-Kompatibilität blockiert dessen MVP-Abnahme, nicht die getrennte Providerprüfung.

## 0B.2 · Qoder in Wegwerfumgebung

**Vor erstem Netzaufruf** — Nur synthetische Daten, kein Host-Workspace, kein produktiver Mount, keine echten Core-Secrets. Separater widerrufbarer Testzugang für den freigegebenen Account erst nach Offline-Abnahme. Kein konkurrierender Kontoverbrauch. Testdaten bei Erfolg und Abbruch verwerfen.

| Reihenfolge | Prüfung | Erwarteter Beleg |
| --- | --- | --- |
| A · offline | Native CLI und bevorzugtes TS-SDK mit gepinnter CLI getrennt prüfen. Präparierte Konfiguration und simulierte Erweiterung gegen [Sicherheitsprofil](../../SECURITY.md) testen. | Null aktive Werkzeuge oder Hooks, keine Session-Reste, keine fremden Daten oder Netzziele erreichbar. Prozessbaum und Rechte unabhängig beobachten. Ohne Beleg kein Live-Zugang. |
| B · Start | Kontostand unabhängig vor Start dokumentieren. Sitzung ohne Nutzprompt, getAvailableModels() und getUsageInfo() nur im reservierten Rahmen. Katalog gegen Account-Anzeige abgleichen. | Keine versteckte Inferenz. Bei nicht unterstützter Methode nur versionsbelegten Alternativkatalog zulassen. Fehlendes isEnabled, Tarif, Reset oder Pool unbekannt lassen. Keine automatische Freigabe bei Teilantwort. |
| C · Modell | Festes qualifiziertes Modell, begrenzte Eingabe und Ausgabe. Erstes Beispiel verlangt nur ein JSON-Objekt mit sum = 5. Weitere gemeinsame Fälle sind Testentwurf für eine leere Liste und Extraktion einer synthetischen Fehler-ID. | Struktur, fachliche Rubrik, angeforderte, bestätigte und abgerechnete ID stimmen. Keine internen Zusatzaufrufe. resolveModel optional offline mit erlaubter ID, fremdem Zweck, unbekannter ID und Timeout testen. Kein auto-Fallback. |
| D · Abrechnung | Für jeden Auftrag Modellereignisse einschließlich Utility-Aufrufen zählen. message.message.usage mit result.total_credits, result.modelUsage und unabhängigen Account-Deltas abgleichen. | Kumulative Werte nicht addieren. Abzug eindeutig Lite zugeordnet, keine Zusatzkosten. Gratisaktion und Null-Delta reichen nicht. Zwei Modell-Tiers zunächst als Fixture auseinanderhalten. |
| E · Fehler | Mit Stubs leeren Pool, ungültigen PAT, 429, ungültiges JSON, CLI-Absturz, versteckten zweiten Request, Timeout nach Versand, Abbruch und zwei Anfragen um einen Restplatz simulieren. | Korrekte Sperre, nur eine Reservierung beim letzten Platz. AbortController und Prozessgruppe beenden lokale Arbeit binnen 5 s. Remote-Abrechnung bleibt bis zum Nachweis offen. |
| F · Betrieb | CPU, Peak-RAM, Laufzeit, Dateireste und Prozessende pro Variante messen. Start ohne TTY und PC-Login. | Kleinste sichere Variante festhalten. Bei gemeinsamem Container mit nachgewiesener Lücke Aufwand einer isolierten Alternative dokumentieren. Keine automatische Sidecar-Entscheidung. |

CLI allein genügt nur bei gleichwertigen Nachweisen. TS-Adapter nur bei Zusatznutzen über begrenzte stdin/stdout-Nachrichten mit Request-ID und Deadline. Keine eigene Modellwahl. Keine neue öffentliche API.

## 0B.3 · OpenRouter unabhängig von Qoder

1. Qoder samt Runtime und Zugang vollständig ausschließen. Eigener kurzlebiger Inferenzschlüssel mit endlichem, auf das Testbudget begrenztem Limit ohne Reset im Testfenster. GET /api/v1/key vor jedem Versuch. is_management_key muss falsch sein. limit und limit_remaining numerisch und wirksam, Workspace- und Guardrail-Regeln einschließlich effective_budget.remaining_usd berücksichtigen. Unbekannte wirksame Grenze sperrt. Ist eine optionale Schicht nachweislich inaktiv, entfällt nur diese. GET /api/v1/credits höchstens separat durch berechtigten Betreiber. Keine Management-Rechte im Worker.
2. GET /api/v1/models für Kontext, Preise und Fähigkeiten. Feste ID und genau ein zulässiger Endanbieter über provider.only, allow_fallbacks=false, require_parameters=true, data_collection=deny, bei Bedarf zdr=true und max_price für relevante Preisarten. Preis je Einheit ersetzt kein Gesamtlimit. Input, Output, Reasoning und Zuschläge begrenzen. Keine Tools oder Plugins. Unzulässiger einziger Anbieter ergibt lokal NO_ELIGIBLE_MODEL.
3. Nach Freigabe POST /api/v1/chat/completions für dieselben synthetischen Fälle wie 0B.2. Tatsächliches Modell, Endanbieter, Tokens, usage.cost und Schlüsselverbrauch vergleichen. Keine Abbuchung ohne Zuordnung akzeptieren.
4. Offline 401 → AUTH_REQUIRED, 402 → Zahlungs- oder Budgetursache prüfen, 403 → Berechtigungs- oder Richtliniensperre, 429 → RATE_LIMITED mit Retry-After, 5xx → temporärer Ausfall. Fehlende Usage oder unklarer Versand bleibt ungeklärt. Parallele Reservierung, Null-Limit, abgelaufenen oder widerrufenen Schlüssel, Management-Key und fehlende Datenschutzparameter negativ testen. Kein realer Versuch mit Management-Key.

## 0B.4 · Entscheidung für v0.0.1

| Dimension | Beleg pro Anbieter |
| --- | --- |
| Sicherheit | Null unerlaubte Zugriffe und keine versteckten Modellwechsel |
| Zulässigkeit | Dokumentierte Freigabe je Nutzungsart und Datenklasse |
| Kosten | Belastbare Schranke und gemessene Einheiten je akzeptiertem Fall, keine erfundenen Wechselkurse |
| Zuverlässigkeit | Erfolge, Fehler, Abbruch und ungeklärte Buchungen als absolute Zahlen |
| Modellqualität | Identische Pflichtfälle und vorab festgelegte unabhängige Bewertung |
| Kontingenttransparenz | Pool, wirksames Restlimit, Aktualität und Abgleichbarkeit |
| Docker-Kompatibilität | AMD64, Non-Root, Isolation, CPU, Peak-RAM, sauberes Ende |
| Implementierungsaufwand | Zusätzliche Runtimes, Netzregeln, Wartung und Testaufwand |

Sicherheit, Rechte, Budget und Pflichtqualität sind Ausschlusskriterien. Kein Ausgleich durch günstige Preise. Qoder bei vollständigem Nachweis, nutzbaren Inklusivcredits und vertretbarem Aufwand bevorzugen. Andernfalls qualifiziertes OpenRouter allein einsetzen. Bei zwei gesperrten Pfaden kein Live-MVP. Drei Fälle dienen der Machbarkeit. Sie belegen weder Zuverlässigkeit im Dauerbetrieb noch Premium-Ersparnis.

**Ergebnisbogen** — Datum, Versionen, Digest, Plattform, anonymisierte Tarifklasse, Test-ID, Soll/Ist, Modell, Tool- und Requestanzahl, Quota vorher/nachher, Kostenquelle, Dauer, RAM, Fehlerbereich, offene Belege und Urteil je Pfad. Keine Rohdaten. Danach separater Betreiberentscheid.
