# Übergabe · v0.0.1 lokal qualifiziert

**12.12.2026 · STOP nach der lokalen Qualifikation.** Kein abrechenbarer Aufruf, kein produktives Deployment, kein Git-Push, keine Implementierung von v0.0.2. Der vorherige Stand aus Phase 0B.4 bleibt in [PHASE_0B4](docs/poc/PHASE_0B4.md) und [LIVE_RESULTS](docs/poc/LIVE_RESULTS.md) erhalten.

## Stand

1. **Code.** v0.0.1 ist in sieben Commits von `feae0fe` bis `b5e1b7f` auf `main` gesichert, ausgehend von `236b709`. Umfang und Begründungen stehen im [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md).
2. **Prüfung.** Format, Analyse, 105 Tests mit 92 Untertests, Race im Container, zwei saubere Builds, Containerbetrieb, Protokoll, Codex-Protokoll, Sicherheit, Budget, Wiederherstellung und Restore sind lokal geprüft und im Bericht mit tatsächlichen Werten festgehalten.
3. **Nicht geprüft.** Kein echter Provideraufruf, kein Codex-Agententest, kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, keine Zielhardware, keine 24-Stunden-Beobachtung.

## Offen

1. **Go-Patchstand.** `govulncheck` meldet vier Standardbibliotheksfunde in Go 1.27.4, behoben in 1.27.5. Ein Basisimage-Update ist laut [Deployment](DEPLOYMENT.md) nur nach Review zulässig und wurde nicht eigenmächtig durchgeführt.
2. **Erster echter Aufruf.** Vorbereitet in [V0_0_1_FIRST_DELEGATION](docs/V0_0_1_FIRST_DELEGATION.md), mit Modellvorschlag, Budgetvorschlag, Messblatt und Abbruchregeln. Er braucht eine separate Freigabe.
3. **Ratenlimit.** Der Standardwert von 30 Anfragen je 60 Sekunden ist für Codex knapp. Drei App-Server-Starts in einer Minute lösten `429` aus.
4. **Restore-Anweisung.** Verzeichnis und Datei müssen dem Benutzer 10001 gehören. Ein von Hand angelegtes Volume mit `root`-Eigentümer führt zum Startabbruch.
5. **Unabhängiger Review.** Der [Auftrag](docs/reviews/V0_0_1_DEEPSEEK_HANDOFF.md) für DeepSeek Flash Max ist vorbereitet und noch nicht ausgeführt.

## Nächste Schritte nach Freigabe

1. Unabhängigen Review durchführen lassen und Befunde abarbeiten.
2. Go-Patchstand und Basisimage nach Review anheben, danach Build und Tests wiederholen.
3. Ersten echten Aufruf mit frischem Schlüssel, hartem Limit und Kontoabgleich ausführen.
4. TLS- und Proxy-Pfad, zweites LAN-Gerät und gesperrtes Netz prüfen.
5. Vor einem NAS-Einsatz die Schritte aus [Deployment](DEPLOYMENT.md) abarbeiten, einschließlich Restore-Probe und 24-Stunden-Beobachtung.

## Betreiberentscheidungen

- Freigabe des ersten echten Aufrufs und des Testmodells
- Umgang mit dem Go-Patchstand
- Wert für das Ratenlimit bei Codex-Clients
- Zeitpunkt des NAS-Einsatzes

Keine Entscheidung wird durch diesen Stand vorweggenommen. Testzugänge sind nach Gebrauch beim Betreiber zu widerrufen. Kein Zugriff auf produktives CK MCP. Die Regeln aus [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) gelten unverändert.
