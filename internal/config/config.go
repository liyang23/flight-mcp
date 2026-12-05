// Package config 汇总进程级配置。
//
// 硬约束：凭证相关的环境变量**只放路径**，绝不承载凭证明文（PRD §3.6.5）。
// 凭证本体只存在于仓库外的 0600 文件里，由 internal/credential 只读加载。
package config

import (
	"os"
	"path/filepath"
	"strconv"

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
)

// 默认值。
const (
	DefaultCredentialFile = "credentials.json"
	DefaultCDPDebugPort   = 9222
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
	return cfg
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
