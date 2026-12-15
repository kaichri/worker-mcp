# Phase 5b · Befundmatrix (Arbeitsstand)

Quelle: Astra-Review Phase 5a (NO-GO, 15.12.2026). Status je Befund:
**behoben** = Implementierung + Gegenprobe im Arbeitsbaum,
**zu qualifizieren** = Implementierung fertig, Nachweislauf ausstehend,
**offen** = Implementierungslücke.

| Befund | Kurzbeschreibung | Status | Nachweis |
|---|---|---|---|
| P0-1 | CK-Image ohne `worker_admin`, Listen als Arrays statt Dict | behoben: Dockerfile COPY [Dockerfile:25], Dict-Hüllen beidseitig [admin_tools.go], CK-Dict-Prüfung [worker_admin.py] | zu qualifizieren: 7 Tools + Execute gegen Mock-Worker aus finalem Image |
| P0-2 | Cloud-Zustimmung hing am Profilnamen | behoben: Kollisionen/Prefix-Duplikate abgelehnt [config.go, wiring.go], Grenzprüfung am ausgewählten Provider [service.go routePermissionViolation], explizite Datenklasse [policy.go, pool.go] | Gegenproben [cloud_boundary_test.go]; zu qualifizieren: statisch/dynamisch/kollidierend ohne externe Anfragen |
| P0-3 | Unklarer Dispatch (408) erneut sendbar | behoben: HTTP-Antwort ⇒ `Sent` [openrouter.go, local.go, qoderclient.go], ID terminal gebunden | Gegenproben [dispatch_test.go: Live-Replay, Neustart, Routenwechsel]; zu qualifizieren: Stubs 408/Abbruch/4xx/5xx |
| P0-4 | Admin-Rechte an normale OAuth-Rechte gekoppelt | behoben: Operator-Allowlist (sha256-Owner-Digests) [worker_admin.py], FORBIDDEN/NOT_CONFIGURED, reduzierter `worker_precheck` mit eigenem Scope | zu qualifizieren: Negative-Tests zweiter Client, Refresh-Grant, Legacy, LAN |
| P0-5 | Rollback nach Migration scheitert an Schema 3 | behoben: `downgrade`-Befehl mit Backup [main.go, ledger.go], idempotentes applyV3, Nachweisskript [scripts/schema_rollback_proof.py] | bestanden: Lauf mit echten Binaries 07063f3 ↔ 7986133; NAS-Rückweg-Rezept vorbereitet [DEPLOYMENT.md], ausführungsfreigabe offen |
| P1-1 | Lokaler Modellzustand mehrdeutig, Abschlussgründe unbelegt | behoben: konsistenter probeState, Invalidierung, Draft/OUTPUT_UNCONFIRMED nur bei bewiesenem `stop` | Gegenproben in local_test.go; zu qualifizieren |
| P1-2 | Stale-Handling, dynamische Konfiguration, Statusableitung | teils behoben: stale-Markierung, Precheck-Grenzen, QODER_/OR_-Subprefixe | OFFEN: Status-Ableitung inkonsistent (admin.go), deaktivierte Routen nicht reaktivierbar, unbekannte Booleans still |
| P1-3 | Nebenläufigkeit, Zeitgrenzen, Auditierung, Persistenz | teils behoben: Release-Trim, Retune nach Commit, Audit-Ereignis | OFFEN: file.go-Versionsprüfung, read.go-Override-Ausgabe, Startreihenfolge Basispool vor Overrides, retireGrace 120 s < Auftragsdauer, Discovery-Schema statisch |
| P1-4 | Cloud separat gesperrt (Qoder-Quota, OpenRouter) | behoben für diesen Stand: Quota-Klassifikation, Kreditfenster getrennt; Cloud bleibt gesperrt | OpenRouter-Herkunftsnachweis = dokumentierte Voraussetzung einer späteren Cloud-Freigabe |
| P1-5 | Geerbte CK-Sicherheitsbefunde (Authlib, Basisimage) | teils behoben: Authlib 1.9.11 mit vollem Hash-Pinning, Base-Digest gepinnt | OFFEN bis Qualifikation: frischer Image-Scan; OpenClaw/Forum-Rechte separat prüfen |
| P1-6 | A/B-Auswertung verfälscht den Vergleich | behoben: nur eindeutige vollständige Paare, Pointer statt Implizit-Null, Pflichtkontrollen | zu qualifizieren: Kontrollmessung muss exakt 0 % ergeben |

## Offene Implementierungslücken — Stand 15.12.2026, alle behoben

1. **behoben** admin.go/precheck.go: `suitabilityInput` leitet Status und Precheck aus derselben validierten Eingangsbeschreibung ab (Profilstandard, Standardqualität, synthetische Datenklasse, Längen); Gegenprobe `TestStatusAndPrecheckShareOneDerivation`.
2. **behoben** config.go: deaktivierte Routen bleiben in cfg.Routes sichtbar (nie verdrahtet, nie gepoolt), `WORKER_ROUTE_<NAME>_ENABLED` ist dynamisch und reaktivierbar; Gegenproben `TestDisabledRouteStaysReactivatable`, angepasste `TestRoutesMode*`.
3. **behoben** config.go `boolean`: unbekannte Werte sind Konfigurationsfehler; Gegenprobe `TestInvalidBooleanIsRefused`.
4. **behoben** admin/file.go: optimistische Revisionsprüfung beim Speichern (gleichzeitiger fremder Schreiber wird abgelehnt), Verzeichnis-Sync nach dem Umbenennen; Gegenprobe `TestFileSaveDetectsConcurrentChange`.
5. **behoben** admin/read.go: Override-Ausgabe nur mit klassifizierbaren Feldern; startup.go lehnt unbekannte gespeicherte Schlüssel beim Start laut ab; Gegenprobe `TestStartupRefusesUnknownStoredKey`.
6. **behoben** main.go + admin/startup.go: `LoadStartup` spielt gespeicherte Overrides vor dem Poolbau ein (`applyAtStartup` entfällt); der Pool startet nur mit der effektiven Konfiguration; Gegenprobe `TestOverridesResumeAfterRestart` über denselben Pfad.
7. **behoben** admin/admin.go: `retireAfter` = max(2 min, MaxTimeoutMS + 30 s); Gegenprobe `TestRetireGraceCoversMaxOrder`.
8. **behoben** execute/service.go liest das Schema live; admin apply ruft nach dem Commit den Schema-Sync, mcpx registriert `worker_execute` neu (SDK ersetzt das Tool und benachrichtigt die Sitzungen); Gegenproben `TestSchemaFollowsDynamicLimitChange`, `TestExecuteSchemaResyncAfterConfigUpdate`.
9. **behoben** CK server.py: worker_execute-Text nennt das Einmalversprechen und die Neubeauftragung (`fresh=true` nur für einen echten neuen Auftrag); statisches W-Schema ([policy.go](../../internal/policy/policy.go)) ebenso angepasst; CK-Suite 636 Tests grün.

## Verbleibende Qualifikationsschritte (Phase 5c/5d, keine Implementierungslücken)

- Formale OAuth-Identitätsmatrix mit realen Clients und dem finalen NAS-Image (vollendet P0-1 und P0-4): zweiter Client, Refresh-Grant, LAN-Angebot über das kanonische Matrixwerkzeug.
- Frischer Scan des finalen NAS-Builds (P1-5); OpenClaw-Schreib-/Forum-Leserechte separat prüfen.
- NAS-Rückweg-Rezept ist vorbereitet ([DEPLOYMENT.md](../../../DEPLOYMENT.md), „Rückweg von v0.0.6 auf v0.0.5“); Ausführung nur mit Betreiberfreigabe.

## Abschluss Phase 5b (15.12.2026)

Die lokalen Nachweise sind abgeschlossen; Commits: Worker `7986133` + `d1ddc59` (Alpine-Remediation), CK `13f2bda`. Linux-Race-Suite grün (23 Pakete, `go test -race`, golang:1.27.5-alpine, CGO). Release-Images aus den Commits gebaut: `worker-mcp:v0.0.6-phase5b` = `sha256:a5e973a9…` (Revision d1ddc59, Label `worker-mcp.ledger-downgrade:3-to-2`, Runtime-Pakete korrigiert), `ck-mcp:v0.0.6-phase5b` = `sha256:cedae3b2…` (Nutzer 10001, Whitelist-Kontext). Trivy: 0 HIGH / 0 CRITICAL in beiden Images; Funktionskette Serve → Healthcheck → Downgrade 3→2 mit Backup → lesbarer Vorgänger nachgewiesen. Details im [Phase-5b-Bericht](V0_0_6_PHASE5B_REPORT.md).

## Lokale Nachweise vom 15.12.2026 (P0-1, P0-5, P1-6)

- **P0-5 bestanden**: `scripts/schema_rollback_proof.py` mit den echten Binaries (Altstand 07063f3, Neustand 3edce28): Schema 2 → 3, Abwärtskompatibilitätsprüfung schlägt fehl wie gefordert, Downgrade mit verifiziertem Backup, Altbinär liest wieder, Aufwärtsmigration idempotent.
- **P1-6 bestanden**: A/A-Kontrollmessung über `tools/ab` mit identischen Paaren ergibt exakt 0,0 % Nettoeinsparung; Einheitstests `TestControlPairYieldsExactlyZero` und `TestAAControlYieldsExactlyZero` grün.
- **P0-1 teilweise bestanden (Bildnachweis lokal)**: CK-Image (`ck-mcp-qual:phase5b`) aus dem aktuellen Stand gebaut; `worker_admin`/`worker_client` importierbar; Endpunkt-Prüfungen über den echten externen Listener (Host qual.example.org):
  - worker_execute Ende-zu-Ende gegen einen Mock-Worker: Auftrag ok, `result_status=complete`, `finish_reason=stop`, `attempts=1`, Nutzung gemeldet (120/80 Tokens, Kosten gemeldet, Reserve 0,01 USD).
  - worker_status mit Auftragsparameter: ok, accepting, 1 Route, Eignung eligible.
  - worker_config_get: ok; worker_config_update positiv (Dynamikfeld angewendet, Revision 1) und negativ (Restart-required-Patch strukturiert als `RESTART_REQUIRED_FIELD` abgelehnt, Prüfprotokollzeile im CK-Log).
  - Negativ ohne Identität: 401 mit Challenge; Legacy-Bearer: Worker-Werkzeuge unsichtbar in tools/list (0 von 29) und direkter Aufruf mit „requires the authenticated OAuth listener" abgelehnt.
  - Verbleibend für den formalen Abschluss: die 7 Werkzeuge vollständig aus dem finalen NAS-Image im Matrixlauf (dort auch OAuth-Identität und zweiter Client).
