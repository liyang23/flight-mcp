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
