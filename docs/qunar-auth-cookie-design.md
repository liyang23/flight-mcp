# 鉴权渠道接入设计：cookie 注入 · Bella 签名 · 凭证生命周期

设计时间：2026-12-05
状态：设计稿（Phase 2 Go 版 MCP 服务的输入）
触发：owner 决定 —— **需要鉴权的接口，最终用户可以配合提供 cookie**；这类渠道纳入首版可行性评估。
配套材料：
- `docs/qunar-flight-feasibility.md` —— Bella 签名链路、篡改实验、响应码语义
- `docs/qunar-login-session.md` —— 登录态获取路径（C1/C2/C3 三条路线）
- `scripts/x5/*.js` —— 从归档迁移来的 Playwright 路线（cookie 注入 + 页面上下文发请求）

---

## 零、给 owner 的四条结论

| # | 事项 | 结论 |
|---|---|---|
| ① | cookie 注入路径 | Go 只做**编排与凭证搬运**；真正的注入在 Node sidecar 里，用归档既有的 `ctx.addCookies()` 路线；**cookie、请求头、Bella 签名必须在同一个浏览器上下文、同一次导航里产出** |
| ② | 凭证生命周期 | 只在内存；**不入库、不进日志、不落盘进仓库**；落盘仅当用户显式配置仓库外的凭证文件（目录 0700 / 文件 0600） |
| ③ | 失效与风控分类 | 按上游响应码分流成 5 类错误，其中只有一类需要用户**重新提供 cookie**；文案必须让用户知道该做什么 |
| ④ | Bella + 用户 cookie | 用户 cookie 只补「登录态」，不补「风控上下文」；签名仍由 sidecar 的浏览器上下文算，Go 不复现加密 |
| ⑤ | 凭证交付形式 | 推荐 **环境变量只放文件路径 + 仓库外 0600 凭证文件**；MCP 工具参数仅作默认关闭的临时覆盖（理由见第七章） |

**首版可行性结论（变化点）**：去哪儿「登录态列表接口」从「因需人工登录而排除」改为
**「有条件纳入」**——条件是用户能提供一份有效 cookie。渠道适配器在无凭证时应把该渠道标为
`skipped(no_credential)`，而不是让整次比价失败。

---

## 一、范围

### 纳入首版

| 渠道 | 接口 | 鉴权形态 | 用户要做什么 |
|---|---|---|---|
| 去哪儿 · 登录态列表 | `POST https://m.flight.qunar.com/flight/api/touchInnerList` | Bella 签名 + 登录 cookie（`JSESSIONID` 等） | 提供一份该域的 cookie |
| 去哪儿 · 低价 | `POST /lowFlightInterface/api/getAsyncPrice` | 无 | 无 |
| 飞猪 · 国内 | `scripts/x5/` 已验证路线 | 风控上下文 cookie（x5），非账号登录态 | 无（沿用既有环境变量路径） |

### 仍不纳入

- **人工登录本身**（手机号 + 拖滑块 + 短信验证码）。owner 的决定是「用户给 cookie」，
  不是「服务替用户登录」。所以：cookie 失效时，提示用户重新提供，而不是自动拉起浏览器等人工。
- 下单 / 支付 / 占座 —— 全程只读。

---

## 二、总体架构：Go 编排 + Node sidecar

```
                     ┌──────────────────────────── Go MCP 服务 ────────────────────────────┐
                     │                                                                    │
  MCP 客户端 ──JSON-RPC──►│  渠道适配器层（插件式）                                          │
                     │      ├─ qunar.lowprice     纯 HTTP，无鉴权                            │
                     │      ├─ qunar.list         需鉴权 ─┐                                │
                     │      └─ fliggy.*           需浏览器上下文 ─┐                          │
                     │                                          │                          │
                     │  CredentialStore（内存，不落盘）──►│        │                          │
                     │  Redactor（日志脱敏）           │        │                          │
                     └───────────────────────────────────┼────────┼──────────────────────────┘
                                                         │        │  stdio JSON-RPC（子进程托管）
                                                         ▼        ▼
                                            ┌──────────────────────────────────┐
                                            │  Node sidecar（Playwright）        │
                                            │  ① ctx.addCookies(用户 cookie)      │
                                            │  ② 导航列表页 → 抓 pre/token 头     │
                                            │  ③ page.evaluate(window.Bella(body))│
                                            │  ④ 同 context 内带 cookie 发请求    │
                                            └──────────────────────────────────┘
```

**为什么不在 Go 里复现 Bella**：`enhanceBase` / `nonSecure` / `buildBParam` 是去哪儿风控 SDK
（`qlogj.js`，591KB）里的自研加密模块，`envHash` 又依赖 `piccolo` 会话标识与 `shirley` 指纹哈希。
纯 Go 复现没有成功先例，而「浏览器上下文」这一层我们本来就需要（x5 路线已经证明浏览器挑战在
Go 里代价过高）。**Bella 与 x5 共用同一个 sidecar**，只是入口方法不同。

sidecar 进程由 Go 托管（子进程，stdio JSON-RPC），**不走网络栈**，凭证不出本机进程边界。

---

## 三、① cookie 注入路径

### 3.1 端到端链路

```
用户（浏览器插件/手工导出 cookie）
  → 写文件 ~/.config/flight-mcp/qunar.cookies.json（不在仓库内）
  → Go 启动时读取 → 解析归一化 → 只留内存
  → 用户调用 MCP 工具 search_flights_multi_source（去哪儿渠道）
  → Go 从 CredentialStore 取凭证 → 通过 sidecar RPC 的 params 传给 Node
  → Node: ctx.addCookies(...) → 导航 → window.Bella(body) → fetch
  → Node 只回传结果与错误分类，**不回传 cookie**
```

### 3.2 Go 侧取 cookie 的入口（三选一，优先级从高到低）

| 入口 | 形式 | 说明 |
|---|---|---|
| 本地凭证文件 | `FLIGHT_MCP_CREDENTIAL_DIR`（目录）或 `FLIGHT_MCP_QUNAR_COOKIE_FILE`（单文件）指向**仓库外**路径 | **默认路径**，推荐 |
| 环境变量 | 只放**路径**，不放 cookie 值本身 | 便于容器/CI 注入路径 |
| MCP 工具参数 | `qunar_login_cookie(cookie_string)` | **默认关闭**，需 `FLIGHT_MCP_ALLOW_TOOL_CREDENTIAL=1` 才生效；仅内存，见第七章 |

### 3.3 凭证归一化（Go 侧，一次性）

用户给的 cookie 有好几种常见形态，Go 统一解析成 Playwright 能吃的结构：

```go
type CookiePair struct {
    Name    string
    Value   string
    Domain  string // 去哪儿默认 ".qunar.com"
    Path    string // 默认 "/"
    Secure  bool   // https 站点一律 true
    HTTPOnly bool
    Expires int64  // 可选
}
```

支持的输入形态：

1. **`Cookie:` 请求头字符串** —— `JSESSIONID=xxx; QN48=yyy; ...`
2. **Netscape `cookies.txt`** —— 浏览器扩展导出常见格式
3. **JSON 导出** —— `{".qunar.com": {"JSESSIONID": "xxx"}}`，与归档里 `chrome_cookies.json`
   同构（`scripts/x5/intl_headers.js` 已按这个形状解析）

只给 name/value 时，Go 补默认 domain `.qunar.com`、path `/`、secure `true`。
**解析失败或缺 `JSESSIONID` 时不报错**，标记为 `ErrCredentialMissing`，该渠道跳过。

### 3.4 Go ↔ sidecar 协议（草案）

请求（stdio JSON-RPC，凭证只出现在这一个方向）：

```json
{"jsonrpc":"2.0","id":7,"method":"qunar.list","params":{
  "depCity":"北京","arrCity":"杭州","goDate":"2026-12-20",
  "credential":{"cookies":[
    {"name":"JSESSIONID","value":"<redacted>","domain":".qunar.com","path":"/","secure":true}
  ]},
  "timeoutMs":30000}}
```

成功：

```json
{"jsonrpc":"2.0","id":7,"result":{
  "ok":true,"code":0,"flights":[...],
  "cookieFingerprint":"a1b2c3d4"}}
```

失败：

```json
{"jsonrpc":"2.0","id":7,"error":{
  "code":"CREDENTIAL_INVALID","message":"去哪儿登录态已失效",
  "retryable":false,"userAction":"reprovide_cookie"}}
```

`cookieFingerprint` = `sha256(cookie串)[:8]`，用于在日志/状态里确认「用的是哪一份 cookie」，
**不含秘密**。sidecar 侧禁止打印 `params.credential`、请求头 `Cookie`、以及 `Bella`/`pre` 全文
（归档里的脚本是抓包用途，会打印请求头与 cookie 名，落地时必须删掉这些输出）。

### 3.5 sidecar 内部：一次调用原子完成四步

对应 `docs/qunar-login-session.md` 的 C3 路线（浏览器作为签名 oracle），只是把「cookie 从
持久化 profile 读」换成「从用户给的 cookie 注入」：

```
① ctx.addCookies(cookies)                    // 用户 cookie 注入（.qunar.com）
② page.goto(列表页)                          // 产生 pre / csht / wps / 随机 token 头
③ page.evaluate(() => window.Bella(body))    // 同一 context 内算签名
④ page.evaluate(fetch(url, {credentials:'include'})) 或 stdlib 带 Cookie 发请求
```

**为什么必须①②③④在同一个 context、同一次导航里**：`envHash` 里含 `piccolo` 会话标识与
`shirley` 指纹哈希，`pre` 来自 `window._pt_`（前 46 字符），签名服务端会按 body 重算比对。
把「取 cookie」「算签名」「发请求」拆成三次独立调用，会出现签名与 cookie/请求头来自不同
上下文或不同导航的情况，服务端表现为 `code=-1`（掩盖成「没有查询到符合条件的航班」）。
所以 sidecar 的对外粒度是**「查一次航线」**，不是「取 cookie / 取签名 / 发请求」。

---

## 四、② 凭证生命周期

### 4.1 三条硬规则

1. **不入库** —— 不进任何数据库、不进缓存系统、不进 item/文档/附件。
2. **不进日志** —— Go 侧 `Redactor` + sidecar 侧禁打，全链路生效（第五章表）。
3. **不落盘进仓库** —— `.gitignore` 已覆盖 `*.cookies.json`、`credentials/`、`out/`、`profile/`
   等；另加一条 CI 检查：仓库内出现 `JSESSIONID=` / `Cookie:` 字样的文件直接失败。

### 4.2 内存持有模型

```go
// CredentialStore 只在内存中存在，进程退出即消失
type CredentialStore struct {
    mu    sync.RWMutex
    items map[string]*Credential // key = channel
}

type Credential struct {
    Channel     string
    Cookies     []CookiePair
    Fingerprint string    // sha256[:8]
    LoadedAt    time.Time
    ExpiresAt   time.Time // 用户给的 expires 缺失时留空
}
```

- 进程退出即丢失；重启后需重新读文件（文件是唯一的持久化载体，且在仓库外）。
- 工具参数方式注入的凭证，**只活到本次进程**，不写文件。
- 提供 `flight-mcp auth status`（或对应 MCP 工具）报告每个渠道「有没有凭证、指纹是多少、
  上次判活结果是什么」，不输出 cookie 值。

### 4.3 落盘策略（仅在用户显式配置时）

| 项 | 约定 |
|---|---|
| 目录 | `~/.config/flight-mcp/`（`0700`），或 `FLIGHT_MCP_CREDENTIAL_DIR` 指定的目录 |
| 文件 | `qunar.cookies.json`（`0600`） |
| 启动校验 | 文件权限比 `0600` 更宽 → **拒绝加载**，提示 `chmod 600 <path>` |
| 谁写 | **用户自己写**。服务只读，不代写、不自动落盘 |
| 版本控制 | 目录在仓库外；`.gitignore` 兜底 `credentials/`、`*.cookies.json`、`cookie.txt` |

**服务永不主动落盘 cookie**——包括工具参数方式。落盘只有一种情形：用户自己把 cookie 写进
仓库外的文件。

### 4.4 日志脱敏策略

| 字段 / 位置 | 处理方式 | 例子 |
|---|---|---|
| `Cookie` / `Set-Cookie` / `Authorization` 请求/响应头 | 整体替换 | `<redacted>` |
| cookie 值（任何形态：头、JSON、body） | 只留名字 + 长度 + 指纹 | `JSESSIONID=<redacted len=64> fp=a1b2c3d4` |
| `Bella` 签名 | 截断 | `Bella=9f2a1c88…(len=128)` |
| `pre` 头 | 截断 | `pre=7d1e0a93…(len=46)` |
| `piccolo` / `shirley`（envMap 值） | 截断 + 长度 | `piccolo=3063##a1b2c3…(len=29)` |
| URL query 中的 `token`/`key`/`sig`/`Bella`/`pre`/`cookie` | 整键替换 | `?token=<redacted>&depCity=PEK` |
| 响应体 | **先脱敏再截断**，默认 2KB | `…(truncated, total=15231B)` |
| HTML 登录页 | 只留长度 + 脱敏后前 200 字符 | `login page html (1204B): <!DOCTYPE html>…` |
| 凭证文件路径 | 保留（路径不含秘密） | `~/.config/flight-mcp/qunar.cookies.json` |

指纹算法统一为 `sha256(凭证原文)[:8]`，只在 Go 侧算一次并随请求上下文传递，sidecar 只回传它。

### 4.5 明确不做的事

- 不把 cookie 写进任何 error message / panic / crash dump；
- 不把 cookie 放进 MCP 工具的返回值（工具只回指纹与状态）；
- 不把 cookie 放进 item 评论、附件、聊天消息；
- 不在 sidecar 的 stdout 上打印 `params`（JSON-RPC 走 stdout 时要保证只有协议帧）。

---

## 五、③ cookie 失效与风控的错误分类

上游响应码语义见 `docs/qunar-flight-feasibility.md`。Go 侧统一成 5 类可判定的错误：

| 上游信号 | Go 错误类型 | 可重试 | 需要用户做什么 | 面向用户的话术（示例） |
|---|---|---|---|---|
| `code=0` + `ret=true` | — | — | — | 正常返回 |
| `code=8`；或响应是登录页 HTML | `ErrCredentialInvalid` | 否 | **重新提供 cookie** | 「去哪儿登录态已失效，请重新提供 cookie（`flight-mcp auth qunar import`）」 |
| `code=7`；`bstatus.code=10004`；页面出现滑块/验证码 | `ErrHumanChallenge` | 否 | 人工过一次验证（该渠道本轮不可用） | 「去哪儿触发了滑块验证，cookie 无法绕过，请在浏览器里人工过一次再重试」 |
| `code=-1` / `bstatus.code=1999` | `ErrSignatureInvalid` | 是（换会话重试） | **不用换 cookie** | 「签名校验失败，正在重试（这是服务端内部问题，不需要你换 cookie）」 |
| `bstatus.code=-50` | `ErrUpstreamParamInvalid` | 否 | 无 | 「上游网关参数校验失败」 |
| 飞猪 x5：响应不是 `jsonp` 开头 / 出现 captcha / punish | `ErrRiskControl` | 否 | 人工验证或稍后再试 | 「飞猪风控拦截，需要人工验证或稍后再试」 |
| 网络超时 / 5xx | `ErrUpstreamUnavailable` | 是 | 无 | 「上游暂时不可用，稍后重试」 |

判定优先级：**先判 `code=8` / 登录页 HTML，再判 `code=7`/验证码，最后才判 `code=-1`**。
把 `code=-1` 误报成「cookie 失效」是最伤的：会让用户反复换 cookie，而真实原因是签名/上下文问题。

### 判活（会话有效性）

- 权威判据是**服务端 `code=0`**，不是页面渲染特征（未登录时页面也会渲染价格日历）。
- 一次成功查询后缓存判活结果 5 分钟，避免每次调用都打一次服务端。
- `flight-mcp auth status` 展示：渠道、是否有凭证、指纹、上次判活时间与结果（不展示 cookie）。

---

## 六、④ Bella 签名与用户 cookie 如何结合

### 6.1 职责切分

| 能力 | 由谁提供 | 说明 |
|---|---|---|
| 登录态 | **用户给的 cookie** | `JSESSIONID` 等，服务不负责获取 |
| 风控上下文（`piccolo` / `shirley` / `pre` / `Bella`） | **sidecar 的浏览器上下文** | 服务自己产生，不需要用户提供 |
| 加密算法 | sidecar 里的 `window.Bella` | Go 不复现 |

即：**用户 cookie 只补「你是谁」，sidecar 浏览器补「你像不像一个真浏览器」**。

### 6.2 一致性三要素

同一次 sidecar 调用内必须满足：

1. **同一 browser context**：注入的 cookie、页面产生的头、算出的签名来自同一个 context；
2. **同一次导航**：`pre` 来自当次列表页导航的 `window._pt_`；
3. **同一 body**：服务端按 body 重算并比对签名，改 body 字段即 `code=-1`。

### 6.3 用户最少要给什么

- 必需：`JSESSIONID`（登录态载体，服务端在成功响应时下发）。
- 建议：该域**全部** cookie（`QN48`、`ctt_june`、`cs_june`、`quinn` 等随请求校验）。
- 稳妥做法：让用户用浏览器扩展导出该域全部 cookie（JSON 或 `cookies.txt`），由 Go 归一化。
- 实测 `JSESSIONID` 有效期约**数十分钟到数小时** —— 所以「重新提供」是常态路径，
  错误提示必须把这个说清楚，别让用户以为服务坏了。

### 6.4 复用归档里的 Playwright 路线（只读参考，不复用其中的凭证）

| 归档文件（已迁移到 `scripts/x5/`） | 复用方式 |
|---|---|
| `intl_headers.js` | `ctx.addCookies()` 注入范式 + 环境变量取路径的做法（`FZ_COOKIE_FILE`） |
| `fliggy_intl_session.js` | `createSession(cookieJsonPath)` 的会话工厂 + 页面上下文内 `fetch(..., {credentials:'include'})` 发请求 |
| `persist_test.js` | `launchPersistentContext` + `addInitScript` 抹掉 `navigator.webdriver` |
| `qunar_session.py`（`reference/python/`） | 去哪儿侧的完整四步（导航抓头 → 读 cookie → `window.Bella` → 发请求），逐行翻译成 sidecar 的 JS 即可 |

**注意**：归档目录 `flight-mcp-archive/fzcap-2026-12-05/` 里有明文 cookie（`cookie.txt`、
`chrome_cookies.json`、`ck.db`），**只作脚本参考，绝不作为运行时的凭证来源**，也不得进入仓库。

### 6.5 环境指纹不需要复现用户浏览器

`envHash` 里的 `referer` / `title` / `keywords` / `description` / `host` / `scriptSrc` 由
sidecar 自己导航的页面产生，天然自洽；`piccolo` 会话标识与 `shirley` 指纹哈希由风控 SDK 在
**这个** context 里生成。**不需要**复现用户本地浏览器的 UA、屏幕、字体等指纹 —— 服务端只校验
签名的自洽性，不校验「是不是同一个设备」。

---

## 七、⑤ 凭证交付形式：推荐与理由

### 7.1 三个选项对比

| 维度 | A. 环境变量 / 本地凭证文件（**推荐**） | B. MCP 工具参数 | C. 两者都支持，env 优先 |
|---|---|---|---|
| 泄露面 | 只在用户自己的机器上，文件 0600 | **进对话记录**：LLM 上下文、Orca item 评论、客户端日志全都有 | 同 A + B 的风险 |
| 进程可见性 | 路径可见（无秘密）；cookie 值只在服务内存 | 明文进 RPC 参数，出现在 sidecar 侧所有 argv/日志风险位 | 同 B |
| 轮换 | 用户改文件 + 重启/重载，天然手动、可审计 | 每次重新贴，容易贴到错地方 | 同 A + B |
| 调试 | 需要动文件 | 最方便 | 最方便 |
| 与既有约定一致 | ✅ 归档迁移后已用 `FZ_COOKIE_FILE` / `FZ_PROFILE_DIR` 这套「只给路径」的做法 | ❌ 仓库里没有先例 | — |

### 7.2 推荐

**A（环境变量只放文件路径 + 仓库外 0600 凭证文件）作为唯一默认路径。**

理由：
1. **凭证不进对话记录**是硬约束。B 会让 cookie 出现在 LLM 上下文与聊天历史里，一旦泄漏，
   补救成本远高于「用户多点一次文件」的成本。
2. **环境变量放 cookie 值本身也不理想**：会进 shell history、CI 日志、进程环境（`/proc/<pid>/environ`
   同用户可读）、子进程继承与 crash dump。放**路径**则不携带秘密。
3. **文件形态符合凭证的语义**：用户自己管理、自己查看、自己删除；权限可校验（0700/0600），
   泄漏面可控；也是仓库里已经形成的做法（`FZ_COOKIE_FILE` 注释里已经写明「凭证不入库，
   必须指向仓库外的本地文件」）。
4. **对 MCP 客户端无额外要求**：文件路径对 MCP 宿主是普通环境变量。

### 7.3 落地规则

```
# 1) 目录与文件（用户自己创建）
mkdir -p ~/.config/flight-mcp && chmod 700 ~/.config/flight-mcp
# 2) 用户把 cookie 写进文件
vim ~/.config/flight-mcp/qunar.cookies.json    # chmod 600
# 3) 告诉服务去哪儿读
export FLIGHT_MCP_CREDENTIAL_DIR=~/.config/flight-mcp
```

- 服务启动时读 `FLIGHT_MCP_CREDENTIAL_DIR`（目录）下的 `*.cookies.json`，
  或 `FLIGHT_MCP_QUNAR_COOKIE_FILE`（单文件路径）。
- 权限校验：文件 mode 必须 ≤ 0600、目录 ≤ 0700，否则**拒绝加载**并明确提示 chmod。
- 支持 `SIGHUP`/显式 reload 重新读取（轮换 cookie 不必重启服务）。

### 7.4 如果 owner 选 B（工具参数）

也能实现，但要按下面收紧，否则等于把 cookie 写进对话历史：

- 必须显式开启：`FLIGHT_MCP_ALLOW_TOOL_CREDENTIAL=1`，默认关闭；
- 工具入参标注为 `secret`，客户端若支持 secret 标注则必须用；
- 服务端对入参做日志抑制（连长度都不打，只留指纹）；
- 工具返回值不回显入参；
- 仅内存，进程退出即失效；
- 与 A 并存时，A 优先，B 只作临时覆盖（覆盖只在本次请求内有效，不写文件）。

---

## 八、落地清单（Phase 2 任务项）

- [ ] Go 侧：`CredentialStore`（内存）+ `CookiePair` 归一化（头串 / cookies.txt / JSON 三种输入）
- [ ] Go 侧：`Redactor` 脱敏器，覆盖第四章表格全部字段，接入 HTTP 出入站、sidecar RPC、错误包装
- [ ] Go 侧：凭证文件加载（路径来自环境变量）+ 权限校验 + 拒绝宽权限
- [ ] Go 侧：`ErrCredentialInvalid` / `ErrHumanChallenge` / `ErrSignatureInvalid` /
      `ErrRiskControl` / `ErrUpstreamUnavailable` 五类错误与映射（第五章表）
- [ ] Go 侧：渠道适配器在无凭证时返回 `skipped(no_credential)`，不中断聚合
- [ ] Go 侧：`auth status` 工具（渠道 / 有无凭证 / 指纹 / 上次判活）
- [ ] Node sidecar：stdio JSON-RPC 服务，`qunar.list` 方法实现第三章四步（注入→导航→签名→请求）
- [ ] Node sidecar：禁打 `params.credential`、请求头 `Cookie`、`Bella`/`pre` 全文
- [ ] Node sidecar：错误映射到第五章的 5 类 code
- [ ] CI：仓库内出现 cookie 特征串的检查；`.gitignore` 补 `*.cookies.json` / `credentials/`
- [ ] 文档：README 加「鉴权渠道配置」小节（凭证从哪来、怎么放、失效了怎么办）

## 九、验证清单（Phase 2 冒烟要证明什么）

1. 用一份**有效** cookie 走通 `qunar.list` → 返回 `code=0` 与完整航班列表；
2. 用一份**无效** cookie → 明确落到 `ErrCredentialInvalid`，提示重新提供，**不**误报成签名失败；
3. 签名上下文一致性：同一次调用内 cookie/头/签名来自同一 context，服务端不回 `code=-1`；
4. 日志审查：全链路日志、sidecar stdout 里搜 `JSESSIONID` 与 cookie 值 → **零命中**；
5. 权限校验：把凭证文件 `chmod 644` → 服务拒绝加载并提示 chmod；
6. 进程重启后凭证不在内存（需重新读文件），仓库 `git status` 干净；
7. 无凭证调用：去哪儿列表渠道标 `skipped(no_credential)`，其余渠道照常返回并按价格升序。
