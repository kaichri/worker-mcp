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
| v0.0.6 | Dynamisches Routing, feste Profile, Kontingente und dynamische Modellauswahl — **Phase 1–3 im Arbeitszweig, nicht produktiv** | Mehrere freigegebene Endpunkte, deterministische Auswahl bei 100 Wiederholungen desselben Snapshots, geprüfte Pool-Sperre und Wiederfreigabe. Parallelität, Batches, Fallbacks und Metriken getrennt qualifizieren. Kein Datenrennen und keine Doppelbuchung nach Abbruch und Neustart. [Phase-1-Bericht](docs/reviews/V0_0_6_PHASE1_REPORT.md) |
| v0.0.6 · Provider-Vertrag — **Phase 1 im Arbeitszweig** | Generischer Vertrag für tatsächlich bestätigte Provider-Fähigkeiten | Einheitlich beschreiben, welche Abschlussgründe sicher unterscheidbar sind, welche Ausgabe- und Kontextgrenzen gelten, welche Reasoning-Parameter und Usage-Felder unterstützt werden und wie Transportabbrüche gemeldet werden. Unbekannte Fähigkeiten explizit ausweisen, Anbieter mit denselben Vertragsfällen prüfen. Basalts mehrdeutiges `stop` wird seit Phase 1 als Abschneiden klassifiziert; 32K und 64K erst nach Nachweis für Kontext, Laufzeit, Antwortgröße, Budget und Transport je Route zulassen. |
| v0.1 | Vollständige Produktionsqualifikation und Dogfooding | Unabhängiges Review ohne offene Blocker, drei Clients geprüft, [NAS-Abnahme](DEPLOYMENT.md) samt Restore und 24-h-Test bestanden. Separater Betreiberentscheid für den technischen Betrieb. |
| v0.1 · Netz | LAN- und WAN-Erreichbarkeit wie beim bestehenden CK MCP | Verbindliche Anforderung, keine optionale Erweiterung. [Netzabnahme](DEPLOYMENT.md) vollständig bestanden: Zugriff aus LAN und externem Netz über Port 443, gültiges HTTPS-Zertifikat, korrekte Authentifizierung, Ablehnung fehlender oder ungültiger Zugangsdaten, keine direkte externe Erreichbarkeit interner Ports, funktionierende NAT-Loopback-Lösung, Zugriff bei ausgeschaltetem Windows-PC, unveränderte Funktion des bestehenden CK MCP, unveränderte Budget- und Sicherheitsgrenzen. |
| v0.1 · Nutzen | [A/B](docs/benchmarks/AB.md) | Unveränderte Qualität und mindestens 20 % belegte Netto-Einsparung für Astra, Hauptziel 35 %. Ohne Nachweis keine wirtschaftliche Abnahme oder Ausweitung des Regelbetriebs. |

## v0.0.6 · Verbindliche Erweiterung: Aktive Nutzung, Cloud, Verwaltung, Gesamtqualifikation

**Befund vom 14.12.2026:** `worker_execute` ist über CK MCP in ChatGPT und Codex
installiert und funktionsfähig, wird im regulären Entwicklungsalltag aber kaum
verwendet. Die bloße Verfügbarkeit eines MCP-Werkzeugs reicht nicht. v0.0.6 ist
deshalb verbindlich um eine aktive, modellübergreifende Delegationsstrategie
erweitert; die ausführliche Strategie mit Entwürfen für Tool-Beschreibung,
Server-Instructions, Skill und AGENTS.md-Regeln steht in
[Delegationsstrategie](docs/DELEGATION.md).

| Phase | Lieferumfang | Nachweis für Abschluss |
| --- | --- | --- |
| v0.0.6 · Phase 2 — Cloud-Provider | Qoder und OpenRouter produktiv qualifizieren: verfügbare Modelle, Credits, Kontingente und Kosten je Route; konfigurierbare Provider-Prioritäten; lokale Worker bevorzugt, wenn sie für die Aufgabe geeignet sind; bei ausgeschalteter lokaler Hardware autorisierte Cloud-Alternativen; Cloud-Aufträge nur bei zulässiger Datenklasse, Betreiberfreigabe und ausreichendem Budget | Beide Provider gegen denselben Capability-Vertrag geprüft (Abschlussgründe, Grenzen, Reasoning, Usage, Transportabbrüche). Aktivierung je Route über Konfiguration mit ausdrücklicher Betreiberfreigabe. Kein ungefragter Cloud-Fallback: die dynamische Auswahl betrachtet eine Cloud-Route nur, wenn sie freigegeben, Pool-Mitglied und der Auftrag als `cloud_allowed` gekennzeichnet ist; ungefragt bleibt die Auswahl Cloud-frei, nicht freigegebene Cloud-Routen bleiben gepinnt. Nach erfolgtem Dispatch gibt es keinen zweiten Versuch, keine Ersatzinferenz und kein Umschalten. Geeignete lokale Routen schlagen eine freigegebene Cloud-Route. Kostenlimits und Kontingente nachweislich wirksam. Live-Qualifikation erst nach separater Freigabe. |
| v0.0.6 · Phase 3 — Verwaltungs-API | Administration über das bestehende authentifizierte CK-MCP-Plugin: Status und Verfügbarkeit, Provider- und Modellübersicht, Provider aktivieren/deaktivieren, Routing-Prioritäten, Standardbudgets, Timeouts und Reasoning-Profile, Cloud-Kostenlimits und Kontingente, Auftragsübersicht und Fehlerdiagnose, Nutzungs- und Verbrauchsstatistiken | **Umgesetzt am 14.12.2026, Offline-Gesamtqualifikation abgeschlossen am 15.12.2026.** Sieben Tools (`worker_status`, `worker_providers_list`, `worker_provider_update`, `worker_config_get`, `worker_config_update`, `worker_usage_get`, `worker_history`) über den bestehenden MCP-Pfad; Lesen und Schreiben getrennt autorisiert (`worker:admin:read` / `worker:admin:write`), kein implizites Mitlesen, write zieht read nicht nach sich. Jede Änderung ist auditierbar (Ledger-Ereignis mit Klient, vorher/nachher, Freigabetext; CK-seitig Protokoll je Schreiboperation). Keine Secrets in Antworten. Keine zusätzlichen öffentlichen Endpunkte. Dynamic-Whitelist wirkt ohne Neustart; alle übrigen Felder werden mit `RESTART_REQUIRED_FIELD` abgelehnt, unbekannte mit `INVALID_FIELD`. Kostenlimit-Erhöhungen, Cloud-Freischaltung und Cloud-Pool-Aufnahme brauchen `operator_release`; die Persistenz in `WORKER_CONFIG_FILE` erfolgt vor der Laufzeit-Umschaltung, die Wiederherstellungsrichtung beim Neustart ist Datei gewinnt. Geladenes Modell, Runtime-Familie und erfragtes Kontextfenster lokaler Endpunkte erscheinen im Status ohne Billigung. Eignungseinschätzung einer Auftragsspur (`worker_status` mit `order`) spiegelt die dynamische Auswahl (Differenzialtest), sendet nichts. CK-MCP-Gateway mit zwei getrennt provisionierten Tokens, Roteaktion, einem Versuch ohne Retry; 22 Go-Pakete / 374 Tests und die Race-Suite grün, CK-Suite 645 Tests grün; SIGKILL-Neustart mit held-Reservierung und Ressourcenmessung im Bericht. [Phase-3-Bericht](docs/reviews/V0_0_6_PHASE3_REPORT.md) |
| v0.0.6 · Phase 4 — Integration und Gesamtqualifikation | Aktive Delegationsstrategie in ChatGPT, Codex, Antigravity, Qoder, OpenClaw und lokalen Coding-Harnesses integrieren; dynamische AGENTS.md-Regeln; MCP-Tool-Beschreibung mit Einsatzempfehlungen, Server-Instructions und unterstützte Plugin-Skills (`SKILL.md`); Nutzung im Entwicklungsalltag messen: Tokenverbrauch, Provider-Kosten, Erfolgsquote, Laufzeiten, Delegationshäufigkeit; Master-Einsparungen aus verglichenen Aufgaben mit und ohne Worker | **Umgesetzt am 15.12.2026, offline qualifiziert; Live-Abnahme nach dem Deployment.** Tool-Beschreibung von `worker_execute` trägt Einsatzempfehlung, Auftragsform, Capability-Parameter und Ergebnisbehandlung (unter 900 Bytes, testfestgenagelt); Server-Instructions mit Entscheidungsregel, einmaligem Verfügbarkeits-Precheck, Verantwortungstrennung und Cloud-Gate (Worker und CK-Gateway, testfestgenagelt); Admin-Tools mit Nutzungshinweisen. Skills `worker-delegation` für Codex und Qoder installiert und kanonisch im Repository (`docs/integrations/worker-delegation-skill`); globale `~/.codex/AGENTS.md` und Projekt-`AGENTS.md` aktualisiert; nur nachgewiesene Client-Mechanismen behauptet (Instructions-Anzeige je Client in der Abnahme prüfen). Messung: JSONL-Aufzeichnungsformat und Auswerter `tools/ab` (Delegations- und Akzeptanzquote, Fehler, Master-Einsparung nur über Paare mit bekannten Master-Tokens, sonst ausdrücklich unbekannt); Worker-Gegenwerte aus Ledger über `worker_usage_get`/`worker_history`. A/B-Pilot braucht separate Betreiberfreigabe. [Delegationsstrategie](docs/DELEGATION.md), [A/B-Plan](docs/benchmarks/AB.md), [Abnahmeplan ChatGPT/Codex](docs/reviews/V0_0_6_PHASE4_ACCEPTANCE_PLAN.md) |

### Verbindliche Delegationsstrategie (gilt ab Umsetzung von Phase 4, Entwurf ab sofort)

- Bei umfangreichen Aufgaben bevorzugt das Master-Modell geeignete Teilaufgaben
  an verfügbare Worker: Implementierungsentwürfe, Unit-Tests und
  Testfallgenerierung, unabhängige Code-Reviews, Fehler- und Loganalyse,
  Refactoring, Dokumentation, technische Vergleiche und Analysen begrenzter
  Codeabschnitte.
- Das Master-Modell bleibt verantwortlich für Architektur, Planung,
  Integration, Sicherheitsentscheidungen, Ergebnisvalidierung und produktive
  Änderungen. Ein Worker-Erfolg ist kein Auftrag zur Ausführung.
- Bei umfangreichen Aufgaben wird mindestens eine geeignete Teilaufgabe
  delegiert, sofern ein Worker verfügbar ist und ein tatsächlicher Nutzen
  entsteht. Keine künstlichen Delegationen bei trivialen Aufgaben, keine
  unnötigen Wiederholungen. Wird eine geeignete Aufgabe nicht delegiert, ist
  der Grund nachvollziehbar zu benennen (Worker nicht erreichbar, Geheimhaltungs-
  oder Datenklasse, Kosten-Nutzen, enger Kontextbezug).
- Keine fest codierten Provider, Tokenbudgets oder Timeouts in AGENTS.md oder
  Client-Regeln. Tokenbudgets, Timeouts und Reasoning bestimmen sich nach
  Aufgabenprofil, Provider-Capabilities und qualifizierten Client-Grenzen;
  technische Worker-Kapazität und tatsächliche Client-Transportgrenzen werden
  getrennt behandelt, keine ungeprüfte Unterstützung langer Aufträge
  vorausgesetzt.
- Worker-Verfügbarkeit ist vor umfangreichen Aufgaben abrufbar (Phase 3
  liefert den Status; bis dahin genügt ein kurzer Testaufruf). Bei nicht
  verfügbaren Workern kehrt das Master-Modell sofort zum eigenen Lösen zurück.
- Keine unerlaubten Cloud-Aufträge: Cloud nur bei freigegebener Datenklasse,
  Betreiberfreigabe und ausreichendem Budget, nie als stiller Fallback.
- Diese Strategie installiert keine Client-Konfiguration von selbst; die
  Integration je Client (Tool-Beschreibung, Server-Instructions, Skill,
  AGENTS.md global und projektspezifisch) ist Phase-4-Umfang mit eigener
  Prüfung.

### Erfolgskriterien v0.0.6 (angestrebte, noch zu qualifizierende Zielwerte)

| Kriterium | Zielwert | Messung |
| --- | --- | --- |
| Delegation geeigneter Teilaufgaben | ≥ 80 % | Zählung delegationsfähiger Aufgaben gegen tatsächliche Delegationen im Messzeitraum |
| Fachlich akzeptable Worker-Ergebnisse | ≥ 90 % | Master-Bewertung je Ergebnis, dokumentiert im Messplan |
| Master-Einsparung | ≥ 20 %, Ziel 35 %, langfristig ambitioniert 50 % | Vergleichbare Aufgaben mit und ohne Worker; keine Ableitung aus Worker-Tokenzahlen allein |
| Unerlaubte Cloud-Aufträge | 0 | Ledger-Auswertung: Cloud-Aufrufe ohne Freigabe/Datenklasse/Budget |
| Doppelte Inferenzbuchungen | 0 | Ledger-Auswertung je Auftrags-ID |
| Künstliche Delegationen / unnötiger Master-Tokenverbrauch | 0 messbar | Master-Tokenverbrauch mit Worker nicht höher als ohne bei trivialen Aufgaben |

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
Alternative; Auswahl einmal vor dem Dispatch, kein Fallback danach. Reasoning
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

Bei fehlender direkter Kontingentmessung bleibt der wirtschaftliche Nachweis offen. Token-Ergebnisse separat vorlegen. Bei fehlender Client-Kompatibilität Umfang offen ausweisen.

## Verbindliche LAN- und WAN-Anforderungen

Worker MCP muss in der produktiven Version wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über HTTPS erreichbar sein. Das ist verbindlich und keine optionale Erweiterung.

- Eigenständiger Container im 24/7-Dauerbetrieb, eigene persistente Datenbank, eigene Authentifizierung und Secrets, eigene konfliktfreie MCP-URL.
- LAN-Zugriff über die lokale NAS-IP, externer Zugriff ausschließlich über HTTPS und den bestehenden Port 443, vermittelt durch den Synology Reverse Proxy mit bestehendem DDNS- und TLS-Zertifikatskonzept.
- Keine direkte WAN-Freigabe interner Worker-MCP-Ports, Kompatibilität mit der vorhandenen NAT-Loopback-Lösung, keine Abhängigkeit vom eingeschalteten Windows-PC, keine Beeinträchtigung des bestehenden CK MCP.
- Authentifizierung auch im LAN, weil Modellaufrufe Kosten verursachen. Für externe Clients langfristig dasselbe kompatible OAuth- beziehungsweise Bearer-Konzept wie beim bestehenden CK MCP, geprüft mit Codex, ChatGPT, Antigravity, Qoder, OpenClaw und weiteren Streamable-HTTP-MCP-Clients.
- Vor der Umsetzung ist die tatsächlich vorhandene CK-MCP-Netzwerk-, Authentifizierungs- und Reverse-Proxy-Konfiguration zu analysieren; bewährte Konventionen werden übernommen, soweit sie für Worker MCP geeignet sind. Konflikte bei OAuth-Endpunkten, Resource-URLs, Token-Audiences und Reverse-Proxy-Regeln sind auszuschließen.
- Entscheidung nach der CK-MCP-Analyse vom 13.12.2026, am selben Tag revidiert: keine eigene Herkunftsadresse und keine zweite Reverse-Proxy-Regel für Worker MCP. Erwogen war eine eigene Adresse, weil die CK-Regel die ganze Basisadresse belegt; freigegeben ist sie nicht. Der Worker hat keine öffentliche Adresse und ist nur im Netz `ck-worker-internal` sowie auf `127.0.0.1:18082` der NAS erreichbar. Authentifiziert wird in der Anwendung mit eigenen Bearer-Tokens, auch im LAN.
- Zweite Entscheidung am selben Tag (Variante B): Clients ohne Header-Zugang — ChatGPT — erreichen den Worker über CK MCP. CK MCP wird interner MCP-CLIENT des Workers über das dedizierte Netz `ck-worker-internal`, mit eigenem Worker-Klienten und dem einzigen Scope `worker:execute`. Der Worker bleibt eigenes Projekt mit eigener Datenbank, eigenen Secrets, eigenem Budget und eigenen Anbietern; keine neue öffentliche Adresse, keine zweite Reverse-Proxy-Regel, kein zweiter Port. Die Abrechnung läuft unter diesem einen Worker-Klienten, nicht je OAuth-Nutzer — für den persönlichen Betrieb angenommen. OAuth im Worker selbst bleibt damit eine spätere Stufe. Nachweis: [Deployment](DEPLOYMENT.md), Abschnitt „Gemeinsamer Zugang über CK MCP“.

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
