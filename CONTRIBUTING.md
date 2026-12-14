# Contributing to Worker MCP

Contributions and reproducible bug reports are welcome. For substantial changes, open an issue first with a minimal synthetic reproduction and the expected behavior.

## Development

Read [AGENTS.md](AGENTS.md) and [SECURITY.md](SECURITY.md) before changing code.

Use the Go version specified in go.mod. Run:

```bash
gofmt -l .
go vet ./...
go test ./...
```
Use the mock provider and isolated temporary state for tests.

## Pull requests

- Keep changes focused; include positive and negative tests and document compatibility changes.
- Report the exact commands run, results and remaining limitations.
- Preserve authentication, data-class restrictions, deduplication, budgets and provider boundaries. Never execute worker output or introduce automatic retries, fallback or recursive delegation.
- Use placeholders and synthetic fixtures. Never submit real credentials, private addresses, personal information or production logs.
- Do not use production NAS services, live credentials or paid provider calls for ordinary contributions.
- Report vulnerabilities privately as described in SECURITY.md.
- Submit only material you are entitled to contribute under the repository license.
