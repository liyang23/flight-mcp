# 派工 spec —— item 22 第 1 期复核缺陷修复（2×P1 + 2×P2 + 1×P3）

- 派工方：PM（李阳-项目经理）
- 依据：`docs/item22-phase1-review-report.md`（独立复核结论 PASS-with-issues）
- 工作树：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `liyang_wangwu/feature-qunar-list-cdp`（**接着 `ac6038b` 往下做**，不要 rebase、不要改分支名）
- 预算：**模型调用 ≤60**，报告结尾**必须回填实际调用次数**（超 60 要说明原因）

## 0. 硬边界（先读，再动手）

1. **不改四类失败的逐字文案**（`internal/mcpserver/reauth.go:34/36/38/40`、PRD §3.7.3 L522-525、PRD §7.1 L1152-1155）—— 一律不动。
2. **不改** `internal/price/basis.go`（`priceBasis` / `comparable` / 固定文案常量）、**不改** 8 个工具的出参 schema（已授权的两项变更在 `ac6038b` 里已落地，本轮**不再动 schema**）、**不改** PRD §3.2 固定文案。
3. **不删**任何一份 golden 快照（两份都在），只加校验。
4. **不触网、不启动真浏览器、不做人工登录**；单测用假 CDP 服务。
5. **不改** `docs/spec/prd-flight-mcp.md` 以外的非文档代码行为，除了本 spec 明确点名的 `internal/cdp/cdp.go` 与 `internal/mcpserver/golden_tool_schemas_test.go`。
6. **不改** `skills/flight-price-planner/SKILL.md` 里除 §6.4 表那两行以外的内容；**不改** `docs/spec/skill-flight-price-planner.md` 里除 §6.4 那两行、版本号行、变更记录以外的内容。
7. 只改本 spec 点名的文件；**不要**顺手重构、格式化无关文件、不要 `git add -A`（提交时**逐文件显式路径**）。

---

## 任务 A（P1-1）：skill 侧两份文档的两条失败文案回写 —— 逐字对齐 PRD §3.7.3

权威来源 = **PRD §3.7.3 L522 / L524**（已与实现 `internal/mcpserver/reauth.go:34/38` 字符级一致，勿改动 PRD 这两行）。

### A1 `skills/flight-price-planner/SKILL.md` §6.4 表

| 行 | errorType | 表格单元内**当前**文案（→「」） | 要替换成（→「」） |
|---|---|---|---|
| L317 | `browser_unavailable` | 没能拉起本地浏览器，无法完成去哪儿登录。请检查 Chrome 是否可用，或先看其他渠道的结果。 | 没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。 |
| L319 | `login_state_missing` | 去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次。 | 去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。 |

### A2 `docs/spec/skill-flight-price-planner.md` §6.4 表（同样两行）

| 行 | errorType | 同上「当前」文案 | 同上「要替换成」 |
|---|---|---|---|
| L320 | `browser_unavailable` | 同 A1 | 同 A1 |
| L322 | `login_state_missing` | 同 A1 | 同 A1 |

### A3 做法与验收

- 用**脚本做精确字符串替换**（不要手打、不要整行重写）：把表格单元里「」内的那一段旧文案，换成 PRD §3.7.3 对应行「」内的文案；保留「」与「来源」列（原「来源」标注是「PRD §7.1 逐字」，而 §7.1 已与 §3.7.3 逐字一致 ⇒ 标注继续成立，**不改来源列**）。
- 替换后**再跑一次字符级比对**：SKILL.md L317/L319、规格 L320/L322 的「」内文本 vs PRD §3.7.3 L522/L524 ⇒ 必须 **IDENTICAL**（脚本输出比对结果，别只靠眼看）。
- `login_abandoned`、`credential_store_unwritable` 两行**已一致，不许动**。

### A4 规格升版

- `docs/spec/skill-flight-price-planner.md` 版本号行（当前 **v1.7**，在文件前部）改为 **v1.8**。
- 在该文件的变更记录/修订记录区（按文件现有格式；没有就按现有风格补一条）加一条：**v1.8 —— §6.4 两条失败文案对齐 PRD §3.7.3（item 22 第 1 期复核 P1-1）；话术逐字来源以 PRD §3.7.3 为准**。
- **只升这一处版本号**；PRD 的版本号在任务 B 里处理。

---

## 任务 B（P1-2）：PRD 两处正文回写 + 版本号 v1.11

依据 = PM 裁定 ①（`docs/handoff-qunar-list-cdp-phase1.md:9`，已落地于 `ac6038b`）：**四类 CDP 登录失败对 `reauth_channel` 工具自身调用而言是工具级失败 ⇒ `ok=false`、失败体带 `data` 且只装 `coverage`；`InvalidArgument` 仍不带 `data`**。实现侧已把这层区分写进 `internal/mcpserver/reauth.go:6-9` 的注释，PRD 侧要补上。

### B1 `docs/spec/prd-flight-mcp.md:563`（§4.0「失败包络带 `data`（v1.9 新增）」段）

现状（**摘出 `reauth_channel`**）：该段把 `search_airports`（§4.3）、`reauth_channel`（§4.8）、`check_channel_health`（§4.7）并列为「失败体不带 `data`（与 `InvalidArgument` 同形）—— 这三个工具不产出 coverage」。

要改成：
- `reauth_channel`（§4.8）**从「不带 `data`」名单里摘出**；
- 名单里保留 `search_airports`（§4.3）与 `check_channel_health`（§4.7）（这两个**确实不产出 coverage**，结论不变）；
- 补一句说明：`reauth_channel` 的四类 CDP 登录失败按 §3.7.3 为**工具级失败** ⇒ `ok=false`、失败体**带 `data` 且只装 `coverage`**；其 `InvalidArgument` 仍**不带 `data`**。
- 该段原有的两条依据（①§7.1 要求 coverage 在响应体里可观察、②coverage 的家在 §4.1 响应结构里就是 `data.coverage`）**保留**；如需，因为名单缩小，可加半句「`reauth_channel` 产出 coverage（本次渠道尝试的结果），故适用同一条依据②」。

### B2 `docs/spec/prd-flight-mcp.md:527`（§3.7.3「共同要求」段）

现状：「这四类**全部是渠道级失败**，**不得**让整次比价失败；其他渠道的报价必须完整返回；`ok` 仍为 `true`，失败渠道进 `coverage.channelsFailed[]`，原因写在该条目的 `reason` 字段。」

要改成：**保留**「渠道级失败、不得让整次比价失败、其他渠道报价完整返回、失败渠道进 `coverage.channelsFailed[]` + `reason`」这些实质要求，但在 `ok` 那句上补区分（不要把「渠道级」这层意思删掉）：
- **比价场景**（该渠道缺席、其余渠道继续比价）：`ok` 仍为 `true`，失败渠道进 `coverage.channelsFailed[]`；
- **直接调用 `reauth_channel` 工具自身**、且该工具的四类失败发生：属**工具级失败** ⇒ `ok=false`、响应体带 `data` 且只装 `coverage`（口径见 §4.0）；`InvalidArgument` 仍不带 `data`。

### B3 版本号与变更记录

- PRD 版本号行（当前 **v1.10**，文件前部）改为 **v1.11**。
- 变更记录加一条：**v1.11 澄清 ① —— `reauth_channel` 失败体口径落地（工具级失败：`ok=false`、带 `data` 只装 `coverage`；`InvalidArgument` 不带 `data`）；§4.0 L563 与 §3.7.3 L527 两处正文对齐（item 22 第 1 期复核 P1-2）**。
- **AC 子项数仍 111**（不得增删 AC）；**§3.2 固定文案一字不动**；**§7.1 L1152-1155 四行文案一字不动**。

---

## 任务 C（P2-1）：`login_state_missing` 判定不得误分类成 `login_abandoned`

- 位置：`internal/cdp/cdp.go:444-452`（`waitLogin` 里 `sawLoginPage` 判定）、默认登录页 `internal/cdp/cdp.go:45`。
- 问题：当前只有「轮询**观测到过**含 `login` / `passport.qunar.com` 的 URL」之后又落到含 `qunar.com` 的业务页，才判 `login_state_missing`；默认打开的 `https://flight.qunar.com/` **不含 `login`**，若用户跳转快、1 秒轮询没抓到中间那帧 passport 页 ⇒ `sawLoginPage` 恒 false ⇒ 落到超时分支被误判成 `login_abandoned`（`cdp.go:453-455`）。
- 修法（**只改判定，不改文案**）：把「登录页走完」的判据从「观测到过登录页 URL」改为「**当前页 URL 与打开时的初始 URL 不同**且**当前页含 `qunar.com`**」，或把**初始 URL 也纳入 `sawLoginPage` 的起点**。二者择一，**在你的报告里说明选了哪个、为什么**。
- 新增用例：初始 URL **不含** `login`、轮询只返回业务页 ⇒ 结果必须是 **`login_state_missing`**（不是 `login_abandoned`）。
- 现有 `login_abandoned` 用例（`internal/cdp/cdp_test.go:307-317`、`internal/mcpserver/reauth_internal_test.go:282-296`）**必须仍绿**。

---

## 任务 D（P2-2）：两份 golden 快照的一致性校验搬进 `go test`

- 位置：`internal/mcpserver/golden_tool_schemas_test.go`（现 `:109-112` 写、`:116-120` 读**包内那一份** `internal/mcpserver/testdata/golden_tool_schemas.json`），另一份在仓库根 `testdata/golden/golden_tool_schemas.json`（当前两份逐字节相同）。
- 做法：在该测试里**加一条**对两份文件做 sha256 比对的断言（两份不一致 ⇒ 测试红）。**不删任何一份**，不改变现有 golden 的内容与生成逻辑（`-update` 分支仍写两份）。
- `scripts/verify-fixtures.sh:195` 的现有比对**保留**（第二道防线），不删脚本。

---

## 任务 E（P3-1）：profile 目录不得落在仓库内 —— 运行时兜底

- 位置：`internal/config/config.go:93-94`（`FLIGHT_MCP_CHROME_PROFILE_DIR`）、`internal/cdp/cdp.go:183-194`（`makeProfileDir`）。
- 现状：默认 `~/.config/flight-mcp/chrome-profile` 在仓库外 OK，但环境变量可指向任意路径，运行时**无拦截**（单测 `internal/cdp/cdp_test.go:284-286` 只断言默认路径不在仓库内）。
- 做法：在 `makeProfileDir`（或紧邻的入口处）加**运行时断言**：profile 目录**不得位于仓库根之下**（与 `cdp_test.go:284` 同口径），命中即报错失败。补一条用例覆盖「环境变量指向仓库内路径 ⇒ 被拒绝」。
- 仓库根的判定方式：用本项目既有做法（`cdp_test.go:284` 附近怎么判就怎么判），**不要自己发明新路径**。

---

## 不修（已记录，报告里别当缺陷）

- **P3-2**（`pickPort` 探测与 Chrome 实际绑定间的 TOCTOU）：不违反 PRD §3.7.3，**不改**。
- `internal/mcpserver/reauth.go:156-158` 的「四类之外按 `login_abandoned` 兜底」：**不改**。
- `check_channel_health` 的凭证状态回填：**不改**（`ac6038b` 已做，schema 逐字节未变）。

---

## 验收（全部满足才算完成）

1. `go build ./...`、`go vet ./...`、`gofmt -l .` **零输出**。
2. `go test ./... -count=1` **exit 0、0 FAIL**；报告里给：包 ok 列表、顶层 PASS 计数、子用例 PASS 计数、SKIP 数（基线：复核实测 **顶层 PASS 331 / 子用例 158 / 0 FAIL**；本轮会更高，**以实测为准，不许改代码凑数字**），并明确指出任务 C 的新用例与任务 D 的新断言**确实被跑到**（给出用例名）。
3. 四类失败文案**逐字未改**：跑脚本比对 `internal/mcpserver/reauth.go:34/36/38/40` vs PRD §3.7.3 L522-525 ⇒ 4/4 IDENTICAL（把比对脚本输出贴进报告）。
4. `git show --stat` 你的提交：**只含**本 spec 点名的文件（`skills/flight-price-planner/SKILL.md`、`docs/spec/skill-flight-price-planner.md`、`docs/spec/prd-flight-mcp.md`、`internal/cdp/cdp.go`（+ 可能的 `internal/cdp/cdp_test.go`）、`internal/config/config.go`、`internal/mcpserver/golden_tool_schemas_test.go`、新加的测试文件）；**不含** `internal/price/basis.go`、不含任何 schema 文件。
5. `git status --short` 干净（除本次提交内容）；**无任何凭证文件**入库。
6. 报告格式（写成 `docs/item22-phase1-fixes-report.md`，仓库内）：
   ```
   结论：PASS / PASS-with-issues / FAIL
   任务 A–E 逐项：做了什么 ｜ 文件:行 ｜ 验证证据（脚本输出）
   变更清单：文件 ｜ 行 ｜ 改前 → 改后（文档类给逐字前后对照）
   版本号变更：PRD v1.10 → v1.11；规格 v1.7 → v1.8（指针由测试侧同步）
   剩余需 owner 配合的项
   实际模型调用次数（回填，预算 60）
   ```
7. **提交**：两笔（`docs:` 一笔 = 任务 A+B；`fix:` 一笔 = 任务 C+D+E），逐文件显式路径 `git add <路径>`，**禁止 `git add -A`**；提交信息末尾带 `Co-Authored-By: Claude Code <noreply@anthropic.com>`。

## 明确不做

- 不做端到端人工登录、不跑真实上游、不做 `qunar_list` 适配器与 Bella 签名 sidecar（第 2 期，owner 已拍板现在不做）。
- 不合并、不改分支名、不动 `main`、不开 PR。
