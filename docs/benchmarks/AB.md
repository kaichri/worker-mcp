# A/B-Plan · Nettoeffekt

Primärgröße ist die tatsächliche Codex-Credit-Einsparung für gleichwertige akzeptierte Ergebnisse. Zielwerte sind mindestens 20 %, Ziel 35 %, ambitioniertes Ziel 50 %; keine relevante Verschlechterung der Ergebnisqualität, möglichst kein zusätzlicher manueller Aufwand und keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen. Keine Messwerte vorhanden; die bisherigen ChatGPT-Tests A–E belegen ausschließlich die qualitative Akzeptanz der Delegationsstrategie. Der vorhandene Auswerter prüft die Wirtschaftlichkeit derzeit über gepaarte Master-Tokens und führt die Credit-Sparnis separat (`net_credit_savings_percent`); ohne gemeldete Credits bleibt die Credit-Aussage unbekannt.

**Vorregistrierung** — Vor dem ersten Vergleich Aufgabenmix nach realen Häufigkeiten und Schwierigkeit, Pflichtqualität, Prüfer, Quota-Messzugang, Ausschlussregeln, Stichprobengröße und Auswertung festschreiben. Keine Auswahl nach beobachtetem Erfolg.

**Pilot** — Nach separater Freigabe zunächst 8–10 Paare außerhalb der Hauptserie. Messpipeline mit bekanntem künstlichem Delta und identischer A/A-Negativkontrolle prüfen. Nacharbeit und Fehlversuche stichprobenartig bis zum Abschluss nachvollziehen. Ohne ausreichend aufgelöste direkte Quota-Messung nur technischen Bericht erstellen. Pilot und Hauptserie sind nicht im Provider-PoC-Budget enthalten.

1. Vorab mindestens 30 gepaarte repräsentative, synthetische oder ausdrücklich freigegebene Aufgaben über Tests, Codeentwürfe, Fehleranalyse, Reviews und Dokumentation verteilen. Eingabe, Snapshot, Budget, Zeitgrenze, Tests und Qualitätsrubrik je Paar fixieren. Stichprobe anhand Pilotstreuung vorab vergrößern, falls erforderlich. Modellversionen, Tarif und Preise konstant halten. Bei Änderungen Messblock stoppen und getrennt ausweisen.
2. A vollständig durch den Master (Codex oder ChatGPT), B mit früher Delegation durch denselben Master. Reihenfolge randomisieren, getrennte frische Sitzungen, keine Ergebnisübernahme. Pro Variante alle Versuche einschließlich Fehlrouting, Prüfung, Nacharbeit und vollständiger lokaler Ersatzlösung erfassen. Unvollständige Fälle als Fehlschläge zählen.
3. Ergebnisse anonymisieren und in zufälliger Reihenfolge unabhängig vom Master bewerten lassen. Zweite unabhängige Bewertung einer vorab festgelegten Teilmenge, Übereinstimmung und Abweichungen berichten. Blind gegen dieselben Pflichtprüfungen und Rubriken bewerten. Keine zusätzlichen Sicherheitsfehler, keine schlechtere Korrektheit oder Akzeptanzquote. Neue Fehler einzeln untersuchen. Ohne vergleichbare Qualität kein wirtschaftlicher Erfolg.
4. Je Lauf Premium-Input, Output, Reasoning, Quota-Delta, Worker-Tokens, Credits, USD, Laufzeit, Delegations- und Prüfzeit, Nacharbeit, Ersttreffer, Testresultat und fachliche Abnahme erfassen. Quelle und Unsicherheit pro Wert. Andere Kontonutzung ausschließen oder Messung als unklar markieren.
5. Nettoeinsparung = 100 × (1 − Summe B / Summe A) bei positiver A-Basis und gleichem Aufgabensatz. Für Premium-Quota und separat Token berichten. Kosten je akzeptiertem Auftrag je Einheit = gesamte Last einschließlich Fehlschlägen / Zahl akzeptierter Ergebnisse. Ohne Abnahmen undefiniert. Median, P95 und Streuung je Profil sowie gepaartes 95-%-Bootstrap-Intervall für die Nettoeinsparung ausweisen. Als konservatives Abnahmekriterium muss auch die untere Grenze mindestens 20 % erreichen. Andernfalls Ergebnis als unsicher oder Ziel verfehlt kennzeichnen. Qualität separat prüfen.

Die Delegationswirkung wird ausschließlich in den aktiven Master-Clients Codex und ChatGPT gemessen. In jedem aktiven Client zehn geeignete und zehn gesperrte Fälle ohne ausdrückliche Delegationsaufforderung testen. Frühe Delegation vor Detailanalyse zählen, Ziel mindestens acht geeignete und null gesperrte Fälle. Nur Entscheidungszeitpunkt und Ergebnis erfassen. Keine internen Gedankengänge speichern.

## Umsetzung: Aufzeichnungsformat und Auswerter (Phase 4)

Die gepaarte Aufzeichnung ist eine JSONL-Datei, ein Objekt je gemessener
Aufgabe in einer Variante. Pflichtfelder `pair_id` und `variant` (`A` =
Master allein, `B` = mit Delegation); alle übrigen Felder optional, fehlende
Werte bleiben unbekannt und werden nie ersetzt:

| Feld | Bedeutung |
| --- | --- |
| `task_profile` | vorregistriertes Profil (test_draft, code_draft, log_analysis, review, refactoring, documentation, comparison, extraction) |
| `delegation_eligible`, `delegated` | gab es einen geeigneten Teil; wurde er delegiert (nur B) |
| `master_input_tokens`, `master_output_tokens` | vom Client gemeldete Master-Tokens |
| `master_tokens_unknown`, `master_credits_unknown` | ausdrückliche Unbekannt-Markierung; solche Paare sind für Einsparung nicht messbar |
| `master_duration_s`, `master_correction_min` | Gesamtdauer und Prüf-/Korrekturaufwand des Masters |
| `worker_orders`, `worker_orders_failed`, `worker_orders_timed_out` | Delegationsversuche und deren Ausfälle |
| `worker_results_total`, `worker_results_accepted` | Worker-Ergebnisse und fachlich akzeptierte davon |
| `delegations_aborted` | abgebrochene Delegationen: Worker versucht, Master hat selbst weitergearbeitet |
| `accepted` | Aufgabenausgang fachlich angenommen |
| `quality_score`, `quality_min` | vorregistrierte Rubrik und Mindestschwelle (0 = nicht bewertet) |

Auswertung:

    go run ./tools/ab [-json] aufzeichnung.jsonl

Der Auswerter meldet Delegationsquote, Akzeptanzquote, Fehler, Timeouts,
abgebrochene Delegationen, Qualität unter der Mindestschwelle je Variante,
Mittelwerte von Dauer und Korrekturaufwand sowie die Netto-Master-Einsparung
ausschließlich über Paare, deren beide Varianten Master-Tokens melden
(`net_savings_percent`); Paare mit unbekanntem Master-Verbrauch stehen als
`unmeasurable_pairs_unknown_master_tokens` und bleiben unbewertet. Worker-seitige
Gegenwerte (Tokens, Kosten, Laufzeiten, Status) kommen aus dem Ledger über
`worker_usage_get` und `worker_history` und werden in die Aufzeichnung
übernommen, nicht aus dem Auswerter erraten. Master-Credits sind überwiegend
nicht gemeldet und bleiben als unbekannt geführt; keine Umrechnung in USD oder
Worker-Tokens.
