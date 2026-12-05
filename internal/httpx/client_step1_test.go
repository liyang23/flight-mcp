package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
)

// fakeClock 记录注入的等待时长，**不真睡**。
type fakeClock struct {
	mu    sync.Mutex
	waits []time.Duration
}

func (f *fakeClock) sleep(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waits = append(f.waits, d)
}

func (f *fakeClock) snapshot() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]time.Duration, len(f.waits))
	copy(out, f.waits)
	return out
}

// testConfig 返回测试用配置：不限速、退避时长可预期。
func testConfig() Config {
	cfg := DefaultConfig()
	cfg.MinInterval = 0
	cfg.Backoff = func(attempt int) time.Duration {
		return time.Duration(attempt) * 100 * time.Millisecond
	}
	return cfg
}

// diffWaits 比较等待序列，不一致时给出可读的中文说明。
func diffWaits(got, want []time.Duration) string {
	if len(got) != len(want) {
		return "等待次数不符：期望 " + strconv.Itoa(len(want)) + " 次，实际 " + strconv.Itoa(len(got)) + " 次"
	}
	for i := range want {
		if got[i] != want[i] {
			return "第 " + strconv.Itoa(i+1) + " 次等待时长不符：期望 " +
				want[i].String() + "，实际 " + got[i].String()
		}
	}
	return ""
}

// TestDoRetriesOn5xxThenSucceeds：5xx 连续两次后成功 → 恰好 3 次尝试，退避序列符合注入的 Backoff。
func TestDoRetriesOn5xxThenSucceeds(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"err":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	clock := &fakeClock{}
	c := NewWithOptions(testConfig(), Options{Sleep: clock.sleep})

	resp, err := c.Do(context.Background(), Request{URL: srv.URL})
	if err != nil {
		t.Fatalf("期望成功，得到错误：%v", err)
	}
	if resp == nil {
		t.Fatal("成功时必须返回非 nil *Response")
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("期望 HTTP 200，得到 %d", resp.StatusCode)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("期望恰好 3 次尝试（1 次 + 2 次退避重试），实际 %d 次", got)
	}
	want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond}
	if diff := diffWaits(clock.snapshot(), want); diff != "" {
		t.Fatal(diff)
	}
}

// TestDoDoesNotRetryOnClientErrors：4xx / 429 一律不重试，且分类正确。
func TestDoDoesNotRetryOnClientErrors(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		wantSentin  error
		wantClass   string
		wantKind    string
	}{
		{"400 参数错误", http.StatusBadRequest, apperr.ErrUpstreamParamError, apperr.ClassHTTPStatus, "ChannelUnavailable"},
		{"403 风控拦截", http.StatusForbidden, apperr.ErrRiskControl, apperr.ClassRiskControl, "ChallengeRequired"},
		{"404 接口不存在", http.StatusNotFound, apperr.ErrUpstreamChanged, apperr.ClassParse, "ChannelUnavailable"},
		{"429 限流", http.StatusTooManyRequests, apperr.ErrRateLimited, apperr.ClassHTTPStatus, "RateLimited"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"err":"nope"}`))
			}))
			defer srv.Close()

			clock := &fakeClock{}
			c := NewWithOptions(testConfig(), Options{Sleep: clock.sleep})

			resp, err := c.Do(context.Background(), Request{URL: srv.URL})
			if err == nil {
				t.Fatal("期望得到错误")
			}
			if !errors.Is(err, tc.wantSentin) {
				t.Fatalf("期望哨兵 %v，得到 %v", tc.wantSentin, err)
			}
			if got := apperr.ClassOf(err); got != tc.wantClass {
				t.Fatalf("期望 class %q，得到 %q", tc.wantClass, got)
			}
			if got := apperr.KindCode(err); got != tc.wantKind {
				t.Fatalf("期望 errorType %q，得到 %q", tc.wantKind, got)
			}
			if resp == nil {
				t.Fatal("收到过响应时必须返回非 nil *Response")
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("4xx/429 不得重试：期望 1 次尝试，实际 %d 次", got)
			}
			if waits := clock.snapshot(); len(waits) != 0 {
				t.Fatalf("不得重试等待：实际等待 %v", waits)
			}
		})
	}
}

// TestDoRetriesOnNetworkError：连接被拒 → 退避重试 2 次后返回 ErrChannelUnavailable。
func TestDoRetriesOnNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	target := srv.URL
	srv.Close() // 端口关闭 → 连接被拒

	var backoffCalls atomic.Int32
	cfg := testConfig()
	cfg.Backoff = func(attempt int) time.Duration {
		backoffCalls.Add(1)
		return 10 * time.Millisecond
	}
	clock := &fakeClock{}
	c := NewWithOptions(cfg, Options{Sleep: clock.sleep})

	resp, err := c.Do(context.Background(), Request{URL: target})
	if resp != nil {
		t.Fatal("网络错误必须返回 nil *Response")
	}
	if !errors.Is(err, apperr.ErrChannelUnavailable) {
		t.Fatalf("期望 ErrChannelUnavailable，得到 %v", err)
	}
	if got := apperr.KindCode(err); got != "ChannelUnavailable" {
		t.Fatalf("期望 errorType ChannelUnavailable，得到 %q", got)
	}
	if got := backoffCalls.Load(); got != 2 {
		t.Fatalf("期望 2 次退避重试（共 3 次尝试），实际 %d 次", got)
	}
}

// TestDoReturnsChannelUnavailableWhenPerDoBudgetExhausted：本渠道连同重试与退避超过
// 自身预算 → 渠道级超时 → ErrChannelUnavailable（对外 ChannelUnavailable）。
// 对外 Timeout 只用于整体超时，由工具/聚合层产出（PRD §4.0）。
func TestDoReturnsChannelUnavailableWhenPerDoBudgetExhausted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // 挂住直到客户端放弃
	}))
	defer srv.Close()

	cfg := testConfig()
	cfg.Timeout = 5 * time.Second             // 单次超时远大于本渠道预算
	cfg.TotalTimeout = 100 * time.Millisecond // 本渠道预算先到
	clock := &fakeClock{}
	c := NewWithOptions(cfg, Options{Sleep: clock.sleep})

	start := time.Now()
	_, err := c.Do(context.Background(), Request{URL: srv.URL})
	if err == nil {
		t.Fatal("期望得到超时错误")
	}
	if !errors.Is(err, apperr.ErrChannelUnavailable) {
		t.Fatalf("期望 ErrChannelUnavailable，得到 %v", err)
	}
	if errors.Is(err, apperr.ErrTimeout) {
		t.Fatalf("渠道级超时不得归到 ErrTimeout：%v", err)
	}
	if got := apperr.KindCode(err); got != "ChannelUnavailable" {
		t.Fatalf("期望 errorType ChannelUnavailable，得到 %q", got)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("渠道级超时没有及时生效：耗时 %s", elapsed)
	}
}

// TestDoSingleRequestTimeoutIsChannelUnavailable：渠道级单次请求超时 → ChannelUnavailable。
//
// PRD §4.0：Timeout 只用于**整体超时**；渠道网络异常 / 5xx / 超时都归 ChannelUnavailable
// （渠道级失败，进 channelsFailed，其余渠道结果照常、整体 ok=true）。
func TestDoSingleRequestTimeoutIsChannelUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond) // 故意超过单次请求超时
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := testConfig()
	cfg.Timeout = 50 * time.Millisecond // 单次请求超时先到
	cfg.TotalTimeout = 5 * time.Second  // 整体超时远大于它
	cfg.Retries = 0                     // 不退避重试，一次就返回
	clock := &fakeClock{}
	c := NewWithOptions(cfg, Options{Sleep: clock.sleep})

	_, err := c.Do(context.Background(), Request{URL: srv.URL})
	if err == nil {
		t.Fatal("期望得到超时错误")
	}
	if !errors.Is(err, apperr.ErrChannelUnavailable) {
		t.Fatalf("期望 ErrChannelUnavailable，得到 %v", err)
	}
	if errors.Is(err, apperr.ErrTimeout) {
		t.Fatalf("渠道级单次请求超时不得归到 ErrTimeout（Timeout 只用于整体超时）：%v", err)
	}
	if got := apperr.KindCode(err); got != "ChannelUnavailable" {
		t.Fatalf("期望 errorType ChannelUnavailable，得到 %q", got)
	}
}

// TestDoReturnsChannelUnavailableWhenCallerContextExpired：调用方 ctx 已过期
// → 渠道级失败（ErrChannelUnavailable）且不发出请求。
// 整体超时（顶层 Timeout）由工具/聚合层产出，不在这里。
func TestDoReturnsChannelUnavailableWhenCallerContextExpired(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	_, err := c.Do(ctx, Request{URL: srv.URL})
	if !errors.Is(err, apperr.ErrChannelUnavailable) {
		t.Fatalf("期望 ErrChannelUnavailable，得到 %v", err)
	}
	if got := apperr.KindCode(err); got != "ChannelUnavailable" {
		t.Fatalf("期望 errorType ChannelUnavailable，得到 %q", got)
	}
	if hits.Load() != 0 {
		t.Fatal("ctx 已过期时不得发出请求")
	}
}

// TestDoParsesRetryAfterWithoutExtraRetry：Retry-After 被解析出来，但不触发额外重试。
func TestDoParsesRetryAfterWithoutExtraRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	clock := &fakeClock{}
	c := NewWithOptions(testConfig(), Options{Sleep: clock.sleep})

	resp, err := c.Do(context.Background(), Request{URL: srv.URL})
	if resp == nil {
		t.Fatal("收到过响应时必须返回非 nil *Response")
	}
	if !errors.Is(err, apperr.ErrRateLimited) {
		t.Fatalf("期望 ErrRateLimited，得到 %v", err)
	}
	if got := resp.RetryAfter; got != 120*time.Second {
		t.Fatalf("期望 Response.RetryAfter = 120s，得到 %s", got)
	}
	if got := apperr.RetryAfterOf(err); got != 120*time.Second {
		t.Fatalf("期望错误 RetryAfter = 120s，得到 %s", got)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("Retry-After 不得触发额外重试：期望 1 次尝试，实际 %d 次", got)
	}
	if waits := clock.snapshot(); len(waits) != 0 {
		t.Fatalf("Retry-After 不得触发额外等待：实际等待 %v", waits)
	}
}

// TestDoParsesRetryAfterHTTPDate：Retry-After 的 HTTP-date 形态也要识别。
func TestDoParsesRetryAfterHTTPDate(t *testing.T) {
	deadline := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", deadline)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	_, err := c.Do(context.Background(), Request{URL: srv.URL})
	if !errors.Is(err, apperr.ErrRateLimited) {
		t.Fatalf("期望 ErrRateLimited，得到 %v", err)
	}
	got := apperr.RetryAfterOf(err)
	if got < 80*time.Second || got > 90*time.Second {
		t.Fatalf("HTTP-date 形式的 Retry-After 解析不对：%s", got)
	}
}

// TestThrottleEnforcesMinInterval：令牌桶保证连续两次请求之间等待 ≥ MinInterval。
func TestThrottleEnforcesMinInterval(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	clock := &fakeClock{}
	cfg := DefaultConfig()
	cfg.MinInterval = 250 * time.Millisecond
	c := NewWithOptions(cfg, Options{Sleep: clock.sleep})

	for i := 0; i < 3; i++ {
		if _, err := c.Do(context.Background(), Request{URL: srv.URL}); err != nil {
			t.Fatalf("第 %d 次请求失败：%v", i+1, err)
		}
	}
	waits := clock.snapshot()
	if len(waits) != 2 {
		t.Fatalf("期望 2 次节流等待（首次不等待），实际 %d 次", len(waits))
	}
	for i, w := range waits {
		if w < cfg.MinInterval {
			t.Fatalf("第 %d 次等待 %s，小于最小间隔 %s", i+1, w, cfg.MinInterval)
		}
	}
}

// TestDoRejectsHostOutsideAllowlist：白名单外的域名 → ErrInvalidInput，且不发出请求。
func TestDoRejectsHostOutsideAllowlist(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	c := NewWithOptions(testConfig(), Options{AllowedHosts: []string{"flight.qunar.com"}})
	resp, err := c.Do(context.Background(), Request{URL: srv.URL})
	if resp != nil {
		t.Fatal("白名单外的请求不得返回响应")
	}
	if !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("期望 ErrInvalidInput，得到 %v", err)
	}
	if got := apperr.KindCode(err); got != "InvalidArgument" {
		t.Fatalf("期望 errorType InvalidArgument，得到 %q", got)
	}
	if hits.Load() != 0 {
		t.Fatal("白名单外的域名不得发出请求")
	}
}

// TestDoAllowsHostInAllowlist：白名单内的域名正常放行。
func TestDoAllowsHostInAllowlist(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := NewWithOptions(testConfig(), Options{AllowedHosts: []string{"127.0.0.1"}})
	if _, err := c.Do(context.Background(), Request{URL: srv.URL}); err != nil {
		t.Fatalf("白名单内的域名应当放行，得到错误：%v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("期望上游收到 1 次请求，实际 %d 次", hits.Load())
	}
}

// TestHostAllowedMatchesSubdomain：白名单允许 host 本身与子域，但不放行后缀相似的域名。
func TestHostAllowedMatchesSubdomain(t *testing.T) {
	c := NewWithOptions(testConfig(), Options{AllowedHosts: []string{"qunar.com"}})
	if !c.hostAllowed("qunar.com") {
		t.Fatal("host 本身应当命中白名单")
	}
	if !c.hostAllowed("m.flight.qunar.com") {
		t.Fatal("子域应当命中白名单")
	}
	if c.hostAllowed("qunar.com.evil.net") {
		t.Fatal("不得放行后缀相似的域名")
	}
	if c.hostAllowed("evilqunar.com") {
		t.Fatal("不得放行只是以白名单域名结尾的域名")
	}
}

// TestDoSendsFixedHeaders：固定 UA 与自定义头都要送到上游；req.Headers 覆盖默认头。
func TestDoSendsFixedHeaders(t *testing.T) {
	var gotUA, gotChannel, gotRequested atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.Header.Get("User-Agent"))
		gotChannel.Store(r.Header.Get("X-Channel"))
		gotRequested.Store(r.Header.Get("X-Requested-With"))
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	cfg := testConfig()
	cfg.Headers = map[string]string{"X-Channel": "default-value"}
	c := NewWithOptions(cfg, Options{})

	_, err := c.Do(context.Background(), Request{
		URL: srv.URL,
		Headers: map[string]string{
			"X-Channel":       "override-value",
			"X-Requested-With": "XMLHttpRequest",
		},
	})
	if err != nil {
		t.Fatalf("请求失败：%v", err)
	}
	if got, _ := gotUA.Load().(string); got != DefaultUserAgent {
		t.Fatalf("期望 UA = %q，得到 %q", DefaultUserAgent, got)
	}
	if got, _ := gotChannel.Load().(string); got != "override-value" {
		t.Fatalf("req.Headers 应覆盖默认头：得到 %q", got)
	}
	if got, _ := gotRequested.Load().(string); got != "XMLHttpRequest" {
		t.Fatalf("期望带上 X-Requested-With，得到 %q", got)
	}
}

// TestGetJSONParsesJSONPResponse：GetJSON 遇到 JSONP 响应也能正确解析。
func TestGetJSONParsesJSONPResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`cb({"total":3,"list":[{"code":"SHA"}]})`))
	}))
	defer srv.Close()

	var out struct {
		Total int `json:"total"`
		List  []struct {
			Code string `json:"code"`
		} `json:"list"`
	}
	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	if err := c.GetJSON(context.Background(), Request{URL: srv.URL}, &out); err != nil {
		t.Fatalf("解析 JSONP 失败：%v", err)
	}
	if out.Total != 3 {
		t.Fatalf("期望 total = 3，得到 %d", out.Total)
	}
	if len(out.List) != 1 || out.List[0].Code != "SHA" {
		t.Fatalf("期望 list[0].code = SHA，得到 %+v", out.List)
	}
}

// TestGetJSONReturnsUpstreamChangedOnGarbage：解析不出结构 → ErrUpstreamChanged，绝不静默返回空。
func TestGetJSONReturnsUpstreamChangedOnGarbage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`这不是 JSON`))
	}))
	defer srv.Close()

	var out map[string]any
	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	err := c.GetJSON(context.Background(), Request{URL: srv.URL}, &out)
	if !errors.Is(err, apperr.ErrUpstreamChanged) {
		t.Fatalf("期望 ErrUpstreamChanged，得到 %v", err)
	}
	if out != nil {
		t.Fatalf("解析失败时不得留下半截结果：%+v", out)
	}
}

// TestGetJSONReturnsUpstreamChangedOnNullBody：正文是 null 同样按解析不出结构处理。
func TestGetJSONReturnsUpstreamChangedOnNullBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`null`))
	}))
	defer srv.Close()

	var out map[string]any
	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	if err := c.GetJSON(context.Background(), Request{URL: srv.URL}, &out); !errors.Is(err, apperr.ErrUpstreamChanged) {
		t.Fatalf("期望 ErrUpstreamChanged，得到 %v", err)
	}
}

// TestPostJSONSendsJSONBody：PostJSON 把 req.Body 以 JSON 发出。
func TestPostJSONSendsJSONBody(t *testing.T) {
	var gotMethod, gotType, gotBody atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		gotMethod.Store(r.Method)
		gotType.Store(r.Header.Get("Content-Type"))
		gotBody.Store(string(body))
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	var out map[string]any
	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	req := Request{
		URL:  srv.URL,
		Body: map[string]any{"dep": "SHA", "arr": "BJS"},
	}
	if err := c.PostJSON(context.Background(), req, &out); err != nil {
		t.Fatalf("PostJSON 失败：%v", err)
	}
	if got, _ := gotMethod.Load().(string); got != http.MethodPost {
		t.Fatalf("期望 POST，得到 %q", got)
	}
	if got, _ := gotType.Load().(string); got != "application/json" {
		t.Fatalf("期望 Content-Type = application/json，得到 %q", got)
	}
	if got, _ := gotBody.Load().(string); got != `{"arr":"BJS","dep":"SHA"}` {
		t.Fatalf("请求体不符：%q", got)
	}
}

// TestPostJSONSendsFormBody：PostJSON 把 req.Form 以表单发出。
func TestPostJSONSendsFormBody(t *testing.T) {
	var gotType, gotBody atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		gotType.Store(r.Header.Get("Content-Type"))
		gotBody.Store(string(body))
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	var out map[string]any
	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	req := Request{URL: srv.URL, Form: map[string][]string{"dep": {"SHA"}, "arr": {"BJS"}}}
	if err := c.PostJSON(context.Background(), req, &out); err != nil {
		t.Fatalf("PostJSON 失败：%v", err)
	}
	if got, _ := gotType.Load().(string); got != "application/x-www-form-urlencoded" {
		t.Fatalf("期望表单 Content-Type，得到 %q", got)
	}
	if got, _ := gotBody.Load().(string); got != "arr=BJS&dep=SHA" {
		t.Fatalf("表单请求体不符：%q", got)
	}
}

// TestDoClassifiesUpstreamSignals：上游业务信号 → 正确的哨兵与 class（PRD §3.6.4 判定表）。
func TestDoClassifiesUpstreamSignals(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantSentin error
		wantClass  string
		wantKind   string
	}{
		{"code=7 人机验证", `{"code":7}`, apperr.ErrRiskControl, apperr.ClassRiskControl, "ChallengeRequired"},
		{"code=8 登录态失效", `{"code":8}`, apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, "CredentialExpired"},
		{"code=-1 签名失败", `{"code":-1}`, apperr.ErrSignatureFailed, apperr.ClassUpstream, "ChannelUnavailable"},
		{"bstatus.code=10004 验证码", `{"bstatus":{"code":10004}}`, apperr.ErrRiskControl, apperr.ClassRiskControl, "ChallengeRequired"},
		{"bstatus.code=1999 签名失败", `{"bstatus":{"code":1999}}`, apperr.ErrSignatureFailed, apperr.ClassUpstream, "ChannelUnavailable"},
		{"bstatus.code=-50 参数错误", `{"bstatus":{"code":-50}}`, apperr.ErrUpstreamParamError, apperr.ClassUpstream, "ChannelUnavailable"},
		{"登录页 HTML", `<html><body>请登录后查看</body></html>`, apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, "CredentialExpired"},
		{"验证页 HTML", `<html><body>请完成安全验证后继续</body></html>`, apperr.ErrRiskControl, apperr.ClassRiskControl, "ChallengeRequired"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
			resp, err := c.Do(context.Background(), Request{URL: srv.URL})
			if resp == nil {
				t.Fatal("收到过响应时必须返回非 nil *Response")
			}
			if !errors.Is(err, tc.wantSentin) {
				t.Fatalf("期望哨兵 %v，得到 %v", tc.wantSentin, err)
			}
			if got := apperr.ClassOf(err); got != tc.wantClass {
				t.Fatalf("期望 class %q，得到 %q", tc.wantClass, got)
			}
			if got := apperr.KindCode(err); got != tc.wantKind {
				t.Fatalf("期望 errorType %q，得到 %q", tc.wantKind, got)
			}
		})
	}
}

// TestDoPrefersRiskControlOverAuth：同时出现风控信号与失效信号时，风控优先。
func TestDoPrefersRiskControlOverAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":8,"bstatus":{"code":10004}}`))
	}))
	defer srv.Close()

	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	_, err := c.Do(context.Background(), Request{URL: srv.URL})
	if !errors.Is(err, apperr.ErrRiskControl) {
		t.Fatalf("风控信号应优先于登录态失效，得到 %v", err)
	}
}

// TestDoRejectsInvalidURL：URL 缺失或协议不对 → ErrInvalidInput。
func TestDoRejectsInvalidURL(t *testing.T) {
	c := NewWithOptions(testConfig(), Options{Sleep: (&fakeClock{}).sleep})
	for _, target := range []string{"", "ftp://example.com/x", "not a url"} {
		_, err := c.Do(context.Background(), Request{URL: target})
		if !errors.Is(err, apperr.ErrInvalidInput) {
			t.Fatalf("URL %q 期望 ErrInvalidInput，得到 %v", target, err)
		}
	}
}

// TestClientConfig：客户端能读回配置。
func TestClientConfig(t *testing.T) {
	cfg := testConfig()
	cfg.UserAgent = "test-agent"
	c := NewWithOptions(cfg, Options{})
	if got := c.Config().UserAgent; got != "test-agent" {
		t.Fatalf("期望 UA = test-agent，得到 %q", got)
	}
}

// TestDefaultBackoffIsExponentialWithJitter：cfg.Backoff 为 nil 时用默认指数退避 + ±25% 抖动。
//
// 固定种子 → 两个客户端的退避序列必须完全一致（可测）。
func TestDefaultBackoffIsExponentialWithJitter(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	run := func() []time.Duration {
		clock := &fakeClock{}
		cfg := DefaultConfig()
		cfg.MinInterval = 0
		cfg.Backoff = nil // 走默认退避
		c := NewWithOptions(cfg, Options{Sleep: clock.sleep})
		_, _ = c.Do(context.Background(), Request{URL: srv.URL})
		return clock.snapshot()
	}

	first := run()
	second := run()
	if len(first) != 2 {
		t.Fatalf("期望 2 次退避等待，实际 %d 次", len(first))
	}
	if diff := diffWaits(first, second); diff != "" {
		t.Fatalf("固定种子下两次退避序列应当一致：%s", diff)
	}
	// 默认退避序列照抄 PRD §7.2：第 1 次 1s ±25%，第 2 次 3s ±25%。
	if first[0] < 750*time.Millisecond || first[0] > 1250*time.Millisecond {
		t.Fatalf("第一次退避超出预期区间（期望 1s ±25%%）：%s", first[0])
	}
	if first[1] < 2250*time.Millisecond || first[1] > 3750*time.Millisecond {
		t.Fatalf("第二次退避超出预期区间（期望 3s ±25%%）：%s", first[1])
	}
}
