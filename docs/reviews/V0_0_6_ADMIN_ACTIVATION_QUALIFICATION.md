# Worker MCP v0.0.6 · Administrative Freischaltung (B10) — Qualifikation und harte Grenzen

**Stand:** 16.12.2026 (Nachqualifikation, lesend) · **Prüfgegenstand:** Worker MCP `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` (Image `worker-mcp:v0.0.6` = `sha256:e39c0aacfee181ae08a9ac87d10ebec7ae0c918d8620069e4e3a1b180d723547`; Admin-/OAuth-/Token-Code gegenüber `ec4abac` unverändert), CK MCP `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e`, `D:\worker-ck-deployment\v0.0.6\prepared\admin-activation\*`, `V0_0_6_FINAL_RELEASE_REVIEW.md` (insb. §2.1 P0-4(1)/F8, §3.5, §6.2 Schritt 9, §7.1 B10, §7.2 Nr. 9). **Rolle:** unabhängige lesende Qualifikation; keine Umsetzung, keine Freigabe.

**Status: nicht angewendet, nicht freigegeben; Admin-Write bleibt deaktiviert. B10 ist NO-GO.** Es wurden keine Admin-/Precheck-Tokens erzeugt oder gemountet, keine Allowlist gesetzt, kein Admin-Grant ausgestellt, kein `WORKER_MCP_ALLOW_ADMIN_WRITE=true` gesetzt, keine produktive Freischaltung, keine NAS-Schreiboperation, keine Secrets gelesen/ausgegeben, keine kostenpflichtigen Aufrufe, kein Push/Deployment. Der erste cloud-deaktivierte Deployment-Schritt bleibt unberührt, solange Admin/Precheck aus bleiben (`worker_status` sichtbar, aber `NOT_CONFIGURED`).

---

## 1 · Gesamturteil

| Frage | Ergebnis | Kurzbegründung |
|---|---|---|
| 1. Zentraler NAS-Konfigurationsweg | **blockiert** | `nas configure`/Overlay erlaubt für CK nur numerische Env-Werte aus fester `LIMITS`-Liste; String-Env und neue Secret-Mounts sind nicht setzbar. `rezept`/`switch` übernehmen die effektive Env/Mounts des Vorgängers und erzwingen identische Mount-Identität. Manueller Compose-Weg macht CK unmanaged, blockiert zentrale Gruppen-Backups/Lifecycle und hat keine Re-Adoption. |
| 2. Getrennte Admin-Service-Tokens | **Namen/Scopes korrekt; Betriebsweg offen** | Env-/Token-/Scope-Namen stimmen mit dem Code überein; Read/Write/Precheck/Exec sind sauber getrennt. Korrektur: Es sind CK-Dienst-Tokens (nicht pro Prinzipal); Worker liest die Token-Datei nur beim Start; CK liest Datei pro Aufruf, Env nur beim Start; `WORKER_MCP_ALLOW_ADMIN_WRITE` ist CK-seitig. |
| 3. Explizit privilegierter OAuth-Grant | **technisch serverfähig, real nicht qualifiziert** | Server akzeptiert Admin-Scopes nur mit `mcp:read`, bewirbt sie nicht und zeigt sie auf der Consent-Seite; lokal mit synthetischen CIMD-Clients belegt. Der Betreiber kann Scopes nicht nachträglich injizieren; Consent hat keine Scope-Auswahl; nur ChatGPT-CIMD ist zugelassen. Ob der persönliche ChatGPT-Connector Admin-Scopes anfragt, annimmt und behält, ist offen. |
| 4. ChatGPT vs. Codex / F8 | **nur bedingt unterscheidbar; real nicht belegt** | `sub` ist der eine konfigurierte OAuth-Benutzer; unterscheidbar sind Grants nur über `client_id` (Owner-Digest) und je Grant ausgestellte Scopes. Bei gleichem `(sub, client_id)` sind Allowlist und Audit grant-blind; Codex darf niemals Admin-Scopes erhalten. Reale Client-IDs/Scopes sind aus einer read-only OAuth-DB-Kopie zu belegen. |
| 5. Sicherer Rückweg | **im Ansatz korrekt, Lücken geschlossen** | Widerruf (`/oauth/revoke` je Familie, `oauth_admin.py revoke-all` für alle Grants) und Env-/Mount-Rücknahme funktionieren; der ursprüngliche Text unterschätzte, dass Flag-/Env-/Mount-Rücknahme eine CK-Neuerstellung braucht, dass Reconnect alte Admin-Grants nicht widerruft und dass der manuelle Konfigurationsweg zentrale Verwaltung/Rollback blockiert. Ergänzt in `prepared/admin-activation/README.md` §8. |
| 6. Sicherheitsgrenzen | **Plan verstößt nicht; Formulierungen korrigiert** | Keine Admin-Scope-Werbung, keine automatische Vergabe, keine neue Schnittstelle, Admin-Write default aus, Codex nie Admin-Scopes. Korrigiert: „operator-exklusiv“ ist keine Erteilungs-Allowlist; Tokens sind keine Prinzipal-Tokens; „getrennter Admin-Connector“ ist nur als weiterer ChatGPT-CIMD-Connector denkbar. |

**Konsequenz:** Die gewünschte Rollenmatrix (ChatGPT mit Admin-Read/Write, Codex nur Ausführung/Precheck) ist auf dem aktuellen Stand **nicht freischaltbar**. Admin-Write bleibt mindestens deaktiviert, bis (a) ein freigegebener Konfigurationsweg und (b) die reale OAuth-Admin-Grant-Fähigkeit des ChatGPT-Connectors qualifiziert sind. Keine Aufweichung der OAuth-/Sicherheitsgrenzen.

---

## 2 · Prüfgegenstand, Methode und Abgrenzung

- **Gelesene Quellen:** `D:\worker-ck-deployment\v0.0.6\prepared\admin-activation\{README.md,ck-admin.env.example,worker-token-entries.example,oauth-readonly-checks.sql}`, `prepared\README.md`, `V0_0_6_FINAL_RELEASE_REVIEW.md`, `V0_0_6_AP_D_REPORT.md`, CK `listeners.py`, `oauth_server.py`, `oauth_store.py`, `oauth_config.py`, `oauth_admin.py`, `worker_admin.py`, `worker_client.py`, `server.py`, `config.env.example`, `tests/*`, `nas-admin/**`, `docs/nas-deployment-management.md`; Worker `internal/auth`, `internal/mcpx`, `internal/config`, `internal/admin`, `cmd/worker-mcp`, `Dockerfile`, `DEPLOYMENT.md`.
- **Lokale Prüfungen:** CK pytest (vollständig + ausgewählt), Worker `go test` (gezielt), drei isolierte Python-Proben (Overlay-Validierung, SQL-Abfragen, `revoke-all`). Keine echten OAuth-/Provider-/Worker-Netzaufrufe; synthetische CIMD-Clients, Temp-DBs, keine produktiven Zugänge/Secrets.
- **Nicht Gegenstand:** Änderungen an CK-/Worker-/NAS-Code; OAuth-Architekturänderung; neue öffentliche Schnittstellen; produktive Freischaltung; NAS-Schreibzugriff; Token-Erzeugung/Mount; reale ChatGPT-/Codex-Verbindungen.

---

## 3 · Kernfrage 1 — Sicherer Konfigurationsweg über die zentrale NAS-Verwaltung

### 3.1 Verifizierter Ist-Zustand des zentralen Wegs

1. **`nas configure`/`save-profile`/`validate_overlay`:**
   - Erlaubt nur `environment`, `cpu_shares`, `mem_limit` (`nas-admin/nas_side/resources.py:180-182`).
   - `environment`-Werte müssen Integer aus `LIMITS[service]` sein; einzige String-Ausnahme ist `WORKER_LOCAL_MODEL` für Worker (`resources.py:18-24,185-191`).
   - Für CK sind damit nur `WORKER_MCP_MAX_OUTPUT_TOKENS`, `WORKER_MCP_MAX_TIMEOUT_MS`, `WORKER_MCP_DEADLINE_SECONDS`, `WORKER_MCP_CONNECT_TIMEOUT_SECONDS` sowie Ressourcenwerte zulässig. **Nicht** zulässig: `WORKER_MCP_URL`, `WORKER_MCP_PRECHECK_TOKEN_FILE`, `WORKER_MCP_ADMIN_READ_TOKEN_FILE`, `WORKER_MCP_ADMIN_WRITE_TOKEN_FILE`, `WORKER_MCP_ADMIN_READ_OPERATORS`, `WORKER_MCP_ADMIN_WRITE_OPERATORS`, `WORKER_MCP_ALLOW_ADMIN_WRITE`, `WORKER_MCP_ADMIN_DEADLINE_SECONDS`.
   - Lokale Probe: alle sieben B10-String-Variablen wurden für CK mit `unsupported setting` abgelehnt; `volumes`, `command`, `network_mode` mit `unsupported Compose field`. Zulässig: Integer-Limits, `cpu_shares`, `mem_limit`.
2. **Overlay/Rezept/Switch:**
   - `resources.overlay` ändert nur Env und `CpuShares`/`Memory`; Mounts werden nicht angefasst (`resources.py:197-214`).
   - `operations.recipe` übernimmt die effektive Env und **alle** Mounts des laufenden Vorgängercontainers (`operations.py:91-145`).
   - `operations.switch` erzeugt den Ersatzcontainer aus diesem Rezept und verlangt `mount_identity(check) == mount_identity(old)` (`operations.py:148-159,284-301`). `configure`, `promote`, `deploy` können daher **keine neuen Secret-Mounts** hinzufügen; bestehende Env/Mounts bleiben erhalten.
   - Die zentrale Doku formuliert es ausdrücklich: „Anwenden erzeugt nach dem Backup einen Ersatzcontainer mit denselben Mounts und Netzwerkbindungen“ (`docs/nas-deployment-management.md:38`); ausgeschlossen sind u. a. vollständige Compose-Dateien, zusätzliche Ports, Host-Mounts, Secret-Inhalte, fremde Pfade (`:64`).
3. **Weitere Aktionen:** `control.request`/`local_cli` validieren `configure` erneut (`control.py:143-144,234-235,304-322`; `local_cli.py:318-324,333-338`). `nas update`/`install` ersetzen nur Verwaltungsdateien/Rezepte und ändern keine Container/Mounts/Env (`install/update.py:185-273`; `install/bootstrap.py:60-146`). `enroll` ist nur für zusätzliche zustandslose Dienste oder OpenPortfolio, nicht für CK (`control.py:123-129`; `resources.py:62-83`).
4. **Diagnose-Grenze:** `nas status`/`nas diagnose ck-mcp` liefern Mounts, Health, OAuth-Probe und nur **numerische** Limits; String-Env und Allowlist sind dort nicht sichtbar (`resources.py:63-70,86-88,143-177`). `WORKER_MCP_URL`, `*_OPERATORS`, `WORKER_MCP_ALLOW_ADMIN_WRITE` müssen vor B10 über einen separat freigegebenen read-only-Containerzugriff (Rettungszugang) oder eine Verhaltensprobe bestätigt werden. Die Produktionsangabe im Review (§1.4, letzter Spiegelstrich) nennt nur `oauth_password_hash` und `worker_mcp_token` — kein Precheck-/Admin-Token.

### 3.2 Risiko des manuellen Betreiberwegs

Ein privates Compose-Recreate an der zentralen Verwaltung vorbei ist **kein** stiller Workaround:

- Danach ist der Container nicht mehr `managed`; bei geänderten Mounts ist `mounts_match=false` (`control.py:90-106`).
- Zentrale Gruppenaktionen prüfen `managed` und `mounts_match` für CK **und** Worker: `backup`, `configure`, `deploy`, `promote` (`control.py:228-240`). `diagnose` verlangt `managed` (`control.py:190-191`); `rollback` verweigert bei unmanaged Container ohne passenden `pending.replacement` (`control.py:255-257`).
- **Keine Wiederaufnahme vorgesehen:** `enroll` schließt Standarddienste aus; `nas install` verweigert bestehende Installationen (`bootstrap.py:69-71`); `nas update` verlangt `managed`/`mounts_match` (`install/update.py:119-129`); `requalify` verlangt ebenfalls `managed`/`mounts_match` (`control.py:220-227`).
- Ein reiner Image-Rollback über `nas rollback` entfernt **keine** Mounts/Env (vgl. Review §6.3, Zeile 342). Der manuelle Weg lähmt zentrale Backups und Lifecycle der Sicherungsgruppe CK+Worker und erfordert Rettungszugang sowie ausdrücklich akzeptierten Verlust der zentralen CK-Verwaltung.

### 3.3 Sichere Wege und Bewertung

| Weg | Inhalt | Risiken/Aufwand | Generische NAS-Adminrechte? |
|---|---|---|---|
| **A: Erweiterung der zentralen Verwaltung** | Explizite Allowlist der B10-String-Keys samt Formatprüfung (Secret-Pfade, 64-Hex-Allowlists, strikt `true`/`false`); deklarative read-only-Secret-Mounts mit gepinnten Quellen/Zielen; Anpassung von `validate_overlay`/`overlay`/`recipe`/`switch`/`mount_identity`/Baseline/Rollback/Backup/Diagnose; neue Verwaltungsartefakte + Update-Bundle; Tests, Review, Plan. | Implementierungs-/Architekturänderung; Mount-Identität/Baseline und Secret-Rotation müssen sauber definiert werden; `nas update` nötig; kein Teil dieses Auftrags. | **Nein**, bleibt im begrenzten Overlay-Modell. |
| **B: Separat freigegebener Betreiber-Konfigurationsschritt** | Vorher Backup + Restore-Probe, Wartungsfenster, Rettungszugang; private Compose-/Secret-Änderung mit fixer Image-ID; Neuerstellung; Zustandsabgleich; Verifikation; Rückweg über vorherige Compose/Container. | Zentrale Verwaltung verliert CK (`managed`/`mounts_match`); zentrale Backups/Lifecycle der Gruppe blockiert; keine Re-Adoption; spätere Release-Wechsel manuell; Rückweg nur über Rettungszugang. | **Nein** für Agenten; nutzt bestehende Betreiber-/Rettungsadministration. |
| **C: Manuelles Recreate „still“** | — | Kein unterstützter Weg; blockiert zentrale Verwaltung; **abzulehnen**. | — |

**Bewertung:** Weg A ist der einzige, der den zentralen Betrieb (Backup/Rollback/Zustandsabgleich) erhält; er ist eine eigene Implementierungs-/Architekturänderung. Weg B ist nur mit ausdrücklicher Akzeptanz des Verlusts der zentralen CK-Verwaltung und mit Rettungszugang vertretbar. Beide sind **nicht** entschieden, nicht implementiert und nicht freigegeben. Ob ohne generische NAS-Adminrechte: ja, sofern A im begrenzten Overlay-Modell bleibt oder B als einmaliger Betreiber-/Rettungsschritt erfolgt; generische Agenten-Adminrechte sind weder nötig noch zulässig.

**Ergebnis:** Konfigurationsweg bleibt **blockiert**. Neue `nas`-Aktionen oder eine Ausweitung der Allowlist sind nicht Teil dieses Auftrags; es wurde nichts geändert.

---

## 4 · Kernfrage 2 — Getrennte administrative Service-Tokens

### 4.1 Namen, Formate und Zuordnung (verifiziert)

| Rolle | CK-Env | CK liest | Worker-Client (Vorschlag) | Worker-Scope | CK-Tools | Worker-Tools |
|---|---|---|---|---|---|---|
| Ausführung | `WORKER_MCP_TOKEN_FILE` | `worker_client.from_env` | bestehend (z. B. `ck`) | `worker:execute` | `worker_execute` | `worker_execute` |
| Precheck | `WORKER_MCP_PRECHECK_TOKEN_FILE` | `worker_admin.from_env("precheck")` | `ck-precheck` | `worker:read` | `worker_status` (gemappt) | `worker_precheck` |
| Admin-Read | `WORKER_MCP_ADMIN_READ_TOKEN_FILE` | `worker_admin.from_env("read")` | `ck-admin-read` | `worker:admin:read` | `worker_providers_list`, `worker_config_get`, `worker_usage_get`, `worker_history` | zusätzlich Worker-`worker_status` (von CK nicht exponiert) |
| Admin-Write | `WORKER_MCP_ADMIN_WRITE_TOKEN_FILE` | `worker_admin.from_env("write")` | `ck-admin-write` | `worker:admin:write` | `worker_provider_update`, `worker_config_update` | dieselben zwei |

Belege: `worker_admin.py:37-49,54-90,104-120`; `worker_client.py:193-208`; `server.py:1263-1302,1306-1385`; Worker `internal/auth/auth.go:15-25,93-124`; `internal/mcpx/admin_tools.go:60-92,95-161,166-211`; `cmd/worker-mcp/main.go:373-405`; `worker-token-entries.example:13-18`.

**Korrekturen am vorbereiteten Text:**

- **CK-Dienst-Tokens, nicht Prinzipal-Tokens:** Die Tokens gehören zur CK-Instanz und werden von CK für jeden OAuth-Aufrufer verwendet, der den passenden OAuth-Scope hat. Es gibt keine „ChatGPT-Tokens“ und „Codex-Tokens“. Der Precheck-Token wird von CK für jeden `mcp:read`-Aufrufer von `worker_status` genutzt; Admin-Tokens erst nach Admin-Scope + Allowlist (+ Write-Flag). Die Rollenmatrix wurde entsprechend korrigiert.
- **Toolzahlen:** 39/37/35/33/29 sind gesamt zu lesen: 29 LAN-Basis + 2 OpenClaw-Themen + 2 Worker-Normal (`worker_execute`, CK-`worker_status`) = 33; Admin-Read-Grant 37, Admin-Write-Grant 35, beide 39. Lokal belegt: `tests/test_hardening.py:22-44` (39/29/33), `tests/test_worker_admin.py:130-160` (33/37/35).
- **`worker_status` = Precheck:** CK-`worker_status` ruft Worker-`worker_precheck` mit Precheck-Token; der administrative Worker-`worker_status` wird von CK nicht exponiert (`server.py:1291-1302`; `internal/mcpx/admin_tools.go:67-77`; AP-D-Bericht §3, P0-4(3)). Ohne Precheck-Token ist das Tool sichtbar, liefert aber `NOT_CONFIGURED` (`worker_admin.py:104-109,189-190`; lokal `test_worker_admin.py:169-174`).
- **`WORKER_MCP_ALLOW_ADMIN_WRITE`:** Nur CK-seitig; Worker kennt das Flag nicht. Default `false`; strikt `true`/`false`; ungültig → `CONFIG` (`worker_admin.py:83-90`; `test_worker_admin.py:249-255`). Die Autorisierung wird vor dem Flag entschieden: ohne Allowlist `NOT_CONFIGURED`/`FORBIDDEN`; mit Allowlist + fehlendem Flag `NOT_CONFIGURED`/`not_sent`, kein Upstream-Aufruf (`worker_admin.py:170-190`; `test_worker_admin.py:186-246,258-269`).
- **Allowlist:** `WORKER_MCP_ADMIN_READ_OPERATORS`/`WORKER_MCP_ADMIN_WRITE_OPERATORS` sind kommagetrennte 64-Hex-Digests; der Code normalisiert auf Kleinbuchstaben; leer → `NOT_CONFIGURED`, fehlerhaft → `CONFIG` (fail-closed) (`worker_admin.py:63-80`; `test_worker_admin.py:373-390`). Keine Allowlist für Precheck.
- **Scopes:** `worker:read` nur `worker_precheck`; `worker:admin:read` die fünf Worker-Admin-Read-Tools; `worker:admin:write` die zwei Update-Tools; `worker:execute` nur Execute. Kein Scope impliziert einen anderen (`internal/mcpx/admin_tools.go:67-92,95-161`; `internal/mcpx/admin_tools_test.go:287-335`; lokal `TestAdminToolsEnforceScopes` bestanden).

### 4.2 Lücken und Betriebsrisiken

1. **Worker-Token-Datei nur beim Start:** `config.Load` liest `WORKER_TOKEN_FILE` einmal (`internal/config/config.go:165-169,726-729`), `auth.NewStore` beim Start (`cmd/worker-mcp/main.go:104`). Kein Reload/SIGHUP; Hinzufügen, Entfernen und Rotation von Einträgen erfordern Worker-Neustart. `DEPLOYMENT.md:130,397` bestätigt das ausdrücklich.
2. **CK-Env vs. Token-Datei:** CK-Env ist beim Prozessstart fix; die Token-Datei wird pro Admin-/Precheck-Aufruf gelesen (`worker_admin.py:170-190`; `_configured_tokens`). Neue Mounts/Env erfordern Neuerstellung; reine Dateiinhaltsrotation wirkt bei Bind-Mount ohne Neustart, bei Docker-Datei-Secrets ggf. nicht. Effektiven Mount und Modus prüfen; nicht von Hot-Reload der Env ausgehen.
3. **Secret-Dateirechte:** CK `_secret` verlangt reguläre Datei, keinen Symlink, Mode ohne Gruppen-/Weltbits (`st_mode & 0o077 == 0`), Token aus 16–512 druckbaren ASCII-Zeichen (`worker_client.py:83-90`). Übliche Compose-Datei-Secrets mit `0444` würden abgelehnt; `0600`/`0400` (lesbar für UID 10001) vorab verifizieren. Der POSIX-Modetest ist auf Windows übersprungen (`test_worker_gateway.py:155-162`; einer der 3 Skips), produktiv also erst auf der NAS belegt.
4. **TTL/Expiry:** `worker-mcp token <client> [ttl_hours] [scopes]`; ohne TTL 720 h; `ttl_hours` muss positive Ganzzahl sein; Ablauf wird als RFC3339 in den Entry geschrieben und vom Worker bei jeder Anfrage geprüft (`cmd/worker-mcp/main.go:373-405`; `internal/auth/auth.go:95-124,168-170`). Keine Validierung von Clientname/Scope-String; Tippfehler fallen erst als `FORBIDDEN` auf. Admin-Tokens brauchen eine kurze, dokumentierte Laufzeit; Rotation ist nicht automatisch.
5. **Kein Hot-Reload/keine automatische Rotation:** CK prüft keine Ablaufzeit selbst; die Ablaufprüfung liegt beim Worker. Ein abgelaufener/entfernter Worker-Entry führt zu einer Upstream-Ablehnung; CK unterscheidet das nicht als eigenen Ablaufstatus (im Admin-Pfad erscheint ein Upstream-Fehler, ggf. `UNAVAILABLE` mit Cooldown). Vor Ablauf rotieren.
6. **Token-Abdeckung breiter als CK-Tools:** Der Read-Token autorisiert beim Worker auch den administrativen `worker_status` (5 Tools), obwohl CK nur 4 Admin-Read-Tools exponiert; ein direkter Worker-Aufruf mit diesem Token wäre möglich, wenn der Token kompromittiert würde. Die Trennung Read/Write bleibt korrekt; die Worker-Scopes sind gröber als die CK-Sicht.
7. **Keine Prinzipal-Trennung:** Die Admin-Tokens sind für alle OAuth-Aufrufer dieselben; die Trennung ChatGPT/Codex liegt ausschließlich in OAuth-Scopes/Allowlist. Ein Codex-Grant ohne Admin-Scope kann die Admin-Tokens nicht nutzen; ein Codex-Grant mit Admin-Scope + Allowlist würde sie nutzen (F8). Deshalb: Codex nie admin-gescopt.
8. **`WORKER_MCP_URL` und `WORKER_MCP_ADMIN_DEADLINE_SECONDS`:** Beide sind Env-Strings bzw. nicht in `LIMITS`; `WORKER_MCP_URL` vorhanden/erforderlich, sonst `NOT_CONFIGURED`; `WORKER_MCP_ADMIN_DEADLINE_SECONDS` (Default 60, 5–300) zentral nicht setzbar.
9. **Bestehende Tokens/Scopes:** Produktion hat laut Review §1.4 nur den Exec-Token; kein Precheck-/Admin-Token. Der bestehende Exec-Eintrag bleibt unverändert; neue Einträge sind getrennt. Bestehende OAuth-Grants bleiben unberührt; neue Admin-Scopes sind additiv.

**Ergebnis:** Namen, Scopes, Allowlists und Flags sind im Code korrekt umgesetzt und sauber getrennt. Die Lücken liegen im Betriebsweg (Mounts/Env/Neuerstellung, Token-Rotation per Neustart, Secret-Mode, fehlende Prinzipal-Trennung) und sind in `prepared/admin-activation/README.md` §3/§4 ergänzt.

---

## 5 · Kernfrage 3 — Explizit privilegierter OAuth-Grant

### 5.1 Mechanik (verifiziert)

- **Werbung:** `ADVERTISED_SCOPES = [mcp:read, mcp:write, offline_access]`; protected-resource-Metadaten bewerben nur `mcp:read`, `mcp:write`; Admin-Scopes fehlen in beiden Dokumenten (`oauth_server.py:31-41,351-367`; `tests/test_oauth.py:202-228`; `test_admin_scopes_are_operator_only_and_require_the_base_read_scope`).
- **Validierung:** `Client.get_allowed_scope` akzeptiert `mcp:admin:read`/`mcp:admin:write` nur, wenn `mcp:read` ebenfalls in der Anfrage steht; unbekannte Scopes → `invalid_scope` (`oauth_server.py:72-78`; Test `test_admin_scopes_are_operator_only_and_require_the_base_read_scope`: `scope=mcp:admin:read` allein wird abgelehnt).
- **Consent-Seite:** Zeigt Admin-Beschreibungen, wenn die Authorization-Anfrage sie enthält (`oauth_server.py:385-391`, lokal per Test geprüft). Das Formular enthält nur Benutzername/Passwort, `offline_access`-Checkbox und `allow`/`deny` (`oauth_server.py:392-404`). Beim POST werden die Scopes aus der gespeicherten Authorization-Anfrage übernommen und nur `offline_access` je Checkbox ergänzt/entfernt (`oauth_server.py:459-471`). **Keine Scope-Auswahl, keine nachträgliche Erweiterung.**
- **Authorization-Parameter:** `response_type=code`, zulässige ChatGPT-CIMD-`client_id`, exakt registrierte `redirect_uri`, PKCE `S256` mit 43-Zeichen-Challenge, `state`, exakter `resource` (`oauth_server.py:53-56,137-157,302-304`).
- **Token/Refresh:** Token-Row speichert `jti`, `client`, `username`, `scope`, `resource`, `expires`, `refresh_hash`, `refresh_expires`, `family` (`oauth_server.py:306-328`; `oauth_store.py:33-49`). Refresh erhält Scope/Familie; keine Expansion; `test_admin_scopes_survive_refresh_without_expansion`, `test_refresh_rejects_changes` (lokal). Familie läuft absolut nach `MCP_REFRESH_TOKEN_SECONDS` (Default 730 Tage) ab (`oauth_config.py:51`; `oauth_server.py:323`; `test_absolute_family_expiry_730_days`).
- **Durchsetzung:** Transport verlangt `mcp:read`; Tool-Middleware verlangt den jeweiligen Tool-Scope und filtert `tools/list`; Admin-Tools sind nur mit passendem Admin-Scope sichtbar (`listeners.py:66-74,98-105,119-126`; `test_worker_admin.py:130-160`). Zusätzlich Admin-Token + Owner-Allowlist (+ Write-Flag).

### 5.2 Ist ein separater Grant technisch möglich?

**Server-seitig ja**, sofern der Client eine Authorization-Anfrage mit Admin-Scopes stellt: Der Server akzeptiert sie, zeigt sie auf der Consent-Seite, stellt Code/Token mit Admin-Scopes aus, Refresh erhält sie, Token-Rows tragen sie. Lokal ist das mit **synthetischen CIMD-Clients** (vorbefüllte `clients`-Metadaten, `CLIENT = https://chatgpt.com/oauth/client.json` und `OTHER_CLIENT = .../other/client.json`) belegt (`tests/test_oauth.py:22-31,262-278,381-389`; `tests/test_worker_admin.py:66-70,202-228`).

**Grenzen:**
- Der Betreiber kann die Scopes **nicht** in eine Connector-Anfrage injizieren. Ein selbst gebauter `/oauth/authorize`-Link mit eigenem State/PKCE führt nicht zu einem vom Connector nutzbaren Grant; der Client muss die Anfrage mit Admin-Scopes und passendem State/PKCE/Redirect starten.
- `query_client` lässt nur ChatGPT-CIMD-URLs zu; es gibt keine DCR und keine Möglichkeit, einen beliebigen eigenen Admin-Client zu registrieren (`oauth_server.py:53-56,235-279,357-367`). Ein „getrennter Admin-Connector“ ist daher nur als **weiterer ChatGPT-CIMD-Connector/Grant** denkbar (sofern ChatGPT je Connector eine eigene CIMD vergibt), nicht als frei wählbarer Client.
- Der persönliche ChatGPT-Connector fordert Admin-Scopes nicht an, weil sie nicht beworben werden; ob er sie auf eine ausdrückliche Anfrage hin anfordert, speichert, nutzt und beim Reconnect behält, ist **nicht qualifiziert**. Ein normaler Reconnect erzeugt keinen Admin-Grant; er entfernt aber auch keinen bestehenden Admin-Grant (siehe §6/F8 und §8).

### 5.3 Lokal belegbar vs. nicht belegbar

- **Lokal belegt:** Consent-Anzeige der Admin-Beschreibungen; Scope-Validierung (`mcp:read` erforderlich); keine Bewerbung; Code-/Token-Ausstellung mit Admin-Scopes; Refresh ohne Expansion; Tool-Discovery 39/37/35/33; Scope-/Allowlist-/Flag-Durchsetzung; Widerruf; Identität aus verifizierten Claims statt Header/Argumente (`test_admin_authorization_uses_verified_identity_not_client_supplied_values`).
- **Nicht belegt:** reale ChatGPT-CIMD-Metadaten/Redirect-Registrierung; ob der reale Connector Admin-Scopes anfragt/annimmt/behält; reale Tool-Discovery/Scope-Rows; reale Codex-Identitäten; Netz/TLS/Reverse-Proxy; Verhalten nach realem Reconnect.

**Harte Grenze:** Lässt sich mit der bestehenden OAuth-Architektur kein ChatGPT-Grant mit Admin-Scopes erzeugen/verwenden, ist „persönlicher ChatGPT-Connector mit Admin-Rechten“ **nicht** erreichbar. Dann keine Aufweichung (keine Admin-Scope-Werbung, keine automatische Vergabe, keine neue OAuth-Architektur/neue Client-Typen); Admin-Tokens/Mounts zurücknehmen, Admin-Write aus, Betreiberentscheidung.

---

## 6 · Kernfrage 4 — Tatsächliche Unterscheidbarkeit ChatGPT vs. Codex; F8

### 6.1 Identitätsmerkmale

| Merkmal | Herkunft/Verwendung | Trennung ChatGPT/Codex? |
|---|---|---|
| `sub` | konfigurierter `MCP_OAUTH_USERNAME`, ein Wert für alle Grants | **Nein** (immer gleich) |
| `client_id` | CIMD-URL aus verifiziertem Token, gegen CIMD-Metadaten gebunden | **Ja, wenn unterschiedlich**; sonst nein |
| Owner-Digest | `sha256(json.dumps([sub, client_id]))` (`listeners.py:235-237`) | trennt nur das Paar |
| Scopes | je Grant ausgestellt; Token-Row `scope`; Transport/Tool prüft | trennt Grants nur bei unterschiedlicher Scope-Menge |
| `jti`/`family` | Zugriffstoken bzw. Grant-Familie; nicht in Allowlist/Audit | nein |
| Allowlist | 64-Hex-Digest je Read/Write | grant-blind bei gleichem Paar |
| CK-Audit | nur Admin-Write-Logzeile `actor=owner[:12]`, Operation + Argument-Digest (`worker_admin.py:193-198`); Reads nicht auditiert (`test_worker_admin.py:404-407`) | grant-blind; kein `jti`/`family`/`client` |
| Worker-Audit/Ledger | `Actor`/`Client` = Worker-Token-Client (`ck-admin-write`), nicht OAuth-Client (`internal/admin/apply.go:97,500-506`; `internal/mcpx/admin_tools.go:186-188`) | nein |
| `worker_history`-Filter `client` | filtert Worker-Token-Client, nicht OAuth-Client | nein |

### 6.2 Bewertung

- **ChatGPT und Codex sind nur unterscheidbar, wenn ihre `client_id`-Werte verschieden sind.** Dann sind die Owner-Digests verschieden und die Allowlist kann gezielt nur den ChatGPT-Digest enthalten. Falls beide dasselbe `(sub, client_id)`-Paar tragen, sind die Digests gleich; die Allowlist kann sie nicht trennen. Die einzige Grenze ist dann die je Grant ausgestellte Scope-Menge: Codex normal (`mcp:read mcp:write`) hat keine Admin-Scopes und sieht keine Admin-Tools; bei direktem Aufruf: `mcp:admin:read/write scope is required` (`test_worker_admin.py:186-199`).
- **F8-Restgrenze:** Zwei Grants desselben Paares mit identischem Admin-Scope sind nicht unterscheidbar; beide erhalten bei Allowlist + Token (+ Flag) Admin-Rechte. Audit bleibt grant-blind. Das ist im Code dokumentiert (`worker_admin.py:11-17,63-68`; AP-D-Bericht §3 P0-4(1)); Admin-Write bleibt deshalb standardmäßig aus, Admin-Read verlangt zusätzlich Scope, Token und Allowlist.
- **Codex admin-frei** ist eine Betriebs-/Verfahrensregel, keine clientbindende Serverdurchsetzung: Der Server kennt keinen „Codex-Client“, der Admin-Scopes verbietet. Ein Admin-Grant für Codex wäre technisch möglich, wenn eine Authorization-Anfrage des Codex-Clients die Scopes enthielte und der Betreiber zustimmte. Deshalb: niemals admin-gescopte Autorisierung für Codex; nach jedem Vorgang OAuth-DB und Tool-Discovery prüfen; bei Zweifel Admin-Grant widerrufen.
- **`operator-exklusiv` ist keine Erteilungs-Allowlist** (siehe §5); die Durchsetzung ist Call-Time (Scope/Token/Allowlist/Flag). Das ist kein Defekt, muss aber in Doku und Freigabe korrekt benannt sein.

### 6.3 Vor Aktivierung nötige Nachweise

1. **Read-only OAuth-DB-Kopie** (nicht produktive DB direkt; Backup/isolierter Restore-Baum, Lesezugriff vorab freigeben; Review §6.2 Schritte 4–5): `tokens.client`, `tokens.username`, `tokens.scope`, `revoked`, `expires`, `refresh_expires`, `family`; `clients.id`/`fetched` für ChatGPT- und Codex-Grant. Die fünf Abfragen in `oauth-readonly-checks.sql` liefen lokal auf einer synthetischen DB mit dem echten Schema (Q1/Q2: 2 Grants; Q3: 2 Clients; Q4: 1 offener Code; Q5: 1 Pending).
2. **Owner-Digest** exakt mit `sha256(json.dumps([sub, client_id]))` berechnen; nur in die passende Allowlist; Codex-Digest nicht für Admin eintragen.
3. **Codex-Negativkontrolle:** kein Admin-Scope im Grant; Tool-Discovery 33; direkter Admin-Aufruf abgewiesen.
4. **Reale Tool-Discovery/Token-Rows** nach Grant; 39/33; LAN 29; keine Admin-Tools für normale Grants.
5. **Audit-/Ledger-Nachweis** für Admin-Write (CK-Log + Worker-Ledger-Event), soweit vorhanden; F8-Grenze dokumentieren.
6. **Was ohne reale Grants nicht erbringbar ist:** reale ChatGPT-/Codex-`client_id`s, reale Scope-Mengen/Familien, ob ChatGPT Admin-Scopes anfragt/annimmt/behält, reale 39/33-Discovery, reale Reconnect-/Refresh-Erhaltung, reale Codex-Admin-Freiheit. Lokal wurden nur synthetische CIMD-Clients verwendet (Review §3.3; AP-D-Bericht §9.1).

---

## 7 · Kernfrage 5 — Sicherer Rückweg bei fehlgeschlagener Autorisierung

### 7.1 Verifizierte Widerrufswege

- **`/oauth/revoke`:** prüft CIMD-Client und Token (Refresh-Hash oder Access-`jti`), widerruft die Familie (`revoked=1`) (`oauth_server.py:512-539`; `test_revoke` für Access- und Refresh-Token). Erfordert `client_id` + Token; ohne Token/Grant-ID praktisch nicht nutzbar.
- **`oauth_admin.py revoke-all --database <pfad>`:** setzt `UPDATE tokens SET revoked=1`, `UPDATE codes SET used=1`, `DELETE FROM pending`; Legacy-Bearer bleibt unverändert; Signaturschlüssel/DB bleiben erhalten (`oauth_admin.py:53-62`). Lokal auf synthetischer DB belegt: 3/3 Tokens widerrufen, Code `used=1`, `pending` leer, `signing_key` erhalten, Exit 0. Es gibt **kein** CLI für Einzel-Grant-Widerruf per `jti`/`family`; `revoke-all` erfordert Neuautorisierung aller OAuth-Clients (nicht des Legacy-Bearers).
- **Verifikation/Behandlung:** `verify_access` prüft die Token-Row bei jeder Anfrage (revoked/username/client/scope) (`oauth_server.py:330-339`); Widerruf wirkt sofort für Access- und Refresh-Tokens. Refresh-Replay widerruft die Familie (`oauth_server.py:198-200`).

### 7.2 Korrekturen/Ergänzungen zum vorbereiteten Rückweg

1. **Reihenfolge:** Zuerst Grant-seitig sperren (revoke/revoke-all), dann Write-Pfad/Token/Mounts/Env über den freigegebenen Konfigurationsweg zurücknehmen. `WORKER_MCP_ALLOW_ADMIN_WRITE=false` ist Env und wirkt **erst nach CK-Neuerstellung/Neustart**, nicht als Hot-Reload; das alte README stellte das zu einfach dar. Sofort wirksame Alternativen: Write-Token-Datei unbrauchbar machen/rotieren oder Worker-Admin-Write-Entry entfernen + Worker-Neustart; effektive Konfiguration prüfen.
2. **Alt-Grants nach Reconnect:** Ein normaler Reconnect erzeugt einen neuen normalen Grant, widerruft den alten Admin-Grant aber **nicht automatisch**; alte Token-Rows bleiben bis Widerruf/Ablauf gültig (lokal: `test_offline_checkbox_does_not_modify_existing_family`). Ein Admin-Grant mit `offline_access` kann bis zu 730 Tage Refresh-Fähigkeit behalten. Nach Reconnect/Abgang alten Admin-Grant ausdrücklich widerrufen; Token-Rows prüfen.
3. **F8:** Widerruf wirkt nur auf die Familie; andere Grants desselben `(sub, client_id)` bleiben gültig. Nach Widerruf des Admin-Grants Codex-/weitere Grants auf fehlende Admin-Scopes prüfen; Allowlist trennt das Paar nicht; Audit bleibt grant-blind.
4. **CK-Konfigurationsrücknahme:** Env-/Mount-Rücknahme braucht Neuerstellung; reiner Image-Rollback (`nas rollback`) entfernt keine Mounts/Env. Bei manuellem Betreiber-Schritt vorherige Compose-/Container-Konfiguration wiederherstellen; zentrale Verwaltung erkennt den manuellen Container nicht als `managed`/`mounts_match`; zentrale Rollbacks/Backups dann nicht verfügbar → Rettungszugang nötig.
5. **OAuth-Volume/Signing-Key:** erhalten; kein `down -v`, kein Löschen des Volumes, keine direkte DB-Bearbeitung; Backups/Restore nur isoliert. `revoke-all` erhält DB/Signing-Key (lokal belegt).
6. **Worker:** Admin-/Precheck-Entries aus der Token-Datei entfernen bzw. ablaufen lassen; Worker-Neustart (Datei wird nur beim Start gelesen); alte Admin-Tokens danach abgewiesen. CK-Token-Dateien/Mounts sind zu entfernen, nicht nur zu leeren.
7. **Verifikation:** ChatGPT/Codex 33 Tools, keine Admin-Tools; ohne Precheck `worker_status` → `NOT_CONFIGURED`; LAN 29; OAuth `[401,200,200]`; Health; Token-Rows `revoked=1`, keine offenen Admin-Refresh-Familien; Codex admin-frei; keine Secrets; kein aktiver Write-Pfad; F8 dokumentiert.
8. **Kein `down -v`/Volume-Verlust:** OAuth-Volume und Signaturschlüssel sind Voraussetzung für Erhalt bestehender Grants/Refresh-Fähigkeit; `revoke-all` und Neuerstellung der Container erhalten sie.

**Bewertung:** Der Rückweg ist mit diesen Ergänzungen sicher und reversibel; er ist **nicht** automatisch durch einen Image-Rollback gegeben. Das vorbereitete README wurde in §8 entsprechend korrigiert/ergänzt.

---

## 8 · Kernfrage 6 — Sicherheitsgrenzen und Prüfung des Plans

**Der Plan verstößt nicht gegen die Sicherheitsgrenzen:** keine Admin-Scope-Werbung, keine automatische Vergabe, keine neue öffentliche Schnittstelle, Admin-Write default aus, Codex nie Admin-Scopes, keine OAuth-Architekturänderung im Code; die Ablage ist nicht angewendet und enthält keine Secrets/Digests.

**Korrekturen an der Beschreibung (keine Codeänderung):**
- „Admin-Scopes operator-exklusiv“: nicht als Erteilungs-Allowlist; korrekt ist „nicht beworben, nur auf ausdrückliche Anfrage mit `mcp:read` + Consent, Durchsetzung erst beim Admin-Aufruf über Scope/Token/Allowlist/Flag“.
- Tokens sind CK-Dienst-Tokens, keine Prinzipal-Tokens.
- „Getrennter Admin-Connector“ ist nur als weiterer ChatGPT-CIMD-Connector/Grant möglich, nicht als freier Client (CIMD-Beschränkung, keine DCR).
- Die Aktivierung ist kein „stiller“ Konfigurationsschritt; der manuelle Betreiberweg hat den beschriebenen Verlust der zentralen Verwaltung.

**Verbleibende Restrisiken:** F8 (Owner-Digest/Audit grant-blind; identische Admin-Scope-Grants desselben Paares äquivalent); fehlende Clientbindung für „Codex nie Admin-Scopes“ (Verfahrensregel + DB-Verifikation); Secret-Mode/Docker-Secret-Verhalten; Abhängigkeit von ChatGPT-Connector-Fähigkeit; zentraler Konfigurationsweg.

---

## 9 · Lokal belegte Prüfungen (Befehle und Ergebnisse)

Umgebung: Windows, Python 3.13.15 (`.venv`), pytest 9.1.1, Go 1.27.5. Keine externen/bezahlten Aufrufe, keine echten OAuth-/Worker-Verbindungen, keine Secrets. CK-Checkout `d455e6d` unverändert; Worker `919caec` (Admin-/OAuth-Code unverändert zu `ec4abac`; `git diff 136a9c9..919caec` betrifft nur Pool/Config/Tests, die Doku liegt im separaten Docs-Commit).

| Prüfung | Befehl | Ergebnis |
|---|---|---|
| CK vollständig | `cd D:\mcp-server; .\.venv\Scripts\python.exe -m pytest -q -p no:cacheprovider` | **695 passed, 3 skipped** in 62.00 s |
| CK gezielt (OAuth/Admin/Gateway/NAS) | `pytest -q -p no:cacheprovider tests/test_oauth.py tests/test_worker_admin.py tests/test_worker_gateway.py tests/test_nas_deployment.py tests/test_nas_update.py` | **276 passed, 3 skipped** in 44.23 s |
| CK ausgewählte Kernfälle | 26 ausgewählte Tests (u. a. `test_metadata`, `test_admin_scopes_are_operator_only_and_require_the_base_read_scope`, `test_admin_scopes_survive_refresh_without_expansion`, `test_refresh_rejects_changes`, `test_revoke`, `test_admin_tools_are_hidden_on_lan_and_scoped`, `test_normal_oauth_grant_cannot_reach_admin_tools`, `test_admin_scopes_separate_read_and_write_and_bound_same_pair_grants`, `test_admin_write_is_disabled_by_default_even_for_an_admin_write_grant`, `test_admin_allowlist_still_required_for_admin_scoped_grants`, `test_admin_authorization_uses_verified_identity_not_client_supplied_values`, `test_precheck_call_uses_only_the_precheck_token`, `test_compose_policy`, `test_private_profiles_and_reuse`) | **26 passed** in 6.70 s |
| Worker gezielt | `cd D:\worker-mcp; go test ./internal/auth ./internal/mcpx ./internal/config ./internal/admin` | **ok** (alle vier Pakete) |
| Worker mcpx ausgewählt | `go test -v ./internal/mcpx -run 'TestAdmin|TestTool'` | `TestAdminToolsAdvertiseAndAnswer`, `TestAdminToolsEnforceScopes`, `TestToolsListAdvertisesOneCompactTool` **PASS** |
| Overlay-Probe (CK) | Inline-Python gegen `nas-admin/nas_side/resources.py` | B10-String-Env + `volumes`/`command`/`network_mode` **abgelehnt**; Integer-Limits, `cpu_shares`, `mem_limit` **akzeptiert** |
| SQL-Probe | `oauth-readonly-checks.sql` auf synthetischer `oauth_store.Store`-DB | 5/5 Abfragen ausgeführt; keine Tokenwerte; Q1/Q2 Grants, Q3 Clients, Q4/Q5 offene Codes/Pending |
| `revoke-all`-Probe | `oauth_admin.py revoke-all --database <temp>` auf synthetischer DB | Exit 0; 3/3 Tokens `revoked=1`; Code `used=1`; `pending=0`; `signing_key` erhalten |

**Einordnung der Skips:** Die 3 CK-Skips sind plattformbedingt (POSIX-Rechte-/Symlink-Tests unter Windows; vgl. AP-D-Bericht §6.1). Der `SECRET_MODE`-Test (`test_worker_gateway.py:155-162`) läuft auf der NAS/Linux; lokal ist nur die Code-Prüfung belegt.

**Nicht durch Tests belegt:** reale ChatGPT-/Codex-Verbindungen, reale Scopes/Client-IDs, ChatGPT-Connector-Verhalten, reale Tool-Discovery, NAS-Ausführung des Konfigurationswegs, produktive OAuth-DB/Schlüssel, reale Cloud-/Qoder-Routen.

---

## 10 · Real nicht qualifiziert / fehlende Nachweise

1. **Konfigurationsweg:** Entscheidung/Freigabe zwischen Management-Erweiterung und separatem Betreiber-Schritt; bei Erweiterung Implementierung, Tests, Update-Bundle, Plan; bei Betreiber-Schritt Backup/Restore-Probe, Wartungsfenster, Rettungszugang, Compose-/Secret-Änderung, Verifikation, Rückweg, Akzeptanz des Verlusts der zentralen CK-Verwaltung.
2. **Reale OAuth-DB-Kopie:** tatsächliche `client`/`username`/`scope`/`family`/`revoked`/`expires` für ChatGPT und Codex; Owner-Digests; Codex admin-frei.
3. **Reale Admin-Grant-Fähigkeit:** Ob der persönliche ChatGPT-Connector Admin-Scopes anfragt/annimmt/behält; ob ein getrennter ChatGPT-Connector eine eigene CIMD und Admin-Scopes nutzen kann.
4. **Reale Tool-Discovery/Token-Rows:** 39/33/29, Admin-Sichtbarkeit, Precheck-Funktion, Admin-Read ohne Secrets, Write-Gate `NOT_CONFIGURED`, Audit/Worker-Ledger.
5. **Reale Token-Dateirechte/Mounts:** effektiver Modus/UID im Container (insb. Docker-Datei-Secrets), `WORKER_MCP_URL`, Erreichbarkeit, Rotation/Neustart.
6. **Reale Rückweg-Probe:** Widerruf, Env-/Mount-Rücknahme, Neustart, 33-Tool-Wiederherstellung, OAuth-Volume-/Signing-Key-Erhalt.
7. **F8-Akzeptanz:** Owner-Digest/Audit grant-blind; Codex-Verfahrensregel; Verhalten bei gleichem `(sub, client_id)`.

---

## 11 · Offene Betreiberfreigaben und Mindestbedingungen vor B10

| Nr. | Freigabe/Qualifikation | Status |
|---|---|---|
| B10-1 | Entscheidung Konfigurationsweg (A Management-Erweiterung oder B Betreiber-Schritt inkl. Verlust der zentralen CK-Verwaltung) | **offen** |
| B10-2 | Bei A: Implementierung/Qualifikation/Update-Bundle/Plan; bei B: Backup + Restore-Probe, Wartungsfenster, Rettungszugang, exakte Compose-/Secret-Änderung | **offen** |
| B10-3 | Read-only-Ist-Aufnahme: effektive Env/Mounts, `WORKER_MCP_URL`, Token-Dateirechte; OAuth-DB-Kopie und Owner-Digest | **offen** |
| B10-4 | Token-Erzeugung (TTL/Rotation), Secret-Mounts, Worker-Token-Entries, Worker-Neustart, CK-Neuerstellung | **offen** |
| B10-5 | OAuth-Admin-Grant ChatGPT mit expliziten Scopes (Consent), Codex admin-frei; Token-Rows verifiziert | **offen** |
| B10-6 | Precheck-Qualifikation (`worker_status` bounded, keine Inferenz); Admin-Read-Qualifikation bei `WORKER_MCP_ALLOW_ADMIN_WRITE=false`; Negativproben (Codex/Fremdclient) | **offen** |
| B10-7 | `WORKER_MCP_ALLOW_ADMIN_WRITE=true` erst nach B10-6; reversible Schreibqualifikation; gated Negativprobe; Audit/Ledger | **offen** |
| B10-8 | Rückweg/Widerruf (`revoke-all`/`revoke`, Env-/Mount-Rücknahme, OAuth-Volume erhalten, kein `down -v`) und F8-Akzeptanz | **offen** |
| B10-9 | Dokumentation: tatsächliche Client-IDs/Scopes/Familien, Toolzahlen, Rotations-/Ablaufplan, F8, Nachweise; keine Secrets | **offen** |

**Bis dahin gilt:** Admin-Write bleibt deaktiviert; keine Admin-/Precheck-Tokens/Mounts/Allowlist; kein Admin-Grant; keine Aufweichung. B10 ist **NO-GO**. Der erste cloud-deaktivierte Deployment-Schritt bleibt davon unberührt, solange Admin/Precheck aus bleiben. Cloud-/Qoder-/OpenRouter-Routen bleiben aus; die freie Provider-Reihenfolge ist in `919caec` implementiert und qualifiziert, wird im ersten Deployment aber nicht angewendet (separate B9-Entscheidung).

---

## 12 · Änderungen und Abgrenzung

- **Aktualisiert:** `D:\worker-ck-deployment\v0.0.6\prepared\admin-activation\README.md` (Struktur erhalten; Status, Rollenmatrix, §3/§4 Token-/Secret-/Laufzeitgrenzen, §5 Konfigurationsweg mit Codebelegen und manuellen Risiken, §6 Consent/CIMD/Alt-Grants, §7/§8 Phasen und Rückweg, §9 Freigaben/Provider-Reihenfolge, §10 Änderungsvermerk). Keine Secrets; ausdrücklich „nicht angewendet“.
- **Neu:** dieser Bericht.
- **Nicht geändert:** CK-Code, Worker-Code, NAS-Code, `ck-admin.env.example`, `worker-token-entries.example`, `oauth-readonly-checks.sql`, Root-/prepared-MANIFESTs (Lead/release-artifacts), andere prepared-Dateien.
- **Keine** produktive Freischaltung, keine NAS-Schreiboperation, keine Secrets, keine kostenpflichtigen Aufrufe, kein Push, kein Deployment, kein Commit.

**Schlussfolgerung:** Die vorbereitete Admin-Freischaltung ist technisch sauber vorbereitet und lokal für die Autorisierungslogik belegt, aber **real nicht qualifiziert und nicht freigabefähig**. Die beiden harten Blocker — zentraler Konfigurationsweg für CK-Secret-Mounts/Env und reale OAuth-Admin-Grant-Fähigkeit des ChatGPT-Connectors — sind unverändert offen. **Admin-Write bleibt deaktiviert; B10 bleibt NO-GO.**
