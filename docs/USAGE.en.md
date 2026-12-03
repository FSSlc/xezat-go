# xezat-go usage guide

xezat-go is a Go port of [fd00/xezat](https://github.com/fd00/xezat) (Ruby, v0.6.0) with the same commands,
options and output formats as the original.

- [1. Requirements](#1-requirements)
- [2. Installation](#2-installation)
- [3. Configuration file](#3-configuration-file)
- [4. Typical packaging workflow](#4-typical-packaging-workflow)
- [5. Command reference](#5-command-reference)
- [6. Environment variables](#6-environment-variables)
- [7. Cache and data files](#7-cache-and-data-files)
- [8. Shell completion](#8-shell-completion)
- [9. Development and tests](#9-development-and-tests)
- [10. Troubleshooting](#10-troubleshooting)

## 1. Requirements

xezat is a helper for Cygport, so real packaging happens in **Cygwin** with these packages installed:

| Cygwin package | Used for |
|---|---|
| `cygport` | every command that reads cygport variables (cygport is run through `bash`) |
| `bash` | same as above |
| `binutils` | `bump` uses `objdump` on debug info to infer compilers |
| `gcc-core` | `validate` uses its version to locate library directories |
| `pkg-config` (optional) | `validate` takes the `.pc` search path from it |

The template features (`init`, `generate`, `announce`) and the test suite also run on Linux and macOS.

In Cygwin you run the cross-compiled Windows binary `xezat.exe`; section 2.2 explains the path translation.

## 2. Installation

Requires Go 1.26 or newer. All data files (scripts, templates, YAML) are embedded in the binary.

### 2.1 Linux / macOS

```bash
cd xezat-go
go build -o xezat ./cmd/xezat       # or `make build`
sudo install -m 755 xezat /usr/local/bin/
```

### 2.2 Cygwin

Go cannot produce Cygwin (POSIX) programs, only native Windows ones. The built-in path layer reads
the Cygwin mount table on Windows and maps paths such as `/usr/src/...` to `C:/cygwin64/usr/src/...`, so the
binary works straight from a Cygwin terminal:

```bash
# Cross-compile on any machine with Go (or install Go on Windows and run go build there)
cd xezat-go
GOOS=windows GOARCH=amd64 go build -o xezat.exe ./cmd/xezat   # or `make build-windows`

# Copy it into Cygwin, somewhere on PATH
cp xezat.exe /usr/local/bin/
xezat version
```

The layer tries Cygwin's `mount` command, then `cygpath -m /`, then the `XEZAT_CYGWIN_ROOT` environment
variable. Set `XEZAT_NO_CYGPATH=1` to turn it off. It does nothing on Linux or macOS.

## 3. Configuration file

The default location is `~/.xezat/config.yml`; use the global option `-c/--config PATH` for another file.
A missing default file means built-in defaults; a file named with `-c` that does not exist is an error.

```yaml
cygwin:
  cygclassdir: /usr/share/cygport/cygclass   # where cygclasses live (default)
xezat:
  portdir: /home/me/git/cygwin-ports         # target of `xezat port`
  distdir: /home/me/cygwin-release           # target of `xezat dist`
```

- Top-level keys replace the defaults as a whole: if you write `cygwin:`, include every key you need under it.
- Use absolute paths (`~` is not expanded).
- When `portdir` / `distdir` appear both in the config file and on the command line, **the config file wins**
  (as in the original).

## 4. Typical packaging workflow

Packaging release 1.0 of `foo` hosted on GitHub for the first time:

```bash
mkdir -p ~/ports/foo && cd ~/ports/foo

# 1) Create a cygport from the template: GitHub sources, meson cygclass
xezat init -r github -i meson --category "Libs" \
      --description "Foo is a library for doing foo things." foo-1.0-1.cygport

# 2) Edit foo-1.0-1.cygport: set GITHUB_USER, SUMMARY, LICENSE, LICENSE_URI, PKG_NAMES, ...

# 3) Fetch and unpack the sources; a README next to the cygport is copied to $C/README
xezat prep foo-1.0-1.cygport

# 4) Build, install and package
cygport foo-1.0-1.cygport compile install package

# 5) Write or update the README (runtime deps, build deps, file lists, change log)
xezat bump foo-1.0-1.cygport                    # first release: "Initial release by ..."
# for later versions: xezat bump -m "New upstream release." foo-1.1-1.cygport

# 6) Package again so the new README is included, then check
cygport foo-1.0-1.cygport package
xezat validate foo-1.0-1.cygport

# 7) Draft the announcement
xezat announce foo-1.0-1.cygport > announce.txt

# 8) Copy cygport, README and patch to your git repository; copy the built packages to the release tree
xezat port foo-1.0-1.cygport
xezat dist foo-1.0-1.cygport
```

## 5. Command reference

Global options: `-c, --config PATH` (default `~/.xezat/config.yml`), `-h, --help`.
On failure xezat prints `ERROR: ...` to standard error and exits with status 1. Every `CYGPORT` argument is
the path of a `.cygport` file.

### `xezat version`
Prints `Xezat 0.6.0`.

### `xezat init [options] CYGPORT`
Creates a new cygport from the template. The package name is the part of the file name before the first
`-digit` (`libfoo-1.0-1.cygport` → `libfoo`); it drives `PKG_NAMES` (`foo`, `libfoo0`, `libfoo-devel`) and
the per-package `_CONTENTS` and `_SUMMARY` lines.

| Option | Description |
|---|---|
| `-r, --repository NAME` | hosting template: `github`, `gnu`, `savannah`, `sourceforge`, `bitbucket`; fills `HOMEPAGE` and `SRC_URI` (or the VCS `*_URI`) |
| `-i, --inherit LIST` | comma-separated cygclasses such as `meson` or `git,cmake`; each must exist in cygclassdir, and at most one may be a VCS cygclass |
| `--category CATEGORY` | written to `CATEGORY` |
| `--description TEXT` | written to `DESCRIPTION` |
| `-o, --overwrite` | overwrite an existing file (otherwise an error) |

```bash
xezat init -r github -i git,cmake --category "Devel" libbar-0.1-1.cygport
```

### `xezat prep CYGPORT`
Runs `cygport CYGPORT fetch` and `cygport CYGPORT prep` (output is streamed), then copies a `README` found
next to the cygport to `$C/README`.

### `xezat bump [options] CYGPORT`
Rewrites `$C/README`. Run `cygport ... install package` first: it reads `$T/.<package>.lst` and `$D`. The README gets:
- runtime dependencies: the output of `cygport dep`, plus `REQUIRES`;
- build dependencies: compilers, detected build tools (24 detectors: autoconf, meson, ninja, libtool, python3, ...),
  `BUILD_REQUIRES` and `cygport`, each resolved to its installed full version;
- the file list of every subpackage;
- the change log: an entry for the current version is added to an existing README, or a first-release entry is written.

| Option | Description |
|---|---|
| `-m, --message TEXT` | change log entry for this version (default `Version bump.`) |
| `--no-compiler-detection` | do not infer compilers from source file extensions; use the debug info in `$D/usr/lib/debug` (objdump) and the built files instead |

### `xezat validate [options] CYGPORT`
Checks and logs (`ERROR` in red, `WARN` in yellow): a BOM in the cygport; a valid `CATEGORY`; `HOMEPAGE`
answering HTTP 200; `LICENSE` being a valid SPDX expression; `LICENSE_URI` existing (a local file or a
reachable URL); `BUILD_REQUIRES` being installed; version, prefix, cflags, libs and the linked libraries of
`$D/usr/lib/pkgconfig/*.pc`; the same for `$D/usr/bin/*-config` scripts; files left in the legacy AppStream
directory `/usr/share/appdata`.

| Option | Description |
|---|---|
| `-i, --ignore` | ignore SSL certificate errors on HTTPS checks (logged as a warning) |

### `xezat announce CYGPORT`
Prints the upload announcement (package-version list and description) to standard output.

### `xezat port [options] CYGPORT`
Copies the cygport, `$C/README` and a non-empty `${PF}.src.patch` to `<portdir>/<PN>/`.

| Option | Description |
|---|---|
| `-p, --portdir DIR` | target directory (`xezat.portdir` in the config file takes precedence) |
| `-n, --noop` | print what would be done without copying |

### `xezat dist [options] CYGPORT`
Copies `${distdir}/<PN>` (cygport's output directory) to `<distdir>/<ARCH>/release/<PN>`; skips with a
warning if the target already exists.

| Option | Description |
|---|---|
| `-d, --distdir DIR` | release root (`xezat.distdir` in the config file takes precedence) |
| `-n, --noop` | print only |

### `xezat generate pkgconfig [options] CYGPORT`
Generates `<PN>.pc.in` for a library whose upstream ships no `.pc`, and hooks it into the build system:
- cmake projects (inheriting `cmake`): configure/install commands are appended to `CMakeLists.txt`;
- autotools projects: `AC_CONFIG_FILES([<PN>.pc])` is inserted before `AC_OUTPUT` in `configure.ac`
  (or `configure.in`), and `pkgconfig_DATA` is appended to `Makefile.am`.

Files that are already hooked up are left alone.

| Option | Description |
|---|---|
| `-s, --srcdir RELPATH` | subdirectory relative to `$S` |
| `-o, --overwrite` | overwrite an existing `.pc.in` |

### `xezat generate cmake [options] CYGPORT`
Generates a skeleton `CMakeLists.txt` for a project without a build system (`lib/*.c` becomes a shared
library, `bin/*.c` a program). Same options as above (`-s`, `-o`).

### `xezat doctor`
Scans `/etc/setup/*.lst.gz` and lists files shipped by more than one installed package:
`usr/bin/foo is not unique: [:pkg1, :pkg2]`.

### `xezat debug variable CYGPORT`
Prints every variable of the evaluated cygport, for debugging cygport files.

### `xezat zsh-completions`
Prints the zsh completion script; see section 8.

## 6. Environment variables

| Variable | Effect |
|---|---|
| `CYGPORT` | path of the cygport script, default `/usr/bin/cygport` (point it at your own copy if needed) |
| `XEZAT_DATA_DIR` | use scripts, templates and YAML from this directory (same layout as `share/xezat`), e.g. for custom templates |
| `PKG_CONFIG_PATH`, `PKG_CONFIG_LIBDIR`, `PKG_CONFIG` | used by `validate` to find `.pc` files |
| `XEZAT_NO_CYGPATH` | (Windows) any value disables path translation |
| `XEZAT_CYGWIN_ROOT` | (Windows) Cygwin root such as `C:/cygwin64` when neither `mount` nor `cygpath` can be run |

## 7. Cache and data files

- **Variable cache:** reading cygport variables means running cygport, which is slow, so the result is cached
  next to the cygport as `<name>.<machine>.yml` (e.g. `foo-1.0-1.x86_64.yml`). It is refreshed whenever the
  cygport is newer; delete it to force a refresh. Caches left by the Ruby original are read as well.
- **Data files:** xezat looks at `XEZAT_DATA_DIR`, then `../share/xezat` next to the binary, and otherwise extracts its embedded copy into the
  user cache directory (`~/.cache/xezat/0.6.0` on Linux, `%LOCALAPPDATA%\xezat\0.6.0` on Windows).
- **Templates:** the original ERB templates are Go `text/template` files (`share/xezat/template/*.tmpl`). To customize
  them, copy `share/xezat`, edit it and point `XEZAT_DATA_DIR` at the copy.

## 8. Shell completion

```bash
# zsh
mkdir -p ~/.zsh/completions
xezat zsh-completions > ~/.zsh/completions/_xezat
# in ~/.zshrc: fpath=(~/.zsh/completions $fpath); autoload -U compinit && compinit

# bash / fish / powershell (provided by cobra)
xezat completion bash > /etc/bash_completion.d/xezat

```

## 9. Development and tests

```bash
go vet ./...
go test ./...          # includes the 127 ported rspec examples, golden comparisons and fake-mount Cygwin path tests
make build-windows     # builds xezat.exe
```

`testdata/golden/generate.rb` regenerates the golden files from the Ruby original (needs Ruby and the original sources).

## 10. Troubleshooting

**`CygportProcessError`:** make sure cygport is installed, or point `CYGPORT=/path/to/cygport` at it; run
`xezat debug variable` to see whether the cygport evaluates.

**`bump` says `No such file: .../.foo.lst`:** run `cygport ... install package` first.

**`bump` says `Package xxx is not installed in your system`:** a package from `BUILD_REQUIRES`/`REQUIRES` or a
detected tool is missing; install it with setup and retry.

**`validate` logs `Cannot reach ...`:** the host was unreachable or timed out; this is only a warning. Use `-i`
for SSL certificate problems.

**`port`/`dist` fail with `NoPortDirectoryError`/`NoDistDirectoryError`:** set the target directory in the
config file or on the command line.

**Wrong paths on Cygwin:** run it from a Cygwin terminal (it needs to run `mount`) or set
`XEZAT_CYGWIN_ROOT`.
