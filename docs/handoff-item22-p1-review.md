# 第 1 期独立复核：凭证层 + reauth_channel（item 22）

【背景】第 1 期实施 worker 已交付 commit `ac6038b`（分支 `liyang_wangwu/feature-qunar-list-cdp`，原工作树 `/Users/liyang129/orca/workspaces/flight-mcp/sandperch`）。改动含 `internal/cdp/{cdp.go,cdp_test.go,ws.go}`、`internal/credential/{credential.go,types.go,credential_test.go}`、`internal/mcpserver/{reauth.go,reauth_internal_test.go}`、`internal/mcpserver/testdata/golden_tool_schemas.json`（新增）、`.gitignore`、`docs/spec/prd-flight-mcp.md`（+8 行）。

**你是独立复核方：只读、只测、不改实现。发现缺陷只报不改。**

## 一、复核方式（干净检出，不碰工作树）

```
cd /tmp && rm -rf fm-p1-review && mkdir fm-p1-review && cd fm-p1-review
git -C /Users/liyang129/code/flight-mcp archive ac6038b | tar -x
go build ./... && go vet ./... && gofmt -l .    # 期望：零输出
go test ./... -count=1                           # 期望：0 FAIL
```

- **不触网、不开浏览器、不做人工登录、不跑全量 e2e。**
- 测试数字**原样贴回**（顶层 PASS 数 / 子用例 PASS 数 / FAIL 数），不许改代码去凑。
- 命令收窄：`git show --stat` 而非整份 diff；`grep -n -m 20`；`Read` 带区间；上面的测试**只跑一次**。

## 二、五项验收（逐条给「过 / 不过」，不过写 文件:行号 + 现象 + 与哪条冲突）

**① reauth_channel 行为与语义（PRD §4.8 / §3.7.3 / §4.0）**
- 返回结构：只回显**指纹与过期时间**，**不接受 cookie 入参**；
- 四类失败分支可区分：`browser_unavailable` / `login_abandoned` / `login_state_missing` / `credential_store_unwritable`；
- `errorType` 与**文案与 PRD §3.7.3 逐字一致**（逐字比对，不一致即缺陷）；
- 失败体按 **§4.0 v1.9**：带 `data` 且只装 `coverage`；
- 任何失败分支**不清空、不覆盖旧凭证**（C-12）。

**② 凭证面不入库**
- 凭证落**仓库外**：文件 0600、目录 0700；只留 `sha256[:8]` 指纹；
- 日志与返回**不含明文片段**；
- `.gitignore` 覆盖 `*.cookie`。

**③ 对外字段集 / 固定文案 / priceBasis / comparable 一字未改**
- 重点核 `internal/price/basis.go` 与 `internal/mcpserver/tools.go` 的固定文案常量表；
- PRD 只允许是**已裁定的澄清回写**（`coverage.notes[]` 错引用回写）；**PRD 版本号必须仍是 v1.10**（动了就是缺陷）。

**④ 新增 `internal/mcpserver/testdata/golden_tool_schemas.json`**
- 是否与实际工具出参一致；**不得改变对外 schema**（尤其 `reauth_channel` 失败体是否与 §4.0 一致）。

**⑤ skill 引导链路与服务端行为一致（只核对，不改 SKILL.md）**
- SKILL.md §7.2 / SP-15 的引导步骤（拉起浏览器 → 用户登录 → 抓 cookie 存本地）与 `internal/mcpserver/reauth.go` 的实际行为是否对得上；不一致只报。

## 三、报告格式（≤400 字）

1. 五条验收逐条：过 / 不过（不过写 文件:行号 + 现象）；
2. 测试数字**原样贴**（顶层 PASS / 子用例 PASS / FAIL）；
3. **实际模型调用数 / 工具调用数**（台账 §8.8 第五刀第 3 条，**必填**，用于下轮压窄预算）；
4. 结论一行：**可验收** / **需打回**（需打回就列出必须修的点，按优先级排序）。

【预算】≤60 次模型调用，输出 ≤1200 字；超了先停下来回报，不要自行扩范围。
