# Worker MCP v0.0.6 · Arbeitspaket E (NAS-, Release- und Deployment-Voraussetzungen) — Implementierung und Qualifikation

**Stand 16.12.2026 · lokal qualifiziert, nicht produktiv.** Verbindliche Quellen:
[Phase-5c-Nachprüfung](V0_0_6_PHASE5C_REPORT.md),
[AP-B-Bericht](V0_0_6_AP_B_REPORT.md),
[AP-C-Bericht](V0_0_6_AP_C_REPORT.md),
[AP-D-Bericht](V0_0_6_AP_D_REPORT.md),
[DEPLOYMENT](../../DEPLOYMENT.md),
[NAS-Verwaltung](../../../mcp-server/docs/nas-deployment-management.md) und
[NAS-Abnahme](../../../mcp-server/docs/nas-qualification.md).
Umgesetzt wurde ausschließlich Arbeitspaket E: Erfassung des tatsächlichen
Produktionsstands, Rezept-/Dockerfile-Bindung, vorbereiteter Verwaltungswechsel,
finale Release-Images, Sicherheitsprüfung, Backup-/Migrations-/Rollback-Plan und
Offline-Qualifikation. Kein Push, kein Deployment, keine mutierende
NAS-Schreiboperation (lesende Aufrufe protokollieren wie vorgesehen im
root-privaten Audit), keine produktive Migration oder Wiederherstellung, kein
kostenpflichtiger Provider-Aufruf, kein Beginn von Arbeitspaket F.
`ck-oauth-work/` und `feature/oauth-multi-client` blieben unberührt; die
zurückgestellte OAuth-Erweiterung wurde nicht integriert. `codex/telegram-forum`
(`cc9707d`) ist bereits Vorfahr von `main` und damit Bestandteil des
CK-Release-Stands; der Branch wurde nicht verändert.

**Entscheidung: GO für Arbeitspaket E; keine Produktionsfreigabe.** Die
Arbeitspaket-Aufgaben sind vollständig umgesetzt und belegt. v0.0.5 bleibt
produktiv. Der produktive Wechsel auf v0.0.6 ist erst nach den in Abschnitt 8
genannten, ausdrücklichen Betreiberfreigaben und nach Behebung des derzeit
blockierenden Worker-Modellstatus (`unavailable`) zulässig. Die 48 ungepatchten
HIGH-Befunde im CK-Basisimage und die übrigen Restrisiken sind der
Betreiberentscheidung vorgelegt; eine Befundfreiheit wird nicht behauptet.

## 1 · Ergebnis

| Aufgabe | Status | Kern |
|---|---|---|
| Tatsächlicher Produktionsstand | **erfasst** | Lesend über die zentrale Verwaltung: Container, vollständige Image-IDs, Health, Vorgänger, Limits, OAuth-Probe, Modellstatus, Backup und gültige Rückbauziele. |
| NAS-Rezepte und Verwaltungswechsel | **vorbereitet, nicht ausgeführt** | Aktuelle und archivierte Rezepte getrennt; CK-Revisionslabel; artifacts-Status; Schreib-Gate; einmaliges Update-Bundle `19d2c4e3…` mit Backup und automatischem Rückweg. |
| Finale Release-Images | **gebaut und geprüft** | Worker `ec4abac…` = `sha256:ba361dbb…`; CK `d455e6d…` = `sha256:834087b4…`; kanonische LF-Git-Exporte, Labels, 16/16 CK-Dateien bytegleich. |
| Sicherheitsprüfung | **durchgeführt; Risikoentscheidung offen** | Ungefiltert: Worker 0 HIGH/CRITICAL/Secrets; CK **48 HIGH**, 0 CRITICAL, 0 Secrets, 0 Fixes (12 CVEs/19 Pakete). Keine Filterbehauptung. |
| Backup, Migration, Rollback | **vorbereitet und lokal belegt** | Bestehendes Backup `3bd2ef92…`; Restore-Pläne; Ledger-Downgrade 3→2 erneut 17/17 und mit finalem Image belegt; Worker-first/CK, Rückweg CK-first/Worker; kontrollierte Abbruchbedingungen. |
| Offline-Qualifikation | **bestanden** | Go-Suite, Linux-Race, CK-Regression, Docker-Smokes, Gateway-E2E über echten MCP-Transport, NAS-Regressionen. |
| Dokumentation/Commits | **abgeschlossen** | Dieser Bericht, DEPLOYMENT-Aktualisierung, CHANGELOG/HANDOFF/ROADMAP; Implementierung und Dokumentation getrennt lokal committet. |

## 2 · Tatsächlicher Produktionsstand (lesend, 16.12.2026)

Ermittelt ausschließlich über `python -B nas-admin/local_cli.py status`,
`diagnose ck-mcp`, `diagnose worker-mcp`, `backups`, `profiles`, `discover`,
`plan rollback`, `plan backup` und `plan restore`; keine Schreibaktion. Die
Statusaufnahme erfolgte gegen 00:04 CET und wurde vor Abschluss erneut gelesen.

| Merkmal | Worker MCP | CK MCP |
|---|---|---|
| Container-ID | `fe3ad0febe523d7028055670670ccb32e4602605f52f078952a102ee511a2416` | `b849b41b83e07b1aa7afc734abdeee193d79d93907938b81bc1fc2c4d1d43fdf` |
| Image-ID | `sha256:5b4127650ffa2b3f4ea014e2ef0c01b93e2fc47cabae0b151a269a9c704af2d5` | `sha256:b5701f1493a9fa528222fbb7d8c5ec7e837325c7fe514cbc6e5efb4f5853beba` |
| Quellrevision | `07063f38059fdd129d372abb58de49ff8057222a` (v0.0.5, dokumentiert) | nicht über die Lese-API zugeordnet; Kandidaten `55fccc7`/`dbae21b` (v0.0.5-App) oder `cc9707d` (Telegram-Forum, bereits in `main`); **nicht** verifiziert |
| Zustand | running, healthy, 0 Restarts, kein OOM; Probe-Exitcodes 0 0 0 0 0 | running, healthy, 0 Restarts, kein OOM; Probe-Exitcodes 0 0 0 0 0 |
| Vorgänger | keiner (`previous: null`) | Container `4c316db2…`, Image `sha256:f03c96e5…` (`55fccc7`), exited/unhealthy (Probe-Exitcode 1) |
| Mounts/Isolation | `mounts_match: true`; primäres Netz `worker-mcp_worker-mcp-net`, IPC privat, `no-new-privileges` | `mounts_match: true`; primäres Netz `ck-worker-internal`, IPC privat, `no-new-privileges` |
| Limits | Default 8192 / Max 16384 Tokens; Default 60000 / Max 210000 ms; lokale Frist 210000 ms | `WORKER_MCP_MAX_OUTPUT_TOKENS=16384`, `MAX_TIMEOUT_MS=210000`, `DEADLINE_SECONDS=240` |
| Weitere Proben | Modellkatalog `unavailable`; Logs ohne Fehlerterme | OAuth `[401, 200, 200]`; ein `timeout`-Logterm; Compose 2.20.1-6047-g6817716, 3 Compose-Dateien |

Weitere lesende Befunde:

- **Generation 2**, `pending: null`, `integrity: true`, `qualified: true`,
  `installation: af7791bfee6c8b2c27842104b7ac5091`,
  `platform: 8f57ae44…`; letzte Aktion `deploy ck-mcp` mit Vorgang
  `3bd2ef92…`.
- **Vorhandenes Backup** `3bd2ef92aa5da8f25589f2b6bb91c013d9a4bafb3496d3d2cdad922a6e4e9d8a`,
  erstellt 2026-12-14 10:20 UTC, `files: 2` für die Sicherungsgruppe CK+Worker.
  Die zentrale API weist es über `verified.json` als geprüft aus; eine
  Restore-Probe auf der NAS ist **nicht** belegt. `plan restore` für beide
  Dienste wurde erfolgreich erzeugt (CK `74edd014…`, Worker `8c2ee2b3…`).
- **Aktuelles Rückbauziel vor dem Deploy:** `plan rollback ck-mcp` liefert Hash
  `2f1cc1e8…`, würde aber den exited/unhealthy Vorgänger `f03c96e5…` starten;
  dieses Ziel ist für einen v0.0.6-Rückweg **nicht** geeignet. `plan rollback
  worker-mcp` wird mit `no retained predecessor` abgelehnt. Nach dem v0.0.6-Deploy
  wird der jeweils dann laufende Container (`b849…`/`b5701f14…` bzw.
  `fe3ad0fe…`/`5b412765…`) automatisch zum verwalteten Vorgänger.
- **Backup-Pläne** (vor Update): CK `87331354…`, Worker `d07d1f97…`; beide
  umfassen die Sicherungsgruppe `["ck-mcp","worker-mcp"]` und ein Kaltbackup.
  **Alle diese Plan-Hashes sind vor dem Verwaltungsupdate nur dokumentarisch und
  danach ungültig.**
- **Modellstatus `unavailable`:** `diagnose worker-mcp` kann den konfigurierten
  LAN-Katalog derzeit nicht erreichen. `control.run` lehnt einen Worker-Deploy
  vor jedem Backup/Switch mit „worker model unavailable“ ab. Das ist ein
  Betriebsblocker, kein Implementierungsfehler dieses Arbeitspakets.
- **Grenzen der Lese-API:** Image-Labels/Container-Labels werden von `status`
  und `diagnose` nicht ausgegeben; die Quellrevision von `b5701f14…` ist daher
  nicht belegbar. Der Lauf am 14.12.2026 erfolgte über die zentrale Verwaltung;
  als Stand kommen die v0.0.5-App (`55fccc7`/`dbae21b`) oder ein Stand mit dem
  bereits in `main` enthaltenen Telegram-Forum (`cc9707d`, zusätzliche Tools
  `openclaw_topics_get/update`) in Betracht. Diese Einordnung ist ausdrücklich
  **Inferenz**, keine belegte Revisionszuordnung; das Rückbauziel kann je nach
  Stand zusätzliche CK-Tools enthalten oder verlieren.
- **Datenbankzustand:** Die zentrale Lese-API bietet keine direkte
  SQLite-Inspektion. Direkt belegt sind der Healthcheck mit DB-Lesezugriff, die
  OAuth-Proben `[401, 200, 200]`, das `verified.json` des vorhandenen Backups und
  die Restore-Pläne; Schema-Version und Zeilenzahlen des laufenden
  Produktivstands wurden nicht gelesen. Sie sind über die Restore-Probe des im
  Wartungsfenster erzeugten Backups zu verifizieren.

## 3 · NAS-Deployment-Rezepte und Verwaltungsupdate

### 3.1 Belegter Ausgangsstand

Die installierte Verwaltung ließ sich exakt rekonstruieren: Aus
`dbae21b`-Nas-Code, den gepinnten Launchern und den v0.0.5-Dockerfiles
(`55fccc7`, `07063f3`, `openportfolio` `9a68af03…`) ergibt sich Bundle
`492195ea2ae1c0db42aaa48e65d6fac3143969d56833707952904b5a11afb833`
(116.333 Byte) — identisch zum im Betreiberarchiv dokumentierten
Installationsstand. Damit ist belegt:

- Die installierte `operations.py` (`c6072f31…`) enthält **kein**
  `downgrade_worker_ledger` und kein CK-Build-Argument für Revisionslabels.
- Die installierten Dockerfiles sind die alten v0.0.5-Rezepte
  (`ck-mcp` `299da8b6…`, `worker-mcp` `2244e449…`), nicht die Kandidaten-Rezepte.
- Die Integritätsprüfung der NAS belegt nur Übereinstimmung mit dem eigenen
  Baseline; sie belegt **nicht** Übereinstimmung mit dem lokalen Verwaltungs- und
  Rezeptstand. Ohne Update würde ein NAS-Build die alten Dockerfiles verwenden
  und der Rollback das Schema-3-Ledger nicht konvertieren.

### 3.2 Umsetzung in `mcp-server`

- **Rezepttrennung:** `RECIPES` bindet die aktuellen Build-Rezepte
  (`ck-mcp` `3d3fb285c7305c5569c89bdd487f40fca04cbe804a557a79cb62ef69042f775e`,
  `worker-mcp` `05ea2026e0b17603250af37b0634e5c3c86c345c822cefd9751db8e2573e3bf8`,
  `openportfolio` `9a68af0317fa9e2e8079de8f6552ca1e69de5e3aad014cba25dc0210be7c4310`).
  `ARCHIVED_RECIPES` hält die v0.0.5-Rezepte (`ck-mcp` `299da8b6…`,
  `worker-mcp` `2244e449…`) ausschließlich für `nas qualify`; ein neuer Build
  akzeptiert sie nicht. Die Launcher-Pins blieben unverändert
  (`backup.py` `0ad4d1d6…`, `release.py` `08053864…`).
- **CK-Revisionslabel:** `Dockerfile` akzeptiert `VERSION` und `SOURCE_SHA` und
  setzt `org.opencontainers.image.title/description/version/revision`. Die
  NAS-Buildfunktion übergibt `SOURCE_SHA=<Voll-SHA>` und `VERSION=git-<12>` nun
  für CK und Worker; der Worker hatte beides bereits.
- **Kanonische Quellen:** `source()` liest ausschließlich Git-Blobs und lehnt
  CRLF in **allen** Quellen ab (vorher nur für Go-Dateien). `nas qualify` bleibt
  über `ARCHIVED_RECIPES` an die v0.0.5-Archive gebunden und meldet weiterhin
  CK 15/15, Worker 60/60 bytegleich; `abschluss-c1` weicht nur durch CRLF ab.
- **Installierte Artefakte:** `status` liefert unter `artifacts` die SHA-256-Werte
  der acht installierten Verwaltungs-/Rezeptdateien. `nas plan` warnt, wenn sie
  fehlen oder abweichen; `nas apply build`, `deploy`, `promote` und `rollback`
  verweigern vorher jede Änderung. `nas plan build` bleibt lesbar und zeigt die
  Warnung; die Ablehnung ist real beobachtet (`apply build` vor Update, Exit 1).
- **Einmaliges Update:** Neues `nas-admin/install/update.py` und
  `nas update --check` / `nas update --approved <Update-Digest>`. Das Update
  bindet die acht alten Artefakthashes (`INSTALLED_ARTIFACTS`) und die acht
  neuen, prüft `qualified`/`integrity`/offene Vorgänge und die laufenden Dienste
  über `managed`/`mounts_match` (nicht über die Installationszeit-Container-IDs,
  die ein späterer Deploy legitim verschiebt), verlangt die erwartete
  sudo-Policy, legt unter `/volume1/@nas-ops/admin-update-*` eine root-private
  Sicherung an, ersetzt die Dateien atomar, aktualisiert die
  Integritätsbaseline, führt Lese- und ungültigen Schreib-Selbsttest aus und
  stellt bei jedem Fehler die alte Verwaltung wieder her. Es entstehen keine
  neuen Schlüssel, Benutzer, Listener, Proxy-Regeln oder dauerhaften
  sudo-Regeln; die bestehende Policy und die argumentlosen Einstiegspunkte
  bleiben unverändert. Ein harter Abbruch wird über den Rettungszugang aus der
  Sicherung behandelt; es gibt keinen automatischen Wiederanlauf.
- **Tests:** `tests/test_nas_deployment.py`, `tests/test_nas_update.py`,
  `tests/test_worker_rollback_contract.py` — 81 Tests; Regressionstests für
  Rezepttrennung, CRLF-Ablehnung, CK-Labels, Build-Argumente beider Dienste,
  Update-Manifest, Alt-Hash-Ablehnung, Erfolg, automatischen Rückweg und
  veraltete Baseline-Container-IDs (Fix nach unabhängigem Gegenbefund).

### 3.3 Vorbereiteter Stand und Plan-Builds

| Gegenstand | Wert |
|---|---|
| Installiertes Alt-Bundle | `492195ea2ae1c0db42aaa48e65d6fac3143969d56833707952904b5a11afb833` |
| Vorbereitetes Update-Bundle | `19d2c4e3ffd0ac449e414ed113b2e4cc6354440d29891d7f1ee68e56de183ffa` (125.748 B) |
| Frischer Installer (`nas check`) | `4b29b8f7f58e37e46f728dee1ddfb0bad6c338408a8f36a4da6f6c560c79db26` (119.809 B) |
| `nas check` | Exit 0; Installer wird nur für Neuanlage verwendet, nicht für das Update |
| `nas qualify` | Exit 0; CK 15/15 und Worker 60/60 im kanonischen Archiv identisch; `abschluss-c1` nur CRLF |
| `nas update --check` | Exit 0; `installed_bundle` alt, `installed_artifacts: null`, Warnung erwartet; Update-Digest exakt `19d2c4e3…` |
| `plan build worker-mcp --target ec4abac…` | Exit 0; Plan `d8efb84de7b4cd1167090ea14869339c65c04678b9e67928e174cc4fcd202542`; Warnung: installierte Artefakte nicht verifizierbar |
| `plan build ck-mcp --target d455e6d…` | Exit 0; Plan `1f42768e5613fde1291c1a8926a050508e1e23abe3c4b3e144aef37c35fba6cf`; Warnung: installierte Artefakte nicht verifizierbar |

Die beiden Build-Pläne sind **vor** dem Verwaltungsupdate erzeugt und wegen der
Warnung nicht ausführbar. Nach dem Update sind sie neu zu erzeugen; ihre dann
gültigen Hashes werden erst im freigegebenen Wartungsfenster gebildet. Der
Update-Digest ist kein `plan`-Hash.

**Exakt vorbereiteter NAS-Schritt (zurückgestellt, nicht ausgeführt):**
`python -B nas-admin/local_cli.py update --approved 19d2c4e3ffd0ac449e414ed113b2e4cc6354440d29891d7f1ee68e56de183ffa`.
Voraussetzungen: unabhängiger Rettungszugang, kein offener Vorgang, bestätigte
Integrität, freigegebenes Wartungsfenster; das Update erwartet die interaktive
sudo-Konsole. Nach Erfolg erwartet `status` unveränderte Container/Generation,
`integrity`/`qualified` true und `artifacts` = `control.py` `88467401…`,
`operations.py` `63235690…`, `resources.py` `7b0ee505…`, `backup.py`
`0ad4d1d6…`, `release.py` `08053864…`, `ck-mcp.Dockerfile` `3d3fb285…`,
`worker-mcp.Dockerfile` `05ea2026…`, `openportfolio.Dockerfile` `9a68af03…`.
Bei jeder Abweichung oder Fehlermeldung: Status prüfen, nicht wiederholen,
Rettungszugang/Sicherung verwenden.

**Restrisiko:** Das Update wurde auf Windows mit synthetischen Installationen
getestet, nicht auf DSM/Python 3.8 ausgeführt. Python-3.8-AST-Prüfung, die
bestehenden Rollback-Simulationen (3/3) und die Hash-Bindung sind belegt; die
erstmalige Ausführung auf der NAS bleibt ein kontrollierter, freizugebender
Schritt mit Rettungszugang.

## 4 · Finale Release-Images

### 4.1 Quellstände und Zusammensetzung

| Dienst | Release-Commit | Dockerfile | Quellinventar | Payload-SHA-256 |
|---|---|---|---|---|
| Worker MCP | `ec4abacda21f0d1ab55f7f92867ac071e45bd4ce` | `05ea2026…` | 97 Dateien / 1.247.335 B | `c17ef7f4d2751c307b42b03fabc99ca676f9633ea4a8746d2f43693ca0d6424c` |
| CK MCP | `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` | `3d3fb285…` | 16 Dateien / 467.262 B | `d493029e5b5c2f5bef7ca025a92b992bd18ab0ab68a67a24c21c9a938b998d83` |

Der Worker-Release-Commit enthält die AP-C/D-Implementierung und die AP-D-Doku;
gegenüber `46d19aa` sind nur Dokumentationsdateien geändert. Der CK-Release-Commit
`d455e6d` enthält die AP-D-Implementierung, die AP-E-Rezepte/Labels/Verwaltung
sowie den Preflight-Fix; `19af9f6` ist der getrennte CK-Doku-Commit. Die
App-Dateien des CK-Images sind identisch zu `deb59f5`; die frühere
Phase-5b-Abweichung (`13f2bda` mit neun CRLF-Dateien und fünf inhaltlich
abweichenden App-Dateien) ist damit beseitigt.

Die Quellen wurden ausschließlich als kanonische Git-Blobs exportiert
(`git -c core.autocrlf=false archive`); der Export umfasst Worker 204/204 und CK
87/87 Dateien ohne CRLF. Der normale Windows-Arbeitsbaum hätte bei CK wegen
`core.autocrlf=true` CRLF geliefert und wurde nicht als Buildquelle verwendet.
`ck-oauth-work/` und `feature/oauth-multi-client` sind nicht enthalten.
`codex/telegram-forum` (`cc9707d`) ist bereits Vorfahr von `main`/`d455e6d` und
daher Bestandteil des CK-Stands; der Branch wurde nicht verändert.

### 4.2 Images

Gebaut mit lokal vorhandenen, digest-gepinnten Basisimages und `--pull=false`:

| Merkmal | Worker | CK |
|---|---|---|
| Tag | `worker-mcp:v0.0.6` | `ck-mcp:v0.0.6` |
| Image-ID (Manifest-Liste) | `sha256:ba361dbbd72e1d4e2a603292822bade4979e719ddd5bc20187e1e88cf4f86622` | `sha256:834087b477e3b236fdf054ff53fac28e16841b7eec9b8af078100f5644e71491` |
| Config-Digest | `sha256:3c2f13e35b41cfb8072179ebebb0b06eda3b34706abe84648ac19bd6265796d3` | `sha256:60fd24b85c66bb2275773a5288e4ac312b4b7e0c33ef4e95369f46ce98218049` |
| Größe | 47,4 MB | 333 MB |
| Labels | `title=worker-mcp`, `version=git-ec4abacda21f`, `revision=ec4abacda21f0d1ab55f7f92867ac071e45bd4ce`, `worker-mcp.ledger-downgrade=3-to-2` | `title=ck-mcp`, `version=git-d455e6da4fb8`, `revision=d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` |
| Laufzeit | UID/GID `10001:10001`, Alpine 3.23.8, Go 1.27.5 statisch (`CGO_ENABLED=0`) | User `mcp` (UID 10001), Debian 13.8, Python 3.13.18 |
| Basis | `golang:1.27.5-alpine@sha256:116c17d8…`, `alpine:3.23@sha256:469c9ea4…` | `python:3.13-slim-trixie@sha256:168d3a5d…` |

Die Basisimages waren lokal vorhanden (das Go-Alpine-Image unter dem
Digest-Referenznamen `golang@sha256:116c17d8…`), der Build verwendete
`--pull=false` und keinen beweglichen Tag. Lokale Images sind Referenz- und
Qualifikationsartefakte; die NAS baut beim `deploy` aus demselben Commit und
installierten Dockerfile eigene `nas-ops-*`-Images mit eigenen IDs. Wegen
`apt-get upgrade`/`apk upgrade` können deren OS-Paketstände abweichen.

### 4.3 Provenienz und Abhängigkeiten

- **CK:** 16/16 App-Dateien im finalen Image sind roh bytegleich zu
  `git show d455e6d:<Pfad>` (LF, 467.262 B). Das finale Image wurde nach dem
  Preflight-Fix aus `d455e6d` neu gebaut; die App-Layer sind unverändert.
- **Worker:** Export 204/204 == Git-Tree `ec4abac`. Ein unabhängiger Build aus
  `ec4abac` mit Go 1.27.5 ergab ein 14.340.256 Byte großes Binary mit nur 59 Byte
  Unterschied im Go-Build-ID-Bereich; Buildinfo, Abhängigkeiten und Strings sind
  identisch. Die exakte Build-ID benötigt dieselbe Build-Umgebung.
- **Abhängigkeiten:** Worker `go.mod`/`go.sum` gepinnt, `go mod download`,
  `-mod=readonly`, `-trimpath -buildvcs=false`. CK `requirements.txt` mit 43 Pins
  und 736 `--hash=sha256:`-Zeilen, `pip install --require-hashes`, `pip check`,
  danach Entfernung von pip/ensurepip; 41 Distributionen installiert.
- **Reproduzierbarkeit:** App-Dateien, Python-Paketlayer und Go-Binary-Inhalt
  (bis Build-ID) sind reproduzierbar. Die **OS-Layer sind es nicht**:
  `apt-get upgrade`/`apk upgrade`, ungepinnte `ca-certificates`/`tzdata` und
  bewegliche Distribution-Repositorys. Belegt ist eine Drift zwischen Phase 5b
  und final bei CK (`passwd`/`login.defs` `1:4.17.4-2+deb13u1` →
  `1:4.17.5-0+deb13u1`; 85 OS-Pakete und 41 Python-Pakete gleich). Image-Digests
  sind daher nicht garantiert. Für v0.0.6 wurden keine weiteren
  Dockerfile-Umbauten (Paket-Snapshots o. Ä.) vorgenommen.
- **Container-Label-Hinweis:** Die zentrale Umschaltung übernimmt die effektive
  Container-Konfiguration inklusive Labels des Vorgängers. Container-Labels können
  deshalb eine alte Revision zeigen; Image-ID und Image-Labels sind maßgeblich.
  Das neue Ledger-Downgrade-Label wird aus dem Image am Container ergänzt und
  wurde im Docker-Test bestätigt.

## 5 · Sicherheitsprüfung

### 5.1 Scanner, Datenstand und Methode

- Trivy **0.77.0**, `aquasec/trivy:latest` = `sha256:6c905f47…`; DB-Update von
  `mirror.gcr.io/aquasec/trivy-db:2` in einen separaten Cache; **DB-UpdatedAt
  `2026-12-15T19:06:38Z`**, Scans offline mit `--skip-db-update`.
- Gescannt wurden die finalen lokalen Images mit `--image-src docker
  --scanners vuln,secret` **ohne** `--ignore-unfixed`; zusätzlich
  `--ignore-unfixed` nur als Vergleich, Secret-Scan separat und CycloneDX-SBOM.
- Das finale CK-Image `834087b4…` wurde nach dem Preflight-Fix mit demselben
  DB-Snapshot erneut ungefiltert gescannt; das Ergebnis ist identisch zur
  vorherigen CK-Image-ID `555b4192…` (nur Labels/Commit geändert).
- Eine unabhängige Gegenprüfung mit demselben DB-Snapshot bestätigte für
  `834087b4…` **48 HIGH / 0 CRITICAL / 0 Secrets / 198 gesamt / 0 Fixes** und
  eine identische Vulnerabilitäts-Multimenge; Worker `ba361dbb…` wurde
  unabhängig mit **0 Findings** bestätigt. Paketbestand (87 OS-, 41
  Python-Pakete) und Laufzeit-Libs sind gegenüber `555b4192…` unverändert.

### 5.2 Ergebnis

| Image | LOW | MEDIUM | HIGH | CRITICAL | UNKNOWN | Gesamt | Secrets | Fixes |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `worker-mcp:v0.0.6` (`ba361dbb…`) | 0 | 0 | **0** | **0** | 0 | 0 | 0 | – |
| `ck-mcp:v0.0.6` (`834087b4…`) | 68 | 60 | **48** | **0** | 22 | 198 | 0 | **0** |

- CK: 48 Findings, **12 CVE-IDs, 19 Binärpakete, 7 Gruppen, keine
  `FixedVersion`**; 47 `affected`, 1 `fix_deferred` (`perl-base`,
  CVE-2026-9538). `--ignore-unfixed` liefert 0 Findings, weil alle 198
  CK-Findings unfixed sind; **„0 HIGH/CRITICAL“ ist nur mit diesem Filter
  korrekt und wird hier nicht als Ergebnis behauptet.**
- Der historische Phase-5b-Bericht nannte „0 HIGH/0 CRITICAL“ auf Basis von
  `--ignore-unfixed`; ungefiltert waren es 47 (alte DB) bzw. 48 (aktuelle DB).
  Phase 5c und dieser Bericht korrigieren das ausdrücklich.
- **47 → 48:** Die 47 in Phase 5c gemeldeten HIGH-Befunde (11 CVE-IDs) sind
  unverändert vorhanden. Mit der aktualisierten DB kommt **CVE-2026-91094**
  (`dpkg 1.22.22`, HIGH, `affected`, kein Fix) hinzu. Die Differenz ist
  DB-Datenstand, nicht Image-Änderung; das Phase-5b-Image zeigt mit neuer DB
  ebenfalls 48 HIGH.
- SBOM: CycloneDX 1.7 mit 129 Komponenten (CK) bzw. 38 Komponenten (Worker).
  Die reine Komponenten-SBOM enthält 0 Vulnerability-Einträge; eine zusätzliche
  SBOM mit `--scanners vuln` enthält 98 Einträge. Worker: 0 Findings, 0 Secrets.

**CK-Gruppen (48 HIGH):**

| Gruppe | Pakete | Findings | CVEs |
|---|---|---:|---|
| util-linux | 9 (`bsdutils`, `libblkid1`, `liblastlog2-2`, `libmount1`, `libsmartcols1`, `libuuid1`, `login`, `mount`, `util-linux`) | 36 | CVE-2026-76642, -78408, -78409, -78410 |
| libsqlite3-0 | 1 | 3 | CVE-2026-119373, -119374, -119379 |
| ncurses | 4 | 4 | CVE-2025-69720 |
| libacl1 | 1 | 1 | CVE-2026-54369 |
| systemd | 2 | 2 | CVE-2026-16742 |
| perl-base | 1 | 1 | CVE-2026-9538 (`fix_deferred`) |
| dpkg | 1 | 1 | CVE-2026-91094 |

### 5.3 Tatsächliche Betroffenheit, Erreichbarkeit und Restrisiko

Die Servicekonfiguration des CK-Containers: UID 10001, `cap_drop: ALL`,
`no-new-privileges`, kein Shell-/Exec-Endpunkt, kein `privileged`, keine
Host-Namespaces; das Repo-Compose setzt kein `read_only`/`pids_limit` (eine
künftige Härtung wäre eine eigene Änderung). Der Dienst ruft `yt-dlp` als
einzigen Subprozess mit fester Argv-Liste, `--`-Trenner, validierter
`video_id`-Regex und ohne Shell auf. Das Image enthält gleichwohl Shell,
Coreutils, `perl`, `dpkg`, `mount`, `su`; „kein Shell-Zugang“ gilt für die
Dienstoberfläche, nicht für Post-Exploitation.

- **Korrektur der Phase-5c-Annahme zu SQLite:** `_sqlite3` linkt dynamisch gegen
  System-`libsqlite3.so.0` (`sqlite3.sqlite_version = 3.46.1`); es gibt keine
  mitgelieferte Python-eigene SQLite-Bibliothek. `libsqlite3` ist im
  Hauptprozess und im `yt-dlp`-Subprozess geladen. Die drei SQLite-CVEs sind
  dennoch über die Dienstschnittstelle nicht auslösbar: keine FTS5-/Session-
  Nutzung, kein `load_extension`, kein DB-Upload, keine Roh-SQL-Schnittstelle,
  parametrisierte Abfragen, feste DB-Pfade, Dateien `0600`/Verzeichnis `0700`.
  **Restrisiko mittel**, falls künftig eine präparierte DB nach `/data` gelangt
  oder Code als UID 10001 ausgeführt wird.
- **util-linux:** Nur `libuuid1` ist geladen; die vier CVEs betreffen
  `nsenter`/Mount/`login`, nicht libuuid. Die übrigen 32 Findings betreffen
  nicht geladene/aufgerufene Werkzeuge. `cap_drop ALL`,
  `no-new-privileges` und UID 10001 neutralisieren die setuid-Werkzeuge; kein
  `CAP_SYS_ADMIN`; `/etc/fstab` ist root-eigen.
- **ncurses, libacl, systemd, perl, dpkg:** nicht geladen/aufgerufen; die
  jeweiligen Trigger (`infocmp`, privilegierter libacl-Pfad, `systemd-homed`,
  Archive::Tar, Quilt-Paketentpackung) existieren im Dienst nicht.
- **Gesamtbewertung:** Unter der aktuellen Härtung ist für die 48 HIGH kein
  konkreter Remote-Ausnutzungspfad durch den CK-Dienst erkennbar; die
  Erreichbarkeitsbewertung je Gruppe ist **niedrig**. Das ist **keine**
  Befundfreiheit. Verbleibende Risiken: unfixed Base-CVEs bis zu einem Rebuild
  mit Fixes; geladenes `libsqlite3` bei Dateischreib-/Code-Exec-Zugriff;
  generische Post-Exploitation-Fläche; die App-/`yt-dlp`-Angriffsfläche ist von
  diesen Base-Findings nicht abgedeckt. Die DB ist ein Datenstand; neue CVEs
  oder Fixes ändern die Zahlen.
- **Mitigationen:** Härtung beibehalten; ungefilterten Scan und SBOM als Anlage;
  DB-Volume nicht für Dritte beschreibbar halten; keine fremden DB-Dateien
  einspielen; keine neuen Shell-/Paket-/Mount-Funktionen ohne Neubewertung; bei
  verfügbaren Fixes über den normalen Release-Weg neu bauen (dann greift
  `apt-get upgrade`/`apk upgrade` ohne Dockerfile-Änderung). `--ignore-unfixed`
  bleibt ausschließlich Vergleichsfilter.

**Betreiberentscheidung erforderlich:** Akzeptanz der 48 ungepatchten
HIGH-Befunde (0 CRITICAL) auf Basis dieser Bewertung; die Entscheidung ist
ausdrücklich zu dokumentieren und ersetzt keine technische Behebung. Bei der
NAS-Generalprobe/am Deployment-Tag sind DB zu aktualisieren und die
tatsächlich gebauten NAS-Images erneut ungefiltert zu scannen; OS-Paketdrift
kann die Zusammensetzung ändern.

## 6 · Backup, Migration und Rollback

### 6.1 Belegte Verträge und lokale Nachweise

- **Sicherungsgruppe:** CK und Worker werden gemeinsam gesichert; der Ablauf
  stoppt CK, dann Worker, sichert beide `/data`-Volumes, prüft SQLite-Integrität,
  OAuth-Signaturschlüssel und offene Worker-Aufträge und startet Worker vor CK.
  `verified.json` enthält Archivdigests und die Dienstgruppe. Die vorhandene
  Sicherung `3bd2ef92…` (`files=2`) wurde am 14.12.2026 vom Deploy erzeugt; sie
  ist über die Verwaltung verifiziert, aber nicht auf der NAS restore-getestet.
- **Restore:** `nas apply restore <Dienst> --target <Backup-ID>` rekonstruiert
  ausschließlich in ein neues privates Verzeichnis (`restore-<Vorgang>`), prüft
  Archivdigests, schreibt `metadata.jsonl` und `complete`; es schaltet keine
  Produktionsdaten um. Die lokale bytegleiche Wiederherstellung aus AP C bleibt
  gültig; für die neuen Backups sind Restore-Pläne vorbereitet. Die
  Produktivumschaltung auf wiederhergestellte Daten ist eine eigene
  Betreiberentscheidung; zwischenzeitliche Aufträge/Credits/OAuth-Änderungen
  sind vorher abzugleichen.
- **Ledger-Downgrade:** Der v0.0.6-Aufstieg nutzt Schema 3; v0.0.5 liest nur
  Schema 2. `ledger.Downgrade` erstellt ein verifiziertes Backup, prüft
  Integrität und offene Versuche und schreibt Schema 2. Die zentrale Verwaltung
  prüft am laufenden Worker das Label `worker-mcp.ledger-downgrade:3-to-2` und
  führt vor dem Umbenennen/Starten des Vorgängers einen isolierten Container
  (`--network none --read-only --security-opt no-new-privileges`, UID 10001)
  gegen das Datenvolume aus; Fehler brechen vor jedem Rename/Start ab.
- **Erneute Nachweise:** `scripts/schema_rollback_proof.py` bestand; der
  erweiterte Proof bestand **17/17** (Upgrade 2→3, v0.0.5 lehnt Schema 3 ab,
  Downgrade-Backup, Erhalt von Aufträgen/Versuchen/Reservierungen/Sperren/
  Events, v0.0.5 liest Schema 2, idempotenter Downgrade, Verweigerung bei
  `held`/`sent`/`reserved`/`unresolved`, keine Änderung an Schema 3, kein
  Backup). Ein Docker-Test mit dem finalen Worker-Image `ba361dbb…` bestätigte
  die exakte Hilfe-Invokation (`schema_version=2 changed=true
  backup=/data/worker.sqlite3.schema3-… requests=1 attempts=1 reservations=2
  blocks=1 events=1`); `held` → Exit 1, kein Backup, Schema bleibt 3.
  Rollback-/Abbruch-/Recover-Simulationen mit echtem `control.py` bestanden
  **3/3** (Downgrade-Fehler: nur Stop+Run, kein Rename/Start, `pending` bleibt,
  `recover` startet v0.0.6; Vorgänger-Health-Fehler: v0.0.6 als `-nas-failed`,
  `recover` wiederholt Vorgänger; Erfolgspfad).
- **Aktuell gültige Rückbauziele:** nach dem v0.0.6-Deploy Worker
  `fe3ad0fe…`/`5b412765…` (`07063f3`) und CK `b849…`/`b5701f14…`. Der jetzige
  CK-Vorgänger `f03c96e5…` ist exited/unhealthy und kein gültiges Ziel. Vor
  jedem Rollback sind Ziel und Plan-Hash über `nas status`/`plan rollback` zu
  bestätigen.

### 6.2 Deployment- und Rollback-Plan (vorbereitet, nicht ausgeführt)

**Reihenfolge:** Stage 0 NAS-Verwaltung aktualisieren → Stage 1 Worker deployen
(inkl. Kaltbackup und Restore-Probe) → Stage 2 CK deployen. **Rückweg:** CK
zuerst, dann Worker. Jeder Schritt mit eigener ausdrücklicher Freigabe,
unverändertem Hash, einmalig; nach Abbruch/Timeout zuerst `nas status`.

- **Stage 0 (NAS-Update):** `nas update --check`; Manifest und Update-Digest
  `19d2c4e3…` prüfen; `nas update --approved 19d2c4e3…`; danach Status:
  `qualified`/`integrity` true, `pending: null`, unveränderte Container/Generation,
  `artifacts` = acht Soll-Hashes, Audit `admin-update started` + `ok`, Sicherung
  `admin-update-*`. Keine Dienstumschaltung, kein Containerneustart erwartet.
  Danach alle Pläne neu erzeugen.
- **Stage 1 (Worker):** Voraussetzungen: Modellstatus `available` (derzeit
  `unavailable` → harter Blocker), keine offenen/in-flight/`held`/`unresolved`
  Aufträge, Status/Artefakte passend, Rettungszugang, freier Speicher.
  `plan deploy worker-mcp --target ec4abac…` → Freigabe `H_w` → `apply deploy
  … --approved H_w`. Ablauf: Build aus Git-Blobs + `worker-mcp.Dockerfile`
  `05ea2026…` und Build-Args; Kaltbackup beider Dienste (Backup-ID = `H_w`,
  `files=2`); Worker-Vorgänger `fe3ad0fe…`/`5b412765…`; Umschaltung mit gleichen
  Mounts/Netzen/Env; Health bis 125 s; `pending: null`. Abnahme: neue Image-ID,
  healthy, 0 Restarts/OOM, `previous` korrekt, Mounts/Netze/Rechte gleich, CK
  unverändert/healthy/OAuth `[401,200,200]`; **Restore-Probe auf `H_w`** in
  privaten Baum (Schema 3, Integrität, Zeilenzahlen, keine offenen Versuche,
  OAuth-Signaturschlüssel) als empfohlenes Gate; keine billigen/bezahlten
  Provider-Tests.
- **Stage 2 (CK):** Nach Worker-Gate: `plan deploy ck-mcp --target d455e6d…`
  → Freigabe `H_c` → `apply deploy … --approved H_c`. Ablauf: Build aus
  Git-Blobs + `ck-mcp.Dockerfile` `3d3fb285…`; Kaltbackup beider Dienste
  (Backup-ID = `H_c`); der alte CK-Vorgänger `4c316d…`/`f03c96e5…` wird
  archiviert, `b849…`/`b5701f14…` wird Vorgänger; Umschaltung mit gleichen
  Mounts/Secrets/Netzen; Health und `ck_probe == [401,200,200]`; `pending: null`.
  Abnahme: neue Image-ID, healthy, 0 Restarts/OOM, alte OAuth-Grants/Tokens
  funktionieren ohne neuen Grant, Admin-Scopes werden nicht beworben, normale
  Master-Clients sehen `worker_execute` + `worker_status`-Precheck, Admin-Tools
  sind verborgen; `worker_status`/Admin-Tools bleiben `NOT_CONFIGURED`, solange
  keine Admin-/Precheck-Token und Allowlists gemountet sind (beabsichtigt; kein
  neuer Secret-Mount in diesem Release). Worker bleibt healthy; Backups gelistet.
- **Rückweg R1 (CK zuerst):** Ledger/offene Aufträge prüfen; `plan rollback
  ck-mcp` → Freigabe `H_ck_rb` → `apply`. Keine Datenänderung; OAuth-Volume
  bleibt; zwischenzeitliche Grants/Tokens/Widerrufe bleiben erhalten; v0.0.6-CK
  wird als `synology-mcp-nas-failed` geparkt, `b849…` gestartet. Auf v0.0.5
  fehlen die sieben Worker-Verwaltungswerkzeuge (kein `NOT_CONFIGURED` für
  nicht vorhandene Werkzeuge); `worker_execute` bleibt kompatibel.
- **Rückweg R2 (Worker danach):** Voraussetzung: CK läuft bereits auf v0.0.5,
  keine offenen/gehaltenen Buchungen. `plan rollback worker-mcp` → Freigabe
  `H_w_rb` → `apply`. Ablauf: aktuellen v0.0.6-Worker stoppen; Label prüfen;
  isolierter Downgrade-Container mit aktuellem Image; Schema 3→2 mit Backup;
  bei jedem Fehler Abbruch **vor** Umbenennung/Start; sonst aktuellen als
  `worker-mcp-nas-failed` parken, `fe3ad0fe…` starten, healthy. Nachweis:
  `schema_version=2`, gleiche Zeilen/Beträge/Sperren, `events` erhalten,
  OAuth-Daten erhalten, keine offenen Versuche, Downgrade-Backup (`0600`,
  Schema 3, Integrität) dokumentieren. **`held`/`unresolved` sind derzeit nicht
  qualifiziert klärbar:** ein solcher Zustand führt nach dem Stoppen des Workers
  zum kontrollierten Abbruch vor Rename/Start; der Worker bleibt **gestoppt**,
  `pending=rollback`, erst `recover` startet v0.0.6 wieder. Zuerst externer
  Kostenabgleich; es gibt keinen automatischen Vorwärts-Rollback.
- **Downgrade-Backup-Nachweis (dokumentierte Lücke):** Das Backup liegt im
  Worker-Datenvolume als `/data/worker.sqlite3.schema3-<nano>.backup` (Schema 3,
  `0600`). `ops.rollback` verwirft derzeit die Rückgabe von
  `downgrade_worker_ledger`; der Pfad erscheint nicht in Status, Audit oder
  Rollback-Ergebnis. Nach dem Rollback sind Name, Größe, Schema und
  `integrity_check` über einen separaten lesenden Volume-Zugriff (Rettungszugang
  oder read-only Container auf dem Volume) zu prüfen und im Protokoll
  festzuhalten. Kein Datenverlustrisiko, aber eine Nachweislücke; eine spätere
  Hilfe-Erweiterung könnte den Pfad in Audit/Ergebnis aufnehmen (nicht Teil von
  v0.0.6).
- **Datenwiederherstellung (eigene Entscheidung):** nur bei Verlust/Korruption
  oder bewusstem Rücksprung; neues Volume, Metadaten/Rechte aus `metadata.jsonl`,
  Abgleich mit Sollwerten und zwischenzeitlichen Daten, separate
  Konfigurationsumschaltung; altes Volume bis zur Bestätigung erhalten; keine
  `down -v`, kein Löschen. Der Image-Rollback allein stellt keine alten Daten
  wieder her.
- **Kontrollierte Abbruchbedingungen:** Modellstatus nicht `available`; offene/
  gehaltene Aufträge; Backup- oder Restore-Probe-Fehler; Plan-Hash abweichend;
  Integritäts-/Artefaktabweichung; Downgrade-Verweigerung; fehlender Vorgänger
  oder Mount-Drift; Fehler nach Switch → `rollback` (nicht `recover`), nach
  fehlgeschlagenem `recover` Rettungszugang; nach jedem Abbruch/Timeout erst
  `status`, keine automatische Wiederholung, neue Freigabe.

### 6.3 Offene Lücken und Risiken

1. **Modellstatus `unavailable`:** blockiert Worker-Deploy; Betrieb muss den
   LAN-Katalog vor dem Wartungsfenster verfügbar machen.
2. **NAS-Update nicht ausgeführt:** einmalige Ausführung auf Produktion, nicht
   auf DSM erprobt; Rettungszugang/Sicherung erforderlich.
3. **`held`/`unresolved`:** kein qualifizierter Klärungs-/Settle-Pfad in
   v0.0.5/v0.0.6; Rollback wird nach dem Stoppen des Workers vor Rename/Start
   abgebrochen; der Worker bleibt gestoppt (`pending=rollback`), erst `recover`
   startet v0.0.6 wieder. Vor jedem Worker-Rollback Ledger-Zustand prüfen.
4. **Restore auf NAS:** nur isolierte Rekonstruktion; Produktivumschaltung
   manuell; vorhandenes Backup nicht auf NAS restore-getestet; Restore-Probe
   als Gate einplanen.
5. **CK-Vorgänger:** `b5701f14…` ist keinem Commit belegt zugeordnet; möglich
   sind `55fccc7`/`dbae21b` (v0.0.5-App) oder `cc9707d` (Telegram-Forum, bereits
   in `main`). Je nach Stand kann das Rückbauziel zusätzliche CK-Tools enthalten
   oder verlieren; Image-ID und Werkzeugliste nach dem Rollback sind maßgeblich.
6. **Keine NAS-Generalprobe:** Update, Build, Switch, Rollback und Restore
   wurden nicht auf der NAS durchgespielt; lokale Tests/Simulationen und
   Einzel-Nachweise ersetzen das nicht.
7. **Reproduzierbarkeit:** OS-Layer und Image-Digest nicht reproduzierbar;
   NAS-Builds können von den lokalen Referenzimages abweichen → dort erneut
   scannen/prüfen.
8. **Admin-Rechte:** Admin-Read/Write bleiben deaktiviert; F8-Restgrenze
   (Owner-Digest trennt Grants desselben `(sub, client_id)` nicht) und
   Admin-Aktivierung bleiben ein separater Auftrag. Qoder/OpenRouter bleiben
   deaktiviert; Token-Rotation vor 12.01.2027 bleibt eigenständig.
9. **Update-Implementierung:** auf Windows/Python 3.13 getestet, nicht auf
   DSM/Python 3.8 ausgeführt; AST-3.8-Prüfung und Rettungsweg belegt.
10. **Downgrade-Backup nicht im Audit:** `ops.rollback` verwirft die Rückgabe
    von `downgrade_worker_ledger`; der Backup-Pfad erscheint nicht in Status,
    Audit oder Rollback-Ergebnis. Nach dem Rollback über einen separaten
    lesenden Volume-Zugriff prüfen und protokollieren (Abschnitt 6.2); kein
    Datenverlustrisiko, aber eine Nachweislücke.
11. **Weitere Härtungshinweise:** `verify_status` prüft die Dienste aus
    `baseline["containers"]`; später enrollte Dienste sind nicht Teil dieser
    Prüfung. Die `private_parent`-ACL-Prüfung aus `bootstrap.py` wird beim
    Update nicht wiederholt. Das clientseitige Artefakt-Gate ergänzt die
    serverseitige `qualified`-/Approval-Prüfung, ersetzt sie nicht.

## 7 · Offline-Qualifikation

| Prüfung | Ergebnis | Dauer |
|---|---|---|
| Worker Go-Suite, kanonischer Export `ec4abac` (Go 1.27.5) | `gofmt -l .` leer, `go vet ./...` Exit 0; `go test ./... -count=1`: **23 Pakete ok, 2 ohne Tests**, 508 Top-Level + 457 Subtests, 5 Windows-Skips, 0 Fehler | 10,08 s |
| Worker Linux-Race, Dockerfile-Target `race` (gepinntes `golang:1.27.5-alpine`, CGO) | **22 Pakete ok, 1 ohne Tests**, 0 Fehler, **0 Race-Warnungen**; Test-Image `worker-mcp:ape-race-ec4abac` = `sha256:15cc33f96aa141cc0a6411f95f6b79611446aa5df225eb4c93ee7993c8c37f42` | Build 75,65 s; Test 65,9 s |
| Worker Linux-Race, voller Export/offline (`--network none`, `GOPROXY=off`, Go 1.27.5) | **23 Pakete ok, 2 ohne Tests**, 513 Top-Level + 457 Subtests, 0 Skips, 0 Fehler, **0 Race-Warnungen** | 47,59 s |
| CK-Regression final `d455e6d` (pytest 9.1.1) | **695 passed, 3 skipped, 0 failed** (Skips plattformbedingt: POSIX-Rechte/Symlink unter Windows) | 60,69 s |
| CK-Regression `07a1b7a` aus sauberem Export | 694 passed, 3 skipped; +1 Test durch Preflight-Fix | 60,27 s |
| CK- und Worker-Docker-Smoke | Eigene finale Prüfungen: CK **26/26** (`834087b4…`, inkl. LAN/External, Legacy, OAuth-Code+PKCE, Admin-Scopes, Admin-Write-Default); Worker **10/10** (`ba361dbb…`, Health, Mock-Order, Replay-Deduplizierung). Zusätzlicher unabhängiger Lauf: **44/44** (CK+Worker, echter Gateway, Mock-Provider) und CK-only **28/28** auf `07a1b7a`/`ec4abac` | 23–37 s |
| Gateway-E2E über echten MCP-Transport | **150/150** Prüfungen (Matrizen A–L + E-Baseline) auf finalen Commits `d455e6d` (CK) und `ec4abac` (Worker); Baseline `7cf80d5` reproduziert; 0 externe/bezahlte Inferenz; `repos_unchanged=True` | ~2–3 min |
| NAS-Regressionen | 81 Tests in `test_nas_deployment.py`, `test_nas_update.py`, `test_worker_rollback_contract.py`; in der CK-Gesamtsuite enthalten | 1,2 s |
| NAS-Vorbereitung | `nas check` Exit 0 (`4b29b8f7…`); `nas qualify` Exit 0; beide `plan build` Exit 0 mit Warnung; `apply build` vor Update Exit 1 mit Artefakt-Gate; `update --check` Exit 0 (`19d2c4e3…`) | – |
| Ledger-/Rollback | `schema_rollback_proof.py` bestanden; 17/17 erweiterte Proofs; Docker-Downgrade mit finalem Image; 3/3 Rollback-/Abbruch-/Recover-Simulationen; lokale Restore-/Backup-Nachweise aus AP C gelten unverändert | – |

**Wiederverwendung A–D:** Die AP-C/D-Ergebnisse (Ledger-/A/B-Logik, Gateway-
Autorisierung, 150/150-E2E-Grundlauf, Restore-/Backup-Nachweise) wurden nicht
entwertet: Worker-App-Code und CK-App-Code sind in den finalen Commits
unverändert; geändert wurden CK-Dockerfile-Labels, NAS-Verwaltung/Rezepte und
Tests. Die Go-/Race-/CK-Suiten sowie der Gateway-E2E wurden auf den finalen
Ständen wiederholt. Keine kostenpflichtigen Provider-Aufrufe; alle Provider
waren Mock oder Loopback-Stubs. Keine mutierende NAS-Aktion und kein Push; die
lesenden Aufrufe über die zentrale Verwaltung protokollieren wie vorgesehen im
root-privaten Audit, ändern aber weder Container noch Volumes, State oder
Generation.

**Grenzen:** Die E2E nutzt Loopback, synthetische OIDC-Clients/CIMD-Caches und
einen Loopback-OpenRouter-Stub; reale ChatGPT-/Codex-Identitäten, TLS/Reverse-
Proxy und echte Cloud-/Qoder-Routen bleiben Deployment-Abnahme. Docker-Smokes
bilden Compose-Limits nicht vollständig nach und liefen auf Docker Desktop 29.8;
die NAS hat Engine 24.0.2/Compose 2.20.1.

**Unabhängige Abschlussprüfung:** Hash-Kette, Images, Sicherheitszahlen, Tests,
Update-/Rollback-Mechanik und Scope wurden in einem isolierten Kontext
nachgerechnet; die Prüfung empfahl **GO für Arbeitspaket E**. Ihre
Dokumentationsbefunde — Abbruchzustand bei `held`/`unresolved`, Toolumfang auf
v0.0.5, CK-Vorgänger/Telegram-Forum und der Nachweisweg für das
Downgrade-Backup — sind in dieser Fassung korrigiert; ein Code- oder
Datenrisiko wurde nicht festgestellt.

## 8 · Noch erforderliche Betreiberfreigaben

1. **Stage 0 – NAS-Verwaltungsupdate:** Freigabe des exakten Update-Digests
   `19d2c4e3…` (125.748 B), Bestätigung der Alt-/Neu-Hashes, Rettungszugang und
   Wartungsfenster. Ausführung einmalig mit unverändertem Hash; danach
   `status`/`artifacts` prüfen und **alle** Pläne neu erzeugen.
2. **Sicherheitsrisiko:** ausdrückliche Akzeptanz der **48 ungepatchten HIGH**
   (0 CRITICAL) im CK-Basisimage unter den dokumentierten Bedingungen; keine
   „0 HIGH“-Behauptung. Bei Bedarf separaten Härtungsauftrag (Snapshot/Pinning,
   read_only, Paketentfernung) beschließen; nicht Teil von v0.0.6.
3. **Stage 1 – Worker-Deploy:** Behebung des Modellstatus (`available`), keine
   offenen/gehaltenen Aufträge, frisches Backup/Restore-Probe, Freigabe des
   nach dem Update erzeugten Worker-Deploy-Plans `H_w`, Akzeptanz der
   Ausfallzeit (Kaltbackup beider Dienste + Worker-Switch), erneuter
   ungefilterter Scan/SBOM des NAS-Images. Admin-/Qoder-/OpenRouter-Funktionen
   bleiben deaktiviert.
4. **Stage 2 – CK-Deploy:** Freigabe des nach Worker/Restore erzeugten
   CK-Deploy-Plans `H_c`, OAuth-/Tool-/Worker-Execute-Abnahme, Akzeptanz der
   Ausfallzeit (Kaltbackup + CK-Switch), erneuter Scan/SBOM des NAS-Images;
   Bestätigung, dass bestehende OAuth-Sitzungen/Tokens erhalten bleiben und
   keine Admin-Tokens/Allowlists gemountet werden.
5. **Rückweg:** Freigabe je Rollback-Plan (`H_ck_rb`, danach `H_w_rb`),
   Ledger-Vorprüfung ohne `held`/`unresolved`, Akzeptanz des kontrollierten
   Abbruchs (Worker bleibt gestoppt, `recover` startet v0.0.6 wieder) und der
   manuellen Restore-Entscheidung; Akzeptanz der Nachweislücke beim
   Downgrade-Backup (separater lesender Volume-Zugriff).
6. **Restrisiken:** Akzeptanz der Inferenz zum CK-Vorgänger `b5701f14…`
   (`55fccc7`/`dbae21b` oder `cc9707d`; mögliche zusätzliche Telegram-Tools),
   der nicht reproduzierbaren OS-Layer/Image-Digests, der fehlenden
   NAS-Generalprobe, der erstmaligen Update-Ausführung auf DSM/Python 3.8, der
   F8-Restgrenze (Admin bleibt aus) und der weiter offenen Token-Rotation vor
   dem 12.01.2027. P1-4 (reale Cloud-/Qoder-Laufzeit) und P1-6 (reale
   A/B-Messung) bleiben außerhalb von v0.0.6.
7. **Scope:** Kein Beginn von Arbeitspaket F; keine weiteren Client-
   Integrationen; keine Änderung persönlicher ChatGPT-/Codex-Einstellungen.

## 9 · Commits und Artefakte

| Gegenstand | Commit |
|---|---|
| Worker-Release (AP C/D, unverändert) | `ec4abacda21f0d1ab55f7f92867ac071e45bd4ce` |
| CK-Rezepte, CK-Label, NAS-Update (Initial) | `07a1b7a7c398b4c62f36a9325901d952e9fc9527` |
| CK-Dokumentation | `19af9f6afbd2d76466122c4451811d88dc1c246d` |
| CK-Preflight-Fix (Release-Commit) | `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` |
| Worker-Abschlussdokumentation AP E | lokaler Dokumentationscommit in `D:\worker-mcp` (Bericht, DEPLOYMENT, CHANGELOG/HANDOFF/ROADMAP) |
| Produktiver v0.0.5-Stand | Worker `07063f3…`, CK `55fccc7…` (CK aktuell `b5701f14…`) |

Artefakte außerhalb Git (privat, nicht veröffentlichen): Sicherheitsreports und
SBOMs unter `C:\Users\ccckk\AppData\Local\Temp\ape-security` (finale CK-Scans
`reports-v2/ck-d455e6d-{unfiltered,cyclonedx}.json`, unabhängige Gegenprüfung
`reports-v2/ck-d455e6d-independent-unfiltered.json`, Addendum im
`AP_E_SECURITY_REPORT.md`), Qualifikationslogs unter
`...\ape-qualification`, Deployment-/Rollback-Nachweise unter
`...\ape-deployment`, E2E-Bericht unter `...\ape-release\e2e-final3`. Eine
dauerhafte lokale Ablage der Freigabeunterlagen liegt unter
`D:\worker-ck-deployment\v0.0.6`.

## 10 · Abschlussbewertung

**GO für Arbeitspaket E.** Der tatsächliche Produktionsstand ist lesend belegt;
Rezepte und Dockerfiles sind getrennt und aktuell gebunden; das einmalige
Verwaltungsupdate ist hashgebunden vorbereitet und mit automatischem Rückweg
getestet; die finalen Images wurden aus eindeutigen, kanonischen Git-Revisionen
gebaut und byteweise geprüft; die Sicherheitsprüfung ist ungefiltert und
vollständig dokumentiert; Backup-, Migrations- und Rollback-Vertrag sind
vorbereitet und lokal erneut belegt; die Offline-Qualifikation ist grün.

**Keine Produktionsfreigabe.** v0.0.5 bleibt produktiv. Der Wechsel auf v0.0.6
erfordert die in Abschnitt 8 genannten Betreiberfreigaben, die Ausführung des
NAS-Updates, die Behebung des Modellstatus und die erneute Prüfung der
tatsächlich gebauten NAS-Images. Die 48 ungepatchten HIGH-Befunde sind
ausdrücklich zur Betreiberentscheidung vorgelegt; eine Befundfreiheit besteht
nicht. Arbeitspaket F wurde nicht begonnen. Kein Push, kein Deployment, keine
NAS-Schreiboperation, keine kostenpflichtigen Aufrufe. **STOP.**

## 11 · Korrektur- und Addendum-Hinweis (16.12.2026, nach finalem Gesamtreview)

**Klar markiertes Addendum; der historische Berichtstext oben bleibt als Stand
vom 16.12.2026 erhalten.** Verbindliche Quelle für die folgenden Korrekturen ist
der [finale Gesamtreview](V0_0_6_FINAL_RELEASE_REVIEW.md) §3.2 sowie die
zusammengeführte Fassung in [DEPLOYMENT.md](../../DEPLOYMENT.md) (Abschnitt
„Verbindliche Korrekturen aus dem finalen Gesamtreview (§3.2)“). Wo der Text
oben abweicht, gilt die Korrektur.

1. **H_w/H_prom_w ist ein Schema-2-Backup, kein Schema-3-Backup.** Abschnitt 6.2
   (Stage 1) nennt die Restore-Probe auf `H_w` „Schema 3“. Das Deploy-/Promote-
   Backup `H_w` wird **vor** dem Worker-Switch erstellt und enthält Schema 2
   (`07063f3`), keine `events`-Tabelle; Schema 3 entsteht erst mit dem Start des
   v0.0.6-Workers. `H_w` daher als Schema-2-Backup prüfen (Integrität,
   Zeilenzahlen, `held=0`, keine offenen Requests, OAuth-Signaturschlüssel).
   Schema 3/Events auf einem frischen Backup **nach** Stage 1 oder auf dem
   Kaltbackup des CK-Promote (`H_c`/`H_prom_c`) prüfen.
2. **Fehlendes Downgrade-Label überspringt die Wandlung.** Abschnitt 6.1/6.2
   legt nahe, ein fehlendes Label führe zum kontrollierten Abbruch. Tatsächlich
   liefert `downgrade_worker_ledger` bei fehlendem Label `None`, und der
   Rollback startet den Vorgänger **ohne Schema-3→2-Umwandlung**; nur ein
   **anderer Labelwert** als `3-to-2` bricht ab. Bei einem v0.0.6-Container mit
   Schema 3 wäre der Start von v0.0.5 auf Schema 3 ein Fehler. Vor jedem
   Worker-Rollback das Label `worker-mcp.ledger-downgrade=3-to-2` am laufenden
   Container per read-only `docker inspect`/Rettungszugang bestätigen; fehlt es,
   kein CLI-Rollback ohne Rettungsplan.
3. **Backup prüft nur `sent`/`reserved`, nicht `held`/`unresolved`.** Abschnitt
   6.1 beschreibt die Backup-Prüfung als Prüfung „offener Worker-Aufträge“. Der
   Backup-Launcher prüft SQLite-Integrität, OAuth-Signaturschlüssel und nur
   `attempts.state IN ('sent','reserved')`; `held`, `unresolved` und
   `in_progress` werden nicht abgelehnt. Eine **separate lesende
   Ledger-Prüfung** (Backup-Snapshot/Restore-Kopie oder read-only
   Volume-Zugang) ist Pflicht; Backup-Erfolg ist kein Nachweis.
4. **Stage-0-Abnahme.** Abschnitt 6.2 erwartet Audit `admin-update started` +
   `ok` und Sicherung `admin-update-*` über die CLI. Der Client leitet stdout in
   eine root-Reportdatei um; `NAS_OPS_UPDATED` und der Backup-Name sind über die
   CLI nicht sichtbar. Abnahme über Exit 0 + `nas status` (`artifacts` = acht
   Soll-Hashes, `integrity`/`qualified` true, `pending: null`, unveränderte
   Container/Generation); Audit und Backup über den Rettungszugang.
   `nas update --check` verifiziert die Alt-Hashes nicht; das tut erst `update`
   beim Apply.
5. **Precheck im ersten Deployment `NOT_CONFIGURED`.** Abschnitt 6.2 nennt dies
   bereits korrekt; verbindlich bleibt: ohne gemountetes
   `WORKER_MCP_PRECHECK_TOKEN_FILE` ist `worker_status` sichtbar, liefert aber
   `NOT_CONFIGURED`. Die AP-D-Erwartung eines funktionierenden Prechecks gilt
   nur mit separat aktiviertem Precheck (B10, vorbereitet, nicht ausgeführt).
6. **Container-Labels erben vom Vorgänger.** Abschnitt 4.3 ist korrekt: der neue
   Container erbt die Labels des Vorgängers; maßgeblich sind Image-ID und
   Image-Labels, das Downgrade-Label muss separat am Container bestätigt werden.
7. **Evidenz-Staleness.** `APE_QUALIFICATION_REPORT.md` nennt noch das alte
   CK-Image `555b4192…` (`07a1b7a`); final ist `834087b4…` (`d455e6d`).
   `verify-summary.json` enthält einen 62-stelligen Dockerfile-Hash; korrekt ist
   `3d3fb285c7305c5569c89bdd487f40fca04cbe804a557a79cb62ef69042f775e`. Der
   Deployment-Snapshot ist teilweise überholt; die Deployment-`README.md` regelt
   den Vorrang. Diese Punkte sind keine Code-Blocker, müssen aber vor
   Verwendung als Freigabe-Evidenz bereinigt werden.
8. **Neuer Endkandidat `919caec`.** Die Bild-/Payload-Angaben zu
   `ec4abac`/`ba361dbb…` in diesem Bericht sind historisch. Endkandidat ist
   Worker `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` (Image
   `sha256:e39c0aac…`, Config-Digest `f08c7960…`, Payload `2ae11011…`/98
   Dateien); CK bleibt `d455e6d`/`834087b4…`. Mit `919caec` ist die freie
   Provider-Reihenfolge umgesetzt (Standardprioritäten lokal 10, OpenRouter 20,
   Qoder 30; Cloud-first rein konfigurativ; Cloud-Gates unverändert). Pläne mit
   Ziel `ec4abac…` sind ungültig. Für den Endkandidaten belegt: Go-Suite
   (23 Pakete ok, 2 ohne Tests, 0 Fehler), Linux-Race-Suite (23 Pakete ok,
   davon 2 ohne Tests; 526 Top-Level + 470 Subtests bestanden, 0 Fehler,
   0 Race-Warnungen), ungefilterter Trivy-Scan **0 Vulnerabilities /
   0 Secrets** (SBOM 38 Komponenten), Worker-Docker-Smoke 10/10,
   Docker-Downgrade-Test mit `e39c0aac…` bestanden (Schema 3→2, Backup/
   Integrität, v0.0.5 liest Schema 2, `held` Exit 1 ohne Backup/Änderung;
   Ledger-/Downgrade-Code unverändert, 17/17-Proofs gelten weiter).
   Laufzeitqualifikation: [Provider-Order-Qualifikation](V0_0_6_PROVIDER_ORDER_QUALIFICATION.md)
   (GREEN gegen `919caec` 23/23 Checks bestanden, RED gegen `136a9c9` 14/23 mit
   9 erwarteten Rot-Checks; Loopback-Stubs, keine bezahlten Aufrufe); siehe auch
   [DEPLOYMENT.md](../../DEPLOYMENT.md).
9. **Reduzierte Lieferung.** Qoder-/OpenRouter-Live-Qualifikation und reale
   Codex-Credit-Einsparung sind nicht geliefert; v0.0.5 bleibt produktiv, die
   Betreiberfreigaben und die reale Abnahme stehen aus.
