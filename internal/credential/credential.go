// 本文件实现凭证的**只读加载**与**落盘**（PRD §3.7.4 的 C-11 / C-12）。
//
// 硬约束：
//
//   - 凭证文件权限宽于 0600、所在目录权限宽于 0700 ⇒ 拒绝加载，提示里必须带 chmod（C-11）。
//   - 任何失败分支都**不得**清空 / 覆盖已有凭证与 expiresAt（C-12）：落盘走「临时文件 + rename」，
//     写失败只删临时文件，原文件原封不动。
//   - 指纹是 sha256 前 8 位，可以进日志与响应；cookie 明文只在本进程内存与 0600 文件之间流动。
package credential

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"flight-mcp/internal/redact"
)

const (
	// DefaultTTL 是 expires_at 不传时的默认有效期（+24 小时，PRD §4.8）。
	DefaultTTL = 24 * time.Hour
	// FileVersion 是凭证文件格式版本。
	FileVersion = 1
	// maxFileSize 是凭证文件大小上限（防止把异常大的文件读进内存）。
	maxFileSize = 1 << 20
)

// 加载与落盘的失败原因（调用方用 errors.Is 判定）。
var (
	// ErrNotFound 表示凭证不存在（正常状态，不是故障）。
	ErrNotFound = errors.New("凭证不存在")
	// ErrPermissionTooWide 表示权限宽于 0600 / 0700（C-11：拒绝加载并提示 chmod）。
	ErrPermissionTooWide = errors.New("凭证权限过宽")
	// ErrMalformed 表示凭证文件内容不合法。
	ErrMalformed = errors.New("凭证文件不合法")
)

// fileFormat 是凭证文件的磁盘格式：一个文件按渠道分桶。
type fileFormat struct {
	// Version 是格式版本。
	Version int `json:"version"`
	// Channels 是按渠道 go_id 分桶的凭证。
	Channels map[string]*Credential `json:"channels"`
}

// Load 从 path 读取指定渠道的凭证（只读加载器）。
//
// 权限校验（C-11）：文件宽于 0600、目录宽于 0700 ⇒ 拒绝加载，错误里带 chmod 提示。
// 文件不存在 ⇒ ErrNotFound（正常状态：还没登录过）；文件损坏 ⇒ ErrMalformed。
func Load(path string, channel string) (*Credential, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("%w：凭证路径为空", ErrMalformed)
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err == nil {
		if perm := info.Mode().Perm(); perm&^os.FileMode(RequiredDirMode) != 0 {
			return nil, fmt.Errorf("%w：凭证目录 %s 的权限是 %04o，宽于 0700，请执行 chmod 700 %s",
				ErrPermissionTooWide, dir, perm, dir)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("读取凭证目录失败：%w", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("读取凭证文件失败：%w", err)
	}
	if perm := info.Mode().Perm(); perm&^os.FileMode(RequiredFileMode) != 0 {
		return nil, fmt.Errorf("%w：凭证文件 %s 的权限是 %04o，宽于 0600，请执行 chmod 600 %s",
			ErrPermissionTooWide, path, perm, path)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取凭证文件失败：%w", err)
	}
	if len(raw) > maxFileSize {
		return nil, fmt.Errorf("%w：凭证文件超过 %d 字节", ErrMalformed, maxFileSize)
	}
	var f fileFormat
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%w：解析失败：%v", ErrMalformed, err)
	}
	cred := f.Channels[channel]
	if cred == nil {
		return nil, ErrNotFound
	}
	cred.Channel = channel
	// 指纹按 cookie 实际内容算，不信文件里写的值。
	cred.Fingerprint = Fingerprint(cred.Cookies)
	cred.LoadedAt = time.Now().UTC()
	return cred, nil
}

// Save 把凭证落盘到 path。
//
// 落盘是原子的：先写同目录下的临时文件（0600），再 rename 覆盖目标文件。
// 中途任何失败都只删临时文件 —— 已有凭证与 expiresAt 原封不动（C-12）。
func Save(path string, cred *Credential) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("%w：凭证路径为空", ErrMalformed)
	}
	if cred == nil {
		return fmt.Errorf("%w：凭证为空", ErrMalformed)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, RequiredDirMode); err != nil {
		return fmt.Errorf("创建凭证目录失败：%w", err)
	}
	// 目录权限统一收成 0700；收不动就直接失败，不带着宽权限写凭证明文。
	if err := os.Chmod(dir, RequiredDirMode); err != nil {
		return fmt.Errorf("设置凭证目录权限失败：%w", err)
	}

	existing, err := readExisting(path)
	if err != nil {
		return err
	}
	if existing == nil {
		existing = &fileFormat{Version: FileVersion, Channels: map[string]*Credential{}}
	}
	if existing.Version == 0 {
		existing.Version = FileVersion
	}
	if existing.Channels == nil {
		existing.Channels = map[string]*Credential{}
	}

	stored := *cred
	stored.Fingerprint = Fingerprint(stored.Cookies)
	existing.Channels[cred.Channel] = &stored

	raw, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化凭证失败：%w", err)
	}

	tmp, err := os.CreateTemp(dir, ".credentials-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时凭证文件失败：%w", err)
	}
	tmpName := tmp.Name()
	// 成功 rename 之后这个 remove 会失败（文件已经不在那个名字下），忽略即可。
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写临时凭证文件失败：%w", err)
	}
	if err := tmp.Chmod(RequiredFileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("设置凭证文件权限失败：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时凭证文件失败：%w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("写入凭证文件失败：%w", err)
	}
	return nil
}

// readExisting 读出已有的凭证文件；不存在 ⇒ (nil, nil)。
//
// 已有文件损坏时**不覆盖**（C-12 的同一条底线：失败分支不得毁掉已有内容），
// 直接报错让人工处理。
func readExisting(path string) (*fileFormat, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取已有凭证失败：%w", err)
	}
	var f fileFormat
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%w：已有凭证文件无法解析，请人工检查或删除后重试", ErrMalformed)
	}
	return &f, nil
}

// Fingerprint 计算凭证指纹：cookie 集合的 sha256 前 8 位（可进日志与响应）。
//
// 排序后再算 ⇒ 同一组 cookie 无论抓取顺序如何，指纹都相同。
func Fingerprint(cookies []CookiePair) string {
	parts := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	sort.Strings(parts)
	return redact.Fingerprint(strings.Join(parts, ";"))
}

// DefaultExpiresAt 返回默认过期时间：now + 24 小时（PRD §4.8）。
func DefaultExpiresAt(now time.Time) time.Time {
	return now.UTC().Add(DefaultTTL)
}

// HasSessionCookie 判断 cookie 列表里是否含**落在去哪儿域区**的会话标识（JSESSIONID）。
//
// **必须按域判定**：只看 cookie **名**会把**外域 passport cookie**
// （`mpassport.huazhu.com` / `m.huazhu.com` / `.huazhu.com` 上的同名
// `JSESSIONID`）当成去哪儿会话 ⇒ 登录被判成成功（**假成功**），而凭证里
// 其实没有可用的去哪儿会话 cookie ⇒ 上游回 `code=8`。
// 实测依据：docs/item23-live-verify-round2-report.md §1.3 / §6.1。
//
// 域判定的口径在 domain.go（`DomainInScope` + `QunarRootDomain`），
// internal/cdp 与 internal/qunarlist **共用同一套**。
func HasSessionCookie(cookies []CookiePair) bool {
	for _, ck := range cookies {
		if ck.Name == SessionCookieName && DomainInScope(ck.Domain, QunarRootDomain) {
			return true
		}
	}
	return false
}
