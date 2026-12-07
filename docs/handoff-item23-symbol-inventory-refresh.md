# 符号清单 §1 刷新：4 个漂移小节重刷 + 1 个缺失小节补齐（纯文档，零触网）

> 派工：PM（李阳-项目经理）｜item 23
> 工作树：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`（分支 `feature/qunar-list-adapter`）

> ⚠️ **本文件已由 PM 两次更正**（worker 回报口径问询后，PM 独立复核并裁定；权威口径另见 PM 的编排回复 `msg_6ab4673ff584` 与 `msg_52ed764dbaf2` 之后那条回复）：
> ① 初版把 `internal/coverage` 误列为漂移包 —— 那是**度量用了裸路径形式的假象**（裸路径 `go doc` 会**丢掉整段包注释**）；
> ② 二次更正又把「清单只覆盖 15 个包、缺 3 个」写进本文 —— **也错**（PM 数节用的正则 `[a-z0-9]+` 不含 `/`，把 `internal/channel/fliggy`、`internal/channel/qunar` 两节漏掉了）⇒ **清单 §1 实有 17 个小节、只缺 `internal/cdp` 一个**。
> **以更正后的本文与那两条回复为准。**
> **基线说明**：本派工信入库后 HEAD 还会继续前移（PM 的 docs 提交）⇒ **以实际 HEAD 为准**，**不要 rebase / 回退 / stash 别人的提交**；开工先 `git log -1` 看一眼。

## 背景（读这一节就够，不要凭印象重推）

- `docs/step1-symbol-inventory.md` §1「按包分组的导出符号清单」是**测试侧的引用基准**，文首已写明「该一致性只对 2026-12-07 这个时点负责 —— `internal/**` 一旦再动，本文即刻过期」。
- 自上次刷新后，研发侧在 `internal/**` 落了多次改动（解码器、登录判据换锚、含税落点、侧车护栏等）⇒ PM 于 2026-12-07 用 `go doc -all ./internal/<pkg>` 与清单代码块**逐字节比对**，并对**两种 `go doc` 形式**各跑一遍：

| 包 | 清单（HEAD 版） | `go doc -all ./internal/<pkg>` | 差异行 | 处理 |
|---|---|---|---|---|
| `internal/apperr` | 8732B | 8791B | 12 | **要刷** |
| `internal/credential` | 5277B | 7368B | 82 | **要刷** |
| `internal/price` | 9755B | 10722B | 49 | **要刷** |
| `internal/qunarlist` | 3125B | 3915B | 32 | **要刷** |
| `internal/coverage` | 8897B | 8897B | **0** | **已一致，一个字都别动**（裸路径形式才差 374 行：那条路径会**丢掉整段包注释**，是度量假象，不是漂移） |
| 其余 12 个已有小节（含 `internal/mcpserver`、`internal/channel/fliggy`、`internal/channel/qunar`） | — | — | **0** | **已一致，一个字都别动** |

- **清单 §1 实有 17 个小节，仓库 `go list ./internal/...` 有 18 个包** ⇒ 缺 **`internal/cdp`** 一个（`go doc -all ./internal/cdp` = 74 行 / 3263B、含整段包注释与 4 个导出符号 ⇒ 非空）⇒ **本轮补建这 1 节**，刷完 **18 节全 0 差异**。

## 口径裁定（PM，2026-12-07）

1. **`go doc` 形式统一用带 `./` 的**：`go doc -all ./internal/<pkg>`（在仓库根目录跑）—— 文档 §5 自己的复现脚本写的就是这个形式；裸路径形式对 `internal/coverage` 会**丢掉整段包注释**。
2. **「来源 commit」行口径**：`git log -1 --format=%h -- internal/<pkg> ':!*_test.go'`（**排除测试文件**）—— 与 §5 明写口径、也与该行标签「该包非测试文件的最近改动」的字面含义一致；否则 `internal/coverage` / `internal/httpx` 会指向只改过测试文件的提交。
3. **指针前移不算实质改动**：按上述口径，`internal/mcpserver`（`109cd34` → `ade1c7b`）与 `internal/suggest`（`7e499ef` → `4b43523`）两行的「来源 commit」会前移，**代码块一字不动** ⇒ **同意前移**（那是本派工信第 2 条的字面要求；保留旧值 = 留一条错误指针，而符号清单要消除的正是这类漂移）。

## 任务（**只改 `docs/step1-symbol-inventory.md` 一个文件**）

1. 把 §1 中 **apperr / credential / price / qunarlist** 四节的**代码块**重刷为 `go doc -all ./internal/<pkg>` 的输出，**逐字节相等**（含空行、含注释、含缩进）。
2. 每个小节的「**来源 commit**」行 ⇒ 更新为 `git log -1 --format=%h -- internal/<pkg> ':!*_test.go'` 的值（`internal/qunarlist` 应为 `5eeddd2`，不是只加过测试文件的 `90c184d`）。
3. **补 1 个缺失小节**：`internal/cdp` —— 格式与现有节完全一致（标题 `### \`internal/cdp\`` + 带 `./` 形式的 `go doc -all` 输出代码块 + 「来源 commit」行按上述口径）。**若输出为空 ⇒ 不新建小节，在报告里说明。**
4. 文首「**快照基线**」行与 §0 的基线说明 ⇒ 按实际情况更新（基线 commit 指向**你本次提交时的实际 HEAD**，并注明「2026-12-07 PM 实测：18 包逐字节一致」）。
5. **§2 起的其它章节（口径对照表等）一字不动**；除上述代码块、「来源 commit」行、文首基线行与新增小节之外，**§1 其它小节也不要动**。
6. ⚠️ 新增导出符号必须出现在对应小节里，例如 `internal/price` 的 `QunarListPriceBasisDocPath` / `ExpectedQunarListPriceBasis` / `QunarListPriceBasisConfirmed`（研发侧 `35c68cd` 含税落点新增）—— 重刷后**逐个确认在位**。

## 自证（必须给，PM 要复核）

- **逐包再比对一次**：对**全部 18 个包**跑 `go doc -all ./internal/<pkg>` 与清单代码块比对（PM 的口径：`difflib` unified diff 的**增删行数**，不是相似度）⇒ **必须全部为 0**；
- `git diff --stat` **只显示** `docs/step1-symbol-inventory.md`；
- 确认 **PRD / 规格 / `SKILL.md` / 台账 / Go 代码 / 用例集 / 任何版本号零改动** ⇒ **L4 golden 基准不变、不重跑**（规格仍 v1.11、PRD 仍 v1.14；§6.2 的 L4 golden 指针仍锁 `a71f06a`）。

## 硬边界

1. **只改 `docs/step1-symbol-inventory.md`**；**不动** Go 代码、PRD、规格、`SKILL.md`、台账、用例集、任何版本号。
2. **零触网、零登录、零上游请求**；**不读任何凭证文件**（`/tmp/fm-login3/**`、`~/.config/flight-mcp/**` 一律不碰）。
3. 提交用**显式路径** `git add docs/step1-symbol-inventory.md`（**禁 `git add -A`**）。
4. 报告落 `/tmp/fm-item23-symbol-inventory-refresh-report.md`（PM 入库），含**实际用量（模型调用数 / 工具调用数）**。
5. 预算 **≤40 模型调用 / ≤60 工具调用**；超了写进报告并停。
