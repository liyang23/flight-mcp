# 去哪儿登录态方案（C 路线）技术验证

验证时间：2026-12-04
验证方式：Playwright 持久化 profile + 运行时抓包 + 纯 HTTP 重放

## 核心结论

**去哪儿完整航班列表接口 `/flight/api/touchInnerList` 无法在匿名服务端环境获取。**
不是签名问题——签名已完整还原——而是**服务端在业务逻辑之前就要求有效登录会话**。

登录态的获取路径是**手机号 + 短信验证码 + 滑块验证**，其中滑块必须人工完成。

---

## 一、登录流程实测

### 入口

列表页点击「登录/注册」→ 跳转：

```
https://user.qunar.com/mobile/login.jsp?ret=<编码后的列表页 URL>
```

`ret` 参数带完整回跳地址（`depCity`/`arrCity`/`goDate`/`from`/`_firstScreen`/`_gogokid`），
登录成功后自动回到原列表页并**带上登录态重新发起列表请求**。

### 表单结构

```
<div class="codeLoginContaoner">
  <div class="title">登录/注册</div>
  <div class="desc">新用户验证成功即自动注册</div>
  <input placeholder="国家区号" value="86">          <!-- 区号 -->
  <input placeholder="请输入手机号码" id="phone">     <!-- 手机号 -->
  <div class="disabledButton">获取验证码</div>       <!-- 初始禁用 -->
  <input type="checkbox" id="checkbox">              <!-- 协议勾选 -->
</div>
```

### 按钮启用条件（实测）

| 步骤 | `.disabledButton` class |
|---|---|
| 初始 | `disabledButton`（禁用） |
| 勾选协议后 | `disabledButton`（仍禁用） |
| **填入手机号后** | **class 被移除 → 变为 `jumpButton`（可用）** |

按钮 class 在 `disabledButton` ↔ `jumpButton` 间切换，这是页面判断能否发短信的依据。

### 关键障碍：滑块验证

点击「获取验证码」后**不发任何 XHR**，直接弹出滑块弹层：

```
× | 滑动校验 | 请按住滑块, 拖到最右边
```

滑块通过后才会真正发送短信验证码请求。滑块由 `piccolofe.qunar.com` 风控提供，
**必须人工拖动**，无免滑方案。

短信验证码需真实手机号接收。

---

## 二、登录态下的接口表现

用 `chromium.launch_persistent_context`（持久化 user-data-dir）复现：

| 场景 | 结果 |
|---|---|
| 全新 profile 访问列表页 | 页面渲染「登录/注册」→ 说明匿名态被识别 |
| 复用旧 profile（JSESSIONID 已过期） | 页面渲染「没有查询到符合条件的航班」 |
| profile 内残留登录页 | 停留在登录界面，列表请求被登录流程取代 |

`JSESSIONID` 由服务端在**成功响应时下发**，是登录态的载体：

```
JSESSIONID = <REDACTED>   # 迁移自 resource-share 时脱敏；原始值只留在本地归档，不入库
```

匿名会话即使 `Bella` 签名完全正确（服务端返回 `code=8` 而非 `code=-1`，
说明签名校验已通过），依然拿不到数据。

### 服务端响应码语义（汇总）

| 码 | 含义 | 触发条件 |
|---|---|---|
| `0` | 成功 | 签名正确 **且** 登录态有效 |
| `8` | 需登录 | 签名正确，登录态缺失/失效 |
| `7` | 触发滑块 | 风控判定需要人机验证 |
| `-1` / `1999` | 「没有查询到符合条件的航班」 | **签名校验失败**（掩盖真实原因） |
| `bstatus.code=-50` | 「小骆驼累了」 | `gw.flight.qunar.com` 网关参数校验失败 |

---

## 三、其他数据源探测结果

### `gw.flight.qunar.com` 网关

| 接口 | 结果 |
|---|---|
| `/api/f/priceCalendar?depCode=PEK&arrCode=HGH&days=30&priceType=1` | ✅ `code=0`，返回 30 天日期骨架，但**价格字段全空** |
| `/api/lowestPrice?flightCodes=...` | ❌ `-50` |
| `/api/f/flightList?depCode=...` | ❌ `-50` |
| `/api/f/lowPrice?...` | ❌ `-50` |
| `/api/f/searchFlight?...` | ❌ `-50` |
| `/api/lowPriceList`、`/api/touzi/lowPrice` | ❌ `-50` |

**结论**：网关除 `priceCalendar` 外全部需要网关级签名，无法匿名调用。

⚠️ `priceCalendar` 参数必须是**机场码**，用中文城市名会因 URL 编码失败；
且无论参数如何组合，365 天内的 `price`/`directPrice` 字段**始终为空字符串**。

### 其他入口

- `flight.qunar.com/touch/api/flightlist` → SPA 兜底页
- `flight.qunar.com/site/oneway_list.htm` → PC 端页面壳（2798 字节，无数据）
- `m.qunar.com` → 主站 HTML

---

## 四、C 路线可行实现路径

由于滑块必须人工完成，唯一可行的自动化形态是**人工登录一次 + 会话持久化复用**。

### 路径 C1：Playwright 持久化 profile（推荐）

```
1. MCP 服务首次启动时拉起 headed Chrome（persistent context）
2. 用户在弹出的浏览器窗口完成：手机号 → 拖滑块 → 填短信验证码 → 登录
3. cookie 落盘到 user-data-dir，后续调用直接复用
4. 列表请求在浏览器上下文内发起（或复用 cookie 走纯 HTTP）
```

**代价**：需要人工介入一次；依赖本机 Chrome；会话过期需重新登录。

### 路径 C2：cookie 注入式纯 HTTP

若登录态 cookie 可被复用（实测 JSESSIONID 有效期约数十分钟到数小时），
则可以用标准库 + 持久化 cookie 文件实现纯 HTTP 调用：

```
POST /flight/api/touchInnerList
Cookie: JSESSIONID=...; QN1=...; ctt_june=...; cs_june=...; quinn=...
pre: <window._pt_ 前 46 字符>
Bella: <浏览器环境算出的签名>
```

**前置**：仍需先通过 C1 拿到一份有效 cookie 作为种子，并解决 `Bella` 的
`envHash` 复现（依赖 `enhanceBase` 自研加密 + 浏览器指纹）。

### 路径 C3：浏览器作为签名 oracle

不做纯 Python 复现加密，直接在 Playwright 页面上下文里调 `window.Bella(body)`
拿到签名，再用标准库发请求。**签名永不失效**，但多一次浏览器往返。

---

## 五、已知的能力边界（与 C 路线无关，恒定成立）

### 低价库覆盖范围

`getAsyncPrice` 只收录**主流机场 + 有一定客流的航线**：

| 出发 | 有价 | 无价 |
|---|---|---|
| 北京 | `PEK` | `PKX` 大兴 |
| 上海 | `SHA` | `PVG` 浦东 |
| 成都 | `CTU` | `TFU` 天府 |
| 广州→深圳 | — | 双向皆 MISS（城际短途不在低价库） |

→ **北京大兴/上海浦东/成都天府出发的真实低价，去哪儿低价接口给不出来**，
这是 C 路线也解决不了的（列表接口有数据，但那是登录态问题）。

### 城市机场枚举（可用能力）

`/touch/api/suggest?queryWord=<城市>` 通过 `type=7` 返回城市下所有机场：

| 城市 | type=1 城市码 | type=7 全部机场 |
|---|---|---|
| 北京 | `PEK` | `PEK` 首都、`PKX` 大兴 |
| 上海 | `SHA` | `PVG` 浦东、`SHA` 虹桥、`WJB` 金山水上 |
| 成都 | `CTU` | `CTU` 双流、`TFU` 天府 |
| 深圳 | `SZX` | `SZX` 宝安、`FYG` 码头、`ZYK` 蛇口邮轮 |

→ 可据此**枚举机场组合**批量查低价，把主机场码与次机场码都试一遍，
  最大化命中低价库的概率（尽管次机场通常仍 MISS）。

---

## 六、实现状态（2026-12-04 收尾）

代码位于 `reference/python/qunar_flight/qunar_session.py`，采用**浏览器作为签名 oracle**：

```
search_flights()
  ├─ _collect_headers()   导航列表页 → 抓真实请求头（pre / 随机 token 头）
  ├─ _collect_cookies()   读取持久化 profile 的 cookie（含 JSESSIONID）
  ├─ _build_body()        页面内 window.Bella(body) 计算签名
  └─ _post()              标准库发请求（签名已算好，无需复现加密）
```

### 已验证

| 环节 | 结果 |
|---|---|
| `window.Bella` 签名 oracle | ✅ 可用 |
| `pre` + 随机 token 头采集 | ✅ 可用 |
| cookie 采集 | ✅ 可用 |
| 纯 HTTP 重放 | ✅ **返回 `code=8`**（签名校验通过，缺登录态） |

`code=8` 而非 `code=-1` 是关键信号：服务端已认可签名，仅缺登录会话。

### 登录流程代码路径已验证

- `ensure_login()` 会打开列表页 → 检测 `has_valid_session()`（以服务端 `code=0` 为权威判据）
- 登录页可达，填入手机号后「获取验证码」按钮由 `disabledButton` 变为 `jumpButton`
- 滑块弹层确认存在（`滑动校验 / 请按住滑块, 拖到最右边`）
- 登录态持久化于 `~/.qunar-flight/profile`

### 仍需人工完成的一步

**真实登录尚未完成**，因此以下仍属未验证：

1. 登录成功后 `touchInnerList` 是否返回 `code=0` 与完整 `flights`（历史上有一次
   `code=0` 记录，cookie 含 `JSESSIONID`，但不可复现）
2. 登录态 cookie 的有效期与过期检测方式
3. 服务端是否有账号级 QPS 限流

第 1 项需要用户手动完成一次登录（拖滑块 + 短信验证码）才能确认。
MCP 工具 `search_flights_multi_source` 会在首次调用时自动拉起浏览器引导登录。
