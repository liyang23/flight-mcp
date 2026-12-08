package credential

// 本文件覆盖「登录态标志 cookie」的判定。
//
// ⚠️ 夹具里的 cookie **值全是假值**（`FAKE-*`），不含任何明文凭证。

import "testing"

// fakeLoginStateCookies 造一份「登录态标志家族齐备」的假 cookie 名单。
//
// ⚠️ 只造**名字**与**域**，值一律假值。
func fakeLoginStateCookies(domain string) []CookiePair {
	out := make([]CookiePair, 0, len(QunarLoginStateCookieNames))
	for i, name := range QunarLoginStateCookieNames {
		out = append(out, CookiePair{
			Name:   name,
			Value:  "FAKE-LOGINSTATE-" + name,
			Domain: domain,
			Path:   "/",
		})
		_ = i
	}
	return out
}

// TestHasQunarLoginState_FamilyComplete 覆盖：标志家族**齐备**且域覆盖 host ⇒ 判登录态。
func TestHasQunarLoginState_FamilyComplete(t *testing.T) {
	const host = "m.flight.qunar.com"
	if !HasQunarLoginState(fakeLoginStateCookies(".qunar.com"), host) {
		t.Fatal("标志家族齐备且域覆盖列表页 host 时应判有登录态")
	}
	// 域是列表页 host 本身 ⇒ 覆盖 ⇒ 同样算。
	if !HasQunarLoginState(fakeLoginStateCookies(host), host) {
		t.Fatal("域等于列表页 host 时应判有登录态")
	}
}

// TestHasQunarLoginState_MissingOneFamily 覆盖：少一条 ⇒ **不算**登录态。
//
// 这是本次修复的核心闸门：登录成功判据必须锚在**真·登录态标志**上，
// 少一条就可能被上游判成未登录 ⇒ 如实报缺，而不是判成功。
func TestHasQunarLoginState_MissingOneFamily(t *testing.T) {
	const host = "m.flight.qunar.com"
	for _, drop := range QunarLoginStateCookieNames {
		cookies := make([]CookiePair, 0, len(QunarLoginStateCookieNames))
		for _, ck := range fakeLoginStateCookies(".qunar.com") {
			if ck.Name == drop {
				continue
			}
			cookies = append(cookies, ck)
		}
		if HasQunarLoginState(cookies, host) {
			t.Errorf("缺 %s 时不应判有登录态", drop)
		}
	}
}

// TestHasQunarLoginState_OutOfScopeDomain 覆盖：标志 cookie 的域**不覆盖**列表页 host
// ⇒ 不算（它压根不会被发往列表请求，上游也认不到）。
//
// 匿名访问 passport.qunar.com 会带一条**匿名** JSESSIONID；同理，
// 把标志 cookie 放在兄弟子域上也不该被当成登录态。
func TestHasQunarLoginState_OutOfScopeDomain(t *testing.T) {
	const host = "m.flight.qunar.com"
	for _, domain := range []string{
		"passport.qunar.com",
		"user.qunar.com",
		".log.flight.qunar.com",
		"mpassport.huazhu.com",
		"m.huazhu.com",
		"", // 域为空 = 域未知
	} {
		if HasQunarLoginState(fakeLoginStateCookies(domain), host) {
			t.Errorf("域 %q 不覆盖列表页 host，不该判有登录态", domain)
		}
	}
}

// TestHasQunarLoginState_AnonymousBaseline 覆盖：**匿名态**的 cookie 名单不算登录态。
//
// 真机实测（docs/item23-live-verify-round2-report.md §5.3）：匿名态只有
// QN1 / QN300 / QN99 三条 ⇒ 标志家族 0 条 ⇒ 必须判「无登录态」。
func TestHasQunarLoginState_AnonymousBaseline(t *testing.T) {
	const host = "m.flight.qunar.com"
	anonymous := []CookiePair{
		{Name: "QN1", Value: "FAKE-QN1", Domain: ".qunar.com", Path: "/"},
		{Name: "QN300", Value: "FAKE-QN300", Domain: ".qunar.com", Path: "/"},
		{Name: "QN99", Value: "FAKE-QN99", Domain: ".qunar.com", Path: "/"},
	}
	if HasQunarLoginState(anonymous, host) {
		t.Fatal("匿名态的 cookie 名单不该判有登录态")
	}
}

// TestHasQunarLoginState_EmptyInput 覆盖：空名单 / 空 host ⇒ 不算。
func TestHasQunarLoginState_EmptyInput(t *testing.T) {
	if HasQunarLoginState(nil, "m.flight.qunar.com") {
		t.Error("空 cookie 名单不该判有登录态")
	}
	if HasQunarLoginState(fakeLoginStateCookies(".qunar.com"), "") {
		t.Error("host 为空时不该判有登录态")
	}
}
