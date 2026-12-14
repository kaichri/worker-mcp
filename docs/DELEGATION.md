# Delegationsstrategie für Worker MCP

Stand: 14.12.2026. Verbindlicher Teil der [Roadmap v0.0.6](../ROADMAP.md).
Dieses Dokument ist der Planungs- und Messstand für Phase 4; die Umsetzung je
Client erfolgt erst mit Phase 4 und eigener Prüfung. Es installiert keine
Client-Konfiguration von selbst.

## Befund

`worker_execute` ist über CK MCP in ChatGPT und Codex installiert und
funktionsfähig, wird im regulären Entwicklungsalltag aber kaum verwendet. Die
bloße Verfügbarkeit eines MCP-Werkzeugs erzeugt keine Nutzung. Ursachen und
Gegenmaßnahmen:

| Ursache | Gegenmaßnahme |
| --- | --- |
| Das Master-Modell kennt keine Einsatzempfehlung | Aussagekräftige Tool-Beschreibung mit Aufgabentypen und Grenzen |
| Kein aktiver Hinweis zur Delegation | Server-Instructions des MCP-Servers |
| Kein Client-spezifischer Anlaufpunkt | Plugin-Skill (`SKILL.md`), wo der Client Skills unterstützt |
| Regeln stehen im Projekt, nicht beim Agenten | Globale und projektspezifische `AGENTS.md` mit verbindlicher, nutzenorientierter Strategie |
| Verfügbarkeit unbekannt | Statusabruf vor umfangreichen Aufgaben (Phase 3) |
| Nutzen nicht messbar | Messplan mit Einsparungsmessung gegen Vergleichsaufgaben (dieses Dokument) |

## Einsatzempfehlung für `worker_execute` (Entwurf der Tool-Beschreibung)

Zweck: Ausführung einer einzelnen, abgrenzbaren Textaufgabe auf einem
qualifizierten Modell. Kein Dateizugriff, keine Werkzeuge, keine
Folgeaufrufe — der Worker erhält einen Auftragstext plus optionalen Kontext
und liefert einen Ergebnistext mit maschinenlesbarem Ergebnisvertrag
(`complete`, `truncated`, `invalid`, `unconfirmed`, `provider_dispatch`,
Verbrauch).

Geeignete Teilaufgaben: Implementierungsentwürfe und Patchtexte, Unit-Tests
und Testfallgenerierung, unabhängige Code-Reviews, Fehler- und Loganalysen,
Refactoring-Entwürfe, Dokumentation, technische Vergleiche, Analyse
begrenzter Codeabschnitte, Extraktionen und Zusammenfassungen.

Ungeeignet: Aufträge, die Werkzeuge, Dateien oder mehrere Interaktionsschritte
brauchen; Geheimnisse und unzulässige Datenklassen; Aufträge, deren
Ergebnisprüfung teurer ist als das Selbstlösen; triviale Einzeiler.

Die endgültige Beschreibung wird mit der Phase-4-Umsetzung je Client geprüft
(Zeichenbudget, Verhalten des Modells, Messung der Delegationshäufigkeit).

## Server-Instructions (Entwurf)

Kernsatz: „Prüfe bei umfangreichen Aufgaben zuerst, ob ein abgrenzbarer Teil
günstiger zu prüfen ist als selbst zu lösen. Wenn ja, delegiere genau diesen
Teil mit Ziel, Vertrag, Beispiel, Ausgabeformat, Grenzen und Akzeptanzkriterien
an `worker_execute`; prüfe das Ergebnis selbst und ändere Dateien selbst.“

Volltext, Länge und Platzierung (MCP Server Instructions je Client) werden in
Phase 4 festgelegt und gemessen.

## Skill und AGENTS.md

- `SKILL.md` für ChatGPT und Codex, soweit unterstützt: kurzer Arbeitsablauf
  „Teilaufgabe erkennen → Verfügbarkeit prüfen → Auftrag mit engen Grenzen
  senden → Ergebnis prüfen → selbst integrieren“.
- Globale und projektspezifische `AGENTS.md`: verbindliche, aber
  nutzenorientierte Delegationsstrategie ohne fest codierte Provider,
  Tokenbudgets oder Timeouts. Budgets, Timeouts und Reasoning ergeben sich aus
  Aufgabenprofil, Provider-Capabilities und qualifizierten Client-Grenzen.
- Berücksichtigt werden ChatGPT, Codex, Antigravity, Qoder, OpenClaw und
  lokale Coding-Harnesses. Keine Abhängigkeit von einem einzelnen
  Master-Modell oder Client. Bis zur Qualifikation bleibt jede Koordination
  manuell in freigegebenen Harnesses (bestehende AGENTS.md-Regeln gelten
  weiter).

## Dynamische Betriebsparameter

- Technische Worker-Kapazität (Pool, Capabilities, Ledger-Grenzen) und
  tatsächliche Client-Transportgrenzen werden getrennt behandelt. Der
  verwaltete Client-Konsens (aktuell konservativ 2.000 Tokens, 30 Sekunden)
  ist eine Transport- und Qualifikationsentscheidung, keine Worker-Eigenschaft.
- Keine ungeprüfte Unterstützung langer Aufträge voraussetzen: ein größerer
  Auftragsumfang wird zuerst gegen die qualifizierten Grenzen der Route und des
  Clients geprüft, nicht einfach gesendet.
- Worker-Verfügbarkeit vor umfangreichen Aufgaben abrufen (Phase 3 liefert
  Status und Modellübersicht über das CK-MCP-Plugin; bis dahin genügt ein
  kurzer Testaufruf). Bei nicht verfügbaren Workern sofort zum Master-Modell
  zurückkehren.
- Keine unerlaubten Cloud-Aufträge; Cloud nur bei freigegebener Datenklasse,
  Betreiberfreigabe und ausreichendem Budget (Phase 2).

## Verantwortungstrennung

Das Master-Modell bleibt verantwortlich für Architektur, Planung, Integration,
Sicherheitsentscheidungen, Ergebnisvalidierung und produktive Änderungen. Ein
Worker-Ergebnis wird als fremde Daten behandelt: Schema und Größe prüfen,
nichts ausführen, nichts ungeprüft übernehmen. Bei umfangreichen Aufgaben
wird mindestens eine geeignete Teilaufgabe delegiert, sofern ein Worker
verfügbar ist und ein tatsächlicher Nutzen entsteht; wird nicht delegiert, ist
der Grund nachvollziehbar zu benennen. Keine künstlichen Delegationen, keine
unnötigen Wiederholungen.

## Messplan (Phase 4)

Gemessen wird im regulären Entwicklungsalltag über den Ledger plus
Aufgabentagebuch des Master-Modells:

| Messgröße | Quelle |
| --- | --- |
| Delegationshäufigkeit gegen geeignete Teilaufgaben (Ziel ≥ 80 %) | Aufgabentagebuch, Ledger |
| Fachlich akzeptable Ergebnisse (Ziel ≥ 90 %) | Master-Bewertung je Ergebnis |
| Master-Einsparung (Ziel ≥ 20 %, Zielwert 35 %, ambitioniert 50 %) | Vergleichbare Aufgaben mit und ohne Worker; Master-Tokenverbrauch und Dauer. Keine Ableitung aus Worker-Tokenzahlen allein |
| Unerlaubte Cloud-Aufträge (Ziel 0) | Ledger-Auswertung gegen Freigaben und Datenklassen |
| Doppelte Inferenzbuchungen (Ziel 0) | Ledger-Auswertung je Auftrags-ID |
| Künstliche Delegationen (Ziel: kein messbarer Mehrverbrauch bei trivialen Aufgaben) | Master-Tokenverbrauch mit und ohne Worker an trivialen Aufgaben |

Messzeiträume werden vorab festgelegt, Ausreißer werden dokumentiert, keine
Nachträglichkeiten. Die Messung liefert die Abnahme-Grundlage für die
Wirtschaftlichkeit (Roadmap v0.1 · Nutzen).
