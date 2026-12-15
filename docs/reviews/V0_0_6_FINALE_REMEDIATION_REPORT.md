# Worker MCP v0.0.6 · Finale Remediation Arbeitspaket A (W-P1-1..W-P1-3)

**Stand 15.12.2026 · lokal qualifiziert.** Ausgangscommit `db33df1`, finaler Implementierungscommit `5de33b04ea578674f9cc6fc29d236e31322be5e9` (die Befunde der unabhängigen GREEN-Prüfung eines ersten verdichteten Stands sind darin eingearbeitet). Verbindliche Quelle: [Phase-5c-Nachprüfung](V0_0_6_PHASE5C_WORKER_REVIEW.md). Umgesetzt wurde ausschließlich Arbeitspaket A (W-P1-1 Audit-Integrität, W-P1-2 Revisionen/Persistenz, W-P1-3 Fremdkonfiguration). W-P1-4 bis W-P1-8 wurden nicht implementiert. Die 19 P2-Befunde wurden klassifiziert ([Triage](V0_0_6_FINALE_P2_TRIAGE.md)) und nur dort mitgenommen, wo sie direkt am AP-A-Änderungsvertrag hängen. Kein Push, kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Worker-/Provider-Aufrufe, keine `-race`-Behauptung.

## 1 · Ergebnis

| ID | Status | Kern der Korrektur | Nachweise |
|---|---|---|---|
| W-P1-1 Audit-Integrität | **behoben** | Durable Attempt-Vertrag: `config_apply_started` (Absicht) vor jeder Zustandsänderung, Datei atomar, Runtime-Swap, erst danach `config_applied`; jeder Fehlschlag schließt mit `config_apply_failed` (Attempt-ID, Change-Satz, Stage, `committed=false`). Kompensation ist nicht mehr der Schutz: Ein Prozessabbruch lässt höchstens eine offene Absicht zurück, die der Start gegen die Datei auflöst. | `TestFailedPersistenceNeverRecordsConfigApplied`, `TestBlockedFailureAuditLeavesNoAppliedEvent`, `TestBlockedAppliedAuditRollsBackTheAttempt`, `TestCrashAtApplyTransactionBoundaries` (4 Grenzen), `TestAuditFailureAbortsTheApply` |
| W-P1-2 Revisionen/Persistenz | **behoben** | Attempt-ID (eindeutig, in Event + Datei) ist semantisch von der committeten Konfigurationsrevision getrennt. Die Dateirevision ist die Konkurrenzbasis und wird übernommen; Antwort, Audit, `ConfigGet`, `Status` und Datei nennen dieselbe Revision. Fehlgeschlagene Versuche verbrauchen keine Revision; eine rückwärts laufende Fremddatei wird abgelehnt; eine externe Paralleländerung geht nicht verloren (CAS-Ablehnung + Retry). Swap-/Audit-Fehler rollen Datei und Runtime zurück; die Reconciliation bestätigt nur bei exakter Übereinstimmung von Attempt-ID und Target-Revision. | `TestFailedAttemptDoesNotConsumeRevisionOrReuseAttemptID`, `TestForeignFileRevisionAndDynamicDiffAreAdopted`, `TestForeignRevisionRegressionIsRefused`, `TestConcurrentExternalOverrideIsNotLost`, `TestRuntimeSwapFailureRollsBackFileAndAttempt`, `TestReconciliationDoesNotConfirmRevisionMismatch` |
| W-P1-3 Fremdkonfiguration | **behoben** | Fremde Overrides werden vor Übernahme klassifiziert: unbekannte, Neustart- und Secret-Schlüssel werden verworfen, nicht persistiert und nicht in Antwort/Audit ausgegeben (nur `rejected_field_count`); gültige dynamische Fremdwerte werden übernommen und erscheinen im Audit-Diff. Ungültige Fremdwerte werden nicht übernommen; die Datei wird bereinigt und bleibt startfähig. `ConfigGet` gibt nur dynamische Schlüssel aus. Stale Overrides entfernter Routen blockieren den Start nicht mehr und werden vom nächsten Apply entfernt. Auch ein Rollback nach fehlgeschlagenem Swap/Audit stellt nur den sanierten, startfähigen Vordateistand her (kein Secret kehrt auf die Disk zurück). | `TestForeignInvalidAndConfidentialFieldsAreFiltered`, `TestForeignInvalidValueIsDiscardedNotPersisted`, `TestConfigGetFiltersNonDynamicOverrides`, `TestRollbackSanitizesInvalidForeignFile`, `TestLoadStartupDropsOrphanRouteOverrides`, `TestOrphanRouteOverrideIsCleanedByNextApply` |

## 2 · Änderungsvertrag (kompakt)

- **Identität:** Jeder audited Apply erzeugt eine eindeutige `attempt_id` (Zeitstempel + Zufall), unabhängig von der Konfigurationsrevision. Die Datei trägt zusätzlich `attempt_id` der sie schreibenden Absicht.
- **Ereignisse:** `config_apply_started` (`state=started`, `completed=false`, `persisted=false`, `base_revision`, `file_revision`, `target_revision`, `changes`, `rejected_field_count`, ggf. `operator_release`), `config_applied` (`state=committed`, `committed=true`, `completed=true`, `revision=target_revision`, `persisted` nur bei tatsächlich in die Datei committeter Revision), `config_apply_failed` (`state=failed`, `committed=false`, `completed=true`, `persisted=false`, `stage`, `error`, `changes`).
- **Reihenfolge:** Validierung/Release-Gate/Route-Bau → Absicht → atomare Datei-Persistenz (Temp+Sync+Rename) → Runtime-Swap → `config_applied` → In-Memory-Commit/Nachsorge. Ein Fehler vor dem Swap schließt den Versuch ohne Zustandsänderung; ein Swap- oder Completion-Fehler rollt Datei (und Runtime) zurück.
- **Wahrheit bei Abbruch:** Die Datei ist beim Start die Quelle der effektiven Konfiguration. Die Start-Reconciliation sucht Absichten ohne Abschluss: Nur wenn die Datei die `attempt_id` trägt **und** ihre Revision exakt die `target_revision` des Versuchs ist, wird der Versuch als `config_applied` (`recovered=true`, Revision = Dateirevision) bestätigt; sonst als `config_apply_failed` (`stage=interrupted`, `committed=false`, Revision = tatsächliche Revision nach dem Start, bei abweichender Datei-Attempt-ID mit Mismatch-Fehler). Ein zweiter Neustart erzeugt keine Duplikate; Legacy-Events ohne `attempt_id` bleiben unangetastet.
- **Revision:** `revision` in `config_applied` = committete Revision = Dateirevision = `ConfigGet`/`Status`/Antwortrevision; `revision == target_revision` gilt auch für recovered-Commits. `file_revision` ist die Konkurrenzbasis vor dem Versuch, `target_revision = file_revision+1`, `base_revision` die laufende Revision vor dem Versuch. Eine Datei mit Revision kleiner als die laufende Revision wird abgelehnt.
- **Fremddatei:** Klassifikation gegen die effektive Konfiguration; ungültige Schlüssel werden vor dem Merge entfernt; Werte werden über `config.Load` validiert (bei ungültigen Fremdwerten wird der Fremdinhalt verworfen und nur der Patch auf den laufenden Zustand angewandt). Die danach geschriebene Datei besteht ausschließlich aus lauffähigen dynamischen Feldern. Das Rollback-Ziel wird vorab saniert: enthielt die Vordatei ungültige/Secret-Schlüssel oder nicht ladbare Fremdwerte, werden diese beim Zurückrollen nicht wiederhergestellt (gültige ladbare Fremd-Overrides bleiben erhalten, sonst gilt der laufende Zustand).
- **Grenze ohne Datei:** Ohne `WORKER_CONFIG_FILE` bleibt ein Runtime-Apply möglich, wird aber in Antwort und Audit explizit als `persisted:false` markiert (W-P2-12(b), dokumentierte Grenze).

## 3 · RED-Nachweise auf `db33df1`

Unabhängige Reproduktion durch den Prüfer in einem temporären Clone (`.remediation-tmp/red`, HEAD `db33df1`); 7/7 Proben schlugen mit den Review-Befunden fehl:

| Gegenprobe | Ist-Ausgabe auf `db33df1` |
|---|---|
| Lead-Probe 1 (Fremddatei rev 7 + Secret) | `apply_err=<nil>`; `resp.revision=1`, `disk.revision=8`, `configget.revision=1`, `audit.revision=1`; Secret in Disk und `ConfigGet`; fremde dynamische Änderung nicht im Audit-Diff; `LoadStartup` → „not a runtime-applyable field“ |
| Lead-Probe 5 (Fehlschlag + Erfolg) | zwei `config_applied` mit Revision 1, `config_apply_failed` rev 1 ohne Change-Satz/Attempt; `resp2.revision=1` |
| Audit A1 (Kompensation blockiert) | SQLite-Trigger blockiert `config_apply_failed`; Persistenzfehler → `applied=1 failed=0` |
| Audit A2 (Prozessabbruch) | Helferprozess `os.Exit(42)` in `file.save`; Datei fehlt, `applied=1 failed=0`, Neustart alt (Revision 0, 2048 Tokens) |
| Audit A4/A5 (Swap-Fehler) | Datei rev 1 neu, Runtime rev 0 alt; `config_apply_failed` stage `runtime_swap`; Neustart übernimmt 1024; `ConfigGet` mischt Revision 0 mit Datei-`updated_by` |
| Nächster Audit-Diff nach Swap-Fehler | „`WORKER_MAX_OUTPUT_TOKENS: 1024 -> 512`“, obwohl die Runtime vorher 2048 hatte; Revision 1 vs. Datei 2 |
| Dynamic 4 (Fremdänderung) | Fremder `WORKER_PROFILE_QUALITY=high` übernommen, aber `foreign_dynamic_in_audit=false` |

Zusätzlich wurden die neuen Contract-Tests (`internal/admin/contract_test.go`, nur API/Datei/Ledger) gegen `db33df1` ausgeführt: 7/7 FAIL (u. a. `a failed apply was recorded as config_applied`, `config_applied=2 config_apply_failed=1, want 1 and 1`, `response revision = 1, want 8`, `an older foreign revision was accepted and overwritten`).

## 4 · GREEN-Nachweise auf `5de33b0`

- `go test ./internal/admin -run '<Contract/Recovery/Crash/Audit/Foreign>' -count=1 -v`: alle 22 genannten Vertragstests grün; `TestCrashAtApplyTransactionBoundaries` mit 4/4 Grenzen (`beforePersist`, `afterPersist`, `beforeAuditApplied`, `afterAuditApplied`) grün, `TestRollbackSanitizesInvalidForeignFile` mit 2/2 Pfaden (`runtime_swap`, `audit`) grün, `TestReconciliationDoesNotConfirmRevisionMismatch` grün.
- `go test ./... -count=1`: 23 Pakete mit Tests grün, 2 Pakete ohne Tests; keine Fehler. Die drei früheren OpenRouter-Hintergrundproben laufen jetzt gegen ein Loopback-Fixture (`127.0.0.1:1`) und die Suite ist ohne Proxy vollständig offline.
- `go vet ./...`: ohne Befund. `gofmt -l` auf den geänderten Go-Dateien: ohne Befund.
- Unabhängige GREEN-Verifikation durch den Prüfer: first pass auf dem ersten verdichteten Stand — **GO für AP A** (15/15 eigene Proben, Invarianten-Checker grün), mit vier P2-Randbefunden und einem Doku-Nit; daraus wurden F2 (Rollback stellte fremdes Secret wieder her), F3 (Reconciliation bestätigte abweichende Revision), die `persisted`-Semantik und der Doku-Nit in `5de33b0` behoben. Nachverifikation von `5de33b0`: **GO für AP A**; Offline-Suite, `go vet` und `gofmt` grün; 17/17 unabhängige Proben inkl. Invarianten-Checker und 17/17 Lead-Contract-/Recovery-Tests grün; F2/F3, `persisted`-Semantik und Doku-Nit geschlossen bestätigt; F1/F4/F5 wie dokumentiert offen.

## 5 · Abdeckung der geforderten Testklassen

| Gefordert | Tests |
|---|---|
| Prozessabbruch an Transaktionsgrenzen | `TestCrashAtApplyTransactionBoundaries` (4 Häkchen, echter Kindprozess mit `os.Exit(42)` und Neustart) |
| Fehlgeschlagene Persistenz / Runtime-Umschaltung | `TestFailedPersistenceNeverRecordsConfigApplied`, `TestFailedApplyIsNotRecordedAsApplied`, `TestRuntimeSwapFailureRollsBackFileAndAttempt`, `TestBlockedAppliedAuditRollsBackTheAttempt`, `TestRollbackSanitizesInvalidForeignFile` |
| Fehlgeschlagene Audit-Schreibvorgänge | `TestAuditFailureAbortsTheApply` (Absicht nicht schreibbar), `TestBlockedFailureAuditLeavesNoAppliedEvent` (Kompensation blockiert), `TestBlockedAppliedAuditRollsBackTheAttempt` (Completion blockiert) |
| Neustart und Wiederherstellung | Crash-Grenzen, `TestRuntimeSwapFailureRollsBackFileAndAttempt`, `TestStartupReconciliationIgnoresLegacyEvents`, `TestReconciliationDoesNotConfirmRevisionMismatch`, `TestOrphanRouteOverrideIsCleanedByNextApply`, `TestOverridesResumeAfterRestart` |
| Konkurrierende externe Override-Änderungen | `TestConcurrentExternalOverrideIsNotLost`, `TestFileSaveDetectsConcurrentChange`, `TestForeignRevisionRegressionIsRefused`, `TestForeignFileRevisionAndDynamicDiffAreAdopted` |
| Ungültige und vertrauliche Konfigurationsfelder | `TestForeignInvalidAndConfidentialFieldsAreFiltered`, `TestForeignInvalidValueIsDiscardedNotPersisted`, `TestConfigGetFiltersNonDynamicOverrides`, `TestNoSecretsInReadViews`, `TestStartupRefusesForeignOverrideFile`, `TestLoadStartupDropsOrphanRouteOverrides` |

## 6 · P2-Klassifikation und Grenzen

Die vollständige Klassifikation der 19 P2-Befunde steht in [V0_0_6_FINALE_P2_TRIAGE.md](V0_0_6_FINALE_P2_TRIAGE.md). Durch AP A berührt:

- **W-P2-12(a)** (ConfigGet-Mischung, Commit-/Fehlerreihenfolge, Swap-Fehler): Rollback und metadatenkonsistentes `ConfigGet` (Datei-Metadaten nur bei Revision = laufende Revision).
- **W-P2-12(b)** (`file==nil`): Antwort/Audit `persisted:false`; die Grenze bleibt dokumentiert.
- **W-P2-11** (Abbruchgrenze): zusätzlicher `ctx.Err()`-Check nach dem Lock und vor dem Start des Versuchs; ein Abbruch während blockierter Audit-/Persistenz-/Swap-I/O verhindert den Commit weiterhin nicht (dokumentiert).
- **W-P2-16(iv)** (Orphan-Overrides entfernter Routen): werden beim Start ignoriert/gezählt und vom nächsten Apply aus der Datei entfernt; falsch geformte Felder konfigurierter Routen sowie unbekannte globale/Secret-Schlüssel brechen den Start weiterhin laut ab.
- **W-P2-18 (Offline-Teil)**: die drei Routen-Tests laufen gegen Loopback; die Doku-Punkte (u. a. `AGENTS.md:26`) bleiben offen.

Nicht umgesetzt (bewusst): W-P1-4 bis W-P1-8; die übrigen P2-Befunde laut Triage. Restrisiken: Cross-Prozess-CAS (`read→check→temp→rename`, W-P2-16(iii)) bleibt bei mehreren Schreibern auf derselben Datei ein kleines Fenster (Single-Writer-Annahme); ein Orphan-Override einer entfernten **verschachtelten** Route (z. B. `unit-or` bei konfiguriertem `unit`) fällt unter die bekannte Präfixkollision W-P2-15 und bricht den Start weiterhin laut ab; der Audit-Vorherwert ungesetzter Env-Felder nennt weiterhin `unset` statt des effektiven Defaults (vorbestehend, W-P3); ein Rollback-Fehler nach Completion-Audit lässt den Versuch absichtlich offen für die Start-Reconciliation; ein Verlust des Ledgers macht eine Datei-Attribution unmöglich; ein `-race`-Lauf wurde mangels CGO/gcc nicht wiederholt und bleibt vor Freigabe zu bestätigen.

**STOP.**
