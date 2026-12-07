# 派工：`qunar_list` 发请求侧的 Cookie 头按 host 收窄（小修，item 23）

**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `feature/qunar-list-adapter`。
**父提交**：`ca4272c`（域判定落地后的 HEAD；开工前先 `git log -1` 对齐，父提交若被推进以实际 HEAD 为准，**不要 rebase / 回退**）。

## 背景（PM 已核实，勿凭印象）

`internal/qunarlist/request.go:80` 现在是 `cookieHeader(toSignCookies(cred.Cookies))` ⇒ **凭证里的全部 cookie 都进了发往 `m.flight.qunar.com` 的 Cookie 头**，不按域收窄。上一轮真机实测的凭证里 25 条 cookie 的域横跨 `mpassport.huazhu.com` / `m.huazhu.com` / 去哪儿域区 ⇒ **外域 cookie 也被发给了上游**。真实浏览器不会这么发（cookie 按域下发），这是**同一类跨域漏洞**，与刚落地的 `285f344`（会话判定按域）同源。

另注：`ModeSignThenPost` 是 `Mode` 的**零值**（`internal/qunarlist/adapter.go:26`），仓库内**没有任何地方**把 `Mode` 设成 `ModeSidecarSearch` ⇒ **真机路径就是 Go 侧直接 POST**（`ModeSignThenPost`）⇒ 这条路径**直接决定真机轮能不能成**，必须收窄。

## 本轮只做四件事（不扩范围）

1. `internal/qunarlist/request.go` 发请求时，**Cookie 头只保留域覆盖请求 host 的 cookie**：
   - 请求 host = `m.flight.qunar.com`（与 `internal/qunarlist/envelope.go` 的 `InnerListURL` 一致；**不要另写常量**，复用已有的那个或同包内的 `listPageHost`）；
   - 判据**必须复用** `internal/credential.DomainCoversHost`（域判定唯一 owner，`285f344` 落的 `internal/credential/domain.go`）—— **不要在 `internal/qunarlist` 再写一份域判定**；
   - **域为空 ⇒ 不进 Cookie 头**（与 `scopedSignCookies` 同口径）；
   - 与 `scopedSignCookies` 的结果口径保持一致（同一个 cookie 集合该被注入浏览器、也该能进 Cookie 头）。
2. **脱敏集合必须 ⊇ 实际发送集合**：`internal/qunarlist/adapter.go:236` 的 `secrets := []string{cookieHeader(input.Cookies)}` 是日志脱敏用的。若第 1 条收窄了 Cookie 头，**请同时确认脱敏集合仍覆盖全部实际发送的 cookie 值**（宁可脱敏得更宽，也不要让任何实际发出的 cookie 值有机会进日志/错误文案/报告）。**只允许脱敏更宽，不允许更窄**。
3. **补离线用例**（桩件全假值、不含明文）：域覆盖的进 Cookie 头；域不覆盖的**不进**；空域**不进**；**任何 cookie 值都不出现在日志/错误里**。
4. 报告落 `docs/handoff-item23-cookie-header-scope-report.md`（入库）。

## 硬边界

- **不改**：对外字段集与类型、四类失败的 `errorType` 与**逐字文案**（PRD §3.7.3）、`priceBasis` / `comparable`、`priceBasis`/`comparable` 常量表、PRD / 规格 / `SKILL.md` 的版本号与正文、符号清单 §1。
- **不改**：`internal/credential/domain.go`（它是域判定 owner）、`internal/qunarlist/cookies.go` 的既有判据。
- 真实响应体**不入库、不转夹具**；**不打印任何 cookie 值 / `Bella` / `pre` 的明文或片段**（只允许 cookie 名字、域）。
- 本轮**不触网、不登录、不跑真机**。
- `gofmt -l .` / `go build ./...` / `go vet ./...` **零输出**；`go test ./... -count=1` **0 FAIL**。
- 提交：**显式路径** `git add`（**禁止 `git add -A`**），提交信息用中文，一笔提交（代码 + 用例 + 报告）。
- **回填实际模型调用数与工具调用数**（不得估算；用工具调用数上报口径）。

## 做完立刻回我一条消息

包含：① 提交 sha；② Cookie 头收窄前后的差异（改前发几条、改后发几条，用**名字**举例，**不写值**）；③ 脱敏集合是否仍 ⊇ 发送集合，怎么保证的；④ `go test` 的顶层用例数与子用例数、0 FAIL 结论；⑤ 实际调用数；⑥ 未确证项 / 偏离登记。
