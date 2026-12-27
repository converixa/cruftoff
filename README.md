<img src="assets/logo.svg" alt="cruftoff logo" width="112">

# cruftoff

[![build](https://github.com/converixa/lang-project-cleaner/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/converixa/lang-project-cleaner/actions/workflows/build.yml?query=branch%3Amain)

`cruftoff` finds software projects under a folder and cleans their build output
with each language's own tools, such as `mvn clean` or `cargo clean`. It runs on
Windows, macOS and Linux as a single program.

- `dry-run` shows what would be cleaned without changing anything.
- `clean` shows the same list and asks for confirmation first.
- The project you run it from is always skipped.
- Shared package caches and installed dependencies are never cleaned.

## Install

Download the archive for your system from the
[latest release](https://github.com/converixa/lang-project-cleaner/releases/latest),
unpack it, and put the program in a folder on your `PATH`. On macOS, choose
`darwin-arm64` for Apple silicon or `darwin-amd64` for Intel. `SHA256SUMS` lists
the checksums.

The macOS programs are not notarised by Apple. If macOS blocks a downloaded copy,
run `xattr -d com.apple.quarantine cruftoff` in its folder.

Or, with Go 1.23 or later:

```sh
go install github.com/converixa/lang-project-cleaner/cmd/cruftoff@latest
```

To build it from source, see [BUILD.md](BUILD.md).

## Use

```text
cruftoff <folder> <action> [include|exclude <languages>]
cruftoff --help
cruftoff --version
```

| Command | Effect |
| --- | --- |
| `cruftoff ~/projects dry-run` | Show what would be cleaned |
| `cruftoff ~/projects clean` | Clean everything found, after confirmation |
| `cruftoff ~/projects clean include java,go` | Clean only Java and Go projects |
| `cruftoff ~/projects clean exclude python` | Clean everything except Python projects |

On Windows, use a path such as `C:\Users\me\projects`.

Projects are listed by language. With more than 30 projects, only the number per
language is shown.

At the end, `cruftoff` prints two figures, in decimal units (1 GB is 1000 MB):

- **Total reclaimed:** the space freed inside the project folders.
- **Free disk space:** the free space before and after, on the disk holding the
  scanned folder. Other programs and the system use the disk too, so this can
  differ from the total, and it may take a moment to settle.

## Supported languages

| Name | Recognised by | Cleaned with |
| --- | --- | --- |
| `java` | `pom.xml` | `mvn clean` |
| `java` | `build.gradle`, `settings.gradle` (also `.kts`) | `gradle clean` |
| `go` | `go.mod` | `go clean ./...` |
| `rust` | `Cargo.toml` | `cargo clean` |
| `swift` | `Package.swift` | `swift package clean` |
| `csharp` | `.sln`, `.slnx`, `.csproj`, `.fsproj`, `.vbproj` | `dotnet clean`, for Debug and Release |
| `cpp` | `CMakeLists.txt` | `cmake --build <folder> --target clean`, for each generated build folder |
| `cpp` | `Makefile` with a `clean` target, beside C or C++ sources | `make clean` |
| `dart` | `pubspec.yaml` of a Flutter app | `flutter clean` |
| `dart` | other `pubspec.yaml` | Deleting generated folders |
| `python` | `pyproject.toml`, `setup.py`, `setup.cfg`, `requirements.txt`, `Pipfile` | Deleting generated folders |
| `javascript` | `package.json` (also TypeScript) | Deleting generated folders |

Common aliases work too, such as `kotlin`, `c++`, `c#`, `node` and `typescript`.

The tools must be on your `PATH`. `cruftoff` never installs them: it lists the
missing ones and skips the projects that need them. Maven and Gradle wrappers
(`mvnw`, `gradlew`) are not used.

### Languages without a clean command

Python, JavaScript, plain Dart and CMake projects without a generated build have
no standard clean command. For these, `cruftoff` deletes only known generated
folders:

- **Tool caches and output** such as `__pycache__`, `.pytest_cache`,
  `.mypy_cache`, `.ruff_cache`, `.next`, `.nuxt` and `.turbo`, unless Git tracks
  files in them.
- **Folders with ambiguous names**, such as `build`, `dist`, `out` and
  `coverage`, only when Git ignores them and tracks nothing inside. Otherwise
  they are kept, and the log says so.

`node_modules` and Python virtual environments are never deleted.

## What is skipped

- The project containing the folder you run `cruftoff` from, and any project
  nested inside it.
- `cruftoff`'s own source code, and the project containing its program file.
- Hidden folders, symbolic links, dependency folders such as `node_modules` and
  `vendor`, and the build output of projects already found.

Maven modules, Gradle subprojects, Cargo workspace members and projects listed in
a .NET solution are cleaned through their parent, so only the parent is listed.

## Before you clean

- Clean commands run the project's own build scripts. Only clean projects you
  trust.
- Maven and Gradle may download the plugins they need to clean a project, and keep
  them in their caches (`~/.m2` and `~/.gradle`). For Android projects this can be
  1 GB or more, which may exceed the space freed. Compare the free disk space
  figures at the end, or leave these projects out with `exclude java`.
- Cargo and Go run offline and download nothing.
- `go clean` removes only programs built inside the package folders, not those
  in a separate folder such as `bin`.
- `cargo clean` is limited to the project's own `target` folder.
- Xcode projects without a `Package.swift` are not supported.

## Logs and exit codes

Each cleanup writes a log to a `logs` folder beside the program, with the status
and reclaimed space of every project. If that folder is not writable, the log
goes to `cruftoff/logs` in your user cache folder. The path is always printed.

| Exit code | Meaning |
| --- | --- |
| 0 | Success, or nothing was cleaned |
| 1 | Some projects failed, the run was interrupted, or the log could not be written |
| 2 | Invalid arguments |

## Maintainer and contact

`cruftoff` is developed and maintained by Converixa.

- **Bugs and ideas:** open a [GitHub issue](https://github.com/converixa/lang-project-cleaner/issues).
- **Security problems and other enquiries:** email [info@converixa.com](mailto:info@converixa.com). 
  Please do not report security problems in public issues.

## Disclaimer

`cruftoff` deletes files. Check the `dry-run` output first, and keep backups or
commit your work before you clean.

The software is provided "as is", without warranties or conditions of any kind,
express or implied. You are responsible for deciding whether it is suitable for
your use, and you accept the risks of using it. To the extent the law allows,
Converixa and the contributors are not liable for any damages arising from its
use, including lost data. Sections 7 and 8 of the [licence](LICENSE) give the
full terms, and they apply if this summary differs.

## Licence

Copyright 2026 Converixa. Released under the [Apache License 2.0](LICENSE). See
also [NOTICE](NOTICE).
