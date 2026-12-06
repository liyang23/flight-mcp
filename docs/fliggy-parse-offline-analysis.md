# 飞猪 parse 失败离线诊断（第四批）

- 诊断性质：**只读离线诊断**，全程零网络请求、不触上游、不改任何生产代码 / PRD / 边界清单 / 台账 / testdata。
- 诊断对象：飞猪国内适配器 `internal/channel/fliggy/` 对真实上游响应的**解析期望**。
- 现象：item 15（2026-12-06，owner 授权的一次真实上游实测）记录 `errorType=parse`，内部为 `ErrUpstreamChanged`，且未取到 `price` / `ticketPrice` / `buildPrice` / `discount` 任何一个字段样本（`docs/fliggy-price-basis.md:112-123`）。

---

## 0. 一句话结论

**真实国内 `searchow` 响应里 `data.flight[].stop` 是 JSON 数字，而适配器把它声明成了 `string`（`internal/channel/fliggy/search.go:278`），导致 `json.Unmarshal` 整包失败、在 `internal/channel/fliggy/search.go:259` 报出误导性的 `data 字段不是对象` ⇒ `ErrUpstreamChanged` / class `parse`；已用归档里两份真实国内载荷在仓库外复现，并证明「只改 `stop` 的类型」即可让 49 条航班全部解析成功——它是唯一阻断项。**

---

## 1. 六处 detail × Op × 失败段 对照表

> 任务说明要求「逐字对齐协调者的对照表」。以下六处 detail 与 Op 标注**逐条对应**；
> 但有一处**前提需要纠正**，见 §1.2。

### 1.1 对照表

`Message` 字段的完整形态 = `上游响应结构与预期不符：` + detail（`internal/channel/fliggy/search.go:504`）。

| # | detail（detail 本体） | 完整 Message | 代码位置 | Op（`apperr.Error.Op`） | 失败段 | 对外 `errorType` | 内部 class |
|---|---|---|---|---|---|---|---|
| 1 | `上游响应体为空` | `上游响应结构与预期不符：上游响应体为空` | `internal/channel/fliggy/search.go:485` | `fliggy_domestic.searchow` | 查价段 | `ChannelUnavailable` | `parse` |
| 2 | `响应既不是 JSON 也不是 JSONP` | `上游响应结构与预期不符：响应既不是 JSON 也不是 JSONP` | `internal/channel/fliggy/search.go:491` | `fliggy_domestic.searchow` | 查价段 | `ChannelUnavailable` | `parse` |
| 3 | `上游响应结构与预期不符` | `上游响应结构与预期不符：上游响应结构与预期不符` | `internal/channel/fliggy/search.go:494` | `fliggy_domestic.searchow` | 查价段 | `ChannelUnavailable` | `parse` |
| 4 | `响应缺少 data 字段` | `上游响应结构与预期不符：响应缺少 data 字段` | `internal/channel/fliggy/search.go:251` | `fliggy_domestic.searchow` | 查价段 | `ChannelUnavailable` | `parse` |
| 5 | `data 字段不是对象` | `上游响应结构与预期不符：data 字段不是对象` | `internal/channel/fliggy/search.go:259` | `fliggy_domestic.searchow` | 查价段 | `ChannelUnavailable` | `parse` |
| 6 | `响应缺少 data.flight 字段` | `上游响应结构与预期不符：响应缺少 data.flight 字段` | `internal/channel/fliggy/search.go:262` | `fliggy_domestic.searchow` | 查价段 | `ChannelUnavailable` | `parse` |

「查价段」的界定：`SearchOW` 从 `internal/channel/fliggy/search.go:195` 进入，
其 202 / 206 行先做两次 `ResolveCity`（城市解析段），成功后才在 238 行起进入上表六处的可达范围。

### 1.2 对照表前提的纠正：`decodeObject` 不是「城市解析与查价共用入口」

对照表原文称「485/491/494 是 `decodeObject` 共用入口（城市解析与查价都走它）」。**在当前代码里这句不成立**，需要更正：

- `decodeObject` 在全仓**只有一个调用方**：`internal/channel/fliggy/search.go:238`（`SearchOW` 内）。
  ⇒ **485 / 491 / 494 只在查价段可达**，Op 恒为 `fliggy_domestic.searchow`。
- 城市解析段**不经过** `decodeObject`：`CitySearch` 把响应体交给 `internal/geo/parse.go:105` 的
  `ParseFliggyCities`（`internal/channel/fliggy/city.go:54`）。它有**自己的一组 4 处 detail**，
  Op 恒为 `geo.ParseFliggyCities`（`internal/geo/parse.go:106`），**渠道标识**由
  `internal/channel/fliggy/city.go:56` 的 `withChannel` 补成 `fliggy_domestic`：

  | 城市解析段 detail | 代码位置 | Op | 完整 Message |
  |---|---|---|---|
  | `响应既不是 JSON 也不是 JSONP` | `internal/geo/parse.go:110` | `geo.ParseFliggyCities` | `上游响应结构与预期不符：响应既不是 JSON 也不是 JSONP` |
  | `result 字段不是对象` | `internal/geo/parse.go:114` | `geo.ParseFliggyCities` | `上游响应结构与预期不符：result 字段不是对象` |
  | `缺少 result 字段` | `internal/geo/parse.go:117` | `geo.ParseFliggyCities` | `上游响应结构与预期不符：缺少 result 字段` |
  | `result 不是数组` | `internal/geo/parse.go:124` | `geo.ParseFliggyCities` | `上游响应结构与预期不符：result 不是数组` |

- 另需注意：`ResolveCity` 自己还有两个**非 parse** 的出口（`internal/channel/fliggy/city.go:82-98` 的
  三字码兜底、104-105 的 `查不到城市：<key>` → `ErrNotFound`），它们**不**落在上表六处里。

**结论：六处 detail 全部落在查价段、Op 全部是 `fliggy_domestic.searchow`；城市解析段的失败会带
`geo.ParseFliggyCities` 这个 Op，靠 Op 即可与六处区分开。**

---

## 2. 根因假设清单（按证据强弱排序）

### H1（已确证）`data.flight[].stop` 实为数字，`rawFlight.Stop` 声明为 `string`，整包反序列化失败

- **缺陷位置**：`internal/channel/fliggy/search.go:278`（`Stop string \`json:"stop"\``），
  失败点在 `internal/channel/fliggy/search.go:258-260`。
- **证据（上游事实）**：归档里两份**真实国内 `searchow` 载荷**
  `fzcap-2026-12-05/r2.json` 与 `fzcap-2026-12-05/out.json`，
  `data.flight[].stop` 在 **49/49 条**上都是 JSON **数字**（`int`），**0 条**是字符串。
- **证据（仓库事实）**：
  - `reference/channel-facts.yaml:375` 把它标成 `type: string` ← **这个标注是错的，是缺陷源头**；
  - `docs/fliggy-domestic-feasibility.md:70` 的样例写的是 `"stop": 0,`（**数字**），
    即**文档与 yaml 自相矛盾**，代码跟了 yaml；
  - `internal/channel/fliggy/testdata/search_two_flights.json` 的夹具写的是 `"stop": "0"`（**字符串**）
    ⇒ **夹具把错误的类型固化了**，所以这个缺陷从未被现有测试抓到。
- **因果链**：真实响应 → `search.go:238` `decodeObject` 成功（顶层是合法 JSON 对象）→
  `search.go:249-252` 取到 `data` → `search.go:258` `json.Unmarshal(dataRaw, &data)` 遇到
  `stop` 数字 vs `string` ⇒ Go 反序列化**整个数组失败**（不是只丢一个字段）→
  `search.go:259` 报 `data 字段不是对象` → `search.go:501-505` `upstreamChanged` ⇒
  `apperr.ErrUpstreamChanged` / `ClassParse` ⇒ 对外 `errorType=ChannelUnavailable`、内部 class `parse`。
- **验证方式（离线，已完成）**：把 `internal/` 复制到**仓库外**的临时目录，用**未改动**的适配器代码
  直接喂 `r2.json` / `out.json` 的真实字节：
  ```
  r2.json  => data 字段不是对象: json: cannot unmarshal number into Go struct field rawFlight.flight.stop of type string
  out.json => data 字段不是对象: json: cannot unmarshal number into Go struct field rawFlight.flight.stop of type string
  ```
  再在同一副本里**只**把 `Stop` 放宽为 `json.RawMessage`（并把 `search.go:323` 的
  `strconv.Atoi(strings.TrimSpace(string(raw.Stop)))` 适配过去），两份载荷立刻全部解析成功：
  ```
  r2.json  => OK flights=49 | 有对外价=49 | stops解析出=49
  out.json => OK flights=49 | 有对外价=49 | stops解析出=49
  ```
  ⇒ **`stop` 的类型不匹配是唯一阻断项**，改它一个字段即可解锁全部数据。
- **是否需要 owner 授权**：**不需要**（全程离线、零网络、只读）。

### H2（强）detail 文案 `data 字段不是对象` 是**误报**，它掩盖了真实原因

- **证据（代码）**：`internal/channel/fliggy/search.go:259` 的文案断言「`data` 不是对象」，
  但 `data` **确实是**对象（`r2.json` 顶层就是 `{"data":{...}}`）；失败的真实原因是
  `data` **内部某个字段的类型**对不上。
- **影响**：这条误报直接把排查引向「上游把 `data` 换成了数组/字符串」，而真实原因是「某个
  叶子字段的类型从 string 变成了 number」——这正是 item 15 没能定位的原因之一
  （`docs/fliggy-price-basis.md:116-118`：只拿到「三者之一」，无法区分）。
- **同类风险**：Go 的 `json.Unmarshal` 对**数组**是**全有全无**语义——`flight[]` 里**任意一条**
  的**任意一个**字段类型不匹配，整个 `data` 就解不出来，49 条航班一起陪葬。
  ⇒ 这也意味着：**一次上游微调就能让整个渠道归零**，而错误文案对此毫无提示。
- **验证方式（离线，已完成）**：见 H1 的复现输出（错误原文含
  `cannot unmarshal number into Go struct field rawFlight.flight.stop of type string`，
  但这条原文在**内部 cause** 里，**不会**出现在对外 `Message` 里）。
- **是否需要 owner 授权**：**不需要**。

### H3（中）`buildPrice` 在**航班顶层**，适配器却从 `cabin` 里读 ⇒ 静默丢字段（**不是** parse 断点）

- **证据（上游事实）**：`r2.json` / `out.json` 中，`data.flight[].buildPrice` 在 **49/49 条**上存在
  （值 190 等），而 `data.flight[].cabin.buildPrice` 在 **0/49** 上存在。
- **证据（代码）**：`internal/channel/fliggy/search.go:287` 把 `buildPrice` 挂在 `rawCabin` 上
  （即 `cabin.buildPrice`），`search.go:333-335` 也从 `raw.Cabin.BuildPrice` 取值。
- **证据（文档矛盾）**：`docs/fliggy-domestic-feasibility.md:71-72` 把 `buildPrice` 画在 `cabin` 里面，
  `reference/channel-facts.yaml:389` 的 `price_fallback_order: [price, ticketPrice, buildPrice]`
  也没写清它的层级 ⇒ **yaml 与可行性文档都写错了**。
- **影响**：即使 H1 修好，`HasBuildPrice` 对 49 条**全部**为 `false`、`BuildPriceCents=0`
  ⇒ `buildPrice` 这个字段**永远拿不到**。这直接关系到 item 15 没能回填的 U1（`buildPrice` 含税口径）
  与 U7，以及 `docs/fliggy-price-basis.md` 的 F 行。
- **注意**：它**不产生** parse 失败——它是**无声的数据丢失**，比 parse 失败更难发现。
- **验证方式（离线，已完成）**：H1 的「只改 `stop`」补丁跑完后，输出为
  `有buildPrice=0`（49 条全部拿不到 buildPrice），确认与上游事实一致。
- **是否需要 owner 授权**：**不需要**。

### H4（中）缺陷源头是**事实台账写错**，且**夹具与台账同错** ⇒ 回归网失效

- **证据**：`reference/channel-facts.yaml:375`（`stop` 标 `string`）与
  `internal/channel/fliggy/testdata/search_two_flights.json`（`"stop": "0"`）**错得一致**，
  于是 `go test ./internal/channel/fliggy/...` 全绿而线上必然失败。
- **证据**：同一份台账还把 `buildPrice` 的层级写错（H3），说明台账是**转写**而非**实测快照**。
- **含义**：这不是「上游最近变了」，而是**台账从未被真实载荷校准过**。修 `stop` 时若不同时
  校准台账与夹具，下一个字段（`discount` / `cabinClass` / `oilPrice` …）会重演同样的失败。
- **验证方式（离线，已完成）**：比对台账、可行性文档、夹具、真实载荷四者对同一字段的类型标注。
- **是否需要 owner 授权**：**不需要**（但**修**需要——见 §5）。

### H5（弱，需 owner 授权才能证实）HTML 壳 / x5 风控页会被当成「正常 200」⇒ 落到 detail 491 而非风控分类

- **证据（代码）**：`internal/httpx/errors.go` 的 `detectBodySignal` 只扫**正文前 4096 字节**
  （`htmlHeadBytes`），而归档里的真实风控页 `after_captcha.html`（320KB）的
  `captcha` / `x5sec` / `_____tmd_____` / `punish` 特征串**全部落在 4096 字节之后**；
  飞猪自己的 `detectX5`（`internal/channel/fliggy/fliggy.go:161-172`）是**全量扫描**，能认出来。
- **含义**：若某次 `searchow` 返回的是 HTML 壳/风控页，`internal/httpx` 会把它当**正常 200 响应体**
  上交 ⇒ 落到 `search.go:491`（`响应既不是 JSON 也不是 JSONP`），
  **而不是** `ChallengeRequired`。这条路径与 H1 产生的对外分类不同（parse vs 风控），
  所以它**必须**被排除才能断定「就是 H1」。
- **为什么仍列为假设**：item 15 **没有记录**响应正文（按纪律不回显），也没有记录 HTTP 状态码，
  ⇒ **无法离线排除**「那次返回的根本不是 JSON」。这正是 §4 要求下一次打印 `HTTP 状态码`
  与 `JSON 顶层键名` 的原因。
- **验证方式**：需要**一次真实请求**（消耗一次 owner 诊断授权），打印 §4 的最小清单即可判定。
- **是否需要 owner 授权**：**需要**。

---

## 3. 归档里的真实国内样本（本次诊断的关键发现）

> **更正**：任务说明里「国内端点 `searchow/search.htm` 没有数据载荷样本」这句**不成立**。
> 全归档检索后发现**存在两份真实的国内 `searchow` 数据载荷**，且**正是 item 15 记的那条航线**。

| 文件 | 大小 | 内容 | 与本次诊断的关系 |
|---|---|---|---|
| `fzcap-2026-12-05/r2.json` | 71 KB | 真实国内 `searchow` 响应：`data.flight[]` 49 条 | **决定性证据**（H1/H3） |
| `fzcap-2026-12-05/out.json` | 100 KB | 同上，另一份 | 第二份独立复核 |
| `fzcap-2026-12-05/result.html` | 344 KB | 真实**浏览器**发出的国内 `searchow` 请求 URL（含 `callback=jsonp159`、`ua=`、`tripType=0`、`depCity=BJS`、`arrCity=HGH`、`depDate=2026-12-05`） | 交叉校验请求形态 |

**交叉校验（载荷 ↔ 已有文档一致）**：`r2.json` / `out.json` 的
`depCityCode=BJS`（北京）/ `arrCityCode=HGH`（杭州）、`flight` **49 条**、
`cabin.price` **最低 250**，与 `docs/fliggy-domestic-feasibility.md:115`
「连续 5 次请求同一航线，结果完全一致（49 个航班，最低价 250）」**完全吻合**
⇒ 这两份载荷就是可行性文档记的那次真实请求的响应，**可信**。

**载荷结构要点（供 §5 改动参考）**：
- 顶层：`{data:{aircodeNameMap, airportMap, arrCityCode, arrCityName, depCityCode, depCityName, flight[], flightTypeMap, insurePromotionInfo}}`
  ⇒ 与 `reference/channel-facts.yaml:361-362` 的 `wrapper: json` / `root: data.flight[]` 一致。
- `flight[].stop`：**数字**（49/49）。
- `flight[].buildPrice`：**存在**（49/49，航班顶层）；`flight[].cabin.buildPrice`：**不存在**（0/49）。
- `flight[].depTime` / `arrTime`：`"2026-12-05 21:35"`（**无秒**，16 字符）。
- `flight[].depTerm`：`"--"`；`arrTerm`：`"T3"`；`flightType`：`"321"`（字符串）。
- `cabin.price` / `cabin.ticketPrice` / `cabin.discount`：**数字**；`cabin.specialType`：字符串（`"经济舱"`）。

---

## 4. 离线手段矩阵：不触上游能把「那次失败」缩小到 6 处中的哪几处？

### 4.1 先看结构性收敛

`SearchOW` 的调用链（`internal/channel/fliggy/search.go:195-266`）是**严格串行**的：

```
SearchOW
 ├─ 202 ResolveCity(dep)  ─┐ 城市解析段（op = geo.ParseFliggyCities / fliggy_domestic.resolve_city）
 ├─ 206 ResolveCity(arr)  ─┘   ↑ 任一失败 ⇒ 直接 return，**后面 238 行不可达**
 └─ 232 doGet(searchow) → 238 decodeObject → 249 取 data → 258 解 data → 264 normalizeFlights
                            ↑ 查价段（六处 detail 全在这里）
```

⇒ **只要 `searchow` 那一次请求真的发出去了**，失败就必然在查价段，城市解析段已成功。
item 15 记的是「内部上游请求：城市解析 2 次 + 查价 1 次」（`docs/fliggy-price-basis.md:115`），
**读法 A**（这是**实际发生**的请求计数）：查价请求已发出 ⇒ 城市解析段成功 ⇒ 失败在**六处之一**。
**读法 B**（这是**计划**的调用序列）：计数不能定位到段。

**这两种读法无法离线区分**——因为 item 15 只记了计数，没记「哪一次请求真的发了」。
这正是 §6 最小打印清单里必须带 `Op` 的原因：`Op=geo.ParseFliggyCities` ⇒ 城市段；
`Op=fliggy_domestic.searchow` ⇒ 查价段（六处之一）。

### 4.2 逐条方法

| # | 离线手段 | 可行性 | 能否区分「空响应 / 非 JSON 也非 JSONP / 结构与预期不符」三类 | 能缩小到 |
|---|---|---|---|---|
| M1 | **历史抓包样本离线复现**（本次采用） | ✅ **已完成**。仓库外临时副本 + 未改动的适配器代码 + 真实载荷字节 | ✅ **能**——三类各有唯一的失败点：`decodeObject` 对空体在 485 短路；对 HTML/非 JSON 在 491 短路；对「是合法 JSON 但内部字段类型不符」在 258 失败、落到 259 | **已定案：H1 ⇒ 缩小到「detail 259（`data 字段不是对象`）× Op `fliggy_domestic.searchow`」** |
| M2 | **本地夹具复现** | ⚠️ **本次不可用**。`internal/channel/fliggy/testdata/` 的夹具是**合成的**（带 `"synthetic": true`），且 `stop` 写成字符串 `"0"` ⇒ 夹具复现只会「复现成功」，掩盖真实缺陷 | ❌ 不能——夹具的字段类型与上游不符，复现不出真问题 | 否 |
| M3 | **离线样本文件静态结构比对**（台账 / 可行性文档 / 夹具 / 真实载荷 四方对照） | ✅ **已完成**。已定位两处矛盾：`yaml:375` 的 `stop: string` vs 载荷数字；`feasibility.md:72` 的 `cabin.buildPrice` vs 载荷顶层 `buildPrice` | ⚠️ **部分能**——能发现「台账类型写错」这一类，但不能独立判断「那次失败属于三类中的哪一类」 | 缩小到「结构类」，但**不能**定位到具体 detail 号 |
| M4 | **历史 HTML 壳作为反例** | ⚠️ 可做但**不足以定案**。三个 HTML 是页面壳（`flightList`/`searchow`/`poller.do` 全 0 命中），`result.html` 里也没有内嵌航班载荷 ⇒ 只能证明「壳页会落到 491」，不能证明「那次返回的就是壳页」 | ✅ 能——壳页/风控页 ⇒ 491；但**不能**证明 item 15 那次就是这种情况 | 只能排除、不能确认 |
| M5 | **对 `internal/httpx` 的离线行为复现** | ✅ **已完成**（仓库外副本）。`detectBodySignal` 只看前 4096 字节 ⇒ 真实风控页 `after_captcha.html` 的特征串在 4096 之后，httpx 会把它当**正常 200**；飞猪自己的 `detectX5`（全量扫描）能认出来 | ✅ 能——但只覆盖「响应是 HTML」这一子类；**不覆盖**「响应是合法 JSON 但结构变了」 | 排除 H5 的**表现路径**，不排除其**存在** |

### 4.3 离线手段能做到的极限

**能做到**（无需任何授权，已完成）：

1. 把「失败发生在查价段还是城市解析段」这个二元问题，**在拿到 `Op` 的前提下**收敛到查价段；
2. 把「三类里的哪一类」收敛到**结构类**（`data` 内部字段类型不匹配），并**精确到 detail 259**；
3. 给出该 detail 对应的**唯一物理成因**：`stop` 的类型不匹配（并证明它是唯一阻断项）；
4. 顺带定位一个独立的静默缺陷：`buildPrice` 层级错（H3）。

**做不到**（仍缺证据）：

1. **不能证明 item 15 那一次返回的响应体与 `r2.json` / `out.json` 同形**——归档载荷是 2026-12-05
   抓的，item 15 是 2026-12-06 跑的；上游若在两天内改过结构，H1 就不是全部原因。
   ⇒ 需要 §6 的最小打印清单做一次确认。
2. **不能排除「那次返回的根本不是 JSON」**（H5）——因为当时没记 HTTP 状态码、也没记顶层键名。
3. **不能证明 `stop` 是唯一在两天内变过的字段**（M3 只能查出「台账写错」的那些）。

---

## 5. 建议改动（**未实施**，待 owner 拍板）

> 本次是只读诊断，**一行生产代码都没改**。以下全部是**建议**，不是已做的事。
> 改动会触及解析口径，按治理流程需要 owner 授权。

### 5.1 必修（H1）：`stop` 的类型

`internal/channel/fliggy/search.go:278`：

```go
// 现状（会与真实上游的数字型 stop 冲突）
Stop string `json:"stop"`
```

建议二选一：

- **方案 A（推荐，向后兼容数字与字符串）**：改成 `Stop json.RawMessage`，
  并把 `search.go:323` 的 `strconv.Atoi(strings.TrimSpace(string(raw.Stop)))`
  改成对 `raw.Stop` 先去引号再 `Atoi`；
- **方案 B（严格贴合上游）**：改成 `Stop int`，但这样一旦上游改回字符串又会全包失败。

**取 A** 的理由：上游 `stop` 是「经停数」，数字/字符串都见过；`json.RawMessage` + 容错解析
对两种形态都成立，**不会**再出现「一个字段的类型变化让整个 `flight[]` 归零」。

### 5.2 建议一并修（H3）：`buildPrice` 的层级

`internal/channel/fliggy/search.go:287`（在 `rawCabin` 上）⇒ 应上移到 `rawFlight` 顶层
（真实上游就是航班顶层，49/49）。取不到时**保持现状的「不填」语义**，不要用 `price` 冒充。

### 5.3 建议改（H2）：detail 文案

- `search.go:259` 的 `data 字段不是对象` 改为能区分「`data` 不是对象」与「`data` 内字段类型不匹配」
  （例如把 `json.Unmarshal` 的原始错误一并写进 detail，**只写错误类型与字段路径，不回显响应正文**）。
- `search.go:494` 的 detail 拼出来是 `上游响应结构与预期不符：上游响应结构与预期不符`
  （前缀 `search.go:504` + detail 本身重复）⇒ 建议改掉重复。

### 5.4 必须同步的台账 / 夹具（H4，否则回归网仍失效）

- `reference/channel-facts.yaml:375`：`stop` 的 `type: string` ⇒ 改为数字（或注明「数字或字符串」）。
- `reference/channel-facts.yaml:389`：`price_fallback_order` 补注 `buildPrice` 的层级是**航班顶层**。
- `docs/fliggy-domestic-feasibility.md:72`：`buildPrice` 从 `cabin` 里挪到航班顶层。
- `internal/channel/fliggy/testdata/search_two_flights.json`：把 `"stop": "0"` 改成数字 `0`
  ——**并加一条「`stop` 为数字」的真实回归夹具**，否则同类缺陷还会重演。
- **原则**：夹具应当是**真实载荷的脱敏快照**，不是手写合成体。现在两份 `testdata` 都带
  `"synthetic": true` 标记，这正是它们没能挡住 H1 的原因。

### 5.5 建议的回归验证

1. 用 `r2.json` / `out.json` 脱敏后作夹具，断言：解析出 49 条、`stop` 正确、
   `price` 有值、`buildPrice` 有值（**改完 H3 后**）。
2. 断言 `stop` 为**数字**和**字符串**两种形态都能解析（防止方案 A 回退）。
3. 断言「`data` 内任一叶子字段类型不符」时，错误 detail **能区分于**「`data` 不是对象」。

---

## 6. 下一次真实请求的最小打印清单（若要最终定位）

**只打印这 5 项，不打印响应正文、不打印请求头、不打印任何凭证**：

| 字段 | 取值来源 | 用途 |
|---|---|---|
| `errorType` | 对外 `errorType`（`internal/coverage/coverage.go:219` → `apperr.KindCode`） | 区分 parse / 风控 / 超时 / 城市解析不到 |
| `Message` 里的 **detail** | `Message` 去掉前缀 `上游响应结构与预期不符：`（`search.go:504` / `internal/geo/parse.go:315`） | 定位到**具体一处 detail** |
| `Op` | `apperr.Error.Op`（`search.go:72-74`、`internal/geo/parse.go:106`） | 区分查价段 vs 城市解析段 |
| **HTTP 状态码** | 上游响应状态 | 区分「200 但内容变了」 vs「上游直接报错」 |
| **JSON 顶层键名**（**只要键名，不要值**） | 响应体解析出的顶层 key 列表 | 区分「有 `data` 但里面结构变了」 vs「顶层就没有 `data`」 vs「压根不是 JSON」 |

**唯一定位性（重要）**：

- **只拿到 `detail` + `Op` 两个字符串，即可唯一定位到上表六处之一**——因为六处的 (detail, Op) 组合
  两两不同（`Op` 全是 `fliggy_domestic.searchow`，六个 detail 各不相同）。
- 再补上 `HTTP 状态码` + `JSON 顶层键名`，就能把「三类」也一并定死：

  | 观察到的组合 | 结论 |
  |---|---|
  | detail=`上游响应体为空` | 空响应类（485） |
  | detail=`响应既不是 JSON 也不是 JSONP` + 状态码 200 + 顶层键名**取不到** | 非 JSON 也非 JSONP 类（491），含 HTML 壳 / 风控页（H5） |
  | detail=`上游响应结构与预期不符` | 是 JSON 但顶层结构变了（494） |
  | detail=`响应缺少 data 字段` + 顶层键名**不含** `data` | （251） |
  | detail=`data 字段不是对象` + 顶层键名**含** `data` | （259）——**H1 就在这里** |
  | detail=`响应缺少 data.flight 字段` + 顶层键名**含** `data` | （262） |

- **顺带纠正一处记录口径**：item 15 记的 `errorType=parse` **不是**对外 `errorType`。
  `ErrUpstreamChanged` 的对外 `errorType` 是 `ChannelUnavailable`
  （`internal/apperr/apperr.go` 的 `KindCode` 映射，PM 2026-12-05 定案），
  而 `"parse"` 是**内部 class**（`internal/apperr/apperr.go:165` `ClassParse = KindParse = "parse"`），
  落在 `channelsFailed[].class` 字段（`internal/coverage/coverage.go:220`、
  `internal/mcpserver/aggregate.go:585-590`）。对外 `errorType` 的合法枚举里**没有** `parse`。
  ⇒ 后续台账/文档里请写 **`errorType=ChannelUnavailable` + `class=parse`**。

---

## 7. 聚合层口径（第三份只读来源）

- `internal/mcpserver/aggregate.go:143-144`：`NotFound` 是「因**城市解析不到**而未参与的渠道」，
  **不进任何集合、也不计入 `Attempted`**。
- parse 失败**不是** NotFound：它是**真正的渠道级失败**，进 `channelsFailed`
  （`internal/coverage/coverage.go:219-222`），并计入 `Attempted`。
- 因此 item 15 那次的聚合层判据是 `res.Coverage.AllFailed()` ⇒ 对外
  `errorType=AllChannelsUnavailable`（`internal/mcpserver/aggregate.go:553-558`），
  **不是** `NotFound`。
  ⇒ **「飞猪查不到数据」与「飞猪解析失败」在对外 errorType 上是两回事**，
  这也解释了为什么 item 15 记录的是 `parse` 而不是 `NotFound`。

---

## 8. 已知局限（**已按实际检索结果更正**）

1. **归档里有真实国内 `searchow` 载荷**（`r2.json` / `out.json`，各 49 条航班）——
   任务说明里「国内端点没有数据载荷样本」这句**不成立**，本诊断的最大证据就来自这里。
   同时，归档里**没有**真实的 `city_search.do` 响应样本（`rc.js` / `rc2.js` 只是含
   `city_search` 字样的前端打包产物），⇒ **城市解析段无法用真实载荷离线验证**，
   只能靠 §4.1 的结构性论证 + `Op` 打印来定位。
2. **6 条 `poller_resps.jsonl` 记录仍属国际线**（`sijipiao.fliggy.com/ie/flight_search_result_poller.do`），
   且响应体只保留**前 800 字节**的头部 ⇒ 对国内 `searchow` 的解析**没有直接参考价值**
   （结构也不同：国际线是 `data.flightItems[].flightInfo[]`）。
3. **三个 540KB 的 HTML 仍是页面壳**：`home.html` / `citydom.html` / `tab_flight.html` 里
   `flightList` / `searchow` / `poller.do` / `search.htm` / `__NEXT_DATA__` / `__INITIAL_STATE__`
   **全部 0 命中**（数据靠 XHR 拉）⇒ 它们只能作为「HTML 壳会落到 491」的**反例**，不能定案。
4. **`r2.json` / `out.json` 抓于 2026-12-05，item 15 跑于 2026-12-06** ⇒ 严格说，
   两者**不保证同形**。H1 是「用 12-05 的真实载荷证明适配器必失败」，
   要证明「item 15 那次就是 H1」仍需 §6 的一次最小打印确认。
5. **`errorMsg` 文案集合仍未穷举**（U9），但**多了一条反推结论**：
   `errorMsgOf` 的检查在 `internal/channel/fliggy/search.go:242`，
   **早于** 258 行的 `data` 反序列化 ⇒ 若响应带**非空** `errorMsg`，会先被 242 行拦下、
   走 `mapErrorMsg`（`search.go:464-477`：`查不到城市信息` → NotFound /
   `没有查询到满足您筛选条件的航班` → 无数据 / 其余 → 上游参数错误），**根本走不到 259**。
   本次两份真实载荷**不带** `errorMsg`。
   ⇒ 反推：**item 15 拿到的是 parse 错误 ⇒ 那次响应没有非空 `errorMsg`**，
   否则会是 NotFound / 无数据 / 上游参数错误三者之一。
   ⇒ 但 U9（文案枚举）本身仍需一次真实请求或带 `errorMsg` 的样本。
6. **本诊断没有验证 `httpx` 之外的上游行为**：请求头 / Referer / UA 是否仍被上游接受，
   本次**完全没测**（零网络）。归档 `result.html` 显示真实浏览器发 `searchow` 时带
   `callback=jsonp159` 与 `ua=`，而适配器**不带** `callback`（`search.go:218-229` 的 query 集合）
   ——`decodeObject` 对纯 JSON 与 JSONP 都兼容（`search.go:488-495`），
   所以这**不是**本次失败的原因，但「不带 `callback` 是否仍能稳定取到 JSON」属**未验证项**。

---

## 9. 授权状态小结

| 事项 | 是否需要 owner 诊断授权 | 状态 |
|---|---|---|
| H1 定位（`stop` 类型） | **不需要** | ✅ 已离线确证 |
| H2 定位（detail 误报） | **不需要** | ✅ 已离线确证 |
| H3 定位（`buildPrice` 层级） | **不需要** | ✅ 已离线确证 |
| H4 定位（台账 / 夹具同错） | **不需要** | ✅ 已离线确证 |
| H5 排除（那次返回是不是 HTML 壳） | **需要**（一次真实请求 + §6 最小清单） | ⏳ 未做 |
| 「item 15 那次 == H1」的最终确认 | **需要**（同上，一次即可同时解决 H5） | ⏳ 未做 |
| 采纳 §5 的代码 / 台账 / 夹具改动 | **需要**（owner 拍板解析口径） | ⏳ 未做 |

**结论：还差一次 owner 诊断授权**——但**只需一次**，用 §6 的 5 项最小清单即可同时关闭
H5 与「item 15 == H1」两个缺口。**在此之前，H1/H2/H3/H4 四条已可推进**（改动本身仍需 owner 拍板，
但**诊断结论**已不需要再花授权）。

---

## 附：本次诊断的复现方法（离线、可重跑）

1. 把 `internal/` 与 `go.mod` / `go.sum` 复制到**仓库外**的临时目录（仓库本身不落任何改动）；
2. 在临时副本里写一个探针测试：直接读归档里 `r2.json` / `out.json` 的字节，
   调**未改动**的 `fliggy.Adapter` 解析路径；
3. 观测到 `data 字段不是对象: json: cannot unmarshal number into Go struct field rawFlight.flight.stop of type string`；
4. 再在同一副本里**只**把 `Stop` 放宽为 `json.RawMessage`（并适配 `search.go:323` 的 `Atoi` 调用），
   观测到 49 条航班全部解析成功、`有对外价=49`、`有buildPrice=0`。

全程**未发出任何网络请求**，未修改仓库内任何文件；探针副本与测试文件均在仓库外。
