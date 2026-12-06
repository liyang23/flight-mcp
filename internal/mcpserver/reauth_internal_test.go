package mcpserver

// 本文件是 reauth_channel 的用例（**包内测试**）：要替换包级的 newReauthRunner 钩子
// （假 CDP 执行器 ⇒ 不启动真浏览器、不触网），并锁住对外契约：
//
//   - 四类失败的 errorType 与**逐字**文案（PRD §3.7.3）；
//   - 失败体带 data 且 data 里**只装 coverage**（PM 裁定 ①）；
//   - InvalidArgument 不带 data（PRD §4.0 v1.9 ④）；
//   - expires_at 默认 +24h；
//   - 失败分支不清空、不覆盖已有凭证与 expiresAt（C-12）。

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/credential"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeReauthRunner 是假 CDP 登录执行器：直接返回预设的 cookie 或预设的错误。
type fakeReauthRunner struct {
	cookies []credential.CookiePair
	err     error
	seen    channelid.ID
}

func (f *fakeReauthRunner) Run(ctx context.Context, ch channelid.ID) ([]credential.CookiePair, error) {
	f.seen = ch
	if f.err != nil {
		return nil, f.err
	}
	return f.cookies, nil
}

// fakeCookies 是测试用的**假** cookie（禁止使用真实凭证）。
func fakeCookies() []credential.CookiePair {
	return []credential.CookiePair{
		{Name: credential.SessionCookieName, Value: "FAKE-JSESSIONID-0001", Domain: ".qunar.com", Path: "/", Secure: true, HTTPOnly: true},
		{Name: "qfuid", Value: "FAKE-QFUID-0002", Domain: ".qunar.com", Path: "/"},
	}
}

// withFakeRunner 装上假执行器（用例结束后还原）。
func withFakeRunner(t *testing.T, runner reauthRunner) {
	t.Helper()
	old := newReauthRunner
	newReauthRunner = func(cfg config.Config) reauthRunner { return runner }
	t.Cleanup(func() { newReauthRunner = old })
}

// reauthTestConfig 造一个指向临时凭证目录的配置。
func reauthTestConfig(t *testing.T) config.Config {
	t.Helper()
	// 环境变量优先于配置：显式置空，保证只写临时目录。
	t.Setenv(config.EnvQunarCredentialsPath, "")
	cfg := config.Default()
	cfg.CredentialDir = t.TempDir()
	return cfg
}

// dataKeys 返回 data 体的顶层键。
func dataKeys(t *testing.T, data *ReauthData) []string {
	t.Helper()
	if data == nil {
		return nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("序列化 data 失败：%v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("解析 data 失败：%v", err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// TestReauthFourFailureBranches 锁住四类失败：errorType、逐字文案、失败体只装 coverage。
func TestReauthFourFailureBranches(t *testing.T) {
	cases := []struct {
		name      string
		sentinel  error
		errorType string
		text      string
	}{
		{
			name:      "browser_unavailable",
			sentinel:  apperr.ErrBrowserUnavailable,
			errorType: "browser_unavailable",
			text:      "没能拉起本地浏览器，无法完成去哪儿登录。请手动安装/允许 Chrome 后重试，或先看其他渠道的结果。",
		},
		{
			name:      "login_abandoned",
			sentinel:  apperr.ErrLoginAbandoned,
			errorType: "login_abandoned",
			text:      "去哪儿登录没有完成，本次比价未包含去哪儿列表渠道。其他渠道的结果不受影响。",
		},
		{
			name:      "login_state_missing",
			sentinel:  apperr.ErrLoginStateMissing,
			errorType: "login_state_missing",
			text:      "去哪儿登录看起来成功了，但没拿到登录态（缺 JSESSIONID），本次去哪儿渠道未启用。可以再试一次，或先看其他渠道的结果。",
		},
		{
			name:      "credential_store_unwritable",
			sentinel:  apperr.ErrCredentialStoreUnwritable,
			errorType: "credential_store_unwritable",
			text:      "登录成功了，但凭证没能保存到本地（无法写入 ~/.config/flight-mcp/credentials.json）。本次去哪儿渠道未启用，请检查该目录权限。",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withFakeRunner(t, &fakeReauthRunner{err: tc.sentinel})
			cfg := reauthTestConfig(t)
			handler := handleReauthChannel(cfg, nil)
			_, env, err := handler(context.Background(), nil, ReauthInput{Channel: "qunar_list"})
			if err != nil {
				t.Fatalf("调用失败：%v", err)
			}
			if env.OK {
				t.Fatal("失败体必须是 ok=false")
			}
			if env.ErrorType != tc.errorType {
				t.Fatalf("errorType = %q，期望 %q", env.ErrorType, tc.errorType)
			}
			if env.Error != tc.text {
				t.Fatalf("文案与 PRD §3.7.3 不一致：\n实际 = %s\n期望 = %s", env.Error, tc.text)
			}
			// 失败体带 data，且 data 里只装 coverage（PM 裁定 ①）。
			if env.Data == nil {
				t.Fatal("失败体必须带 data")
			}
			keys := dataKeys(t, env.Data)
			if len(keys) != 1 || keys[0] != "coverage" {
				t.Fatalf("失败体的 data 里只该有 coverage，实际 = %v", keys)
			}
			if len(env.Data.failedCoverage.ChannelsFailed) != 1 {
				t.Fatalf("channelsFailed 应当有一条，实际 = %d", len(env.Data.failedCoverage.ChannelsFailed))
			}
			failed := env.Data.failedCoverage.ChannelsFailed[0]
			if failed.Channel != "qunar_list" {
				t.Fatalf("失败渠道 = %q，期望 qunar_list", failed.Channel)
			}
			if failed.ErrorType != tc.errorType {
				t.Fatalf("失败条目的 errorType = %q，期望 %q", failed.ErrorType, tc.errorType)
			}
			if failed.Reason != tc.text {
				t.Fatalf("失败条目的 reason 与 PRD §3.7.3 不一致：\n实际 = %s\n期望 = %s", failed.Reason, tc.text)
			}
		})
	}
}

// TestReauthInvalidArgumentHasNoData 锁住 InvalidArgument 不带 data（PRD §4.0 v1.9 ④）。
func TestReauthInvalidArgumentHasNoData(t *testing.T) {
	withFakeRunner(t, &fakeReauthRunner{err: apperr.ErrBrowserUnavailable})
	cfg := reauthTestConfig(t)
	handler := handleReauthChannel(cfg, nil)
	_, env, err := handler(context.Background(), nil, ReauthInput{Channel: "fliggy_domestic"})
	if err != nil {
		t.Fatalf("调用失败：%v", err)
	}
	if env.OK {
		t.Fatal("非法渠道必须 ok=false")
	}
	if env.ErrorType != "InvalidArgument" {
		t.Fatalf("errorType = %q，期望 InvalidArgument", env.ErrorType)
	}
	if env.Data != nil {
		t.Fatal("InvalidArgument 不得带 data")
	}
}

// TestReauthSuccessPersistsCredential 锁住成功路径：五字段回报 + 落盘 0600 + 指纹。
func TestReauthSuccessPersistsCredential(t *testing.T) {
	runner := &fakeReauthRunner{cookies: fakeCookies()}
	withFakeRunner(t, runner)
	cfg := reauthTestConfig(t)
	handler := handleReauthChannel(cfg, nil)
	before := time.Now().UTC()
	_, env, err := handler(context.Background(), nil, ReauthInput{Channel: "qunar_list"})
	if err != nil {
		t.Fatalf("调用失败：%v", err)
	}
	if !env.OK || env.Data == nil {
		t.Fatalf("成功体应当是 ok=true 且带 data，实际 = %+v", env)
	}
	if runner.seen != channelid.QunarList {
		t.Fatalf("执行器收到的渠道 = %q，期望 qunar_list", runner.seen)
	}
	if len(env.Data.CredentialFingerprint) != credential.FingerprintLength {
		t.Fatalf("指纹长度 = %d，期望 %d", len(env.Data.CredentialFingerprint), credential.FingerprintLength)
	}
	if env.Data.Channel != "qunar_list" || !env.Data.CredentialPresent {
		t.Fatalf("成功体字段不对：%+v", env.Data)
	}
	// expires_at 不传 ⇒ 默认 +24h。
	expires, err := time.Parse(time.RFC3339, env.Data.CredentialExpiresAt)
	if err != nil {
		t.Fatalf("credentialExpiresAt 不是 ISO8601：%v", err)
	}
	want := before.Add(24 * time.Hour)
	if expires.Before(want.Add(-time.Minute)) || expires.After(want.Add(time.Minute)) {
		t.Fatalf("默认过期时间 = %v，期望约 %v", expires, want)
	}
	// 落盘：文件 0600，目录 0700，加载回来指纹一致。
	path := cfg.CredentialPathFor(channelid.QunarList)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("凭证文件没落盘：%v", err)
	}
	if perm := info.Mode().Perm(); perm != credential.RequiredFileMode {
		t.Fatalf("凭证文件权限 = %04o，期望 %04o", perm, credential.RequiredFileMode)
	}
	loaded, err := credential.Load(path, "qunar_list")
	if err != nil {
		t.Fatalf("加载凭证失败：%v", err)
	}
	if loaded.Fingerprint != env.Data.CredentialFingerprint {
		t.Fatalf("落盘指纹 = %s，回报指纹 = %s", loaded.Fingerprint, env.Data.CredentialFingerprint)
	}
	if got := loaded.ExpiresAt.UTC().Format(time.RFC3339); got != env.Data.CredentialExpiresAt {
		t.Fatalf("落盘 expiresAt = %s，回报 = %s", got, env.Data.CredentialExpiresAt)
	}
}

// TestReauthFailureKeepsExistingCredential 覆盖 C-12：登录失败不得清空 / 覆盖已有凭证。
func TestReauthFailureKeepsExistingCredential(t *testing.T) {
	withFakeRunner(t, &fakeReauthRunner{err: apperr.ErrBrowserUnavailable})
	cfg := reauthTestConfig(t)
	path := cfg.CredentialPathFor(channelid.QunarList)
	oldExpires := time.Now().UTC().Add(6 * time.Hour).Truncate(time.Second)
	old := &credential.Credential{
		Channel:   "qunar_list",
		Cookies:   fakeCookies(),
		ExpiresAt: oldExpires,
	}
	if err := credential.Save(path, old); err != nil {
		t.Fatalf("预置凭证失败：%v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读凭证失败：%v", err)
	}

	handler := handleReauthChannel(cfg, nil)
	_, env, err := handler(context.Background(), nil, ReauthInput{Channel: "qunar_list"})
	if err != nil {
		t.Fatalf("调用失败：%v", err)
	}
	if env.OK {
		t.Fatal("失败体必须是 ok=false")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读凭证失败：%v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("失败分支覆盖了已有凭证：\n前 = %s\n后 = %s", before, after)
	}
	loaded, err := credential.Load(path, "qunar_list")
	if err != nil {
		t.Fatalf("加载凭证失败：%v", err)
	}
	if !loaded.ExpiresAt.Equal(oldExpires) {
		t.Fatalf("失败分支改了 expiresAt：%v，期望 %v", loaded.ExpiresAt, oldExpires)
	}
}

// TestReauthTimeoutIsLoginAbandoned 锁住超时 → login_abandoned。
func TestReauthTimeoutIsLoginAbandoned(t *testing.T) {
	withFakeRunner(t, &fakeReauthRunner{err: apperr.ErrLoginAbandoned})
	cfg := reauthTestConfig(t)
	handler := handleReauthChannel(cfg, nil)
	_, env, err := handler(context.Background(), nil, ReauthInput{Channel: "qunar_list", TimeoutSec: intPtr(1)})
	if err != nil {
		t.Fatalf("调用失败：%v", err)
	}
	if env.ErrorType != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", env.ErrorType)
	}
	if env.Error != msgLoginAbandoned {
		t.Fatalf("文案与 PRD §3.7.3 不一致：%s", env.Error)
	}
}

// TestReauthInvalidExpiresAtAndTimeout 锁住入参校验：非法 expires_at / timeout_sec ⇒ InvalidArgument。
func TestReauthInvalidExpiresAtAndTimeout(t *testing.T) {
	withFakeRunner(t, &fakeReauthRunner{cookies: fakeCookies()})
	cfg := reauthTestConfig(t)
	handler := handleReauthChannel(cfg, nil)
	_, env, _ := handler(context.Background(), nil, ReauthInput{Channel: "qunar_list", ExpiresAt: "2026/12/07 10:00"})
	if env.ErrorType != "InvalidArgument" {
		t.Fatalf("非法 expires_at 的 errorType = %q，期望 InvalidArgument", env.ErrorType)
	}
	_, env, _ = handler(context.Background(), nil, ReauthInput{Channel: "qunar_list", TimeoutSec: intPtr(0)})
	if env.ErrorType != "InvalidArgument" {
		t.Fatalf("非法 timeout_sec 的 errorType = %q，期望 InvalidArgument", env.ErrorType)
	}
}

// TestReauthFailureBodyPassesOutputSchema 锁住失败体能通过 SDK 的出参校验
// （不是协议级错误）：失败体的 data 里只有 coverage，出参 schema 必须放行它。
func TestReauthFailureBodyPassesOutputSchema(t *testing.T) {
	withFakeRunner(t, &fakeReauthRunner{err: apperr.ErrLoginStateMissing})
	cfg := reauthTestConfig(t)
	clientSession := newSessionCfg(t, cfg)
	ctx := context.Background()

	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      ToolReauthChannel,
		Arguments: map[string]any{"channel": "qunar_list"},
	})
	if err != nil {
		t.Fatalf("调用 reauth_channel 失败：%v", err)
	}
	if result.IsError {
		t.Fatalf("失败体不得变成协议级错误：%v", result.Content)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	var env struct {
		OK        bool                       `json:"ok"`
		ErrorType string                     `json:"errorType"`
		Data      map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("解析失败体失败：%v", err)
	}
	if env.OK {
		t.Fatal("失败体必须是 ok=false")
	}
	if env.ErrorType != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", env.ErrorType)
	}
	if len(env.Data) != 1 {
		t.Fatalf("失败体的 data 里只该有 coverage，实际 = %v", env.Data)
	}
	if _, ok := env.Data["coverage"]; !ok {
		t.Fatalf("失败体的 data 里必须有 coverage，实际 = %v", env.Data)
	}
}

// intPtr 取 int 指针（入参是 *int）—— 复用 mapping.go 里的同名工具。

// newSessionCfg 起一个连到指定配置的 MCP 会话。
func newSessionCfg(t *testing.T, cfg config.Config) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := New(cfg)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("连接服务端失败：%v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "flight-mcp-test", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("连接客户端失败：%v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

// healthEntry 调 check_channel_health 并取出指定渠道的健康条目。
func healthEntry(t *testing.T, cfg config.Config, channel string) ChannelHealth {
	t.Helper()
	clientSession := newSessionCfg(t, cfg)
	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      ToolCheckChannelHealth,
		Arguments: map[string]any{"channels": []string{channel}},
	})
	if err != nil {
		t.Fatalf("调用 check_channel_health 失败：%v", err)
	}
	if result.IsError {
		t.Fatalf("健康检查不该报协议错误：%v", result.Content)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	var env struct {
		Data struct {
			Channels []ChannelHealth `json:"channels"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	for _, c := range env.Data.Channels {
		if c.Channel == channel {
			return c
		}
	}
	t.Fatalf("健康条目里没有 %s", channel)
	return ChannelHealth{}
}

// TestChannelHealthReportsCredentialState 覆盖健康检查回填凭证状态（如实报，不臆造）。
func TestChannelHealthReportsCredentialState(t *testing.T) {
	cfg := reauthTestConfig(t)
	path := cfg.CredentialPathFor(channelid.QunarList)

	// 1) 没有凭证 ⇒ credential_required / present=false。
	entry := healthEntry(t, cfg, "qunar_list")
	if entry.Status != "credential_required" {
		t.Fatalf("无凭证时 status = %q，期望 credential_required", entry.Status)
	}
	if entry.CredentialPresent == nil || *entry.CredentialPresent {
		t.Fatalf("无凭证时 credentialPresent 必须是 false，实际 = %v", entry.CredentialPresent)
	}

	// 2) 有效凭证 ⇒ present=true + 指纹 + 过期时间。
	cred := &credential.Credential{
		Channel:   "qunar_list",
		Cookies:   fakeCookies(),
		ExpiresAt: time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second),
	}
	if err := credential.Save(path, cred); err != nil {
		t.Fatalf("落盘失败：%v", err)
	}
	entry = healthEntry(t, cfg, "qunar_list")
	if entry.CredentialPresent == nil || !*entry.CredentialPresent {
		t.Fatalf("有凭证时 credentialPresent 必须是 true，实际 = %v", entry.CredentialPresent)
	}
	if entry.CredentialFingerprint == nil || *entry.CredentialFingerprint != credential.Fingerprint(fakeCookies()) {
		t.Fatalf("健康条目里的指纹不对：%v", entry.CredentialFingerprint)
	}
	if entry.CredentialExpiresAt == nil {
		t.Fatal("有凭证时必须回显 credentialExpiresAt")
	}
	if entry.Status == "credential_required" {
		t.Fatal("有有效凭证时不该是 credential_required")
	}

	// 3) 过期凭证 ⇒ credential_expired。
	cred.ExpiresAt = time.Now().UTC().Add(-time.Hour)
	if err := credential.Save(path, cred); err != nil {
		t.Fatalf("落盘失败：%v", err)
	}
	entry = healthEntry(t, cfg, "qunar_list")
	if entry.Status != "credential_expired" {
		t.Fatalf("过期凭证时 status = %q，期望 credential_expired", entry.Status)
	}
}

// TestChannelHealthLastErrorHasNoLocalPath 锁住 health 的 lastError **不回带本机路径**。
//
// 凭证文件权限过宽时 credential.Load 按 C-11 拒绝加载、提示里要带 chmod —— 但那条原始
// 错误带着凭证文件/目录的绝对路径，**不能**经 lastError 进对外响应（本机路径属环境信息，
// 与 C-3 同一条底线）。响应里只留错误类别 + 处置动作，chmod 提示必须保留。
func TestChannelHealthLastErrorHasNoLocalPath(t *testing.T) {
	cfg := reauthTestConfig(t)
	path := cfg.CredentialPathFor(channelid.QunarList)

	cred := &credential.Credential{
		Channel:   "qunar_list",
		Cookies:   fakeCookies(),
		ExpiresAt: time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second),
	}
	if err := credential.Save(path, cred); err != nil {
		t.Fatalf("落盘失败：%v", err)
	}
	// 手动放宽文件权限 ⇒ 加载器按 C-11 拒绝加载。
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("chmod 失败：%v", err)
	}

	entry := healthEntry(t, cfg, "qunar_list")
	if entry.Status != "credential_required" {
		t.Fatalf("凭证不可用时 status = %q，期望 credential_required", entry.Status)
	}
	if entry.LastError == nil {
		t.Fatal("凭证不可用时必须给 lastError")
	}
	if strings.Contains(*entry.LastError, cfg.CredentialDir) {
		t.Fatalf("lastError 不得回带本机路径：%q", *entry.LastError)
	}
	if strings.Contains(*entry.LastError, path) {
		t.Fatalf("lastError 不得回带凭证文件路径：%q", *entry.LastError)
	}
	if !strings.Contains(*entry.LastError, "chmod") {
		t.Fatalf("lastError 必须保留 chmod 提示（C-11）：%q", *entry.LastError)
	}
}
