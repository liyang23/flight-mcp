# 派工：对外文案「覆盖缺口说明」对齐批次 —— 一次改完 PRD + 规格 + `SKILL.md` + 实现，并修 L4 基准内部矛盾

**背景（事实，不猜）**

1. 只读核对 worker `ctx_618c270ba256`（报告 `/tmp/fm-item23-note-audit/report.md`，300 行、不入库）已确认：**落位与逐字双漂移**。
   - **PRD 唯一字段级规定**：`docs/spec/prd-flight-mcp.md:323`（§3.4：「`coverage.note` 写明『去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高』」）与 `:653`（§4.1 JSON 示例同一句）⇒ **两条都是字段级规定**。
   - **skill 输出层**三处逐字一致、且**都在 L4 基准五节内**：PRD `:1051` / 规格 `:427` / `skills/flight-price-planner/SKILL.md:423`（带句号）。
   - **实现**：`internal/mcpserver/aggregate.go:61` 的常量「去哪儿低价库不覆盖**新机场**，该渠道价格可能偏高」在 `:290-293` 落进 **`data.notes[]`**；而 **`coverage.note` 被 `aggregate.go:617-631` 的「本次比价基于 N 个渠道」占用** ⇒ **PRD 那两条字段级规定，现状一条都没被满足**。
   - 「本次比价基于 N 个渠道」在 PRD **有出处**（`:446` / `:1219`），但**规定给的是 skill 输出层、不是 MCP 字段** ⇒ skill 可从 `coverage.channelsSucceeded` 自算 N，不丢信息。
   - `quotes[].note` 那句（`internal/price/basis.go:49`「去哪儿为航线级聚合参考价，新机场可能偏高」）与 PRD §3.2 / 规格 §3.3 / `SKILL.md` §3.3 / `channel-facts.yaml:854` **五方逐字一致 ⇒ 不是漂移，一个字都别动**。
2. 核对 worker 另外报出**两处必须一并修的同源问题**：
   - **L4 基准五节内部自相矛盾**：规格 `docs/spec/skill-flight-price-planner.md:298`（§6.2）模板「{渠道名} 不覆盖{机场列表}」填出来**带一个空格**，而 §8.1 `:427` / `SKILL.md:423` 的 golden **无空格** ⇒ 两节都在 L4 基准五节内 ⇒ **L4 比对检不出这种矛盾**，必须人工修。
   - **PRD `:323` 同一行自相矛盾**：**偏差列**写「新机场」、**处理列**写「大兴/浦东/天府」⇒ 实现写「新机场」很可能正是照偏差列抄的 ⇒ **PRD 内部要先定权威**。
3. **PM 已裁的形态**（不要再发散）：**「B + C1 合并成一次」** —— 一次性改 PRD + 规格 + `SKILL.md` + 实现，**一次规格升版 + 一次 L4 golden 换基准复跑**（复跑另派独立 worker，你只负责改动 + 逐字对平 + 列出受影响的 L4 判定条目）。

**硬边界**

- **零触网、零登录、零上游请求**；不读任何凭证文件。
- **对外字段集不变**：`coverage.note` 仍是 **string**、`data.notes` 仍是 **数组**；**不新增字段、不删字段、不改字段类型**。
- **不改**：固定文案（除本次这条覆盖缺口说明）/ `priceBasis` / `comparable` / `quotes[].note` 那句 / 用例集（**在仓库外，由测试侧维护，你不要碰**）/ 台账（**PM 单独改**）。
- 只改这 5 类文件：`internal/mcpserver/aggregate.go`、`docs/spec/prd-flight-mcp.md`、`docs/spec/skill-flight-price-planner.md`、`skills/flight-price-planner/SKILL.md`、`docs/step1-symbol-inventory.md`（仅 §6.2 指针表，如需）。
- **提交必须显式路径** `git add <path>` + `git commit -- <path>`，**禁止 `git add -A`**；开工先 `git log -1` **对齐当前父提交**（期间可能有并发 worker 推进 HEAD；不要 rebase、不要回退）。
- 报告落 `/tmp/fm-item23-note-align/report.md`（**不入库**），PM 决定是否入库。

## 改动清单（逐项、逐字；不要自行扩范围）

**A. 实现 `internal/mcpserver/aggregate.go`**
1. `:61` 的覆盖缺口常量**逐字**改为 PRD 处理列原文：「去哪儿低价库不覆盖**大兴/浦东/天府**，该渠道价格可能偏高」。
2. `:617-631` 的 `coverage.note` 生成：**不再写**「本次比价基于 N 个渠道」；改为 —— **有覆盖缺口时**写 A.1 那句逐字，**无覆盖缺口时写空字符串**。「本次比价基于 N 个渠道」**不进 MCP 字段**（它本属 skill 输出层规定；skill 从 `coverage.channelsSucceeded` 自算 N）。
3. **`data.notes[]` 保留**那条覆盖缺口说明（**双写**）—— PRD 将追认该双写。
4. **自查并报告**：`coverage.note` 与 `data.notes` 的类型与字段集没变；`quotes[].note` 那句没动。

**B. PRD `docs/spec/prd-flight-mcp.md`（版本 v1.12 → v1.13）**
1. `:323` 那一行：**偏差列**与**处理列**统一到同一套机场写法（**以处理列「大兴/浦东/天府」为权威**），并把 `coverage.note` 的规定改写成明确规则：「有覆盖缺口时逐字承载该句；无覆盖缺口时为空字符串」。
2. `:653` 的 JSON 示例：`coverage.note` 的**示例值**改对（与新规则一致）。
3. §5.5 / §7.5 若提到该句 ⇒ 同步逐字。
4. **§7.1 行为表「渠道正常但无报价」行的 coverage 列**：写明「**空 = 无失败/跳过条目**（该渠道仍记 `channelsQueried` + `channelsSucceeded`）」—— 这是本轮已裁定的读法（实测一致、实现不动）。
5. **追认 `data.notes` 双写**（写明 `data.notes` 亦承载该说明）。
6. **补一条 AC**：钉住 `coverage.note` 与 `data.notes` 这两个字段的**取值与落位**（现无任何 AC 钉它们 ⇒ 这是本次漂移能复发的机制）。AC 编号按仓库现有续号。
7. §3.2 / §3.4 / §4.1 的**版本号指针**与文档内自述版本同步为 v1.13。

**C. 规格 `docs/spec/skill-flight-price-planner.md`（版本 v1.9 → v1.10）**
1. 抄 PRD 的对应处**逐字同步**（§7.1 表、§8.1 若涉及 `coverage.note`）。
2. **修 §6.2 `:298` 模板的空格**：以 PRD / 规格 §8.1 / `SKILL.md` 三处一致的那一版（**无空格**）为准，把 §6.2 模板改成无空格 ⇒ **消除 L4 基准五节内部矛盾**。
3. 规格版本号与其余文档内的版本指针同步为 v1.10。

**D. `skills/flight-price-planner/SKILL.md`**
- 与规格**逐字一致**（L4 基准就是「`SKILL.md` vs 规格」两两逐字比对）⇒ 凡是你在规格里改到的、且 `SKILL.md` 里有对应逐字内容的，**同步改**。

**E. `docs/step1-symbol-inventory.md`**
- 仅当 §6.2 指针表列了 PRD / 规格版本 ⇒ 同步为 PRD v1.13 / 规格 v1.10；**其余一字不动**。

**F. L4 影响（必做，给实证）**
- 列出：**你改动了 L4 基准五节（§3.1 / §3.3 / §6 / §7.1 / §8）中的哪几节**、**`SKILL.md` 与规格在这五节是否仍逐字一致**（给出你自查的方法与结论）、**哪些 L4 golden 判定条目会受影响**（参照 `docs/l4-golden-report-v1.6.md` 的条目清单逐条点名）。
- **不要**跑完整 L4 golden 复跑（PM 另派独立 worker）⇒ 你只交「受影响条目清单 + 逐字对平结论」。

**G. 测试**
- `gofmt -l .` / `go build ./...` / `go vet ./...` **零输出**；`go test ./... -count=1` **0 FAIL**，报**顶层用例数 + 子用例数**（基线：顶层 391 / 子用例 567）。
- **既有断言一条未删、未改**（只允许新增）；若必须新增断言，写清新增了什么、为什么。

## 做完回我一条

① 逐项对照 A–G 的完成情况（**尤其 B.6 补的 AC 原文**）；② 改动的文件与行 + `git diff --stat`；③ 四条命令输出与用例数；④ **L4 影响实证**（哪几节被触及、`SKILL.md` 与规格是否仍逐字一致、受影响判定条目清单）；⑤ **「对外字段集 / `quotes[].note` / `priceBasis` / `comparable` 未变」的证据**；⑥ **实测调用数**（模型 / 工具）；⑦ 偏离登记与未确证项。
