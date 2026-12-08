# item 22 + item 23 独立复跑报告（域判定修复）

- 报告日期：2026-12-07
- 性质：**只读独立复跑**。本轮除本报告文件外，未修改任何文件、未提交、未触网、未登录。
- 复跑对象：`285f344`（fix: 会话判定按域走通）+ `ca4272c`（docs: 成功判据按域澄清 v1.11 → v1.12）

## 0. 复跑环境

| 项 | 值 |
|---|---|
| 干净检出路径 | `/tmp/fm-rerun-i2223` |
| 检出方式 | `git clone /Users/liyang129/orca/workspaces/flight-mcp/sandperch /tmp/fm-rerun-i2223` → `git checkout ca4272c` |
| HEAD sha | `ca4272c`（存在，无需回退找同名提交） |
| 检出时 HEAD 链 | `ca4272c` ← `285f344` ← `b9e79d4` ← `9390351` ← … |
| Go 工具链 | 与仓库 `go.mod` 一致（`go build` / `go vet` / `go test` 均零输出通过） |

**未在 `sandperch` 工作树内运行任何命令**（该处有其他 worker 在写）。`git clone` 的源目录只被读取。

## 1. 四条命令逐条结论

| # | 命令 | 退出码 | 输出 | 结论 |
|---|---|---|---|---|
| 1 | `gofmt -l .` | 0 | **零输出**（0 行 / 0 字节） | ✅ 通过 |
| 2 | `go build ./...` | 0 | **零输出**（0 字节） | ✅ 通过 |
| 3 | `go vet ./...` | 0 | **零输出**（0 字节） | ✅ 通过 |
| 4 | `go test ./... -count=1` | 0 | **0 FAIL** | ✅ 通过 |

### 1.1 `go test ./... -count=1` 明细（`-v` 输出实测）

| 指标 | 数值 |
|---|---|
| **顶层用例数（`--- PASS`，0 缩进）** | **387** |
| **子用例数（`    --- PASS`，4 缩进）** | **176** |
| PASS 合计（`--- PASS` 全部出现） | **563**（= 387 + 176） |
| **FAIL 合计（任何缩进的 `--- FAIL`）** | **0** |
| SKIP 合计 | 0 |
| 嵌套层级 | 仅 1 级（缩进分布：0 空格 387 条 / 4 空格 176 条；无更深缩进） |
| 包级 `ok` | **15** |
| 包级 `[no test files]` | 4（`cmd/flightmcp` / `internal/channelid` / `internal/channelset` / `internal/config`） |
| 包级 `FAIL` | **0** |
| 包总数 | 19 |

有测试文件的 15 个包全部 `ok`：`apperr` / `cdp` / `channel` / `channel/fliggy` / `channel/qunar` / `coverage` / `credential` / `geo` / `httpx` / `mcpserver` / `price` / `qunarlist` / `redact` / `sidecar` / `suggest`。

## 2. 四类失败文案逐字核对（PRD v1.12 §3.7.3 ↔ 实现）

**方法**：脚本从 `docs/spec/prd-flight-mcp.md` §3.7.3 表格（L536–L541）正则抽出 `errorType` 与「用户可见文案（照抄）」列（去掉 `「` `」` 引号标记），与 `internal/mcpserver/reauth.go` 的 `msg*` 常量做 **Python 字符串全等比较**（字节级，非目视、非语义等价判断）。

| errorType | PRD 位置 | 实现位置 | 逐字比对 |
|---|---|---|---|
| `browser_unavailable` | `docs/spec/prd-flight-mcp.md:538` | `internal/mcpserver/reauth.go:34`（`msgBrowserUnavailable`） | ✅ **一致** |
| `login_abandoned` | `docs/spec/prd-flight-mcp.md:539` | `internal/mcpserver/reauth.go:36`（`msgLoginAbandoned`） | ✅ **一致** |
| `login_state_missing` | `docs/spec/prd-flight-mcp.md:540` | `internal/mcpserver/reauth.go:38`（`msgLoginStateMissing`） | ✅ **一致** |
| `credential_store_unwritable` | `docs/spec/prd-flight-mcp.md:541` | `internal/mcpserver/reauth.go:40`（`msgCredentialStoreUnwritable`） | ✅ **一致** |

脚本结论：`ALL_CONSISTENT`（4/4 全等，无字符级差异）。

### 2.1 errorType 映射链路（实现侧实证）

| 环节 | 位置 | 内容 |
|---|---|---|
| 错误分类 → 对外 errorType | `internal/apperr/apperr.go:296-303` | `ErrLoginAbandoned`→`login_abandoned` / `ErrLoginStateMissing`→`login_state_missing` / `ErrBrowserUnavailable`→`browser_unavailable` / `ErrCredentialStoreUnwritable`→`credential_store_unwritable` |
| errorType → 用户可见文案 | `internal/mcpserver/reauth.go:146-160`（`reauthFailureText`） | 四个 `case` 分别返回对应 `msg*` 常量；`default` 兜底返回 `msgLoginAbandoned` |
| 文案常量声明 | `internal/mcpserver/reauth.go:32-41` | 四条 `const`，注释标注「逐字照抄 PRD §3.7.3」 |

`internal/mcpserver/reauth_internal_test.go:101/107/113/119` 亦以相同四条文案做表驱动断言，已随 `go test` 通过。

## 3. 对外字段集未变

```
git diff b9e79d4..ca4272c -- internal/mcpserver/
```

→ **0 字节 / 0 行，零变化**。

`internal/mcpserver/` 在 `285f344` + `ca4272c` 两笔中**一行未动** ⇒ `tools.go` / `types.go` 的对外字段、类型、嵌套结构、枚举取值全部保持原样。本次修复的改动面仅限 `internal/credential` / `internal/cdp` / `internal/qunarlist` 三个内部包 + 文档。

**本轮全仓 diff 概览（`b9e79d4..ca4272c`，14 个文件 / +765 / −41）**：

| 类别 | 文件 |
|---|---|
| 实现 | `internal/cdp/cdp.go` (+38/−) · `internal/credential/credential.go` · `internal/credential/domain.go`（新增，+62）· `internal/credential/types.go` · `internal/qunarlist/cookies.go` |
| 测试 | `internal/cdp/domain_session_test.go`（新增）· `internal/credential/domain_test.go`（新增）· `internal/qunarlist/cookies_domain_test.go`（新增）· `internal/qunarlist/session_test.go` |
| 文档 | `docs/spec/prd-flight-mcp.md` · `docs/spec/skill-flight-price-planner.md` · `docs/step1-symbol-inventory.md` · `skills/flight-price-planner/SKILL.md` · `docs/handoff-item23-domain-scoped-session-report.md`（新增） |

## 4. L4 golden 基准是否受影响

### 4.1 两份文件的 diff（`git diff --stat b9e79d4..ca4272c -- docs/spec/skill-flight-price-planner.md skills/flight-price-planner/SKILL.md`）

```
 docs/spec/skill-flight-price-planner.md | 2 +-
 skills/flight-price-planner/SKILL.md   | 2 +-
 2 files changed, 2 insertions(+), 2 deletions(-)
```

各改 **1 行**，逐字核对确认两行**均为 PRD 版本指针**：

| 文件 | 行 | 改动 | 性质 |
|---|---|---|---|
| `docs/spec/skill-flight-price-planner.md` | L23 | `（v1.11）` → `（v1.12）`（「与 PRD 的分工」一节） | 版本指针 |
| `skills/flight-price-planner/SKILL.md` | L14 | `（PRD，当前 v1.11）` → `（PRD，当前 v1.12）` | 版本指针 |

### 4.2 五节字节级比对（加强证据）

不止看行数，脚本把两 commit 间的五节整段抽出做 SHA-256 比对（规格 = 基准，SKILL.md = 实现物）：

| 五节 | 规格 `docs/spec/skill-flight-price-planner.md` | 实现物 `skills/flight-price-planner/SKILL.md` |
|---|---|---|
| §3.1 | 20 行，sha `334e22ee117d` = `334e22ee117d` → ✅ 一致 | 18 行，sha `e1365ae9cc66` = `e1365ae9cc66` → ✅ 一致 |
| §3.3 | 11 行，sha `a3259476a9b3` = `a3259476a9b3` → ✅ 一致 | 11 行，sha `a3259476a9b3` = `a3259476a9b3` → ✅ 一致 |
| §6 | 81 行，sha `940168ad5890` = `940168ad5890` → ✅ 一致 | 81 行，sha `940168ad5890` = `940168ad5890` → ✅ 一致 |
| §7.1 | 19 行，sha `95813a624ed4` = `95813a624ed4` → ✅ 一致 | 19 行，sha `95813a624ed4` = `95813a624ed4` → ✅ 一致 |
| §8 | 73 行，sha `ac93737e11ad` = `ac93737e11ad` → ✅ 一致 | 73 行，sha `ac93737e11ad` = `ac93737e11ad` → ✅ 一致 |

**十处 SHA-256 全部相同 ⇒ 五节在两 commit 间逐字节未变。**

（附带观察：`SKILL.md §3.1` 的 sha 与规格 §3.1 的 sha 不同 —— 这是 `docs/l4-golden-report.md` 已记录的 **D-02 既有漂移**（`**` 加粗标记 + 「§7.5 要求」出处标注），两 commit 间**未变化**，不是本轮引入的回归。）

### 4.3 结论

**规格版本仍 v1.9**（`docs/spec/skill-flight-price-planner.md:3` → `- 文档版本：**v1.9**`，本轮未动）⇒ **L4 golden 基准（规格 §3.1 / §3.3 / §6 / §7.1 / §8 五节）未变 ⇒ 不需要重跑。**

**该结论成立**，依据有三条：
1. 规格文件本轮只改 1 行且是版本指针行（§4.1）；
2. 五节整段 SHA-256 两两相同（§4.2）；
3. 规格版本号 v1.9 未变，基线指针未动。

### 4.4 现成 golden 比对工具

| 检查 | 结果 |
|---|---|
| 仓库里有无 L4 golden 专用比对脚本 | **无**。`docs/handoff-l4-golden.md` 与 `docs/l4-golden-report.md` 记载的 L4 方法是**手工逐字 diff**（把两文件对应章节整段抽出做字节级 diff），无自动化脚本 |
| 仓库里的 golden 文件（`testdata/golden/*`）是什么 | 是**工具 schema golden**（`internal/mcpserver/testdata/golden_tool_schemas.json`）与**价格排序 golden**（`golden_merged_sorted.json`），**不是** L4 的规格五节基准 |
| 该 golden 测试是否跑了 | **跑了**：`go test ./internal/mcpserver/ -run 'Golden' -count=1 -v` → `TestGoldenToolSchemas` PASS、`TestGoldenToolSchemasTwoCopiesIdentical` PASS（`ok flight-mcp/internal/mcpserver 0.398s`） |
| 该 golden 文件本轮是否被改 | **未改**：`git diff --stat b9e79d4..ca4272c -- internal/mcpserver/testdata/ testdata/` → 空 |

**结论：L4 五节 golden 无现成自动比对工具（按定义是手工逐字 diff），本轮用脚本做了等价的字节级替代验证（§4.2）并确认一致 ⇒ 不必跑。**

## 5. 域判定三处共用同一套口径

### 5.1 调用点实证（`grep -n`）

| 包 | 位置 | 调用 |
|---|---|---|
| `internal/credential` | `internal/credential/credential.go:218` | `DomainInScope(ck.Domain, QunarRootDomain)`（同包内调用） |
| `internal/cdp` | `internal/cdp/cdp.go:624` | `credential.DomainInScope(ck.Domain, credential.QunarRootDomain)` |
| `internal/qunarlist` | `internal/qunarlist/cookies.go:63` | `credential.DomainCoversHost(domain, listPageHost)` |

**三处都调用 `internal/credential/domain.go` 的同一套函数 ⇒ 确认共用同一口径。**

补充调用链：`internal/cdp/cdp.go:607-615` 的 `loginSucceeded` → `credential.HasSessionCookie`（内部即 `credential.go:218` 的 `DomainInScope` 判据），登录成功判据与凭证加载判据同源。

### 5.2 实现唯一性

- 全仓 `func DomainInScope` / `func DomainCoversHost` 的定义**只有 2 处**，都在 `internal/credential/domain.go:39` 与 `:55` ⇒ **只有一份实现**。
- `internal/qunarlist/` 全部 11 个 `.go` 文件扫描 `HasSuffix` / `EqualFold` / `qunar.com`：**只命中 3 处 host 常量**（`cookies.go:38` `listPageHost = "m.flight.qunar.com"`、`request.go:71` Origin 头、`envelope.go:33/35` 上游 URL），**无任何域判定逻辑** ⇒ **`internal/qunarlist` 里没有第二份域判定实现**。
- `internal/credential/` 内除 `domain.go` 外无第二份域逻辑；`internal/cdp/` 内 `cdp.go:564` 的 `strings.Contains(pageURL, "qunar.com")` 是**页面 URL 判定**（判「是否落在登录页/业务页」），与 cookie 域判定是**不同关注点**，不构成第二份域判定实现。

### 5.3 两个函数的语义（避免误用）

| 函数 | 方向 | 语义 |
|---|---|---|
| `DomainCoversHost(domain, host)` | cookie 的域 ⊇ host | 「这个 cookie 的域能不能带上这个 host」；用于**注入集合**（qunarlist 列表页） |
| `DomainInScope(domain, scope)` | cookie 的域 ∈ scope 域区 | 「这个 cookie 的域是不是 scope 域区的一员」；用于**会话判定**（credential / cdp） |

两者方向相反，`domain.go:48-53` 有显式注释说明；**空域 ⇒ 一律 false**（域未知就是域未知，不靠猜）。

## 6. 符号清单 §1 的已知漂移

**该漂移事实成立。**

对比口径：`go doc -all internal/credential`（commit `ca4272c` 现状）↔ `docs/step1-symbol-inventory.md` §1 的 `### internal/credential` 小节代码块（L1319–L1454）。

| 指标 | 数值 |
|---|---|
| 现状导出符号名 | 22 个 |
| §1 导出符号名 | 19 个 |
| **现状有、§1 无** | **3 个** |
| §1 有、现状无 | 0 个 |

**差异条目（只列名字）：**

1. `DomainCoversHost`
2. `DomainInScope`
3. `QunarRootDomain`

另有 §1 该小节的「来源 commit」行仍写 `ac6038b`，而 `internal/credential` 非测试文件的最近改动已是 `285f344`（该行同样过期，非符号名差异）。

**本轮未改符号清单**（按派工硬边界，PM 另派）。

补充：台账 `docs/step1-symbol-inventory.md:3717` 的变更记录已自行登记了这条漂移（「`internal/credential` 新增了域判定导出符号 `DomainCoversHost` / `DomainInScope` / `QunarRootDomain`，§1 相对当前实现已不完整」），与本轮实测一致。

## 7. 未确证项 / 偏离登记

| # | 项 | 说明 |
|---|---|---|
| 1 | **本轮不触网、不登录**，未做真机复验 | 域判定修复的真机效果（假成功根因是否消除）需真机轮次验证；本轮只做**静态 + 单测**层面的独立复跑 |
| 2 | **L4 golden 无现成自动比对工具** | 仓库里的 `testdata/golden/*` 是工具 schema / 价格排序 golden，**不是** L4 规格五节基准；L4 按设计是手工逐字 diff，本轮以脚本字节级比对替代并已确认一致 |
| 3 | **`SKILL.md §3.1` 与规格 §3.1 的既有差异（D-02）** | `docs/l4-golden-report.md` 已记录的既有漂移（`**` 加粗标记 + 「§7.5 要求」出处标注）。**两 commit 间未变化**，非本轮引入；本轮不复判其「一致/不一致」三值判定 |
| 4 | **`internal/cdp/cdp.go:564` 的 `strings.Contains(pageURL, "qunar.com")`** | 属**页面 URL 判定**（非 cookie 域判定），未纳入 §5.2 的「第二份实现」判定。域判定口径本身三处共用同一套函数，此项不影响结论 |
| 5 | **§1 符号清单未修改** | 按派工硬边界执行（PM 另派）。差异清单见 §6 |
| 6 | **报告只落 /tmp，未入库** | 按派工硬边界执行（PM 负责入库）。本轮未执行任何 `git add` / `git commit` |
| 7 | **凭证明文零打印** | 全程未打印任何 cookie 值 / `Bella` / `pre` 明文或片段；域判定相关输出只涉及 cookie **名**与**域**字符串常量 |
| 8 | **模型调用数 / 工具调用数为实测回填** | 见 §8，非估算 |
| 9 | **复跑期间 `sandperch` 工作树出现并发改动** | 收工核验时 `sandperch` 的 HEAD 已由 `8ffca45` 前进到 `24b32e5`，且有 4 处未提交改动（`internal/qunarlist/adapter.go` / `envelope.go` / `request.go` + 新文件 `internal/qunarlist/cookie_header_scope_test.go`）。**这些是并发 worker 的「Cookie 头按 host 收窄」小修（item 23），不是本轮产生的** —— 本轮全部写操作只落在 `/tmp/fm-rerun-i2223/`（`git status` 显示该检出**只有**本报告一个未跟踪文件），对 `sandperch` 只执行过只读命令（`git log` / `git status` / `git diff`）。本轮结论**不受**并发改动影响：所有被复跑的代码均在 `/tmp/fm-rerun-i2223` @ `ca4272c` 的独立检出内取样 |

## 8. 实际调用数（实测回填）

| 指标 | 数值 |
|---|---|
| **模型调用数** | **30** |
| **工具调用数** | **47** |

统计口径：模型调用数 = 本轮产生助手的轮次数（含最终汇报）；工具调用数 = 本轮发起的工具调用总次数（`Bash` / `Read` / `Write` / `Edit` 各计 1，`multi_tool_use.parallel` 内的每个调用各计 1，含收尾的 3 次 `orca orchestration` 消息发送）。未使用子代理、未使用 helper worker。

## 9. 总结论

| 核对项 | 结论 |
|---|---|
| 干净检出 | `/tmp/fm-rerun-i2223` @ `ca4272c` ✅ |
| `gofmt -l .` | 零输出 ✅ |
| `go build ./...` | 零输出 ✅ |
| `go vet ./...` | 零输出 ✅ |
| `go test ./... -count=1` | **0 FAIL**；顶层 **387** + 子用例 **176** = **563** PASS；15 包 ok / 0 FAIL ✅ |
| 四类失败文案逐字 | **4/4 一致** ✅ |
| 对外字段集 | `internal/mcpserver/` diff **零字节** ✅ |
| L4 golden 基准 | 五节 **SHA-256 全部未变** ⇒ **不需要重跑** ✅ |
| 域判定三处共用 | `credential.go:218` / `cdp.go:624` / `qunarlist/cookies.go:63` ✅；qunarlist 无第二份实现 ✅ |
| 符号清单 §1 漂移 | 成立；缺失 3 项：`DomainCoversHost` / `DomainInScope` / `QunarRootDomain`；本轮未改 ✅ |

**总体结论：`285f344` + `ca4272c` 在干净检出下成立，无回归。**
