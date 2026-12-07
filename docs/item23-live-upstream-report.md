# item 23 真机登录 + 真实上游验证报告（2026-12-07）

> 本报告**只记派生观察**：字段有无、数值样本、大小关系、我们自己的 `errorType` / 文案 / 指纹与过期时间。
> **不写真实载荷、不写 cookie 明文、不写上游响应正文片段。**
> 权威任务书 = `docs/handoff-item23-live-upstream-verify.md`；授权 = owner 2026-12-07「授权跑一次真机登录」。
> 本轮**零代码改动**：对外字段集 / 固定文案 / `priceBasis` / `comparable` 一字未改；PRD 仍 v1.11、skill 规格仍 v1.9、`SKILL.md` 未动。

---

## 0. 本轮入口与两处偏离（先说清楚，便于复现与裁定）

| 项 | 实际用的入口 | 与任务书/派工信的差异 |
|---|---|---|
| 任务 B / E 登录 | `reauth_channel`（`cmd/flightmcp` 的 stdio JSON-RPC 工具调用） | 仓库内 `scripts/mcp-batch.sh` / `scripts/smoke-live.sh` 的 `--tool` 白名单只含 `search_flights_multi_source` / `search_airports` / `check_channel_health`，**不暴露 `reauth_channel`** ⇒ 用了仓库外一次性驱动 `/tmp/flight-mcp-reauth.sh`（照 `mcp-batch.sh` 同款 stdio 帧形态写，不改仓库任何文件） |
| 任务 B / E 落地页 | `FLIGHT_MCP_CHROME_PATH` → 仓库外 wrapper `/tmp/qunar-login-chrome.sh` | 见 §2.1：生产落地页 `https://flight.qunar.com/` 在匿名访问时被去哪儿 **302 到 `https://www.qunar.com/`**，而 `internal/cdp` 的 URL 变化判定会因此**在 2 秒内**判定「登录页走完了」。wrapper 只把落地 URL 换成 m 站列表页（并预置 SPA 自己会加的参数，使 URL 全程逐字不变），其余 CDP 参数原样。**零仓库改动** |
| 任务 C / D 比价 | `scripts/mcp-batch.sh --authorize-live --json --dep 北京 --arr 杭州 --date 2027-01-06 --channels qunar_lowprice,qunar_list,fliggy_domestic` | 与派工信一致（`--authorize-live` 置 `FLIGHT_MCP_LIVE=1`，双闸门 `FLIGHT_MCP_LIVE_AUTHORIZED=1` 已满足） |

---

## 1. 任务 A：机器前置（sidecar 真起浏览器）

| 观察项 | 实测 |
|---|---|
| 启动的浏览器 | **系统 Google Chrome 158.0.8127.89**（`lib/browser.js:30` 的 `channel:'chrome'` 命中）。判定依据：启动后浏览器自报版本与 `/Applications/Google Chrome.app` 的 `--version` **逐字一致**；`browserType().executablePath()` 报的 playwright 默认路径在本机**并不存在** ⇒ 不是回落自带 Chromium |
| 签名链路 | 真跑一次 `sign`：**7 秒**完成（`goto` → 等 `window.Bella` → 采集 → 落盘） |
| 载荷落盘 | 仓库外 `/tmp` 目录，文件权限 **0600**、956 字节（含 Bella 与采集头）；内容未打印 |
| stdout | **71 字节**，只有一条控制数据：`{"jsonrpc":"2.0","id":1,"result":{"ok":true,"fingerprint":"<8位>"}}` |
| stderr | **0 字节** |
| 明文自查 | stdout+stderr 中 `JSESSIONID` / `Bella` / `pre:` / `Cookie` 四类模式命中数**均为 0** |

**附带发现（sidecar 抓头恒空）**：`lib/browser.js:63` 写的是 `captured = request.allHeaders()`，**没有 `await`**；而 playwright 的 `request.allHeaders()` 返回 `Promise`（`playwright-core/types/types.d.ts:22614`）⇒ `qunar.pickHeaders(captured || {})` 拿到的是 Promise，`Object.keys(Promise)` 为空 ⇒ **签名相关头（`pre` / `csht` / `wps` 与 6 位随机 token 头）永远采不到**。实测该次 `sign` 落盘的 `headers` 对象**为空**（字段数 0），只有 `bella`（931 字符）非空。

---

## 2. 任务 B：真机登录

### 2.1 第一次尝试（生产落地页）—— 2 秒内落 `login_state_missing`

| 观察项 | 实测 |
|---|---|
| 耗时 | 09:27:58 起、09:28:00 返 ⇒ **2 秒**，owner 没有任何操作窗口 |
| 对外结果 | `ok=false`、`errorType=login_state_missing`、`error` 与 PRD §3.7.3 **逐字一致**；失败体**带 `data`** 且**只装 `coverage`**（`channelsQueried=[qunar_list]`、`channelsFailed` 一条、`channelsSkipped=[]`、`channelsSucceeded=[]`） |
| 凭证 | 未写入（目录里只有 `chrome-profile/`），旧凭证不受影响 |

**根因（可复核）**：`internal/cdp/cdp.go:496` `waitLogin` 的路径②（`:526`）把「当前 qunar.com URL ≠ 首次观测到的 URL」当成「登录页走完了」⇒ 直接返回 `login_state_missing`。而匿名打开 `cdp.go:48` 的 `DefaultLoginURL`（`https://flight.qunar.com/`）时，去哪儿**自己 302 到 `https://www.qunar.com/`**：

| 时刻 | 页面 URL（50ms 采样） |
|---|---|
| t+0.0s | `https://flight.qunar.com/` |
| t+1.0s | `https://www.qunar.com/` |

⇒ 第 1 次轮询置 `initialURL=flight.qunar.com`（`cdp.go:530`），第 2 次轮询命中 `!sameURL` ⇒ 收摊。**全程没有任何 passport / login 帧**（排除「登录页被观测到」那条路径①）。这**不是风控，也不是 owner 操作问题**。

### 2.2 第二次尝试（wrapper 落地页）—— 成功

| 观察项 | 实测 |
|---|---|
| 落地页 | `https://m.flight.qunar.com/ncs/page/flightlist?_firstScreen=1&_gogokid=12` —— 该 URL **全程逐字不变**（预置了 SPA 自己会加的参数），且匿名访问**不发 JSESSIONID** ⇒ 既不触发 URL 变化判定，成功判据也仍然有效 |
| 耗时 | 09:36:45 起、09:37:50 返 ⇒ **65 秒**（owner 在窗口内完成登录） |
| 对外结果 | `ok=true`，**只回显** `credentialFingerprint`（8 位）、`credentialExpiresAt`（+24h）、`loggedInAt`、channel 名；**未回显 cookie 明文，也未接受任何 cookie 参数** |
| 凭证落盘 | 目录 **0700**、文件 **0600**、6081 字节；路径 `~/.config/flight-mcp/credentials.json`，**不在任何 git 仓库内** |
| 登录态判据 | 凭证里的 cookie 名单含 `JSESSIONID`，且含 `_gc_usr_id_*` / `_gc_s_*`（去哪儿登录态用户 cookie）—— 匿名页面**不产生**这两个 ⇒ 会话已认证 |

**本轮登录为 owner 本人在浏览器窗口内完成（手机号 + 滑块 + 短信验证码）；服务不代填、不代解滑块、不读短信；本轮任何地方都没有记录账号密码明文。**

---

## 3. 任务 C：`qunar_list` 真实上游响应 —— **未达成**

一次跑三渠道（`qunar_lowprice` + `qunar_list` + `fliggy_domestic`，同航线同日期）：

| 观察项 | 实测 |
|---|---|
| 整体 | `ok=true`、`errorType=null`、`error=null` |
| `coverage.channelsQueried` | `[qunar_lowprice, qunar_list, fliggy_domestic]` —— 三个渠道**都实际发起了查询** |
| `coverage.channelsSkipped` | `[]` —— 凭证被识别，AC-5.6 的「有凭证即启用」路径正常 |
| `coverage.channelsSucceeded` | `[qunar_lowprice, fliggy_domestic]` |
| `coverage.channelsFailed` | 一条 `qunar_list`，`errorType=ChannelUnavailable`、`class=upstream`、`reason`/`message` = 「上游签名校验失败（signature_failed）」 |
| `qunar_list` 报价 | **0 条** ⇒ **未达成 done-means ③**（未出真实报价、未进比价） |

**上游码 → `errorType` 的实际映射（本轮只观测到一条）**：签名校验失败类的上游码 ⇒ 对外 `errorType=ChannelUnavailable`、`class=upstream`，`reason`/`message` = 「上游签名校验失败（signature_failed）」。原始码位未取（真实响应正文不入库、不进夹具、不进报告）。

**卡在哪（两条 sidecar 缺陷，均已实测）**：

1. **采集头恒空**：`lib/browser.js:63` 未 `await` `request.allHeaders()`（返回 Promise）⇒ `pickHeaders` 恒得 `{}`（§1 已验）。
2. **采集目标不存在**：实测 m 站列表页用 sidecar 的 `?dep=&arr=&date=` 参数打开时，**`touchInnerList` 请求命中数 = 0**（页面既不发搜索，也不带 `pre` / `csht` / `wps`）；页面实际落下的是 `ctt_june` / `ctf_june` / `cs_june` / `quinn` 这批 **june 风控 cookie** 家族。

⇒ 上游据此判定签名校验失败。**按派工硬边界「触网后若字段名 / 映射 / 解析与实现不一致：只报不改，交回 PM 裁定」，本轮未改 `internal/qunarlist`，也未改 sidecar。**

---

## 4. 任务 D：首批三渠道同跑 + QPS

| 观察项 | 实测 |
|---|---|
| `data.quotes` | **30 条** |
| **是否按价格升序** | **是**（整体按 `totalPrice` 升序，程序化断言成立） |
| `data.priceRange` | min 450、max 670、spread 220 |
| `data.cheapest` | `null`（**无** `comparable=true` 的报价 ⇒ 与 PRD 语义一致） |
| `data.cheapestAny` | `qunar_lowprice` / 450 / `comparable=false` |
| `data.dataEmpty` | `false`；`coverage.note` = 「本次比价基于 2 个渠道，1 个渠道失败」、`partial=true` |
| **`priceBasis` 实际取值** | 观察到**两种**：`qunar_lowprice` = **`tax_included`**；`fliggy_domestic` = **`tax_unknown`** |
| **`comparable` 实际取值** | 全部 **`false`**（与 V2 未授权的预期一致） |
| `kind` 实际取值 | `qunar_lowprice` = `route_min`（1 条，450）；`fliggy_domestic` = `flight_detail`（29 条，458–670） |
| **账号级 QPS 限流** | **未触发** —— 三渠道同跑，两个免凭证渠道各自一次即成功；`channelsFailed` 里只有签名失败的 `qunar_list`，无 `RateLimited` / 无 `retryAfterSec` |
| 尝试次数 | 每渠道 ≤ 2（`qunar_lowprice` 2、`fliggy_domestic` 2、`qunar_list` 实际发上游 **1** 次；被 skipped 的那次未发上游请求，不计） |
| 合并后排序稳定性 | 两次同参运行的 `qunar_lowprice` / `fliggy_domestic` 报价区间一致（450–670），排序形态一致 |

**`fliggy_domestic` 的 `priceBasis` 实测为 `tax_unknown`**，与参考口径（国内线含税）不一致 —— **只报不改，交回 PM 裁定**（见 §6）。

---

## 5. 任务 E：`credential_store_unwritable` 真机触发 —— **达成**

| 观察项 | 实测 |
|---|---|
| 手法 | 凭证目录 `chmod 0500` **且** `chflags uchg` |
| 为什么需要 `uchg` | `internal/credential/credential.go:118` 的 `os.Chmod(dir, 0700)` 在写入**之前**先把目录权限收回 0700 ⇒ **单纯 `chmod 0500` 会被实现自我修复，根本触发不了该错误类**。`uchg` 让这一步 `chmod` 直接失败（EPERM），落盘路径才真的走不通。**这是「把目录 chmod 成不可写」这一验收手法与实现之间的落差，需 PM 裁定改手法还是改实现** |
| 对外结果 | `ok=false`、`errorType=credential_store_unwritable`、`error` = 「登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。」—— 与 PRD §3.7.3 **逐字一致** |
| 失败体形态 | **带 `data`** 且**只装 `coverage`**：`channelsQueried=[qunar_list]`、`channelsFailed` 一条（`errorType=credential_store_unwritable`、`reason`/`message` 同文案）、`channelsSucceeded=[]`、`channelsSkipped=[]`；`data` 内无 `quotes` / `priceRange` / `cheapest` 等数据字段 ✓（PRD §4.0 v1.11） |
| **C-12 旧凭证未被清空/覆盖** | **达成**：旧凭证文件的 sha256 前 16 位、权限、字节数、mtime **四项全部与基线一致** |
| 权限恢复 | 验完恢复：目录 **0700**、文件 **0600** |

---

## 6. 结论

### 6.1 已确证

1. **任务 A**：sidecar 真起**系统 Chrome 158.0.8127.89**；签名链路 7 秒跑通；stdout 71 字节 / stderr 0 字节，`JSESSIONID`/`Bella`/`pre`/`Cookie` 四类明文命中数 **0**；载荷落仓库外 0600 文件。
2. **任务 B（真机登录）**：owner 在窗口内完成登录，服务抓到含 `JSESSIONID` 与 `_gc_usr_id_*` / `_gc_s_*` 的登录态 cookie；凭证落盘目录 700 / 文件 600、**不在任何 git 仓库内**；响应**只回显指纹与过期时间**。**附带确证两条失败文案与 PRD §3.7.3 逐字一致**（`login_state_missing`、`credential_store_unwritable`），失败体均带 `data` 且只装 `coverage`。
3. **任务 D**：三渠道同跑（`qunar_lowprice` + `qunar_list` + `fliggy_domestic`）；两个免凭证渠道出**真实报价**并**按价格升序**；`priceBasis` 实测出现 `tax_included` 与 `tax_unknown` 两种、`comparable` 实测全 `false`；**账号级 QPS 限流未触发**。
4. **任务 E**：`credential_store_unwritable` **真机可触发**；文案与 PRD §3.7.3 逐字一致；失败体形态符合 PRD §4.0 v1.11；**旧凭证未被清空/覆盖（C-12）**；权限已恢复。
5. **sidecar 抓头恒空**（`lib/browser.js:63` 缺 `await`）与 **m 站列表页不发 `touchInnerList`** 两条缺陷，已实测确证，是 `qunar_list` 签名校验失败的直接原因。

### 6.2 仍未确证

1. **`qunar_list` 出真实报价并进比价**（item 23 done-means ③）—— 卡在 sidecar 签名上下文采集（§3）。
2. **完整三渠道同跑**（done-means ④ 的「三渠道」部分）—— `qunar_list` 缺报价。
3. **上游码 → `errorType` 的完整映射** —— 本轮只观测到「签名校验失败类 ⇒ `ChannelUnavailable`（class=upstream）」这一条；`code=8`（登录态失效）、`code=7` / `bstatus=10004`（风控）、`bstatus=-50`（参数）、`code=0`（有报价）均**未实测**。
4. **账号级 QPS 限流的触发形态** —— 只验证了「不触发」，**未验证触发时的错误类别与等待表现**。
5. **`fliggy_domestic` 的 `priceBasis`** —— 实测 `tax_unknown`，与参考口径不一致，原因未定位。
6. **含税口径（V2）确证** —— 未授权，本轮维持 `tax_unknown` / `comparable=false` 口径。

### 6.3 需 PM 裁定

1. **`internal/cdp/cdp.go:526` 的路径②判定**（「当前 qunar.com URL ≠ 首次观测到的 URL ⇒ 登录页走完了」）—— 三选一：① 只留路径①（会回归 item 22 第 1 期复核 P2-1 当初要修的 bug）；② 路径② 加「URL 变化须连续观测到 ≥2 次（约 2 秒）」才算数（重定向是 1 秒瞬态、人工登录是十几秒）；③ 换 `DefaultLoginURL` 到不重定向的落地页（PRD §3.7.2 第 4 步本就允许「列表页对应登录入口」）。
2. **成功判据只看 cookie 名 `JSESSIONID`** —— 实测 `passport.qunar.com` 匿名访问即带 `JSESSIONID` ⇒ 一旦走 passport 页面就可能「假成功」（拿到匿名会话）。是否要加严判据（如同时要求 `_gc_usr_id_*` 之类的登录态标志）。
3. **`scripts/qunar-bella-sidecar/lib/browser.js:63` 缺 `await`** —— 是否按 item 23 范围直接修（这是 sidecar 自身缺陷，不涉及对外契约）。
4. **sidecar 的签名上下文采集方式** —— m 站列表页用现参数不发 `touchInnerList`；页面实际落的是 `ctt_june` / `ctf_june` / `cs_june` / `quinn` 这批 june 风控 cookie。是改采集目标/参数、改用 cookie 注入，还是上游签名头已经换了一套？
5. **`fliggy_domestic` 的 `priceBasis` 实测 `tax_unknown`** —— 对外口径是否需要改，或是否属于上游口径变化。
6. **`credential.Save` 先 `chmod 0700` 导致「chmod 不可写」验收手法失效** —— 改验收手法（用 `uchg`）还是改实现。
7. **本轮偏离登记**：登录落地页经 `FLIGHT_MCP_CHROME_PATH` wrapper 替换（仓库外、零代码改动）；`reauth_channel` 用仓库外一次性 stdio 驱动调用（仓库内跑批脚本不暴露该工具）。

---

## 7. 本轮预算回填

| 项 | 实际 | 预算 |
|---|---|---|
| 模型调用数 | **41** | ≤ 60 |
| 工具调用数 | **59** | ≤ 60 |

---

## 8. 硬边界自查

- 对外**字段集 / 固定文案 / `priceBasis` / `comparable`**：一字未改（**本轮零代码改动**）。
- **PRD 版本号不动**（仍 v1.11）、skill 规格不动（仍 v1.9）、`SKILL.md` 不动。
- 未改 `internal/price` / `internal/redact` / `internal/apperr` / `internal/qunarlist`；未改任何逐字话术；未新增对外 `reason` / `errorType` 取值。
- **真实载荷不入库、不进夹具、不进报告**；仓库内未加任何真实响应样本；`node_modules` 未入库。
- 凭证只落仓库外 `~/.config/flight-mcp`（目录 700 / 文件 600）；报告内不含 cookie 明文。
- 台账 `docs/progress-log.md` **未碰**（由 PM 单独改）。
- 工作树除本轮新增的 `docs/item23-live-upstream-report.md` 外干净。
