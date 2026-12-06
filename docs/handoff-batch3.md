# 第三批 spec：`internal/mcpserver` 聚合层与出参填充

> **谁写的**：李阳-项目经理（PM）。**口径没变**，只是把「口径」翻译成「这一批要做什么、哪些实现层细节 PRD 没写死」。
> **权威顺序**：PRD v1.8 > 本文件的实现层约束。本文件与 PRD 冲突时**以 PRD 为准**，并回 PM。
> **基线**：第一批已收口（实现 `7e499ef` + 守门位 `c500ec7`，干净 clone `internal/suggest` 59 PASS / 0 FAIL、全量 264 顶层 PASS / 0 FAIL）。

---

## 0. 一句话目标

把第一批的领域层（`internal/suggest`）+ 第二批的渠道适配器（`internal/channel/{fliggy,qunar}`）**接进 `internal/mcpserver` 现在只有壳的 8 个工具**，让工具真正返回报价 / 比价 / 建议，并且**对外字段逐字符合 PRD**。

---

## 1. 口径来源（**只读，不要改**）

| 来源 | 路径 | 用它做什么 |
|---|---|---|
| PRD v1.8 | `docs/spec/prd-flight-mcp.md` | 对外字段、排序、错误矩阵、档位判定 —— **唯一权威** |
| 边界清单 v3（26 行） | `docs/boundary-list.md` | 每类错误的内部 kind → 对外 errorType → coverage 集合 → 重试 → 可否自动采纳 |
| skill 规格 | `docs/spec/skill-flight-price-planner.md` | 工具的调用契约与话术（对外表现要一致） |
| 你自己的方案 v9 §10.1 | `docs/handoff-batch2.md` | 聚合层超时规则、出参层 0→null |
| 符号清单 | `docs/step1-symbol-inventory.md` | 现有导出符号与签名（PM 正在按 `c500ec7` 刷新） |

**口径有歧义 ⇒ 回 PM。** 不许在实现里自己定。

---

## 2. 范围

### 2.1 要做

1. **聚合层**：并发查多渠道 → 汇总报价 → 排序 → 填 coverage 集合 → 翻译错误。
2. **出参层映射**：从 `suggest` 领域层逐字段映射到 `mcpserver` 对外结构（PRD §4.5 / §4.6）。
3. **8 个工具壳接上真实实现**（现在 `internal/mcpserver/tools.go` 里全是壳）：`multi_source` / `flight_details` / `airports` / `cheapest_dates` / `compare_options` / `suggest_variants` / `channel_health` / `reauth_channel`。
4. **错误翻译**：内部 kind → 对外 `errorType`（PRD §7.1 + 边界清单 v3 全部 26 行）。
5. **排序**：PRD 第 625 行 —— `totalPrice` 升序；同价按 `totalDurationMin` 升序（**`null` 排最后**）；仍同价按 `channel` 字典序；连跑 3 次顺序一致（AC-1.2）。

### 2.2 不做（首批范围外，**做了就算超范围**）

- 浏览器挑战渠道（Playwright sidecar）—— 二期
- 儿童票 / 婴儿票
- 国际线的真实时刻 —— 首批国际线**只有日期级比价**
- **option 的 per-leg `durationMin`** —— PRD §7.6 明令禁止
- **真实上游请求** —— 未获 owner 授权（挂在 owner 侧的 item 上）

---

## 3. 九条实现层硬约束

> 这几条是 **PRD 里没写或没写死**的，由 PM 裁定 / 澄清（2026-12-06）。**违反任一条 = 不通过**，即使测试全绿。

**① 禁 `omitempty`。**
`durationMin` / `totalDurationMin` / `transferDurationMin` / `durationKnown` 这几个 tag **不许加 `omitempty`**。现在本来就没有，加上就等于「未知 = 字段整条消失」，PRD §4.5 / §7.6 的「未知 = `null`」直接破。nil 要序列化成 `null`。

**② nil 显式排末尾。**
排序时 `null` 显式排最后，**不许用 0 或 -1 顶替 nil**（PRD 第 622 行 / 第 625 行）。

**③ 0 哨兵 → `null` + `durationKnown=false`。**
领域层 `Option.DurationMin` / `IndexEntry.DurationMin` 的 `0` = 「这条报价 / 这个候选没有真实时长」。出参层碰到这个 `0` **必须翻成 `null` + `durationKnown=false`**，**不许把 0 搬出去**（`f90d1f1` 实现约束④）。
**「已知 0 是合法值」只针对 `DurationDeltaMin`**（`delta.durationMin: 0` = 「调顺序不增加总时长」）—— 那个 `0` 要**原样保持 0**，不得改写成 `null`。

**④ 判「未知」只认 `durationKnown`。**
任何地方判断「未知」都只能看 `durationKnown` 字段，**不看数值是不是 0**（PRD §7.6 / §5.5 / AC-9.7）。

**⑤ `buildPrice` 不作对外 `totalPrice`。**
AC-2.3：`totalPrice` **等于原始 `cabin.price`**（±0.01），回退只有两级 `price` → `ticketPrice`；`buildPrice` 作**独立字段**返回、**不参与排序**、**不可用于跨渠道比价**（它是含附加费口径之外的舱位基准价，当到手价会让用户看到的价**低于**真实到手价、比价失真）。
**实现里不许由 `buildPrice` 推导 `totalPrice`。** 两个字段都拿不到 ⇒ **该条目无对外价、不出现**（不留 `null` 占位）。

**⑥ 整体超时必须显式带 `apperr.ClassTimeout`。**
构造整体超时错误时**必须显式带 `apperr.ClassTimeout`**（**不复用**渠道级的 `network`）⇒ 对外 `errorType = "Timeout"`、**四集合全空**（`channelsQueried` / `channelsSucceeded` / `channelsSkipped` / `channelsFailed`）、`ok = false`、**不重试**（边界清单第 26 行）。
**产出点只有一个：聚合层。** `httpx` 不产出 `ErrTimeout` ⇒ 判定用**聚合层自己的 ctx 状态**（工具级 15 秒墙钟），**不从渠道错误反推**。
**别和渠道级超时搞混**：渠道级单次请求超时 = 内部 `network` → 对外 `ChannelUnavailable` + `channelsFailed` + `channelsQueried` + 退避重试 2 次（第 17 行）。两者对外表现完全不同。

**⑦ 两个对外字段名要对齐 PRD。**
- `needsUserConfirm` —— **不是** `needsUserConfirmation`。现在 `internal/suggest/types.go` 与 `internal/mcpserver/types.go` 的 JSON tag **已经是** `needsUserConfirm`（前一轮已改），照抄即可。
- `durationKnown` 必须落成对外字段（现在 `internal/mcpserver/types.go` 的 `ComparedOption` / `SuggestedVariant` 已有，映射时别漏）。

**⑧ 城市数超限不是错误（PRD `bedf027` 澄清，别做成 `invalid_input`）。**
§4.6 候选生成规则②：`cities` 指**整条行程的城市序列（含首末两端）**；`cities.length > 6` 时**不报错**，**也不生成顺序调整候选**（加中转站、平移日期两类候选照常生成）。⇒ 聚合层**不许**把「城市太多」当成入参非法（那会误触边界清单第 21 行的 `invalid_input`）。

**⑨ R-5 按夜数判，不按小时判（PRD `bedf027` 澄清）。**
本层只有日期粒度、拿不到起降时刻 ⇒ 小时口径判不了（§7.6）。`minStayHours` 按 **1 夜 = 24 小时**向上取整折算成夜数（`minStayHours = 12` ⇒ 至少 **1 夜**），判定依据是 `nightsPerCity`（段间日期差）；**过境不过夜（0 夜）不适用 R-5**；每城停留夜数**不得少于基准方案**（顺序调整时须与基准逐一相等，§5.3）。

---

## 4. 验收点（怎么算做完）

1. `go build ./...` 零输出、`go vet ./...` 零输出、`gofmt -l .` 零输出。
2. `go test ./... -count=1` 十三个包全 ok、**0 FAIL**。
3. **十条守门断言**（每条至少一条测试；已有守门位**不许改**）：
   1. 未知 ⇒ `segments[].durationMin` 出 `null`（守门位 `internal/mcpserver/mcpserver_l2_durationnull_test.go` 已覆盖）
   2. option 的 leg 不带 `durationMin`（同上）
   3. `durationMin` / `totalDurationMin` / `durationKnown` **不带 `omitempty`**（断言序列化后字段**存在**且为 `null`）
   4. 同价排序：`totalPrice` → `totalDurationMin`（`null` 最后）→ `channel` 字典序；连跑 3 次一致（AC-1.2）
   5. 整体超时：`errorType=Timeout` + 四集合全空 + `ok=false` + 不重试
   6. 渠道全失败 ⇒ `AllChannelsUnavailable`；**全被跳过 ⇒ 不得是** `AllChannelsUnavailable`（第 23 / 24 行）
   7. `no_data` ⇒ `dataEmpty=true` + `quotes=[]`，**响应体不得出现 `errorType`**（第 20 行 + AC-4.6）
   8. `buildPrice` 更低但 `cabin.price` 更高 ⇒ 排序不变（AC-2.3）
   9. `cities.length > 6` ⇒ **不报 `invalid_input`**，且**不生成顺序调整候选**（另两类候选照常）—— 约束⑧
   10. R-5 按**夜数**判定：`minStayHours=12` ⇒ 至少 1 夜；0 夜不适用 R-5 —— 约束⑨
4. **不许**改 PRD / skill 规格 / 边界清单 / **已入库的守门测试**来让自己的实现通过。守门文件红了是**实现的问题**。

---

## 5. 提交纪律（共享工作区，两个执行者）

- 提交一律**显式路径**（`git add <file> <file>`），**禁止 `git add -A`、禁止整目录 add**。
- 每次提交前**逐行核** `git diff --cached --name-only` —— 暂存区**不是研发独占的**（2026-12-06 已发生过一次裹夹：飞猪 worker 自己 `git add` 的 4 个文件被交接文档那笔一起提了，见 `docs/handoff-batch2.md` §6）。
- 提交前 `git status --porcelain` 逐条看，确认没把别人的在途文件提进去。
- 你的那笔提交：**一笔**（实现 + 你自己新增的测试）。测试侧已入库的守门文件不要动。

---

## 6. 验收流程

| 步 | 谁 | 做什么 |
|---|---|---|
| 1 | 研发 | 一笔提交（实现 + 新测试）→ 回我 **sha + 逐文件清单 + `go test ./... -count=1` 原样输出** |
| 2 | PM | 干净 clone（`git archive <sha>`）复验：build / vet / gofmt + 两个受影响包 + 文件清单 |
| 3 | 测试侧 | 在**同一个 sha** 上独立全量复跑一次，输出原样贴回，失败按四类分开报 |

**验收点 = 第 1 步那个 sha**，不是当前 HEAD。（第一批就是这么定的：验 `c500ec7`，不验 HEAD。）

---

## 7. 不许做的事

- 不许自己定口径（歧义回 PM）
- 不许改 PRD / skill 规格 / 边界清单 / 已入库的守门测试
- 不许跑真实上游请求（未获 owner 授权）
- 不许 `git add -A`
- 不许把内部 kind 写进响应体的 `errorType`（`KindCode` 是对外的，`KindOf` / `ClassOf` 是内部的）
- 不许把「未知」塌成 `0`（第 ①③④ 条）

---

## 8. 与第一批的衔接（别重复踩）

第一批的 3 个阻断项已经修完并入库（`7e499ef`），守门位已入库（`c500ec7`）：
- `DurationKnown` 由**取价结果**推导，不沿用调用方 flag；
- add_transfer 候选的中转时长从索引条目的 `DurationMin` 差值推出并回填 `DurationKnown`；
- `durationKnown=false` 时**不产出时长代价**，`durationDeltaMin` 表达为「未知」（`*int`，nil）。

第三批**不要动**这些语义，只做映射与翻译。发现第一批的语义有问题 ⇒ **回 PM，别自己改**。
