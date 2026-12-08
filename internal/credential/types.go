// Package credential 负责渠道凭证的归一化、内存态管理与本地文件只读加载。
//
// 硬约束（不可放宽）：
//
//   - 凭证只在内存与仓库外的 0600 文件之间流动；不入库、不进日志、不进仓库、不进对话、不进工具返回值。
//   - 凭证文件权限宽于 0600、或所在目录权限宽于 0700 时拒绝加载，并提示 chmod。
//   - 缺 JSESSIONID 不算错误：返回 ErrNoCredential（正常状态，不是故障）。
//   - 缺失的会话标识不得覆盖已有凭证。
package credential

import (
	"sync"
	"time"
)

// SessionCookieName 是去哪儿会话 cookie 名，登录是否完成的判据。
const SessionCookieName = "JSESSIONID"

// FingerprintLength 是指纹长度：sha256 前 8 位。
const FingerprintLength = 8

// 权限要求。
const (
	// RequiredFileMode 是凭证文件必须满足的权限（0600）。
	RequiredFileMode = 0o600
	// RequiredDirMode 是凭证目录必须满足的权限（0700）。
	RequiredDirMode = 0o700
)

// CookiePair 是一条归一化后的 cookie。
type CookiePair struct {
	// Name 是 cookie 名。
	Name string `json:"name"`
	// Value 是 cookie 值（**不得**进日志/响应/对话）。
	Value string `json:"value"`
	// Domain 是所属域。
	Domain string `json:"domain,omitempty"`
	// Path 是路径。
	Path string `json:"path,omitempty"`
	// Secure 是否只走 HTTPS。
	Secure bool `json:"secure,omitempty"`
	// HTTPOnly 是否禁止脚本读取。
	HTTPOnly bool `json:"httpOnly,omitempty"`
	// Expires 是过期时间戳（秒），0 表示会话 cookie。
	Expires int64 `json:"expires,omitempty"`
}

// Credential 是一个渠道的凭证快照。
type Credential struct {
	// Channel 是渠道 go_id。
	Channel string `json:"channel"`
	// Cookies 是归一化后的 cookie 列表。
	Cookies []CookiePair `json:"cookies"`
	// Fingerprint 是 sha256 前 8 位指纹，可进日志与响应。
	Fingerprint string `json:"fingerprint"`
	// LoadedAt 是加载时刻。
	LoadedAt time.Time `json:"loadedAt"`
	// LoggedInAt 是这次登录发生的时刻（落盘时写、加载时读回；零值表示未知）。
	LoggedInAt time.Time `json:"loggedInAt,omitempty"`
	// ExpiresAt 是凭证过期时间（用户自填，服务端不探测）。
	ExpiresAt time.Time `json:"expiresAt"`
}

// HasSession 判断凭证里是否含**落在去哪儿域区**的会话标识（JSESSIONID）。
//
// **必须按域判定**（与 HasSessionCookie 同一口径）：外域 passport cookie 上
// 的同名 `JSESSIONID` 不算会话 —— 只看名字会把外域 cookie 当成去哪儿会话
// （假成功的入口）。见 domain.go 的注释。
func (c *Credential) HasSession() bool {
	if c == nil {
		return false
	}
	return HasSessionCookie(c.Cookies)
}

// Expired 判断凭证是否已过期（零值 ExpiresAt 表示不过期）。
func (c *Credential) Expired(now time.Time) bool {
	if c == nil || c.ExpiresAt.IsZero() {
		return false
	}
	return now.After(c.ExpiresAt)
}

// Store 是凭证的内存容器。
type Store struct {
	mu    sync.RWMutex
	items map[string]*Credential
}
