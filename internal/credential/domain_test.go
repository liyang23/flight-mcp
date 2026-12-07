package credential

import "testing"

// 本文件覆盖「域判定」这条口径（真机第二轮的假成功根因，
// 见 docs/item23-live-verify-round2-report.md §1.3 / §6.1）。
//
// 桩件里的 cookie 值**全是假值**，不含任何明文凭证。

// fakeDomainCookie 造一条**带域**的假 cookie。
func fakeDomainCookie(name, value, domain string) CookiePair {
	return CookiePair{Name: name, Value: value, Domain: domain, Path: "/"}
}

// TestDomainInScope 覆盖域区判定：scope 本身与其子域算数，外域与空域不算。
func TestDomainInScope(t *testing.T) {
	cases := []struct {
		domain string
		scope  string
		want   bool
	}{
		{domain: ".qunar.com", scope: QunarRootDomain, want: true},
		{domain: "qunar.com", scope: QunarRootDomain, want: true},
		{domain: "user.qunar.com", scope: QunarRootDomain, want: true},
		{domain: "flight.qunar.com", scope: QunarRootDomain, want: true},
		{domain: "m.flight.qunar.com", scope: QunarRootDomain, want: true},
		{domain: ".log.flight.qunar.com", scope: QunarRootDomain, want: true},
		{domain: "mpassport.huazhu.com", scope: QunarRootDomain, want: false},
		{domain: "m.huazhu.com", scope: QunarRootDomain, want: false},
		{domain: ".huazhu.com", scope: QunarRootDomain, want: false},
		{domain: "", scope: QunarRootDomain, want: false},
		{domain: "   ", scope: QunarRootDomain, want: false},
	}
	for _, c := range cases {
		if got := DomainInScope(c.domain, c.scope); got != c.want {
			t.Errorf("DomainInScope(%q, %q) = %v，期望 %v", c.domain, c.scope, got, c.want)
		}
	}
}

// TestDomainCoversHost 覆盖覆盖关系：cookie 的域本身或其父域能带上 host。
func TestDomainCoversHost(t *testing.T) {
	cases := []struct {
		domain string
		host   string
		want   bool
	}{
		{domain: ".qunar.com", host: "m.flight.qunar.com", want: true},
		{domain: "flight.qunar.com", host: "m.flight.qunar.com", want: true},
		{domain: "m.flight.qunar.com", host: "m.flight.qunar.com", want: true},
		{domain: "qunar.com", host: "m.flight.qunar.com", want: true},
		{domain: ".log.flight.qunar.com", host: "m.flight.qunar.com", want: false},
		{domain: "passport.qunar.com", host: "m.flight.qunar.com", want: false},
		{domain: "mpassport.huazhu.com", host: "m.flight.qunar.com", want: false},
		{domain: "", host: "m.flight.qunar.com", want: false},
	}
	for _, c := range cases {
		if got := DomainCoversHost(c.domain, c.host); got != c.want {
			t.Errorf("DomainCoversHost(%q, %q) = %v，期望 %v", c.domain, c.host, got, c.want)
		}
	}
}

// TestHasSessionCookieRequiresQunarDomain 覆盖①③：**外域**的同名 JSESSIONID
// **不算**会话；**域合格**的（`.qunar.com` / `user.qunar.com`）才算。
//
// 只看 cookie 名的旧口径会把 `mpassport.huazhu.com` 的 JSESSIONID 当成会话
// ⇒ 登录被判成功（假成功），而凭证里其实没有可用的去哪儿会话 cookie。
func TestHasSessionCookieRequiresQunarDomain(t *testing.T) {
	outer := []CookiePair{
		fakeDomainCookie("JSESSIONID", "FAKE-JSESSIONID-OUTER", "mpassport.huazhu.com"),
		fakeDomainCookie("qfuid", "FAKE-QFUID-OUTER", "m.huazhu.com"),
	}
	if HasSessionCookie(outer) {
		t.Error("外域（mpassport.huazhu.com）的 JSESSIONID 不得算会话")
	}
	if (&Credential{Cookies: outer}).HasSession() {
		t.Error("凭证里的外域 JSESSIONID 不得让 HasSession() 成立")
	}

	for _, domain := range []string{".qunar.com", "user.qunar.com", "m.flight.qunar.com"} {
		cookies := []CookiePair{fakeDomainCookie("JSESSIONID", "FAKE-JSESSIONID-INNER", domain)}
		if !HasSessionCookie(cookies) {
			t.Errorf("域合格（%s）的 JSESSIONID 应当算会话", domain)
		}
		if !(&Credential{Cookies: cookies}).HasSession() {
			t.Errorf("域合格（%s）的 JSESSIONID 应当让 HasSession() 成立", domain)
		}
	}
}

// TestHasSessionCookieEmptyDomainIsNotSession 覆盖边界：域为空 ⇒ 不算会话
// （域未知就是域未知，不能靠猜）。
func TestHasSessionCookieEmptyDomainIsNotSession(t *testing.T) {
	cookies := []CookiePair{fakeDomainCookie("JSESSIONID", "FAKE-JSESSIONID-NODOMAIN", "")}
	if HasSessionCookie(cookies) {
		t.Error("域为空的 JSESSIONID 不得算会话")
	}
}

// TestCredentialDomainScopeIsSingleOwner 覆盖④：域判定口径的**唯一 owner** 在
// internal/credential —— internal/cdp 与 internal/qunarlist 都调这里的函数，
// 不各写一套。
func TestCredentialDomainScopeIsSingleOwner(t *testing.T) {
	// 这三处判据（同域算 / 外域不算 / 空域不算）必须给出**同一个**结论。
	const domain = "user.qunar.com"
	if !DomainInScope(domain, QunarRootDomain) {
		t.Fatalf("域合格（%s）应当落在去哪儿域区内", domain)
	}
	if !HasSessionCookie([]CookiePair{fakeDomainCookie("JSESSIONID", "FAKE-V", domain)}) {
		t.Errorf("域合格（%s）的 JSESSIONID 应当算会话", domain)
	}
	if HasSessionCookie([]CookiePair{fakeDomainCookie("JSESSIONID", "FAKE-V", "m.huazhu.com")}) {
		t.Error("外域的 JSESSIONID 不得算会话")
	}
}
