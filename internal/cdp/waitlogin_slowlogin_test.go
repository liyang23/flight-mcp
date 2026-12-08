package cdp

// 本文件覆盖 item 22 第 2 期：**owner 正在慢慢登录期间，工具不得自毁**。
//
// 真机事实（第 6 轮真机验证，docs/handoff-item23-live-verify-round6-report.md §8）：
//
//	owner 的去哪儿登录是**手机号 + 滑块 + 短信验证码**，服务**不填表、不解滑块、
//	不读短信** ⇒ owner 可能登录很久（远超过 41 秒）；
//	而落地页默认的 https://flight.qunar.com/ **匿名访问会 302 到没有登录表单的
//	https://www.qunar.com/** ⇒ 「打开登录页 → owner 自行登录」这条链**走不通**
//	⇒ 落地页必须改成去哪儿 passport 登录页。
//
// 本期把「**登录页走完了**」（PRD §3.7.3 login_state_missing 的触发条件）
// 从「看到登录页之后落到业务页」改成「看到登录页之后落到业务页 **且** 有证据
// 表明 owner 不再在登录」⇒ 证据门：
//
//	门A：还有打开着的登录流程页（主页面或**别的标签/弹窗**）；
//	门B：这一轮轮询里 owner 好像还在动（cookie 变了 / 页面地址变了）；
//	门C：安静够久（超过宽限期 grace = min(等待窗口/4, 30 秒)）。
//
// 全程**离线**：用假 CDP 服务（桩件）驱动，不起真浏览器、不触网。
// 桩件里的 cookie 值**全是假值**，不含任何明文凭证。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/credential"
)

// newSlowLoginRunner 造一个「慢登录」场景专用的 Runner（参数全可调）。
//
// 与 newSPATestRunner 的差别：① cookie 时间线、页面地址时间线都自备；
// ② 可设**常驻的额外标签**（多标签 / 弹窗场景）；③ 超时与轮询周期可调。
func newSlowLoginRunner(t *testing.T, cookieSeq [][]map[string]any, pageURLs []string, extraTargets []string, loginURL string, timeout, poll time.Duration) *Runner {
	t.Helper()
	r := &Runner{opts: Options{
		ChromePath:      "/fake/chrome",
		Port:            0, // 由 pickPort 现选
		PortLimit:       DefaultPortLimit,
		ProfileParent:   t.TempDir(),
		Timeout:         timeout,
		PollInterval:    poll,
		EndpointTimeout: 3 * time.Second,
		LoginURL:        loginURL,
	}}
	r.launch = func(ctx context.Context, chromePath string, args []string) (func(), error) {
		port := 0
		for _, a := range args {
			if strings.HasPrefix(a, "--remote-debugging-port=") {
				_, _ = fmt.Sscanf(strings.TrimPrefix(a, "--remote-debugging-port="), "%d", &port)
			}
		}
		f := startFakeCDPSeq(t, port, cookieSeq, pageURLs)
		if len(extraTargets) > 0 {
			f.setExtraTargets(extraTargets)
		}
		return func() { f.close() }, nil
	}
	return r
}

// anonCookiesAt 造一份「匿名态」cookie（**不含**任何登录态标志），
// value 里带上序号 ⇒ 每格指纹不同 ⇒ 可用来模拟「owner 还在动」。
func anonCookiesAt(i int) []map[string]any {
	return []map[string]any{fakeCookie("qfuid", fmt.Sprintf("FAKE-QFUID-%04d", i))}
}

// assertStillWaiting 断言：流程**没有**自毁（在等 owner，不是判失败）。
//
// 断言两条：
//   - 不是 login_state_missing —— 自毁时对外就是这个 errorType（缺陷的症状）；
//   - 是 login_abandoned —— owner 什么都没做完 ⇒ 流程应当**等满**无活动超时
//     才如实报「登录没有完成」（PRD §3.7.3 的 login_abandoned）。
func assertStillWaiting(t *testing.T, err error, elapsed, timeout time.Duration) {
	t.Helper()
	if err == nil {
		t.Fatal("匿名态不该判登录成功")
	}
	if errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("owner 还在登录 ⇒ 不得判 login_state_missing（自毁），实际 = %v", err)
	}
	if !errors.Is(err, apperr.ErrLoginAbandoned) {
		t.Fatalf("owner 没做完 ⇒ 应当是 login_abandoned（等满无活动超时），实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", got)
	}
	// 等满超时（而不是提前收摊）⇒ 至少走过 timeout - 一个轮询周期。
	if elapsed < timeout-100*time.Millisecond {
		t.Fatalf("应当等满无活动超时（%s）才收工，实际只用了 %s ⇒ 提前自毁了", timeout, elapsed)
	}
}

// TestRunOwnerSlowLoginOnForeignHostDoesNotSelfDestruct 覆盖 PM 要求的
// **case ①**：owner 慢慢登录（正在解滑块 / 收短信）时，工具**不得**自毁。
//
// 关键点：短信校验 / 滑块 / 风控页的 URL **不含 "login"**，而且常在**别的 host**
// （这里取 captcha.qunar.com）⇒ 只认 isLoginURL 的旧判据会把它当成「业务页」
// ⇒ 旧逻辑在 owner 正输验证码时就判 login_state_missing（自毁）。
//
// 现在必须：主页面还在登录流程里 ⇒ **不判失败**，等满无活动超时 ⇒ login_abandoned。
func TestRunOwnerSlowLoginOnForeignHostDoesNotSelfDestruct(t *testing.T) {
	timeout := 400 * time.Millisecond
	pageURLs := []string{
		"https://passport.qunar.com/passport/login.jsp",
		"https://passport.qunar.com/passport/login.jsp",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
	}
	r := newSlowLoginRunner(t, [][]map[string]any{anonCookiesAt(1)}, pageURLs, nil,
		PassportLoginURL, timeout, 20*time.Millisecond)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	assertStillWaiting(t, err, time.Since(start), timeout)
}

// TestRunOwnerSlowLoginWithLoginTabOpenDoesNotSelfDestruct 覆盖**多标签 / 弹窗**
// 场景：owner 在**另一个标签**里登录（主标签已经落到业务页）。
//
// 光看主标签会以为「登录页走完了」⇒ 旧逻辑自毁（login_state_missing）。
// 现在：「还有打开着的登录流程页」也是「owner 可能还在登录」的证据（门A）。
func TestRunOwnerSlowLoginWithLoginTabOpenDoesNotSelfDestruct(t *testing.T) {
	timeout := 400 * time.Millisecond
	pageURLs := []string{
		"https://passport.qunar.com/passport/login.jsp",
		"https://flight.qunar.com/",
		"https://flight.qunar.com/",
		"https://flight.qunar.com/",
	}
	extra := []string{"https://passport.qunar.com/passport/login.jsp"}
	r := newSlowLoginRunner(t, [][]map[string]any{anonCookiesAt(1)}, pageURLs, extra,
		PassportLoginURL, timeout, 20*time.Millisecond)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	assertStillWaiting(t, err, time.Since(start), timeout)
}

// TestRunOwnerActivityOnBusinessPageDelaysFailure 覆盖**门B**：owner 已经回到
// 业务页、但**还在动**（cookie 在变 —— 页面还在跑、还在种 cookie）⇒ 不得提前失败。
//
// 旧逻辑：登录页一走完就立刻判 login_state_missing（≈ 落业务页后的**第一次**轮询）。
// 现在：owner 还有动静 ⇒ 继续等；等动静停了、安静够久，才判失败。
func TestRunOwnerActivityOnBusinessPageDelaysFailure(t *testing.T) {
	timeout := 600 * time.Millisecond
	poll := 20 * time.Millisecond
	// cookie 时间线：每一格指纹都不同 ⇒ 每一轮都算「owner 还在动」。
	cookieSeq := make([][]map[string]any, 0, 12)
	for i := 0; i < 12; i++ {
		cookieSeq = append(cookieSeq, anonCookiesAt(i))
	}
	pageURLs := []string{
		"https://passport.qunar.com/passport/login.jsp",
		"https://passport.qunar.com/passport/login.jsp",
		"https://flight.qunar.com/",
		"https://flight.qunar.com/",
	}
	r := newSlowLoginRunner(t, cookieSeq, pageURLs, nil,
		PassportLoginURL, timeout, poll)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("匿名态不该判登录成功")
	}
	// 判失败仍然只能是 login_state_missing（登录页确实走完了、只是没拿到标志）。
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("应当是 login_state_missing，实际 = %v", err)
	}
	// 关键：owner 还有动静的那段时间里**不得**判失败。
	// 动静持续 ≈ 12 格 × 一个轮询周期 ≈ 240ms ⇒ 失败必须明显晚于这个时刻
	// （旧逻辑在落业务页后的第一次轮询就失败，≈ 40ms）。
	if elapsed < 250*time.Millisecond {
		t.Fatalf("owner 还有动静时不得提前判失败，实际 %s 就失败了", elapsed)
	}
}

// TestRunLoginPageFinishedWithoutFlagsStillStateMissing 覆盖 PM 要求的
// **case ②**：登录页**真的走完了**（落到业务页）、但 8 条登录态标志仍缺
// ⇒ **仍然**判 login_state_missing。
//
// 这一条是「放宽不得过头」的另一半：证据门只在「owner 可能还在登录」时兜住，
// 登录页确实走完了 ⇒ 如实报「登录页走完了，但拿不到登录态标志」
// （PRD §3.7.3 login_state_missing 行）。
func TestRunLoginPageFinishedWithoutFlagsStillStateMissing(t *testing.T) {
	timeout := 400 * time.Millisecond
	pageURLs := []string{
		"https://passport.qunar.com/passport/login.jsp",
		"https://passport.qunar.com/passport/login.jsp",
		"https://flight.qunar.com/",
		"https://flight.qunar.com/",
	}
	r := newSlowLoginRunner(t, [][]map[string]any{anonCookiesAt(1)}, pageURLs, nil,
		PassportLoginURL, timeout, 20*time.Millisecond)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	elapsed := time.Since(start)
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("登录页走完了但拿不到标志 ⇒ 应当是 login_state_missing，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
	}
	// 宽限期（门C）要生效：不得在落业务页后的**第一次**轮询就失败。
	if elapsed < graceFor(timeout) {
		t.Fatalf("应当先过宽限期（%s）再判失败，实际 %s 就失败了", graceFor(timeout), elapsed)
	}
	// 也不得拖成 login_abandoned（宽限期必须短于等待窗口）。
	if elapsed >= timeout {
		t.Fatalf("不得等满无活动超时才收工（应当判 login_state_missing），实际 = %s", elapsed)
	}
}

// TestRunSlowLoginThenRealLoginSucceeds 覆盖**正向用例**：放宽不得过头。
//
// owner 在滑块 / 短信校验页上慢慢登录（那几帧 URL 不含 "login"、host 也不是
// passport），最后**真的登成**（8 条标志 cookie 齐备）⇒ 必须判成功。
//
// 旧逻辑：在滑块页那一帧就自毁了（login_state_missing）⇒ 登录根本等不到。
func TestRunSlowLoginThenRealLoginSucceeds(t *testing.T) {
	timeout := 3 * time.Second
	loginState := append(anonCookiesAt(0), fakeLoginStateCookies(".qunar.com")...)
	cookieSeq := [][]map[string]any{
		anonCookiesAt(1),
		anonCookiesAt(2),
		anonCookiesAt(3),
		anonCookiesAt(4),
		anonCookiesAt(5),
		loginState,
	}
	pageURLs := []string{
		"https://passport.qunar.com/passport/login.jsp",
		"https://passport.qunar.com/passport/login.jsp",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
	}
	r := newSlowLoginRunner(t, cookieSeq, pageURLs, nil,
		PassportLoginURL, timeout, 20*time.Millisecond)
	start := time.Now()
	got, err := r.Run(context.Background(), channelid.QunarList)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("owner 慢慢登录并登成 ⇒ 应当判成功：%v", err)
	}
	if !credential.HasQunarLoginState(got, listPageHost) {
		t.Fatalf("返回的 cookie 里应当有齐备的登录态标志，实际 = %d 条", len(got))
	}
	if elapsed >= timeout {
		t.Fatalf("登成后应当**及时**判成功，实际用了 %s（超时阈值 %s）", elapsed, timeout)
	}
}

// TestNewRunnerLandsOnPassportLoginPage 锁住**落地页**这件事（Task A）：
//
// 生产默认落地页必须是**去哪儿 passport 登录页**（手机号 + 滑块 + 短信验证码）
// —— 默认的 flight.qunar.com/ 匿名访问会 302 到没有登录表单的首页，
// 「打开登录页 → owner 自行登录」这条链走不通。
//
// 同时锁住：DefaultLoginURL（业务页落地页）**不许**被改 —— 既有用例拿它当
// 「业务页落地页」覆盖路径② 的判据。
func TestNewRunnerLandsOnPassportLoginPage(t *testing.T) {
	r := NewRunner(config.Config{})
	if r.opts.LoginURL != PassportLoginURL {
		t.Fatalf("生产默认落地页 = %q，期望 passport 登录页 %q", r.opts.LoginURL, PassportLoginURL)
	}
	if !strings.Contains(PassportLoginURL, "passport.qunar.com") {
		t.Fatalf("passport 登录页 URL 应当落在 passport.qunar.com，实际 = %q", PassportLoginURL)
	}
	if DefaultLoginURL != "https://flight.qunar.com/" {
		t.Fatalf("DefaultLoginURL（业务页落地页）不许改，实际 = %q", DefaultLoginURL)
	}
}

// TestInLoginFlowCoversNonLoginURLs 锁住「**还在登录中**」的判据覆盖面：
//
//   - URL 含 "login" / 是 passport 登录页 ⇒ 登录流程；
//   - URL **不含** "login"、但 host 在登录流程域名单里（滑块 / 短信校验 / 风控，
//     常在别的 host）⇒ **也**算登录流程；
//   - 业务页（flight.qunar.com / m.flight.qunar.com / www.qunar.com）⇒ 不算。
func TestInLoginFlowCoversNonLoginURLs(t *testing.T) {
	loginFlow := []string{
		"https://passport.qunar.com/passport/login.jsp",
		"https://flight.qunar.com/login?from=nav",
		"https://captcha.qunar.com/captcha/verify?ticket=FAKE-TICKET",
		"https://user.qunar.com/user/info",
		"https://rmcsdf.qunar.com/rmcsdf/web",
	}
	for _, u := range loginFlow {
		if !inLoginFlow(u) {
			t.Errorf("%q 应当算「还在登录中」", u)
		}
	}
	business := []string{
		"https://flight.qunar.com/",
		"https://m.flight.qunar.com/flightlist",
		"https://www.qunar.com/",
	}
	for _, u := range business {
		if inLoginFlow(u) {
			t.Errorf("%q 是业务页，不该算「还在登录中」", u)
		}
	}
}

// TestGraceForStaysUnderTimeout 锁住**宽限期**与**等待窗口**的关系：
//
// 宽限期必须**短于**等待窗口 ⇒ 「宽限期没过、无活动超时先到」不会发生
// ⇒ PRD §3.7.3 两条失败分支的触发条件都还得成立（login_state_missing 仍可达）。
//
// 生产口径（等待窗口 5 分钟，PRD §3.7.3 login_abandoned 行「默认 5 分钟无活动
// 即判定放弃」）⇒ 宽限期 = min(5min/4, 30s) = 30s。
func TestGraceForStaysUnderTimeout(t *testing.T) {
	if g := graceFor(DefaultTimeout); g != graceMax {
		t.Fatalf("生产宽限期 = %s，期望 %s（窗口 %s 的四分之一被上限截断）", g, graceMax, DefaultTimeout)
	}
	if g := graceFor(DefaultTimeout); g >= DefaultTimeout {
		t.Fatalf("宽限期 %s 必须短于等待窗口 %s", g, DefaultTimeout)
	}
	if g := graceFor(300 * time.Millisecond); g != 75*time.Millisecond {
		t.Fatalf("短窗口的宽限期 = %s，期望 75ms（窗口的四分之一）", g)
	}
	if g := graceFor(300 * time.Millisecond); g >= 300*time.Millisecond {
		t.Fatalf("宽限期 %s 必须短于等待窗口 300ms", g)
	}
}
