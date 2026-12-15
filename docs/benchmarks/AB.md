# A/B-Plan · Nettoeffekt

Primärgröße ist die tatsächliche Codex-Credit-Einsparung für gleichwertige akzeptierte Ergebnisse. Zielwerte sind mindestens 20 %, Ziel 35 %, ambitioniertes Ziel 50 %; keine relevante Verschlechterung der Ergebnisqualität, möglichst kein zusätzlicher manueller Aufwand und keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen. Keine Messwerte vorhanden; die bisherigen ChatGPT-Tests A–E belegen ausschließlich die qualitative Akzeptanz der Delegationsstrategie. Der Auswerter (`tools/ab`) trennt Arithmetik, Vergleichbarkeit, Qualitätsbewertung, Integrität und wirtschaftliche Gültigkeit und führt Master-Tokens und Codex-Credits als getrennte Metriken; Credits werden nie aus Worker- oder Token-Werten abgeleitet. Eine wirtschaftlich gültige Einsparung wird nur bei vollständig erfüllten Bedingungen je Metrik behauptet (siehe „Wirtschaftliche Gültigkeit“); ohne gemeldete Credits bleibt die Credit-Aussage unbekannt.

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
Werte bleiben unbekannt und werden nie ersetzt oder als 0/Akzeptanz gelesen:

| Feld | Bedeutung |
| --- | --- |
| `task_profile` | vorregistriertes Profil (test_draft, code_draft, log_analysis, review, refactoring, documentation, comparison, extraction) |
| `delegation_eligible`, `delegated` | gab es einen geeigneten Teil; wurde er delegiert (nur B) |
| `master_input_tokens`, `master_output_tokens` | vom Client gemeldete Master-Tokens |
| `master_tokens_unknown`, `master_credits_unknown` | ausdrückliche Unbekannt-Markierung; solche Paare sind für Einsparung nicht messbar |
| `master_credits` | vom Client gemeldete Master-Credits; getrennte Metrik, nie aus Tokens oder Worker-Werten abgeleitet |
| `master_duration_s`, `master_correction_min` | Gesamtdauer und Prüf-/Korrekturaufwand des Masters |
| `worker_orders`, `worker_orders_failed`, `worker_orders_timed_out` | Delegationsversuche und deren Ausfälle |
| `worker_results_total`, `worker_results_accepted` | Worker-Ergebnisse und fachlich akzeptierte davon |
| `delegations_aborted` | abgebrochene Delegationen: Worker versucht, Master hat selbst weitergearbeitet |
| `accepted` | Aufgabenausgang fachlich angenommen; fehlt das Feld, gilt die Variante als nicht angenommen (fail-closed) |
| `quality_score`, `quality_min` | vorregistrierte Rubrik und Mindestschwelle (0 = nicht bewertet; fehlende `quality_min` belegt keine Bewertung) |
| `unauthorized_cloud_calls` | Anzahl unautorisierter Cloud-Aufrufe je Datensatz; fehlt das Feld, ist der Nachweis unbekannt (fail-closed); explizite `0` = sauber; jeder Wert ≠ 0, auch negativ, = Verstoß |
| `double_bookings` | Anzahl Doppelbuchungen je Datensatz; dieselbe Semantik wie `unauthorized_cloud_calls` |

Die beiden Integritätsfelder `unauthorized_cloud_calls` und `double_bookings`
sind je Datensatz Pflichtnachweis für eine wirtschaftliche Aussage: fehlende
Evidenz ist unbekannt und schließt die wirtschaftliche Gültigkeit aus
(fail-closed), eine explizite `0` ist sauber, jeder andere Wert (auch negativ)
ist ein Verstoß. Aufzeichnungen ohne diese Felder bleiben rechenbar, sind aber
kein wirtschaftlicher Erfolg; für eine gültige Aussage müssen beide Felder auf
jedem Datensatz (auch auf unvollständigen) explizit `0` sein.

Auswertung:

    go run ./tools/ab [-json] aufzeichnung.jsonl

### Getrennte Berichterstattung

Der Auswerter meldet Arithmetik, Vergleichbarkeit, Akzeptanz/Delegation,
Qualitätsbewertung, Integrität und wirtschaftliche Gültigkeit als getrennte
Felder und Textzeilen; negative oder unbekannte Arithmetik bleibt sichtbar:

- **Arithmetik:** `net_savings_percent` und `net_credit_savings_percent`
  (jeweils `null`, wenn nicht berechenbar, z. B. bei unbekanntem Verbrauch oder
  A-Basis 0), `master_tokens_sum_a/b`, `master_credits_sum_a/b`,
  `measurable_pairs`, `unmeasurable_pairs_unknown_master_tokens`,
  `measurable_credit_pairs`, `unmeasurable_pairs_unknown_master_credits`.
  Negative und Null-Werte werden weiterhin ausgewiesen.
- **Vergleichbarkeit:** `pairs_comparable`, `complete_pairs`,
  `incomplete_pairs`, `duplicate_variants`, `unpaired_a_records`,
  `unpaired_b_records`, `token_comparison_comparable`,
  `credit_comparison_comparable`, `comparability_blockers`.
- **Akzeptanz und Delegation:** `accepted_a`, `accepted_b`,
  `pairs_both_accepted`, `acceptance_deficit_pairs`, `acceptance_blockers`,
  `delegation_rate`, `acceptance_rate`, `worker_orders_failed`,
  `worker_orders_timed_out`, `delegations_aborted`, `non_eligible_pairs_b`,
  `eligible_pairs_not_delegated_b`,
  `delegated_pairs_without_accepted_worker_b`,
  `delegated_parts_without_eligibility_b`, `meaningful_delegation`,
  `delegation_blockers`.
- **Qualität:** `quality_below_min_a/b`, `quality_scored_pairs`,
  `quality_degraded_pairs`, `quality_gate_passed`, `quality_gate_blockers`.
- **Integrität:** `integrity_evidence_missing_records`,
  `integrity_violation_records`, `unauthorized_cloud_calls_total`,
  `double_bookings_total`, `integrity_clean`, `integrity_blockers`.
- **Wirtschaftliche Gültigkeit:** `savings_economically_valid` (stabiler Name,
  entspricht der Token-Metrik), `token_savings_economically_valid`,
  `credit_savings_economically_valid`, `token_economic_blockers`,
  `credit_economic_blockers`.

In der Textausgabe tragen die Zeilen `net master token savings` und
`net master credit savings` bei ungültiger Aussage jeweils
`[not economically valid: ...]`; zusätzlich nennen
`economic validity (master tokens)` und `economic validity (master credits)`
den Gültigkeitsstatus und alle Blocker. Eine gültige Token-Aussage macht keine
Credit-Aussage gültig und umgekehrt. Die Zeile `delegation details (B)` weist
nicht-eligible Kontrollpaare, nicht delegierte eligible-Teile, delegierte
Paare ohne akzeptiertes Worker-Ergebnis und `delegated=true` ohne Eligibility
getrennt aus.

### Wirtschaftliche Gültigkeit

Eine wirtschaftlich gültige Einsparung wird je Metrik (Master-Tokens und
Codex-Credits getrennt) nur behauptet, wenn **alle** folgenden Bedingungen
erfüllt sind; jeder Verstoß steht als benannter Blocker in
`token_economic_blockers` bzw. `credit_economic_blockers`:

| Bedingung | Token-Metrik | Credit-Metrik |
| --- | --- | --- |
| Vollständige, eindeutige A/B-Paare | `pairs_comparable=true` (≥ 1 Paar, keine unvollständigen Paare, keine doppelten Varianten) | dieselbe Vergleichbarkeit |
| Bekannter Master-Verbrauch auf beiden Seiten jedes Paares | `token_comparison_comparable=true`; jedes unbekannte Paar (`unmeasurable_pairs_unknown_master_tokens`) schließt die Aussage aus | `credit_comparison_comparable=true`; jedes unbekannte Paar (`unmeasurable_pairs_unknown_master_credits`) schließt die Aussage aus |
| Akzeptanz paarweise | jede vollständige Paarung beidseitig `accepted=true`; fehlendes `accepted` = nicht akzeptiert; `pairs_both_accepted == complete_pairs` | dieselbe paarweise Akzeptanz |
| Keine relevante Qualitätsverschlechterung | `quality_gate_passed=true`: beide Seiten bewertet mit `quality_min>0`, kein Wert unter Mindestwert, kein Paar mit B < A; unbewertete Qualität besteht das Gate nicht | dasselbe Qualitäts-Gate |
| Tatsächlich erfolgte sinnvolle Delegation in B | jedes vollständige Paar mit `delegation_eligible=true` ist `delegated=true`; jedes eligible+delegierte Paar meldet ein konsistentes akzeptiertes Worker-Ergebnis (`worker_results_accepted>0`, `worker_results_total>0`, `worker_results_accepted<=worker_results_total`); mindestens ein eligible-Paar; keine fehlgeschlagenen, zeitüberschrittenen oder abgebrochenen Aufträge; 0 eligible / 0 Delegationen ungültig; nicht-eligible vollständige Paare bleiben als Kontrollpaare zulässig | dieselbe Delegationsbedingung |
| Positive Nettoeinsparung | `net_savings_percent > 0`; `null` (auch bei A-Basis 0) und ≤ 0 sind ungültig; negative Werte bleiben sichtbar | `net_credit_savings_percent > 0`; `null` und ≤ 0 sind ungültig; negative Werte bleiben sichtbar |
| Keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen | `integrity_clean=true`: beide Integritätsfelder auf jedem Datensatz explizit `0`; fehlende Evidenz oder jeder Wert ≠ 0 (auch negativ) schließt aus | dieselbe Integritätsbedingung |

`quality_scored_pairs` zählt vollständige, eindeutige Paare mit Bewertung beider
Seiten und positiver Mindestschwelle; `quality_gate_passed` verlangt
`quality_scored_pairs == pairs` und keine Verstöße. `accepted_a`/`accepted_b`
bleiben als Summen erhalten, die Gültigkeit stützt sich aber auf die paarweise
Akzeptanz. „acceptance deficit“ bleibt die Benennung für „A akzeptiert, B
abgelehnt“ (`acceptance_deficit_pairs>0`); andere nicht beidseitig akzeptierte
Paare heißen `pair not accepted on both sides`.

Die Delegationswirkung wird ebenfalls paarweise geprüft, nicht über die bloße
Existenz einer erfolgreichen Delegation: jedes vollständige Paar mit
`delegation_eligible=true` muss `delegated=true` sein
(`eligible_pairs_not_delegated_b>0` → `eligible parts not delegated`), und
jedes eligible+delegierte Paar muss ein konsistentes akzeptiertes
Worker-Ergebnis melden (`worker_results_accepted>0`,
`worker_results_total>0`, `worker_results_accepted<=worker_results_total`;
sonst `delegated part without accepted worker result`). Ohne eligible-Paar
oder ohne eligible+delegiertes Paar mit akzeptiertem Worker-Ergebnis blockiert
`no meaningful delegation`; 0 Delegationen sind damit ungültig. Nicht-eligible
vollständige Paare sind Kontrollpaare (`non_eligible_pairs_b`) und benötigen
keine Delegation; sie bleiben in Arithmetik, Akzeptanz, Qualität und Integrität
enthalten. Ein `delegated=true` ohne `delegation_eligible=true` zählt nicht als
sinnvolle Delegation (`delegated_parts_without_eligibility_b`) und löst allein
keinen zusätzlichen Blocker aus; ohne eligible-Paar bleibt die Serie über
`no meaningful delegation` ungültig.

Benannte Blocker (Reihenfolge in den Blocker-Listen: Vergleichbarkeit,
unbekannter Verbrauch, Akzeptanz, Qualität, Delegation, Integrität,
Einsparung): `no pairs`, `incomplete pairs`, `duplicate variants`,
`unknown master tokens`, `unknown master credits`, `acceptance deficit`,
`pair not accepted on both sides`, `quality not scored on every pair`,
`quality below minimum`, `quality degradation`, `broken delegation run`,
`no meaningful delegation`, `eligible parts not delegated`,
`delegated part without accepted worker result`, `integrity evidence missing`,
`integrity violation`, `token savings unknown`, `no positive token savings`,
`credit savings unknown`, `no positive credit savings`. Innerhalb der
Delegationsblocker gilt die Reihenfolge `broken delegation run`,
`no meaningful delegation`, `eligible parts not delegated`,
`delegated part without accepted worker result`. Eine leere Liste (`[]`)
bedeutet gültig; die Textausgabe nennt bei gültiger Aussage `none`.

Unvollständige Paare und doppelte Varianten ändern die Arithmetik nicht
weiter (ein einzelner B-Datensatz bleibt Diagnose und geht in keine
Paarstatistik ein), machen die Serie aber unvergleichbar und damit
wirtschaftlich ungültig. Ein einzelner B-Datensatz ohne A-Partner wird weiterhin
als `unpaired_b_records` ausgewiesen.

### Beispiel für eine gültige Token-Aussage

    {"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
    {"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}

Ergebnis: `net_savings_percent=50`, `savings_economically_valid=true`,
`token_economic_blockers=[]`; Credits sind nicht gemeldet, daher
`credit_savings_economically_valid=false` und
`net_credit_savings_percent=null`.

### Unveränderte Projektziele

Die Projektziele bleiben unverändert: mindestens 20 % tatsächliche
Codex-Credit-Einsparung, Ziel 35 %, ambitioniertes Ziel 50 %, keine relevante
Verschlechterung der Ergebnisqualität, möglichst kein zusätzlicher manueller
Aufwand und keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen. Die
Gültigkeitsregel legt nur fest, wann der Auswerter eine wirtschaftlich gültige
Aussage behauptet; Zielwerte und Qualitätskriterium werden nicht gelockert
oder verschärft. Worker-seitige Gegenwerte (Tokens, Kosten, Laufzeiten, Status)
kommen aus dem Ledger über `worker_usage_get` und `worker_history` und werden
in die Aufzeichnung übernommen, nicht aus dem Auswerter erraten. Master-Credits
sind überwiegend nicht gemeldet und bleiben als unbekannt geführt; keine
Umrechnung in USD oder Worker-Tokens.
