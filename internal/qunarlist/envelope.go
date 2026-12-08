// Package qunarlist 是去哪儿登录态列表渠道（qunar_list）的适配器。
//
// # 这个渠道为什么特殊
//
// 上游是 `POST https://m.flight.qunar.com/flight/api/touchInnerList`：
//
//   - **要登录态**：Cookie 里必须有 JSESSIONID（第 1 期的凭证加载器提供）；
//   - **要签名**：body 里必须有 Bella（浏览器环境算出来的自研签名，
//     纯 Go 复现没有成功先例 ⇒ 由 Node/Playwright sidecar 提供）。
//
// # 职责划分
//
//   - internal/credential：唯一的凭证面（只读加载器，0600 文件）；
//   - internal/sidecar：与 sidecar 的 stdio JSON-RPC 通道（**只走控制数据**）；
//   - 本包：请求构造 → 注入 cookie 与签名头 → 发请求 → 解析 → 归一化明细级 Quote，
//     以及上游业务码 → apperr 分类的映射。
//
// # 密钥面纪律（C-3 / C-4）
//
// Cookie / Bella / pre 等明文只在内存与**仓库外的 0600 临时文件**之间流动；
// 它们**不得**进日志、进错误文案、进工具返回值。本包的错误文案一律不含明文，
// 并额外对可能带上载荷的文本做一次脱敏。
package qunarlist

import (
	"encoding/json"
	"strings"
)

// 上游接口与固定请求头（PRD §3.6.2 / reference/channel-facts.yaml 的 qunar_list 段）。
const (
	// InnerListURL 是上游列表接口。
	InnerListURL = "https://m.flight.qunar.com/flight/api/touchInnerList"
	// ListPageURL 是列表页（Referer 用）。
	ListPageURL = "https://m.flight.qunar.com/ncs/page/flightlist"
	// UserAgent 是上游登记的 UA。
	UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// op 名（apperr.Error.Op）。
const (
	opQuery  = "qunarlist.query"
	opSign   = "qunarlist.sign"
	opParse  = "qunarlist.parse"
	opUpstre = "qunarlist.upstream"
)

// signInput 是交给 sidecar 的输入载荷（写在 0600 文件里）。
//
// Cookie 走这里 ⇒ sidecar 与 Go 侧共用**同一个凭证面**（第 1 期的凭证加载器），
// 不另起一套。sidecar 不需要 cookie 时（只算签名）这一项可以为空。
type signInput struct {
	// Body 是上游请求体（不含 Bella）。
	Body map[string]any `json:"body"`
	// Cookies 是归一化后的 cookie 列表。
	Cookies []signCookie `json:"cookies,omitempty"`
}

// signCookie 是一条归一化后的 cookie（**明文只在这条结构里流转**）。
type signCookie struct {
	// Name 是 cookie 名。
	Name string `json:"name"`
	// Value 是 cookie 值（**不得**进日志 / 响应）。
	Value string `json:"value"`
	// Domain 是所属域。
	Domain string `json:"domain,omitempty"`
	// Path 是路径。
	Path string `json:"path,omitempty"`
}

// signOutput 是 sidecar 算出来的签名载荷（写在 0600 文件里）。
type signOutput struct {
	// Bella 是上游签名。
	Bella string `json:"bella"`
	// Headers 是签名相关的请求头（pre / csht / wps / 随机名 token 头）。
	Headers map[string]string `json:"headers,omitempty"`
}

// searchOutput 是 sidecar 自己发列表请求时的响应载荷（写在 0600 文件里）。
type searchOutput struct {
	// Status 是 HTTP 状态码。
	Status int `json:"status"`
	// BodyText 是响应正文原文。
	BodyText string `json:"bodyText"`
}

// cookieHeader 把 cookie 列表拼成 Cookie 请求头的值。
func cookieHeader(cookies []signCookie) string {
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if c.Name == "" {
			continue
		}
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// cookieSecrets 汇总 cookie 侧的已知密文（供日志 / 错误文案脱敏）。
//
// **集合必须 ⊇ 实际发送集合**：Cookie 头整串（name=value; …）与**每一条 cookie
// 的值**都收进来 ⇒ 任何一条实际发出的 cookie 值出现在错误文案里，都会被替换成
// 占位符（只收整串挡不住「单独出现的一条值」）。
//
// 空值跳过（scrubSecrets 本来也不替换长度 < 6 的密文，见它的注释）。
func cookieSecrets(cookies []signCookie) []string {
	out := make([]string, 0, len(cookies)+1)
	if header := cookieHeader(cookies); header != "" {
		out = append(out, header)
	}
	for _, c := range cookies {
		if c.Value == "" {
			continue
		}
		out = append(out, c.Value)
	}
	return out
}

// scrubSecrets 把文本里的载荷明文替换成占位符（防呆：C-3 / C-4）。
//
// 只在**确实可能带上载荷**的文本上调用（上游错误正文、sidecar 错误文案）。
// 命中不了就原样返回。
func scrubSecrets(text string, secrets []string) string {
	if text == "" {
		return text
	}
	for _, s := range secrets {
		if len(s) < 6 {
			// 太短的值不做全量替换（容易误伤正常文案）；只挡成串的高熵值。
			continue
		}
		text = strings.ReplaceAll(text, s, "[已脱敏]")
	}
	return text
}

// jsonNumber 把任意 JSON 值转成整数；转不了返回 (0, false)。
//
// 用 json.Number 解析，避免 float64 的精度与「1.0 vs 1」歧义。
func jsonNumber(value any) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n, true
		}
		if f, err := v.Float64(); err == nil {
			return int64(f), true
		}
	case float64:
		return int64(v), true
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false
		}
		if n, err := json.Number(trimmed).Int64(); err == nil {
			return n, true
		}
	}
	return 0, false
}

// pickString 按候选字段名顺序取第一个非空字符串。
func pickString(raw map[string]any, names ...string) string {
	for _, name := range names {
		value, ok := raw[name]
		if !ok || value == nil {
			continue
		}
		switch v := value.(type) {
		case string:
			if v != "" {
				return v
			}
		default:
			return strings.TrimSpace(jsonText(value))
		}
	}
	return ""
}

// jsonText 把任意 JSON 值转成字符串（数字 / 布尔）。
func jsonText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		if v {
			return "true"
		}
		return "false"
	case nil:
		return ""
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}
