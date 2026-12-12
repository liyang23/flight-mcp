package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"flight-mcp/internal/config"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 本文件守 HTTP 传输层（Streamable HTTP + Bearer 鉴权）。
//
// 核心不变量：**没带正确 token 一律 401** —— 因为 HTTP 会开监听端口，
// 而 reauth_channel 能驱动浏览器抓登录态凭证 ⇒ 不鉴权等于把该能力
// 开放给本机所有进程（fail closed）。

const testToken = "test-token-8f3a2b"

// newTestHandler 造一个带鉴权的 handler（server 不带渠道 ⇒ 零出网）。
func newTestHandler(token string) http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: "flight-mcp", Version: "test"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "ping", Description: "离线握手"},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "pong"}}}, nil, nil
		})
	return NewHTTPHandler(func(*http.Request) *mcp.Server { return srv }, token)
}

// TestHTTPAuthRejectsMissingToken 守 fail closed：没带 Authorization ⇒ 401。
func TestHTTPAuthRejectsMissingToken(t *testing.T) {
	h := newTestHandler(testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("没带 token 时状态码 = %d，期望 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); !strings.Contains(got, "Bearer") {
		t.Errorf("WWW-Authenticate = %q，期望包含 Bearer", got)
	}
}

// TestHTTPAuthRejectsWrongToken 守：token 错 ⇒ 401（且不泄露「token 错」与「没带」的区别）。
func TestHTTPAuthRejectsWrongToken(t *testing.T) {
	h := newTestHandler(testToken)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer wrong-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token 错时状态码 = %d，期望 401", rec.Code)
	}
}

// TestHTTPAuthRejectsEmptyConfiguredToken 守：服务端没配 token ⇒ 一律 401
// （正常路径下 config.Validate 已拦住，这里是最后一道防线）。
func TestHTTPAuthRejectsEmptyConfiguredToken(t *testing.T) {
	h := newTestHandler("")
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer anything")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("服务端未配 token 时状态码 = %d，期望 401", rec.Code)
	}
}

// TestHTTPAuthAcceptsCorrectToken 守：带正确 token ⇒ 放行（不是 401）。
//
// 只断言「不是 401」—— 具体协议行为由 go-sdk 负责，本层不重复断言。
func TestHTTPAuthAcceptsCorrectToken(t *testing.T) {
	h := newTestHandler(testToken)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("带正确 token 时状态码 = 401，期望放行")
	}
}

// TestHTTPAuthAcceptsCaseInsensitiveScheme 守：Bearer 方案名大小写不敏感（RFC 7235）。
func TestHTTPAuthAcceptsCaseInsensitiveScheme(t *testing.T) {
	h := newTestHandler(testToken)
	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
		req.Header.Set("Authorization", scheme+" "+testToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusUnauthorized {
			t.Errorf("方案名 %q 时被拒（401），期望放行（方案名大小写不敏感）", scheme)
		}
	}
}

// TestConfigValidateRequiresTokenForHTTP 守 fail closed 的配置校验。
func TestConfigValidateRequiresTokenForHTTP(t *testing.T) {
	cfg := config.Default()
	cfg.Transport = config.TransportHTTP
	cfg.HTTPToken = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("HTTP 模式未配 token 时 Validate 应报错（fail closed）")
	}
	cfg.HTTPToken = testToken
	if err := cfg.Validate(); err != nil {
		t.Fatalf("HTTP 模式配了 token 时 Validate 报错：%v", err)
	}
	cfg.Transport = config.TransportStdio
	cfg.HTTPToken = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("stdio 模式无需 token，Validate 报错：%v", err)
	}
	cfg.Transport = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Fatal("未知传输方式时 Validate 应报错")
	}
}

// TestHTTPHandlerEndToEnd 守：带 token 时走完整 MCP 握手 + 工具调用。
//
// 这是「HTTP 传输真的能跑」的证据（不只是「不是 401」）。
func TestHTTPHandlerEndToEnd(t *testing.T) {
	h := newTestHandler(testToken)
	srv := httptest.NewServer(h)
	defer srv.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL,
		HTTPClient: &http.Client{Transport: authRoundTripper{
			base:  http.DefaultTransport,
			token: testToken,
		}},
	}, nil)
	if err != nil {
		t.Fatalf("HTTP 握手失败：%v", err)
	}
	defer func() { _ = session.Close() }()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败：%v", err)
	}
	if len(tools.Tools) != 1 || tools.Tools[0].Name != "ping" {
		t.Fatalf("tools/list = %+v，期望恰好一个 ping 工具", tools.Tools)
	}

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "ping"})
	if err != nil {
		t.Fatalf("tools/call 失败：%v", err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if text != "pong" {
		t.Errorf("工具返回 = %q，期望 \"pong\"", text)
	}
}

// authRoundTripper 给每个请求带上 Bearer token（测试用）。
type authRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (a authRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+a.token)
	return a.base.RoundTrip(r)
}
