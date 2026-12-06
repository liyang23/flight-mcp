# qunar_list 直连 + CDP 登录 —— 动手前缺口盘点（只读）

> 盘点日期 2026-12-06，分支 `liyang_wangwu/sandperch`。依据：PRD v1.9（`docs/spec/prd-flight-mcp.md`）、skill 规格 v1.6、`reference/channel-facts.yaml`。
> 本轮**只读**：未改任何实现代码，唯一新增文件是本文。

## 0. 一句话结论

离「首批三渠道全跑通」还差 **三块独立工程量 + 一项 owner 必须本人做的动作**：
① CDP 登录取凭证链路（Go 侧 **0 行**实现）；② Bella 签名 sidecar（仓库内 **0 行**，Node/Playwright）；③ `qunar_list` 适配器与上游错误映射（**0 行**）；
外加 **owner 必须本人完成一次去哪儿登录**（滑块 + 短信验证码，任何自动化都绕不过）。
另有 **3 处 PRD / 仓库不一致**需 owner 裁定或记录（§4.2）。

---

## 1. `reauth_channel`（PRD §4.8 / §3.7）

| # | 现状证据（文件:行号） | 缺什么 | 依赖 owner | 风险 |
|---|---|---|---|---|
| 1.1 | `internal/mcpserver/tools.go:1197-1207`：handler 只做 channel 白名单校验，随后恒返回 `errorType:"Internal"` +「尚未实现：CDP 登录取凭证流程在 Step 7 落地」 | CDP 全流程：起独立 profile 浏览器（端口只绑 `127.0.0.1`）→ 开去哪儿登录页 → 等人工登录 → 抓 `.qunar.com` cookie（须含 `JSESSIONID`）→ 落盘 0600 | owner 本人登录一次 | 工具对外描述（`tools.go:243`）已承诺「落盘到仓库外的 0600 文件」，与实际行为不符；skill 会据此误判「已登录」 |
| 1.2 | `tools.go:186-190` 已定义 `expires_at` / `timeout_sec`；handler **一个都没读** | `expires_at` 默认 +24h；`timeout_sec` 默认 300s 且超时 → `login_abandoned` | 否 | 入参被静默忽略，skill 传的过期时间不生效 |
| 1.3 | `internal/mcpserver/types.go:542-551`：`ReauthData` 五字段与 PRD §4.8 返回结构**逐字一致** | ——（**已有**） | 否 | —— |
| 1.4 | `internal/apperr/apperr.go:297,299,301,303`：四条 CDP errorType 映射已存在，但**没有任何代码能产生它们** | 四个失败分支（`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`）各自的判定、文案（照抄 §3.7.3） | 否 | 当前恒 `Internal`；PRD 未定义「未实现」态该用哪个 errorType |
| 1.5 | `internal/credential/types.go`：**只有类型**——全文件仅 2 个函数（`HasSession`/`Expired`），`Store` 无任何方法；`RequiredFileMode`/`RequiredDirMode`（L24-27）零引用 | 凭证**只读加载器 + 落盘器 + 权限校验（C-11）+ 指纹计算** | 否 | C-11「宽于 0600（含目录宽于 0700）一律拒绝加载并提示 `chmod`」无实现 |
| 1.6 | `internal/config/config.go:119` `CredentialPathFor` **零调用方**；`internal/mcpserver/tools.go:1098-1100`：健康检查对 B 类渠道恒 `credential_present=false` | 凭证读取打通后回填 present / fingerprint / expiresAt（PRD §4.7） | 否 | §4.7 的凭证状态目前是「恒未登录」占位 |
| 1.7 | PRD §3.7.3 说四条失败「进 `coverage.channelsFailed[]`」，PRD §4.0（v1.9 ④）又说 `reauth_channel` 失败体**不带 `data`** | 口径裁定 | **需 owner 裁定** | skill 侧按 §6.4 抄文案时不知该读哪个字段 |

---

## 2. `qunar_list` 适配器

| # | 现状证据（文件:行号） | 缺什么 | 依赖 owner | 风险 |
|---|---|---|---|---|
| 2.1 | `internal/channel/qunar/qunar.go:118`：`ID()` 返回 `qunar_lowprice`；整个包只有 `suggest` + `getAsyncPrice` 两条链路（`price.go` 是低价库解析） | **整个 `qunar_list` 适配器**：请求构造、cookie 注入、响应解析、归一化到明细级 `price.Quote` | 否 | —— |
| 2.2 | `internal/channelset/channelset.go:55-70`：`New()` 只登记 fliggy + qunar 低价；`qunar_list` 永不入注册表（`registry.go:55-56,98` 有常量与 `AuthClassCredential`，但无适配器） | 把 `qunar_list` 登记进注册表 | 否 | —— |
| 2.3 | `reference/channel-facts.yaml:566-600`：上游 = `POST https://m.flight.qunar.com/flight/api/touchInnerList`；body 需 `depCity/arrCity/goDate/Bella/pre…`；header 需 `Cookie`（含 `JSESSIONID`）+ `pre` + `wps` + `csht` + 随机 token 头 | 请求构造 + 头部采集 | 否 | —— |
| 2.4 | `yaml:710-711` `go_port.recommendation: sidecar`；仓库 `scripts/` **无 qunar sidecar**；参考实现是 Python（`reference/python/qunar_flight/qunar_session.py`，`_build_body` L328 算 Bella） | **Node/Playwright sidecar**（`Bella` 的 `enhanceBase/nonSecure/buildBParam` 是自研加密，`envHash` 依赖浏览器环境）+ Go↔sidecar stdio 协议 | **owner 拍板 sidecar 形态** | 最大工作量块；yaml 明示「纯 Go 复现无成功先例」 |
| 2.5 | `yaml:680-691` 上游错误映射已定义（`code=0/8/7/-1`、`bstatus.code=10004/1999/-50`）；`internal/httpx/errors.go:73,103,167` 已有「登录页 HTML → reauth」判定 | 把上游码映射到 `errorType`：`code=8`→`CredentialExpired`、`code=7`/10004→`ChallengeRequired`、`-1`/1999→`ChannelUnavailable`（内部 `signature_failed`）、`-50`→`ChannelUnavailable` | 否 | **风控优先**：`code=7`/10004 不得落到 `CredentialExpired`；`-1` 是签名失败，**不得**当「无数据」 |
| 2.6 | `internal/httpx/client.go:270-278` 支持任意 header（技术上能塞 `Cookie`） | 但纯 HTTP 缺 Bella → 必然 `code=-1` | 否 | `yaml:694-696` 实测：`code=8` 是「签名已通过、仅缺登录态」——纯 HTTP 重放不是可用路径 |

**复用分界（`qunar_lowprice` → `qunar_list`）**

- **可复用**：`internal/httpx`（重试/退避/并发闸门/JSONP）、`internal/apperr` 分类、`internal/redact`（脱敏 + `sha256[:8]` 指纹）、`internal/price` 归一化与口径（`price.Quote`）、`internal/coverage` 四集合、`internal/config` 凭证路径与 profile/端口配置、`internal/geo` 机场码解析。
- **必须新写**：Bella 签名 sidecar、CDP 登录抓取、凭证落盘/加载（1.5）、`qunar_list` 请求构造与响应解析、上游码 → `errorType` 映射、注册表登记。
- **注意**：`httpx` 的限流与并发闸门语义按「A 类免凭证渠道」设定，`qunar_list` 走 sidecar 后**不复用**其出站路径，只复用错误分类与归一化。

---

## 3. 凭证面边界

| # | 现状证据 | 缺什么 | 依赖 owner | 风险 |
|---|---|---|---|---|
| 3.1 | PRD §3.7 口径 = `~/.config/flight-mcp/credentials.json`（目录 `700` / 文件 `600`，仓库外）；`internal/config/config.go:63-76` 默认值一致（另含 `chrome-profile` 子目录、CDP 端口 `9222`） | 落盘与加载实现（见 1.5） | 否 | —— |
| 3.2 | 仓库外归档 `/Users/liyang129/code/flight-mcp-archive/`（`700`）：`rs-credential-face-2026-12-06/fliggy-flight/.cache/cookies.json` 6915 B、sha256 `29bf9a5b`（**真实明文 cookie**）；`qn_profile-2026-12-05` 与 `qn_profile2-2026-12-05` 两个 Chrome 持久化 profile（含去哪儿登录态，各 11M）；`fzcap-2026-12-05` 飞猪 x5 现场 | 把可用登录态/profile 落到 `~/.config/flight-mcp/`（复制时**必须**保持 0700/0600） | owner 决定：复用归档 profile 还是重新 CDP 登录 | 归档含明文凭证，**禁止**复制进仓库或测试夹具（夹具一律用假值） |
| 3.3 | 仓库内 `docs/qunar-login-session.md`（8842 B、sha256 `57558ab2`）中 `JSESSIONID=` 的取值 = **3 字节、单一重复字符** ⇒ **占位假值**（与归档同名文件同值同指纹 `ab5df625`）；`docs/qunar-flight-feasibility.md` 无该串 | —— | 否 | 归档 README 声称 qunar 文档含「明文 JSESSIONID」，实测为占位值 ⇒ **README 描述不准**（本轮只记录不修） |
| 3.4 | `.gitignore` 已含 `credentials/`、`.env*`、`cookie.txt`、`cookies.txt`、`chrome_cookies.json`、`ck_raw.json`、`ck.db`、`*.cookies.json`、`chrome_prof/`、`qn_profile*/`、`profile/`、`profiles/`、`out/`、`captures/`、`*.har` | PRD C-2 要求的 `*.cookie` **未收录** | 否 | C-2 字面口径不齐（本轮未改 `.gitignore`） |
| 3.5 | `git status` 干净；`git ls-files` 无任何凭证文件 | —— | 否 | —— |
| 3.6 | 仓库内 `scripts/fliggy-intl-playwright/chrome_cookie_dump.py` 能导出**明文** cookie 文件（工具，非凭证文件） | 明确其默认落盘路径在仓库外 | 否 | 落地时若默认输出进仓库目录，会直接破 C-2 |

---

## 4. 实施分期建议（3 期）

### 第 1 期｜凭证层 + `reauth_channel` 落地（不含 Bella 签名）

**做什么**：`internal/credential` 补只读加载器 + 落盘器（0600/0700 校验、`sha256[:8]` 指纹、C-12 失败不覆盖旧凭证）；CDP 登录流程（独立 profile、`127.0.0.1` 绑端口、抓 cookie、落盘、用完即删 profile）；四类失败分支 + 逐字文案；`expires_at`/`timeout_sec` 生效；健康检查回填凭证状态。

**验收命令**
```sh
go build ./... && go test ./internal/credential/... ./internal/mcpserver/...
# C-11：chmod 600 可加载；chmod 644 → 拒绝加载且提示含 "chmod"
# 端到端（需 owner 配合）：
FLIGHT_MCP_LIVE=1 go run ./cmd/flightmcp   # 人工完成一次登录后断言：
stat -f '%Lp' ~/.config/flight-mcp/credentials.json   # 期望 600；目录 700
```

**done-means（可直接抄进 item）**
1. `reauth_channel(channel="qunar_list")` 能拉起浏览器、人工登录后成功落盘；返回体严格为 `ReauthData` 五字段，`credentialFingerprint` 为 8 位 hex。
2. 四类失败可区分，`errorType` 与文案与 PRD §3.7.3 **逐字一致**；失败体不带 `data`（PRD §4.0 v1.9 ④）。
3. stdout/stderr/日志/MCP 返回 JSON 中**不含** cookie 明文或片段（C-3 / C-4）；CDP 端口只监听 `127.0.0.1`（C-9）；profile 在仓库外且用完即删（C-10）。
4. 已有有效凭证时，任何失败分支都不清空、不覆盖旧凭证与 `expiresAt`（C-12）；文件权限宽于 0600 时拒绝加载并提示含 `chmod`（C-11）。
5. `expires_at` 不传时按 +24h 记录；`timeout_sec` 超时 → `login_abandoned`。

### 第 2 期｜Bella sidecar + `qunar_list` 适配器

**做什么**：Node/Playwright sidecar（stdio JSON-RPC：算签名 / 取 cookie / 发列表请求，**不打印** `Cookie`/`Bella`/`pre` 全文）；Go 侧新增 `qunar_list` 适配器（请求构造 → 注入 cookie 与 token 头 → 解析 → 归一化明细级 `Quote`）；上游码 → `errorType` 映射；注册表登记。

**验收命令**
```sh
go test ./internal/channel/qunar/...        # 离线夹具：录制一次上游响应做 fixture
node <sidecar 目录>/test/*.test.js           # sidecar 单测
FLIGHT_MCP_LIVE=1 go run ./cmd/flightmcp     # 活体验收（需 owner 配合）
```

**done-means**
1. 离线夹具下 `qunar_list` 能解析出明细级 `Quote`（航班号 / 时刻 / 航站楼 / 机型 / 舱位），解析不依赖真实上游。
2. 错误映射：`code=8`→`CredentialExpired`；`code=7`/`10004`→`ChallengeRequired`；`-1`/`1999`→`ChannelUnavailable`（**不得**当无数据）；`-50`→`ChannelUnavailable`；sidecar 未就绪 / 超时 20s → `ChannelUnavailable`，该渠道跳过、整体 `ok=true`。
3. sidecar 不打印 `Cookie`/`Bella`/`pre` 全文；Go 侧日志只出现指纹与「已配置/未配置」。
4. 已有凭证时 `qunar_list` 进 `coverage.channelsQueried`；无凭证时进 `channelsSkipped`（`reason=no_credential`）而非 `channelsFailed`。

### 第 3 期｜口径确证 + 三渠道全跑通验收

**做什么**：跑通首批三渠道；确证 `qunar_list` 的含税口径（PRD §5.5 / `yaml:857` 的 `priceBasis` / `comparable` / `verified` 回填口径）。

**验收命令**
```sh
go test ./... && FLIGHT_MCP_LIVE=1 <一次 search_flights_multi_source> # 三渠道同跑
```

**done-means**
1. 一次 `search_flights_multi_source` 的 coverage 同时覆盖 `qunar_lowprice` + `qunar_list` + `fliggy_domestic`。
2. `qunar_list` 的 `priceBasis` 完成确证（或明示维持 `tax_unknown`），`comparable` 与之一致；未确证前**不得**宣称「登录态更便宜」。
3. 凭证失效时 `qunar_list` 缺席 + 提示「本次比价未包含去哪儿列表渠道」，整体 `ok=true`；重登后 skill 重试一次即恢复参与。
4. `qunar_list` 的 `Quote.note` 与 `qunar_lowprice` 的口径提示区分清楚（PRD §3.6.2）。

---

## 5. 需要 owner 做的动作清单

1. **一次性人工登录（不可自动化）**：本机 Chrome 打开 `https://flight.qunar.com/`（或列表页 `https://m.flight.qunar.com/ncs/page/flightlist`），用**你的**账号完成「手机号 + 滑块 + 短信验证码」。服务只取 cookie，**不代填、不代解滑块、不读短信**（PRD §3.7.2 第 5 步）。
   - 备选：归档 `/Users/liyang129/code/flight-mcp-archive/qn_profile-2026-12-05`（或 `qn_profile2-2026-12-05`）里已有去哪儿登录态的 Chrome profile，可直接作为 CDP 流程的**输入 profile**——需你确认其登录态是否仍有效。
2. **CDP 端口**：不需要你手动开。第 1 期的服务会自己起 Chrome 并绑 `127.0.0.1:<FLIGHT_MCP_CDP_DEBUG_PORT>`（默认 9222）。**需要你确认**：本机有 Chrome/Chromium；9222 被占用时的顺延上限（PRD 未规定）由你裁定。
3. **凭证落盘目录**：默认 `~/.config/flight-mcp/`（服务建 0700，文件 0600）。要换位置设 `FLIGHT_MCP_CREDENTIAL_DIR` / `FLIGHT_MCP_QUNAR_CREDENTIALS_PATH`（**只放路径**，绝不放 cookie 明文）。
4. **账号与额度**：登录账号需具备去哪儿列表接口可用权限；PRD 标注该接口疑有**账号级 QPS 限流**（未验证）——第 2 期实测若限流，需你确认可用账号与频率上限。
5. **两处口径裁定**：① `reauth_channel` 失败体的 `data`/`coverage` 口径（PRD §3.7.3 vs §4.0 v1.9 ④）；② `.gitignore` 是否按 C-2 补 `*.cookie`（本轮未改）。
6. **sidecar 形态拍板**：Node/Playwright（复用现成生态与归档脚本）还是移植 Python 参考实现——直接决定第 2 期工作量与是否引入 Node 依赖。
7. **不要做**：不要把归档里的 cookie / profile 复制进仓库或测试夹具；测试侧一律用假值（与既有约束一致）。

---

## 6. 本轮未改动任何实现代码

- 只读范围：`internal/**`、`docs/spec/**`（PRD / skill 规格）、`README.md`、`docs/progress-log.md`、`reference/**` —— **均未改动**。
- 唯一新增文件：`docs/qunar-list-cdp-gap.md`（按显式路径单独提交，`git add docs/qunar-list-cdp-gap.md`）。
- 未触网：没有请求去哪儿上游、没有开浏览器、没有跑 `scripts/smoke-live.sh`。
- 未读取或打印任何真实 cookie / session 明文：只报**存在性、字节长度、sha256 前 8 位指纹**。
- 发现的不一致**只记录未修**：§1.7（PRD §3.7.3 vs §4.0 口径）、§3.3（归档 README 描述与实测不符）、§3.4（`.gitignore` 缺 `*.cookie`）。
