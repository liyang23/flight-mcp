# item 22 第 1 期修复后 —— 独立复跑报告（第二轮）

- 报告日期：2026-12-06
- 复跑人：独立复跑 worker（**不是**上一轮的修复 worker）
- 派工方：PM（李阳-项目经理）
- 复跑对象：`liyang_wangwu/feature-qunar-list-cdp` 的 HEAD

## 结论：**PASS**

**复跑对象 commit id：`197fc6d75aef66f71b7791fc7711c3dc3fbf914b`**（`git rev-parse liyang_wangwu/feature-qunar-list-cdp` 实测值；与 `git rev-parse HEAD` 相同）

- `git log --oneline -6`（复跑时）：`197fc6d` → `a1c005a` → `b88d64e` → `f1fc8cb` → `722063a` → `ac6038b`
- **2.1–2.7 七项全部通过**，无阻塞缺陷。
- 缺陷清单只有 1 条 **P3（不阻塞）**（台账指针未同步，PM 自有 todo），另有 4 条**观察项**（非本轮引入 / 范围外）。
- 全程**只读复跑**：未改任何被复核文件。唯一写入 = 本报告。

---

## 0. 复跑方法与环境

### 0.1 干净检出（两处，用于两种目的）

| 目录 | 构造方式 | 用途 |
|---|---|---|
| `/tmp/item22-rerun-1796568214` | `git archive 197fc6d \| tar -x -C <dir>`（**无 `.git`**，按派工 §1） | 2.1 / 2.2 / 2.3 / 2.4 / 2.6 / 2.7 的全部验证 |
| `/tmp/item22-mut-19349`（**已删除**） | `git worktree add --detach <dir> 197fc6d` | 2.5 的**变异自证**（需要 `git status` 判定「恢复原状」） |

> 2.5 的派工要求「必须把文件恢复原状并确认 `git status` 干净」——`git archive` 抽出的目录没有 `.git`、无法执行 `git status`，故另开一个 **detached worktree** 做变异自证；该 worktree 在复跑结束后已 `git worktree remove --force` 删除，**共享仓库的 worktree 列表已复原**（现为 `main` / `fix/p1-skill-drift` / 本分支三项，无残留）。

### 0.2 硬边界遵守情况

| 边界 | 遵守 |
|---|---|
| 只读复跑，不改被复核文件 | ✅ 变异只在临时 detached worktree 内做，每次都 `git checkout --` 还原并复核 `git status` 为空 |
| 不触网 / 不启真浏览器 / 不人工登录 | ✅ 全程离线；`go test` 全离线（测试注入假实现）；`scripts/verify-fixtures.sh` 只读本地文件（逐行读过脚本，确认无网络调用、无归档目录引用） |
| 不把整份 PRD / 规格拉进上下文 | ✅ 一律 `grep -n` / `sed -n` 定点读取 |
| 唯一可写文件 = 本报告 | ✅ 共享工作树除本报告外零改动（`git status --porcelain` 空） |
| 不合并 / 不改分支名 / 不动 main / 不开 PR | ✅ 全部未做 |
| 不读 `flight-mcp-archive/` | ✅ 未引用、未读取 |

---

## 1. 逐项结果表（2.1–2.7）

| # | 项 | 判定 | 证据（文件:行 / 实测输出） |
|---|---|---|---|
| 2.1 | 构建与测试 | **通过** | `go build ./...` / `go vet ./...` / `gofmt -l .` **三者零输出**；`go test ./... -count=1` **exit 0、0 FAIL**；13 包 ok / 4 包无测试文件；顶层 PASS **336**、子用例 PASS **158**、FAIL 0、SKIP 0（与上一轮修复 worker 基线 **完全一致**，未改任何代码凑数字）；5 个新用例全部实测 PASS（见 §1.1） |
| 2.2 | 四方逐字比对（20 项） | **通过** | 脚本比对 **20/20 IDENTICAL，DIFF 0**（见 §2） |
| 2.3 | L4 golden 复跑（基准 = 规格 v1.8） | **通过** | 36 条判定：**一致 35 / 不一致 0 / 未找到 1**（未找到 1 = D-03，与 v1.7 同，维持不追）；用户可见输出层**字节级 diff 全空**；与 v1.7 的差异**只来自 §6.4 那两行**（见 §3） |
| 2.4 | 指针核对（四处） | **通过** | SKILL.md §0 = PRD **v1.11** / 规格 **v1.8**（`skills/flight-price-planner/SKILL.md:14-15`）；规格「与 PRD 的分工」= PRD **v1.11**（`docs/spec/skill-flight-price-planner.md:22`）；用例集 = **v4.26，已同步**（PRD v1.11 / 规格 v1.8，见 §4）；台账 = **PM 待办，本轮未同步**（实际值见 §4，仅记录不判失败、不代改） |
| 2.5 | 三个修复点（C/D/E）闭环 | **通过** | C/D/E 三项均做「变异 → 断言变红 → 还原 → 断言变绿」自证；每次还原后 `git status --porcelain` **为空**；见 §5 |
| 2.6 | 对外口径未变 | **通过** | `internal/price/basis.go` **未出现在** `b88d64e` / `a1c005a` / `197fc6d` 任一 diff 中；PRD §3.2 固定文案、§7.1 四行文案、四类失败文案**在这两笔里一字未改**（逐 hunk 核对）；8 个工具出参 schema **未再变**；见 §6 |
| 2.7 | 既有失败（确认不修） | **通过** | `scripts/verify-fixtures.sh` 在干净检出上复跑：**通过 27 / 跳过 0 / 失败 1**，失败项 = `internal/channel/fliggy/testdata/search_two_flights.json 与源用例 search_two_flights 内容不一致` —— **与上一轮同一项、同一条**，与本轮无关；**未修** |

### 1.1 五个新用例「确实被跑到」的实测证据

| 用例名 | 所在包 | 源码位置 | `go test -v` 实测 |
|---|---|---|---|
| `TestRunLoginStateMissingWithoutLoginPageFrame` | `internal/cdp` | `internal/cdp/cdp_test.go:323` | `--- PASS: TestRunLoginStateMissingWithoutLoginPageFrame (0.02s)` |
| `TestRunLoginAbandonedWhenPageNeverLeft` | `internal/cdp` | `internal/cdp/cdp_test.go:338` | `--- PASS: TestRunLoginAbandonedWhenPageNeverLeft (0.31s)` |
| `TestMakeProfileDirRejectsRepoInternalPath` | `internal/cdp` | `internal/cdp/cdp_test.go:353` | `--- PASS: TestMakeProfileDirRejectsRepoInternalPath (0.00s)` |
| `TestProfileDirFromEnvInsideRepoIsRejected` | `internal/cdp` | `internal/cdp/cdp_test.go:362` | `--- PASS: TestProfileDirFromEnvInsideRepoIsRejected (0.00s)` |
| `TestGoldenToolSchemasTwoCopiesIdentical` | `internal/mcpserver` | `internal/mcpserver/golden_tool_schemas_test.go:152` | `--- PASS: TestGoldenToolSchemasTwoCopiesIdentical (0.00s)` |

### 1.2 2.1 的完整实测输出

```
$ go build ./...        # 零输出
$ go vet ./...          # 零输出
$ gofmt -l .            # 零输出
$ go test ./... -count=1
EXIT=0
?   flight-mcp/cmd/flightmcp          [no test files]
?   flight-mcp/internal/channelid      [no test files]
?   flight-mcp/internal/channelset     [no test files]
?   flight-mcp/internal/config         [no test files]
ok  flight-mcp/internal/apperr         0.517s
ok  flight-mcp/internal/cdp            3.174s
ok  flight-mcp/internal/channel        0.835s
ok  flight-mcp/internal/channel/fliggy 1.806s
ok  flight-mcp/internal/channel/qunar  2.888s
ok  flight-mcp/internal/coverage       3.219s
ok  flight-mcp/internal/credential     3.831s
ok  flight-mcp/internal/geo            4.137s
ok  flight-mcp/internal/httpx          4.881s
ok  flight-mcp/internal/mcpserver      35.507s
ok  flight-mcp/internal/price          4.834s
ok  flight-mcp/internal/redact         5.037s
ok  flight-mcp/internal/suggest        4.366s
```

| 指标 | 实测 | 上一轮基线 | 差异 |
|---|---|---|---|
| 包 ok | **13** | — | — |
| 包无测试文件 | 4 | — | — |
| 顶层 PASS | **336** | 336 | **0** |
| 子用例 PASS | **158** | 158 | **0** |
| FAIL | **0** | 0 | 0 |
| SKIP | **0** | 0 | 0 |
| exit code | **0** | 0 | 0 |

> 注：`internal/credential` 现在有测试（`ac6038b` 引入），故「有测试的包」比 v1.7 报告的 11 个多；本轮基线以派工给的 **336 / 158** 为准，实测**完全吻合**。

---

## 2. 逐字比对输出（20 项，脚本实测）

**脚本**：内容锚点定位（非肉眼比对），逐条取「五方文案」互相比对，基线取 PRD §3.7.3。

```
文案(errorType)                  来源               行号        判定         字符数
------------------------------------------------------------------------------------
browser_unavailable            PRD §3.7.3       L524      IDENTICAL  51
browser_unavailable            PRD §7.1         L1154     IDENTICAL  51
browser_unavailable            规格 §6.4        L321      IDENTICAL  51
browser_unavailable            SKILL.md §6.4    L317      IDENTICAL  51
browser_unavailable            reauth.go 常量     L34       IDENTICAL  51
------------------------------------------------------------------------------------
login_abandoned                PRD §3.7.3       L525      IDENTICAL  37
login_abandoned                PRD §7.1         L1155     IDENTICAL  37
login_abandoned                规格 §6.4        L322      IDENTICAL  37
login_abandoned                SKILL.md §6.4    L318      IDENTICAL  37
login_abandoned                reauth.go 常量     L36       IDENTICAL  37
------------------------------------------------------------------------------------
login_state_missing            PRD §3.7.3       L526      IDENTICAL  63
login_state_missing            PRD §7.1         L1156     IDENTICAL  63
login_state_missing            规格 §6.4        L323      IDENTICAL  63
login_state_missing            SKILL.md §6.4    L319      IDENTICAL  63
login_state_missing            reauth.go 常量     L38       IDENTICAL  63
------------------------------------------------------------------------------------
credential_store_unwritable    PRD §3.7.3       L527      IDENTICAL  81
credential_store_unwritable    PRD §7.1         L1157     IDENTICAL  81
credential_store_unwritable    规格 §6.4        L324      IDENTICAL  81
credential_store_unwritable    SKILL.md §6.4    L320      IDENTICAL  81
credential_store_unwritable    reauth.go 常量     L40       IDENTICAL  81
------------------------------------------------------------------------------------

### 汇总：IDENTICAL 20 / 20，DIFF 0
VERDICT: ALL-IDENTICAL
```

**四条文案全文（基线 = PRD §3.7.3，四方字符数一致）**

| errorType | 文案 | 长度 |
|---|---|---|
| `browser_unavailable` | 没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。 | 51 |
| `login_abandoned` | 去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。 | 37 |
| `login_state_missing` | 去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。 | 63 |
| `credential_store_unwritable` | 登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。 | 81 |

**来源定位（行号取自复跑对象 `197fc6d` 的干净检出）**

| 来源 | 位置 | 提取方式 |
|---|---|---|
| PRD §3.7.3 | `docs/spec/prd-flight-mcp.md:524-527` | 表格第 4 列「用户可见文案（照抄）」，`「…」` 内正文 |
| PRD §7.1 | `docs/spec/prd-flight-mcp.md:1154-1157` | 降级矩阵末列「用户可见提示」，`「…」` 内正文 |
| 规格 §6.4 | `docs/spec/skill-flight-price-planner.md:321-324` | 表第 2 列「话术」，`「…」` 内正文 |
| SKILL.md §6.4 | `skills/flight-price-planner/SKILL.md:317-320` | 表第 2 列「话术」，`「…」` 内正文 |
| 实现 | `internal/mcpserver/reauth.go:34,36,38,40` | 常量 `msgBrowserUnavailable` / `msgLoginAbandoned` / `msgLoginStateMissing` / `msgCredentialStoreUnwritable` |

> 「差异字符位置」不适用 —— **无任何非 IDENTICAL 项**。

---

## 3. L4 golden 判定表（36 条，基准 = 规格 v1.8）

### 3.1 逐条判定

| 编号 | 章节 | 判定 | 规格位置 | SKILL.md 位置 | 说明 |
|---|---|---|---|---|---|
| D-01 | §3.1 | 一致 | 规格 L119-123 | SKILL L115-119 | 四段结构代码块逐字相同（4 段标题 + 占位说明，字符级） |
| D-02 | §3.1 | 一致 | 规格 L120-122 | SKILL L116-118 | 「再加…两列——PRD §7.5 要求…」两边同形 |
| D-03 | §3.1 | **未在 SKILL.md 找到对应** | 规格 L126 | — | 规格 §3.1 独有内部说明句（+1 行空行）；SKILL.md 未抄。**维持不追**（沿用 v1.7 裁定） |
| D-04 | §3.1 | 一致 | 规格 L128-135 | SKILL L122-129 | 格式细则表头 + 4 行规定字符级相同 |
| D-05 | §3.3 | 一致 | 规格 L163-169 | SKILL L157-163 | 固定映射表整表逐字相同（含 `fliggy_intl_calendar` 的「（延后（不在首批））」标注） |
| D-06 | §3.3 | 一致 | 规格 L165-169 | SKILL L159-163 | note 列 5/5 逐字一致（字节级 diff 为空） |
| D-07 | §3.3 | 一致 | PRD L262-266 | SKILL L159-163 | PRD v1.11 → 规格 v1.8 → SKILL.md 三方 note 字符级相同（5/5） |
| D-08 | §3.3 | 一致 | 规格 L171 | SKILL L165 | 三条硬规则全文一致（含 F-6） |
| D-09 | §6 | 一致 | 规格 L274 | SKILL L270 | 「逐字 / 自撰」分流规则一致 |
| D-10 | §6.1 | 一致 | 规格 L278-284 | SKILL L274-280 | §6.1 表 5/5 话术正文一致 |
| D-11 | §6.1 | 一致 | 规格 L283 | SKILL L279 | 两边同为不含 TC 用例号 |
| D-12 | §6.2 | 一致 | 规格 L288-297 | SKILL L284-293 | §6.2 表 8/8 话术正文一致 |
| D-13 | §6.2 | 一致 | 规格 §6.2 五行 | SKILL §6.2 五行 | 五项「PRD 逐字」三方对正：渠道缺席 规格L290/SKILL L286/PRD L437；价格时效 规格L292/SKILL L288/PRD L1036；价格波动 规格L294/SKILL L290/PRD L1134；用了缓存 规格L295/SKILL L291/PRD L80；起飞时间提示 规格L296/SKILL L292/PRD L1132 |
| D-14 | §6.2 | 一致 | 规格 L291 | SKILL L287 | 「日期未覆盖」逐字一致 |
| D-15 | §6.3 | 一致 | 规格 L301-306 | SKILL L297-302 | §6.3 表 4/4 话术正文一致 |
| D-16 | §6.3 | 一致 | 规格 L306 | SKILL L302 | 两边同为「PRD §5.5 逐字」 |
| D-17 | §6.3 | 一致 | 规格 L308 | SKILL L304 | 模板句使用条件补注逐字相同（其后各加 2 行「预置口径」限定，两边同形） |
| D-18 | §6.4 | 一致 | 规格 L312 | SKILL L308 | 小节标题「（§7.2 用）」两边同形 |
| D-19 | §6.4 | 一致 | 规格 L314-324 | SKILL L310-320 | §6.4 表 9/9 话术正文一致（含本轮 §6.4 两行文案已对齐 PRD） |
| D-20 | §6.4 | 一致 | 规格 L316 | SKILL L312 | 两边同为「，PRD §7.1 只给缺席说明」 |
| D-21 | §6.5 | 一致 | 规格 L328-339 | SKILL L324-335 | §6.5 表 10/10 话术正文一致 |
| D-22 | §6.5 | 一致 | PRD L1147 / L1150 | 规格 L332 / SKILL L328 | PRD §7.1 两行（HTTP 403 / 人机验证）与规格、SKILL.md 三方现形同形：「XX 渠道触发风控，本次未取到」 |
| D-23 | §6.6 | 一致 | 规格 L343-349 | SKILL L339-345 | §6.6 表 5/5 话术正文一致 |
| D-24 | §6.6 | 一致 | 规格 L349 | SKILL L345 | 话术列与来源列两边同形 |
| D-25 | §6.6 | 一致 | 规格 L346 | SKILL L342 | 标签「PRD §5.5 同义」；单位固定「分钟」 |
| D-26 | §7.1 | 一致 | 规格 L357-371 | SKILL L353-367 | §7.1 行为表整行逐字一致（表头 + 13 行 × 5 列） |
| D-27 | §7.1 | 一致 | 规格 L367 | SKILL L363 | 「§6.4 对应四行（PRD 逐字）」两边同形 |
| D-28 | §7.1 | 一致 | 规格 L373 | SKILL L369 | 表下注全文一致 |
| D-29 | §8 | 一致 | 规格 L396-398 | SKILL L393-395 | §8 前言 + 示例编号口径段逐字一致 |
| D-30 | §8.1 | 一致 | 规格 L402 | SKILL L399 | 场景行逐字一致 |
| D-31 | §8.1 | 一致 | 规格 L406-426 | SKILL L403-423 | **主基准①**：§8.1 golden 输出块字节级 diff 为空（21 行） |
| D-32 | §8.1 | 一致 | 规格 L428 | SKILL L425 | 注解段两边同形（F-1..F-8 / §3.4 / §6.1 逐字一致） |
| D-33 | §8.1 | 一致 | 规格 L430 | SKILL L427 | 刻意让 `cheapestAny` 更低 —— 注解全文一致 |
| D-34 | §8.2 | 一致 | 规格 L434 | SKILL L431 | 场景行逐字一致（含「预置口径、不触发」尾注） |
| D-35 | §8.2 | 一致 | 规格 L438-462 | SKILL L435-459 | **主基准②**：§8.2 golden 输出块字节级 diff 为空（25 行） |
| D-36 | §8.2 | 一致 | 规格 L464 | SKILL L461 | 注解段两边同形（含 F-8 / §5.4 关键依据） |

> 另有 5 条**拆分辅助行**（D-14b「用了缓存」、D-14c「起飞时间提示」、D-25b「顺序调整提醒」、D-30b「工具返回」、D-34b「工具返回」）—— 均**一致**，与上表主编号一一对应，不重复计入 36 条。

**汇总：一致 35 / 不一致 0 / 未找到 1（表格合计 36）** —— 与上一轮（v1.7）**完全相同**（v1.7 = 一致 35 / 不一致 0 / 未找到 1），未找到那 1 条仍是 **D-03**。

### 3.2 整节字节级 diff（脚本实测）

```
### §3.1   规格 L117-136   SKILL.md L113-130   diff 非空（2 处增删）
   @@ -8,4 +8,2 @@
     ```
    -
    -与 PRD §5.5 的结构一致（测试侧 TC-AC9-1 / TC-AC12-5 按这四段断言；TC-AC9-1 只要求 ≥ 方案/总价/差价/总时长/中转 5 列，本规格是它的超集）。

### §3.3   规格 L162-172   SKILL.md L156-166   diff 为空（字节级一致）
### §6     规格 L273-352   SKILL.md L269-348   diff 为空（字节级一致）
### §7.1   规格 L356-374   SKILL.md L352-370   diff 为空（字节级一致）
### §8     规格 L395-467   SKILL.md L392-464   diff 为空（字节级一致）
```

**§3.1 的唯一差异 = D-03**（规格多 1 个空行 + 1 句内部说明），**其余四节整节 diff 全空**。

### 3.3 用户可见输出层 —— 字节级 diff 结论

| 层 | 块 | 结果 |
|---|---|---|
| §3.3 `note` 列 | 5 行数据行（规格 L165-169 / SKILL L159-163） | **逐字一致，5/5** |
| §6 话术 | 六张表第 2 列，规格 47 条 / SKILL 47 条 | **逐字一致，47/47** |
| §7.1 行为表 | 表头 + 13 行 × 5 列（规格 L357-371 / SKILL L353-367） | **整行逐字一致** |
| §8 golden 输出块 ① | 规格 L406-426（21 行） / SKILL L403-423（21 行） | **字节级一致** |
| §8 golden 输出块 ② | 规格 L438-462（25 行） / SKILL L435-459（25 行） | **字节级一致** |

**总判定：用户可见输出层全部字节级一致，0 差异。**

### 3.4 与 v1.7 的差异 —— 只有 §6.4 那两行

对 v1.7 基准（规格 v1.7 = commit `c945c8e`、SKILL.md 同 commit）做 `diff -u`，实测：

**规格 v1.7 → v1.8**（全文 diff，除下述外无任何内容变化）：

1. 文档版本行 `v1.7` → `v1.8`；变更记录加 1 行（v1.8 条目）；
2. 「与 PRD 的分工」段 PRD 指针 `v1.10` → `v1.11`；
3. **§6.4 表内 2 行文案**：
   - `browser_unavailable`：旧「请检查 Chrome 是否可用，或先看其他渠道的结果。」→ 新「请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。」
   - `login_state_missing`：旧「…可以再试一次。」→ 新「…可以再试一次，或先看其他渠道的结果。」
   - `login_abandoned` / `credential_store_unwritable` 两行**逐字未动**；来源列**未动**。

**SKILL.md v1.7 → 当前**：同样的 **§6.4 两行** + §0 权威表指针（PRD v1.10→v1.11、规格 v1.7→v1.8）。

⇒ **两侧同改、逐字相同 ⇒ 基准侧与实现侧的对应关系未变；本轮相对 v1.7 的差异「只来自 §6.4 那两行文案对齐」，未出现其它差异。**

---

## 4. 指针核对表

| 位置 | 期望 | 实测 | 判定 |
|---|---|---|---|
| `skills/flight-price-planner/SKILL.md` §0 权威表 | PRD **v1.11** / 规格 **v1.8** | L14 = 「PRD，当前 **v1.11**」；L15 = 「规格，当前 **v1.8**」 | ✅ **通过** |
| `docs/spec/skill-flight-price-planner.md`「与 PRD 的分工」 | PRD **v1.11** | L22 = 「`docs/spec/prd-flight-mcp.md`（**v1.11**）」；另 L3 文档版本 = **v1.8** | ✅ **通过** |
| 用例集（仓库外、只读）`/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md` | PRD v1.11 / 规格 v1.8 / 用例集 v4.26 | 第 3 行 = 「版本：**v4.26**」；第 4 行状态行 = 「✅ PRD v1.11 已定稿（`b88d64e`）… 基准指针已切到 v1.11」；第 7 行 = 「skill 规格…（**v1.8**，commit `b88d64e`）」；第 9 行权威指针行 = 「**PRD v1.11 / skill 规格 v1.8（已入库）**」；第 21 行 = 「④ §1 指针行 → **PRD v1.11 / 规格 v1.8 / `SKILL.md` = `197fc6d`**」 | ✅ **已同步，无「待同步」** |
| 台账 `docs/progress-log.md` | PM 待办，只记录现状 | **未同步**：L35 = 「规格 **v1.7** / PRD **v1.10**」；L37 基准链止于 **PRD v1.10 / 规格 v1.7**；L27 owner 审核入口更旧（PRD v1.8 / 规格 v1.5） | ⏳ **PM 待办**（本轮未改、不代改） |

> 用例集第 6 行「规格来源」仍写「老四-产品 **PRD v1.10**，commit `c945c8e`」并在其后列出版本链 —— 属**历史链描述**，第 9 行的权威指针行已是 PRD v1.11 / 规格 v1.8 ⇒ **不判为指针失同步**，仅作观察项记录（§7 观察 2）。

---

## 5. 三个修复点（C / D / E）的闭环核对

全部在 detached worktree `/tmp/item22-mut-19349`（`git worktree add --detach … 197fc6d`）内做，**每次变异后都还原并确认 `git status --porcelain` 为空**。

### 5.1 任务 C —— `internal/cdp/cdp.go` 登录判定（P2-1）

**新判据落地**：`internal/cdp/cdp.go:481-551`（`waitLogin`）
- `internal/cdp/cdp.go:521-531`：`case strings.Contains(pageURL, "qunar.com")` 分支内，`sawLoginPage || (initialURL != "" && !sameURL(pageURL, initialURL))` ⇒ `login_state_missing`；否则记 `initialURL`。
- `internal/cdp/cdp.go:550-553`：新增 `sameURL(a, b)`（忽略末尾斜杠）。
- 登录页 URL 优先判定（`isLoginURL`，`cdp.go:544-548`）⇒ 「一直停在登录页」不会被误判。

**自证：新用例在旧判据下确实红**（把 `cdp.go:521-531` 改回旧写法 `case sawLoginPage && strings.Contains(pageURL, "qunar.com"):`）：

```
=== RUN   TestRunLoginStateMissingWithoutLoginPageFrame
    cdp_test.go:329: 应当是 login_state_missing，实际 = op=cdp.login class=login_required 等待人工登录超时（300ms 无活动）
--- FAIL: TestRunLoginStateMissingWithoutLoginPageFrame (0.31s)
FAIL	flight-mcp/internal/cdp	1.548s
```

⇒ 旧判据下**确实误判成 `login_abandoned`**（P2-1 的原始缺陷被该用例精确捕获）。

**还原后**（`git checkout -- internal/cdp/cdp.go`；`git status --porcelain` 空）：

```
--- PASS: TestRunLoginAbandoned (0.31s)
--- PASS: TestRunLoginStateMissingWithoutLoginPageFrame (0.03s)
--- PASS: TestRunLoginAbandonedWhenPageNeverLeft (0.31s)
ok  	flight-mcp/internal/cdp	1.089s
```

⇒ `login_abandoned` **既有用例仍绿**（`cdp_test.go:308` `TestRunLoginAbandoned`），两条新用例也绿。

### 5.2 任务 D —— `internal/mcpserver/golden_tool_schemas_test.go` 双份 golden 校验（P2-2）

**断言存在**：`internal/mcpserver/golden_tool_schemas_test.go:152-168` —— 读两份快照各算 `sha256.Sum256`，不等即 `t.Fatalf`。

**自证：人为把其中一份改坏后该断言确实红**（改坏 root 副本 `testdata/golden/golden_tool_schemas.json`，加 1 个空格）：

```
改坏前：25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f  internal/mcpserver/testdata/golden_tool_schemas.json
        25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f  testdata/golden/golden_tool_schemas.json
改坏后：25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f  internal/mcpserver/testdata/golden_tool_schemas.json
        033e668332c3ca7d67bc9386cfb6dcb9524afbe87018b2a89b03f2ab0235816d  testdata/golden/golden_tool_schemas.json

=== RUN   TestGoldenToolSchemasTwoCopiesIdentical
    golden_tool_schemas_test.go:164: 两份 golden 快照不一致：…
--- FAIL: TestGoldenToolSchemasTwoCopiesIdentical (0.00s)
FAIL	flight-mcp/internal/mcpserver	0.431s
```

**还原后**（`git checkout -- testdata/golden/golden_tool_schemas.json`；`git status --porcelain` 空）：

```
--- PASS: TestGoldenToolSchemas (0.03s)
--- PASS: TestGoldenToolSchemasTwoCopiesIdentical (0.00s)
ok  	flight-mcp/internal/mcpserver	0.294s
```

**两份文件都还在（都没被删）**：

```
-rw-r--r--  117769  internal/mcpserver/testdata/golden_tool_schemas.json
-rw-r--r--  117769  testdata/golden/golden_tool_schemas.json
（两份 sha256 均为 25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f）
```

### 5.3 任务 E —— `internal/cdp/cdp.go` `makeProfileDir` 兜底（P3-1）

**落地位置**：`internal/cdp/cdp.go:184-256`
- `cdp.go:194-200`：`filepath.Abs` + `insideRepo(abs)` 命中即 `fmt.Errorf("profile 目录不得落在仓库内：%s", abs)`；
- `cdp.go:225-241`：`moduleRoot()`（`runtime.Caller(0)` 取 `internal/cdp` 上两级，再校验 `go.mod` 含 `module flight-mcp`；取不到时回落到「从 cwd 向上找 go.mod」）；
- `cdp.go:243-256`：`isModuleRoot` / `insideRepo`（仓库根本身也算在内）；
- 错误分类：调用点 `cdp.go:117-119` 包成 `cdpErr(apperr.ErrBrowserUnavailable, "建临时 profile 失败：%v", err)` ⇒ 对外仍是 **`browser_unavailable`**，用户可见文案仍走 `reauth.go:34` 的 `msgBrowserUnavailable`（**逐字文案未动**）。

**三条判定实测**：

| 判定 | 用例 / 证据 | 结果 |
|---|---|---|
| profile 目录落在仓库根之下 ⇒ 被拒 | `TestMakeProfileDirRejectsRepoInternalPath`（`cdp_test.go:353`） | ✅ **PASS** |
| 环境变量指向仓库内路径 ⇒ 被拒 | `TestProfileDirFromEnvInsideRepoIsRejected`（`cdp_test.go:362`，`FLIGHT_MCP_CHROME_PROFILE_DIR` → 仓库内路径） | ✅ **PASS** |
| 默认路径（仓库外）仍可用 | 默认 `ChromeProfileDir` = `~/.config/flight-mcp/chrome-profile`（`internal/config/config.go:68,73`，`base` = home 下 `.config/flight-mcp` ⇒ 仓库外）；且以 `t.TempDir()`（`/var/folders/…`，仓库外）为父目录的既有用例全绿：`TestRunLoginAbandoned` / `TestRunLoginStateMissingWithoutLoginPageFrame` / `TestRunLoginAbandonedWhenPageNeverLeft` / `TestRunBrowserUnavailableWhenLaunchFails` **全部 PASS** ⇒ `makeProfileDir` 对仓库外父目录**照常建临时 profile**（若被拒，这些用例会拿到 `browser_unavailable` 而不是各自期望的错误） | ✅ **PASS** |

### 5.4 还原后的完整性确认

在变异还原之后，detached worktree 内重跑全量：

```
go build ./... && go vet ./... && gofmt -l . && go test ./... -count=1   → EXIT=0（13 包 ok / 0 FAIL）
git status --porcelain                                                    → （空 = 干净）
```

---

## 6. 对外口径未变（2.6）

### 6.1 `internal/price/basis.go` 未被触碰

```
$ git show --name-only --format="" b88d64e | grep -c "internal/price/basis.go"   → 0
$ git show --name-only --format="" a1c005a | grep -c "internal/price/basis.go"   → 0
$ git show --name-only --format="" 197fc6d | grep -c "internal/price/basis.go"   → 0
```

⇒ `priceBasis` / `comparable` / 固定文案常量**未动**。

### 6.2 `b88d64e` 的 PRD 改动逐 hunk 核对

```
$ git show b88d64e --unified=0 -- docs/spec/prd-flight-mcp.md | grep -E "^@@"
@@ -3,2 +3,2 @@        ← 文档版本行 v1.10 → v1.11 + 日期行
@@ -95,0 +96,2 @@     ← 变更记录新增「v1.11 澄清 ①」一段
@@ -527 +529 @@        ← §3.7.3「共同要求」段（补「比价场景 vs 直接调用 reauth_channel 工具自身」的 ok 区分）
@@ -563 +565 @@        ← §4.0「失败包络带 data」段（把 reauth_channel 从「不带 data」名单摘出、单列说明）
```

**四个 hunk 之外 PRD 一个字未动** ⇒

| 口径 | 位置 | 是否被这两笔改动 |
|---|---|---|
| PRD §3.2 固定文案表（`note` 等） | `docs/spec/prd-flight-mcp.md:260-266` | ❌ **未改**（不在任何 hunk 内） |
| PRD §7.1 四行文案（四个 CDP 行） | `docs/spec/prd-flight-mcp.md:1154-1157` | ❌ **未改**（§7.1 整节不在任何 hunk 内） |
| PRD §3.7.3 四条失败文案 | `docs/spec/prd-flight-mcp.md:524-527` | ❌ **未改**（该 hunk 只动 L529 的「共同要求」**段**，不在表内） |
| 规格 §6.4 其它两行（`login_abandoned` / `credential_store_unwritable`） | `docs/spec/skill-flight-price-planner.md:322,324` | ❌ **未改**（该 hunk 只动 2 行） |
| SKILL.md §6.4 其它两行 | `skills/flight-price-planner/SKILL.md:318,320` | ❌ **未改** |

### 6.3 8 个工具的出参 schema 未再变

```
$ git show --name-only --format="" b88d64e a1c005a | sort -u
docs/item22-phase1-fixes-report.md
docs/spec/prd-flight-mcp.md
docs/spec/skill-flight-price-planner.md
internal/cdp/cdp.go
internal/cdp/cdp_test.go
internal/mcpserver/golden_tool_schemas_test.go
skills/flight-price-planner/SKILL.md
```

⇒ **两笔都不含任何 schema 快照文件**（`golden_tool_schemas_test.go` 是**测试文件**，非 schema 本体）。

快照文件的历史与现状：

```
$ git log --oneline -- internal/mcpserver/testdata/golden_tool_schemas.json testdata/golden/golden_tool_schemas.json
ac6038b feat(reauth): 第 1 期 —— 凭证层 + reauth_channel 落地（CDP 登录取凭证）
58e38ea feat: 第三批失败包络（解法 A）+ 超时判据按「无渠道结论」重判 + 出参 schema golden 快照

$ git diff --stat ac6038b..HEAD -- '*golden*.json'
（空 = 未动）
```

⇒ `ac6038b` 里已授权的两项变更（`coverage` 的 `patternProperties` 破例 + `reason` 字段）**保持原样**，其后**没有任何一笔再动过 schema**。

两份快照当前 sha256 **完全相同**：`25edf3dd1ae6fb17766a489e59e947f20cedba0362b53f0eb1b0f076d3b90b2f`（两份都在，均 117769 字节）。

---

## 7. 缺陷清单

### 7.1 阻塞 / 需修 —— **无**

### 7.2 非阻塞（本轮只记录，不改）

| 严重度 | 位置 | 现象 | 违反哪条口径 | 建议改法（不改代码） |
|---|---|---|---|---|
| **P3** | `docs/progress-log.md:35`、`:37`、`:27` | 台账基准链仍指向 **PRD v1.10 / 规格 v1.7**；L27 owner 审核入口更旧（PRD v1.8 / 规格 v1.5） | 派工 2.4「台账 = PM 待办，只记录现状，不改」—— **本轮按边界未改**，非实现缺陷 | PM 在刷指针的那笔里把 L27 / L35 / L37 三处一起切到 PRD v1.11 / 规格 v1.8（与用例集 v4.26 已同步的状态对齐） |

### 7.3 观察项（不判缺陷）

| # | 观察 | 说明 |
|---|---|---|
| 1 | **D-03 仍未找到**（规格 §3.1 独有内部说明句，规格 L126） | 与 v1.7 同一项，**维持不追**（v1.7 报告 §四 已裁定）。层级：说明性文字层，**不影响用户可见输出与判定语义**。 |
| 2 | 用例集第 6 行「规格来源」仍写「PRD **v1.10**，commit `c945c8e`」 | 该行是**版本链历史描述**；第 9 行权威指针行已是 PRD v1.11 / 规格 v1.8 ⇒ **不判指针失同步**。若测试侧想彻底无歧义，可把该行主指针改成 v1.11（**测试侧文件，本轮不代改**）。 |
| 3 | `docs/l4-golden-report-v1.7.md` **不在复跑分支上** | 它在 `main` 与 `liyang_wangwu/feat-reauth-channel-credential` 上（commit `938ca60`）。本轮从 `main` 的 git 对象**只读取出**作对照（`git show main:docs/l4-golden-report-v1.7.md`），**未修改**。⇒ 该报告在分支合并进 main 前，**复跑分支内不可得**。 |
| 4 | 规格 §3.4 有一处「规格有、SKILL.md 无」 | 规格 L180 多一个后缀「（测试侧 TC-AC9-9 ②）」。**不在本轮五节比对范围内**（§3.4 不在 §3.1/§3.3/§6/§7.1/§8 内），且 v1.7 就存在、**非本轮引入**。仅记录。 |
| 5 | `makeProfileDir` 的仓库根判定依赖 `go.mod` 里的 `module flight-mcp` | `isModuleRoot`（`cdp.go:243-250`）按模块名判定。若将来模块名变更，该兜底会静默失效（`runtime.Caller` 取不到路径时回落到 cwd 向上找 go.mod）。当前实现正确；**本轮不改**。 |
| 6 | 合并到 `main` 后需再核一次指针 | 用例集 L1367 已预告：「**main 上 PRD 仍标 v1.10、规格仍标 v1.7，合并后需再核一次指针**」。本轮复跑对象是分支，未涉及 main。 |

---

## 8. 未能判定 / 需 owner 或他人配合的项

| 项 | 状态 | 原因 / 需要谁 |
|---|---|---|
| 端到端人工登录、真浏览器拉起、真实上游请求 | **本轮明确不做** | 派工 §4 明确排除；且派工 §0.2 禁止触网 / 启真浏览器 / 人工登录。`internal/cdp` 的登录流程在本轮**只以注入假实现的方式**验证（不启动真 Chrome）。 |
| `qunar_list` 适配器与 Bella 签名 sidecar（第 2 期） | **本轮明确不做** | owner 已拍板第 2 期现在不做。 |
| 用例集 §1.2.4 / §6 📌 块与 PRD v1.11 `reauth_channel` 失败体口径的冲突 | **需 owner / 产品裁定** | 用例集 L1367 记：「PRD v1.11 把 `reauth_channel` 从「失败体不带 `data`」名单里摘出，而本用例集 §1.2.4 与 §6 的 📌 块仍按台账 §6.8 的旧判据写着「`reauth_channel` **不带** `data`」⇒ 两处已报李阳-项目经理 / 产品裁定后再改」。**本轮未代改、不判失败**。 |
| 用例集 L24 记「⏳ L4 golden 第二轮复跑（基准 = 规格 v1.8）结论：待回填」 | **本报告即该回填源** | 本报告 §3 的结论（一致 35 / 不一致 0 / 未找到 1；用户可见输出层字节级 diff 全空；36 条表）可由测试侧写进用例集状态行。 |
| 台账指针未同步 | **PM 待办** | 见 §7.2 P3 与 §4。 |

---

## 9. 复跑方式（只读，原样可复现）

```sh
# 0) 取复跑对象 commit id
cd /Users/liyang129/orca/workspaces/flight-mcp/sandperch
git rev-parse liyang_wangwu/feature-qunar-list-cdp
# → 197fc6d75aef66f71b7791fc7711c3dc3fbf914b

# 1) 干净检出
CLEAN=/tmp/item22-rerun-1796568214
mkdir -p "$CLEAN"
git archive 197fc6d75aef66f71b7791fc7711c3dc3fbf914b | tar -x -C "$CLEAN"

# 2) 构建与测试（2.1）
cd "$CLEAN" && go build ./... && go vet ./... && gofmt -l . && go test ./... -count=1 -v

# 3) 四方逐字比对（2.2）—— 内容锚点提取 + 逐条互比
python3 -I compare20.py "$CLEAN"        # → IDENTICAL 20 / 20

# 4) L4 golden（2.3）—— 整节字节级 diff + 36 条逐项判定
python3 -I golden36.py      "$CLEAN"    # → 四节 diff 为空、§3.1 仅 D-03
python3 -I golden36_items.py "$CLEAN"   # → 一致 35 / 不一致 0 / 未找到 1

# 5) v1.7 → v1.8 差异（2.3 的「只差 §6.4 两行」）
git show c945c8e:docs/spec/skill-flight-price-planner.md > /tmp/spec-v17.md
git show c945c8e:skills/flight-price-planner/SKILL.md   > /tmp/skill-v17.md
diff -u /tmp/spec-v17.md "$CLEAN/docs/spec/skill-flight-price-planner.md"
diff -u /tmp/skill-v17.md "$CLEAN/skills/flight-price-planner/SKILL.md"

# 6) 指针核对（2.4）
grep -n "PRD，当前 v1\.\|规格，当前 v1\." "$CLEAN/skills/flight-price-planner/SKILL.md"
grep -n "与 PRD 的分工" "$CLEAN/docs/spec/skill-flight-price-planner.md"
head -9 /Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md   # 仓库外，只读

# 7) 修复点闭环（2.5）—— 变异自证（需要 .git，用 detached worktree）
git worktree add --detach /tmp/item22-mut 197fc6d
#   任务 C：把 internal/cdp/cdp.go 的 case 改回旧写法 → 新用例红 → git checkout -- 还原 → 绿
#   任务 D：改坏 testdata/golden/golden_tool_schemas.json → 双份校验红 → 还原 → 绿
#   任务 E：三条判定用例实跑
git worktree remove --force /tmp/item22-mut

# 8) 对外口径（2.6）
git show --name-only --format="" b88d64e a1c005a | sort -u
git show b88d64e --unified=0 -- docs/spec/prd-flight-mcp.md | grep -E "^@@"
git diff --stat ac6038b..HEAD -- '*golden*.json'

# 9) 既有失败（2.7）
cd "$CLEAN" && bash scripts/verify-fixtures.sh     # → 通过 27 / 跳过 0 / 失败 1
```

**收尾状态**：临时 worktree 已删除（`git worktree list` 复原为 `main` / `fix/p1-skill-drift` / 本分支三项）；共享工作树除**本报告**外零改动。

---

## 10. 实际模型调用次数（回填）

**实际模型调用次数：44 次**（预算 60，**未超**）。

- 统计口径：一次 assistant 回合 = 一次模型调用；含 skill 加载回合与后台任务通知触发的回合。
- 分布：干净检出与构建测试 4 次｜四方逐字比对 3 次｜L4 golden（脚本 3 轮迭代 + 文档定位）18 次｜指针核对 4 次｜修复点闭环 9 次｜对外口径 3 次｜报告撰写与收尾 3 次。
- 无因超预算而省略的核查项；2.1–2.7 全部完成，无「跳过」。
- 两次脚本迭代（`golden36_items.py` 的锚点定位、`compare20.py` 的区域提取）属**工具自身缺陷**，与被复核代码无关，已在 §3 的证据中体现为最终的实测输出。
