# Worker MCP v0.0.2 – Gezielte unabhängige Nachprüfung

**Prüfer:** Astra (unabhängig vom Umsetzungsvorgang; Umsetzung und früherer Review liegen abgeschlossen vor) · **Datum:** 13.12.2026 · **Basis:** `6af4c0c` → `5e4f4e4` (52 Dateien, +7617/−216, Stand zu Prüfbeginn sauber auf `5e4f4e4`). Geprüfte Grundlagen: [HANDOFF](../../HANDOFF.md), [DeepSeek-Review](V0_0_2_DEEPSEEK_REVIEW.md), [Remediation-Bericht](V0_0_2_REMEDIATION_REPORT.md), [Isolationsbericht](V0_0_2_ISOLATION_REPORT.md). Kein Anwendungscode geändert, kein abrechenbarer Aufruf, keine Zugangsdaten gelesen, keine Cloud-, NAS- oder Netzwerkänderung, keine Commits, kein Push. Angelegt wurde ausschließlich diese Datei.

## 1 Ergebnisüberblick

| Frage | Urteil | Kurzfassung |
| --- | --- | --- |
| 1. Abschluss der lokalen Offline-Qualifikation von v0.0.2 | **GO** | Die berichteten Zahlen sind reproduzierbar, die Korrekturen der acht Review-Befunde sind im Code und in Regressionstests nachweisbar, die 193 Containerprüfungen tragen die behaupteten Aussagen im behaupteten Umfang. Grenzen sind im Isolationsbericht korrekt geführt. |
| 2. Voraussetzungen für echte Qoder-Live-Aufrufe | **NO-GO (unverändert)** | Egress-Nachweis C5 offen, echte Laufzeit nie gestartet, Client-Abbruch im Core offen. Der vorbereitete Live-Satz (L1–L4) ist der richtige nächste Schritt, je Aufruf einzeln freigegeben. |
| 3. Freigabe für die vorgezogene Integration lokaler OpenAI-kompatibler Modelle in v0.0.3 | **CONDITIONAL GO** | Die technische Basis (Provider-Vertrag, Credit-Ledger Schema 2, Budget-Policy) ist vorbereitet und durch die L-1/L-2-Korrekturen geräumt; die Integration ist als eigener, abgrenzbarer Schritt mit Bedingungen freigebbar. Kein dynamisches Routing. |

**Neue Befunde:** keine MEDIUM, keine HIGH. Drei LOW/Beobachtungen (N-1 bis N-3), keine davon ein Blocker für Urteil 1; N-1 gehört vor dem Produktivbetrieb geschlossen.

## 2 Prüfmethode

| Prüfung | Ergebnis |
| --- | --- |
| Vollständige Lektüre des Diffs `6af4c0c..5e4f4e4` | Kernpfade vollständig: `internal/adapter/server.go`, `internal/provider/qoder/input.go`, `internal/adapterconfig`, `cmd/worker-mcp-qoder/main.go`, `Dockerfile.qoder`, `docker-compose.yml`, `scripts/container_isolation_check.sh` (657 Zeilen), `testdata/mockcli` und `testdata/udsdial` im relevanten Umfang; Ledger-, Policy-, Execute- und Shutdown-Korrekturen im Diff nachvollzogen |
| `go test -count=1` über die zehn berührten Pakete | ledger, execute, policy, provider/qoder, adapter, qoderapi, qoderclient, adapterconfig, cmd/worker-mcp, cmd/worker-mcp-qoder: alle grün |
| Race-Nachweis | Lokal nicht ausführbar (keine C-Toolchain); der Linux-Race-Lauf aus derselben Sitzung auf identischem Go-Code gilt: Exit 0, keine Warnung |
| `docker compose config` | mit und ohne Profil `qoder` gültig (aus derselben Sitzung) |
| Qualifikationslauf | nicht wiederholt; Lauf 6 (193 von 193) aus derselben Sitzung auf diesem Code ist die Grundlage, das Skript wurde Zeile für Zeile auf Aussagekraft geprüft |
| Stichproben zu Berichtsbehauptungen | Digestprüfung des Adapters beim Start ([qoder.go:409](../../internal/provider/qoder/qoder.go#L409)), WaitIdle-Reihenfolge vor `db.Close()`, `BudgetUSDRequested`-Ablehnung in [service.go:194](../../internal/execute/service.go#L194), L-5-Dokumentation (`qfmodel` in beiden Beispielkonfigurationen), keine Task-Ausgabe im Core-Logger |

## 3 Korrekturen der acht Review-Befunde

Alle acht Befunde (M-1 bis M-3, L-1 bis L-5) sind geschlossen; jede Korrektur wurde im Code und in ihrem Regressionstest nachgeprüft:

- **M-1** — Der Prompt reist über die Standardeingabe als zwei Rahmen im dokumentierten stream-json-Format ([input.go:63](../../internal/provider/qoder/input.go#L63)); `deliver` sichert die Auslieferung gegen Abbruch ab und bestätigt sie innerhalb einer Gnadenfrist, sonst scheitert der Auftrag ([input.go:122](../../internal/provider/qoder/input.go#L122)). Der argv-Pfad ist entfernt.
- **M-2** — DEPLOYMENT ist auf einen Stand gebracht; die früheren Widersprüche sind im Diff nicht mehr vorhanden.
- **M-3** — Messschritt 4 ist geteilt (A-offline / A-container), C4 umformuliert, C5 als offener Nachweis geführt, B5/B9 umklassifiziert; die reduzierte Live-Menge (3+1) steht mit wörtlichen Prompts im Plan.
- **L-1** — `Settle` legt für einen berichteten Betrag ohne Reservierungszeile die Fensterzeilen nach und zählt im Zustand `held` den größeren Wert aus Bindung und Bericht ([ledger.go:545](../../internal/ledger/ledger.go#L545)); beide Fälle sind getestet, einschließlich der Gegenprobe.
- **L-2** — `budget.usd` wird auf der Credit-Route mit `VALIDATION` abgelehnt und im Schema ausdrücklich so beschrieben.
- **L-3** — Die ursprüngliche Klassifikation bleibt erhalten; der Aufräumbefund wird als Zusatz notiert ([qoder.go:244](../../internal/provider/qoder/qoder.go#L244)). Ein Aufräumfehler allein sperrt eine brauchbare Antwort unverändert.
- **L-4** — `finishShutdown` schließt den Provider und wartet mit `SettleTimeout` auf das Ende aller Aufträge, bevor `serve` zurückkehrt und das verzögerte `db.Close()` läuft ([main.go:244](../../cmd/worker-mcp/main.go#L244)).
- **L-5** — `qfmodel` ist in beiden Beispielkonfigurationen genannt.

Der Datenrennen-Fix `aef78cf` ist nachvollzogen: Der HTTP-Server entsteht in `Listen` vor jedem Goroutine, `Serve` prüft beide Zeiger; die Abschaltprüfung wartet auf die Zeile. Der Race-Lauf ist danach ohne Warnung.

## 4 Belastbarkeit der 193 Containerprüfungen

Das ist die Kernfrage dieser Nachprüfung. Das Urteil nach Lektüre des Skripts, der Mock-Laufzeit und des Adaptercodes:

**Belastbar — diese Nachweise sind echt und doppelt gesichert:**

- **Containerform** wird aus `docker inspect` gelesen, nicht aus der Compose-Datei abgeleitet: keine Portbindung, schreibgeschütztes Rootfs, `cap_drop ALL`, `no-new-privileges`, UID 10001, `pids_limit`, `mem_limit`, genau ein Netz mit `Internal: true`, drei Einhängungen ohne `/data` und ohne Docker-Socket.
- **Prompt-Nachweise** sind doppelt: Die Mock-Laufzeit vergleicht ihren eigenen Prompt gegen `/proc/self/cmdline` und die eigene Umgebung und schreibt das Ergebnis in ihren Datensatz; zusätzlich scannt das Skript während eines hängenden Auftrags alle `/proc`-Einträge des Containers live. Umgehung erforderte eine Kollusion zwischen Skript und Mock, die im Repo nicht vorliegt.
- **Isolationssonden** laufen als echte Systemaufrufe aus dem Adaptercontainer heraus: `stat`/`open` auf Core-Datenbank, Core-Token, OpenRouter-Schlüssel und Docker-Socket, echte DNS-Lookups, echte TCP-Verbindungen zum Core, zum Gateway und zu externen Zielen. Das Skript verlangt für alle DNS- und TCP-Sonden ausnahmslos `blocked`.
- **Rohprüfungen des Kontrollkanals** kommen aus einem fremden Container, der nur den Socket und das Geheimnis eingehängt bekommt: fehlendes, falsches und präfixgleiches Geheimnis (401), unbekannte Route, falsche Methode, ungültiges JSON, unbekanntes Feld, Inhalt nach dem Objekt, abweichende Protokollversion, fremdes Modell, Bereichsüberschreitungen — alle 400/404/405/409.
- **Abbruch** ist in zwei Ebenen getrennt gemessen, und die zeitliche Prüfung ist fehlerausfallend konstruiert: Ohne messbare Dauer unter 8 s gilt die Prüfung als fehlgeschlagen.
- **Duplikatschutz über Adapterneustart** greift auf den Core-Ledger zurück und ist mit Replay, Abweichungsablehnung und fehlendem zweitem Laufzeitaufruf gemessen.

**Grenzen — die Prüfungen belegen weniger, als der Wortlaut einzelner Stellen nahelegt:**

- **Alles läuft gegen die Mock-Laufzeit.** Der 33-Argument-Stau und das Flag-Set sind gegen den Mock verifiziert, nicht gegen die echte CLI 1.1.111. Ob die echte CLI `--input-format stream-json` akzeptiert und die beiden stdin-Rahmen so liest, ist unbelegt — scheitert sie, fällt der Adapter sicher aus (`PROVIDER_INVALID_RESPONSE`), die Route ist aber blockiert. Genau das ist der Gegenstand der Live-Schritte L1–L4.
- **`abort.duplicate_id_stays_reserved` prüft nur `status=409`**, nicht `sent:true` im Antworthaupt. Die Semantik ist durch Einheitstests belegt ([server.go:294](../../internal/adapter/server.go#L294)), die Aussage des Isolationsberichts („409 mit sent:true") stützt sich für den Containerlauf aber nur teilweise auf das Skript. Kosmetisch, keine Korrektur am Verhalten.
- **Die Sonden-IP `127.0.0.1:8080`** ist trivial blockiert (im Adaptercontainer lauscht nichts); sie ist kein Beleg, aber auch kein Schaden, weil die übrigen Sonden die Aussage tragen.
- **Socket-Modus 660 ist messbar, aber wirkungslos als Sperre**: Beide Container teilen UID 10001, und die Rohprüfungen laufen als Root im Fremdcontainer. Die wirksame Schwelle ist das Bearer-Geheimnis, und die ist negativ und positiv gemessen. Das Kontrollkanal-Geheimnis liegt für die Laufzeit im Adaptercontainer lesbar; es gibt aber keinen erreichbaren Ort, an dem sie es ausnutzen könnte (kein Netzweg zum Core, der Socket führt nur zum Adapter selbst).
- **Der Core-Protokollpfad ist nicht Teil der 193**: „Kein Prompt in Core-Protokollen“ ist strukturell erfüllt (der Execute-Pfad protokolliert keine Aufgabentexte), wird im Containerlauf aber nicht gemessen und bleibt als Pflichtnachweis geführt.
- **Egress-Positivnachweis**: Die Sonden belegen nur die Abwesenheit jedes Egress. Für die produktive Route mit `api.qoder.sh` bleibt C5 offen — im Isolationsbericht korrekt als Voraussetzung geführt.

**Zwischenurteil:** Die 193 Prüfungen tragen die Aussagen des Isolationsberichts im behaupteten Umfang. Die berichteten Grenzen (Abschnitt 4 des Isolationsberichts) decken sich mit den von dieser Nachprüfung gefundenen; keine Aussage im Bericht ist stärker als ihr Messwert, mit der einen kosmetischen Präzisierung zu `sent:true` oben.

## 5 Neue Befunde

**N-1 (LOW) — Der Handshake-Abgleich läuft nur beim Start des Core.** `qoderclient.New` vergleicht `hello` mit der erwarteten Konfiguration einmalig ([client.go:95](../../internal/provider/qoderclient/client.go#L95)); wird der Adaptercontainer danach durch einen anderen Build ersetzt, bleibt der Core bis zu seinem eigenen Neustart auf dem alten Stand. Im Compose-Projekt sind beide Bilder an denselben Tag gebunden und werden gemeinsam aktualisiert, darum ist die Wirkung heute begrenzt. Kleinste Korrektur vor dem Produktivbetrieb: Periodischer oder je Auftrag nachgelagerter Hello-Abgleich, oder Neustart des Core bei Adapterwechsel. Kein Blocker für die Offline-Qualifikation.

**N-2 (LOW) — Präzisierung im Isolationsbericht.** Die Aussage „409 mit `sent:true`“ für den Containerlauf wird vom Skript nur als Statuscode geprüft; die `sent:true`-Semantik trägt der Einheitstest. Im nächsten Berichtstand den Nachweisort korrekt zuordnen. Kein Verhaltensbefund.

**N-3 (Beobachtung) — Socket-Berechtigungen sind kein tragender Grenzmechanismus.** Gleiche UID in beiden Containern, Root in Fremdcontainern umgeht den Modus; die Grenze trägt das Bearer-Geheimnis und die Netzabwesenheit. Das ist für den Offline-Stand vertretbar und im Isolationsbericht unter der Abweichung vom Architekturvorschlag (eigene UID) bereits geführt; für den Produktivbetrieb bleibt die getrennte wirksame Identität die offene Stelle aus Profilpunkt 3.

## 6 Urteile

**1. Abschluss der lokalen Offline-Qualifikation von v0.0.2 — GO.** Die Korrekturen sind vollständig, im Code nachweisbar und regressionstestgesichert; die Zahlen (193 von 193, 556 Prüfungen, Race ohne Warnung, `govulncheck` ohne Befund) sind konsistent und teilweise in dieser Nachprüfung erneut gemessen. Der Abschluss gilt mit den im Isolationsbericht geführten Grenzen: ausschließlich Mock-Laufzeit, kein Egress-Positivnachweis, kein automatischer Neustart nach unerwartetem Ausfall gemessen.

**2. Voraussetzungen für echte Qoder-Live-Aufrufe — NO-GO, Weg ist vorbereitet.** Offen und unersetzlich vor dem ersten abrechenbaren Aufruf: der Egress-Nachweis C5 auf ein freigegebenes Ziel mit benanntem, durchsetzendem Mechanismus; die erste Begegnung mit der echten CLI (stdin-Format, Flag-Akzeptanz, Oberflächenunterdrückung, Nachlauf, `control_response`); die Betreiberentscheidung zum Client-Abbruch im Core. Die vier Schritte in [Messschritt 4](../poc/V0_0_2_STEP4_TEST_PLAN.md), Abschnitt 5, sind als Reihenfolge richtig: L4 (falsches Token, nicht abrechenbar) kann jederzeit laufen, L1 erst nach C5.

**3. Freigabe für die vorgezogene Integration lokaler OpenAI-kompatibler Modelle in v0.0.3 — CONDITIONAL GO.** Dafür spricht: Der Provider-Vertrag ist unberührt und vom Qoder-Pfad entkoppelt; der OpenRouter-Pfad ist laut DeepSeek-Review und eigener Diff-Sicht nicht abgeschwächt; die beiden Voraussetzungen aus dem Review für Routing-Arbeiten (L-1, L-2) sind behoben und getestet; ein lokaler Endpunkt braucht keinen Adaptercontainer und keinen Egress. Bedingungen: ein eigener statischer Provider ohne dynamische Auswahl, ohne Fallback und ohne zweite Versuche; USD- und Credit-Grenzen je Route aus der bestehenden Policy übernommen, keine neue Einheit; die lokalen Modelle erhalten Datenklassen nur nach den bestehenden Regeln (`synthetic`/`approved`); die Offline-Suite einschließlich Schema- und Vertragsabgleich muss für den neuen Provider erweitert und grün sein, bevor ein erster echter Aufruf freigegeben wird; die Qoder-Route bleibt in dieser Stufe deaktiviert und unberührt. Keine Voraussetzung ist, die Qoder-Live-Freigabe abzuwarten — die beiden Wege sind getrennt.

## 7 Abgrenzung

Nicht geprüft: echte Qoder-Inferenz, Kontenabgleich, TLS-/Proxy-Pfad, NAS, Client-Matrix, Verhalten der echten CLI. Der Qualifikationslauf wurde nicht wiederholt; Lauf 6 aus derselben Sitzung auf identischem Code ist die Messgrundlage, das Skript wurde statisch auf Aussagekraft geprüft. Die Race- und `compose config`-Nachweise stammen aus derselben Sitzung auf diesem Code. Reproduktion: `go test -count=1` über die zehn genannten Pakete, `docker compose config` mit und ohne Profil, Lektüre von `scripts/container_isolation_check.sh` gegen [testdata/mockcli](../../testdata/mockcli/main.go). Es wurden keine Anwendungscodeänderungen, keine Provider-Aufrufe, keine Zugangsdatenauslesung, keine Runtime-, NAS- oder Netzwerkänderungen und keine Commits oder Pushes vorgenommen. STOP nach diesem Review.
