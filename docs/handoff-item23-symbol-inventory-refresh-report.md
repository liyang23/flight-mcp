# §1 符号清单刷新报告 —— 4 节重刷 + 补 `internal/cdp`（2026-12-07）

> **范围**：本单**只改** `docs/step1-symbol-inventory.md` **一个文件**（提交 `03226aa`，父提交 `55f62c1`，分支 `feature/qunar-list-adapter`）。
> **未动**：任何 Go 代码、PRD、规格、`SKILL.md`、台账 `docs/progress-log.md`、用例集、任何版本号。
> **零触网 / 零登录 / 零上游请求**；**未读任何凭证文件**（`/tmp/fm-login3/**`、`~/.config/flight-mcp/**` 一律未碰）。
> 提交用**显式路径** `git add docs/step1-symbol-inventory.md`（**未用** `git add -A`）。

## 1. 本单改了什么

| 项 | 内容 |
|---|---|
| §1 重刷小节（**4 节**） | `internal/apperr` / `internal/credential` / `internal/price` / `internal/qunarlist` —— 代码块**整体替换**为当前 `go doc -all ./internal/<包>` 的原始输出（**逐字节**，见 §3） |
| §1 新增小节（**1 节**） | `internal/cdp` —— 插在 `internal/apperr` 与 `internal/channel` 之间（**路径字典序**：`cdp` < `channel`）。格式与既有节完全一致：`### \`internal/cdp\`` → 「来源 commit」行 → ``` 围栏内的 `go doc -all` 原始输出（74 行 / 3263 字节，含整段包注释与 4 个导出符号 `DefaultPort` / `DefaultPortLimit` / `Options` / `Runner` / `NewRunner` / `(*Runner).Run`，**非空 ⇒ 按裁定补建**） |
| 「来源 commit」行 | **全部 18 节**按 §5 口径（`git log -1 --format=%h -- <包> ':!*_test.go'`）前移，**共 6 行实际变化**：`apperr` `a2183f8`→`ade1c7b`、`credential` `285f344`→`ade1c7b`、`mcpserver` `109cd34`→`ade1c7b`、`price` `58e38ea`→`35c68cd`、`qunarlist` `1a74396`→`5eeddd2`、`suggest` `7e499ef`→`4b43523`；其余 12 行取值与原值相同（**未动**） |
| 文首「快照基线」行 + ⚠️ 行 + §0 基线说明 | 基线指针由 `a71f06a` **前移至 `55f62c1`**（= 本次提交时的实际 HEAD），包数 17 → **18**，措辞含「**2026-12-07 PM 实测：18 包逐字节一致**」；两处历史沿革（`c500ec7` / `a71f06a` 指针作废说明）保留 |
| **未动** | `internal/coverage` 一节**一个字未动**（理由见 §2）；§2 / §3 / §4 / §5 / §6 全部章节**一字未动**（含 §6.2 的 L4 golden 指针仍锁 `a71f06a`） |

**新增导出符号在位确认**（派工信第 6 条）：`internal/price` 一节内
`QunarListPriceBasisDocPath`（`const`，含注释行）、`ExpectedQunarListPriceBasis`（`func`）、`QunarListPriceBasisConfirmed`（`func`）**三者均在位**（`go doc` 原始输出自带，研发侧 `35c68cd` 含税落点新增）。

## 2. 口径裁定与一处度量假象（重要，PM 已订正）

PM 原表把 `internal/coverage` 列为漂移包（5664B → 7565B、差异 363 行）。**实测结论：那是度量形式假象，不是漂移。**

- `go doc -all internal/coverage`（**裸路径**）与 `go doc -all ./internal/coverage`（**带 `./`**）**输出不同**：
  裸路径形式**丢掉了整段包注释**（`// Package coverage 实现 PRD §4.1 的 coverage 四集合口径与三条不变式` 整段不见；7565B vs 8897B，差 374 行）。
- 根因：裸路径 `internal/coverage` 被 `go list` 解析成**模块外**的目录包（`go list internal/coverage` → `internal/coverage`，import path **不是** `flight-mcp/...`），走另一条加载路径；同批的 `internal/apperr` 等则直接报 `not in std`、`go doc` 走 cwd 兜底路径反而保住了包注释。
- 清单里 `internal/coverage` 现有代码块 = **带 `./` 形式**（8897B，含包注释）⇒ **本来就是对的，0 差异，一个字未动**。
- 17 个包里**只有 `internal/coverage` 受此影响**，其余 16 个两种形式**逐字节相同**（实测）。

PM 裁定（`msg_6ab4673ff584`）：`go doc` 形式统一用**带 `./`**（与文档 §5 自带复现脚本一致）；「来源 commit」行用**排除测试文件**口径（`:!*_test.go`）。本单按此执行。

**范围更正（已回执 PM，PM 已采信）**：PM 原判「清单只覆盖 15 个包，缺 `cdp` / `channel/fliggy` / `channel/qunar`」系 PM 脚本正则不含 `/` 所致。**实测清单 §1 原有 17 个小节**，`internal/channel/fliggy`（`:458`）与 `internal/channel/qunar`（`:729`）**两节早已存在**且逐字节 0 差异 ⇒ **实际只缺 `internal/cdp` 一个**，本轮只补这 1 节，未重复建 fliggy/qunar。

## 3. 自证：18 包逐字节 diff = 0

判定口径沿用上一轮入库报告（`docs/step1-symbol-inventory-refresh-report.md` §2）的脚本：
代码块原始字节（两围栏之间全部字节，含每行行尾换行）== `go doc -all ./internal/<包>` 输出中从 `package <name> // import ...` 行起到输出末尾的全部字节。

实测输出（**18/18 全 0**，脚本 exit 0）：

```
internal/apperr          docB= 12695 godocB= 12695 byte_eq=True  added=   0 removed=   0
internal/cdp             docB=  3263 godocB=  3263 byte_eq=True  added=   0 removed=   0
internal/channel         docB=  8404 godocB=  8404 byte_eq=True  added=   0 removed=   0
internal/channel/fliggy  docB= 13218 godocB= 13218 byte_eq=True  added=   0 removed=   0
internal/channel/qunar   docB= 11489 godocB= 11489 byte_eq=True  added=   0 removed=   0
internal/channelid       docB=  1943 godocB=  1943 byte_eq=True  added=   0 removed=   0
internal/channelset      docB=  2126 godocB=  2126 byte_eq=True  added=   0 removed=   0
internal/config          docB=  2923 godocB=  2923 byte_eq=True  added=   0 removed=   0
internal/coverage        docB=  8897 godocB=  8897 byte_eq=True  added=   0 removed=   0
internal/credential      docB= 11654 godocB= 11654 byte_eq=True  added=   0 removed=   0
internal/geo             docB=  3414 godocB=  3414 byte_eq=True  added=   0 removed=   0
internal/httpx           docB=  6141 godocB=  6141 byte_eq=True  added=   0 removed=   0
internal/mcpserver       docB= 29902 godocB= 29902 byte_eq=True  added=   0 removed=   0
internal/price           docB= 16495 godocB= 16495 byte_eq=True  added=   0 removed=   0
internal/qunarlist       docB=  6145 godocB=  6145 byte_eq=True  added=   0 removed=   0
internal/redact          docB=  3554 godocB=  3554 byte_eq=True  added=   0 removed=   0
internal/sidecar         docB=  5095 godocB=  5095 byte_eq=True  added=   0 removed=   0
internal/suggest         docB= 20551 godocB= 20551 byte_eq=True  added=   0 removed=   0
TOTAL added=0 removed=0  OVERALL=PASS
```

| 校验 | 结果 |
|---|---|
| 18 包逐字节 diff（带 `./` 形式） | **TOTAL added=0 removed=0，OVERALL=PASS**，脚本 exit 0 |
| `git diff --stat`（提交前） | **只有** `docs/step1-symbol-inventory.md`：`212 ++++...`，`1 file changed, 202 insertions(+), 10 deletions(-)` |
| `git show --stat HEAD`（提交后） | **只含 1 个文件**（`docs/step1-symbol-inventory.md`），无第二个文件混入 |
| `git status --porcelain`（提交后） | 已跟踪改动**清零**；剩余 8 个**未跟踪**文件（`internal/qunarlist/zz_tmp_v2probe*_test.go`）是**他人（研发侧）的临时探针**，本单**未触碰、未入库**（提交用显式路径，未用 `git add -A`） |
| PRD / 规格 / `SKILL.md` / 台账 / Go 代码 / 用例集 / 版本号 | **零改动**（`git diff --stat` 只列本文档一个文件）⇒ **L4 golden 基准不变、不重跑**（规格仍 v1.11、PRD 仍 v1.14；§6.2 指针仍锁 `a71f06a`） |
| 提交 | `03226aa`，显式路径 `git add docs/step1-symbol-inventory.md`，分支 `feature/qunar-list-adapter`，父提交 `55f62c1` |

**diff hunk 位置复核**（确认改动只落在允许范围内）：`@@ -7,2`（文首基线两行）、`@@ -15`（§0 基线说明）、`@@ -25` / `@@ -1321` / `@@ -1756` / `@@ -2398` / `@@ -2761` / `@@ -3154`（6 处「来源 commit」行）、`@@ -280,0 +282,81`（新增 `internal/cdp` 一节）、其余为 4 节代码块内部。**`## 2.` 起（现第 3808 行）无任何 hunk**。

## 4. 供 PM 判断的观察（本单**未改**，仅备查）

1. **§6.3 规则 3 与 §6.2 指针的张力**：§6.3 规则 3 写「§1 的基线若前移，**本节（§6.2）的基线须同步前移**并更新 §6.2 的 sha」。本轮按派工信「§2 起一字不动」**未动** §6.2（其 sha 仍为 `a71f06a`，是 **L4 golden 基准指针**，且派工信明确「L4 golden 基准不变、不重跑」）⇒ 文首 §1 基线（`55f62c1`）与 §6.2 L4 基线（`a71f06a`）**现在是两个不同的指针**。建议 PM 明确「§1 快照基线 ≠ §6.2 L4 golden 基线」并在 §6.3 规则 3 里加一句限定，否则下次读者会以为两处必须同指。**本单不改（超出派工范围）。**
2. **`internal/cdp` 一节已补 ⇒ §1 现覆盖仓库全部 18 个包**（`go list ./internal/...` = 18，与 §1 小节数 **18** 一致）。§5 复现脚本按 `find internal -type d` 枚举目录，**会枚举出 `internal/channel/fliggy`、`internal/channel/qunar` 但不会枚举 `internal/cdp` 之外的任何新包**；本轮后该脚本仍可复现全部 18 节（`internal/cdp` 有 `.go` 文件，命中 `ls "$d"/*.go` 判定）。
3. **`internal/mcpserver` 与 `internal/suggest` 的「来源 commit」行前移**（`109cd34`→`ade1c7b`、`7e499ef`→`4b43523`）系派工信第 2 条的字面要求，**这两节代码块一字未动**（仍逐字节 0 差异）。PM 已明确「同意前移，不用改回」。
4. **裸路径 `go doc -all internal/<pkg>` 对 `internal/coverage` 有坑**，建议 §5 的复现脚本补一行显式提醒（§5 属「§2 起」，本单**未改**）。

## 5. 实际模型调用次数与工具调用次数

| 项 | 次数 | 说明 |
|---|---|---|
| **模型调用** | **约 33 次**（含本次报告落盘；`worker_done` 投递后为 34） | 预算 **≤ 40**，**未超**。含：一次口径问询往返（`orca orchestration ask` + 回复）、四轮逐包 diff 脚本的搭建与三次修错（首次提取脚本的 dict key 判定写错、`mkdir` 缺目录、裸路径/`./` 两种 `go doc` 形式的差异定位） |
| **工具调用** | **约 46 次**（含本次报告落盘；`worker_done` 投递后为 47） | `Bash` 36 次 + `Edit` 2 次 + `Read` 1 次 + `Write` 1 次 + `Skill` 1 次 + `Agent` 0 次；预算 **≤ 60**，**未超** |

> 预算纪律遵守情况：**只跑** `go doc -all`、`git log`、`go list`、`git diff` 这四类定点命令 + 一次 `find` 式枚举；**未通读** PRD / 规格 / `SKILL.md` / 台账全文；**未动**任何 Go 代码；**未读**任何凭证文件；**未发起**任何网络请求。
