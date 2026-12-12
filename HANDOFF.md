# Übergabe · v0.0.1 nach Review-Remediation, lokal qualifiziert

**12.12.2026 · STOP nach der lokalen Requalifikation.** Kein abrechenbarer Aufruf, kein produktives Deployment, kein Git-Push, keine Implementierung von v0.0.2, kein Qoder-Adapter. Die früheren Stände aus Phase 0B.4 bleiben in [PHASE_0B4](docs/poc/PHASE_0B4.md) und [LIVE_RESULTS](docs/poc/LIVE_RESULTS.md) erhalten.

## Stand

1. **Code.** Der unabhängige [DeepSeek-Review](docs/reviews/V0_0_1_DEEPSEEK_REVIEW.md) ist unverändert in Commit `ecd4674` gesichert. Die Korrekturen liegen in Commit `c12f4f4`; der Commit mit diesem Dokument enthält Bericht und Betriebsdokumente.
2. **Befunde.** H-1, H-2, M-1 bis M-4 und L-1 bis L-8 sind behoben, L-9 ist begründet verschoben, L-10 teilweise. Details, Begründungen, Tests und Restrisiken stehen im [Remediation-Bericht](docs/reviews/V0_0_1_REMEDIATION_REPORT.md).
3. **Prüfung.** Format, Analyse, 124 Testfunktionen mit 218 ausgeführten Tests, frischer Linux-Race-Lauf, `govulncheck` ohne Befund, zwei saubere Builds mit identischem Binary, Containerbetrieb, Protokoll, Codex-Protokoll, Ratengrenzen, Absturzwiederherstellung, Duplikatschutz sowie Sicherung und Restore sind lokal geprüft und im Bericht mit gemessenen Werten festgehalten.
4. **Nicht geprüft.** Kein echter Provideraufruf, kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, keine Zielhardware, keine 24-Stunden-Beobachtung, keine Restore-Probe auf der NAS.

## Offen

1. **Erster echter Aufruf.** Vorbereitet in [V0_0_1_FIRST_DELEGATION](docs/V0_0_1_FIRST_DELEGATION.md), mit Modellvorschlag, Budgetvorschlag, Messblatt, Ratengrenzen und Abbruchregeln. Er braucht eine separate Freigabe.
2. **Nachprüfung.** Der Auftrag für eine gezielte DeepSeek-Nachprüfung liegt in [V0_0_1_DEEPSEEK_FOLLOWUP](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP.md) und ist noch nicht ausgeführt.
3. **NAS-Einsatz.** TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe mit Prüfsummen und Zeilenzahlen, Lastprofile, 24-Stunden-Beobachtung und Portkonfliktprüfung für 18082 stehen aus.
4. **Sicherheitszielbetrieb.** OAuth-Zielbetrieb, Qoder-Profil mit Negativbeleg und die Retention für andere Datenklassen sind offen.
5. **Go-Patchstand.** 1.27.5 ist eingespielt und im Image gepinnt. Vor dem NAS-Einsatz ist `govulncheck` erneut auszuführen.

## Nächste Schritte nach Freigabe

1. Gezielte DeepSeek-Nachprüfung durchführen lassen und Befunde abarbeiten.
2. Ersten echten Aufruf mit frischem Schlüssel, hartem Limit und Kontoabgleich ausführen.
3. TLS- und Proxy-Pfad, zweites LAN-Gerät und gesperrtes Netz prüfen.
4. Vor einem NAS-Einsatz die Schritte aus [Deployment](DEPLOYMENT.md) abarbeiten, einschließlich Restore-Probe nach [Runbook](docs/runbooks/RESTORE.md) und 24-Stunden-Beobachtung.

## Betreiberentscheidungen

- Freigabe des ersten echten Aufrufs und des Testmodells
- Freigabe der DeepSeek-Nachprüfung
- Zeitpunkt des NAS-Einsatzes
- Umgang mit Retention und Löschpfad für andere Datenklassen

Keine Entscheidung wird durch diesen Stand vorweggenommen. Testzugänge sind nach Gebrauch beim Betreiber zu widerrufen. Kein Zugriff auf produktives CK MCP. Die Regeln aus [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) gelten unverändert.
