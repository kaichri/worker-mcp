# Übergabe nach Phase 0B.1

**12.12.2026 · STOP vor Live-Tests.** Phase 0A ist als lokaler Dokumentationscommit `9e869ff59405f69106dd07cd941cc2d3b31b4546` gesichert. [DeepSeek-Review](docs/reviews/PHASE_0A_DEEPSEEK_REVIEW.md) und [Entscheidungen](docs/reviews/PHASE_0A_REVIEW_RESOLUTION.md) bleiben erhalten.

## Aktueller Nachweis

[Ergebnisse, Quellen, Befehle und Abnahme](docs/poc/PHASE_0B1_RESULTS.md). Der [Codex-Stub](poc/codex_stub.py) hat lokal mit TLS, Bearer, Discovery und Wiederverbindung funktioniert. Die [Provider-Probe](poc/probe.mjs) hat Offline-Tests unter Windows und Linux AMD64 bestanden. SDK 1.0.62 statisch geprüft, CLI 1.1.111 und zusätzliche Runtime identifiziert. Kein echter SDK-Lauf, keine Accountdaten, kein Inferenzaufruf. Kein Worker-Core und keine NAS-Änderung.

## Nächste getrennte Entscheidungen des Betreibers

1. **0B.2 Qoder** — Zuerst eine isolierte Installation und Laufzeitprüfung ohne Zugang nach Akzeptanz der Bedingungen. Baseline-CPU, Daemon, Werkzeugfreiheit, Egress, Sitzungsreste, Retry- und Output-Grenzen prüfen. Kein Live-Prompt ohne belegbare Grenze. Vorschlag maximal 2 Credits für Start und Discovery, zunächst ein Auftrag bis 6 Credits, insgesamt höchstens 20 vorhandene Lite-Credits und 0 USD zusätzlich. Persönliche Nutzung, Abrechnung und Kostenstopp sind offen.
2. **0B.3 OpenRouter** — Unabhängig davon einen beaufsichtigten Einzelauftrag nach manueller Schlüsselerstellung und Nachweis der wirksamen Grenzen prüfen. Vorschlag 0,08 USD für den ersten Versuch innerhalb von insgesamt 0,25 USD. Kein Management-Key. Bei unklarer Belastung stoppen.
3. **0B.4** — Erst nach gesondertem Auftrag Ergebnisse vergleichen. Qoder bevorzugen, falls sicher und wirtschaftlich qualifiziert. Andernfalls OpenRouter allein für v0.0.1. Bei zwei gesperrten Anbietern kein Live-MVP.

Derzeit ist für beide Anbieter kein Live-Budget freigegeben. Keine automatische Fortsetzung, keine Veröffentlichung und kein produktiver Betrieb. Die [A/B-Messung](docs/benchmarks/AB.md) bleibt separat. Geschätzte Thread-Credits belegen keine Premium-Ersparnis.
