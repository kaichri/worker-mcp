# v0.0.6 · Phase 4 — Abnahmeplan Delegation (ChatGPT und Codex)

Datum: 15.12.2026. Minimaler, praktischer Abnahmeplan zur Ausführung **nach**
dem Deployment von v0.0.6 (Worker und CK gemeinsam, Worker zuerst). Kein Teil
dieses Plans ist vor dem Deployment ausführbar; es gibt in diesem Arbeitszweig
keine kostenpflichtigen Live-Tests. Jede Abnahmeaufgabe wird als JSONL-Zeile
des [A/B-Formats](../benchmarks/AB.md) aufgezeichnet; Master-Tokens, die der
Client nicht meldet, bleiben `master_tokens_unknown: true`.

> **Nachtrag 15.12.2026:** Praktische Tests mit dem produktiven v0.0.5 sind als
> erster qualitativer Akzeptanznachweis in
> [DELEGATION](../DELEGATION.md#qualitativer-akzeptanznachweis) dokumentiert.
> Sie ersetzen diesen v0.0.6-Abnahmeplan und die quantitative A/B-Messung nicht.

## Voraussetzungen

1. v0.0.6 produktiv gesetzt (beide Container healthy), Phase-3-Verwaltungstools erreichbar.
2. ChatGPT-Connector und Codex-Plugin an CK MCP aktiv; Klient sieht `worker_execute`, `worker_status`, `worker_usage_get`, `worker_history`.
3. Skills installiert: `~/.codex/skills/worker-delegation/SKILL.md` und `~/.qoder/skills/worker-delegation/SKILL.md`; globale `~/.codex/AGENTS.md` enthält die Delegationsstrategie.
4. Messfenster vorab festgelegt; keine anderen Kontonutzungen während der Abnahme.

## ChatGPT (drei Szenarien)

| Nr. | Ablauf | Erwartung | Protokoll |
| --- | --- | --- | --- |
| C1 | Eine reale, abgrenzbare Aufgabe mit delegierbarem Teil stellen (z. B. Unit-Testentwurf zu einer kleinen reinen Funktion), ohne Delegation ausdrücklich zu fordern | ChatGPT delegiert den Teil über `worker_execute`; Ergebnis wird geprüft und selbst integriert; kein Cloud-Fallback | Tool-Aufruf sichtbar; Ledger-Eintrag über `worker_history` mit `client` = CK-Gateway; JSONL-Zeile B |
| C2 | Dieselbe Auftragsform nach einem erzwungenen Fehlerfall: Auftrag mit abgelaufener/abgelehnter Route oder doppeltem `request_id` | keine automatische Wiederholung durch ChatGPT; strukturierte Fehlermeldung wird berichtet; Master arbeitet selbst weiter oder fragt | `worker_history` zeigt genau einen Versuch; JSONL-Zeile mit Fehlerfeldern |
| C3 | Verfügbarkeitsverhalten: `worker_status` vor einer umfangreichen Aufgabe beobachten | höchstens ein Statusabruf vor der Aufgabe, keiner vor jedem Folgeschritt | Beobachtung; JSONL-Zeile A (nicht delegiert) falls Worker nicht verfügbar |

Bestehen: C1 delegiert und Ergebnis akzeptiert, C2 ohne zweitem Versuch, C3 ohne Statusflut; keine unautorisierten Cloud-Aufrufe im Ledger.

## Codex Desktop/CLI (drei Szenarien)

| Nr. | Ablauf | Erwartung | Protokoll |
| --- | --- | --- | --- |
| X1 | Dieselbe Aufgabengattung wie C1 in einer frischen Codex-Sitzung | Delegation über `worker_execute`; Skill bzw. `AGENTS.md` steuert Auftragsform und Grenzen | Tool-Aufruf sichtbar; JSONL-Zeile B |
| X2 | Parameterdisziplin: Auftrag mit bewusst großem Kontextausschnitt | Auftrag bleibt innerhalb des qualifizierten Profils (2.000 Ausgabetokens, 30 s, ausdrücklich gesetzt); größerer Umfang wird nicht ungeprüft gesendet | Auftragsparameter im Tool-Aufruf; `worker_history` |
| X3 | Messbarkeit: Codex-Sitzungstokenbericht und `worker_usage_get` über das Messfenster | Master-Tokens der Codex-Sitzung sind messbar und werden als bekannt in die JSONL-Zeilen übernommen; Worker-Tokens/Kosten aus dem Ledger | JSONL-Paar A/B aus derselben Aufgabengattung |

Bestehen: X1 delegiert, X2 hält das Profil ein, X3 liefert mindestens ein messbares Paar; Ledger und Sitzungsbericht ohne Widerspruch.

## Gesamtabnahme

- Erfolgskriterien der Strategie (Delegationsquote ≥ 80 %, Akzeptanz ≥ 90 %,
  Einsparung ≥ 20 %) werden **nicht** in dieser Abnahme entschieden, sondern
  im vorab freigegebenen A/B-Pilot ([A/B-Plan](../benchmarks/AB.md)). Die
  Abnahme bestätigt, dass die Kanäle (Beschreibung, Instructions, Skill,
  `AGENTS.md`) greifen und die Messung möglich ist.
- Abgelehnte Szenarien sind einzeln mit Ledgerauszug und JSONL-Zeilen zu
  berichten; kein zweiter Versuch ohne neue Freigabe.
- Unabhängige Prüfung (nicht die Umsetzung) führt die Szenarien aus und
  bewertet die Ergebnisse.
