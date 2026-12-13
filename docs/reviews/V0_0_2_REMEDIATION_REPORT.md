# Worker MCP v0.0.2 – Remediation-Bericht zum unabhängigen Review

**Stand 13.12.2026 · lokal qualifiziert.** Grundlage ist der unveränderte [DeepSeek-Review](V0_0_2_DEEPSEEK_REVIEW.md), gesichert in Commit `ee1a40b`. Die Korrekturen liegen in Commit `71ed02e` (Code und Tests). Die Container-Isolation nach Abschnitt 6 des Reviews kam in `d42dbfc` dazu; ihr Qualifikationsstand steht im [Isolationsbericht](V0_0_2_ISOLATION_REPORT.md). Kein abrechenbarer Provider-Aufruf, kein Deployment, kein Git-Push, keine NAS- oder Netzwerkänderung, keine Implementierung von v0.0.3. Die Qoder-Route bleibt deaktiviert.

## 1. Ergebnisüberblick

| ID | Befund | Status | Kern der Korrektur | Regressionstest |
| --- | --- | --- | --- | --- |
| M-1 | Prompt als positionales Argument in `argv` | FIXED | Prompt reist über die Standardeingabe der gepinnten CLI im dokumentierten `stream-json`-Eingabeformat; Rahmen in `internal/provider/qoder/input.go` neu | `TestPromptIsNotVisibleInTheProcess`, `TestBuildInputFrames`, `TestBuildInputRejectsOversizedFrames`, `TestInputDeliveryGuard`, `TestControlFrames` |
| M-2 | Widersprüchliche Topologie-Aussagen in `DEPLOYMENT.md` | FIXED | Alle drei Stellen auf einen Stand gebracht: Isolation entschieden, Kontrollkanal UDS, getrenntes Egress-Netz, kein veröffentlichter Port | Dokumentenabgleich |
| M-3 | Messschritt 4 nicht ausführbar wie beschrieben | FIXED | Stufe A geteilt in A-offline und A-container; C4 als „Core über TCP nicht erreichbar“; C5 mit Mechanismus oder als offen; B5 und B9 umklassifiziert; B2-Köder im Namensraum des Adaptercontainers | Planrevision in [Messschritt 4](../poc/V0_0_2_STEP4_TEST_PLAN.md) |
| L-1 | Berichteter Betrag einer ungebundenen Einheit zählt nicht im Monatsfenster | FIXED | `Settle` legt die Fenster-Reservierungszeile nach, wenn ein berichteter Betrag ohne Reservierung eintrifft; im Zustand `held` zählt der größere Wert aus Reservierung und Bericht | `TestReportedAmountOfAnUnboundUnitCountsInTheWindow`, `TestHeldAttemptCountsReportedAmountAboveTheBound`, `TestHeldAttemptWithoutReportedAmountKeepsTheBound` |
| L-2 | `budget.usd` bleibt auf der Credit-Route wirkungslos und unkenntlich | FIXED | Policy zeichnet die Anfrageangabe getrennt und lehnt `budget.usd` auf einer Credit-Route mit `VALIDATION` ab; Schemabeschreibung sagt es ausdrücklich | `TestCreditRouteRejectsAnExplicitUSDBudget` |
| L-3 | Aufräumfehler überdeckt die Abbruchklassifikation | FIXED | Die ursprüngliche Klassifikation bleibt erhalten; der Aufräumbefund wird als zusätzliche Unsicherheit angehängt und sperrt eine sonst brauchbare Antwort weiterhin | `TestCleanupFailureKeepsTheOriginalClassification`, `TestCleanupFailureStillFailsAUsableAnswer` |
| L-4 | Erzwungenes Herunterfahren: Siedlung kann gegen `db.Close()` laufen | FIXED | Kein Auftrag startet nach dem Shutdown noch in den Slot; nach dem Schließen des Providers wartet `finishShutdown` bis zum Siedlungszeitraum, bevor die Datenbank geschlossen wird | `TestOrderWaitingForTheSlotDoesNotStartAfterShutdown`, `TestFinishShutdownSettlesAnOrderThatWasAlreadySent` |
| L-5 | `WORKER_QODER_MODEL_ID` erforderlich, aber undokumentiert | FIXED | Beispielkonfiguration nennt den konkreten Wert `qfmodel` für die gepinnte CLI, getrennt für Core und Adapter | Doku-Abgleich |

## 2. Zu M-1 im Detail

Der Auftragstext steht weder in `argv` noch in der Prozessumgebung. Der Adapter schreibt zwei Rahmen auf die Standardeingabe: einen Steuerungsrahmen mit der Auftragsnummer und einen Nutzrahmen mit dem Text. Die Auslieferung ist gegen einen zu frühen Schreibabbruch abgesichert, die Rahmengröße ist begrenzt. Das Flag-Set der Laufzeit blieb unverändert; es wurden keine undokumentierten Schnittstellen eingeführt.

Zwei Grenzen bleiben und sind in [SECURITY](../../SECURITY.md) und [DEPLOYMENT](../../DEPLOYMENT.md) ausgesprochen: Innerhalb des Adaptercontainers bleibt der Prompt für dieselbe UID und für Root auf dem Host sichtbar, und die Laufzeit schreibt prompttragende Sitzungsdateien in das Auftragsverzeichnis, das nach jedem Auftrag entfernt wird. Der Nachweis „kein Prompt in Core-Protokollen“ bleibt Pflicht. Die Frage an den Hersteller, ob `--print` den Prompt von stdin liest, ist damit für den genutzten Pfad beantwortet; eine Antwort zu weiteren Modi steht weiter aus.

Der Container-Nachweis ist gemessen: Im Qualifikationslauf steht der Prompt weder in `argv` noch in der Umgebung des Laufzeitprozesses, und im `/tmp` des Adapters bleibt nach dem Auftrag kein Promptrest zurück. Siehe [Isolationsbericht](V0_0_2_ISOLATION_REPORT.md).

## 3. Prüfung nach der Korrektur

| Prüfung | Ergebnis |
| --- | --- |
| `gofmt -l .` | keine Ausgabe |
| `go vet ./...` | ohne Befund |
| `go test -count=1 ./...` | 19 Pakete, davon 18 mit Prüfungen; 556 ausgeführte Prüfungen einschließlich Unterprüfungen, 0 fehlgeschlagen, 5 übersprungen |
| übersprungen | `TestSocketModeIsRestricted`, `TestInferTerminatesAnUnresponsiveProcess`, `TestInferEndsLeftoverDescendants`, `TestCloseTerminatesLiveProcesses`, `TestCloseDuringProcessStartLeavesNoProcess` – alle Unix-abhängig, im Linux-Lauf ausgeführt |

Die vollständigen Messwerte dieser Stufe, einschließlich Linux-Lauf, Race-Lauf, Builds und Container-Qualifikation, stehen im [Isolationsbericht](V0_0_2_ISOLATION_REPORT.md) und in [HANDOFF](../../HANDOFF.md).

## 4. Abgrenzung

Kein Befund des Reviews wurde heruntergestuft, keine Prüfung entfernt und keine Grenze gelockert. Die Urteile des Reviews zu Dogfooding, authentifizierten Negativtests, dynamischem Routing und Synology-Betrieb gelten unverändert; die Qoder-Route bleibt deaktiviert, weil die Egress-Durchsetzung und die Nachweise mit der echten Laufzeit ausstehen.

Ein neuer Befund ist bei der Qualifikation der Container-Isolation aufgefallen und gehört nicht zu diesem Review: Der Core gibt einen Client-Abbruch nicht an einen laufenden Auftrag weiter. Die Ursache liegt in der MCP-Bibliothek, die die Verbindungstrennung nur bei Protokollversion 2026-07-28 oder neuer an den Handler-Kontext bindet; die Clients dieses Projekts sprechen 2025-06-18. Der Adapter bricht bei eigenem Verbindungsabbruch sofort ab, der Core läuft bis an die gesetzte Grenze. Der Befund ist gemessen, beschrieben und im [Isolationsbericht](V0_0_2_ISOLATION_REPORT.md) sowie in [HANDOFF](../../HANDOFF.md) als offene Entscheidung geführt.
