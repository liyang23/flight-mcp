# item 22 第 2 期 —— 落地页改 passport 登录页 +「owner 正在登录」期间不得自毁（+ 路径①/② 归属判定）

> 派工：`task_187bfd42ea64` / dispatch `ctx_e6d3e10a3557`
> 基线：`main` @ `6fc9995`（上一批：路径② 两道证据门）
> 改动面：**只有 `internal/cdp`**（1 个生产文件 + 1 个既有测试文件的纯附加 + 1 个新测试文件）
> 验证：**全程离线**（假 CDP 桩件；不起真浏览器、不触网、无窗口）
> PRD / 规格 / `SKILL.md` / 用例集 / 台账 / 前两份交接报告：**一个字未动**

---

## 0. 结论速览

| 项 | 结论 |
|---|---|
| **任务 A（落地页）** | 生产默认落地页 `https://flight.qunar.com/` → **`https://passport.qunar.com/passport/login.jsp`**。依据 PRD §3.7.2 第 4 步原文「打开去哪儿登录页」⇒ **不改 PRD、不改对外契约**。`DefaultLoginURL`（业务页落地页）**保留不动**（既有用例依赖它）。 |
| **任务 B（不得自毁）** | 「登录页走完了」改成**有证据才成立**：路径① 加三道门（门A 还在登录流程 / 门B owner 刚有动静 / 门C 安静够久）；路径② 同步补门A/门B。宽限期 = `min(等待窗口/4, 30s)`。 |
| **任务 C（归属判定）** | **11 s = 路径②**（默认落地页全程没出现过登录帧 ⇒ 路径① 结构上不可达；「10 s SPA 变址 + 1 次稳定」≈ 11 s）⇒ **已被 `6fc9995` 的两道证据门覆盖**。**41 s = 路径①**（passport 落地页下：登录帧出现过，随后落到业务页，而当时路径① **零证据要求**）⇒ **这才是本批的落点**。 |
| **与既有断言冲突** | **无冲突**。5 条路径① 既有用例只断言 errorType、**不断言即时性**（§5 逐条列了原文与行号）⇒ PM 的「停下报 PM」条件未触发。 |
| **验收** | `gofmt -l .` 0 行 / `go build ./...` 通过 / `go vet ./...` 0 行 / `go test ./... -count=1` **0 FAIL**（19 包；顶层 **436** 条（原 428 + 新 8）；子用例 **206** 条不变）/ `scripts/verify-fixtures.sh` **通过 28 / 跳过 0 / 失败 0**。 |
| **对外契约** | 对外字段集 / 四条失败文案 / `priceBasis` / `comparable` / 8 条标志判据 / `internal/credential` 域判定：**全部未改**（§6 逐项举证）。 |

---

## 1. 任务 A：落地页改成去哪儿 passport 登录页

### 1.1 依据（PRD 原文，不需要改 PRD）

`docs/spec/prd-flight-mcp.md` §3.7.2 第 4 步（**第 568 行**，逐字）：

> 4. 服务：打开去哪儿登录页（https://flight.qunar.com/ 或列表页对应登录入口）

⇒ PRD 写的是「**打开去哪儿登录页**」，括号里的 `https://flight.qunar.com/` 只是**举例**（并列的另一个入口是「列表页对应登录入口」）。
⇒ 落到 `https://passport.qunar.com/passport/login.jsp`（**去哪儿自己的 passport 登录页**）**落在 PRD 已写范围内** ⇒ **不需要改 PRD、不需要改对外契约、不需要 PM 裁定**。

### 1.2 改动

`internal/cdp/cdp.go`：

- 新增常量 `PassportLoginURL = "https://passport.qunar.com/passport/login.jsp"`（带上面这段依据注释）。
- `NewRunner(cfg)` 的落地页：`LoginURL: DefaultLoginURL` → **`LoginURL: PassportLoginURL`**。
- `DefaultLoginURL` **保留原值**（`https://flight.qunar.com/`），只改了它的注释，说明它**不再是生产默认落地页**、而是被既有用例当「业务页落地页」用（路径② 的判据依赖它）。

### 1.3 为什么必须换（真机事实，不是推测）

第 6 轮真机验证（`docs/handoff-item23-live-verify-round6-report.md` §8）：

> **复现条件**：`reauth_channel` 默认落地页 `https://flight.qunar.com/` ⇒ 302 到 `https://www.qunar.com/` ⇒ SPA 在约 10 s 内改一次 URL。

而 `https://www.qunar.com/` **那个页面没有登录表单**（PM 实测并截图确认该页有手机号 + 验证码表单的是 **passport 页**）⇒
「**打开登录页 → 用户自行登录**」这条链在默认落地页下**根本走不通** ⇒ PRD §3.7.2 第 5 步「用户在打开的浏览器窗口里自行完成登录」无从执行。

第 6 轮 worker 用 `FLIGHT_MCP_CHROME_PATH` 把浏览器直接落到 passport 页**绕过** ⇒ 报告里写明「**属规避，不是修复**」，且**实测仍然 41 s 自毁** ⇒ 本批把落地页**真正改掉**。

### 1.4 `DefaultLoginURL` 为什么**不**删 / 不改

既有两条用例把它当「**业务页落地页**」，覆盖路径② 的「落地页站点内换页 ⇒ `login_state_missing`」这条判据：

- `internal/cdp/waitlogin_spa_test.go:246` `TestRunPathChangeOnLandingSiteStillStateMissing`
- `internal/cdp/cdp_test.go:377` `TestRunLoginStateMissingWithoutLoginPageFrame`

若把 `DefaultLoginURL` 改成 passport，落地 host 就变了 ⇒ 路径② 的证据门②（`onLandingSite`）会把这两条**拦成 `login_abandoned`** ⇒ 既有断言回归。
⇒ **做法**：新增 `PassportLoginURL` 供 `NewRunner` 用，`DefaultLoginURL` 一个字不动（只加注释说明它现在的角色）。派工信点名的 `TestRunLoginStateMissingWithoutLoginPageFrame` **原文未动**。

---

## 2. 任务 B：「owner 正在登录」期间**不得**自毁 —— 新判据

### 2.1 归属判定之后的最终落点（PM 裁定）

> 「**改法的落点 = 路径①（不是路径②）** …… passport 落地页生效后 `sawLoginPage` 从第一帧就为真 ⇒ 路径② **结构上不可达** ⇒ 上一批那两道门在真机上**变成哑弹** ⇒ 任务 B 的证据门必须加在**路径①** 上（或对两条路径统一生效）。」

**代码层面的结构事实**（`internal/cdp/cdp.go` `waitLogin`）：

```go
if sawLoginPage {
    ...  // 路径①
} else if initialURL != "" && !sameURL(pageURL, initialURL) && runCount >= stableObservations {
    ...  // 路径②
}
```

⇒ 路径② 挂在 `if sawLoginPage` 的 `else` 上；**一旦 `sawLoginPage` 为真，路径② 永不可达**。
⇒ passport 落地页下第一帧 `inLoginFlow(passport URL) == true` ⇒ `sawLoginPage = true` ⇒ **路径② 结构上不可达** ⇒ 本批的证据门**必须**落在路径①。

**做法**：路径① 加三道门；路径② **也**补上其中的门A / 门B（两条路径统一生效），路径② 原有的两道门（`samePage` / `onLandingSite`）**保留不动**。

### 2.2 「用户可能还在登录」的新判据 —— 三道证据门

| 门 | 判据 | 代码 | 拦的是什么 |
|---|---|---|---|
| **门A** | **还在登录流程里**：当前页落在**登录流程域**（`loginFlowHosts`：`passport.qunar.com` 登录表单页 / `user.qunar.com` 账号页 / `rmcsdf.qunar.com` / `captcha.qunar.com` 滑块·风控页），**或还有打开着的登录流程页签**（多标签 / 弹窗） | `inLoginFlow(pageURL)` / `anyLoginFlowOpen(urls)` | owner 还在短信校验 / 滑块 / 风控页上被误判失败 |
| **门B** | **owner 刚有动静**：本轮轮询里 cookie 集合指纹变了、或页面地址变了 | `changed` | owner 正在操作（页面在跑、还在种 cookie）时被提前收摊 |
| **门C** | **安静够久**：距上次动静已 ≥ 宽限期 `grace` | `time.Since(lastChange) < grace` ⇒ **不判失败** | 「刚离开登录页、正要点业务页上的『登录』入口」被误判失败 |

路径① 的判定改成：

```go
if ownerStillLoggingIn || changed || time.Since(lastChange) < grace {
    // 证据不足 ⇒ 不判失败，继续等 owner（可能正在慢慢登录）
} else {
    // 再取一次 cookie 重判 ⇒ 仍不满足 ⇒ login_state_missing
}
```

### 2.3 PM 点名的三个口径细节，逐条落法

**① 「不含 `login` 的 URL、且在别的 host 上」也算「还在登录中」。**
`isLoginURL` 原来只认「URL 含 `login`」或「host 是 `passport.qunar.com`」⇒ **短信校验页 / 滑块页 / 风控页（常在 `captcha.qunar.com` 等别的 host、URL 里没有 `login`）会被当成业务页** ⇒ owner 正输验证码时自毁。
新增 `loginFlowHosts` 名单 + `inLoginFlow(u)`（`isLoginURL` **或** host 落在名单里，含子域）⇒ 这类帧**优先**判为「登录流程」分支 ⇒ 既不进路径① 也不进路径② ⇒ **不可能**被误伤成 `login_state_missing`。
名单的 owner 是 **本包**（`internal/credential` 的域判定**一个字未动**）；它只回答「这一帧还是不是用户可能正在登录」。

**② 换 host（跨站点）也算「还在登录中」。**
`inLoginFlow` 按 **host** 判（不按 path 判），且**覆盖子域**（`host == h || strings.HasSuffix(host, "."+h)`）⇒ passport → `captcha.qunar.com` → `user.qunar.com` 这种**换 host 的流程**，每一帧都仍被认成「登录流程」⇒ 换 host 本身**不构成**「登录页走完了」的证据。
另外**多标签 / 弹窗**场景：`pageURL` 改成 `pageURLs`（取**所有** page 标签），`anyLoginFlowOpen(urls)` ⇒ **主标签落到业务页、但另一个标签还开着登录页**时，**也**算「owner 可能还在登录」（门A）。

**③ 宽限期的时序（为什么不是「2 次稳定观测」）。**
「连续稳定 2 次」在真机上只有 ≈ 2 秒 ⇒ owner 从登录页走到业务页再点「登录」入口，**2 秒不够** ⇒ 必须有**时间**量级的要求 ⇒ 用**宽限期**：

```go
func graceFor(timeout time.Duration) time.Duration {
    g := timeout / 4
    if g > graceMax { g = graceMax }   // graceMax = 30s
    return g
}
```

- 取**窗口的 1/4**（不是 1/2）⇒ 宽限期**一定短于**无活动超时 ⇒ 「宽限期没过、放弃判定先到」**不会发生** ⇒ PRD §3.7.3 两条失败分支的触发条件**都还得成立**（`login_state_missing` 仍可达，不会被 `login_abandoned` 抢跑）。
- 上限 **30 秒** ⇒ 生产上（等待窗口 5 分钟）宽限期 = 30 秒，仍**远早于**「5 分钟无活动即判定放弃」。
- 起点：`lastChange` = **最后一次「owner 有动静」的时刻**（cookie 指纹变化 / 页面地址变化）⇒ 宽限期是「**安静了多久**」，不是「从工具启动多久」。

### 2.4 等待 / 空闲超时常量实测 + 与 PRD §3.7.3 的对齐结论

| 常量 | 位置 | 值 | 含义 |
|---|---|---|---|
| `DefaultTimeout` | `internal/cdp/cdp.go:41` | `5 * time.Minute` | **等待窗口**（无活动超时） |
| `DefaultPollInterval` | `internal/cdp/cdp.go:43` | `time.Second` | 轮询周期 |
| `DefaultEndpointTimeout` | `internal/cdp/cdp.go:45` | `20 * time.Second` | 等 CDP 端点就绪 |
| `stableObservations` | `internal/cdp/cdp.go:84` | `2` | 「同一 URL 连续几次才算稳定」 |
| `graceMax`（新增） | `internal/cdp/cdp.go` | `30 * time.Second` | 宽限期上限（生产实算 = 30 s） |
| `reauthTimeoutDefault` | `internal/mcpserver/reauth.go:49` | `300 * time.Second` | PRD §4.8 的 `timeout_sec` 默认值 |
| `reauthGrace` | `internal/mcpserver/reauth.go:52` | `30 * time.Second` | 关浏览器 / 删临时 profile 的收尾余量 |
| 登录 ctx 上限 | `internal/mcpserver/reauth.go:97` | `timeout + reauthGrace` = **330 s** | 整个 CDP 登录的墙钟上限 |

**对齐结论（PM 的问题：「41 秒判『放弃/超时』与 PRD 的 5 分钟口径矛盾，代码是不是已经是 5 分钟？41 秒的来源是什么？」）**

1. **代码本来就是 5 分钟口径**：`DefaultTimeout = 5 * time.Minute`（等待窗口），**未改动**。PRD §3.7.3 `login_abandoned` 行（第 599 行）逐字：「用户在登录窗口里放弃或超时（**默认 5 分钟无活动即判定放弃**）」⇒ **实现与 PRD 一致，无需对齐改动**。
2. **41 秒**不是超时、也不是「无活动超时」触发的 —— 它是**一次过早的失败判定**：`login_state_missing`（路径② 或路径① 命中）⇒ 对外是 `errorType: login_state_missing`，**不是** `login_abandoned`。⇒ 41 秒**与** PRD 的 5 分钟口径**不矛盾**（压根不是同一条分支）；矛盾的是「**登录页走完了**」这个前提被**过早认定**。
3. 因此本批**改的是判据，不是超时**：超时常量（5 分钟 / 30 秒 grace / 1 秒轮询）**一个字未动**；改完之后，「owner 慢慢登录」会**真的等满 5 分钟无活动**才落 `login_abandoned`（PRD §3.7.3 `login_abandoned` 行），「登录页走完了但拿不到标志」会落 `login_state_missing`（`login_state_missing` 行）。
4. **墙钟余量核对**：登录 ctx 上限 330 s（`timeout + reauthGrace`）> 等待窗口 300 s ⇒ 等待窗口先到，收尾余量还剩 30 s ⇒ **无活动超时时关浏览器、删临时 profile 不会被 ctx 掐断**（既有行为，未改）。

---

## 3. 任务 C：路径① / 路径② 归属判定结论

### 3.1 判据结构（代码事实）

- **路径①**：`sawLoginPage` 为真 **且** 当前页是含 `qunar.com` 的业务页 ⇒ 判 `login_state_missing`。
- **路径②**：`initialURL` 已记 **且** 当前 URL ≠ 基线 **且** 连续稳定 ≥ 2 次 ⇒ 判 `login_state_missing`。
- 二者**互斥**（路径② 挂在 `if sawLoginPage` 的 `else` 上）。

### 3.2 11 秒 ⇒ **路径②**（已被上一批覆盖）

- 默认落地页 `https://flight.qunar.com/` **匿名访问全程不出现任何登录帧**（302 到 `www.qunar.com`，那个页面没有登录表单）⇒ `sawLoginPage` **恒为假** ⇒ **路径① 结构上不可达**。
- 命中的是路径②：「SPA 在约 10 s 内改一次 URL」+「连续 2 次稳定」⇒ **≈ 11 s** 与实测 11 s 吻合。
- 上一批 `6fc9995` 给路径② 加的两道证据门（① `samePage`：只差 query/fragment 算同一文档；② `onLandingSite`：当前 host ≠ 落地 host）**正好拦这个形态** ⇒ **11 秒那一发已被上一批覆盖**（用例：`waitlogin_spa_test.go:104` / `:127` / `:149`）。

### 3.3 41 秒 ⇒ **路径①**（本批落点；默认落地页下同时还有路径② 的残余）

- **passport 落地页那一发（第 6 轮的「规避」实跑）**：第 6 轮报告写「`isLoginURL` 为真 ⇒ **路径 ①/② 都不会触发**—— 实测**仍然 41 s 自毁**」。
  ⇒ 既然「主页面一直含 `login`」时路径①/② 都不该触发却**仍然自毁**，唯一的解释是：**主页面在 41 秒前离开了登录页**（passport 页自身跳转 / SPA 改址 / owner 的偶然点击都可能是诱因），而当时**路径① 没有任何证据要求** ⇒ 「一看到登录页之后的**第一帧**业务页就判『登录页走完了』」⇒ 自毁。
  ⇒ **41 s = 路径①**，落点与 PM 裁定一致。
- **默认落地页那一发**：机制同 3.2（路径②）。**残余边界**：`6fc9995` 的门① 只挡「只差 query/fragment」，门② 只挡「换 host」⇒ **同 host、只换 path 段**的变址（如 `www.qunar.com/` → `www.qunar.com/home` 且 host 与落地页相同）**仍会**命中路径②。**这一条是已知边界，本批未扩大**（PM 已裁定「landing-URL 证据缺口不再追」）。
- **结论**：41 秒有**两个分支**（默认落地页⇒路径② 的残余；passport 落地页⇒路径①）。**任务 B 覆盖的是路径① 那一支**（也就是 Task A 落地之后的**生产路径**）；**路径② 的「同 host 换 path」残余不在本批覆盖范围内** —— 但 passport 落地页下路径② 结构上不可达 ⇒ **对生产路径无影响**。

### 3.4 「上一批那两道门变成哑弹」这件事，对本批的含义

passport 落地页 ⇒ `sawLoginPage` 第一帧即真 ⇒ 路径② 不可达 ⇒ `6fc9995` 的两道门**在真机上不再被触达**（**不是**被本批删掉 —— 代码里**原样保留**，仍覆盖「默认落地页 / 测试用的 `DefaultLoginURL`」这一类）。
⇒ 本批的三道门是**唯一**在生产路径上生效的失败前置条件 ⇒ 必须自己把「登录页走完了」判准。

---

## 4. 新用例清单（新增文件 `internal/cdp/waitlogin_slowlogin_test.go`，8 条）

| # | 用例 | 覆盖 PM 的哪条要求 | 红（改前）→ 绿（改后） |
|---|---|---|---|
| 1 | `TestRunOwnerSlowLoginOnForeignHostDoesNotSelfDestruct` | **case ①**：owner 慢慢登录（滑块/短信校验页在 **`captcha.qunar.com`**，URL **不含 `login`**）⇒ 不得自毁，等满无活动超时 ⇒ `login_abandoned` | 红：改前在滑块页那一帧就判 `login_state_missing`（≈45 ms）｜绿：等满 400 ms ⇒ `login_abandoned` |
| 2 | `TestRunOwnerSlowLoginWithLoginTabOpenDoesNotSelfDestruct` | **case ① 的多标签形态**：主标签已落业务页，**另一个标签还开着 passport 登录页** ⇒ 不得自毁 | 红：改前落业务页即 `login_state_missing`（≈20 ms）｜绿：等满 ⇒ `login_abandoned` |
| 3 | `TestRunOwnerActivityOnBusinessPageDelaysFailure` | **case ① 的「owner 还在动」形态**：owner 已在业务页但 cookie 仍在变 ⇒ 不得提前失败 | 红：改前 ≈45 ms 就失败｜绿：≈340 ms（动静停了 + 宽限期过了）才失败 |
| 4 | `TestRunLoginPageFinishedWithoutFlagsStillStateMissing` | **case ②**：登录页**真的走完了**、8 条标志仍缺 ⇒ **仍然** `login_state_missing`（且不得拖成 `login_abandoned`） | 红：改前 44 ms 就失败（没过宽限期）｜绿：先过宽限期再失败，`errorType` 仍 `login_state_missing` |
| 5 | `TestRunSlowLoginThenRealLoginSucceeds` | **正向**：owner 在滑块页上慢慢登录、最后真登成 ⇒ 必须**判成功** | 红：改前在滑块页那一帧就 `login_state_missing`（登录根本等不到）｜绿：判成功，返回含齐备标志的快照 |
| 6 | `TestNewRunnerLandsOnPassportLoginPage` | **Task A**：生产默认落地页 = passport 登录页；且 `DefaultLoginURL` **不许**被改 | 红：改前落地页是 `https://flight.qunar.com/`｜绿 |
| 7 | `TestInLoginFlowCoversNonLoginURLs` | 「还在登录中」的判据覆盖面（含不含 `login`、换 host、业务页不算） | 新增纯函数（改前无此函数） |
| 8 | `TestGraceForStaysUnderTimeout` | 宽限期**必须短于**等待窗口（否则 `login_state_missing` 会被 `login_abandoned` 抢跑） | 新增纯函数 |

### 4.1 红 → 绿的取证方式（可复现）

「改前」= `git show HEAD:internal/cdp/cdp.go`（`6fc9995`）**原样** + **纯附加**的新辅助（`pageURLs` / `inLoginFlow` / `anyLoginFlowOpen` / `graceFor` / `graceMax` / `PassportLoginURL` 常量）⇒ **旧行为一字未改**（旧 `waitLogin` 仍调 `pageURL`、旧 `NewRunner` 仍用 `DefaultLoginURL`），只为了让新用例能编译。

红（`go test ./internal/cdp/ -run 'SlowLogin|NewRunnerLands|InLoginFlow|GraceFor|OwnerActivity|LoginPageFinished' -v`）：

```
=== RUN   TestRunOwnerSlowLoginOnForeignHostDoesNotSelfDestruct
    waitlogin_slowlogin_test.go:123: owner 还在登录 ⇒ 不得判 login_state_missing（自毁），实际 = op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunOwnerSlowLoginOnForeignHostDoesNotSelfDestruct (0.05s)
=== RUN   TestRunOwnerSlowLoginWithLoginTabOpenDoesNotSelfDestruct
    waitlogin_slowlogin_test.go:144: owner 还在登录 ⇒ 不得判 login_state_missing（自毁），实际 = op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunOwnerSlowLoginWithLoginTabOpenDoesNotSelfDestruct (0.02s)
=== RUN   TestRunOwnerActivityOnBusinessPageDelaysFailure
    waitlogin_slowlogin_test.go:182: owner 还有动静时不得提前判失败，实际 45.441167ms 就失败了
--- FAIL: TestRunOwnerActivityOnBusinessPageDelaysFailure (0.05s)
=== RUN   TestRunLoginPageFinishedWithoutFlagsStillStateMissing
    waitlogin_slowlogin_test.go:214: 应当先过宽限期（100ms）再判失败，实际 44.155ms 就失败了
--- FAIL: TestRunLoginPageFinishedWithoutFlagsStillStateMissing (0.05s)
=== RUN   TestRunSlowLoginThenRealLoginSucceeds
    waitlogin_slowlogin_test.go:252: owner 慢慢登录并登成 ⇒ 应当判成功：op=cdp.login class=login_required 登录页已离开但没拿到登录态标志
--- FAIL: TestRunSlowLoginThenRealLoginSucceeds (0.05s)
=== RUN   TestNewRunnerLandsOnPassportLoginPage
    waitlogin_slowlogin_test.go:273: 生产默认落地页 = "https://flight.qunar.com/"，期望 passport 登录页 "https://passport.qunar.com/passport/login.jsp"
--- FAIL: TestNewRunnerLandsOnPassportLoginPage (0.00s)
=== RUN   TestInLoginFlowCoversNonLoginURLs
--- PASS: TestInLoginFlowCoversNonLoginURLs (0.00s)
=== RUN   TestGraceForStaysUnderTimeout
--- PASS: TestGraceForStaysUnderTimeout (0.00s)
FAIL	flight-mcp/internal/cdp	0.671s
```

⇒ **6 条行为用例红**；第 7/8 条是**新增纯函数**的单测（改前无这两个函数 ⇒ 不可能有「红」，改后绿）。
绿（同一条命令，改后）：**8/8 PASS**。

---

## 5. 与既有断言的冲突核证 —— **无冲突**（PM 的「停下报 PM」条件未触发）

PM 的硬边界：「给路径① 加宽限期/稳定性要求**可能**与某条既有断言（把『登录页之后的第一帧业务页 ⇒ 立即 `login_state_missing`』钉死的）冲突 ⇒ **不许改那条断言，停下报 PM**」。

**逐条核证结果：既有断言只断言 errorType，**没有一条断言「即时性」** ⇒ 加宽限期**不与任何既有断言冲突** ⇒ 无需停下报 PM。**

| 既有断言（**原文未动**） | 位置 | 断言内容 | 是否钉死「立即」 |
|---|---|---|---|
| `TestRunLoginStateMissing` | `internal/cdp/cdp_test.go:345`（断言在 350 / 353 行） | 「应当是 `login_state_missing`」＋「`errorType = "login_state_missing"`」 | **否**（只看类型） |
| `TestRunLoginStateMissingAfterSawLoginPage`（注释原文：「覆盖路径① 不回归」） | `internal/cdp/cdp_test.go:451`（断言在 461 / 464 行） | 同上 | **否** |
| `TestRunSawLoginPageWithAnonymousSessionIsNotSuccess` | `internal/cdp/cdp_test.go:524`（断言在 540 / 543 行） | 同上 | **否** |
| `TestRunAnonymousPassportSessionIsNotSuccess` | `internal/cdp/domain_session_test.go:166`（断言在 181 / 184 行） | 同上 | **否** |
| `TestRunSessionMustSettleBeforeTimeout` | `internal/cdp/domain_session_test.go:259`（断言在 271 / 274 行） | 同上 | **否** |

- 唯一断言**时间**的既有 helper 是 `assertNotSelfDestructed`（`internal/cdp/waitlogin_spa_test.go:75`，其中 90 行 `elapsed < timeout-100ms` ⇒ 失败）—— 它断言的是**路径② 的「等满无活动超时才收工」**，**方向相反**（要求**多等**）⇒ 本批只会让它**更稳**，未改一字。
- 派工信点名不许动的 `TestRunLoginStateMissingWithoutLoginPageFrame`（`internal/cdp/cdp_test.go:377`）**原文未动**（路径② 行为：落地页站点内换页 ⇒ `login_state_missing` 仍成立）。
- **既有断言一条未删、一条未改**：本批对既有测试文件的改动**只有一处纯附加**（`internal/cdp/cdp_test.go`：给假 CDP 桩件加 `extraTargets` 字段 + `Target.getTargets` 分支 + `setExtraTargets` 方法，供「多标签」用例使用）⇒ 既有断言**零改动**（diff 见 §7.3）。

---

## 6. 自证：对外契约**未变**

### 6.1 改动文件清单（`git status --porcelain`）

```
 M internal/cdp/cdp.go
 M internal/cdp/cdp_test.go
 A internal/cdp/waitlogin_slowlogin_test.go
```

⇒ **只有 `internal/cdp`**。`internal/mcpserver`、`internal/price`、`internal/credential`、`internal/apperr`、`docs/spec/`、用例集、台账、两份旧交接报告：**未出现在改动清单里**。

### 6.2 逐项举证

| 项 | 举证 |
|---|---|
| **对外字段集** | 改的只有 `internal/cdp` 的**内部实现**（落地页常量 + 等待逻辑 + 一个新增的内部方法）。对外 JSON 由 `internal/mcpserver` 组装，`internal/mcpserver` **未改**（§6.1）⇒ 字段集**逐字未变**。 |
| **四条失败文案** | `internal/mcpserver/reauth.go:34 / 36 / 43 / 45` —— `msgBrowserUnavailable` / `msgLoginAbandoned` / `msgLoginStateMissing` / `msgCredentialStoreUnwritable` —— **该文件未改**（不在改动清单里）⇒ 四条逐字文案**一字未动**；`internal/cdp` 里只用了 `apperr.ErrLoginStateMissing` / `apperr.ErrLoginAbandoned` **两个哨兵**，**没有新造**失败类、**没有新造**文案。 |
| **`priceBasis`** | 定义与判定在 `internal/price/basis.go`（`PriceBasis` 常量表 `basis.go:73`、`ExpectedFliggyDomesticPriceBasis` `basis.go:207`）⇒ `internal/price` **未改** ⇒ 未变。本批**没有触碰任何报价/口径逻辑**。 |
| **`comparable`** | 唯一公式在 `internal/price/basis.go:120`（`ComparableFormula`）+ `basis.go:126`（`EvaluateComparable`）+ `basis.go:166`（`Stamp` 不赋值 comparable）⇒ `internal/price` **未改** ⇒ 未变。 |
| **8 条标志成功判据** | `credential.HasQunarLoginState` / `credential.QunarLoginStateCookieNames`（`internal/credential`）**未改**；`internal/cdp` 里 `loginSucceeded`（`cdp.go:754`）仍是 `credential.HasQunarLoginState(cookies, listPageHost)` ⇒ **判据一字未动**（仍是 `.qunar.com` 上 8 条标志、域须覆盖 `m.flight.qunar.com`）。 |
| **`internal/credential` 的域判定** | **未改**（不在改动清单里）。本批新增的 `loginFlowHosts` 是 **`internal/cdp` 内部**的「这一帧是不是登录流程页」判据，**与凭证域判定是两回事**，不参与 `HasQunarLoginState`、不参与 `DomainCoversHost`。 |
| **`priceBasis` / `comparable` 的实际取值** | 本批不产生任何报价 ⇒ 运行期取值**不可能**变化。 |

### 6.3 失败类归属的变化（**唯一**的对外行为变化，如实登记）

| 场景 | 改前 | 改后 |
|---|---|---|
| owner 慢慢登录（还在登录流程页 / 还在动 / 刚离开不到宽限期） | `login_state_missing`（**自毁**） | 等 owner；_owner 一直没做完 ⇒ `login_abandoned` |
| 登录页真的走完了、8 条标志仍缺 | `login_state_missing` | `login_state_missing`（**不变**） |
| 登录页走完了、标志齐备 | 成功 | 成功（**不变**） |

⇒ 变的只是「**哪个场景落到哪一类**」；**四类失败的 `errorType` 取值集合与逐字文案一字未动**（与 PRD v1.15 澄清 ① 同向；PRD §3.7.3 那一格未改）。

---

## 7. 验收原始输出摘要

### 7.1 静态检查

```
$ gofmt -l .            # （无输出）
$ go build ./...        # （无输出，通过）
$ go vet ./...          # （无输出）
```

### 7.2 测试

```
$ go test ./... -count=1
?   	flight-mcp/cmd/flightmcp	[no test files]
ok  	flight-mcp/internal/apperr	0.377s
ok  	flight-mcp/internal/cdp	5.773s
ok  	flight-mcp/internal/channel	0.910s
ok  	flight-mcp/internal/channel/fliggy	1.671s
ok  	flight-mcp/internal/channel/qunar	2.638s
?   	flight-mcp/internal/channelid	[no test files]
?   	flight-mcp/internal/channelset	[no test files]
?   	flight-mcp/internal/config	[no test files]
ok  	flight-mcp/internal/coverage	2.021s
ok  	flight-mcp/internal/credential	3.350s
ok  	flight-mcp/internal/geo	3.667s
ok  	flight-mcp/internal/httpx	4.731s
ok  	flight-mcp/internal/mcpserver	35.276s
ok  	flight-mcp/internal/price	5.057s
ok  	flight-mcp/internal/qunarlist	5.008s
ok  	flight-mcp/internal/redact	4.882s
ok  	flight-mcp/internal/sidecar	5.297s
ok  	flight-mcp/internal/suggest	4.796s
```

- **FAIL 数 = 0**；**包数 = 19**（其中 15 个有测试、4 个 `[no test files]`）—— 与基线一致。
- **顶层测试数 = 436**（基线 428 + 本批新增 8）｜**子用例数 = 206**（与基线一致，本批**未新增子用例**）。
- 本包单独跑：`ok  flight-mcp/internal/cdp  5.586s`（本包顶层 **35** 条 = 既有 27 + 本批 8）。

### 7.3 夹具校验

```
$ scripts/verify-fixtures.sh
...
汇总：通过 28 项 / 跳过 0 项 / 失败 0 项
结果：全部通过
```

### 7.4 改动规模

```
$ git diff --stat
 internal/cdp/cdp.go                      | 192 ++++++++++++++++--
 internal/cdp/cdp_test.go                 |  19 +-
 internal/cdp/waitlogin_slowlogin_test.go | 334 +++++++++++++++++++++++++++++++
 3 files changed, 523 insertions(+), 22 deletions(-)
```

---

## 8. 残余与未覆盖（如实登记）

1. **「登录表单嵌在业务页里的登录弹窗」**：如果去哪儿把登录表单**内嵌**在业务页的一个弹窗里（URL 不变、DOM 变），URL/host 判据**看不到**它 ⇒ 只能靠门B（cookie 在变）与门C（宽限期）兜底 ⇒ 30 秒宽限期后仍会落 `login_state_missing`。
   **为什么不用 DOM 判据**：CDP 的 `Runtime.evaluate` 需要**页面级** session（`Target.attachToTarget` + `sessionId`），且 `internal/cdp/ws.go` 的 `setDeadline(ctx)` 把连接 deadline 绑到 ctx（生产登录 ctx ≈ 330 s）⇒ DOM 探测一旦挂住会把整个登录拖到 330 s；离线也无法验证 ⇒ **本批不引入**。
2. **「同 host、只换 path 段」的路径② 残余**（§3.3）：`6fc9995` 的两道门挡不住「落地页同 host + path 变化」⇒ 仍会命中路径②。本批**未扩大**该边界（PM 已裁定不追 landing-URL 证据缺口）；且 passport 落地页下路径② 结构上不可达 ⇒ **对生产路径无影响**。
3. **真机未跑**：本批**全程离线**（派工信硬边界：不起浏览器窗口、不触网）⇒ passport 落地页在真机上的**实际**跳转序列（passport → 滑块 → 短信校验 → 成功）**未经真机确认**；`loginFlowHosts` 名单里的 `captcha.qunar.com` / `user.qunar.com` / `rmcsdf.qunar.com` 来自第 6 轮的**间接**证据（JSESSIONID 落点）+ passport 流程的常规形态，**不是**抓包确认的页面清单 ⇒ **真机首轮仍需 PM 复跑核对**（若真机出现名单外的登录流程 host，表现为「落 `login_state_missing`」，而非自毁在 owner 还在操作的那一帧 —— 门C 会先挡 30 秒）。
4. **cookie 一直在变 ⇒ 宽限期一直被推后**：如果业务页自己在不停种 cookie（埋点 cookie），`lastChange` 会持续刷新 ⇒ 路径① 的失败会被一直推后，最终由**无活动超时**（5 分钟）落 `login_abandoned` 而不是 `login_state_missing`。这是「宁可多等、不可误杀」的取舍；**归属变化已如实登记在 §6.3**。

---

## 9. 用量自述

- **模型调用 ≈ 53 次**（上下文压缩前 ≈ 8 + 压缩后 ≈ 45），**工具调用 ≈ 68 次**（压缩前 ≈ 23 + 压缩后 ≈ 45：Bash 27 / Edit 12 / Read 7 / Write 1 / Grep 类 3）—— **在派工信给的 ≤60 模型 / ≤90 工具预算内**（余量：模型 ≈ 7、工具 ≈ 22）。
- 工具调用的构成说明：假 CDP 桩件的**红→绿取证**（构造「改前」版本 + 两次跑批）占 ≈ 6 次；其余为读码、编辑、验收跑批。
- **未起任何浏览器窗口、未发任何上游请求、未读任何凭证**；夹具与桩件里的 cookie 值**全是假值**（`FAKE-*`）。
