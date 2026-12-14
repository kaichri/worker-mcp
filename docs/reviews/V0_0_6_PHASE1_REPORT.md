# Implementierungsbericht v0.0.6 Phase 1 — Pool und Capability-Vertrag

Stand: 14.12.2026, Arbeitszweig, **nicht produktiv gesetzt**. Kein NAS-Eingriff,
kein Deployment, keine Cloud-Aktivierung. Umfang gemäß ROADMAP v0.0.6 und
v0.0.6 · Provider-Vertrag, beschränkt auf Phase 1 („Dynamisches Routing“ und
„Generischer Provider-Capability-Vertrag“).

## Geliefert

### Generischer Provider-Capability-Vertrag (`internal/provider/capability.go`)

- `Capabilities` beschreibt je Route: Abschlussgründe mit Semantik
  (`distinct`/`ambiguous`), Kontext- und Ausgabegrenzen, akzeptierte
  Reasoning-Level und bestätigte Usage-Felder.
- Nicht bestätigte Fähigkeiten stehen namentlich in `Unknown`
  (`finish_reasons`, `context_tokens`, `max_output_tokens`,
  `reasoning_efforts`, `reports_input_tokens`, `reports_output_tokens`,
  `reasoning_tokens`, `transport_aborts`, `subprovider_origin`). Ein Provider
  ohne Vertrag behauptet nichts; das Service-Verhalten fällt auf v0.0.5
  zurück.
- Optionale Schnittstelle `Capabler`; bestehende Adapter bleiben ohne Vertrag
  lauffähig.

### Mehrdeutiges `stop` (Basalt-Befund)

- Der lokale Adapter legt `stop` standardmäßig als `ambiguous` aus
  (`WORKER_ROUTE_<N>_STOP_SEMANTICS` bzw. `WORKER_LOCAL_STOP_SEMANTICS`,
  Werte `ambiguous`/`distinct`).
- Klassifikation im Execute-Service: `stop` mit leerer Antwort ist auf einer
  Route mit mehrdeutigem `stop` ein `OUTPUT_TRUNCATED` („empty answer on a
  route that reports completion ambiguously“) statt `OUTPUT_INVALID`. Eine
  Route ohne Vertrag behält das v0.0.5-Verhalten (`OUTPUT_INVALID`). Positiv-
  und Negativtest in `TestAmbiguousStopOnEmptyAnswerIsTruncated`.
- Nicht leere Antworten auf einer mehrdeutig-`stop`-Route bleiben nutzbar und
  `complete` mit `status: ok` (v0.0.5-Kompatibilität, strikte Ablehnung würde
  jede Basalt-Textantwort zurückweisen), aber die Vollständigkeitsaussage ist
  nicht mehr still: die Antwort trägt die Unsicherheit
  `finish_reason "stop" is ambiguous on this route; a cut-off cannot be
  excluded`. Strenge Verbraucher können eine leere `uncertainties`-Liste
  verlangen. Ein gültiges JSON beweist strukturelle Vollständigkeit; die
  Unsicherheit wird dennoch gesetzt, weil ein Abschnitt exakt an einer
  Objektgrenze theoretisch nicht erkennbar ist. Nachweis in
  `TestAmbiguousStopWithUsableAnswerStaysComplete`.

### Lokale Modell-Allowliste (wechselnde Engines, Basalt/Maya)

- `WORKER_ROUTE_<N>_MODELS` (Kommaliste) bzw. `Models` in `local.Config`
  erlaubt mehrere Modelle an einem Endpoint; `WORKER_ROUTE_<N>_MODEL` bleibt
  die stärkste Aussage (festes Modell).
- Die Probe wählt aus dem Katalog das erste erlaubte Modell, das als geladen
  gemeldet wird, in konfigurierter Reihenfolge; kein erlaubtes Modell oder
  keines geladen → `PROVIDER_MODEL_MISMATCH` bzw. `PROVIDER_UNAVAILABLE`
  (Fail-fast vor dem Versand). Die Inferenz prüft die Antwortmodellidentität
  gegen die Allowliste und lehnt Fremdmodelle ab.
- **Engine-Wechsel zwischen Probe und Inferenz:** die Inferenz geht an das
  zuletzt gewählte Modell; antwortet ein anderes erlaubtes Modell, wird die
  Antwort mit seiner gemeldeten Identität akzeptiert, ein Fremdmodell wird
  abgelehnt (`TestEngineSwapBetweenProbeAndInfer`). Ein Ersatz-Modellaufruf
  findet nicht statt.
- **Modellspezifische Kontextgrenze:** im Allowlisten-Modus übernimmt die
  Route die kleinere der beiden Grenzen — konfigurierte Routengrenze und der
  vom Katalog für das gewählte Modell gemeldete Kontext — und lehnt Aufträge
  jenseits der gemeldeten Grenze vor dem Versand ab
  (`TestAllowlistRouteAdoptsTheSmallerReportedContext`). Ein festes Modell
  behält die strenge v0.0.5-Ablehnung bei übergroßer Konfiguration.
  Output-Limits und Reasoning-Unterstützung bleiben Routenkonfiguration; der
  Vertrag weist sie ohne Bestätigung als unbekannt aus.

### Routen-Pool (`internal/pool`)

- Routenmodus über `WORKER_ROUTES` (Kommaliste) mit
  `WORKER_ROUTE_<N>_{KIND,BASE_URL,MODEL,MODELS,CONTEXT_TOKENS,QUALITY,PRIORITY,COST_RANK,ENABLED,POOL,REASONING_EFFORT,ALLOWED_REASONING_EFFORTS,CALL_TIMEOUT_MS,DIAL_TIMEOUT_MS,STOP_SEMANTICS,ALLOWED_NETS}`.
- Jede aktivierte lokale Route erhält ein gepinntes Profil mit dem Routennamen;
  das Default-Profil wählt dynamisch.
- Auswahl ist deterministisch aus Auftrag und Snapshot: Filter nach
  Pool-Mitgliedschaft, Qualität, Reasoning-Level, Kontextpassung
  (Bytes + 64 Margin + Ausgabebudget ≤ Kontextgrenze), Ausgabegrenze,
  Verfügbarkeit und Ledger-Routensperren; Ordnung nach Priorität, Kostenrang,
  Qualität absteigend, Name. Nachweis: 100 Wiederholungen desselben Snapshots
  wählen dieselbe Route (`TestSelectIsDeterministicForTheSameSnapshot`).
- Hintergrundproben (Standard alle 30 s, Probe-Timeout 10 s, Dial-Timeout des
  Adapters bindet früher) markieren Routen unavailable/available mit
  Übergangs-Log; Zustandswechsel werden protokolliert. Auswahl nutzt den
  letzten Stand (Fail-fast) und sendet niemals selbst
  (`TestSelectionNeverSends`).
- **Veraltete Zustände und Fail-fast in zwei Ebenen:** eine Route mit
  veraltetem „verfügbar“-Stand bleibt wählbar, bis die nächste Probe
  widerspricht; der Fail-fast des Auftrags greift dann im Preflight
  (Kataloglesen vor dem Versand, Dial-Timeout des Adapters begrenzt die
  Wartezeit). Bekannt „nicht verfügbar“ scheidet die Route sofort aus und
  kehrt nach der Wiederherstellung in den Pool zurück
  (`TestStaleAvailabilityStillSelectsButPreflightCatches`).
- Ledger-Routensperren werden beim Pool-Bau geladen und im Hintergrund
  aufgefrischt; gesperrte Routen scheidet die dynamische Auswahl aus, nach
  Freigabe kehrt die Route in den Pool zurück
  (`TestBackgroundLoopRefreshesStatesAndBlocks`). Gepinnte Profile umgehen die
  Pool-Sperre absichtlich; das Ledger meldet weiterhin `ROUTE_BLOCKED`.
- Cloud-Routen (`openrouter`, `qoder` als `WORKER_ROUTE_<N>_KIND`) sind
  erkennbar, aber im Routenmodus nicht aktivierbar (Konfigurationsfehler) und
  niemals Mitglieder des dynamischen Pools
  (`TestSelectNeverUsesCloudRoutes`, `TestRoutesModeRefusesAnEnabledCloudRoute`).
- Der v0.0.5-Einzelprovider wird intern als eine gepinnte Route in denselben
  Pool-Pfad geführt; Legacy-Konfigurationen verhalten sich unverändert.

## Messstand

Frisch gemessen am 14.12.2026 (`go test ./... -count=1` auf Windows): **20
Pakete ok, 338 Testfunktionen bestanden, 0 Fehler**; `go build` und `go vet`
räumen.

**Race-Messung im lokalen Linux-Docker-Testcontainer** (golang:1.27.4-alpine,
GCC nachinstalliert, `CGO_ENABLED=1 go test -race -count=1 ./...`): **20
Pakete ok, 0 Datenrennen.** Der erste Lauf fand ein reales Datenrennen im
Pool: `SelectOrder` las den Zustands-Map nach dem Freigeben des Lesesperre
weiter, während Hintergrundproben in denselben Map schrieben. Behoben durch
eine Wertkopie des Zustands-Maps unter der Lesesperre in `SelectOrder`
(internal/pool/pool.go); der fehlerhafte Testlauf und die Korrektur sind Teil
dieses Berichts. Ein erster Race-Befund in `TestBackgroundLoop…` lag im Test
selbst (ungeschützte Zählmap) und wurde im Test behoben.

Neue Negative Tests u. a.: Auswahl versendet nichts, Auswahlfehler reserviert
nichts (Wiederholung derselben Auftrags-ID bleibt erstversucht), gesperrte
Route wird übersprungen, Cloud wird nie dynamisch gewählt, Fremdmodell wird
abgelehnt, aktivierte Cloud-Route wird abgelehnt, ungültiger/doppelter
Routenname wird abgelehnt.

## Grenzen und Offenes

- Parallelität, Batches, Fallbacks, Kontingente und Metriken sind gemäß
  ROADMAP getrennt zu qualifizieren und in Phase 1 nicht enthalten.
- Der dynamische Pool enthält nur lokale Routen; ein `cloud_allowed`-Auftrag
  wird weiterhin lokal bedient oder abgelehnt, nie an Cloud weitergeleitet.
- Transportabbruch-Semantik bleibt im Vertrag als `Unknown` ausgewiesen; der
  `Sent`-Flag-Mechanismus von v0.0.5 läuft unverändert weiter. Nach
  erfolgtem oder unklarem Dispatch gibt es keinen Ersatz-Versuch: ein
  Inferenzaufruf pro Auftrag, Fehler mit `Sent`/`ResponseReceived` enden als
  `possibly_sent`/`sent` ohne Wiederholung (v0.0.5-Vertrag, im Service-Pfad
  verifiziert).
- 32K/64K-Kontextfreigaben je Route sind nicht Gegenstand dieser Phase.
- Die Race-Messung läuft im lokalen Linux-Container, nicht auf der NAS; ein
  Produktionsnachweis bleibt Teil des späteren v0.0.6-Deployments über die
  zentrale NAS-Verwaltung.
