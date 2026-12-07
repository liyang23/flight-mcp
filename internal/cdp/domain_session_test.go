package cdp

// 本文件覆盖「登录成功判据」这条修复。
//
// 判据锚在**真·登录态标志**上：`.qunar.com` 上的 8 条
// （`_s` / `_t` / `_v` / `_q` / `_i` / `_vi` / `csrfToken` / `fid`）。
// 真机证据（**只记 cookie 名，不记值**）：
//
//   - 真登录成功：8 条**齐备**（docs/handoff-item23-live-verify-round4-report.md
//     §5.1 / §5.2；第三轮同形）；
//   - 匿名态：一条都没有（docs/item23-live-verify-round2-report.md §5.3）；
//   - 登录失败态（旧凭证）：一条都没有（同上 §6.1）。
//
// 旧判据（「域合格的 JSESSIONID」且「曾观测到登录页 或 域合格的 `_gc_*`」）两处都错：
// ① 匿名访问 passport.qunar.com 就有**域内**的 `JSESSIONID` ⇒ 假成功；
// ② `_gc_usr_id_*` / `_gc_s_*` 是**外域华住**的标志，真去哪儿会话里一条都没有 ⇒
// 真成功被判失败。
//
// 全程**离线**：用假 CDP 服务（桩件）驱动，不起真浏览器、不触网。
// 桩件里的 cookie 值**全是假值**，不含任何明文凭证。

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/credential"
)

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

// fakeLoginStateCookies 造一份「登录态标志家族齐备」的假 cookie 名单。
//
// ⚠️ 值全是假值；只造名字与域。
func fakeLoginStateCookies(domain string) []map[string]any {
	out := make([]map[string]any, 0, len(credential.QunarLoginStateCookieNames))
	for _, name := range credential.QunarLoginStateCookieNames {
		out = append(out, fakeCookieInDomain(name, "FAKE-LOGINSTATE-"+name, domain))
	}
	return out
}

// pairsOf 把假 cookie 名单转成 credential.CookiePair（供判据函数直接调用）。
func pairsOf(cookies []map[string]any) []credential.CookiePair {
	out := make([]credential.CookiePair, 0, len(cookies))
	for _, c := range cookies {
		out = append(out, credential.CookiePair{
			Name:   fmt.Sprint(c["name"]),
			Value:  fmt.Sprint(c["value"]),
			Domain: fmt.Sprint(c["domain"]),
			Path:   fmt.Sprint(c["path"]),
		})
	}
	return out
}

// TestLoginSucceededRequiresRealLoginState 覆盖判据本身（逐条）：

// - **匿名** passport 的 `JSESSIONID`（域落在去哪儿域区内）⇒ **不算成功**；
// - 外域（huazhu）的 `JSESSIONID` ⇒ 不算成功；
// - 外域（huazhu）的 `_gc_usr_id_*` ⇒ 不算成功（那是外域的标志，不是去哪儿的）；
// - 标志家族**齐备**且域覆盖列表页 host ⇒ 算成功；
// - 标志家族**少一条** ⇒ 不算成功；
// - 标志家族齐备但域**不覆盖**列表页 host（passport./user.）⇒ 不算成功。
func TestLoginSucceededRequiresRealLoginState(t *testing.T) {
	oneMarkerMissing := fakeLoginStateCookies(".qunar.com")
	oneMarkerMissing = oneMarkerMissing[1:] // 少一条标志

	cases := []struct {
		name    string
		cookies []credential.CookiePair
		want    bool
	}{
		{
			name: "匿名 passport 的 JSESSIONID（域在去哪儿域区内）⇒ 不算成功",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-ANON", Domain: "passport.qunar.com"},
			},
			want: false,
		},
		{
			name: "外域 JSESSIONID ⇒ 不算成功",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-OUTER", Domain: "mpassport.huazhu.com"},
			},
			want: false,
		},
		{
			name: "外域 _gc_usr_id_* ⇒ 不算成功（那是外域的标志）",
			cookies: []credential.CookiePair{
				{Name: "JSESSIONID", Value: "FAKE-JSESSIONID-INNER", Domain: ".qunar.com"},
				{Name: "_gc_usr_id_cs0_d0_sec0_part0", Value: "FAKE-LOGINSTATE-OUTER", Domain: "m.huazhu.com"},
			},
			want: false,
		},
		{
			name:    "标志家族齐备且域覆盖列表页 host ⇒ 算成功",
			cookies: pairsOf(fakeLoginStateCookies(".qunar.com")),
			want:    true,
		},
		{
			name:    "标志家族少一条 ⇒ 不算成功",
			cookies: pairsOf(oneMarkerMissing),
			want:    false,
		},
		{
			name:    "标志家族齐备但域是 passport.qunar.com ⇒ 不算成功",
			cookies: pairsOf(fakeLoginStateCookies("passport.qunar.com")),
			want:    false,
		},
		{
			name:    "标志家族齐备但域是 user.qunar.com ⇒ 不算成功",
			cookies: pairsOf(fakeLoginStateCookies("user.qunar.com")),
			want:    false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := loginSucceeded(c.cookies); got != c.want {
				t.Errorf("loginSucceeded = %v，期望 %v", got, c.want)
			}
		})
	}
}

// TestLoginSucceededUsesCredentialDomainScope 覆盖：cdp 的判据与 internal/credential
// 的域口径**共用同一套**（同一个函数、同一结论）—— 标志 cookie 的域必须
// **覆盖列表页 host**（credential.DomainCoversHost），而不是「落在去哪儿域区内」。
func TestLoginSucceededUsesCredentialDomainScope(t *testing.T) {
	const host = "m.flight.qunar.com"
	if !credential.DomainCoversHost(".qunar.com", host) {
		t.Fatalf("根域 cookie 应当覆盖列表页 host")
	}
	if !loginSucceeded(pairsOf(fakeLoginStateCookies(".qunar.com"))) {
		t.Error("覆盖列表页 host 的标志家族应当判成功")
	}
	// 兄弟子域**不覆盖**列表页 host ⇒ 上游收不到 ⇒ 不算登录态。
	if credential.DomainCoversHost("passport.qunar.com", host) {
		t.Fatalf("passport 子域不覆盖列表页 host")
	}
	if loginSucceeded(pairsOf(fakeLoginStateCookies("passport.qunar.com"))) {
		t.Error("不覆盖列表页 host 的标志家族不该判成功")
	}
}

// TestRunAnonymousPassportSessionIsNotSuccess 覆盖**假成功的端到端形态**：
//
// 用户只是**打开过**去哪儿登录页（passport 匿名访问会带一条**域内**的
// `JSESSIONID`）却**没有登成** ⇒ 旧判据会判「登录成功」⇒ 返回的凭证里
// 没有上游认的登录态 ⇒ 上游回 `code=8`。
//
// 现在必须**如实失败**：登录页走完了但没拿到登录态标志 ⇒ login_state_missing。
func TestRunAnonymousPassportSessionIsNotSuccess(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{
			fakeCookieInDomain("JSESSIONID", "FAKE-JSESSIONID-ANON", "passport.qunar.com"),
		}},
		[]string{
			"https://passport.qunar.com/",
			"https://passport.qunar.com/",
			"https://flight.qunar.com/",
		}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err == nil {
		t.Fatalf("匿名 passport 会话不该判登录成功，实际返回了 %d 条 cookie", len(got))
	}
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("应当是 login_state_missing（登录页走完了但没拿到登录态标志），实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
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
// 快照必须是**重新取的那一份**（含刚种下的标志 cookie），不是判据满足前的旧快照。
//
// 桩件的 cookie 时间线：第 2 格出现齐备的标志 cookie（判据在此满足），
// 第 3 格多出一条 `QN621`（页面在会话落定之后才种下）⇒ 返回的快照必须含它。
func TestRunReturnsFreshSnapshotAfterCriteriaMet(t *testing.T) {
	parent := t.TempDir()
	cookieSeq := [][]map[string]any{
		{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		append([]map[string]any{
			fakeCookie("qfuid", "FAKE-QFUID-0002"),
			fakeCookie("JSESSIONID", "FAKE-JSESSIONID-INNER"),
		}, fakeLoginStateCookies(".qunar.com")...),
		append(
			append([]map[string]any{
				fakeCookie("qfuid", "FAKE-QFUID-0002"),
				fakeCookie("JSESSIONID", "FAKE-JSESSIONID-INNER"),
			}, fakeLoginStateCookies(".qunar.com")...),
			fakeCookie("QN621", "FAKE-QN621-LATE"),
		),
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
// 页面走过登录页再回到业务页、但**始终没有登录态标志** ⇒ login_state_missing。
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
