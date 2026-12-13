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
| v0.0.3 | Routing, status, Quota und Fallback | Alle Zustände als Fixtures. 100 Wiederholungen derselben Eingabe mit identischem Snapshot liefern gleiche Route. Pool-Sperre und automatische Wiederfreigabe geprüft. Maximal zwei Versuche, keine gelockerte Vorgabe. |
| v0.0.4 | Parallelität, kleine Batches, Metriken und Delegationshinweise | 20 konkurrierende Stub-Anfragen für zwei Budgetplätze ergeben höchstens zwei bezahlbare Versuche. Kein Datenrennen, keine Doppelbuchung nach Abbruch und Neustart. Alle Ergebnisse kennzeichnen fehlende Usage. |
| v0.1 | Produktive Qualifikation und Dogfooding | Unabhängiges Review ohne offene Blocker, drei Clients geprüft, [NAS-Abnahme](DEPLOYMENT.md) samt Restore und 24-h-Test bestanden. Separater Betreiberentscheid für den technischen Betrieb. |
| v0.1 · Nutzen | [A/B](docs/benchmarks/AB.md) | Unveränderte Qualität und mindestens 20 % belegte Netto-Einsparung für Astra, Hauptziel 35 %. Ohne Nachweis keine wirtschaftliche Abnahme oder Ausweitung des Regelbetriebs. |

Bei fehlender direkter Kontingentmessung bleibt der wirtschaftliche Nachweis offen. Token-Ergebnisse separat vorlegen. Bei fehlender Client-Kompatibilität Umfang offen ausweisen.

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
