# 渠道接口事实清单（Go 端口契约）

> **这份文档是 Go 版 MCP 服务的唯一接口契约来源。** Phase 2 实现时不需要读 Python 源码，
> 照着本文件 + `channel-facts.yaml`（同字段的机器可读版）即可实现与写测试。
>
> - 事实来源：`resource-share` 分支 `feat/qunar-flight-mcp`，提交 `a7a642e` + `aa4f37a`（2026-12-04/05 实测）
> - 参考实现：`reference/python/`（原 Python MCP 服务，**只读参考，不参与 Phase 2 运行**）
> - 迁移时间：2026-12-05
> - 迁移时的脱敏：文档中引用的实时会话取值（`JSESSIONID` / `piccolo` / `shirley` / `__m__`）
>   已替换为 `<REDACTED>` 或格式占位，**接口结构、参数名、字段名、类型全部保留**。
>
> **验证状态取值定义**
>
> | 值 | 含义 |
> |---|---|
> | `已验证可用` | 有实测请求-响应证据，字段结构已核对 |
> | `已验证被拦` | 明确复现出被风控/限流/登录墙挡住，无法拿到目标数据 |
> | `未验证` | 代码路径存在但缺少实测证据，或结论依赖未完成的步骤 |
> | `部分验证` | 链路某一环验证通过，但端到端未打通 |

---

## 0. 渠道总览

| # | 渠道名（事实标识 name） | Go 侧 ID（go_id） | 能力 | 登录 | 签名 | 浏览器挑战 | 限流 | 验证状态 | Go 端口方案 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | `qunar_airport_suggest` | —（非比价渠道） | 城市名 → 机场码枚举 | 否 | 否 | 否 | 无实测限制 | **已验证可用** | 直接 HTTP |
| 2 | `qunar_lowprice` | `qunar_lowprice` | 航线+日期 → 跨渠道最低价 | 否 | 否 | 否 | 分钟级 | **已验证可用** | 直接 HTTP |
| 3 | `fliggy_domestic` | `fliggy_domestic` | 航线+日期 → 完整航班明细 | 否 | 否 | 否 | 未观察到限流 | **已验证可用** | 直接 HTTP |
| 4 | `fliggy_intl_calendar` | `fliggy_intl_calendar` | 未来 7 天每日最低价（国际） | 否 | 否 | 否 | **约 5 分钟 1 次** | **已验证可用（接口事实）**；**渠道延后（不在首批）** | 直接 HTTP（强制串行） |
| 5 | `qunar_list` | `qunar_list` | 去哪儿自有完整列表 | **是** | **是**（Bella） | 滑块 + 短信 | 未验证 | **部分验证**（签名通过，缺登录态） | **需 sidecar** |
| 6 | `fliggy_intl_poller` | **`fliggy_intl_detail`** | 国际完整航班明细 | 否 | 否 | **是**（阿里 x5） | 连续请求触发风控 | **已验证被拦**（重放路线） | **需 sidecar**，且只有限定形态可用 |

**汇总**：4 条渠道可以纯 HTTP 直连（**接口层面**；Go 侧首批只直连实现 `fliggy_domestic` / `qunar_lowprice` 两个，`fliggy_intl_calendar` **延后、不在首批**）；2 条渠道需要浏览器能力（Go 侧走 sidecar）。
其中 5 号「签名链路已逆向清楚但服务端要求登录」，6 号「页面自身请求可成功、手工重放被拦」，
两者的可自动化形态都依赖真实浏览器 → **Go 侧不重写浏览器挑战**。

> **go_id 是 Go 侧与测试侧唯一要用的渠道 ID。**
> 上表「渠道名」是**事实标识 name**（描述这个接口是什么），
> `go_id` 是**产品 ID**（Go 常量 / JSON 输出字段 / 夹具目录名），
> 两者由 `channel-facts.yaml` 的 `meta.go_id_map` 显式映射。
> 唯一不同的一条是 6 号：`fliggy_intl_poller`（name）→ `fliggy_intl_detail`（go_id）。
> 1 号 `qunar_airport_suggest` 不是比价渠道，落在 Go 的 `internal/geo` 与 `search_airports`，
> 不进 `channelsOk` / `channelsSkipped` / `channelsFailed`，**不设 go_id**。

### 渠道 ID 命名约定

**下划线版是 PRD 口径，测试用例集与研发代码一律用下划线版。**
连字符版只作为历史别名保留（`channel-facts.yaml` 的 `id_aliases` 字段已登记），
便于对账早期文档与外部材料。

| 渠道 ID（PRD，下划线） | 历史别名（连字符） | go_id | 端点 |
|---|---|---|---|
| `qunar_airport_suggest` | `qunar-airport-suggest` | —（非比价渠道） | `GET https://m.flight.qunar.com/touch/api/suggest` |
| `qunar_lowprice` | `qunar-lowest`（Phase 1 初稿）、`qunar-lowprice`（PRD 草稿） | `qunar_lowprice` | `POST https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice` |
| `fliggy_domestic` | `fliggy-domestic` | `fliggy_domestic` | `GET https://sjipiao.fliggy.com/searchow/search.htm` + `city_search.do` |
| `fliggy_intl_calendar` | `fliggy-intl-calendar` | `fliggy_intl_calendar` | `GET https://r.fliggy.com/cheapestCalendar/pc` |
| `qunar_list` | `qunar-list-session`（Phase 1 初稿）、`qunar-list`（PRD 草稿） | `qunar_list` | `POST https://m.flight.qunar.com/flight/api/touchInnerList` |
| `fliggy_intl_poller` | `fliggy-intl-poller` | **`fliggy_intl_detail`** | `GET https://sijipiao.fliggy.com/ie/flight_search_result_poller.do` |

> ⚠️ **文件名与渠道 ID 不是一回事**：`docs/fliggy-domestic-feasibility.md`、
> `docs/fliggy-international-feasibility.md`、`docs/fliggy-x5-experiment.md`
> 是**文档文件名**（保持连字符），不是渠道 ID。

### 每条渠道都提供的固定字段

`channel-facts.yaml` 里每条渠道都含以下字段，测试侧可直接据此生成夹具与渠道 ID 映射：

| 字段 | 含义 |
|---|---|
| `name` | **事实标识**：这个接口是什么（下划线版，PRD 口径） |
| `id_aliases` | 历史别名（连字符版） |
| `go_id` | **Go 侧 ID**：Go 常量 / JSON 输出字段 / 夹具目录名。**只有 5 条比价渠道有**；`qunar_airport_suggest` 无此字段。映射表见 `meta.go_id_map` |
| `experimental` | 该渠道是否处于实验态。`true` = 标 experimental，**不进自动化验收** |
| `method` / `url` / `query` / `body` | 请求契约 |
| `headers` | 关键 header（含已验证的固定 `Referer` / `User-Agent`） |
| `response` | 响应结构：`fields[]`（路径 + 类型 + 说明）、`price_field`、`price_type`、`currency`、`tax_included`（**上游原始字段**：票面价含不含税；≠ 跨渠道段的 `priceBasis`，见 §7.1）、航司/航班/时刻字段 |
| `auth` | `login_required` / `signature_required` / `browser_challenge_required` |
| `errors[]` | 错误形态：`when` → `code` → `retryable` |
| `risk_control_signals[]` | 风控/限流信号：`signal` → `meaning` |
| `rate_limit` | 限流与冷却（观测值 + 客户端最小间隔 + 建议频率） |
| `validation_status` | 验证状态（见下表） |
| `reference_implementation[]` | Python 参考实现的 `file` + `line` + `what` |
| `go_port` | Go 端口方案：`recommendation`（`direct_http` / `sidecar` / `unsupported`）+ `automated_acceptance`（`included` / `excluded`）+ `reason` + `implementation_notes` |

`validation_status` 的取值（YAML 用英文枚举，中文对照见下表）：

| YAML 值 | 中文 | 含义 |
|---|---|---|
| `verified_working` | 已验证可用 | 有实测请求-响应证据，字段结构已核对 |
| `verified_blocked` | 已验证被拦 | 明确复现出被风控/限流/登录墙挡住 |
| `partially_verified` | 部分验证 | 链路某一环验证通过，但端到端未打通 |
| `unverified` | 未验证 | 代码路径存在但缺少实测证据 |

---

## 1. `qunar_airport_suggest` — 去哪儿城市/机场码解析

### 请求

```
GET https://m.flight.qunar.com/touch/api/suggest?queryWord=<城市名或三字码>
```

**必需 query 参数**

| 参数 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `queryWord` | string | 是 | 城市名（中文）或 IATA 三字码。空值直接报错 |

**关键 header（已验证的固定值）**

```http
User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
Accept: application/json, text/javascript, */*; q=0.01
Accept-Language: zh-CN,zh;q=0.9
Referer: https://m.flight.qunar.com/
```

响应可能是纯 JSON，也可能是 JSONP（`cb(...)`）——解析时两种都要兼容。

### 响应结构

```jsonc
{
  "data": {
    "suggestData": {
      "places": [
        {
          "code": "PEK",            // string，三字码
          "type": 1,                // int：1=城市聚合码，2/7=单个机场，其他=other
          "typeName": "城市",        // string
          "cityName": "北京（不限机场）", // string，type=1/2 用这个
          "airportName": "大兴机场",   // string，type=7 用这个
          "suggestSearch": {
            "searchParam": "北京",    // string
            "isInter": false,       // bool，是否国际城市
            "displayName": "北京",    // string
            "airportCode": "PKX"    // string，仅 type=7 有
          }
        }
      ]
    }
  }
}
```

**语义要点**

- `type=1` 是**城市聚合码**，去哪儿约定等于主机场码：北京→`PEK`、上海→`SHA`、成都→`CTU`、重庆→`CKG`。
- `type=7` 是该城市下的**单个机场**，可拿到大兴 `PKX` / 浦东 `PVG` / 天府 `TFU`。
- 上海的 `type=7` 还会混入非机场条目（`WJB` 金山水上）、深圳混入 `FYG` 码头 / `ZYK` 蛇口邮轮 → **低价库会忽略这些**，枚举时保留但不要拿去查价。
- 查不到且输入不是三字大写 ASCII → 报错。

### 认证 / 签名 / 风控

| 项 | 结论 |
|---|---|
| 需要登录 | 否 |
| 需要签名 | 否 |
| 需要浏览器挑战 | 否 |
| 限流与冷却 | 实测未观察到服务端限流。参考实现客户端侧限速 `min_interval=0.3s`；生产建议按分钟级调用 |

### 错误形态与风控信号

| 触发条件 | 错误码 | 可重试 |
|---|---|---|
| HTTP 非 2xx | `http_error` | 是 |
| 响应体既不是 JSON 也不是 JSONP | `parse_error` | 否 |
| 输入非三字大写 ASCII 且查不到城市 | `invalid_input` | 否 |
| `places` 为空数组 | `no_data` | 否 |

风控信号：响应体以 `<html` 开头（被风控页替换）；响应体长度异常小（< 100B，疑似被限流）。

### 验证状态

**已验证可用** —— 城市枚举结果与真实列表页 DOM 对比一致（PEK/PKX、SHA/PVG、CTU/TFU、SZX 等）。

### Python 参考实现

| 内容 | 位置 |
|---|---|
| URL 常量 | `reference/python/qunar_flight/qunar_client.py:25` |
| header 构造 | `reference/python/qunar_flight/qunar_client.py:170`（`_build_headers`） |
| JSON/JSONP 解析 | `reference/python/qunar_flight/qunar_client.py:213`（`_get_json`） |
| 解析主逻辑 | `reference/python/qunar_flight/qunar_client.py:239`（`resolve`） |
| 取主机场码 | `reference/python/qunar_flight/qunar_client.py:286`（`resolve_primary`） |
| CLI 版本 | `reference/python/scripts/qunar_fetch.py:65`（`resolve_airport`） |
| 测试夹具 | `reference/python/tests/fixtures/qunar.json`（`suggest_beijing` / `suggest_shanghai`） |

### Go 端口建议

**直接 HTTP。** 纯 GET、无签名、纯 JSON/JSONP，无浏览器依赖。
实现要点：① 同时兼容 JSON 与 JSONP 两种包裹；② `type` 映射为 `city/airport/other`；
③ 缓存城市→机场码映射（城市码基本不变），避免每次查询都打两遍接口。

> 本渠道**不是比价渠道**，不设 `go_id`；它落在 Go 的 `internal/geo` 与 `search_airports`，
> 不进 `channelsOk` / `channelsSkipped` / `channelsFailed`。

---

## 2. `qunar_lowprice` — 去哪儿聚合最低价

### 请求

```
POST https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice
Content-Type: application/json
```

**必需 body（结构固定）**

```json
{
  "b": {
    "timeout": 10000,
    "simpleData": "yes",
    "t": "f_urInfo_superLow_async",
    "flightInfo": [
      {"flightCode": "PEK_HGH_2026-12-20", "price": 0, "jumpUrl": "x"}
    ]
  },
  "c": {}
}
```

| 字段 | 类型 | 说明 |
|---|---|---|
| `b.timeout` | int | 固定 `10000` |
| `b.simpleData` | string | 固定 `"yes"` |
| `b.t` | string | 固定 `"f_urInfo_superLow_async"`（接口路由标识） |
| `b.flightInfo[].flightCode` | string | **唯一有意义的字段**，见下方格式 |
| `b.flightInfo[].price` | int | 占位值，传 `0` 即可 |
| `b.flightInfo[].jumpUrl` | string | 占位值，传任意短串即可（参考实现传 `"x"`） |
| `c` | object | 固定空对象 |

**`flightCode` 格式（关键）**

```
<出发机场IATA>_<到达机场IATA>_<YYYY-MM-DD>
例：PEK_HGH_2026-12-20
```

- **必须是机场三字码**，不能是城市聚合码。传 `BJS`、或城市义的 `SHA` → 全部 MISS。
- 批量：一次可带多条 `flightInfo`。**上限 25 条**（参考实现 `BATCH_LIMIT=25`），
  文档实测口径为「约 30 条」——**Go 侧建议按 25 保守切分**，超限部分会被服务端**静默丢弃**（不报错、不返回，表现为该条无价）。

**关键 header**

```http
User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
Accept: application/json, text/javascript, */*; q=0.01
Accept-Language: zh-CN,zh;q=0.9
Referer: https://m.flight.qunar.com/
Content-Type: application/json
```

> 参考实现用 `Referer: https://m.flight.qunar.com/`；
> 早期可行性文档写的是 `Referer: https://m.flight.qunar.com/h5/flight/`。
> **以参考实现的值为准**（它是实际跑通的代码），文档里的那个没有独立验证过。

### 响应结构

```json
{
  "data": {
    "asyncResultMap": {
      "PEK_HGH_2026-12-20": {
        "flightCode": "PEK_HGH_2026-12-20",
        "price": "300"
      }
    }
  }
}
```

| 字段 | 类型 | 说明 |
|---|---|---|
| `data.asyncResultMap` | object | key = 请求的 `flightCode`，value = 该航线当日最低价 |
| `data.asyncResultMap.*.price` | **string** | **十进制整数字符串**，需转 int；空/缺失 → 该条无价（`None`） |

**价格语义**

- 币种：**CNY（人民币）**
- 含税：**是**（去哪儿聚合报价为含税最低价）
- 粒度：只有**当日该机场组合的最低价**，没有航班号、时刻、航站楼、机型
- 时效：当前报价，**不保证可出票**；实测同一航线几分钟内可 310↔420 波动
- 是**跨渠道聚合价**，可能低于任何单一渠道（实测北京→杭州 2026-12-21：去哪儿 `getAsyncPrice` 310 < 飞猪 `search.htm` 330）

**覆盖缺口（硬约束，不是 bug）**

| 城市 | 有价 | 无价 |
|---|---|---|
| 北京 | `PEK` 首都 | `PKX` 大兴 |
| 上海 | `SHA` 虹桥 | `PVG` 浦东 |
| 成都 | `CTU` 双流 | `TFU` 天府 |
| 广州↔深圳 | — | 双向皆 MISS（城际短途不在低价库） |

→ **大兴/浦东/天府出发的真实低价，去哪儿低价接口给不出来**，且低价库也**不收录城际短途**。
需要这些数据只能靠 `fliggy_domestic` 的完整列表自行取 min。

### 认证 / 签名 / 风控

| 项 | 结论 |
|---|---|
| 需要登录 | 否 |
| 需要签名 | **否**（body 里 price/jumpUrl 传占位值即可） |
| 需要浏览器挑战 | 否 |
| 限流与冷却 | 实测连查 3 次结果稳定（价格小幅实时波动）。**建议分钟级**，避免触发风控；客户端侧限速 `min_interval=0.3s` |

### 错误形态与风控信号

| 触发条件 | 错误码 | 可重试 |
|---|---|---|
| HTTP 非 2xx | `http_error` | 是 |
| 响应体不是 JSON | `parse_error` | 否 |
| `data.asyncResultMap` 缺某个 `flightCode` | `no_data` | 否（低价库没这条航线，**不是错误**） |
| `price` 不是可转 int 的字符串 | `parse_error` | 否（按无价处理，不要 panic） |

风控信号：`data` 为空对象或 `asyncResultMap` 整体缺失；响应体以 `<html` 开头；连续高频请求后返回条数骤减。

### 验证状态

**已验证可用** —— 与真实列表页 DOM 对比：广州→西安 329/329 一致；北京→上海 328 vs 330（实时波动）。

### Python 参考实现

| 内容 | 位置 |
|---|---|
| URL 常量 | `reference/python/qunar_flight/qunar_client.py:26` |
| 批量切分与 body 构造 | `reference/python/qunar_flight/qunar_client.py:388`（`_query_flight_codes`） |
| 单航线单日期 | `reference/python/qunar_flight/qunar_client.py:298`（`query_prices`） |
| 全机场组合取最低 | `reference/python/qunar_flight/qunar_client.py:332`（`query_prices_all_airports`） |
| POST 发送与解析 | `reference/python/qunar_flight/qunar_client.py:225`（`_post_json`） |
| CLI 版本 | `reference/python/scripts/qunar_fetch.py:97`（`fetch_prices`） |
| 测试夹具 | `reference/python/tests/fixtures/qunar.json`（`price_two` / `price_empty`） |

### Go 端口建议

**直接 HTTP。** 纯 POST + JSON，无签名、无浏览器依赖。
Go 侧渠道常量 / JSON 输出字段 / 夹具目录名一律用 **go_id `qunar_lowprice`**。
实现要点：
① `price` 是**字符串**必须转 int（用 `strconv.Atoi`，失败按无价处理，**不要 panic**）；
② 批量按 **25** 切分；
③ **无价 ≠ 接口失败**——`asyncResultMap` 里缺 key 就代表该组合低价库没有，
   Go 侧要区分「无价」和「HTTP/解析错误」两种失败，否则上层无法判断要不要换渠道；
④ `all_airports` 语义：两个城市下所有机场两两组合各查一次再取 min，**请求数会平方级放大**，
   要设上限并复用渠道 1 的城市→机场枚举缓存。

---

## 3. `fliggy_domestic` — 飞猪国内完整航班列表

这是两个端点：先解析城市码，再查列表。

### 3.1 城市码解析

```
GET https://sjipiao.alitrip.com/city_search.do
    ?lines=10&_input_charset=utf-8&needProvince=true&q=<城市名>&callback=cb
```

**必需 query 参数**

| 参数 | 值 | 必填 |
|---|---|---|
| `lines` | `10` | 是 |
| `_input_charset` | `utf-8` | 是 |
| `needProvince` | `true` | 是 |
| `q` | 城市名 | 是（中文名必须走本接口） |
| `callback` | `cb` | 是（JSONP 包裹） |

**header**

```http
User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
Accept: application/json, text/javascript, */*; q=0.01
Referer: https://sjipiao.fliggy.com/
```

**响应**（JSONP `cb({...})`）

```json
{
  "userInput": "西安",
  "result": [
    {"cityCode": "SIA", "cityName": "西安", "py": "XiAn", "hasAirport": true, "isProvince": false},
    {"cityCode": "WLP", "cityName": "西安吉拉斯", "py": "XiAnJiLais", "hasAirport": true, "isProvince": false}
  ]
}
```

**⚠️ 城市码 ≠ IATA**：西安 = `SIA`（IATA 是 `XIY`）、首尔用城市级码 `SEL`（不是 `ICN`）、
东京 `TYO`（覆盖全城机场）。直接传 IATA 码会返回
「入参校验失败：出发城市三字码或到达城市三字码查不到城市信息」。
国际线与国内线**共用**这一套 `city_search.do`。

### 3.2 航班列表查询

```
GET https://sjipiao.fliggy.com/searchow/search.htm
    ?tbpm=3&tripType=0
    &depCity=BJS&depCityName=北京
    &arrCity=HGH&arrCityName=杭州
    &depDate=2026-12-05
    &searchSource=99&needMemberPrice=true&_input_charset=utf-8
```

**必需 query 参数**

| 参数 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `tbpm` | string | 是 | 固定 `"3"`。**首次请求会 302 到带 `tbpm=3` 的同一 URL，带上它可直达** |
| `tripType` | string | 是 | `0`=单程，`1`=往返 |
| `depCity` | string | 是 | 飞猪城市码（**不是 IATA**） |
| `depCityName` | string | 是 | **中文城市名**，不传或传错会城市校验失败 |
| `arrCity` | string | 是 | 飞猪城市码 |
| `arrCityName` | string | 是 | 中文城市名 |
| `depDate` | string | 是 | `YYYY-MM-DD` |
| `searchSource` | string | 是 | 固定 `"99"` |
| `needMemberPrice` | string | 是 | 固定 `"true"` |
| `_input_charset` | string | 是 | 固定 `"utf-8"` |

**关键 header**

```http
User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
Accept: application/json, text/javascript, */*; q=0.01
Referer: https://sjipiao.fliggy.com/homeow/trip_flight_search.htm?tripType=0&depCity=BJS&arrCity=HGH&depDate=2026-12-05
```

> `Referer` 必须是**带 tripType/depCity/arrCity/depDate 的结果页 URL**（参考实现动态拼装），
> 不能用固定的 `https://sjipiao.fliggy.com/`。

### 3.3 响应结构

```json
{
  "data": {
    "aircodeNameMap": {"MF": "厦航", "CA": "国航", "CZ": "南方航空"},
    "airportMap": {"PEK": "首都国际机场", "HGH": "萧山国际机场", "PKX": "北京大兴"},
    "depCityCode": "BJS",
    "arrCityCode": "HGH",
    "flight": [
      {
        "flightNo": "CZ8853",
        "airlineCode": "CZ",
        "depAirport": "PKX",
        "depTerm": "T4",
        "depTime": "2026-12-21 21:30:00",
        "arrAirport": "HGH",
        "arrTerm": "T4",
        "arrTime": "2026-12-21 23:35:00",
        "stop": "0",
        "flightType": "波音737-800",
        "cabin": {
          "price": 330,
          "ticketPrice": 330,
          "buildPrice": 190,
          "discount": "8.5",
          "cabin": "Z",
          "cabinClass": 2,
          "specialType": "经济舱",
          "hasMemberPrice": false,
          "agentId": 4968,
          "otaItemId": "…"
        }
      }
    ]
  }
}
```

| 归一化字段 | 原始路径 | 类型 | 说明 |
|---|---|---|---|
| 航班号 | `data.flight[].flightNo` | string | 如 `CZ8853` |
| 航司 | `data.aircodeNameMap[airlineCode]` | string | 取不到时回退 `airlineCode` |
| 出发机场码 / 名 | `depAirport` / `airportMap[depAirport]` | string | |
| 出发航站楼 | `depTerm` | string | 可能为 `"--"` 或空串 |
| 起飞时刻 | `depTime` | string | `YYYY-MM-DD HH:MM:SS` |
| 到达机场码 / 名 | `arrAirport` / `airportMap[arrAirport]` | string | |
| 到达航站楼 | `arrTerm` | string | |
| 到达时刻 | `arrTime` | string | |
| 经停 | `stop` | string | `"0"` = 直飞 |
| 机型 | `flightType` | string | 如 `波音737-800` |
| 舱位 | `cabin.specialType` | string | 如 `经济舱` |
| **价格** | `cabin.price` → `cabin.ticketPrice` → `cabin.buildPrice` | **int**（有的是 string，需转） | 三级回退顺序固定 |
| 折扣 | `cabin.discount` | string | 形如 `"8.5"` |

**价格语义**：币种 **CNY**；接口**没有单独的税费字段**，
展示口径为含税总价（**这一点未单独验证**，Go 侧不要自行拆分税）。

> ⚠️ **未实测确证的假设**：把 `cabin.price` 当作到手价，依赖的是「展示口径为含税总价」这一**未实测确证**的假设。
>
> 这里要分清**三件事**（Go 侧不要混用）：
> 1. **接口可用性** —— 本渠道 `validation_status: verified_working`，接口本身**已验证可用**；
> 2. **到手价口径是否已确证**（`verified`）—— 本渠道 ✅ **`true`**（2026-12-12 实测确证为**不含税**：`tax_excluded`）；
> 3. **是否可比**（`comparable`）—— 由 `meta.comparable_formula` 判定：
>    `comparable = (kind == flight_detail && priceBasis != tax_unknown)`。
>    本渠道 `kind = flight_detail` ✅ 但 `priceBasis = tax_excluded` ❌ → **`comparable = false`**
>    （**确证 ≠ 可比**：公式只认 `tax_included`）。
>
> **`comparable = false` 的含义**：该报价**不参与「严格可比」结论**（**不进入 cheapest**），
> **但仍然出现在按价格升序的列表里**，由固定注记文案说明口径差异：
> **「飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减」**。
> 它**不表示该报价不可用、不可显示或不可比较**。
>
> 上面这段固定注记文案 = 规则里的 **`note`**（逐字等于 PRD §3.2，唯一权威）；
> 本块其余解释 = 规则里的 **`note_detail`**（不进 skill 输出）。两者不要写反（见 §7.1 的文案表）。
>
> 确证含税口径后回填 `priceBasis: tax_included`、`verified: true` 并删除该注记，
> `comparable` 才会变成 `true`（见 §7.1 与 `channel-facts.yaml` 的 `cross_channel.price_normalization`）。

### 认证 / 签名 / 风控

| 项 | 结论 |
|---|---|
| 需要登录 | 否 |
| 需要签名 | 否（无需 mtop sign） |
| 需要浏览器挑战 | 否 |
| 限流与冷却 | **未观察到限流或封禁**：连续 5 次同一航线结果完全一致（49 个航班，最低价 250）；连续 12 次请求（间隔 0.5s）全部成功。**可高频轮询**，但仍建议分钟级以防策略变更 |

### 错误形态与风控信号

| 触发条件 | 错误码 | 可重试 |
|---|---|---|
| HTTP 非 2xx | `http_error` | 是 |
| 响应含「三字码查不到城市信息」 | `invalid_city_code` | 否（传了 IATA 码而非飞猪城市码，或没传中文城市名） |
| 响应含「没有查询到满足您筛选条件的航班」 | `no_data` | 否 |
| `data.flight` 为空数组 | `no_data` | 否 |
| `city_search` 的 JSONP 包裹解析失败 | `parse_error` | 否 |

风控信号：响应体以 `<html` 开头；HTTP 302 且 `Location` 指向 `sjipiao.alitrip.com`（首次请求跳转，补 `tbpm=3` 重试即可）。

### 验证状态

**已验证可用** —— 多航线（北京→杭州、上海→广州、成都→昆明、深圳→西安）
与多日期（2026-12-05 / 10 / 20 / 25）均验证通过。

### Python 参考实现

| 内容 | 位置 |
|---|---|
| URL 常量 | `reference/python/qunar_flight/fliggy_client.py:24`（列表）、`:25`（城市） |
| 城市码解析 | `reference/python/qunar_flight/fliggy_client.py:165`（`resolve_city`）、`:207`（`_city_search`） |
| 列表查询 | `reference/python/qunar_flight/fliggy_client.py:223`（`search_flights`） |
| 响应归一化 | `reference/python/qunar_flight/fliggy_client.py:259`（`normalize_flights`） |
| CLI 版本 | `reference/python/scripts/fliggy_fetch.py:100`（`build_params`）、`:116`（`fetch`）、`:135`（`normalize`） |
| 测试夹具 | `reference/python/tests/fixtures/fliggy.json`（`city_search_xian` / `search_two_flights`） |

### Go 端口建议

**直接 HTTP。** 两个纯 GET、无签名、无浏览器依赖。
Go 侧渠道常量 / JSON 输出字段 / 夹具目录名一律用 **go_id `fliggy_domestic`**。
实现要点：
① 城市码解析返回 **JSONP**，必须剥 `cb(...)` 包裹；
② `depCityName`/`arrCityName` **必须传中文名**——Go 侧应内部维护一份
「飞猪城市码 ↔ 中文名」映射，或每次查询前先调 `city_search.do` 拿名字；
③ **价格是三级回退**（`price` → `ticketPrice` → `buildPrice`）且**可能是 string**，
   Go 侧要写一个统一的 `toInt(opt)` 辅助；
④ 参照实现用 `min_interval=0.3s` 的客户端限速。

---

## 4. `fliggy_intl_calendar` — 飞猪国际低价日历（**延后，不在首批**）

### 请求

```
GET https://r.fliggy.com/cheapestCalendar/pc
    ?bizType=1&searchBy=&depCityCode=BJS&arrCityCode=TYO
    &leaveDate=2026-12-15&calendarType=0&tripType=0
```

**必需 query 参数**

| 参数 | 值 | 必填 | 说明 |
|---|---|---|---|
| `bizType` | `1` | 是 | **国际固定 `1`**；用 `0`（国内）会返回 `success=false` |
| `depCityCode` | 飞猪城市码 | 是 | 与国内同一套 `city_search.do` 解析 |
| `arrCityCode` | 飞猪城市码 | 是 | |
| `leaveDate` | `YYYY-MM-DD` | 是 | 出发日期 |
| `calendarType` | `0` | 是 | `0`=按日价；`1`=网格价（往返） |
| `tripType` | `0`/`1` | 是 | `0`=单程，`1`=往返 |
| `backDate` | `YYYY-MM-DD` | 往返时必填 | 返程日期 |
| `searchBy` | 空串 | 否 | 留空即可 |

**关键 header**

```http
User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
Accept: application/json, text/javascript, */*; q=0.01
Referer: https://sijipiao.fliggy.com/
```

### 响应结构

```json
{
  "success": true,
  "result": [
    {
      "depCityCode": "BJS",
      "arrCityCode": "TYO",
      "leaveDate": "2026-12-15",
      "backDate": null,
      "price": 431.0,
      "tax": 550.0,
      "discount": 0.0,
      "url": "//sijipiao.fliggy.com/ie/flight_search_result.htm?…"
    }
  ]
}
```

| 字段 | 类型 | 说明 |
|---|---|---|
| `success` | bool | `false` = 失败（**多数情况是限流**，不是数据问题） |
| `result` | array | 未来 7 天每日最低价；**`null` 表示失败或该日期段无数据** |
| `result[].leaveDate` | string | `YYYY-MM-DD` |
| `result[].backDate` | string \| null | 往返时有值 |
| `result[].price` | **float** | **票面价**（不含税） |
| `result[].tax` | **float** | **税费** |
| `result[].discount` | float | |
| `result[].url` | string | 下单页 URL（**只做展示，不要用于下单**） |

**价格语义**：币种 **CNY**；**总��� = `price` + `tax`**（国际线税费单列，必须自己加；
`tax` 可能为 null → 按 0 处理）。一次返回**未来 7 天**的每日最低价，**不是航班明细**。

### 认证 / 签名 / 风控

| 项 | 结论 |
|---|---|
| 需要登录 | 否 |
| 需要签名 | 否 |
| 需要浏览器挑战 | 否 |
| 限流与冷却 | **强限流（关键）**：服务端是**令牌桶**，静默约 5 分钟后首次请求成功，**紧接着的第二次立即失败**（`success=false` / `result=null`）；每次成功会**重置冷却窗口**；实测窗口 **4~5.5 分钟**。→ **每约 5 分钟只能查 1 条航线**，必须**串行**、失败后退避到 5 分钟再试 |

**空结果 ≠ 接口不可用**（两种成因必须区分）：

1. 令牌桶耗尽（限流）→ 等待后重试即可
2. 该航线该日期段确实无预置价格 → 重试无用

实践判据（原文结论）：单次失败先等 5 分钟重试；**连续两次失败则判定为无数据**。

### 错误形态与风控信号

| 触发条件 | 错误码 | 可重试 |
|---|---|---|
| `success=false` 且 `result=null` | `rate_limited` | 是（等 300s） |
| 连续两次 `success=false` | `no_data` | 否（判定为该航线该日期段无预置价格） |
| HTTP 非 2xx | `http_error` | 是 |
| 响应体不是 JSON | `parse_error` | 否 |

风控信号：`success=false` 是限流（占绝大多数失败原因），**不是**数据问题；两次连续 `success=false` 时按「限流 vs 无数据」的判据区分。

### 验证状态

**已验证可用**（受强限流约束）。实测 2026-12-15 北京→东京返回 7 天数据，
最低 894、最高 1314（票面价 344/431/520 + 税费 550/550/794）。

### Python 参考实现

| 内容 | 位置 |
|---|---|
| URL 与常量 | `reference/python/scripts/fliggy_intl_calendar.py:29`（`CALENDAR_URL`）、`:41`（`COOLDOWN_SECONDS=300`） |
| header | `reference/python/scripts/fliggy_intl_calendar.py:34` |
| 城市码解析 | `reference/python/scripts/fliggy_intl_calendar.py:60`（`resolve_city`） |
| 单次查询 | `reference/python/scripts/fliggy_intl_calendar.py:81`（`fetch_calendar`） |
| 退避重试 | `reference/python/scripts/fliggy_intl_calendar.py:105`（`fetch_calendar_with_retry`） |
| 归一化（含税费合计） | `reference/python/scripts/fliggy_intl_calendar.py:128`（`normalize`） |
| 真实运行输出 | `scripts/x5/intl_run.log` |

### Go 端口建议

**直接 HTTP，但必须强制串行 + 自建令牌桶。**
理由：接口本身无签名无浏览器挑战，纯 GET 即可。
Go 侧渠道常量 / JSON 输出字段 / 夹具目录名一律用 **go_id `fliggy_intl_calendar`**。
实现要点：
① **一个渠道一个全局冷却门**——不能并发，不能每个 goroutine 各自退避；
② 冷却时长按 300s 起步（实测 4~5.5 分钟，留余量）；
③ **区分「限流」与「无数据」**：连续两次失败判定为无数据并缓存该「航线+日期段」为无价，
   否则上层会一直等 5 分钟，拖垮整个查询链路；
④ 价格是 **float**，且**总价 = price + tax**，不要把 `price` 当成到手价。

---

## 5. `qunar_list` — 去哪儿登录态完整列表

### 请求

```
POST https://m.flight.qunar.com/flight/api/touchInnerList
Content-Type: application/json
```

**body（普通字段 + Bella 签名）**

```json
{
  "arrCity": "杭州",
  "depCity": "北京",
  "from": "touch_index_search",
  "goDate": "2026-12-20",
  "firstRequest": true,
  "startNum": 0,
  "sort": 5,
  "r": 1796396237638,
  "_v": 2,
  "underageOption": "",
  "st": 1796396237637,
  "__m__": "<32 位 hex，随请求变化>",
  "Bella": "<浏览器环境算出的签名>"
}
```

`r` / `st` = 毫秒时间戳；`__m__` 实测**不是服务端必需**（去掉后仍返回 `code=0`/`code=8`）。

**必需 header**

| header | 来源 | 说明 |
|---|---|---|
| `pre` | `window._pt_`（列表页） | **必需**，签名相关 |
| `wps` | 浏览器环境 | 取值 `6`/`12`/`21`，取决于 `navigator.webdriver` |
| `csht` | 浏览器环境 | 必需 |
| （随机名 token 头） | `getRandomKey()` | **6 位 hex 键名**、值任意，如 `09c061`、`3f1e02`、`cc7519`；键名随机 |
| `Cookie` | 浏览器 profile | 含 `JSESSIONID`（登录态载体）+ `QN1`/`ctt_june`/`cs_june`/`quinn` 等 |
| `User-Agent` | 固定 | `Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36` |
| `Content-Type` | 固定 | `application/json` |
| `Accept` | 固定 | `application/json, text/javascript` |
| `Accept-Language` | 固定 | `zh-CN` |
| `Referer` | 固定 | `https://m.flight.qunar.com/ncs/page/flightlist` |
| `Origin` | 固定 | `https://m.flight.qunar.com` |
| `X-Requested-With` | 固定 | `XMLHttpRequest` |

### Bella 签名（已逆向，但**不建议 Go 复现**）

定义在 `https://qimgs.qunarzz.com/pf_piccolo_defense_fe_0001/qlogj.js`（piccolofe 风控 SDK，591KB）。

```
Bella = june_v + '##' + sha1 + '##' + envHash + '##' + nonce + '##' + keyArray

keyArray = 参与签名的字段名，逗号分隔（如 "arrCity,depCity,from,goDate,firstRequest"）
bParam   = 由 keyArray 对应字段值按内部规则拼成（构造方式未还原）
envHash  = enhanceBase(JSON.stringify(envMap), ver)
nonce    = 随机串（不参与服务端校验）
sha1     = SHA1(bParam + envHash + nonce + JSON.stringify(keyArray))
june_v   = '1683616182042'（静态常量，非时间戳）
```

`enhanceBase` / `nonSecure` / `buildBParam` 均为**自研加密模块**，纯 Go 复现成本极高。
`envHash` 前缀在同一环境下稳定（可缓存），尾部随 `piccolo` 时间戳变化。

### 响应结构

```json
{
  "code": 0,
  "ret": true,
  "msg": null,
  "data": {
    "flights": [
      {
        "flightCode": "…", "flightNo": "…",
        "airlineName": "…",
        "depAirportName": "…", "depTerminal": "…", "depTime": "…",
        "arrAirportName": "…", "arrTerminal": "…", "arrTime": "…",
        "duration": "…", "stop": "…", "planeType": "…",
        "price": 330
      }
    ]
  }
}
```

归一化时的**字段名多重回退**（重要）：

| 归一化字段 | 候选原始字段 |
|---|---|
| 航班号 | `flightCode` / `flightNo` / `flightNumber` |
| 航司 | `airlineName` / `airline` |
| 出发机场 | `depAirportName` / `depAirport` |
| 出发航站楼 | `depTerminal` / `depTerm` |
| 到达机场 | `arrAirportName` / `arrAirport` |
| 到达航站楼 | `arrTerminal` / `arrTerm` |
| 航程时长 | `duration` / `flyTime` |
| 经停 | `stop` / `stops` |
| 机型 | `planeType` / `aircraft` |
| 价格 | `price`（int，失败置空） |

**价格语义**：币种 **CNY**，含税。

### 响应码语义（**服务端用 code 掩盖真实原因**，务必区分）

| 码 | 含义 | 触发条件 |
|---|---|---|
| `0` + `ret=true` | 成功 | 签名正确 **且** 登录态有效 |
| `8` | **需登录** | 签名正确，登录态缺失/失效（前端 `redirectToLogin()`） |
| `7` | 触发滑块 | 风控判定需要人机验证 |
| `-1` / `bstatus.code=1999` | 「没有查询到符合条件的航班」 | **实为签名校验失败**（掩盖真实原因） |
| `bstatus.code=10004` | 通用验证码校验 | |
| `bstatus.code=-50` | 「小骆驼累了」 | `gw.flight.qunar.com` 网关参数校验失败 |
| 返回登录页 HTML | 登录态失效 | 响应不是 JSON，`<html`/`<!doctype` 开头 |

### 认证 / 签名 / 风控

| 项 | 结论 |
|---|---|
| 需要登录 | **是**。手机号 + 短信验证码 + **滑块验证**，滑块**必须人工拖动**，无免滑方案 |
| 需要签名 | **是**（Bella） |
| 需要浏览器挑战 | 登录环节有滑块；**滑块通过后签名不再失效**（签名由浏览器算） |
| 限流与冷却 | **未验证**（是否存在账号级 QPS 限流未测）。建议分钟级 |

### 错误形态与风控信号

| 触发条件 | 错误码 | 可重试 |
|---|---|---|
| `code=0` 且 `ret=true` | `ok` | — |
| `code=8` | `login_required` | 否（签名已通过，仅缺登录会话） |
| `code=7` | `human_challenge` | 是（需人工滑块） |
| `code=-1` / `bstatus.code=1999` | `signature_invalid` | 否（服务端用「查不到航班」掩盖签名失败） |
| `bstatus.code=10004` | `captcha_required` | 是 |
| `bstatus.code=-50` | `gateway_param_invalid` | 否 |
| 响应体以 `<html` 开头 | `login_required` | 否（登录态失效，服务端直接下发登录页） |

风控信号：`code=7` → 风控要求滑块；`code=-1`/`1999` → **签名校验失败（不是无航班，别当 no_data 处理）**；
`Bella` / `pre` / 随机 token 头任一缺失 → 签名链路断裂，同样以 `code=-1` 暴露。

### 验证状态

**部分验证** —— 分环节实测结论：

| 环节 | 结果 |
|---|---|
| `window.Bella` 签名 oracle | ✅ 可用 |
| `pre` + 随机 token 头采集 | ✅ 可用 |
| cookie 采集 | ✅ 可用 |
| 纯 HTTP 重放 | ✅ **返回 `code=8`**（= 签名校验已通过，仅缺登录态） |
| 人工完成登录后拿到 `code=0` 与完整 `flights` | ❌ **从未完成**（滑块+短信未走通） |

即：**签名已攻克，卡在登录态**。历史上曾有一次 `code=0` 记录（cookie 含 `JSESSIONID`），但不可复现。

### Python 参考实现

| 内容 | 位置 |
|---|---|
| URL / 列表页 / 登录页常量 | `reference/python/qunar_flight/qunar_session.py:31`（`INNER_LIST_URL`）、`:32`（`LIST_PAGE`）、`:36`（`LOGIN_PAGE`） |
| 浏览器生命周期（Playwright persistent context） | `reference/python/qunar_flight/qunar_session.py:141`（`_ensure_browser`） |
| 人工登录引导 | `reference/python/qunar_flight/qunar_session.py:201`（`ensure_login`） |
| 登录态权威判据（`code=0`） | `reference/python/qunar_flight/qunar_session.py:273`（`has_valid_session`） |
| 列表查询主流程 | `reference/python/qunar_flight/qunar_session.py:288`（`search_flights`） |
| Bella 签名（浏览器内计算） | `reference/python/qunar_flight/qunar_session.py:328`（`_build_body`） |
| 真实请求头采集 | `reference/python/qunar_flight/qunar_session.py:365`（`_collect_headers`） |
| cookie 采集 | `reference/python/qunar_flight/qunar_session.py:391`（`_collect_cookies`） |
| 发送请求 | `reference/python/qunar_flight/qunar_session.py:397`（`_post`） |
| 响应归一化 | `reference/python/qunar_flight/qunar_session.py:424`（`normalize_qunar_flights`） |
| 详细结论文档 | `docs/qunar-login-session.md`、`docs/qunar-flight-feasibility.md` |

### Go 端口建议

**需 sidecar（浏览器），Go 侧只做编排。**
Go 侧渠道常量 / JSON 输出字段 / 夹具目录名一律用 **go_id `qunar_list`**。

理由三条：
1. **签名不可复现**：`enhanceBase`/`nonSecure`/`buildBParam` 是自研加密，纯 Go 复现成本远高于收益；
2. **登录不可自动化**：滑块必须人工拖动 + 短信验证码，任何纯服务端方案都绕不过；
3. **登录态是状态机**：需要持久化 profile、过期检测、人工重新登录的完整流程。

**sidecar 形态**：复用 Playwright（Node）起一个本地 HTTP 服务，
暴露「计算签名 / 取 cookie / 发起列表请求」三个能力，Go 侧通过本地 HTTP 调用。
Python 参考实现（`qunar_session.py`）已经把这套流程跑通，**可直接作为 sidecar 的行为规格**，
移植成 Node 或保持 Python sidecar 均可（Go 侧只认 HTTP 契约）。

**凭证基线（硬约束）**：sidecar **不得把明文 cookie 写进仓库任何目录**；
登录态由浏览器 profile 自身承担，路径走 `QUNAR_PROFILE_DIR` 环境变量
（默认 `~/.qunar-flight/profile`）。Go 侧只持有 profile 目录路径，不持有 cookie 值。

---

## 6. `fliggy_intl_poller` — 飞猪国际航班明细（**重放路径已验证被拦**，`experimental`）

> 这条不是「可用接口」，但必须写进契约：**否则 Go 侧会误以为国际明细可以直连。**
> go_id：`fliggy_intl_detail`。

### 请求（页面自身发出的形态）

```
GET https://sijipiao.fliggy.com/ie/flight_search_result_poller.do
    ?_ksTS=<ms>_<4位随机>&callback=jsonp<序号>
    &supportMultiTrip=true&searchBy=1281
    &childPassengerNum=0&infantPassengerNum=0
    &searchJourney=[{"depCityCode":"BJS","arrCityCode":"BKK","depCityName":"北京",
                     "arrCityName":"曼谷","depDate":"2026-12-20","selectedFlights":[]}]
    &tripType=0&searchCabinType=0&agentId=-1&controller=1
    &searchMode=0&b2g=0&formNo=-1&cardId=&needMemberPrice=true
```

分页追加 `count` / `iesToken` / `queryRecordId`。

### 拦截形态

被拦时返回：

```json
{
  "ret": ["FAIL_SYS_USER_VALIDATE", "RGV587_ERROR::SM::哎哟喂,被挤爆啦,请稍后重试"],
  "data": {"url": "https://sijipiao.fliggy.com/ie/flight_search_result_poller.do/_____tmd_____/punish?x5secdata=…"}
}
```

并把浏览器重定向到阿里 **x5** 人机验证（`_____tmd_____/punish` → `newslidecaptcha` → `report`）。

### 认证 / 签名 / 风控

| 项 | 结论 |
|---|---|
| 需要登录 | 否（但错误码 `FAIL_SYS_USER_VALIDATE` 里的 `USER` 指向登录态，**带登录态能否绕过未验证**） |
| 需要签名 | 否 |
| 需要浏览器挑战 | **是**（阿里 x5 滑块） |
| 限流与冷却 | 连续请求会触发 x5 风控，需要长冷却 |

### 错误形态与风控信号

| 触发条件 | 错误码 | 可重试 |
|---|---|---|
| `ret` 含 `FAIL_SYS_USER_VALIDATE` | `blocked` | 否 |
| `data.url` 含 `_____tmd_____/punish` | `blocked` | 否 |
| 浏览器被重定向到 `newslidecaptcha` | `human_challenge` | 是 |
| 前端根本没发出 poller 请求（页面停在「航班数据读取中」） | `blocked` | 否 |

风控信号：URL 里出现 `x5secdata` 参数 → 已进入 punish 链路；出现 `_____tmd_____/report` 上报 → 需长冷却；
连续请求后成功率骤降 → 触发 x5 风控。

### 验证状态

**已验证被拦**（重放路线）—— 已实测的 8 种绕过方式**全部失败**：

| 尝试 | 结果 |
|---|---|
| 裸调（仅 UA + Referer） | ❌ 风控 |
| 4 种 header 组合（无 Referer / JSONP callback / X-Requested-With / 完整 Referer） | ❌ 风控 |
| 完整参数模板（从 JS 包提取，含 tripType/searchMode/b2g/formNo/cardId/controller） | ❌ 风控 |
| 无头浏览器 | ❌ 风控 |
| 有头浏览器 + 去除 `webdriver` 标记 | ❌ 风控 |
| 持久化 profile（复用 cookie，含 `x5sectag`） | ❌ 风控 |
| 页面上下文内 `fetch`（同源、完整 cookie） | ❌ 风控 |
| 页面上下文内 `XHR` | ❌ 风控 |

**⚠️ 重要修正（2026-12-05 归档复核时发现，与早期结论有出入）**：

抓包记录显示，**由页面自身 JS 发出的 poller 请求曾成功返回真实数据**
（2026-12-05 08:30 会话：6 条 HTTP 200，响应体 220~255KB，含真实航班明细；
回调名形如 `jsonp742`/`jsonp1939`/`jsonp756`，是页面自己的 JSONP 计数器）。
而**所有手工构造的请求**（Python urllib 带 cookie / `page.evaluate(fetch)` /
`page.evaluate(XHR)` / `ctx.request`）都被重定向进 x5 惩罚链
（2026-12-04 22:13 会话：91 条 poller 相关请求里 **80 条是 `_____tmd_____` 惩罚/上报链**）。

因此准确表述是：

> **「重放/合成 poller 请求」这条路走不通（连首个请求都被拦）；
> 「让真实页面自己发起 poller 请求、再从页面侧取响应」这条路曾成功。**

### Python 参考实现

本条**没有可用的 Python 参考实现**（只有 Node/Playwright 实验脚本）。
证据与脚本在：

| 内容 | 位置 |
|---|---|
| 完整实验结论 | `docs/fliggy-x5-experiment.md` |
| 页面内发请求（曾成功） | `scripts/x5/fliggy_intl_session.js` |
| 批量重放（失败） | `scripts/x5/batch_intl.js`、`scripts/x5/batch2.js` |
| 纯 HTTP 重放（失败） | `scripts/x5/poller_try.py`、`scripts/x5/test_poller_login.py` |
| 抓包证据 | `scripts/x5/poller_reqs.jsonl`、`scripts/x5/poller_resps.jsonl`、`scripts/x5/poller.jsonl` |

### Go 端口建议

**需 sidecar（浏览器），且仅在「页面驱动」形态下有意义。本渠道标 `experimental`，不进自动化验收。**

Go 侧渠道常量 / JSON 输出字段 / 夹具目录名一律用 **go_id `fliggy_intl_detail`**
（事实标识名 `fliggy_intl_poller` 只用于指向这个接口，不要拿去当 ID 用）。

**准确口径**（勿简化为「已验证被拦」）：
- **已验证被拦的是「重放 / 合成」路径**——手工拼参数、复用会话标识重发，8 种绕过方式全败；
- **「让真实页面自己发起请求」曾成功**——2026-12-05 08:30 会话中 6 条 poller 请求 HTTP 200、
  响应体 220~255KB 的真实航班明细（回调名 `jsonp742` / `jsonp756` 是页面自己的 JSONP 计数器）；
- 由此推出：**Go 直连必被拦**（没有浏览器指纹与交互，拿不到 x5 会话）；
  **只有 sidecar 的真实浏览器上下文才可能通**；
- 而 sidecar 形态本身稳定性不足（x5 冷却窗口长、连续请求即触发风控）。

理由：
1. x5 是浏览器指纹 + 交互 + 服务端会话三者耦合的风控，**Go 侧没有等价能力**；
2. 已验证可行的形态是「驱动真实页面 + 监听页面自己发出的 XHR 响应」，
   这本质上是浏览器自动化，不是 HTTP 客户端；
3. **即使走 sidecar，这条渠道的稳定性也不够**：x5 冷却窗口长、连续请求即触发风控，
   收益远低于成本。

**Phase 2 的现实取舍建议**：
- **国际线以 `fliggy_intl_calendar` 为主**（可直连、强限流但稳定；**该渠道自 v1.10 起延后、不在首批**），
  低价日历给出「未来 7 天每日到手价」，足够支撑「换个日期/换个中转站更便宜」的行程建议；
- `fliggy_intl_poller` **列为暂不支持**（`channel-facts.yaml` 里 `go_port.recommendation: unsupported`），
  同时标 `experimental: true`、`go_port.automated_acceptance: excluded` ——
  **不得写进 Phase 2 的必过用例，也不得参与 cheapest 结论**；
- 需要国际**航班明细**时，退回用国内/国际低价日历 + 人工核对。

---

## 7. 跨渠道的共性与坑（Go 端口必读）

### 7.1 价格口径不统一

| 渠道 | 价格字段 | 粒度 `kind` | 税口径 `priceBasis` | 到手价算法 | `verified` | `comparable` |
|---|---|---|---|---|---|---|
| `qunar_lowprice` | `data.asyncResultMap[fc].price`（string） | `route_min` | `tax_excluded`（✅ **含税口径已确证为不含税**，F6 已销账，2026-12-09 owner 拍板 —— 判据是**结构同一性**：列表条目 `extparams.flightNoAndAirports` 携带 `flightNo → 低价库 flightCode` ⇒ 可**同键对齐**；低价库那个价 == 当日最低条目的 `extparams.lowPrice`（上游自标的 `lowestPriceFlight` 互证）== 详情页 `vendors[*].price`，而**同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` 为空、`fjj` 零命中 ⇒ **那个数就是票面价（`barePrice`）**） | `price` 直接当到手价（**票面价口径，不含机建与燃油**） | ✅ `true` | **`false`** |
| `fliggy_domestic` | `cabin.price` / `ticketPrice` / `buildPrice`（int/string） | `flight_detail` | `tax_excluded`（✅ **含税口径已确证为不含税**，2026-12-12 owner 拍板 —— 跨渠道对齐实测：飞猪 `price` 与**已确证是票面价**的去哪儿列表价按航班号对齐，85 条样本 36.5% 恰好差 0、68.2% 落在 ±10 元内、零样本落在税费量级 ⇒ 同量 ⇒ 票面价口径） | `cabin.price` 直接对外给出（**票面价口径，不含机建与燃油**；上游只给单值、无税费拆分字段，Go 侧不自行拆税） | ✅ `true` | **`false`** ⚠️（**确证 ≠ 可比**：公式只认 `tax_included`） |
| `fliggy_intl_calendar`（**延后，不在首批**） | `result[].price`（float） | `route_min` | `tax_included` | `price + tax` | ✅ `true` | **`false`** |
| `qunar_list` | **解码后** `data.flights[].totalPrice`（回退 `minPrice`）（string） | `flight_detail` | `tax_excluded`（2026-12-07 V2′ 实测确证：票面价**不含机建与燃油**） | `totalPrice` 直接当到手价（**票面价口径**；上游只给单值、无税费拆分字段，Go 侧不自行拆税） | ✅ `true` | **`false`** ⚠️（**确证 ≠ 可比**：公式只认 `tax_included`） |
| `fliggy_intl_detail`（name: `fliggy_intl_poller`） | `adultPrice` + `adultTax`（int，单位分） | `flight_detail` | `tax_included` | `adultPrice + adultTax`（÷100 换算成元） | ✅ `true` | **`true`** ⚠️ |

→ **聚合排序前必须统一成「到手价 = 票面价 + 税费」**。
`fliggy_intl_calendar`（`price + tax`）与 `fliggy_intl_detail`（`adultPrice + adultTax`）需要自己加税；
其余渠道的 `price` 直接当作到手价用。
（**归一化算法**与**可比性**是两件事：`comparable=false` 的渠道照上式归一化，
只是不进入「严格可比」结论。）

> ⚠️ **两处 `tax_included` 不是一回事，别当成矛盾**：
> - **渠道段 `response.tax_included`**（`true` / `false`）描述**上游原始字段** —— 票面价里含不含税；
> - **本节的 `priceBasis`**（枚举 `tax_included` / `tax_excluded` / `tax_unknown`）描述
>   **我们对外输出的那个总价的税处理**。
>
> 例：`fliggy_intl_calendar` 渠道段是 `tax_included: false`（上游 `price` 是票面价、不含税），
> 但我们对外输出 `totalPrice = price + tax` → 该渠道的 `priceBasis` 是 **`tax_included`**。
> 判 `comparable` 时**只看 `priceBasis`**，不要去读渠道段的 `tax_included`。
> （同一条说明也写在 `channel-facts.yaml` 的文件头、`channels.fliggy_intl_calendar.response`
> 与 `cross_channel.price_normalization.rules` 上方，三处口径一致。）

> ⚠️ **`fliggy_intl_detail` 的 `comparable=true` 是「口径声明」，不是「已上线可比」**：
> 该渠道是 **`experimental`**（重放路径已被阿里 x5 风控拦住，见 §6），
> **不进自动化验收** —— 不得写进 Phase 2 的必过用例，**也不得参与 cheapest 结论**
> （与 `channel-facts.yaml` 同名规则的 `experimental` / `automated_acceptance` / `acceptance_note` 一致）。

#### 各渠道固定文案（`note` 与 `note_detail` 分开，别混）

- **`note`** —— 对外输出的固定文案，**逐字等于 PRD §3.2「各渠道的四个固定值」表**
  （PRD 是唯一权威，测试侧的逐字断言 TC-AC2-11 以 PRD 原文为准），**一个字都不要改**；
- **`note_detail`** —— 解释性补充说明（粒度差异、覆盖缺口、假设前提等），
  **不进 skill 输出**，只给人读与夹具调试用；**不要占用 `note` 的位置**。

| 渠道 | `note`（固定文案，逐字） | `note_detail`（解释，不进 skill 输出） |
|---|---|---|
| `fliggy_domestic` | 「飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减」 | **2026-12-12 实测确证为「不含税」**：跨渠道对齐实测（与已确证是票面价的去哪儿列表价按航班号对齐，85 条样本 36.5% 恰好差 0、68.2% 落在 ±10 元内、零样本落在税费量级）⇒ 飞猪 `price` 与去哪儿票面价是同一个量 ⇒ 票面价口径（不含机建与燃油）。⚠️ 同轮证伪了 V1 的前提：`buildPrice` 实测是**按航司/舱位固定的起价**（同一航司多条航班逐条相等）、**不是逐航班量** ⇒ 不能拿它做同航班对照。上游响应**没有**独立税费字段 ⇒ Go 侧不自行拆税 |
| `qunar_lowprice` | 「去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高」 | 去哪儿低价库是航线级当日最低价（无航班号），与具体航班价不同源；且 PKX/PVG/TFU 等新机场在低价库查不到，会系统性偏高，混排会把「查不到」误读成「更贵」 |
| `qunar_list` | 「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」 | 去哪儿列表渠道已端到端打通（2026-12-07 第 5 轮段 2 真机：qunar_list 出 200 条带价报价、升序程序化断言 0 违例）；到手价口径已于 2026-12-07 V2′ 实测确证为**不含税**（上游下单页明细明示「以下价格不含机建燃油」，同源两段数值 `price == barePrice`、`fjj == fjjPrice == 0`，列表 `totalPrice` 与详情同航班同 vendor 的 `barePrice` 完全相等）；**确证 ≠ 可比** —— 公式只认 `tax_included`，`comparable` 仍为 `false`，该渠道不参与跨渠道 cheapest 结论、不得对外宣称与其他渠道语义等价 |
| `fliggy_intl_calendar`（**延后，不在首批**） | 「日期粒度最低价，无起降时刻，仅供国际线日期级比价」 | 国际低价日历是日期级最低价（无航班明细、无起降时刻），与具体航班价不同源，不能进同一个严格结论 |
| `fliggy_intl_detail`（name: `fliggy_intl_poller`） | 「国际线明细级报价（fixture 回放口径）」 | 国际线明细级报价：成人价与税分开给、单位分，对外输出 `totalPrice = adultPrice + adultTax` → 含税；与飞猪国内同为明细级含税总价，口径上可以比 |

#### 可比性判据（机器可判定，权威定义在 `channel-facts.yaml` 的 `meta.comparable_formula`）

```
comparable = (kind == flight_detail && priceBasis != tax_unknown)
```

- **条件一 `kind == flight_detail`** —— 必须是一条**具体航班**的价格（带航班号 / 航班明细）；
  航线级或日期级的最低价不满足。
- **条件二 `priceBasis != tax_unknown`** —— 税口径**已实测确证**（含税或不含税都算；「判不出来」才不满足）。

**为什么是这两个条件（两条理由，缺一不可）**：

1. **粒度不同，不是同一个东西** —— 去哪儿低价库是「某航线当日最低价」（**无航班号**），
   飞猪国内是「某条航班价」。两者**即使税口径都确证了**也不能进同一个严格结论。
   ⚠️ 这句描述的是 `route_min` 的**粒度**，**不是**对去哪儿低价库税口径的判定 ——
   该渠道的含税口径已于 2026-12-09 **确证为不含税**（F6 销账，详见 §7.1 表 `qunar_lowprice` 行）
   ⇒ 它**不满足条件一**（`kind != flight_detail`）⇒ `comparable` 恒 `false`。
2. **低价库有覆盖缺口，会系统性偏高** —— 新机场（`PKX` / `PVG` / `TFU`）在低价库里**查不到**，
   混排会把「**查不到**」误读成「**更贵**」。

> ⚠️ **`comparable` 的含义（Go 侧必须照此实现）**：
> - `comparable=true` —— 该报价与同批报价**同源同口径**，可进入「严格可比」结论（如「最便宜的那条」）。
> - `comparable=false` —— 该报价**不参与「严格可比」结论**（**不进入 cheapest**），
>   **但仍然出现在按价格升序的列表里**，并由该条规则的 `note` 说明口径差异
>   （粒度不同、税口径未确证、或低价库覆盖缺口）。
>   **`comparable=false` 不表示该报价不可用、不可显示或不可比较。**
>
> **三件事必须分开看**：
> ① `validation_status` —— 通道本身能不能用（接口是否验证可用）；
> ② `verified` —— 该渠道的**到手价口径**是否已实测确证；
> ③ `comparable` —— 由上面的**公式**判定，与 ①② 都不是同一件事。
>
> `fliggy_domestic` 的固定注记文案：**「飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减」**；
> `qunar_list`：**「来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低」**；
> 其余三条的固定文案见上表「各渠道固定文案」（**逐字等于 PRD §3.2，唯一权威**）。
>
> **为什么必须标**：测试夹具按 `channel-facts.yaml` 生成，
> 把未验证的假设或不同粒度的报价写成可比事实，会**直接污染用例断言** ——
> 用例会围绕一个没验证过的含税口径、或一个根本不是同一粒度的报价，去断言「谁更便宜」。
> `fliggy_domestic` 确证含税口径并回填 `priceBasis: tax_included`、
> `verified: true`、删除对应注记后，`comparable` 才会变成 `true`；
> `qunar_list` 已于 2026-12-07 V2′ 确证为 **`tax_excluded`**（票面价不含机建与燃油）——
> ⚠️ **确证 ≠ 可比**：公式只认 `tax_included` ⇒ `comparable` **仍为 `false`**，
> 该渠道**仍不参与跨渠道 cheapest 结论**。

### 7.2 城市码三套体系，别混

| 体系 | 示例 | 解析接口 |
|---|---|---|
| 去哪儿（= IATA 机场码为主） | 北京 `PEK`、大兴 `PKX` | `/touch/api/suggest` |
| 飞猪（自有城市码） | 西安 `SIA`、东京 `TYO`、首尔 `SEL` | `city_search.do` |
| IATA（国际城市级码） | 西安 `XIY`、首尔 `ICN` | — |

→ 建议 Go 侧引入一个**渠道无关的城市/机场模型**（`City{Name, Code, ChannelCode, Airports[]}`），
在适配层完成码制转换，**不要让上层的行程规划逻辑直接接触各家的码**。

### 7.3 「无数据」不是「接口失败」

三个渠道都存在「请求成功但该航线/日期无价」的情况：
`qunar_lowprice` 的 `asyncResultMap` 缺 key、`fliggy_domestic` 的 `flight` 为空、
`fliggy_intl_calendar` 的 `result` 为 null。Go 侧的错误模型必须区分：

```go
type Outcome int
const (
    OutcomeOK Outcome = iota   // 成功且有数据
    OutcomeNoData              // 请求成功，但没有这条数据（不是错误）
    OutcomeBlocked             // 被风控/限流/登录墙挡住（可重试或需人工）
    OutcomeError               // 网络/解析错误
)
```

### 7.4 限流策略汇总

| 渠道 | 限流 | Go 侧策略 |
|---|---|---|
| `qunar_airport_suggest` | 未实测到 | 分钟级 + 城市码缓存 |
| `qunar_lowprice` | 建议分钟级 | 客户端最小间隔 0.3s + 分钟级 |
| `fliggy_domestic` | 未观察到限流 | 可较高频，仍建议分钟级 |
| `fliggy_intl_calendar`（**延后，不在首批**） | **令牌桶 ≈ 5 分钟 1 次** | **全局串行队列 + 300s 冷却**，连续两次失败判无数据 |
| `qunar_list` | 未验证 | 分钟级 |
| `fliggy_intl_poller` | x5 风控，长冷却 | 暂不支持 |

### 7.5 已被排除的接口（不要浪费 Phase 2 时间）

| 接口 | 排除原因 |
|---|---|
| `GET https://gw.flight.qunar.com/api/f/priceCalendar?dep=&arr=&days=&priceType=1` | 接口通、`code=0`，返回 365 天日历，但 **`price`/`directPrice` 字段全部为空字符串**（只给日期骨架）→ 不可用于低价扫描 |
| `GET https://gw.flight.qunar.com/api/lowestPrice`、`/api/f/flightList`、`/api/f/lowPrice`、`/api/f/searchFlight`、`/api/lowPriceList`、`/api/touzi/lowPrice` | 全部 `-50`（网关级签名） |
| `https://sjipiao.fliggy.com/searchow/search.htm` 传国际城市码 | 参数校验通过，但**数据源只覆盖国内航线**，国际一律返回「没有查询到满足您筛选条件的航班」；已试 10+ 种参数组合（searchSource/bizType/isInternational/market）均无法切换到国际数据源 |
| `https://sijipiao.fliggy.com/ie/available_flight.htm`（会员低价日历） | 返回 `{"status":-1,"errorMsg":"userId error!"}` → 需登录 |
| `https://flight.qunar.com/touch/api/flightlist`、`/site/oneway_list.htm`、`https://m.qunar.com` | SPA 兜底页 / 空壳页，无数据 |

### 7.6 其他国际侧辅助接口（已验证可用，Phase 3 行程建议可能用得上）

| 接口 | 方法 / URL | 用途 | 验证状态 |
|---|---|---|---|
| 周边城市特价推荐 | `GET https://r.fliggy.com/recommend/inter/nearby?depCity=&arrCity=&depDate=&arrDate=&tripType=` | 「北京飞曼谷，还有哪些更便宜的目的地」 | 已验证可用 |
| 时区 | `GET https://sijipiao.fliggy.com/ie/timeZoneQuery.do?cityCode=` | 返回 `{"result":"2026-12-04"}` | 已验证可用 |
| 出行提示（签证等） | `GET https://sijipiao.fliggy.com/sop/alert/listing?bizType=2&clientSource=0&pageSource=1&transferType=0&depCityCode=&arrCityCode=&depTime=` | 签证等提示文案 | 已验证可用 |

---

## 8. 与 Python 参考实现的差异清单（Phase 2 移植时注意）

1. **Python 参考实现用 `mcp.server.mcpserver.MCPServer`**（一个较新的 MCP SDK 写法），
   Go 侧需按目标 MCP Go SDK 的 API 重新实现工具注册，**接口契约以本文件为准，不以 Python 代码为准**。
2. **Python 的 `QunarClient` / `FliggyClient` 都是「单渠道单请求」**，
   没有跨渠道聚合、没有排序。Phase 2 的「多渠道查询 + 低价优先排序」是**新增能力**，本文件只给各渠道的事实，不给聚合算法。
3. **Python 的 `server.py` 每次调用都重新解析城市码**（无缓存）——Go 侧应加缓存，否则一次行程建议会打很多次 `city_search.do` / `suggest`。
4. **Python 的 `qunar_session.py` 是唯一碰凭证的模块**，且已遵守「不写明文 cookie 文件」的基线；
   Go 侧移植时**必须保持这条基线**。
5. **Python README 里的绝对路径已失效**：
   `/Users/liyang129/code/resource-share/qunar-flight/.venv/bin/python` 与
   `../fliggy-flight/scripts/fliggy_fetch.py` 在新仓库里都不存在。
   详见 `HANDOVER.md` 的「已知坑清单」。
