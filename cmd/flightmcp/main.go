// Command flightmcp 是多渠道机票比价 MCP 服务。
//
// 传输（PRD §4，v1.17 起两种都支持）：
//
//	stdio（默认）  JSON-RPC over stdin/stdout；日志走 stderr
//	http           Streamable HTTP（MCP 2025-03-26 规范），默认 127.0.0.1:8080，
//	                **必须**配 FLIGHT_MCP_HTTP_TOKEN（Bearer 鉴权，缺失则拒绝启动）
//
// 选 http 用 `--transport http` 或 `FLIGHT_MCP_TRANSPORT=http`。
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"flight-mcp/internal/channelset"
	"flight-mcp/internal/config"
	"flight-mcp/internal/mcpserver"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "flight-mcp 退出：%v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	// 传输方式可用 --transport 覆盖（环境变量优先级低于命令行）。
	if err := applyTransportFlag(&cfg, os.Args[1:]); err != nil {
		return err
	}
	// fail closed：HTTP 模式没配 token 直接拒绝启动（见 config.Validate）。
	if err := cfg.Validate(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 渠道装配：internal/channelset 负责把具体适配器登记进注册表；
	// cfg.Live 为 false（默认）时注册表为空 ⇒ 本进程不发起任何上游请求。
	server := mcpserver.NewWithRegistry(cfg, channelset.New(cfg))

	switch cfg.Transport {
	case config.TransportHTTP:
		return runHTTP(ctx, cfg, server)
	default:
		return runStdio(cfg, server)
	}
}

// runStdio 是默认传输：JSON-RPC over stdin/stdout。
func runStdio(cfg config.Config, server *mcp.Server) error {
	// 不启用 mcp.LoggingTransport：它会把完整协议帧写进日志，
	// 而协议帧里可能带调用参数。凭证类参数虽被硬性禁止传入，
	// 但日志面越小越安全；需要排查时再按脱敏表接入 internal/redact。
	transport := &mcp.StdioTransport{}

	fmt.Fprintf(os.Stderr, "flight-mcp %s 已启动（stdio），凭证目录：%s\n",
		mcpserver.ServerVersion, cfg.CredentialDir)
	return server.Run(context.Background(), transport)
}

// runHTTP 是 Streamable HTTP 传输。
//
// 鉴权中间件在 mcpserver.NewHTTPHandler 里；token 为空的情况已被
// cfg.Validate 拦下，这里再兜一层（双保险）。
func runHTTP(ctx context.Context, cfg config.Config, server *mcp.Server) error {
	if cfg.HTTPToken == "" {
		return errors.New("HTTP 模式需要 " + config.EnvHTTPToken + "（fail closed）")
	}
	handler := mcpserver.NewHTTPHandler(func(*http.Request) *mcp.Server { return server }, cfg.HTTPToken)

	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败：%w", cfg.HTTPAddr, err)
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second, // 防慢速头攻击（gosec G112）
	}

	errCh := make(chan error, 1)
	go func() {
		fmt.Fprintf(os.Stderr, "flight-mcp %s 已启动（http %s），凭证目录：%s\n",
			mcpserver.ServerVersion, cfg.HTTPAddr, cfg.CredentialDir)
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		// 优雅收尾：给在途请求 5 秒。
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// applyTransportFlag 解析 `--transport stdio|http`（也接受 `--transport=http`）。
//
// 只认这一个参数；其它参数忽略（本服务没有别的命令行参数）。
func applyTransportFlag(cfg *config.Config, args []string) error {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--transport":
			if i+1 >= len(args) {
				return errors.New("--transport 需要一个值：stdio 或 http")
			}
			*cfg = withTransport(*cfg, args[i+1])
			i++
		case len(a) > len("--transport=") && a[:len("--transport=")] == "--transport=":
			*cfg = withTransport(*cfg, a[len("--transport="):])
		}
	}
	return nil
}

// withTransport 归一化传输方式取值（大小写不敏感、去空白）。
func withTransport(cfg config.Config, v string) config.Config {
	cfg.Transport = normalizeTransport(v)
	return cfg
}

func normalizeTransport(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" {
		return config.TransportStdio
	}
	return s
}
