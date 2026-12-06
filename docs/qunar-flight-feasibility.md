# 去哪儿机票查询 — 接口可行性验证结论

验证时间：2026-12-04
验证方式：Playwright 驱动真实 Chrome 抓包 + 纯 HTTP 重放对比

## 结论

**去哪儿存在两条可用性截然不同的价格数据路径：**

| 路径 | 接口 | 免签名 | 能否拿到完整航班列表 |
|---|---|---|---|
| **A. 低价接口** | `POST /lowFlightInterface/api/getAsyncPrice` | ✅ 是 | ❌ 只返回该航线的**当日最低价** |
| **B. 列表接口** | `POST /flight/api/touchInnerList` | ❌ 否 | ⚠️ 仅登录态可获取 |

**路径 A 可直接用于 MCP 服务**（纯标准库，无签名）。
**路径 B 的完整签名链路已逆向清楚，但服务端对未登录会话强制要求登录，无法用于服务端场景。**

---

## 路径 A：低价接口（推荐使用）

### 1. 城市/机场码解析

```
GET https://m.flight.qunar.com/touch/api/suggest?queryWord=北京
Referer: https://m.flight.qunar.com/
```

响应 `data.suggestData.places[]`：

```json
{"code":"PEK","typeName":"城市","type":1,"cityName":"北京（不限机场）",
 "suggestSearch":{"searchParam":"北京","isInter":false,"displayName":"北京"}}
{"code":"PKX","typeName":"包含","type":7,"airportName":"大兴机场",
 "suggestSearch":{"searchParam":"北京","airportCode":"PKX"}}
```

- `type=1` 是**城市聚合码**（去哪儿约定等于主机场码：北京→PEK、上海→SHA、成都→CTU、重庆→CKG）
- `type=7` 是**单个机场**
- 城市聚合码是低价库唯一能识别的形态，传 `BJS`/`SHA`(城市义) 均返回 MISS

### 2. 查询指定航线最低价

```
POST https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice
Content-Type: application/json
Referer: https://m.flight.qunar.com/h5/flight/

{"b":{"timeout":10000,"simpleData":"yes","t":"f_urInfo_superLow_async",
  "flightInfo":[{"flightCode":"PEK_HGH_2026-12-20","price":0,"jumpUrl":"..."}]},
 "c":{}}
```

响应：

```json
{"data":{"asyncResultMap":{
  "PEK_HGH_2026-12-20":{"flightCode":"PEK_HGH_2026-12-20","price":"300"}}}}
```

**`flightCode` 格式：`<出发机场IATA>_<到达机场IATA>_<YYYY-MM-DD>`**

关键特性：

- **无需任何签名**，body 里 `price` / `jumpUrl` 传占位值即可
- 一次可批量查询，**上限约 30 条**
- 返回**字符串**形式的最低价（含税）

### 3. 准确性实测（与真实列表页 DOM 对比）

| 航线 | 日期 | getAsyncPrice | 真实列表页最低 | 结论 |
|---|---|---|---|---|
| 广州→西安 | 2026-12-15 | 329 | 329 | ✅ 一致 |
| 北京→上海 | 2026-12-20 | 328 | 330 | ✅ 一致（实时波动） |
| 北京→杭州 | 2026-12-20 | 380~420 | 330 | ⚠️ 见下方「机场覆盖」 |

### 4. 已知限制

**机场覆盖不完整** —— 低价库只覆盖主流/老机场，新机场查不到：

| 城市 | 主机场码（可用） | 查不到的机场 |
|---|---|---|
| 北京 | `PEK` 首都 | `PKX` 大兴 |
| 上海 | `SHA` 虹桥 | `PVG` 浦东 |
| 成都 | `CTU` 双流 | `TFU` 天府 |
| 重庆 | `CKG` 江北 | — |

实测 `PEK_HGH` 有价、`PKX_HGH` MISS；`SHA_PEK` 有价、`PVG_PEK` MISS。
后果：北京→杭州实际最低 330（大兴出发）比 `PEK_HGH` 返回的 380~420 更低，**低价接口会偏高**。

**价格字段**为该机场组合的当日最低价，不含航班号、时刻、航站楼、机型。

### 5. 已排除的接口

```
GET https://gw.flight.qunar.com/api/f/priceCalendar?dep=北京&arr=杭州&days=&priceType=1
```

- 接口连通、`bstatus.code=0`，返回 365 天日历
- 但 **365 天的 `price` / `directPrice` 字段全部为空**（服务端只给日期骨架，价格需回列表接口查）
- 不可用于低价扫描

---

## 路径 B：列表接口（签名链路已逆向，服务端需登录）

### 请求形态

```
POST https://m.flight.qunar.com/flight/api/touchInnerList
Content-Type: application/json

{"arrCity":"杭州","depCity":"北京","from":"touch_index_search",
 "goDate":"2026-12-20","firstRequest":true,"Bella":"...","startNum":0,
 "sort":5,"r":1796396237638,"_v":2,"underageOption":"",
 "st":1796396237637,"__m__":"<32 位 hex，随请求变化>"}
```

必需请求头：`pre`（来自 `window._pt_`）、`wps`（6/12/21，取决于 `navigator.webdriver`）、
`csht`、以及一个**随机名**的 6 位 hex token 头（如 `09c061`、`3f1e02`、`cc7519`）。

### Bella 签名算法（已完整还原）

定义于 `https://qimgs.qunarzz.com/pf_piccolo_defense_fe_0001/qlogj.js`（piccolofe 风控 SDK，591KB）。

```
window.june_v = '1683616182042'          // 静态常量，非时间戳

Bella = june_v + '##' + sha1 + '##' + envHash + '##' + nonce + '##' + keyArray

其中：
  keyArray = 参与签名的字段名，逗号分隔（如 "arrCity,depCity,from,goDate,firstRequest"）
  bParam   = 由 keyArray 对应字段值按内部规则拼成的字符串（构造方式未还原）
  envHash  = enhanceBase(JSON.stringify(envMap), ver)
  nonce    = 随机串（不参与服务端校验）
  sha1     = SHA1(bParam + envHash + nonce + JSON.stringify(keyArray))
```

`envMap` 实际内容（Proxy 探针捕获）：

```json
{"referer":"","piccolo":"3063##<16 位 hex 会话标识>##<13 位时间戳>",
 "shirley":"<32 位 hex，指纹哈希>",
 "title":"去哪儿网机票服务","keywords":",去哪儿,航班查询,",
 "description":"去哪儿(Qunar.com)飞机票,特价","host":"m.flight.qunar.com",
 "scriptSrc":["webresource.c-ct","common.qunarzz.c"]}
```

> 迁移自 resource-share 时，上面的 `piccolo` / `shirley` 运行时值已脱敏（保留字段与格式，
> 不保留可复用的会话取值）；原始抓包只留在本地归档 `flight-mcp-archive/`。

`enhanceBase` / `nonSecure` / `buildBParam` 均为自研加密模块，纯 Python 复现成本高。
`envHash` 前缀在同一环境下稳定（可缓存复用），尾部随 `piccolo` 时间戳变化。

### 服务端校验行为（篡改实验结论）

| 篡改项 | 结果 | 推断 |
|---|---|---|
| 原样 | `code=8` | 签名通过，进入业务逻辑 |
| 改 `sha1` | `code=-1` | **校验 SHA1** |
| 改 `envHash` | `code=-1` | **校验 envHash**（或破坏 SHA1） |
| 改 `nonce` | `code=8` | nonce 不参与校验 |
| 改 `june_v` | `code=8` | june_v 不严格校验 |
| 改 `keyArray` | `code=-1` | **校验 keyArray** |
| 改 body 里的 `goDate`/`arrCity` | `code=-1` | **服务端按 body 重算并比对签名** |

响应码语义：

- `code=0` + `ret=true` → 查询成功
- `code=-1` / `bstatus.code=1999`「没有查询到符合条件的航班」→ **签名校验失败**（掩盖真实原因）
- `code=8` → 签名通过，但**要求登录**（前端 `redirectToLogin()`）
- `code=7` → 触发滑块验证
- `bstatus.code=10004` → 通用验证码校验

### 关键限制

**未登录会话即使签名完全正确，也只会得到 `code=8`（登录页 HTML），拿不到航班列表。**

实测证据：

1. Playwright 浏览器自己的 `touchInnerList` 请求 → `code=-1`（无 JSESSIONID）
2. 用真实完整请求头 + cookie 原样重放 → `code=8`（签名通过，需登录）
3. 曾有一次 `code=0` 成功，其 cookie 含 `JSESSIONID`（服务端在成功响应时下发）

即：**服务端在下发列表数据前要求已有有效会话**，匿名用户不可用。

### 附：token 头与 `__m__`（bundle.js `getToken`）

`__m__`（32 位 hex）= `encryptToken(encrypt())`：

```js
qtTime      = [83,80,56,56,58]                        // -> "QN668"
cookieToken = [83,80,54,58]                           // -> "QN48"
tokenStr    = [115,119,112,99,116,97,99,114,107,97,118,113,109,103,112]
                                                   // -> "qunar_api_token"
dencryptCode(t) = t.map(e => String.fromCharCode(e-2)).join("")
getTokenStr()   = document.getElementById('qunar_api_token').innerHTML
                  || cookie['QN48']
encryptToken(t) = md5(t)
```

`encrypt()` 按 `qtTime % 2` 在两种模式间切换（`md5(base64(x))` 或 `base64(md5(x))`）。

实测结论：**`__m__` 不是服务端必需**（去掉后仍返回 `code=0`/`code=8`）。
`getRandomKey` 产出 6 位 hex 作为**随机名 token 头**的键名。

---

## 页面/接口迁移现状（供后续维护参考）

去哪儿前端已整体迁移，原 `flight.qunar.com` 主机 302 到 `www.qunar.com`：

- 触屏版入口：`https://m.flight.qunar.com/h5/flight/`
- 列表页：`https://m.flight.qunar.com/ncs/page/flightlist?depCity=&arrCity=&goDate=`
- 前端 bundle：`https://q.qunarzz.com/flight_touch_react/prd/*.js`
- 风控 SDK：`https://qimgs.qunarzz.com/pf_piccolo_defense_fe_0001/qlogj.js`
- 城市解析：`/touch/api/suggest?queryWord=`
- 低价查询：`/lowFlightInterface/api/getAsyncPrice`
- 低价日历：`https://gw.flight.qunar.com/api/f/priceCalendar`（价格字段为空）

## 稳定性与合规

- `getAsyncPrice` 连查 3 次结果稳定（价格小幅实时波动，符合真实票价特性）
- 建议查询频率控制在分钟级，避免触发风控
- 价格是接口返回的当前报价，**不保证可出票**
- 未涉及下单 / 支付 / 占座
- 接口为去哪儿内部接口，参数或路径可能随版本变更，生产使用需加异常兜底

## 2026-12-06 第二次真实上游实测观察（item 15 再授权一次）

owner 在 item 15 上再授权一次真实上游冒烟（去哪儿侧**一次**查价动作，日期钉死 `2026-12-21`，
航线 北京→杭州；走 `scripts/mcp-batch.sh --authorize-live`，与飞猪同一批调用）。
观察结果：

| 观察点 | 本次结果 |
| --- | --- |
| 低价库链路 | **通** —— `channelsSucceeded` 含 `qunar_lowprice`，`channelsFailed` / `channelsSkipped` 均为空 |
| 有价记录 | **1 条**（`PEK`→`HGH`、`2026-12-21`；**金额不回填** —— 真实上游报价不落盘进仓库，沿用上轮写法） |
| **总价与税费是否拆分** | **未拆分** —— 对外出参 `totalPrice = price`、**`tax = 0`**、**`priceBreakdownKnown = false`**（与上轮一致） |
| 航班级细节 | **无** —— 无 `flightNo`、无 `segments`、无起降时刻（`kind = route_min`，与「低价库只给该航线当日最低价」的既有结论一致） |
| 航线标识 | `depAirport = PEK`、`arrAirport = HGH`；`depCity` / `depCode` / `arrCity` / `arrCode` **为空串**（低价库只给机场码，不给城市码） |
| 对外口径 | `priceBasis = tax_included`、`comparable = false`（低价库是**航线级聚合参考价**，与明细级不同源，不进跨渠道 cheapest 结论） |
| 本次实际查过的机场 | `dep = [PEK, PKX]`、`arr = [HGH]` —— **`PKX` 查过但无价**（结果里只有 `PEK` 一条），与「低价库不覆盖新机场」的既有结论一致 |

- 与既有结论**无冲突**：「低价库只返回一个总价、**无税费拆分、无票面价对照**」这一条**再次得到实测确认**
  ⇒ 对 `docs/fliggy-price-basis.md` 的 F1–F3（飞猪含税口径）**仍不构成证据**。
- **未覆盖 / 未销账**：`PKX` / `PVG` / `TFU` 的低价库覆盖范围本次**未完整覆盖**
  （只观察到 `PKX` 无价，未覆盖 `PVG` / `TFU`，也未做 `SHA` / `CTU` 对照）
  ⇒ `docs/unverified-items.md` 的 **U3 仍未销账**；
  批量上限 25 的服务端真实行为（**U4**）本次**未验证**（超出本次授权与「一次查价动作」范围）。
