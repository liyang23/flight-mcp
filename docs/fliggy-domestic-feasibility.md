# 飞猪机票查询 — 可行性验证结论

验证时间：2026-12-04
验证方式：mitmproxy 抓包 + Playwright 驱动真实 Chrome 访问飞猪页面

> **迁移说明（2026-12-05）**：本文原为 `resource-share` 的 `fliggy-flight/README.md`。
> 文中的 `scripts/fliggy_fetch.py` 现位于 `reference/python/scripts/fliggy_fetch.py`。

> 国际机票的探索结论见 [fliggy-international-feasibility.md](fliggy-international-feasibility.md)。
> 简版：国际线与国内是两套服务，国际**航班明细**有强制人机验证不可自动化；
> 国际**低价日历**可用但受强配额限制（约 5 分钟仅 1 次请求）。

## 结论

**可行，且不需要逆向签名。** 机票列表数据通过一个免签名的 JSONP 接口直接返回，
无需登录态、无需 mtop sign、无需 `ua` 加密参数。纯 Python 标准库即可实现。

## 关键接口

### 1. 城市码解析

```
GET https://sjipiao.alitrip.com/city_search.do
    ?lines=10&_input_charset=utf-8&needProvince=true&q=<城市名>&callback=cb
```

返回：

```json
{"userInput":"西安","result":[
  {"cityCode":"SIA","cityName":"西安","py":"XiAn","hasAirport":true,"isProvince":false},
  {"cityCode":"WLP","cityName":"西安吉拉斯","py":"XiAnJiLais","hasAirport":true,"isProvince":false}
]}
```

> **重要**：飞猪城市码是自有编码，**与 IATA 不一致**。
> 西安 = `SIA`（IATA 是 `XIY`），直接传 IATA 码会返回
> `入参校验失败：出发城市三字码或到达城市三字码查不到城市信息`。
> 城市名必须走本接口解析。

### 2. 机票列表查询

```
GET https://sjipiao.fliggy.com/searchow/search.htm
    ?tbpm=3&tripType=0
    &depCity=BJS&depCityName=北京
    &arrCity=HGH&arrCityName=杭州
    &depDate=2026-12-05
    &searchSource=99&needMemberPrice=true&_input_charset=utf-8
```

注意：
- 首次请求会 302 到带 `tbpm=3` 的同一 URL，带上 `tbpm=3` 可直达
- `depCityName` / `arrCityName` 需传中文名，否则城市校验失败
- 返回 71KB+ JSON，含 `data.flight[]` 数组

响应结构：

```json
{
  "data": {
    "aircodeNameMap": {"MF": "厦航", "CA": "国航"},
    "airportMap": {"PEK": "首都国际机场", "HGH": "萧山国际机场"},
    "depCityCode": "BJS", "arrCityCode": "HGH",
    "flight": [{
      "flightNo": "MF8130",
      "airlineCode": "MF",
      "depAirport": "PKX", "depTerm": "--", "depTime": "2026-12-05 21:35",
      "arrAirport": "HGH", "arrTerm": "T3",  "arrTime": "2026-12-05 23:55",
      "stop": 0, "flightType": "321", "buildPrice": 190,
      "cabin": {
        "price": 250, "ticketPrice": 250,
        "discount": 12, "cabin": "Z", "cabinClass": 2,
        "specialType": "经济舱", "hasMemberPrice": false,
        "agentId": 4968, "otaItemId": "73279d36181747e1bcf8b689a98698c3_656"
      }
    }]
  }
}
```

### 3. 低价日历（备选，未深入验证）

```
GET https://r.fliggy.com/cheapestCalendar/pc
    ?bizType=0&tripType=0&calendarType=0&depCityCode=BJS&arrCityCode=HGH&leaveDate=2026-12-04
```

适合做「未来 N 天最低价」扫描。

## 抓包过程中确认但**当前方案不需要**的部分

记录下来，便于后续需求升级时复用：

| 能力 | 端点 / 方式 | 状态 |
|---|---|---|
| mtop 网关 | `https://h5api.m.fliggy.com/h5/{api}/{version}` | 已验证可通 |
| mtop 签名 | `md5(token & t & appKey & data)` | **已逆向验证成功**（见下） |
| token 获取 | 首次请求无 cookie → 服务端下发 `_m_h5_tk` / `_m_h5_tk_enc` → 带 `_tokenRetry=true` 重试 | 已验证 |
| appKey | `12574478`（淘宝 H5 通用 key） | 已确认 |
| 结果页 SSR | `https://sjipiao.fliggy.com/homeow/trip_flight_search.htm` | 已验证 |
| 老版 IE 页 | `https://sijipiao.fliggy.com/ie/flight_search_result.htm` | 可访问，未深入 |

mtop 签名逆向细节（如果后续需要调 mtop 接口）：

- token 取自 cookie `_m_h5_tk`，格式 `<token>_<timestamp>`，取 `<token>` 部分
- sign = `md5(f"{token}&{t}&{appKey}&{data}")`
- `data` 必须是**未 URL 编码的原始 JSON 字符串**
- 一次抓包中 3 条请求有 1 条 MATCH，2 条失败原因是 cookie 中存在**重复的
  `_m_h5_tk`**（浏览器多次 Set-Cookie），需按 api 域匹配对应 token——
  不是算法问题

## 稳定性验证

- 连续 5 次请求同一航线，结果完全一致（49 个航班，最低价 250）
- 多航线验证通过：北京→杭州、上海→广州、成都→昆明、深圳→西安
- 多日期验证通过：2026-12-05 / 2026-12-10 / 2026-12-20 / 2026-12-25
- 未观察到限流或封禁

## 使用

```bash
# 国内机票列表（无限流，可高频轮询）
python3 scripts/fliggy_fetch.py --from 北京 --to 杭州 --date 2026-12-05
python3 scripts/fliggy_fetch.py --from BJS --to HGH --date 2026-12-05 --json raw.json
python3 scripts/fliggy_fetch.py --from 深圳 --to 西安 --date 2026-12-20 --max-price 800

# 国际机票低价日历（约 5 分钟仅放行 1 次请求，脚本内含退避重试）
python3 scripts/fliggy_intl_calendar.py --from 北京 --to 东京 --date 2026-12-15
python3 scripts/fliggy_intl_calendar.py --from BJS --to TYO --date 2026-12-15 --json out.json
```

## 边界与注意事项

- **仅覆盖国内机票**（`tripType=0` 单程 / `1` 往返）。国际机票走另一套接口，
  本次未验证。
- 价格是接口返回的当前报价，**不保证可出票**。舱位可能随时售罄。
- 未涉及下单 / 支付 / 占座。`otaItemId` 仅为跳转下单页所需，本方案不使用。
- 建议查询频率控制在分钟级，避免高频请求触发风控。
- 接口为飞猪内部接口，参数或路径可能随版本变更。生产使用需加异常兜底。

## 下一步（接调度与通知时需要）

1. 用 cron 或常驻进程定时调用 `fliggy_fetch.py`
2. 加价格阈值判断：`--max-price` 过滤后仍有结果则告警
3. 通知渠道待定：Bark / 企微机器人 / 钉钉 / Server酱 / 邮件
4. 建议加一层状态缓存，避免同一价格反复告警（去重）
