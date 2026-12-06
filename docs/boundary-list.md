# 可测断言边界清单（输入 → 期望 errorType / 集合 / ok / dataEmpty）—— v3.1

> 基准：**PRD v1.9**（`66f61f4` + 澄清 `a1b7013`；澄清不动版本号；§7.1「整体超时」行 + 表下注是第 26 行的依据）。
> 本清单是**研发侧给测试侧的断言基线**：每一行都是「上游输入 → 对外 errorType / coverage 归属 / 整体 ok / dataEmpty」的确定映射，测试侧可逐行写断言。
> 口径权威仍是 PRD；本清单只做**逐行落地映射**，**不新增、不改写**任何 errorType 语义。
> 变更史：v1（24 行）→ v2（25 行：第 17 行改写 + 新增第 25 行）→ v3（26 行）→ **v3.1（勘误：第 26 行，见下方「v3.1 勘误」）**。

`class` 列是**内部 kind**（诊断用），`errorType` 列是**对外值**（PRD §4.0 枚举）。两者**绝不能混** —— 内部 kind 不出现在响应的 `errorType` 字段（TC-AC4-11）。

## v3 相对 v2 的改动（6 处生效 + 1 处按裁定不改，其余 20 行逐字不变）

| # | 改哪 | 改成什么 | 依据 |
|---|---|---|---|
| 1 | 第 12 行 内部 kind | **保持 `parse` 不改** | 李阳裁定：404 单独成行、内部 kind `parse` 是**有意细分**；PRD §7.1 只管对外行为，不规定内部 kind（**这条覆盖老四-产品的复核建议**，见下方「与产品复核意见的差异」） |
| 2 | 第 13 行 输入 | 「除 401/403/407/429」→ 「除 401/403/407/**404**/429」 | 李阳裁定：404 归第 12 行，第 13 行排除 404（避免 404 在两行重复） |
| 3 | 第 20 行 对外 errorType | `NoData`（不是错误）→ **无（不进响应体）** | PRD §4.0：`NoData` **仅供内部诊断、不进响应体的 `errorType`**；§7.1 第 1109 行该行 errorType 列写「**无**」；AC-4.6 明写 `errorType` **不为** `NoData`。**内部 kind `no_data` 保留** |
| 4 | **新增第 26 行** | 「整体超时（工具级 15 秒墙钟耗尽、未取得任何渠道结果）」 | PRD §7.1 第 1113 行（v1.7 新增的第 22 行）+ 李阳裁定的工具级两种边界。**内部 kind 另立，不复用渠道级的 `network`** |
| 5 | 第 10 行 重试列 | 「否（等 `retryAfterSec`）」→「否（`retryAfterSec` 是给用户的等待提示，**不在工具内 sleep**）」 | PRD §7.2：限流**不重试**、不得密集重试。若实现侧照字面在工具内等 300 秒，会顶穿工具级 15 秒预算、整体退化成 `Timeout`（老四-产品提示） |
| 6 | 第 15 / 18 行 | 加注 PRD 出处 | 第 15 行（`bstatus.code=-50`）只在 §3.7.2 判定表有锚点、§7.1 矩阵无单独行；第 18 行（响应体过大）在 PRD 无出处 —— 两行都是**实现侧兜底**，标注出来免得测试侧找不着依据 |
| 7 | 第 16 行 输入 | 补半句「**按网络类同处理**」 | 李阳对「第 10 / 16 行措辞」的裁定（台账 §6.2）：PRD §7.2 的重试行字面只写「网络超时 / 5xx → 重试」，「网络不可达」不在字面里 —— **这半句正是把它纳入重试的那半句**。**行为不变**（重试列仍是「工具内退避重试 2 次」），只是把依据写进清单 |

### 与产品复核意见的一处差异（按裁定执行）

老四-产品的只读复核建议「第 12 行（HTTP 404）内部 kind 由 `parse` 改成 `http_status`，与第 13 行归类一致」（理由：PRD §7.1 把 404 与其余 4xx 放同一行）。**李阳裁定：第 12 行不改** —— 404 单独成行、内部 kind `parse` 是**有意细分**，PRD §7.1 只规定对外行为、不规定内部 kind。**按裁定执行：第 12 行内部 kind 保持 `parse`。** 对外 errorType 两行都是 `ChannelUnavailable`，不受影响。

（这是本清单 v3 相对「产品复核意见」的**唯一**差异；其余五处改动与产品意见一致。）

## v3.1 勘误（2026-12-06：第 26 行「整体超时」的 coverage 归属）

**触发**：李阳-项目经理 2026-12-06 交守门第 3 步时，要求核对「整体超时」行的 coverage 断言是否已按 **PRD v1.9 澄清 ①**（被掐断的渠道进 `channelsFailed`）。逐字核 PRD 与本清单 ⇒ **本清单第 26 行与 PRD 冲突**：本清单写「四集合全空」，而 PRD §7.1「整体超时」行写「**被整体预算掐断的渠道进 `channelsFailed`**；其余集合无条目时是 `[]`」，§7.1 表下「超时口径」注写「所以上表『整体超时』行的 coverage **不是字面的「四集合全空」**」。

**改哪（1 行 + 基准行 + 变更史；其余 25 行逐字不动）**：

| # | 改哪 | 改成什么 | 依据 |
|---|---|---|---|
| 1 | 第 26 行 上游输入 | 「未取得任何渠道结果」→「**未取得任何渠道结论**：既无成功结论、也无失败结论」 | PRD v1.9 澄清 ①（§4.0 `Timeout` 行同步写明确） |
| 2 | 第 26 行 coverage 归属 | 「**四集合全空**」→「**被整体预算掐断的渠道进 `channelsFailed`**（它们『未完成』：尝试过但没给出结论，**且同时在 `channelsQueried`**）；本次压根没参与的渠道进 `channelsSkipped`；其余集合无条目时是 `[]`」 | PRD §7.1「整体超时」行 + 表下「超时口径」注 + 「超时三条并列」 |

**为什么现在改**：PRD 是契约权威（口径**未动**，是实现侧先前停在旧口径），本清单是研发侧给测试侧的断言基线 ⇒ 留着冲突，测试侧按澄清 ① 写断言时必然与基线对不上。

**连带（实现侧，同一笔修）**：`internal/mcpserver/aggregate.go` 的 `verdict` 超时分支原先返回 `emptyCoverage()`（四集合全空）⇒ 已改为 `coverageDTO(res)`：被掐断的渠道按渠道级失败进 `channelsFailed`、同时在 `channelsQueried`（不变式①仍成立），本次没参与的渠道在 `channelsSkipped`（不变式②仍成立）。**PRD v1.9 澄清 ① 之外未动任何口径** —— errorType 枚举、对外字段集、类型、其余 25 行全部不动。

## 清单（26 行）

| # | 上游输入 | 内部 kind（class） | 对外 errorType | coverage 归属 | 重试 | 整体 ok | dataEmpty |
|---|---|---|---|---|---|---|---|
| 1 | 凭证文件不存在 / 尚未 CDP 登录（**压根没凭证**） | `auth_required` | `CredentialRequired`（诊断用） | `channelsSkipped`（reason=`no_credential`），**不进** `channelsQueried` | 否 | true | 不由它决定 |
| 2 | 上游 `code=8` | `credential_invalid` | `CredentialExpired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 3 | 2xx 正文是登录页 HTML（命中「请登录 / 未登录 / 登录后 / 重新登录 / 登录已过期 / 登录失效 / 会话已过期 / 登录超时 / redirecttologin / sign in / log in」） | `credential_invalid` | `CredentialExpired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 4 | HTTP 401 / 407 | `credential_invalid` | `CredentialExpired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 5 | 上游 `code=7` | `risk_control` | `ChallengeRequired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 6 | 上游 `bstatus.code=10004` | `risk_control` | `ChallengeRequired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 7 | 2xx 正文是 HTML 且命中风控关键词（滑块 / x5sec / punish / challenge / captcha / 访问过于频繁 / 异常流量 / `_____tmd_____`） | `risk_control` | `ChallengeRequired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 8 | HTTP 403 | `risk_control` | `ChallengeRequired` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 9 | **风控信号与失效信号同时出现** | `risk_control`（**风控优先**） | `ChallengeRequired`（**不得**是 `CredentialExpired`） | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 10 | HTTP 429 | `http_status` | `RateLimited`（带 `retryAfterSec`） | `channelsFailed` + `channelsQueried` | 否（`retryAfterSec` 是给用户的等待提示，**不在工具内 sleep**） | true | 不由它决定 |
| 11 | HTTP 5xx | `http_status` | `ChannelUnavailable` | `channelsFailed` + `channelsQueried` | 工具内退避重试 2 次 | true | 不由它决定 |
| 12 | HTTP 404 | `parse`（**有意细分**：404 归 `parse`、其余 4xx 归 `http_status`；PRD §7.1 只管对外行为，不规定内部 kind） | `ChannelUnavailable` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 13 | HTTP 4xx（除 401/403/407/**404**/429） | `http_status` | `ChannelUnavailable` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 14 | 上游 `code=-1` / `bstatus.code=1999` | `upstream` | `ChannelUnavailable`（文案细分 `signature_failed`） | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 15 | 上游 `bstatus.code=-50`（**实现侧兜底**，PRD §3.7.2 判定表有锚点、§7.1 矩阵无单独行） | `upstream` | `ChannelUnavailable`（文案细分 `upstream_param_error`） | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 16 | 网络不可达（**按网络类同处理**） | `network` | `ChannelUnavailable` | `channelsFailed` + `channelsQueried` | 工具内退避重试 2 次 | true | 不由它决定 |
| 17 | **渠道级**单次请求超时（该渠道自己的请求预算耗尽） | `network` | `ChannelUnavailable` | `channelsFailed` + `channelsQueried` | 工具内退避重试 2 次 | true | 不由它决定 |
| 18 | 响应体过大（解析不出结构）（**实现侧兜底**，PRD 无对应行） | `parse` | `ChannelUnavailable` | `channelsFailed` + `channelsQueried` | 否 | true | 不由它决定 |
| 19 | 2xx + 合法 JSON，且**不在**已列业务码里 | —（正常） | — | `channelsSucceeded` + `channelsQueried` | — | true | 由 A 类渠道报价条数决定 |
| 20 | 渠道正常但确实无报价（`ErrNoData`） | `no_data`（**仅内部诊断**） | **无（不进响应体）** | `channelsSucceeded` + `channelsQueried`（**成功但无价不是失败**） | — | true | **true** |
| 21 | 入参非法（`dep`/`arr` 为空、`date` 非 `YYYY-MM-DD`） | `invalid_input` | `InvalidArgument` | 不进任何渠道集合 | 否 | **false** | — |
| 22 | 城市 / 机场解析不到 | `not_found` | `NotFound` | 不进任何渠道集合 | 否 | **false** | — |
| 23 | 实际尝试的渠道非空且**全部**失败 | — | `AllChannelsUnavailable`（第三批聚合层翻译） | `channelsFailed` 覆盖全部 queried | 否 | **false** | — |
| 24 | 全部渠道都被跳过（都没发起过请求） | — | —（**不得**是 `AllChannelsUnavailable`） | `channelsSkipped` | 否 | true | 视 A 类渠道而定 |
| 25 | **凭证格式非法**（凭证文件在，但内容/字段格式非法；**本地判定、不触网**，请求从未发出） | `credential_invalid`（内部细分 `malformed_credential`） | `CredentialExpired`（诊断用） | `channelsSkipped`（reason=`malformed_credential`），**不进** `channelsQueried`、**不进** `channelsFailed` | 否 | true | 不由它决定 |
| 26 | **整体超时**（工具级 15 秒墙钟耗尽、**未取得任何渠道结论**：既无成功结论、也无失败结论） | `timeout`（`apperr.ErrTimeout`，**整体级哨兵；不复用**渠道级的 `network`） | `Timeout` | **被整体预算掐断的渠道进 `channelsFailed`**（它们「未完成」：尝试过但没给出结论，**且同时在 `channelsQueried`**）；本次压根没参与的渠道进 `channelsSkipped`；其余集合无条目时是 `[]` | 否 | **false** | — |

## 四条实现约束（与第 12 / 13 / 20 / 26 行直接相关）

1. **第 20 行与 `apperr` 层的内部映射不冲突**：`KindCode(ErrNoData) == "NoData"` 这条**内部**断言保留；但**聚合层不得把 `no_data` 写进响应体的 `errorType`** —— 渠道正常但无报价 ⇒ `dataEmpty=true` + `quotes=[]`，响应体**不得出现** `errorType`（PRD §4.0 / §7.1 / AC-4.6）。第三批聚合层落地时补一条断言守它。
2. **第 4 行与第 25 行在哨兵层不可区分**：`apperr.ErrCredentialInvalid` 与 `apperr.ErrAuthRequired` 是**同一个 error 值**（`apperr.go` 的别名）⇒「HTTP 401/407（failed 语义）」与「凭证格式非法（skipped 语义）」只能靠 coverage 的 `reason` 字段区分。**实现侧不许拿同一个哨兵同时表达 skipped 与 failed**：failed 用哨兵、skipped 用 `reason`，两处分别断言。
3. **第 26 行的唯一产出点是聚合层**：`httpx` 自此**不产出任何 `ErrTimeout`**（渠道级任何超时都归 `ChannelUnavailable`，见第 17 行）⇒ 对外 `Timeout` 若聚合层不实现，就是**永不出现的枚举值**。判定用**聚合层自己的 ctx 状态**（`DeadlineExceeded`），不从渠道错误反推。工具级 15 秒耗尽的另一种边界（**已有渠道结果**）⇒ 整体 `ok=true`、未完成渠道按**渠道级失败**进 `channelsFailed`（`ChannelUnavailable`，cause=整体预算耗尽）、已完成渠道结果照常（李阳裁定）。**构造这个错误时必须显式带 `apperr.ClassTimeout`**（`apperr.New(apperr.ErrTimeout, apperr.ClassTimeout, …)`）—— `apperr.KindOf` 对**显式带 class** 的错误优先返回它写下的 class，误写 `ClassNetwork` 会让内部 kind 退回 `network`、与渠道级同值。
4. **出参层的「未知」不许塌成 `0`（第三批硬约束）**：领域层 `Suggestion.DurationMin` / `Leg.DurationMin` / `Suggestion.DurationDeltaMin` **三个字段都已由 `int` 改成 `*int`**（`nil` = 未知，PRD §4.5 / §7.6）——「未知」在类型上就不能与「0 分钟」混淆。**出参层仍要守住**：填对外字段时**不许把领域层的 `0` 当成「与基准持平」搬出去** —— **时长未知 ⇒ 对外的时长差字段是 `null`**（PRD §7.6 / §4.5 / AC-9.7）；`durationKnown == false` 时不许出现任何「差 0 分钟 / 与基准持平」的表述。**同理，排序时 `nil` 必须显式排到末尾**（PRD 第 622 行「`null` 排最后」）—— 不许用 `0` 或 `-1` 顶替 `nil`。**残留风险点**：`IndexEntry.DurationMin int`（注释「0 表示该条报价没有真实时长」）与 `Option.DurationMin int`（候选总时长）仍是 `int` —— 若它们的 `0` 会原样流进 `Leg.DurationMin` / `Suggestion.DurationMin`，必须一并处理（改 `*int`，或在取价处把「无时长信息」显式转成 `nil`），**不许让 `0` 流到出参层**。

## 四条不变式（`coverage.Validate` 会实际校验，测试侧可直接构造 `coverage.Build` 的输入来断言）

1. `channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、两两互斥）。
2. `channelsSkipped ∩ channelsQueried == ∅`（被跳过 = 压根没发起请求）。
3. `AllChannelsUnavailable` **只在** `channelsQueried` 非空且全部失败时触发（被跳过的渠道不参与该判定）。
4. 内部 kind **绝不**出现在响应的 `errorType` 字段；`errorType` 只出 PRD §4.0 枚举。

## 本清单**不覆盖**的 PRD §7.1 行（有意排除，不是漏写）

以下 6 行属于 **CDP 登录流程 / `reauth_channel` 工具**的错误，不走比价工具的渠道适配器路径，因此**不进**这份输入面清单：

`LoginRequired`、`browser_unavailable`、`login_abandoned`、`login_state_missing`、`credential_store_unwritable`、`Internal`。

老大-测试那边已把 PRD §7.1 逐行覆盖补到 22 行；这 6 行的落点以**测试侧的用例集**为准，本清单不重复登记。
