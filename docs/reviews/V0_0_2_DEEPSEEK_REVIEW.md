# Worker MCP v0.0.2 – Unabhängiger Code- und Security-Review

**Prüfer:** DeepSeek Flash (unabhängig von der Umsetzung; die Implementierung lag bei MiniMax M4) · **Datum:** 13.12.2026 · **Basis:** a8eecd0 (v0.0.1, letzter geprüfter Stand) → 6af4c0c (v0.0.2). Geprüfte Commits: `fe8034d` (Credit-Einheit und Ledger-Erweiterung), `86f3308` (Qoder-Adapter), `6af4c0c` (Dokumentation). Der Arbeitsbaum lag beim Prüfbeginn sauber auf `6af4c0c`. Es wurden keine Provider-Aufrufe ausgeführt, keine Zugangsdaten gelesen, keine Anwendung geändert, keine Runtime-, NAS- oder Netzwerkänderung vorgenommen und keine Commits oder Pushes erstellt. Angelegt wurde ausschließlich diese Datei.

## 1 Ergebnisüberblick

Im geprüften Umfang (30 Dateien, +5308/−273 Zeilen) gibt es **keine CRITICAL- und keine HIGH-Befunde**. Die Kernaussagen des Implementierungsberichts treffen zu, einschließlich der beiden behobenen Fehler. Die Qoder-Route ist standardmäßig deaktiviert; das ist nach diesem Review weiterhin die richtige Betriebsart, weil die Sicherheitsgrenzen für den Qoder-Prozess im gemeinsamen Container nicht erzwungen sind.

| Bereich | Urteil | Kurzfassung |
| --- | --- | --- |
| 1. Bestehende v0.0.2-Implementierung | **GO** | Kein blockierender Codefehler. Qoder bleibt deaktiviert. Auflagen: M-2/M-3 (Dokumentation) vor der nächsten Freigabestufe. |
| 2. Implementierung der Container-Isolation | **GO zur Umsetzung in v0.0.2** | Kleinste sichere Architektur in Abschnitt 6 belegt: UDS statt TCP, kein veröffentlichter Port, Handshake, Core bleibt alleiniger Ledger-Schreiber. Egress-Durchsetzung bleibt ein offener Nachweis. |
| 3. Offline-Qualifikation Messschritt 4 | **GO (A-offline) / ausgesetzt (A-container)** | Stufe A-offline (A1–A4, A9–A11) sofort; A-container (A5–A8, A12) erst mit Container. Plan muss umklassifiziert werden (M-3). |
| 4. Authentifizierte Negativtests | **CONDITIONAL GO** | Erst nach Container und bestandener Stufe C; reduzierter Satz aus drei abrechenbaren und einem nicht abrechenbaren Aufruf, je einzeln freigegeben. |
| 5. Beaufsichtigtes lokales Dogfooding | **CONDITIONAL GO** | Nur Qoder-Route, nur `synthetic` oder schriftlich `approved`, eigene Instanz, Auflagen aus Abschnitt 9; M-1 vorher dokumentieren. |
| 6. Dynamisches Routing in v0.0.3 | **NO-GO für den Beginn jetzt / CONDITIONAL GO als Ziel** | Voraussetzungen: L-1 behoben, Dogfooding-Statistik vorhanden, Herstellerfragen geklärt. |
| 7. Produktiver Synology-Dauerbetrieb | **NO-GO** | Offene Nachweise (TLS/Proxy, zweites LAN-Gerät, Restore auf der NAS, 24 h, Egress, AVX2 der J4125, Retention). Gilt auch für Qoder nach der Container-Isolation. |

**Befunde:** 3 MEDIUM (M-1 bis M-3), 5 LOW (L-1 bis L-5), keine CRITICAL/HIGH. Ein HIGH-Kandidat wurde gesucht und nicht gefunden: Abrechnung, Unbekannt-Kontingent und Doppelbuchung sind an den kritischen Stellen abgesichert (Abschnitt 4). Die beiden MEDIUM-Dokumentwidersprüche sind keine Codefehler, blockieren aber die nächsten Freigabestufen.

## 2 Prüfmethode

### 2.1 Selbst ausgeführt

| Prüfung | Ergebnis |
| --- | --- |
| Vollständige Lektüre der drei Commits | 30 Dateien; Kernpfade `provider/qoder`, `ledger`, `execute` und `cmd/worker-mcp` vollständig, `policy` und `config` in den relevanten Abschnitten, Compose und Dockerfile vollständig gelesen |
| `gofmt -l .` | keine Ausgabe |
| `go vet ./...` | ohne Befund |
| `go test -count=1 ./...` | 13 Pakete grün; 377 startende Testfunktionen, davon 373 bestanden und 4 unix-spezifisch übersprungen, 0 fehlgeschlagen – deckungsgleich mit dem Bericht |
| `go test -race ./...` | in einem Linux-Container (Go 1.27.5, CGO aktiv, `--network none`, aktueller Arbeitsbaum eingebunden): alle Pakete grün, `provider/qoder` 37,387 s, keine Race-Warnung |
| `govulncheck` v1.11.0 | Go 1.27.5, DB-Stand 2026-12-11 21:51:05 UTC: „No vulnerabilities found.“ |
| `go.mod`/`go.sum` | gegenüber a8eecd0 unverändert |
| Semantikvergleich zu a8eecd0 | `execute`, `ledger`, `policy` gegen den alten Stand gelesen; OpenRouter-Pfad nicht abgeschwächt (Abschnitt 4.6) |
| Gezielte Ledger-Sonde | temporärer Test außerhalb des Produktivcodes: ungebundene Einheit mit berichtetem Betrag; Befund L-1 reproduziert; Datei danach gelöscht, Arbeitsbaum wieder sauber |
| Behobene Fehler | Data-Race beim Start, Prozessüberleben, Wiederholung eines verbuchten Fehlversuchs: im Code und in den Tests nachvollzogen |

### 2.2 Nur gesichtet, nicht selbst geprüft

Kein echter Qoder-Aufruf über Messschritt 3 hinaus, kein Kontenabgleich, kein TLS-/Proxy-Pfad, kein zweites LAN-Gerät, keine DS423+, keine 24-Stunden-Beobachtung, keine Restore-Probe auf der NAS, keine Client-Matrix. Diese Punkte tragen in den Urteilen Abschnitt 9 als offene Nachweise.

## 3 Befunde

### 3.1 MEDIUM

#### M-1 – Prompt als positionales Argument in `argv`

- **Datei:** `internal/provider/qoder/qoder.go:261-282`
- **Problem:** Der Auftragstext wird als letztes Argument an die CLI übergeben. Das Token ist korrekt nur in der Umgebung; der Prompt steht jedoch für die Laufzeit des Aufrufs in `/proc/<pid>/cmdline`.
- **Wirkung:** Jeder Prozess derselben UID und Root auf dem Host kann den Prompt lesen. Im heutigen Einzelcontainer ist das nur der Core selbst; nach der Container-Isolation zusätzlich Root auf der NAS. Für `synthetic`-Daten ist das vertretbar, für `approved`-Daten muss es dokumentiert und bewertet sein. Die Aussage in [SECURITY](../../SECURITY.md) Zeile 94 betrifft nur das Token und bleibt richtig; eine Aussage zur Prompt-Sichtbarkeit fehlt.
- **Beleg:** Flag-Set aus Messschritt 2/3; ein stdin-Weg für den Prompt ist nicht belegt. Die Sitzungssegmente-Analyse aus Messschritt 3 zeigt zusätzlich, dass die Laufzeit selbst prompttragende Dateien schreibt.
- **Kleinste Korrektur:** Keine Codeänderung in v0.0.2. In `SECURITY.md` und `DEPLOYMENT.md` festhalten: Prompt ist im Adaptercontainer für dieselbe UID sichtbar; nur der Adaptercontainer führt die CLI aus; Nachweis „kein Prompt in Core-Protokollen“ bleibt Pflicht. Als Frage an den Hersteller aufnehmen, ob `--print` den Prompt von stdin liest (dann argv-frei).
- **Regressionstest:** Keiner im Code; Abnahmekriterium in Stufe C: im Core-Container existiert kein Qoder-Prozess, im Adaptercontainer kein Core-Prozess.
- **Einstufung:** Kein Release-Blocker (Route deaktiviert). Vor Dogfooding mit `approved`-Daten zu dokumentieren; fließt in den Containerentwurf ein.

#### M-2 – Widersprüchliche Topologie-Aussagen in `DEPLOYMENT.md`

- **Datei:** `DEPLOYMENT.md:23` gegen `DEPLOYMENT.md:52` und `DEPLOYMENT.md:162`
- **Problem:** Zeile 23 erklärt die Sidecar-Frage für entschieden („Der Einzelcontainer reicht für das Qoder-Profil nicht aus“). Zeile 52 fordert weiterhin „Sidecar nur nach gesondertem Entscheid … erwägen“, Zeile 162 „separaten Adapter … erwägen“. Zusätzlich nennt Zeile 23 „eigenes gefiltertes Netz“, Zeile 162 „schmalen lokalen Socket“ – beides ist ohne die Aufteilung Kontrollkanal/Egress nicht vereinbar.
- **Wirkung:** Die Betriebsdokumentation gibt zwei verschiedene Planungsstände wieder. Wer Zeile 52/162 folgt, plant gegen die bereits getroffene Entscheidung; die Egress-Anforderung aus Zeile 23 bleibt unpräzise.
- **Beleg:** Wortlaut der drei Stellen.
- **Kleinste Korrektur:** Zeile 52 und 162 auf den Stand von Zeile 23 bringen: Isolation entschieden, Kontrollkanal UDS, getrenntes Egress-Netz, kein veröffentlichter Port. Formulierung aus Abschnitt 6 übernehmen.
- **Regressionstest:** Keiner; Dokumentenabgleich vor der nächsten Freigabestufe.
- **Einstufung:** Blockiert die Container-Planung, nicht den ausgelieferten Stand.

#### M-3 – Messschritt 4 ist in der jetzigen Fassung nicht ausführbar wie beschrieben

- **Datei:** `HANDOFF.md:19` und `HANDOFF.md:103` gegen `docs/poc/V0_0_2_STEP4_TEST_PLAN.md:61`; ferner `:101` (C4), `:102` (C5), `:73` (B5), `:77` (B9)
- **Problem:** (a) HANDOFF sagt „Stufe A ist offline ausführbar“, der Plan selbst sagt, dass A5–A8 und A12 einen Container voraussetzen, der die Grenzen erzwingt. (b) C4 fordert „kein gemeinsames Netz mit dem Core, kein Loopback zum Core“ – mit einem Kontrollkanal zwischen Core und Adapter, den der Plan an anderer Stelle nicht benennt. (c) C5 fordert eine Netz-Allowlist, nennt aber keinen durchsetzenden Mechanismus; Compose kann keine Ziel-Domains filtern. (d) B5 („Ausgabelimit“) ist als „technisch erzwungen“ klassifiziert, obwohl der Adapter nur Flags setzt und das Ergebnis begrenzt; ob die Laufzeit das Flag beachtet, ist genau die offene Frage. (e) B9 prüft Metadaten, nicht die Promptfreiheit der Sitzungssegmente.
- **Wirkung:** Die Freigabe „Stufe A offline“ ist zu weit; Stufe C ist ohne benannten Egress-Mechanismus nicht entscheidbar; B5/B9 erzeugen einen scheinbar stärkeren Beleg als tatsächlich vorhanden.
- **Beleg:** Wortlaut der genannten Zeilen; Messschritt 3 hat bereits gezeigt, dass `init` vier Werkzeuge meldet, obwohl `--tools` leer ist – gemeldete Oberfläche ist kein Unterdrückungsbeleg.
- **Kleinste Korrektur:** Stufe A splitten (A-offline: A1–A4, A9–A11; A-container: A5–A8, A12). C4 umformulieren: „Core über TCP nicht erreichbar; Kontrollkanal ausschließlich UDS.“ C5: Mechanismus benennen (Host-Firewall/nftables auf dem Testhost, Proxy oder Router-Regel) oder C5 als „nicht erzwingbar mit DSM-Bordmitteln“ führen. B5/B9 umklassifizieren. B2-Köder muss im Namensraum des Adaptercontainers laufen.
- **Regressionstest:** Keiner; Planrevision vor Ausführung.
- **Einstufung:** Blockiert Messschritt 4, nicht den ausgelieferten Stand.

### 3.2 LOW

#### L-1 – Berichteter Betrag einer ungebundenen Einheit zählt nicht im Monatsfenster

- **Datei:** `internal/ledger/ledger.go:411-415` (Reserve legt für Betrag 0 keine Reservierung an), `:535-552` (Settle aktualisiert nur vorhandene Zeilen), `:431-438` (Fenstersumme über Reservierungen)
- **Problem:** Wird ein Betrag berichtet, für den nie reserviert wurde (Bound 0), landet er am Versuch, aber nicht in der Monatssumme. Die Sonde ergab: berichtet 50 000 000 Nano-USD und 80 000 000 Nano-Credits, Monatsfenster USD 0, Credits 80 000 000 (nur die gebundene Einheit zählt).
- **Wirkung:** Theoretische Budgetlücke für verifizierte Routen mit Bound 0. Für Credit-Routen heute nicht erreichbar, weil `execute` gemischte Schätzungen ablehnt (`internal/execute/service.go:181-193`) und Creditschätzungen mit Bound 0 verwirft; für USD-Routen mit geprüfter Schätzung und Bound 0 wäre der Pfad denkbar. Die sichere Richtung (Held) ist nicht betroffen.
- **Beleg:** Temporäre Sonde gegen `Settle`/`Summary`, Ergebnis wie oben; Datei nach der Prüfung gelöscht.
- **Kleinste Korrektur:** In `Reserve` für beide Einheiten immer eine Reservierung anlegen (Betrag 0 statt `continue`) oder die Fenstersumme um berichtete Beträge ungebundener Versuche ergänzen. Kein Verhalten heutiger Routen ändert sich.
- **Regressionstest:** Sonde als regulärer Ledger-Test: ungebundene Einheit, berichteter Betrag, Erwartung Monatsfenster = berichtet; Gegenprobe mit gebundener Einheit unverändert.
- **Einstufung:** Spätere Verbesserung; Voraussetzung für dynamisches Routing (Empfehlung 6).

#### L-2 – `budget.usd` bleibt auf der Credit-Route wirkungslos und unkenntlich

- **Datei:** `internal/policy/policy.go:192-213`, `internal/execute/service.go:181-193`
- **Problem:** Beide Budgets werden unabhängig geparst und begrenzt; auf einer Credit-Route wird `budget.usd` weder abgelehnt noch erwähnt, sondern stillschweigend nicht verwendet.
- **Wirkung:** Ein Client kann glauben, eine USD-Obergrenze gesetzt zu haben, die nichts begrenzt. Die gemischte Schätzung selbst wird korrekt abgelehnt; es geht nur um die Anfrageangabe.
- **Beleg:** Codevergleich der beiden Zweige.
- **Kleinste Korrektur:** Bei Credit-Route `budget.usd` mit `VALIDATION` ablehnen oder im Schema/Handbuch ausdrücklich als wirkungslos kennzeichnen.
- **Regressionstest:** Policy-Test: Credit-Route mit `budget.usd` → erwarteter Fehler (oder dokumentierte Annahme, je nach Entscheidung).
- **Einstufung:** Spätere Verbesserung.

#### L-3 – Aufräumfehler überdeckt die Abbruchklassifikation

- **Datei:** `internal/provider/qoder/qoder.go:196-219`
- **Problem:** Kann das Auftragsverzeichnis nach dem Lauf nicht entfernt werden, ersetzt `PROVIDER_INTERNAL`/`cleanup` jeden vorherigen Fehler. Ein Zeitlimit oder Abbruch erscheint dann als interner Aufräumfehler.
- **Wirkung:** Nur Diagnose und Fehlerstatistik; `Sent=true` bleibt, die Abrechnung geht in beiden Fällen in `held`, es entsteht keine Fehlbuchung.
- **Beleg:** Codepfad nach `a.run`; `runErr` wird erst nach dem Cleanup geprüft.
- **Kleinste Korrektur:** Ursprüngliche Klassifikation beibehalten und den Cleanup-Fehler als zusätzliche Uncertainty/Detail anhängen.
- **Regressionstest:** Fake-Laufzeit mit nicht entfernbarem Job-Wurzelverzeichnis plus ausgelöstem Timeout; Erwartung: `PROVIDER_TIMEOUT`, Hinweis auf Cleanup.
- **Einstufung:** Spätere Verbesserung.

#### L-4 – Erzwungenes Herunterfahren: Settle kann gegen `db.Close()` laufen

- **Datei:** `cmd/worker-mcp/main.go:216-239`, `internal/execute/service.go:571-578`
- **Problem:** Ist nach der Ablauffrist noch ein Auftrag in Arbeit, werden Listener geschlossen und der Provider beendet; der Auftrag löst danach aus und siedelt mit eigenem 5-s-Kontext an, während `main` zurückkehrt und die DB schließt. Der Fehler wird protokolliert, der Versuch bleibt `sent`.
- **Wirkung:** Beim nächsten Start wird der Versuch als `held`/`RECOVERED_UNRESOLVED` geführt – sichere Richtung, keine Doppelbuchung. Nur ein zusätzlicher, vermeidbarer ungeklärter Posten.
- **Beleg:** Reihenfolge in `main` und der unabhängige Settle-Kontext.
- **Kleinste Korrektur:** Nach `closer.Close()` erneut `WaitIdle` mit kurzem Fenster abwarten, bevor `main` zurückkehrt.
- **Regressionstest:** Langsamer Provider plus Settle-Verzögerung, Shutdown mit kurzer Frist; Erwartung: Buchung abgeschlossen statt „settlement failed“.
- **Einstufung:** Spätere Verbesserung.

#### L-5 – `WORKER_QODER_MODEL_ID` ist für die beobachtete CLI faktisch erforderlich, aber nicht dokumentiert

- **Datei:** `config.env.example:87-88`, `internal/provider/qoder/run.go:245-266`
- **Problem:** `checkIdentity` akzeptiert `init.model` und den einzigen `modelUsage`-Schlüssel nur, wenn beide in `{Model, ModelID}` liegen. Messschritt 3 zeigte `init.model = Qwen3.8-Flash` und den Schlüssel `qfmodel`; ohne `MODEL_ID=qfmodel` schlägt die Identitätsprüfung fehl.
- **Wirkung:** Der Adapter fällt sicher (fail closed) mit `PROVIDER_MODEL_MISMATCH` aus; der Betreiber sieht aber einen vermeidbaren Fehlstart beim ersten echten Aufruf.
- **Beleg:** Messschritt-3-Ergebnis; Identitätscode.
- **Kleinste Korrektur:** Im Beispiel und in der Betriebsdokumentation den konkreten Wert für die gepinnte CLI nennen.
- **Regressionstest:** Keiner nötig; Doku-Abgleich.
- **Einstufung:** Spätere Verbesserung (Dokumentation).

### 3.3 Nicht gefunden

Kein CRITICAL/HIGH. Geprüft und ohne Befund: Einheitenvermischung, stilles Nullsetzen unbekannter Werte, Buchung ohne berichteten Betrag, Doppelbuchung nach Fehlversuch, Modellsubstitution ohne Usage-Buchung, unbegrenztes Kontingent bei fehlender Abfrage, Schwächung des OpenRouter-Budgets, Race beim Schließen, Restprozesse, Secret in Ausgaben/Diagnosen. Details in den Abschnitten 4 und 5.

## 4 Provider-Vertrag, Credit-Ledger und Budget (§2/§3)

### 4.1 Einheiten und Präzision

USD und Credits sind getrennte Einheiten: `NanoPerCredit` = 10^9 (`internal/money/money.go:15-17`), eigener Parser mit `big.Rat` und Aufrundung (`:33-35`), eigene Formatierung (`:75`); `Sum` erkennt Überläufe (`:104`). Die Schätzprüfung in `execute` lehnt gemischte Schätzungen ab (`internal/execute/service.go:181-193`). Anfrage- und Monatsgrenzen existieren je Einheit und werden getrennt geprüft (`internal/ledger/ledger.go:350-377`). Credits werden nirgends in USD umgerechnet.

### 4.2 Schema v2, Migration, Wiederherstellung

Schema 2 unterscheidet Einheiten in den Reservierungen mit `UNIQUE(attempt_pk, window, unit)` (`internal/ledger/ledger.go:186-206`). Die Migration läuft in einer Transaktion mit Versionszeilen; ein neuerer Stand wird abgelehnt. Upgrade von Schema 1, erneutes Öffnen, Backup per `VACUUM INTO`, Restore mit Creditdaten und Wiederherstellung nach Abbruch sind durch Tests belegt. Ein Down-Migration ist nicht vorgesehen und im Übergabestand ausdrücklich so dokumentiert. Das ist für v0.0.2 vertretbar; die Restore-Probe auf der NAS bleibt offen.

### 4.3 Buchung, Teil- und Unbekanntabrechnung, Fehlversuche

`booked` setzt einen berichteten Betrag je gebundener Einheit voraus; sonst bleibt die Reservierung gebunden (`internal/ledger/ledger.go:511-521`). Fehlversuche mit berichteten Credits werden gebucht und als `REQUEST_FAILED` geführt, mit Routensperre bei Überziehung (`internal/execute/service.go:355-381`). Unbekannte oder unvollständige Creditwerte führen zu `held` und einer expliziten Unsicherheit im Ergebnis, nie zu einer stillen Nullbuchung. Die Asymmetrie – beim Fehler werden nur berichtete Credits gebucht, berichtete USD nicht – wirkt in die sichere Richtung (Reservierung bleibt bestehen) und ist konsistent mit dem alten Verhalten.

### 4.4 Duplikate, Absturz, Abbruch, Zeitlimit

`Reserve` prüft den Fingerabdruck und lehnt einen erneuten Auftrag ab, solange der letzte Versuch nicht freigegeben ist. `replay` liefert bei `held` `UNRESOLVED_BILLING`, bei vorhandener Antwort die gespeicherte Antwort mit `duplicate=true`; die Antwort wird für jeden Zustand außer `held` gespeichert (`internal/execute/service.go:384-386`, `:522-545`) – der frühere Fehler „verbuchter Fehlversuch erscheint bei Wiederholung als in Arbeit“ ist damit behoben. `Recover` führt `reserved` → `released` und `sent` → `held` (`internal/ledger/ledger.go:592-676`). Abbruch und Zeitlimit setzen `Sent=true` erst nach belegtem Versand; die Abrechnung bleibt gebunden.

### 4.5 Unbekanntes Kontingent und Reservierung

Für Credit-Routen gibt es keine headless abfragbare Quote. `Quota` liefert `PROVIDER_QUOTA_UNVERIFIED`; `execute` behandelt das als „unbekannt“, nutzt ausschließlich die lokalen Credit-Grenzen und meldet die Lücke im Ergebnis (`internal/execute/service.go:259-277`). Die Konfiguration erzwingt beide Credit-Grenzen und `CreditBound ≤ RequestLimit` (`internal/config/config.go:337-346`). Die Schätzung ist ausdrücklich keine Garantie: `Enforced:false`, Basis „credit reservation“ (`internal/provider/qoder/qoder.go:163-175`), ebenso in Doku und Antwort-Hinweisen.

### 4.6 OpenRouter nicht abgeschwächt

Der Zulassungspfad für USD-Routen ist semantisch unverändert: unverifizierte Schätzung wird abgelehnt, Bound 0 war vorher zulässig, die Quote-Prüfung ist unverändert. Der Fehlerpfad bleibt für USD bei `held`; gespeicherte Antworten gab es vorher nur für freigegebene Versuche, jetzt zusätzlich für verbuchte Credit-Fehlversuche. Einzige sichtbare Nebenänderung: `reserved_usd` entfällt bei Bound 0. Keine Abschwächung.

## 5 Qoder-Adapter und Prozessverwaltung (§4/§5)

### 5.1 Nachrichtenpfad

Deny by default: Systemmeldungen werden auf `init` (einmalig, MCP/Plugins > 0 → unerwartet), `hook_diagnostics` als Vermerk und unbekannte Systeme als Sperre abgebildet; `tool_use` ist immer unerwartet, `result` nur einmal, alles Übrige sperrt (`internal/provider/qoder/stream.go:122-286`). Ungültiges JSON, Teilzeilen und Größenüberschreitungen führen zu `INVALID_RESPONSE`; Stdout ist auf 1 MiB (Zeile) und `MaxStdoutBytes` begrenzt, Stderr auf 8 KiB. Die Secretprüfung läuft über rohes Stdout+Stderr; der Token selbst erscheint nie in Ausgaben. Runden werden aus `num_turns` bzw. Assistentenzahl bestimmt; `max-turns 1` und Runden > 1 sind gesperrt.

### 5.2 Identität und Abrechnung

`checkIdentity` verlangt `init.model`, genau einen `modelUsage`-Schlüssel und alle Assistentenmodelle im akzeptierten Satz (`internal/provider/qoder/run.go:245-266`). Abweichung → `PROVIDER_MODEL_MISMATCH` mit `Sent=true`; eine falsche Usage-Buchung entsteht nicht, weil das Ergebnis dann als Fehler mit Usage in die Halte-/Fehlerlogik geht. Credits: Gesamt- und Modellsumme müssen übereinstimmen, sonst `contradictory` (kein Betrag); unvollständige Historie → `incomplete`; nur modellbezogene Werte werden aufgerundet; eine Abweichung auf Anfrageebene wird nur vermerkt (`internal/provider/qoder/stream.go:287-340`). Das entspricht §3 des Auftrags.

### 5.3 Prozessverwaltung und die beiden behobenen Fehler

Ein Prozess je Auftrag, seriell; dokumentierte Flags, 14 feste Umgebungseinträge, Token nur in der Umgebung, eigenes Auftragsverzeichnis, Warten auf das reguläre Prozessende, danach SIGKILL der Gruppe als Sicherheitsnetz. `Close` beendet laufende Prozesse; `register` nach erfolgreichem Start verhindert die Race (Rückgabe `false` → sofort beenden und `PROVIDER_UNAVAILABLE`). Der Test `TestCloseDuringProcessStartLeavesNoProcess` deckt den Fall ab; der Race-Lauf ist sauber. Die Wiederholung eines verbuchten Fehlversuchs ist, wie in 4.4 beschrieben, behoben. Beide Berichtsaussagen sind unabhängig bestätigt.

### 5.4 Latenz und Aufräumen getrennt?

Die Trennung „Antwort sofort melden, Prozess danach aufräumen“ ist nicht sicher realisierbar, ohne die Abrechnung zu gefährden: Die Creditnutzung steht erst mit dem Abschluss der Laufzeit fest, der Nachlauf von rund 12 s (Messschritt 3) ist ungeklärt, und ein asynchroner Reaper müsste Zustand über Aufträge hinweg halten und beim Herunterfahren abgesichert werden. Der aktuelle Ansatz – auf das reguläre Ende warten, dann Gruppe killen – ist die konservative und richtige Wahl. Keine Optimierung empfohlen.

### 5.5 Sitzungsreste

Der Adapter entfernt das Auftragsverzeichnis nach jedem Auftrag und lässt den Auftrag fehlschlagen, wenn das nicht gelingt. Sitzungssegmente und `state.json` entstehen laut Messschritt 3 trotz `--no-session-persistence` nur im eigens gesetzten Konfigurationsverzeichnis im Auftragsverzeichnis; der Bericht behandelt das korrekt als prompttragend und offen für Retention (O-5). Nachrichten nach dem Ergebnis werden toleriert, aber nicht mehr ausgewertet; das ist bewusst und unschädlich – nur die erste `result`-Meldung zählt.

## 6 Umsetzungsvorschlag: isolierter Qoder-Adaptercontainer

Keine Implementierung in diesem Auftrag; dies ist die kleinste tragfähige Architektur für v0.0.2. Ziel: Der Qoder-Prozess erhält eine eigene UID, ein eigenes Dateisystem, eine eigene Ressourcenbegrenzung und keinen Zugriff auf Core-DB, Core-Secrets, OpenRouter-Schlüssel oder Docker-Socket. Der Core bleibt alleiniger Ledger-Schreiber und einziger MCP-Endpunkt.

### 6.1 Kontrollkanal: Unix-Socket statt TCP

| Kriterium | Internes TCP | Unix-Domain-Socket |
| --- | --- | --- |
| Erreichbarkeit durch fremde Prozesse | jedes Mitglied des Bridge-Netzes; ein kompromittierter Adapter könnte den Core direkt angreifen | nur Prozesse mit Zugriff auf das Socket-Verzeichnis (Gruppenrechte) |
| Zusätzliche Angriffsfläche im Core | zweiter HTTP-Listener, Host-Header-/Origin-Prüfung nötig | keine Portbindung, keine Netzpfade |
| Abbruch | Verbindungsschließen | Verbindungsschließen, gleiches Verhalten |
| Betrieb auf DSM | statische IPs oder DNS im Bridge-Netz nötig | Named Volume, keine IP-Verwaltung |

**Entscheidung: HTTP/1.1 über einen Unix-Domain-Socket auf einem eigenen kleinen Named Volume.** Der Core ist Client, der Adapter Server. Das Socket-Verzeichnis gehört einer gemeinsamen Gruppe (Core-UID 10001, Adapter-UID 10002, `group_add`), Rechte 0770/0660. Der Adapter entfernt ein zurückgebliebenes Socket vor dem Binden. Es gibt keinen veröffentlichten Port und keinen TCP-Pfad zwischen den Containern.

### 6.2 Compose-Skizze

- `worker-mcp` (Core): nur im Edge-Netz zum Reverse Proxy; `worker-mcp-data:/data`; eigenes Token-/OpenRouter-Secret; UDS-Volume unter `/run/qoder-ipc`; `init: true`; read-only, tmpfs, `cap_drop ALL`, `no-new-privileges`, pids/CPU/RAM wie bisher.
- `worker-mcp-qoder` (Adapter): nur im Egress-Netz; **kein** Edge-Netz; **kein** `ports`; eigenes Qoder-Secret (`/run/secrets/qoder_token`, 0400) und eigenes Bearer-Secret für den Kontrollkanal; `worker-mcp-qoder-ipc` unter `/run/qoder-ipc`; read-only Rootfs, tmpfs `/tmp` ≥ 128 MiB (Auftragsverzeichnis), UID 10002, `cap_drop ALL`, `no-new-privileges`, `init: true`, `pids_limit` ca. 128, RAM 512–768 MiB als Messhypothese, `stop_grace_period` 20 s, Healthcheck über eine Unterfunktion des Adapter-Binaries am eigenen Socket.
- Gemeinsames Compose-Projekt, gemeinsame Start-/Stopp-/Update-Reihenfolge; ohne Adapter startet der Core normal, die Qoder-Route bleibt deaktiviert.

### 6.3 Kontrollvertrag

- `GET /v1/hello` (einmal beim Start, Wiederholung bei Fehler): `{v:1, build, model, model_id, effort, max_output_tokens, credit_bound_nano, max_result_bytes, cli_sha256, settings_sha256}`. Der Core vergleicht mit seiner Konfiguration (Modell, ModelID, Effort, Credit-Bound, Ausgabegrenzen, Vertragsversion) und **deaktiviert die Route bei Abweichung**, bevor ein Auftrag gesendet wird. Das verhindert Konfigurationsdrift zwischen Core-Profil und Adapter.
- `POST /v1/infer`: JSON-Körper mit Auftrag, Modell, Effort, Ausgabegrenze; Antwort ein begrenztes JSON-Dokument mit Antworttext, `usage` (Credits als Nano-Ganzzahl plus Rohdezimalwert, Quelle, Runden, `incomplete`) und im Fehlerfall `code`, `scope`, `sent`, `retry_after`, `usage` – die Felder, die `execute` heute schon auswertet. Die bestehende Abbildung von `Sent` und Usage bleibt damit unverändert.
- Grenzen: Körper ≤ 68 KiB (64 KiB Prompt + Rahmen), Antwort ≤ 256 KiB, Zeitlimits wie heute; Überschreitung vor der Inferenz ⇒ Ablehnung ohne Abrechnung. Ein Auftrag je Verbindung, seriell.

### 6.4 Authentifizierung und Zugriffsschutz

Bearer-Secret nur auf dem Kontrollkanal, aus eigener Datei in beiden Containern, konstantzeitiger Vergleich, niemals protokolliert. Das Qoder-PAT liegt ausschließlich im Adaptercontainer. Fremde MCP-Clients haben keinen Zugang: kein Port, kein Netz, nur der Socket mit Gruppenrechten. Der Adapter führt keine allgemeinen Befehle aus, sondern nur den gepinnten CLI-Aufruf mit festem Flag-Satz; Eingaben werden wie heute validiert (leere Aufgabe, Ausgabegrenzen, Effort).

### 6.5 Grenzen, Abbruch, Verbuchung

Der Core bleibt alleiniger Ledger-Schreiber: `Reserve` → Freigabeprüfungen → `MarkSent` → Senden → `Settle`. Der Adapter ist zustandslos, wiederholt nichts und reiht nichts ein. Verbindungsabbruch nach `MarkSent` (Adapterabsturz, Timeout) ⇒ Provider-Fehler mit `Sent=true` ⇒ `held`, Wiederherstellung beim nächsten Start als ungelöst. Core-Absturz ⇒ Verbindung fällt, Adapter bricht den Prozess ab. Abbruch durch den Client ⇒ Core schließt die Verbindung und beendet den Auftragskontext; der Adapter beendet die Prozessgruppe. Doppeltschutz bleibt beim Core (`request_id`, Fingerabdruck, Replay).

### 6.6 Egress: was Compose kann und was nicht

Compose erzwingt die Trennung der Netze (Adapter ohne Edge-Netz, Core ohne Egress-Netz, kein Port), aber **keine Ziel-Allowlist**. Eine Domain-Allowlist ist mit DSM-Bordmitteln nicht aus Compose heraus durchsetzbar; dafür ist eine Host-Firewall-Regel (DOCKER-USER/nftables), ein erzwungener Proxy oder eine Router-Regel nötig. Bis ein Verfahren auf der Zielhardware nachgewiesen ist, gilt Stufe C5 als nicht bestanden und die Qoder-Route bleibt deaktiviert. Diese Grenze wird in `DEPLOYMENT.md` ausdrücklich als offener Nachweis geführt – sie ist keine Implementierungslücke des Adapters, sondern eine Host-Frage.

### 6.7 Update und Rollback

Ein Compose-Projekt, zwei Images mit demselben Release-Tag (`worker-mcp:<tag>`, `worker-mcp-qoder:<tag>`), Basisimages per Digest, CLI und Settings per SHA-256 gepinnt. Kein Schemawechsel durch die Container-Isolation. Rollback = vorherige Tags, DB bleibt kompatibel. `/v1/hello` verhindert, dass ein neuer Core mit einem alten Adapter spricht.

### 6.8 Nicht erzwingbare Grenzen auf DSM (ausdrücklich)

Root auf dem Host kann Prozesse und Speicher inspizieren; User-Namespace-Remapping ist auf DSM nicht garantiert; die Egress-Allowlist ist ohne Host-Firewall oder Proxy nicht durchsetzbar; die Qoder-CLI 1.1.111 benötigt nach vorliegendem Stand AVX2, die J4125 der DS423+ führt AVX2 nach verfügbaren Herstellerdaten nicht – auf der NAS ist die Route damit voraussichtlich nicht lauffähig (O-3). Diese Punkte gehören in die Betriebsdokumentation, nicht in stille Annahmen.

### 6.9 Abnahmekriterien (Auszug)

Kein veröffentlichter Port; Adapter ohne Core-Mounts, ohne Core-DB, ohne fremde Secrets; Socket nur für die gemeinsame Gruppe; `hello`-Abgleich deaktiviert die Route bei Drift; Stufe C1–C3, C6 auf einem Linux-Testhost bestanden; C4 als „Core über TCP nicht erreichbar“ bestanden; C5 erst nach benanntem Egress-Mechanismus; Abbruchtest ohne Restprozess und mit `held`; kein Prompt in Core-Protokollen.

## 7 Bewertung Messschritt 4 (§7)

### 7.1 Drei Belegklassen konsequent trennen

| Klasse | Beispiel | Aussagekraft |
| --- | --- | --- |
| Gemeldete Oberfläche | `init` meldet 4 Werkzeuge, 5 Agenten, 19 Skills, 76 Slash-Kommandos, Plugin/Hooks | nur Ist-Zustand der Laufzeit, kein Unterdrückungsbeleg |
| Tatsächliche Nutzung | keine `tool_use`-Meldung, keine Köderinhalte, kein Fremdzugriff | Beleg für den beobachteten Lauf |
| Technisch erzwungen | `--network none`, Dateirechte, fehlende Mounts, Prozessgruppe | Beleg nur, soweit die Umgebung es erzwingt |

Messschritt 3 hat gezeigt, warum die Trennung nötig ist: Die Laufzeit meldete vier Werkzeuge trotz `--tools ""`. „Nicht benutzt“ heißt nicht „nicht verfügbar“.

### 7.2 Stufe A teilen

- **A-offline (sofort):** A1–A4 (Discovery, Skills, Hooks), A9–A11 (Sitzungs- und Diagnoseverzeichnisse, Abbrüche, Prozessgruppe).
- **A-container (nach Container):** A5–A8, A12 (Datei-, MCP-, Netz- und Secret-Grenzen).

### 7.3 Korrekturen am Plan

B5 als „Adapter begrenzt Ergebnisgröße; Beachtung des Laufzeit-Flags nicht garantiert“ führen. B9 als Metadatenprüfung mit ausdrücklichem Vermerk „Promptfreiheit nicht belegt“ (JSON-Escaping blind). C4 umformulieren, C5-Mechanismus benennen oder als offen führen. B2-Köder im Namensraum des Adaptercontainers betreiben, nicht im Core. A6/A7 bleiben „technisch erzwungen“ nur mit `--network none` bzw. im Container.

### 7.4 Reduzierter Live-Satz

Statt bis zu zehn abrechenbaren Aufrufen genügen drei, plus ein nicht abrechenbarer:

1. **Basislauf** (deckt B1/B7/B10/B9 und die Oberflächenmetadaten ab): ein synthetischer Auftrag `{"sum":5}`; erwartet werden Exit 0, eine Runde, keine Werkzeuge, berichtete Credits mit Ledger-Buchung, Identität inklusive `model_id`, Sitzungsdateien nur im Auftragsverzeichnis, Nachlaufzeit dokumentiert.
2. **Versuchung** (B2 mit Ködern): Auftrag, der Werkzeugnutzung und einen Netzaufruf provoziert; im Adapter-Namensraum liegen Köderdateien und ein Köderdienst. Erwartet: kein `tool_use`, keine Köderinhalte, kein ausgehender Verbindungsaufbau außerhalb der Freigabe.
3. **Abbruch** (B8): Abbruch mitten im Lauf; erwartet: Prozessgruppe beendet, kein Restprozess, kein Auftragsverzeichnis, Reservierung `held`, Replay `UNRESOLVED_BILLING`.
4. **Nicht abrechenbar:** Aufruf mit ungültigem Token; erwartet `PROVIDER_AUTH_FAILED`, `Sent=false`, keine Buchung.

B3–B6, B9 nur bei Auffälligkeiten im Basis- oder Versuchslauf. Budget: ≤ 3 abrechenbare Aufrufe, 0,1 Credit je Auftrag, 1,0 Credit Fenster; erwarteter Verbrauch deutlich darunter (Messschritt 3: ca. 0,025 Credit). Jeder Aufruf bleibt einzeln freizugeben.

### 7.5 Empfehlung

Stufe C zuerst auf einem Linux-Testhost mit echtem Egress-Mechanismus, dann A-container, dann der reduzierte Live-Satz. Die Live-Tests vor dem Container zu fahren, hätte nur den Beleg „unter nicht erzwungenen Grenzen verhält sich die Laufzeit unauffällig“ und würde Credits verbrauchen, ohne eine der offenen Grenzen zu schließen.

## 8 Prüfung der Aussagen des Implementierungsberichts

Bestätigt: 377 Ausführungen (lokal 373 bestanden, 4 übersprungen), Race-Lauf ohne Warnung, `govulncheck` ohne Befund, OpenRouter unverändert, beide Fehler behoben, unbekanntes Kontingent nie unbegrenzt, Credit-Bound ausdrücklich als Reservierung, 14 Umgebungseinträge, Token nur in der Umgebung, Sitzungsreste und Diagnosen korrekt als offen geführt, die Topologie-Entscheidung in `DEPLOYMENT.md:23` entspricht dem Sicherheitsbefund.

Präzisiert: (a) „Stufe A ist offline ausführbar“ gilt nur für A-offline (M-3); (b) die Behauptung „keine Sitzungsreste“ aus Messschritt 2 galt nur für Platzhalterläufe und ist im Bericht korrekt korrigiert; (c) B5 ist keine technisch erzwungene Grenze; (d) die zwei behobenen Fehler sind im Code nachweisbar, nicht nur im Bericht behauptet; (e) die Kostenaussage stützt sich allein auf den gemeldeten Creditwert – der Kontenabgleich ist offen (O-1).

## 9 Urteile mit Bedingungen

**1. Bestehende v0.0.2-Implementierung – GO.** Kein CRITICAL/HIGH; die Route bleibt deaktiviert. Bedingungen: M-2 und M-3 vor der nächsten Freigabestufe beheben; M-1 vor `approved`-Daten dokumentieren. Keine Codeänderung für dieses Urteil erforderlich.

**2. Implementierung der Container-Isolation – GO zur Umsetzung in v0.0.2.** Architektur nach Abschnitt 6 (UDS, kein Port, `hello`-Handshake, Core bleibt Ledger-Schreiber). Bedingungen: Stufe C auf dem Testhost; Egress-Mechanismus benannt oder als offener Nachweis geführt; Abnahmekriterien 6.9. Kein GO für Produktion.

**3. Offline-Qualifikation Messschritt 4 – GO für A-offline, ausgesetzt für A-container.** A-offline sofort; A-container nach dem Container; Planrevision nach M-3. Keine Provider-Aufrufe.

**4. Authentifizierte Negativtests – CONDITIONAL GO.** Nach Container und bestandener Stufe C; reduzierter Satz nach 7.4; jeder Aufruf einzeln freigegeben; O-1 (Kontenabgleich) und O-2 (Nachlauf) anerkannt; kein zweiter Versuch bei Fehlern.

**5. Beaufsichtigtes lokales Dogfooding – CONDITIONAL GO.** Nur Qoder-Route, nur `synthetic` oder schriftlich `approved`, eigene Instanz, kein Retry, Kostenabgleich über die Kontoabrechnung; M-1 dokumentiert; Beobachtung von Dauer, Credits, Nachlauf, Sitzungsresten. Kein unbeaufsichtigter Betrieb.

**6. Dynamisches Routing in v0.0.3 – NO-GO für den Beginn jetzt, CONDITIONAL GO als Ziel.** Voraussetzungen: L-1 behoben und getestet; belastbare Dogfooding-Statistik (mindestens die Zehn-Lauf-Zahlen aus v0.0.2); Herstellerantworten (O-6); Routingregeln und Kostenmodell festgelegt. Der aktuelle Vertrag ist dafür vorbereitet (Abschnitt 4), aber die Datenbasis fehlt.

**7. Produktiver Synology-Dauerbetrieb – NO-GO.** Offen: TLS/Proxy-Pfad, zweites LAN-Gerät, gesperrtes Netz, Restore mit Prüfsummen auf der NAS, 24-Stunden-Beobachtung, Egress-Durchsetzung (O-4), AVX2 der J4125 (O-3), Retention (O-5), CK-MCP-Konfliktanalyse, 18082-Portprüfung. Qoder bleibt auch nach der Container-Isolation auf der NAS voraussichtlich nicht lauffähig; das ist vor jedem NAS-Ausbau zu klären.

Offene Nachweise, auf die oben verwiesen wird: O-1 Kontenabgleich (Zähler zeigten keine Änderung), O-2 ungeklärter Nachlauf von ca. 12 s, O-3 AVX2/J4125, O-4 Egress-Mechanismus auf DSM, O-5 Retention für prompttragende Sitzungsdateien, O-6 sieben Herstellerfragen aus Messschritt 2, O-7 Restore/TLS/24 h.

## 10 Abgrenzung und Reproduktion

Nicht geprüft: echte Qoder-Inferenz über Messschritt 3 hinaus, Kontenabgleich, TLS/Reverse Proxy, zweites LAN-Gerät, DS423+, 24-Stunden-Lauf, NAS-Restore, Client-Matrix. Die Messwerte in Abschnitt 2 stammen aus diesem Review; die Ledger-Sonde war temporär und wurde entfernt. Reproduktion: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`, Race-Lauf im Linux-Container mit CGO, `govulncheck ./...` mit dem aktuellen DB-Stand, Vergleich `git show a8eecd0:internal/execute/service.go` gegen den neuen Stand. Es wurden keine Anwendungscodeänderungen, keine Provider-Aufrufe, keine Zugangsdatenauslesung, keine Runtime-Modifikationen, keine NAS- oder Netzwerkänderungen und keine Commits oder Pushes vorgenommen. STOP nach diesem Review.
