# 飞猪国际线 x5 实验归档

> 归档时间：2026-12-05
> 来源：`resource-share` 分支 `feat/qunar-flight-mcp` 的工作区实验素材（`/tmp/fzcap` 一系）
> 迁移范围：实验脚本 + 抓包证据 + 关键截图；**不含任何凭证**
> 关联：`reference/channel-facts.md`（渠道 6 `fliggy_intl_poller`）、`HANDOVER.md`

---

## 一、这条路线要解决什么

飞猪国内线（`sjipiao.fliggy.com/searchow/search.htm`）可以直接发 HTTP 请求拿到完整航班列表，
但**国际线不行**。国际线的价格与航班明细挂在另一个服务上：

- 国际线的低价日历 → `r.fliggy.com/cheapestCalendar/pc`（**这条路是通的**，见渠道 4）
- 国际线的完整航班列表 → `sijipiao.fliggy.com/ie/flight_search_result_poller.do`（**这条路被挡**）

被挡的原因是阿里 **x5 反爬风控**：请求会被重定向到
`.../_____tmd_____/punish?x5secdata=...`，浏览器被拉起**滑块人机验证**页面。

所以这条实验路线的目标就一句话：**能不能绕过 / 通过 x5，把国际线航班明细拿下来。**

结论先给：**没绕过成。** 但过程里拿到的失败结论本身是有价值的产物，
它们直接决定了 Phase 2 的架构选择（见第六节）。

---

## 二、工具链（已验证可用的组合）

| 组件 | 版本 / 配置 | 用途 |
|---|---|---|
| mitmproxy | **12.2.3** | 抓包。配合自定义 add-on（`addon.py` / `probe.py` / `probe2.py`）过滤与落盘 |
| Playwright | `^1.65.2`（见 `scripts/x5/package.json`） | 驱动浏览器 |
| 浏览器 | **系统 Chrome**（`channel: 'chrome'`，不是 bundled Chromium） | 提供真实指纹 |
| 启动方式 | `chromium.launchPersistentContext(userDataDir, {channel:'chrome', headless:false})` | 持久化 profile，复用 cookie 与 x5 会话 |
| 代理 | mitmproxy 监听 `*:8899`，浏览器指过去 | 抓浏览器发出的真实请求 |

`scripts/x5/mitm.log`（2044 行，08:30 会话）与 `scripts/x5/mitm2.log`（3817 行，22:17 会话）
是这两套工具的原始运行日志。

---

## 三、已验证可行的结论

### 3.1 「在浏览器上下文内发请求」能拿到真实 cookie 与 x5 凭据

浏览器里发出的请求天然带着：

- 完整真实 cookie（含 `x5sectag`、`_m_h5_tk_enc`、`sgcookie`、`cookie2` 等 x5 相关项）
- 服务端下发的 `x5secdata` 与 punish 链路上的全部上下文

因此「**借用浏览器的身份**发请求」在机制上成立——这也是**唯一**被观察到能拿到真实国际线数据的形态。

### 3.2 国际线与国内线是两个独立服务

- 国内线：`sjipiao.fliggy.com`（`alitrip.com` 域名做城市解析）
- 国际线：`sijipiao.fliggy.com` + `r.fliggy.com`（`sijipiao` 是国际线专用的另一个 host）

两者**不共享数据源**。用国内线接口 `searchow/search.htm` 传国际城市码，
参数校验能通过，但**一律返回「没有查询到满足您筛选条件的航班」**——
已试 10+ 种参数组合（`searchSource` / `bizType` / `isInternational` / `market`）都切不到国际数据源。
详见 `docs/fliggy-international-feasibility.md`。

### 3.3 国际低价日历可以直连（不需要 x5）

`r.fliggy.com/cheapestCalendar/pc` 不走 x5，是本仓库里**国际线唯一能纯 HTTP 直连的接口**。
代价是**服务端令牌桶强限流**：约 5 分钟才放行一次请求，紧接着的第二次立即失败。
实测运行输出见 `scripts/x5/intl_run.log`。

### 3.4 人工完成 x5 滑块后，同一浏览器上下文内可以正常取数

抓包证据（`scripts/x5/poller_resps.jsonl`，2026-12-05 08:30:43 ~ 08:36:40）：

| # | HTTP 状态 | 响应体大小 | 回调名 |
|---|---|---|---|
| 1 | 200 | 223,555 B | `jsonp742` |
| 2 | 200 | 254,915 B | `jsonp742`（分页，`count=1`） |
| 3 | 200 | 227,327 B | `jsonp742` |
| 4 | 200 | 254,963 B | `jsonp742`（分页，`count=1`） |
| 5 | 200 | 227,302 B | `jsonp756` |
| 6 | 200 | 227,327 B | `jsonp742` |

回调名 `jsonp742` / `jsonp756` / `jsonp1939` 是**页面自己的 JSONP 计数器**——
说明这些请求是页面 JS 自己发起的，不是外部构造的。

---

## 四、已验证失败的结论

### 4.1 poller 路线连首个请求都被拦（重放/合成路径）

`scripts/x5/poller.jsonl` 共 **91 条**记录，其中 **80 条**是 punish 链：

```
https://sijipiao.fliggy.com//ie/flight_search_result_poller.do/_____tmd_____/punish?x5secdata=…&x5step=1
```

只有 11 条是 `poller.do` 本体。被拦时的响应体（`scripts/x5/punish.js` 存档）：

```html
<script>
  sessionStorage.x5referer = window.location.href;
  var url = window.location.protocol + "//sijipiao.fliggy.com//ie/flight_search_result_poller.do/_____tmd_____/punish?x5secdata=…&x5step=1";
  window.location.replace(url);
  window._config_ = {"action":"captcha", "url": "…/_____tmd_____/punish?…"};
</script>
<!--rgv587_flag:sm-->
```

即：**服务端判定需要人机验证，直接把浏览器重定向到滑块页。**

### 4.2 八种绕过方式全部失败

| # | 尝试 | 脚本 | 结果 |
|---|---|---|---|
| 1 | 裸调（仅 UA + Referer） | `poller_try.py` | ❌ 风控 |
| 2 | 4 种 header 组合（无 Referer / JSONP callback / `X-Requested-With` / 完整 Referer） | `poller_try.py` | ❌ 风控 |
| 3 | 完整参数模板（从 JS 包提取，含 `tripType`/`searchMode`/`b2g`/`formNo`/`cardId`/`controller`） | `poller_try.py` | ❌ 风控 |
| 4 | 无头浏览器 | `t1.js` / `batch_intl.js` | ❌ 风控 |
| 5 | 有头浏览器 + 去除 `navigator.webdriver` 标记 | `headed_test.js` | ❌ 风控 |
| 6 | 持久化 profile（复用 cookie，含 `x5sectag`） | `persist_test.js` | ❌ 风控 |
| 7 | 页面上下文内 `fetch`（同源、完整 cookie） | `fetch_in_page.js` | ❌ 风控 |
| 8 | 页面上下文内 `XHR` | `xhr_test.js` | ❌ 风控 |

补充尝试：`batch2.js`（批量）、`ab_test.js`（A/B 参数对比）、
`intl_headers.js`（真实请求头采集）、`intl_login.js`（注入全部 cookie）、
`captcha_probe.js`（探测滑块状态）、`cal_browser.js` / `cal_browser2.js`（日历侧页面内请求）、
`nearby.js`（周边城市推荐）、`fso.js`（`flight-searchow` 前端 bundle 片段）、
`iflight.js` / `iflight_all.js` / `rc.js` / `rc2.js`（逆向出的前端 JS 资产）——
均未能让 poller 直连通过。

### 4.3 连续请求会触发 x5 风控，需要长冷却

一旦被标记为风险请求，后续请求会被持续拦在 punish 链上，
且**冷却窗口很长**（实测远超单次请求间隔的量级）。
这意味着即便某一次侥幸通过，也无法支撑「批量扫描多航线/多日期」的使用模式。

### 4.4 前端自带客户端风控逻辑，会主动跳过 poller 请求

前端 `flight-searchow` bundle 里存在**客户端侧**的判定逻辑：
命中风险条件时，前端**根本不会发起** poller 请求。
对应现象是页面停在「**航班数据读取中**」——既没有数据，也没有明显的报错。

**这个现象极具误导性**：它看起来像「接口挂了 / 参数错了」，
实际上是前端主动不发请求。排查时如果只看「没有 poller 请求」，会误判成抓包没抓到。

### 4.5 走浏览器页面上下文发请求，会撞上 x5 惩罚页

`persist_test.js` 的观测：即使复用了带 `x5sectag` 的持久化 profile，
页面依然会出现滑块验证；而在页面上下文内直接发 `XHR` 也照样被拦。
→ 说明 **x5 的凭据不只看 cookie**，还绑定交互轨迹与页面内的 JS 运行时状态。

---

## 五、结论修正（重要，2026-12-05 归档复核时发现）

早期口头结论是「poller 路线连首个请求都被拦 → 整条路线不可用」。
**这个说法过宽，需要修正。** 抓包证据给出的准确表述是：

| 路径 | 是否被拦 | 证据 |
|---|---|---|
| **重放 / 合成 poller 请求**（外部构造 URL + header + cookie） | ❌ **连首个请求都被拦** | `poller.jsonl` 91 条中 80 条走 `_____tmd_____` punish 链 |
| **让真实页面自己发起 poller 请求，再从页面侧取响应** | ✅ **曾成功** | `poller_resps.jsonl` 6 条 HTTP 200，223~255KB 真实航班数据，2026-12-05 08:30~08:36 |

所以正确的结论是：

> **「重放/合成 poller 请求」这条路走不通；
> 「驱动真实页面 + 监听页面自己发出的 XHR 响应」这条路曾成功，
> 但它本质上是浏览器自动化，不是 HTTP 客户端，且稳定性不足以支撑批量查询。**

对应的截图：

- `docs/screenshots/captcha_state.png` —— x5 滑块验证页
- `docs/screenshots/after_captcha.png` —— 人工过滑块之后
- `docs/screenshots/intl_result.png` —— 国际线结果
- `docs/screenshots/persist.png` —— 持久化 profile 复现
- `docs/screenshots/headed.png` —— 有头模式

---

## 六、对 Go MCP 服务的含义：**Go 不复刻浏览器挑战**

这条结论同样写在 `reference/channel-facts.md`（渠道 5 / 渠道 6）与 `HANDOVER.md` 里。

### 6.1 为什么不复刻

| 理由 | 说明 |
|---|---|
| x5 是**多因子耦合** | 浏览器指纹 + 交互轨迹 + 服务端会话状态 + cookie 链，缺一即被拦 |
| 失败模式不可观测 | 前端会在客户端**直接不发请求**（「航班数据读取中」），Go 侧拿到的是「无数据」而不是「被拦」，无法区分 |
| 冷却不可控 | 连续请求即触发风控，长冷却窗口无法在无状态服务里管理 |
| 收益不匹配 | 国际线真正需要的是「哪天最便宜」，低价日历已经能给出这个答案 |

### 6.2 那怎么办：sidecar

需要浏览器能力的渠道，走 **sidecar**：

```
Go MCP 服务（编排 + 聚合 + 排序）
        │ 本地 HTTP
        ▼
Node sidecar（Playwright + 系统 Chrome）
        │ 复用 scripts/x5/ 里已有的 Node 脚本
        ▼
上游渠道
```

- **Go 侧只做编排与聚合**，不碰 x5、不碰 Bella 签名、不碰滑块。
- sidecar 复用本目录已有的 Node/Playwright 脚本，外面包一层本地 HTTP。
- sidecar **不得把明文 cookie 写进仓库任何目录**；凭证只走仓库外的文件或环境变量路径。
- 凭证交付方式与错误分类见 `docs/qunar-auth-cookie-design.md`（Phase 2 输入）。

### 6.3 Phase 2 的现实取舍

| 需求 | 走哪条 |
|---|---|
| 某条航线**哪天最便宜** | `fliggy_intl_calendar`（直连，强限流但稳定） |
| 某条航线的**完整航班列表**（国内） | `fliggy_domestic`（直连） |
| 某条航线的**完整航班列表**（国际） | ⚠️ 暂不支持（`fliggy_intl_poller` 标 `unsupported` + `experimental`，**不进自动化验收**），退回低价日历 + 人工核对 |
| 去哪儿**完整列表** | `qunar_list` 走 sidecar（用户可提供 cookie，见鉴权设计稿） |

> ⚠️ **国际明细渠道的准确口径**（别简化为「已验证被拦」）：
> 被拦的是**重放 / 合成请求**；**让真实页面自己发起**曾成功（见第五节）。
> 但那只在 **sidecar 的真实浏览器上下文**里才可能出现 —— **Go 直连必被拦**，
> 只有 sidecar 才可能通，且 sidecar 形态本身稳定性不足。
> 所以该渠道在契约里标 **`experimental`、不进自动化验收**，
> 不得写进 Phase 2 的必过用例，也不得参与 cheapest 结论。

---

## 七、迁移进来的文件清单（`scripts/x5/`，共 35 个）

### 7.1 主脚本（Node / Playwright）

| 文件 | 行数 | 作用 | 迁移后状态 |
|---|---|---|---|
| `fliggy_intl_session.js` | 109 | **核心**：创建带 cookie 的浏览器会话，发国际线搜索 | 可用（路径已环境变量化） |
| `batch_intl.js` | 85 | 批量发国际线搜索 | 失败路线，存档 |
| `batch2.js` | 55 | 批量重放 v2 | 失败路线，存档 |
| `t1.js` | 21 | 无头浏览器尝试 | 失败路线，存档 |
| `t2.js` | 37 | 无头/有头对照 | 失败路线，存档 |
| `ab_test.js` | 35 | A/B 参数对比 | 失败路线，存档 |
| `punish.js` | 1 | **x5 punish 页的原始 HTML/JS 片段**（存档证据） | 原样 |
| `intl_headers.js` | 35 | 采集国际线真实请求头 | 可用（部分手段） |
| `intl_login.js` | 42 | 注入全部 cookie 后访问国际线 | 失败路线，存档 |
| `cal_browser.js` | 32 | 页面内直接请求低价日历 | 可用 |
| `cal_browser2.js` | 24 | 日历页面内请求 v2 | 可用 |
| `captcha_probe.js` | 39 | 探测滑块状态、等待人工操作 | 可用 |
| `nearby.js` | 1 | 周边城市特价推荐（前端 bundle 片段） | 存档 |
| `persist_test.js` | 46 | 持久化 profile 复现 + 检查滑块 + 直接 XHR | 失败路线，存档 |
| `xhr_test.js` | 39 | 页面上下文内用 XHR 发同源请求 | 失败路线，存档 |
| `fetch_in_page.js` | 39 | 页面上下文内用 `fetch` 复现 poller 请求 | 失败路线，存档 |
| `fso.js` | 1 | `flight-searchow` 前端 bundle 片段（Clam 生成） | 逆向资产 |
| `headed_test.js` | 36 | 有头模式 + 真实 Chrome 指纹 + 去 `webdriver` 标记 | 失败路线，存档 |
| `package.json` | 19 | 保留 `playwright` 依赖声明（`^1.65.2`） | 原样 |

### 7.2 逆向资产

| 文件 | 行数 | 说明 |
|---|---|---|
| `iflight.js` | 4 | 飞猪国际线前端 JS（含 CDN 模板占位符） |
| `iflight_all.js` | 6 | 同上，聚合版 |
| `rc.js` | 1 | 风控相关前端 JS 资产（1.8 MB，压缩过） |
| `rc2.js` | 1 | 同 `rc.js`（内容字节相同，git 内容寻址下共享同一 blob，入库无额外体积） |

### 7.3 Python 工具

| 文件 | 行数 | 说明 |
|---|---|---|
| `poller_try.py` | 92 | **纯 HTTP 重放 poller**（8 种绕过方式的主要载体） |
| `test_poller_login.py` | 82 | 带 cookie 的纯 HTTP 重放 |
| `addon.py` | 24 | mitmproxy add-on：落盘请求/响应到 jsonl |
| `probe.py` | 49 | mitmproxy add-on：请求/响应探针 |
| `probe2.py` | 16 | mitmproxy add-on：精简探针 |

### 7.4 抓包与日志（**已脱敏**）

| 文件 | 行数 | 说明 |
|---|---|---|
| `mitm.log` | 2044 | mitmproxy 原始运行日志（08:30 会话） |
| `mitm2.log` | 3817 | mitmproxy 原始运行日志（22:17 会话） |
| `poller.jsonl` | 91 条 | poller 相关请求记录（80 条 punish 链） |
| `poller_reqs.jsonl` | 10 条 | 抓包请求侧 |
| `poller_resps.jsonl` | 6 条 | 抓包响应侧（6 条 HTTP 200 真实数据） |
| `intl_run.log` | 13 | 国际低价日历真实运行输出（票面价 + 税费 + 合计） |
| `url.txt` | 1 | 一条完整 poller URL 样本 |

### 7.5 截图（`docs/screenshots/`，5 张）

`captcha_state.png`、`after_captcha.png`、`intl_result.png`、`persist.png`、`headed.png`

---

## 八、明确**不迁移**的文件及原因

| 不迁移的文件 | 原因 |
|---|---|
| `cookie.txt` | **凭证**。含真实 cookie 值。 |
| `chrome_cookies.json` | **凭证**。Playwright 导出的完整 cookie（含 x5 会话）。 |
| `ck_raw.json` | **凭证**。原始 cookie 导出。 |
| `ck.db` | **凭证**。cookie 存储数据库。 |
| `chrome_prof/` | 浏览器持久化 profile 目录，**内含 cookie / localStorage / IndexedDB 等会话凭证**，且体积大。 |
| `qn_profile*`（任意目录） | 去哪儿持久化 profile，同上，**含登录态凭证**。 |
| `node_modules/` | 依赖产物，由 `npm install` 重建，不入库。 |
| 一次性 `*.json` 中间产物 | 抓包过程中的临时落盘文件（响应体快照、单次请求 dump 等），已由 `poller_*.jsonl` 汇总替代，且部分含真实 cookie。 |
| `*.html` 页面快照 | 抓包时的页面 DOM 快照，体积大且含会话内容；关键信息已由 `punish.js`（punish 页片段）保留。 |

**替代方案**：需要凭证时用环境变量指向仓库外的本地文件：

| 环境变量 | 含义 | 默认 |
|---|---|---|
| `FZ_COOKIE_FILE` | cookie 文件路径（**必须指向仓库外**） | 空（未设置即报错退出） |
| `FZ_PROFILE_DIR` | 浏览器 profile 目录 | `$FZ_OUT_DIR/profile` |
| `FZ_OUT_DIR` | 截图 / 抓包输出目录 | `scripts/x5/out` |

仓库根 `.gitignore` 已显式排除 `cookie.txt`、`chrome_cookies.json`、`ck_raw.json`、`ck.db`、
`chrome_prof/`、`qn_profile*/`、`out/`、`profile/` 等模式。

---

## 九、迁移时对脚本做的两处改动

1. **硬编码路径环境变量化**：原脚本里写死的 `/tmp/fzcap/...` 全部改为上表的环境变量；
   `require('/tmp/fzcap/node_modules/playwright')` 改为标准 `require('playwright')`；
   跨文件引用改为同目录相对路径。**这样脚本在新仓库里可直接跑通，且结构上无法指向仓库内的凭证文件。**
2. **抓包记录脱敏**：cookie 只保留**名字**、值一律替换为 `<REDACTED>`；
   URL 查询串里的 `x5secdata` / `x5sectag` / `_m_h5_tk_enc` / `sgcookie` / `cookie2` 等
   敏感参数只保留**参数名**、值替换为 `<REDACTED>`（含嵌套在 URL 编码值里的情况）；
   x5 上报链里的**会话标识** `uuid` / `trid` / `c1` 同样只保留参数名。
   接口结构、参数名、字段名全部保留，不影响分析价值。

   > 唯一保留的长十六进制串是 `scripts/x5/rc.js` / `rc2.js` 里的
   > `dingkey=261cedbff8319065df10880d55d4fcba` —— 那是**公开前端 bundle 里的硬编码常量**
   > （不是会话凭证），属于逆向资产的一部分，故原样保留。
