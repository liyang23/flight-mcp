package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
)

// op 名（apperr.Error.Op）。httpx 不知道渠道，Channel 一律留空。
const (
	opDo      = "httpx.do"
	opRequest = "httpx.request"
	opJSON    = "httpx.json"
	opJSONP   = "httpx.jsonp"
)

const (
	// maxBodyBytes 是响应体上限，防止异常上游把内存打满。
	maxBodyBytes = 8 << 20
	// maxProbeBytes 是业务码探测的响应体上限（超过就不探测业务码）。
	maxProbeBytes = 4 << 20
	// htmlHeadBytes 是判定「是不是 HTML 页」时只看正文开头多少字节。
	htmlHeadBytes = 4096
)

// errBodyTooLarge 表示响应体超过上限（结构已无法解析）。
var errBodyTooLarge = errors.New("response body too large")

// 风控页关键词：命中即判定为风控拦截（小写匹配）。
var riskKeywords = []string{
	"安全验证", "访问验证", "人机验证", "请输入验证码", "验证码",
	"captcha", "滑块", "x5sec", "_____tmd_____", "punish",
	"challenge", "访问过于频繁", "异常流量",
}

// 登录页关键词：命中即判定为登录态缺失或失效（小写匹配）。
var authKeywords = []string{
	"请登录", "未登录", "登录后", "重新登录", "登录已过期", "登录失效",
	"会话已过期", "登录超时", "redirecttologin", "sign in", "log in",
}

// newErr 构造 httpx 层错误：channel 传空串，因为 httpx 不知道渠道。
func newErr(sentinel error, class, op, msg string) *apperr.Error {
	return apperr.New(sentinel, class, "", op, msg)
}

// classifyResponse 把已收到的响应分类成业务错误；返回 nil 表示正常响应。
//
// 分类优先级与 apperr 的定案一致：风控优先于登录态。
func classifyResponse(resp *Response) *apperr.Error {
	switch code := resp.StatusCode; {
	case code >= 500:
		e := newErr(apperr.ErrChannelUnavailable, apperr.ClassHTTPStatus, opDo,
			"上游返回 5xx（HTTP "+strconv.Itoa(code)+"），渠道暂时不可用")
		return e.WithAction(apperr.ActionRetryLater).WithRetryAfter(resp.RetryAfter)
	case code == http.StatusTooManyRequests:
		e := newErr(apperr.ErrRateLimited, apperr.ClassHTTPStatus, opDo, "上游限流（HTTP 429）")
		return e.WithAction(apperr.ActionRetryLater).WithRetryAfter(resp.RetryAfter)
	case code == http.StatusForbidden:
		e := newErr(apperr.ErrRiskControl, apperr.ClassRiskControl, opDo, "上游风控拦截（HTTP 403）")
		return e.WithAction(apperr.ActionManualVerify).WithRetryAfter(resp.RetryAfter)
	case code == http.StatusUnauthorized, code == http.StatusProxyAuthRequired:
		e := newErr(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, opDo,
			"上游要求登录（HTTP "+strconv.Itoa(code)+"）")
		return e.WithAction(apperr.ActionReauth)
	case code == http.StatusNotFound:
		return newErr(apperr.ErrUpstreamChanged, apperr.ClassParse, opDo,
			"上游接口不存在（HTTP 404），上游结构可能已变")
	case code >= 400:
		e := newErr(apperr.ErrUpstreamParamError, apperr.ClassHTTPStatus, opDo,
			"上游拒绝请求（HTTP "+strconv.Itoa(code)+"）")
		return e.WithAction(apperr.ActionFixInput)
	}
	// 2xx 也要看正文：上游会用 200 下发验证页或登录页。
	return detectBodySignal(resp.Body)
}

// detectBodySignal 从 2xx 正文里识别风控页、登录页与业务错误码。
func detectBodySignal(body []byte) *apperr.Error {
	if len(body) == 0 {
		return nil
	}
	head := body
	if len(head) > htmlHeadBytes {
		head = head[:htmlHeadBytes]
	}
	if looksLikeHTML(head) {
		lower := strings.ToLower(string(head))
		if containsAny(lower, riskKeywords) {
			return newErr(apperr.ErrRiskControl, apperr.ClassRiskControl, opDo,
				"上游返回人机验证页，已被风控拦截").WithAction(apperr.ActionManualVerify)
		}
		if containsAny(lower, authKeywords) {
			return newErr(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, opDo,
				"上游返回登录页，登录态可能已失效").WithAction(apperr.ActionReauth)
		}
		return nil
	}
	return detectBusinessCode(body)
}

// detectBusinessCode 识别正文里的业务错误码（PRD §3.6.4 判定表 + apperr 定案口径）。
//
// 只认 apperr 明确列出的码，避免把渠道自己的业务字段误判成错误。
// 上游同时给出风控信号与失效信号时**风控优先**。
//
// 归属关系（对外 errorType 一律由 apperr.KindCode 决定，本包不自造）：
//
//	code=7 / bstatus.code=10004 → ErrRiskControl（risk_control，ChallengeRequired）
//	code=8                     → ErrAuthRequired（credential_invalid，CredentialExpired）
//	code=-1 / bstatus.code=1999 → ErrSignatureFailed（upstream，ChannelUnavailable）
//	bstatus.code=-50           → ErrUpstreamParamError（upstream，ChannelUnavailable）
func detectBusinessCode(body []byte) *apperr.Error {
	if len(body) > maxProbeBytes {
		return nil
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil {
		return nil
	}
	var risk, auth, signature, param bool
	if raw, ok := top["code"]; ok {
		if code, ok := rawInt(raw); ok {
			switch code {
			case 7:
				risk = true
			case 8:
				auth = true
			case -1:
				signature = true
			}
		}
	}
	if raw, ok := top["bstatus"]; ok {
		var status map[string]json.RawMessage
		if json.Unmarshal(raw, &status) == nil {
			if code, ok := rawInt(status["code"]); ok {
				switch code {
				case 10004:
					risk = true
				case 1999:
					signature = true
				case -50:
					param = true
				}
			}
		}
	}
	switch {
	case risk:
		return newErr(apperr.ErrRiskControl, apperr.ClassRiskControl, opDo,
			"上游风控拦截（要求人机验证）").WithAction(apperr.ActionManualVerify)
	case auth:
		return newErr(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, opDo,
			"上游要求登录或登录态已失效").WithAction(apperr.ActionReauth)
	case signature:
		return newErr(apperr.ErrSignatureFailed, apperr.ClassUpstream, opDo,
			"上游签名校验失败（signature_failed）")
	case param:
		return newErr(apperr.ErrUpstreamParamError, apperr.ClassUpstream, opDo,
			"上游参数校验失败（upstream_param_error）").WithAction(apperr.ActionFixInput)
	}
	return nil
}

// rawInt 从 JSON 原始值里取整数（兼容 7 与 7.0 两种写法）。
func rawInt(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, true
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int(f), true
	}
	return 0, false
}

// classifyTransport 把传输层错误分类为**渠道级**失败。
//
// PRD §4.0 的 errorType 表把这两件事分得很清楚：
//
//   - ChannelUnavailable：渠道网络异常 / 5xx / **超时**（渠道级，进 channelsFailed）；
//   - Timeout：**整体超时**（整体级，ok=false，不描述单个渠道）。
//
// 所以**单次请求超时归 ErrChannelUnavailable**（对外 ChannelUnavailable）。
// 对外 Timeout（整体超时）**不由 httpx 产出**：它由工具/聚合层在工具级 15 秒墙钟
// 耗尽时产出（顶层 ok=false，不描述单个渠道）。
func classifyTransport(err error) *apperr.Error {
	switch {
	case errors.Is(err, errBodyTooLarge):
		return newErr(apperr.ErrUpstreamChanged, apperr.ClassParse, opDo,
			"上游响应体过大，解析不出结构").WithCause(err)
	case isTimeoutError(err):
		return newErr(apperr.ErrChannelUnavailable, apperr.ClassNetwork, opDo,
			"单次请求超时").WithAction(apperr.ActionRetryLater).WithCause(err)
	default:
		return newErr(apperr.ErrChannelUnavailable, apperr.ClassNetwork, opDo,
			"网络请求失败，渠道不可达").WithAction(apperr.ActionRetryLater).WithCause(err)
	}
}

// isTimeoutError 判断错误是不是超时（整体超时由 ctx 判断，不走这里）。
func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// parseRetryAfter 解析 Retry-After 头：秒数或 HTTP-date 两种格式。
//
// 只识别、不据此自行重试（限流不重试，PRD §7.2）。
func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if secs, err := strconv.Atoi(value); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil {
		d := t.Sub(now)
		if d <= 0 {
			return 0
		}
		return d
	}
	return 0
}

// looksLikeHTML 判断正文是不是 HTML 页面（只看开头若干字节）。
func looksLikeHTML(body []byte) bool {
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "<html") ||
		strings.Contains(lower, "<!doctype html") ||
		strings.Contains(lower, "<body")
}

// containsAny 判断小写文本里是否命中任一关键词。
func containsAny(lowerText string, keywords []string) bool {
	for _, kw := range keywords {
		if strings.Contains(lowerText, kw) {
			return true
		}
	}
	return false
}

// upstreamChangedError 构造「上游结构变了」错误：解析不出结构时绝不静默返回空。
func upstreamChangedError(op, msg string, cause error) *apperr.Error {
	e := newErr(apperr.ErrUpstreamChanged, apperr.ClassParse, op, msg)
	if cause != nil {
		e = e.WithCause(cause)
	}
	return e
}
