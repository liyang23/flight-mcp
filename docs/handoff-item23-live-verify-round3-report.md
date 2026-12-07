# item 23 真机验证**第 3 轮**报告 —— 用真登录凭证验 `qunar_list` 能否出真实报价

> 本报告**只记派生观察**：条数、价格区间、升序结论、上游 `code`、cookie **名字 / 域 / 路径**、请求头**头名 / 长度 / sha256[:8]**、上游 `code`、包络字段。
> **不写真实载荷**：不写 cookie 值、不写 `Bella` / `pre` 明文或片段、不贴上游响应正文。
> 权威任务书 = `docs/handoff-item23-live-verify-round3.md`；上一轮 = `docs/item23-live-verify-round2-report.md`。
> 本轮**仓库零改动**：对外字段集 / 固定文案 / `priceBasis` / `comparable` / PRD 版本号 / `SKILL.md` **一字未改**。

---

## 0. 结论速览

| 派工条目 | 状态 | 一句话结论 |
|---|---|---|
| **A. `qunar_list` 出真实报价** | ❌ **未达成（0 条）** | 渠道**成功**（`channelsSucceeded=[qunar_list]`、无 `errorType`），但 **`quotes=[]`**、`dataEmpty=true` ⇒ **上游返回成功码 `code=0`，本次却没解析出任何报价**。**失败形态与上一轮根本不同**（上一轮是 `code=8` ⇒ `CredentialExpired`） |
| **B. 首批三渠道同跑** | ✅ **已跑完** | 30 条报价（`qunar_lowprice` 1 + `fliggy_domestic` 29 + `qunar_list` **0**）、按 `totalPrice` **升序程序化核对成立**、`cheapest=null` / `cheapestAny=qunar_lowprice(450)`、`channelsFailed=[]`、**账号级 QPS 限流未触发** |
| **C. 上游码实测** | 🟡 **拿到的是成功码** | 本轮实测上游 **`code=0`（成功）** —— **首次在真登录态下拿到 code=0**；`code=8` **不再复现**。PRD §7.1 的**失败**行本轮**一条都没命中** ⇒ 无「失败码 ⇒ errorType/class」可逐字核对（逐字核对的对象是「渠道正常但无报价」行，见 §3） |
| **D. 登录态靠哪批 cookie** | ✅ **完全达成** | 实际出站 Cookie 头 **29 条** = `.qunar.com` 26 + `m.flight.qunar.com` 3；`user.qunar.com` / `passport.qunar.com` / `rmcsdf.qunar.com` / `zt.dujia.qunar.com` 的 4 条**一条都没出现**；`.log.flight.qunar.com` 的 4 条也**没出现**；8 个登录态标志 `_s`/`_t`/`_v`/`_q`/`_i`/`_vi`/`csrfToken`/`fid` **全部出现** |
| **E. 可诊断信息** | ✅ **未命中风控 / 登录态失效** | 无 `code=7` / `10004` / HTTP 403 / 验证码页；**无** `code=8`、无登录页 HTML、无 HTTP 401；反证：`window.Bella` 就位、签名产出 931 字符 ⇒ **不触发「立即停止」条件**，预算正常用完（`qunar_list` 2 次尝试） |
| **F. sidecar 签名头** | ✅ **仍能采到** | 两轮都采到 `pre`(46) / `csht`(**空值**, 长度 0) / `wps`(2) / 随机名 6-hex token 头（`a4475f` / `c6bea5`）⇒ 与上一轮 D③/D④ 一致，**空值 `csht` 没被浏览器丢掉** |

### 0.1 本轮最重要的三句话

1. **登录态与签名两道卡点都已越过**：上一轮 `code=8`（登录态失效）本轮**不再复现**；本轮上游回的是**成功码 `code=0`**，且 `code=-1`（签名失败）也没出现 ⇒ Bella 签名链路**通了**，登录态**也被上游认了**。
2. **新的卡点在下一层**：上游回 `code=0`（成功）却**没有给出可解析的报价** ⇒ 「成功但 0 条」。本轮**未确证**其根因（见 §8.1 的三个候选）。
3. **784d7fb 的 Cookie 头按 host 收窄，在真机链路上实测成立**：出站 29 条，四个兄弟子域（`user` / `passport` / `rmcsdf` / `zt.dujia`）的 cookie **一条都没发往上游**。

---

## 1. 基线与环境

### 1.1 commit / 分支

| 项 | 值 |
|---|---|
| 分支 | `feature/qunar-list-adapter` |
| **跑批时的实际 HEAD** | **`396682b`**（`docs(台账): §6.29 补第 3 轮真机验证派工信要点`） |
| 收尾时的 HEAD | `abbedf9`（**并发 worker 在本轮期间提交**，仅 `docs/progress-log.md` + `docs/step1-symbol-inventory.md`） |
| 任务书指定的实现基线 | `784d7fb`（`fix(qunarlist): Cookie 头按 host 收窄…`） |
| **实现代码与基线的一致性** | ✅ `git diff --name-only 784d7fb..HEAD -- '*.go' 'go.mod' 'go.sum' 'scripts/**'` **输出为空** ⇒ **实现代码与 `784d7fb` 逐字节一致**；`784d7fb..HEAD` 的全部变更只在 `docs/` |

> ⇒ 任务书写的「实际 commit = `784d7fb`」与实现代码基线**一致**；本轮跑的二进制（`go build ./cmd/flightmcp`，`GOPROXY=off`）即该基线代码。

### 1.2 凭证

| 项 | 值 |
|---|---|
| 路径 | `/tmp/fm-login3/cred/credentials.json`（仓库外，**0700 目录 / 0600 文件**） |
| 文件 `sha256[:8]` | `aeaf7c12` |
| cookie 指纹 | **`701e1b21`** —— 与文件内写的一致，且**按 `credential.Fingerprint` 的算法复算一致**（排序 `name=value` 后以 `;` 拼接再取 sha256 前 8 位） |
| cookie 条数 | **37** |
| 域覆盖 `m.flight.qunar.com` | **29**（`.qunar.com` 26 + `m.flight.qunar.com` 3） |
| 有效期 | `expiresAt=2026-12-08T04:27:53Z`；跑批时刻 `2026-12-07T04:34Z` ⇒ **未过期**（剩余 23.9 小时） |
| 会话判据 | `HasSession()` = **true**（`JSESSIONID` 落在 `passport.qunar.com` ⇒ 在 `qunar.com` 域区内） |
| 生效方式 | `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH=/tmp/fm-login3/cred/credentials.json`（**只放路径**）；`internal/config/config.go` 的 `CredentialPathFor(QunarList)` 只认这一个环境变量 ⇒ **本轮确实加载了它**（反证见 §5.3） |
| owner 的默认凭证 | **未被改动**：`~/.config/flight-mcp/credentials.json` mtime 仍 `2026-12-07 09:37`、size 6081、`sha256[:8]=18418da6` —— 与上一轮报告记录的基线**逐字一致** |

### 1.3 运行参数（两轮完全一致）

```
--dep 北京 --arr 杭州 --date 2027-01-06
```

`FLIGHT_MCP_LIVE=1`（由 `--authorize-live` 驱动）+ `FLIGHT_MCP_LIVE_AUTHORIZED=1`（双闸门齐）；`FLIGHT_MCP_STATE_DIR=/tmp/fm-live-round3/state`（隔离缓存）；`TMPDIR=/tmp/fm-live-round3/tmp`。

**上游请求数**：`qunar_list` 每次尝试 = **2 条上游请求**（① sidecar 打开列表页时**页面自己**发的那条 `POST /flight/api/touchInnerList` + ② Go 侧重放的那条）⇒ 本轮 `qunar_list` 共 **2 次尝试 / 4 条上游请求**；`qunar_lowprice` 1 次、`fliggy_domestic` 1 次。**没有额外探针、没有额外请求**。

---

## 2. 任务 A：`qunar_list` 单渠道跑一次

**命令**（只改渠道集合，其余与 §1.3 一致）：

```
scripts/mcp-batch.sh --authorize-live --json --timeout 180 \
  --dep 北京 --arr 杭州 --date 2027-01-06 --channels qunar_list
```

**墙钟 10 秒**（含浏览器起停），进程退出码 `0`。

### 2.1 包络实测（逐字）

| 观察项 | 实测 |
|---|---|
| `ok` | **`true`** |
| `errorType` / `error` | **`null` / `null`** |
| `coverage.channelsQueried` | `["qunar_list"]` |
| `coverage.channelsSucceeded` | **`["qunar_list"]`** ⇒ **渠道被记为「成功」，不是失败** |
| `coverage.channelsSkipped` | `[]` |
| `coverage.channelsFailed` | **`[]`**（无任何失败条目） |
| `coverage.partial` | `false` |
| `coverage.note` | 「本次比价基于 1 个渠道」 |
| **`data.quotes` 条数** | **0 条** |
| `data.dataEmpty` | **`true`** |
| `data.priceRange` | `{min: 0, max: 0, spread: 0}`（**零值区间**，按 PRD §4.1 v1.9 澄清**不表示「最低 0 元」**；消歧靠 `quotes=[]` + `dataEmpty=true`） |
| `data.cheapest` | `null` |
| `data.cheapestAny` | `null` |
| `data.notes` | `["价格为查询时刻报价，不保证可出票"]` |
| `data.query` | `{dep: 北京, arr: 杭州, date: 2027-01-06, tripType: oneway, passengers: {adult:1, child:0, infant:0}}` |

### 2.2 A 的结论

**A 未达成**：`qunar_list` 本轮**没有出真实报价（0 条）**。

**但失败形态与上一轮根本不同**，这是本轮最有价值的观察：

| | 上一轮（round 2） | **本轮（round 3）** |
|---|---|---|
| 上游信号 | `code=8`（要求登录 / 登录态失效） | **`code=0`（成功）** |
| 对外 `errorType` | `CredentialExpired` / class `credential_invalid` | **无**（渠道成功） |
| `channelsFailed` | 1 条 `qunar_list` | **空** |
| 根因层 | 登录态 | **已越过登录态；卡在「成功但没解析出报价」** |

⇒ **登录态与签名两道卡点都已越过**（详见 §3）。

---

## 3. 任务 C：上游码实测与 PRD §7.1 逐字核对

### 3.1 本轮实测到的上游码

| 项 | 实测 |
|---|---|
| **上游码** | **`code=0`**（成功码）—— 这是**第一次在真登录态下拿到 code=0** |
| 内部哨兵 / 对外 `errorType` / `class` | **无**（成功路径不产生错误） |
| 观测方式 | **由 Go 侧错误分支反推**（非从响应体直读）：`classifyUpstream` 返回 `nil` 的**唯一**分支是 `hasCode && code == 0` 且 `ret` 不为 `false`；其余**每一个**分支都返回错误。渠道被记为 `succeeded` ⇒ 走的正是这条分支 ⇒ 上游 `code == 0` |
| 原始响应体 | **未留存**（Go 侧解析完即丢弃；仓库外临时目录用完即删）—— 符合硬边界 |

### 3.2 上一轮列的五个码的本轮状态

| 上游码 | 本轮状态 |
|---|---|
| **`code=0`** | ✅ **实测到**（成功） |
| `code=8`（登录态失效） | ✅ **不再出现** ⇒ 上一轮的 `code=8` **不复现**，登录态修复**成立** |
| `code=-1` / `bstatus.code=1999`（签名失败） | ❌ 未出现 ⇒ 签名链路**本轮未被拒** |
| `code=7` / `bstatus.code=10004`（风控） | ❌ 未出现 |
| `bstatus.code=-50`（网关参数校验） | ❌ 未出现 |
| `bstatus` 的具体取值 | **仍未采集**（Go 侧只在风控分支读它；本轮没走那条分支） |

### 3.3 与 PRD §7.1 的逐字核对

| PRD §7.1 行 | 本轮命中？ | 逐字核对结论 |
|---|---|---|
| 「渠道网络异常 / 5xx / 超时」→ `ChannelUnavailable` | ❌ 未命中 | — |
| 「渠道被限流（HTTP 429 也归本行）」→ `RateLimited` | ❌ 未命中 | — |
| 「HTTP 401 / 407」→ `CredentialExpired` | ❌ 未命中 | — |
| 「HTTP 403」→ `ChallengeRequired` | ❌ 未命中 | — |
| 「其余 4xx（含 404）」→ `ChannelUnavailable` | ❌ 未命中 | — |
| 「鉴权渠道**缺凭证**」→ `CredentialRequired`（进 `channelsSkipped`） | ❌ 未命中（凭证被识别、渠道被启用） | — |
| 「鉴权渠道**凭证失效**（上游 `code=8` 或返回登录页 HTML）」→ `CredentialExpired` | ❌ **未命中** | 本轮**没有** `code=8`、没有登录页 HTML（`looksLikeHTML` 未命中）、没有 HTTP 401 |
| 「鉴权渠道**签名校验失败**（`code=-1`/`1999`）」→ `ChannelUnavailable`（`signature_failed`） | ❌ 未命中 | — |
| 「鉴权渠道**侧车不可用**」→ `ChannelUnavailable` | ❌ 未命中（sidecar 正常、Bella 产出 931 字符） | — |
| 「**渠道正常但无报价**」→ `ok=true`、**无 `errorType`**、`dataEmpty=true`、`quotes=[]` | ✅ **命中（A 轮）** | **逐字一致**：`ok=true` ✅、无 `errorType` ✅、`dataEmpty=true` ✅、`quotes=[]` ✅ |
| 「风控优先」注（`code=7`/`10004`/滑块/x5 → `ChallengeRequired`） | ❌ 本轮无风控信号 | 与实现一致（风控分支排在 `code=8` 分支之前，本轮两条都没走到） |

**⚠️ 一处需要 PM 裁定的读法差异（如实记，未改任何口径）**：§7.1「渠道正常但无报价」行的 coverage 列写「**空**」，而本轮 A 轮的 coverage 是 `channelsQueried=["qunar_list"]` + `channelsSucceeded=["qunar_list"]`（`channelsFailed=[]` / `channelsSkipped=[]`）。
按「**无失败 / 无跳过条目**」理解 ⇒ **一致**；按「**四集合全空**」字面理解 ⇒ **不一致**。
本轮按前者记录（该行与「全部渠道无数据」行、PRD §4.1「成功但无报价时的取值」的口径需 PM 统一），**列为待裁定项**，未改代码、未改 PRD。

### 3.4 C 的结论

**上游码实测 = `code=0`（成功）**；`code=8` 不再复现；**PRD §7.1 的失败行本轮一条都没命中**，因此**没有「失败码 ⇒ `errorType` / class」的映射可逐字核对**。逐字核对落到「渠道正常但无报价」行 ⇒ **一致**（coverage 列读法见 §3.3 的待裁定项）。

---

## 4. 任务 B：首批三渠道同跑

**命令**（只改渠道集合）：

```
scripts/mcp-batch.sh --authorize-live --json --timeout 180 \
  --dep 北京 --arr 杭州 --date 2027-01-06 \
  --channels qunar_lowprice,qunar_list,fliggy_domestic
```

**墙钟 7 秒**，进程退出码 `0`。

### 4.1 包络实测（逐字）

| 观察项 | 实测 | 判定 |
|---|---|---|
| `ok` | `true` | — |
| `errorType` / `error` | `null` / `null` | — |
| **`data.quotes` 条数** | **30 条** | — |
| **按 `totalPrice` 升序** | **是** —— 价格序列 `[450, 458, 470, 478, 478, 480, 518, 540, 540, 540, 540, 607, 607, 607, 632, 660, 660, 660, 660, 660, 660, 662, 666, 666, 666, 666, 666, 666, 666, 670]`，程序化断言 `seq == sort(seq)` **成立**（**自己核对，未照抄**） | ✅ |
| `data.priceRange` | min **450** / max **670** / spread **220** | — |
| `data.cheapest` | **`null`** | ✅ 与 PRD 语义一致（全部报价 `comparable=false`，无一有资格进 cheapest） |
| `data.cheapestAny` | `channel=qunar_lowprice`、`totalPrice=450`、`kind=route_min`、`detailLevel=lowest`、`comparable=false`、`priceBasis=tax_included`、`bookable=false`、`note=「去哪儿为航线级聚合参考价，新机场可能偏高」` | ✅ 指向列表里最便宜的一条 |
| `data.dataEmpty` | `false` | ✅ |
| **`coverage.partial`** | **`true`** | ✅ 但**来源不是渠道失败** —— 是 PRD §7.5 第一条（去哪儿低价库不覆盖新机场）：`aggregate.go` 的 `containsChannel(ids, QunarLowprice) && len(ChannelsSucceeded) > 0` ⇒ `partial=true` + 加 `qunarPartialNote` |
| `coverage.note` | 「本次比价基于 3 个渠道」（**无「N 个渠道失败」分句** ⇒ 佐证无渠道失败） | ✅ |
| `coverage.channelsQueried` | `["qunar_lowprice", "qunar_list", "fliggy_domestic"]` | ✅ 三个渠道都实际发起了查询 |
| `coverage.channelsSucceeded` | `["qunar_lowprice", "qunar_list", "fliggy_domestic"]` | ✅ |
| `coverage.channelsSkipped` | `[]` | ✅ 凭证被识别，无跳过 |
| `coverage.channelsFailed` | **`[]`** | ✅ 本轮**无渠道失败** |
| `data.notes` | 2 条：①「价格为查询时刻报价，不保证可出票」②「去哪儿低价库不覆盖新机场，该渠道价格可能偏高」 | ✅ |
| **账号级 QPS 限流** | **未触发** —— 全包络扫描 `retryAfter` / `RateLimited` / `rate_limit` / `429` / 「限流」**零命中**；`channelsFailed` 为空 | ✅ |
| `data.query` | `dep=北京, arr=杭州, date=2027-01-06, tripType=oneway, passengers={adult:1,child:0,infant:0}` | ✅ 与派工钉死的一致 |

### 4.2 按渠道拆分

| 渠道 | 条数 | 价区间 | `kind` | `priceBasis` | `comparable` |
|---|---|---|---|---|---|
| `qunar_lowprice` | **1** | 450 | `route_min` | `tax_included` | `false` |
| **`qunar_list`** | **0** | — | — | — | — |
| `fliggy_domestic` | **29** | 458 – 670 | `flight_detail` | `tax_unknown` | `false` |

**与上一轮的逐项对照**：上一轮 = 30 条（`qunar_lowprice` 1 条 450 + `fliggy_domestic` 29 条 458–670）、区间 450–670 / spread 220、`cheapest=null`、`cheapestAny=qunar_lowprice(450)`、`priceBasis` 同样是 `tax_included` + `tax_unknown` 两种、`comparable` 全部 `false` ⇒ **本轮除 `qunar_list` 外与上一轮逐项一致**。
**唯一的变化**：`qunar_list` 从「失败（`CredentialExpired`）」变成「**成功但 0 条**」。

---

## 5. 任务 D：实际出站请求的 Cookie 头里出现了哪些 cookie 名字

### 5.1 观测方法（为什么这不是推测）

`internal/qunarlist/adapter.go` 的 `fetch()` 把 `scopedSignCookies(cred.Cookies)` 写进 sidecar 的签名输入载荷 `input.json` 的 `cookies[]`，**随后把同一个切片**交给 `post()`；`post()` 用 `cookieHeader(cookies)` 拼成出站的 `Cookie` 头。
⇒ **`input.json` 的 `cookies[]` 与实际出站 `Cookie` 头的名字集合是同一个集合（逐条同源，不是推测）。**

本轮用**仓库外**的 `node` 观测 shim（`/tmp/fm-live-round3/bin/node`）旁路观察这个 0600 载荷文件：
**只记 cookie 名字 / 域 / 路径**（**不记值**），**不改仓库任何文件**、不改 JSON-RPC 协议通道（stdio 全继承）、不影响真实流程（两次跑批都 `ok=true`）。

### 5.2 实测：出站 Cookie 头里**出现**的名字（29 条）

`.qunar.com`（**26 条**）：

`QN1` `QN42` `QN43` `QN44` `QN48` `QN99` `QN269` `QN271` `QN271AC` `QN271RC` `QN271SL` `QN300` `QN601` `QN668` `ctt_june` `ctf_june` `cs_june` `quinn` `_i` `_q` `_s` `_t` `_v` `_vi` `csrfToken` `fid`

`m.flight.qunar.com`（**3 条**）：

`Alina` `F234` `F235`

### 5.3 实测：凭证里**有**、但出站 Cookie 头里**没有**的名字（8 条）

| cookie 名 | 域 | 为什么没发 |
|---|---|---|
| `JSESSIONID` | `user.qunar.com` | 兄弟子域，**域不覆盖** `m.flight.qunar.com` |
| `JSESSIONID` | `passport.qunar.com` | 同上 |
| `JSESSIONID` | `rmcsdf.qunar.com` | 同上 |
| `PHPSESSID` | `zt.dujia.qunar.com` | 同上 |
| `QN602` `QN603` `QN611` `QN612` | `.log.flight.qunar.com` | 同上（域是 `m.flight.qunar.com` 的**兄弟**） |

### 5.4 逐条对照派工书的三条要求

| 派工书要求 | 实测 | 判定 |
|---|---|---|
| 「必须**只含**域覆盖 `m.flight.qunar.com` 的 cookie（`.qunar.com` 与 `m.flight.qunar.com` 两批）」 | 出站 = **29 条**，恰好 = `.qunar.com` 26 + `m.flight.qunar.com` 3，**一条不多一条不少** | ✅ |
| 「`user.qunar.com` / `passport.qunar.com` / `rmcsdf.qunar.com` / `zt.dujia.qunar.com` 的 cookie **不得出现**」 | 这 4 个域上的 4 条 cookie（3×`JSESSIONID` + 1×`PHPSESSID`）**一条都没出现** | ✅ |
| 「`.qunar.com` 上的登录态标志 `_s` / `_t` / `_v` / `_q` / `_i` / `_vi` / `csrfToken` / `fid` **应当出现**」 | **8/8 全部出现** | ✅ |

### 5.5 补充观察

- **域为空的 cookie：0 条** ⇒ 「空域兜底」那条分支本轮**没有触发**。
- **A、B 两轮跑批的出站集合逐条相同**（29 = 29，名字集合完全一致）⇒ 收窄行为**稳定**。
- **反证「环境变量确实生效」**：观测到的 29 条里含 `csrfToken` / `fid` / `_s` / `_t` / `_v` / `_q` / `_i` / `_vi` / `QN269` / `QN271*` / `QN42` / `QN43` / `QN44` / `QN99`，而**旧凭证**（`~/.config/flight-mcp/credentials.json`，25 条、指纹 `92248afd`）**一条都没有**，且旧凭证里的外域 cookie（`JSESSIONID@mpassport.huazhu.com`、`_gc_usr_id_*`、`_gc_s_*`、`TRACK_TOKEN`、`_aft`、`tgw_l7_route`、`NewH5DomainToken`、`SESSION`、`__tea_cache_tokens_*`）**一条都没出现** ⇒ 本轮走的是 `/tmp/fm-login3` 的新凭证，**旧凭证未被读、未被发往上游**。

### 5.6 D 的结论

**登录态靠 `.qunar.com`（26 条，含 8 个登录态标志）+ `m.flight.qunar.com`（3 条）这一批** —— 正好是域覆盖 `m.flight.qunar.com` 的那一批。
**784d7fb 的「Cookie 头按 host 收窄」在真机链路上实测成立**：四个兄弟子域（`user` / `passport` / `rmcsdf` / `zt.dujia`）的 cookie 一条都没发往上游。

---

## 6. 任务 E：失败可诊断信息

| 观察项 | 实测 |
|---|---|
| **是否风控（验证码 / 滑块页）** | **未命中** —— 无 `code=7`、无 `bstatus.code=10004`、无 HTTP 403（403 会被 `classifyStatus` 判成 `ErrRiskControl`）、无验证码页特征 |
| **反证（强）** | sidecar 的 `page.waitForFunction('() => typeof window.Bella === "function"')` **成功** ⇒ 页面上的风控 SDK 正常加载、`Bella` 函数可用；Bella 产出 **931 字符**（A 轮 `sha256[:8]=89d6ada5`、B 轮 `5cb965f5`）⇒ 签名链路完整 |
| **上游码** | **`code=0`**（成功），见 §3 |
| **是否「登录态失效」** | **否** —— 无 `code=8`、无登录页 HTML（`looksLikeHTML` 未命中 ⇒ 没走「上游返回登录页」分支）、无 HTTP 401（401 会被判成 `ErrAuthRequired`）；且出站 Cookie 头里 8 个 `.qunar.com` 登录态标志齐全 |
| **其它诊断** | 浏览器两轮都正常起停；`wps` 恒为 `21`；随机名 token 头两轮键名不同（`a4475f` / `c6bea5`）⇒ **每轮都是新鲜会话**，没有复用陈旧签名 |
| **是否触发「立即停止」条件** | **否** —— 既未命中风控，也未命中登录态失效 ⇒ 本轮按派工把 `qunar_list` 的 2 次尝试**正常用完**，未重试、未换账号 |

---

## 7. 任务 F：sidecar 侧签名头是否仍能采到

**只记头名与是否存在（不记值）**；附长度与 `sha256[:8]`（上一轮同一口径）。

### 7.1 A 轮（`qunar_list` 单渠道）

| 头名 | 存在 | 长度 | `sha256[:8]` |
|---|---|---|---|
| `pre` | ✅ | 46 | `a770f019` |
| `csht` | ✅ | **0（空值）** | `e3b0c442`（空串指纹） |
| `wps` | ✅ | 2 | `6f4b6612` ⇒ **值仍是 `21`**（`sha256("21")[:8]=6f4b6612`） |
| **随机名 token 头 `a4475f`** | ✅ | 40 | `f71fccea`（6 位小写 hex 键名） |
| `accept` / `accept-language` / `origin` / `referer` / `x-requested-with` | ✅ | 33 / 5 / 26 / 169 / 14 | 固定头 |

### 7.2 B 轮（三渠道同跑）

| 头名 | 存在 | 长度 | `sha256[:8]` |
|---|---|---|---|
| `pre` | ✅ | 46 | `fe1f9efe` |
| `csht` | ✅ | **0（空值）** | `e3b0c442` |
| `wps` | ✅ | 2 | `6f4b6612`（= `21`） |
| **随机名 token 头 `c6bea5`** | ✅ | 32 | `11593492` |
| 其余固定头 | ✅ | 同上 | 同上 |

### 7.3 F 的结论

**四类签名头两轮都采到了**（`pre` / `csht` / `wps` / 随机名 6-hex token 头），与上一轮 D③ 的结论**一致**；
**空值 `csht`（长度 0）仍在采集结果里**，与上一轮 D④ 的结论**一致**（**浏览器与 `pickHeaders` 都没有把空值头丢掉**）。
随机名 token 头的**键名每轮不同** ⇒ 与 `reference/channel-facts.yaml` 记的「6 位 hex 键名随机」一致。

---

## 8. 未确证项

### 8.1 ⭐ 「`code=0` 但 0 条报价」的根因 —— 本轮**未确证**

上游回 `code=0`（成功）却没给出任何可解析的报价。**三个候选，本轮无法区分**：

| # | 候选 | 说明 |
|---|---|---|
| (a) | **上游对该航线/日期确实没给航班** | 「成功但无数据」；`data.flights[]` 为空 ⇒ 解析器得 0 条 |
| (b) | **响应结构与 `data.flights[]` 不一致** | 例如 `data` 不是对象、或航班在别的键下。**注意**：`reference/channel-facts.yaml` 里 `data.flights[]` 这套响应 schema 的 `validation_status` 是 **`partially_verified`**，其 `validation_note` 明写「人工完成登录后拿到 code=0 与完整 flights ❌ **从未完成**」⇒ **这套 schema 从未在登录态下被实测过** |
| (c) | **航班在、但价格字段名不是 `price`** | `normalizeFlights` 只取 `item["price"]`；取不到 ⇒ `price<=0` ⇒ `f.quote()` 回 `ErrNoData` ⇒ **逐条被 `continue` 丢弃** ⇒ 同样是 0 条、且**不报错** |

**为什么不补测**：
1. 区分 (a)/(b)/(c) 必须留存**原始响应体**，而硬边界明写「真实响应体不入库、不转夹具」，Go 侧也在解析后即丢弃；
2. 「**每渠道 ≤2 次尝试**」已用满（`qunar_list` = A 轮 + B 轮，正好 2 次）⇒ **不允许第三次**；
3. 派工还明写「**每渠道 ≤2 次尝试；遇风控或登录态失效立即停，不重试**」——本轮两者都没命中，但**尝试数已到上限**，故**如实停手，不追加探针**。

⇒ **登记为 PM 待裁定 / 下一轮待确证项**：建议下一轮在**仓库外**做一次**只记派生观察**（字段名集合 / `data` 的 JSON 类型 / `data.flights` 长度 / 价格键名候选）的诊断采样 —— 该采样**需要一个上游请求**，必须由 PM 单独授权并相应放宽「每渠道 ≤2 次尝试」。

### 8.2 其它未确证项

1. **`code` 值是反推的**，不是从响应体直读（原始体未留存）；`bstatus` 的具体取值**仍未采集**。
2. **`code=7` / `10004` / `-1` / `1999` / `-50`** 五个码的映射**仍未实测**（本轮全未命中）。
3. **`priceBasis` 的含税口径仍未实测确证** —— `qunar_list` 仍是 `tax_unknown`；本轮 `qunar_list` **0 条** ⇒ 连「`qunar_list` 的 `priceBasis` 实测值」都**没机会观测**。
4. **账号级 QPS 限流**：本轮只验证了「**未触发**」；触发时的错误类别与等待表现**仍未测**。
5. **随机名 token 头的键名分布**只观测到 2 个样本。
6. **§3.3 的 coverage 列读法**（「渠道正常但无报价」行的 coverage 列写「空」）—— 需 PM 统一「四集合全空」还是「无失败/无跳过条目」。

---

## 9. 偏离登记

| # | 偏离 | 原因 / 说明 |
|---|---|---|
| 1 | **报告落 `/tmp/fm-live-round3/report.md`（不入库）** | 本轮执行说明对任务书的**明确覆盖**：同一工作树同时有另一笔 worker 在写文档，避免两个写入者。**仓库零改动**（§10.2 实测） |
| 2 | 用**仓库外的 `node` 观测 shim**（`/tmp/fm-live-round3/bin/node`）旁路观察 sidecar 的 0600 载荷文件 | 任务 D（**实际出站** Cookie 头的名字集合）与任务 F（签名头是否仍采得到）**必须**做运行时观察；shim **只读**载荷文件、**只写派生观察**（名字 / 域 / 路径 / 头名 / 长度 / `sha256[:8]`）、**不改仓库任何文件**、**不改协议通道**（stdio 全继承）、**不影响真实流程**（两次跑批均 `ok=true`） |
| 3 | 跑批前做了一次**浏览器预热**（`about:blank`，**零上游流量**） | 聚合层的工具级墙钟预算只有 **15 秒**（PRD §7.2），而 `qunar_list` 要起浏览器 + 载列表页 + 上游往返；预热把 Chrome 冷启动成本挪到计���之外。**预热不进任何上游页面 ⇒ 0 条上游请求** |
| 4 | `FLIGHT_MCP_STATE_DIR` → `/tmp/fm-live-round3/state` | 隔离运行期缓存目录，不写 owner 的 `~/.config/flight-mcp/state` |
| 5 | `TMPDIR` → `/tmp/fm-live-round3/tmp` | 让 Go 侧给 sidecar 建的载荷临时目录集中在一个**仓库外、可清理**的目录里 |
| 6 | 命令加了 `--timeout 180` | 脚本默认 30s 不够真机轮（与上一轮同款偏离）；**路由参数（`--dep` / `--arr` / `--date` / `--channels`）与派工书一致** |
| 7 | `--bin` 指向预编译二进制 `/tmp/fm-live-round3/out/flightmcp` | `go build ./cmd/flightmcp`（`GOPROXY=off`）；源码自 `784d7fb` 起无 `.go` 变更 ⇒ 二进制与代码基线一致（§1.1） |

---

## 10. 硬边界自查

### 10.1 载荷纪律

- **未打印** cookie 值 / `Bella` / `pre` 的明文或片段 —— 观测日志经程序化检查：**37 条 cookie 的值命中 0 次**；`june_v` / `##<sha1>` 形态命中 **0** 次；无长度 > 60 的疑似密文串。
- **本报告的自动泄漏自检有 1 处「命中」，经核对是巧合、非泄漏**（留此登记，免得复核时误判）：`QN603`（域 `.log.flight.qunar.com`）的取值恰好是日期串 `2026-12-07`，而本报告里 `2026-12-07` 是**跑批时刻的日期**。该 cookie **本轮根本没发往上游**（域不覆盖 `m.flight.qunar.com`，见 §5.3），且该串是公开可知的日期、仓库提交记录里到处都有。**排除这个日期串后，报告里其余 cookie 值命中 = 0**，`Bella` / `pre` 明文命中 = 0。
- **真实响应体未留存、未入库、未转夹具**；本报告只有派生观察。
- 观测文件权限 `0600`；凭证文件 `0600`、目录 `0700`，全程未被改写。
- 仓库外临时目录（`/tmp/fm-live-round3/`）内**不含**任何凭证明文。

### 10.2 仓库与凭证

- `git status --porcelain` **输出为空** ⇒ **工作树干净**（§10.3 复检）。
- **仓库内零改动**：本轮没有新增 / 修改 / 删除任何仓库文件（报告落 `/tmp`，不入库）。
- **未改**对外字段集 / 固定文案 / `priceBasis` / `comparable`；**未改** PRD / 规格 / `SKILL.md` 的版本号。
- **未覆盖** `~/.config/flight-mcp/credentials.json`（mtime `2026-12-07 09:37`、size 6081、`sha256[:8]=18418da6`，与上一轮记录的基线**逐字一致**）；**未把凭证拷进仓库**。
- 未新建分支、未合并、未碰 `main`、未 rebase、未回退。

### 10.3 收尾复检（实测）

| 项 | 实测 |
|---|---|
| 分支 / HEAD | `feature/qunar-list-adapter` / `abbedf9`（并发 worker 的 docs 提交；实现代码与 `784d7fb` 逐字节一致） |
| `git status --porcelain` | **空** |
| `git diff --name-only 784d7fb..HEAD -- '*.go' 'go.mod' 'go.sum' 'scripts/**'` | **空** |
| owner 默认凭证 | **未被改动**（`sha256[:8]=18418da6`，mtime `2026-12-07 09:37`） |
| 本轮凭证 | `/tmp/fm-login3/cred/credentials.json`，`sha256[:8]=aeaf7c12`，指纹 `701e1b21`（复算一致），未被改写 |
| 遗留进程 | 无（`flightmcp` / sidecar 均已退出） |
| 遗留 sidecar 载荷临时目录 | 无（`/tmp/fm-live-round3/tmp/` 实测为空） |

---

## 11. 调用预算回填

| 项 | 实际 | 预算 | 判定 |
|---|---|---|---|
| **模型调用数** | **约 43 轮** | ≤ 80 | ✅ 余量充足 |
| **工具调用数** | **约 48 次** | ≤ 110 | ✅ 余量充足 |

> 清点口径：模型调用 = 本会话的助手轮次；工具调用 = 工具调用块总数（`Read` / `Bash` / `Write` / `Edit` / `Skill` 各算 1 次）。
> **真机侧成本**：`qunar_list` **2 次尝试**（= 派工上限）、**4 条上游请求**（每次尝试 2 条：页面自带 1 条 + Go 侧重放 1 条）、**浏览器页面加载 2 次**（A、B 各 1 次）、**浏览器预热 1 次**（`about:blank`，**0 条上游请求**）。
> **没有额外的诊断探针、没有第三次尝试、没有多发一条上游请求。**

---

## 12. 一页速查（本轮结论）

1. **A 未达成**：`qunar_list` **0 条**报价。
2. **但卡点已经前移**：上一轮的 `code=8`（登录态失效）**不再复现**，本轮上游回 **`code=0`（成功）**，渠道被记为 **`succeeded`**、`channelsFailed=[]` ⇒ **登录态与签名两道卡点都已越过**。
3. **B 已跑完**：30 条报价、升序**程序化核对成立**、`cheapest=null` / `cheapestAny=qunar_lowprice(450)`、`channelsFailed=[]`、**QPS 限流未触发**；`partial=true` 的来源是**低价库不覆盖新机场**（§7.5 第一条），不是渠道失败。
4. **D 完全达成**：出站 Cookie 头 **29 条** = `.qunar.com` 26 + `m.flight.qunar.com` 3；四个兄弟子域的 cookie **一条没发**；8 个登录态标志 **全部出现**。
5. **E 未命中风控 / 登录态失效** ⇒ 未触发「立即停止」。
6. **F 仍成立**：`pre`(46) / `csht`(空值) / `wps`(21) / 随机名 token 头（`a4475f` → `c6bea5`）**两轮都采到**。
7. **最大的未确证项**：**「`code=0` 却 0 条」的根因**（上游无数据 / 响应结构不符 / 价格字段名不符），三个候选**本轮无法区分** —— 下一轮需要一次**授权的**原始响应派生采样。
