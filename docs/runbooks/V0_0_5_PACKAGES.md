# Worker MCP v0.0.5 · Deployment- und Rückbaupakete

Der Betreiber meldet den Gesamtreview durch GLM 5.3 Flash ohne kritischen Befund. Diese Unterlage erfasst die Abschlusskorrekturen zu H2/M4 und die Simulation. Sie ist keine Produktionsfreigabe. Basalts mehrdeutiger Abschlussgrund und der generische Provider-Capability-Vertrag bleiben in v0.0.6.

**Nachtrag 13.12.2026 nach dem Umschalten.** Die Umschaltung ist im Lauf
`v005-20261213-184006-c3` erfolgt; die Kandidaten sind produktiv (Worker `07063f3`,
Bild `sha256:5b4127650ffa…`, CK `55fccc7`, Bild `sha256:f03c96e5d00b…`). Die Tabelle
„Bezug zum installierten Stand“ beschreibt den Stand **vor** dem Wechsel und damit den
Rückbau-Zielzustand. Die Rückbau-Bilder sind gemessen: Worker
`sha256:682279990e9179375594012f271ec49a40a289ac60c6f77716718718aba8a902`
(`worker-mcp:0.0.4`) und CK
`sha256:e7c2b2f533163acffdaacd3c45f35772cded06c51c69b2c144a13c3099a32778`
(`mcp-server-mcp-server:12543c426842`), beide vor dem Wechsel `running` und `healthy` mit
null Neustarts. Die vier Pakete des finalen Laufs liegen mit ihren SHA-256-Werten in der
Ablage `D:\worker-ck-deployment\v0.0.5`; dort stehen auch Launcher, Fristnachweise und
Wiederherstellungsbelege. Umschaltung, Clientprofil und Rückweg in Kurzform:
[Deployment](../../DEPLOYMENT.md#produktivumstieg-auf-v005-13122026).

## Bezug zum installierten Stand

| Dienst | Dokumentierter Produktionsstand | Inhalt des Rückbaupakets |
| --- | --- | --- |
| Worker MCP | v0.0.4. Installierte Quellen aus `e26a2e4`, Core-Compose separat aus `646e819`. | Archiv genau dieser Quellen mit darübergelegter Core-Compose-Datei. |
| CK MCP | `12543c426842`, bereits mit internem Worker-Zugang. | Archiv des CK-Vorgängers einschließlich Worker-Netz und dedizierter Token-Mounts. |

Die Zuordnung ist aus der [Betriebsdokumentation](../../DEPLOYMENT.md#betrieb-nach-abschluss-von-v004) übernommen. Der erneute NAS-Root-Abgleich ist ausstehend. Die Archive enthalten keine Images, Secrets, produktiven Konfigurationsdateien oder Volumes. Die echten Image-IDs fehlen den Manifesten bewusst. Vor jeder Freigabe auf der NAS beide laufenden Image-IDs, Revisionen, Definitionen, Mounts, effektiven Limits und Datenbankschemata lesend mit dem dokumentierten Stand abgleichen. Bei einer Abweichung die Pakete auf die nachgewiesene Basis neu ausrichten.

Mit `python scripts/v005_release_packages.py --worker <Worker-Checkout> --ck <CK-Checkout> --output <neues-leeres-Verzeichnis>` lassen sich die vier Pakete aus den getrackten Dateien der beiden freigegebenen Commits erneut erzeugen. Das Skript rendert alle drei Compose-Stände in temporären Verzeichnissen und startet keine Container. Pro Paket liegt eine SHA-256-Prüfsumme für das enthaltene Quellarchiv im Manifest. Der Paketwechsel ändert keine produktive Konfiguration.

Die vollständige Regression bestand mit 665 Go-Tests und Subtests in 19 Paketen sowie 534 CK-Tests. Fünf Go- und drei CK-Prüfungen waren auf diesem Host plattformbedingt übersprungen. `go vet` und der CK-Schemaabgleich bestanden. Die Laborsimulation benutzt lokale Modellstubs und keine Produktionszugänge.

## Budget, Replays und Abnahme

Lokale Worker-Standardwerte sind 8.192 Ausgabetokens, maximal 16.384 und 210.000 ms. CK liest bei ausgelassenen Parametern die gültigen Worker-Defaults. Es berücksichtigt die kleineren effektiven Grenzen und lässt explizite Werte unverändert, sofern sie zulässig sind. Ohne einen gültigen Schema-Default bleiben 2.000 Tokens und 60.000 ms als Rückfallwerte innerhalb der bekannten Grenzen. Mock-, Cloud- und Credit-Routen behalten ihre eigenen Defaults und Limits.

Der Ledger-Fingerprint umfasst die tatsächlich normalisierten Werte. Die gleiche explizite ID mit geändertem effektiven Budget ergibt `DUPLICATE_REQUEST_MISMATCH`; die alte explizite Kombination kann weiter replayt werden. Der CK-Gateway verwendet bei fehlender Client-ID für ausgelassene Budgets die bisherige Ersatz-ID-Formel, solange die bisherigen begrenzten Rückfallwerte gleich bleiben. Die neue Default-Auflösung erzeugt so keinen automatischen zweiten Auftrag. Eine veränderte Obergrenze unterhalb der damaligen Rückfallwerte kann die anonym abgeleitete ID verändern. Für überprüfbare Replays daher die ursprüngliche Client-ID und die ursprünglichen expliziten Werte verwenden. Eine neue ID steht für einen neuen autorisierten Auftrag. `fresh` bleibt ein bewusster Neuauftrag.

Im Loopback-Labor wurde die dokumentierte Kombination aus CK-Quellstand `12543c426842` und tatsächlich gebautem Worker-Quellstand `e26a2e4` gegen die Kandidaten ausgetauscht und zurückgesetzt. Derselbe synthetische Ledger blieb erhalten. Der Vorgänger buchte einen Auftrag mit 2.000 Tokens. Der implizite Replay nach der Umstellung auf 8.192 wurde vor Inferenz abgewiesen. Die ursprüngliche explizite Kombination war ein Duplikat. Ein neuer Auftrag erhielt 8.192. Der Rückbau öffnete denselben Ledger und replayte den ursprünglichen Auftrag weiterhin. Insgesamt gab es zwei Modellstub-Aufrufe und `integrity_check=ok`.

| Frist | Echtzeitnachweis im isolierten Labor | Grenze des Nachweises |
| --- | --- | --- |
| Worker 210 s | Der verzögerte lokale Modellstub wurde genau einmal mit dem verhandelten Budget 8.192 angesprochen. Der echte CK-Gateway gab `PROVIDER_TIMEOUT` an den TLS-/MCP-Referenzclient zurück. Der Ledger dokumentiert exakt 210.000 ms, einen gebuchten Nullkostenversuch und `integrity_check=ok`. | Die Laufzeit-Assertion am Client (208 bis unter 235 s) bestand. Der anschließende Export des Rohwerts brach ab, weil `duration_ms` in der Fehlerantwort optional ist. Die präzise Zeit stammt aus dem Ledger. |
| Gateway 240 s | Ein separater nicht antwortender Worker-MCP-Stub erhielt genau einen Auftrag. CK beendete ihn nach 240,022 s mit `TIMEOUT` und `worker_dispatch=possibly_sent`. | Der Test lief ohne DSM-Reverse-Proxy. |
| Referenzclient 270 s | Der HTTPX-Referenzclient erreichte separat nach 270,196 s seinen Read-Timeout. Er wartete im vollständigen TLS-/MCP-Test mit 270 s Konfiguration auf den Worker-Abschluss. | Codex bietet `tool_timeout_sec` für selbst konfigurierte MCP-Server. Die 270 s bleiben für den tatsächlich genutzten Codex-/ChatGPT-Connector zu messen. |

[Codex-Konfiguration](https://developers.openai.com/codex/config-reference)

## Reihenfolge bei später freigegebener Umschaltung

1. Frische Bestandsaufnahme und geprüfte Backup-/Restore-Probe für Worker-Ledger und CK-OAuth-Datenbank. Laufende Aufträge sauber auslaufen lassen und einen konsistenten Zeitpunkt für beide Stände festhalten. Beiden geprüften Vorgängerimages jeweils den vorgesehenen Rückbau-Tag zuordnen und ihre IDs im Freigabeprotokoll erfassen. Weder produktive Konfigurationsdateien noch Zugangsdaten durch Beispiele ersetzen.
2. Beide Kandidaten zunächst isoliert mit dem tatsächlich eingesetzten DSM-Compose-Stand und getrennten Daten prüfen. Worker zuerst aktualisieren und die 8K-/16K-Discovery, Authentisierung, Budgetprüfung und Ledger-Replays kontrollieren. Danach CK aktualisieren. Während eines gemischten Stands das verhandelte Budget ausdrücklich prüfen. Authentisierte und nicht authentisierte Listener, OAuth-Replay-Schutz, Proxy-Fristen, Größenlimits und fremde CK-Werkzeuge mit den bisherigen Werten vergleichen.
3. Für Rückbau zuerst CK, danach Worker zurücksetzen. Solange das Schema kompatibel ist, jeweils das **verifizierte vorhandene Vorgängerimage** über die enthaltene Override-Datei auswählen und mit `--no-build --pull never` starten. Den bisherigen Projektnamen, das interne Netz, die Mounts und die geschützten Dateien erhalten. Eine archivierte Rekonstruktion aus Quellen ersetzt das geprüfte Image nicht. Bei einer Dateninkompatibilität das geprüfte Backup in ein separates Volume zurücksichern und nach dem Umschaltpunkt verbuchte Aufträge vorher abgleichen.
4. Vor Freigabe die tatsächlichen Image-IDs, Live-Konfigurationen und die 210-/240-/270-Fristkette auf dem vorgesehenen Clientpfad nachweisen. Der Betreiber entscheidet gesondert, für welche Aufgaben das dokumentierte Basalt-Risiko tragbar ist. Kein Paket löst selbst einen Rollout oder Rückbau aus.
