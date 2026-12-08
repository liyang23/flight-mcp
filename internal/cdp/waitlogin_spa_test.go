package cdp

// 本文件覆盖 item 22 的缺陷：**落地页 URL 在 SPA 中变化**时，`waitLogin` 的
// **路径②** 不得在 owner 动手之前自毁关窗。
//
// 真机复现（第 6 轮真机验证，docs/handoff-item23-live-verify-round6-report.md §8）：
//
//	落地页 https://flight.qunar.com/ ⇒ 302 到 https://www.qunar.com/
//	⇒ 那个首页 **SPA 约 10 s 后自己改一次 URL**
//	⇒ 路径② 的判据「当前 URL 与基线不同 **且** 连续稳定 2 次」在
//	   **owner 动手之前**就成立 ⇒ 工具自毁 ⇒ 对外 login_state_missing
//	   （11 s / 41 s 两轮复现）。
//
// 路径② 的语义是「**登录页走完了**」（PRD §3.7.3：login_state_missing 的触发
// 条件是「登录页走完了，但拿不到登录态」）⇒ 判失败之前要有**证据**，不能只看
// 「URL 变了」。落地页自己的 SPA 变址**不是**证据。
//
// 全程**离线**：用假 CDP 服务（桩件）驱动，不起真浏览器、不触网。
// 桩件里的 cookie 值**全是假值**，不含任何明文凭证。

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/credential"
)

// newSPATestRunner 造一个用假 CDP 服务驱动、**参数可调**的 Runner。
//
// 与 cdp_test.go 的 newTestRunnerSeq 的差别：落地页 URL 与超时可调（本文件要
// 覆盖「落地页本身不重定向」与「及时判成功」两种场景）。
func newSPATestRunner(t *testing.T, cookieSeq [][]map[string]any, pageURLs []string, loginURL string, timeout time.Duration) *Runner {
	t.Helper()
	r := &Runner{opts: Options{
		ChromePath:      "/fake/chrome",
		Port:            0, // 由 pickPort 现选
		PortLimit:       DefaultPortLimit,
		ProfileParent:   t.TempDir(),
		Timeout:         timeout,
		PollInterval:    20 * time.Millisecond,
		EndpointTimeout: 3 * time.Second,
		LoginURL:        loginURL,
	}}
	r.launch = func(ctx context.Context, chromePath string, args []string) (func(), error) {
		port := 0
		for _, a := range args {
			if strings.HasPrefix(a, "--remote-debugging-port=") {
				port, _ = strconv.Atoi(strings.TrimPrefix(a, "--remote-debugging-port="))
			}
		}
		f := startFakeCDPSeq(t, port, cookieSeq, pageURLs)
		return func() { f.close() }, nil
	}
	return r
}

// anonCookies 造一份「匿名态」cookie（**不含**任何登录态标志）。
func anonCookies() []map[string]any {
	return []map[string]any{fakeCookie("qfuid", "FAKE-QFUID-0002")}
}

// assertNotSelfDestructed 断言：流程**没有**因为落地页变址而自毁。
//
// 两条断言缺一不可：
//
//   - 不是 login_state_missing —— 自毁时对外就是这个错误Type（缺陷的症状）；
//   - 是 login_abandoned —— owner 什么都没做 ⇒ 流程应当**等满**无活动超时
//     才如实报「登录没有完成」（PRD §3.7.3 的 login_abandoned）。
func assertNotSelfDestructed(t *testing.T, err error, elapsed time.Duration, timeout time.Duration) {
	t.Helper()
	if err == nil {
		t.Fatal("匿名态不该判登录成功")
	}
	if errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("落地页 SPA 变址不得判 login_state_missing（自毁），实际 = %v", err)
	}
	if !errors.Is(err, apperr.ErrLoginAbandoned) {
		t.Fatalf("owner 没动手 ⇒ 应当是 login_abandoned（等满无活动超时），实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", got)
	}
	// 等满超时（而不是提前收摊）⇒ 至少走过 timeout - 一个轮询周期。
	if elapsed < timeout-100*time.Millisecond {
		t.Fatalf("应当等满无活动超时（%s）才收工，实际只用了 %s ⇒ 提前自毁了", timeout, elapsed)
	}
}

// TestRunSPAURLChurnOnRedirectTargetDoesNotSelfDestruct 覆盖本次缺陷的**原样复现**：
//
// 落地页 https://flight.qunar.com/ 被 302 到 https://www.qunar.com/，那个首页
// **SPA 约 10 s 后自己改一次 URL**（真机实测：SPA 会给自己加 `_firstScreen` /
// `_gogokid` 之类参数）⇒ 变址后**连续稳定 2 次**（旧路径② 的命中条件）⇒
// owner 还没动手，工具就自毁并对外报 login_state_missing。
//
// 现在必须：**不判** login_state_missing，流程继续等 owner（owner 什么都不做 ⇒
// 最后是 login_abandoned）。
func TestRunSPAURLChurnOnRedirectTargetDoesNotSelfDestruct(t *testing.T) {
	timeout := 300 * time.Millisecond
	pageURLs := []string{
		"https://flight.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
	}
	r := newSPATestRunner(t, [][]map[string]any{anonCookies()}, pageURLs, DefaultLoginURL, timeout)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	assertNotSelfDestructed(t, err, time.Since(start), timeout)
}

// TestRunSPAURLPathChurnOnRedirectTargetDoesNotSelfDestruct 覆盖同一缺陷的**另一种
// 形态**：SPA 不只是加参数，还把 **path 段**也改了（www.qunar.com/ →
// www.qunar.com/home）⇒ 「URL 变了且稳定 2 次」同样在 owner 动手之前成立。
//
// 判据必须能区分「**用户**离开了登录页」与「**那个站点自己的 SPA** 改了地址」：
// 浏览器已经被 302 甩到**别的站点**（host 与工具打开的落地页不同）⇒ 那里的
// URL 变化不是用户离开登录页的证据 ⇒ 不得自毁。
func TestRunSPAURLPathChurnOnRedirectTargetDoesNotSelfDestruct(t *testing.T) {
	timeout := 300 * time.Millisecond
	pageURLs := []string{
		"https://flight.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/home",
		"https://www.qunar.com/home",
		"https://www.qunar.com/home",
	}
	r := newSPATestRunner(t, [][]map[string]any{anonCookies()}, pageURLs, DefaultLoginURL, timeout)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	assertNotSelfDestructed(t, err, time.Since(start), timeout)
}

// TestRunSPAURLChurnOnLandingHostDoesNotSelfDestruct 覆盖**落地页自己**（不重定向）
// 的 SPA 变址：只差 query / fragment 的两个 URL 是**同一个文档**（SPA 用
// pushState / replaceState 换地址）⇒ 不能当成「离开了登录页」。
//
// 这一条把「同 host 的参数级变址」单独钉住：landingHost 与落地页一致 ⇒ 不能靠
// 「站点不同」这道门挡住它 ⇒ 必须靠「换没换页」这道门。
func TestRunSPAURLChurnOnLandingHostDoesNotSelfDestruct(t *testing.T) {
	timeout := 300 * time.Millisecond
	pageURLs := []string{
		"https://www.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
	}
	r := newSPATestRunner(t, [][]map[string]any{anonCookies()}, pageURLs, "https://www.qunar.com/", timeout)
	start := time.Now()
	_, err := r.Run(context.Background(), channelid.QunarList)
	assertNotSelfDestructed(t, err, time.Since(start), timeout)
}

// TestRunRealLoginAfterSPAURLChurnStillSucceeds 覆盖**正向用例**：放宽不得过头。
//
// 落地页照样 302、SPA 照样改 URL（而且改到**稳定 2 次** = 旧路径② 的命中条件），
// 之后 owner **真的登成了**（cookie 出现齐备的登录态标志）⇒ 仍须**及时**判成功
// （不是等满无活动超时）。
func TestRunRealLoginAfterSPAURLChurnStillSucceeds(t *testing.T) {
	timeout := 5 * time.Second
	loginState := append(anonCookies(), fakeLoginStateCookies(".qunar.com")...)
	cookieSeq := [][]map[string]any{
		anonCookies(),
		anonCookies(),
		anonCookies(),
		anonCookies(),
		anonCookies(),
		loginState,
	}
	pageURLs := []string{
		"https://flight.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
		"https://www.qunar.com/?_firstScreen=1&_gogokid=12",
	}
	r := newSPATestRunner(t, cookieSeq, pageURLs, DefaultLoginURL, timeout)
	start := time.Now()
	got, err := r.Run(context.Background(), channelid.QunarList)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("真登录完成后应当判成功：%v", err)
	}
	if !credential.HasQunarLoginState(got, listPageHost) {
		t.Fatalf("返回的 cookie 里应当有齐备的登录态标志，实际 = %d 条", len(got))
	}
	// 「及时」：不能因为放宽而变成永远等不到 —— 必须远早于无活动超时。
	if elapsed >= timeout {
		t.Fatalf("真登录完成后应当**及时**判成功，实际用了 %s（超时阈值 %s）", elapsed, timeout)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("真登录完成后的判定太慢：%s", elapsed)
	}
}

// TestRunLoginSuccessLandedOneTickLate 覆盖**标志晚一步落进 cookie 列表**的正向
// 场景：登录成功后浏览器换页（落地页站点内的真实换页）⇒ 路径② 会命中，但标志
// cookie 比这一帧的跳转**晚一步**进 cookie 列表。
//
// 只看循环开头那份快照 ⇒ 会把「刚登成」误判成「没拿到登录态」⇒ 必须**再取一次**
// cookie 重判（与路径① 同口径，item 22 第 1 期复核 P2-1）。
func TestRunLoginSuccessLandedOneTickLate(t *testing.T) {
	timeout := 300 * time.Millisecond
	loginState := append(anonCookies(), fakeLoginStateCookies(".qunar.com")...)
	cookieSeq := [][]map[string]any{
		anonCookies(),
		anonCookies(),
		anonCookies(),
		anonCookies(),
		loginState,
	}
	pageURLs := []string{
		"https://flight.qunar.com/",
		"https://flight.qunar.com/",
		"https://flight.qunar.com/flightlist",
		"https://flight.qunar.com/flightlist",
		"https://flight.qunar.com/flightlist",
	}
	r := newSPATestRunner(t, cookieSeq, pageURLs, DefaultLoginURL, timeout)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err != nil {
		t.Fatalf("标志晚一步落进 cookie 列表时**不得**判失败：%v", err)
	}
	if !credential.HasQunarLoginState(got, listPageHost) {
		t.Fatalf("返回的 cookie 里应当有齐备的登录态标志，实际 = %d 条", len(got))
	}
}

// TestRunPathChangeOnLandingSiteStillStateMissing 锁住**另一半**：放宽不得把
// 路径② 整个废掉。
//
// 工具打开的落地页 https://flight.qunar.com/ 上，用户**换了一个页面**
// （path 段变了，且仍在落地页那个站点上）⇒ 旧判据把这当成「登录页走完了」⇒
// login_state_missing。这条行为（item 22 第 1 期复核 P2-1 修过）不许回归。
func TestRunPathChangeOnLandingSiteStillStateMissing(t *testing.T) {
	timeout := 300 * time.Millisecond
	pageURLs := []string{
		"https://flight.qunar.com/",
		"https://flight.qunar.com/",
		"https://flight.qunar.com/flightlist",
		"https://flight.qunar.com/flightlist",
		"https://flight.qunar.com/flightlist",
	}
	r := newSPATestRunner(t, [][]map[string]any{anonCookies()}, pageURLs, DefaultLoginURL, timeout)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("落地页站点内换页仍应是 login_state_missing，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
	}
}
