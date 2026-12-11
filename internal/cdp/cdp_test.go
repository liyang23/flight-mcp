package cdp

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/credential"
)

// —— 假 CDP 服务 ——
//
// 本轮**不启动真浏览器**：用一个假 CDP 服务（HTTP 的 /json/version + 一条 WebSocket
// 命令通道）顶替浏览器，验证流程判定与错误分支。

// cdpCommand 是假服务收到的一条命令。
type cdpCommand struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
}

// fakeCDP 是假 CDP 服务。
type fakeCDP struct {
	ln   net.Listener
	port int

	mu sync.Mutex
	// cookieSeq 是 **cookie 时间线**：每次取 cookie 走一格，走完后保持最后一格。
	cookieSeq [][]map[string]any
	cookieIdx int
	pageURLs  []string
	urlIdx    int
	// extraTargets 是**常驻**的额外页签（多标签 / 弹窗场景）。
	// 空 = 只有主页面（既有行为不变）。
	extraTargets []string
}

// startFakeCDP 在 127.0.0.1:port 上起一个假 CDP 服务（cookie 全程不变）。
func startFakeCDP(t *testing.T, port int, cookies []map[string]any, pageURLs []string) *fakeCDP {
	t.Helper()
	return startFakeCDPSeq(t, port, [][]map[string]any{cookies}, pageURLs)
}

// startFakeCDPSeq 起一个带 **cookie 时间线** 的假 CDP 服务。
func startFakeCDPSeq(t *testing.T, port int, cookieSeq [][]map[string]any, pageURLs []string) *fakeCDP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("假 CDP 服务监听失败：%v", err)
	}
	f := &fakeCDP{ln: ln, port: port, cookieSeq: cookieSeq, pageURLs: pageURLs}
	go f.serve()
	return f
}

func (f *fakeCDP) close() {
	_ = f.ln.Close()
}

// setExtraTargets 设常驻的额外页签（多标签 / 弹窗场景）。
//
// 加锁写：respond 读同一个字段时也持锁 ⇒ 竞态检测器干净。
func (f *fakeCDP) setExtraTargets(urls []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.extraTargets = urls
}

func (f *fakeCDP) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeCDP) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.URL.Path == "/json/version" {
		body := fmt.Sprintf(`{"webSocketDebuggerUrl":"ws://127.0.0.1:%d/devtools/browser/fake"}`, f.port)
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
		return
	}
	key := req.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
	for {
		payload, err := readMaskedFrame(br)
		if err != nil {
			return
		}
		var cmd cdpCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			return
		}
		out, err := json.Marshal(f.respond(cmd))
		if err != nil {
			return
		}
		if err := writeUnmaskedFrame(conn, out); err != nil {
			return
		}
	}
}

// respond 造一条命令应答。
func (f *fakeCDP) respond(cmd cdpCommand) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch cmd.Method {
	case "Storage.getCookies":
		current := f.cookiesAt()
		list := make([]map[string]any, 0, len(current))
		list = append(list, current...)
		return map[string]any{"id": cmd.ID, "result": map[string]any{"cookies": list}}
	case "Target.getTargets":
		url := ""
		if len(f.pageURLs) > 0 {
			idx := f.urlIdx
			if idx >= len(f.pageURLs) {
				idx = len(f.pageURLs) - 1
			}
			url = f.pageURLs[idx]
			f.urlIdx++
		}
		targets := []map[string]any{{"type": "page", "url": url}}
		// extraTargets：常驻的额外页签（多标签 / 弹窗场景）。
		for _, extra := range f.extraTargets {
			targets = append(targets, map[string]any{"type": "page", "url": extra})
		}
		return map[string]any{"id": cmd.ID, "result": map[string]any{
			"targetInfos": targets,
		}}
	default:
		return map[string]any{"id": cmd.ID, "error": map[string]any{"code": -32601, "message": "method not found"}}
	}
}

// cookiesAt 取 cookie 时间线的当前这一格（走完后保持最后一格）。
func (f *fakeCDP) cookiesAt() []map[string]any {
	if len(f.cookieSeq) == 0 {
		return nil
	}
	idx := f.cookieIdx
	if idx >= len(f.cookieSeq) {
		idx = len(f.cookieSeq) - 1
	}
	f.cookieIdx++
	return f.cookieSeq[idx]
}

// readMaskedFrame 读一帧客户端帧（客户端帧必须掩码）。
func readMaskedFrame(br *bufio.Reader) ([]byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(br, head[:]); err != nil {
		return nil, err
	}
	masked := head[1]&0x80 != 0
	length := uint64(head[1] & 0x7f)
	switch length {
	case 126:
		var buf [2]byte
		if _, err := io.ReadFull(br, buf[:]); err != nil {
			return nil, err
		}
		length = uint64(binary.BigEndian.Uint16(buf[:]))
	case 127:
		var buf [8]byte
		if _, err := io.ReadFull(br, buf[:]); err != nil {
			return nil, err
		}
		length = binary.BigEndian.Uint64(buf[:])
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			return nil, err
		}
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(br, payload); err != nil {
			return nil, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return payload, nil
}

// writeUnmaskedFrame 写一帧服务端帧（服务端帧不掩码）。
func writeUnmaskedFrame(conn net.Conn, payload []byte) error {
	head := []byte{0x81}
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, byte(n))
	case n <= 0xffff:
		head = append(head, 126, byte(n>>8), byte(n))
	default:
		head = append(head, 127)
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(n))
		head = append(head, buf[:]...)
	}
	if _, err := conn.Write(append(head, payload...)); err != nil {
		return err
	}
	return nil
}

// —— 用例 ——

// fakeCookie 造一条假 cookie（**禁止**用真实凭证）。
func fakeCookie(name, value string) map[string]any {
	return map[string]any{
		"name":     name,
		"value":    value,
		"domain":   ".qunar.com",
		"path":     "/",
		"secure":   true,
		"httpOnly": true,
	}
}

// newTestRunner 造一个用假 CDP 服务驱动的 Runner（cookie 全程不变）。
func newTestRunner(t *testing.T, cookies []map[string]any, pageURLs []string, profileParent string) (*Runner, *fakeCDP, *[]string) {
	t.Helper()
	return newTestRunnerSeq(t, [][]map[string]any{cookies}, pageURLs, profileParent)
}

// newTestRunnerSeq 造一个 **cookie 时间线** 驱动的 Runner：
// 每轮轮询取 cookie 走时间线的下一格（走完后保持最后一格）。
func newTestRunnerSeq(t *testing.T, cookieSeq [][]map[string]any, pageURLs []string, profileParent string) (*Runner, *fakeCDP, *[]string) {
	t.Helper()
	r := &Runner{opts: Options{
		ChromePath:      "/fake/chrome",
		Port:            0, // 由 pickPort 现选
		PortLimit:       DefaultPortLimit,
		ProfileParent:   profileParent,
		Timeout:         300 * time.Millisecond,
		PollInterval:    20 * time.Millisecond,
		EndpointTimeout: 3 * time.Second,
		LoginURL:        DefaultLoginURL,
	}}
	var launched []string
	r.launch = func(ctx context.Context, chromePath string, args []string) (func(), error) {
		launched = append(launched, strings.Join(args, " "))
		port := 0
		for _, a := range args {
			if strings.HasPrefix(a, "--remote-debugging-port=") {
				port, _ = strconv.Atoi(strings.TrimPrefix(a, "--remote-debugging-port="))
			}
		}
		f := startFakeCDPSeq(t, port, cookieSeq, pageURLs)
		return func() { f.close() }, nil
	}
	return r, nil, &launched
}

// argValue 取启动参数里的某个值。
func argValue(args string, key string) string {
	for _, field := range strings.Fields(args) {
		if strings.HasPrefix(field, key) {
			return strings.TrimPrefix(field, key)
		}
	}
	return ""
}

// TestRunSuccess 覆盖登录成功：抓到**齐备的登录态标志 cookie**（8 条家族，
// 域覆盖列表页 host）就返回。
//
// （成功判据锚在**真·登录态标志**上：匿名访问 passport.qunar.com 就会带一条
// **域内**的 `JSESSIONID`，拿它当判据会把匿名会话判成登录成功 ⇒ 假成功，
// 见 loginSucceeded。）
func TestRunSuccess(t *testing.T) {
	parent := t.TempDir()
	cookies := append([]map[string]any{
		fakeCookie("JSESSIONID", "FAKE-JSESSIONID-0001"),
		fakeCookie("qfuid", "FAKE-QFUID-0002"),
	}, fakeLoginStateCookies(".qunar.com")...)
	r, _, launched := newTestRunner(t, cookies, []string{"https://flight.qunar.com/"}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err != nil {
		t.Fatalf("登录应当成功：%v", err)
	}
	if !credential.HasQunarLoginState(got, listPageHost) {
		t.Fatalf("返回的 cookie 里应当有齐备的登录态标志，实际 = %d 条", len(got))
	}
	if len(*launched) != 1 {
		t.Fatalf("浏览器应当只被启动一次，实际 = %d 次", len(*launched))
	}
	args := (*launched)[0]
	// C-9：CDP 端口只绑回环。
	if !strings.Contains(args, "--remote-debugging-address=127.0.0.1") {
		t.Fatalf("启动参数里必须显式绑定回环地址，实际 = %s", args)
	}
	// C-10：profile 落在仓库外，且用完即删。
	profile := argValue(args, "--user-data-dir=")
	if profile == "" {
		t.Fatalf("启动参数里必须有 --user-data-dir，实际 = %s", args)
	}
	if strings.HasPrefix(profile, repoRoot(t)) {
		t.Fatalf("临时 profile 不得落在仓库内：%s", profile)
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatalf("临时 profile 必须用完即删，实际仍存在：%s", profile)
	}
	// 2026-12-11 真机取证修：登录窗口**不得**恢复用户上次的浏览会话
	// （否则弹窗里会带出与本次登录无关的历史站点）。
	if !strings.Contains(args, "--restore-last-session=false") {
		t.Fatalf("启动参数里必须显式禁止恢复上次会话，实际 = %s", args)
	}
}

// TestRunLoginStateMissing 覆盖 login_state_missing：登录页走完了却没拿到 JSESSIONID。
func TestRunLoginStateMissing(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunner(t, []map[string]any{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		[]string{"https://passport.qunar.com/", "https://flight.qunar.com/"}, parent)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("应当是 login_state_missing，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
	}
}

// TestRunLoginAbandoned 覆盖 login_abandoned：等待超时没有任何变化。
func TestRunLoginAbandoned(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunner(t, nil, []string{"https://passport.qunar.com/"}, parent)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginAbandoned) {
		t.Fatalf("应当是 login_abandoned，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", got)
	}
}

// TestRunLoginStateMissingWithoutLoginPageFrame 覆盖 P2-1：初始 URL **不含** "login"
// （默认打开的 https://flight.qunar.com/）、轮询只返回业务页时，不得因为没抓到中间
// 那帧 passport 页就把 login_state_missing 误判成 login_abandoned。
//
// （假服务的时间线里落地页**连续出现两次**才切走：基线 URL 现在要「稳定后才记」
// ——同一个 URL 连续观测到 ≥2 次才算稳定，见 waitLogin 的 initialURL 注释。）
func TestRunLoginStateMissingWithoutLoginPageFrame(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunner(t, []map[string]any{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		[]string{
			"https://flight.qunar.com/",
			"https://flight.qunar.com/",
			"https://flight.qunar.com/flightlist",
		}, parent)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("应当是 login_state_missing，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
	}
}

// TestRunLoginAbandonedWhenPageNeverLeft 锁住新判据的另一半：页面自始至终没离开过
// 初始 URL（用户压根没去登录）⇒ 仍然是 login_abandoned，不是 login_state_missing。
func TestRunLoginAbandonedWhenPageNeverLeft(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunner(t, []map[string]any{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		[]string{"https://flight.qunar.com/"}, parent)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginAbandoned) {
		t.Fatalf("应当是 login_abandoned，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", got)
	}
}

// —— 真机登录轮暴露的两个缺陷（派工：docs/handoff-item23-login-flow-fix.md）——

// TestRunTransientRedirectNotStateMissing 覆盖缺陷 1：匿名打开落地页被去哪儿 302 到
// 别的地址（真机实测 t+0.0s 是 flight.qunar.com、t+1.0s 已是 www.qunar.com，落地页
// 只存活约 1 秒）⇒ **不得**因为「URL 变了」就判 login_state_missing，流程要继续等
// 人工登录，最后拿到登录态才算成功。
//
// 旧判定下这条用例是红的：第 1 次轮询把 flight 记成初始 URL，第 2 次轮询 URL 变了
// ⇒ 直接收摊 login_state_missing。
func TestRunTransientRedirectNotStateMissing(t *testing.T) {
	parent := t.TempDir()
	// cookie 时间线：前三轮只有匿名 cookie，第四轮用户完成登录（带登录态标志 cookie）。
	cookieSeq := [][]map[string]any{
		{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		{
			fakeCookie("qfuid", "FAKE-QFUID-0002"),
			fakeCookie("JSESSIONID", "FAKE-JSESSIONID-0001"),
		},
	}
	cookieSeq[3] = append(cookieSeq[3], fakeLoginStateCookies(".qunar.com")...)
	// URL 时间线：落地页只存活一轮就被 302 走，之后稳定在重定向目标上。
	pageURLs := []string{
		"https://flight.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/",
		"https://www.qunar.com/",
	}
	r, _, _ := newTestRunnerSeq(t, cookieSeq, pageURLs, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err != nil {
		t.Fatalf("瞬态重定向不该判失败，流程应当继续等到人工登录成功：%v", err)
	}
	if !credential.HasQunarLoginState(got, listPageHost) {
		t.Fatalf("返回的 cookie 里应当有齐备的登录态标志，实际 = %d 条", len(got))
	}
}

// TestRunLoginStateMissingAfterSawLoginPage 覆盖路径① 不回归：轮询观测到过登录页
// URL、现在落在业务页、且没有会话 ⇒ login_state_missing（item 22 第 1 期复核 P2-1
// 修过的行为不许回归）。
func TestRunLoginStateMissingAfterSawLoginPage(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{fakeCookie("qfuid", "FAKE-QFUID-0002")}},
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

// TestRunAnonymousSessionIsNotSuccess 覆盖缺陷 2：只有 JSESSIONID、没有登录态标志
// cookie、且**从未**观测到登录页 ⇒ **不判成功**
// （passport.qunar.com 匿名访问就会带 JSESSIONID，否则会拿到「匿名会话」的假成功）。
func TestRunAnonymousSessionIsNotSuccess(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{
			fakeCookie("JSESSIONID", "FAKE-JSESSIONID-0001"),
			fakeCookie("qfuid", "FAKE-QFUID-0002"),
		}},
		[]string{
			"https://flight.qunar.com/",
			"https://flight.qunar.com/",
			"https://flight.qunar.com/",
		}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err == nil {
		t.Fatalf("匿名会话（只有 JSESSIONID）不该判成功，实际返回了 %d 条 cookie", len(got))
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

// TestRunSuccessWithRealLoginState 覆盖：标志家族**齐备**⇒ 判成功
// （哪怕从没观测到登录页 —— 标志本身就是登录态的证据）。
func TestRunSuccessWithRealLoginState(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{append([]map[string]any{
			fakeCookie("JSESSIONID", "FAKE-JSESSIONID-0001"),
		}, fakeLoginStateCookies(".qunar.com")...)},
		[]string{"https://flight.qunar.com/"}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err != nil {
		t.Fatalf("齐备的登录态标志 cookie 应当判成功：%v", err)
	}
	if !credential.HasQunarLoginState(got, listPageHost) {
		t.Fatalf("返回的 cookie 里应当有齐备的登录态标志，实际 = %d 条", len(got))
	}
}

// TestRunSawLoginPageWithAnonymousSessionIsNotSuccess 覆盖**假成功**的另一种形态：
//
// 轮询观测到过登录页（用户打开过 passport）**且** 有一条**域内**的 `JSESSIONID`
// ⇒ 旧判据会判「登录成功」，但用户其实**没登成**（passport 匿名访问就带这条
// `JSESSIONID`）⇒ 返回的凭证上游不认 ⇒ `code=8`。
//
// 现在必须**如实失败**（login_state_missing），不许把匿名会话当成登录成功。
func TestRunSawLoginPageWithAnonymousSessionIsNotSuccess(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{
			fakeCookieInDomain("JSESSIONID", "FAKE-JSESSIONID-ANON", "passport.qunar.com"),
			fakeCookie("qfuid", "FAKE-QFUID-0002"),
		}},
		[]string{
			"https://passport.qunar.com/",
			"https://passport.qunar.com/",
			"https://flight.qunar.com/",
		}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err == nil {
		t.Fatalf("观测到登录页 + 匿名 JSESSIONID 不该判成功，实际返回了 %d 条 cookie", len(got))
	}
	if !errors.Is(err, apperr.ErrLoginStateMissing) {
		t.Fatalf("应当是 login_state_missing，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_state_missing" {
		t.Fatalf("errorType = %q，期望 login_state_missing", got)
	}
}

// TestRunLoginAbandonedOnNoActivity 覆盖无活动超时：cookie 集合一直没变、页面也没
// 变化 ⇒ login_abandoned。
func TestRunLoginAbandonedOnNoActivity(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunnerSeq(t,
		[][]map[string]any{{fakeCookie("qfuid", "FAKE-QFUID-0002")}},
		[]string{"https://flight.qunar.com/"}, parent)
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrLoginAbandoned) {
		t.Fatalf("应当是 login_abandoned，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "login_abandoned" {
		t.Fatalf("errorType = %q，期望 login_abandoned", got)
	}
}

// TestMakeProfileDirRejectsRepoInternalPath 覆盖 P3-1 兜底：profile 目录落在仓库内
// ⇒ 直接报错（临时 profile 不得留在仓库里，C-10）。
func TestMakeProfileDirRejectsRepoInternalPath(t *testing.T) {
	inside := filepath.Join(repoRoot(t), "chrome-profile")
	if _, err := makeProfileDir(inside); err == nil {
		t.Fatal("profile 目录指向仓库内路径时必须报错")
	}
}

// TestProfileDirFromEnvInsideRepoIsRejected 覆盖「环境变量指向仓库内路径 ⇒ 被拒绝」：
// FLIGHT_MCP_CHROME_PROFILE_DIR 可以指向任意路径，运行时必须有兜底。
func TestProfileDirFromEnvInsideRepoIsRejected(t *testing.T) {
	inside := filepath.Join(repoRoot(t), "chrome-profile")
	t.Setenv(config.EnvChromeProfileDir, inside)
	cfg := config.Load()
	if cfg.ChromeProfileDir != inside {
		t.Fatalf("环境变量没生效：%s", cfg.ChromeProfileDir)
	}
	r := NewRunner(cfg)
	if _, err := makeProfileDir(r.opts.ProfileParent); err == nil {
		t.Fatal("环境变量指向仓库内路径时必须被拒绝")
	}
}

// TestRunBrowserUnavailableWhenLaunchFails 覆盖 browser_unavailable：浏览器起不来。
func TestRunBrowserUnavailableWhenLaunchFails(t *testing.T) {
	r := &Runner{opts: Options{
		ChromePath:      "/fake/chrome",
		Port:            0,
		PortLimit:       DefaultPortLimit,
		ProfileParent:   t.TempDir(),
		Timeout:         time.Second,
		PollInterval:    20 * time.Millisecond,
		EndpointTimeout: time.Second,
		LoginURL:        DefaultLoginURL,
	}}
	r.launch = func(ctx context.Context, chromePath string, args []string) (func(), error) {
		return nil, errors.New("启动失败")
	}
	_, err := r.Run(context.Background(), channelid.QunarList)
	if !errors.Is(err, apperr.ErrBrowserUnavailable) {
		t.Fatalf("应当是 browser_unavailable，实际 = %v", err)
	}
	if got := apperr.KindCode(err); got != "browser_unavailable" {
		t.Fatalf("errorType = %q，期望 browser_unavailable", got)
	}
}

// TestPickPortSkipsBusyPorts 覆盖端口顺延：起始端口被占用就顺延，都占着 ⇒ browser_unavailable。
func TestPickPortSkipsBusyPorts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败：%v", err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	got, err := pickPort(port, DefaultPortLimit)
	if err != nil {
		t.Fatalf("应当顺延到下一个端口：%v", err)
	}
	if got == port {
		t.Fatalf("被占用的端口不该被选中：%d", got)
	}
	// 上限：只剩一个可用端口时，只试 1 个 ⇒ 失败。
	if _, err := pickPort(port, 1); err == nil {
		t.Fatal("端口被占满时应当报 browser_unavailable")
	} else if !errors.Is(err, apperr.ErrBrowserUnavailable) {
		t.Fatalf("应当是 browser_unavailable，实际 = %v", err)
	}
}

// repoRoot 返回仓库根目录（测试断言「临时 profile 不在仓库内」用）。
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败：%v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}
