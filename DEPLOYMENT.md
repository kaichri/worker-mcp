# Synology-Betriebsdokumentation

## Zentrale NAS-Verwaltung

Dienst-ID `worker-mcp`. Das Worker-Ledger und das gemeinsame interne Netz erhalten. Modellkatalog und Limits vor dem Wechsel prüfen. Bei einem gemeinsamen Release zuerst Worker, dann CK wechseln. Beim Rückbau die umgekehrte Reihenfolge einhalten.

Die zentrale Python-CLI liegt im CK-MCP-Checkout (lokaler Verzeichnisname `mcp-server`) unter `nas-admin/local_cli.py`. Codex, Antigravity, Qoder und lokale Agenten nutzen dieselben Aufrufe. Das zentrale Runbook steht in `docs/nas-deployment-management.md` dieses Checkouts. SSH-Schlüssel, Hostschlüssel und Zugangsparameter bleiben ausschließlich in der lokalen Betreiberkonfiguration.

Im beauftragten Umfang sind Status, Diagnose, Inventar und Planung lesend zulässig. Vor jeder Änderung dem Betreiber Ziel, Revision, Ausfallzeit, betroffene Dienste, Sicherungsumfang und Rückweg nennen. Erst nach ausdrücklicher Freigabe des konkreten Plans einmalig mit dessen unverändertem Hash ausführen. Nach Abbruch oder Timeout Status prüfen und vor jedem weiteren Eingriff erneut Zustimmung einholen. Ein Hash ersetzt keine Zustimmung. Manuelles Admin-sudo ist ausschließlich ein separat freizugebender Notfallweg.

Der Agent ruft die CLI direkt mit Python auf. Für die Leseoperationen gelten `status`, `diagnose <Dienst>`, `profiles <Dienst>` und `backups <Dienst>`. Für `build`, `deploy`, `configure`, `backup`, `restore` und `rollback` gilt einheitlich `plan <Aktion> <Dienst> [--target <Ziel>]`, nach Zustimmung `apply <Aktion> <Dienst> [--target <Ziel>] --approved <Plan-Hash>`. Restore rekonstruiert eine getrennte private Kopie. Ein Produktivdatenwechsel erfordert einen eigenen Abgleich. Ältere Anweisungen zur manuellen NAS-Verwaltung dienen nur der administrativen Wiederherstellung.

## Produktivstand v0.0.6 (16.12.2026)

**v0.0.6 ist produktiv gesetzt und minimal abgenommen.** Die Umschaltung erfolgte
über die zentrale NAS-Verwaltung nach ausdrücklicher Betreiberfreigabe; jede
Schreibaktion war hashgebunden. Keine Implementierungsänderung, kein weiterer
Review und keine zusätzlichen Inferenztests nach der Abnahme.

| Dienst | Aktiver Container | Aktives NAS-Image | Revision | Zustand |
| --- | --- | --- | --- | --- |
| Worker MCP | `c865f71a89ff209d7e1e095fd5e8a89704b4e85261bdef4c929edcd4c0d7abd6` | `sha256:4327f31eb2afc008c2956a74b4dde701461ea25c6bdf157186e4bc49934f8d49` | `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` | healthy, 0 Restarts, 0 OOM, `mounts_match=true`; Vorgänger `3d864f56c7a1…` (v0.0.5-Image mit Routen-Env) |
| CK MCP | `60e03cc9b56bbf5ba9e0053a5891304fd42612a389c400ce8508344faac99132` | `sha256:b36e313aafa68cce4373999b9a9862a54e97adbd904ba4cc5a8ca0fc022c9c7a` | `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` | healthy, 0 Restarts, OAuth `[401,200,200]`; Vorgänger `b849b41b83e0…` (v0.0.5-Image `b5701f14…`) |
| OpenClaw | `4aad0d7f5c50c576f91c2d776095a5d701a82d34db7815a374ccc08519e1a894` | `sha256:27b4542156d3701cbfd013c538ec2548545973c13cc714144350ae80125d425c` | unverändert | healthy, 0 Restarts, `mounts_match=true` |

**NAS-Verwaltung.** Update `b08c55796ab2cf1ea634c84feffdf8d7642d2425fab80a306cc0c8cb67e6cc5b`
(145.468 B, CK-Commit `d5ada50`) wurde angewandt; `integrity/qualified=true`,
`pending=null`, Generation 11. Die acht installierten Artefakthashes sind über
`nas status` ausweisbar. Das Update ergänzt die Worker-Routen-Konfiguration
(`WORKER_ROUTES`, `WORKER_ROUTE_*`, Budgets, `WORKER_CONFIG_FILE`,
`WORKER_PROFILE_QUALITY=""`), den Routen-`model_probe`, nicht-geheime
Diagnosefelder (`configuration`, `openrouter_key`, `ledger`) sowie den
read-only `nas export-image` für Scan/SBOM/Label-Nachweis. Tests: 95 passed.

**Deployment- und Sicherungsnachweise.**

- Admin-Update `b08c5579…`; Worker-Backup/ Restore-Probe Schema 2 `5d636a29…`/`dc5cbc09…`.
- Routen-Konfiguration `cf9c66a0…` (zunächst auf v0.0.5 angewandt; Routen-Env dort inert; Rollback-Ziel bleibt v0.0.5).
- Worker-Build `b179d9ed…` → Image `4327f31e…`; Promote mit Kaltbackup `85f39190…`; danach Schema-3-Backup `e2045806…` und Restore-Probe `0000aac0…`.
- CK-Build `bcc0e868…` → Image `b36e313a…`; Promote mit Kaltbackup `2ed8ee30…` (Schema 3).
- Ungefilterte Scans der tatsächlichen NAS-Images (Trivy 0.77.0, DB `2026-12-15T19:06:38Z`, ohne `--ignore-unfixed`): Worker **0 Vulnerabilities / 0 Secrets**, CycloneDX 38 Komponenten; CK **47 HIGH / 0 CRITICAL / 0 Secrets**, 192 Findings gesamt, 18 HIGH-Pakete, 0 HIGH-Fixes, CycloneDX 129 Komponenten. Die CK-HIGH-Menge entspricht der lokalen Referenz (48 HIGH) ohne `CVE-2026-91094`; kein neues HIGH/CRITICAL. Betreiber hat das CK-HIGH-Risiko ausdrücklich akzeptiert.
- Image-Labels verifiziert: Worker `revision=919caec…`, `version=git-919caec2b692`, `worker-mcp.ledger-downgrade=3-to-2`; CK `revision=d455e6d…`, `version=git-d455e6da4fb8`.
- Vollständige Nachweise, Scan-Rohdaten, Pläne und Abnahmeprotokoll: private Ablage `D:\worker-ck-deployment\v0.0.6\mvp` (nicht in Git).

**Provider und Budgets.** Aktiv: `qwen` (Basalt, Priorität 10, `Qwen3.8-Flash-Next NVIDIA-NVFP4`, Kontext 262144), `glm` (Project Maya, Priorität 10, `glm-5.3-flash`, Kontext 132096), `openrouter` (Priorität 20, `deepseek/deepseek-v4.1-flash-1214` über `deepinfra`, ZDR, fester Pin). Qoder ist nicht konfiguriert und vollständig deaktiviert. Budgets: `WORKER_REQUEST_LIMIT_USD=0.05`, `WORKER_MONTH_LIMIT_USD=10`; `WORKER_CONFIG_FILE=/data/worker-overrides-v006.json`. OpenRouter-Key-Datei `/run/secrets/openrouter_api_key` (UID/GID 10001, Modus 0400, Inhalt nicht in Git/Logs); Key-Limit 20 USD mit täglichem Reset. Admin-/Precheck-Freischaltung bleibt aus; CK-Konfiguration und OAuth-Sitzungen blieben unverändert.

**Produktive Minimalabnahme.** Qwen (ChatGPT): `QWEN_OK`, `local`/`basalt`, 1 Versuch, 0 USD; GLM (ChatGPT): `GLM_OK`, `local`, 1 Versuch, 0 USD; Wechsel Qwen→GLM ohne Worker-/CK-Neustart. OpenRouter (ChatGPT, lokale Modelle aus): `status=ok`, `result_status=complete`, `CLOUD_OK`, `openrouter`/`DeepInfra`, 1 Versuch, `cost_usd=0.000014308`, `reserved_usd=0.000363776`. `cloud_allowed=false` ohne lokale Modelle: `NO_ELIGIBLE_MODEL`, `not_sent`, 0 Versuche, keine Kosten. Ledger danach: `completed 18`, `failed 9`, `attempts booked 24 / released 3`, `reservations booked 2` (Monats-/Request-Fenster des einen Cloud-Auftrags), `active_blocks=0`; OpenRouter-Usage `9.09739798 → 9.097412288` USD (Delta exakt `0.000014308`). **Bekannte Einschränkungen:** lokale Antworten formal `OUTPUT_UNCONFIRMED` wegen konservativer `stop`-Semantik; Codex-Abnahme mangels Credits ausstehend; fester OpenRouter-Pin (Preset `worker-cloud` nicht konsumiert); Qoder und Admin-Steuerung aus; keine nachgewiesene Codex-Credit-Einsparung; 24-h-Beobachtung und Token-Rotation vor 12.01.2027 offen.

**Rückbauziel und -bedingungen.** Worker-Vorgänger ist `3d864f56c7a1…` (v0.0.5-Image `sha256:5b412765…` mit Routen-Env; der ursprüngliche v0.0.5-Container `fe3ad0fe…` ist archiviert). CK-Vorgänger ist `b849b41b83e0…` (v0.0.5-Image `sha256:b5701f14…`). Reihenfolge: CK zuerst, Worker danach. Vor einem Worker-Rollback Label `worker-mcp.ledger-downgrade=3-to-2` am laufenden Container/Image bestätigen; Schema-3-Backups `e2045806…`/`2ed8ee30…` und Restore-Probe `0000aac0…` vorhanden. Keine automatische Datenwiederherstellung; zwischenzeitliche Ledger-/OAuth-Daten sind vor einem Restore abzugleichen. Details und Einzelhashes in der privaten Ablage.

## Historischer Planungsstand v0.0.6 (16.12.2026, vor Produktivsetzung)

> Dieser Abschnitt beschreibt den Vor-Deployment-Stand (Endkandidat, offene Gates). Maßgeblich für den aktuellen Betrieb ist der vorstehende Abschnitt „Produktivstand v0.0.6“.

Über die zentrale passwortlose Verwaltung ausschließlich lesend ermittelt:

| Dienst | Aktiver Container | Aktives Image | Revision | Zustand |
| --- | --- | --- | --- | --- |
| Worker MCP | `fe3ad0febe523d7028055670670ccb32e4602605f52f078952a102ee511a2416` | `sha256:5b4127650ffa2b3f4ea014e2ef0c01b93e2fc47cabae0b151a269a9c704af2d5` | `07063f3` (v0.0.5, dokumentiert) | healthy, 0 Restarts, kein Vorgänger; Modellstatus `unavailable` |
| CK MCP | `b849b41b83e07b1aa7afc734abdeee193d79d93907938b81bc1fc2c4d1d43fdf` | `sha256:b5701f1493a9fa528222fbb7d8c5ec7e837325c7fe514cbc6e5efb4f5853beba` | keine belegte Revisionszuordnung; Kandidaten `55fccc7`/`dbae21b` (v0.0.5-App) oder `cc9707d` (Telegram-Forum, bereits in `main`) | healthy, 0 Restarts; Vorgänger `4c316db2…` mit `sha256:f03c96e5…` (`55fccc7`), exited/unhealthy |

Die CK-Instanz wurde am 14.12.2026 über die zentrale Verwaltung erneut bereitgestellt (Vorgang `3bd2ef92…`; dabei entstand das vorhandene Backup `3bd2ef92…` für beide Dienste, 2 Archive, `verified.json`). Es ist nicht auf der NAS restore-getestet; ein isolierter Restore ist als eigener Vorgang vorbereitet. **Rückbauziel für v0.0.6 ist nach dem Deploy der dann laufende CK-Container `b849…`/`b5701f14…`, nicht der unattraktive, exited/unhealthy Vorgänger `f03c96e5…`.** Der Worker hat derzeit noch keinen eigenen Vorgänger; nach dem v0.0.6-Deploy wird `fe3ad0fe…`/`5b412765…` zum Worker-Rückbauziel.

Die installierte NAS-Verwaltung hat den bekannten Bundle-Hash `492195ea2ae1c0db42aaa48e65d6fac3143969d56833707952904b5a11afb833` (Stand `dbae21b`). Ihre `operations.py` kennt **kein** `downgrade_worker_ledger`, und ihre gepinnten Dockerfiles sind die alten v0.0.5-Rezepte. Vor jedem `apply build`, `deploy`, `promote` oder `rollback` ist deshalb das einmalige, separat freizugebende Verwaltungsupdate erforderlich; `nas plan` warnt vorher, `nas apply` verweigert die genannten Aktionen. Ein `nas check`/`install` ist kein Update: der Bootstrap verweigert eine bestehende Installation.

**Endkandidat (16.12.2026).** Die finalen Images wurden lokal aus kanonischen, LF-normalisierten Git-Exporten gebaut; die NAS baut beim Deploy aus denselben Commits und gepinnten Dockerfiles eigene Images (eigene Image-IDs, wegen `apt-get upgrade`/`apk upgrade` potenziell abweichende OS-Paketstände). Maßgeblich sind die Image-IDs aus dem Apply-Ergebnis.

| Dienst | Quellcommit | Dockerfile-SHA-256 | Lokales Referenzimage | Labels |
| --- | --- | --- | --- | --- |
| Worker MCP | `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` (Tree `8f796eec8e74f2f640145f94478e438bac043dd5`) | `05ea2026e0b17603250af37b0634e5c3c86c345c822cefd9751db8e2573e3bf8` (unverändert) | `worker-mcp:v0.0.6` = `sha256:e39c0aacfee181ae08a9ac87d10ebec7ae0c918d8620069e4e3a1b180d723547`; Config-Digest `sha256:f08c79600d7fbcd54c36d3eefa5c664fc0c64532fae5558481dfb8146381b594`; Payload `2ae11011c2678002f15363d1edb51f87be4a49f4e2ac19893fc04106e41f7e1a` (98 Dateien / 1.272.859 B); UID/GID `10001:10001` | `revision=919caec2b692ee27fc117ac7a9fde2d4ec030fdf`, `version=git-919caec2b692`, `worker-mcp.ledger-downgrade=3-to-2` |
| CK MCP | `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e` | `3d3fb285c7305c5569c89bdd487f40fca04cbe804a557a79cb62ef69042f775e` | `ck-mcp:v0.0.6` = `sha256:834087b477e3b236fdf054ff53fac28e16841b7eec9b8af078100f5644e71491`; Payload `d493029e5b5c2f5bef7ca025a92b992bd18ab0ab68a67a24c21c9a938b998d83` (16 Dateien) | `revision=d455e6d…`, `version=git-d455e6da4fb8` |

Der bisherige Worker-Kandidat `ec4abac…`/`ba361dbb…` ist damit überholt (weiter als lokales Referenz-/Qualifikationsimage vorhanden). CK-Image, CK-Dockerfile und Worker-Dockerfile sind unverändert; der Worker-Änderungsumfang liegt in `internal/pool`, `internal/config` und den Tests. Build-, Deploy- und Promote-Pläne mit Ziel `ec4abac…` sind ungültig; die Zielangabe ist auf `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` zu erneuern.

**Qualifikation des Endkandidaten (belegt).** Go-Suite `go test ./...`: 23 Pakete ok, 2 ohne Tests, 0 Fehler. Linux-Race-Suite (`go test -race -json ./... -count=1`, Docker `golang:1.27.5`, `--network none`, voller kanonischer Export): 23 Pakete ok, davon 2 ohne Tests; 526 Top-Level- + 470 Subtest-Prüfungen bestanden, 0 Fehler, **0 Race-Warnungen** (47,36 s). Worker-Docker-Smoke 10/10 auf dem neuen Image. Der Docker-Downgrade-Test mit dem neuen Image `e39c0aac…` ist bestanden: exakte gehärtete `downgrade`-Invocation, Schema 3→2, Schema-3-Backup mit `integrity=ok`, v0.0.5-Binary liest Schema 2, `held` wird mit Exit 1 abgelehnt (kein Backup, Schema bleibt 3); der Ledger-/Downgrade-Code ist gegenüber `ec4abac` unverändert, die 17/17-Proofs bleiben gültig. Die neuen Pool-/Config-/Execute-Tests decken Standard 10/20/30, freie Reihenfolgen, Cloud-first, Cloud-Gate ohne `cloud_allowed`/Datenklasse, alle Routen aus, Precheck-/Execute-Konsistenz sowie No-Fallback/keine Doppelbuchung ab. Laufzeitqualifikation über den echten Worker-Prozess ([Provider-Order-Qualifikation](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md)): GREEN gegen `919caec` **23/23 Checks bestanden** (Exit 0, 8,6 s), RED gegen `136a9c9` **14/23 mit 9 erwarteten Rot-Checks**; belegt sind u. a. Einzelrouten-Toggle, alle Routen aus (`NO_ELIGIBLE_MODEL`, `not_sent`, `attempts=0`, keine Stub-Aufrufe), Reaktivierung, freie Reihenfolgen inkl. Cloud-first, Precheck-/Execute-Konsistenz, Persistenz über zwei echte Neustarts sowie keine Ersatzinferenz/Doppelbuchung (Loopback-Stubs, keine bezahlten Aufrufe). Update-Bundle `19d2c4e3…`, Rezepte und installierte Artefakte sind unverändert (Worker-Dockerfile `05ea2026…`); Tree/Payload sind für den neuen Endkandidaten gebunden. Evidenz unter `D:\worker-ck-deployment\v0.0.6\evidence` (u. a. `nas-admin-identities-919caec.txt`, `worker-image-inspect-919caec.json`, `worker-smoke-10-e39c0aac.out`, `docker-downgrade-919caec.log`, Trivy-/SBOM-Dateien).

Die archivierten v0.0.5-Rezepte (`ck-mcp` `299da8b6…`, `worker-mcp` `2244e449…`) bleiben ausschließlich für `nas qualify` gebunden. Das vorbereitete Verwaltungsupdate hat den Digest `19d2c4e3ffd0ac449e414ed113b2e4cc6354440d29891d7f1ee68e56de183ffa` (125.748 Byte); der frische Installer hat `4b29b8f7f58e37e46f728dee1ddfb0bad6c338408a8f36a4da6f6c560c79db26`. Nach dem Update zeigt `nas status` die acht installierten Artefakthashes (`control.py` `88467401…`, `operations.py` `63235690…`, `resources.py` `7b0ee505…`, `backup.py` `0ad4d1d6…`, `release.py` `08053864…`, `ck-mcp.Dockerfile` `3d3fb285…`, `worker-mcp.Dockerfile` `05ea2026…`, `openportfolio.Dockerfile` `9a68af03…`); alle Pläne sind danach neu zu erzeugen. Das Update wurde bislang **nicht** ausgeführt.

**Sicherheitsstand.** Ungefilterter Trivy-Scan des bisherigen Worker-Kandidaten und des finalen CK-Images (DB `2026-12-15T19:06:38Z`, ohne `--ignore-unfixed`): Worker-Kandidat `ba361dbb…` **0 HIGH / 0 CRITICAL / 0 Secrets**; CK `834087b4…` **48 HIGH / 0 CRITICAL / 0 Secrets** (198 Findings gesamt, 12 CVE-IDs, 19 Pakete, 0 FixedVersion; die früher gemeldeten 47 HIGH sind unverändert enthalten, neu ist `CVE-2026-91094` in `dpkg`). `--ignore-unfixed` verdeckt alle CK-Findings und ist keine Release-Aussage. Der ungefilterte Scan des Endkandidaten-Images `e39c0aac…` (Trivy 0.77.0, DB `2026-12-15T19:06:38Z`, `--skip-db-update`, `--scanners vuln,secret`, ohne `--ignore-unfixed`) ergab **0 Vulnerabilities / 0 Secrets** (2 Results: Alpine 3.23.8 mit 18 OS-Paketen, Go-Binary); CycloneDX-SBOM 38 Komponenten. Die Risikobewertung, die Korrektur der SQLite-Annahme und die Betreiberentscheidung stehen im [AP-E-Bericht](docs/reviews/V0_0_6_AP_E_REPORT.md) und im [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md). Qoder, OpenRouter und administrative Schreibfunktionen bleiben deaktiviert; Admin-Tokens/Allowlists werden in diesem Release nicht neu gemountet.

**Freigabegrenze.** Das Verwaltungsupdate, der Worker-Deploy, der CK-Deploy und jeder Rollback benötigen jeweils eine eigene ausdrückliche Betreiberfreigabe mit unverändertem Hash. Der Worker-Modellstatus ist aktuell `unavailable` und blockiert den Worker-Wechsel, bis der LAN-Katalog wieder `available` meldet. Keine produktive Migration, kein Restore und kein Push sind Bestandteil der bisherigen Arbeitspakete. **v0.0.5 bleibt produktiv.** Zusammenfassung und offene Betreiberentscheidungen: [Abschlussbericht](docs/reviews/V0_0_6_FINAL_COMPLETION_REPORT.md).

### Freie Provider-Reihenfolge und Laufzeitsteuerung (Endkandidat 919caec)

**Umgesetzt.** Die frühere harte Lokal-vor-Cloud-Stufe in `SelectOrder`/`Suitability` ist entfernt. Lokale, OpenRouter- und Qoder-Routen bilden **eine** Kandidatenliste, sortiert nach `PRIORITY` aufsteigend (kleinere Zahl gewinnt), `COST_RANK` aufsteigend, Qualität absteigend und Name. Im Loader gelten ohne explizite `WORKER_ROUTE_<NAME>_PRIORITY` die Standardprioritäten **lokal 10, OpenRouter 20, Qoder 30**; jede explizite Priorität überschreibt sie frei. Cloud-first (z. B. OpenRouter 5/10 vor lokal 30) ist damit reine Konfiguration. `Suitability`, Precheck und Execute verwenden denselben Kandidatenraum und dieselbe Sortierung; die Vorab-Probe stale-negativer Kandidaten bleibt als lesende Vorprüfung erhalten, überschreibt die Priorität aber nicht.

**Unveränderte Cloud-Grenzen.** Eine Cloud-Route ist nur Kandidat, wenn sie `ENABLED=true` und `POOL=true` ist und der Auftrag `cloud_allowed=true` plus eine **explizite** `data_class` trägt. Eine höhere Priorität umgeht `cloud_allowed=false` oder eine fehlende Datenklasse nie. Budget/Kontingent, Capability-Filter, Routensperren und `operator_release` für Cloud-Aktivierung, Pool-Aufnahme und Limit-Erhöhungen bleiben unverändert. Es gibt genau eine Auswahl vor dem Dispatch; nach erfolgtem oder unklarem Dispatch folgen keine Ersatzinferenz, kein Retry und keine Doppelbuchung.

**Laufzeitsteuerung.** Über die bestehende Admin-API (keine neuen Tools) lassen sich einzelne Routen deaktivieren/reaktivieren, alle Routen deaktivieren (je Route ein Patch; einen eigenen Provider-Schalter gibt es nicht), aus vollständig deaktiviertem Zustand wieder reaktivieren und beliebige Reihenfolgen inklusive Cloud-first setzen; `PRIORITY`, `COST_RANK`, `ENABLED`, `POOL` und Qualität wirken ohne Neustart. Mit gesetztem, beschreibbarem `WORKER_CONFIG_FILE` sind Änderungen über einen Neustart persistent (`persisted:true`); ohne Datei meldet der Apply `persisted:false` und die Änderung geht beim Neustart verloren. Sind alle Routen deaktiviert, bleiben MCP, Status und Admin funktionsfähig; `worker_execute` endet vor dem Dispatch mit `NO_ELIGIBLE_MODEL`. Voraussetzung für Laufzeitänderungen über die MCP-Verwaltungs-API ist die separate Admin-Freischaltung (im ersten Deployment aus). Qualifikationsnachweise: [Provider-Order-Qualifikation](docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md) (GREEN 23/23, RED 14/23 mit 9 erwarteten Rot-Checks) und Tests in `internal/pool`, `internal/config` und `internal/execute`.

**Erstes Deployment und Qoder.** Im ersten Deployment bleibt die Bestandskonfiguration (Single-Provider-lokal, Cloud aus) erhalten; die vorbereitete Routen-Konfiguration wird nicht angewendet, Qoder und OpenRouter bleiben aus. Der zentrale `nas`-Weg kann `WORKER_ROUTES`, `WORKER_CONFIG_FILE` und die Routen-Strings derzeit nicht setzen; die Aktivierung von Routen/Reihenfolge und Admin ist ein separater, ausdrücklich freizugebender Schritt (B9/B10). Die Qoder-Probe meldet im echten Prozess `unavailable` (vorbestehendes W-P2-8: kein Headless-Quota-Interface); Qoder bleibt bis zur separaten Live-Qualifikation aus. Cloud-first/Cloud-Aktivierung ist erst nach Live-Qualifikation der Cloud-Routen und ausdrücklicher Freigabe zulässig.

### Administrative Freischaltung — vorbereitet, nicht ausgeführt

Die administrative Freischaltung (ChatGPT Admin-Read/Write mit 39 Tools; Codex nur Ausführung/Precheck mit 33 Tools, admin-frei) ist **vorbereitet, aber nicht ausgeführt**; Admin-Write bleibt aus (`WORKER_MCP_ALLOW_ADMIN_WRITE=false`), **B10 ist auf dem aktuellen Stand NO-GO**. Im ersten Deployment sind Precheck und Admin deaktiviert: `worker_status` ist sichtbar, liefert aber `NOT_CONFIGURED`, solange kein Precheck-Token gemountet ist; Admin-Tools sind verborgen. Offen sind insbesondere der zentrale Konfigurationsweg für CK-Secret-Mounts/String-Env und die reale OAuth-Admin-Grant-Fähigkeit des persönlichen ChatGPT-Connectors; Codex admin-frei ist Verfahrensregel, keine Server-Clientbindung (F8-Restgrenze); ein Reconnect widerruft alte Admin-Grants nicht automatisch, und ein reiner Image-Rollback entfernt keine Admin-Mounts/Env. Keine Aufweichung der OAuth-/Sicherheitsgrenzen; Admin-Scopes werden nicht beworben und nicht automatisch vergeben; Codex darf nie Admin-Scopes tragen. Der erste cloud-deaktivierte Deployment-Schritt bleibt unberührt, solange Admin/Precheck aus bleiben. Details: [Admin-Qualifikation](docs/reviews/V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md), [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) §3.5 und `prepared/admin-activation/README.md`.

### Verbindliche Korrekturen aus dem finalen Gesamtreview (§3.2)

Die früheren AP-E-/Deployment-Unterlagen werden durch diese Regeln ergänzt; historische Berichte bleiben als Stand erhalten.

- **H_w / H_prom_w ist ein Schema-2-Backup.** Das Deploy-/Promote-Backup wird **vor** dem Worker-Switch erstellt und enthält Schema 2 (`07063f3`), keine `events`-Tabelle. Schema 3 entsteht erst mit dem Start des v0.0.6-Workers. H_w daher als Schema-2-Backup prüfen (Integrität, Zeilenzahlen, `held=0`, keine offenen Requests, OAuth-Signaturschlüssel); Schema 3/Events auf einem frischen Backup **nach** Stage 1 oder auf dem Kaltbackup des CK-Promote (`H_c`/`H_prom_c`) prüfen.
- **Fehlendes Downgrade-Label.** Der Code überspringt die Wandlung, wenn das Label fehlt: `downgrade_worker_ledger` liefert `None`, der Rollback startet den Vorgänger **ohne** Schema-3→2-Umwandlung; nur ein anderer Labelwert als `3-to-2` bricht ab. Bei einem v0.0.6-Container mit Schema 3 wäre das Starten von v0.0.5 auf Schema 3 ein Fehler. Vor jedem Worker-Rollback das Label `worker-mcp.ledger-downgrade=3-to-2` am **laufenden Container** per read-only `docker inspect`/Rettungszugang bestätigen; fehlt es, **kein CLI-Rollback ohne Rettungsplan**.
- **Backup prüft nur `sent`/`reserved`.** Der Backup-Launcher prüft SQLite-Integrität, OAuth-Signaturschlüssel und nur `attempts.state IN ('sent','reserved')`; `held` und `unresolved`/`in_progress` werden **nicht** abgelehnt. Eine separate lesende Ledger-Prüfung (Backup-Snapshot/Restore-Kopie oder read-only Volume-Zugang) ist Pflicht; Backup-Erfolg ist kein Nachweis.
- **Stage-0-Abnahme.** `NAS_OPS_UPDATED` und der Backup-Name sind über die CLI nicht sichtbar (stdout wird in eine root-Reportdatei umgeleitet). Abnahme über Exit 0 + `nas status` (`artifacts` = acht Soll-Hashes, `integrity`/`qualified` true, `pending: null`, unveränderte Container/Generation); Audit und Backup über den Rettungszugang. `nas update --check` verifiziert die Alt-Hashes **nicht**; das tut erst `update` beim Apply.
- **Precheck im ersten Deployment.** Ohne gemountetes `WORKER_MCP_PRECHECK_TOKEN_FILE` ist `worker_status` sichtbar, liefert aber `NOT_CONFIGURED`. Die AP-D-Erwartung eines funktionierenden Prechecks gilt nur mit separat aktiviertem Precheck (B10); im ersten Deployment ist er nicht funktional.
- **Container-Labels erben vom Vorgänger.** Der neue Container erbt die Labels des Vorgängers; Worker-Container-Labels können weiter `revision=07063f3`/`version=0.0.5` zeigen. Maßgeblich sind Image-ID und Image-Labels; das Downgrade-Label muss separat am Container bestätigt werden.
- **Evidenz-Staleness.** Sekundäre Evidenzdokumente in der Deployment-Ablage sind teilweise überholt (u. a. `APE_QUALIFICATION_REPORT.md` mit altem CK-Image `555b4192…` statt `834087b4…`, ein 62-stelliger Dockerfile-Hash in `verify-summary.json`, ein überholter Deployment-Snapshot). Maßgeblich sind die im [Final-Review](docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md) und in der Deployment-`README.md` geregelten Vorränge; diese Punkte sind vor Verwendung als Freigabe-Evidenz zu bereinigen.
- **Scope.** Qoder-/OpenRouter-Live-Qualifikation und reale Codex-Credit-Einsparung sind nicht geliefert; die reduzierte Lieferung ist vom Betreiber zu bestätigen.

## Produktivumstieg auf v0.0.5 (13.12.2026)

**Der Umschaltlauf `v005-20261213-184006-c3` ist abgeschlossen.** Beide Dienste laufen auf
der DS423+ mit den Kandidatenbildern; der Betreiber meldet beide Container `healthy`, die
produktiven Sicherungen, die Wiederherstellungsprüfungen und die Abnahme über ChatGPT und
Codex als erfolgreich. Der Worker hat weiterhin keine öffentliche Adresse; Zugang bleibt
ausschließlich über CK MCP.

| Dienst | Quelle | Bild nach Umschaltung | Rückbau-Bild |
| --- | --- | --- | --- |
| Worker MCP | `07063f38059fdd129d372abb58de49ff8057222a` | `sha256:5b4127650ffa2b3f4ea014e2ef0c01b93e2fc47cabae0b151a269a9c704af2d5` | `sha256:682279990e9179375594012f271ec49a40a289ac60c6f77716718718aba8a902` · `worker-mcp:0.0.4` · Quelle `e26a2e4` plus Core-Compose aus `646e819` |
| CK MCP | `55fccc74ed4ae0ea1fb96e24e602e1c962f967f5` | `sha256:f03c96e5d00b3e56f35c1e40141e9793ebf96c1e6e6e919fadc77b126932ba56` | `sha256:e7c2b2f533163acffdaacd3c45f35772cded06c51c69b2c144a13c3099a32778` · `mcp-server-mcp-server:12543c426842` |

Die Rückbau-Bilder sind das vor dem Wechsel gemessene Wurzelinventar der laufenden
Container, beide `running` und `healthy` mit jeweils null Neustarts. Die Kandidatenbilder
stammen aus den Quellen der beiden freigegebenen Commits; Paketarchive, Prüfsummen und
Baustufen sind in der Ablage unter Abschnitt „Nachweise“ belegt.

**Lesender Nachtrag 16.12.2026 (historisch).** Die Tabelle beschreibt den Umschaltstand vom 13.12.2026. Am 14.12.2026 wurde CK über die zentrale Verwaltung erneut bereitgestellt; damals lief `b849b41b…` mit `sha256:b5701f14…`, während `f03c96e5…` nur noch als exited/unhealthy Vorgänger vorlag. Der Worker lief unverändert mit `sha256:5b412765…` (`07063f3`). Maßgeblich ist heute der Abschnitt „Produktivstand v0.0.6“.

**Wirksame Grenzen nach dem Wechsel.** Der lokale Worker veröffentlicht 8.192
Standard-Ausgabetokens und 16.384 als Maximum. **Für verwaltete Clients ist konservativ
2.000 Ausgabetokens und 30 Sekunden als ausdrückliche Auftragsvorgabe zu setzen; Budgets
werden nie ausgelassen.** Das größere Fenster ist die bewusste Wahl für Umfangsaufträge mit
dazu passender Frist. Basalt kann bei internem Abbruch `stop` melden; die fachliche
Vollständigkeitsprüfung durch das Master-Modell bleibt Voraussetzung
([Review](docs/reviews/V0_0_5_RELEASE_REVIEW.md#einschränkung-der-vollständigkeitsprüfung)).

**Rückweg.** Reihenfolge CK vor Worker, jeweils mit dem **verifizierten vorhandenen**
Vorgängerbild über die geprüfte Override-Datei, `--no-build --pull never`, gleiches
Projekt, gleiches Netz, gleiche Mounts. Die Datenvolumes bleiben erhalten; ein
Einspielen der Sicherung ist eine eigene Entscheidung über zwischenzeitliche Ledger- und
OAuth-Änderungen. Vor einem Wechselphase gilt der Sperrvermerk aus Abschnitt
„Update in zwölf Schritten“. Ein impliziter Replay nach der Umstellung wird bei
geändertem effektivem Budget vor der Inferenz abgewiesen; zum Wiederholen die
ursprüngliche Klienten-ID und die ursprünglichen ausdrücklichen Werte verwenden.

**Nachweise.** Launcher, Bau- und Prüfnachweise, die vier Pakete für Wechsel und Rückbau,
die Fristnachweise und die Messreihen liegen dauerhaft unter
`D:\worker-ck-deployment\v0.0.5` (nicht in Git, enthält private Infrastrukturangaben,
Prüfliste `MANIFEST.sha256`). Die NAS-Ablage des Laufs ist
`/volume1/@worker-ck-v005/<lauf>`.

**Der für v0.0.4 offene erneute Root-Abgleich ist damit nachgeholt**, soweit ihn das
lesende Wurzelinventar vom 13.12.2026 abdeckt: laufende Bilder, Revisionen, Compose-Dateien
mit Prüfsummen, Mounts, Health, Neustartzähler, Modi und Eigentümer der geheimen Dateien
sowie Loopback-Proben beider Dienste. Der Quellvergleich meldete für die geprüften
Worker-Dateien Übereinstimmung bytegenau und für die CK-Dateien Übereinstimmung nach
LF-Normalisierung. Nicht abgedeckt bleiben die effektive DSM-Proxy-Frist und jede Aussage
über Inhalte der geheimen Dateien.

**Offen nach dem Umschalten:** Token-Rotation vor dem 12. Januar 2027 (Abschnitt
„Betrieb nach Abschluss von v0.0.4“, Frist unverändert), Basalts mehrdeutiger
Abschlussgrund und der Provider-Capability-Vertrag in v0.0.6, sowie die in Abschnitt
„Betriebsabnahme“ vorgesehene 24-Stunden-Beobachtung unter Nachbarlast.

## Qualifikationsvorbereitung für v0.0.5

Für die isolierte Qualifikation gelten die [Review- und Freigabekriterien für v0.0.5](docs/reviews/V0_0_5_RELEASE_REVIEW.md#deployment-qualifikation-vor-einer-freigabe) und der [Paket- und Rückbauplan](docs/runbooks/V0_0_5_PACKAGES.md). Der lokale Standard beträgt 8.192 Gesamtausgabetokens und CK übernimmt ihn aus der Worker-Discovery. Maßgeblich für umfangreiche Aufträge ist die kleinere bestätigte Obergrenze, höchstens 16.384. Zeit- und Antwortgrößengrenzen sind für die tatsächlich eingesetzte Engine und End-to-End-Strecke zu messen. Cloud- und Credit-Grenzen werden gesondert geprüft.

Die Produktionsfreigabe bleibt vom Gesamtreview und von der Deployment-Qualifikation getrennt. Sie muss dokumentieren, für welche Aufgaben die Mehrdeutigkeit von Basalts `finish_reason=stop` tragbar ist und welche fachliche Vollständigkeitsprüfung dabei vorausgesetzt wird.

**Diese Vorbereitung ist abgeschlossen.** Review, Deployment-Qualifikation und der
gesonderte Produktionsentscheid liegen vor; die Umschaltung ist am 13.12.2026 erfolgt.
Maßgeblich ist der Abschnitt „Produktivumstieg auf v0.0.5 (13.12.2026)“ oben, einschließlich
des dort dokumentierten Clientprofils und des dokumentierten Restrisikos.

## Erste produktive Delegation aus ChatGPT

**13.12.2026 · Worker MCP v0.0.4 ist erfolgreich integriert und für den lokalen Pfad funktional qualifiziert.** ChatGPT rief `worker_execute` über das bestehende CK-Gateway auf. CK MCP fungiert als interner Client des Workers. Der Worker läuft auf der DS423+, die lokale Basalt-Inferenz benötigt den erreichbaren Windows-PC.

| Merkmal | Ergebnis |
| --- | --- |
| CK-Stand | `12543c426842` |
| Ledger | Client `ck`, Datenklasse `synthetic`, Anfrage `completed`, genau ein Versuch, Buchung `booked`, kein Fehlercode |
| Route | Provider `local`, Engine Basalt (`basalt`), `cloud_allowed=0`, kein Cloud-Fallback |
| Angefordertes und geliefertes Modell | `Qwen3.8-Flash-Next NVIDIA-NVFP4` |
| Verbrauch | 216 Eingabetokens, 2.000 Ausgabetokens, 14.309 ms gemeldete Laufzeit, 0 USD |
| Abschluss | 13.12.2026, Antwortstatus in ChatGPT `ok` |

**Nachweis.** Die lesende SQLite-Abfrage im produktiven Worker-Volume mit `mode=ro` und `PRAGMA query_only=ON` verknüpfte `requests` und `attempts` über die interne Anfrage-ID. Der Filter auf die im privaten Betriebsnachweis hinterlegte Request-ID ergab genau eine Zeile. Die Verbrauchs- und Routendaten stimmen mit der ChatGPT-Rückmeldung überein. Prompt und Antwortinhalt wurden nicht ausgelesen.

**Auftragsqualität.** Laut Betreiber bestanden alle 14 unabhängig geprüften Testfälle des synthetischen Java-17-Programmierauftrags. Die Begründung wurde am Ausgabelimit von 2.000 Tokens abgeschnitten. Bei vergleichbaren Aufgaben sollten Code und Tests vor einer kurzen Begründung stehen.

**Offene Betriebsprüfung.** Der erneute Root-Abgleich bleibt ausdrücklich offen. Die gezielte Ledger-Abfrage ersetzt weder einen aktuellen Docker-Inspect noch den Vergleich geschützter Dateien und der OAuth-Datenbank mit dem Backup. Für deren Erhalt beim Wechsel gilt der erfolgreiche Deployment-Bericht.

## Betrieb nach Abschluss von v0.0.4

**Token-Rotation vor dem 12. Januar 2027.** Für die beiden Worker-Clients `ck` und `operator` sind 720 Stunden Gültigkeit vorgesehen. Spätestens am 11. Januar 2027 rotieren, bei früherem tatsächlichem Ablauf entsprechend früher. Die Rotation ist noch offen und erfordert ein gesondert freigegebenes Wartungsfenster. Der Umschaltlauf auf v0.0.5 hat die Rotation nicht ausgeführt; Clients, Fristen und Ablauf bleiben unverändert, nur der Stand danach ist v0.0.5.

1. Ablaufzeiten im geschützten Bestand prüfen. Für jeden Client einen eigenen Ersatz mit ausschließlich `worker:execute` vorbereiten. Keine Tokenwerte in Git, Berichten oder Logs ablegen.
2. Die neuen Prüfsummen und Ablaufzeiten im Worker mit den zugehörigen Client-Secrets koordiniert aktualisieren. Eigentümer und restriktive Rechte beibehalten. Der Worker liest seine Token-Datei beim Start. Den dafür nötigen Neustart und das erneute Einbinden eines ausgetauschten CK-Secrets im Wartungsfenster berücksichtigen.
3. Health und authentifizierte MCP-Discovery für beide Clients prüfen. Alte Tokens müssen abgewiesen werden. Anschließend Altwerte sicher entfernen und nur Ablaufdatum und Prüfergebnis festhalten. Keine Inferenz zur Rotationsprüfung erforderlich.

**Grenzen.** Der produktive Pfad setzt den erreichbaren Basalt-PC voraus. Die lokale Modellverbindung über HTTP bleibt auf synthetische und unkritische Daten beschränkt. Qoder und Cloud-Fallbacks bleiben deaktiviert. Der fehlende Scope und die Ratenbegrenzung wurden auf dem produktiven Worker nicht gezielt provoziert. Der vollständige erneute Root-Abgleich steht aus.

**Versionszuordnung.** Das Worker-Quellarchiv beruht auf `e26a2e4`. Die separat installierte `docker-compose.core.yml` ist seit `646e819` versioniert. Die normalisierten Prüfsummen von Core-Compose, Dockerfile und `go.mod` auf der NAS stimmen mit dem Abschlussstand überein. Das Archiv enthielt die Core-Compose-Datei noch nicht. Ein Tag auf dem Abschlussstand würde die zusammengehörigen Quellen und Betriebsdateien kennzeichnen. Die im installierten Build hinterlegte Quellrevision bleibt davon unberührt.

## Historische Planung und Anforderungen

**Verbindlich für die produktive Version:** Worker MCP muss wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über HTTPS erreichbar sein. Das ist keine optionale Erweiterung; siehe Abschnitt „LAN und WAN über HTTPS“. Aktuell werden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt, und die lokale Qualifikation von v0.0.1 wird dadurch nicht unterbrochen.

## Stand v0.0.1

Die lokale Implementierung ist abgeschlossen und im [Implementierungsbericht](docs/reviews/V0_0_1_IMPLEMENTATION_REPORT.md) mit tatsächlichen Werten dokumentiert. Sie ersetzt keine NAS-Prüfung.

Vorhanden sind `Dockerfile`, `docker-compose.yml`, `docker-compose.core.yml` (Kerndienst ohne Adapter, für Compose-Stände, die `required: false` nicht kennen), `.dockerignore`, `.gitignore` und `config.env.example`. Der Container läuft als UID 10001 mit schreibgeschütztem Rootfs, ohne Capabilities, mit `no-new-privileges`, 64 Prozessen, 512 MiB und 1 CPU. Der Port ist `127.0.0.1:18082` auf Container-Port 8080, das Volume `worker-mcp-data` liegt an `/data`, die Token-Datei wird schreibgeschützt unter `/run/secrets` eingebunden, `stop_grace_period` beträgt 30 s.

Lokal geprüft sind Build, Compose-Konfiguration, Healthcheck, Nicht-Root-Betrieb, Persistenz, Neustart, geordnetes Ende mit laufendem Auftrag, Absturzwiederherstellung, Restore in ein neues Volume, Ressourcen im Leerlauf und im Auftrag sowie das MCP- und Codex-Protokoll. Seit dem Review zusätzlich geprüft: Siedlung nach Client-Abbruch vor, während und nach dem Provideraufruf sowie während des Settlements, zwei getrennte Ratenlimits, erzwungener Input-Overhead, Token-Ablauf und der lokale Restore-Drill nach [Runbook](docs/runbooks/RESTORE.md).

**Restore-Voraussetzung.** Ein wiederhergestelltes Datenverzeichnis muss dem Benutzer 10001 gehören, das Verzeichnis mit `0700` und die Datenbank mit `0600`. Ein von Hand angelegtes Volume mit `root`-Eigentümer führt beim Start zu `attempt to write a readonly database (1544)`; der Dienst bricht ab, statt fehlerhaft zu laufen. Die ausführbare Befehlsfolge steht im [Restore-Runbook](docs/runbooks/RESTORE.md).

Offen für den NAS-Einsatz sind TLS- und Proxy-Pfad, Zugriff aus einem zweiten LAN-Gerät und aus einem gesperrten Netz, Restore-Probe auf der NAS mit Prüfsummen und Zeilenzahlen, Lastprofile mit einem und zwei Aufträgen, 24-Stunden-Beobachtung sowie Portkonfliktprüfung für 18082. Der Go-Patchstand ist seit dem Review auf 1.27.5 angehoben. Zusätzlich offen und verbindlich ist die LAN- und WAN-Erreichbarkeit über den bestehenden HTTPS-Port 443 samt Reverse Proxy, DDNS- und Zertifikatskonzept, NAT-Loopback, eigener konfliktfreier MCP-URL und der vorab zu erhebenden CK-MCP-Konfiguration.

## Stand v0.0.2

Der Qoder-Adapter ist mit Mock-Prozessen implementiert und als eigener Container offline qualifiziert; siehe [Implementierungsbericht](docs/reviews/V0_0_2_IMPLEMENTATION_REPORT.md), [Remediation-Bericht](docs/reviews/V0_0_2_REMEDIATION_REPORT.md) und [Isolationsbericht](docs/reviews/V0_0_2_ISOLATION_REPORT.md). Die Qoder-Route ist standardmäßig deaktiviert; aktiviert wird sie erst nach dem Egress-Nachweis auf das freigegebene Ziel. Kein abrechenbarer Aufruf, keine NAS-Installation, keine Netzwerkänderung.

**Modellidentität.** Für die gepinnte CLI 1.1.111 sind die beobachteten Werte `WORKER_QODER_MODEL=Qwen3.8-Flash` und `WORKER_QODER_MODEL_ID=qfmodel`. Ohne `WORKER_QODER_MODEL_ID` schlägt die Identitätsprüfung sicher mit `PROVIDER_MODEL_MISMATCH` fehl.

**Prompt-Sichtbarkeit.** Der Auftragstext steht nicht in `argv` und nicht in der Prozessumgebung; er reist über die Standardeingabe der Laufzeit. Innerhalb des Adaptercontainers bleibt er für dieselbe UID und für Root sichtbar, und die Laufzeit schreibt prompttragende Sitzungsdateien in das Auftragsverzeichnis, das nach jedem Auftrag entfernt wird. Der Core protokolliert keine Prompts.

**Topologie.** Zwei Container im selben Compose-Projekt. Der Core `worker-mcp` hält den Ledger und veröffentlicht ausschließlich `127.0.0.1:18082 → 8080`. Der Adapter `worker-mcp-qoder` läuft hinter dem Compose-Profil `qoder`: kein veröffentlichter Port, internes Netz ohne Ausweg, schreibgeschütztes Rootfs, `cap_drop ALL`, `no-new-privileges`, 128 Prozesse, 768 MiB Speicher, eigene Ressourcenbegrenzung, keine Core-Mounts, kein Docker-Socket, kein Host-Dateisystem. Der Kontrollkanal zum Core ist ein Unix-Domain-Socket auf dem Volume `worker-mcp-qoder-socket` unter `/run/worker-qoder`; nur dieses Volume ist geteilt, der Core bleibt alleiniger Schreiber des Ledger. Die frühere Option „Sidecar nur nach gesondertem Entscheid“ ist entschieden: Der Einzelcontainer reicht für das Qoder-Profil nicht aus und ist ersetzt.

Secrets liegen getrennt: `./secrets` mit `worker_token` für den Core, `./secrets.shared/worker_qoder_adapter` als Kanalgeheimnis für beide Container und `./secrets.qoder/worker_qoder_token` als Qoder-Token. Die Verzeichnisse werden schreibgeschützt eingebunden; der Core sieht den Qoder-Token nicht, der Adapter weder Core-Token noch OpenRouter-Schlüssel — gemessen mit `core.no_qoder_token_mount` und `adapter.no_core_secrets`. Die Dateirechte setzt der Betreiber vor dem Start: Eigentum der Dienst-UID, keine Gruppen- oder Weltlesbarkeit. Im Core-Protokoll erscheinen nur Digests. Die Verzeichnisse bleiben außerhalb des Build-Kontexts und enthalten in der Auslieferung keine Beispiele mit echten Werten.

**Update und Rückstand zusammen.** Bild und Compose-Datei gehören zu einem Stand: Der Kontrollkanal trägt eine Protokollversion, und der Adapter lehnt jede abweichende Version vor dem Auftrag ab. Darum beide Teile gemeinsam einspielen und gemeinsam zurückrollen. Vor dem Update Aufträge abwarten oder abbrechen und den Ledger sichern; nach dem Update `GET /v1/hello` und einen Auftrag mit unbrauchbarer Kennung prüfen, der nicht abgerechnet wird. Die Datenbank wandert beim ersten Start in einem Schritt von Schema 1 auf Schema 2. Ein Zurückrollen auf v0.0.1 mit einer Datenbank im Schema 2 scheitert absichtlich an der Prüfung „neuer als unterstützt“; der Rückweg ist die Sicherung vor dem Update.

**CPU-Bedarf der drei Laufzeitformen.**

| Form | Stand | CPU-Bedarf |
| --- | --- | --- |
| Eigenständige CLI | einziger qualifizierter Pfad; Messschritt 3 | auf der Zielhardware nicht gemessen |
| SDK-Daemon | gesperrt: das SDK verweigert `dontAsk` bei Daemon-Queries ([0B.2](docs/poc/PHASE_0B2_RESULTS.md)) | nicht relevant, solange der Pfad gesperrt bleibt |
| Zusätzliche Worker-Laufzeit | nicht Teil von v0.0.2 | entfällt |

Messschritt 3 lief auf linux/amd64 des Entwicklungsrechners mit `--cpus 1`, nicht auf dem Intel Celeron J4125 der DS423+ ohne AVX2. Der Hardwaretest bleibt offen und ist vor einer NAS-Freigabe zu erbringen.

**Ressourcengrenzen.** Messschritt 3 verwendete `--tmpfs /tmp:rw,noexec,nosuid,size=128m`, `--memory 1024m`, `--pids-limit 128`. Die Compose-Definition setzt für den Core 16 MiB `/tmp`, 512 MiB Speicher und 64 Prozesse, für den Adapter 256 MiB `/tmp` ohne Ausführbarkeit, 768 MiB Speicher, 128 Prozesse und je 1 CPU. Ob 256 MiB für ein Auftragsverzeichnis mit Arbeits-, Home-, Konfigurations- und Diagnoseverzeichnis genügen und ob 768 MiB die Laufzeit tragen, ist nicht gemessen; 768 MiB sind eine Annahme. Die Werte werden hier nicht geändert; die Prüfung gehört zur Freigabe des Qoder-Profils.

## Stand v0.0.3

Die lokale Inferenzroute ist implementiert und qualifiziert; Messwerte und Grenzen stehen im [Implementierungsbericht](docs/reviews/V0_0_3_IMPLEMENTATION_REPORT.md). Kein NAS-Zugriff, keine Netzwerk-, Firewall- oder Routeränderung, kein Push.

**Ein Endpunkt je Instanz.** `WORKER_PROVIDER=local` bindet genau einen OpenAI-kompatiblen Endpunkt und genau eine Modellidentität. Betreiben zwei Engines denselben URL und Port abwechselnd, bleibt das eine Instanz; zwei gleichzeitige Engines brauchen zwei Instanzen mit eigenen Ports, eigenen Profilen und eigenen Tokens. Eine automatische Modellumschaltung gibt es nicht.

**Qualifikation nativ unter Windows.** Für die einzelne synthetische Delegation läuft der Core als native Binärdatei, weil die Engines auf dem Entwicklungsrechner liegen. Die geprüfte Folge ist: Binärdatei bauen, Token anlegen, mit `WORKER_PROVIDER=local` starten, Health-Prüfung, ein Auftrag über `worker_execute`, Ledger prüfen. Der Behälterpfad bleibt die Auslieferung; die native Ausführung ist ein Qualifikationsschritt, kein Betriebsmodell.

**Reichweite im Container.** `127.0.0.1:8080` ist die Engine auf dem eigenen Rechner, nicht die Engine des Wirts. Ein Container erreicht die Engine nur über eine Adresse des LAN; Schleife, RFC1918, CGNAT/Tailscale und ULA sind in der Absicherung standardmäßig erlaubt, `WORKER_LOCAL_ALLOWED_NETS` ist daher für ein privates Adressnetz nicht nötig und nur für Bereiche außerhalb dieser Grenzen gesetzt. Die Abbildung auf das LAN ist in Abschnitt „Erstinstallation“ festgelegt und dort zu messen.

**Vorbereitung auf die DS423+.** Für v0.0.4 gilt: Worker MCP als eigenständiger Container, lokale Inferenzserver über abgesicherte LAN-Verbindungen, Qoder bleibt deaktiviert. Sämtliche bestehenden CK-MCP-Regeln bleiben verbindlich — HTTPS über den bestehenden Port 443, Reverse Proxy, Authentifizierung auch im LAN, Backup, Rollback und konfliktfreie MCP-URL. Eine Engine auf dem Windows-PC ist im NAS-Betrieb nur über das LAN erreichbar; ob sie dort überhaupt laufen soll, entscheidet der Betreiber vor der Umsetzung.

## Abgleich mit CK MCP

[Referenzdateien und Stand](docs/QUELLEN.md). Das Referenzverzeichnis auf der NAS bleibt unberührt. Die zwölf Update-Schritte unten übernehmen die Betreiberanforderung. Das CK-README selbst zeigt einen kombinierten Build und Start.

| In CK geprüft | Folgerung für Worker |
| --- | --- |
| Python-Slim, explizite Kopierliste, CA-Zertifikate, UID/GID 10001, HOME in /tmp, separater Healthcheck | Kopierliste und Non-Root übernehmen, Go in mehreren Stufen bauen. Eigenen Benutzer und Schreibrechte isoliert prüfen. |
| Compose mit config.env, zusätzlicher .env für Interpolation, Secret-Datei, benanntem /data-Volume, 512 MiB, alle Capabilities entfernt | Eigenes Volume und eigene Secrets. 512 MiB als Messhypothese. Konfiguration vereinfachen. |
| Anonymer LAN-Listener 8000, authentifiziertes Proxy-Backend auf Loopback 8001, OAuth-Scopes, statische Alt-Tokens nur lesend | Beide Ports meiden. Ein authentifizierter Worker-Listener. Keine CK-Tokens, Datenbanken, OAuth-Schlüssel oder gemeinsam genutzten Mounts. |
| .dockerignore, Offline-Suite einschließlich Transport, Schemaabgleich, reine Dokumentation ohne Redeployment | Vor Build Kontext prüfen und Offline-Suite übernehmen. Kein Deployment für Phase 0A. |

## Build und Laufzeit

Ab erster Implementierung Dockerfile, docker-compose.yml, .dockerignore, .gitignore, config.env.example ohne Zugangsdaten und Lockdateien versionieren. Builder mit festem Go-Patchstand (1.27.5), Basisimages per Digest, go.mod/go.sum und Modulprüfung. Tests in eigener Stufe, reproduzierbare Buildflags, Quell-SHA als Image-Label und unveränderlicher Release-Tag. Nur explizite Quellen kopieren. Produktionsstufe mit Binary, CA-Bundle, erforderlichen Laufzeitbibliotheken und ggf. Zeitzonendaten. Keine Compiler, Git-Historie, Testdaten oder Konfiguration. Zwei saubere Builds für AMD64 vergleichen und Abweichungen an Binary, Abhängigkeiten und Image-Metadaten erklären. Basisupdates nur per Review. Die apk-Pakete der Laufzeitstufe (`ca-certificates`, `tzdata`) werden bewusst nicht versioniert: sie wandern mit dem per Digest gepinnten Basisimage mit. Der Reproduzierbarkeitsvergleich deckt daher das Go-Binary ab, nicht die Paketebene des Laufzeitimages.

Standardprofil ohne Qoder muss allein funktionieren. Qoder-Profil nur nach [PoC](docs/poc/PROVIDER.md) mit gepinnter CLI samt Prüfsumme, ggf. Node und SDK mit Lockdatei. Native Linux-x86_64-Bibliotheken, libc, Zertifikate, DNS, nicht interaktiven Start und Updateverhalten im finalen Image prüfen. Keine Downloads oder Selbstupdates beim Start. Kein Windows-Dienst oder PC-Token-Refresh. Keine Projektverzeichnisse einbinden. Die Topologie für das Qoder-Profil ist entschieden und gebaut (Abschnitt „Stand v0.0.2“, Topologie): isolierter Adaptercontainer, Kontrollkanal zum Core ausschließlich über Unix-Domain-Socket, internes Netz ohne Ausweg, kein veröffentlichter Port, keine Core-Mounts; beide Container laufen als UID und GID 10001. Ein erneutes Abwägen eines Sidecars findet nicht statt. Aktiviert wird die Route erst nach dem Egress-Nachweis auf das freigegebene Ziel.

Privilegien entziehen (cap_drop ALL, no-new-privileges, kein privileged, kein Docker-Socket, kein Host-Netz). Read-only Rootfs, begrenztes tmpfs für /tmp und flüchtiges HOME, eigener Bridge-Bereich, begrenzte Prozesszahl und rotierende Logs. DSM-Unterstützung und tatsächliche Wirksamkeit vor Betrieb prüfen.

## Konfiguration und Persistenz

- `config.env` lokal beim Betreiber, im Dienst über env_file. Nur Laufzeitoptionen wie Provider-Aktivierung, Fristen, Log-Level und Dateiverweise. Für Compose-Interpolation bei Bedarf explizit dieselbe Datei via --env-file bei jedem Compose-Aufruf angeben. env_file allein befüllt keine Compose-Platzhalter. Alternativ feste sichere Bindung ohne Interpolation. Keine Ausgabe aufgelöster Werte. Betreibergrenzen haben Vorrang vor SQLite-Profilen.
- Eigene Secret-Dateien außerhalb des Build-Kontexts, restriktive ACL, read-only unter /run/secrets. Zugriff als Dienst-UID testen. Beispiele enthalten nur Platzhalter. Keine Geheimnisse in Build-Argumenten, Labels oder Kommandozeilen.
- Adapter getrennt konfigurieren: Core-Umgebung über `WORKER_ENV_FILE` (Vorgabe `config.env`), Adapter-Umgebung über `WORKER_ADAPTER_ENV_FILE` (Vorgabe `config.adapter.env`). Secret-Verzeichnisse sind getrennt: `WORKER_SECRET_DIR` (Vorgabe `./secrets`) für `worker_token`, `WORKER_SHARED_SECRET_DIR` (`./secrets.shared`) für das Kanalgeheimnis `worker_qoder_adapter`, `WORKER_QODER_SECRET_DIR` (`./secrets.qoder`) für `worker_qoder_token`. Das Compose-Profil `qoder` startet den Adapter nur mit Adapterdatei und seinen beiden Secret-Dateien; `docker compose config` ohne Profil bleibt ohne sie gültig. Im Core muss `WORKER_QODER_ENABLED` ausdrücklich `true` sein, sonst bleibt die Route gesperrt. Der Qoder-Token gehört ausschließlich in den Adapter; der Core erhält ihn nicht.
- Eigenes benanntes lokales Volume `worker-mcp-data` an /data für worker.sqlite3 samt Journal, Schema, Reservierungen und Metriken. Keine SMB/NFS-Datenbank. Volume-Identität vor Update prüfen. Bei unerwartet leerem Bestand Start abbrechen. Erstanlage nur beim ausdrücklich freigegebenen Erststart.
- Vor jedem Update und vorgeschlagen täglich konsistent sichern. Aufträge sperren und abschließen, dann `worker-mcp backup` (konsistente Einzeldatei) oder nach sauberem Stopp das komplette Datenverzeichnis sichern. `backup` und `verify` öffnen das Ledger mit `journal_mode(WAL)` und brauchen deshalb ein beschreibbares Verzeichnis bei gestopptem Dienst; die ausführbare Befehlsfolge steht im [Restore-Runbook](docs/runbooks/RESTORE.md). Keine einzelne Live-Datei bei WAL kopieren. Konfiguration, Secret-Dateien getrennt verschlüsselt, ACL, SHA, Schema, Image-ID und Compose-Definition demselben Sicherungsstand zuordnen. Prüfsummen, zugriffsbeschränkte Kopie außerhalb der NAS, sieben Tagesstände und letzten qualifizierten Stand vorhalten. Aufbewahrung durch Betreiber bestätigen.
- Rücksicherung vor Erstfreigabe und vor Schemawechsel in neues isoliertes Volume nach [Restore-Runbook](docs/runbooks/RESTORE.md) proben, `verify` mit `integrity_check = ok`, Schema, Zeilenzahlen, gebundenen Beträgen und offenen Reservierungen vergleichen. Ohne Providerzugriff starten. Wiederherstellungszeit messen. Bei verlorenem Buchungszeitraum Ausführung bis zum externen Kostenabgleich sperren.

## LAN und WAN über HTTPS

**Verbindliche Anforderung der produktiven Version, keine optionale Erweiterung.** Worker MCP muss später wie das bestehende CK MCP sowohl im lokalen Netzwerk als auch von außen über das Internet erreichbar sein. Die Einrichtung erfolgt erst im Rahmen der produktiven Freigabe. Bis dahin werden keine Netzwerk-, Router- oder NAS-Änderungen durchgeführt; die lokale Qualifikation von v0.0.1 bleibt unverändert.

### Vorgaben

| Vorgabe | Festlegung |
| --- | --- |
| Container | eigenständig, 24/7, `restart: unless-stopped`, eigener Compose-Projektname, kein eingeschalteter Windows-PC als Voraussetzung |
| LAN | Zugriff über die lokale NAS-IP, authentifiziert |
| WAN | ausschließlich HTTPS über den bestehenden Port 443; keine direkte WAN-Freigabe interner Worker-MCP-Ports |
| Reverse Proxy | Synology Reverse Proxy, bestehendes DDNS- und TLS-Zertifikatskonzept |
| NAT-Loopback | kompatibel mit der vorhandenen Lösung; LAN-Clients erreichen denselben Dienst über die externe URL |
| URL | eigene, konfliktfreie MCP-URL ohne Überschneidung mit der CK-MCP-URL; Hostname und Pfad sind bei der Vorbereitung festzulegen |
| Authentifizierung | eigene Identitäten, eigene Secrets, eigenes Token- und OAuth-Konzept; auch im LAN verpflichtend, weil Modellaufrufe Kosten verursachen |
| Datenbank | eigene persistente Instanz, getrennt von CK MCP |
| Nachbardienst | keine Beeinträchtigung des bestehenden CK MCP |

Interne Bindung: DSM-Reverse-Proxy auf `127.0.0.1:18082` → Container-Port 8080, genau wie beim CK MCP, dessen authentifiziertes Backend auf `127.0.0.1:8001` liegt. Die Portvergabe ist von außen geprüft: 18082 antwortet auf der NAS nicht, die CK-Ports 8000 und 8001 sind belegt. Die endgültige Konfliktprüfung gehört auf die NAS, weil eine reine Loopback-Bindung von außen nicht sichtbar ist; siehe Erstinstallation Schritt 1. Docker vor 28 kann Loopback-Ports im selben L2-Netz erreichbar machen.

**Entscheidung LAN-Bindung.** LAN und WAN nutzen dieselbe HTTPS-URL über den bestehenden Reverse Proxy; der Container veröffentlicht weiterhin ausschließlich auf `127.0.0.1` und bekommt keinen zusätzlichen LAN-Listener. Authentifiziert wird in der Anwendung, also auch im LAN. Der unauthentifizierte LAN-Listener des CK MCP (Port 8000, `initialize` ohne Token beantwortet) wird ausdrücklich nicht übernommen. Reicht die NAT-Loopback-Schiene in einem Sonderfall nicht, ist ein zweiter Listener auf der NAS-LAN-Adresse die Nachrüstung — authentifiziert, ohne WAN-Freigabe, nach eigenem Entscheid. In keinem Fall wird ein interner Port direkt im WAN freigegeben.

### Befunde der lesenden Netzprüfung (13.12.2026, von einem LAN-Gerät)

| Prüfung | Befund |
| --- | --- |
| Ports der NAS, aus dem LAN geprüft | frei: 8080, 18082, 18083; belegt: 8000 und 8001 (CK MCP), 80 und 443 (DSM und Reverse Proxy), 5000 und 5001 (DSM), Plex |
| SSH auf der NAS | aktiv, aber auf einem Nicht-Standard-Port `<NAS_SSH_PORT>`; die Wahl umgeht die DSM-Warnung zum Standardport 22. Der Wert steht in der lokalen Konfiguration des Betreibers, nicht in Git. Ein erster Prüfversuch nur auf 22 und 2222 führte zu der falschen Annahme, der Dienst sei deaktiviert; berichtigt am 13.12.2026 |
| CK MCP im LAN | `http://<NAS_LAN_IP>:8000/mcp` antwortet ohne jede Authentifizierung (Server `uvicorn`) |
| CK MCP extern | `https://<PUBLIC_HOST>/mcp` liefert 401 mit `WWW-Authenticate: Bearer resource_metadata=…`, `Server: nginx` |
| OAuth des CK MCP | Aussteller ist die Basisadresse; `authorize`, `token`, `revoke` unter `/oauth/*`, Resource-URL `https://<PUBLIC_HOST>/mcp`, Scopes `mcp:read`, `mcp:write`, `offline_access`, PKCE S256, public Clients |
| Belegung der Herkunftsadresse | die CK-Regel deckt die ganze Basisadresse auf Port 443 ab: `/` liefert 404, `/mcp` und `/.well-known/*` das CK MCP |
| Zertifikat | Let's Encrypt, gültig bis 2027-02-08, SAN `*.ddns.example` **und** `ddns.example` |
| DNS | Wildcard ist aktiv: jeder Subhost von `ddns.example` löst auf die öffentliche Adresse |
| NAT-Loopback | ein LAN-Gerät erreicht `https://<PUBLIC_HOST>/mcp` über Port 443; ein Versuch brauchte einen zweiten Anlauf |
| Unbekannter Hostname | beantwortet die DSM-Standardseite (200), keine bestehende Regel greift |

**Folgerung für die URL.** Entschieden am 13.12.2026 und am selben Tag revidiert: Worker MCP bekommt **keine eigene Herkunftsadresse und keine eigene Reverse-Proxy-Regel**. Eine pfadbasierte Regel auf der Basisadresse von CK MCP streitet mit deren Regel um Pfad, Resource-URL und die `/.well-known`-Metadaten und ist deshalb ebenfalls verworfen. Externer Zugang entsteht ausschließlich über CK MCP (Abschnitt „Gemeinsamer Zugang über CK MCP“); der Worker selbst erhält keine öffentliche Adresse. `WORKER_ALLOWED_HOSTS` führt deshalb nur den Containernamen und Loopback — jede andere Herkunftsadresse lehnt der Wirtsschutz mit 403 ab.

### Netzwerkarchitektur nach der Analyse

Festgelegt am 13.12.2026, den Zugangsteil am selben Tag revidiert:

- Kein eigener Hostname, keine neue DSM-Reverse-Proxy-Regel, keine zusätzliche WAN-Portfreigabe, kein zweiter Port.
- Erreichbar ist der Worker im Netz `ck-worker-internal` unter `http://worker-mcp:8080/mcp` — Aufrufer ist allein CK MCP — sowie auf `127.0.0.1:18082` der NAS. Die Loopback-Bindung dient Prüfungen direkt auf der NAS und ist weder im LAN noch im WAN erreichbar.
- NAT-Loopback und die CK-Regel auf der Basisadresse bleiben unangetastet; LAN- und WAN-Zugang der Clients trägt CK MCP.
- Authentifiziert wird in der Anwendung mit eigenen statischen Bearer-Tokens; keine CK-MCP-Tokens, keine CK-MCP-OAuth-Schlüssel, keine geteilten Mounts.
- Weitere Clients werden nicht als Master-Clients integriert; ein eigener Weg zum Worker wäre eine neue Freigabe.

Resource-URL und Audience liegen auf keiner öffentlichen Adresse des Workers; eine eigene Ausstellerstufe für ihn ist damit gegenstandslos, solange der Zugang über CK MCP läuft.

### Vorbereitungsschritt vor der Umsetzung

Die CK-MCP-Konfiguration ist am 13.12.2026 von außen analysiert (Tabelle oben) und im [Referenzrepository](https://github.com/kaichri/synology-mcp-server) nachgelesen; die Konventionen sind übernommen, wo sie passen — Loopback-Backend für den Proxy, `config --quiet` vor jedem Compose-Aufruf, UID 10001, benanntes Volume, Healthcheck ohne Token, keine LAN-Veröffentlichung des authentifizierten Ports. Nicht übernommen: der unauthentifizierte LAN-Listener und das OAuth-Konzept, das Worker MCP heute nicht spricht. Was dabei von außen nicht sichtbar bleibt — Compose-Datei, Container-Manager-Version, bestehende Regeln und Listener auf der NAS —, erhebe ich mit dem temporären Deployment-Schlüssel in Schritt 1. Das Referenzverzeichnis `/volume1/NAS/docker/mcp-server` bleibt unberührt.

Konflikte zwischen beiden Diensten sind ausdrücklich zu prüfen und auszuschließen: OAuth-Endpunkte, Resource-URLs, Token-Audiences, Reverse-Proxy-Regeln, Ports und Zertifikate. Keine gemeinsam genutzten Tokens, OAuth-Schlüssel, Datenbanken oder Mounts.

### Clientkompatibilität

Aktive Master-Clients sind ausschließlich Codex und ChatGPT; DeepSeek Harness, Qoder, Antigravity und OpenClaw benötigen keine Worker-Client-Integration. Vor der Freigabe ist die Authentifizierung mit Codex und ChatGPT zu prüfen. Worker MCP spricht in v0.0.4 ausschließlich statische Bearer-Tokens aus der Token-Datei, kein OAuth. Clients mit einem Header-Zugang sind damit ohne weitere Stufe prüfbar; ein OAuth-Zwang wie beim CK MCP besteht nicht. Wer wie ChatGPT nur OAuth 2.1 mit Authorization Code und PKCE akzeptiert, braucht eine eigene Ausstellerstufe, die es ohne öffentliche Worker-Adresse gegenwärtig nicht geben kann — eigenständige Stufe, hier nicht enthalten. Die OAuth-Erweiterung im separaten Feature-Branch bleibt zurückgestellt. Siehe [Sicherheit](SECURITY.md).

### Proxy-Anforderungen

Proxy muss Host, Autorisierung, MCP-Header, Abbruch und ggf. SSE korrekt übertragen. Keine Pufferung langer Antworten, Proxy-Frist über Anwendungsfrist. Authentifizierung auch am Backend erzwingen. Erst DNS, TLS und Pfad, danach [Authentifizierung](SECURITY.md) testen. Direktzugriff aus zweitem LAN-Gerät sowie nicht erlaubtem Netz negativ testen, bei unerlaubter Erreichbarkeit Freigabe stoppen. Keine Änderung an DNS, Netzwerk, Zertifikaten, Firewall, Proxy oder Login ohne Freigabe.

### Produktive Netzabnahme

| Kriterium | Nachweis |
| --- | --- |
| MCP-Zugriff aus dem LAN | autorisierter `tools/list`- und Testaufruf von einem zweiten LAN-Gerät |
| MCP-Zugriff aus einem externen Netz | derselbe Nachweis aus einem gesperrten Netz über Port 443 |
| Gültiges HTTPS-Zertifikat | vollständige Kette, Hostname, Ablaufdatum |
| Korrekte Authentifizierung | gültige Zugangsdaten ergeben 200 |
| Ablehnung fehlender oder ungültiger Zugangsdaten | 401 ohne Token, 403 bei falschem Scope oder Origin, kein Provideraufruf |
| Keine direkte externe Erreichbarkeit interner Ports | Negativtest auf 18082 und den Container-Port von außen |
| Funktionierende NAT-Loopback-Lösung | LAN-Client erreicht die externe URL |
| Zugriff bei ausgeschaltetem Windows-PC | Nachweis ohne Beteiligung des Entwicklungsrechners |
| Unveränderte Funktion des bestehenden CK MCP | CK-MCP-Prüfung vor und nach der Einrichtung |
| Einhaltung aller bisherigen Budget- und Sicherheitsanforderungen | unveränderte Grenzen aus [Sicherheit](SECURITY.md) |

## Erstinstallation auf der DS423+ (v0.0.4)

Einmalablauf für den ersten Dauerbetrieb. Jede Änderung an NAS, Router, Reverse Proxy oder Windows-Firewall braucht die vorherige Freigabe der konkreten Änderung. Adressen stehen als Platzhalter da; die echten Werte gehören in `config.env` auf der NAS, nicht in Git. Verboten sind `docker compose down -v`, destruktiver Reset und jeder Eingriff in CK MCP, Plex, JDownloader oder OpenClaw.

**Schritt 0 — Zugang zur NAS.** SSH ist aktiv, auf dem Nicht-Standard-Port `<NAS_SSH_PORT>`; dieser Wert steht in der lokalen Konfiguration des Betreibers und in keiner Git-Datei. Für die Installation dient ein temporärer Schlüssel, den der Betreiber einmal einträgt und der nach Abschluss entfernt wird; der SSH-Dienst bleibt aktiviert, wie er es vorher war. Sitzung: `ssh -p <NAS_SSH_PORT> <benutzer>@<NAS_LAN_IP>`, Rechte über `sudo`. Alle Befehle der Schritte 1 bis 5 laufen in dieser Sitzung auf der NAS, die Befehle von Schritt 6 erhöht auf dem Windows-PC.

**Regeln für Root-Schritte im Terminal.** `sudo` verlangt auf der NAS ein Passwort, und das Ticket sitzt am Terminal: ein von `setsid` abgekoppelter Prozess findet es nicht und endet mit `sudo: a password is required`, obwohl `sudo -v` kurz vorher erfolgreich war — am 13.12.2026 auf der NAS so gemessen. Root-Schritte laufen deshalb **synchron im Vordergrund durch genau einen sudo-Aufruf** (`sudo python3 -u <skript>`), der im selben Terminal nach dem Passwort fragt; kein `sudo -v` vorher, kein zweites `sudo` nach der Abkopplung, kein Eintrag in `sudoers`, kein gespeichertes Passwort. Wer unbedingt abgelöst laufen lassen muss, koppelt aus einer bereits erhöhten Root-Shell ab (`sudo sh -c 'setsid python3 -u <skript> > <log> 2>&1 < /dev/null &'`) — der Kindprozess erbt root und braucht kein Ticket mehr. Ausgabe in ein Log mit `tee`, damit das Terminal live bleibt; der Logname trägt Zeitstempel und Shell-PID, damit ein zweiter Aufruf das Log eines laufenden Laufs nicht überschreibt. `-u` ist Pflicht: ohne sie bleibt ein umgeleitetes Log leer, und ein nie gestarteter Lauf ist dann von einem laufenden nicht zu unterscheiden. Die Pipeline endet mit dem Status von `tee`, nie mit dem des Programms — das Ergebnis kommt deshalb aus den Markern im Log (`RESULT …`, `exit=0`, `exit=1`, `exit=20`), nicht aus `$?`. Fehlt der Ende-Marker, hat der Lauf nicht begonnen; diese Meldung muss gesagt werden und darf nicht „der Lauf läuft weiter" lauten. Jede Installation hält eine atomare Sperre über `flock` auf einer Lock-Datei mit Pid, Commit und Zeit; der Kernel gibt sie bei Process-Ende frei, auch bei `kill -9`, eine vermeintlich veraltete Sperrdatei ist damit bedeutungslos. Zweiter Aufruf während eines laufenden Laufs endet mit Exit-Status 20 und ändert nichts. Lock-Datei und Statusdatei (`/tmp/…-status.json` mit Pid, Commit und Beginn) stehen auf Modus 644, damit der Halter ohne sudo sichtbar bleibt; Bestand des Laufs prüft `test -d /proc/<pid>`, denn `ps -eo` zeigt Root-Prozesse vor diesem Benutzer nicht. Exit-Status insgesamt: 0 Erfolg, 1 Abbruch mit Grund im Bericht, 20 Sperre belegt, 3 sudo nicht erteilt. `scp` braucht `-O`, weil der sshd der DSM kein SFTP-Subsystem anbietet.

**Nur für den separat freigegebenen historischen Notfallpfad ist Windows PowerShell 5.1 verbindlich.** Alle Launcher laufen unter `powershell.exe` (5.1), nicht unter PowerShell 7: `pwsh` akzeptiert Syntax, die 5.1 ablehnt, und umgekehrt findet 5.1 Fehler, die vor `pwsh` unsichtbar bleiben. Ein Launcher gilt erst als geprüft, wenn er unter 5.1 **ausgeführt** wurde — ein Syntaxbaum-Test (`PSParser`/`Language.Parser`) reicht nicht, weil er nur liest, nicht auswertet. Zwei Fehlerklassen entgehen dem Parsing: PowerShell-7-Konstrukte (`??`, ternärer Operator) und Texte, die 5.1 anders liest, etwa Python-Artifikation `'%s%s' % (…)`: 5.1 sieht darin `%` als Alias von `ForEach-Object` und meldet `Der Wert "%s%s" kann nicht in den Typ "System.Int32" konvertiert werden` (`InvalidCastFromStringToInteger`) — am 13.12.2026 im Start-Launcher so aufgetreten, vor dem `ssh`-Aufruf, also ohne jede Änderung auf der NAS. Jeder Launcher hat deshalb einen rein lesenden Prüfmodus ohne sudo und ohne Seiteneffekt: `-DryRun` bei `start-worker-install.ps1`, `run-worker-install.ps1`, `run-gateway.ps1` und `run-rollback.ps1`, `-Show` bei `setup-inference-forward.ps1`. Vor jedem Live-Start wird der geplante Befehl einmal mit diesem Prüfmodus durchlaufen; er prüft Manifest, lokale Dateien, Stand auf der NAS und Sperre und gibt bei den Installations-Launchern das unveränderte Fernkommando aus.

**Schritt 1 — Konfliktprüfung, lesend.** Abbruch bei jedem Treffer.

```bash
docker version --format '{{.Server.Version}}' && docker compose version
docker ps --format '{{.Names}}  {{.Ports}}'
sudo netstat -ltn | grep -E ':(18082|8080)[[:space:]]' || echo "18082 und 8080 frei"
ls -d /volume1/NAS/docker/worker-mcp 2>/dev/null || echo "Zielverzeichnis frei"
free -m && uptime && df -h /volume1
# Ressourcenfähigkeiten der NAS: Controller, CPU-Quota, Speichercontroller, Cgroup-Stufe
cat /proc/cgroups
ls /sys/fs/cgroup/cpu/cpu.shares /sys/fs/cgroup/cpu/cpu.cfs_quota_us 2>&1
ls -d /sys/fs/cgroup/pids /sys/fs/cgroup/memory 2>&1
docker info --format 'cgroup={{.CgroupDriver}}/{{.CgroupVersion}} kernel={{.KernelVersion}} ncpu={{.NCPU}} ram={{.MemTotal}}'
```

`docker compose version` entscheidet, ob die bestehende Compose-Datei mit `depends_on … required: false` gültig ist. **`config --quiet` ist auf der DSM kein Gültigkeitsnachweis**: Compose v2.20.1 (NAS-Stand 13.12.2026, Docker 24.0.2) kennt das Schlüsselwort `required` nicht, erklärt die Datei mit `config --quiet` für gültig und scheitert an jedem Befehl, der den Abhängigkeitsgraphen auflöst, mit `no such service: worker-mcp-qoder` — gemessen mit dem Binary v2.20.1, weil `docker compose config` keinen Daemon braucht. Gültigkeitsnachweis ist deshalb `docker compose --env-file .env -f <datei> config --services`, und der Build nutzt die Core-only-Datei `docker-compose.core.yml` (Schritt 5).

**Ressourcenfähigkeiten der NAS (gemessen 13.12.2026 auf der DS423+).** Grenzen nicht nacheinander beim Start entdecken, sondern vorab vollständig prüfen. Der Installer tut das als Schritt `capabilities` mit zwei unabhängigen Quellen: Kernel-Fakten aus `/proc/cgroups` und `/sys/fs/cgroup` (Spalte „Nachweis“, ohne Daemon) und je Einstellung ein Wurf-Container, angelegt aber nie gestartet, sofort entfernt. Verlangt die Compose-Datei eine Grenze, die der Daemon ablehnt **oder** deren Kernel-Nachweis fehlt, bricht der Lauf mit der ganzen Liste ab; beide Listen stehen im Bericht (`unsupported`, `kernel_missing`).

| Einstellung | Nachweis auf der NAS | Ergebnis | Folge für `docker-compose.core.yml` |
| --- | --- | --- | --- |
| Cgroup-Stufe, Treiber | `docker info`, Mounts in `/proc/mounts` | v1, `cgroupfs`, Kernel `4.4.302+`, 4 CPU, 18 GB RAM | keine Cgroup-v2-Schlüssel |
| Controller | `/proc/cgroups` | cpuset, cpu, cpuacct, blkio, memory, devices, freezer | nur diese sind wirksam |
| CPU-Quota (`cpus`) | `/sys/fs/cgroup/cpu/cpu.cfs_quota_us`, `cpu.stat` | **fehlt** — Kernel ohne CFS-Bandbreite | nicht setzbar; Daemon: „NanoCPUs can not be set …" |
| CPU-Gewicht (`cpu_shares`) | `/sys/fs/cgroup/cpu/cpu.shares` | vorhanden (Vorgabe 1024) | `cpu_shares: 512` statt Quota |
| Prozessgrenze (`pids_limit`) | `/proc/cgroups`, `/sys/fs/cgroup/pids` | **kein pids-Controller** | entfällt, ist nicht durchsetzbar |
| Speichergrenze (`mem_limit`) | `/sys/fs/cgroup/memory/memory.limit_in_bytes` | vorhanden, auch `memsw` | `mem_limit: 512m` bleibt |
| Rootfs read-only, `cap_drop ALL`, `no-new-privileges`, `tmpfs` ohne Ausführung | Wurf-Container | alle angenommen | bleiben unverändert |

Die volle `docker-compose.yml` (Referenz für Rechner mit CFS-Bandbreite und pids-Controller) behält Quota und Prozessgrenze; auf einer anderen NAS dieselbe Prüfung vor der Freigabe wiederholen und diese Tabelle fortschreiben. Der Bericht des Starts hält zusätzlich die tatsächlich gesetzten Werte fest (`HostConfig` im Schritt `start`).

**Widerspruch der Probe (gemessen 13.12.2026, Ursache offen).** Drei Läufe desselben Tages widersprechen sich für genau zwei Einstellungen. In den abgebrochenen Läufen 13:43 und 14:01 (`report-20261213-134342-23715.json`, `report-20261213-140109-29887.json`) lehnte der Daemon die Wurf-Container ab: `cpus` mit „NanoCPUs can not be set, as your kernel does not support CPU CFS scheduler or the cgroup is not mounted“, `pids_limit` mit „Error response from daemon: pids cgroup is not supported on this platform“; die Core-Datei verlangte damals noch beide, der Lauf brach also berechtigt ab. Im erfolgreichen Endlauf 14:19 (`report-20261213-141920-6064.json`) meldete dieselbe Probe mit denselben Flags für `cpus` und `pids_limit` `ok`, während **dieselbe Datei** im selben Schritt `cgroup_cpu_cfs_quota: false` und `cgroup_pids: false` festhielt und die Controller-Aufzählung keinen pids-Controller nennt. Warum der Daemon einmal ablehnt und einmal annimmt, ist nicht ermittelt und ohne neuen Auftrag nicht untersucht. Messbar bleibt: `docker create` beweist für `cpus` und `pids_limit` nichts über den Kernel, die Cgroup-Werte entstehen erst beim Start, und ob dann tatsächlich begrenzt wird, ist für diese zwei Grenzen nie gemessen (kein Start mit `cpus` oder `pids_limit`). Deshalb gilt seit diesem Befund die Kernel-Prüfung als zweite Bedingung (`kernel_missing` im Installer), die Probe allein genügt nicht. Die Core-Datei verlangt weiterhin nur `cpu_shares` und `mem_limit`, deren Kernel-Nachweis vorhanden ist.

**Schritt 2 — Quelle auf die NAS.** Repository nach Freigabe anlegen und die freigegebene SHA pushen, dann:

```bash
cd /volume1/NAS/docker && git clone <repository> worker-mcp && cd worker-mcp && git rev-parse HEAD
```

Update später mit `git fetch` und `git merge --ff-only <freigegebene SHA>` (Schritt 5 unten).

**Schritt 3 — Verzeichnisse und Dateien.**

```bash
# einmalig: das gemeinsame Netz mit CK MCP, ohne das beide Compose-Dateien ungültig sind
docker network ls --format '{{.Name}}' | grep -x ck-worker-internal \
  || docker network create --driver bridge ck-worker-internal
mkdir -p secrets secrets.shared
cp config.env.example config.env   # Werte aus Schritt 4 einsetzen
printf 'WORKER_IMAGE_TAG=0.0.4\nWORKER_VERSION=0.0.4\nWORKER_SOURCE_SHA=<SHA>\n' > .env
chmod 700 secrets secrets.shared && chmod 600 config.env .env
```

Das Netz `ck-worker-internal` ist eine gewöhnliche Bridge, bewusst ohne `internal: true` — CK MCP muss internetwärts bleiben. Getrennt davon hält `worker-mcp-qoder-net` sein `internal: true`. Nur die Projekte Worker und CK MCP treten bei; alle anderen Container der NAS erreichen den Worker weder über den Namen noch über die interne Adresse.

`config.env` und `.env` gehören dem Konto, das Compose ausführt, und bleiben außerhalb von Git. Der Core liest `config.env` nicht selbst: Compose liest sie und gibt die Umgebung weiter, der Core liest die Token-Datei schreibgeschützt unter `/run/secrets`. `secrets.shared` bleibt leer; das Qoder-Profil wird nicht gestartet und `WORKER_QODER_ENABLED` bleibt ungesetzt.

**Schritt 4 — Werte für `config.env`.** Gegenüber `config.env.example` ändern oder setzen:

| Schlüssel | Wert |
| --- | --- |
| `WORKER_PROVIDER` | `local` |
| `WORKER_LOCAL_BASE_URL` | `http://<PC_LAN_IP>:18080/v1` |
| `WORKER_LOCAL_MODEL` | die Kennung, die `/v1/models` meldet — für Basalt `Qwen3.8-Flash-Next NVIDIA-NVFP4` |
| `WORKER_LOCAL_CONTEXT_TOKENS` | `262144` (über dem gemeldeten Wert lehnt der Start ab) |
| `WORKER_LOCAL_REASONING_EFFORT` | leer bis Maya über denselben Adapter qualifiziert ist |
| `WORKER_LOCAL_CALL_TIMEOUT_MS` | `120000`, `WORKER_LOCAL_DIAL_TIMEOUT_MS` `2000` |
| `WORKER_ALLOWED_HOSTS` | `worker-mcp,127.0.0.1,localhost` — der Containername trägt den internen Aufruf durch CK MCP (Abschnitt „Gemeinsamer Zugang über CK MCP“), Loopback trägt den Healthcheck; ohne Eintrag lehnt der Wirtsschutz mit 403 ab. Eine öffentliche Herkunftsadresse ist nicht vorgesehen |
| `WORKER_TOKEN_FILE` | `/run/secrets/worker_token` |
| unverändert | `WORKER_LISTEN_ADDR`, `WORKER_HEALTH_ADDR`, `WORKER_DB_PATH`, Fristen, Ratengrenzen, USD-Grenzen |

`WORKER_LOCAL_ALLOWED_NETS` bleibt leer: das private Adressnetz liegt in RFC1918 und ist zugelassen. Die drei Werte in `.env` (`WORKER_IMAGE_TAG`, `WORKER_VERSION`, `WORKER_SOURCE_SHA`) dienen nur der Compose-Interpolation und dem Image-Label. Die USD-Grenzen wirken auf der lokalen Route nicht (kein Messwert), bleiben aber als äußere Grenze für jede künftige Cloud-Route stehen.

**Schritt 5 — Build, Tokens, Start.** Nur der Core, kein Profil, kein Adaptercontainer. Gebaut und gestartet wird über `docker-compose.core.yml`: die volle Datei hält den Adapter mit `depends_on … required: false` für optional, und Compose v2.20.1 der DSM kennt dieses Schlüssel nicht. Nachweis der Gültigkeit ist `config --services`, nicht `config --quiet`.

```bash
docker compose --env-file .env -f docker-compose.core.yml config --services   # genau ein Dienst: worker-mcp
docker compose --env-file .env -f docker-compose.core.yml build --pull worker-mcp
docker run --rm --entrypoint /usr/local/bin/worker-mcp worker-mcp:0.0.4 token <client> 720
# Zugang für CK MCP: eigener Klient mit genau einem Scope, kein Token in eine Config-Datei
docker run --rm --entrypoint /usr/local/bin/worker-mcp worker-mcp:0.0.4 token ck 720 worker:execute
# jede Ausgabezeile "entry=…" als eigene Zeile in secrets/worker_token; keinen Beispielwert übernehmen
chmod 600 secrets/worker_token
docker compose --env-file .env -f docker-compose.core.yml up -d worker-mcp
docker compose ps && docker inspect --format '{{.State.Health.Status}}' worker-mcp
docker stats --no-stream worker-mcp
```

Je Client eine Zeile, Ablauf nach 720 Stunden; Rotation und Widerruf brauchen einen Neustart, weil die Datei nur beim Start gelesen wird. Der Healthcheck läuft alle 30 s über den Binary-Unterbehelf und prüft Schema und Datenbank-Lesezugriff, ohne Inferenz und ohne Detailausgabe.

**Wiederaufnahme nach einem abgebrochenen Build oder Start.** Der Ablauf unterbricht vor dem Bild, wenn die Compose-Datei den Adapter nicht auflöst, und vor dem Start, wenn der Daemon eine Ressourcenfähigkeit nicht bietet; Projektverzeichnis, `config.env`, `.env`, Secrets-Verzeichnisse und das Netz bleiben dann angelegt zurück. Wiederaufnahme ist kein zweiter Erstlauf: `--resume` prüft Quelle (Archiv-Prüfsumme gegen das Manifest), Konfiguration, Verzeichnisse, Netz und vorhandene Tokens und schreibt nichts davon neu. Ein vorhandenes Bild bleibt stehen — `step build` meldet `preserved` mit Image-Kennung, `--rebuild` baut nur auf ausdrücklichen Wunsch neu — und eine vorhandene Token-Datei bleibt unangetastet; der Bericht hält die Fingerabdrücke der Klienten fest, damit derselbe Stand wie bei der Erzeugung nachweisbar bleibt. Gebaut, geprüft und gestartet wird erst nach diesen Prüfungen; die Fähigkeitsprüfung läuft vor dem Start, nicht danach. Dieselbe `flock`-Sperre, dasselbe Sitzungsverzeichnis-Schema (Alter Bestand bleibt unverändert), neuer Log- und Berichtstempel. Abbruch bleibt bei: abweichender Konfiguration, fehlender Datei im Projekt, bestehendem Container, belegtem Hafen, bereits vorhandener Token-Rohdatei und abgelehnten Ressourcen-Grenzen. Keine Datenbank, kein Volume und kein Secret wird dabei gelöscht oder überschrieben. Der Start-Launcher reicht das als `-Resume` und `-Rebuild` durch; sein Prüfmodus `-DryRun` unter `powershell.exe` 5.1 zeigt vor dem Live-Start das unveränderte Fernkommando samt Flags, ohne zu starten und ohne sudo.

**Schritt 6 — Inferenzzugang auf dem Windows-PC.** Die Engines bleiben auf `127.0.0.1:8080` unverändert; Port 8080 bleibt für die lokale Nutzung erhalten. Weiterleitung auf eine Adresse des LAN, Zugang über die Windows-Firewall:

```bat
netsh interface portproxy add v4tov4 listenaddress=<PC_LAN_IP> listenport=18080 connectaddress=127.0.0.1 connectport=8080
netsh advfirewall firewall add rule name="Worker MCP Inferenz NAS" dir=in action=allow protocol=TCP localport=18080 remoteip=<NAS_LAN_IP> profile=any
netstat -ano | findstr :18080
netsh interface portproxy show all
sc query iphlpsvc
```

Rückbau: dieselben Befehle mit `delete` statt `add`. Was diese Wahl trägt: kein Eingriff in die Engines, kein zusätzlicher Dienst, kein eigener Weiterleiter in der Wartung, Port 18080 bleibt im WAN unangetastet und erreicht keine andere Engine und keinen anderen Dienst auf dem PC. Grenzen: Klartext-HTTP im LAN und Zugang allein über die Quelladresse, ohne Token — ein Gerät, das die Adresse der NAS vortäuscht, läse mit. Die LAN-Verbindung des PCs steht im Profil „Öffentlich“, deshalb `profile=any`. Der Portproxy gehört zum Dienst „IP-Hilfsprogramm“ (`iphlpsvc`), nicht zur Freigabe von Internetverbindungen; nach einem Neustart entscheidet dessen Zustand, ob die Weiterleitung wieder steht. Ein PC-Neustart ist deshalb Pflichtprüfung in Schritt 8. Fällt die Weiterleitung nach einem Neustart aus, entscheidet der Betreiber zwischen einem eigenen kleinen Weiterleiter und der Bindung der Engine an die LAN-Adresse — beides eigene Aufträge.

**Schritt 7 — Reverse Proxy.** Keine Regel, keine neue Herkunftsadresse (Entscheidung vom 13.12.2026). Clients ohne Header-Zugang erreichen den Worker über CK MCP auf der bestehenden CK-Regel (Abschnitt „Gemeinsamer Zugang über CK MCP“), Clients mit Header-Zugang haben in dieser Ausbaustufe keinen Weg zum Worker. Die bestehende CK-Regel auf der Basisadresse bleibt unangetastet; es entstehen kein neuer Port, kein neuer DNS-Eintrag und kein neues Zertifikat.

**Schritt 8 — Abnahme.** Jeder Punkt mit gemessenem Wert, offene Punkte als offen.

| Prüfung | Soll |
| --- | --- |
| Health und Ressourcen | `healthy`, `docker stats` mit tatsächlichem RAM und CPU, Neustartzähler 0 |
| MCP Discovery | `initialize` und `tools/list` über `http://127.0.0.1:18082/mcp` auf der NAS und über `http://worker-mcp:8080/mcp` aus einem Container im Netz `ck-worker-internal`; zusätzlich negativ: von einem Container ohne dieses Netz und von einem zweiten LAN-Gerät ist der Worker nicht erreichbar |
| Authentisierung | 401 ohne Token, 401 mit falschem Token, 403 bei fremdem Host, kein Provideraufruf |
| Engine aus dem Container | `GET /v1/models` beantwortet, Identität und `n_ctx` wie gemeldet; kein Inferenzauftrag |
| Eine synthetische Delegation | nur nach eigener Freigabe; `provider=local`, `cost_usd=0`, Ledger `integrity=ok` |
| PC ausgeschaltet | `PROVIDER_UNAVAILABLE`, `Sent: false`, Auftrag bleibt wiederholbar, kein Fallback auf eine andere Route |
| Reasoning-Abschneidung | zu kleines Ausgabebudget meldet „answer truncated at the output limit“, nicht „fehlender Inhalt“ |
| PC-Neustart | `iphlpsvc` läuft, Portproxy und Firewall-Regel danach noch wirksam |
| Backup und Restore | `backup`, `verify` mit `integrity_check = ok`, Rücksicherung in neues Volume nach [Runbook](docs/runbooks/RESTORE.md) |
| Kontrollierter Neustart | `docker compose restart worker-mcp`, Auftrag läuft nicht zweimal, Ledger unverändert |
| Nachbarlast | CK MCP unverändert: 401 auf `/mcp`, 200 auf den `/.well-known`-Dokumenten, 8000 im LAN wie vorher; Plex und JDownloader unberührt |
| Kein Cloud-Pfad | `worker-mcp verify`, keine Reservierung in USD, keine OpenRouter- oder Qoder-Aufrufe |

**Abnahme-Stand 13.12.2026, Stufe „ohne root“ (gemessen).** Die Abnahme ist ein Leselauf von der NAS aus (ein Aufruf, keine Änderung, keine Inferenz) und läuft in zwei Stufen: ohne root die HTTP-Oberfläche, mit root alles, was den Daemon, die Token-Datei oder das Container-Innere braucht. Ohne root gemessen: MCP-Discovery über `http://127.0.0.1:18082/mcp` mit Token liefert genau `worker_execute` (Protokoll `2025-06-18`, Sitzung aus `initialize` wiederverwendet); 401 ohne Token samt `WWW-Authenticate: Bearer realm="worker-mcp"`; 401 mit unbekanntem Token; Wirtsschutz für `worker-mcp`, `localhost` und `127.0.0.1:18082` mit Token 200 und ohne Token 401; fremder Host 403 — mit *und* ohne Token, der Wirtsschutz liegt also vor der Authentisierung; fremder Origin ebenso 403; `GET /mcp` 405. Reichweite: auf der NAS horcht nichts auf 18082 oder 8080 außer der Schleife (die Abbildung macht `dockerd`), vom Rechner aus sind 18082 und 8080 der NAS abgelehnt, CK MCP auf 8000 antwortet wie vorher. Ende: 14 Prüfungen bestanden, 0 fehlgeschlagen, 15 nicht ausgeführt. **Offen, weil root erforderlich:** Zustand und Grenzen des Containers aus `HostConfig`, Health über `/live`, `/ready` und den Healthcheck-Helfer im Container, Fingerabdrücke und Scopes der beiden Klienten, Mitglieder des Netzes `ck-worker-internal`, Erreichbarkeit der Engine vom Container aus, Modus der geheimen Datei auf der CK-Seite. **Bewusst nicht ausgeführt:** jeder `worker_execute`-Aufruf beim Worker, jede Inferenz, jeder Cloud- oder Qoder-Pfad.

**Schritt 9 — Sicherung.** Nach der Abnahme: Aufträge abwarten, Dienst stoppen, `worker-mcp backup`, dann `config.env`, `secrets/` und die Compose-Definition verschlüsselt außerhalb der NAS ablegen; Prüfsumme, Image-ID und SHA zum Stand. Für den Dauerbetrieb die tägliche Regel aus Abschnitt „Konfiguration und Persistenz“.

## Gemeinsamer Zugang über CK MCP (v0.0.4)

Entschieden am 13.12.2026: CK MCP wird der gemeinsame Zugang. Der Worker bleibt ein eigenständiges Compose-Projekt mit eigener Datenbank, eigenen Secrets, eigenem Budget und eigenen Anbietern; er bekommt keine eigene Herkunftsadresse (Schritt 7 bleibt ohne Regel). ChatGPT spricht weiterhin ausschließlich CK MCP über die bestehende CK-Regel auf Port 443 an, und CK MCP ruft das einzige Worker-Werkzeug `worker_execute` intern über das Netz `ck-worker-internal` auf. Dafür entstehen keine neue öffentliche Adresse, keine zweite Reverse-Proxy-Regel und kein zweiter Port. CK MCP ist dort der Client des Workers — eine Richtung, keine Gegenrichtung, keine Weitergabe von OAuth-Marken an den Worker, keine rekursive Delegation.

**Vorbereitung.** Das Netz entsteht einmalig (Schritt 3 der Erstinstallation) und muss vor jedem Compose-Befehl beider Projekte bestehen, weil beide es als `external` führen. Es wird von keinem der beiden Projekte gelöscht; `docker network rm` erst, wenn das letzte Projekt es nicht mehr braucht.

**Zugang.** CK MCP erhält einen eigenen Klienten mit dem einzigen Scope `worker:execute` und Pflichtablauf (Schritt 5). Der Token-Wert steht in `secrets/worker-mcp-token.txt` der CK-Seite: Eigentümer 10001, Modus 600, Compose hängt die Datei als `/run/secrets/worker_mcp_token` ein. Der CK-Client benutzt `http://worker-mcp:8080/mcp`, also den Containernamen im gemeinsamen Netz — nie die öffentliche Adresse, kein Token in der URL, Klartext ausschließlich innerhalb dieses Netzes. `WORKER_ALLOWED_HOSTS` muss den Eintrag `worker-mcp` enthalten; fehlt er, antwortet der Wirtsschutz mit 403.

**Grenzen.** Die Abrechnung der Worker-Aufträge läuft unter diesem einen Klienten, nicht je OAuth-Nutzer — für den persönlichen Betrieb angenommen. Der Worker selbst bleibt ohne jede Authentifizierung erreichbar, wer immer im gemeinsamen Netz liegt; deshalb treten nur die zwei Projekte bei. Eine Firewall auf der NAS unterscheidet Container nicht, das Netz ist die Grenze.

**Ausgangsinventar vor dem Zugang (gemessen 13.12.2026, lesend, ohne root).** CK MCP im LAN-Zuhörer: 29 Werkzeuge, `worker_execute` dort **nicht** enthalten; `/healthz` 200; extern ohne Token 401; beide OAuth-Dokumente `/.well-known/oauth-protected-resource` und `/.well-known/oauth-authorization-server` 200. Diese Werkzeugliste ist der Maßstab für den Erhalt: Das Update prüft nach dem Tausch, dass alle diese Namen weiterhin antworten, und nennt fehlende namentlich. Der Zuhörer ohne Token bleibt der erwartete Zustand — der statische-Token-Pfad von CK MCP trägt nur `mcp:read` und lehnt `worker_execute` vor dem Werkzeug selbst ab; eine echte Delegation darüber ist nicht möglich und war nicht Teil dieses Schritts.

**Abnahme.** Jede Zeile mit gemessenem Wert, offene Punkte als offen.

| Prüfung | Soll |
| --- | --- |
| Interner Aufruf | `worker_execute` aus dem CK-Container gegen `http://worker-mcp:8080/mcp`: `status=ok`, Anbieter wie konfiguriert, `attempts=1`, Ledger-Buchung unter dem Klienten `ck` |
| Duplikatschutz über beide Dienste | derselbe Auftrag erneut → `duplicate=true` bei gleichem `request_id`, kein zweiter Provideraufruf |
| Trennung des Netzes | Container ohne `ck-worker-internal`: kein DNS-Treffer auf `worker-mcp`, kein Durchkommen auf die interne Adresse |
| Worker-Ausfall | CK antwortet `UNAVAILABLE` mit `cause` und `retry_after_ms`; der zweite Aufruf innerhalb der Frist kostet keinen neuen Verbindungsversuch; CK bleibt `healthy`, `/healthz` liefert 200, alle anderen Werkzeuge unverändert |
| Unauthentifizierter Zuhörer | `tools/list` über Port 8000 ohne `worker_execute`, eine direkte Anfrage dorthin wird serverseitig abgelehnt |
| Nachbarlast | CK MCP in allen bestehenden Werkzeugen, OAuth-Dokumenten und Healthchecks unverändert; Plex und JDownloader unberührt |
| Rückbau | die vorige Compose-Datei von CK MCP braucht weder Netz noch Secret-Datei; CK läuft nach dem Rückbau ohne das gemeinsame Netz weiter |

**Rückbau.** CK-Seite: die gespeicherte vorige `docker-compose.yml` wiederherstellen und das Bild des vorherigen Standes starten — sie kennt weder das Netz noch die Secret-Datei, der Rückbau hängt also an keinem neuen Objekt. Worker-Seite: die `ck`-Zeile aus `secrets/worker_token` entfernen und den Worker neu starten; damit ist der Zugang widerrufen, der Worker selbst bleibt unberührt. Das Netz erst löschen, wenn beide Projekte es nicht mehr führen.

## Update in zwölf Schritten

1. Im Worker-Verzeichnis Ist-Zustand mit Git-Status, Branch, HEAD, laufender Image-ID samt Revision, Compose-Version, Mounts, Schema und Health dokumentieren. Abweichungen oder lokale Änderungen klären. Beim Erststart fehlenden Vorgänger vermerken.
2. Sicherung wie oben verifizieren. Altes Image lokal mit eindeutigem Tag erhalten. Bei längerer Entwicklungszeit unmittelbar vor Umschaltung erneut sichern und Änderungen seit Schritt 1 prüfen.
3. Auf Windows entwickeln, Offline-, Integrations-, Transport-, Migrations-, Restore- und Linux-AMD64-Tests durchführen. Experimente unter separatem Projektnamen mit eigenen Ports, Volumes, Konfigurationen, Testidentitäten und Budgets.
4. Diff, Abhängigkeiten, Tests und Rollback reviewen. Erst nach Freigabe auf GitHub veröffentlichen. Produktionsfreigabe getrennt dokumentieren, Ziel-SHA festhalten.
5. Nur Worker-Repository auf NAS aktualisieren. Nach git fetch geprüften Ziel-Commit mit `git merge --ff-only <freigegebene-SHA>` übernehmen, HEAD vergleichen. Bei Divergenz stoppen.
6. Bestehende config.env, Secrets, Rechte und Volume erhalten. Neue Pflichtfelder nur als geprüfte Ergänzung durch Betreiber. Dienstafflamme mit `docker compose config --services` prüfen (nicht nur `config --quiet`, siehe Erstinstallation Schritt 1) und Release-Zuordnung prüfen.
7. `docker compose build --pull` ausführen, mit demselben Profil wie im Betrieb. Digest-Pins, freien Speicher und neue Image-IDs von Core und Adapter prüfen. Bei Fehler Altbetrieb erhalten.
8. Neue Aufträge sperren, laufende abwickeln, finalen Backupstand bestätigen. `docker compose up -d` nur für Worker. Versionierte Migrationen unter exklusiver Sperre. Keine automatische destruktive Migration.
9. `docker compose ps`, Health, Restart-Zähler, Ressourcen und begrenzte bereinigte Logs prüfen. Mounts und Revision mit Soll vergleichen. Bei aktivem Profil zusätzlich die Gesundheitsprüfung des Adapters und den Kontrollkanal prüfen.
10. MCP- und Provider-Smokes gemäß Tabelle durchführen. Kostenpflichtige Tests nur mit eigenem genehmigten Rahmen.
11. Codex und ChatGPT einzeln prüfen. Bei Schemaänderung Discovery erneuern. Cloud-Pfad von unabhängigem Client bei ausgeschaltetem Windows-PC verifizieren. Erst nach Erfolg für normale Aufträge öffnen.
12. Bei fehlerhafter Migration, Exposition, Datenabweichung, instabilem Health, beeinträchtigten Nachbardiensten oder fehlgeschlagener Pflichtprüfung zurückrollen. Ergebnis und Zeit dokumentieren.

**Rollback** — Worker-Zulauf schließen, nur Worker stoppen, Fehlerstand und seit Backup entstandene Buchungen sichern. Bei kompatiblem Schema altes verifiziertes Image per vorab getesteter separater Compose-Definition mit gleichem Projektnamen, explizitem Image-Tag und --no-build --pull never starten. Image-ID prüfen. Bei Inkompatibilität zuvor Sicherung nach [Restore-Runbook](docs/runbooks/RESTORE.md) in neues Volume und passende Konfiguration in separaten Pfad wiederherstellen. Keine widerrufenen Secrets reaktivieren. Ledger und externe Nutzung abgleichen. Schritte 9–11 wiederholen. Git bleibt auf neuem Stand, Abweichung markieren und später per geprüftem Revert-Commit und Fast-forward angleichen. Ohne qualifizierten Vorgänger Worker abgeschaltet lassen.

**Verboten** sind `docker compose down -v`, unkontrolliertes Löschen, Force-Pull, destruktiver Reset, Überschreiben der Konfiguration und Änderungen an CK, OpenClaw, Plex oder JDownloader.

## Rückweg von v0.0.6 auf v0.0.5 (Rezept, vorbereitet am 16.12.2026, nicht freigegeben)

Jeder NAS-Eingriff folgt der zentralen Verwaltung: Ziel, Revision, Ausfallzeit, betroffene Dienste, Sicherungsumfang und Rückweg vorab nennen und erst nach Freigabe einmalig mit unverändertem Hash ausführen. Die Rückbau-Reihenfolge ist die umgekehrte des gemeinsamen Release: zuerst CK MCP auf den Vorgänger, dann Worker MCP. **Voraussetzung ist das ausgeführte Verwaltungsupdate** (Abschnitt „Produktivstand v0.0.6“): die installierte Fassung `b08c5579…` enthält den Ledger-Downgrade und die MVP-Erweiterungen; die historische Fassung `492195ea…` enthielte ihn nicht und würde ein Schema-3-Ledger unverändert lassen.

**Tatsächliche Rückbauziele (nach v0.0.6-Deploy).** Worker-Vorgänger ist der Container `3d864f56c7a1…` mit Image `sha256:5b412765…` (v0.0.5, Routen-Env; der ursprüngliche v0.0.5-Container `fe3ad0fe…` ist archiviert). CK-Vorgänger ist der Container `b849b41b83e0…` mit Image `sha256:b5701f14…`; das frühere CK-Vorgängerimage `f03c96e5…` (`55fccc7`) ist exited/unhealthy und kein Rückbauziel. `b5701f14…` ist keinem Git-Commit belegt zugeordnet und wurde nicht als `55fccc7` verifiziert; möglich sind `55fccc7`/`dbae21b` (v0.0.5-App) oder `cc9707d` (Telegram-Forum, bereits in `main`). Vor jedem Rollback Ziel-IDs über `nas status` und `plan rollback` bestätigen, beim Worker das Image-Label `worker-mcp.ledger-downgrade=3-to-2` prüfen und die Schema-3-Backups `e2045806…`/`2ed8ee30…` sowie die Restore-Probe `0000aac0…` berücksichtigen.

**Ledger-Downgrade vor dem Altbetrieb.** Der v0.0.5-Binärstand liest kein Ledger-Schema 3. Die zentrale NAS-CLI (`nas-admin/local_cli.py`, `operations.rollback`) prüft deshalb am laufenden Worker-Container das Contract-Label `worker-mcp.ledger-downgrade:3-to-2` und führt nach dem Stoppen, aber vor dem Umbenennen und dem Start des Vorgängers aus:

```bash
docker run --rm --network none --read-only --security-opt no-new-privileges \
  --user 10001:10001 --tmpfs /tmp:rw,noexec,nosuid,size=32m \
  --volume <worker-data-volume>:/data <aktuelles-worker-image> downgrade /data/worker.sqlite3
```

Der Befehl erstellt ein verifiziertes Backup, wandelt Schema 3 zurück auf Schema 2 und bricht bei jedem Fehler ab, bevor der Vorgänger startet. Die zentrale Verwaltung verwendet dafür automatisch das Image des aktuell laufenden Worker-Containers und prüft dessen Label `worker-mcp.ledger-downgrade:3-to-2`. **Fehlendes Label:** `downgrade_worker_ledger` liefert `None`; der Rollback startet den Vorgänger dann **ohne Wandlung** (kein kontrollierter Abbruch). Nur ein **anderer Labelwert** als `3-to-2` bricht ab. Bei einem v0.0.6-Container mit Schema 3 wäre das Starten von v0.0.5 auf Schema 3 ein Fehler; deshalb vor jedem Worker-Rollback das Label am laufenden Container per read-only `docker inspect`/Rettungszugang bestätigen. Fehlt es, **kein CLI-Rollback ohne Rettungsplan**: zuerst Rettungszugang/read-only-Inspect, Image-/Container-Label und Hash-Kette klären, ggf. manueller Downgrade im Rettungsplan, nicht im standardisierten `apply rollback`. Ein `held`/`unresolved`-Versuch oder ein Integritätsfehler führt zum kontrollierten Abbruch, bevor umbenannt oder gestartet wird; v0.0.6 bleibt dann gestoppt und kann über `recover` wieder gestartet werden. Nachweis: `scripts/schema_rollback_proof.py` mit den echten Binärständen `07063f3` (v0.0.5) und dem bisherigen finalen Stand `ba361dbb…` (17/17 Proofs, gelten weiter, da Ledger-/Downgrade-Code unverändert); der Docker-Downgrade-Test mit dem neuen Endkandidaten `e39c0aac…` ist bestanden (Details im [AP-E-Bericht](docs/reviews/V0_0_6_AP_E_REPORT.md) und in der Evidenz `docker-downgrade-919caec.log`).

**Hash-Aktualisierungen** (Endstand 16.12.2026; lokal qualifizierte Referenzimages, NAS-Builds erhalten eigene Digests):

- Endkandidat (16.12.2026): Worker `worker-mcp:v0.0.6` = `sha256:e39c0aacfee181ae08a9ac87d10ebec7ae0c918d8620069e4e3a1b180d723547` (Revision `919caec…`, Label `3-to-2`; Config-Digest `f08c7960…`, Payload `2ae11011…`), CK `ck-mcp:v0.0.6` = `sha256:834087b477e3b236fdf054ff53fac28e16841b7eec9b8af078100f5644e71491` (Revision `d455e6d…`). Der bisherige Worker-Kandidat `ba361dbb…`/`ec4abac…` ist überholt. NAS-Builds erhalten eigene Digests; der Abgleich erfolgt gegen diese Zusammensetzung und die Commit-IDs.
- Rückweg-Ziele: Worker `07063f3` mit Image `sha256:5b4127650ffa2b3f4ea014e2ef0c01b93e2fc47cabae0b151a269a9c704af2d5`; CK tatsächlich laufend `sha256:b5701f1493a9fa528222fbb7d8c5ec7e837325c7fe514cbc6e5efb4f5853beba` (nicht `f03c96e5…`). Der Start erfolgt über die verwaltete Vorgängerdefinition; kein direkter Compose-Start mit `--no-build --pull never` an der zentralen Verwaltung vorbei.
- Keine Rotation der Token- und Entry-Paare: die Endpunktidentität des Workers bleibt unverändert. Die sieben Worker-Verwaltungswerkzeuge der CK-Seite existieren nur unter v0.0.6; auf v0.0.5 fehlen sie und es wird kein `NOT_CONFIGURED` für nicht vorhandene Werkzeuge erwartet. Normale Master-Clients sehen auf v0.0.5 nur `worker_execute`; der begrenzte `worker_status`-Precheck existiert erst unter v0.0.6 und liefert im ersten Deployment ohne Precheck-Token `NOT_CONFIGURED`. Bestehende OAuth-Grants bleiben über den CK-Rückbau erhalten; welche weiteren CK-Werkzeuge sichtbar sind, hängt vom tatsächlich laufenden CK-Stand ab (bei `cc9707d` z. B. zusätzliche Telegram-Tools).
- Die Override-Datei aus `WORKER_CONFIG_FILE` bleibt unverändert liegen: der v0.0.5-Stand liest sie nicht; beim Wiederaufstieg prüft `LoadStartup` jeden gespeicherten Schlüssel gegen die Konfiguration und bricht bei einem unbekannten Schlüssel laut ab.

**Vor jedem Rückbau** neue Aufträge schließen und laufende Aufträge abwarten; beim Worker keine `reserved`/`sent`/`held`-Versuche und keine `in_progress`/`unresolved`-Anfragen offen lassen. Der Ledger-Zustand ist über eine **separate lesende Prüfung** (Backup-Snapshot/Restore-Kopie oder read-only Volume-Zugang) zu prüfen; der Backup-Launcher prüft nur `attempts.state IN ('sent','reserved')`, **nicht** `held`/`unresolved`/`in_progress` — Backup-Erfolg ist kein Nachweis. Bei `held`/`unresolved` wird der Rollback nach dem Stoppen des Workers vor Rename/Start kontrolliert abgebrochen. Der Worker bleibt dann **gestoppt** (`pending=rollback`), erst `recover` startet v0.0.6 wieder; zuerst ist der externe Kostenabgleich zu klären. Ein frisches Backup beider Dienste ist vor dem Wechsel vorzubereiten; der Deploy legt bereits ein Kaltbackup an. Restore ist ausschließlich eine isolierte Rekonstruktion in ein neues privates Verzeichnis (`plan restore <Dienst> --target <Backup-ID>`); ein Produktivdatenwechsel ist eine eigene Entscheidung und kein automatischer Teil des Image-Rollbacks. Zwischenzeitliche Aufträge, Credits, Sperren, Audit-Ereignisse und OAuth-Grants/Widerrufe bleiben beim reinen Image-Rollback erhalten. Das Downgrade-Backup liegt als `/data/worker.sqlite3.schema3-<nano>.backup` (Schema 3, `0600`) im Worker-Volume; die zentrale Verwaltung gibt den Pfad derzeit nicht in Status/Audit/Ergebnis aus. Name, Größe, Schema und `integrity_check` nach dem Rollback über einen separaten lesenden Volume-Zugriff prüfen und protokollieren.

Danach die Schritte 9–11 des Update-Runbooks wiederholen, Ergebnis, Downgrade-Backup und Digests dokumentieren. Der vollständige Ablauf mit Rollback-Reihenfolge, Abbruchbedingungen, Restore-Probe und offenen Betreiberfreigaben steht im [AP-E-Bericht](docs/reviews/V0_0_6_AP_E_REPORT.md). Die lesenden Aufrufe der zentralen Verwaltung protokollieren im root-privaten Audit; es gab keine mutierende Aktion.

## Betriebsabnahme

| Prüfung | Soll |
| --- | --- |
| Health | Interner Binary-Subcommand ohne curl, alle 30 s, 5 s Timeout, 20 s Anlauf, 3 Fehler. Lokales /live prüft Prozess, /ready zusätzlich Schema, DB-Lesezugriff und offene Annahme. Docker prüft /ready. Keine Inferenz, keine Detailausgabe. Provider-Ausfall als eingeschränkt melden. Unhealthy alarmieren, Neustart nicht voraussetzen. |
| Shutdown | SIGTERM an PID 1, readiness aus, keine neuen Aufträge, bis 20 s abwickeln, dann Abbruch samt Kindprozessen, unklare Kosten sichern, DB schließen. Compose-Frist 30 s. Neustart ohne Doppelversand testen. |
| MCP | TLS, Versionsaushandlung, tools/list und autorisierter Testaufruf pro Client. Ohne Token 401, falscher Scope oder ungültiger Origin 403, kein Provideraufruf. |
| Provider | Lokaler Stub prüft Erfolg, Timeout, leere Quote und Fallback. Pro aktivem Provider zusätzlich genehmigter synthetischer Mini-Aufruf mit Modell- und Verbrauchsabgleich. Ausstehende Tests als offen markieren. |
| Ressourcen | Startversuch 1 CPU, 512 MiB RAM, ein Auftrag. Keine zugesicherte Kapazität. Auf DS423+ vorab Basislast, dann 15 min Leerlauf, 30 min Stub-Last mit 1 und 2 Anfragen, anschließend 24 h Beobachtung. Docker stats und DSM für Peak-RAM, CPU, I/O, freien Speicher, P95-Latenz und Neustarts je Profil erfassen. |

Vorläufige Grenze unter Last unter 80 % des RAM-Limits, keine OOMs, keine ungeplanten Neustarts, keine Störung anderer NAS-Dienste. Bei Engpässen Test beenden, Parallelität reduzieren oder Qoder sperren. Limits erst nach Review ändern. Messprotokoll mit SHA, Lastprofil, Start-/Endzeit und Vergleich zur Basislast hinterlegen.

## Ergänzende Freigabeprüfungen nach Review

- **Ab v0.0.1** — Compose stop_grace_period ausdrücklich 30s, pids_limit festlegen. PID 1 muss Signale weiterleiten und verwaiste Kinder einsammeln. Nach maximal 20 s Drain Adapter-Prozessgruppe abbrechen, binnen 5 s beenden und auf Nachfahren warten. Restzeit für Ledger und DB. Direktes SIGTERM und Compose-Stopp während eines Auftrags prüfen. Keine Zombies, verbliebenen DB-Sperren oder Wiederholung nach Neustart.
- **Migration** — Vorher und nachher integrity_check, versionierte Änderungen in einer Transaktion. Fehler nach erster Änderung injizieren. Rollback und Restore in neues Testvolume mit Schema, Buchungen und Zeilenzahlen prüfen. [Crash-Matrix](ARCHITECTURE.md) vor Freigabe durchlaufen. Prozessabbruch ersetzt keinen Nachweis der Speicherdauerhaftigkeit bei Stromverlust.
- **Qoder-Topologie** — Der Core wird zuerst ohne Qoder qualifiziert; das Standardprofil funktioniert allein. Das optionale Qoder-Profil läuft im isolierten Adaptercontainer: eigene Ressourcenbegrenzung, Kontrollkanal ausschließlich über Unix-Domain-Socket, eigenes Netz, kein veröffentlichter Port, keine Core-Mounts. Die Entscheidung dafür ist gefallen (Abschnitt „Stand v0.0.2“, Topologie); ein erneutes Abwägen eines Sidecars findet nicht statt. Die Containerform, der Kontrollkanal und die Isolation sind offline nachgewiesen (193 von 193 Prüfungen). Offen bleiben der erzwungene Egress gemäß [Sicherheitsprofil](SECURITY.md) auf das freigegebene Ziel und die externen Negativtests auf der NAS; bis zu diesen Nachweisen bleibt die Route deaktiviert. Offene Trennung: beide Container teilen UID und GID 10001.
- **Speicher** — 512 MiB als Startwert für Core allein. Qoder separat mit 512, 768 und 1024 MiB in isolierter Umgebung vergleichen, nur soweit sicher und erforderlich. Stub-Last und freigegebenen echten Minimallauf getrennt ausweisen. OOM nur isoliert mit Stub simulieren, kein Live-Wiederholungsversuch. Vor Produktion 24 h auf der DS423+ mit Nachbarlast vergleichen. Keine automatische Anhebung.
- **Netz** — DSM-, Engine-, Compose-Build und relevante Herstellerkorrekturen erfassen. IPv4 und IPv6 jeweils aus zweitem LAN-Gerät und gesperrtem Netz prüfen. Fehlende IPv6-Bindung dokumentieren. Unerlaubter Direktzugriff muss scheitern. SSE, lange Antworten, Abbruch und Wiederverbindung nach Neustart des isolierten Testproxys prüfen. Keine Störung bestehender Dienste. Bei ungeklärtem Schutz keine Freigabe.
