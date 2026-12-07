# 派工：sidecar 采集两处修正（URL 参数名 + 会话一致性）⇒ 让 `qunar_list` 有机会出真实报价

**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `feature/qunar-list-adapter`。
**父提交**：以你开工时 `git log --oneline -1` 为准（PM 已把本派工信与台账更新提交在前面）；**不要 rebase、不要回退**。
**改动范围**：只改 `scripts/qunar-bella-sidecar/`（`lib/qunar.js` / `lib/browser.js` / 必要的协议内部字段）与 `internal/qunarlist/`（**只允许把已有的 `signInput.Cookies` 真正用起来**）。
**一律不动**：PRD / 规格 / `SKILL.md` / 台账 `docs/progress-log.md` / `internal/price` / `internal/redact` / `internal/apperr` / `internal/cdp/`（另一笔 worker 的范围）。
⇒ 对外字段集、固定文案、`priceBasis` / `comparable` 一字不改；**PRD 版本号不动**。

---

## 依据（只读探针 `ctx_b6e82d082b96` 的实测结论，报告 `docs/item23-signature-context-probe.md`，PM 已入库）

- m 站列表页 `/ncs/page/flightlist` 带 **`depCity` / `arrCity` / `goDate`**（`from` 可选，值用 body 里现成的 `from` 常量 `touch_index_search`；城市名或三字码都行）⇒ 页面**自动发出** `POST /flight/api/touchInnerList`，该请求自带 **`pre`（= `window._pt_` 前 46 字符）、`csht`（空值头）、`wps`（恒 21）与 6 位 hex 随机名 token 头**（6/6 次命中、零 UI 交互）。
- sidecar 现在拼的 `?dep=&arr=&date=` ⇒ **0 条列表请求** ⇒ 采不到头 ⇒ 上游判 `signature_failed`。
- PC 站已 302 首页、无签名 SDK ⇒ 采集目标**只能留在 m 站**。
- 签名方案**未变**：`window.Bella` 可用、`june_v` 仍 `1683616182042`、`pre` 仍来自 `_pt_[:46]`。
- `pre` 与 token 头**每次页面加载都变、不可缓存** ⇒ 必须每次现采现用，不得复用缓存。

## 要改的两处（照此实现）

### A. 采集 URL 的参数名（`lib/qunar.js` + `lib/browser.js`）

- 列表页 URL 改成 **`?depCity=…&arrCity=…&goDate=…&from=touch_index_search`**：值分别取请求 body 里已有的 `depCity` / `arrCity` / `goDate`；`from` 用 body 里现成的常量，body 没有就按 `touch_index_search` 填。
- 采集目标 = **等 `POST /flight/api/touchInnerList` 这一条请求**（现有代码按 `request.url().includes('InnerList')` 匹配，保留该判据即可，**不要改成 UI 交互**）。
- 头从这条请求取：`pre` / `csht`（**空值头要保留**）/ `wps` / 那个 6 位 hex 随机名 token 头 ⇒ `pickHeaders` 的白名单要覆盖这四类（**只加白名单项，不改 `pickHeaders` 的既有语义**）。
- `allHeaders()` **必须 await**：这一条另一笔 worker 已改过（先存 promise、抓头窗口结束后再 await）⇒ 你**核对**它已被正确修掉，**不要重复改、也不要回退它**。

### B. 会话一致性（采集会话 = 发请求会话）

现状：`lib/browser.js` 用 `browser.newContext()` 起**全新匿名** context，而 Go 侧 `internal/qunarlist/request.go` 用**凭证文件里的登录 cookie** 发请求 ⇒ 算签名 / 采头的会话与发请求的会话**不同源**。

**修法**：在打开列表页**之前**，把 `signInput.Cookies`（`internal/qunarlist/envelope.go:52` **已有该字段**，只是没被用）通过 `context.addCookies(...)` 注入到同一个 context，再打开列表页。

- 注入的 cookie 值**只在内存里流转**：不得打印、不得落盘、不得进日志、不得进报告（只允许 `sha256[:8]` 指纹与 cookie 名字）。
- 注入的 cookie 必须落在**去哪儿域**（`flight.qunar.com` / `m.flight.qunar.com` / `.qunar.com` 之类）——**按 `internal/credential` 里既有的域判定逻辑来，不要自己另立一套**。
- 若 sidecar 的 stdio 协议当前**没有传 cookie** ⇒ 在**协议内部**加上（sidecar ↔ Go 的内部协议，**不是对外 MCP 契约**），Go 侧把 `signInput.Cookies` 带上。
- 若凭证里没有可用 cookie ⇒ 按现有逻辑**如实失败**，不要造一个空会话硬跑。

## 测试要求（离线可跑，**本轮不触网**）

- `cd scripts/qunar-bella-sidecar && npm run selftest` **11/11 仍 ok**（新增针对 URL 拼装的断言也算 ok，**但不许删改既有断言**）。
- `go build ./...` / `go vet ./...` / `gofmt -l .` **零输出**；`go test ./... -count=1` **0 FAIL**。
- 补一条 Go 侧用例：**cookie 注入发生在打开列表页之前**，且注入的 cookie 集合来自 `signInput.Cookies`（用桩件断言调用顺序与内容，**桩件里不含明文**）。

## 硬边界

- **本轮不触网、不 POST 价格接口、不跑真实上游比价**（真机验证由 PM 另派一轮）。
- **绝不打印 cookie / Bella / `pre` 的明文或片段**；只允许 `sha256[:8]` 指纹、cookie 名字与头名。
- 提交用**显式路径 `git add`**，禁 `git add -A`；只提自己改的文件。
- **台账 `docs/progress-log.md` 不要碰**（PM 单独改）。

## 两项未确证项（**不要猜、也不要自行下结论**）

① 「跨会话采集的头 + 外部 cookie」是否真被上游拒 —— 本轮按上面 B 修（成本低、无副作用），**是否真被拒留给下一轮真机验证**；
② `wps` 恒为 21 是否影响上游接受 —— **未实测**，留给下一轮真机验证（在真发一次请求的结果里看）。

把这两项原样写进报告的「未确证」段。

## 报告

新文件 `docs/handoff-item23-sidecar-params-fix-report.md`（入库）：改了什么 / 为什么 / 测试结果 / **实际模型调用数与工具调用数**（预算 ≤40 模型调用 / ≤60 工具调用）/ 未做事项 / 上述两项未确证项。
