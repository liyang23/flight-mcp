# 独立复跑（第 5 轮段 2 之后，**零触网**）：实现基线自证 + 对外契约未变

> 派工：PM（李阳-项目经理）｜item 23
> 基线 commit：**`b181d6a`**（= 第 5 轮段 2 真机跑的**同一个实现基线**；其后 `89b1911` / `784077e` 是**纯 docs** 提交，`git diff --name-only b181d6a 784077e -- '*.go' '*.js' '*.json' '*.yaml' '*.sh'` 输出为空）
> 工作树：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`

## 背景

> **基线说明**：本派工信入库后 HEAD 还会继续前移（PM 的 docs 提交）⇒ **以实际 HEAD 为准**，**不要 rebase / 回退 / stash 别人的提交**；但**干净检出一律用 `b181d6a`**（真机跑的同一实现）。

- 段 2 真机跑通后，仓库的 Go 实现被研发侧多次改动（解码器、登录判据、含税落点钩子、侧车护栏），**最后一次独立全量复跑还停在第 3 轮基线** `784d7fb`。
- item 23 的验收条件之一是「对外字段集 / 固定文案 / `priceBasis` / `comparable` 未改，`go build` + `go vet` + `gofmt` 零输出，`go test ./...` 0 FAIL」⇒ 需要一次**独立的、零触网**的自证。

## 任务（**全程零触网、零登录、零上游请求**）

1. **干净检出**：用 `git archive b181d6a | tar -x -C /tmp/<你的目录>` 解到**仓库外**的临时目录，**不要动共享工作树**（同工作树另有写入者）。所有命令在该临时目录里跑。
2. **工具链零输出**：`gofmt -l .` 零输出；`go build ./...` 零输出；`go vet ./...` 零输出。
3. **全量测试**：`go test ./... -count=1` **0 FAIL**；报告里给**顶层用例数 / 子用例数 / 包数**（**口径订正（PM 2026-12-07，worker 回报后更正）**：第 3 轮基线 = **顶层 391 + 子用例 176 = 合计 567** —— **567 是合计数、不是子用例数**；本轮实数 = **顶层 421 + 子用例 206 = 合计 627**（15 包）⇒ 差额 **+30 / +30 / +60**）。
4. **对外契约未变**（逐条给结论 + 行号）：
   - `internal/mcpserver` 的**出参结构 / 字段集**未变（与 `784d7fb` 比对：若 `internal/mcpserver` 有 diff，逐处说明是否触及对外字段；**不得**只看「文件名变了」就下结论）。
   - `internal/price/basis.go` 的**常量表与固定文案**未变。
   - **四类失败逐字文案**（`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`）与 PRD §3.7.3 **逐字一致**（脚本比较，字节级）。
5. **口径自证**（与段 2 实测对得上）：
   - `comparable` 的公式只由 `priceBasis` 推出（`internal/price/basis.go`）⇒ `qunar_list`（flight_detail + `tax_unknown`）⇒ `comparable=false`；`qunar_lowprice`（route_min）⇒ **恒 false** ⇒ **首批三渠道全部不可比 ⇒ `price.Cheapest` 结构性恒 `null`**、`cheapestAny` 与逐渠道升序列表照常出。**核对代码路径是否确实如此**，给出行号。
6. **L4 基准是否受影响**：列出 `784d7fb..b181d6a` 之间改动的**全部文件**，判定是否触及 规格 §3.1 / §3.3 / §6 / §7.1 / §8 五节或 `SKILL.md` ⇒ **若未触及 ⇒ 不需要重跑 L4**（给依据即可，**本轮不跑 L4**）。

## 硬边界

1. **零触网、零登录、零上游请求**；**不读任何凭证文件**（`/tmp/fm-login3/**` 与 `~/.config/flight-mcp/**` 一律不碰）。
2. **不改共享工作树的任何文件**（**只读它**用于 `git archive` / `git diff`）；产出全部落在 `/tmp`。
3. 报告落 `/tmp/fm-item23-independent-rerun-r5-report.md`（PM 入库），含**实际用量（模型调用数 / 工具调用数）**。
4. 预算 **≤40 模型调用 / ≤60 工具调用**；超了写进报告并停。
