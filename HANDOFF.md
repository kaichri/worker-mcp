# Übergabe nach Phase 0A

**Stand 12.12.2026 · STOP.** DeepSeek Flash hat Neon wegen des ausgeschöpften Kontingents im unabhängigen Review ersetzt. [Original](docs/reviews/PHASE_0A_DEEPSEEK_REVIEW.md) und [Entscheidungen von Astra](docs/reviews/PHASE_0A_REVIEW_RESOLUTION.md) getrennt aufbewahren. Die Bewertung ist abgeschlossen. Laufzeitnachweise stehen aus.

## Nächster Auftrag erst nach Freigabe

| Verantwortlich | Abgrenzung | Abgabe |
| --- | --- | --- |
| Astra · 0B.1 | Nur kostenlose Vorprüfung, keine echten Zugangsdaten | Versionsmatrix, Codex-Stub-Befund und offene Sperren je Pfad |
| Betreiber | Getrennt über Testzugang, erlaubte Daten und maximalen Verbrauch entscheiden | Dokumentierte Freigabe oder Sperre je Anbieter |
| Astra · 0B.2 und 0B.3 | [Prüfplan](docs/poc/PROVIDER.md) je Pfad unabhängig anwenden. Keine Live-Tests bei fehlender Kostenkontrolle | Anonymisierte Ergebnisbögen, Gegenbeispiele und offene Risiken |
| Astra · 0B.4 | Sicherheit, Zulässigkeit, Kosten, Zuverlässigkeit, Qualität, Quoten, Docker und Aufwand vergleichen | Begründeter Vorschlag für genau einen ersten Provider oder Stop |
| Unabhängiger Reviewer | Nachweise für Rechte, Egress, Nebenaufrufe und Abrechnung prüfen. Bei späterer A/B-Messung verdeckt und unabhängig bewerten | Restbefunde und getrenntes Urteil je Freigabestufe |

**Aktuelle Empfehlung** — OpenRouter als eigenständig realisierbaren ersten Pfad einplanen. Qoder erhält bei erfüllten Kriterien und vertretbarem Aufwand Vorrang. Kein Sidecar ohne Vergleichsbeleg. Kein automatischer Wechsel im ersten MVP.

Vor Beginn den tatsächlichen Ausgangsstand dokumentieren. Keine eigenständige Implementierung, NAS-Änderung oder Veröffentlichung. [Offene Punkte](docs/OPEN_QUESTIONS.md) und [Abnahmestufen](ROADMAP.md) bleiben maßgeblich.
