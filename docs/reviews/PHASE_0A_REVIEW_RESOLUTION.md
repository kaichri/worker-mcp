# Phase 0A · Review-Entscheidungen von Astra

12.12.2026 · [Original von DeepSeek Flash](PHASE_0A_DEEPSEEK_REVIEW.md) unverändert. 0 CRITICAL, 7 HIGH, 7 MEDIUM, 2 LOW. **CONDITIONAL GO für Phase 0B.** Dies ist eine Planentscheidung. Eine übernommene Anforderung bleibt bis zum praktischen Nachweis offen.

## Entscheidungen je Befund

| ID | Bewertung | Abgleich mit dem Entwurf und Entscheidung | Nachweis oder Konsequenz |
| --- | --- | --- | --- |
| H-01 | ACCEPTED | Der ADR erkannte das Risiko gleicher UID, der Test erfasste nur eine beliebige Datei. Getrennte Rechte für DB, Secrets, Prozesse und Umgebung sind zwingend. Keine pauschale Sidecar-Pflicht. | [Isolation](../../SECURITY.md) mit Attrappen unter realistischen Rechten vor Live-Test, erneut im Zielprofil. |
| H-02 | PARTIALLY ACCEPTED | Bisherige Reservierung setzt eine belastbare Schranke voraus. Eine SDK-Runde kann mehrere Anfragen enthalten. 20 Läufe plus Paralleltest ergeben nur ein beobachtetes Maximum. Keine daraus abgeleitete Garantie und kein erzwungener Live-Lasttest. | [Kostenvertrag](../../ARCHITECTURE.md) vor Versand, gesamtes Testbudget extern begrenzen, Produktion zusätzlich pro Auftrag und Monat absichern. |
| H-03 | PARTIALLY ACCEPTED | Die offene Tariffrage wird zur dokumentierten Nutzungs- und Datenfreigabe. Eigene Clients sind nicht automatisch Dritte. Service Account ist eine Empfehlung, ein anderes Konto belegt keine persönliche Lite-Abrechnung. | Betreiber klärt Test und Dauerbetrieb getrennt. Dedizierter Zugang, keine Weitergabe, keine automatisierten Check-ins. Bei unklaren Bedingungen Anbieterklärung vor Nutzung. |
| H-04 | ACCEPTED | Nacharbeit und Fehlversuche standen bereits im Plan. Es fehlten unabhängige Bewertung und klare Trennung von technischer und wirtschaftlicher Abnahme. | [Pilot und Hauptmessung](../benchmarks/AB.md) vorregistrieren. Kein Quota-Nachweis durch Tokens. Kein Blocker für isolierte Provider-Tests. |
| H-05 | ACCEPTED | Die bisherige leere Tool-Menge kontrolliert weder Persistenz noch geerbte Einstellungen. Verbindliches Minimalprofil plus Negativtests. | [Sicherheitsprofil](../../SECURITY.md) vor Qoder live. Wiederholungen offline, keine Env-Dumps und keine kostenpflichtige Testserie. |
| H-06 | ACCEPTED | Bridge und Proxy-Konfiguration allein erzwingen keine Zielbeschränkung. Der Kindprozess darf den Core ausschließlich über den vorgesehenen lokalen Nachrichtenkanal erreichen. | Netzwerkregel außerhalb der Kontrolle des Adapters mit und ohne Proxy-Umgebung prüfen. Bei Lücke Qoder sperren. |
| H-07 | ACCEPTED | Der erste Nutzen setzt den konkreten Codex-Client voraus. Versionsgebundener Stub-Test vor Festlegung der Authentifizierung. | [0B.1](../poc/PROVIDER.md). Windows-Unabhängigkeit betrifft den NAS-Dienst. Ein anderer Client ersetzt die Codex-Abnahme nicht. |
| M-01 | ACCEPTED | Der ursprüngliche Versandmarker war richtig, seine Dauerhaftigkeit und Löschgrenzen blieben offen. | [Ledger](../../ARCHITECTURE.md) mit FULL, Crash-, Migrations-, Restore- und Retentiontests vor v0.0.1. |
| M-02 | ACCEPTED | 30 s waren als Ziel genannt. Compose muss sie ausdrücklich setzen und alle Nachfahren müssen beendet werden. | [Betriebsabnahme](../../DEPLOYMENT.md) mit Prozessbaum, Neustart und Kostenabgleich. |
| M-03 | REQUIRES POC | 512 MiB waren eine Hypothese. Über- und Unterdimensionierung sind beide unbelegt. | Profilvergleich lokal, später auf DS423+ mit Basislast. Keine automatische RAM-Erhöhung oder Containertrennung. |
| M-04 | PARTIALLY ACCEPTED | Eigener limitierter Schlüssel, wirksame Budgetschichten und Preisfilter sind sinnvoll. Ein fehlendes optionales Zusatzbudget ist von einer unbekannten wirksamen Grenze zu unterscheiden. Limitverbrauch und Management-Zugriff nur simulieren. | [0B.3](../poc/PROVIDER.md) verweigert ungeklärte Limits lokal. Keine Abhängigkeit von einer bestimmten HTTP-Antwort oder Management-Key im Testdienst. |
| M-05 | REJECTED | Die Behauptung, die Methode sei unbelegt, widerspricht dem TypeScript-Beispiel der [Model Policy](https://docs.qoder.com/cli/sdk/model-policy). Ein Eintrag im Beispiel garantiert keine Funktion der gepinnten Version. | Methode behalten, Version, tatsächliche Account-Sicht und Kosten vor und nach Sitzungsstart prüfen. Alternativen nur bei eigenem Nachweis. |
| M-06 | ACCEPTED | Der Entwurf erlaubte bereits Test-Bearer. Für v0.0.1 reicht dieser eng begrenzte Modus bei bestandenem Client-Test. | OAuth-Ziel nach Clientmatrix bis v0.1 prüfen. Keine anonyme LAN-Ausnahme. |
| M-07 | PARTIALLY ACCEPTED | IPv6-, Proxy- und Patchnachweise fehlen. Eine pauschale Mindestversion 28.5.2 allein belegt auf DSM weder Schutz noch fehlende Backports. | [NAS-Prüfungen](../../DEPLOYMENT.md) für konkreten Build, effektive Bindungen und beide IP-Familien. Keine eigenmächtigen Updates. |
| L-01 | PARTIALLY ACCEPTED | Beide verlinkten OpenRouter-Seiten waren ohne .md lesbar. CK-Commit war als Referenz gekennzeichnet. Die relativen Links im Originalreview verwenden dagegen teils eine Verzeichnisebene zu wenig und führen ins Leere. | [Quellen](../QUELLEN.md) datiert, kanonische Links beibehalten. Korrigierter Leseweg über [README](../../README.md), Original bleibt unverändert. |
| L-02 | ACCEPTED | Der Plan belegte keine Gleichsetzung, das Katalogschema trennte die Begriffe aber nicht ausdrücklich. | Tarif, Modell-Tier, Multiplikator und belasteten Pool getrennt führen. Kein Gratisanspruch aus einem Namen. |

Bilanz: 9 ACCEPTED, 5 PARTIALLY ACCEPTED, 1 REJECTED, 1 REQUIRES POC, 0 DEFERRED. Verschiebungen betreffen Teilmaßnahmen.

## Was blockiert welche Freigabe?

1. **Isolierter Einstieg** — Nur nach neuem Auftrag. Für 0B.1 und Offline-Simulationen genügen kostenfreie, getrennte Tests ohne echte Zugangsdaten. Vor Qoder live müssen H-01/02/03/05/06 für die Testumgebung erfüllt sein. Vor OpenRouter live gilt M-04. Für beide gelten genehmigte Daten, Grenzen und Abbruchregeln. Kein gegenseitiges Warten.
2. **v0.0.1** — Codex mit Stub und echtem freigegebenem Testauftrag, ein qualifizierter Provider, TLS mit Authentifizierung, keine unkontrollierten Kosten, Crash- und Shutdown-Nachweise. Qoder-Ausfall blockiert einen qualifizierten OpenRouter-Start nicht.
3. **Qoder produktiv** — NO-GO bis zur erneuten Prüfung im tatsächlichen NAS-Profil, zulässigem Dauerbetrieb, nachgewiesenen Lite-Abzügen, Kontrollierbarkeit aller Modellaufrufe und wirksamen Kostenstopps. Ein erfolgreicher Wegwerftest ersetzt diese Nachweise nicht.
4. **v0.1 und später** — Alle produktiven Pfade brauchen NAS-, Restore-, Client- und unabhängige Sicherheitsabnahme sowie Betreiberentscheid. Wirtschaftlicher Erfolg separat nach H-04. OAuth-Ausbau, Automatisierung der Auswahl und parallele Live-Lasttests erst bei Bedarf gemäß [Roadmap](../../ROADMAP.md).

[Prüfplan und Budget](../poc/PROVIDER.md) · [Übergabe](../../HANDOFF.md). Kein Provider qualifiziert, keine Live-Freigabe.
