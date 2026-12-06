# 改动清单：首批口径收敛为「只做国内线」（item 21）

> 依据：`docs/handoff-intl-calendar-scope.md`（PM 裁定 ①②③④⑤）。
> 一句话：**首批渠道集合**由「去哪儿低价 + 去哪儿列表 + 飞猪国内 + 飞猪国际日历」收敛为
> 「**去哪儿低价 + 去哪儿列表 + 飞猪国内**」（国内线）；国际日历（`fliggy_intl_calendar`）
> 与国际明细（`fliggy_intl_detail`）**延后、不在首批**；对外不再声称首批支持国际日期级比价。
>
> **未变项（硬约束，本轮一律未动）**：对外响应字段集 / 字段类型 / 嵌套结构 / 判定语义
> （R-1..R-10）/ 逐字话术 / `priceBasis` 与 `comparable` 取值 / 固定文案表取值 /
> 十列表格 / 三段结构 / 用例条数与 🔒 数与追溯矩阵。

## 1. 代码（裁定 ②）

| # | 文件 | 改了什么 | 为什么 | 裁定 |
|---|---|---|---|---|
| 1 | `internal/mcpserver/aggregate.go` | `defaultChannels` **移除** `channelid.FliggyIntlCalendar`，只留 `qunar_lowprice` / `qunar_list` / `fliggy_domestic`；var 上方注释改成「首批只做国内线」 | 首批渠道集合收敛（默认参与比价的渠道必须与首批一致） | 裁定 ②.1 |
| 2 | `internal/channelid/channelid.go` | `FliggyIntlCalendar` 注释改为「飞猪国际低价日历（**延后，不在首批**；无直连适配器）」；`All()` 顺序未动 | 常量只声明渠道身份、**保留**（与 `fliggy_intl_detail` 同构先例）；顺序不动是硬要求 | 裁定 ②.2 |
| 3 | `internal/channel/registry.go` | `ChannelFliggyIntlCalendar` 注释同步加「延后（不在首批）」；**没有**新增 `experimentalChannels` 条目 | 注册表条目保留（常量仍在）；新增 experimental 条目会牵动 L1 断言与验收条目，收益不抵风险 | 裁定 ②.3 |
| 4 | `internal/price/basis.go` | `fliggy_intl_calendar` 的 priceBasis **条目保留**，只加注释「延后（不在首批）」；**四个固定值（kind / priceBasis / comparable / note）与文案一字未改** | 裁定明令「文案与取值一字不改」，`comparable` 公式一个字不许改；二期接通时直接沿用 | 裁定 ②.4 |
| 5 | `internal/channelset/channelset.go` | 注释同步为「`fliggy_intl_calendar` 延后不在首批……首批都没有直连实现」 | 装配层注释与首批口径一致 | 裁定 ②.5 |

**显式点名 `fliggy_intl_calendar` 的行为未变**：`channelid.Valid` 仍为 `true`（显式点名合法），
但因无直连适配器 ⇒ 走既有 `not_applicable` 分支缺席，理由文案沿用既有那一句
「该渠道首批没有直连实现（或本进程未开启真实触网 FLIGHT_MCP_LIVE）」——**没有新造文案**（裁定 ②）。

## 2. 测试（裁定 ④）

| # | 文件 | 改了什么 | 为什么 | 裁定 |
|---|---|---|---|---|
| 6 | `internal/mcpserver/batch3_guard_test.go` | 原用例依赖「默认渠道集合含 `fliggy_intl_calendar`」来验证「null 时长排最后」⇒ 改为**显式点名** `qunar_lowprice` / `fliggy_domestic` / `fliggy_intl_calendar` 三个渠道，桩渠道与排序断言**全部保留** | **没有删断言、也没有放宽断言**；改法是让期望值与新的首批集合自洽，同时保住被测语义 | 裁定 ④ |
| 7 | `internal/mcpserver/default_channels_test.go`（**新增**） | `TestDefaultChannelsAreDomesticOnly`：断言 `defaultChannels` 恰含 `qunar_lowprice` / `qunar_list` / `fliggy_domestic`、**不含** `fliggy_intl_calendar`、无重复、条数相等；`TestExplicitIntlCalendarChannelStillLegal`：断言显式点名仍合法 | 裁定要求新增的回归用例（锁死默认集合，防止国际日历回流） | 裁定 ④ |

> 只把 `fliggy_intl_calendar` 当**通用 fixture 渠道名**用的用例（coverage 行覆盖、apperr 包装等）
> **一律未改** —— 常量仍在，语义不变（裁定 ④）。

## 3. 文档（裁定 ③）

| # | 文件 | 改了什么 | 为什么 | 裁定 |
|---|---|---|---|---|
| 8 | `docs/spec/prd-flight-mcp.md` | **v1.9 → v1.10**。§3.1 标题 + 首批渠道表（`fliggy_intl_calendar` 行移出，新增「延后（不在首批）」小表）+ owner 拍板注 + A 类准入段；§3.2 / §3.3 / §3.5 行加「延后（不在首批）」；§3.6.1 / §3.6.2 首批状态列与表头同步；§4.1 参数说明 + JSON 示例 + 四集合表格（换成实际会出现的国内线组合且自洽）；§4.5 / §4.6 `channels` 数组换成国内线组合；§4.7 说明注 + JSON 示例（**PM 复核后补改**：`supportedChannels` 只列首批三个国内线渠道，`fliggy_intl_calendar` 已移入 `deferredChannels`）；§5.5 / §5.6 / §7.5 / §7.6 国际线口径**保留**并统一加限定「本条为国际线延后时的预置口径，首批只做国内线、不触发」；§1.2 G-8 改「国际线延后」；§8 决策 ① / ⑥；§9 验收条目加「二期接通时的验收口径」括注；§10 新增第 14 条（国际线不在首批范围）；架构图把 `fliggy_intl_calendar` 移到「延后，不在首批」行；变更记录加 v1.10 条目 | 首批支持范围收窄 = **对外承诺变化 ⇒ 版本号 +1**；固定文案**取值一字未改**，只加口径标注 | 裁定 ③ |
| 9 | `docs/spec/skill-flight-price-planner.md` | **v1.6 → v1.7**。版本头 + v1.7 变更记录 + 「与 PRD 的分工」指针切 v1.10；§3.3 表行加「延后（不在首批）」；§5 限定注；§5.1 / §5.3 / §5.4 / §6.3 / §8.2 / §9 SP-10 / §11 D-2 / D-5 同步 | 与 PRD v1.10 口径一致；**§6 逐字话术、§3.3 `note` 列、§8 两个 golden 输出块、R-1..R-10、十列表格与三段结构、SP 编号与映射、F-1..F-8 未动** | 裁定 ③ |
| 10 | `skills/flight-price-planner/SKILL.md` | §0 指针（PRD 当前 v1.10 / 规格当前 v1.7）+ 与规格 v1.7 同形的口径标注 | SKILL.md 是实现物，必须与规格 v1.7 一致 | 裁定 ③ |
| 11 | `reference/channel-facts.md` | §0 总览验证状态改「已验证可用（**接口事实**）**；渠道延后（不在首批）**」；汇总句区分「接口层面可直连」与「Go 侧首批只直连实现两个」；§4 标题 + 四处表行加「延后（不在首批）」 | 首批渠道清单改国内线口径，同时不谎报「接口不可用」 | 裁定 ③ |
| 12 | `reference/channel-facts.yaml` | `meta.go_id_map` **保留** `fliggy_intl_calendar`，新增 `first_batch_channels` / `deferred_channels` 两个子键；`channels:` 下该条加「延后（不在首批）」注释；两处「国际线以 `fliggy_intl_calendar` 为主」加延后括注；`cross_channel.price_normalization.rules` 该条前加注释（**四个固定值一字未改**） | 首批/默认相关字段标「延后（不在首批）」；yaml 契约测试用正则文本解析 ⇒ 只加注释与子键、不动取值 | 裁定 ③ |
| 13 | `README.md` | 「首批只做国内线」提示块（首批三渠道 + 两条延后渠道）；渠道一览表 `fliggy_intl_calendar` 行标「延后（不在首批）」；渠道 ID 命名注标延后；工具表 `search_cheapest_dates` 行与「国际日历不单设工具」注标延后；「首批进入比价的 3 条渠道全部 `comparable=false`」；「国际日历强制串行」条标延后；到手价统一条标延后；指针 PRD v1.9 → v1.10、规格 v1.6 → v1.7；周边目的地比价条指针同步 | Phase 成果段与工具表里涉及首批渠道的表述同步 | 裁定 ③ |
| 14 | `docs/progress-log.md`（本文件所在台账） | Phase 2 / Phase 3 的口径指针同步（规格 v1.6 → v1.7、PRD v1.9 → v1.10）；新增 §6.20 记录本轮拍板与改动面；补一句「历史文档中的国际线表述是当时状态，现行口径见 PRD v1.10」 | 口径指针同步 + 历史文档不动声明 | 裁定 ③ |
| 15 | 用例集（**仓库外**，测试侧文件 `~/.orca/bots/bot-6/flight-mcp-test-cases.md`） | 头部版本 **v4.23 → v4.24**，指针切 **PRD v1.10 / 规格 v1.7**；**用例条数（166）、🔒 数（47）、追溯矩阵（111-111）与判定断言一律未动** | 裁定 ③「连带指针三处都要改，且必须互相对得上」 | 裁定 ③ |

**历史文档一律不改**：`HANDOVER.md`、`reference/python/README.md`、
`docs/flight-mcp-go-plan.md`、`docs/fliggy-*.md` 等是迁移期历史记录；
已在台账写明「历史文档中的国际线表述是当时状态，现行口径见 PRD v1.10」（裁定 ③）。

## 4. 明确未做 / 留给二期

- `fliggy_intl_calendar` 的**直连适配器**未实现（本期只做国内线）。
- `fliggy_intl_detail` 的实现未动（维持二期 experimental、C 类浏览器挑战），本轮只补「与国际日历同属延后」的表述。
- R-10 / `durationKnown` / 国际档位等**国际线判定口径全部保留未删**（二期接通时直接可用），只加「首批不触发」限定。
- `check_channel_health` 的 `supportedChannels` **已按 PM 复核补改**（2026-12-06，PM 指出这是 spec 漏项）：`fliggy_intl_calendar` 从 `supportedChannels` **移到 `deferredChannels`**（与 `fliggy_intl_detail` 同一套标准，延后渠道不再对外声称受支持）；PRD §4.7 说明注 + JSON 示例同步；新增回归用例 `internal/mcpserver/channel_health_scope_test.go` 2 条。`supportedChannels` / `deferredChannels` 两个字段本身、类型与结构未变。
- `experimentalChannels` **未新增** `fliggy_intl_calendar` 条目（避免牵动 L1 断言与验收条目）。
- 国际日历的 300s 令牌桶、7 天窗口等限流机制**未改动**（沿用现状，代码不实现该渠道）。
