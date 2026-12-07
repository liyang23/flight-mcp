# item 23 只读调查：`qunar_list` 的签名上下文到底从哪个请求来

**调查人**：orca worker（只读调查笔）
**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch` —— **未改任何仓库文件、未提交**（`git status --porcelain` 干净）
**日期**：2026-12-07
**预算回填**：**模型调用 35 次 / 工具调用 45 次**（预算 ≤40 / ≤60）；**页面加载 12 次**（预算 ≤15）

---

## 0. 结论速览（TL;DR）

1. **签名方案没变**：`pre` / `csht` / `wps` / 6 位 hex 随机名 token 头**仍然齐备**，且仍然出现在 **`POST https://m.flight.qunar.com/flight/api/touchInnerList`** 这一条请求上。**派工单第 4 条（「web 端签名方案已变」）不成立。**
2. **真正的根因是 URL 查询参数名**：页面要的是 **`depCity` / `arrCity` / `goDate`**（外加可选 `from=touch_index_search`），而 sidecar 现在拼的是 **`dep` / `arr` / `date`** ⇒ 页面**不触发搜索** ⇒ `touchInnerList` 命中数 = 0、签名头自然为空。**这是除 `await` 缺失之外的第二处独立缺陷**，两处都必须修。
3. **不需要任何 UI 交互**：直接打开 m 站列表页并带上正确参数，页面**自动**发出列表请求。实测 **6/6 次命中**（含三字码、无 `from`、同 context 二次导航等变体）。
4. **不需要做城市名解析**：URL 里的 `depCity`/`arrCity` 用**城市名**（北京/杭州）或**三字码**（PEK/HGH）都能触发，页面把 URL 值原样回显进请求体。
5. **PC 站不可行**：`flight.qunar.com/site/oneway_list.htm` **302 跳到 `www.qunar.com` 首页**，没有 Bella、没有 piccolo SDK、没有任何签名头。
6. **采集头与发请求必须同会话**（未确证但结构性风险高）：sidecar 用 `browser.newContext()` 起**全新匿名** context，而 Go 侧用**凭证文件里的登录 cookie** 发请求 ⇒ 算 Bella / 采头的风控会话是匿名的，请求却带登录 cookie。Bella 的 `envHash` 里含 piccolo 会话标识（`3063##<会话标识>##<时间戳>`），跨会话不一致时上游极可能判签名失败。**建议一并修**（见 §4.2 B 项）。

---

## 1. 候选清单（逐个实测）

> 说明：探针在浏览器侧 **abort** 掉所有价格/配置类接口（`touchInnerList`、`getAsyncPrice`、`priceCalendar`、`lowestPrice`、`getAirLine`、`getConfig`），**只观察请求头、不真正打到价格接口**；不读任何响应正文。cookie / `pre` / Bella 一律只记 `sha256[:8]` 指纹与长度。

| # | 候选 | 页面加载 | 是否发出列表请求 | 请求 URL + 方法 | `pre`/`csht`/`wps` | 随机名 token 头 | cookie 名前缀 |
|---|---|---|---|---|---|---|---|
| 1 | **m 列表页** `?depCity=北京&arrCity=杭州&goDate=2026-12-20&from=touch_index_search` | 5（C1/C3/C10×2/C12） | ✅ **是** | `POST m.flight.qunar.com/flight/api/touchInnerList`（无 query，参数全在 body） | **pre ✅ / csht ✅ / wps ✅** | ✅ 6 位 hex（`971383`/`2d66ef`/`1b26bf`/`a3b06a`/`c14e84`…） | QN1/QN48/QN300/QN601/QN602/QN603/QN611/QN612/QN621/QN668/F234/F235/Alina + **`ctt_june`/`ctf_june`/`cs_june`/`quinn`** |
| 2 | m 列表页 **sidecar 现参数** `?dep=北京&arr=杭州&date=2026-12-20`（基线复现） | 1（C2） | ❌ **否（0 条）** | —— | ❌ 无 | ❌ 无 | **与候选 1 完全相同**（含 june 四兄弟） |
| 3 | m 列表页 `?depCity&arrCity&goDate`（**无 `from`**） | 1（C4） | ✅ 是 | 同上 | ✅✅✅ | ✅ | 同上 |
| 4 | m 列表页 `?depCity=PEK&arrCity=HGH&goDate=…&from=…`（**三字码**） | 1（C11） | ✅ 是 | 同上 | ✅✅✅ | ✅ | 同上 |
| 5 | **PC 站** `flight.qunar.com/site/oneway_list.htm?from=flight_dom_search&dep=…&arr=…&date=…` | 1（C6） | ❌ 否 | —— | ❌ 无（`window.Bella` undefined、无 piccolo SDK） | ❌ | 仅 QN1/QN300/QN99 |
| 6 | **m h5 入口页** `m.flight.qunar.com/h5/flight/`（不交互） | 1（C7） | ❌ 否（只发 `GET /gw/f/touch/flight/recommend/city`、`/touch/api/tabconf`、`/touch/api/advertisement`） | —— | 该 GET 上有 pre ✅ / csht ✅ / **wps ❌** | ✅ | 同上 |
| 7 | m h5 入口页 + **点开城市面板**（`#cityselect`） | 1（C8） | ❌ 否 | —— | 同候选 6 | ✅ | 同上 |
| 8 | m h5 入口页 + **点 `.searchBtn`「搜索」** | 1（C9） | ✅ **是** | 同上 | ✅✅✅ | ✅ | 同上 |
| 9 | m 列表页 **同 context 二次导航**（稳定性/生命周期用） | 2（C10） | ✅ 是（两次各一条） | 同上 | ✅✅✅ | ✅（**两次头名不同**） | 同上 |

**候选 8 额外发现（真实 App 自己产生的规范 URL）**：

```
https://m.flight.qunar.com/ncs/page/flightlist
  ?depCity=北京&arrCity=上海&goDate=2026-12-08&from=touch_index_search&child=0&baby=0&cabinType=0
```

⇒ **官方前端就是用 `depCity`/`arrCity`/`goDate`/`from` 这组参数名**，与派工单里的猜测一致（派工单原文只给了路径）。

---

## 2. 决定性变量（什么触发、什么不触发）

| 变量 | 结论 |
|---|---|
| **查询参数名** | ✅ **决定性**。`depCity`/`arrCity`/`goDate` ⇒ 触发；`dep`/`arr`/`date` ⇒ 不触发（页面照常加载、cookie 照常落下，但就是不发搜索）。 |
| **页面路径** | ✅ 必须是 m 站 `/ncs/page/flightlist`。PC 站已 302 到首页，无从谈起。 |
| **UI 交互** | ❌ **不需要**。直开即自动搜索（h5 首页则相反：不点「搜索」就不发列表请求）。 |
| **`from=touch_index_search`** | ⚪ **可选**。不带也触发；带上时页面 body 里也会多一个 `from` 字段（不带则 body 里没有该字段）。 |
| **参数值形态** | ⚪ 城市名（`北京`/`杭州`）与三字码（`PEK`/`HGH`）**都可以**，页面把 URL 值**原样回显**进请求体（实测 `echoDep/echoArr/echoDate` 全为 true）。 |
| **日期** | `goDate=YYYY-MM-DD` 实测可用。 |

---

## 3. 签名头与 Bella 的性质（本轮新证据）

| 观察项 | 结果 |
|---|---|
| `window.Bella` | 仍是 **function**；`window.june_v` 仍是 **`1683616182042`**（与 `channel-facts.yaml` 登记一致 ⇒ **Bella 算法没变**） |
| `window._pt_` | 仍是 **47 字符串**（各页一致） |
| `pre` 头 | **= `window._pt_` 的前 46 字符**（用 sha256 指纹比对确证：`preEqPt46 = true`，`preEqPt = false`；len 恒 46） |
| `csht` 头 | **存在但为空值**（len = 0，sha256 空串指纹 `e3b0c442`） |
| `wps` 头 | 恒为 **`21`**（fp `6f4b6612`）——**注意**：`navigator.webdriver` 实测为 **false**（已加 `--disable-blink-features=AutomationControlled`，plugins=5、langs=zh-CN）⇒ yaml 里「6/12/21 取决于 `navigator.webdriver`」的说法在本机**复现不出来** |
| 随机名 token 头 | 6 位 hex 键名，**每次页面加载都换一个**（`971383`→`2d66ef`→`1b26bf`→`a3b06a`→`c14e84`）；**同一 page load 内多个请求共用同一个键名**；值长度 32 或 40 |
| `pre` 生命周期 | **每次页面加载都变**（同 context 二次导航：`pt46Fp` 5210dff0 → 3fc8bd3f）⇒ **不能缓存复用**，必须每次现采 |
| 列表请求 body 字段名 | `arrCity, depCity, from, goDate, firstRequest, startNum, sort, r, _v, underageOption, st, __m__, Bella`（h5 表单流会额外带 `child, baby, cabinType`） |
| june cookie 家族 | `ctt_june` / `ctf_june` / `cs_june` / `quinn` 在**「发不发搜索」的两种页面下完全一样** ⇒ **june cookie 不是触发开关，也不携带签名头**；它属于风控 SDK 的会话标识族（与 Bella `envMap.piccolo/shirley` 同族） |
| 签名头的作用域 | h5 首页上 piccolo SDK 会把 `pre`/`csht`/token 头加到**任意 XHR**（`recommend/city`）；但 **`wps` 只出现在列表请求上** ⇒ 头要**从列表请求取**（超集），别从别的请求取 |

---

## 4. 给 PM 的采集方案建议（只写方案，不写代码）

### 4.1 采集流程（推荐：m 站列表页直开，零交互）

1. **打开的 URL**（把 `lib/qunar.js` 的 `LIST_PAGE` 拼法改成这组参数）：
   ```
   https://m.flight.qunar.com/ncs/page/flightlist
     ?depCity=<body.depCity>&arrCity=<body.arrCity>&goDate=<YYYY-MM-DD>&from=touch_index_search
   ```
   - 参数名必须是 `depCity` / `arrCity` / `goDate`（**不是** `dep` / `arr` / `date`）；
   - 值**直接取 Go 侧 body 里的 `depCity` / `arrCity`**（城市名或三字码都实测可触发，不需要额外做城市名解析）；
   - `from=touch_index_search` 建议带上（body 字段集与 Go 侧更一致）；`child=0&baby=0&cabinType=0` 可选，不带不影响触发；
   - `Referer` 仍用 `https://m.flight.qunar.com/ncs/page/flightlist`（无参数）即可。
2. **不做任何 UI 交互**（实测直开即自动搜索；h5 首页反而不点搜索就不发列表请求）。
3. **等哪个请求**：等 **`POST` 且 path 含 `/flight/api/touchInnerList`** 的请求（注意是 POST，URL 上**没有** query 参数，参数在 body 里）。建议**事件驱动**（`page.on('request')` 里按 path 匹配），再兜底 `waitForTimeout(8000~12000)`（Python 参考实现用 12s）。
4. **头从哪个请求取**：**从这条列表请求自身取**（它是超集：`pre`/`csht`/`wps`/随机名 token 头 + `accept`/`accept-language`/`origin`/`x-requested-with`/`referer`）。**不要**从 h5 首页的 `recommend/city` 取 —— 那条没有 `wps`。
5. **`await` 之后怎么用**：
   - `request.allHeaders()` **必须 await**（`lib/browser.js:63` 现在缺 `await` ⇒ `captured` 是个 Promise ⇒ `pickHeaders` 拿到的永远是空对象 —— 这是**独立于参数名的第二处必修点**）；
   - 抓到后沿用现有 `pickHeaders` 过滤：保留 `pre`/`csht`/`wps` + 6 位 hex 随机名 token 头（**键名原样保留**，不要规范化大小写）；
   - **`csht` 是空值头**：Go 侧 `req.Header[key] = []string{""}` 会写成 `csht: `，与浏览器发出的完全一致 ⇒ **不要因为值为空就丢弃这个头**；
   - Bella 仍在**同一个 page load 的页面上下文**里算（`window.Bella(body)`），保证 `envHash`/`piccolo` 与 `pre` 同源。
6. **每次都要现采**：`pre` 与 token 头每次页面加载都变 ⇒ 不能缓存复用。

### 4.2 必须同时处理的两处（否则仍会是 signature_failed）

- **A. `lib/browser.js:63` 缺 `await`**（另一笔 worker 在修，本报告不重复派工）。
- **B. 采集会话 ≠ 发请求会话**（本轮新发现，建议本轮一并裁定）：
  - 现状：`lib/browser.js` 用 `browser.newContext()`（**全新匿名** context，不带任何凭证 cookie），而 Go 侧 `internal/qunarlist/request.go` 用**凭证文件里的登录 cookie** 发请求 ⇒ Bella/piccolo 会话与 cookie 会话**不同源**；
  - 而 `signInput` 结构里**已经有 `Cookies` 字段**（`internal/qunarlist/envelope.go:52`），只是 `signRequest` 没用它；
  - 两个可选修法：
    1. **把 `signInput.Cookies` 注入浏览器 context**（`context.addCookies`）**之后再**打开列表页，让页面自带的 piccolo/shirley 与登录 cookie 同源；或
    2. 走已有的 **`ModeSidecarSearch`**（在同一个 context 内由 sidecar 自己 POST），与 Python 参考实现 `qunar_session.py` 的形态一致。
  - **未确证**：本轮**禁止 POST 价格接口**，因此「跨会话是否真的被拒」**没法实测**。按证据强弱，建议按 1 或 2 修（成本低、无副作用），而不是留着。

### 4.3 需要 PM 裁量的风险项

- **`wps` 恒为 21**：与 `navigator.webdriver=false` 不符 ⇒ yaml 的「6/12/21 取决于 webdriver」映射已过时，或 SDK 用别的特征判自动化。若上游对 `wps` 敏感，需改有头浏览器 / 更强反检测（**未实测**）。建议在下一轮真机验证时对比「有头 Chrome 采到的 `wps` 值」再定。
- **登录态才会有的 cookie**：`JSESSIONID` 未出现（未登录环境正常）。真机轮需在**已登录的 persistent context** 里复跑本方案的每一步。

---

## 5. 未确证 / 仍需 PM 裁定

| 项 | 状态 |
|---|---|
| 「跨会话采集的头 + 外部 cookie」是否被上游拒（签名 vs 会话绑定） | **未确证**（禁止 POST 价格接口，无法实测；已给证据与低成本修法） |
| `wps=21` 是否影响上游接受 | **未确证** |
| `csht` 空值头是否必须保留 | 按「与浏览器一致」推断应保留，**未确证**（服务端若要求非空值，另议） |
| 上游返回码（`code=8` 需登录 / `-1` 签名失败）在本轮 URL 修好后会变成哪个 | **未确证**（本轮未 POST）—— 属下一轮真机验证范围 |
| `pre` 与 HttpOnly cookie（`JSESSIONID`）是否绑定 | **未确证**（JS 侧看不到 HttpOnly cookie；已证 `pre` 不来自任何 JS 可见 cookie 的明文/哈希） |

---

## 6. 合规与方法声明

- **只读**：`git status --porcelain` 干净；**未改仓库任何文件、未提交**；临时脚本只写 `/tmp/qprobe/`。
- **未 POST 价格接口**：探针对 `touchInnerList` / `getAsyncPrice` / `priceCalendar` / `lowestPrice` / `getAirLine` / `getConfig` 全部 **abort**（只观察请求头，不落到上游）；**未跑** `internal/qunarlist` 适配器、未跑真实上游比价。
- **未泄露明文**：cookie / `pre` / Bella 一律只记 `sha256[:8]` 指纹与长度；cookie 只记**名字**；URL 只记**路径与参数名**；body 只记**字段名**（`from` 值是已登记的常量 `touch_index_search`）。
- **页面加载 12 次**（≤15）。**如实说明一处偏离**：派工单写「每个候选页面最多试 1 次」，但派工单同时要求回答「哪个候选能**稳定**拿到带签名头的请求」——稳定性必须靠重复加载来测，故把**胜出候选（候选 1）重复加载了 5 次**（含同 context 二次导航与 cookie 关联探针），其余 7 个候选各 1 次（合计 5 + 7 = 12 次）。
- **未撞上风控/验证码**：全程 0 次验证码/滑块；`piccolofe.qunar.com/fe/tad` 风控上报正常发出且无拦截信号。
- 探针脚本：`/tmp/qprobe/probe.js`；每次运行的原始观测 JSON：`/tmp/qprobe/*.json`（**11 份**，其中 `c10_same_ctx_twice.json` 一次运行内含两次页面加载；含全部头名/指纹/请求清单）。
- **共享工作树并发写入说明（供 PM 排歧）**：本调查期间，同一工作树里**其他 worker** 改动了 `internal/cdp/cdp.go`、`internal/cdp/cdp_test.go`、`scripts/qunar-bella-sidecar/lib/browser.js`。**这三处改动不是我做的**（我本轮只写 `/tmp/qprobe/probe.js` 与 `/tmp/item23-signature-context-probe.md`）。其中 `browser.js` 的 `await` 缺陷已被并发 worker 修掉（改成先存 `allHeaders()` 的 promise、抓头窗口结束后再 await，语义与「在回调里 await」等价）——**但只修这一处仍然采不到头**：URL 参数名（§2）与会话一致性（§4.2 B）两条不解决，捕获依旧为空。

---

## 7. 一句话给 PM

> 把 sidecar 打开的列表页 URL 从 `?dep=&arr=&date=` 改成 **`?depCity=&arrCity=&goDate=&from=touch_index_search`**（值直接用 body 里的 `depCity`/`arrCity`，城市名或三字码都行），**不要做 UI 交互**，等 **`POST /flight/api/touchInnerList`** 这一条请求并从它身上取 `pre`/`csht`/`wps`/随机名 token 头（`csht` 是空值头要保留），`allHeaders()` 必须 `await`；同时建议把凭证 cookie 注入同一个浏览器 context（或改走 `ModeSidecarSearch`），让「算签名 + 采头 + 发请求」落在同一个登录会话里 —— 这样 `qunar_list` 才有机会从 `signature_failed` 变成真正的登录态报价。
