# Qualifikationswerkzeug: Ressourcen- und Recovery-Messung

Reproduzierbarer Aufbau für die Ressourcenmessung und die Crash-Recovery-Prüfung
des echten Linux-Binaries mit dem eingebauten Mock-Provider. Referenzmessung:
[Phase-3-Bericht](../../docs/reviews/V0_0_6_PHASE3_REPORT.md), Abschnitt 9 und 4.
Das Werkzeug läuft offline und synthetisch: keine echte Inferenz, keine
kostenpflichtigen Provider, keine Netzadresse außerhalb des Containers.

## Baustand

    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o worker-mcp ./cmd/worker-mcp
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o driver-bin ./tools/qual

## Token erzeugen

Das Werkzeug braucht ein Kliententoken mit dem Scope `worker:execute`. Ein
Testtoken entsteht mit dem `token`-Unterbefehl des Workers; der Inline-Eintrag
hat die Form `klient|<sha256-hex>|worker:execute|<RFC3339-Ablauf>`. Zugangsdaten
gehören nicht in dieses Repository.

## Ressourcenmessung (ein Container)

    docker run --rm -v "$PWD":/m:ro --entrypoint sh golang:1-alpine -c '
      cp /m/worker-mcp /worker-mcp && cp /m/driver-bin /driver-bin &&
      chmod +x /worker-mcp /driver-bin &&
      WORKER_TOKENS="..." LOAD_TOKEN="..." sh /m/tools/qual/measure.sh'

Ablauf: Start, Warten auf `/ready`, 30 Sekunden RSS-Proben im Leerlauf, dann
60 Sekunden Last mit 8 parallelen MCP-Sitzungen (`IDLE_SECONDS`,
`LOAD_SECONDS`, `CONCURRENCY` überschreibbar). Ausgabe: IDLE_RSS, LOAD_RSS und
die Zeile `DRIVER_RESULT` mit Aufträgen, Fehlern, Durchsatz und Latenzperzentilen.
Beim Treiber ist ein Fehlerbestand ein Exit-Code ungleich 0 (3), damit Harnesses
failen können.

## Crash-Recovery-Prüfung (zwei Container, gemeinsamer Datenbankpfad)

1. Worker detached starten (`docker run -d`, Datenbank auf einem Bind-Mount),
   auf `/ready` warten, Lasttreiber laufen lassen.
2. `docker kill -s KILL` **während** Aufträge in der Luft sind.
3. Mit demselben Datenbankpfad neu starten und prüfen:
   - Logzeile `recovered interrupted attempts` mit `held >= 1` und `released=0`
     (Reservierung bleibt held: keine stille Freigabe, keine Doppelbuchung),
   - `worker-mcp verify <db>` meldet `integrity=ok` und die gebuchten Summen,
   - weitere Aufträge laufen danach normal.

## Referenzwerte vom 15.12.2026 (Phase 3, 8 parallele Sitzungen, 60 s)

| Messung | Wert |
| --- | --- |
| RSS Leerlauf | 14.940 kB, stabil |
| RSS unter Last | Ø 26.182 kB, Spitze 28.092 kB |
| Durchsatz | 72,7 Aufträge/s, 0 Fehler |
| Latenz | Ø 110,1 ms, p95 119,5 ms |

Die Latenz ist vom Mock-Provider geprägt; die Messung belegt Stabilität und
Speicherverhalten, nicht echte Inferenzlatenz.
