# Übergabe · v0.0.1 nach erster echter Delegation

**13.12.2026 · STOP nach Abschluss der ersten echten Delegation.** Genau ein abrechenbarer Aufruf ist erfolgt und ausgewertet. Kein weiterer abrechenbarer Aufruf, kein produktives Deployment, kein Git-Push, keine Implementierung von v0.0.2, kein Qoder-Adapter. Die früheren Stände aus Phase 0B.4 bleiben in [PHASE_0B4](docs/poc/PHASE_0B4.md) und [LIVE_RESULTS](docs/poc/LIVE_RESULTS.md) erhalten.

## Stand

1. **Code.** Der unabhängige [DeepSeek-Review](docs/reviews/V0_0_1_DEEPSEEK_REVIEW.md) ist unverändert in Commit `ecd4674` gesichert. Die Korrekturen liegen in Commit `c12f4f4`; Bericht und Betriebsdokumente in `952ec89`. Die gezielte [Nachprüfung](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) ist unverändert gesichert. Seit dem Aufruf wurde ausschließlich Dokumentation geändert.
2. **Befunde.** H-1, H-2, M-1 bis M-4 und L-1 bis L-8 sind behoben und in der Nachprüfung unabhängig als geschlossen bestätigt. L-9 ist begründet verschoben, L-10 teilweise. N-1 (`verify` und `blocks` mit schreibgeschütztem Mount) ist korrigiert und mit isoliertem Testvolume geprüft.
3. **Prüfung.** Format, Analyse, 124 Testfunktionen mit 218 ausgeführten Tests, frischer Linux-Race-Lauf, `govulncheck` ohne Befund, zwei saubere Builds mit identischem Binary, Containerbetrieb, Protokoll, Codex-Protokoll, Ratengrenzen, Absturzwiederherstellung, Duplikatschutz sowie Sicherung und Restore sind lokal geprüft und im [Remediation-Bericht](docs/reviews/V0_0_1_REMEDIATION_REPORT.md) mit gemessenen Werten festgehalten. Für die erste Delegation wurde keine erneute Testqualifikation durchgeführt, da ausschließlich Dokumentation geändert wurde.
4. **Erste echte Delegation.** Durchgeführt und vollständig gemessen, siehe [Ergebnisse](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md). Ein Auftrag, ein Versuch, kein Retry, kein Fallback, kein direkter OpenRouter-Aufruf.
5. **Aufbewahrung.** Für die lokale Entwicklungsdatenbank gilt eine manuelle Regel: eigene Instanz, nur `synthetic` oder schriftlich `approved`, Ergebnisdaten höchstens 30 Tage, keine Einzelzeilen löschen, ungeklärte Buchungen bleiben. Siehe [Sicherheit](SECURITY.md). Ein Löschmechanismus existiert nicht; eine produktive Aufbewahrungsgarantie wird nicht ausgesprochen.
6. **Nicht geprüft.** Kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, keine Zielhardware, keine 24-Stunden-Beobachtung, keine Restore-Probe auf der NAS, kein Dauerbetrieb.

## Erste echte Delegation in Kürze

| Merkmal | Wert |
| --- | --- |
| Auftrag | `request_id=live-1`, `data_class=synthetic`, `cloud_allowed=true`, Budget 0,01 USD |
| Modell / Endpunkt | `deepseek/deepseek-v4-flash` über `azure`, ZDR, `safety_retention: false`, keine Fallbacks |
| Tokens | 133 Input, 88 Output |
| Kosten | 0,00007721 USD gemeldet, 77 210 Nano-USD im Ledger gebucht, `cost_source=reported` |
| Laufzeit | 1435 ms im Ledger |
| Ledger | ein Versuch `booked`, keine offene Reservierung, keine Routensperre, `integrity=ok` |
| Fachliches Ergebnis | Test kompiliert, `go vet` ohne Befund, `go test` PASS, Mutationsprobe schlägt bei falscher Implementierung an |
| Nachbearbeitung | ein Zeichen: fehlendes abschließendes Zeilenende, deshalb `gofmt -l` |

Der Aufruf belegt die erste der drei Nachweise: erfolgreiche MCP-Inferenzdelegation. Er belegt nicht den Codex-Agententest (weiterhin mit Mock-Provider erbracht) und keine Astra-Token-Einsparung.

**Einschränkung Kostenabgleich.** Der Zähler des Testschlüssels und der Kontozähler zeigten nach dem Aufruf keine Veränderung, obwohl der Anbieter 0,00007721 USD gemeldet hat und das Ledger den Betrag gebucht hat. Der externe Abgleich ist damit über den Zähler nicht eindeutig; es wurde kein weiterer abrechenbarer Aufruf zur Klärung durchgeführt. Die Buchung bleibt als `booked` gebunden.

## Offen

1. **Testschlüssel.** Der Schlüssel ist im OpenRouter-Dashboard zu widerrufen; die lokale Schlüsseldatei unter `D:\tmp\live\secrets` ist danach zu entfernen. Der Schlüssel läuft am 2026-12-14T00:10:00Z ohnehin ab und ist auf 0,10 USD begrenzt.
2. **Entwicklungsinstanz.** Das Volume `worker-mcp-dev-data` enthält den Beleg dieser Delegation. Es gilt die manuelle Regel aus [Sicherheit](SECURITY.md), höchstens 30 Tage; ein Löschen ist eine Betreiberentscheidung.
3. **NAS-Einsatz.** TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe mit Prüfsummen und Zeilenzahlen, Lastprofile, 24-Stunden-Beobachtung und Portkonfliktprüfung für 18082 stehen aus.
4. **LAN- und WAN-Erreichbarkeit.** Verbindliche Anforderung der produktiven Version, keine optionale Erweiterung: Worker MCP muss wie das bestehende CK MCP im LAN und von außen über HTTPS erreichbar sein. Vorgaben, Vorbereitungsschritt und Abnahmekriterien stehen in [Deployment](DEPLOYMENT.md), die Sicherheitsregeln in [Sicherheit](SECURITY.md). Vor der Umsetzung ist die tatsächlich vorhandene CK-MCP-Netzwerk-, Authentifizierungs- und Reverse-Proxy-Konfiguration unter `/volume1/NAS/docker/mcp-server` und im [Referenzrepository](https://github.com/kaichri/synology-mcp-server) zu analysieren. Bevorzugte Richtung mit Entscheidungsvorbehalt: einheitliche externe HTTPS-URL für LAN- und WAN-Clients über den Synology Reverse Proxy und Port 443 mit dem bestehenden NAT-Loopback-Konzept, einheitliche OAuth-Resource-URL und Token-Audience, kein zusätzlicher LAN-Port, sofern technisch nicht erforderlich, keine Beeinträchtigung bestehender NAS-Dienste. Es wurden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt; die lokale Qualifikation von v0.0.1 ist davon nicht betroffen.
5. **Sicherheitszielbetrieb.** OAuth-Zielbetrieb, Qoder-Profil mit Negativbeleg und die Retention für andere Datenklassen sind offen.
6. **Go-Patchstand.** 1.27.5 ist eingespielt und im Image gepinnt. Vor dem NAS-Einsatz ist `govulncheck` erneut auszuführen.
7. **Migrations-Test.** Offen, es existiert nur Schema 1.

## Nächste Schritte nach Freigabe

1. Testschlüssel widerrufen und lokale Schlüsseldatei entfernen.
2. Für weiteres lokales Dogfooding die Auflagen aus der [Empfehlung](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md) einhalten: beaufsichtigt, nur `synthetic` oder schriftlich `approved`, eigene Instanz, kein zweiter Versuch bei Fehlern, Kostenabgleich über die Kontoabrechnung.
3. TLS- und Proxy-Pfad, zweites LAN-Gerät und gesperrtes Netz prüfen.
4. Vor einem NAS-Einsatz die Schritte aus [Deployment](DEPLOYMENT.md) abarbeiten, einschließlich Restore-Probe nach [Runbook](docs/runbooks/RESTORE.md) und 24-Stunden-Beobachtung.
5. Vor der Netzkonfiguration die CK-MCP-Konfiguration analysieren und die [Netzabnahme](DEPLOYMENT.md) vollständig bestehen.
6. Für v0.0.2 die Messschritte 1 bis 3 aus [v0.0.2](docs/V0_0_2.md) einzeln freigeben, ohne Implementierung.

## Betreiberentscheidungen

- Umgang mit dem Volume `worker-mcp-dev-data` und den temporären Messartefakten unter `D:\tmp\live`
- Zeitpunkt des NAS-Einsatzes
- Externe MCP-URL (Hostname und Pfad), OAuth-Aussteller und Audience-Konzept sowie Reverse-Proxy-Regel für Worker MCP, konfliktfrei zum bestehenden CK MCP
- Umgang mit Retention und Löschpfad für andere Datenklassen
- Start der Qoder-Anbindung nach [v0.0.2](docs/V0_0_2.md), je Messschritt einzeln

Keine Entscheidung wird durch diesen Stand vorweggenommen. Testzugänge sind nach Gebrauch beim Betreiber zu widerrufen. Kein Zugriff auf produktives CK MCP. Die Regeln aus [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) gelten unverändert.
