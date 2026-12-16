# Änderungsgeschichte

Alle nennenswerten Änderungen an Worker MCP, neueste zuerst. Die Spalte „Dienststand“
ist der Stand auf der DS423+, nicht der Stand im Arbeitszweig. Detailnachweise stehen in
den verlinkten Berichten; Zahlen sind nur dort vermerkt, wo sie gemessen wurden.

## v0.0.6 — produktiv gesetzt und MVP-abgenommen (16.12.2026)

**Produktivstand.** Worker MCP `919caec` wurde aus dem Commit gebaut (NAS-Image
`sha256:4327f31eb2afc008c2956a74b4dde701461ea25c6bdf157186e4bc49934f8d49`,
Container `c865f71a…`, healthy, 0 Restarts); CK MCP `d455e6d` läuft als
NAS-Image `sha256:b36e313a…` (Container `60e03cc9…`, healthy, OAuth
`[401,200,200]`). Die NAS-Verwaltung wurde mit Update `b08c5579…` (Commit
`d5ada50`) aktualisiert; `integrity/qualified=true`, `pending=null`. OpenClaw
blieb unverändert.

**Provider und Betrieb.** Aktiv sind `qwen` (Basalt, Priorität 10) und `glm`
(Project Maya, Priorität 10) sowie `openrouter` (Priorität 20, fester Pin
`deepseek/deepseek-v4.1-flash-1214` über `deepinfra`, ZDR). Qoder ist
deaktiviert. Budgets: 0,05 USD pro Request, 10 USD Monat; OpenRouter-Key-Limit
20 USD mit täglichem Reset. Admin-/Precheck-Freischaltung bleibt aus.

**Minimalabnahme.** ChatGPT→CK→Worker: Qwen lieferte `QWEN_OK`, GLM `GLM_OK`
(jeweils ein Versuch, 0 USD); der Wechsel Qwen→GLM erfolgte ohne Worker-/CK-
Neustart. OpenRouter lieferte `CLOUD_OK` (`status=ok`, `complete`, DeepInfra,
1 Versuch, `cost_usd=0.000014308`, OpenRouter-Usage-Delta identisch). Ein
Auftrag mit `cloud_allowed=false` ohne lokale Modelle wurde mit
`NO_ELIGIBLE_MODEL`/`not_sent`/0 Versuchen kontrolliert abgelehnt. Keine
Doppelabrechnung oder Ersatzinferenz; Ledger `completed 18`, `failed 9`,
`attempts booked 24 / released 3`, `reservations booked 2` (Monats-/Request-
Fenster des einen Cloud-Auftrags). Codex-Abnahme ist mangels Credits
ausstehend.

**Bekannte Einschränkungen.** Lokale Antworten sind wegen der konservativen
`stop`-Semantik formal `OUTPUT_UNCONFIRMED` (Inhalt korrekt); der OpenRouter-
Modell-Pin ist fest; Qoder und administrative ChatGPT-Steuerung bleiben
deaktiviert; eine reale Codex-Credit-Einsparung ist nicht nachgewiesen;
befristete CK-Sicherheitsrisikoakzeptanz (47 HIGH/0 CRITICAL/0 Secrets im
NAS-Image, kein neues HIGH gegenüber der lokalen Referenz) und die
Token-Rotation vor dem 12.01.2027 bleiben dokumentierte Betriebspunkte.
[DEPLOYMENT.md](DEPLOYMENT.md) · [HANDOFF.md](HANDOFF.md) · [ROADMAP.md](ROADMAP.md)

## v0.0.6 Endkandidat — freie Provider-Reihenfolge und Laufzeitsteuerung (historischer Arbeitszweigstand vor Produktivsetzung, 16.12.2026)

Historischer Zwischenstand; produktiv gesetzt und abgenommen ist der Stand im
Abschnitt oben. [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md);
[Admin-Aktivierung](docs/reviews/V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md);
[Provider-Order-Qualifikation](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md);
[Abschlussbericht](docs/reviews/V0_0_6_FINAL_COMPLETION_REPORT.md).
Endkandidat Worker `919caec` (Image `sha256:e39c0aac…`, Config-Digest
`sha256:f08c7960…`, Payload `2ae11011…`/98 Dateien, Dockerfile `05ea2026…`
unverändert, Labels `revision=919caec…`, `version=git-919caec2b692`,
`worker-mcp.ledger-downgrade=3-to-2`); CK unverändert `d455e6d`/`834087b4…`.
Der bisherige Worker-Kandidat `ec4abac`/`ba361dbb…` ist überholt.

**Freie Provider-Reihenfolge.** Die harte Lokal-vor-Cloud-Stufe in
`SelectOrder`/`Suitability` ist entfernt; lokale, OpenRouter- und Qoder-Routen
bilden eine Kandidatenliste, sortiert nach `PRIORITY` aufsteigend, `COST_RANK`
aufsteigend, Qualität absteigend und Name. Im Loader gelten ohne explizite
`WORKER_ROUTE_<NAME>_PRIORITY` die Standardprioritäten lokal 10, OpenRouter 20,
Qoder 30; jede explizite Priorität überschreibt sie frei, Cloud-first ist reine
Konfiguration. Cloud-Gates (`ENABLED=true` + `POOL=true`, `cloud_allowed=true`,
explizite `data_class`), Budget/Kontingent, Capability-Filter, Blöcke und
`operator_release` bleiben unverändert; höhere Priorität umgeht
`cloud_allowed=false` nie. Je Auftrag genau eine Auswahl vor dem Dispatch; keine
Ersatzinferenz, kein Retry und keine Doppelbuchung nach erfolgtem oder unklarem
Dispatch. `Suitability`, Precheck und Execute nutzen denselben Kandidatenraum
und dieselbe Sortierung.

**Laufzeitsteuerung.** Über die bestehende Admin-API (keine neuen Tools) sind
einzelne Routen zu deaktivieren/reaktivieren, alle Routen zu deaktivieren, aus
vollständig deaktiviertem Zustand zu reaktivieren und beliebige Reihenfolgen
inkl. Cloud-first zu setzen; dynamische Felder wirken ohne Neustart. Mit
gesetztem, beschreibbarem `WORKER_CONFIG_FILE` sind Änderungen über Neustart
persistent (`persisted:true`), sonst `persisted:false`. Bei allen Routen aus
bleiben MCP/Status/Admin funktionsfähig; `worker_execute` endet vor dem Dispatch
mit `NO_ELIGIBLE_MODEL`. Qoder bleibt im ersten Deployment aus; vorbestehendes
W-P2-8 (Qoder-Probe `unavailable` im echten Prozess) ist dokumentierte
Laufzeitgrenze, nicht Teil des Patches.

**Tests und Scan.** `go test ./...`: 23 Pakete ok, 2 ohne Tests, 0 Fehler. Neue
Pool-/Config-/Execute-Szenarien (Standard 10/20/30, OpenRouter→lokal→Qoder,
Qoder→OpenRouter→lokal, Cloud-first, Cloud-Gate ohne `cloud_allowed`, alle
Routen aus, Precheck/Execute-Konsistenz, kein Fallback/keine Doppelbuchung) sind
grün. Linux-Race-Suite (voller kanonischer Export `919caec`, Docker
`golang:1.27.5`, `--network none`): 23 Pakete ok, davon 2 ohne Tests;
526 Top-Level- + 470 Subtest-Prüfungen bestanden, 0 Fehler,
**0 Race-Warnungen** (47,36 s). Ungefilterter Trivy-Scan des neuen Images
`e39c0aac…`: **0 Vulnerabilities / 0 Secrets**; CycloneDX-SBOM 38 Komponenten;
Worker-Docker-Smoke 10/10. Der Docker-Downgrade-Test mit dem neuen Image ist
bestanden (Schema 3→2, Backup/Integrität, v0.0.5 liest Schema 2, `held` Exit 1
ohne Backup/Änderung); Ledger-/Downgrade-Code unverändert, 17/17-Proofs gelten
weiter. Laufzeitqualifikation über den echten Worker-Prozess und die bestehende
Admin-API: [Provider-Order-Qualifikation](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md)
— GREEN gegen `919caec` **23/23 Checks bestanden** (Exit 0, 8,6 s), RED gegen
`136a9c9` **14/23 mit 9 erwarteten Rot-Checks**; Loopback-Stubs, zwei echte
Neustarts, keine bezahlten Aufrufe.

**Admin und Abgrenzung.** Die administrative Freischaltung (ChatGPT
Admin-Read/Write, Codex nur Ausführung/Precheck) ist **vorbereitet, nicht
ausgeführt**; Admin-Write bleibt aus; Konfigurationsweg für CK-Secret-Mounts/Env
und OAuth-Admin-Grant-Fähigkeit des ChatGPT-Connectors sind offen. Keine
Aufweichung der OAuth-/Sicherheitsgrenzen. **Reduzierte Lieferung:**
Qoder-/OpenRouter-Live-Qualifikation und reale Codex-Credit-Einsparung sind
nicht geliefert; v0.0.5 bleibt produktiv, Deployment und reale Abnahme stehen
aus.

**Dokumentationskorrekturen (Final-Review §3.2).** In [DEPLOYMENT.md](DEPLOYMENT.md)
verbindlich zusammengeführt: H_w/H_prom_w ist Schema-2-Backup; fehlendes
Downgrade-Label überspringt die Wandlung (nur abweichender Labelwert bricht ab);
Backup prüft nur `sent`/`reserved` (separate lesende Ledger-Prüfung Pflicht);
Stage-0-Abnahme über Exit 0 + `nas status`; Precheck im ersten Deployment
`NOT_CONFIGURED`; Container-Labels erben vom Vorgänger; Evidenz-Staleness
(`555b4192…`, 62-stelliger Hash, überholter Snapshot). Die AP-E-/AP-D-Berichte
tragen klar markierte Addenda; die historischen Berichte bleiben erhalten.

## v0.0.6 Finale Remediation — Arbeitspaket E (Arbeitszweig, 16.12.2026)

Nicht produktiv gesetzt; [AP-E-Bericht](docs/reviews/V0_0_6_AP_E_REPORT.md).
Der tatsächliche Produktionsstand wurde ausschließlich lesend über die zentrale
NAS-Verwaltung erfasst (Worker `07063f3`/`5b412765…`, CK aktuell
`b5701f14…` mit unattraktivem Vorgänger `f03c96e5…`, Modellstatus
`unavailable`, Backup `3bd2ef92…`). Rezepte sind in aktuelle und archivierte
v0.0.5-Bindungen getrennt; CK trägt Revisionslabels; `status` weist installierte
Artefakthashes aus; `build`/`deploy`/`promote`/`rollback` verweigern veraltete
Verwaltung. Das einmalige NAS-Verwaltungsupdate `19d2c4e3…` (vorherige
Installation `492195ea…`) ist mit Backup, Integritätsbaseline und automatischem
Rückweg vorbereitet, aber **nicht ausgeführt**. Finale Images wurden aus
kanonischen LF-Git-Exporten gebaut: Worker `ec4abac` = `ba361dbb…`, CK
`d455e6d` = `834087b4…`; CK 16/16 App-Dateien bytegleich. Ungefilterte Scans:
Worker 0 HIGH/CRITICAL/Secrets; CK **48 HIGH** (47 aus Phase 5c + CVE-2026-91094
in `dpkg`), 0 CRITICAL, 0 Secrets, 0 Fixes. 81 NAS-Tests, 695 CK-Tests (3
Plattform-Skips), Worker-Go-Suite und Linux-Race-Suite, Docker-Smokes 26/26 und
10/10, Gateway-E2E 150/150, 17/17 Ledger-Proofs und 3/3 Rollback-Simulationen
grün. **GO für Arbeitspaket E; keine Produktionsfreigabe**: v0.0.5 bleibt
produktiv; NAS-Update, Betreiberfreigaben, Modellstatus `available`,
Risikoentscheidung zu den 48 ungepatchten HIGH und erneute Prüfung der
tatsächlich gebauten NAS-Images stehen aus. Kein Push, kein Deployment, keine
NAS-Schreiboperation, keine kostenpflichtigen Aufrufe; Arbeitspaket F nicht
begonnen.

## v0.0.6 Finale Remediation — Arbeitspakete A, B und C (Arbeitszweig, 15.12.2026)

Nicht produktiv gesetzt; [AP-A-Bericht](docs/reviews/V0_0_6_FINALE_REMEDIATION_REPORT.md),
[AP-B-Bericht](docs/reviews/V0_0_6_AP_B_REPORT.md),
[AP-C-Bericht](docs/reviews/V0_0_6_AP_C_REPORT.md),
[P2-Triage](docs/reviews/V0_0_6_FINALE_P2_TRIAGE.md). Strict feature freeze;
alle bekannten Worker-seitigen P1-Befunde W-P1-1..W-P1-8 sind geschlossen; der
Gesamtrelease v0.0.6 bleibt NO-GO.

**Arbeitspaket A — Audit, Revisionen, Fremdkonfiguration (W-P1-1..W-P1-3).**
Konfigurationsänderungen laufen als durabler Versuch mit eindeutiger
`attempt_id`, Absicht vor der ersten Zustandsänderung und Abschluss nach Datei
und Runtime; eine Start-Reconciliation löst offene Versuche gegen die Datei
auf. Die Dateirevision ist die Konkurrenzbasis und wird von Antwort, Audit,
`ConfigGet` und Status geteilt; fehlgeschlagene Versuche verbrauchen keine
Revision. Fremde Overrides werden vor der Übernahme klassifiziert; unbekannte,
Neustart- und Secret-Schlüssel werden verworfen und nicht persistiert.

**Arbeitspaket B — Profilqualität, Eignung, Outputlimits (W-P1-4..W-P1-6).**
`WORKER_PROFILE_QUALITY` wird im Routenmodus ausdrücklich abgelehnt
(`INVALID_FIELD`), statt still überschrieben zu werden; ein geerbter
Single-Provider-Override wird beim Start gezählt verworfen und vom nächsten
Apply bereinigt. Gepinnte und dynamische Eignung nutzen denselben Filter für
Qualität, Effort, Kontext, Outputlimit, Verfügbarkeit, Sperren und
Cloud-Autorisierung; die Kontextprüfung fragt den Adapter nach demselben
serialisierten Bedarf, den er vor dem Draht durchsetzt. Nach dem Dispatch wird
das konkrete Auftragslimit und das Routenlimit gegen die gemeldete
Output-Tokenzahl geprüft; fehlende Output-Usage führt zu
`result_status: unconfirmed` mit Draft statt `complete`, Vertragsverletzungen
nie zu `complete`. Gültige gemeldete Tokens und Kosten werden auch bei Fehler
oder Unconfirmed einmalig gebucht; negative Werte werden verworfen und nie
negativ gebucht. Kein Resend, keine Ersatzinferenz, keine Doppelbuchung.

**Arbeitspaket C — Worker History und wirtschaftliche A/B-Auswertung
(W-P1-7, W-P1-8).** `worker_history` scheitert nicht mehr an
`duration_ms IS NULL` offener (`reserved`/`sent`) und nach `Recover`
geschlossener (`released`/`held`) Versuche; unbekannte Dauer wird ausdrücklich
als `null` serialisiert, eine gemessene Dauer `0` bleibt `0`. Nullable-Felder
wurden geprüft, Filterung (inkl. `status=in_progress`) und Limit-Paginierung
funktionieren mit offenen Buchungen, die Ergebnis-Sperre und der
`request_id`/`client`-Vertrag gelten im Ledger; keine Schema- oder
Abrechnungsdatenänderung. Der A/B-Auswerter behauptet eine wirtschaftlich
gültige Einsparung je Metrik (Master-Tokens und Codex-Credits getrennt) nur bei
vollständigen vergleichbaren Paaren, bekannten Master-Werten, paarweise
akzeptierten Ergebnissen, bestandenem Qualitäts-Gate ohne Verschlechterung,
paarweise sinnvoller Delegation, positiver Nettoeinsparung und explizit sauberer
Integritäts-Evidenz (keine unautorisierten Cloud-Aufrufe, keine
Doppelbuchungen). Arithmetik, Vergleichbarkeit, Qualität, Integrität und
wirtschaftliche Gültigkeit werden getrennt ausgewiesen; negative Werte bleiben
sichtbar; Credits werden nie aus Tokens oder Worker-Werten abgeleitet.
Implementierung `06dfd65`; Qualifikation, unabhängige Gegenprüfungen und
Restgrenzen im [AP-C-Bericht](docs/reviews/V0_0_6_AP_C_REPORT.md). **GO für
Arbeitspaket C**; **Gesamtrelease v0.0.6 weiter NO-GO** (CK-/NAS-/Deployment-
Punkte, fehlende reale Credit-Messung, P2-Reste, ausstehender `-race`-Nachweis
des finalen Stands). Kein Push, kein Deployment, keine NAS-Arbeit, keine
kostenpflichtigen Aufrufe; Arbeitspaket D nicht begonnen.

**Arbeitspaket D — CK-Autorisierung und Gateway-Verträge (P0-2, P0-4, F8).**
CK-Implementierung `1a06517`, Folgekorrekturen `b5ef943` (Admin-Autorisierung vor
Write-Gate) und `3e84be1` (Timeout-Unwind-Klassifikation, Execute-Resend-Warnung),
CK-Dokumentation `deb59f5`; [AP-D-Bericht](docs/reviews/V0_0_6_AP_D_REPORT.md).
`worker_execute` füllt keine `data_class` mehr per Gateway-Default; eine
ausgelassene Klasse bleibt implizit und wird nicht als explizit an Worker MCP
gemeldet, explizite Cloud-Freigabe und Datenklasse werden unverändert übertragen,
die bisherige Replay-Identität bleibt erhalten. Administrative Worker-Tools
erfordern eigene, nicht beworbene OAuth-Scopes `mcp:admin:read`/`mcp:admin:write`,
die nur zusammen mit `mcp:read` ausgegeben werden; reguläre `mcp:read`/`mcp:write`-
Grants vermitteln keine Admin-Rechte, normale Master-Clients sehen nur
`worker_execute` und `worker_status` (Precheck). Admin-Read/-Write sind über Scope,
Token und Allowlist getrennt; Admin-Write bleibt standardmäßig deaktiviert und
braucht `WORKER_MCP_ALLOW_ADMIN_WRITE=true`. Die Identität stammt nur aus
verifizierten Claims; Grants desselben `(sub, client_id)` werden über ihre
tatsächliche Scope-Grenze bewertet (Restgrenze dokumentiert). P0-4(2) war auf dem
Ausgangsstand bereits behoben und wurde um den Timeout-Unwind-Randfall gehärtet.
Gateway-Verträge der neun Tool-Namen wurden gegen Worker `46d19aa` geprüft;
nullable `duration_ms`, `status=in_progress`, Fehlerklassifikation und Timeouts
passen. CK-Suite 685 Tests grün (3 Plattform-Skips), Docker-Smoke 26/26, E2E mit
echten Sockets 150/150 Prüfungen; unabhängige Gegenprüfungen: **GO**. **GO für
Arbeitspaket D**; **Gesamtrelease v0.0.6 bleibt NO-GO** (CK-/NAS-/Deployment-
Punkte, reale Cloud-/Qoder-Laufzeit, reale Codex-Credit-Messung, P2-Reste). Kein
Push, kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Aufrufe;
Arbeitspaket E nicht begonnen.

## v0.0.6 Phase 1 — Pool und Capability-Vertrag (Arbeitszweig, 14.12.2026)

Nicht produktiv gesetzt; [Phase-1-Bericht](docs/reviews/V0_0_6_PHASE1_REPORT.md).

**Generischer Provider-Capability-Vertrag.** Adapter können
Abschlussgründe mit Semantik (eindeutig oder mehrdeutig), Kontext- und
Ausgabegrenzen, Reasoning-Level und Usage-Felder bestätigt ausweisen; nicht
bestätigte Fähigkeiten erscheinen namentlich als unbekannt. Ein mehrdeutiges
`stop` (Basalt-Befund) lässt eine leere Antwort als Abschneiden statt als
leeres Ergebnis klassifizieren; nicht leere Antworten bleiben nutzbar
(`status: ok`, v0.0.5-kompatibel), tragen aber die ausdrückliche Unsicherheit,
dass ein Abbruch nicht ausgeschlossen ist. Routen ohne Vertrag behalten das
v0.0.5-Verhalten. Der lokale Adapter legt `stop` standardmäßig als mehrdeutig
aus.

**Dynamisches Routing über mehrere Endpunkte.** Neuer Routenmodus über
`WORKER_ROUTES`: mehrere lokale Endpunkte mit je eigenem Profil, Priorität,
Kostenrang und Qualität; die Auswahl ist eine deterministische Funktion aus
Auftrag und Pool-Snapshot (100 Wiederholungen im Test). Modell-Allowlisten
unterstützen wechselnde Engines am selben Endpoint, insbesondere Basalt und
Maya; die Probe wählt das geladene erlaubte Modell, die Inferenz prüft die
Antwort gegen die Allowliste. Im Allowlisten-Modus bindet der kleinere der
konfigurierten und des vom Katalog gemeldeten Kontexts. Hintergrundproben und
Fail-fast erkennen ausgeschaltete Rechner und gestoppte Engines; veraltete
„verfügbar“-Stände blockieren die Auswahl nicht, der Preflight des Auftrags
bricht vor dem Versand ab. Ledger-Routensperren werden im Pool beachtet und
nach der Freigabe wieder freigegeben. Cloud-Routen (OpenRouter, Qoder) sind im
Routenmodus erkennbar, aber nicht aktivierbar und niemals im dynamischen Pool.
Der v0.0.5-Einzelprovider bleibt als eine gepinnte Route erhalten und
unverändert. Die Race-Qualifikation lief im lokalen Linux-Docker-Testcontainer
(`-race`, alle 20 Pakete grün) und fand ein reales Datenrennen in der
Pool-Auswahl, das behoben ist.

## v0.0.5 — 13.12.2026

Dienststand nach dem Umschalten: Quelle `07063f3`, Image
`sha256:5b4127650ffa…`, produktiver Lauf `v005-20261213-184006-c3`. CK MCP gleichzeitig
auf Quelle `55fccc7`, Image `sha256:f03c96e5d00b…`. [Umschaltung und Rückweg](DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

**Phase 1 — Ergebnisvertrag.** `status: ok` verlangt ein vollständiges Ergebnis mit
bestätigtem Abschluss; `format: json` verlangt zusätzlich gültige Syntax. Unbrauchbare
Modellergebnisse erscheinen maschinenlesbar als `truncated`, `invalid` oder `unconfirmed`,
ohne Teiltext und mit `status: error`. `provider_dispatch` unterscheidet `not_sent`,
`possibly_sent`, `sent` und `unknown`. Berichteter Verbrauch bleibt verbucht, und dieselbe
Auftrags-ID löst bei einem verbuchten Ergebnis keinen zweiten Versuch aus.
[Ergebnisvertrag](README.md#ergebnisvertrag-ab-v005-phase-1) · Commit `d031b67`

**Phase 2 — Budgets und Reasoning.** Lokaler Standard ist 8.192 Gesamtausgabetokens,
Höchstwert 16.384, beides konfigurierbar; kleinere Budgets bleiben ausdrücklich wählbar.
Der Reasoning-Aufwand ist je Auftrag setzbar. CK übernimmt gültige Worker-Defaults aus der
Discovery, verhandelt kleinere Grenzen und lässt ausdrücklich gesetzte Werte unverändert
oder lehnt sie vor dem Versand ab. Ohne gültigen Schema-Default bleiben 2.000 Tokens und
60.000 ms als Rückfall innerhalb der bekannten Obergrenzen. Der Ledger-Fingerprint umfasst
die aufgelösten Werte; geänderte Werte unter derselben ID ergeben
`DUPLICATE_REQUEST_MISMATCH` ohne zweite Inferenz. Commits `dcc5609`, `07063f3`

**Abrechnung auf der lokalen Route.** Keine Providermessung und keine
USD-Kostenreservierung bei deklarierter Null. Token-, Kontext-, Zeit-, Größen- und
Ratenlimits bleiben wirksam; Cloud- und Credit-Grenzen sind unverändert.

**Qualifikation.** Gesamtreview ohne kritischen Befund gemeldet. Regression: 665 Go-Tests
und Subtests in 19 Paketen, 534 CK-Tests, `go vet` und CK-Schemaabgleich bestanden; fünf
Go- und drei CK-Prüfungen auf diesem Host plattformbedingt übersprungen. Isolierte
Laborsimulation mit Modellstubs für Wechsel und Rückbau, Nachweise zu 210/240/270 s
Fristkette, Duplikatsschutz über beide Dienste und `integrity_check=ok`.
[Gesamtreview](docs/reviews/V0_0_5_RELEASE_REVIEW.md) ·
[Paket- und Rückbauplan](docs/runbooks/V0_0_5_PACKAGES.md) ·
[Phase-2-Protokoll](docs/benchmarks/V0_0_5_PHASE2.md)

**Deployment.** Erstmals produktive Umschaltung über vorbereitete Pakete mit
Wiederherstellungsprobe, gesicherten Datenvolumes und erhaltenen Vorgängerimages. Beide
Container nach dem Wechsel `healthy`. Rückbau über die festgehaltenen Bilder
`worker-mcp:0.0.4` (`sha256:682279990e91…`) und `mcp-server-mcp-server:12543c426842`
(`sha256:e7c2b2f53316…`). Launcher, Nachweise und Rückbauanleitungen liegen dauerhaft
außerhalb der Repositories unter `D:\worker-ck-deployment\v0.0.5`.

**Clientprofil.** Für verwaltete Clients gilt konservativ 2.000 Ausgabetokens und
30 Sekunden als ausdrückliche Auftragsvorgabe; Budgets werden nie ausgelassen. Das größere
Worker-Fenster bleibt die bewusste Wahl für umfangreiche Aufträge.

**Offen nach dieser Stufe.** Basalts mehrdeutiger Abschlussgrund `stop` und der generische
Provider-Capability-Vertrag gehen in v0.0.6. Beide Worker-Client-Tokens vor dem
12. Januar 2027 rotieren.

## v0.0.4 — 13.12.2026

Erstes Synology-Deployment auf der DS423+: eigener Container im Dauerbetrieb, eigene
persistente Ledger-Datenbank, eigene Bearer-Tokens, Bindung `127.0.0.1:18082`, keine
öffentliche Adresse und keine zweite Reverse-Proxy-Regel. Gemeinsamer Zugang über CK MCP
(Variante B): CK MCP wird interner MCP-Client des Workers über das Netz
`ck-worker-internal`, mit eigenem Klienten und dem einzigen Scope `worker:execute`. Erste
produktive Delegation aus ChatGPT über CK MCP an Basalt: ein Versuch, 216 Eingabe- und
2.000 Ausgabetokens, 14.309 ms, 0 USD, kein Cloud-Fallback. Korrektur der
Ressourcenbindung: die DS423+ kann keine CPU-Quota und keine Prozessgrenze setzen
(`646e819`). [Erstinstallation](DEPLOYMENT.md#erstinstallation-auf-der-ds423-v004) ·
[Gemeinsamer Zugang](DEPLOYMENT.md#gemeinsamer-zugang-über-ck-mcp-v004) ·
[Betriebsnachweis](DEPLOYMENT.md#erste-produktive-delegation-aus-chatgpt)

## v0.0.3 — 13.12.2026

Lokale Modellintegration über einen statischen OpenAI-kompatiblen Endpunkt je Instanz
(`/v1/models` und `/v1/chat/completions`), Modellidentität aus der Antwort bestätigt, ohne
Abrechnung in USD oder Credits, ohne Retry, ohne Fallback, ohne Modellumschaltung.
SSRF-Absicherung auf den konfigurierten Ursprung, Metadaten-Range gesperrt. Eine
synthetische Delegation lief nativ unter Windows gegen Basalt. Zwei Engines gleichzeitig
brauchen zwei Instanzen.
[Implementierungsbericht](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md) ·
[Nachprüfung](docs/reviews/V0_0_3_LOCAL_FOLLOWUP_REVIEW.md)

## v0.0.2 — 13.12.2026

Credits, Qoder-Adapter und der isolierte Adaptercontainer mit Unix-Domain-Socket als
eigener Container; Offline-Qualifikation mit 193 von 193 Prüfungen. Die Qoder-Route bleibt
standardmäßig deaktiviert: Egress-Nachweis, Aussage über die echte Laufzeit und Stufe B
stehen aus. [Implementierung](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md) ·
[Remediation](docs/reviews/V0_0_2_REMEDIATION_REPORT.md) ·
[Isolation](docs/reviews/V0_0_2_ISOLATION_REPORT.md)

## v0.0.1 — 12.12.2026

Kern mit genau einem Werkzeug `worker_execute`: Streamable HTTP unter `/mcp`,
Host- und Origin-Prüfung, kurzlebige Client-Bearer mit Scope und Ablauf, ein serieller
Versuch je Auftrag, SQLite-Ledger mit Kostenrahmen, Container als UID 10001 mit
schreibgeschütztem Rootfs. Crash-, Restore-, Shutdown- und Siedlungstests bestanden;
Befund N-1 behoben. [Implementierung](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) ·
[Remediation](docs/reviews/V0_0_1_REMEDIATION_REPORT.md) ·
[Nachprüfung](docs/reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md)
