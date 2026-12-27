# Building cruftoff

You need [Go](https://go.dev/dl/) 1.23 or later, and Git to fetch the source.
There are no other dependencies.

```sh
git clone https://github.com/converixa/lang-project-cleaner.git
cd lang-project-cleaner
```

## macOS and Linux

```sh
go build -o cruftoff ./cmd/cruftoff
./cruftoff --version
```

To run it from anywhere, put it in a folder on your `PATH`:

```sh
mkdir -p ~/.local/bin
mv cruftoff ~/.local/bin/
```

## Windows

In PowerShell:

```powershell
go build -o cruftoff.exe ./cmd/cruftoff
.\cruftoff.exe --version
```

To run it from anywhere, move `cruftoff.exe` to a folder listed in your `PATH`
environment variable.

## All released platforms at once

This works on any system and writes one program per released platform to `dist`:

```sh
go run ./scripts/build
```

To set the version, add it at the end: `go run ./scripts/build 1.0.0`.

| System | Processors |
| --- | --- |
| Linux | `amd64`, `arm64`, `arm` (32-bit) |
| macOS | `arm64` (Apple silicon), `amd64` (Intel) |
| Windows | `amd64`, `arm64` |

## Other processors

`cruftoff` also builds for the other Windows and Linux processors that Go
supports, such as `386`, `riscv64`, `ppc64le` and `s390x`. Set `GOOS` and
`GOARCH`:

```sh
GOOS=linux GOARCH=riscv64 go build -o cruftoff ./cmd/cruftoff
```

In PowerShell:

```powershell
$env:GOOS = "linux"; $env:GOARCH = "riscv64"
go build -o cruftoff ./cmd/cruftoff
Remove-Item Env:GOOS, Env:GOARCH
```

## Tests

```sh
go test ./...
```

## Automated builds and releases

GitHub Actions runs [build.yml](.github/workflows/build.yml) on every push and
pull request to `main`. It runs the tests on Windows, macOS and Linux, then builds
all released platforms.

A push to `main` also publishes a release when its version is new. To release:

1. Raise `Version` in [internal/cli/cli.go](internal/cli/cli.go), for example to
   `0.2.0`.
2. Push the change to `main`.

The workflow creates the tag `v0.2.0` and a release with one archive per platform
and a `SHA256SUMS` file. If the tag already exists, no release is made. Versions
with a suffix, such as `0.2.0-beta.1`, are marked as pre-releases.

If GitHub has no free machine for a job, [retry.yml](.github/workflows/retry.yml)
re-runs that job automatically, up to 10 attempts in all. Real build and test
failures are not retried.
