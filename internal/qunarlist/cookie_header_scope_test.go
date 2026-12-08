package qunarlist

// 本文件覆盖「发请求侧的 Cookie 头按 host 收窄」这条修复（item 23 小修）。
//
// 桩件纪律：cookie 值**全是假值**，不含任何明文凭证；
// 断言里只用 cookie **名字**与**域**，值只作为「不许出现在错误文案里」的探针。
//
// 判据的 host 是**上游真实 host**（m.flight.qunar.com），与测试端点无关：
// 测试端点是 httptest 回环地址，但生产路径的请求 host 就是 m.flight.qunar.com
// （见 internal/qunarlist/envelope.go 的 InnerListURL）。

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
)

// mixedDomainCookies 是一份**混合域**的假凭证（去哪儿域区 + 外域 + 空域）。
//
// 域的形态取自真机第二轮实测（docs/item23-live-verify-round2-report.md §1.3 / §6.1）：
// 外域 passport（mpassport.huazhu.com / m.huazhu.com）也会带**同名** cookie
// ⇒ 只按 cookie 名筛选挡不住跨域。
func mixedDomainCookies() []credential.CookiePair {
	return []credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-VALUE", Domain: ".qunar.com", Path: "/"},
		{Name: "QN1", Value: "FAKE-QN1-VALUE", Domain: "flight.qunar.com", Path: "/"},
		{Name: "QN2", Value: "FAKE-QN2-VALUE", Domain: "m.flight.qunar.com", Path: "/"},
		{Name: "OUTER_PASSPORT", Value: "FAKE-OUTER-PASSPORT-VALUE", Domain: "mpassport.huazhu.com", Path: "/"},
		{Name: "OUTER_MOBILE", Value: "FAKE-OUTER-MOBILE-VALUE", Domain: "m.huazhu.com", Path: "/"},
		{Name: "LOG_PAGE", Value: "FAKE-LOG-PAGE-VALUE", Domain: ".log.flight.qunar.com", Path: "/"},
		{Name: "OTHER_SITE", Value: "FAKE-OTHER-SITE-VALUE", Domain: ".example.com", Path: "/"},
		{Name: "NO_DOMAIN", Value: "FAKE-NO-DOMAIN-VALUE", Domain: "", Path: "/"},
		{Name: "BLANK_DOMAIN", Value: "FAKE-BLANK-DOMAIN-VALUE", Domain: "   ", Path: "/"},
	}
}

// cookieNames 解析 Cookie 头，只取 cookie **名字**（不取名字以外的东西）。
func cookieNames(header string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, _, _ := strings.Cut(part, "=")
		out = append(out, strings.TrimSpace(name))
	}
	return out
}

// cookieValues 解析 Cookie 头，只取 cookie **值**（脱敏断言用的探针）。
func cookieValues(header string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		_, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		out = append(out, strings.TrimSpace(value))
	}
	return out
}

// TestCookieHeaderScopedToRequestHost 覆盖派工第 1 条：Cookie 头**按 host 收窄**。
//
// 期望：只有域覆盖 m.flight.qunar.com 的 cookie 进头；外域 cookie 与
// **空域** cookie 一条都不进头（与 scopedSignCookies 同口径）。
//
// 期望集合同时用 **internal/credential.DomainCoversHost**（域判定的唯一 owner）
// 现场算一遍 ⇒ 两处同口径这件事由本用例盯住。
func TestCookieHeaderScopedToRequestHost(t *testing.T) {
	dir := secureTempDir(t)
	cookies := mixedDomainCookies()
	path := writeCredential(t, dir, cookies)

	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fixtureBody(t)))
	}))
	defer srv.Close()

	fake := &fakeSidecar{signOutput: signOutput{Bella: "FAKE-BELLA-VALUE"}}
	adapter := New(Options{CredentialPath: path, Sidecar: fake, Endpoint: srv.URL})
	if _, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	}); err != nil {
		t.Fatalf("正常路径不应报错：%v", err)
	}

	got := cookieNames(gotCookie)
	want := []string{"JSESSIONID", "QN1", "QN2"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Cookie 头的 cookie = %v，期望 %v（只有域覆盖 %s 的进头）", got, want, listPageHost)
	}

	// 外域 / 空域的 cookie 一条都不许进头（含同名 cookie）。
	for _, c := range cookies {
		if c.Name == "JSESSIONID" || c.Name == "QN1" || c.Name == "QN2" {
			continue
		}
		for _, name := range got {
			if name == c.Name {
				t.Errorf("cookie %q（域 %q）不覆盖 %s，不得进 Cookie 头", c.Name, c.Domain, listPageHost)
			}
		}
	}

	// 共享口径：由 credential.DomainCoversHost 现场算出的集合必须与实际发送的一致。
	shared := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if credential.DomainCoversHost(c.Domain, listPageHost) {
			shared = append(shared, c.Name)
		}
	}
	if strings.Join(got, ",") != strings.Join(shared, ",") {
		t.Errorf("实际发送集合 = %v，credential.DomainCoversHost 口径算出的集合 = %v（必须同结论）", got, shared)
	}
}

// TestCookieHeaderMatchesInjectedCookieSet 覆盖派工第 1 条的「同一个集合」：
// 发往上游的 Cookie 头与**注入浏览器**的 cookie 集合是**同一批**（同名字、同顺序）。
func TestCookieHeaderMatchesInjectedCookieSet(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, mixedDomainCookies())

	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fixtureBody(t)))
	}))
	defer srv.Close()

	fake := &fakeSidecar{signOutput: signOutput{Bella: "FAKE-BELLA-VALUE"}}
	adapter := New(Options{CredentialPath: path, Sidecar: fake, Endpoint: srv.URL})
	if _, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	}); err != nil {
		t.Fatalf("正常路径不应报错：%v", err)
	}

	injected := make([]string, 0, len(fake.lastInput.Cookies))
	for _, c := range fake.lastInput.Cookies {
		injected = append(injected, c.Name)
	}
	sent := cookieNames(gotCookie)
	if strings.Join(sent, ",") != strings.Join(injected, ",") {
		t.Errorf("发送集合 = %v，注入集合 = %v（必须是同一个集合）", sent, injected)
	}
}

// echoValuesTransport 是假 RoundTripper（**不触网**）：把请求里**每一条 cookie 的值**
// 回显进错误文案。
//
// 只回显**值**（不带 name= 前缀）⇒ 「Cookie 头整串」这条密文挡不住它
// ⇒ 只有**逐条 cookie 值**进了脱敏集合才挡得住 ⇒ 用例能真正盯住脱敏集合的宽度。
type echoValuesTransport struct{}

// RoundTrip 回显请求里的 cookie 值。
func (echoValuesTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	values := cookieValues(req.Header.Get("Cookie"))
	return nil, errors.New("transport failed, values=" + strings.Join(values, ","))
}

// TestCookieValuesNeverLeakIntoErrorText 覆盖派工第 3 条的「任何 cookie 值都不出现在
// 日志 / 错误里」：上游失败时，错误文案里**不得**出现任何一条实际发出的 cookie 值、
// Bella 或 pre（脱敏集合必须 ⊇ 实际发送集合）。
func TestCookieValuesNeverLeakIntoErrorText(t *testing.T) {
	dir := secureTempDir(t)
	path := writeCredential(t, dir, mixedDomainCookies())
	fake := &fakeSidecar{signOutput: signOutput{
		Bella:   "FAKE-BELLA-VALUE",
		Headers: map[string]string{"pre": "FAKE-PRE-VALUE"},
	}}
	adapter := New(Options{
		CredentialPath: path,
		Sidecar:        fake,
		Endpoint:       "http://127.0.0.1:1",
		HTTPClient:     &http.Client{Transport: echoValuesTransport{}},
	})
	_, err := adapter.Query(context.Background(), price.QueryRequest{
		Dep: "北京", Arr: "上海", Dates: []string{"2026-12-20"},
	})
	if err == nil {
		t.Fatal("上游失败时应当返回错误")
	}
	text := err.Error()
	secrets := []string{
		"FAKE-JSESSIONID-VALUE", "FAKE-QN1-VALUE", "FAKE-QN2-VALUE",
		"FAKE-BELLA-VALUE", "FAKE-PRE-VALUE",
	}
	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Errorf("错误文案里出现了明文 %q：%s", secret, text)
		}
	}
	if !strings.Contains(text, "[已脱敏]") {
		t.Errorf("错误文案应当出现脱敏占位符：%s", text)
	}
}

// TestCookieSecretsCoverSentValues 盯住「脱敏集合 ⊇ 实际发送集合」这条不变量
// （派工第 2 条）：Cookie 头整串与**每一条** cookie 的值都必须在脱敏集合里，
// 且值出现在文本里时确实会被替换成占位符。
func TestCookieSecretsCoverSentValues(t *testing.T) {
	cookies := []signCookie{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-VALUE", Domain: ".qunar.com", Path: "/"},
		{Name: "QN1", Value: "FAKE-QN1-VALUE", Domain: ".qunar.com", Path: "/"},
	}
	secrets := cookieSecrets(cookies)
	has := func(want string) bool {
		for _, s := range secrets {
			if s == want {
				return true
			}
		}
		return false
	}
	for _, c := range cookies {
		if !has(c.Value) {
			t.Errorf("脱敏集合缺 cookie %q 的值", c.Name)
		}
	}
	if !has(cookieHeader(cookies)) {
		t.Error("脱敏集合缺 Cookie 头整串")
	}
	// 脱敏确实生效。
	text := "upstream said " + cookies[0].Value
	got := scrubSecrets(text, secrets)
	if strings.Contains(got, cookies[0].Value) {
		t.Errorf("cookie 值没有被脱敏：%s", got)
	}
	if !strings.Contains(got, "[已脱敏]") {
		t.Errorf("脱敏后应出现占位符：%s", got)
	}
}
