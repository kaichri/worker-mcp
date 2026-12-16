# Architektur und Verträge

Codex und ChatGPT (Zugang über CK MCP) → HTTPS /mcp → Authentifizierung und Richtlinien → Router → Reservierung → Ausführung → Abrechnung → kompakte Antwort. Nur der Adapter kommuniziert mit dem freigegebenen Provider. Der Cloud-Pfad läuft vollständig auf der NAS.

Die Abschnitte „Entscheidung je Auftrag“ und „Fallback ab v0.0.3“ beschreiben den Planungsstand; die implementierte Provider-Reihenfolge und die geltenden Grenzen seit v0.0.6 stehen im Abschnitt [Umsetzung in v0.0.6](#umsetzung-in-v006).

## Öffentliche Oberfläche

Versionierte JSON-Schemata mit Größenlimits, strikter Feldprüfung und strukturierten Ergebnissen. Kein Streaming von ungeprüften Provider-Ereignissen. Kein frei wählbarer Zielhost, API-Key oder Shell-Befehl.

| Tool | Eingabe | Ausgabe |
| --- | --- | --- |
| worker_execute | request_id, task, context, profile, min_quality, data_class, cloud_allowed, budget, timeout_ms, max_output_tokens, format | result, provider, actual_model, reason, duration_ms, usage, attempts, error, uncertainties |
| worker_list | optional profile und capability | kompakte Liste zulässiger Modelle mit Fähigkeiten, Qualifikation und Stand |
| worker_status | optional provider | aggregierte Zustände, Gründe, Reset, Aktualität und Verbrauch im eigenen Berechtigungsbereich |

Zunächst nur execute. Kontext ist übermittelter Text. Format text oder schema-validiertes JSON. Spätere kleine Batches erhalten pro Element eine eindeutige ID, Einzelstatus und ein gemeinsames Gesamtlimit. Der Server bildet die Schnittmenge aus Nutzerwunsch und serverseitigen Grenzen. Fehlende Cloud-Freigabe sperrt Cloud. Budget enthält getrennte Maxima für USD und Credits, bei Bedarf auch Token. Keine implizite Umrechnung. Pro Messwert Wert, Einheit und Herkunft (gemessen, geschätzt, unbekannt). Unbekannt bleibt null. Angefordertes und bestätigtes Modell trennen. Fehlende Bestätigung kennzeichnen und Modell bei Identitätspflicht sperren. Kurze Fehlercodes statt Rohantworten.

## Interne Grenzen im Monolithen

- **Transport** prüft Identität, Scope, Schema, Frist und Abbruch. Keine Providerlogik.
- **Katalog** vereinigt Discover(account) mit manuellen Profilen. Snapshot je Provider, Konto und Modell-ID enthält Revision, Kontext, Fähigkeiten, Preis je Einheit, Multiplikator, Quelle und Zeit. Jede Angabe darf unbekannt sein. Keine Modellnamen im Core.
- **Qualifikation** bindet Modellrevision, Adapterversion und Aufgabenprofil an Qualitätsstufe, geprüfte Formate, Datenschutz und Testbeleg. Neue Modelle bleiben UNQUALIFIED. Relevante Änderungen entziehen Freigabe bis zur Nachprüfung. Preisänderungen erzwingen vor Versand eine Neuberechnung.
- **Adapter** liefert optional Discover und Quota sowie obligatorisch Estimate und Infer mit Frist, festem Kandidaten und Caps. Estimate trennt Erwartungswert von garantierter Obergrenze. Infer meldet tatsächliche Identität, Usage, Fehlerklasse, betroffenen Bereich, Retry-After und Versandstatus. Fehlende Funktionen explizit melden. Keine internen Retries oder verdeckten Modellwechsel.
- **Persistenz** hält versionierte Richtlinien, Katalog, Qualifikation, Limitfenster, Aufträge, Versuche, Reservierungen und aggregierte Metriken. Schlüssel und Inhalte bleiben draußen. Spätere lokale OpenAI-kompatible Adapter nutzen dieselben Verträge.

## Entscheidung je Auftrag

1. Profil, harte Mindestqualität, Berechtigung, Datenfreigabe je Anbieter und Subanbieter, Format, Kontext einschließlich Overhead und maximaler Antwort prüfen. Unbekannte Pflichtmerkmale schließen aus.
2. Alle relevanten Limits und Fristen prüfen. Bei fehlender Eignung kurz mit NO_ELIGIBLE_MODEL und Gründen enden.
3. Innerhalb der passenden Qualitätsklasse zuerst konfigurierbare Präferenz (anfangs nutzbare Inklusivcredits vor OpenRouter), dann niedrigste erwartete Kosten je akzeptiertem Ergebnis innerhalb vergleichbarer Einheiten, kürzere Gesamtdauer einschließlich Warteschlange und Nacharbeit, höhere Erfolgsquote, geringere Auslastung und stabile Provider-/Modell-ID. Innerhalb Qoder zuerst geringster erwarteter Creditbedarf bei gleicher Erfolgsannahme. Keine fiktiven Wechselkurse. Bei wenig Daten manuelle Profilwerte, unbekannte Rangwerte zuletzt. Langsame oder unzuverlässige Kandidaten über Profilgrenzen ausschließen.
4. Unter Schreibsperre erneut prüfen und reservieren. Ohne erfolgreiche Buchung kein Versand. Nach Abschluss abrechnen, Ergebnis prüfen und knappe Auswahlbegründung liefern.

## Verfügbarkeit und Reservierungen

Jede Einschränkung besitzt Bereich (Provider, Konto, Schlüssel, Modell oder Kombination), Ursache, Beobachtungszeit, Ablauf und nächste Prüfung. Für jede Anfrage gilt die strengste aktive Sperre. Erreichbarkeit allein genügt nie.

| Zustand | Verhalten |
| --- | --- |
| AVAILABLE / BUSY | Alle Nachweise frisch und Slot frei / Slot belegt, alternative Route prüfen |
| RATE_LIMITED / OFFLINE | Retry-After respektieren, sonst begrenzt exponentiell mit Zufallsanteil warten, danach einmal Metadaten prüfen |
| QUOTA_EXCEEDED / CREDITS_EXHAUSTED | Tages-, Monats- oder Poolgrenze am gemeldeten Bereich sperren. Gemeinsamer leerer Pool sperrt alle abhängigen Modelle. |
| AUTH_REQUIRED / BUDGET_EXCEEDED | Betroffenen Zugang bis bestätigter Erneuerung bzw. Budget bis neuem Fenster sperren |
| UNQUALIFIED / UNKNOWN / STALE | Profil fehlt, Daten fehlen oder sind abgelaufen. Betroffene Route bis belastbarem Nachweis aussetzen. |

Startvorschlag für kostenlose Abfragen je Konto einmal gebündelt bei Bedarf, frühestens nach 60 s, nach 5 min ohne Bestätigung STALE. Katalog separat täglich. Reset löst Prüfung aus. Positive frische Kontingente entfernen automatisch nur die passende Sperre. Bei fehlender API befristete manuelle Bestätigung mit belegter harter Schranke zulassen. Keine unbegrenzte Nutzung. Externe Kontonutzung kann den Snapshot jederzeit überholen.

**Buchungsregel** — Für jedes anwendbare Fenster muss Rest nach offenen Reservierungen mindestens die Obergrenze des nächsten Versuchs decken. Lokales Restbudget aus Limit minus gebuchten Kosten minus offenen Beträgen, Providerrest konservativ um seit dem Snapshot noch nicht berücksichtigte Last mindern. Den kleineren verfügbaren Betrag je Einheit anwenden. Ganzzahlige Untereinheiten aufrunden. Alle Fenster und Slots in einer kurzen SQLite-Schreibtransaktion gemeinsam prüfen und belegen. Netzwerk erst nach Commit.

Eindeutiger Schlüssel aus Client und request_id, zusätzlich geschützter Eingabefingerabdruck gegen Wiederverwendung mit anderen Daten. Status reserviert → vor Versand als möglicherweise versendet markieren → abgerechnet oder ungeklärt. Doppelte IDs liefern Status ohne Neuversand. Nach Absturz nur sicher unversendete Reservierungen freigeben. Unklare Kosten bis zum Abgleich gebunden halten. Tatsächliche Nutzung genau einmal je Versuch buchen, Rest freigeben. Bei Überschreitung Route sperren und alarmieren.

**Fallback ab v0.0.3** — höchstens ein weiterer Versuch insgesamt, innerhalb derselben Frist und des verbleibenden Budgets. Bei eindeutigem Limit oder sicherem Ausfall neu filtern, gesperrten Bereich aussparen. Bei unklarem Versand, Abbruch, ungültiger Eingabe oder Sicherheitsverstoß stoppen. Kein automatischer Neuversand nach Timeout mit unbekannter Abrechnung. Keine rekursive Delegation.

## Verbindliche Präzisierungen nach Review

**Kostenvertrag** — Der Adapter liefert Erwartungswert, beobachtetes Maximum und belegbare Obergrenze getrennt mit Einheit, Geltungsbereich, Quelle und Stand. Nur die letzte darf als garantierter Deckel dienen. Der lokale Monatsstopp kontrolliert die Annahme durch Worker. Er schützt allein weder gegen externe Kontonutzung noch gegen zusätzliche Provideraufrufe. Vor Live-Versand muss die gesamte mögliche Belastung einschließlich interner Anfragen, Retries, Rundung und Zuschlägen nachweisbar gedeckt sein. Sonst BUDGET_UNVERIFIED ohne Versand. Keine Wiederfreigabe durch unvollständige Snapshots. Ein Versuch im Core kann mehrere kostenpflichtige Modellanfragen umfassen.

Tarif am Konto, Tier und Multiplikator am Modell mit Gültigkeitszeitraum sowie tatsächlich belasteten Pool am Versuch getrennt führen. Modell-Tier lite ist kein Beleg für das Lite-Abo oder kostenlose Nutzung. Normalen Verlängerungspreis gesondert bewerten. Aktionsguthaben erst nach bestätigter Gutschrift berücksichtigen.

**Dauerhaftigkeit ab v0.0.1** — Lokales WAL, synchronous=FULL und begrenztes busy_timeout je Verbindung prüfen. BEGIN IMMEDIATE für kurze Buchungen. Bei Sperrfrist, I/O- oder Commit-Fehler kein Versand. Reservierung und vorgezogenes Versandkennzeichen müssen jeweils vor dem nächsten Schritt dauerhaft bestätigt sein. Fehlende Sicherheit über den Commit bedeutet ungeklärt. Kein Versprechen exakt einmaliger Ausführung beim Fremdanbieter.

**Pflichttests** — Ausfall vor Reservierungscommit, nach Commit vor Versandmarker, nach Marker vor Versand und nach Versand vor Antwort simulieren. Nach Neustart identische ID und doppelte verspätete Usage einspielen. Höchstens ein Versand und genau eine Buchung je bestätigter Belastung, null Buchungen für nachweislich unversendete Aufträge. Offene Reservierungen und zugehörige Deduplizierung nie zeitbasiert löschen. Abgeschlossene Buchungen mindestens über das längste dokumentierte Nachmelde- und Wiederholungsfenster halten. Bei unbekannter Dauer bis zur Klärung keine automatische Löschung. Retention gegen offenen Fall testen.

## Umsetzung in v0.0.1

Die Vorgaben oben sind in v0.0.1 wie folgt umgesetzt. Abweichungen und ihre Begründung stehen im [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md).

| Vorgabe | Umsetzung |
| --- | --- |
| Transport prüft Identität, Scope, Schema, Frist und Abbruch | `internal/httpx`, `internal/policy`, `internal/mcpx` |
| Adapter mit Estimate und Infer, keine internen Retries | `internal/provider`, `internal/provider/mock`, `internal/provider/openrouter`, `internal/provider/local` |
| Persistenz mit Reservierung, Deduplizierung und Wiederherstellung | `internal/ledger` |
| Buchungsregel mit Obergrenze vor Versand | `internal/execute` und `internal/ledger`, ganzzahlige Nano-USD, Aufrunden |
| Zustände reserviert, versendet, gebucht, freigegeben, ungeklärt | `internal/ledger` |
| Absturzwiederherstellung | `internal/ledger`, Freigabe nur bei nachweislich unversendetem Versuch |
| Kostenvertrag mit Erwartungswert und belegbarer Obergrenze | `internal/provider` und `internal/execute`; ohne verifizierte Obergrenze `BUDGET_UNVERIFIED` ohne Versand |
| Dauerhaftigkeit mit WAL, synchronous=FULL und BEGIN IMMEDIATE | `internal/ledger` |
| Kompakte Antwort ohne Rohantworten, unbekannte Usage bleibt unbekannt | `internal/execute` |
| Route ohne Providermessung | `internal/provider/local` meldet `QuotaState.NoMetering`, schätzt null und bucht eine deklarierte Null mit Quelle `local`; der Endpunkt ist auf den konfigurierten Ursprung gepinnt, ein zweiter Endpunkt braucht eine eigene Instanz |

Nicht umgesetzt und für spätere Stufen vorgesehen: `worker_list` und `worker_status`, Katalog-Snapshots, Qualifikationsbindung, Fallback ab v0.0.3, parallele Aufträge, Streaming von Provider-Ereignissen, OAuth, automatische Bereinigung alter Ledger-Einträge.

## Umsetzung in v0.0.2

Ergänzt gegenüber v0.0.1, ohne Abschwächung bestehender Grenzen. Details und Messstände im [Implementierungsbericht](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md).

| Vorgabe | Umsetzung |
| --- | --- |
| Credits als eigene Einheit, nie in USD umgerechnet | `internal/money` (`NanoPerCredit`, `ParseCredits`, `FormatCredits`), `internal/policy` (`budget.credits` senkt nur die Servergrenze), `internal/config` (`WORKER_REQUEST_LIMIT_CREDITS`, `WORKER_MONTH_LIMIT_CREDITS`, `WORKER_QODER_CREDIT_BOUND`) |
| Vertrag trennt Creditverbrauch, Creditreservierung und Kontingent | `internal/provider`: `CreditUsage`, `CreditEstimate`, `Usage.Credits`, `Estimate.Credits`, `QuotaState.RemainingNanoCredits` |
| Unbekannter Verbrauch bleibt unbekannt | `CreditUsage.Amount` ist `nil`, nie null; Reservierung bleibt gebunden |
| Grenzen je Einheit, Reservierung je Einheit | `internal/ledger`, SchemaVersion 2, `UNIQUE(attempt_pk, window, unit)` |
| Verbrauch wird auch bei fehlgeschlagenem Auftrag verbucht | `internal/execute` und `internal/ledger`, `RequestStatus` bleibt fehlgeschlagen |
| Qoder-Adapter mit dokumentierten Flags, deny by default, Modellidentität | `internal/provider/qoder` |
| Adapter als eigener Container, Kontrollkanal ausschließlich über Unix-Domain-Socket | `cmd/worker-mcp-qoder`, `internal/adapter`, `internal/adapterconfig`, `internal/provider/qoderclient`, `internal/qoderapi` |
| Qoder-Route standardmäßig deaktiviert | `internal/config`: `WORKER_QODER_ENABLED` muss explizit `true` sein |
| Unerwartete Laufzeitaktionen sperren den Auftrag | `PROVIDER_UNEXPECTED_ACTION`; Modellabweichung `PROVIDER_MODEL_MISMATCH`; fehlendes Kontingent `PROVIDER_QUOTA_UNVERIFIED` |

**Architekturentscheidung Qoder-Prozess** — Der Qoder-Prozess läuft in einem eigenen Container `worker-mcp-qoder` im selben Compose-Projekt: eigenes Dateisystem, eigene Geheimnisverzeichnisse, eigener Ressourcenrahmen, kein Docker-Socket, kein Host-Dateisystem, keine Core-Einhängungen, kein veröffentlichter Port und kein gemeinsames Netz mit dem Core. Beide Container laufen als UID und GID 10001; die Trennung beruht auf Namespaces und Dateisystemen, nicht auf verschiedenen Nummern. Der Kontrollkanal zum Core ist ein HTTP/1.1-Unix-Domain-Socket auf einem eigenen Volume mit eigenem Geheimnis. Der Core bleibt alleiniger Schreiber des Ledger. Das Adapter-Netz ist als internes Netz ohne Ausweg gebaut; ein erzwungener Egress auf ein freigegebenes Qoder-Ziel ist damit nicht bewiesen und bleibt Voraussetzung für die produktive Route. Messstände und Grenzen Nachweis für Nachweis im [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md).

## Umsetzung in v0.0.6

**Freie Provider-Reihenfolge (Endkandidat `919caec`).** Die frühere harte Lokal-vor-Cloud-Stufe ist entfernt. `SelectOrder` und `Suitability` verwenden denselben Kandidatenraum und dieselbe Sortierung: lokale, OpenRouter- und Qoder-Routen bilden **eine** Liste, geordnet nach `PRIORITY` aufsteigend (kleinere Zahl gewinnt), `COST_RANK` aufsteigend, Qualität absteigend und Name. Im Loader gelten ohne explizite `WORKER_ROUTE_<NAME>_PRIORITY` die Standardprioritäten lokal 10, OpenRouter 20, Qoder 30; jede explizite Priorität überschreibt sie, sodass auch Cloud-first (z. B. OpenRouter 5/10 vor lokal 30) reine Konfiguration ist. Die Vorab-Probe stale-negativer Kandidaten bleibt als lesende Vorprüfung erhalten, überschreibt die Priorität aber nicht.

**Unveränderte Grenzen.** Eine Cloud-Route ist nur Kandidat, wenn sie `ENABLED=true` und `POOL=true` ist und der Auftrag `cloud_allowed=true` plus eine explizite `data_class` trägt; eine höhere Priorität umgeht `cloud_allowed=false` oder eine fehlende Datenklasse nie. Budget-/Kontingentprüfung, Capability-Filter, Routensperren und `operator_release` für Cloud-Aktivierung, Pool-Aufnahme und Limit-Erhöhungen bleiben unverändert. Es gibt genau eine Auswahl vor dem Dispatch; nach erfolgtem oder unklarem Dispatch folgen keine Ersatzinferenz, kein Retry und keine Doppelbuchung. Qoder bleibt deaktiviert; die Qoder-Probe meldet im echten Prozess `unavailable` (vorbestehender W-P2-8, dokumentierte Laufzeitgrenze, nicht Teil des Patches).

**Laufzeitsteuerung.** Über die bestehende Admin-API (keine neuen Tools) lassen sich einzelne Routen deaktivieren/reaktivieren, alle Routen deaktivieren und aus vollständig deaktiviertem Zustand wieder reaktivieren; `PRIORITY`, `COST_RANK`, `ENABLED`, `POOL` und Qualität wirken ohne Neustart. Mit gesetztem, beschreibbarem `WORKER_CONFIG_FILE` sind Änderungen über einen Neustart persistent (`persisted:true`); ohne Datei meldet der Apply `persisted:false`. Sind alle Routen deaktiviert, bleiben MCP, Status und Admin funktionsfähig; `worker_execute` endet vor dem Dispatch mit `NO_ELIGIBLE_MODEL`. Voraussetzung für Laufzeitänderungen ist die separate Admin-Freischaltung (im ersten Deployment aus). Laufzeitqualifikation über den echten Worker-Prozess: [Provider-Order-Qualifikation](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md) (GREEN 23/23, RED 14/23 mit 9 erwarteten Rot-Checks).

**Abgrenzung zu den früheren Abschnitten.** Die Abschnitte „Entscheidung je Auftrag“ und „Fallback ab v0.0.3“ beschreiben Planungsstand und Umsetzung bis v0.0.2/v0.0.3. Seit der Phase-5c-Remediation (P0-3) gilt: kein automatischer zweiter Versuch und keine Ersatzinferenz nach erfolgtem oder unklarem Dispatch; für die Reihenfolge in v0.0.6 gilt allein der Abschnitt „Umsetzung in v0.0.6“. Cloud-/Qoder-/OpenRouter-Live-Qualifikation und reale A/B-Credit-Messung sind nicht Teil von v0.0.6.

**Admin-Freischaltung.** Die administrative Freischaltung (ChatGPT Admin-Read/Write, Codex nur Ausführung/Precheck) ist vorbereitet, aber nicht ausgeführt; Admin-Write bleibt deaktiviert. Der zentrale Konfigurationsweg für CK-Secret-Mounts/Env und die OAuth-Admin-Grant-Fähigkeit des ChatGPT-Connectors sind offen; B10 ist NO-GO. Siehe [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) §3.5 und [Admin-Qualifikation](docs/reviews/V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md).
