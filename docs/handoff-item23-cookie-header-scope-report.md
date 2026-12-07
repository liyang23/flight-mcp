# 交接报告：`qunar_list` 发请求侧 Cookie 头按 host 收窄（小修，item 23）

> 权威任务书 = `docs/handoff-item23-cookie-header-scope.md`（PM 已提交在前面）。
> 依据 = 真机验证第二轮报告 `docs/item23-live-verify-round2-report.md`（`8d16abb`）§1.3「证据三」/ §6.1 凭证 cookie 清单（只记 name / domain / path，不记值）。
> 本轮**零触网、零登录、零真浏览器、零上游请求**；桩件里的 cookie 值**全是假值**，不含任何明文凭证。
> 本报告**不含任何 cookie 值 / `Bella` / `pre` 的明文或片段** —— 只出现 cookie **名字**与**域**。

---

## 0. 结论速览

| 派工条目 | 状态 | 一句话结论 |
|---|---|---|
| 1. Cookie 头按 host 收窄 | ✅ 已落地 | 发往 `m.flight.qunar.com` 的 Cookie 头**只保留域覆盖该 host 的 cookie**；判据**复用** `internal/credential.DomainCoversHost`（`internal/qunarlist` 未另写一份域判定） |
| 1b. 与 `scopedSignCookies` 同口径 | ✅ 已落地 | 发送集合与注入浏览器的集合是**同一个切片**（`fetch()` 的 `input.Cookies` 直接传给 `post()`）⇒ 同源由**构造**保证 |
| 2. 脱敏集合 ⊇ 实际发送集合 | ✅ 已落地 | 两处脱敏集合都由**同一个切片**派生；`request.go` 侧**只宽不窄**（整串 + **每一条** cookie 的值）；`adapter.go` 侧集合与改前**完全相同** |
| 3. 离线用例 | ✅ 已落地 | 4 个新顶层用例（收窄 / 同源 / 不泄漏 / 脱敏不变量），桩件全假值 |
| 4. 报告 | ✅ 已落地 | 本文件（`docs/handoff-item23-cookie-header-scope-report.md`） |
| 硬边界 | ✅ 全守 | 未触网 / 未登录 / 未起浏览器 / 未碰 PRD·规格·SKILL.md / 未碰符号清单 §1 / 未碰 `internal/credential/domain.go` / 未碰 `cookies.go` 判据 / 提交用显式路径 `git add` |

**测试结果**：`gofmt -l .` 零输出、`go build ./...` 零输出、`go vet ./...` 零输出、`go test ./... -count=1` **0 FAIL**（顶层 **391** PASS / 含子用例 **567** PASS / 15 个有测试的包全绿 / 0 SKIP）。

---

## 1. 改了什么、为什么

### 1.1 Cookie 头按 host 收窄（`internal/qunarlist/request.go`）

改前（`request.go:80`）：

```go
cookie := cookieHeader(toSignCookies(cred.Cookies))   // ← 凭证里的**全部** cookie
```

⇒ 发往 `m.flight.qunar.com` 的 Cookie 头**不按域收窄**：外域（`m.huazhu.com` / `mpassport.huazhu.com` / `.huazhu.com` / `dfrum.huazhu.com`）与**空域**的 cookie 一条不落地发给上游。真实浏览器按域下发 cookie，不会这么发 ⇒ 与 `285f344`（会话判定按域）**同源的一类跨域漏洞**。

改后：

```go
func (a *Adapter) post(ctx context.Context, body map[string]any, signed signOutput, cookies []signCookie) ([]byte, error) {
	...
	cookie := cookieHeader(cookies)          // cookies 已是「域覆盖请求 host」的那一批
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
		secrets = append(secrets, cookieSecrets(cookies)...)
	}
```

- **判据 owner 不变**：域覆盖关系仍由 `internal/credential.DomainCoversHost` 判定（`internal/credential/domain.go`，本轮**未改**）；`internal/qunarlist` **没有**新增第二份域判定 —— 收窄靠**复用** `scopedSignCookies`（`internal/qunarlist/cookies.go`，本轮**未改**）的结果。
- **host 取值**：复用同包已有的 `listPageHost`（= `m.flight.qunar.com`，`cookies.go:38`），与 `envelope.go` 的 `InnerListURL` 同源；**没有另写常量**。
- **空域 ⇒ 不进 Cookie 头**：与 `scopedSignCookies` 同口径（域为空就是域未知，可能是别的域的会话）。

### 1.2 发送集合与注入集合同一个（`internal/qunarlist/adapter.go`）

改前：`post()` 自己拿 `cred` 再转一次 cookie（`toSignCookies(cred.Cookies)`）⇒ **注入浏览器的是收窄后的 12 条，发请求的是全部 25 条**（真机第二轮报告 §1.3 证据三）。

改后：`fetch()` 已经算好的 `input.Cookies`（= `scopedSignCookies(cred.Cookies)` 的结果）**原样传给 `post()`**：

```go
return a.post(ctx, body, out, input.Cookies)
```

⇒ 注入浏览器的会话与发请求的会话**同一个切片**，同源由**构造**保证（不是「两处各调一次同一个函数、靠自觉保持一致」）。

### 1.3 脱敏集合 ⊇ 实际发送集合（`internal/qunarlist/envelope.go` 新增 `cookieSecrets`）

新增**未导出** helper（与 `cookieHeader` 放在一起）：

```go
func cookieSecrets(cookies []signCookie) []string {
	out := make([]string, 0, len(cookies)+1)
	if header := cookieHeader(cookies); header != "" {
		out = append(out, header)          // Cookie 头整串
	}
	for _, c := range cookies {
		if c.Value == "" {
			continue
		}
		out = append(out, c.Value)          // 每一条 cookie 的**值**
	}
	return out
}
```

两处调用点：

| 位置 | 改前的脱敏集合 | 改后 | 关系 |
|---|---|---|---|
| `adapter.go:236`（sidecar 失败路径） | `{Cookie 头整串}` + 每条 cookie 的值 | `cookieSecrets(input.Cookies)` = **完全相同**的集合 | **不变**（不窄） |
| `request.go`（发请求失败路径） | `{Cookie 头整串}`（**只有整串**） | `{Cookie 头整串}` + **每条 cookie 的值** | **只宽不窄** |

**为什么「只有整串」不够**：错误文案里若**单独**出现某一条 cookie 的值（例如上游/传输层错误里回显了一个值），整串匹配挡不住 ⇒ 改前**实测会泄漏**（红证据见 §2.3）。

**结构保证**：发送集合 = `fetch()` 的 `input.Cookies`；两处脱敏集合都由**同一个切片**派生 ⇒ 「⊇」不是靠两处各写一遍再人工对照，而是**构造上**成立的。

### 1.4 死代码清理（`internal/qunarlist/adapter.go`）

`toSignCookies` 在收窄后**在本包内已无调用者**（未导出）⇒ 删除。
它是本轮**唯一**被删的符号；**对外导出符号一个没动**（`docs/step1-symbol-inventory.md` §1 只收 `go doc -all` 的导出符号 ⇒ **不受影响**，本轮也未改 §1）。

---

## 2. Cookie 头收窄前后的差异（只列名字与域）

### 2.1 离线用例里的实测（9 条假 cookie）

| | 条数 | cookie **名字** |
|---|---|---|
| 改前 | **9** | `JSESSIONID` / `QN1` / `QN2` / `OUTER_PASSPORT` / `OUTER_MOBILE` / `LOG_PAGE` / `OTHER_SITE` / `NO_DOMAIN` / `BLANK_DOMAIN` |
| 改后 | **3** | `JSESSIONID`（域 `.qunar.com`）/ `QN1`（域 `flight.qunar.com`）/ `QN2`（域 `m.flight.qunar.com`） |

不再进头的 6 条及其**域**：`OUTER_PASSPORT`（`mpassport.huazhu.com`）、`OUTER_MOBILE`（`m.huazhu.com`）、`LOG_PAGE`（`.log.flight.qunar.com`）、`OTHER_SITE`（`.example.com`）、`NO_DOMAIN`（域为空）、`BLANK_DOMAIN`（域为空白）。

### 2.2 上一轮真机实测那份凭证（25 条）—— **推算，非本轮实测**

依据 `docs/item23-live-verify-round2-report.md` §6.1 的清单（25 条，域横跨去哪儿域区与 huazhu 外域）：

| | 条数 | 说明 |
|---|---|---|
| 改前 | **25** | `cookieHeader(toSignCookies(cred.Cookies))` ⇒ 全量 |
| 改后 | **12** | 域覆盖 `m.flight.qunar.com` 的那批：`QN1` / `QN48` / `QN300` / `QN601` / `QN668` / `ctt_june` / `ctf_june` / `cs_june` / `quinn` / `F234` / `F235` / `Alina` |

⇒ **不再发的 13 条**：

- **4 条是 `m.flight.qunar.com` 的子域**（域 `.log.flight.qunar.com`）：`QN602` / `QN603` / `QN611` / `QN612`
  （子域**覆盖不到**父域 ⇒ 真实浏览器也不会把它们发给 `m.flight.qunar.com`）；
- **9 条是外域**：`SESSION` / `_gc_usr_id_cs0_d0_sec0_part0` / `_gc_s_cs0_d0_sec0_part0` / `NewH5DomainToken`（域 `m.huazhu.com`）、`__tea_cache_tokens_10000020`（域 `.huazhu.com`）、`tgw_l7_route`（域 `dfrum.huazhu.com`）、`TRACK_TOKEN` / `_aft` / **`JSESSIONID`**（域 `mpassport.huazhu.com`）。

**关键一条**：外域那条 **`JSESSIONID`**（域 `mpassport.huazhu.com`）改前会被发给去哪儿上游 ⇒ 上游看到「**有会话标识但会话不存在**」⇒ 回 `code=8`（真机第二轮报告 §1.3 证据三「后果」行）。改后它**不再出网关**。

⚠️ 本轮**不触网、不跑真机** ⇒ 上表的 25 → 12 是**按已归档的实测清单推算**，**不是本轮实测**；「收窄后上游是否出真实报价 / `code=8` 是否消失」**未验证**（见 §5）。

---

## 3. 测试结果

### 3.1 守门命令（全部离线）

| 命令 | 结果 |
|---|---|
| `gofmt -l .` | **零输出** |
| `go build ./...` | **零输出** |
| `go vet ./...` | **零输出** |
| `go test ./... -count=1` | **0 FAIL** —— 顶层 **391** PASS / 含子用例 **567** PASS / 15 个有测试的包全绿 / **0 SKIP** |

（上一轮基线是顶层 387 / 含子用例 563 ⇒ 本轮 **+4 个顶层用例**、**+4 个子用例**，**既有断言一条未删、未改**。）

### 3.2 新增离线用例（`internal/qunarlist/cookie_header_scope_test.go`，4 个顶层用例）

| # | 派工要求的用例 | 用例名 | 断言要点 |
|---|---|---|---|
| ① | 域覆盖的**进** Cookie 头 | `TestCookieHeaderScopedToRequestHost` | 头的 cookie 恰为 `JSESSIONID` / `QN1` / `QN2`（名字与顺序都断言） |
| ② | 域不覆盖的**不进** | 同上 | 外域 / `.log.flight.qunar.com` / `.example.com` 一条都不进头（逐个名字断言） |
| ③ | 空域**不进** | 同上 | 域为空、域为空白两条都不进头 |
| ④ | 判据与域判定 owner **同口径** | 同上 | 期望集合用 `credential.DomainCoversHost` 现场算一遍，必须与实际发送集合**逐项相同** |
| ⑤ | 与 `scopedSignCookies` **同一个集合** | `TestCookieHeaderMatchesInjectedCookieSet` | 发送集合 == 注入浏览器集合（名字与顺序） |
| ⑥ | **任何 cookie 值都不出现在日志/错误里** | `TestCookieValuesNeverLeakIntoErrorText` | 假 RoundTripper 把**每一条实际发出的 cookie 的值**回显进错误文案 ⇒ 错误文案里不得出现任何一条值 / `Bella` / `pre`，且必须出现 `[已脱敏]` |
| ⑦ | 脱敏集合 **⊇ 发送集合**（集合层不变量） | `TestCookieSecretsCoverSentValues` | 整串与每一条值都在脱敏集合里；值出现在文本里确实被替换成占位符 |

**桩件纪律**：cookie 值**全是假值**；断言里只用 cookie **名字**与**域**；假 RoundTripper / 假 sidecar / httptest 回环端点 ⇒ **不触网**。

### 3.3 红-绿证据（先看到红，再改生产码）

做法：**先写用例**（生产码未动）⇒ 跑新用例看红 ⇒ 再改生产码 ⇒ 复跑看绿。

| 用例 | 生产码未改时（红） | 改后（绿） |
|---|---|---|
| `TestCookieHeaderScopedToRequestHost` | **FAIL**：`Cookie 头的 cookie = [JSESSIONID QN1 QN2 OUTER_PASSPORT OUTER_MOBILE LOG_PAGE OTHER_SITE NO_DOMAIN BLANK_DOMAIN]，期望 [JSESSIONID QN1 QN2]`；另 6 条逐个报错 + `实际发送集合 = […9 条…]，credential.DomainCoversHost 口径算出的集合 = [JSESSIONID QN1 QN2]（必须同结论）` | PASS |
| `TestCookieHeaderMatchesInjectedCookieSet` | **FAIL**：`发送集合 = […9 条…]，注入集合 = [JSESSIONID QN1 QN2]（必须是同一个集合）` | PASS |
| `TestCookieValuesNeverLeakIntoErrorText` | **FAIL**：`错误文案里出现了明文 <cookie 值>`（去哪儿域区那 3 条的值**逐条**报出来，外域那几条的值同样在文案里）；且 `错误文案应当出现脱敏占位符` 也报 | PASS |

红证据里的错误文案原文（**值一律按 `<cookie 值>` 遮蔽**，本报告不落任何值）：

```
cause=Post "http://127.0.0.1:1": transport failed, values=<9 条 cookie 的值，逐条列在错误文案里>
```

⇒ 改前「只有 Cookie 头整串」这条密文挡不住**单独出现**的某一条值；改后逐条值都进脱敏集合 ⇒ 全部变 `[已脱敏]`。

`TestCookieSecretsCoverSentValues` 是随新 helper 一同落地的用例（新增代码 ⇒ 无「红」阶段）。

---

## 4. 硬边界核对

| 边界 | 核对结果 |
|---|---|
| 对外字段集与类型 | ✅ **零改动**。本轮只动 `internal/qunarlist` 三个内部文件的**函数签名与内部实现**；`post()` 是**未导出**方法；新增的 `cookieSecrets` **未导出** ⇒ `go doc -all` 的导出符号集**不变** |
| 四类失败的 `errorType` 与**逐字文案**（PRD §3.7.3） | ✅ **一字未动**。本轮 diff 里**没有任何 `apperr.New(...)` 的文案改动**（`git diff` 只出现 cookie 选取、脱敏集合与注释）；PRD / 规格 / `SKILL.md` 三个文件**本轮零改动**（未进 changed set） |
| `priceBasis` / `comparable` / 常量表 | ✅ `internal/price` **零改动**；`internal/qunarlist` 里 `price.Stamp` 的用法**未动** |
| PRD / 规格 / `SKILL.md` 的版本号与正文 | ✅ **未动**（`docs/spec/prd-flight-mcp.md`、`docs/spec/skill-flight-price-planner.md`、`skills/flight-price-planner/SKILL.md` 均未进 changed set） |
| 符号清单 §1 | ✅ **未动**（`docs/step1-symbol-inventory.md` 未进 changed set；且本轮导出符号无增减） |
| `internal/credential/domain.go` | ✅ **未动**（域判定 owner 原样） |
| `internal/qunarlist/cookies.go` 的既有判据 | ✅ **未动**（`scopedSignCookies` 一字未改；本轮只是**复用**它的结果） |
| 真实响应体不入库、不转夹具 | ✅ 本轮**未新增任何夹具**；`internal/qunarlist/testdata/` 零改动；响应体只来自既有合成夹具 |
| 不打印 cookie 值 / `Bella` / `pre` 明文或片段 | ✅ 本报告里只出现 cookie **名字**与**域**；测试桩件里出现的值全是 `FAKE-` 前缀的**假值**，不涉及任何真实凭证明文 |
| 本轮不触网、不登录、不跑真机 | ✅ 全程离线：`httptest` 回环端点 + 假 RoundTripper + 假 sidecar；`go test` 全程无外网访问 |
| `gofmt -l .` / `go build ./...` / `go vet ./...` 零输出；`go test ./... -count=1` 0 FAIL | ✅ 全部满足（见 §3.1） |
| 一笔提交、显式路径 `git add` | ✅ 见 §7（**未用 `git add -A`**） |

---

## 5. 未确证项 / 偏离登记

### 5.1 偏离登记（**2 条**，如实记）

**偏离 1：删除死代码 `toSignCookies`（`internal/qunarlist/adapter.go`）**
- **为什么**：收窄后 `toSignCookies` 在本包内**零调用者**（未导出函数，`grep` 全仓只有定义与改前那一处调用）⇒ 留着是死代码。
- **改动范围**：**只删函数本体**，不改任何调用点语义、不动任何对外符号。`docs/step1-symbol-inventory.md` §1 只收 `go doc -all` 的**导出**符号 ⇒ **不受影响**（本轮也未改 §1）。

**偏离 2：新增未导出 helper `cookieSecrets`（`internal/qunarlist/envelope.go`）**
- **为什么**：派工第 2 条要求「脱敏集合 ⊇ 实际发送集合」。原先两处**各写一遍**拼装（`adapter.go` 手写 `{整串}+{逐条值}`、`request.go` 只写 `{整串}`）⇒ 两处很容易走偏，且**无法被用例直接断言**。收敛成一个 owner 后，「⊇」由**构造**保证、且可被 `TestCookieSecretsCoverSentValues` 直接断言。
- **改动范围**：**未导出**、同包内、`envelope.go`（与 `cookieHeader` / `scrubSecrets` 相邻）⇒ 对外字段集与类型**零变化**；`adapter.go` 侧集合**与改前完全相同**（不是行为变更）。

**偏离 3：§6 的调用预算数字用**第二笔**（只改本报告）提交订正**
- **为什么**：本轮提交（`784d7fb`）**之后**，并发 worker（PM 的独立复跑）把 HEAD 推进了（`0044c7c`）⇒ **无法 amend**（**不得 rebase / 回退**他人提交）⇒ 只能另起一笔**只改本报告**的订正提交。
- **改动范围**：**只有 `docs/handoff-item23-cookie-header-scope-report.md` 的 §5.1 / §6 两节**；**代码、用例、报告正文一字未动**；代码 / 用例 / 报告本体仍是**一笔**（`784d7fb`）。

### 5.2 未确证项（如实登记）

1. **真机复验未做**：本轮**不触网 / 不登录 / 不跑真机**（派工硬边界）⇒ 「按域收窄后上游是否出真实报价、`code=8` 是否消失」**尚未验证**，留给 PM 另派一轮真机轮。§2.2 的 25 → 12 是**按已归档实测清单推算**，**非本轮实测**。
2. **`scrubSecrets` 的「长度 < 6 不替换」门槛仍在**（既有防误伤策略，本轮**未动**）：**理论上**，长度 < 6 的 cookie 值若**单独**出现在错误文案里不会被替换成占位符（两处调用点同口径）。真实会话 cookie（`JSESSIONID` 等）值远长于 6 ⇒ 实际风险极低。要彻底封死需改 `scrubSecrets` 的**共享**策略 ⇒ **超出本轮范围**，登记在此，不在本轮擅自改。
3. **`ModeSidecarSearch` 路径本轮不受影响**：那条路径由 sidecar 在**浏览器上下文**里发请求（cookie 按域注入浏览器），本轮改的是 Go 侧**直接 POST**（`ModeSignThenPost`，是 `Mode` 的**零值**）。已核实：**仓库内没有任何生产代码给 `Mode` 赋值**（`grep` 只有定义、分支判断与两处测试）⇒ **真机路径就是本轮改的这条**。
4. **台账 / 用例集指针 / L4 golden 未碰**：`docs/progress-log.md`、仓库外的用例集指针、L4 golden 基准**均未动**（规格版本不动 ⇒ 基准不变 ⇒ 按派工不重跑；本轮**未改任何规格那五节引用的内容**）。

---

## 6. 调用预算（如实登记）

**统计口径**：逐轮清点（**不是估算**）。从开工到**代码 / 用例 / 报告提交完成（`784d7fb`）= 模型调用 36 轮 / 工具调用 49 次**；其后「§6 数字订正」阶段（提交后核对 + 4 处本节订正编辑 + 订正提交）= **+6 轮 / +6 次**；本条回执（`worker_done` 上报）= **+1 轮 / +1 次** ⇒ **本轮合计 43 轮 / 56 次**（清点误差约 ±1 轮）。

| 指标 | 实际 |
|---|---|
| **模型调用（轮次）** | **43**（其中 36 轮在 `784d7fb` 完成时） |
| **工具调用** | **56**（其中 49 次在 `784d7fb` 完成时） |

> **为什么有第二笔提交**：并发 worker（PM 的独立复跑）在本轮提交**之后**把 HEAD 推进了（`0044c7c`）⇒ **无法 amend**（不得 rebase / 回退他人提交）⇒ §6 的数字用一笔**只改本报告**的订正提交补上（见 §5.1 偏离 3）。代码 / 用例 / 报告本体仍是**一笔**（`784d7fb`）。

**没有超预算登记项**：派工未给本轮的调用预算上限（上一轮是「≤60 轮 / ≤90 次工具调用」），本轮实测**低于该量级**，但**不据此声称「未超预算」** —— 预算数字以上一轮派工为准，本轮派工未复述。

**花在哪儿的（不粉饰）**：
- **域判定与脱敏口径的事实核对**：`internal/credential/domain.go` / `internal/qunarlist/cookies.go` / `envelope.go` / `adapter.go` / `request.go` 逐个读原文，确认 owner 与既有判据（**没有凭印象写**）。
- **红-绿取证**：先写 4 个新用例 ⇒ 对**未改**的生产码跑一遍（3 个 FAIL，红）⇒ 改生产码 ⇒ 复跑（PASS）。
- **既有断言零改动核对**：本轮**没有改动任何既有测试用例**（只新增一个测试文件）⇒ 全量套件从基线 387/563 变成 391/567，差值恰为新增的 4 个用例。

---

## 7. 改动清单（提交用显式路径 `git add`，**未用 `git add -A`**）

| 文件 | 类型 |
|---|---|
| `internal/qunarlist/request.go` | 改 —— `post()` 收**已收窄的** cookie 集合（不再自己从 `cred` 全量转）；Cookie 头 = `cookieHeader(cookies)`；脱敏集合加「逐条 cookie 的值」 |
| `internal/qunarlist/adapter.go` | 改 —— `fetch()` 把 `input.Cookies` 传给 `post()`（同源）；脱敏集合改用 `cookieSecrets`；**删**死代码 `toSignCookies` |
| `internal/qunarlist/envelope.go` | 改 —— 新增未导出 helper `cookieSecrets`（整串 + 逐条值） |
| `internal/qunarlist/cookie_header_scope_test.go` | **新增** —— 4 个顶层离线用例（桩件全假值） |
| `docs/handoff-item23-cookie-header-scope-report.md` | **新增** —— 本报告 |
