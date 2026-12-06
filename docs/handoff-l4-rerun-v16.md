# 派工 spec：L4 golden 复跑（对规格 v1.6）+ 收口在途未提交改动（item 2）

> 口径：PRD v1.9（`66f61f4` + `a1b7013`/`d9a5d48`）为唯一权威；skill 规格 v1.6（`582b5b3`）为 skill 侧唯一权威。
> 上一轮 L4 报告 `docs/l4-golden-report.md`（基准=规格 v1.5 五节）⇒ 本轮基准换成 **v1.6**。

## 一、先处理在途未提交改动（不要用 `git add -A`）

工作树里有两份**别人**的在途改动，先查归属再动（`git log -1 --format='%an %ad'` + 文件 mtime）：

| 文件 | mtime | 疑似归属 | 处置 |
|---|---|---|---|
| `skills/flight-price-planner/SKILL.md` | 12-06 18:17 | 10 项裁定落地（把规格 v1.5 指针改 v1.6 + 三处对齐） | 逐条比对 `docs/spec/skill-flight-price-planner.md` v1.6，**一致**才按显式路径提交；不一致先改到一致再提交，并在报告里点出改了什么 |
| `internal/mcpserver/envelope_guard_l0_test.go` | 12-06 17:53 | 测试侧自写的**外部包络层守门用例**（701 行，断 PRD 逐字契约） | 先跑 `go test ./internal/mcpserver/...`：**绿** ⇒ 按显式路径提交（commit message 注明来自测试侧）；**红** ⇒ **不要提交**，只回报 `--- FAIL` 行 |

提交时逐个 `git add <显式路径>` + `git commit`，**禁止 `git add -A` / `git add .`**。

## 二、L4 golden 复跑（主任务）

方法照上一轮报告 `docs/l4-golden-report.md`（只字对齐、逐条判定），基准换成 **规格 v1.6**：

1. 裁定清单 `docs/l4-golden-decisions-needed.md` 的 10 项 **逐条核对**是否已在 SKILL.md 落地；没落地的列出来（**不要自行改口径**）。
2. 逐条比对 **SKILL.md ↔ 规格 v1.6 五节**，产出新报告 `docs/l4-golden-report-v1.6.md`：
   - 判定三档：**一致 / 不一致 / 未找到**；总数与上一轮（36 条）口径一致，便于对比。
   - **用户可见输出层必须逐字一致**才算过：§3.3 note 列、§6 话术、§7.1 行为表、§8 两个 golden 块。出处标注/注解/标题层的差异要**单独列出**，不得与输出层差异混算。
3. 报告只写结论 + 差异清单（每条给「SKILL.md 行号 → 规格行号 → 差异摘要」），**不贴整段正文**。

## 三、验收命令（跑的人贴原始输出；只留 FAIL 行）

```sh
cd /Users/liyang129/code/flight-mcp
go test ./internal/mcpserver/... ./internal/price/... ./internal/coverage/... 2>&1 | tail -20
```

> **不跑全量 `go test ./...`**（收口才跑一次）。本轮不触网、不读真实凭证。

## 四、纪律（硬要求）

- 提交一律用显式路径；`git add -A` 一律不用。
- `Read` 带 `offset`/`limit`；`grep -n -m 20`；看 diff 用 `git show --stat`；**不整篇读长文件进上下文**。
- **不改**：`docs/spec/**`、PRD、`internal/**` 实现、`reference/**`、`docs/progress-log.md` —— 口径改动一律回 PM，不自行改。
- **不改口径**：`priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`；`internal/price/basis.go` 常量表与 `docs/fliggy-price-basis.md`「## 结论」段一行不动（V2 未授权）。

## 五、预算与回报

- **【预算】≤60 次模型调用，输出 ≤1500 字**；上下文 >90k 或轮次 >60 ⇒ **停下来回报**，不要自行扩范围。
- 交付物落库后给 sha 列表。
- **回一行结论即可**：sha + L4 判定统计（一致/不一致/未找到 各几条）+ 是否全部绿。
