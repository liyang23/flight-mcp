# skills

Phase 3 将在此落地 `flight-price-planner` skill（行程规划 + 机票比价；无固定日期时微调行程找最低价）；当前阶段仅占位。

## 依赖的 Phase 2 MCP 工具（最终 7 个）

| 工具 | 用途 |
|---|---|
| `search_flights_multi_source` | 多渠道航班聚合、到手价统一、按价升序 |
| `search_airports` | 城市名 → 城市码 + 全部机场码 |
| `compare_itinerary_options` | 行程方案对比（换日期 / 换中转站 / 经停顺序） |
| `suggest_itinerary_variants` | 行程变体建议（周边更便宜目的地、经停顺序调优） |
| `search_flight_details` | 单条航线的完整航班明细 |
| `search_cheapest_dates` | 每日最低价序列（国际线走此工具，内部标 experimental） |
| `check_channel_health` | 各渠道可用性 / 限流 / 凭证状态 |

> ⚠️ **工具名以 Go 注册表 `internal/channel/registry.go` 与 `docs/spec` 的规格为准。**
> 早期草稿里的 `compare_prices` / `search_price_calendar` / `search_flights` /
> `search_lowest_price` / `search_qunar_flights` **已作废**，不要实现，也不要在文档里再引用。
> 国际日历不单设工具，走 `search_cheapest_dates` 内部标 experimental。
