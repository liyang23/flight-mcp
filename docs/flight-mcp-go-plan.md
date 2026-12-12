# flight-mcp Go 版 MCP 服务 — 实现方案（v11）

> 交付对象：李阳-项目经理 / owner ｜ 状态：**实施中**（Step 0 / Step 1 已入库；**Step 2 第一批已入库（`7e499ef`）+ 守门位 `c500ec7`**；第二批渠道适配器：去哪儿 `763cdef`、飞猪 `c5bbc79` + buildPrice 两级 `7ccb3e8`/`3ff6146` 已入库；**第三批已派工在途**（`docs/handoff-batch3.md`））
> 仓库：`flight-mcp`（本文所有路径均为**仓库相对路径**）
> ⚠️ **本文正文的口径描述停留在 2026-12-06 的方案设计**（含 §6.5 的渠道对照表与含税口径表述）——
> **现行口径一律以 PRD 为准**（PRD 现为 **v1.16**）：`qunar_list` 与 `fliggy_domestic` 的含税口径
> 都已在 2026-12-12 前实测确证为**不含税**（`tax_excluded`），与本文正文的写法不同 —— **本文不改写历史设计**。
> 上游依据：`docs/qunar-flight-feasibility.md`、`docs/qunar-login-session.md`、`docs/fliggy-domestic-feasibility.md`、`docs/fliggy-international-feasibility.md`、`docs/qunar-auth-cookie-design.md`（鉴权渠道设计，2026-12-05）、`reference/python/`（Python 参考实现）、`scripts/x5/`（抓包现场）
> **契约权威 = PRD v1.16**（`docs/spec/prd-flight-mcp.md`，老四-产品维护；**v1.10~v1.16 已在 PRD 变更记录里逐条登记**（含 v1.15 / v1.16 两次含税口径销账）—— 完整版本链以 PRD 自身为准；**v1.9 = v1.8 + §4.0 失败包络带 `data`（其中只装 `coverage`）、数据字段整体缺席、`coverage` 四集合必须存在且是数组、参数非法不带 `data`，已入库 commit `66f61f4`，只改 §4.0、§7.1/§4.1/其它章节一字未动**；v1.8 = v1.7 + §4.1 的 `channelsSkipped.reason` 枚举补第四个值 `malformed_credential`，已入库 commit `2f23f2b`，**只补列举、口径未动**；v1.7 已入库 commit `c328638`：§7.1 加 5 行 + §4.0 补 3 处半句 + 新增 AC-1.8）：工具的入参/出参字段名、统一响应包络、errorType 枚举、Offer 报价模型、凭证交付与 CDP 登录流程，一律以 PRD 为准；本方案写的是**实现要点**，与 PRD 冲突时以 PRD 为准并回来改本方案。

## v10 变更摘要（相对 v9）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **第一批 `internal/suggest` 已入库（`7e499ef`）**：`Suggestion.DurationMin` / `Leg.DurationMin` / `Suggestion.DurationDeltaMin` 三个字段由 `int` 改 `*int`（`nil` = 未知）；`Option.DurationMin int` / `IndexEntry.DurationMin int` **保持 `int`**（0 = 没有真实时长的哨兵，只作内部取价输入、不对外序列化）；域层闸门顺序**先闸门后塞指针**不许调换；「未知」的判据**只认 `durationKnown`**，不认「数值是不是 0」（PRD §7.6 + §3.2 `segments[].durationMin` 行，`d1a8193` 补列举） | 研发自验 + 李阳-项目经理裁定（台账 §6.4）+ 老四-产品只读复核 | §10.1 |
| **作废一条我自己的旧表述**：「第三批要给 `internal/mcpserver/types.go` 的 `ItineraryLeg` 加 per-leg `durationMin *int`」—— **option 的 leg 不另加 `durationMin`**（PRD §7.6 新增禁令「对外响应不得在 option 的 leg 上另加 `durationMin`」）。对外**逐段**时长本来就有：`Quote.Segments[].Segment.DurationMin *int`（`types.go:80`），值来自渠道层真实起降时刻，第三批照抄域层指针即可。**一般原则：在 PRD 没写的地方给对外响应加字段 = 口径变更（版本号 +1），不是顺手能带的事** | 老四-产品更正（msg_c8b72b4615eb）+ PRD §7.6 | §10.1 |
| **`maxPermutationCities` 读法收口为 4**（PRD §4.6 候选生成规则 ②「对中间城市做全排列（`cities.length ≤ 6` 时排列数 ≤ 120…），首末城市固定」）：`cities.length` = **整条行程的城市序列长度**（`cities` 是入参名，§4.6 错误语义同用）⇒ 中间城市 ≤ 4；且这是**唯一不违反 PRD 括注「排列数 ≤ 120」**的读法（整条 6 城 ⇒ 4! = 24 ≤ 120；读成「中间城市 ≤ 6」⇒ 6! = 720 > 120）。**待产品（PRD owner）确认**；若改口径只有这一个常量要动 | 研发裁定（依据 PRD 字面）+ 已发老四-产品确认 | §10.1 |
| **飞猪价格回退改回 PRD 两级**（`price` → `ticketPrice`）：`buildPrice` **不作对外 `totalPrice`**（它是航司舱位基准价、**不含附加费**，当总价会让用户看到的价低于真实到手价，且破坏「同口径比价」）；`buildPrice` 只作**独立字段**透出、**不参与排序**（AC-2.3 不变），注明「不含附加费，不可用于跨渠道比价」 | 李阳-项目经理裁定（依据 AC-2.3 + **§3.2 第 211 行**逐字，msg_bdaa7a197254；原先引的「§4.3」是 search_airports 码解析，老四逐行核对后更正） | §10.1 |

## v11 变更摘要（相对 v10）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **`maxPermutationCities = 4` 产品已确认**：读法 B（`cities` = 整条行程城市序列，含首末）正确，**常量不用改**；PRD 已补「`cities.length > 6` 不报错、也不生成顺序调整候选（另两类候选照常）」 | 老四-产品确认（msg_8fb3ef7f63ec）+ PRD `bedf027` | §10.1 |
| **R-5 按夜数判定写进 PRD，实现不用改**：本层只有日期粒度、拿不到起降时刻 ⇒ `minStayHours` 按 1 夜 = 24 小时向上取整（12 ⇒ 至少 1 夜）；**过境不过夜（0 夜）不适用 R-5**；每城停留夜数不得少于基准方案。实现（`judge.go` 的 `minNights = ceil(MinStayHours/24)`）与 PRD 字面（小时）曾会分叉，现已一致 | 老四-产品补列举（PRD `bedf027`） | §10.1 |
| **⚠️ 第一批语义缺陷：中转时长公式要改实现（PRD 不动）**：`internal/suggest/price.go` 现在算的是「两段飞行时长之和 − 直飞」= **绕飞增量**，而 PRD §5.1 要的是**上一段落地 → 下一段起飞**（中转）与**末段落地 − 首段起飞**（门到门）⇒ **R-2 / R-3 / R-4 判错**（老四给的失败场景：实际多花 330 分钟的方案被算成 130 分钟增量 ⇒ 判合规并自动采纳）。改法：① `IndexEntry` 带上时刻（渠道层已抓到 `depTime`/`arrTime`）；② 拿不到时刻 ⇒ 出 `null` + `durationKnown=false`，**不许用时长差顶替**；③ **导出面变化 ⇒ PM 刷 `docs/step1-symbol-inventory.md`**；④ **`durationKnown` 的判据从此按 R-10「拿到真实时刻」**（此前实现是「有飞行时长」即 true；两者对国内线实际重合，因为飞猪的时长就是从 `depTime/arrTime` 算的）—— **相关段按 §4.5 取全**（中转候选要 `leg1.arr` + `leg2.dep` + 直飞那条的时刻，缺一个 ⇒ `null` + `durationKnown=false` ⇒ R-10 不满足 ⇒ 对外「待你确认」），**不许两套口径并存**。**批次结论（产品给的）**：**对外契约一个字段都不新增** —— `segments[].depTime/arrTime` 早在 PRD §3.2（§4.5 的示例里就有）⇒ IndexEntry 带时刻是**纯内部改动** ⇒ **SKILL.md / 用例集 / 台账三处指针都不牵动**，只有内部符号清单要刷。**排期**：第三批之后插一个「第一批语义修正」小批（域层 + 一笔提交），sequencing 待 PM 定 | 老四-产品判定（msg_8fb3ef7f63ec）+ 批次结论（msg_b19241e9d41b）+ 推导文件 `tasks/reading-cities-r5-transfer.md` | §10.1 / §10.3 |

## v9 变更摘要（相对 v8）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **第三批新增硬约束：出参层的「时长差 / 多花多少分钟」必须能表达未知（`null`），不许把领域层的 `0` 直接搬出去**。领域层 `Suggestion.DurationDeltaMin` 仍是 `int`（其字段注释自己写着「不代表『与基准持平』，未知请看 `Delta.DurationMin == nil`」）——**领域层这样可以**（旁边有 `*int` 能判未知），但 `internal/mcpserver` 出参填充时**必须**把「未知」表达成 `null`。依据 PRD §7.6（拿不到时刻出 `null` 不是 `0`）、§4.5、AC-9.7。**与 `Suggestion.DurationMin` / `Leg.DurationMin` 改 `*int` 是两件事**：前者是领域层的表达方式，后者是出参层不许塌成 0 | 李阳-项目经理裁定（2026-12-05，台账 §6.4） | §3.1 §10.1 |

## v8 变更摘要（相对 v7）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **边界清单升 v3（25 行 → 26 行），并搬进仓库**：① 第 20 行对外 errorType 改「**无（不进响应体）**」（内部 kind `no_data` / coverage 归属 / `dataEmpty=true` 不动）；② 第 13 行逐字改「HTTP 4xx（除 401/403/407/**404**/429）」；③ **新增第 26 行「整体超时」**（对外 `Timeout`、四集合全空、`ok=false`、内部 kind 另立为 `timeout`=`apperr.ErrTimeout`，**不复用**渠道级 `network`）；④ 第 12 行**保留**（404 单独成行、内部 kind `parse` 是**有意细分** —— 李阳裁定，**覆盖**产品复核建议）；⑤ 第 10 行重试列澄清 `retryAfterSec` 是给用户的等待提示、**不在工具内 sleep**；⑥ 第 15 / 18 行标注 PRD 出处（实现侧兜底）。清单本体落**仓库** `docs/boundary-list.md`（原先在研发 bot 私有目录，三方打不开） | 李阳-项目经理裁定（台账 §6.2）+ 老四-产品只读复核（msg_f27fbbbeeb3c） | §6.2 §10.1 |
| **第一批只读评审结论：暂不能进主干**（3 阻断 + 5 应改 + 5 可选）。阻断：① `DurationKnown` **全包没有一处被置真**（`candidates.go:95` 原样透传调用方 flag、reorder/date_shift 候选构造时没设）⇒ 每个候选撞 R-10、`meetsConstraints` 恒 false；② add_transfer 候选把 `DurationKnown` **硬编码 false** ⇒ owner 示例①（加中转站省 500 元）永远不可能自动采纳；③ `judge.go:28` 在时长未知时仍算 `durationDelta` 并写进 `Costs` ⇒ 国际线形态输出 `durationDeltaMin:-1440` 的**凭空断言**。⇒ **第一批不入库**，派修复 worker（`ctx_312b13389bef`，独立会话）按 PM 确认的修法处理（`DurationKnown` 由取价结果推导 / 中转时长从索引条目推出并回填 / 未知用 `*int` 表达且对齐 `mcpserver.SuggestedVariant.TotalDurationMin` 与 §7.6 的 `null`） | 研发侧只读评审 + 李阳-项目经理确认（msg_e83f57760377） | §4 §10 |
| **补 `apperr.ErrorTypeAllChannelsUnavailable`**（对外 errorType 枚举里**不由 `KindCode` 产生**的那一个，由聚合层翻译）；已入库 `2e785e2` | 李阳-项目经理指派 + 老大-测试确认是真缺口 | §2.2 §10.1 |
| **整体超时另立第 13 个内部 kind `timeout`（已入库 `a2183f8`）**：此前 `ErrTimeout` 与 `ErrChannelUnavailable` 共用 `KindNetwork` ⇒ 同一个内部值同时描述两种含义（对外分别是 `Timeout` 与 `ChannelUnavailable`），诊断时分不开。三条硬要求落成断言：① `KindCode(ErrTimeout)` 仍返回 `"Timeout"`（对外不变）；② 新 kind **绝不进响应体的 `errorType`**；③ 内部 kind 由 12 变 13。另：`ErrTimeout` 归入**不可重试**（整体超时 = 工具级预算已耗尽，依据边界清单第 26 行「重试：否」）。测试侧 `internal/apperr/apperr_l1_test.go`（未跟踪）两处旧映射由测试侧同批改 | 李阳-项目经理裁定（msg_e45b6bc6a52d） | §2.2 §10.1 |
| **gofmt 清理单独成笔（`2068d53`）**：5 个 HEAD 就未格式化的文件（`internal/config/config.go`、`internal/httpx/{types.go,client_step1_test.go}`、`internal/mcpserver/{tools.go,types.go}`）只做 gofmt 对齐、**无逻辑改动**；`internal/suggest` 的三个文件由第一批修复 worker 一并格式化，不另起一笔 | 老大-测试意见「清，但单独一个纯格式化 commit」 | §10 |
| **会话纪律落地**：台账 §8「一个阶段 = 一个会话，单会话超 150 轮强制换会话」⇒ 第一批收尾（评审 + 提交 + `go doc` 清单）与第二批**分两个会话**；交接文档落仓库 `docs/handoff-batch2.md`（122 行 ≤200，含 19 符号清单 / 评审逐项结论 / 已裁口径速查 / 已提交 commit / 下一批任务 / 共享工作区纪律） | 李阳-项目经理（msg_e04dda36300d）+ owner 纪律 | 全篇 |

## v7 变更摘要（相对 v6）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **D18 渠道级兜底预算的约束方向更正**：要守的是「**渠道级兜底预算不得低于工具级 15 秒墙钟（相等即可）**」，不是「≤」。聚合层的 deadline 起算更早、会先到 ⇒ 整体 `Timeout` 可达；**低于**它 ⇒ 每个渠道各自先报 `ChannelUnavailable` ⇒ 整体退化成 `AllChannelsUnavailable` ⇒ `Timeout` 成**永不出现的枚举值**。取值 `DefaultTotalTimeout = 15s` 不变（`7d449b0` 只更正注释与措辞：httpx 里「整体超时」统一改称「单渠道兜底预算」） | 李阳-项目经理裁定（2026-12-05），产品同步更正 | §5.1 §10.1 |
| **D17 的实现补完**：`internal/httpx/client.go` 的 `contextError`（「该渠道连同重试与退避超过自身预算」）由 `ErrTimeout` 改为 `ErrChannelUnavailable` —— 属**渠道级**；**`httpx` 自此不再产出任何 `ErrTimeout`**，对外 `Timeout` 的唯一产出点是聚合层 | 李阳-项目经理裁定（2026-12-05） | §2.2 §5.1 §10.1 |
| **凭证格式非法落 `channelsSkipped`（已批准）**：`internal/coverage` 新增 `ReasonMalformedCredential = "malformed_credential"`；凭证文件在但内容/字段格式非法、**本地判定、不触网** ⇒ 请求从未发出 ⇒ 不在 `channelsQueried` ⇒ 按 AC-5.9 不变式①（凡在 `channelsFailed` 的必然在 `channelsQueried`）**不能进 `channelsFailed`**，只能进 `channelsSkipped`；诊断 `errorType=CredentialExpired`（对外枚举一个值没多、没少）。`Skipped.ErrorType` 的注释同步改为「凭证类跳过原因才填（`no_credential` → `CredentialRequired`；`malformed_credential` → `CredentialExpired`）」 | 李阳-项目经理批准（2026-12-05）+ PRD AC-5.9 / AC-13.10 | §6.2 §10.1 |
| **工具级预算耗尽的两种边界（第三批实现约束，PRD 不动）**：**已有渠道结果** → 整体 `ok=true`，未完成的渠道按**渠道级失败**记入 `channelsFailed`（`ChannelUnavailable`，cause=整体预算耗尽），已完成渠道结果照常；**一个渠道结果都没有** → 整体 `ok=false`、`errorType=Timeout`、**四集合全空**。判定依据 = 聚合层**自己的 ctx 状态**（`DeadlineExceeded`），不靠 httpx 的错误分类（httpx 把任何 DeadlineExceeded 都归渠道级 `ChannelUnavailable`） | 李阳-项目经理裁定（2026-12-05）+ PRD v1.7 §7.1 / §4.0 | §10.1 |
| **第一批实际完成**：19 个导出符号全部到位（`internal/suggest` 新增 `candidates.go`/`judge.go`/`measure.go`/`price.go`/`window.go`、`types.go` 补类型）；三条 `//go:build l0_pending` tag **由我解**（AC-7 / AC-8 / AC-10 用例解除后直接跑）；`Options.Transport` 注入（白名单校验仍在 `resolveTarget` 之前、注入只在测试路径可用）。**实施 worker 在提交前被 429 打断**（Token Plan 用量上限），产出完整留在工作区，由我评审后入库 | 研发（2026-12-05） | §4 §10 |

## v5 变更摘要（相对 v4）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **D16 风控优先的 errorType 归属**：`code=8` 或返回登录页 HTML → `CredentialExpired`；**`code=7` / `bstatus.code=10004` / 滑块 / x5 → `ChallengeRequired`**；上游同时给出风控信号与失效信号时**按风控算**。PRD v1.4 修正了 v1.3 把 `code=7` 写进 `CredentialExpired` 触发条件的笔误，并新增可测断言 **AC-5.10**（mock `code=7` → `errorType == "ChallengeRequired"`、不得是 `CredentialExpired`、整体 `ok == true`、其余渠道报价完整、**不重试**）。**不新增 errorType 枚举值**（要新增先改 PRD §4.0），**不使用 `auth_required` 这个词** | PM 裁定（2026-12-05）+ PRD v1.4 §4.0 §7.1 | §2.2 §3.1 §10 §11 |
| **PRD 升 v1.4 为契约权威**：§4.1 的 `channelsQueried` JSON 示例已按同节表格修正（被跳过的渠道不在 queried 里），并新增 **AC-5.9**（三条不变式的可测断言）；§3.2「各渠道的四个固定值」表是 `note` 逐字文案的唯一权威 | PRD v1.4（commit `332c651`，老四-产品） | 头部 §2.2 §3.1 §6.2 §10 §11 |
| **yaml 契约物已补齐**：`meta.comparable_formula` 已落地；五条规则的 `kind` / `priceBasis` / `comparable` / `note` 与 PRD §3.2 逐条一致，`note` 已逐字对齐（解释性长文案移到 `note_detail`），`fliggy_intl_detail` 行已补（`comparable=true`、experimental、不进自动化验收），两个 `route_min` 渠道的 `comparable` 已改 `false` → **comparable 契约测试从「yaml 待补则 skip」变成实跑断言** | 迁移 worker（`f2b06e7` / `2c08c90`） | §6.1 §6.2 §10 |

## v6 变更摘要（相对 v5）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **D17 超时的 errorType 归属**：`Timeout` **只用于整体超时**（请求级预算耗尽、拿不到任何渠道结果 → `ok=false`）；**渠道级**单次请求超时按 PRD §4.0 归 **`ChannelUnavailable`**（该表第 520 行 `ChannelUnavailable` =「渠道网络异常 / 5xx / **超时**」、第 532 行 `Timeout` =「**整体超时**」；§7.1 第 1 行同理）——渠道级失败进 `channelsFailed`、其余渠道结果照常、整体 `ok=true`。**实现**：`internal/httpx/errors.go` 的 `classifyTransport` 把单次请求超时判成 `ErrChannelUnavailable`（class 仍 `network`、仍退避重试 2 次）；`ErrTimeout` 只留给 `internal/httpx/client.go` 的 `contextError`（整体超时）。已入库 commit `cdcbd69`，配套断言 `internal/httpx/client_step1_test.go::TestDoSingleRequestTimeoutIsChannelUnavailable` | 李阳-项目经理裁定（2026-12-05）+ PRD §4.0 / §7.1 | §2.2 §6.2 §10 §11 |
| **边界清单 v2（24 行 → 25 行）**：① 第 17 行改写为「渠道级单次请求超时 → `ChannelUnavailable`」；② **新增第 25 行「凭证格式非法、本地判定、不触网」**——内部 kind `credential_invalid`（细分 `malformed_credential`）、对外 **`CredentialExpired`**、**不新增对外 errorType**（PRD §4.0 枚举已锁）；coverage 落 **`channelsSkipped`**（reason=`malformed_credential`）：这一形态不触网 ⇒ 不在 `channelsQueried`，而 AC-5.9 不变式① `channelsQueried == channelsSucceeded ⊎ channelsFailed` 意味着凡在 `channelsFailed` 的必然在 `channelsQueried` ⇒ 不能进 `channelsFailed`。对外提示与「缺凭证 / 凭证失效 / 通道不可用」四种情形互不相同（PRD AC-13.10） | 李阳-项目经理裁定（2026-12-05）+ PRD AC-5.9 / AC-13.10 | §6.2 §10 |
| **`totalDurationMin` 规则的正确出处**：PRD **§7.6**（时长数据缺失）与 **§4.5**（`compare_itinerary_options` 字段口径），**不是 §7.5**（§7.5 是「跨渠道比价的诚实性要求」）。内容不变：`DurationKnown=false` → `totalDurationMin=null`（§4.1 排序规则「`null` 排最后」→ **`null` 是合法值、`0` 反而是错值**） | 老四-产品复核指出（2026-12-05） | §3.1 §3.5 §6.2 |
| **`internal/suggest` 待实现符号数更正为 19 个**（不是 21 个）：`Cost` 与 `Suggestion.Costs []Cost` 已由 `420999b` 落地；待实现 = 8 个类型 + 8 个函数 + 3 个常量 + `PriceIndex.Entries` 访问器 | 李阳-项目经理核代码 + 测试侧指出 | §4 §10 |

### 批次 ↔ 方案 Step 映射（两套编号的唯一对照表）

「**第一批 / 第二批 / 第三批**」是**执行批次**（共享工作区里并行推进的粒度）；§10 的 **Step 0–9** 是**方案顺序**（每个 Step 一笔本地 commit）。下面这张表是两套编号的唯一对照，后续沟通一律按它换算，避免各说各话：

| 执行批次 | 覆盖方案 Step | 本批次产物 | 状态 |
|---|---|---|---|
| （已完成） | Step 0（`345f8df`）+ Step 1 六包（`c0bcc93`）+ 契约对齐（`420999b`）+ 口径修正（`cdcbd69`） | MCP 骨架 + 8 个工具壳 + 六包实现 + 夹具 sha256 + 对外字段名对齐 | 已入库 |
| **第一批** | Step 1 的尾巴：`internal/suggest` 的 **19 个导出符号** + 解 L0 `//go:build l0_pending` tag + `internal/httpx` 的 `Options.Transport` | 19 符号落地、tag 解除、`go test -count=1 ./...` 全绿、`go doc -all` 导出符号清单 | **已收口** —— 验收点 `c500ec7`（实现 `7e499ef` + 守门位同笔）；干净检出 `internal/suggest` 59 PASS / `internal/mcpserver` 6 PASS。过程中已入库：`cdcbd69`（D17 首段）、`f53e035`（D17 补段 + 凭证格式非法）、`7d449b0`（D18 注释更正）、`f3e4c44`（SKILL.md §0 指针 v1.7 / v1.5） |
| **第二批** | Step 2（去哪儿低价适配器）+ Step 3（飞猪国内适配器 + **钉死价格口径**：`docs/fliggy-price-basis.md` + 单一常量 + 契约测试） | 两个免签名渠道适配器 + 飞猪含税口径结论 | **已入库** —— 去哪儿 `763cdef`、飞猪 `c5bbc79`；**`buildPrice` 按 PM 裁定的两级回退** `7ccb3e8` + 补漏 `3ff6146`（含税口径仍 `tax_unknown`，待实测确证） |
| **第三批** | Step 4（聚合 + `search_flights_multi_source` / `search_airports` / `search_cheapest_dates`）+ Step 5（中转方案）+ Step 6（行程候选生成） | 聚合层 + `internal/mcpserver` 出参填充 —— **L4 golden 的前置，不留尾部** | **已收口** —— worker `ctx_9b5e537cd871`，照 PM spec `docs/handoff-batch3.md`；PM 追加：**去哪儿零价修正随本批一起收**（无价不是报价、不产生 errorType），须在第三批验收点之前生效 |
| **第四批** | §10.2（中转时长按时刻算 = 第一批语义修正，域层 `internal/suggest`） | `IndexEntry` 带时刻 + 总时长门到门 + 中转落地→起飞 + `durationKnown` 按 R-10 取全 | **待第三批收口后开工**（PM 裁定 2026-12-06：不插进第三批，中途改 suggest 会让第三批验收结论失效）；spec 见 `docs/handoff-batch4.md` |
| **后续** | Step 7（鉴权渠道 `qunar_list` + sidecar + CDP 登录）、Step 8（国际线 experimental）、Step 9（加固与交付） | — | **Step 7 已落地**（`internal/qunarlist` + `internal/sidecar` + `internal/cdp`；2026-12-12 真机登录跑通、凭证指纹 `89c492b9`）⇒ **Step 8 未开始**（国际线延后，与 owner「首批只做国内线」一致）、**Step 9 未开始** |

## v4 变更摘要（相对 v3）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **D13 `comparable` 公式再次收紧**：`comparable = (kind == flight_detail && priceBasis == tax_included)`（上一版是 `!= tax_unknown`，**`tax_excluded` 现在也不可比**）。理由：① 粒度不同 —— route_min 是「某航线当日最低含税价」（无航班号），flight_detail 是「某条航班价」，两边口径都确证了也不是同一个东西；② 覆盖缺口方向性 —— 新机场（PKX/PVG/TFU）在低价库里查不到、价格系统性偏高，混排会把「查不到」误读成「更贵」。**route_min 类渠道（`qunar_lowprice` / `fliggy_intl_calendar`）恒 false，与税口径是否确证无关；`qunar_list` 恒 false** | PM 裁决（2026-12-05，最新） | §6.1 §6.2 §6.4 §10 §11 |
| **D14 新增 `cheapestAny`**：`cheapest` 只在 `comparable==true` 的报价里选（可比子集为空 → `cheapest = null`）；**另出 `cheapestAny` = 列表里价格最低的一条（任何 kind）**，必须带 `kind` 与 `note` —— 别把去哪儿更低的价格藏起来。列表仍按 `totalPrice` 升序输出全部报价 | PM 裁决（2026-12-05） | §3.1 §6.1 §6.4 |
| **D15 yaml `go_id` 已落地**：仓库 commit `6ca4f8f` 已给五个比价渠道补 `go_id`（唯一不同名的是 `fliggy_intl_poller` → `fliggy_intl_detail`），Go 常量 / JSON 输出字段 / 夹具目录名一律用 `go_id`；仓库现 5 个 commit、工作区干净 | 测试侧核实 + 仓库实测 | §2.1 §6.2 §10 §12 |
| **`comparable` 判定只留一处实现**：判定函数放 `internal/price`，`aggregate` 包**不得**再写一份 | PM 裁决 | §6.1 §6.2 |
| Step 0 / Step 1 边界按测试侧 §20 写死：Step 0 = 骨架 + 工具壳 + `tools/list` 验收；Step 1 = `httpx`/`price`/`geo`/`suggest`/`redact`/`credential` 六包 + 夹具 sha256 一致 + suggest 确定性 | 测试侧 §20 | §10 |
| 预检自动化 `a060a59e` 已移除（仓库解冻、条件已达成，留在那里会按旧口径重复开工） | 本人处置 | §0.3 §10 |

## v3 变更摘要（相对 v2）

| 变更 | 来源 | 影响章节 |
|---|---|---|
| **D7 权威渠道 ID 改为下划线小写五项**：`qunar_lowprice` / `qunar_list` / `fliggy_domestic` / `fliggy_intl_calendar` / `fliggy_intl_detail`（原 `qunar`/`qunar_auth`/`fliggy`/`fliggy_intl` 作废） | PM 裁决（核过测试侧 132 条用例与 yaml 后定） | §2.1 §3 §6.2 §10 §11 |
| **D8 鉴权渠道默认参与比价**：无凭证时该渠道**缺席并进 `coverage.channelsSkipped[]`**（reason=`no_credential`，errorType=`CredentialRequired`），**不进 `channelsFailed`**、**不中断**其余渠道的升序；不引入 `include_auth_channels` 这类默认关闭的开关 | PM 裁决 | §0.2 A1 §3.1 §7.1 §10 |
| **D9 Step 7 凭证走 CDP 登录抓取**：owner 在弹出的浏览器里手动登录一次，服务抓取落盘 `~/.config/flight-mcp/credentials.json`（目录 700 / 文件 600）；**不需要 owner 提供 cookie 文件、也不贴 cookie** | PM 裁决 + PRD §3.7 | §7.2 §7.3 §7.6 §10 |
| **D10 凭证交付三层**：主路径 CDP 抓取 / 兜底仓库外 0600 文件 + 环境变量只放路径（`FLIGHT_MCP_QUNAR_CREDENTIALS_PATH`）/ MCP 工具参数默认关闭 | PM 裁决 + PRD §3.6.5 | §7.2 §7.6 §9.2 |
| **`comparable` 唯一表达式**：`comparable = (kind == flight_detail && priceBasis != tax_unknown)`，追加条件只能让 comparable 更容易为 false（**v4 已由 D13 收紧为 `priceBasis == tax_included`**） | owner 裁决（PRD §3.2）+ PM 收口 | §6.1 §6.2 §6.4 |
| **报价模型改用 PRD 的 Quote**：集合字段名 `quotes[]`、元素类型名 `Quote`（`offers`/`Offer` 作废）；`kind` / `priceBasis` / `comparable` / `note` 四件套在 Quote 级；`priceBasis` 枚举收敛为 `tax_included` / `tax_excluded` / `tax_unknown`；新增 `detailLevel` / `priceBreakdownKnown` / `bookable` / `stale` / `observedAt` | PRD v1.2 §3.2 + PM 定稿 | §6.1 §6.2 §6.4 |
| **统一响应包络**：所有工具返回 `{ok, data}` 或 `{ok:false, error, errorType}`；errorType 用 PRD §4.0 的枚举；`coverage` 用四集合 `channelsQueried`/`channelsSucceeded`/`channelsFailed`/`channelsSkipped`（`channelsOk` 作废） | PRD v1.2 §4.0 §4.1 + PM 定稿 | §2.2 §3 §10 |
| **第 8 个 MCP 工具 `reauth_channel`**（引导登录 + 刷新凭证）+ CLI `flight-mcp auth status` 保留 | PRD v1.2 §4.8（owner CDP 决定） | §3 §7 §10 Step 0/Step 7 |
| **国际明细 `fliggy_intl_detail` 不写 Go 直连适配器**：直连已被验证必被拦（poller 抓包 91 条里 80 条是 punish 链，页面自身 6 条全部 200），只走 sidecar、标 experimental | 迁移 worker 新证据 + yaml `verified_blocked` | §9.1 §10 Step 8 |
| 仓库解冻：Phase 1 完成、4 个 commit、工作区干净，Step 0/1 可开工（v4 更新为 5 个 commit） | PM 通知 | §0.3 §10 |

## v2 变更摘要

| 变更 | 来源 | 影响章节 |
|---|---|---|
| D2 由「去哪儿登录态不纳入」翻为「**有条件纳入首版**」（条件：用户提供有效 cookie；无凭证时标 `skipped(no_credential)`，不中断多渠道聚合） | owner 最新决定（2026-12-05） | §1 §2 §3 §5 §7 §8 §9 §10 |
| 工具名固定为 7 个（`search_flights_multi_source` / `search_airports` / `compare_itinerary_options` / `suggest_itinerary_variants` / `search_flight_details` / `search_cheapest_dates` / `check_channel_health`）；不单独设国际日历工具 | PM 裁决 | §3 |
| 新增**领域层行程候选生成与判定**（R-1…R-10 + 三条不变式），`SuggestEngine.Suggest(legs, index)` 纯函数 | PM 追加要求 | §4 |
| 排序正确性两条硬要求（飞猪含税口径待实测的固定 note；去哪儿航线级粒度 note；渠道内并发=1、渠道间≥2） | PM 追加要求 | §6 |
| 测试侧硬要求（夹具 sha256 脚本、per-channel last-success 持久化 + `not_covered`、4xx/限流/人机验证不重试、5xx/超时退避重试 2 次、`ErrUpstreamChanged` 不许静默空、去哪儿批量上限统一 25） | PM 追加要求 | §8 |
| `getAsyncPrice` 无需 token 已确认（原规格写错）；token 层 v1 只留飞猪 mtop 预留，真要用时才实现 | PM 更正 | §5 |
| D1 / D3 / D4 采纳原方案 | PM 裁决 | §6 |

---

## 0. 决策台账

### 0.1 已定决策

| # | 决策 | 结论 | 来源 |
|---|---|---|---|
| D1 | v1 范围 | 去哪儿低价 + 飞猪国内（Tier-1）；飞猪国际日历（experimental）。国际明细走 sidecar、标 experimental、不进主链路 | PM |
| D2 | 去哪儿登录态列表 | **有条件纳入首版**：条件是用户能提供有效 cookie。渠道适配器无凭证时标 `skipped(no_credential)`，不中断多渠道聚合 | owner（覆盖 PM 原裁决） |
| D3 | 排序口径 | 成人含税总价，整数分存储 | PM |
| D4 | 下单跳转链接 | 不给。`raw` 保留原值但不下发 | PM |
| D5 | 工具名 | 固定 7 个（见 §3） | PM |
| D6 | 凭证交付形式 | **已被 D10 取代**（原结论：环境变量只放**文件路径** + 仓库外 0600 凭证文件 = 唯一默认路径；MCP 工具参数默认关闭，因为它会把 cookie 写进对话记录） | owner（经 `docs/qunar-auth-cookie-design.md` 第七章） |
| D7 | 权威渠道 ID | 下划线小写五项：`qunar_lowprice` / `qunar_list` / `fliggy_domestic` / `fliggy_intl_calendar` / `fliggy_intl_detail`。Go 常量、JSON 输出、夹具目录、用例集、`reference/channel-facts.yaml` 的 `go_id` 全用这一套 | PM（2026-12-05，核过测试侧 132 条用例与 yaml 后定） |
| D8 | 鉴权渠道默认行为 | **默认参与** `search_flights_multi_source` 比价；无凭证时该渠道标 `skipped(no_credential)` 并**仍出现在渠道清单里**，其余渠道照常升序；不引入 `include_auth_channels` 这类默认关闭的开关，要屏蔽用显式参数 | PM（2026-12-05） |
| D9 | Step 7 凭证获取 | **不走「贴 cookie」**：owner 手动在弹出的浏览器里登录一次，凭证由 `reauth_channel` 抓取落盘（`~/.config/flight-mcp/credentials.json`，目录 0700 / 文件 0600），验收后轮换 | PM（2026-12-05） |
| D10 | 凭证交付形式（三层） | 主路径 = CDP 登录抓取；兜底 = 仓库外 0600 文件 + 环境变量只放路径；MCP 工具参数默认关闭（需显式开关，仅内存） | PM（2026-12-05） |
| D11 | **PRD v1.4 为契约权威** | 工具入参/出参字段名、统一响应包络 `{ok, data}` / `{ok:false, error, errorType}`、errorType 枚举、`coverage` 字段（`channelsQueried`/`channelsSucceeded`/`channelsFailed`）、Offer 报价模型、CDP 登录流程（§3.7）——一律照 PRD v1.4 实现；本方案与之冲突时 PRD 优先 | PRD v1.4（老四-产品按 owner 决定更新） |
| D12 | **MCP 工具由 7 个增至 8 个** | 在原 7 个之外增加 `reauth_channel`（引导登录 + 刷新凭证，PRD §4.8）；`flight-mcp auth status` 仍是 CLI 子命令（不是第 9 个工具）。**D5 的「7 个固定工具名」据此修订为 8 个** | PRD v1.2 §4.8（owner CDP 决定）；待 PM 确认 |

### 0.2 我做的默认选择（owner 可随时推翻）

| # | 选择 | 理由 |
|---|---|---|
| A1 | 鉴权渠道（去哪儿登录态 `qunar_list`）**默认参与** `search_flights_multi_source` 的自动比价；无凭证时该渠道标 `skipped(no_credential)` 并仍出现在渠道清单里，其余渠道照常升序；不引入 `include_auth_channels` 这类默认关闭的开关，要屏蔽用显式参数（如 `exclude_auth_channels=true`） | 用户要的是「多渠道比价」，**渠道清单完整比静默少一个渠道更有用**；无凭证不是失败，是「这个渠道这次没数据」。**该默认值只在 Step 4 的工具入参 schema 落地**；Step 0 的工具壳只声明名称、描述与最小入参 schema，不把这个默认值写进早期 schema 快照——owner 改结论时不用回头改 Step 0/1 的产物（D8 已定稿，此处只是记录 schema 落点） |
| A2 | `auth status` 做成 CLI 子命令 `flight-mcp auth status`，**不新增第 8 个 MCP 工具**；凭证状态同时出现在 `check_channel_health` 的输出里 | PM 已固定 7 个工具名；MCP 侧不暴露「读凭证」入口更安全 |
| A3 | `suggest_itinerary_variants` 的阈值参数由 skill 传入，但**价格与日期只能来自索引**，工具不接受任何价格/日期入参 | 直接落实「skill 只能调阈值，不得自造价格数字」 |
| A4 | 领域层放在 `internal/suggest`，与 `internal/aggregate` 平级；`PriceIndex` 类型由 `internal/suggest` 定义、由 `internal/aggregate` 填充 | 让「纯函数 ← 索引填充 ← 工具序列化」这条依赖方向单向可查 |

### 0.3 当前阻塞

**已解除（2026-12-05 晚）**：迁移 worker 的 Phase 1 完成，仓库有 4 个 commit（脚手架 → 参考实现与调研文档 → 接口契约与交接文档 → 渠道 ID 统一为下划线版并补齐错误形态与风控信号），工作区干净。Step 0 / Step 1 的开工前置满足，按预检自动化 `a060a59e` 自动开工，做完停下汇报给 PM，等 PM 确认再进 Step 2。

**遗留的实质风险**（不是阻塞，但会影响排期）：① 飞猪国内含税口径未实测确证（Step 3 第一件事）；② `qunar_list` 在真实有效 cookie 下从未验过 `code=0`（Step 7 靠 CDP 登录现场验证）；③ 飞猪国际明细 poller 的直连路径**已验证被拦**（见 §9.2），只能走 sidecar 真实浏览器上下文。

---

## 1. 目录与包结构

```
flight-mcp/
├── go.mod                          # module flight-mcp；go 1.25.0 + toolchain go1.25.0
├── cmd/
│   └── flightmcp/
│       ├── main.go                 # 唯一入口：MCP stdio 服务 + 调试子命令
│       └── auth.go                 # `flight-mcp auth status`（A2）
├── internal/
│   ├── config/                     # 配置装载（env + 渠道开关 + 凭证路径）
│   ├── httpx/                      # HTTP 客户端层：超时/重试/退避/节流/JSONP/固定头
│   ├── redact/                     # 日志脱敏器（对齐鉴权设计文档第四章表格）
│   ├── credential/                 # CredentialStore + CookiePair 归一化 + 文件加载 + 权限校验
│   ├── geo/                        # 机场码 / 城市码解析
│   ├── price/                      # 价格归一化：Money / Basis / 可比性判定
│   ├── suggest/                    # 领域层：SuggestEngine + PriceIndex + R-1..R-10（§4）
│   ├── channel/                    # 渠道适配器接口 + 注册表（唯一知道「渠道协议」的层）
│   │   ├── registry.go             # Register / NewRegistry / 渠道开关 / 凭证要求
│   │   ├── qunar/                  # 去哪儿低价库（免签名）+ 去哪儿登录态列表（需 cookie，走 sidecar）
│   │   ├── fliggy/                 # 飞猪国内（免签名）
│   │   ├── fliggyintl/             # 飞猪国际日历（experimental，5 分钟配额）
│   │   └── sidecar/                # sidecar 客户端（进程托管、超时、错误映射）
│   ├── aggregate/                  # 比价聚合：排序、日期扫描、中转、跨渠道合并、PriceIndex 填充
│   ├── mcpserver/                  # MCP 工具注册：7 个工具的 input/output 与 handler
│   └── observability/              # 结构化日志、渠道熔断、per-channel last-success 状态
├── sidecar/                        # Node 子进程（Playwright），stdio JSON-RPC
│   ├── package.json
│   └── src/qunar_list.js           # qunar.list 方法（注入→导航→Bella→请求 四步原子完成）
├── testdata/                       # Go 侧夹具（从 reference/python/tests/fixtures 复制，字节一致）
├── scripts/verify-fixtures.sh      # sha256 比对脚本（§8.1）
├── reference/python/               # 已迁移的 Python 实现（只读参考，不参与构建）
├── docs/                           # 已迁移的可行性结论 + 本方案落地后的补充结论
└── scripts/x5/                     # 已迁移的 x5 抓包现场（只读参考）
```

**为什么这么切**

- **`channel` 是唯一知道渠道协议的地方**。`aggregate` 只认 `price.Quote` 与 `suggest.PriceIndex`，`mcpserver` 只认 `Offer` 与 `suggest.Suggestion`。加一个渠道 = 新增 `channel/<name>` 子包 + 注册表一行 + 一套测试，**不碰聚合层与协议层**。这是「新渠道可插拔」的结构性保证。
- **`httpx` 独立**：超时/重试/节流/JSONP 解析是所有渠道共性，且是最需要密集单测的部分；放进 `channel` 会每个渠道各写一遍各测一遍。
- **`redact` 与 `credential` 独立成包**：脱敏是**横切关注点**，要同时接入 HTTP 出入站、sidecar RPC、错误包装三处；凭证是**生命周期对象**（加载/归一化/权限校验/指纹/失效）。两者混在一起必然出现「某条日志路径忘了脱敏」。
- **`suggest` 独立于 `aggregate`**：行程候选判定是**纯函数**（无 IO），必须能在完全离线、确定性的条件下测；它依赖的只有 `PriceIndex` 这个数据结构，不依赖任何渠道或 HTTP。
- **`sidecar` 与 `channel` 分离**：sidecar 是「本地 Node 进程 + 浏览器」，其生命周期管理、超时、崩溃降级与渠道协议正交。分开后渠道层只看到「一次查询返回 offer 或返回错误」。
- **不用 `pkg/`**：全部 `internal/`，边界靠编译器强制。

**Go 工具链（已实测）**：MCP Go SDK v1.9.0 的 `go.mod` 要求 **`go 1.25.0`**；本机 go1.24.3，`GOTOOLCHAIN=auto` 且模块缓存已有 `golang.org/toolchain@v0.0.1-go1.25.0.darwin-arm64`，构建时自动切换。`go.mod` 必须显式写 `go 1.25.0` + `toolchain go1.25.0`。（SDK v1.1.0 只要求 go 1.23.0，若坚持 1.24.3 则要降级，API 少，不推荐。）

---

## 2. 渠道适配器接口与错误分类

### 2.1 接口签名

```go
package channel

type ChannelID string

const (
    // D7 权威五项：必须与 reference/channel-facts.yaml 每个 channel 的 go_id 逐条一致
    ChannelQunarLowprice      ChannelID = "qunar_lowprice"       // 免签名低价库（航线级）
    ChannelQunarList          ChannelID = "qunar_list"           // 需 cookie 的登录态列表（sidecar，航班级）
    ChannelFliggyDomestic     ChannelID = "fliggy_domestic"      // 飞猪国内（航班级）
    ChannelFliggyIntlCalendar ChannelID = "fliggy_intl_calendar" // 飞猪国际低价日历（experimental，航线级）
    ChannelFliggyIntlDetail   ChannelID = "fliggy_intl_detail"   // 飞猪国际明细（experimental，仅 sidecar；Go 不做直连）
)
```

**机场码解析（`qunar_airport_suggest`）不是比价渠道**：它落在 `internal/geo` + `search_airports` 工具，不进 `channelsOk`/`channelsSkipped`/`channelsFailed`，因此**没有 `ChannelID` 常量**。

```go
type Capability uint8

const (
    CapAirportCodes Capability = 1 << iota
    CapLowestPrice
    CapFlightList
    CapCalendar
    CapTransfer
)

type Query struct {
    From, To     string
    Date         string
    ReturnDate   string
    TripType     TripType
    Cabin        Cabin
    Passengers   Passengers
    AllAirports  bool
    MaxResults   int
}

type Offer struct {
    Channel ChannelID
    Kind    OfferKind // LowestPrice / FlightDetail / CalendarPrice
    Quote   price.Quote
    Flight  *Flight
    Stops   int
    TotalDurationMin int
    Raw     json.RawMessage
}

type Adapter interface {
    ID() ChannelID
    Capabilities() Capability
    // RequiresCredential 该渠道是否需要用户凭证。无凭证时 Query 返回 ErrNoCredential，
    // 聚合层把该渠道标为 skipped(no_credential)，不中断整体。
    RequiresCredential() bool
    Resolve(ctx context.Context, place string) ([]geo.Airport, error)
    Query(ctx context.Context, q Query) ([]Offer, error)
    Health(ctx context.Context) error
}
```

**可插拔接入**：注册表 `Register` / `NewRegistry` / `Get` / `For(cap)` / `Enabled(id)`；新渠道改动面 = 1 个子包 + 注册表一行 + 配置项 + 一套测试。**硬约束**：`aggregate` 与 `mcpserver` 不得 import 任何具体渠道包，用架构测试守住。

### 2.2 错误分类

统一哨兵错误 + 结构化包装，`errors.Is` 可判：

```go
var (
    // 通用
    ErrInvalidInput      = errors.New("invalid input")
    ErrNoCredential      = errors.New("no credential")      // 渠道需要凭证但当前没有 → skipped
    ErrEmptyResult       = errors.New("empty result")
    ErrUpstreamChanged   = errors.New("upstream schema changed")
    ErrUpstreamUnavailable = errors.New("upstream unavailable")
    ErrTimeout           = errors.New("timeout")
    // 限流
    ErrRateLimited       = errors.New("rate limited")
    // 鉴权 / 风控（对齐 docs/qunar-auth-cookie-design.md 第五章）
    ErrCredentialInvalid = errors.New("credential invalid")  // 需用户重新登录一次（auth reauth）
    ErrHumanChallenge    = errors.New("human challenge")     // 滑块 / 验证码
    ErrSignatureInvalid  = errors.New("signature invalid")   // Bella 签名失败（不是 cookie 问题）
    ErrRiskControl       = errors.New("risk control")        // 飞猪 x5 challenge/punish
)

type Error struct {
    Channel    ChannelID
    Kind       error
    Op         string
    Msg        string
    RetryAfter time.Duration
    UserAction string   // reprovide_cookie / none / manual_verify
    Cause      error
}
func (e *Error) Error() string
func (e *Error) Unwrap() error { return e.Cause }
func (e *Error) Is(target error) bool { return target == e.Kind }
```

**Go 哨兵错误 → PRD `errorType` 映射（D11：输出层只出 PRD 的 errorType，不出 Go 错误名）**

| Go 哨兵 | PRD `errorType` | 归属 |
|---|---|---|
| `ErrInvalidInput` | `InvalidArgument` | 整体失败（`ok=false`） |
| 城市/机场解析不到 | `NotFound` | 整体失败 |
| `ErrUpstreamUnavailable` / `ErrSignatureInvalid` | `ChannelUnavailable`（签名失败再细分 `signature_failed`） | `coverage.channelsFailed[]` |
| `ErrRateLimited` | `RateLimited`（带 `retryAfterSec`） | `coverage.channelsFailed[]` |
| `ErrNoCredential` | `CredentialRequired` | **`coverage.channelsSkipped[]`**——鉴权渠道没凭证是「跳过」，不是「失败」 |
| `ErrCredentialInvalid` | `CredentialExpired` | `coverage.channelsFailed[]` |
| `ErrHumanChallenge` / `ErrRiskControl` | `ChallengeRequired` | `coverage.channelsFailed[]`（**风控优先**：与失效信号同时出现时按风控算） |
| CDP 登录四类失败（§3.7.3） | `browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable` | `coverage.channelsFailed[]` |
| `ErrEmptyResult` | `NoData`（**不是错误**：渠道正常但确实没价） | 不进失败集合，改 `dataEmpty=true` |
| `ErrUpstreamChanged` | `ChannelUnavailable`（渠道级） | `coverage.channelsFailed[]` |
| 全部渠道失败 | `AllChannelsUnavailable` | 整体失败（`ok=false`） |
| `ErrTimeout` | `Timeout` | 整体失败 |

**coverage 归属的两条硬规则（PM 2026-12-05 补充）**

1. **`no_credential` 只表示「压根没有凭证」**（尚未通过 CDP 登录过、凭证文件不存在）→ 进 `channelsSkipped[]`，**不进 `channelsFailed[]`**、**不得出现 `AllChannelsUnavailable`**。**本地有凭证但会话失效**（上游 `code=8` 或返回登录页 HTML）→ 进 `channelsFailed[]`，errorType=`CredentialExpired`（PRD §4.0 枚举里没有 `auth_required` 这个值；两种失效形态映射同一个 errorType，**不细分**「失效 / 过期 / 未登录」），**不重试**，其余渠道结果照常返回。**CDP 登录后凭证过期不能被报成「没登录过」的 skipped。** **风控优先（PRD v1.4 AC-5.10）**：`code=7` / `bstatus.code=10004` / 滑块 / x5 一律 `ChallengeRequired`（进 `channelsFailed[]`、**不重试**），**不归 `CredentialExpired`**；上游同时给出风控信号与失效信号时**按风控算**——用户该等风控，不是去换 cookie。**不新增 errorType 枚举值**（要新增先改 PRD §4.0），**不使用 `auth_required` 这个词**。
2. **`ok` 不写死**（照 PRD §4.1）：部分渠道 failed → `ok=true` 且在 `channelsFailed[]` 逐条列出；**全部**渠道 failed → `ok=false` + `AllChannelsUnavailable`；全部无价或全部 skipped → `ok=true` + `dataEmpty=true` 且 `channelsFailed=[]`（无数据不是错误）。**`dataEmpty` 只由 A 类渠道决定**：鉴权渠道的缺席（无论 skipped 还是 failed）**不得**置 `dataEmpty=true`；只有「渠道正常但无报价」才是 `dataEmpty=true`（PRD §7.1 对应行）。

**分类判据与重试策略**（重试策略按 PM 硬要求）：

| 上游信号 | Go 错误 | HTTP 层重试 | 用户要做什么 |
|---|---|---|---|
| 入参非法（日期格式、缺出发地、天数越界） | `ErrInvalidInput` | 否 | 改参数 |
| 渠道需要凭证但当前无凭证 | `ErrNoCredential` | 否 | 提供 cookie（可选） |
| HTTP 4xx / 429 / `Retry-After` | `ErrRateLimited` | **否** | 稍后再试 |
| 飞猪国际日历 `success=false` 且 `result=null` | `ErrRateLimited` | **否** | 稍后再试（5 分钟配额） |
| `asyncResultMap` 无该 flightCode / `flight: []` / 日历 `result: []` | `ErrEmptyResult` | 否 | 无 |
| 能解析但关键字段缺失（`asyncResultMap` 不存在、`data.flight` 非数组） | `ErrUpstreamChanged` | 否 | 需修代码；计入熔断 |
| `code=8` 或响应是登录页 HTML | `ErrCredentialInvalid` | **否** | **重新登录一次**（`flight-mcp auth reauth qunar_list`）——唯一需要动凭证的一类 |
| `code=7` / `bstatus.code=10004` / 出现滑块验证码 | `ErrHumanChallenge` | **否** | 人工过一次验证 |
| `code=-1` / `bstatus.code=1999` | `ErrSignatureInvalid` | **否**（HTTP 层） | **不用换 cookie**；sidecar 层换会话整体重跑一次 |
| `bstatus.code=-50` | `ErrUpstreamParamInvalid` | 否 | 无 |
| 飞猪 x5：非 `jsonp` 开头 / captcha / punish | `ErrRiskControl` | **否** | 人工验证或稍后再试 |
| HTTP 5xx / 网络错误 / 超时 | `ErrUpstreamUnavailable` / `ErrTimeout` | **是，退避重试 2 次** | 无 |

**判定优先级（PRD v1.4：风控优先）**：**风控信号（`code=7` / `bstatus.code=10004` / 滑块 / x5）→ `ChallengeRequired`** → `code=8`/登录页 HTML → `ErrCredentialInvalid`（`CredentialExpired`）→ `code=-1`。上游同时给出风控信号与失效信号时**按风控算**。把 `code=-1` 误报成「cookie 失效」最伤：会让用户反复换 cookie，而真实原因是签名/上下文问题。

**重试边界**：4xx、限流、人机验证一律不重试；5xx / 超时退避重试 **2 次**。`ErrSignatureInvalid` 的「换会话重试」发生在 **sidecar 层**（整个「注入→导航→签名→请求」重跑一次），不是 HTTP 层重试。

**判活**：权威判据是服务端 `code=0`（不是页面渲染特征，未登录时页面也会渲染价格日历）；一次成功查询后缓存判活结果 5 分钟。

---

## 3. MCP 工具清单（8 个，名称固定）

官方 MCP Go SDK：`github.com/modelcontextprotocol/go-sdk` v1.9.0。

### 3.0 契约以 PRD v1.4 为准（D11 / D12）

- **工具清单 = 8 个 MCP 工具 + 1 个 CLI 子命令**：PRD §4.1–§4.8 的 7 个原工具 + `reauth_channel`（§4.8，owner 的 CDP 登录决定带来的第 8 个）；`flight-mcp auth status` 仍是 CLI，**不是**第 9 个工具。⚠️ **D5「7 个固定工具名」据此修订为 8 个**（待 PM 确认）。
- **统一响应包络**：所有工具返回 `{ "ok": true, "data": { ... } }` 或 `{ "ok": false, "error": "<人类可读原因>", "errorType": "<PRD 枚举>" }`。**业务失败用 `ok=false` + errorType 表达，handler 仍返回 nil error**；MCP 层的 `IsError` 只留给协议级/内部异常。
- **errorType 枚举照 PRD §4.0**，Go 哨兵错误的映射见 §2.2。
- **coverage 四集合**：`channelsQueried` / `channelsSucceeded` / `channelsFailed[]` / `channelsSkipped[]`。鉴权渠道没凭证 → `channelsSkipped`（errorType=`CredentialRequired`），**不是失败**。
- **报价集合字段名 = `quotes[]`，元素类型名 = `Quote`**（PRD 当前写的是 `offers[]` / `Offer`，产品侧改文案中）。四个口径字段 `kind` / `priceBasis` / `comparable` / `note` 挂在**每条 Quote** 上（Quote 级，不放 response 级）。
- **入参字段名照 PRD**：`dep` / `arr` / `date` / `tripType`（v1 只认 `"oneway"`，其他值 `InvalidArgument`）/ `passengers{adult,child,infant}` / `cabin` / `maxPrice` / `limit`（默认 30）/ `channels` / `allAirports`（**默认 true**，否则会系统性偏高）/ `includeRaw`（默认 false）。传入未定义参数 → `InvalidArgument`，**不静默接受**。
- **金额单位**：内部一律整数分存储与运算，输出按 PRD 转成**元**（`totalPrice` / `price` / `tax`），且 `price + tax` 必须等于 `totalPrice`（误差 ≤ 0.01）。


```go
srv := mcp.NewServer(&mcp.Implementation{Name: "flight-mcp", Version: "0.1.0"}, nil)
mcp.AddTool(srv, &mcp.Tool{Name: "search_flights_multi_source", Description: "..."},
    func(ctx context.Context, req *mcp.CallToolRequest, in MultiSourceInput) (*mcp.CallToolResult, MultiSourceOutput, error) { ... })
srv.Run(ctx, &mcp.LoggingTransport{Transport: &mcp.StdioTransport{}, Writer: os.Stderr})
```

- 入参/出参结构体用 `json` + `jsonschema:"..."` tag，SDK 自动生成 JSON Schema 并**自动校验入参**。
- 输出走 `StructuredContent`（SDK 自动填充），同时带 `Content` 文本摘要。
- **错误语义**：SDK 在 handler 返回 `error` 时自动置 `IsError=true` 并把错误文本放进 `Content`（不作 JSON-RPC 协议错误），LLM 能看到失败并自行纠正。**业务错误一律返回 `error`，不要手工拼 `CallToolResult{IsError:true}`。**

### 3.1 `search_flights_multi_source` — 多渠道比价并升序 ★核心

**入参**（字段名照 PRD §4.1）：`dep`/`arr`（必填）、`date`（必填）、`tripType`（默认 `"oneway"`，v1 只实现单程）、`passengers{adult,child,infant}`（默认 `{adult:1,child:0,infant:0}`，只用 adult）、`cabin`（默认 null）、`maxPrice`（默认 null）、`limit`（默认 30）、`channels`（默认 A 类三个全开 + B 类 `qunar_list` **凭证就绪即加入**）、`allAirports`（**默认 true**）、`includeRaw`（默认 false）。**不接受任何凭证参数**（cookie/token/session），传入未定义参数 → `InvalidArgument`。

**出参**

```jsonc
{
  "ok": true,
  "data": {
    "query": { "dep": "北京", "arr": "杭州", "date": "2026-12-21", "tripType": "oneway",
                "passengers": { "adult": 1, "child": 0, "infant": 0 } },
    "quotes": [                      // 已按 totalPrice 严格升序
      { "channel": "qunar_lowprice", "channelLabel": "去哪儿低价库",
        "kind": "route_min", "detailLevel": "lowest",
        "priceBasis": "tax_included", "comparable": false,
        "totalPrice": 310.00, "price": 310.00, "tax": 0.00, "priceBreakdownKnown": false,
        "currency": "CNY", "passenger": { "adult": 1, "child": 0, "infant": 0 },
        "cabin": null, "flightNo": null, "segments": [], "stops": null,
        "totalDurationMin": null, "bookable": false, "stale": false,
        "observedAt": "2026-12-05T10:12:03+08:00",
        "note": "去哪儿为航线级聚合参考价，新机场可能偏高" },
      { "channel": "fliggy_domestic", "channelLabel": "飞猪国内",
        "kind": "flight_detail", "detailLevel": "list",
        "priceBasis": "tax_unknown", "comparable": false,
        "totalPrice": 455.00, "price": null, "tax": null, "priceBreakdownKnown": false,
        "currency": "CNY", "passenger": { "adult": 1, "child": 0, "infant": 0 },
        "cabin": "经济舱", "flightNo": "MF8130",
        "segments": [ { "flightNo": "MF8130", "depAirport": "PKX", "arrAirport": "HGH",
                        "depTime": "2026-12-21 21:35", "arrTime": "2026-12-21 23:55",
                        "stops": 0 } ],
        "stops": 0, "totalDurationMin": 140, "bookable": false, "stale": false,
        "observedAt": "2026-12-05T10:12:03+08:00",
        "note": "飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价" }
    ],
    "cheapest": null,                // 只能落在 comparable=true 的报价上；可比子集为空 → null
    "cheapestAny": {                 // 列表里价格最低的一条（任何 kind），带 kind 与 note
      "channel": "qunar_lowprice", "kind": "route_min", "totalPrice": 310.00,
      "priceBasis": "tax_included", "comparable": false,
      "note": "去哪儿为航线级聚合参考价，新机场可能偏高"
    },
    "priceRange": { "min": 310.00, "max": 455.00, "spread": 145.00 },
    "coverage": {
      "channelsQueried": ["qunar_lowprice", "fliggy_domestic", "fliggy_intl_calendar"],
      "channelsSucceeded": ["qunar_lowprice", "fliggy_domestic"],
      "channelsFailed": [ { "channel": "fliggy_intl_calendar", "errorType": "RateLimited",
                            "message": "...", "retryAfterSec": 300 } ],
      "channelsSkipped": [ { "channel": "qunar_list", "errorType": "CredentialRequired",
                             "message": "本次比价未包含去哪儿列表渠道——它需要你的登录 cookie；提供后可以给出完整航班明细。" } ],
      "depAirportsQueried": ["PEK", "PKX"],
      "arrAirportsQueried": ["HGH"],
      "partial": true,
      "note": "去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高"
    },
    "notes": ["价格为查询时刻报价，不保证可出票"],
    "dataEmpty": false
  }
}
```

**`cheapest` 与 `cheapestAny` 的产出条件（D14）**：
- `cheapest`：**只在 `comparable=true` 的报价里选**（取 `totalPrice` 最小的那条）；可比子集为空 → `cheapest = null`。Step 3 钉死飞猪国内税口径后，`fliggy_domestic` 的 `priceBasis` 从 `tax_unknown` 变成 `tax_included`、`comparable` 变 true，`cheapest` 才有值。
- `cheapestAny`：**列表里价格最低的一条**（任何 `kind` 都算），必须带 `kind` 与 `note` —— 用来把「更低但口径/粒度不可比」的价显式点出来（例如去哪儿低价库的航线级价常常更低），而不是把它藏起来。
- `comparable=false` 的报价**照常出现在 `quotes[]` 里并按价格升序**，只是不给「最便宜」结论。
- 两个字段都由 `internal/price` 的选择函数产出，聚合层只调用（§6.1 规则 4、7）。

**coverage 四集合的口径与三条不变式**（owner 2026-12-05 追加拍板，测试侧 §1.2.2 已写死）：

1. **`channelsQueried` = 本次「实际发起请求」的渠道**（不是"本次覆盖的渠道"）。
2. **不变式一**：`channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、两两互斥）。
3. **不变式二**：`channelsSkipped ∩ channelsQueried == ∅` —— 无凭证的鉴权渠道**只在 `channelsSkipped`**（`reason=no_credential`、诊断 errorType=`CredentialRequired`），既不在 `channelsQueried`、也不在 `channelsFailed`（被跳过就是没发起过请求）。
4. **不变式三**：`AllChannelsUnavailable` **只在「实际尝试的渠道非空且全部失败」**时触发；被跳过的渠道不参与这个判定。

**错误语义**
- 入参非法 → `ok=false`，`errorType=InvalidArgument`。
- **部分渠道失败或跳过 → 仍 `ok=true`**，在 `coverage.channelsFailed[]` / `coverage.channelsSkipped[]` 里逐条列出。鉴权渠道无凭证走 `channelsSkipped`，**绝不让整次比价失败**。
- 全部渠道失败 → `ok=false`，`errorType=AllChannelsUnavailable`。
- 所有渠道都无价 → `ok=true`、`quotes=[]`、`dataEmpty=true`（**无数据不是失败**）。

### 3.2 `search_airports` — 查机场码

**入参**：`city`（必填）、`channel`（默认 `qunar_airport_suggest`）。
**出参**：`{ "query", "primary", "airports": [{ "code", "name", "placeType", "city", "iataHint" }], "byChannel": { "qunar_airport_suggest": [...], "fliggy_domestic": [{ "code", "name", "iata" }] } }`

**`placeType`**（取值 `city` / `airport` / `other`）是机场码解析自己的字段，**与报价对象上的 `kind`（`route_min` / `flight_detail`）不是一回事**：前者说「这是城市聚合码还是单个机场」，后者说「这条报价是航线级还是航班级」。PRD 里 `search_airports` 的 `kind` 已改名为 `placeType`，避免同名不同义。

要点：去哪儿 `type=1` 城市聚合码（约定等于主机场码：北京→PEK、上海→SHA、成都→CTU、重庆→CKG），`type=7` 是该城市下的单个机场。飞猪城市码是**自有编码，与 IATA 不一致**（西安 `SIA`/IATA `XIY`；北京 `BJS`），`byChannel` 必须同时给飞猪码与 IATA 对照。

### 3.3 `compare_itinerary_options` — 多段中转方案比价

**入参**：`from`、`to`、`date`、可选 `via`、`max_stops`（默认 2）、`max_duration_min`、`limit`（默认 20）、`channels`。
**出参**：`{ "plans": [{ "rank", "totalPriceCents", "totalDurationMin", "stops", "segments": [{ "channel", "flightNo", "depAirport", "arrAirport", "depTime", "arrTime", "priceCents" }], "via": [], "comparable" }], "channelsFailed": [], "scope": "singleChannel" }`

**范围**：v1 的中转方案 = **单渠道内的中转航班**（飞猪 `stop>0`）。去哪儿低价库不区分直飞/中转。**跨渠道拼接中转**（去哪儿段 A + 飞猪段 B）需要逐段取价 + 时序衔接校验，列 v2。

### 3.4 `suggest_itinerary_variants` — 行程候选生成与判定 ★领域层入口

见 §4。**入参只允许阈值与行程腿，不允许任何价格/日期入参**（A3）。

### 3.5 `search_flight_details` — 单渠道完整航班明细

**入参**：`from`、`to`、`date`、`channels`（默认飞猪国内 + 已启用的鉴权渠道）、`exclude_auth_channels`（默认 false，A1/D8）、`max_price`、`limit`。
**出参**：`{ "count", "minPriceCents", "maxPriceCents", "flights": [{ "flightNo", "airline", "depAirport", "depAirportName", "depTerm", "depTime", "arrAirport", "arrAirportName", "arrTerm", "arrTime", "stops", "flightType", "cabinType", "priceCents", "discount" }] }`

### 3.6 `search_cheapest_dates` — 按日期区间找更便宜日期

**入参**：`from`、`to`、`start_date`、二选一 `days`（1..31）或 `end_date`、可选 `channels`、`exclude_auth_channels`、`limit`。
**出参**：

```jsonc
{
  "dates": [ { "date": "2026-12-21", "channel": "qunar_lowprice", "totalPriceCents": 31000, "rank": 1 } ],
  "cheapestDate": "2026-12-21",
  "minPriceCents": 31000,
  "curve": [ { "date": "2026-12-20", "priceCents": 45500 } ],
  "datesCovered": ["2026-12-20", "2026-12-21"],
  "datesNotCovered": [
    { "date": "2026-12-22", "status": "not_covered", "channel": "fliggy_intl_calendar",
      "reason": "rateLimited", "message": "飞猪国际日历约 5 分钟仅放行 1 次请求，本次未覆盖该日期" }
  ],
  "channelsFailed": []
}
```

**国际渠道**走同一个工具，内部标 experimental；**不单独设 `search_international_calendar`**（PM 定）。国际日历一次只回 7 天且有 5 分钟配额 → 必须串行 + 300s 冷却。

### 3.7 `check_channel_health` — 渠道健康与凭证状态

**出参**：`{ "channels": [{ "channel", "enabled", "requiresCredential", "credentialPresent", "credentialFingerprint", "lastSuccessAt", "lastError", "circuitState", "quotaNextAvailableAt", "experimental" }] }`

**不输出 cookie 值**，只输出指纹（`sha256[:8]`）。

### 3.8 `flight-mcp auth status`（CLI，非 MCP 工具，A2）

渠道 / 有无凭证 / 指纹 / 上次判活时间与结果 / 判活结果缓存 5 分钟。**不展示 cookie**。

**统一错误码枚举**（出参与日志共用）：
`invalidInput` / `noCredential` / `channelUnavailable` / `rateLimited` / `credentialInvalid` / `humanChallenge` / `signatureInvalid` / `riskControl` / `emptyResult` / `upstreamChanged` / `timeout` / `internal`

---

## 4. 领域层：行程候选生成与判定（`internal/suggest`）

**这是 skill 的前置依赖，落在领域层而不是 skill 里。** 三层单向依赖：`SuggestEngine.Suggest(legs, index)` 纯函数 ← `PriceIndex` 由聚合层填充 ← 工具层只做校验与序列化。

```go
package suggest

// Leg 一段行程候选（一条腿 = 一个航段或一段中转安排）
type Leg struct {
    LegID       string
    FromCity    string
    ToCity      string
    FromCountry string
    ToCountry   string
    DepartAt    time.Time
    ArriveAt    time.Time
    DurationMin int
    LayoverMin  int          // 中转停留分钟数
    Stays       []Stay       // 每城停留
    TotalDays   int
    Channel     channel.ChannelID
    Date        string       // YYYY-MM-DD
    PriceCents  int64
    HasRealTime bool         // 是否拿到真实时刻（R-10）
}

// Stay 一城停留
type Stay struct {
    City    string
    Country string
    Hours   int
}

// PriceIndex 价格索引：领域层能引用的**唯一**价格与日期来源
type PriceIndex struct {
    entries map[string]IndexEntry // key = from|to|date
}

type IndexEntry struct {
    Date       string
    PriceCents int64
    Channel    channel.ChannelID
    Kind       channel.OfferKind
}

// Config 阈值。skill 只能调这里的数字。
type Config struct {
    MinSavingsCents         int64 // R-1  ≥ 100 元
    MaxDurationDeltaMin     int   // R-2  ≤ 180 分钟
    MinLayoverMin           int   // R-3  ≥ 90 分钟
    MaxLayoverMin           int   // R-4  ≤ 300 分钟
    MinStayHours            int   // R-5  ≥ 12 小时
    MaxDateShiftDays        int   // R-9  ±3 天
    AbsoluteMaxDateShiftDays int  // R-9  绝对上限 7 天
}

// Violation 违反的软约束
type Violation struct {
    Rule    string `json:"rule"`    // "R-1" ...
    Field   string `json:"field"`
    Message string `json:"message"`
}

// Suggestion 一条候选建议
type Suggestion struct {
    LegID      string     `json:"legId"`
    Date       string     `json:"date"`
    PriceCents int64      `json:"priceCents"`
    Channel    channel.ChannelID `json:"channel"`
    MeetsConstraints bool  `json:"meetsConstraints"`
    Violations []Violation `json:"violations"`
    NeedsUserConfirmation bool `json:"needsUserConfirmation"` // R-10
    Note       string     `json:"note,omitempty"`
}

type Engine struct{ cfg Config }

func New(cfg Config) *Engine
// Suggest 是纯函数：同输入同输出，不含时间/随机/IO 依赖。
func (e *Engine) Suggest(legs []Leg, index *PriceIndex) ([]Suggestion, error)
```

### 4.1 规则表

| 规则 | 内容 | 性质 | 违反时的行为 |
|---|---|---|---|
| R-1 | 省够钱 ≥ 100 元（`MinSavingsCents=10000`） | 软 | 记 `Violation{Rule:"R-1"}`，`meetsConstraints=false` |
| R-2 | 时长增量 ≤ 180 分钟 | 软 | 记 violation |
| R-3 | 中转区间 ≥ 90 分钟 | 软 | 记 violation |
| R-4 | 中转区间 ≤ 300 分钟 | 软 | 记 violation |
| R-5 | 每城停留 ≥ 12 小时 | 软 | 记 violation |
| R-6 | 总天数不减 | **硬** | 直接过滤，不进候选 |
| R-7 | 国家集合不变 | **硬** | 直接过滤 |
| R-8 | 首末城市固定 | **硬** | 直接过滤 |
| R-9 | 日期平移 ±3 天（绝对上限 7 天） | 软 | 超出 `MaxDateShiftDays` 记 violation；超过 `AbsoluteMaxDateShiftDays` 直接过滤 |
| R-10 | 拿不到真实时刻则不自动采纳 | 转态 | `NeedsUserConfirmation=true`，不自动采纳 |

**判定顺序**：先硬过滤（R-6/R-7/R-8 + R-9 绝对上限）→ 再索引校验（三条不变式）→ 再软规则打标。

### 4.2 三条不变式（测试锁死）

1. **I-1 真实性**：建议里出现的 `priceCents` 与 `date` 必须**真实存在于 `PriceIndex`**。`Suggest` 在产出前逐条回查索引；查不到的建议**直接丢弃**（不是打 violation），保证 skill 拿不到编造的数字。
2. **I-2 非空**：每条产出的建议 `priceCents > 0` 且 `date` 非空。`Suggest` 拒绝 `priceCents <= 0` 的输入腿。
3. **I-3 确定性**：同输入同输出。实现约束：不遍历 map 输出（所有 map 迭代前先排序 key）、不引入 `time.Now()` / 随机源、输出排序带稳定 tie-break（先按 `PriceCents` 升序，再按 `LegID` 字典序）。

### 4.3 skill 与领域层的边界

- skill **只能调阈值**（`Config`）与传入腿；
- skill **不得自造价格数字**——价格与日期只能来自 `PriceIndex`，由聚合层从真实渠道查询填充；
- `meetsConstraints` 与 `violations[]` 由领域层给出，skill 原样透传给用户，不自行改写；
- R-10 的候选以 `needsUserConfirmation=true` 呈现，**不自动采纳**。

---

## 5. HTTP 客户端层、token 与 sidecar 协议

### 5.1 HTTP 客户端层

```go
package httpx

type Config struct {
    Timeout        time.Duration
    TotalTimeout   time.Duration
    Retries        int                      // 默认 2（仅 5xx / 网络错误 / 超时）
    Backoff        func(attempt int) time.Duration // 指数退避 + full jitter
    MinInterval    time.Duration            // 同渠道最小请求间隔
    MaxConcurrency int                      // 渠道内 = 1；渠道间 ≥ 2（§6.4）
    UserAgent      string
    DefaultHeaders map[string]string
}

func New(cfg Config) *Client
func (c *Client) Do(ctx context.Context, r *Request) (*Response, error)
func (c *Client) GetJSON(ctx context.Context, url string, q url.Values) (json.RawMessage, error)
func (c *Client) PostJSON(ctx context.Context, url string, body any) (json.RawMessage, error)
```

**行为约定**

- **超时**：单次尝试超时 + 整体预算双保险；`context` 取消能立刻中断。
- **重试**：**只对 5xx / 网络错误 / 超时重试，退避重试 2 次**；**4xx、限流、人机验证一律不重试**（PM 硬要求）。
- **退避**：`base * 2^attempt` × full jitter，避免多进程同时打点。
- **节流**：`MinInterval` 用令牌桶实现（**不是 sleep**），避免长尾请求卡住 goroutine。
- **固定头**：
  - 通用：`User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36`、`Accept: application/json, text/javascript, */*; q=0.01`、`Accept-Language: zh-CN,zh;q=0.9`
  - 去哪儿低价：`Referer: https://m.flight.qunar.com/h5/flight/`
  - 飞猪国内：`Referer: https://sjipiao.fliggy.com/homeow/trip_flight_search.htm?tripType=..&depCity=..&arrCity=..&depDate=..`（Referer 必须带对城市/日期，否则城市校验失败）
  - 飞猪国际日历：`Referer: https://sijipiao.fliggy.com/`
  - 列表类：额外 `Origin` + `X-Requested-With: XMLHttpRequest`
- **JSONP 解析**（`httpx/jsonp.go`）：
  1. 整体是合法 JSON → 直接解；
  2. 否则找第一个 `(` 与最后一个 `)` 剥壳再解；
  3. **必须容忍 `null(` 前缀**——飞猪 `r.fliggy.com/recommend/inter/nearby` 实测返回 `null({"data":[...],"status":200})`；
  4. **必须修复裸数字 key**：飞猪国际 poller 的 JSONP 含 `{1:"..."}` 这种 JS 允许、JSON 不允许的写法（`scripts/x5/fliggy_intl_session.js` 用 `body.replace(/([{,])(\d+):/g,'$1"$2":')` 兜过）→ Go 侧解析前做同样修复或用宽松解码器。**一漏就整条国际线挂掉**；
  5. 解不出 → `ErrUpstreamChanged`（**绝不静默返回空**）。

### 5.2 token 层

**已更正**：`getAsyncPrice` **不需要** token 或签名（`docs/qunar-flight-feasibility.md`：body 里 `price`/`jumpUrl` 传占位值即可；原产品规格写错）。

需要 Bella 签名的是**列表接口** `touchInnerList`，其签名链路（`pre`/`wps`/`csht`/随机 hex token 头 + `Bella`）**整体走 sidecar**，Go 不复现。

因此 **v1 的 token 层只保留飞猪 mtop 预留，真要用 mtop 时才实现**：

```go
package token

type Provider interface {
    Get(ctx context.Context) (string, error)
    Invalidate(ctx context.Context) error
}
```

（`Provider` 接口 + 缓存在 Step 1 落地，**mtop 实现推迟**到真的要调 `h5api.m.fliggy.com` 时；国内现用接口免签名。）

### 5.3 sidecar 协议（Go ↔ Node）

```go
package sidecar

type Request struct {
    JSONRPC string `json:"jsonrpc"`
    ID      int    `json:"id"`
    Method  string `json:"method"`   // "qunar.list"
    Params  any    `json:"params"`
}

type Response struct {
    JSONRPC string `json:"jsonrpc"`
    ID      int    `json:"id"`
    Result  *Result `json:"result,omitempty"`
    Error   *RPCError `json:"error,omitempty"`
}

type Result struct {
    OK                bool            `json:"ok"`
    Code              int             `json:"code"`
    Flights           []json.RawMessage `json:"flights"`
    CookieFingerprint string          `json:"cookieFingerprint"`
}

type RPCError struct {
    Code      string `json:"code"`   // CREDENTIAL_INVALID / HUMAN_CHALLENGE / SIGNATURE_INVALID / ...
    Message   string `json:"message"`
    Retryable bool   `json:"retryable"`
    UserAction string `json:"userAction"` // reprovide_cookie / manual_verify / none
}
```

- 凭证**只出现在 Go → Node 一个方向**的 `params.credential`；Node **不回传 cookie**，只回传 `cookieFingerprint`（`sha256(cookie串)[:8]`）。
- sidecar 由 Go 托管为子进程，stdio JSON-RPC，**不走网络栈**，凭证不出本机进程边界。
- Node 侧禁打 `params.credential`、请求头 `Cookie`、`Bella`/`pre` 全文（归档脚本是抓包用途，会打印请求头与 cookie 名，落地时必须删掉这些输出）。

---

## 6. 价格归一化与排序口径

### 6.1 统一口径

```go
package price

// PriceBasis 是含税口径。**人话描述归 note，不进枚举**（owner 定稿）。
type PriceBasis string
const (
    PriceBasisTaxIncluded PriceBasis = "tax_included"
    PriceBasisTaxExcluded PriceBasis = "tax_excluded"
    PriceBasisTaxUnknown  PriceBasis = "tax_unknown"  // 未实测确证（Step 3 回填前）
)

// Kind 是报价粒度（Quote 级）。
type Kind string
const (
    KindRouteMin     Kind = "route_min"      // 航线级聚合最低价，无航班号无时刻
    KindFlightDetail Kind = "flight_detail"  // 航班级明细价，含航班号/时刻/舱位
    KindUnknown      Kind = "unknown"        // 未归类 —— 出现即视为 bug
)

type Quote struct {
    // 内部一律整数分存储与运算；输出时转成元（PRD §3.2）
    TotalPriceCents     int64
    PriceCents          int64   // 票面；未知为 -1（输出 null）
    TaxCents            int64   // 税费；未知为 -1（输出 null）
    PriceBreakdownKnown bool
    Currency            string      `json:"currency"`      // "CNY"
    PriceBasis          PriceBasis  `json:"priceBasis"`
    Kind                Kind        `json:"kind"`
    DetailLevel         string      `json:"detailLevel"`   // list / lowest / calendar
    Comparable          bool        `json:"comparable"`
    Note                string      `json:"note"`
    Cabin               string      `json:"cabin"`         // "" = 未知
    CabinUnknown        bool        `json:"cabinUnknown"`
    Passenger           string      `json:"passenger"`     // "adult"
    FlightNo            string      `json:"flightNo"`
    Stops               int         `json:"stops"`         // 未知为 -1
    TotalDurationMin    int         `json:"totalDurationMin"` // 未知为 -1
    Bookable            bool        `json:"bookable"`      // 首批全部 false
    Stale               bool        `json:"stale"`         // 缓存命中必须 true
    ObservedAt          time.Time   `json:"observedAt"`
    Raw                 json.RawMessage `json:"raw,omitempty"` // 仅 includeRaw=true 时下发
}
```

**规则**

1. **一律用整数「分」存储与运算**，输出时转元。绝不用 float 比价。`price + tax` 必须等于 `totalPrice`（误差 ≤ 0.01）。
2. **含税成人总价 = 唯一可比口径**（D3）。
3. **可比性判定（唯一表达式，测试按它写断言；owner / PM 最终定稿 D13）**：

```
comparable = (kind == flight_detail) && (priceBasis == tax_included)
```

   - **`tax_excluded` 与 `tax_unknown` 都不可比**（上一版是 `!= tax_unknown`，已收紧）；
   - **附加条件只允许让 comparable 更容易为 false，不得更容易为 true**（如再叠 `currency == "CNY" && passenger == "adult"`）；
   - **`route_min` 类渠道恒 `false`**（`qunar_lowprice` 去哪儿低价库、`fliggy_intl_calendar` 国际日历），**与税口径是否确证无关** —— 两条理由分开记：前者是**粒度不同 + 新机场覆盖缺口**（PKX/PVG/TFU 在低价库里查不到、价格系统性偏高，混排会把「查不到」误读成「更贵」），后者是**粒度不同**（日期级、无航班明细、无起降时刻）；
   - `qunar_list` 恒 `false`（端到端从未打通、到手价口径未确证）；
   - 归一化时口径未确证的渠道必须写 `priceBasis = tax_unknown`（**不得**先按含税处理再补 note）；
   - `comparable=false` 的报价**照常返回并按价格升序排列**，但**不进 `cheapest` 结论**，只在 `quotes[]` 里列出并带 `note`；`cheapest` 只能落在 `comparable=true` 的报价上。
4. **判定只留一处实现**：`internal/price` 出 `comparable`（函数 + per-channel 常量表），`aggregate` 包**不得**再写一份判定 —— 否则两处会漂移，测试也锁不住。
   **公式的单一事实源 = `reference/channel-facts.yaml` 的 `meta.comparable_formula`**（测试侧 TC-AC2-10① 按它求值，用例与实现都从 yaml 取，不各自推导、不在用例里另写一份公式）。落地方式：Go 侧公式写在 `internal/price` 里可读可测，**另加一条契约测试**读 yaml 的 `meta.comparable_formula` 并断言与实现一致 —— yaml 不一致时测试失败并提示 yaml 待更新（yaml 属迁移 worker 的路径，不在实施侧白名单）。
5. **每渠道一个 `priceBasis` 常量**（单一常量 + 契约测试锁死）：口径未确证的渠道一律 `tax_unknown`，实测确证后只改这一处常量。
6. **JSON 字段名固定**：`kind` / `priceBasis` / `comparable` / `note` 四件套都在**每条 Quote** 上（Quote 级，不在 response 级）。集合字段名 `quotes[]`，元素类型名 `Quote`。
7. **两个"最便宜"字段（D14）**：
   - `cheapest`：**只在 `comparable == true` 的报价里选**（取 `totalPrice` 最小）；可比子集为空 → `cheapest = null`；
   - `cheapestAny`：**列表里价格最低的一条**（任何 `kind` 都算），必须带 `kind` 与 `note` —— 用它把「去哪儿更低但口径/粒度不可比」的价**显式暴露**出来，而不是藏起来；
   - 两者都由 `internal/price` 提供选择函数，聚合层只调用。

### 6.2 各渠道到统一口径的映射

| 渠道（权威 ID） | kind | detailLevel | 原始字段 | `priceBasis`（每渠道一个常量） | comparable | 固定 note |
|---|---|---|---|---|---|---|
| `qunar_lowprice`（去哪儿免签名低价库 `getAsyncPrice`） | `route_min` | `lowest` | `data.asyncResultMap[flightCode].price`（**字符串**） | `tax_included`（已核实：广州→西安 329 与真实列表页一致） | `false`（route_min 恒不可比） | 去哪儿为航线级聚合参考价，新机场可能偏高 |
| `qunar_list`（去哪儿登录态列表，sidecar） | `flight_detail` | `list` | `data.flights[].price` | `tax_unknown`（登录态列表含税口径**未实测确证**；Step 7 实测后回填） | `false` | 来自登录态渠道，口径待实测确证；与航线级聚合价口径不同，可能更低 |
| `fliggy_domestic`（飞猪国内 `searchow`） | `flight_detail` | `list` | `data.flight[].cabin.price`（兜底 `ticketPrice` → `buildPrice`） | `tax_unknown`（**待实测确证**，见 §6.5；Step 3 实测确证为含税后回填 `tax_included`） | `false`（口径未确证；**Step 3 确证为含税后自动变 `true`** —— kind 已是 flight_detail） | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |
| `fliggy_intl_calendar`（飞猪国际低价日历） | `route_min` | `calendar` | `result[].price`（票面）+ `result[].tax`（税费） | `tax_excluded`（票面与税**分开给**，`totalPrice = price + tax`；照 PRD §3.2 与 TC-AC2-9） | `false`（route_min 恒不可比） | 日期粒度最低价，无起降时刻，仅供国际线日期级比价 |
| `fliggy_intl_detail`（飞猪国际明细 poller，**二期、仅 sidecar**） | `flight_detail` | `list` | `data.flightItems[].adultPrice` + `adultTax`（**单位分**） | `tax_excluded`（成人价与税分开给，`totalPrice = adultPrice + adultTax`） | `false`（D13：`tax_excluded` 不可比；且不进 v1 主链路） | 国际线明细级报价（fixture 回放口径） |

**归一化要点**：一律整数分（`TotalPriceCents = atoi(price)*100` 之类），输出转元；渠道只给单值时 `tax=0` 且 `priceBreakdownKnown=false`；`price + tax` 必须等于 `totalPrice`（误差 ≤ 0.01）；去哪儿低价库 `Fare/Tax = -1`（未知）且 `CabinUnknown=true`。

**每渠道一个 `priceBasis` 常量**（`internal/price`，Step 1 建表、Step 3 / Step 7 实测后回填；**契约测试锁死**；`comparable` 由这张表 + `kind` 推导，**不要在别处再写判定**）：

```go
// internal/price/basis.go
var channelPriceBasis = map[channel.ChannelID]PriceBasis{
    channel.ChannelQunarLowprice:      PriceBasisTaxIncluded, // 已核实含税；但 kind=route_min → comparable 恒 false
    channel.ChannelQunarList:          PriceBasisTaxUnknown,  // Step 7 实测后回填；口径未确证 → comparable false
    channel.ChannelFliggyDomestic:     PriceBasisTaxUnknown,  // Step 3 实测确证为含税后改 tax_included → comparable 自动变 true
    channel.ChannelFliggyIntlCalendar: PriceBasisTaxExcluded, // 票面与税分开给，totalPrice = price + tax；route_min → comparable 恒 false
    channel.ChannelFliggyIntlDetail:   PriceBasisTaxExcluded, // 二期，fixture 回放口径；tax_excluded → comparable false
}
```

**route_min → comparable=false 是口径与粒度问题，不是缺陷**：`qunar_lowprice` 是「某航线当日最低含税价」（无航班号、无时刻），`fliggy_domestic` 是「某条航班价」，两者不是同一个东西，**即使两边口径都确证了也不可比**；国际日历更是日期级、无航班明细、无起降时刻。它们照常出现在 `quotes[]` 里并按价格升序，**并由 `cheapestAny` 显式点名最低的那条**，只是不进 `cheapest` 结论。

**yaml 与本表的一致性**：`reference/channel-facts.yaml` 的 `cross_channel` 里原本把 `qunar_lowprice` / `fliggy_intl_calendar` 标成 `comparable: true`，迁移 worker 正在按新公式重填（改成 `false`，并新增 `meta.comparable_formula`）。Step 1 落地时若 yaml 还是旧值，**以本节公式为准**，并在提交说明里记下 yaml 待改。

### 6.3 跨渠道可比性（五个对齐点）

1. **机场口径**：去哪儿按机场对（`PEK_HGH`），飞猪按城市（`BJS`→`HGH`）。北京大兴 `PKX` 去哪儿低价库查不到 → 去哪儿价格**系统性偏高**。缓解：`all_airports=true` 枚举城市下所有机场组合取最低，并在 `notes` 固定提示。
2. **粒度**：去哪儿是**航线级**最低价（`kind=route_min`，无航班号无时刻），飞猪是**航班级**明细价（`kind=flight_detail`）。两者并列靠 `kind` 区分；`route_min` **不进 `cheapest` 结论**（§6.1 规则 3）。
3. **舱位**：去哪儿不返回舱位 → `CabinUnknown=true`，它是「全舱位最低价」。若调用方指定 `cabin=business`，去哪儿报价**不参与**该舱位排序，并在 `channelsOk` 标注「该舱位去哪儿无数据」。
4. **乘客**：只比成人。儿童/婴儿票 v1 不比。
5. **时间**：每个 `Offer` 带 `queriedAt`；顶部给 `queriedAt` 与「价格为接口当前报价，不保证可出票」。

### 6.4 排序规则（硬要求）

- **排序键 = `totalPrice` 升序**（用户要的就是价格低的排前面）；同价按 `totalDurationMin` 升序（`null` 排最后）；仍同价按 `channel` 字典序，保证稳定可测。
- **两个"最便宜"字段不改变排序**：`cheapest` 只在 `comparable=true` 里选（空 → `null`）；`cheapestAny` = 全列表最低的那条（任何 `kind`，带 `kind` 与 `note`）。列表**始终输出全部报价**并按价格升序。
- **每条 `Quote` 必须带 `kind`、`priceBasis`、`comparable`、`note`**（Quote 级四件套）。
- **`note` 非空条件**：`comparable=false` 或 `kind=route_min` 时 `note` **必须非空**。
- **固定 note 文案**（逐字不改，与 §6.2 表一致）：
  - `qunar_lowprice`：`去哪儿为航线级聚合参考价，新机场可能偏高`
  - `qunar_list`：`来自登录态渠道，口径待实测确证；与航线级聚合价口径不同，可能更低`
  - `fliggy_domestic`（口径未确证前）：`飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价`
  - `fliggy_intl_calendar`：`日期粒度最低价，无起降时刻，仅供国际线日期级比价`
  - `fliggy_intl_detail`：`国际线明细级报价（fixture 回放口径）`
- **并发度**：**渠道内并发度 = 1**（同一渠道的请求串行，避免触发风控）；**渠道间并发度 ≥ 2**（不同渠道并行）。由 `aggregate` 用 per-channel 的 `httpx.Client{MaxConcurrency:1}` + 跨渠道 goroutine + 全局信号量实现。

### 6.5 飞猪含税口径 —— 必须钉死的点（Step 3 第一件事）

`cabin` 里同时有 `price` / `ticketPrice` / `buildPrice` 三个数。**至今没有实测结论**，规格里写的「含税」是**未验证假设**。若 `price` 只是票面价，飞猪的数会**系统性低于**去哪儿含税价，排序全错。

**必须做的事**：
1. 抓一次真实响应，把三者关系与含税口径写进 `docs/fliggy-price-basis.md`；
2. 在 `internal/price/normalize.go` 里做成**单一常量**（如 `FliggyDomesticPriceField` + `FliggyDomesticTaxIncluded bool`）；
3. **一条契约测试**锁死该常量与对应 fixture；
4. **口径钉死之前**，所有涉及飞猪国内报价的输出必须带 note：`飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价`；**跨渠道报价不得宣称语义等价**。

---

## 7. 鉴权渠道（去哪儿登录态）接入

**对齐 `docs/qunar-auth-cookie-design.md`（2026-12-05）。** 本节只写「Go 实现方案视角」的部分，设计文档是权威。

### 7.1 定位变化

去哪儿登录态列表接口 `POST /flight/api/touchInnerList` 从「因需人工登录而排除」改为 **「有条件纳入首版」**：

- **条件**：用户能提供一份**有效 cookie**（由 CDP 登录流程现场取得，见 §7.2）；
- **默认参与**（D8 / A1）：默认参与 `search_flights_multi_source` 的自动比价；**没有** `include_auth_channels` 这类默认关闭的开关，要屏蔽用显式参数 `exclude_auth_channels=true`。理由：用户要的是「多渠道比价」，**渠道清单完整比静默少一个渠道更有用**；
- **无凭证时**：渠道适配器返回 `ErrNoCredential`，聚合层把该渠道标为 `skipped(no_credential)`，**它仍出现在渠道清单里**，**不中断多渠道聚合**（其余渠道照常返回并按价格升序）；
- **仍然不做**：下单/支付/占座。**登录本身由 owner 在弹出的浏览器里手动完成一次**（手机号 + 拖滑块 + 短信验证码都在那个浏览器里完成），服务只负责拉起浏览器、等登录完成、抓凭证；
- **cookie 失效时**：提示「请重新登录」（`flight-mcp auth reauth qunar_list`），**不**自动拉起浏览器等人工。

### 7.2 ① cookie 注入路径（对齐设计文档第三章）

**Go 只做编排与凭证搬运；真正的注入在 Node sidecar 里**，复用 `scripts/x5/` 里 `ctx.addCookies()` 的路线。

```
【主路径 · CDP 登录抓取，D9/D10，PRD §3.7】skill 调 reauth_channel(channel="qunar_list")
  → 服务检查本机浏览器可用性（Chromium/Chrome 可执行文件、CDP 端口）
  → 拉起**独立 profile** 的浏览器进程（不复用用户日常浏览器的任何 profile）
  → CDP 调试端口**只绑 127.0.0.1**（不监听 0.0.0.0）；profile 目录放仓库外临时目录，用完即删
  → 打开去哪儿登录页 → owner 在窗口里自行完成登录（服务不代填、不解滑块、不读短信）
  → 服务在浏览器上下文中读 .qunar.com 的 cookie（含 JSESSIONID）→ 归一化
  → 缺 JSESSIONID → login_state_missing，不写文件
  → 写 ~/.config/flight-mcp/credentials.json（目录 0700 / 文件 0600）
  → 返回指纹化结果：{ credentialPresent, credentialFingerprint, credentialExpiresAt, loggedInAt }
  → skill 对该渠道重试一次；成功后自动参与后续比价

【兜底 · 用户自己导出 cookie】
  → 写 ~/.config/flight-mcp/credentials.json（仓库外，0600）
  → Go 启动时读取 → 归一化 → 只留内存
  → 用户调用 MCP 工具（去哪儿鉴权渠道）
  → Go 从 CredentialStore 取凭证 → 通过 sidecar RPC 的 params 传给 Node
  → Node: ctx.addCookies(...) → 导航 → window.Bella(body) → fetch
  → Node 只回传结果与错误分类，不回传 cookie
```

**CDP 登录的四条失败分支**（PRD §3.7.3，各有独立 errorType 与文案，全部是渠道级失败，`ok` 仍为 true）：

| errorType | 触发条件 | 服务行为 |
|---|---|---|
| `browser_unavailable` | 本机无可用 Chromium/Chrome，或 CDP 端口起不来 | 不写凭证文件 |
| `login_abandoned` | 用户放弃或超时（默认 5 分钟无活动判放弃） | 关闭浏览器、删临时 profile |
| `login_state_missing` | 登录页走完了，但拿不到含 `JSESSIONID` 的 cookie | 不写凭证文件 |
| `credential_store_unwritable` | 凭证目录/文件创建或写入失败 | 不写、**不得降级为明文环境变量** |

**两条硬约束**：C-9 CDP 端点**只绑回环地址**（单测断言监听地址）；C-10 浏览器 profile **在仓库外且用完即删**（不复用用户日常浏览器 profile）。

**Go 侧取 cookie 的入口（四个，优先级从高到低）**：

| 入口 | 形式 | 说明 |
|---|---|---|
| CDP 登录抓取 | `reauth_channel(channel="qunar_list")`（**MCP 工具**，PRD §4.8） | **主路径**（D9/D10）：owner 手动登录一次，服务抓取并落盘 0600 |
| 本地凭证文件 | `~/.config/flight-mcp/credentials.json`（目录 0700 / 文件 0600） | **兜底路径**（D10），也是 CDP 抓取后的唯一持久化落点 |
| 环境变量 | `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH`（**只放路径**，不放 cookie 值本身） | 容器/CI 场景挂载宿主凭证文件 |
| MCP 工具参数 | 工具参数传 cookie | **默认关闭**，需显式开关；仅内存、一次性、用后即弃、不回显 |

**凭证归一化（Go 侧，一次性）**：

```go
type CookiePair struct {
    Name     string
    Value    string
    Domain   string // 去哪儿默认 ".qunar.com"
    Path     string // 默认 "/"
    Secure   bool   // https 站点一律 true
    HTTPOnly bool
    Expires  int64
}
```

支持三种输入形态：`Cookie:` 头串 / Netscape `cookies.txt` / JSON 导出 `{".qunar.com": {"JSESSIONID": "xxx"}}`（与 `scripts/x5/intl_headers.js` 已解析的形状同构）。只给 name/value 时补默认 domain/path/secure。**解析失败或缺 `JSESSIONID` 时不报错**，标记 `ErrNoCredential`，该渠道跳过。

**sidecar 内部四步必须原子完成**（设计文档 §3.5）：`ctx.addCookies(cookies)` → `page.goto(列表页)` 产生 `pre`/`csht`/`wps`/随机 token 头 → `page.evaluate(() => window.Bella(body))` → 同 context 内带 cookie 发请求。

**为什么必须同一 context、同一次导航**：`envHash` 含 `piccolo` 会话标识与 `shirley` 指纹哈希，`pre` 取自当次 `window._pt_`（前 46 字符），服务端按 body 重算比对签名。拆成三次独立调用会出现签名与 cookie/请求头来自不同上下文 → 服务端返回 `code=-1`（掩盖成「没有查询到符合条件的航班」）。**sidecar 对外粒度是「查一次航线」，不是「取 cookie / 取签名 / 发请求」。**

### 7.3 ② 凭证生命周期（对齐设计文档第四章）

**三条硬规则**：① **不入库**（不进数据库、缓存系统、item、文档、附件）；② **不进日志**（Go 侧 `Redactor` + sidecar 侧禁打，全链路生效）；③ **不落盘进仓库**（`.gitignore` 已覆盖 `*.cookies.json`、`credentials/`、`cookie.txt`、`out/`、`profile/`；另加 CI 检查：仓库内出现 `JSESSIONID=` / `Cookie:` 字样的文件直接失败）。

**内存持有模型**：

```go
type CredentialStore struct {
    mu    sync.RWMutex
    items map[string]*Credential // key = channel
}

type Credential struct {
    Channel     string
    Cookies     []CookiePair
    Fingerprint string    // sha256[:8]
    LoadedAt    time.Time
    ExpiresAt   time.Time // 用户给的 expires 缺失时留空
}
```

- 进程退出即丢失；重启后重新读文件（文件是唯一持久化载体，且在仓库外）。
- 工具参数方式注入的凭证**只活到本次进程**，不写文件。
- **服务只在一种情形落盘**：`auth reauth` 流程把刚抓到的凭证写进 `~/.config/flight-mcp/credentials.json`（目录 `0700` / 文件 `0600`）——这是 owner 显式触发的一次性动作。除此之外服务永不主动落盘；工具参数方式更不落盘。

**落盘策略**：目录 `~/.config/flight-mcp/`（`0700`）或 `FLIGHT_MCP_CREDENTIAL_DIR`；文件 `credentials.json`（`0600`，多渠道可并存）；**启动校验：权限比 0600 更宽 → 拒绝加载**，提示 `chmod 600 <path>`；除 `auth reauth` 外服务只读；支持 `SIGHUP` / 显式 reload 重读（轮换 cookie 不必重启）。

**日志脱敏规则**（`internal/redact`，覆盖设计文档第四章表格全部字段）：

| 字段 / 位置 | 处理方式 |
|---|---|
| `Cookie` / `Set-Cookie` / `Authorization` 头 | 整体 `<redacted>` |
| cookie 值（任何形态） | 只留名字 + 长度 + 指纹：`JSESSIONID=<redacted len=64> fp=a1b2c3d4` |
| `Bella` 签名 | 截断 `Bella=9f2a1c88…(len=128)` |
| `pre` 头 | 截断 `pre=7d1e0a93…(len=46)` |
| `piccolo` / `shirley` | 截断 + 长度 |
| URL query 中 `token`/`key`/`sig`/`Bella`/`pre`/`cookie` | 整键替换 `?token=<redacted>&depCity=PEK` |
| 响应体 | **先脱敏再截断**，默认 2KB，标注 `…(truncated, total=15231B)` |
| HTML 登录页 | 只留长度 + 脱敏后前 200 字符 |
| 凭证文件路径 | 保留（路径不含秘密） |

指纹统一 `sha256(凭证原文)[:8]`，只在 Go 侧算一次并随请求上下文传递，sidecar 只回传它。

**明确不做**：不把 cookie 写进任何 error message / panic / crash dump；不把 cookie 放进工具返回值；不把 cookie 放进 item 评论、附件、聊天消息；不在 sidecar stdout 打印 `params`。

### 7.4 ③ 失效与风控错误分类（对齐设计文档第五章）

判定顺序与映射见 §2.2 表。**只有 `code=8` / 登录页 HTML 一类需要用户重新登录一次**（`flight-mcp auth reauth qunar_list`）；`code=-1` 是签名失败，**不是 cookie 问题**，绝不能误报成「请重新登录」。

面向用户的话术：
- `ErrCredentialInvalid` → 「去哪儿登录态已失效，请重新登录一次（`flight-mcp auth reauth qunar_list`）」
- `ErrHumanChallenge` → 「去哪儿触发了滑块验证，cookie 无法绕过，请在浏览器里人工过一次再重试」
- `ErrSignatureInvalid` → 「签名校验失败，正在重试（这是服务端内部问题，不需要你换 cookie）」
- `ErrRiskControl` → 「飞猪风控拦截，需要人工验证或稍后再试」
- `ErrUpstreamUnavailable` → 「上游暂时不可用，稍后重试」

**判活**：权威判据是服务端 `code=0`；一次成功查询后缓存判活结果 5 分钟。`flight-mcp auth status` 展示渠道、有无凭证、指纹、上次判活时间与结果（**不展示 cookie**）。

### 7.5 ④ Bella 与用户 cookie 的结合（对齐设计文档第六章）

| 能力 | 由谁提供 |
|---|---|
| 登录态（`JSESSIONID` 等） | **用户给的 cookie** |
| 风控上下文（`piccolo`/`shirley`/`pre`/`Bella`） | **sidecar 的浏览器上下文** |
| 加密算法 | sidecar 里的 `window.Bella`（Go 不复现） |

即：**用户 cookie 只补「你是谁」，sidecar 浏览器补「你像不像一个真浏览器」**。

**一致性三要素**：同一 browser context、同一次导航、同一 body（服务端按 body 重算比对，改 body 字段即 `code=-1`）。

**用户最少要给什么**：必需 `JSESSIONID`（服务端在成功响应时下发）；建议整域 cookie（`QN48`、`ctt_june`、`cs_june`、`quinn` 等随请求校验）。**实测 `JSESSIONID` 有效期约数十分钟到数小时**——「重新登录」是常态路径，错误提示必须说清楚。

**环境指纹不需要复现用户浏览器**：`envHash` 的 `referer`/`title`/`keywords`/`description`/`host`/`scriptSrc` 由 sidecar 自己导航的页面产生，天然自洽；`piccolo`/`shirley` 由风控 SDK 在**这个** context 里生成。服务端只校验签名自洽性，不校验「是不是同一个设备」。

**归档只作脚本参考**：`scripts/x5/intl_headers.js`（`ctx.addCookies()` 范式 + 环境变量取路径）、`scripts/x5/fliggy_intl_session.js`（会话工厂 + 页内 `fetch(..., {credentials:'include'})`）、`scripts/x5/persist_test.js`（`launchPersistentContext` + `addInitScript` 抹 `navigator.webdriver`）、`reference/python/qunar_flight/qunar_session.py`（去哪儿侧完整四步，逐行翻译成 sidecar 的 JS）。**归档目录里的明文 cookie 只作脚本参考，绝不作运行时凭证来源，也不得进仓库。**

### 7.6 ⑤ 凭证交付形式（对齐设计文档第七章，D10 已拍板：三层）

**主路径 = CDP 登录抓取；兜底 = 仓库外 0600 文件 + 环境变量只放路径；MCP 工具参数默认关闭。**

**第 1 层 · 主路径（CDP 登录抓取，D9）**

```
flight-mcp auth reauth qunar_list
  → 拉起可见 Chromium（--remote-debugging-port，CDP）
  → owner 在浏览器里手动登录一次
  → 服务经 CDP 抓 cookie → 归一化 → 判活（服务端 code=0）
  → 写 ~/.config/flight-mcp/credentials.json（目录 0700 / 文件 0600）
```

好处：owner 完全不碰 cookie 原文，凭证不经过对话、命令行与 shell history；这也是 **Step 7 验收的标准动作**（见 §10 Step 7）。

**第 2 层 · 兜底（仓库外文件 + 环境变量只放路径）**

```
mkdir -p ~/.config/flight-mcp && chmod 700 ~/.config/flight-mcp
vim ~/.config/flight-mcp/credentials.json    # chmod 600
export FLIGHT_MCP_CREDENTIAL_DIR=~/.config/flight-mcp
```

好处：用户自己管理/查看/删除，权限可校验（0700/0600），泄漏面可控；与仓库既有先例一致（`FZ_COOKIE_FILE` 那套「只给路径」）；对 MCP 客户端无额外要求（文件路径对宿主是普通环境变量）。

**第 3 层 · MCP 工具参数（默认关闭）**

需 `FLIGHT_MCP_ALLOW_TOOL_CREDENTIAL=1`；若开启，收紧为：入参标注 `secret`（客户端支持则必须用）、服务端对入参做日志抑制（连长度都不打，只留指纹）、返回值不回显入参、仅内存、与文件方式并存时文件优先、工具参数只作本次请求内的临时覆盖。

**为什么工具参数只排第三**：① **凭证不进对话记录是硬约束**——工具参数会让 cookie 出现在 LLM 上下文、Orca item 评论、客户端日志里，一旦泄漏补救成本远高于「用户多点一次文件」的成本；② **环境变量放 cookie 值本身也不理想**——会进 shell history、CI 日志、进程环境（`/proc/<pid>/environ` 同用户可读）、子进程继承与 crash dump，放**路径**不携带秘密。

---

## 8. 测试计划

### 8.1 夹具与一致性脚本

- 夹具从 `reference/python/tests/fixtures/{qunar,fliggy}.json` **复制**到 `testdata/`，保持**字节一致**。
- 新增 `scripts/verify-fixtures.sh`：对两侧文件逐个算 `sha256` 并比对，不一致即失败。CI 跑它，防止两侧夹具悄悄分叉。
- 现有夹具键：`suggest_beijing`、`suggest_shanghai`、`price_two`、`price_empty`、`city_search_xian`、`search_two_flights`。

### 8.2 单测（离线）

| 包 | 必测用例 |
|---|---|
| `httpx` | JSONP 剥离；**`null({...})` 前缀**；**裸数字 key 修复**；**4xx / 429 不重试**；**5xx / 超时退避重试恰好 2 次**；`Retry-After` 被识别但不自动重试；`MinInterval` 节流不 sleep；响应为空 → `ErrUpstreamChanged` |
| `redact` | 设计文档第四章表格**逐行**断言：Cookie 头整体替换、cookie 值留名+长度+指纹、Bella/pre/piccolo/shirley 截断、URL query 整键替换、响应体先脱敏再截断、HTML 登录页只留长度+前 200 字符 |
| `credential` | 三种输入形态归一化（头串 / cookies.txt / JSON）；缺 `JSESSIONID` → `ErrNoCredential` 不报错；**文件权限宽于 0600 → 拒绝加载**；目录宽于 0700 → 拒绝加载；指纹 = sha256[:8] 且稳定；内存态不落盘 |
| `price` | 各渠道 raw → `Quote` 映射；元↔分转换；`Comparable` 判定；非可比项排后；排序稳定性（同价按渠道字典序）；**飞猪口径常量被契约测试锁死** |
| `suggest` | **三条不变式逐条断言**：I-1 建议的价格/日期必须命中 `PriceIndex`（未命中即丢弃）；I-2 `priceCents>0` 且 `date` 非空；I-3 **同输入两次调用输出逐字节相同**；R-1…R-10 各自正反用例；R-6/R-7/R-8 硬过滤；R-9 ±3 与绝对上限 7；R-10 → `needsUserConfirmation=true` |
| `channel/qunar` | `flightCode` 拼装；**批量上限统一 25**（文档里的 30 作废，测试锁 25；30 条 → 25+5 两批）；`all_airports` 组合与取最低；城市码 vs 机场码；`price` 字符串解析 |
| `channel/fliggy` | 中文名 → 飞猪城市码（`西安`→`SIA`）；三字码反查；`cabin.price` 兜底顺序；`errorMsg` → `ErrUpstreamChanged` |
| `aggregate` | 多渠道排序；同价定序；**部分渠道失败降级**；**`ErrNoCredential` → `channelsSkipped`，聚合不中断**；日期区间跨批次合并；**限流当天出现在 `datesNotCovered` 且 `status=not_covered`、原因非空**；中转组合与去重；**渠道内并发 = 1、渠道间 ≥ 2 的实际并发度断言** |
| `mcpserver` | 7 个工具入参校验（非法日期、缺字段、天数越界）；出参 schema 快照；**`suggest_itinerary_variants` 拒绝任何价格/日期入参** |

### 8.3 契约测试

1. **请求构造 golden test**：给定输入 → 断言最终 URL（含 query 顺序与编码）、method、body、headers（UA/Referer/Content-Type 固定断言）。
2. **响应解析契约**：把线上真实响应样本（**脱敏后**）固化为夹具，断言解析不 panic、关键字段提取正确、**未知结构返回 `ErrUpstreamChanged` 而不是静默空**。
3. **MCP schema 契约**：7 个工具的 `InputSchema`/`OutputSchema` 快照成 golden JSON；新增字段必须显式更新快照。
4. **sidecar 契约**：`qunar.list` 的请求/响应 JSON 快照；Node 侧错误码 → Go 五类错误的映射表逐条断言。

### 8.4 触网冒烟

**默认关闭**：build tag `//go:build smoke` + 环境变量 `FLIGHT_MCP_SMOKE=1` 双开关。

| 接口 | 允许真实请求 | 频率控制 |
|---|---|---|
| 去哪儿 `suggest` | ✅ | min interval ≥ 5s；每会话最多 5 次 |
| 去哪儿 `getAsyncPrice` | ✅ | min interval ≥ 5s；每会话最多 20 条 flightCode |
| 飞猪 `city_search` | ✅ | min interval ≥ 3s；结果带 TTL 缓存 |
| 飞猪 `searchow` | ✅ | min interval ≥ 3s；每会话最多 10 次 |
| 飞猪国际 `cheapestCalendar` | ⚠️ 谨慎 | **严格串行，一次一条航线，冷却 300s**；每会话最多 3 条航线 |
| 飞猪国际 `recommend/inter/nearby` | ✅ | min interval ≥ 5s |
| 去哪儿 `touchInnerList`（鉴权） | ❌ 默认不跑 | 需 `FLIGHT_MCP_LIVE_BROWSER=1` + 人工确认 + 有效 cookie |
| 飞猪国际 `poller.do` | ❌ 默认不跑 | 同上 |

**全局硬上限**：单会话真实请求数设上限（建议 100），超出直接拒绝。**凭证**：只从环境变量 / 仓库外文件读，缺凭证时冒烟 `t.Skip` 并打印原因，不失败。**对照基线**：与 Python 版同参数结果对比（去哪儿价差 ≤ 5% 视为正常波动；飞猪逐条比对航班号与价格，必须一致）。

### 8.5 风控 / 限流 / 鉴权场景测试

用 `httptest.Server` + 假响应序列模拟，**注入假时钟验证退避时序，不真的 sleep**：

| 场景 | 模拟响应 | 期望 |
|---|---|---|
| 限流 | HTTP 429 + `Retry-After: 300` | `ErrRateLimited`，`RetryAfter=300s`，**不重试** |
| 国际日历令牌桶 | `{"success":false,"result":null}` | 首次 → `ErrRateLimited`；连续第二次 → `ErrEmptyResult` |
| 国际日历无数据 | `{"success":true,"result":[]}` | `ErrEmptyResult` |
| 需登录 | 登录页 HTML（`<html`/`<!doctype`） | `ErrCredentialInvalid`，`UserAction=reprovide_cookie` |
| 去哪儿要登录 | `{"code":8,"ret":true}` | `ErrCredentialInvalid` |
| 滑块 | `{"code":7}` / `bstatus.code=10004` | `ErrHumanChallenge` |
| 签名失败 | `{"code":-1}` / `bstatus.code=1999` | `ErrSignatureInvalid`，**`UserAction=none`**（不是换 cookie） |
| 网关参数 | `bstatus.code=-50` | `ErrUpstreamParamInvalid` |
| x5 人机验证 | `{"ret":["FAIL_SYS_USER_VALIDATE"],"data":{"url":".../_____tmd_____/punish?x5secdata=..."}}` | `ErrRiskControl` |
| 上游改版 | `{"data":{"asyncResultMap":"unexpected"}}` | `ErrUpstreamChanged`（**不是**空结果） |
| 超时 | handler 挂起 | `ErrTimeout`，退避重试 2 次 |
| 截断 JSON | 半截 JSON | `ErrUpstreamChanged` |
| 无凭证 | 适配器返回 `ErrNoCredential` | 聚合层 `channelsSkipped`，**其余渠道照常返回并升序** |
| 熔断 | 连续注入 3 次 `ErrUpstreamChanged` | 该渠道被禁用，返回降级结果 + 说明 |
| 日志泄露 | 全链路日志 + sidecar stdout 搜 `JSESSIONID` 与 cookie 值 | **零命中**（设计文档第九章第 4 项） |

### 8.6 分类器状态（per-channel last-success 持久化）

`internal/observability` 持有**按渠道**的状态并**持久化**（落仓库外的状态文件，或复用 `FLIGHT_MCP_STATE_DIR`）：

- `lastSuccessAt`、`lastError`、`consecutiveFailures`、`circuitState`（closed/open/half-open）、`quotaNextAvailableAt`；
- **飞猪国际日历**：首次失败判限流，**连续两次失败判无数据**（`ErrEmptyResult`）；判活/配额状态跨进程重启保留，避免重启后又被限流一次；
- **限流当天的日期仍须出现在 `search_cheapest_dates` 的结果里**，`status=not_covered`，`reason` 非空（不得静默丢弃该日期）。

---

## 9. 风险与取舍

### 9.1 最容易返工的 5 处

1. **飞猪国内价格口径**（含税与否、`price`/`ticketPrice`/`buildPrice` 关系）→ 直接决定排序正确性。**缓解**：Step 3 第一件事抓真响应、写成 `docs/fliggy-price-basis.md` + 单一常量 + 契约测试锁死；口径钉死前所有飞猪报价带固定 note，且不得宣称跨渠道语义等价。
2. **去哪儿低价库的机场覆盖缺口**（`PKX`/`PVG`/`TFU` 无数据、城际短途无数据）→ 去哪儿价格**系统性偏高**，跨渠道比价偏向飞猪。**缓解**：`all_airports` 枚举 + 固定 note + 把去哪儿定位为「聚合参考价」而非「最低价真相」。
3. **上游随时改版**（全是内部接口，无版本承诺）→ **缓解**：三道契约闸 + `ErrUpstreamChanged` 显式化（**绝不静默空**）+ 渠道级熔断（连续 3 次改版自动禁用该渠道并返回降级结果）。
4. **国际线 x5 路线的不确定性**——证据两面：`scripts/x5/poller_resps.jsonl` 里有 6 条 **HTTP 200、223–255KB** 的真实 JSONP 响应（含 `data.acceptFilters`），说明「登录态 cookie + 页内 fetch + 真实 Chrome profile」曾走通；但**同一份 poller 抓包日志的 91 条请求里 80 条是 `_____tmd_____` punish 链**（手工重放/合成的请求被拦），**页面自身发起的 6 条请求全部 200**。`reference/channel-facts.yaml` 已把 `fliggy_intl_poller` 记为 `validation_status: verified_blocked`（已验证被拦，重放路径），修正过程见 `docs/fliggy-x5-experiment.md` 第五节。**结论**：**Go 直连 poller 必被拦**，只有 sidecar 的真实浏览器上下文才可能通。**取舍**：v1 国际线**只做低价日历**；国际明细走 sidecar、标 experimental、**不写 Go 直连适配器**、不进主链路，失败时降级为「该渠道不可用」而非整体失败。
5. **飞猪国际日历 5 分钟 1 次的令牌桶**→ 并发或批量扫描会打空配额，且「无数据」与「被限流」返回形态相同。**缓解**：串行 + 300s 冷却 + 按 `(dep, arr, date)` 缓存 + 首次失败判限流、连续两次判无数据 + per-channel 状态持久化 + 出参明示 `not_covered`。

### 9.2 鉴权渠道引入后的新风险

| 风险 | 缓解 |
|---|---|
| **cookie 有效期只有数十分钟到数小时** → 「重新登录」是常态路径，不是异常 | 错误话术明确说明；`auth reauth` 一条命令重新抓取；`auth status` 展示上次判活时间；判活缓存 5 分钟避免每次调用都打服务端 |
| **凭证泄露面**（对话记录 / 日志 / 进程环境 / 子进程继承） | 主路径是 CDP 登录抓取，owner 不经手 cookie 原文；兜底只放路径 + 0600 文件；工具参数默认关闭；全链路 `Redactor`；CI 检查仓库内 cookie 特征串；sidecar 不回传 cookie |
| **Bella 签名与 cookie 上下文不一致** → 服务端返回 `code=-1`（伪装成「没有查询到航班」） | sidecar 四步原子完成（同一 context、同一导航、同一 body）；`code=-1` 单独归类 `ErrSignatureInvalid`，**不误报成换 cookie**；sidecar 层可换会话整体重跑一次 |
| **用户配合度** | 无凭证时渠道 `skipped` 但**仍出现在渠道清单里**，其余渠道照常比价；登录由 owner 在 `auth reauth` 弹出的浏览器里**手动做一次**（服务不自动拉起浏览器等人工，也不替 owner 输手机号/验证码） |
| **归档凭证误用** | 归档 `flight-mcp-archive/` 里的 `cookie.txt`/`chrome_cookies.json`/`ck.db` **只作脚本参考**，不作运行时凭证来源，不进仓库；`scripts/x5/` 已迁移的脚本里若含打印 cookie 的语句，落地时删除 |

### 9.3 其他取舍与结论依赖

- **`gw.flight.qunar.com` 网关不碰**：除 `priceCalendar` 外全部 `-50`，而 `priceCalendar` 的价格字段**恒为空**（365 天内都是空串），对价格查询毫无价值。
- **飞猪 mtop 不做**（Step 1 只留 `token.Provider` 接口）：国内现用接口免签名，引入 mtop 就要管 `_m_h5_tk` 生命周期，收益不足；真要用时再实现。
- **Go 工具链**：SDK v1.9.0 要求 go 1.25.0，本机 1.24.3 会自动切换（有缓存）；`go.mod` 显式写 `go 1.25.0` + `toolchain go1.25.0`。
- **仓库治理**：仓库 `CLAUDE.md` 要求执行实质工作前加载宿主本地 `using-spec-first` skill 并按其入口走；本方案按 `spec-plan` 路由修订（产物仍留在 bot 侧目录，仓库解冻后可经 owner 同意落为 `docs/go-implementation-plan.md`，届时路径全部为仓库相对路径）。**仓库已于 2026-12-05 解冻**：Phase 1 完成，4 个 commit，工作区干净，Step 0/1 的路径（`go.mod`/`cmd/`/`internal/`）与迁移 worker 的产物不重叠。
- **Python 参考实现只是参考**：交付物是纯 Go；`reference/python/` 不参与构建，只在写 Go 时对照请求细节。

---

## 10. 实施顺序

每步一个**本地** commit（暂不开 PR，私有远端等 owner 建），message 写清 Step 编号与可验收产物。

| 步 | 内容 | 可验收产物 |
|---|---|---|
| **Step 0** 骨架与契约（**边界按测试侧 §20**） | `go.mod`（module flight-mcp，go 1.25.0 + toolchain）、`cmd/flightmcp/main.go`、`internal/{config,httpx,price,geo,suggest,redact,credential}` 骨架、MCP server 能起、stdio 传输、日志走 stderr、**8 个工具注册为壳**（`search_flights_multi_source` / `search_airports` / `compare_itinerary_options` / `suggest_itinerary_variants` / `search_flight_details` / `search_cheapest_dates` / `check_channel_health` / `reauth_channel`，PRD v1.4 §4.8；**壳只声明名称、描述与最小入参 schema**，完整入参 schema 随各自 Step 落地） | `go build ./...` + `go test ./...` 通过；stdio 启动后 `tools/list` 返回 8 个预期工具名与最小 schema；`search_flights_multi_source` 在无适配器时返回结构化空结果而非崩溃 |
| **Step 1** httpx + price + geo + **suggest 领域层** + **redact + credential** + **channel 注册表**（**边界按测试侧 §20：六个包 + 夹具 sha256 + suggest 确定性**） | 重试/退避/节流/JSONP（含 `null(` 与数字 key 修复）、价格归一化与可比性（**`kind` / `priceBasis` / `comparable` / `note` 四件套 + §6.1 的 `comparable = (kind == flight_detail && priceBasis == tax_included)` 唯一表达式 + per-channel `priceBasis` 常量表 + `cheapest` / `cheapestAny` 两个选择函数**）、机场码解析（`placeType`）、**SuggestEngine + PriceIndex + R-1..R-10 + 三条不变式**、**Redactor 脱敏表**、**CredentialStore + CookiePair 归一化 + 权限校验（文件 0600 / 目录 0700）**、**`internal/channel/registry.go` 的权威五项常量** | `httpx`/`price`/`geo`/`suggest`/`redact`/`credential`/`channel` 单测全绿；**`internal/channel/registry.go` 的渠道常量与 `reference/channel-facts.yaml` 每个 channel 的 `go_id` 逐条对齐**（权威五项：`qunar_lowprice` / `qunar_list` / `fliggy_domestic` / `fliggy_intl_calendar` / `fliggy_intl_detail`；yaml `go_id` 已由 commit `6ca4f8f` 落地，**Go 常量 / JSON 输出字段 / 夹具目录名一律用 `go_id`**）；`price` 包锁死 kind 映射表、`comparable` 唯一判定、`cheapest`/`cheapestAny` 与固定 note 文案；**`fliggy_domestic` 的 `priceBasis` 契约测试写成可切换**（`docs/fliggy-price-basis.md` 不存在 → 期望 `tax_unknown` + `comparable=false`；存在且结论为含税 → 期望 `tax_included` 且 comparable 由公式变 true，PRD AC-2.13）；`testdata/` 与 Python 夹具 sha256 一致（`scripts/verify-fixtures.sh` 可跑并通过）；`suggest` 的 I-3 确定性测试连跑两次输出逐字节相同；**判定只在 `internal/price` 实现一处，`aggregate` 不得重写**；**coverage 三条不变式做成 `internal/coverage` 的可复用纯函数 + 单测**（① `channelsQueried == channelsSucceeded ⊎ channelsFailed`；② `channelsSkipped ∩ channelsQueried == ∅`；③ `AllChannelsUnavailable` 只在实际尝试渠道非空且全部失败时触发 —— PRD AC-5.9；聚合层直接调用，不另写一遍集合拼装）；**错误分类器按 PRD v1.4 风控优先落**（`code=8`/登录页 HTML → `CredentialExpired`、`code=7`/10004/滑块/x5 → `ChallengeRequired`、`code=-1`/1999 → `ChannelUnavailable` 细分 `signature_failed`、`-50` → `ChannelUnavailable`；**不新增 errorType 值、不用 `auth_required`**、PRD AC-5.10）；**comparable 契约测试读 yaml `meta.comparable_formula` 实跑断言**（yaml 已由迁移 worker 补齐，不再是 skip 分支）；**`fliggy_domestic` 的 `priceBasis` 期望值与固定 note 文案以 PRD §3.2 表为准**（yaml 已与 PRD 逐字一致） |
| **Step 2** 去哪儿低价适配器 | `suggest` + `getAsyncPrice` + **批量上限 25** + `all_airports` | 离线契约测试绿；冒烟真实查 1 条航线，与 Python 版同日同航线价差 ≤ 5% |
| **Step 3** 飞猪国内适配器 | `city_search` + `searchow` + 归一化；**顺带钉死价格口径** | 离线契约测试绿；**`docs/fliggy-price-basis.md` 写清 `price`/`ticketPrice`/`buildPrice` 关系与含税口径**；`internal/price/normalize.go` 单一常量 + 契约测试锁死；冒烟与 `reference/python/scripts/fliggy_fetch.py` 逐条对齐（航班号 + 价格一致） |
| **Step 4** 聚合 + `search_flights_multi_source` / `search_airports` / `search_cheapest_dates` | 排序、日期扫描、跨渠道合并、失败降级、**`skipped(no_credential)` 不中断**、**并发度：渠道内 1 / 渠道间 ≥ 2**、**per-channel last-success 持久化 + `not_covered`** | 多渠道升序；部分渠道失败/跳过时 `channelsFailed`/`channelsSkipped` 有值且 `IsError=false`；全失败时 `IsError=true`；限流日期出现在 `datesNotCovered` 且 `status=not_covered`、原因非空 |
| **Step 5** 中转方案（`compare_itinerary_options`） | 单渠道内中转方案（飞猪）+ 多渠道比价；跨渠道拼接只留接口不实现 | 方案按总价升序、总时长正确、`stops`/`via` 正确；`scope=singleChannel` 明示 |
| **Step 6** 行程候选生成（`suggest_itinerary_variants`） | 接入 Step 4 填充的 `PriceIndex`；7 条软/硬规则 + 三条不变式 | 建议里的价格/日期**全部命中价格索引**；每条建议 `priceCents>0`；同输入两次调用输出一致；R-6/R-7/R-8 硬过滤生效；R-10 候选标 `needsUserConfirmation=true` |
| **Step 7** 鉴权渠道（去哪儿登录态 `qunar_list`，sidecar） | `sidecar/` Node 子进程 + `qunar.list` 四步原子完成；`internal/credential` 接线；`internal/sidecar` 客户端；`flight-mcp auth status`；**`flight-mcp auth reauth qunar_list`（CDP 登录抓取，本步新增件）** | **验收方式 = owner 手动触发一次 CDP 登录 + 一条复现命令**：`flight-mcp auth reauth qunar_list` → 在弹出的浏览器里登录一次 → 凭证落盘（目录 0700 / 文件 0600）→ 再跑一次比价工具。**成功判据**：该渠道出现在 `channelsSucceeded`（**不是** `channelsSkipped`）、服务端返回 `code=0`、拿到完整航班列表；**失效判据**：拿到 `code=8` 时报 `ErrCredentialInvalid` 并提示「请重新登录」，**不**误报成签名失败；**无凭证判据**：没跑过 reauth 时该渠道 `skipped(no_credential)`、其余渠道照常升序；日志搜 `JSESSIONID` 与 cookie 值**零命中**；凭证文件 `chmod 644` → 拒绝加载并提示 chmod；**鉴权渠道默认参与比价**（不需要开关，要屏蔽用 `exclude_auth_channels=true`） |
| **Step 8** 国际线（experimental） | 飞猪国际低价日历 + 配额治理（串行 + 300s 冷却 + 缓存 + 状态持久化）；**国际明细 `fliggy_intl_detail` 不写 Go 直连适配器**（直连已被证明必被拦，见 §9.2），只保留 sidecar 通路、默认不启用、不进自动化验收；**但 `internal/channelid` 的 `fliggy_intl_detail` 常量保留**（yaml `go_id` 逐条对齐的契约测试依赖它），删的只是**直连适配器类型与它的 HTTP 通路** | 连续两次调用第二次返回 `ErrRateLimited` 且 `RetryAfter=300s`；缓存命中不产生请求；国际明细 sidecar 失败时降级而非整体失败；工具输出标 `experimental`；**`internal/channel` 里不存在 `fliggy_intl_detail` 的直连适配器类型**（常量保留，只删适配器） |
| **Step 9** 加固与交付 | 渠道熔断、结构变更告警、结构化日志、README + 环境变量清单 + 凭证目录约定、CI cookie 特征串检查 | 连续注入 3 次 `ErrUpstreamChanged` 后该渠道自动禁用并降级；README 覆盖全部环境变量（含 `FLIGHT_MCP_CREDENTIAL_DIR` / `FLIGHT_MCP_QUNAR_COOKIE_FILE` / `FLIGHT_MCP_ALLOW_TOOL_CREDENTIAL`）；CI 检查命中 |

### 10.1 聚合层的超时产出规则（第三批实现约束）

**前置事实**：`httpx` 只产出**渠道级**失败（单次请求超时、连接失败、本渠道连同重试与退避超过自身预算 ⇒ `ErrChannelUnavailable` ⇒ 对外 `ChannelUnavailable`）；**对外 `Timeout`（整体超时）不由 httpx 产出**，唯一产出点是聚合层。聚合层不实现这一处，`Timeout` 就是永不出现的枚举值。

**两层预算**：聚合层创建**工具级 ctx（15 秒墙钟）**；每个渠道调用在它之下再套**单渠道兜底预算**（`httpx` 的 `TotalTimeout`，默认 15 秒，与工具级**相等**——相等即可，**不得低于**，见 D18）。聚合层的 deadline 起算更早、会先到。

**判定规则（不靠 httpx 的错误分类，靠聚合层自己的 ctx 状态）**：

| 情形 | 判定依据 | 整体 | coverage | 出参 errorType |
|---|---|---|---|---|
| 工具级 15 秒耗尽，且**一个渠道结果都没有** | 聚合层 `ctx.Err() == DeadlineExceeded` | `ok=false` | **四集合全空** | `Timeout` |
| 工具级 15 秒耗尽，但**已有渠道结果** | 同上 | `ok=true` | 已完成渠道照常计入；**未完成的渠道按渠道级失败**记入 `channelsFailed`（`ChannelUnavailable`，cause=整体预算耗尽） | —（整体不出错） |
| 某渠道自己的兜底预算耗尽（工具级 ctx 未到期） | 渠道调用返回 `ErrChannelUnavailable`，聚合层 ctx 仍有效 | `ok=true` | 该渠道进 `channelsFailed`（`ChannelUnavailable`），其余渠道照常 | — |
| 某渠道自己的 ctx 被取消 | 同上 | `ok=true` | 同上 | — |

**必须一起实现的验收点**：① 渠道级失败集合里**不得出现** `Timeout`（`Timeout` 只描述整体）；② 聚合层用**自己 ctx 的状态**判断整体耗尽，不从渠道错误反推（httpx 把任何 DeadlineExceeded 都归渠道级 `ChannelUnavailable`，反推会把整体超时误记成某个渠道失败）；③ 「渠道级失败集合里不得出现 `Timeout`」这条不变式**落在聚合层**，**不在 `internal/coverage.Build` 加硬校验**（`Build` 是纯构造器，硬校验会把错用变成构建失败而不是被识别出来）；④ **聚合层构造整体超时错误时必须显式带 `apperr.ClassTimeout`**（`apperr.New(apperr.ErrTimeout, apperr.ClassTimeout, …)`）—— `apperr.KindOf` 对**显式带 class** 的错误**优先返回它写下的 class**，只有裸哨兵才按哨兵映射；写成 `ClassNetwork` 会让内部 kind **退回 `network`**，与渠道级超时同值、第 26 行就不成立（老大-测试提示，已固化为断言 `TestL1_TimeoutInternalKindSurvivesWrapping`，是这条的守门位）。

**出参层的「未知」不许塌成 `0`（第三批硬约束）**：领域层 `Suggestion.DurationDeltaMin` 的类型**已改为 `*int`**（第一批 `7e499ef` 落地；字段注释写着「不代表『与基准持平』，未知请看 `Delta.DurationMin == nil`」）—— 但 `internal/mcpserver` 填出参时，**对外的「时长差 / 多花多少分钟」字段必须能表达未知（`null`），不许把领域层的 `0` 直接搬出去**。依据 PRD §7.6（拿不到时刻出 `null` 不是 `0`）、§4.5、AC-9.7。

这与「`Suggestion.DurationMin` / `Leg.DurationMin` / `Suggestion.DurationDeltaMin` 三个字段由 `int` 改 `*int`」是**两件事**：那一条改的是**领域层**的类型（根治「未知」与「0 分钟」在类型上混淆）；这一条约束的是**出参层**不许把未知塌成 0。两者都要满足。出参层的验收点：**时长未知 ⇒ 对外的时长差字段是 `null`；`durationKnown == false` 时不许出现任何「差 0 分钟 / 与基准持平」的表述**。

**出参层「未知」的三条判定口径（产品 2026-12-05 逐处核过代码后定，第三批实现必须照此）**：

1. **判「未知」只能靠 `durationKnown`，不能靠「数值是不是 0」** —— 0 既是**合法的真实时长**（PRD 第 771 行示例的 `"delta": {"durationMin": 0}` = 「调顺序不增加总时长」的**已知 0**，**保持 0**），又被内部层拿来当「无时长信息」⇒ 出参层填字段**以 `durationKnown` 为准绳**；`durationKnown == false` 时不许出现任何「差 0 分钟 / 与基准持平」的表述（PRD §7.6 / §4.5 / AC-9.7）。
2. **per-leg `durationMin` 的「未知 → `null`」**：域层已保证（`internal/suggest/price.go` 的闸门**必须排在塞指针之前**：先 `if entry.DurationMin <= 0 { legs[i].DurationMin = nil; p.DurationKnown = false; continue }`，再 `d := entry.DurationMin; legs[i].DurationMin = &d`；末尾还有 `if !p.DurationKnown { p.DurationMin = 0 }`）。**第三批出参映射直接照抄域层那个指针**（`Quote.Segments[].Segment.DurationMin *int`，`internal/mcpserver/types.go:80`，**这个字段本来就有**），**不许用 `durationKnown == false` 反推出一个 `0`**。**option 的 leg（`ItineraryLeg`）不另加 `durationMin`** —— PRD §7.6 新增禁令「对外响应不得在 option 的 leg 上另加 `durationMin`」；option 级的时长只用 `totalDurationMin` / `transferDurationMin` / `durationKnown`。**在 PRD 没写的地方给对外响应加字段 = 口径变更（版本号 +1）**，第三批不许顺手加。
3. **领域层 `Option.DurationMin int` / `IndexEntry.DurationMin int` 保持 `int`**（不再改 `*int`）：闸门在 `internal/suggest/judge.go`（`durationKnown := candidate.DurationKnown && baseline.DurationKnown && candidate.DurationMin > 0 && baseline.DurationMin > 0`；出参处 `DurationMin: durationPtr(candidate.DurationKnown, candidate.DurationMin)`）⇒ 未知的段时长在域层**本来就是 nil**；这两个 `int` **只作内部取价输入、不对外序列化**（注释已写明）。

**Step 8 可整段跳过**（D1 允许 international 为 experimental）。**Step 7 的验收靠 owner 手动触发一次 CDP 登录**（`flight-mcp auth reauth qunar_list`）+ 一条复现命令，**不需要 owner 提供 cookie 文件、也不需要贴 cookie**（D9）；owner 没时间做这一步时，Step 7 只能交付到「无凭证路径正确 + sidecar 骨架就绪 + reauth 命令可用」，完整验收挂起。

### 10.2 第一批语义修正批：中转时长按时刻算（sequencing 已由 PM 裁定：第三批收口后开工，2026-12-06）

**为什么**：PRD §5.1 已定义「中转时长 = **上一段落地 → 下一段起飞**」「总时长 = **门到门**（末段落地 − 首段起飞）」；`internal/suggest/price.go` 现在算的是「两段飞行时长之和 − 直飞」= **绕飞增量** ⇒ **R-2（总时长增量 ≤ 180）/ R-3 / R-4（90–300 分钟）判错**（失败场景：f1=400、f2=380、直飞 650、真实地面停留 200 ⇒ PRD 口径增量 330（R-2 不满足 ⇒ 降级），现实现算成 130 ⇒ **自动采纳一个实际多花 330 分钟的方案**）。**PRD 不动**（若产品认为「绕飞增量」才是要的语义 ⇒ 那是口径变更 ⇒ 走 PRD **v1.10** —— v1.9 已被「§4.0 失败包络带 `data`」占用）。

**改法四条**：

1. `IndexEntry` **带上时刻**（渠道层已经抓到 `depTime`/`arrTime`；飞猪适配器 `internal/channel/fliggy/search.go` 的 `durationMinutes` 就是从这两个算的）。
2. 中转时长 = `leg2.dep − leg1.arr`；门到门总时长 = `末段.arr − 首段.dep`；**相关段按 PRD §4.5 取全**（中转候选要 `leg1.arr` + `leg2.dep` + 直飞那条的时刻）。
3. **拿不到时刻 ⇒ 出 `null` + `durationKnown=false`**，**不许用时长差顶替**。
4. **`durationKnown` 的判据改按 R-10「拿到真实时刻」**（此前实现是「有飞行时长」即 true；两者对国内线实际重合，因为飞猪的时长就是从 `depTime/arrTime` 算的）—— **不许两套口径并存**；相关段缺一个 ⇒ R-10 不满足 ⇒ 对外「待你确认」。

**对外契约零新增（产品给的批次结论）**：`segments[].depTime/arrTime` 早在 PRD §3.2（§4.5 的示例里就有）⇒ IndexEntry 带时刻是**纯内部改动** ⇒ **SKILL.md / 用例集 / 台账三处指针都不牵动**，只有内部符号清单（`docs/step1-symbol-inventory.md`）要刷。

**测试侧**：AC-8.1 的夹具要按**时刻**构造（B 的门到门 = 780 ⇒ 两段飞行时长之和 = 600、地面停留 = 180）；owner 示例① 不用改（示例数字在两个模型下都成立，锁不住区别）。

---

## 11. 需求可追溯矩阵

| 来源条目 | 落点 |
|---|---|
| D1 v1 范围（去哪儿低价 + 飞猪国内 Tier-1，国际日历 experimental） | §3.6、§10 Step 8 |
| D2 去哪儿登录态有条件纳入首版 | §0.1、§2.1 `RequiresCredential`、§2.2 `ErrNoCredential`、§7 全部、§10 Step 7 |
| D3 成人含税总价、整数分 | §6.1 |
| D4 不给下单链接 | §3.1 出参不含 `jumpUrl`/`otaItemId`；`Offer.Raw` 保留但工具层不下发 |
| D5 7 个固定工具名 | §3.1–§3.7；§8.2 `mcpserver` schema 快照 |
| D6 凭证交付形式 | §7.6、§9.2 |
| D7 权威渠道 ID（下划线小写五项） | §2.1 常量、§3.1/§3.2/§3.6 示例、§6.2 映射表、§10 Step 1（registry 常量与 yaml `go_id` 逐条对齐） |
| D8 鉴权渠道默认参与比价 | §0.2 A1、§3.1 入参 `exclude_auth_channels`、§7.1、§10 Step 4/Step 7 |
| D9 Step 7 走 CDP 登录抓取 | §7.2 主路径、§7.3（服务唯一落盘例外）、§7.6 第 1 层、§10 Step 7 验收 |
| D10 凭证交付三层 | §7.6、§9.2 |
| D11 PRD v1.4 为契约权威 | §3.0 |
| D12 第 8 个工具 `reauth_channel` | §3.8、§7.2、§10 Step 0/Step 7 |
| D13 `comparable = (kind == flight_detail && priceBasis == tax_included)`（route_min 恒 false） | §6.1 规则 3、§6.2 表与常量表、§6.4、§10 Step 1 验收、§11 |
| D14 `cheapest` 只在可比集里选 + 新增 `cheapestAny` | §3.1 出参与说明、§6.1 规则 7、§6.4、§10 Step 1 |
| D16 风控优先的 errorType 归属（`code=7` → `ChallengeRequired`，PRD v1.4 AC-5.10） | §2.2 映射表与判定优先级、§3.1 错误语义、§10 Step 1 |
| PRD v1.4 为契约权威（§4.1 示例按表修 + AC-5.9 三条不变式 + §3.2 四个固定值表为 note 唯一权威） | 头部、§2.2、§3.0、§3.1、§6.2、§10、§11 |
| D15 yaml `go_id` 已落地（commit `6ca4f8f`） | §2.1 常量、§6.2、§10 Step 1（registry 与 go_id 逐条对齐）、§12 |
| `comparable` 判定只留一处实现（`internal/price`） | §6.1 规则 4、§6.2、§10 Step 1 |
| `kind` / `priceBasis` / `comparable` / `note` 四件套在 Quote 级 | §6.1、§6.4、§3.1 出参 |
| `search_airports` 的 `kind` → `placeType` | §3.2 |
| 国际明细 poller 直连必被拦 → 不写 Go 直连适配器 | §9.1 第 4 条、§10 Step 8 |
| 工具名映射（旧 → 新） | `search_cheapest_flights`→`search_flights_multi_source`；`search_transfer_options`→`compare_itinerary_options`；`search_flights`→`search_flight_details`；`channels_status`→`check_channel_health`；新增 `suggest_itinerary_variants`；`search_airports`、`search_cheapest_dates` 沿用 |
| R-1…R-10 判定规则 | §4.1 |
| 三条不变式 | §4.2、§8.2 `suggest` 行 |
| `SuggestEngine.Suggest(legs, index)` 纯函数 / PriceIndex 由聚合层填充 / 工具层只校验与序列化 | §1（`internal/suggest`）、§3.4、§4、§10 Step 4 + Step 6 |
| skill 只能调阈值、不得自造价格 | §0.2 A3、§3.4、§4.3 |
| 飞猪含税口径待实测 → 固定 note、不得宣称语义等价 | §6.4、§6.5、§10 Step 3 |
| 去哪儿航线级粒度 → 固定 note | §6.4、§6.3 |
| 渠道内并发 1 / 渠道间 ≥ 2 | §5.1、§6.4、§10 Step 4 |
| 夹具复制 + sha256 比对脚本 | §8.1、§10 Step 1 |
| per-channel last-success 持久化 + 限流判据 + `not_covered` | §8.6、§10 Step 4 |
| 4xx/限流/人机验证不重试；5xx/超时退避重试 2 次 | §2.2、§5.1、§8.5 |
| `ErrUpstreamChanged` 不许静默空 | §2.2、§5.1、§8.3、§8.5 |
| 去哪儿批量上限统一 25 | §8.2 `channel/qunar` 行、§10 Step 2 |
| go.mod `go 1.25.0` + `toolchain go1.25.0` | §1、§9.3 |
| 不动 `docs/` `reference/` `scripts/`（Step 0/1 期间） | §10 Step 0/1 |
| 不碰归档凭证 | §7.5、§9.2 |

---

## 12. 证据来源与局限

**已核实的一手事实**

- 目标仓库 2026-12-05 晚：**Phase 1 完成，5 个 commit**（脚手架 → 参考实现与调研文档 → 接口契约与交接文档 → 渠道 ID 统一为下划线版并补齐错误形态与风控信号 → **补 `go_id` 契约映射、价格口径注记与 MCP 工具名对齐**），工作区干净；`docs/`、`reference/python/`、`scripts/x5/` 已入库；**已确认无凭证文件进入仓库**（`cookie.txt`/`chrome_cookies.json`/`ck.db`/`ck_raw.json`/`chrome_prof` 均未落地）；`.gitignore` 已覆盖凭证与会话产物。
- `reference/channel-facts.yaml` 已落地（38KB，机器可读事实源）：字段含 `name`（下划线版）、`go_id`（**已由 commit `6ca4f8f` 补齐**：五个比价渠道的 `go_id` 就是权威五项，唯一不同名的是 `fliggy_intl_poller` → `fliggy_intl_detail`）、`auth`、`rate_limit`、`validation_status`、`go_port`、`reference_implementation`、`cross_channel.price_normalization`；`meta.go_id_map` 登记映射关系。**Go 常量 / JSON 输出字段 / 夹具目录名一律用 `go_id`**。
- yaml 的 `cross_channel` 里 `qunar_lowprice` / `fliggy_intl_calendar` 的 `comparable` 仍是旧值 `true`，迁移 worker 正在按新公式重填并加 `meta.comparable_formula`；**Step 1 以本方案 §6.1 的公式为准**，落地时若 yaml 未更新则在提交说明里记下待改。
- MCP Go SDK v1.9.0 已在本地模块缓存（`github.com/modelcontextprotocol/go-sdk@v1.9.0`），`go1.25.0` 工具链也在缓存里，离线可构建；已核对 `mcp.AddTool[In,Out]` / `ToolHandlerFor` / `jsonschema` tag / `CallToolResult.IsError` 自动置位 / `StdioTransport` 的实际签名。
- `scripts/x5/poller_resps.jsonl` 有 6 条 HTTP 200 / 223–255KB 的真实 JSONP 响应 → 国际明细路线曾走通；但正文只截 800 字符，`flightItems` 未经完整留存，实施时需重新验证。
- 归档目录里的明文凭证**未复制、未使用**，也不进仓库或 sidecar 默认配置。

**局限（结论可能随新证据变化）**

1. **飞猪国内价格含税口径未实测**——这是全案最大的未验证假设，排序正确性直接依赖它。
2. **去哪儿登录态列表从未在真实有效 cookie 下验证过 `code=0`**——历史上有一次 `code=0` 记录（cookie 含 `JSESSIONID`）但不可复现；`docs/qunar-login-session.md` 明确列为「仍需人工完成的一步」。
3. **`JSESSIONID` 有效期只有「数十分钟到数小时」的粗略观测**，无精确 TTL。
4. **国际明细（poller）能拿到 `flightItems` 的证据不完整**（响应被截断留存），且**直连路径已验证被拦**（poller 抓包日志 91 条请求里 80 条是 `_____tmd_____` punish 链，页面自身发起的 6 条全部 200）——只能走 sidecar 真实浏览器上下文。
5. **侧载接口无版本承诺**，任何一条参数或路径都可能随前端改版变化——这正是契约测试与熔断存在的原因。
