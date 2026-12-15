# v0.0.6 Phase 5b · Abschlussbericht (15.12.2026)

Ausgangslage: [Astra-Review Phase 5a](V0_0_6_PHASE5B_MATRIX.md) mit NO-GO und fünf P0- sowie sechs P1-Befunden. Phase 5b hat alle neun offenen Implementierungslücken geschlossen, jede Korrektur mit Gegenproben versehen und die lokal möglichen Qualifikationsschritte abgeschlossen. Die formale OAuth-Identitätsmatrix und die Prüfung des finalen NAS-Images bleiben für Phase 5c/5d reserviert. Kein Push, kein Deployment, keine NAS-Schreiboperation, kein kostenpflichtiger Live-Aufruf.

## Befundmatrix

Vollständige Tabelle mit Status und Nachweis je Befund: [V0_0_6_PHASE5B_MATRIX.md](V0_0_6_PHASE5B_MATRIX.md). Zusammenfassung:

| Befund | Korrektur | Lokaler Nachweis |
| --- | --- | --- |
| P0-1 | `worker_admin` im CK-Image, Dict-Hüllen beidseitig | Ende-zu-Ende gegen Mock-Worker aus dem Image (siehe unten) |
| P0-2 | Cloud-Zustimmung unabhängig vom Profilnamen | `cloud_boundary_test.go` |
| P0-3 | HTTP-Antwort bindet den Auftrag terminally an `Sent` | `dispatch_test.go` (Live-Replay, Neustart, Routenwechsel) |
| P0-4 | Operator-Allowlist statt OAuth-Profilkopplung | Negative Gates im Bildlauf; formale Matrix in 5c/5d |
| P0-5 | Ledger-Downgrade 3→2 mit Backup | `scripts/schema_rollback_proof.py` mit echten Binärständen |
| P1-1 | Konsistenter Probe-State, `OUTPUT_UNCONFIRMED` nur nach bewiesenem `stop` | `local_test.go` |
| P1-2 | Stale-Markierung, dynamische ENABLED-Felder, gemeinsame Status-Ableitung | `startup_test.go` |
| P1-3 | Revisionsprüfung, Override-Filter, Startreihenfolge, retireGrace, Live-Schema | `startup_test.go`, `admin_tools_test.go` |
| P1-4 | Quota-/Kreditklassifikation getrennt; Cloud bleibt gesperrt | `credit_test.go` |
| P1-5 | Authlib 1.9.11 mit vollem Hash-Pinning, Base-Digest gepinnt | Dependency-Scan (unten); NAS-Scan in 5c/5d |
| P1-6 | A/B-Auswertung nur eindeutige vollständige Paare | A/A-Kontrolle exakt 0,0 % (`ab_test.go`) |

## Teststände

- **Worker (Go, Windows)**: alle 23 Pakete grün, darunter die neuen Gegenproben `TestDisabledRouteStaysReactivatable`, `TestStatusAndPrecheckShareOneDerivation`, `TestStartupRefusesUnknownStoredKey`, `TestFileSaveDetectsConcurrentChange`, `TestRetireGraceCoversMaxOrder`, `TestSchemaFollowsDynamicLimitChange`, `TestExecuteSchemaResyncAfterConfigUpdate`, `TestInvalidBooleanIsRefused`.
- **Worker (Linux-Race-Suite, 15.12.2026)**: `go test -race ./...` in `golang:1.27.5-alpine` mit CGO (`docker build --target race`, Image `worker-mcp:phase5b-race` = `sha256:db73ae9f…`): 23 Pakete `ok`, keine Datenrennen. Bemerkenswerte Laufzeiten: execute 10,8 s, ledger 6,2 s, mcpx 3,7 s, admin 3,5 s, provider/qoder 42,0 s; Schritt gesamt 67,5 s.
- **CK (Python)**: 661 bestanden, 3 übersprungen; `test_worker_delegation.py` an den neuen Einmalversuchstext angepasst.

## Lokale Nachweise vom 15.12.2026

- **P0-5**: `scripts/schema_rollback_proof.py` mit den echten Binaries 07063f3 (v0.0.5) und 7986133: Schema 2 → 3, Altbinär lehnt Schema 3 wie gefordert ab, Downgrade mit verifiziertem Backup, Altbinär liest wieder, Aufwärtsmigration idempotent.
- **P1-6**: A/A-Kontrollmessung über `tools/ab` mit identischen Paaren ergibt exakt 0,0 % Nettoeinsparung; Einheitstests `TestControlPairYieldsExactlyZero` und `TestAAControlYieldsExactlyZero` grün.
- **P0-1 (Bildnachweis)**: CK-Image qualifiziert: worker_execute Ende-zu-Ende (complete/stop/1 Versuch, Nutzung gemeldet), worker_status mit Eignung, config_get, config_update positiv (Revision 1) und negativ (`RESTART_REQUIRED_FIELD`); Negativgatter 401 ohne Identität und Legacy-Bearer (Werkzeuge unsichtbar in tools/list, direkter Aufruf abgelehnt).

## Release-Zusammensetzung

Beide Build-Kontexte arbeiten mit Whitelist-`.dockerignore`, fremde Arbeitsstände können nicht einfließen: der Worker-Kontext umfasst ausschließlich `go.mod`, `go.sum`, `cmd/`, `internal/`; der CK-Kontext genau die 16 im [Dockerfile](../../../Dockerfile) genannten Dateien. Gebaut aus den Commits dieses Berichts:

| Image | Manifest-Digest | Verifikation |
| --- | --- | --- |
| `worker-mcp:v0.0.6-phase5b` | `sha256:a5e973a9690e3e2e2b131b475099357b5cee6368497126317e4a7ed019c6fdc8` | Labels `revision=d1ddc59`, `version=0.0.6-phase5b`, Contract-Label `worker-mcp.ledger-downgrade:3-to-2`; `version`-Subcommand antwortet `0.0.6-phase5b` |
| `ck-mcp:v0.0.6-phase5b` | `sha256:cedae3b2c36baf262f487455a0ff5d5675a1ef731fe4f76b2b6fca10590a164b` | Nutzer `mcp` (10001), `worker_admin`/`worker_client` importierbar |

CK-Seite zusätzlich: Base-Digest gepinnt (`python:3.13-slim-trixie@sha256:168d3a5d…`), `apt-get upgrade` im Build, vollständiges Hash-Pinning beider Requirements-Dateien (736 `--hash`-Zeilen in `requirements.txt`, erzeugt aus den ergänzten `.in`-Quellen), pip und ensurepip nach der Installation entfernt, CI mit `--require-hashes`, gepinnten Action-SHA und `contents: read`.

## Sicherheitsprüfung der Release-Images

Trivy (`aquasec/trivy:latest`, v0.77, DB vom 15.12.2026), Schwere HIGH/CRITICAL, nicht behobene Findings ausgeblendet, Secret-Scan aktiv. **Endstand nach Remediation (Lauf vom 15.12.2026, 09:59 UTC):**

| Image | Betriebssystem-Basis | Anwendung | Befunde |
| --- | --- | --- | --- |
| `ck-mcp:v0.0.6-phase5b` | Debian 13.8: 0 | 35 Python-Pakete: 0 | keine |
| `worker-mcp:v0.0.6-phase5b` | Alpine 3.23.8: 0 | Go-Binary: 0, keine Secrets | keine |

**Remediationsverlauf.** Der Erstlauf gegen den Build aus Commit `7986133` fand 7 HIGH, vollständig im gepinnten Alpine-Basisimage (Digest `469c9ea4`, 3.23.8), alle mit verfügbarer Fix-Version: busybox/busybox-binsh/ssl_client CVE-2026-140044 (Behoben 1.37.0-r31), libcrypto3/libssl3 CVE-2026-107494 und CVE-2026-124709 (Behoben 3.5.10-r0); das Go-Binary war bereits sauber. Alpine hat den `3.23`-Tag zu diesem Zeitpunkt nicht neu gepusht, ein reiner Digest-Bump war also nicht möglich. Die Freigabe vom 15.12.2026 („GO für die gezielte Alpine-Basisimage-Remediation“) wurde deshalb über reproduzierbare korrigierte Pakete umgesetzt: Commit `d1ddc59` ergänzt `apk upgrade --no-cache` in der Runtime-Stufe (Präzedenz: das CK-Image führt `apt-get upgrade` aus), der Lauf zieht busybox 1.37.0-r31 und openssl 3.5.10-r0 innerhalb des gepinnten Release. Go-Version, Architektur und Anwendungslogik blieben unverändert.

Bewertung des Erstbefunds (historisch): das Worker-Binary ist mit `CGO_ENABLED=0` statisch und linkt weder OpenSSL noch BusyBox; ein httpd ist nicht konfiguriert und QUIC wird nicht verwendet.

## NAS-Rückweg-Rezept

Vorbereitet in [DEPLOYMENT.md](../../../DEPLOYMENT.md), Abschnitt „Rückweg von v0.0.6 auf v0.0.5 (Rezept, vorbereitet am 15.12.2026, nicht freigegeben)“:

- Rückbaureihenfolge umgekehrt zum Release: zuerst CK MCP, dann Worker MCP; jeder Eingriff nur über die zentrale Verwaltung mit Freigabe.
- Die zentrale NAS-CLI prüft das Contract-Label `worker-mcp.ledger-downgrade:3-to-2` am laufenden Worker-Container und führt nach dem Stoppen, vor dem Umbenennen und Start des Vorgängers den isolierten `downgrade`-Lauf aus (verifiziertes Backup, Abbruch bei jedem Fehler vor dem Vorgängerstart; Images ohne Label springen die Wandlung aus).
- Hash-Aktualisierungen benannt: lokale Release-Digests (Tabelle oben), Rückweg-Ziele aus Lauf `v005-20261213-184006-c3` (Worker `07063f3` = `sha256:5b412765…`, CK `55fccc7` = `sha256:f03c96e5…`).
- Keine Token-/Entry-Rotation nötig; die Verwaltungswerkzeuge antworten auf v0.0.5 strukturiert mit `NOT_CONFIGURED`; die Override-Datei bleibt liegen und wird beim Wiederaufstieg durch `LoadStartup` schlüsselweise geprüft.
- NAS-seitige Implementierung und Vertragstests: `nas-admin/nas_side/operations.py` (`downgrade_worker_ledger`), `tests/test_worker_rollback_contract.py`, `tests/test_nas_deployment.py`.

## Commits und erhaltene Arbeitsstände

| Repository | Commit | Umfang |
| --- | --- | --- |
| worker-mcp (main) | `7986133` — „Land the Phase 5 execution semantics with the qualified review fixes“ | 46 Dateien, +2971/−436 |
| worker-mcp (main) | `d1ddc59` — „Upgrade runtime packages within the pinned alpine base“ | 1 Datei; Remediation der 7 Trivy-Befunde des Erstlaufs, Freigabe vom 15.12.2026 |
| mcp-server (main) | `13f2bda` — „Qualify the gateway for the Phase 5b worker release“ | 25 Dateien, +2655/−136 |

Dokument-Nachtrag (DEPLOYMENT.md, Matrix, dieser Bericht) folgt als separater lokaler Commit im Worker-Repository. Erhalten und unangetastet: `ck-oauth-work/` (Worker-Repository, ungetrackt), `docs/reviews/OSS_RELEASE_READINESS.md` (CK-Repository, ungetrackt), die Branches `feature/oauth-multi-client` (`0a5708c`) und `codex/telegram-forum` (`cc9707d`). Kein Push in beiden Repositories; CK main liegt lokal voraus.

## Verbleibende Offenposten (Phase 5c/5d)

- Formale OAuth-Identitätsmatrix mit realen Clients aus dem finalen NAS-Image (vollendet P0-1 und P0-4): zweiter Client, Refresh-Grant, LAN-Angebot über das kanonische Matrixwerkzeug.
- Frischer Scan des finalen NAS-Builds (P1-5); die Alpine-Basisimage-Remediation ist mit Commit `d1ddc59` abgeschlossen (Abschnitt „Sicherheitsprüfung“).
- OpenClaw-Schreib- und Forum-Leserechte separat prüfen.
- Ausführung des Rückweg-Rezepts nur mit Betreiberfreigabe; Token-Rotation vor dem 12. Januar 2027 bleibt eigenständig terminiert.
