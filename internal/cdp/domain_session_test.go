package cdp

import (
	"context"
	"errors"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/credential"
)

// 本文件覆盖「登录成功判据**按域**判定」这条修复（真机第二轮的假成功根因，
// 见 docs/item23-live-verify-round2-report.md §1.3 / §6.1）。
//
// 全程**离线**：用假 CDP 服务（桩件）驱动，不起真浏览器、不触网。
// 桩件里的 cookie 值**全是假值**，不含任何明文凭证。

// fakeCookieInDomain 造一条**指定域**的假 cookie。
func fakeCookieInDomain(name, value, domain string) map[string]any {
	return map[string]any{
		"name":     name,
		"value":    value,
		"domain":   domain,
		"path":     "/",
		"secure":   true,
		"httpOnly": true,
	}
}

// TestLoginSucceededRequiresQunarDomain 覆盖①②③：登录成功判据必须**按域**。
//
//   - **外域** `JSESSIONID`（mpassport.huazhu.com）**不算**会话 ⇒ 不判成功；
//   - **外域** `_gc_usr_id_*` **不算**登录态标志；
//   - **域合格**（`.qunar.com` / `user.qunar.com`）**算**。
func TestLoginSucceededRequiresQunarDomain(t *testing.T) {
	cases := []struct {
		name    string
		cookies []credential.CookiePair
		// wantSawLoginPage 是「曾观测到登录页」时的判定结果。
		wantSawLoginPage bool
		// wantNoLoginPage 是「没观测到登录页」时的判定结果（靠登录态标志兜）。
		wantNoLoginPage bool
	}{
		{
			name: "外域 JSESSIONID 不算会话（曾观测到登录页也不行）",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-OUTER", Domain: "mpassport.huazhu.com"},
			},
			wantSawLoginPage: false,
			wantNoLoginPage:  false,
		},
		{
			name: "外域 _gc_usr_id_* 不算登录态标志（没观测到登录页时兜不住）",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-INNER", Domain: ".qunar.com"},
				{Name: "_gc_usr_id_cs0_d0_sec0_part0", Value: "FAKE-LOGINSTATE-OUTER", Domain: "m.huazhu.com"},
			},
			// 会话本身域合格 ⇒ 观测到过登录页时判成功（判据是「且」关系）。
			wantSawLoginPage: true,
			// 登录态标志外域 ⇒ **兜不住** ⇒ 没观测到登录页时不判成功。
			wantNoLoginPage: false,
		},
		{
			name: "域合格的 JSESSIONID + 域合格的登录态标志 ⇒ 算",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-INNER", Domain: ".qunar.com"},
				{Name: "_gc_usr_id_cs0_d0_sec0_part0", Value: "FAKE-LOGINSTATE-INNER", Domain: "user.qunar.com"},
			},
			wantSawLoginPage: true,
			wantNoLoginPage:  true,
		},
		{
			name: "域合格的 JSESSIONID 单独一条（曾观测到登录页）⇒ 算",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-INNER", Domain: "user.qunar.com"},
			},
			wantSawLoginPage: true,
			// 没有登录态标志 ⇒ 不看登录页就不算成功。
			wantNoLoginPage: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := loginSucceeded(c.cookies, true); got != c.wantSawLoginPage {
				t.Errorf("loginSucceeded(曾观测到登录页) = %v，期望 %v", got, c.wantSawLoginPage)
			}
			if got := loginSucceeded(c.cookies, false); got != c.wantNoLoginPage {
				t.Errorf("loginSucceeded(没观测到登录页) = %v，期望 %v", got, c.wantNoLoginPage)
			}
		})
	}
}

// TestLoginSucceededSharesCredentialDomainScope 覆盖④：internal/cdp 的判据与
// internal/credential 的域口径**共用同一套**（同一个函数、同一结论）。
func TestLoginSucceededSharesCredentialDomainScope(t *testing.T) {
	const inner = "user.qunar.com"
	const outer = "mpassport.huazhu.com"

	// 共享口径：credential.DomainInScope 说是域区内的，cdp 的判据就认。
	if !credential.DomainInScope(inner, credential.QunarRootDomain) {
		t.Fatalf("域合格（%s）应当落在去哪儿域区内", inner)
	}
	// 域合格的会话 + 域合格的登录态标志 ⇒ 不看登录页也判成功。
	if loginSucceeded([]credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-INNER", Domain: inner},
		{Name: "_gc_usr_id_cs0_d0_sec0_part0", Value: "FAKE-LOGINSTATE-INNER", Domain: inner},
	}, false) != true {
		t.Error("域合格的会话 + 域合格的登录态标志应当判成功")
	}
	if credential.DomainInScope(outer, credential.QunarRootDomain) {
		t.Fatalf("外域（%s）不该落在去哪儿域区内", outer)
	}
	if loginSucceeded([]credential.CookiePair{
		{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-OUTER", Domain: outer},
	}, true) != false {
		t.Error("外域的 JSESSIONID 不得判成功")
	}
}

// TestRunOuterDomainSessionIsNotSuccess 覆盖①的端到端形态：浏览器里只有**外域**
// 的 JSESSIONID 与登录态标志 ⇒ **不判登录成功**（假成功的入口被堵住）。
//
// 页面 URL 一直不变（用户压根没去登录）⇒ 最终是 login_abandoned
// （既有失败类与逐字文案，**不新造**）。
func TestRunOuterDomainSessionIsNotSuccess(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{
			fakeCookieInDomain("JSESSIONID", "FAKE-JSESSIONID-OUTER", "mpassport.huazhu.com"),
			fakeCookieInDomain("_gc_usr_id_cs0_d0_sec0_part0", "FAKE-LOGINSTATE-OUTER", "m.huazhu.com"),
		}},
		[]string{"https://flight.qunar.com/"}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err == nil {
		t.Fatalf("外域 cookie 不得判登录成功，实际返回了 %d 条 cookie", len(got))
	}
	if errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("页面 URL 一直没变，不该判 login_state_missing，实际 = %v", err)
	}
	if !errors.Is(err, apperr.ErrLoginAbandoned) {
		t.Fatalf("应当是 login_abandoned（无活动超时），实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", got)
	}
}

// TestRunReturnsFreshSnapshotAfterCriteriaMet 覆盖⑥：判据满足后返回的 cookie
// 快照必须是**重新取的那一份**（含刚种下的会话 cookie），不是判据满足前的旧快照。
//
// 桩件的 cookie 时间线：第 2 格出现域合格的会话 cookie（判据在此满足），
// 第 3 格多出一条 `QN621`（页面在会话落定之后才种下）⇒ 返回的快照必须含它。
func TestRunReturnsFreshSnapshotAfterCriteriaMet(t *testing.T) {
	parent := t.TempDir()
	cookieSeq := [][]map[string]any{
		{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		{
			fakeCookie("qfuid", "FAKE-QFUID-0002"),
			fakeCookieInDomain("JSESSIONID", "FAKE-JSESSIONID-INNER", ".qunar.com"),
			fakeCookieInDomain("_gc_usr_id_cs0_d0_sec0_part0", "FAKE-LOGINSTATE-INNER", ".qunar.com"),
		},
		{
			fakeCookie("qfuid", "FAKE-QFUID-0002"),
			fakeCookieInDomain("JSESSIONID", "FAKE-JSESSIONID-INNER", ".qunar.com"),
			fakeCookieInDomain("_gc_usr_id_cs0_d0_sec0_part0", "FAKE-LOGINSTATE-INNER", ".qunar.com"),
			fakeCookieInDomain("QN621", "FAKE-QN621-LATE", ".qunar.com"),
		},
	}
	r, _, _ := newTestRunnerSeq(t, cookieSeq, []string{"https://flight.qunar.com/"}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err != nil {
		t.Fatalf("登录应当成功：%v", err)
	}
	names := make(map[string]bool, len(got))
	for _, c := range got {
		names[c.Name] = true
	}
	if !names["JSESSIONID"] {
		t.Fatalf("返回的快照里必须有会话 cookie，实际 = %d 条", len(got))
	}
	if !names["QN621"] {
		t.Errorf("返回的快照必须是判据满足后**重新取**的那一份（含刚落定的 QN621），实际 cookie = %v", names)
	}
}

// TestRunSessionMustSettleBeforeTimeout 覆盖「判据在等待窗口内一直不满足 ⇒
// 如实失败」：外域会话不算 ⇒ 沿用既有失败类（login_state_missing）与逐字文案。
//
// 页面走过登录页再回到业务页、但**始终没有域合格的会话 cookie** ⇒ login_state_missing。
func TestRunSessionMustSettleBeforeTimeout(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{
			fakeCookieInDomain("JSESSIONID", "FAKE-JSESSIONID-OUTER", "mpassport.huazhu.com"),
		}},
		[]string{
			"https://passport.qunar.com/",
			"https://passport.qunar.com/",
			"https://flight.qunar.com/",
		}, parent)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("应当是 login_state_missing，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
	}
}
