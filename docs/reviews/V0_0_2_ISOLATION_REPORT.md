# Worker MCP v0.0.2 – Isolationsbericht zum Adaptercontainer

**Stand 13.12.2026 · Offline-Qualifikation bestanden.** Grundlage ist Abschnitt 6 des unveränderten [DeepSeek-Reviews](V0_0_2_DEEPSEEK_REVIEW.md). Umgesetzt in Commit `d42dbfc`, nachgezogene Korrektur von Prüfung und Test in `e40780d`, Korrektur eines Datenrennens in `aef78cf`. Kein abrechenbarer Provider-Aufruf, kein Deployment, kein Git-Push, keine NAS- oder Netzwerkänderung. Die Qoder-Route bleibt deaktiviert.

## 1. Aufbau

Zwei Container im selben Compose-Projekt. Der Core `worker-mcp` veröffentlicht ausschließlich `127.0.0.1:18082 → 8080`. Der Adapter `worker-mcp-qoder` läuft hinter dem Compose-Profil `qoder`, ohne veröffentlichten Port, in einem internen Netz ohne Ausweg. Der Kontrollkanal ist ein HTTP/1.1-Unix-Domain-Socket auf dem Volume `worker-mcp-qoder-socket` unter `/run/worker-qoder`; die Socket-Datei entsteht im Adapter. Secrets liegen getrennt in `./secrets`, `./secrets.shared` und `./secrets.qoder`; Core-Einhängungen heißen `worker_qoder_socket` und `worker_qoder_adapter`, Adapter-Einhängungen `worker_qoder_token` und `worker_qoder_socket`.

Der Adapter kennt nur seinen Socket als Adresse, keine URL und keinen Zielhost. Ein Auftrag ist immer durch eine Core-Entscheidung ausgelöst.

## 2. Qualifikationslauf

Ausgeführt mit `scripts/container_isolation_check.sh` auf diesem Windows-Rechner über Docker.

| Lauf | Prüfungen | bestanden | fehlgeschlagen | Stand |
| --- | --- | --- | --- | --- |
| Lauf 2 | 179 | 171 | 8 | vier falsche Erwartungen im Skript, vier Folgen eines stehengebliebenen Adaptercontainers |
| Lauf 3 | 174 | 174 | 0 | nach 174 Prüfungen aus Budgetgründen abgebrochen |
| Lauf 4 | 186 | 185 | 1 | `cancel.adapter_reported_cancellation`; Ursache ist der Abbruch im Core, siehe Abschnitt 5 |
| Lauf 5 | 193 | 193 | 0 | vollständig, selbst aufräumend, Exit 0 |
| **Lauf 6** | **193** | **193** | **0** | **wie Lauf 5, auf dem Stand nach dem Datenrennen-Fix `aef78cf`, Exit 0** |

**Nachtrag nach dem Datenrennen-Fix `aef78cf`.** Race-Lauf und Linux-Test-Bild laufen auf diesem Stand ohne Warnung und ohne Fehlschlag durch (jeweiliger Exit 0), die Containerqualifikation ist als Lauf 6 wiederholt: 193 von 193 Prüfungen. Beide Produktbilder sind auf diesem Stand gebaut, `docker compose config` ist mit und ohne das Profil `qoder` gültig, `govulncheck` meldet keinen Befund.

Beim Qualifikationslauf spricht der Core mit `provider = qoder` gegen eine Mock-Laufzeit (`WORKER_QODER_CLI=/opt/qoder/mock-qoder-cli`). Die echte Laufzeit ist im Bild nach dokumentierter Bauweise mit fester Prüfsumme eingebaut; ihre Netzfähigkeit ist im Qualifikationslauf bewusst nicht geprüft, weil der Qualifikationslauf ohne Ausweg gebaut ist.

## 3. Was gemessen ist

**Form des Adaptercontainers.** Kein veröffentlichter Port; rootfs schreibgeschützt; `cap_drop ALL`; `no-new-privileges`; UID und GID 10001; `pids_limit` 128; `mem_limit` 768 m; `/tmp` als tmpfs mit 256 MiB ohne Ausführbarkeit; genau ein Netz und dieses internal; kein Core-Netz; zwei Bind-Einhängungen und keine Dateneinhängung vom Core; kein Docker-Socket; keine Core-Secrets; keine OpenRouter-Schlüssel und keine Client-Token in der Umgebung des Adapters; der Tokenwert nirgends in der Umgebung, nur der Dateipfad; kein Qoder-Token im Core; im Sockelverzeichnis liegt nur der Sockel; Healthcheck vorhanden.

**Auftrag über den Kontrollkanal.** Ergebnis, Versuche und Creditangaben stimmen; der Prompt ist in den zwei Rahmen der Standardeingabe angekommen und steht weder in `argv` noch in der Prozessumgebung; Token nur als Digest aufgezeichnet; Fahnen und Modellkennung wie vorgeschrieben; Sitzungsdateien fallen mit dem Auftragsverzeichnis; danach kein Prozess und kein Promptrest in `/tmp`.

**Laufender Blick von außen.** Während des Auftrags ist der Prozess sichtbar, der Prompt weder in seiner Befehlszeile noch in seiner Umgebung, der Token nur in seiner Umgebung.

**Isolation, beobachtet von der Laufzeit selbst.** Keine Core-DB, keine Core-Tokens, kein OpenRouter-Schlüssel, kein Docker-Socket; DNS und TCP aus dem Adapter heraus blockiert.

**Roher Kontrollkanal von einem fremden Container ohne Mount.** Ohne und mit falschem oder angestücktem Geheimnis abgelehnt; `/v1/hello` bestätigt; unbekannte Route, falsche Methode, ungültiges JSON, unbekanntes Feld, Inhalt nach dem Objekt, abweichende Protokollversion, ungültige Auftragsnummer, leerer Auftrag, fremdes Modell, abweichende Begründung, Ausgabe- und Zeitgrenze außer Reichweite, unbekanntes Format, zu großer Rahmen — alle abgelehnt; gültiger Auftrag angenommen; doppelte Auftragsnummer abgelehnt.

**Neustart, Ausfall, Erholung.** Nach `docker restart` nimmt der Core den Kanal wieder und bucht weiter; dieselbe Auftragsnummer liefert den Duplikatsstatus ohne zweiten Lauf; dieselbe Nummer mit abweichendem Inhalt wird abgelehnt. Nach `docker kill` ist der Adapter gestoppt, ein automatischer Neustart bleibt aus, der Auftrag endet mit `PROVIDER_UNAVAILABLE` und null Laufzeitläufen; nach `docker start` läuft der Auftrag wieder durch.

**Abbruch auf dem Kontrollkanal.** Bei geschlossenem Verbindungsende meldet der Adapter `PROVIDER_CANCELLED` im Bereich `request` nach 2004 ms bei 20000 ms Auftragsfrist, kein Prozess bleibt, das Auftragsverzeichnis ist leer, die Auftragsnummer bleibt als möglicherweise versendet reserviert (`409` mit `sent:true`), und die Laufzeit wird kein zweites Mal gerufen.

## 4. Was der Lauf nicht beweist

- **Egress-Durchsetzung nach außen.** Das Adapter-Netz ist ohne Ausweg gebaut; ein positiver Nachweis auf ein freigegebenes Qoder-Ziel und eine Allowlist außerhalb des Containers stehen aus. Ohne diese Nachweise bleibt die Route deaktiviert.
- **Automatischer Neustart nach unerwartetem Ausfall.** `docker kill` zählt als manueller Stopp, und ein Signal aus dem eigenen PID-Namensraum an PID 1 wird vom Kernel ignoriert. Auf diesem Rechner ist der automatische Neustart über die Kommandozeile nicht auslösbar; gemessen ist nur, dass er nach einem manuellen Stopp ausbleibt (`RestartCount` 0).
- **Abweichung vom Architekturvorschlag.** Abschnitt 6 des Reviews verlangt für den Qoder-Prozess eine eigene UID. Beide Container laufen als UID und GID 10001; die Trennung beruht auf Namespaces, getrennten Dateisystemen und getrennten Secrets. Eine getrennte wirksame Identität ist damit nicht erreicht, und Root auf dem Host liest das Dateisystem des Adapters.
- **Die echte Laufzeit.** Der Qualifikationslauf nutzt die Mock-Laufzeit. Die Unterdrückung von Hooks, Werkzeugen, Plugins und MCP-Meldungen, die Form der Sitzungsdateien und das Verhalten bei ungewöhnlichen Ausgaben sind gegen die echte Laufzeit nicht belegt.
- **Die Speichergrenze von 768 m.** Der Wert ist eine Annahme, keine Messung.

## 5. Neue Befunde aus der Qualifikation

**Der Core gibt einen Client-Abbruch nicht weiter.** Der Adapter bricht bei geschlossener Verbindung innerhalb von etwa zwei Sekunden ab; der Core dagegen läuft einen übernommenen Auftrag bis an die Ergebnisfrist. Ursache ist die MCP-Bibliothek: Sie bindet die Verbindungstrennung nur dann an den Handler-Kontext, wenn die Protokollversion 2026-07-28 oder neuer ausgehandelt wurde (`usesNewProtocol` in `mcp/streamable.go` der Bibliothek `go-sdk` v1.9.1). Die Clients dieses Projekts handeln 2025-06-18, darum wirkt `PropagateRequestCancellation: true` im Core nicht. Die Messung steht im Abschnitt „cancellation through the core“ des Laufs: `PROVIDER_TIMEOUT` an der Ergebnisfrist, kein Restprozess, kein zweiter Aufruf der Laufzeit.

**Die Prüfung auf den Abbruch war falsch grün.** `TestConnectionCloseCancelsTheOrder` ließ die Frist des Auftrags unter der Wartezeit der Prüfung enden, konnte also durch die Frist statt durch die geschlossene Verbindung erfüllt sein. Nach der Korrektur liegt die Frist über allen Wartezeiten und die Prüfung meldet den Grund der Beendigung; sie besteht ohne Verzögerung, weil die Verbindung wirklich schließt. Die Standardbibliothek bietet an `ResponseController` in Go 1.27.5 kein `CloseNotify`; eine Änderung am Adapter war nicht nötig, weil Go den Kontext der Anfrage bei geschlossener Verbindung selbst zurückzieht.

**Ein Datenrennen im Adapter.** Der Race-Lauf im Linux-Bild meldete ein Rennen zwischen `Serve` und `Shutdown`: `Serve` baute den HTTP-Server und schrieb dabei das Feld `srv`, während `Shutdown` es aus dem Abschalt-Goroutine las. Der Fehler war nicht nur theoretisch — er ist genau die Reihenfolge in `cmd/worker-mcp-qoder`, wo `Serve` im Goroutine läuft und der Signalpfad `Shutdown` aufruft. Der HTTP-Server wird jetzt in `Listen` gebaut, bevor irgendein Goroutine läuft; `Serve` benutzt ihn nur und prüft beide Zeiger. Der Race-Lauf war vor dieser Stelle fehlgeschlagen (Exit 1), der Nachweis „Race ohne Warnung“ aus der Adapterqualifikation galt einem früheren Stand und ist überholt. Nach der Korrektur läuft der Race-Lauf ohne Warnung durch.

**Eine Abschaltprüfung war auf Linux fehlerhaft.** `TestFinishShutdownSettlesAnOrderThatWasAlreadySent` las den Zustand des Versuchs, bevor der Auftrag seine Zeile geschrieben hatte, und brach mit „no rows in result set“ ab. Auf dem Windows-Rechner lief die Prüfung durch, weil die Schreibe dort vor der ersten Abfrage erfolgte. Die Abfrage behandelt eine fehlende Zeile jetzt als „noch nicht gesendet“ und wartet weiter; zwanzig Wiederholungen lokal und der Linux-Lauf bestehen. Es ist ein Fehler in der Prüfung, nicht im Ablauf des Abschaltens.

Die Weitergabe des Abbruchs im Core ist dokumentiert und nicht korrigiert: Sie berührt Architektur und Bibliotheksverhalten und bleibt eine Entscheidung des Betreibers. Der Auftrag bleibt bis zur Grenze reserviert und kann Kosten erzeugen.

## 6. Stand nach dieser Stufe

| Punkt | Stand |
| --- | --- |
| Container-Isolation des Adapters | gebaut und offline qualifiziert |
| Kontrollkanal über Unix-Domain-Socket | gebaut, qualifiziert, rohe Prüfung eingeschlossen |
| Offline-Qualifikation | 193 von 193 Prüfungen bestanden, zuletzt auf dem Stand `aef78cf` |
| Regressionsprüfung | lokal 18 Pakete mit Prüfungen, 556 ausgeführte Prüfungen, 0 fehlgeschlagen, 5 Unix-Prüfungen übersprungen; im Linux-Bild dieselbe Suite einschließlich dieser 5 Prüfungen ohne Fehlschlag; Race-Lauf im Container ohne Warnung; `govulncheck` ohne Befund |
| Egress-Nachweis für die produktive Route | offen, Voraussetzung für die Live-Freigabe |
| Live-Schritte | vorbereitet und nicht ausgeführt, siehe [Messschritt 4](../poc/V0_0_2_STEP4_TEST_PLAN.md) |
