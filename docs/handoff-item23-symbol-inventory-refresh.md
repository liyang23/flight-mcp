# 符号清单 §1 刷新：5 个小节与当前 `internal/**` 逐字节对齐（纯文档，零触网）

> 派工：PM（李阳-项目经理）｜item 23
> 工作树：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`（分支 `feature/qunar-list-adapter`）

> **基线说明**：本派工信入库后 HEAD 还会继续前移（PM 的 docs 提交）⇒ **以实际 HEAD 为准**，**不要 rebase / 回退 / stash 别人的提交**；开工先 `git log -1` 看一眼。

## 背景（读这一节就够，不要凭印象重推）

- `docs/step1-symbol-inventory.md` §1「按包分组的导出符号清单」是**测试侧的引用基准**，文首已写明「该一致性只对 2026-12-07 这个时点负责 —— `internal/**` 一旦再动，本文即刻过期」。
- 自上次刷新后，研发侧在 `internal/**` 落了多次改动（解码器、登录判据换锚、含税落点、侧车护栏等）⇒ PM 于 2026-12-07 用 `go doc -all` 与清单代码块**逐字节比对**（17 个包），结果：

| 包 | 清单字节 | `go doc` 字节 | 差异行 | 处理 |
|---|---|---|---|---|
| `internal/apperr` | 8732 | 8791 | 3 | **要刷** |
| `internal/coverage` | 5664 | 7565 | 363 | **要刷** |
| `internal/credential` | 5277 | 7368 | 59 | **要刷** |
| `internal/price` | 9755 | 10722 | 26 | **要刷** |
| `internal/qunarlist` | 3125 | 3915 | 25 | **要刷** |
| 其余 12 个包（含 `internal/mcpserver`，23643 = 23643） | — | — | **0** | **已一致，一个字都别动** |

## 任务（**只改 `docs/step1-symbol-inventory.md` 一个文件**）

1. 把 §1 中**上述五个**小节的**代码块**重刷为当前 `go doc -all <pkg>` 的输出，**逐字节相等**（含空行、含注释、含缩进）。命令形如 `go doc -all internal/coverage`（**在仓库根目录跑**）。
2. 每个小节里的「**来源 commit**」行 ⇒ 更新为**该包当前最后一次改动的 commit**（`git log -1 --format=%h -- internal/<pkg>`）。
3. 文首「**快照基线**」行与 §0 的基线说明 ⇒ 按实际情况更新（基线 commit 指向**当前 HEAD**，并注明「2026-12-07 PM 实测：17 包中 12 包仍一致、5 包已漂移」）。
4. **§2 起的其它章节（口径对照表等）一字不动**；除上述代码块、「来源 commit」行、文首基线行之外，**§1 其它小节也不要动**。
5. ⚠️ 新增导出符号必须出现在对应小节里，例如 `internal/price` 的 `QunarListPriceBasisDocPath` / `ExpectedQunarListPriceBasis` / `QunarListPriceBasisConfirmed`（研发侧 `35c68cd` 含税落点新增）—— 重刷后**逐个确认在位**。

## 自证（必须给，PM 要复核）

- **逐包再比对一次**：对**全部 17 个包**跑 `go doc -all` 与清单代码块比对（PM 的口径：`difflib` unified diff 的**增删行数**，不是相似度）⇒ **必须全部为 0**；
- `git diff --stat` **只显示** `docs/step1-symbol-inventory.md`；
- 确认 **PRD / 规格 / `SKILL.md` / 台账 / Go 代码 / 用例集 / 任何版本号零改动** ⇒ **L4 golden 基准不变、不重跑**（规格仍 v1.11、PRD 仍 v1.14）。

## 硬边界

1. **只改 `docs/step1-symbol-inventory.md`**；**不动** Go 代码、PRD、规格、`SKILL.md`、台账、用例集、任何版本号。
2. **零触网、零登录、零上游请求**；**不读任何凭证文件**（`/tmp/fm-login3/**`、`~/.config/flight-mcp/**` 一律不碰）。
3. 提交用**显式路径** `git add docs/step1-symbol-inventory.md`（**禁 `git add -A`**）。
4. 报告落 `/tmp/fm-item23-symbol-inventory-refresh-report.md`（PM 入库），含**实际用量（模型调用数 / 工具调用数）**。
5. 预算 **≤40 模型调用 / ≤60 工具调用**；超了写进报告并停。
