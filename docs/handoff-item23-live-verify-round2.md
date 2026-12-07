# 派工：真机验证第二轮（`qunar_list` 出真实报价 + 登录流修复复验）

**工作树**：`/Users/liyang129/orca/workspaces/flight-mcp/sandperch`，分支 `feature/qunar-list-adapter`。
**父提交**：以你开工时 `git log --oneline -1` 为准（PM 已把本派工信与台账更新提交在前面）；**不要 rebase、不要回退**。
**这是真机轮**：会真触网上游（去哪儿 / 飞猪）、会起浏览器（Playwright + 系统 Chrome）。边界见「硬边界」。

---

## 上下文（别重挖，直接用）

- 上一轮真机轮（`docs/item23-live-upstream-report.md`，提交 `81e81ce`）：owner 登录成功（65 秒）、三渠道同跑拿到 **30 条报价按价格升序**、但 **`qunar_list` 0 条**（`errorType=ChannelUnavailable` / class=upstream / 「上游签名校验失败（signature_failed）」）⇒ done-means ③ 未达成。
- 根因已定位并修完（`70aa859`）：① 列表页 URL 参数名必须是 `depCity` / `arrCity` / `goDate`（旧的 `dep`/`arr`/`date` 页面不发列表请求 ⇒ 采不到签名头）；② **采集会话必须与发请求会话同源**（凭证 cookie 注入同一个 browser context，注入发生在打开列表页之前）。
- 登录流两处缺陷已修（`649977c`）：默认落地页 2 秒误判 `login_state_missing` 已修（基线连续 ≥2 次才记 + 与基线差异连续 ≥2 次才算）；成功判据加严为「有 `JSESSIONID` 且（曾观测到登录页 或 有 `_gc_usr_id_*` / `_gc_s_*`）」。
- owner 的凭证**仍有效**（上一轮登录所得，+24h，落 `~/.config/flight-mcp/credentials.json`，目录 0700 / 文件 0600）。

---

## 任务

### A（核心）`qunar_list` 出真实报价

用**现有有效凭证**，**不需要重新登录**。跑批命令（照上一轮同一钉死的路由，便于对照）：

```
FLIGHT_MCP_LIVE_AUTHORIZED=1 scripts/mcp-batch.sh --authorize-live --json \
  --dep 北京 --arr 杭州 --date 2027-01-06 \
  --channels qunar_lowprice,qunar_list,fliggy_domestic
```

期望：`qunar_list` **报价条数 > 0**。
**若仍失败**：记上游原始 `code` / `errorType` / `class` / `channelsSkipped`（**只记这些汇总字段，不要贴原始响应体**），失败也**照实记**，不要粉饰。

### B 首批三渠道同跑验收

从同一次运行的输出里核对并逐项记下：`data.quotes` 条数、**是否按 `totalPrice` 升序**、`cheapest` / `cheapestAny` 指向、`partial`、`note`、`coverage.channelsSkipped` 内容、**`priceBasis` 仍为 `tax_unknown`**、**`comparable` 仍为 false**（含税口径 V2 未授权，**本轮不得改口径**）、账号级 QPS 限流是否触发。

### C 上游码 → `errorType` 映射实测

上一轮 `code=8 / 7 / 10004 / -50 / 0` 都未实测。本轮把**实际拿到的** `code` 值逐个记下来（只记 code 与最终判定结果，**不转成夹具、不入库**）。

### D 五项未确证，逐项给结论

① 「跨会话采集的头 + 外部 cookie」是否真被上游拒；② `wps` 恒为 21 是否影响上游接受；③ 注入 cookie 后，页面自己那条列表请求是否**真的带上** `pre` / `csht` / `wps` / 6 位 hex token 头（真浏览器里看，**只记头名与「有 / 无」**）；④ `csht` 空值头在真实 `allHeaders()` 里会不会被浏览器丢掉；⑤ 注入 cookie 后上游返回码分布会不会从匿名态变成登录态。

A / B 的实测结果多半能回答其中几项；**本轮回答不了的，如实写「未确证」+ 原因，不要猜、不要下结论**。

### E 登录流修复的真机复验（**需要 owner 配合一次**，放在最后做）

目的：验证修好的 `waitLogin` 在**默认落地页**下不再 2 秒误判 `login_state_missing`。

**隔离凭证**（**绝对不要动** owner 现有的 `~/.config/flight-mcp/credentials.json`）：

```
export FLIGHT_MCP_CREDENTIAL_DIR=/tmp/fm-live-round2/cred          # 目录 0700
export FLIGHT_MCP_CHROME_PROFILE_DIR=/tmp/fm-live-round2/profile   # 0700
export FLIGHT_MCP_STATE_DIR=/tmp/fm-live-round2/state
```

- 用**仓库外一次性 stdio 驱动**调 `reauth_channel`（照 `scripts/mcp-batch.sh` 同款 stdio 帧形态自己写，**不改仓库任何文件**；仓库内脚本的白名单不暴露 `reauth_channel`）。
- **这次不要用落地页 wrapper**（**不要设** `FLIGHT_MCP_CHROME_PATH`）⇒ 用**默认落地页** `https://flight.qunar.com/`。
- owner 需要在弹出的 Chrome 窗口里登录一次（手机号 + 滑块 + 短信；服务不代填、不代解滑块、不读短信、不记录账号密码）。
- **成功** ⇒ 记：耗时秒数、**是否再出现「2 秒误判」**、新凭证落 `/tmp/fm-live-round2/cred/credentials.json`（0700 目录 / 0600 文件，**只回显 `sha256[:8]` 指纹 + 过期时间**）。
- **5 分钟无活动超时**（`internal/cdp` 的人工登录无活动超时）⇒ **不要无限等**：如实记「owner 未在窗口内完成登录，本项待 owner 配合」，继续其它任务。
- 验完把 `/tmp/fm-live-round2` 整个删掉（或明确登记保留），**绝不进仓库**。

---

## 硬边界

- 每渠道**≤2 次**尝试；遇**风控 / 验证码 / 滑块 / 封控**立刻停并如实报。
- **绝不打印** cookie / `Bella` / `pre` 的明文或片段；只允许 `sha256[:8]` 指纹、cookie **名字**、头**名字**。
- **真实响应体不入库、不转夹具**；报告只写条数、价格区间、字段名、code 值等汇总。
- 提交只提**报告文件**（显式路径 `git add`，禁 `git add -A`）。
- **不改** PRD / 规格 / `SKILL.md` / 台账 `docs/progress-log.md` / `internal/price` / `internal/redact` / `internal/apperr`；**不新建分支、不合并、不碰 `main`**。
- **不改代码**：若发现必须改代码才能继续，**停下来报告**，由 PM 决定（不要自己动手改）。

## 报告

新文件 `docs/item23-live-verify-round2-report.md`（入库）：A–E 逐项结论、**未达成项**、偏离登记、**实际模型调用数与工具调用数**（预算 ≤50 模型调用 / ≤90 工具调用）。
