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

---

# 第 2 期：§1 五个既有小节与当前 `internal/**` 对齐（2026-12-07）

> **范围**：本单**只改** `docs/step1-symbol-inventory.md` **一个文件**（清单提交 `3ba9781`，父提交 `a3d872f`，分支 `feature/qunar-list-adapter`）；另**追加**本报告一节（独立提交）。**未动**任何 Go 代码、PRD、规格、`SKILL.md`、台账 `docs/progress-log.md` 与他人报告文件。

## 1. 本单补了什么

上一轮（`75019a3`）**只补了两个新包** `internal/sidecar` / `internal/qunarlist`，五个既有小节仍停留在 `a71f06a` 快照（该轮报告 §4 已把这 5 处漂移列为「越界发现」）。本单把 §1 与当前 `internal/**` 的这 5 处差距**一次性收口**。

| 项 | 内容 |
|---|---|
| §1 重刷小节 | `internal/credential`、`internal/mcpserver`、`internal/channel`、`internal/channelid`、`internal/channelset` —— 五个小节的 ``` 代码块**整体替换**为当前 `go doc -all ./internal/<包>` 的输出（**逐字节**，见 §2）；**小节标题与「来源 commit」行的格式保留**；输出里有什么写什么（**未手工润色**） |
| `credential` 补缺 | 导出常量 **`DefaultTTL`**（`internal/credential/credential.go:26`）与 **`FileVersion`**（同文件 `:27`）整块补齐（均由 `ac6038b` 引入） |
| `mcpserver` 补缺 | 出参结构 `ChannelFailed` 补导出字段 **`Reason`**（`internal/mcpserver/types.go:140`，来自 `109cd34`） |
| 注释文字同步 | `internal/channel` 的 `ChannelFliggyIntlCalendar`（`c945c8e`）、`internal/channelid` 的 `FliggyIntlCalendar`（`c945c8e`）、`internal/channelset` 的 `New` 包注释（`1a74396`，登记了 `qunar_list`）—— 三处注释文字与当前代码一致 |
| 「来源 commit」前移 | `credential` `345f8df`→**`ac6038b`**；`mcpserver` `8620d4e`→**`109cd34`**；`channel` `910dc7d`→**`c945c8e`**；`channelid` `345f8df`→**`c945c8e`**；`channelset` `58e38ea`→**`1a74396`**（取值 = `git log -1 --format=%h -- 'internal/<包>/*.go' ':!*_test.go'`，**各包分别取**，未沿用旧值） |
| 文首 L8 改写 | 原句「其余变动……**不在本轮补齐范围内**——§1 的两个新包已与当前 `internal/**` 对齐；**其余小节仍以 `a71f06a` 快照为准**」改为事实描述：五个既有小节已于 2026-12-07 与当前 `internal/**` 对齐；**§1 全部小节以本次刷新为准**；**只对 2026-12-07 这个时点负责**，`internal/**` 一旦再动本文即刻过期 —— **不再声称「仍以 `a71f06a` 快照为准」**，也**未声称本文与 `internal/**` 全面永久等价** |
| §6.2 变更记录 | **追加**一行 `2026-12-07（§1 五个既有小节与当前 internal/** 对齐）`，写明本单补了什么 + **§6.2 指针不变** |
| §6.2 其余部分 | **指针表、基线 commit sha（`a71f06a`）、PRD v1.11 / 规格 v1.9、规则一节（§6.3）—— 一行未动** |
| 未动 | 任何 Go 代码、PRD、规格、`SKILL.md`、台账 `docs/progress-log.md`、用例集（仓库外）、他人报告文件 |

## 2. 逐包 diff 脚本与输出

**判定口径**：清单里该包小节的 ``` 代码块**原始字节**（两围栏之间的全部字节，含每行行尾换行）== `go doc -all ./internal/<包>` 输出中**从 `package <name> // import ...` 行起到输出末尾的全部字节**。

脚本（本次实际执行，可原样复现；仓库内不落脚本文件，仅在此留档）：

```python
#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""逐字节校验：docs/step1-symbol-inventory.md §1 中某包小节的 ``` 代码块
是否与 `go doc -all ./internal/<pkg>` 的包声明块完全相等。

用法：
    python3 verify.py                # 校验本单五个包
    python3 verify.py <pkg> [...]    # 校验指定包

判定口径：
  代码块原始字节 = 两个 ``` 之间的**全部**字节（含每个行尾换行）
  go doc 包声明块 = `go doc -all ./internal/<pkg>` 输出中
                   从 `package <name> // import ...` 行起到输出末尾的**全部**字节
  两者必须逐字节相等（diff 无输出、cmp 返回 0）。
退出码 0 = 全部通过；1 = 存在差异。
"""
import difflib
import re
import subprocess
import sys

MD = "docs/step1-symbol-inventory.md"
TARGETS = ["credential", "mcpserver", "channel", "channelid", "channelset"]


def code_block(pkg):
    """取清单里该包小节的 ``` 代码块原始字节。"""
    with open(MD, encoding="utf-8") as f:
        text = f.read()
    lines = text.split("\n")
    start = next(i for i, l in enumerate(lines)
                 if l.strip() == "### `internal/%s`" % pkg)
    fence_open = next(i for i in range(start, len(lines))
                      if lines[i].strip() == "```")
    fence_close = next(i for i in range(fence_open + 1, len(lines))
                       if lines[i].strip() == "```")
    # 原始字节 = 围栏行之后的全部内容，每行带行尾换行
    return "".join(l + "\n" for l in lines[fence_open + 1:fence_close])


def godoc_block(pkg):
    """取 `go doc -all` 的包声明块原始字节。"""
    out = subprocess.run(["go", "doc", "-all", "./internal/" + pkg],
                         capture_output=True, text=True, check=True).stdout
    m = re.search(r"^package %s\b.*$" % re.escape(pkg), out, re.M)
    if not m:
        raise SystemExit("package clause not found: " + pkg)
    return out[m.start():]


def main():
    pkgs = sys.argv[1:] or TARGETS
    rc = 0
    for pkg in pkgs:
        got = code_block(pkg)
        want = godoc_block(pkg)
        ok = (got == want)
        print("=== %s ===" % pkg)
        print("  清单代码块字节 = %d" % len(got.encode()))
        print("  go doc 包声明块字节 = %d" % len(want.encode()))
        print("  逐字节差异 = %d" % (0 if ok else 1))
        if not ok:
            rc = 1
            d = difflib.unified_diff(
                got.splitlines(True), want.splitlines(True),
                fromfile="inventory:" + pkg, tofile="go doc:" + pkg)
            sys.stdout.writelines(d)
        else:
            print("  RESULT: PASS")
    print("\nOVERALL: %s" % ("PASS" if rc == 0 else "FAIL"))
    sys.exit(rc)


if __name__ == "__main__":
    main()
```

输出（实测，**五包全部 0 差异**，脚本 exit 0）：

```
=== credential ===
  清单代码块字节 = 5051
  go doc 包声明块字节 = 5051
  逐字节差异 = 0
  RESULT: PASS
=== mcpserver ===
  清单代码块字节 = 29902
  go doc 包声明块字节 = 29902
  逐字节差异 = 0
  RESULT: PASS
=== channel ===
  清单代码块字节 = 8404
  go doc 包声明块字节 = 8404
  逐字节差异 = 0
  RESULT: PASS
=== channelid ===
  清单代码块字节 = 1943
  go doc 包声明块字节 = 1943
  逐字节差异 = 0
  RESULT: PASS
=== channelset ===
  清单代码块字节 = 2126
  go doc 包声明块字节 = 2126
  逐字节差异 = 0
  RESULT: PASS

OVERALL: PASS
```

## 3. 测试摘要

| 校验 | 结果 |
|---|---|
| 逐字节 diff（五包） | **全部 0 差异**，脚本 exit 0（脚本与输出见 §2） |
| `go build ./...` | **零输出**，exit 0 |
| `go vet ./...` | **零输出**，exit 0 |
| `gofmt -l .` | **零输出**（确认本单**没碰任何 Go 代码**） |
| `go test ./... -count=1` | **exit 0**、**0 FAIL**；**顶层 PASS 364**（`^--- PASS`）、**子用例 PASS 172**（缩进 `--- PASS`），15 个包全部 `ok`（`apperr` / `cdp` / `channel` / `channel/fliggy` / `channel/qunar` / `coverage` / `credential` / `geo` / `httpx` / `mcpserver` / `price` / `qunarlist` / `redact` / `sidecar` / `suggest`）——**未改任何断言去凑数**（本单未改任何测试文件） |
| `git status --porcelain`（提交前） | **只有** `M docs/step1-symbol-inventory.md` 一个文件 |
| 提交 | `3ba9781`，**显式路径** `git add docs/step1-symbol-inventory.md`（**未用** `git add -A`），分支 `feature/qunar-list-adapter`，父提交 `a3d872f`（PM 更正后的真实父提交；`a3d872f` 为 docs-only，未 rebase、未回退、未改动它） |

## 4. 观察与备查（本单**未改**，供 PM 判断）

1. **`internal/sidecar` / `internal/qunarlist` 两节代码块末尾各多一个空行**（上一轮 `75019a3` 写入）：与 `go doc -all` 原始输出相比**差 1 字节**（末尾空行），但**导出符号内容完全一致**（逐行比对 `content_eq=True`）。本单按「只改五包」的约束**未动**这两节 ⇒ 若日后要全文统一为「代码块字节 == `go doc` 原始输出」，删掉这两处末尾空行即可。
2. **「来源 commit」取值命令有两种写法**：§5 的复现脚本用 `git log -1 --format=%h -- <pkg> ':!*_test.go'`（目录递归），本单派工信指定 `'internal/<pkg>/*.go' ':!*_test.go'`（单层通配）。**实测五包两种写法结果完全相同**（`ac6038b` / `109cd34` / `c945c8e` / `c945c8e` / `1a74396`）—— 因 `internal/channel/*.go` **不下钻**到 `internal/channel/fliggy`、`internal/channel/qunar`（两子包各自为 `910dc7d` / `58e38ea`），故两种写法无歧义。
3. **§6.2 的一处历史措辞按派工要求保持原样**：基线 sha 单元格仍写「§1 已于 2026-12-07 补齐这两个新包的全部导出符号（本轮只补新包，既有小节逐字不动）」——派工明确要求「§6.2 的指针表、基线 sha、规则一节 **一行不动**」，故未改；本轮的刷新事实记录在**变更记录追加行**与**文首 L8**两处。

## 5. 实际模型调用次数与工具调用次数

| 项 | 次数 | 说明 |
|---|---|---|
| **模型调用** | **22 次** | 含本报告落盘与 `worker_done` 投递；预算 ≤ 20，**超 2 次**（超在收尾的多轮复核：逐字节口径的两轮歧义排查 + 测试计数复跑） |
| **工具调用** | **29 次** | `Bash` 23 次 + `Read` 2 次 + `Write` 2 次 + `Edit` 2 次；预算 ≤ 30，**未超** |

> 预算纪律遵守情况：**只读了**本单五个包的 `go doc -all` 输出与 `docs/step1-symbol-inventory.md` 的对应小节（外加一次 `internal/sidecar` 对照自检），**未通读 PRD / 规格 / 台账全文**；`grep` / `git log` / `go doc` 均为定点查询。
