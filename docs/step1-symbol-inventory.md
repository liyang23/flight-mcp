# Step 1 导出符号清单与口径对照表（测试侧引用基准）

> **这份文档是谁写的**：李阳-项目经理**汇编**（研发那份「导出符号清单」迟迟未回，为了不让测试侧 L1/L2 空等，PM 先按代码现状机械生成）。
> **研发已核对通过并认领**（2026-12-05）：用 `go doc -all` 逐包机器比对，**符号名无错项**（代码有清单缺的 0 条、清单多列的 0 条），抽查 `suggest.IndexEntry` / `suggest.Leg` / `suggest.Suggestion` 与代码逐字段一致，§2 对照表与 `apperr.KindCode` 逐条一致，§3 与 `price.bases` 一致。核对时补出 **7 个首版漏列的符号**（见 §1.1），已补入本文档。
> 研发提交相关实现后，PM 会按新 commit 更新这份文档。
> **它是什么**：**实现现状**的清单，不是口径。**口径一律以 `docs/spec/prd-flight-mcp.md`（PRD）为准**；本文只回答「现在代码里有什么、签名是什么、内部 kind 对外表现成什么」。
> **快照基线**：commit **`3b3d501`**（= **最近一笔改动 `internal/**` 的提交**，`git log -1 --format=%h -- internal/` 实测；该笔是 **F6 销账批次**（去哪儿低价库含税口径**判「不含税」**、对外 `priceBasis` 由 `tax_included` 改为 `tax_excluded`）：只改了 `internal/price/basis.go` 里 `qunar_lowprice` 的**常量取值**（`go doc` 只给**类型**不给**取值** ⇒ §1 代码块与 §5 指纹**均不变**），**已在 `main` 上**）。§1 由 `go doc -all ./internal/<包>` 机械生成。刷新时间：2026-12-06（**第三批 `58e38ea` 落地后的首次刷新**，共 15 个包，比上一版多 `internal/channelset`）；**2026-12-07 补齐刷新**（item 23 第 1 期）新增 `internal/sidecar` / `internal/qunarlist` 两节（来源 commit `1a74396`）⇒ 共 17 个包；**2026-12-07 二次刷新**（item 23）**重刷 4 个漂移小节**（`internal/apperr` / `internal/credential` / `internal/price` / `internal/qunarlist`）的代码块、**补建 `internal/cdp` 一节**、并把**全部小节的「来源 commit」行**前移 ⇒ **共 18 个包**，基线指针前移至 `55f62c1`（上一指针 `a71f06a` 已作废）；**2026-12-08 三次刷新**（item 23 收口批次）**重刷 `internal/price` 一节的代码块**（`d6f68e0` 把 `qunar_list` 对外口径改成 `tax_excluded` 后，`BasisComparable` / `QunarListPriceBasisConfirmed` 的包注释同步改写）**并把 3 个小节的「来源 commit」行**前移（`mcpserver` → `55b72a8`、`price` → `d6f68e0`、`qunarlist` → `d6f68e0`）⇒ **仍为 18 个包**，**基线指针前移至 `55b72a8`**（上一指针 `55f62c1` 已作废）。**2026-12-08 实测：18 包逐字节一致**（`go doc -all ./internal/<包>` 与 §1 各节代码块逐字节相等，18/18 差异 0 行；（逐包字节数 + sha256 见 §5）。**2026-12-08 四次刷新**（item 22 登录等待修复批次 `f39b276`）**重刷 `internal/cdp` 一节的代码块**（新增导出常量 `PassportLoginURL` + 落地页/判据注释改写）**并把该节「来源 commit」前移**（`ade1c7b` → `f39b276`）⇒ **仍为 18 个包**，**基线指针前移至 `f39b276`**（上一指针 `6fc9995` 已作废）。**2026-12-09 五次刷新 + 指针前移**（F6 销账批次 `63e465d`）：§1 `internal/price` 一节的代码块已在 U1 按 `go doc -all ./internal/price` 原始输出重刷（字节数 `16807` → **`18608`**、sha256 前 16 位 `9ad2e54f56b315ef` → **`2a6f0a971ddb6b40`**），**其余 17 节重刷后与既有内容逐字节相同** ⇒ **18/18 包逐字节一致**（复核**必须带 `./` 前缀**）；该笔提交落地后**基线指针 `f39b276` → `63e465d`**（上一指针 `f39b276` 已作废）、`internal/price` 一节「来源 commit」行**前移**（`d6f68e0` → `63e465d`）⇒ **仍为 18 个包**。
> ⚠️ **基线的含义**：`3b3d501` 之后 `internal/**` **若再改动**（`git log 3b3d501..HEAD -- internal/`），本文即刻过期。**2026-12-08 三次刷新**（item 23 收口批次）分两步把 §1 与当前 `internal/**` 对齐：① **重刷 `internal/price` 一节的代码块**（其余 17 节重刷后与既有内容**逐字节相同**，即无漂移）；② **3 个小节的「来源 commit」行**按 §5 口径（`git log -1 --format=%h -- <包> ':!*_test.go'`）前移 ⇒ **§1 全部 18 个小节的导出符号均与当前 `internal/**` 一致**。**该一致性只对 2026-12-09 这个时点负责**——**`internal/**` 一旦再动，本文即刻过期**；引用前请先确认基线 commit（复核方式见 §5）。上一版基线是 `f39b276`（2026-12-08 四次刷新时的指针），再上一版是 `55f62c1`（2026-12-07 二次刷新时的指针）、`a71f06a`（2026-12-06 刷新时的 `main` HEAD）、`c500ec7`（第一批验收点），均已作废。**2026-12-08 四次刷新**（item 22 登录等待修复批次 `f39b276`）：`internal/cdp` 一节的代码块按 `go doc -all ./internal/cdp` 原始输出重刷、该节「来源 commit」前移（`ade1c7b` → `f39b276`）⇒ **18/18 逐字节一致**（复核时**必须带 `./` 前缀**：裸路径 `go doc -all internal/coverage` 会命中 **Go 标准库的 `internal/coverage`**、不是本仓的包）。**2026-12-09 五次刷新**（F6 销账批次）：`internal/price` 一节代码块已按 `go doc -all` 原始输出重刷（新增三个导出符号）、其余 17 节逐字节相同 ⇒ **18/18 一致**；该笔提交落地后**基线指针 `f39b276` → `63e465d`**、`internal/price` 节「来源 commit」行前移（`d6f68e0` → `63e465d`）。上一版基线是 `6fc9995`（2026-12-08 基线指针前移那一版）。

## 0. 用法

- **测试侧 L1（渠道契约）/ L2（集成）**以 §1 的签名与 §2/§3 的对照表作引用基准——写用例时**照抄签名**，不要凭印象写参数名。
- **测试侧 L4（golden 比对）**的基准**不是** `skills/flight-price-planner/SKILL.md`（那是**实现物**），而是规格 `docs/spec/skill-flight-price-planner.md` 的 **§3.1 / §3.3 / §6 / §7.1 / §8** 五节——基准指针、PRD 参与条件与版本号见 **§6**。
- §1 由 `go doc -all ./internal/<包>` 机械生成（**原始输出**，任何人一条命令即可复现，见 §5），**结构体字段一并列出**；每包标注「该包非测试文件的最近改动 commit」。
- **快照基线 = `3b3d501`**（= **最近一笔改动 `internal/**` 的提交**，`git log -1 --format=%h -- internal/` 实测；**已在 `main` 上**；**第三批 `58e38ea` 已落地**，2026-12-06 刷新为该批次之后的首次刷新；**2026-12-07 又补齐 `internal/sidecar` / `internal/qunarlist` 两节**；**2026-12-07 二次刷新重刷 4 个漂移小节（`apperr` / `credential` / `price` / `qunarlist`）并补建 `internal/cdp` 一节 ⇒ 共 18 个包**；**2026-12-08 三次刷新重刷 `internal/price` 一节（`tax_excluded` 口径那笔 `d6f68e0`）并前移 3 个小节的「来源 commit」⇒ 仍 18 个包**；**2026-12-08 四次刷新重刷 `internal/cdp` 一节（`f39b276`：新增导出常量 `PassportLoginURL`）并前移该节「来源 commit」⇒ 仍 18 个包**；**2026-12-09 五次刷新重刷 `internal/price` 一节（`63e465d`：F6 低价库回填落点，新增三个导出符号）并前移该节「来源 commit」（`d6f68e0` → `63e465d`）⇒ 仍 18 个包**，**2026-12-09 实测 18 包逐字节一致**，见文首「快照基线」行）。研发提交后本文会跟着变；**引用前先确认基线 commit**——与手头代码对不上时，以 `go doc` 现场输出为准（并报 PM）。

---

## 1. 按包分组的导出符号清单

<!-- 由 go doc -all 生成；生成脚本见 §5 -->

### `internal/apperr`

来源 commit（该包非测试文件的最近改动）：`ade1c7b`

```
package apperr // import "flight-mcp/internal/apperr"

Package apperr 定义全服务统一的错误分类与错误载体。

本包是**唯一**的错误分类入口：对外的 errorType 一律由 KindCode 决定， 内部 kind 一律由 KindOf 决定，别处不写第二套映射。

# 内部 kind → 对外 errorType → 落哪个集合（PM 2026-12-05 定案）

    内部 kind            对外 errorType                     渠道级归属
    auth_required        CredentialRequired（诊断用）        channelsSkipped（reason=no_credential）
    credential_invalid   CredentialExpired                  channelsFailed（不重试）
    risk_control         ChallengeRequired                  channelsFailed（不重试）
    network              ChannelUnavailable（整体超时→Timeout） channelsFailed（可退避重试）
    http_status          ChannelUnavailable（429→RateLimited）channelsFailed（429 不重试）
    parse                ChannelUnavailable                  channelsFailed（结构变更，不重试）
    upstream             ChannelUnavailable                  channelsFailed（不重试）
    no_data              NoData（不是错误）                   不进失败集合 → dataEmpty=true
    invalid_input        InvalidArgument                     整体 ok=false
    not_found            NotFound                            整体 ok=false
    login_required       LoginRequired                       channelsFailed
    internal             Internal                            兜底

内部 kind **只活在 Go 侧**：响应里 errorType 字段只能是上表右列的 PRD §4.0 枚举值， 内部 kind 字符串绝不出现在
errorType 字段里（TC-AC4-11）。

# 分类优先级（风控优先，顺序不可调换）

 1. risk_control HTML 验证页 / HTTP 403 / 滑块 / code=7 / bstatus.code=10004 /
    challenge
 2. credential_invalid code=8 或登录页 HTML；凭证过期但上游没给明确信号时也归此类
 3. upstream code=-1 / bstatus.code=1999（签名校验失败）、bstatus.code=-50（上游参数校验失败）
 4. parse 上游响应结构变了（解析不出结构）
 5. http_status HTTP 状态码异常（429 单独给 RateLimited）
 6. network sidecar 未就绪 / 超时 / 网络不可达

重试策略：4xx、429、限流、人机验证一律不重试；只有 5xx、网络错误、超时可退避重试（恰好 2 次）。

上游同时给出风控信号与失效信号时**风控优先**（本包的分类顺序即体现这一点）。 PRD §4.0 的 errorType 枚举里没有
auth_required 这个值，不要自造。

本包是叶子包：不允许 import 其他 internal 包，避免包间循环依赖。

CONSTANTS

const (
	// KindAuthRequired 是「压根没有凭证」（凭证文件不存在、尚未 CDP 登录过）。
	KindAuthRequired = "auth_required"
	// KindCredentialInvalid 是「本地有凭证但上游会话失效」（上游 code=8 或返回登录页 HTML）。
	KindCredentialInvalid = "credential_invalid"
	// KindRiskControl 是风控拦截（code=7 / bstatus.code=10004 / 滑块 / x5 / HTTP 403）。
	KindRiskControl = "risk_control"
	// KindNetwork 是网络不可达 / **渠道级**超时（单次请求超时、该渠道连同重试与
	// 退避超过自身预算）。
	KindNetwork = "network"
	// KindTimeout 是**整体超时**（工具级墙钟耗尽、未取得任何渠道结果）。
	//
	// 它与渠道级超时**严格分开**：渠道级任何超时都归 KindNetwork，整体超时是
	// **聚合层**的判定（对外 `Timeout`）。若两者共用同一个内部 kind，同一个值就会
	// 同时描述两种含义（对外一个是 ChannelUnavailable、一个是 Timeout），诊断时
	// 分不开（李阳裁定 2026-12-05）。
	KindTimeout = "timeout"
	// KindHTTPStatus 是 HTTP 状态码异常（429 单独走 RateLimited）。
	KindHTTPStatus = "http_status"
	// KindParse 是上游响应结构变了（解析不出结构）。
	KindParse = "parse"
	// KindUpstream 是上游业务错误（签名校验失败 / 上游参数校验失败）。
	KindUpstream = "upstream"
	// KindNoData 是「渠道正常但确实无价」——不是错误。
	KindNoData = "no_data"
	// KindInvalidInput 是入参非法（日期格式、缺字段、参数越界）。
	KindInvalidInput = "invalid_input"
	// KindNotFound 是城市/机场解析不到。
	KindNotFound = "not_found"
	// KindLoginRequired 是需要人工登录（CDP 登录流程层面）。
	KindLoginRequired = "login_required"
	// KindInternal 是未预期的兜底分类。
	KindInternal = "internal"
)
    内部 kind：Go 侧的内部分类（PM 2026-12-05 定案）。

    这些字符串是**内部**的：它们只出现在 Go 侧与诊断用的 class 字段里， 绝不出现在响应的 errorType 字段（TC-AC4-11）。

const (
	ClassAuthRequired      = KindAuthRequired
	ClassCredentialInvalid = KindCredentialInvalid
	ClassRiskControl       = KindRiskControl
	ClassNetwork           = KindNetwork
	ClassTimeout           = KindTimeout
	ClassHTTPStatus        = KindHTTPStatus
	ClassParse             = KindParse
	ClassUpstream          = KindUpstream
	ClassNoData            = KindNoData
	ClassInvalidInput      = KindInvalidInput
	ClassNotFound          = KindNotFound
	ClassLoginRequired     = KindLoginRequired
	ClassInternal          = KindInternal
)
    分类（class）：渠道级失败的原因说明，取值与内部 kind 同一套词表。

    class 是**诊断字段**，不是 errorType：对外的 errorType 一律走 KindCode。 PRD §7.1
    里提到的细分（如签名校验失败）体现在 class 与错误文案上， 不另造 errorType 值。

const (
	ActionNone         = "none"
	ActionReauth       = "reauth"
	ActionManualVerify = "manual_verify"
	ActionRetryLater   = "retry_later"
	ActionFixInput     = "fix_input"
)
    用户可见的处置动作。

const ErrorTypeAllChannelsUnavailable = "AllChannelsUnavailable"
    对外 errorType 里**不由 KindCode 产生**的那一个值：「实际尝试的渠道非空且全部失败」 时由聚合层翻译出来的整体级
    errorType（PRD §4.0 的 `AllChannelsUnavailable` 行、 §7.1 的「全部渠道失败」行）。

    它**不是**渠道级失败、也不是内部 kind：渠道级失败各自有自己的 errorType （`ChannelUnavailable` /
    `RateLimited` / `ChallengeRequired` / `CredentialExpired`）， 一律由 KindCode
    决定；「全部渠道失败」是**整体级**判定，所以单独给一个具名常量， 免得聚合层到处硬写字面量。


VARIABLES

var (
	// ErrInvalidInput 入参非法（日期格式、缺字段、参数越界）。
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound 城市/机场解析不到。
	ErrNotFound = errors.New("not found")
	// ErrNoCredential 鉴权渠道尚未通过登录获取凭证（正常状态，不是故障）。
	ErrNoCredential = errors.New("no credential")
	// ErrNoData 渠道正常但该查询确实没有报价。
	ErrNoData = errors.New("no data")

	// ErrRiskControl 风控拦截：验证页、403、滑块、challenge。
	ErrRiskControl = errors.New("risk control")
	// ErrRateLimited 上游限流：HTTP 429 / 令牌桶耗尽。属于风控类，但对外给出更细的 errorType。
	ErrRateLimited = errors.New("rate limited")
	// ErrAuthRequired 需要登录或凭证已失效（上游 code=8 或登录页 HTML）。
	ErrAuthRequired = errors.New("auth required")
	// ErrLoginRequired 需人工登录且本服务不代为登录。
	// 登录走 skill 的 CDP 流程：服务打开内置浏览器页面，用户在页面里自己过滑块/验证码，服务只取 cookie 存本地。
	// 这是 CDP 登录流程层面的判定，渠道查询层不产生它。
	ErrLoginRequired = errors.New("login required")
	// ErrSignatureFailed 上游签名校验失败（内部问题）。
	ErrSignatureFailed = errors.New("signature failed")
	// ErrUpstreamParamError 上游参数校验失败（bstatus.code=-50）。
	ErrUpstreamParamError = errors.New("upstream param error")
	// ErrChannelUnavailable 渠道不可用（网络不可达 / 5xx / 单次请求超时 / sidecar 未就绪）。
	// 对外 errorType = ChannelUnavailable：渠道级失败，进 channelsFailed。
	ErrChannelUnavailable = errors.New("channel unavailable")

	// ErrTimeout **整体流程**超时（请求级预算耗尽，兜底级整体错误，不描述单个渠道）。
	// 对外 errorType = Timeout。渠道级的单次请求超时用 ErrChannelUnavailable
	// （PRD §4.0：ChannelUnavailable = 渠道网络异常 / 5xx / 超时；Timeout = 整体超时）。
	ErrTimeout = errors.New("timeout")
	// ErrUpstreamChanged 上游响应结构变了：能解析但关键字段缺失（禁止静默返回空）。
	ErrUpstreamChanged = errors.New("upstream changed")
	// ErrLoginAbandoned CDP 登录流程中用户放弃或超时。
	ErrLoginAbandoned = errors.New("login abandoned")
	// ErrLoginStateMissing 登录完成但没取到**登录态标志** cookie
	// （PRD §3.7.2 第 6 步：`.qunar.com` 上那 8 条标志不齐，或它们的域不覆盖列表页 host）。
	ErrLoginStateMissing = errors.New("login state missing")
	// ErrBrowserUnavailable 本机没有可用浏览器或调试端口起不来。
	ErrBrowserUnavailable = errors.New("browser unavailable")
	// ErrCredentialStoreUnwritable 凭证文件写不进去（不得降级为明文环境变量）。
	ErrCredentialStoreUnwritable = errors.New("credential store unwritable")
)
    哨兵错误：分类用，errors.Is 可判。

var (
	ErrCredentialInvalid    = ErrAuthRequired
	ErrHumanChallenge       = ErrRiskControl
	ErrSignatureInvalid     = ErrSignatureFailed
	ErrUpstreamUnavailable  = ErrChannelUnavailable
	ErrUpstreamParamInvalid = ErrUpstreamParamError
	ErrEmptyResult          = ErrNoData
)
    兼容既有文档与用例里的旧命名：与上面的哨兵是同一个值，errors.Is 行为一致。


FUNCTIONS

func ClassOf(err error) string
    ClassOf 取出错误的分类字符串（诊断用，不是对外 errorType）。

    取值与内部 kind 同一套词表：调用方拿到的 class 可以直接对应本包文档里的 「内部 kind → 对外
    errorType」表。ErrUpstreamChanged 归 parse、 ErrChannelUnavailable 归
    network、ErrRateLimited 归 http_status、 ErrTimeout 归 timeout（**整体级**，与渠道级超时的
    network 分开）。

func IsRetryable(err error) bool
    IsRetryable 判断错误是否允许退避重试：只有 5xx / 网络错误 / 超时可以。

func KindCode(err error) string
    KindCode 把错误映射成 PRD §4.0 的 errorType 枚举值。

    注意：风控类里 HTTP 429 与令牌桶限流映射成 RateLimited（PRD 要求给出 retryAfterSec）， 其余风控信号映射成
    ChallengeRequired；两者的 class 都是 risk_control。

func KindOf(err error) string
    KindOf 取出错误的内部 kind。

    优先看构造错误时写死的 class（httpx 已经能区分 network / http_status / parse / upstream
    这几类），否则按哨兵推导。

    kind 只活在 Go 侧与诊断字段里，绝不出现在响应的 errorType 字段（TC-AC4-11）。

func RetryAfterOf(err error) time.Duration
    RetryAfterOf 取出建议等待时长。

func UserMessage(err error) string
    UserMessage 把错误转成给用户看的一句话（不含凭证明文）。


TYPES

type Error struct {
	// Sentinel 是分类哨兵，供 errors.Is 判定。
	Sentinel error
	// Class 是对外暴露的分类字符串（见 Class* 常量）。
	Class string
	// Channel 是出问题的渠道 go_id，空表示不针对具体渠道。
	Channel string
	// Op 是操作名，例如 qunar_lowprice.get_async_price。
	Op string
	// Message 是面向用户的中文说明（不得含任何凭证明文）。
	Message string
	// Action 是建议的用户动作（见 Action* 常量）。
	Action string
	// RetryAfter 是建议的等待时长，零值表示不适用。
	RetryAfter time.Duration
	// Cause 是底层错误。
	Cause error
}
    Error 是带分类与上下文的业务错误。

func New(sentinel error, class, channel, op, message string) *Error
    New 构造一个分类错误。

func (e *Error) Error() string

func (e *Error) Unwrap() []error
    Unwrap 同时暴露分类哨兵与底层错误，使 errors.Is 对两者都成立。

func (e *Error) WithAction(action string) *Error
    WithAction 设置建议的用户动作。

func (e *Error) WithCause(err error) *Error
    WithCause 挂上底层错误。

func (e *Error) WithRetryAfter(d time.Duration) *Error
    WithRetryAfter 设置建议等待时长。

```

### `internal/cdp`

来源 commit（该包非测试文件的最近改动）：`f39b276`

```
package cdp // import "flight-mcp/internal/cdp"

Package cdp 实现「服务自己起浏览器 → 用户在弹出页面完成去哪儿登录 → 抓 cookie → 关浏览器删临时 profile」的 CDP
登录流程（PRD §3.7）。

硬约束（不可放宽）：

  - CDP 端口只监听 127.0.0.1；端口被占用时顺延，最多试 10 个，都不行 ⇒ browser_unavailable（C-9）。
  - 临时 profile 落在**仓库外**，流程结束（成功或失败）即删（C-10）。
  - cookie 明文只在本进程内存里流转；日志与错误里**不得**出现明文或片段（C-3 / C-4）。
  - 本包**不触网**：只连本机回环上的 CDP 端点，不请求任何上游。

本文件是**极简 WebSocket 客户端**（RFC 6455），只够与 Chrome DevTools 协议对话。

为什么自己写：本服务的依赖只有 jsonschema-go 与 MCP SDK，模块缓存里没有任何 WebSocket 库（gorilla / nhooyr /
x/net 都没有），而 CDP 的命令通道只走 WebSocket。 这里只实现 CDP 需要的那部分：文本帧、掩码、分片续帧、ping/pong。

只连回环地址（C-9）：调用方给的地址必须落在 127.0.0.1 / ::1 上。

CONSTANTS

const (
	// DefaultPort 是 CDP 端口起始值（与 config.DefaultCDPDebugPort 一致）。
	DefaultPort = 9222
	// DefaultPortLimit 是端口顺延上限：起始端口起的 10 个端口都占着 ⇒ browser_unavailable。
	DefaultPortLimit = 10
	// DefaultTimeout 是等待人工登录的**无活动**超时（5 分钟，PRD §3.7.3）。
	DefaultTimeout = 5 * time.Minute
	// DefaultPollInterval 是轮询间隔。
	DefaultPollInterval = time.Second
	// DefaultEndpointTimeout 是等 CDP 端点就绪的时限。
	DefaultEndpointTimeout = 20 * time.Second
	// DefaultLoginURL 是去哪儿**首页（业务页）**。
	//
	// ⚠️ 它**不是**生产默认落地页 —— 生产默认是 PassportLoginURL（见 NewRunner）。
	// 保留这个常量，是因为既有用例拿它当「业务页落地页」，覆盖路径② 的
	// 「落地页站点内换页 ⇒ login_state_missing」这条判据
	//（TestRunPathChangeOnLandingSiteStillStateMissing /
	//  TestRunLoginStateMissingWithoutLoginPageFrame）⇒ **既有断言一条不改**。
	DefaultLoginURL = "https://flight.qunar.com/"
	// PassportLoginURL 是去哪儿 **passport 登录页**（手机号 + 滑块 + 短信验证码）。
	//
	// PRD §3.7.2 第 4 步原文：「服务：打开去哪儿登录页（https://flight.qunar.com/
	// 或列表页对应登录入口）」⇒ **打开去哪儿 passport 登录页落在 PRD 已写范围内**
	// ⇒ 不改 PRD、不改对外契约。
	//
	// 为什么必须换（真机事实）：默认落地页 https://flight.qunar.com/ **匿名访问
	// 会 302 到 https://www.qunar.com/，而那个页面没有登录表单** ⇒
	// 「打开登录页 → 用户自行登录」这条链在默认落地页下**根本走不通**
	//（第 6 轮真机报告 §8；PM 实测并截图确认该页有手机号 + 验证码表单）。
	// 第 6 轮 worker 靠 FLIGHT_MCP_CHROME_PATH 临时指向 passport 页绕过 ⇒
	// **属规避，不是修复**。
	PassportLoginURL = "https://passport.qunar.com/passport/login.jsp"
	// EnvChromePath 指定 Chrome/Chromium 可执行文件（**只放路径**，不放任何凭证）。
	EnvChromePath = "FLIGHT_MCP_CHROME_PATH"
)

TYPES

type Options struct {
	// ChromePath 是浏览器可执行文件路径；空 = 自动探测。
	ChromePath string
	// Port 是 CDP 端口起始值。
	Port int
	// PortLimit 是端口顺延上限。
	PortLimit int
	// ProfileParent 是临时 profile 的父目录（必须在仓库外）；空 = 系统临时目录。
	ProfileParent string
	// Timeout 是等待人工登录的无活动超时。
	Timeout time.Duration
	// PollInterval 是轮询间隔。
	PollInterval time.Duration
	// EndpointTimeout 是等 CDP 端点就绪的时限。
	EndpointTimeout time.Duration
	// LoginURL 是打开的登录页。
	LoginURL string
}
    Options 是一次 CDP 登录的运行参数。

type Runner struct {
	// Has unexported fields.
}
    Runner 执行 CDP 登录流程。

func NewRunner(cfg config.Config) *Runner
    NewRunner 按进程配置造一个 CDP 登录执行器。

func (r *Runner) Run(ctx context.Context, ch channelid.ID) ([]credential.CookiePair, error)
    Run 执行一次 CDP 登录，返回抓到的 cookie 明文。

    返回的 cookie **不得**进日志或响应：调用方负责落盘（C-3 / C-4）。 四类失败按 apperr 的哨兵返回，调用方用
    apperr.KindCode 拿对外 errorType。

```

### `internal/channel`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package channel // import "flight-mcp/internal/channel"

Package channel 是渠道注册表：权威渠道常量、能力描述与适配器登记处。

标识本身由 internal/channelid 定义（叶子包），本包在其上提供三件事：

 1. 五个权威渠道常量（ChannelQunarLowprice 等），取值与 internal/channelid 对齐；
 2. 渠道能力描述（鉴权类别、是否实验渠道、报价粒度与含税口径）；
 3. 适配器的注册与查询骨架（Step 1 尚无任何真实实现）。

本包不重复定义价格口径：kind / priceBasis / note / 渠道标签一律取自 internal/price 的唯一常量表（PRD
§3.2：口径只写一处，不得各算一遍）。

# fliggy_intl_detail：常量在，但没有直连实现

该渠道（二期、C 类人机验证渠道）**保留**渠道常量：yaml 的 go_id 逐条对齐契约测试、 PRD §3.2 的固定值表、以及夹具目录 ID
都依赖它。本包**不**提供它的适配器类型、 适配器实现或直连 HTTP 通路——它的直连实现受 x5 人机验证阻断，属二期 sidecar 范围。
表达方式是「常量在、注册表里没有直连适配器」，不是「该渠道不存在」。

# coverage 的 skipped / failed 分界（Step 2+ 引用，PRD §4.1）

  - no_credential：压根没有凭证（凭证文件不存在、尚未 CDP 登录过） →
    coverage.channelsSkipped[]，reason=no_credential， 诊断
    errorType=CredentialRequired； **不进** channelsFailed，**不触发**
    AllChannelsUnavailable。
  - 本地有凭证但会话失效（上游 code=8 或返回登录页 HTML） →
    coverage.channelsFailed[]，errorType=CredentialExpired （PRD §4.0 的枚举里没有
    auth_required 这个值）； **不重试**，其余渠道的结果照常返回。 两种失效形态（失效 / 过期 / 未登录）映射到同一个
    errorType，不细分。
  - ok 不写死： 部分渠道 failed → ok=true，并在 channelsFailed[] 里逐条列出； 全部渠道失败 → ok=false
    + AllChannelsUnavailable； 全部无价或全部 skipped → ok=true + dataEmpty=true 且
    channelsFailed=[]（无数据不是错误）。

errorType 的映射沿用 internal/apperr（ErrNoCredential → CredentialRequired，
ErrAuthRequired → CredentialExpired），本包不另起一套映射。

CONSTANTS

const (
	// ChannelQunarLowprice 去哪儿免签名低价库（航线级聚合价）。
	ChannelQunarLowprice channelid.ID = channelid.QunarLowprice
	// ChannelQunarList 去哪儿登录态列表接口（B 类鉴权渠道）。
	ChannelQunarList channelid.ID = channelid.QunarList
	// ChannelFliggyDomestic 飞猪国内列表（免签名、免登录）。
	ChannelFliggyDomestic channelid.ID = channelid.FliggyDomestic
	// ChannelFliggyIntlCalendar 飞猪国际低价日历（延后，不在首批；免签名，强限流）。
	ChannelFliggyIntlCalendar channelid.ID = channelid.FliggyIntlCalendar
	// ChannelFliggyIntlDetail 飞猪国际明细 poller（二期 experimental；无常量以外的直连实现）。
	ChannelFliggyIntlDetail channelid.ID = channelid.FliggyIntlDetail
)
    五个权威渠道常量（与 internal/channelid 的常量逐条对齐）。

    注意：常量只声明渠道身份，不代表有直连实现；有没有直连适配器看注册表。


FUNCTIONS

func All() []channelid.ID
    All 返回全部比价渠道标识，顺序稳定（与 internal/channelid.All() 一致）。

func LabelOf(id channelid.ID) (string, bool)
    LabelOf 按渠道标识取渠道中文标签。


TYPES

type Adapter interface {
	// ID 返回该适配器负责的渠道标识。
	ID() channelid.ID
}
    Adapter 是渠道适配器的最小契约。

    Step 1 尚无任何实现：本包只给出注册与查询的骨架，不写任何假的渠道实现。 报价查询方法等各渠道的 HTTP 与解析实现到位后再补（Step
    2+）。

type AuthClass string
    AuthClass 是渠道的鉴权类别（PRD §3.1 的准入判据）。

const (
	// AuthClassNone 免凭证渠道：免签名、免登录，默认全开。
	AuthClassNone AuthClass = "none"
	// AuthClassCredential 需要用户凭证（B 类）：凭证就绪即启用，
	// 未就绪则安静缺席（属正常状态，不是故障）→ coverage.channelsSkipped[]，reason=no_credential。
	AuthClassCredential AuthClass = "credential"
	// AuthClassBrowserChallenge 浏览器人机验证渠道（C 类）：给 cookie 也没用，
	// 走二期 sidecar（fliggy_intl_detail）。
	AuthClassBrowserChallenge AuthClass = "browser_challenge"
)
type Capability struct {
	// ID 是渠道标识。
	ID channelid.ID
	// Label 是渠道中文标签（取自 price 包的唯一常量表）。
	Label string
	// AuthClass 是鉴权类别。
	AuthClass AuthClass
	// Experimental 标记二期 / 实验渠道：不进自动化验收，也不参与 cheapest 结论。
	Experimental bool
	// Kind 是报价粒度（取自 price 包的唯一常量表）。
	Kind price.Kind
	// PriceBasis 是含税口径（取自 price 包的唯一常量表）。
	PriceBasis price.PriceBasis
}
    Capability 描述一个渠道的能力与准入属性。

func Capabilities() []Capability
    Capabilities 返回全部渠道的能力描述，顺序稳定。

func CapabilityOf(id channelid.ID) (Capability, bool)
    CapabilityOf 按渠道标识取能力描述。

type PlaceQuerier interface {
	// Places 解析城市名或三字码，返回该地点的码条目列表。
	// 查不到时返回空列表且没有错误（那是「查不到」不是「失败」）。
	Places(ctx context.Context, keyword string) ([]geo.Airport, error)
}
    PlaceQuerier 是渠道的**地点（城市 / 机场码）解析**能力。

    它服务 search_airports（PRD §4.3）：那里要给 IATA 码与各平台自有码， 不是比价渠道，因此不进 coverage 四集合。

type Querier interface {
	// Query 查一次报价。入参出参契约见 internal/price 的 QueryRequest / QueryResult。
	//
	// 返回值语义：
	//   - Quotes 非空：该渠道查到了有价的报价；
	//   - Quotes 为空且 err 为 nil：渠道正常但这次没价（不是错误）；
	//   - err 非 nil：渠道级失败，分类一律走 internal/apperr。
	Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error)
}
    Querier 是渠道的**报价查询**能力（聚合层通过注册表拿它，不认识任何具体渠道）。

    它**单独于 Adapter 定义**：Adapter 只承诺渠道身份（最小契约，已入库的注册表 用例只实现了 ID()），Querier
    由具备直连实现的渠道适配器**结构化**满足—— 聚合层因此只认「能不能查价」这件事，不需要知道那个渠道是飞猪还是去哪儿、 也不需要 import
    任何具体渠道子包。

    实现方是 internal/channel/fliggy 与 internal/channel/qunar；装配（谁被登记） 由装配层负责，见
    internal/channelset。

type Registry struct {
	// Has unexported fields.
}
    Registry 是渠道注册表：登记适配器并按渠道标识查询。

    零值不可用，请用 NewRegistry 创建。

func NewRegistry() *Registry
    NewRegistry 返回一个空注册表。

func (r *Registry) Lookup(id channelid.ID) (Adapter, bool)
    Lookup 按渠道标识查适配器；没有登记直连适配器时返回 false。

    fliggy_intl_detail 恒查不到直连适配器：常量在，但直连实现属二期 sidecar 范围。

func (r *Registry) PlaceQuerierOf(id channelid.ID) (PlaceQuerier, bool)
    PlaceQuerierOf 按渠道标识取地点解析能力；该渠道没有直连实现时返回 false。

func (r *Registry) QuerierOf(id channelid.ID) (Querier, bool)
    QuerierOf 按渠道标识取报价查询能力；该渠道没有直连实现时返回 false。

func (r *Registry) Register(a Adapter) error
    Register 登记一个适配器。

    渠道标识未知、适配器为空、同一渠道重复登记都返回 apperr.ErrInvalidInput。

    适配器**若**实现了 Querier / PlaceQuerier，登记时一并登记对应能力 （结构化满足：不需要在 Adapter
    接口上声明这两个方法，已入库的注册表用例 只实现 ID() 也照样能登记）。

func (r *Registry) Registered() []channelid.ID
    Registered 返回已登记直连适配器的渠道标识，顺序稳定（按 All() 的顺序）。
```

### `internal/channel/fliggy`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package fliggy // import "flight-mcp/internal/channel/fliggy"

Package fliggy 是飞猪渠道适配器（国内线）：免签名、免登录。

渠道标识是 fliggy_domestic（internal/channelid 的权威常量）。

# 覆盖的两个上游接口（reference/channel-facts.yaml）

    https://sjipiao.alitrip.com/city_search.do    城市名 → 飞猪城市码（JSONP 包裹）
    https://sjipiao.fliggy.com/searchow/search.htm 城市 + 日期 → 完整航班列表

# 口径要点（都是实测事实，不是设计选择）

  - 飞猪城市码**不是 IATA**（西安 = SIA，IATA 是 XIY；东京 TYO、首尔 SEL）： 直接把 IATA
    码传上去，上游会回「出发城市三字码或到达城市三字码查不到城市信息」。 所以本包的主入口先走 city_search.do
    把中文名解析成飞猪城市码，再拼搜索参数。
  - searchow 的 depCityName / arrCityName **必须传中文名**，传错会城市校验失败。
  - Referer **必须动态拼**（带 tripType/depCity/arrCity/depDate 的结果页 URL），
    用固定站点根会被拒（yaml 的 headers_note）。
  - 价格按 **PRD 两级**回退：price → ticketPrice（两个字段都可能是数字，也可能是字符串）。
    buildPrice 是**航司舱位基准价（不含附加费）**（PRD §3.3）：**不作对外总价** （PM 裁定
    2026-12-06，否则用户看到的总价会低于真实到手价），只作独立字段返回， **不参与排序**（AC-2.3），也**不可用于跨渠道比价**。
  - 飞猪国内**没有单独的税费字段**：对外总价就是上游给的那个到手价， 票面/税的拆分拿不到 ⇒ tax = 0、priceBreakdownKnown
    = false。
  - **含税口径已于 2026-12-12 实测确证为「不含税」**（PRD §3.3 脚注 ①）：
    对外总价是**票面价**（不含机建与燃油）；本包不宣称含税， priceBasis 由 internal/price
    的唯一常量表给出（当前 tax_excluded）， 结论与验证方法见 docs/fliggy-price-basis.md
    （一手证据：docs/handoff-fliggy-v2-price-basis-report.md）。

# 并发

渠道内串行（httpx 客户端的并发闸门 MaxConcurrency 恒为 1）、渠道间并发由聚合层保证 （PRD
§7.3：同一渠道的请求必须串行，不同渠道之间可并发）。

# 错误分类

本包**不自己造 HTTP 层分类**：5xx / 4xx / 429 / 403 / HTML 验证页全部由 internal/httpx
判定。本包只补两处上游特有的信号：

  - x5 风控 punish 链路（JSON 体里的 _____tmd_____ / FAIL_SYS_USER_VALIDATE）： →
    apperr.ErrRiskControl（对外 ChallengeRequired，不重试）；
  - 上游 errorMsg 文案：城市解析不到 → NotFound；查不到航班 → 无数据（不是错误）； 其余 → 上游参数错误。

CONSTANTS

const (
	// CitySearchURL 是飞猪城市码解析接口。
	CitySearchURL = "https://sjipiao.alitrip.com/city_search.do"
	// SearchURL 是飞猪国内航班列表接口。
	SearchURL = "https://sjipiao.fliggy.com/searchow/search.htm"
	// ResultPageURL 是 searchow 的动态 Referer 的前缀（yaml 的 headers 段）。
	ResultPageURL = "https://sjipiao.fliggy.com/homeow/trip_flight_search.htm"
	// CacheTTL 是城市码缓存的存活时间。
	//
	// 对齐 PRD §3.5 的渠道 TTL（fliggy_domestic 5 分钟）。
	CacheTTL = 5 * time.Minute
)

TYPES

type Adapter struct {
	// Has unexported fields.
}
    Adapter 是飞猪渠道适配器。

    零值不可用，请用 New 构造。

func New(cfg httpx.Config, opts httpx.Options) *Adapter
    New 构造飞猪适配器（**不带**城市码缓存）。

    硬约束（PRD §7.2 / §7.3）：
      - Retries 固定为 2：只对 5xx / 网络错误 / 超时退避重试恰好 2 次； 4xx、限流、人机验证一律不重试（判定在
        internal/httpx 与 internal/apperr）。
      - MinInterval 固定为 300ms（yaml 的 client_min_interval_seconds）。
      - MaxConcurrency 固定为 1：渠道内串行。

    传入 cfg 里 Retries / MinInterval 为 0（未设置）时按上述默认值补齐。

func NewWithCache(cfg httpx.Config, opts httpx.Options, cache *CityCache) *Adapter
    NewWithCache 构造带城市码缓存的飞猪适配器。

    cache 为 nil 时不缓存（每次都打上游）。聚合层用 NewCityCache 建一个共享缓存传进来。

func (a *Adapter) CitySearch(ctx context.Context, keyword string) ([]geo.Airport, error)
    CitySearch 解析城市名，返回飞猪的城市码条目。

    上游是 city_search.do，响应是 **JSONP 包裹**（callback=cb），也可能直接给纯 JSON， 两种都兼容：解析交给
    internal/geo 的唯一实现（ParseFliggyCities）。

    查不到（result 为空数组）返回空切片且无错误——那是「查不到」不是「失败」。 入参为空返回 apperr.ErrInvalidInput。

func (a *Adapter) ID() channelid.ID
    ID 返回渠道标识（fliggy_domestic）。

func (a *Adapter) Places(ctx context.Context, keyword string) ([]geo.Airport, error)
    Places 解析城市名或三字码，返回飞猪侧的码条目（实现 internal/channel.PlaceQuerier）。

    飞猪的城市码**不是 IATA**（西安 = SIA，IATA 是 XIY），调用方要用它去查价时 必须用这里给出的码（PRD §4.3 的硬要求）。

func (a *Adapter) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error)
    Query 查一条航线的报价（实现 internal/channel.Querier）。

    飞猪国内是**按日**接口（searchow 一次一天），所以多日期请求在这里**串行**地 逐日查（PRD
    §7.3：同一渠道的请求必须串行；渠道内并发恒为 1）。

    返回值语义：
      - Quotes 非空：查到了有价的航班；
      - Quotes 为空且 err 为 nil：渠道正常但这天没航班（不是错误）；
      - err 非 nil：渠道级失败，分类一律走 internal/apperr。

func (a *Adapter) ResolveCity(ctx context.Context, keyword string) (City, error)
    ResolveCity 把城市名或三字码解析成飞猪城市码 + 中文名。

    规则（对齐参考实现 reference/python/qunar_flight/fliggy_client.py 的 resolve_city）：

      - 入参为空 → apperr.ErrInvalidInput；
      - 纯三字母大写 ASCII：仍走 city_search.do 反查中文名；**查不到就采信这个码** （码当名字用），随后 searchow
        若认不出这个码，上游会回「查不到城市信息」， 本包如实映射成 apperr.ErrNotFound；
      - 中文名：优先**名称精确匹配**的那一条；都没有就取第一条；
      - 一条都查不到 → apperr.ErrNotFound（PRD §4.0：城市/机场解析不到）。

    上游本身失败（5xx / 结构变更）时**如实报错**，不吞掉（与参考实现的差异已记在交付说明里）。

func (a *Adapter) SearchOW(ctx context.Context, dep, arr, date string, roundTrip bool) (SearchResult, error)
    SearchOW 查某条航线某天的完整航班列表。

    参数 dep / arr 是**中文城市名或飞猪城市码**；本包会先经 city_search.do 解析成 飞猪城市码与中文名（searchow 的
    depCityName / arrCityName 必须传中文名）。

    返回值：
      - 上游报「查不到城市信息」→ apperr.ErrNotFound（PRD §4.0：城市/机场解析不到）；
      - 上游报「没有查询到满足您筛选条件的航班」或 data.flight 为空 → **空列表、无错误** （那是「没查到价」，不是失败）；
      - 响应结构对不上 → apperr.ErrUpstreamChanged（绝不静默返回空）。

type City struct {
	// Code 是飞猪城市码。
	Code string
	// Name 是中文城市名：searchow 的 depCityName / arrCityName 必须传它（yaml 的 notes）。
	Name string
}
    City 是飞猪的城市码。

    关键点：**飞猪城市码不是 IATA**（西安 = SIA，IATA 是 XIY；东京 TYO、首尔 SEL）。 把 IATA 码直接传进
    searchow，上游会回「出发城市三字码或到达城市三字码查不到城市信息」。

type CityCache struct {
	// Has unexported fields.
}
    CityCache 是城市码解析结果的进程内缓存。

    存在的理由：searchow 必须同时带飞猪城市码与中文城市名，每次查询都要先过一遍
    city_search.do；缓存后同一城市的重复查询不再打上游（yaml 的 implementation_notes： 「参照实现用
    min_interval=0.3s 的客户端限速」）。

    缓存里只有城市码与中文名，**不含任何凭证**，也不含报价。

    零值不可用，请用 NewCityCache 构造；nil 的 *CityCache 全部方法安全（不缓存）。

func NewCityCache(ttl time.Duration) *CityCache
    NewCityCache 构造城市码缓存。

    ttl <= 0 时用 CacheTTL（5 分钟，对齐 PRD §3.5 的渠道 TTL）。

func (c *CityCache) Get(key string) (City, bool)
    Get 取缓存里的城市；没有或已过期时返回 false。

    nil 接收者安全（视为没有缓存）。

func (c *CityCache) Put(key string, city City)
    Put 写入城市。

    nil 接收者安全（直接丢弃）。

type Flight struct {
	// FlightNo 是航班号（如 "CZ8853"）。
	FlightNo string
	// Airline 是航司名（取自 data.aircodeNameMap，取不到时退回航司码）。
	Airline string
	// AirlineCode 是航司码。
	AirlineCode string
	// DepAirport / ArrAirport 是出发/到达机场三字码。
	DepAirport string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
	// DepAirportName / ArrAirportName 是机场名（取自 data.airportMap，取不到时退回三字码）。
	DepAirportName string
	// ArrAirportName 是到达机场名。
	ArrAirportName string
	// DepTerminal / ArrTerminal 是航站楼（可能为空串或 "--"）。
	DepTerminal string
	// ArrTerminal 是到达航站楼。
	ArrTerminal string
	// DepTime / ArrTime 是原始起降时刻文本（"YYYY-MM-DD HH:MM:SS"）。
	DepTime string
	// ArrTime 是原始到达时刻文本。
	ArrTime string
	// Stops 是经停次数（0 = 直飞；取不到按 0 处理）。
	//
	// 来源是上游的**真实字段** data.flight[].stop（上游给的是数字）。
	//
	// 解析不出时保持零值 —— ⚠️ Stops 是**普通 int、没有「未知」表示位**，
	// 所以「解析不出」与「真的是 0（直飞）」对外**不可分辨**
	// （对外形态是 int，与 PRD §3.2 的样例一致；本条是既有行为，本次修复未改）。
	Stops int
	// FlightType 是机型。
	FlightType string
	// Cabin 是舱位名（cabin.specialType，如「经济舱」）。
	Cabin string
	// PriceCents 是对外总价（成人 1 人单程，分）。
	PriceCents int64
	// HasPrice 表示 PriceCents 是否有意义。
	//
	// false = 这条航班没给出可用价格（price / ticketPrice 两个字段都拿不到 / 不是数字）。
	//
	// 注意：**buildPrice 不参与判定**（PM 裁定 2026-12-06），只有它 ⇒ 仍然是 false。
	HasPrice bool
	// PriceSource 说明 PriceCents 取自哪个字段（price / ticketPrice 两级）。
	PriceSource string
	// BuildPriceCents 是航司舱位基准价（分）。
	//
	// **不参与排序**（AC-2.3），**不作对外总价**（PM 裁定 2026-12-06），
	// 也**不可用于跨渠道比价**：它是航司舱位基准价、**不含附加费**（PRD §3.3），
	// 与到手价不是一个口径。
	BuildPriceCents int64
	// HasBuildPrice 表示 BuildPriceCents 是否有意义。
	HasBuildPrice bool
	// Discount 是上游给的折扣原文（如 "8.5"）。
	//
	// **只保留原样**：PRD §3.3 说「折扣百分比（12 = 12% 折）」，
	// yaml 说「形如 8.5」，两种读法都能自圆其说，判不准就不给语义（未确证项）。
	Discount string
	// DurationMin 是飞行时长（分钟）；起降时刻缺失或异常时为 nil（表达「未知」）。
	DurationMin *int
	// IsTransfer 标记这条是**中转方案**（两段及以上）。
	IsTransfer bool
	// Segments 是**各航段**（中转方案 2 段；直飞/经停 1 段）。
	//
	// 每段有自己的航班号/机场/时刻/时长；`Stops` 是**总经停次数**（各段之和）。
	Segments []Segment
	// TransferCities 是**中转城市名**（中转方案非空；直飞为空）。
	TransferCities []string
}
    Flight 是一条归一化后的飞猪航班。

    金额一律整数分（internal/price 的口径：内部用分）。

func (f Flight) Quote(date string, observedAt time.Time) (price.Quote, error)
    Quote 把这条航班盖成归一化报价（internal/price 的口径常量表是唯一口径源）。

    kind / priceBasis / note / 渠道标签都取自 internal/price，本包不另写一套； comparable 由
    price.QuoteComparable 按公式推导，本包不参与判定。

    飞猪国内**没有单独的税费字段**：对外总价就是上游给的那个到手价 （只来自 cabin.price / cabin.ticketPrice
    两级；**buildPrice 不作对外价**）， 票面/税的拆分拿不到，所以 fare = total、tax =
    0、priceBreakdownKnown = false。

    没有价格的航班返回 apperr.ErrNoData（那是「没查到价」，不是失败）。

type SearchResult struct {
	// Flights 是归一化后的航班列表（按上游顺序）。
	Flights []Flight
	// DepCity / ArrCity 是本次实际用的飞猪城市码与中文名。
	DepCity City
	ArrCity City
	// Date 是出行日期 YYYY-MM-DD。
	Date string
	// RoundTrip 标记本次是否按往返查。
	RoundTrip bool
}
    SearchResult 是一次 searchow 查询的结果。

func (r SearchResult) Quotes(observedAt time.Time) ([]price.Quote, error)
    Quotes 把有价的航班盖成归一化报价（无价的航班不出现，PRD §3.2：不留 null 占位）。

type Segment struct {
	FlightNo    string
	Airline     string
	AirlineCode string
	DepAirport  string
	DepTerminal string
	DepTime     string
	ArrAirport  string
	ArrTerminal string
	ArrTime     string
	DurationMin *int
	Aircraft    string
	Stops       int
	Cabin       string
	PriceCents  int64
	HasPrice    bool
}
    Segment 是一个航段（中转方案的一段，或直飞的那一段）。
```

### `internal/channel/qunar`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package qunar // import "flight-mcp/internal/channel/qunar"

Package qunar 是去哪儿渠道适配器：免签名、免登录的机场码解析与航线级最低价查询。

渠道标识是 qunar_lowprice（internal/channelid 的权威常量）。

# 覆盖的两个上游接口（reference/channel-facts.yaml）

    /touch/api/suggest                   城市名 → 机场码（type=1 城市聚合码 / type=7 单个机场）
    /lowFlightInterface/api/getAsyncPrice 航线 + 日期 → 当日航线级最低价

# 口径要点（都是实测事实，不是设计选择）

  - 低价库只认**机场三字码**组成的 flightCode（<出发IATA>_<到达IATA>_<日期>）。 传城市聚合码（BJS）或城市义的
    SHA 会全部 MISS（yaml 的 flight_code_rules）。 所以本包的主入口先解析机场码，再拼
    flightCode——不把城市码直接送进低价库。
  - 单次请求最多 25 条 flightCode（BatchLimit）。超限部分被服务端**静默丢弃**
    （不报错、不返回，表现为该条无价），所以本包自己按 25 切分，绝不一次发超量。
  - price 字段是**字符串**（"310"），转不成整数一律按「无价」处理：不 panic、 不当成 0、不当成失败（yaml 的 errors 段
    + price_garbage 夹具）。
  - 响应缺 data / asyncResultMap 是**上游结构变更**，显式报 apperr.ErrUpstreamChanged，
    绝不静默变成空结果（PRD §3.2 / httpx 的硬约束）。
  - 低价库**不覆盖新机场**（PKX 大兴 / PVG 浦东 / TFU 天府），价格会系统性偏高； 该事实由 internal/price 的固定
    note 文案承载，本包不另造文案。

# 并发

渠道内串行（httpx 客户端的并发闸门 MaxConcurrency 恒为 1）、渠道间并发由聚合层保证 （PRD
§7.3：同一渠道的请求必须串行，不同渠道之间可并发）。

# 错误分类

本包**不自己造分类**：HTTP 状态码、业务码（code=7/8/-1、bstatus.code=10004/1999/-50）、 风控页与登录页 HTML
全部由 internal/httpx 判定，本包只把渠道标识补到错误上。

CONSTANTS

const (
	// SuggestURL 是去哪儿城市/机场码解析接口。
	SuggestURL = "https://m.flight.qunar.com/touch/api/suggest"
	// PriceURL 是去哪儿低价库（航线级聚合价）接口。
	PriceURL = "https://m.flight.qunar.com/lowFlightInterface/api/getAsyncPrice"
	// BatchLimit 是单次请求的 flightCode 条数上限。
	//
	// 取 25：参考实现的 BATCH_LIMIT=25，yaml 记录的实测上限是 30，按 25 保守切分。
	// 超限部分被服务端静默丢弃，所以切分是**必须**的，不是优化。
	BatchLimit = 25
	// MaxFlightCodes 是单次查询允许展开的 flightCode 总数上限。
	//
	// all_airports 会把请求数按「出发机场数 × 到达机场数 × 日期数」放大，
	// 必须设上限（yaml 的 implementation_notes）。100 条 = 4 批 × 25 条，
	// 按 0.3 秒最小间隔约 1.2 秒出站，给工具级 15 秒墙钟留足余量。
	//
	// 取值是实现侧的保守上限，PRD / yaml 未给该数字；超限会显式报告
	// （QueryResult.Truncated / DroppedCombinations），不静默截断。
	MaxFlightCodes = 100
	// CacheTTL 是机场码枚举缓存的存活时间。
	//
	// 对齐 PRD §3.5 的渠道 TTL（qunar_lowprice 15 分钟）。
	CacheTTL = 15 * time.Minute
)

FUNCTIONS

func FlightCode(depAirport, arrAirport, date string) string
    FlightCode 拼装低价库要求的 flightCode：<出发机场IATA>_<到达机场IATA>_<YYYY-MM-DD>。

    必须是**机场三字码**：传城市聚合码（BJS）或城市义的 SHA 会全部 MISS。

func ParseFlightCode(code string) (depAirport, arrAirport, date string, ok bool)
    ParseFlightCode 拆解 flightCode，返回出发机场码、到达机场码与日期。

    形态不对时 ok=false。


TYPES

type Adapter struct {
	// Has unexported fields.
}
    Adapter 是去哪儿渠道适配器。

    零值不可用，请用 New 构造。

func New(cfg httpx.Config, opts httpx.Options) *Adapter
    New 构造去哪儿适配器（**不带**机场码枚举缓存）。

    硬约束（PRD §7.2 / §7.3）：
      - Retries 固定为 2：只对 5xx / 网络错误 / 超时退避重试恰好 2 次； 4xx、限流、人机验证一律不重试（该判定在
        internal/httpx 与 internal/apperr 里）。
      - MinInterval 固定为 300ms（yaml 的 client_min_interval_seconds）。
      - MaxConcurrency 固定为 1：渠道内串行。

    传入 cfg 里 Retries / MinInterval 为 0（未设置）时按上述默认值补齐。

func NewWithCache(cfg httpx.Config, opts httpx.Options, cache *Cache) *Adapter
    NewWithCache 构造带机场码枚举缓存的去哪儿适配器。

    cache 为 nil 时不缓存（每次解析都打上游）。聚合层用 NewCache 建一个共享缓存传进来， all_airports
    场景才不会把请求数放大成平方级（yaml 的 implementation_notes）。

func (a *Adapter) GetAsyncPrice(ctx context.Context, flightCodes []string) (map[string]int64, error)
    GetAsyncPrice 按 flightCode 列表批量查最低价。

    返回 flightCode → 总价（分）：
      - **缺 key** 表示该条无价（低价库没有这条航线），不是失败；
      - 有 key 但转不成整数（空串 / null / 非法串）也按无价处理，不 panic、不当成 0。

    内部按 BatchLimit（25）切分逐批发：超限部分会被服务端**静默丢弃**（不报错、 表现为该条无价），所以切分是必须的行为。

func (a *Adapter) ID() channelid.ID
    ID 返回渠道标识（qunar_lowprice）。

func (a *Adapter) Places(ctx context.Context, keyword string) ([]geo.Airport, error)
    Places 解析城市名或机场三字码，返回去哪儿侧的码条目（实现 internal/channel.PlaceQuerier）。

    去哪儿给的是城市聚合码与机场三字码（PRD §4.3：placeType 取 city / airport / other）。

func (a *Adapter) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error)
    Query 查一条航线的报价（实现 internal/channel.Querier）。

    去哪儿低价库是**按航线组合**接口：一次请求可带多个日期（flightCode 里带日期）， 所以这里的日期列表是一次发出去的，不是逐日循环。

    返回值语义：
      - Quotes 非空：查到了有价的航线；
      - Quotes 为空且 err 为 nil：渠道正常但这次没价（不是错误，不是失败）；
      - err 非 nil：渠道级失败，分类一律走 internal/apperr。

func (a *Adapter) QueryPrices(ctx context.Context, dep, arr string, dates []string, allAirports bool) (QueryResult, error)
    QueryPrices 查一批日期的最低价（组合入口：先解析机场码，再查价）。

    allAirports 为 true 时展开两个城市下的**所有**机场组合（同城多机场必须展开， 否则低价库查不到新机场会系统性偏高，PRD §3.4
    前提 3）； 为 false 时只查主机场码（城市聚合码优先）。

    返回值里 Truncated / DroppedCombinations 如实报告被 MaxFlightCodes 上限截掉的组合，
    不静默截断。查不到城市返回 apperr.ErrNotFound；日期非法返回 apperr.ErrInvalidInput。

func (a *Adapter) Suggest(ctx context.Context, keyword string) ([]geo.Airport, error)
    Suggest 解析城市名或机场三字码，返回该城市下的机场码列表。

    上游是 /touch/api/suggest，可能返回纯 JSON 也可能返回 JSONP，两种都兼容； 解析交给 internal/geo
    的唯一实现（ParseQunarSuggest）。

    查不到（places 为空数组）返回空切片且无错误——那是「查不到」不是「失败」。 入参为空返回 apperr.ErrInvalidInput。

type Cache struct {
	// Has unexported fields.
}
    Cache 是机场码枚举（suggest 结果）的进程内缓存。

    存在的理由：all_airports 会把「出发城市 × 到达城市」的机场组合两两展开， 每次都重新解析会让上游请求数放大成平方级（yaml 的
    implementation_notes： 「all_airports 语义会让请求数平方级放大，要设上限并复用机场枚举缓存」）。

    缓存里只有机场码与展示名，**不含任何凭证**，也不含报价。

    零值不可用，请用 NewCache 构造；nil 的 *Cache 全部方法安全（不缓存）。

func NewCache(ttl time.Duration) *Cache
    NewCache 构造机场码枚举缓存。

    ttl <= 0 时用 CacheTTL（15 分钟，对齐 PRD §3.5 的渠道 TTL）。

func (c *Cache) Get(key string) ([]geo.Airport, bool)
    Get 取缓存里的机场码列表；没有或已过期时返回 false。

    nil 接收者安全（视为没有缓存）。

func (c *Cache) Put(key string, airports []geo.Airport)
    Put 写入机场码列表。

    nil 接收者安全（直接丢弃）。

type LowPrice struct {
	// FlightCode 是这条价对应的 flightCode（<出发>_<到达>_<日期>）。
	FlightCode string
	// DepAirport 是出发机场三字码。
	DepAirport string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
	// Date 是出行日期 YYYY-MM-DD。
	Date string
	// TotalCents 是成人 1 人单程总价（分）。
	TotalCents int64
	// HasPrice 表示是否真的查到了价。
	//
	// false = 该条无价（低价库没这条航线，或该条 price 字段转不成整数）。
	// **不是错误**：低价库不覆盖新机场与冷门航线，无价是常态。
	HasPrice bool
}
    LowPrice 是一条航线级最低价（去哪儿低价库的归一化结果，金额一律整数分）。

    它是**航线级聚合价**：没有航班号、没有时刻，也不对应某一条具体航班 （yaml 的 granularity：「当日该机场组合的最低价」）。

func (p LowPrice) Quote(observedAt time.Time) (price.Quote, error)
    Quote 把这条最低价盖成归一化报价（internal/price 的口径常量表是唯一口径源）。

    kind / priceBasis / note / 渠道标签都取自 internal/price，本包不另写一套； comparable 由
    price.QuoteComparable 按公式推导，本包不参与判定。

    低价库给的是**含税的航线级聚合价**，但拿不到票面/税的拆分， 所以 fare = total、tax = 0、priceBreakdownKnown
    = false（PRD §3.2 的约定）。

    **无价条目不是报价**（PM 裁定 2026-12-06，对齐飞猪侧 Flight.Quote）： HasPrice=false 时返回
    apperr.ErrNoData，**绝不**盖出 totalPrice=0 的报价。 PRD §3.2 第 211 行：任何渠道都必须能给出
    totalPrice；无价时该条目不出现、 不留 null 占位。ErrNoData 是**已有**的 kind，不新增分类、不新增对外
    errorType。

type QueryResult struct {
	// Prices 是按日期升序的最低价列表；某日全部无价时该条的 HasPrice 为 false。
	Prices []LowPrice
	// FlightCodesQueried 是本次实际发给上游的 flightCode（用于回显「查了哪些机场组合」）。
	FlightCodesQueried []string
	// DepAirports / ArrAirports 是本次实际查过的机场码。
	DepAirports []string
	ArrAirports []string
	// Truncated 表示触发了 MaxFlightCodes 上限，部分机场组合没查。
	//
	// 为 true 时必须把这件事透出（coverage.partial + note），不得静默截断。
	Truncated bool
	// DroppedCombinations 是被上限截掉的机场组合数。
	DroppedCombinations int
}
    QueryResult 是一次低价查询的结果。
```

### `internal/channelid`

来源 commit（该包非测试文件的最近改动）：`c945c8e`

```
package channelid // import "flight-mcp/internal/channelid"

Package channelid 定义全服务唯一的渠道标识。

标识口径来自 reference/channel-facts.yaml 的 meta.go_id_map： 事实标识 name → Go 侧
go_id（常量名 / JSON 输出字段 / 夹具目录 ID）。 唯一 name 与 go_id 不同的是 fliggy_intl_poller →
fliggy_intl_detail。

本包是叶子包：不允许 import 其他 internal 包，避免包间循环依赖。

CONSTANTS

const AirportSuggestSource = "qunar_airport_suggest"
    AirportSuggestSource 是机场码解析的来源名。

    它**不是比价渠道**：落在 internal/geo 与 search_airports， 不进 channelsQueried /
    channelsSucceeded / channelsSkipped / channelsFailed，也没有渠道 ID。


FUNCTIONS

func Valid(id ID) bool
    Valid 判断 id 是否是已登记的比价渠道。


TYPES

type ID string
    ID 是渠道标识。

const (
	// QunarLowprice 去哪儿免签名低价库（航线级聚合价）。
	QunarLowprice ID = "qunar_lowprice"
	// QunarList 去哪儿登录态列表接口（需凭证，Bella 签名走 sidecar）。
	QunarList ID = "qunar_list"
	// FliggyDomestic 飞猪国内列表（免签名免登录）。
	FliggyDomestic ID = "fliggy_domestic"
	// FliggyIntlCalendar 飞猪国际低价日历（延后，不在首批；无直连适配器）。
	//
	// 常量只声明渠道身份，不代表有直连实现、有没有直连适配器看注册表
	// （同 internal/channel/registry.go 的注释口径）；首批只做国内线，
	// 本渠道不在默认渠道集里。
	FliggyIntlCalendar ID = "fliggy_intl_calendar"
	// FliggyIntlDetail 飞猪国际明细 poller（x5 人机验证，二期 experimental）。
	FliggyIntlDetail ID = "fliggy_intl_detail"
)
func All() []ID
    All 返回全部比价渠道标识，顺序稳定（国内渠道在前，国际渠道在后）。

func (id ID) String() string
    String 返回标识的字面量。

```

### `internal/channelset`

来源 commit（该包非测试文件的最近改动）：`1a74396`

```
package channelset // import "flight-mcp/internal/channelset"

Package channelset 是**渠道装配层**：把具体的渠道适配器登记进 internal/channel 的注册表。

# 为什么单独一个包（而不是把装配写进 internal/channel）

internal/channel **不能** import 自己的子包（internal/channel/fliggy、
internal/channel/qunar）：那两个子包的契约测试 import internal/channel （要逐条比对渠道常量与口径常量表），反向
import 会形成**测试期循环依赖**， 编译不过。

于是分工落成三层：

    internal/channel          渠道身份 + 能力表 + 注册表（Querier / PlaceQuerier 契约）
    internal/channelset（本包） 装配：构造具体适配器并登记进注册表
    internal/mcpserver         聚合层与出参层：只通过注册表认识渠道，**不 import 任何具体渠道包**

加一个渠道 = 1 个子包 + 本文件里 1 行登记。

# 真实触网的总闸门

config.Config.Live 的口径是「允许真实触网（默认只允许读夹具）」 （internal/config 的字段说明）。本包据此在
**Live=false 时不登记任何直连适配器**： 注册表为空 ⇒ 聚合层把所有渠道当「本次不参与」跳过 ⇒ 进程默认**不发起任何上游请求**。

真实触网需要显式开启：FLIGHT_MCP_LIVE=1。

FUNCTIONS

func New(cfg config.Config) *channel.Registry
    New 按配置装配渠道注册表。

    cfg.Live 为 false（默认）时返回**空注册表**：本进程不发起任何上游请求， 所有渠道在聚合层按「本次不参与」跳过。cfg.Live
    为 true 时登记已实现的 直连渠道：qunar_lowprice（去哪儿低价库）、fliggy_domestic（飞猪国内）、
    qunar_list（去哪儿登录态列表，B 类·鉴权类；缺凭证时安静缺席，见 AC-5.6）。

    未登记的渠道（fliggy_intl_calendar 延后不在首批、fliggy_intl_detail 属二期 C
    类人机验证，二者首批都没有直连实现）**不是错误**：聚合层会把它们如实放进 coverage 的 channelsSkipped，而不是
    channelsFailed。

```

### `internal/config`

来源 commit（该包非测试文件的最近改动）：`2068d53`

```
package config // import "flight-mcp/internal/config"

Package config 汇总进程级配置。

硬约束：凭证相关的环境变量**只放路径**，绝不承载凭证明文（PRD §3.6.5）。 凭证本体只存在于仓库外的 0600 文件里，由
internal/credential 只读加载。

CONSTANTS

const (
	// EnvCredentialDir 凭证目录，默认 ~/.config/flight-mcp（权限 0700）。
	EnvCredentialDir = "FLIGHT_MCP_CREDENTIAL_DIR"
	// EnvCredentialFile 凭证文件名，默认 credentials.json（权限 0600）。
	EnvCredentialFile = "FLIGHT_MCP_CREDENTIAL_FILE"
	// EnvQunarCredentialsPath 去哪儿登录态渠道的凭证文件路径（只放路径，绝不放凭证明文）。
	EnvQunarCredentialsPath = "FLIGHT_MCP_QUNAR_CREDENTIALS_PATH"
	// EnvStateDir 运行期状态目录，默认 <凭证目录>/state。
	EnvStateDir = "FLIGHT_MCP_STATE_DIR"
	// EnvChromeProfileDir 独立浏览器 profile 目录，默认 <凭证目录>/chrome-profile（权限 0700）。
	EnvChromeProfileDir = "FLIGHT_MCP_CHROME_PROFILE_DIR"
	// EnvCDPDebugPort CDP 调试端口起始值，默认 9222；端口冲突时顺延。
	EnvCDPDebugPort = "FLIGHT_MCP_CDP_DEBUG_PORT"
	// EnvAllowToolCredential 是否允许通过 MCP 工具参数传凭证，默认关闭。
	EnvAllowToolCredential = "FLIGHT_MCP_ALLOW_TOOL_CREDENTIAL"
	// EnvSmoke 冒烟模式：只走夹具、不触网。
	EnvSmoke = "FLIGHT_MCP_SMOKE"
	// EnvLive 允许真实触网（默认只允许读夹具）。
	EnvLive = "FLIGHT_MCP_LIVE"
)
const (
	DefaultCredentialFile = "credentials.json"
	DefaultCDPDebugPort   = 9222
)
    默认值。


TYPES

type Config struct {
	// CredentialDir 是凭证目录。
	CredentialDir string
	// CredentialFile 是凭证文件名。
	CredentialFile string
	// StateDir 是运行期状态目录（缓存索引、渠道健康状态等，不含凭证明文）。
	StateDir string
	// ChromeProfileDir 是 CDP 登录用的独立浏览器 profile 目录。
	ChromeProfileDir string
	// CDPDebugPort 是 CDP 调试端口起始值。
	CDPDebugPort int
	// AllowToolCredential 是否允许工具参数传凭证（默认 false）。
	AllowToolCredential bool
	// Smoke 是否为冒烟模式（不触网）。
	Smoke bool
	// Live 是否允许真实触网。
	Live bool
}
    Config 是进程级配置。

func Default() Config
    Default 返回默认配置（基于当前用户的 home 目录）。

func Load() Config
    Load 从环境变量读取配置，未设置的项用默认值。

func (c Config) CredentialPath() string
    CredentialPath 返回默认凭证文件的完整路径。

func (c Config) CredentialPathFor(channel channelid.ID) string
    CredentialPathFor 返回指定渠道的凭证文件路径。

    环境变量优先，且**只放路径**、绝不承载凭证明文：

        FLIGHT_MCP_QUNAR_CREDENTIALS_PATH → qunar_list

    未设置时回落到默认的 <凭证目录>/credentials.json。

```

### `internal/coverage`

来源 commit（该包非测试文件的最近改动）：`f53e035`

```
package coverage // import "flight-mcp/internal/coverage"

Package coverage 实现 PRD §4.1 的 coverage 四集合口径与三条不变式。

口径（owner 拍板，2026-12-05）：

 1. channelsQueried = 本次**实际发起请求**的渠道（不是「本次覆盖的渠道」）。
 2. 不变式一：channelsQueried == channelsSucceeded ⊎ channelsFailed（并集相等、两两互斥）。
 3. 不变式二：channelsSkipped ∩ channelsQueried == ∅——无凭证的鉴权渠道**只在**
    channelsSkipped（reason="no_credential"，诊断 errorType="CredentialRequired"），
    既不在 channelsQueried、也不在 channelsFailed（被跳过就是压根没发起过请求）。
    同理，**凭证格式非法**（本地判定、不触网，reason="malformed_credential"， 诊断
    errorType="CredentialExpired"）也只在 channelsSkipped：它压根没发起过请求， 按不变式一就不可能在
    channelsFailed（凡在 failed 的必然在 queried）。
 4. 不变式三：AllChannelsUnavailable **只在「实际尝试的渠道非空且全部失败」**时触发； 被跳过的渠道不参与这个判定。

错误分类口径（项目经理确认）：**压根没有凭证**（凭证文件不存在、尚未 CDP 登录过）→ no_credential
→ channelsSkipped；**本地有凭证但上游会话失效**（上游 code=8 或返回登录页
HTML）→ channelsFailed，errorType=CredentialExpired，不重试；
**凭证格式非法**（凭证文件在，但内容/字段格式非法；本地判定、不触网）→ malformed_credential → channelsSkipped，诊断
errorType=CredentialExpired （裁定：不新增对外 errorType；用户可见提示与「缺凭证 / 凭证失效 / 通道不可用」
四种情形互不相同，PRD AC-13.10）。三者用 internal/apperr 的 哨兵区分：apperr.ErrNoCredential
→ CredentialRequired（skipped 语义）， apperr.ErrAuthRequired →
CredentialExpired（failed 语义）。

errorType 的**全部**映射由 internal/apperr 统一持有（KindCode / ClassOf / RetryAfterOf）：
本包不另写映射表，也不硬编码任何 errorType 字符串——改了 apperr 就等于改了本包的口径。

本包是**领域层**：不 import internal/mcpserver（那是响应 DTO），Step 4 聚合层负责把本包 的结果拷进 DTO（JSON
字段名已对齐）。本包只负责集合与「是否全部失败」的判定。

dataEmpty 口径（PRD v1.4 + 裁定）：dataEmpty **只由 A 类渠道（免凭证渠道）决定**—— 鉴权渠道的缺席（无论
channelsSkipped 还是 channelsFailed）**不得**置 dataEmpty=true； 只有「渠道正常但无报价」才置
dataEmpty=true（PRD §7.1「渠道正常但无报价」行）。 dataEmpty 由上层按「A 类渠道的报价条数 +
渠道类别」决定，本包**不判定**它， 这里写明是为了避免 Step 4 聚合层写错：skipped/failed 的鉴权渠道缺席 ≠ 无数据。

CONSTANTS

const (
	// ReasonNoCredential 是「压根没有凭证」的跳过原因。
	ReasonNoCredential = "no_credential"
	// ReasonDisabledByUser 是用户显式关闭该渠道的跳过原因。
	ReasonDisabledByUser = "disabled_by_user"
	// ReasonNotApplicable 是本次查询形态不适用该渠道的跳过原因。
	ReasonNotApplicable = "not_applicable"
	// ReasonMalformedCredential 是「凭证格式非法」的跳过原因：凭证文件在，但内容/字段
	// 格式非法，**本地判定、不触网**（请求从未发出）。它与「压根没有凭证」同族——
	// 都属「压根没法发起请求」，所以落 channelsSkipped、不算错误（PRD AC-5.9 不变式一：
	// 凡在 channelsFailed 的必然在 channelsQueried）。
	ReasonMalformedCredential = "malformed_credential"
)
    channelsSkipped 的 reason 取值（PRD §4.1）。


FUNCTIONS

func Validate(c Coverage) error
    Validate 逐条检查三条不变式，任何一条被破坏都返回中文错误并指出是哪一条。

    不变式一：channelsQueried == channelsSucceeded ⊎ channelsFailed，且两者互斥。
    不变式二：channelsSkipped 与 channelsQueried 不相交。 不变式三：allChannelsUnavailable
    与「实际尝试的渠道非空且全部失败」一致。

    集合比较用**集合语义**（不看顺序、不看重复次数）。


TYPES

type Coverage struct {
	// ChannelsQueried 是本次实际发起请求的渠道。
	ChannelsQueried []string `json:"channelsQueried"`
	// ChannelsSucceeded 是查询成功返回的渠道（含成功但无价）。
	ChannelsSucceeded []string `json:"channelsSucceeded"`
	// ChannelsSkipped 是被主动跳过的渠道。
	ChannelsSkipped []Skipped `json:"channelsSkipped"`
	// ChannelsFailed 是查询失败的渠道。
	ChannelsFailed []Failed `json:"channelsFailed"`
	// AllChannelsUnavailable 表示「实际尝试的渠道非空且全部失败」。
	AllChannelsUnavailable bool `json:"allChannelsUnavailable"`
}
    Coverage 是四个渠道集合 + 整体判定。

    四个集合的 JSON 字段名与 mcpserver.Coverage 对齐；AllChannelsUnavailable 是领域层判定， 由 Step
    4 聚合层翻译成 DTO 里的 errorType="AllChannelsUnavailable"。

func Build(outcomes []Outcome) (Coverage, error)
    Build 从单渠道结果推导四个集合与整体判定。

    调用方**不自己填 channelsQueried**：它由 outcomes 里「succeeded 或 failed」的渠道推导，
    因此不变式一（queried == succeeded ⊎ failed）由构造保证，不变式二也由构造保证 （skipped 的渠道压根不进
    queried）。

    顺序稳定：各集合按 outcomes 的输入顺序排列（上层按 channelid.All() 顺序传入）。 空集合一律是**空数组**（不是
    nil），方便直接 JSON 化成 [] 而不是 null。

    非法输入一律返回错误，不返回半成品：
      - 渠道标识为空或未登记在 channelid.All()；
      - 同一渠道出现两次且状态不同；
      - failed 状态但没有错误信息（errorType 无从推导）；
      - 状态值不是 succeeded / failed / skipped；
      - 推导结果不满足三条不变式（内部自校验兜底）。

func (c Coverage) AllFailed() bool
    AllFailed 判断「实际尝试的渠道非空且全部失败」。

    被跳过的渠道不参与判定：全部 skipped 时 queried 为空，返回 false。

func (c Coverage) OK() bool
    OK 是整体 ok 判定：只有「实际尝试的渠道非空且全部失败」才是 ok=false； 部分失败、全 skipped、全无价都是 ok=true。

type Failed struct {
	// Channel 是渠道 go_id。
	Channel string `json:"channel"`
	// ErrorType 是 PRD §4.0 的错误类型（来自 apperr.KindCode）。
	ErrorType string `json:"errorType"`
	// Class 是错误分类（来自 apperr.ClassOf）。
	Class string `json:"class,omitempty"`
	// Message 是面向用户的中文说明（不得含任何凭证明文）。
	Message string `json:"message"`
	// RetryAfterSec 是建议等待秒数（来自 apperr.RetryAfterOf，零值表示不适用）。
	RetryAfterSec int `json:"retryAfterSec,omitempty"`
}
    Failed 是失败的渠道条目。

    JSON 字段名与 mcpserver.ChannelFailed 对齐（Step 4 聚合层直接拷进 DTO）。

type Outcome struct {
	// Channel 是渠道标识。
	Channel channelid.ID
	// Status 是本次结局。
	Status Status
	// Reason 是跳过原因（仅 skipped 用）；为空时按 ReasonNoCredential 处理。
	Reason string
	// Err 是失败原因（仅 failed 用）：errorType / class / retryAfterSec 从它推导。
	// succeeded 时允许非空（例如 apperr.ErrNoData：渠道正常但确实无价），会被忽略。
	Err error
}
    Outcome 是聚合层交给本包的单渠道结果。

type Skipped struct {
	// Channel 是渠道 go_id。
	Channel string `json:"channel"`
	// Reason 是跳过原因（见 Reason* 常量）。
	Reason string `json:"reason"`
	// ErrorType 是诊断用的 PRD §4.0 错误类型；**凭证类**跳过原因才填
	// （no_credential → CredentialRequired；malformed_credential → CredentialExpired），
	// 用户关闭 / 不适用等非凭证类跳过原因留空。
	ErrorType string `json:"errorType,omitempty"`
	// Message 是面向用户的中文说明（不得含任何凭证明文）；留空由上层填。
	Message string `json:"message,omitempty"`
}
    Skipped 是被跳过的渠道条目。

    JSON 字段名与 mcpserver.ChannelSkipped 对齐（Step 4 聚合层直接拷进 DTO）。

type Status string
    Status 是单个渠道本次的结局。

const (
	// StatusSucceeded 渠道查询成功返回（含成功但无价——无价不是错误）。
	StatusSucceeded Status = "succeeded"
	// StatusFailed 渠道查询失败。
	StatusFailed Status = "failed"
	// StatusSkipped 渠道被主动跳过（压根没发起请求）。
	StatusSkipped Status = "skipped"
)
```

### `internal/credential`

来源 commit（该包非测试文件的最近改动）：`ade1c7b`

```
package credential // import "flight-mcp/internal/credential"

本文件实现凭证的**只读加载**与**落盘**（PRD §3.7.4 的 C-11 / C-12）。

硬约束：

  - 凭证文件权限宽于 0600、所在目录权限宽于 0700 ⇒ 拒绝加载，提示里必须带 chmod（C-11）。
  - 任何失败分支都**不得**清空 / 覆盖已有凭证与 expiresAt（C-12）：落盘走「临时文件 + rename」，
    写失败只删临时文件，原文件原封不动。
  - 指纹是 sha256 前 8 位，可以进日志与响应；cookie 明文只在本进程内存与 0600 文件之间流动。

本文件是「cookie 的域判定」的唯一 owner。

# 为什么必须按域判定

真机实测（docs/item23-live-verify-round2-report.md §1.3 / §6.1）：去哪儿登录 过程中，**外域
passport**（`mpassport.huazhu.com` / `m.huazhu.com` / `.huazhu.com`）也会带一条**同名**的
`JSESSIONID`；登录态标志 cookie （`_gc_usr_id_*` / `_gc_s_*`）同样落在外域。

只按 cookie **名**判定 ⇒ 外域的 `JSESSIONID` 一出现就把「登录成功」判掉 （**假成功**），而凭证里其实**没有一条去哪儿域的会话
cookie** ⇒ 上游回 `code=8`（要求登录或登录态已失效）。

⇒ 会话 cookie 与登录态标志 cookie **一律按域判定**：必须落在**去哪儿域区** （`qunar.com` 或其子域）内才算数。

# 为什么放在这里

`internal/credential` 是 `CookiePair.Domain` 的 owner，也是 `internal/cdp` （登录成功判据）与
`internal/qunarlist`（列表页注入集合）**双方都已经在 依赖**的包 ⇒ 域判定口径放这里，三处共用同一套函数，不各写一套。

本文件是「去哪儿**登录态标志** cookie」的唯一 owner。

# 为什么要有这个概念

真机实测给出的三组 cookie 名单（**只记名字，不记值**）：

    匿名态（docs/item23-live-verify-round2-report.md §5.3）
      = QN1 / QN300 / QN99（3 条，域 .qunar.com）—— **一条标志都没有**

    真登录成功（docs/handoff-item23-live-verify-round4-report.md §5.1 / §5.2；
    第三轮 docs/handoff-item23-live-verify-round3-report.md §226 同形）
      = .qunar.com 上 26 条，其中**标志 8 条齐备**：
        _s / _t / _v / _q / _i / _vi / csrfToken / fid

    登录失败（上游回 code=8）的旧凭证
      （docs/item23-live-verify-round2-report.md §6.1）
      = 标志 8 条**一条都没有**（它只有 QN1/QN48/QN300/QN601/QN668/
        ctt_june/ctf_june/cs_june/quinn 等追踪类 cookie）

⇒ **这 8 条是「去哪儿真登录态」的唯一可靠标志**：真会话 8/8 齐备， 匿名态与失败态 0 条。⇒ 判「登录成功」必须锚在它们身上。

# 为什么不能用 `_gc_usr_id_*` / `_gc_s_*`

那两个前缀是**外域华住**（`m.huazhu.com` / `mpassport.huazhu.com`）的 登录态标志（round2 §6.1 第
18/19 条明写域是 `m.huazhu.com`）—— **真去哪儿会话里一条都没有** ⇒ 拿它当判据 ⇒ 真成功被判失败。

# 为什么不能只看 `JSESSIONID`

`JSESSIONID` 在真会话里落在 `user.qunar.com` / `passport.qunar.com` /
`rmcsdf.qunar.com`（round4 §5.3）——**兄弟子域**，既不覆盖列表页 host， 也不是登录态本身；而**匿名**访问
passport.qunar.com 就会带一条**匿名** `JSESSIONID`（docs/item23-live-upstream-report.md
§2.2）⇒ 只看它（或只看 「域落在去哪儿域区内」）会把匿名会话判成登录成功（**假成功**）。

⇒ 标志 cookie 必须**齐备**，且每条的域都**覆盖列表页 host** （`DomainCoversHost`）—— 与
internal/qunarlist 注入列表请求用的是**同一套** 域口径：盖不到列表页 host 的 cookie，上游根本收不到。

Package credential 负责渠道凭证的归一化、内存态管理与本地文件只读加载。

硬约束（不可放宽）：

  - 凭证只在内存与仓库外的 0600 文件之间流动；不入库、不进日志、不进仓库、不进对话、不进工具返回值。
  - 凭证文件权限宽于 0600、或所在目录权限宽于 0700 时拒绝加载，并提示 chmod。
  - 缺 JSESSIONID 不算错误：返回 ErrNoCredential（正常状态，不是故障）。
  - 缺失的会话标识不得覆盖已有凭证。

CONSTANTS

const (
	// DefaultTTL 是 expires_at 不传时的默认有效期（+24 小时，PRD §4.8）。
	DefaultTTL = 24 * time.Hour
	// FileVersion 是凭证文件格式版本。
	FileVersion = 1
)
const (
	// RequiredFileMode 是凭证文件必须满足的权限（0600）。
	RequiredFileMode = 0o600
	// RequiredDirMode 是凭证目录必须满足的权限（0700）。
	RequiredDirMode = 0o700
)
    权限要求。

const FingerprintLength = 8
    FingerprintLength 是指纹长度：sha256 前 8 位。

const QunarRootDomain = "qunar.com"
    QunarRootDomain 是去哪儿域区的根域。

    域区 = 该根域**本身 + 它的全部子域**（`.qunar.com` / `user.qunar.com` / `flight.qunar.com`
    / `m.flight.qunar.com` / `.log.flight.qunar.com` …）。

const SessionCookieName = "JSESSIONID"
    SessionCookieName 是去哪儿会话 cookie 名，登录是否完成的判据。


VARIABLES

var (
	// ErrNotFound 表示凭证不存在（正常状态，不是故障）。
	ErrNotFound = errors.New("凭证不存在")
	// ErrPermissionTooWide 表示权限宽于 0600 / 0700（C-11：拒绝加载并提示 chmod）。
	ErrPermissionTooWide = errors.New("凭证权限过宽")
	// ErrMalformed 表示凭证文件内容不合法。
	ErrMalformed = errors.New("凭证文件不合法")
)
    加载与落盘的失败原因（调用方用 errors.Is 判定）。

var QunarLoginStateCookieNames = []string{
	"_s", "_t", "_v", "_q", "_i", "_vi", "csrfToken", "fid",
}
    QunarLoginStateCookieNames 是去哪儿**登录态标志** cookie 的名字家族（8 条）。

    真登录会话里这 8 条**齐备**且都在 `.qunar.com`（真机实测 8/8， 见本文件头）。上游认的也是这批标志（round4
    §5.3：只送这 8 条就能 让上游回 `code=0`；`JSESSIONID` 压根不出现在出站头里）。

    ⚠️ 这是一条**家族**判据（要齐备），不是「有其中一条就算」—— 匿名态若偶然种上其中一条（例如通用的 `_q`），「齐备」仍能挡住。


FUNCTIONS

func DefaultExpiresAt(now time.Time) time.Time
    DefaultExpiresAt 返回默认过期时间：now + 24 小时（PRD §4.8）。

func DomainCoversHost(domain, host string) bool
    DomainCoversHost 判断 cookie 的域是否覆盖 host（host 本身，或 host 的父域）。

    前导点（".qunar.com"）按父域处理：cookie 域带不带点，浏览器都按父域下发。 方向是「cookie 的域 ⊇ host」——
    cookie 能带上这个 host。

    判据在等待窗口内**一直不满足**时，调用方必须**如实失败**，不得放宽成 「只看 cookie 名」（那正是外域 passport cookie
    造成假成功的入口）。

func DomainInScope(domain, scope string) bool
    DomainInScope 判断 cookie 的域是否落在 scope 域区内（scope 本身**或其子域**）。

    方向与 DomainCoversHost **相反**：这里问「cookie 的域是不是 scope 域区的 一员」（`user.qunar.com`
    ∈ `qunar.com` 域区），而不是「cookie 的域能不能 带上 scope」。

    **域为空 ⇒ 不在任何一个域区**（域未知就是域未知，不能靠猜）。

func Fingerprint(cookies []CookiePair) string
    Fingerprint 计算凭证指纹：cookie 集合的 sha256 前 8 位（可进日志与响应）。

    排序后再算 ⇒ 同一组 cookie 无论抓取顺序如何，指纹都相同。

func HasQunarLoginState(cookies []CookiePair, host string) bool
    HasQunarLoginState 判断 cookie 名单里有没有**去哪儿登录态**。

    判据（两条**都要**满足）：

     1. 标志家族 QunarLoginStateCookieNames **齐备**（每一条都在名单里）；
     2. 每一条标志 cookie 的域都**覆盖 host**（`DomainCoversHost`）—— 盖不到列表页 host
        的标志，上游收不到，等于没有。

    host 传列表页 host（`m.flight.qunar.com`）⇒ 只认会**真被发往列表请求**的标志。

    ⚠️ **只看 cookie 名、不看域**是本判据曾经出错的两个方向之一（见本文件头）。

func HasSessionCookie(cookies []CookiePair) bool
    HasSessionCookie 判断 cookie 列表里是否含**落在去哪儿域区**的会话标识（JSESSIONID）。

    **必须按域判定**：只看 cookie **名**会把**外域 passport cookie** （`mpassport.huazhu.com`
    / `m.huazhu.com` / `.huazhu.com` 上的同名 `JSESSIONID`）当成去哪儿会话
    ⇒ 登录被判成成功（**假成功**），而凭证里 其实没有可用的去哪儿会话 cookie ⇒ 上游回 `code=8`。
    实测依据：docs/item23-live-verify-round2-report.md §1.3 / §6.1。

    域判定的口径在 domain.go（`DomainInScope` + `QunarRootDomain`）， internal/cdp 与
    internal/qunarlist **共用同一套**。

func Save(path string, cred *Credential) error
    Save 把凭证落盘到 path。

    落盘是原子的：先写同目录下的临时文件（0600），再 rename 覆盖目标文件。 中途任何失败都只删临时文件 —— 已有凭证与 expiresAt
    原封不动（C-12）。


TYPES

type CookiePair struct {
	// Name 是 cookie 名。
	Name string `json:"name"`
	// Value 是 cookie 值（**不得**进日志/响应/对话）。
	Value string `json:"value"`
	// Domain 是所属域。
	Domain string `json:"domain,omitempty"`
	// Path 是路径。
	Path string `json:"path,omitempty"`
	// Secure 是否只走 HTTPS。
	Secure bool `json:"secure,omitempty"`
	// HTTPOnly 是否禁止脚本读取。
	HTTPOnly bool `json:"httpOnly,omitempty"`
	// Expires 是过期时间戳（秒），0 表示会话 cookie。
	Expires int64 `json:"expires,omitempty"`
}
    CookiePair 是一条归一化后的 cookie。

type Credential struct {
	// Channel 是渠道 go_id。
	Channel string `json:"channel"`
	// Cookies 是归一化后的 cookie 列表。
	Cookies []CookiePair `json:"cookies"`
	// Fingerprint 是 sha256 前 8 位指纹，可进日志与响应。
	Fingerprint string `json:"fingerprint"`
	// LoadedAt 是加载时刻。
	LoadedAt time.Time `json:"loadedAt"`
	// LoggedInAt 是这次登录发生的时刻（落盘时写、加载时读回；零值表示未知）。
	LoggedInAt time.Time `json:"loggedInAt,omitempty"`
	// ExpiresAt 是凭证过期时间（用户自填，服务端不探测）。
	ExpiresAt time.Time `json:"expiresAt"`
}
    Credential 是一个渠道的凭证快照。

func Load(path string, channel string) (*Credential, error)
    Load 从 path 读取指定渠道的凭证（只读加载器）。

    权限校验（C-11）：文件宽于 0600、目录宽于 0700 ⇒ 拒绝加载，错误里带 chmod 提示。 文件不存在 ⇒
    ErrNotFound（正常状态：还没登录过）；文件损坏 ⇒ ErrMalformed。

func (c *Credential) Expired(now time.Time) bool
    Expired 判断凭证是否已过期（零值 ExpiresAt 表示不过期）。

func (c *Credential) HasSession() bool
    HasSession 判断凭证里是否含**落在去哪儿域区**的会话标识（JSESSIONID）。

    **必须按域判定**（与 HasSessionCookie 同一口径）：外域 passport cookie 上 的同名 `JSESSIONID`
    不算会话 —— 只看名字会把外域 cookie 当成去哪儿会话 （假成功的入口）。见 domain.go 的注释。

type Store struct {
	// Has unexported fields.
}
    Store 是凭证的内存容器。

```

### `internal/geo`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package geo // import "flight-mcp/internal/geo"

Package geo 负责城市/机场码解析。

跨渠道码制不一致是可比性的前提问题：去哪儿用城市聚合码与机场三字码， 飞猪用自有城市码（西安 = SIA，而 IATA 是 XIY），IATA 又是第三套。
本包把这些差异收敛成渠道无关的模型。

FUNCTIONS

func AirportsOf(cityName string) ([]string, bool)
    AirportsOf 返回某个城市（中文名）的全部机场码。

    匹配规则：先精确匹配；再尝试去掉结尾的「市」；都取不到 ⇒ 返回 (nil, false)。

    返回 false 时调用方应 fallback 到「机场码 == 城市码」判据，再不行就 fail open。

func IATACodes(airports []Airport) []string
    IATACodes 返回可用于查价的地点码：去重后按字典序排列。

    placeType=other 的非机场条目（码头、邮轮等）不计入——它们不是机场码， 低价库也不收录，混进去会污染 Aliases.IATA。


TYPES

type Airport struct {
	// Code 是该渠道可用的码（去哪儿给城市聚合码或机场三字码）。
	Code string `json:"code"`
	// Name 是展示名。
	Name string `json:"name"`
	// PlaceType 是地点类型。
	PlaceType PlaceType `json:"placeType"`
	// City 是所属城市名。
	City string `json:"city,omitempty"`
}
    Airport 是一个城市/机场的解析结果。

func ParseFliggyCities(data []byte) ([]Airport, error)
    ParseFliggyCities 解析飞猪 city_search.do 的响应，返回 result[] 里的城市码条目。

    结构（reference/channel-facts.yaml）：

        result[] -> {cityCode, cityName, py, hasAirport, isProvince}

    飞猪的城市码不是 IATA（西安=SIA / IATA=XIY），因此这里保持渠道自有码， 全部按 PlaceCity
    归类（该接口只给城市级码，不区分机场）。 响应是 JSONP（cb({...})）包裹，兼容纯 JSON。

    解析失败（结构对不上）返回 apperr.ErrUpstreamChanged，**绝不静默返回空**。

func ParseQunarSuggest(data []byte) ([]Airport, error)
    ParseQunarSuggest 解析去哪儿 /touch/api/suggest 的响应，返回 places[] 里的城市/机场条目。

    结构（reference/channel-facts.yaml）：

        data.suggestData.places[] -> {code, type, typeName, cityName, airportName, suggestSearch}

    type 语义：1=城市聚合码、2/7=单个机场、其它=other。 响应可能是纯 JSON，也可能是 JSONP（cb({...})），两种都兼容。

    解析失败（结构对不上）返回 apperr.ErrUpstreamChanged，**绝不静默返回空**； 结构对但 places
    为空数组属于「查不到」，返回空切片且无错误。

func Primary(airports []Airport) *Airport
    Primary 取主条目：优先城市聚合码（PlaceCity），否则取第一条。

    返回的指针指向一份拷贝，调用方改它不会影响传入的切片。 入参为空时返回 nil。

type Aliases struct {
	// IATA 是国际标准三字码。
	IATA []string `json:"iata"`
	// Qunar 是去哪儿侧可用码。
	Qunar []string `json:"qunar"`
	// Fliggy 是飞猪侧自有城市码。
	Fliggy []string `json:"fliggy"`
	// FliggyNote 说明飞猪码与 IATA 不一致的事实。
	FliggyNote string `json:"fliggyNote,omitempty"`
}
    Aliases 是同一地点在各平台的码（PRD §4.3）。

type PlaceType string
    PlaceType 是地点类型（PRD §4.3，v1.2 由 kind 改名而来， 避免与报价粒度 kind 撞名；取值集合不变）。

const (
	// PlaceCity 城市聚合码（去哪儿约定等于主机场码）。
	PlaceCity PlaceType = "city"
	// PlaceAirport 单个机场。
	PlaceAirport PlaceType = "airport"
	// PlaceOther 其他（码头、邮轮等非机场条目）。
	PlaceOther PlaceType = "other"
)
```

### `internal/httpx`

来源 commit（该包非测试文件的最近改动）：`2068d53`

```
package httpx // import "flight-mcp/internal/httpx"

Package httpx 是渠道 HTTP 访问的统一出入口。

职责：单次超时与单渠道整体预算、退避重试（只对 5xx/网络错误/超时）、令牌桶节流（不 sleep）、 固定请求头、JSONP 解析（容忍
null({...}) 前缀、修复裸数字 key）。

超时口径（PRD §4.0 + 裁定）：httpx 只产出**渠道级**失败——单次请求超时、连接失败、 本渠道连同重试与退避超过自身预算，都归
ErrChannelUnavailable（对外 ChannelUnavailable）。 对外 Timeout 是**整体超时**，由工具/聚合层在工具级
15 秒墙钟耗尽时产出（顶层 ok=false）。

解析不出结构时必须返回 apperr.ErrUpstreamChanged，**绝不静默返回空**。

CONSTANTS

const (
	// DefaultUserAgent 是固定 UA（Chrome/131），各渠道共用。
	DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	// DefaultTimeout 是单次请求超时。
	DefaultTimeout = 10 * time.Second
	// DefaultTotalTimeout 是**单渠道**的兜底预算（含重试与退避）。
	//
	// 约束（项目经理裁定）：渠道级兜底预算**不得低于**工具级 15 秒墙钟，**相等即可**——
	// 聚合层的 deadline 起算更早、会先到，整体 Timeout 才可达；若渠道级反而更小，
	// 每个渠道各自先报 ChannelUnavailable，整体会退化成 AllChannelsUnavailable，
	// Timeout 就成了永不出现的枚举值。
	DefaultTotalTimeout = 15 * time.Second
	// DefaultRetries 是退避重试次数，恰好 2 次。
	DefaultRetries = 2
	// DefaultMinInterval 是同一出口 IP 两次请求之间的最小间隔（令牌桶节流）。
	DefaultMinInterval = 300 * time.Millisecond
	// DefaultMaxConcurrency 是单客户端最大并发。
	DefaultMaxConcurrency = 4
)
    默认值。


FUNCTIONS

func ParseJSONP(body []byte) ([]byte, error)
    ParseJSONP 从 JSONP 包裹里取出 JSON 正文。

    容忍三种形态：
      - 裸 JSON：{"a":1}
      - 回调包裹：cb({...})、null({...})、jQuery123_456({...});
      - 裸数字 key：{"a":1,2:"b"}（修成 {"a":1,"2":"b"}）

    解析不出合法 JSON 一律返回 apperr.ErrUpstreamChanged（绝不静默返回空）。


TYPES

type Client struct {
	// Has unexported fields.
}
    Client 是渠道 HTTP 客户端。

func New(cfg Config) *Client
    New 构造客户端（不限制出站域名、不注入假时钟）。

func NewWithOptions(cfg Config, opts Options) *Client
    NewWithOptions 构造客户端并注入可选配置。

func (c *Client) Config() Config
    Config 返回客户端当前配置。

func (c *Client) Do(ctx context.Context, req Request) (*Response, error)
    Do 发起一次上游请求，含单渠道兜底预算、退避重试与令牌桶节流。

    返回值约定：收到过响应就返回非 nil 的 *Response（即使伴随错误）； 网络错误与超时返回 (nil, err)。

func (c *Client) GetJSON(ctx context.Context, req Request, out any) error
    GetJSON 发起 GET 请求并把响应体解析进 out。

    响应是 JSONP 包裹时自动改走 ParseJSONP；解析不出结构一律返回 apperr.ErrUpstreamChanged。

func (c *Client) PostJSON(ctx context.Context, req Request, out any) error
    PostJSON 发起 POST 请求并把响应体解析进 out。

    req.Body 以 JSON 发出，req.Form 以表单发出（Body 优先）。

type Config struct {
	// Timeout 是单次请求超时。
	Timeout time.Duration
	// TotalTimeout 是**单渠道**的兜底预算（含重试与退避）；取值约束见 DefaultTotalTimeout。
	TotalTimeout time.Duration
	// Retries 是退避重试次数（只对 5xx/网络错误/超时生效）。
	Retries int
	// Backoff 计算第 attempt 次重试前的等待时长；nil 时用默认指数退避 + jitter。
	Backoff func(attempt int) time.Duration
	// MinInterval 是最小请求间隔；零值表示不限速。
	MinInterval time.Duration
	// MaxConcurrency 是最大并发数；零值表示不限。
	MaxConcurrency int
	// UserAgent 是固定 UA。
	UserAgent string
	// Headers 是所有请求都带的固定头。
	Headers map[string]string
}
    Config 是 HTTP 客户端配置。

func DefaultConfig() Config
    DefaultConfig 返回默认配置。

type Options struct {
	// AllowedHosts 是出站域名白名单；为空表示不限制。
	//
	// 非空时，请求 URL 的 host 必须命中白名单（允许子域匹配），
	// 否则直接返回 apperr.ErrInvalidInput 且**不发出请求**（PRD AC-13-9）。
	AllowedHosts []string
	// Sleep 是可注入的等待函数；nil 时用真实定时器。
	//
	// 节流等待与退避等待都走它，测试注入假时钟即可断言等待序列（不真睡）。
	Sleep func(time.Duration)
	// Transport 是可注入的 http.RoundTripper；留空即用默认 transport（行为与从前完全一致）。
	//
	// 只用于测试路径造假上游响应（造响应、造限流、造 5xx）。
	// 它**不绕过**出站域名白名单：AllowedHosts 的校验在 resolveTarget 里、
	// 在任何出站之前完成，校验不通过直接返回错误且不发出请求（PRD C-8 / AC-13.9）；
	// 注入的 transport 只在白名单校验通过之后才接手本次请求。
	Transport http.RoundTripper
}
    Options 是客户端的可选配置。

type Request struct {
	// Method 是 HTTP 方法，默认 GET。
	Method string
	// URL 是完整 URL（不含 query）。
	URL string
	// Query 是 query 参数。
	Query url.Values
	// Headers 是本次请求额外的头。
	Headers map[string]string
	// Body 是 JSON 请求体（与 Form 二选一）。
	Body any
	// Form 是表单请求体。
	Form url.Values
}
    Request 是一次上游请求。

type Response struct {
	// StatusCode 是 HTTP 状态码。
	StatusCode int
	// Header 是响应头。
	Header http.Header
	// Body 是响应体字节。
	Body []byte
	// RetryAfter 是上游声明的 Retry-After（只识别，不据此自行重试）。
	RetryAfter time.Duration
}
    Response 是一次上游响应。

```

### `internal/mcpserver`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package mcpserver // import "flight-mcp/internal/mcpserver"

Package mcpserver 是 MCP 传输层：工具注册、入参解析、响应包络。

本文件只做「协议 ↔ 领域模型」的搬运，不含价格口径判定（那是 internal/price 的唯一职责）。

Package mcpserver 是 MCP 传输层：工具注册、入参解析、响应包络。

响应包络与字段名逐字对齐 PRD v1.2：
  - 包络：{"ok": true, "data": {...}} / {"ok": false, "error": "...", "errorType":
    "..."}
  - 报价数组字段名是 quotes（不是 offers），元素类型是 Quote
  - Quote 级四个口径字段：kind / priceBasis / comparable / note
  - coverage 四个渠道集合：channelsQueried / channelsSucceeded / channelsFailed /
    channelsSkipped

本包只做「协议 ↔ 领域模型」的搬运，不含价格口径判定（那是 internal/price 的唯一职责）。

CONSTANTS

const (
	// ServerName 是 MCP 服务名。
	ServerName = "flight-mcp"
	// ServerTitle 是服务标题。
	ServerTitle = "航班比价与行程建议"
	// ServerVersion 是服务版本。
	ServerVersion = "0.1.0"
)
    服务标识（PRD §4）。

const (
	ToolSearchFlightsMultiSource = "search_flights_multi_source"
	ToolSearchFlightDetails      = "search_flight_details"
	ToolSearchAirports           = "search_airports"
	ToolSearchCheapestDates      = "search_cheapest_dates"
	ToolCompareItineraryOptions  = "compare_itinerary_options"
	ToolSuggestItineraryVariants = "suggest_itinerary_variants"
	ToolCheckChannelHealth       = "check_channel_health"
	ToolReauthChannel            = "reauth_channel"
)
    工具名（PRD §4.1–4.8）。名称逐字不得改，测试侧按快照比对。

const EnvLog = "FLIGHT_MCP_LOG"
    EnvLog 是诊断日志开关（默认关闭）。

const Instructions = "多渠道机票比价与行程建议服务。报价一律按 totalPrice 升序返回；" +
	"只有 comparable=true 的报价才能被称为「最便宜」，否则请按价格高低列出并附该报价的 note。"
    Instructions 是给 MCP 客户端的总体说明。


FUNCTIONS

func New(cfg config.Config) *mcp.Server
    New 构造注册好全部工具的 MCP 服务（**不带渠道**）。

    注册表为空 ⇒ 聚合层把所有渠道当「本次不参与」跳过 ⇒ 本进程不发起任何上游请求。 真实触网请用 NewWithRegistry。

func NewHTTPHandler(getServer func(*http.Request) *mcp.Server, token string) http.Handler
    NewHTTPHandler 构造带 Bearer 鉴权的 Streamable HTTP handler。

    getServer 与 go-sdk 的 `NewStreamableHTTPHandler` 同形：每个请求都能拿到 对应的
    server（本服务是单例，直接返回同一个）。

    token 为空时返回的 handler **一律 401** —— 这是最后一道防线 （正常情况下 `config.Validate`
    已经在启动前拦住了）。

func NewWithRegistry(cfg config.Config, reg *channel.Registry) *mcp.Server
    NewWithRegistry 构造注册好全部工具的 MCP 服务，并接入给定的渠道注册表。

    装配渠道用 internal/channelset（internal/channel 不能 import 自己的子包， 详见该包的说明）。


TYPES

type AirportEntry struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	PlaceType string `json:"placeType"`
	City      string `json:"city,omitempty"`
}
    AirportEntry 是一个地点的解析结果（placeType 不是 kind）。

type AirportsData struct {
	Keyword  string         `json:"keyword"`
	Primary  *AirportEntry  `json:"primary"`
	Airports []AirportEntry `json:"airports"`
	Aliases  AliasesData    `json:"aliases"`
}
    AirportsData 是 search_airports 的数据体。

type AirportsInput struct {
	Keyword    string `json:"keyword,omitempty" jsonschema:"城市名或三字码"`
	IncludeAll *bool  `json:"includeAll,omitempty" jsonschema:"是否返回该城市下全部机场，默认 true"`
}
    AirportsInput 是 search_airports 的入参。

type AliasesData struct {
	IATA       []string `json:"iata"`
	Qunar      []string `json:"qunar"`
	Fliggy     []string `json:"fliggy"`
	FliggyNote string   `json:"fliggyNote,omitempty"`
}
    AliasesData 是同一地点在各平台的码。

type ChannelFailed struct {
	Channel   string `json:"channel"`
	ErrorType string `json:"errorType"`
	Class     string `json:"class,omitempty"`
	// Reason 是失败原因（PRD §3.7.3 末段：失败原因写在该条目的 reason 字段）。
	//
	// 只在有明确失败原因时给（reauth_channel 的四类失败）；其余场景留空（不出现该键）。
	Reason        string `json:"reason,omitempty"`
	Message       string `json:"message"`
	RetryAfterSec int    `json:"retryAfterSec,omitempty"`
}
    ChannelFailed 是查询失败的渠道。

type ChannelHealth struct {
	Channel               string  `json:"channel"`
	Status                string  `json:"status"`
	LastCheckedAt         string  `json:"lastCheckedAt"`
	LastError             *string `json:"lastError"`
	CooldownRemainingSec  int     `json:"cooldownRemainingSec"`
	ConsecutiveFailures   int     `json:"consecutiveFailures"`
	CredentialPresent     *bool   `json:"credentialPresent,omitempty"`
	CredentialFingerprint *string `json:"credentialFingerprint,omitempty"`
	CredentialExpiresAt   *string `json:"credentialExpiresAt,omitempty"`
}
    ChannelHealth 是单个渠道的健康状态。

type ChannelHealthData struct {
	Channels          []ChannelHealth   `json:"channels"`
	SupportedChannels []string          `json:"supportedChannels"`
	DeferredChannels  []DeferredChannel `json:"deferredChannels"`
}
    ChannelHealthData 是 check_channel_health 的数据体。

type ChannelSkipped struct {
	Channel   string `json:"channel"`
	Reason    string `json:"reason"`
	ErrorType string `json:"errorType,omitempty"`
	Message   string `json:"message,omitempty"`
}
    ChannelSkipped 是被主动跳过的渠道（如鉴权渠道没有凭证）。

type CheapestDateResult struct {
	Date       string `json:"date"`
	TotalPrice *Money `json:"totalPrice"`
	Channel    string `json:"channel"`
	Quote      *Quote `json:"quote"`
	Status     string `json:"status,omitempty"`
	Reason     string `json:"reason,omitempty"`
}
    CheapestDateResult 是窗口里某一天的结果。

type CheapestDatesData struct {
	StartDate          string               `json:"startDate"`
	Days               int                  `json:"days"`
	Results            []CheapestDateResult `json:"results"`
	MinPrice           *Money               `json:"minPrice"`
	CheapestDate       string               `json:"cheapestDate"`
	SecondCheapestDate string               `json:"secondCheapestDate"`
	DeltaVsStartDate   *Money               `json:"deltaVsStartDate"`
	CoveredCount       int                  `json:"coveredCount"`
	TotalCount         int                  `json:"totalCount"`
	Coverage           Coverage             `json:"coverage"`
	// DataEmpty 表示窗口内一天价都没拿到（无数据不是错误，ok 仍为 true）。
	DataEmpty bool `json:"dataEmpty"`

	// Has unexported fields.
}
    CheapestDatesData 是 search_cheapest_dates 的数据体。

func (d CheapestDatesData) MarshalJSON() ([]byte, error)
    MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。

type CheapestDatesInput struct {
	Dep          string   `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr          string   `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	StartDate    string   `json:"startDate,omitempty" jsonschema:"窗口起始日，格式 YYYY-MM-DD"`
	Days         *int     `json:"days,omitempty" jsonschema:"窗口天数，取值 1..31，默认 7"`
	Channels     []string `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	AllAirports  *bool    `json:"allAirports,omitempty" jsonschema:"是否展开同城多机场，默认 true"`
	ReturnQuotes *bool    `json:"returnQuotes,omitempty" jsonschema:"是否带上当日最优报价明细，默认 false"`
}
    CheapestDatesInput 是 search_cheapest_dates 的入参。

type CompareInput struct {
	Options       []ItineraryOptionInput `json:"options,omitempty" jsonschema:"待比价的行程方案"`
	BaselineLabel string                 `json:"baselineLabel,omitempty" jsonschema:"基准方案的标签"`
	Passengers    *PassengerInput        `json:"passengers,omitempty" jsonschema:"乘客构成"`
	Channels      []string               `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	Constraints   *ConstraintsInput      `json:"constraints,omitempty" jsonschema:"采纳规则阈值"`
}
    CompareInput 是 compare_itinerary_options 的入参。

type CompareOptionsData struct {
	BaselineLabel string           `json:"baselineLabel"`
	Options       []ComparedOption `json:"options"`
	// Recommendation 是推荐结论；没有满足硬约束的方案时为 null。
	Recommendation *Recommendation `json:"recommendation"`
	// Notes 是本次比价的诚实性说明（PRD §7.5：所有响应固定带说明）。
	Notes []string `json:"notes"`

	// Has unexported fields.
}
    CompareOptionsData 是 compare_itinerary_options 的数据体。

func (d CompareOptionsData) MarshalJSON() ([]byte, error)
    MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。

type ComparedOption struct {
	Label string         `json:"label"`
	Legs  []ItineraryLeg `json:"legs"`
	// TotalPrice 是各段最低价之和（元）；有段查不到价时为 null。
	TotalPrice *Money `json:"totalPrice"`
	// PriceMode 是取价模式；首批恒为 sum_of_leg_lowest（各段最低价之和，
	// 是**参考价**，不是一张联程票的到手价）。
	PriceMode string `json:"priceMode"`
	// PriceStrict 是同一渠道覆盖全部段时的总价；没有单一渠道覆盖全部段时为 null。
	PriceStrict *Money `json:"priceStrict"`
	// TotalDurationMin 是门到门总时长（分钟）；拿不到真实时刻时为 null。
	TotalDurationMin *int `json:"totalDurationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻：拿不到时 TotalDurationMin 为 null。
	// 它是档位判定的唯一依据（PRD §5.5 / AC-8.14），不查城市属国。
	DurationKnown bool `json:"durationKnown"`
	// TransferDurationMin 是中转时长（上一段落地 → 下一段起飞，分钟）；
	// 算不出来时为 null（不许塌成 0）。
	TransferDurationMin *int `json:"transferDurationMin"`
	// StopCount 是中转次数（段数 − 1）。
	StopCount int `json:"stopCount"`
	// TransferCities 是中转城市。
	TransferCities []string `json:"transferCities"`
	// NightsPerCity 是每城停留夜数（由段间日期差推出）。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// TotalDays 是行程总天数。
	TotalDays int `json:"totalDays"`
	// Coverage 是本方案的渠道覆盖与缺价段。
	Coverage OptionCoverage `json:"coverage"`
	// Comparable 表示该方案的总价能否参与跨渠道比价结论（PRD §3.2 的公式）。
	Comparable bool `json:"comparable"`
	// Saving 是相对基准省了多少（元）；基准自身为 null。
	Saving *Money `json:"saving"`
	// Delta 是相对基准的变化量；基准自身没有 delta（不出现该字段）。
	Delta *OptionDelta `json:"delta,omitempty"`
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool `json:"meetsConstraints"`
	// Violations 是未满足的规则（如 "R-2: extraDurationMin=240 > 180"）。
	Violations []string `json:"violations"`
	// Quotes 是本方案各段命中的报价明细。
	Quotes []Quote `json:"quotes"`
	// NeedsUserConfirmation 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
	// Go 字段名保留 NeedsUserConfirmation，与 internal/suggest 的既有引用保持一致。
	NeedsUserConfirmation bool `json:"needsUserConfirm"`
}
    ComparedOption 是比价后的一个方案。

type ConstraintsInput struct {
	MinSavingYuan         *float64 `json:"minSavingYuan,omitempty" jsonschema:"R-1 至少省多少元，默认 100"`
	MaxExtraDurationMin   *int     `json:"maxExtraDurationMin,omitempty" jsonschema:"R-2 总时长最多增加多少分钟，默认 180"`
	MinTransferMin        *int     `json:"minTransferMin,omitempty" jsonschema:"R-3 中转至少多少分钟，默认 90"`
	MaxTransferMin        *int     `json:"maxTransferMin,omitempty" jsonschema:"R-4 中转至多多少分钟，默认 300"`
	MinStayHours          *int     `json:"minStayHours,omitempty" jsonschema:"R-5 每城至少停留多少小时，默认 12"`
	MaxDateShiftDays      *int     `json:"maxDateShiftDays,omitempty" jsonschema:"R-9 日期平移最多几天，默认 3"`
	AllowOrderChange      *bool    `json:"allowOrderChange,omitempty" jsonschema:"是否生成「调整城市顺序」候选，默认 true"`
	AllowExtraStopCity    *bool    `json:"allowExtraStopCity,omitempty" jsonschema:"是否生成「加中转站」候选，默认 true"`
	RequireSameCountrySet *bool    `json:"requireSameCountrySet,omitempty" jsonschema:"R-7 国家集合是否必须不变，默认 true"`
	KeepFirstLastCity     *bool    `json:"keepFirstLastCity,omitempty" jsonschema:"R-8 首末城市是否固定，默认 true"`
}
    ConstraintsInput 是行程建议的约束阈值（PRD §5.2 的阈值表 / §4.6 的 constraints）。

    字段名与 PRD §4.6 的示例逐字一致；未传的项用领域层默认值 （internal/suggest 的
    DefaultConfig），传了就显式覆盖。

type Coverage struct {
	ChannelsQueried    []string         `json:"channelsQueried"`
	ChannelsSucceeded  []string         `json:"channelsSucceeded"`
	ChannelsSkipped    []ChannelSkipped `json:"channelsSkipped"`
	ChannelsFailed     []ChannelFailed  `json:"channelsFailed"`
	DepAirportsQueried []string         `json:"depAirportsQueried"`
	ArrAirportsQueried []string         `json:"arrAirportsQueried"`
	Partial            bool             `json:"partial"`
	Note               string           `json:"note"`
}
    Coverage 是本次查询的渠道覆盖情况（PRD §4.1 的四个集合）。

type DeferredChannel struct {
	Channel string `json:"channel"`
	Reason  string `json:"reason"`
}
    DeferredChannel 是暂不纳入首批的渠道及原因。

type Envelope[T any] struct {
	// OK 表示整体是否成功。部分渠道失败不影响整体成功。
	OK bool `json:"ok"`
	// Data 是成功时的数据体。
	Data *T `json:"data,omitempty"`
	// Error 是失败时的人类可读原因。
	Error string `json:"error,omitempty"`
	// ErrorType 是失败时的错误分类（PRD §4.0 的枚举）。
	ErrorType string `json:"errorType,omitempty"`
}
    Envelope 是所有工具的统一响应包络（PRD §4.0）。

type FlightDetailsData struct {
	Quotes   []Quote  `json:"quotes"`
	Count    int      `json:"count"`
	MinPrice *Money   `json:"minPrice"`
	MaxPrice *Money   `json:"maxPrice"`
	Coverage Coverage `json:"coverage"`

	// Has unexported fields.
}
    FlightDetailsData 是 search_flight_details 的数据体。

func (d FlightDetailsData) MarshalJSON() ([]byte, error)
    MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。

type FlightDetailsInput struct {
	Dep      string   `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr      string   `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	Date     string   `json:"date,omitempty" jsonschema:"出发日期，格式 YYYY-MM-DD"`
	Channel  string   `json:"channel,omitempty" jsonschema:"渠道，首批只支持 fliggy_domestic"`
	MaxPrice *float64 `json:"maxPrice,omitempty" jsonschema:"价格上限（元），只影响返回条数"`
	Limit    *int     `json:"limit,omitempty" jsonschema:"返回条数上限，默认 500"`
	Cabin    string   `json:"cabin,omitempty" jsonschema:"期望舱位（如「经济舱」）"`
}
    FlightDetailsInput 是 search_flight_details 的入参。

type HealthInput struct {
	Channels []string `json:"channels,omitempty" jsonschema:"要检查的渠道子集，默认全部"`
	Probe    *bool    `json:"probe,omitempty" jsonschema:"是否发真实探测请求，默认 false"`
}
    HealthInput 是 check_channel_health 的入参。

type ItineraryLeg struct {
	Dep  string `json:"dep"`
	Arr  string `json:"arr"`
	Date string `json:"date"`
	// TotalPrice 是该段的最低价（元）；该段查不到价时为 null（不许塌成 0）。
	TotalPrice *Money `json:"totalPrice"`
	// Priced 表示该段是否查到了价。
	Priced bool `json:"priced"`
	// Quote 是该段命中的报价明细；该段查不到价时为 null。
	Quote *Quote `json:"quote"`
}
    ItineraryLeg 是行程的一段。

    硬约束（PRD §7.6 / AC-9.7）：逐段**不得**出现 durationMin —— 逐航段时长已由 报价的
    segments[].durationMin 表达；方案级只用 totalDurationMin / transferDurationMin /
    durationKnown。守门位见 mcpserver_l2_durationnull_test.go。

type ItineraryLegInput struct {
	Dep  string `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr  string `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	Date string `json:"date,omitempty" jsonschema:"出发日期，格式 YYYY-MM-DD"`
}
    ItineraryLegInput 是比价工具的**航段入参**：只到出发 / 到达 / 日期。

    为什么不复用对外的 ItineraryLeg：对外 leg 还带 totalPrice / priced / quote 三个字段，而 PRD §4.5
    的入参示例里航段只有 dep / arr / date —— 价格由服务端查， 不由调用方给。复用会让 schema 把这三个字段变成必填，PRD
    的入参直接被拒。

type ItineraryOption struct {
	Label string         `json:"label"`
	Legs  []ItineraryLeg `json:"legs"`
}
    ItineraryOption 是一个待比价的行程方案。

type ItineraryOptionInput struct {
	Label string              `json:"label,omitempty" jsonschema:"方案标签（如「原方案」）"`
	Legs  []ItineraryLegInput `json:"legs,omitempty" jsonschema:"方案的航段"`
}
    ItineraryOptionInput 是比价工具的**方案入参**。

type Money float64
    Money 是以「元」为单位的金额，序列化固定两位小数。

    内部一律用整数分存储与运算，出协议时换算成元（PRD §3.2）。

func (m Money) MarshalJSON() ([]byte, error)
    MarshalJSON 输出固定两位小数的数字（不是字符串）。

func (m *Money) UnmarshalJSON(data []byte) error
    UnmarshalJSON 接受数字或数字字符串。

type MultiSourceData struct {
	Query       QueryEcho  `json:"query"`
	Quotes      []Quote    `json:"quotes"`
	Cheapest    *Quote     `json:"cheapest"`
	CheapestAny *Quote     `json:"cheapestAny"`
	PriceRange  PriceRange `json:"priceRange"`
	Coverage    Coverage   `json:"coverage"`
	Notes       []string   `json:"notes"`
	DataEmpty   bool       `json:"dataEmpty"`

	// Has unexported fields.
}
    MultiSourceData 是 search_flights_multi_source 的数据体。

func (d MultiSourceData) MarshalJSON() ([]byte, error)
    MarshalJSON 自定义序列化：失败态只输出 coverage 一个键。

    解法 A（PM 裁定 2026-12-06）：成功态的字段类型与输出**一个都不改** （null 出现为 null、空数组出现为 []、0 出现为
    0）；失败态靠这里裁掉非 coverage 字段。

    类型别名避免递归调用（别的方法不会继承到 alias 上）。

type MultiSourceInput struct {
	Dep         string          `json:"dep,omitempty" jsonschema:"出发城市名或三字码"`
	Arr         string          `json:"arr,omitempty" jsonschema:"到达城市名或三字码"`
	Date        string          `json:"date,omitempty" jsonschema:"出发日期，格式 YYYY-MM-DD"`
	TripType    string          `json:"tripType,omitempty" jsonschema:"行程类型，首批只支持 oneway"`
	Passengers  *PassengerInput `json:"passengers,omitempty" jsonschema:"乘客构成"`
	Cabin       string          `json:"cabin,omitempty" jsonschema:"期望舱位（如「经济舱」）"`
	MaxPrice    *float64        `json:"maxPrice,omitempty" jsonschema:"价格上限（元），只影响返回条数"`
	Limit       *int            `json:"limit,omitempty" jsonschema:"返回条数上限，默认 500"`
	Channels    []string        `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	AllAirports *bool           `json:"allAirports,omitempty" jsonschema:"是否展开同城多机场，默认 true"`
	IncludeRaw  *bool           `json:"includeRaw,omitempty" jsonschema:"是否返回渠道原始报文（排障用）"`
}
    MultiSourceInput 是 search_flights_multi_source 的入参。

type OptionCoverage struct {
	// ChannelsSucceeded 是本方案查成功的渠道。
	ChannelsSucceeded []string `json:"channelsSucceeded"`
	// ChannelsFailed 是本方案查失败的渠道。
	ChannelsFailed []string `json:"channelsFailed"`
	// LegsWithoutPrice 是查不到价的段下标（从 0 开始）。
	LegsWithoutPrice []int `json:"legsWithoutPrice"`
}
    OptionCoverage 是单个方案的渠道覆盖与缺价段（PRD §4.5）。

type OptionDelta struct {
	// Price 是总价差（元）：候选 − 基准（负数 = 更便宜）。
	Price *Money `json:"price"`
	// DurationMin 是时长差（分钟）：**已知的 0 必须保持 0**（「调顺序不增加总时长」
	// 就是 0），未知时才是 null（PRD §7.6 / AC-9.7）。
	DurationMin *int `json:"durationMin"`
	// NightsPerCity 是候选的每城停留夜数。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// TotalDays 是候选的总天数。
	TotalDays int `json:"totalDays"`
	// OrderChanged 表示城市访问顺序是否变化。
	OrderChanged bool `json:"orderChanged"`
}
    OptionDelta 是候选方案相对基准的变化量（PRD §4.5 / §4.6）。

type Passenger struct {
	Adult  int `json:"adult"`
	Child  int `json:"child"`
	Infant int `json:"infant"`
}
    Passenger 是乘客构成。

type PassengerInput struct {
	Adult  *int `json:"adult,omitempty" jsonschema:"成人人数，默认 1"`
	Child  *int `json:"child,omitempty" jsonschema:"儿童人数（首批只回显，不参与取价）"`
	Infant *int `json:"infant,omitempty" jsonschema:"婴儿人数（首批只回显，不参与取价）"`
}
    PassengerInput 是乘客构成。

    首批只用 adult（PRD §4.1：其余字段进响应回显但不参与取价）。

type PriceRange struct {
	Min    Money `json:"min"`
	Max    Money `json:"max"`
	Spread Money `json:"spread"`
}
    PriceRange 是本次报价的价格区间。

type QueryEcho struct {
	Dep        string    `json:"dep"`
	Arr        string    `json:"arr"`
	Date       string    `json:"date"`
	TripType   string    `json:"tripType"`
	Passengers Passenger `json:"passengers"`
}
    QueryEcho 是回显的查询条件。

type Quote struct {
	Channel             string    `json:"channel"`
	ChannelLabel        string    `json:"channelLabel"`
	Kind                string    `json:"kind"`
	DetailLevel         string    `json:"detailLevel"`
	PriceBasis          string    `json:"priceBasis"`
	Comparable          bool      `json:"comparable"`
	Note                string    `json:"note"`
	Route               Route     `json:"route"`
	Date                string    `json:"date"`
	TotalPrice          Money     `json:"totalPrice"`
	Price               Money     `json:"price"`
	Tax                 Money     `json:"tax"`
	PriceBreakdownKnown bool      `json:"priceBreakdownKnown"`
	Currency            string    `json:"currency"`
	Passenger           Passenger `json:"passenger"`
	Cabin               *string   `json:"cabin"`
	FlightNo            string    `json:"flightNo"`
	Segments            []Segment `json:"segments"`
	Stops               int       `json:"stops"`
	TotalDurationMin    *int      `json:"totalDurationMin"`
	TransferCities      []string  `json:"transferCities"`
	BuildPrice          *Money    `json:"buildPrice"`
	Discount            *float64  `json:"discount"`
	Bookable            bool      `json:"bookable"`
	Stale               bool      `json:"stale"`
	ObservedAt          string    `json:"observedAt"`
	Raw                 any       `json:"raw,omitempty"`
}
    Quote 是归一化后的单条报价（PRD §3.2 字段名逐字对齐）。

type ReauthData struct {
	Channel               string `json:"channel"`
	CredentialPresent     bool   `json:"credentialPresent"`
	CredentialFingerprint string `json:"credentialFingerprint"`
	CredentialExpiresAt   string `json:"credentialExpiresAt"`
	LoggedInAt            string `json:"loggedInAt"`

	// Has unexported fields.
}
    ReauthData 是 reauth_channel 的数据体。

    硬约束：只允许这五个字段，不得回显 cookie、cookie 片段、请求头原文或浏览器上下文内容。

func (d ReauthData) MarshalJSON() ([]byte, error)
    MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PM 裁定 ①）。

type ReauthInput struct {
	Channel    string `json:"channel,omitempty" jsonschema:"要刷新凭证的渠道，首批只支持 qunar_list"`
	ExpiresAt  string `json:"expires_at,omitempty" jsonschema:"凭证过期时间（ISO8601），不传按默认 +24 小时"`
	TimeoutSec *int   `json:"timeout_sec,omitempty" jsonschema:"等待用户完成登录的最长时间秒数，默认 300"`
}
    ReauthInput 是 reauth_channel 的入参。

type Recommendation struct {
	// Label 是被推荐的方案标签。
	Label string `json:"label"`
	// Saving 是相对基准省了多少（元）。
	Saving *Money `json:"saving"`
	// CostSummary 是代价说明（如「游玩顺序改变，需调整酒店与门票预订」）。
	CostSummary string `json:"costSummary"`
}
    Recommendation 是推荐结论（PRD §4.5）。

type Route struct {
	DepCity    string `json:"depCity"`
	DepCode    string `json:"depCode"`
	DepAirport string `json:"depAirport"`
	ArrCity    string `json:"arrCity"`
	ArrCode    string `json:"arrCode"`
	ArrAirport string `json:"arrAirport"`
}
    Route 是报价的航线信息。

type Segment struct {
	FlightNo    string `json:"flightNo"`
	DepAirport  string `json:"depAirport"`
	DepTerminal string `json:"depTerminal"`
	DepTime     string `json:"depTime"`
	ArrAirport  string `json:"arrAirport"`
	ArrTerminal string `json:"arrTerminal"`
	ArrTime     string `json:"arrTime"`
	DurationMin *int   `json:"durationMin"`
	Aircraft    string `json:"aircraft"`
	Stops       int    `json:"stops"`
}
    Segment 是航段明细。

type SuggestInput struct {
	Trip          TripInput         `json:"trip,omitempty" jsonschema:"行程骨架：城市序列与日期序列"`
	Constraints   *ConstraintsInput `json:"constraints,omitempty" jsonschema:"采纳规则阈值"`
	Channels      []string          `json:"channels,omitempty" jsonschema:"参与比价的渠道子集"`
	MaxCandidates *int              `json:"maxCandidates,omitempty" jsonschema:"候选数上限"`
}
    SuggestInput 是 suggest_itinerary_variants 的入参。

type SuggestVariantsData struct {
	Options []SuggestedVariant `json:"options"`
	// Recommendation 是推荐结论；没有满足硬约束的候选时为 null。
	Recommendation *Recommendation `json:"recommendation"`
	// Notes 是本次建议的诚实性说明（PRD §7.5：所有响应固定带说明）。
	Notes []string `json:"notes"`

	// Has unexported fields.
}
    SuggestVariantsData 是 suggest_itinerary_variants 的数据体。

func (d SuggestVariantsData) MarshalJSON() ([]byte, error)
    MarshalJSON 自定义序列化：失败态只输出 coverage 一个键（PRD v1.9 §4.0）。

type SuggestedVariant struct {
	Label         string         `json:"label"`
	Origin        string         `json:"origin"`
	ChangeSummary string         `json:"changeSummary"`
	Legs          []ItineraryLeg `json:"legs"`
	// TotalPrice 是各段最低价之和（元）；有段查不到价时为 null。
	TotalPrice *Money `json:"totalPrice"`
	// PriceMode 是取价模式；首批恒为 sum_of_leg_lowest。
	PriceMode string `json:"priceMode"`
	// PriceStrict 是同一渠道覆盖全部段时的总价；没有单一渠道覆盖全部段时为 null。
	PriceStrict *Money `json:"priceStrict"`
	// TotalDurationMin 是门到门总时长（分钟）；拿不到真实时刻时为 null。
	TotalDurationMin *int `json:"totalDurationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻：拿不到时 TotalDurationMin 为 null。
	// 它是档位判定的唯一依据（PRD §5.5 / AC-8.14），不查城市属国。
	DurationKnown bool `json:"durationKnown"`
	// TransferDurationMin 是中转时长（分钟）；算不出来时为 null。
	TransferDurationMin *int `json:"transferDurationMin"`
	// StopCount 是中转次数（段数 − 1）。
	StopCount int `json:"stopCount"`
	// TransferCities 是中转城市。
	TransferCities []string `json:"transferCities"`
	// NightsPerCity 是每城停留夜数。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// TotalDays 是行程总天数。
	TotalDays int `json:"totalDays"`
	// Coverage 是本候选的渠道覆盖与缺价段。
	Coverage OptionCoverage `json:"coverage"`
	// Comparable 表示该候选的总价能否参与跨渠道比价结论。
	Comparable bool `json:"comparable"`
	// Saving 是相对基准省了多少（元）。
	Saving *Money `json:"saving"`
	// Delta 是相对基准的变化量。
	Delta *OptionDelta `json:"delta,omitempty"`
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool `json:"meetsConstraints"`
	// Violations 是未满足的规则。
	Violations []string `json:"violations"`
	// NeedsUserConfirmation 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
	// Go 字段名保留 NeedsUserConfirmation，与 internal/suggest 的既有引用保持一致。
	NeedsUserConfirmation bool `json:"needsUserConfirm"`
}
    SuggestedVariant 是一个候选行程变体。

    字段口径与 ComparedOption 一致（PRD §4.6：结构同 §4.5 的 options[]）， 额外给
    origin（候选由哪条规则生成）与 changeSummary（人话描述）。

type TripInput struct {
	Cities      []string `json:"cities,omitempty"`
	Dates       []string `json:"dates,omitempty"`
	AnchorLabel string   `json:"anchorLabel,omitempty"`
}
    TripInput 是 suggest_itinerary_variants 的行程骨架。

    入参字段一律带 omitempty：入参的**必填性由工具层校验**（缺字段 / 数量不匹配 ⇒ InvalidArgument），不由 schema
    拦（schema 拦会变成协议级工具错误， 而不是 PRD §4.6 要求的 errorType=InvalidArgument）。
```

### `internal/price`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package price // import "flight-mcp/internal/price"

Package price 负责报价的归一化与口径语义。

口径语义（PM 与 owner 2026-12-05 定稿，四个字段都在 Quote 级）：

    kind        报价粒度：flight_detail（明细级）/ route_min（航线级聚合价）/ unknown（出现即 bug）
    priceBasis  含税口径：tax_included / tax_excluded / tax_unknown，每渠道一个常量
    comparable  恒等于 (kind == flight_detail && priceBasis != tax_unknown)
    note        口径提示文案；comparable=false 或 kind=route_min 时必须非空

comparable 的判定与 per-channel priceBasis 常量表只在本包实现一处（basis.go）， aggregate
包不得重写：price 出结论，aggregate 直接用。

金额一律用整数分存储与运算，对外输出（元）由传输层换算。

CONSTANTS

const ComparableFormula = "comparable = (kind == flight_detail && priceBasis != tax_unknown)"
    ComparableFormula 是 comparable 的唯一公式字符串（PRD v1.18 定稿，PRD §3.2 / AC-2.10）。

    它与 reference/channel-facts.yaml 的 meta.comparable_formula 是同一条公式： yaml
    是事实侧的可读副本，本常量是 Go 侧的事实源，契约测试锁住两者一致。

    ⚠️ **v1.18 的口径变更**（owner 2026-12-12 裁「方案 B」）： 公式的第二条件由「`priceBasis
    == tax_included`」改为「**`priceBasis != tax_unknown`**」，
    判据从「**必须含税**」改成「**口径已实测确证**」。

    为什么要改：首批三条国内渠道的含税口径**现已全部实测确证为「不含税」** （`qunar_lowprice` / `qunar_list`
    / `fliggy_domestic` 全是 `tax_excluded`）⇒ 旧公式**永不命中** ⇒ 首批的 `cheapest`
    结构性为 `null`（**实测结果，不是未完成的缺口**）。 而「可比」的真正前提是「**与被比较的报价同口径**」，不是「必须含税」——
    当所有渠道都是票面价时，它们彼此**本来就是同口径**。

    ⚠️ **「同口径」这条约束靠公式表达不出来**（布尔值说不了「相对于谁」）⇒ 由 `Cheapest` 的**同口径分组**落实（PRD §3.4
    前提 2）：只在**同一 `priceBasis`** 的报价里选， 不同税口径的报价**不得放进同一个「最便宜」结论**。

const CurrencyCNY = "CNY"
    CurrencyCNY 是唯一支持的币种。

const FliggyPriceBasisDocPath = "../../docs/fliggy-price-basis.md"
    FliggyPriceBasisDocPath 是飞猪国内含税口径的实测结论文档路径（相对仓库根目录）。

    路径相对 internal/price 目录，因此是 "../../docs/fliggy-price-basis.md"。

const QunarListPriceBasisDocPath = "../../docs/qunar-list-price-basis.md"
    QunarListPriceBasisDocPath 是去哪儿列表含税口径的实测结论文档路径（相对仓库根目录）。

    路径相对 internal/price 目录，因此是 "../../docs/qunar-list-price-basis.md"。

const QunarLowpricePriceBasisDocPath = "../../docs/qunar-lowprice-price-basis.md"
    QunarLowpricePriceBasisDocPath 是去哪儿低价库含税口径的实测结论文档路径（相对仓库根目录）。

    路径相对 internal/price 目录，因此是 "../../docs/qunar-lowprice-price-basis.md"。


FUNCTIONS

func BasisComparable(id channelid.ID) bool
    BasisComparable 按渠道常量表推导该渠道的可比性。

    route_min 类渠道（qunar_lowprice、fliggy_intl_calendar）恒 false —— **粒度**不同
    （「某航线当日最低价」与「某条航班价」不是同一个东西），与税口径无关； 明细级且口径已确证的渠道（qunar_list、fliggy_domestic
    均为 tax_excluded； fliggy_intl_detail 为 tax_included）为 true ——
    但**是否真的能与别的渠道互比， 还要看同一次查询里有没有别的口径组**（见 Cheapest 的同口径分组，PRD §3.4 前提 2）。

func CentsToYuan(cents int64) float64
    CentsToYuan 把整数分换算回「元」。

func CheckTotalConsistent(fareCents, taxCents, totalCents int64) error
    CheckTotalConsistent 校验「票价 + 税 = 总价」的一致性（PRD §3.2：两者之和必须等于 totalPrice，误差 ≤
    0.01 元）。

    内部用分比较，容差 1 分。不一致时返回 apperr.ErrInvalidInput。

func CompareOffer(a, b Offer) int
    CompareOffer 实现 PRD §4.1 的三键排序：

        totalPrice 升序 → totalDurationMin 升序（nil 排最后）→ channel 字典序

    第三键保证结果稳定可测（AC-1.2）：同一份输入永远得到同一个顺序。

func EvaluateComparable(kind Kind, priceBasis PriceBasis) bool
    EvaluateComparable 按 ComparableFormula 求值。

    这是全服务唯一一处口径公式实现：按渠道判定、按报价判定、cheapest 与 cheapestAny 的筛选都走它，不得各写一份。

func FliggyPriceBasisConfirmed() bool
    FliggyPriceBasisConfirmed 报告飞猪国内的含税口径是否已实测确证。

    「已确证」= 结论文档给出的取值不是 tax_unknown（含税 tax_included 与不含税 tax_excluded 都算确证）；
    判不出来（tax_unknown）才是未确证。

    ⚠️ **语义于 2026-12-12 与同族函数对齐**（此前本函数返回「== tax_included」， 与
    `QunarListPriceBasisConfirmed` / `QunarLowpricePriceBasisConfirmed` 的 「!=
    tax_unknown」不一致）。对齐的原因是**实测结论是「不含税」**： 若仍按「== tax_included」判定，「已确证」会误报成
    false，与 bases 里的 `TaxConfirmed` 字段（口径是否已实测确证）自相矛盾。

    注意：**确证 ≠ 可比** —— 公式只认 tax_included（PRD §3.2 / AC-2.10）， 所以本渠道确证为
    tax_excluded 后 comparable 仍为 false。

func ParseYuanToCents(s string) (int64, error)
    ParseYuanToCents 解析上游给的「元」字符串并换算成整数分。

    去哪儿低价库的 price 字段就是字符串（如 "329"、"329.5"），解析失败必须报错， 不允许 panic，也不允许静默当成 0。

func QunarListPriceBasisConfirmed() bool
    QunarListPriceBasisConfirmed 报告去哪儿列表的含税口径是否已实测确证。

    「已确证」= 结论文档给出的取值不是 tax_unknown（含税 tax_included 与不含税 tax_excluded 都算确证）；
    判不出来（tax_unknown）才是未确证。

    注意：**确证 ≠ 可比** —— 公式只认 tax_included（PRD §3.2 / AC-2.10）， 所以本渠道确证为
    tax_excluded 后 comparable 仍为 false。

func QunarLowpricePriceBasisConfirmed() bool
    QunarLowpricePriceBasisConfirmed 报告去哪儿低价库的含税口径是否已实测确证。

    「已确证」= 结论文档给出的取值不是 tax_unknown（含税 tax_included 与不含税 tax_excluded 都算确证）；
    判不出来（tax_unknown）才是未确证。

    注意：**确证 ≠ 可比** —— 低价库是航线级聚合价（kind = route_min）， 公式只认 flight_detail +
    tax_included（PRD §3.2 / AC-2.10）⇒ comparable 恒为 false。

func QuoteComparable(q Quote) bool
    QuoteComparable 判断一条具体报价能否参与跨渠道 cheapest 结论。

    判定只在这里实现一次，与 BasisComparable 共用 EvaluateComparable 的公式； 附加条件按 PRD §3.2
    的要求「只能让 comparable 更容易为 false，不得更容易为 true」：

      - 币种非 CNY → false；
      - 成人乘客数 > 1 → false（首批口径是成人 1 人单程价）。

    注意：本函数**不**给 Quote 赋值 comparable，只做判定，避免出现第二处口径。

func TotalConsistent(fareCents, taxCents, totalCents int64) bool
    TotalConsistent 判断「票价 + 税 = 总价」是否成立，允许误差不超过 1 分。

func YuanToCents(yuan float64) (int64, error)
    YuanToCents 把「元」换算成整数分（四舍五入到分）。

    负数、NaN、Inf、超出上限的金额一律返回 apperr.ErrInvalidInput。


TYPES

type Basis struct {
	// Channel 是渠道标识。
	Channel channelid.ID
	// Label 是渠道中文标签。
	Label string
	// Kind 是报价粒度：flight_detail（明细级）/ route_min（航线级聚合价）。
	Kind Kind
	// PriceBasis 是含税口径。
	PriceBasis PriceBasis
	// Note 是该渠道固定的口径提示文案（逐字断言，不得改写）。
	Note string
	// TaxConfirmed 表示含税口径是否已实测确证；未确证时 PriceBasis 必须是 tax_unknown。
	TaxConfirmed bool
	// DefaultDetailLevel 是该渠道的默认信息粒度。
	DefaultDetailLevel DetailLevel
}
    Basis 是单个渠道的固定口径常量（PRD §3.2「各渠道的四个固定值」）。

func AllBases() []Basis
    AllBases 返回全部渠道的固定口径常量，顺序稳定（返回副本，调用方改不动内部表）。

func BasisOf(id channelid.ID) (Basis, bool)
    BasisOf 按渠道标识取该渠道的固定口径常量。

type DetailLevel string
    DetailLevel 是信息粒度。

const (
	// DetailLevelList 有明细与时刻。
	DetailLevelList DetailLevel = "list"
	// DetailLevelLowest 仅价格。
	DetailLevelLowest DetailLevel = "lowest"
	// DetailLevelCalendar 仅日期粒度。
	DetailLevelCalendar DetailLevel = "calendar"
)
type Kind string
    Kind 是报价粒度。

const (
	// KindFlightDetail 明细级报价：有航班号、时刻、舱位。
	KindFlightDetail Kind = "flight_detail"
	// KindRouteMin 航线级聚合价：无航班号、无时刻。
	KindRouteMin Kind = "route_min"
	// KindUnknown 未归类，实现里出现即视为 bug。
	KindUnknown Kind = "unknown"
)
type Offer struct {
	// Channel 是报价来源渠道；为空时回退到 Quote.Channel。
	Channel channelid.ID
	// Quote 是归一化后的报价（金额为整数分）。
	Quote Quote
}
    Offer 是一条带渠道标识的报价。

    Step 1 在 price 包内自建这个结构，**不** import internal/channel： internal/channel 依赖
    internal/price（渠道标签与口径取自本包的唯一常量表）， 反向 import 会形成循环依赖。

func Cheapest(offers []Offer) *Offer
    Cheapest 只在 comparable == true 的报价里选 totalPrice 最小者。

    可比子集为空时返回 nil（PRD §3.2 第 2 条：不可比的报价不参与 cheapest 结论）。 由于 comparable 的公式要求
    kind == flight_detail，可比集内部天然同 kind， 不会出现 route_min 与 flight_detail
    混进同一个「最便宜」结论（AC-2.10）。

    ⚠️ **同口径分组**（PRD v1.18 / §3.4 前提 2，owner 2026-12-12 裁「方案 B」）： comparable
    的公式第二条件是「**口径已确证**」（`priceBasis != tax_unknown`）， 它**不再保证**可比集内部的税口径一致 ⇒
    **只在同一 `priceBasis` 的报价子集内选**， 不同税口径的报价**不得放进同一个「最便宜」结论**。

    一次查询里出现多个口径组时（首批不会：三条国内渠道全是 `tax_excluded`； 二期国际两渠道是 `tax_included`）⇒
    取**条数最多**的那一组， **并列时取 `priceBasis` 字典序小的那一组**（保证结果确定、可测）。
    其余组的报价**照常出现在列表里**（不藏起来），只是不进 cheapest。

func CheapestAny(offers []Offer) *Offer
    CheapestAny 取列表里价格最低的一条（任何 kind 都算）。

    用途是显式暴露「更低但口径/粒度不可比」的价：不可比不等于可以藏起来 （PRD §3.2 第 4 条 / AC-1.7）。最低价相同时按同样的三键定序。

    ⚠️ **它不分组**：它的用途就是「把更低的那个价显式摆出来」⇒ 取的是**整个列表**的最低价 （含不可比的），并由 `kind` 与 `note`
    说明它的口径。

func SortOffers(offers []Offer) []Offer
    SortOffers 按三键排序并返回新切片（不改动入参）。

    排序是稳定的：三个键全都相同时保持原有相对顺序。

type Passenger struct {
	Adult  int `json:"adult"`
	Child  int `json:"child"`
	Infant int `json:"infant"`
}
    Passenger 是乘客构成。

type PriceBasis string
    PriceBasis 是含税口径。

const (
	// PriceBasisTaxIncluded 渠道直接给一个已含税的价。
	PriceBasisTaxIncluded PriceBasis = "tax_included"
	// PriceBasisTaxExcluded 票面价与税分开给，totalPrice 按 price + tax 合成。
	PriceBasisTaxExcluded PriceBasis = "tax_excluded"
	// PriceBasisTaxUnknown 口径未实测确证。
	PriceBasisTaxUnknown PriceBasis = "tax_unknown"
)
func ExpectedFliggyDomesticPriceBasis() PriceBasis
    ExpectedFliggyDomesticPriceBasis 推导飞猪国内渠道「应该」取哪个 priceBasis。

    判定依据是仓库根目录的 docs/fliggy-price-basis.md（PRD §3.3 的回填流程 / AC-2.13）：

      - 该文档不存在 → 口径未实测确证 → tax_unknown；
      - 该文档存在且结论为「含税」 → tax_included；
      - 该文档存在且结论为「不含税」 → tax_excluded；
      - 该文档存在但结论写不出来（写的是「未知」/「无法确证」，或压根没有结论行）→ tax_unknown。

    保守取向：判不出来就是 tax_unknown，不得默认猜 tax_excluded（PRD §3.2 priceBasis 行）。

    这个函数是「回填判据」，供契约测试与 Step 3 回填流程使用； comparable 仍然由公式自动推出，本函数不参与运行时判定。

func ExpectedQunarListPriceBasis() PriceBasis
    ExpectedQunarListPriceBasis 推导去哪儿列表渠道「应该」取哪个 priceBasis。

    判定依据与 ExpectedFliggyDomesticPriceBasis 同形：读仓库根目录的
    docs/qunar-list-price-basis.md（PRD §11 Q10 的回填流程 / §3.3 脚注 ② / AC-2.13）：

      - 该文档不存在 → 口径未实测确证 → tax_unknown；
      - 该文档存在且结论为「含税」 → tax_included；
      - 该文档存在且结论为「不含税」 → tax_excluded；
      - 该文档存在但结论写不出来（写的是「未知」/「无法确证」，或压根没有结论行）→ tax_unknown。

    保守取向同前：判不出来就是 tax_unknown，不得默认猜 tax_excluded（PRD §3.2 priceBasis 行）。

    这个函数是「回填判据」，供契约测试与回填流程使用；comparable 仍然由公式自动推出， 本函数不参与运行时判定。

func ExpectedQunarLowpricePriceBasis() PriceBasis
    ExpectedQunarLowpricePriceBasis 推导去哪儿低价库渠道「应该」取哪个 priceBasis。

    判定依据与 ExpectedQunarListPriceBasis 同形：读仓库根目录的
    docs/qunar-lowprice-price-basis.md（PRD §3.2 / §3.3 / §3.4 的回填流程 / AC-2.13）：

      - 该文档不存在 → 口径未实测确证 → tax_unknown；
      - 该文档存在且结论为「含税」 → tax_included；
      - 该文档存在且结论为「不含税」 → tax_excluded；
      - 该文档存在但结论写不出来（写的是「未知」/「无法确证」，或压根没有结论行）→ tax_unknown。

    保守取向同前：判不出来就是 tax_unknown，不得默认猜 tax_excluded（PRD §3.2 priceBasis 行）。

    这个函数是「回填判据」，供契约测试与回填流程使用；comparable 仍然由公式自动推出， 本函数不参与运行时判定。

type QueryRequest struct {
	// Dep 是出发城市名或三字码（任一平台码均可，渠道内部逐个解析）。
	Dep string
	// Arr 是到达城市名或三字码。
	Arr string
	// Dates 是要查的日期列表（YYYY-MM-DD）。单日查询也用长度为 1 的切片。
	Dates []string
	// AllAirports 为 true 时展开同城多机场的所有组合（PRD §4.1 默认必须 true）。
	AllAirports bool
	// RoundTrip 为 true 时按往返查（首批只实现单程，聚合层不传 true）。
	RoundTrip bool
}
    QueryRequest 是渠道报价查询的入参（渠道无关）。

    聚合层只填这几个字段；渠道自己决定怎么解析城市码、查哪几个上游接口。

type QueryResult struct {
	// Quotes 是本次查到的报价（渠道自己的口径已盖章）。
	Quotes []Quote
	// DepAirports 是本次实际查过的出发机场码（用于 coverage.depAirportsQueried）。
	DepAirports []string
	// ArrAirports 是本次实际查过的到达机场码。
	ArrAirports []string
	// Truncated 表示触发了渠道自身的请求数上限，部分组合没查。
	Truncated bool
	// DroppedCombinations 是被上限截掉的机场组合数。
	DroppedCombinations int
}
    QueryResult 是渠道报价查询的结果。

    Quotes 里只放**有价**的报价（无价条目不出现，PRD §3.2 第 211 行 / §4.1 第 610 行）；
    渠道正常但整条查询没有价时，Quotes 为空且没有错误。

type Quote struct {
	// Channel 是报价来源渠道。
	Channel channelid.ID
	// ChannelLabel 是渠道中文名。
	ChannelLabel string
	// Kind 是报价粒度。
	Kind Kind
	// PriceBasis 是含税口径。
	PriceBasis PriceBasis
	// Note 是口径提示文案。
	Note string
	// TotalCents 是成人 1 人单程总价（分），排序键。
	TotalCents int64
	// FareCents 是票面价（分）。
	FareCents int64
	// TaxCents 是税费（分）。
	TaxCents int64
	// PriceBreakdownKnown 表示是否知道票面/税费拆分。
	PriceBreakdownKnown bool
	// Currency 是币种。
	Currency string
	// Passenger 是乘客构成。
	Passenger Passenger
	// Cabin 是舱位名，拿不到时为空。
	Cabin string
	// DetailLevel 是信息粒度。
	DetailLevel DetailLevel
	// Date 是出行日期 YYYY-MM-DD。
	Date string
	// Stops 是经停次数。
	Stops int
	// TotalDurationMin 是总时长（分钟），拿不到时为 nil。
	TotalDurationMin *int
	// Segments 是航段明细；仅明细级报价（detailLevel=list）非空。
	Segments []Segment
	// Route 是航线信息（城市名 / 该渠道城市码 / 机场三字码）。
	Route Route
	// FlightNo 是航班号；仅明细级报价非空。
	FlightNo string
	// BuildPriceCents 是航司舱位基准价（分）。
	//
	// **不作对外 totalPrice、不参与排序**（AC-2.3 / PRD §3.3）：
	// 它是不含附加费的舱位基准价，当到手价会让用户看到的价低于真实到手价。
	// HasBuildPrice 为 false 时本字段无意义。
	BuildPriceCents int64
	// HasBuildPrice 表示 BuildPriceCents 是否有意义。
	HasBuildPrice bool
	// Discount 是上游给的折扣原文（如 "8.5"）。
	//
	// **只保留原样**：上游文案与 PRD §3.3 的读法不一致（12 = 12% 折 / 8.5 = 折后系数），
	// 判不准就不给语义；出参层能转成数字就转，转不了就不给该字段。
	Discount string
	// ObservedAt 是观测时刻。
	ObservedAt time.Time
	// Stale 表示是否来自缓存。
	Stale bool
	// Bookable 表示是否为可出票报价（首批全部为 false）。
	Bookable bool
}
    Quote 是归一化后的单条报价（内部表示，金额一律整数分）。

func NewQuote(id channelid.ID, date string, totalCents int64) (Quote, error)
    NewQuote 按「渠道 + 日期 + 总价（分）」便捷构造一条已盖章的报价。

    自动填 Currency=CNY 与 Passenger{Adult: 1}（首批口径是成人 1 人单程价）； 票面与税的拆分未知时按
    fare=total、tax=0 处理并置 PriceBreakdownKnown=false， 上游确实给得出拆分时由调用方在返回后改写
    FareCents / TaxCents / PriceBreakdownKnown。

func Stamp(q Quote, id channelid.ID) (Quote, error)
    Stamp 给一条报价盖上渠道的固定口径：kind / priceBasis / note / 渠道标签 / 默认 detailLevel /
    默认币种（CNY）。

    comparable 不在这里赋值：它由 QuoteComparable 从盖好的 kind 与 priceBasis 推导，
    避免出现第二处口径。未知渠道返回 apperr.ErrInvalidInput。

type Route struct {
	// DepCity 是出发城市名。
	DepCity string
	// DepCode 是出发城市在该渠道的码。
	DepCode string
	// DepAirport 是出发机场三字码。
	DepAirport string
	// ArrCity 是到达城市名。
	ArrCity string
	// ArrCode 是到达城市在该渠道的码。
	ArrCode string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
}
    Route 是归一化后的航线信息。

    DepCode / ArrCode 是**该渠道自己的**城市码（飞猪城市码 ≠ IATA， PRD §4.3 的硬要求）；DepAirport /
    ArrAirport 是机场三字码。

type Segment struct {
	// FlightNo 是航班号。
	FlightNo string
	// DepAirport 是出发机场三字码。
	DepAirport string
	// DepTerminal 是出发航站楼（可能为空串）。
	DepTerminal string
	// DepTime 是出发时刻原文（上游给什么就存什么）。
	DepTime string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
	// ArrTerminal 是到达航站楼（可能为空串）。
	ArrTerminal string
	// ArrTime 是到达时刻原文。
	ArrTime string
	// DurationMin 是该航段飞行时长（分钟）；nil = 未知。
	DurationMin *int
	// Aircraft 是机型。
	Aircraft string
	// Stops 是该航段的经停次数。
	Stops int
}
    Segment 是归一化后的航段明细（内部表示）。

    DurationMin 为 nil = 该航段拿不到真实起降时刻（**不是**「0 分钟」， PRD §7.6）；出参层直接照抄这个指针，nil
    序列化成 null。
```

### `internal/qunarlist`

来源 commit（该包非测试文件的最近改动）：`d6f68e0`

```
package qunarlist // import "flight-mcp/internal/qunarlist"

本文件是「采集会话 = 发请求会话」这条约束在 Go 侧的落点： 凭证 cookie 的作用域判定与**注入集合**的挑选。

# 域判定口径

**沿用凭证面记录的 Domain**：internal/credential 把 cookie 连同它的域一起带出来
（CookiePair.Domain），这里**不另立一套域清单**，只做「覆盖关系」判断 —— cookie 的域必须覆盖列表页 host（host
本身或其父域），才允许注入浏览器上下文。

判据与 internal/httpx 的 host 白名单同形（host 本身或其子域），方向相反： httpx 问「这个 host
能不能被访问」，这里问「这个 cookie 的域能不能带上这个 host」。

覆盖关系由 **internal/credential 的 `DomainCoversHost`** 判定 —— 与
internal/credential、internal/cdp **共用同一套域判定口径**，不各写一套。

# 空域 cookie 不注入

「Domain 为空 ⇒ 按列表页 URL 兜底作用域」这条兜底**已取消**：域未知的 cookie
可能是**别的域**的会话（跨域 cookie 冒充去哪儿域会话的入口），按列表页 URL 兜底等于把它当成去哪儿域的
cookie 注入浏览器上下文。 真机实测：凭证里 25 条 cookie **全部带非空域**，但「空域 ⇒ 兜底」这条分支
在别的凭证上仍是实打实的跨域入口（docs/item23-live-verify-round2-report.md §6.1）。

# 明文纪律（C-3 / C-4）

cookie 值只在内存与 0600 载荷文件之间流动；日志 / 错误文案 / 报告里只允许 cookie 名字。

Package qunarlist 是去哪儿登录态列表渠道（qunar_list）的适配器。

# 这个渠道为什么特殊

上游是 `POST https://m.flight.qunar.com/flight/api/touchInnerList`：

  - **要登录态**：Cookie 里必须有 JSESSIONID（第 1 期的凭证加载器提供）；
  - **要签名**：body 里必须有 Bella（浏览器环境算出来的自研签名， 纯 Go 复现没有成功先例 ⇒ 由 Node/Playwright
    sidecar 提供）。

# 职责划分

  - internal/credential：唯一的凭证面（只读加载器，0600 文件）；
  - internal/sidecar：与 sidecar 的 stdio JSON-RPC 通道（**只走控制数据**）；
  - 本包：请求构造 → 注入 cookie 与签名头 → 发请求 → 解析 → 归一化明细级 Quote， 以及上游业务码 → apperr 分类的映射。

# 密钥面纪律（C-3 / C-4）

Cookie / Bella / pre 等明文只在内存与**仓库外的 0600 临时文件**之间流动；
它们**不得**进日志、进错误文案、进工具返回值。本包的错误文案一律不含明文， 并额外对可能带上载荷的文本做一次脱敏。

CONSTANTS

const (
	// InnerListURL 是上游列表接口。
	InnerListURL = "https://m.flight.qunar.com/flight/api/touchInnerList"
	// ListPageURL 是列表页（Referer 用）。
	ListPageURL = "https://m.flight.qunar.com/ncs/page/flightlist"
	// UserAgent 是上游登记的 UA。
	UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)
    上游接口与固定请求头（PRD §3.6.2 / reference/channel-facts.yaml 的 qunar_list 段）。


TYPES

type Adapter struct {
	// Has unexported fields.
}
    Adapter 是 qunar_list（去哪儿登录态列表）的渠道适配器。

    它同时满足 internal/channel 的 Adapter（ID）与 Querier（Query）契约， 由
    internal/channelset 登记进注册表。

func New(opts Options) *Adapter
    New 造一个 qunar_list 适配器。

func (a *Adapter) ID() channelid.ID
    ID 返回渠道标识。

func (a *Adapter) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error)
    Query 查一次去哪儿列表报价。

    失败语义（PRD §7.1 + 缺口报告 §2.5）：

      - 本地没有凭证 / 凭证里没有会话标识 / 凭证已过期 ⇒ apperr.ErrNoCredential （聚合层据此进
        coverage.channelsSkipped，reason=no_credential，**不算错误**）；
      - 凭证文件存在但内容非法（malformed）或权限过宽 ⇒ 聚合层据此进
        coverage.channelsSkipped，reason=malformed_credential；
      - 上游 code=7 / bstatus.code=10004 ⇒ apperr.ErrRiskControl（风控优先）；
      - 上游 code=8 / 登录页 HTML ⇒ apperr.ErrAuthRequired；
      - 上游 code=-1 / bstatus.code=1999 ⇒ apperr.ErrSignatureFailed（**不是**无数据）；
      - sidecar 未就绪 / 超时 ⇒ apperr.ErrChannelUnavailable。

type Mode int
    Mode 决定列表请求由谁发出。

const (
	// ModeSignThenPost：Go 侧构造请求体与请求头，**自己**发列表请求（默认）。
	//
	// Cookie 来自第 1 期的凭证加载器（唯一的凭证面），签名头来自 sidecar。
	ModeSignThenPost Mode = iota
	// ModeSidecarSearch：sidecar 算签名并**自己**发列表请求（浏览器侧会话的路径）。
	//
	// 响应体同样走 0600 文件回传，Go 侧只负责解析与归一化。
	ModeSidecarSearch
)
type Options struct {
	// CredentialPath 是凭证文件路径（**只放路径**，绝不放明文）。
	CredentialPath string
	// Sidecar 是 sidecar 客户端。
	Sidecar Sidecar
	// HTTPClient 是发列表请求用的客户端；nil 表示用默认客户端（20s 超时）。
	HTTPClient *http.Client
	// Mode 决定由谁发列表请求。
	Mode Mode
	// Endpoint 是上游列表接口地址；空表示用 InnerListURL。
	//
	// **只给离线测试用**（把请求指到 httptest 服务器）；生产留空。
	Endpoint string
	// Now 供测试注入时钟；nil 表示 time.Now。
	Now func() time.Time
}
    Options 是适配器参数。

type Sidecar interface {
	// Sign 算签名：输入读 inputPath，签名载荷写 outputPath。
	Sign(ctx context.Context, inputPath, outputPath string) (sidecar.Result, error)
	// Search 算签名并发列表请求：响应载荷写 outputPath。
	Search(ctx context.Context, inputPath, outputPath string) (sidecar.Result, error)
}
    Sidecar 是 sidecar 能力的最小契约（测试注入假实现，不起浏览器、不触网）。

```

**符号位置（`grep -n` 实测，非凭印象）**：

| 符号 | 位置 |
|---|---|
| `InnerListURL` | `internal/qunarlist/envelope.go:33` |
| `ListPageURL` | `internal/qunarlist/envelope.go:35` |
| `UserAgent` | `internal/qunarlist/envelope.go:37` |
| `Adapter` | `internal/qunarlist/adapter.go:63` |
| `New` | `internal/qunarlist/adapter.go:70` |
| `(*Adapter).ID` | `internal/qunarlist/adapter.go:88` |
| `(*Adapter).Query` | `internal/qunarlist/adapter.go:124` |
| `Mode` | `internal/qunarlist/adapter.go:20` |
| `ModeSignThenPost` | `internal/qunarlist/adapter.go:26` |
| `ModeSidecarSearch` | `internal/qunarlist/adapter.go:30` |
| `Options` | `internal/qunarlist/adapter.go:42` |
| `Sidecar` | `internal/qunarlist/adapter.go:34` |

### `internal/redact`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

```
package redact // import "flight-mcp/internal/redact"

Package redact 负责日志、错误文案与调试输出里的敏感信息脱敏。

脱敏表照抄 docs/qunar-auth-cookie-design.md 第四章： cookie 值只留名字、长度与
sha256 前 8 位指纹；Bella / pre / piccolo / shirley 截断； URL query 里的
token/key/sig/Bella/pre/cookie 整键替换；响应体先脱敏再截断。

CONSTANTS

const (
	// Redacted 是整体脱敏后的占位串（Cookie / Set-Cookie / Authorization 头、URL 敏感键的值）。
	Redacted = "<redacted>"
	// SignaturePrefixLength 是签名类参数保留的前缀长度。
	//
	// 取 8 位与设计文档第四章的示例一致（Bella=9f2a1c88…(len=128)、pre=7d1e0a93…(len=46)）。
	SignaturePrefixLength = 8
)
    常量。

const (
	// DefaultMaxBodyBytes 是响应体默认上限：2KB。
	DefaultMaxBodyBytes = 2048
	// DefaultHTMLHeadBytes 是 HTML 头部默认长度：200 字符。
	DefaultHTMLHeadBytes = 200
	// FingerprintLength 是指纹长度：sha256 前 8 位。
	FingerprintLength = 8
)
    默认值。


FUNCTIONS

func Fingerprint(s string) string
    Fingerprint 返回凭证原文的指纹：sha256 前 8 位十六进制。


TYPES

type Options struct {
	// MaxBodyBytes 是响应体脱敏后保留的最大字节数，默认 2048。
	MaxBodyBytes int
	// HTMLHeadBytes 是 HTML 登录页保留的头部字符数，默认 200。
	HTMLHeadBytes int
}
    Options 控制脱敏输出的长度上限。

func DefaultOptions() Options
    DefaultOptions 返回默认上限。

type Redactor struct {
	// Has unexported fields.
}
    Redactor 按表脱敏。

func New(opts Options) *Redactor
    New 构造脱敏器。未设置的上限回落到默认值。

func (r *Redactor) Body(body []byte) string
    Body 脱敏响应体：先脱敏再截断，默认上限 2048 字节。

    被截断时在末尾追加 …(truncated, total=NNNB)，total 是上游原始长度； 追加后整体仍不超过上限。

func (r *Redactor) CookieValue(name, value string) string
    CookieValue 脱敏单个 cookie 值：只留名字、长度与指纹。

    形如 JSESSIONID(len=32,fp=ab12cd34)，不含任何明文。

func (r *Redactor) HTML(body []byte) string
    HTML 脱敏 HTML 登录页：只输出长度 + 脱敏后的前若干字符（默认 200 字符）。

    形如 login page html (1204B): <!DOCTYPE html>…

func (r *Redactor) Header(key, value string) string
    Header 脱敏单个请求/响应头的值。

    Cookie / Set-Cookie / Authorization 整体替换成 <redacted>； Bella / pre / piccolo
    / shirley 这类签名头只留前缀 + 长度； 其余头原样返回。

func (r *Redactor) Headers(h http.Header) map[string]string
    Headers 脱敏整组头，返回 key → 脱敏后的值。

    同一个头有多个值时用 "; " 连接（Cookie / Set-Cookie / Authorization 已被整体替换，多值无意义）。

func (r *Redactor) Signature(value string) string
    Signature 脱敏签名类参数：只留前若干字符 + 长度。

    形如 ab12cd34…(len=64)；原值短于保留长度时只标长度。

func (r *Redactor) URL(rawURL string) string
    URL 脱敏 URL 里的敏感 query 参数。

    token / key / sig / bella / pre / cookie 整键替换成 <redacted>； piccolo / shirley
    按签名规则截断。URL 的其余部分原样保留。

    只就地改写 query 参数的值，不重新编码、不拆 fragment： 真实签名值里带 "##"（piccolo 的 envHash），按
    fragment 切分会把它截断错。

```

### `internal/sidecar`

来源 commit（该包非测试文件的最近改动）：`1a74396`

```
package sidecar // import "flight-mcp/internal/sidecar"

Package sidecar 是 Node/Playwright sidecar 的 stdio JSON-RPC 客户端。

协议：一行一个 JSON 对象（NDJSON），请求与响应都是 JSON-RPC 2.0 的形状。

    请求：{"jsonrpc":"2.0","id":1,"method":"sign","params":{"inputPath":"…","outputPath":"…"}}
    成功：{"jsonrpc":"2.0","id":1,"result":{"ok":true,"fingerprint":"ab12cd34"}}
    失败：{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"…"}}

# 密钥面纪律（C-3 / C-4）

JSON-RPC 通道上**只走控制数据**：方法名、ok、指纹、错误分类。 Bella / pre / Cookie / 请求体 / 响应体这些载荷一律走
**0600 文件**（仓库外的临时目录）， 由本包的调用方（internal/qunarlist）负责创建与销毁。 sidecar 自己的 stdout /
stderr 也不得出现明文 —— 客户端只把 stderr 记成 「末几行 + 长度」用于诊断，且**不**把它拼进对外错误文案。

# 生命周期

进程**懒启动**：New 只登记参数，第一次 Call 才 spawn；Close 负责收掉进程。

CONSTANTS

const (
	// DefaultTimeout 是单次调用的默认超时（缺口报告 §4 第 2 期：sidecar 超时 20s）。
	DefaultTimeout = 20 * time.Second

	// DefaultScriptRelPath 是 sidecar 入口脚本相对仓库根的路径。
	DefaultScriptRelPath = "scripts/qunar-bella-sidecar/main.js"
)
const (
	// FileMode 是载荷文件的权限。
	FileMode = 0o600
	// DirMode 是载荷目录的权限。
	DirMode = 0o700
)
    载荷载体的权限：0600（明文载荷只允许落在内存与 0600 文件之间 —— C-3 / C-4）。


VARIABLES

var (
	// ErrNotReady 表示 sidecar 进程没起来、或者已经退出（管道关闭）。
	ErrNotReady = errors.New("sidecar 未就绪")
	// ErrTimeout 表示本次调用超过预算。
	ErrTimeout = errors.New("sidecar 调用超时")
	// ErrRemote 表示 sidecar 返回了 JSON-RPC 错误对象。
	ErrRemote = errors.New("sidecar 返回错误")
	// ErrClosed 表示客户端已被关闭。
	ErrClosed = errors.New("sidecar 客户端已关闭")
)
    失败原因（调用方用 errors.Is 判定）。


FUNCTIONS

func DefaultScriptPath() string
    DefaultScriptPath 返回 sidecar 入口脚本的默认路径（相对仓库根定位）。

    取法与 internal/cdp 的 moduleRoot 同口径：源码路径取不到时（-trimpath 之类的构建） 回落到「从工作目录向上找
    go.mod」。取不到时返回空串（调用方据此报「未就绪」）。

func ReadFile(path string, value any) error
    ReadFile 读一个 JSON 载荷文件。

func WriteFile(path string, value any) error
    WriteFile 把载荷写成 JSON 文件（0600）。

    目录不存在时按 0700 建；写完再显式 chmod 一次（umask 只会把权限改窄， 但这里要保证「**不宽于** 0600」这条硬约束）。


TYPES

type Client struct {
	// Has unexported fields.
}
    Client 是 sidecar 的 stdio JSON-RPC 客户端（零值不可用，用 New 创建）。

func New(opts Options) *Client
    New 造一个客户端：**不启动进程**（第一次 Call 时懒启动）。

func (c *Client) Call(ctx context.Context, method string, params map[string]any, out *Result) error
    Call 发一次 JSON-RPC 调用，结果写进 out（out 可为 nil）。

func (c *Client) Close() error
    Close 收掉 sidecar 进程。

func (c *Client) Ping(ctx context.Context) (Result, error)
    Ping 做一次离线握手（sidecar 不起浏览器、不触网）。

func (c *Client) Search(ctx context.Context, inputPath, outputPath string) (Result, error)
    Search 让 sidecar 算签名**并**发列表请求：响应写到 outputPath（0600）。

func (c *Client) Sign(ctx context.Context, inputPath, outputPath string) (Result, error)
    Sign 让 sidecar 算签名：输入从 inputPath 读，签名载荷写到 outputPath（0600）。

    两个路径都由调用方在**仓库外**的临时目录里创建。

func (c *Client) StderrTail() []string
    StderrTail 返回 sidecar 最近的 stderr 行（诊断用，可能为空）。

type Options struct {
	// ScriptPath 是 sidecar 入口脚本路径；空表示用 DefaultScriptPath()。
	ScriptPath string
	// NodePath 是 node 可执行文件路径；空表示用 PATH 里的 node。
	NodePath string
	// WorkDir 是 sidecar 进程的工作目录；空表示用脚本所在目录。
	WorkDir string
	// Timeout 是单次调用超时；零表示 DefaultTimeout。
	Timeout time.Duration
}
    Options 是客户端参数。

type Result struct {
	// OK 是 sidecar 的成功标志。
	OK bool `json:"ok"`
	// Fingerprint 是 sha256 前 8 位指纹（可进日志）。
	Fingerprint string `json:"fingerprint,omitempty"`
	// Name / Version / Protocol 只在 ping 的响应里出现。
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}
    Result 是 sidecar 成功响应的 result 体。

    这里只有控制数据：指纹可以进日志与响应，其余字段一律不是载荷。

```

**符号位置（`grep -n` 实测，非凭印象）**：

| 符号 | 位置 |
|---|---|
| `DefaultTimeout` | `internal/sidecar/client.go:40` |
| `DefaultScriptRelPath` | `internal/sidecar/client.go:43` |
| `FileMode` | `internal/sidecar/file.go:13` |
| `DirMode` | `internal/sidecar/file.go:15` |
| `ErrNotReady` | `internal/sidecar/client.go:58` |
| `ErrTimeout` | `internal/sidecar/client.go:60` |
| `ErrRemote` | `internal/sidecar/client.go:62` |
| `ErrClosed` | `internal/sidecar/client.go:64` |
| `DefaultScriptPath` | `internal/sidecar/client.go:410` |
| `ReadFile` | `internal/sidecar/file.go:44` |
| `WriteFile` | `internal/sidecar/file.go:22` |
| `Result` | `internal/sidecar/client.go:70` |
| `Options` | `internal/sidecar/client.go:96` |
| `Client` | `internal/sidecar/client.go:108` |
| `New` | `internal/sidecar/client.go:128` |
| `(*Client).Call` | `internal/sidecar/client.go:181` |
| `(*Client).Close` | `internal/sidecar/client.go:165` |
| `(*Client).Ping` | `internal/sidecar/client.go:136` |
| `(*Client).Search` | `internal/sidecar/client.go:155` |
| `(*Client).Sign` | `internal/sidecar/client.go:145` |
| `(*Client).StderrTail` | `internal/sidecar/client.go:344` |

### `internal/suggest`

来源 commit（该包非测试文件的最近改动）：`03da6c9`

```
package suggest // import "flight-mcp/internal/suggest"

Package suggest 是行程建议的领域层。

它是纯函数：不触网、不读时钟、不用随机源、不遍历 map 输出， 同一输入两次调用必须输出逐字节相同（不变式 I-3）。

建议里的价格与日期必须真实命中 PriceIndex（不变式 I-1）：查不到就丢弃， 绝不自造价格——自造价格是 skill 的活，这里不做。

CONSTANTS

const (
	// DefaultMinSavingCents 是 R-1 的省额门槛：100 元。
	DefaultMinSavingCents int64 = 10000
	// DefaultMaxDurationDeltaMin 是 R-2 的时长增量上限：180 分钟。
	DefaultMaxDurationDeltaMin = 180
	// DefaultMinLayoverMin 是 R-3 的中转下限：90 分钟。
	DefaultMinLayoverMin = 90
	// DefaultMaxLayoverMin 是 R-4 的中转上限：300 分钟。
	DefaultMaxLayoverMin = 300
	// DefaultMinStayHours 是 R-5 的每城停留下限：12 小时。
	DefaultMinStayHours = 12
	// DefaultMaxDateShiftDays 是 R-9 的日期平移范围：±3 天。
	DefaultMaxDateShiftDays = 3
	// DefaultAbsoluteMaxDateShiftDays 是日期平移的绝对上限：7 天。
	DefaultAbsoluteMaxDateShiftDays = 7
	// DefaultMaxCandidates 是候选总数上限（PRD §4.6 的 maxCandidates）。
	DefaultMaxCandidates = 6
)
    默认阈值（PRD §5.2）。阈值可配置，未设置的项用这里的默认值。

const (
	RuleMinSaving         = "R-1"
	RuleMaxDurationDelta  = "R-2"
	RuleMinLayover        = "R-3"
	RuleMaxLayover        = "R-4"
	RuleMinStay           = "R-5"
	RuleNoFewerDays       = "R-6"
	RuleSameCountrySet    = "R-7"
	RuleKeepFirstLastCity = "R-8"
	RuleDateShift         = "R-9"
	RuleNoAutoAdopt       = "R-10"
)
    规则编号（R-1..R-10）。

const (
	// DayStatusCovered 是「当天拿到了价格」。
	DayStatusCovered = "covered"
	// DayStatusNotCovered 是「当天没拿到价格」（限流 / 无数据）。
	// 未覆盖的天必须显式出现在结果里，不得省略（否则用户会误以为那天没低价）。
	DayStatusNotCovered = "not_covered"
)
    逐日状态（PRD §4.4）。

const PriceModeSumOfLegLowest = "sum_of_leg_lowest"
    PriceModeSumOfLegLowest 是取价模式：各段最低价之和（PRD §4.5）。

    它是**参考价**，不是一张联程票的到手价；对外输出必须带上这个标记。


FUNCTIONS

func AnchorWindow(anchor time.Time) []string
    AnchorWindow 返回无明确日期时的试算窗口（锚点 ±3 天，共 7 天，PRD §6.1）。

    锚点由调用方传入：建议层不读时钟，同一输入两次调用必须输出逐字节相同。

func Judge(cfg Config, baseline, candidate Option) (Suggestion, Delta)
    Judge 判定一个候选方案相对基准方案是否满足全部采纳规则（PRD §5.2 阈值表）。

    返回值：
      - Suggestion：判定结果（meetsConstraints / violations / savingCents /
        durationDeltaMin / needsUserConfirm / costs / origin / changeSummary /
        delta）。
      - Delta：候选相对基准的变化（总天数、是否改变城市顺序、每城停留夜数、时长差）。

    时长口径（PRD §5.5 / §7.6）：
      - 候选或基准任一拿不到真实起降时刻 ⇒ 时长一律按**未知**处理： 不算时长差、不产出 duration_added 代价、R-2
        按不通过处理（保守）；
      - 未知不拿 0 顶替：Suggestion.DurationMin / DurationDeltaMin 出 nil，
        Delta.DurationMin 出 nil；出参层也不许出现「差 0 分钟 / 与基准持平」 这类把未知说成已知的表述（PRD §7.6 /
        §4.5 / AC-9.7）。
      - **已知 0 是合法值**：时长差为 0（「调顺序不增加总时长」，PRD §4.5 示例 "delta": {"durationMin":
        0}）必须原样保持 0，不得塌成 nil—— 判「未知」只认 durationKnown，不认「值是不是 0」（PRD §7.6）。
      - 价格差与时长无关，照算（省了多少钱不需要知道时刻）。

    阈值只从 cfg 读：cfg 的未设置项（负值）用默认阈值（见 Config 的说明）， 判定代码里不另写一份常量。规则编号用包级 Rule*
    常量（R-1..R-10）。

    本函数是纯函数：不读时钟、不遍历 map 输出，同一输入两次调用输出逐字节相同。

func WindowDates(startDate string, days int) ([]string, error)
    WindowDates 构造日期窗口：startDate 起连续 days 天（YYYY-MM-DD）。

    days 的合法范围是 1..31（PRD §4.4 / §6.1），越界与日期格式非法都返回错误。


TYPES

type Config struct {
	// MinSavingCents 是 R-1：相对基线至少省多少分。
	MinSavingCents int64
	// MaxDurationDeltaMin 是 R-2：总时长最多增加多少分钟。
	MaxDurationDeltaMin int
	// MinLayoverMin 是 R-3：中转最短多少分钟。
	MinLayoverMin int
	// MaxLayoverMin 是 R-4：中转最长多少分钟。
	MaxLayoverMin int
	// MinStayHours 是 R-5 的门槛值（小时）。本层拿不到起降时刻、判不了小时口径
	// （PRD §7.6），R-5 实际按夜数口径判定，门槛按 MinStayHours 折算成夜数
	// （见 Config.minStayNights）。
	MinStayHours int
	// MaxDateShiftDays 是 R-9：日期平移最多几天。
	MaxDateShiftDays int
	// AbsoluteMaxDateShiftDays 是日期平移的绝对上限。
	AbsoluteMaxDateShiftDays int
	// MaxCandidates 是候选总数上限（PRD §4.6 的 maxCandidates）；
	// 负值 = 未设置（用默认 DefaultMaxCandidates），0 = 不限个数。
	MaxCandidates int
	// RequireSameCountrySet 是 R-7 开关（PRD §4.6 constraints）；nil = 未设置（默认开启）。
	RequireSameCountrySet *bool
	// KeepFirstLastCity 是 R-8 开关；nil = 未设置（默认开启）。
	KeepFirstLastCity *bool
	// AllowOrderChange 是否生成「调整城市顺序」候选；nil = 未设置（默认开启）。
	AllowOrderChange *bool
	// AllowExtraStopCity 是否生成「加中转站」候选；nil = 未设置（默认开启）。
	AllowExtraStopCity *bool
}
    Config 是建议规则阈值与候选生成开关（PRD §4.6 的 constraints / §5.2 的阈值表）。

    阈值的「未设置」与「显式设为 0」必须能分得开：负值表示未设置（用该项的默认阈值）， 0 表示显式设成 0——这样
    minSavingYuan=0（接受任何降价）、maxDateShiftDays=0（禁止平移） 这类约束才配得出来（PRD §4.6
    constraints 入参）。

    整份配置请从 DefaultConfig() 起步：零值 Config{} 等于「所有阈值都显式设成 0」。

func DefaultConfig() Config
    DefaultConfig 返回默认阈值。

type Cost struct {
	// Kind 是代价的种类（如 order_changed / duration_added / date_shifted）。
	Kind string `json:"kind"`
	// Detail 是人类可读的说明。
	Detail string `json:"detail"`
}
    Cost 是一条代价说明（如「游玩顺序改变，需调整酒店与门票预订」）。

type DateWindowResult struct {
	// Days 是窗口内的逐日结果（含未覆盖的天）。
	Days []DayQuote
	// CheapestDate 是最便宜的那天；全部无价时为 nil。
	CheapestDate *string
	// SecondCheapestDate 是次便宜的那天；不足两天有价时为 nil。
	SecondCheapestDate *string
	// MinCents 是窗口内的最低价（分）；全部无价时为 0。
	MinCents int64
	// DeltaVsStartCents 是最低价相对窗口首日价的差额（分，可为负）。
	DeltaVsStartCents int64
	// CoveredCount 是拿到价格的天数。
	CoveredCount int
	// TotalCount 是窗口内的总天数。
	TotalCount int
}
    DateWindowResult 是日期窗口的比价结论（PRD §4.4 的 results 聚合）。

func PickCheapestDates(days []DayQuote) DateWindowResult
    PickCheapestDates 从逐日结果里挑出最便宜与次便宜的两天（PRD §4.4 / §6.2）。

    口径：
      - 只统计有价的天（HasPrice=true）；未覆盖的天仍然出现在 Days 里，不得省略；
      - 最便宜 / 次便宜按价格升序取前两个，同价按窗口内先后取；
      - DeltaVsStartCents = 最低价 − 窗口首日价；首日无价时为 0。

    本函数是纯函数：不读时钟、不排序 map，同一输入两次调用结果一致。

type DayQuote struct {
	// Date 是该天的日期 YYYY-MM-DD。
	Date string
	// TotalCents 是该天的总价（分）；HasPrice 为 false 时无意义。
	TotalCents int64
	// HasPrice 表示该天是否拿到了价格。
	HasPrice bool
	// Status 是该天的状态：covered / not_covered。
	Status string
	// Reason 是未覆盖原因（如 RateLimited）；未覆盖时必须非空。
	Reason string
	// Channel 是当日最优报价的来源渠道。
	Channel channelid.ID
	// Quote 是当日最优报价明细；HasPrice 为 false 时必须是 nil。
	Quote *price.Quote
}
    DayQuote 是日期窗口里某一天的结果。

type Delta struct {
	// TotalDays 是候选的总天数。
	TotalDays int `json:"totalDays"`
	// OrderChanged 表示城市访问顺序是否变化。
	OrderChanged bool `json:"orderChanged"`
	// NightsPerCity 是候选的每城停留夜数。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// DurationMin 是相对基线的时长差（分钟）；nil = 未知
	// （候选或基准任一拿不到真实起降时刻，PRD §4.5 / §7.6）。
	//
	// **0 是合法的已知值**：「调顺序不增加总时长」时就是 0（PRD §4.5 示例
	// "delta": {"durationMin": 0}），必须保持 0，不得塌成 nil——
	// 判「未知」只认 DurationKnown，不认「值是不是 0」（PRD §7.6）。
	DurationMin *int `json:"durationMin"`
}
    Delta 是候选相对基准方案的变化量。

type Engine struct {
	// Has unexported fields.
}
    Engine 是建议引擎。

type IndexEntry struct {
	// Channel 是报价来源渠道。
	Channel channelid.ID
	// Kind 是报价粒度。
	Kind price.Kind
	// Date 是价格对应的日期 YYYY-MM-DD。
	Date string
	// TotalCents 是总价（分）。
	TotalCents int64
	// LegIndex 是对应的第几段（从 0 开始）。
	LegIndex int
	// DurationMin 是该报价的总时长（分钟）。
	//
	// 0 = 该条报价没有真实时长（**不是**「0 分钟」）：取价时会把这一段的
	// 时长置为未知（Leg.DurationMin = nil），不许把 0 原样带进出参层
	// （PRD §7.6：拿不到时刻出 null 不是 0）。
	// 本字段是**内部取价输入**，不对外序列化。
	//
	// 「有没有真实时刻」由取价结果推导（见 price.go 的 priceLegs），不看本字段
	// 的数值是不是 0（PRD §7.6：判「未知」只认 durationKnown）。
	DurationMin int
	// Dep 是该条报价的出发城市（可选）。
	//
	// 填了 Dep/Arr 的条目按「航线」寻址（(dep, arr, date)），
	// 没填的按「段号」寻址（(LegIndex, date)）。
	// 加中转站候选会把一段拆成两段，拆出来的段在索引里没有自己的段号，
	// 必须靠航线才能命中（PRD §4.6 候选生成规则 ①）。
	Dep string
	// Arr 是该条报价的到达城市（可选），见 Dep。
	Arr string
}
    IndexEntry 是价格索引里的一条真实价格记录。

type Leg struct {
	// Dep 是出发城市。
	Dep string `json:"dep"`
	// Arr 是到达城市。
	Arr string `json:"arr"`
	// Date 是出发日期 YYYY-MM-DD。
	Date string `json:"date"`
	// Countries 是该段经过的国家集合（用于 R-7）。
	Countries []string `json:"countries,omitempty"`
	// DurationMin 是该段总时长（分钟）；nil = 拿不到真实时长
	// （不许用 0 顶替未知：PRD §4.5 / §7.6）。
	//
	// 第三批出参映射（internal/mcpserver 的 ItineraryLeg 逐段 durationMin *int）：
	// **直接照抄这个指针**，nil 就是 null；不许用 durationKnown==false 反推一个 0
	// （PRD §7.6 / AC-9.7：判「未知」只认 durationKnown，不认「值是不是 0」）。
	DurationMin *int `json:"durationMin"`
	// TransferCities 是中转城市列表。
	TransferCities []string `json:"transferCities,omitempty"`
	// LayoverMin 是中转停留分钟数；0 表示直飞或中转时长算不出来
	// （算不出来时该段不参与 R-3/R-4 判定，见 price.go 的 transferLayover）。
	LayoverMin int `json:"layoverMin,omitempty"`
}
    Leg 是行程的一段。

type LegMetrics struct {
	// NightsPerCity 是每城停留夜数（段间日期差推出的夜数）。
	NightsPerCity map[string]int
	// TotalDays 是行程总天数。
	TotalDays int
}
    LegMetrics 是行程的行程度量结果。

func MeasureLegs(legs []Leg) LegMetrics
    MeasureLegs 度量一段行程的每城停留夜数与总天数（PRD §5.1）。

    口径：
      - 每城停留夜数 = 抵达该城的日期 → 离开该城的日期 的天数差（段间日期差）； 同一城市被多次停留时夜数累加（该城全程共待几晚）。
      - 总天数 = 最后一段的日期 − 第一段的日期 + 1。

    日期解析不出来的段不计入夜数；首尾日期都解析不出来时总天数为 0。 本函数是纯函数：不读时钟、不遍历 map 输出，同一输入两次调用结果一致。

type Option struct {
	// Label 是候选的标签（如「方案B」）。
	Label string
	// Legs 是候选的航段。
	Legs []Leg
	// TotalCents 是候选总价（分）。
	TotalCents int64
	// DurationMin 是方案总时长（分钟）。
	//
	// 0 = 无时长信息（**不是**「0 分钟」）：取价不可核验时就是 0。
	// 对外一律用 *int 表达未知（Suggestion.DurationMin / Delta.DurationMin 出 nil，
	// PRD §7.6），本字段不直接对外序列化。
	//
	// 「有没有真实时刻」只看 DurationKnown 字段，本字段的 0 只表示「输入没给总时长」；
	// 已知 0 的合法场景是**时长差**（见 Delta.DurationMin：调顺序不增加总时长）。
	DurationMin int
	// DurationKnown 表示是否拿到了真实起降时刻（PRD §5.5 档位判定的唯一依据）。
	//
	// 候选生成时不用它：候选的 durationKnown 由取价结果推导（见 price.go）。
	// 这个字段只用于「基准方案」——基准是调用方给的，它拿没拿到时刻只有调用方知道。
	DurationKnown bool
	// Countries 是候选经过的国家集合（用于 R-7）。
	Countries []string
	// NeedsVisa 表示该候选需要新增签证 / 过境许可（PRD §5.3 / §5.4）。
	NeedsVisa bool
	// Origin 是候选由哪条规则生成：add_transfer / reorder / date_shift。
	Origin string
	// ChangeSummary 是人话描述（如「首尔→釜山 改为 釜山→首尔」）。
	ChangeSummary string
}
    Option 是一个候选行程方案：判定（Judge）与取价（PriceOption）的输入。

    它是「一个方案」而不是「一条建议」：还没有经过规则判定， 也没有被强制绑定到某条取价口径上。

type OptionPrice struct {
	// PriceMode 是取价模式；本包只产出 sum_of_leg_lowest（PRD §4.5）。
	PriceMode string
	// TotalCents 是取价总额（分）。
	TotalCents int64
	// Comparable 表示该总价能否参与跨渠道比价结论。
	// 恒按 PRD §3.2 的公式判定：comparable = (kind == flight_detail && priceBasis != tax_unknown)；
	// 某段查不到价时恒为 false。
	Comparable bool
}
    OptionPrice 是一个方案的取价结论。

type PriceIndex struct {
	// Has unexported fields.
}
    PriceIndex 是建议层唯一的取价来源。

func NewPriceIndex(entries []IndexEntry) PriceIndex
    NewPriceIndex 用价格条目构造价格索引。

    索引是建议层唯一的取价来源（不变式 I-1）：查不到就丢弃，绝不自造价格。 构造时复制一份条目，调用方后续改不动索引内部。

func (p PriceIndex) Entries() []IndexEntry
    Entries 返回索引里的全部条目（副本，顺序与构造时一致）。

type PricedOption struct {
	// Option 是被取价的原方案。
	Option
	// Price 是取价结论。
	Price OptionPrice
	// LegsWithoutPrice 是查不到价的航段下标（从 0 开始）。
	LegsWithoutPrice []int
}
    PricedOption 是一个已取价的方案。

func PriceOption(idx PriceIndex, opt Option) PricedOption
    PriceOption 给一个候选方案取价。

    取价模式恒为 sum_of_leg_lowest：每一段取「同一段、同一日期」在索引里 的最低价，累加得总价。某段在索引里查不到价时：

      - 该段下标进 LegsWithoutPrice；
      - Price.TotalCents 只累加查得到的段（**不是**完整总价）；
      - Price.Comparable 为 false（调用方据此把该方案当缺价处理，不得对外宣称总价）。

    取价同时回填各段时长与总时长，并推导 DurationKnown（PRD §4.5）： 时长只有在**每一段**都命中了带真实时长的索引条目时才算已知。

    Comparable 恒按 PRD §3.2 的公式判定：comparable = (kind == flight_detail
    && priceBasis != tax_unknown) （PRD v1.18：第二条件由「必须含税」改为「口径已确证」）。
    口径取自渠道常量表（internal/price），本包不另写一份。

    ⚠️ **同口径约束**（PRD §3.4 前提 2）：本方案的各段可能取自不同渠道， 而不同渠道可能是不同税口径 ⇒ **混口径的段拼在一起 ⇒
    总价不可比**（见 priceLegs）。

type Suggestion struct {
	// Label 是候选的标签。
	Label string `json:"label"`
	// Legs 是候选的航段。
	Legs []Leg `json:"legs"`
	// TotalCents 是候选总价（分）。
	TotalCents int64 `json:"totalCents"`
	// DurationMin 是候选总时长（分钟）；拿不到真实时刻时为 nil（对外出 null，
	// PRD §4.5 / §7.6：不许用 0 顶替未知）。
	DurationMin *int `json:"durationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻。它是档位判定的唯一依据
	// （PRD §5.5 / AC-8.14）：false 时 R-10 不通过、needsUserConfirm=true，
	// 不查城市属国、不按金额另设门槛。
	DurationKnown bool `json:"durationKnown"`
	// SavingCents 相对基线省了多少分（正数表示更便宜）。
	SavingCents int64 `json:"savingCents"`
	// DurationDeltaMin 相对基线多花了多少分钟；nil = 未知
	// （候选或基准任一拿不到真实起降时刻，PRD §4.5 / §7.6）。
	//
	// **0 是合法的已知值**：「调顺序不增加总时长」时就是 0（PRD §4.5 示例
	// "delta": {"durationMin": 0}），必须保持 0，不得塌成 nil——
	// 判「未知」只认 DurationKnown，不认「值是不是 0」（PRD §7.6）。
	DurationDeltaMin *int `json:"durationDeltaMin"`
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool `json:"meetsConstraints"`
	// Violations 是未满足的规则。
	Violations []Violation `json:"violations"`
	// NeedsUserConfirmation 表示需要用户确认才可采纳（R-10：无真实时刻 / 国际线）。
	// 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
	// Go 字段名保留 NeedsUserConfirmation，与 internal/suggest 现有引用保持一致。
	NeedsUserConfirmation bool `json:"needsUserConfirm"`
	// Costs 是这条建议的代价说明（如「游玩顺序改变，需调整酒店与门票预订」）。
	Costs []Cost `json:"costs"`
	// Origin 是候选由哪条规则生成：add_transfer / reorder / date_shift。
	Origin string `json:"origin"`
	// ChangeSummary 是人话描述。
	ChangeSummary string `json:"changeSummary"`
	// Delta 是候选相对基准的变化量（PRD §4.5 / §4.6 的 delta 字段）：
	// 总天数、是否改变城市顺序、每城停留夜数、时长差。
	Delta Delta `json:"delta"`
}
    Suggestion 是一条候选建议。

func GenerateCandidates(cfg Config, baseline Option, idx PriceIndex) []Suggestion
    GenerateCandidates 生成候选行程并逐个判定（PRD §4.6）。

    三类候选：

     1. add_transfer：在相邻两段之间插入一个中转城市；
     2. reorder：对中间城市做全排列（首末城市固定）；
     3. date_shift：整条行程整体前后平移（每城停留夜数保持不变）。

    候选的每个航段都必须能在价格索引里查到真实价格，查不到的候选直接淘汰 （PRD §5.3：调整后无可用航班 →
    该候选直接淘汰，不作为「缺价」候选展示）。

    返回的候选按 PRD §4.6 排序：meetsConstraints=true 的排在前面，组内按 saving 降序；
    再按候选数上限（Config.MaxCandidates）截断。

    候选的 durationKnown **不由候选类型决定**，而是由取价结果决定： 每一段都在价格索引里命中了带真实时长的条目才算已知（见
    priceCandidate）。

type Violation struct {
	// Rule 是规则编号（R-1..R-10）。
	Rule string `json:"rule"`
	// Detail 是人类可读的说明。
	Detail string `json:"detail"`
}
    Violation 是一条未满足的规则。
```


### §1.1 补充：首版生成时漏列的 7 个符号（**现已由 §1 原始输出自动覆盖**，留档备查）

| 包 | 符号 | 语义 |
|---|---|---|
| `internal/price` | `ComparableFormula` | comparable 的唯一公式字符串（`comparable = (kind == flight_detail && priceBasis != tax_unknown)`） |
| `internal/price` | `CurrencyCNY` | 唯一支持的币种 |
| `internal/price` | `FliggyPriceBasisDocPath` | 飞猪国内含税口径的实测结论文档路径（Step 3 产出，**文件现已存在**：`docs/fliggy-price-basis.md`，结论为「未知（未实测确证）」） |
| `internal/channelid` | `AirportSuggestSource` | 机场码解析的来源名（`qunar_airport_suggest`） |
| `internal/redact`、`internal/credential` | `FingerprintLength` | 指纹长度（sha256 前 8 位）——**两个包各有一份同名同值的常量**（`go doc` 把 redact 的 const 块折叠成省略号，故首版未列出） |
| `internal/credential` | `SessionCookieName` | 去哪儿会话 cookie 名（`JSESSIONID`，登录是否完成的判据） |
| `internal/mcpserver` | `Instructions` | 服务说明（随 `tools/list` 出去的 instructions 字段） |

> 这 7 个是首版脚本的抽取盲区（**不是**代码缺失），研发已核对确认存在。**2026-12-06 起 §1 改用 `go doc -all` 原始输出，这 7 个已自动出现在 §1 里**；本表留档，说明它们存在过。

---

## 2. 内部 kind → 对外 errorType → coverage 集合对照表

**权威在 `internal/apperr`**（该包的包注释即这张表，**别处不写第二套映射**）。内部 kind 字符串**只活在 Go 侧**，绝不进响应的 `errorType` 字段（TC-AC4-11）。

| 内部 kind | 对外 errorType（PRD §4.0 枚举） | 落哪个集合 | 是否重试 |
|---|---|---|---|
| `auth_required` | `CredentialRequired`（诊断用） | `channelsSkipped`（`reason=no_credential`） | — |
| `credential_invalid` | `CredentialExpired` | `channelsFailed` | 不重试 |
| `risk_control` | `ChallengeRequired` | `channelsFailed` | 不重试 |
| `network` | `ChannelUnavailable` | `channelsFailed` | 可退避重试 |
| `http_status` | `ChannelUnavailable`（429→`RateLimited`） | `channelsFailed` | 429 不重试 |
| `parse` | `ChannelUnavailable` | `channelsFailed` | 不重试（结构变更） |
| `upstream` | `ChannelUnavailable` | `channelsFailed` | 不重试 |
| `no_data` | `NoData`（**不是错误**） | 不进失败集合 → `dataEmpty=true` | — |
| `invalid_input` | `InvalidArgument` | 整体 `ok=false` | — |
| `not_found` | `NotFound` | 整体 `ok=false` | — |
| `login_required` | `LoginRequired` | `channelsFailed` | 不重试 |
| `internal` | `Internal` | 兜底 | — |
| `timeout` | `Timeout`（**整体超时**，第 13 个内部 kind，`a2183f8`） | **四集合全空** | **不重试** |

**分类优先级（风控优先，顺序不可调换）**：`risk_control`（验证页 / 403 / 滑块 / `code=7` / `bstatus.code=10004`）→ `credential_invalid`（`code=8` 或登录页 HTML）→ `upstream`（`code=-1` / `bstatus.code=1999` / `bstatus.code=-50`）→ `parse` → `http_status`（429 单独给 `RateLimited`）→ `network`。**上游同时给出风控信号与失效信号时按风控算。**

**重试策略**：4xx、429、限流、人机验证**一律不重试**；只有 5xx、网络错误、**渠道级**超时可退避重试（恰好 2 次）。**整体超时（`timeout`）不重试** —— 工具级 15 秒墙钟已耗尽，重试必然超预算。

**整体超时的产出点只有一个：聚合层**。`httpx` 不产出 `ErrTimeout` ⇒ 判定用**聚合层自己的 ctx 状态**（工具级 15 秒墙钟），**不从渠道错误反推**；构造该错误时**必须显式带 `apperr.ClassTimeout`**（**不复用**渠道级的 `network`）。**别和渠道级超时搞混**：渠道级单次请求超时 = `network` → `ChannelUnavailable` + `channelsFailed` + `channelsQueried` + 退避重试 2 次；两者对外表现完全不同。

**coverage 三条不变式**（`internal/coverage` 的包注释，PRD §4.1）：

1. `channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、两两互斥）；
2. `channelsSkipped ∩ channelsQueried == ∅`——无凭证的鉴权渠道**只在** `channelsSkipped`（`reason="no_credential"`，诊断 `errorType="CredentialRequired"`），既不在 `channelsQueried`、也不在 `channelsFailed`；
3. `AllChannelsUnavailable` **只在「实际尝试的渠道非空且全部失败」**时触发——**被跳过的渠道不参与**。

**`dataEmpty` 口径**：`dataEmpty` **只由 A 类（免凭证）渠道决定**——鉴权渠道的缺席（`channelsSkipped` 或 `channelsFailed`）**不得**置 `dataEmpty=true`；只有「渠道正常但无报价」才置 `true`。

---

## 3. 渠道 → `kind` / `priceBasis` / `comparable` 对照表

**权威在 `internal/price` 的 `bases` 表**（`BasisOf(channelid.ID)` / `AllBases()`），`reference/channel-facts.yaml` 与 `PRD §3.2` 与之对齐。

| 渠道 `go_id` | 渠道标签 | `kind` | `priceBasis` | `comparable` | 默认 `detailLevel` | `note`（固定文案，逐字） |
|---|---|---|---|---|---|---|
| `qunar_lowprice` | 去哪儿低价库 | `route_min` | `tax_excluded`（✅ **含税口径已确证为不含税**，F6 已销账，2026-12-09 owner 拍板 —— **结构同一性**判据：低价库那个价 == 当日最低条目的 `extparams.lowPrice` == 详情页 `vendors[*].price`，且**同一详情响应带上游自己的 `fuelTax =「以下价格不含机建燃油」`**、`constructionFee` 为空、`fjj` 零命中 ⇒ 那个数就是票面价；结论见 `docs/qunar-lowprice-price-basis.md`） | **false**（`route_min` **恒不可比** —— 因粒度） | `lowest` | 去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高 |
| `qunar_list` | 去哪儿列表 | `flight_detail` | `tax_excluded` | **true**（明细级 + 口径已确证） | `list` | 来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低 |
| `fliggy_domestic` | 飞猪国内 | `flight_detail` | `tax_excluded` | **true**（明细级 + 口径已确证） | `list` | 飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减 |
| `fliggy_intl_calendar` | 飞猪国际日历 | `route_min` | `tax_included` | **false** | `calendar` | 日期粒度最低价，无起降时刻，仅供国际线日期级比价 |
| `fliggy_intl_detail` | 飞猪国际明细 | `flight_detail` | `tax_included` | **true** | `list` | 国际线明细级报价（fixture 回放口径） |

**可比性判据（唯一公式，yaml 与 Go 侧共用一份）**：

```
comparable = (kind == flight_detail && priceBasis != tax_unknown)
```

**枚举固定三值**（不得出现第四种写法）：`kind ∈ {flight_detail, route_min, unknown}`（`unknown` 出现即视为 bug）；`priceBasis ∈ {tax_included, tax_excluded, tax_unknown}`（判不出来填 `tax_unknown`，**不用 `tax_excluded` 兜底**）。

> ⚠️ `fliggy_intl_detail` 是 **experimental**，**不做跨渠道结论**（F-6 / SP-17）；其 `note` 里的「fixture 回放口径」**不得**被改写成「实时价」。

---

## 4. `internal/suggest` 现状（**第一批已收口**）

### 4.1 状态

**第一批已入库并通过验收**（实现 `7e499ef` + 守门位 `c500ec7`；PM 干净 clone 复验 `internal/suggest` **59 PASS / 0 FAIL**，全量 **264 顶层 PASS / 0 FAIL**）。§1 的 `internal/suggest` 一节就是**当前的导出符号事实** —— `Option` / `Delta` / `Cost` / `LegMetrics` / `OptionPrice` / `PricedOption` / `DayQuote` / `DateWindowResult` / `MeasureLegs` / `PriceOption` / `Judge` / `GenerateCandidates` / `NewPriceIndex` / `WindowDates` / `PickCheapestDates` / `AnchorWindow` / `PriceIndex.Entries` 等**均已导出**（旧版「仍缺 21 个符号」的清单已作废）。

### 4.2 三个阻断项已修（`7e499ef`）

| # | 阻断项 | 现在的行为 | 守门位 |
|---|---|---|---|
| ① | `GenerateCandidates` 产出的候选 100% `meetsConstraints=false` | `DurationKnown` 由**取价结果**推导，不沿用调用方 flag | `internal/suggest/ac8_candidates_l0_test.go`（`c500ec7`） |
| ② | add_transfer 候选把 `DurationKnown` 硬编码 false | 中转时长从索引条目的 `DurationMin` 差值推出并回填 `DurationKnown` | 同上 |
| ③ | `durationKnown=false` 时仍算时长差并写进 `Costs` | `durationKnown=false` 时**不产出时长代价**，`durationDeltaMin` 为 `nil`（`*int`） | 同上 |

### 4.3 对外字段名已对齐（`420999b` + 后续）

研发已按 PM 裁定把对外字段名与档位字段落成：

| 改动 | 内容 | 依据 |
|---|---|---|
| `Suggestion.DurationKnown bool`（`json:"durationKnown"`） | **新增**字段。档位判定的**唯一依据**；`false` 时 `DurationMin` 无意义（对外出 `null`） | PRD §5.5 拍板注、AC-8.14 |
| `Suggestion.NeedsUserConfirmation` 的 JSON tag | 由 `needsUserConfirmation` 改为 **`needsUserConfirm`**（Go 字段名保留） | PRD §5.3 / AC-8.9 / AC-8.13、规格 §5.2、SP-13 |
| `Suggestion.Costs []Cost` + `type Cost struct{ Kind, Detail string }` | **新增**代价说明列表 | SP-16、规格 §3.5 |
| `internal/mcpserver/types.go` | 同步上面对外字段名（`durationKnown` 与 `needsUserConfirm`） | 同上 |

> ✅ **「出参侧的完整形状」已由守门位钉住**（`internal/mcpserver/mcpserver_l2_durationnull_test.go`，`c500ec7`）：未知 ⇒ `segments[].durationMin` 出 `null` **不写 0**；**已知 0 保持 0**；对外 option 的 leg **不得**带 `durationMin`。
> ✅ **已由第三批落地**（`58e38ea` + `8620d4e`）：领域层 → `mcpserver` 的**逐字段映射**（PRD §4.5 / §4.6），实现见 `internal/mcpserver/mapping.go`（`mapQuote` / `mapLegs` / `mapComparedOption` / `mapSuggestedVariant` 等）；spec 见 `docs/handoff-batch3.md`（含九条实现层硬约束）。

### 4.4 符号清单里没有的东西（不在 `internal/suggest`）

> **第三批已收口**（`58e38ea` + `8620d4e`，均已在 `main`），下表状态按 `main` 现状更新；只剩最后一行为待落地项。

| 项 | 归属 | 状态 |
|---|---|---|
| `mcpserver` 聚合层：并发查渠道 → 汇总 → 排序 → 填 coverage → 翻译错误 | `internal/mcpserver` | ✅ 已落地（`internal/mcpserver/aggregate.go`：`aggregator` / `mergeOutcomes` / `normalizeChannelError` / `coverageDTO` / `verdict`） |
| `mcpserver` 出参映射：`suggest` 领域层 → 对外 DTO | `internal/mcpserver` | ✅ 已落地（`internal/mcpserver/mapping.go`） |
| 8 个工具壳接上真实实现（`multi_source` / `flight_details` / `airports` / `cheapest_dates` / `compare_options` / `suggest_variants` / `channel_health` / `reauth_channel`） | `internal/mcpserver` | ✅ 已落地（`internal/mcpserver/tools.go`：8 处 `mcp.AddTool`） |
| 整体超时 ⇒ 对外 `Timeout` | 聚合层 | ✅ 已落地（`58e38ea` + `8620d4e`）。**唯一产出点是聚合层，用自己的 ctx 状态**；触发条件是「工具级 15 秒墙钟耗尽**且未取得任何渠道结论**」。⚠️ 「四集合全空」**不再字面成立**：被整体预算掐断的渠道仍按渠道级失败进 `coverage.channelsFailed`（PRD §7.1 超时行 / v1.9 澄清） |
| `fliggy_domestic` 含税口径实测确证 | 真实上游 | ✅ **已销账（2026-12-12，owner 拍板「按建议落地」）**：判「**不含税**」⇒ 对外 `priceBasis = tax_excluded`、`taxConfirmed = true`、`comparable = false`（公式只认 `tax_included` ⇒ **确证 ≠ 可比**）；固定 note 逐字切到「飞猪为票面价口径，不含机建与燃油；跨渠道报价不参与最便宜结论」。判据与限制见 `docs/fliggy-price-basis.md`，一手证据见 `docs/handoff-fliggy-v2-price-basis-report.md` |

---

## 5. 生成方式与复核

- §1 由 `go doc -all ./internal/<包>` **逐包机械生成**（2026-12-06 起改为**原始输出**，任何人一条命令即可复现，不再经过二次加工）。复现方式：

  ```bash
  git archive a71f06a | tar -x -C /tmp/fm-inv && cd /tmp/fm-inv
  for pkg in $(find internal -type d -not -path '*/testdata*' | while read d; do
      ls "$d"/*.go >/dev/null 2>&1 && echo "$d"; done | sort); do
      echo "### \`$pkg\`"; echo
      go doc -all "./$pkg"
  done
  ```

  每包上方的「来源 commit」= 该包**非测试文件**的最近改动（`git log -1 --format=%h -- <pkg> ':!*_test.go'`）。

  > **2026-12-08 三次刷新**（item 23 收口批次）：对 `go list ./internal/...` 的**全部 18 个包**逐包重跑 `go doc -all ./internal/<包>`，与 §1 各节代码块做**字节级比对** ⇒ **17 节逐字节相同（重刷即无变化）、1 节有漂移**（`internal/price` —— `d6f68e0` 把 `qunar_list` 对外口径改成 `tax_excluded` 后，`BasisComparable` / `QunarListPriceBasisConfirmed` 的**包注释**随之改写；§1 该节已按 `go doc -all` 原始输出重刷）。**3 个小节的「来源 commit」行前移**：`mcpserver`（`ade1c7b` → `55b72a8`）、`price`（`35c68cd` → `d6f68e0`）、`qunarlist`（`5eeddd2` → `d6f68e0`）。**§1 小节数不变（18）**，与 `go list ./internal/...` 的包数一致（**无需增删小节**）。**基线指针 `55f62c1` → `55b72a8`**（§6.2 同步前移，§6.3 规则 3）。

  > **2026-12-08 四次刷新**（item 22 登录等待修复批次 `f39b276`）：`internal/cdp` 改了导出面（**新增导出常量 `PassportLoginURL`**）⇒ §1 该节代码块**已漂移**、本次按 `go doc -all ./internal/cdp` 原始输出重刷；该节「来源 commit」前移（`ade1c7b` → `f39b276`）⇒ **18/18 包逐字节一致**（复核**必须带 `./` 前缀**：裸路径 `internal/coverage` 会命中 **Go 标准库同名包**、不是本仓的包 —— 本仓 `internal/coverage` 一节**内容未变**）。**§1 小节数不变（18）**。**基线指针 `6fc9995` → `f39b276`**（§6.2 同步前移，§6.3 规则 3）。**PRD 侧同步 v1.15 澄清②**（落地页 + 失败判定口径，版本号不动）⇒ **规格与 `SKILL.md` 一字未动 ⇒ L4 golden 基准物未变 ⇒ 不复跑**。

  > **2026-12-09 五次刷新**（F6 销账批次 U1「建低价库口径回填落点」）：`internal/price` 改了导出面（**新增导出常量 `QunarLowpricePriceBasisDocPath` + 导出函数 `ExpectedQunarLowpricePriceBasis` / `QunarLowpricePriceBasisConfirmed`**，与 `qunar_list` 侧同形的回填判据）⇒ §1 该节代码块**已漂移**、本次按 `go doc -all ./internal/price` 原始输出重刷；**其余 17 节重刷后与既有内容逐字节相同**（即无漂移）⇒ **18/18 包逐字节一致**（复核仍**必须带 `./` 前缀**）。**§1 小节数不变（18）**，§5 自证表 `internal/price` 行同步：字节数 `16807` → **`18608`**、sha256 前 16 位 `9ad2e54f56b315ef` → **`2a6f0a971ddb6b40`**。⚠️ **基线指针暂不前移**：该笔 `internal/**` 改动**尚未提交**（当轮无 commit 授权）⇒ §1 各节「来源 commit」行与 §6.2 基线指针**仍指 `f39b276`**；提交落地后按 §6.3 规则 3 前移。⚠️ **本次刷新只动 §1 / §5，不涉及 L4 golden 基准**（基准取规格 v1.12 的 §3.1 / §3.3 / §6 / §7.1 / §8 五节，**不含 §1** ⇒ §1 的漂移不影响 L4 结论）。
  >
  > **2026-12-09 五次刷新收尾 + 指针前移**（F6 销账批次提交 `63e465d` 落地后）：U1 那次已把 §1 `internal/price` 一节按 `go doc -all ./internal/price` 原始输出重刷完成（字节数 `16807` → **`18608`**、sha256 前 16 位 `9ad2e54f56b315ef` → **`2a6f0a971ddb6b40`**）⇒ 本次**只做指针前移**、**代码块一字未重刷**（PM 独立复核 **18/18 包逐字节一致**、差异 0 行，复核**带 `./` 前缀**）。**§1 `internal/price` 一节「来源 commit」行前移**（`d6f68e0` → **`63e465d`**）；**其余 17 节「来源 commit」行不变**（实测 `git log -1 --format=%h -- <包> ':!*_test.go'`：只有 `internal/price` 这一笔在 `f39b276` 之后有非测试文件改动）。**§1 小节数不变（18）**。⇒ **§6.2 基线指针 `f39b276` → `63e465d`**（§6.3 规则 3：§1 基线前移 ⇒ 本节同步前移）；该 sha = **最近一笔改动 `internal/**` 的提交**（`git log -1 --format=%h -- internal/`），**已在 `main` 上**；`git log 63e465d..HEAD -- internal/` **为空**（该断言成立于 2026-12-09 五次刷新时点；**当前基线已前移至 `c42dac3`**，见 §6.3 六次刷新注记）。**§6.2「基线 commit sha」行的备注同步**（含该笔改了什么、字节数/sha 变化、`git log` 实测结果）。⚠️ **L4 侧**：规格与 `SKILL.md` **一字未动** ⇒ **L4 golden 基准物未变 ⇒ 不复跑**（§6.4 结论 35/0/1 仍有效）；**PRD 侧同步 v1.15 澄清③**（F6 重验实测结论回填，**版本号不动**）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。

  **逐字节自证（2026-12-09 实测）** —— 每一行的「§1 代码块字节数 / sha256」与「`go doc -all` 输出字节数 / sha256」**两侧完全相等**：

  | 包 | 字节数（两侧相同） | sha256（两侧相同，前 16 位） |
  |---|---|---|
  | `internal/apperr` | 12695 | `538c3bb6ac894807` |
  | `internal/cdp` | 4593 | `de82c124bc0b2d6b` |
  | `internal/channel` | 8403 | `09263eee6ba09644` |
  | `internal/channel/fliggy` | 14181 | `64529122f25fd246` |
  | `internal/channel/qunar` | 11488 | `d7fca3dfe69f90aa` |
  | `internal/channelid` | 1943 | `44c79d622d82b9b6` |
  | `internal/channelset` | 2126 | `5789c6480a4b2d0b` |
  | `internal/config` | 2923 | `3ac0e023efa71077` |
  | `internal/coverage` | 8897 | `cbf6ca115941724a` |
  | `internal/credential` | 11654 | `9a794cada04b0938` |
  | `internal/geo` | 3758 | `8ef39a4b81a74f46` |
  | `internal/httpx` | 6141 | `e74b9b53526cd535` |
  | `internal/mcpserver` | 30477 | `9a9a321ce5e081c1` |
  | `internal/price` | 21469 | `fda1b0b998885d9a` |
  | `internal/qunarlist` | 6145 | `c8add464c2592678` |
  | `internal/redact` | 3554 | `1ba4b7ae85a960f6` |
  | `internal/sidecar` | 5095 | `a3e9a3ce2245f028` |
  | `internal/suggest` | 20857 | `9f28f386219c7480` |

  **复核方式（只读，一条命令即可复现上面这张表）**：

  ```bash
  cd /Users/liyang129/code/flight-mcp
  # ① 包数（应为 18）
  go list ./internal/... | wc -l
  # ② 逐包字节级比对：把 §1 该节围栏内的行取出来，与 go doc 原始输出 cmp
  #    （§1 各节围栏行号可用下面这段 python 打印）
  python3 - <<'EOF'
  import re
  lines=open('docs/step1-symbol-inventory.md','rb').read().decode('utf-8').split('\n')
  i1=next(i for i,l in enumerate(lines) if l.startswith('## 1. '))
  i1e=next(i for i,l in enumerate(lines) if l.startswith('## 2. '))
  heads=[(i,re.match(r'^### `(.+)`\s*$',lines[i]).group(1)) for i in range(i1,i1e) if re.match(r'^### `(.+)`\s*$',lines[i])]
  for k,(i,pkg) in enumerate(heads):
      nxt=heads[k+1][0] if k+1<len(heads) else i1e
      seg=lines[i:nxt]; fences=[i+j for j,l in enumerate(seg) if l.strip()=='```']
      print("%s\t%d\t%d" % (pkg, fences[0]+1, fences[1]+1))
  EOF
  # ③ 对上表逐行：sed -n '<围栏内行号>' docs/step1-symbol-inventory.md > d.txt
  #    go doc -all ./internal/<包> > g.txt ; cmp d.txt g.txt ; shasum -a 256 d.txt g.txt
  ```

  > **口径说明（两套 sha 的差别）**：§1 各节「来源 commit」行用的是**「该包非测试文件的最近改动」**口径（§5 上文那条 `git log -1 --format=%h -- <包> ':!*_test.go'`）；若改成**含测试文件**的口径（`git log -1 --format=%h -- <包>`），**18 个包里只有 3 个取值不同** —— `internal/channel`（`c945c8e` vs `d6f68e0`）、`internal/coverage`（`f53e035` vs `ade1c7b`）、`internal/httpx`（`2068d53` vs `20244a3`）；**这 3 处差异全部只来自测试文件**（`d6f68e0` 改的是 `internal/channel/channel_l1_test.go`、`ade1c7b` 改的是 `internal/coverage/coverage_l2_test.go`、`20244a3` 改的是 `internal/httpx/httpx_l2_statusrows_test.go`）⇒ **导出符号本身的来源仍是「非测试文件」那一笔**。本文沿用既有口径（字段名与标签都写明「非测试文件」），**未改口径**。

  > **2026-12-07 补齐刷新**（item 23 第 1 期，来源 commit `1a74396`）：§1 **新增 `internal/sidecar` 与 `internal/qunarlist` 两节**⇒ 现共 **17 个包**；两节按同一生成方式给出 `go doc -all` **原始输出**，并额外附 **`grep -n` 实测的符号位置表**（逐符号 `文件:行号`）。**基线指针不变**（§1 与 §6.2 仍指 `a71f06a`）。
  > 本次刷新（基线 `a71f06a`）共 **15 个包**；相对上一版（基线 `c500ec7`，14 个包）**新增 `internal/channelset`**（渠道装配层，第三批 `58e38ea` 引入）。其余 14 个包的「来源 commit」全部前移，其中变动最大的是 `internal/mcpserver`（`2068d53` → `8620d4e`，聚合层 + 出参层 + 失败包络全部落地）与 `internal/channel`（`3ff6146` → `910dc7d`，新增 `Querier` / `PlaceQuerier` 两个能力接口）。
- §2 / §3 的表格内容**逐字取自** `internal/apperr` 与 `internal/price` 的包注释与 `bases` 表，**不是 PM 另写的口径**。
- **发现不一致请报 PM**，由 PM 决定改代码还是改文档——**不要在本文里改口径**。

---

## 6. L4 golden 基准（锁定，2026-12-06）

> **为什么写在本文档里**（PM 偏好此方案，而非另开 `docs/l4-golden-baseline.md`）：L4 golden 比对的基准（规格那五节）描述的正是**「§1 列出的工具对外字段」怎么被 skill 呈现**——符号清单与基准是同一条链的两端（符号清单＝工具返回什么，基准＝skill 应当怎么呈现）。把基准放进符号清单文档，测试侧做 L4 时**只开一份文件**就能同时拿到「工具返回什么」与「skill 应当说什么」；另开文件则必须两处对照，容易漏看基准是否已过期。**本节只锁基准指针，不复制基准正文**——正文永远以规格文件为准。

### 6.1 基准来源

| 项 | 值 |
|---|---|
| **基准文件** | `docs/spec/skill-flight-price-planner.md`（skill 规格） |
| **基准章节（仅这五节）** | **§3.1**（四段结构：段不可缺、顺序不可换）/ **§3.3**（固定映射表，`note` 列是逐字文案）/ **§6**（固定话术，逐字）/ **§7.1**（按 `errorType` 逐类执行的行为表）/ **§8**（两个示例的完整输出） |
| **不是基准** | `skills/flight-price-planner/SKILL.md` —— 它是**实现物**（L4 比对的**被测对象**），不是基准；实现物与基准不一致时**改实现物**，不动基准 |
| **第二来源（条件参与）** | PRD `docs/spec/prd-flight-mcp.md` —— **只在规格那五节直接引用 PRD 逐字文案时**，才把 PRD 当作该文案的**第二来源**参与三方对照（规格 / 实现物 / PRD）。规格没引 PRD 文案的地方，**PRD 不参与比对**；PRD 的判定口径**整体不参与**本项比对（口径权威始终是 PRD，但它不是 L4 的比对基准） |
| **当前基准物（2026-12-13，⏳ 待复跑）** | 基准 = **规格 v1.18 的那五节**（**自包含化批次**：清理 §3.3 / §6 / §7.1 内的上游指针 —— **只动「出处标注 / 注解层」**，用户可见输出层逐字零差异；**§3.1 与 §8 未动**）＋ 实现物 `skills/flight-price-planner/SKILL.md`（**已同步改**，与规格逐字节对平）＋ 条件性第二来源 PRD **v1.20**。⚠️ **基准物已变 ⇒ 按 §6.3 规则 4 需换基准复跑**（PM 另派独立 worker）。**本批次已自校验**（脚本固化在 `scripts/l4-golden-check.py`，`python3 -I scripts/l4-golden-check.py`，退出码 0 = 全通过）：五节字节级 diff 仍为 **4 空 1 差异**（§3.3 / §6 / §7.1 / §8 全空；§3.1 仅差 D-03 说明句）、§6「来源」列的「PRD §x.y 逐字」标记 **27/27 一致**、用户可见输出层（§3.3 `note` 列 5 条 / §6 话术正文 52 段 / §7.1 行为表 18 行 / §8 两个 golden 块）**逐字零差异** —— ⚠️ **但这不是 L4 复跑结论**，测试侧仍须独立跑一遍。 |
| **最近一次 L4 复跑（2026-12-08）** | 报告：`docs/l4-golden-report-v1.12-d19-fix.md`（**换基准复跑**：基准物 = D-19 订正后的规格 v1.12）⇒ **36 条判定 = 一致 35 / 不一致 0 / 未在 `SKILL.md` 找到对应 1（D-03，既有裁定不追）**；五节字节级 diff = **4 空 1 差异**（§3.3 / §6 / §7.1 / §8 全空；§3.1 仅差 D-03 说明句）；三方对正（PRD v1.15）**32/32 通过**；**用户可见输出层逐字零差异**。上一轮：`docs/l4-golden-report-v1.12-main-merge.md`（基准物为 D-19 修复前 ⇒ 34/1/1）。⚠️ **该结论对应的是旧基准物（规格 v1.12 + PRD v1.15），已被 2026-12-13 的自包含化批次换掉** ⇒ 复跑前**不得**引用它作当前基准的结论。 |

### 6.2 建立基准时的版本与 sha（2026-12-06 锁定）

| 项 | 值 | 来源（`grep -n` 实测，非凭印象） |
|---|---|---|
| PRD 版本号 | **v1.20** | `docs/spec/prd-flight-mcp.md:3` → `- 文档版本：**v1.20**`（⚠️ **原指针 v1.15 已过期 5 个版本**：PRD 自 v1.16 起推进到 v1.20 —— v1.16 飞猪国内税口径实测确证、v1.17 去哪儿低价库 `note` 逐字补税口径、v1.18 `comparable` 公式第二条件放宽、v1.19 加 Streamable HTTP 传输、v1.20 `limit` 默认 30 → 500；**本批次另加 v1.20 澄清 ①**：§3.2 字段语义表 `comparable` 一行的**事实订正**（口径自 v1.18 起未变、**版本号未动**）。2026-12-13 实测 `grep -n` 复核） |
| 规格版本号 | **v1.18** | `docs/spec/skill-flight-price-planner.md:3` → `- 文档版本：**v1.18**`（⚠️ **原指针 v1.12 已过期 5 个版本**：v1.13 飞猪国内 `note` 切换、v1.14 去哪儿低价库 `note` 切换、v1.15 `comparable` 公式变更、v1.16 `cheapest` 与 `cheapestAny` 指向同一条的呈现、v1.17 补「`limit` 怎么传」规则、**v1.18 = 本批次的自包含化**（清理基准五节内的上游指针 + 新增 §12「交付形态与自包含要求」）） |
| **基线 commit sha** | **`3b3d501`** | = §1 **代码快照基线**（`internal/**` 对齐到哪一笔）：**最近一笔改动 `internal/**` 的提交**（`git log -1 --format=%h -- internal/` 实测；该笔 = **`3b3d501`**（**F6 销账批次**：去哪儿低价库含税口径**判「不含税」**、对外 `priceBasis` 由 `tax_included` 改为 `tax_excluded`；`internal/price` 新增导出常量 `QunarLowpricePriceBasisDocPath` + 导出函数 `ExpectedQunarLowpricePriceBasis` / `QunarLowpricePriceBasisConfirmed` ⇒ **§1 `internal/price` 代码块已漂移、已按 `go doc -all ./internal/price` 原始输出重刷**），2026-12-09 由 `f39b276` 前移至此。⚠️ **该 sha 只表示「§1 代码快照基线」，不是「L4 golden 在哪一笔上跑的」**——L4 基准是**内容**（规格 v1.12 的 §3.1 / §3.3 / §6 / §7.1 / §8 五节 + 实现物 `SKILL.md`）。✅ **本次已把 §1 与当前 `internal/**` 对齐**：`internal/price` 一节按 `go doc -all` 原始输出重刷（**字节数 `16807` → `18608`**、sha256 前 16 位 `9ad2e54f56b315ef` → **`2a6f0a971ddb6b40`**），**18/18 包逐字节一致**（逐包字节数 + sha256 见 §5）；`git log c42dac3..HEAD -- internal/` **为空** ⇒ 自该笔起 `internal/**` 未再改动。✅ **该笔对应的刷新已完成**：§1 `internal/price` 一节的**代码块 + 「来源 commit」元数据**已一并刷新（见 §5 五次刷新注记）。⚠️ **本项刷新在 F6 批次提交 `63e465d` 之后进行**（`internal/**` 自 `f39b276` 起有 `63e465d` 一笔 ⇒ §1 快照内容 ≡ `63e465d` 的 `internal/**`）。**L4 只取五节、不取 §1 ⇒ §1 的漂移不影响 L4 结论**；且本批次**规格与 `SKILL.md` 一字未动 ⇒ L4 golden 基准物未变 ⇒ 不复跑**。 ⚠️ **2026-12-13 漂移登记（本批次实测）**：**该 sha 已不再是「最近一笔改动 `internal/**` 的提交」** —— `git log --oneline 3b3d501..HEAD -- internal/` 实测 **8 笔**（`10b955b` / `03da6c9` / `9a21f8f` / `6b42f4a` / `63875bf` / `77f11a0` / `82a80c7` / `a6ef005`）⇒ **§1 的 18 个包快照相对当前 `internal/**` 已漂移**（实测各包最近提交：仅 `internal/price` 与 `internal/suggest` 仍停在 `3b3d501`，其余 16 包均已前移）。**故本项指针【保持 `3b3d501`】** —— §1 快照的真实内容就是 `3b3d501` 时的 `internal/**`；**盲目前移到 `10b955b` 会谎称「§1 已与 `10b955b` 对齐」**。**前移基线的正确前置**：先按 §5 口径把 §1 的 18 个包代码块**逐包重刷**为当前 `internal/**` 状态并做 18/18 逐字节一致复核，再同步本项指针（**另派工**）。⚠️ **L4 只取五节、不取 §1 ⇒ 该漂移不影响 L4 结论。** |
| 规格文件自身 commit | `10b955b` | `git log -1 -- docs/spec/skill-flight-price-planner.md`（2026-12-13 实测；该笔承载 **v1.17**）⚠️ **本批次的规格改动（升 v1.18 + 新增 §12 + 清理基准五节内的上游指针）尚未提交** ⇒ 本指针仍是**改动前最后一笔已提交值**；**提交后须回填为本笔 sha** |
| PRD 文件自身 commit | `10b955b` | `git log -1 -- docs/spec/prd-flight-mcp.md`（2026-12-13 实测；该笔承载 **v1.20**）⚠️ **本批次的 PRD 改动（v1.20 澄清 ① = §3.2 `comparable` 字段行事实订正）尚未提交** ⇒ 本指针仍是**改动前最后一笔已提交值**；**提交后须回填为本笔 sha** |
| 实现物（被测对象）commit | `10b955b` | `git log -1 -- skills/flight-price-planner/SKILL.md`（2026-12-13 实测）⚠️ **本批次的实现物改动（自包含化：清理基准五节内的上游指针 + 附录 D 处置规则）尚未提交** ⇒ 本指针仍是**改动前最后一笔已提交值**；**提交后须回填为本笔 sha**（**实现物会继续变，不进基准**） |

> **变更记录**
> - **2026-12-06（建立）**：首次锁定。基准＝规格 v1.5 的 §3.1 / §3.3 / §6 / §7.1 / §8；PRD v1.9 作条件性第二来源；仓库基线 `a71f06a`。
> - **2026-12-07（基准指针前移）**：规格 v1.8 → **v1.9**（§6.4 补一行「凭证格式非法」逐字话术）、PRD 指针 v1.9 → **v1.11** ⇒ **L4 golden 基准换 v1.9**，已按 §6.3 规则 4 复跑（结论见 `docs/qunar-list-p2-fix-report.md`）。**§1 符号清单本轮未刷新**（独立派工）⇒ §1 相对当前 `internal/**` 已不完整；**L4 只取五节、不取 §1，故不影响本轮结论**。
> - **2026-12-07（§1 符号清单补齐）**：§1 符号清单补齐 `internal/sidecar` / `internal/qunarlist`；§6.2 指针不变。（本轮**只补两个新包**，既有小节逐字不动；`a71f06a` 之后其余导出符号变动——`internal/credential` 的 `DefaultTTL`、`internal/mcpserver` 的 `Reason` 字段——**不在本轮范围**，另派工补。）
> - **2026-12-07（§1 五个既有小节与当前 `internal/**` 对齐）**：§1 五个既有小节（`internal/channel` / `internal/channelid` / `internal/channelset` / `internal/credential` / `internal/mcpserver`）的代码块与「来源 commit」行**整体重刷为当前 `internal/**` 状态**（`credential` 补 `DefaultTTL` / `FileVersion`、`mcpserver` 补 `ChannelFailed.Reason`、三处注释文字同步）；**§6.2 指针不变**（基线仍为 `a71f06a`，PRD v1.11 / 规格 v1.9）。
> - **2026-12-07（PRD 指针前移）**：PRD v1.11 → **v1.12**（§3.7.2 第 6 步澄清「登录成功判据**按域**」：会话 cookie 必须域覆盖去哪儿域区，外域 passport cookie 不算会话）⇒ §6.2 的 PRD 版本号与来源行一并更新。**规格版本不动（仍 v1.9）** ⇒ **L4 golden 基准仍是规格 v1.9 的五节，本次不重跑**（PRD 不是基准文件，只是 §6.1 说的**条件性第二来源**；本次 PRD 改动**不涉及**规格那五节引用的 PRD 逐字文案 —— §3.7.3 的四类失败文案一字未动）。**§1 符号清单本轮未刷新**（`internal/credential` 新增了域判定导出符号 `DomainCoversHost` / `DomainInScope` / `QunarRootDomain`，§1 相对当前实现已不完整；**L4 只取五节、不取 §1，故不影响本轮结论**）。
> - **2026-12-07（覆盖缺口说明对齐批次：基准指针前移）**：规格 v1.9 → **v1.10**（§6.2「渠道覆盖缺口」模板去掉 `{渠道名}` 与「不覆盖」之间的空格 —— 原模板填出来带空格、与 §8.1 golden 块**自相矛盾**；§7.1 表下注补一段 `coverage` 取值口径）、PRD 指针 v1.12 → **v1.13**（§3.4 偏差表与处理列统一到「大兴/浦东/天府」、`coverage.note` 取值规则写死、追认 `data.notes[]` 双写、§7.1「渠道正常但无报价」行 coverage 列写明读法、新增 AC-5.11）⇒ §6.2 的版本号与来源行一并更新。**⇒ L4 golden 基准换规格 v1.10 的五节（§3.1 / §3.3 / §6 / §7.1 / §8）**，**§6 与 §7.1 落在基准五节内 ⇒ 按 §6.3 规则 4 需复跑**（PM 另派独立 worker；本次只交改动 + 逐字对平 + 受影响条目清单）。**§1 符号清单本轮未刷新** ⇒ §6.2 的**基线 commit sha 仍为 `a71f06a`**（**L4 只取五节、不取 §1，不影响 L4 结论**）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。
> - **2026-12-07（登录成功判据换锚批次：基准指针前移）**：规格 v1.10 → **v1.11**（§6.4 表的 `login_state_missing` 逐字跟着 PRD 改：括号里由「缺 JSESSIONID」改成「**缺登录态标志**」）、PRD 指针 v1.13 → **v1.14**（§3.7.2 第 6 步成功判据**换锚**：从「域合格的 `JSESSIONID` 且（曾观测到登录页 或 域合格的 `_gc_*`）」换成「`.qunar.com` 上那 8 条**登录态标志** cookie 齐备且域覆盖列表页 host」；§3.7.3 / §7.1 / §4.0 错误语义表 / §4.8 AC 表同步）⇒ §6.2 的版本号与来源行一并更新。**⇒ L4 golden 基准换规格 v1.11 的五节（§3.1 / §3.3 / §6 / §7.1 / §8）**，**§6（§6.4 落在 §6 内）落在基准五节内 ⇒ 按 §6.3 规则 4 需复跑**（PM 另派独立 worker；本次只交改动 + 逐字对平 + 受影响条目清单）。**§1 符号清单本轮未刷新**（`internal/credential` 新增 `QunarLoginStateCookieNames` / `HasQunarLoginState`，`internal/cdp` 的 `loginSucceeded` 换成单参签名）⇒ §6.2 的**基线 commit sha 仍为 `a71f06a`**（**L4 只取五节、不取 §1，不影响 L4 结论**）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。
> - **2026-12-07（§1 二次刷新：18 包逐字节一致 + 基线指针前移）**：§1 重刷 4 个漂移小节（`internal/apperr` / `internal/credential` / `internal/price` / `internal/qunarlist`）、**补建 `internal/cdp` 一节**（§1 此前 17 节 → 现 **18 节** = 仓库 `go list ./internal/...` 的 18 个包）、全部小节「来源 commit」行按 §5 口径（`:!*_test.go`）前移；PM 独立复核 **18/18 包逐字节 diff = 0 行**（worker 提交 `03226aa`，父 `55f62c1`）⇒ **§6.2 基线 sha `a71f06a` → `55f62c1`**（§6.3 规则 3：§1 基线前移 ⇒ 本节同步前移）。**规格 v1.11 / PRD v1.14 均未动 ⇒ L4 golden 基准物未变 ⇒ 不重跑**（结论 35/0/1 仍有效）。
> - **2026-12-07（`qunar_list` 税口径实测确证批次：基准指针前移）**：规格 v1.11 → **v1.12**（§3.3 固定映射表 `qunar_list` 行的 `note` 列随 PRD v1.15 逐字切换：「口径待实测确证」→「票面价不含机建与燃油」；`comparable` 仍 `false`，其余一律未动）、PRD 指针 v1.14 → **v1.15**（`qunar_list` 的 `priceBasis` 由 `tax_unknown` 实测确证为 `tax_excluded`）⇒ §6.2 的版本号与来源行一并更新，**§3 的「渠道 → kind / priceBasis / comparable 对照表」`qunar_list` 行同步**（`tax_excluded` + 新 `note`）。**⇒ L4 golden 基准换规格 v1.12 的五节（§3.1 / §3.3 / §6 / §7.1 / §8）**，**§3.3 落在基准五节内 ⇒ 按 §6.3 规则 4 需复跑**（PM 另派独立 worker；本次只交改动 + 逐字对平 + 受影响条目清单 D-06）。**§1 符号清单本轮未刷新**（`internal/price/basis.go` 改了 ⇒ §1 的 `internal/price` 小节已漂移，sha 须在 §1 刷新后前移；**L4 只取五节、不取 §1，不影响 L4 结论**）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针与 AC-2.9 / AC-2.11 期望值。
> - **2026-12-08（item 23 收口批次：§1 三次刷新 + §6.2 基线指针前移）**：**§1 对 `go list ./internal/...` 的全部 18 个包逐包重跑 `go doc -all`**，与各节代码块**字节级比对** ⇒ **17 节逐字节相同、1 节漂移**（`internal/price` —— `d6f68e0` 的 `tax_excluded` 口径那笔改了包注释），该节已重刷；**3 个小节的「来源 commit」行前移**（`mcpserver` → `55b72a8`、`price` → `d6f68e0`、`qunarlist` → `d6f68e0`）；**§1 小节数仍 18**，与 `go list` 包数一致。⇒ **§6.2 基线 sha `55f62c1` → `55b72a8`**（§6.3 规则 3：§1 基线前移 ⇒ 本节同步前移）；该 sha = **最近一笔改动 `internal/**` 的提交**（`git log -1 --format=%h -- internal/`），**已在 `main` 上**；`git log 55b72a8..HEAD -- internal/` **为空**。**L4 侧**：规格 v1.12 的 §6.4 两格「来源」列做了**事实订正**（`browser_unavailable` / `login_state_missing` 改标「PRD §3.7.3 逐字」，提交 `fe330b7`，**版本号仍 v1.12**）⇒ **基准物已变 ⇒ 已换基准复跑**，报告 `docs/l4-golden-report-v1.12-d19-fix.md`，结论 **36 条 = 一致 35 / 不一致 0 / 未找到 1（D-03 不追）**、五节字节级 diff **4 空 1 差异**、三方对正 **32/32**、**用户可见输出层逐字零差异**（上一轮 `docs/l4-golden-report-v1.12-main-merge.md` 为 34/1/1，红项 D-19 已收口）。**PRD 仍 v1.15、规格仍 v1.12**（本批只动那 2 格的「来源」列，话术正文与判定语义一字未动）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。
> - **2026-12-09（六次刷新：§6.2 基线指针前移 `63e465d` → `c42dac3`；§1 代码块与 §5 指纹**均不变**）**：**F6 销账批次**（去哪儿低价库含税口径**判「不含税」**、对外 `priceBasis` 由 `tax_included` 改为 `tax_excluded`）改了 `internal/price/basis.go` 里 `qunar_lowprice` 的**常量取值**。
>   ⚠️ **本笔只改「取值」、不改「导出面」** ⇒ §1 `internal/price` 一节的 `go doc -all` **原始输出逐字节不变**
>   （`go doc` 对常量只印**类型**、不印**取值**）⇒ **该节代码块无需重刷**；
>   §5 自证表的 **`internal/price` 指纹仍是 18608 字节 / `2a6f0a971ddb6b40`**（实测复核：`go doc -all ./internal/price` 输出 18608 字节、sha256 前 16 位 `2a6f0a971ddb6b40` ⇒ 与围栏内容**两侧相等**）。
>   ⇒ **唯一需前移的是指针**：`internal/price` 一节「来源 commit」（`63e465d` → **`c42dac3`**）+ §6.2 基线指针（`63e465d` → **`c42dac3`**）；**其余 17 节「来源 commit」行不变**（实测 `git log -1 --format=%h -- <包> ':!*_test.go'`：只有 `internal/price` 在 `63e465d` 之后有非测试文件改动）。**§1 小节数仍 18**、**18/18 包逐字节一致**（DRIFT=0）。
>   ⚠️ **L4 侧**：规格与 `SKILL.md` **一字未动** ⇒ **L4 golden 基准物未变 ⇒ 不复跑**。
> - **2026-12-09（五次刷新：§1 `internal/price` 重刷 + §6.2 基线指针前移 `f39b276` → `63e465d`）**：**F6 销账批次**（去哪儿低价库含税口径重验 ⇒ 落在「无法确证」分支、**对外取值零变化**）改了 `internal/price` 的**导出面**（新增导出常量 `QunarLowpricePriceBasisDocPath` + 导出函数 `ExpectedQunarLowpricePriceBasis` / `QunarLowpricePriceBasisConfirmed`）⇒ §1 该节代码块**已漂移**、U1 已按 `go doc -all ./internal/price` 原始输出重刷（字节数 `16807` → **`18608`**、sha256 前 16 位 `9ad2e54f56b315ef` → **`2a6f0a971ddb6b40`**）；**其余 17 节重刷后与既有内容逐字节相同**（即无漂移）⇒ PM 独立复核 **18/18 包逐字节一致**（复核**必须带 `./` 前缀**：裸路径 `internal/coverage` 会命中 **Go 标准库同名包**）。§1 `internal/price` 一节「来源 commit」前移（`d6f68e0` → **`63e465d`**）、**其余 17 节不变**（实测 `git log -1 --format=%h -- <包> ':!*_test.go'`：只有 `internal/price` 在 `f39b276` 之后有非测试文件改动）。**§1 小节数仍 18**。⇒ **§6.2 基线指针 `f39b276` → `63e465d`**（§6.3 规则 3）；该 sha = **最近一笔改动 `internal/**` 的提交**（`git log -1 --format=%h -- internal/`），**已在 `main` 上**；`git log 63e465d..HEAD -- internal/` **为空**（该断言成立于五次刷新时点；**当前基线已前移至 `c42dac3`**，见上一条六次刷新注记）。**L4 侧**：规格与 `SKILL.md` **一字未动** ⇒ **L4 golden 基准物未变 ⇒ 不复跑**（§6.4 结论 35/0/1 仍有效）；**PRD 侧同步 v1.15 澄清③**（F6 重验实测结论回填，**版本号不动**）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。
> - **2026-12-08（四次刷新：§1 `internal/cdp` 重刷 + 基线指针前移 `6fc9995` → `f39b276`）**：`f39b276`（item 22 登录等待修复批次）改了 `internal/cdp` 并**新增导出常量 `PassportLoginURL`** ⇒ §1 该节代码块**已漂移**、本次按 `go doc -all ./internal/cdp` 原始输出重刷；该节「来源 commit」前移（`ade1c7b` → `f39b276`）⇒ **18/18 包逐字节一致**；§6.2 基线指针 `6fc9995` → **`f39b276`**（§6.3 规则 3）；**PRD 侧同步 v1.15 澄清②**（落地页改 passport + 「登录页走完了」要有证据，**版本号不动**）⇒ **规格与 `SKILL.md` 一字未动 ⇒ L4 golden 基准物未变 ⇒ 不复跑**（结论 35/0/1 仍有效）。
> - **2026-12-08（基线指针前移 `55b72a8` → `6fc9995`）**：`6fc9995` 改了 `internal/cdp/cdp.go` ⇒ 按 §6.2「基线 commit sha = 最近一笔改动 `internal/**` 的提交」的定义，本行前移；**该笔只新增未导出函数（`landingHost` / `samePage` / `pagePath` / `onLandingSite` / `hostOf`）⇒ §1 的 18 节代码块逐字节未漂移**（测试侧在 `52e0ba4` 干净检出上独立复核 = **18/18 SAME**）；**待下一批 worker 交工后**（它会新增导出常量 `PassportLoginURL` ⇒ §1 `internal/cdp` 节届时真漂移）**本行 + §1 `internal/cdp` 一节一并刷新**。

> - **2026-12-13（自包含化批次：§6.1 基准物换 v1.18 + §6.2 指针纠偏）**：**skill 包要分发到其他机器独立运行** ⇒ `SKILL.md` 里写着的「仓库内文件路径 + 上游文档版本号 + 内部用例号」在分发后**全部失效** ⇒ 本批次清理。① **规格 v1.12 → v1.18**（**内容变更 ⇒ 版本号必升**）：清理 §3.3 表下注 / §6.1 禁止行括注 / §6.3 模板句注 / §7.1 表下注 内的上游指针（**只动「出处标注 / 注解层」**，用户可见输出层一字未动），并**新增 §12「skill 包的交付形态与自包含要求」**（规定口径与话术必须**内联进 `SKILL.md`**、包内交叉引用一律用本文件节号、**不得**外链仓库内文件 / 上游版本号 / commit sha / 用例号；并登记本文件与实现物之间「有意存在的散文差异」）。② **PRD 仍 v1.20**（**加 v1.20 澄清 ①**，**不动版本号**）：§3.2 **字段语义表**里 `comparable` 一行的公式订正为 v1.18 的新公式 `(kind == "flight_detail" && priceBasis != "tax_unknown")` —— v1.18 的落点清单已改同节的**各渠道固定值表**却**漏了这一行** ⇒ **同一节两张表自相矛盾**（照旧公式读，`fliggy_domestic` / `qunar_list` 应为 `false`，与固定值表的 `true` 冲突）；**口径本身自 v1.18 起未变**，故按 v1.9「只更正一处笔误、口径未变」的惯例**不动版本号**。③ **§6.2 指针纠偏**：PRD 版本号 `v1.15` → **`v1.20`**、规格版本号 `v1.12` → **`v1.18`**（**原指针各过期 5 个版本**，此前从未随版本推进同步）；三个「自身 commit」指针 `fe330b7` / `e7dc93b` / `55b72a8` → **`10b955b`**（⚠️ **待本次提交后回填为本笔 sha** —— 本批次改动**尚未提交**）。④ **基线 commit sha 保持 `3b3d501` 不动**（§6.3 规则 3 的正确处置）：`internal/**` 自 `3b3d501` 起已漂移 **8 笔**（实测 18 包中 **16 包**的最近提交已前移，仅 `internal/price` 与 `internal/suggest` 仍停在 `3b3d501`）⇒ **§1 的 18 个包快照已相对当前 `internal/**` 漂移**；**盲目前移到 `10b955b` 会谎称「§1 已与 `10b955b` 对齐」** ⇒ 正确前置是**先把 §1 逐包重刷**（**另派工**）再前移指针。⚠️ **L4 只取五节、不取 §1 ⇒ 该漂移不影响 L4 结论。**⑤ **§6.1 的「当前基准物」换为规格 v1.18 + 实现物已同步改 + 条件性第二来源 PRD v1.20**，并标注「⏳ 待复跑」；**2026-12-08 那份复跑报告对应的是旧基准物（规格 v1.12 + PRD v1.15），已被本批次换掉** ⇒ 复跑前不得引用它作当前基准的结论。⑥ **本批次已自校验**（**判定脚本固化进仓库**：`scripts/l4-golden-check.py`，`python3 -I scripts/l4-golden-check.py`，退出码 0 = 全通过 —— 此前该脚本一直是 `/tmp` 临时件、已丢过两次，见 [[flight-mcp-l4-golden-method]]）：五节字节级 diff = **4 空 1 差异**（§3.3 / §6 / §7.1 / §8 全空；§3.1 仅差 D-03 说明句）、§6「来源」列的「PRD §x.y 逐字」标记 **27/27 一致**、用户可见输出层（§3.3 `note` 列 5 条 / §6 话术正文 52 段 / §7.1 行为表 18 行 / §8 两个 golden 块）**逐字零差异**、实现物全文件残留扫描（仓库路径 / 版本号 / commit / 用例号）**0 处**、R-1..R-10 阈值表与五渠道固定值与 PRD **逐字节一致**。⇒ **⇒ L4 golden 基准换规格 v1.18 的五节**，**§3.3 / §6 / §7.1 落在基准五节内 ⇒ 按 §6.3 规则 4 需复跑**（PM 另派独立 worker；本次只交改动 + 逐字对平 + 受影响条目清单）。**预期结论不变**（4 空 1 差异、用户可见层零差异、三方对正 32/32）。**用例集在仓库外**（测试侧维护）⇒ 由测试侧同步头部指针。

### 6.3 使用规则

1. **L4 比对只认这五节**：规格其余章节（§1 / §2 / §4 / §5 / §9 / §10 / §11）**不是**本次比对对象。
2. **PRD 的参与是有条件的**：见 §6.1 末行 —— 规格那五节里凡标「PRD 逐字」的文案，PRD 才作为第二来源参与三方对照。
3. **基准与符号清单同基线**：本项比的是「skill 呈现」；工具返回什么字段、签名是什么，以 **§1 + §2 + §3** 为准（基线同为 `55b72a8`）。§1 的基线若前移，**本节的基线须同步前移**并更新 §6.2 的 sha。**注（2026-12-07 PM 澄清）**：这里的「基线」指**代码快照基线**（§1 与当前 `internal/**` 对齐到哪一笔），**不等于「L4 golden 在哪一笔上跑的」**；L4 基准是**内容**（规格那五节 + 实现物 `SKILL.md`），**规格或 `SKILL.md` 一动才需按规则 4 重跑**（本轮二者均未动 ⇒ 不重跑）。
4. **基准变了怎么办**：PRD / 规格任一改版本号 ⇒ **§6.2 的版本号与 sha 一并更新**，并在 §6.2 的变更记录下**追加一行**；**不要**在没更新本文的情况下重跑 L4（否则结论指向旧基准）。
5. **发现不一致请报 PM**：由 PM 决定改实现物还是改基准——**不要在本文里改口径**（同 §5 末条）。
