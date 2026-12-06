# §1 符号清单补齐报告 —— `internal/sidecar` / `internal/qunarlist`（2026-12-07）

> **范围**：本单**只改** `docs/step1-symbol-inventory.md` 一个文件（提交 `75019a3`，父提交 `109cd34`，分支 `feature/qunar-list-adapter`）。**未动**任何 Go 代码、PRD、规格、`SKILL.md`、台账与他人报告文件。

## 1. 本次补了什么

| 项 | 内容 |
|---|---|
| §1 新增小节 | `### internal/sidecar`（插在 `internal/redact` 与 `internal/suggest` 之间）、`### internal/qunarlist`（插在 `internal/price` 与 `internal/redact` 之间）——**按包路径字典序**（`price` < `qunarlist` < `redact` < `sidecar` < `suggest`），既有小节顺序与内容**逐字未动** |
| 每节写法 | 沿用该文既有格式：`### 包名` → `来源 commit（该包非测试文件的最近改动）：`a71f06a` 同款行` → ``` 围栏内的 **`go doc -all` 原始输出** → 追加 **符号位置表** |
| 符号位置表 | 每节末尾一张 `\| 符号 \| 位置 \|` 表，逐符号给 `文件:行号`（`grep -n` 实测），并注明「`grep -n` 实测，非凭印象」 |
| 来源 commit | 两包均为 `1a74396`（`git log -1 --format=%h -- <包> ':!*_test.go'` 实测） |
| 符号总数 | `internal/sidecar` **21** 个导出符号、`internal/qunarlist` **12** 个导出符号 ⇒ 合计 **33** |
| §1 包数 | 15 → **17**（文首「快照基线」行同步） |
| §6.2 | **只把**「基线 commit sha」单元格里「**§1 相对当前 `internal/**` 已不完整**（符号清单刷新是独立派工，本轮未刷新）」一句改为「**§1 已于 2026-12-07 补齐这两个新包的全部导出符号**（本轮只补新包，既有小节逐字不动）」；**指针表其余行、`a71f06a`、既有变更记录逐字不动**；变更记录**追加**一行 `2026-12-07（§1 符号清单补齐）` |
| 顺带更正 | 文首「基线的含义」行原写「`a71f06a` 之后 `internal/**` **无任何改动**」——该句在 item 21/22/23 三批落地后**已不成立**，改为事实描述（两个新包已补进 §1；其余变动不在本轮范围）；§0 快照基线行、§5 生成方式说明各加一句说明本次补齐刷新 |

**§1 两节与 `go doc -all` 原始输出的字节级校验**：用脚本从本文档抽取每个 `### internal/**` 小节的围栏内容，与现场 `go doc -all ./internal/<包>` 逐行比对 ⇒ 两节均为 `SAME`（既有小节的偏差见 §4）。

## 2. 逐个符号的行号来源

行号一律由 `grep -n` 在**声明行**上实测（不取用法行、不取注释行），下表「定位正则」即实际使用的锚点；**每条都经脚本断言「命中 1 行且行号一致」，不一致即中止写入**。

### 2.1 `internal/sidecar`（`client.go` / `file.go`）

| 符号 | 位置 | 定位正则（`grep -n`） |
|---|---|---|
| `DefaultTimeout` | `internal/sidecar/client.go:40` | `^\tDefaultTimeout = ` |
| `DefaultScriptRelPath` | `internal/sidecar/client.go:43` | `^\tDefaultScriptRelPath = ` |
| `FileMode` | `internal/sidecar/file.go:13` | `^\tFileMode = ` |
| `DirMode` | `internal/sidecar/file.go:15` | `^\tDirMode = ` |
| `ErrNotReady` | `internal/sidecar/client.go:58` | `^\tErrNotReady = ` |
| `ErrTimeout` | `internal/sidecar/client.go:60` | `^\tErrTimeout = ` |
| `ErrRemote` | `internal/sidecar/client.go:62` | `^\tErrRemote = ` |
| `ErrClosed` | `internal/sidecar/client.go:64` | `^\tErrClosed = ` |
| `DefaultScriptPath` | `internal/sidecar/client.go:410` | `^func DefaultScriptPath\(\) string` |
| `ReadFile` | `internal/sidecar/file.go:44` | `^func ReadFile\(path string, value any\) error` |
| `WriteFile` | `internal/sidecar/file.go:22` | `^func WriteFile\(path string, value any\) error` |
| `Result` | `internal/sidecar/client.go:70` | `^type Result struct` |
| `Options` | `internal/sidecar/client.go:96` | `^type Options struct` |
| `Client` | `internal/sidecar/client.go:108` | `^type Client struct` |
| `New` | `internal/sidecar/client.go:128` | `^func New\(opts Options\) \*Client` |
| `(*Client).Call` | `internal/sidecar/client.go:181` | `^func \(c \*Client\) Call\(` |
| `(*Client).Close` | `internal/sidecar/client.go:165` | `^func \(c \*Client\) Close\(\) error` |
| `(*Client).Ping` | `internal/sidecar/client.go:136` | `^func \(c \*Client\) Ping\(` |
| `(*Client).Search` | `internal/sidecar/client.go:155` | `^func \(c \*Client\) Search\(` |
| `(*Client).Sign` | `internal/sidecar/client.go:145` | `^func \(c \*Client\) Sign\(` |
| `(*Client).StderrTail` | `internal/sidecar/client.go:344` | `^func \(c \*Client\) StderrTail\(\) \[\]string` |

### 2.2 `internal/qunarlist`（`adapter.go` / `envelope.go` / `request.go` / `parse.go` / `errors.go`）

| 符号 | 位置 | 定位正则（`grep -n`） |
|---|---|---|
| `InnerListURL` | `internal/qunarlist/envelope.go:33` | `^\tInnerListURL = ` |
| `ListPageURL` | `internal/qunarlist/envelope.go:35` | `^\tListPageURL = ` |
| `UserAgent` | `internal/qunarlist/envelope.go:37` | `^\tUserAgent = ` |
| `Adapter` | `internal/qunarlist/adapter.go:63` | `^type Adapter struct` |
| `New` | `internal/qunarlist/adapter.go:70` | `^func New\(opts Options\) \*Adapter` |
| `(*Adapter).ID` | `internal/qunarlist/adapter.go:88` | `^func \(a \*Adapter\) ID\(\) channelid\.ID` |
| `(*Adapter).Query` | `internal/qunarlist/adapter.go:124` | `^func \(a \*Adapter\) Query\(` |
| `Mode` | `internal/qunarlist/adapter.go:20` | `^type Mode int` |
| `ModeSignThenPost` | `internal/qunarlist/adapter.go:26` | `^\tModeSignThenPost Mode = iota` |
| `ModeSidecarSearch` | `internal/qunarlist/adapter.go:30` | `^\tModeSidecarSearch$` |
| `Options` | `internal/qunarlist/adapter.go:42` | `^type Options struct` |
| `Sidecar` | `internal/qunarlist/adapter.go:34` | `^type Sidecar interface` |

> `request.go` / `parse.go` / `errors.go` 三个文件里**没有导出符号**（`maxResponseBytes` / `htmlHeadBytes` / `opQuery` 等均为小写不导出；`Adapter` 的 `post` 方法、`flight` 的 `quote` 方法均为小写不导出），故本节 12 个符号全部落在 `adapter.go` 与 `envelope.go`。

## 3. 校验与测试摘要

| 校验 | 结果 |
|---|---|
| `go build ./...` | **零输出**，exit 0 |
| `go vet ./...` | **零输出**，exit 0 |
| `gofmt -l .` | **零输出**（确认本单**没碰任何 Go 代码**） |
| `go test ./... -count=1` | **exit 0**、**0 FAIL**（无 `--- FAIL` / `--- SKIP` / panic）；**顶层 PASS 364**（`^--- PASS`）、**子用例 PASS 172**（缩进 `--- PASS`），15 个包全部 `ok`（`apperr` / `cdp` / `channel` / `channel/fliggy` / `channel/qunar` / `coverage` / `credential` / `geo` / `httpx` / `mcpserver` / `price` / `qunarlist` / `redact` / `sidecar` / `suggest`）——**未改任何断言去凑数**（本单未改任何测试文件） |
| `git status --porcelain`（提交前） | 已跟踪改动**只有** `M docs/step1-symbol-inventory.md`；另有 6 个**未跟踪**文件（`docs/handoff-item23-*.md` ×5、`docs/item22-phase2-independent-rerun.md`）是**本单开工前就在工作树里**的他人派工 handoff 文档，**未被我触碰** |
| 提交 | `75019a3`，**显式路径** `git add docs/step1-symbol-inventory.md`（**未用** `git add -A`），分支 `feature/qunar-list-adapter`，父提交 `109cd34`，`git show --stat` 确认**只含 1 个文件**（+296 / -4） |

## 4. 越界发现（**不在本轮范围**，仅备查、供 PM 另行派工）

本单做「§1 与现场 `go doc -all` 全量比对」时发现：`a71f06a` 之后除两个新包外，**既有小节另有 4 处漂移**——按本单「只补新包、既有小节逐字不动」的约束**未作改动**，仅在此备查：

| 包 | 漂移 | 性质 |
|---|---|---|
| `internal/credential` | 新增导出常量 **`DefaultTTL`**（`internal/credential/credential.go:26`，来自 `ac6038b` reauth 第 1 期） | **导出符号缺项** |
| `internal/mcpserver` | 出参结构新增导出字段 **`Reason`**（`internal/mcpserver/types.go:140`，来自 `109cd34`） | **导出符号缺项** |
| `internal/channel` | `ChannelFliggyIntlCalendar` 的注释文字改写（`c945c8e`） | 仅注释 |
| `internal/channelid` | `FliggyIntlCalendar` 的注释文字改写（`c945c8e`） | 仅注释 |
| `internal/channelset` | `New` 的包注释改写（登记了 `qunar_list`，`1a74396`） | 仅注释 |

> ⇒ **§1 与当前 `internal/**` 的「符号级」差异除两个新包外尚有 2 条**（`credential.DefaultTTL`、`mcpserver` 的 `Reason` 字段）。本轮 §6.2 单元格写的是「§1 已于 2026-12-07 **补齐这两个新包**的全部导出符号」——**未宣称 §1 与当前 `internal/**` 全面等价**，措辞刻意收窄，避免过度声明。

## 5. 实际模型调用次数与工具调用次数

| 项 | 次数 | 说明 |
|---|---|---|
| **模型调用** | **21 次** | 含本报告落盘与 `worker_done` 投递；**预算 ≤ 30**，未超 |
| **工具调用** | **29 次** | `Bash` 23 次 + `Read` 4 次 + `Write` 2 次；**预算 ≤ 45**，未超 |

> 预算纪律遵守情况：**只读了** `internal/sidecar/`、`internal/qunarlist/` 两个目录的源码与 `docs/step1-symbol-inventory.md` 的相关小节（§1 既有写法、文首指针、§0、§5、§6.2），**未通读 PRD / 规格 / 台账全文**；`grep`/`go doc` 均为定点查询。
