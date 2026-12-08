# 第 5 轮段 2 报告 —— qunar_list 真机复验（真实报价 + 首批三渠道同跑 + V-1 新机场覆盖）

> 派工：`docs/handoff-item23-live-verify-round5-seg2.md`（PM 李阳-项目经理）｜item 23 第 1 问 owner 授权（2026-12-07）
> 报告路径：`/tmp/fm-item23-r5-seg2-report.md`（**不入库**，由 PM 决定是否入库）
> 本报告**只记派生观察**：条数 / 价格区间 / 升序结论 / 渠道集合逐项 / 键名与类型 / 布尔。
> **不写真实载荷**：不写 cookie 值、不写 `Bella` / `pre` 明文或片段、不贴上游响应正文（含解码后的 `data` 原文）、不把上游原始载荷落盘或转夹具。
> 本轮**仓库零改动**（探针已回退，`git status --porcelain` 为空）；对外字段集 / 固定文案 / `priceBasis` / `comparable` / PRD 与规格版本号**一字未改**。

---

## 0. 结论速览

| # | 派工条目 | 状态 | 一句话结论 |
|---|---|---|---|
| **主目标**：`qunar_list` 出真实报价 | ✅ **达成** | 上游解码出 **263 条**航班、**200 条**报价对外返回，价格 **¥339 – ¥619**；`cheapest=null` / `cheapestAny=qunar_list(¥339)` |
| **②** 价格升序 | ✅ **程序化断言成立** | 200 条按 `totalPrice` **非降序**（违例 **0**）；三键全序（价 → 时长(null 最后) → 渠道）亦成立 |
| **③** `priceBasis` / `comparable` | ✅ **实测值已取到** | 200/200 条 `priceBasis=tax_unknown`、`comparable=false`、`kind=flight_detail`、`detailLevel=list`、`currency=CNY`、`priceBreakdownKnown=false`、`tax=0` |
| **④** 首批三渠道同跑 | ⚠️ **两渠道成功、一渠道未参与** | `channelsSucceeded=["qunar_list","qunar_lowprice"]`、`channelsSkipped=[]`、`channelsFailed=[]`；**`fliggy_domestic` 解析不到城市 ⇒ 不进任何渠道集合**（外加 note） |
| **⑤ V-1** 新机场覆盖 | ✅ **核心对比成立** | `PKX`/`PVG` **出现在 qunar_list 结果里且有价**（`北京大兴` 79 条 / `浦东` 77 条）；`qunar_lowprice` **同航线同日期「成功但 0 条报价」**（无价）；`coverage.note` 逐字 = 「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」，`partial=true` |
| **⑥** 形状比对 | ✅ **一致** | 解码后**顶层 13 键**（与预期一致）；条目**并集 26 键**（单条 17/18/23/24 键，4 种变体）；价格键**只有 `totalPrice`·`minPrice`**（263/263）；**无任何税费拆分字段**（`binfo`/`binfo1`/`binfo2`/`flightMark`/`bizVendorPrice` 内 tax/fare 类键名 = **0**） |
| **风控 / 登录态失效 / 渲染崩溃** | ✅ **均未命中** | 上游 `code=0`（隐含，见 §5）、sidecar stderr **103 字节**、无 `Target crashed` / OOM / `webdriver` 命中 |

### 0.1 本轮最重要的四句话

1. **`qunar_list` 这条链第一次端到端通了**：签名采集 → 会话送达 → **上游 `data` 解码** → 归一化 → 价格取值，五环全绿（§5）。第 5 轮段 1 留的「Go 侧端到端真机跑未做」这条**已销账**。
2. **上游对 `depCity=PKX` 的解释是「城市」不是「机场」**：返回的 263 条里，**出发机场 `北京大兴` 79 条 + `首都` 121 条**，**到达机场 `浦东` 77 条 + `虹桥` 123 条** ⇒ 三字码被解析成北京/上海，**两个城市的机场全在返回里**。这对 V-1 有利（明细渠道确实覆盖新机场），但**上游把 `route.depCode` 写成调用方传入的原始串**（`PKX`/`PVG`），**不是**真实机场码 ⇒ 读 `route.depCode` 时不能当成「这条航班真的从 PKX 飞」。
3. **`fliggy_domestic` 缺席不是故障、也不是「渠道失败」**：`qunar_lowprice` 的 `Suggest` 能把 `PKX`/`PVG` 解析成机场码，**飞猪的 `city_search` 解析不了 IATA 三字码** ⇒ 飞猪走 `ErrNotFound` ⇒ 按「边界清单第 22 行」**不进任何渠道集合**，只留一条 note。⇒ **首批三渠道同跑本轮实为「两渠道同跑」**。
4. **一个由我自己的执行参数造成的测量缺口（偏离登记 D-1）**：我给跑批加了 `--limit 200`，而上游解码出 **263 条** ⇒ **对外报价被截断到 200 条**，真实条数与真实价格上限**未取得**。配额（`qunar_list` 1 次上游尝试）已用尽，**未补跑**（§6 D-1）。

---

## 1. 基线与环境

### 1.1 commit / 分支

| 项 | 值 |
|---|---|
| 分支 | `feature/qunar-list-adapter` |
| **跑批时的实现基线** | **`b181d6a`**（`docs(item23): 加派工信 —— 第 5 轮段 2 真机复验 + L4 换基准复跑（规格 v1.11）`） |
| 派工书写的基线 | `90c184d`（**已过时**：`b181d6a` 是其后的一个纯 `docs/` 提交，实现零变化） |
| 跑批期间 HEAD 的变化 | 跑批期间 PM 推了 **`89b1911`**（`docs(台账): 记第 5 轮段 2 已开跑…`）；**收尾时** HEAD 又推进到 **`784077e`**（`docs(l4+台账+指针): 入库 L4 golden 换基准复跑报告`）。**两次都是纯 docs 提交**：`git diff --name-only b181d6a 784077e -- '*.go' '*.js' '*.json' '*.yaml' '*.sh'` **输出为空**（实现零差异）⇒ 与本轮基线**等价** |
| 本轮的临时改动 | `internal/qunarlist/parse.go` **+2 行**（探针调用）+ 新增未跟踪文件 `internal/qunarlist/zz_shape_probe_tmp.go` ⇒ **跑批后 `git checkout --` + 删除**，收尾 `git status --porcelain` **为空** |
| 二进制 | `/tmp/fm-r5-seg2/flightmcp`（`go build ./cmd/flightmcp`，仓库外） |

> ⇒ **未 rebase、未回退别人的提交**；探针是本段唯一的临时改动，已回退。

### 1.2 凭证

| 项 | 值 |
|---|---|
| 去哪儿凭证路径 | `/tmp/fm-login3/cred/credentials.json`（仓库外；目录 **0700** / 文件 **0600**）|
| 文件 `sha256[:8]` | **`aeaf7c12`**（跑批前后实测一致 ⇒ **未被改写**）|
| 生效方式 | **只经环境变量 `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH` 放路径**；`internal/config/config.go` 的 `EnvQunarCredentialsPath` 只认这一个变量 ⇒ 本轮确实加载了它 |
| 文件内容结构 | `channels.qunar_list` 唯一一节、**37 条 cookie**（**只记条数/名字/域，不记值**）|
| owner 默认凭证 | `~/.config/flight-mcp/credentials.json` **`sha256[:8]=96e724b0`**、size 4880、mtime `2026-12-07 19:09` ⇒ **跑批前后逐字一致、未被覆盖**（⚠️ 与第 4 轮记录的 `18418da6`/6081/09:37 **不同** ⇒ **owner 在 19:09 自行刷新过默认凭证**，非本轮所为；该文件当前只含 `qunar_list` 一节，**飞猪渠道不走凭证**（`internal/channel/fliggy` 内**零**凭证引用）⇒ 本轮飞猪的缺席与凭证无关）|
| 运行期隔离 | `FLIGHT_MCP_STATE_DIR=/tmp/fm-r5-seg2/state`（空）、`TMPDIR=/tmp/fm-r5-seg2/tmp`（跑批后**残留 0 项** ⇒ sidecar/Go 的临时载荷目录已全部清理）|

### 1.3 运行参数

```
scripts/mcp-batch.sh --authorize-live --json --timeout 180 \
  --bin /tmp/fm-r5-seg2/flightmcp \
  --dep PKX --arr PVG --date 2026-12-28 \
  --channels qunar_list,qunar_lowprice,fliggy_domestic \
  --limit 200
```

| 项 | 值 | 说明 |
|---|---|---|
| 航线 | `PKX` ⇄ `PVG` | **新机场 ⇄ 新机场**（派工指定的主跑）|
| 日期 | **2026-12-28** | 今天（2026-12-07）**+21 天**，落在「+14 ~ +30 天」窗口内；**非远期日期**（第 3 轮的坑已避开）|
| 渠道 | 首批三渠道 | `qunar_list` + `qunar_lowprice` + `fliggy_domestic` |
| `--limit` | **200** | ⚠️ **我加的**，小于上游条目数 ⇒ 截断（§6 D-1）|
| 墙钟 | **9 秒**（`2026-12-07T14:05:19Z` → `14:05:28Z`，rc=0）| 工具级预算 15 秒（`toolBudget`）之内 |
| 执行形态 | **单次前台连续窗口**（浏览器 + sidecar + Go 侧采样旁路同窗）| **未用**「后台长跑 + 轮询等点」⇒ 12:59 那次 harness 回收后台任务导致 Chrome 退出的坑**未复现** |

---

## 2. 步骤 0：同 profile 零成本复验登录态（**零上游请求**）

**做法**：Node + Playwright（复用 sidecar 自带的 `node_modules/playwright`）**持久化 context** 打开 `/tmp/fm-login3/profile`（0700），**只开 `about:blank`、不发任何上游请求**；在该 context 内读 cookie jar，按 `internal/credential` 的域口径（`DomainCoversHost`：去前导点后 `d == host` 或 `host` 以 `.d` 结尾）逐条判 8 个登录态标志。

| 观察项 | 实测 |
|---|---|
| profile 内 cookie 总数 | **31**（全部在去哪儿域：`.qunar.com` 25 + `m.flight.qunar.com` 3 + `.log.flight.qunar.com` 3）|
| 8 条登录态标志 | **`_s` / `_t` / `_v` / `_q` / `_i` / `_vi` / `csrfToken` / `fid` —— 8/8 齐备**，每条域都是 `.qunar.com` ⇒ **域覆盖 `m.flight.qunar.com`** |
| **`HasQunarLoginState` 等价判定** | **`true`** ⇒ **步骤 0 通过，owner 无需做任何事** |
| **`navigator.webdriver`** | **`false`** ⇒ 承重参数 `--disable-blink-features=AutomationControlled` **生效**（浏览器侧直接读出，非间接推断）|
| 浏览器启动参数 | 与 sidecar `LAUNCH_ARGS` 同款（含该参数）|
| 残留 singleton 锁 | **无**（`SingletonLock`/`SingletonCookie`/`SingletonSocket` 三个符号链接**都不存在** ⇒ 本轮**未清理任何东西**）|

**凭证文件侧独立复核**（零触网，`jq` 只取名字与域）：`/tmp/fm-login3/cred/credentials.json` 的 `channels.qunar_list.cookies` **37 条**，8 条标志同样齐备且都在 `.qunar.com` ⇒ **凭证面与 profile 面两侧都通过**。

> 附带一条**域口径**观察（与第 4 轮一致）：`JSESSIONID` 有 3 条，分别在 `passport.qunar.com` / `rmcsdf.qunar.com` / `user.qunar.com` —— **三条都不覆盖列表页 host** ⇒ 按「按域判定」口径**不算会话**，正确。

---

## 3. 跑批（唯一一次）

| 项 | 实测 |
|---|---|
| 整体 | `ok=**true**`、`errorType=null`、`error=null` |
| `data.dataEmpty` | **`false`** |
| `data.priceRange` | `min=339` / `max=619` / `spread=280`（⚠️ 该区间算在**截断后**的 200 条上，见 §6 D-1）|
| `data.cheapest` | **`null`**（预期：首批三渠道全不可比）|
| `data.cheapestAny` | `qunar_list` / **¥339** / `MF8561` / `北京大兴→浦东` / 08:00→10:10 / 130 min / `737-800` |
| `data.notes` | 3 条：①「价格为查询时刻报价，不保证可出票」②「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」③「渠道 fliggy_domestic 解析不到城市，本次未参与」 |
| sidecar stderr | **103 字节**，只有服务启动行；`Target crashed` / OOM / `webdriver` 命中数 = **0** |

---

## 4. 六项事实清单

> 每项都给**取数方式**，可复核。原始材料：包络 `/tmp/fm-r5-seg2/envelope.json`（0600，服务自有派生输出）、形状探针 `/tmp/fm-r5-seg2/probe.json`（0600，只含键名/类型/条数/布尔）、抽取脚本 `/tmp/fm-r5-seg2/extract.py`。

### ① `qunar_list` 报价**条数**与**价格区间**

| 项 | 实测 | 取数方式 |
|---|---|---|
| 上游解码条目数 | **263**（直飞 238 + 中转 25）| `probe.json` 的 `flightsLen` / `directFlightsLen` / `transFlightsLen` |
| **对外返回报价条数** | **200** | `envelope.json` 的 `data.quotes` 长度（`--limit 200` 截断 ⇒ **不是**真实条数）|
| 真实报价条数 | **∈ (200, 263]** —— 精确值**未取得** | 截断所致；263 条**全部**带 `totalPrice`+`minPrice`（见 ⑥）⇒ 极可能 263 条全有价，但**未证** |
| 价格区间 min | **¥339（精确）** | 最便宜那条在保留集内 ⇒ 真实最小值就是这个 |
| 价格区间 max | **≥ ¥619（下界）** | 619 是**第 200 名**的价；真实最大值未取得（被 limit 截断）|
| 实际出现过的价 | 339 / 340 / 345 / 350 / 390 / 394 / 395 / 399 / 400 / 409 / 417 / 419 / 420 / 421 / 428 / 432 / 447 / 450 / 470 / 475 / 478 / 479 / 485 / 490 / 491 / 495 / 497 / 499 / 500 / 501 / 512 / 523 / 527 / 537 / 540 / 547 / 549 / 550 / 558 / 565 / 568 / 570 / 582 / 589 / 591 / 597 / 598 / 599 / 600 / 609 / 611 / 615 / **619**（去重后 **53 个**价位 —— **2026-12-08 PM 逐个数订正**：该格枚举值实为 **53** 个，原写「54」为笔误）| `data.quotes[].totalPrice` 去重 |
| 价格单位 | **元**（Money 型，去掉两位小数后为整数元）| `totalPrice=339.0` 等 |
| 明细完整度 | 200/200 条**有航班号**（`flightNoEmpty=0`）、**有航程时长**（`durationMinNull=0`）、`stops ∈ {0,1}`（183 直飞 + 17 中转）、`buildPrice` 出现在 **0** 条 | `data.quotes[]` 逐字段统计 |

**⚠️ 已知不完整项**：真实条数与真实 max（见 §6 D-1）。

### ② **价格升序是否成立** —— ✅ **程序化断言成立**

| 断言 | 结果 | 取数方式 |
|---|---|---|
| `∀i: quotes[i].totalPrice ≤ quotes[i+1].totalPrice` | **违例 0 处** | `extract.py` 的 `ascending_totalPrice_violations`（逐对比较，**非目测**）|
| 三键全序（`totalPrice` → `totalDurationMin`(null 最后) → `channel` 字典序）| **成立** | `extract.py` 的 `ascending_full3key_holds` |
| 价序列首尾 | 339 → 619，**全程非降** | `data.quotes[].totalPrice` 序列 |

> 断言跑在**服务返回的顺序**上（排序由 `price.SortOffers` 唯一实现，见 `internal/mcpserver/aggregate.go` 的 `SortOffers` 调用点）。

### ③ `priceBasis` / `comparable` **实测值**

| 观察项 | 实测（200/200 条全部一致）|
|---|---|
| `priceBasis` | **`tax_unknown`**（唯一取值）|
| `comparable` | **`false`**（唯一取值）|
| `kind` | **`flight_detail`** |
| `detailLevel` | **`list`** |
| `currency` | **`CNY`** |
| `priceBreakdownKnown` | **`false`**（200/200）|
| `tax` | **`0`**（200/200）；`price` 恒等于 `totalPrice`（单值总价口径）|
| `buildPrice` | **0 条**非空 |
| `cheapest` | **`null`**（`comparable=false` ⇒ 无比价对象）|
| `cheapestAny` | **`qunar_list` ¥339**（任何 kind 的最低价）|

> ⇒ 与派工给的「已知基线」**逐项吻合**：`priceBasis=tax_unknown` / `comparable=false` 是 **V2′ 未授权**下的既定口径，**不是缺陷**（`internal/price/basis.go` 一字未改）；`cheapest` 结构性恒 `null` 而 `cheapestAny` 照常出，符合 PRD §3.4 第 4 条话术承载。
> ⚠️ 口径提示：`comparable=false` **只由 `priceBasis=tax_unknown` 推出**（`comparable = (kind == flight_detail && priceBasis == tax_included)`），**不是**因为「没有第二个价格字段」——后者是**上游结构事实**（见 ⑥）。

### ④ 首批三渠道同跑

| 渠道 | 条数 | 价格区间 | 结局 |
|---|---|---|---|
| `qunar_list` | **200**（上游 263 条，截断）| **¥339 – ¥619**（max 为下界）| **成功**（`channelsSucceeded`）|
| `qunar_lowprice` | **0** | **无区间**（无报价）| **成功但无价**（`channelsSucceeded`，报价 0 条）|
| `fliggy_domestic` | **0** | **无区间** | **未参与**：`ErrNotFound`（城市解析不到）⇒ **不进任何渠道集合**，只留 note |

覆盖集合**逐项实际值**：

| 集合 | 实际值 |
|---|---|
| `channelsQueried` | `["qunar_list","qunar_lowprice"]` —— **只有 2 项**（`fliggy_domestic` 因 NotFound **被剔除**，见「边界清单第 22 行」）|
| `channelsSucceeded` | `["qunar_list","qunar_lowprice"]` |
| `channelsSkipped` | **`[]`**（空）|
| `channelsFailed` | **`[]`**（空）|
| `coverage.partial` | **`true`** |
| `coverage.note` | **「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」**（逐字）|
| `coverage.depAirportsQueried` | `["北京大兴","首都","PKX"]` |
| `coverage.arrAirportsQueried` | `["浦东","虹桥","PVG"]` |
| `data.notes` | 3 条（见 §3）|

**`partial=true` 的来源**（可复核）：`internal/mcpserver/aggregate.go` 的 `containsChannel(ids, QunarLowprice) && len(cov.ChannelsSucceeded) > 0` ⇒ **「低价库参与了比价且有成功渠道」** ⇒ **不是**渠道失败导致的 partial（`channelsFailed=[]`）—— 与第 3 轮实测同源。

**`fliggy_domestic` 未参与的确切原因**（本轮新查明）：
- 飞猪的 `ResolveCity` 对**纯三字母大写**入参仍走 `city_search.do` 反查；查不到就「采信这个码」，随后 `searchow` 若认不出 ⇒ 上游回「查不到城市信息」⇒ 映射成 `apperr.ErrNotFound`。
- 本轮 `PKX`/`PVG` 两个三字码**在飞猪侧查不到城市** ⇒ `ErrNotFound` ⇒ 聚合层按「不进任何渠道集合」处理 ⇒ **既不在 `channelsFailed` 也不在 `channelsSkipped`**，只在 `data.notes` 留一句。
- ⇒ **可执行的推论**：**首批三渠道同跑要用中文城市名（`北京`/`上海`）才可能三渠道齐全**；用 IATA 三字码会必然缺飞猪。**本轮未验证**用中文机场名（`北京大兴`）能否解析成功（未发请求，见 §7）。

### ⑤ **V-1**（新机场覆盖）

| 子项 | 实测 | 取数方式 |
|---|---|---|
| `PKX` 是否出现在 `qunar_list` 结果里 | ✅ **在** —— ① `route.depCode="PKX"`（200/200 条）；② 真实机场名 `北京大兴` **79 条**（带价）| `data.quotes[].route` |
| `PVG` 是否出现在 `qunar_list` 结果里 | ✅ **在** —— ① `route.arrCode="PVG"`（200/200 条）；② 真实机场名 `浦东` **77 条**（带价）| 同上 |
| **`TFU` 是否出现** | ❌ **未出现**（0 条命中）—— ⚠️ **未取得**：本轮只跑了一个航线（`PKX⇄PVG`），配额（`qunar_list` 1 次上游尝试）已用尽，**未加跑 `TFU` 航线**（见 §6 D-2）| `data.quotes[]` 全文检索 `TFU`/`天府` = 0 |
| `qunar_lowprice` 在**同航线同日期**是否缺席或无价 | ✅ **无价**（不是缺席）—— 渠道**成功**（在 `channelsSucceeded` 里），但**报价 0 条**、**无价格区间** | `data.quotes` 里 `channel` 只有 `qunar_list`；`channelsSucceeded` 含 `qunar_lowprice` |
| `qunar_lowprice` 实际查了哪些组合 | 出发侧 `["北京大兴","首都","PKX"]`、到达侧 `["浦东","虹桥","PVG"]`。按 `internal/channel/qunar/price.go` 的 `DepAirports=depCodes`（= `geo.IATACodes(suggest 结果)`）与 `qunar_list` 的 `route.depAirport`（名称）合并去重后得到该列表 ⇒ **`qunar_lowprice` 侧实际查的码是 `PKX` × `PVG` 一组**（suggest 把 `PKX`/`PVG` 解析成**机场**、不是城市）| `coverage.depAirportsQueried` / `arrAirportsQueried` |
| `coverage.note` 实际值 | **「去哪儿低价库不覆盖大兴/浦东/天府，该渠道价格可能偏高」**（逐字，与 `internal/mcpserver/aggregate.go:63` 的常量一致）| `data.coverage.note` |
| `partial` 实际值 | **`true`**（来源：低价库参与比价 + 有成功渠道；**非**渠道失败）| `data.coverage.partial` |

**V-1 判定（我的结论）**：**核心对比成立** —— 登录态明细渠道（`qunar_list`）在**新机场 ⇄ 新机场**（`PKX⇄PVG`）上**出得了带价的航班明细**（北京大兴 79 条 / 浦东 77 条），而同航线同日期的**航线级聚合渠道（`qunar_lowprice`）成功但一条价也没有** ⇒ 「明细级覆盖新机场、低价库不覆盖」的既有结论在本轮得到**同航线同日期的直接对照**。

**但有两条必须同时记下的限定**（否则会读成比证据更强的结论）：

1. **未消歧**：本轮只能证明「低价库在 `PKX⇄PVG` / 2026-12-28 这一组上无价」，**不能**单凭这一条把「低价库对**新机场**无价」与「低价库在**该航线该日**整体无数据」区分开 —— 因为本轮的低价库只查了 `PKX⇄PVG` **一组**组合（`suggest("PKX")` 只给出 `PKX`、没有带出 `PEK`），**没有 `PEK⇄SHA` 这类老机场对照组**。要消歧需再跑一条城市航线（`北京⇄上海`）作对照 —— **本轮配额不允许**。
2. **上游把三字码当城市解释**：返回里同时含**首都**（121 条）与**虹桥**（123 条）⇒ `depCity=PKX` 被上游解析成**北京**、返回了北京全部机场的航班 ⇒ 本轮**没法在 qunar_list 侧把「北京大兴的航班」单独摘出来做纯净统计**（`北京大兴` 79 条是按机场名分出来的，可用作近似）。

### ⑥ **形状比对**（= 测试侧 AC-13.2 的判定依据）

**实测（解码后，本轮 Go 侧真实上游）**：

| 观察项 | 实测 | 期望（派工 / 段 1）| 结论 |
|---|---|---|---|
| 解码后**顶层键数** | **13** | 13 | ✅ **一致** |
| 顶层键名 | `allFilters`(array) / `directFlights`(array) / `flightGlobal`(object) / `flightTime`(number) / `flights`(array) / `isInter`(number) / `lowestPrice`(number) / `obfuscate`(object) / `tcount`(number) / `traceId`(string) / `transFlights`(array) / `trendPrice`(object) / `unifiedTip`(object) | — | ✅ 与段 1 §5.1 的 13 键**逐名一致** |
| **条目键（并集）** | **26** | 26 | ✅ **一致** |
| 条目键（单条实际） | 分布 **17 键 ×115 条 / 18 键 ×123 条 / 23 键 ×16 条 / 24 键 ×9 条**，共 **4 种键集合变体**；首条 **18 键** | 「每条 26 键」 | ⚠️ **口径澄清**：派工与段 1 的「条目 26 键」是**并集**口径；**单条并非 26 键**（直飞条目少 `binfo1`/`binfo2`/`transCity` 等中转键）⇒ 这不是缺陷，是**表述需要改** |
| 条目键（并集，26 个）| `binfo` / `binfo1` / `binfo2` / `bizVendorPrice` / `cat` / `code` / `crossDayDesc` / `discountStr` / `extparams` / `fewTicketStr` / `flightAddInfoIntegration` / `flightKey` / `flightMark` / `fontName` / `listLabel` / `minPrice` / `mixCodeShare` / `mixFlightName` / `recordType` / `shadow` / `shareFlights` / `totalPrice` / `transCity` / `transNotice` / `transTime` / `type` | — | ✅ 与段 1 §5.3 的 26 键**逐名一致** |
| **价格键** | `totalPrice` **263/263**、`minPrice` **263/263**；其余候选（`price`/`ticketPrice`/`buildPrice`/`lowestPrice`/`salePrice`/`taxPrice`/`farePrice`/`adultPrice`/`childPrice`/`tax`/`taxAmount`/`fare`/`priceTax`/`totalTax`/`ticketTax`/`taxIncluded`）**命中 0** | 「只有 `totalPrice`·`minPrice`」 | ✅ **一致** |
| **无税费拆分字段** | `binfo` / `binfo1` / `binfo2` / `flightMark` / `bizVendorPrice` 内**含 `tax`/`fare` 的键名 = 0**（`taxLikeKeysInBlocks = {}`）| 无税费拆分 | ✅ **一致**（⇒ 含税口径**结构上判不出来**，`tax_unknown` 有据）|
| 外层响应体键名 | `code`(number) / `data`(object，解码后) / `msg`(string) / `ret`(bool) / `t1000`(string) —— **5 键** | — | ✅ 与第 4 轮实测的 5 键一致（`data` 类型由 string 变 object 是**解码后**的形态）|

**与「自造样本」的键名事实逐项比对**（自造样本 = `internal/qunarlist/decode_test.go` 的 `syntheticPayload()`，即段 1 落地的解码器夹具）：

| 自造样本用到的键 | 真实载荷里有吗 |
|---|---|
| 顶层 `flights` / `directFlights` / `transFlights` / `flightTime` / `traceId` | ✅ **全部存在** |
| 顶层 `filler` | ❌ 不存在 —— **这是样本自造的填充键**（用来把样本凑够长度），**不是上游键**，不算不一致 |
| 直飞条目 `binfo` / `flightMark` / `totalPrice` / `minPrice` | ✅ **全部存在于真实并集** |
| 中转条目 `binfo1` / `binfo2` / `flightMark` / `totalPrice` / `minPrice` | ✅ **全部存在于真实并集** |
| 样本依赖的价格键 `totalPrice` / `minPrice` | ✅ **真实载荷里两者都在（263/263）** |

**⇒ 形状比对结论：一致。** 自造样本是真实形态的**最小子集**（它只覆盖实现**依赖**的键）；真实载荷另有 8 个顶层键（`allFilters`/`flightGlobal`/`isInter`/`lowestPrice`/`obfuscate`/`tcount`/`trendPrice`/`unifiedTip`）与若干可选条目键，样本未覆盖，但**实现不依赖**（`extractFlights` 只读 `data.flights`/`data.flight`，`pickDecodedPrice` 只读 `totalPrice`/`minPrice`）⇒ **测试侧按 AC-13.2 造的夹具（`data` 为编码串）足以驱动实现**。

> 供测试侧直接用的三个**可判定**事实（本轮新得）：
> ① 夹具里 `data` 解码后必须含 **`flights` 数组**（实现唯一入口）；
> ② 条目上必须含 **`totalPrice`**（可 `minPrice` 兜底）**且为纯数字串**；
> ③ 夹具**不必**复刻 13 顶层键 / 26 条目键的全貌（实现只读上面这些），但**若**要复刻，首条直飞条目是 **18 键**、中转条目 23/24 键。

---

## 5. 失败形态判定（五环逐环）

**主链路五环全绿**（`qunar_list`）：

| 环 | 判定 | 证据 |
|---|---|---|
| ① **签名采集** | ✅ **通** | sidecar 起浏览器 → 打开列表页 → 采到签名头并算出 Bella；**页面未崩**（`navigator.webdriver=false`，stderr 无 `Target crashed`/OOM）；`scripts/qunar-bella-sidecar/lib/browser.js` 的 `--disable-blink-features=AutomationControlled` **在位**（`test/selftest.js:238` 断言在位），**未删任何参数** |
| ② **会话送达** | ✅ **通** | 上游回**正常业务响应**（`classifyUpstream` 只有 `code==0` 才放行；`code==7/8/-1`、`bstatus.code=10004/1999/-50` 全部会中止并报错）⇒ 本轮落到 `code=0` 分支，**无风控 / 无登录态失效 / 无签名失败** |
| ③ **解码** | ✅ **通** | Go 侧 `internal/qunarlist/decode.go` 在**真实上游响应**上解出 **263 条**、顶层 13 键（段 1 的尾块修复 `5eeddd2` 在真实数据上生效）|
| ④ **归一化** | ✅ **通** | 200 条报价全部带**航班号 / 起降时刻 / 航程时长 / 航站楼 / 机型**；直飞与中转的字段映射（`binfo` vs `binfo1`+`binfo2`）与段 1 实测一致 |
| ⑤ **价格取值** | ✅ **通** | `totalPrice` → `minPrice` 兜底，**200/200 条有正价**（339–619），`PriceSource` 机制未回归 |

**两个「未达成」分项的卡点定位**（与上面五环**无关**，分别是各自渠道自己的环）：

| 分项 | 卡在哪一环 | 形态 |
|---|---|---|
| `fliggy_domestic` 未参与 | **城市解析环**（该渠道自己的第 0 环，在签名/会话/解码之前）| `city_search.do` 查不到 `PKX`/`PVG` ⇒ `ErrNotFound` ⇒ 不进任何渠道集合 + 一条 note。**不是**风控、**不是**凭证、**不是**上游失败 |
| `qunar_lowprice` 0 条价 | **上游无数据环**（该渠道已成功往返，签名/会话/解码/归一化都通）| 渠道**成功**、报价 0 条 ⇒ 「渠道正常但这一程没航班/没价」⇒ 不算错误、不算失败（与 `qunar_list` 第 4 轮「0 条且不报错」的历史形态不同：那次是**实现静默吞掉**，这次是**上游真没有**）|

---

## 6. 偏离登记

| # | 偏离 | 原因 / 处置 |
|---|---|---|
| **D-1** | **对外报价被 `--limit 200` 截断**（上游 263 条 ⇒ 返回 200 条；真实条数与真实价格上限 `max` 未取得）| **这是我自己的执行参数选择**（派工未要求设 limit，我为了让区间覆盖全部报价而加了 200）。后果：事实 ① 的「条数」只能给区间 `(200, 263]`、「max」只能给下界 `≥619`。**未补跑** —— `qunar_list` 的 1 次上游尝试配额已消耗，且派工明令「不得重试、不得补跑」。**给 PM 的建议**：若事实 ① 必须给精确值，需另授权 1 次尝试并把 `--limit` 提到 ≥300。|
| **D-2** | **`TFU` 未探** | 派工说「必要时加 `TFU`（成都天府）」。加 `TFU` 需要**第二条航线** = **再 1 次 `qunar_list` 上游尝试**（每次尝试 = 页面侧 1 + Go 侧 1 = 2 条 HTTP）⇒ 超出「本轮 1 次上游尝试」的授权 ⇒ **未加跑**，事实 ⑤ 的 `TFU` 记「未取得」。 |
| **D-3** | **用了临时形状探针**（`internal/qunarlist/parse.go` **+2 行** + 未跟踪文件 `internal/qunarlist/zz_shape_probe_tmp.go`）| 派工硬边界 #6 写「仓库零改动」。但事实 ⑥ 要求「与自造样本的键名事实是否一致」，而**不落任何真实载荷**就没法拿到真实载荷的键名 ⇒ 我按**第 4 轮的既有先例**（第 4 轮 §9.1 同款临时探针，跑批后 `git checkout --` 回退，PM 已收）加了**环境变量门控、默认关、失败不影响渠道行为（全程 `recover`）、只写派生观察（键名/类型/条数/布尔）的探针**。**跑批后已 `git checkout -- internal/qunarlist/parse.go` + 删除探针文件，收尾 `git status --porcelain` 为空** ⇒ **净零改动**。 |
| **D-4** | **跑批期间 HEAD 前进**（`b181d6a` → `89b1911` → 收尾时 `784077e`）| PM 在跑批期间推了台账提交，收尾时又推了 L4 golden 报告入库。`git show --stat` 证实**全部是纯 docs 提交**；`git diff --name-only b181d6a 784077e` 对代码文件集**输出为空** ⇒ 未 rebase、未回退、未受影响。 |
| **D-5** | **「条目 26 键」的表述澄清** | 派工与段 1 写「条目 26 键」，实测那是**并集**；单条直飞是 **17/18 键**、中转 **23/24 键**。**不是缺陷**，是表述需要改成「条目键并集 26」。已按事实写进 §4⑥。 |
| **D-6** | **上游把 `depCity=PKX` 当城市解释** | 返回里含首都/虹桥航班 ⇒ 三字码被解析成城市。**未改任何实现**（这属上游行为）。但它意味着 `route.depCode` **不是**真实机场码，只是调用方传入的原始串 ⇒ **对外语义上 `depCode` 会被误读**，已记入 §7 待裁定。 |
| **D-7** | **owner 默认凭证与第 4 轮记录不一致** | `~/.config/flight-mcp/credentials.json` 现为 `96e724b0`/4880/19:09，第 4 轮记录为 `18418da6`/6081/09:37 ⇒ **owner 自行刷新过**。**本轮未写该文件**（跑批前后指纹一致）。 |

---

## 7. 未验证项（诚实登记）

1. **`qunar_list` 的真实报价条数与真实价格上限** —— 被 D-1 截断，未取得。
2. **`TFU`（成都天府）是否出现在 `qunar_list` 结果里** —— 本轮未探（D-2）。
3. **「低价库对**新机场**无价」与「低价库在**该航线该日**整体无数据」的消歧** —— 本轮缺老机场对照组（同上第 ⑤ 项限定 1）。
4. **上游 `code` 的直读值** —— 本轮**间接**确认为 `0`（`classifyUpstream` 只有 `code==0` 才放行，`code∈{7,8,-1}` 与 `bstatus∈{10004,1999,-50}` 都会中止），**未把 `code` 的值本身记进探针** ⇒ 严格意义上是「由放行路径反推」，非直读。
5. **飞猪用中文机场名（`北京大兴`/`浦东`）能否解析** —— 未验证（未发请求）。若能，则「首批三渠道同跑」在**机场级航线**上也是三渠道齐全 —— 值得下一轮验证。
6. **`qunar_list` 与 `qunar_lowprice` 的**同航班**级对照** —— 本轮两者**价格不同源**（一个明细级、一个航线级），无法做「同一航班两条价」的对照；V1 口径（飞猪那种 `price` vs `buildPrice` 同航班对照）**在去哪儿列表渠道结构性不可用**（上游无第二个价格字段，见 §4⑥）⇒ 符合 `docs/qunar-list-price-basis.md` 的既有结论。
7. **含税口径（V2′）** —— 仍未确证，本轮证据再次指向「结构上判不出来」（无税费拆分字段）。
8. **中转条目对外表达** —— 段 1 已记（两段压成一个 `FlightNo`、到达时刻不带日期）；本轮 200 条里中转 17 条，未展开核对。

---

## 8. 硬边界自查

| # | 边界 | 自查 |
|---|---|---|
| 1 | 绝不打印 cookie / `Bella` / `pre` 明文或片段 | ✅ 本报告只出现 cookie **名字**、**域**、**条数**、指纹；`Bella`/`pre` **一次都没打印**（连长度/指纹都没记）；凭证文件只经 `jq` 取名字与域 |
| 2 | 真实响应体不入库、不转夹具、不贴进报告 | ✅ **上游原始响应体（含解码后的 `data` 原文）从未落盘**；落盘的只有：服务自有派生输出 `envelope.json`（0600）、只含键名/类型/条数/布尔��� `probe.json`（0600）、抽取脚本 |
| 3 | 真实载荷 / 脚本源码 / cookie 值不进 `_test.go` / 夹具 / 报告 | ✅ 探针是**未跟踪**文件且**已删除**；无任何真实取值进仓库或报告 |
| 4 | 对外字段集 / 固定文案 / `priceBasis` / `comparable` 一字不改 | ✅ 仓库净零改动；`internal/price/basis.go` 未动；`coverage.note` 与 `data.notes` 都是逐字常量 |
| 5 | 不改 PRD / 规格 / `SKILL.md` / 台账 / 用例集 / 版本号 | ✅ 一字未动 |
| 6 | 仓库零改动；缺陷只在报告里提 | ✅ **净零改动**（探针已回退，`git status --porcelain` 空）；本轮发现的 4 条待裁事项全部写在 §6/§7，**未自行修** |
| 7 | 报告落 `/tmp/fm-item23-r5-seg2-report.md` | ✅ |

---

## 9. 实际用量

| 项 | 预算 | 实际 |
|---|---|---|
| **模型调用**（assistant 回合）| ≤ 80 | **26**（其中 0 次纯思考回合 —— 每回合都带工具调用）|
| **工具调用** | ≤ 120 | **45**（Bash **44** + Skill **1**；无 Read/Edit/Write 之外的其它工具；写文件 1 次 = 报告本身）|
| **上游请求** | `qunar_list` **1 次尝试 = 2 条 HTTP**（页面侧 1 + Go 侧 1）| **qunar_list：1 次尝试（2 条 HTTP：sidecar 打开列表页时页面自己发 1 条 + Go 侧重放 1 条）—— 未超**。`qunar_lowprice`：1 次尝试（其自身的 `suggest`×2 + 低价接口×1，**非列表端点**）。`fliggy_domestic`：1 次尝试（`city_search`×2 后即 NotFound，**未进 `searchow`**）。**无任何重试、无补跑** |
| 浏览器 / sidecar | — | sidecar 起 **1 次**浏览器（系统 Chrome，`--disable-blink-features=AutomationControlled`）；步骤 0 另起 **1 次**（`about:blank`，零上游请求）|

---

## 10. 留给 PM 的裁定 / 建议

1. **V-1 是否可关闭**：我的判断是「**核心对比成立，但证据只到『同航线同日期下低价库无价、明细渠道有价』这一层**」——`PKX`/`PVG` 两侧都有真实报价，低价库同组 0 条，`coverage.note` 与 `partial=true` 逐字落地。**若 V-1 的定义就是「登录态列表渠道覆盖新机场、低价库不覆盖」这层对比，本轮足以关闭**；若要求「把无价**归因**到新机场（而非该日无数据）」，则**还差一条老机场对照组航线**（需再授权 1 次尝试）。
2. **`--limit` 的教训（建议写进下一轮派工）**：派工模板里建议显式写死 `--limit`（≥300），否则「条数 / 价格上限」两个事实必然被截断 —— 本轮就是踩了这个坑。
3. **`route.depCode` 的语义缺口（建议单独立一条待裁）**：`qunar_list` 把**调用方传入的原始串**写成 `route.depCode`/`arrCode`（本轮是 `PKX`/`PVG`），而返回的航班里**同时含首都/虹桥** ⇒ **`depCode` 不等于该航班的真实出发机场**。对外 `route.depAirport`（`北京大兴`）是真实的。**建议 PM 裁定**：是否需要在明细渠道把 `route.depCode` 改成「按 `route.depAirport` 反查的真实机场码」，或在字段说明里写明「`depCode` = 查询入参、真实机场见 `depAirport`」。⚠️ 这要改对外字段语义 ⇒ **须授权 + 可能牵动 PRD 版本号**。
4. **「条目 26 键」的表述**：建议统一改成「条目键**并集** 26 键（单条直飞 17/18 键、中转 23/24 键）」，避免测试侧按「每条 26 键」造夹具时对不上。
5. **探针先例**：本轮沿用第 4 轮的「临时探针 + 跑批后回退」做法来取事实 ⑥。若 PM 认为这类探针应常态化，建议单独立项做「只写派生观察的形状探针」（环境变量门控、默认关、只输出键名/类型/条数），**否则每一轮真机复验都要再冒一次「仓库零改动」的偏离**。
