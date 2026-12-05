package redact

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 常量。
const (
	// Redacted 是整体脱敏后的占位串（Cookie / Set-Cookie / Authorization 头、URL 敏感键的值）。
	Redacted = "<redacted>"
	// SignaturePrefixLength 是签名类参数保留的前缀长度。
	//
	// 取 8 位与设计文档第四章的示例一致（Bella=9f2a1c88…(len=128)、pre=7d1e0a93…(len=46)）。
	SignaturePrefixLength = 8
	// ellipsis 是截断标记。
	ellipsis = "…"
)

// 整体脱敏的请求/响应头。
var wholeRedactedHeaders = map[string]bool{
	"cookie":        true,
	"set-cookie":    true,
	"authorization": true,
}

// 签名类参数：可能出现在请求头，也可能出现在 URL query。
var signatureKeys = map[string]bool{
	"bella":   true,
	"pre":     true,
	"piccolo": true,
	"shirley": true,
}

// URL query 里整键替换的敏感键（大小写不敏感）。
var wholeRedactedQueryKeys = map[string]bool{
	"token":  true,
	"key":    true,
	"sig":    true,
	"bella":  true,
	"pre":    true,
	"cookie": true,
}

// 已知 cookie 名：出现在任何形态（头、JSON、body）都要脱敏。
var knownCookieNames = []string{
	"JSESSIONID", "QN1", "ctt_june", "cs_june", "quinn",
	"sgcookie", "cookie2", "_tb_token_", "ANONCK", "MUID", "tfstk",
}

// 正则。
var (
	// Cookie / Set-Cookie / Authorization 头（行首形态）。
	reHeaderLine = regexp.MustCompile(`(?im)^[ \t]*(?:cookie|set-cookie|authorization)[ \t]*:[^\r\n]*`)
	// cookie 值：名字=值。
	reCookiePair = regexp.MustCompile(`(?i)\b(` + strings.Join(knownCookieNames, "|") + `)\s*=\s*([^;\s"',}]+)`)
	// 签名参数：Bella / pre / piccolo / shirley，兼容 name=value 与 "name":"value"。
	reSignature = regexp.MustCompile(`(?i)\b(bella|pre|piccolo|shirley)\b([ \t]*["']?[ \t]*[:=][ \t]*["']?)([^"',\s&}]+)`)
	// URL query 里的敏感键。
	reQuerySecret = regexp.MustCompile(`(?i)([?&](?:token|key|sig|bella|pre|cookie)=)([^&\s"',}]+)`)
	// JSON 里的敏感字段（值为字符串）。
	reJSONSecret = regexp.MustCompile(`(?i)"(token|cookie|jsessionid|x5secdata|password|secret|apikey|accesskey|authorization)"(\s*:\s*)"[^"]*"`)
)

// New 构造脱敏器。未设置的上限回落到默认值。
func New(opts Options) *Redactor {
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if opts.HTMLHeadBytes <= 0 {
		opts.HTMLHeadBytes = DefaultHTMLHeadBytes
	}
	return &Redactor{opts: opts}
}

// Fingerprint 返回凭证原文的指纹：sha256 前 8 位十六进制。
func Fingerprint(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:FingerprintLength]
}

// Header 脱敏单个请求/响应头的值。
//
// Cookie / Set-Cookie / Authorization 整体替换成 <redacted>；
// Bella / pre / piccolo / shirley 这类签名头只留前缀 + 长度；
// 其余头原样返回。
func (r *Redactor) Header(key, value string) string {
	normalized := strings.ToLower(strings.TrimSpace(key))
	if wholeRedactedHeaders[normalized] {
		return Redacted
	}
	if signatureKeys[normalized] {
		return r.Signature(value)
	}
	return value
}

// Headers 脱敏整组头，返回 key → 脱敏后的值。
//
// 同一个头有多个值时用 "; " 连接（Cookie / Set-Cookie / Authorization 已被整体替换，多值无意义）。
func (r *Redactor) Headers(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for key, values := range h {
		if len(values) == 0 {
			out[key] = r.Header(key, "")
			continue
		}
		parts := make([]string, 0, len(values))
		for _, v := range values {
			parts = append(parts, r.Header(key, v))
		}
		out[key] = strings.Join(parts, "; ")
	}
	return out
}

// CookieValue 脱敏单个 cookie 值：只留名字、长度与指纹。
//
// 形如 JSESSIONID(len=32,fp=ab12cd34)，不含任何明文。
func (r *Redactor) CookieValue(name, value string) string {
	return fmt.Sprintf("%s(len=%d,fp=%s)", name, len(value), Fingerprint(value))
}

// Signature 脱敏签名类参数：只留前若干字符 + 长度。
//
// 形如 ab12cd34…(len=64)；原值短于保留长度时只标长度。
func (r *Redactor) Signature(value string) string {
	return signatureOf(value)
}

// URL 脱敏 URL 里的敏感 query 参数。
//
// token / key / sig / bella / pre / cookie 整键替换成 <redacted>；
// piccolo / shirley 按签名规则截断。URL 的其余部分原样保留。
//
// 只就地改写 query 参数的值，不重新编码、不拆 fragment：
// 真实签名值里带 "##"（piccolo 的 envHash），按 fragment 切分会把它截断错。
func (r *Redactor) URL(rawURL string) string {
	if rawURL == "" {
		return rawURL
	}
	base, query, found := strings.Cut(rawURL, "?")
	if !found || query == "" {
		return rawURL
	}
	parts := strings.Split(query, "&")
	for i, part := range parts {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		parts[i] = key + "=" + r.queryValue(key, value)
	}
	return base + "?" + strings.Join(parts, "&")
}

// Body 脱敏响应体：先脱敏再截断，默认上限 2048 字节。
//
// 被截断时在末尾追加 …(truncated, total=NNNB)，total 是上游原始长度；
// 追加后整体仍不超过上限。
func (r *Redactor) Body(body []byte) string {
	redacted := redactText(string(body))
	limit := r.opts.MaxBodyBytes
	if limit <= 0 {
		limit = DefaultMaxBodyBytes
	}
	if len(redacted) <= limit {
		return redacted
	}
	suffix := fmt.Sprintf("%s(truncated, total=%dB)", ellipsis, len(body))
	keep := limit - len(suffix)
	if keep < 0 {
		keep = 0
	}
	return truncateUTF8(redacted, keep) + suffix
}

// HTML 脱敏 HTML 登录页：只输出长度 + 脱敏后的前若干字符（默认 200 字符）。
//
// 形如 login page html (1204B): <!DOCTYPE html>…
func (r *Redactor) HTML(body []byte) string {
	redacted := redactText(string(body))
	limit := r.opts.HTMLHeadBytes
	if limit <= 0 {
		limit = DefaultHTMLHeadBytes
	}
	head := redacted
	if utf8.RuneCountInString(redacted) > limit {
		runes := []rune(redacted)
		head = string(runes[:limit]) + ellipsis
	}
	return fmt.Sprintf("login page html (%dB): %s", len(body), head)
}

// queryValue 按 query 键名脱敏单个 query 参数值。
func (r *Redactor) queryValue(key, value string) string {
	normalized := strings.ToLower(strings.TrimSpace(key))
	if decoded, err := url.QueryUnescape(normalized); err == nil {
		normalized = decoded
	}
	if wholeRedactedQueryKeys[normalized] {
		return Redacted
	}
	if signatureKeys[normalized] {
		return r.Signature(value)
	}
	return value
}

// redactText 对任意文本做脱敏：头形态、cookie 值、签名参数、URL 敏感键、JSON 敏感字段。
func redactText(s string) string {
	if s == "" {
		return s
	}
	s = reHeaderLine.ReplaceAllString(s, Redacted)
	s = replaceCookiePairs(s)
	s = replaceSignatures(s)
	s = replaceJSONSecrets(s)
	s = replaceQuerySecrets(s)
	return s
}

// replaceCookiePairs 把已知 cookie 名的值换成 名字(len=N,fp=xxxxxxxx)。
func replaceCookiePairs(s string) string {
	return reCookiePair.ReplaceAllStringFunc(s, func(m string) string {
		g := reCookiePair.FindStringSubmatch(m)
		if len(g) < 3 {
			return m
		}
		return g[1] + "(len=" + fmt.Sprint(len(g[2])) + ",fp=" + Fingerprint(g[2]) + ")"
	})
}

// replaceSignatures 把 Bella / pre / piccolo / shirley 的值换成 前缀…(len=N)。
func replaceSignatures(s string) string {
	return reSignature.ReplaceAllStringFunc(s, func(m string) string {
		g := reSignature.FindStringSubmatch(m)
		if len(g) < 4 {
			return m
		}
		return g[1] + g[2] + signatureOf(g[3])
	})
}

// replaceJSONSecrets 把 JSON 里的敏感字段值整键替换成 <redacted>。
func replaceJSONSecrets(s string) string {
	return reJSONSecret.ReplaceAllStringFunc(s, func(m string) string {
		g := reJSONSecret.FindStringSubmatch(m)
		if len(g) < 3 {
			return m
		}
		return `"` + g[1] + `"` + g[2] + `"` + Redacted + `"`
	})
}

// replaceQuerySecrets 把 URL query 里的敏感键整值替换成 <redacted>。
func replaceQuerySecrets(s string) string {
	return reQuerySecret.ReplaceAllStringFunc(s, func(m string) string {
		g := reQuerySecret.FindStringSubmatch(m)
		if len(g) < 3 {
			return m
		}
		return g[1] + Redacted
	})
}

// signatureOf 是包内的签名截断（与 Redactor.Signature 同口径）。
func signatureOf(value string) string {
	size := len(value)
	if size == 0 {
		return ""
	}
	prefix := value
	mark := ""
	if size > SignaturePrefixLength {
		prefix = value[:SignaturePrefixLength]
		mark = ellipsis
	}
	return fmt.Sprintf("%s%s(len=%d)", prefix, mark, size)
}

// truncateUTF8 按字节截断，且不截断多字节字符。
func truncateUTF8(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	buf := []byte(s[:n])
	for len(buf) > 0 && !utf8.Valid(buf) {
		buf = buf[:len(buf)-1]
	}
	return string(buf)
}
