// Package cdp 实现「服务自己起浏览器 → 用户在弹出页面完成去哪儿登录 → 抓 cookie →
// 关浏览器删临时 profile」的 CDP 登录流程（PRD §3.7）。
//
// 硬约束（不可放宽）：
//
//   - CDP 端口只监听 127.0.0.1；端口被占用时顺延，最多试 10 个，都不行 ⇒ browser_unavailable（C-9）。
//   - 临时 profile 落在**仓库外**，流程结束（成功或失败）即删（C-10）。
//   - cookie 明文只在本进程内存里流转；日志与错误里**不得**出现明文或片段（C-3 / C-4）。
//   - 本包**不触网**：只连本机回环上的 CDP 端点，不请求任何上游。
package cdp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/credential"
)

const (
	// DefaultPort 是 CDP 端口起始值（与 config.DefaultCDPDebugPort 一致）。
	DefaultPort = 9222
	// DefaultPortLimit 是端口顺延上限：起始端口起的 10 个端口都占着 ⇒ browser_unavailable。
	DefaultPortLimit = 10
	// DefaultTimeout 是等待人工登录的**无活动**超时（5 分钟，PRD §3.7.3）。
	DefaultTimeout = 5 * time.Minute
	// DefaultPollInterval 是轮询间隔。
	DefaultPollInterval = time.Second
	// DefaultEndpointTimeout 是等 CDP 端点就绪的时限。
	DefaultEndpointTimeout = 20 * time.Second
	// DefaultLoginURL 是去哪儿首页（用户在这个页面里自己完成登录）。
	DefaultLoginURL = "https://flight.qunar.com/"
	// EnvChromePath 指定 Chrome/Chromium 可执行文件（**只放路径**，不放任何凭证）。
	EnvChromePath = "FLIGHT_MCP_CHROME_PATH"
	// stableObservations 是「同一个 URL 连续观测到多少次才算稳定」的阈值。
	//
	// 真机实测（docs/item23-live-upstream-report.md §2.1）：匿名打开落地页
	// https://flight.qunar.com/ 会被去哪儿 302 到 https://www.qunar.com/，
	// 落地页只存活约 1 秒（t+0.0s 是 flight、t+1.0s 已是 www）⇒ 落地页往往
	// 来不及「稳定」；而人工登录后的停留是十几秒 ⇒ 稳定判定能把二者区分开。
	stableObservations = 2
	// loginStateUserCookiePrefix 是登录态标志 cookie 的前缀之一（_gc_usr_id_*）。
	loginStateUserCookiePrefix = "_gc_usr_id_"
	// loginStateSessionCookiePrefix 是登录态标志 cookie 的前缀之一（_gc_s_*）。
	loginStateSessionCookiePrefix = "_gc_s_"
)

// Options 是一次 CDP 登录的运行参数。
type Options struct {
	// ChromePath 是浏览器可执行文件路径；空 = 自动探测。
	ChromePath string
	// Port 是 CDP 端口起始值。
	Port int
	// PortLimit 是端口顺延上限。
	PortLimit int
	// ProfileParent 是临时 profile 的父目录（必须在仓库外）；空 = 系统临时目录。
	ProfileParent string
	// Timeout 是等待人工登录的无活动超时。
	Timeout time.Duration
	// PollInterval 是轮询间隔。
	PollInterval time.Duration
	// EndpointTimeout 是等 CDP 端点就绪的时限。
	EndpointTimeout time.Duration
	// LoginURL 是打开的登录页。
	LoginURL string
}

// launcher 启动浏览器进程，返回的 stop 负责收尾（关浏览器）。
type launcher func(ctx context.Context, chromePath string, args []string) (stop func(), err error)

// Runner 执行 CDP 登录流程。
type Runner struct {
	opts Options
	// launch 是启动钩子；测试注入假实现（本轮不真开浏览器）。
	launch launcher
}

// NewRunner 按进程配置造一个 CDP 登录执行器。
func NewRunner(cfg config.Config) *Runner {
	return &Runner{
		opts: Options{
			ChromePath:      os.Getenv(EnvChromePath),
			Port:            cfg.CDPDebugPort,
			PortLimit:       DefaultPortLimit,
			ProfileParent:   cfg.ChromeProfileDir,
			Timeout:         DefaultTimeout,
			PollInterval:    DefaultPollInterval,
			EndpointTimeout: DefaultEndpointTimeout,
			LoginURL:        DefaultLoginURL,
		},
	}
}

// Run 执行一次 CDP 登录，返回抓到的 cookie 明文。
//
// 返回的 cookie **不得**进日志或响应：调用方负责落盘（C-3 / C-4）。
// 四类失败按 apperr 的哨兵返回，调用方用 apperr.KindCode 拿对外 errorType。
func (r *Runner) Run(ctx context.Context, ch channelid.ID) ([]credential.CookiePair, error) {
	opts := r.opts
	chromePath := opts.ChromePath
	if chromePath == "" {
		chromePath = findChrome()
	}
	if chromePath == "" {
		return nil, cdpErr(apperr.ErrBrowserUnavailable, "本机没找到可用的 Chrome/Chromium")
	}

	port, err := pickPort(opts.Port, opts.PortLimit)
	if err != nil {
		return nil, err
	}

	profileDir, err := makeProfileDir(opts.ProfileParent)
	if err != nil {
		return nil, cdpErr(apperr.ErrBrowserUnavailable, "建临时 profile 失败：%v", err)
	}
	// C-10：用完即删（成功与失败都删）。
	defer func() { _ = os.RemoveAll(profileDir) }()

	args := []string{
		"--remote-debugging-port=" + strconv.Itoa(port),
		"--remote-debugging-address=127.0.0.1", // C-9：只绑回环
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		opts.LoginURL,
	}
	launch := r.launch
	if launch == nil {
		launch = launchChrome
	}
	stop, err := launch(ctx, chromePath, args)
	if err != nil {
		return nil, cdpErr(apperr.ErrBrowserUnavailable, "拉起浏览器失败：%v", err)
	}
	defer stop()

	wsURL, err := waitEndpoint(ctx, port, opts.EndpointTimeout)
	if err != nil {
		return nil, cdpErr(apperr.ErrBrowserUnavailable, "CDP 端点没就绪：%v", err)
	}
	conn, err := wsDial(ctx, wsURL)
	if err != nil {
		return nil, cdpErr(apperr.ErrBrowserUnavailable, "连 CDP 失败：%v", err)
	}
	defer conn.close()

	return waitLogin(ctx, &cdpSession{ws: conn}, opts)
}

// cdpErr 造一个带分类的错误（对外 errorType 一律由 apperr.KindCode 决定）。
func cdpErr(sentinel error, format string, args ...any) error {
	return apperr.New(sentinel, apperr.ClassLoginRequired, "", "cdp.login", fmt.Sprintf(format, args...))
}

// pickPort 从 start 起顺延找空闲端口；limit 个都占着 ⇒ browser_unavailable。
func pickPort(start, limit int) (int, error) {
	if start <= 0 {
		start = DefaultPort
	}
	if limit <= 0 {
		limit = DefaultPortLimit
	}
	for i := 0; i < limit; i++ {
		p := start + i
		if p > 65535 {
			break
		}
		ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return p, nil
	}
	return 0, cdpErr(apperr.ErrBrowserUnavailable, "CDP 端口 %d..%d 都被占用", start, start+limit-1)
}

// makeProfileDir 在仓库外建临时 profile 目录（0700，用完即删）。
//
// 运行时兜底（item 22 第 1 期复核 P3-1）：profile 目录**不得落在仓库根之下**
// —— 与 internal/cdp/cdp_test.go 的「临时 profile 不得落在仓库内」同口径。
// 环境变量 FLIGHT_MCP_CHROME_PROFILE_DIR 可以指向任意路径，这里兜住：命中即报错，
// 流程失败（错误分类仍是 browser_unavailable，**逐字文案不动**）。
func makeProfileDir(parent string) (string, error) {
	if parent == "" {
		parent = os.TempDir()
	}
	abs, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	if insideRepo(abs) {
		return "", fmt.Errorf("profile 目录不得落在仓库内：%s", abs)
	}
	if _, err := os.Stat(abs); os.IsNotExist(err) {
		if err := os.MkdirAll(abs, 0o700); err != nil {
			return "", err
		}
		_ = os.Chmod(abs, 0o700)
	}
	return os.MkdirTemp(abs, "flight-mcp-cdp-")
}

// moduleRoot 返回仓库根（模块根）目录；取不到时返回空串（此时不做仓库内拦截）。
//
// 取法与 cdp_test.go 的 repoRoot 同口径：internal/cdp 包目录的上两级 = 模块根；
// 源码路径取不到时（-trimpath 之类的构建）回落到「从工作目录向上找 go.mod」。
func moduleRoot() string {
	if _, file, _, ok := runtime.Caller(0); ok {
		root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
		if isModuleRoot(root) {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for dir := wd; ; {
		if isModuleRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// isModuleRoot 判断 dir 是不是本模块的根（go.mod 里 module 名为 flight-mcp）。
func isModuleRoot(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), "module flight-mcp")
}

// insideRepo 判断 path 是否落在仓库根之下（仓库根本身也算在内）。
func insideRepo(path string) bool {
	root := moduleRoot()
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || !strings.HasPrefix(rel, "..")
}

// launchChrome 真启动浏览器（生产路径）。
//
// 浏览器进程的 stdout / stderr 一律丢弃：里面可能有 URL 与 cookie 片段，
// 不能进日志（C-3 / C-4）。
func launchChrome(ctx context.Context, chromePath string, args []string) (func(), error) {
	cmd := exec.CommandContext(ctx, chromePath, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}, nil
}

// findChrome 在常见位置找 Chrome / Chromium；找不到返回空串。
func findChrome() string {
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/usr/bin/google-chrome",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// waitEndpoint 等 CDP 的 HTTP 端点就绪，返回浏览器级 WebSocket 地址。
func waitEndpoint(ctx context.Context, port int, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = DefaultEndpointTimeout
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		wsURL, err := fetchEndpoint(ctx, port)
		if err == nil {
			return wsURL, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return "", lastErr
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// fetchEndpoint 读 CDP 的 /json/version，拿浏览器级 WebSocket 地址。
//
// 主机名一律换成本机回环（C-9：即便浏览器把地址报成别的，也只连 127.0.0.1）。
func fetchEndpoint(ctx context.Context, port int) (string, error) {
	target := fmt.Sprintf("http://127.0.0.1:%d/json/version", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return "", err
	}
	if out.WebSocketDebuggerURL == "" {
		return "", errors.New("没有 webSocketDebuggerUrl")
	}
	u, err := url.Parse(out.WebSocketDebuggerURL)
	if err != nil {
		return "", err
	}
	u.Scheme = "ws"
	u.Host = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	return u.String(), nil
}

// cdpSession 是与 Chrome DevTools 协议的一次会话。
type cdpSession struct {
	ws     *wsConn
	nextID int
}

// call 发一条 CDP 命令并等它的应答（期间跳过事件消息）。
func (s *cdpSession) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s.nextID++
	id := s.nextID
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	s.ws.setDeadline(ctx)
	if err := s.ws.writeFrame(opText, raw); err != nil {
		return nil, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		msg, err := s.ws.readMessage()
		if err != nil {
			return nil, err
		}
		var resp struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(msg, &resp); err != nil {
			continue
		}
		if resp.ID != id {
			continue // 事件消息
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("CDP %s 失败：%s", method, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

// cookies 取浏览器里的全部 cookie（明文只在进程内存里流转）。
func (s *cdpSession) cookies(ctx context.Context) ([]credential.CookiePair, error) {
	raw, err := s.call(ctx, "Storage.getCookies", nil)
	if err != nil {
		// 老版本 Chrome 没有 Storage.getCookies，退回 Network.getAllCookies。
		raw, err = s.call(ctx, "Network.getAllCookies", nil)
		if err != nil {
			return nil, err
		}
	}
	var out struct {
		Cookies []struct {
			Name     string  `json:"name"`
			Value    string  `json:"value"`
			Domain   string  `json:"domain"`
			Path     string  `json:"path"`
			Expires  float64 `json:"expires"`
			HTTPOnly bool    `json:"httpOnly"`
			Secure   bool    `json:"secure"`
		} `json:"cookies"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 cookie 失败：%w", err)
	}
	pairs := make([]credential.CookiePair, 0, len(out.Cookies))
	for _, ck := range out.Cookies {
		expires := int64(0)
		if ck.Expires > 0 {
			expires = int64(ck.Expires)
		}
		pairs = append(pairs, credential.CookiePair{
			Name:     ck.Name,
			Value:    ck.Value,
			Domain:   ck.Domain,
			Path:     ck.Path,
			Secure:   ck.Secure,
			HTTPOnly: ck.HTTPOnly,
			Expires:  expires,
		})
	}
	return pairs, nil
}

// pageURL 取当前页面 URL（判断用户是否已离开登录页）；拿不到返回空串。
func (s *cdpSession) pageURL(ctx context.Context) string {
	raw, err := s.call(ctx, "Target.getTargets", nil)
	if err != nil {
		return ""
	}
	var out struct {
		TargetInfos []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"targetInfos"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return ""
	}
	for _, t := range out.TargetInfos {
		if t.Type == "page" && t.URL != "" {
			return t.URL
		}
	}
	return ""
}

// waitLogin 等用户完成登录。
//
// 判据：
//
//   - 抓到**域合格**（落在去哪儿域区内）的 JSESSIONID **且**（观测到过登录页 **或**
//     有**域合格**的登录态标志 cookie）⇒ 成功（见 loginSucceeded）。
//   - 用户从登录页回到了业务页却仍没拿到**域合格的**会话 ⇒ login_state_missing
//     （既有失败类与逐字文案，**不新造**）。
//   - timeout 内**没有任何变化**（cookie 集合不变）⇒ login_abandoned。
//
// login_state_missing 的两条命中路径（任一即可，item 22 第 1 期复核 P2-1）：
//
// ① sawLoginPage：轮询**观测到过**登录页 URL（passport.qunar.com / 含 login 的路径），
// 现在落在含 qunar.com 的业务页 —— 登录页确实走完了。
// ② 当前页 URL 与**基线 URL** 不同、且当前页连续稳定 ≥ stableObservations 次 ——
// 默认打开的 https://flight.qunar.com/ **不含 "login"**，用户跳转快、1 秒轮询没抓到
// 中间那帧 passport 页时路径① 恒不成立，会被误判成 login_abandoned；路径② 兜住
// 这种情况。
//
// **基线 URL 要「稳定后才记」**（真机登录轮暴露的缺陷 1）：只有同一个 URL 连续观测到
// ≥ stableObservations 次才记为基线；第一次观测到的 URL 只是候选，不立刻当基线。
// 匿名打开落地页会被去哪儿 302 到 https://www.qunar.com/（落地页只存活约 1 秒），
// 若把落地页立刻当基线，第 2 次轮询就会命中路径② ⇒ 2 秒内误判 login_state_missing，
// owner 连操作窗口都没有。稳定之后（重定向目标是稳定的）基线落在重定向后的页面上，
// 路径② 不会再被这次自动跳转命中。
//
// 登录页 URL 本身不算业务页（isLoginURL 优先判定），所以「一直停在登录页」不会被
// 路径② 误伤成 login_state_missing。
func waitLogin(ctx context.Context, sess *cdpSession, opts Options) ([]credential.CookiePair, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	poll := opts.PollInterval
	if poll <= 0 {
		poll = DefaultPollInterval
	}
	last := ""
	lastChange := time.Now()
	sawLoginPage := false
	// initialURL 是基线 URL：**同一个 URL 连续观测到 ≥ stableObservations 次**才记
	// （第一次观测到的只是候选，不立刻当基线）。
	initialURL := ""
	// lastURL / runCount 记「同一个 URL 连续出现了几次」（稳定性计数）。
	lastURL := ""
	runCount := 0
	for {
		cookies, err := sess.cookies(ctx)
		if err == nil {
			if loginSucceeded(cookies, sawLoginPage) {
				// 判据满足 ⇒ **重新取一次** cookie 再返回：返回的快照必须包含
				// **刚种下的**会话 cookie，而不是判据满足前的那份旧快照。
				// 重新取的那份若仍满足判据就返回它；万一取不到（CDP 抖动）或
				// 判据不再成立，就退回**满足判据的那份**（它必然含域合格的
				// 会话 cookie）—— 两条路都不会返回一个「没有会话 cookie」的快照。
				if fresh, ferr := sess.cookies(ctx); ferr == nil && loginSucceeded(fresh, sawLoginPage) {
					return fresh, nil
				}
				return cookies, nil
			}
			if fp := credential.Fingerprint(cookies); fp != last {
				last = fp
				lastChange = time.Now()
			}
		}
		if pageURL := sess.pageURL(ctx); pageURL != "" {
			// 稳定性计数：同一个 URL 连续出现 ≥ stableObservations 次才算「稳定」。
			if pageURL == lastURL {
				runCount++
			} else {
				lastURL = pageURL
				runCount = 1
			}
			switch {
			case isLoginURL(pageURL):
				sawLoginPage = true
			case strings.Contains(pageURL, "qunar.com"):
				// 基线只在「稳定」后才记（重定向是 1 秒瞬态，落地页来不及当基线）。
				if initialURL == "" && runCount >= stableObservations {
					initialURL = pageURL
				}
				// 路径①：观测到过登录页，现在落在业务页 ⇒ 登录页确实走完了。
				if sawLoginPage {
					return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到 JSESSIONID")
				}
				// 路径②：当前 URL 与基线不同 **且** 连续稳定 ≥ stableObservations 次。
				if initialURL != "" && !sameURL(pageURL, initialURL) && runCount >= stableObservations {
					return nil, cdpErr(apperr.ErrLoginStateMissing, "登录页已离开但没拿到 JSESSIONID")
				}
			}
		}
		if time.Since(lastChange) >= timeout {
			return nil, cdpErr(apperr.ErrLoginAbandoned, "等待人工登录超时（%s 无活动）", timeout)
		}
		select {
		case <-ctx.Done():
			return nil, cdpErr(apperr.ErrLoginAbandoned, "等待人工登录被中断")
		case <-time.After(poll):
		}
	}
}

// loginSucceeded 判断是否登录成功。
//
// 真机实测（docs/item23-live-upstream-report.md §2.2）：passport.qunar.com **匿名访问**
// 就会带 JSESSIONID ⇒ 只看 JSESSIONID 存在会把「匿名会话」当成登录成功（假成功）。
//
// 真机第二轮实测（docs/item23-live-verify-round2-report.md §1.3 / §6.1）：**外域
// passport**（`mpassport.huazhu.com` / `m.huazhu.com`）也会带**同名**的
// `JSESSIONID` 与 `_gc_usr_id_*` / `_gc_s_*` ⇒ **只看 cookie 名**同样会假成功，
// 而且凭证里**一条去哪儿域的会话 cookie 都没有** ⇒ 上游回 `code=8`。
//
// ⇒ 成功判据 = **域合格**的 `JSESSIONID`（credential.HasSessionCookie，落在去哪儿
// 域区内）**且**（轮询观测到过登录页 **或** **域合格**的登录态标志 cookie：
// `_gc_usr_id_*` / `_gc_s_*`）。
//
// 依据：真机登录成功的凭证里 cookie 名单**同时**含 JSESSIONID 与 _gc_usr_id_* / _gc_s_*；
// 匿名页面不产生后两个。域口径与 internal/credential、internal/qunarlist **共用同一套**
// （credential.DomainInScope）。
func loginSucceeded(cookies []credential.CookiePair, sawLoginPage bool) bool {
	if !credential.HasSessionCookie(cookies) {
		return false
	}
	if sawLoginPage {
		return true
	}
	return hasLoginStateCookie(cookies)
}

// hasLoginStateCookie 判断 cookie 名单里有没有**域合格**的登录态标志
// （_gc_usr_id_* / _gc_s_* 前缀 **且** 落在去哪儿域区内）。
//
// 只看**cookie 名**、不看值（值是明文凭证，不许进日志/错误）；
// 但**必须看域** —— 外域（huazhu）的同名 cookie 不是去哪儿登录态标志。
func hasLoginStateCookie(cookies []credential.CookiePair) bool {
	for _, ck := range cookies {
		if !credential.DomainInScope(ck.Domain, credential.QunarRootDomain) {
			continue
		}
		if strings.HasPrefix(ck.Name, loginStateUserCookiePrefix) ||
			strings.HasPrefix(ck.Name, loginStateSessionCookiePrefix) {
			return true
		}
	}
	return false
}

// isLoginURL 判断是不是登录页（去哪儿 passport / 通用 login 路径）。
func isLoginURL(u string) bool {
	lower := strings.ToLower(u)
	return strings.Contains(lower, "passport.qunar.com") || strings.Contains(lower, "login")
}

// sameURL 比较两个页面 URL 是否指向同一个资源（忽略末尾斜杠）。
func sameURL(a, b string) bool {
	return strings.TrimSuffix(a, "/") == strings.TrimSuffix(b, "/")
}
