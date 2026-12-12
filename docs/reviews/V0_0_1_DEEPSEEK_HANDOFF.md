# v0.0.1 · Übergabe an den unabhängigen Review

**Stand 12.12.2026.** Der Review wird von DeepSeek Flash Max durchgeführt, unabhängig von der Umsetzung. Prüfgrundlage ist der Code, nicht der Bericht. Der [Implementierungsbericht](V0_0_1_IMPLEMENTATION_REPORT.md) ist nur die Landkarte.

## Haltung

- Der Prüfer liest den tatsächlichen Code und die tatsächlichen Tests und führt sie selbst aus.
- Ein Befund braucht Datei, Stelle und eine Begründung, warum das Verhalten falsch oder riskant ist.
- Kein Befund ohne eigenen Beleg. Vermutungen werden als Vermutung gekennzeichnet.
- Der Prüfer ändert keine Dateien, führt keine Live-Aufrufe aus, liest keine Zugangsdaten und führt keinen Push aus.
- Wo der Bericht etwas behauptet, das der Code nicht hergibt, ist das ein Befund.

## Prüfgrundlage

Commits:

| Commit | Inhalt |
| --- | --- |
| `236b709` | Ausgangsstand vor der Implementierung |
| `feae0fe` | Kern mit Geld-, Richtlinien-, Zugriffs- und Mock-Provider-Modulen |
| `396d3da` | SQLite-Ledger |
| `1e4efed` | Auftragsausführung und MCP-Endpunkt |
| `c7e276a` | Konfiguration, CLI und OpenRouter-Adapter |
| `873a111` | Docker, Compose und Beispielkonfiguration |
| `3edfe08` | Tests und Prüfskripte |
| `b5e1b7f` | Erweiterung des Rauchtests |

Befehle, die der Prüfer selbst ausführen soll:

```bash
gofmt -l .
go vet ./...
go test ./... -count=1
go test ./... -count=1 -v | grep -c '^--- PASS'
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
docker build --target test -t worker-mcp:test .
docker build --target race -t worker-mcp:race .
docker build --target runtime -t worker-mcp:review .
docker compose config --quiet
```

Für die Protokollprüfung mit dem Mock-Provider:

```bash
python scripts/mcp_smoke.py --url http://127.0.0.1:18084/mcp --token "$TOKEN" --request-id review-1
python scripts/mcp_smoke.py --url http://127.0.0.1:18084/mcp --negative
python scripts/codex_mcp_check.py --url http://127.0.0.1:18084/mcp --token "$TOKEN"
```

Der Prüfer benötigt dafür ein lokal gestartetes Testprojekt mit Mock-Provider und ein Testtoken. Kein echter Providerschlüssel, kein NAS-Zugriff.

## Reihenfolge der Prüfung

1. **Überblick und Abgrenzung.** Umfang von v0.0.1 gegen [docs/V0_0_1.md](../V0_0_1.md), [ARCHITECTURE.md](../../ARCHITECTURE.md) und [SECURITY.md](../../SECURITY.md) halten. Alles, was laut Auftrag nicht in v0.0.1 gehört, darf nicht als fehlend bewertet werden.
2. **Geldrechnung.** `internal/money` prüfen: Parsing, Aufrunden, Abrunden, Überlauf, ungültige Eingaben.
3. **Richtlinien und Datenschutz.** `internal/policy` prüfen: Pflichtfelder, Grenzen, unbekannte Felder, Datenklassen, Cloud-Freigabe, Fingerabdruck.
4. **Authentifizierung und Transport.** `internal/auth` und `internal/httpx` prüfen: Token-Hash, Scope, Ablauf, Host, Origin, Methode, Ratenlimit, Bodygröße.
5. **Ledger.** `internal/ledger` prüfen: Transaktionen, Sperren, Reservierung, Versandmarkierung, Abrechnung, Deduplizierung, Wiederherstellung, Schema-Version.
6. **Auftragsablauf.** `internal/execute` prüfen: Reihenfolge der Schritte, Fehlerpfade, doppelte Abrechnung, Abbruch, Zeitüberschreitung, unklare Kosten.
7. **MCP-Endpunkt.** `internal/mcpx` prüfen: genau ein Tool, Schema, kompakte Antwort, Fehler als Tool-Ergebnis, Sitzungs- und Abbruchverhalten.
8. **OpenRouter-Adapter.** `internal/provider/openrouter` prüfen: eine Anfrage, keine Wiederholung, keine Weiterleitung, Preisgrenzen, Datenschutzparameter, Fehlerklassen, Usage-Behandlung.
9. **Konfiguration und CLI.** `internal/config` und `cmd/worker-mcp` prüfen: Pflichtwerte, Fehlermeldungen ohne Schlüssel, Signalbehandlung, Healthcheck.
10. **Container.** `Dockerfile`, `.dockerignore`, `docker-compose.yml`, `config.env.example` prüfen.
11. **Tests.** Aussagekraft der Tests prüfen, nicht nur deren Bestehen.
12. **Bericht.** Abweichungen zwischen Bericht und Code benennen.

## Prüfpunkte

| Thema | Dateien | Frage an den Code |
| --- | --- | --- |
| Codequalität | alle Pakete | Ist jede Funktion verständlich, ohne dass man den Auftrag kennt? Gibt es tote Pfade, unbenutzte Felder oder doppelte Logik? |
| Architekturtreue | `internal/*` | Sind die Grenzen Transport, Katalog, Qualifikation, Adapter und Persistenz eingehalten? Kennt der Core Modellnamen? |
| Übertechnisierung | alle Pakete | Gibt es Abstraktionen, die nur ein Aufrufer nutzt? Gibt es Vorbereitungen für Anforderungen, die nicht in v0.0.1 stehen? |
| MCP-Kompatibilität | `internal/mcpx`, `scripts/mcp_smoke.py`, `scripts/codex_mcp_check.py` | Verhalten sich `initialize`, `tools/list`, `tools/call`, Abbruch und Fehler protokollkonform? Wird ein Tool-Fehler als Tool-Ergebnis und nicht als Protokollfehler gemeldet? |
| Tokeneffizienz | `internal/policy`, `internal/execute`, `internal/mcpx` | Wie groß sind Schema, Beschreibung und Antwort? Wird der Auftrag wiederholt? Enthält die Antwort Rohantworten oder unnötige Felder? |
| Authentifizierung | `internal/auth`, `internal/httpx` | Kann ein Aufruf ohne gültiges Token, mit falschem Scope, mit falschem Origin oder mit fremdem Host durchkommen? Wird die Sitzungs-ID jemals als Identität verwendet? |
| Datenschutz | `internal/policy`, `internal/execute`, `internal/ledger` | Welche Datenklassen sind gesperrt? Wird `cloud_allowed` jemals stillschweigend gesetzt? Werden Aufträge oder Antworten unnötig gespeichert? |
| OpenRouter-Adapter | `internal/provider/openrouter` | Gibt es einen zweiten Versuch, eine Weiterleitung oder eine Ausweichroute? Werden `allow_fallbacks`, `require_parameters`, `data_collection`, `zdr` und `max_price` tatsächlich gesendet? |
| Budgetreservierung | `internal/ledger`, `internal/execute` | Wird vor dem Versand reserviert und dauerhaft bestätigt? Kann ein Auftrag ohne erfolgreiche Reservierung versendet werden? |
| Duplikatschutz | `internal/ledger`, `internal/execute` | Wird dieselbe `request_id` mit anderem Text abgelehnt? Wird ein identischer Auftrag jemals erneut versendet? |
| Unklare Abrechnung | `internal/execute`, `internal/ledger` | Bleibt eine unklare Kostenlage gebunden? Wird sie jemals als null, kostenlos oder freigegeben dargestellt? |
| SQLite-Transaktionen | `internal/ledger` | Werden Reservierung und Versandmarkierung je in einer eigenen Transaktion dauerhaft bestätigt? Gibt es einen Pfad, der ohne Commit versendet? |
| Absturzwiederherstellung | `internal/ledger`, `internal/execute` | Welche Zustände werden nach einem Neustart freigegeben, welche gehalten? Kann ein gehaltener Versuch automatisch erneut versendet werden? |
| Abbruch und Zeitüberschreitung | `internal/execute`, `internal/mcpx`, `internal/provider/openrouter` | Wird der Abbruch bis zum Provider weitergegeben? Wie wird ein Auftrag abgerechnet, der nach dem Versand abgebrochen wird? |
| Docker-Sicherheit | `Dockerfile`, `docker-compose.yml`, `.dockerignore` | Läuft der Container ohne Root, ohne Capabilities, mit schreibgeschütztem Rootfs? Gelangen Geheimnisse oder Testdateien in den Build-Kontext? |
| Synology-Einsatz | `DEPLOYMENT.md`, `docker-compose.yml`, `config.env.example` | Reicht die Konfiguration für den geplanten Betrieb? Welche Schritte aus dem Deployment-Plan sind noch nicht durch Prüfungen gedeckt? |
| Testqualität | alle `_test.go` | Prüfen die Tests Verhalten oder nur Implementierung? Gibt es Tests ohne Aussagekraft? Fehlt ein Negativtest für einen sicherheitsrelevanten Pfad? |

## Eigene Negativversuche

Der Prüfer soll mindestens diese Fälle selbst ausführen und das Ergebnis belegen:

1. Aufruf ohne Token, mit falschem Token, mit abgelaufenem Token.
2. Aufruf mit gültigem Token, aber falschem Origin oder fremdem Host.
3. Aufruf mit `data_class` `business`, `confidential` oder `personal`.
4. Aufruf mit `cloud_allowed` falsch gegen eine Cloud-Route.
5. Aufruf mit unbekanntem Feld, fehlendem `task`, leerem `task`, zu langem `task`, Steuerzeichen im Text.
6. Aufruf mit Budget unter dem reservierten Betrag.
7. Zwei Aufrufe mit derselben `request_id` und unterschiedlichem Text.
8. Zwei Aufrufe mit derselben `request_id` und identischem Text.
9. Aufruf mit Zeitüberschreitung während eines laufenden Auftrags, danach Neustart und Wiederholung.
10. `SIGKILL` während eines laufenden Auftrags, danach Neustart und Wiederholung.
11. Prüfung, ob nach einem Fehler ein zweiter Provideraufruf stattfindet.
12. Prüfung, ob Logs, Fehlermeldungen oder das Ledger Auftragstext, Antworttext oder Schlüssel enthalten.

## Ergebnisformat

Der Prüfer liefert eine Datei `docs/reviews/V0_0_1_DEEPSEEK_REVIEW.md` mit:

- Gesamturteil GO, CONDITIONAL GO oder NO-GO
- Urteil je Prüfpunkt aus der Tabelle oben
- Liste der Befunde mit Schweregrad, Datei, Stelle, Beleg und Vorschlag
- Liste der selbst ausgeführten Befehle mit tatsächlichem Ergebnis
- Liste der Prüfungen, die nicht ausgeführt werden konnten, mit Grund
- Aussage, welche Berichtsaussagen der Code nicht stützt

Kein Befund wird als erledigt markiert, weil der Bericht etwas anderes sagt. Der Prüfer entscheidet nicht über Veröffentlichung oder Produktion.
