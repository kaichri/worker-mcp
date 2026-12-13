# Erste echte Delegation · Vorbereitung

**Überholt am 13.12.2026: der Auftrag wurde genau einmal ausgeführt.** Die gemessenen Werte stehen in den [Ergebnissen](benchmarks/V0_0_1_FIRST_DELEGATION_RESULTS.md). Der Text unten ist der Vorbereitungsstand vor dem Aufruf und bleibt unverändert.

**Keine Freigabe, kein Aufruf.** Stand 13.12.2026. Dieser Entwurf beschreibt genau einen abrechenbaren Auftrag nach [v0.0.1](V0_0_1.md) Schritt 6. Er darf erst nach ausdrücklicher Freigabe des Betreibers stattfinden. Die Vorbereitung ersetzt keine Freigabe und keinen Kontoabgleich.

Der in der [Nachprüfung](reviews/V0_0_1_DEEPSEEK_FOLLOWUP_REVIEW.md) als **N-1** gemeldete Dokumentationsfehler ist behoben: die Vor- und Nachprüfung mit `verify` und `blocks` läuft jetzt mit beschreibbarem Mount bei gestopptem Dienst, wie im [Restore-Runbook](runbooks/RESTORE.md). Die korrigierten Befehle sind lokal mit einem isolierten Testvolume geprüft (Abschnitt „Vor- und Nachprüfung“).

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
  "max_output_tokens": 1200,
  "format": "text",
  "min_quality": "standard"
}
```

`request_id` ist je Auftrag neu zu vergeben. Ein zweiter Versuch mit derselben ID und abweichendem Text wird als `DUPLICATE_REQUEST_MISMATCH` abgelehnt, ein identischer Aufruf wird nicht erneut versendet. Seit dem Review gilt zusätzlich: Wurde ein Versuch nachweislich nicht versendet (`released`), darf dieselbe ID einen neuen Versuch anlegen; ein Versuch im Zustand `sent`, `held` oder `booked` wird nie erneut versendet. Für diesen Aufruf gilt unabhängig davon die Abbruchregel: kein zweiter POST.

`max_output_tokens` ist mit 1200 bewusst höher als die erwartete Antwort von rund 150 Tokens. Das Modell kann Reasoning ausgeben; die Output-Grenze deckt Antwort und Reasoning gemeinsam ab. Der Preisunterschied beträgt rund 0,0002 USD.

## Modellauswahl

**Quelle.** Öffentlicher OpenRouter-Katalog, abgerufen am 2026-12-12T23:53:37Z ohne Schlüssel und ohne Kosten: `models`, `models/{autor}/{slug}/endpoints`, `endpoints/zdr`, `providers` sowie die Routing-Dokumentation. Alle Werte unten stammen aus diesem Abruf und sind am Versuchstag erneut zu prüfen. Nichts davon ist zugesichert.

**Kriterien.** Die Route muss alle vier Bedingungen erfüllen, sonst lehnt der Adapter oder OpenRouter den Auftrag ab, bevor eine Inferenz stattfindet:

1. `provider.only` auf genau einen Endpunkt-Slug, `allow_fallbacks: false`.
2. `require_parameters: true` — der Endpunkt muss `max_completion_tokens` unterstützen.
3. `data_collection: "deny"` und `zdr: true` — der Endpunkt muss in der ZDR-Liste stehen, mit `safety_retention: false`.
4. `status: 0` und ein Preis, der zum konfigurierten `max_price` passt.

**Empfehlung.** `deepseek/deepseek-v4-flash` über den Endpunkt-Slug `azure` (Tag `azure/us`).

| Merkmal | Wert aus dem Katalog |
| --- | --- |
| Modell-ID | `deepseek/deepseek-v4-flash` (DeepSeek V4 Flash 0423) |
| Endpunkt | Azure, Slug `azure`, einziger Azure-Endpunkt dieses Modells |
| Preis | 0,21 USD je Million Input-Tokens, 0,56 USD je Million Output-Tokens, kein Request-Preis |
| ZDR | in der ZDR-Liste, `safety_retention: false` |
| Parameter | `max_completion_tokens`, `reasoning`, `reasoning_effort` unterstützt |
| Ausgabegrenze | 384 000 Tokens |
| Verfügbarkeit | 99,19 % in den letzten 24 Stunden |

Gründe: einziger Endpunkt dieses Modells, der `max_completion_tokens` unterstützt; damit ist die Preisangabe eindeutig und es gibt keine Varianten mit abweichendem Preis. Derselbe Provider-Pfad ist mit `openai/gpt-4.1-nano` bereits als Konnektivitätstest qualifiziert.

**Günstigere Alternativen, nicht für den ersten Aufruf.**

| Modell-ID | Endpunkt-Slug | Preis je Million Input/Output | Einschränkung |
| --- | --- | --- | --- |
| `qwen/qwen4-35b-a3b` | `primeintellect` | 0,03/0,18 (flex), 0,06/0,36 (fp8), 0,12/0,72 (fast) | drei Varianten je Slug; `max_price` muss auf die teuerste Variante gesetzt werden, sonst kann die Anfrage abgelehnt werden |
| `deepseek/deepseek-v4.1-flash-1017` | `primeintellect` | 0,194/0,70 | Preisüberschreibungen nach UTC-Zeitfenster im Modellkatalog |
| `qwen/qwen3.5-9b` | `primeintellect` | 0,036/0,053 (flex) | kein `reasoning_effort`, Ausgabegrenze 40 960 |

**Nicht verwendbar unter den Adaptergrenzen.** `xiaomi/mimo-v2.6-pro` und `minimax/minimax-m4` haben keinen ZDR-Endpunkt mit `max_completion_tokens`; `minimax/minimax-m4` hat überhaupt keinen ZDR-Endpunkt. `openai/gpt-4.1-nano` bleibt der bereits qualifizierte Konnektivitätstest und ist keine Empfehlung für diese Aufgabe.

## Konfiguration für den Aufruf

Nur in `config.env` des Betreibers, nie in Git. Preise und Modell-ID stammen aus dem Katalog am Versuchstag und werden vor dem Versand erneut geprüft.

```text
WORKER_PROVIDER=openrouter
WORKER_OR_BASE_URL=https://openrouter.ai/api/v1
WORKER_OR_API_KEY_FILE=/run/secrets/openrouter_api_key
WORKER_OR_MODEL=deepseek/deepseek-v4-flash
WORKER_OR_SUBPROVIDER=azure
WORKER_OR_PRICE_INPUT_NANO_PER_MTOK=210000000
WORKER_OR_PRICE_OUTPUT_NANO_PER_MTOK=560000000
WORKER_OR_PRICE_REQUEST_NANO=0
WORKER_OR_INPUT_OVERHEAD_TOKENS=64
WORKER_OR_CALL_TIMEOUT_MS=30000
WORKER_MAX_OUTPUT_TOKENS=1200
WORKER_REQUEST_LIMIT_USD=0.01
WORKER_MONTH_LIMIT_USD=0.10
```

`WORKER_OR_REASONING_EFFORT` bleibt leer. Der Auftrag sendet damit kein Reasoning-Parameter und hat dieselbe Form wie der qualifizierte Konnektivitätstest. Soll später ein Reasoning-Auftrag laufen, sind `WORKER_OR_REASONING_EFFORT` und ein positives `WORKER_OR_REASONING_OUTPUT_BOUND` gemeinsam zu setzen.

Der Input-Bound zählt die tatsächlich übertragenen Anfragebytes einschließlich Systemanweisung und Nachrichtenrahmen; `WORKER_OR_INPUT_OVERHEAD_TOKENS` ist zusätzlicher Spielraum mit Default 64 und erzwungenem Minimum 32. Ein Wert unter dem Minimum wird beim Start abgelehnt. Der daraus berechnete Betrag ist eine Reservierung und kein garantierter Kostendeckel; die tatsächliche Abrechnung des Anbieters bleibt maßgeblich.

**Erwartete Größen.** Die serialisierte Anfrage für diesen Auftrag umfasst rund 913 Byte. Daraus folgen 977 gebundene Input-Tokens und mit 1200 Output-Tokens eine Reservierung von 877 170 Nano-USD, also rund 0,00088 USD. Die Erwartung des Adapters liegt bei rund 0,00072 USD. Beide Werte liegen weit unter dem Auftragslimit von 0,01 USD und unter dem freigegebenen Rahmen von 0,10 USD.

**Budgetgrenzen, technisch durchgesetzt.**

| Grenze | Wert | Durchsetzung |
| --- | --- | --- |
| Schlüssellimit des Anbieters | endlich, höchstens 0,10 USD | Anbieter; ohne endliches Limit bricht der Adapter mit `BUDGET_UNVERIFIED` ab |
| Auftragslimit im Ledger | 0,01 USD | `WORKER_REQUEST_LIMIT_USD`, vor jedem Provideraufruf |
| Monatslimit im Ledger | 0,10 USD | `WORKER_MONTH_LIMIT_USD`, entspricht dem freigegebenen Rahmen |
| Preisdeckel der Anfrage | 0,21 / 0,56 USD je Million | `max_price` im Payload; OpenRouter führt die Anfrage nicht aus, wenn der Preis nicht verfügbar ist |
| Ausgabegrenze | 1200 Tokens | `max_completion_tokens` |
| Versuche | genau einer | kein Retry, kein Fallback im Adapter, Abbruchregel unten |

Das Monatslimit ist gegenüber dem früheren Entwurf von 1 USD auf 0,10 USD gesenkt, damit die Konfiguration den freigegebenen Rahmen nicht überschreitet. Eine Erweiterung braucht eine neue Freigabe.

## Schlüssel

- Frischer, widerrufbarer Inferenzschlüssel nur für diesen Versuch, ohne Managementrecht, ohne automatische Aufladung, mit hartem Limit und kurzer Ablaufzeit.
- Der Adapter prüft vor dem Versand den Schlüsselzustand: kein Management-Schlüssel, endliches `limit` und `limit_remaining`, Ablauf nicht unmittelbar bevorstehend. Fehlt eines, startet kein Auftrag.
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
  --max-output-tokens 1200 --format text --min-quality standard
```

Der vorgesehene Pfad nach [v0.0.1](V0_0_1.md) ist ein einzelner Codex-Aufruf, der nur Vertrag und Beispiel übergibt. Der direkte Aufruf dient der Messung und als Rückfallweg. Kein Aufruf ohne Freigabe.

Der Hostname im Beispiel setzt den ungeprüften TLS- und Proxy-Pfad voraus. Für den ersten Aufruf ist ein bereits geprüfter Pfad zu wählen, zum Beispiel Loopback auf dem lokalen Container.

## Vor- und Nachprüfung

Beide Befehle laufen lokal im Container, ohne zusätzlichen MCP-Endpunkt. Der Dienst muss dafür gestoppt sein, und das Volume wird **beschreibbar** eingebunden:

```bash
docker compose stop worker-mcp
docker run --rm -v worker-mcp-data:/data \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<freigegebener Tag> \
  verify /data/worker.sqlite3
docker run --rm -v worker-mcp-data:/data \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<freigegebener Tag> \
  blocks /data/worker.sqlite3
docker compose up -d
```

**Schreibrechte.** `verify` und `blocks` öffnen das Ledger mit `journal_mode(WAL)` und brauchen deshalb ein beschreibbares Verzeichnis. Ein schreibgeschützter Mount scheitert reproduzierbar mit `ledger: schema_version: unable to open database file (14)` und Exit-Code 1. Das ist dieselbe Ursache, die der Restore-Drill aufgedeckt hat; siehe [Restore-Runbook](runbooks/RESTORE.md), Abschnitt 1.

**Lokale Prüfung der korrigierten Befehle.** Durchgeführt am 13.12.2026 mit dem Image `worker-mcp:v0.0.1-a` (Revision `c12f4f4`), Mock-Provider und einem isolierten Volume `worker-mcp-n1-data`, das außerhalb der Compose-Definition angelegt und danach entfernt wurde. Der Prüfstand enthielt einen gebuchten und einen ungeklärten Versuch (`attempts_booked=1`, `attempts_held=1`, `reservations_booked=2`, `reservations_held=2`, `bound_2026-12_nano=10200000`).

| Prüfung | Ergebnis |
| --- | --- |
| `verify` und `blocks` mit beschreibbarem Mount | Exit 0, `integrity=ok`, `no active route blocks` |
| `verify` und `blocks` mit `:ro` | Exit 1, `unable to open database file (14)` — N-1 reproduziert |
| `verify` vor und nach `blocks` | identische Ausgabe |
| Zeilenvergleich aller Tabellen vor und nach beiden Befehlen | `requests`, `attempts`, `reservations`, `route_blocks`, `schema_version` vollständig identisch |
| SHA-256 der Ledger-Datei vor und nach einem weiteren Lauf | identisch, `817d87ba5d6db78697ab1ac426fedc0a40ae9c3481f40c274d91997b59ff56bd` |
| Replay des gebuchten Auftrags danach | `duplicate=true`, `attempts` unverändert, kein Provideraufruf |
| Replay des ungeklärten Auftrags danach | `UNRESOLVED_BILLING`, `duplicate=true`, kein Provideraufruf |

Die administrativen Befehle verändern damit weder Verbrauchsbuchungen noch Reservierungen noch den Duplikatschutz.

Ist eine Route nach dem Aufruf gesperrt, bleibt sie gesperrt, bis der Abgleich mit dem Anbieterkonto erfolgt ist. Entsperrt wird ausschließlich über den lokalen Unterbefehl `unblock <provider> <model> <reason>`; er verweigert bei ungeklärten Versuchen ohne `--force` und schreibt einen Audit-Eintrag. Keine direkten SQL-Änderungen an der Datenbank.

Nach dem Aufruf: Ledger prüfen, Anbieterkonto vor und nach dem Aufruf abgleichen, Schlüssel widerrufen, Ergebnis im Messblatt festhalten.

## Ratengrenzen

Seit dem Review gelten zwei getrennte Grenzen je Client: Transport 120 Anfragen je 60 s für alle POSTs und 10 Aufträge je 60 s für `worker_execute`. Der Auftragszähler zählt jeden Aufruf, auch einen Duplikat-Replay, und lehnt vor jeder Reservierung und vor jedem Provideraufruf ab. Für diesen einen Auftrag ist die Grenze unkritisch; ein 429 oder `RATE_LIMITED` ist trotzdem ein Abbruchgrund nach der Regel unten und kein Anlass für einen zweiten Versuch.

## Messblatt

| Metrik | Quelle | Status vor dem Aufruf |
| --- | --- | --- |
| Modell-ID | `WORKER_OR_MODEL` und Antwortfeld des Anbieters | `deepseek/deepseek-v4-flash`, am Versuchstag zu prüfen |
| Endpunkt-Slug | `WORKER_OR_SUBPROVIDER`, kleingeschrieben | `azure`, am Versuchstag zu prüfen |
| Preise | Katalog des Anbieters am Versuchstag | 0,21 / 0,56 USD je Million, am Versuchstag zu prüfen |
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

## Drei Nachweise, die nicht gleichwertig sind

| Nachweis | Was er belegt | Was er nicht belegt |
| --- | --- | --- |
| Echte MCP-Inferenzdelegation | Worker MCP nimmt einen Auftrag an, reserviert, ruft den Provider einmal auf, siedet und meldet Usage | Qualität des Modells, Einsparung beim Master, Eignung für unbeaufsichtigten Betrieb |
| Echter Codex-Agententest | Ein Codex-Client spricht das MCP-Protokoll, Discovery und Aufruf funktionieren | Dass die Inferenz tatsächlich über den Worker lief; ein Stub-Provider genügt für den Protokollnachweis |
| Einsparung beim Premium-Kontingent von Astra | Netto-Nutzen durch weniger Premium-Tokens bei gleicher Qualität | Ohne direkte Kontingentmessung vor und nach dem Aufruf ist dieser Nachweis nicht erbracht |

Der erste Aufruf liefert höchstens den ersten Nachweis. Der zweite ist mit dem Mock-Provider bereits erbracht. Der dritte braucht eine eigene Messung nach [A/B](benchmarks/AB.md).

## Wenn Astra kein Kontingent hat

Der erste Aufruf ist nicht an Astra gebunden. Er kann über den vorhandenen MCP-Testclient `scripts/mcp_smoke.py` gegen den lokalen Container laufen; das ist der oben beschriebene direkte Pfad. Ein Aufruf aus Qoder heraus ist ebenfalls möglich, ändert aber nichts an den drei Nachweisen oben und ersetzt keine Freigabe.

## Was dieser Aufruf nicht belegt

- Keine Qualitätsaussage über das Modell hinaus für diesen einen Testfall.
- Keine Netto-Einsparung beim Premium-Kontingent.
- Keine Eignung für unbeaufsichtigten Betrieb.
- Keine Freigabe für weitere Aufträge.

## Restrisiken für diesen Aufruf

- Preise, Modell-ID, Endpunkt-Slug und Verfügbarkeit können sich zwischen Katalogabruf und Aufruf ändern. Der Payload trägt deshalb `max_price`; OpenRouter führt die Anfrage nicht aus, wenn der Preis nicht verfügbar ist. Der Betreiber prüft die Katalogwerte trotzdem vor dem Versand.
- Lehnt OpenRouter die Anfrage ab, weil der Preis nicht verfügbar ist oder der Endpunkt die Parameter nicht unterstützt, endet der Versuch als `released` und ist wiederholbar; es entsteht keine Inferenz.
- Antwortet das Modell mit leerem Inhalt oder ausschließlich mit Reasoning, ist das Ergebnis fachlich unbrauchbar. Der Auftrag gilt dann als nicht bestanden, ohne zweiten Versuch.
- Ein Stromausfall zwischen Provideraufruf und Siedlung lässt den Versuch `held`; die Route bleibt bis zum Kostenabgleich gesperrt.
- Der Endpunkt ist auf 99,19 % Verfügbarkeit in 24 Stunden gemessen. Ein Ausfall ist ein Abbruchgrund, kein Anlass für einen zweiten Versuch.
