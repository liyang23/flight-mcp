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

	mu       sync.Mutex
	cookies  []map[string]any
	pageURLs []string
	urlIdx   int
}

// startFakeCDP 在 127.0.0.1:port 上起一个假 CDP 服务。
func startFakeCDP(t *testing.T, port int, cookies []map[string]any, pageURLs []string) *fakeCDP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("假 CDP 服务监听失败：%v", err)
	}
	f := &fakeCDP{ln: ln, port: port, cookies: cookies, pageURLs: pageURLs}
	go f.serve()
	return f
}

func (f *fakeCDP) close() {
	_ = f.ln.Close()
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
		list := make([]map[string]any, 0, len(f.cookies))
		list = append(list, f.cookies...)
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
		return map[string]any{"id": cmd.ID, "result": map[string]any{
			"targetInfos": []map[string]any{{"type": "page", "url": url}},
		}}
	default:
		return map[string]any{"id": cmd.ID, "error": map[string]any{"code": -32601, "message": "method not found"}}
	}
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

// newTestRunner 造一个用假 CDP 服务驱动的 Runner。
func newTestRunner(t *testing.T, cookies []map[string]any, pageURLs []string, profileParent string) (*Runner, *fakeCDP, *[]string) {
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
		f := startFakeCDP(t, port, cookies, pageURLs)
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

// TestRunSuccess 覆盖登录成功：抓到含 JSESSIONID 的 cookie 就返回。
func TestRunSuccess(t *testing.T) {
	parent := t.TempDir()
	cookies := []map[string]any{
		fakeCookie("JSESSIONID", "FAKE-JSESSIONID-0001"),
		fakeCookie("qfuid", "FAKE-QFUID-0002"),
	}
	r, _, launched := newTestRunner(t, cookies, []string{"https://flight.qunar.com/"}, parent)
	got, err := r.Run(context.Background(), channelid.QunarList)
	if err != nil {
		t.Fatalf("登录应当成功：%v", err)
	}
	if !credential.HasSessionCookie(got) {
		t.Fatalf("返回的 cookie 里应当有 JSESSIONID，实际 = %d 条", len(got))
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
func TestRunLoginStateMissingWithoutLoginPageFrame(t *testing.T) {
	parent := t.TempDir()
	r, _, _ := newTestRunner(t, []map[string]any{fakeCookie("qfuid", "FAKE-QFUID-0002")},
		[]string{"https://flight.qunar.com/", "https://flight.qunar.com/flightlist"}, parent)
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
