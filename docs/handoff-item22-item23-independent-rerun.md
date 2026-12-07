# 派工：域判定修复的**独立复跑**（item 22 + item 23）

**性质**：只读复跑（**除报告文件外不许改任何东西**）。目的是独立验证 `285f344` + `ca4272c` 两笔提交在**干净检出**下成立。

## 步骤

1. **干净检出**（**不要**在 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch` 里跑 —— 那里有别的 worker 在写）：
   `git clone /Users/liyang129/orca/workspaces/flight-mcp/sandperch /tmp/fm-rerun-<你的短标识>` → `cd` 进去 → `git checkout ca4272c`（若该 sha 不存在，`git log --oneline -10` 找同名的两笔提交并说明差异）。
2. 在**干净检出**里跑，逐条给结论：
   - `gofmt -l .` ⇒ 期望零输出；
   - `go build ./...` ⇒ 期望零输出；
   - `go vet ./...` ⇒ 期望零输出；
   - `go test ./... -count=1` ⇒ 期望 **0 FAIL**；**报告顶层用例数与子用例数**（不要只报「0 FAIL」）。
3. **逐字核对四类失败文案**：把 PRD v1.12 `docs/spec/prd-flight-mcp.md` §3.7.3 的四类失败（`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`）的 `errorType` 与逐字文案，与实现里的对应文案**逐字比对**（用 `grep -n` 定位实现里的实际字符串，别凭印象）⇒ 结论「一致 / 不一致（给出行号与差异）」。
4. **对外字段集未变**：`git diff b9e79d4..ca4272c -- internal/mcpserver/` ⇒ 期望**零变化**（`tools.go` / `types.go` 的对外字段与类型一字未改）；有变化就立刻报我。
5. **L4 golden 基准是否受影响**：
   - 用 `git diff --stat b9e79d4..ca4272c -- docs/spec/skill-flight-price-planner.md skills/flight-price-planner/SKILL.md` 证明本次对这两份文件**只改了版本指针行**（PRD v1.11 → v1.12）；
   - 结论：**规格版本仍 v1.9 ⇒ L4 golden 基准（规格 §3.1 / §3.3 / §6 / §7.1 / §8 五节）未变 ⇒ 不需要重跑**。请**核实这个结论成立**（若 diff 里出现了五节中任一节的实质变化 ⇒ 结论推翻，立刻报我）。
   - 若仓库里有现成的 golden 比对脚本/工具，**跑一遍**并给结论；跑不了就写明「无现成工具，未跑」+ 为什么不必跑。
6. **域判定三处共用同一套口径**：核对 `internal/credential/domain.go` 的 `DomainInScope` / `DomainCoversHost` 是否被 `internal/credential`、`internal/cdp`、`internal/qunarlist` **三处都调用**（`grep -n` 实证），并确认 `internal/qunarlist` 里**没有第二份**域判定实现。
7. **符号清单 §1 的已知漂移**：本次 `internal/credential` 新增了导出符号（`QunarRootDomain` / `DomainInScope` / `DomainCoversHost`），`docs/step1-symbol-inventory.md` §1 相对当前实现已不完整 ⇒ **只需确认这条事实成立**（并给 `go doc -all internal/credential` 与 §1 的差异条目清单，**只列名字**），**本轮不要改符号清单**（PM 另派）。

## 硬边界

- **只改一个文件**：`/tmp/fm-rerun-<你的短标识>/docs/handoff-item22-item23-independent-rerun-report.md`（**报告先落 /tmp，不要入库**；PM 负责入库）。
- **不碰** `sandperch` 工作树的任何文件（那里有别的 worker 在写）、不改任何实现文件、不提交。
- **不打印任何 cookie 值 / `Bella` / `pre` 的明文或片段**。
- 本轮**不触网、不登录**。
- **回填实际模型调用数与工具调用数**（不得估算）。

## 做完立刻回我一条消息

包含：① 干净检出的路径与 commit sha；② 四条命令的逐条结论 + 顶层/子用例数；③ 四类失败文案逐字比对结论；④ 对外字段集 diff 结论；⑤ L4 基准结论（是否需要重跑 + 依据）；⑥ 域判定三处共用的实证行号；⑦ 符号清单 §1 差异条目（只列名字）；⑧ 实际调用数；⑨ 未确证项 / 偏离登记。
