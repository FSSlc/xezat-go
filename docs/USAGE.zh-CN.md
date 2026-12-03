# xezat-go 使用说明

xezat-go 是 [fd00/xezat](https://github.com/fd00/xezat)（Ruby，v0.6.0）的 Go 移植版，命令、选项和输出格式与原版相同。

- [1. 运行环境](#1-运行环境)
- [2. 安装](#2-安装)
- [3. 配置文件](#3-配置文件)
- [4. 典型打包流程](#4-典型打包流程)
- [5. 子命令参考](#5-子命令参考)
- [6. 环境变量](#6-环境变量)
- [7. 缓存与数据文件](#7-缓存与数据文件)
- [8. Shell 补全](#8-shell-补全)
- [9. 开发与测试](#9-开发与测试)
- [10. 常见问题](#10-常见问题)

## 1. 运行环境

xezat 是 Cygport 的辅助工具，实际打包需要在 **Cygwin** 中进行，并安装：

| Cygwin 包 | 用途 |
|---|---|
| `cygport` | 所有读取 cygport 变量的命令（通过 `bash` 执行 cygport） |
| `bash` | 同上 |
| `binutils` | `bump` 用 `objdump` 读取调试信息判断编译器 |
| `gcc-core` | `validate` 用它的版本号定位库目录 |
| `pkg-config`（可选） | `validate` 查找 `.pc` 搜索路径 |

`init`、`generate`、`announce` 的模板功能以及测试套件在 Linux/macOS 上也能运行。

Cygwin 中使用的是交叉编译出的 Windows 程序 `xezat.exe`，路径转换见 2.2 节。

## 2. 安装

需要 Go 1.26 或更新版本。所有数据文件（脚本、模板、YAML）已内嵌进可执行文件。

### 2.1 Linux / macOS

```bash
cd xezat-go
go build -o xezat ./cmd/xezat       # 或 make build
sudo install -m 755 xezat /usr/local/bin/
```

### 2.2 Cygwin

Go 不能生成 Cygwin（POSIX）程序，只能生成 Windows 原生程序。xezat 内置的路径转换层会在 Windows 上
自动读取 Cygwin 挂载表，把 `/usr/src/...` 等路径转换成 `C:/cygwin64/usr/src/...`，所以可以直接在 Cygwin 终端里使用：

```bash
# 在任意装有 Go 的机器上交叉编译（也可在 Windows 上装 Go 后直接 go build）
cd xezat-go
GOOS=windows GOARCH=amd64 go build -o xezat.exe ./cmd/xezat   # 或 make build-windows

# 复制到 Cygwin 中，放进 PATH
cp xezat.exe /usr/local/bin/
xezat version
```

转换层依次尝试：Cygwin 的 `mount` 命令 → `cygpath -m /` → 环境变量 `XEZAT_CYGWIN_ROOT`。
设置 `XEZAT_NO_CYGPATH=1` 可关闭转换。在 Linux/macOS 上转换层不起作用。

## 3. 配置文件

默认位置 `~/.xezat/config.yml`，可用全局选项 `-c/--config 路径` 指定其他文件。
默认文件不存在时使用内置默认值；用 `-c` 显式指定的文件不存在则报错。

```yaml
cygwin:
  cygclassdir: /usr/share/cygport/cygclass   # cygclass 所在目录（默认值）
xezat:
  portdir: /home/me/git/cygwin-ports         # xezat port 的目标目录
  distdir: /home/me/cygwin-release           # xezat dist 的目标目录
```

- 顶层键整体覆盖默认值：写了 `cygwin:` 就要把其中需要的键写全。
- 路径请写绝对路径（不展开 `~`）。
- `portdir` / `distdir` 同时出现在配置文件和命令行时，**以配置文件为准**（与原版一致）。

## 4. 典型打包流程

以给 GitHub 上的 `foo` 1.0 打第一个 Cygwin 包为例：

```bash
mkdir -p ~/ports/foo && cd ~/ports/foo

# 1) 生成 cygport 模板：GitHub 源码、继承 meson cygclass
xezat init -r github -i meson --category "Libs" \
      --description "Foo is a library for doing foo things." foo-1.0-1.cygport

# 2) 编辑 foo-1.0-1.cygport：设置 GITHUB_USER、SUMMARY、LICENSE、LICENSE_URI、PKG_NAMES 等

# 3) 下载并解压源码，若 cygport 旁有 README 会复制到 $C/README
xezat prep foo-1.0-1.cygport

# 4) 构建、安装、打包
cygport foo-1.0-1.cygport compile install package

# 5) 生成/更新 README（依赖包、构建依赖、文件列表、更新记录）
xezat bump foo-1.0-1.cygport                    # 首次发布写 "Initial release by ..."
# 以后升级版本：xezat bump -m "New upstream release." foo-1.1-1.cygport

# 6) 让新 README 进入包里，再检查
cygport foo-1.0-1.cygport package
xezat validate foo-1.0-1.cygport

# 7) 生成发布公告
xezat announce foo-1.0-1.cygport > announce.txt

# 8) 把 cygport、README、补丁复制到 git 仓库；把产物复制到发布目录
xezat port foo-1.0-1.cygport
xezat dist foo-1.0-1.cygport
```

## 5. 子命令参考

全局选项：`-c, --config 路径`（默认 `~/.xezat/config.yml`），`-h, --help`。
出错时向标准错误输出 `ERROR: ...` 并以退出码 1 结束。所有 `CYGPORT` 参数都是 `.cygport` 文件路径。

### `xezat version`
输出 `Xezat 0.6.0`。

### `xezat init [选项] CYGPORT`
根据模板生成新的 cygport 文件。包名取自文件名中第一个 `-数字` 之前的部分（`libfoo-1.0-1.cygport` → `libfoo`），
并据此生成 `PKG_NAMES`（`foo`、`libfoo0`、`libfoo-devel`）及各包的 `_CONTENTS`、`_SUMMARY`。

| 选项 | 说明 |
|---|---|
| `-r, --repository 名称` | 代码托管模板：`github`、`gnu`、`savannah`、`sourceforge`、`bitbucket`，填入 `HOMEPAGE` 和 `SRC_URI`（或 VCS 的 `*_URI`） |
| `-i, --inherit 列表` | 逗号分隔的 cygclass，如 `meson` 或 `git,cmake`；必须存在于 cygclassdir，VCS 类 cygclass 最多一个 |
| `--category 分类` | 写入 `CATEGORY` |
| `--description 文本` | 写入 `DESCRIPTION` |
| `-o, --overwrite` | 文件已存在时覆盖（否则报错） |

```bash
xezat init -r github -i git,cmake --category "Devel" libbar-0.1-1.cygport
```

### `xezat prep CYGPORT`
依次执行 `cygport CYGPORT fetch` 和 `cygport CYGPORT prep`（输出实时显示），
然后若 cygport 同目录下有 `README`，复制到 `$C/README`。

### `xezat bump [选项] CYGPORT`
重写 `$C/README`。需要先完成 `cygport ... install package`（读取 `$T/.<包名>.lst` 和 `$D`）。内容包括：
- 运行时依赖：`cygport dep` 的结果，加上 `REQUIRES`；
- 构建依赖：编译器、自动探测到的构建工具（autoconf、meson、ninja、libtool、python3 等 24 种）、`BUILD_REQUIRES`、`cygport`，并换成已安装的完整版本号；
- 每个子包的文件列表；
- 更新记录：已有 README 时追加当前版本的记录，没有时写首次发布记录。

| 选项 | 说明 |
|---|---|
| `-m, --message 文本` | 本版本的更新记录（默认 `Version bump.`） |
| `--no-compiler-detection` | 不按源码扩展名判断编译器，改为从 `$D/usr/lib/debug` 的调试信息（objdump）和打包产物推断 |

### `xezat validate [选项] CYGPORT`
检查并输出日志（`ERROR` 为红色，`WARN` 为黄色）：cygport 是否含 BOM；`CATEGORY` 是否合法；`HOMEPAGE` 能否访问（HTTP 200）；
`LICENSE` 是否为合法的 SPDX 表达式；`LICENSE_URI` 是否存在（本地文件或可访问的 URL）；`BUILD_REQUIRES` 是否已安装；
`$D/usr/lib/pkgconfig/*.pc` 的版本、prefix、cflags、libs 及所链接的库是否存在；`$D/usr/bin/*-config` 脚本的同类检查；
是否误用旧的 AppStream 目录 `/usr/share/appdata`。

| 选项 | 说明 |
|---|---|
| `-i, --ignore` | 访问 HTTPS 时忽略 SSL 证书错误（只记警告） |

### `xezat announce CYGPORT`
在标准输出打印上传公告：包名-版本列表和描述。

### `xezat port [选项] CYGPORT`
把 cygport 文件、`$C/README` 以及非空的 `${PF}.src.patch` 复制到 `<portdir>/<PN>/`。

| 选项 | 说明 |
|---|---|
| `-p, --portdir 目录` | 目标目录（配置文件中的 `xezat.portdir` 优先） |
| `-n, --noop` | 只打印将执行的操作，不实际复制 |

### `xezat dist [选项] CYGPORT`
把 `${distdir}/<PN>`（cygport 的产物目录）复制到 `<distdir>/<ARCH>/release/<PN>`；目标已存在则跳过并警告。

| 选项 | 说明 |
|---|---|
| `-d, --distdir 目录` | 发布根目录（配置文件中的 `xezat.distdir` 优先） |
| `-n, --noop` | 只打印，不复制 |

### `xezat generate pkgconfig [选项] CYGPORT`
为上游没有 `.pc` 的库生成 `<PN>.pc.in`，并接入构建系统：
- cmake 项目（继承了 `cmake`）：在 `CMakeLists.txt` 末尾追加 configure/install 命令；
- autotools 项目：在 `configure.ac`（或 `configure.in`）的 `AC_OUTPUT` 前加 `AC_CONFIG_FILES([<PN>.pc])`，并在 `Makefile.am` 追加 `pkgconfig_DATA`。

已经接入的文件不会重复修改。

| 选项 | 说明 |
|---|---|
| `-s, --srcdir 相对路径` | 相对 `$S` 的子目录 |
| `-o, --overwrite` | 覆盖已存在的 `.pc.in` |

### `xezat generate cmake [选项] CYGPORT`
为没有构建系统的项目生成 `CMakeLists.txt` 骨架（`lib/*.c` 编为共享库，`bin/*.c` 编为程序）。选项同上（`-s`、`-o`）。

### `xezat doctor`
检查 `/etc/setup/*.lst.gz`，列出被多个已安装包同时包含的文件：
`usr/bin/foo is not unique: [:pkg1, :pkg2]`。

### `xezat debug variable CYGPORT`
打印 cygport 求值后的全部变量，用于排查 cygport 文件。

### `xezat zsh-completions`
输出 zsh 补全脚本，见第 8 节。

## 6. 环境变量

| 变量 | 作用 |
|---|---|
| `CYGPORT` | cygport 脚本路径，默认 `/usr/bin/cygport`（可指向自己的 cygport 副本） |
| `XEZAT_DATA_DIR` | 使用指定目录中的脚本、模板和 YAML（结构同 `share/xezat`），便于自定义模板 |
| `PKG_CONFIG_PATH`、`PKG_CONFIG_LIBDIR`、`PKG_CONFIG` | `validate` 查找 `.pc` 文件时使用 |
| `XEZAT_NO_CYGPATH` | （Windows）设为任意值即关闭路径转换 |
| `XEZAT_CYGWIN_ROOT` | （Windows）无法执行 `mount`/`cygpath` 时指定 Cygwin 根目录，如 `C:/cygwin64` |

## 7. 缓存与数据文件

- **变量缓存**：读取 cygport 变量要执行一次 cygport，较慢，因此结果缓存在 cygport 旁的
  `<名称>.<机器架构>.yml`（如 `foo-1.0-1.x86_64.yml`）。cygport 文件比缓存新时自动刷新；想强制刷新就删除该文件。
  Ruby 原版留下的缓存也能读取。
- **数据文件**：依次查找 `XEZAT_DATA_DIR`、可执行文件旁的
  `../share/xezat`，都没有时把内嵌副本解压到用户缓存目录（Linux `~/.cache/xezat/0.6.0`，Windows `%LOCALAPPDATA%\xezat\0.6.0`）。
- **模板**：原版的 ERB 模板对应 Go `text/template`（`share/xezat/template/*.tmpl`）；复制 `share/xezat` 修改后用 `XEZAT_DATA_DIR` 指向它即可自定义。

## 8. Shell 补全

```bash
# zsh
mkdir -p ~/.zsh/completions
xezat zsh-completions > ~/.zsh/completions/_xezat
# 在 ~/.zshrc 中：fpath=(~/.zsh/completions $fpath); autoload -U compinit && compinit

# bash / fish / powershell（cobra 提供）
xezat completion bash > /etc/bash_completion.d/xezat

```

## 9. 开发与测试

```bash
go vet ./...
go test ./...          # 含原版 127 个 rspec 用例、golden 比对、假挂载表的 Cygwin 路径测试
make build-windows     # 生成 xezat.exe
```

`testdata/golden/generate.rb` 用 Ruby 原版代码重新生成 golden 文件（需要 Ruby 和原版源码）。

## 10. 常见问题

**`CygportProcessError`**：确认 cygport 已安装，或用 `CYGPORT=/path/to/cygport` 指定；
用 `xezat debug variable` 看 cygport 能否正常求值。

**`bump` 报 `No such file: .../.foo.lst`**：还没有执行 `cygport ... install package`。

**`bump` 报 `Package xxx is not installed in your system`**：`BUILD_REQUIRES`/`REQUIRES` 中的包或探测出的工具未安装，用 setup 安装后重试。

**`validate` 出现 `Cannot reach ...`**：网络不可达或超时，只记警告；SSL 证书问题可加 `-i`。

**`port`/`dist` 报 `NoPortDirectoryError`/`NoDistDirectoryError`**：在配置文件或命令行指定目标目录。

**在 Cygwin 中路径不对**：确认在 Cygwin 终端中运行（需要能执行 `mount`），或设置 `XEZAT_CYGWIN_ROOT`。
