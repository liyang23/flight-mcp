# 派工 spec：刷新符号清单 + 锁 L4 golden 基准（2026-12-06）

## 背景

第三批（`58e38ea`，`internal/mcpserver` 聚合层与出参填充）已落地并已在当前 `main` 上。
`docs/step1-symbol-inventory.md` 的**快照基线还停在 `c500ec7`（第一批验收点）**，其后的代码变更未反映。
台账（`docs/progress-log.md` §6 附近 PM 待办）要求：**L4 golden 开跑前把基准锁死**，
其中包含「第三批落地后再刷一次符号清单」。

本任务是 item 1 第三批收口后的一条尾巴，**纯文档**，不改任何代码。

## 任务

### 1. 刷新 `docs/step1-symbol-inventory.md`

- **基线 commit 改为当前 `main` 的 HEAD**（`git rev-parse HEAD`；开工时读一次，写进文档）。
  如果第三批之后还有别的代码提交，以 HEAD 为准，并在文档里注明基线 sha。
- §1 的 `go doc -all ./internal/<包>` **原始输出**要重生成：逐包跑 `go doc -all ./internal/<pkg>`，
  把输出原样贴进去（不要手工整理、不要改写措辞）。
- 每个包标注「该包非测试文件的最近改动 commit」：`git log -1 --format=%h -- <pkg 目录>`（限定非测试文件）。
- 结构体字段一并列出（`go doc -all` 本身带字段，保持原样）。
- 保留文档既有结构（§1..§5）与既有说明段落，只更新「快照基线」「刷新时间」和实际变动的部分。

### 2. 锁 L4 golden 基准

新增小节（放在符号清单文档内，或写进 `docs/l4-golden-baseline.md`，二选一，PM 偏好前者并注明理由）：

- **L4 golden 基准 = `docs/spec/skill-flight-price-planner.md`（规格）的 §3.1 / §3.3 / §6 / §7.1 / §8 五节**；
- **`skills/flight-price-planner/SKILL.md` 是实现物，不是基准**；
- PRD `docs/spec/prd-flight-mcp.md`（当前 v1.9）**只在规格那五节直接引用 PRD 逐字文案时**作为第二来源参与三方对照；
- 记录基准建立时的：PRD 版本号、规格版本号、基线 commit sha（用 `grep -n` 从两份文档头部取实际版本号，不要凭印象写）。

### 3. 只读范围与禁改清单

- **允许改**：只有 `docs/step1-symbol-inventory.md`，以及可选的新文件 `docs/l4-golden-baseline.md`。
- **禁止改**：`skills/flight-price-planner/SKILL.md`、`docs/spec/**`、`reference/**`、`internal/**`、`cmd/**`、
  `docs/progress-log.md`、`docs/fliggy-price-basis.md`、`docs/unverified-items.md`。
- **禁止** `git add -A`；提交用**显式路径**。
- 不发起任何网络请求；不跑全量 `go test`（本任务不涉及其行为，只需要 `go doc`）。
- 不删除、不移动任何文件。
- **同一工作区另有并行执行者**（L4 golden 比对 worker）：提交一律用**显式路径**、禁止 `git add -A`，各自只提自己的文件。
  若提交时报 `index.lock` 冲突，等 10 秒重试一次（最多 3 次），不要用 `git add -A` 绕开。

## 验收

1. `docs/step1-symbol-inventory.md` 的基线 sha = 开工时的 HEAD，`go doc` 段与现场输出一致（贴任一包的输出抽查即可）。
2. 每包的「最近改动 commit」是真实 `git log` 结果。
3. L4 golden 基准那几行（基准来源、实现物、PRD 参与条件、版本号、sha）齐全且与文件实际内容相符。
4. 只提交了允许改的文件（`git show --stat HEAD` 自查）。
5. 回信给出：基线 sha、刷新的包数、新增/修改了哪些小节、提交 sha。

## 回信格式

≤200 字。结论先行。给提交 sha。
