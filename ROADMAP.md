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
| v0.0.6 | Dynamisches Routing, feste Profile, Kontingente und dynamische Modellauswahl — **produktiv gesetzt und MVP-abgenommen (16.12.2026)** | Deployed `919caec` (NAS-Image `sha256:4327f31e…`, Container `c865f71a…`): freie Provider-Reihenfolge (Qwen/GLM lokal 10, OpenRouter 20; Qoder aus), Laufzeitsteuerung im Code erhalten, Admin-API deaktiviert. OpenRouter ist live mit festem Pin (`deepseek/deepseek-v4.1-flash-1214`/DeepInfra) qualifiziert; Qoder-Aktivierung, Codex-Abnahme, reale A/B-Creditmessung und 24-h-Beobachtung bleiben offen. Kein Datenrennen/keine Doppelbuchung nach Abbruch und Neustart. [Phase-1-Bericht](docs/reviews/V0_0_6_PHASE1_REPORT.md) · [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) |
| v0.0.6 · Provider-Vertrag — **Phase 1 im Arbeitszweig** | Generischer Vertrag für tatsächlich bestätigte Provider-Fähigkeiten | Einheitlich beschreiben, welche Abschlussgründe sicher unterscheidbar sind, welche Ausgabe- und Kontextgrenzen gelten, welche Reasoning-Parameter und Usage-Felder unterstützt werden und wie Transportabbrüche gemeldet werden. Unbekannte Fähigkeiten explizit ausweisen, Anbieter mit denselben Vertragsfällen prüfen. Basalts mehrdeutiges `stop` wird seit Phase 1 als Abschneiden klassifiziert; 32K und 64K erst nach Nachweis für Kontext, Laufzeit, Antwortgröße, Budget und Transport je Route zulassen. |
| v0.1 | Vollständige Produktionsqualifikation und Dogfooding | Unabhängiges Review ohne offene Blocker, ausschließlich die aktiven Master-Clients Codex und ChatGPT geprüft (keine Client-Integration für DeepSeek Harness, Qoder, Antigravity und OpenClaw), [NAS-Abnahme](DEPLOYMENT.md) samt Restore und 24-h-Test bestanden. Separater Betreiberentscheid für den technischen Betrieb. |
| v0.1 · Netz | LAN- und WAN-Erreichbarkeit wie beim bestehenden CK MCP | Verbindliche Anforderung, keine optionale Erweiterung. [Netzabnahme](DEPLOYMENT.md) vollständig bestanden: Zugriff aus LAN und externem Netz über Port 443, gültiges HTTPS-Zertifikat, korrekte Authentifizierung, Ablehnung fehlender oder ungültiger Zugangsdaten, keine direkte externe Erreichbarkeit interner Ports, funktionierende NAT-Loopback-Lösung, Zugriff bei ausgeschaltetem Windows-PC, unveränderte Funktion des bestehenden CK MCP, unveränderte Budget- und Sicherheitsgrenzen. |
| v0.1 · Nutzen | [A/B](docs/benchmarks/AB.md) | Keine relevante Verschlechterung der Ergebnisqualität und mindestens 20 % belegte tatsächliche Codex-Credit-Einsparung, Ziel 35 %, ambitioniertes Ziel 50 %; möglichst kein zusätzlicher manueller Aufwand; keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen. Ohne Nachweis keine wirtschaftliche Abnahme oder Ausweitung des Regelbetriebs. |

## Aktiver Versionsplan ab v0.0.6

**Stand 16.12.2026:** Das MVP v0.0.6 ist produktiv und veröffentlicht. Vorrang haben jetzt Betrieb, Codex-Erprobung und die tatsächliche Credit-Einsparung. Die folgenden Zwischenversionen sind ein bedarfsabhängiger Plan, keine Liefertermine oder Freigabe zur sofortigen Umsetzung. Die historischen Arbeitspakete und Nachweise weiter unten bleiben erhalten; bei abweichenden älteren Aussagen gilt der aktuelle Stand hier.

| Version | Schwerpunkt | Geplanter Umfang und Abnahme |
| --- | --- | --- |
| v0.0.6 | Produktives MVP und Betrieb | Qwen/Basalt, GLM/Project Maya, automatischer Modellwechsel, OpenRouter/DeepInfra mit festem DeepSeek-1214-Pin, Cloud-Sperre und Kostenabrechnung produktiv geprüft. Offen: 24-h-Beobachtung, Codex-Live-Abnahme sobald Credits verfügbar, erste praktische Credit-Messung. Lokale Antworten sind formal `OUTPUT_UNCONFIRMED` und als Entwürfe zu prüfen. |
| v0.0.7 | Bedienbarkeit | OpenRouter-Preset `@preset/worker-cloud` und sicherer Modellwechsel über CK MCP; bestehende Modell-, Capability-, Kosten- und Datenschutzprüfungen erhalten. Sichere Freischaltung der vorhandenen Verwaltungs-API für ChatGPT: Provider-Reihenfolge (lokal-first/cloud-first), einzelne oder alle Routen aktivieren/deaktivieren, Verbrauch und Historie. Precheck für ChatGPT und Codex. Keine administrativen Schreibrechte für Codex; reale OAuth-Grant-Trennung und typisierte NAS-Konfiguration vor Freischaltung nachweisen. |
| v0.0.8 | Qualität und Effizienz | Lokale Abschlusssemantik (`OUTPUT_UNCONFIRMED`) nur anhand nachgewiesener Provider-Fähigkeiten verbessern; größere Output-Budgets und längere Client-Timeouts bedarfsgerecht qualifizieren; 32K/64K-Aufträge nur bei nachgewiesener Eignung von Route und Client prüfen. Delegationsaufwand anhand realer Nutzung reduzieren. |
| v0.0.9 | Optionale Provider und Hardware | Qoder nur bei nachgewiesenem Nutzen und nach Behebung von W-P2-8 sowie Kontingent-, Egress-, Hardware- und Live-Qualifikation aktivieren. Zusätzliche lokale OpenAI-kompatible Endpunkte (Mac Studio M5 Ultra und DGX Spark) erst bei Verfügbarkeit und Bedarf integrieren; vorhandene Adapter nutzen. |
| v0.1.0 | Produktions- und wirtschaftliche Abnahme | Bestehende v0.1-Abnahmekriterien für Betrieb, Netz, Restore, Sicherheit und Dogfooding erfüllen. Tatsächliche Codex-Credit-Einsparung mittels vergleichbarer A/B-Aufgaben belegen: mindestens 20 %, Ziel 35 %, ambitioniertes Ziel 50 %, ohne relevante Qualitätsverschlechterung. Delegationsquote ≥ 80 % und fachlich akzeptable Ergebnisse ≥ 90 % als angestrebte Messwerte; keine unautorisierten Cloud-Aufrufe oder Doppelbuchungen. |

### Prioritäten und Feature-Freeze

- Jetzt ausschließlich v0.0.6 produktiv nutzen, 24-h-Beobachtung und Codex-Live-Abnahme abschließen sowie erste wirtschaftliche Messungen durchführen. Persönliche Delegationsanweisungen zunächst nur in Codex anpassen; keine zusätzlichen AGENTS-Regeln oder Skills.
- Befristete CK-Sicherheitsrisikoakzeptanz rechtzeitig überprüfen; Worker-Client-Tokens vor dem 12.01.2027 rotieren. Zwingende Sicherheits- und Betriebswartung bleibt zulässig.
- Keine neue Funktionsversion beginnen, bevor praktische Erfahrungen und erste belastbare Messungen den nächsten Entwicklungsaufwand rechtfertigen. Preset und administrative Steuerung haben unter den optionalen Erweiterungen Vorrang.
- Qoder bleibt deaktiviert und nachrangig; zusätzliche Hardware erst bei Verfügbarkeit. Keine neuen Master-Clients, keine generischen NAS-Adminrechte, keine weitere Architektur-Neugestaltung.
- Jede Erweiterung separat freigeben, minimal implementieren und gezielt qualifizieren. Keine erneuten umfassenden Reviews ohne konkreten Anlass. Die Wirtschaftlichkeitsmessung beginnt bereits im Betrieb von v0.0.6 und wird nicht auf v0.1.0 verschoben.

## v0.0.6 · Verbindliche Erweiterung: Aktive Nutzung, Cloud, Verwaltung, Gesamtqualifikation

**Befund vom 14.12.2026:** `worker_execute` ist über CK MCP in ChatGPT und Codex
installiert und funktionsfähig, wird im regulären Entwicklungsalltag aber kaum
verwendet. Die bloße Verfügbarkeit eines MCP-Werkzeugs reicht nicht. v0.0.6 ist
deshalb verbindlich um eine aktive Delegationsstrategie erweitert. **Projektziel:**
Worker MCP dient primär der messbaren Reduktion des Codex-Credit-Verbrauchs bei
gleichbleibender Entwicklungsqualität; ChatGPT bleibt ein zusätzlicher
Anwendungsfall. Ausschließlich Codex und ChatGPT sind aktive Master-Clients. Die
verbindlichen Delegationsanweisungen sind bereits in deren persönlichen
Einstellungen hinterlegt; die übrigen Kanäle sind bereinigt. Stand, Grenzen und
Prüfergebnis stehen in [Delegationsstrategie](docs/DELEGATION.md).

| Phase | Lieferumfang | Nachweis für Abschluss |
| --- | --- | --- |
| v0.0.6 · Phase 2 — Cloud-Provider | Qoder und OpenRouter produktiv qualifizieren: verfügbare Modelle, Credits, Kontingente und Kosten je Route; konfigurierbare Provider-Prioritäten; freie Reihenfolge inklusive Cloud-first; Cloud-Aufträge nur bei zulässiger Datenklasse, Betreiberfreigabe und ausreichendem Budget. **In v0.0.6 geliefert:** OpenRouter-Live-Qualifikation und Aktivierung mit festem Modell-Pin (`deepseek/deepseek-v4.1-flash-1214`/DeepInfra) sowie Cloud-Sperre ohne Freigabe. **Nicht in v0.0.6 geliefert:** Qoder-Aktivierung und reale A/B-Credit-Einsparung; beides bleibt separate, ausdrücklich freizugebende Aufträge. | OpenRouter gegen denselben Capability-Vertrag geprüft (Abschlussgründe, Grenzen, Reasoning, Usage, Transportabbrüche); Qoder-Pfad bleibt bis zur separaten Live-Qualifikation aus. Aktivierung je Route über Konfiguration mit ausdrücklicher Betreiberfreigabe. Kein ungefragter Cloud-Fallback: die dynamische Auswahl betrachtet eine Cloud-Route nur, wenn sie freigegeben (`ENABLED=true` und `POOL=true`), Pool-Mitglied und der Auftrag als `cloud_allowed=true` mit expliziter `data_class` gekennzeichnet ist; ungefragt bleibt die Auswahl Cloud-frei, nicht freigegebene Cloud-Routen bleiben gepinnt. **Reihenfolge (deployed `919caec`):** lokale, OpenRouter- und Qoder-Routen bilden eine gemeinsame Kandidatenliste, sortiert nach `PRIORITY` aufsteigend, `COST_RANK` aufsteigend, Qualität absteigend und Name; ohne explizite Priorität gilt lokal 10, OpenRouter 20, Qoder 30, jede explizite Priorität überschreibt sie (Cloud-first ist reine Konfiguration). Eine höhere Cloud-Priorität umgeht `cloud_allowed=false`, fehlende Datenklasse, Budget/Kontingent, Capability-Filter, Blöcke oder `operator_release` nie. Nach erfolgtem oder unklarem Dispatch gibt es keinen zweiten Versuch, keine Ersatzinferenz und kein Umschalten. Qoder bleibt aus. Kostenlimits und Kontingente nachweislich wirksam. |
| v0.0.6 · Phase 3 — Verwaltungs-API | Administration über das bestehende authentifizierte CK-MCP-Plugin: Status und Verfügbarkeit, Provider- und Modellübersicht, Provider aktivieren/deaktivieren, Routing-Prioritäten, Standardbudgets, Timeouts und Reasoning-Profile, Cloud-Kostenlimits und Kontingente, Auftragsübersicht und Fehlerdiagnose, Nutzungs- und Verbrauchsstatistiken | **Umgesetzt am 14.12.2026, Offline-Gesamtqualifikation abgeschlossen am 15.12.2026.** Sieben Tools (`worker_status`, `worker_providers_list`, `worker_provider_update`, `worker_config_get`, `worker_config_update`, `worker_usage_get`, `worker_history`) über den bestehenden MCP-Pfad; Lesen und Schreiben getrennt autorisiert (`worker:admin:read` / `worker:admin:write`), kein implizites Mitlesen, write zieht read nicht nach sich. Jede Änderung ist auditierbar (Ledger-Ereignis mit Klient, vorher/nachher, Freigabetext; CK-seitig Protokoll je Schreiboperation). Keine Secrets in Antworten. Keine zusätzlichen öffentlichen Endpunkte. Dynamic-Whitelist wirkt ohne Neustart; alle übrigen Felder werden mit `RESTART_REQUIRED_FIELD` abgelehnt, unbekannte mit `INVALID_FIELD`. Kostenlimit-Erhöhungen, Cloud-Freischaltung und Cloud-Pool-Aufnahme brauchen `operator_release`; die Persistenz in `WORKER_CONFIG_FILE` erfolgt vor der Laufzeit-Umschaltung, die Wiederherstellungsrichtung beim Neustart ist Datei gewinnt. Geladenes Modell, Runtime-Familie und erfragtes Kontextfenster lokaler Endpunkte erscheinen im Status ohne Billigung. Eignungseinschätzung einer Auftragsspur (`worker_status` mit `order`) spiegelt die dynamische Auswahl (Differenzialtest), sendet nichts. CK-MCP-Gateway mit zwei getrennt provisionierten Tokens, Roteaktion, einem Versuch ohne Retry; 22 Go-Pakete / 374 Tests und die Race-Suite grün, CK-Suite 645 Tests grün; SIGKILL-Neustart mit held-Reservierung und Ressourcenmessung im Bericht. [Phase-3-Bericht](docs/reviews/V0_0_6_PHASE3_REPORT.md) |
| v0.0.6 · Phase 4 — Integration und Gesamtqualifikation | Aktive Delegationsstrategie ausschließlich für die beiden aktiven Master-Clients Codex und ChatGPT: verbindliche Anweisungen nur in deren persönlichen Einstellungen; keine Client-Integration für DeepSeek Harness, Qoder, Antigravity oder OpenClaw; keine dynamischen AGENTS.md-Regeln, MCP-Server-Instructions oder Plugin-Skills; MCP-Tool-Beschreibungen nur mit sachlichen Nutzungshinweisen, Sicherheitsregeln und Hinweisen zur Ergebnisvalidierung; Nutzung im Entwicklungsalltag messen: Tokenverbrauch, Provider-Kosten, Erfolgsquote, Laufzeiten, Delegationshäufigkeit; tatsächliche Codex-Credit-Einsparungen aus verglichenen Aufgaben mit und ohne Worker | **Ursprünglich umgesetzt am 15.12.2026, offline qualifiziert; am 15.12.2026 auf die manuellen persönlichen Einstellungen von ChatGPT und Codex begrenzt und von den übrigen Kanälen bereinigt (lokal, nicht produktiv).** Tool-Beschreibungen von `worker_execute` und `worker_status` tragen nur noch sachliche Nutzungshinweise, Sicherheitsregeln, Parameter und Hinweise zur Ergebnisvalidierung; MCP-Server-Instructions sowie die Worker-Delegation-Skills für Codex und Qoder samt kanonischer Datei sind entfernt; Delegationsabschnitte in globalen und Projekt-`AGENTS.md` sind entfernt, andere Regeln erhalten. Am 15.12.2026 read-only geprüft: keine Delegationspflicht in Worker- und CK-Repository, globalen Agentenregeln oder installierten Skills verblieben. Live-Abnahme nach dem Deployment; tatsächliche Einsparungen sind noch nicht nachgewiesen (A–E nur qualitativ). Messung: JSONL-Aufzeichnungsformat und Auswerter `tools/ab` (Delegations- und Akzeptanzquote, Fehler, tatsächliche Codex-Credit-Einsparung getrennt von Master-Tokens und nur über Paare mit bekannten Master-Credits, sonst ausdrücklich unbekannt, mit getrennt ausgewiesener wirtschaftlicher Gültigkeit); Worker-Gegenwerte aus Ledger über `worker_usage_get`/`worker_history`. A/B-Pilot braucht separate Betreiberfreigabe. [Delegationsstrategie](docs/DELEGATION.md), [A/B-Plan](docs/benchmarks/AB.md), [Abnahmeplan ChatGPT/Codex](docs/reviews/V0_0_6_PHASE4_ACCEPTANCE_PLAN.md) |

**16.12.2026 · v0.0.6 produktiv gesetzt und minimal abgenommen.**
Worker `919caec` (Commit) läuft auf der NAS als Image `sha256:4327f31e…`
(Container `c865f71a…`), CK `d455e6d` als Image `sha256:b36e313a…` (Container
`60e03cc9…`), beide healthy und ohne Neustarts. Aktiv: Qwen/Basalt (10),
GLM/Project Maya (10), OpenRouter/DeepInfra (20, fester Pin
`deepseek/deepseek-v4.1-flash-1214`, Key-Limit 20 USD mit täglichem Reset);
Qoder deaktiviert; Admin/Precheck deaktiviert. ChatGPT-Delegation, lokaler
Wechsel Qwen→GLM ohne Neustart, OpenRouter-Fallback (`cloud_allowed=true`,
`data_class=synthetic`, 1 Versuch, 0,000014308 USD) und die Sperre bei
`cloud_allowed=false` wurden produktiv geprüft. **Bekannte Einschränkungen:**
lokale Antworten formal `OUTPUT_UNCONFIRMED` (Inhalt korrekt), Codex-Abnahme
mangels Credits ausstehend, fester OpenRouter-Modell-Pin, Qoder/Admin aus,
keine nachgewiesene Codex-Credit-Einsparung, befristete CK-HIGH-
Risikoakzeptanz und Token-Rotation vor 12.01.2027. Belege in der privaten
Betreiberablage; Zusammenfassung in [DEPLOYMENT.md](DEPLOYMENT.md),
[HANDOFF.md](HANDOFF.md) und [CHANGELOG.md](CHANGELOG.md).

**16.12.2026 · Historischer Endkandidatenstand vor Produktivsetzung; freie Provider-Reihenfolge umgesetzt.**
Der finale Kandidat Worker `919caec` (Image `sha256:e39c0aac…`, Payload
`2ae11011…`, Config-Digest `f08c7960…`) ersetzt den bisherigen Kandidaten
`ec4abac`/`ba361dbb…`; CK bleibt unverändert `d455e6d`/`834087b4…`, das
Worker-Dockerfile bleibt `05ea2026…`. Die harte Lokal-vor-Cloud-Stufe ist
entfernt: lokale, OpenRouter- und Qoder-Routen bilden eine Kandidatenliste,
sortiert nach `PRIORITY` aufsteigend, `COST_RANK` aufsteigend, Qualität
absteigend und Name; Standardprioritäten lokal 10, OpenRouter 20, Qoder 30,
jede explizite `WORKER_ROUTE_<NAME>_PRIORITY` überschreibt sie frei
(Cloud-first z. B. OpenRouter 5/10 vor lokal 30). Cloud-Gates
(`ENABLED=true` + `POOL=true`, `cloud_allowed=true`, explizite `data_class`),
Budget/Kontingent, Capability-Filter, Blöcke und `operator_release` bleiben
unverändert; keine Ersatzinferenz/kein Retry nach erfolgtem oder unklarem
Dispatch, keine Doppelbuchung. Einzelne Routen, alle Routen und beliebige
Reihenfolgen sind über die bestehende Admin-API ohne Neustart steuerbar; mit
`WORKER_CONFIG_FILE` über Neustart persistent; bei allen Routen aus endet
`worker_execute` mit `NO_ELIGIBLE_MODEL` ohne Dispatch, während MCP/Status/Admin
funktionsfähig bleiben. Qoder bleibt im ersten Deployment aus; vorbestehendes
W-P2-8 (Qoder-Probe `unavailable`) ist dokumentierte Laufzeitgrenze, kein
Bestandteil des Patches. Die administrative Freischaltung (ChatGPT
Admin-Read/Write, Codex nur Ausführung/Precheck) ist **vorbereitet, nicht
ausgeführt**; Admin-Write bleibt aus, Konfigurationsweg und
OAuth-Admin-Grant-Fähigkeit sind offen. v0.0.5 bleibt produktiv; Deployment,
Betreiberfreigaben, Modellstatus `available`, Sicherheitsentscheidung zu den 48
ungepatchten CK-HIGH und reale Abnahme stehen aus. **Reduzierte Lieferung:**
Qoder-/OpenRouter-Live-Qualifikation und reale Codex-Credit-Einsparung sind
nicht geliefert und bleiben eigene Aufträge. [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md).

**15.12.2026 · Finale Remediation im Arbeitszweig (nicht produktiv).** Arbeitspaket A
(W-P1-1..W-P1-3) ist mit `5de33b0` umgesetzt und qualifiziert
([Bericht](docs/reviews/V0_0_6_FINALE_REMEDIATION_REPORT.md)); Arbeitspaket B
(W-P1-4..W-P1-6) ist mit `662f372`, `6d18c53` und `3e2c696` lokal qualifiziert
([Bericht](docs/reviews/V0_0_6_AP_B_REPORT.md)); Arbeitspaket C (W-P1-7, W-P1-8)
ist mit `06dfd65` lokal qualifiziert und unabhängig gegengeprüft
([Bericht](docs/reviews/V0_0_6_AP_C_REPORT.md)). Damit sind alle bekannten
Worker-seitigen P1-Befunde W-P1-1..W-P1-8 geschlossen. Der Gesamtrelease v0.0.6
bleibt NO-GO: CK-/NAS-/Deployment-Punkte außerhalb dieses Arbeitspakets, fehlende
reale Codex-Credit-Messung, P2-Reste und ausstehender `-race`-Nachweis des finalen
Stands; v0.0.6 ist weiter nicht produktiv, es gilt strikter Feature-Freeze.
Arbeitspaket D (CK-seitige Autorisierung und Gateway-Verträge: P0-2, P0-4, F8)
ist mit CK `1a06517`, `b5ef943` und `3e84be1` (Implementierung) sowie `deb59f5`
(CK-Dokumentation) lokal qualifiziert und unabhängig gegengeprüft
([Bericht](docs/reviews/V0_0_6_AP_D_REPORT.md)); **GO für Arbeitspaket D**.
Arbeitspaket E (NAS-, Release- und Deployment-Voraussetzungen) ist mit Worker
`ec4abac…`, CK `d455e6d…`, Update-Bundle `19d2c4e3…` und den finalen Images
`ba361dbb…`/`834087b4…` lokal qualifiziert
([Bericht](docs/reviews/V0_0_6_AP_E_REPORT.md)); **GO für Arbeitspaket E**, aber
**keine Produktionsfreigabe**: v0.0.5 bleibt aktiv, NAS-Update und
Betreiberfreigaben stehen aus, die 48 ungepatchten CK-HIGH-Befunde sind der
Betreiberentscheidung vorgelegt. Arbeitspaket F ist nicht begonnen.

### Delegationsstrategie (Stand 15.12.2026)

- **Projektziel:** Worker MCP dient primär der messbaren Reduktion des
  Codex-Credit-Verbrauchs bei gleichbleibender Entwicklungsqualität. ChatGPT
  bleibt ein zusätzlicher Anwendungsfall.
- **Aktive Master-Clients:** Ausschließlich Codex und ChatGPT sind aktive
  Master-Clients. Die verbindlichen Delegationsanweisungen sind bereits in deren
  persönlichen Einstellungen hinterlegt.
- **Kanäle:** Keine zusätzlichen Delegationspflichten in AGENTS.md, Skills,
  MCP-Server-Instructions oder Tool-Beschreibungen. Sachliche
  Werkzeugbeschreibungen, Sicherheitsregeln und Hinweise zur Ergebnisvalidierung
  bleiben erhalten.
- **Keine Client-Integration:** DeepSeek Harness, Qoder, Antigravity und OpenClaw
  benötigen keine Worker-Client-Integration. Qoder und OpenRouter bleiben als
  optionale Worker-Provider vorgesehen, nicht als Master-Clients.
- **OAuth und Umfang:** Die OAuth-Erweiterung im separaten Feature-Branch bleibt
  zurückgestellt. Für v0.0.6 gilt ein strikter Feature-Freeze.
- Verantwortungstrennung, sichere Parameter und Cloud-Regeln bleiben als
  sachliche Sicherheits- und Betriebsregeln erhalten. Keine Änderung an Routing,
  Provider-Integration, Ledger, Verwaltungs-API oder Sicherheitsarchitektur.
- Die praktischen ChatGPT-Tests A–E mit dem produktiven v0.0.5 sind weiterhin
  der erste qualitative Akzeptanznachweis: A (freiwillig) und B (bevorzugt)
  lösten keinen Aufruf aus, C–E (vorgeschriebene bzw. bedingte
  Pflichtdelegation, zuletzt als dauerhafte ChatGPT-Custom-Instruction ohne
  Worker-Erwähnung) waren erfolgreich. Sie belegen ausschließlich die
  qualitative Akzeptanz der Delegationsstrategie; tatsächliche Einsparungen
  sind noch nicht nachgewiesen. Details in
  [Delegationsstrategie](docs/DELEGATION.md#qualitativer-akzeptanznachweis).
- Messplan und A/B-Auswerter bleiben unverändert erhalten; der Pilot braucht
  eine separate Betreiberfreigabe.

### Erfolgskriterien v0.0.6 (angestrebte, noch zu qualifizierende Zielwerte)

| Kriterium | Zielwert | Messung |
| --- | --- | --- |
| Delegation geeigneter Teilaufgaben | ≥ 80 % | Zählung delegationsfähiger Aufgaben gegen tatsächliche Delegationen im Messzeitraum |
| Fachlich akzeptable Worker-Ergebnisse | ≥ 90 %; keine relevante Verschlechterung der Ergebnisqualität | Master-Bewertung je Ergebnis, dokumentiert im Messplan |
| Tatsächliche Codex-Credit-Einsparung | mindestens 20 %, Ziel 35 %, ambitioniertes Ziel 50 % | Vergleichbare Aufgaben mit und ohne Worker; keine Ableitung aus Worker-Tokenzahlen allein |
| Zusätzlicher manueller Aufwand | möglichst keiner | Prüf- und Korrekturaufwand des Masters je Aufgabe |
| Unerlaubte Cloud-Aufträge | 0 | Ledger-Auswertung: Cloud-Aufrufe ohne Freigabe/Datenklasse/Budget |
| Doppelte Inferenzbuchungen | 0 | Ledger-Auswertung je Auftrags-ID |
| Künstliche Delegationen / unnötiger Master-Tokenverbrauch | 0 messbar | Master-Tokenverbrauch mit Worker nicht höher als ohne bei trivialen Aufgaben |

**Scope-Klarstellung (16.12.2026):** Diese Zielwerte sind angestrebte, noch zu
qualifizierende Messwerte und **kein Lieferversprechen für v0.0.6**. Die
v0.0.6-Lieferung umfasst Routing/Pool, Capability-Vertrag, Verwaltungs-API,
Delegationsstrategie, Remediation und die freie Provider-Reihenfolge;
**nicht geliefert** sind die reale Qoder-/OpenRouter-Qualifikation, die reale
Codex-Credit-Einsparung (A/B-Pilot), die administrative Freischaltung sowie
Qoder-/OpenRouter-/Cloud-Live-Betrieb. Diese Punkte bleiben eigene, ausdrücklich
freizugebende Aufträge; der Betreiber bestätigt die reduzierte Lieferung.

### Deployment und Infrastruktur

- Die neu installierte zentrale passwortlose NAS-Verwaltung ist verbindlich zu
  verwenden: keine neuen projektspezifischen SSH-/sudo-Verfahren, gemeinsame
  Verwaltungs-CLI, bestehende NAS-Deployment-Regeln und AGENTS.md beachten.
- Das künftige v0.0.6-Deployment wird der erste reguläre Praxistest der neuen
  NAS-Verwaltung. Keine künstlichen produktiven Containerwechsel zu
  Testzwecken; Qualifikation läuft offline und im lokalen Testcontainer.

**15.12.2026 · Phase 3 von v0.0.6 im Arbeitszweig abgeschlossen und offline qualifiziert.**
Verwaltungs-API vollständig: sieben Tools mit korrekten Namen, CK-MCP-Gateway mit
getrennten Admin-Tokens, Scope-Trennung ohne implizites Mitlesen, auditierbare Änderungen
hinter `operator_release`, Persistenz vor Umschaltung mit „Datei gewinnt“ beim Neustart,
Auswahlübereinstimmung der Eignung, Handshake-erhaltende Wiederverwendung der Qoder-Klienten,
Ledger v3 ohne Datenverlust. Windows-Suite 22 Pakete / 374 Tests grün; Race-Suite im
Linux-Docker-Testcontainer grün; CK-Suite 645 Tests grün. Isolierte Docker-Verifikation des
echten Binaries: 4.363 Aufträge ohne Fehler, Leerlauf-RSS 14,9 MB, Last-Spitze 28,1 MB;
SIGKILL während laufender Aufträge endet nach dem Neustart in einer held-Reservierung ohne
Doppelbuchung. Nicht ausgeführt: Live-Cloud-Qualifikation, Deployment, NAS-Änderungen,
Commits. [Phase-3-Bericht](docs/reviews/V0_0_6_PHASE3_REPORT.md).

**14.12.2026 · Phase 2 von v0.0.6 im Arbeitszweig abgeschlossen.** Aktive
Cloud-Delegation: der Pool wählt lokale Routen immer zuerst, freigegebene
Cloud-Routen (Qoder, OpenRouter) nur bei `cloud_allowed` und ohne lokale
Alternative; Auswahl einmal vor dem Dispatch, kein Fallback danach.
*(Historischer Stand vom 14.12.2026; mit dem Endkandidaten `919caec` durch die
freie Provider-Reihenfolge ersetzt — siehe den Eintrag vom 16.12.2026 oben.)* Reasoning
je Auftrag durchgängig geprüft, Capability-Vertrag mit Kontext- und
Output-Grenzen voll belegt, OpenRouter bestätigt den Subprovider, Qoder
reserviert Credits ohne kopflose Kontingentschnittstelle. 11 Abnahme-Szenarien
über den echten Execute-Service. Windows-Suite 21 Pakete / 356 Tests grün;
Race-Suite im Linux-Docker-Testcontainer grün. Keine Live-Qualifikation der
Cloud-Routen; minimale Live-Tests vorbereitet, nicht ausgeführt. Nicht
produktiv gesetzt. [Phase-2-Bericht](docs/reviews/V0_0_6_PHASE2_REPORT.md).

**14.12.2026 · Phase 1 von v0.0.6 im Arbeitszweig abgeschlossen.** Capability-Vertrag,
mehrdeutiges `stop` (leer → Abschneiden, nutzbar → `complete` mit ausdrücklicher
Unsicherheit), Modell-Allowlisten mit modellspezifischer Kontextgrenze,
deterministischer Routen-Pool mit Hintergrundproben, Fail-fast, Pool-Sperren und
Engine-Wechsel-Behandlung. Windows-Suite 20 Pakete / 338 Tests grün; Race-Suite im
lokalen Linux-Docker-Testcontainer grün, wobei ein reales Datenrennen in der
Pool-Auswahl gefunden und behoben wurde. Nicht produktiv gesetzt. [Phase-1-Bericht](docs/reviews/V0_0_6_PHASE1_REPORT.md).

**13.12.2026 · v0.0.5 geliefert und produktiv gesetzt.** Ergebnisvertrag, verhandelte Budgets und Reasoning je Auftrag laufen auf der DS423+; Worker-Quelle `07063f3`, CK-Quelle `55fccc7`, Lauf `v005-20261213-184006-c3`. Beide Container nach dem Wechsel `healthy`, Sicherungen, Wiederherstellungsprüfungen und die Abnahme über ChatGPT und Codex laut Betreiber erfolgreich. Der lokale Standard bleibt 8.192 mit 16.384 als Maximum; **verwaltete Clients bekommen konservativ 2.000 Tokens und 30 Sekunden als ausdrückliche Vorgabe.** Das dokumentierte Restrisiko bleibt Basalts mehrdeutiges `stop` und geht mit dem Provider-Capability-Vertrag in v0.0.6. Nachweise, Launcher und Rückweg: [Deployment](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

**Nächste Infrastrukturpriorität:** passwortlose NAS-Verwaltung ohne manuelle PowerShell-Interaktion — Status, Health, Soll-/Ist-Release lesen und freigegebene Vorgänge anwenden, mit getrennten Rollen und signierter Einzelfreigabe je Schreibvorgang. Konzept und Sicherheitsreview liegen im CK-MCP-Repository (`docs/nas-deployment-management.md`); Installation und Produktivbetrieb brauchen eine gesonderte Freigabe, die DSM-Kompatibilität ist auf dem Zielgerät noch ungeprüft.

**13.12.2026 · v0.0.4 erfolgreich integriert und funktional qualifiziert.** Die erste produktive Delegation aus ChatGPT über CK MCP an Worker MCP und Basalt war erfolgreich. Der Ledger bestätigt für den ersten ChatGPT-Auftrag genau einen lokalen Versuch mit `Qwen3.8-Flash-Next NVIDIA-NVFP4`, 216 Eingabe- und 2.000 Ausgabetokens, 14.309 ms und 0 USD ohne Cloud-Fallback. Laut Betreiber bestanden alle 14 Java-17-Testfälle. Die Begründung endete am Ausgabelimit. Der erneute Root-Abgleich bleibt offen. **Beide Worker-Client-Tokens vor dem 12. Januar 2027 rotieren.** [Wartungsablauf](DEPLOYMENT.md#betrieb-nach-abschluss-von-v004). [Betriebsnachweis](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt). Die lokale Inferenz setzt den erreichbaren Basalt-PC voraus. Maya und direktes OAuth im Worker bleiben separate Vorhaben.

**Stand zu v0.0.3** — Die lokale LLM-Integration ist implementiert und qualifiziert: ein statischer OpenAI-kompatibler Endpunkt pro Instanz über `/v1/models` und `/v1/chat/completions`, Modellidentität aus der Antwort bestätigt, keine Credits und keine USD-Buchung, kein Retry und kein Fallback. Eine synthetische Delegation lief nativ unter Windows gegen Basalt. Nicht Teil dieser Stufe: mehrere Endpunkte pro Instanz, Routing, Fallback, Modellumschaltung und GPU-Steuerung. Siehe [Implementierungsbericht](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md).

**Stand zu v0.0.2** — Credits, Qoder-Adapter und der isolierte Adaptercontainer mit Unix-Domain-Socket sind implementiert und offline qualifiziert; die Qoder-Route bleibt standardmäßig deaktiviert und wurde in v0.0.3 nicht angefasst. Nicht Teil dieser Stufe: `worker_list`, Katalog-Discovery, Qualifikationsbindung und Fallback. Der Adapter ist gegen die Mock-Laufzeit geprüft, nicht gegen die echte. Siehe [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md).

Bei fehlender direkter Kontingentmessung bleibt der wirtschaftliche Nachweis offen. Token-Ergebnisse separat vorlegen. Die bisherigen ChatGPT-Tests A–E belegen ausschließlich die qualitative Akzeptanz der Delegationsstrategie; tatsächliche Codex-Credit-Einsparungen sind noch nicht nachgewiesen. Bei fehlender Client-Kompatibilität Umfang offen ausweisen.

## Verbindliche LAN- und WAN-Anforderungen

Worker MCP muss in der produktiven Version wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über HTTPS erreichbar sein. Das ist verbindlich und keine optionale Erweiterung.

- Eigenständiger Container im 24/7-Dauerbetrieb, eigene persistente Datenbank, eigene Authentifizierung und Secrets, eigene konfliktfreie MCP-URL.
- LAN-Zugriff über die lokale NAS-IP, externer Zugriff ausschließlich über HTTPS und den bestehenden Port 443, vermittelt durch den Synology Reverse Proxy mit bestehendem DDNS- und TLS-Zertifikatskonzept.
- Keine direkte WAN-Freigabe interner Worker-MCP-Ports, Kompatibilität mit der vorhandenen NAT-Loopback-Lösung, keine Abhängigkeit vom eingeschalteten Windows-PC, keine Beeinträchtigung des bestehenden CK MCP.
- Authentifizierung auch im LAN, weil Modellaufrufe Kosten verursachen. Für die aktiven Master-Clients Codex und ChatGPT langfristig dasselbe kompatible OAuth- beziehungsweise Bearer-Konzept wie beim bestehenden CK MCP, geprüft mit Codex und ChatGPT. Die OAuth-Erweiterung im separaten Feature-Branch bleibt zurückgestellt; DeepSeek Harness, Qoder, Antigravity und OpenClaw benötigen keine Worker-Client-Integration.
- Vor der Umsetzung ist die tatsächlich vorhandene CK-MCP-Netzwerk-, Authentifizierungs- und Reverse-Proxy-Konfiguration zu analysieren; bewährte Konventionen werden übernommen, soweit sie für Worker MCP geeignet sind. Konflikte bei OAuth-Endpunkten, Resource-URLs, Token-Audiences und Reverse-Proxy-Regeln sind auszuschließen.
- Entscheidung nach der CK-MCP-Analyse vom 13.12.2026, am selben Tag revidiert: keine eigene Herkunftsadresse und keine zweite Reverse-Proxy-Regel für Worker MCP. Erwogen war eine eigene Adresse, weil die CK-Regel die ganze Basisadresse belegt; freigegeben ist sie nicht. Der Worker hat keine öffentliche Adresse und ist nur im Netz `ck-worker-internal` sowie auf `127.0.0.1:18082` der NAS erreichbar. Authentifiziert wird in der Anwendung mit eigenen Bearer-Tokens, auch im LAN.
- Zweite Entscheidung am selben Tag (Variante B): Clients ohne Header-Zugang — ChatGPT — erreichen den Worker über CK MCP. CK MCP wird interner MCP-CLIENT des Workers über das dedizierte Netz `ck-worker-internal`, mit eigenem Worker-Klienten und dem einzigen Scope `worker:execute`. Der Worker bleibt eigenes Projekt mit eigener Datenbank, eigenen Secrets, eigenem Budget und eigenen Anbietern; keine neue öffentliche Adresse, keine zweite Reverse-Proxy-Regel, kein zweiter Port. Die Abrechnung läuft unter diesem einen Worker-Klienten, nicht je OAuth-Nutzer — für den persönlichen Betrieb angenommen. OAuth im Worker selbst bleibt damit eine spätere Stufe; die Erweiterung im separaten Feature-Branch ist zurückgestellt. Nachweis: [Deployment](DEPLOYMENT.md), Abschnitt „Gemeinsamer Zugang über CK MCP“.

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
