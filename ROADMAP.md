# Roadmap mit Abnahmekriterien

[v0.0.1 lokal qualifiziert](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) · [Nachprüfung](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) · [Qoder-Folgeplan](docs/V0_0_2.md) · [0B.4](docs/poc/PHASE_0B4.md).

Jede Stufe benötigt einen eigenen dokumentierten Teststand. Alle Zahlen sind Vorschläge für Abnahmeschwellen. Live-Tests brauchen Freigabe. Frühere Tests bleiben verpflichtend.

| Stufe | Lieferumfang | Nachweis für Abschluss |
| --- | --- | --- |
| 0A | Planung | Dokumente verlinkt, Risiken und Fragen erfasst, DeepSeek-Review konsolidiert. Hier stoppen. |
| 0B.1 | [Kostenlose Vorprüfung](docs/poc/PROVIDER.md) | Versionen, Lizenz, Sicherheitsprofil, AMD64, Container und Codex-Stub bewertet. |
| 0B.2 | Isolierter Qoder-Test | Rechte, Toolfreiheit, Egress, Modellbindung, Lite-Verbrauch, Abbruch und Ressourcen belegt oder Pfad gesperrt. |
| 0B.3 | Unabhängiger OpenRouter-Test | Limitierter Schlüssel, Datenschutz, Modell, Usage und Fehlerfälle bei abgeschaltetem Qoder belegt oder Pfad gesperrt. |
| 0B.4 | Auswahl | Acht Kriterien dokumentiert. Qoder bei Eignung, sonst qualifiziertes OpenRouter allein. Ohne sicheren Pfad kein Live-MVP. |
| v0.0.1 | Codex, execute, ein Modell, SQLite, Auth, Kostenlimit und Docker-Grundlage | Nur worker_execute mit einem seriellen Versuch, TLS und kurzlebigem Client-Bearer. Crash-, Restore-, Migrations- und Shutdown-Tests bestanden. Ein akzeptierter Testentwurf aus Codex, zehn erfolgreiche Stub-Aufträge. Fehlendes Recht, Cloud-Verbot, Duplikat und zu kleines Budget erzeugen null zusätzliche Aufrufe. Neustart erhält Buchungen. |
| v0.0.2 | Gemeinsamer Adapter, Discovery, Profile und list | Zwei Adapter gegen denselben Vertrag getestet, ggf. einer nur als Stub. Neues Modell bleibt gesperrt. Fehlender optionaler Provider blockiert den anderen nicht. Multi-Provider live erst mit zwei Freigaben. |
| v0.0.3 | Lokale LLM-Integration über einen statischen OpenAI-kompatiblen Endpunkt | Ein Provider mit `/v1/models` und `/v1/chat/completions`, Modellidentität aus der Antwort bestätigt, keine Credits und keine USD-Buchung, kein Retry und kein Fallback, SSRF-Absicherung auf den konfigurierten Ursprung. Offline- und Live-Nachweis siehe [Implementierungsbericht](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md). |
| v0.0.4 | Erstes kontrolliertes Synology-Deployment mit LAN und WAN | Eigenständiger Container auf der DS423+ (18 GB RAM), persistente Datenbank, Authentifizierung, HTTPS über den bestehenden Reverse Proxy und Port 443, Backup und Rollback nach den CK-MCP-Regeln, lokale Inferenz über abgesicherte LAN-Verbindungen. Qoder bleibt deaktiviert. |
| v0.0.5 | Dynamisches Routing, Profile und Kontingente | Mehrere freigegebene Endpunkte mit festen Profilen, Zustände als Fixtures, 100 Wiederholungen derselben Eingabe mit identischem Snapshot liefern gleiche Route, Pool-Sperre und automatische Wiederfreigabe geprüft. Maximal zwei Versuche, keine gelockerte Vorgabe. |
| v0.0.6 | Fallbacks, Parallelität, kleine Batches und Metriken | 20 konkurrierende Anfragen für zwei Budgetplätze ergeben höchstens zwei bezahlbare Versuche. Kein Datenrennen, keine Doppelbuchung nach Abbruch und Neustart. Ein Fallback ist dokumentiert, teuerungsneutral und ersetzt keine Modellidentität. Alle Ergebnisse kennzeichnen fehlende Usage. |
| v0.1 | Vollständige Produktionsqualifikation und Dogfooding | Unabhängiges Review ohne offene Blocker, drei Clients geprüft, [NAS-Abnahme](DEPLOYMENT.md) samt Restore und 24-h-Test bestanden. Separater Betreiberentscheid für den technischen Betrieb. |
| v0.1 · Netz | LAN- und WAN-Erreichbarkeit wie beim bestehenden CK MCP | Verbindliche Anforderung, keine optionale Erweiterung. [Netzabnahme](DEPLOYMENT.md) vollständig bestanden: Zugriff aus LAN und externem Netz über Port 443, gültiges HTTPS-Zertifikat, korrekte Authentifizierung, Ablehnung fehlender oder ungültiger Zugangsdaten, keine direkte externe Erreichbarkeit interner Ports, funktionierende NAT-Loopback-Lösung, Zugriff bei ausgeschaltetem Windows-PC, unveränderte Funktion des bestehenden CK MCP, unveränderte Budget- und Sicherheitsgrenzen. |
| v0.1 · Nutzen | [A/B](docs/benchmarks/AB.md) | Unveränderte Qualität und mindestens 20 % belegte Netto-Einsparung für Astra, Hauptziel 35 %. Ohne Nachweis keine wirtschaftliche Abnahme oder Ausweitung des Regelbetriebs. |

**Stand zu v0.0.4** — Erstinstallation vorbereitet, Freigabe am 13.12.2026 erteilt, Ausführung läuft. Die lesende Prüfung von außen ist abgeschlossen und die Befunde stehen in [Deployment](DEPLOYMENT.md): CK MCP belegt die ganze Herkunftsadresse der Basisdomain auf Port 443, Wildcard-DNS und ein Zertifikat mit beiden Namen sind vorhanden, NAT-Loopback für 443 trägt, 18082 ist unbenutzt, SSH lauscht auf einem Nicht-Standard-Port. Entscheidungen: keine eigene Herkunftsadresse und keine neue Reverse-Proxy-Regel, Zugang nur über CK MCP, Container-Veröffentlichung bleibt auf `127.0.0.1`, eigene Bearer-Tokens, Inferenzzugang über eine Weiterleitung auf dem Windows-PC mit Firewall-Freigabe auf eine Quelladresse, Klartext-HTTP im LAN vorläufig für synthetische und unkritische Testdaten. Ergänzt am selben Tag: CK MCP wird der Zugang für Clients ohne Header-Zugang (Variante B, eigener Abschnitt in [Deployment](DEPLOYMENT.md)); die CK-Erweiterung ist lokal umgesetzt und mit zwei laufenden Containern auf dem gemeinsamen Netz nachgewiesen. Offen: Bau und Start auf der NAS mit den Abnahmetests, Maya-Qualifikation und ein OAuth-Zugang im Worker selbst.

**Stand zu v0.0.3** — Die lokale LLM-Integration ist implementiert und qualifiziert: ein statischer OpenAI-kompatibler Endpunkt pro Instanz über `/v1/models` und `/v1/chat/completions`, Modellidentität aus der Antwort bestätigt, keine Credits und keine USD-Buchung, kein Retry und kein Fallback. Eine synthetische Delegation lief nativ unter Windows gegen Basalt. Nicht Teil dieser Stufe: mehrere Endpunkte pro Instanz, Routing, Fallback, Modellumschaltung und GPU-Steuerung. Siehe [Implementierungsbericht](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md).

**Stand zu v0.0.2** — Credits, Qoder-Adapter und der isolierte Adaptercontainer mit Unix-Domain-Socket sind implementiert und offline qualifiziert; die Qoder-Route bleibt standardmäßig deaktiviert und wurde in v0.0.3 nicht angefasst. Nicht Teil dieser Stufe: `worker_list`, Katalog-Discovery, Qualifikationsbindung und Fallback. Der Adapter ist gegen die Mock-Laufzeit geprüft, nicht gegen die echte. Siehe [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md).

Bei fehlender direkter Kontingentmessung bleibt der wirtschaftliche Nachweis offen. Token-Ergebnisse separat vorlegen. Bei fehlender Client-Kompatibilität Umfang offen ausweisen.

## Verbindliche LAN- und WAN-Anforderungen

Worker MCP muss in der produktiven Version wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über HTTPS erreichbar sein. Das ist verbindlich und keine optionale Erweiterung.

- Eigenständiger Container im 24/7-Dauerbetrieb, eigene persistente Datenbank, eigene Authentifizierung und Secrets, eigene konfliktfreie MCP-URL.
- LAN-Zugriff über die lokale NAS-IP, externer Zugriff ausschließlich über HTTPS und den bestehenden Port 443, vermittelt durch den Synology Reverse Proxy mit bestehendem DDNS- und TLS-Zertifikatskonzept.
- Keine direkte WAN-Freigabe interner Worker-MCP-Ports, Kompatibilität mit der vorhandenen NAT-Loopback-Lösung, keine Abhängigkeit vom eingeschalteten Windows-PC, keine Beeinträchtigung des bestehenden CK MCP.
- Authentifizierung auch im LAN, weil Modellaufrufe Kosten verursachen. Für externe Clients langfristig dasselbe kompatible OAuth- beziehungsweise Bearer-Konzept wie beim bestehenden CK MCP, geprüft mit Codex, ChatGPT, Antigravity, Qoder, OpenClaw und weiteren Streamable-HTTP-MCP-Clients.
- Vor der Umsetzung ist die tatsächlich vorhandene CK-MCP-Netzwerk-, Authentifizierungs- und Reverse-Proxy-Konfiguration zu analysieren; bewährte Konventionen werden übernommen, soweit sie für Worker MCP geeignet sind. Konflikte bei OAuth-Endpunkten, Resource-URLs, Token-Audiences und Reverse-Proxy-Regeln sind auszuschließen.
- Entscheidung nach der CK-MCP-Analyse vom 13.12.2026, am selben Tag revidiert: keine eigene Herkunftsadresse und keine zweite Reverse-Proxy-Regel für Worker MCP. Erwogen war eine eigene Adresse, weil die CK-Regel die ganze Basisadresse belegt; freigegeben ist sie nicht. Der Worker hat keine öffentliche Adresse und ist nur im Netz `ck-worker-internal` sowie auf `127.0.0.1:18082` der NAS erreichbar. Authentifiziert wird in der Anwendung mit eigenen Bearer-Tokens, auch im LAN.
- Zweite Entscheidung am selben Tag (Variante B): Clients ohne Header-Zugang — ChatGPT — erreichen den Worker über CK MCP. CK MCP wird interner MCP-CLIENT des Workers über das dedizierte Netz `ck-worker-internal`, mit eigenem Worker-Klienten und dem einzigen Scope `worker:execute`. Der Worker bleibt eigenes Projekt mit eigener Datenbank, eigenen Secrets, eigenem Budget und eigenen Anbietern; keine neue öffentliche Adresse, keine zweite Reverse-Proxy-Regel, kein zweiter Port. Die Abrechnung läuft unter diesem einen Worker-Klienten, nicht je OAuth-Nutzer — für den persönlichen Betrieb angenommen. OAuth im Worker selbst bleibt damit eine spätere Stufe. Nachweis: [Deployment](DEPLOYMENT.md), Abschnitt „Gemeinsamer Zugang über CK MCP“.

Vorgaben, Vorbereitungsschritt, Erstinstallation und Abnahmekriterien stehen in [Deployment](DEPLOYMENT.md), die Sicherheitsregeln in [Sicherheit](SECURITY.md). Stand 13.12.2026: die Erstinstallation ist bis auf die Freigaben durchgearbeitet; keine Netzwerk-, Router- oder NAS-Änderung ist erfolgt.

## Stand v0.0.1

| Kriterium | Stand |
| --- | --- |
| Nur `worker_execute`, ein serieller Versuch | erfüllt |
| Kurzlebiger Client-Bearer mit Scope und Ablauf | erfüllt |
| Zehn erfolgreiche Stub-Aufträge | erfüllt |
| Fehlendes Recht, Cloud-Verbot, Duplikat und zu kleines Budget erzeugen null zusätzliche Aufrufe | erfüllt |
| Neustart erhält Buchungen | erfüllt |
| Crash-Test mit Wiederherstellung | erfüllt |
| Shutdown-Test mit laufendem Auftrag | erfüllt |
| Restore in neues Volume | lokal erfüllt, NAS offen |
| Migrations-Test | offen, es existiert nur Schema 1 |
| TLS | offen, Terminierung am Proxy ist ungeprüft |
| Unabhängige Nachprüfung der Remediation | erfüllt, alle HIGH- und MEDIUM-Befunde geschlossen |
| Dokumentierter Ablauf der ersten Delegation ausführbar | erfüllt, N-1 behoben und mit isoliertem Testvolume geprüft |
| Akzeptierter Testentwurf aus Codex | offen; der erste echte Aufruf ist [durchgeführt](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md), lief aber über den MCP-Testclient und nicht über Codex |

Wirtschaftlich ist v0.0.1 nicht abgenommen. Ohne direkte Kontingentmessung bleibt der Nutzen offen.

Später nach Bedarf lokale OpenAI-kompatible Inferenz auf RTX 5090, Mac Studio oder DGX, automatische Qualifikation und datenbasiertes Routing neu bewerten. Eigene Agent Runtime, Remote-Dateien, GPU-Steuerung, Worktrees zur Laufzeit, Session-Migration, verteilte Inferenz, OpenCode, Gateway, Dashboard, Redis, Kafka und Kubernetes bleiben außerhalb des MVP.
