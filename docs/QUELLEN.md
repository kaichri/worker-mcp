# Quellen und Reichweite

Recherchestand 12.12.2026. Herstellerangaben sind keine Messungen des persönlichen Accounts. Vor Phase 0B Versionen, Bedingungen und Signaturen erneut prüfen.

## CK MCP

Acht Dateien des GitHub-Standardzweigs anhand ihrer Blob-IDs mit dem lokalen Referenzcommit `064adfee92666db41b57098a21dc2558e7791046` abgeglichen. Die geprüften Inhalte stimmen überein. Daraus folgt keine Aussage über den produktiven Commit.

- [README.md](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/README.md) — Docker, Proxy, Firewall und OAuth
- [Dockerfile](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/Dockerfile) — Laufzeit, Benutzer und Healthcheck
- [docker-compose.yml](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/docker-compose.yml) — Mounts, Ports und Ressourcen
- [.dockerignore](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/.dockerignore) — Ausschlüsse im Build-Kontext
- [AGENTS.md](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/AGENTS.md) — Repository-Hygiene, Scopes und Tests
- [docs/openclaw-integration.md](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/docs/openclaw-integration.md) — Abschnitt 7 zu Discovery, Sicherung und Rollback-Image
- [docs/model-management.md](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/docs/model-management.md) — isolierte Tests und Änderungskontrolle
- [docs/openrouter.md](https://github.com/kaichri/synology-mcp-server/blob/064adfee92666db41b57098a21dc2558e7791046/docs/openrouter.md) — Trennung von öffentlichem Katalog und Managementrechten

## Qoder

- [Installation](https://docs.qoder.com/cli/installation), [Headless](https://docs.qoder.com/cli/run-in-scripts), [CLI-Parameter](https://docs.qoder.com/cli/cli-reference) und [Einstellungen](https://docs.qoder.com/cli/settings-reference) beschreiben Linux, Skriptbetrieb, Modellwahl und Tool-Konfiguration. Der konkrete Container bleibt zu testen.
- [SDK-Authentifizierung](https://docs.qoder.com/cli/sdk/authentication) beschreibt PAT-Limits bei Automatisierung und empfiehlt für regelmäßige Jobs einen Service Account. [Bedingungen](https://qoder.com/product-service) einschließlich Abschnitt 3.2 prüfen. Keine Ableitung einer pauschalen Erlaubnis oder Lite-Abrechnung.
- [TypeScript-Referenz](https://docs.qoder.com/cli/sdk/references-typescript) unterscheidet tools und allowedTools. [Model Policy](https://docs.qoder.com/cli/sdk/model-policy) beschreibt Modellauswahl und Katalog. [Cost and usage](https://docs.qoder.com/cli/sdk/cost-usage) trennt Account-, Aufruf- und Sitzungswerte.

## OpenRouter

- [Katalog](https://openrouter.ai/docs/api/api-reference/models/get-models), [Schlüssel](https://openrouter.ai/docs/api/api-reference/api-keys/get-current-api-key) und [Guthaben](https://openrouter.ai/docs/api/api-reference/credits/get-remaining-credits) unterscheiden Modellangebot, Key-Limit und Kontosaldo.
- [Provider Selection](https://openrouter.ai/docs/guides/routing/provider-selection) und [Usage Accounting](https://openrouter.ai/docs/cookbook/administration/usage-accounting) für Subanbieter, Fallbacks und Kosten.

## Standards und wiederverwendbare Komponenten

- [Offizielles Go SDK](https://github.com/modelcontextprotocol/go-sdk) samt Versionsmatrix. [Transport](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) und [Autorisierung](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization) als versionierte Prüfbasis. [Aktuelle Transportfassung](https://modelcontextprotocol.io/specification/latest/basic/transports) vor Auswahl abgleichen. Keine pauschale Client-Kompatibilität voraussetzen.
- [SQLite Online Backup](https://sqlite.org/backup.html), [WAL](https://sqlite.org/wal.html), [modernc](https://pkg.go.dev/modernc.org/sqlite) und [mattn](https://github.com/mattn/go-sqlite3) für Persistenz und Treiberwahl.
- [Docker Build](https://docs.docker.com/build/building/best-practices/) und [Port Publishing](https://docs.docker.com/engine/network/port-publishing/) für Image-Pins und die Loopback-Einschränkung vor Engine 28.
- [LiteLLM](https://github.com/BerriAI/litellm) und [Portkey Gateway](https://github.com/Portkey-AI/gateway) als Alternativen. Bewertung auf Dokumentationsebene im [ADR](adr/0001-kern.md), keine Laufzeittests.

## Quellenabgleich zum Review am 12.12.2026

- [Qoder Model Policy](https://docs.qoder.com/cli/sdk/model-policy) zeigt im TypeScript-Beispiel q.getAvailableModels(). Die [SDK-Referenz](https://docs.qoder.com/cli/sdk/references-typescript) nennt persistSession mit Standardwert true und strictMcpConfig. Die [CLI-Referenz](https://docs.qoder.com/cli/cli-reference) dokumentiert --max-model-request-retries. Der Effekt in der ausgewählten Version ist offen.
- [Nutzungsbedingungen](https://qoder.com/product-service) Abschnitt 2.3 zur persönlichen Kontonutzung und [SDK-Authentifizierung](https://docs.qoder.com/cli/sdk/authentication) zu Limits und Service Accounts begründen die getrennte Prüfung von Test und Dauerbetrieb. Keine verbindliche Auskunft zum persönlichen Tarif.
- Beide oben verlinkten OpenRouter-Seiten für Schlüssel und Guthaben waren ohne .md erreichbar. Die Schlüsselantwort zeigt effective_budget.remaining_usd im Beispiel. Daraus folgt keine Garantie seiner Anwesenheit oder eines absoluten Kostenstopps.
- [SQLite-Transaktionen](https://www.sqlite.org/lang_transaction.html), [PRAGMA-Referenz](https://sqlite.org/pragma.html) und [Compose-Serviceoptionen](https://docs.docker.com/reference/compose-file/services/) für Buchungs- und Shutdown-Tests. Versions- und Laufzeitprüfung bleiben offen.
