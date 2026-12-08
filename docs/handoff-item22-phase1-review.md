# 派工 spec —— item 22 第 1 期独立复核（凭证层 + reauth_channel）

- 派工方：PM（李阳-项目经理）｜对象：独立复核 worker（不是原实施 worker）
- 被复核交付：commit `ac6038b`（分支 `liyang_wangwu/feature-qunar-list-cdp`，工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`）
- 预算：**模型调用 ≤60 次**；报告结尾**必须回填实际调用次数**（超 60 须在报告里说明原因）

## 0. 硬边界

1. **只读复核，不改代码**：发现问题**只报不改**（列 `文件:行` + 现象 + 建议），由 PM 另行派工修。
2. **不触网、不启动真浏览器、不做人工登录**；单测用假 CDP 服务即可。
3. **不把整份 PRD 拉进上下文**：用 `grep -n` 定位，只读下面点名的章节与行。PRD 路径 = `docs/spec/prd-flight-mcp.md`（权威版本 **v1.10**）。
4. 交付物：**一份报告文件**（建议 `docs/item22-phase1-review-report.md`，仓库内）+ 最终消息给结论摘要（≤300 字）。
5. 不合并、不改分支、不改 PRD 之外的对外口径。

## 1. 环境准备：干净检出

用 `git archive ac6038b | tar -x -C /tmp/<干净目录>`（或等价方式）得到**不含工作树残留**的检出，在该目录内做第 2 节全部验证；不要在原工作树里跑验证后留下改动。

## 2. 逐项核查（每项给「通过 / 不通过 / 无法判定」+ 证据行号）

### 2.1 构建与测试
- `go build ./...`、`go vet ./...`、`gofmt -l .` **零输出**。
- `go test ./... -count=1`：**exit 0、0 FAIL**。记录：包数 ok 列表、顶层 PASS 计数、子用例 PASS 计数、SKIP 数。
  - 参照基线（item 21 独立复跑实测）：顶层 PASS 311 / 子用例 PASS 154 / 0 FAIL。本批新增了测试，计数**以你实测为准**，**不许改代码去凑任何数字**。
  - 重点确认新增的 `internal/cdp`、`internal/credential`、`internal/mcpserver/reauth_internal_test.go` 三处测试**真的被跑到**（从输出里能看到对应包 ok 与用例名）。

### 2.2 四类失败分支可区分 + 文案逐字
- 工具 `reauth_channel` 必须能区分 4 类：`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`。
- 每类的 **errorType 取值**与**对外文案**，与 PRD **§3.7.3** 的**逐字**一致（不是语义一致）。逐条做字符级比对，列 PRD 行号 ↔ 代码行号。
- 已知历史问题：PRD §7.1 行为表四行文案此前与 §3.7.3 不一致。本批 PRD 已回写对齐 —— 请**独立验证**回写后 §3.7.3 与 §7.1 两处**确实逐字相同**（不要只信 commit message）。

### 2.3 失败体口径
- 依据 PRD **§4.0（v1.9）**：工具级失败体 = `ok=false` + **带 `data`** 且 `data` **只装 `coverage`**；`InvalidArgument` **不带 `data`**。
- 逐个失败分支核对返回体形状：`data` 里除 `coverage` 外**不得有别的键**。

### 2.4 旧凭证不被破坏（C-12）
- **任何**失败分支都**不得清空、不得覆盖**已有的旧凭证文件。找代码证据（写入/删除路径 + 失败分支提前 return 的位置），逐条说明。

### 2.5 凭证面不入库
- `.gitignore` 覆盖 `*.cookie`（C-2）——核实实际条目。
- 干净检出 `git status --short` 干净；仓库内**没有任何**凭证文件（`.cookie` / 凭证目录 / 含明文 JSESSIONID 的文件）。用 grep 扫 `JSESSIONID` 等关键字，报告命中处并判定是否为**真实凭证**（占位/示例值要标出来）。
- 目录 **0700** / 文件 **0600** 权限落实点（代码里有明确的 chmod/mode 设置）。
- 返回与日志**只回显指纹（sha256[:8]）与过期时间**，**不含** cookie 明文或明文片段（grep 输出路径与打印点）。

### 2.6 对外口径一字未改（但要认可已授权的 schema 变更）
- `internal/price/basis.go` **不得**在 `git show ac6038b` 的 diff 内（`priceBasis` / `comparable` / 固定文案常量不动）。
- PRD §3.2 固定文案**逐字未改**。
- 本批**已授权**的 schema 变更两项，请核查是否**只**影响 `reauth_channel` 的失败体与 `coverage` 条目（新增可选 `reason`），且**不改变其它 7 个工具的出参 schema**：
  1. `reauth_channel` 失败体放行 `coverage`（patternProperties）；
  2. `coverage` 失败条目新增可选 `reason`。
  - 两份 golden 快照（`internal/mcpserver/testdata/golden_tool_schemas.json` 与 `testdata/golden/golden_tool_schemas.json`）**都**被同步更新 —— 请判断这两份文件是否**内容重复**（重复维护 = 后续漂移风险），给出结论与建议（不要自行删除）。

### 2.7 PRD 回写合规
- 本批 PRD 回写只应涉及 **§3.7.3 末段（`coverage.notes[]` 错引用 → `channelsFailed[]` + `reason`）** 与 **§7.1 四行文案对齐**；PRD **版本号仍 v1.10**；**AC 子项数仍 111**。核实 diff 之外没有别的 PRD 改动。

### 2.8 skill 引导链路一致（只核对，不改）
- `SKILL.md`（skill 目录，**不在本仓库**，在 Orca 的 skill 位置；若找不到就在报告里写「未找到，已跳过此项」）：§7.2 / SP-15 应描述「skill 引导 → 服务拉起 CDP 浏览器 → 用户在弹出页面登录 → 抓 cookie 存仓库外」。
- 核对其**步骤与失败语义**与本次实现的 4 类失败是否对得上；**不要修改 SKILL.md**。

### 2.9 单测有效性（防自欺）
- 抽查 `internal/cdp/cdp_test.go` 与 `internal/mcpserver/reauth_internal_test.go`：**测试用的是假 CDP 服务**，不启动真浏览器、不触网；至少一条用例覆盖「登录未完成 → `login_abandoned`」与「旧凭证存在 + 新登录失败 → 旧凭证仍完好」。给出用例名与断言行号。

## 3. 报告格式（写进报告文件）

```
结论：PASS / PASS-with-issues / FAIL
逐项结果表：第 2.1–2.9 项 ｜ 通过/不通过/无法判定 ｜ 一句话证据（含 文件:行）
缺陷清单（按严重度）：文件:行 ｜ 现象 ｜ 为什么违反哪条口径 ｜ 建议改法（不改代码）
未能判定/需 owner 配合的项
实际模型调用次数（回填，预算 60）
```

## 4. 明确不做

- 不做端到端人工登录（owner 另行配合）、不跑真实上游、不做 `qunar_list` 适配器与 Bella 签名 sidecar（第 2 期，owner 已拍板现在不做）。
- 不改版本号、不改对外文案、不新增渠道。
