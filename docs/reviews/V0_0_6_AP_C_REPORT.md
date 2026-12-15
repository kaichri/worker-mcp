# Worker MCP v0.0.6 · Arbeitspaket C (W-P1-7, W-P1-8) — Implementierung und Qualifikation

**Stand 15.12.2026 · lokal qualifiziert, nicht produktiv.** Ausgangscommit
`4b00856e27606ebed7d120daf3917c154834e544`; Implementierungscommit
`06dfd654a11422e1c12b5c4934d4bfe1a2873ab7`. Verbindliche Quellen:
[Phase-5c-Nachprüfung](V0_0_6_PHASE5C_WORKER_REVIEW.md),
[AP-A-Bericht](V0_0_6_FINALE_REMEDIATION_REPORT.md),
[P2-Triage](V0_0_6_FINALE_P2_TRIAGE.md),
[AP-B-Bericht](V0_0_6_AP_B_REPORT.md). Umgesetzt wurde ausschließlich Arbeitspaket C
(W-P1-7 Worker History, W-P1-8 wirtschaftliche A/B-Auswertung). AP A und AP B wurden
nicht erneut bearbeitet; W-P1-7 und W-P1-8 waren die letzten offenen
Worker-seitigen P1-Befunde. Kein Push, kein Deployment, keine NAS-Arbeit, keine
kostenpflichtigen Worker-/Provider-Aufrufe, kein Beginn von Arbeitspaket D.

## 1 · Ergebnis

| ID | Status | Kern der Korrektur | Nachweise |
|---|---|---|---|
| W-P1-7 Worker History | **behoben** | `worker_history` und der Ledger-Pfad scheitern nicht mehr an `duration_ms IS NULL` offener (`reserved`/`sent`) und nach `Recover` geschlossener (`released`/`held`) Versuche. `HistoryAttempt.DurationMS` ist ein nullable Zeiger und wird ausdrücklich als `null` serialisiert; eine gemessene Dauer `0` bleibt `0`. Alle übrigen nullable Attempt-Spalten werden auf dieselbe Fehlerklasse geprüft. Filterung (inkl. `status=in_progress`) und Limit-Paginierung funktionieren mit offenen Buchungen. Die Ergebnis-Sperre (Liste trägt nie Ergebnis-Text) und der dokumentierte `request_id`/`client`-Vertrag werden im Ledger erzwungen. Keine Schemaänderung, kein Backfill, keine Änderung historischer Abrechnungsdaten. | `TestHistoryAttemptDurationFieldIsNullablePointer`, `TestHistoryListHandlesNullableDurationAcrossAttemptStates`, `TestHistorySingleLookupAndResultWall`, `TestHistoryRequestIDLookupIgnoresClientFilter`, `TestHistoryAllNullableAttemptColumnsScanAsUnknown`, `TestHistoryFiltersStatusAndLimitOrdering`, `TestHistoryDoesNotMutateBillingRows`, `TestHistoryServesOpenRecoveredAndBookedOrders`, `TestHistoryToolSchemaAdvertisesInProgressStatus`, `TestHistoryToolServesOpenRecoveredAndBookedOrders`; unabhängige GREEN-Gegenprüfung GO |
| W-P1-8 Wirtschaftliche A/B-Auswertung | **behoben** | Wirtschaftlich gültige Einsparungen werden je Metrik (Master-Tokens und Codex-Credits getrennt) nur behauptet, wenn alle Bedingungen erfüllt sind: vollständige, eindeutige und vergleichbare Paare; bekannte Master-Werte der jeweiligen Metrik; paarweise Akzeptanz beider Varianten; bestandenes Qualitäts-Gate ohne Verschlechterung B < A; paarweise sinnvolle Delegation in B (jedes eligible-Paar delegiert, konsistentes akzeptiertes Worker-Ergebnis, keine Fehler/Timeouts/Abbrüche); positive Nettoeinsparung; explizit saubere Integritäts-Evidenz (keine unautorisierten Cloud-Aufrufe, keine Doppelbuchungen). Arithmetik, Vergleichbarkeit, Akzeptanz, Delegation, Qualität, Integrität und wirtschaftliche Gültigkeit werden getrennt ausgewiesen; negative und unbekannte Arithmetik bleibt sichtbar; Credits werden nie aus Tokens oder Worker-Werten abgeleitet. | 34 Top-Level-Tests + 16 Subtests in `tools/ab`, u. a. `TestPositiveValidTokenSavings`, `TestPositiveValidCreditSavings`, `TestBothRejectedIsNotEconomicallyValid`, `TestMissingAcceptedOnAIsNotEconomicallyValid`, `TestMaskedRejectionIsNotEconomicallyValid`, `TestEligiblePairNotDelegatedInvalidatesEconomics`, `TestMaskedWorkerRejectionInvalidatesEconomics`, `TestControlPairWithoutEligibilityKeepsDelegationValid`, `TestDelegatedWithoutAcceptedWorkerResultIsNotMeaningful`, `TestNonPositiveSavingsVisibleButNotEconomicallyValid`, `TestQualityGateRequiresScoredNonDegradedPairs`, `TestIntegrityEvidenceMissingFailsClosed`, `TestIntegrityViolationInvalidatesEconomics`, `TestZeroABaseYieldsUnknownSavingsAndIsNotValid`, `TestTextQualifiesBothMetricValidity`; unabhängige GREEN-Gegenprüfung GO |

Zusätzlich zur gezielten Prüfung: vollständige Go-Regression `go test ./... -count=1`
→ 23 Testpakete `ok`, 2 Pakete ohne Tests, Exit 0; `go vet ./...` ohne Befund;
`gofmt -l .` leer (LF-Arbeitsstand).

## 2 · Ursachen und Korrekturen

### W-P1-7 · `worker_history` bei NULL-`duration_ms`

**Ursache.** `HistoryAttempt.DurationMS` war `int64`, und `historyAttempts`
scannte die nullable Spalte `attempts.duration_ms` direkt hinein
(`internal/ledger/usage.go`). In-flight `reserved`/`sent`-Versuche sowie von
`Recover` auf `released`/`held` gesetzte Versuche haben kein `duration_ms`;
`Recover` setzt nur `state`, `error_code` und `finished_at`, und `Settle` ist der
einzige Schreiber der Dauer (es lehnt bereits gesiedelte Versuche ab). Ein
einziger solcher Versuch ließ die Listenabfrage (und damit `worker_history`) sowie
den Einzelabruf mit `sql: Scan error ... duration_ms ... NULL to int64` abbrechen.
Genau die unklaren Buchungen waren nicht sichtbar; nach einem Absturz blieb die
History dauerhaft fehlerhaft, auch für später erfolgreich wiederholte Aufträge.

**Korrektur.**

- `DurationMS *int64` mit `json:"duration_ms"` (ohne `omitempty`): unbekannte
  Dauer ist ein ausdrückliches JSON-`null`, eine gemessene Dauer `0` bleibt `0`.
  Die Scanstelle bleibt NULL-fest über den Zeiger.
- **Nullable-Audit:** `historyAttempts` liest 23 Spalten. Alle übrigen nullable
  Spalten (`actual_model`, `subprovider`, `error_code`, `error_scope`,
  `finish_reason`, `cost_source`, `credits_source`, `sent_at`, `finished_at`,
  `result_json`, `input_tokens`, `output_tokens`, `reasoning_tokens`,
  `reported_nano`, `reported_credits`) werden bereits in `*string`/`*int64`
  gescannt; die übrigen Spalten sind `NOT NULL`. Weitere Ledger-Scanpfade nutzen
  `sql.NullString` (`Reserve`) oder `COALESCE`/`IS NULL`-Zähler (Usage-Aggregate,
  inklusive unbekannter Dauer); kein weiterer NULL-in-Nichtzeiger-Fehler gefunden.
- **Filterung/Paginierung:** `Limit` (Default 20, max. 100, neueste zuerst),
  `Client`, `Status` und `RequestID` funktionieren mit offenen Buchungen.
  `worker_history` deklariert `status` nun mit `in_progress`, damit offene
  Buchungen über das Schema filterbar sind. Der Ledger ignoriert wie dokumentiert
  `Client`, wenn `RequestID` gesetzt ist (ein Request-ID-Lookup sucht über alle
  Clients).
- **Ergebnis-Sperre:** Die List-Abfrage gibt Ergebnis-Text nur noch frei, wenn
  `IncludeResult` **und** eine `RequestID` gesetzt sind; zuvor konnte ein direkter
  Ledger-Aufruf mit `IncludeResult` ohne `RequestID` Ergebnis-Text liefern,
  obwohl der Kommentar das ausschloss. Admin- und MCP-Schicht behalten ihre
  zusätzliche Absicherung.
- **Keine Datenänderung:** History bleibt reine Leseoperation; es gibt kein
  `UPDATE`/Backfill, keine Schema- oder Migrationsänderung. Ein Vorher/Nachher-
  Snapshot über `requests`, `attempts` und `reservations` belegt Unveränderlichkeit.
  `Recover` lässt `duration_ms` weiterhin `NULL`; gemessene Dauern aus `Settle`
  bleiben unverändert.

### W-P1-8 · Wirtschaftliche A/B-Auswertung

**Ursache.** Die bisherige Gültigkeitsformel war eine einzige Aggregatsumme:
`QualityGatePassed && MeasurablePairs>0 && qualityScoredPairs==MeasurablePairs &&
AcceptedB>=AcceptedA && WorkerFailed==0 && WorkerTimeout==0 &&
DelegationsAbort==0`. Sie akzeptierte u. a. beidseitig abgelehnte Paare, fehlendes
`accepted` auf A, über Paare maskierte Ablehnungen, 0 Delegationen, negative
Nettoeinsparungen und unbewertete Qualität; ein wirtschaftlich positives Urteil
war von der Primärmetrik Credits entkoppelt. Zusätzlich fehlte jede Evidenz zu
unautorisierten Cloud-Aufrufen und Doppelbuchungen, und die Ausgabe trennte
Arithmetik, Vergleichbarkeit, Qualität und wirtschaftlichen Erfolg nicht.

**Korrektur (je Metrik: Master-Tokens und Codex-Credits getrennt).** Eine
wirtschaftlich gültige Einsparung verlangt jetzt **alle** folgenden Bedingungen;
jeder Verstoß erscheint als benannter Blocker in `token_economic_blockers` bzw.
`credit_economic_blockers`:

| Bedingung | Umsetzung |
|---|---|
| Vollständige, eindeutige A/B-Paare | `pairs_comparable=true` (≥ 1 Paar, keine unvollständigen Paare, keine doppelten Varianten) |
| Bekannter Master-Verbrauch je Metrik | Token: `token_comparison_comparable=true` und `unmeasurable_pairs_unknown_master_tokens=0`; Credits: `credit_comparison_comparable=true` und `unmeasurable_pairs_unknown_master_credits=0`; fehlende Werte sind unbekannt, nie 0 |
| Akzeptierte Ergebnisse beider Varianten | paarweise: jede vollständige Paarung beidseitig `accepted=true`; fehlendes `accepted` = nicht akzeptiert; `pairs_both_accepted == complete_pairs` |
| Keine relevante Qualitätsverschlechterung | `quality_gate_passed=true`: beide Seiten bewertet mit `quality_min>0`, kein Wert unter Mindestwert, kein Paar mit B < A; unbewertete Qualität besteht das Gate nicht |
| Tatsächlich erfolgte sinnvolle Delegation in B | jedes vollständige Paar mit `delegation_eligible=true` ist delegiert und meldet ein konsistentes akzeptiertes Worker-Ergebnis (`worker_results_total>0`, `worker_results_accepted>0`, `worker_results_accepted<=worker_results_total`); mindestens ein eligible-Paar; keine fehlgeschlagenen, zeitüberschrittenen oder abgebrochenen Aufträge; nicht-eligible Paare sind zulässige Kontrollpaare |
| Positive Nettoeinsparung | `net_savings_percent > 0` bzw. `net_credit_savings_percent > 0`; `null` (auch bei A-Basis 0) und ≤ 0 sind ungültig; negative Werte bleiben sichtbar |
| Keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen | je Datensatz explizite Felder `unauthorized_cloud_calls` und `double_bookings`; fehlende Evidenz ist unbekannt (fail-closed), explizite `0` ist sauber, jeder Wert ≠ 0 (auch negativ) ist ein Verstoß |

**Getrennte Berichterstattung.** Arithmetik (`net_savings_percent`,
`net_credit_savings_percent`, Summen, messbare/unmessbare Paare),
Vergleichbarkeit (`pairs_comparable`, `complete_pairs`, `incomplete_pairs`,
`unpaired_*`, `*_comparison_comparable`, `comparability_blockers`), Akzeptanz
(`accepted_a/b`, `pairs_both_accepted`, `acceptance_deficit_pairs`,
`acceptance_blockers`), Delegation (`delegation_rate`, `meaningful_delegation`,
`non_eligible_pairs_b`, `eligible_pairs_not_delegated_b`,
`delegated_pairs_without_accepted_worker_b`, `delegation_blockers`), Qualität
(`quality_below_min_a/b`, `quality_scored_pairs`, `quality_degraded_pairs`,
`quality_gate_passed`, `quality_gate_blockers`), Integrität
(`integrity_evidence_missing_records`, `integrity_violation_records`,
`unauthorized_cloud_calls_total`, `double_bookings_total`, `integrity_clean`,
`integrity_blockers`) und wirtschaftliche Gültigkeit
(`token_savings_economically_valid`, `credit_savings_economically_valid`,
`token_economic_blockers`, `credit_economic_blockers`) sind getrennte JSON-Felder
und Textzeilen. Der stabile Name `savings_economically_valid` bezeichnet die
Token-Metrik; die Credit-Metrik wird ausschließlich über
`credit_savings_economically_valid` ausgewiesen. In der Textausgabe tragen
ungültige Sparzeilen `[not economically valid: ...]`; negative und unbekannte
Werte bleiben sichtbar. `docs/benchmarks/AB.md` dokumentiert Aufzeichnungsformat,
neue Integritätsfelder, Gültigkeitsmatrix, Blocker und die unveränderten
Projektziele (mindestens 20 % tatsächliche Codex-Credit-Einsparung, Ziel 35 %,
ambitioniertes Ziel 50 %, keine relevante Qualitätsverschlechterung). Credits
werden nur aus `master_credits` gebildet, nie aus Tokens oder Worker-Werten.

**Abgrenzung.** Kein neuer Produktionspfad, keine allgemeine P2-Remediation.
Weiterhin offene W-P2-17-Randpunkte (u. a. negative Rohwerte, explizite 0 bei
Dauer/Korrektur, Duplikat-CLI-Verhalten) stehen in Abschnitt 7.

## 3 · RED-Nachweise auf dem unveränderten Ausgangsstand `4b00856`

Die ursprünglichen Gegenproben wurden von den unabhängigen Gegenprüfern in
getrennten, isolierten Klonen des unveränderten Ausgangsstands reproduziert
(LF-Checkout, eigene Probe-Dateien nur im Clone, keine Änderung am Hauptcheckout,
keine kostenpflichtigen Aufrufe).

### W-P1-7

- Exakter Fehler: `sql: Scan error on column index 9, name "duration_ms":
  converting NULL to int64 is unsupported`.
- Ein offener `reserved`- oder `sent`-Versuch ließ `History`-Liste
  (`limit=100`, `status=in_progress`, `client=codex`, `limit=1/2`) und den
  Einzelabruf scheitern; die MCP-Antwort war `isError=true` mit dem rohen
  Scan-Fehler. Nur gesiedelte Aufträge (`status=completed`) waren lesbar.
- `Recover` setzte einen reservierten Versuch auf `released` und einen gesendeten
  auf `held` (`Released=1 Held=1`); roh blieb `duration_ms=<NULL>` mit gesetztem
  `finished_at`. Danach scheiterten Liste, `status=failed`/`unresolved` und
  Einzelabrufe weiterhin. Auch ein nach Recovery erfolgreich wiederholter Auftrag
  (`released` mit NULL, danach `booked` mit Dauer 12) blieb unlesbar.
- Adjacent bestätigt: alle übrigen nullable Attempt-Spalten wurden bereits über
  Zeiger gescannt; `Recover` schreibt nie `duration_ms`; die History mutiert keine
  Abrechnungszeilen; das MCP-Status-Enum enthielt `in_progress` nicht; die
  Paginierung ist limit-basiert (neueste zuerst, max. 100, kein Offset/Cursor);
  ein direkter Ledger-Aufruf mit `IncludeResult` ohne `RequestID` lieferte
  Ergebnis-Text entgegen dem Kommentar (nur die Admin-Schicht filterte).

### W-P1-8

Ausgangsproben mit `go run ./tools/ab` auf `4b00856` (Schlüsselwerte):

| Probe | Ist auf `4b00856` |
|---|---|
| `both_rejected` (A und B `accepted:false`, B günstiger) | `accepted_a=0, accepted_b=0, net_savings_percent=50, savings_economically_valid=true` |
| `missing_accepted` (`accepted` fehlt auf A, B akzeptiert) | `accepted_a=0, accepted_b=1, net=50, valid=true` |
| `masked_rejection` (p1 A akz./B abgel., p2 A abgel./B akz.) | `accepted_a=1, accepted_b=1, acceptance_rate=0.5, net=50, valid=true` |
| `not_delegated` (`eligible:true, delegated:false`) | `delegation_rate=0, net=50, valid=true` |
| `worse_than_A` (B doppelt so teuer) | `net=-100, valid=true`; negativer Wert sichtbar, aber ohne Ungültigkeitsmarke |
| `unknown_credits` (Token bekannt, Credits unbekannt) | Token `valid=true`; Credit-Zeile ohne Gültigkeitsaussage, `net_credit_savings_percent=null` |
| `unscored_quality` (`quality_min` gesetzt, kein Score) | `quality_gate_passed=true` |
| `zero_a_tokens` (A 0/0) | `net_savings_percent=null`, `valid=true` |
| `partial_pair` (1 vollständig, 1 einseitig) | `pairs=2, incomplete_pairs=1, valid=true` |
| Baseline ohne Integritätsfelder | `valid=true` (keine Evidenz zu Cloud-Aufrufen/Doppelbuchungen) |

Die Baseline-Ausgabe vermischte Arithmetik, Qualitäts-Gate und wirtschaftliche
Gültigkeit; die Credit-Sparnis war von der Primärmetrik entkoppelt, und
`docs/benchmarks/AB.md` beschrieb die Wirtschaftlichkeitsprüfung noch als rein
tokenbasiert.

## 4 · GREEN-Nachweise auf `06dfd65`

### Gezielte Tests

- `go test ./internal/ledger ./internal/admin ./internal/mcpx -count=1` → alle
  drei Pakete `ok`. Zehn neue Regressionstests (7 Ledger, 1 Admin, 2 MCP) decken
  `reserved`, `sent`, `Recover`→`released`/`held`, wiederholt abgeschlossene
  Aufträge, `booked` mit Dauer 0 und > 0, alle nullable Spalten NULL, Filter
  (Client, Status inkl. `in_progress`, Limit-Reihenfolge), Einzelabruf mit/ohne
  `include_result`, Ergebnis-Sperre auf drei Schichten und unveränderte
  Abrechnungszeilen ab.
- `go test ./tools/ab -count=1` → `ok`; 34 Top-Level-Tests + 16 Subtests grün
  (Baseline: 14 Top-Level-Tests). Abgedeckt sind u. a. positive Token- und
  Credit-Fälle (getrennt), beidseitige Ablehnung, fehlendes `accepted`,
  maskierte Ablehnung, 0 Delegation, maskierte Teildelegation, maskierte
  Worker-Ablehnung, nicht-eligible Kontrollpaare, negative/Null-Einsparung,
  unbewertete und verschlechterte Qualität, fehlende/verletzte Integrität,
  0-A-Basis, A/A-Kontrolle, unpaarige B-Datensätze und getrennte Textausweise.

### CLI-/Probenmatrix (gekürzt)

| Probe | Ergebnis auf `06dfd65` |
|---|---|
| `both_rejected` | Token/Credit ungültig, `net=50` sichtbar, Blocker `pair not accepted on both sides` |
| `missing_accepted` | ungültig, `accepted_a=0, accepted_b=1`, `pair not accepted on both sides` |
| `masked_rejection` | ungültig, `accepted_a=1, accepted_b=1`, `acceptance_deficit_pairs=1`, Blocker `acceptance deficit` und `pair not accepted on both sides` |
| `not_delegated` | ungültig, `delegation_rate=0`, Blocker `no meaningful delegation`, `eligible parts not delegated` |
| `worse_than_A` | `net=-100` sichtbar, ungültig, `no positive token savings` |
| `masked partial delegation` | `net=25` sichtbar, ungültig, `eligible_parts_not_delegated_b=1`, `eligible parts not delegated` |
| `masked worker rejection` | `net=50` sichtbar, ungültig, `delegated_pairs_without_accepted_worker_b=1`, `delegated part without accepted worker result` |
| `non-eligible control pair` (p1 eligible/delegiert, p2 nicht eligible) | Token/Credit gültig, `net=25`, `meaningful_delegation=true`, `non_eligible_pairs_b=1`, Blocker `[]` |
| `delegated without eligibility` (nur nicht eligible) | ungültig, `eligible=0`, `delegated_parts_without_eligibility_b=1`, `no meaningful delegation` |
| Worker failed/timeout/aborted | ungültig, `broken delegation run`; Netto bleibt sichtbar |
| `unscored_quality` / fehlende `quality_min` | `quality_gate_passed=false`, `quality not scored on every pair`; Netto sichtbar |
| `quality below minimum` / `quality degradation` (B < A) | Gate ungültig, passender Blocker; Netto sichtbar |
| `integrity` fehlend / Verstoß / negativ | ungültig, `integrity evidence missing` bzw. `integrity violation`; `unauthorized_cloud_calls_total`/`double_bookings_total` sichtbar |
| `unknown_tokens` (Credits bekannt) | Token ungültig, Credit gültig `net=50` |
| `unknown_credits` (Tokens bekannt) | Token gültig `net=50`, Credit ungültig, `unknown master credits`, `credit savings unknown` |
| positive Token-Aussage (Credits unbekannt) | `token_savings_economically_valid=true`, `credit_savings_economically_valid=false`, Blocker der Credit-Metrik `unknown master credits`, `credit savings unknown` |
| positive Credit-Aussage (Tokens unbekannt) | `credit_savings_economically_valid=true`, `token_savings_economically_valid=false`; Token-Summen 0/0, `net=null` |
| beide Metriken vollständig | Token und Credit gültig, Netto 50/50, Blocker `[]` |
| A/A-Kontrolle | `net=0` sichtbar, ungültig, `no positive token savings`/`no positive credit savings` |
| 0-A-Basis | `net_savings_percent=null`, ungültig, `token savings unknown`; Credit-Metrik separat |
| unpaarige B | Arithmetik unverändert, `incomplete_pairs=1`, `pairs_comparable=false`, ungültig |
| `worker_results_accepted > worker_results_total` | fail-closed, ungültig |
| nur Tokens / nur Credits | Credit- bzw. Token-Summen bleiben 0/0 und `null`; keine Ableitung zwischen den Metriken |

### Vollständige Qualifikation

- `go test ./... -count=1` → 23 Testpakete `ok`, 2 Pakete ohne Tests, Exit 0.
- `go vet ./...` → Exit 0, kein Befund.
- `gofmt -l .` → leer (LF-Arbeitsstand).

## 5 · Unabhängige Gegenprüfung in isoliertem Kontext

Beide Pakete wurden von getrennten, unabhängigen Gegenprüfern in frischen,
isolierten Klonen geprüft (eigene Probe-Dateien ausschließlich im Clone; keine
Änderung am Hauptcheckout; keine Commits/Pushes; keine NAS- oder
Provider-Aufrufe). Zuerst wurden die RED-Proben auf `4b00856` reproduziert
(Abschnitt 3), danach die GREEN-Prüfung auf `06dfd65` in einem neuen Clone
(`core.autocrlf=false`, LF) durchgeführt.

### W-P1-7 — unabhängiges Urteil: **GO**

- Kopf und sauberer Baum des Clones auf `06dfd65` verifiziert; `go test ./...
  -count=1`, `go vet ./...`, `gofmt -l .` grün.
- Eigene Proben bestätigten: `reserved`/`sent` → `duration_ms:null`; `booked`
  0 → `0`, `booked` 1234 → `1234`; `status=in_progress` findet offene Aufträge,
  `completed` die abgeschlossenen, `failed`/`unresolved` die Recovery-Fälle;
  Client-Filter und Limit-Reihenfolge (1/2/3/101, Klemme auf 100) korrekt.
- `Recover` (`Released=2 Held=1`) ließ `duration_ms` bei allen geschlossenen
  Versuchen `NULL`; ein danach wiederholter und abgeschlossener Auftrag ist mit
  `[released:null, booked:12]` lesbar. Ein vollständig NULL-behafteter Versuch
  liefert `{"...","state":"reserved","duration_ms":null,"bound_nano":1000}` ohne
  Scan-Fehler; eine gemessene Dauer 0 bleibt `0`.
- Ergebnis-Sperre und Filtervertrag auf Ledger-, Admin- und MCP-Ebene geprüft:
  Listen mit `include_result=true` liefern keinen Ergebnis-Text; erst
  `request_id` + `include_result` gibt ihn frei; `request_id` mit abweichendem
  `client` liefert weiterhin den Auftrag. Abrechnungs-Snapshots vor/nach
  Identisch; `schema_version` bleibt `[1 2 3]`, 25 Attempt-Spalten unverändert,
  `integrity_check=ok`.
- Diff-Prüfung: W-P1-7-Änderungen isoliert in `internal/ledger/usage.go`,
  `internal/mcpx/admin_tools.go` und neuen Tests; keine Änderung an AP-A/B-Laufzeit
  (`internal/execute`, `config`, `policy`, `provider`, `auth`, `httpx`, `pool`,
  `wiring`, `cmd`); keine Prompts/Ergebnisse/Secrets offengelegt.

### W-P1-8 — unabhängiges Urteil: **GO**

- Kopf und sauberer Baum auf `06dfd65`; `go test ./... -count=1`, `go vet ./...`,
  `gofmt -l .` grün; `go test ./tools/ab -count=1 -v` 34/34 Top-Level-Tests grün.
- Alle Baseline-RED-Proben wurden auf GREEN erneut ausgeführt: jede ungültige
  Aussage ist jetzt `false` und benennt Blocker, während Arithmetik und negative
  Werte sichtbar bleiben. Mit explizit sauberer Integrität isolieren die Proben
  jeweils genau den geprüften Fehler; ohne Integritätsfelder greift zusätzlich
  fail-closed `integrity evidence missing`.
- Eigene adversariale Proben bestätigten u. a.: positiver Token-Fall (Credit
  unbekannt), positiver Credit-Fall (Token unbekannt), beide Metriken zusammen,
  A/A exakt 0, 0-A-Basis, unpaarige B, Qualität unter Mindestwert, B < A,
  unbewertete Qualität, fehlende `quality_min`, Integrität fehlend/verletzt/negativ,
  maskierte Teildelegation, maskierte Worker-Ablehnung, nicht-eligible
  Kontrollpaare, Delegation ohne Eligibility, Worker-Fehler/Timeout/Abbruch,
  fehlendes `accepted` auf beiden Seiten, unbekannte einseitige Token/Credits und
  `worker_results_accepted > total` (fail-closed).
- Getrennte Berichterstattung in JSON und Text sowie die Übereinstimmung von
  `docs/benchmarks/AB.md` (Felder, Blocker-Namen/-Reihenfolge, Delegationsdetails,
  Integritätssemantik, Gültigkeitsmatrix, unveränderte Projektziele) mit dem
  beobachteten Verhalten bestätigt. Token- und Credit-Metriken bleiben getrennt;
  eine gültige Token-Aussage macht keine Credit-Aussage gültig und umgekehrt;
  Credits werden weder aus Tokens noch aus Worker-Werten abgeleitet.
- Diff-Prüfung: W-P1-8 betrifft ausschließlich `tools/ab` und
  `docs/benchmarks/AB.md`; keine Änderung an Worker-Laufzeitpaketen.

### Restbefunde der Gegenprüfung (nicht P1, nicht release-blockierend für AP C)

- **L-1:** Ein `delegated=true` auf einem nicht-eligible Paar wird ausgewiesen
  (`delegated_parts_without_eligibility_b`), löst aber allein keinen Blocker aus;
  in einer Serie mit gültigem eligible-Paar bleibt sie gültig. In `AB.md`
  dokumentiert; als strikte Kontrollpaar-Regel wäre es eine bewusste Verschärfung
  für v0.0.7.
- **L-2:** Duplikat-Varianten brechen die CLI weiterhin mit Exit 2 und leerer
  Zusammenfassung ab; `duplicate_variants`/`no pairs` sind nur über `evaluate`
  erreichbar (vorbestehend W-P2-17).
- **L-3:** Explizite `0` bei `master_duration_s`/`master_correction_min` bleibt
  „unknown“ (vorbestehend W-P2-17).
- **L-4:** Negative Rohwerte (z. B. negative Master-Tokens oder negative
  Worker-Fehlerzähler) sind nicht validiert; ein negatives Token-Feld kann
  rechnerisch eine positive Einsparung erzeugen. Das ist der in der Triage
  W-P2-17 `später/v0.0.7` zugeordnete Robustheitsrest, nicht Teil der
  W-P1-8-Gültigkeitsbedingungen.
- **L-5:** Partielle Worker-Akzeptanz (mindestens ein akzeptiertes Ergebnis bei
  mehreren Ergebnissen) gilt als konsistentes akzeptiertes Worker-Ergebnis; die
  Akzeptanzquote wird getrennt ausgewiesen. `AB.md` beschreibt diese Schwelle.
- **L-6 (W-P1-7):** Paginierung bleibt limit-basiert (max. 100, neueste zuerst,
  kein Offset/Cursor); `request_id` ist je `(client, request_id)` eindeutig, ein
  Lookup über alle Clients kann daher gleichnamige Aufträge mehrerer Clients
  liefern. `duration_ms` erscheint bei unbekannter Dauer nun explizit als `null`;
  Konsumenten müssen das akzeptieren. MCP-Fehlertexte können weiterhin rohe
  SQL-Fehlertexte enthalten (vorbestehend, nach der Korrektur nicht ausgelöst).

## 6 · Commit-IDs

| Schritt | Commit |
|---|---|
| Ausgangsstand | `4b00856e27606ebed7d120daf3917c154834e544` (`4b00856`) |
| Implementierung W-P1-7 + W-P1-8 | `06dfd654a11422e1c12b5c4934d4bfe1a2873ab7` (`06dfd65`) |
| Abschlussdokumentation | unmittelbar folgender lokaler Commit (AP-C-Bericht, CHANGELOG, HANDOFF, ROADMAP, DELEGATION) |

Kein Push, kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Aufrufe.

## 7 · Verbleibende Einschränkungen

- **W-P1-7:** Paginierung bleibt limit-basiert (Default 20, max. 100, neueste
  zuerst); `request_id` ist nur je Client eindeutig, ein Lookup über alle Clients
  kann mehrere gleichnamige Aufträge liefern; `duration_ms` unbekannt = explizit
  `null`; per `Settle` gemessene Dauer `0` bleibt bekannter Nullwert. Die
  Usage-Aggregate (`usage.go`) zählen unbekannte Dauern weiterhin über
  `FinishedZero`, ohne Scan-Fehler; unverändert. Kein Schema-/Datenmigrationsbedarf.
- **W-P1-8:** Die Integritätsfelder `unauthorized_cloud_calls` und
  `double_bookings` sind je Datensatz Pflichtnachweis für eine gültige
  Wirtschaftlichkeitsaussage; Aufzeichnungen ohne sie bleiben rechenbar, sind
  aber fail-closed ungültig. Es gibt noch keine realen Messdaten; die Ziele
  mindestens 20 % tatsächliche Codex-Credit-Einsparung, Ziel 35 %, ambitioniert
  50 % und keine relevante Qualitätsverschlechterung sind unverändert, aber nicht
  nachgewiesen. Der A/B-Pilot braucht eine eigene Betreiberfreigabe.
- **Offene P2/Info-Reste** (nicht AP C): W-P2-17-Restpunkte siehe L-1..L-5
  (negative Rohwerte, explizite 0 bei Dauer/Korrektur, Duplikat-CLI,
  `pairs` zählt unvollständige Paare mit; `complete_pairs` neu), ferner die
  übrigen P2-Punkte laut [P2-Triage](V0_0_6_FINALE_P2_TRIAGE.md), die
  AP-B-Restgrenzen F1′/F2″/F5 sowie die dokumentierten AP-A-Grenzen
  (Single-Writer-CAS-Fenster, `-race`-Lauf nicht in AP C wiederholt).
- **Qualifikationsgrenzen:** Keine echte Cloud-/Qoder-Laufzeit, keine
  Live-Provider-Aufrufe, kein Deployment, keine NAS-Prüfung, kein Push. Für AP C
  wurde kein `-race`-Lauf wiederholt; die geänderten Pfade (Ledger-Lesepfad,
  eigenständiges Analysewerkzeug) führen keine neuen Nebenläufigkeitskonstrukte
  ein. Der Linux-`-race`-Lauf bleibt ein eigener Nachweis vor einer Freigabe.
- **Arbeitspaket D** wurde nicht begonnen.

## 8 · Abschlussbewertung

**GO für Arbeitspaket C (W-P1-7 und W-P1-8)** auf dem qualifizierten Stand
`06dfd65`, bestätigt durch die unabhängigen Gegenprüfungen in isolierten Klonen.

**Bewertung der Worker-seitigen P1-Blocker:** Auf Grundlage der vollständigen
5c-Befundmatrix und der qualifizierten Arbeitspakete sind **sämtliche bekannten
Worker-seitigen P1-Blocker geschlossen**:

- W-P1-1..W-P1-3: AP A (`5de33b0`), qualifiziert im
  [AP-A-Bericht](V0_0_6_FINALE_REMEDIATION_REPORT.md).
- W-P1-4..W-P1-6: AP B (`662f372`, `6d18c53`, `3e2c696`), qualifiziert im
  [AP-B-Bericht](V0_0_6_AP_B_REPORT.md) und der
  [unabhängigen Gegenprüfung](V0_0_6_AP_B_COUNTER_CHECK.md).
- W-P1-7..W-P1-8: AP C (`06dfd65`), qualifiziert in diesem Bericht und den
  unabhängigen Gegenprüfungen.

**Keine Gesamtfreigabe für v0.0.6.** Der Gesamtrelease bleibt ausdrücklich
**NO-GO**: Nicht-Worker-Punkte der 5c-Nachprüfung (CK-Autorisierung, NAS- und
Deployment-Fragen) sind nicht Bestandteil von AP C und wurden hier nicht
bewertet; tatsächliche Codex-Credit-Einsparungen sind nicht gemessen; die
P2-Restpunkte und die `-race`-Bestätigung des finalen Stands stehen aus; kein
Push, kein Deployment, keine NAS-Arbeit. Arbeitspaket D ist nicht begonnen.

**STOP.**
