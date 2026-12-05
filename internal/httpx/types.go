// Package httpx 是渠道 HTTP 访问的统一出入口。
//
// 职责：单次超时与单渠道整体预算、退避重试（只对 5xx/网络错误/超时）、令牌桶节流（不 sleep）、
// 固定请求头、JSONP 解析（容忍 null({...}) 前缀、修复裸数字 key）。
//
// 超时口径（PRD §4.0 + 裁定）：httpx 只产出**渠道级**失败——单次请求超时、连接失败、
// 本渠道连同重试与退避超过自身预算，都归 ErrChannelUnavailable（对外 ChannelUnavailable）。
// 对外 Timeout 是**整体超时**，由工具/聚合层在工具级 15 秒墙钟耗尽时产出（顶层 ok=false）。
//
// 解析不出结构时必须返回 apperr.ErrUpstreamChanged，**绝不静默返回空**。
package httpx

import (
	"net/http"
	"net/url"
	"time"
)

// 默认值。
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

// Config 是 HTTP 客户端配置。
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

// DefaultConfig 返回默认配置。
func DefaultConfig() Config {
	return Config{
		Timeout:        DefaultTimeout,
		TotalTimeout:   DefaultTotalTimeout,
		Retries:        DefaultRetries,
		MinInterval:    DefaultMinInterval,
		MaxConcurrency: DefaultMaxConcurrency,
		UserAgent:      DefaultUserAgent,
	}
}

// Request 是一次上游请求。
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

// Response 是一次上游响应。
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
