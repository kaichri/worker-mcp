# Übergabe · Worker MCP

**v0.0.5 ist geliefert, produktiv gesetzt und organisatorisch abgeschlossen.** Worker-Quelle `07063f3`, CK-Quelle `55fccc7`, produktiver Lauf `v005-20261213-184006-c3`, Bilder `5b4127650ffa` (Worker) und `f03c96e5d00b` (CK). Der Betreiber meldet beide Container `healthy`, die produktiven Sicherungen, die Wiederherstellungsprüfungen und die Abnahme über ChatGPT und Codex als erfolgreich. Für verwaltete Clients gilt konservativ 2.000 Ausgabetokens und 30 Sekunden als ausdrückliche Auftragsvorgabe; Budgets werden nie ausgelassen. Launcher, Nachweise und Rückbauanleitungen liegen dauerhaft unter `D:\worker-ck-deployment\v0.0.5` und damit außerhalb dieses Repositories und außerhalb der temporären Arbeitsverzeichnisse. [Umschaltung und Rückweg](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026) · [Änderungsgeschichte](CHANGELOG.md).

**Offen bleiben ausdrücklich:** der Nachweis tatsächlicher Codex-Credit-Einsparungen (die Tests A–E belegen ausschließlich die qualitative Akzeptanz), die Rotation beider Worker-Client-Tokens vor dem 12. Januar 2027, Basalts mehrdeutiger Abschlussgrund `stop` samt generischem Provider-Capability-Vertrag (beide v0.0.6), die 24-Stunden-Beobachtung unter Nachbarlast und ein möglicher Push der lokalen Commits samt Tag. Die OAuth-Erweiterung im separaten Feature-Branch bleibt zurückgestellt; für v0.0.6 gilt ein strikter Feature-Freeze. **Nächste Infrastrukturpriorität:** passwortlose NAS-Verwaltung ohne manuelle PowerShell-Interaktion; Konzept und Sicherheitsreview liegen im CK-MCP-Repository (`docs/nas-deployment-management.md`), Installation braucht eine gesonderte Freigabe.

**15.12.2026 · Arbeitspaket B (W-P1-4..W-P1-6) lokal qualifiziert, v0.0.6 weiter nicht produktiv.** Umgesetzt und qualifiziert: `WORKER_PROFILE_QUALITY` wird im Routenmodus ausdrücklich abgelehnt (geerbte Single-Provider-Overrides werden beim Start gezählt verworfen und vom nächsten Apply bereinigt); gepinnte und dynamische Eignung nutzen denselben Filter für Qualität, Effort, Kontext, Outputlimit, Verfügbarkeit, Sperren und Cloud-Autorisierung, wobei die Kontextprüfung den serialisierten Adapter-Payload und -Overhead verwendet; nach dem Dispatch werden Auftrags- und Routenlimit gegen die gemeldete Output-Tokenzahl geprüft, fehlende Output-Usage wird `unconfirmed` mit Draft, Vertragsverletzungen werden nie `complete`, und gültige Verbräuche werden auch bei Fehler/Unconfirmed einmalig gebucht (negative Werte werden verworfen und nie negativ gebucht). Commits `662f372` (Implementierung), `6d18c53` (Nachbesserung F1/F2 aus der unabhängigen Gegenprüfung), `3e2c696` (Kosten-/Credit-Quelle bei verworfenen Negativwerten); [AP-B-Bericht](docs/reviews/V0_0_6_AP_B_REPORT.md), [unabhängige Gegenprüfung](docs/reviews/V0_0_6_AP_B_COUNTER_CHECK.md). Go-Suite 23 Pakete grün, Linux-Race-Suite im Docker-Target 22 Pakete grün ohne Race-Warnung, `go vet`/`gofmt` sauber. **GO für Arbeitspaket B**; **Gesamtrelease v0.0.6 weiter NO-GO**, solange W-P1-7 und W-P1-8 offen sind. Verbleibende P2/Info-Grenzen: Precheck-Längenmodell ohne Task-Inhalt/`format` (F1′), negative Reasoning-Breakdowns werden auf `unknown` verworfen (F2″), Altantworten vor AP B im Replay (F5). Arbeitspaket C nicht begonnen; kein Push, kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Aufrufe.

**15.12.2026 · Projektziel-Bereinigung (lokal, nicht produktiv).** Die verbindlichen Projektziele sind in [ROADMAP.md](ROADMAP.md) und [DELEGATION.md](docs/DELEGATION.md) verankert: Worker MCP dient primär der messbaren Reduktion des Codex-Credit-Verbrauchs bei gleichbleibender Entwicklungsqualität; ChatGPT bleibt ein zusätzlicher Anwendungsfall. Ausschließlich Codex und ChatGPT sind aktive Master-Clients; die verbindlichen Delegationsanweisungen sind bereits in deren persönlichen Einstellungen hinterlegt. Keine zusätzlichen Delegationspflichten in AGENTS.md, Skills, MCP-Server-Instructions oder Tool-Beschreibungen; sachliche Werkzeugbeschreibungen, Sicherheitsregeln und Hinweise zur Ergebnisvalidierung bleiben erhalten. DeepSeek Harness, Qoder, Antigravity und OpenClaw benötigen keine Worker-Client-Integration; Qoder und OpenRouter bleiben optionale Worker-Provider, nicht Master-Clients. Die OAuth-Erweiterung im separaten Feature-Branch bleibt zurückgestellt; für v0.0.6 gilt ein strikter Feature-Freeze. Die ChatGPT-Tests A–E belegen ausschließlich die qualitative Akzeptanz der Delegationsstrategie; tatsächliche Codex-Credit-Einsparungen sind noch nicht nachgewiesen. Im selben Arbeitspaket wurden zusätzlich die gefundene Doku-Drift in `README.md`, `ARCHITECTURE.md`, `DEPLOYMENT.md` und `docs/benchmarks/AB.md` bereinigt sowie ein Regressionstest für leere Server-Instructions ergänzt (`internal/mcpx/instructions_test.go`).

**Prüfung der Bereinigung (15.12.2026).** Vollständig bereinigt sind die Client-Kanäle: Worker MCP (`AGENTS.md` ohne Delegationspflicht, keine `SKILL.md`, `ServerOptions` ohne Instructions, Tool-Beschreibungen nur sachlich), CK MCP (`AGENTS.md` ohne Delegationsabschnitt, `server.mcp.instructions` leer, `worker_execute`/`worker_status` sachlich, Negativtest vorhanden) und die globalen Dateien (`~/.codex/AGENTS.md` nur NAS-Regeln; `~/.dsh/AGENTS.md` und `~/.agents/AGENTS.md` entfernt; kein Worker-Delegation-Skill in `~/.codex/skills`, `~/.agents/skills`, `~/.qoder/skills` oder `~/.gemini/config/skills`). Persönliche ChatGPT-/Codex-Einstellungen wurden nicht verändert; die Dateiprüfung erfasst die globalen Agenten- und Skill-Dateien. Die dabei gefundene Doku-Drift in `README.md` (alte „Astra“-Projektbeschreibung, „Qoder erhält Vorrang“, erster echter Aufruf als „nicht freigegeben“), `docs/benchmarks/AB.md` (früherer Messabsatz Antigravity/Hydrogen), `ARCHITECTURE.md` (Clientliste „Codex, Antigravity oder OpenClaw“) und `DEPLOYMENT.md` (Clientmatrix mit Antigravity/Qoder/OpenClaw) wurde im selben Arbeitspaket bereinigt; `AGENTS.md` und `config.env.example` enthalten keine Delegationspflicht. Offen bleiben nur das leere Verzeichnis `docs/integrations/` (Überbleibsel ohne Datei, von Git nicht getrackt) und der [Phase-4-Bericht](docs/reviews/V0_0_6_PHASE4_REPORT.md), der historisch den ursprünglichen Umfang mit Skills und Instructions beschreibt. Der neue Test `TestServerInstructionsCarryNoDelegationRule` hält leere Server-Instructions fest. Kein Commit, kein Push, keine NAS-/Netzaufrufe.

**15.12.2026 · Aktive Delegationsstrategie bereinigt (lokal, nicht produktiv).** Die verbindliche Delegationsregel liegt ausschließlich manuell in den persönlichen Einstellungen von ChatGPT und Codex; nur diese beiden Clients sollen Worker MCP aktiv nutzen. Entfernt: Delegationsabschnitte in globalem Codex-`AGENTS.md`, Worker- und CK-`AGENTS.md`, Worker-Delegation-Skills samt kanonischer Datei sowie MCP-Server-Instructions in Worker und CK; `~/.dsh/AGENTS.md` und `~/.agents/AGENTS.md` enthielten nur die Regel und wurden entfernt. MCP-Tool-Beschreibungen behalten sachliche Nutzungshinweise, Sicherheitsregeln, Parameter und Hinweise zur Ergebnisvalidierung, ohne bedingte Pflichtdelegation. [DELEGATION.md](docs/DELEGATION.md) aktualisiert; die A–E-Ergebnisse bleiben erhalten. Andere Agentenregeln, Skills und persönliche Einstellungen unverändert; keine Änderungen an Routing, Provider-Integration, Ledger, Verwaltungs-API oder Sicherheitsarchitektur; kein Deployment, kein Push, keine NAS-Arbeiten.

**15.12.2026 · Delegationsstrategie auf bedingte Pflichtdelegation umgestellt (lokal, nicht produktiv).** Praktische Tests mit dem produktiven Worker MCP v0.0.5: A (freiwillige Delegation) und B (bevorzugte Delegation) lösten keinen Aufruf aus; C (explizit vorgeschriebene Delegation), D (bedingte Pflichtdelegation mit selbstständiger Teilaufgabenauswahl) und E (dieselbe bedingte Pflichtdelegation als dauerhafte ChatGPT Custom Instruction, ohne Worker-Erwähnung im Arbeitsauftrag) waren erfolgreich. Das ist der erste qualitative Akzeptanznachweis, kein Nachweis tatsächlicher Token- oder Credit-Einsparungen. Konsistent aktualisiert: globales Codex-`AGENTS.md`, Worker-Skill samt Codex- und Qoder-Kopien, Worker- und CK-`AGENTS.md`, MCP-Tool-Beschreibungen und Server-Instructions in Worker und CK, [DELEGATION.md](docs/DELEGATION.md) sowie die unterstützten globalen DSH-Regeln `~/.dsh/AGENTS.md` und `~/.agents/AGENTS.md`. Windows-Go-Suite und CK-Offline-Suite (661 bestanden, 3 übersprungen) sind grün. Keine Änderung an Routing, Ledger, Verwaltungs-API oder Sicherheitsarchitektur; kein Deployment, kein Push, kein NAS-Zugriff, keine zusätzlichen kostenpflichtigen Aufrufe.

**14.12.2026 · v0.0.6 Phase 1 im Arbeitszweig abgeschlossen (nicht produktiv).** Capability-Vertrag, Behandlung von Basalts mehrdeutigem `stop` (leere Antwort → Abschneiden; nutzbare Antwort bleibt `status: ok` mit ausdrücklicher Unsicherheit), Modell-Allowlisten für wechselnde Engines mit modellspezifischer Kontextgrenze, deterministischer Routen-Pool mit Hintergrundproben, Fail-fast und Pool-Sperren. Windows-Suite 20 Pakete / 338 Tests grün; Race-Suite im lokalen Linux-Docker-Testcontainer grün — ein reales Datenrennen in der Pool-Auswahl wurde dabei gefunden und behoben. Umfang und Messstände im [Phase-1-Bericht](docs/reviews/V0_0_6_PHASE1_REPORT.md). Zusätzlich ist die [Roadmap](../ROADMAP.md) verbindlich um die aktive Delegationsstrategie und die Phasen 2 (Cloud-Provider), 3 (Verwaltungs-API) und 4 (Integration und Gesamtqualifikation) erweitert; Strategie und Messplan in [Delegationsstrategie](docs/DELEGATION.md). Befund: `worker_execute` wird trotz Funktion kaum genutzt — Verfügbarkeit allein erzeugt keine Nutzung. Kein produktives Deployment, kein Push; das künftige v0.0.6-Deployment wird der erste reguläre Praxistest der zentralen NAS-Verwaltung.

**15.12.2026 · v0.0.6 Phase 4 abgeschlossen, v0.0.6 im Arbeitszweig vollständig (nicht produktiv).** Aktive Delegationsstrategie umgesetzt: `worker_execute` trägt Einsatzempfehlung, Auftragsform, Capability-Parameter und Ergebnisbehandlung in der Beschreibung; Server-Instructions mit Entscheidungsregel, einmaligem Verfügbarkeits-Precheck, Verantwortungstrennung und Cloud-Gate am Worker und am CK-Gateway; Skills `worker-delegation` für Codex und Qoder installiert (kanonisch im Repository); globale `~/.codex/AGENTS.md` und Projekt-`AGENTS.md` aktualisiert; nur nachgewiesene Client-Mechanismen behauptet. Messung: JSONL-Aufzeichnungsformat mit ausdrücklicher Unbekannt-Markierung und Auswerter `tools/ab`; Worker-Gegenwerte aus dem Ledger. Keine Master-Einsparung aus Worker-Tokenzahlen allein; der A/B-Pilot braucht eine separate Betreiberfreigabe. Stand: Phase-4-Commits in beiden Repositories (Hashes im [Phase-4-Bericht](docs/reviews/V0_0_6_PHASE4_REPORT.md)); Windows-Suite 23 Pakete / 381 Tests grün, CK-Suite 648 bestanden / 3 übersprungen, beide inklusive neuer Festnageltests. Umfang, Client-Matrix und Grenzen im [Phase-4-Bericht](docs/reviews/V0_0_6_PHASE4_REPORT.md); Abnahme von ChatGPT und Codex erst nach dem Deployment ([Plan](docs/reviews/V0_0_6_PHASE4_ACCEPTANCE_PLAN.md)). Kein produktives Deployment, kein Push, keine NAS-Arbeiten, keine kostenpflichtigen Live-Tests. Die damaligen Skills und Server-Instructions sind durch die Bereinigung vom 15.12.2026 entfernt; maßgeblich sind die neueren Einträge oben.

**13.12.2026 · v0.0.4 erfolgreich integriert und funktional qualifiziert.** Die erste produktive Delegation aus ChatGPT über CK MCP an Worker MCP und Basalt war erfolgreich. Der Ledger bestätigt für den ersten ChatGPT-Auftrag genau einen lokalen Versuch mit `Qwen3.8-Flash-Next NVIDIA-NVFP4`, 216 Eingabe- und 2.000 Ausgabetokens, 14.309 ms und 0 USD ohne Cloud-Fallback. Laut Betreiber bestanden alle 14 Java-17-Testfälle. Die Begründung endete am Ausgabelimit. Der erneute Root-Abgleich bleibt offen. **Beide Worker-Client-Tokens vor dem 12. Januar 2027 rotieren.** [Wartungsablauf](DEPLOYMENT.md#betrieb-nach-abschluss-von-v004). [Betriebsnachweis](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt).

## Historischer Stand vor der Installation

| Merkmal | Wert |
| --- | --- |
| Lesende Prüfung | Ports der NAS, CK-MCP-Bindung im LAN und extern, OAuth-Metadaten und Resource-URL des CK MCP, Zertifikats-SANs, Wildcard-DNS, NAT-Loopback über 443, Windows-Firewall-Profil der LAN-Verbindung, Engine-Bindung auf `127.0.0.1:8080` — Befunde in [Deployment](DEPLOYMENT.md) |
| URL | keine eigene Herkunftsadresse und keine eigene Reverse-Proxy-Regel (Entscheidung vom 13.12.2026, Zugriff nur über CK MCP); Grund: die CK-Regel belegt die ganze Basisadresse, eine pfadbasierte Regel würde um Pfad, Resource-URL und `/.well-known` streiten. Container-Veröffentlichung bleibt `127.0.0.1:18082`, kein LAN-Listener, keine neue Portfreigabe, kein neues Zertifikat |
| Inferenzzugang | Engines bleiben unverändert; Weiterleitung auf eine LAN-Adresse des PCs, Firewall-Einlass nur für die Quelladresse der NAS, Klartext-HTTP im LAN als ausdrücklich dokumentierte Akzeptanz, PC-Neustart als Pflichtprüfung |
| Authentifizierung | eigene statische Bearer-Tokens, auch im LAN; kein CK-MCP-Secret im Worker, kein CK-MCP-OAuth im Worker |
| Gemeinsamer Zugang | Variante B, freigegeben am 13.12.2026: CK MCP wird interner MCP-Client des Workers über das dedizierte Netz `ck-worker-internal`, mit eigenem Worker-Klienten und dem einzigen Scope `worker:execute`. ChatGPT bleibt an CK MCP angebunden; keine neue öffentliche Adresse, keine zweite Reverse-Proxy-Regel, kein zweiter Port. Die CK-Erweiterung ist im CK-MCP-Repository umgesetzt, die Prüfung dort läuft mit 518 Bestand und 3 Auslässen; zwei Container auf dem gemeinsamen Netz haben den internen Aufruf, den Duplikatsschutz über beide Dienste, die Abweisung am unauthentifizierten Zuhörer und den unveränderten CK-Betrieb bei Worker-Ausfall gemessen |
| Abrechnung | CK MCP ruft als ein Worker-Klient: die Aufträge laufen unter diesem Klienten, nicht je OAuth-Nutzer. Für den persönlichen Betrieb angenommen, mietbare Trennung wäre eine eigene Stufe |
| Zugang zur NAS | SSH ist aktiv, auf einem Nicht-Standard-Port (Wert in der lokalen Konfiguration des Betreibers, nicht in Git) und darf nach dem Deployment nicht deaktiviert werden. Der erste Prüfversuch nur auf 22 und 2222 führte zu der falschen Annahme, der Dienst sei deaktiviert; berichtigt am 13.12.2026. Der temporäre Deployment-Schlüssel wird nach Abschluss entfernt, der Dienst bleibt |
| Freigaben | Betreiber hat am 13.12.2026 freigegeben: öffentliches Repository `kaichri/worker-mcp` samt Push nach Prüfung der gesamten Historie, Zugang ausschließlich über CK MCP — die zuvor freigegebene eigene Herkunftsadresse über Port 443 samt Regel ist widerrufen, interne Bindung 18082, Windows-Weiterleitung 18080 auf `127.0.0.1:8080`, Firewall-Einlass nur für die NAS-Adresse, Klartext-HTTP im LAN vorläufig für synthetische und unkritische Testdaten; zusätzlich CK MCP als Gateway einschließlich des einmaligen kontrollierten CK-MCP-Neubaus |
| Damals offen | NAS-Installation, Gateway-Abnahme und ChatGPT-Delegation sind inzwischen erfolgt. Maya und OAuth im Worker selbst bleiben gesonderte Schritte. |

Die Übergaben zu v0.0.1, v0.0.2 und v0.0.3 bleiben als Stand dieser Stufen gültig.

## Übergabe v0.0.3

**13.12.2026 · STOP nach Qualifikation von v0.0.3.** Stand: `86f85b7` (unabhängige Nachprüfung zu v0.0.2, unverändert gesichert), `afc15c8` (lokale Modellintegration) und `6443fa4` (Berichte und Dokumentation). Umfang, Messstände und Grenzen im [Implementierungsbericht v0.0.3](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md).

| Merkmal | Wert |
| --- | --- |
| Umfang | Neuer Provider `local` mit `/v1/models` und `/v1/chat/completions`, ein statischer Endpunkt je Instanz, Konfiguration über `WORKER_LOCAL_*`, Verdrahtung in `cmd/worker-mcp`. Qoder-Route unverändert deaktiviert, OpenRouter unverändert |
| Abrechnung | Keine Providermessung (`QuotaState.NoMetering`), deklarierte Null mit Quelle `local`, keine Reservierungszeile, Monatsbindung unberührt, Unsicherheit mit jedem Auftrag |
| Sicherheit | Endpunktursprung gepinnt, keine Weiterleitung, kein Proxy, Adressprüfung vor dem Verbindungsaufbau, Metadaten-Range in jeder Konfiguration gesperrt, Weigerung gilt als nachweislich unversendet |
| Offline | gofmt und vet ohne Befund; Windows: 19 Pakete, 648 bestandene Prüfungen, 5 übersprungen (nur Unix); Linux-Container: 655 bestanden, 0 übersprungen; Race-Stufe ohne Warnung |
| Live | Eine synthetische Delegation über `worker_execute` an Basalt, nativ unter Windows: `bereit`, 1508 ms, 96 Eingabe- und 41 Ausgabetoken, `cost_usd=0`, Ledger `requests=1`, `attempts_booked=1`, `integrity=ok` |
| Gefunden | Reasoning-Engine antwortet mit `content: null` bei erschöpftem Ausgabebudget (jetzt als Abschneiden gemeldet); Absicherungsweigerung meldete `Sent: true` und ließ die Reservierung ungeklärt (jetzt `Sent: false`); ein zusätzlicher Diagnose-`POST` mit zwei Token war dafür nötig |
| Offen | Maya-Qualifikation einschließlich `reasoning_effort`, Container-Reichweite auf den Wirt, zweite gleichzeitige Engine, Empfehlung für Ausgabetoken bei Reasoning-Modellen, unabhängige Nachprüfung |

Seit diesem Stand: kein abrechenbarer Aufruf, kein Lesen von Zugangsdaten, kein produktives Deployment, kein Git-Push, keine NAS-, Firewall- oder Routeränderung, keine GPU-Verwaltung, keine automatische Modellumschaltung. Die Qoder-Route bleibt deaktiviert; die dort offenen Punkte unverändert. Die nachstehende Übergabe zu v0.0.1 und v0.0.2 bleibt als Stand dieser Stufen gültig.

**13.12.2026 · STOP nach abgeschlossener Offline-Qualifikation der Container-Isolation.** Stand: `ee1a40b` (unabhängiger DeepSeek-Review, unverändert), `71ed02e` (Review-Remediation), `5851c37` (Adapter über internen UDS-Kontrollkanal), `d42dbfc` (Adaptercontainer, Compose-Isolation, Qualifikationsskript), `e40780d` (Abbruchprüfung gehärtet, Qualifikation zu Ende geführt), `aef78cf` (Datenrennen im Adapter und unbeständige Abschaltprüfung) und dieser Commit (Berichte und Übergabe). Die Offline-Qualifikation ist abgeschlossen: 193 von 193 Prüfungen bestanden. Seit Messschritt 3 kein weiterer abrechenbarer Aufruf, kein produktives Deployment, kein Git-Push, keine NAS- oder Netzwerkänderung, keine Implementierung von v0.0.3. Die Qoder-Route bleibt deaktiviert. Berichte: [Remediation](docs/reviews/V0_0_2_REMEDIATION_REPORT.md) und [Isolation](docs/reviews/V0_0_2_ISOLATION_REPORT.md). Die offenen Punkte stehen im Abschnitt „Offen“.

## Stand nach der Adapterqualifikation

Vollständig im [Implementierungs- und Qualifikationsbericht](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md), Negativtests in [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md).

| Merkmal | Wert |
| --- | --- |
| Umfang | Qoder-Adapter mit Mock-Prozessen, Credits als eigene Einheit im Vertrag, in Policy, Konfiguration, Ledger (SchemaVersion 2) und Execute; OpenRouter unverändert |
| Vertrag | `CreditUsage`, `CreditEstimate`, `Usage.Credits`, `Estimate.Credits`, `QuotaState.RemainingNanoCredits`; neu `PROVIDER_MODEL_MISMATCH`, `PROVIDER_QUOTA_UNVERIFIED`, `PROVIDER_UNEXPECTED_ACTION` |
| Adapter | ein Prozess je Auftrag, nur dokumentierte Flags, 14 feste Umgebungseinträge, Token nur in der Umgebung, Auftragsverzeichnis je Auftrag, deny by default, Warten auf das reguläre Prozessende |
| Tests | 377 Ausführungen: lokal 373 bestanden, 4 unix-spezifisch übersprungen, 0 fehlgeschlagen; im Linux-Test-Image 377 bestanden, 0 übersprungen |
| Race | `go test -race ./...` im Container ohne Warnung; lokal nicht ausgeführt, da kein C-Toolchain vorhanden ist |
| Sicherheit | `govulncheck` v1.11.0, DB 2026-12-11, ohne Befund |
| Gefunden und behoben | Data Race und Überlebensrisiko eines Prozesses beim Abschalten während des Starts; Wiederholung eines verbuchten, fehlgeschlagenen Creditauftrags als „in Arbeit“ |
| Nicht erzwungen | Sicherheitsgrenzen für den Qoder-Prozess: er erbt UID, Dateisystem und Netzwerk-Namespace des Core. Ein isolierter Adaptercontainer ist erforderlich und nicht implementiert |
| Freigaben | Aus Messschritt 4 ist nur A-offline (A1–A4, A9–A11) offline ausführbar; A-container (A5–A8, A12) sowie Stufe B und C erfordern den Adaptercontainer. Jeder abrechenbare Aufruf ist einzeln freizugeben |

Überholt: Die Zeilen „Nicht erzwungen“ und „Freigaben“ beschreiben den Stand vor `d42dbfc`; der isolierte Adaptercontainer ist seit `d42dbfc` implementiert. Die Zeilen „Tests“ und „Race“ gelten für denselben früheren Stand: Der Race-Lauf ist seit `aef78cf` erneut ausgeführt (ohne Warnung), und die aktuelle Prüfzahl steht im folgenden Abschnitt.

## Stand nach der Container-Isolation

Der Adapter läuft als zweiter Container `worker-mcp-qoder` im selben Compose-Projekt. Nur der Core veröffentlicht einen Port, der Adapter hat keinen, hängt an einem internen Netz ohne Ausweg, nutzt eigene Secret-Pfade (`secrets`, `secrets.shared`, `secrets.qoder`), läuft als UID und GID 10001 mit schreibgeschütztem Rootfs, `cap_drop ALL`, `no-new-privileges`, `pids_limit 128` und `mem_limit 768m`. Das Compose-Profil `qoder` hält die Standardbereitstellung unverändert. Der Kontrollkanal bleibt der Unix-Domain-Socket im gemeinsamen Socket-Volume. Ausgeführt und gemessen ist das im [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md), die Review-Korrekturen im [Remediation-Bericht](docs/reviews/V0_0_2_REMEDIATION_REPORT.md).

Die Offline-Qualifikation erfolgte ausschließlich mit Mock-Prozessen und lokalen Testendpunkten, ohne abrechenbaren Aufruf und ohne produktive Zugangsdaten.

| Lauf | Prüfungen | bestanden | fehlgeschlagen | Stand |
| --- | --- | --- | --- | --- |
| Lauf 2 | 179 | 171 | 8 | Erwartungen korrigiert, Ursache zugeordnet |
| Lauf 3 | 174 | 174 | 0 | nach 174 Prüfungen aus Budgetgründen abgebrochen |
| Lauf 4 | 186 | 185 | 1 | Abbruch im Core gemessen, Abschnitt neu gefasst |
| Lauf 5 | 193 | 193 | 0 | vollständig, selbst aufräumend, Exit 0 |
| Lauf 6 | 193 | 193 | 0 | wie Lauf 5, auf dem Stand nach `aef78cf` |

Belegt: Containerform des Adapters, Kontrollkanal mit 401, 404, 405, 400 und 409, Negativmodi der Mock-Laufzeit, Abrechnungszustände, Prompt weder in `argv` noch in der Umgebung, Sonden auf Core-Datenbank, Token, OpenRouter-Schlüssel und Docker-Socket, blockiertes DNS und TCP, Sitzungs- und Diagnosedateien nur im Auftragsverzeichnis, Neustart und Duplikatschutz, Ausfall mit `PROVIDER_UNAVAILABLE` und Erholung nach `docker start`, Abbruch auf dem Kontrollkanal mit `PROVIDER_CANCELLED` nach 2004 ms bei 20000 ms Frist.

Nicht belegt: automatischer Neustart nach unerwartetem Prozessabbruch, jede Aussage über die echte Qoder-Laufzeit, ein erzwungener Egress auf ein freigegebenes Ziel. Der Core gibt einen Client-Abbruch nicht weiter und läuft bis an die gesetzte Grenze; gemessen und als offene Entscheidung geführt (Punkt 25).

## Stand nach Messschritt 3

1. **Code.** Der unabhängige [DeepSeek-Review](docs/reviews/V0_0_1_DEEPSEEK_REVIEW.md) ist unverändert in Commit `ecd4674` gesichert. Die Korrekturen liegen in Commit `c12f4f4`; Bericht und Betriebsdokumente in `952ec89`. Die gezielte [Nachprüfung](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) ist unverändert gesichert. Seit dem Aufruf wurde ausschließlich Dokumentation geändert.
2. **Befunde.** H-1, H-2, M-1 bis M-4 und L-1 bis L-8 sind behoben und in der Nachprüfung unabhängig als geschlossen bestätigt. L-9 ist begründet verschoben, L-10 teilweise. N-1 (`verify` und `blocks` mit schreibgeschütztem Mount) ist korrigiert und mit isoliertem Testvolume geprüft.
3. **Prüfung.** Format, Analyse, 124 Testfunktionen mit 218 ausgeführten Tests, frischer Linux-Race-Lauf, `govulncheck` ohne Befund, zwei saubere Builds mit identischem Binary, Containerbetrieb, Protokoll, Codex-Protokoll, Ratengrenzen, Absturzwiederherstellung, Duplikatschutz sowie Sicherung und Restore sind lokal geprüft und im [Remediation-Bericht](docs/reviews/V0_0_1_REMEDIATION_REPORT.md) mit gemessenen Werten festgehalten. Für die erste Delegation wurde keine erneute Testqualifikation durchgeführt, da ausschließlich Dokumentation geändert wurde.
4. **Erste echte Delegation.** Durchgeführt und vollständig gemessen, siehe [Ergebnisse](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md). Ein Auftrag, ein Versuch, kein Retry, kein Fallback, kein direkter OpenRouter-Aufruf.
5. **Aufbewahrung.** Für die lokale Entwicklungsdatenbank gilt eine manuelle Regel: eigene Instanz, nur `synthetic` oder schriftlich `approved`, Ergebnisdaten höchstens 30 Tage, keine Einzelzeilen löschen, ungeklärte Buchungen bleiben. Siehe [Sicherheit](SECURITY.md). Ein Löschmechanismus existiert nicht; eine produktive Aufbewahrungsgarantie wird nicht ausgesprochen.
6. **Nicht geprüft.** Kein TLS- und Proxy-Pfad, kein zweites LAN-Gerät, keine Zielhardware, keine 24-Stunden-Beobachtung, keine Restore-Probe auf der NAS, kein Dauerbetrieb.

## Erste echte Delegation in Kürze

| Merkmal | Wert |
| --- | --- |
| Auftrag | `request_id=live-1`, `data_class=synthetic`, `cloud_allowed=true`, Budget 0,01 USD |
| Modell / Endpunkt | `deepseek/deepseek-v4-flash` über `azure`, ZDR, `safety_retention: false`, keine Fallbacks |
| Tokens | 133 Input, 88 Output |
| Kosten | 0,00007721 USD gemeldet, 77 210 Nano-USD im Ledger gebucht, `cost_source=reported` |
| Laufzeit | 1435 ms im Ledger |
| Ledger | ein Versuch `booked`, keine offene Reservierung, keine Routensperre, `integrity=ok` |
| Fachliches Ergebnis | Test kompiliert, `go vet` ohne Befund, `go test` PASS, Mutationsprobe schlägt bei falscher Implementierung an |
| Nachbearbeitung | ein Zeichen: fehlendes abschließendes Zeilenende, deshalb `gofmt -l` |

Der Aufruf belegt die erste der drei Nachweise: erfolgreiche MCP-Inferenzdelegation. Er belegt nicht den Codex-Agententest (weiterhin mit Mock-Provider erbracht) und keine Astra-Token-Einsparung.

**Einschränkung Kostenabgleich.** Der Zähler des Testschlüssels und der Kontozähler zeigten nach dem Aufruf keine Veränderung, obwohl der Anbieter 0,00007721 USD gemeldet hat und das Ledger den Betrag gebucht hat. Der externe Abgleich ist damit über den Zähler nicht eindeutig; es wurde kein weiterer abrechenbarer Aufruf zur Klärung durchgeführt. Die Buchung bleibt als `booked` gebunden.

## Messschritt 2 von v0.0.2 in Kürze

Vollständig in [Messschritt 2](docs/poc/V0_0_2_STEP2_PINNING.md). Messschritt 1 ist unverändert in Commit `d41bab2` gesichert.

| Merkmal | Wert |
| --- | --- |
| Gepinnt | SDK 1.0.62, CLI 1.1.111, Basis-Image per Digest, Lockdatei und Tarball per sha256 |
| Testumgebung | `worker-poc:qoder-1062-v002`; zwei Builds mit identischem `/opt`-Baum (sha256 `4417a40f…`, 3579 Dateien) |
| Läufe | ausschließlich offline, `--network none`, Platzhalter-Token, kein Login, kein abrechenbarer Aufruf |
| Sicherheit | 13 Umgebungsnamen per `env -i`, keine verbotenen Namen, keine Sitzungsreste, Köder-MCP-Server nicht gestartet, Root-Dateisystem schreibgeschützt |
| Overhead | gehärtetes Flag-Set ohne messbaren Aufpreis (279 ms gegenüber 275 ms); rund 340 ms pro Lauf entfallen auf die SHA-256-Pinprüfung |
| SDK-Pfad | daemonbasiert, lehnt `dontAsk` ab, `close()` beendet den Daemon nicht; für Isolation pro Auftrag nicht geeignet |
| Empfehlung | CONDITIONAL GO für Messschritt 3, beschränkt auf den CLI-Pfad; NO-GO für SDK-Daemon-Pfad, NAS- und Netzwerkänderungen |

## Messschritt 3 von v0.0.2 in Kürze

Vollständig in [Messschritt 3](docs/poc/V0_0_2_STEP3_CLI_QUALIFICATION.md); bereinigte Messdaten in [V0_0_2_STEP3_RESULTS.json](docs/poc/V0_0_2_STEP3_RESULTS.json).

| Merkmal | Wert |
| --- | --- |
| Aufrufe | ein Katalog-Vorlauf (nicht abrechenbar) und genau ein Inferenzauftrag, kein Retry, kein Fallback |
| Modell | angefordert `Qwen3.8-Flash`; `init.model` = `Qwen3.8-Flash`, einziger `modelUsage`-Schlüssel `qfmodel` |
| Ergebnis | Exit 0, eine Runde, 0 Werkzeugaufrufe, 0 Berechtigungsverweigerungen, Antwort `{"sum":5}` |
| Credits | `0,02496357142857143` Credits gemeldet; Tokens nicht gemeldet; Kontingent headless nicht abrufbar; USD nicht verwendet |
| Laufzeit | Ergebnis nach 3,8 s, Prozessende nach 15,8 s; 12,0 s Nachlauf nach der Ergebnismeldung, Ursache ungeklärt |
| Ressourcen | 1,53 s CPU, RAM-Spitze rund 245 MB |
| Sicherheit erfüllt | keine Restprozesse, keine Auth-Payload, Arbeitsverzeichnis leer, Köder nicht übernommen, kein Token in Ausgaben oder Diagnosen, keine MCP-Server, keine Plugins |
| Sicherheit nicht erfüllt | Sitzungssegmente und `state.json` trotz `--no-session-persistence`; `init.tools` meldet vier Werkzeuge, dazu 5 Agenten, 19 Skills, 76 Slash-Kommandos; gebündeltes `security-scan`-Plugin mit Hooks-Definition entpackt und nach `HOME` schreibend; 194 Skill-Ressourcen im Konfigurationsverzeichnis; Telemetrieversuch protokolliert |
| Korrektur zu Schritt 2 | Die Aussagen zu fehlenden Sitzungsresten und zu den einzigen Schreibzielen galten nur für offline Läufe mit Platzhalter-Token |
| Empfehlung | GO für Adapterentwicklung mit Mock-Prozessen; CONDITIONAL GO für beaufsichtigten lokalen Adapterbetrieb und eng begrenztes Dogfooding; NO-GO für unbeaufsichtigten Dauerbetrieb und für die Synology |

## Offen

1. **Testschlüssel.** Der Schlüssel ist im OpenRouter-Dashboard zu widerrufen; die lokale Schlüsseldatei unter `D:\tmp\live\secrets` ist danach zu entfernen. Der Schlüssel läuft am 2026-12-14T00:10:00Z ohnehin ab und ist auf 0,10 USD begrenzt.
2. **Entwicklungsinstanz.** Das Volume `worker-mcp-dev-data` enthält den Beleg dieser Delegation. Es gilt die manuelle Regel aus [Sicherheit](SECURITY.md), höchstens 30 Tage; ein Löschen ist eine Betreiberentscheidung.
3. **NAS-Einsatz.** TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe mit Prüfsummen und Zeilenzahlen, Lastprofile, 24-Stunden-Beobachtung und Portkonfliktprüfung für 18082 stehen aus.
4. **LAN- und WAN-Erreichbarkeit.** Verbindliche Anforderung der produktiven Version, keine optionale Erweiterung: Worker MCP muss wie das bestehende CK MCP im LAN und von außen über HTTPS erreichbar sein. Vorgaben, Vorbereitungsschritt und Abnahmekriterien stehen in [Deployment](DEPLOYMENT.md), die Sicherheitsregeln in [Sicherheit](SECURITY.md). Vor der Umsetzung ist die tatsächlich vorhandene CK-MCP-Netzwerk-, Authentifizierungs- und Reverse-Proxy-Konfiguration unter `/volume1/NAS/docker/mcp-server` und im [Referenzrepository](https://github.com/kaichri/synology-mcp-server) zu analysieren. Bevorzugte Richtung mit Entscheidungsvorbehalt: einheitliche externe HTTPS-URL für LAN- und WAN-Clients über den Synology Reverse Proxy und Port 443 mit dem bestehenden NAT-Loopback-Konzept, einheitliche OAuth-Resource-URL und Token-Audience, kein zusätzlicher LAN-Port, sofern technisch nicht erforderlich, keine Beeinträchtigung bestehender NAS-Dienste. Es wurden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt; die lokale Qualifikation von v0.0.1 ist davon nicht betroffen.
5. **Sicherheitszielbetrieb.** OAuth-Zielbetrieb, Qoder-Profil mit Negativbeleg und die Retention für andere Datenklassen sind offen.
6. **Go-Patchstand.** 1.27.5 ist eingespielt und im Image gepinnt. Vor dem NAS-Einsatz ist `govulncheck` erneut auszuführen.
7. **Migrations-Test.** Erledigt für Schema 2: Upgrade von Schema 1, keine Wiederholung beim erneuten Öffnen, Backup und Restore mit Creditdaten sowie Wiederherstellung nach Abbruch sind geprüft. Ein Rollback auf Schema 1 ist nicht vorgesehen; vor einem Einsatz auf der NAS ist die Restore-Probe mit dem neuen Schema zu wiederholen.
8. **Qoder-Zugang.** In Messschritt 3 wurde ein PAT manuell durch den Betreiber bereitgestellt und ausschließlich per stdin an den Container übergeben; es wurde nicht gespeichert und erscheint nicht in Git, Protokollen oder Berichten. Das PAT ist nach Gebrauch zu widerrufen.
9. **Herstellerklärung.** Sieben konkrete Fragen zu automatisiertem PAT-Betrieb, Zusatz-Credits, Ausgabeverarbeitung, Headless-Authentifizierung, Daemon-Lebenszyklus, Zielhardware und Kontingentgrenzen stehen in [Messschritt 2](docs/poc/V0_0_2_STEP2_PINNING.md), Abschnitt 8. Ohne Antwort ist die Zulässigkeit nicht eindeutig festgestellt.
10. **Zielhardware.** Für 1.1.111 existiert kein Artefakt ohne AVX2; die DS423+ mit Intel J4125 ist ungeprüft. Gemessen wurde ausschließlich auf linux/amd64 mit AVX2.
11. **Werkzeug-, Agenten-, Skill- und Hook-Oberfläche.** Der authentifizierte Lauf meldet vier Werkzeuge, fünf Agenten, 19 Skills und 76 Slash-Kommandos und entpackt ein gebündeltes `security-scan`-Plugin mit Hooks-Definition. Eine Unterdrückung ist mit dem dokumentierten Flag-Set nicht belegt; der Negativbeleg gehört in Messschritt 4.
12. **Sitzungssegmente und Diagnosen.** Trotz `--no-session-persistence` entstehen Sitzungssegmente und `state.json` im Konfigurationsverzeichnis. Der Inhalt wurde nicht erfasst, die Promptleckprüfung ist gegenüber JSON-escapten Vorkommen blind. Aufbewahrungs- und Löschregel sind festzulegen; das Konfigurationsverzeichnis ist grundsätzlich als prompttragend zu behandeln.
13. **Nachlauf.** Der Prozess endet erst rund 12 s nach der strukturierten Ergebnismeldung; die Ursache ist ungeklärt und für das Zeitbudget eines Adapters einzuplanen.
14. **Statistik.** Die Zehn-Lauf-Statistik für Start, Discovery und Ende aus [v0.0.2](docs/V0_0_2.md) ist mit einem freigegebenen Aufruf nicht erzeugbar; es liegen nur Einzelwerte vor.
15. **Verbrauchsdaten.** Tokenverbrauch und Kontingent sind headless nicht ermittelbar; belastbar ist allein der gemeldete Creditwert.

### Offen aus der Container-Isolation

16. **Qualifikationslauf.** Erledigt: `scripts/container_isolation_check.sh` besteht mit 193 von 193 Prüfungen, einschließlich Ausfall, Wiederherstellung und Abbruch, zuletzt als Lauf 6 auf dem Stand nach `aef78cf`. Nach jeder Änderung am Adapter oder am Skript erneut ausführen. Die Abbruchprüfung war vorher falsch grün und ist gehärtet (`e40780d`).
17. **Automatischer Neustart.** `docker kill` ist eine Betreiberaktion und löst die Restart-Policy `unless-stopped` nicht aus (gemessen: `RestartCount` 0, Exit 137); ein Signal an die Init des Containers aus dessen eigenem PID-Namespace wird vom Kernel ignoriert. Der automatische Neustart nach unerwartetem Prozessabbruch ist damit nicht gemessen, die Wiederherstellung nach Betreiberkill ist vorgesehen, aber nicht bestätigt.
18. **Berichte und Betriebsdokumente.** Erledigt: [Remediation-Bericht](docs/reviews/V0_0_2_REMEDIATION_REPORT.md) und [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md) sind geschrieben; ARCHITECTURE.md, SECURITY.md, DEPLOYMENT.md, AGENTS.md, ROADMAP.md und [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md) sind auf den Stand der Zwei-Container-Topologie gebracht, einschließlich Secret-Pfaden, Migrationsgrenze von Schema 1 auf Schema 2, gemeinsamem Update und Rückstand sowie der reduzierten Live-Menge.
19. **Regression.** Ausgeführt: gofmt ohne Befund, go vet ohne Befund, `go test -count=1 ./...` mit 19 Paketen und 556 Prüfungen ohne Fehlschlag, `govulncheck` ohne Befund, Linux-Test-Bild einschließlich der fünf Unix-Prüfungen ohne Fehlschlag. Dabei sind ein fehlerhafter Test (Punkt 26) und ein Datenrennen im Adapter (Punkt 27) aufgefallen und in `aef78cf` behoben. Danach erneut ausgeführt: Race-Lauf ohne Warnung, Linux-Test-Bild ohne Fehlschlag, beide Produktbilder gebaut, `docker compose config` mit und ohne das Profil `qoder` gültig, Containerqualifikation mit 193 von 193 Prüfungen.
20. **Live-Testschritte.** Ausgearbeitet, nicht ausgeführt: L1 Basislauf, L2 Versuchung, L3 Abbruch, L4 falsches Token ohne Abrechnung, mit wörtlichen Prompts, Auftragsfeldern, erwarteten Werten, Abbruchkriterien und Restrisiko in [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md), Abschnitt 5. Ausführung erfordert eine eigene Freigabe je Aufruf.
21. **Egress der echten Route.** Das qualifizierte Netz ist ohne Egress; die echte Laufzeit benötigt api.qoder.sh. Ein durchsetzender Mechanismus für ein freigegebenes Ziel ist weder entworfen noch geprüft. Die Qoder-Route bleibt gesperrt.
22. **Reasoning-Stufe.** Der Adapter nimmt nur die konfigurierte Stufe `WORKER_QODER_EFFORT` an; der Handshake meldet die Liste aus `WORKER_QODER_EFFORTS`. Ob der Core aus dieser Liste wählt, ist vor den Live-Tests zu prüfen.
23. **`control_response`.** In Messschritt 3 wurde keine `control_response` beobachtet, weil der Prompt als Argument übergeben wurde; der Adapter verlangt sie nicht. Ob die gepinnte CLI im stream-json-stdin-Modus eine sendet, ist ein offenes Annahmekriterium des Live-Tests.
24. **Speichergrenze des Adapters.** `mem_limit 768m` ist eine Hypothese; die Adapterleistung mit der echten Laufzeit ist nicht gemessen.
25. **Abbruch im Core.** Der Core gibt einen Client-Abbruch nicht an einen laufenden Auftrag weiter: Die Bibliothek bindet die Verbindungstrennung nur ab Protokollversion 2026-07-28 an den Handler-Kontext, die Clients dieses Projekts handeln 2025-06-18. Gemessen: `PROVIDER_TIMEOUT` an der Ergebnisfrist, kein Restprozess, kein zweiter Laufzeitlauf. Der Adapter selbst bricht bei geschlossener Verbindung in rund zwei Sekunden ab (`PROVIDER_CANCELLED`). Offene Entscheidung: Bibliotheks- oder Protokollweg, ohne die Isolationsgrenzen zu ändern.
26. **Fehlerhafte Abschaltprüfung.** `TestFinishShutdownSettlesAnOrderThatWasAlreadySent` scheiterte im Linux-Lauf mit „no rows in result set“, weil sie den Versuch las, bevor die Zeile geschrieben war. Die Abfrage wartet jetzt auf die Zeile; zwanzig Wiederholungen lokal und der Linux-Lauf bestehen. Kein Fehler des Abschaltablaufs.
27. **Datenrennen im Adapter.** Der Race-Lauf meldete ein Rennen zwischen `Serve` (Schreiben von `srv`) und `Shutdown` (Lesen) in `internal/adapter`. Der HTTP-Server wird jetzt schon in `Listen` gebaut, `Serve` benutzt ihn nur. Der frühere Race-Nachweis aus der Adapterqualifikation galt einem Stand vor dieser Stelle und ist überholt.

## Nächste Schritte nach Freigabe

1. Testschlüssel widerrufen und lokale Schlüsseldatei entfernen.
2. Für weiteres lokales Dogfooding die Auflagen aus der [Empfehlung](docs/benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md) einhalten: beaufsichtigt, nur `synthetic` oder schriftlich `approved`, eigene Instanz, kein zweiter Versuch bei Fehlern, Kostenabgleich über die Kontoabrechnung.
3. TLS- und Proxy-Pfad, zweites LAN-Gerät und gesperrtes Netz prüfen.
4. Vor einem NAS-Einsatz die Schritte aus [Deployment](DEPLOYMENT.md) abarbeiten, einschließlich Restore-Probe nach [Runbook](docs/runbooks/RESTORE.md) und 24-Stunden-Beobachtung.
5. Vor der Netzkonfiguration die CK-MCP-Konfiguration analysieren und die [Netzabnahme](DEPLOYMENT.md) vollständig bestehen.
6. Für v0.0.2 sind die Messschritte 1, 2 und 3 aus [v0.0.2](docs/V0_0_2.md) abgeschlossen, der Adapter ist mit Mock-Prozessen qualifiziert und die Container-Isolation ist offline qualifiziert. In Messschritt 4 sind Stufe A und die Stufen C1 bis C4 und C6 offline ausgeführt; C5 und jede Aussage über die echte Laufzeit bleiben offen. Stufe B ist auf drei abrechenbare Aufrufe und einen nicht abrechenbaren reduziert und nicht ausgeführt.
7. Vor jeder Live-Freigabe der Qoder-Route: C5 mit benanntem, durchsetzendem Mechanismus und positivem Nachweis auf das freigegebene Ziel schließen, dann die vier Schritte aus [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md), Abschnitt 5, je einzeln freigegeben.

## Betreiberentscheidungen

- Umgang mit dem Volume `worker-mcp-dev-data` und den temporären Messartefakten unter `D:\tmp\live`
- Zeitpunkt des NAS-Einsatzes
- Externe MCP-URL (Hostname und Pfad), OAuth-Aussteller und Audience-Konzept sowie Reverse-Proxy-Regel für Worker MCP, konfliktfrei zum bestehenden CK MCP
- Umgang mit Retention und Löschpfad für andere Datenklassen
- Start der Qoder-Anbindung nach [v0.0.2](docs/V0_0_2.md), je Messschritt einzeln
- Widerruf des in Messschritt 3 verwendeten Qoder-PAT
- Freigabe von Messschritt 4 und Art der Bereitstellung des Qoder-Zugangs
- Entscheidung zum isolierten Qoder-Adaptercontainer: umgesetzt und offline qualifiziert; offen sind Egress-Konzept für die echte Route (C5), Ressourcengrenzen einschließlich 768 MiB, die gleiche UID beider Container, der Umgang mit dem Client-Abbruch im Core (Punkt 25) und der Zeitpunkt der Produktivsetzung
- Entscheidung zum Budgetvorschlag für Stufe B aus [Messschritt 4](docs/poc/V0_0_2_STEP4_TEST_PLAN.md), Abschnitt 8
- Zeitpunkt und Inhalt der Herstelleranfrage aus [Messschritt 2](docs/poc/V0_0_2_STEP2_PINNING.md), Abschnitt 8

Keine Entscheidung wird durch diesen Stand vorweggenommen. Testzugänge sind nach Gebrauch beim Betreiber zu widerrufen. Kein Zugriff auf produktives CK MCP. Die Regeln aus [Sicherheit](SECURITY.md) und [Arbeitsregeln](AGENTS.md) gelten unverändert.
