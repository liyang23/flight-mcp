# skills

`flight-price-planner` —— 跨渠道机票比价与行程票价建议 skill，已落地于 [`flight-price-planner/SKILL.md`](flight-price-planner/SKILL.md)。

## 依赖的 MCP 工具（8 个）

| 工具 | 用途 |
|---|---|
| `search_flights_multi_source` | 多渠道航班聚合、到手价统一、按价升序 |
| `search_flight_details` | 单条航线的完整航班明细 |
| `search_airports` | 城市名 → 城市码 + 全部机场码 |
| `search_cheapest_dates` | 每日最低价序列（国际线走此工具） |
| `compare_itinerary_options` | 行程方案对比（换日期 / 换中转站 / 经停顺序） |
| `suggest_itinerary_variants` | 行程变体建议（周边更便宜目的地、经停顺序调优） |
| `check_channel_health` | 各渠道可用性 / 限流 / 凭证状态 |
| `reauth_channel` | 引导用户浏览器登录、刷新指定渠道凭证（不接受 cookie 参数） |

> ⚠️ **工具名以 Go 注册表 `internal/mcpserver/tools.go` 与 `internal/channel/registry.go` 为准。**
> 早期草稿里的 `compare_prices` / `search_price_calendar` / `search_flights` /
> `search_lowest_price` / `search_qunar_flights` **已作废**，不要实现，也不要在文档里再引用。

## 口径来源

| 文件 | 管什么 |
|---|---|
| `docs/spec/prd-flight-mcp.md` | 判定口径（阈值、报价模型、价格口径、错误语义、工具契约）——**权威** |
| `docs/spec/skill-flight-price-planner.md` | skill 侧怎么用这些口径（调用什么、拿什么字段、怎么呈现、逐字话术） |
| `reference/channel-facts.yaml` | 渠道事实（`kind` / `priceBasis` / `comparable` / `note` / `detailLevel`） |

SKILL.md 里的**逐字话术**与 `reference/channel-facts.yaml` 的 `note_detail` 分工：话术照抄规格 §6，`note_detail` 是解释性补充、**不进 skill 输出**。
