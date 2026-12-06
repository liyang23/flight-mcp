# PM 阶段交接 · 第四批收口（2026-12-06）

> 新会话（换会话后）从这里起步。本文件只写指针，不复述背景。
> 配套：`docs/handoff-pm-phase3.md`（第三批）、`docs/handoff-template.md`（派工/交接模板）、`docs/progress-log.md`（台账，权威）、`docs/spec/prd-flight-mcp.md`（PRD v1.9，契约权威）。

## 一、当前基线

- repo：`/Users/liyang129/code/flight-mcp`（**无远端**，commit 留本地、不开 PR、不依赖 CI —— owner 拍板第 ④ 条）。
- 台账关键节：§6.12（第四批诊断 + 修复验收）、**§6.13（PM 增量补记）**、§8（token 纪律，10 条）。
- 契约权威：PRD v1.9；边界清单 v3.1；用例集 v4.21（老大-测试）。

## 二、本批已完成（三件事）

1. **飞猪 parse 根因确证 + 修复验收通过**（台账 §6.12 第 7/8/9 条 + §6.13 第 1 条）
   - 根因：上游 `data.flight[].stop` 是**数字**，`rawFlight.Stop` 声明 string ⇒ 整包反序列化失败 ⇒ `search.go:259` 误报「data 字段不是对象」。
   - 附带修掉 buildPrice 层级（真实在**航班顶层**，代码从 cabin 读 ⇒ 静默丢字段）与回归网失效（yaml + 两份夹具把 stop 写成 string）。
   - PM 已独立复核五项验收（未采信 worker 自证）：yaml `:375`→number、两份夹具 stop 为数字、新自造夹具标 `"synthetic": true`、契约用例 `TestContract_FliggyStopAcceptsNumberAndBuildPriceAtFlightTop`、`buildPriceOf` 顶层优先/cabin 兜底、`amountOf` 走 `rawText`。
   - **对外口径一字未动**（PRD / 边界清单 / `internal/price` / 出参 DTO / detail 文案）。
2. **PM 补齐两条尾巴**（PM commit `2a3522b` + `228bd7e`）
   - 尾巴① buildPrice 层级行：`docs/fliggy-domestic-feasibility.md` 响应示例 + `reference/channel-facts.yaml` fields 行，均改为「航班顶层」；研发在干净 clone 带该改动复跑 `internal/channel` + `internal/price` + `internal/suggest` 全绿。
   - 尾巴② `Stops` 无「未知」表示位：**首版不改，入 backlog**。触发条件已写进台账 §6.13 第 2 条（出现 stop 缺失的真实样本，或 owner/产品要求对外区分「解析不出」与「真的是 0」⇒ 才动 PRD 版本号 + golden 重出）。现状注释已写明「解析不出与真的是 0 对外不可分辨」。
3. **守门第 3 步通过**（老大-测试回执）：基线 `3114069` 上 `go test ./... -count=1` **11 包 ok / 0 FAIL**，顶层 PASS 299、子用例 PASS 154；断言按 PRD 澄清①（被整体预算掐断的渠道进 `channelsFailed` + `channelsQueried`）；用例集 v4.21、边界清单 v3.1 零差异；包级数 suggest 62 / mcpserver 36。

## 三、进行中 / 未销账

- **item 1 下一步已派工**：Go 版服务的「跑批命令 + 可复现冒烟脚本」—— dispatch `ctx_86472d8d9f3d`，**本轮只交付命令与 `--dry-run` 路径、零真实请求**；真实触网必须 owner 在 item 15 授权后才允许。spec 正文见 `docs/handoff-template.md` 同级目录下的约定格式（关键硬边界：不动 `internal/`、`cmd/`，不改 PRD/边界清单/出参 DTO/台账，归档真实响应正文不得入库、不得进夹具，提交用显式路径禁 `git add -A`）。
- **item 15（Needs you，等 owner 拍三问）**
  1. 修复后是否授权**跑一次真实上游冒烟**（一次请求同时验收 49 条解析修复 + 排除 HTML 壳/x5 风控页路径）—— 建议**授权**。
  2. 是否扩授权 V2（含税可比价）—— 建议**暂不授权**（V1 需飞猪真实样本才做得成）。
  3. 首版飞猪报价大面积缺失怎么处置 —— 建议**首版照发**，coverage 如实上报。
  - 未销账的未验证项：**U1/U2/U5/U8/U9**（清单在 `docs/unverified-items.md`，编号 ≠ 测试 TC-*）；真实冒烟授权后由研发跑并回填。
- **item 2**（skill）仍 Waiting：SKILL.md 已定稿、§0 指针已改（`f3e4c44`）；等 item 1 聚合层出参落地后开 L4 golden 比对。
- **item 1 ③**：新项目跑通后回 resource-share 删旧物料与旧分支。

## 四、硬边界（全程有效，别破）

- 归档目录 `/Users/liyang129/code/flight-mcp-archive/` 含飞猪 x5 现场与去哪儿登录态 profile、**含明文凭证 ⇒ 禁止入库**；原件 `/private/tmp/fzcap`、`qn_profile*` 会被系统清理；owner 已确认那批凭证失效或用不上，不轮换。
- 夹具必须**自造**；归档那两份真实响应正文**不得入库、不得进夹具**。
- **owner 授权前不打真实上游**（本轮与修复 worker 都零网络）。
- 同一工作区两个执行者（迁移 worker 与研发）：**提交一律用显式路径，禁止 `git add -A`**，各自只提自己的文件。
- **先不建 GitHub 远端**：commit 留本地、不开 PR、不依赖 CI。
- 未经 owner 明确要求：**不合并、不批准、不请求改动**；不绕过登录/权限提示索取凭证、不替 owner 保管 token。

## 五、token 纪律（台账 §8，10 条，权威版在 `docs/progress-log.md`）

- 每轮 1 封信、回信 ≤200 字、**不跑全量测试**、命令收窄（`grep -m` / `Read` 带区间 / inbox 只 `--limit 3`）。
- **长信在三方链路会被计费 5–6 次** ⇒ 派工信 ≤200 字，长内容落文件、只给指针。
- 跨文件对照表必须让 worker **按实际调用点复核后**再引用（我先前凭印象列调用点被研发更正过一次 —— 教训已入记忆）。
- 换会话授权已在（owner 2026-12-06 原话「确认实施」）⇒ 上下文超线就主动 `orca bot new-chat`，不要等。

## 六、下一会话起步动作

1. 读本文件 + 台账 §6.12/§6.13/§8；`orca bot work list` 看 worker 进度；`orca bot item list` 看 item 状态。
2. **先看 item 15 有没有被 owner 答**；若已答真实冒烟授权 ⇒ 给研发派「跑一次真实上游冒烟 + 回填 U1/U2/U5/U8/U9」的工（并明确：只跑一次、不做批量、凭证不外传）。
3. 跑批脚本 worker（`ctx_86472d8d9f3d`）回来后：PM 独立复核（`bash -n` / `--dry-run` 零出网 / `--help` 输出），再更新 item 1。
4. 收口前还差：真实冒烟销账 U 清单 → 聚合层出参落地 → item 2 的 L4 golden → item 1 ③ 清理 resource-share。
