package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"flight-mcp/internal/apperr"
)

// 默认退避参数：指数退避 + ±25% 抖动。
const (
	// defaultBackoffJitter 是抖动幅度（±25%）。
	defaultBackoffJitter = 0.25
	// maxBackoffShift 限制指数增长的次数，避免退避时长爆掉。
	maxBackoffShift = 6
	// jitterSeed 是抖动随机数的固定种子，保证退避序列可测。
	jitterSeed = 20261205
)

// defaultBackoffSteps 是默认退避序列。
//
// 取值照抄 PRD §7.2「网络超时 / 5xx → 重试，指数退避，最多 2 次（1s、3s）」：
// 第 1 次重试等 1s，第 2 次重试等 3s。
//
// 超出序列长度的重试（默认不会发生：重试上限就是 2 次）按最后一步继续翻倍，
// 并由 maxBackoffShift 封顶，避免退避时长爆掉。
var defaultBackoffSteps = []time.Duration{
	1 * time.Second,
	3 * time.Second,
}

// methodPattern 是合法的 HTTP 方法字符集（RFC 7230 token）。
var methodPattern = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+\\-.^_`|~]+$")

// Options 是客户端的可选配置。
type Options struct {
	// AllowedHosts 是出站域名白名单；为空表示不限制。
	//
	// 非空时，请求 URL 的 host 必须命中白名单（允许子域匹配），
	// 否则直接返回 apperr.ErrInvalidInput 且**不发出请求**（PRD AC-13-9）。
	AllowedHosts []string
	// Sleep 是可注入的等待函数；nil 时用真实定时器。
	//
	// 节流等待与退避等待都走它，测试注入假时钟即可断言等待序列（不真睡）。
	Sleep func(time.Duration)
	// Transport 是可注入的 http.RoundTripper；留空即用默认 transport（行为与从前完全一致）。
	//
	// 只用于测试路径造假上游响应（造响应、造限流、造 5xx）。
	// 它**不绕过**出站域名白名单：AllowedHosts 的校验在 resolveTarget 里、
	// 在任何出站之前完成，校验不通过直接返回错误且不发出请求（PRD C-8 / AC-13.9）；
	// 注入的 transport 只在白名单校验通过之后才接手本次请求。
	Transport http.RoundTripper
}

// Client 是渠道 HTTP 客户端。
type Client struct {
	cfg  Config
	opts Options
	hc   *http.Client
	// limiter 是最小间隔令牌桶。
	limiter *throttle
	// slots 是并发闸门；nil 表示不限并发。
	slots chan struct{}
	// rand 是抖动用的随机源（固定种子），需要加锁。
	rand   *rand.Rand
	randMu sync.Mutex
}

// New 构造客户端（不限制出站域名、不注入假时钟）。
func New(cfg Config) *Client {
	return NewWithOptions(cfg, Options{})
}

// NewWithOptions 构造客户端并注入可选配置。
func NewWithOptions(cfg Config, opts Options) *Client {
	// 零值补默认：Timeout / TotalTimeout / UserAgent。
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.TotalTimeout <= 0 {
		cfg.TotalTimeout = DefaultTotalTimeout
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	c := &Client{
		cfg:  cfg,
		opts: opts,
		hc:   &http.Client{Timeout: cfg.Timeout},
		rand: rand.New(rand.NewSource(jitterSeed)),
	}
	// 注入 transport 时只换掉传输层实现，不动任何出站前的校验（白名单仍在 resolveTarget 里）。
	if opts.Transport != nil {
		c.hc.Transport = opts.Transport
	}
	// 注入了假 Sleep 就不按真实时间校正，否则退避/节流序列不可断言。
	c.limiter = newThrottle(cfg.MinInterval, opts.Sleep, opts.Sleep == nil)
	if cfg.MaxConcurrency > 0 {
		c.slots = make(chan struct{}, cfg.MaxConcurrency)
	}
	return c
}

// Config 返回客户端当前配置。
func (c *Client) Config() Config { return c.cfg }

// Do 发起一次上游请求，含单渠道兜底预算、退避重试与令牌桶节流。
//
// 返回值约定：收到过响应就返回非 nil 的 *Response（即使伴随错误）；
// 网络错误与超时返回 (nil, err)。
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	totalCtx, cancel := c.withTotalTimeout(ctx)
	defer cancel()

	if err := totalCtx.Err(); err != nil {
		return nil, c.contextError(err)
	}

	method := normalizeMethod(req.Method)
	if !methodPattern.MatchString(method) {
		return nil, newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"HTTP 方法非法").WithAction(apperr.ActionFixInput)
	}

	target, err := c.resolveTarget(req)
	if err != nil {
		return nil, err
	}
	payload, contentType, err := c.encodeBody(req)
	if err != nil {
		return nil, err
	}

	for attempt := 0; ; attempt++ {
		if err := totalCtx.Err(); err != nil {
			return nil, c.contextError(err)
		}
		release, err := c.acquireSlot(totalCtx)
		if err != nil {
			return nil, c.contextError(err)
		}
		// 节流等待放在并发闸门之后：保证相邻两次**实际出站**的间隔不小于 MinInterval。
		if err := c.limiter.acquire(totalCtx); err != nil {
			release()
			return nil, c.contextError(err)
		}
		start := time.Now()
		resp, rerr := c.attempt(totalCtx, method, target, req, payload, contentType)
		c.limiter.advance(time.Since(start))
		release()

		if rerr != nil {
			// 本渠道预算耗尽优先于传输层错误分类。
			if ctxErr := totalCtx.Err(); ctxErr != nil {
				return nil, c.contextError(ctxErr)
			}
			cerr := classifyTransport(rerr)
			if attempt < c.cfg.Retries && apperr.IsRetryable(cerr) {
				if serr := c.waitBackoff(totalCtx, attempt+1); serr != nil {
					return nil, c.contextError(serr)
				}
				continue
			}
			// 传输层失败：没拿到可用响应，按约定返回 (nil, err)。
			return nil, cerr
		}

		cerr := classifyResponse(resp)
		if cerr != nil {
			if attempt < c.cfg.Retries && apperr.IsRetryable(cerr) {
				if serr := c.waitBackoff(totalCtx, attempt+1); serr != nil {
					return nil, c.contextError(serr)
				}
				continue
			}
			return resp, cerr
		}
		return resp, nil
	}
}

// GetJSON 发起 GET 请求并把响应体解析进 out。
//
// 响应是 JSONP 包裹时自动改走 ParseJSONP；解析不出结构一律返回 apperr.ErrUpstreamChanged。
func (c *Client) GetJSON(ctx context.Context, req Request, out any) error {
	if strings.TrimSpace(req.Method) == "" {
		req.Method = http.MethodGet
	}
	return c.doJSON(ctx, req, out)
}

// PostJSON 发起 POST 请求并把响应体解析进 out。
//
// req.Body 以 JSON 发出，req.Form 以表单发出（Body 优先）。
func (c *Client) PostJSON(ctx context.Context, req Request, out any) error {
	if strings.TrimSpace(req.Method) == "" {
		req.Method = http.MethodPost
	}
	return c.doJSON(ctx, req, out)
}

// doJSON 发起请求并解析响应体。
func (c *Client) doJSON(ctx context.Context, req Request, out any) error {
	resp, err := c.Do(ctx, req)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return decodeInto(resp.Body, out)
}

// decodeInto 把响应体解析进 out；先按纯 JSON 试，失败再按 JSONP 试。
func decodeInto(body []byte, out any) error {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return upstreamChangedError(opJSON, "上游响应体为空，解析不出结构", nil)
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return upstreamChangedError(opJSON, "上游响应体是 null，解析不出结构", nil)
	}
	if err := json.Unmarshal(trimmed, out); err == nil {
		return nil
	}
	fixed, perr := ParseJSONP(body)
	if perr != nil {
		return perr
	}
	// 用新值承载，避免第一次解析失败留下的半截字段混进结果。
	target := reflect.ValueOf(out)
	if target.Kind() == reflect.Pointer && !target.IsNil() {
		fresh := reflect.New(target.Elem().Type())
		if err := json.Unmarshal(fixed, fresh.Interface()); err != nil {
			return upstreamChangedError(opJSON, "上游响应结构与预期不符", err)
		}
		target.Elem().Set(fresh.Elem())
		return nil
	}
	if err := json.Unmarshal(fixed, out); err != nil {
		return upstreamChangedError(opJSON, "上游响应结构与预期不符", err)
	}
	return nil
}

// attempt 发起一次请求并读完响应体。
func (c *Client) attempt(ctx context.Context, method, target string, req Request, payload []byte, contentType string) (*Response, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	hr, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"请求构造失败").WithCause(err)
	}
	// 固定头：先默认 UA 与全局头，再让本次请求的头覆盖。
	hr.Header.Set("User-Agent", c.cfg.UserAgent)
	for k, v := range c.cfg.Headers {
		hr.Header.Set(k, v)
	}
	for k, v := range req.Headers {
		hr.Header.Set(k, v)
	}
	if contentType != "" && hr.Header.Get("Content-Type") == "" {
		hr.Header.Set("Content-Type", contentType)
	}

	resp, err := c.hc.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	out := &Response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()),
	}
	if err != nil {
		return out, err
	}
	if len(data) > maxBodyBytes {
		out.Body = data[:maxBodyBytes]
		return out, errBodyTooLarge
	}
	out.Body = data
	return out, nil
}

// resolveTarget 解析请求 URL：校验协议、主机名与出站域名白名单。
func (c *Client) resolveTarget(req Request) (string, error) {
	raw := strings.TrimSpace(req.URL)
	if raw == "" {
		return "", newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"缺少请求 URL").WithAction(apperr.ActionFixInput)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"请求 URL 非法").WithCause(err).WithAction(apperr.ActionFixInput)
	}
	switch u.Scheme {
	case "http", "https":
	default:
		return "", newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"请求 URL 协议不受支持（只允许 http/https）").WithAction(apperr.ActionFixInput)
	}
	if u.Host == "" {
		return "", newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"请求 URL 缺少主机名").WithAction(apperr.ActionFixInput)
	}
	if !c.hostAllowed(u.Hostname()) {
		return "", newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
			"请求域名不在白名单内："+u.Hostname()).WithAction(apperr.ActionFixInput)
	}
	if len(req.Query) > 0 {
		q := u.Query()
		for key, values := range req.Query {
			for _, v := range values {
				q.Add(key, v)
			}
		}
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

// hostAllowed 判断主机名是否在白名单内（允许 host 本身与其子域）。
func (c *Client) hostAllowed(host string) bool {
	if len(c.opts.AllowedHosts) == 0 {
		return true
	}
	host = normalizeHost(host)
	if host == "" {
		return false
	}
	for _, entry := range c.opts.AllowedHosts {
		allowed := normalizeHost(entry)
		if allowed == "" {
			continue
		}
		if strings.HasPrefix(allowed, "*.") {
			if strings.HasSuffix(host, allowed[1:]) {
				return true
			}
			continue
		}
		if allowed == host {
			return true
		}
		if strings.HasSuffix(host, "."+allowed) {
			return true
		}
	}
	return false
}

// normalizeHost 小写化并去掉端口。
func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

// encodeBody 生成请求体与 Content-Type（Body 优先于 Form）。
func (c *Client) encodeBody(req Request) ([]byte, string, error) {
	if req.Body != nil {
		payload, err := json.Marshal(req.Body)
		if err != nil {
			return nil, "", newErr(apperr.ErrInvalidInput, apperr.ClassInvalidInput, opRequest,
				"请求体无法序列化为 JSON").WithCause(err)
		}
		return payload, "application/json", nil
	}
	if req.Form != nil {
		return []byte(req.Form.Encode()), "application/x-www-form-urlencoded", nil
	}
	return nil, "", nil
}

// acquireSlot 拿到并发闸门；返回释放函数。
func (c *Client) acquireSlot(ctx context.Context) (func(), error) {
	if c.slots == nil {
		return func() {}, nil
	}
	select {
	case c.slots <- struct{}{}:
		return func() { <-c.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// waitBackoff 退避等待：时长由 cfg.Backoff(attempt) 决定，attempt 从 1 开始。
func (c *Client) waitBackoff(ctx context.Context, attempt int) error {
	d := c.backoffFor(attempt)
	if d <= 0 {
		return nil
	}
	// 剩余预算不够睡这一觉：直接判本渠道预算耗尽，不硬撑。
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= d {
		return context.DeadlineExceeded
	}
	return c.sleep(ctx, d)
}

// backoffFor 计算第 attempt 次重试前的等待时长。
//
// cfg.Backoff 为 nil 时用默认退避序列（PRD §7.2：1s、3s）+ ±25% 抖动（固定种子，可测）。
func (c *Client) backoffFor(attempt int) time.Duration {
	if c.cfg.Backoff != nil {
		return c.cfg.Backoff(attempt)
	}
	if attempt < 1 {
		attempt = 1
	}
	var base time.Duration
	if attempt <= len(defaultBackoffSteps) {
		base = defaultBackoffSteps[attempt-1]
	} else {
		shift := attempt - len(defaultBackoffSteps)
		if shift > maxBackoffShift {
			shift = maxBackoffShift
		}
		base = defaultBackoffSteps[len(defaultBackoffSteps)-1] * time.Duration(1<<shift)
	}
	c.randMu.Lock()
	factor := c.rand.Float64()
	c.randMu.Unlock()
	delta := (factor*2 - 1) * defaultBackoffJitter
	d := time.Duration(float64(base) * (1 + delta))
	if d <= 0 {
		d = base
	}
	return d
}

// sleep 执行等待：注入的假时钟优先，否则用可被 ctx 打断的定时器。
func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	if c.opts.Sleep != nil {
		c.opts.Sleep(d)
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// withTotalTimeout 给本渠道（重试 + 退避）套上兜底预算。
func (c *Client) withTotalTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.cfg.TotalTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, c.cfg.TotalTimeout)
}

// contextError 把上下文错误分类为**渠道级**失败。
//
// 本渠道连同重试与退避超过自身预算（TotalTimeout）属于**渠道级超时** → 对外
// ChannelUnavailable（PRD §4.0：渠道网络异常 / 5xx / 超时）。对外 Timeout 只用于
// **整体超时**，由工具/聚合层在工具级 15 秒墙钟耗尽时产出（顶层 ok=false）。
func (c *Client) contextError(err error) *apperr.Error {
	if errors.Is(err, context.Canceled) {
		return newErr(apperr.ErrChannelUnavailable, apperr.ClassNetwork, opDo,
			"请求被调用方取消").WithCause(err)
	}
	msg := "该渠道连同重试与退避超过自身预算"
	if c.cfg.TotalTimeout > 0 {
		msg = "该渠道连同重试与退避超过自身预算（上限 " + c.cfg.TotalTimeout.String() + "）"
	}
	return newErr(apperr.ErrChannelUnavailable, apperr.ClassNetwork, opDo, msg).
		WithAction(apperr.ActionRetryLater).WithCause(err)
}

// normalizeMethod 归一化 HTTP 方法，空值按 GET 处理。
func normalizeMethod(method string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		return http.MethodGet
	}
	return method
}
