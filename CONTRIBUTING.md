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
gofmt -l .
```

On Linux or macOS, also run the race detector:

```sh
go test -race -count=1 ./...
```

CI runs the same checks plus `gofmt`, `go mod tidy -diff`, and a line-ending check. The Windows job exercises the native configurator, embedded icon resource, and PowerShell install scripts. The Linux job runs the race detector and checks Go vulnerability advisories.

Repository text files use LF endings, enforced by `.gitattributes`. Run `git add --renormalize .` after changing that policy.

## Application icon

The configurator icon lives in `cmd/oslogs-config/icons/windows/app.ico` and is compiled into `cmd/oslogs-config/app_windows_amd64.syso`, which is committed so that plain `go build` produces a program with an icon.

After changing the icon, regenerate the resource file and rebuild:

```powershell
windres cmd/oslogs-config/icons/windows/app.rc -O coff -o cmd/oslogs-config/app_windows_amd64.syso
go build -o build/dev/配置中心.exe ./cmd/oslogs-config
```

`app.rc` expects `app.ico` next to it. When editing the artwork, start from `cmd/oslogs-config/web/mark.svg`.

## Release process

Maintainers publish Windows ZIP files by pushing an annotated `vX.Y.Z` tag. GitHub Actions tests and builds the release, then attaches the ZIP and a SHA-256 checksum file. The workflow is in `.github/workflows/release.yml`.

The workflow signs the executable when the `WINDOWS_SIGNING_CERTIFICATE` and `WINDOWS_SIGNING_PASSWORD` secrets are configured, and ships an unsigned package otherwise. See [docs/SIGNING.md](docs/SIGNING.md) for the certificate setup and for the alternatives that work without a certificate.

Before tagging:

- Add a section for the new version to `CHANGELOG.md`. The release workflow copies that section into the release notes, so the wording there is what users read on the release page.
- Bump `ConfiguratorVersion` in `cmd/oslogs-config/main.go` and `Version` in `internal/logsearch/mcp.go`. The configurator version is the release version; the MCP version changes only when the service itself changes, which keeps an existing installation from copying the service again.
- Make sure `go test -count=1 ./...`, `go vet ./...`, and `gofmt -l .` are clean.
