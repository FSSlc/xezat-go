# xezat-go

*中文：[README.md](README.md)*

A Go port of [fd00/xezat](https://github.com/fd00/xezat) (Ruby, v0.6.0, commit `72e9b7b`).
Xezat is a helper tool for daily packaging tasks with [Cygport](https://cygwin.com/cygport/).

## Build and use

```bash
go build -o xezat ./cmd/xezat      # Go 1.26+
./xezat --help
./xezat init foo-1.0-1.cygport -r github -i git
./xezat bump foo-1.0-1.cygport -m "New upstream release."
./xezat validate foo-1.0-1.cygport

# For Cygwin: cross-compile a Windows binary and put it on PATH
GOOS=windows GOARCH=amd64 go build -o xezat.exe ./cmd/xezat
```

**Full usage guide** (installation, config file, typical packaging workflow, every subcommand and its options,
environment variables, completion, troubleshooting): [English](docs/USAGE.en.md) / [中文](docs/USAGE.zh-CN.md)

The subcommands match the original: `version` `init` `bump` `debug variable` `doctor` `generate pkgconfig|cmake`
`port` `dist` `validate` `announce` `prep`, plus `zsh-completions` (from thor-zsh_completion in the original).
Option names, short options and defaults are the same too (`-c/--config`, `bump --[no-]compiler-detection`, ...).

`share/xezat` (bash scripts, YAML, templates) is embedded with `go:embed`. Lookup order:
`$XEZAT_DATA_DIR` → `<executable>/../share/xezat` → the embedded copy (extracted to the user cache directory on first run).

## Tests

```bash
go vet ./...
go test ./...      # or: make test
```

All 127 rspec examples of the original are ported to go test (some merged into table-driven tests), plus:

- `testdata/golden/`: output produced by **the original Ruby code** (README, announce, cygport, CMakeLists, .pc,
  word_wrap, runtime dependencies), compared byte for byte; generator script `testdata/golden/generate.rb`
- extra tests for bashvar, Gem::Version, pkg-config, FileUtils, doctor, port/dist, init and the CLI options
- an end-to-end test that runs `bash bashvar.sh` against a fake `CYGPORT` script, parses the result and writes the YAML cache

`testdata/cygport/cygclass` is a copy of the cygclass directory from the original's `spec/cygport` submodule
(cygport, GPL; see COPYING there).

## Ruby → Go map

| Ruby | Go |
|---|---|
| `lib/xezat.rb` (constants, logger, errors) | `xezat.go`, `errors.go` |
| `variables.rb` `bashvar.rb` | `variables.go` + `internal/bashvar` |
| `config.rb` `packages.rb` | `config.go` `packages.go` |
| `cygversion.rb` `cygchangelog.rb` `cygclasses.rb` | same-named `.go` (Gem::Version in `internal/gemversion`) |
| `detectors.rb` `detector/*.rb` | `detector/` |
| `command/*.rb` `command/bump/*` `command/validate/*` | `command/` |
| `generator/*.rb` | `generator/` |
| `main.rb` (Thor) | `cmd/xezat` (cobra) |
| ERB templates `*.erb` | Go `text/template`: `share/xezat/template/*.tmpl` |

## Third-party libraries

| Purpose | Ruby gem | Go library |
|---|---|---|
| CLI / zsh completion | thor, thor-zsh_completion | github.com/spf13/cobra |
| Coloured logs | colorize | github.com/fatih/color |
| YAML | yaml (psych) | gopkg.in/yaml.v3 |
| Atomic file writes | facets `File.atomic_write` | github.com/natefinch/atomic |
| SPDX validation | spdx | github.com/github/go-spdx/v2 |
| Parsing `declare -p` | bashvar | mvdan.cc/sh/v3 (bash parser) |
| ctime (cache freshness) | `File.ctime` | github.com/djherbis/times |
| Shell word splitting (pkg-config Cflags) | shellwords | github.com/mattn/go-shellwords |
| Tests | rspec | github.com/stretchr/testify |

The Go ecosystem has no mature library that behaves like Ruby's `pkg-config` gem or `Gem::Version`, so those two
are ported from the original into `internal/pkgconfig` and `internal/gemversion` and checked against Ruby's results.

## Differences from the original

Original bugs fixed on purpose:

1. `generate pkgconfig`: when `Makefile.am` already contains `pkgconfig_DATA`, a `break` inside the original's
   `atomic_open` block also skips rewriting `configure.ac`; xezat-go still rewrites `configure.ac`.
2. A missing default config file `~/.xezat/config.yml` raises ENOENT in the original (`YAML.load_file`); xezat-go
   uses the defaults (a file named explicitly with `-c` must still exist).
3. `init -r <unknown repository>`: the original's error message references an undefined variable `template`
   (NameError); xezat-go returns a `NoSuchRepository` error.
4. An uninstalled package in `REQUIRES` crashes the original on `nil` during `sort`; xezat-go reports
   "Package X is not installed".

Implementation differences:

5. External commands run with argument arrays (no shell string building), so paths with spaces work.
6. bashvar uses a real bash parser, so `$'...'`, array elements with spaces and the like decode correctly.
7. The variable cache YAML uses string keys; caches written by Ruby with `:PN:` symbol keys are still read.
8. Network error class names in `validate` (`Net::OpenTimeout` etc.) are approximated from Go error types.
9. If `PV` is a scalar (cygport always makes it an array), Ruby's `PV[0]` takes the first character; Go takes the whole value.

## Using it on Cygwin (cygpath translation layer)

Go cannot build Cygwin (POSIX) programs, only native Windows ones, while cygport, bash, `/etc/setup/installed.db`
and every cygport variable use POSIX paths. `internal/cygpath` translates between the two:

- reads the Cygwin mount table once (output of `mount`) and maps POSIX ↔ Windows by the longest mount-point prefix,
  including `/cygdrive/x/...`; falls back to `cygpath -m /`, then `$XEZAT_CYGWIN_ROOT`
- all file access goes through `fsutil` (Exists/ReadFile/Glob/Find/AtomicWrite/Cp…) and is converted to Windows
  paths before reaching the OS; `Find`/`Glob` results keep the caller's POSIX style, so detectors and bump are unchanged
- arguments for Cygwin programs (bash scripts, cygport files, objdump targets) are converted to POSIX paths
- the PATH for `cygport dep` is passed in Windows form (`;`-separated) and Cygwin converts it at process start
- `*-config` scripts run through Cygwin's `sh`; the `:`-separated list from `pkg-config --variable=pc_path` is converted too
- active only on Windows (`XEZAT_NO_CYGPATH=1` turns it off); elsewhere it is the identity, so behaviour matches the original

Usage: put the `xezat.exe` from `GOOS=windows GOARCH=amd64 go build ./cmd/xezat` on PATH in a Cygwin terminal.
`command/cygwin_test.go` uses a fake mount table (`/cyg` → a temp dir) to exercise detectors, bump, validate,
generate, copying, installed.db and cygclasses on any OS.

## Known limitations

- The translation layer has not been run on a real Cygwin machine (development was on Linux); fake-mount tests cover its logic.
- Network error class names (`Net::OpenTimeout` etc.) are approximations.

## License

MIT, like the original. See [LICENSE.txt](LICENSE.txt). The cygclass files under `testdata/cygport` are GPL.
