# flight-mcp

多渠道机票价格查询 MCP 服务（Go 版），并配套一个「行程规划 + 机票比价」的 skill。

> **当前阶段：Phase 1 / 2 / 3 全部落地 ✅**
> - **Phase 1** 素材与接口契约迁移（`reference/channel-facts.md` / `.yaml`）
> - **Phase 2** Go 版 MCP 服务（`cmd/` + `internal/`，8 个工具）
> - **Phase 3** skill（`skills/flight-price-planner/SKILL.md`）
>
> 权威口径：PRD `docs/spec/prd-flight-mcp.md`（v1.9）→ skill 规格 `docs/spec/skill-flight-price-planner.md`（v1.6）。

---

## 一、这个项目要解决什么

给定一条航线（出发地 → 目的地）和日期，**同时查多个渠道的价格，按最低价排序**；
在用户**没有指定固定日期**时，还能通过微调行程（换日期、换中转站、调整经停顺序）
找出更便宜的方案。

典型场景（来自 owner 的原始描述）：

| 场景 | 期望行为 |
|---|---|
| 「北京 → 杭州，12 月 21 日走」 | 多渠道查价，给出最低价与可选航班 |
| 「我下周想去首尔，不一定哪天」 | 扫描日期窗口，列出每天的最低价 |
| 「上海-首尔-釜山-上海 这条线路」 | 试算不同经停顺序，**「上海-釜山-首尔-上海」能省 ¥100** |
| 「北京飞曼谷，还有别的更便宜的目的地吗」 | 周边目的地比价（`r.fliggy.com/recommend/inter/nearby`）—— ⚠️ **首批不做**（不在 PRD v1.10 验收范围，代码未实现） |

---

## 二、仓库结构

```
flight-mcp/
├── README.md                     ← 本文件
├── HANDOVER.md                   ← Phase 1 交接文档（迁移背景 / 两条探索线状态 / 已知坑）
├── CHANGELOG.md                  ← 变更记录
├── go.mod / go.sum               ← Go 模块
├── cmd/
│   ├── main.go                   ← MCP 服务入口（stdio / http 两种 transport）
│   └── flightmcp/                ← 服务装配（工具注册、配置装载）
├── internal/
│   ├── apperr/                   ← 对外错误类型与包络
│   ├── channel/                  ← 渠道适配器 + 注册表
│   │   ├── fliggy/               ← 飞猪适配器（domestic / intl-calendar）
│   │   ├── qunar/                ← 去哪儿适配器（lowprice）
│   │   └── registry.go           ← ★ 渠道注册表：事实标识 name ↔ go_id ↔ 适配器
│   ├── channelid/                ← 渠道 ID 与 go_id 定义
│   ├── channelset/               ← 参与比价的渠道集合
│   ├── config/                   ← 配置与环境变量（含凭证路径）
│   ├── coverage/                 ← 渠道覆盖度（成功 / 失败 / 未覆盖）
│   ├── credential/               ← 凭证加载（内存）与脱敏
│   ├── geo/                      ← 城市 / 机场码制转换
│   ├── httpx/                    ← HTTP 客户端（超时 / 重试 / JSONP / 限流）
│   ├── mcpserver/                ← ★ 聚合层、行程工具、出参 schema
│   ├── price/                    ← 价格模型、到手价统一、升序排序
│   ├── redact/                   ← 日志与响应脱敏
│   └── suggest/                  ← 行程变体建议与 R-1..R-10 判定
├── skills/
│   └── flight-price-planner/SKILL.md   ← ★ Phase 3 skill（已落地）
├── scripts/
│   ├── mcp-batch.sh              ← 跑批 / 冒烟脚本（--dry-run / --offline / --authorize-live）
│   ├── x5/                       ← 飞猪国际线 x5 实验脚本 + 抓包证据
│   └── fliggy-intl-playwright/   ← 国际线 Playwright 明细脚本与 cookie 导出
├── reference/
│   ├── channel-facts.md           ★ Go 端口的接口契约（人读版）
│   ├── channel-facts.yaml         ★ Go 端口的接口契约（机器可读版）
│   └── python/                    Python 参考实现（只读参考，不参与运行）
├── testdata/
│   ├── fixtures/                 ← 离线夹具（由 reference/python 夹具转换）
│   └── golden/                   ← 出参 golden 快照
└── docs/                          ← 规格、可行性结论、台账与阶段交接
```

★ = 本阶段最重要的产物。**当前状态**：Phase 1 迁移 ✅ / Phase 2 Go 版 MCP 服务 ✅ / Phase 3 skill ✅。

---

## 三、渠道一览

完整契约见 [`reference/channel-facts.md`](reference/channel-facts.md)（机器可读版：`reference/channel-facts.yaml`）。

| # | 渠道名 | 能力 | 登录 | 签名 | 浏览器挑战 | 限流 | 验证状态 | Go 端口方案 |
|---|---|---|---|---|---|---|---|---|
| 1 | `qunar_airport_suggest` | 城市名 → 机场码枚举 | 否 | 否 | 否 | 未实测到 | **已验证可用** | 直接 HTTP |
| 2 | `qunar_lowprice` | 航线+日期 → 跨渠道最低价 | 否 | 否 | 否 | 分钟级 | **已验证可用** | 直接 HTTP |
| 3 | `fliggy_domestic` | 航线+日期 → 完整航班明细 | 否 | 否 | 否 | 未观察到限流 | **已验证可用** | 直接 HTTP |
| 4 | `fliggy_intl_calendar` | 未来 7 天每日最低价（国际） | 否 | 否 | 否 | **≈5 分钟 1 次** | **已验证可用（接口事实）**；**渠道延后（不在首批）** | 直接 HTTP（强制串行） |
| 5 | `qunar_list` | 去哪儿自有完整列表 | **是** | **是**（Bella） | 滑块+短信 | 未验证 | **部分验证**（签名通过，缺登录态） | **需 sidecar** |
| 6 | `fliggy_intl_poller` | 国际完整航班明细 | 否 | 否 | **是**（x5） | 连续请求即触发风控 | **重放路径已验证被拦**（页面自身发起曾成功） | **需 sidecar / 暂不支持**，标 experimental |

> 6 号的准确口径：**被拦的是「重放 / 合成」请求**；「让真实页面自己发起」曾成功。
> 但那只在 **sidecar 的真实浏览器上下文**里才可能出现，**Go 直连必被拦** ——
> 该渠道标 **experimental，不进自动化验收**。

**一句话**：4 条渠道可以纯 HTTP 直连（**接口层面**；Go 侧首批只直连实现 `qunar_lowprice` / `fliggy_domestic` 两个）；2 条需要浏览器能力，走 sidecar。
**Go 侧不实现浏览器挑战、不复现 Bella 签名**——只做编排与聚合。

> **首批只做国内线**（owner 2026-12-06 拍板，PRD v1.10 §3.1）：首批参与比价的渠道 =
> `qunar_lowprice`（去哪儿低价）+ `qunar_list`（去哪儿列表，有凭证时）+ `fliggy_domestic`（飞猪国内）。
> `fliggy_intl_calendar`（国际日历）与 `fliggy_intl_poller`→`fliggy_intl_detail`（国际明细）**延后、不在首批**。

> **渠道 ID 命名**：**下划线版是 PRD 口径**，测试用例集与研发代码一律用
> `qunar_airport_suggest` / `qunar_lowprice` / `fliggy_domestic` /
> `fliggy_intl_calendar`（延后，不在首批）/ `qunar_list` / `fliggy_intl_poller`（experimental，二期）。
> 连字符版（`qunar-lowprice` 等）只作为历史别名保留，
> 映射表见 `reference/channel-facts.yaml` 的 `meta.channel_id_aliases`
> 与 `reference/channel-facts.md` 第 0 节。
> ⚠️ `docs/fliggy-domestic-feasibility.md` 等是**文档文件名**，不是渠道 ID。
>
> **go_id**：上表是**事实标识 name**；Go 常量 / JSON 输出字段 / 夹具目录名用 **`go_id`**，
> 映射见 `reference/channel-facts.yaml` 的 `meta.go_id_map`。
> 5 条比价渠道的 go_id 与 name 相同，唯一例外是
> `fliggy_intl_poller` → **`fliggy_intl_detail`**；
> `qunar_airport_suggest` 不是比价渠道，**不设 go_id**。

---

## 四、怎么跑

**Go 版 MCP 服务（当前主线）** —— 见 [第九节](#九跑批与冒烟go-版-mcp-服务)：

```bash
cd flight-mcp
go build ./cmd/...          # 构建 MCP 服务
scripts/mcp-batch.sh --dry-run --route 北京:杭州:2026-12-21
```

### 4.1 接进 MCP 宿主（stdio，默认）

```json
{
  "mcpServers": {
    "flight-mcp": {
      "command": "/path/to/flightmcp",
      "env": { "FLIGHT_MCP_LIVE": "1" }
    }
  }
}
```

`FLIGHT_MCP_LIVE=1` 才会注册真实渠道；不设或设 `0` 则注册表为空、零出网（适合先验证连通性）。

### 4.2 接进 MCP 宿主（Streamable HTTP）

```bash
# 必须配 token；未配 ⇒ 拒绝启动（fail closed）
FLIGHT_MCP_TRANSPORT=http \
FLIGHT_MCP_HTTP_TOKEN='<你的随机 token>' \
  ./flightmcp
# 默认监听 127.0.0.1:8080，可用 FLIGHT_MCP_HTTP_ADDR 覆盖
```

宿主侧配置（HTTP 传输）：

```json
{
  "mcpServers": {
    "flight-mcp": {
      "type": "http",
      "url": "http://127.0.0.1:8080",
      "headers": { "Authorization": "Bearer <你的随机 token>" }
    }
  }
}
```

命令行直连（验证用）：

```bash
curl -s -X POST http://127.0.0.1:8080 \
  -H "Authorization: Bearer <你的随机 token>" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1"}}}'
```

> ⚠️ **HTTP 模式为什么必须带 token**：HTTP 会开监听端口（本机任何进程都能连），
> 而 `reauth_channel` 会驱动浏览器抓登录态凭证 ⇒ 不鉴权等于把该能力开放给本机所有进程。
> 鉴权失败一律 401，且不区分「token 错」与「没带 token」。
> **token 绝不落盘、绝不进日志**（与凭证同一条红线）。
>
> **两种传输的工具集、入参、出参、错误语义完全一致** —— 传输方式不影响任何对外契约。

**Python 参考实现**（只读参考，不参与运行）：

```bash
cd reference/python
python3 -m venv .venv
.venv/bin/pip install -e .          # 需要 mcp[cli]>=2.0

# 作为 MCP 宿主（stdio）
.venv/bin/python -m qunar_flight

# 命令行直查
.venv/bin/python scripts/qunar_fetch.py --from 北京 --to 杭州 --dates 2026-12-20,2026-12-21
.venv/bin/python scripts/fliggy_fetch.py --from 北京 --to 杭州 --date 2026-12-21
.venv/bin/python scripts/fliggy_intl_calendar.py --from 北京 --to 东京 --date 2026-12-15   # 国际日历（延后渠道，不在首批）
```

测试：

```bash
.venv/bin/python -m pytest tests/ -q          # 离线夹具，不触网
.venv/bin/python -m pytest tests/ -m live -v   # 实时冒烟，会访问真实网络
```

去哪儿登录态列表需要额外依赖与一次人工登录：
`pip install -e ".[session]" && playwright install chrome`。

> ⚠️ 本仓库**不提供**任何凭证。登录态与 cookie 一律来自仓库外的本地文件。

---

## 五、Phase 2 成果：Go 版 MCP 服务（✅ 已落地）

**目标**：一个 Go MCP 服务，给定航线与日期，查询多渠道价格，**按最低价排序**返回。

### 交付物（实际落点）

| 项 | 说明 |
|---|---|
| `cmd/flightmcp/` + `cmd/main.go` | MCP 服务入口（stdio / Streamable HTTP 两种传输）与装配 |
| `internal/channel/qunar/` | 去哪儿适配器（lowprice） |
| `internal/channel/fliggy/` | 飞猪适配器（domestic + intl-calendar） |
| `internal/channel/registry.go` | **渠道注册表**：事实标识 name ↔ `go_id` ↔ 适配器映射。**MCP 工具名以此为准** |
| `internal/mcpserver/aggregate.go` | 多渠道聚合、去重、**到手价统一**、排序 |
| `internal/mcpserver/itinerary.go` | 行程对比与变体建议的工具层 |
| `internal/price/` | 价格模型、到手价口径（`basis.go`）、**升序排序**（`sort.go`） |
| `internal/suggest/` | 行程变体候选与 R-1..R-10 判定 |
| `internal/geo/` | 渠道无关的城市/机场模型 + 码制转换 + 缓存 |
| `internal/credential/` | 凭证加载（内存）/ 脱敏器（见 `docs/qunar-auth-cookie-design.md`） |
| `internal/httpx/` | HTTP 客户端层：超时 / 重试 / JSONP / 限流（国际日历 300s 令牌桶） |
| `internal/coverage/` | 渠道覆盖度模型（成功 / 失败 / 未覆盖） |
| `internal/channelid/` `internal/channelset/` | 渠道 ID 与渠道集合定义 |
| `internal/apperr/` `internal/redact/` `internal/config/` | 错误类型、脱敏、配置 |
| `testdata/fixtures/` | 由 `reference/python/tests/fixtures/*.json` 转换而来的 Go 夹具 |
| `testdata/golden/` | 出参 golden 快照 |

### MCP 工具（已实现 8 个）

| 工具 | 入参 | 返回 | 主要渠道（go_id） |
|---|---|---|---|
| `search_flights_multi_source` | `dep`, `arr`, `date`, `max_price`, `limit` | **多渠道聚合、到手价统一、按价升序**的航班结果（Python 版没有的能力） | `qunar_lowprice` / `fliggy_domestic` / `qunar_list`（有凭证时） |
| `search_airports` | `city` | 城市码 + 全部机场码 | `qunar_airport_suggest`（非比价渠道） |
| `compare_itinerary_options` | `dep`, `arr`, `date`（或日期窗口） | 行程方案对比：换日期 / 换中转站 / 经停顺序调优后的可比报价 | 聚合层 |
| `suggest_itinerary_variants` | `dep`, `arr`, `date` | 行程变体建议（周边更便宜目的地、更优经停顺序） | 聚合层 + 周边目的地辅助接口 |
| `search_flight_details` | `dep`, `arr`, `date`, `max_price`, `limit` | 单条航线的完整航班明细（航班号 / 时刻 / 航站楼 / 机型 / 舱位） | `fliggy_domestic` / `qunar_list` |
| `search_cheapest_dates` | `dep`, `arr`, `start_date`, `days` | 每日最低价序列 | `fliggy_intl_calendar`（国际线走此工具，内部标 experimental；**该渠道延后、不在首批**） |
| `check_channel_health` | — | 各渠道可用性 / 限流 / 凭证状态 | 全部 |
| `reauth_channel` | `channel` | 引导用户浏览器登录、刷新指定渠道凭证（**不接受 cookie 参数**） | `qunar_list` |

> ⚠️ **工具名以 Go 注册表 `internal/mcpserver/tools.go` 与 `internal/channel/registry.go` 为准。**
> 早期草稿里的 `search_lowest_price` / `search_price_calendar` / `search_flights` /
> `search_qunar_flights` / `compare_prices` **已作废**，不要实现，也不要在文档里再引用。
> 国际日历不单设工具，走 `search_cheapest_dates` 内部标 experimental（**该渠道延后、不在首批**）。

### 关键设计约束（来自实测，务必遵守）

1. **到手价统一**：`fliggy_intl_calendar`（延后渠道，`price + tax`）与 `fliggy_intl_detail`
   （`adultPrice + adultTax`，`experimental`）的价格需要自己加税；其余渠道的 `price` 直接当作到手价。
2. **可比性另算**（与「到手价怎么算」是两件事）：判据是
   `comparable = (kind == flight_detail && priceBasis == tax_included)`，
   权威定义在 `reference/channel-facts.yaml` 的 `meta.comparable_formula`。
   按此判据，当前**首批进入比价的 3 条渠道全部 `comparable=false`**：
   - `qunar_lowprice`（及延后渠道 `fliggy_intl_calendar`）是**航线级 / 日期级最低价**（无航班明细），
     与具体航班价不同源；且低价库对 `PKX` / `PVG` / `TFU` 等新机场**查不到**，会系统性偏高，
     混排会把「查不到」误读成「更贵」；
   - `fliggy_domestic` / `qunar_list` 的**含税口径尚未实测确证**（`verified: false`）。

   第 5 条 `fliggy_intl_detail`（`experimental`、不进自动化验收）按公式 `comparable=true`
   （明细级 + 含税总价），但那只是**口径声明**：**不得参与 cheapest 结论**、不得写进必过用例。

   `comparable=false` 的报价**仍出现在按价格升序的列表里**，只是**不进入 cheapest 结论** ——
   它不表示不可用、不可显示。详见 `reference/channel-facts.md` §7.1。
3. **区分「无数据」与「失败」**：结果模型至少要能区分 `ok / no_data / blocked / error`。
4. **国际日历强制串行**：全局令牌桶，冷却 300s；连续两次失败判定为「无数据」并缓存（**该渠道延后、不在首批**）。
5. **城市码三套体系**：去哪儿（IATA 机场码）、飞猪（自有城市码）、IATA —— 必须由适配层转换，
   上层行程逻辑不许直接碰各家码。
6. **价格字段类型不统一**：`qunar_lowprice` 是 **string**，`fliggy_domestic` 是 **int 或 string**，
   `fliggy_intl_calendar`（延后）是 **float**，`fliggy_intl_detail` 是 **int（单位分）** ——
   统一用一个 `toInt/toFloat` 辅助。
7. **批次上限 25**：`qunar_lowprice` 批量超限会被静默丢弃。

### 明确不做

- ❌ 不复现 Bella 签名（自研加密 `enhanceBase`/`nonSecure`/`buildBParam`）
- ❌ 不实现 x5 / 滑块 / 人机验证
- ❌ 不做下单、支付、占座

---

## 六、Phase 3 成果：skill（✅ 已落地）

**目标**：一个把「行程规划」与「机票价格」结合起来的 skill。
用户给出行需求，skill 组合调用 MCP 工具给出推荐；
**当用户没有固定日期时，主动微调行程找更便宜的方案**。

- 落地位置：`skills/flight-price-planner/SKILL.md`（规格 v1.7 = `docs/spec/skill-flight-price-planner.md`）
- 依赖：Phase 2 的 8 个 MCP 工具（尤其 `compare_itinerary_options` 与 `search_cheapest_dates`）
  ——**工具名以 Go 注册表 `internal/mcpserver/tools.go` 与 `internal/channel/registry.go` 为准**
- 能力点：
  - 换日期比价（国际线靠 `fliggy_intl_calendar` 的 7 天窗口 —— **该渠道延后、不在首批**）
  - 换中转站比价（靠 `fliggy_domestic` 的经停字段 + 组合查询）
  - 经停顺序调优（`上海-首尔-釜山-上海` → `上海-釜山-首尔-上海`）
  - 周边更便宜目的地（`r.fliggy.com/recommend/inter/nearby`）—— ⚠️ **首批不做**（不在 PRD v1.10 / 规格 v1.7 范围，代码未实现）
- 已验证：`docs/skill-e2e-sample.md` —— 离线夹具回放驱动**真实 MCP 工具**跑通一次，
  三类建议各 1 条（加中转站 / 改顺序 / 日期平移）+ 十列齐全 + 7 天日期试算。

---

## 七、凭证红线（硬约束）

- **仓库里不放任何真实凭证**：cookie、token、`x5secdata`、浏览器 profile 一律不入库。
- 仓库根 `.gitignore` 已显式排除：`cookie.txt`、`cookies.txt`、`chrome_cookies.json`、
  `ck_raw.json`、`ck.db`、`chrome_prof/`、`qn_profile*/`、`*.cookies.json`、`credentials/`、
  `out/`、`profile/`、`node_modules/` 等。
- 需要凭证时**只指向仓库外的本地文件**（环境变量给路径），例如：
  - `FZ_COOKIE_FILE` / `FZ_PROFILE_DIR` / `FZ_OUT_DIR`（`scripts/x5/` 下的实验脚本）
  - `QUNAR_PROFILE_DIR`（Python 参考实现，默认 `~/.qunar-flight/profile`）
- 迁移进仓库的抓包记录**只保留字段名，值一律 `<REDACTED>`**。
- 详见 `docs/qunar-auth-cookie-design.md`（Phase 2 的凭证生命周期设计）。

---

## 八、免责声明

本项目仅做**价格与航班信息查询**，不涉及下单、支付、占座。
所查询的第三方接口为去哪儿 / 飞猪的内部接口，参数或路径可能随其版本变更，
生产使用需做好异常兜底。价格以航司与出票平台实际为准。

---

## 九、跑批与冒烟（Go 版 MCP 服务）

> 本节命令驱动的是 **Go 版服务**（`cmd/flightmcp`，stdio + JSON-RPC）。
> 第四节那段 Python 参考实现**只读参考、不参与运行**，两者不要混为一谈。

### 9.1 两个脚本

| 脚本 | 作用 | 是否联网 |
|---|---|---|
| `scripts/mcp-batch.sh` | 跑批：按固定航线 / 日期查多渠道价格，按 `totalPrice` 升序打印 | 默认 `--dry-run` **零出网**；`--offline` 零出网；只有 `--authorize-live` 才联网 |
| `scripts/smoke-live.sh` | 触网冒烟：逐渠道验证能否真的打通上游 | **联网**，且默认拒绝执行（需授权） |

### 9.2 跑批命令

```bash
# ① 只看将要发出的 JSON-RPC 请求：不启动服务进程、零出网
scripts/mcp-batch.sh --dry-run --dep 北京 --arr 杭州 --date 2026-12-21

# ② 起服务跑一遍完整流程，但 FLIGHT_MCP_LIVE=0 ⇒ 不发起任何上游请求
scripts/mcp-batch.sh --offline --route 北京:杭州:2026-12-21 --route 上海:首尔:2026-12-21

# ③ 真实触网：双闸门，且只在 owner 于台账 item 15 授权后使用
FLIGHT_MCP_LIVE_AUTHORIZED=1 scripts/mcp-batch.sh --authorize-live --dep 北京 --arr 杭州 --date 2026-12-21
```

参数表（`--help` 有完整版）：

| 参数 | 说明 | 默认 |
|---|---|---|
| `--dry-run` | 只打印将要发出的 JSON-RPC 帧，不启动服务、不联网 | 默认模式 |
| `--offline` | 启动服务跑完整流程，`FLIGHT_MCP_LIVE=0`，不发起上游请求 | — |
| `--authorize-live` | 允许真实触网（`FLIGHT_MCP_LIVE=1`），需配合 `FLIGHT_MCP_LIVE_AUTHORIZED=1` | 关 |
| `--dep` / `--arr` | 出发 / 到达城市名或三字码 | `北京` / `杭州` |
| `--date` | 出发日期 `YYYY-MM-DD` | 今天 +30 天（要复现就显式钉死） |
| `--route` | 跑批路由 `dep:arr:date`，可重复 | — |
| `--channels` | 参与比价的渠道子集，逗号分隔 | 服务端默认集合 |
| `--tool` | `search_flights_multi_source`（默认）/ `search_airports` / `check_channel_health` | — |
| `--limit` / `--max-price` / `--cabin` / `--trip-type` / `--adult` | 比价入参 | `30` / — / — / `oneway` / `1` |
| `--timeout` | 服务进程超时秒数 | `30` |
| `--json` | 逐路由输出原始响应包络 JSON（供其它脚本消费） | 关 |
| `--bin` / `--rebuild` | 指定可执行文件 / 强制重编译 | 自动 `go build` 到 `~/.cache/flight-mcp/` |

### 9.3 输出长什么样

`--dry-run` 的真实输出（逐行 JSON-RPC 帧，可直接粘给任意 MCP 宿主）：

```
=== 将要写入 cmd/flightmcp（stdio）的 JSON-RPC 帧（逐行）===
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"mcp-batch","version":"1.0.0"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_flights_multi_source","arguments":{"dep":"上海","arr":"首尔","date":"2026-12-21","tripType":"oneway","passengers":{"adult":1},"limit":30}}}

=== 每个路由的 tools/call 入参（search_flights_multi_source）===
[1] 上海 -> 首尔  2026-12-21
{
  "dep": "上海",
  "arr": "首尔",
  "date": "2026-12-21",
  "tripType": "oneway",
  "passengers": {
    "adult": 1
  },
  "limit": 30
}

=== --dry-run 结束：未启动服务进程，未发出任何网络请求 ===
```

`--offline` / `--authorize-live` 的结果是**每个路由一段**：报价按 `totalPrice` 升序列出
（序号、渠道、总价、是否 `comparable`、航班号、航线、报价种类），后面跟两行
覆盖情况（`channelsQueried / channelsSucceeded / channelsFailed / channelsSkipped`）
与「最便宜」。注意「最便宜」**只收 `comparable=true` 的报价** ——
不可比的报价仍列在表里，但按 PRD §7.6 不进 cheapest 结论。

### 9.4 联网与授权前提

> ### ⚠️ 先说清楚：**配额是开发期纪律，不是产品限制**
>
> 仓库里的 `docs/upstream-quota.json` + `scripts/upstream-quota.sh` 是**开发/测试期**
> 给自己上的门禁 —— 防止调试时反复重跑把上游打爆（2026-12-11 曾超支 6 倍）。
>
> **Go 服务本身完全不读这个账本**（`grep -rn 'quota' internal/ cmd/` 为空）
> ⇒ **服务发布后，最终用户调工具不受任何配额限制，一直可用。**
>
> 产品该有的限流是**上游自己的策略**（见下表与 PRD §3.1 / §7.1）：
> 渠道内串行 + TTL 缓存 + 429 退避 + `RateLimited` 错误类型 —— 这些都在服务里实现了。
>
> | 别混淆 | 说明 |
> |---|---|
> | **配额**（`upstream-quota.json`） | ❌ 不是产品功能。开发期账本，服务不读 |
> | **上游限流**（去哪儿/飞猪的真实策略） | ✅ 产品必须处理。服务已实现（串行/缓存/退避/429） |
>
> 所以：**如果你是在用服务，不需要关心配额**；只有**改代码 + 发真实请求**时才受它约束。

| 模式 | 是否发起上游请求 | 前提 |
|---|---|---|
| `--dry-run` | **否**（连服务进程都不启动） | 无 |
| `--offline` | **否**（`FLIGHT_MCP_LIVE=0` ⇒ 渠道注册表为空） | 无 |
| `--authorize-live` | **是** | `--authorize-live` **且** `FLIGHT_MCP_LIVE_AUTHORIZED=1`，且 owner 已在台账 item 15 授权 |

冒烟脚本 `scripts/smoke-live.sh` 默认**拒绝执行**（退出码 3），三个前提同时满足才跑：

1. owner 在台账 item 15 明确授权真实触网；
2. 命令行带 `--authorize`；
3. 环境变量 `FLIGHT_MCP_LIVE_AUTHORIZED=1`。

```bash
FLIGHT_MCP_LIVE_AUTHORIZED=1 scripts/smoke-live.sh --authorize --date 2026-12-21
```

冒烟脚本只检查凭证目录 / 文件的**路径与权限**，不读、不打印凭证明文；
真实响应正文**只打到 stdout**，不落盘、不入库、不进夹具。

> **开发期才需要跑的配额门禁**（产品化时可整体移除）：
>
> ```bash
> scripts/upstream-quota.sh check  --channel qunar_list --count 1   # 发请求前
> scripts/upstream-quota.sh record --channel qunar_list --count 1   # 发完登记
> scripts/upstream-quota.sh status                                  # 看账
> ```

### 9.5 复现方式

同一份航线 / 日期 + 同一份源码 ⇒ 同一份请求。编译产物默认放在仓库外的
`~/.cache/flight-mcp/flightmcp`（`--rebuild` 强制重编译，`--bin` 可指向任意
已编译的 `cmd/flightmcp`）。
