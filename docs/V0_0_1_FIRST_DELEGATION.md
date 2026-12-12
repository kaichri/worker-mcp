# Erste echte Delegation · vorbereitet, nicht ausgeführt

**Keine Freigabe, kein Aufruf.** Stand 12.12.2026. Dieser Entwurf beschreibt genau einen abrechenbaren Auftrag nach [v0.0.1](V0_0_1.md) Schritt 6. Er darf erst nach ausdrücklicher Freigabe des Betreibers stattfinden. Die Vorbereitung ersetzt keine Freigabe und keinen Kontoabgleich.

## Auftrag

Ein kurzer Go-Unit-Test für den leeren Eingabefall einer synthetischen Funktion. Der Worker liefert ausschließlich Entwurfstext. Dateien anlegen, Befehle ausführen und Tests laufen lassen bleibt beim Master.

**task**

```text
Write one Go unit test for the empty-input case of the function shown in the context.
Return only the complete test file content as plain text.
Do not add explanations, file names or commentary.
```

**context**

```go
package synth

// Sum returns the sum of all values. A nil or empty slice returns 0.
func Sum(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}
```

**Akzeptanzkriterien des Masters**

- Der Text kompiliert als `package synth` mit `import "testing"`.
- Er prüft eine nil-Slice und eine leere Slice und erwartet jeweils 0.
- Keine externen Abhängigkeiten, kein Netz, kein Dateizugriff.
- Der Master legt Funktion und Test in einem temporären Verzeichnis ab und führt `go test` selbst aus.

## Argumente für worker_execute

```json
{
  "request_id": "live-1",
  "task": "Write one Go unit test for the empty-input case of the function shown in the context. Return only the complete test file content as plain text. Do not add explanations, file names or commentary.",
  "context": "package synth\n\n// Sum returns the sum of all values. A nil or empty slice returns 0.\nfunc Sum(values []int) int {\n\ttotal := 0\n\tfor _, v := range values {\n\t\ttotal += v\n\t}\n\treturn total\n}",
  "data_class": "synthetic",
  "cloud_allowed": true,
  "budget": {"usd": "0.01"},
  "timeout_ms": 60000,
  "max_output_tokens": 800,
  "format": "text",
  "min_quality": "standard"
}
```

`request_id` ist je Auftrag neu zu vergeben. Ein zweiter Versuch mit derselben ID und abweichendem Text wird als `DUPLICATE_REQUEST_MISMATCH` abgelehnt, ein identischer Aufruf wird nicht erneut versendet. Seit dem Review gilt zusätzlich: Wurde ein Versuch nachweislich nicht versendet (`released`), darf dieselbe ID einen neuen Versuch anlegen; ein Versuch im Zustand `sent`, `held` oder `booked` wird nie erneut versendet. Für diesen Aufruf gilt unabhängig davon die Abbruchregel: kein zweiter POST.

## Konfiguration für den Aufruf

Nur in `config.env` des Betreibers, nie in Git. Preise und Modell-ID stammen aus dem Katalog am Versuchstag und werden vor dem Versand erneut geprüft.

```text
WORKER_PROVIDER=openrouter
WORKER_OR_BASE_URL=https://openrouter.ai/api/v1
WORKER_OR_API_KEY_FILE=/run/secrets/openrouter_api_key
WORKER_OR_MODEL=<exakte freigegebene Modell-ID>
WORKER_OR_SUBPROVIDER=<freigegebener Endpunkt-Slug, kleingeschrieben>
WORKER_OR_PRICE_INPUT_NANO_PER_MTOK=<Katalogwert am Versuchstag>
WORKER_OR_PRICE_OUTPUT_NANO_PER_MTOK=<Katalogwert am Versuchstag>
WORKER_OR_PRICE_REQUEST_NANO=<Katalogwert am Versuchstag>
WORKER_OR_INPUT_OVERHEAD_TOKENS=64
WORKER_OR_CALL_TIMEOUT_MS=30000
WORKER_MAX_OUTPUT_TOKENS=800
WORKER_REQUEST_LIMIT_USD=0.01
WORKER_MONTH_LIMIT_USD=1
```

Der Input-Bound zählt seit dem Review die tatsächlich übertragenen Anfragebytes einschließlich Systemanweisung und Nachrichtenrahmen; `WORKER_OR_INPUT_OVERHEAD_TOKENS` ist zusätzlicher Spielraum mit Default 64 und erzwungenem Minimum 32. Ein Wert unter dem Minimum wird beim Start abgelehnt. Für ein Reasoning-Modell sind `WORKER_OR_REASONING_EFFORT` und ein positives `WORKER_OR_REASONING_OUTPUT_BOUND` gemeinsam zu setzen. Der daraus berechnete Betrag ist eine Reservierung und kein garantierter Kostendeckel; die tatsächliche Abrechnung des Anbieters bleibt maßgeblich.

Beobachtung vom Prüftag aus [0B.3](poc/PHASE_0B2_RESULTS.md): 0,10 USD je Million Input-Tokens und 0,40 USD je Million Output-Tokens für den damaligen Testkandidaten. Das ist kein aktueller Preis und keine Zusage.

## Schlüssel

- Frischer, widerrufbarer Inferenzschlüssel nur für diesen Versuch, ohne Managementrecht, ohne automatische Aufladung, mit hartem Limit und kurzer Ablaufzeit.
- Ablage ausschließlich in der Secret-Datei außerhalb des Build-Kontexts. Nicht in `config.env`, nicht in Befehlszeilen, nicht in Git.
- Nach dem Versuch widerrufen und den Kontoabgleich dokumentieren.

## Befehle nach Freigabe

Client-Token erzeugen und die Zeile `entry=...` in die Token-Datei übernehmen. Die Zeile enthält den Ablauf als viertes Feld; ein Eintrag ohne Ablauf wird beim Start abgelehnt, und Tokens werden nur beim Start gelesen:

```bash
docker run --rm --entrypoint /usr/local/bin/worker-mcp \
  worker-mcp:<freigegebener Tag> token codex 24 worker:execute
```

Endpunkt starten und Health prüfen:

```bash
docker compose up -d
docker compose ps
```

Direkter Aufruf zur Messung, falls der Codex-Pfad nicht verwendet wird:

```bash
python scripts/mcp_smoke.py --url https://worker.example.com/mcp --token "$TOKEN" \
  --request-id live-1 --task "<task>" --context "<context>" \
  --data-class synthetic --cloud --budget-usd 0.01 --timeout-ms 60000 \
  --max-output-tokens 800 --format text --min-quality standard
```

Der vorgesehene Pfad nach [v0.0.1](V0_0_1.md) ist ein einzelner Codex-Aufruf, der nur Vertrag und Beispiel übergibt. Der direkte Aufruf dient der Messung und als Rückfallweg. Kein Aufruf ohne Freigabe.

Vor dem Aufruf den Ledger-Stand festhalten und nach dem Aufruf erneut prüfen. Beide Befehle laufen lokal im Container, ohne zusätzlichen MCP-Endpunkt:

```bash
docker compose stop worker-mcp
docker run --rm -v worker-mcp-data:/data:ro \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<freigegebener Tag> \
  verify /data/worker.sqlite3
docker run --rm -v worker-mcp-data:/data:ro \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<freigegebener Tag> \
  blocks /data/worker.sqlite3
docker compose up -d
```

Ist eine Route nach dem Aufruf gesperrt, bleibt sie gesperrt, bis der Abgleich mit dem Anbieterkonto erfolgt ist. Entsperrt wird ausschließlich über den lokalen Unterbefehl `unblock <provider> <model> <reason>`; er verweigert bei ungeklärten Versuchen ohne `--force` und schreibt einen Audit-Eintrag. Keine direkten SQL-Änderungen an der Datenbank.

Nach dem Aufruf: Ledger prüfen, Anbieterkonto vor und nach dem Aufruf abgleichen, Schlüssel widerrufen, Ergebnis im Messblatt festhalten.

## Ratengrenzen

Seit dem Review gelten zwei getrennte Grenzen je Client: Transport 120 Anfragen je 60 s für alle POSTs und 10 Aufträge je 60 s für `worker_execute`. Der Auftragszähler zählt jeden Aufruf, auch einen Duplikat-Replay, und lehnt vor jeder Reservierung und vor jedem Provideraufruf ab. Für diesen einen Auftrag ist die Grenze unkritisch; ein 429 oder `RATE_LIMITED` ist trotzdem ein Abbruchgrund nach der Regel unten und kein Anlass für einen zweiten Versuch.

## Messblatt

| Metrik | Quelle | Status vor dem Aufruf |
| --- | --- | --- |
| Modell-ID | `WORKER_OR_MODEL` und Antwortfeld des Anbieters | vor dem Versand zu prüfen |
| Endpunkt-Slug | `WORKER_OR_SUBPROVIDER`, kleingeschrieben | vor dem Versand zu prüfen |
| Preise | Katalog des Anbieters am Versuchstag | vor dem Versand zu prüfen |
| Premium-Input-Tokens | Nutzungsanzeige des Master-Clients | unbekannt |
| Premium-Cached-Tokens | Nutzungsanzeige des Master-Clients | unbekannt |
| Premium-Output-Tokens | Nutzungsanzeige des Master-Clients | unbekannt |
| Premium-Reasoning-Tokens | Nutzungsanzeige des Master-Clients | unbekannt |
| Worker-Input-Tokens | Antwortfeld `usage.input_tokens` | verfügbar nach dem Aufruf |
| Worker-Output-Tokens | Antwortfeld `usage.output_tokens` | verfügbar nach dem Aufruf |
| Gemeldete Kosten | `usage.cost_usd` mit `usage.cost_source` | verfügbar, Herkunft beachten |
| Reservierter Rahmen | `usage.reserved_usd` | verfügbar nach dem Aufruf |
| Laufzeit | `duration_ms` | verfügbar nach dem Aufruf |
| Nacharbeit | Zählung des Masters | nach dem Aufruf zu erheben |
| Korrektheit | Prüfung des Entwurfs durch den Master | nach dem Aufruf |
| Testergebnis | `go test` des Masters | nach dem Aufruf |
| Kontoabgleich | Anbieterkonto vor und nach dem Aufruf | nach dem Aufruf |

Regeln: Unbekannt bleibt unbekannt und wird nicht als null oder kostenlos dargestellt. Eine Schätzung ist kein garantierter Deckel. Ein einzelner Funktionstest ist kein Benchmark. Aus einem Aufruf wird keine bewiesene Einsparung beim Premium-Kontingent abgeleitet.

## Abbruch

- Bei 401, 402, 403, 429, Timeout, abweichendem Modell, abweichendem Endpunkt, fehlender Usage oder unklarer Abrechnung sofort stoppen.
- Kein zweiter POST, kein Wechsel auf ein anderes Modell, kein Wechsel auf Qoder.
- Bei unbekannter Abrechnung bleibt die Reservierung gebunden, bis der Abgleich erfolgt ist.

## Was dieser Aufruf nicht belegt

- Keine Qualitätsaussage über das Modell hinaus für diesen einen Testfall.
- Keine Netto-Einsparung beim Premium-Kontingent.
- Keine Eignung für unbeaufsichtigten Betrieb.
- Keine Freigabe für weitere Aufträge.
