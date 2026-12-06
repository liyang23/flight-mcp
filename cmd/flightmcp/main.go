// Command flightmcp 是多渠道机票比价 MCP 服务。
//
// 传输：stdio（stdout 是 MCP 协议通道，日志一律走 stderr）。
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	// 渠道装配：internal/channelset 负责把具体适配器登记进注册表；
	// cfg.Live 为 false（默认）时注册表为空 ⇒ 本进程不发起任何上游请求。
	server := mcpserver.NewWithRegistry(cfg, channelset.New(cfg))

	// 不启用 mcp.LoggingTransport：它会把完整协议帧写进日志，
	// 而协议帧里可能带调用参数。凭证类参数虽被硬性禁止传入，
	// 但日志面越小越安全；需要排查时再按脱敏表接入 internal/redact。
	transport := &mcp.StdioTransport{}

	fmt.Fprintf(os.Stderr, "flight-mcp %s 已启动（stdio），凭证目录：%s\n", mcpserver.ServerVersion, cfg.CredentialDir)
	return server.Run(ctx, transport)
}
