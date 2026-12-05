// Package mcpserver 是 MCP 传输层：工具注册、入参解析、响应包络。
//
// 本文件只做「协议 ↔ 领域模型」的搬运，不含价格口径判定（那是 internal/price 的唯一职责）。
package mcpserver

import (
	"flight-mcp/internal/config"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 服务标识（PRD §4）。
const (
	// ServerName 是 MCP 服务名。
	ServerName = "flight-mcp"
	// ServerTitle 是服务标题。
	ServerTitle = "航班比价与行程建议"
	// ServerVersion 是服务版本。
	ServerVersion = "0.1.0"
)

// Instructions 是给 MCP 客户端的总体说明。
const Instructions = "多渠道机票比价与行程建议服务。报价一律按 totalPrice 升序返回；" +
	"只有 comparable=true 的报价才能被称为「最便宜」，否则请按价格高低列出并附该报价的 note。"

// New 构造注册好全部工具的 MCP 服务。
func New(cfg config.Config) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    ServerName,
		Title:   ServerTitle,
		Version: ServerVersion,
	}, &mcp.ServerOptions{
		Instructions: Instructions,
	})
	registerTools(server, cfg)
	return server
}
