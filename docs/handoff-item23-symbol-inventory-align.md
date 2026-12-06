# 把 `docs/step1-symbol-inventory.md` 的 §1 与当前 `internal/**` 对齐（item 23 第 1 期收尾，小工）

## 背景（PM 已核，不要重挖）

- 仓库 `flight-mcp`，分支 `feature/qunar-list-adapter`，HEAD = `02de7ae`（父 `75019a3`）。
- `docs/step1-symbol-inventory.md` 的 **§1 符号清单**是 `go doc -all` 的**机械快照**。上一轮（`75019a3`）已补齐 `internal/sidecar` / `internal/qunarlist` 两个新包，但**五个既有小节仍停留在 `a71f06a` 快照**，与当前代码有差：
  - `internal/credential`：**导出常量 `DefaultTTL`（`internal/credential/credential.go:26`）与 `FileVersion`（同文件 :27）整块缺失**（两者都由 `ac6038b` 引入）—— 清单里只有 `RequiredFileMode` / `RequiredDirMode` / `FingerprintLength` / `SessionCookieName`。
  - `internal/mcpserver`：出参结构 `ChannelFailed` **缺导出字段 `Reason`**（`internal/mcpserver/types.go:140`，来自 `109cd34`）。
  - `internal/channel`：`ChannelFliggyIntlCalendar` 的注释文字被 `c945c8e` 改写，清单里是旧文字。
  - `internal/channelid`：`FliggyIntlCalendar` 的注释文字被 `c945c8e` 改写，清单里是旧文字。
  - `internal/channelset`：`New` 的包注释被 `1a74396` 改写（登记了 `qunar_list`），清单里是旧文字。
- 该文 **L8** 有一句写明「`internal/credential` 的 `DefaultTTL`、`internal/mcpserver` 的 `Reason` 字段等**不在本轮补齐范围内**」，**L3646** 变更记录也写着「另派工补」—— 本单就是消除这两处缺口，**这两句也要随之改**。

## 必做（**只改一个文件**：`docs/step1-symbol-inventory.md`）

1. **只改 `docs/step1-symbol-inventory.md` 这一个文件**。不得改任何 Go 代码、PRD、规格、`SKILL.md`、台账、用例集（仓库外）。
2. **对下列五个包，把 §1 里该包的小节正文（``` 代码块）整体替换为当前 `go doc -all` 的输出**，逐字节：
   - `internal/credential`、`internal/mcpserver`、`internal/channel`、`internal/channelid`、`internal/channelset`
   - 取法：`go doc -all ./internal/<pkg>`，只取 **包声明块**（从 `package <name> // import ...` 起到该包输出的末尾）；**保留小节标题与「来源 commit」行的格式**。
   - **不得手工润色**：输出里有什么写什么（含 go doc 折叠成省略号的 const 块、重复的 package 注释段）。
3. **「来源 commit」行同步**：五个小节该行写成「该包非测试文件的最近改动」，取值用
   `git log -1 --format=%h -- 'internal/<pkg>/*.go' ':!*_test.go'`（各包分别取），不要沿用旧值。
4. **L8 与 L3646 两句改掉**：L8 现在说「其余变动（`internal/channel` / `internal/channelid` / `internal/channelset` 的注释、`internal/credential` 的 `DefaultTTL`、`internal/mcpserver` 的 `Reason` 字段等）**不在本轮补齐范围内**——§1 的两个新包已与当前 `internal/**` 对齐；**其余小节仍以 `a71f06a` 快照为准**」 ⇒ 改为「**五个既有小节（`internal/channel` / `internal/channelid` / `internal/channelset` / `internal/credential` / `internal/mcpserver`）已于 2026-12-07 与当前 `internal/**` 对齐**；§1 全部小节以本次刷新为准；**`internal/**` 一旦再动，本文即刻过期**」这一类的事实描述（措辞自定，但**不得**再声称「仍以 `a71f06a` 快照为准」，也不得声称本文与 `internal/**` 全面永久等价 —— 只对本次刷新的时点负责）。
   L3646 变更记录追加一行 `2026-12-07`：写明「§1 五个既有小节与当前 `internal/**` 对齐（`credential` 补 `DefaultTTL` / `FileVersion`、`mcpserver` 补 `ChannelFailed.Reason`、三处注释文字同步）；§6.2 指针不变」。
5. **§6.2 的指针表、基线 sha、规则一节** —— **一行不动**（PRD v1.11 / 规格 v1.9 已正确）。
6. **校验（必须做，且要能复现）**：
   - 对五个包各跑一次「清单里该包代码块 vs `go doc -all ./internal/<pkg>` 的包声明块」的 **逐字节 diff** ⇒ **必须 0 差异**。把比对脚本与它的输出写进报告。
   - `go build ./...`、`go vet ./...`、`gofmt -l .` ⇒ 零输出（确认没碰代码）。
   - `go test ./... -count=1` ⇒ exit 0、0 FAIL（顶层 PASS ≥ 364 / 子用例 PASS ≥ 172；**不许改任何断言去凑数**）。
   - `git status --porcelain` ⇒ **只有 `docs/step1-symbol-inventory.md` 一个文件**（提交前确认）。
7. **提交**：首行写清「docs: §1 五个既有小节与当前 internal/** 对齐」；用**显式路径** `git add docs/step1-symbol-inventory.md`（**禁止 `git add -A`**）；提交在 `feature/qunar-list-adapter` 上，父提交 `02de7ae`。
8. **报告追加**到 `docs/step1-symbol-inventory-refresh-report.md`（该文件已入库，**追加**一节，不要覆盖已有内容）：本单补了什么、逐包 diff 脚本与输出、测试摘要、**实际模型调用次数与工具调用次数**。

## 预算与纪律

- 模型调用 **≤ 20 次**、工具调用 ≤ 30 次。只读这五个包的源码 + `docs/step1-symbol-inventory.md` 的对应小节，**不要通读 PRD / 规格 / 台账全文**。
- 开工前先 `git log --oneline -1` 确认 HEAD 是 `02de7ae`；若已被别人推进，停下回报，不要自行 rebase 或 rebase 别人。
- 本工作树**同一时间只允许一个写入者**；不要覆盖已入库的 `docs/qunar-list-p2-fix-report.md`、`docs/p347-message-cleanup-report.md`、`docs/step1-symbol-inventory-refresh-report.md`。
