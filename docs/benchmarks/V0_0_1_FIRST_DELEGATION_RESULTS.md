# Erste echte Delegation · Ergebnisse

**Stand 13.12.2026 · genau ein abrechenbarer Aufruf, freigegeben und durchgeführt.** Der Auftrag lief über `worker_execute` und den implementierten OpenRouter-Adapter. Kein direkter OpenRouter-Aufruf, kein zweiter Versuch, kein Fallback, kein Retry. Dieser Bericht enthält nur gemessene Werte.

## Umgebung

| Merkmal | Wert |
| --- | --- |
| Image | `worker-mcp:v0.0.1-a`, Revision `c12f4f4` |
| Container | `worker-mcp-live`, isoliert, Loopback `127.0.0.1:18085` |
| Datenbank | eigenes Volume `worker-mcp-dev-data`, `/data/worker.sqlite3` |
| Secrets | `D:\tmp\live\secrets`, außerhalb des Repos und des Build-Kontexts, nur lesend eingebunden |
| Client | `scripts/mcp_smoke.py` |
| Grenzen | UID 10001, schreibgeschütztes Rootfs, `cap_drop ALL`, `no-new-privileges`, 64 Prozesse, 512 MiB, 1 CPU |

## Vorprüfung unmittelbar vor dem Aufruf

Katalogabruf vom 2026-12-13T00:11:55Z, ohne Schlüssel und nicht abrechenbar. Ergebnis `ROUTE_OK`, keine Abweichung von den freigegebenen Bedingungen.

| Bedingung | Befund |
| --- | --- |
| Modell | `deepseek/deepseek-v4-flash`, im Katalog, keine Preisüberschreibungen |
| Endpunkt | genau ein Azure-Endpunkt, Tag `azure/us`, `status: 0` |
| Preise | 0,00000021 USD je Input-Token, 0,00000056 USD je Output-Token, kein Request-Preis |
| Parameter | `max_completion_tokens` unterstützt, Ausgabegrenze 384 000 Tokens |
| Datenschutz | in der ZDR-Liste, `safety_retention: false`, `status: 0` |
| Verfügbarkeit | 99,19 % in 24 Stunden |

## Aufruf

| Parameter | Wert |
| --- | --- |
| `request_id` | `live-1` |
| `data_class` | `synthetic` |
| `cloud_allowed` | `true` |
| `budget` | 0,01 USD |
| `max_output_tokens` | 1200 |
| `timeout_ms` | 60 000 |
| `format` / `min_quality` | `text` / `standard` |
| Zeitraum | 2026-12-13T00:12:40Z bis 00:12:42Z |
| Antwort | `status=ok`, `duplicate=false`, `attempts=1`, keine Unsicherheiten |

## Messwerte

| Metrik | Wert |
| --- | --- |
| Angefordertes Modell | `deepseek/deepseek-v4-flash` |
| Tatsächliches Modell | `deepseek/deepseek-v4-flash` |
| Provider / Endpunkt | `openrouter` / `Azure` |
| Input-Tokens | 133 |
| Output-Tokens | 88 |
| Reasoning-Tokens | nicht separat ausgewiesen; die Antwort enthielt ausschließlich den Testtext |
| Gemeldete Kosten | 0,00007721 USD, `cost_source=reported` |
| Reservierter Rahmen | 0,00087717 USD |
| Gebucht im Ledger | 77 210 Nano-USD |
| Laufzeit | 1435 ms im Ledger, 1441 ms im Protokoll |
| Overrun | nein |
| Versuche | 1 |

Die gemeldeten Kosten stimmen exakt mit den konfigurierten Katalogpreisen überein: 133 × 0,21 USD/Million plus 88 × 0,56 USD/Million ergeben 0,00007721 USD.

## Fachliche Validierung

Der zurückgelieferte Text wurde byte-genau übernommen, 271 Byte, keine Änderung vor der Prüfung. Der Master hat Funktion und Test in einem temporären Verzeichnis angelegt und selbst ausgeführt.

| Prüfung | Ergebnis |
| --- | --- |
| Kompiliert als `package synth` mit `import "testing"` | erfüllt |
| Prüft leere Slice und nil-Slice, erwartet jeweils 0 | erfüllt |
| Keine externen Abhängigkeiten, kein Netz, kein Dateizugriff | erfüllt |
| `go vet ./...` | keine Befunde |
| `go test ./...` | `PASS`, `TestSum_EmptyInput` |
| Mutationsprobe | bei absichtlich falscher `Sum` schlägt der Test für beide Fälle fehl |
| `gofmt -l` | meldet die Datei |

Der Test ist damit nicht leer: er erkennt eine falsche Implementierung sowohl für die leere als auch für die nil-Slice.

## Nachbearbeitung

Genau eine Korrektur: die Datei endet ohne abschließenden Zeilenumbruch, deshalb meldet `gofmt -l` sie. Der Unterschied ist ausschließlich das fehlende Zeilenende am Dateiende. Keine inhaltliche Änderung, keine Ergänzung von Testfällen, keine Umformatierung. Der Aufwand für den Master liegt bei einem Zeichen.

## Ledger

Beide Stände mit `verify` und `blocks` bei gestopptem Dienst und beschreibbarem Mount erhoben.

| Wert | Vor dem Aufruf | Nach dem Aufruf |
| --- | --- | --- |
| `schema_version` | 1 | 1 |
| `journal_mode` | wal | wal |
| `integrity` | ok | ok |
| `requests` | 0 | 1 |
| `attempts_booked` | keine Zeile | 1 |
| `reservations_booked` | keine Zeile | 2 |
| `bound_2026-12_nano` | keine Zeile | 77 210 |
| `bound_request_nano` | keine Zeile | 77 210 |
| Aktive Routensperren | keine | keine |

Der Datensatz enthält genau einen Versuch im Zustand `booked`, keine Zeile im Zustand `held`, `sent`, `reserved` oder `released` und keine offene Reservierung. Die Anfrage steht auf `completed`, `data_class=synthetic`, `cloud_allowed=1`.

## Kontoabgleich und Einschränkung

| Quelle | Vor dem Aufruf | Nach dem Aufruf |
| --- | --- | --- |
| Schlüssel `usage` | 0 | 0 |
| Schlüssel `limit` / `limit_remaining` | 0,1 / 0,1 | 0,1 / 0,1 |
| Schlüssel `is_management_key` | false | false |
| Schlüssel `expires_at` | 2026-12-14T00:10:00Z | unverändert |
| Konto `total_credits` | 10 | 10 |
| Konto `total_usage` | 7,837496585 | 7,837496585 |

**Einschränkung.** Der Schlüsselzähler und der Kontozähler zeigen 52 Sekunden nach dem Aufruf keine Veränderung, obwohl der Anbieter im Aufruf 0,00007721 USD gemeldet hat und das Ledger diesen Betrag gebucht hat. Damit ist der externe Kostenabgleich über den Zähler nicht eindeutig. Mögliche Ursachen sind Rundung im Sub-Cent-Bereich oder verzögerte Abrechnung. Es wurde kein weiterer abrechenbarer Aufruf zur Klärung durchgeführt. Der Betrag bleibt im Ledger als `booked` mit `cost_source=reported` gebunden; der Schlüssel ist durch sein Limit von 0,10 USD und den Ablauf am 2026-12-14 begrenzt.

Diese Einschränkung wurde bereits in [0B.3](../poc/PHASE_0B2_RESULTS.md) beobachtet und ist kein neuer Befund.

## Sicherheits- und Budgetprüfungen

| Prüfung | Ergebnis |
| --- | --- |
| Keine doppelte Provider-Ausführung | erfüllt, genau ein Versuch, `attempts=1` |
| Keine unbegründet offenen Reservierungen | erfüllt, beide Reservierungen `booked` |
| Keine unerwarteten Routensperren | erfüllt, `no active route blocks` |
| SQLite-Integrität | erfüllt, `integrity=ok` |
| Budgetgrenzen | erfüllt, Reservierung 0,00087717 USD unter dem Auftragslimit 0,01 USD, Buchung 0,00007721 USD unter dem Monatslimit 0,10 USD |
| Keine sensiblen Daten gespeichert | erfüllt, `requests` enthält nur Fingerprint und Metadaten, kein Auftragstext und kein Kontext; kein Schlüsselbestandteil im Ledger; Protokoll enthält nur Metadaten |
| Datenschutz der Route | erfüllt, ZDR mit `safety_retention: false`, `data_collection: deny`, `allow_fallbacks: false` |

## Was dieser Aufruf belegt

| Nachweis | Stand |
| --- | --- |
| Erfolgreiche MCP-Inferenzdelegation | erbracht |
| Erfolgreicher Codex-Agententest | nicht Gegenstand dieses Aufrufs; der Protokollnachweis besteht weiterhin mit dem Mock-Provider |
| Nachgewiesene Astra-Token-Einsparung | nicht erbracht |

Ein einzelner Aufruf ist kein Benchmark. Aus ihm wird keine Qualitätsaussage über das Modell hinaus und keine Einsparung abgeleitet.

## Restrisiken

1. **Externer Kostenabgleich.** Der Zähler des Anbieters weicht vom gemeldeten Betrag ab; die Buchung im Ledger stützt sich auf `usage.cost` des Anbieters.
2. **Einzelner Datenpunkt.** Ein Aufruf belegt den Pfad, nicht die Stabilität, die Qualität oder die Kostenstruktur im Dauerbetrieb.
3. **Antwortform.** Das Modell kann bei anderen Aufgaben leeren Inhalt oder reines Reasoning liefern; dafür gilt weiterhin die Abbruchregel ohne zweiten Versuch.
4. **Verfügbarkeit.** Der Endpunkt lag bei 99,19 % in 24 Stunden.
5. **Aufbewahrung.** Es gibt keinen Löschpfad; die Entwicklungsinstanz wird manuell nach der Regel in [SECURITY](../../SECURITY.md) behandelt, höchstens 30 Tage.
6. **Übertragbarkeit.** Die Route ist an den Azure-Endpunkt und an die geprüften Katalogwerte gebunden; ein Wechsel des Endpunkts oder des Modells braucht eine neue Vorprüfung.

## Empfehlung

- **Lokales Dogfooding:** CONDITIONAL GO, beaufsichtigt, nur `synthetic` oder schriftlich `approved`, eigene Entwicklungsinstanz, manuelle Aufbewahrung, Budgetgrenzen unverändert, bei jedem Fehler kein zweiter Versuch, externer Kostenabgleich über die Kontoabrechnung statt über den Zähler.
- **Unbeaufsichtigter Betrieb und NAS-Produktion:** NO-GO, unverändert.
- **Beginn der Qoder-Integration v0.0.2:** CONDITIONAL GO für die Messschritte 1 bis 3 der Reihenfolge in [v0.0.2](../V0_0_2.md), also SDK-Discovery und Nutzungsfelder, Pin der offiziell unterstützten Schnittstelle mit Prüfsummen sowie getrennte Messung von Prozess-Overhead, Antwortlatenz und Aufräumzeit. Keine Implementierung des Adapters, keine Änderung an v0.0.1, eigene Freigabe je Schritt.
