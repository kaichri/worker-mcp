# Übergabe · v0.0.1 nach Nachprüfung, lokal qualifiziert

**13.12.2026 · STOP nach Vorbereitung der ersten echten Delegation.** Kein abrechenbarer Aufruf, kein produktives Deployment, kein Git-Push, keine Implementierung von v0.0.2, kein Qoder-Adapter. Die früheren Stände aus Phase 0B.4 bleiben in [PHASE_0B4](docs/poc/PHASE_0B4.md) und [LIVE_RESULTS](docs/poc/LIVE_RESULTS.md) erhalten.

## Stand

1. **Code.** Der unabhängige [DeepSeek-Review](docs/reviews/V0_0_1_DEEPSEEK_REVIEW.md) ist unverändert in Commit `ecd4674` gesichert. Die Korrekturen liegen in Commit `c12f4f4`; Bericht und Betriebsdokumente in `952ec89`. Die gezielte [Nachprüfung](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) ist unverändert im Commit gesichert, der dieses Dokument enthält.
2. **Befunde.** H-1, H-2, M-1 bis M-4 und L-1 bis L-8 sind behoben und in der Nachprüfung unabhängig als geschlossen bestätigt. L-9 ist begründet verschoben, L-10 teilweise. Der einzige neue Befund N-1 betraf die Dokumentation der ersten Delegation: `verify` und `blocks` waren mit schreibgeschütztem Mount nicht ausführbar. Er ist korrigiert und mit einem isolierten Testvolume geprüft; Buchungen, Reservierungen und Duplikatschutz bleiben unverändert.
3. **Prüfung.** Format, Analyse, 124 Testfunktionen mit 218 ausgeführten Tests, frischer Linux-Race-Lauf, `govulncheck` ohne Befund, zwei saubere Builds mit identischem Binary, Containerbetrieb, Protokoll, Codex-Protokoll, Ratengrenzen, Absturzwiederherstellung, Duplikatschutz sowie Sicherung und Restore sind lokal geprüft und im [Remediation-Bericht](docs/reviews/V0_0_1_REMEDIATION_REPORT.md) mit gemessenen Werten festgehalten.
4. **Aufbewahrung.** Für die lokale Entwicklungsdatenbank gilt eine manuelle Regel: eigene Instanz, nur `synthetic` oder schriftlich `approved`, Ergebnisdaten höchstens 30 Tage, keine Einzelzeilen löschen, ungeklärte Buchungen bleiben. Siehe [Sicherheit](SECURITY.md). Ein Löschmechanismus existiert nicht; eine produktive Aufbewahrungsgarantie wird nicht ausgesprochen.
5. **Nicht geprüft.** Kein echter Provideraufruf, kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, keine Zielhardware, keine 24-Stunden-Beobachtung, keine Restore-Probe auf der NAS.

## Offen

1. **Erster echter Aufruf.** Vollständig vorbereitet in [V0_0_1_FIRST_DELEGATION](docs/V0_0_1_FIRST_DELEGATION.md): Auftrag, Argumente, Modellroute `deepseek/deepseek-v4-flash` über `azure`, Preise, Budgetgrenzen, Messblatt, Vor- und Nachprüfung, Abbruchregeln. Er braucht eine separate Freigabe und einen frischen, widerrufbaren Schlüssel mit endlichem Limit.
2. **NAS-Einsatz.** TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe mit Prüfsummen und Zeilenzahlen, Lastprofile, 24-Stunden-Beobachtung und Portkonfliktprüfung für 18082 stehen aus.
3. **Sicherheitszielbetrieb.** OAuth-Zielbetrieb, Qoder-Profil mit Negativbeleg und die Retention für andere Datenklassen sind offen.
4. **Go-Patchstand.** 1.27.5 ist eingespielt und im Image gepinnt. Vor dem NAS-Einsatz ist `govulncheck` erneut auszuführen.

## Nächste Schritte nach Freigabe

1. Ersten echten Aufruf mit frischem Schlüssel, hartem Limit und Kontoabgleich ausführen.
2. Ergebnis fachlich prüfen, `go test` selbst ausführen, Ledger und Anbieterkonto abgleichen, Schlüssel widerrufen.
3. TLS- und Proxy-Pfad, zweites LAN-Gerät und gesperrtes Netz prüfen.
4. Vor einem NAS-Einsatz die Schritte aus [Deployment](DEPLOYMENT.md) abarbeiten, einschließlich Restore-Probe nach [Runbook](docs/runbooks/RESTORE.md) und 24-Stunden-Beobachtung.

## Betreiberentscheidungen

- Freigabe des ersten echten Aufrufs, des Testmodells und des Budgetrahmens von 0,10 USD
- Zeitpunkt des NAS-Einsatzes
- Umgang mit Retention und Löschpfad für andere Datenklassen
- Start der Qoder-Anbindung nach [v0.0.2](docs/V0_0_2.md)

Keine Entscheidung wird durch diesen Stand vorweggenommen. Testzugänge sind nach Gebrauch beim Betreiber zu widerrufen. Kein Zugriff auf produktives CK MCP. Die Regeln aus [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) gelten unverändert.
