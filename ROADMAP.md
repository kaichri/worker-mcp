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
| v0.0.4 | Erfolgreich integriert und funktional qualifiziert | Produktive Delegation von ChatGPT über CK MCP und Worker MCP an Basalt auf dem lokalen Pfad. [Abnahme](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt). Erneuter Root-Abgleich offen. |
| v0.0.5 · Phase 1 | Ergebnisvertrag, Abschlussgrund, Versanddiagnose und Abrechnung unbrauchbarer Ergebnisse — **geliefert** | Worker und CK melden vollständige, abgeschnittene, ungültige und unbestätigte Antworten maschinenlesbar. JSON braucht einen bestätigten Abschluss und gültige Syntax. Berichteter Verbrauch bleibt verbucht und dieselbe Auftrags-ID löst bei einem verbuchten Ergebnis keinen weiteren Versuch aus. Offline-Nachweis für alle Adapter und MCP. [Änderungsgeschichte](CHANGELOG.md) |
| v0.0.5 · Phase 2 | Flexible Ausgabelimits bis 16.384, auftragsspezifisches Reasoning und verständliche MCP-Parameter — **geliefert und produktiv gesetzt** | Ziel sind 8.192 Gesamtausgabetokens als Standard, 16.384 für umfangreiche Aufträge und kleinere explizite Budgets. Die Zielvorgabe und den geprüften Softwarestand getrennt bewerten. Unabhängiger Gesamtreview, Deployment-Qualifikation und gesonderter Produktionsentscheid mit dokumentiertem Restrisiko. [Review- und Freigabeunterlage](docs/reviews/V0_0_5_RELEASE_REVIEW.md). [Umschaltung](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026) |
| v0.0.6 | Dynamisches Routing, feste Profile, Kontingente und dynamische Modellauswahl | Mehrere freigegebene Endpunkte, deterministische Auswahl bei 100 Wiederholungen desselben Snapshots, geprüfte Pool-Sperre und Wiederfreigabe. Parallelität, Batches, Fallbacks und Metriken getrennt qualifizieren. Kein Datenrennen und keine Doppelbuchung nach Abbruch und Neustart. |
| v0.0.6 · Provider-Vertrag | Generischer Vertrag für tatsächlich bestätigte Provider-Fähigkeiten | Einheitlich beschreiben, welche Abschlussgründe sicher unterscheidbar sind, welche Ausgabe- und Kontextgrenzen gelten, welche Reasoning-Parameter und Usage-Felder unterstützt werden und wie Transportabbrüche gemeldet werden. Unbekannte Fähigkeiten explizit ausweisen, Anbieter mit denselben Vertragsfällen prüfen. Basalts mehrdeutiges `stop` in dieser späteren Entwicklungsphase behandeln. 32K und 64K erst nach Nachweis für Kontext, Laufzeit, Antwortgröße, Budget und Transport je Route zulassen. |
| v0.1 | Vollständige Produktionsqualifikation und Dogfooding | Unabhängiges Review ohne offene Blocker, drei Clients geprüft, [NAS-Abnahme](DEPLOYMENT.md) samt Restore und 24-h-Test bestanden. Separater Betreiberentscheid für den technischen Betrieb. |
| v0.1 · Netz | LAN- und WAN-Erreichbarkeit wie beim bestehenden CK MCP | Verbindliche Anforderung, keine optionale Erweiterung. [Netzabnahme](DEPLOYMENT.md) vollständig bestanden: Zugriff aus LAN und externem Netz über Port 443, gültiges HTTPS-Zertifikat, korrekte Authentifizierung, Ablehnung fehlender oder ungültiger Zugangsdaten, keine direkte externe Erreichbarkeit interner Ports, funktionierende NAT-Loopback-Lösung, Zugriff bei ausgeschaltetem Windows-PC, unveränderte Funktion des bestehenden CK MCP, unveränderte Budget- und Sicherheitsgrenzen. |
| v0.1 · Nutzen | [A/B](docs/benchmarks/AB.md) | Unveränderte Qualität und mindestens 20 % belegte Netto-Einsparung für Astra, Hauptziel 35 %. Ohne Nachweis keine wirtschaftliche Abnahme oder Ausweitung des Regelbetriebs. |

**13.12.2026 · v0.0.5 geliefert und produktiv gesetzt.** Ergebnisvertrag, verhandelte Budgets und Reasoning je Auftrag laufen auf der DS423+; Worker-Quelle `07063f3`, CK-Quelle `55fccc7`, Lauf `v005-20261213-184006-c3`. Beide Container nach dem Wechsel `healthy`, Sicherungen, Wiederherstellungsprüfungen und die Abnahme über ChatGPT und Codex laut Betreiber erfolgreich. Der lokale Standard bleibt 8.192 mit 16.384 als Maximum; **verwaltete Clients bekommen konservativ 2.000 Tokens und 30 Sekunden als ausdrückliche Vorgabe.** Das dokumentierte Restrisiko bleibt Basalts mehrdeutiges `stop` und geht mit dem Provider-Capability-Vertrag in v0.0.6. Nachweise, Launcher und Rückweg: [Deployment](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

**Nächste Infrastrukturpriorität:** passwortlose NAS-Verwaltung ohne manuelle PowerShell-Interaktion — Status, Health, Soll-/Ist-Release lesen und freigegebene Vorgänge anwenden, mit getrennten Rollen und signierter Einzelfreigabe je Schreibvorgang. Konzept und Sicherheitsreview liegen im CK-MCP-Repository (`docs/nas-deployment-management.md`); Installation und Produktivbetrieb brauchen eine gesonderte Freigabe, die DSM-Kompatibilität ist auf dem Zielgerät noch ungeprüft.

**13.12.2026 · v0.0.4 erfolgreich integriert und funktional qualifiziert.** Die erste produktive Delegation aus ChatGPT über CK MCP an Worker MCP und Basalt war erfolgreich. Der Ledger bestätigt für den ersten ChatGPT-Auftrag genau einen lokalen Versuch mit `Qwen3.8-Flash-Next NVIDIA-NVFP4`, 216 Eingabe- und 2.000 Ausgabetokens, 14.309 ms und 0 USD ohne Cloud-Fallback. Laut Betreiber bestanden alle 14 Java-17-Testfälle. Die Begründung endete am Ausgabelimit. Der erneute Root-Abgleich bleibt offen. **Beide Worker-Client-Tokens vor dem 12. Januar 2027 rotieren.** [Wartungsablauf](DEPLOYMENT.md#betrieb-nach-abschluss-von-v004). [Betriebsnachweis](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt). Die lokale Inferenz setzt den erreichbaren Basalt-PC voraus. Maya und direktes OAuth im Worker bleiben separate Vorhaben.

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
