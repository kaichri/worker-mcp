# Phase 0B.4 · Providerentscheidung vom 12.12.2026

**GO für die Entwicklung des unabhängigen Go-Cores. OpenRouter zuerst als realen Adapter integrieren. Qoder bleibt wirtschaftlich bevorzugt.** Für weitere Live-Aufträge braucht es eine neue Genehmigung. Für unbeaufsichtigte Produktion sind beide Pfade gesperrt.

Die [Messungen A bis C](LIVE_RESULTS.md) belegen den jeweiligen Einzelfall. Keine statistische Zuverlässigkeits- oder Qualitätsaussage. Das Testziel war ein kleines korrektes JSON-Ergebnis.

| Kriterium | Qoder | OpenRouter |
| --- | --- | --- |
| Sicherheit | Wegwerfcontainer mit getrennter CLI, nur definierte Ziele, keine gelistete Sitzung danach. Keine vollständige Toolspur. SDK-Query lehnt dontAsk ab. | Direkter HTTPS-Aufruf, Azure als einziges Ziel, ZDR einschließlich Prüfung auf ausgeschlossene Safety Retention, keine Datensammlung, keine Tools. |
| Zulässigkeit | Persönlicher Einzeltest genehmigt. PAT-Grenzen, Vertragslage für dauernde Automatisierung und Datenfreigabe offen. | Separater Testschlüssel. Neue produktive Identität und erlaubte Datenklassen vor Betrieb festlegen. |
| Kosten | 0,01319257 Sitzungscredits. Beide Pools unverändert. Kein garantierter Auftragsdeckel. | 0,0000048 USD laut Usage und Preisrechnung. Schlüsselzähler unverändert. Kosten vormerken und Differenz klären. |
| Zuverlässigkeit | Zwei erfolgreiche Discovery-Messungen und eine fachlich richtige Inferenz. 14,839 s bis CLI-Ende bei 15 s Frist. Daemon-Stopp erzwungen. | Eine korrekte Antwort in 1,632 s. Keine Wiederholung. Andere Messgrenze als bei der CLI. |
| Modellqualität | Addition korrekt. Keine Aussage über Testgenerierung oder Reviews. | Dieselbe Pflichtaufgabe korrekt. Keine weitergehende Aussage. |
| Kontingenttransparenz | SDK liefert IDs, Faktoren, Aktionen, Reasoning-Optionen und zwei Pools. Für diese Kleinbuchung fehlen belastbare Token- und Poolwerte. | Key-Limit, Rest, Ablauf, Nutzungsdaten und bestätigter Endanbieter verfügbar. Feingranularität der Gegenbuchung offen. |
| Docker und Ressourcen | Linux AMD64 erfolgreich, 307,24 MiB Peak im Testcontainer. [Emulation](PHASE_0B2_RESULTS.md) ersetzt keine DS423+-Abnahme. | Linux-Testcontainer erfolgreich. Kein vergleichbarer RAM-Peak erhoben. Der geplante Go-Adapter braucht keine separate Agentenruntime. |
| Aufwand | Node, SDK, native CLI, zwei Abrechnungssichten, kontrollierter Kindprozess und Isolation. | Direkter HTTP-Adapter im Go-Prozess mit bereits erprobtem Request-Profil. |

## Freigabestufen

- **Qoder SDK** — GO als technischer Baustein für Discovery und grobe Kontingentprüfung. Kein alleiniger Nachweis einzelner Buchungen. SDK-Inferenz mit dem derzeitigen Sicherheitsprofil bleibt gesperrt.
- **Qoder CLI** — CONDITIONAL GO für einzeln genehmigte, beaufsichtigte Entwicklungsversuche mit synthetischen Daten. Keine automatische Delegation. Vor Produktion Kostenstopp, echte Toolfreiheit, Token- und Poolabgleich, geordnetes Ende, Account-Zulässigkeit und Isolation gegen Core und LAN belegen.
- **OpenRouter** — GO für Adapterentwicklung und Offline-Tests. Für eine künftige beaufsichtigte Codex-Delegation nur mit neuem Budget und wirksamem Limit. Vor automatisierter Nutzung Abrechnungsdifferenz klären. Keine Freigabe aus einem gelungenen Aufruf ableiten.
- **Synology** — NO-GO für Deployment. Auf der DS423+ mit 18 GB RAM fehlen native CPU-, Speicher-, Restore-, Netzwerk- und Dauerbetriebsnachweise. Eigenständiges Docker-Image ohne Windows-Abhängigkeit und ohne gemeinsame CK-Mounts. Kein Sidecar auf Verdacht.

## Spätere Modellauswahl

Der [Katalog aus Test A](LIVE_RESULTS.md) ist eine Momentaufnahme. Efficient war als kostenlos markiert. Identität und fachliche Qualität zuerst prüfen. Qwen3.8-Flash war mit aktiver Aktion der günstigste konkrete Kandidat. MiMo-V2.6-Pro, DeepSeek-Flash und GLM-5.3-Flash lagen gleichauf. MiniMax-M4 bleibt ein Qualitätskandidat. Keine feste Bindung an Aufgaben oder Tageszeiten.

Bei jeder späteren Auswahl aktuelle Verfügbarkeit, Pool, Preisfaktor, aktive Promotion, erlaubte Reasoning-Stufen, Abschaltbarkeit, Kontext und manuelle Qualifikation auswerten. Keinen bereits rabattierten Faktor erneut reduzieren. Vor Versand neu prüfen. Bei unklarer Identität, Rechnung oder nicht erfüllter Mindestqualität sperren. Kosten je akzeptiertem Ergebnis getrennt in Credits und USD messen. Keine fiktive Umrechnung.

**Nächster Schritt nach Beauftragung** — [v0.0.1](../V0_0_1.md) mit einem Tool und genau einem realen Adapter. Keine weitere Architekturphase nötig.
