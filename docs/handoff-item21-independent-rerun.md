# 派工 spec：item 21 独立复跑（全量 0 红 + L4 golden 对规格 v1.7）

> 背景：owner 2026-12-06 拍板「首批收敛为只做国内线」。实施两笔已入库：
> `c945c8e`（首批口径收敛：默认渠道移出 `fliggy_intl_calendar`；PRD **v1.10** / 规格 **v1.7** / 用例集 **v4.24**）+ `bc60916`（PM 复核打回的补改：`check_channel_health` 的 `supportedChannels` 去掉 `fliggy_intl_calendar`，改进 `deferredChannels`）。
> **本轮 = 独立复跑，不改口径、只验证。** 复跑对象 = HEAD（`bc60916`）。

## 一、干净检出 + 全量复跑（主任务）

方法照旧例：`git archive <sha> | tar -x -C /tmp/fm-item21` 取**干净检出**（**不 checkout、不 stash、不动共享工作树**）。

```sh
cd /tmp/fm-item21
go build ./... ; go vet ./... ; gofmt -l .
go test ./... -count=1
```

- build / vet / gofmt 三条**必须零输出**；
- `go test ./...` 必须 **exit 0、0 FAIL、0 SKIP**；报**包数 / 顶层 PASS / 子用例 PASS** 三个数（按 `bc60916` 的提交说明，顶层应为 **311**、子用例 **154**；若不一致**如实报差异**，**不要改代码去凑**）；
- **失败分类**：四类（代码坏了 / 渠道风控拦了 / 疑似渠道改版 parse / 实现未就绪）逐条说明。本轮**全离线不触网**；若出现非代码类的红，如实报并停下回报。

## 二、首批口径回归（本轮重点，**不能只看测试绿**）

在干净检出上**人工核对**，每条给**行号证据**：

1. `internal/mcpserver/tools.go` 的 `check_channel_health`：`supportedChannels` = **qunar_lowprice / qunar_list / fliggy_domestic** 三个；`deferredChannels` = **fliggy_intl_calendar / fliggy_intl_detail** 两条且**各带原因**；显式点名延后渠道时 `supportedChannels` 取「点名的 ∩ 首批」。
2. `internal/channelset` 的 `defaultChannels` **不含** `fliggy_intl_calendar`；`channelid.FliggyIntlCalendar` 常量与注册表条目**仍在**。
3. `internal/price/basis.go` 里 `fliggy_intl_calendar` 条目的 `kind` / `priceBasis` / `comparable` / `note` **四个固定值与文案一字未改**（用 `git diff` 对照改前版本作证）。
4. **固定文案 / `priceBasis` / `comparable` 全局未变**：`git diff 7906d68..HEAD -- internal/price/ docs/fliggy-price-basis.md` 只应有注释类改动；PRD §3.2 固定文案表一字未动。
5. **对外文档不再声称首批支持国际日期级比价**：在 `docs/spec/prd-flight-mcp.md`、`docs/spec/skill-flight-price-planner.md`、`skills/flight-price-planner/SKILL.md`、`README.md`、`reference/**` 里检索 `fliggy_intl_calendar` / 国际日历 / 国际线，**逐处列出语境**。出现在「首批 / 默认 / 已验证可用」这类**声称语境**里的 = **缺陷**，列出来（**不要自行改文案**）。

## 三、L4 golden 复跑（基准换**规格 v1.7**）

方法照 `docs/l4-golden-report-v1.6.md`（逐字比对、逐条判定、三档判定），基准换成**规格 v1.7**：

- 比对对象：`skills/flight-price-planner/SKILL.md`（实现物）↔ `docs/spec/skill-flight-price-planner.md`（**v1.7 = 基准**）；
- 五节：**§3.1 / §3.3 / §6 / §7.1 / §8**；判定总数与上一轮一致（**36 条**），便于对比；
- **用户可见输出层必须逐字一致才算过**：§3.3 note 列、§6 话术、§7.1 行为表、§8 两个 golden 块。出处标注 / 注解 / 标题层的差异**单独列出**，不得与输出层差异混算；
- 产出新报告 `docs/l4-golden-report-v1.7.md`：只写结论 + 差异清单（每条给「SKILL.md 行号 → 规格行号 → 差异摘要」），**不贴整段正文**。

## 四、指针三处互相对得上（**只核对，不改**）

PRD **v1.10** / skill 规格 **v1.7** / 用例集 **v4.24**：

- PRD 头部版本号 = v1.10；规格头部版本号 = v1.7；
- 用例集 `/Users/liyang129/.orca/bots/bot-6/flight-mcp-test-cases.md`（**测试侧 bot-6 家目录、仓库外**）头部指针应已切 PRD v1.10 / 规格 v1.7、版本 v4.24 —— **只读核对，有差异写进报告，不代改**；
- 三处**互相引用**的指针要能对上（PRD ↔ 规格 ↔ SKILL.md 的版本号与出处标注）。

## 五、纪律（硬要求）

- **不改口径**：`priceBasis` 维持 `tax_unknown`、`comparable` 维持 `false`；`internal/price/basis.go` 常量表与 `docs/fliggy-price-basis.md`「## 结论」段**一行不动**。
- **不改** `docs/spec/**`、PRD、`internal/**` 实现、`reference/**`、`docs/progress-log.md` —— 发现不一致**回报 PM**，不自行改。
- 本轮**除新增 L4 报告外不写任何文件**；提交用**显式路径**（`git add -A` / `git add .` 一律不用），commit message 注明「item 21 独立复跑 L4 报告 v1.7」。
- `Read` 带 `offset`/`limit`；`grep -n -m 20`；看 diff 用 `git show --stat`；**不整篇读长文件进上下文**。
- **不触网、不读真实凭证、不跑 `scripts/smoke-live.sh`**。

## 六、预算与回报

- **【预算】≤60 次模型调用，输出 ≤1500 字**；上下文 >90k 或轮次 >60 ⇒ **停下来回报**，不自行扩范围。
- **回一行结论即可**：复跑数字（包数 / 顶层 PASS / 子用例 PASS）+ L4 判定统计（一致 / 不一致 / 未找到 各几条）+ 第二节逐条通过或不通过 + 指针三处是否对得上。
