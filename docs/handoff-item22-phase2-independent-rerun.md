# 派工 spec —— item 22 第 1 期修复后独立复跑（第二轮）

- 派工方：PM（李阳-项目经理）｜对象：**独立复跑 worker**（不是上一轮的修复 worker）
- 复跑对象：分支 `liyang_wangwu/feature-qunar-list-cdp` 的 **HEAD**（含 `b88d64e` docs 修复 + `a1c005a` 代码修复 + PM 的指针修复提交），工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`
- 预算：**模型调用 ≤60**，报告结尾**必须回填实际调用次数**（超 60 要说明原因）

## 0. 硬边界

1. **只读复跑，不改任何被复核文件**：发现问题只报不改（`文件:行` + 现象 + 建议），由 PM 另行派工修。
2. **不触网、不启动真浏览器、不做人工登录**。
3. **不要把整份 PRD / 规格拉进上下文**：用 `grep -n` 定位，只读下面点名的行。
4. 本轮**唯一允许写入**的仓库文件 = 你的报告 `docs/item22-phase2-independent-rerun.md`。
5. 不得合并、不得改分支名、不得动 `main`、不得开 PR。

## 1. 干净检出

```bash
cd /Users/liyang129/orca/workspaces/flight-mcp/sandperch
git rev-parse liyang_wangwu/feature-qunar-list-cdp     # 记下 commit id，写进报告
git archive <该 commit> | tar -x -C /tmp/<你的干净目录>
```
**全部验证在该干净目录内做**；不要在共享工作树里跑验证后留下改动。

## 2. 逐项核查（每项给「通过 / 不通过 / 无法判定」+ 证据行号）

### 2.1 构建与测试
- `go build ./...`、`go vet ./...`、`gofmt -l .` **零输出**。
- `go test ./... -count=1`：**exit 0、0 FAIL**。报告给：包 ok 列表、顶层 PASS 计数、子用例 PASS 计数、SKIP 数。
  - 参照基线（上一轮修复 worker 实测）：顶层 PASS **336** / 子用例 PASS **158** / 0 FAIL / 0 SKIP。以你实测为准，**不许改代码凑数字**。
- 确认下列新用例**确实被跑到**（给出用例名与所在包）：`TestRunLoginStateMissingWithoutLoginPageFrame`、`TestRunLoginAbandonedWhenPageNeverLeft`、`TestMakeProfileDirRejectsRepoInternalPath`、`TestProfileDirFromEnvInsideRepoIsRejected`、`TestGoldenToolSchemasTwoCopiesIdentical`。

### 2.2 四方逐字比对（20 项）
用**脚本**逐条比对并把输出贴进报告（不要靠眼看）：
- PRD `docs/spec/prd-flight-mcp.md` **§3.7.3** 四条失败文案 ↔
- PRD **§7.1** 对应四条 ↔
- 规格 `docs/spec/skill-flight-price-planner.md` **§6.4** 表四条 ↔
- `skills/flight-price-planner/SKILL.md` **§6.4** 表四条 ↔
- 实现 `internal/mcpserver/reauth.go` 的四条文案常量（`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`）
⇒ 期望 **20 项全 IDENTICAL**。任一非 IDENTICAL 即不通过，给出差异字符位置。

### 2.3 L4 golden 复跑（**基准换规格 v1.8**）
- 基准 = **规格 v1.8** 五节：`§3.1` / `§3.3` / `§6` / `§7.1` / `§8`，共 **36 条判定**。
- 报「一致 / 不一致 / 未找到」三个数（上一轮 v1.7 是 一致 35 / 不一致 0 / 未找到 1；**未找到 1 是 D-03（规格 §3.1 独有内部说明句），维持不追**）。
- **用户可见输出层必须字节级一致**：`§3.3` note 列 / `§6` 话术 / `§7.1` 行为表 / `§8` 两个 golden 输出块 —— 对照历史报告 `docs/l4-golden-report-v1.7.md`。
- 与 v1.7 的差异只应来自 §6.4 那两行文案对齐 ⇒ 若出现**其它**差异，视为不通过并逐条列出。

### 2.4 指针核对（四处）
| 位置 | 期望 |
|---|---|
| `skills/flight-price-planner/SKILL.md` §0 权威表 | PRD **v1.11** / 规格 **v1.8** |
| `docs/spec/skill-flight-price-planner.md`「与 PRD 的分工」 | PRD **v1.11** |
| 用例集（**仓库外、只读**：`/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`）头部指针 | 期望 PRD v1.11 / 规格 v1.8 / 用例集 v4.26 —— **若测试侧尚未同步，如实记「待同步」并把实际值写出来，不判失败、不代改** |
| 台账 `docs/progress-log.md` | **PM 待办**，只记录现状，不改 |

### 2.5 三个修复点（任务 C / D / E）的闭环核对
- **任务 C**（`internal/cdp/cdp.go` 登录判定）：新判据在代码里落地；新用例在**旧判据下确实红**、现判据下绿（可用「临时把判据改回旧写法→跑该用例→确认红→改回」的方式自证，但**必须把文件恢复原状并确认 `git status` 干净**）；`login_abandoned` 既有用例仍绿。
- **任务 D**（`internal/mcpserver/golden_tool_schemas_test.go`）：两份 golden 快照 sha256 比对断言存在；**人为把其中一份改坏后该断言确实红**，随后恢复原状并确认 `git status` 干净；**两份文件都还在**（都没被删）。
- **任务 E**（`internal/cdp/cdp.go` `makeProfileDir` 兜底）：profile 目录落在仓库根之下时被拒；环境变量指向仓库内路径时被拒；默认路径（仓库外）仍可用。

### 2.6 对外口径未变
- `internal/price/basis.go` **不得**出现在 `b88d64e` 与 `a1c005a` 的 diff 里（`priceBasis` / `comparable` / 固定文案常量不动）。
- PRD **§3.2 固定文案**、**§7.1 四行文案**、**四类失败文案** 在这两笔里**一字未改**（用 `git show` 逐 hunk 看）。
- 8 个工具的出参 schema **未再变**（这两笔不含 schema 文件；`ac6038b` 里已授权的两项变更保持原样）。

### 2.7 既有失败（非本轮引入，只确认不修）
- `scripts/verify-fixtures.sh` 报 **1 项既有失败**（飞猪 `search_two_flights` 夹具）—— 在干净检出上**复跑一次**确认它**同样失败**（即与本轮无关）；如实报告，不修。

## 3. 报告格式（写到 `docs/item22-phase2-independent-rerun.md`）

```
结论：PASS / PASS-with-issues / FAIL
复跑对象 commit id（git rev-parse 实际值）
逐项结果表：2.1–2.7 ｜ 通过/不通过/无法判定 ｜ 一句话证据（含 文件:行）
逐字比对输出（20 项表格）
L4 golden 判定表（36 条：一致/不一致/未找到）+ 用户可见输出层字节级 diff 结论
指针核对表（含用例集与台账的实际值）
缺陷清单（按严重度）：文件:行 ｜ 现象 ｜ 违反哪条口径 ｜ 建议改法（不改代码）
未能判定 / 需 owner 配合的项
实际模型调用次数（回填，预算 60）
```

## 4. 明确不做

- 不做端到端人工登录、不跑真实上游、不做 `qunar_list` 适配器与 Bella 签名 sidecar（第 2 期，owner 已拍板现在不做）。
- 不改版本号、不改对外文案、不新增渠道、不删任何 golden 快照。
