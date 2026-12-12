// 本文件是 HTTP 传输层（Streamable HTTP，MCP 2025-03-26 规范）。
//
// # 为什么要有这一层
//
// stdio 传输下只有**启动服务的那个宿主进程**能调工具；HTTP 传输会开一个监听端口
// ⇒ **本机任何进程**都能连。而 `reauth_channel` 会驱动浏览器抓取去哪儿登录态凭证
// ⇒ 不鉴权等于把「驱动浏览器抓凭证」的能力开放给本机所有进程。
//
// ⇒ 因此 HTTP 模式**强制** Bearer token 鉴权，且 token 缺失时 `config.Validate`
// 直接拒绝启动（fail closed，见 config 包的说明）。
//
// # 边界
//
//   - 本文件只做「传输 + 鉴权」，不含任何业务逻辑；
//   - token 只在内存里比对，**绝不落盘、绝不进日志**（与凭证同一条红线）；
//   - 鉴权失败返回 401 + `WWW-Authenticate`，不区分「token 错」与「没带 token」
//     （避免给探测者提供「这个端口是不是 flight-mcp」的额外信号）。

package mcpserver

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// bearerPrefix 是 Authorization 头的方案前缀（大小写不敏感）。
const bearerPrefix = "bearer "

// NewHTTPHandler 构造带 Bearer 鉴权的 Streamable HTTP handler。
//
// getServer 与 go-sdk 的 `NewStreamableHTTPHandler` 同形：每个请求都能拿到
// 对应的 server（本服务是单例，直接返回同一个）。
//
// token 为空时返回的 handler **一律 401** —— 这是最后一道防线
// （正常情况下 `config.Validate` 已经在启动前拦住了）。
func NewHTTPHandler(getServer func(*http.Request) *mcp.Server, token string) http.Handler {
	inner := mcp.NewStreamableHTTPHandler(getServer, nil)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r.Header.Get("Authorization"), token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="flight-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		inner.ServeHTTP(w, r)
	})
}

// authorized 判断 Authorization 头是否带正确的 Bearer token。
//
// 用 `crypto/subtle.ConstantTimeCompare` 做定长比较，避免时序侧信道；
// 长度不同直接返回 false（ConstantTimeCompare 对不等长输入返回 0）。
func authorized(header, token string) bool {
	if token == "" {
		return false
	}
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return false
	}
	got := strings.TrimSpace(header[len(prefix):])
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}
