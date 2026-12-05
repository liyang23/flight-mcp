# 去哪儿 + 飞猪机票查询 MCP 服务（Python 参考实现）

> **这是参考实现，不是 Phase 2 的交付物。** Phase 2 要用 Go 重写；
> 本目录的价值是**作为接口事实的可执行证据**——`reference/channel-facts.md` 里每条
> 接口契约都能在这里找到对应的实现（文件 + 行号）。
>
> 迁移自 `resource-share` 分支 `feat/qunar-flight-mcp`（提交 `a7a642e`），
> 迁移时间 2026-12-05。迁移时把 `src/qunar_flight/` 扁平化为 `qunar_flight/`，
> 并修正了原文里写死的绝对路径。

## 数据源与能力

| 工具 | 数据源 | 免登录 | 能力 |
|---|---|---|---|
| `search_airports` | 去哪儿 `/touch/api/suggest` | ✅ | 城市名 → 全部机场码（含大兴/浦东/天府） |
| `search_lowest_price` | 去哪儿 `/lowFlightInterface/api/getAsyncPrice` | ✅ | 指定航线+日期的**跨渠道聚合最低价** |
| `search_price_calendar` | 同上 | ✅ | 多日期扫描，找低价日期 |
| `search_flights` | 飞猪 `/searchow/search.htm` | ✅ | **完整航班明细**（航班号/时刻/航站楼/机型/舱位） |
| `search_qunar_flights` | 去哪儿 `/flight/api/touchInnerList` | ⚠️ 需人工登录一次 | 去哪儿自有完整列表 |

> ⚠️ **上表是 Python 参考实现自己的工具名**，与 Phase 2 Go 服务的最终工具名**不是同一套**。
> Go 服务的最终 7 个工具是 `search_flights_multi_source` / `search_airports` /
> `compare_itinerary_options` / `suggest_itinerary_variants` / `search_flight_details` /
> `search_cheapest_dates` / `check_channel_health`，
> **以 Go 注册表 `internal/channel/registry.go` 与 `docs/spec` 的规格为准**（见根目录 `README.md`）。
> 上表保留旧名是因为它描述的是本目录 Python 代码里**真实注册的函数**。

### 为什么去哪儿价格可能低于飞猪

去哪儿聚合多个渠道的报价。实测北京→杭州 2026-12-21：

| 来源 | 最低价 |
|---|---|
| 去哪儿 `getAsyncPrice` | **310** |
| 飞猪 `search.htm` | 330 |

去哪儿给的是跨渠道聚合价，**可能低于任何单一渠道**。反过来，若需要精确的航班号/时刻/航站楼，用飞猪。

---

## 快速开始

```bash
cd reference/python
python3 -m venv .venv
.venv/bin/pip install -e .
```

> 原文这里写的是 `cd qunar-flight` 与绝对路径
> `/Users/liyang129/code/resource-share/qunar-flight/.venv/bin/python`、
> `PYTHONPATH=.../qunar-flight/src` —— **迁移后全部失效**，已改为仓库内相对路径。

### 作为 MCP 宿主运行（stdio）

```bash
.venv/bin/python -m qunar_flight
```

### 在 MCP 宿主中配置

```json
{
  "mcpServers": {
    "qunar-flight": {
      "command": "/path/to/flight-mcp/reference/python/.venv/bin/python",
      "args": ["-m", "qunar_flight"],
      "env": {
        "PYTHONPATH": "/path/to/flight-mcp/reference/python"
      }
    }
  }
}
```

### 命令行直查

```bash
# 去哪儿最低价
.venv/bin/python scripts/qunar_fetch.py --from 北京 --to 杭州 --dates 2026-12-20,2026-12-21

# 飞猪完整列表
.venv/bin/python scripts/fliggy_fetch.py --from 北京 --to 杭州 --date 2026-12-21

# 飞猪国际低价日历（注意：服务端令牌桶强限流，约 5 分钟 1 次）
.venv/bin/python scripts/fliggy_intl_calendar.py --from 北京 --to 东京 --date 2026-12-15
```

> 原文写的是 `../fliggy-flight/scripts/fliggy_fetch.py` —— 迁移后两个脚本都在
> `reference/python/scripts/` 下，相对路径已改为 `scripts/fliggy_fetch.py`。

---

## 工具用法

### `search_lowest_price`

```json
{
  "dep": "北京",
  "arr": "杭州",
  "date": "2026-12-21",
  "all_airports": false
}
```

- `dep` / `arr`：中文城市名或机场三字码
- `all_airports=true`：把两个城市下所有机场组合都查一遍，取最低

返回：

```json
{
  "ok": true,
  "price": 310,
  "flightCode": "PEK_HGH_2026-12-21",
  "hasPrice": true,
  "quote": {"dep": "北京（不限机场）", "arr": "杭州（不限机场）", "price": 310}
}
```

### `search_flights`（完整明细）

```json
{"dep": "北京", "arr": "杭州", "date": "2026-12-21", "max_price": 500, "limit": 20}
```

返回按价格升序的航班列表：

```json
{
  "ok": true,
  "count": 12,
  "minPrice": 330,
  "flights": [{
    "flightNo": "CZ8853", "airline": "南方航空",
    "depAirport": "PKX", "depTerminal": "T4", "depTime": "2026-12-21 21:30:00",
    "arrAirport": "HGH", "arrTerminal": "T4", "arrTime": "2026-12-21 23:35:00",
    "stops": "0", "flightType": "波音737-800", "cabinType": "经济舱",
    "price": 330
  }]
}
```

### `search_qunar_flights`（去哪儿自有列表）

```json
{"dep": "北京", "arr": "杭州", "date": "2026-12-21"}
```

首次调用会**弹出浏览器窗口**，需人工完成登录：

1. 点击「获取验证码」并**拖动滑块**
2. 输入手机收到的**短信验证码**
3. 登录成功后自动继续

登录态通过浏览器 profile 持久化在 `~/.qunar-flight/profile`，后续调用自动复用。
若返回 `errorType=LoginRequired`，重新调用本工具即可再次引导登录。

> 需要额外依赖：`pip install playwright && playwright install chrome`
>
> ⚠️ 已知问题：**代码里的默认 profile 路径 `~/.qunar-flight/profile` 与实验期实际使用的
> 临时 profile 目录并不一致**，复用状态未经实测验证。详见 `HANDOVER.md` 的已知坑清单。

---

## 已知限制

### 去哪儿低价库的覆盖缺口

低价库只收录**主流机场 + 有客流的航线**：

| 城市 | 有价 | 无价 |
|---|---|---|
| 北京 | `PEK` 首都 | `PKX` 大兴 |
| 上海 | `SHA` 虹桥 | `PVG` 浦东 |
| 成都 | `CTU` 双流 | `TFU` 天府 |
| 广州↔深圳 | — | 双向皆 MISS（城际短途） |

**后果**：北京大兴出发的真实低价，去哪儿低价接口给不出来（但飞猪完整列表能给）。
用 `all_airports=true` 会尽量覆盖，但仍可能 MISS。

### `flightCode` 必须是机场三字码

低价库只认 `PEK_HGH_2026-12-21` 这种**机场码**格式。
传城市聚合码（`BJS`、城市义的 `SHA`）会全部 MISS。

### 去哪儿列表接口强制登录

签名已完整逆向（见 `docs/qunar-flight-feasibility.md`），但服务端在业务逻辑之前
就要求有效登录会话：签名正确但未登录时返回 `code=8`（前端 `redirectToLogin()`）。
滑块验证必须人工完成，无法纯服务端自动化。

### 价格时效性

- 接口返回的是**当前报价**，不保证可出票
- 价格有实时波动（实测同一航线几分钟内 310↔420）
- 建议查询频率控制在分钟级

---

## 项目结构

```
reference/python/
├── qunar_flight/
│   ├── qunar_client.py     去哪儿免签名客户端（价格 + 城市解析）
│   ├── fliggy_client.py    飞猪完整列表客户端
│   ├── qunar_session.py    去哪儿登录态会话（浏览器签名 oracle）
│   └── server.py           MCP 工具注册
├── scripts/
│   ├── qunar_fetch.py          命令行价格查询
│   ├── fliggy_fetch.py         命令行完整列表查询
│   └── fliggy_intl_calendar.py 命令行国际低价日历查询
├── tests/                  单元测试（离线夹具）+ 实时冒烟测试
├── pyproject.toml
├── requirements.txt
└── requirements-dev.txt
```

> 迁移时把原来的 `src/qunar_flight/` 扁平化到 `qunar_flight/`，
> 并同步修正了 `pyproject.toml` 的 `packages.find.where` 与 `pytest` 的 `pythonpath`。

---

## 测试

```bash
# 单元测试（离线，不触网）
.venv/bin/python -m pytest tests/ -q

# 实时冒烟测试（会访问真实网络，默认跳过）
.venv/bin/python -m pytest tests/ -m live -v
```

---

## 免责声明

本服务仅做**价格与航班信息查询**，不涉及下单、支付、占座。
所查询的第三方接口为去哪儿/飞猪的内部接口，参数或路径可能随其版本变更，
生产使用需做好异常兜底。价格以航司与出票平台实际为准。
