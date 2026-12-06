package credential

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeCookies 是测试用的**假** cookie 值（禁止使用真实凭证）。
func fakeCookies() []CookiePair {
	return []CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-0001", Domain: ".qunar.com", Path: "/", Secure: true, HTTPOnly: true},
		{Name: "qfuid", Value: "FAKE-QFUID-0002", Domain: ".qunar.com", Path: "/"},
	}
}

// TestLoadRefusesWidePermission 覆盖 C-11：文件 0600 可加载，0644 拒绝且提示含 chmod。
func TestLoadRefusesWidePermission(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	cred := &Credential{Channel: "qunar_list", Cookies: fakeCookies(), ExpiresAt: DefaultExpiresAt(time.Now())}
	if err := Save(path, cred); err != nil {
		t.Fatalf("落盘失败：%v", err)
	}
	// 落盘后的权限必须是 0600（目录 0700）。
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("读取文件信息失败：%v", err)
	}
	if got := info.Mode().Perm(); got != RequiredFileMode {
		t.Fatalf("凭证文件权限 = %04o，期望 %04o", got, RequiredFileMode)
	}

	loaded, err := Load(path, "qunar_list")
	if err != nil {
		t.Fatalf("0600 的凭证文件应当可以加载：%v", err)
	}
	if !loaded.HasSession() {
		t.Fatal("加载后的凭证应当含 JSESSIONID")
	}
	if len(loaded.Fingerprint) != FingerprintLength {
		t.Fatalf("指纹长度 = %d，期望 %d", len(loaded.Fingerprint), FingerprintLength)
	}

	// 放宽到 0644 ⇒ 必须拒绝加载，且提示含 chmod。
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("chmod 失败：%v", err)
	}
	_, err = Load(path, "qunar_list")
	if !errors.Is(err, ErrPermissionTooWide) {
		t.Fatalf("0644 的凭证文件应当被拒绝加载，实际 err = %v", err)
	}
	if !strings.Contains(err.Error(), "chmod") {
		t.Fatalf("拒绝加载的提示里必须含 chmod，实际 = %v", err)
	}
}

// TestLoadRefusesWideDirPermission 覆盖 C-11 的目录分支：目录宽于 0700 也要拒绝并提示 chmod。
func TestLoadRefusesWideDirPermission(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"channels":{}}`), 0o600); err != nil {
		t.Fatalf("写文件失败：%v", err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("chmod 失败：%v", err)
	}
	_, err := Load(path, "qunar_list")
	if !errors.Is(err, ErrPermissionTooWide) {
		t.Fatalf("目录 0755 时应当被拒绝加载，实际 err = %v", err)
	}
	if !strings.Contains(err.Error(), "chmod") {
		t.Fatalf("拒绝加载的提示里必须含 chmod，实际 = %v", err)
	}
}

// TestSaveKeepsExistingContentOnFailure 覆盖 C-12 的落盘侧：写失败不得毁掉已有内容。
func TestSaveKeepsExistingContentOnFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "credentials.json")
	// 目标位置被一个**非空目录**占住 ⇒ rename 必然失败。
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	marker := filepath.Join(target, "marker")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatalf("写 marker 失败：%v", err)
	}
	err := Save(target, &Credential{Channel: "qunar_list", Cookies: fakeCookies()})
	if err == nil {
		t.Fatal("目标位置被占住时 Save 应当失败")
	}
	if _, statErr := os.Stat(marker); statErr != nil {
		t.Fatalf("失败分支不得毁掉已有内容：%v", statErr)
	}
	// 失败不得留下临时文件。
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("读目录失败：%v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("失败分支留下了临时文件：%s", e.Name())
		}
	}
}

// TestSaveLoadRoundTrip 覆盖落盘 → 加载的往返：cookie、过期时间、指纹都要保住。
func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	expires := DefaultExpiresAt(time.Now())
	cred := &Credential{
		Channel:    "qunar_list",
		Cookies:    fakeCookies(),
		ExpiresAt:  expires,
		LoggedInAt: time.Now().UTC().Truncate(time.Second),
	}
	if err := Save(path, cred); err != nil {
		t.Fatalf("落盘失败：%v", err)
	}
	loaded, err := Load(path, "qunar_list")
	if err != nil {
		t.Fatalf("加载失败：%v", err)
	}
	if len(loaded.Cookies) != len(cred.Cookies) {
		t.Fatalf("cookie 数量 = %d，期望 %d", len(loaded.Cookies), len(cred.Cookies))
	}
	if !loaded.ExpiresAt.Equal(expires) {
		t.Fatalf("expiresAt = %v，期望 %v", loaded.ExpiresAt, expires)
	}
	if loaded.Fingerprint != Fingerprint(cred.Cookies) {
		t.Fatalf("指纹 = %s，期望 %s", loaded.Fingerprint, Fingerprint(cred.Cookies))
	}
	// 渠道缺失 ⇒ ErrNotFound（正常状态）。
	if _, err := Load(path, "fliggy_domestic"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("其它渠道应当是 ErrNotFound，实际 = %v", err)
	}
}

// TestFingerprintStable 覆盖指纹：与 cookie 顺序无关，且是 8 位十六进制。
func TestFingerprintStable(t *testing.T) {
	a := Fingerprint(fakeCookies())
	reordered := []CookiePair{fakeCookies()[1], fakeCookies()[0]}
	if b := Fingerprint(reordered); a != b {
		t.Fatalf("指纹与 cookie 顺序有关：%s != %s", a, b)
	}
	if len(a) != FingerprintLength {
		t.Fatalf("指纹长度 = %d，期望 %d", len(a), FingerprintLength)
	}
	for _, r := range a {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("指纹不是十六进制：%s", a)
		}
	}
}

// TestDefaultExpiresAt 覆盖 expires_at 默认 +24h。
func TestDefaultExpiresAt(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	got := DefaultExpiresAt(now)
	want := now.Add(24 * time.Hour)
	if !got.Equal(want) {
		t.Fatalf("默认过期时间 = %v，期望 %v", got, want)
	}
}

// TestGitignoreCoversCookieSuffix 覆盖 C-2：.gitignore 必须收录 *.cookie。
func TestGitignoreCoversCookieSuffix(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".gitignore"))
	if err != nil {
		t.Fatalf("读 .gitignore 失败：%v", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "*.cookie" {
			return
		}
	}
	t.Fatal(".gitignore 必须收录 *.cookie")
}
