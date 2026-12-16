# Worker MCP v0.0.6 · Laufzeitqualifikation der freien Provider-Reihenfolge

**Stand:** 16.12.2026 · **Prüfgegenstand:** Worker MCP `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` (Tree `8f796eec8e74f2f640145f94478e438bac043dd5`) · **Rolle:** Laufzeitqualifikation über die bestehende MCP-Verwaltungs-API, keine Umsetzung an Pool/Config/Admin-API · **Ergebnis:** **GREEN 23/23 bestanden (Exit 0)**; **RED gegen `136a9c9` 14/23, 9 erwartete Rot-Checks** (Standardprioritäten und freie/Cloud-first-Reihenfolge). **Kein bezahlter Aufruf, keine echte Cloud-/Qoder-/NAS-Verbindung.**

**Verwendete Quellen:** [Final-Release-Review](V0_0_6_FINAL_RELEASE_REVIEW.md) (§3.2, §3.4, §3.5), [vorbereitete Provider-Reihenfolge](../../../worker-ck-deployment/v0.0.6/prepared/provider-order-runtime.md), [prepared/README](../../../worker-ck-deployment/v0.0.6/prepared/README.md), `cmd/worker-mcp/main.go`, `internal/{pool,config,admin,execute,mcpx,wiring,provider,ledger}`, `scripts/qual_mcp.py`, `scripts/mcp_smoke.py`; Evidenz unter `D:\worker-ck-deployment\v0.0.6\evidence\qualification\provider-order-runtime\` und Go-RED/GREEN unter `...\provider-order-pool\`.

---

## 1 · Kurzurteil

Die vollständige Laufzeitsteuerung der Provider-Reihenfolge ist am echten Worker-Prozess über die **bestehende** Verwaltungs-API (`worker_provider_update`, `worker_config_update`, `worker_status`, `worker_providers_list`, `worker_config_get`, `worker_execute`, `worker_precheck`, `worker_usage_get`, `worker_history`) belegt:

- **Einzelne Routen** (`local`, `openrouter`, `qoder`) lassen sich per `ENABLED=false/true` deaktivieren und reaktivieren; Cloud-Aktivierung ist `operator_release`-gated (`OPERATOR_RELEASE_REQUIRED` ohne Freigabe, Zustand unverändert).
- **Alle Routen deaktiviert**: Lesetools und Admin-Write funktionieren weiter; `worker_execute` endet mit `NO_ELIGIBLE_MODEL`, `provider_dispatch=not_sent`, `attempts=0`, ohne Dispatch, Order oder Reservierung; Replay erzeugt weder Doppelbuchung noch Resend.
- **Reaktivierung** aus vollständig deaktiviertem Zustand nacheinander für `local`, `openrouter` (mit Freigabe), `qoder` (mit Freigabe, Fake-Adapter).
- **Freie Reihenfolge/Cloud-first** wirken ohne Neustart: Standard `lokal 10 → OpenRouter 20 → Qoder 30`; `OpenRouter 10 → lokal 20 → Qoder 30`; `Qoder 10 → OpenRouter 20 → lokal 30`; Cloud-first `OpenRouter 10 → Qoder 20 → lokal 30`. `worker_status`-`order` und `worker_precheck` melden konsistent dieselbe Auswahl wie `worker_execute`.
- **Persistenz** über `WORKER_CONFIG_FILE` (`persisted:true`) überlebt zwei echte Prozessneustarts inklusive Reihenfolge, Overrides, Revision und `ENABLED`-Zuständen; ohne `WORKER_CONFIG_FILE` ist `persisted:false` und die Änderung ist nach Neustart verloren.
- **Keine Ersatzinferenz, keine Doppelbuchung**: Fehler nach Dispatch (HTTP 500), Timeout mit `possibly_sent` und Erfolgs-Replay senden nie an eine zweite Route und nie ein zweites Mal; Ledger-/History-/Usage-Bilanz und `worker-mcp verify` sind konsistent.
- **Qoder (W-P2-8):** Route ist konfigurier-/priorisier-/deaktivier-/reaktivierbar und ihre Priorität persistiert. Im echten Prozess überspringt der Pool Qoder jedoch nach dem Probe als `unavailable` (`PROVIDER_QUOTA_UNVERIFIED: no headless quota interface`); ein echter Qoder-Dispatch findet nicht statt. Die Qoder-Auswahl bei verfügbarem Mock ist durch die Go-Pool-/Execute-Tests belegt (Lead, `provider-order-pool/`), nicht durch diesen Laufzeitnachweis. Qoder bleibt im ersten Deployment aus.

**Keine Änderung** an `internal/pool/pool.go`, `internal/config/config.go`, `internal/admin/update.go`, Admin-API, Config-Schema oder Persistenz durch diese Qualifikation.

---

## 2 · Prüfgegenstand, Quellenbindung und Hashes

| Gegenstand | Wert |
|---|---|
| GREEN-Quelle | Commit `919caec2b692ee27fc117ac7a9fde2d4ec030fdf`, Tree `8f796eec8e74f2f640145f94478e438bac043dd5` (`git archive` in Temp, nicht Arbeitsbaum mit Doku-Diffs) |
| RED-Quelle | Commit `136a9c96e77d457f59ebbd0ba4a06511e5a304a5` (Laufzeitcode `ec4abac`; Stand vor der Pool-/Config-Änderung) |
| Toolchain | Go `go1.27.5 windows/amd64`; Python 3.13.15; Windows |
| GREEN-Binary | `qual-green`, SHA-256 `bbc16da4b9b403c2a02f5dd3d5e6ab76a93089237bae4b3971e506eaf9c34c65` (zwei Läufe bytegleich, Build `-buildvcs=false -trimpath -ldflags "-X main.version=qual-green"`) |
| RED-Binary | `qual-red`, SHA-256 `207a84c4a628cb6f981f0cbccf3639826ad9ed01afb87eeb337c0e26a1d264b1` |
| Harness | `scripts/provider_order_runtime_qual.py`, SHA-256 `e702afcdad95725e7b7564892d3eb230fa558031cc4f129cbaf110e7fcfb8e18` |
| GREEN-Lauf | 2026-12-16T03:11:21Z, 8,6 s, Exit 0, 23/23 |
| RED-Lauf | 2026-12-16T03:10:58Z, 9,75 s, Exit 1, 14/23 (9 erwartet rot) |

Temporäre Laufverzeichnisse, Ports, DB, Token-Datei und `WORKER_CONFIG_FILE` lagen unter `%TEMP%\woq-*` und wurden nach dem Lauf entfernt; Binaries sind nicht Teil der Evidenz, ihre Hashes stehen in `green-meta.json`/`red-meta.json`. Tokens und Qoder-Secret wurden pro Lauf zufällig erzeugt, nur als Hash gespeichert und nie geloggt.

---

## 3 · Harness und Testaufbau

`scripts/provider_order_runtime_qual.py` (neu, nur Standardbibliothek) startet den **echten Worker** (`worker-mcp serve`) als Subprozess und spricht ausschließlich MCP über `/mcp`:

- **Loopback-Stubs:** Eingebetteter Go-Helfer (nur Stdlib, im Temp gebaut, nicht in Git) stellt bereit: lokaler OpenAI-kompatibler Stub (`GET /v1/models`, `POST /v1/chat/completions`), OpenRouter-Stub (`GET /api/v1/key`, `POST /api/v1/chat/completions`, `OR_BASE_URL=http://127.0.0.1:<port>/api/v1` + `OR_ALLOW_INSECURE=true`), Fake-Qoder-Adapter auf Unix-Domain-Socket (`GET /v1/hello`, `POST /v1/infer`; AF_UNIX funktioniert unter Windows mit Go) sowie einen Loopback-Kontrollendpunkt für Dispatch-Zähler und injizierbare Fehler (`ok`, `error500`, `delay`). Kein Stub kontaktiert das Internet.
- **Worker-Konfiguration:** `WORKER_ROUTES=local,openrouter,qoder`, `WORKER_CONFIG_FILE=<temp>/overrides.json`, `WORKER_DB_PATH=<temp>/worker.sqlite3`, freie Loopback-Ports, `WORKER_TOKEN_FILE` mit einem Token des Clients `runtime-qual` für `worker:execute,worker:read,worker:admin:read,worker:admin:write` (Worker-Scopes; der Worker kennt kein `WORKER_MCP_ALLOW_ADMIN_WRITE`/keine Owner-Allowlist – das ist die CK-Schicht). Keine Secrets in Argumenten, Logs oder Antworten.
- **Routen-Identitäten:** local `local-qual-model` (Context 16384, `STOP_SEMANTICS=distinct`, maximal 4096 Output), OpenRouter `deepseek/deepseek-v4-flash`/`azure` (Preise 0,21/0,56 USD je 1M, max. 2000 Output), Qoder `Qwen3.8-Flash`/`qfmodel`/Effort `medium` (max. 4096 Output, Credit-Bound 0,02). **Keine expliziten `PRIORITY`-Werte in der Basis-Env**, damit die Standardprioritäten 10/20/30 real geprüft werden; Reihenfolgen werden ausschließlich über `worker_provider_update` gesetzt.
- **Neustart:** zwei echte Prozessneustarts mit derselben `WORKER_CONFIG_FILE` und DB; Stopp per `CTRL_BREAK_EVENT` (`ctrl_break`, sauberer Shutdown mit `shutdown started`/`shutdown complete`), neue PID, neue Ports. `worker-mcp started` erscheint im Worker-Log einmal vor und je einmal nach den zwei Neustarts (insgesamt 3; F1 = 1, G1a = 2, G2a = 3).
- **Negativkontrolle:** zweiter, kurzlebiger Worker **ohne** `WORKER_CONFIG_FILE` (eigene DB/Ports) für `persisted:false` und Verlust nach Neustart.
- **Messung:** Dispatch-Zähler der Stubs (`chat`/`infer`) vor/nach jedem Execute, `worker_usage_get`, `worker_history`, `worker_status`/`worker_precheck` mit identischen `order`-Parametern, abschließend `worker-mcp verify <db>` nach sauberem Stopp.
- **Nicht Teil des Harness:** CK-Gateway-Schicht (OAuth, `WORKER_MCP_ALLOW_ADMIN_WRITE`, Owner-Allowlist, `mcp:admin:*`-Scopes; admin-activation/AP D), reale Cloud-/Qoder-Endpunkte, Docker-Image, NAS, E2E 150/150.

---

## 4 · RED/GREEN-Matrix

RED = `--build-from-ref 136a9c9`; GREEN = `--build-from-ref 919caec`. **9 Rot-Checks im RED sind ausschließlich Standardprioritäten und freie/Cloud-first-Reihenfolge**; alle Admin-, Deaktivierungs-, Persistenz-, No-Eligible- und No-Fallback-Grundmechanismen bestehen bereits im RED.

| Check-ID | Anf. | RED | GREEN | Kernbeobachtung (GREEN) |
|---|---|---|---|---|
| `A1_standard_default_priorities` | 4 | **FAIL** | PASS | Default ohne PRIORITY: lokal 10, OpenRouter 20, Qoder 30 (RED: alle 100); Status/Providers/Config einig, Revision 0, Overrides leer |
| `A2_qoder_route_and_probe_state` | 4 | PASS | PASS | Qoder vorhanden, `cloud:true`, `available:false`, Detail `PROVIDER_QUOTA_UNVERIFIED: no headless quota interface` (W-P2-8) |
| `B1_single_route_disable_reactivate_local` | 1 | PASS | PASS | local aus (Rev 1): Execute → OpenRouter, Delta `{0,1,0}`; local an (Rev 2): Execute → lokal, Delta `{1,0,0}` |
| `B2_cloud_route_disable_and_release_gate_openrouter` | 1 | PASS | PASS | OpenRouter aus (Rev 3) → lokal; Reaktivierung ohne Release → `OPERATOR_RELEASE_REQUIRED` (`route openrouter: cloud route enabled`), Status/Revision unverändert; mit Release (Rev 4) wieder `eligible:true, available:true`, lokal gewinnt (10 < 20) |
| `B3_qoder_route_disable_reactivate_mock_adapter` | 1 | PASS | PASS | Qoder aus (Rev 5) → lokal; ohne Release abgelehnt; mit Release (Rev 6) gegen Fake-Adapter wieder im Pool, `available:false` (W-P2-8), kein Qoder-Dispatch |
| `C1_all_routes_disabled_no_eligible_no_dispatch` | 2 | PASS | PASS | Rev 7 alle aus; Lesetools ok; `config_update` set/clear (Rev 8/9) ok; 3× `NO_ELIGIBLE_MODEL`, `not_sent`, `attempts=0`, Stub-Delta 0, Orders 6→6, Rejections 0→3, History leer, Status/Precheck ohne Auswahl |
| `D1_reactivate_from_all_disabled` | 3 | PASS | PASS | Rev 10 local → Execute lokal; Rev 11 OpenRouter (Release) → lokal; Rev 12 Qoder (Release) → lokal; alle drei wieder aktiv |
| `E1_order_local_openrouter_qoder` | 4,7 | PASS | PASS | 10/20/30; Cloud- und Non-Cloud-Auftrag: Status `selected=[local]` = Precheck = Execute lokal |
| `E2_order_openrouter_local_qoder` | 4,7 | **FAIL** | PASS | 20/10/30; Cloud: Status/Precheck `[openrouter]` = Execute OpenRouter, lokale Route `eligible:true, available:true, selected:false`; Non-Cloud: lokal (`cloud_not_allowed`) |
| `E3_order_qoder_openrouter_local` | 4,7 | **FAIL** | PASS | 30/20/10; Qoder `available:false, reasons=[unavailable]`; Erwartung „Qoder falls verfügbar, sonst OpenRouter“ → OpenRouter (Priorität 20 < lokal 30), Status/Precheck = Execute; Non-Cloud: lokal |
| `E4_cloud_first_openrouter_10_local_30` | 4,7 | **FAIL** | PASS | 30/10/20; Cloud: OpenRouter gewinnt trotz verfügbarer lokaler Route (30), Status/Precheck = Execute; Non-Cloud: lokal |
| `E5_cloud_gates_unchanged` | 4,8 | PASS | PASS | `cloud_allowed=false` → `cloud_not_allowed`, lokal; ohne `data_class` → `data_class_not_explicit`, lokal; `data_class=business` → `DATA_CLASS_BLOCKED`, `not_sent`, `attempts=0`, keine Auswahl, keine Order/Rejection +1 |
| `F1_no_restart_during_runtime_changes` | 5 | PASS | PASS | PID 14080 unverändert, genau 1 `worker-mcp started`, Revision 17, Health `/ready` 200, 0 Neustarts |
| `G1a_persist_overrides_across_restart` | 6 | PASS | PASS | Rev 18 (`openrouter 10 / local 30 / qoder 20`), `persisted:true`; Neustart 14080 → 25808: Revision 18, Overrides identisch, `updated_by=runtime-qual`, Prioritäten 10/30/20 |
| `G1b_cloud_first_effective_after_restart` | 6 | **FAIL** | PASS | nach Neustart: Cloud-Auftrag → OpenRouter (`delta {0,1,0}`), Non-Cloud → lokal; Status/Precheck = Execute |
| `G2a_persist_enabled_state_across_restart` | 6 | PASS | PASS | local+qoder aus (Rev 19); vor/nach Neustart (25808 → 17952): nur OpenRouter im Pool, `enabled:false` persistent; Cloud → OpenRouter; Non-Cloud → `NO_ELIGIBLE_MODEL`; Revision 19 |
| `G2b_order_after_restart_reactivation` | 6 | **FAIL** | PASS | nach Neustart local an (Rev 20): Cloud → OpenRouter (10 < 30); Qoder an (Rev 21); Prioritäten 10/30/20 unverändert |
| `H1_no_fallback_after_cloud_dispatch_failure` | 8 | **FAIL** | PASS | Cloud-first, OpenRouter 500: `PROVIDER_UNAVAILABLE`, `sent`, `attempts=1`, Delta `{0,1,0}` (kein lokaler Call); Replay `UNRESOLVED_BILLING`, `duplicate:true`, `unknown`, Delta 0; History `unresolved`, Attempt `held` |
| `H2_no_fallback_after_local_dispatch_failure` | 8 | PASS | PASS | Lokal-first, lokaler 500 bei `cloud_allowed`: `PROVIDER_UNAVAILABLE`, `sent`, Delta `{1,0,0}` (kein OpenRouter-Call); Replay gespeichertes Fehlerergebnis, `duplicate:true`, Delta 0; History `failed`, `booked` |
| `H3_no_fallback_after_unclear_dispatch_timeout` | 8 | PASS | PASS | Lokal-first, Timeout 500 ms: `PROVIDER_TIMEOUT`, `possibly_sent`, `attempts=1`, Delta `{1,0,0}` (kein Fallback); Replay gespeichertes Fehlerergebnis, `duplicate:true`, Delta 0; Buchung `booked`, `reported_nano=0` |
| `H4_no_double_booking_on_success_replay` | 8 | **FAIL** | PASS | Cloud-first OpenRouter ok; Replay `duplicate:true`, Delta 0, Orders/Completed unverändert, Duplicates +1, History 1 Order/1 Attempt `booked` |
| `I1_final_ledger_integrity_no_double_booking` | 2,8 | PASS | PASS | `worker-mcp verify`: `integrity=ok`, Schema 3, WAL, 28 Requests, 28 Attempts (27 booked, 1 held), 20 Reservierungen (18 booked, 2 held = 2 je OpenRouter-Attempt), keine Blocks |
| `G3_persistence_requires_config_file` | 6 | **FAIL** | PASS | ohne `WORKER_CONFIG_FILE`: Default lokal; Laufzeit-Order (OpenRouter 10/lokal 30) `persisted:false`, Rev 1, wirkt (→ OpenRouter); nach Neustart Rev 0/Overrides leer, Default lokal |

**RED-Rot-Checks (9):** `A1`, `E2`, `E3`, `E4`, `G1b`, `G2b`, `H1`, `H4`, `G3`. Ursache durchgehend: feste lokale Vorrangstufe (Default-Prioritäten 100; lokale Stufe gewinnt vor Cloud; `COST_RANK`/`PRIORITY` wirken nur innerhalb der Stufe). `H1`/`H4`/`G3` sind Cloud-first- bzw. Reihenfolge-Szenarien und scheitern im RED genau daran, dass OpenRouter nicht zuerst gewählt wird; `H2`/`H3` belegen No-Fallback/No-Resend unabhängig davon bereits im RED. Die Go-Gegenprobe des Leads (`provider-order-pool/red-go-test.out`) zeigt dieselben Klassen (`TestRoutesModeStandardPriorities`, `TestFreeProviderOrdering`, `TestSuitabilitySelectionAgreementAcrossFreeOrders`, `TestStaleProbeDoesNotOverridePriority`, `TestScenario*`).

---

## 5 · Nachweise je Prüfpunkt

### 5.1 Einzelne Routen deaktivieren/reaktivieren (Anforderung 1)
- `local`: `ENABLED=false` (Rev 1) → Route verschwindet aus Status/Providers, `config_get.enabled=false`; Cloud-Auftrag geht an OpenRouter; `ENABLED=true` (Rev 2) → wieder im Pool, Cloud-Auftrag an lokal. Keine Neustart-Zähleränderung.
- `openrouter`: `ENABLED=false` (Rev 3) → Route weg, lokal gewinnt; `ENABLED=true` ohne `operator_release` → Tool-Fehler `OPERATOR_RELEASE_REQUIRED` mit `gated=["route openrouter: cloud route enabled"]`, Status/Revision unverändert; mit Freigabe (Rev 4) wieder `eligible/available=true`.
- `qoder`: `ENABLED=false` (Rev 5) → Route weg; `ENABLED=true` ohne Freigabe abgelehnt; mit Freigabe (Rev 6) gegen den Fake-Adapter erfolgreich (Handshake), Route wieder in Status/Providers/Config, `priority=30`; `available:false` wegen W-P2-8.
- Jede erfolgreiche Änderung: `persisted:true`, `config_revision` +1, `applied` enthält die gepatchten Schlüssel.

### 5.2 Alle Routen deaktiviert (Anforderung 2)
- Patch `ENABLED=false` für `local,openrouter,qoder` (Rev 7, `persisted:true`) → Status-Routen `[]`, Provider `[]`, `config_get` listet alle drei mit `enabled:false, pool:true`.
- `worker_status` (mit/ohne `order`), `worker_providers_list`, `worker_config_get`, `worker_usage_get`, `worker_history` antworten fehlerfrei; `worker_config_update` (Default-Output 4096 setzen, Rev 8; Override entfernen, Rev 9) funktioniert; `worker_provider_update` wird in D1 unmittelbar danach erfolgreich genutzt.
- Drei `worker_execute`-Aufrufe (Cloud, Non-Cloud, Replay derselben ID): jeweils `status=error`, `error.code=NO_ELIGIBLE_MODEL`, `provider_dispatch=not_sent`, `attempts=0`, `duplicate=false`; Stub-Deltas `{0,0,0}`; `usage.orders` 6→6; `Rejections.NO_ELIGIBLE_MODEL` 0→3; `history` je Request-ID leer; keine neue Order/Reservierung.
- `worker_status`-/`worker_precheck`-`order` liefern keine Auswahl (`selected=[]`).

### 5.3 Reaktivierung aus vollständig deaktiviertem Zustand (Anforderung 3)
- Rev 10: nur `local` → Cloud-Auftrag lokal (`delta {1,0,0}`).
- Rev 11: `openrouter` zusätzlich (Release) → beide im Pool, `available:true`; Cloud-Auftrag lokal (10 < 20).
- Rev 12: `qoder` zusätzlich (Release) → drei Routen, Qoder `available:false` (W-P2-8); Cloud-Auftrag lokal.
- Kein Neustart, `worker-mcp started` bleibt 1.

### 5.4 Freie Reihenfolge und Cloud-first (Anforderung 4)
- **Default 10/20/30** (ohne explizite PRIORITY): Status/Providers/Config identisch; `local` gewinnt Cloud- und Non-Cloud-Aufträge.
- **OpenRouter → lokal → Qoder** (20/10/30): Cloud-Auftrag → OpenRouter; lokale Route bleibt `eligible:true, available:true, selected:false`; Non-Cloud → lokal mit `cloud_not_allowed` für Cloud-Routen.
- **Qoder → OpenRouter → lokal** (30/20/10): Qoder konfiguriert und priorisiert (Status/Config/Providers `priority=10`), aber `available:false` (`reasons=["unavailable"]`); Auswahl fällt auf OpenRouter (20 < 30), ausgeführt von OpenRouter; Non-Cloud → lokal.
- **Cloud-first** (30/10/20): Cloud-Auftrag → OpenRouter, Status/Precheck `selected=[openrouter]`, `execute.provider=openrouter`, Stub-Delta `{0,1,0}`; lokale Route bleibt verfügbar und eligible, wird aber nicht gewählt; Non-Cloud → lokal.
- Alle Prioritäts-Patches antworten `persisted:true`, Revision +1, `applied` = drei PRIORITY-Schlüssel; `status`/`providers`/`config`/`overrides` stimmen überein.

### 5.5 Ohne Neustart (Anforderung 5)
- Vor den Neustarts: PID `14080` = Start-PID; genau ein `worker-mcp started`-Logeintrag; `config_revision=17`; Health `/ready` 200; 17 erfolgreiche Runtime-Apply-Schritte ohne Prozesswechsel.

### 5.6 Persistenz über Neustarts (Anforderung 6)
- **G1:** Cloud-first (10/30/20) als Overrides gespeichert (Rev 18). Neustart 1 (`14080 → 25808`, `ctrl_break`): Revision 18, `config_file`, Overrides, `updated_by=runtime-qual`, Prioritäten 10/30/20 und alle drei Routen (Qoder nach erneutem Handshake, `available:false`) identisch; Cloud-Auftrag → OpenRouter, Non-Cloud → lokal. Logeinträge 2.
- **G2:** `local`+`qoder` deaktiviert (Rev 19). Vor Neustart nur OpenRouter im Pool; Cloud → OpenRouter, Non-Cloud → `NO_ELIGIBLE_MODEL`. Neustart 2 (`25808 → 17952`): Revision 19, nur OpenRouter (`enabled:true`), `local`/`qoder` `enabled:false`, Overrides inkl. `ENABLED=false` und Prioritäten 10/30/20 identisch; Cloud → OpenRouter, Non-Cloud → `NO_ELIGIBLE_MODEL`. Danach `local` an (Rev 20) → Cloud weiter OpenRouter (10 < 30); `qoder` an (Rev 21) → drei Routen, Prioritäten unverändert. Logeinträge 3.
- **G3 (Negativkontrolle):** zweiter Worker ohne `WORKER_CONFIG_FILE`: `config_file` leer, Rev 0; Default lokal; Order-Patch (OpenRouter 10/lokal 30) `persisted:false`, Rev 1, wirkt (→ OpenRouter); nach Neustart Rev 0, Overrides leer, Reihenfolge verloren (→ lokal).

### 5.7 Konsistenz Status/Precheck vs. Auswahl (Anforderung 7)
- In E1–E5, G1b, G2b, H1–H4 wurde vor jedem Execute `worker_status` **mit `order`** und `worker_precheck` mit denselben Parametern aufgerufen: `order.routes[].selected` war stets identisch mit dem tatsächlichen `execute.provider` (bzw. bei `DATA_CLASS_BLOCKED`/`NO_ELIGIBLE_MODEL` ohne Auswahl konsistent `selected=[]`).
- **Bedienhinweis (kein Reihenfolge-Defekt):** Das `worker_status`-Order-Schema bewirbt kein `data_class`; der Handler akzeptiert das Feld jedoch. Für Cloud-Suitability über den Admin-Status muss `data_class` im `order` mitgegeben werden (sonst `data_class_not_explicit`); `worker_precheck` bewirbt `data_class` regulär. Beide Wege wurden identisch gespeist.
- **Beobachtung:** `worker_usage_get` liefert die `UsageStats`-Felder ohne JSON-Tags in Go-Schreibweise (`Orders`, `Completed`, `Failed`, `Unresolved`, `InProgress`, `Duplicates`, `Rejections`), nicht snake_case. Der Harness normalisiert; kein Laufzeitfehler, aber für API-Konsumenten dokumentiert.

### 5.8 Keine Ersatzinferenz / keine Doppelbuchung (Anforderung 8)
- **H1 Cloud-first, OpenRouter 500 nach Dispatch:** `error=PROVIDER_UNAVAILABLE`, `provider_dispatch=sent`, `attempts=1`; Stub-Delta `{local:0, openrouter:1, qoder:0}` – kein Fallback auf die verfügbare lokale Route. Replay derselben `request_id`: `UNRESOLVED_BILLING`, `duplicate:true`, `provider_dispatch=unknown`, Delta 0, Orders unverändert, Duplicates +1; History: 1 Order `unresolved`, 1 Attempt `openrouter/held`.
- **H2 Lokal-first, lokaler 500 bei `cloud_allowed`:** `PROVIDER_UNAVAILABLE`, `sent`, Delta `{1,0,0}` – kein Ersatz durch die freigegebene, verfügbare Cloud-Route. Replay liefert das gespeicherte Fehlerergebnis (`duplicate:true`, `provider=local`, `PROVIDER_UNAVAILABLE`), Delta 0; History: 1 Order `failed`, 1 Attempt `local/booked`.
- **H3 Lokal-first, Timeout 500 ms:** `PROVIDER_TIMEOUT`, `possibly_sent`, `attempts=1`, Delta `{1,0,0}` – kein Fallback auf OpenRouter. Das lokale Adapter meldet verifizierte 0 USD, daher wird der fehlgeschlagene Versuch als `booked` mit `reported_nano=0` gebucht; Replay liefert das gespeicherte Fehlerergebnis (`duplicate:true`, `possibly_sent`, `attempts=1`), Delta 0, keine neue Order. (Der `held`/`unresolved`-Pfad bei unbekanntem Kostenzustand ist durch H1 belegt.)
- **H4 Erfolgs-Replay:** Cloud-first OpenRouter ok; Replay `duplicate:true`, `provider=openrouter`, Delta 0, `orders`/`completed` unverändert, `duplicates` +1; History: 1 Order `completed`, 1 Attempt `booked`.
- **I1 Ledger-Abschluss:** `worker-mcp verify` Exit 0: `schema_version=3`, `journal_mode=wal`, `integrity=ok`, `requests=28`, `attempts_booked=27`, `attempts_held=1` (H1), `reservations_booked=18`, `reservations_held=2`, keine `block=`-Zeilen. `usage`: 28 Orders (25 completed, 2 failed, 1 unresolved), 4 Duplicates, Rejections `NO_ELIGIBLE_MODEL` 5 + `DATA_CLASS_BLOCKED` 1. Jede Order hat exakt 1 Attempt; jede OpenRouter-Attempt hat 2 Reservierungszeilen (Monat + Request), lokale Attempts haben verifiziert 0 USD und keine Reservierung. `history`-Orders = beobachtete Dispatches (28; die 3 G3-Orders laufen in separater DB und sind nicht enthalten).

---

## 6 · Qoder-Grenze W-P2-8 (explizit getrennt)

- **(a) Über die Admin-API belegt:** Die Qoder-Route ist konfiguriert, in `worker_status`/`worker_providers_list`/`worker_config_get` sichtbar (`cloud:true`, `model:Qwen3.8-Flash`, Standardpriorität 30), per `worker_provider_update` deaktivierbar (Rev 5) und mit `operator_release` reaktivierbar (Rev 6/12/21; Handshake gegen Fake-Adapter am Unix-Socket gelingt), priorisierbar (`PRIORITY=10` in E3) und ihre Priorität/`ENABLED`-Zustände persistieren über Neustart (G1a/G2a). Ohne Freigabe wird die Cloud-Aktivierung mit `OPERATOR_RELEASE_REQUIRED` abgelehnt.
- **(b) Im echten Prozess nicht auswählbar:** Der echte `qoderclient.Quota` liefert stets `PROVIDER_QUOTA_UNVERIFIED: no headless quota interface`; der Pool-Probe markiert die Route als `unavailable` (Refresh 30 s < StaleAfter 60 s), `Suitability`/`SelectOrder` überspringen sie mit `reasons=["unavailable"]`. Deshalb wählt „Qoder 10 → OpenRouter 20 → lokal 30“ den OpenRouter (Status/Precheck/Execute konsistent) und **nicht** Qoder; ein Qoder-Dispatch findet nicht statt. Die Qoder-Auswahl bei verfügbarem Adapter ist nur durch die Go-Pool-/Execute-Tests mit Mock-Probe belegt (Lead: `TestFreeProviderOrdering/qoder_openrouter_local`, `TestScenarioQoderOpenRouterLocalOrder` in `provider-order-pool/green-go-test.out`), nicht durch diesen echten Prozess.
- **(c) Betrieb:** Qoder bleibt im ersten Deployment deaktiviert; die Probe-Semantik wurde in diesem Auftrag nicht geändert. W-P2-8 ist vor einer Qoder-Aktivierung (v0.0.7) zu beheben und separat zu qualifizieren.

---

## 7 · Grenzen und offene Punkte

- **Loopback-Stubs statt realer Provider:** Keine Aussage über reale OpenRouter-/Qoder-Laufzeit, ZDR, Preise, Quota oder Netzwerkpfade; `OR_BASE_URL=http://127.0.0.1` mit `OR_ALLOW_INSECURE=true` ist nur der zulässige Loopback-Weg. Keine bezahlten Aufrufe, kein NAS, kein Deployment.
- **Admin-Schreibpfad:** Direkt am Worker-MCP mit Worker-Scopes `worker:admin:read`/`worker:admin:write` belegt. Die CK-seitige Freischaltung (`WORKER_MCP_ALLOW_ADMIN_WRITE`, Owner-Allowlist, OAuth-Admin-Grants, Tool-Sichtbarkeit) ist nicht Teil des Worker-Prozesses und wird von AP D/`admin-activation` belegt; im ersten Deployment bleiben Admin/Cloud ohnehin aus (B10/B9).
- **Qoder:** siehe §6; kein echter Qoder-Dispatch. `Qoder → OpenRouter → lokal` ist real nur als „OpenRouter gewinnt, Qoder unavailable“ belegt.
- **Kein Docker-/NAS-Lauf:** Der Harness baut und startet das Host-Binary aus `git archive` (`919caec`) mit `-trimpath`; das neue Image (`worker-mcp:v0.0.6`, `sha256:e39c0aac…`) und E2E 150/150 wurden nicht in diesem Lauf wiederholt (separate Nachweise/Lead).
- **Proxy-/TLS-Pfade, echte Secrets, OAuth:** nicht berührt; der Admin-Token ist ein synthetischer Worker-Token, das Qoder-Secret ein Zufallswert gegen den Fake-Adapter.
- **Beobachtungen ohne Release-Blocker:** `worker_usage_get` in Go-Feldnamen (PascalCase); `worker_status`-Order-Schema ohne `data_class` (Handler akzeptiert es; `worker_precheck` bewirbt es); beides in §5.7 dokumentiert.
- **Restgrenzen aus F1-Review unverändert:** reale Cloud-/Qoder-Qualifikation, reale ChatGPT-/Codex-Abnahme, Admin-Aktivierung (B10), Qoder-Probe (W-P2-8), Provider-Konfigurationsweg über die zentrale NAS-Verwaltung (B9) und das erste cloud-deaktivierte Deployment bleiben offen bzw. separaten Schritten vorbehalten.

---

## 8 · Reproduktion

Voraussetzungen: Windows, Go 1.27.5, Python 3.13, Git-Checkout mit den Commits `136a9c9` und `919caec`; keine Netzverbindung nötig (Go-Modulcache warm). Aus `D:\worker-mcp`:

```powershell
# RED (Stand vor der Pool-/Config-Aenderung, Runtime-Code ec4abac)
python scripts/provider_order_runtime_qual.py --build-from-ref 136a9c9 --label red `
  --evidence-dir D:\worker-ck-deployment\v0.0.6\evidence\qualification\provider-order-runtime
# erwartet: Exit 1; 23 Checks, 14 PASS, 9 FAIL (A1, E2, E3, E4, G1b, G2b, H1, H4, G3)

# GREEN (committete Implementierung)
python scripts/provider_order_runtime_qual.py --build-from-ref 919caec --label green `
  --evidence-dir D:\worker-ck-deployment\v0.0.6\evidence\qualification\provider-order-runtime
# erwartet: Exit 0; 23/23 PASS (zwei Laeufe bytegleiches Binary, s. Meta)
```

Optionen: `--worker-binary <pfad>` nutzt ein vorgebautes Binary; ohne `--build-from-ref` wird der aktuelle Arbeitsbaum gebaut (inkl. Diff-Hash im `source`-Block); `--keep-temp` behält das Laufverzeichnis. Exit-Code 0 nur bei allen bestandenen Checks; 1 bei Check-Fehlern; 2 bei Harness-/Setup-Fehler. Stdout ist genau ein JSON-Dokument (`result.json`); Logs/Transcript/Meta liegen daneben.

**Evidenz (`D:\worker-ck-deployment\v0.0.6\evidence\qualification\provider-order-runtime\`, UTF-8):**

| Datei | SHA-256 |
|---|---|
| `green-result.json` | `d9519bcd99493af7933805d134956ea866414ab1d088aa3710144ccfbea5086d` |
| `green-meta.json` | `4d276588884db3f5adfe101b70a033c8a79eca6a11612205a1da2a52dee41354` |
| `green-harness.log` | `5fd7e978e70a095623aef9bb3edb9326eeff173d98605bc0676b4b186f533b0f` |
| `green-transcript.jsonl` | `5033a320240e560175e0f660ae04f4287d7d73bd4fa6dd1fb3f6a30e4644f9c9` |
| `green-worker.log` | `0cc70cd7e0c3f63905badcf1d3f93bb0cef811dc12c1748a940abf44259fff38` |
| `green-worker-build.log` | `9b7e76d56ccd4431235e2c9e1f2ecc42b74aa313b39651cb5ea461bbbc73393a` |
| `green-stub.log` | `db39e191f0e774c9551c3ccb6603a9f5dcea00aa4dd242c3bbffb112badc75e5` |
| `green-stub-build.log` | `a23620fd4f8c385c9aa19eaf3911298f50fc618f30fae5b289c66ef10cc82975` |
| `red-result.json` | `b4d4db98623863272e842456c6138b3a7a1cfa9002faccfa648e00ecc1d6301d` |
| `red-meta.json` | `9e72b146d832e4c7167d6bf27fe1269197759857214713e8dde8b975a681fd40` |
| `red-harness.log` | `02056ac14e1044b8ddafb8fb5027ac0d93920bec22fabf82849fce9b03f0ad45` |
| `red-transcript.jsonl` | `a3d3aab83562a957b5d01986c5ee42636616b0b38ddb746494d1564f9dee92af` |
| `red-worker.log` | `374eb7bbbf3ce63596ccad4286e0aa7109042970fc1a0c1b194e00a0b18c434d` |
| `red-worker-build.log` | `ea9ccd21912aaaa45f2f8c9538fd9615e2f3e7838822b33d1c7625e860c61928` |
| `red-stub.log` | `d75946f1d7752a126d90d17103d01c1e2870b13c1ed1fb3a389c3ead93c5d455` |
| `red-stub-build.log` | `32563be8b76619b892d17bc43bc414d8acbcee349a43e610ea947139632c88b6` |

**Geänderte/neue Dateien dieser Qualifikation:** `scripts/provider_order_runtime_qual.py` (neu), `docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md` (neu), Evidenzdateien oben (außerhalb Git). Keine Änderung an bestehenden Skripten, `internal/**`, `cmd/**`, Admin-API, Config-Schema, Persistenz oder Deployment-Unterlagen; kein Commit/Push durch `runtime-qual` (Lead committet).

**Freigabewirkung:** Für `919caec` ist die Laufzeitsteuerung der Provider-Reihenfolge über die bestehende MCP-Verwaltungs-API **qualifiziert** (GREEN 23/23). Unberührt bleiben: erster cloud-deaktivierter Deployment-Schritt mit Single-Provider-lokal/Admin aus, B9/B10-Freigaben, reale Cloud-/Qoder-Live-Qualifikation, W-P2-8 vor Qoder-Aktivierung sowie die Betreiberentscheidungen aus dem F1-Review.
