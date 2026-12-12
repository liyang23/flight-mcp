// Package config 汇总进程级配置。
//
// 硬约束：凭证相关的环境变量**只放路径**，绝不承载凭证明文（PRD §3.6.5）。
// 凭证本体只存在于仓库外的 0600 文件里，由 internal/credential 只读加载。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"flight-mcp/internal/channelid"
)

const (
	// EnvCredentialDir 凭证目录，默认 ~/.config/flight-mcp（权限 0700）。
	EnvCredentialDir = "FLIGHT_MCP_CREDENTIAL_DIR"
	// EnvCredentialFile 凭证文件名，默认 credentials.json（权限 0600）。
	EnvCredentialFile = "FLIGHT_MCP_CREDENTIAL_FILE"
	// EnvQunarCredentialsPath 去哪儿登录态渠道的凭证文件路径（只放路径，绝不放凭证明文）。
	EnvQunarCredentialsPath = "FLIGHT_MCP_QUNAR_CREDENTIALS_PATH"
	// EnvStateDir 运行期状态目录，默认 <凭证目录>/state。
	EnvStateDir = "FLIGHT_MCP_STATE_DIR"
	// EnvChromeProfileDir 独立浏览器 profile 目录，默认 <凭证目录>/chrome-profile（权限 0700）。
	EnvChromeProfileDir = "FLIGHT_MCP_CHROME_PROFILE_DIR"
	// EnvCDPDebugPort CDP 调试端口起始值，默认 9222；端口冲突时顺延。
	EnvCDPDebugPort = "FLIGHT_MCP_CDP_DEBUG_PORT"
	// EnvAllowToolCredential 是否允许通过 MCP 工具参数传凭证，默认关闭。
	EnvAllowToolCredential = "FLIGHT_MCP_ALLOW_TOOL_CREDENTIAL"
	// EnvSmoke 冒烟模式：只走夹具、不触网。
	EnvSmoke = "FLIGHT_MCP_SMOKE"
	// EnvLive 允许真实触网（默认只允许读夹具）。
	EnvLive = "FLIGHT_MCP_LIVE"
	// EnvTransport 传输方式：stdio（默认）或 http。
	//
	// ⚠️ HTTP 模式会开一个监听端口 ⇒ 本机任何进程都能连 ⇒ **必须**配
	// FLIGHT_MCP_HTTP_TOKEN（见 EnvHTTPToken），否则拒绝启动（fail closed）。
	// 原因：reauth_channel 会驱动浏览器抓取去哪儿登录态凭证，stdio 下只有
	// 启动它的宿主进程能调，HTTP 下若不鉴权等于把该能力开放给本机所有进程。
	EnvTransport = "FLIGHT_MCP_TRANSPORT"
	// EnvHTTPAddr HTTP 模式的监听地址，默认 127.0.0.1:8080。
	//
	// 默认只绑回环（C-9 同口径：不对外暴露）。要绑其它地址须显式设置，
	// 且仍必须配 token。
	EnvHTTPAddr = "FLIGHT_MCP_HTTP_ADDR"
	// EnvHTTPToken HTTP 模式的 Bearer token。
	//
	// 只放 token 本身（由启动者注入环境变量或从 0600 文件读后注入），
	// **绝不落盘、绝不进日志**。未设置 ⇒ HTTP 模式拒绝启动。
	EnvHTTPToken = "FLIGHT_MCP_HTTP_TOKEN"
)

// 传输方式取值。
const (
	// TransportStdio 是默认传输：JSON-RPC over stdin/stdout。
	TransportStdio = "stdio"
	// TransportHTTP 是 Streamable HTTP 传输（MCP 2025-03-26 规范）。
	TransportHTTP = "http"
)

// 默认值。
const (
	DefaultCredentialFile = "credentials.json"
	DefaultCDPDebugPort   = 9222
	// DefaultHTTPAddr 是 HTTP 模式的默认监听地址（只绑回环）。
	DefaultHTTPAddr = "127.0.0.1:8080"
)

// Config 是进程级配置。
type Config struct {
	// CredentialDir 是凭证目录。
	CredentialDir string
	// CredentialFile 是凭证文件名。
	CredentialFile string
	// StateDir 是运行期状态目录（缓存索引、渠道健康状态等，不含凭证明文）。
	StateDir string
	// ChromeProfileDir 是 CDP 登录用的独立浏览器 profile 目录。
	ChromeProfileDir string
	// CDPDebugPort 是 CDP 调试端口起始值。
	CDPDebugPort int
	// AllowToolCredential 是否允许工具参数传凭证（默认 false）。
	AllowToolCredential bool
	// Smoke 是否为冒烟模式（不触网）。
	Smoke bool
	// Live 是否允许真实触网。
	Live bool
	// Transport 是传输方式：stdio（默认）或 http。
	Transport string
	// HTTPAddr 是 HTTP 模式的监听地址（默认 127.0.0.1:8080）。
	HTTPAddr string
	// HTTPToken 是 HTTP 模式的 Bearer token（只在内存，绝不落盘）。
	//
	// ⚠️ 空 = HTTP 模式不可用（Validate 会拒绝）。
	HTTPToken string
}

// Default 返回默认配置（基于当前用户的 home 目录）。
func Default() Config {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	base := filepath.Join(home, ".config", "flight-mcp")
	return Config{
		CredentialDir:       base,
		CredentialFile:      DefaultCredentialFile,
		StateDir:            filepath.Join(base, "state"),
		ChromeProfileDir:    filepath.Join(base, "chrome-profile"),
		CDPDebugPort:        DefaultCDPDebugPort,
		AllowToolCredential: false,
		Smoke:               false,
		Live:                false,
		Transport:           TransportStdio,
		HTTPAddr:            DefaultHTTPAddr,
	}
}

// Load 从环境变量读取配置，未设置的项用默认值。
func Load() Config {
	cfg := Default()
	if v := os.Getenv(EnvCredentialDir); v != "" {
		cfg.CredentialDir = v
	}
	if v := os.Getenv(EnvCredentialFile); v != "" {
		cfg.CredentialFile = v
	}
	if v := os.Getenv(EnvStateDir); v != "" {
		cfg.StateDir = v
	}
	if v := os.Getenv(EnvChromeProfileDir); v != "" {
		cfg.ChromeProfileDir = v
	}
	if v := os.Getenv(EnvCDPDebugPort); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.CDPDebugPort = n
		}
	}
	cfg.AllowToolCredential = envBool(EnvAllowToolCredential, false)
	cfg.Smoke = envBool(EnvSmoke, false)
	cfg.Live = envBool(EnvLive, false)
	if v := strings.ToLower(strings.TrimSpace(os.Getenv(EnvTransport))); v != "" {
		cfg.Transport = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvHTTPAddr)); v != "" {
		cfg.HTTPAddr = v
	}
	cfg.HTTPToken = strings.TrimSpace(os.Getenv(EnvHTTPToken))
	return cfg
}

// Validate 校验配置的可用性，返回人类可读的错误（调用方直接打给用户）。
//
// 目前只有一条硬约束：**HTTP 模式必须配 token**（fail closed）。
// 理由见 EnvTransport 的说明 —— HTTP 会开监听端口，而 reauth_channel
// 能驱动浏览器抓取登录态凭证，不鉴权等于把该能力开放给本机所有进程。
func (c Config) Validate() error {
	switch c.Transport {
	case TransportStdio:
		return nil
	case TransportHTTP:
		if c.HTTPToken == "" {
			return fmt.Errorf(
				"传输方式 %q 需要鉴权：请设置环境变量 %s（Bearer token）。"+
					"HTTP 模式会开监听端口（默认 %s），而 reauth_channel 能驱动浏览器抓取登录态凭证"+
					" ⇒ 不鉴权等于把该能力开放给本机所有进程（fail closed）",
				c.Transport, EnvHTTPToken, c.HTTPAddr)
		}
		return nil
	default:
		return fmt.Errorf("未知传输方式 %q：只支持 %q 或 %q",
			c.Transport, TransportStdio, TransportHTTP)
	}
}

// CredentialPath 返回默认凭证文件的完整路径。
func (c Config) CredentialPath() string {
	return filepath.Join(c.CredentialDir, c.CredentialFile)
}

// CredentialPathFor 返回指定渠道的凭证文件路径。
//
// 环境变量优先，且**只放路径**、绝不承载凭证明文：
//
//	FLIGHT_MCP_QUNAR_CREDENTIALS_PATH → qunar_list
//
// 未设置时回落到默认的 <凭证目录>/credentials.json。
func (c Config) CredentialPathFor(channel channelid.ID) string {
	if key, ok := credentialPathEnv[channel]; ok {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	return c.CredentialPath()
}

// credentialPathEnv 登记各渠道「只放路径」的环境变量名。
var credentialPathEnv = map[channelid.ID]string{
	channelid.QunarList: EnvQunarCredentialsPath,
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
