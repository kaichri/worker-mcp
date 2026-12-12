# Phase 0A · Unabhängiger Architektur- und Sicherheitsreview

**Projekt:** Worker MCP, `D:\worker-mcp`  
**Stand:** 12.12.2026, Phase 0A (Planung)  
**Rolle:** Unabhängiger Review als Ersatz für Gemini Neon. Nur Lesen und Bewerten. Keine Implementierung, keine Live-Tests, keine Provider- oder NAS-Aufrufe, keine Kontozugriffe, keine Secrets, keine Git-Änderungen.  
**Grundlage:** alle zwölf Plandokumente, insbesondere [HANDOFF.md](../HANDOFF.md), [ARCHITECTURE.md](../ARCHITECTURE.md), [SECURITY.md](../SECURITY.md), [DEPLOYMENT.md](../DEPLOYMENT.md) und [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md). Zusätzlich Herstellerdokumentation zu Qoder, OpenRouter und Docker, geprüft am 12.12.2026.  
**Urteil:** **CONDITIONAL GO für Phase 0B.** Qoder: **CONDITIONAL GO nur für einen Live-PoC in Wegwerfumgebung, Produktion NO-GO**. OpenRouter: **GO für den Live-PoC, Produktion CONDITIONAL GO**. Keine CRITICAL-Befunde in Phase 0A.

---

## 1. Management Summary

Der Plan ist für ein Hobbyprojekt ungewöhnlich diszipliniert. Besonders tragfähig sind die Buchungsregel (Reservierung vor Versand, Netzwerk erst nach Commit), die konservative Sperrlogik ohne Vertrauen in reine Erreichbarkeit, der standardmäßig abgeschaltete Cloud-Pfad, die Trennung von Preis-, Credit- und Tokenbudgets ohne fiktive Wechselkurse sowie der Verzicht auf Messwerte, die es noch nicht gibt. Das Overengineering-Risiko ist niedrig, weil der MVP bewusst klein bleibt und viele Komponenten bereits in spätere Versionen verschoben sind.

Die zentrale Schwäche betrifft nicht die Buchhaltung, sondern die Qoder-first-Strategie. Sie ruht auf drei Annahmen, die in Phase 0A nicht belegt sind:

1. **Isolation:** Ein Qoder-Kindprozess im selben Container unter derselben UID kann Core-Datenbank und fremde Secrets lesen. Die Dokumente erkennen das teilweise an, legen aber keine Produktions-Topologie fest (Sidecar oder getrennte UID plus Nachweise). Der PoC testet eine Testdatei und Netzwerkziele, nicht die tatsächlichen Kernassets.
2. **Kosten:** Ein Agent-Task kann laut Qoder-Dokumentation mehrere Modellaufrufe auslösen; interne Utility-Aufrufe und Retry-/Fallback-Optionen kommen hinzu. `maxTurns: 1` begrenzt Werkzeugrunden, nicht Modellaufrufe. Eine belastbare Obergrenze pro Auftrag und ein harter Monatsstopp sind nicht belegt.
3. **Recht und Abrechnung:** Das persönliche Lite-Konto ist laut Qoder-AGB für die eigene individuelle Nutzung bestimmt; Service Accounts werden für regelmäßige Automatisierung empfohlen; PAT-Limits gelten für automatisierte Workflows; „Share & Improve“, Dritt-LLMs und grenzüberschreitende Verarbeitung sind Datenschutzfragen. Automatisierte Check-ins zur Credit-Beschaffung sind rechtlich heikel.

Der OpenRouter-Pfad ist dagegen technisch und vertraglich der einfachere, unabhängige MVP-Pfad. Er kann allein starten und ist nicht auf Qoder angewiesen.

Der A/B-Nachweis ist noch kein gültiger Wirtschaftlichkeitsnachweis. Die Primärgröße „gemessene Premium-Kontingentbelastung“ ist möglicherweise nicht direkt messbar; der Bewerter ist Astra selbst; 30 Paare sind für kleine Effekte knapp; leichte synthetische Aufgaben, ausgeschlossene Nacharbeit und Token als Ersatzgröße können einen Scheinerfolg erzeugen. Die in [ROADMAP.md](../ROADMAP.md) und [docs/benchmarks/AB.md](../docs/benchmarks/AB.md) angelegte Offenheit ist ehrlich, aber v0.1 verlangt zugleich einen belegten Nettoeffekt. Das ist ein Zielkonflikt, kein Messergebnis.

**Kurzurteil:** Phase 0B darf beginnen, aber nicht als Qoder-Produktionsfreigabe. Der erste belastbare Nutzenpfad ist OpenRouter-only. Qoder bleibt bis zu den unten genannten Nachweisen offline.

---

## 2. Auftrag, Methode und Evidenz

### 2.1 Ausgangsstand

- Branch `main`, noch kein Commit; alle Plandokumente sind untracked. `docs/reviews` existierte vor diesem Review nicht.
- Phase 0A; keine Implementierung, keine Live-Tests, keine Konten, keine NAS-Prüfung.
- Dieses Dokument ist der einzige neu angelegte Inhalt. Es ändert keine Architekturentscheidung und enthält keinen Anwendungscode.

### 2.2 Evidenzklassen

| Klasse | Bedeutung | Beispiele in diesem Review |
| --- | --- | --- |
| **A · verifiziert** | Am 12.12.2026 in Herstellerdokumentation oder Release Notes gelesen; keine Laufzeitmessung | Qoder-SDK-Optionen und Usage-Felder; Qoder-AGB Abschnitte 2.3, 3.2.11, 5.1, 7.5.2, 8.3; Qoder-Auth-Empfehlung Service Account; OpenRouter `GET /key`, `GET /credits`, Routing-Parameter; Docker-28-Release-Notes |
| **B · dokumentiert** | Im Plan als Fähigkeit oder Absicht beschrieben, nicht ausgeführt | Reservierungs-Ledger; Zustandsautomat; Cloud-Sperre; Backup-/Rollback-Plan; PoC-Schritte; A/B-Design |
| **C · unbestätigt** | Annahme, die erst in 0B oder durch den Betreiber belegt werden muss | 4,90 USD im ersten Monat; ca. 4.000 Credits inkl. Check-ins; MiniMax-M4- und MiMo-Multiplikatoren; keine Overages; DSM-Docker-Version; Port 18082; Codex-Remote-MCP-Unterstützung; tatsächliche Qoder-Isolation; tatsächliche Lite-Abbuchung |

**Wichtig:** Herstellerdokumentation ist keine Messung des persönlichen Kontos. Die Qoder-Dokumentation kann sich ändern. Die Qoder-AGB tragen den Stand „Last updated: April 29, 2026“. Vor 0B sind Version, Bedingungen und Signaturen erneut zu prüfen.

### 2.3 Nicht geprüft

Nicht geprüft wurden: MCP-Spezifikationsversion im Detail, Go-SDK-Kompatibilität, SQLite-Treiberlaufzeit, DSM-Oberfläche, Codex-Client, Qoder-Binary, Qoder-Konto, OpenRouter-Konto, NAS, Netzfirewall, Reverse Proxy. Diese Punkte sind bewusst offen und werden unten als Bedingungen geführt. Dieser Review ist keine Rechtsberatung und kein Penetrationstest.

---

## 3. Tragende Entscheidungen

Diese Entscheidungen sollten unverändert bleiben; sie sind die Grundlage, auf der die Befunde aufsetzen:

- **Reservierung vor Versand.** Ohne erfolgreiche SQLite-Buchung kein Netzwerkaufruf; alle Fenster und Slots in einer kurzen Schreibtransaktion; ganzzahlige Untereinheiten aufrunden. Das ist die richtige Reihenfolge.
- **Idempotenz.** Eindeutiger Schlüssel aus Client und `request_id`, zusätzlich Eingabefingerabdruck; doppelte IDs liefern Status ohne Neuversand; nach Absturz nur sicher unversendete Reservierungen freigeben; unklare Kosten bis zum Abgleich binden; tatsächliche Nutzung genau einmal je Versuch buchen.
- **Konservative Sperren.** Strengste aktive Sperre gewinnt; Erreichbarkeit allein genügt nie; positive frische Nachweise heben nur die passende Sperre auf; neue Modelle bleiben UNQUALIFIED; keine automatische Ausweichroute mit schwächerem Datenschutz.
- **Keine fiktiven Wechselkurse.** Getrennte Budgets für USD, Credits und optional Token; unbekannte Werte bleiben null; angeforderte und bestätigte Modellidentität getrennt.
- **Cloud standardmäßig aus.** Nur synthetische oder ausdrücklich freigegebene Daten; dienstliche, vertrauliche und personenbezogene Inhalte gesperrt; keine Token-Weitergabe; Scopes `worker:read` und `worker:execute`.
- **Kleiner MVP.** Zunächst nur `worker_execute`; `worker_list`/`worker_status`, Fallback, Batches, Metriken und Multi-Provider-live kommen später. Das ist kein Overengineering.
- **Betriebliche Disziplin.** Eigenes Repository, eigener Compose-Name, eigenes Volume und eigene Secrets; keine CK-Tokens, -Datenbanken, -OAuth-Schlüssel oder gemeinsamen Mounts; zwölf Update-Schritte mit Rollback; keine destruktiven Befehle; kein Docker-Socket, kein Host-Netz, `cap_drop ALL`, `no-new-privileges`, read-only Rootfs, tmpfs-HOME.
- **Ehrliche Quellen.** Keine Beispielwerte als Messungen; Herstellerangaben und Laufzeitnachweise getrennt; PoC-Ergebnisbogen statt Rohdaten. Das ist für ein Planungsdokument vorbildlich.

---

## 4. Befunde

### Übersicht

| ID | Schwere | Kurz | Blockiert |
| --- | --- | --- | --- |
| H-01 | HIGH | Qoder-Kindprozess ohne belastbare Sicherheitsdomäne | Qoder-Produktion; Live-PoC nur Wegwerfumgebung |
| H-02 | HIGH | Qoder-Kostenobergrenze nicht belegbar | Qoder-Live-PoC und -Produktion |
| H-03 | HIGH | Qoder-AGB, Account, PAT und Datenschutz nicht freigegeben | Qoder-Live-PoC und -Produktion |
| H-04 | HIGH | A/B-Wirtschaftlichkeitsnachweis methodisch nicht belastbar | v0.1-Abnahme; 0B-Pilot |
| H-05 | HIGH | Deny-by-Default-Konfiguration für Qoder unvollständig | Qoder-Live-PoC |
| H-06 | HIGH | Egress-/Netzwerkisolation des Qoder-Kindprozesses nicht durchsetzbar | Qoder-Live-PoC und -Produktion |
| H-07 | HIGH | Codex-Kompatibilität ungeprüft, trägt aber v0.0.1 | v0.0.1; Live-MVP |
| M-01 | MEDIUM | SQLite-Durabilität, Migration und Retention nicht testbar spezifiziert | v0.0.1/Produktion |
| M-02 | MEDIUM | Shutdown, Process-Reaping und Compose-Frist | v0.0.1/Produktion |
| M-03 | MEDIUM | 512-MiB-Hypothese für Qoder + Node unrealistisch | v0.1-NAS-Abnahme |
| M-04 | MEDIUM | OpenRouter-Schlüssellimit, Management-Key-Trennung und Budgetschichten | Live-PoC/Produktion |
| M-05 | MEDIUM | `getAvailableModels()` nicht belegt; Discovery-Kriterium so nicht prüfbar | 0B Qoder |
| M-06 | MEDIUM | OAuth-2.1-Vollausbau für LAN-MVP verfrüht | v0.0.1-Umfang |
| M-07 | MEDIUM | Docker-/DSM-/Port-/Proxy-Annahmen plausibel, aber ungeprüft | v0.1-NAS-Abnahme |
| L-01 | LOW | Quellenlinks und Methodennamen teilweise stale | 0B-Dokumentation |
| L-02 | LOW | Modell-Tier „lite“ und Lite-Abo werden begrifflich vermischt | 0B-Kostenmodell |

---

### H-01 · Qoder-Kindprozess ohne belastbare Sicherheitsdomäne

**Schweregrad:** HIGH  
**Blockiert:** Qoder-Produktion; Live-PoC nur in Wegwerfumgebung ohne echte Kernsecrets  
**Datei/Abschnitt:** [SECURITY.md](../SECURITY.md) „Worker → Provider“; [docs/adr/0001-kern.md](../docs/adr/0001-kern.md) Zeile „Ein Container, unabhängige Berechtigungen“ und „Kritische Abwägungen“; [DEPLOYMENT.md](../DEPLOYMENT.md) „Build und Laufzeit“; [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritte 3 und 6.

**Gegenbeispiel:** Der Qoder-CLI/SDK-Prozess läuft im selben Container unter derselben UID wie der Go-Core. Ein SDK-Update, eine fehlerhafte CLI-Version, ein unerwartet geladener MCP-Server oder ein kompromittierter Hilfsprozess öffnet `/data/worker.sqlite3` oder liest `/run/secrets/qoder_pat`. Werkzeuge können leer sein; der Prozess selbst bleibt derselbe UID und hat dieselben Dateirechte. Der PoC prüft eine Testdatei und Netzwerkziele, aber nicht die tatsächliche Core-DB und die fremden Secrets.

**Auswirkung:** Offenlegung des PAT oder der Buchungsdaten, Manipulation des Ledgers, Umgehung von Budgets. Die Aussage „Sperren auf Betriebssystemebene nachweisen“ ist mit dem geplanten Einzelcontainer und gleicher UID nicht erfüllbar. Qoder darf so nicht in Produktion.

**Kleinste Korrektur:** Vor jedem Qoder-Live-Test eine der drei Varianten festlegen: (a) Qoder als Sidecar mit eigener UID, eigenem Netzwerk und nur einem schmalen stdio-/Socket-Protokoll; (b) im Einzelcontainer eine zweite UID für Qoder, Core-DB und Secrets nur für die Core-UID lesbar, kein gemeinsames Env, seccomp/AppArmor und Egress-Filter; (c) Qoder in Produktion deaktiviert lassen. Variante (a) oder (b) muss mit Canaries nachgewiesen werden. Ein leeres Arbeitsverzeichnis ist ausdrücklich kein Nachweis.

**Prüfbarer Test:** Canary-Dateien mit eindeutigem Inhalt an DB-Pfad und Secret-Pfad anlegen. Qoder mit einem präparierten SDK/CLI-Start und einem Delegationsversuch ausführen. Aus kindlicher Sicht Lesen und Verbinden versuchen; `EACCES`/`ECONNREFUSED` und ein leerer Env-Dump müssen nachweisbar sein. Zusätzlich Prozessbaum, Zombies und Session-Dateien prüfen. Erst wenn der Test mit echtem Qoder und mit einer simulierten SDK-Erweiterung besteht, gilt die Isolation als belegt.

---

### H-02 · Qoder-Kostenobergrenze nicht belegbar

**Schweregrad:** HIGH  
**Blockiert:** Qoder-Live-PoC (ohne Worst-Case-Messung) und Qoder-Produktion  
**Datei/Abschnitt:** [ARCHITECTURE.md](../ARCHITECTURE.md) „Entscheidung je Auftrag“, „Buchungsregel“, Adapter-Vertrag; [docs/adr/0001-kern.md](../docs/adr/0001-kern.md) „Kritische Abwägungen“; [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritte 5, 7, 8; [docs/OPEN_QUESTIONS.md](../docs/OPEN_QUESTIONS.md) Zeile 0B.

**Gegenbeispiel:** Ein einzelner `worker_execute`-Auftrag löst einen Hauptaufruf, einen internen Utility-Aufruf und wegen `--max-model-request-retries` oder `fallbackModel` einen weiteren Aufruf aus. Die Reservierung deckt nur eine erwartete Antwort. Zwei konkurrierende Aufträge verbrauchen den Rest des Lite-Pools; der lokale Zähler merkt es erst nach der Abbuchung. Einen harten Monatsstopp beim Anbieter gibt es für das persönliche Lite-Konto nicht.

**Auswirkung:** Ungeplante Mehrkosten, Verletzung der Kernzusage „ein Auftrag, ein Versuch, ein Kostenrahmen“, kontaminierte A/B-Messung. Die Qoder-Dokumentation bestätigt ausdrücklich, dass ein Agent-Task mehrere Modellaufrufe auslösen kann; `maxTurns` begrenzt Werkzeugrunden, nicht Modellaufrufe. `maxTurns: 1` ist daher kein Kostenbeweis.

**Kleinste Korrektur:** `--max-model-request-retries 0` setzen und testen; `fallbackModel` nicht setzen; `model` fest binden, kein `auto`; `maxOutputTokens` auf das CLI-Flag abbilden; pro Auftrag eine gemessene Worst-Case-Obergrenze über mindestens 20 identische Läufe plus zwei parallele Läufe reservieren; einen harten Monatsstopp lokal und, falls verfügbar, beim Anbieter erzwingen; ohne nachweislich keine Overages oder ohne harten Stopp Qoder-Produktion sperren.

**Prüfbarer Test:** 20 identische synthetische Aufträge und zwei parallele Aufträge; alle `message.message.usage`-Werte, `result.total_credits`, `result.modelUsage` und Kontodeltas erfassen. Die Reservierung muss jeden Ist-Wert decken. Retry und Fallback injizieren; nach Erreichen der Grenze muss der nächste Auftrag ohne Provideraufruf mit `BUDGET_EXCEEDED` enden. Ein einzelner Null-Delta-Lauf beweist nichts.

---

### H-03 · Qoder-AGB, Account, PAT und Datenschutz nicht freigegeben

**Schweregrad:** HIGH  
**Blockiert:** Qoder-Live-PoC (Account/PAT) und Qoder-Produktion  
**Datei/Abschnitt:** [docs/OPEN_QUESTIONS.md](../docs/OPEN_QUESTIONS.md) Zeile „Vor Live-PoC“; [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritte 1 und 7; [SECURITY.md](../SECURITY.md) „Worker → Provider“; [docs/QUELLEN.md](../docs/QUELLEN.md) Qoder-Abschnitt.

**Gegenbeispiel:** Der 24/7-Dienst nutzt das persönliche Lite-Konto des Betreibers für drei Clients. Die Qoder-AGB (Stand 29.04.2026) sagen in Abschnitt 2.3, das Konto sei „solely for your own individual use“ und dürfe nicht Dritten zugänglich gemacht werden; für regelmäßige Automatisierung empfehlen die Auth-Dokumente einen Service Account. PAT-Limits gelten für Hintergrund-Agenten und automatisierte Workflows; weitere Modellaufrufe können fehlschlagen. „Share & Improve“ ist möglicherweise aktiv; User Content kann laut Abschnitt 8.3 an Dritt-LLMs gehen und laut 5.1.8 grenzüberschreitend verarbeitet werden. Die Credit-Beschaffung über automatisierte Check-ins berührt Abschnitt 3.2.11 („avoid the relevant fees“) und Abschnitt 2.4 (Missbrauch von Aktionen). Die 4.000 Credits inklusive Check-ins sind eine Betreiberannahme, keine Messung.

**Auswirkung:** Kontosperre, Rechts- und Datenschutzverstoß, unzuverlässige Automatisierung, ungeplante Datenweitergabe. Die Qoder-first-Strategie ist ohne Klärung nicht tragfähig; die vorhandene Lite-Subscription ist kein ausreichender Grund, diese Fragen zu überspringen.

**Kleinste Korrektur:** Betreiber klärt schriftlich oder durch dokumentierte Anbieterauskunft: Zulässigkeit der Weitergabe eigener Aufgaben über einen dauerhaften Dienst, PAT für Automatisierung, Service-Account-Erfordernis, Datenklassen und Empfänger, „Share & Improve“-Opt-out für CLI/Agent, Aufbewahrung und Dritt-LLMs. Dediziertes Konto und dedizierter PAT für den Dienst; falls Service Account nur mit Organisation verfügbar ist, diesen Weg prüfen. Keine automatisierten Check-ins als Budgetgrundlage; Verlängerungspreis statt Aktionspreis. Keine personenbezogenen, vertraulichen oder dienstlichen Daten. Ohne Klärung bleibt Qoder offline.

**Prüfbarer Test:** Datenfluss-Inventar je Datenklasse und Empfänger; PAT-Scope, Ablauf und Widerruf testen; Quota vor/nach einem Minimalauftrag; Nachweis des Opt-outs (ohne Secrets); Kontosperr-/Abbruchverhalten bei ungültigem PAT; schriftliche Freigabe des Betreibers. Kein Test mit echten vertraulichen Daten.

---

### H-04 · A/B-Wirtschaftlichkeitsnachweis methodisch nicht belastbar

**Schweregrad:** HIGH  
**Blockiert:** v0.1-Abnahme; 0B-Pilotdesign  
**Datei/Abschnitt:** [docs/benchmarks/AB.md](../docs/benchmarks/AB.md) Punkte 1–5 und Antigravity-Absatz; [ROADMAP.md](../ROADMAP.md) v0.1; [README.md](../README.md) „Kleinster Nutzennachweis“; [ARCHITECTURE.md](../ARCHITECTURE.md) „Entscheidung je Auftrag“.

**Gegenbeispiel:** 30 leichte synthetische Aufgaben, bei denen das Worker-Modell und Astra beide erfolgreich sind. Astra bewertet die eigene Arbeit; B zählt nur erfolgreiche Worker-Läufe, nicht Fehlrouting, Prüfzeit und Nacharbeit; die Premium-Quota ist nicht direkt messbar, also werden Tokens als Ersatzgröße genommen. Ergebnis: „40 % Ersparnis“, obwohl im echten Workflow keine Zeit oder Quota gespart wird. Ein anderes Modell-Update verändert die Qualität während des Messfensters.

**Auswirkung:** Scheinerfolg, falsche Produktionsfreigabe, verschwendeter Aufwand. Der Plan verlangt in v0.1 einen belegten Nettoeffekt, lässt aber gleichzeitig offen, dass der wirtschaftliche Nachweis ohne direkte Quota-Messung offenbleiben kann. Dieser Zielkonflikt muss vor dem A/B-Lauf entschieden werden, nicht danach.

**Kleinste Korrektur:** Vorregistrierung von Hypothesen, Aufgaben, Rubrik, Stichprobe und Auswertung; unabhängige blinde Bewertung, nicht durch Astra; alle Versuche, Fehlschläge, Nacharbeit, Prüfzeit und Worker-Tokens zählen; primär Premium-Quota-Delta, Token nur als klar gekennzeichnete Sekundärgröße; 8–10 Paare als früher Pilot vor den 30; Modelle, Tarife und Preise im Messfenster einfrieren; Median, P95 und Streuung berichten; ohne direkte Quota-Messung keine Ersparnisbehauptung.

**Prüfbarer Test:** Pilot mit bekanntem Effekt und Negativkontrolle; Inter-Rater-Agreement der blinden Bewertung; Audit einer Stichprobe; Prüfung, dass Fehlversuche und Nacharbeit tatsächlich in B enthalten sind; Nachweis, dass A und B denselben Snapshot und dieselbe Frist nutzen; keine nachträgliche Änderung der Rubrik.

---

### H-05 · Deny-by-Default-Konfiguration für Qoder unvollständig

**Schweregrad:** HIGH  
**Blockiert:** Qoder-Live-PoC  
**Datei/Abschnitt:** [SECURITY.md](../SECURITY.md) „Keine Hooks, Plugins, MCP-Server, Shell, Workspace-Tools, Subagenten oder persistente Gesprächshistorie“; [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritt 3; [docs/adr/0001-kern.md](../docs/adr/0001-kern.md) „SDK als erster Qoder-Qualifikationskandidat“.

**Gegenbeispiel:** Der PoC setzt `tools: []` und `maxTurns: 1`, aber nicht `persistSession: false`, `settingSources: []`, `strictMcpConfig: true`, `mcpServers: {}`, `hooks: {}`, `skills: []`, `plugins: []`. Eine projektlokale `.qoder`-Konfiguration lädt einen Hook oder MCP-Server; die Sitzung speichert den Prompt; `fallbackModel` wechselt still das Modell; `env` erbt den PAT oder den DB-Pfad; `--max-model-request-retries` wiederholt einen Aufruf. Die Qoder-Dokumentation bestätigt: Ohne `tools` enthält die Standardoberfläche persistente Task-Werkzeuge; ein leeres Array deaktiviert alle Werkzeuge; `allowedTools` ist eine Vorab-Freigabeliste, keine Einschränkung; `persistSession` ist standardmäßig aktiv; `settingSources: []` überspringt Nutzer-/Projekt-/lokale Einstellungen; `skills: []` deaktiviert alle Skills; `strictMcpConfig` kann MCP aus Einstellungen und Plugins ausschließen. Diese Optionen müssen explizit gesetzt und getestet werden, nicht angenommen.

**Auswirkung:** Prompt-/Code-Leak, unerwünschte Toolausführung, zusätzliche Modellaufrufe, falsch negatives Isolationsergebnis. Der PoC kann „null Tools“ melden, während ein Seitenpfad weiterhin aktiv ist.

**Kleinste Korrektur:** Ein vollständiges Qoder-Kindprofil festschreiben: `tools: []`, zusätzlich `disallowedTools` als Verteidigungsschicht, `maxTurns: 1`, geschlossener `permissionMode`, `canUseTool` verweigert, `settingSources: []`, `strictMcpConfig: true`, `mcpServers: {}`, `hooks: {}`, `skills: []`, `plugins: []`, `persistSession: false`, frische Session-ID, kein Resume/Fork/Continue, `fallbackModel` nicht gesetzt, feste Modell-ID, `--max-model-request-retries 0`, `maxOutputTokens` gemappt, Env-Allowlist statt `process.env`, leeres Arbeitsverzeichnis, `HOME`/`XDG_*` auf tmpfs, kein `--worktree`, kein `--remote`, keine Hintergrundtasks, Side Questions oder Subagenten. CLI und SDK mit Prüfsumme pinnen.

**Prüfbarer Test:** Präparierte Nutzer- und Projektkonfiguration mit Canary-Hook/MCP/Skill; Start muss trotzdem null effektive Tools, null Commands/Agents/Skills/MCP und ein leeres Session-Verzeichnis zeigen. Canary-Datei, Shell, Netzwerk und Delegation müssen scheitern. Env-Dump darf keine Secrets enthalten. Retry-/Fallback-Injektion darf keinen zweiten Aufruf erzeugen. 100 Wiederholungen mit identischem Ergebnis.

---

### H-06 · Egress-/Netzwerkisolation des Qoder-Kindprozesses nicht durchsetzbar

**Schweregrad:** HIGH  
**Blockiert:** Qoder-Live-PoC (Isolationsnachweis) und Qoder-Produktion  
**Datei/Abschnitt:** [SECURITY.md](../SECURITY.md) „Feste HTTPS-Ziele … ausgehenden Verkehr begrenzen“; [DEPLOYMENT.md](../DEPLOYMENT.md) „Build und Laufzeit“ (eigener Bridge-Bereich); [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritt 6.

**Gegenbeispiel:** Der Qoder-Kindprozess ignoriert `HTTPS_PROXY` und verbindet direkt zu einem beliebigen Host. Die Docker-Bridge erlaubt standardmäßig ausgehenden Verkehr; `cap_drop` und `no-new-privileges` ändern daran nichts. Der Kindprozess erreicht den Go-Core auf `127.0.0.1`, andere Container oder das LAN über NAT. Ein Tool- oder Plugin-Pfad exfiltriert Daten; ein manipulierter SDK-Aufruf umgeht den vorgesehenen Proxy.

**Auswirkung:** Datenabfluss, SSRF zu NAS-Diensten, nicht budgetierte Provideraufrufe. Die Isolation ist dann nur eine Tool-Liste, keine Netzwerkgrenze.

**Kleinste Korrektur:** Qoder in einen Sidecar mit eigenem Netzwerk und Egress-Allowlist (nur Qoder-Endpunkte; kein Core, kein LAN) verschieben; alternativ ein internes Docker-Netz plus Proxy für erlaubte Ziele. Das SDK-`proxy`-Feld kann den CLI-Verkehr zwingen, ersetzt aber keine Netzwerkrichtlinie, weil Werkzeuge und Subprozesse die Umgebung erben können. Wenn keine belastbare Egress-Kontrolle möglich ist, Qoder deaktivieren; der OpenRouter-Pfad benötigt nur den festen Host im Go-Core.

**Prüfbarer Test:** Aus dem Kindprozess DNS/TCP zu Core, NAS und einem nicht erlaubten externen Ziel versuchen; alle müssen scheitern. `ss`/Conntrack und Proxy-Logs prüfen. Zusätzlich Env-Manipulation (`HTTPS_PROXY` entfernen) und direkten Socket-Versuch testen. Der Test muss unabhängig vom Modelltext sein.

---

### H-07 · Codex-Kompatibilität ungeprüft, trägt aber v0.0.1

**Schweregrad:** HIGH  
**Blockiert:** v0.0.1 und Live-MVP  
**Datei/Abschnitt:** [README.md](../README.md) „Kleinster Nutzennachweis“; [ROADMAP.md](../ROADMAP.md) v0.0.1; [DEPLOYMENT.md](../DEPLOYMENT.md) Schritt 11; [SECURITY.md](../SECURITY.md) „Client → Worker“.

**Gegenbeispiel:** Die eingesetzte Codex-Version unterstützt den entfernten MCP-/Streamable-HTTP-Modus mit benutzerdefinierter Authentifizierung nicht oder nur über stdio. Der erste v0.0.1-Akzeptanztest („ein akzeptierter Testentwurf aus Codex“) ist nicht erfüllbar. Ein nachträglicher Brückenprozess wäre eine neue Komponente; ein vollständiger OAuth-Ausbau würde das Problem nicht lösen, wenn der Client das Protokoll nicht spricht.

**Auswirkung:** Verzögerung des MVP, Umplanung der Client-Reihenfolge, möglicherweise Überbau für einen Client, der die Funktion nicht nutzt. Der Plan setzt Codex als ersten Client, ohne die Kompatibilität belegt zu haben.

**Kleinste Korrektur:** In 0B einen kurzen, kostenlosen Kompatibilitäts-Spike durchführen: Codex-Version, Remote-MCP/Streamable HTTP, statische Bearer-Header, OAuth-Unterstützung, Reconnect. Ergebnis dokumentieren. Wenn Codex nicht passt, Antigravity/OpenClaw zuerst prüfen oder einen späteren stdio-Brückenpfad planen; OAuth 2.1 als Vollausbau zurückstellen. Für frühe Tests kurzlebige statische Test-Bearer je Client zulassen, wie in SECURITY.md vorgesehen.

**Prüfbarer Test:** Handshake, `tools/list`, autorisierter `worker_execute`-Stub, 401 ohne Token, 403 bei falschem Scope/Origin, Reconnect nach Proxy-Neustart. Alles ohne Windows-PC und ohne echten Provideraufruf.

---

### M-01 · SQLite-Durabilität, Migration und Retention nicht testbar spezifiziert

**Schweregrad:** MEDIUM  
**Blockiert:** v0.0.1/Produktion  
**Datei/Abschnitt:** [ARCHITECTURE.md](../ARCHITECTURE.md) „Buchungsregel“; [DEPLOYMENT.md](../DEPLOYMENT.md) „Konfiguration und Persistenz“ und Update-Schritte; [SECURITY.md](../SECURITY.md) „Nachvollziehbarkeit“; [docs/adr/0001-kern.md](../docs/adr/0001-kern.md) SQLite-Zeile.

**Gegenbeispiel:** Stromausfall nach dem Commit einer Reservierung, aber vor dem Festschreiben auf Platte; `synchronous=NORMAL` verliert die letzte Transaktion. Nach dem Neustart wirkt die Reservierung frei und wird erneut gesendet. Oder eine Migration bricht nach der ersten Änderung ab; die Altsicherung ist nicht eindeutig zugeordnet. Oder die Retention löscht eine Reservierung, bevor eine verspätete Usage eintrifft.

**Auswirkung:** Doppelbuchung, verlorene Buchung, nicht rekonstruierbarer Kostenstand. Die Backup- und Rollback-Absicht ist gut, aber die konkreten Pragma- und Fehlerinjektionstests fehlen.

**Kleinste Korrektur:** Für buchungskritische Schreibvorgänge `journal_mode=WAL` und `synchronous=FULL`; `busy_timeout`; `BEGIN IMMEDIATE`; versionierte Migrationen in einer Transaktion mit Pre-/Post-`integrity_check`; SQLite Online Backup API statt Live-Dateikopie; SHA und Image-ID dem Backup zuordnen; Ledger/Reservierungen mindestens bis zum maximalen Late-Usage-Fenster aufbewahren, ungelöste Fälle nie löschen; jeder Schritt mit Fehlerinjektion testen.

**Prüfbarer Test:** Prozess nach dem Senden hart beenden; Duplicate-ID und verspätete Usage einspielen; genau ein Provideraufruf und genau eine Buchung dürfen entstehen. Migrationsfehler nach der ersten Änderung injizieren; Restore in neues Volume; `integrity_check`, Zeilenzahlen und offene Reservierungen vergleichen. Retention-Löschung gegen eine noch offene Reservierung testen.

---

### M-02 · Shutdown, Process-Reaping und Compose-Frist

**Schweregrad:** MEDIUM  
**Blockiert:** v0.0.1/Produktion  
**Datei/Abschnitt:** [DEPLOYMENT.md](../DEPLOYMENT.md) „Betriebsabnahme“ (Shutdown); [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritt 8.

**Gegenbeispiel:** Docker Compose beendet den Container nach der Standardfrist von 10 s, während der Core 20 s lang abbaut. Der Qoder-Enkelprozess überlebt oder wird nicht abgebrochen; beim Neustart wird ein Auftrag doppelt gesendet. SIGTERM erreicht nur PID 1, nicht die Prozessgruppe.

**Auswirkung:** Doppelversand, unklare Kosten, Zombieprozesse, DB-Sperre. Die 20-s-Abbauzeit ist nur wirksam, wenn die Compose-Frist explizit größer ist.

**Kleinste Korrektur:** `stop_grace_period: 30s` explizit in die Compose-Definition; SIGTERM an die Prozessgruppe; PID-1-Reaping durch Init oder Go-Routine; auf Kindprozesse warten; `pids_limit`; Abbruch binnen 5 s im Test; Readiness vor Drain; unklare Kosten sichern.

**Prüfbarer Test:** Auftrag in Flight, SIGTERM, Prozessbaum und Exit-Codes prüfen; Neustart; kein zweiter Provideraufruf, keine Zombies, keine offene Sperre. Mit und ohne Compose-Stopp testen.

---

### M-03 · 512-MiB-Hypothese für Qoder + Node unrealistisch

**Schweregrad:** MEDIUM  
**Blockiert:** v0.1-NAS-Abnahme  
**Datei/Abschnitt:** [DEPLOYMENT.md](../DEPLOYMENT.md) „Build und Laufzeit“ und „Betriebsabnahme“ (Ressourcen); [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Ergebnisbogen.

**Gegenbeispiel:** Go-Core, Node, Qoder-CLI und SDK überschreiten 512 MiB. Während eines bezahlten Aufrufs greift der OOM-Killer; der Auftrag ist ungeklärt, der Neustart könnte doppelt senden. Die 80-%-Grenze wird nur auf dem Papier eingehalten, weil der Test mit einem Stub statt mit Qoder läuft.

**Auswirkung:** Instabilität, Kosten, Störung von Nachbardiensten. Eine 512-MiB-Zusage ohne Qoder-Messung wäre eine unbelegte Kapazitätsaussage.

**Kleinste Korrektur:** Qoder-Profil separat bei 512, 768 und 1024 MiB messen; harte Grenze setzen; bei OOM Qoder deaktivieren oder in einen Sidecar mit eigener Ressourcengrenze verschieben; 24-h-Beobachtung; Peak-RAM, P95-Latenz und Neustarts je Profil berichten; keine Aussage über Nachbardienste ohne Basislast.

**Prüfbarer Test:** 15 min Leerlauf, 30 min Stub-Last, dann Qoder-Minimalaufträge; `docker stats`, DSM, OOM-Events; 24 h; OOM-Injektion; Nachbarcontainer ungestört.

---

### M-04 · OpenRouter-Schlüssellimit, Management-Key-Trennung und Budgetschichten

**Schweregrad:** MEDIUM  
**Blockiert:** Live-PoC/Produktion  
**Datei/Abschnitt:** [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) OpenRouter 1–3; [ARCHITECTURE.md](../ARCHITECTURE.md) „Buchungsregel“; [SECURITY.md](../SECURITY.md) „Worker → Provider“.

**Gegenbeispiel:** Der Inferenzschlüssel hat `limit: null`; nur der lokale Zähler begrenzt die Ausgabe. Ein Bug oder ein paralleler Prozess gibt mehr aus. Das Konto wird auch privat genutzt; `/api/v1/credits` zeigt nur Gesamtsummen und benötigt einen Management-Key, der nicht in den Inferenzpfad gehört. Eine Guardrail-/Workspace-Budgetschicht blockiert früher als das Schlüssellimit.

**Auswirkung:** Unbegrenzte Ausgabe, falsch berechnetes Restbudget, versehentliche Management-Rechte im Inferenzpfad. Die OpenRouter-Dokumentation bestätigt: `limit` und `limit_remaining` sind nullable; `effective_budget` kann eine andere wirksame Grenze anzeigen; `/credits` verlangt einen Management-Key.

**Kleinste Korrektur:** Dedizierten Inferenzschlüssel mit nicht-null Monatslimit anlegen; `limit_remaining` und `effective_budget` vor jedem Lauf prüfen; bei `null` oder unklarer Schicht fail-closed; `/credits` nur mit separatem, minimal berechtigtem Management-Key und nie im Inferenzpfad; zusätzlich `max_price` je Request als Verteidigungsschicht; Konto-/Guardrail-Budgets dokumentieren.

**Prüfbarer Test:** Schlüssel mit Limit anlegen, Limit ausschöpfen, 402/403 prüfen; parallele Anfragen; `/key` und `/credits` kreuzweise abgleichen; Management-Key im Inferenzpfad muss 403 liefern; Rotation und Widerruf testen. Kein echter Produktionsschlüssel im Test.

---

### M-05 · `getAvailableModels()` nicht belegt; Discovery-Kriterium so nicht prüfbar

**Schweregrad:** MEDIUM  
**Blockiert:** 0B Qoder  
**Datei/Abschnitt:** [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritt 4; [docs/QUELLEN.md](../docs/QUELLEN.md) Qoder-TypeScript-Referenz.

**Gegenbeispiel:** Der PoC ruft `getAvailableModels()` auf; diese Methode ist in der am 12.12.2026 geprüften SDK-Referenz nicht belegt. Belegt sind `initializationResult().models`, `--list-models` und `resolveModel`. Der Test scheitert aus dem falschen Grund. Oder das Öffnen einer Sitzung löst bereits einen internen Utility-Aufruf aus, der Credits verbraucht, bevor ein Auftrag gestellt wurde.

**Auswirkung:** Nicht verifizierbares PoC-Kriterium; ungeplante Discovery-Kosten; falsche Aussage über den Katalog.

**Kleinste Korrektur:** Katalog über `initializationResult().models`, `--list-models` oder einen dokumentierten Modell-Endpunkt lesen; Discovery mit eigenem kleinen Budget und Quota-Vorher/Nachher-Messung; Öffnen der Sitzung ohne Nutzauftrag auf Inferenz prüfen; fehlende Felder als unbekannt markieren, nicht als null oder frei.

**Prüfbarer Test:** Sitzung ohne Prompt öffnen; Quota vor/nach; `initializationResult` dokumentieren; ungültige Modell-ID; Callback-Timeout bei `resolveModel`; kein Browserdialog; Katalog gegen UI abgleichen.

---

### M-06 · OAuth-2.1-Vollausbau für LAN-MVP verfrüht

**Schweregrad:** MEDIUM  
**Blockiert:** v0.0.1-Umfang  
**Datei/Abschnitt:** [SECURITY.md](../SECURITY.md) „Client → Worker“; [docs/OPEN_QUESTIONS.md](../docs/OPEN_QUESTIONS.md) „Vor v0.1“; [ROADMAP.md](../ROADMAP.md) v0.0.1.

**Gegenbeispiel:** Für den ersten Codex-Test wird ein vollständiger OAuth-2.1-Ressourcenserver mit Protected Resource Metadata, Ausstellerwahl, Audience, PKCE und Scopes gebaut, obwohl Codex den Modus nicht unterstützt und die drei Clients noch nicht geprüft sind. Der MVP verzögert sich; die Sicherheit hängt am Ende doch an statischen Test-Bearern.

**Auswirkung:** Overengineering, Zeitverlust, zusätzliche Fehlerfläche. Die Sicherheitsziele (Authentifizierung, Scopes, per-Client-Limits) sind auch mit kurzlebigen statischen Bearern über TLS erreichbar.

**Kleinste Korrektur:** v0.0.1 mit kurzlebigen, pro Client provisionierten statischen Bearern über TLS, gehasht at rest, Scopes `worker:read`/`worker:execute`, Rotation und Widerruf; OAuth 2.1 als Ziel für v0.1 nach Client-Matrix und NAS-Abnahme. Die Verträge und Negativtests bleiben gleich.

**Prüfbarer Test:** 401 ohne Token, 403 bei falschem Scope, per-Client-Limit, Rotation, Widerruf, kein Token-Passthrough, kein Provideraufruf bei Ablehnung. Später OAuth-Pfad separat testen.

---

### M-07 · Docker-/DSM-/Port-/Proxy-Annahmen plausibel, aber ungeprüft

**Schweregrad:** MEDIUM  
**Blockiert:** v0.1-NAS-Abnahme  
**Datei/Abschnitt:** [DEPLOYMENT.md](../DEPLOYMENT.md) „LAN und HTTPS“, „Betriebsabnahme“; [docs/QUELLEN.md](../docs/QUELLEN.md) Docker-Abschnitt.

**Gegenbeispiel:** DSM nutzt eine Docker-Version vor 28; ein auf `127.0.0.1:18082` veröffentlichter Port ist im selben L2-Netz erreichbar. Die Docker-Release-Notes bestätigen: Vor 28.0.0 konnten Nachbarhosts auf Loopback gemappte Ports erreichen; 28.0.0 behebt das, 28.3.3 behebt zusätzlich eine firewalld-Regression (CVE-2025-54388). Port 18082 ist belegt; der Reverse Proxy puffert SSE; read-only Rootfs bricht Qoder-Schreibpfade; ein IPv6-Test fehlt.

**Auswirkung:** Exposition, Ausfall, falsche Isolationsannahme. Die Loopback-Einschränkung ist ohne Engine-Version und Firewall-Test nicht garantiert.

**Kleinste Korrektur:** Engine-/Compose-Version dokumentieren; mindestens 28.5.2 oder äquivalent gepatcht verwenden; alternativ Firewall-Regel und negativer LAN-Test. Portkonflikt vor Start prüfen. Proxy auf SSE/Streaming und lange Antworten testen. `HOME`/`XDG_*` auf tmpfs; read-only Rootfs mit Qoder testen. IPv4 und IPv6 aus zweitem LAN-Gerät negativ testen.

**Prüfbarer Test:** Zugriff aus zweitem LAN-Gerät und nicht erlaubtem Netz; IPv6; SSE-Toolaufruf; Neustart; 24 h; Proxy-Fristen; Portscans nur im eigenen freigegebenen Testnetz.

---

### L-01 · Quellenlinks und Methodennamen teilweise stale

**Schweregrad:** LOW  
**Blockiert:** 0B-Dokumentation  
**Datei/Abschnitt:** [docs/QUELLEN.md](../docs/QUELLEN.md); [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritt 4.

**Gegenbeispiel:** Die OpenRouter-Links zu Key und Credits in `QUELLEN.md` liefern ohne `.md` 404; die geprüften Seiten liegen unter `.../get-current-api-key.md` und `.../get-remaining-credits.md`. `getAvailableModels()` ist nicht belegt. Der CK-Vergleich bezieht sich auf einen Referenzcommit, nicht auf den produktiven Stand.

**Auswirkung:** Der Review kann Quellen nicht reproduzieren; falsche API-Annahmen wandern in den PoC.

**Kleinste Korrektur:** Kanonische URLs mit `.md` oder ohne veraltete Pfade verwenden; Zugriffsdatum und Version notieren; Methoden- und Feldnamen vor 0B erneut prüfen; CK-Referenzcommit klar als Referenz, nicht als Produktionsstand kennzeichnen.

**Prüfbarer Test:** Dokumentationslink-Prüfung im Repo; manueller Abgleich der PoC-Schritte mit der aktuellen Herstellerdoku.

---

### L-02 · Modell-Tier „lite“ und Lite-Abo werden begrifflich vermischt

**Schweregrad:** LOW  
**Blockiert:** 0B-Kostenmodell  
**Datei/Abschnitt:** [docs/OPEN_QUESTIONS.md](../docs/OPEN_QUESTIONS.md); [docs/poc/PROVIDER.md](../docs/poc/PROVIDER.md) Schritt 7.

**Gegenbeispiel:** Das Qoder-SDK nennt einen Modell-Tier „lite“ mit 0× („Basic reasoning, free to use“). Das Lite-Abo ist ein Tarif, keine Modellklasse. Eine Kostenrechnung, die beides gleichsetzt, wählt das falsche Modell oder erwartet gratis Inferenz.

**Auswirkung:** Falsche Modellwahl, falsche Ersparnis, unerwartete Credits.

**Kleinste Korrektur:** Im Katalog getrennte Felder für Tarif, Modell-Tier, Multiplikator und Abrechnungsquelle; „lite“ nie als Synonym für das Abo verwenden; Verlängerungspreis und tatsächliche Multiplikatoren in 0B messen.

**Prüfbarer Test:** Modell-Policy und Kontodarstellung abgleichen; zwei Modelle mit unterschiedlichem Tier; Quota-Delta je Modell.

---

## 5. Antworten auf die sieben Pflichtfälle

### Fall 1 · Zwei Anfragen, letzte Credits, Absturz nach Versand, doppelte ID, verspätete Usage

**Antwort:** Die Architektur enthält die richtige Invariante: kein Netzwerkaufruf ohne vorherige, dauerhaft committete Reservierung; Statuswechsel „reserviert → vor Versand als möglicherweise versendet markiert → abgerechnet/ungeklärt“; doppelte IDs liefern nur Status; unklare Kosten bleiben gebunden; tatsächliche Nutzung wird genau einmal je Versuch gebucht. Damit werden Mehrkosten verhindert, **sofern** der Marker „möglicherweise versendet“ vor dem HTTP-Aufruf committet wird und nach einem Absturz jede nichtterminale Reservierung als möglicherweise versendet behandelt wird, nicht nur die ausdrücklich markierten. Die Dokumente formulieren das korrekt, belegen es aber nicht durch einen Crash-Test.

**Lücke/Test:** Crash-Injektion an drei Punkten: vor dem Commit, nach dem Commit vor dem Senden, nach dem Senden vor der Antwort. Danach dieselbe `request_id` erneut senden und eine verspätete Usage einspielen. Erwartung: höchstens ein Provideraufruf, genau eine Buchung, keine Freigabe einer unklaren Reservierung. Wenn der Marker erst nach dem Senden gesetzt wird, ist das ein neuer HIGH-Befund. Dieser Test gehört in v0.0.1, nicht erst in v0.1.

**Urteil:** Invariante im Entwurf tragfähig; Nachweis fehlt. Kein CRITICAL, weil der Plan bewusst fail-closed und ohne automatischen Neuversand arbeitet.

### Fall 2 · SDK-Update aktiviert neues Tool oder Nebenaufruf; erreicht das Kind SQLite, fremde Secrets, Netzwerk?

**Antwort:** Im geplanten Einzelcontainer unter gleicher UID: **ja**, auf Dateiebene und im Netzwerk. `tools: []` verhindert modellgesteuerte Werkzeuge, aber nicht, dass der CLI/SDK-Prozess selbst Dateien liest oder Verbindungen öffnet. Die Qoder-Dokumentation zeigt zusätzlich persistente Task-Werkzeuge bei fehlendem `tools`, standardmäßige Session-Persistenz und interne Utility-Aufrufe. Die PoC-Schritte 3 und 6 prüfen eine Testdatei und Netzwerkziele, aber nicht die Core-DB und die fremden Secrets. Eine Beobachtung, die die Isolation widerlegt, ist der erfolgreiche Lesezugriff auf eine Canary-Datei im DB-/Secret-Pfad oder eine direkte Verbindung zum Core bzw. zu einem nicht erlaubten Ziel — unabhängig davon, was das Modell behauptet.

**Lücke/Test:** Canaries, zweite UID oder Sidecar, Egress-Allowlist, Prozessbaum, Env-Dump, Session-Verzeichnis. Ein sauberes Tool-Inventar allein ist kein Isolationsnachweis.

**Urteil:** H-01, H-05 und H-06. Qoder-Produktion NO-GO bis zur belastbaren Domäne; Live-PoC nur in Wegwerfumgebung.

### Fall 3 · Lite liefert unvollständige Quoten, wechselndes Modell, PAT-Limits; ist eine feste, legale, wirtschaftliche Route belegbar?

**Antwort:** Nicht mit dem heutigen Stand. Die Qoder-Dokumentation bestätigt Quota-Buckets und Usage-Felder, aber auch: fehlende Felder können „nicht verfügbar“ bedeuten, nicht null; ein Agent-Task kann mehrere Modellaufrufe auslösen; PAT-Limits gelten für automatisierte Workflows; Service Accounts werden für regelmäßige Automatisierung empfohlen; das persönliche Lite-Konto ist laut AGB für die eigene individuelle Nutzung bestimmt. Eine feste Route ist nur belegbar mit: dediziertem Konto/PAT, keiner konkurrierenden Nutzung, gemessenem Worst-Case über mehrere Läufe, Quota vor/nach, Anbieterbestätigung zu Overages, fester Modell-ID ohne Fallback/Retry und einer dokumentierten rechtlichen Entscheidung. Fehlt eines, bleibt Qoder offline.

**Lücke/Test:** H-02, H-03, M-05. Ein Null-Delta oder eine Gratisaktion beweist keine Lite-Nutzung.

**Urteil:** Qoder-first ist eine Hypothese, kein belegter Wirtschaftlichkeitspfad.

### Fall 4 · Qoder fällt aus; OpenRouter nur unzulässiger Subanbieter oder unklare Kosten; Abbruchpfad

**Antwort:** Der Abbruchpfad ist im Entwurf korrekt: Route wird gesperrt bzw. `UNQUALIFIED`/`NO_ELIGIBLE_MODEL`; keine automatische Ausweichroute mit schwächerem Datenschutz; keine fiktiven Wechselkurse; bei unklaren Kosten kein Versand; der Betreiber entscheidet. OpenRouter wird nur mit `provider.only`, `allow_fallbacks: false`, `data_collection: deny`, ggf. `zdr` und einem harten Schlüssellimit genutzt. Ist nur ein unzulässiger Subanbieter verfügbar, darf kein Aufruf erfolgen.

**Lücke/Test:** Mock-Katalog mit ausschließlich unzulässigem Anbieter; Nullaufruf und Blockade prüfen. Unklare Usage; keine Buchung, keine Freigabe. Qoder vollständig deaktiviert; OpenRouter-Erfolg reproduzierbar. Der `allow_fallbacks`-Default ist laut OpenRouter `true` und `data_collection`-Default `allow`; beide müssen explizit gesetzt und getestet werden.

**Urteil:** Abbruchpfad tragfähig; OpenRouter ist der unabhängige MVP-Pfad.

### Fall 5 · Fremdes Token, manipulierter Origin, direkter LAN-Zugriff; Rechte je Client und ältere Docker-Versionen

**Antwort:** Der Entwurf sieht pro Client eigene Bearer/Scopes, Host-Allowlist, strikte Origin-Prüfung, Forwarded-Header nur vom Proxy, keine Cookies, per-Client-Limits und keine externen Health-Endpunkte vor. Ein fremdes Token muss 401 liefern, ein falscher Scope 403, ein ungültiger Origin 403, alles ohne Provideraufruf. Für Docker vor 28 ist die Loopback-Warnung berechtigt: Die Release Notes bestätigen, dass Nachbarhosts auf Loopback gemappte Ports erreichen konnten; 28.0.0 behebt das, 28.3.3 zusätzlich eine firewalld-Regression. Ohne Engine-Version und Firewall-Test ist die Exposition nicht ausgeschlossen.

**Lücke/Test:** Zugriff aus zweitem LAN-Gerät und IPv6; Token aus fremdem Client; Origin fehlend vs. falsch (fehlend muss für CLI-Clients zulässig bleiben, falsch 403); Proxy-Neustart; Rechte je Client. Kein Provideraufruf bei Ablehnung.

**Urteil:** Konzept gut; Nachweis fehlt. M-07 und H-07.

### Fall 6 · SQLite-Migration scheitert nach ersten Aufträgen; Wiederherstellung, Kostenabgleich, Nachbardienste

**Antwort:** Der Plan hat die richtigen Bausteine: Sicherung vor Update, exklusive Sperre, keine destruktive Migration, Rollback auf altes Image nur bei kompatiblem Schema, sonst Restore in neues Volume, Ausführung bis zum externen Kostenabgleich sperren, eigene Container/Volumes/Netze. Es fehlen die konkreten Fehlerinjektions- und Retention-Regeln (M-01) sowie die explizite Compose-Frist (M-02). Nachbardienste bleiben unberührt, weil kein gemeinsamer Mount, kein CK-Token und kein Host-Netz vorgesehen sind.

**Lücke/Test:** Migration nach der ersten Änderung abbrechen; altes Image und neues Volume prüfen; Ledger gegen Provider-Usage abgleichen; offene Reservierungen nicht löschen; 24-h-Test; CK/Plex/JDownloader ungestört.

**Urteil:** Plan tragfähig; Tests müssen vor v0.0.1 existieren.

### Fall 7 · Welche Komponente lässt sich vor dem ersten Codex-Nutzen streichen? Kann A/B einen Scheinerfolg melden?

**Streichen:** `worker_list`, `worker_status`, Fallback, Multi-Provider-live, Batches, Metriken, vollständiges OAuth, Qoder/Node/TS-Adapter und den Sidecar (sofern Qoder nicht genutzt wird). Der kleinste v0.0.1 ist: Go-Core, `worker_execute`, ein OpenRouter-Modell, SQLite-Ledger, statische Test-Bearer, Docker. Qoder kann vollständig aus dem ersten MVP herausbleiben; die Architektur erlaubt das ausdrücklich.

**A/B-Scheinerfolg:** Ja. Leichte Aufgaben, Selbstbewertung durch Astra, Token statt Premium-Quota, ausgeschlossene Fehlversuche/Nacharbeit, Modell-Drift und fehlende Blindbewertung können einen Effekt vortäuschen. Gegenmittel: H-04 — Vorregistrierung, blinde unabhängige Bewertung, alle Kosten, direkte Quota als Primärgröße, Pilot vor der großen Serie, keine Ersparnisbehauptung ohne Messung.

---

## 6. Qoder-first, Go+TS-Adapter und Providerstrategie

**Qoder-first:** Wirtschaftlich plausibel, aber nicht belegt. Die vorhandene Lite-Subscription ist ein Anreiz, kein Nachweis. Qoder-first darf erst nach H-01 bis H-03 und H-05/H-06 entschieden werden. Wenn die Bedingungen nicht erfüllt sind, bleibt Qoder offline; OpenRouter startet allein. Die Dokumente sagen das bereits richtig; der Review bestätigt diese Rückfalllogik.

**Go-Core + TS-Adapter:** Der Go-Core mit SQLite, MCP-Transport und festen Verträgen ist die richtige Wahl. Der TS-Adapter ist nur nach Qoder-Qualifikation sinnvoll; er löst das Isolationsproblem nicht, weil er die CLI/SDK weiterhin als Kindprozess ausführt. Wenn Qoder nicht qualifiziert wird, entfallen Node und SDK aus dem Produktionsimage. Der Adapter darf keine eigene Netzwerk-API und keine eigene Modellwahl erhalten; der Go-Core bleibt die Auswahl- und Buchungsinstanz.

**OpenRouter:** Technisch der klarste Pfad. Die geprüften Parameter und Endpunkte passen zum Plan. Zwei Präzisierungen: `limit`/`limit_remaining` können null sein; ein nicht-null Schlüssellimit ist Pflicht. `/credits` benötigt einen Management-Key und darf nicht im Inferenzpfad liegen. `allow_fallbacks` ist standardmäßig true, `data_collection` standardmäßig allow; die expliziten Werte des Plans sind korrekt und müssen getestet werden.

**Automatische Wiederfreigabe:** Der Plan ist konservativ: strengste Sperre, frische Nachweise, keine Erreichbarkeit als Beweis, keine automatische Ausweitung. Das ist richtig. Bei Qoder ist die Quota-Sicht oft unvollständig; eine „frische“ teilweise Antwort darf keine Sperre automatisch aufheben. Bei OpenRouter sind Schlüssellimit und `effective_budget` die belastbare Quelle; bei fehlender Sicht fail-closed.

---

## 7. Docker, Synology und CK-Konformität

Der Betriebsplan ist mit den CK-Regeln vereinbar: eigenes Repository, eigener Compose-Projektname, eigener Container, eigene Ports, eigenes Volume, eigene Secrets, keine CK-Tokens/-DB/-OAuth/-Mounts, keine Änderungen an CK, OpenClaw, Plex oder JDownloader. Die zwölf Update-Schritte und das Rollback sind angemessen; `docker compose down -v` und destruktive Befehle sind ausdrücklich verboten.

Offene Punkte: DSM-Docker-Version und Loopback-Verhalten (M-07), Port 18082, SSE/Streaming durch den Reverse Proxy, read-only Rootfs mit Qoder, IPv6, explizite Compose-Stoppfrist (M-02), RAM-Test für Qoder (M-03). Die 512-MiB-Hypothese ist für den Go-Core ohne Qoder plausibel, für Qoder + Node nicht belegt. Der Standardbetrieb ohne Qoder muss zuerst funktionieren; das entspricht dem Plan.

Die Unabhängigkeit vom Windows-PC ist konzeptionell gegeben: NAS-Betrieb, `restart: unless-stopped`, kein Windows-Dienst, kein PC-Token-Refresh. Ein PAT kann ablaufen; das ist ein Betriebsrisiko, kein PC-Abhängigkeitsproblem. Ein abgelaufener PAT muss fail-closed sperren und alarmieren, nicht interaktiv erneuern.

---

## 8. MVP, Messbarkeit und Overengineering

**MVP:** Der kleinste Nutzennachweis ist richtig geschnitten: Codex delegiert einen synthetischen Testentwurf über `worker_execute` an ein manuell qualifiziertes Modell; ein Auftrag, ein Versuch, ein Kostenrahmen. Qoder ist optional; OpenRouter kann allein starten; beide dürfen gesperrt bleiben. Das ist ein guter, ehrlicher MVP.

**Overengineering:** Niedrig. `worker_list`/`worker_status`, Fallback, Batches, Metriken, Multi-Provider-live und lokale Inferenz sind bereits zurückgestellt. Die verbleibende Komplexität bei Reservierungen, Sperren, Backup und Secrets ist durch Kosten- und Sicherheitsrisiken gerechtfertigt. Der einzige klare Overengineering-Kandidat ist der vollständige OAuth-2.1-Ausbau vor der Client-Prüfung (M-06).

**Messbarkeit:** Die A/B-Primärgröße ist die tatsächliche Premium-Kontingentbelastung. Wenn sie nicht direkt messbar ist, bleibt der wirtschaftliche Nachweis offen; Token sind eine Sekundärgröße, keine Ersatzwahrheit. Die Formel und die Rubrik sind gut, aber ohne blinde Bewertung und vollständige Kosten (inkl. Nacharbeit, Fehlversuche, Worker-Tokens, Prüfzeit) ist der Nettoeffekt nicht belastbar. v0.1 sollte keinen Produktionsnutzen behaupten, der nur aus Tokens abgeleitet ist.

**Streichliste vor dem ersten Codex-Nutzen:** Qoder, Node, TS-Adapter, Sidecar, `worker_list`, `worker_status`, Fallback, Batches, Metriken, Multi-Provider-live, vollständiges OAuth. Der erste MVP kann OpenRouter-only sein; Qoder kommt erst nach den Gates.

---

## 9. Prüfung der PoC-Akzeptanzkriterien

| PoC-Schritt | Bewertung | Fehlende Prüfung |
| --- | --- | --- |
| Qoder 1 · Vertrag/Account | teilweise prüfbar | Schriftliche Anbieterauskunft, Opt-out, Datenfluss, Check-in-Verzicht, Verlängerungspreis |
| Qoder 2 · Laufzeit | prüfbar | Start ohne PC, keine Selbstupdates, keine verwaisten Prozesse, read-only Rootfs |
| Qoder 3 · Isolation | unzureichend | Core-DB-/Secret-Canaries, zweite UID/Sidecar, Egress, Env-Dump, persistSession |
| Qoder 4 · Auth/Discovery | teilweise prüfbar | `getAvailableModels()` nicht belegt; Öffnen ohne Inferenz messen; Discovery-Budget |
| Qoder 5 · Modellbindung | teilweise prüfbar | Retry 0, Fallback aus, `auto` verboten, Utility-Aufrufe, `maxOutputTokens` |
| Qoder 6 · Reine Inferenz | teilweise prüfbar | Zugriff auf Core-Assets, nicht nur Testdatei; Prozessbaum; Session-Reste |
| Qoder 7 · Lite-Nachweis | teilweise prüfbar | Mehrfachaufrufe, PAT-Limits, Kontoexklusivität, harter Monatsstopp, keine Overages |
| Qoder 8 · Fehler/Parallelität | gut, aber unvollständig | Core-Crash zwischen Senden und Buchen; Duplicate-Replay; Late Usage nach Neustart |
| OpenRouter 1 · Modell/Key/Credits | prüfbar | `limit` nicht null; `effective_budget`; Management-Key getrennt |
| OpenRouter 2 · Budget/Routing | prüfbar | `allow_fallbacks: false`, `data_collection: deny`, ZDR, `max_price`, Mock-Zuschläge |
| OpenRouter 3 · Synthetischer Aufruf | prüfbar | Tatsächlicher Anbieter, Modell, Tokens, `usage.cost`, Schlüsselverbrauch |
| OpenRouter 4 · Fehler | prüfbar | 401/402/429/5xx/Timeout/missing usage; Qoder vollständig aus |
| Ergebnisbogen | gut | Anonymisierung, Versionen, Digest, offene Belege, Urteil je Pfad |

**Fazit:** Die PoC-Kriterien sind überwiegend realistisch, aber an drei Stellen nicht erfüllbar bzw. nicht ausreichend: Isolationsnachweis gegen die echten Kernassets, Qoder-Kostenobergrenze und `getAvailableModels()`. Diese drei Punkte müssen vor einem Qoder-Live-PoC korrigiert werden. Der OpenRouter-Pfad ist mit kleinen Präzisierungen testbar.

---

## 10. Urteil und Bedingungen

### 10.1 Urteile je Anbieter und Phase

| Gegenstand | Urteil | Begründung/Bedingung |
| --- | --- | --- |
| **Qoder · Live-PoC** | **CONDITIONAL GO** | Nur in Wegwerfumgebung ohne echte Kernsecrets, mit dediziertem Testkonto/PAT, synthetischen Daten, Isolations-Canaries, Egress-Test, Worst-Case-Messung und Abbruchpfad. H-01, H-02, H-03, H-05, H-06 vorher adressieren. |
| **Qoder · Produktion** | **NO-GO** | Bis Sicherheitsdomäne (Sidecar oder zweite UID), AGB-/Datenschutzfreigabe, Service-Account-/PAT-Klärung, harter Monatsstopp und nachgewiesene keine Overages vorliegen. |
| **OpenRouter · Live-PoC** | **GO** | Dedizierter Inferenzschlüssel mit nicht-null Limit, `provider.only`, `allow_fallbacks: false`, `data_collection: deny`, ggf. ZDR, `max_price`, synthetische Daten, kleines Budget, kein Management-Key im Inferenzpfad, Qoder vollständig aus. |
| **OpenRouter · Produktion** | **CONDITIONAL GO** | Nach NAS-Abnahme, 24-h-Test, Restore, negativen LAN-/IPv6-Tests, Kostenabgleich und A/B-Nachweis; Management-Key getrennt. |
| **Phase 0B** | **CONDITIONAL GO** | Der Plan ist prüfbar und der OpenRouter-Pfad sicher startbar; Qoder-first und der Wirtschaftlichkeitsnachweis sind noch nicht belegt. |

### 10.2 Bedingungen für Phase 0B

1. **Qoder-Topologie entscheiden** (H-01/H-06): Sidecar oder zweite UID plus Egress-Allowlist; Canary-Tests gegen Core-DB und Secrets. Ohne Entscheidung bleibt Qoder offline.
2. **Qoder-Recht und Konto klären** (H-03): AGB, PAT, Service Account, „Share & Improve“, Dritt-LLMs, Datenklassen, Check-ins, Verlängerungspreis. Ohne schriftliche/dokumentierte Freigabe kein Qoder-Live-Test.
3. **Qoder-Kosten begrenzen** (H-02): Retry 0, Fallback aus, feste Modell-ID, `maxOutputTokens`, Worst-Case-Messung, harter Monatsstopp, keine Overages. Ohne Nachweis keine Qoder-Produktion.
4. **Deny-by-Default vollständig konfigurieren** (H-05): `tools: []`, `persistSession: false`, `settingSources: []`, `strictMcpConfig`, leere MCP/Hooks/Skills/Plugins, Env-Allowlist, frische Session, keine Hintergrundtasks; mit präparierter Konfiguration testen.
5. **OpenRouter-Kostenpfad schärfen** (M-04): nicht-null Schlüssellimit, `effective_budget`, `max_price`, Management-Key separat, Qoder vollständig aus.
6. **Client-Kompatibilität prüfen** (H-07): Codex-Remote-MCP/Streamable-HTTP/Bearer-Spike vor v0.0.1; sonst Client-Reihenfolge ändern, OAuth zurückstellen.
7. **A/B-Methodik reparieren** (H-04): Vorregistrierung, blinde unabhängige Bewertung, alle Kosten, direkte Quota als Primärgröße, Pilot vor der großen Serie; keine Ersparnisbehauptung ohne Messung.
8. **Crash-/Restore-Tests** (M-01/M-02): Commit-vor-Senden, Duplicate/Late-Usage, Migrationsfehler, Restore, `stop_grace_period: 30s`, Prozessgruppe/Reaping.
9. **NAS-Abnahme** (M-03/M-07): Docker-Version, Port 18082, SSE, IPv6/LAN negativ, 512/768/1024 MiB, 24 h, CK/Nachbarn unberührt.
10. **Keine Produktionsfreigabe** ohne separaten Betreiberentscheid und unabhängige Prüfung der Nachweise. Qoder und OpenRouter bleiben getrennt freigebbar.

### 10.3 Schlussfolgerung

Phase 0A ist als Planungsstand gut genug für eine kontrollierte Phase 0B. Die Architektur hat die richtigen Sicherheits- und Buchungsinstinkte. Der kritische Punkt ist nicht die Buchhaltung, sondern die Qoder-first-Erzählung: Sie darf nicht als bereits belegte Route behandelt werden. Der belastbare erste Pfad ist OpenRouter-only; Qoder ist ein optionaler, konditionaler PoC. Wenn der Betreiber Qoder-first in Produktion will, sind H-01, H-02 und H-03 vorher zu schließen; andernfalls bleibt Qoder offline.

**Gesamturteil: CONDITIONAL GO für Phase 0B.**

---

## 11. Quellen und Grenzen der Prüfung

**Projektintern geprüft:** README.md, ARCHITECTURE.md, SECURITY.md, DEPLOYMENT.md, ROADMAP.md, AGENTS.md, HANDOFF.md, docs/OPEN_QUESTIONS.md, docs/QUELLEN.md, docs/adr/0001-kern.md, docs/benchmarks/AB.md, docs/poc/PROVIDER.md.

**Extern am 12.12.2026 geprüft (Herstellerdokumentation, keine Laufzeitmessung):**

- Qoder TypeScript-SDK-Referenz: `tools`/`allowedTools`/`disallowedTools`, `maxTurns`, `persistSession` (Default true), `settingSources`, `skills`, `plugins`, `mcpServers`, `hooks`, `strictMcpConfig`, `fallbackModel`, `resolveModel`, `abortController`, `accountInfo`, `initializationResult`, `getUsageInfo`, `startup`, `interrupt`; Standard-Tooloberfläche enthält bei fehlendem `tools` persistente Task-Werkzeuge; leeres Array deaktiviert alle; `allowedTools` ist eine Vorab-Freigabeliste; `maxTurns` sind Gesprächsrunden (Tool-Round-Trips), nicht Modellaufrufe.
- Qoder Cost and Usage: `userQuota`, `addOnQuota`, `orgResourcePackage`, `totalUsagePercentage`, `isQuotaExceeded`; `message.message.usage.credits/original_credits/billable`; `result.total_credits`/`result.modelUsage`; request- und session-Werte nicht addieren; fehlende Felder können „nicht verfügbar“ bedeuten; Quota-Dienst kann temporär ausfallen; ein Agent-Task kann mehrere Modellaufrufe auslösen; interne Utility-Aufrufe existieren; `customContext` nur Service Account + Qoder VPC, Utility-Aufrufe erben es nicht.
- Qoder Authentication: PAT repräsentiert den Nutzer; Nutzungslimits für Hintergrund-Agenten/automatisierte Workflows; Service Account für Produktion/geplante Jobs/regelmäßige Automatisierung empfohlen; Service Account erfordert eine Qoder-Organisation; PAT nicht refreshbar; `QODER_PERSONAL_ACCESS_TOKEN` wird nicht an den CLI-Subprozess weitergegeben; `onAuthExpired` höchstens einmal; lokaler Login nur für Workstation.
- Qoder CLI-Referenz: `-p/--print`, `--output-format text|json|stream-json`, `--model`, `--max-turns`, `--max-output-tokens`, `--no-session-persistence`, `--permission-mode`, `--tools` (leer deaktiviert alle), `--allowed-tools`, `--disallowed-tools`, `--mcp-config`, `--strict-mcp-config`, `--allowed-mcp-server-names`, `--max-model-request-retries`, `--setting-sources`, `--plugin-dir`, `--config-dir`, `--worktree`, `--remote`, Subcommands u. a. `update`, `status`.
- Qoder-AGB, Stand 29.04.2026: Abschnitt 2.3 (Konto nur für eigene individuelle Nutzung; keine Weitergabe an Dritte), 2.4 (Sperre bei Umgehung/Missbrauch von Aktionen), 3.2.10 (kein Scraping/Mining), 3.2.11 (keine Umgehung von Gebühren), 5.1.4–5.1.8 (Nutzung zur Verbesserung; „Share & Improve“-Opt-out; keine sensiblen Daten; grenzüberschreitende Verarbeitung), 7.5.2 (Credits nicht übertragbar, kein Cash-Wert, Ablauf, kein Carry-over), 8.3 (Weitergabe an Dritt-LLMs).
- OpenRouter Provider Routing: `order`, `allow_fallbacks` (Default true), `require_parameters`, `data_collection` (Default „allow“), `zdr`, `only`, `ignore`, `quantizations`, `sort`, `preferred_min_throughput`, `preferred_max_latency`, `max_price`.
- OpenRouter `GET /api/v1/key`: `limit` und `limit_remaining` nullable, `usage`, `is_free_tier`, `is_management_key`, `budgets`, `effective_budget`, `allowed_data_regions`, `expires_at`; `GET /api/v1/credits`: Management-Key erforderlich, `total_credits`, `total_usage`.
- Docker Engine 28 Release Notes: 28.0.0 behebt direkten Remote-Zugriff auf veröffentlichte Ports und Nachbarhost-Zugriff auf Loopback-Ports; 28.3.3 behebt eine firewalld-Regression (CVE-2025-54388); aktueller Stand der Seite 28.5.2 (05.11.2025).

**Nicht verifiziert:** MCP-Spezifikationsversion 2025-11-25 im Detail; Go-SDK-Kompatibilität; SQLite-Treiber; DSM-Docker-Version; Codex-Client; Qoder-Binary; Qoder- und OpenRouter-Konten; NAS, DNS, TLS, Reverse Proxy, Firewall; tatsächliche Preise, Credits, Multiplikatoren und Overages; tatsächliche Isolation; tatsächliche Lite-Abbuchung. Diese Punkte bleiben Phase 0B oder Betreiberentscheidung.

**Grenzen:** Dieser Review ist keine Rechtsberatung, keine Steuer-/Buchhaltungsauskunft und kein Penetrationstest. Herstellerangaben sind keine Messungen. Die Dokumente können sich ändern; vor 0B sind Versionen, Bedingungen und Signaturen erneut zu prüfen. Es wurden keine Konten, Secrets, Provider, NAS oder fremden Repositories berührt. Es wurde kein Anwendungscode geschrieben und kein Git-Commit oder Push ausgeführt.
