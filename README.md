# xezat-go

*English: [README.en.md](README.en.md)*

[fd00/xezat](https://github.com/fd00/xezat)（Ruby，v0.6.0，commit `72e9b7b`）的 Go 语言移植版。
Xezat 是 [Cygport](https://cygwin.com/cygport/) 日常打包的辅助工具。

## 构建与使用

```bash
go build -o xezat ./cmd/xezat      # 需要 Go 1.26+
./xezat --help
./xezat init foo-1.0-1.cygport -r github -i git
./xezat bump foo-1.0-1.cygport -m "New upstream release."
./xezat validate foo-1.0-1.cygport

# Cygwin 中使用：交叉编译 Windows 程序后放进 PATH
GOOS=windows GOARCH=amd64 go build -o xezat.exe ./cmd/xezat
```

**完整使用说明**（安装、配置文件、典型打包流程、每个子命令的选项、环境变量、补全、常见问题）：
[中文](docs/USAGE.zh-CN.md) / [English](docs/USAGE.en.md)

子命令与原版一致：`version` `init` `bump` `debug variable` `doctor` `generate pkgconfig|cmake`
`port` `dist` `validate` `announce` `prep`，以及 thor-zsh_completion 提供的 `zsh-completions`。
选项名、短选项、默认值也保持一致（`-c/--config`、`bump --[no-]compiler-detection` 等）。

`share/xezat`（bash 脚本、YAML、模板）通过 `go:embed` 打进二进制；查找顺序：
`$XEZAT_DATA_DIR` → `<可执行文件>/../share/xezat` → 内嵌副本（首次运行解压到用户缓存目录）。

## 测试

```bash
go vet ./...
go test ./...      # 或 make test
```

原版 127 个 rspec 用例全部移植为 go test（部分合并为表驱动测试），另外增加了：

- `testdata/golden/`：用**原版 Ruby 代码**生成的输出（README、announce、cygport、CMakeLists、.pc、
  word_wrap、runtime 依赖），Go 版逐字节比对；生成脚本 `testdata/golden/generate.rb`
- bashvar、Gem::Version、pkg-config、FileUtils、doctor、port/dist、init、CLI 选项等补充测试
- 用假 `CYGPORT` 脚本跑通 `bash bashvar.sh` → 解析 → YAML 缓存的端到端测试

`testdata/cygport/cygclass` 是原仓库 `spec/cygport` 子模块（cygport）中的 cygclass 目录副本（GPL，见其中 COPYING）。

## 结构对照

| Ruby | Go |
|---|---|
| `lib/xezat.rb`（常量、logger、异常） | `xezat.go`、`errors.go` |
| `variables.rb` `bashvar.rb` | `variables.go` + `internal/bashvar` |
| `config.rb` `packages.rb` | `config.go` `packages.go` |
| `cygversion.rb` `cygchangelog.rb` `cygclasses.rb` | 同名 `.go`（Gem::Version 在 `internal/gemversion`） |
| `detectors.rb` `detector/*.rb` | `detector/` |
| `command/*.rb` `command/bump/*` `command/validate/*` | `command/` |
| `generator/*.rb` | `generator/` |
| `main.rb`（Thor） | `cmd/xezat`（cobra） |
| ERB 模板 `*.erb` | Go `text/template`：`share/xezat/template/*.tmpl` |

## 第三方库

| 用途 | Ruby gem | Go 库 |
|---|---|---|
| CLI / zsh 补全 | thor, thor-zsh_completion | github.com/spf13/cobra |
| 彩色日志 | colorize | github.com/fatih/color |
| YAML | yaml (psych) | gopkg.in/yaml.v3 |
| 原子写文件 | facets `File.atomic_write` | github.com/natefinch/atomic |
| SPDX 校验 | spdx | github.com/github/go-spdx/v2 |
| `declare -p` 解析 | bashvar | mvdan.cc/sh/v3（bash 语法解析器） |
| ctime（缓存判断） | `File.ctime` | github.com/djherbis/times |
| shell 分词（pkg-config Cflags） | shellwords | github.com/mattn/go-shellwords |
| 测试 | rspec | github.com/stretchr/testify |

Go 生态里没有和 Ruby `pkg-config` gem、`Gem::Version` 行为一致的成熟库，所以这两部分按原实现移植在
`internal/pkgconfig`、`internal/gemversion`，并用 Ruby 原版的结果做了比对。

## 与原版的差异

刻意修正的原版 bug：

1. `generate pkgconfig`：原版在 `Makefile.am` 已含 `pkgconfig_DATA` 时，因 `atomic_open` 块内的 `break`
   导致 `configure.ac` 也没有被改写；Go 版照常改写 `configure.ac`。
2. 默认配置文件 `~/.xezat/config.yml` 不存在时，原版 `YAML.load_file` 直接抛 ENOENT；Go 版使用默认配置
   （显式用 `-c` 指定的文件不存在仍会报错）。
3. `init -r <不存在的仓库>`：原版报错信息引用了未定义变量 `template`（NameError）；Go 版返回 `NoSuchRepository` 错误。
4. `REQUIRES` 里有未安装的包：原版在 `sort` 时因 `nil` 崩溃；Go 版报 "Package X is not installed"。

实现层面的差异：

5. 外部命令用参数数组调用（不经过 shell 字符串拼接），路径含空格也能工作。
6. bashvar 用真正的 bash 语法解析器，`$'...'`、带空格的数组元素等都能正确解码。
7. 变量缓存 YAML 用字符串键；读取时兼容 Ruby 写出的 `:PN:` 符号键缓存。
8. `validate` 的网络错误类别名（`Net::OpenTimeout` 等）是按 Go 错误类型近似映射的。
9. 若 `PV` 是标量（cygport 实际总是数组），Ruby 的 `PV[0]` 取首字符，Go 取整个值。

## 在 Cygwin 上使用（cygpath 路径转换层）

Go 编译不出 Cygwin（POSIX）程序，只能编译 Windows 原生程序，而 cygport、bash、`/etc/setup/installed.db`
以及所有 cygport 变量用的都是 POSIX 路径。`internal/cygpath` 负责两边的转换：

- 启动时读一次 Cygwin 挂载表（`mount` 命令输出），按最长挂载点前缀做 POSIX ↔ Windows 映射，
  `/cygdrive/x/...` 也能处理；没有 `mount` 时退回 `cygpath -m /`，再退回 `$XEZAT_CYGWIN_ROOT`
- 所有文件访问都经过 `fsutil`（Exists/ReadFile/Glob/Find/AtomicWrite/Cp…），交给操作系统前转成 Windows 路径；
  `Find`/`Glob` 的结果保持调用方的 POSIX 风格，探测器和 bump 的逻辑不用改
- 交给 Cygwin 程序的参数（bash 脚本、cygport 文件、objdump 目标）转成 POSIX 路径
- `cygport dep` 的 PATH 用 Windows 形式（`;` 分隔），由 Cygwin 在进程启动时自行转换
- `*-config` 脚本通过 Cygwin 的 `sh` 执行；`pkg-config --variable=pc_path` 的 `:` 分隔列表也会被转换
- 只在 Windows 上启用（`XEZAT_NO_CYGPATH=1` 可关闭），其他系统上是恒等映射，行为与原版一致

用法：在 Cygwin 终端里把 `GOOS=windows GOARCH=amd64 go build ./cmd/xezat` 得到的 `xezat.exe` 放进 PATH 即可。
`command/cygwin_test.go` 用一张假挂载表（`/cyg` → 临时目录）在任意系统上跑通探测器、bump、validate、
generate、复制、installed.db、cygclass 等全部路径相关逻辑。

## 已知限制

- 转换层没有在真实的 Cygwin 机器上跑过（本地环境是 Linux），逻辑由假挂载表测试覆盖。
- 网络错误类别名（`Net::OpenTimeout` 等）是近似映射。

## 许可证

MIT，与原版相同，见 [LICENSE.txt](LICENSE.txt)。`testdata/cygport` 下的 cygclass 文件为 GPL。
