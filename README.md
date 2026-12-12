# Worker MCP

**Phase 0B.1 · Kostenlose Vorprüfung abgeschlossen am 12.12.2026.** [Ergebnisse und Freigabegrenzen](docs/poc/PHASE_0B1_RESULTS.md).

Astra soll geeignete Aufgaben früh delegieren und bei gleicher Qualität weniger Premium-Kontingent verbrauchen. Worker liefern Entwürfe und Analysen. Dateien, Befehle, Tests, Integration und Freigabe bleiben beim Master. Auch ein erfolgreicher Worker-Aufruf ist kein Auftrag zur Ausführung seiner Vorschläge.

**Projektziel** — Bei unveränderter Ergebnisqualität mindestens 20 % weniger Astra-Premium-Kontingent, Hauptziel 35 %. Technische Machbarkeit und wirtschaftlicher Nachweis werden getrennt bewertet.

**Kleinster technischer Nachweis** — Codex delegiert einen synthetischen Testentwurf über `worker_execute` an genau ein manuell qualifiziertes Modell. Ein Auftrag, ein Versuch, ein Kostenrahmen. Qoder erhält bei nachgewiesener Eignung Vorrang. OpenRouter kann allein starten. Beide können aus Sicherheits- oder Kostengründen gesperrt bleiben.

| Leserfrage | Dokument |
| --- | --- |
| Wie wird entschieden und abgerechnet? | [Architektur](ARCHITECTURE.md) und [Entscheidungen](docs/adr/0001-kern.md) |
| Welche Grenzen gelten? | [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) |
| Was muss auf der DS423+ funktionieren? | [Deployment und Wiederherstellung](DEPLOYMENT.md) |
| Was prüfen wir als Nächstes? | [Provider-PoC](docs/poc/PROVIDER.md) und [offene Fragen](docs/OPEN_QUESTIONS.md) |
| Wann ist die Version gut genug? | [Roadmap](ROADMAP.md) und [A/B-Versuch](docs/benchmarks/AB.md) |
| Wie wurden die 16 Befunde bewertet? | [DeepSeek Flash](docs/reviews/PHASE_0A_DEEPSEEK_REVIEW.md) und [Entscheidungen](docs/reviews/PHASE_0A_REVIEW_RESOLUTION.md) |
| Was wird übergeben? | [Übergabe](HANDOFF.md) und [Quellen](docs/QUELLEN.md) |

Dieses lokale Repository enthält die gesicherte Planung und isolierte Testprogramme für Phase 0B.1. Kein Remote eingerichtet, kein Release, kein Kontozugriff und keine NAS-Prüfung. Keine Beispielwerte als Messergebnisse verwenden. Bis zur ausdrücklichen Freigabe endet die Arbeit hier.
