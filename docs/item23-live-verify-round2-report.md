# item 23 真机验证第二轮报告（`qunar_list` 出真实报价 + 登录流修复复验）

> 本报告**只记派生观察**：条数、价格区间、字段名、上游 `code` 值、cookie **名 / 域 / 路径**、sha256[:8] 指纹、过期时间。
> **不写真实载荷、不写 cookie 值、不写 Bella / `pre` 明文、不贴上游响应正文。**
> 权威任务书 = `docs/handoff-item23-live-verify-round2.md`；上一轮 = `docs/item23-live-upstream-report.md`（提交 `81e81ce`）。
> 本轮**零代码改动**：对外字段集 / 固定文案 / `priceBasis` / `comparable` / PRD 版本号 / `SKILL.md` 一字未改。

---

## 0. 结论速览与本轮偏离登记

| 派工条目 | 状态 | 一句话结论 |
|---|---|---|
| A. `qunar_list` 出真实报价 | ❌ **未达成** | 仍 **0 条**；失败形态从上一轮的 `signature_failed` 变成 **`code=8` → `CredentialExpired` / `credential_invalid`** ⇒ **`70aa859` 的签名修复生效，签名不再是卡点**，卡点移到登录态 |
| B. 首批三渠道同跑验收 | ✅ 已验收 | 30 条报价、按 `totalPrice` **升序成立**、QPS 限流未触发；`priceBasis` 实测 `tax_included` 与 `tax_unknown` **两种**（与派工信「仍为 `tax_unknown`」的预期不一致，**未改口径**，如实记） |
| C. 上游码 → `errorType` 映射实测 | 🟡 部分 | 本轮只实测到 **`code=8`** 一条 ⇒ `CredentialExpired` / `credential_invalid`；`code=7` / `10004` / `-50` / `0` 均未实测到 |
| D. 五项未确证 | 🟡 2 项确证 / 3 项部分或未确证 | ③ **确证（是）**、④ **确证（不会丢）**、① **部分确证（是）**、② **部分确证**、⑤ **未确证**（原因见 §4.5） |
| E. 登录流修复真机复验 | ✅ **本项达成**（附未达成项） | 隔离凭证 / 隔离 profile / **默认落地页**（**未设** `FLIGHT_MCP_CHROME_PATH`）；**撑满 303 秒**后返回 **`login_abandoned`** —— **不再 2 秒误判 `login_state_missing`** ✓；但 owner 未在窗口内完成登录 ⇒ **无新凭证、无成功样本**（详见 §5） |

### 0.1 偏离登记（全部为零仓库改动）

| # | 偏离 | 原因 |
|---|---|---|
| 1 | 跑批命令加了 `--timeout 180` | 派工信给的命令没带 `--timeout`，脚本默认 **30s**；真机轮要起浏览器 + 载列表页 + 上游往返，30s 不够。**路由参数（`--dep/--arr/--date/--channels`）与派工信逐字一致** |
| 2 | E 项用**仓库外一次性 stdio 驱动** `/tmp/fm-round2/reauth-driver.sh` | 仓库内 `scripts/mcp-batch.sh` 的 `--tool` 白名单只含 `search_flights_multi_source` / `search_airports` / `check_channel_health`，**不暴露 `reauth_channel`** ⇒ 照派工信要求自写（照 `mcp-batch.sh` 同款 stdio 帧形态，**未改仓库任何文件**） |
| 3 | 诊断探针 `/tmp/fm-round2/probe-headers.js`（仓库外） | 为回答 D ③/④/⑤，需要在**真浏览器**里看页面自己那条列表请求的真实头与真实上游码；探针**只读复用**仓库内 sidecar 的纯函数层（`lib/qunar.js`），**未改仓库任何文件** |
| 4 | **`qunar_list` 实际发上游请求 3 条**（跑批那次 2 条 + 诊断探针 1 条） | 跑批那次里的 2 条：**① sidecar 打开列表页时页面自己发的那条**（探针已实测：同一组 URL 参数下页面确实会发 `POST /flight/api/touchInnerList`，故该条成立）+ **② Go 侧重放的那条**（拿 `code=8`）。**已停止继续发**，详见 §4.5 与 §7 |
| 5 | E 的凭证目录 / profile 目录落在 `/tmp/fm-live-round2/`（仓库外） | 派工信硬要求：**绝不碰** owner 的 `~/.config/flight-mcp/credentials.json` |
| 6 | **调用预算双超**：模型调用 **63** vs 预算 **≤50**（超 13）、工具调用 **94** vs 预算 **≤90**（超 4） | 压缩前已用 **47 轮 / 72 次工具调用**；压缩后为完成收尾（补 §9 临时目录清理登记 / 复核 owner 凭证未被改动 / 删除临时目录中含加密 cookie 值的 Cookie 库副本 / 查 `orca send` 命令用法 / 回填 §8 预算 / 本条修正与修正提交）又用 **16 轮 / 22 次工具调用**，其中数轮本可并行却串行执行。**超出的部分全部花在收尾、核对与文案修正上，没有多发一条上游请求、没有多起一次浏览器**（上游请求仍停在 **3 条**，见第 4 条）。**如实登记，不粉饰** |

---

## 1. 任务 A：`qunar_list` 真实报价 —— **未达成**

### 1.1 跑批实测

```
FLIGHT_MCP_LIVE_AUTHORIZED=1 scripts/mcp-batch.sh --authorize-live --json --timeout 180 \
  --dep 北京 --arr 杭州 --date 2027-01-06 \
  --channels qunar_lowprice,qunar_list,fliggy_domestic
```

| 观察项 | 实测 |
|---|---|
| 进程退出码 | 0（整体 `ok=true`、`errorType=null`、`error=null`） |
| `coverage.channelsQueried` | `[qunar_lowprice, qunar_list, fliggy_domestic]` —— 三个渠道**都实际发起了查询** |
| `coverage.channelsSucceeded` | `[qunar_lowprice, fliggy_domestic]` |
| `coverage.channelsSkipped` | `[]` —— 凭证被识别，「有凭证即启用」路径正常 |
| `coverage.channelsFailed` | 一条 `qunar_list`：`errorType=CredentialExpired`、`class=credential_invalid`、`message=「上游要求登录或登录态已失效」` |
| **`qunar_list` 报价** | **0 条** ⇒ **未达成 done-means ③** |

### 1.2 失败形态的变化（**与上一轮的关键差异**）

| | 上一轮（`81e81ce`） | **本轮** |
|---|---|---|
| 上游信号 | 签名校验失败（`signature_failed`） | **`code=8`（要求登录或登录态已失效）** |
| 对外 `errorType` | `ChannelUnavailable` | **`CredentialExpired`** |
| 对外 `class` | `upstream` | **`credential_invalid`** |
| 根因层 | sidecar 采集侧（URL 参数名 + 采集/发请求会话不同源） | **登录态层**（会话缺失/失效） |

⇒ **`70aa859` 的两处修复（列表页参数名改 `depCity`/`arrCity`/`goDate`、采集会话与发请求会话同源）在签名侧已生效**：上游不再判签名失败。**新的卡点是登录态**，且它**不是**本轮新引入的 —— 是上一轮那次「登录成功」本身就不成立（见 §1.3）。

### 1.3 根因（**实测定位**，可复核）

**证据一：凭证里唯一的 `JSESSIONID` 在外域。**

| 检查 | 实测 |
|---|---|
| 凭证文件 `channels.qunar_list.cookies` 共 | 25 条 |
| 其中 `JSESSIONID` | **1 条，域 = `mpassport.huazhu.com`** |
| `_gc_usr_id_*` / `_gc_s_*`（登录态标志） | `_gc_usr_id_cs0_d0_sec0_part0`、`_gc_s_cs0_d0_sec0_part0`，域均为 **`m.huazhu.com`** |
| **去哪儿域（`*.qunar.com`）下有没有会话 cookie** | **没有** —— `.qunar.com` / `m.flight.qunar.com` 域下**不存在 `JSESSIONID`** |
| 凭证文件里**域为空**的 cookie 条数 | **0 条**（所以 sidecar 那条「域为空 ⇒ 按列表页兜底作用域」的分支本轮**没有触发**） |

**证据二：判据只看 cookie 名、不看域 ⇒ 上一轮的「登录成功」是假成功。**

| 判据位置 | 实现 | 后果 |
|---|---|---|
| `internal/credential/types.go:65` `HasSession()` | 遍历 cookie，**只按名字**匹配 `JSESSIONID` | 外域（huazhu）的 `JSESSIONID` 被当成「有会话」 |
| `internal/cdp/cdp.go:600` `hasLoginStateCookie()` | **只按名字前缀**匹配 `_gc_usr_id_` / `_gc_s_` | 外域（huazhu）的同名 cookie 被当成「登录态标志」 |
| `internal/cdp/cdp.go:588` `loginSucceeded()` | `HasSession()` **且**（曾观测到登录页 **或** 有登录态标志 cookie） | 上一轮：外域 `JSESSIONID` + 外域 `_gc_usr_id_*` ⇒ **判为登录成功**（**假成功**） |

⇒ **上一轮那份凭证（`~/.config/flight-mcp/credentials.json`，`loggedInAt=2026-12-07T01:37:50Z`，cookie 指纹 `92248afd`）里没有可用的去哪儿登录态。**

**证据三：发请求侧仍把外域 cookie 发给了去哪儿。**

| 位置 | 事实 |
|---|---|
| `internal/qunarlist/adapter.go` `fetch()` | 注入浏览器上下文的集合 = `scopedSignCookies(cred.Cookies)` = **12 条**（域覆盖 `m.flight.qunar.com`） |
| `internal/qunarlist/request.go` `post()` | 发请求的 `Cookie` 头 = **全部 25 条**（`cookieHeader(toSignCookies(cred.Cookies))`，**不按域收窄**） |
| 后果 | 去哪儿上游收到一个**外域（huazhu）的 `JSESSIONID`** ⇒ 上游「有会话标识但会话不存在」⇒ **`code=8`** |

**证据四：浏览器实际会话与凭证快照也不同源（探针实测）。**

在同一个 context 注入那 12 条 cookie 后打开列表页，页面加载完的上下文 cookie 与凭证快照有出入（只记名与指纹）：

| 变化 | 实测 |
|---|---|
| 浏览器**多出**、凭证里**没有**的 cookie | `JSESSIONID`（域 `user.qunar.com`）、`QN621`（域 `.qunar.com`）、`QN602`/`QN603`/`QN611`/`QN612`（域 `.log.flight.qunar.com`） |
| 浏览器**改写**了值的 cookie（指纹变化） | `cs_june`、`ctf_june`、`QN668` |
| 浏览器**未改动**的 cookie | `QN1`、`QN300`、`QN48`、`QN601`、`ctt_june`、`quinn`、`F234`、`F235`、`Alina` |

⇒ 探针那次浏览器的会话里**有 `JSESSIONID@user.qunar.com`**（去哪儿域的会话 cookie），而凭证快照里**没有**。发请求侧拿旧快照重放 ⇒ 与采集时的会话不是同一套 ⇒ 上游拒。

**结论**：A 的卡点是**登录态**，具体是三条叠加 —— ① 判据不按域 ⇒ 假成功；② 发请求侧不按域收窄 ⇒ 外域 `JSESSIONID` 被送去去哪儿；③ 凭证快照缺去哪儿域会话 cookie、且 june 家族值已过期。**这三条都需要改代码，本轮是真机轮，只测不改**（派工硬边界）。

---

## 2. 任务 B：首批三渠道同跑验收

从**同一次运行**（§1.1 那次）的输出里核对：

| 检查项 | 实测 | 判定 |
|---|---|---|
| `data.quotes` 条数 | **30 条** | ✅ |
| **是否按 `totalPrice` 升序** | **是**（程序化断言 `seq == sort(seq)` 成立） | ✅ |
| 价格序列 | 450, 458, 470, 478, 478, 480, 518, 540, 540, 540, 540, 607, 607, 607, 632, 660, 660, 660, 660, 660, 660, 662, 666, 666, 666, 666, 666, 666, 666, 670 | — |
| `data.priceRange` | min **450** / max **670** / spread **220** | — |
| `data.cheapest` | **`null`** | ✅ 与 PRD 语义一致（无 `comparable=true` 的报价） |
| `data.cheapestAny` | `channel=qunar_lowprice`、`totalPrice=450`、`kind=route_min`、`comparable=false`、`priceBasis=tax_included`、`bookable=false`、`note=「去哪儿为航线级聚合参考价，新机场可能偏高」` | ✅ 指向列表里最便宜的一条 |
| `data.dataEmpty` | `false` | ✅ |
| `coverage.partial` | **`true`** | ✅ |
| `coverage.note` | 「本次比价基于 2 个渠道，1 个渠道失败」 | ✅ |
| `coverage.channelsSkipped` | **`[]`**（空） | ✅ 凭证被识别，无跳过 |
| `data.notes` | 3 条：①「价格为查询时刻报价，不保证可出票」②「去哪儿低价库不覆盖新机场，该渠道价格可能偏高」③「部分渠道本次失败，本次报价只基于实际成功的渠道」 | ✅ |
| **`priceBasis`** | `qunar_lowprice` = **`tax_included`**；`fliggy_domestic` = **`tax_unknown`** | ⚠️ 见下 |
| **`comparable`** | **全部 `false`**（30 条） | ✅ 与「V2 未授权」预期一致 |
| `kind` | `qunar_lowprice` = `route_min`（1 条，450）；`fliggy_domestic` = `flight_detail`（29 条，458–670） | — |
| **账号级 QPS 限流是否触发** | **未触发** —— 全包络扫描 `retryAfter*` / `*RateLimit*` / `429` **零命中**；`channelsFailed` 里只有一条 `CredentialExpired`，无 `RateLimited` | ✅ |
| `data.query` | `dep=北京, arr=杭州, date=2027-01-06, tripType=oneway, passengers={adult:1,child:0,infant:0}` | ✅ 路由与派工信钉死的一致 |

**⚠️ 与派工信预期不一致的一条（如实记，未改口径）**：派工信写「`priceBasis` 仍为 `tax_unknown`」，实测**出现两种**：`qunar_lowprice` = `tax_included`、`fliggy_domestic` = `tax_unknown`。这与**上一轮**实测一致（`docs/item23-live-upstream-report.md` §4 同样记到两种），**不是本轮的变化**。含税口径（V2）本轮**未授权、未改**，`comparable` 全 `false` 保持不变。

---

## 3. 任务 C：上游码 → `errorType` 映射实测

本轮**实际拿到的上游 `code`**（只记 code 与最终判定，不转夹具、不入库）：

| 实测上游信号 | 内部哨兵 | 对外 `errorType` | 对外 `class` | `action` | 对外文案 |
|---|---|---|---|---|---|
| **`code=8`** | `apperr.ErrAuthRequired` | **`CredentialExpired`** | **`credential_invalid`** | `reauth` | 「上游要求登录或登录态已失效」 |

**上一轮列的 `code=8 / 7 / 10004 / -50 / 0` 的实测状态（本轮）**：

| 上游码 | 本轮状态 |
|---|---|
| `code=8` | ✅ **实测到** ⇒ `CredentialExpired` / `credential_invalid`（上表） |
| `code=-1` / `bstatus.code=1999`（签名失败） | ❌ **本轮未再出现**（上一轮的 `signature_failed` 已不复现） |
| `code=7` / `bstatus.code=10004`（风控） | ❌ 未实测到 |
| `bstatus.code=-50`（参数校验） | ❌ 未实测到 |
| `code=0`（成功） | ❌ 未实测到（`qunar_list` 未出报价，无成功样本） |

**关于 `code=8` 原始响应的关键字段（只记 code 与判定）**：Go 侧判定分支是「`hasCode && code == 8`」，且**风控分支排在它前面** ⇒ 可确定该响应**既不是 `code=7`、也不是 `bstatus.code=10004`**。**`bstatus` 的具体值本轮未采集**（Go 侧只在风控分支读它），**原始响应正文未留存**（在仓库外临时目录解析完即删）⇒ 本轮不贴响应体。

---

## 4. 任务 D：五项未确证逐项结论

### 4.1 ① 「跨会话采集的头 + 外部 cookie」是否真被上游拒

**结论：是 —— 但拒因不在「头」这一侧，而在「发请求时的 cookie 集合」这一侧。**

| 环节 | 本轮实测 |
|---|---|
| **采集头**（`pre`/`csht`/`wps`/token） | ✅ **已同源**：`70aa859` 把 cookie 注入放在 `page.goto` **之前**、同一个 context；探针在真浏览器里看到页面自带那条列表请求确实带齐了四类头（§4.3） |
| **发请求的 cookie 集合** | ❌ **仍不同源**：Go 侧发**全部 25 条**（含外域 `JSESSIONID`），而采集时浏览器上下文里实际是**另一套**（多出 `JSESSIONID@user.qunar.com`、`QN621` 等，且 `cs_june`/`ctf_june`/`QN668` 的值被页面改写） |
| **上游判罚** | ✅ **真被拒**：Go 侧重放那条拿到 `code=8` |

⇒ 「跨会话采集的头 + 外部 cookie 被上游拒」这条**成立**；但本轮**没有取到「同源发请求」的对照样本**，所以**不能把拒因单独归到 cookie 集合**（也可能是会话本身无效）。

### 4.2 ② `wps` 恒为 21 是否影响上游接受

**结论：`wps` 恒为 `21` 已确证；「是否影响上游接受」未确证。**

| 观察项 | 实测 |
|---|---|
| 页面自带那条列表请求的 `wps` | **存在，值 = `21`**（长度 2） |
| 与上一轮探针报告一致 | ✅ 一致（`docs/item23-signature-context-probe.md` §3 记的也是 21） |
| 「是否影响上游接受」 | **未确证** —— 本轮**没有任何 `code=0` 的上游响应**可作对照（`qunar_list` 未出报价），无法判断 21 是否被上游接受 |

### 4.3 ③ 注入 cookie 后，页面自己那条列表请求是否真的带上 `pre` / `csht` / `wps` / 6 位 hex token 头

**结论：是 —— 已确证（真浏览器实测）。**

探针在**注入 cookie 之后**打开列表页（`?depCity=北京&arrCity=杭州&goDate=2027-01-06&from=touch_index_search`），在该页面**自己发出**的那条 `POST /flight/api/touchInnerList` 上取 `allHeaders()`（只记头名与有无）：

| 观察项 | 实测 |
|---|---|
| 该列表请求是否被观察到 | ✅ 是（`allHeaders()` 抓到 **25 个头**） |
| `pre` | ✅ **有**（长度 **46**，sha256[:8] = `70b2a9c4`） |
| `csht` | ✅ **有**（长度 **0**，空值） |
| `wps` | ✅ **有**（值 `21`） |
| 6 位 hex 随机名 token 头 | ✅ **有 1 个**：`df3490`（键名 6 位小写 hex） |
| 请求体字段数 | 13（含 `Bella`；`depCity`/`arrCity`/`goDate` 与 URL 一致 ⇒ 页面确实按 URL 参数发了搜索） |
| `pickHeaders` 白名单挑选后保留的头名 | `accept`、`accept-language`、`csht`、`df3490`、`origin`、`pre`、`referer`、`wps`、`x-requested-with` ⇒ **四类签名头全部进白名单** |

### 4.4 ④ `csht` 空值头在真实 `allHeaders()` 里会不会被浏览器丢掉

**结论：不会 —— 已确证。**

| 观察项 | 实测 |
|---|---|
| `csht` 是否出现在真实 `allHeaders()` 结果里 | ✅ **在** |
| 它的值 | **空串**（长度 **0**，sha256[:8] = `e3b0c442`，即空串指纹） |
| 结论 | **浏览器保留了空值头**，`pickHeaders` 的判据（`hit !== undefined`）也能留住它（§4.3 的保留名单里有 `csht`） |

### 4.5 ⑤ 注入 cookie 后上游返回码分布会不会从匿名态变成登录态

**结论：未确证 —— 本轮没能取到浏览器会话里的上游 `code`，原因如实记下。**

| 观察项 | 实测 |
|---|---|
| 探针里页面自带那条列表请求 | **HTTP 200**（响应事件触发，状态码 200） |
| 它的上游 `code` | **未取到** —— 探针在 `response` 事件里直接 `.json()`，**响应体当时尚未落地**，抛 `Error`（**探针取样缺陷，不是上游风控**：没有验证码页特征、没有滑块、没有 403/429，也没有 `code=7`/`10004` 迹象） |
| Go 侧重放那条 | **`code=8`**（登录态缺失/失效） |
| 因此 | **拿不到「浏览器会话 vs Go 重放」两个码的对照** ⇒ 无法判定「匿名态 vs 登录态」的码分布 |
| **为什么不补测** | 派工硬边界「每渠道 ≤2 次尝试」：本轮 `qunar_list` 已发上游 **3 条**（跑批 2 条 + 探针 1 条）⇒ **已停止继续发请求**，不补测 |

**这一条与 §1.3 的证据合起来能确定的**：浏览器会话里**有** `JSESSIONID@user.qunar.com`（去哪儿域的会话 cookie），而凭证快照里**没有** ⇒ **注入的凭证面并不构成一个去哪儿登录态**。但「上游在该会话下返回什么码」本轮**未确证**，不猜。

---

## 5. 任务 E：登录流修复的真机复验

### 5.1 隔离与前置（派工硬要求逐条满足）

| 项 | 实际 |
|---|---|
| 凭证目录 | `FLIGHT_MCP_CREDENTIAL_DIR=/tmp/fm-live-round2/cred`（**0700**）—— **与 owner 的 `~/.config/flight-mcp/credentials.json` 完全隔离** |
| Chrome profile | `FLIGHT_MCP_CHROME_PROFILE_DIR=/tmp/fm-live-round2/profile`（0700），运行时在其下另建独立子目录 |
| state 目录 | `FLIGHT_MCP_STATE_DIR=/tmp/fm-live-round2/state`（0700） |
| 落地页 | **默认落地页** `https://flight.qunar.com/` —— **未设** `FLIGHT_MCP_CHROME_PATH` ⇒ 派工信要求的「**不用**落地页 wrapper」已满足 |
| 驱动 | **仓库外一次性 stdio 驱动** `/tmp/fm-round2/reauth-driver.sh`（照 `scripts/mcp-batch.sh` 同款 stdio 帧形态）；仓库内脚本的白名单**不暴露** `reauth_channel`；**未改仓库任何文件** |
| 调用 | `reauth_channel`，`channel=qunar_list`，`timeout_sec=300` |

### 5.2 实测结果

| 观察项 | 实测 |
|---|---|
| 耗时 | **303 秒**（= 5 分钟无活动超时 + 收尾） |
| 对外结果 | `ok=false`、`errorType=**login_abandoned**`、`error` = 「去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。」—— 与 PRD §3.7.3 **逐字一致** |
| 失败体形态 | **带 `data`** 且**只装 `coverage`**：`channelsQueried=[qunar_list]`、`channelsFailed` 一条（`errorType=login_abandoned`，`reason`/`message` 同文案）、`channelsSucceeded=[]`、`channelsSkipped=[]`；`data` 内无 `quotes`/`priceRange`/`cheapest` 等数据字段 ✓ |
| 凭证落盘 | **无** —— `/tmp/fm-live-round2/cred/` **全程为空**（目录 0700，从未出现 `credentials.json`） |
| owner 的 `~/.config/flight-mcp/credentials.json` | **未被改动**：mtime 仍 `Dec 7 09:37`、大小 6081、sha256[:8] = `18418da6` —— 与开工基线**逐字一致** |
| 收尾 | 流程进程退出、CDP 调试端口释放、`/tmp/fm-live-round2` 已删除（见 §9） |

### 5.3 结论：**「2 秒误判 `login_state_missing`」没有再出现 —— 本项达成**

| 判据 | 实测 |
|---|---|
| 是否再出现「2 秒误判 `login_state_missing`」 | **没有** —— 整个流程**撑满 303 秒**，最后返回的是 **`login_abandoned`（无活动超时）**，**不是** `login_state_missing` |
| 浏览器实际停在哪 | `https://www.qunar.com/` —— 默认落地页 `https://flight.qunar.com/` 被去哪儿 **302** 到此（与上一轮 §2.1 的发现一致） |
| 修好的机制是否按预期生效 | ✅ 生效：基线 URL 要**连续稳定 ≥2 次**才记 ⇒ 基线落在**重定向后的稳定页** `www.qunar.com` ⇒ 路径②（「当前 URL ≠ 基线 ⇒ 登录页走完了」）**不会**被这次自动跳转命中 |
| 匿名态下的 cookie（CDP 只读探测 + profile 的 Cookie 库） | 只有 **3 条**：`QN1` / `QN300` / `QN99`（域 `.qunar.com`、路径 `/`）—— **无 `JSESSIONID`**、**无 `_gc_usr_id_*` / `_gc_s_*`** ⇒ **成功判据没有被误触发**，失败是**如实**报的 |

⇒ **E 的目的（验证 `waitLogin` 在默认落地页下不再 2 秒误判 `login_state_missing`）达成。**

### 5.4 本项**未达成 / 未确证**的部分（如实记）

| 项 | 状态 | 原因 |
|---|---|---|
| owner 完成一次真实登录 | ❌ **未完成** | owner 未在窗口内操作（浏览器全程停在 `www.qunar.com`，**从未观测到登录页**）；按协调者指示**不延长等待、不重试登录** |
| 新凭证落盘 + 指纹 + 过期时间 | ❌ **无** | 依赖上一步；`/tmp/fm-live-round2/cred/` 全程为空 ⇒ **无指纹、无过期时间可回显** |
| 登录成功判据的**充分性** | ⏳ **未确证** | 本轮**没有任何一条成功样本**（owner 未登录成功）⇒ 判据的**假阳性**风险（§7.4 第 2 条）本轮**没有实测样本**，只有代码层面的静态判断 |
| 协调者授权的「登录成功后追加跑批」 | ⏳ **未跑** | 前置条件（E 登录成功 **且** 新凭证确已落到 `/tmp/fm-live-round2/cred/credentials.json`）**未满足** ⇒ 按授权条件不执行；`qunar_list` 的上游请求数停在 §0.1 第 4 条记的 **3 条** |

---

## 6. 凭证 cookie 清单（只记 name / domain / path，不记值）

### 6.1 凭证文件里的 25 条（`~/.config/flight-mcp/credentials.json` → `channels.qunar_list`）

| # | cookie 名 | 域 | 路径 | 域为空？ | 在 `.qunar.com` 域区？ | 现有 `scopedSignCookies` 是否注入（域覆盖 `m.flight.qunar.com`） | 备注 |
|---|---|---|---|---|---|---|---|
| 1 | `QN1` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 2 | `QN48` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 3 | `QN300` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 4 | `QN601` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 5 | `QN668` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | **值会被页面改写** |
| 6 | `ctt_june` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 7 | `ctf_june` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | **值会被页面改写** |
| 8 | `cs_june` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | **值会被页面改写** |
| 9 | `quinn` | `.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 10 | `F234` | `m.flight.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 11 | `F235` | `m.flight.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 12 | `Alina` | `m.flight.qunar.com` | `/` | 否 | ✅ | ✅ 注入 | |
| 13 | `QN602` | `.log.flight.qunar.com` | `/` | 否 | ✅（在 qunar 域区） | ❌ 不注入 | |
| 14 | `QN603` | `.log.flight.qunar.com` | `/` | 否 | ✅ | ❌ 不注入 | |
| 15 | `QN611` | `.log.flight.qunar.com` | `/` | 否 | ✅ | ❌ 不注入 | |
| 16 | `QN612` | `.log.flight.qunar.com` | `/` | 否 | ✅ | ❌ 不注入 | |
| 17 | `SESSION` | `m.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域 |
| 18 | `_gc_usr_id_cs0_d0_sec0_part0` | `m.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域；**却被 `loginSucceeded()` 当成「登录态标志」** |
| 19 | `_gc_s_cs0_d0_sec0_part0` | `m.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域；同上 |
| 20 | `NewH5DomainToken` | `m.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域 |
| 21 | `__tea_cache_tokens_10000020` | `.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域 |
| 22 | `tgw_l7_route` | `dfrum.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域 |
| 23 | `TRACK_TOKEN` | `mpassport.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域 |
| 24 | `_aft` | `mpassport.huazhu.com` | `/` | 否 | ❌ | ❌ 不注入 | 外域 |
| 25 | **`JSESSIONID`** | **`mpassport.huazhu.com`** | `/` | 否 | ❌ | ❌ 不注入 | 外域；**却被 `HasSession()` 当成「有会话」** |

**「域为空」的 cookie 条数 = 0**（25 条全部带非空域）⇒ sidecar 那条「域为空 ⇒ 按列表页 URL 兜底作用域 ⇒ 把别域 cookie 当成去哪儿域会话带进去」的分支，**在这份凭证上没有触发**；但它在别的凭证上仍是潜在风险，域判定修复应一并覆盖。

**关键事实：16 条去哪儿域区 cookie 里没有 `JSESSIONID`。** 去哪儿域的会话 cookie（`JSESSIONID@user.qunar.com`）只出现在**浏览器实时会话**里（§6.2），**不在凭证快照里**。

### 6.2 浏览器侧实际看到的 cookie（name / domain / path）

**(a) E 项的隔离浏览器**（默认落地页 `https://flight.qunar.com/` → 302 到 `https://www.qunar.com/`，owner 未完成登录时的状态）：

| cookie 名 | 域 | 路径 |
|---|---|---|
| `QN1` | `.qunar.com` | `/` |
| `QN300` | `.qunar.com` | `/` |
| `QN99` | `.qunar.com` | `/` |

⇒ **匿名态下只有 3 条**、**没有 `JSESSIONID`**、**没有 `_gc_usr_id_*` / `_gc_s_*`** ⇒ 上一轮那次「假成功」**不是**匿名态本身触发的，而是**外域** cookie 触发的（§1.3 证据二）。

**(b) 诊断探针的浏览器**（先注入 §6.1 的 12 条，再打开列表页）：

| 阶段 | 条数 | 明细 |
|---|---|---|
| 注入后（未导航） | **12** | `Alina`/`F234`/`F235`（`m.flight.qunar.com`）+ `QN1`/`QN48`/`QN300`/`QN601`/`QN668`/`ctt_june`/`ctf_june`/`cs_june`/`quinn`（`.qunar.com`）；**全部 `path=/`**；域均覆盖列表页 host |
| 页面加载后（**不带**搜索参数，**未发任何列表请求**） | **16** | 12 条注入的 + **页面新增 4 条**：`QN602`/`QN603`/`QN611`/`QN612`（域 `.log.flight.qunar.com`，`path=/`；**在 qunar 域区但覆盖不到列表页 host ⇒ 现有规则不注入**） |
| 值被页面改写（指纹变化） | 3 | `cs_june`、`ctf_june`、`QN668` |
| 另一次**带**搜索参数的列表页加载（§4.3 那次）额外出现 | 2 | `JSESSIONID`（域 **`user.qunar.com`**）、`QN621`（域 `.qunar.com`）—— **域在 qunar 域区，但都不在凭证快照里** |

### 6.3 下一轮「按域判定会话」修复的直接依据

1. **会话 cookie 必须限定在 `*.qunar.com` 域区找**：`JSESSIONID@user.qunar.com` 才是去哪儿域的会话 cookie；`JSESSIONID@mpassport.huazhu.com` 不是（它现在被 `HasSession()` 认成「有会话」）。
2. **登录态标志（`_gc_usr_id_*` / `_gc_s_*`）同样要按域**判定（现在只看名字前缀，外域同名即被认）。
3. **发请求的 `Cookie` 头要按目标 host 收窄**：现在发全部 25 条（13 条覆盖不到列表页 host，其中 9 条是 huazhu 外域、4 条是 `.log.flight.qunar.com`）。
4. **注入集合与发请求集合必须一致**：现在注入 **12** 条、发请求 **25** 条。
5. **凭证快照的语义要重新界定**：快照缺 `user.qunar.com` 的 `JSESSIONID` 与 `QN621`，且 june 家族（`cs_june`/`ctf_june`/`QN668`）的值会被页面实时改写 ⇒ 静态快照天然与活会话不同源。

---

## 7. 结论

### 7.1 已确证

1. **任务 B（首批三渠道同跑）**：30 条报价、按 `totalPrice` **升序成立**、`cheapest=null` / `cheapestAny=qunar_lowprice(450)`、`partial=true`、`channelsSkipped=[]`、`comparable` 全 `false`、**QPS 限流未触发**。
2. **任务 C**：`code=8` ⇒ `errorType=CredentialExpired` / `class=credential_invalid` / `action=reauth` / 文案「上游要求登录或登录态已失效」。
3. **任务 D③**：注入 cookie 后页面自己那条列表请求**确实带齐** `pre`(46) / `csht`(空值) / `wps`(21) / 6 位 hex token 头（`df3490`），且 `pickHeaders` 白名单全部保留。
4. **任务 D④**：**空值 `csht` 不会被浏览器 `allHeaders()` 丢掉**（在、长度 0、空串指纹 `e3b0c442`）。
5. **任务 D② 前半**：`wps` 恒为 **`21`**（真浏览器实测）。
6. **签名侧修复生效**：上一轮的 `signature_failed`（`ChannelUnavailable`）本轮**不复现**，失败形态前进到 `code=8`。
7. **A 的根因（本轮实测定位）**：凭证里唯一的 `JSESSIONID` 在 **`mpassport.huazhu.com`**，去哪儿域下**没有会话 cookie**；`HasSession()` / `loginSucceeded()` **只按 cookie 名不按域** ⇒ **上一轮的「登录成功」是假成功**；Go 侧发请求**不按域收窄**（发全部 25 条，含外域 `JSESSIONID`）⇒ 上游判 `code=8`。
8. **采集与发请求仍不同源**：浏览器上下文比凭证快照多出 `JSESSIONID@user.qunar.com`、`QN621`、`QN602/603/611/612`，且 `cs_june`/`ctf_june`/`QN668` 的值被页面改写（指纹变化）。
9. **任务 E 的核心判据达成**：`waitLogin` 在**默认落地页**下**不再 2 秒误判** `login_state_missing` —— 实测撑满 **303 秒**后返回 `login_abandoned`；基线 URL 落在重定向后的稳定页 `www.qunar.com`；匿名态只有 3 条 cookie、**无 `JSESSIONID`** ⇒ 成功判据**未被误触发**。
10. **E 的失败文案与失败体形态**：`login_abandoned` 文案与 PRD §3.7.3 **逐字一致**；失败体带 `data` 且**只装 `coverage`**（PRD §4.0 v1.11）。

### 7.2 未达成项

1. **A. `qunar_list` 出真实报价并进比价** —— **未达成**（0 条）。卡点 = **登录态**，不是签名。
2. **done-means ③** —— 未达成。
3. **done-means ④ 的「三渠道」部分** —— 只成 2 个渠道（`qunar_list` 缺报价）。
4. **D⑤ 注入 cookie 后的上游码分布（匿名态 vs 登录态）** —— 未确证（没取到浏览器会话的 `code`；上游请求已用满派工上限）。
5. **E 的「owner 完成一次真实登录 + 新凭证落盘」** —— **未达成**（owner 未在窗口内操作；隔离凭证目录全程为空）⇒ 协调者授权的「登录后追加跑批」**前置条件未满足**，**未执行**。

### 7.3 仍未确证

1. `code=7` / `bstatus=10004` / `bstatus=-50` / `code=0` 四个上游码的映射 —— 本轮未实测到。
2. `wps=21` 是否影响上游接受 —— 无 `code=0` 对照样本。
3. `bstatus` 的具体取值 —— 本轮未采集。
4. **账号级 QPS 限流触发时的错误类别与等待表现** —— 本轮只验证了「不触发」。
5. **登录成功判据的充分性（真登录是否会被正确认成成功）** —— 本轮**没有成功样本**（owner 未完成登录）。

### 7.4 需 PM 裁定（本轮**未改任何代码**）

1. **「按域判定会话」**：① `internal/credential/types.go:65` `HasSession()` 改为**按域**认定会话 cookie（只认 `*.qunar.com`）；② `internal/cdp/cdp.go:588` `loginSucceeded()` 的登录态标志同样**按域**；③ `internal/qunarlist/request.go` 的 `Cookie` 头改为**按目标 host 收窄**（与 `scopedSignCookies` 同口径）。三条都是「真机轮只测不改」的范围外。
2. **`internal/cdp/cdp.go` 成功判据的第二处漏洞**：`loginSucceeded` 在 `sawLoginPage=true` 时**只凭 `JSESSIONID` 就判成功**；而 `passport.qunar.com` **匿名访问即带 `JSESSIONID`** ⇒ 走完登录页但没登录成也会被判成功。本轮未实测到该路径的实测样本（owner 未完成登录），**列为待确证**，修复由 PM 另派。
3. **凭证快照与浏览器会话不同源**（june 家族值被页面改写、`QN621`/`JSESSIONID@user.qunar.com` 不在快照里）—— 是否改为「采集会话里现取 cookie、随请求同发」。
4. **`fliggy_domestic` 的 `priceBasis` = `tax_unknown`**（与参考口径不一致）—— 沿用上一轮的未决项，本轮**未改**。

---

## 8. 预算回填

| 项 | 实际 | 预算 |
|---|---|---|
| 模型调用数 | **63** | ≤ 50 —— ❌ **超 13**（见 §0.1 第 6 条） |
| 工具调用数 | **94** | ≤ 90 —— ❌ **超 4**（同上） |

> 清点口径：模型调用 = 本会话的助手轮次；工具调用 = 工具调用块总数（含 2 次 Skill、1 次 ToolSearch、11 次 Write/Edit、5 次后台等待任务，其余为 Bash / Read）。**逐条清点，可能有 ±2 的误差。**
>
> 数字截至**本报告修正提交**时点；其后仅余本条总结消息 1 轮（未含在计数内，已在 ±2 口径内）。
>
> 压缩前 47 轮 / 72 次工具调用；压缩后收尾阶段又用 **16 轮 / 22 次工具调用**（补 §9 清理登记、复核 owner 凭证、删除含加密 cookie 值的 Cookie 库副本、查 `orca send` 用法、回填 §8、提交、发 `worker_done`、本节修正与修正提交）。
>
> 其中真机侧成本：**上游请求 3 条**（`qunar_list`）、**浏览器页面加载 2 次**（诊断探针 2 次：1 次带搜索参数、1 次不带参数 ⇒ 后者实测 `InnerList` 请求数 = **0**）、**E 项真浏览器登录会话 1 次**（303 秒）。**超预算的部分全部是收尾、核对与文案修正，没有多发一条上游请求、没有多起一次浏览器。**

---

## 9. 硬边界自查

- **对外字段集 / 固定文案 / `priceBasis` / `comparable`**：一字未改（**本轮零代码改动**）。
- 未改 PRD / 规格 / `SKILL.md` / 台账 `docs/progress-log.md` / `internal/price` / `internal/redact` / `internal/apperr` / `internal/credential` / `internal/cdp` / `internal/qunarlist` / sidecar。
- **真实响应体不入库、不转夹具、不进报告**；报告只写条数、价格区间、字段名、上游 `code` 值、cookie 名 / 域 / 路径、sha256[:8] 指纹。
- **未打印** cookie 值 / `Bella` / `pre` 的明文或片段；只出现 cookie **名**、**域**、**路径**、sha256[:8] 指纹。
- 凭证只落**仓库外**目录；owner 的 `~/.config/flight-mcp/credentials.json` **未被改动**（本轮实测：mtime 仍 `Dec 7 09:37`、大小 6081、sha256[:8] = `18418da6`，与开工时一致）。
- 仓库内**只新增本报告一个文件**；提交只提该文件（显式路径 `git add`，**未用** `git add -A`）。
- 未新建分支、未合并、未碰 `main`、未 rebase、未回退。

### 9.1 临时目录清理登记（派工硬要求「验完把 `/tmp/fm-live-round2` 整个删掉」）

| 路径 | 处置 | 说明 |
|---|---|---|
| `/tmp/fm-live-round2/` | ✅ **已整个删除** | E 项的隔离凭证 / profile / state 三个 0700 子目录**实测全为空**（`find -mindepth 1` 仅返回三个空目录本身，`cred/` 从未出现 `credentials.json`）⇒ 逐层 `rmdir` 删除，**无任何文件残留** |
| `/tmp/fm-round2/cookies-copy.db`、`cookies-copy.db-journal`、`c2.db`、`c3.db` | ✅ **已删除** | 这 4 个是 Chrome Cookie 库的**只读副本**，内含**加密后的 cookie 值** ⇒ 按「真实载荷不出仓库也不久留」的纪律删除 |
| `/tmp/fm-round2/` 其余内容 | ⏳ **明确登记保留** | 仅剩：① 跑批与探针的**汇总 JSON**（`run1.json` / `inventory.json` / `probe1.json`）；② 三份**仓库外一次性脚本**（`probe-headers.js` / `probe-cookie-inventory.js` / `reauth-driver.sh`）；③ `reauth.log`（E 项信封摘要）与空 `*.err`。**已逐文件核验：无 cookie 值、无 `Bella` / `pre` 明文、无上游原始响应体**（只含 cookie 名 / 域 / 路径 / sha256[:8] 指纹 / 上游 `code` / 汇总字段）。**保留目的**：下一轮「按域判定会话」修复后可原地复跑对照。**该目录绝不进仓库** |

### 9.2 收尾复检（实测）

- owner 的 `~/.config/flight-mcp/credentials.json`：**mtime 仍 `Dec 7 09:37`、大小 6081、sha256[:8] = `18418da6`** ⇒ 与开工基线**逐字一致**，全程**未被改动**。
- 仓库工作树：只有 `docs/item23-live-verify-round2-report.md` 一个新增文件（`git status --porcelain` 实测），提交用**显式路径 `git add`**，**未用** `git add -A`。
