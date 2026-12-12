# Restore-Runbook für das Ledger

**Geltungsbereich:** `worker.sqlite3` im benannten Volume `worker-mcp-data`. Der Ablauf gilt für die Wiederherstellung nach Datenverlust, nach fehlerhafter Migration und vor einem Schemawechsel. Er ist lokal mit Mock-Provider verifiziert; die Probe auf der NAS bleibt offen.

**Grundsätze**

- Keine einzelne Live-Datei bei aktivem WAL kopieren. Gesichert wird entweder mit `worker-mcp backup` (konsistente Einzeldatei) oder nach sauberem Stopp das komplette Datenverzeichnis.
- Restore immer in ein **neues** Volume. Das alte Volume bleibt unverändert, bis der Betreiber die Wiederherstellung bestätigt.
- Eigentümer `10001:10001`, Verzeichnis `0700`, Datenbank `0600`. Falsche Rechte führen beim Start zu `attempt to write a readonly database (1544)`; der Dienst bricht dann ab.
- Vor dem Start prüfen: `integrity_check`, Schema-Version, Zeilenzahlen, gebundene Beträge, aktive Routensperren.
- Ungeklärte Reservierungen (`held`) und die Monatsbindung bleiben erhalten. Geht ein Buchungszeitraum verloren, bleibt die Ausführung bis zum externen Kostenabgleich gesperrt.

## 1. Sollwerte des Sicherungsstands

Der Sicherungsstand muss mit `verify` dokumentiert sein. Ohne Sollwerte ist kein Abgleich möglich.

```bash
# Im laufenden Betrieb, ohne Aufträge anzunehmen:
docker compose stop worker-mcp

# Konsistente Sicherung aus dem alten Volume (VACUUM INTO, Ziel darf nicht existieren):
mkdir -p backup && chown 10001:10001 backup
docker run --rm -v worker-mcp-data:/data -v "$PWD/backup:/backup" \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<tag> \
  backup /backup/worker-$(date +%F-%H%M).sqlite3

# Sollwerte aus der Sicherung:
docker run --rm -v "$PWD/backup:/backup" \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<tag> \
  verify /backup/worker-<datum>.sqlite3
```

**Schreibrechte.** `backup` und `verify` öffnen das Ledger mit `journal_mode(WAL)` und brauchen deshalb ein beschreibbares Verzeichnis. Ein schreibgeschützter Mount scheitert reproduzierbar: `unable to open database file (14)` beim Quellvolume, `attempt to write a readonly database (8)` bei der Sicherung. Der Dienst muss für beide Befehle gestoppt sein; das Quellvolume wird nur von der Verwaltungsfunktion geöffnet, nicht vom Server.

`verify` gibt `schema_version`, `journal_mode`, `integrity`, `requests`, `attempts_<zustand>`, `reservations_<zustand>`, `bound_<fenster>_nano` und `block=` aus und endet mit Fehler, wenn `integrity` nicht `ok` ist.

Wird statt `worker-mcp backup` ein komplettes Datenverzeichnis gesichert, muss der Container vorher gestoppt sein; `-wal` und `-shm` gehören dann zur Sicherung. Ein Restore aus einer solchen Sicherung übernimmt alle drei Dateien gemeinsam.

## 2. Neues Volume anlegen und Sicherung einspielen

```bash
docker volume create worker-mcp-data-restore

docker run --rm --user 0:0 \
  -v worker-mcp-data-restore:/data \
  -v "$PWD/backup:/backup:ro" \
  --entrypoint /bin/sh worker-mcp:<tag> -c '
    set -eu
    cp /backup/worker-<datum>.sqlite3 /data/worker.sqlite3
    chown 10001:10001 /data /data/worker.sqlite3
    chmod 0700 /data
    chmod 0600 /data/worker.sqlite3
    ls -ln /data'
```

Erwartet wird genau eine Datei `worker.sqlite3` mit Eigentümer `10001` und Rechten `0600`. Keine `-wal`- oder `-shm`-Datei aus dem alten Volume übernehmen; die Sicherung aus `worker-mcp backup` ist bereits konsolidiert.

## 3. Prüfung vor dem Start

```bash
docker run --rm -v worker-mcp-data-restore:/data \
  --entrypoint /usr/local/bin/worker-mcp worker-mcp:<tag> \
  verify /data/worker.sqlite3
```

Abzugleichen mit den Sollwerten aus Schritt 1:

| Wert | Erwartung |
| --- | --- |
| `schema_version` | identisch zum Sicherungsstand, sonst Image passend wählen |
| `integrity` | `ok` |
| `requests` | identisch |
| `attempts_*` | identisch, insbesondere `attempts_held` |
| `reservations_*` | identisch, insbesondere `reservations_held` und `reservations_open` |
| `bound_<fenster>_nano` | identisch; die Monatsbindung darf nicht sinken |
| `block=` | identisch; aktive Routensperren bleiben aktiv |

Abweichung ist ein Abbruchgrund. In diesem Fall das neue Volume verwerfen und die Ursache klären.

## 4. Isolierter Start ohne Providerzugriff

Nicht die Produktions-Compose-Datei ändern. Der Restore-Stand startet isoliert mit eigenem Container, eigenem Port und dem Mock-Provider:

```bash
docker run -d --name worker-mcp-restore \
  --env-file config.env \
  -e WORKER_PROVIDER=mock \
  -e WORKER_DB_PATH=/data/worker.sqlite3 \
  -p 127.0.0.1:18083:8080 \
  -v worker-mcp-data-restore:/data \
  -v "$PWD/secrets:/run/secrets:ro" \
  --read-only --tmpfs /tmp:rw,noexec,nosuid,nodev,size=16m \
  --cap-drop ALL --security-opt no-new-privileges:true \
  --pids-limit 64 --memory 512m --cpus 1.0 \
  worker-mcp:<tag> serve
```

Health prüfen:

```bash
docker inspect --format '{{.State.Health.Status}}' worker-mcp-restore
docker exec worker-mcp-restore /usr/local/bin/worker-mcp healthcheck
```

Erwartet wird `healthy` und ein Exit-Code 0. Der Healthcheck prüft Prozess, Schema und DB-Lesezugriff; er ruft keine Inferenz auf.

## 5. Duplikatschutz und Buchungen nach dem Restore

```bash
python scripts/mcp_smoke.py --url http://127.0.0.1:18083/mcp --token "$TOKEN" \
  --request-id <bereits gebuchte request_id> --task "<identische Aufgabe>" --cloud
```

Erwartet wird `duplicate=true` bei unverändertem `attempts`-Stand; der Provider wird nicht erneut aufgerufen. Bei einem Versuch im Zustand `held` lautet die Antwort `UNRESOLVED_BILLING` mit `duplicate=true` — auch dann bleibt der Provider unberührt. Ein neuer Auftrag mit frischer `request_id` muss normal laufen. Danach `verify` wiederholen: `requests` steigt um genau eins, `bound_<fenster>_nano` steigt um die neue Reservierung, `attempts_held` und `reservations_held` bleiben unverändert.

`--cloud` ist nur für Cloud-Routen nötig; beim Mock-Provider kann der Schalter entfallen.

## 6. Freigabe und Rollback

Freigabe erst, wenn Schritt 3 und 5 vollständig bestanden sind und der Betreiber den Abgleich gegen das Anbieterkonto bestätigt hat. Danach:

```bash
docker rm -f worker-mcp-restore
# Produktions-Compose auf das neue Volume umstellen, erst nach Betreiberfreigabe.
```

**Rollback.** Restore-Container stoppen und entfernen. Das alte Volume `worker-mcp-data` ist unverändert und wird mit der bisherigen Compose-Definition wieder gestartet. Keine `docker compose down -v`, kein Löschen des alten Volumes, kein Überschreiben der Produktionskonfiguration. Das Restore-Volume bleibt bis zur Bestätigung erhalten und wird erst danach entfernt.

## 7. Lokal verifizierter Ablauf

Der Ablauf wurde am 12.12.2026 lokal auf Linux-AMD64 mit dem Mock-Provider durchgeführt: Auftrag anlegen, `worker-mcp backup`, `verify`, Restore in ein neues Volume mit `chown 10001:10001`, `verify` mit identischen Sollwerten, isolierter Start auf Port 18083, Healthcheck, Duplikat-Replay ohne zweiten Provideraufruf, neuer Auftrag, Rollback.

Gemessene Werte des Drills:

| Schritt | Ergebnis |
| --- | --- |
| Sicherung | `backup=/backup/worker-2026-12-12.sqlite3 bytes=45056 source=/data/worker.sqlite3` |
| Sollwerte der Sicherung | `schema_version=1`, `journal_mode=wal`, `integrity=ok`, `requests=1`, `attempts_held=1`, `reservations_held=2`, `bound_2026-12_nano=10000000`, `bound_request_nano=10000000` |
| Neues Volume | genau eine Datei `worker.sqlite3`, Eigentümer `10001`, Rechte `0600`, Verzeichnis `0700` |
| `verify` vor dem Start | identisch zu den Sollwerten, `block=` leer |
| Isolierter Start | `healthy`, Healthcheck-Exit 0, keine Wiederherstellungsmeldung |
| Duplikat-Replay `crash-1` | `duplicate=true`, `UNRESOLVED_BILLING`, kein Provideraufruf |
| Neuer Auftrag `crash-2` | `status=ok`, genau ein Provideraufruf |
| `verify` danach | `requests=2`, `attempts_booked=1`, `attempts_held=1`, `reservations_held=2`, `bound_2026-12_nano=10200000` |
| Rollback | Restore-Container entfernt, altes Volume unverändert (`requests=1`, `attempts_held=1`, `bound_2026-12_nano=10000000`) |

Der Drill hat zwei Fehler in der ersten Fassung dieses Runbooks aufgedeckt: `backup` und `verify` sind mit schreibgeschütztem Mount nicht ausführbar. Die Befehle in Schritt 1 wurden entsprechend korrigiert. Die vollständigen Werte stehen im [Remediation-Bericht](../reviews/V0_0_1_REMEDIATION_REPORT.md).
