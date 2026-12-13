# v0.0.3 · Implementierungs- und Qualifikationsbericht

**Stand 13.12.2026.** Ausgangscommit `5e4f4e4`, der unabhängige Review ist unverändert in `86f85b7` gesichert. Lokale Modelle über einen statischen OpenAI-kompatiblen Endpunkt, ohne Credits, ohne Cloud-Fallback, ohne automatische Modellumschaltung. Kein abrechenbarer Provider-Aufruf, kein Lesen von Zugangsdaten, keine NAS-, Firewall- oder Routeränderung, kein Push. Die Qoder-Route bleibt deaktiviert, OpenRouter ist unverändert.

## 1 Umgesetzt

**Lokaler Adapter (`internal/provider/local`, 801 Zeilen).** Ein Endpunkt je Instanz, `http` oder `https` mit ausdrücklichem Port, ohne Zugangsnachnamen, Query oder Fragment. Je Auftrag genau ein Lesezugriff auf `/v1/models` und genau ein `POST /v1/chat/completions`, nicht streamend, kein Retry, kein Ausweichen, kein zweiter Versuch. Vorprüfung: die konfigurierte Identität muss im Katalog stehen, sonst `PROVIDER_MODEL_MISMATCH`; Zustände wie schlafend oder nicht geladen lehnen vor dem Versand mit `PROVIDER_UNAVAILABLE` ab; ein konfigurierter Kontext über dem gemeldeten lehnt ab. Aus dem Katalog wird nur das vom Endpunkt gemeldete `owned_by` übernommen — eine Quantisierung wird nicht aus der Modellkennung abgeleitet. Die Antwortprüfung verlangt genau eine Choice, verwirft einen Werkzeugaufruf mit `PROVIDER_UNEXPECTED_ACTION`, prüft die Modellidentität der Antwort und verwirft alles über einer MiB. Denktext bleibt im Adapter.

**Abrechnung ohne Messung.** `Estimate` liefert null Erwartungswert und null Obergrenze mit begründetem Text, `Quota` meldet `QuotaState.NoMetering`. Der Dienst führt das als Unsicherheit mit jedem Auftrag: „quota: the endpoint reports no metering, the local limits and the order rate limit are the only bounds". Gebucht wird eine deklarierte Null mit Quelle `local`; bei null Bindung legt der Ledger keine Reservierungszeile an, die Monatsbindung bleibt unverändert. Nach einem Versand erhält jeder Fehlschlag dieselbe deklarierte Null, damit der Versuch als fehlgeschlagen gebucht statt ungeklärt gehalten wird. Eine Meldung in USD oder Credits entsteht nicht.

**SSRF-Absicherung (`guard.go`).** Host und Port sind am Transport festgelegt, `Proxy: nil`, keine Weiterleitung, `ServerName` bei Namen gesetzt, TLS mindestens 1.2. Aufgelöste Adressen werden vor dem Verbindungsaufbau geprüft und nur die geprüfte Adresse wird verbunden, ein Neubinden nach der Prüfung öffnet keinen zweiten Zielrechner. Erlaubt sind Schleife, RFC1918, CGNAT und Tailscale, `::1` und `fc00::/7` plus freigegebene CIDRs; Metadaten-Range, `0.0.0.0/8`, Multicast, `240/4`, `::`, link-lokal und `ff00::/12` sind in jeder Konfiguration gesperrt. Eine Weigerung der lokalen Richtlinie meldet `PROVIDER_DENIED` mit `Sent: false`.

**Konfiguration und Verdrahtung.** `WORKER_PROVIDER=local` mit `WORKER_LOCAL_BASE_URL`, `WORKER_LOCAL_MODEL`, `WORKER_LOCAL_CONTEXT_TOKENS`, `WORKER_LOCAL_REASONING_EFFORT`, `WORKER_LOCAL_ALLOWED_NETS`, `WORKER_LOCAL_CALL_TIMEOUT_MS` und `WORKER_LOCAL_DIAL_TIMEOUT_MS`. Fehlende Basisangaben und eine Auftragsfrist über `WORKER_MAX_TIMEOUT_MS` lehnen ab. Für die lokale Route sind weder Creditgrenzen noch Cloud-Schlüssel nötig; die Qoder-Einstellungen werden für sie nicht gelesen.

## 2 Tests und Messstände

| Prüfung | Ergebnis |
| --- | --- |
| `gofmt -l .`, `go vet ./...` | ohne Befund |
| `go test -count=1 ./...` (Windows-Host) | 19 Pakete, 648 bestandene Prüfungen, 5 übersprungen (nur Unix), 0 Fehlschläge; vor der Stufe 556 |
| `docker build --target race` (Linux, CGO) | Exit 0, `go test -race ./...` ohne Race-Warnung |
| `go test -count=1 -v ./...` im Linux-Container | 655 bestandene Prüfungen, 0 übersprungen, 0 Fehlschläge |
| Neue Prüfungen | 49 Testfunktionen: 26 Adapter, 12 Absicherung, 7 Dienst, 4 Konfiguration |
| Live, eine synthetische Delegation | siehe unten |

**Live-Messstand.** Nativer Windows-Bau `0.0.3`, Engine Basalt auf `http://127.0.0.1:8080/v1`, Modell `Qwen3.8-Flash-Next NVIDIA-NVFP4`, Kontext 262144. Ein Auftrag über `worker_execute` mit `data_class=synthetic`, 512 Ausgabetoken, Auftragsfrist 40 s:

```
answer_status=ok result='bereit' duration_ms=1508 provider=local
model=Qwen3.8-Flash-Next NVIDIA-NVFP4 subprovider=basalt
input_tokens=96 output_tokens=41 cost_usd=0 cost_source=local
uncertainties=["quota: the endpoint reports no metering, …"]
```

`worker-mcp verify` danach: `integrity=ok`, `requests=1`, `attempts_booked=1`, keine Zeile `bound_*` — die Monatsbindung ist unberührt. Vorherige Kataloglesezugriffe waren bestätigend: Identität `loaded`, `owned_by=basalt`, `n_ctx=262144`.

**Gefunden und behoben.** Der erste Live-Auftrag schlug mit 16 Ausgabetoken als `PROVIDER_INVALID_RESPONSE` fehl. Die Ursache ist real: Basalt antwortet als Reasoning-Engine mit `content: null`, `reasoning_content` gefüllt und `finish_reason: "length"`, wenn das Ausgabebudget für den Denktext draufgeht. Der Adapter sagt jetzt ausdrücklich „answer truncated at the output limit" statt „fehlender Inhalt" und behält den Denktext für sich. Für den Nachweis der Antwortform war ein zusätzlicher, unverändernder Diagnose-`POST` mit zwei Ausgabetoken an dieselbe Engine nötig — zusammen also zwei Engine-Berührungen statt der vorgesehenen einen. Zweiter Fund: eine Weigerung der Absicherung meldete `Sent: true` und hätte die Reservierung ungeklärt gehalten; sie meldet jetzt `Sent: false` und gibt frei. Die Nachprüfung zu v0.0.2 hatte mit N-1 eine verwandte Meldeungenauigkeit beschrieben; die hier gefundene lag tiefer, im Zustand des Versuchs.

## 3 Grenzen

- Ein Endpunkt je Instanz. Wechseln zwei Engines sich auf derselben URL ab, bleibt das eine Instanz mit fester Identität; ein Wechsel ist eine Konfigurationsänderung des Betreibers, kein Verhalten des Workers. Ein Modellkatalog wird bewusst nicht gecacht, weil sonst ein veralteter Zustand bedient würde.
- Die Vorprüfung ist ein Lesezugriff, keine Zusicherung, dass die nächste Anfrage dieselbe Engine erreicht. Die Gleichheit der Modellkennung in der Antwort ist die eigentliche Grenze.
- Deklarierte Null heißt nicht kostenlos. Strom, GPU-Zeit und Wärmeproduktion werden nicht gemessen; gemessen sind nur die vom Endpunkt gemeldeten Token.
- Die Reichweite der Route aus dem Container ist ungeprüft: `127.0.0.1` ist im Container der eigene Rechner. Die Abbildung auf den Wirt oder das LAN fällt mit v0.0.4.
- Maya ist nicht live geprüft. Die Modellkennung `glm-5.3-flash` ist für diese Engine dokumentiert, aber Maya M, L, EXL3 3,05 und 4,05 teilen sich dieselbe Kennung, woraus keine Quantisierungsangabe abgeleitet wird.
- Engine-Verwaltung, GPU-Steuerung und Abbruch des Rechenbetriebs liegen außerhalb. Ein nach einem Abbruch weiterlaufender Auftrag bleibt bis zur Frist gebunden.

## 4 Offen

1. Maya über denselben Adapter qualifizieren, einschließlich `WORKER_LOCAL_REASONING_EFFORT=high`, bevor ein Profil darauf zeigt.
2. Container-Reichweite auf den Wirts-Rechner entscheiden und messen, zusammen mit dem ersten NAS-Deployment in v0.0.4.
3. Zweite gleichzeitige Engine: zweite Instanz mit eigenem Port, eigenem Profil und eigenen Tokens; Zuordnung zwischen Profilen und Engines ist Sache des Betreibers.
4. Empfehlung für Ausgabetoken bei Reasoning-Modellen dokumentieren, damit ein zu kleines Budget nicht als Providerfehler erscheint.
5. Unabhängige Nachprüfung dieser Stufe.
