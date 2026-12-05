// Package apperr 定义全服务统一的错误分类与错误载体。
//
// 分类优先级（owner 2026-12-05 定案，风控优先，顺序不可调换）：
//
//  1. risk_control          HTML 验证页 / HTTP 403 / HTTP 429 / 滑块 / code=7 / bstatus.code=10004 / challenge
//  2. auth_required         code=8 或登录页 HTML；凭证过期但上游没给明确信号时也归此类
//  3. signature_failed      code=-1 / bstatus.code=1999 —— 内部问题，不是「无价」，也不是「换 cookie」能解决
//  4. upstream_param_error  bstatus.code=-50（上游参数校验失败）
//  5. channel_unavailable   sidecar 未就绪 / 超时 / 网络不可达
//
// 重试策略：4xx、429、限流、人机验证一律不重试；只有 5xx、网络错误、超时可退避重试（恰好 2 次）。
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
	// ErrAuthRequired 需要登录或凭证已失效。
	ErrAuthRequired = errors.New("auth required")
	// ErrSignatureFailed 上游签名校验失败（内部问题）。
	ErrSignatureFailed = errors.New("signature failed")
	// ErrUpstreamParamError 上游参数校验失败（bstatus.code=-50）。
	ErrUpstreamParamError = errors.New("upstream param error")
	// ErrChannelUnavailable 渠道不可用（网络不可达 / 超时 / sidecar 未就绪）。
	ErrChannelUnavailable = errors.New("channel unavailable")

	// ErrTimeout 单次请求或整体流程超时。
	ErrTimeout = errors.New("timeout")
	// ErrUpstreamChanged 上游响应结构变了：能解析但关键字段缺失（禁止静默返回空）。
	ErrUpstreamChanged = errors.New("upstream changed")
	// ErrLoginAbandoned CDP 登录流程中用户放弃或超时。
	ErrLoginAbandoned = errors.New("login abandoned")
	// ErrLoginStateMissing 登录完成但没取到含 JSESSIONID 的 cookie。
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

// 分类（class）：owner 定案的五类 + 补充类，用于渠道级失败的原因说明。
const (
	ClassRiskControl        = "risk_control"
	ClassAuthRequired       = "auth_required"
	ClassSignatureFailed    = "signature_failed"
	ClassUpstreamParamError = "upstream_param_error"
	ClassChannelUnavailable = "channel_unavailable"
	ClassNoCredential       = "no_credential"
	ClassNoData             = "no_data"
	ClassInvalidInput       = "invalid_input"
	ClassNotFound           = "not_found"
	ClassInternal           = "internal"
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
	case errors.Is(err, ErrSignatureFailed):
		return "Internal"
	case errors.Is(err, ErrUpstreamParamError):
		return "Internal"
	case errors.Is(err, ErrChannelUnavailable):
		return "ChannelUnavailable"
	case errors.Is(err, ErrTimeout):
		return "Timeout"
	case errors.Is(err, ErrUpstreamChanged):
		return "Internal"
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

// ClassOf 取出错误的分类字符串；不是本包构造的错误一律归 internal。
func ClassOf(err error) string {
	var e *Error
	if errors.As(err, &e) && e.Class != "" {
		return e.Class
	}
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInvalidInput):
		return ClassInvalidInput
	case errors.Is(err, ErrNotFound):
		return ClassNotFound
	case errors.Is(err, ErrNoCredential):
		return ClassNoCredential
	case errors.Is(err, ErrNoData):
		return ClassNoData
	case errors.Is(err, ErrRateLimited), errors.Is(err, ErrRiskControl):
		return ClassRiskControl
	case errors.Is(err, ErrAuthRequired):
		return ClassAuthRequired
	case errors.Is(err, ErrSignatureFailed):
		return ClassSignatureFailed
	case errors.Is(err, ErrUpstreamParamError):
		return ClassUpstreamParamError
	case errors.Is(err, ErrChannelUnavailable):
		return ClassChannelUnavailable
	default:
		return ClassInternal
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
		errors.Is(err, ErrSignatureFailed),
		errors.Is(err, ErrUpstreamParamError),
		errors.Is(err, ErrUpstreamChanged),
		errors.Is(err, ErrLoginAbandoned),
		errors.Is(err, ErrLoginStateMissing),
		errors.Is(err, ErrBrowserUnavailable),
		errors.Is(err, ErrCredentialStoreUnwritable):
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
