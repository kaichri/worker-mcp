# v0.0.3 · Unabhängige lokale Nachprüfung

**Stand 13.12.2026.** Geprüfter Stand: HEAD `6443fa4`, Implementierung `afc15c8`, Diff gegen `86f85b7`. Gelesen: [Übergabe](../../HANDOFF.md), [Implementierungsbericht](V0_0_3_IMPLEMENTATION_REPORT.md), der vollständige Diff und alle berührten Quelldateien. Diese Nachprüfung ist unabhängig von der Umsetzung durchgeführt. Ausgeführt wurden nur lokale Regressionstests der berührten Pakete; keine Inferenz- und keine Engine-Aufrufe, keine Codeänderung, kein Commit, kein Push, keine NAS-Änderung.

## 1 Methodik

Vollständige Lektüre von `internal/provider/local` (Adapter und Absicherung), der Diffs in `internal/execute/service.go`, `internal/provider/provider.go`, `internal/config/config.go` und `cmd/worker-mcp/main.go`, der 49 neuen Prüfungen, des Ledger-Reservierungspfads und der Fehlerpfade von OpenRouter und Qoder. Gezielt ausgeführte Regressionstests auf HEAD: `gofmt -l .` und `go vet ./...` ohne Befund, `go test -count=1 ./internal/provider/local/ ./internal/execute/ ./internal/config/` mit 201 bestandenen Prüfungen und 0 Fehlschlägen. Die im Implementierungsbericht genannten Gesamtmessstände (Windows 648 bestanden, 5 übersprungen; Linux 655 bestanden; Race-Stufe ohne Warnung) wurden nicht wiederholt, sondern nur die berührten Pakete.

## 2 Befunde nach Schwerpunkt

**Lokaler Provider und Modellidentität — erfüllt.** Je Auftrag genau ein Kataloglesezugriff (`GET /models`) und genau ein Chat-Aufruf; Zähler `Chats()` und `Probes()` machen beides beobachtbar und sind in den Prüfungen enthalten. Die Vorprüfung verlangt die konfigurierte Identität im Katalog und lehnt schlafende oder nicht geladene Zustände vor dem Versand ab; die Antwortprüfung verlangt dieselbe Identität erneut. Ein Wechsel der Engine wird damit in beide Richtungen erkannt: zwischen zwei Aufträgen durch die Vorprüfung (Auftrag wird freigegeben und bleibt wiederholbar), innerhalb eines Auftrags durch die Antwortprüfung (`PROVIDER_MODEL_MISMATCH`, gesendet, mit deklarierter Null gebucht). Die Auftragsausführung ist mit einer Slot-Kapazität von 1 seriell, ein gleichzeitiger Wechsel während eines laufenden Auftrags kann nicht auftreten.

**SSRF, DNS, IP-Pinning, IPv6, Redirects, Proxy — erfüllt.** Host und Port sind am Transport gepinnt, `Proxy: nil`, TLS-Servername bei Namensendpunkten fest gesetzt, mindestens TLS 1.2. Redirects werden nie gefolgt (`http.ErrUseLastResponse`, geprüft); eine 3xx-Antwort fällt in die ungültige Antwortklasse mit `Sent: true` — zutreffend, denn die Anfrage war draußen. Die Adressprüfung löst auf und wählt die geprüfte Literaladresse für den Verbindungsaufbau; ein Neubinden des Namens zwischen Prüfung und Verbindung öffnet kein anderes Ziel, weil die geprüfte Adresse selbst gewählt wird. IPv6 ist abgedeckt: `::1` und `fc00::/7` erlaubt, link-lokal, Multicast und `::` verboten (jeweils geprüft). Die Metadaten-Range bleibt auch mit `0.0.0.0/0` gesperrt, weil die Verbotsliste vor der Erlaubnisliste steht. Eine Weigerung der lokalen Richtlinie meldet `Sent: false` und gibt die Reservierung frei; ein Dial-Fehler wird als nicht gesendet klassifiziert. Ein Restpunkt steht in Befund L2.

**Trennung lokaler und kostenpflichtiger Provider — erfüllt mit einem Befund.** Die Verdrahtung ist eine disjunkte Fallunterscheidung; für die lokale Route sind weder Creditgrenzen noch Cloud-Schlüssel nötig, und die Qoder-Einstellungen werden nicht gelesen (geprüft). `Cloud() = false` unterwirft die Route nur nicht der Cloud-Freigabe; die Datenklassensperren der Richtlinie sind unverändert und gelten weiter — die lokale Route erlaubt keine vertraulichen Daten. Der Befund M1 betrifft einen geteilten Abrechnungspfad.

**NoMetering, Ledger, unbekannte Usage, Duplikate — erfüllt.** `QuotaState.NoMetering` überspringt die Schlüsselgrenzenprüfung, die lokale Route erreicht `BUDGET_UNVERIFIED` nie. Bei null Bindung erhält die Reservierungstabelle keine Zeilen (Betrag 0 wird übersprungen, geprüft im Ledger-Code), die Monatsbindung wird nicht angefasst (`TestFreeOrdersNeverConsumeTheMonthWindow`). Erfolge und gesendete Fehlschläge buchen die deklarierte Null mit Quelle `local`; ein gesendeter Fehlschlag ohne Nutzungsmeldung bleibt gehalten, ein Wiederholungsversuch antwortet mit `UNRESOLVED_BILLING`, ohne die Engine erneut zu rufen (geprüft). Duplikate und Abweichungen bei gleicher `request_id` laufen über den unveränderten Ledger-Pfad; ein Wiederholung ruft die Engine nicht erneut (geprüft). Token-Angaben des Endpunkts werden übernommen, fehlen sie, bleiben sie als unbekannt gemeldet; Kosten werden nie aus Token abgeleitet.

**Frist, Abbruch, Abschneidung — erfüllt.** Vor dem Versand geprüfter Abbruch gilt als nicht gesendet. Jeder Aufruf trägt die eigene Auftragsfrist; eine Fristüberschreitung wird als gesendet klassifiziert (konservativ, zutreffend) und mit deklarierter Null gebucht. Abschneidung wird in beiden vorkommenden Formen erkannt: ohne Inhalt bei erschöpftem Ausgabebudget als Fehler „answer truncated at the output limit" (neu, geprüft gegen die echte Antwortform), mit Teilinhalt und `finish_reason=length` als Erfolg mit der unveränderten Unsicherheit „output truncated at max_output_tokens" (seit v0.0.1, geprüft).

**Kontextgrenzen einschließlich Thinking-Tokens — erfüllt, mit Annahme.** Die Eingabeschätzung zählt ein Token je Nutzlastbyte und liegt damit über jedem Tokenizer; dazu kommen 64 Token Vorlage-Marge und die Ausgabegrenze. Thinking-Tokens verbrauchen das Ausgabebudget desselben Auftrags, sind also in der Rechnung enthalten; ohne Inhalt endet der Auftrag als Abschneidungsfehler statt als falscher Erfolg. Die 64 Token sind eine Annahme: überschreitet die serverseitige Vorlagenerweiterung sie, scheitert der Auftrag sicher an der Engine (Fehler, kein Kostenrisiko) — Befund L1.

**Modellwechsel Basalt/Maya am selben Endpunkt — erfüllt.** Die Modellidentität wird nicht aus der Kennung auf eine Quantisierung geschlossen; der Katalogeintrag liefert nur das Endpunkt-gemeldete `owned_by` als Laufzeitfamilie. Ein Wechsel zwischen Aufträgen wird von der Vorprüfung abgefangen, ein Wechsel zwischen Katalog und Chat von der Antwortprüfung. Eine Quantisierungsumstellung bei gleichbleibender Kennung ist für den Worker unsichtbar und bleibt Betreiberwissen.

**Unveränderte OpenRouter- und Qoder-Regeln — erfüllt.** Keine Datei dieser Adapter ist im Diff enthalten. Der geteilte Fehlerabrechnungspfad hat sich geändert (M1), ist aber für beide heute wirkungslos: OpenRouter und Qoder setzen auf Fehlerpfaden keine Nutzung, und ihre Prüfungen pinnen, dass unbekannte Kosten unbekannt bleiben.

## 3 Befundliste

| Nr. | Schwere | Befund | Empfehlung |
| --- | --- | --- | --- |
| M1 | Mittel | `reportedUSD` in `internal/execute/service.go` bucht auf gesendeten Fehlschlägen aller Provider die gemeldete Kosten statt sie als unbekannt zu halten. Für OpenRouter und Qoder ist die Änderung heute wirkungslos (verifiziert: deren Fehlerpfade tragen keine Nutzung), aber die neue Semantik ist nur durch lokale Fixtures gepinnt, nicht durch eine kostenpflichtige Route | In v0.0.5 einen Fixture-Test auf einer USD-Route ergänzen, der eine Nutzung auf dem Fehlerpfad meldet, oder die Buchung auf `NoMetering`-Routen eingrenzen |
| L1 | Niedrig | Die Vorlage-Marge von 64 Token ist eine Annahme. Überschreitet die serverseitige Erweiterung sie, scheitert der Auftrag sicher an der Engine, ohne Kosten zu erzeugen | Fehlklassifikation bei der Maya-Qualifikation beobachten; erst bei Befund konfigurierbar machen |
| L2 | Niedrig | Die Adressprüfung deckt IPv4-abgebildetes IPv6 (`::ffff:169.254.169.254`) korrekt ab, weil die Bereichsprüfung abbildet; eine Prüfung mit dieser Schreibweise fehlt in der Testliste | Testfall in guard_test ergänzen, wenn die Datei ohnehin berührt wird |
| I1 | Information | Eine 3xx-Antwort erscheint als `PROVIDER_INVALID_RESPONSE` mit `Sent: true`. Klassifikation und Sendestatus sind zutreffend; der Meldungstext unterscheidet sie nicht von anderen ungültigen Antworten | Kein Handlungsbedarf |
| I2 | Information | Die lokale Route verschleiert nichts über ihren Weg: ein per `WORKER_LOCAL_ALLOWED_NETS` freigegebener Zielbereich außerhalb der lokalen Bereiche führt zur Aussage, der Auftrag habe die Maschine verlassen | Kein Handlungsbedarf |

## 4 Klärung der Live- und Diagnoseaufrufe

Aus den vorhandenen Messdaten der Qualifikationssitzung, ohne neue Aufrufe:

| Aufruf | Anzahl | Anlass |
| --- | --- | --- |
| `worker_execute`-Aufträge an die Engine | 2 | `v003-live-1` (16 Ausgabetoken, fehlgeschlagen, Abschneidung) und `v003-live-2` (512 Ausgabetoken, erfolgreich); je Auftrag 1 Kataloglesezugriff und 1 Chat-Aufruf laut Adaptervertrag und Prüfungen |
| `POST /v1/chat/completions` insgesamt | 3 | die 2 Auftragsaufrufe und 1 Diagnoseaufruf mit `max_tokens=2` zur Feststellung der Antwortform |
| `GET /v1/models` insgesamt | 3 | 2 durch die Aufträge, 1 von Hand als Engineprobe vor dem ersten Auftrag |
| Diagnoseaufrufe außerhalb von `worker_execute` | 1 | der oben genannte POST; er hat nichts geändert und nichts gebucht |

Inferenz hat also dreimal stattgefunden: zwei Auftragsaufrufe und ein Diagnoseaufruf — nicht, wie im Implementierungsbericht zusammengefasst, „zwei Engine-Berührungen" insgesamt; die Formulierung bezog sich dort auf die chat-seitigen Aufrufe und unterschlägt die Kataloglesezugriffe. Diese Nachprüfung selbst hat keine Engine-Aufrufe ausgeführt.

## 5 Eignung für v0.0.4 — erstes Synology-Deployment

Die Architektur trägt die gewünschte Topologie:

- **Eigenständiger Docker-Dienst auf der DS423+.** Keine Änderung gegenüber dem qualifizierten Containermodell von v0.0.1/v0.0.2; die lokale Route fügt nur eine ausgehende Verbindung hinzu.
- **Lokale LLMs abwechselnd auf dem Windows-PC, Port 8080.** Aus Sicht des Containers ist die Engine unter ihrer LAN-Adresse zu konfigurieren; `192.168.0.0/16` gehört zu den standardmäßig erlaubten Bereichen, `WORKER_LOCAL_ALLOWED_NETS` ist dafür nicht nötig. Namens- und Literalendpunkte sind beide nutzbar; die Auflösung je Auftrag verträgt sich mit DHCP-Änderungen, die Identitätsprüfung je Auftrag mit dem Wechsel der Engine auf demselben Port. Zwei gleichzeitige Engines bleiben wie dokumentiert zwei Instanzen.
- **Abgesicherter LAN-Zugriff auf die Inferenzserver.** Die Absicherung verbietet standardmäßig jede öffentliche Adresse und die Metadaten-Range auch mit weiter Konfiguration; ohne Router-Freigabe bleibt die Engine intern. Die Verbindung selbst ist Klartext-HTTP auf dem LAN: die Identitätsprüfung begrenzt eine Manipulation, authentifiziert den Inhalt aber nicht. Diese Entscheidung gehört nachgeholt: entweder HTTPS am Endpunkt oder ausdrücklich dokumentierte Akzeptanz des LAN-Segments als vertrauenswürdige Zone.
- **Worker MCP über LAN und WAN analog CK MCP.** Vom lokalen Provider unberührt; die Vorgaben aus [Deployment](../../DEPLOYMENT.md) und [Roadmap](../../ROADMAP.md) gelten unverändert.
- **Keine direkte Internetfreigabe der Inferenzserver.** Erfüllt durch Unterlassen; der Adapter eröffnet keinen Pfad, der eine Freigabe ersetzen würde.

Auflagen vor bzw. während v0.0.4:

1. Kein Profil darf auf Maya zeigen, bevor sie über denselben Adapter qualifiziert ist, einschließlich `WORKER_LOCAL_REASONING_EFFORT=high`.
2. Die Container-Reichweite auf die Engine (LAN-Adresse statt `127.0.0.1`) ist im ersten NAS-Lauf zu messen; die Konfiguration ändert dafür nur die Basis-URL.
3. Die Klartext-Entscheidung zum LAN ist zu treffen und zu dokumentieren.
4. Die Verfügbarkeit der Route hängt vom eingeschalteten Windows-PC ab; die nicht geladenen Zustände der Vorprüfung liefern dazu ein sauberes, nicht gesendetes `PROVIDER_UNAVAILABLE`. Das Ausweichen auf eine andere Route ist v0.0.5 und gehört nicht in v0.0.4.

## 6 Empfehlung

**GO für v0.0.4** (erstes kontrolliertes Synology-Deployment) unter den vier Auflagen oben. Kein Befund blockiert; M1 ist eine Festigungsaufgabe für v0.0.5, L1 und L2 sind Beobachtungs- bzw. Gelegenheitsposten. Die Stufe v0.0.3 gilt als nachgeprüft.
