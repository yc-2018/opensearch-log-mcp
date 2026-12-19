# Contributing

Bug reports, documentation improvements, and pull requests are welcome.

## Before opening a pull request

- Describe the user-facing behavior and the reason for the change.
- Include tests for behavior changes. Unit tests should use temporary directories and mock HTTP servers.
- Do not commit `config.local.json`, credentials, real logs, or local Agent configuration files.
- Preserve unrelated MCP entries when changing Agent configuration formats.

## Run checks locally

Use Go 1.22 or newer.

On Windows PowerShell:

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$OutputEncoding = [System.Text.Encoding]::UTF8
go mod verify
go test -count=1 ./...
go vet ./...
```

On Linux or macOS, also run the race detector:

```sh
go test -race -count=1 ./...
```

The Windows CI job exercises the native configurator, embedded icon resource, and PowerShell install scripts. The Linux job runs the race detector and checks Go vulnerability advisories.

## Release process

Maintainers publish Windows ZIP files by pushing an annotated `vX.Y.Z` tag. GitHub Actions tests and builds the release, then attaches the ZIP and a SHA-256 checksum file. The workflow is in `.github/workflows/release.yml`.
