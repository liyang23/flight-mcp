# 派工 spec：第 1 期 —— 凭证层 + `reauth_channel` 落地（不含 Bella 签名、不含 `qunar_list` 适配器）

> 缺口盘点见 `docs/qunar-list-cdp-gap.md`（`b45e965`）。本轮 = **第 1 期**。
> **不含** Bella 签名 sidecar（等 owner 拍板形态）、**不含** `qunar_list` 适配器（第 2 期）。
> 本轮**不触网、不启动真浏览器、不做人工登录** —— 端到端人工登录留给 owner 配合的那一轮。

## 0. PM 已裁定（照此实现，**不要再问**）

① **工具级失败体口径服从 PRD §4.0 v1.9**：`reauth_channel` 的四类失败 = **工具级**失败 ⇒ `ok=false`、失败体**带 `data`**、`data` 里**只装 `coverage`**（`InvalidArgument` 不带 data —— 沿用 v1.9 ④，**不为本条另立例外**）。**比价场景**里同一批失败仍是**渠道级**失败（`ok=true`、进 `coverage.channelsFailed[]`）—— 两条**不要混**。
② **PRD §3.7.3 末段的 `coverage.notes[]` 是错引用**：`coverage` 只有 `channelsQueried` / `channelsSucceeded` / `channelsSkipped` / `channelsFailed` 四集合 + `allChannelsUnavailable`，**没有 `notes` 字段**（见 `internal/coverage/coverage.go:124`）⇒ 改为「失败渠道进 `coverage.channelsFailed[]`，**原因写在该条目的 `reason` 字段**」。
③ **四类失败的用户可见文案以 PRD §3.7.3 逐字为准**（§7.1 矩阵行是摘要、其文案与 §3.7.3 不一致）⇒ 把 PRD §7.1 那四行的文案改成与 §3.7.3 **逐字一致**。
④ 上面 ②③ 两处 PRD 回写 = **补齐 / 澄清**，PRD 版本号**仍 v1.10 不动**（v1.10 变更记录已记该裁定）。**§3.2 固定文案表、`priceBasis`、`comparable`、首批渠道集合一律一字不改**。

## 1. 做什么

1. **凭证层**（`internal/credential`）：补**只读加载器 + 落盘器** —— 目录 `0700` / 文件 `0600` 校验、`sha256[:8]` 指纹、**C-11**（权限宽于 0600 ⇒ 拒绝加载，提示含 `chmod`）、**C-12**（任何失败分支**不得清空 / 覆盖**已有凭证与 `expiresAt`）、`expires_at` 默认 **+24h**。
2. **CDP 登录流程**：服务自己起 Chrome（**独立临时 profile，在仓库外，用完即删**）、CDP 端口**只绑 `127.0.0.1`**（默认 9222；被占用时顺延，**上限 10 个端口**，超了报 `browser_unavailable`）、等待人工登录 → 抓含 `JSESSIONID` 的 cookie → 落盘 → 关浏览器删 profile。**本轮用假 CDP 服务做单测**，不真开浏览器。
3. **四类失败分支可区分**：`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`，errorType 与文案照 PRD §3.7.3 **逐字**。
4. **`timeout_sec` / `expires_at` 生效**：默认 5 分钟无活动判放弃（PRD §3.7.3）。
5. **健康检查回填凭证状态**：`check_channel_health` 对 `qunar_list` 如实报（按 `internal/credential` 的**真实**状态，不臆造）。
6. **`.gitignore` 补 `*.cookie`**（C-2 要求；当前只有 `cookie.txt` / `cookies.txt` / `*.cookies.json`）。

## 2. 硬约束（红线）

- **C-3 / C-4**：stdout / stderr / 日志 / MCP 返回 JSON 里**不得出现 cookie 明文或其片段**；只允许指纹（sha256 前 8 位）。
- **C-9**：CDP 端口**只监听 `127.0.0.1`**。
- **C-10**：临时 profile 在**仓库外**、**用完即删**。
- **不得**把归档里的 cookie / profile 复制进仓库或测试夹具；**测试一律用假值**。
- **不触网**（不真请求去哪儿上游）；**不启动真浏览器**；不跑 `scripts/smoke-live.sh`。
- **不改**：skill 规格 `docs/spec/skill-flight-price-planner.md`、SKILL.md、`reference/**`、用例集（测试侧文件）、首批渠道集合（`qunar_list` **已在**首批集合内，本期只是补实现）。

## 3. 验收

```sh
go build ./... && go vet ./... && gofmt -l .    # 三条零输出
go test ./... -count=1                          # 0 FAIL
go test ./internal/credential/... ./internal/mcpserver/...   # 重点包
```

新增用例必须覆盖：C-11（chmod 600 可加载 / chmod 644 拒绝且提示含 `chmod`）、C-12（失败分支不覆盖旧凭证）、四类失败各自 errorType + 文案逐字、失败体带 `data` 且只装 `coverage`、`expires_at` 默认 +24h、超时 → `login_abandoned`、`.gitignore` 覆盖 `*.cookie`。

## 4. 纪律

- 提交用**显式路径**（**禁止 `git add -A` / `git add .`**）。
- `Read` 带 `offset`/`limit`；`grep -n -m 20`；看 diff 用 `git show --stat`；**不整篇读长文件进上下文**。
- **【预算】≤60 次模型调用，输出 ≤1500 字**；上下文 >90k 或轮次 >60 ⇒ **停下来回报**，不自行扩范围。
- 交付物落库后给 **sha 列表 + 一行结论**（含 §0 ②③ 两处 PRD 回写改在哪几行）。
