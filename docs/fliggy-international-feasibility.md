# 飞猪国际机票 — 探索结论

探索时间：2026-12-04
探索方式：mitmproxy 抓包 + Playwright 驱动真实 Chrome

> **迁移说明（2026-12-05）**：本文原为 `resource-share` 的 `fliggy-flight/README-international.md`。
> 文中提到的 `fliggy_fetch.py` 现位于 `reference/python/scripts/fliggy_fetch.py`；
> 国际线的 x5 实验归档见 `docs/fliggy-x5-experiment.md`。

## 结论速览

国际机票**与国内是两套完全独立的服务**，且国际线存在严格的人机验证与配额限制。
自动化难度显著高于国内线。

| 能力 | 状态 | 说明 |
|---|---|---|
| 国际航班明细（poller） | ❌ 不可自动化 | 强制阿里 x5 人机验证 |
| 国际低价日历（7天价） | ⚠️ 可用但强限流 | 令牌桶，约 5 分钟仅 1 次请求 |
| 国际周边城市推荐 | ✅ 可用 | `r.fliggy.com/recommend/inter/nearby` |
| 国际时区 | ✅ 可用 | `sijipiao.fliggy.com/ie/timeZoneQuery.do` |
| 国际出行提示 | ✅ 可用 | `sijipiao.fliggy.com/sop/alert/listing` |
| 国内航班明细 | ✅ 完全可用 | 见 `README.md`，无限流 |

## 一、架构差异

| | 国内 | 国际 |
|---|---|---|
| 结果页域名 | `sjipiao.fliggy.com` | `sijipiao.fliggy.com`（多一个 i） |
| 结果页路径 | `/homeow/trip_flight_search.htm` | `/ie/flight_search_result.htm` |
| 数据接口 | `/searchow/search.htm` | `/ie/flight_search_result_poller.do` |
| JS 包 | `flight-searchow` | `iflight-search` |
| 城市码 | 同一套 `city_search.do` | 同一套 |
| 风控 | 无 | 阿里 x5 滑块验证 |

国际线的 `sjipiao.fliggy.com/searchow/search.htm` 虽然存在且接受国际城市码（BJS→BKK 参数校验通过），
但**数据源只覆盖国内航线**，对国际航线一律返回「没有查询到满足您筛选条件的航班」。
已尝试 searchSource / bizType / isInternational / market 等 10 余种参数组合，均无法切换到国际数据源。

## 二、国际航班明细接口（不可用）

```
GET https://sijipiao.fliggy.com/ie/flight_search_result_poller.do
    ?supportMultiTrip=true&searchBy=&childPassengerNum=0&infantPassengerNum=0
    &searchJourney=[{"depCityCode":"BJS","arrCityCode":"BKK","depCityName":"北京",
                     "arrCityName":"曼谷","depDate":"2026-12-05","selectedFlights":[]}]
    &tripType=0&searchCabinType=&searchMode=0&b2g=0&formNo=&cardId=
    &needMemberPrice=true&controller=1
```

返回：

```json
{"ret":["FAIL_SYS_USER_VALIDATE","RGV587_ERROR::SM::哎哟喂,被挤爆啦,请稍后重试"],
 "data":{"url":"https://sijipiao.fliggy.com/ie/flight_search_result_poller.do/_____tmd_____/punish?x5secdata=..."}}
```

### 已排除的绕过尝试

| 尝试 | 结果 |
|---|---|
| 裸调（仅 UA + Referer） | ❌ 风控 |
| 4 种 header 组合（无 Referer / JSONP callback / X-Requested-With / 完整 Referer） | ❌ 风控 |
| 完整参数模板（从 JS 包提取，含 tripType/searchMode/b2g/formNo/cardId/controller） | ❌ 风控 |
| 无头浏览器 | ❌ 风控 |
| 有头浏览器 + 去除 webdriver 标记 | ❌ 风控 |
| 持久化 profile（复用 cookie，含 x5sectag） | ❌ 风控 |
| 页面上下文内 fetch（同源、完整 cookie） | ❌ 风控 |
| 页面上下文内 XHR | ❌ 风控 |
| 携带浏览器真实 cookie（t / _tb_token_ / cookie2 / x5sectag） | ❌ 风控 |

**结论**：该接口对未登录用户强制人机验证，与请求方式、指纹、参数完整性、Cookie 均无关。
页面 SSR 只渲染「航班数据读取中」骨架，数据完全依赖此接口异步填充。

### 出票相关接口（同样受控）

```
/ie/fareInfo.do          # 运价明细
/ie/itemDetailInfo.do    # 舱位详情
/ie/stopCityName.do      # 经停城市
/search/available_flight.htm  # 会员低价日历 → {"status":-1,"errorMsg":"userId error!"}（需登录）
/ie/isLogin.htm          # 登录态检测 → {"error":0,"data":{"login":0}}
```

## 三、国际低价日历（可用，强限流）

```
GET https://r.fliggy.com/cheapestCalendar/pc
    ?bizType=1&searchBy=&depCityCode=BJS&arrCityCode=TYO
    &leaveDate=2026-12-15&calendarType=0&tripType=0
```

**关键参数 `bizType=1`**（国际）。用 `bizType=0` 会返回 `success=false`。
往返加 `backDate` 且 `tripType=1`。

响应：

```json
{"success":true,"result":[
  {"depCityCode":"BJS","arrCityCode":"TYO","leaveDate":"2026-12-15",
   "backDate":null,"price":431.0,"tax":550.0,"discount":0.0,
   "url":"//sijipiao.fliggy.com/ie/flight_search_result.htm?..."}
]}
```

- `price` = 票面价，`tax` = 税费，**总价 = price + tax**
- 一次返回**未来 7 天**的每日最低价
- 免登录、免签名、免人机验证

### 限流特征（重要）

服务端是**令牌桶**，实测行为：

- 静默约 5 分钟后首次请求成功
- **紧接着的第二次请求立即失败**（`success=false`, `result=null`）
- 每次成功会重置冷却窗口
- 冷却窗口实测在 4~5.5 分钟之间

因此该接口**每约 5 分钟只能查 1 条航线**。

对比：国内 `sjipiao/searchow/search.htm` 连续 12 次请求（间隔 0.5s）全部成功，无任何限流。
两者由不同后端服务承载。

> 早期观察到的「同一参数有时成功有时失败」实为限流所致。
> 曾误判为机房切换（na610/na620 集群差异）——强制路由到各 IP 验证后，
> na610/na620 均能正常返回，机房假设被排除。

### 空结果 ≠ 接口不可用

`result: null` 有两种成因，**必须区分**：

1. 令牌桶耗尽（限流）→ 等待后重试即可
2. 该航线该日期段确实无预置价格数据 → 重试无用

实践中两者会混淆。建议：单次失败先等 5 分钟重试；连续两次失败则判定为无数据。

## 四、其他可用国际接口

### 周边城市特价推荐（免风控）

```
GET https://r.fliggy.com/recommend/inter/nearby
    ?depCity=BJS&arrCity=BKK&depDate=2026-12-05&arrDate=&tripType=0
```

```json
null({"data":[{"tripType":0,"destCityName":"清迈","totalPrice":763,
  "price":244,"destCity":"CNX","orgCity":"BJS","goDate":"2026-12-05",
  "orgCityName":"北京","tax":519}],"status":200})
```

适合做「北京飞曼谷，还有哪些更便宜的目的地」这类推荐场景。

### 时区

```
GET https://sijipiao.fliggy.com/ie/timeZoneQuery.do?cityCode=BJS
→ {"result":"2026-12-04"}
```

### 出行提示（签证等）

```
GET https://sijipiao.fliggy.com/sop/alert/listing
    ?bizType=2&clientSource=0&pageSource=1&transferType=0
    &depCityCode=BJS&arrCityCode=BKK&depTime=2026-12-05
```

返回签证等出行提示文案。

## 五、国际城市码

与国内同一套 `city_search.do`，但国际线用到的码：

| 城市 | 飞猪码 | IATA | 备注 |
|---|---|---|---|
| 曼谷 | BKK | BKK | 一致 |
| 东京 | TYO | TYO | 一致（城市级码） |
| 中国香港 | HKG | HKG | |
| 新加坡 | SIN | SIN | |
| 首尔 | SEL | SEL | 城市级码，非 ICN |
| 中国台北 | TPE | TPE | |
| 西安 | SIA | XIY | **不一致** |

注意飞猪用**城市级码**（TYO 覆盖东京所有机场、SEL 覆盖首尔），与 IATA 机场码不同。
国际线国际城市码与国内城市码可共用 `city_search.do` 解析。

## 六、实践建议

### 可直接使用

- **国内机票全量监控**：`fliggy_fetch.py`，无限流，可高频轮询
- **国际低价日历监控**：`fliggy_intl_calendar.py`，但需遵守 5 分钟 1 次的配额

### 国际监控的正确设计

由于配额是「每 5 分钟 1 次」，多航线监控应：

1. **串行**执行，一次只查一条航线
2. 失败后**退避到 5 分钟**再试，不要密集重试
3. 航线优先级排序，最关心的先查
4. 考虑用**多出口 IP** 规避单 IP 配额（若基础设施允许）

### 若必须拿到国际航班明细

只能走「半自动」：

1. 浏览器打开国际结果页
2. **人工通过滑块验证**
3. 从页面内提取数据

或引入带登录态的 cookie（`t` / `_tb_token_` / `cookie2`）后重测——
本次未验证登录态能否绕过 `FAIL_SYS_USER_VALIDATE`，
但错误码中的 `USER` 指向登录态，这是最值得优先尝试的方向。

## 附：本次验证使用的抓包要点

- mitmproxy 12.2.3 + Playwright（系统 Chrome channel: `chrome`）
- HTTPS 抓包用 `--ignore-certificate-errors` 绕过证书校验
- mitmproxy add-on 在 **request 阶段**就记录，避免响应未完成时丢包
- 淘宝系 mtop 签名逆向（国内方案备用）：`md5(token & t & appKey & data)`，
  appKey=`12574478`，token 取自 `_m_h5_tk` cookie 的 `<token>` 部分

## 增补（2026-12-05）：国际线「淘宝 cookie + 真实浏览器」双条件已跑通

> **来源**：resource-share 工作区**未提交增量** —— `fliggy-flight/README-international.md` 与 `fliggy-flight/README.md`（探索时间 2026-12-04/05，增量日期 **2026-12-05**）。
> 原文文档标题：「飞猪国际机票 — 完整探索结论」。以下正文为**原文照录**，未改写结论、未加新结论。
> **素材落点**：本节提到的 `scripts/chrome_cookie_dump.py`、`scripts/fliggy_intl_flights.js`、`package.json` 已原样迁入本仓库 `scripts/fliggy-intl-playwright/`（国际线二期 Playwright/真实浏览器素材，当前首批不用）；与 `scripts/x5/`（fzcap 抓包实验）是两套东西。

### 结论速览

> 探索时间：2026-12-04/05
> 方式：mitmproxy 抓包 + Playwright 驱动系统 Chrome + 逆向 Chrome cookie 加密

国际机票**可以自动化**，但需要**真实浏览器 + 淘宝登录态**双条件，二者缺一不可。

| 能力 | 状态 | 限制 |
|---|---|---|
| 国际航班明细 | ✅ 可用 | 需登录 cookie + 浏览器；约 7 次请求/窗口 |
| 国际低价日历（7天价） | ⚠️ 可用但弱 | 令牌桶，约 5 分钟仅 1 次 |
| 国际周边城市推荐 | ✅ 可用 | 无限制 |
| 国内航班明细 | ✅ 完全可用 | 无需浏览器，无限流 |

### 一、关键约束（三条硬规则）

#### 1. 必须携带淘宝登录 cookie

错误码 `FAIL_SYS_USER_VALIDATE` 中的 `USER` 直指登录态。实测对比：

| 请求 | 响应 |
|---|---|
| 无 cookie | 4.8KB 人机验证页（`punishPath` + `x5secdata`） |
| 仅 `sgcookie` + `t` | 4.0KB 人机验证页 |
| **完整登录 cookie** | **227KB 真实航班数据** |

需要的 cookie（来自 Chrome）：`sgcookie`、`t`、`cookie2`、`_tb_token_`、`unb`、`tracknick`、`lid`、`cna`、`_nk_`、`sn`、`xlly_s` 等。

导出方式见 `scripts/chrome_cookie_dump.py`：
从 Chrome 的 Cookies 库读取 → 用 Keychain 的 `Chrome Safe Storage` 派生密钥 →
AES-128-CBC 解密 → 跳过 Chrome 128+ 追加的 32 字节固定前缀。

> 注意：Chrome 128+ 的 cookie 明文前有 32 字节固定前缀
> （`djEwyP5BK6+HdwijkFdSPF/BMV2VduQLKZr71neDAz0G`），
> 直接按老版 v10 解密会得到乱码，必须剥掉。

#### 2. 必须走真实浏览器

已排除的因素（全部单独测试过）：

| 变量 | 测试结果 |
|---|---|
| 请求头（有无 `X-Requested-With`、`Accept`、完整浏览器头） | ❌ 不是原因 |
| TLS 指纹 / HTTP 版本（curl HTTP/2 + SecureTransport） | ❌ 不是原因 |
| Cookie 集合是否完整 | ❌ 不是原因（完整 cookie 用 Python 直调仍被拦） |
| 请求频率 / 间隔（15s vs 30s vs 5 分钟） | ❌ 不是原因 |
| **浏览器是否执行了 x5 挑战 JS** | ✅ **是原因** |

决定性对照实验：同一 IP、同一 cookie、同一 URL、同一时刻——

```
浏览器（Playwright）        → 227KB 真实数据
紧接着 Python urllib 直调   → 3965B 人机验证页
```

服务端对非浏览器客户端返回 `punishPath` + `x5secdata`，
需要客户端执行混淆 JS 生成凭证，标准 HTTP 客户端做不到。

**因此实现方式是 Playwright 驱动系统 Chrome，捕获页面自身发出的 poller 响应。**
这样请求头、cookie、x5 凭证都与真实用户完全一致。

#### 3. 国际线必须用城市级码

| 码 | 类型 | 结果 |
|---|---|---|
| `SEL`（首尔） | 城市级 | ✅ 107 班 |
| `TYO`（东京） | 城市级 | ✅ 91 班 |
| `BKK`（曼谷） | 城市级 | ✅ 64 班 |
| `ICN`（仁川） | 机场码 | ❌ `err_code 1006` |
| `NRT`（成田） | 机场码 | ❌ `err_code 1006` |
| `PVG`（浦东） | 机场码 | ❌ 被风控跳过 |

城市码可用 `sjipiao.alitrip.com/city_search.do` 解析（与国内同一套）。

### 二、风控节奏

| 场景 | 表现 | 恢复 |
|---|---|---|
| 连续请求 | 第 1 次成功，之后返回惩罚页 | 静默约 **5 分钟**恢复 |
| 约 7 次/窗口 | 前 7 次成功，第 8 次被拦 | 同上 |
| 页面级拦截 | poller 请求根本不发，页面显示「航班数据读取中」 | 同上 |
| 低价日历接口 | 令牌桶，每约 5 分钟 1 次 | — |

**实践建议**：单次查询间隔 **≥ 25 秒**，一轮航线后冷却 5 分钟；
或直接采用「一次一条航线 + 25 秒间隔」，实测 6/6 连续成功。

### 三、接口详情

#### 航班明细

```
GET https://sijipiao.fliggy.com/ie/flight_search_result_poller.do
    ?_ksTS=<ms>_<rand>&callback=jsonp1&supportMultiTrip=true&searchBy=1281
    &childPassengerNum=0&infantPassengerNum=0
    &searchJourney=[{"depCityCode":"BJS","arrCityCode":"BKK",
                     "depCityName":"%E5%8C%97%E4%BA%AC","arrCityName":"%E6%9B%BC%E8%B0%B7",
                     "depDate":"2026-12-20","selectedFlights":[]}]
    &tripType=0&searchCabinType=0&agentId=-1&controller=1
    &searchMode=0&b2g=0&formNo=-1&cardId=&needMemberPrice=true
```

注意 `depCityName` / `arrCityName` 是**双重编码**的
（先 `encodeURIComponent` 再进 JSON，浏览器端会再编码一层）。

响应结构：

```
data.flightItems[]           航班数组
  ├─ adultPrice              票面价（分）
  ├─ adultTax                税费（分）
  ├─ totalAdultPrice         总价（分）
  ├─ duration                时长（分钟）
  ├─ agentId                 供应商 id
  ├─ flightInfo[0]
  │    ├─ airlineInfo        "泰国国际航空TG675"
  │    ├─ depAirportFullName / arrAirportFullName
  │    ├─ depTerm / arrTerm  航站楼
  │    ├─ depTimeStr / arrTimeStr   "2026-12-20 20:10:00"
  │    ├─ duration / equipTypeInfo[]
  │    └─ flightSegments[]
  │         ├─ marketingFlightNo   航班号
  │         ├─ depAirportCode      "PEK" / "PKX"
  │         ├─ arrSpanDays         跨天数
  │         └─ countryNeedVisa
  └─ promotionShowInfos[]    促销信息
```

**服务端返回的是非法 JSON**——`promotionSceneCfgMap` 里用了裸数字作 key：

```json
"promotionSceneCfgMap":{124620147974:{"buyerType":0,...}}
```

标准解析器会报错，必须先用正则补引号：

```js
body.replace(/([{,])(\d+):/g, '$1"$2":')
```

#### 低价日历

```
GET https://r.fliggy.com/cheapestCalendar/pc
    ?bizType=1&searchBy=&depCityCode=BJS&arrCityCode=TYO
    &leaveDate=2026-12-15&calendarType=0&tripType=0
```

`bizType=1` 是国际（用 0 返回 `failure:true`）。
返回未来 7 天每日最低价，`price` 票面 + `tax` 税费。
令牌桶限流：约 5 分钟 1 次。

#### 周边城市推荐（无限制）

```
GET https://r.fliggy.com/recommend/inter/nearby
    ?depCity=BJS&arrCity=BKK&depDate=2026-12-05&arrDate=&tripType=0
→ {"data":[{"destCityName":"清迈","totalPrice":763,"price":244,
            "tax":519,"destCity":"CNX","orgCity":"BJS","goDate":"2026-12-05"}]}
```

#### 其他可用接口

```
sijipiao.fliggy.com/ie/timeZoneQuery.do?cityCode=BJS
sijipiao.fliggy.com/sop/alert/listing?bizType=2&depCityCode=BJS&arrCityCode=BKK&depTime=2026-12-05
```

### 四、国内线对比

| | 国内 | 国际 |
|---|---|---|
| 接口 | `sjipiao.fliggy.com/searchow/search.htm` | `sijipiao.fliggy.com/ie/flight_search_result_poller.do` |
| 认证 | 不需要 | 需完整淘宝登录 cookie |
| 客户端 | 标准 HTTP 即可 | 必须真实浏览器 |
| 限流 | 无（连发 12 次全过） | 约 7 次/窗口，冷却 5 分钟 |
| 返回 | 完整航班列表 | 完整航班列表 |

国内线的 `searchow/search.htm` 接受国际城市码但**数据源不含国际航线**，
对 BJS→BKK 一律返回「没有查询到满足您筛选条件的航班」，
已尝试 searchSource / bizType / isInternational / market 等 10 余种参数组合均无法切换。

### 五、已排除的绕过路径（国际明细接口）

以下方式**全部失败**，均返回 `FAIL_SYS_USER_VALIDATE` / `RGV587_ERROR` + `x5secdata`：

- 裸调（仅 UA + Referer）
- 4 种 header 组合（无 Referer / JSONP callback / X-Requested-With / 完整 Referer）
- 完整参数模板（含 tripType/searchMode/b2g/formNo/cardId/controller）
- 无头浏览器
- 有头浏览器 + 去除 webdriver 标记
- 持久化 profile（复用含 `x5sectag` 的 cookie）
- 页面上下文内 fetch / XHR
- Python urllib / curl HTTP/2 直调（带完整 cookie）

唯一可行：真实浏览器执行 x5 JS。

### 六、交付物

```
fliggy-flight/
├── README.md                     # 国内方案
├── README-international.md       # 本文档
├── package.json
├── scripts/
│   ├── fliggy_fetch.py           # 国内列表（无限流）
│   ├── fliggy_intl_calendar.py   # 国际低价日历（含退避重试）
│   ├── fliggy_intl_flights.js    # 国际航班明细（浏览器方案）
│   └── chrome_cookie_dump.py     # 从 Chrome 导出登录 cookie
└── .cache/cookies.json           # cookie 缓存（勿提交）
```

> 上为原文目录树（resource-share `fliggy-flight/`）；该目录的机票物料本轮已清理，
> 本仓库对应落点为 `scripts/fliggy-intl-playwright/`（下同）。

#### 使用

```bash
# 一次性：导出登录 cookie
python3 scripts/chrome_cookie_dump.py

# 国内
python3 scripts/fliggy_fetch.py --from 北京 --to 杭州 --date 2026-12-05

# 国际航班明细
node scripts/fliggy_intl_flights.js --from BJS --to BKK --date 2026-12-20
node scripts/fliggy_intl_flights.js --from BJS --to BKK --date 2026-12-20 --back-date 2026-12-28

# 国际低价日历
python3 scripts/fliggy_intl_calendar.py --from 北京 --to 东京 --date 2026-12-15
```

### 七、遗留风险

1. **cookie 会过期**——淘宝登录态有效期有限，失效后接口回到 `FAIL_SYS_USER_VALIDATE`，
   需要重新在 Chrome 登录并重新导出。生产环境应加 cookie 有效性探测与告警。
2. **浏览器依赖**——需要系统 Chrome（`channel: 'chrome'`）与 Playwright，
   部署环境要保证 `npx playwright install chrome`。
3. **风控阈值未知且可能调整**——当前实测约 7 次/窗口、冷却 5 分钟，
   飞猪调整策略后需重新标定。代码里应保守设置间隔并做好失败重试。
4. **x5 策略可能升级**——若淘宝收紧到必须真人操作，浏览器方案也会失效，
   此时只能退回低价日历接口（5 分钟 1 次的低频监控）。

### 附：国内 README 的国际线简述与用法增量（原文照录）

> 简版：国际线与国内是两套服务，国际**航班明细**需要「淘宝登录 cookie + 真实浏览器」
> 双条件（x5 人机验证会拒绝标准 HTTP 客户端），已跑通并可用。

```bash
# 国际机票航班明细（需先导出登录 cookie）
python3 scripts/chrome_cookie_dump.py
node scripts/fliggy_intl_flights.js --from BJS --to BKK --date 2026-12-20
node scripts/fliggy_intl_flights.js --from BJS --to BKK --date 2026-12-20 --back-date 2026-12-28
```

> 国际航线必须用**城市级码**（BKK / TYO / SEL），机场码（ICN / NRT）会报 `err_code 1006`。
