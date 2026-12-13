# 细化需求说明：flight-mcp —— Go 版多渠道比价 MCP 服务 + 行程票价建议 skill

- 文档版本：**v1.20**
- 日期：2026-12-12（v1.1 / v1.2 / v1.3 / v1.4 / v1.5 / v1.6 / v1.7 / v1.8 于 2026-12-05 同日增补；v1.9 / v1.10 / v1.11 于 2026-12-06；v1.12 / v1.13 / v1.14 / v1.15 于 2026-12-07；**v1.16 / v1.17 / v1.18 / v1.19 / v1.20 于 2026-12-12**）
- 作者：老四-产品（v1.3 的改动由 大姐夫-研发 按 李阳-项目经理 的裁定代改，老四-产品复核并补全 §11 Q10 及相关条目）
- 需求方：李阳-项目经理（转 owner 2026-12-05 两句话需求 + 三条追加决定）
- 实施： 大姐夫-研发　　测试： 老大-测试
- 项目路径：规格正文在 `/Users/liyang129/code/flight-mcp/docs/spec/prd-flight-mcp.md`（迁移 worker 首个 commit 后并入仓库）；本文件是同源副本，产品侧继续维护到并入完成为止
- 依据材料：`docs/fliggy-domestic-feasibility.md`、`docs/fliggy-international-feasibility.md`、`docs/qunar-flight-feasibility.md`、`docs/qunar-login-session.md`、`docs/qunar-auth-cookie-design.md`（鉴权渠道接入设计）、`reference/channel-facts.md`（接口事实清单）、`reference/python/qunar_flight/*`、`scripts/x5/poller_resps.jsonl`

**v1.1 变更（owner 2026-12-05 决定）**：需要鉴权才能访问的接口**纳入范围**——最终用户可配合提供 cookie，这类渠道不再因「需要人工登录」被排除。本版新增/改动：§1.2 G-6、§2 凭证供给层、§3.1 渠道准入改为 A/B/C 三类、**§3.6 鉴权类渠道专章**（范围、能力差别、凭证流转与硬约束、降级与用户提示、交付形式对比与推荐）、§4.0 新增两个 errorType、§4.1 明确不接受凭证参数、§4.7 健康检查补凭证状态、§7.1/§7.2/§7.5/§7.6 补凭证类分支、§8 决策 ① 修订 + 新增决策 ⑤、§9 新增 AC-13、§10 非目标 ⑦ 修订、§11 Q2 修订 + 新增 Q7、§12 交付物补 2 条。

**v1.2 变更**：

1. **凭证获取方式换掉**：owner 追加决定——cookie 会经常变化，用户手贴会在使用中感到不可用；改成由 skill 驱动 **CDP 登录抓取**。新增 **§3.7「CDP 登录取凭证流程」**、**§4.8 新工具 `reauth_channel`**、§4.0 四个新错误类型（`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`）、§3.6.5 交付形式收敛为「CDP 抓取为主路径」。
2. **报价对象字段定死**：新增四个 Quote 级字段 `kind`（报价粒度）/ `priceBasis`（含税口径枚举）/ `comparable` / `note`；`comparable` 恒等于 `(kind == "flight_detail" && priceBasis != "tax_unknown")`（**该公式已在 v1.3 收紧为 `== "tax_included"`**）；`search_airports` 的 `kind` 改名 **`placeType`**（取值集合不变），避免同名不同义。文档里单条报价对象叫 **Quote**，**数组 JSON 字段名保持 `quotes` 不变**（测试侧 132 条用例与 §4.x 的引用都绑着它）。§3.2、§3.3、§3.4、§4.3、§9 同步。
3. **飞猪国内含税口径改为「待实测确证」**（`priceBasis = tax_unknown`），确证前该渠道报价不参与跨渠道 cheapest 结论，只在列表里带固定 note 展示（Step 3 抓真响应后回填）。
4. **owner 三条拍板写进正文**：国际线首批只做日期级比价（示例①在国际线只给「待你确认」、示例②在国内线可自动采纳）；先不建 GitHub 远端，验收条目改为本地可复现命令 / 本地 golden 比对；门槛「省 ≥100 元、多花 ≤180 分钟」是默认值且可覆盖。
5. **§9 验收重排**：**AC-13 保持 v1.1 的 AC-13.1..13.10 不动**（测试侧已按它实现，TC-AC13-1..13 为等价实现；仅 AC-13.1 的断言位置按 v1.2 的 coverage 四集合从 `channelsFailed` 改到 `channelsSkipped`）；新增 **AC-14**（CDP 登录取凭证，测试侧 TC-G-1..9 为等价实现）；AC-1/AC-2/AC-3/AC-5/AC-8/AC-9/AC-12 按上述口径修订；**删除一切依赖 PR / CI 的前提**，改为本地可复现命令或本地 golden 比对。
6. **§11 收敛**：Q6（默认门槛）、Q7（交付形式）、Q8（工具参数）、Q9（过期时间来源）全部关闭并写明结论；新增 Q10（Step 3 口径实测的负责人与回填口径）。

**v1.3 变更**（李阳-项目经理 2026-12-05 裁定）：

1. **可比性口径再收紧**：`comparable` 恒等于 **`(kind == "flight_detail" && priceBasis == "tax_included")`**（上一版是 `!= "tax_unknown"`，现在 **`tax_excluded` 也不可比**）。理由两条：① **粒度不同** —— `route_min` 是「某航线当日最低价」（无航班号），`flight_detail` 是「某条航班价」，两边口径都确证了也不是同一个东西；② **覆盖缺口方向性** —— 新机场（PKX/PVG/TFU）在低价库里查不到、价格系统性偏高，混排会把「查不到」误读成「更贵」。因此 **`route_min` 类渠道（`qunar_lowprice`、`fliggy_intl_calendar`）恒 `false`**（与税口径是否确证无关），`qunar_list` 恒 `false`。§3.2、§3.4、§9 的 AC-2.10 同步。（**注：该渠道自 v1.10 起延后、不在首批**；此处的 `comparable` 口径与公式一字未变。）
2. **`priceBasis` 的语义钉死**：描述的是**我们对外输出的那个总价的税处理**，不是上游某个原始字段的形态 —— 结构可证或实测确证 → `tax_included` / `tax_excluded`，判不出来 → `tax_unknown`，**`tax_excluded` 不能作为默认猜测**。据此，国际两渠道（`fliggy_intl_calendar` / `fliggy_intl_detail`）的 `priceBasis` 由 `tax_excluded` 改回 **`tax_included`**（票面与税分开给，但 `totalPrice = price + tax` 对外输出的总价含税）；`fliggy_intl_detail` 的 `comparable` 由公式得出 `true`。§3.2、§3.3、AC-2.9 同步。（**注：国际两渠道自 v1.10 起一律延后、不在首批**；此处的 `priceBasis` 语义一字未变。）
3. **新增 `cheapestAny`**：`cheapest` 只在 `comparable == true` 的报价里选（可比子集为空 → `null`）；**`cheapestAny` = 列表里价格最低的一条（任何 `kind` 都算），必须带 `kind` 与 `note`** —— 用途是把「更低但口径/粒度不可比」的价显式暴露出来，而不是藏起来。§4.1 出参、AC-1.7 同步。
4. **一条实现约束**：`priceBasis` 常量、`comparable` 判定、`cheapest` / `cheapestAny` 选取必须**共用同一份数据**（同一份常量表 / 价格索引），不得各算一遍 —— Step 3 回填口径后若三处算法不一致，会出现「note 说确证了但 comparable 还是 false」这类自相矛盾。
5. **§11 的 Q10 关闭**（不再是开放问题）：Step 3 税口径实测**由研发执行**（测试不参与实测）—— 抓一次真实响应，记录 `price` / `ticketPrice` / `buildPrice` 三者关系、是否含税、`totalPrice` 的计算方式 → 结论写 `docs/fliggy-price-basis.md` → price 包里该渠道的 `priceBasis` 常量从 `tax_unknown` 改成确证值 + **一条契约测试锁死该常量** → 同步 PRD §3.2/§3.3 与 `reference/channel-facts.yaml` 的 `price_normalization` 与 `meta.comparable_formula`；**`comparable` 由公式自动得出，不手改任何渠道的 comparable 值**。验收 = 回填后契约测试仍绿 + 该渠道固定 `note` 文案随之切换。**Step 3 期间测试不得断言含税、不得断言跨渠道语义等价。**
6. **产品侧复核补全（老四-产品）**：§3.2 `priceBasis` 枚举说明补「`tax_excluded` = 上游把税分开给而我们没求和时用，**本项目当前没有渠道落在这个值**」；§3.2 表下补 **`fliggy_intl_detail`（二期）`comparable == true` 的边界**（仍是 experimental、不进自动化验收、可得性受 x5 风控影响）；§3.3 回填流程、AC-2.12/AC-2.13、§7.5、§12 交付物 12 同步；「不可比时必须遵守的三条」标题更正为**四条**。

**v1.4 变更**（李阳-项目经理 2026-12-05 裁定）：

1. **`code=7` 的 errorType 归属纠正**：§4.0 的 `CredentialExpired` 行与 §7.1 降级矩阵对应行的触发条件**去掉 `code=7`**，改成「上游 `code=8` 或返回登录页 HTML」；§7.1 表后补一句**风控优先**：`code=7`/10004/滑块/x5 → `ChallengeRequired`，`code=8` → `CredentialExpired`。与 §3.7.2 判定表、AC-5.7 / AC-5.8 / AC-13.11 一致（这四条不改）。`CredentialRequired`（缺凭证 → `channelsSkipped`，诊断用）与 `CredentialExpired`（凭证失效 → `channelsFailed`）仍是两个不同的值。
2. **§4.1 的 JSON 示例与表格对齐**：`channelsQueried` 的口径是「本次**实际发起**查询的渠道」，**被跳过的渠道不在其中**。示例里把 `qunar_list` 从 `channelsQueried` 去掉（它只留在 `channelsSkipped`，`reason="no_credential"`），并把 `fliggy_intl_calendar` 补进 `channelsQueried`（它在 `channelsFailed` 里）；§4.1 表格的示例值同步改。（**注：自 v1.10 起 `fliggy_intl_calendar` 延后、不在首批**，§4.1 示例已改回国内线渠道组合。）
3. **新增 coverage 四集合的三条不变式**（§4.1 + 新增 AC-5.9，与测试侧用例集 §1.2.2 一致）：① `channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、互斥）；② `channelsSkipped ∩ channelsQueried == ∅`；③ `AllChannelsUnavailable` 只在实际尝试的渠道非空且全部失败时触发。**示例与表格冲突时以表格为准。**
4. **新增 AC-5.10**：风控优先的可测断言（`code=7`/10004/滑块/x5 → `ChallengeRequired`，不得是 `CredentialExpired`）。

**v1.5 变更**（owner 2026-12-05 拍板，李阳-项目经理转达；与 skill 规格 `docs/spec/skill-flight-price-planner.md` §11 D-2 口径一致）：

1. **§11 Q1 关闭**：国际 poller 的 sidecar 实时抓取**二期再开**，首批先用 **fixture 回放**固化口径（与 §12 交付物 4 的「大姐夫-研发（二期）」一致，本版不改交付物）。
2. **§11 Q4 关闭**：儿童票/婴儿票**首批不做独立工具**——儿童价只在国际明细渠道有，**不参与跨渠道排序**；若日后需要，做成 `search_flights_multi_source` 的一个额外参数（**备选路径，非当前交付**）。
3. **补记 §5.6 的档位说明**（正文改动见 commit `75d7b75`，本次一并补进变更记录）：owner 拍板**国际线拿到真实起降时刻后，调换游玩顺序这类建议按门槛自动采纳**（与国内线一致、**无额外金额门槛**）；首批国际线只有日期级比价、拿不到时刻，仍只给「待你确认」。判定依据是工具返回的 `durationKnown`，**不查城市属国**。

**v1.6 变更**（owner 2026-12-05 拍板，李阳-项目经理转达；**PRD 国际线档位口径的最后一遍收口**）：

1. **§5.5 档位表**：国际线列的「加中转站类建议」「调顺序类建议」两行加「**首批（拿不到真实时刻、`durationKnown == false`）**」限定；表后补一条**拍板注**——档位由工具返回的 **`durationKnown`** 决定、**不查城市属国**，**拿到真实时刻后按同一条门槛判定、可自动采纳**（与国内线一致、**无额外金额门槛**）。
2. **§5.5 硬性要求**：「国际线上不得输出含时长代价的断言」收窄到**首批**（拿不到真实时刻时），并写明拿到真实时刻后该限制解除。
3. **§5.6 示例编号口径统一**：新增「**示例编号口径**」——示例①/② 指**建议类型**（**① = 加中转站类、② = 调顺序类**），可套在**国内线或国际线**上，落到哪一档由 `durationKnown` 决定（**不查城市属国**）；两张判定表按「能拿到时刻」的情形逐项判定。**两个示例本身未动。** skill 规格 §8 同步补同一句（两份文档从此口径一致）。
4. **§3.1 渠道准入注、§1.2 G-8、§7.5 诚实性、§7 决策 ⑥ 结论段**：把「国际线一律只给待确认」这几处**无条件**表述统一收窄为**首批（无真实时刻）**口径，并补上拍板结论。**判定语义不变**（`durationKnown` 优先、不查城市属国、不设额外金额门槛）。
5. **AC-8.13**：判定断言**原样保留**，只在末句补「本条适用于**首批（无真实时刻）的国际线**；拿到真实时刻后按同一条门槛判定，**判定断言不变**」。
6. **AC-8.14**：对照轴从「国内线 / 国际线」改成「**有没有拿到真实时刻**（`durationKnown`）」——拿到 → `meetsConstraints == true`、可自动采纳；拿不到 → 只给「待你确认」。
7. **AC-9.7**：标题与正文加「**首批**国际线输出口径（本条**仅适用于拿不到真实时刻时**）」限定，并点明模板句「国际线目前只能按日期比价，具体航班与时刻要出票页确认」**仅首批适用**。
8. **澄清 v1.2 变更记录第 4 条**：那里写的「示例①在国际线只给待确认、示例②在国内线可自动采纳」指的是**首批（无时刻）口径**，不是无条件的国际线规则——**以本版与 §5.5 拍板注为准**。

**v1.7 变更**（李阳-项目经理 2026-12-05 裁定；**错误语义与 HTTP 状态码映射收口**）：

1. **§7.1 降级矩阵加 5 行**（17 → 22 行）：「鉴权渠道凭证格式非法（本地判定，不触网）」「HTTP 401 / 407」「HTTP 403」「其余 4xx（含 404）」「整体超时（工具级 15 秒墙钟耗尽，未取得任何渠道结果）」——**措辞由李阳-项目经理逐字给定，本版不改一字**。前四行是**渠道级**（该渠道缺席，其余渠道照常，整体 `ok=true`），第五行是**整体级**（`ok=false`、四集合全空）。
2. **§7.1「渠道被限流」行补半句**：`HTTP 429` 也归本行（`RateLimited` + `retryAfterSec`），**不另起一行**（免得两行说同一件事）。
3. **§4.0 三处补半句**：`Timeout` 行触发条件补「**整体超时**（工具级 15 秒墙钟耗尽，未取得任何渠道结果，`ok=false`；见 §7.1 对应行）」；`CredentialExpired` 行触发条件补「**或本地判定凭证格式非法**（格式错、不触网；进 `channelsSkipped`、`reason="malformed_credential"`）」；`NoData` 行补「**仅供内部诊断**（内部 kind `no_data`）——**不进响应体的 `errorType`**：渠道正常但无报价由 `dataEmpty=true` + `quotes=[]` 表达（AC-4.6、§7.1 两行）；枚举值保留。」
4. **§7.1 表下补两条注**：①「**超时口径（v1.7 收口）**」——**渠道级任何超时**（单次请求超时、该渠道重试+退避超过自身预算）→ `ChannelUnavailable`；**`Timeout` 只用于整体级**（工具级 15 秒墙钟耗尽且未取得任何渠道结果时）；②「**403 一律判风控**」——状态码即判据、不看响应体，误判代价可控（渠道级失败、其余渠道照常、整体 `ok=true`）。
5. **AC-5.1** 的行数从「v1.2 起共 17 行」改成「**v1.7 起共 22 行**」——AC-5.1 要求按 §7.1 **逐行**构造输入，没有「整体超时」这一行测试侧无法逐行覆盖。
6. **新增 AC-1.8**：把 §3.2 表下**已有**的 `fliggy_intl_detail`（二期）边界注落成可测条目（**不改口径**）——`comparable == true` 但仍 experimental 的渠道，二期启用前不参与任何跨渠道 `cheapest` 结论（skill 侧对应 SP-17，测试侧 `TC-AC9-11【二期】`）。

**v1.8 变更**（李阳-项目经理 2026-12-05 批准；**只补列举，口径一个字未改**）：

1. **§4.1 的 `channelsSkipped.reason` 取值枚举补第四个值 `malformed_credential`**：§4.0 的 `CredentialExpired` 行与 §7.1 的「鉴权渠道**凭证格式非法**」行（v1.7）**已经用上** `reason="malformed_credential"`，而 §4.1 只列了三个值（`no_credential` / `disabled_by_user` / `not_applicable`）——同一份 PRD 两处不一致。**只补列举**：该形态仍属「主动跳过」而非失败（本地判定、不触网，不进 `channelsFailed`），**§4.0 / §7.1 的口径与 §4.1 的三条不变式①②③一律不动**。实现侧已落（研发 `f53e035` 的 `internal/coverage` `coverage.ReasonMalformedCredential`），测试侧按同一值断言。

**v1.8 澄清（不动版本号，2026-12-05；只把既有规则写明确，口径未变）**：§3.2 补 `segments[].durationMin` 的 `null` 规则；§7.6 补「未知一律 `null`、判未知只认 `durationKnown`、已知 0 是合法值不得改写成 `null`」；补「option 的 leg 不带时长字段」。**这三处是把 §4.5 / §7.6 已有的规则写明确 + 加一条禁令，不新增口径** —— 版本号不动，三处指针（SKILL.md / 用例集 / 台账）均不牵动。

**v1.8 澄清（不动版本号，2026-12-06；只把既有规则写明确 + 补一条边界行为，口径未变）**：① **§4.6 候选生成规则②** 把 `cities` 的所指写明为**整条行程的城市序列（含首末两端）** —— 故 `cities.length ≤ 6` 时可排列的中间城市 ≤ 4、全排列 ≤ 24 个排列（原文括注写的「排列数 ≤ 120」是同一句里的粗算，按中间城市数算是 ≤ 24）；并**补一条边界行为**：`cities.length > 6` **不报错、也不生成顺序调整候选**（加中转站、平移日期两类候选照常）—— 与实现现状一致（`internal/suggest/candidates.go` 的 `maxPermutationCities = 4`），**无代码改动**。② **§5.2 表下补「R-5 的判定口径」**：R-5 按**夜数**判定（本层只有日期粒度、拿不到起降时刻，小时口径判不了，§7.6），`minStayHours` 按 **1 夜 = 24 小时**向上取整折算成夜数（12 ⇒ 至少 1 夜），**过境不过夜（0 夜）不适用 R-5**，每城停留夜数**不得少于基准方案**（顺序调整须逐一相等，§5.3）—— 与实现现状一致（`internal/suggest/judge.go` 的 `minStayNights` 与 R-5 判定），**无代码改动**。**这两处是把 §4.6 / §5.1 / §5.2 / §5.3 已有的规则写明确，不新增口径** —— 版本号不动，三处指针（SKILL.md / 用例集 / 台账）均不牵动。

**v1.9 变更**（李阳-项目经理 2026-12-06 裁定；**对外响应字段集变更**，故版本号 +1）：

1. **§4.0 失败包络带 `data`**：整体级失败（`ok=false`）的响应体由「`{ok, error, errorType}`」三字段改为**四字段** —— 外加 `data`，其中**只装 `coverage`**（`data.coverage`）。依据两条：① **§7.1 的两行要求 coverage 在响应体里可观察** ——「整体超时」行写「空（四集合全空）」、「全部渠道失败」行写 coverage 集合「全部」；② **coverage 的家在 §4.1 的响应结构里就是 `data.coverage`** —— §4.0 原先的失败示意（无 `data`）与 §7.1 不自洽。
2. **三条配套规则（写在 §4.0 正文）**：① **数据字段整体缺席** —— `quotes` / `cheapest` / `cheapestAny` / `priceRange` / `options` / `dates` / `aliases` / `count` / `minPrice` / `maxPrice` / `notes` / `dataEmpty` 等**一律不出现**（不是空数组、不是 `null`、不是空对象占位）；② **`coverage` 的四个渠道集合必须存在、且都是数组** —— 无条目时是 `[]`，**不许 `null`、不许字段缺失**（各失败情形的集合内容按 §7.1 对应行填）；③ **参数非法（`InvalidArgument`）不带 `data`** —— 它在发起任何渠道查询之前就失败，没有 coverage 可报（§7.1 该行 coverage 列为「—」）。
3. **§7.1、§4.1 及其它章节一律不动**（§7.1 本来就是这个口径）。**连带**：SKILL.md §0 指针、用例集头部指针、台账基准链由李阳-项目经理刷；测试侧 AC-5.1 逐行断言里「整体超时」「全部渠道失败」两行加 `data.coverage` 断言。

**v1.9 澄清（不动版本号，2026-12-06；只更正一处路径笔误，口径未变）**：**§4.0** 那句「部分渠道失败**不导致整体失败**：`ok=true`，并在 `data.channelsFailed[]` 里逐条列出失败渠道与原因」里的**路径笔误**更正为 **`data.coverage.channelsFailed[]`** —— coverage 的家在 §4.1 的响应结构里就是 `data.coverage`（§4.1 / §7.1 / v1.9 §4.0 正文三处一致，原文少了一层 `coverage.`）。**这是路径笔误、不是口径变更**：版本号仍是 v1.9，§4.1 / §7.1 / 其它章节一律未动，SKILL.md / 用例集 / 台账三处指针均不牵动。

**v1.9 澄清（不动版本号，2026-12-06；只把第三批已实现的口径写明确，**对外字段集、类型、嵌套结构一律未变**）**：① **§7.1「整体超时」行 + 表下注**：整体超时的判据是「工具级 15 秒墙钟耗尽且**未取得任何渠道结论**（既无成功结论、也无失败结论）」；**被整体预算掐断的渠道属「未完成」**（尝试过但没给出结论），仍按渠道级失败进 `coverage.channelsFailed`（边界清单第 26 行注），**不计入结论数** ⇒ 该行的 coverage 列不是字面的「四集合全空」。表下补一条**「超时三条并列」**：无任何结论 ⇒ `Timeout`；有失败结论、无成功结论 ⇒ `AllChannelsUnavailable`；有成功结论 ⇒ `ok=true` 返回部分结果。② **§4.0 `Timeout` 行**的「未取得任何渠道结果」写明确为「未取得任何**渠道结论**」（两者行为等价，只把裁定写明确）。③ **§4.1** 补「成功但无报价时的取值」：`priceRange` 键在位、值是零值区间（`min`/`max`/`spread` 均为 0），**不表示「最低 0 元」**，消歧靠 `quotes=[]` + `dataEmpty=true`；`search_flight_details` 同口径（`minPrice`/`maxPrice` 为 `null`）。④ **§4.0 失败包络带 `data` 的适用范围**：走聚合层、真的发过渠道比价的五个工具（§4.1 / §4.2 / §4.4 / §4.5 / §4.6）带 `data` 且只装 `coverage`；`search_airports`（§4.3）/ `reauth_channel`（§4.8）/ `check_channel_health`（§4.7）**不带 `data`**（与 `InvalidArgument` 同形——这三个工具不产出渠道级事实）。⑤ **§4.3** 的错误语义补 `AllChannelsUnavailable` 列举（该形态已在 §4.0 的 errorType 枚举与 §7.1「全部渠道失败」行里定义，只是 §4.3 漏列）。**这五条只把第三批已落地的实现与李阳-项目经理 2026-12-06 的裁定写明确** —— 版本号不动（仍 v1.9），SKILL.md / 用例集 / 台账三处指针均不牵动。**连带**：v1.9 变更第 1 条依据里引用的「整体超时」行「空（四集合全空）」按本次澄清以新表述为准。⑥ **逐字话术的一处异文 + 三处句末句号，以 skill 规格 v1.6 与 SKILL.md 的现形为准回写 PRD**（2026-12-06 李阳-项目经理裁定，PM 独立复核 L4 golden v1.6 报告时发现）：§7.1 降级矩阵 **HTTP 403 行**写「XX 渠道触发了风控，本次未取到」，与同表**人机验证（国际 poller）行**「XX 渠道触发风控，本次未取到」**自相矛盾**——统一为**无「了」**那版（与规格 v1.6 §6.2 L326、SKILL.md L324 一致）。另三处是**句末句号在引号外**、而规格/SKILL.md 标注为「PRD 逐字」却在引号内（各差 1 字符）：§7.4「XX 渠道用的是 X 分钟前的缓存价。」、§6.3「…价格大概率上涨。」、§7.1「游玩顺序改变，需调整酒店与门票预订。」——三处**句号收进引号内**。**本次只统一 PRD 自身表述**：对外字段集、类型、嵌套结构、判定语义、话术取值**一律未变**（话术现形与实现本来就一致，改的是 PRD），**版本号不动（仍 v1.9）**，SKILL.md / 用例集 / 台账三处指针均不牵动。

**v1.9 澄清（不动版本号，2026-12-06；三处引用对齐，口径未变）**：① **§4.0 失败包络依据里引用的「整体超时」行「空（四集合全空）」是本次澄清前的旧表述** —— 按上一条澄清，该行的 coverage 是「被整体预算掐断的渠道进 `channelsFailed`、其余集合无条目时为 `[]`」（**不是**字面的四集合全空），故把 §4.0 的依据引用与失败示意的注解改成与 §7.1 一致（示意取「没有渠道被掐断」的形态；实现侧同口径：`internal/mcpserver/aggregate.go` 的 `verdict()` 在整体超时时返回的是 `coverageDTO(res)`、不是 `emptyCoverage()`）。② **§4.1 的「成功但无报价时的取值」补 `cheapest` / `cheapestAny` = `null`** —— 补齐李阳-项目经理 2026-12-06 批注里列的字段清单（`cheapest` 原本已在 §4.1 的 schema 注释里写「否则为 null」，这里只是把成功态取值写全；`cheapestAny` 与实现一致：`internal/price/sort.go` 取不到最低价时为 `null`）。**这两处都是引用/列举对齐，对外字段集与类型未变** —— 版本号不动（仍 v1.9），SKILL.md / 用例集 / 台账三处指针不牵动。

**v1.10 变更**（owner 2026-12-06 拍板「首批收敛为只做国内线」；**首批支持范围收窄** ⇒ 对外承诺变化 ⇒ 版本号 +1）：

1. **owner 拍板**：首批渠道范围从「去哪儿低价 + 去哪儿列表 + 飞猪国内 + 飞猪国际日历」收敛为「**去哪儿低价 + 去哪儿列表 + 飞猪国内**」——**首批只做国内线**。**国际线（含国际日历 `fliggy_intl_calendar`、国际明细 `fliggy_intl_detail`）延后**，本期不实现、**对外不再声称首批支持国际日期级比价**。
2. **§3.1**：标题改为「首批渠道（A 类 2 个 + B 类 1 个；首批只做国内线）」；首批渠道表只留三个首批渠道，`fliggy_intl_calendar` 移到表下方「**延后（不在首批）**」一行（与 `fliggy_intl_detail` 的「❌ 二期」同列表达）；owner 拍板注改为「首批只做国内线，国际线与国际明细均延后」；A 类准入段保留「技术上 A 类·免凭证」这一**属性**描述，但注明 **A 类 ≠ 首批**、`fliggy_intl_calendar` 不在首批。
3. **§3.2 / §3.3**：`fliggy_intl_calendar` 的 `kind` / `priceBasis` / `comparable` / `note` **取值与文案一字不改**，只在渠道名后标「延后（不在首批）」。
4. **§4.1 / §4.6**：JSON 示例与表格里 `channelsQueried` / `channelsFailed` / `channels` 出现的 `fliggy_intl_calendar` 换成**实际会出现的国内线渠道组合**（首批三个渠道；`qunar_list` 无凭证时进 `channelsSkipped`），示例**自洽**（JSON 与表格一致）。
5. **§1.2 G-8 / §5.5 / §5.6 / §7.5 / §7.6 / §8 决策 ⑥**：国际线的建议口径（R-10、`durationKnown` 档位、提示模板）**一律保留**，统一加限定「**本条为国际线延后时的预置口径，首批只做国内线、不触发**」——二期接通时直接沿用。
6. **§10 非目标**：新增一条「**国际线（含 `fliggy_intl_calendar` 国际日历、`fliggy_intl_detail` 国际明细）不在首批范围**」。
7. **对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**：本次只收窄**首批范围**（哪些渠道参与比价），响应结构、`comparable` 公式、`priceBasis` 常量表取值、逐字话术都不动。
8. **三处指针牵动**：skill 规格 **v1.6 → v1.7**、SKILL.md §0 指针、用例集头部指针（**v4.23 → v4.24**，指针切 PRD v1.10 / 规格 v1.7；**用例条数、🔒数、追溯矩阵不动**）、台账基准链。
9. **§4.7 渠道健康工具同步（补齐 v1.10 裁定）**：`check_channel_health` 的 `supportedChannels` **只列首批三个国内线渠道**（`qunar_lowprice` / `qunar_list` / `fliggy_domestic`）；延后渠道一律进 `deferredChannels` —— `fliggy_intl_detail`（需人机验证（x5），与 cookie 无关，走 sidecar，二期）与 **`fliggy_intl_calendar`（国际线，owner 2026-12-06 拍板首批只做国内线，本期不实现）**。**`supportedChannels` / `deferredChannels` 两个字段本身、类型与结构未变**，只是取值随首批范围收窄而同步 —— 避免把「没有直连适配器、首批明确不实现」的渠道列进受支持清单，**对外不再声称首批支持国际日期级比价**。显式点名 `fliggy_intl_calendar` 仍然合法：`channels` 里如实报它的健康状态，但它**不进 `supportedChannels`**、仍在 `deferredChannels` 里（同一工具不出现两套标准）。

**v1.10 澄清**（不动版本号，2026-12-06；PM 裁定 ① —— 工具级失败体口径）：**只把已裁定的口径写明确**，**对外字段集 / 类型 / 固定文案 / 判定值一律未变**，**版本号不动（仍 v1.10）**：

1. **§4.0 失败包络条**：上一条把 `reauth_channel`（§4.8）与 `search_airports`（§4.3）/ `check_channel_health`（§4.7）并列为「失败体**不带 `data`**、不产出 coverage」，其中 **`reauth_channel` 一项以本条澄清为准** —— 它的四类失败是**工具级**失败（`ok=false`），失败体**带 `data` 且只装 `coverage`**（`data.coverage.channelsFailed[]` 记失败渠道与原因，原因写在该条目的 `reason` 字段）；`InvalidArgument` 仍不带 `data`。**`search_airports` / `check_channel_health` 两项不变**。
2. **§4.8 调用约定第 1 条**：那句「这四类失败**全部是渠道级失败**……（`ok=true`）」说的是**比价场景**（同一批失败进比价结果的 `coverage.channelsFailed[]`、其余渠道照常返回）—— 与第 1 条**不冲突**：`reauth_channel` **工具自身**按工具级失败，比价结果里的同一批失败仍按渠道级失败。**两条不要混。**
3. **SKILL.md §6.4 的两行话术**与 §3.7.3 对齐（`browser_unavailable` / `login_state_missing`），来源标注改为指向 §3.7.3；§6.4 其余各行与 §7.1 不动。**§3.7.3 的四类文案本身一字未改。**

**v1.11 澄清 ①**（李阳-项目经理 2026-12-06 裁定；**只把已落地的失败体口径写回正文** ⇒ 版本号 +1）—— `reauth_channel` 失败体口径落地（工具级失败：`ok=false`、带 `data` 只装 `coverage`；`InvalidArgument` 不带 `data`）；§4.0 L565 与 §3.7.3 L529 两处正文对齐（item 22 第 1 期复核 P1-2）。**对外字段集、类型、嵌套结构、判定语义与逐字话术取值一律未变**（实现侧早已按此口径落地于 commit `ac6038b`，本次是文档回写）。**指针待同步（本次按派工硬边界未动）**：SKILL.md §0 的 PRD 版本指针、skill 规格「与 PRD 的分工」的 PRD 版本指针、用例集头部指针、台账基准链 —— 仍指向 PRD v1.10。

**v1.12 变更**（李阳-项目经理 2026-12-07 裁定；**登录成功判据加严 = 口径变更** ⇒ 版本号 +1）—— §3.7.2 第 6 步的「缺 / 取到 `JSESSIONID`」二分改写成**按域**的明确口径：

1. **会话 cookie 必须域覆盖去哪儿域区**：`.qunar.com` 或其子域（如 `user.qunar.com` / `flight.qunar.com` / `m.flight.qunar.com`）；**外域 passport cookie 不算会话**（`mpassport.huazhu.com` / `m.huazhu.com` / `.huazhu.com` 上的同名 `JSESSIONID` 一律不算）。
2. **成功判据 = 域合格的 `JSESSIONID`** **且**（**曾观测到登录页** **或** **域合格的登录态标志 cookie**）—— 登录态标志 cookie（`_gc_usr_id_*` / `_gc_s_*`）**同样必须同域**。
3. **判据在等待窗口内一直不满足** ⇒ **如实失败**，沿用既有失败类与逐字文案（`login_state_missing`，§3.7.3）。
4. **依据**：真机验证第二轮实测（`docs/item23-live-verify-round2-report.md` §1.3 / §6.1）—— 上一轮那次「登录成功」是**假成功**（只看 cookie 名、不看域 ⇒ 外域 passport 的 `JSESSIONID` 一出现就判成功、提前返回 ⇒ 凭证里没有一条去哪儿域的会话 cookie ⇒ 上游 `code=8`）。
5. **四类失败的 `errorType` 与逐字文案一字未动**（§3.7.3）；**对外字段集 / 类型 / 嵌套结构 / 判定语义 / `priceBasis` / `comparable` 一律未变**（本次只澄清**登录成功判据**的域口径）。
6. **三处指针同步**（**只改版本指针**）：skill 规格「与 PRD 的分工」的 PRD 版本指针、SKILL.md §0 指针表、`docs/step1-symbol-inventory.md` §6.2 指针表（PRD 指针行 + 变更记录追加一行）。**skill 规格版本不动（仍 v1.9）** ⇒ **L4 golden 基准仍 = 规格 v1.9 的五节，不重跑**（PRD 不是基准文件，只是条件性第二来源；本次改动不涉及规格那五节引用的 PRD 逐字文案）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧把指针从 v4.28 同步到 v4.29。

**v1.13 变更**（李阳-项目经理 2026-12-07 裁定；**覆盖缺口说明的落位口径变更 + 追认双写 = 字段级规定变更** ⇒ 版本号 +1）—— 只动**「去哪儿低价库不覆盖…」这一条固定文案**的**落位与逐字**，`quotes[].note` 那句、`priceBasis`、`comparable`、对外字段集与类型**一律不动**：

1. **§3.4 偏差表那一行自相矛盾，本版定权威**：原行**偏差列**写「新机场」、**处理列**写「大兴/浦东/天府」——**以处理列「大兴/浦东/天府」为权威**，两列统一到同一套机场写法（偏差列同步改成「不覆盖大兴/浦东/天府」）。**处理列**同时改写成**可执行的明确规则**（不再是「写明某句」的模糊规定）。
2. **`coverage.note` 的取值规则写死**（§3.4 / §4.1）：**有覆盖缺口时**（去哪儿低价库参与了本次比价且本次有成功渠道）**逐字承载**「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」；**无覆盖缺口时为空字符串**。
3. **追认 `data.notes[]` 双写**（§3.4 / §4.1 / §7.5）：同一句在 **`data.notes[]` 同步承载**（PRD §3.4 / §4.1 的 JSON 示例同步补上该项）——`coverage.note` 是**单值摘要**、`data.notes[]` 是**逐条列表**，两处承载同一句固定文案。
4. **「本次比价基于 N 个渠道」不进 MCP 字段**：它在 PRD 的出处是 **skill 输出层**（§3.6.4 / §7.5），**skill 从 `coverage.channelsSucceeded` 自算 N**，信息不丢；**`coverage.note` 不承载它**（§3.6.4 / §7.5 两处同步写明「这是 skill 输出层话术、不是 MCP 字段取值」）。
5. **§7.1 降级矩阵「渠道正常但无报价」行的 coverage 列写明读法**：「空」= **无失败/跳过条目**（`channelsFailed` 与 `channelsSkipped` 均无条目），**该渠道仍记 `channelsQueried` + `channelsSucceeded`**（成功但无价仍是成功）。**行数不变（仍 22 行）** ⇒ AC-5.1 的「共 22 行」不动。
6. **新增 AC-5.11**：钉住 `coverage.note` 与 `data.notes[]` 这两个字段的**取值与落位**（此前**没有任何 AC 钉它们** ⇒ 本次漂移得以复发的机制缺口）。
7. **§5.5 的 skill 输出层那句逐字未动**（「- 去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高。」）——它是 **skill 输出层**文案，与本次改的是 **MCP 字段层**，两层不是同一处。
8. **对外字段集 / 类型 / 嵌套结构一律未变**：`coverage.note` 仍是 **string**、`data.notes` 仍是 **数组**（不新增字段、不删字段、不改字段类型）；`quotes[].note` 那句（「去哪儿为航线级聚合参考价，新机场可能偏高」）**一个字未动**；`priceBasis` / `comparable` **零改动**。

9. **四处指针同步**：skill 规格「与 PRD 的分工」的 PRD 版本指针（v1.12 → **v1.13**）、skill 规格版本（v1.9 → **v1.10**，含 §6.2 模板去空格）、`skills/flight-price-planner/SKILL.md` §0 指针表、`docs/step1-symbol-inventory.md` §6.2 指针表。**⇒ L4 golden 基准换规格 v1.10 的五节，需复跑**（PM 另派独立 worker）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。
**v1.13 澄清 ①**（李阳-项目经理 2026-12-07；**只把已落地的口径写明确** ⇒ **不动版本号**，PRD 仍 **v1.13**）—— §7.1 降级矩阵「**全部渠道无数据**」行的 coverage 列原写「空」：**字面读会被误解成「四集合全空」**，而实现形态不是那样 —— `channelsQueried` / `channelsSucceeded` **记本次查询并成功的渠道**（`internal/coverage/coverage.go:183` / `:191` 追加）、`channelsFailed` / `channelsSkipped` 无条目 ⇒ 该行改写为「**空 = 无失败/跳过条目**（`channelsFailed` / `channelsSkipped` 均无条目；本次查询并成功的渠道仍记 `channelsQueried` + `channelsSucceeded`）」，**与 v1.13「渠道正常但无报价」行同一读法**（v1.9 澄清 ① 已对「整体超时」行做过同款订正 ⇒ 三行口径现已一致）。**与「全部渠道失败」行仍可区分**：后者是 `ok=false` + `AllChannelsUnavailable` + `channelsFailed` **全列**。**对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**；**行数不变（仍 22 行）** ⇒ AC-5.1 的「共 22 行」不动；**skill 规格 §7.1 只承载「用户可见提示」列、不含 coverage 列** ⇒ **规格不动（仍 v1.10）** ⇒ **L4 golden 基准不变、不重跑**（PRD 不是基准文件，只是条件性第二来源）。

**v1.13 澄清 ②**（李阳-项目经理 2026-12-07；**只把实测结论回填进正文预留的空洞** ⇒ **不动版本号**，PRD 仍 **v1.13**）—— ① **§3.3 各渠道口径对照表的 `qunar_list` 行**：原写「列表响应里的航班价字段（**字段名以 Step 3 抓真响应为准**）」—— 那是**预留的空洞**，本轮实测已填实 ⇒ 改为「**解码后** `data.flights[].totalPrice`（回退 `minPrice`）」（⚠️ 上游 `data` 是**去哪儿编码串**，须先按 `internal/qunarlist/decode.go` 的规则解码）；同行的「是否含税」由「**待实测确证**」回填为「**判不出来**（上游只给单值、**无税费拆分字段**）⇒ `tax_unknown`」。② **§3.3 脚注 ②** 同步补上实测结论（含税**结构上判不出来** ⇒ `priceBasis` **维持 `tax_unknown`**、`comparable = false`）。③ **V-2 开放问题关闭**（登录态下**直读**顶层 `code=0`；页面侧独立来源同样读到 `code=0`；⚠️ `data` 是编码串，解码后 `flights[]` 实测 151 条 = 直飞 125 + 中转 26），并把紧跟其后的「这两项未通过之前…」改为「**V-1** 未通过之前…」（**V-1 仍未验证**：登录态列表是否覆盖新机场 PKX/PVG/TFU 要等真机出报价后与低价库比对）。④ **AC-13.2 的 mock 形状**订正为「`data` 为去哪儿编码串」，并加一句警示：**旧形状（`data` 直接是含 `flights[]` 的对象）会让夹具永远绿、真机永远红**（实现对旧形状保留兼容分支）。**对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**；**`priceBasis` 仍 `tax_unknown`、`comparable` 仍 `false`**（未确证 ⇒ 按 §3.2 不得默认猜 `tax_excluded`）⇒ **skill 规格不动（仍 v1.10）** ⇒ **L4 golden 基准不变、不重跑**（PRD 不是基准文件，只是条件性第二来源）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步 AC-13.2 的夹具形状。


**v1.14 变更**（李阳-项目经理 2026-12-07 裁定；**登录成功判据换锚 = 判定口径变更** ⇒ 版本号 +1）—— 只动**登录成功判据**与**它那条失败分支的逐字文案**；`priceBasis`、`comparable`、对外字段集与类型**一律不动**：

1. **成功判据换锚：锚在「登录态标志 cookie」上** —— `.qunar.com` 上的 8 条：`_s` / `_t` / `_v` / `_q` / `_i` / `_vi` / `csrfToken` / `fid`，且每条的域都**覆盖列表页 host**（`m.flight.qunar.com`）；盖不到列表页的标志上游收不到，等于没有。
2. **v1.12 的判据为何不能用（真机证据）**：① **`JSESSIONID` 会假成功** —— **匿名**访问 `passport.qunar.com` 就带一条**域内**的 `JSESSIONID`，而 v1.12 的判据是「域合格的 `JSESSIONID` 且（曾观测到登录页 或 域合格的 `_gc_*`）」⇒ **用户只是打开过登录页、并没有登成**也会被判成功 ⇒ 返回的凭证上游不认 ⇒ `code=8`；② **`_gc_usr_id_*` / `_gc_s_*` 会假失败** —— 那两条是**外域华住**（`m.huazhu.com` / `mpassport.huazhu.com`）的标志，**真去哪儿会话里一条都没有** ⇒ 没观测到登录页时真成功被判失败。③ 实测对照：真登录会话 8 条**齐备**（`docs/handoff-item23-live-verify-round4-report.md` §5.1/§5.2）、**匿名态一条都没有**（`docs/item23-live-verify-round2-report.md` §5.3）、**登录失败态一条都没有**（同文 §6.1）。
3. **`login_state_missing` 的逐字文案跟着改**（PRD §3.7.3 / PRD §7.1 / 规格 §6.4 / `SKILL.md` §6.4 / 实现侧 `internal/mcpserver/reauth.go` **五处逐字同步**）：括号里由「缺 JSESSIONID」改成「**缺登录态标志**」—— 新判据下最常见的失败情形恰恰是「**有** `JSESSIONID`（passport 匿名访问带的）但**没有**标志」，写「缺 JSESSIONID」会与真实原因对不上。
4. **六处联动**：§3.7.2 第 6 步伪码、§3.7.3 失败表、§7.1 降级矩阵行、AC-14.3 同步；另 §2 渠道表的「判定依据（实测）」列与 §3.6.5 / §3.7 流程里的「抓取 `.qunar.com` 域 cookie」措辞同步（「含 `JSESSIONID`」→「含**登录态标志** cookie」）；**§4.0 错误语义表的 `login_state_missing` 行与 §4.8 `reauth_channel` 的 AC 表该行**的触发条件同步（「登录完成但没取到含 `JSESSIONID` 的 cookie」→「登录完成但没取到**登录态标志** cookie」——这两处的**触发条件**原本也锚在 `JSESSIONID` 上，留着就与新判据自相矛盾）。
5. **实现侧同步**：`internal/credential/loginstate.go`（新增：标志家族 + `HasQunarLoginState`）+ `internal/cdp/cdp.go`（`loginSucceeded` 换锚）+ `internal/mcpserver/reauth.go`（逐字文案）。
6. **对外字段集 / 类型 / 嵌套结构 / 判定语义 / `priceBasis` / `comparable` 一律未变**；四类失败的 `errorType` **一字未动**（只有 `login_state_missing` 的**文案**随真实原因改）。
7. **三处指针同步**（**只改版本指针**）：skill 规格「与 PRD 的分工」的 PRD 版本指针、SKILL.md §0 指针表、`docs/step1-symbol-inventory.md` §6.2 指针表（PRD 指针行 + 变更记录追加一行）。
8. **skill 规格版本 v1.10 → v1.11**（§6.4 的 `login_state_missing` 逐字跟着 PRD 改）⇒ **L4 golden 基准换 v1.11**（基准仍＝规格 §3.1 / §3.3 / §6 / §7.1 / §8 五节）⇒ **§6.4 落在基准五节内 ⇒ 影响 L4 golden 判定条目，需按规格 §6.3 规则 4 复跑（PM 另派独立 worker）**。**用例集在仓库外**（测试侧维护）⇒ 由测试侧把指针同步到下一版。

**v1.14 澄清 ③**（李阳-项目经理 2026-12-07；**只把实测结论回填进正文预留的空洞** ⇒ **不动版本号**，PRD 仍 **v1.14**）—— ① **§3.6.6 开放问题表 V-1 行的「怎么验」列**：原写「用有效 cookie 查一次北京→杭州，比对 `PKX_HGH` 与真实列表页最低价」—— 那是**待验计划**，第 5 轮段 2 真机已跑出一部分 ⇒ 改写为「**部分实测**」三段：**已确证**（登录态列表**覆盖 `PKX` 与 `PVG`** —— `PKX⇄PVG` / 2026-12-28 实测对外返回 **200 条带价报价**，其中真实机场名「北京大兴」**79 条**、「浦东」**77 条**；**同航线同日期**下 `qunar_lowprice`（航线级低价库）**渠道成功但 0 条价**、`coverage.note` 逐字落地、`partial=true` ⇒ 「明细级覆盖新机场、低价库不覆盖」得到**同组直接对照**）/ **未探**（**`TFU`** —— 本轮只跑了一条航线，配额只允许 1 次 `qunar_list` 尝试 ⇒ 记「未取得」）/ **未消歧**（「低价库无价」**是否可归因于新机场**尚未消歧 —— 本轮只证明低价库在 `PKX⇄PVG` / 2026-12-28 **这一组**上无价，**不能**与「低价库在该航线该日整体无数据」区分开 ⇒ **缺老机场对照组**航线）。② **结论**：**V-1 仍未关闭**（`TFU` 未探 + 归因未消歧）⇒ §3.6.6 的「**V-1 未通过之前，B 类渠道只能作为『试点开关』存在，不得默认开启**」与 §3.2 的「**未通过前不得宣称『登录态更便宜』**」**维持不变**（**§3.6.6 表下那句括注同步订正**：原写「V-1 仍未验证 …… 要等 `qunar_list` 真机出报价后与低价库比对」—— 真机报价**已出**（2026-12-07 第 5 轮段 2）⇒ 该括注已改为「**V-1 仍未关闭、但已部分实测**」并写明剩余动作（探 `TFU` + 补一条老机场对照航线）；**该括注属设计说明层、不在用户可见输出层**，不涉逐字话术 ⇒ **同属本条澄清、版本号仍不动**）；剩余动作 = **探 `TFU`** + **补一条老机场对照航线**。③ **来源**：`docs/handoff-item23-live-verify-round5-seg2-report.md`（第 5 轮段 2 真机报告，2026-12-07）。**对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**；`priceBasis` 仍 `tax_unknown`、`comparable` 仍 `false` ⇒ **skill 规格不动（仍 v1.11）** ⇒ **L4 golden 基准不变、不重跑**（PRD 不是基准文件，只是条件性第二来源）；**用例集在仓库外**（测试侧维护）⇒ **版本指针不变**（PRD 仍 v1.14，用例集头部指针不动）。

**v1.15 变更**（李阳-项目经理 2026-12-07 裁定；**`qunar_list` 的含税口径由「未实测确证」实测确证为「不含税」** ⇒ `priceBasis` 取值变更 + 固定文案变更 ⇒ 版本号 +1）—— 只动 `qunar_list` 这一个渠道的税口径与其连带文案，**其余渠道、对外字段集、类型、嵌套结构、判定语义一律未变**：

1. **§3.2 表 `qunar_list` 行**：`priceBasis` 由 `tax_unknown` 改为 **`tax_excluded`**（2026-12-07 V2′ 实测确证：上游**下单页明细**明示「以下价格不含机建燃油」；同源报价里票面价段 `barePrice` == 报价段 `price`（10/10）、附加费段 `fjj` / `fjjPrice` == 0（10/10）⇒ 报价里没有税费段；列表 `totalPrice` 与详情**同航班同 vendor** 的 `barePrice` / `price` **完全相等（差值 0）**；列表载荷全树按「机建 / 燃油 / 税」扫（**键 + 值**）**零命中**），`comparable` **仍为 `false`**（**确证 ≠ 可比**：公式只认 `tax_included`，`tax_excluded` 一律不可比），固定 `note` 逐字切到「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」。
2. **§3.2 `priceBasis` 枚举说明**同步（「**本项目当前没有渠道落在这个值**」→「自 v1.15 起 `qunar_list` 落在这个值」）+ **§3.2 表下注**里 `qunar_list` 恒 `false` 的理由改写（不再写「端到端从未打通、到手价口径未确证」；改写为「自身是 `flight_detail`、但口径确证为不含税 ⇒ 公式只认 `tax_included` ⇒ 仍不可比」）。
3. **§3.3 表 `qunar_list` 行**的「是否含税」列由「**判不出来**」回填为「**不含税**」；**脚注 ②** 全文改写为 V2′ 的证据链（含「列表层自身判不出来、靠同源下单页明细的两段对照定案」这一分工说明），并写明**账号级优惠仍未销账**。**（本条为 2026-12-07 当时状态；账号级优惠（F3）已于 2026-12-11 销账，见「v1.15 澄清 ⑥」—— 口径「未观察到账号级优惠」，`priceBasis` 与 `comparable` 均未变）**
4. **§3.4 已知偏差表**：既有那一行（登录态列表 vs 低价库）的 `note` 逐字同步；**新增一行**记录本轮暴露的**口径张力** —— 登录态列表实测不含税，而**低价库的「含税」核实依据**（「广州→西安 329 与真实列表页一致」）**未写明比的是哪个列表页**（桌面页 / m 站）⇒ 若那次比的是 m 站，低价库的「含税」判定需重验。**本轮不动低价库的 `priceBasis`**（超出本轮证据范围），登记为 `docs/qunar-list-price-basis.md` 的 **F6** 开放项、**留给 owner 复核**。
5. **§3.6.2 口径可比性**段的 `note` 逐字同步。
6. **§7.1 风险条**改写：「**登录态渠道的价格口径未验证**」→「**登录态渠道的账号级优惠未验证**」—— 税口径已确证，**账号级优惠与税口径正交、不因本次确证而销账**（仍需 V3′ 对照登录态 vs 匿名价）。**（本条为 2026-12-07 当时状态；该风险条已于 2026-12-11 改为「账号级优惠已核对（销账 F3）」，见「v1.15 澄清 ⑥」—— 税口径与 `comparable` 均未变）**
7. **§9 验收标准**：**AC-2.9** 的 `qunar_list` 期望值改 `tax_excluded`；**AC-2.11** 的 `qunar_list` 逐字文案同步；**AC-2.13** 补「同一套回填流程已在 `qunar_list` 上跑通」与「**确证为不含税档位下 `comparable` 仍为 `false`**」这一表现。
8. **落点清单（一次性做完，缺一不可）**：① 结论文档 `docs/qunar-list-price-basis.md`（**唯一回填判据** —— `internal/price.ExpectedQunarListPriceBasis()` 直接读它，契约测试比对「文档推导值 ↔ 常量表」）；② `internal/price` 常量表 + 一条契约测试锁死该常量；③ `reference/channel-facts.yaml`（`price_normalization.rules` 的 `qunar_list` 行 + 渠道段 `tax_included` / `tax_included_verified`）**与镜像** `reference/channel-facts.md`；④ skill 规格 §3.3 与 `skills/flight-price-planner/SKILL.md` §3.3 的 `note` 列（**这两处落在 L4 golden 基准五节内 ⇒ 改完按规格 §6.3 规则 4 复跑**）；⑤ 本仓全部逐字断言该文案的契约测试同步。
**`comparable` 仍为 `false`** ⇒ **该渠道仍不参与跨渠道 cheapest 结论、不得对外宣称与其他渠道语义等价**；**未销账项**：账号级优惠（F3）、低价库口径张力（F6）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步 AC-2.9 / AC-2.11 的期望值。

**v1.16 变更**（李阳-项目经理 2026-12-12 拍板「按建议落地」；**`fliggy_domestic` 的含税口径由「未实测确证」实测确证为「不含税」** ⇒ `priceBasis` 取值变更 + 固定文案变更 ⇒ 版本号 +1）—— 只动 `fliggy_domestic` 这一个渠道的税口径与其连带文案，**其余渠道、对外字段集、类型、嵌套结构、判定语义一律未变**：

1. **§3.2 表 `fliggy_domestic` 行**：`priceBasis` 由 `tax_unknown` 改为 **`tax_excluded`**（2026-12-12 跨渠道对齐实测确证：把飞猪 `price` 与**已确证是票面价**的去哪儿列表价按**航班号**对齐，85 条样本里 **36.5% 恰好差 0 元**、**68.2% 落在 ±10 元内**、**零样本落在 850/1550 的税费量级上**、差值方向双向且离散 ⇒ **两者是同一个量** ⇒ 落在 V2 判别式的「不含税」分支），`comparable` **仍为 `false`**（**确证 ≠ 可比**：公式只认 `tax_included`），固定 `note` 逐字切到「飞猪为票面价口径，不含机建与燃油；跨渠道报价不参与最便宜结论」。
2. **§3.3 表 `fliggy_domestic` 行**的「是否含税」列由「**待实测确证**」回填为「**不含税**」；**同表 `buildPrice` 行的描述改写** —— 由「航司舱位基准价（不含附加费）」改为「**按航司/舱位固定的舱位起价**」（2026-12-12 实测：同一航司的多条航班 `buildPrice` **逐条相等** ⇒ **它不是这条航班的价** ⇒ **连同航班对照的资格都没有**）。**脚注 ①** 全文改写为 V2 的证据链与 V1 前提被证伪的过程。
3. **§9 验收标准**：**AC-2.3** 补「`buildPrice` 不是逐航班量」这条限制（**「不得断言含税」这条约束继续有效**）；**AC-2.9** 的 `fliggy_domestic` 期望值改 `tax_excluded`；**AC-2.11** 的 `fliggy_domestic` 逐字文案同步；**AC-2.12** 改写为「已回填为 `tax_excluded`，『不得断言含税』继续有效」；**AC-2.13** 补「`fliggy_domestic` 走的也是『确证为不含税』档位」。
4. **落点清单（一次性做完，缺一不可）**：① 结论文档 `docs/fliggy-price-basis.md`（**唯一回填判据** —— `internal/price.ExpectedFliggyDomesticPriceBasis()` 直接读它，契约测试比对「文档推导值 ↔ 常量表」）；② `internal/price` 常量表（`priceBasis = tax_excluded`、`TaxConfirmed = true`、note 换文案）+ **契约测试锁死该常量**；③ `reference/channel-facts.yaml`（`price_normalization.rules` 的 `fliggy_domestic` 行）+ **镜像** `reference/channel-facts.md`；④ skill 规格 §3.3 与 `skills/flight-price-planner/SKILL.md` §3.3 的 `note` 列（**这两处落在 L4 golden 基准五节内 ⇒ 改完按规格 §6.3 规则 4 复跑**）；⑤ 本仓全部逐字断言该文案的契约测试同步；⑥ `docs/step1-symbol-inventory.md` 的 §3 口径表。
5. **实现层同批修正**：`internal/price.FliggyPriceBasisConfirmed()` 的语义由「== `tax_included`」改为「**!= `tax_unknown`**」，与同族函数（`QunarListPriceBasisConfirmed` / `QunarLowpricePriceBasisConfirmed`）对齐 —— 否则「口径已确证为不含税」会被误报成「未确证」，与常量表的 `TaxConfirmed` 字段自相矛盾。**对外取值不变**。
6. **⚠️ 本版带来的结构性结论（须如实登记，不是口径变更）**：**首批三条国内渠道的含税口径现已全部实测确证为「不含税」**（`qunar_lowprice` / `qunar_list` / `fliggy_domestic` 全是 `tax_excluded`）⇒ 按 §3.4 前提 2 与 AC-2.10 的现公式，**首批的 `cheapest` 结构性为 `null`**（这是**实测结果**，不是未完成的缺口）⇒ **首批「比不出最便宜」这一结论不变**。**本版不改 §3.4 前提 2、不改 comparable 公式**（那属于口径变更，须另裁）；**⚠️ owner 2026-12-12 已就此裁定**：**维持现状（不改 comparable 公式）** —— 裁定材料与影响分析见 `docs/comparable-formula-ruling-brief.md`，裁定记录见 `docs/progress-log.md` 台账「五十」。⇒ **本条按「维持现状」收口**：首批对外**不给出**「最便宜」结论，只给「按价高低列出 + 各自标注口径」+ `cheapestAny` 单列一段（规格 §3.4 第 2/4 行与 §6.1 第 3 行**已逐字覆盖**这一档 ⇒ 无需新增话术）。

**v1.17 变更**（李阳-项目经理 2026-12-12 裁定；**`qunar_lowprice` 的固定 `note` 文案逐字补上税口径** ⇒ 用户可见文案变更 ⇒ 版本号 +1）—— 只动 `qunar_lowprice` 这一个渠道的固定 `note`，**其余渠道、对外字段集、类型、嵌套结构、判定语义、`priceBasis`、`comparable`、cheapest 规则一律未变**：

1. **背景**：owner 2026-12-12 裁定 comparable 口径「**方案 A：什么都不改**」（材料 `docs/comparable-formula-ruling-brief.md`，记录见台账「五十」）之后，PM 复查首批**三个**渠道的 `note` 表述，发现一处**用户可见的表述不一致**：`qunar_list` 与 `fliggy_domestic` 的 note 都写明了「**票面价 / 不含机建与燃油**」（两者的含税口径都已实测确证为 `tax_excluded`），而 **`qunar_lowprice` 的 note 是「去哪儿为航线级聚合参考价，新机场可能偏高」—— 完全不提税口径** ⇒ 用户在同一张比价列表里看到的三个渠道，**价格含义的表述不一致**。
2. **§3.2 表 `qunar_lowprice` 行**的 `note` 逐字由「去哪儿为航线级聚合参考价，新机场可能偏高」改为
   「**去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高**」——
   结构对齐 `qunar_list`（`[来源/类型] + [口径] + [注意事项]`），
   **保留**原有的「新机场可能偏高」（理由类别 B）**并补上**口径声明（理由类别 D）。
3. **连带同步**：§3.4 已知偏差表（登录态列表 vs 低价库那行）、§3.6.2 口径可比性段、
   **AC-2.11** 的 `qunar_lowprice` 期望文案；`reference/channel-facts.yaml`（+ `.md` 镜像）、
   规格 §3.3 与 `SKILL.md` §3.3 的 `note` 列、**§8.1 golden 块**（含 `cheapestAny` 那一段的逐字文案）、
   `docs/step1-symbol-inventory.md` 的 §3 口径表、`docs/qunar-lowprice-price-basis.md` 的「对外固定文案」、
   以及本仓全部逐字断言该文案的契约测试。
4. **测试侧同步加严**：`internal/price` 的理由类别判定里，`qunar_lowprice` 的类别由 **「A+B」改为「A+B+D」**
   —— 加一条「**必须命中 D**（明确写「不含机建」与「燃油」）**且不得命中 C**（口径未确证）」的断言
   ⇒ 口径既已确证为不含税，note 就不许再退回含糊措辞（与 `qunar_list` / `fliggy_domestic` 同纪律）。
5. **落点清单（一次性做完，缺一不可）**：① PRD §3.2 表 + §3.4 偏差表 + §3.6.2 + AC-2.11；② 规格 §3.3 + §8.1 golden 块（**规格升 v1.14**）；③ `SKILL.md` §3.3 + §8.1 golden 块 + §0 两个指针；④ `reference/channel-facts.yaml`（+ `.md` 镜像）；⑤ `internal/price` 常量表 + 契约测试（含理由类别加严）；⑥ `docs/step1-symbol-inventory.md`；⑦ `docs/qunar-lowprice-price-basis.md`；⑧ **L4 golden 复跑**（§3.3 与 §8.1 都落在基准五节内）。
6. **⚠️ 本版不含任何口径变更**：`priceBasis` / `comparable` / `cheapest` 规则 / §3.4 前提 2 **一律未动**
   ⇒ 首批「不给『最便宜』结论」的现状**不变**（owner 裁 A 的直接后果，见台账「五十」）。

**v1.20 变更**（李阳-项目经理 2026-12-12 拍板「程序默认 limit=500 条」；**默认返回条数变更 = 对外行为变更 ⇒ 版本号 +1**）—— 只动 `limit` 的**默认值**，其余入参、字段集、判定语义一律未变：

1. **动因**（owner 2026-12-13 实测报障）：默认 `limit=30` 会把真实报价**截断** ——
   上海→南宁单航线就有 **43 条**（29 直飞 + 14 中转），默认 30 ⇒ 用户只看到 30 条、
   **看不到完整报价、也看不到中转方案**（日志实测 `rawQuotes=119 keptQuotes=30 limit=30`）。
2. **`limit` 默认值 30 → 500**（`search_flights_multi_source` 与 `search_flight_details` 共用同一默认值）。
   调用方仍可显式传更小的 `limit`；`limit<=0` 仍是 `InvalidArgument`（AC-4.3 不变）。
3. **未改的**：入参字段名与必填性、`maxPrice` / `cabin` / `allAirports` / `channels` 的语义、
   对外出参字段集与类型、`priceBasis` / `comparable` / `cheapest` 规则 **一律未动**。
4. **落点**：`internal/mcpserver`（`defaultLimit` 常量 + 两处入参 jsonschema 描述）、
   PRD §4.1 入参表 + §4.2、符号清单（§1 `internal/mcpserver` 快照 + §5 自证表）。
5. **⚠️ 已知代价（如实登记）**：出参体积随返回条数增长 —— 实测上海→南宁两条渠道合计
   119 条报价时响应约几十 KB，对 MCP 宿主的上下文有压力 ⇒ **skill 侧仍应按需传更小的
   `limit`**（例如只关心最低价时传 30~50），默认 500 是「**不截断**」的兜底，不是鼓励全量取。

**v1.20 澄清 ①**（2026-12-13；**只把 §3.2 字段语义表里 `comparable` 一行的事实订正** ⇒ **口径自 v1.18 起未变**，**不动版本号**，PRD 仍 **v1.20**）—— **只改 §3.2 字段语义表里 `comparable` 那一行的约束列**，其余一字未动：

1. **动因**：**v1.18 把 `comparable` 公式的第二条件由「必须含税」改成「口径已实测确证」**（`comparable = (kind == flight_detail && priceBasis != tax_unknown)`），v1.18 的落点清单 ① 已同步了 §3.2 的**各渠道固定值表**（`fliggy_domestic` / `qunar_list` 的 `comparable` 改为 `true`）与**表下注**；但 §3.2 **字段语义表**里 `comparable` 那一行的**约束列仍写着 v1.4 的旧公式** `(kind == "flight_detail" && priceBasis == "tax_included")` ⇒ **同一节内两张表自相矛盾**（照旧公式读，`fliggy_domestic` / `qunar_list` 应为 `false`，与固定值表的 `true` 冲突）。
2. **订正**：该行约束列改为 **(kind == "flight_detail" && priceBasis != "tax_unknown")**，并补注「**自 v1.18 起**：第二条件由「必须含税」放宽为「**口径已实测确证**」；同一次查询内的跨渠道断言还须**同 `priceBasis` 分组**，见 §3.4 前提 2 / AC-2.16」。**「实现可追加额外判定条件、追加条件只能让 comparable 更容易为 false」那半句一字未动。**
3. **为什么是「澄清、不动版本号」**：本条**不是口径澄清**（口径自 v1.18 起就是新公式，本条只是把**早已生效**的公式在字段说明里写对），而是**同节两张表之间的事实矛盾订正** —— 与 v1.9 澄清「只更正一处路径笔误、口径未变」同类处置 ⇒ **版本号不动**。**判定口径本身（`comparable` 取值、AC-2.10 / AC-2.16、同口径分组、`cheapest` 选取、阈值 R-1..R-10、错误语义、工具契约、固定文案集合）一律未变。**
4. **连带**：**skill 规格与 `SKILL.md` 的 `comparable` 表述本就按 v1.18 新公式**（规格 §3.4 行为表 / `SKILL.md` §12.2 附录 B.3），**一字未改**；本版**不牵动 L4 golden 基准五节**（§3.1 / §3.3 / §6 / §7.1 / §8 一字未动）⇒ **L4 golden 基准物未变 ⇒ 不复跑**。

**v1.19 变更**（李阳-项目经理 2026-12-12 拍板「加 Streamable HTTP」；**传输层新增一种 ⇒ 对外交付形态变化 ⇒ 版本号 +1**）—— **工具集、入参、出参、错误语义、`priceBasis`、`comparable`、`cheapest` 规则一律未变**：

1. **§4 新增「传输方式」表**：`stdio`（默认）/ `http`（Streamable HTTP，MCP 2025-03-26 规范）。
2. **HTTP 模式的三条硬约束**：① **必须配 Bearer token**（`FLIGHT_MCP_HTTP_TOKEN` 未设 ⇒ 拒绝启动，fail closed）；② 默认只绑 `127.0.0.1:8080`（`FLIGHT_MCP_HTTP_ADDR` 可覆盖，绑非回环**仍必须**配 token）；③ 鉴权失败一律 401 + `WWW-Authenticate: Bearer`，不区分「token 错」与「没带」。
3. **为什么必须鉴权**：HTTP 会开监听端口 ⇒ 本机任何进程都能连，而 `reauth_channel` 会驱动浏览器抓取登录态凭证 ⇒ 不鉴权等于把该能力开放给本机所有进程。
4. **落点**：`cmd/flightmcp/main.go`（`--transport stdio|http` 分发）、`internal/config`（`EnvTransport` / `EnvHTTPAddr` / `EnvHTTPToken` + `Validate`）、`internal/mcpserver/http.go`（`NewHTTPHandler` + 定长比较的 Bearer 校验）、`internal/mcpserver/http_test.go`（7 条：401 三种情形 / 放行 / 方案名大小写 / 配置校验 / **HTTP 端到端握手+工具调用**）、`README.md`。
5. **明确不变**：**传输方式不影响任何对外契约** —— 两个传输下的工具名、入参 schema、出参字段集/类型/嵌套、错误语义、`note` 逐字文案**完全一致**；`priceBasis` / `comparable` / `cheapest` / §3.4 前提 2 / AC-2.16 **一字未动**。

**v1.18 变更**（李阳-项目经理 2026-12-12 拍板「方案 B：解锁『最便宜』」；**`comparable` 公式的第二条件变更** ⇒ 判定口径变更 ⇒ 版本号 +1）—— 只动 `comparable` 的判定与 `cheapest` 的选取规则，**对外字段集、类型、嵌套结构、`priceBasis`、`kind`、固定文案集合（除 `fliggy_domestic` 一句因语义失效而必须切）一律未变**：

1. **动因**：首批三条国内渠道的含税口径**现已全部实测确证为「不含税」**（全是 `tax_excluded`）⇒ 旧公式 `comparable = (kind == flight_detail && priceBasis == tax_included)` **永不命中** ⇒ **首批的 `cheapest` 结构性为 `null`**（**实测结果**，不是未完成的缺口）。而**可比性的真正前提是「与被比较的报价同口径」，不是「必须含税」** —— 当所有渠道都是票面价时，它们彼此**本来就是同口径**。owner 裁「方案 B」（材料 `docs/comparable-formula-ruling-brief.md`，记录见台账「五十二」）。
2. **公式变更（§3.2 / AC-2.10）**：`comparable = (kind == flight_detail && priceBasis != tax_unknown)` —— 第二条件由「必须含税」改成「**口径已实测确证**」。`route_min` 类渠道**仍恒 `false`** —— **理由由「税口径」改成「粒度」**（`route_min` 是航线级聚合价，与明细级不是同一个东西）。
3. **新增「同口径分组」约束（§3.4 前提 2 / **AC-2.16 新增**）**：`cheapest` **只在同一 `priceBasis` 的报价子集内选** —— 不同税口径的报价**不得放进同一个「最便宜」结论**。一次查询出现**多个口径组**时取**条数最多**的那一组（**并列时取 `priceBasis` 字典序小的**，保证确定、可测）；其余组的报价**照常出现在 `quotes[]` 里**（不得藏起来），只是不进 `cheapest`。`cheapestAny` **不分组**（它的用途就是显式暴露更低的那个价）。**候选方案侧同理**：`internal/suggest` 取一个多段方案的总价时，各段**必须同 `priceBasis`**，否则该方案的 `comparable` 置 `false`。
4. **§3.2 表**：`qunar_list` 与 `fliggy_domestic` 的 `comparable` 由 `false` 改为 **`true`**；**`fliggy_domestic` 的固定 `note` 逐字切换** —— 旧的「跨渠道报价不参与最便宜结论」**已不成立**（它现在参与 cheapest），改为「**飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减**」。
   > ⚠️ **文案里不得出现「同口径」「可直接比较」等宣称等价的措辞**（AC-2.12 的禁词表）⇒ **能不能比不写进固定文案**，由 skill 在运行时按实际数据的 `priceBasis` 判断（§3.4 前提 2 / AC-2.16）。
5. **§3.4 前提 2** 由「**且对外输出的总价确证含税**」改为「**且与被比较的报价同 `priceBasis`**」；**§3.4 前提 4** 补「且同 `priceBasis`」；**§3.4 已知偏差表**：飞猪那行改写（`comparable=true`、与低价库粒度不同），「首批 `cheapest` 结构性为 null」那行标记**已解除**；**§5** 的 `comparable=false` 判据由「税口径」改为「**粒度**」。
6. **AC-2.12 补充**：裁 B 后渠道之间**确实可能同口径可比**，但「能不能比」取决于**同一次查询里的口径组** ⇒ **固定文案不得宣称可比**。
7. **落点清单**：① PRD §3.2 表与示例 JSON / §3.2 表下注 / §3.4 前提 2 与前提 4 与已知偏差表 / §5 / §9 AC-2.9 / AC-2.10 / AC-2.11 / AC-2.12 / **新增 AC-2.16**；② 规格 §3.3 表 / §3.4 行为表 / §6.1 话术 / §8.1 golden 块（**规格升 v1.15**）；③ `SKILL.md` 同上 + §0 两个指针；④ `reference/channel-facts.yaml`（`meta.comparable_formula` + `comparable_formula_detail` + 两个渠道行的 `comparable` + 飞猪 `note`）**与镜像** `reference/channel-facts.md`；⑤ `internal/price` 的唯一公式 + `Cheapest` 的同口径分组 + `internal/suggest` 的跨段同口径约束；⑥ 三份口径判据文档的公式与推论段；⑦ 符号清单（§1 五个包的 `go doc` 快照 + §3 表 + §5 自证表）；⑧ **L4 golden 复跑**（§3.3 与 §8.1 落在基准五节内）；⑨ golden 夹具（`cheapest` 由 `null` 改为有值）+ `scripts/verify-fixtures.sh` 的 sha 校验。
8. **⚠️ 本版仍是「首批口径」内的变更**：不涉及国际线（`fliggy_intl_calendar` / `fliggy_intl_detail` 延后，**二者的 `comparable` 取值不变**）；`priceBasis` **一律未动**（仍是三渠道全 `tax_excluded`）；**对外字段集、类型、嵌套结构、判定语义（除 comparable 与 cheapest 选取外）一律未变**。

**v1.15 澄清 ①**（李阳-项目经理 2026-12-08；**只把已落地的失败分流口径写明确** ⇒ **不动版本号**，PRD 仍 **v1.15**）—— **§3.7.2 第 6 步伪码**那句「判据在等待窗口内一直不满足 → 返回 `login_state_missing`」**字面读会把「用户什么都没做」也算成 `login_state_missing`**，与 §3.7.3 的两条触发条件冲突：§3.7.3 写 `login_abandoned` = 「用户在登录窗口里**放弃或超时**」、`login_state_missing` = 「**登录页走完了**，但拿不到登录态标志」；§7.1 降级矩阵那两行与 AC-14.2 / AC-14.3 同形。⇒ 正文改写为「**登录页走完了但拿不到 8 条标志 ⇒ `login_state_missing`；用户未完成登录而放弃/超时 ⇒ `login_abandoned`**」⇒ **两类的归属与 §3.7.3 / §7.1 / AC-14 对齐**；**四类失败的 `errorType` 取值集合与逐字文案一字未动**（变的只是**哪个场景落到哪一类**），**对外字段集 / 类型 / 判定语义 / `priceBasis` / `comparable` 一律未变**。

> **本澄清对应的实现变更**（2026-12-08，commit `6fc9995`）：`internal/cdp` 的登录等待路径② 加了两道证据门 —— ①「换页了」（只差 query/fragment 的两个 URL 算同一文档；SPA `pushState`/`replaceState` **不算**离开登录页）、②「还在工具打开的那个站点上」（当前 host ≠ 落地 host ⇒ 被 302 甩到别的站点）—— 落地页 SPA 变址 / 被甩站**不再**被判成「登录页走完了」⇒ **用户什么都没做**时该场景对外由 `login_state_missing` 改落 **`login_abandoned`**（§3.7.3 的「放弃或超时」）⇒ **与本次澄清同向**。**已知边界（登记）**：落地页不重定向、且其 SPA 只改 path 段时，仍会命中「登录页走完了」这一支；**默认落地页会 302 到 `www.qunar.com`**，故真机默认路径不在此边界内。**skill 规格与 `SKILL.md` 一字未动**（§6.4 话术表不在本次澄清范围 ⇒ **L4 golden 基准物未变 ⇒ 不复跑**）；**用例集在仓库外**（测试侧维护）⇒ 由测试侧登记这一处分流变化。

**v1.15 澄清 ②**（李阳-项目经理 2026-12-08；**只把已落地的落地页与失败判定口径写明确** ⇒ **不动版本号**，PRD 仍 **v1.15**）—— **§3.7.2 第 4 步**写的落地页 `https://flight.qunar.com/` **匿名访问会 302 到没有登录表单的 `www.qunar.com` 首页** ⇒「服务打开去哪儿登录页 → 用户自己登录」这条链在默认落地页下**走不通**（真机事实：第 6 轮只能靠 `FLIGHT_MCP_CHROME_PATH` 临时指向 passport 页绕过 ⇒ 属**规避**，不是修复）。⇒ **第 4 步改写为「打开去哪儿登录页 = `https://passport.qunar.com/passport/login.jsp`（或列表页对应登录入口）」**；**「登录页走完了」从「登录页之后落到业务页」收紧为「有证据才成立」**（§3.7.3 `login_state_missing` 的触发条件本就是「登录页走完了」）—— 判失败前要过**三道证据门**：① **还在登录流程里**（当前页**或任一打开着的页签**落在登录流程域：passport 登录页 / 短信校验页 / 滑块页 / 风控页 —— **不能只靠 URL 含 `login`**）；② **owner 刚有动静**（cookie 集合变了 / 页面地址变了）；③ **安静够久**（连续无活动 ≥ `min(等待窗口/4, 30s)`）。⇒ **用户在登录窗口里慢慢登录（手机号 + 滑块 + 短信验证码，可远超 40 秒）期间不再被自毁关窗**；**四类失败的 `errorType` 取值集合与逐字文案一字未动**（变的只是**哪个场景落到哪一类**），**对外字段集 / 类型 / 判定语义 / `priceBasis` / `comparable` 一律未变**。

> **本澄清对应的实现变更**（2026-12-08，commit `f39b276`）：`internal/cdp` —— ① 生产默认落地页由 `DefaultLoginURL` 改为新增的 `PassportLoginURL`（`DefaultLoginURL` **保留原值** —— 既有断言拿它当「业务页落地页」，**既有断言一条未删未改**）；② 登录等待**路径①** 加三道证据门、**路径②** 同步补「还在登录流程里 / owner 刚有动静」两门（原两道门保留）；③ 「无活动」超时**仍为 5 分钟**（`DefaultTimeout`），与 §3.7.3「默认 5 分钟无活动即判定放弃」一致；④ 新增 `loginFlowHosts`（passport / user / rmcsdf / captcha 四个 host）作为「登录流程域」名单。**已知边界（登记）**：`user.qunar.com` / `rmcsdf.qunar.com` 被算作「登录流程域」⇒ **「owner 确实登成了、但 8 条登录态标志没到」这种情形会在 5 分钟无活动后落 `login_abandoned` 而非 `login_state_missing`**；这是**有意选「宁可多等、不可误杀」**的结果（去掉这两个 host 会让「等短信验证码等太久」重新被误判成失败）。**skill 规格与 `SKILL.md` 一字未动**（二者均不提落地页 URL；§6.4 话术表不在本次澄清范围 ⇒ **L4 golden 基准物未变 ⇒ 不复跑**）；**用例集在仓库外**（测试侧维护）⇒ 由测试侧登记这一处分流变化。

**v1.15 澄清 ③**（李阳-项目经理 2026-12-09；**只把 F6 重验的实测结论回填进正文** ⇒ **不动版本号**，PRD 仍 **v1.15**）—— F6（去哪儿低价库 `qunar_lowprice` 的「含税」口径）经 2026-12-09 一手重验（owner 授权：**接口请求 ≤3 次 + 页面访问 ≤5 次**；实际用量 **接口 1 次 + 页面 5 次**）**落在「无法确证」分支** ⇒ **对外取值一律不变**（仍 `tax_included`、仍 `taxConfirmed = true`、`comparable` 仍 `false`、`note` 逐字不动）。**实测事实**：① **接口侧穷尽** —— 匿名批量取价（20 条 flightCode / 20 条全有价）的响应**全树只有 `flightCode` + `price` 两个键**（13 条键路径层级），「机建 / 燃油 / 税 / 附加费 / tax / fuel / construction / 保险」**全树（键 + 值）扫描零命中** ⇒ **低价库接口自身给不出税口径**；② **页面侧落空** —— 低价库那个价**匿名读不到**：m 站列表页 `ncs/page/flightlist` **渲染不出航班列表**（登录/验证墙或空壳），`h5/flight/lowprice/` 渲染出的是**另一套营销价**（带折扣标签、路线日期与采样不符）且**零税费措辞**，桌面列表页与 `www.qunar.com` 同内容（兜底页）；③ **2026-12-05 那次比对的页面归属已定位为 m 站列表页**（`docs/qunar-flight-feasibility.md` §3 与 §7 的列表页 URL），但其隐含前提「m 站列表页展示的价格含税」**已被 2026-12-07 V2′ 推翻** ⇒ 「两边相等」只能推出两个不含税的数相等。**正文改动（只改依据措辞，取值不动）**：① **§3.2 表 `qunar_lowprice` 行**的 `priceBasis` 依据括注由「已核实：广州→西安 329 与真实列表页一致」改为「沿用 2026-12-05 比对结论（页面归属已定位为 m 站列表页）；2026-12-09 重验未取得决定性证据」；② **§3.3 表 `qunar_lowprice` 行**的「是否含税」列同步；③ **§3.2 表下注**补一条「**「最低含税价」那个措辞描述的是 `route_min` 粒度、不是对低价库税口径的判定**（含税与否是 F6，仍开放）」—— 避免该括注与 §3.2 / §3.4 的「未确证」自相矛盾；④ **§3.4 偏差表**的低价库那行改写为「页面归属已定位 + 2026-12-09 重验落在「无法确证」分支」并写明处置是「**维持现值**（owner 拍板）+ 登记缺口，**不降级为 `tax_unknown`**」；⑤ **§9 AC-2.9** 的 `qunar_lowprice` 期望值**取值不动**，仅补「维持现值」的括注与依据指针。**F6 不销账**（仍开放），缺口与解除前提见 `docs/qunar-lowprice-price-basis.md` 的「未确证清单」与 `docs/handoff-item23-f6-lowprice-tax-probe-report.md`。**对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**；**`priceBasis` 取值未变**、`comparable` 未变 ⇒ **skill 规格与 `SKILL.md` 一字未动 ⇒ L4 golden 基准物未变 ⇒ 不复跑**（PRD 不是基准文件，只是条件性第二来源）；**用例集在仓库外**（测试侧维护）⇒ **版本指针不变**（PRD 仍 v1.15，用例集头部指针不动）。

**v1.15 澄清 ④**（李阳-项目经理 2026-12-09；**只把 F6 的登录态补强取证结论回填进正文** ⇒ **不动版本号**，PRD 仍 **v1.15**）—— owner 授权**真机登录窗口**后，F6 补跑一轮**登录态**页面取证（一手证据见 `docs/handoff-item23-f6-lowprice-tax-loginstate-report.md`）。**结论不变**（仍落在「无法确证」分支 ⇒ **对外取值一律不动**：仍 `tax_included`、仍 `taxConfirmed = true`、`comparable` 仍 `false`、`note` 逐字不动），**但缺口的性质变强了**：① **登录态下那个价确实渲染出来了** —— m 站列表页 `ncs/page/flightlist` 在登录态下**渲染成功**（页面自发 `touchInnerList` 请求 `code=0` ⇒ 登录态送达；页面正文 15202 字符，含**日历条 + 航班明细**两处展示面）⇒ 澄清③里「页面侧：低价库那个价**匿名读不到**」这条**只在匿名条件下成立**，不再是「读不到」；② **但那个价的展示形态是「一个裸数字」** —— 日历条与明细里的价格**后面什么都不跟**：**无**「含税 / 不含税 / 起 / 税 / 机建 / 燃油」任何字样，**无**第二行加项拆分；页面正文**税费措辞扫描零命中**；列表接口响应（5.6 MB / 1120 个内层键名）**税费类键名 = 0**（`tax`/`fuel`/`barePrice`/`fjjPrice`/`taxFee` 全零命中），价格旁唯一可能声明税费的位置 `priceBottomLabels` 实测**全是促销/年龄限制/退改类**文案；③ **页面 bundle 里的 `fuelTax` 是航班级布尔标志**（`meal`/`planeType` 同款，不携带金额），`.lowRound-price .tax` 只是 **CSS 类名** ⇒ **都不是税费展示**。⇒ **缺口性质从「取证手段不足」升级为「上游展示形态本身不足」**（那个价在页面上**就是一个裸数字** ⇒ 换更好的工具/更多配额也读不出来）；**F6 的解除前提由三条收敛为两条** —— 原①「登录态下读出展示形态」**已执行完毕、用尽**，剩余②（上游提供税费字段或声明，**现为唯一可行路径**）与③（上游提供带税费措辞的独立展示入口）**都需要上游侧配合**。**正文改动（只改依据措辞，取值不动）**：**§3.2 表 `qunar_lowprice` 行**、**§3.3 表该行**、**§3.4 偏差表**该行、**§9 AC-2.9** —— 四处依据措辞同步为「两轮重验（匿名 + 登录态）均落在「无法确证」分支」并补上「登录态下读到的是裸数字、缺口 = 上游展示形态不足」的实据。**F6 仍不销账**（仍开放），未确证清单与解除前提见 `docs/qunar-lowprice-price-basis.md`。**对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**；**`priceBasis` 取值未变**、`comparable` 未变 ⇒ **skill 规格与 `SKILL.md` 一字未动 ⇒ L4 golden 基准物未变 ⇒ 不复跑**（PRD 不是基准文件，只是条件性第二来源）；**用例集在仓库外**（测试侧维护）⇒ **版本指针不变**（PRD 仍 v1.15，用例集头部指针不动）。

**v1.15 澄清 ⑤**（李阳-项目经理 2026-12-09；**F6 销账 —— 判「不含税」并回填对外取值** ⇒ **不动版本号**，PRD 仍 **v1.15**）—— F6（去哪儿低价库 `qunar_lowprice` 的含税口径）**已销账**：判「**不含税**」，`priceBasis` 由 `tax_included` 改为 **`tax_excluded`**（owner 2026-12-09 拍板）。**这次不是「再取一次样本」，而是「换判据」**：前两轮（匿名 + 登录态）之所以卡在「无法确证」，根因是**判据的搜索空间被限死在低价库自己的展示面上** —— 而**上游根本不渲染税口径**（登录态下那个价在页面上**就是一个裸数字**）⇒ 那条路**结构性走不通**。**破局点**在上游**数据模型**里：列表接口条目的 **`extparams.flightNoAndAirports` 是 `flightNo → 低价库 flightCode` 的映射** ⇒ 「不带航班号」是**低价库对外接口**的形状，**不是上游数据的形状** ⇒ 从「跨粒度瞎比」变成「**同键对齐**」，差值**重新可归因**。**六环证据链**：① **键对齐成立**（列表条目自带低价库 flightCode，49/90 条带该映射）→ ② 低价库那个价 == 当日 90 条条目里 `extparams.lowPrice` 的**最小值**（**逐字相等**；且**上游自己标记**的 `lowestPriceFlight` 条目其 `lowPrice` **就是该值** ⇒ **独立互证**）→ ③ **多航线稳健**：4 条航线 **2 条逐字相等**、2 条**差 2 元**（**双向** ⇒ 实时调价抖动，**非口径差**）⇒ **结构恒等**、非单航线巧合 → ④ 该 `lowPrice` == 列表条目 `totalPrice`/`minPrice`/`bizVendorPrice.totalPrice` == **详情页 `routes[0].vendors[*].price`**（同一条航班）→ ⑤ **同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` **空数组**、`fjj`/`fjjPrice` **零命中** ⇒ ④ 那个 `price` **落在上游自己的「不含税」声明之下** ⇒ 它是**票面价（`barePrice`）** → ⑥ 与 `qunar_list` 的 **V2′**（2026-12-07，详情同源两段对照判「不含税」）**互证** ⇒ **两者同口径**。**正文改动（只改依据措辞与取值，取值本身按结论改）**：**§3.2 表 `qunar_lowprice` 行**的 `priceBasis` 列改为 `tax_excluded` 并换成本轮依据；**§3.2 表下注**补「既然那个数本身就是票面价（不含税），就更不满足 `comparable` 的条件二」；**§3.3 表**该行同步；**§3.4 偏差表**新增 **F6 行**（登记销账与依据）；**§9 AC-2.9** 的 `qunar_lowprice` 期望值改为 `tax_excluded`。**⚠️ 诚实登记（未证明的）**：低价库接口**本身仍只有 `flightCode` + `price` 两个键** —— 税口径**由同一性传导**，**不是它自己声明的**；样本**非全量航线普查**（主航线 1 条 + 多航线 4 条，但环⑤的上游声明**与航线无关**）；`extparams` 是 **JSON 字符串**需二次解析；`price` 有时字符串有时数字需类型归一。**⚠️ 未变的（对外零影响的部分）**：`kind` 仍 `route_min`（**粒度没变**，仍无航班号）⇒ **`comparable` 仍 `false`**（公式推出）⇒ **跨渠道 cheapest 结论完全不受影响**；`taxConfirmed` 仍 `true`（但从此是**真确证**，不再靠 owner 拍板维持）；**`note` 逐字不动**；**对外字段集 / 类型 / 嵌套结构 / 判定语义一律未变**。⇒ **skill 规格与 `SKILL.md` 一字未动 ⇒ L4 golden 基准物未变 ⇒ 不复跑**（PRD 不是基准文件，只是条件性第二来源）；**用例集在仓库外**（测试侧维护）⇒ **版本指针不变**（PRD 仍 v1.15，用例集头部指针不动）。

**v1.15 澄清 ⑥**（李阳-项目经理 2026-12-11 拍板「按建议落地」；**F3 销账 —— 只把已跑通的对照结论回填进正文并关闭该开放项** ⇒ **不动版本号**，PRD 仍 **v1.15**）—— F3（登录态是否带**账号级优惠**）**已销账**，销账口径 =「**未观察到账号级优惠**」。**两条独立理由合并成立**：① **对照已跑通**（V3′，同航线 `PEK_SHA_2026-12-20`、同日期，**两侧均经生产解析器 `internal/qunarlist` 的 `parseResponse`**）：两侧条目数**均为 253**、对齐 241 个航班（89 同价 + 152 异价）；**最低价逐字相等**（两边都是 `MU5138` / 379 元）；**`priceSource` 同源**（两边均 `top.totalPrice` 253/253 ⇒ 排除「取价来源不同」）；**差值方向双向**（登录态更低 95 / 匿名态更低 57 / 相同 89 ⇒ 非单向优惠）；**双方各自独有的航班互有更低**（仅登录态独有最低 468 / 仅匿名态独有最低 459 ⇒ **匿名态反而更低** ⇒ 无系统性账号优势）；差值分布 0:89、±1:41、±2:21（**62.7% 落在 {0,±1,±2}**）⇒ 其余差异属**调价/余票抖动**；极值样本（`SC5390`/`SC5410`/`SC5463`/`SC5406`/`SC5414`）登录态 599–779 / 匿名态**一律 2150** ⇒ 差异来自**舱位/票型**、**不是账号价**。② **匿名态当前已不可观测**（2026-12-11 同时点对照，同一浏览器进程、间隔 6.9 秒）：匿名请求返回 `code=8` / `bstatus.code=2008` / `data=null`（94 字节）⇒ 生产解析器权威分类 `class=credential_invalid  上游要求登录或登录态已失效`（`internal/qunarlist/errors.go`：`code=8` ⇒ `ErrAuthRequired`）⇒ **上游要求登录才返回列表数据** ⇒ **「不带优惠的匿名价」在当前上游策略下不存在** ⇒ F3 失去可比对照物（**不是「没做」，是「对照物消失」**）。**⚠️ 诚实登记（限制，故口径只能是「未观察到」）**：① 匿名侧样本采自 2026-12-09，与登录侧**有时点差**（**非同时点**）；② 对照**只覆盖 1 条航线、1 个日期** ⇒ **不足以支撑「全站无账号级优惠」的强断言**；③ 12-09 匿名可观测、12-11 匿名返回 `code=8` ⇒ **上游行为在这两天发生了变化**，**未判定**是策略变更还是匿名请求缺某项非登录态要素 ⇒ **不写「上游已永久封堵匿名」这种断言**。**正文改动（只改依据措辞与风险条状态，取值一律不动）**：**§3.3 脚注 ②** 的末句由「仍未销账的开放项：登录态是否带账号级优惠」改为「**账号级优惠（F3）已于 2026-12-11 销账**」+ 依据摘要 + 限制 + **「不改变 `priceBasis` / 不改变 `comparable`」** 的明示；**§7.1 风险条**由「**登录态渠道的账号级优惠未验证**」改为「**登录态渠道的账号级优惠已核对（2026-12-11 销账 F3）**」+ 依据 + 限制 + **「税口径仍为 `tax_excluded`、`comparable` 恒 `false`」** 的保留表述。**⚠️ 未变的（对外零影响的部分）**：`priceBasis` 仍 `tax_excluded`（2026-12-07 V2′ 的结论**一字未动**）；`comparable` 仍 `false`（公式推出）⇒ **该渠道仍不参与跨渠道 cheapest 结论**；`note` 逐字不动；`quotes[].note` 逐字文案与 `priceBasis` 取值**均用户可见且均未变** ⇒ **不构成口径变更**；**对外字段集 / 类型 / 嵌套结构 / 判定语义 / 逐字话术取值一律未变**。⇒ **skill 规格与 `SKILL.md` 一字未动（两者均无 F3 登记）⇒ L4 golden 基准物未变 ⇒ 不复跑**（PRD 不是基准文件，只是条件性第二来源）；**用例集在仓库外**（测试侧维护）⇒ **版本指针不变**（PRD 仍 v1.15，用例集头部指针不动）；**结论与回填判据见 `docs/qunar-list-price-basis.md`**，一手证据与过程见台账 `docs/progress-log.md`「四十四」/「四十五」/「四十七」。

## 1. 背景与目标

### 1.1 背景

owner 要的是两件事：

1. 一个 Go 语言写的 MCP 服务，能查**多渠道**指定航线的价格，**便宜的排前面**。
2. 一个 skill，能基于行程规划结合机票价格给出航班建议；用户没给明确日期时，可以**微调行程**去拿更划算的价格。

两个示例是这次需求的验收标尺：

- ① 加一个合理的中转站，能便宜 500 元，仅增加 3 小时中转时长
- ② 原计划「上海-首尔-釜山-上海」改成「上海-釜山-首尔-上海」，能便宜 100 元，只是游玩顺序要变

### 1.2 目标（可测）

| 编号 | 目标 | 度量方式 |
|---|---|---|
| G-1 | 同一条航线的多渠道报价能放在一张表里排序 | 报价按 `totalPrice` 升序返回，排序键唯一；口径是否可比由 `priceBasis` / `comparable` 声明，不可用时不得宣称跨渠道语义等价（见 §3.2、§3.4） |
| G-2 | 比价结果能落到「一条可执行的行程建议」，而不是一堆价格 | 建议条目必须同时给出省多少钱、代价是什么、依据哪个渠道 |
| G-3 | 用户没有明确日期时，服务能给出「换个日期更便宜」的结论 | 默认试算 7 天窗口，返回最便宜日期 + 次优日期 + 未覆盖说明 |
| G-4 | 渠道不稳定时服务不崩、不空转、不误导 | 降级矩阵（§7）每种情形都有确定返回，用户能分辨「查不到」和「查询失败」 |
| G-5 | A 类渠道（免凭证）可在无人值守下稳定运行 | A 类渠道全部免签名、免登录、免人机验证（见 §3.1） |
| G-6 | 鉴权类渠道可用且不引入凭证风险 | 凭证就绪时 `qunar_list` 参与比价并给出明细级报价；无凭证/凭证失效时整体不崩、该渠道缺席且提示明确（见 §3.6、§7.1） |
| G-7 | 凭证由 skill 引导登录获取，用户不用手贴 | `reauth_channel` 走 CDP 登录抓取；明文只落仓库外 0600 文件，不进对话/日志/响应（见 §3.7、§4.8） |
| G-8 | 国际线口径边界说清楚（**首批只做国内线，国际线延后**） | **预置口径**（首批只做国内线、**不触发**）：国际线无起降时刻 → 时长类建议一律「待你确认」，不自动采纳（见 §5.2 R-10、§7.6）；拿到真实时刻后按同一条门槛判定（见 §5.5） |

### 1.3 非目标（本次不做）

见 §10。

---

## 2. 总体形态

```
用户（对话）
   │
   ├─ 行程票价建议 skill        ← 策略层：理解意图、套用取舍规则、把结构化结果翻译成人话
   │      │
   │      └─ MCP 工具调用
   │
   ▼
flight-mcp（Go 服务，stdio）
   ├─ 编排层：参数校验 → 渠道并发（渠道内串行）→ 归一化 → 排序/比价 → 缓存 → 组装响应
   ├─ 凭证层（仅鉴权类渠道用；见 §3.6.3 / §3.7）
   │    ├─ 凭证仓库：~/.config/flight-mcp/credentials.json（目录 0700 / 文件 0600，仓库外）
   │    ├─ CDP 登录：拉起独立 profile 的浏览器 → 用户在浏览器里登录 → 抓 .qunar.com cookie
   │    └─ 指纹化：只对外暴露 fingerprint + expiresAt，明文用后即弃
   ├─ 渠道适配器
   │    ├─ fliggy_domestic      飞猪国内列表（免签名，明细级）
   │    ├─ qunar_lowprice       去哪儿低价库（免签名，航线级聚合价）
   │    ├─ qunar_list           去哪儿登录态列表（鉴权类：CDP 凭证 + sidecar 算签名，明细级）
   │    └─（延后，不在首批）fliggy_intl_calendar 飞猪国际低价日历（票面+税，日期粒度）
   └─（二期）fliggy_intl_detail（x5 人机验证类，走 sidecar）
```

- **Go 负责**：取数、归一化（统一口径）、排序、生成候选行程、比价、算代价指标。
- **skill 负责**：把用户的话翻译成工具参数、按用户偏好覆盖阈值、把结果翻译成对比表与代价说明、必要时反问用户。
- **凭证由 skill 引导**（v1.2）：skill 检测到鉴权渠道「缺凭证 / 凭证失效」→ 调 `reauth_channel` 走 CDP 登录 → 成功后重试该渠道一次（§3.7、§4.8）。
- 分层理由见 §8 决策 ④。

---

## 3. 渠道范围与价格口径

### 3.1 首批渠道（A 类 2 个 + B 类 1 个；**首批只做国内线**）

| 渠道 ID | 来源 | 认证 | 限流 | 报价粒度（`kind`） | 首批 |
|---|---|---|---|---|---|
| `fliggy_domestic` | 飞猪国内列表 `sjipiao.fliggy.com/searchow/search.htm` | 免签名、免登录 | 未观察到限流 | 明细级 `flight_detail`（航班号/时刻/航站楼/机型/经停/舱位）；**含税口径已实测确证为不含税**（§3.3 脚注 ①） | ✅ |
| `qunar_lowprice` | 去哪儿低价 `m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice` | 免签名 | 分钟级频率建议 | 航线级聚合价 `route_min`（无航班号/时刻） | ✅ |
| `fliggy_intl_detail` | 飞猪国际 poller `sijipiao.fliggy.com/ie/flight_search_result_poller.do` | 强制阿里 x5 人机验证（**与 cookie 无关**，见 §3.6.1） | 连续请求触发风控 | 明细级 `flight_detail`，含平台自己的 `transferCity` 中转城市列表 | ❌ 二期（sidecar） |
| `qunar_list` | 去哪儿登录态列表 `m.flight.qunar.com/flight/api/touchInnerList` | **B 类·鉴权类**：凭证由 skill 驱动 **CDP 登录抓取**（§3.7），用户不手贴；Bella 签名仍需浏览器上下文（sidecar） | 未验证（疑账号级 QPS 限流） | 明细级 `flight_detail`（航班号/时刻/航站楼/机型/经停/舱位/中转城市） | ✅ 纳入范围（凭证就绪即启用，见 §3.6） |

**延后（不在首批）**

| 渠道 ID | 首批 | 来源与现状 |
|---|---|---|
| `fliggy_intl_calendar` | ❌ **延后（不在首批）** | 飞猪国际日历 `r.fliggy.com/cheapestCalendar/pc`（`bizType=1`），免签名、免登录，约 5 分钟仅放行 1 次/航线（令牌桶，按出口 IP 计），航线级聚合价 `route_min`（日期粒度，有票面/税拆分，无时刻）。**owner 2026-12-06 拍板：首批只做国内线，本期不实现、不声称支持国际日期级比价**；二期接通时直接沿用 §3.2 的固定取值与文案 |

> **首批只做国内线（owner 2026-12-06 拍板）**：首批 = `fliggy_domestic` + `qunar_lowprice` + `qunar_list`（B 类凭证就绪即启用）。**国际线（含国际日历 `fliggy_intl_calendar`、国际明细 `fliggy_intl_detail`）延后**，本期不实现、**对外不再声称首批支持国际日期级比价**。国际线的判定口径作为**预置口径保留**：拿到真实时刻后按同一条门槛判定（`durationKnown`、**不查城市属国**、无额外金额门槛）——**首批不触发**（§5.5、§7.6 的国际线口径是二期接通时用的）。

**准入判据（2026-12-05 owner 决定后修订，由三条改三类）**

- **A 类·免凭证渠道**：① 免签名或签名稳定可复现；② 不依赖人工登录态；③ 无人值守下连续调用不触发人机验证。三条全中才进 A 类——`fliggy_domestic`、`qunar_lowprice`、`fliggy_intl_calendar`。**A 类是「准入属性」判据，不等于「首批范围」**：`fliggy_intl_calendar` 技术上仍属 A 类·免凭证，但 **owner 2026-12-06 拍板首批只做国内线，它不在首批**（延后）。**首批默认全开的 A 类渠道是 `fliggy_domestic` 与 `qunar_lowprice` 两个。**
- **B 类·鉴权类渠道**：需要登录态/用户凭证，但 **owner 2026-12-05 决定：最终用户可以配合提供 cookie，因此这类渠道纳入范围，不再以「需要人工登录」为由排除**。首批的 B 类只有 `qunar_list`。**凭证就绪即启用，未就绪则安静缺席（属正常状态，不是故障）。**
- **C 类·人机验证类渠道**：x5 滑块等浏览器挑战，给 cookie 也没用。`fliggy_intl_detail` 属此类，维持二期 sidecar，**不因 owner 的凭证决定而纳入**（实测结论：该接口对未登录用户强制人机验证，与请求方式、指纹、参数完整性、Cookie 均无关）。

### 3.2 统一报价模型（Quote）

所有渠道的报价归一化成同一个结构，这是**可比性的前提**。

> **v1.2 命名（三方已对齐，照此实现与断言）**
>
> - **单条报价对象在本文档里叫 Quote**；四个新字段 `kind` / `priceBasis` / `comparable` / `note` 挂在 **Quote 级**（不放响应级）。
> - **数组的 JSON 字段名保持 `quotes` 不变**（PRD §4.x 的 `cheapest` / `quotes[0]` / `data.channelsFailed` 等引用，以及测试侧 132 条用例都绑着它；研发方案 v2 里的 `offers` 不采纳——测试侧裁决 C3）。
> - **Go 侧结构体名与本名一致即可**（`Quote`），但**文档与 JSON 输出必须一致**。
> - `search_airports` 里表示城市/机场类型的字段改名为 **`placeType`**（取值集合不变：city / airport / other），避免与 Quote 级的 `kind`（报价粒度）同名不同义（§4.3、测试侧裁决 C2）。

```json
{
  "channel": "fliggy_domestic",
  "channelLabel": "飞猪国内",
  "kind": "flight_detail",
  "detailLevel": "list",
  "priceBasis": "tax_unknown",
  "comparable": false,
  "note": "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减",
  "route": {
    "depCity": "北京", "depCode": "BJS", "depAirport": "PKX",
    "arrCity": "杭州", "arrCode": "HGH", "arrAirport": "HGH"
  },
  "date": "2026-12-20",
  "totalPrice": 250.0,
  "price": 250.0,
  "tax": 0.0,
  "priceBreakdownKnown": false,
  "currency": "CNY",
  "passenger": {"adult": 1, "child": 0, "infant": 0},
  "cabin": "经济舱",
  "flightNo": "MF8130",
  "segments": [
    {"flightNo": "MF8130", "depAirport": "PKX", "depTerminal": null,
     "depTime": "2026-12-20 21:35", "arrAirport": "HGH", "arrTerminal": "T3",
     "arrTime": "2026-12-20 23:55", "durationMin": null, "aircraft": "321",
     "stops": 0}
  ],
  "stops": 0,
  "totalDurationMin": 140,
  "transferCities": [],
  "buildPrice": 190.0,
  "discount": 12,
  "bookable": false,
  "stale": false,
  "observedAt": "2026-12-05T10:12:03+08:00",
  "raw": {}
}
```

字段语义（**研发照此实现，测试照此断言**）：

| 字段 | 含义 | 约束 |
|---|---|---|
| `totalPrice` | **排序键**。成人 1 人单程总价（元）；其含税口径由 `priceBasis` 声明 | 任何渠道都必须能给出；无价时该条目不出现（不留 `null` 占位） |
| `price` / `tax` | 票面价 / 税费（元）。渠道只给单值时 `tax=0` 且 `priceBreakdownKnown=false` | 两者之和必须 == `totalPrice`（误差 ≤ 0.01） |
| `kind` | **报价粒度**：`flight_detail`（明细级，有航班号/时刻/中转城市）/ `route_min`（航线级聚合最低价，无明细）/ `unknown`（未归类） | 枚举。`unknown` **出现即视为 bug**，用例应断言不出现。**与 `search_airports` 的 `placeType` 不是一回事** |
| `priceBasis` | **含税口径（枚举）**：描述的是**我们对外输出的那个总价的税处理**，不是上游某个原始字段的形态 —— `tax_included`（我们输出的总价含税：上游把票面与税分开给时，我们已把税求和进 `totalPrice`）/ `tax_excluded`（我们输出的总价不含税：上游把税分开给、而我们没求和时用；**自 v1.15 起 `qunar_list` 落在这个值** —— 2026-12-07 V2′ 实测确证其票面价不含机建与燃油；**自 v1.16 起 `fliggy_domestic` 也落在这个值** —— 2026-12-12 跨渠道对齐实测确证其价同为票面价）/ `tax_unknown`（判不出来） | 枚举，**每渠道一个常量**（同一渠道所有报价取值相同）。判定规则：结构可证（含税与否能从响应字段结构或实测确证）或实测确证 → 给 `tax_included` / `tax_excluded`；判不出来 → `tax_unknown`，**`tax_excluded` 不能作为默认猜测**。**人话说明放 `note`，不放 `priceBasis`** |
| `comparable` | 该报价能否参与**跨渠道语义等价**比较 | 布尔，**恒等于** `(kind == "flight_detail" && priceBasis != "tax_unknown")`（**自 v1.18 起**：第二条件由「必须含税（`priceBasis == "tax_included"`）」放宽为「**口径已实测确证**」；同一次查询内的跨渠道断言还须**同 `priceBasis` 分组**，见 §3.4 前提 2 / AC-2.16）；不允许另行赋值。实现可追加额外判定条件（如 `currency == "CNY" && passenger == "adult"`），但**追加条件只能让 comparable 更容易为 false，不得让它更容易为 true** |
| `note` | 该报价的口径提示（**按渠道的固定文案**，见下方表） | 必填，直接进 skill 输出。`comparable=false` 或 `kind=route_min` 时**必须非空** |
| `priceBreakdownKnown` | 是否知道票面/税费拆分 | 与 `priceBasis` 是两个维度：`priceBasis` 说「含不含税」，它说「拆不拆分」 |
| `detailLevel` | 信息粒度：`list`（有明细与时刻）/ `lowest`（仅价）/ `calendar`（仅日期粒度） | 决定该报价能否参与时长类比较 |
| `cabin` | 舱位名（飞猪给 `经济舱` 等）；拿不到写 `null` | 不参与排序，仅展示 |
| `bookable` | 是否为可出票报价 | **首批全部为 `false`**——低价库与日历价都是「当前报价，不保证可出票」 |
| `stale` / `observedAt` | 是否来自缓存、数据观测时刻 | 缓存命中必须 `stale=true` |
| `segments` | 分段明细 | 仅 `detailLevel=list` 时非空 |
| `segments[].durationMin` | 该航段的飞行时长（分钟） | 拿不到该航段的真实起降时刻 ⇒ **`null`**（**不写 0**）；判「未知」只认 `durationKnown`，见 §7.6 |
| `route` | 航线信息（出发/到达的城市与机场） | 嵌套对象。`depCity` / `arrCity` = 城市名；`depCode` / `arrCode` = 城市码；`depAirport` / `arrAirport` = 机场（**形态按渠道**：`fliggy_domestic` 给三字码、`qunar_list` 给机场名称） |
| `route.depCode` / `route.arrCode` | **只是查询入参用的城市码**（各渠道自己的城市码体系：飞猪城市码 ≠ IATA，见 §4.3；`qunar_list` 原样回填调用方传入的串） | **不等于真实出发/到达机场**。`qunar_list` 的上游把它当**城市**解释、返回该城市下**全部机场**的报价 ⇒ 该字段**不可用于判定航班的真实出发/到达机场**；**真实机场看 `route.depAirport` / `route.arrAirport`** |

**各渠道的四个固定值（`kind` / `priceBasis` / `comparable` / `note`）**

| 渠道 | `kind` | `priceBasis` | `comparable` | `note`（固定文案） |
|---|---|---|---|---|
| `fliggy_domestic` | `flight_detail` | **`tax_excluded`**（2026-12-12 跨渠道对齐实测确证：票面价**不含机建与燃油**；结论见 `docs/fliggy-price-basis.md`，一手证据见 `docs/handoff-fliggy-v2-price-basis-report.md`） | **`true`**（**v1.18**：明细级 + 口径已确证 ⇒ 按新公式可比；同口径分组见 §3.4 前提 2） | 「飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减」（**v1.18** 逐字切换：旧的「跨渠道报价不参与最便宜结论」已不成立） |
| `qunar_lowprice` | `route_min` | `tax_excluded`（✅ **含税口径已确证为不含税**，F6 已销账，2026-12-09 owner 拍板 —— 判据是**结构同一性**而非页面展示形态：① 列表条目的 `extparams.flightNoAndAirports` 是 **`flightNo → 低价库 flightCode`** 的映射 ⇒ 可**同键对齐**（「不带航班号」是低价库**对外接口**的形状，不是上游数据的形状）；② 低价库那个价 == 当日最低条目的 `extparams.lowPrice`（**逐字相等**；上游自标的 `lowestPriceFlight` 条目**互证**）；③ **多航线稳健**：4 条航线 **2 条逐字相等**、2 条**差 2 元**（**双向** ⇒ 实时调价抖动，非口径差）；④ 该 `lowPrice` == 详情页 `vendors[*].price`；⑤ **同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` 为空、`fjj` 零命中 ⇒ ④ 那个 `price` **落在上游自己的「不含税」声明之下** ⇒ 它是**票面价（`barePrice`）**；⑥ 与 `qunar_list` 的 V2′ **互证** ⇒ **低价库与列表同口径**。⚠️ 低价库接口**本身仍只有 `flightCode` + `price` 两个键** —— 税口径**由同一性传导**，不是它自己声明的；**粒度仍为 `route_min`**（无航班号）⇒ `comparable` 仍 `false`。结论见 `docs/qunar-lowprice-price-basis.md`，一手证据见 `docs/handoff-item23-f6-lowprice-tax-structural-report.md`） | `false`（`route_min` **恒不可比**） | 「去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高」 |
| `qunar_list` | `flight_detail` | **`tax_excluded`**（2026-12-07 V2′ 实测确证：票面价**不含机建与燃油**；结论见 `docs/qunar-list-price-basis.md`） | **`true`**（**v1.18**：明细级 + 口径已确证 ⇒ 按新公式可比；**能不能与别的渠道互比还要看同一次查询里有没有别的口径组** —— §3.4 前提 2 的同口径分组） | 「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」**（v1.15 随实测确证切换文案）** |
| `fliggy_intl_calendar`（**延后（不在首批）**） | `route_min` | `tax_included`（票面与税分开给，`totalPrice = price + tax` → 对外输出的总价含税） | `false`（`route_min` 恒不可比） | 「日期粒度最低价，无起降时刻，仅供国际线日期级比价」 |
| `fliggy_intl_detail`（二期） | `flight_detail` | `tax_included`（成人价与税分开给，单位分，`totalPrice = adultPrice + adultTax` → 对外输出的总价含税） | `true`（`flight_detail` 且 `tax_included`，由公式得出） | 「国际线明细级报价（fixture 回放口径）」 |

> **`fliggy_intl_detail`（二期）`comparable == true` 的边界**（李阳-项目经理 2026-12-05 裁定）：它与飞猪国内同为**明细级含税总价**，口径上**可以比**；但 —— ① 它仍是 **experimental**，**不进自动化验收**；② 它是 **C 类·人机验证渠道**，实时可得性受 **x5 风控**影响（给真实 cookie 仍被拦）；③ 二期启用前它**不参与任何跨渠道 cheapest 结论**，`comparable == true` 只是它自身口径的声明，不表示它已经上线可比。

> **`route_min` 恒不可比的两条理由（分开记，不要混成一条）**：① **粒度不同** —— `route_min` 是「某航线当日最低含税价」（无航班号、无时刻），`flight_detail` 是「某条航班价」，两边税口径都确证了也不是同一个东西；② **新机场覆盖缺口方向性** —— PKX / PVG / TFU 等新机场在低价库里查不到，价格系统性偏高，混排会把「查不到」误读成「更贵」。**（v1.18）** `qunar_list` 与 `fliggy_domestic` 现在**可比**（都是 `flight_detail` + 口径已确证 `tax_excluded`）⇒ 两者**同口径**（都是票面价）⇒ **可互比**；
但 **与 `route_min` 的低价库仍不可比**（**因粒度**，与税口径无关）⇒ §3.4 前提 2 说的「不同口径不得混排」在这里表现为「**不同粒度**不得混排」。
⚠️ **`comparable == true` 的准确含义**（v1.18）：「**这条报价的口径已实测确证，且与同 `priceBasis` 的报价同口径可比**」——
**不是**「可以和任意渠道比」⇒ 实际能否互比还要看**同一次查询里有没有别的口径组**（§3.4 前提 2 的同口径分组 / AC-2.16）。
>
> ⚠️ **「最低含税价」这个措辞的适用范围（2026-12-09 F6 销账后补注）**：上面 ① 里的「某航线当日最低**含税**价」是对 `route_min` **粒度**的描述（它是「某航线当日最低价」这一类东西），**不是**对 `qunar_lowprice` 税口径的判定 —— 该渠道的含税口径**已于 2026-12-09 确证为「不含税」**（见 §3.2 该行与 §3.4 偏差表）。**「含税」与「不可比」是两条独立的结论**：不可比由公式与粒度决定（已定），含税与否是 F6（**已销账**）。⚠️ **既然低价库那个数本身就是票面价（不含税）**，它就更**不满足** `comparable` 的条件一（`kind != flight_detail`）⇒ `comparable` 恒 `false` 的结论**更强**了（**v1.18 起条件二是「口径已确证」，与它无关** —— 它恒不可比**只因粒度**）。

**「不可比」时必须遵守的四条**（v1.3 补第 4 条）

1. 该报价**照常出现在 `quotes[]` 里**并按 `totalPrice` 升序排列——这是「价格高低」的展示。
2. 该报价**不参与跨渠道 cheapest 结论**：响应里 `cheapest` 字段仅在 `comparable=true` 时才允许被 skill 说成「最便宜」；否则 skill 只能按价格高低列出并附该报价的 `note`。
3. 任何「A 比 B 便宜 X 元且两者口径等价」的断言，在有 `comparable=false` 的报价参与时**不得出现**（AC-2.6 按此写）。
4. 但它**不得被藏起来**：若它是列表里价格最低的一条，必须由 `cheapestAny` 显式给出（带 `kind` 与 `note`），让「更低但不可比」这件事可见，而不是靠省略。

### 3.3 各渠道口径对照（真实字段来源）

| 渠道 | 原始字段 | 单位 | 是否含税 | 成人/儿童 | 舱位 | 时刻 |
|---|---|---|---|---|---|---|
| `fliggy_domestic` | `cabin.price`（回退 `cabin.ticketPrice`） | 元 | **不含税** ① | 仅成人 | `cabin.specialType`（如「经济舱」） | ✅ |
| | `cabin.buildPrice` | 元 | **按航司/舱位固定的舱位起价** ①（2026-12-12 实测：同一航司的多条航班**逐条相等** ⇒ **不是这条航班的价**，**不可用于任何同航班对照**） | 仅成人 | 同上 | ✅ |
| | `cabin.discount` | 折扣百分比（12 = 12% 折） | — | — | — | — |
| `qunar_lowprice` | `data.asyncResultMap[flightCode].price` | 元（**字符串**，需转 int） | **不含税**（✅ **已实测确证**，2026-12-09 F6 销账，owner 拍板 —— **结构同一性**：低价库那个价 == 当日最低条目的 `extparams.lowPrice` == 详情页 `vendors[*].price`，而**同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` 为空、`fjj` 零命中 ⇒ 它是**票面价（`barePrice`）** ⇒ 与 `qunar_list` 同口径 —— 详见 §3.2 该行与 `docs/qunar-lowprice-price-basis.md`） | 仅成人 | 拿不到 | ❌ |
| `qunar_list` | **解码后** `data.flights[].totalPrice`（回退 `minPrice`）—— ⚠️ 上游 `data` 是**去哪儿编码串**，须先按 `internal/qunarlist/decode.go` 的规则解码 | 元（**字符串**，需转 int） | **不含税** ②（2026-12-07 V2′ 实测确证：票面价不含机建与燃油）⇒ `tax_excluded` | 仅成人 | 待确证 | ✅ |
| `fliggy_intl_calendar`（**延后（不在首批）**） | `result[].price` / `result[].tax` | 元（浮点） | **分开给**（票面不含税），总价 = `price + tax` → 对外输出的总价含税（`priceBasis = tax_included`） | 仅成人 | 拿不到 | ❌ |
| `fliggy_intl_detail`（二期） | `adultPrice`/`adultTax`/`childPrice`/`childTax` | **分**（÷100） | **分开给**（票面不含税），总价 = `adultPrice + adultTax` → 对外输出的总价含税（`priceBasis = tax_included`） | 成人 + 儿童 | ✅ | ✅ |

**脚注**

① **飞猪国内的含税口径已于 2026-12-12 实测确证为「不含税」**（owner 拍板「按建议落地」）：
原先写的「含税（国内票面已并入民航发展基金与燃油附加费）」是**未验证假设**，v1.10 撤回；v1.16 按实测回填。
判据是**跨渠道对齐**：把飞猪 `price` 与**已确证是票面价**的去哪儿列表价（§3.3 脚注 ② 那一族证据）按**航班号**对齐
（同一天、同一航线），**85 条**对齐样本里 **36.5% 恰好差 0 元**、**68.2% 落在 ±10 元内**、
**零样本落在 850/1550 的税费量级上**、差值方向双向且离散 ⇒ **两者是同一个量** ⇒ 落在 V2 判别式的「**不含税**」分支。
同轮还**证伪了 V1 的前提**：`buildPrice` 实测是**按航司/舱位固定的起价**（同一航司的 11~17 条样本**逐条相等**），
**不是逐航班量** ⇒ 「`price` 与 `buildPrice` 同航班双字段对照」在飞猪侧**结构性不成立**
⇒ 「V1 与 V2 都成立才下结论」的纪律退化为「**V2 成立即可下判断**」。
⇒ `priceBasis = "tax_excluded"`、`taxConfirmed = true`、**`comparable` 仍为 `false`**
（公式只认 `tax_included`，**确证 ≠ 可比**）⇒ 该渠道报价照常列出但带固定 note，**不参与跨渠道 cheapest 结论**（§3.4）。
⚠️ 本轮是 V2 的**降级形态**（跨渠道单段对照，非同渠道同源两段、且未读到税费金额），样本为**单航线单日期** ⇒
结论的有效性限定在该前提与该样本内。一手证据见 `docs/handoff-fliggy-v2-price-basis-report.md`。

② 去哪儿**登录态列表**的含税口径**已实测确证为「不含税」（2026-12-07 V2′ 实测）**：解码后的条目上**只有 `totalPrice` / `minPrice` 两个价格键**（纯数字字符串），**没有 `price` / `ticketPrice` / `buildPrice`，也没有任何税费拆分字段** ⇒ **列表层自身判不出来**；但**同源的下单页明细**能给出两段对照（V2′）：① 上游在**航班标题正下方、全部报价之上**明示「**以下价格不含机建燃油**」（详情接口同键名 `fuelTax`，`constructionFee` 存在但为空）；② 同源报价里**票面价段 `barePrice` == 报价段 `price`**（10/10）、**附加费段 `fjj` / `fjjPrice` == 0**（10/10）⇒ 报价里没有税费段；③ **列表 `totalPrice` 与详情同航班同 vendor 的 `barePrice` / `price` 完全相等（差值 0）** ⇒ 列表价 ≈ 票面价 ⇒ 落在 V2′ 判别式的「不含税」分支；④ 列表载荷全树按「机建 / 燃油 / 税」扫（**键 + 值**）**零命中** ⇒ 列表层既无税费拆分字段也无税费措辞。⇒ `priceBasis = tax_excluded`、`taxConfirmed = true`、**`comparable` 仍为 `false`**（公式只认 `tax_included`，**确证 ≠ 可比**）。结论与回填判据见 `docs/qunar-list-price-basis.md`。**账号级优惠（F3）已于 2026-12-11 销账**：V3′ 对照（同一航线同一日期、两侧均经生产解析器）实测**未观察到账号级优惠**——两侧**最低价逐字相等**、`priceSource` **同源**、差值方向**双向**、双方**各自独有**的航班**互有更低**；且 **2026-12-11 同时点实测匿名请求返回 `code=8`（上游要求登录）** ⇒ **匿名列表价在当前上游策略下不存在** ⇒ 销账口径 = 「**未观察到**账号级优惠」（**不是**「已证明不存在」；对照只覆盖 1 条航线 1 个日期）。**该销账与税口径正交、不改变 `priceBasis = tax_excluded`、不改变 `comparable = false`**。它与去哪儿低价库不是一回事：低价库是航线级聚合价（`route_min`），登录态列表是明细级（`flight_detail`），两者金额口径不同——见 §3.4 的偏差表与 §3.6.2。

**口径确证的回填流程（Step 3，已定，见 §11 Q10）**：抓一次真实响应（记录 `price` / `ticketPrice` / `buildPrice` 三者关系、是否含税、`totalPrice` 的计算方式）→ 结论写 `docs/fliggy-price-basis.md`（含原始响应样本）→ **price 包里该渠道的 `priceBasis` 常量从 `tax_unknown` 改成确证值，并用一条契约测试锁死该常量** → 回填本表 + §3.2 的 `priceBasis` → **同步 `reference/channel-facts.yaml` 的 `price_normalization` 与 `meta.comparable_formula`** → `comparable` **由公式自动得出，不手改任何渠道的 comparable 值** → 更新 AC-2.3 / AC-2.6 的期望值，**该渠道的固定 `note` 文案随之切换**。**在回填之前，测试不得断言含税、不得断言跨渠道语义等价。**

### 3.4 可比性：四个前提 + 五条已知偏差

**前提（不满足则不得放在一起宣称「谁更便宜」）**

1. **同一出行口径**：同一天、同一出发城市集合、同一到达城市集合、单程、成人 1 人、同一舱位档。跨日期比较只在 `search_cheapest_dates` 里做，跨行程比较只在 `compare_itinerary_options` 里做。
2. **同一单位与金额口径**：一律换算成「元、成人 1 人单程总价」，`totalPrice` 为唯一排序键。**且与被比较的报价同 `priceBasis`**（**v1.18 改**）——口径未确证（`tax_unknown`）的渠道**不得参与**跨渠道 cheapest 结论，也不得宣称跨渠道语义等价；口径**已确证**的渠道（`tax_included` 或 `tax_excluded`）之间**同口径即可比**。
   > ⚠️ **v1.18 的口径变更**（owner 2026-12-12 裁「方案 B」）：本前提原先要求「对外输出的总价**确证含税**（`priceBasis == "tax_included"`）」，
   > 而首批三条国内渠道的含税口径**现已全部实测确证为「不含税」** ⇒ 旧前提**永不满足** ⇒ **首批的 `cheapest` 结构性为 `null`**。
   > 真正的可比前提是「**与被比较的报价同口径**」，不是「必须含税」⇒ 改为同 `priceBasis` 即可比。
   > **配套的「同口径分组」约束**：`cheapest` **只在同一 `priceBasis` 的报价子集内选**（见 AC-2.16）——
   > 不同税口径的报价**不得放进同一个「最便宜」结论**。
3. **同一机场范围**：同城多机场（如北京 PEK+PKX）必须用 `allAirports=true` 展开所有机场组合，且响应里必须带出实际查了哪些机场码。
4. **报价粒度一致**：只有 `comparable=true` **且同 `priceBasis`** 的报价之间才谈得上「谁更便宜」；`route_min`（航线级聚合价）与 `flight_detail`（明细级）之间的金额不可直接相减比较。

**已知偏差（必须随报价一起暴露给用户，不得藏在内部）**

| 偏差 | 影响 | 处理 |
|---|---|---|
| **飞猪国内含税口径已实测确证为「不含税」**（2026-12-12；原偏差「未实测确证」**已销账**） | 该渠道金额与**含税**渠道的金额不可直接比较；它与去哪儿列表**同口径**（都是票面价 ⇒ **可互比**），与低价库**粒度不同**（明细级 vs 航线级聚合价 ⇒ 不可比） | `priceBasis="tax_excluded"` + `comparable=**true**`（**v1.18**：明细级 + 口径已确证）+ 固定 note「飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减」；**参与**跨渠道 cheapest 结论，但只在**同 `priceBasis`** 的报价内（§3.4 前提 2 / AC-2.16） |
| ~~⚠️ **首批三条国内渠道的含税口径现已全部实测确证为「不含税」** ⇒ 按旧公式，**首批的 `cheapest` 结构性为 `null`**~~ → **已解除（v1.18）** | **owner 2026-12-12 裁「方案 B：把 comparable 公式的第二条件由「必须含税」改成「口径已确证」** ⇒ 首批两条明细级渠道（`qunar_list` / `fliggy_domestic`，都是 `tax_excluded`）**同口径** ⇒ **首批的 `cheapest` 现在有值** | 处置：`comparable` = 明细级 + 口径已确证；**`cheapest` 只在同 `priceBasis` 组内选**（AC-2.16）；低价库仍因**粒度**不可比；材料见 `docs/comparable-formula-ruling-brief.md`，记录见台账「五十二」 |
| 去哪儿**登录态列表是明细级**（航班号/时刻/中转城市），**去哪儿低价库是航线级聚合价**且**不覆盖 PKX/PVG/TFU** | 登录态列表可能给出**低于**低价库的价格（新机场出发的航线尤其明显）；两者金额口径不同，不可直接相减 | 两种口径必须在 `Quote.note` 里区分：`qunar_list` =「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」，`qunar_lowprice` =「去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高」；**V-1（登录态是否覆盖新机场）保留为上线前必验项** |
| **F6（低价库含税口径）** | —— | **已销账（2026-12-09）**：判「**不含税**」。**结构同一性**判据 —— 列表条目的 `extparams.flightNoAndAirports` 携带 `flightNo → 低价库 flightCode` ⇒ **同键对齐**；低价库那个价 == 当日最低条目的 `extparams.lowPrice`（上游自标 `lowestPriceFlight` 互证；4 条航线 2 条逐字相等、2 条差 2 元双向）== 详情页 `vendors[*].price`，而**同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` 为空、`fjj` 零命中 ⇒ **那个数就是票面价（`barePrice`）** ⇒ 与 `qunar_list` 同口径。⚠️ 低价库接口**本身仍只有两个键**，税口径**由同一性传导**；**粒度未变**（`route_min`，无航班号）⇒ `comparable` 仍 `false`、**跨渠道 cheapest 不受影响**。一手证据见 `docs/handoff-item23-f6-lowprice-tax-structural-report.md` |
| 去哪儿**登录态列表的票面价不含机建与燃油**（2026-12-07 V2′ 实测确证 `tax_excluded`），而**低价库的「含税」核实依据**（「广州→西安 329 与真实列表页一致」）**所比的页面已定位为 m 站列表页**（2026-12-09 重验查实：`docs/qunar-flight-feasibility.md` §3 与 §7 的列表页 URL），但**该比对的隐含前提「m 站列表页展示的价格含税」已被 V2′ 推翻** ⇒ **2026-12-09 两轮重验（匿名 + 登录态）均落在「无法确证」分支**（接口侧：响应全树只有 `flightCode` + `price` 两个键、税费措辞零命中，**登录态下复核仍是这两个键** ⇒ **接口自身给不出税口径**；页面侧：**登录态下那个价确实渲染出来了**，但**展示形态是「一个裸数字」** —— 无「含税/不含税/机建/燃油」任何字样、无加项拆分，页面正文税费措辞零命中、列表接口税费类键名 = 0 ⇒ **缺口性质 = 上游展示形态本身不足**，换工具/加配额也读不出来） | 两个去哪儿渠道的金额口径可能不同；低价库的含税口径**至今未确证** | **对外口径维持现值 `tax_included`**（owner 拍板：维持现状 + 登记缺口，**不降级为 `tax_unknown`**）⇒ **不构成销账**；缺口登记在 `docs/qunar-lowprice-price-basis.md` 的 F6 与 `docs/qunar-list-price-basis.md` 的 F6，**留给 owner 复核**；`comparable` 仍恒 `false`（不受影响） |
| 去哪儿低价库**不覆盖大兴/浦东/天府**（PKX 大兴、PVG 浦东、TFU 天府） | 含新机场的城市，去哪儿报价会**系统性偏高**（实测北京→杭州：真实最低 330，`PEK_HGH` 返回 380~420） | `coverage.partial=true` + **`coverage.note` 有覆盖缺口时逐字承载「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」、无覆盖缺口时为空字符串**；**同一句在 `data.notes[]` 同步双写**（v1.13 收口） |
| 去哪儿 `flightCode` 必须用**机场三字码**（`<出发IATA>_<到达IATA>_<日期>`），传城市聚合码（BJS）或城市义 SHA 会全 MISS | 静默查不到价 | 渠道内部强制走 `resolve_primary`；并在 `search_airports` 同时暴露 IATA 与平台自有码 |
| 飞猪城市码**与 IATA 不一致**（西安 = `SIA`，IATA = `XIY`） | 直接传 IATA 会报「查不到城市信息」 | 所有飞猪系调用必须先走 `city_search.do` 解析中文名 |

### 3.5 缓存与新鲜度

| 渠道 | TTL | 说明 |
|---|---|---|
| `fliggy_domestic` | 5 分钟 | 报价波动快，但同一次对话内不该反复打上游 |
| `qunar_lowprice` | 15 分钟 | 分钟级频率是去哪儿侧的建议 |
| `fliggy_intl_calendar`（**延后（不在首批）**） | 6 小时 | 配额极贵（5 分钟 1 次），且价格按天粒度变化慢 |
| `qunar_list` | 5 分钟 | 与飞猪国内同量级；缓存值是**报价数据**，不含凭证 |

- 命中缓存必须回填 `stale=true` + `observedAt`；**不得**把缓存价当成实时价展示。
- 多渠道排序时，若某渠道是缓存价，输出里必须单独标注「缓存价（X 分钟前）」。
- 缓存键 = (channel, 归一化后的查询指纹)。
- **凭证永不进缓存**：缓存键与缓存值都不得包含 cookie、凭证指纹或任何可逆片段；缓存只存报价数据（v1.2 补）。

---

### 3.6 鉴权类渠道（B 类）：范围、能力差别、凭证流转与降级

> 本节依据 owner 2026-12-05 决定新增：**需要鉴权才能访问的接口纳入范围，最终用户可配合提供 cookie**，这类渠道不再因「需要人工登录」被排除。
> **硬约束（不可放宽）：凭证不落库、不入库、不进日志、不进仓库、不进对话。**

#### 3.6.1 哪些渠道属于鉴权类

| 渠道 | 分类 | 判定依据（实测） | 首批状态 |
|---|---|---|---|
| `qunar_list`（去哪儿登录态列表） | **B 类·鉴权类** | 服务端在下发列表数据前要求有效会话：签名完全正确但匿名会话只返回 `code=8`；实测承载登录态的是 `.qunar.com` 上的 8 条**登录态标志** cookie（`_s`/`_t`/`_v`/`_q`/`_i`/`_vi`/`csrfToken`/`fid`）—— `JSESSIONID` 只落在 `user.` / `passport.` / `rmcsdf.` 兄弟子域，**不发往列表页 host**。登录态实测有效期约数十分钟到数小时 | ✅ 纳入首批，凭证就绪即启用 |
| `fliggy_intl_detail`（飞猪国际 poller） | C 类·人机验证类 | 实测：该接口对未登录用户强制 x5 滑块，**带真实 cookie 仍被拦**，与请求方式、指纹、参数完整性、Cookie 均无关 | ❌ 二期 sidecar（**不因凭证决定纳入**） |
| `fliggy_domestic` / `qunar_lowprice` / `fliggy_intl_calendar` | A 类·免凭证 | 免签名免登录；国际低价日历实测免登录、免签名、免人机验证 | `fliggy_domestic` / `qunar_lowprice` ✅ 首批，默认全开；`fliggy_intl_calendar` ❌ **延后（不在首批）**（A 类是准入属性，首批只做国内线） |

**B 类渠道还有一个前置依赖**：去哪儿列表接口的 `Bella` 签名依赖浏览器指纹（`envHash` 依赖 `enhanceBase` 自研加密 + 浏览器环境），纯 Go 复现代价高。因此 B 类渠道**仍走 Node/Playwright sidecar**（决策 ② 的结论不变），cookie 由 Go 侧注入 sidecar。**owner 的凭证决定不改变架构判断。**

#### 3.6.2 与 A 类（免签名）渠道的差别

| 维度 | A 类（3 个免凭证渠道；其中 `fliggy_intl_calendar` **延后、不在首批**） | B 类（`qunar_list`） |
|---|---|---|
| 信息量 | 飞猪国内 = 完整明细；去哪儿低价 = **仅价格**；国际日历 = 仅日期粒度（**延后，不在首批**） | **完整明细**（航班号/时刻/航站楼/机型/经停/舱位/中转城市）→ 国内线第二个明细级渠道 |
| 价格价值 | 低价库**不覆盖新机场**（PKX/PVG/TFU），含新机场的城市会**系统性偏高**（实测北京→杭州真实 330，低价库 380~420） | 登录态列表是否覆盖新机场**未验证**；若覆盖，可修正低价库的系统性偏高——这是纳入它的主要业务价值（**上线前必须验证，见 §3.6.6**） |
| 可用性 | 稳定；失败模式为网络/限流/人机验证 | **随凭证状态波动**：登录态有效期约数十分钟到数小时 → 需周期性重新提供凭证 |
| 失效可判定性 | 限流/风控有明确信号 | 服务端用 `code=-1`/`1999`「没有查询到符合条件的航班」**掩盖真实原因** → 必须按 code 逐个区分（`0/8/7/-1/-50/10004`），不能笼统说「查不到」 |
| 失败粒度 | 渠道级失败（不影响整体） | 渠道级失败 + **凭证级失败**（缺凭证 / 凭证失效），需单独 errorType |
| 账号风险 | 无 | 凭证 = 用户账号会话，服务只读使用；**不得**下单、不得改账号资料、不得把用户凭证挪作他用 |
| 部署依赖 | 纯 Go | Go + Node/Playwright sidecar（本机 stdio / Unix socket） |
| 无人值守 | 是 | **否**——无凭证时该渠道直接缺席（正常状态，不是故障） |

**结论**：B 类不是「A 类的替代」，而是**增量**——补明细、补交叉校验、补新机场覆盖；代价是凭证依赖与更高的失效概率。产品口径必须如实呈现「本次比价实际用了哪些渠道」，不能让用户以为看到了全量价格。

**口径可比性（v1.2 补充；v1.15 更新 `qunar_list` 文案）**：去哪儿**登录态列表是明细级**（航班号/时刻/中转城市），去哪儿**低价库是航线级聚合价**且**不覆盖 PKX/PVG/TFU**——两者不是同一口径，金额不可直接相减。若登录态确实覆盖新机场，它**可能给出低于低价库的价格**（这正是纳入它的业务价值）。因此两种口径必须在 `Quote.note` 里明确区分：`qunar_list` =「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」，`qunar_lowprice` =「去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高」。**上线前必验项 V-1（登录态是否覆盖新机场）保留**，未通过前不得宣称「登录态更便宜」，只能按各自口径分别展示。

#### 3.6.3 凭证从哪来、怎么在服务里流转

**来源（v1.2 修订：owner 已拍板「凭证由 skill 引导 CDP 登录抓取」，完整流程见 §3.7；交付形式的对比与最终结论见 §3.6.5）**

1. **主路径·CDP 登录抓取**：由 skill 调用 `reauth_channel(channel="qunar_list")` → 服务拉起独立 profile 浏览器 → 打开去哪儿登录页 → 用户登录 → 服务抓取 `.qunar.com` 域 cookie（含**登录态标志** cookie）→ 写入仓库外的 `~/.config/flight-mcp/credentials.json`（目录 `700`、文件 `600`）。**用户不再手贴 cookie**（§3.7）。
2. **兜底·本地凭证文件**：`~/.config/flight-mcp/credentials.json`（`600`，目录 `700`，仓库外）——也是 CDP 抓取后的**唯一持久化落点**。
3. **兜底·环境变量只放路径**：`FLIGHT_MCP_QUNAR_CREDENTIALS_PATH`（指向上面的文件）。**不再支持环境变量直接放 cookie 明文**（明文进环境变量是三条候选里最容易随编排文件外泄的一种，见 §3.6.5）。
4. **MCP 工具参数临时传入**：**默认关闭**（泄露面见 §3.6.5）；仅在显式开关打开时作为一次性临时覆盖，用后即弃、不落盘、不回显。

**流转链路（Go → sidecar）**

```
用户（无需手贴 cookie）
   → skill 调 reauth_channel(qunar_list) → 服务拉起 CDP 浏览器（独立 profile、仅绑 127.0.0.1）
   → 用户在打开的登录页完成登录（手机号 + 滑块 + 短信验证码）
   → 服务在浏览器上下文中抓取 .qunar.com cookie（含登录态标志 cookie）
   → 写入 ~/.config/flight-mcp/credentials.json（目录 700 / 文件 600，仓库外）
   → Go 服务读入内存（仅持有：内容 + sha256 前 8 位指纹 + 用户自填过期时间）
   → Go 调 sidecar（本机 stdio / Unix socket）时携带凭证内容
   → sidecar 用 Playwright 内存态 context.addCookies 注入（**不写 user-data-dir、不落盘 profile**）
   → sidecar 在页面上下文内调 window.Bella(body) 取签名 → 发请求
   → 用后即弃：sidecar 进程退出，cookie 不留在任何持久介质（除 §3.7 约定的 0600 凭证文件）
```

**硬约束（研发照此实现，测试照此断言）**

| # | 约束 | 验收方式 |
|---|---|---|
| C-1 | **不入库**：本服务不引入任何数据库/键值存储；不得把 cookie 写进任何持久化数据结构 | 依赖清单检查 + 代码审查 |
| C-2 | **不落盘到仓库**：仓库不得出现任何真实 cookie 文件；`.gitignore` 必须含 `*.cookie`、`credentials/`、`.env*`；凭证目录必须在仓库外 | 验收脚本扫描 `git ls-files` 与工作树 |
| C-3 | **不进日志**：任何级别日志（含 http dump、debug trace、panic dump）不得出现 cookie 明文或其片段；日志里只允许出现**指纹**（sha256 前 8 位）与「已配置/未配置」 | 哨兵值断言日志、stdout、stderr 中不含该值 |
| C-4 | **不进响应**：任何工具响应体（含 `includeRaw=true`）、任何 error 文本、任何 `notes`/`coverage` 说明都不得包含 cookie 或其片段 | 哨兵值断言响应体不含该值 |
| C-5 | **不进对话/缓存**：不得把 cookie 作为 MCP 工具参数暴露（默认关闭）；不得把 cookie 写入缓存键/缓存值；不得把 cookie 写进 skill 提示词 | 参数白名单 + 缓存用例 |
| C-6 | **用后即弃**：不写回文件、不在内存中长期缓存、不跨请求复用（Go 侧只在一次调用内持有） | 代码审查 + 用例 |
| C-7 | **最小权限**：只用 cookie 做读查询；不下单、不占座、不支付、不改账号资料 | 代码审查 + 出站域名白名单 |
| C-8 | **出站域名白名单**：只允许访问已声明的机票查询域名，其余一律拒绝 | 单测断言 |

**允许出现在日志与健康检查里的诊断信息**：`credentialPresent: true`、`credentialFingerprint: "a1b2c3d4"`、`credentialExpiresAt`（用户自填）、`credentialAge`。**不含任何明文或可逆片段。**

#### 3.6.4 凭证失效 / 通道不可用时的降级与用户提示

**上游响应码 → 状态 → 行为映射（去哪儿列表接口）**

| 上游响应 | 判定 | errorType | 服务行为 |
|---|---|---|---|
| `code=0` + `ret=true` | 成功 | — | 正常归一化，参与排序 |
| `code=8` **或** 返回登录页 HTML（两种形态） | 登录态缺失/失效 | `CredentialExpired` | 该渠道跳过，**不重试**，提示用户重新登录。**两种形态映射到同一个 errorType**，不细分「失效 / 过期 / 未登录」——服务端没给这三种信号，不编造 |
| `code=7` / `bstatus.code=10004` | 触发滑块/验证码风控 | `ChallengeRequired` | 该渠道跳过，不重试 |
| `code=-1` / `1999` | **签名校验失败**（不是无数据） | `ChannelUnavailable`（内部细分 `signature_failed`） | 该渠道跳过，不重试；提示「渠道签名异常」而非「查不到价」 |
| `bstatus.code=-50` | 网关参数校验失败 | `ChannelUnavailable` | 该渠道跳过 |
| sidecar 未就绪 / 启动失败 / 超时（20s） | 通道不可用 | `ChannelUnavailable` | 该渠道跳过 |
| 未配置凭证 | 缺凭证 | `CredentialRequired` | 该渠道跳过（**正常状态，不是故障**） |

**降级原则**

1. **单渠道失败不影响整体**：`ok=true`，其余渠道报价完整返回，该渠道进 `coverage.channelsFailed[]`。
2. **无凭证不算错误**：未登录过（缺凭证）时 `qunar_list` 缺席，进 `coverage.channelsSkipped[]`（`reason = "no_credential"`），**不进 `channelsFailed[]`**；`ok` 仍为 `true`，`dataEmpty` 仍按其他渠道计算。
3. **不得把渠道缺席说成「查不到价」**：提示必须写明「本次比价未包含去哪儿列表渠道」。
4. **不得把渠道失败说成「没有低价」**：`code=-1` 必须标为渠道失败，不能落到 `dataEmpty`。
5. **只在必要时打扰用户**：若 A 类渠道已有结果，默认只给一行提示；仅当用户明确要去哪儿数据、或该渠道是唯一数据源时，才展开完整说明与操作指引。

**用户可见提示模板（skill 直接用，措辞照抄）**

| 情形 | 提示文案 |
|---|---|
| 未提供凭证 | 「本次比价未包含去哪儿列表渠道——它需要你的登录 cookie；提供后可以给出完整航班明细。」 |
| 凭证失效 | 「去哪儿列表渠道的登录 cookie 已失效，需要你重新提供一次；本次比价仍基于其他渠道完成。」 |
| 凭证格式不合法 | 「提供的 cookie 里没找到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。」 |
| 通道不可用 | 「去哪儿列表渠道暂时不可用（浏览器侧车未就绪），本次未参与比价。」 |
| 签名异常 | 「去哪儿列表渠道返回异常（签名校验未通过），本次未参与比价；这不是『查不到价』。」 |

**回退顺序**：`qunar_list` 缺席时，比价由 A 类渠道完成；输出里 `coverage.channelsQueried` / `channelsSucceeded` 必须如实列出实际参与的渠道集合；skill 输出固定带一句「本次比价基于 N 个渠道」（**这句是 skill 输出层的逐字话术，不是 MCP 字段的取值** —— skill 从 `coverage.channelsSucceeded` 自算 N；`coverage.note` 不承载它，见 §3.4 / §4.1）。

#### 3.6.5 凭证交付形式：三种候选对比与最终结论（owner 2026-12-05 拍板）

| 形式 | 泄露面（具体是什么） | 优点 | 缺点 | 结论 |
|---|---|---|---|---|
| **环境变量放明文** `FLIGHT_MCP_QUNAR_COOKIE` | ① 进程环境对同机同用户与 root 可读；② `ps e`、子进程继承、崩溃 dump 可能带出；③ **最容易在实践中泄露**：常被写进 `.env` / docker-compose / CI 配置并误提交到仓库 | 部署最简单、容器与 CI 友好、不落盘、进程退出即失效 | 换用户/换渠道无法区分；进程重启或容器重建后要重配；随编排文件外泄的概率最高 | **不采用**（明文形态） |
| **环境变量只放路径** `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` | 只泄露一个文件路径，不泄露凭证内容；路径本身不含敏感信息 | 容器/CI 里可以挂载宿主机的凭证文件、保持明文只落在 0600 文件上 | 仍需宿主侧存在那个文件 | **保留为兜底**（容器/CI 场景，**只放路径**） |
| **本地凭证文件** `~/.config/flight-mcp/credentials.json`（`600`，目录 `700`） | ① 明文落盘；② 备份/同步盘/Time Machine 可能带走；③ 误提交进仓库（靠 `.gitignore` + 目录在仓库外来防）；④ 本机其他用户可读（靠权限位防） | 可按用户/机器区分、可长期有效、格式可版本化、便于挂权限与过期检查、便于审计「谁提供过」 | 明文在磁盘上；换 cookie 要更新文件 | **首选**（单用户本地 MCP 的主形态，也是 CDP 抓取后的唯一落点） |
| **MCP 工具参数临时传入** | **最大**：cookie 会进对话记录、LLM 上下文、skill prompt、上游模型与 provider 侧的请求日志与可观测平台，还可能被回显进最终回复；也可能被缓存或用于二次构造参数 | 临时、免落盘、适合一次性排查 | 对话即明文凭证；极易被顺手写进回复；不可审计；与「不进日志」的硬约束最难兼容 | **默认关闭**；仅在显式开关打开时作为**一次性临时覆盖**，只在内存中、用后即弃、响应与日志一律不回显 |

**最终结论（已拍板，v1.2）**

> **凭证获取主路径 = skill 引导的 CDP 登录抓取**（§3.7），落点 = 仓库外 `~/.config/flight-mcp/credentials.json`（目录 `700` / 文件 `600`）；**环境变量只放路径**作兜底；**MCP 工具参数默认关闭**，仅显式开关下作为一次性内存态覆盖。

理由（owner 原话：「cookie 会经常变化，用户会在使用中感受到不可用；建议通过 skill 打开 CDP 页面，让用户登录后抓取 cookie 存储在本地」）：

1. **可用性优先于形式优雅**：手贴 cookie 的路径天然会过期，用户会在使用中反复遇到「不可用」；CDP 登录把「获取凭证」变成一次**用户可完成的交互**，过期了再登录一次即可，不依赖用户去别处翻 cookie。
2. **泄露面收敛到一处**：三种候选里只有「仓库外 0600 文件」能同时满足不落库、不进日志、不进对话、跨会话存活；环境变量明文随编排文件外泄的概率最高，故降级为「只放路径」。
3. **可运营**：只有文件形态能挂上「凭证指纹 + 过期时间 + 更新时间」，才能做「凭证快过期了提醒用户更新」，降级提示也才准确。
4. **工具参数不是不能做，是不能做默认**：留一个显式开关的一次性覆盖通道，够解决「临时换账号 / 排查」的需求，又不让它变成常规路径。
5. **CDP 抓取不放松硬约束**：登录页在**独立 profile** 里打开（不复用用户日常浏览器的 cookie），CDP 端点**只绑 127.0.0.1**，抓到的 cookie 只落到 0600 文件，**明文不进对话、不进日志、不进响应、不入库**（§3.7 的 C-9/C-10）。

**已定的三个点（原 Q7/Q8/Q9，v1.2 关闭）**

| 原开放问题 | 结论 |
|---|---|
| Q7 凭证交付形式 | **CDP 登录抓取为主路径**；仓库外 `0600` 文件为唯一持久化落点；**环境变量只放路径**为兜底 |
| Q8 是否允许工具参数临时传入 | **默认关闭**；需显式开关，打开时**只在内存**、一次性、用后即弃、不回显 |
| Q9 凭证过期时间从哪来 | **用户自填**，默认 **24 小时**；**服务端不探测**（探测需额外请求上游，等于替用户发请求，且拿不到权威过期时间） |

#### 3.6.6 纳入 B 类渠道前必须先验证的两件事（上线门槛）

| # | 待验证 | 为什么重要 | 怎么验 |
|---|---|---|---|
| V-1 | 登录态列表是否覆盖**新机场**（PKX/PVG/TFU） | 若覆盖 → 登录态渠道可修正低价库的系统性偏高，这是纳入它的核心业务价值；若不覆盖 → 它的增量只剩「第二个明细渠道」 | **部分实测（2026-12-07，见 `docs/handoff-item23-live-verify-round5-seg2-report.md`）**：① **已确证覆盖 `PKX` 与 `PVG`** —— `PKX⇄PVG` / 2026-12-28 实测对外返回 **200 条带价报价**，其中真实机场名「**北京大兴**」**79 条**、「**浦东**」**77 条**（`route.depCode=PKX` 200/200 条）；**同航线同日期**下 `qunar_lowprice`（航线级低价库）**渠道成功但 0 条价**、`coverage.note` 逐字落地、`partial=true` ⇒ 「明细级覆盖新机场、低价库不覆盖」得到**同组直接对照**。② **`TFU` 未探** —— 本轮只跑了一条航线（配额只允许 1 次 `qunar_list` 尝试）⇒ 记「未取得」。③ **归因未消歧** —— 本轮只证明「低价库在 `PKX⇄PVG` / 2026-12-28 这一组上无价」，**不能**区分「低价库对**新机场**无价」与「低价库在**该航线该日**整体无数据」（**缺老机场对照组**，如 `北京⇄上海`）。⇒ **V-1 仍未关闭**（②③ 未消歧）⇒ §3.6.6 的「试点开关」限制与 §3.2 的「不得宣称登录态更便宜」**维持不变**；剩余动作 = **探 `TFU`** + **补一条老机场对照航线** |
| ~~V-2~~ **（2026-12-07 已关闭）** | 有效 cookie 下 `touchInnerList` 是否真的返回 `code=0` + 完整 `flights` | **已确证：是** —— 登录态下**直读**顶层 `code=0`（页面侧独立来源同样读到 `code=0`）；⚠️ 但 `data` **不是** `flights` 数组，而是**去哪儿编码串**，解码后才有 `flights[]`（实测 151 条 = 直飞 125 + 中转 26） | ✅ 已完成（`docs/handoff-item23-live-verify-round4-report.md` + `docs/handoff-item23-qunarlist-data-decode.md`） |

**V-1 未通过之前，B 类渠道只能作为「试点开关」存在，不得默认开启。**（V-2 已于 2026-12-07 关闭；**V-1 仍未关闭、但已部分实测** —— 登录态列表覆盖新机场 PKX/PVG/TFU 这件事：**`PKX` 与 `PVG` 已确证覆盖**（2026-12-07 实测，见 `docs/handoff-item23-live-verify-round5-seg2-report.md`），**`TFU` 未探**，且「低价库无价」**是否可归因于新机场尚未消歧**（缺老机场对照航线）⇒ 剩余动作 = **探 `TFU`** + **补一条老机场对照航线**。）

---

### 3.7 CDP 登录取凭证流程（v1.2 新增）

> 依据 owner 2026-12-05 决定：**凭证获取从「用户手贴 cookie」改为「skill 引导用户登录，抓取 cookie 存本地」**。
> 理由：cookie 会经常变化，手贴路径会让用户在使用中反复遇到「不可用」；改成引导登录后，过期了再登录一次即可。

#### 3.7.1 什么时候触发

| 触发场景 | 谁发起 | 说明 |
|---|---|---|
| 该渠道**缺凭证**（首次使用、或凭证文件被清空） | skill 在一次比价调用后检测到 `qunar_list` 因 `CredentialRequired` 缺席 | 询问用户「要不要现在登录去哪儿」，用户同意 → 调 `reauth_channel` |
| 该渠道**凭证失效**（上游 `code=8`） | 同上 | 直接建议「重新登录一次」，用户同意 → 调 `reauth_channel` |
| 用户**主动说**「登录去哪儿 / 换个账号」 | skill | 直接调 `reauth_channel` |
| 凭证**即将过期**（用户自填的 `expiresAt` 临近，默认提前 30 分钟提醒） | skill | 提示「凭证快过期了，可一键重新登录」 |

**不触发的情况**：用户明确拒绝登录、或 skill 判断这是**非阻塞**场景（其他渠道已有结果）→ 只在结果里附一行提示，不打断流程。

#### 3.7.2 流程步骤

```
1. skill → 服务：reauth_channel(channel="qunar_list")
2. 服务：检查本地浏览器可用性（Chromium/Chrome 可执行文件、CDP 端口）
   ├─ 不可用 → 返回 browser_unavailable（§3.7.3）
3. 服务：拉起**独立 profile** 的浏览器进程（不复用用户日常浏览器的任何 profile）
   ├─ CDP 调试端口**只绑 127.0.0.1**，不监听 0.0.0.0
   └─ profile 目录放在仓库外的临时目录，用完即删
4. 服务：打开去哪儿**登录页**（当前实现 = `https://passport.qunar.com/passport/login.jsp`；或列表页对应登录入口）—— ⚠️ 原写的 `https://flight.qunar.com/` **匿名访问会 302 到没有登录表单的 `www.qunar.com` 首页**，不能充当登录页（见变更记录 **v1.15 澄清 ②**）
5. 用户：在打开的浏览器窗口里自行完成登录
   （手机号 + 滑块 + 短信验证码，**服务不代填、不代解滑块、不读短信**）
6. 服务：在浏览器上下文中读取 .qunar.com 域 cookie
   ├─ **成功判据 = 登录态标志 cookie 齐备**（`.qunar.com` 上的 8 条：`_s` / `_t` / `_v` /
   │  `_q` / `_i` / `_vi` / `csrfToken` / `fid`），且每条的域都**覆盖列表页 host**
   │  （`m.flight.qunar.com`）—— 盖不到列表页的标志上游收不到，等于没有
   ├─ **不采信 `JSESSIONID`**：真会话里它只落在 `user.qunar.com` / `passport.qunar.com` /
   │  `rmcsdf.qunar.com`（**兄弟子域**，不覆盖列表页 host），而**匿名**访问 passport 就会带
   │  一条**匿名** `JSESSIONID` ⇒ 拿它当判据会把「用户只是打开过登录页、并没有登成」判成
   │  登录成功（**假成功**）⇒ 上游回 `code=8`
   ├─ **不采信 `_gc_usr_id_*` / `_gc_s_*`**：那两条是**外域华住**（`m.huazhu.com` /
   │  `mpassport.huazhu.com`）的登录态标志，**真去哪儿会话里一条都没有**
   ├─ 判据在等待窗口内一直不满足 → 返回 login_state_missing（§3.7.3；**本行 = 「登录页走完了、
   │  但拿不到 8 条标志」**；**用户未完成登录而放弃/超时 ⇒ login_abandoned**）
   └─ 判据满足 → 提取整份 cookie 快照（取当次快照，含刚种下的标志 cookie）
7. 服务：写入 ~/.config/flight-mcp/credentials.json
   （目录 700 / 文件 600，仓库外；写不进去 → 返回 credential_store_unwritable）
8. 服务：返回**指纹化**结果（不回显明文）
   { credentialPresent: true, credentialFingerprint: "a1b2c3d4",
     credentialExpiresAt: "<用户自填，默认 +24h>", loggedInAt: "<ISO8601>" }
9. skill：调该渠道**重试一次**；成功后该渠道自动参与本次及后续比价
```

**服务对用户的可见输出**：只回一句「去哪儿登录完成」+ 指纹（可选展示）+ 过期时间；**不得**回显 cookie、cookie 片段、请求头原文。

#### 3.7.3 四条失败分支（必须可区分，各有独立 errorType 与文案）

| errorType | 触发条件 | 服务行为 | 用户可见文案（照抄） |
|---|---|---|---|
| `browser_unavailable` | 本机没有可用的 Chromium/Chrome，或 CDP 端口起不来 | 不写凭证文件 | 「没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。」 |
| `login_abandoned` | 用户在登录窗口里放弃或超时（默认 5 分钟无活动即判定放弃） | 关闭浏览器、删临时 profile | 「去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。」 |
| `login_state_missing` | 登录页走完了，但拿不到**登录态标志**（`.qunar.com` 上那 8 条标志不齐，或它们的域不覆盖列表页 host） | 不写凭证文件 | 「去哪儿登录看起来成功了，但没拿到登录态（缺登录态标志），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。」 |
| `credential_store_unwritable` | 凭证目录/文件创建或写入失败（权限、磁盘、路径被占用） | 不写、**不得**降级为明文环境变量 | 「登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。」 |

**共同要求**：这四类**在比价场景里全部是渠道级失败**，**不得**让整次比价失败；其他渠道的报价必须完整返回；**比价场景**下 `ok` 仍为 `true`，失败渠道进 `coverage.channelsFailed[]`，原因写在该条目的 `reason` 字段。**但直接调用 `reauth_channel` 工具自身（§4.8）时，这四类失败对该次工具调用而言是工具级失败** ⇒ `ok=false`、响应体带 `data` 且只装 `coverage`（口径见 §4.0）；其 `InvalidArgument` 仍不带 `data`。**任何失败分支都不得清空或覆盖已有的凭证**（C-12）。

#### 3.7.4 本节新增的两条硬约束

| # | 约束 | 验收方式 |
|---|---|---|
| C-9 | **CDP 端点只绑回环地址**：调试端口必须监听 `127.0.0.1`（或 `::1`），**不得**监听 `0.0.0.0` / 局域网地址；不得把 CDP 端口暴露到容器外 | 单测/配置审查断言监听地址 |
| C-10 | **浏览器 profile 在仓库外且用完即删**：不得复用用户日常浏览器的 profile（会把用户已有 cookie 一并抓走）、不得把 profile 落在仓库内；流程结束后删除临时 profile 目录 | 代码审查 + 目录存在性断言 |
| C-11 | **凭证文件权限过宽即拒绝加载**：加载 `credentials.json` 前校验权限位，**宽于 `0600`（含目录宽于 `0700`）一律拒绝加载**，该渠道缺席，提示语必须包含 `chmod` 字样 | 单测：把文件 chmod 0644 → 断言拒绝加载 + 提示含 `chmod` |
| C-12 | **失败不覆盖已有凭证**：CDP 登录的任何失败分支都**不得**清空或覆盖已有的凭证文件内容与 `expiresAt` | 单测：已有有效凭证 + 模拟登录失败 → 断言旧凭证内容与过期时间不变 |

#### 3.7.5 登录成功后

1. 该渠道**自动参与**后续比价（不再需要每次确认）。
2. 凭证过期时，skill 可引导用户**一键重新登录并重试一次**；重试仍失败不重复打扰，直接按 §7.1 降级。
3. 重登录失败**不影响其他渠道**的报价。

---

## 4. MCP 工具清单

服务名：`flight-mcp`，标题「航班比价与行程建议」。

**传输方式（v1.19 起两种都支持）**：

| 传输 | 说明 | 鉴权 |
|---|---|---|
| **`stdio`（默认）** | JSON-RPC over stdin/stdout；日志走 stderr | 不需要（只有启动它的宿主进程能连） |
| **`http`（Streamable HTTP）** | MCP 2025-03-26 规范的 Streamable HTTP，默认监听 `127.0.0.1:8080` | **必须** Bearer token |

**HTTP 模式的硬约束**：

1. **必须配 token**：`FLIGHT_MCP_HTTP_TOKEN` 未设置 ⇒ **服务拒绝启动**（fail closed）。
   理由：HTTP 会开监听端口 ⇒ **本机任何进程都能连**，而 `reauth_channel` 会驱动浏览器抓取登录态凭证
   ⇒ 不鉴权等于把「驱动浏览器抓凭证」的能力开放给本机所有进程。
2. **默认只绑回环**：监听地址默认 `127.0.0.1:8080`，可用 `FLIGHT_MCP_HTTP_ADDR` 覆盖；
   绑非回环地址时**仍必须**配 token。
3. **鉴权失败一律 401** + `WWW-Authenticate: Bearer`，且**不区分**「token 错」与「没带 token」
   （不给探测者「这个端口是不是 flight-mcp」的额外信号）。
4. **token 绝不落盘、绝不进日志**（与凭证同一条红线）。
5. **stdio 与 http 的工具集、入参、出参、错误语义完全一致** —— 传输方式**不影响任何对外契约**。

### 4.0 统一响应包络与错误语义

所有工具返回同一包络：

```json
{ "ok": true,  "data": { ... } }
{ "ok": false, "error": "人类可读原因", "errorType": "Timeout",
  "data": { "coverage": { "channelsQueried": [], "channelsSucceeded": [],
                          "channelsSkipped": [], "channelsFailed": [] } } }
```

部分渠道失败**不导致整体失败**：`ok=true`，并在 `data.coverage.channelsFailed[]` 里逐条列出失败渠道与原因。

**失败包络带 `data`（v1.9 新增）**：**走聚合层、真的发过渠道比价的五个工具**（§4.1 `search_flights_multi_source` / §4.2 `search_flight_details` / §4.4 `search_cheapest_dates` / §4.5 `compare_itinerary_options` / §4.6 `suggest_itinerary_variants`）在**整体级失败（`ok=false`）**时，响应体**带 `data`，其中只装 `coverage`**（即 `data.coverage`）。**`search_airports`（§4.3）与 `check_channel_health`（§4.7）的失败体不带 `data`**（与 `InvalidArgument` 同形）—— 这两个工具不产出 coverage。**`reauth_channel`（§4.8）单列**：它**产出 coverage**（本次渠道尝试的结果），故它的**工具级失败（`ok=false`）响应体带 `data`、其中只装 `coverage`** —— §3.7.3 的四类 CDP 登录失败对 `reauth_channel` **工具自身调用**而言是**工具级失败**（口径见 §3.7.3）；其 `InvalidArgument` 仍**不带 `data`**（§4.0「参数非法（`InvalidArgument`）不带 `data`」条）。依据两条：① **§7.1 的两行要求 coverage 在响应体里可观察** ——「整体超时」行写明各集合的归属（被整体预算掐断的渠道进 `channelsFailed`、其余集合无条目时为 `[]`）、「全部渠道失败」行写 coverage 集合「全部」；② **coverage 的家在 §4.1 的响应结构里就是 `data.coverage`** —— §4.0 原先的失败示意（无 `data`）与 §7.1 不自洽（`reauth_channel` 产出 coverage，故同样适用依据②）。

> **v1.10 澄清（不动版本号，2026-12-06；PM 裁定 ① —— 工具级失败体口径）**：上一段把 `reauth_channel`（§4.8）与 `search_airports`（§4.3）/ `check_channel_health`（§4.7）并列为「失败体**不带 `data`**、不产出 coverage」，其中 **`reauth_channel` 一项以本条澄清为准**：它的四类失败是**工具级**失败（`ok=false`），失败体**带 `data` 且只装 `coverage`**（`data.coverage.channelsFailed[]` 记失败渠道与原因，原因写在该条目的 `reason` 字段）；`InvalidArgument` 仍不带 `data`。**`search_airports` / `check_channel_health` 两项不变**（失败体不带 `data`、不产出 coverage）。**比价场景里同一批失败仍是渠道级失败**（`ok=true`、进 `coverage.channelsFailed[]`）—— 两条不要混。

- **数据字段整体缺席**：`quotes` / `cheapest` / `cheapestAny` / `priceRange` / `options` / `dates` / `aliases` / `count` / `minPrice` / `maxPrice` / `notes` / `dataEmpty` 等**一律不出现**——不是空数组、不是 `null`、不是空对象占位。
- **`coverage` 的四个渠道集合必须存在、且都是数组**：`channelsQueried` / `channelsSucceeded` / `channelsSkipped` / `channelsFailed` **没有条目时是空数组 `[]`**；**不许 `null`、不许字段缺失**。各失败情形的集合内容按 §7.1 对应行填（上面的示例取「整体超时」行的一种形态：**没有渠道被整体预算掐断时**四集合全空；**只要有渠道被掐断**（尝试过、未给出结论），那些渠道就进 `channelsFailed`。「全部渠道失败」行则实际尝试的渠道进 `channelsQueried` 与 `channelsFailed`）。
- **参数非法（`InvalidArgument`）不带 `data`**：它在发起任何渠道查询之前就失败，没有 coverage 可报（§7.1 该行 coverage 列为「—」）。

**errorType 枚举（全服务统一）**

| errorType | 触发条件 | 使用方该怎么呈现 |
|---|---|---|
| `InvalidArgument` | 参数非法（日期格式、缺字段、legs 为空、候选数超限、days>31） | 直接把 `error` 文本回给用户 |
| `NotFound` | 城市/机场解析不到 | 建议用户换用三字码或邻近城市 |
| `ChannelUnavailable` | 渠道网络异常 / 5xx / 超时 | 说明该渠道本次没参与比价 |
| `RateLimited` | 渠道被限流（如国际日历令牌桶） | 给出 `retryAfterSec`，说明可稍后重试 |
| `LoginRequired` | 需人工登录（自动化登录不可得：滑块 + 短信验证码） | 提示需人工登录一次；**服务不得自动尝试登录**（CDP 流程里由用户自己完成，服务不代填） |
| `CredentialRequired` | 鉴权类渠道缺少凭证（尚未通过 CDP 登录过） | 说明该渠道本次未参与比价，并给一句「登录去哪儿可获得明细」的指引（可一键触发 `reauth_channel`）；**不算错误** |
| `CredentialExpired` | 鉴权类渠道凭证失效（上游 `code=8` 或返回登录页 HTML）**或本地判定凭证格式非法**（格式错、不触网；进 `channelsSkipped`、`reason="malformed_credential"`） | 提示需要重新登录一次（可一键触发 `reauth_channel`）；其余渠道结果照常返回。**风控优先**：`code=7`/10004/滑块/x5 → `ChallengeRequired`，不归到这里 |
| `ChallengeRequired` | 触发人机验证（国际 poller、去哪儿滑块） | 说明该渠道被风控拦截，本次未取到 |
| `browser_unavailable` | CDP 登录流程：本机没有可用浏览器或调试端口起不来（§3.7.3） | 说明无法完成登录、给出检查建议；其余渠道结果照常返回 |
| `login_abandoned` | CDP 登录流程：用户放弃或超时未完成登录 | 说明登录未完成、本渠道未启用；其余渠道结果照常返回 |
| `login_state_missing` | CDP 登录流程：登录完成但没取到**登录态标志** cookie（§3.7.2 第 6 步：`.qunar.com` 上那 8 条标志不齐，或它们的域不覆盖列表页 host） | 说明登录态缺失、建议重试一次；其余渠道结果照常返回 |
| `credential_store_unwritable` | CDP 登录流程：凭证文件写不进去 | 说明保存失败、检查目录权限；**不得**降级为明文环境变量 |
| `NoData` | 渠道正常但该查询确实无报价 | 说明「没查到价」，不是「查询失败」；**仅供内部诊断**（内部 kind `no_data`）——**不进响应体的 `errorType`**：渠道正常但无报价由 `dataEmpty=true` + `quotes=[]` 表达（AC-4.6、§7.1 两行）；枚举值保留。 |
| `AllChannelsUnavailable` | 所有渠道都失败 | 服务不可用，建议重试 |
| `Timeout` | **整体超时**（工具级 15 秒墙钟耗尽，未取得任何**渠道结论**——既无成功结论、也无失败结论，`ok=false`；见 §7.1 对应行） | 同上 |
| `Internal` | 未预期异常 | 兜底 |

**关键区分**：`NoData` / `dataEmpty=true` **不是错误**。查不到价和查询失败必须让用户能分辨。

**v1.2 新增的四个 errorType 全部是渠道级失败**：只影响该鉴权渠道，不得让整次比价失败（`ok` 仍为 `true`，失败渠道进 `coverage.channelsFailed[]`）。

---

### 4.1 `search_flights_multi_source` —— 按航线查多渠道价格，按价格升序

**用途**：owner 需求 ① 的主入口。

**入参**

| 参数 | 类型 | 必填 | 默认 | 说明 |
|---|---|---|---|---|
| `dep` | string | 是 | — | 出发城市名或三字码（中文名/任一平台码均可，服务内部逐渠道解析） |
| `arr` | string | 是 | — | 到达城市名或三字码 |
| `date` | string | 是 | — | `YYYY-MM-DD` |
| `tripType` | string | 否 | `"oneway"` | 首批只实现 `"oneway"`；`"roundtrip"` 传其他值返回 `InvalidArgument` |
| `passengers` | object | 否 | `{adult:1,child:0,infant:0}` | 首批只用 `adult`，其余字段进响应回显但不参与取价 |
| `cabin` | string | 否 | `null` | 期望舱位（如「经济舱」）；拿不到匹配舱位时**不筛掉**该报价，只在 `notes` 提示 |
| `maxPrice` | number | 否 | `null` | 只影响返回条数，不影响渠道查询 |
| `limit` | int | 否 | `500` | 返回条数上限（**v1.20 起由 30 改为 500**：30 会截断真实报价 —— 实测单航线就有 43 条，默认 30 ⇒ 用户看不到完整报价、也看不到中转方案；调用方仍可显式传更小的值） |
| `channels` | string[] | 否 | 首批只做国内线：去哪儿低价 + 去哪儿列表 + 飞猪国内（`qunar_list` 仅在凭证就绪时加入） | 显式指定渠道子集，便于排障 |
| `allAirports` | bool | 否 | `true` | 同城多机场是否展开所有组合（**默认必须 true**，否则会系统性偏高） |
| `includeRaw` | bool | 否 | `false` | 是否返回渠道原始报文（排障用） |

**凭证相关参数：没有。** 本工具**不接受**任何凭证参数（cookie / token / session / credential 等）。凭证只能由 §3.6.5 约定的形式在本地获取：主路径是 skill 调 `reauth_channel`（§4.8）走 CDP 登录抓取，落点是仓库外的 `0600` 凭证文件；**环境变量只放路径**。传入未定义参数返回 `InvalidArgument`（**不静默接受**）——避免 cookie 被顺手塞进对话记录（硬约束 C-5）。

**返回**（`data`）

```json
{
  "query": {"dep": "北京", "arr": "杭州", "date": "2026-12-20",
            "tripType": "oneway", "passengers": {"adult": 1, "child": 0, "infant": 0}},
  "quotes": [ /* Quote[]，按 totalPrice 严格升序 */ ],
  "cheapest": { /* 仅当存在 comparable=true 的 Quote 时给出，取其中 totalPrice 最小者；否则为 null */ },
  "cheapestAny": { /* 列表里价格最低的一条（任何 kind 都算），必须带 kind 与 note；用于显式暴露「更低但口径/粒度不可比」的价 */ },
  "priceRange": {"min": 250.0, "max": 420.0, "spread": 170.0},
  "coverage": {
    "channelsQueried": ["fliggy_domestic", "qunar_lowprice"],
    "channelsSucceeded": ["qunar_lowprice"],
    "channelsSkipped": [{"channel": "qunar_list", "reason": "no_credential"}],
    "channelsFailed": [{"channel": "fliggy_domestic", "errorType": "ChannelUnavailable",
                        "message": "..."}],
    "depAirportsQueried": ["PEK", "PKX"],
    "arrAirportsQueried": ["HGH"],
    "partial": true,
    "note": "去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高"
  },
  "notes": ["价格为查询时刻报价，不保证可出票",
            "去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高"],
  "dataEmpty": false
}
```

> **`coverage.note` 的取值规则（v1.13 收口，§3.4 同源）**：**有覆盖缺口时**（去哪儿低价库参与了本次比价、且本次有成功渠道）**逐字承载**「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」；**无覆盖缺口时为空字符串**。**同一句在 `data.notes[]` 同步双写**（`coverage.note` 是**单值摘要**、`data.notes[]` 是**逐条列表**）—— 本例的 `notes[]` 因此有两条。**「本次比价基于 N 个渠道」不进 MCP 字段**：它是 **skill 输出层**的逐字话术（§3.6.4 / §7.5），skill 从 `coverage.channelsSucceeded` 自算 N（信息不丢）。
>
> **各工具的落位（同一句落在哪个字段上）**：带 `coverage` 顶层字段的工具（§4.1 `search_flights_multi_source` / §4.2 `search_flight_details` / §4.4 `search_cheapest_dates`）⇒ 落在 **`coverage.note`**；带 `notes[]` 的工具（§4.1 / §4.5 `compare_itinerary_options` / §4.6 `suggest_itinerary_variants`）⇒ 落在 **`data.notes[]`**；**§4.1 两者都有 ⇒ 双写**（§4.5 / §4.6 的成功态 `data` **没有**顶层 `coverage`、§4.2 / §4.4 **没有** `notes[]`）。
>
> **唯一例外**：`search_flight_details`（§4.2）的响应体**没有 `notes[]` 字段**，其「没有报价匹配期望舱位「X」，本次未按舱位筛选」说明**追加在 `coverage.note` 之后**（用「；」连接）；该工具首批只允许 `fliggy_domestic` 渠道 ⇒ **永远无覆盖缺口** ⇒ 该句单独成句。

**错误语义**
- `InvalidArgument`：date 不是 `YYYY-MM-DD`；dep/arr 为空；`limit<=0`；`tripType` 非 `oneway`。
- `NotFound`：两个城市都无法解析到任何机场。
- `AllChannelsUnavailable`：所有渠道都失败。
- 部分渠道失败 → `ok=true` + `coverage.channelsFailed[]`；**不**把 `ok` 降为 false。
- 所有渠道都无价 → `ok=true`、`quotes=[]`、`dataEmpty=true`、`channelsFailed=[]`（无数据不是失败）。
- **成功但无报价时的取值**（v1.9 澄清）：`quotes` = `[]`、`cheapest` / `cheapestAny` = **`null`**、`priceRange` **键在位、值是零值区间**（`min` / `max` / `spread` 均为 `0`）——**不表示「最低 0 元」**；消歧靠 `quotes=[]` + `dataEmpty=true` 两个显式信号。`search_flight_details` 同口径：`minPrice` / `maxPrice` 为 `null`。（只把成功态取值写明确，字段集与类型未变。）

**coverage 的四个渠道集合（v1.2 收口，别混用）**

| 集合 | 含义 | 典型条目 |
|---|---|---|
| `channelsQueried` | 本次**实际发起**查询的渠道（**被跳过的渠道不在其中**） | `["fliggy_domestic","qunar_lowprice"]` |
| `channelsSucceeded` | 查询**成功返回**的渠道（含成功但无价） | `["qunar_lowprice"]` |
| `channelsSkipped` | **主动跳过**的渠道（如鉴权渠道无凭证） | `[{"channel":"qunar_list","reason":"no_credential"}]` |
| `channelsFailed` | **失败**的渠道（带 errorType） | `[{"channel":"fliggy_domestic","errorType":"ChannelUnavailable",...}]` |

> **鉴权渠道无凭证属于 `channelsSkipped`，不属于 `channelsFailed`**——它不是故障，是「这一条没走」。`channelsSkipped` 的 `reason` 取值：`no_credential`（缺凭证）/ `disabled_by_user`（用户显式关闭该渠道）/ `not_applicable`（本次查询形态不适用）/ `malformed_credential`（**凭证格式非法**；本地判定、**不触网**，见 §4.0 `CredentialExpired` 行与 §7.1 对应行）。

> **四个集合的三条不变式**（v1.4 收口，与测试侧用例集 §1.2.2 一致）：① `channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、互斥）；② `channelsSkipped ∩ channelsQueried == ∅`（无凭证的鉴权渠道**只在** `channelsSkipped`，**不得**出现在 `channelsQueried`）；③ `AllChannelsUnavailable` 只在**实际尝试的渠道非空且全部失败**时触发。**示例与表格冲突时以表格为准，示例按表格改。**

**排序规则**：`totalPrice` 升序；同价按 `totalDurationMin` 升序（`null` 排最后）；仍同价按 `channel` 字典序，保证稳定可测。

---

### 4.2 `search_flight_details` —— 单渠道完整航班明细

**用途**：比价结果要落到「具体哪一班飞机」；也是国内线时长的唯一来源。

**入参**：`dep`、`arr`、`date`（同 4.1）、`channel`（默认 `fliggy_domestic`，首批只允许这个值）、`maxPrice`、`limit`（默认 500）、`cabin`。

**返回**：`quotes[]`（`detailLevel=list` 的 Quote）+ `count` + `minPrice` + `maxPrice` + `coverage`。

**错误语义**：同 4.1；`InvalidArgument` 额外覆盖「传了首批未支持的 channel」。

---

### 4.3 `search_airports` —— 查机场 / 城市码

**用途**：跨渠道的码体系不一样，这个工具是**多渠道可比的前提**，必须给。

**入参**

| 参数 | 类型 | 必填 | 默认 | 说明 |
|---|---|---|---|---|
| `keyword` | string | 是 | — | 城市名或三字码 |
| `includeAll` | bool | 否 | `true` | 是否返回该城市下全部机场 |

**返回**

```json
{
  "keyword": "北京",
  "primary": {"code": "PEK", "name": "北京（不限机场）", "placeType": "city"},
  "airports": [
    {"code": "PEK", "name": "北京（不限机场）", "placeType": "city", "city": "北京"},
    {"code": "PKX", "name": "大兴机场",       "placeType": "airport", "city": "北京"}
  ],
  "aliases": {
    "iata":      ["PEK", "PKX"],
    "qunar":     ["PEK", "PKX"],
    "fliggy":    ["BJS"],
    "fliggyNote": "飞猪用自有城市码，与 IATA 不一致（西安=SIA / IATA=XIY）"
  }
}
```

`placeType` 取值（**v1.2 由 `kind` 改名，取值集合不变**）：`city`（城市聚合码，去哪儿约定等于主机场码）/ `airport`（单个机场）/ `other`。

> 改名原因：报价对象上的 `kind` 表示**报价粒度**（§3.2），与这里的**城市/机场类型**同名不同义，改名后两套字段不再混用。字段位置与语义均不变。

**错误语义**：`NotFound`（解析不到）；`InvalidArgument`（keyword 为空）；**地点解析渠道全部失败 ⇒ `AllChannelsUnavailable`**（该形态已在 §4.0 的 errorType 枚举与 §7.1 的「全部渠道失败」行里定义；**本工具的失败体不带 `data`**，见 §4.0 失败包络条）。

**明确要求**：返回体必须同时给出 **IATA 码**与**各平台自有码**。否则研发拿「XIY」去查飞猪会得到「查不到城市信息」。

---

### 4.4 `search_cheapest_dates` —— 按日期区间找更便宜日期

**用途**：owner 需求 ②「用户没有明确日期时微调行程拿更划算价格」的取数层。

**入参**

| 参数 | 类型 | 必填 | 默认 | 说明 |
|---|---|---|---|---|
| `dep` / `arr` | string | 是 | — | 同 4.1 |
| `startDate` | string | 是 | — | 窗口起始日 `YYYY-MM-DD` |
| `days` | int | 否 | `7` | 窗口天数，1..31 |
| `channels` | string[] | 否 | A 类三个全开 + B 类（凭证就绪才加入） | — |
| `allAirports` | bool | 否 | `true` | — |
| `returnQuotes` | bool | 否 | `false` | 是否带上当日最优报价明细 |

**返回**

```json
{
  "startDate": "2026-12-20", "days": 7,
  "results": [
    {"date": "2026-12-20", "totalPrice": 330.0, "channel": "fliggy_domestic", "quote": null},
    {"date": "2026-12-21", "totalPrice": 250.0, "channel": "fliggy_domestic", "quote": null},
    {"date": "2026-12-22", "totalPrice": null,  "channel": null,          "quote": null,
     "status": "not_covered", "reason": "RateLimited"}
  ],
  "minPrice": 250.0,
  "cheapestDate": "2026-12-21",
  "secondCheapestDate": "2026-12-24",
  "deltaVsStartDate": -80.0,
  "coveredCount": 6, "totalCount": 7,
  "coverage": { ... 同 4.1 ... }
}
```

**错误语义**：`InvalidArgument`（`days` 不在 1..31；日期格式错）；`AllChannelsUnavailable`；无价 → `ok=true`、`dataEmpty=true`。

**未覆盖天必须显式出现在 `results[]` 里**，用 `totalPrice=null` + `status="not_covered"` + `reason`，**不得**省略该天（否则用户会误以为那天没低价）。

---

### 4.5 `compare_itinerary_options` —— 多段 / 中转方案比价

**用途**：owner 需求 ② 的核心工具。把「原方案」和「调整方案」放一起算总价、总时长、中转与代价。

**入参**

```json
{
  "options": [
    {"label": "原方案",
     "legs": [{"dep": "上海", "arr": "首尔", "date": "2026-12-20"},
              {"dep": "首尔", "arr": "釜山", "date": "2026-12-23"},
              {"dep": "釜山", "arr": "上海", "date": "2026-12-26"}]},
    {"label": "顺序调整",
     "legs": [{"dep": "上海", "arr": "釜山", "date": "2026-12-20"},
              {"dep": "釜山", "arr": "首尔", "date": "2026-12-23"},
              {"dep": "首尔", "arr": "上海", "date": "2026-12-26"}]}
  ],
  "baselineLabel": "原方案",
  "passengers": {"adult": 1, "child": 0, "infant": 0},
  "channels": ["fliggy_domestic", "qunar_lowprice", "qunar_list"],
  "constraints": { ... 见 §5.2 ... }
}
```

**返回**

```json
{
  "baselineLabel": "原方案",
  "options": [
    {
      "label": "原方案",
      "legs": [{"dep": "上海", "arr": "首尔", "date": "2026-12-20",
                "totalPrice": 1400.0, "quote": { ... }, "priced": true}],
      "totalPrice": 4200.0,
      "priceMode": "sum_of_leg_lowest",
      "priceStrict": null,
      "totalDurationMin": 1440,
      "durationKnown": true,
      "transferDurationMin": 180,
      "stopCount": 2,
      "transferCities": ["首尔"],
      "nightsPerCity": {"首尔": 3, "釜山": 3},
      "totalDays": 7,
      "coverage": {"channelsSucceeded": [...], "channelsFailed": [...],
                   "legsWithoutPrice": []},
      "comparable": true
    },
    {
      "label": "顺序调整",
      "...": "同上",
      "delta": {"price": -100.0, "durationMin": 0, "nightsPerCity": {},
                "totalDays": 0, "orderChanged": true},
      "meetsConstraints": true,
      "violations": []
    }
  ],
  "recommendation": {"label": "顺序调整", "saving": 100.0,
                     "costSummary": "游玩顺序改变，需调整酒店与门票预订"}
}
```

**硬性口径**

- `totalPrice` = **各段最低价之和**，`priceMode="sum_of_leg_lowest"`。这是**参考价**，不是一张联程票的到手价，响应里必须带这个标记。
- `priceStrict`：要求同一渠道能覆盖全部段时的总价；无单一渠道覆盖全部段则为 `null`。
- `totalDurationMin` / `transferDurationMin` 只有在**所有相关段都拿到时刻**时才可给出；否则为 `null` 且 `durationKnown=false`（见 §7.6 的诚实性要求）。
- `nightsPerCity` 由各段日期差推出，用于顺序调整的约束校验。

**错误语义**：`InvalidArgument`（`options` 为空、超过 8 个、某 option 的 legs 为空、`baselineLabel` 找不到对应 option、日期格式错）；`NotFound`（城市解析不到）；`AllChannelsUnavailable`；某段无价 → 该 option `comparable=false`，并在 `coverage.legsWithoutPrice` 列出，**不**让整个调用失败。

---

### 4.6 `suggest_itinerary_variants` —— 生成候选行程并比价

**用途**：owner 需求 ② 里「微调行程」的那一半。给定行程骨架与约束，服务生成候选变体（加中转站 / 调整城市顺序 / 平移日期），逐个取价比价。

**入参**

```json
{
  "trip": {
    "cities": ["上海", "首尔", "釜山", "上海"],
    "dates":  ["2026-12-20", "2026-12-23", "2026-12-26"],
    "anchorLabel": "原方案"
  },
  "constraints": {
    "minSavingYuan": 100,
    "maxExtraDurationMin": 180,
    "minTransferMin": 90,
    "maxTransferMin": 300,
    "minStayHours": 12,
    "maxDateShiftDays": 3,
    "allowOrderChange": true,
    "allowExtraStopCity": true,
    "requireSameCountrySet": true,
    "keepFirstLastCity": true
  },
  "channels": ["fliggy_domestic", "qunar_lowprice", "qunar_list"],
  "maxCandidates": 6
}
```

**候选生成规则（服务端执行）**

1. **加中转站**：在相邻两段之间插入一个候选中转城市。候选中转城市来源：① 渠道返回的 `transferCity` 列表（国际明细渠道有，示例样本里 `transferCity` 含「运城-YCU」「昆明-KMG」「首尔-SEL」等）；② 候选城市 = 该航段两端城市之外、与航段同国家/同区域的可中转城市白名单（首批用内置白名单，来源与理由记在代码注释里）。
2. **调整城市顺序**：对中间城市做全排列，**首末城市固定**。**`cities` 指整条行程的城市序列（含首末两端）** —— 故 `cities.length ≤ 6` 时可排列的中间城市 ≤ 4、全排列 ≤ 24 个排列；**`cities.length > 6` 不报错，也不生成顺序调整候选**（加中转站、平移日期两类候选照常生成）。服务端按「与原顺序差异最小」排序后取前 N 个候选。
3. **平移日期**：整条行程整体前后平移 0..±`maxDateShiftDays` 天；**每城停留夜数保持不变**。

**返回**：结构同 4.5 的 `options[]`，额外给 `origin`（该候选由哪条规则生成：`add_transfer` / `reorder` / `date_shift`）与 `changeSummary`（人话描述，如「首尔→釜山 改为 釜山→首尔」）。候选按 `saving` 降序，`meetsConstraints=true` 的排在前面。

**错误语义**：`InvalidArgument`（`cities` 少于 2 个、`dates` 数量与 `cities` 不匹配、`maxCandidates` 超限）；`NotFound`；`AllChannelsUnavailable`。

---

### 4.7 `check_channel_health` —— 渠道健康自检

**用途**：降级可观测 + 验收/排障用（老大-测试会直接依赖它做矩阵测试）。

**入参**：`channels`（可选，默认全部）、`probe`（bool，默认 `false`；`true` 时发真实探测请求，`false` 时只读进程内状态）。

> **首批只做国内线（owner 2026-12-06 拍板）**：本工具的 `supportedChannels` **只列首批已实现直连的渠道** —— `qunar_lowprice` / `qunar_list` / `fliggy_domestic` 三个；**延后 / 二期渠道一律进 `deferredChannels` 并带原因**：`fliggy_intl_calendar`（国际线，owner 2026-12-06 拍板首批只做国内线，本期不实现）与 `fliggy_intl_detail`（需人机验证（x5），与 cookie 无关，走 sidecar，二期）。**`supportedChannels` / `deferredChannels` 两个字段本身、类型与结构不变**，只是取值随首批范围收窄而同步 —— **对外不再声称首批支持国际日期级比价**。显式点名 `fliggy_intl_calendar` **仍然合法**：此时 `channels` 里会如实报它的健康状态（**如实报缺席/不可用**，不进 `channelsFailed` 的对外承诺），但它**不在 `supportedChannels` 里**、在 `deferredChannels` 里。

**返回**

```json
{
  "channels": [
    {"channel": "qunar_lowprice", "status": "ok", "lastCheckedAt": "...", "lastError": null,
     "cooldownRemainingSec": 0, "consecutiveFailures": 0},
    {"channel": "qunar_list", "status": "credential_required",
     "credentialPresent": false, "credentialFingerprint": null, "credentialExpiresAt": null,
     "cooldownRemainingSec": 0, "lastError": null},
    {"channel": "fliggy_domestic", "status": "ok", "lastCheckedAt": "...", "lastError": null,
     "cooldownRemainingSec": 0, "consecutiveFailures": 0}
  ],
  "supportedChannels": ["qunar_lowprice", "qunar_list", "fliggy_domestic"],
  "deferredChannels": [
    {"channel": "fliggy_intl_calendar", "reason": "国际线，owner 2026-12-06 拍板首批只做国内线，本期不实现"},
    {"channel": "fliggy_intl_detail", "reason": "需人机验证（x5），与 cookie 无关，走 sidecar，二期"}
  ]
}
```

`status` 取值：`ok` / `rate_limited` / `unavailable` / `login_required` / `credential_required` / `credential_expired` / `challenge_required` / `no_data`。

**凭证字段（仅 B 类渠道有）**：`credentialPresent`（bool）、`credentialFingerprint`（sha256 前 8 位，**不得**是明文或其片段）、`credentialExpiresAt`（用户自填时才有；**默认 +24 小时**，服务端不探测）。这三个字段是**唯一**允许出现在响应里的凭证相关信息（硬约束 C-4）。`status=credential_required` 意味着「还没通过 CDP 登录过」，skill 可以据此提示用户一键登录（§4.8）。

---

### 4.8 `reauth_channel` —— 引导用户登录、刷新渠道凭证（v1.2 新增）

**用途**：替代「用户手贴 cookie」。skill 检测到鉴权渠道缺凭证或凭证失效时调用它，由服务拉起 CDP 浏览器让用户登录，抓取 cookie 存到仓库外的 `0600` 文件（§3.7）。

**入参**

| 参数 | 类型 | 必填 | 默认 | 说明 |
|---|---|---|---|---|
| `channel` | string | 是 | — | 首批只允许 `"qunar_list"`；传其他值返回 `InvalidArgument` |
| `expires_at` | string | 否 | `null` | 凭证过期时间（ISO8601）。不传则按**默认 +24 小时**记（Q9 结论：用户自填，服务端不探测） |
| `timeout_sec` | int | 否 | `300` | 等待用户完成登录的最长时间，超时按 `login_abandoned` 处理 |

**返回**（`data`）

```json
{
  "channel": "qunar_list",
  "credentialPresent": true,
  "credentialFingerprint": "a1b2c3d4",
  "credentialExpiresAt": "2026-12-06T10:00:00Z",
  "loggedInAt": "2026-12-05T10:00:00Z"
}
```

**输出硬约束**：**不得**回显 cookie、cookie 片段、请求头原文或浏览器上下文内容；只允许上表这五个字段。违反即违反 C-3 / C-4。

**错误语义**（四类分支与提示文案见 §3.7.3）

| errorType | 条件 |
|---|---|
| `browser_unavailable` | 本机无可用浏览器 / CDP 端口起不来 |
| `login_abandoned` | 用户放弃或超时（默认 5 分钟无活动） |
| `login_state_missing` | 登录完成但没取到**登录态标志** cookie（§3.7.2 第 6 步：8 条标志不齐 / 域不覆盖列表页 host） |
| `credential_store_unwritable` | 凭证文件写不进去（**不得**降级为明文环境变量） |
| `InvalidArgument` | `channel` 不在首批支持列表 |

**调用约定**

1. 这四类失败**全部是渠道级失败**：不得让整次比价失败；其他渠道报价照常返回（`ok=true`）。
2. 成功后，skill 对该渠道**重试一次**；重试成功则该渠道自动参与本次与后续比价。
3. 本工具**不接受** cookie / token 等凭证参数（与 §4.1 一致）。

> **第 1 条的 v1.10 澄清（不动版本号，2026-12-06；PM 裁定 ①）**：第 1 条那句「这四类失败**全部是渠道级失败**……（`ok=true`）」说的是**比价场景** —— 同一批失败在比价结果里是**渠道级**失败（`ok=true`、失败渠道进 `coverage.channelsFailed[]`、其余渠道报价照常返回）。但 **`reauth_channel` 这一个工具的调用本身**按 PM 裁定 ① 走**工具级**失败：`ok=false`、失败体**带 `data` 且只装 `coverage`**（`data.coverage.channelsFailed[]` 记失败渠道与原因，原因写在该条目的 `reason` 字段）；`InvalidArgument` 仍不带 `data`。**比价场景的口径不变**（`ok=true`、渠道级失败）—— 两条不要混。

---

## 5. 行程建议口径：「更划算」怎么定义

这一节是 skill 与 Go 服务共同的判定依据。**Go 给指标和判定，skill 给措辞。**

### 5.1 度量指标

| 指标 | 定义 | 数据来源 |
|---|---|---|
| `totalPrice` | 全部段成人总价（元）；**含税口径由各段的 `priceBasis` 声明**，行程建议不替各段断言口径 | 各段各渠道最低价之和 |
| `saving` | `baseline.totalPrice - option.totalPrice` | — |
| `totalDurationMin` | 门到门总时长（分钟） | 需各段有起降时刻 |
| `extraDurationMin` | `option.totalDurationMin - baseline.totalDurationMin` | — |
| `transferDurationMin` | 中转时长 = 上一段落地 → 下一段起飞 | 需相邻两段都有时刻 |
| `stopCount` / `transferCities` | 中转次数 / 中转城市 | 渠道明细或候选生成记录 |
| `nightsPerCity` | 每城停留夜数（段间日期差） | 行程日期 |
| `totalDays` | 行程总天数 | 行程日期 |
| `orderChanged` | 城市访问顺序是否变化 | 候选生成记录 |

### 5.2 采纳规则（阈值表）

一个候选方案相对基准方案要**同时**满足下列全部条件，才进入「推荐」列表；否则降级为「仅供了解」。

| 规则 ID | 默认阈值 | 判定 | 不满足的后果 |
|---|---|---|---|
| R-1 省够钱 | `minSavingYuan = 100` | `saving >= 100` | 降级为「仅供了解」 |
| R-2 换得起时间 | `maxExtraDurationMin = 180` | `extraDurationMin <= 180`（约 3 小时） | 降级 |
| R-3 中转不能太赶 | `minTransferMin = 90` | 每次中转 ≥ 90 分钟 | 降级 |
| R-4 中转不能太久 | `maxTransferMin = 300` | 每次中转 ≤ 300 分钟 | 降级 |
| R-5 停留不缩水 | `minStayHours = 12` | 每城停留 ≥ 12 小时（过境不过夜） | 降级 |
| R-6 总天数不减 | 硬约束 | `option.totalDays >= baseline.totalDays` | 降级 |
| R-7 国家集合不变 | `requireSameCountrySet = true` | 不得引入/删除国家 | 降级 |
| R-8 首末城市固定 | `keepFirstLastCity = true` | 起点与终点不变 | 降级 |
| R-9 日期平移上限 | `maxDateShiftDays = 3`（绝对上限 7） | 平移天数在范围内 | 降级 |
| R-10 时长代价可核验 | 硬约束 | `durationKnown = true`（即拿到了真实时刻） | **不自动采纳**，转为「待你确认」 |

阈值全部可被 skill 按用户偏好覆盖（用户说「多花两小时没关系」→ `maxExtraDurationMin=120`；用户说「至少省 500 才值得」→ `minSavingYuan=500`）。**默认值按 owner 给的两个示例校准**：示例②省 100 元，刚好等于 `minSavingYuan=100` 的阈值，按「≥ 判定」成立。

> **Q6 已定（owner 2026-12-05）**：默认门槛 = **省 ≥ 100 元、多花 ≤ 180 分钟**，**写成默认值 + 可覆盖**，不是写死；skill 按用户偏好调整，实际使用仍要与用户确认（§5.5 的输出里要写清本次用的阈值）。

> **R-5 的判定口径（v1.8 澄清）**：R-5 一律按**夜数**判定 —— 本层只有日期粒度、拿不到起降时刻，小时口径判不了（§7.6）；`minStayHours` 按 **1 夜 = 24 小时**向上取整折算成夜数（`minStayHours = 12` ⇒ 至少 **1 夜**），判定依据是 `nightsPerCity`（段间日期差，§5.1）。**过境不过夜（0 夜）不适用 R-5**（基准与候选都是 0 夜时）；每城停留夜数**不得少于基准方案**（顺序调整时须与基准逐一相等，§5.3）。

判定结果以 `meetsConstraints`（bool）+ `violations[]`（如 `["R-2: extraDurationMin=240 > 180"]`）返回，skill 只做展示与措辞。

### 5.3 顺序调整的额外约束

顺序调整除了 §5.2 的通用规则，还必须满足：

- 只调整**中间城市**的顺序，首末城市固定（R-8）。
- 每座城市的停留夜数**逐一不变**（`nightsPerCity` 逐项相等），否则等于偷偷砍了游玩时间 → 违反 R-5/R-6。
- 调整后每一段仍然存在对应航班；某段在调整后无可用航班 → 该候选直接淘汰，不作为「缺价」候选展示。
- **签证/入境影响必须提示**：若新顺序导致某城市的到达日期跨越了免签/落地签窗口（例如原本 12-23 到首尔、12-26 离开，调整后变成 12-20 到首尔、12-26 离开而实际停留 6 晚仍在窗口内），或新增中转城市需要另办签证 → 该候选标 `needsUserConfirm=true`，并在 `changeSummary` 里写清原因，**不自动推荐**。
- 输出里必须提醒「游玩顺序变了，酒店与门票预订要跟着改」——这是顺序调整的真实成本，不能省。

### 5.4 加中转站的额外约束

- 新增中转城市必须是**合理的地理中转点**：与航段两端同国家或同一大区，且不改变最终目的地。
- 中转时长落在 [90, 300] 分钟区间内（R-3/R-4），太赶或太长都不采纳。
- 若新增中转城市需要**新增签证/过境许可** → 标 `needsUserConfirm=true`，不自动推荐。
- 中转方案的总时长增量计入 `extraDurationMin`（R-2）。

### 5.5 输出格式（skill 面向用户的固定结构）

```
【结论】推荐「方案B」：总价 4,100 元，比原方案省 100 元。
代价：游玩顺序由「上海→首尔→釜山→上海」改为「上海→釜山→首尔→上海」，
     需调整酒店与门票预订；总时长与中转次数不变。

【对比表】
| 方案   | 总价   | 与基准差 | 总时长 | 与基准差 | 中转 | 城市顺序              | 日期     |
|--------|--------|----------|--------|----------|------|-----------------------|----------|
| 原方案 | 4,200  | —        | 24h00  | —        | 2 次 | 上海→首尔→釜山→上海  | 12/20 起 |
| 方案B  | 4,100  | -100     | 24h00  | 0        | 2 次 | 上海→釜山→首尔→上海  | 12/20 起 |

【代价说明】
- 方案B：省 100 元；游玩顺序改变，需重订酒店/门票；其余无代价。

【不确定性】
- 价格来自 2026-12-05 10:12 的查询报价，不保证可出票，实际以出票页为准。
- 去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高。
- 12-22 当天未覆盖（国际日历限流），不代表当天没有更低价。
```

> **示例中的「国际日历限流」是国际线延后时的预置口径，首批只做国内线、不触发**（owner 2026-12-06 拍板）：国际日历该渠道自 v1.10 起延后、不在首批；首批默认渠道（去哪儿低价 / 去哪儿列表 / 飞猪国内）自身的限流按 §7.1「渠道被限流」行的通用话术处理。**本示例与逐字话术取值一字未改。**

硬性要求：
- 推荐列表里**不允许**出现 `meetsConstraints=false` 的方案（它们可以出现在「其他可选」区，且必须写明差在哪条规则）。
- 没有任何方案满足约束时，输出「按你的约束（≥ 省 100 元、总时长不超过 +3 小时），现有渠道里没有更划算的方案」，并给出**最接近**的一个方案及其差距，**不硬凑建议**。
- 不确定性段落必填，即使没有异常也要写明价格时效。

#### 国际线这一档（v1.2 新增，owner 拍板）

> **本条为国际线延后时的预置口径，首批只做国内线、不触发**（owner 2026-12-06 拍板「首批收敛为只做国内线」；`fliggy_intl_calendar` 国际日历与国际明细**均不在首批**）。**这一节的内容一律保留**，二期接通国际线时直接沿用，**不得因为首批不做国际线就删掉这些判定口径**。

**首批国际线只有日期级能力**：无起降时刻、无航段明细，只能做**日期级比价**（哪一天更便宜）。因此：

| 项 | 国内线 | 国际线（首批） |
|---|---|---|
| 数据粒度 | 明细级（航班号/时刻/中转城市） | **日期级**（仅日期 + 当日最低价） |
| `durationKnown` | `true`（能拿到时刻） | **`false`**（无起降时刻） |
| R-10 时长代价可核验 | ✅ 通过 | ❌ **不通过** |
| 建议是否自动采纳 | ✅ 可自动采纳 | ❌ **一律「待你确认」，不自动采纳** |
| 加中转站类建议 | 按 R-1..R-10 判定 | **首批（拿不到真实时刻、`durationKnown == false`）只能给「待你确认」**——**owner 示例①「加中转站省 500 元」在首批国际线上即属此类** |
| 调顺序类建议 | 按 R-1..R-10 判定，可自动采纳（owner 示例②） | **首批（拿不到真实时刻、`durationKnown == false`）同样只能给「待你确认」** |

> **owner 2026-12-05 拍板（档位判定的唯一依据）**：档位由工具返回的 **`durationKnown`** 决定，**不查城市属国**。**首批**国际线拿不到真实时刻（`durationKnown == false`）→ R-10 不满足 → 一律「待你确认」；**拿到真实时刻后按同一条门槛判定、可自动采纳**（与国内线一致，**无额外金额门槛**）。

**国际线的提示模板（skill 直接用，措辞照抄）**

| 情形 | 提示文案 |
|---|---|
| 国际线有更便宜日期 | 「12-22 的最低价比你原定日期便宜 180 元（约 1,900 元）。国际线目前只能按日期比价，具体航班与时刻要出票页确认。」 |
| 国际线候选建议（加中转/调顺序） | 「按当前渠道，这个方案理论上能省 500 元，但国际线暂时拿不到起降时刻、没法核对多花的时长，**建议你确认后再定**。」 |
| 国际线只有日期级数据 | 「国际线目前是日期级比价：能看到哪天更便宜，看不到具体航班与时刻。」 |

**硬性要求**：**首批**国际线（拿不到真实时刻、`durationKnown == false`）**不得**输出「省 X 元、多花 Y 分钟」这类**含时长代价**的断言（因为没有时刻可核验）；只允许输出金额差 + 「待你确认」。**拿到真实时刻后该限制解除**，按同一条门槛判定（见上方的拍板注）。

### 5.6 owner 两个示例的判定过程（照此实现与验收）

> **示例编号口径（两份文档统一，按此理解）**：owner 的**示例①/② 指建议类型**——**① = 加中转站类**、**② = 调顺序类**，可以套在**国内线或国际线**上；同一形态的建议落到哪一档，由工具返回的 **`durationKnown`** 决定（**不查城市属国**），不按示例编号本身决定。下面两张判定表按**能拿到时刻**的情形逐项判定；国际线的情况见各示例下的「国际线例外 / 档位说明」与 §5.5。

**示例 ①　加中转站**

| 项 | 原方案 | 候选 | 差值 | 规则 | 判定 |
|---|---|---|---|---|---|
| 总价 | 1,800 | 1,300 | −500 | R-1（≥100） | ✅ |
| 总时长 | 600 分 | 780 分 | +180 分 | R-2（≤180） | ✅（恰好等于上限） |
| 中转时长 | — | 180 分 | — | R-3/R-4（[90,300]） | ✅ |
| 城市集合 | 同 | 同 | — | R-7 | ✅ |
| — | — | — | — | R-10（时长已核验） | ✅ |

→ `meetsConstraints=true`，`saving=500`，`extraDurationMin=180`。**注意：R-2 是「≤180」，+180 恰好通过；若实现写成 `<180` 就会误判——这是必须写进验收的边界值。**

> **国际线例外（owner 2026-12-05 拍板）**：本例「加中转站省 500 元」在**国际线**上只给「**待你确认**」建议、**不自动采纳**——首批国际线只有日期级比价，**无起降时刻**，`durationKnown=false` → R-10 不满足（§5.5 国际线档位）。国内线按上表判定，自动采纳。**拿到真实时刻后国际线按同一条门槛判定、可自动采纳**（无额外金额门槛）。**（本条为国际线延后时的预置口径，首批只做国内线、不触发。）**

**示例 ②　调整城市顺序**

| 项 | 原方案 | 候选 | 差值 | 规则 | 判定 |
|---|---|---|---|---|---|
| 总价 | 4,200 | 4,100 | −100 | R-1（≥100，恰好等于阈值） | ✅ |
| 停留夜数 | 首尔 3 / 釜山 3 | 首尔 3 / 釜山 3 | 0 | R-5/R-6 | ✅ |
| 首末城市 | 上海 → 上海 | 上海 → 上海 | — | R-8 | ✅ |
| 国家集合 | 相同 | 相同 | — | R-7 | ✅ |
| 时长 | — | — | 0 | R-10 | ✅ |

→ `meetsConstraints=true`，`saving=100`，`orderChanged=true`，输出必须含「游玩顺序改变，需调整酒店与门票预订。」

> **档位说明（owner 原话：示例②「在国内线上可自动采纳」）**：调顺序类建议在**能拿到时刻的线路上（国内线）**自动采纳，按上表判定。**上海-首尔-釜山-上海 本身属国际线**，按首批国际线档位（只有日期级比价、无时刻）只能给「待你确认」、不自动采纳——这与 owner「国际线首批只做日期级比价」是一条线上的两半。**owner 已拍板（2026-12-05）**：国际线**拿到真实时刻后**，调顺序类建议按门槛**自动采纳**（与国内线一致，无额外金额门槛）；首批国际线只有日期级比价、拿不到时刻，仍只给「待你确认」。判定依据是 `durationKnown`，不查城市属国。本版按「档位判定」落地。**（本条为国际线延后时的预置口径，首批只做国内线、不触发。）**

---

## 6. 无明确日期时的策略

### 6.1 窗口规则

| 用户给的信息 | 锚点 | 窗口 |
|---|---|---|
| 完全没给日期 | 今天 + 14 天 | 锚点 ±3 天（7 天） |
| 给了大致时段（「12 月下旬」「下个月」） | 该时段中点 | 锚点 ±3 天 |
| 给了具体周（「那个周末」） | 该周末首日 | 周五 ~ 周日 + 前后各 2 天 |
| 给了具体日期 | 该日期 | 该日期 ±3 天（默认），用户可要求只查当天 |

- 默认窗口宽度 **7 天**（±3 天）。硬上限 31 天（与 `search_cheapest_dates.days` 一致）。
- 锚点 +14 天的理由：给用户留出规划时间，同时保证查到的价格落在「还来得及买」的区间。

### 6.2 试算方式

1. 一次 `search_cheapest_dates(dep, arr, startDate=锚点-3, days=7)` 拿整条曲线——去哪儿批量上限 25 条 flightCode，7 天一次批量够用；飞猪国际日历一次就返回未来 7 天（**该渠道自 v1.10 起延后、不在首批**）。
2. 候选日期排序：按 `totalPrice` 升序，**取前 2 个**（最便宜 + 次优）。
3. 对前 2 个候选日期，再跑一次多渠道明细查询，确认有具体航班、拿到时刻与舱位。
4. 若该日期用户还没定行程意图（如「还没决定去几天」），再用 `suggest_itinerary_variants` 在该日期附近试算行程微调。

### 6.3 不确定性交代（必做）

- **列出实际试算了哪几天**（全部 7 天，含未覆盖的）。
- **未覆盖 ≠ 无低价**：因限流或无数据没查到的日期，必须在输出里显式写「12-22 未覆盖（国际日历限流）」，不能省略。**（该字面话术里的「国际日历」是国际线延后时的预置口径，首批只做国内线、不触发；国际日历该渠道自 v1.10 起延后、不在首批。**话术取值一字未改**。）**
- **价格时效**：标注观测时间；提示「起飞前 21 天以上通常已进入价格低位区间，临近起飞（<7 天）价格大概率上涨。」
- **给两个日期**：最便宜 + 次优，避免用户被绑在唯一便宜日（那天可能没票）。
- **价格波动带**：同一航线同一日期多次查询波动在 ±10% 量级，建议文案用「约 X 元」而非「X 元」。

---

## 7. 边界与降级

### 7.1 降级矩阵

| 情形 | `ok` | `errorType` | coverage 集合 | 数据 | 用户可见提示 |
|---|---|---|---|---|---|
| 渠道网络异常 / 5xx / 超时 | 其他渠道成功则 `true` | `ChannelUnavailable` | 进 `channelsFailed` | 其余渠道结果照常 | 「XX 渠道本次没参与比价」 |
| 渠道被限流（国际日历令牌桶；**HTTP 429 也归本行**） | 同上 | `RateLimited` + `retryAfterSec≈300` | 进 `channelsFailed` | 用 ≤6h 缓存；无缓存则该渠道缺席 | 「XX 渠道被限流，约 5 分钟后可重试」 |
| HTTP 401 / 407 | 同上（`true`） | `CredentialExpired` | 进 `channelsFailed` | 该渠道缺席，其余渠道照常 | 「XX 渠道登录态已失效，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」 |
| HTTP 403 | 同上（`true`） | `ChallengeRequired`（风控） | 进 `channelsFailed` | 该渠道缺席，其余渠道照常 | 「XX 渠道触发风控，本次未取到」 |
| 其余 4xx（含 404） | 同上（`true`） | `ChannelUnavailable` | 进 `channelsFailed` | 该渠道缺席，其余渠道照常 | 「XX 渠道本次没参与比价」 |
| 需要人工登录（自动化登录不可得，本服务不代为登录） | 同上 | `LoginRequired` | 进 `channelsFailed` | 该渠道缺席 | 「需人工登录一次（首次）」 |
| 人机验证（国际 poller） | 同上 | `ChallengeRequired` | 进 `channelsFailed` | 该渠道缺席 | 「XX 渠道触发风控，本次未取到」 |
| 鉴权渠道**缺凭证**（`qunar_list` 尚未登录过） | 同上（`true`） | `CredentialRequired`（诊断用） | **进 `channelsSkipped`**（`reason="no_credential"`），**不进 channelsFailed** | 该渠道缺席，**不算错误**；其余渠道照常比价排序 | 「本次比价未包含去哪儿列表渠道——登录一次就能补上完整航班明细。」 |
| 鉴权渠道**凭证失效**（上游 `code=8` 或返回登录页 HTML） | 同上 | `CredentialExpired` | 进 `channelsFailed` | 该渠道缺席 | 「去哪儿列表渠道的登录态已失效，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」 |
| 鉴权渠道**凭证格式非法**（本地判定，不触网） | 同上（`true`） | `CredentialExpired`（诊断用） | **进 `channelsSkipped`**（`reason="malformed_credential"`），**不进 channelsFailed** | 该渠道缺席，**不算错误**；其余渠道照常比价排序 | 「去哪儿列表渠道的凭证格式异常，重新登录一次就能恢复；本次比价仍基于其他渠道完成。」 |
| **CDP 登录：浏览器起不来** | 同上 | `browser_unavailable` | 进 `channelsFailed` | 该渠道缺席 | 「没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。」 |
| **CDP 登录：用户中途放弃/超时** | 同上 | `login_abandoned` | 进 `channelsFailed` | 该渠道缺席 | 「去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。」 |
| **CDP 登录：登录后仍无登录态**（缺登录态标志） | 同上 | `login_state_missing` | 进 `channelsFailed` | 该渠道缺席 | 「去哪儿登录看起来成功了，但没拿到登录态（缺登录态标志），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。」 |
| **CDP 登录：凭证目录不可写** | 同上 | `credential_store_unwritable` | 进 `channelsFailed` | 该渠道缺席 | 「登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。」 |
| 鉴权渠道**签名校验失败**（上游 `code=-1`/`1999`） | 同上 | `ChannelUnavailable`（细分 `signature_failed`） | 进 `channelsFailed` | 该渠道缺席，**不得**记为无数据 | 「去哪儿列表渠道返回异常（签名校验未通过），这不是『查不到价』」 |
| 鉴权渠道**侧车不可用**（未就绪 / 启动失败 / 超时） | 同上 | `ChannelUnavailable` | 进 `channelsFailed` | 该渠道缺席 | 「去哪儿列表渠道暂时不可用（浏览器侧车未就绪）」 |
| **国际线只有日期级数据**（首批；**该渠道自 v1.10 起延后、不在首批，本条为国际线延后时的预置口径、首批只做国内线、不触发**） | `true` | 无 | 无 | `totalDurationMin=null`、`durationKnown=false` | 「国际线目前是日期级比价：能看到哪天更便宜，看不到具体航班与时刻。」 |
| 渠道正常但无报价 | `true` | 无 | 空 = 无失败/跳过条目（该渠道仍记 `channelsQueried` + `channelsSucceeded`） | `dataEmpty=true`，`quotes=[]` | 「该航线暂无可查报价」——**不是错误** |
| 全部渠道失败 | `false` | `AllChannelsUnavailable` | 全部 | 空 | 「所有渠道都没取到数据，请稍后重试」 |
| 全部渠道无数据 | `true` | 无 | 空 = 无失败/跳过条目（`channelsFailed` / `channelsSkipped` 均无条目；本次查询并成功的渠道仍记 `channelsQueried` + `channelsSucceeded`） | `dataEmpty=true` | 「查不到该航线/日期的价格」 |
| 参数非法 | `false` | `InvalidArgument` | — | 空 | 直接回显 `error` |
| 整体超时（工具级 15 秒墙钟耗尽，**未取得任何渠道结论**：既无成功结论、也无失败结论） | `false` | `Timeout` | **被整体预算掐断的渠道进 `channelsFailed`**（它们「未完成」：尝试过但没给出结论）；其余集合无条目时是 `[]` | 空 | 「查询超时，请稍后重试」 |

> **风控优先（errorType 归属，v1.4 补）**：`code=7` / `bstatus.code=10004` / 滑块 / x5 → **`ChallengeRequired`**（等风控，**不该**让用户去换 cookie）；**只有** `code=8` 或返回登录页 HTML → **`CredentialExpired`**。上游同时给出风控信号与失效信号时**风控优先**——与 §3.7.2 判定表、AC-5.7 / AC-5.8 / AC-13.11 一致（这三条不改）。

> **超时口径（v1.7 收口；v1.9 澄清补「结论数」判据与 coverage 内容）**：**渠道级任何超时**（单次请求超时、该渠道重试+退避超过自身预算）→ `ChannelUnavailable`（渠道级、其余渠道照常、整体 `ok=true`）；**`Timeout` 只用于整体级**——工具级 15 秒墙钟耗尽且**未取得任何渠道结论**（既无成功结论、也无失败结论）时（`ok=false`）。**被整体预算掐断的渠道属「未完成」**：它尝试过、但没给出结论 ⇒ 仍按渠道级失败进 `coverage.channelsFailed`（边界清单第 26 行注），**不计入结论数**；所以上表「整体超时」行的 coverage **不是字面的「四集合全空」**，而是「被掐断的渠道进 `channelsFailed`、其余集合无条目时为 `[]`」（不变式①仍成立：掐断的渠道同时在 `channelsQueried` 与 `channelsFailed`）。
>
> **超时三条并列（v1.9 澄清）**：**无任何渠道结论** ⇒ `Timeout`（`ok=false`）；**有失败结论、无成功结论** ⇒ `AllChannelsUnavailable`（`ok=false`，coverage 如实列出失败渠道）；**有成功结论** ⇒ `ok=true` 返回部分结果（**不得**用 `Timeout` 覆盖已有结果）。三者互斥，判据是**结论数**而不是**尝试数**（被掐断的渠道计入尝试数、不计入结论数）。

> **403 一律判风控**（状态码即判据，不看响应体）；上游若以 403 返回非风控的普通拒绝，本服务仍按风控呈现——该渠道进 `channelsFailed`、其余渠道照常、整体 `ok=true`，不影响比价结果。

### 7.2 重试策略

| 情形 | 是否重试 | 策略 |
|---|---|---|
| 网络超时 / 5xx | 重试 | 指数退避，最多 2 次（1s、3s），仅该渠道内重试 |
| 4xx | 不重试 | 立刻标记失败 |
| 限流 | **不重试** | 返回 `RateLimited` + `retryAfterSec`；不得密集重试加剧限流 |
| 人机验证 | 不重试 | 交 sidecar；sidecar 不可用则跳过该渠道 |
| 凭证类错误（缺凭证 / 凭证失效 / 凭证格式错） | **不重试** | 该渠道跳过；提示用户重新登录（`reauth_channel`）。重试只会继续打上游并可能触发更多风控 |
| **CDP 登录失败**（`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`） | **不重试** | 该渠道跳过；其余渠道照常返回。skill 可询问用户是否再试一次，**不得**在同一次调用里反复拉起浏览器 |
| 签名校验失败（`code=-1`） | 不重试 | 渠道跳过；不得当作「无数据」 |
| 无数据 | 不重试 | 判定为无数据 |

**重登后的唯一一次重试（v1.2）**：凭证失效 → skill 引导用户走 `reauth_channel` → 登录成功 → 对该渠道**重试一次**；重试仍失败就按上表降级，**不再自动重复**（避免反复拉起浏览器与反复打上游）。

**总等待上限**：任一工具的整体墙钟时间不超过 15 秒；国际日历最多等 1 次退避重试（≤300 秒仅在用户显式要求「等待」时启用，默认超时即返回 `RateLimited`）。**不得**因为配额而无限等待。**（国际日历该渠道自 v1.10 起延后、不在首批；本条为其配额等待上限的预置口径，首批只做国内线、不触发。）**

### 7.3 渠道内串行、渠道间并发

国际日历配额按「每航线每 5 分钟 1 次」计，**同一渠道的请求必须串行**；不同渠道之间可并发。渠道内串行队列需带 `retryAfterSec` 冷却。**（国际日历该渠道自 v1.10 起延后、不在首批；本条为其配额口径的预置口径，首批只做国内线、不触发；「同一渠道串行、渠道间并发」这条规则本身对首批渠道同样适用。）**

### 7.4 缓存降级

缓存命中必须回填 `stale=true` + `observedAt`。若某渠道全部来自缓存，在 `coverage` 里标 `staleChannels[]`，skill 输出里要写「XX 渠道用的是 X 分钟前的缓存价。」

### 7.5 跨渠道比价的诚实性要求

- 去哪儿低价库**不覆盖大兴/浦东/天府** → `coverage.partial=true` + `coverage.note` **逐字承载**「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」（**无覆盖缺口时为空字符串**）；**同一句在 `data.notes[]` 同步双写**（§3.4 / §4.1）。
- 任何渠道的报价都是**查询时刻的报价，不保证可出票** → 所有响应固定带这条 note。
- 排序第一不等于「一定能买到」→ skill 输出必须同时给出报价渠道，让用户知道去哪买。
- **渠道缺席 ≠ 没有低价**：本次实际参与的渠道集合必须如实出现在 `coverage` 与 skill 输出里（「本次比价基于 N 个渠道」）。**这句是 skill 输出层的逐字话术（§5.5 / 规格 §6.2），不是 MCP 字段的取值** —— skill 从 `coverage.channelsSucceeded` 自算 N；**`coverage.note` 不承载它**（§3.4 / §4.1）。
- **登录态渠道的账号级优惠已核对（2026-12-11 销账 F3）**：**未观察到账号级优惠** —— 同航线同日期的登录态 / 匿名态列表价对照实测（两侧均经生产解析器）**最低价逐字相等**、`priceSource` **同源**、差值方向**双向**、双方各自独有的航班**互有更低**；且**同时点实测匿名请求返回 `code=8`（上游要求登录）** ⇒ **匿名列表价在当前上游策略下不存在**（口径 = 「未观察到」，对照只覆盖 1 条航线 1 个日期，**不支撑「全站无优惠」的强断言**）。⇒ **该渠道的税口径仍为 `tax_excluded`（2026-12-07 V2′）**、**`comparable` 恒 `false`**（公式只认 `tax_included`），**口径说明写在固定 `note` 里**（「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」，见 §3.2 固定文案），skill 输出需带这一句；在 §3.6.6 验证通过前，不得把它当作「全网最低价」的证据。
- **`comparable=false` 的报价不得参与 cheapest 结论**（v1.3 口径收紧；**v1.18 改了判据**）：**粒度**为 `route_min`（或口径未确证 `tax_unknown`）的报价照常列出并按 `totalPrice` 升序，但**不得**被表述成「最便宜」，也**不得**出现在「A 比 B 便宜 X 元」的跨渠道断言里；此时输出必须带上该报价的 `note`（§3.2 四条规则）。**`comparable == true` 的报价之间必须同 `kind`**（`route_min` 与 `flight_detail` 不得混进同一个「最便宜」结论，AC-2.10）。**⚠️ v1.18 另加一条**：**跨渠道断言还必须同 `priceBasis`** —— 不同税口径的报价不得放进同一个「最便宜」结论（AC-2.16）。
- **国际线只有日期级数据**（v1.2，**首批**）：不得输出含时长的跨方案断言；候选一律「待你确认」（§5.5 国际线档位）。**拿到真实时刻后本条不适用**，按同一条门槛判定（见 §5.5 拍板注）。**（本条为国际线延后时的预置口径，首批只做国内线、不触发。）**

### 7.6 时长数据缺失（重要边界）

**A 类三个渠道里，只有 `fliggy_domestic` 有起降时刻。** `qunar_lowprice` 只有价格；`fliggy_intl_calendar`（**延后，不在首批**）只有日期粒度价格。**B 类 `qunar_list` 启用后是国内线第二个明细渠道**（同样有起降时刻与经停信息），因此国内线的时长类判断在 B 类可用时多一个交叉校验来源；国际线仍无明细（`fliggy_intl_detail` 属 C 类，二期）。

> **本节是国际线延后时的预置口径，首批只做国内线、不触发**（owner 2026-12-06 拍板）。国际线的时长类口径**一律保留**，二期接通时直接沿用。

因此：

- **国际线**在首批**拿不到真实中转时长**，`totalDurationMin` 只能为 `null`，`durationKnown=false`。
- **owner 2026-12-05 拍板**：国际线首批**只做日期级比价**；档位判定与提示模板见 §5.5「国际线这一档」。
- 按 R-10，**国际线的行程变体首批不能自动采纳**，只能作为「待你确认」提示。
- 首批**国内航线**可以完整验证 owner 的示例 ①（中转时长权衡）。
- 国际线要支持示例 ①，需要 `fliggy_intl_detail`（sidecar）。**建议研发把 `scripts/x5/poller_resps.jsonl` 里的真实响应固化为 fixture**，用它验证国际明细的解析、字段口径（含 `adultPrice` 单位为分、`transferCity` 列表解析）与时长口径逻辑，不依赖实时过风控。实时抓取放到二期。
- 若确实需要给国际线一个估算时长，必须用 `durationEstimated=true` 标记，并假设中转最短衔接时间，skill 必须向用户明说「中转时长为估算，未从实时时刻表核验」。
- **时长「未知」一律出 `null`，不写 0；且判「未知」只认 `durationKnown`，不认「数值是不是 0」**：拿不到真实时刻的字段（`totalDurationMin` / `transferDurationMin` / `segments[].durationMin`，见 §3.2、§4.5）出 `null`；**已知 0 是合法值** —— 例如 §4.5 的 `delta.durationMin: 0` 表示「调顺序不增加总时长」，**不得**被当成「未知」改写成 `null`，也不得用「值是不是 0」反推未知。
- **行程方案（option）的逐段时长不在对外字段里**：option 的 leg 只有出发/到达/日期与该段的 `totalPrice` / `quote` / `priced`（§4.5），**不带时长字段**；option 级的时长只用 `totalDurationMin` / `transferDurationMin` / `durationKnown`（§4.5、§5.1）。**对外响应不得在 option 的 leg 上另加 `durationMin`** —— 逐航段的时长已由报价的 `segments[].durationMin` 表达（§3.2），且只在明细级报价（`detailLevel=list`）时才有。

---

## 8. 七个产品决策：结论与理由

### 决策 ①　多渠道首批范围（v1.1 修订）

**结论（2026-12-06 修订）**：首批只做国内线 = A 类两个（`fliggy_domestic` + `qunar_lowprice`，默认全开）**+ B 类一个**（`qunar_list`，**凭证就绪即启用**）。`fliggy_intl_calendar`（国际日历，owner 2026-12-06 拍板**延后，不在首批**）与 `fliggy_intl_detail`（仍为二期）**都不在首批**。

**理由**

1. A 类三个满足「免签名 + 无需登录态 + 无人值守可跑」三条准入线，服务端无人值守时不会卡在人工环节上。
2. `qunar_lowprice` 与 `fliggy_domestic` 互补且互为校验：一个是跨渠道聚合最低价（**票面价口径，不含机建与燃油**、但无明细、机场覆盖不全），一个是单渠道完整明细（无限流）。两者能放一起排序，正好覆盖 owner 需求 ①。
3. `fliggy_intl_calendar` 是目前唯一免人机验证的国际线数据源，能拿到票面+税拆分和日期粒度，足以支撑国际线的「换个日期更便宜」（**该渠道 owner 2026-12-06 拍板延后、不在首批**；本条理由保留，二期接通时沿用）。
4. **（v1.1 修订）owner 已决定：需要鉴权的接口纳入范围，最终用户可配合提供 cookie。** 因此 `qunar_list` 不再以「需要人工登录」为由排除——它补的是明细级数据与新机场覆盖（详见 §3.6.2），代价是凭证依赖与更高的失效概率，用「凭证就绪即启用 + 渠道级降级」消化。
5. `fliggy_intl_detail` 需要过阿里 x5 人机验证、连续请求触发风控，「间歇性可用」等于不可用；且实测**给 cookie 也没用**（与请求方式、指纹、参数完整性、Cookie 均无关），因此它不属于鉴权类，不在本次决定范围内，仍为二期 sidecar。
6. 反过来看，`fliggy_intl_detail` 不进首批**不影响** owner 的两个示例在**国内航线**上的验收；国际线的时长类建议本来就受 §7.6 约束。

**代价与对冲**：国际线首批没有航班明细、没有中转时长（fixture 回放对冲，§7.6）；B 类渠道带来凭证运维与失效提示成本（§3.6.4、§3.6.5），由「渠道级降级 + 不阻塞整体」消化。

### 决策 ②　飞猪国际线的浏览器挑战路线怎么收口

**结论：Go 不重写。需要浏览器的渠道一律走 Node/Playwright sidecar；Go 通过一个窄接口调用 sidecar，sidecar 不可用时该渠道直接跳过。首批 sidecar 只做「解析契约 + fixture 回放」，实时抓取按开关默认关闭。**

**理由**

1. x5 滑块验证是对浏览器行为的检测，在 Go 里重写一套指纹只会陷入长期对抗，且平台一改就全废。
2. 把浏览器依赖隔离在 sidecar 里，Go 主服务保持单一二进制、纯标准库依赖，易测、易跑。
3. sidecar 不可用时**降级而非失败**：正好对上 §7.1「部分渠道失败不影响整体」。
4. 默认关闭实时抓取，是因为它「间歇性可用」——一个时好时坏的数据源，如果默认开启，会让用户拿到半真半假的比价结果，比没有更糟。

**契约要求（给研发）**

- sidecar 对 Go 暴露一个窄接口：入参 = 城市码对 + 日期 + 舱位；出参 = 归一化后的国际 Quote 列表（含 `segments`、`transferCities`、`adultPrice/adultTax` 已换算成元）。
- sidecar 超时上限 20 秒；超时应返回 `ChallengeRequired`，Go 侧不得重试。
- 报价写入 Go 侧缓存（TTL 6 小时），侧车不持有状态。
- 实时抓取开关用环境变量控制，默认 `off`，测试里用 fixture。

### 决策 ③　flight-mcp 要不要建 GitHub 远端

**结论：先只做本地仓库，不建远端。**

**理由**

1. 项目仍在物料迁移阶段（`v1.15.1`，Go 代码还没写），远端此时只带来仓库归属、可见性、凭证管理这些还没想清楚的问题。
2. 本地 git 仓库已经能提供版本管理、diff、回滚，建远端的边际价值在有可交付产物之后才体现。
3. 远端是**可后补**的：本地历史完整保留，等价于「随时能推」，不构成任何阻塞。把决策推迟到现在，代价是零。
4. 仓库里现在有从 resource-share 迁移来的抓包素材（`scripts/x5/` 下有脱敏后的响应样本）。将来真要建远端时，建议**私有仓库**，并维持现有脱敏约定；这属于建远端那天的动作，现在不必为此拖住开发。

**什么时候该建（触发条件，供 owner 参考）**：① 首个可运行的 MCP 服务 + README + 验收用例齐备；② 需要多人协作或持续集成；③ 需要跨机器访问。任一条成立时由 owner 决定远端归属与可见性。

### 决策 ④　行程优化逻辑放哪一层

**结论：候选生成 + 比价 + 代价指标放 Go 服务（做成 `compare_itinerary_options` / `suggest_itinerary_variants` 两个工具）；skill 只写策略与解释。阈值判定由 skill 按用户偏好覆盖，但判定结果由 Go 以 `meetsConstraints` + `violations` 给出。**

**理由**

1. 候选生成必须**真的取到价格和时刻**才能算省钱与多花几小时——这些数据只有服务端有。放在 skill 里意味着模型要靠猜价格，不可验证。
2. 候选空间是组合爆炸的（加中转 × 调顺序 × 平移日期），必须由程序枚举和剪枝，不能靠模型自由发挥。
3. 可测性：判定规则要能被老大-测试写成断言，就必须有一个确定性的实现点。放在 Go 里，阈值是参数、结果是字段，测试可以直接构造输入断言 `meetsConstraints`。
4. 反过来，**文案与取舍偏好**属于用户语境，必须留在 skill：用户说「多花两小时没关系」时，skill 改一下 `maxExtraDurationMin` 再调工具即可。
5. 折中点就在 `meetsConstraints` + `violations`：Go 负责算，skill 负责说。这样 skill 的上下文里只需要结构化结论，不会塞进一堆未筛选的候选。

**边界**：skill **不得**自己编造价格或时长；所有数字必须来自工具返回。

### 决策 ⑤　鉴权类渠道怎么纳入、凭证以什么形式交付（v1.2 收口）

**结论**

1. **纳入**：`qunar_list` 进入首批范围，按「B 类·凭证就绪即启用」处理——有凭证就参与比价，没凭证就安静缺席（渠道清单里标 `skipped(no_credential)`），不阻塞整体、不算错误。架构上仍走 Node/Playwright sidecar（决策 ② 不变），Go 侧新增凭证供给层负责读取与注入。
2. **凭证获取方式（owner 已拍板，v1.2）**：**由 skill 驱动 CDP 登录抓取**——skill 调 `reauth_channel(channel=qunar_list)`，服务拉起独立 profile 浏览器打开去哪儿登录页，用户登录后服务抓取该域 cookie（含 `JSESSIONID`），写入仓库外的 `~/.config/flight-mcp/credentials.json`（目录 `700` / 文件 `600`），只回传指纹与过期时间（§3.7）。**用户不再手贴 cookie**。
3. **凭证交付形式（owner 已拍板，v1.2）**：**仓库外 `0600` 文件为唯一持久化落点 + 环境变量只放文件路径作兜底 + MCP 工具参数默认关闭**（需显式开关、仅内存、用后即弃、不回显）。

**理由**

1. **可用性**：owner 原话「cookie 会经常变化，用户会在使用中感受到不可用」。手贴路径必然反复过期；改成引导登录后，过期了再登录一次即可，把凭证获取变成用户能完成的交互。
2. **泄露面**：文件形态明文只在用户机器上、权限位可校验、还能挂「指纹 + 过期时间」；环境变量明文最容易随 `.env`、编排配置误提交，故只保留「放路径」；工具参数必然进对话记录、skill prompt 与模型侧日志，与硬约束「凭证不进日志」最难兼容，故默认关闭（三种形式的泄露面对比见 §3.6.5）。
3. **硬约束不放宽**：CDP 只改变**获取方式**，不改变 C-1..C-10：不落库、不入库、不进日志、不进响应、不进对话、不进缓存、不进仓库；CDP 端点只绑回环地址，浏览器 profile 在仓库外且用完即删（§3.7.4）。

**代价与对冲**

- 代价：用户首次使用多一步「在弹出的浏览器里登录」；凭证仍会过期（实测有效期约数十分钟到数小时）。
- 对冲：渠道级降级 + 明确提示（§3.6.4、§7.1）；凭证失效时 skill 引导**一键重登并重试一次**（§7.2）；`check_channel_health` 暴露凭证指纹与过期时间；上线门槛 §3.6.6（V-1/V-2 未通过前只能作为试点开关）。

### 决策 ⑥　国际线首批只做日期级比价（owner 2026-12-05 拍板；**owner 2026-12-06 补充：首批只做国内线，国际线延后，本决策作为预置口径保留、首批不触发**）

**结论**：首批国际线**只有日期级能力**（无起降时刻、无航段明细）。因此**首批**国际线的行程变体**一律「待你确认」、不自动采纳**（`durationKnown=false` → R-10 不满足）；owner 示例①「加中转站省 500 元」在首批国际线上即属此类。**owner 2026-12-05 拍板**：国际线**拿到真实时刻后按同一条门槛判定、可自动采纳**（与国内线一致、**无额外金额门槛**；判定依据 `durationKnown`、**不查城市属国**）。档位判定与提示模板见 §5.5，边界见 §7.6。

**理由**：拿不到时刻就无法核验「多花多久」，而这是推荐与否的核心代价项（R-10）；与其让模型猜时长，不如把能力边界如实说清楚。

### 决策 ⑦　验收不依赖远端与 CI（owner 2026-12-05 拍板，与决策 ③ 配套）

**结论**：暂不建 GitHub 远端，因此 §9 的验收条目**不写**「PR 通过 CI」这类前提；每条都改写为**本地可复现命令**或**本地 golden 比对**。

**理由**：没有远端就没有 CI 可等，写进去只会让验收条目悬空；本地可复现的断言既不依赖远端，又保留了可测性。

---

## 9. 验收标准

> 全部可测。测试由 老大-测试 执行；标注 ⚠️ 的为高风险项。

### AC-1　多渠道比价与排序

- AC-1.1　`search_flights_multi_source(dep=北京, arr=杭州, date=2026-12-20)` 返回的 `quotes` 满足 `quotes[i].totalPrice <= quotes[i+1].totalPrice`（断言全数组，非抽样）。
- AC-1.2　同价时排序稳定：构造两条同价报价，断言先按 `totalDurationMin` 升序、`null` 排最后、再按 `channel` 字典序。连续调用 3 次结果顺序一致。
- AC-1.3　每条 Quote 必含 `channel`、`totalPrice`、`priceBasis`、`kind`、`comparable`、`note`、`tax`、`currency`、`passenger`、`observedAt`；缺任一字段即失败。
- AC-1.4　`currency == "CNY"` 且 `passenger.adult == 1`（全部 Quote）。
- AC-1.5　`allAirports=true` 时，`coverage.depAirportsQueried` 对北京必须同时包含 `PEK` 与 `PKX`（去哪儿 suggest 返回的机场全部被试过）。
- AC-1.6　⚠️ **`cheapest` 只从 `comparable == true` 的 Quote 里选**：构造 280（`comparable=false`）、310（`comparable=false`）、500（`comparable=true`）→ `cheapest.totalPrice == 500`，且 280 / 310 **不得**出现在 `cheapest` 里（仍可列在 `quotes` 中）；若全部 Quote 都 `comparable == false` → `cheapest == null`。**`comparable=false` 的报价不进 cheapest 结论，只在列表里列出。**
- AC-1.7　⚠️（v1.3 新增）**`cheapestAny` = 列表里价格最低的一条（任何 `kind` 都算）**：同一组构造（280 / 310 / 500）→ `cheapestAny.totalPrice == 280`，且必须带 `kind` 与 `note`；`cheapestAny` 不受 `comparable` 约束——它的用途是把「更低但口径/粒度不可比」的价**显式暴露**出来（不得因为不可比就把它藏起来）。`cheapest` 与 `cheapestAny` 由同一份报价数据算出，两者不得各算一遍。
- AC-1.8　⚠️（v1.7 新增）**experimental 渠道不得参与跨渠道 cheapest 结论**：`fliggy_intl_detail`（二期）虽 `comparable == true`（§3.2 表下边界注），但二期启用前它**不得**被选进 `cheapest`，**也不得**出现在「A 比 B 便宜 X 元」这类跨渠道断言里（skill 侧对应 SP-17）；该报价**仍照常出现在 `quotes[]` 里**并按 `totalPrice` 升序排列（**不得藏起来**）。本条为**二期**用例——首批不存在该渠道，**首批不实现、不执行**。

### AC-2　价格口径一致

- AC-2.1　任一 Quote 满足 `abs(totalPrice - (price + tax)) <= 0.01`。
- AC-2.2　`fliggy_intl_calendar` 的 Quote 满足 `totalPrice == price + tax` 且 `priceBreakdownKnown == true`。**（该渠道自 v1.10 起延后、不在首批 —— 本条是二期接通时的验收口径；口径与取值未变。）**
- AC-2.3　`fliggy_domestic` 的 Quote 的 `totalPrice` 等于原始 `cabin.price`（±0.01），且 `buildPrice` 作为独立字段返回、**不参与排序**（构造 `buildPrice` 更低的另一条报价，排序不变）。⚠️ **v1.16**：口径已实测确证为**不含税**（见 AC-2.9）⇒ **不得断言含税**这条约束**依然成立**（`priceBasis` 不得为 `tax_included`）；另 ⚠️ `buildPrice` 实测是**按航司/舱位固定的起价**（不是逐航班量）⇒ **它连同航班对照的资格都没有**，只能作独立字段透出。
- AC-2.4　`qunar_lowprice` 的 Quote 的 `tax == 0` 且 `priceBreakdownKnown == false`。
- AC-2.5　单位换算：`fliggy_intl_detail`（fixture 回放）的 `adultPrice=34200, adultTax=75400` 必须换算成 `totalPrice == 1096.00`（分→元），**不得**是 109600。
- AC-2.6　⚠️ 跨渠道排序回归（**本地 golden 比对**，不依赖 CI）：固定录制的三渠道数据（`testdata/fixtures/multi_channel.json` + `testdata/golden/golden_merged_sorted.json`），重放并断言排序结果的 `(channel, totalPrice, kind)` 三元组与 golden **逐条一致**。执行方式：`go test ./internal/price/... -run Golden` 或 `scripts/verify-fixtures.sh` + golden diff，**均在本地跑**。
- AC-2.7　`kind` 取值 ∈ {`route_min`, `flight_detail`, `unknown`}；**`unknown` 出现即失败**（实现不得产出未归类值）。
- AC-2.8　⚠️ **渠道 → `kind` 固定映射**成立且不随报价内容变化：`qunar_lowprice`→`route_min`；`fliggy_intl_calendar`→`route_min`；`fliggy_domestic`→`flight_detail`；`qunar_list`→`flight_detail`；`fliggy_intl_detail`→`flight_detail`。**（`fliggy_intl_calendar` 自 v1.10 起延后、不在首批 —— 本条是二期接通时的验收口径；映射取值未变。）**
- AC-2.9　⚠️ `priceBasis` 取值 ∈ {`tax_included`, `tax_excluded`, `tax_unknown`}，且**同一渠道的所有报价取值相同**（每渠道一个常量）；`fliggy_domestic` == **`tax_excluded`**（**2026-12-12 跨渠道对齐实测确证：票面价不含机建与燃油** —— 85 条按航班号对齐样本 36.5% 恰好差 0、68.2% 落在 ±10、零样本落在税费量级 ⇒ 与去哪儿列表价同量；同期 V1 的前提被证伪：`buildPrice` 是**按航司固定的起价**、不是逐航班量 ⇒ 纪律退化为「V2 成立即可下判断」；结论见 `docs/fliggy-price-basis.md`，一手证据见 `docs/handoff-fliggy-v2-price-basis-report.md`）、`qunar_lowprice` == **`tax_excluded`**（**2026-12-09 F6 已销账**，owner 拍板 —— **结构同一性**判据：低价库那个价 == 当日最低条目的 `extparams.lowPrice` == 详情页 `vendors[*].price`，而**同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` 为空、`fjj` 零命中 ⇒ **那个数就是票面价（`barePrice`）** ⇒ 与 `qunar_list` 同口径；结论见 `docs/qunar-lowprice-price-basis.md`，一手证据见 `docs/handoff-item23-f6-lowprice-tax-structural-report.md`）、`qunar_list` == **`tax_excluded`**（2026-12-07 V2′ 实测确证票面价不含机建与燃油；结论见 `docs/qunar-list-price-basis.md`）、`fliggy_intl_calendar` == `tax_included`（`totalPrice = price + tax`，对外输出的总价含税）、`fliggy_intl_detail` == `tax_included`。**确证前不得断言飞猪国内含税、不得断言跨渠道语义等价。**（**`fliggy_intl_calendar` 自 v1.10 起延后、不在首批** —— 本条是二期接通时的验收口径；取值未变。）
- AC-2.10　⚠️ `comparable == (kind == "flight_detail" && priceBasis != tax_unknown)`，逐条成立；**且 `comparable == true` 的报价必须同 `kind`**（不得把 `route_min` 与 `flight_detail` 混进同一个「最便宜」结论）。**附加条件只能让 comparable 更容易为 false**。`route_min` 类渠道（`qunar_lowprice`、`fliggy_intl_calendar`）**恒 `false`** —— **因粒度**，与税口径是否确证无关。**（`fliggy_intl_calendar` 自 v1.10 起延后、不在首批。）**
  > **⚠️ v1.18 的口径变更**（owner 2026-12-12 裁「方案 B」）：公式第二条件由 `priceBasis == "tax_included"` 改为 **`priceBasis != "tax_unknown"`** —— 判据从「**必须含税**」改成「**口径已实测确证**」。
  > **动因**：首批三条国内渠道的含税口径**现已全部实测确证为「不含税」** ⇒ 旧公式**永不命中** ⇒ **首批的 `cheapest` 结构性为 `null`**（**实测结果**，不是未完成的缺口）。
  > **配套**：新增 **AC-2.16**（同口径分组）—— `comparable == true` **只保证「口径已确证」**，
  > **不保证「可以和任意渠道比」** ⇒ 互比还要满足「与被比较的报价同 `priceBasis`」。
- AC-2.11　⚠️ `note` 固定文案**逐字相等**：`qunar_lowprice` = 「去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高」；`fliggy_domestic` = 「飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减」（**v1.18 逐字切换**：旧的「跨渠道报价不参与最便宜结论」已不成立）；`qunar_list` = 「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」（**v1.15 随 V2′ 实测确证切换**）。`comparable == false` 或 `kind == route_min` 时 `note` 必须非空。
- AC-2.12　⚠️ 响应里**不得**出现把不同口径的报价称为「同口径」「可直接比较」「等价」的字段值或文案
  （**v1.18 补充**：裁 B 后渠道之间**确实可能同口径可比**，但「能不能比」取决于**同一次查询里的口径组** ⇒ **固定文案不得宣称可比**，由 skill 在运行时按实际 `priceBasis` 判断）；`fliggy_domestic` 的 `priceBasis` 不得是 `tax_included`（实测确证为**不含税**，断言含税即错）。**v1.16**：该渠道已回填为 `tax_excluded`（AC-2.13 的「含税」分支**未命中**，走的是「不含税」分支）；**「不得断言含税」这条约束继续有效**。
- AC-2.16　（**v1.18 新增**；⚠️ **编号说明**：测试侧的 `TC-AC2-14` / `TC-AC2-15` 已占用这两个号（对应 AC-2.13 的两个用例）⇒ 本条取 **AC-2.16** 以免与测试侧撞号）
  ⚠️ **同口径分组**：`cheapest` **只在同一 `priceBasis` 的报价子集内选** —— 不同税口径的报价**不得**放进同一个「最便宜」结论。一次查询里出现**多个口径组**时，取**条数最多**的那一组（**并列时取 `priceBasis` 字典序小的**，保证结果确定、可测）；其余组的报价**照常出现在 `quotes[]` 里**（不得藏起来），只是不进 `cheapest`。`cheapestAny` **不分组**（它的用途就是显式暴露更低的那个价）。**候选方案侧同理**：`internal/suggest` 取一个多段方案的总价时，各段**必须同 `priceBasis`**，否则该方案的 `comparable` 置 `false`（PRD §3.4 前提 2）。
- AC-2.13　（v1.2 新增 / v1.3 补全 / v1.15 补第二个渠道）**Step 3 回填流程可测**：切换到「口径已确证」夹具（`docs/fliggy-price-basis.md` 存在且结论为含税）后，`fliggy_domestic` 的 `priceBasis == "tax_included"`、`comparable == true`；回填前必须是 `tax_unknown` + `comparable == false`。**同一套流程已在 `qunar_list` 上跑通（v1.15）**：`docs/qunar-list-price-basis.md` 结论为**不含税** ⇒ `priceBasis == "tax_excluded"`、`taxConfirmed == true`，而 **`comparable` 仍为 `false`**（**确证 ≠ 可比**：公式只认 `tax_included`；这是本流程在「确证为不含税」档位下的表现）。**`fliggy_domestic` 走的也是这个档位（v1.16）**：`docs/fliggy-price-basis.md` 结论为**不含税** ⇒ `priceBasis == "tax_excluded"`、`taxConfirmed == true`、`comparable == false`。**回填产物**：① `docs/<channel>-price-basis.md`（含原始响应样本与结论）；② **price 包里该渠道的 `priceBasis` 常量改为确证值，并由一条契约测试锁死该常量**（回填后契约测试仍绿）；③ **同步 `reference/channel-facts.yaml` 的 `price_normalization` 与 `meta.comparable_formula`**；④ **该渠道的固定 `note` 文案随之切换**（AC-2.11 的逐字期望值同步更新）。**`comparable` 由公式自动得出，任何渠道的 comparable 值都不得手改**（AC-2.10）。

### AC-3　城市 / 机场码

- AC-3.1　`search_airports("北京")` 返回 `primary.code == "PEK"`、`primary.placeType == "city"`，且 `airports` 含 `PKX`（`placeType == "airport"`）。**字段名是 `placeType`，不是 `kind`**（v1.2 改名，取值集合不变）。
- AC-3.2　`search_airports("西安")` 的 `aliases` 同时给出 IATA `XIY` 与飞猪码 `SIA`。
- AC-3.3　用 `aliases` 里任一别名去调 `search_flights_multi_source` 都能成功解析，不出现「查不到城市信息」。
- AC-3.4　`search_airports("不存在的城市名")` 返回 `ok=false`、`errorType="NotFound"`。

### AC-4　错误语义

- AC-4.1　`date="2026/12/20"` → `ok=false`、`errorType="InvalidArgument"`、`error` 含 `YYYY-MM-DD`。
- AC-4.2　`days=32` → `InvalidArgument`；`days=31` 合法。
- AC-4.3　`days=0` / `limit=0` / `dep=""` → `InvalidArgument`。
- AC-4.4　mock 全部渠道失败 → `ok=false`、`errorType="AllChannelsUnavailable"`、`channelsFailed` 长度 == 渠道数。
- AC-4.5　mock 一个渠道失败、另一个成功 → `ok=true`、`channelsFailed` 长度 1、成功的渠道 `quotes` 非空。
- AC-4.6　mock 渠道正常返回空 → `ok=true`、`dataEmpty=true`、`errorType` 不为 `NoData`（无数据不是错误）。
- AC-4.7　mock 国际日历限流 → `channelsFailed[i].errorType == "RateLimited"` 且 `retryAfterSec >= 240`。**（国际日历该渠道自 v1.10 起延后、不在首批；本条验的是**限流降级路径**本身，判定值与首批渠道范围无关。）**
- AC-4.8　`tripType="roundtrip"` → `InvalidArgument`（首批只支持单程）。
- AC-4.9　`options` 超过 8 个、或 `legs` 为空 → `InvalidArgument`。
- AC-4.10　`baselineLabel` 指向不存在的 option → `InvalidArgument`。

### AC-5　降级矩阵（表驱动）

- AC-5.1　按 §7.1 的降级矩阵**逐行**（**v1.7 起共 22 行**）构造输入，逐条断言 `ok`、`errorType`、`coverage` 四个集合（`channelsQueried` / `channelsSucceeded` / `channelsSkipped` / `channelsFailed`）、`dataEmpty` 的期望组合。
- AC-5.2　限流场景下，服务**没有**在 5 秒内返回限流错误以外的任何错误（不得当成「无数据」静默吞掉）。
- AC-5.3　任一渠道失败时，其余渠道的报价**完整返回**，不得因为一个渠道失败而丢数据。
- AC-5.4　`check_channel_health` 能报出 `rate_limited` / `unavailable` / `login_required` / `credential_required` / `credential_expired` / `challenge_required` / `no_data` 七种状态各一次（用 mock 构造）。
- AC-5.5　`check_channel_health` 的 `deferredChannels` 列出 `fliggy_intl_detail` 及其原因；`supportedChannels` 含 `qunar_list`（v1.1 起它不再延期）。
- AC-5.6　（v1.2 修订）`qunar_list` **缺凭证**时：整体 `ok == true`、`dataEmpty` 只由其他渠道决定、该渠道进 **`coverage.channelsSkipped`**（`{channel:"qunar_list", reason:"no_credential"}`）且**不得**进 `channelsFailed`、**不得**出现 `AllChannelsUnavailable`。
- AC-5.7　mock 上游 `code=8` → 该渠道 `errorType == "CredentialExpired"`、整体 `ok == true`、其余渠道报价完整；mock 上游 `code=-1` → `errorType == "ChannelUnavailable"`（细分 `signature_failed`），且**不得**记为 `dataEmpty`。
- AC-5.8　（v1.2 新增）**登录态失效的两种形态映射到同一个 errorType**：上游返回失效信号（`code=8`）与返回登录页 HTML 两种形态，都必须是 `CredentialExpired`，**不细分**「失效 / 过期 / 未登录」；两种形态都**不重试**，其余渠道结果照常返回（`ok == true`）。
- AC-5.9　（v1.4 新增）**coverage 四集合的三条不变式**（对应测试侧用例集 §1.2.2）：① `channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、互斥）；② `channelsSkipped ∩ channelsQueried == ∅`——无凭证的鉴权渠道只在 `channelsSkipped`（`reason="no_credential"`），**不得**出现在 `channelsQueried`；③ `AllChannelsUnavailable` 只在**实际尝试的渠道非空且全部失败**时触发。
- AC-5.10　（v1.4 新增）**风控优先**（errorType 归属）：mock 上游 `code=7` / `bstatus.code=10004` / 滑块 / x5 → 该渠道 `errorType == "ChallengeRequired"`（**不得**是 `CredentialExpired`）、整体 `ok == true`、其余渠道报价完整、**不重试**；只有 `code=8` 或登录页 HTML → `CredentialExpired`。
- AC-5.11　（v1.13 新增）⚠️ **覆盖缺口说明的落位与逐字**（钉住 `coverage.note` 与 `data.notes[]` **两个字段**，§3.4 / §4.1）：① **逐字**——两处承载的固定文案**必须逐字等于**「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」（**不得**出现「新机场」等异文；**逐字相等**，不是语义等价）；② **触发条件**——**有覆盖缺口**（去哪儿低价库参与了本次比价**且**本次有成功渠道）⇒ `coverage.note` **逐字等于**该句、**带 `notes[]` 的响应**里 `data.notes[]` **逐条包含**该句；**无覆盖缺口** ⇒ `coverage.note` **等于空字符串**、`data.notes[]` **不含**该句；③ **双写**——`search_flights_multi_source`（§4.1）的响应里**两处同时承载同一句**（`coverage.note` 与 `data.notes[]`）；④ **`coverage.note` 不承载「本次比价基于 N 个渠道」**（那句是 **skill 输出层**话术，见 §7.5），**`coverage.note` 的类型仍是 string、`data.notes` 的类型仍是数组**（对外字段集与类型零变化）；⑤ **唯一例外**——`search_flight_details`（§4.2）传了 `cabin` 且没有报价匹配时，`coverage.note` 追加「没有报价匹配期望舱位「X」，本次未按舱位筛选」（用「；」连接）；该工具首批只允许 `fliggy_domestic` ⇒ **永远无覆盖缺口**。

### AC-6　缓存与限流

- AC-6.1　同一去哪儿低价查询连续发起 2 次（间隔 0），第二次的上游实际请求数 == 0（缓存命中）。
- AC-6.2　`fliggy_intl_calendar` 同一航线 5 分钟内发起 3 次，上游实际请求数 == 1，其余命中缓存。**（该渠道自 v1.10 起延后、不在首批 —— 本条是二期接通时的验收口径。）**
- AC-6.3　缓存命中的 Quote 必须 `stale == true` 且 `observedAt` 为首次观测时间。
- AC-6.4　`fliggy_domestic` TTL 5 分钟、`qunar_lowprice` TTL 15 分钟、`fliggy_intl_calendar` TTL 6 小时：过期后再次查询上游请求数 == 1。**（`fliggy_intl_calendar` 自 v1.10 起延后、不在首批 —— 本条是二期接通时的验收口径。）**

### AC-7　日期区间找便宜日期

- AC-7.1　`search_cheapest_dates(北京, 杭州, 2026-12-20, days=7)` 返回 `results.length == 7`，每条含 `date`。
- AC-7.2　`cheapestDate` 等于 `totalPrice` 最小的那天；`secondCheapestDate` 为次小那天（两者不同日）。
- AC-7.3　`deltaVsStartDate == minPrice - 首日价格`（±0.01）。
- AC-7.4　⚠️ 未覆盖天显式出现：mock 某天限流，断言该天仍在 `results` 里且 `status == "not_covered"`、`totalPrice == null`、`reason` 非空；`coveredCount + 未覆盖天数 == 7`。
- AC-7.5　全部无价 → `ok=true`、`dataEmpty=true`、`cheapestDate == null`。

### AC-8　行程建议判定（owner 两个示例）

- AC-8.1　**示例 ①**：构造 A=1,800 元/600 分，B=1,300 元/780 分、中转 180 分 → `suggest_itinerary_variants` 产出含 B 的候选，断言 `meetsConstraints == true`、`saving == 500`、`extraDurationMin == 180`、`violations` 为空。
- AC-8.2　⚠️ **边界**：B 为 1,300 元/800 分（+200 分）→ `meetsConstraints == false`，`violations` 含 `R-2` 且含 `240`/`200` 中的实际值。
- AC-8.3　**示例 ②**：构造「上海-首尔-釜山-上海」= 4,200 元与「上海-釜山-首尔-上海」= 4,100 元（两城停留夜数相同）→ 候选 `meetsConstraints == true`、`saving == 100`、`delta.orderChanged == true`、`delta.nightsPerCity` 为空变化、`totalDays` 相等。
- AC-8.4　⚠️ **边界**：省 99 元（< 100）→ `meetsConstraints == false`，`violations` 含 `R-1`。
- AC-8.5　顺序调整导致某城停留由 2 晚变 1 晚 → `violations` 含 `R-5` 或 `R-6`。
- AC-8.6　新增中转城市中转时长 45 分钟 → `violations` 含 `R-3`；中转时长 360 分钟 → `violations` 含 `R-4`。
- AC-8.7　新增中转城市改变国家集合 → `violations` 含 `R-7`。
- AC-8.8　首站被改 → `violations` 含 `R-8`。
- AC-8.9　`durationKnown == false` 的候选 → `meetsConstraints == false`，`violations` 含 `R-10`，且 `needsUserConfirm == true`。
- AC-8.10　阈值可覆盖：`minSavingYuan=500` 时，示例 ② 的省 100 元候选被判 `meetsConstraints == false`。
- AC-8.11　`compare_itinerary_options` 的 `totalPrice` 的 `priceMode == "sum_of_leg_lowest"`；某段无价时该 option `comparable == false` 且 `coverage.legsWithoutPrice` 非空，整个调用仍 `ok == true`。
- AC-8.12　`nightsPerCity` 正确：段日期差为 3 晚则记 3。
- AC-8.13　⚠️ **国际线档位（owner 拍板）**：国际线候选 `durationKnown == false` → `meetsConstraints == false`、`violations` 含 `R-10`、`needsUserConfirm == true`，且**不得**出现在推荐列表。owner 示例①「加中转站省 500 元」在国际线上只给「**待你确认**」建议、不自动采纳。（本条适用于**首批（无真实时刻）的国际线**；拿到真实时刻后按同一条门槛判定，**判定断言不变**。）
- AC-8.14　**档位对照（对照轴 = 有没有拿到真实时刻 `durationKnown`，不是国内线 / 国际线）**：同一形态的调顺序建议（owner 示例②）——**拿到真实时刻**（`durationKnown == true`）→ `meetsConstraints == true`、**可自动采纳**；**拿不到真实时刻**（`durationKnown == false`，如首批国际线只有日期级比价）→ 只能给「待你确认」（§5.5、§5.6 的档位说明）。

### AC-9　建议输出格式（skill 行为）

- AC-9.1　skill 输出同时包含：结论句、对比表（≥ 方案/总价/差价/总时长/中转 5 列）、代价说明段、不确定性段。
- AC-9.2　输出中同时出现「省 X 元」与代价描述（小时数或天数）。
- AC-9.3　`meetsConstraints == false` 的方案不出现在推荐列表。
- AC-9.4　无任何方案满足约束时，输出「没有更划算的方案」+ 最接近方案的差距，不硬凑建议。
- AC-9.5　未覆盖渠道/未覆盖日期在输出中显式出现（断言输出文本包含对应渠道名与日期）。
- AC-9.6　输出中的每一个价格数字都能在工具返回里找到（不得出现模型自造的数字）。
- AC-9.7　⚠️ **首批国际线输出口径**（本条**仅适用于拿不到真实时刻时**，即 `durationKnown == false`）：**不得**输出含时长代价的断言（如「多花 2 小时」）；候选一律带「待你确认」，并按 §5.5 的国际线模板写明「国际线目前只能按日期比价，具体航班与时刻要出票页确认」——**这句模板句仅首批适用**，拿到真实时刻后不再输出该句。
- AC-9.8　**跨渠道口径诚实性**：`comparable == false` 的报价在输出里只能按价格高低列出并带其 `note`，**不得**被表述成「最便宜」，也**不得**出现在「A 比 B 便宜 X 元且两者等价」的句子里。

### AC-10　无日期策略

- AC-10.1　用户未给日期时，实际试算日期数 == 7（锚点 ±3 天）。
- AC-10.2　输出列出实际试算的 7 个日期。
- AC-10.3　给出最便宜日期 + 次优日期两个。
- AC-10.4　价格表述用「约 X 元」或附价格时效说明。

### AC-11　性能

- AC-11.1　国内两渠道查询端到端 P95 ≤ 8 秒（连续 20 次取样）。
- AC-11.2　含国际日历的查询端到端 P95 ≤ 15 秒；且**不得**因配额无限等待（超时不返回，最长 15 秒内必须返回 `RateLimited` 或结果）。**（国际日历该渠道自 v1.10 起延后、不在首批；本条验的是**配额等待上限**这条通用约束，判定值与首批渠道范围无关。）**
- AC-11.3　缓存命中的同参查询 P95 ≤ 1.5 秒。
- AC-11.4　渠道内请求严格串行（用 mock 计数断言并发度 == 1）；渠道间并发度 ≥ 2。

### AC-12　交付物

> **不依赖远端与 CI**（决策 ③ / ⑦）：下列条目全部用**本地可复现命令**或**本地 golden 比对**验收，不写「PR 通过 CI」这类前提。

- AC-12.1　`go build ./...` 通过，无外部依赖要求（除 MCP SDK）；`go test ./...` 本地全绿。
- AC-12.2　MCP 客户端能列出全部 **8 个**工具（§4.1–4.8，新增 `reauth_channel`），工具名与参数名与本规格完全一致；`tools/list` 的 schema 快照存为本地 golden 文件并逐字段比对。
- AC-12.3　README 记录：每个渠道的口径与限制、缓存 TTL、降级矩阵、sidecar 开关用法、**CDP 登录流程与凭证文件位置**。
- AC-12.4　提供**可复现的验收脚本 / 用例集**（本地执行），覆盖 AC-1..AC-14；夹具由 `scripts/verify-fixtures.sh` 校验 sha256 一致。
- AC-12.5　skill 文件（`skills/` 下，SKILL.md）按本规格 §5.5 的输出结构编写（含国际线档位与降级提示模板）。
- AC-12.6　（v1.2 新增）**golden 快照机制**：工具 schema、跨渠道排序结果、skill 输出模板三类快照存本地 `testdata/golden/`，比对方式是本地 diff；**不得**依赖远端流水线。

### AC-13　鉴权类渠道与凭证安全（v1.1 新增，⚠️ 高风险项）

> 用**哨兵值**做断言：把一个假 cookie（值形如 `SENTINEL_COOKIE_9f2a`）当作凭证注入，然后断言它**不出现**在日志、响应、缓存、仓库里。
> 测试侧的 **TC-AC13-1..13** 是本组的等价实现（其中 TC-AC13-1 的断言位置按 v1.2 的 coverage 四集合同步到 `channelsSkipped`）。

- AC-13.1　凭证缺失 → `search_flights_multi_source` 的 `ok == true`，该渠道进 **`coverage.channelsSkipped`**（`{channel:"qunar_list", reason:"no_credential"}`，**不进 `channelsFailed`**），其他渠道报价完整（不因缺凭证丢数据）。
- AC-13.2　凭证有效（mock `code=0` + **`data` 为去哪儿编码串**（解码后含完整 `flights[]`））→ `qunar_list` 参与排序，`quotes[]` 中出现 `channel == "qunar_list"` 且 `detailLevel == "list"`。⚠️ **该 AC 的 mock 必须是真实形态（`data` 为编码串）**：把 `data` 直接写成含 `flights[]` 的对象是**旧形状**，实现对它保留兼容分支 ⇒ 用旧形状造夹具会**永远绿、真机永远红**。
- AC-13.3　⚠️ **哨兵值不进日志**：服务 stdout/stderr/日志文件里**不含** `SENTINEL_COOKIE_9f2a`；日志里只允许出现 `credentialFingerprint`（sha256 前 8 位）。
- AC-13.4　⚠️ **哨兵值不进响应**：`includeRaw=true` 时，响应体（序列化后）**不含** `SENTINEL_COOKIE_9f2a`；任何 `error` 文本、`notes`、`coverage` 说明同样不含。
- AC-13.5　⚠️ **哨兵值不进缓存**：查一次后扫描缓存存储（**键与值**），不含哨兵值。
- AC-13.6　⚠️ **哨兵值不进仓库**：`.gitignore` 命中 `*.cookie`、`credentials/`、`.env*`；验收脚本用 `git ls-files` 扫描，索引与工作树里**没有**任何凭证文件，也没有含哨兵值的文件。
- AC-13.7　**工具参数通道默认关闭**：工具入参表里没有凭证类参数；传入 `cookie=...` 之类未定义参数 → `InvalidArgument`（不静默接受、不进日志）。
- AC-13.8　**用后即弃**：一次调用结束后，明文 cookie 不留在任何长期结构里（单测：调用后扫描服务内部状态，断言不含哨兵值；只允许留下 8 位指纹、`credentialPresent`、`credentialExpiresAt`、`credentialAge`）。
- AC-13.9　**最小权限**：出站请求只发往已声明的机票查询域名白名单；断言没有到其他域名的请求。
- AC-13.10　**降级提示文案**：缺凭证、凭证失效、凭证格式错、通道不可用四种情形，响应的用户可见提示与 §3.6.4 模板一致（断言关键短语），且四种情形的提示**互不相同**。
- AC-13.11　⚠️ **登录态失效不细分**：上游的失效信号（`code=8`）与登录页 HTML 两种形态映射到**同一个** `errorType`（`CredentialExpired`），**不细分**「失效 / 过期 / 未登录」——服务端没给这三种信号，不编造；两种形态都**不重试**，其余渠道结果照常返回（`ok == true`）。
- AC-13.12　**凭证本地留存形态**：凭证文件权限 `0600`（目录 `0700`）、带 `expiresAt`；服务端**不额外落审计日志**，只保留 fingerprint 与最后判活时间。

### AC-14　CDP 登录取凭证（v1.2 新增，⚠️ 高风险项）

> 测试侧 **TC-G-1..9** 是本组的等价实现。**全部用假 CDP 驱动**（不连真实站点），真凭证只在 owner 手动验收时一次性使用、跑完即轮换，测试与研发都不接触真凭证。

- AC-14.1　**浏览器起不来**（未安装 / 调试端口起不来）→ 渠道级失败（该渠道缺席并给出原因）、其余渠道报价完整、整体 `ok == true`；**不得**报成 `NoData` 或 `AllChannelsUnavailable`。
- AC-14.2　**用户中途放弃** → 状态 `login_abandoned`；**不写凭证文件**；**不覆盖已有凭证**（旧凭证内容与 `expiresAt` 都不变）。
- AC-14.3　**登录后仍无登录态**（拿不到**登录态标志** cookie：`.qunar.com` 上那 8 条不齐，或它们的域不覆盖列表页 host）→ 状态 `login_state_missing`；**已有凭证不被空值覆盖**；提示语说明缺的是**登录态标志**，而不是笼统说「登录失败」。
- AC-14.4　**凭证目录不可写** → 状态 `credential_store_unwritable`；**不得**降级为把明文写进环境变量。
- AC-14.5　⚠️ **凭证文件权限过宽即拒绝加载**：把 `credentials.json` 置为 `0644` → **拒绝加载**、该渠道缺席、其余渠道照常；提示语必须包含 `chmod` 字样（C-11）。
- AC-14.6　**登录成功后自动参与比价**：无需重启服务，该渠道立即参与比价；其报价 `kind == "flight_detail"`（与 `route_min` 的低价库条目可区分），`note` 能体现「明细级」与「航线级聚合价」两种口径的差别。
- AC-14.7　**凭证失效后一键重登并重试一次**：先让凭证失效（上游 `code=8`）→ 走一次 CDP 重登 → ① 重登成功：该渠道恢复参与比价、`ok == true`；② 重登失败：渠道级失败 + 明确原因、`ok == true`、其余渠道报价完整，**不得**出现 `AllChannelsUnavailable`；**不得**在同一次调用里反复拉起浏览器。
- AC-14.8　⚠️ **cookie 明文零出现**：哨兵 cookie 走完整 CDP 流程后，在 **stdout/stderr、日志文件、MCP 返回 JSON、live 产物目录、panic 栈、skill 侧对话上下文**里都搜不到该值或其片段；工具 schema 里凭证参数的默认值 == 关闭，默认状态下该参数既不出现在发给上游的请求里，也不出现在返回给 skill 的响应里。
- AC-14.9　**仓库与兜底形态**：仓库里**没有**任何真实凭证形态（`JSESSIONID=...` 等）；`credentials.json` 默认只被服务**只读**（仅登录流程显式写入）；环境变量**只放路径**（值不是 cookie 本身）；工具参数通道默认关闭、显式开关才开且**仅内存**（调用结束即消失）。

---

## 10. 非目标（本次明确不做）

1. 不做下单、出票、占座、支付、订单同步。
2. 不做会员价、积分价、优惠券、里程兑换价。
3. 不做座位选择、退改签、行李额。
4. 不做国际 GDS、航司直连、比价聚合站的接入。
5. 不做任意多城市组合的穷举（只支持给定候选集与规则生成的候选）。
6. 不做国际航班明细的实时自动抓取（二期，sidecar + 默认关闭）。
7. **不做去哪儿登录态的自动化登录**（滑块 + 短信验证码必须由用户本人在浏览器里完成）；服务**不代填账号、不解滑块、不读短信**、不保存账号密码、不做下单等写操作。v1.1 起去哪儿登录态列表**在范围内**；v1.2 起凭证由 **skill 驱动 CDP 登录抓取**获得（§3.7），最终用户**不手贴 cookie**。
8. 不做实时票价监控与降价提醒（这是另一个需求，别混进来）。
9. 不承诺报价可出票——所有报价都是查询时刻的参考价。
10. 不在 Go 服务里重写浏览器指纹或人机验证逻辑。
11. 不建 GitHub 远端（本次，见决策 ③）；因此验收条目一律用**本地可复现命令 / 本地 golden 比对**（决策 ⑦）。
12. **国际线首批不做航段级能力**：只有日期级比价，无起降时刻、无中转时长、无行程建议自动采纳（§5.5、决策 ⑥）。
13. 不做凭证的审计留痕（只保留指纹与最后判活时间，不落审计日志）。
14. **国际线不在首批范围**：国际日历（`fliggy_intl_calendar`）与国际明细（`fliggy_intl_detail`）**本期都不实现**，对外**不声称**首批支持国际日期级比价（owner 2026-12-06 拍板，§3.1、决策 ⑥）；§5.5 / §7.6 的国际线口径是**二期接通时才用的预置口径**。

---

## 11. 开放问题与待拍板

| # | 问题 | 建议 | 需要谁定 |
|---|---|---|---|
| Q1 | 国际 poller 的 sidecar 实时抓取何时开？ | **已定（owner 2026-12-05）**：**二期再开**；首批先用 **fixture 回放**固化口径 | —（已关闭） |
| Q2 | ~~去哪儿登录态能否固化到标准路径~~ | **已由 owner 2026-12-05 决定取代**：鉴权类接口纳入范围，凭证由用户提供（见 §3.6）。原问题的另一半（登录态的固化路径）不再需要单独回答 | —（已关闭） |
| Q3 | 国际线没有真实中转时长，示例 ① 在国际线上怎么落地？ | **已由 owner 2026-12-05 决定取代**：国际线首批只做日期级比价，示例①类建议在国际线上只给「待你确认」、不自动采纳（§5.5、决策 ⑥）**（该口径自 v1.10 起为国际线延后时的预置口径，首批只做国内线、不触发）** | —（已关闭） |
| Q4 | 儿童票/婴儿票要不要独立成工具？ | **已定（owner 2026-12-05）**：**首批不做独立工具**——儿童价只在国际明细渠道有，不参与跨渠道排序；若日后需要，做成 `search_flights_multi_source` 的一个额外参数（**备选路径，非当前交付**） | —（已关闭） |
| Q5 | 缓存 TTL 是否做成配置项？ | 建议做成配置项，默认值按 §3.5 | 大姐夫-研发自行决定 |
| Q6 | 「省 100 元」这个默认阈值是否合 owner's 意思？ | **已定（owner 2026-12-05）**：默认门槛 = 省 ≥ 100 元、多花 ≤ 180 分钟，写成**默认值 + 可覆盖**，skill 按用户偏好调整、实际使用与用户确认（§5.2） | —（已关闭） |
| **Q7** | **凭证以什么形式交付给服务**（环境变量 / 本地凭证文件 / MCP 工具参数 / 组合）？ | **已定（owner 2026-12-05）**：**CDP 登录抓取为主路径**；仓库外 `0600` 文件为唯一持久化落点，**环境变量只放路径**兜底；MCP 工具参数默认关闭（§3.6.5、§3.7） | —（已关闭） |
| Q8 | 是否允许工具参数作为临时覆盖？若允许，默认开关与保留时长怎么定？ | **已定（owner 2026-12-05）**：**默认关闭**，需显式开关，打开时**只在内存**、一次性、用后即弃、不回显 | —（已关闭） |
| Q9 | 凭证过期时间由用户提供还是服务端探测？ | **已定（owner 2026-12-05）**：**用户自填，默认 24 小时**，服务端**不探测** | —（已关闭） |
| **Q10** | **Step 3 税口径实测由谁做、回填口径怎么定？** | **已定（李阳-项目经理 2026-12-05 确认）**：① **执行人 = 研发**（Step 3 抓取，测试不参与实测）；② **证据标准**：记录 `price` / `ticketPrice` / `buildPrice` 三者关系、是否含税、`totalPrice` 的计算方式；③ **落点**：结论写 `docs/fliggy-price-basis.md`（含原始响应样本）→ price 包里该渠道的 `priceBasis` 常量由 `tax_unknown` 改为确证值，并用**一条契约测试锁死该常量**；④ **同步**：PRD §3.2/§3.3 + `reference/channel-facts.yaml` 的 `price_normalization` 与 `meta.comparable_formula`；⑤ **`comparable` 由公式自动得出，不手改任何渠道的 comparable 值**；⑥ **验收**：回填后契约测试仍绿，且该渠道的固定 `note` 文案随之切换。**Step 3 期间测试不得断言含税、不得断言跨渠道语义等价**（§3.3 回填流程、AC-2.13、交付物 12） | —（已关闭） |

---

## 12. 交付物清单（给研发与测试）

| # | 交付物 | 责任方 |
|---|---|---|
| 1 | Go MCP 服务 `flight-mcp`，**8 个工具**按 §4 实现（新增 `reauth_channel`） | 大姐夫-研发 |
| 2 | 3 个 A 类渠道适配器 + 统一报价模型（四个新字段 `kind`/`priceBasis`/`comparable`/`note`）+ 缓存 + 降级 | 大姐夫-研发 |
| 3 | 候选行程生成与比价逻辑（§4.5/§4.6/§5.2，含国际线档位判定） | 大姐夫-研发 |
| 4 | sidecar 契约（Go ↔ Node/Playwright）+ fixture 回放（`scripts/x5/poller_resps.jsonl`） | 大姐夫-研发（二期） |
| 5 | skill（`skills/<name>/SKILL.md`），按 §5.5 输出结构（含国际线档位与降级提示模板） | 大姐夫-研发 / 老四-产品 定稿 |
| 6 | 验收用例集，覆盖 AC-1..AC-14（**本地执行**，不依赖 CI） | 老大-测试 |
| 7 | README（口径、限制、降级矩阵、开关、**CDP 登录流程与凭证文件位置**） | 大姐夫-研发 |
| **8** | **B 类渠道适配器 `qunar_list` + 凭证供给层（§3.6.3 硬约束 C-1..C-12）+ sidecar 的 cookie 注入契约（内存态 `addCookies`，不落盘）** | **大姐夫-研发** |
| **9** | **CDP 登录取凭证流程（§3.7）+ `reauth_channel` 工具（§4.8）+ 凭证文件读写与权限校验（C-10/C-11）** | **大姐夫-研发** |
| **10** | **鉴权类渠道与 CDP 验收用例（AC-13 哨兵值用例 + AC-14 的假 CDP 用例 + AC-5.6/AC-5.7/AC-5.8）** | **老大-测试** |
| **11** | **§3.6.6 的两项上线前验证（V-1 新机场覆盖、V-2 `code=0` 真实查询）** | **大姐夫-研发** |
| **12** | **Step 3 税口径实测产物 `docs/fliggy-price-basis.md` 与回填：price 包该渠道 `priceBasis` 常量改为确证值 + 一条契约测试锁死该常量 + 同步 `reference/channel-facts.yaml` 的 `price_normalization` 与 `meta.comparable_formula`（§3.3 回填流程、AC-2.13、§11 Q10 已定结论）** | **大姐夫-研发**（执行人与回填流程已定，见 §11 Q10） |
| **13** | **本地 golden 快照（工具 schema / 跨渠道排序 / skill 输出模板）与 `scripts/verify-fixtures.sh`** | **大姐夫-研发 + 老大-测试** |
