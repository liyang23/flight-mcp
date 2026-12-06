# skill 端到端建议样例（按 SKILL.md 流程真跑一次）

> **运行方式**：离线夹具回放，**不触网、不读任何凭证**。夹具渠道（飞猪国内 / 去哪儿低价库 / 去哪儿列表）把仓库内既有的合成报价约定（`internal/price/testdata/multi_channel.json` 同款：`synthetic: true`、人工合成假值、不含凭证明文）喂给**真实的** MCP 工具层 ⇒ 聚合层、领域层（`internal/suggest`）、出参映射层跑的都是仓库现行代码；其中去哪儿列表因环境无凭证被工具跳过（`coverage.channelsSkipped` = CredentialRequired / no_credential），实际参与比价的是飞猪国内与去哪儿低价库。工具调用序列按 SKILL.md §2.2 路径 A（`suggest_itinerary_variants` 为主调用）+ §4.2（`search_cheapest_dates` 日期试算）+ §2.4（`search_flights_multi_source` 补渠道明细），另加一次 `compare_itinerary_options` 取**基准行**（suggest 的出参只给候选、不含基准）。
>
> **工具调用**（实参）：① `suggest_itinerary_variants` — cities=[上海,杭州,西安,上海]、dates=[2026-12-20,2026-12-23,2026-12-26]、anchorLabel=原方案、constraints={minSavingYuan:100, maxExtraDurationMin:180, minTransferMin:90, maxTransferMin:300, minStayHours:12, maxDateShiftDays:3}；② `compare_itinerary_options` — baselineLabel=原方案、options=基准 + 三条候选（constraints 未传 ⇒ 取领域层默认，与 ① 传入值逐字相同）；③ `search_cheapest_dates` — dep=上海、arr=杭州、startDate=2026-12-17、days=7、returnQuotes=true；④ `search_flights_multi_source` — 上海→杭州 2026-12-20 与 2026-12-22。

## 一、建议样例正文

【结论】推荐「调整城市顺序」：总价 2250 元，比原方案省 500 元；代价是总时长多 5 分钟、游玩顺序改变，需调整酒店与门票预订。
本次判定门槛：省 ≥ 100 元、总时长增量 ≤ 180 分钟、中转 90–300 分钟、每城停留 ≥ 12 小时、日期平移 ≤ ±3 天。
本次比价基于 2 个渠道（飞猪国内、去哪儿低价库）。另外有一条更低价：去哪儿低价库 690 元（航线级聚合价）——去哪儿为航线级聚合参考价，新机场可能偏高。它和上面的明细价口径不同，不能直接相减比较。

【对比表】

| 方案 | 总价（元） | 与基准差 | 总时长 | 与基准差 | 中转 | 城市顺序 | 日期 | 报价渠道 | 口径（note 逐字） |
|---|---|---|---|---|---|---|---|---|---|
| 原方案 | 2750 | — | 8h20 | — | 2 次 | 上海→杭州→西安→上海 | 12/20 起 | 飞猪国内 | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |
| 调整城市顺序（推荐） | 2250 | -500 | 8h25 | +0h05 | 2 次 | 上海→西安→杭州→上海 | 12/20 起 | 飞猪国内 | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |
| 日期平移 +1 天 | 2550 | -200 | 8h15 | -0h05 | 2 次 | 上海→杭州→西安→上海 | 12/21 起 | 飞猪国内 | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |
| 加中转站 北京 | 2600 | -150 | 10h50 | +2h30 | 3 次（过境北京，不过夜） | 上海→北京→杭州→西安→上海 | 12/20 起 | 飞猪国内 | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |

【其他可选】（不满足门槛，不进推荐列表）
- 日期平移 -1 天：总价 2750 元，与基准差 0。差在 R-1：saving=0元（0分） < 阈值 100元（10000分）。

【代价说明】
- 调整城市顺序：总价较基准省 500元（50000分）；总时长较基准多 5 分钟；游玩顺序改变，需调整酒店与门票预订。（逐字引用工具 `recommendation.costSummary`）每城停留夜数：杭州 3 晚、西安 3 晚，未减少。
- 日期平移 +1 天：省 200 元（`delta.price` = -200）；总时长差 -5 分钟（`delta.durationMin` = -5）；出行日期整体平移 +1 天（2026-12-20 → 2026-12-21）；每城停留夜数不变（杭州 3 晚、西安 3 晚）。
- 加中转站 北京：省 150 元（`delta.price` = -150）；总时长差 +150 分钟（`delta.durationMin` = +150）；航段由 3 段增为 4 段（`legs[]`），过境北京不过夜（`nightsPerCity` 中北京 0 晚）；其余无代价。

【日期试算】（无明确日期时按 §4.2 试算了 7 天：锚点 2026-12-20 ±3 天）
- 2026-12-17 未覆盖（no_quote），不代表当天没有更低价。
- 2026-12-18 未覆盖（no_quote），不代表当天没有更低价。
- 2026-12-19 约 820 元（飞猪国内）、2026-12-20 约 800 元（飞猪国内）、2026-12-21 约 700 元（飞猪国内）、2026-12-22 约 690 元（去哪儿低价库）、2026-12-23 约 780 元（飞猪国内）。
- 结论：最便宜 2026-12-22（`cheapestDate`，690 元），次优 2026-12-21（`secondCheapestDate`，700 元）；两者都低于原定的 2026-12-20（800 元）。窗口内 7 天有价 5 天（`coveredCount` 5 / `totalCount` 7）。`deltaVsStartDate` 工具给 0，原因是窗口首日 2026-12-17 未覆盖。

【不确定性】
- 价格来自 2026-12-05 10:12 的查询报价，不保证可出票，实际以出票页为准。
- 同一航线同一日期多次查询波动在 ±10% 量级，建议文案用「约 X 元」而非「X 元」。
- 起飞前 21 天以上通常已进入价格低位区间，临近起飞（<7 天）价格大概率上涨。
- 本次没有口径可比的报价可以判定「最便宜航班」；上面按价格高低列出，并标注了各自的渠道与口径。
- 缺席的渠道没有参与本次比价，缺席不等于没有低价。去哪儿列表渠道这次没参与比价——它需要登录态。要现在登录一次吗？登录后能补上完整航班明细。
- 工具返回的 notes 逐条：价格为查询时刻报价，不保证可出票；去哪儿低价库不覆盖新机场，该渠道价格可能偏高；本次查询的航线数超出上限，部分候选可能因查不到价被淘汰。
- 本次比较的总价口径是各段最低价之和（`priceMode` = sum_of_leg_lowest，参考价），不是一张联程票的到手价；方案 `comparable` = false（报价 `priceBasis` = tax_unknown），不能称为「最便宜」。

## 二、逐列取值对照

| 列 | 取自哪个工具的哪个字段 |
|---|---|
| 方案 | `suggest_itinerary_variants` → `data.options[].label`；基准行取 `compare_itinerary_options` → `data.options[].label`（`baselineLabel` = 原方案） |
| 总价 | `data.options[].totalPrice`（基准行同字段）；`priceMode` = `options[].priceMode` |
| 与基准差 | `data.options[].delta.price`（单位元；负数 = 更便宜）；`saving` 同值 |
| 总时长 | `data.options[].totalDurationMin`（分钟）；未知时出参为 null（本场景均非 null） |
| 与基准差（时长） | `data.options[].delta.durationMin`（分钟；已知 0 原样保留） |
| 中转 | 次数 = `data.options[].stopCount`；中转城市 = `options[].transferCities`（本批恒为空数组，实际中转城市取自 `options[].changeSummary`）；中转停留 = `options[].transferDurationMin`（本场景返回 0，见未覆盖清单第 1 条） |
| 城市顺序 | `data.options[].legs[].{dep,arr}` 顺次拼接 |
| 日期 | `data.options[].legs[].date`（基准行同字段） |
| 报价渠道 | `data.options[].legs[].quote.channelLabel`（基准行同字段）；渠道缺席名单 = `coverage.channelsSkipped[].channel` |
| 口径（note） | `data.options[].legs[].quote.note`（逐字原样，未改写）；`quote.kind` = 航班明细价 / 航线级聚合价；`quote.priceBasis` = tax_unknown；`quote.comparable` = false |
| 价格时效 | `legs[].quote.observedAt`（`2026-12-05T10:12:03+08:00` → 文中按 §3.1 写成 2026-12-05 10:12） |
| 结论句 | `data.recommendation.{label,saving,costSummary}` |
| 门槛句 | 本次传给工具的 `constraints`（省 ≥ 100 元、总时长增量 ≤ 180 分钟、中转 90–300 分钟、每城停留 ≥ 12 小时、日期平移 ≤ ±3 天），与文中数字逐字相等 |
| 判定与代价 | `data.options[].{meetsConstraints,violations,needsUserConfirm}`、`options[].delta.{nightsPerCity,totalDays,orderChanged}`、`options[].nightsPerCity`、`options[].totalDays`、`options[].changeSummary` |
| 渠道覆盖 | `data.options[].coverage.{channelsSucceeded,channelsFailed,legsWithoutPrice}`；`search_flights_multi_source` → `data.coverage.{channelsQueried,channelsSucceeded,channelsSkipped}`、`data.notes[]` |
| 不可比与更低价 | `search_flights_multi_source` → `data.cheapest`（本次 null）、`data.cheapestAny`（12-22：去哪儿低价库 690 元 / 航线级聚合价）、`data.quotes[]` |
| 日期试算 | `search_cheapest_dates` → `data.results[].{date,totalPrice,status,reason,channel,quote}`、`data.{cheapestDate,secondCheapestDate,minPrice,deltaVsStartDate,coveredCount,totalCount}` |

## 三、未覆盖场景清单

1. **加中转站类的中转停留时长取不到**：工具 `transferDurationMin` 返回 0、`transferCities` 恒为空数组——首批通道只给逐段报价，不暴露过境停留时长，也没有经停城市列表；夹具只能给逐段报价与逐段飞行时长，所以「中转 90–300 分钟」这条门槛在出参里看不到可核验数值（只能从 `violations` 为空反推已通过）。
2. **国际线（首批拿不到时刻 ⇒ 落「待你确认」档）未覆盖**：夹具没有国际航线数据；`fliggy_intl_calendar` 在国内线被 `coverage.channelsSkipped` 标为 `not_applicable`，`fliggy_intl_detail` 是 experimental 且不在默认渠道集合 ⇒ 「needsUserConfirm=true 候选进待你确认区」这条路径本次没有数据。
3. **去哪儿列表（登录态明细价）全程缺席**：夹具环境无凭证，工具按 `channelsSkipped`（`errorType` = CredentialRequired、`reason` = no_credential）跳过该渠道 ⇒ 没有三渠道同口径并列、也没有「登录后并入」的场景。
4. **其余中转城市未验证**：夹具只给了「加中转站 北京」的拆分航线报价；白名单里的广州/深圳/成都/重庆/昆明/郑州/武汉都没有报价，对应候选按「查不到就淘汰」消失。另外 suggest 单次最多查 24 条航线，工具 notes 已声明「本次查询的航线数超出上限，部分候选可能因查不到价被淘汰」⇒ 中转城市覆盖面本身受航线预算限制。
5. **日期平移只覆盖 ±1 天**：夹具的价格只落在基准日 ±1 天（12-19/12-20/12-21 等），±2、±3 天的候选查不到价被淘汰 ⇒ 「平移 ±3 天仍在 R-9 内」的场景没有数据。
6. **「待你确认」区本次为空**：4 条候选的 `durationKnown` 全为 true、`needsUserConfirm` 全为 false ⇒ 没有一条需要用户拍板的候选。
7. **`compare_itinerary_options` 与 `suggest_itinerary_variants` 对同一候选的判定不一致**：compare 给三条候选都打上「R-7: 国家集合变了：CN → 」（它没有把基准的国家集合传给候选），suggest 则没有该违规（suggest 会传）⇒ 本次只取 compare 的**基准行**数值，候选判定一律以 suggest 为准。
8. **`notes[]` 里同一句重复出现**：行程类工具（`suggest` / `compare`）一次调用给出两条同样的「价格为查询时刻报价，不保证可出票」（两条成功渠道各带一条），而 `search_flights_multi_source` 只给一条 ⇒ 正文只列一次，原样不改写。
