// Package redact 负责日志、错误文案与调试输出里的敏感信息脱敏。
//
// 脱敏表照抄 docs/qunar-auth-cookie-design.md 第四章：
// cookie 值只留名字、长度与 sha256 前 8 位指纹；Bella / pre / piccolo / shirley 截断；
// URL query 里的 token/key/sig/Bella/pre/cookie 整键替换；响应体先脱敏再截断。
package redact

// Options 控制脱敏输出的长度上限。
type Options struct {
	// MaxBodyBytes 是响应体脱敏后保留的最大字节数，默认 2048。
	MaxBodyBytes int
	// HTMLHeadBytes 是 HTML 登录页保留的头部字符数，默认 200。
	HTMLHeadBytes int
}

// 默认值。
const (
	// DefaultMaxBodyBytes 是响应体默认上限：2KB。
	DefaultMaxBodyBytes = 2048
	// DefaultHTMLHeadBytes 是 HTML 头部默认长度：200 字符。
	DefaultHTMLHeadBytes = 200
	// FingerprintLength 是指纹长度：sha256 前 8 位。
	FingerprintLength = 8
)

// DefaultOptions 返回默认上限。
func DefaultOptions() Options {
	return Options{MaxBodyBytes: DefaultMaxBodyBytes, HTMLHeadBytes: DefaultHTMLHeadBytes}
}

// Redactor 按表脱敏。
type Redactor struct {
	opts Options
}
