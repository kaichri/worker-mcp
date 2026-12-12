# Gezielte Nachprüfung für DeepSeek · v0.0.1 nach Remediation

**Auftrag für eine unabhängige Zweitprüfung.** Stand 12.12.2026. Grundlage sind der unveränderte [Review](V0_0_1_DEEPSEEK_REVIEW.md) und der [Remediation-Bericht](V0_0_1_REMEDIATION_REPORT.md). Diese Nachprüfung ersetzt keine neue Vollanalyse.

## Umfang

Nur die beiden HIGH-Befunde und die veränderten MEDIUM-Bereiche:

1. **H-1** — Siedlung nach Client-Abbruch, Shutdown und während des Settlements.
2. **H-2** — Go-Patchstand, Basisimage-Digest und `govulncheck`.
3. **M-1** — zwei getrennte Ratengrenzen und ihre Defaults.
4. **M-2** — Input-Overhead, Minimum 32 und Ausweis als Reservierung.
5. **M-3** — lokale Unterbefehle `backup`, `verify`, `blocks`, `unblock`.
6. **M-4** — Restore-Runbook und der lokale Drill.

Die LOW-Befunde L-1 bis L-8 sind behoben, L-9 ist begründet verschoben, L-10 teilweise. Sie sind nur zu prüfen, wenn ein Fehler in der Umsetzung auffällt.

## Prüffragen

- **H-1:** Gibt es nach der Korrektur noch einen Pfad, in dem ein möglicherweise abgerechneter Versuch als `released` endet oder ein abgerechneter Auftrag erneut versendet wird? Ist die Siedlung gegen Abbruch vor, während und nach dem Provideraufruf sowie während des Settlements abgesichert, und bleibt der Schreibvorgang zeitlich begrenzt?
- **H-2:** Stimmen `go.mod`, Basisimage-Digest, Laufzeitimage und Dokumentation überein? Bleibt `go.sum` unverändert?
- **M-1:** Zählt Discovery nur noch im Transportzähler? Werden abgelehnte Aufträge vor jeder Reservierung und vor jedem Provideraufruf gestoppt? Bleibt ein Duplikat-Replay ohne neue Abrechnung?
- **M-2:** Ist ein Bound ohne Overhead weiterhin möglich? Wird ein nicht verifizierbarer Bound als `BUDGET_UNVERIFIED` behandelt statt als Kostendeckel dargestellt?
- **M-3:** Kann eine gesperrte Route ohne Betreiberentscheidung und ohne Audit-Eintrag freigegeben werden? Verweigert `unblock` bei ungeklärten Versuchen?
- **M-4:** Ist das Runbook mit den dokumentierten Befehlen ausführbar, einschließlich Eigentümer 10001, Rechten 0700/0600, Integritätsprüfung, Erhalt ungeklärter Reservierungen, Duplikatschutz und Rollback?

## Belege für die Prüfung

- Code: `internal/execute/service.go`, `internal/ledger/ledger.go`, `internal/mcpx/server.go`, `internal/httpx/guard.go`, `internal/config/config.go`, `internal/auth/auth.go`, `internal/policy/policy.go`, `internal/provider/openrouter/openrouter.go`, `cmd/worker-mcp/main.go`, `Dockerfile`.
- Tests: `go test -count=1 ./...`, frischer Race-Lauf über `docker build --target race --no-cache-filter race`, `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`.
- Container: Mock-Provider, lokale HTTP-Testserver, `scripts/mcp_smoke.py`, `scripts/codex_mcp_check.py`, `docs/runbooks/RESTORE.md`.

## Grenzen

Keine Änderung am Anwendungscode, keine eigenständigen Fehlerkorrekturen, keine Änderung bestehender Sicherheitsanforderungen, keine abrechenbaren Provider-Aufrufe, kein Auslesen produktiver Zugangsdaten, keine NAS-Änderungen, keine Git-Commits oder Pushes, keine Implementierung von v0.0.2. Ausschließlich Mock-Provider und lokale Testserver. Die Synology bleibt unangetastet.

## Erwartetes Ergebnis

Eine kurze Tabelle je Prüffrage mit `BESTÄTIGT`, `PRÄZISIERT` oder `NICHT BESTÄTIGT`, dazu je Beanstandung: Datei und Zeile, beobachtetes Verhalten, Reproduktionsbefehl und Einstufung. Keine neuen Befunde außerhalb des genannten Umfangs. STOP nach der Nachprüfung.
