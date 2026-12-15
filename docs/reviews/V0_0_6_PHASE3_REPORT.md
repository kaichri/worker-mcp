# v0.0.6 · Phase 3 — Verwaltungs-API: Abschlussbericht der Offline-Gesamtqualifikation

Datum: 15.12.2026 · Umfang: lokale Offline-Qualifikation der Phase-3-Verwaltungs-API in
Worker MCP (`D:/worker-mcp`) und im CK-MCP-Gateway (`D:/mcp-server`). Keine Commits,
kein Push, kein Release, kein produktives Deployment, keine Änderungen auf der Synology
DS423+, keine kostenpflichtigen OpenRouter- oder Qoder-Aufträge; ausschließlich lokale
Testumgebungen, synthetische Daten und Mock-Provider. Der Arbeitsbereich `ck-oauth-work/`
blieb unangetastet.

## 1. Vollständigkeit: tatsächliches Werkzeugregister

Der Zwischenbericht hatte sieben Tools behauptet, aber nur sechs benannt. Der Befund ist
behoben: die Verwaltungs-API umfasst jetzt die im Auftrag genannten **sieben Tools**, und
das CK-MCP-Gateway ist vollständig umgesetzt (vor dieser Qualifikation nur der Worker-Seiten-Umfang):

| Tool | Art | Zweck |
| --- | --- | --- |
| `worker_status` | Lesen | Zustand, Verfügbarkeit, Eignungseinschätzung einer Auftragsspur (`order`) |
| `worker_providers_list` | Lesen | Routen-, Modell- und Capability-Übersicht ohne Billigung |
| `worker_provider_update` | Schreiben | Routenfelder je Route (Priorität, Qualität, Aktivierung, Pool-Zugehörigkeit, Cloud) |
| `worker_config_get` | Lesen | Wirksame Konfiguration inklusive Overrides und Revision |
| `worker_config_update` | Schreiben | Globale Felder (Limits, Budgets, Profile, Timeouts) |
| `worker_usage_get` | Lesen | Nutzungs- und Verbrauchsaggregation je Tag/Klient/Route |
| `worker_history` | Lesen | Auftragsübersicht mit Filtern, Paginierung, optionalem Ergebnis |

Zählung je Repository: Worker MCP dient **8 Tools** aus (diese 7 plus `worker_execute`),
CK MCP dient **39 Tools** aus (32 bestehende plus diese 7); auf dem LAN-Listener bleiben
es 29, weil alle Worker-Tools dort verborgen sind (Test `tests/test_hardening.py`).

Vom bestehenden Phase-3-Auftrag vorgesehene Funktionen sind damit vollständig umgesetzt;
über den Auftrag hinausgehende Funktionen wurden nicht ergänzt.

## 2. Abnahmematrix

| Anforderung | Nachweis | Stand |
| --- | --- | --- |
| Sieben benannte Verwaltungstools mit fixierter Art (Lesen/Schreiben) | `internal/mcpx/admin_tools.go` (Konstanten, Schemata ohne `kind`), Registry-Test in `admin_tools_test.go` | erfüllt |
| Kind/Feld-Konsistenz: Routenfeld nur über `worker_provider_update`, globales Feld nur über `worker_config_update` | `internal/admin/apply.go` (`TestKindFieldScoping` in `security_test.go`) | erfüllt |
| Getrennte Scopes `worker:admin:read` / `worker:admin:write`, kein implizites Mitlesen oder Mitschreiben | Scope-Matrix in `admin_tools_test.go`: execute→Lesen/Schreiben `FORBIDDEN`, Lesen→Schreiben `FORBIDDEN`, Schreiben→alle fünf Lesetools `FORBIDDEN` | erfüllt |
| Keine Token-/Secret-Disclosure in Antworten | `TestNoSecretsInReadViews` (Scan aller Leseansichten auf Hash und Credential-Marker), Roteaktionsprüfung im CK-Gateway gegen beide konfigurierten Tokens (`test_worker_admin.py`) | erfüllt |
| Keine neuen öffentlichen Endpunkte | Beide Seiten nutzen ausschließlich den bestehenden Streamable-HTTP-`/mcp`-Pfad; keine neuen Ports, keine neuen Routen | erfüllt |
| LAN-Isolation | `WORKER_TOOLS` verborgen auf dem LAN-Listener, serverseitige Verweigerung (`test_worker_admin.py`, `test_worker_gateway.py`) | erfüllt |
| Kostenlimit-Erhöhung und Cloud-Freischaltung nur mit `operator_release` | `TestReleaseRequired`/Gated-Diff in `apply.go`, strukturelle Weiterleitung `OPERATOR_RELEASE_REQUIRED` durchs CK-Gateway | erfüllt |
| Auditierbarkeit jeder Änderung | Ledger-Ereignis mit authentifiziertem Klienten, Aktion, Freigabetext und geänderten Feldern (`TestReleaseNoteIsAudited`); CK-seitig Warnprotokoll mit Klient und Argument-Fingerprint für jede Schreiboperation, Lesen wird nicht auditiert | erfüllt |
| Dynamic-Whitelist ohne Neustart; übrige Felder mit `RESTART_REQUIRED_FIELD`, unbekannte mit `INVALID_FIELD` | Klassifizierung in `apply.go`, Negativfälle in `admin_test.go`/CK-Validierung | erfüllt |
| Eignungseinschätzung spiegelt die dynamische Auswahl | Differenzialtest `TestSuitabilitySelectionAgreement` (`pool_test.go`): behauptete Eignung == tatsächliche Auswahl über 5 Routen × 7 Auftragsformen, auch bei Ablehnung | erfüllt |
| Hot-Reload ohne Handshake-Verlust | `TestBuildReusesVerifiedQoderClientWithoutReconnect` (`wiring_test.go`): unveränderte Identität und rein dynamische Änderung behalten den verbundenen, verifizierten Klienten; Identitätswechsel baut neu gegen den zweiten Adapter | erfüllt |
| Ledger v2→v3 ohne Datenverlust | `TestV2ToV3MigrationKeepsData` (`migration_test.go`) auf echter v2-Datenbank | erfüllt |
| CK-MCP-Regression unverändert | 645 Tests bestanden, 3 übersprungen (POSIX-Rechtebits unter Windows) | erfüllt |

## 3. Sicherheitsqualifikation

- **Scope-Trennung (Positiv/Negativ):** Lesetools verlangen nur `worker:admin:read`,
  Schreibtools nur `worker:admin:write`; kein Scope zieht den anderen nach sich. Ein
  reinen-Execute-Klient erhält für alle Verwaltungstools `FORBIDDEN` vor jedem
  Verbindungsaufbau (`worker_dispatch: not_sent`).
- **CK-MCP-Gateway:** zwei getrennt provisionierte Worker-Token (`…ADMIN_READ_TOKEN_FILE`,
  `…ADMIN_WRITE_TOKEN_FILE`) mit den Scopes `worker:admin:read` bzw. `worker:admin:write`;
  kein Token taucht in Antworten auf (Roteaktionsprüfung gegen beide Werte), keine
  Weitergabe an Dritte, kein Retry, kein Fallback, genau ein Upstream-Versuch je Aufruf.
- **Listener-Grenzen:** alle acht Worker-Tools sind `OAUTH_ONLY` und auf dem
  unauthentifizierten LAN-Listener unsichtbar und serverseitig verweigert; die
  Schreibtools verlangen zusätzlich CK-OAuth `mcp:write`. Die Schemata der neuen Tools
  sind gegen die Baseline `tests/tool_schemas.json` festgeschrieben.
- **Missbrauch von `operator_release`:** auf Worker-Ebene ist die Freigabe ein Textfeld
  des Schreibauftrags. Ein Inhaber von `worker:admin:write` kann sie daher technisch
  selbst setzen; der Worker kann echte und selbst erteilte Freigaben nicht unterscheiden.
  Die Grenze ist prozedural: der Freigabetext wird mit dem authentifizierten Klienten und
  den geänderten Feldern im Ledger protokolliert, Missbrauch ist also nachvollziehbar,
  aber nicht verhindert. Auf CK-Ebene kommen OAuth `mcp:write` und die separate
  Token-Provisionierung hinzu. Ein gewöhnlicher `worker:execute`-Klient kann weder die
  Schreibtools rufen noch eine Freigabe erteilen. Diese Grenze ist bewusst dokumentiert
  und keine unerkannte Lücke.
- **Keine Secrets in Leseansichten:** Modellname, Runtime-Familie und erfragtes
  Kontextfenster erscheinen ohne Billigung; Token-Hashes und Credential-Marker werden
  in keinem Lesetool ausgeliefert.

## 4. Hot-Reload, Persistenz und Wiederherstellung

- **Reihenfolge:** Datei-Persistenz (Temp-Datei + Umbenennen) vor Laufzeit-Umschaltung,
  Audit-Ereignis danach. Ein Fehlschlagen der Persistenz bricht den Apply ab und lässt
  Laufzeit, Revision und Overrides unverändert (`TestFileWriteFailureKeepsRuntime`,
  Störinjektion über nicht beschreibbaren Pfad — portabel unter Windows und Linux).
- **Kein Lost Update:** parallele Applies beider Kinds erhöhen die Revision zweifach und
  landen beide in der Datei (`TestConcurrentUpdatesApplyBoth`).
- **Ungültige/teilweise ungültige Patches:** ändern weder Datei noch Laufzeit
  (`TestInvalidPatchLeavesFileUntouched`); Klassifizierung `INVALID_FIELD` /
  `RESTART_REQUIRED_FIELD` / Dynamic-Whitelist.
- **Abbruchgrenzen:** mehrere getrennte Schreiboperationen werden nicht als atomar
  bezeichnet. Die einzelne Dateioperation ist atomar (Temp + Rename); zwischen
  Persistenz und Umschaltung kann ein Prozessende die Datei bereits setzen, während die
  Laufzeit alt bleibt. Beim Neustart gilt die Datei (`applyAtStartup`): die Richtung
  Datei gewinnt ist festgelegt und getestet; ein Abbruch genau dazwischen führt zu keinem
  gemischten Zustand, weil die Umschaltung nach der Persistenz erst danach committet.
- **Prozess-Abbruch am echten Binary (Docker):** SIGKILL während laufender Aufträge —
  beim Neustart meldet der Worker `recovered interrupted attempts (released=0, held=1)`;
  die Reservierung bleibt held (keine stille Freigabe, keine Doppelbuchung),
  `worker-mcp verify` bestätigt Schema v3, WAL und `integrity=ok`, danach laufen
  weitere Aufträge normal.
- **Qoder-Klienten:** rein dynamische Änderungen (Timeouts) und unveränderte Identität
  behalten den verbundenen, handshake-verifizierten Klienten ohne erneuten Handshake;
  jeder Identitätswechsel wird am Adapter-Hello geprüft und abgelehnt bzw. baut neu
  (`retune_test.go`, `wiring_test.go`). Restart-erforderliche Felder werden vor jedem
  Verbindungsaufbau mit `RESTART_REQUIRED_FIELD` abgelehnt.

## 5. Routing-Qualifikation

Eignungsantwort (`worker_status` mit `order`) und echte Routenwahl werden vom selben
Codepfad behauptet und geprüft: `TestSuitabilitySelectionAgreement` deckt Einzelroute und
Pool, explizites Provider-Pinning, aktive/inaktive Routen, Prioritäten und Qualitätsstufen,
Modell-Allowlisten, Kontext- und Ausgabegrenzen, Reasoning-Stufen, unerreichbare Routen,
Cloud-Sperren und Budget-Grenzen über 5 Routen × 7 Auftragsformen ab; Abweichung zwischen
Behauptung und Auswahl wäre ein Testfehler. Es gibt keine zweite, potenziell abweichende
Auswahlregel. Verhalten bei gleichzeitiger Konfigurationsänderung: die Auswahl sieht
exakt einen konsistenten Schnappschuss (Pool-Sperren und Snapshot aus Phase 1/2, hier
regressionstestet).

## 6. Ledger und Statistiken

- **Migration v2→v3** auf einer mit Roh-SQL gebauten echten v2-Datenbank: historische
  Kosten-, Token- und Statusdaten bleiben unverändert; Reasoning-Tokens migrierter
  Zeilen sind ausdrücklich „unbekannt“ (nie 0), Abschlussgründe leer; aktive Sperren
  überleben; Ereignistabelle funktioniert.
- **Reasoning-Erfassung:** `Settle` mit Reasoning-Tokens und `finish_reason=length`
  landet in der Nutzungsaggregation (`ReasoningTokens`, `ReasoningUnknown`, `Truncated`,
  Durchschnitt/Maximum der Laufzeit).
- **Historie:** Filter je Klient/Anfrage/Status, Limit 1–100, neueste zuerst, Liste
  ohne Ergebnisse; Einzelabfrage mit `include_result` liefert nur das gespeicherte
  Ergebnis. Keine Doppelbuchung: eine Auftrags-ID wird höchstens einmal abgerechnet
  (Bestandstests aus Phase 1/2, hier mitgeregressed).

## 7. CK-MCP-Integration (D:/mcp-server)

- Neues Gateway-Modul `worker_admin.py` (206 Zeilen): konfigurationsabhängige
  Aktivierung je Art, strukturierte Verweigerung vor jeder Verbindung, eigenes
  Cooldown-Fenster, ein Upstream-Versuch, Roteaktion, Umschlag mit `worker_dispatch`.
- `server.py`: 7 neue Toolsignaturen mit korrekten Annotationen (Lesetools
  `readOnlyHint=true, idempotentHint=true`, Schreibtools `readOnlyHint=false,
  idempotentHint=false`, geschlossen Welt `openWorldHint=false`).
- `listeners.py`: `WORKER_TOOLS` auf alle acht Worker-Tools erweitert, Schreibtools in
  `WRITE_TOOLS`, Schema-Anpassung weiterhin nur für `worker_execute`.
- Schemabaseline `tests/tool_schemas.json` regeneriert (39 Tools); Zähltests
  (39 öffentlich / 29 LAN) angepasst; bestehende OAuth- und Gateway-Suiten unverändert grün.
- Vollständige Regression: **645 bestanden, 3 übersprungen** (POSIX-Rechtebit-Tests
  unter Windows), einschließlich OAuth-Ende-zu-Ende mit unterschiedlichen Klienten-Tokens.

## 8. Offline-Gesamtqualifikation — ausgeführte Prüfungen

| Prüfung | Ergebnis |
| --- | --- |
| Go-Tests, Windows, vollständig | 22 Pakete, 374 Tests, alle grün |
| `go vet` / `gofmt` | sauber |
| Linux-Race-Detector (Docker, `go test -race ./...`) | 22 Pakete grün |
| CK-MCP-Python-Suite | 645 bestanden, 3 übersprungen |
| MCP-Ende-zu-Ende mit verschiedenen Klienten-Tokens | grün (OAuth-Suite, Gateway-Suite, Admin-Suite, Scope-Matrix) |
| Isolierte Docker-Verifikation des echten Binaries | 4.363 Aufträge über den echten MCP-HTTP-Pfad mit Mock-Provider, 0 Fehler |
| Persistenz-/Neustart-/Störinjektion | Datei-Fehlerinjektion, ungültige Patches, parallele Applies, Migration, SIGKILL-mid-flight mit Recover-Nachweis |
| Ressourcenmessung | siehe Abschnitt 9 |

Neu hinzugefügte Testnachweise dieser Qualifikation: Worker-Seite 14 Tests in
`internal/admin` (davon 6 Sicherheits-/Persistenznachweise), 4 Ledger-Tests
(Migration/Aggregation/Historie), Scope-Matrix und Registry in `internal/mcpx`,
Retune-Identität in `qoderclient`, Auswahlübereinstimmung in `pool`,
Handshake-Wiederverwendung in `wiring`; CK-Seite 23 Tests in `tests/test_worker_admin.py`.

**Nicht ausgeführt** (bewusst, auftragsgemäß): Live-Qualifikation der Cloud-Routen
(OpenRouter/Qoder), produktives Deployment, NAS-Änderungen, Commits/Push, Belastungstests
gegen echte Inferenz, Browser-/Client-Integrationstests (Phase 4).

## 9. Gemessener Ressourcenverbrauch (echtes Linux-Binary, Mock-Provider)

Umgebung: statisches Binary (~21 MB) im isolierten Linux-Container, Ledger auf Datei,
8 parallele Klienten über den echten MCP-HTTP-Pfad, 60 Sekunden synthetische Last. Der
Aufbau ist dauerhaft als bereinigtes Qualifikationswerkzeug im Repository gesichert
(`tools/qual`, ohne Zugangsdaten, ohne Binaries, ohne persönliche Pfade).

| Messung | Wert |
| --- | --- |
| RSS im Leerlauf (30 s, 15 Proben) | 14.940 kB, stabil (min = max) |
| RSS unter Last (31 Proben) | min 15.024 kB, Ø 26.182 kB, Spitze 28.092 kB |
| Durchsatz Ende-zu-Ende | 72,7 Aufträge/s (4.363 Aufträge, 0 Fehler) |
| Latenz je Auftrag | Ø 110,1 ms, p50 108,8 ms, p95 119,5 ms, max 197,4 ms |
| Nach SIGKILL | Neustart mit gleicher Datenbank: bereit, `verify` intakt, weitere Aufträge ok |

Die Latenz wird vom Mock-Provider geprägt (simulierte Inferenzzeit); der Messwert belegt
Stabilität und Speicherverhalten unter Last, nicht die echte Inferenzlatenz.

## 10. Bekannte Grenzen

1. `operator_release` ist auf Worker-Ebene prozedural (siehe Abschnitt 3); die
   technische Durchsetzung einer echten Freigabe bleibt Betreiberaufgabe.
2. Basalts mehrdeutiger Abschlussgrund bleibt offen und wandert wie geplant in den
   Provider-Capability-Vertrag (Phase 1/2-Thema, hier unverändert).
3. Das CK-Gateway prüft Patch-Form und Feldbreite; die Routen/GLOBAL-Zuordnung wird
   worker-seitig erzwungen (dort getestet) und vom Gateway absichtlich nicht dupliziert.
4. Zwischen Persistenz und Laufzeit-Umschaltung ist der Apply nicht als Ganzes atomar;
   die Wiederherstellungsrichtung (Datei gewinnt beim Neustart) ist festgelegt und
   geprüft. Mehrere getrennte Schreiboperationen wurden nicht als atomar bezeichnet.
5. Ressourcen- und Latenzwerte beruhen auf dem Mock-Provider; echte Inferenzlast ist
   erst nach der Live-Freigabe messbar.
6. `wiring` hatte bis zu dieser Qualifikation keine Tests; der Wiederverwendungsnachweis
   ist jetzt als Test vorhanden, das Paket bleibt bewusst klein.

## 11. Diff-Statistik und vorgeschlagene Commit-Messages

**Worker MCP (`D:/worker-mcp`)** gegenüber HEAD: 17 geänderte Dateien (752 Einfügungen,
245 Löschungen, darunter ROADMAP) plus 14 neue Dateien mit 3.496 Zeilen
(`internal/admin` 1.521, `internal/ledger/usage.go` 507, `migration_test.go` 287,
`internal/mcpx/admin_tools*` 549, `internal/wiring` 348, `retune_test.go` 64).
`ck-oauth-work/` bleibt unangetastet und ist nicht Teil des Commits.

> Complete and qualify the v0.0.6 Phase 3 management API
>
> Seven-scoped admin tool registry (worker_status, worker_providers_list,
> worker_provider_update, worker_config_get, worker_config_update,
> worker_usage_get, worker_history) with strict read/write scope separation,
> audited updates behind operator_release, persist-before-swap hot reload,
> ledger v3 with reasoning/finish usage statistics, selection-accurate
> suitability reporting, verified qoder client reuse across reloads, and the
> full offline qualification suite (374 Windows tests, Linux race run, Docker
> restart/recovery and resource measurements).

**CK MCP (`D:/mcp-server`)**, Phase-3-Anteil: 6 geänderte Dateien (1.067 Einfügungen,
825 Löschungen, davon `tool_schemas.json` regeneriert) plus `worker_admin.py` (206
Zeilen) und `tests/test_worker_admin.py` (233 Zeilen). Frühere uncommittete
Arbeitsstände desselben Repositories (Dockerfile, CI, Requirements,
`test_nas_deployment.py`, `docs/reviews/`) sind nicht Teil dieses Umfangs und bleiben
unberührt; ein Commit sollte deshalb dateibezogen erfolgen.

> Gateway the Worker management API with scoped admin tokens
>
> Read and write admin tools proxy exactly one authenticated upstream call
> with separately provisioned worker tokens, structured refusals pass
> through, leaking or unusable answers are rejected, write actions are
> audited, and the seven tools stay hidden on the LAN listener with their
> schema baseline and annotations pinned.

## 12. Freigabeempfehlung

**GO für die lokalen Commits** in beiden Repositories nach obigem Zuschnitt und
**GO für die anschließende unabhängige Abnahme** (Review ohne Beteiligung der
Umsetzung). Kein GO für Release, Deployment oder NAS-Änderungen — dafür bleiben
separate Betreiberfreigaben erforderlich. Alle Freigaben der vorherigen Phasen
bleiben verbraucht; dieser Bericht begründet ausschließlich die lokale
Commit- und Abnahmestufe.
