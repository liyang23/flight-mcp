package qunarlist

import (
	"context"
	"errors"
	"strings"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
)

// 本文件覆盖「注入集合的域判定」这条修复（真机第二轮的假成功根因，
// 见 docs/item23-live-verify-round2-report.md §6.1）。
//
// 桩件里的 cookie 值**全是假值**，不含任何明文凭证。

// TestScopedSignCookiesSkipsEmptyDomain 覆盖⑤：**域为空**的 cookie **不注入**
// （「空域 ⇒ 按列表页 URL 兜底」的跨域入口已取消）。
func TestScopedSignCookiesSkipsEmptyDomain(t *testing.T) {
	cookies := []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-A", Domain: ".qunar.com", Path: "/"},
		{Name: "QN1", Value: "FAKE-B", Domain: "flight.qunar.com", Path: "/"},
		{Name: "QN2", Value: "FAKE-C", Domain: "m.flight.qunar.com", Path: "/"},
		{Name: "NO_DOMAIN", Value: "FAKE-D", Domain: "", Path: "/"},
		{Name: "BLANK_DOMAIN", Value: "FAKE-E", Domain: "   ", Path: "/"},
		{Name: "OUTER", Value: "FAKE-F", Domain: "mpassport.huazhu.com"},
		{Name: "LOG_PAGE", Value: "FAKE-G", Domain: ".log.flight.qunar.com"},
	}
	got := scopedSignCookies(cookies)
	names := make([]string, 0, len(got))
	for _, c := range got {
		names = append(names, c.Name)
	}
	want := []string{"JSESSIONID", "QN1", "QN2"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("注入集合 = %v，期望 %v（空域与外域都不得注入）", names, want)
	}
}

// TestScopedSignCookiesSharesCredentialDomainScope 覆盖④：internal/qunarlist 的
// 覆盖关系与 internal/credential **共用同一套域判定口径**（同一个函数、同一结论）。
func TestScopedSignCookiesSharesCredentialDomainScope(t *testing.T) {
	const listHost = "m.flight.qunar.com"
	cases := []struct {
		domain string
		want   bool
	}{
		{domain: ".qunar.com", want: true},
		{domain: "flight.qunar.com", want: true},
		{domain: "m.flight.qunar.com", want: true},
		{domain: ".log.flight.qunar.com", want: false},
		{domain: "mpassport.huazhu.com", want: false},
		{domain: "", want: false},
	}
	for _, c := range cases {
		// 共享口径：credential.DomainCoversHost 判「覆盖」，注入集合必须同结论。
		shared := credential.DomainCoversHost(c.domain, listHost)
		if shared != c.want {
			t.Errorf("credential.DomainCoversHost(%q, %q) = %v，期望 %v", c.domain, listHost, shared, c.want)
		}
		got := scopedSignCookies([]credential.CookiePair{
			{Name: "QN1", Value: "FAKE-QN1-VALUE", Domain: c.domain, Path: "/"},
		})
		if (len(got) == 1) != c.want {
			t.Errorf("域 %q 的注入与否 = %v，期望 %v（必须与共享口径同结论）", c.domain, len(got) == 1, c.want)
		}
	}
}

// TestQunarList_EmptyDomainCookieNotInjected 覆盖⑤的端到端形态：凭证里**只有**
// 一条**域为空**的会话 cookie ⇒ 注入集合为空 ⇒ **如实失败**
// （apperr.ErrNoCredential / class=auth_required，既有文案不改）。
func TestQunarList_EmptyDomainCookieNotInjected(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-NODOMAIN", Domain: "", Path: "/"},
	})
	fake := &fakeSidecar{}
	adapter := New(Options{CredentialPath: path, Sidecar: fake})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("域为空的会话 cookie 不得当成可用会话，应当如实失败")
	}
	if !errors.Is(err, apperr.ErrNoCredential) {
		t.Fatalf("错误应是 apperr.ErrNoCredential，实际：%v", err)
	}
	if fake.signCalls != 0 {
		t.Errorf("没有可用 cookie 时不得调用 sidecar，实际 sign=%d", fake.signCalls)
	}
}
