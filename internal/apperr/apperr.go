// Package apperr 定义全服务统一的错误分类与错误载体。
//
// 本包是**唯一**的错误分类入口：对外的 errorType 一律由 KindCode 决定，
// 内部 kind 一律由 KindOf 决定，别处不写第二套映射。
//
// # 内部 kind → 对外 errorType → 落哪个集合（PM 2026-12-05 定案）
//
//	内部 kind            对外 errorType                     渠道级归属
//	auth_required        CredentialRequired（诊断用）        channelsSkipped（reason=no_credential）
//	credential_invalid   CredentialExpired                  channelsFailed（不重试）
//	risk_control         ChallengeRequired                  channelsFailed（不重试）
//	network              ChannelUnavailable（整体超时→Timeout） channelsFailed（可退避重试）
//	http_status          ChannelUnavailable（429→RateLimited）channelsFailed（429 不重试）
//	parse                ChannelUnavailable                  channelsFailed（结构变更，不重试）
//	upstream             ChannelUnavailable                  channelsFailed（不重试）
//	no_data              NoData（不是错误）                   不进失败集合 → dataEmpty=true
//	invalid_input        InvalidArgument                     整体 ok=false
//	not_found            NotFound                            整体 ok=false
//	login_required       LoginRequired                       channelsFailed
//	internal             Internal                            兜底
//
// 内部 kind **只活在 Go 侧**：响应里 errorType 字段只能是上表右列的 PRD §4.0 枚举值，
// 内部 kind 字符串绝不出现在 errorType 字段里（TC-AC4-11）。
//
// # 分类优先级（风控优先，顺序不可调换）
//
//  1. risk_control        HTML 验证页 / HTTP 403 / 滑块 / code=7 / bstatus.code=10004 / challenge
//  2. credential_invalid  code=8 或登录页 HTML；凭证过期但上游没给明确信号时也归此类
//  3. upstream            code=-1 / bstatus.code=1999（签名校验失败）、bstatus.code=-50（上游参数校验失败）
//  4. parse               上游响应结构变了（解析不出结构）
//  5. http_status         HTTP 状态码异常（429 单独给 RateLimited）
//  6. network             sidecar 未就绪 / 超时 / 网络不可达
//
// 重试策略：4xx、429、限流、人机验证一律不重试；只有 5xx、网络错误、超时可退避重试（恰好 2 次）。
//
// 上游同时给出风控信号与失效信号时**风控优先**（本包的分类顺序即体现这一点）。
// PRD §4.0 的 errorType 枚举里没有 auth_required 这个值，不要自造。
//
// 本包是叶子包：不允许 import 其他 internal 包，避免包间循环依赖。
package apperr

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// 哨兵错误：分类用，errors.Is 可判。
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

// 兼容既有文档与用例里的旧命名：与上面的哨兵是同一个值，errors.Is 行为一致。
var (
	ErrCredentialInvalid    = ErrAuthRequired
	ErrHumanChallenge       = ErrRiskControl
	ErrSignatureInvalid     = ErrSignatureFailed
	ErrUpstreamUnavailable  = ErrChannelUnavailable
	ErrUpstreamParamInvalid = ErrUpstreamParamError
	ErrEmptyResult          = ErrNoData
)

// 内部 kind：Go 侧的内部分类（PM 2026-12-05 定案）。
//
// 这些字符串是**内部**的：它们只出现在 Go 侧与诊断用的 class 字段里，
// 绝不出现在响应的 errorType 字段（TC-AC4-11）。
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

// 对外 errorType 里**不由 KindCode 产生**的那一个值：「实际尝试的渠道非空且全部失败」
// 时由聚合层翻译出来的整体级 errorType（PRD §4.0 的 `AllChannelsUnavailable` 行、
// §7.1 的「全部渠道失败」行）。
//
// 它**不是**渠道级失败、也不是内部 kind：渠道级失败各自有自己的 errorType
// （`ChannelUnavailable` / `RateLimited` / `ChallengeRequired` / `CredentialExpired`），
// 一律由 KindCode 决定；「全部渠道失败」是**整体级**判定，所以单独给一个具名常量，
// 免得聚合层到处硬写字面量。
const ErrorTypeAllChannelsUnavailable = "AllChannelsUnavailable"

// 分类（class）：渠道级失败的原因说明，取值与内部 kind 同一套词表。
//
// class 是**诊断字段**，不是 errorType：对外的 errorType 一律走 KindCode。
// PRD §7.1 里提到的细分（如签名校验失败）体现在 class 与错误文案上，
// 不另造 errorType 值。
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

// 用户可见的处置动作。
const (
	ActionNone         = "none"
	ActionReauth       = "reauth"
	ActionManualVerify = "manual_verify"
	ActionRetryLater   = "retry_later"
	ActionFixInput     = "fix_input"
)

// Error 是带分类与上下文的业务错误。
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

// New 构造一个分类错误。
func New(sentinel error, class, channel, op, message string) *Error {
	return &Error{Sentinel: sentinel, Class: class, Channel: channel, Op: op, Message: message}
}

// WithCause 挂上底层错误。
func (e *Error) WithCause(err error) *Error {
	e.Cause = err
	return e
}

// WithAction 设置建议的用户动作。
func (e *Error) WithAction(action string) *Error {
	e.Action = action
	return e
}

// WithRetryAfter 设置建议等待时长。
func (e *Error) WithRetryAfter(d time.Duration) *Error {
	e.RetryAfter = d
	return e
}

func (e *Error) Error() string {
	parts := make([]string, 0, 5)
	if e.Channel != "" {
		parts = append(parts, "channel="+e.Channel)
	}
	if e.Op != "" {
		parts = append(parts, "op="+e.Op)
	}
	if e.Class != "" {
		parts = append(parts, "class="+e.Class)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	if e.Cause != nil {
		parts = append(parts, "cause="+e.Cause.Error())
	}
	return strings.Join(parts, " ")
}

// Unwrap 同时暴露分类哨兵与底层错误，使 errors.Is 对两者都成立。
func (e *Error) Unwrap() []error {
	out := make([]error, 0, 2)
	if e.Sentinel != nil {
		out = append(out, e.Sentinel)
	}
	if e.Cause != nil {
		out = append(out, e.Cause)
	}
	return out
}

// KindCode 把错误映射成 PRD §4.0 的 errorType 枚举值。
//
// 注意：风控类里 HTTP 429 与令牌桶限流映射成 RateLimited（PRD 要求给出 retryAfterSec），
// 其余风控信号映射成 ChallengeRequired；两者的 class 都是 risk_control。
func KindCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInvalidInput):
		return "InvalidArgument"
	case errors.Is(err, ErrNotFound):
		return "NotFound"
	case errors.Is(err, ErrNoCredential):
		return "CredentialRequired"
	case errors.Is(err, ErrNoData):
		return "NoData"
	case errors.Is(err, ErrRateLimited):
		return "RateLimited"
	case errors.Is(err, ErrRiskControl):
		return "ChallengeRequired"
	case errors.Is(err, ErrAuthRequired):
		return "CredentialExpired"
	case errors.Is(err, ErrLoginRequired):
		return "LoginRequired"
	case errors.Is(err, ErrSignatureFailed):
		// PRD §3.6.4：code=-1 / bstatus.code=1999 → ChannelUnavailable（内部细分 signature_failed）。
		return "ChannelUnavailable"
	case errors.Is(err, ErrUpstreamParamError):
		// PRD §3.6.4：bstatus.code=-50 → ChannelUnavailable（内部细分 upstream_param_error）。
		return "ChannelUnavailable"
	case errors.Is(err, ErrChannelUnavailable):
		return "ChannelUnavailable"
	case errors.Is(err, ErrTimeout):
		return "Timeout"
	case errors.Is(err, ErrUpstreamChanged):
		// PM 2026-12-05 定案：上游结构变更（parse）属渠道级失败 → ChannelUnavailable，
		// 不是兜底的 Internal；它进 channelsFailed，且不得被记成「无数据」。
		return "ChannelUnavailable"
	case errors.Is(err, ErrLoginAbandoned):
		return "login_abandoned"
	case errors.Is(err, ErrLoginStateMissing):
		return "login_state_missing"
	case errors.Is(err, ErrBrowserUnavailable):
		return "browser_unavailable"
	case errors.Is(err, ErrCredentialStoreUnwritable):
		return "credential_store_unwritable"
	default:
		return "Internal"
	}
}

// ClassOf 取出错误的分类字符串（诊断用，不是对外 errorType）。
//
// 取值与内部 kind 同一套词表：调用方拿到的 class 可以直接对应本包文档里的
// 「内部 kind → 对外 errorType」表。ErrUpstreamChanged 归 parse、
// ErrChannelUnavailable 归 network、ErrRateLimited 归 http_status、
// ErrTimeout 归 timeout（**整体级**，与渠道级超时的 network 分开）。
func ClassOf(err error) string {
	return KindOf(err)
}

// KindOf 取出错误的内部 kind。
//
// 优先看构造错误时写死的 class（httpx 已经能区分 network / http_status /
// parse / upstream 这几类），否则按哨兵推导。
//
// kind 只活在 Go 侧与诊断字段里，绝不出现在响应的 errorType 字段（TC-AC4-11）。
func KindOf(err error) string {
	var e *Error
	if errors.As(err, &e) && e.Class != "" {
		switch e.Class {
		case ClassAuthRequired, ClassCredentialInvalid, ClassRiskControl, ClassNetwork,
			ClassTimeout, ClassHTTPStatus, ClassParse, ClassUpstream, ClassNoData,
			ClassInvalidInput, ClassNotFound, ClassLoginRequired, ClassInternal:
			return e.Class
		}
	}
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInvalidInput):
		return KindInvalidInput
	case errors.Is(err, ErrNotFound):
		return KindNotFound
	case errors.Is(err, ErrNoCredential):
		// 压根没有凭证（文件不存在）→ 内部 kind 是 auth_required，
		// 对外是 CredentialRequired（诊断用），渠道级只进 channelsSkipped。
		return KindAuthRequired
	case errors.Is(err, ErrNoData):
		return KindNoData
	case errors.Is(err, ErrRateLimited):
		return KindHTTPStatus
	case errors.Is(err, ErrRiskControl):
		return KindRiskControl
	case errors.Is(err, ErrAuthRequired):
		// 本地有凭证但上游会话失效（code=8 / 登录页 HTML）→ credential_invalid，
		// 对外是 CredentialExpired，渠道级进 channelsFailed。
		return KindCredentialInvalid
	case errors.Is(err, ErrLoginRequired),
		errors.Is(err, ErrLoginAbandoned),
		errors.Is(err, ErrLoginStateMissing),
		errors.Is(err, ErrBrowserUnavailable),
		errors.Is(err, ErrCredentialStoreUnwritable):
		return KindLoginRequired
	case errors.Is(err, ErrSignatureFailed), errors.Is(err, ErrUpstreamParamError):
		return KindUpstream
	case errors.Is(err, ErrUpstreamChanged):
		return KindParse
	case errors.Is(err, ErrChannelUnavailable):
		return KindNetwork
	case errors.Is(err, ErrTimeout):
		// 整体超时的内部 kind 单独一个值，不与渠道级超时的 network 混用
		//（李阳裁定 2026-12-05：对外分别是 Timeout 与 ChannelUnavailable，
		// 内部再同值就分不开了）。
		return KindTimeout
	default:
		return KindInternal
	}
}

// RetryAfterOf 取出建议等待时长。
func RetryAfterOf(err error) time.Duration {
	var e *Error
	if errors.As(err, &e) {
		return e.RetryAfter
	}
	return 0
}

// IsRetryable 判断错误是否允许退避重试：只有 5xx / 网络错误 / 超时可以。
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrNotFound),
		errors.Is(err, ErrNoCredential),
		errors.Is(err, ErrNoData),
		errors.Is(err, ErrRiskControl),
		errors.Is(err, ErrRateLimited),
		errors.Is(err, ErrAuthRequired),
		errors.Is(err, ErrLoginRequired),
		errors.Is(err, ErrSignatureFailed),
		errors.Is(err, ErrUpstreamParamError),
		errors.Is(err, ErrUpstreamChanged),
		errors.Is(err, ErrLoginAbandoned),
		errors.Is(err, ErrLoginStateMissing),
		errors.Is(err, ErrBrowserUnavailable),
		errors.Is(err, ErrCredentialStoreUnwritable),
		errors.Is(err, ErrTimeout):
		// 整体超时 = 工具级预算已经耗尽，再重试没有意义（边界清单第 26 行：重试「否」）。
		return false
	default:
		return true
	}
}

// UserMessage 把错误转成给用户看的一句话（不含凭证明文）。
func UserMessage(err error) string {
	var e *Error
	if errors.As(err, &e) && e.Message != "" {
		return e.Message
	}
	if err == nil {
		return ""
	}
	return fmt.Sprintf("渠道查询失败：%s", KindCode(err))
}
