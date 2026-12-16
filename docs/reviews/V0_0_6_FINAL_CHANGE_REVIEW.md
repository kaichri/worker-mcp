# Worker MCP v0.0.6 · Unabhängige Gegenprüfung der Finale-Änderungen (`919caec`)

**Stand:** 16.12.2026 · **Prüfgegenstand:** Worker MCP `919caec2b692ee27fc117ac7a9fde2d4ec030fdf` (Parent `136a9c96e77d457f59ebbd0ba4a06511e5a304a5`, Tree `8f796eec8e74f2f640145f94478e438bac043dd5`), Image `worker-mcp:v0.0.6` = `sha256:e39c0aacfee181ae08a9ac87d10ebec7ae0c918d8620069e4e3a1b180d723547`, sowie die finale Release-Ablage `D:\worker-ck-deployment\v0.0.6` und die Worker-Repo-Doku (Docs-Commit, uncommitted) · **Rolle:** unabhängige Gegenprüfung (`counter-review`), nicht Umsetzer · **Arbeitsweise:** lesend, reproduzierend, mit eigenen Wegwerf-Proben in temporären Worktrees; **keine** Änderung an Implementierungs-/Testdateien, keine Commits, kein Push, kein Deployment, keine NAS-Schreiboperation, keine kostenpflichtigen Provider-Aufrufe, keine Secrets gelesen/ausgegeben.

**Ergebnis:** **Keine blockierenden Befunde.** Die Kernanforderung „freie Provider-Reihenfolge zur Laufzeit" ist auf Code-, Test- und Laufzeitqualifikationsebene erfüllt; Cloud-Gates, No-Fallback und No-Double-Booking sind unverändert wirksam; Release-Identität und Manifeste sind unabhängig nachgerechnet und konsistent; die Doku enthält keine Überclaims zu Qoder/Admin/Cloud. Zwei während der Prüfung gefundene Evidenz-/Doku-Inkonsistenzen wurden behoben und nachverifiziert. **Gesamturteil: GO (bedingt) für Endkandidat und Release-Unterlagen im Arbeitszweig; weiterhin NO-GO für Produktivsetzung, Cloud-/Qoder-Aktivierung und Admin-Freischaltung (B10).** Bedingungen siehe §10.

---

## 1 · Prüfumfang, Methode und Umgebung

**Gegenstand:**

1. **Code-Diff** `136a9c9..919caec` (6 Dateien: `internal/pool/pool.go`, `internal/pool/pool_test.go`, `internal/config/config.go`, `internal/config/config_test.go`, `internal/execute/cloud_scenarios_test.go`, neu `internal/execute/provider_order_scenarios_test.go`) sowie Import-/Wiring-/Admin-/Execute-Pfade, die daran anschließen.
2. **Eigene RED/GREEN-Gegenprobe** in temporären Worktrees (`%TEMP%\counter-review\wt-old` auf `136a9c9`, `wt-new` auf `919caec`): neue Tests gegen alten Stand, alte und neue Implementierung gegen eigene Wegwerf-Proben; Hauptarbeitsbaum unverändert.
3. **Laufzeit-/Admin-Nachweise:** `scripts/provider_order_runtime_qual.py` (SHA-256 `e702afcd…`), Evidenz `evidence/qualification/provider-order-runtime/` (16 Dateien), Report `docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md` (SHA-256 `87352b6cbca0104e2abe696af5e8b84ed0b412cbf798538ebb86351eccb7df3b`), Admin-Report `V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md` (SHA-256 `70e1517720a7c3a5a16d78a6bb769370e0a43fbb6669dd6ba3f37efc13c09620`) und `prepared/admin-activation/README.md` (SHA-256 `321ee36e…`). Den Runtime-Harness habe ich mit eigenem Label/Evidenzverzeichnis in `%TEMP%` **selbst ausgeführt** (GREEN + RED).
4. **Release-Identität/Unterlagen:** Commit/Tree/Dockerfile, Payload mit CK `local_cli.source` neu berechnet, Image/Config-Blob/Binary unabhängig geprüft (inkl. eigenem Binary-Rebuild), Trivy/SBOM/Smoke/Downgrade-Evidenz nachgeprüft (Docker-Downgrade-Test selbst nachgefahren), archivierte Plan-Hashes und Bindungsnachweis nachgerechnet, Update-Bundle/Installer/`expected_artifacts` reproduziert, Root- und `prepared`-MANIFEST vollständig verifiziert, `release-composition.json`-Referenzen geprüft.
5. **Doku-Gegenprüfung:** Worker-Repo-Doku (10 geänderte Dateien, 4 neue Berichte/Reports), `prepared/*`, `evidence/*`, `plans/README.md`, Root-`README.md`; Suche nach liegengebliebenen Altaussagen („lokal-first fest codiert", „nicht umgesetzt", „in Erstellung", alte Revisionen/Images/Hashes, „Qoder live qualifiziert", „Admin aktiv").

**Umgebung:** Windows, Go `go1.27.5 windows/amd64`, Python 3.13.15/3.13, Docker-Engine lokal (Tag `worker-mcp:v0.0.6` = `e39c0aac…`), CK-Checkout `D:\mcp-server` unverändert `d455e6da4fb8ccba0e4b5f09e9e31fcf1001692e`.

**Nicht Gegenstand / nicht möglich:** reale Cloud-/Qoder-/OpenRouter-Aufrufe, reale ChatGPT-/Codex-Grants, NAS-Lese-/Schreibzugriffe, Sicherheitsentscheidung zu den 48 ungepatchten CK-HIGH, Produktivfreigabe. Die Evidenzprüfung ist eine unabhängige Nachrechnung der vorliegenden Dateien, kein Ersatz für die reale NAS-Ausführung.

**Schreibdomäne:** nur dieser Bericht (`docs/reviews/V0_0_6_FINAL_CHANGE_REVIEW.md`) sowie temporäre Dateien/Worktrees unter `%TEMP%\counter-review`; die Worktrees werden nach Abschluss entfernt. Keine Secrets in diesem Bericht.

---

## 2 · Code-Review

### 2.1 Harte Lokal-vor-Cloud-Stufe entfernt, einheitliche Kandidatenliste

- **`SelectOrder`** (`internal/pool/pool.go:215-324`): `collect()` (`:257-275`) nimmt lokale und – nur bei `in.CloudAllowed && in.DataClassExplicit` – Cloud-Kandidaten in getrennte Teilmengen auf; `tier := append(local, cloud...)` (`:305`) vereinigt sie zu **einer** Liste. Die frühere Stufenwahl (`tier := local; if len(tier)==0 { tier = cloud }`) ist ersatzlos entfernt. Es folgt **eine** Sortierung (`:309-321`): `PRIORITY` aufsteigend, `COST_RANK` aufsteigend, Qualität absteigend, Name; Name ist eindeutig (Pool-Validierung `:168-190`), damit ist die Reihenfolge total und deterministisch (stabiler Sort zusätzlich).
- **`Suitability`** (`pool.go:447-531`): `localEligible` und der lokale-vor-Cloud-Filter sind entfernt; `tier` enthält alle dynamischen, eligiblen Pool-Routen (`:504-506`) und wird mit **denselben** Kriterien sortiert (`:514-529`); `Selected` ist die erste Route. Pinned-Pfad unverändert (`:487-494`, `:508-510`).
- **Gleicher Kandidatenraum:** `SelectOrder` und `Suitability` verwenden beide `routeReasons` (`:336-367`) für Qualität, Reasoning-Effort, Kontext, Output, frische Negativprobe, Block und Cloud-Freigabe/Datenklasse; Pool-Mitgliedschaft (`Pool`) prüft `SelectOrder` in `collect()` (`:259`) und `Suitability` über `not_in_pool` (`:499-501`). Ein Unterschied bleibt nur die dokumentierte, vorbestehende Stale-Vorabprobe (siehe §2.3 und F-03).
- **Loader-Standardprioritäten** (`internal/config/config.go:600`, `:709-724`): ohne explizite `WORKER_ROUTE_<NAME>_PRIORITY` gilt `local=10`, `openrouter=20`, `qoder=30`; unbekannte Kind-Werte erhalten 100 und werden vom Loader abgelehnt (`:585-589`, `:672-674`). Jede explizite `PRIORITY` überschreibt frei (auch 0/negativ; „kleinere Zahl gewinnt", `integer` akzeptiert beliebige `int64`, `config.go:772-782`). Der Default wird nur für bekannte Kinds verwendet.
- **Default-Verhalten bestehender Konfigurationen:** Ohne `PRIORITY` ergibt sich nun lokal → OpenRouter → Qoder; innerhalb gleicher Priorität bleibt `COST_RANK`/Qualität/Name wie bisher. **Beobachtung:** Für bestehende Routen-Konfigurationen mit OpenRouter **und** Qoder ohne explizite Priorität gilt nun OpenRouter (20) vor Qoder (30) unabhängig von `COST_RANK`; wer die frühere kostenbasierte Cloud-Reihenfolge behalten will, setzt explizit `PRIORITY` (Doku nennt Standard 10/20/30 und freie Überschreibung). Kein Defekt; Betriebshinweis.

### 2.2 Cloud-Gates (Priorität umgeht sie nicht)

- **ENABLED/POOL:** `internal/wiring/wiring.go:47-50` überspringt deaktivierte Routen vollständig; `:87-90` übernimmt `Pool` in den Pool. Defaults im Loader: Cloud-Routen `ENABLED=false`, `POOL = r.Enabled && r.Kind == local` (`config.go:606-607`), d. h. Cloud braucht ausdrücklich `ENABLED=true` **und** `POOL=true`. Runtime-Belege B1/B2/B3 und C1 bestätigen das (Route verschwindet aus Status/Providers; ohne `POOL` kein dynamischer Kandidat).
- **`cloud_allowed` + explizite Datenklasse:** doppelt durchgesetzt – in `routeReasons` (`pool.go:360-365`: `cloud_not_allowed`, `data_class_not_explicit`) und in `collect()` (`:263-270`: Cloud-Kandidat nur bei `in.CloudAllowed && in.DataClassExplicit`); zusätzlich direkt vor Reservierung/Versand in `routePermissionViolation` (`internal/execute/service.go:785-801`) und `policy.Parse` (`internal/policy/policy.go:187-207`). `DataClassExplicit` wird nur bei tatsächlich übergebenem `data_class` gesetzt (`policy.go:188-190`). **Eine höhere Cloud-Priorität kann `cloud_allowed=false` oder fehlende Datenklasse nicht umgehen:** `PRIORITY` wird ausschließlich in der Sortierung gelesen; die Gate-Prüfung ist davon unabhängig.
- **Budget/Kontingent:** unverändert in `execute/service.go:263-419` (Estimate, Reserve, Quota) und Ledger; nicht Teil des Diffs.
- **`operator_release`:** unverändert in `internal/admin/update.go:262-303` (`diffGated`: Cloud-Aktivierung, Cloud-Pool-Aufnahme, Limit-Erhöhung) und `:231-235`; `PRIORITY` ist dynamisches Routenfeld (`:70-96`, `:171-173`), keine Gate-Ausweitung. Runtime B2/B3 zeigen `OPERATOR_RELEASE_REQUIRED` ohne Freigabe und unveränderten Zustand.
- **Negativproben (eigene):** Cloud-Priorität 1 / Qoder 2 / lokal 100, alle gesund: ohne `cloud_allowed` → lokal; ohne explizite Datenklasse → lokal; lokal down + ohne `cloud_allowed` → `ErrNoRoute`/`NO_ELIGIBLE_MODEL`, kein Dispatch; mit beiden Freigaben → OpenRouter. Zusätzlich `min_quality=high` über lokalem Standard ohne `cloud_allowed` → `ErrNoRoute` (Qualität filtert lokal, Cloud-Gate filtert Cloud). Pool- und Execute-Ebene bestanden.

### 2.3 Stale-Negative-Vorabprobe

- Die Vorabprobe (`pool.go:276-301`) läuft nur, wenn Cloud-Kandidaten existieren **und** alle lokalen Kandidaten auf einem stale-negativen Zustand beruhen (`allStaleNegative`, `:398-412`); sie probt dann die lokalen Kandidaten und sammelt neu. Sie überschreibt die Sortierung **nicht**: Nach der Probe wird erneut nach `PRIORITY`/`COST_RANK`/Qualität/Name sortiert, sodass eine wiederhergestellte niederpriore lokale Route eine Cloud-first-Reihenfolge nicht kippt. Belegt durch `TestStaleProbeDoesNotOverridePriority` (`pool_test.go:756-819`) und meine Probe (OpenRouter 1, lokal 100: lokale Route wird nach Recovery frisch verfügbar, OpenRouter bleibt gewählt; lokale Probe 2×, Cloud-Probe 1×).
- **Akzeptierte Semantik (kein Defekt):** Eine stale-negative **Cloud**-Route bleibt – wie bisher – eligible („stale negative = unbekannt", `routeReasons` `:353-356`) und wird in einer Cloud-first-Reihenfolge **ohne** erneute Probe vor einer frisch verfügbaren lokalen Route gewählt; die Vorabprobe ist auf stale-negative **lokale** Kandidaten begrenzt. Das ist vorbestehend (im alten Code wurde eine stale-negative Cloud-Route gewählt, sobald keine lokale Stufe existierte) und wird durch die freie Reihenfolge auf Cloud-first ausgedehnt. Meine Probe bestätigt es; das Stale-Fenster ist durch Refresh 30 s / `StaleAfter` 60 s begrenzt, solange die Hintergrundschleife läuft. Empfehlung: als Betriebsnotiz führen, keine Codeänderung erforderlich.
- **Vorbestehende Suitability-Abweichung (F-03):** `Suitability` probt nicht. Ist die lokale Route stale-negativ und eine Cloud-Route verfügbar, meldet `Suitability`/Precheck `selected=local`, während `SelectOrder` die lokale Route vorab probt und bei weiterhin down die Cloud-Route wählt. Ich habe das auf `136a9c9` **und** `919caec` identisch reproduziert (nicht durch diesen Commit eingeführt, nicht durch neue Tests abgedeckt). Kein Release-Blocker; Follow-up-Empfehlung in §7.

### 2.4 Keine Ersatzinferenz, kein Retry nach Dispatch, keine Doppelbuchung, Replay unverändert

- `SelectOrder` wird in `execute.Service.Execute` **einmal** vor der Reservierung aufgerufen (`execute/service.go:245-252`, `selectProvider` `:806-815`); danach keine zweite Auswahl. `routePermissionViolation` wird vor Reservierung (`:250-252`) und vor Versand (`:423-430`) erneut geprüft. Kein Retry-/Fallback-Loop im Execute-Pfad; `internal/execute/service.go` ist im Diff nicht enthalten.
- **Replay/Settlement** unverändert: Duplikat → `replay` aus Ledger (`:331-334`), `held` → `UNRESOLVED_BILLING`, `booked` → gespeichertes Ergebnis; ein `released`-Versuch (nachweislich nicht gesendet) darf per Ledger-Design mit derselben `request_id` erneut versucht werden – ohne Cloud-Fallback und ohne Doppelbuchung (eigene Probe: lokaler Pre-Send-Fehler, gleiche ID → erneuter lokaler Versuch, OpenRouter/Qoder 0 Calls, 2× `released`, 0 `booked`/`held`).
- **Tests/Evidenz:** neue Szenarien `TestScenarioCloudFirstNoFallbackAfterUnclearDispatch`, `TestScenarioCloudFirstNoDoubleBooking`, `TestScenarioQoderFirstNoFallbackAfterFailure` (`provider_order_scenarios_test.go:136-218`); bestehende Cloud-Szenarien (Timeout/No-Double-Booking/No-Fallback) bleiben grün; Runtime H1–H4 und I1 (28 Orders/28 Attempts, 27 booked/1 held, 20 Reservierungen, `integrity=ok`) und meine Execute-Proben (lokaler Pre-Send-Fehler, lokaler Timeout, Qoder-Timeout, Cloud-first-Fehler – jeweils kein Fallback, korrekte Attempt-/State-Werte) bestätigen es.

### 2.5 Suitability/Precheck vs. SelectOrder/Execute; Pinned, Blöcke, Capability, Kontext/Output, Qualität

- **Status/Precheck** nutzen `evaluateOrder` → `pl.Suitability(suitabilityInput(order, cfg))` (`internal/admin/admin.go:345-354`, `precheck.go:126-138`); `suitabilityInput` (`admin.go:257-302`) leitet `CloudAllowed`, `DataClassExplicit = order.DataClass != ""`, Profil, MinQuality, Output-Default und Größen wie der Execute-Pfad ab. `Suitability` und `SelectOrder` teilen `routeReasons` und die Sortierung → in allen frischen Zuständen konsistent. Das `worker_status`-Order-Schema bewirbt `data_class` bewusst nicht (`internal/mcpx/admin_tools.go:36-54, 79-91`), der Handler akzeptiert es; `worker_precheck` bewirbt es – im Runtime-Report korrekt als Bedienhinweis dokumentiert (vorbestehend, nicht Teil des Diffs).
- **Pinned-Pfad:** unverändert; Route muss dieselben Filter bestehen (`pool.go:230-241`), sonst `ErrNoRoute`; `Suitability` markiert nur die gepinnte Route (`:487-494`), andere als `unknown_profile`. Meine Probe: gepinnte lokale Route (Priorität 30) gewinnt gegen OpenRouter (10); gepinnte Cloud-Route ohne `cloud_allowed`/Datenklasse → `ErrNoRoute`, in Suitability ineligible; mit Freigaben gewählt. Bestehende Pinned-Tests (`pool_test.go:888-920`, `:922-1105`) bleiben grün.
- **Blöcke/Capability/Kontext/Output/Qualität:** Filter unverändert in `routeReasons`/`contextFits`; Blöcke werden in beiden Reihenfolgen respektiert (eigene Probe: Cloud-first mit blockiertem OpenRouter → lokale Route; lokal-first mit blockiertem lokal → OpenRouter; `Suitability` meldet `blocked`). Qualität, Kontext, `max_output_tokens` und Reasoning-Effort schließen die lokale Route in **beiden** Reihenfolgen aus und übergeben an die Cloud-Route (eigene Probe, beide Prioritätsanordnungen); `TestPinnedAndDynamicEligibilityAgree` (`:922-1105`) deckt alle Ausschlussgründe ab.
- **Tie-Breaker:** Priorität vor Kosten vor Qualität vor Name – `TestFreeOrderPreservesSecondarySortCriteria` (`:491-551`) und eigene Probe (inkl. Suitability-Übereinstimmung bei Gleichstand). Siehe F-06 zur Testlücke.

### 2.6 Config-Loader/Admin-Update/Nebenwirkungen

- **`WORKER_PROFILE_QUALITY` im Routenmodus:** unverändert abgelehnt, wenn explizit gesetzt (`config.go:240-243`, `ProfileQualityRoutesDetail` `:93`); im Admin als nicht-dynamisch/nicht vorhanden klassifiziert (`admin/update.go:168-173`). Keine Auswirkung des Diffs; Doku (`config.env.example:99-100`) nennt es korrekt.
- **`COST_RANK`-Semantik:** unverändert (nur Tie-Breaker nach `PRIORITY`). Durch die Standardprioritäten 10/20/30 wirkt `COST_RANK` zwischen verschiedenen Kinds nur bei explizit gleicher Priorität – beabsichtigt und dokumentiert.
- **Admin-Update:** `PRIORITY`, `COST_RANK`, `ENABLED`, `POOL`, `QUALITY` sind dynamisch (`update.go:70-96`); Cloud-Aktivierung/-Pool-Aufnahme/Limit-Erhöhung bleiben `operator_release`-gated (`:262-303`); `Apply` tauscht Pool/Runtime ohne Neustart; Persistenz nur mit `WORKER_CONFIG_FILE` (`persisted:true`), sonst `persisted:false`. Keine Änderung an `internal/admin/**`, `internal/execute/service.go`, Ledger, OAuth oder Persistenz im Diff.
- **Nebenwirkung „Priorität frei":** Ein Admin-Write-Berechtigter kann eine bereits freigegebene Cloud-Route durch Ändern von `PRIORITY` vor die lokale Route setzen, ohne dass dafür ein `operator_release` nötig ist. Das ist die gewollte freie Reihenfolge (B9: „explizite `PRIORITY` frei"); die Cloud-Freigabe selbst bleibt gegated, `cloud_allowed`/Datenklasse bleiben Auftragsgates. Für B10 bedeutet es: Admin-Write umfasst faktisch die Reihenfolge-Hoheit inkl. Cloud-first bereits freigegebener Routen – in der Admin-Aktivierung als Restrisiko/Betreiberentscheidung mitzuführen (dokumentiert in Admin-Report/`prepared/admin-activation/README.md`; kein Code-Blocker).

### 2.7 Testumstellung und Abdeckung

- Ersetzt wurde `TestSelectPrefersLocalBeforeCloud`; die wesentlichen Aussagen sind erhalten: lokal vor Cloud bei Standardpriorität (`TestFreeProviderOrdering` Standard-Fall, `TestScenarioStandardOrderLocalOpenRouterQoder`), Cloud bei lokaler Abwesenheit nach Priorität/Kosten (`TestScenarioLocalPCOffAuthorizesCloud`, `TestFreeProviderOrdering`), Cloud-Gate ohne `cloud_allowed` (`TestCloudFirstNeverBypassesCloudGate`, `TestScenarioCloudNotAllowedNeverSelected`), Filter (`TestSelectAppliesCloudFilters`, `TestPinnedAndDynamicEligibilityAgree`), No-Fallback (`TestScenarioTimeoutAndUnclearDispatch`, neue Szenarien). Der kombinierte Fall „`min_quality` über lokalem Standard ohne `cloud_allowed` → Refusal" ist nicht mehr direkt im Repo-Test, aber durch meine Probe bestätigt und aus Qualitäts-/Cloud-Gate-Tests zusammengesetzt (F-06, niedrig).
- **Neue Tests** decken ab: Standard 10/20/30 (`TestRoutesModeStandardPriorities`, `config_test.go:316-364`), freie Reihenfolgen inkl. Cloud-first (Pool `:332-424`, Execute `:21-105`), Cloud-first mit `cloud_allowed=false`/fehlender Datenklasse (`:426-489`, `:107-134`), alle Routen down/disabled (`:332-424`, `:553-585`), Tie-Breaker (`:491-551`), Stale-Probe überschreibt Priorität nicht (`:664-819`), Suitability/SelectOrder-Konsistenz (`:587-657`), kein Fallback/keine Doppelbuchung (`:136-218`), Config-Overrides (`config_test.go:347-364`).
- **Lücken (nicht blockierend):** Suitability-Gleichstands-/Tie-Breaker-Konsistenz nicht direkt im Repo-Test (meine Probe bestätigt); die Stale-Suitability-Abweichung (F-03) ist ungetestet; Persistenz/Neustart ist nur über den Runtime-Harness belegt, nicht als Go-Test; „alle Routen deaktiviert" ist auf Pool-Ebene (`Pool=false`) und im Runtime-Harness (`ENABLED=false`) belegt, nicht in einem Go-Wiring-Test. Die alten Cloud-Szenarien enthalten noch Testdaten mit lokal 100 gegen Cloud 5/10 (lokal jeweils down; `cloud_scenarios_test.go:261-263, 388-389, 470-472`) – Assertions korrekt, Testdaten sprachlich unscharf (F-05).
- **Kein Testverlust bei Pinned/Blöcken/Qualität/Eligibility:** alle bestehenden Tests in `pool_test.go`, `config_test.go`, `execute/*_test.go`, `admin/*` bleiben grün (voller Lauf, §3.1).

---

## 3 · Unabhängig reproduzierte Befehle und Ergebnisse

### 3.1 Hauptarbeitsbaum (unverändert; HEAD `919caec`)

```powershell
git -C D:\worker-mcp rev-parse HEAD
# 919caec2b692ee27fc117ac7a9fde2d4ec030fdf
git -C D:\worker-mcp status --porcelain -- internal scripts
# (nur scripts/provider_order_runtime_qual.py untracked; internal/** unverändert)
go test ./internal/pool ./internal/config ./internal/execute -count=1
# ok worker-mcp/internal/pool 0.330s; ok worker-mcp/internal/config 0.343s; ok worker-mcp/internal/execute 7.843s
go test ./... -count=1
# 23 Pakete ok, 2 ohne Tests (internal/provider, tools/qual), 0 Fehler
```

### 3.2 RED: neue Tests gegen alten Stand `136a9c9` (Temp-Worktree)

```powershell
git -C D:\worker-mcp worktree add --detach %TEMP%\counter-review\wt-old 136a9c9
git -C %TEMP%\counter-review\wt-old checkout 919caec -- internal/pool/pool_test.go internal/config/config_test.go internal/execute/cloud_scenarios_test.go internal/execute/provider_order_scenarios_test.go
cd %TEMP%\counter-review\wt-old; go test ./internal/pool ./internal/config ./internal/execute -count=1
```

Ergebnis: **FAIL** in allen drei Paketen, genau die neuen Erwartungen:
- `internal/pool`: `TestFreeProviderOrdering` (Teilfälle `openrouter_local_qoder`, `qoder_openrouter_local`, `cloud-first openrouter before local`), `TestSuitabilitySelectionAgreementAcrossFreeOrders` (`openrouter_first`, `openrouter_first_openrouter_down_qoder`, `qoder_first`), `TestStaleProbeDoesNotOverridePriority` – jeweils wählte der alte Stand lokal statt der konfigurierten Cloud-Route.
- `internal/config`: `TestRoutesModeStandardPriorities` (Default-Prioritäten 100 statt 10/20/30).
- `internal/execute`: `TestScenarioOpenRouterLocalQoderOrder`, `TestScenarioQoderOpenRouterLocalOrder`, `TestScenarioCloudFirstNoFallbackAfterUnclearDispatch`, `TestScenarioCloudFirstNoDoubleBooking`, `TestScenarioQoderFirstNoFallbackAfterFailure`.
- Erwartungsgemäß **grün** auf altem Stand: `TestFreeProviderOrdering/standard…`, `TestCloudFirstNeverBypassesCloudGate` (alter Stand blieb lokal), `TestFreeOrderPreservesSecondarySortCriteria`, `TestNoPoolMemberRefusesWithoutSending`, Standard-/No-Fallback-Szenarien mit lokal-first. Baseline alter Tests auf `136a9c9`: grün (0.336/0.344/11.737 s). GREEN auf `919caec` im frischen Worktree: grün (0.367/0.379/9.626 s).

### 3.3 Eigene Wegwerf-Proben (nur Temp-Worktree `wt-new`; nicht im Repo)

Zwei neue Testdateien in `wt-new` (`internal/pool/counter_review_probe_test.go`, `internal/execute/counter_review_probe_test.go`) – gegen `919caec` **alle grün**, gegen `136a9c9` die erwarteten rot:

| Probe | 919caec | 136a9c9 | Kern |
|---|---|---|---|
| `TestCRCloudAllowedFalseCloudPriorityOneLocalHundred` (Pool + Execute) | PASS | **FAIL** | Cloud 1/Qoder 2 vs. lokal 100: ohne `cloud_allowed` (auch mit expliziter Datenklasse) lokal; ohne Datenklasse lokal; lokal down → `ErrNoRoute`/`NO_ELIGIBLE_MODEL`, 0 Attempts, kein Dispatch; mit Freigaben → OpenRouter |
| `TestCRQoderOpenRouterLocalOrder` | PASS | **FAIL** | Qoder 10/OR 20/lokal 30 und Qoder 1/OR 2/lokal 100: Qoder→OR→lokal, alle down → `ErrNoRoute`, 0 Infer |
| `TestCRAllRoutesDisabled` | PASS | PASS | alle Routen `Pool=false`: `ErrNoRoute`, `not_in_pool`, keine Auswahl; nur Cloud aktiv: lokaler Auftrag `ErrNoRoute`, Cloud-Auftrag → OR |
| `TestCRPriorityBeatsCostQualityAndTieBreakers` | PASS | **FAIL** | Priorität > Cost-Rank > Qualität > Name; Suitability = SelectOrder in jedem Fall |
| `TestCRPinnedProfileAndFilters` | PASS | PASS | Pinned ignoriert Reihenfolge, Cloud-Gates gelten; Qualität/Kontext/Output/Effort filtern lokal in beiden Reihenfolgen → OR |
| `TestCRBlockedRouteFallsThroughInBothOrders` | PASS | PASS | Blockierter OR (Cloud-first) → lokal; blockiertes lokal → OR; Suitability `blocked` |
| `TestCRStaleNegativeCloudPrecedence` | PASS | **FAIL** | Cloud-first: Pre-Probe erholt lokal (2 lokale Probes), stale-negative Cloud (1 Probe, nicht erneut geprobt) gewinnt; lokal-first: Recovery gewinnt; nur Cloud stale → gewählt ohne Probe; frische negative lokale Probe wird nicht erneut geprobt |
| `TestCRStaleSuitabilityDivergencePreExisting` | PASS | PASS | bestätigt F-03: Suitability `selected=local`, SelectOrder nach Pre-Probe `openrouter` – auf beiden Ständen identisch |
| `TestCRMinQualityHighWithoutCloudAllowedRefused` | PASS | – | `min_quality=high` über lokalem Standard ohne `cloud_allowed` → `ErrNoRoute`; mit Freigabe → OR; Suitability-Reasons `quality`/`cloud_not_allowed` |
| `TestCRExecuteSuitabilityCloudFirstAgreement` | PASS | **FAIL** | Cloud-first: Suitability/Precheck/Execute einig für Cloud- und lokalen Auftrag; lokal down → `NO_ELIGIBLE_MODEL`, keine Reservierung |
| `TestCRLocalFirstPreSendFailureNoFallback` | PASS | PASS | lokaler Pre-Send-Fehler: kein Cloud-Fallback; `released`-Wiederholung mit gleicher ID bleibt lokal, 2×released, 0 booked/held |
| `TestCRLocalFirstTimeoutNoFallbackAfterDispatch` | PASS | PASS | lokaler Timeout nach Dispatch: `possibly_sent`, `held`, Replay `UNRESOLVED_BILLING`/duplicate, kein Resend/Fallback |
| `TestCRQoderFirstTimeoutNoFallback` | PASS | **FAIL** (alter Stand wählte lokal) | Qoder 10 Timeout: nur Qoder, `possibly_sent`, `held`, Replay `UNRESOLVED_BILLING`, OR/lokal 0 Calls |
| `TestCRAllRoutesDownExecute` | PASS | PASS | alle down: Cloud- und lokaler Auftrag `NO_ELIGIBLE_MODEL`, 0 Attempts, 0 Calls |

### 3.4 Runtime-Harness selbst ausgeführt (eigenes Label/Evidenzverzeichnis in `%TEMP%`)

```powershell
python scripts\provider_order_runtime_qual.py --build-from-ref 919caec --label cr-green --evidence-dir %TEMP%\counter-review\rt-green
# Exit 0; 23/23 Checks; overall_pass=true; source 919caec2b692…; Binary 180a3ec7… (Version qual-cr-green; Hash weicht vom Evidence-Binary bbc16da4… nur wegen des anderen Versions-ldflags-Labels ab)
python scripts\provider_order_runtime_qual.py --build-from-ref 136a9c9 --label cr-red --evidence-dir %TEMP%\counter-review\rt-red
# Exit 1; 14/23 Checks; failed = A1, E2, E3, E4, G1b, G2b, H1, H4, G3; source 136a9c96…; Binary ffb81c06…
```

Die 9 Rot-Checks sind exakt die im Report und in der Evidenz genannten; die übrigen 14 (B1–B3, C1, D1, E1, E5, F1, G1a, G2a, H2, H3, I1, A2) bestehen bereits auf `136a9c9`. Die Evidence-Hashes aus Report §8 stimmen mit allen 16 Dateien; `green-result.json`/`green-meta.json`/`red-*` habe ich geparst: GREEN 23/23, RED 14/23, `overall_pass` true/false, PIDs 14080→25808→17952, `worker_started_log_entries=3`, `restarts=2`, I1 `verify` 28 Requests/27 booked/1 held/18+2 Reservierungen, keine Blocks.

---

## 4 · Laufzeit- und Admin-Nachweise

### 4.1 Laufzeitsteuerung (Runtime-Report + Evidenz)

- **Abdeckung der geforderten Laufzeitpunkte:** Einzelrouten deaktivieren/reaktivieren (B1 local; B2 OpenRouter inkl. `operator_release`-Gate; B3 Qoder mit Fake-Adapter), alle Routen deaktivieren (C1: Lesetools + Admin-Write funktionieren, 3× `NO_ELIGIBLE_MODEL`/`not_sent`/`attempts=0`, keine Orders/Reservierungen, Status/Precheck `selected=[]`), Reaktivierung aus all-disabled (D1), beliebige Reihenfolgen/Cloud-first (E1–E4), Cloud-Gates (E5), ohne Neustart (F1: PID 14080, Revision 17, 1× `worker-mcp started`), Persistenz über zwei echte Neustarts mit `WORKER_CONFIG_FILE` (G1a/G1b, G2a/G2b), Negativkontrolle ohne Datei (G3: `persisted:false`, nach Neustart verloren), Status/Precheck/Execute-Konsistenz (E1–E5, G1b, G2b, H1–H4), kein Fallback/keine Doppelbuchung (H1 Cloud-first-500, H2 lokal-500, H3 Timeout, H4 Erfolgs-Replay, I1 Ledger).
- **Ehrliche Qoder-Grenze:** Qoder ist konfigurier-/priorisier-/deaktivier-/reaktivierbar und persistent, im echten Prozess aber `unavailable` (`PROVIDER_QUOTA_UNVERIFIED: no headless quota interface`, W-P2-8); E3 erwartet daher regelbasiert „Qoder falls verfügbar, sonst OpenRouter" und beobachtet OpenRouter. Die Qoder-Auswahl selbst ist nur durch Go-Tests mit Mock-Probe belegt. Weder Report noch Abschlussbericht behaupten einen realen Qoder-Dispatch. **Kein Überclaim.**
- **Grenzen:** Loopback-Stubs, keine reale Cloud/Qoder/NAS; CK-Admin-Freischaltung nicht Teil des Worker-Prozesses; `worker_usage_get` in PascalCase und `worker_status`-Order-Schema ohne `data_class` sind dokumentierte Beobachtungen ohne Release-Blocker. **Nicht** im Harness: Docker-Image, E2E 150/150.

### 4.2 Admin-Aktivierung

- `V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md` und `prepared/admin-activation/README.md` sind konsistent: **vorbereitet, nicht angewendet, nicht freigegeben; Admin-Write bleibt deaktiviert; B10 NO-GO.** Keine Tokens/Mounts/Allowlists/Grants gesetzt.
- Die zwei harten Grenzen sind konkret belegt: (1) zentraler NAS-Konfigurationsweg kann CK-Secret-Mounts/String-Env nicht setzen (`validate_overlay` nur Integer-Env, `volumes`/`command`/`network_mode` abgelehnt; manuelles Compose-Recreate → unmanaged, Backup-/Lifecycle-Verlust, keine Re-Adoption); (2) OAuth-Admin-Grant-Fähigkeit des persönlichen ChatGPT-Connectors ist nicht qualifiziert (Admin-Scopes nicht beworben, keine Scope-Auswahl, nur ChatGPT-CIMD, keine DCR; „getrennter Admin-Connector" nur als weiterer ChatGPT-CIMD-Connector denkbar).
- F8 ist ehrlich als Restgrenze dokumentiert: `sub` = ein OAuth-Benutzer; Trennung nur über `client_id`/Owner-Digest und je Grant ausgestellte Scopes; gleiches `(sub, client_id)` → Allowlist/Audit grant-blind; „Codex admin-frei" ist Verfahrensregel, keine Server-Clientbindung. Rückweg: `revoke` je Familie/`revoke-all`, Alt-Grants überleben Reconnect (Refresh bis 730 Tage), Env-/Mount-Rücknahme braucht CK-Neuerstellung, Image-Rollback entfernt keine Mounts/Grants, OAuth-Volume/Signing-Key erhalten, kein `down -v` – im README §8 korrigiert/ergänzt und im Report bewertet.
- **Hinweis (kein Widerspruch):** Die Runtime-Evidenz-Snapshots (`red/green-meta.json`, `red/green-result.json`) führen den Admin-Report noch mit dem Worktree-Stand `a259aab7…` (Laufzeit-Snapshot vor der reinen redaktionellen Korrektur Go 1.27.4→1.27.5/Diff-Formulierung); finaler Admin-Report ist `70e15177…`, in `release-composition.json`, `AP_E_DEPLOYMENT_FACTS.json`, `prepared/README.md` und im Abschlussbericht referenziert/dokumentiert. Die 16 Runtime-Dateien blieben unverändert; kein Sachwiderspruch.

---

## 5 · Release-Identität und Unterlagen (unabhängig nachgerechnet)

### 5.1 Git-/Payload-/Image-Identität

| Gegenstand | Unabhängig ermittelt | Übereinstimmung |
|---|---|---|
| Commit/Parent/Tree | `919caec2b692…` / `136a9c96e77d…` / `8f796eec8e74f2f640145f94478e438bac043dd5` | ja |
| Geänderte Dateien | genau 6 (`internal/config/config.go`, `internal/config/config_test.go`, `internal/execute/cloud_scenarios_test.go`, neu `internal/execute/provider_order_scenarios_test.go`, `internal/pool/pool.go`, `internal/pool/pool_test.go`); Diff leer für `Dockerfile`, `go.mod`/`go.sum`, `cmd/`, `internal/ledger`, `internal/admin`, `internal/provider`, `internal/execute/service.go`, `internal/wiring`, `internal/mcpx`, `internal/policy`, `internal/auth`, `internal/httpx`, `internal/money`, `internal/adapter` | ja; **keine 11 Dateien** – die korrigierte 6-Dateien-Angabe in `WORKER_REVISION_UPDATE.md:15,41` und `verify.json:10-26` ist korrekt |
| Dockerfile | SHA-256 `05ea2026e0b17603250af37b0634e5c3c86c345c822cefd9751db8e2573e3bf8`, 2380 B, identisch `RECIPES["worker-mcp"]` | ja |
| Payload (CK `local_cli.source({}, "worker-mcp", 919caec)`) | SHA-256 `2ae11011c2678002f15363d1edb51f87be4a49f4e2ac19893fc04106e41f7e1a`; 98 Dateien; 1.272.859 Quellbytes; 1.700.961 Payloadbytes; kein CRLF | ja (selbst mit `D:\mcp-server\nas-admin\local_cli.py` und `ops.encode` berechnet) |
| Image-ID / Config-Digest | `sha256:e39c0aacfee181ae08a9ac87d10ebec7ae0c918d8620069e4e3a1b180d723547` / `sha256:f08c79600d7fbcd54c36d3eefa5c664fc0c64532fae5558481dfb8146381b594` | ja; Config-Digest als Config-Blob `blobs/sha256/f08c7960…` im eigenen `docker save`-Layout verifiziert (Config: `amd64/linux`, User `10001:10001`, Labels `revision=919caec…`, `version=git-919caec2b692`, `worker-mcp.ledger-downgrade=3-to-2`, Entrypoint/CMD/Env wie dokumentiert) |
| Binary | `/usr/local/bin/worker-mcp`, 14.340.256 B, SHA-256 `be95b9d07bb4d8e497ee65b5a9bdf538da655e7472f34f84202483154507e011` | ja; Hash im laufenden Image geprüft **und** aus kanonischem LF-Export (`local_cli.source`) mit Go 1.27.5, `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOFLAGS=-mod=readonly`, Flags `-trimpath -buildvcs=false -ldflags '-s -w -X main.version=git-919caec2b692'` **bytegleich selbst gebaut** |
| Trivy/SBOM | 2 Results (Alpine 3.23.8 mit 18 OS-Paketen; Go-Binary), 0 Vulnerabilities, 0 Secrets; CycloneDX 38 Komponenten, 0 Vulnerabilities | ja (JSON selbst geparst; Artefakt-Hashes in `verify.json` stimmen mit den Dateien) |
| Worker-Smoke | 10/10 PASS | ja (`worker-smoke-10-e39c0aac.out`) |
| Docker-Downgrade-Test | `DOCKER_DOWNGRADE_TEST_PASSED` mit Tag `worker-mcp:v0.0.6` = `e39c0aac…`: Schema 3→2, Backup Schema 3/`integrity=ok`, v0.0.5-Binary liest Schema 2, `held` → Exit 1 ohne Backup/Änderung | ja; Skript `docker_downgrade_test.ps1` selbst nachgefahren (Exit 0, gleiche Ausgabe, Log `%TEMP%\counter-review\docker-downgrade-cr.log`); Script nutzt `worker-mcp:v0.0.6`, das auf `e39c0aac…` zeigt |
| Leerer Ledger/Reale Umgebung | nicht geprüft | offene Grenze (nur NAS real) |

### 5.2 Pläne, Rezepte, Update-Bundle

- **Keine gefälschten Plan-Hashes:** Alle 7 archivierten `plans/plan-*.json`-Hashes habe ich mit `control.approval(status, action, service, payload)` aus der gespeicherten Status-/Payload-Struktur **exakt nachgerechnet** (`d8efb84d…` Worker-Build, `1f42768e…` CK-Build, `87331354…`/`d07d1f97…` Backup, `74edd014…`/`8c2ee2b3…` Restore, `2f1cc1e8…` CK-Rollback). Der Bindungsnachweis aus `plans/README.md:33` (alter Status + erwartetes `artifacts` → `4a3ccad6…`) reproduziert exakt. **Kein** Plan für das neue Ziel `919caec` ist abgelegt oder behauptet; `plans/README.md` erklärt die Nicht-Ausführbarkeit vor Update und Ungültigkeit danach korrekt; `pre_update_plan_hashes` in `release-composition.json` sind als historisch gekennzeichnet.
- **Rezepte/Update unverändert:** Worker-Dockerfile unverändert → `RECIPES`, `ARCHIVED_RECIPES`, Launcher, `INSTALLED_ARTIFACTS`, Update-Bundle `19d2c4e3…` (125.748 B) und Installer `4b29b8f7…` (119.809 B) reproduzieren mit CK `local_cli.update_bundle`/`bundle`/`expected_artifacts` exakt; `expected_artifacts` = die acht dokumentierten Hashes. Keine CK-/NAS-Codeänderung; kein NAS-Update.
- **Release-Unterlagen konsistent:** `release-composition.json` (b64b4da9…) bindet Worker `919caec`/`e39c0aac…`/`2ae11011…`/`f08c7960…`, CK unverändert `d455e6d`/`834087b4…`, `provider_order` (implemented, Standard 10/20/30, Gates, Qualifikation, Grenzen), `unchanged_by_pool_patch`, Historie `ec4abac`/`ba361dbb…`, Produktions-Snapshot v0.0.5; alle 14 `evidence_index`-Pfade existieren und sind im Root-MANIFEST; `references_outside_root_manifest` nennt Admin-Report (`70e15177…`), Runtime-Report (`87352b6c…`), Harness (`e702afcd…`) und Admin-README (`321ee36e…`) korrekt.
- **Manifeste (final, 16.12.2026 04:18:19):**
  - Root-`MANIFEST.sha256`: SHA-256 `6a30dcff50d276290d7ab9d49871e2b19cccabe1d0ff9f27dcc249cc5e5e0bc4`; **81 Einträge, 0 Duplikate, 0 fehlend, 0 Mismatch, 0 ungelistete Dateien**; keine Datei neuer als das Manifest (außer `prepared/MANIFEST.sha256`, das designgemäß nicht im Root-MANIFEST ist).
  - `prepared/MANIFEST.sha256`: SHA-256 `893ce3a1c22244eaa82daf6c29bb23344170712d91a5e188a8ecea1007a1f950`; **7/7 ok**, 0 fehlend/Mismatch/ungelistet; keine Datei neuer als das Manifest.
  - `WORKER_REVISION_UPDATE.md` (92332c34…): 6-Dateien-Liste korrekt; Commit-/Image-/Payload-/Binary-/Scan-/Race-/Smoke-/Downgrade- und Restlücken-Angaben stimmen mit meinen Nachrechnungen; die zuvor gemeldete falsche „11 Dateien"-Liste ist bereinigt.
- **Evidenz-Staleness:** Historische Dateien sind in `evidence/qualification/README.md`, `evidence/security/README.md`, Addenda in `AP_E_REPORT.md`/`APD_E2E_REPORT.md`/`APE_QUALIFICATION_REPORT.md` und `verify-summary.json` (64-stelliger Dockerfile-Hash) als historisch markiert bzw. korrigiert; `worker-ba361dbb…`/`ec4abac…` werden nur noch als überholt geführt. `worker-e39c0aac-verify.json` enthält den aktualisierten Downgrade-Hinweis (finale e39c0aac-Ausführung nach Ersterstellung bestanden) – der zwischenzeitliche Widerspruch ist behoben.

---

## 6 · Doku-Gegenprüfung

- **Keine liegengebliebenen „in Erstellung"/TBD/TODO-Stellen** in Worker-Doku, Deployment-Ablage oder `prepared/*`; `V0_0_6_FINAL_COMPLETION_REPORT.md` existiert (geprüfte Fassung SHA-256 `5e0e109ea1cdb74a5a6f602b36874ba307a92ae5554d61e421a572298d44b818`; vom Lead ggf. nach dieser Prüfung noch redaktionell angepasst). Alle Verweise `V0_0_6_FINAL_CHANGE_REVIEW.md` (Abschlussbericht Z. 6/84/96) werden mit diesem Bericht aufgelöst; der Abschlussbericht ist inhaltlich konsistent mit meinen Nachrechnungen (Identität, 6 Dateien, Runtime 23/23 vs. 14/23, Manifeste 6a30dcff…/893ce3a1…, Admin-Report 70e15177…, Qoder-/Admin-/E2E-Grenzen, keine Prod-Freigabe).
- **Keine Überclaims:** Qoder wird nirgends als live qualifiziert oder real dispatcht dargestellt (W-P2-8 und „Qoder bleibt aus" in README, ARCHITECTURE, DEPLOYMENT, ROADMAP, CHANGELOG, HANDOFF, AGENTS, Reports); Admin wird überall als „vorbereitet, nicht ausgeführt; Admin-Write aus; B10 NO-GO" beschrieben; „freie Reihenfolge" wird als implementiert/qualifiziert, aber im ersten Deployment **nicht angewendet** und Cloud-first erst nach Live-Qualifikation/Freigabe dargestellt; reduzierte Lieferung (keine Qoder-/OpenRouter-Live-Qualifikation, keine reale Credit-Einsparung) ist in ROADMAP/CHANGELOG/Deployment/AGENTS klargestellt.
- **Aktualität:** README (Zeile 5), ARCHITECTURE (`Umsetzung in v0.0.6`, Z. 100-111), DEPLOYMENT (Z. 26-68: Endkandidat, Freie Reihenfolge, Laufzeitsteuerung, Admin vorbereitet, §3.2-Korrekturen), CHANGELOG (Z. 7-79), ROADMAP (Z. 20, 41, 70), HANDOFF (Z. 5-7), AGENTS (Z. 11), `config.env.example` (Z. 85-121) nennen konsistent `919caec`/`e39c0aac…`/`f08c7960…`/`2ae11011…` und markieren `ec4abac`/`ba361dbb…` als überholt; `prepared/README.md`, `prepared/provider-order-runtime.md`, `prepared/provider-priority.env.example` sind auf „implementiert und qualifiziert, im ersten Deployment nicht angewendet" aktualisiert; `prepared/admin-activation/README.md` bleibt korrekt „nicht ausgeführt"; `release-composition.json` `docs_note` beschreibt den Snapshot vor dem Docs-Commit (nach dem Commit historisch, unkritisch).
- **Historische Reviews:** `V0_0_6_FINAL_RELEASE_REVIEW.md` ist der Review-Stand auf `136a9c9`/`ec4abac` (dort „fest codierte lokale Vorrangstufe", „minimaler Patch nicht implementiert", NO-GO für freie Reihenfolge/Admin). Er wird in Abschlussbericht/README/AGENTS korrekt als Ausgangspunkt geführt; die aktuellen Abschnitte ersetzen ihn. Empfehlung (F-07): kurzes Kopf-Addendum im Review, damit die Aussagen nicht isoliert als aktuell gelesen werden.
- **Restliche Altbezüge:** Suche nach `fest codiert`/`nicht umgesetzt`/`lokal-first` findet nur historische Berichte (FINAL_RELEASE_REVIEW, AP-E/AP-D mit Addenda), den historischen ROADMAP-Abschnitt (mit ausdrücklichem Historisch-Hinweis) und den korrekten H1/H2-Kontext („Lokal-first" als Szenario-Bezeichnung). Keine aktuelle Aussage „lokal-first fest codiert" oder „freie Reihenfolge nicht unterstützt".
- **Commit-Hygiene:** `ck-oauth-work/` liegt untracked (lokale CK-Arbeitskopie vom 14.12.2026) im Worker-Repo und darf **nicht** in den Docs-Commit; `scripts/provider_order_runtime_qual.py`, `docs/reviews/V0_0_6_{FINAL_RELEASE_REVIEW,PROVIDER_ORDER_QUALIFICATION,ADMIN_ACTIVATION_QUALIFICATION,FINAL_COMPLETION_REPORT,FINAL_CHANGE_REVIEW}.md` sind neu/untracked und gehören gezielt in den Docs-Commit (F-08).

---

## 7 · Findings

**Blockierende Findings: keine.** Zwei Evidenz-/Doku-Inkonsistenzen wurden während der Prüfung gemeldet und vor Abschluss behoben; die übrigen Punkte sind niedrige Schwere/Hinweise oder offene, bereits dokumentierte Grenzen.

| ID | Schwere | Blockierend | Status | Fundstelle | Beschreibung | Empfehlung |
|---|---|---|---|---|---|---|
| F-01 | niedrig | nein | **behoben** | `V0_0_6_PROVIDER_ORDER_QUALIFICATION.md` §4/§5.5/§5.6 (alte Zeilen 74–77, 118, 121–122); `green-result.json` | Report nannte PIDs 9024/29856/30416 und „dreimal nach den Neustarts"; finale Evidenz: 14080→25808→17952, 3 Starts = 1 vor + 2 nach zwei Neustarts. | Behoben (neuer Report-SHA `87352b6c…`); Evidenz-Hashes unverändert. |
| F-02 | niedrig | nein | **behoben** | `evidence/security/worker-e39c0aac-verify.json:183` (alte Fassung); `release-composition.json` `evidence_index.runtime_qualification` | (a) verify.json behauptete „no new downgrade run with e39c0aac was executed", obwohl der e39c0aac-Downgrade-Test bestanden ist (Widerspruch zu Log/README/WORKER_REVISION_UPDATE); (b) `runtime_qualification` war kein reiner Pfad (`…/ (16 Dateien, FINAL)`). | Behoben: verify.json `consequence` aktualisiert (`2bd4c171…`), Pfad bereinigt (`b64b4da9…`); Root-MANIFEST neu `6a30dcff…` (81/81). |
| F-03 | niedrig | nein | offen, **vorbestehend** | `internal/pool/pool.go:353-356, 445-446, 276-301, 487-492, 514-529` | Suitability/Precheck proben nicht: bei stale-negativer lokaler Route + verfügbarer Cloud-Route kann `selected=local` gemeldet werden, während `SelectOrder` vorab probt und bei weiterhin down die Cloud-Route wählt. Auf `136a9c9` identisch reproduziert; nicht durch `919caec` eingeführt; nicht in neuen Tests; Stale-Fenster durch Refresh 30 s/StaleAfter 60 s begrenzt. | Follow-up (v0.0.7): Stale-Hinweis/„pre-flight required" in Suitability/Precheck oder Probe; kein Blocker. |
| F-04 | Hinweis | nein | akzeptierte Semantik | `internal/pool/pool.go:276-301, 353-356`; `internal/pool/pool_test.go:756-819` | Cloud-first: stale-negative Cloud-Route bleibt eligible und wird ohne erneute Probe vor frisch verfügbarer lokaler Route gewählt; Vorabprobe nur für stale-negative lokale Kandidaten. Entspricht „stale negative = unbekannt, bleibt eligible" (vorbestehend, durch freie Reihenfolge auf Cloud-first ausgedehnt). | Als Betriebsnotiz führen (keine Codeänderung); ggf. in Doku zu Stale-Semantik erwähnen. |
| F-05 | niedrig | nein | offen (Testklarheit) | `internal/execute/cloud_scenarios_test.go:261-263, 388-389, 470-472` | Ältere Szenarien führen die lokale Route mit Priorität 100 gegen Cloud 5/10 (lokal jeweils down); Assertions korrekt, Testdaten suggerieren aber „lokal vor Cloud" statt Standard 10/20/30. | Optional auf 10/20/30 normalisieren. |
| F-06 | niedrig | nein | offen (Testlücke, nicht blockierend) | `internal/pool/pool_test.go:491-551, 587-657` | Tie-Breaker (Cost/Qualität/Name) sind nur für `SelectOrder` direkt getestet, nicht für Suitability-Gleichstand; der alte kombinierte Fall „`min_quality` über lokal ohne `cloud_allowed` → Refusal" ist nicht mehr direkt assertiert. Meine Proben bestätigen beides. | Optional Follow-up-Tests; kein Blocker. |
| F-07 | niedrig | nein | offen (Doku-Historie) | `docs/reviews/V0_0_6_FINAL_RELEASE_REVIEW.md:9, 122, 198, 207, 415` | Historischer Review auf `136a9c9`/`ec4abac` mit „nicht implementiert"/NO-GO für freie Reihenfolge, ohne Kopf-Addendum; aktuelle Doku/Abschlussbericht rahmen ihn korrekt als Ausgangspunkt. | Optional Addendum „§3.4/§8 durch `919caec` erledigt; Aussagen beziehen sich auf `ec4abac`". |
| F-08 | Hinweis | nein | offen (Commit-Hygiene) | `D:\worker-mcp\ck-oauth-work/` (untracked, 14.12.2026); `scripts/provider_order_runtime_qual.py`, neue Reports | Lokale CK-Arbeitskopie darf nicht in den Docs-Commit; neue Reports/Skript gehören gezielt hinein. | Gezielt `git add`; `ck-oauth-work/` nicht committen. |
| F-09 | Hinweis | nein | offen, **dokumentierte Restgrenze** | `WORKER_REVISION_UPDATE.md:81`; Runtime-Report §6/§7; Admin-Report §10; Abschlussbericht §7 | E2E 150/150 und 44/44-Smoke nicht auf `919caec` wiederholt; Qoder real `unavailable` (W-P2-8); reale Cloud/Admin/ChatGPT/Codex/NAS nicht qualifiziert; Runtime-Snapshots nennen Admin-Report `a259aab7…` vs. final `70e15177…` (im Abschlussbericht als Snapshot-Hinweis dokumentiert). | Vor Produktivabnahme nachholen bzw. Betreiberentscheidung; kein Blocker für den Arbeitszweig-Endkandidaten. |

---

## 8 · Ergebnis je Kernanforderung

| Kernanforderung | Ergebnis | Beleg (unabhängig geprüft) |
|---|---|---|
| **Freie Reihenfolge** (harte Lokal-vor-Cloud-Stufe entfernt, eine Liste, Standard 10/20/30, explizite `PRIORITY` frei, Cloud-first möglich) | **Erfüllt** | Code `pool.go:215-324`, `:447-531`; Loader `config.go:600, 709-724`; RED/GREEN-Tests; eigene Proben (Cloud-first, Qoder→OR→lokal, Tie-Breaker, Cloud-Gate); Runtime E1–E4 |
| **Cloud-Gates unverändert** (`ENABLED`+`POOL`, `cloud_allowed`, explizite `data_class`, Budget/Kontingent, `operator_release`; Priorität umgeht sie nie) | **Erfüllt** | `wiring.go:47-50, 87-90`; `pool.go:263-270, 360-365`; `execute/service.go:785-801`; `admin/update.go:262-303`; eigene Negativproben (Cloud 1/lokal 100, `cloud_allowed=false`, fehlende Datenklasse, `min_quality` hoch); Runtime E5, B2/B3 |
| **Laufzeitsteuerung** (Einzelrouten, alle Routen aus, Reaktivierung, beliebige Reihenfolge/Cloud-first, ohne Neustart, persistent mit `WORKER_CONFIG_FILE`, MCP/Status/Admin bei allen Routen aus, Precheck/Execute konsistent, kein Fallback/Doppelbuchung) | **Erfüllt** (unter Betriebsvoraussetzungen: Admin-API aktiv, `WORKER_CONFIG_FILE`, Qoder W-P2-8) | Runtime GREEN 23/23 (von mir reproduziert), RED 14/23/9; eigene Execute-Proben (Pre-Send-Fehler, Timeout, Cloud-first-500, Replay, alle down); Go-Tests |
| **Suitability/Precheck vs. SelectOrder/Execute; Pinned, Blöcke, Capability, Kontext/Output, Qualität** | **Erfüllt** für frische Zustände; vorbestehende Stale-Abweichung F-03 | Gemeinsame `routeReasons`/Sortierung; `admin.go:345-354`; eigene Proben (Tie-Breaker, Pinned, Blöcke, Filter in beiden Reihenfolgen, Stale); bestehende Pinned-/Eligibility-Tests grün |
| **Testumstellung ohne Abdeckungsverlust** | **Erfüllt** mit kleinen Lücken F-05/F-06 | RED alter Stand: alle drei Pakete rot; GREEN neuer Stand; Baseline alter Tests grün; volle Suite 23 Pakete ok; Race 23 ok/526+470/0 Fehler/0 Race-Warnungen; Smoke 10/10 |
| **Keine Ersatzinferenz/Doppelbuchung; Replay unverändert** | **Erfüllt** | `execute/service.go:245-252, 423-430`; Tests `provider_order_scenarios_test.go:136-218`; Runtime H1–H4/I1; eigene Proben; Ledger-/Execute-Code unverändert |
| **Administrative Freischaltung vorbereitet, nicht ausgeführt; Grenzen ehrlich** | **Erfüllt als Vorbereitung; B10 NO-GO** | Admin-Report `70e15177…`, `prepared/admin-activation/README.md` `321ee36e…`; zwei harte Grenzen + F8 + Rückweg-Lücken; Admin-Write aus; keine Tokens/Mounts/Grants |
| **Tests/Evidenz** (Go/Race/Trivy/SBOM/Smoke/Downgrade, Qoder-Grenze) | **Erfüllt**; E2E 150/150 und 44/44-Smoke nicht auf `919caec` wiederholt (dokumentiert) | Go 23 Pakete; Race 526+470/0/0; Trivy 0/0; SBOM 38; Smoke 10/10; Downgrade selbst nachgefahren; Qoder W-P2-8 ehrlich getrennt |
| **Release-Unterlagen** (Identität, Manifeste, Rezepte/Update, Pläne, Doku) | **Erfüllt** | Identität/Payload/Image/Binary unabhängig nachgerechnet; Root-MANIFEST 81/81 (`6a30dcff…`), prepared 7/7 (`893ce3a1…`); Plan-Hashes nachgerechnet, keine gefälschten/neuen Pläne; Update-Bundle/Installer reproduziert; Doku konsistent |
| **Doku-Konsistenz/keine Überclaims** | **Erfüllt** (F-07 historischer Review optional) | Vollständige Suche: keine „in Erstellung"; keine „Qoder live qualifiziert"; kein „Admin aktiv"; alte `ec4abac`-Werte durchgehend als überholt markiert; aktuelle Identität konsistent |

---

## 9 · Offene Grenzen und Betreiberfreigaben (unverändert)

- **Deployment-Gates alle offen:** B1 (Modellstatus `unavailable`/Modellidentität), B2 (Sicherheitsentscheidung 48 CK-HIGH/12 CVEs + NAS-Image-Rescan/SBOM), B3 (Betreiberfreigaben Update `19d2c4e3…`/frische Pläne, Rettungszugang, Wartungsfenster, Tooling-Freeze, Admin/Qoder/OpenRouter aus), B4–B8 (lesende Ledger-Prüfung, Schema-2-/Schema-3-Restore-Proben, NAS-Build-Scans, Label-Nachweis, Mischtest, reale ChatGPT-/Codex-Abnahme, Rückweg), B9 (erster Schritt cloud-deaktiviert; Routen-/Admin-Konfiguration nicht angewendet; `WORKER_ROUTES`/`WORKER_CONFIG_FILE`/Admin-API nicht über den zentralen NAS-Weg setzbar), B10 (Admin-Aktivierung NO-GO).
- **Nicht geliefert/außerhalb:** reale Qoder-/OpenRouter-/Cloud-Qualifikation und -Aktivierung; reale Codex-Credit-Einsparung; reale ChatGPT-/Codex-Verbindungen; Admin-Tokens/Mounts/Allowlist/OAuth-Admin-Grant; reale NAS-Ausführung; E2E 150/150 + 44/44-Smoke auf `919caec`; 24-h-Beobachtung; Token-Rotation vor 12.01.2027; Qoder-W-P2-8 (v0.0.7-Pflicht vor Qoder-Aktivierung).
- **Reduzierte Lieferung** (ohne Qoder-/OpenRouter-Live-Qualifikation, ohne reale Credit-Einsparung, Admin nur vorbereitet) ist vom Betreiber zu bestätigen.
- **v0.0.5 bleibt produktiv**; kein Push/Deployment/NAS-Zugriff durch diese Prüfung.

---

## 10 · Gesamturteil

**GO (bedingt) für den Endkandidaten `919caec` und die finale Release-Vorbereitung im Arbeitszweig — kein blockierender Befund.** Die freie Provider-Reihenfolge ist korrekt und vollständig implementiert, die Laufzeitsteuerung über die bestehende Admin-API ist unabhängig reproduzierbar qualifiziert (GREEN 23/23; RED 14/23 mit 9 erwarteten Rot-Checks), Cloud-Gates/No-Fallback/No-Double-Booking sind unverändert wirksam, und Identität/Manifeste/Evidenz/Doku sind konsistent und unabhängig nachgerechnet.

**Bedingungen für den Docs-Commit/Freigabe des Arbeitszweigs:**
1. Docs-Commit enthält diesen Bericht, den Abschlussbericht, die neuen Reports/Skripte; `ck-oauth-work/` bleibt uncommittet (F-08). Falls `V0_0_6_FINAL_COMPLETION_REPORT.md` nach dieser Prüfung noch geändert wird, ist dessen finaler Hash erneut zu prüfen (geprüfte Fassung `5e0e109e…`).
2. Nach dem Docs-Commit `git diff 136a9c9..919caec` unverändert 6 Dateien; Arbeitsbaum sauber (bis auf bewusst nicht versionierte lokale Kopien); falls Evidenz/Manifeste nach dem 04:18:19-Stand noch verändert werden, Root-/`prepared`-MANIFEST neu verifizieren.
3. Der erste Deployment-Schritt bleibt **cloud-deaktiviert** (Single-Provider-lokal, Routen-/Admin-Konfiguration nicht angewendet, Precheck/Admin aus); Cloud-first/Cloud-Aktivierung erst nach separater Live-Qualifikation und Freigabe; Admin-Freischaltung bleibt B10 (NO-GO).

**Weiterhin NO-GO:** Produktivsetzung von v0.0.6, Cloud-/Qoder-/OpenRouter-Aktivierung, Admin-Freischaltung/Admin-Write, jeder NAS-Schreibschritt ohne B1–B8/B9/B10-Freigaben. Die aus F1 bekannten Produktionsblocker (Modellstatus, Sicherheitsentscheidung, Betreiberfreigaben, Ledger-/Restore-Nachweise, reale Abnahme) bleiben unverändert offen. **v0.0.5 bleibt produktiv bis zur bestandenen realen Abnahme. STOP.**

---

## Anhang A · Geprüfte finale Hashes

| Datei | SHA-256 |
|---|---|
| `D:\worker-ck-deployment\v0.0.6\MANIFEST.sha256` | `6a30dcff50d276290d7ab9d49871e2b19cccabe1d0ff9f27dcc249cc5e5e0bc4` (81/81 ok) |
| `D:\worker-ck-deployment\v0.0.6\prepared\MANIFEST.sha256` | `893ce3a1c22244eaa82daf6c29bb23344170712d91a5e188a8ecea1007a1f950` (7/7 ok) |
| `release-composition.json` | `b64b4da94d778be379fbafa741f4015a59079d67b9aca1734243a24e54f92954` |
| `evidence/security/worker-e39c0aac-verify.json` | `2bd4c171378dd3306ff90653677355692aa8ee756a2b6ac2f83013f6b832d9fd` |
| `evidence/deployment/WORKER_REVISION_UPDATE.md` | `92332c3460fb719e02ca9e34e53d94eb152725584d2e2c1d7f2fca545da563b2` |
| `evidence/deployment/AP_E_DEPLOYMENT_FACTS.json` | `62ec06cb7ffd6a1c5c57151065ca09bfa95a440c41d8a1f74c66ed3f126d6faf` |
| `prepared/README.md` | `95144e027485fcfe777cc1277c2536dee8d8005739f7cecd4440c7f9075cffa0` |
| `prepared/admin-activation/README.md` | `321ee36e3f92f26e5a7ab10adc87642fecd9b8d4d4f2a63c928fab74340f3142` |
| `docs/reviews/V0_0_6_PROVIDER_ORDER_QUALIFICATION.md` | `87352b6cbca0104e2abe696af5e8b84ed0b412cbf798538ebb86351eccb7df3b` |
| `docs/reviews/V0_0_6_ADMIN_ACTIVATION_QUALIFICATION.md` | `70e1517720a7c3a5a16d78a6bb769370e0a43fbb6669dd6ba3f37efc13c09620` |
| `docs/reviews/V0_0_6_FINAL_COMPLETION_REPORT.md` (geprüfte Fassung) | `5e0e109ea1cdb74a5a6f602b36874ba307a92ae5554d61e421a572298d44b818` |
| `scripts/provider_order_runtime_qual.py` | `e702afcdad95725e7b7564892d3eb230fa558031cc4f129cbaf110e7fcfb8e18` |
| Worker-Image `worker-mcp:v0.0.6` | `sha256:e39c0aacfee181ae08a9ac87d10ebec7ae0c918d8620069e4e3a1b180d723547` |
| Worker-Config-Digest / Binary | `sha256:f08c79600d7fbcd54c36d3eefa5c664fc0c64532fae5558481dfb8146381b594` / `sha256:be95b9d07bb4d8e497ee65b5a9bdf538da655e7472f34f84202483154507e011` |

## Anhang B · Reproduktionsskripte (nur `%TEMP%`, nicht im Repo)

- `%TEMP%\counter-review\compute_payload.py` – Tree/Changed/Dockerfile/Payload mit CK `local_cli.source` + `ops.encode`.
- `%TEMP%\counter-review\export_verify.py` – Config-Blob/SHA aus `docker save`-Layout, kanonischer Quell-Export.
- `%TEMP%\counter-review\verify_manifests.py` – Root-/`prepared`-MANIFEST vollständig, `evidence_index`, Report-Hashes.
- `%TEMP%\counter-review\verify_plans.py` – Nachrechnung aller archivierten Plan-Hashes + Bindungsnachweis `4a3ccad6…`.
- `%TEMP%\counter-review\wt-old` / `wt-new` – Worktrees mit eigenen Proben `counter_review_probe_test.go` (Pool/Execute); nach Abschluss entfernt, die Probe-Dateien bleiben in `%TEMP%\counter-review` erhalten.
- `%TEMP%\counter-review\rt-green`, `rt-red` – eigene Harness-Läufe (23/23 bzw. 14/23); `docker-downgrade-cr.log` – eigener Downgrade-Lauf.

**Schreibdomäne eingehalten:** Die einzige Änderung im Repo ist dieser Bericht. Keine Änderungen an `internal/**`, `scripts/**`, anderen `docs/**`, `D:\worker-ck-deployment\**` oder `D:\mcp-server\**`; keine Commits.
