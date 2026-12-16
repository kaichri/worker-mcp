# Worker MCP v0.0.6 · Arbeitspaket D (CK-Autorisierung und Gateway-Verträge) — Implementierung und Qualifikation

**Stand 15.12.2026 · lokal qualifiziert, nicht produktiv.** Ausgangsstand: CK
`7cf80d5b3047891d2f7d440a2bf133c30911cbcf` (`7cf80d5`, Tree
`6ec5400d530102eb54f415eeab918bf079c96792`), Worker `46d19aa51c56b5af949cc1401f09c42949668f1c`
(`46d19aa`, AP C). Verbindliche Quellen:
[Phase-5c-Nachprüfung](V0_0_6_PHASE5C_REPORT.md),
[Phase-5c-Worker-Nachprüfung](V0_0_6_PHASE5C_WORKER_REVIEW.md),
[AP-C-Bericht](V0_0_6_AP_C_REPORT.md). Umgesetzt wurde ausschließlich
Arbeitspaket D: die CK-seitigen Autorisierungs- und Gateway-Befunde aus Phase 5c
(insbesondere P0-2, P0-4 und F8, soweit sie die Autorisierung betreffen) sowie
die Kompatibilität der neun genannten Worker-/Gateway-Verträge mit dem aktuellen
Worker-Stand. Kein Push, kein Deployment, keine NAS-Arbeit, keine
kostenpflichtigen Worker-/Provider-Aufrufe, keine Änderung an NAS-Rezepten oder
allgemeinen Dependencies, kein Beginn von Arbeitspaket E, kein Eingriff in
`feature/oauth-multi-client`, `codex/telegram-forum` oder `ck-oauth-work/`.

## 1 · Ergebnis

| ID | Status | Kern der Korrektur | Nachweise |
|---|---|---|---|
| P0-2 Cloud-Zustimmung (CK-Seite) | **behoben** | `worker_execute` setzt keine `data_class` mehr per Signaturdefault. Das Gateway überträgt die Datenklasse nur, wenn der Aufrufer sie explizit angibt; eine fehlende Klasse bleibt implizit und wird nicht als explizit an Worker MCP gemeldet. `cloud_allowed` bleibt standardmäßig `false`. Ein Cloud-Auftrag braucht damit explizites `cloud_allowed=true` **und** explizite Datenklasse; Worker MCP lehnt eine fehlende explizite Klasse für Cloud-Routen vor jeder Inferenz ab. `tools/list` bewirbt keinen `synthetic`-Default mehr. Explizite Werte werden unverändert übertragen; die bisherige Replay-Identität bleibt für ausgelassene Klassen erhalten. | RED: unabhängige Gegenprobe auf `7cf80d5`; GREEN: `test_omitted_data_class_is_not_fabricated_and_keeps_the_legacy_identity`, `test_explicit_data_class_and_cloud_consent_reach_the_worker_unmodified`, `test_invalid_cloud_consent_is_refused_before_any_connection` (direkte Gateway-Funktion; vgl. F1/§9), `test_advertised_schema_never_defaults_an_explicit_data_class`, `test_precheck_forwards_cloud_fields_unmodified`; E2E-/Loopback-Cloud-Nachweis; F1 (LOW) und D1 in §9 |
| P0-4(1) / F8 Grant-Identität und Admin-Rechte | **behoben, mit dokumentierter Restgrenze** | Administrative Worker-Tools erfordern eigene OAuth-Scopes `mcp:admin:read` bzw. `mcp:admin:write`; reguläre `mcp:read`/`mcp:write`-Grants vermitteln keine Admin-Rechte mehr. Normale Master-Clients sehen nur `worker_execute` und den begrenzten `worker_status`-Precheck; Admin-Tools erscheinen nur mit passendem Admin-Scope in `tools/list`. Admin-Lesen und -Schreiben sind über Scope, Token und Operator-Allowlist getrennt. Admin-Scopes sind operator-exklusiv: nicht in den OAuth-Metadaten beworben, nur zusammen mit `mcp:read` akzeptiert. Admin-Schreiben bleibt standardmäßig deaktiviert und braucht zusätzlich `WORKER_MCP_ALLOW_ADMIN_WRITE=true`. Identität und Allowlist stammen ausschließlich aus verifizierten OAuth-Claims (`sub`, `client_id`), nie aus Header- oder Argumentwerten. Grants mit identischem `(sub, client_id)` haben denselben Owner-Digest; ihre tatsächliche Autorisierungsgrenze ist die je Grant ausgestellte Scope-Menge. Tragen zwei Grants desselben Paares beide einen Admin-Scope, sind sie nicht unterscheidbar; deshalb bleibt Admin-Schreiben standardmäßig aus. | RED: unabhängige Gegenprobe auf `7cf80d5`; GREEN: `test_normal_oauth_grant_cannot_reach_admin_tools`, `test_admin_scopes_separate_read_and_write_and_bound_same_pair_grants`, `test_admin_write_is_disabled_by_default_even_for_an_admin_write_grant`, `test_admin_write_flag_is_strict`, `test_admin_allowlist_still_required_for_admin_scoped_grants`, `test_admin_authorization_uses_verified_identity_not_client_supplied_values`, `test_admin_scopes_are_operator_only_and_require_the_base_read_scope`, `test_admin_scopes_survive_refresh_without_expansion`; E2E-/Docker-Matrix |
| P0-4(2) `worker_dispatch`-Fehlklassifikation | **auf dem Ausgangsstand bereits behoben; bestätigt und um Timeout-Randfall gehärtet** | Commit `ece8497` (nach dem 5c-Kandidaten `13f2bda`, auf `7cf80d5` enthalten) setzt `possibly_sent` vor dem eigentlichen Aufruf und reicht es in `UNAVAILABLE`/`TIMEOUT` weiter. Die Korrektur bleibt erhalten; Admin-Write-Default-Ablehnung meldet korrekt `not_sent`. Zusätzlich klassifiziert `3e84be1` einen Transportfehler beim Abbau der Deadline-Kanallisierung als `TIMEOUT`/`possibly_sent`, wenn die Deadline tatsächlich abgelaufen ist, und `UNAVAILABLE` nach Aufrufbeginn warnt nun auch auf dem Execute-Pfad ausdrücklich vor einem automatischen Resend. | `test_generic_failure_after_call_start_is_possibly_sent`, `test_timeout_reports_possibly_sent`, `test_unreachable_route_cools_down`, `test_deadline_unwind_error_is_still_a_timeout`, `test_admin_deadline_unwind_error_is_still_a_timeout`; unabhängige Baseline- und E2E-Gegenproben |
| P0-4(3) Namensmischung `worker_status`/`worker_precheck` | **auf CK-Seite bestätigt; Worker-Seite in AP A–C geklärt** | CK `worker_status` ruft weiterhin den reduzierten Worker-`worker_precheck` mit Precheck-Token (`worker:read`), ohne Operator-Allowlist, auf. Der administrative Worker-`worker_status` wird von CK nicht exponiert. Beschreibungen und Betriebsdokumentation benennen die Abbildung und die Precheck-Felder; keine Namensänderung an bestehenden Tools. | Code `server.py`, `worker_admin.py`; `test_public_read_tool_requires_only_read_scope`, `test_precheck_call_uses_only_the_precheck_token`; E2E-Precheck; Worker-Vertragsmatrix |
| Gateway-Verträge der neun Tool-Namen | **geprüft; kompatibel, Beschreibungen präzisiert** | Gegen den aktuellen Worker `46d19aa` wurden `worker_execute`, `worker_precheck`, `worker_status` (Worker-Admin-Sicht), `worker_providers_list`, `worker_config_get`, `worker_config_update`, `worker_provider_update`, `worker_usage_get`, `worker_history` über echten MCP-Transport geprüft: Aufruf-/Antwortformen, strukturierte Fehler, Upstream-Scopes, Timeouts und nullable History-Felder (`duration_ms: null`) passen. CK-Beschreibungen für Precheck-Felder, Provider-Inventar (deaktivierte Routen nur in `config_get`), History-Status/-Dauer und Routenmodus wurden korrigiert. Keine zusätzlichen Tools. Verbleibende Vertragsgrenzen (u. a. ausgelassene Budgets, Precheck-/Execute-Parameterasymmetrie, PascalCase in `worker_usage_get`, `worker_provider_update` nur im Routenmodus) sind in Abschnitt 9 dokumentiert. | Vertragsmatrix der unabhängigen Worker-Prüfung; E2E gegen Worker-Binary `46d19aa`; `test_structured_update_fields_and_history_null_pass_through`; Worker-/CK-Vergleich |
| Legacy-Bearer und LAN-Listener | **unverändert bestätigt** | Alle Worker-/Admin-Tools bleiben auf dem unauthentifizierten LAN-Listener und für den Legacy-Bearer ausgeblendet und serverseitig abgewiesen; keine Änderung an LAN-Transport-Sicherheit, Host-/Origin-Grenzen oder Legacy-Semantik. | RED- und GREEN-Proben; `test_admin_tools_are_hidden_on_lan_and_scoped`, `test_unprivileged_calls_stop_before_tool_dispatch`, `test_network.py`; Docker-Smoke |
| Bestehende ChatGPT-/Codex-Verbindungen | **nicht beeinträchtigt** | Bestehende Grants mit `mcp:read`/`mcp:write` bleiben gültig und behalten `worker_execute` sowie `worker_status`-Precheck (sowie alle Nicht-Worker-Tools). Refresh funktioniert unverändert; Admin-Scopes werden nicht automatisch angefordert oder erteilt. `data_class`-Auslassung funktioniert für lokale Routen weiter; nur die unautorisierte Cloud-Freigabe durch Gateway-Default entfällt. Admin-Tools verschwinden aus der normalen Discovery; Admin-Zugriff braucht künftig einen separaten, explizit admin-gescopten Grant. | `test_full_oauth_flow_identical_tools_and_call`, `test_admin_scopes_survive_refresh_without_expansion`, E2E-/Docker-Normalgrant-Proben; reale ChatGPT-/Codex-Identitätsgrenzen siehe Abschnitt 9 |

**Nicht Bestandteil von AP D:** NAS-Rezepte/Verwaltungsupdate (F1/F10), CRLF-/Reproduzierbarkeitsfragen (F2), CK-Image-ID/Rückweg (F6),
Trivy-Risikoentscheidung (F7), reale Cloud-/Qoder-Laufzeit (P1-4), reale A/B-Messung (P1-6),
allgemeine Dependency-Remediation und Arbeitspaket E. Der Gesamtrelease v0.0.6 bleibt
ausdrücklich **NO-GO**; diese Bewertung ist ausschließlich ein **GO für AP D**.

## 2 · Befundmatrix (Phase 5c → AP D)

| 5c-Punkt | Bewertung 5c | Ausgangsstand `7cf80d5` | AP D | Verbleibend |
|---|---|---|---|---|
| P0-2 Cloud-Zustimmung | teilweise (CK-Default `synthetic`) | **RED**: ausgelassene `data_class` + `cloud_allowed=true` erreicht Worker als explizites `data_class="synthetic"`; Schema-Default `synthetic` | **behoben**: Auslassung wird nicht mehr gefüllt; explizite Werte unverändert; Schema ohne Default; Legacy-Identität erhalten | Reale Cloud-Route und reale Qoder-/OpenRouter-Herkunft bleiben gesperrt/bestimmt durch Deployment; Loopback-OpenRouter-Stub belegt das Verhalten ohne externen Versand. F1 (LOW, MCP-Bool-Coercion) und D1 (Worker-first-Rollout) siehe §9 |
| P0-4(1) / F8 Admin-Rechte, Grant-Identität | teilweise / Sicherheitsrisiko | **RED**: `mcp:read` + Owner-Allowlist erreicht Admin-Read; `mcp:write` + Allowlist erreicht Admin-Write; zwei Grants desselben `(sub, client_id)` erhalten dieselben Rechte; Audit grant-blind; Admin-Tools für alle Grants sichtbar | **behoben**: dedizierte Admin-Scopes; reguläre Scopes ohne Admin-Rechte; getrennte Read-/Write-Scopes, -Tokens, -Allowlists; Discovery gefiltert; Admin-Write standardmäßig deaktiviert; Identität aus verifizierten Claims | Owner-Digest unterscheidet weiterhin keine Grants desselben Paares; zwei Grants mit identischem Admin-Scope bleiben äquivalent. Admin-Write ist deshalb nur explizit freischaltbar; Audit-Attribution bleibt owner-digest-basiert. O1 (INFO, inerte Refresh-Verengung) siehe §9 |
| P0-4(2) `not_sent` nach Aufrufbeginn | offen auf 5c-Kandidat `13f2bda` | auf `7cf80d5` bereits durch `ece8497` behoben | **bestätigt und um den Timeout-Unwind-Randfall gehärtet** (`3e84be1`) | Keine |
| P0-4(3) `worker_status`/`worker_precheck` | Namensmischung | CK mappt `worker_status` auf Worker-`worker_precheck`; Worker-Admin-`worker_status` nicht exponiert | **bestätigt und dokumentiert** | Keine Namensänderung (Kompatibilität); Admin-Status bleibt bewusst nicht Teil des Gateway-Vertrags |
| Gateway-Verträge | 5c forderte Prüfung | wire-kompatibel im Kern, aber Datenklasse/Admin-Semantik offen; einzelne Beschreibungen ungenau | **geprüft/korrigiert**; keine neue Tools | Omitted-Budget-Risiko, Precheck-/Execute-Asymmetrie, `worker_usage_get`-Format, `worker_provider_update` nur Routenmodus, Task-/Kontextmaxima hartkodiert (Abschnitt 9) |
| LAN/Legacy | bestanden | bestätigt | **unverändert bestanden** | Keine |
| F1/F10, F2, F6, F7, P1-4, P1-6 | gesperrt/offen | — | **nicht bearbeitet** (außerhalb AP D) | Bestehen für Gesamtrelease/Deployment |

## 3 · Ursachen und Korrekturen

### P0-2 · Gateway-Default für `data_class`

**Ursache.** `server.py` deklarierte `worker_execute(..., data_class: str = "synthetic", ...)`; `worker_client.execute` prüfte nur die Mitgliedschaft in `DATA_CLASSES` und schrieb `data_class` immer in die Upstream-Order. Ein Aufruf mit `cloud_allowed=true` und ausgelassener Klasse erreichte Worker MCP daher als explizite `synthetic`-Erklärung; die Worker-Regel „Cloud-Route nur mit expliziter Datenklasse“ war damit umgangen. Das Tool-Schema bewarb zusätzlich `default: "synthetic"`.

**Korrektur.**

- `worker_execute` hat keinen `synthetic`-Signaturdefault mehr (`data_class: str | None = None`); die Datenklasse wird nur validiert (`synthetic`/`approved`) und nur dann in die Order geschrieben, wenn der Aufrufer sie explizit gesetzt hat.
- `cloud_allowed` wird als Boolean validiert und unverändert übertragen; der sichere Default bleibt `false`. Eine Cloud-Freigabe entsteht nie aus einem Gateway-Default.
- `worker_client.execute` lehnt ungültige `data_class`-Werte und nicht-boolesche `cloud_allowed`-Werte vor jeder Verbindung mit `DATA_CLASS` bzw. `CLOUD_ALLOWED` (`worker_dispatch=not_sent`) ab.
- Das von CK ausgelieferte `worker_execute`-Schema (`advertised_schema`) entfernt `default`/`anyOf` für `data_class`, bewirbt nur das Enum und beschreibt die Auslassung ausdrücklich; der Worker-eigene Schema-Default wird nicht übernommen. `cloud_allowed` bleibt als `false`-Default dokumentiert.
- Die bisherige Replay-Identität bleibt erhalten: Für die interne `order_id`-Ableitung wird eine ausgelassene Klasse weiterhin wie die historisch normalisierte `synthetic`-Klasse behandelt, während die Wire-Order sie auslässt. Ein vor dem Upgrade angelegter Auftrag mit ausgelassener Klasse wird damit weiter als Duplikat erkannt.
- `worker_status`/Ck-Precheck reicht das `order`-Objekt unverändert durch; auch dort wird keine Klasse ergänzt. Die explizite Cloud-Freigabe und die explizite Datenklasse kommen unverändert an Worker MCP.

**Verhalten.** Ohne Datenklasse und `cloud_allowed=false` bleibt ein lokaler Auftrag möglich (Worker normalisiert intern auf `synthetic`, ohne die Klasse als explizit zu markieren). Mit `cloud_allowed=true` und ausgelassener Klasse wird kein Cloud-Auftrag freigegeben: Worker MCP verweigert die Cloud-Route mit seinem expliziten-Klasse-Schutz vor jeder Inferenz; mit expliziter Klasse (`synthetic` oder `approved`) und `cloud_allowed=true` wird der Wert unverändert übertragen. Ein Cloud-Versand bleibt zusätzlich durch die gesperrte Cloud-Route und die Betreiberfreigabe bestimmt.

### P0-4(1) / F8 · Admin-Rechte und Grant-Identität

**Ursache.** Admin-Tools waren nur über die regulären OAuth-Scopes erreichbar: Admin-Read verlangte lediglich `mcp:read`, Admin-Write lediglich `mcp:write` (jeweils zusammen mit Owner-Allowlist und getrenntem Upstream-Token). Die Allowlist verwendete `ck_owner = sha256(json.dumps([sub, client_id]))`; zwei Grants desselben Paares hatten damit identische Operatorrechte, und `tools/list` zeigte allen OAuth-Grants alle Worker-Tools. Ein explizites Admin-Write-Opt-in existierte nicht.

**Korrektur.**

- Neue operator-exklusive OAuth-Scopes `mcp:admin:read` und `mcp:admin:write` in `oauth_server.py`/`listeners.py`. Sie werden nur akzeptiert, wenn der Authorization-Request zusätzlich `mcp:read` verlangt, und erscheinen nur dann auf der Consent-Seite. Sie werden bewusst **nicht** in `oauth-protected-resource`/`oauth-authorization-server` beworben, damit normale ChatGPT-/Codex-Verbindungen sie nicht anfordern.
- Verbindliche Zuordnung `listeners.required_scope(name)`: Admin-Read-Tools (`worker_providers_list`, `worker_config_get`, `worker_usage_get`, `worker_history`) → `mcp:admin:read`; Admin-Write-Tools (`worker_provider_update`, `worker_config_update`) → `mcp:admin:write`; sonstige Write-Tools → `mcp:write`; übrige Tools → `mcp:read`. `worker_execute` bleibt `mcp:write`; `worker_status` bleibt `mcp:read`.
- `tools/list` filtert Admin-Tools: Admin-Read nur mit `mcp:admin:read`, Admin-Write nur mit `mcp:admin:write`. Ein normaler Grant (`mcp:read mcp:write`) sieht 33 der 39 registrierten Tools und unter den Worker-Tools nur `worker_execute` und `worker_status`; Admin-Read-Grant 37, Admin-Write-Grant 35, beide 39.
- Admin-Lesen und -Schreiben bleiben zusätzlich über getrennte Upstream-Token (`WORKER_MCP_ADMIN_READ_TOKEN_FILE` / `WORKER_MCP_ADMIN_WRITE_TOKEN_FILE`), getrennte Operator-Allowlists und getrennte Upstream-Scopes (`worker:admin:read` / `worker:admin:write`) getrennt. Kein Scope und kein Token impliziert das andere.
- **Admin-Schreiben ist standardmäßig deaktiviert:** `worker_admin._admin_write_enabled()` verlangt `WORKER_MCP_ALLOW_ADMIN_WRITE=true` (Default `false`, strikt `true`/`false`). Die Autorisierung wird vor dem Feature-Schalter entschieden (`b5ef943`): Ein nicht allowlisteter Admin-Write-Aufrufer erhält `FORBIDDEN`/`not_sent`, auch wenn der Schalter aus ist; ein **allowlisteter** Admin-Write-Aufruf wird ohne Schalter vor jeder Verbindung mit `NOT_CONFIGURED` und `worker_dispatch=not_sent` abgelehnt, selbst wenn Admin-Write-Scope, Token und Allowlist vorhanden sind. Damit wird der Restgrenze Rechnung getragen, dass der Owner-Digest Grants desselben `(sub, client_id)` nicht unterscheidet.
- Die Autorisierung verwendet ausschließlich verifizierte Identitätsmerkmale: `sub` und `client_id` stammen aus dem signierten, gegen die Token-Zeile geprüften Access-Token; `client_id` ist zusätzlich an die validierte CIMD-Metadatenquelle gebunden. Header wie `X-Client-Id`, `X-OAuth-Client-Id`, `X-Forwarded-Client-Id` oder das `client`-Argument von `worker_history` haben keine Autorisierungswirkung.
- Admin-Read/-Write bleiben auf OAuth beschränkt; Legacy-Bearer und LAN werden weiterhin vor der Tool-Ausführung abgewiesen.

**Bewertung der Grant-Grenze (F8).** Zwei getrennte Grants desselben `(sub, client_id)` (unterschiedliche `jti`, Familien und Access-Tokens) besitzen denselben Owner-Digest. Ihre tatsächliche Autorisierungsgrenze ist die Menge der je Grant ausgestellten Scopes (plus Token, Allowlist und Admin-Write-Schalter):

| Grant | Scopes | Owner-Digest | Admin-Read | Admin-Write |
|---|---|---|---|---|
| normal | `mcp:read mcp:write` | identisch | nein (Scope fehlt) | nein (Scope fehlt) |
| admin read | `mcp:read mcp:admin:read` | identisch | ja (wenn Allowlist + Read-Token) | nein (Scope fehlt) |
| admin write | `mcp:read mcp:admin:write` | identisch | nein (Scope fehlt) | ja (wenn Allowlist + Write-Token + `WORKER_MCP_ALLOW_ADMIN_WRITE=true`) |
| beide | `mcp:read mcp:admin:read mcp:admin:write` | identisch | ja | ja (mit Schalter) |

Tragen zwei Grants desselben Paares beide denselben Admin-Scope, sind sie über Identität und Allowlist nicht unterscheidbar; beide erhalten die entsprechende Berechtigung. Das ist die verbleibende Grenze. Admin-Schreiben ist deshalb standardmäßig deaktiviert; Admin-Read verlangt bereits Scope, Read-Token und Allowlist. Eine sichere Client-Trennung bräuchte einen neuen, hier ausdrücklich nicht eingeführten OAuth-Mechanismus (z. B. grant-/client-spezifische Identität oder getrennte Client-IDs); der zurückgestellte Feature-Branch wurde nicht angefasst.

### P0-4(2) · `worker_dispatch` nach Aufrufbeginn

Auf dem Ausgangsstand `7cf80d5` bereits durch `ece8497` behoben und übernommen: `worker_admin.admin_call` markiert den Dispatch unmittelbar vor dem Aufruf als `possibly_sent`; `UNAVAILABLE`/`TIMEOUT` nach Aufrufbeginn nennen „may have received … do not resend“, generische Fehler vor dem Aufruf bleiben `not_sent`. Die unabhängige Baseline-Probe bestätigte dies; die bestehenden Tests bleiben grün, und der neue Admin-Write-Default-Pfad meldet korrekt `not_sent`. Commit `3e84be1` härtet den Randfall „Transportfehler beim Abbau der Deadline-Kanallisierung“ und ergänzt die ausdrückliche Resend-Warnung auch auf dem Execute-Pfad (siehe Abschnitt „Timeout-Klassifikation und Dispatch-Unsicherheit“).

### P0-4(3) · `worker_status` und `worker_precheck`

CK `worker_status` ist und bleibt der begrenzte Precheck für normale Master-Clients und ruft upstream `worker_precheck` mit dem Precheck-Token (`worker:read`), ohne Operator-Allowlist und ohne Quota-/Monats-/Konfigurationsdaten. Der administrative Worker-`worker_status` wird von CK nicht exponiert. Die Tool-Beschreibungen und die Betriebsdokumentation benennen diese Abbildung sowie die akzeptierten Precheck-`order`-Felder; eine Umbenennung bestehender Tools unterblieb, um ChatGPT-/Codex-Verbindungen nicht zu brechen.

### Timeout-Klassifikation und Dispatch-Unsicherheit

Die E2E-Prüfung mit einer künstlich in die Deadline laufenden Order zeigte einen
Randfall: Der SDK-Transport konnte beim Abbau der Deadline-Kanallisierung
`BrokenResourceError` melden, bevor `asyncio.timeout` den `TimeoutError` an CK
weitergab. CK klassifizierte dies dann als `UNAVAILABLE`/`possibly_sent` statt
`TIMEOUT`/`possibly_sent`; `possibly_sent` und „kein Resend“ blieben korrekt, aber
die Fehlerklasse und die Cooldown-Wirkung unterschieden sich. Commit `3e84be1`
verfolgt nun den `asyncio.timeout`-Scope und ordnet einen Transportfehler, dessen
Deadline nachweislich abgelaufen ist, als `TIMEOUT` mit `possibly_sent` ein (ohne
Cooldown). Zusätzlich warnt der Execute-Pfad bei `UNAVAILABLE` nach Aufrufbeginn
nun ausdrücklich, dass Worker MCP die Order erhalten haben kann und nicht
automatisch erneut gesendet werden darf (analog zum Admin-Pfad). Die Tests
`test_deadline_unwind_error_is_still_a_timeout` und
`test_admin_deadline_unwind_error_is_still_a_timeout` decken den Randfall ab; ein
echter Verbindungsabbruch nach Aufrufbeginn bleibt `UNAVAILABLE`/`possibly_sent`
mit Cooldown und Warnung.

### Gateway-Verträge (neun Tool-Namen)

Die tatsächliche Kompatibilität wurde gegen das aktuelle Worker-Binary `46d19aa` (Mock-Provider, lokaler Loopback-Stub, keine Cloud-/Qoder-Aktivierung, keine externe Inferenz) und über den tatsächlichen MCP-Transport geprüft. Ergebnisse:

- **`worker_execute`**: Worker akzeptiert die CK-Order ohne Zusatzfelder (`additionalProperties:false`); `data_class` ausgelassen wird bei lokalen Routen akzeptiert und intern als `synthetic` (nicht explizit) gebucht. Erfolgs- und Fehlerantworten werden unverändert in `{"ok": …, "worker": …}` weitergegeben; `status:error` bleibt Fehler, `result_status`/`finish_reason`/`usage` bleiben erhalten. Timeout des Workers erscheint als Worker-Fehler mit `status:error`; ein CK-Deadline-Abbruch erscheint als `TIMEOUT` mit `possibly_sent`.
- **`worker_precheck`/`worker_status`**: CK `worker_status` reicht `{}` oder `{"order": …}` unverändert an Worker `worker_precheck`; Antwort (`status`, `routes`, `limits`, optional `order`) wird als `{"ok": true, "worker": …}` durchgereicht. Precheck verlangt `worker:read`; ein Execute- oder Admin-Token als Precheck-Token liefert `FORBIDDEN` mit `worker_dispatch=sent`.
- **`worker_providers_list`**: nur aktive Routen der Worker-Laufzeit; deaktivierte konfigurierte Routen erscheinen in `worker_config_get`. CK-Beschreibung entsprechend korrigiert.
- **`worker_config_get`**: vollständige Konfiguration ohne Secrets; `routes: null` im Single-Provider-Modus; Durchreichen unverändert.
- **`worker_config_update`**: Erfolg (`status`, `config_revision`, `attempt_id`, `persisted`, `applied`, `changes`) und strukturierte Fehler (`INVALID_FIELD`, `RESTART_REQUIRED_FIELD` mit `fields`, `OPERATOR_RELEASE_REQUIRED` mit `gated`, `INVALID_ARGUMENTS`, `CANCELLED`, `AUDIT_FAILED`) werden über `_as_error` korrekt als `code/detail/fields/gated` mit `worker_dispatch=sent` weitergegeben. Beschreibung präzisiert: Profilqualität nur im Single-Provider-Modus; Routenqualität ist ein Routenfeld.
- **`worker_provider_update`**: im Routenmodus funktionsfähig (u. a. Priorität/Qualität/Override-Entfernung verifiziert); im Single-Provider-Modus erwartungsgemäß `INVALID_FIELD`. Beschreibung um den Routenmodus-Hinweis ergänzt.
- **`worker_usage_get`**: gültige RFC3339-Fenster funktionieren; Antwort nutzt die PascalCase-Struktur des Workers (`From`, `To`, `Orders`, `ByDataClass`, `Providers`, `Clients`, …) und wird unverändert durchgereicht. Ungültige Datumswerte werden vom Worker abgelehnt und als `ADMIN_ERROR`/`sent` normalisiert.
- **`worker_history`**: Filter (`limit` 1–100, `request_id`, `client`, `status`, `include_result`) funktionieren; `status=in_progress` und `duration_ms: null` für offene/gehaltene Versuche werden ohne Scanfehler durchgereicht; nach Abschluss erscheint eine numerische Dauer. Listen tragen nie Ergebnis-Text; `request_id` + `include_result` liefert die gespeicherte Ausführungsantwort als JSON-String (`{"status":"ok","result":…}`), aus dem das Ergebnis zu extrahieren ist. Beschreibung um Statuswerte, nullable `duration_ms`, Timeout→`unresolved` und die Bedeutung der zurückgegebenen `request_id` ergänzt.
- **Berechtigungen/Timeouts**: Worker-Scopes (`worker:execute`, `worker:read`, `worker:admin:read`, `worker:admin:write`) sind unabhängig; CK mappt sie korrekt auf die drei Token-Dateien. `WORKER_MCP_DEADLINE_SECONDS` dominiert den Gesamtaufruf; `timeout_ms` wird aus Worker-Discovery/Env begrenzt und übertragen. Deadline-Ablauf wird als `TIMEOUT`/`possibly_sent` klassifiziert; ein Verbindungsabbruch nach Aufrufbeginn als `UNAVAILABLE`/`possibly_sent` mit Warnung und Cooldown; vor Aufrufbeginn als `not_sent`.

Die vollständige Beobachtungsmatrix der unabhängigen Worker-Prüfung ist in Abschnitt 7 zusammengefasst; die daraus abgeleiteten Restgrenzen stehen in Abschnitt 9.

## 4 · Autorisierungsmatrix

### 4.1 Prinzipale, Scopes und Tools

| Prinzipal / Grant | OAuth-Scopes | Owner-Allowlist | Upstream-Token | Admin-Write-Schalter | `worker_execute` | `worker_status` (Precheck) | Admin-Read (4 Tools) | Admin-Write (2 Tools) | Worker-Tools in `tools/list` |
|---|---|---|---|---|---|---|---|---|---|
| LAN-Listener (ohne Auth) | — | — | — | — | abgewiesen (versteckt) | abgewiesen (versteckt) | abgewiesen (versteckt) | abgewiesen (versteckt) | keine (29 Tools) |
| External Legacy-Bearer | wie `mcp:read` behandelt | kein `ck_owner` | — | — | abgewiesen | abgewiesen | abgewiesen | abgewiesen | keine (29 Tools) |
| Normaler Master-Grant (ChatGPT/Codex) | `mcp:read mcp:write` (+ `offline_access`) | ohne Adminbedeutung | Exec-Token / Precheck-Token | ohne Bedeutung | ja (wenn Exec-Token) | ja (wenn Precheck-Token; kein Allowlist) | nein: `mcp:admin:read scope is required` | nein: `mcp:admin:write scope is required` | nur `worker_execute`, `worker_status` (33 Tools) |
| Admin-Read-Grant | `mcp:read mcp:admin:read` (+ `offline_access`) | `WORKER_MCP_ADMIN_READ_OPERATORS` | Read-Token (`worker:admin:read`) | ohne Bedeutung | nein (kein `mcp:write`) | ja (`mcp:read`) | ja, wenn Allowlist + Token | nein (Scope fehlt) | Admin-Read, `worker_execute`, `worker_status` (37 Tools) |
| Admin-Write-Grant | `mcp:read mcp:admin:write` (+ `offline_access`) | `WORKER_MCP_ADMIN_WRITE_OPERATORS` | Write-Token (`worker:admin:write`) | `true` nötig | nein (kein `mcp:write`) | ja (`mcp:read`) | nein (Scope fehlt) | ja, wenn Allowlist + Token + Schalter | Admin-Write, `worker_execute`, `worker_status` (35 Tools) |
| Admin-Read+Write-Grant | `mcp:read mcp:admin:read mcp:admin:write` | beide Allowlists | beide Tokens | `true` für Write | nein (kein `mcp:write`) | ja | ja (wenn Allowlist + Token) | ja (wenn Allowlist + Token + Schalter) | alle 8 Worker-Tools (39 Tools) |
| Gleiches `(sub, client_id)` mit anderem Scope | siehe oben | identischer Digest | wie oben | wie oben | Scope-bestimmt | `mcp:read` | nur mit `mcp:admin:read` | nur mit `mcp:admin:write` + Schalter | scope-gefiltert |
| Anderer `client_id` (Admin-Scope) | `mcp:read mcp:admin:read` | anderer Digest; nicht gelistet | Read-Token | — | nein | ja | nein: `FORBIDDEN` | nein | Admin-Read sichtbar, Aufruf `FORBIDDEN` |
| Gleiches Paar, beide Grants mit Admin-Write-Scope | `mcp:read mcp:admin:write` | identischer Digest | Write-Token | `true` nötig | nein | ja | nein | beide ja (Restgrenze) | Admin-Write sichtbar |

### 4.2 Tool → Pflicht-Scope → Upstream

| Gateway-Tool | Pflicht-Scope | Upstream-Tool | Upstream-Token / Scope | Zusätzliche Gates |
|---|---|---|---|---|
| `worker_execute` | `mcp:write` | `worker_execute` | Exec-Token / `worker:execute` | URL/Token konfiguriert; Budgets; `data_class`/`cloud_allowed` unverändert |
| `worker_status` | `mcp:read` | `worker_precheck` | Precheck-Token / `worker:read` | OAuth-Identität; keine Allowlist |
| `worker_providers_list` | `mcp:admin:read` | `worker_providers_list` | Read-Token / `worker:admin:read` | Read-Allowlist |
| `worker_config_get` | `mcp:admin:read` | `worker_config_get` | Read-Token / `worker:admin:read` | Read-Allowlist |
| `worker_usage_get` | `mcp:admin:read` | `worker_usage_get` | Read-Token / `worker:admin:read` | Read-Allowlist |
| `worker_history` | `mcp:admin:read` | `worker_history` | Read-Token / `worker:admin:read` | Read-Allowlist |
| `worker_provider_update` | `mcp:admin:write` | `worker_provider_update` | Write-Token / `worker:admin:write` | Write-Allowlist + `WORKER_MCP_ALLOW_ADMIN_WRITE=true` |
| `worker_config_update` | `mcp:admin:write` | `worker_config_update` | Write-Token / `worker:admin:write` | Write-Allowlist + `WORKER_MCP_ALLOW_ADMIN_WRITE=true` |

`worker_execute` und `worker_status` sind die einzigen Worker-Tools für normale Master-Clients. Admin-Scopes werden nur zusammen mit `mcp:read` akzeptiert und nicht in den OAuth-Metadaten veröffentlicht. Der unauthentifizierte LAN-Listener und Legacy-Bearer bleiben unverändert gesperrt; die LAN-Transport-/Host-/Origin-Grenzen wurden nicht angefasst.

### 4.3 Identität und Grant-Grenze

- **Verifiziert:** `sub` (muss der konfigurierten OAuth-Benutzerkennung und der Token-Zeile entsprechen), `client_id` (muss der Token-Zeile und der validierten CIMD-Metadatenquelle entsprechen), `jti`, Scope, Aussteller, Audience, Ablauf, Signatur, Widerruf.
- **Nicht autorisierungsrelevant:** frei übermittelte Header (`X-Client-Id`, `X-OAuth-Client-Id`, `X-Forwarded-Client-Id` u. a.), Tool-Argumente (z. B. `client` in `worker_history`), Request-Host/Forwarded-Header für OAuth-URLs.
- **Owner-Digest:** `sha256(json.dumps([sub, client_id]))`. Er identifiziert das Paar, nicht den einzelnen Grant. Die tatsächliche Autorisierungsgrenze ist die pro Grant ausgestellte Scope-Menge; Refresh kann Scopes nicht erweitern, sondern nur die ursprüngliche Menge beibehalten oder verkleinern.
- **Restgrenze:** Zwei Grants desselben Paares mit identischem Admin-Scope sind nicht unterscheidbar. Admin-Schreiben ist deshalb standardmäßig deaktiviert; Admin-Lesen verlangt zusätzlich Scope, Token und Allowlist. Reale ChatGPT-/Codex-Identitäten sind lokal nicht nachweisbar (Abschnitt 9).

## 5 · RED-Nachweise auf dem unveränderten Ausgangsstand `7cf80d5`

Die Gegenproben wurden von einer unabhängigen Prüfung in einem sauberen Klon von `7cf80d5` (LF, isolierte OAuth-Metadaten, Fake-Upstreams, keine Netz-/Worker-/Inferenzaufrufe) reproduziert. Artefakte: `tests/test_apd_red_baseline.py` (nur im Klon), `APD_RED_BASELINE_REPORT.md`.

| Probe | Ergebnis auf `7cf80d5` |
|---|---|
| `worker_execute`, `cloud_allowed=true`, `data_class` ausgelassen | Upstream-Order enthält `"data_class":"synthetic"`; bytegleich inklusive `request_id` zur expliziten `synthetic`-Order; `tools/list` bewirbt `default:"synthetic"` |
| `worker_execute`, `cloud_allowed=false`, `data_class` ausgelassen | Upstream-Order enthält ebenfalls `"data_class":"synthetic"` |
| Zwei getrennte Grants desselben `(sub, client_id)` | unterschiedliche `jti`/Familien/Tokens, aber identischer Owner-Digest `e791296a…`; `mcp:read`-Grant erreicht Admin-Read; `mcp:read mcp:write`-Grant erreicht Admin-Write; Audit nur `actor=e791296ab89d` |
| Fremder `client_id` mit gültigem Grant | `FORBIDDEN` mangels Allowlist; kein Upstream-Aufruf; zeigt, dass die Owner-Allowlist die einzige zusätzliche Grenze neben regulärem Scope war |
| Admin-Scopes auf `7cf80d5` | `mcp:admin:read`/`mcp:admin:write` unbekannt; Authorize endet mit `invalid_scope`; `tools/list` zeigte Admin-Tools jedem OAuth-Grant |
| P0-4(2) generischer Fehler nach Aufrufbeginn | auf `7cf80d5` bereits `possibly_sent`/`UNAVAILABLE` (durch `ece8497`); nicht mehr RED |
| LAN / Legacy | alle 8 Worker-Tools serverseitig abgewiesen; keine Worker-Tools in `tools/list`; keine Upstream-Aufrufe |

## 6 · GREEN-Nachweise auf `deb59f5`

### 6.1 Committete Regressionstests

Gezielt hinzugekommen bzw. erweitert:

- **P0-2:** `test_omitted_data_class_is_not_fabricated_and_keeps_the_legacy_identity`, `test_explicit_data_class_and_cloud_consent_reach_the_worker_unmodified` (synthetic/approved), `test_invalid_cloud_consent_is_refused_before_any_connection` (5 Fälle), `test_advertised_schema_never_defaults_an_explicit_data_class`, `test_precheck_forwards_cloud_fields_unmodified`.
- **P0-4/F8:** `test_admin_tools_are_hidden_on_lan_and_scoped` (33/37/35/39 Tools, Scope-Zuordnung), `test_public_admin_write_tool_requires_admin_write_scope`, `test_normal_oauth_grant_cannot_reach_admin_tools`, `test_admin_scopes_separate_read_and_write_and_bound_same_pair_grants`, `test_admin_write_is_disabled_by_default_even_for_an_admin_write_grant`, `test_admin_write_flag_is_strict`, `test_admin_allowlist_still_required_for_admin_scoped_grants`, `test_admin_authorization_uses_verified_identity_not_client_supplied_values`, `test_admin_scopes_are_operator_only_and_require_the_base_read_scope`, `test_admin_scopes_survive_refresh_without_expansion`.
- **Gateway-Kompatibilität:** `test_structured_update_fields_and_history_null_pass_through`, `test_precheck_forwards_cloud_fields_unmodified`; bestehende Update-/Fehler-/Timeout-Tests bleiben grün.
- **LAN/Legacy:** bestehende `test_unprivileged_calls_stop_before_tool_dispatch`, `test_admin_tools_are_hidden_on_lan_and_scoped`, `test_network.py` bleiben grün.

Vollständige CK-Regression im qualifizierten Arbeitsstand:

- `python -m pytest -q` → **685 passed, 3 skipped** auf dem sauberen Stand `deb59f5` (Baseline `7cf80d5`: 662 passed, 3 skipped; +23 Tests/Erweiterungen). Die drei Skips sind plattformbedingt (zwei POSIX-Rechte-Tests und ein Symlink-Test auf Windows).
- `git diff --check` → Exit 0; alle geänderten Dateien gültiges UTF-8; committete Blobs mit LF.
- Docker-Integration: Aus dem finalen Stand `deb59f5` wurde das Image `ck-apd:local` (`sha256:863bf87edde650107489209ebe5a6a9ba5233f04fff071e806ee825ee5aa45a4`) gebaut; der eigenständige Loopback-Smoke bestand **26/26 Prüfungen** — Container-Healthcheck/`healthy`, LAN-Listener (29 Tools, Worker versteckt/abgewiesen, Read-Tool OK), External-401, Legacy-29-Tools/Worker-Abweisung, OAuth-Metadaten ohne Admin-Scopes, vollständiger OAuth-Authorize/Token-Flow über echte Sockets, Normal-Grant 33 Tools, Admin-Read 37, Admin-Write 35, Scope-Trennungen, Admin-Read mit Allowlist, Fremdclient `FORBIDDEN`, Admin-Write standardmäßig `NOT_CONFIGURED`/`not_sent`, Admin-Write mit `WORKER_MCP_ALLOW_ADMIN_WRITE=true` freigeschaltet. Der Worker war im Docker-Smoke absichtlich nicht erreichbar (`UNREACHABLE`), um die Autorisierungsgrenzen isoliert zu prüfen; die echte Worker-Kompatibilität belegen die Host-E2E- und Worker-Prüfungen. Die unabhängige Gegenprüfung bestätigte die inhaltliche Übereinstimmung der 15 App-Dateien im Image mit `deb59f5` und wiederholte den Smoke mit **26/26**; wie in Phase 5c (F2) enthalten die Image-Dateien CRLF aus dem Windows-Arbeitsbaum (inhaltlich äquivalent zu den LF-Git-Blobs; Reproduzierbarkeit aus Git-Blobs bleibt Deployment-Thema).

### 6.2 Tatsächlicher MCP-Transport mit aktuellem Worker (E2E)

Die unabhängige E2E-Qualifikation lief in einem isolierten Loopback-Aufbau mit
**echtem CK-Server** (sauberer Klon `deb59f5`, echte Sockets `127.0.0.1:8000/8001`),
**echtem Worker-Binary** (`46d19aa`, Loopback `127.0.0.1:18081`), transparentem
Loopback-Wiretap, gecachten CIMD-Metadaten für zwei synthetische Clients und einem
OpenRouter-kompatiblen **Loopback-Stub** für die Cloud-Route. Kein externes Netz,
keine echten Zugangsdaten, keine kostenpflichtige Inferenz
(`external_paid_inference=0`, `cloud_stub_inference_posts=3`). Ergebnis:
**150/150 Prüfungen bestanden** über die Matrizen A–L auf dem festen Stand; die
Baseline-Gegenprobe auf `7cf80d5` reproduzierte den erwarteten RED-Fall. Der
Timeout-Randfall wurde nach `3e84be1` in einem fokussierten Lauf 4/4 als
`TIMEOUT`/`possibly_sent` bestätigt; der frühere Lauf auf `68b4707` lieferte einmal
`UNAVAILABLE`/`BrokenResourceError`/`possibly_sent` (gleiche Unsicherheitsklasse,
kein Resend), was die Härtung auslöste.

| Matrix | Gegenstand | Ergebnis |
|---|---|---|
| A | Normaler Master-OAuth-Grant (`mcp:read mcp:write offline_access`) | **15/15**: Discovery zeigt nur `worker_execute` + `worker_status`; Execute gegen echten Mock-Worker erfolgreich; Precheck erfolgreich; alle sechs Admin-Aufrufe mit `mcp:admin:read`/`mcp:admin:write` abgewiesen und ohne Worker-Aufruf; Worker-Order-Zähler bleibt 1 |
| B | Identische Client-Identität (drei getrennte Grants desselben `sub`+`client_id`) | **26/26**: alle drei Grants tragen denselben Owner-Digest; Admin-Read erreicht echten Worker (Provider, Config, Usage, History) nur mit Read-Token; Admin-Read kann nicht schreiben, Admin-Write nicht lesen; strukturierte Fehler (`INVALID_FIELD`, `OPERATOR_RELEASE_REQUIRED`, `RESTART_REQUIRED_FIELD`) und Freigabe-Erfolg passen; Audit-Zeilen je Write; keine Cross-Scope-Worker-Aufrufe |
| C | Andere Client-Identität (admin-gescopet, nicht allowlistet) | **11/11**: Admin-Tools sichtbar, aber Admin-Read/-Write `FORBIDDEN` (mit deaktiviertem wie aktiviertem Write-Schalter), kein Worker-Aufruf; Owner-Digest verschieden; Worker-Zustand unverändert |
| D | Admin-Write standardmäßig aus, dann explizit freigeschaltet | **11/11**: ohne `WORKER_MCP_ALLOW_ADMIN_WRITE` liefern `worker_config_update`/`worker_provider_update` trotz Scope, Token und Allowlist `NOT_CONFIGURED`/`not_sent`; kein Worker-Aufruf, keine Zustandsänderung; mit `true` wird ein harmloser Patch angewandt und im Worker sichtbar |
| E | Cloud-Autorisierung/Datenklasse mit echter Cloud-Route (Single-Provider-OpenRouter gegen Loopback-Stub) | **14/14**: ausgelassene `data_class` + `cloud_allowed=true` wird als Auslassung übertragen; Worker lehnt mit `DATA_CLASS_BLOCKED`/`attempts=0`/`provider_dispatch=not_sent` vor jeder Inferenz ab (kein Stub-POST). Explizites `synthetic`/`approved` + `cloud_allowed=true` wählt die Cloud-Route und erreicht den Stub genau einmal je Auftrag; `data_class`/`cloud_allowed` stehen unverändert im Worker-Ledger; `cloud_allowed=false` + explizites `synthetic` wird mit `CLOUD_NOT_ALLOWED` abgelehnt; Precheck `{cloud_allowed:true}` (ohne Klasse) meldet `data_class_not_explicit`/ineligible, mit expliziter Klasse eligible/selected. |
| E-baseline | Baseline-Kontrast `7cf80d5` (erwartetes RED) | **3/3**: Baseline füllt bei ausgelassener Klasse `data_class="synthetic"` ein; der Loopback-Cloud-Stub erhält genau einen POST; Ledger zeigt `data_class=synthetic`/`cloud_allowed=true`. Damit ist der entfernte P0-2-Defekt unabhängig als RED/GREEN-Kontrast belegt. |
| F | Ausführungs-/Precheck-Rechte und Worker-seitige Scope-Durchsetzung | **16/16**: `worker_status` (Precheck-Token) funktioniert für normale Grants auch ohne Operator-Allowlist; Admin-Read kann nicht ausführen (`mcp:write` fehlt); direkte Worker-Scopes (`worker:execute`, `worker:read`, `worker:admin:read`, `worker:admin:write`) sind unabhängig und werden durchgesetzt; Admin ohne Allowlist `NOT_CONFIGURED` |
| G | Legacy-Bearer | **9/9**: keine Worker-Tools in Discovery; normales Read-Tool funktioniert; alle Worker-/Admin-Aufrufe mit „authenticated OAuth listener“ abgewiesen, kein Worker-Aufruf |
| H | LAN-Listener und Health | **11/11**: LAN ohne Auth, 29 Tools, Worker-Tools versteckt und abgewiesen, Read-Tool OK, `/healthz` 200; extern `/healthz` 404, ohne Bearer 401 mit korrekter `WWW-Authenticate`-Challenge |
| I | Worker-Verträge durch CK; In-Flight-History; nullable `duration_ms` | **10/10**: alle acht CK-Worker-Tools gegen echten Worker; `worker_history` mit `status=in_progress` liefert während eines laufenden Mock-Auftrags `duration_ms:null` ohne Scanfehler, danach numerische Dauer; Listen ohne Ergebnis-JSON; `request_id`+`include_result` liefert die gespeicherte Ausführungsantwort als JSON-String, aus dem das Ergebnis extrahiert wird; `worker_usage_get`/`worker_config_get`/Update-Antworten passen |
| J | Timeout-/Gateway-Klassifikation ohne Resend | **5/5**: `timeout_ms=15000` bei Deadline 8 s wird lokal als `TIMEOUT_LIMIT`/`not_sent` (Maximum 6000) abgelehnt; mit `timeout_ms=6000`, Worker-Delay 20 s und 3 s Loopback-Latenz läuft der Auftrag in die CK-Deadline: `TIMEOUT`/`possibly_sent` nach 8,2 s, kein Cooldown, `worker_status` danach OK; Worker-History zeigt genau einen Auftrag/einen Versuch (`unresolved`, `held`, `PROVIDER_CANCELLED`, `duration_ms=4973`), genau einen Wire-Execute-Aufruf, keine Order-Wiederholung; `notifications/cancelled` 0–1× (Abbruchsignal, kein Resend) |
| K | Refresh/Revoke/Scope-Grenze | **14/14**: Admin-Read-Scope überlebt Refresh; normaler Grant kann per Refresh nicht zu Admin erweitert werden; normaler Refresh bleibt nicht-admin und nutzbar; OAuth-Metadaten bewerben keine Admin-Scopes; Widerruf trennt Grants |
| L | Worker nicht verfügbar / Verbindungsverlust | **5/5**: vor dem Aufruf (Worker gestoppt) `UNAVAILABLE`/`not_sent` (korrekt, weil kein Aufruf begann), Cooldown und zweiter Aufruf `not_sent`; Verbindungsverlust nach Aufrufbeginn `UNAVAILABLE`/`possibly_sent`, Cooldown, kein Resend/keine Order |

Artefakte: `runs/final-deb59f5/APD_E2E_REPORT.md`, `evidence.json` (150 Prüfungen),
`meta.json`, Wiretap-/Worker-Logs und `ck-fixed`/`ck-baseline`/`worker-src`-Klonverzeichnisse
unter `C:\Users\ccckk\AppData\Local\Temp\apd-e2e`. Der Lauf wurde gegen saubere Klone der
Commits `deb59f5` (CK) und `46d19aa` (Worker) ausgeführt; Ports und Prozesse wurden
danach freigegeben, beide Repositories blieben unverändert. Zählwerte: Mock-Worker
5 Orders/5 Attempts (4 completed, 1 unresolved), Cloud-Worker 3 Orders/3 Attempts
(2 feste Cloud-Aufträge + 1 Baseline-Kontrast), Loopback-Stub 4 Key-Gets/3 Chat-Posts,
**0 externe/bezahlte Inferenz**.

**Worker-seitige Beobachtung (kein AP-D-Defekt):** In der Single-Provider-OpenRouter-Konfiguration meldet `worker_precheck` korrekt `cloud=true`, während die Worker-Admin-Sichten `worker_status`/`worker_providers_list` `cloud=false` melden (Ursache `routeCloud` ohne `cfg.Routes`-Eintrag). Die Durchsetzung selbst ist korrekt (die Cloud-Ablehnung/Annahme oben belegt sie); der Anzeigefehler gehört zur Worker-Seite (vgl. W-P2-3) und wurde nicht im CK-Repo behandelt.

**Nicht durch E2E abgedeckt:** echte NAS-/Reverse-Proxy-/TLS-Umgebung, echte ChatGPT-/Codex-Clients und echte Cloud-/Qoder-Infrastruktur; diese bleiben Deployment-Abnahme (Abschnitt 9.1).

### 6.3 Worker-Vertragsprüfung (aktuelles Worker-Binary `46d19aa`)

Die unabhängige Worker-Prüfung baute `worker-mcp.exe` aus `46d19aa` und prüfte die neun Tool-Namen über echten MCP-Transport gegen Loopback-Worker (Mock-Provider; lokaler OpenAI-kompatibler Stub; Routenmodus; keine externen Netze, keine Cloud-/Qoder-Aktivierung). Zentrale Befunde:

- **Scopes:** `worker:execute`, `worker:read`, `worker:admin:read`, `worker:admin:write` sind unabhängig; Admin-Write ist blind für Reads; Execute/Read/Admin-Tokens mit falschem Scope liefern `FORBIDDEN` (Admin/Precheck) bzw. `UNAUTHORIZED` (Execute-Envelope).
- **Antwortformen:** `worker_execute` (`status/result/result_status/finish_reason/provider_dispatch/usage/attempts/request_id/…`), `worker_precheck` (`status/routes/limits/order`), `worker_providers_list` (`status/providers`), `worker_config_get` (ohne `status`), `worker_config_update`/`worker_provider_update` (`status/config_revision/attempt_id/persisted/applied/changes`), `worker_usage_get` (PascalCase, `Providers`/`Clients` ggf. `null`), `worker_history` (`status/orders`, `duration_ms` immer vorhanden, nullable). CK reicht diese Formen unverändert durch; `_as_error` normalisiert die beobachteten Fehlerformen.
- **Fehler:** Update-Fehler tragen `code/detail/fields?/gated?`; unstrukturierte Admin-Fehler `{"error": …}`; CK`ADMIN_ERROR`/Pass-through funktioniert; Worker lehnt unbekannte Execute-Felder (`additionalProperties:false`) ab, CK sendet keine solchen Felder.
- **Nullable History:** In-flight `worker_history` (status `in_progress`/`sent`) liefert `duration_ms:null`; nach Abschluss numerische Dauer. Über CK `admin_call` beobachtet: `{"ok":true,"worker":{"orders":[…,"duration_ms":null…]}}`, danach `completed` mit Dauer.
- **Timeouts:** Worker-Timeout (`PROVIDER_TIMEOUT`, `attempts:1`, `provider_dispatch:possibly_sent`, `uncertainties`), History `unresolved`/`held`; CK-Deadline-Abbruch über echten Transport als `TIMEOUT`/`possibly_sent`.
- **Datenklasse:** CK-Order ohne `data_class` wird vom lokalen Worker akzeptiert und intern als `synthetic` gebucht (nicht explizit); explizite Klassen werden akzeptiert. Echte externe Cloud-Routen wurden nicht aktiviert; die Loopback-Cloud-Route ist in Abschnitt 6.2 belegt, und Worker-Code (`policy.go`, `pool.go`) verlangt `DataClassExplicit` für Cloud-Routen.

## 7 · Unabhängige Gegenproben und Gegenprüfungen

### 7.1 Unabhängige RED-Baseline auf `7cf80d5`

Eine von der Implementierung getrennte Prüfung reproduzierte in einem sauberen Klon
von `7cf80d5` (LF, isolierte OAuth-Metadaten, Fake-Upstreams, kein Netz/Worker/Inferenz)
**5/5** Proben: P0-2 (ausgelassene `data_class` + `cloud_allowed=true` → Upstream-Order
mit explizitem `"data_class":"synthetic"`, bytegleich inkl. `request_id` zur expliziten
Order; Schema-Default `synthetic`), P0-4(1)/F8 (zwei getrennte Grants desselben
`(sub, client_id)` mit identischem Digest `e791296a…`; `mcp:read` erreicht Admin-Read,
`mcp:write` erreicht Admin-Write; Fremdclient nur durch Allowlist `FORBIDDEN`; Audit
`actor=e791296ab89d` grant-blind; Admin-Scopes unbekannt/`invalid_scope`), P0-4(2)
(auf `7cf80d5` bereits behoben), LAN/Legacy (alle 8 Worker-Tools abgewiesen, 0
Upstream-Aufrufe). Bericht: `C:\Users\ccckk\AppData\Local\Temp\apd-red\APD_RED_BASELINE_REPORT.md`;
Probe `tests/test_apd_red_baseline.py` nur im Klon.

### 7.2 Unabhängige Worker-Vertragsprüfung (`46d19aa`)

Eine unabhängige Prüfung baute das Worker-Binary aus `46d19aa` (SHA-256
`3cd8d77d…`, Version `dev+46d19aa…`) und prüfte die neun Tool-Namen über echten
MCP-Transport gegen Loopback-Worker (Mock-Provider, Routenmodus mit lokalem
OpenAI-kompatiblem Stub, keine Cloud-/Qoder-Aktivierung, keine externen Netze). Ergebnis:
**keine blockierende Wire-/Schema-Inkompatibilität**; die CK-Aufrufe erreichten den
Worker mit gültigen Argumenten und erhielten die erwarteten Hüllen. Die vollständige
Matrix (Tool → Pflicht-Scope → Request → Erfolgsform → Fehlerform → CK-Hinweis) liegt
im Bericht `C:\Users\ccckk\AppData\Local\Temp\apd-worker` (Probe-/Rohartefakte
`probe*.py`, `raw-probe-*.json`, `ck-probe-*.json`). Wichtigste Beobachtungen:

- Alle Worker-Scopes sind unabhängig; Admin-Write ist blind für Reads; Execute-Token
  kann kein Precheck/Admin; Precheck-Token kein Admin; CK-Mapping und Token-Trennung
  passen.
- Erfolgs-/Fehlerformen (inkl. `code/detail/fields/gated`, `{"error":…}`,
  `ADMIN_ERROR`-Normalisierung) und `additionalProperties:false` bei `worker_execute`
  passen zu CK.
- `duration_ms:null` in-flight und numerische Dauer nach Abschluss werden über CK
  korrekt durchgereicht; `result` ist die gespeicherte Ausführungsantwort als
  JSON-String.
- Als **praktisches Restrisiko** wurde die Budget-Auslassung identifiziert: CK übernimmt
  den globalen Worker-Default; liegt der Profil-Default über dem bestätigten Limit
  einer einzelnen Route, kann eine ausgelassene Budgetangabe `NO_ELIGIBLE_MODEL`
  auslösen (explizite Budgets vermeiden das). Weitere nicht-blockierende Punkte:
  Precheck-/Execute-Parameterasymmetrie, `worker_providers_list` ohne deaktivierte
  Routen, PascalCase in `worker_usage_get`, `worker_provider_update` nur im Routenmodus,
  hartkodierte Task-/Kontextmaxima. Alle sind in Abschnitt 9 dokumentiert; die
  Tool-Beschreibungen in CK wurden für Provider-Inventar, History, Precheck-Felder und
  Routen-/Single-Provider-Modus präzisiert.

### 7.3 Unabhängige E2E-Qualifikation (echte Sockets)

Der unter Abschnitt 6.2 beschriebene Lauf `final-deb59f5` (150/150) wurde von einer
unabhängigen E2E-Prüfung gegen saubere Klone `deb59f5` (CK) und `46d19aa` (Worker)
ausgeführt. Die Baseline-Gegenprobe auf `7cf80d5` reproduzierte den erwarteten RED-Fall
(fabrizierte `data_class=synthetic`, Cloud-Stub erhielt einen POST). Die
Timeout-Klassifikation nach `3e84be1` wurde in einem fokussierten Lauf 4/4 als
`TIMEOUT`/`possibly_sent` bestätigt; der frühere Flake (`UNAVAILABLE`/BrokenResourceError
bei Deadline-Abbau) ist im Bericht als beobachtet und behoben dokumentiert.

### 7.4 Unabhängige GREEN-Gegenprüfung (Autorisierung/P0-2/P0-4/F8)

Eine zweite unabhängige Prüfung (mit eigener RED-Baseline-Historie) prüfte `deb59f5` in
einem isolierten Klon:

- **Eigene Probe:** 15/15 unabhängige Proben (P0-2-Omission/Explizitheit/Schema/
  Legacy-Identität/ungültige Eingaben; Discovery 33/37/35/39; Scope- und
  Identitätsmatrix inkl. Spoofing-Header/-Argumente; Admin-Write-Reihenfolge
  `b5ef943`; Refresh/Expansion; P0-4(2)/(3); LAN/Legacy) bestanden. Worker-Strict-
  Upstream-Gegenprobe `go test ./internal/execute -run TestCloudBoundaryUsesSelectedProviderNotProfileFlag`
  bestand inkl. `without_explicit_data_class`.
- **CK-Suite im Klon:** `685 passed, 3 skipped`; gezielte Worker-/Auth-Tests
  `226 passed, 3 skipped`; `git diff --check` sauber; UTF-8/LF; keine Secrets; Diffs
  auf `worker_*`, `listeners.py`, `oauth_server.py`, `server.py` und Doku begrenzt;
  Feature-Branch nicht Vorfahr.
- **Urteil: GO für AP D** mit einem **LOW**-Befund und einer **INFO**-Beobachtung:
  - **F1 (LOW, nicht blockierend):** Über den MCP-Transport coercet Pydantic
    nicht-boolesche, aber coercible `cloud_allowed`-Werte (`"true"`, `1`, `"yes"`, …)
    zu bool, bevor `worker_execute` sie sieht; die direkte Gateway-Funktion lehnt sie
    ab. Kein Consent-Bypass: Auslassung/`false` wird nie `true`, keine Klasse wird
    erfunden, Worker verlangt weiterhin explizite `data_class` für Cloud-Routen. Als
    LOW-/Restgrenze dokumentiert (Abschnitt 9).
  - **O1 (INFO):** Refresh mit Scope-Verengung kann ein inertes Token mit Admin-Scope
    ohne `mcp:read` ausstellen; der Transport weist es mit 403 `insufficient_scope` ab.
    Keine Expansion, kein Admin-Zugriff; als Beobachtung dokumentiert.
  - **D1 (Deployment-Abhängigkeit):** Die strikte Cloud-Semantik kommt vom Worker
    `46d19aa`; Worker muss vor CK ausgerollt werden, Cloud bleibt gesperrt.
- Bericht: `C:\Users\ccckk\AppData\Local\Temp\apd-red\APD_GREEN_COUNTER_REVIEW_REPORT.md`.

### 7.5 Unabhängige adversariale Gesamt-Gegenprüfung

Eine frische, nicht an der Implementierung beteiligte Gegenprüfung untersuchte
`deb59f5` in eigenen Klonen und baute das Worker-Binary erneut aus `46d19aa`:

- **Eigene MCP-Transport-Proben:** 10/10 bestanden (P0-2-Omission/Explizitheit/Schema;
  Discovery 33/37/35/39; Scope-Trennung; gleiches `(sub, client_id)` mit
  Scope-Grenze; Fremdclient `FORBIDDEN` inkl. Spoofing; Allowlist/Flag fail-closed;
  Consent-/Token-Tampering ohne Admin-Eskalation; Refresh ohne Expansion; `b5ef943`-
  Reihenfolge; P0-4(2); LAN/Legacy).
- **Echte Worker-Kette:** 68/68 Prüfungen mit realem Worker, echtem CK-MCP-Transport,
  Loopback-OpenRouter-Stub und 3-s-Latenz-Proxy: Cloud-Omission → `DATA_CLASS_BLOCKED`/
  `attempts=0`/0 Stub-POST; explizit `synthetic`/`approved` + `cloud_allowed=true` →
  je 1 POST; `cloud_allowed=false` → `CLOUD_NOT_ALLOWED`; Precheck `data_class_not_explicit`
  vs. eligible/selected; alle 8 CK-Worker-Tools; In-Flight-History `duration_ms:null`
  → numerisch; Timeout → `PROVIDER_TIMEOUT`/`unresolved`; Routenmodus
  `worker_provider_update`/`config_get`; Worker-Scope-Isolation; LAN/Legacy; Refresh.
- **Unabhängige RED/GREEN-Probe für `3e84be1`:** Auf `68b4707` führte dieselbe
  Deadline-Probe zu `UNAVAILABLE`/`ReadTimeout`/`possibly_sent` (67/68), auf `deb59f5`
  zu `TIMEOUT`/`possibly_sent` nach 8,01 s mit einem Auftrag/einem Versuch, keinem
  Resend und funktionierendem Precheck danach. Damit ist die Härtung unabhängig belegt.
- **Suite:** Auf `deb59f5` im Klon `684 passed, 3 skipped, 1 failed` — der eine Fehler
  war `tests/test_network.py::test_real_two_listener_process` (Healthcheck nach
  Shutdown), weil der parallele E2E-Lauf die festen Ports 8000/8001 belegte;
  standalone und ohne Portkonflikt besteht der Test (zweimal geprüft), die reine
  Repo-Suite ist **685 passed, 3 skipped**.
- **Urteil: GO für AP D**, ohne P0/P1-Befund. Die Prüfung meldete zunächst
  Doku-Korrekturen am Berichtsentwurf (Artefakt-/Commit-Verweise, Docker-Image-Stand,
  Timeout-Wortlaut, `result`-JSON-String); diese wurden vor dem Dokumentationscommit
  behoben. Die Nachprüfung bestätigte die konsistente Fassung (GO), die inhaltliche
  Übereinstimmung des finalen Images mit `deb59f5` und wiederholte den Docker-Smoke
  mit 26/26.

### 7.6 Weitere Beobachtungen

- **Worker-seitige Anzeige (nicht AP D):** In Single-Provider-OpenRouter melden
  Worker-Admin-Sichten `cloud=false`, während `worker_precheck` korrekt `cloud=true`
  meldet (W-P2-3-Umfeld). Durchsetzung und CK-Autorisierung sind korrekt; bleibt beim
  Worker-Owner.
- **Vorbestehender Test-Randfall (nicht AP D):** `tests/test_network.py` kann unter
  Last mit einem kurz nachlaufenden Kindprozess konkurrieren; im sauberen Lauf und
  wiederholt isoliert bestanden. AP D ändert weder `serve`/Shutdown noch
  `healthcheck.py`/`test_network.py`.
- **Nicht lokal nachweisbar:** reale ChatGPT-/Codex-Identitäten, reale Cloud-/Qoder-
  Laufzeit, NAS-/TLS-/Reverse-Proxy-Umgebung (Abschnitt 9.1).

## 8 · Commit-IDs

| Schritt | Commit |
|---|---|
| Ausgangsstand CK | `7cf80d5b3047891d2f7d440a2bf133c30911cbcf` (`7cf80d5`, Tree `6ec5400d530102eb54f415eeab918bf079c96792`) |
| CK-Implementierung (Code, Tests, Schema-Snapshot) | `1a065177888a40ef049bfb1a7a6533bbceb1cf74` (`1a06517`, Tree `cd358685c0548c68a3a53bb0b5692e248e86f1d0`) |
| CK-Implementierung Folgekorrektur 1 (Admin-Autorisierung vor Write-Gate) | `b5ef943bdb7f18ae2461cec54449ff6dd0f7e60c` (`b5ef943`, Tree `8b1f95531e8bdec34b7c96434770f7f141b05676`) |
| CK-Implementierung Folgekorrektur 2 (Timeout-Klassifikation, Dispatch-Warnung) | `3e84be137274ee1702b23a7d7e4397a1525e2ace` (`3e84be1`, Tree `23a7b492632e46f3deb9f6c55202161662d3ef1e`) |
| CK-Betriebsdokumentation (README, AGENTS, Compose-/Env-Kommentare, OpenRouter-/OpenClaw-Hinweise) | `deb59f54fc0b4edb2a387c7365ef58acaf751ce7` (`deb59f5`, Tree `28c21732e11bfd208a8315755575da826af7cfba`) |
| Abschlussdokumentation (dieser Bericht, CHANGELOG, HANDOFF, ROADMAP) | unmittelbar folgender lokaler Commit in `D:\worker-mcp` |
| Ausgangsstand Worker | `46d19aa51c56b5af949cc1401f09c42949668f1c` (`46d19aa`, AP C) |

Kein Push, kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Aufrufe. Fremde Arbeitsstände (`ck-oauth-work/`, `docs/reviews/` in CK, Branches `feature/oauth-multi-client` und `codex/telegram-forum`) blieben unverändert.

## 9 · Verbleibende Einschränkungen

- **Reale ChatGPT-/Codex-Identitätsgrenze lokal nicht nachweisbar (Deployment-Abnahme):** siehe Abschnitt 9.1. Lokal wurden synthetische CIMD-Clients mit gecachten Metadaten verwendet; ein Nachweis der realen Identitätsgrenzen ist ausdrücklich nicht erbracht.
- **Owner-Digest/Audit:** Der Allowlist-Digest und der Admin-Write-Audit (`actor=<owner[:12]>`) unterscheiden keine Grants desselben Paares. Zwei Grants mit identischem Admin-Scope sind äquivalent. Eine grant-spezifische Identität wurde bewusst nicht eingeführt (Feature-Freeze; OAuth-Feature-Branch zurückgestellt).
- **F1 (LOW, MCP-Typ-Coercion):** Über den MCP-Transport coercet die SDK-/Pydantic-Argumentprüfung coercible Nicht-Booleans für `cloud_allowed` (`"true"`, `"false"`, `1`, `0`, `"yes"`, `"on"`, …) zu bool, bevor `worker_execute` sie sieht; die direkte Gateway-Funktion lehnt sie mit `CLOUD_ALLOWED` ab. Kein Consent-Bypass: Auslassung/`false` wird nie zu `true`, keine Datenklasse wird erfunden, Worker verlangt für Cloud-Routen weiterhin eine explizite `data_class`. Eine strikte Transport-Typablehnung (z. B. `StrictBool`) wurde im Feature-Freeze nicht eingeführt; direkt am Gateway ist die Prüfung strikt.
- **O1 (INFO, Refresh-Verengung):** Ein Refresh mit Verengung kann ein Token mit Admin-Scope ohne `mcp:read` ausstellen (z. B. `mcp:admin:read`); der Transport weist es mit 403 `insufficient_scope` ab. Keine Scope-Expansion, kein Admin-Zugriff; normale und Admin-Grants mit `mcp:read` bleiben funktionsfähig. Eine zusätzliche Refresh-Invariante wurde nicht eingeführt.
- **D1 (Deployment-Reihenfolge):** Die strikte Cloud-Semantik (Cloud-Route nur mit `DataClassExplicit`) liefert Worker `46d19aa`; der Worker muss gemäß Betriebsregel vor CK ausgerollt werden, Cloud bleibt bis zur separaten Freigabe gesperrt. CK allein ist korrekt, setzt aber diese Worker-Eigenschaft voraus.
- **Cloud-/Qoder-Laufzeit:** Cloud-Routen und Qoder blieben gesperrt. Die P0-2-Korrektur ist CK-seitig und mit Loopback-/Mock-Stubs belegt; ein echter Cloud-Versand und die reale Qoder-/OpenRouter-Herkunft bleiben Voraussetzung jeder späteren Cloud-Freigabe.
- **Gatewaysemantik mit Restrisiken:** (a) Ausgelassene `timeout_ms`/`max_output_tokens` folgen dem Worker-Discovery-Default; der globale Profil-Default kann über dem bestätigten Limit einer einzelnen Route liegen und zu `NO_ELIGIBLE_MODEL` führen — verwaltete Clients sollen explizite Budgets setzen (2.000 Tokens/30 s). (b) CK `worker_execute` exponiert nicht `profile`, `min_quality` oder `budget`, während `worker_status(order)` die Precheck-Felder durchreicht; ein Precheck mit solchen Feldern kann eine andere Route nennen als ein CK-Execute. (c) `worker_usage_get` nutzt die PascalCase-Struktur des Workers und akzeptiert ungültige Datumswerte erst beim Worker (`ADMIN_ERROR`/`sent`). (d) `worker_provider_update` ist nur im Routenmodus wirksam; Single-Provider meldet `INVALID_FIELD`. (e) Task-/Kontextmaxima sind in CK mit 8.000/16.000 Byte fest verdrahtet und werden nicht aus der Worker-Konfiguration verhandelt. (f) `worker_history(request_id=…)` erwartet die vom Gateway abgeleitete Worker-Order-ID, nicht die vom Aufrufer gelieferte `request_id`; `result` ist die gespeicherte Ausführungsantwort als JSON-String; Client-/Nutzungsattribution im Worker ist token-, nicht OAuth-nutzerbasiert. (g) Execute-Fehler werden als `{"ok":false,"worker":{…}}` weitergegeben, Admin-Fehler als `{"ok":false,"error":{…}}`; die Unterscheidung ist beabsichtigt und dokumentiert. (h) Der Worker-Anzeigefehler bei Single-Provider-OpenRouter (`cloud=false` in Admin-Sichten vs. `cloud=true` im Precheck) ist Worker-seitig (W-P2-3-Umfeld) und nicht Teil von AP D.
- **Docker-Smoke:** Das finale Image `ck-apd:local` (`sha256:863bf87edde650107489209ebe5a6a9ba5233f04fff071e806ee825ee5aa45a4`) wurde aus dem sauberen Stand `deb59f5` gebaut; der Loopback-Smoke bestand **26/26** (Autorisierung, Listener, OAuth-Flow, Admin-Write-Default/-Freischaltung, Fremdclient `FORBIDDEN`, Healthcheck) mit absichtlich unerreichbarem Worker. Die vollständige Worker-E2E-Prüfung lief auf dem Host mit dem echten Worker-Binary. Ein vollständiger Compose-Start mit gemeinsamem Worker-Container war nicht Teil von AP D (keine NAS-/Rezeptänderung).
- **Gesamtrelease v0.0.6:** Bleibt NO-GO. Offen außerhalb AP D: NAS-Verwaltung/Rezepte (F1/F10), CK-Image-/Rückwegfragen (F6), Trivy-Risikoentscheidung (F7), reale Cloud-/Qoder-Laufzeit (P1-4), reale Codex-Credit-Messung (P1-6), P2-Reste, `-race`-Nachweis des finalen Worker-Stands, reale ChatGPT-/Codex-Abnahme. Arbeitspaket E wurde nicht begonnen.

### 9.1 Deployment-Abnahme: reale ChatGPT-/Codex-Identitätsgrenzen

Die lokale Qualifikation kann die realen Client-Identitäten nicht ersetzen. Bei der
späteren Deployment-Abnahme sind diese Punkte an den echten Verbindungen zu prüfen und
im Abnahmeprotokoll festzuhalten:

1. **Tatsächliche Grants erfassen:** Für die reale ChatGPT-Verbindung und die reale
   Codex-Verbindung `sub`, `client_id`, Scope-Menge und Token-Familie aus den
   ausgestellten Tokens bzw. der `tokens`-Tabelle ablesen und dokumentieren, ob beide
   dasselbe `(sub, client_id)`-Paar tragen. Nur so ist belegt, ob der Owner-Digest die
   beiden Clients trennt oder nicht.
2. **Normale Master-Verbindungen:** Nach dem Deployment/Reconnect prüfen, dass ChatGPT
   und Codex weiterhin `worker_execute` und den begrenzten `worker_status`-Precheck
   nutzen können, keine Admin-Scopes anfordern und keine Admin-Tools in ihrer Discovery
   sehen (erwartet: 33 statt 39 Tools). Bestehende Access-/Refresh-Tokens müssen ohne
   erneute Admin-Consent weiter funktionieren.
3. **Getrennte Admin-Grants:** Falls Admin-Zugriff benötigt wird, einen separaten Grant
   mit `mcp:read` plus `mcp:admin:read` bzw. `mcp:admin:write` ausstellen, die
   Consent-Seite und die tatsächlich vergebene Scope-Menge prüfen, den Owner-Digest in
   die passende Operator-Allowlist aufnehmen und die getrennten Upstream-Tokens
   provisionieren. Die Scope-Erteilung muss ausdrücklich durch den Betreiber erfolgen;
   ein normaler Connector darf sie nicht anfordern.
4. **Admin-Write standardmäßig aus:** `WORKER_MCP_ALLOW_ADMIN_WRITE` bleibt bei der
   Abnahme zunächst ungesetzt; prüfen, dass Admin-Write trotz Admin-Write-Grant,
   Token und Allowlist mit `NOT_CONFIGURED`/`not_sent` abgelehnt wird. Erst nach
   ausdrücklicher Betreiberfreigabe und dokumentierter Restgrenze (zwei Grants
   desselben Paares mit identischem Admin-Scope sind nicht unterscheidbar) aktivieren
   und einen positiven Admin-Write mit Audit-/Ledger-Nachweis erbringen.
5. **Widerruf und Rotation:** Widerruf eines Admin-Grants muss den normalen Grant
   unberührt lassen; ein neuer Grant desselben Paares trägt denselben Owner-Digest,
   die Allowlist bleibt also stabil, die Scope-Grenze wird erneut ausgestellt und
   geprüft. Ein normaler Grant darf per Refresh keine Admin-Scopes erhalten.
6. **Reale Cloud-Freigabe:** Cloud-Routen bleiben bis zur separaten Freigabe gesperrt.
   Erst mit freigegebener Cloud-Route und realem Herkunftsnachweis ist zu prüfen, dass
   `cloud_allowed=true` ohne explizite Datenklasse vor jeder Inferenz abgelehnt wird
   und explizite Werte unverändert ankommen. Der lokale Loopback-Nachweis ersetzt
   diesen Schritt nicht.
7. **Betreiberentscheidung zur Grant-Trennung:** Solange die realen ChatGPT-/Codex-Paare
   nicht getrennt werden können, bleibt Admin-Schreiben deaktiviert; Admin-Read bleibt
   auf ausdrücklich admin-gescopte, allowlistete Grants beschränkt. Der zurückgestellte
   OAuth-Feature-Branch bleibt unangetastet.

## 10 · Abschlussbewertung

**GO ausschließlich für Arbeitspaket D** auf dem qualifizierten CK-Stand `1a06517` / `b5ef943` / `3e84be1` (Implementierung) und `deb59f5` (CK-Dokumentation) gegen Worker `46d19aa`, bestätigt durch die unabhängigen Gegenproben (RED-Baseline, Worker-Vertragsprüfung, E2E mit echten Sockets) und zwei unabhängige Gegenprüfungen in isolierten Kontexten.

- P0-2 (CK-seitige Cloud-Zustimmung/Datenklasse): **behoben**; fehlende explizite Angaben werden nicht mehr zu einer Cloud-Freigabe; explizite Werte werden unverändert übertragen.
- P0-4(1)/F8 (Admin-Rechte/Grant-Identität): **behoben mit dokumentierter Restgrenze**; reguläre OAuth-Berechtigungen vermitteln keine Admin-Rechte, Admin-Read/Write sind getrennt, Admin-Write ist standardmäßig deaktiviert, Identität stammt nur aus verifizierten Claims.
- P0-4(2): auf dem Ausgangsstand bereits behoben, bestätigt und in `3e84be1` um Deadline-Unwind-Klassifikation und Execute-Resend-Warnung gehärtet; P0-4(3): CK-Mapping bestätigt und dokumentiert.
- Gateway-Verträge der neun Tool-Namen: gegen den aktuellen Worker `46d19aa` geprüft und kompatibel; Restrisiken dokumentiert.
- Bestehende ChatGPT-/Codex-Verbindungen und LAN-Grenzen: nicht beeinträchtigt bzw. unverändert.
- Reale ChatGPT-/Codex-Identitätsgrenzen und reale Cloud-/Qoder-Laufzeit bleiben der späteren Deployment-Abnahme vorbehalten. Die nicht-blockierenden Befunde F1 (LOW, MCP-Bool-Coercion), O1 (INFO, inerte Refresh-Verengung) und D1 (Worker-first-Rollout) sind dokumentiert; sie ändern die AP-D-Bewertung nicht.

**Keine Gesamtfreigabe für v0.0.6.** Der Gesamtrelease bleibt **NO-GO**; Arbeitspaket E ist nicht begonnen. Kein Push, kein Deployment, keine NAS-Arbeit, keine kostenpflichtigen Aufrufe. **STOP.**

## 11 · Korrektur- und Addendum-Hinweis (16.12.2026, nach finalem Gesamtreview)

**Klar markiertes Addendum; der historische Berichtstext oben bleibt als Stand vom 15.12.2026 erhalten.** Verbindliche Quelle ist der [finale Gesamtreview](V0_0_6_FINAL_RELEASE_REVIEW.md) §3.2/§3.5 sowie [DEPLOYMENT.md](../../DEPLOYMENT.md).

1. **Precheck im ersten/Standard-Deployment `NOT_CONFIGURED`.** Die AP-D-Nachweise
   (33-Toolsicht für normale Master-Grants, E2E-Matrizen, funktionierender
   `worker_status`-Precheck) setzen einen gemounteten Precheck-Token
   (`WORKER_MCP_PRECHECK_TOKEN_FILE`) bzw. eine separat aktivierte
   Precheck-Konfiguration voraus. Im ersten Deployment ist **kein** Precheck-/
   Admin-Token gemountet: `worker_status` ist sichtbar, liefert aber
   `NOT_CONFIGURED`; der Precheck ist dort nicht funktional. Die AP-D-Aussagen
   zur Scope-/Tool-Trennung und zu Admin-Write-Default bleiben gültig; die
   Erwartung eines funktionierenden Prechecks gilt nur mit separat aktiviertem
   Precheck. Die administrative Freischaltung (ChatGPT Admin-Read/Write, Codex
   nur Ausführung/Precheck, Admin-Write aus) ist **vorbereitet, nicht
   ausgeführt**; Konfigurationsweg für CK-Secret-Mounts/Env und
   OAuth-Admin-Grant-Fähigkeit des ChatGPT-Connectors sind offen, B10 ist NO-GO
   (siehe [Admin-Qualifikation](V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md)),
   keine Aufweichung der OAuth-/Sicherheitsgrenzen.
2. **Freie Provider-Reihenfolge statt fester Lokal-Vorrangstufe.** Mit dem
   Endkandidaten `919caec` ist die harte Lokal-vor-Cloud-Stufe in
   `SelectOrder`/`Suitability` entfernt; lokale, OpenRouter- und Qoder-Routen
   bilden eine Kandidatenliste (Standard 10/20/30, Cloud-first rein
   konfigurativ). Die AP-D-Schlussfolgerungen zum Cloud-Gate bleiben unverändert
   gültig: Cloud nur mit `ENABLED=true` + `POOL=true` + `cloud_allowed=true` +
   expliziter `data_class`, unabhängig von der Priorität; keine Ersatzinferenz
   nach Dispatch.
3. **Release-Stand.** Der im Bericht genannte Worker-Stand `46d19aa` bzw. der
   frühere Kandidat `ec4abac`/`ba361dbb…` ist überholt; Endkandidat ist Worker
   `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` (Image `sha256:e39c0aac…`), CK
   unverändert `d455e6d`/`834087b4…`. v0.0.5 bleibt produktiv; Deployment und
   reale ChatGPT-/Codex-Abnahme stehen aus. Reale Cloud-/Qoder-Laufzeit und
   reale Codex-Credit-Einsparung sind nicht geliefert (reduzierte Lieferung).
