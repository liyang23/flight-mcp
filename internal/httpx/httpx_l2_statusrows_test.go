package httpx_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/httpx"
)

// 本文件是测试侧（老大-测试）的 L2 用例：覆盖 PRD v1.7（commit c328638）§7.1 降级矩阵里
// **新增的 HTTP 状态行**——HTTP 401 / 407、HTTP 403、其余 4xx（含 404）。
//
// （PRD v1.8（commit 2f23f2b）只补了 §4.1 `channelsSkipped.reason` 的枚举列举，未改口径 →
// 本文件四行的期望值不受影响。）
//
// 为什么单独成文件：internal/coverage/coverage_l2_test.go 里的 §7.1 矩阵是逐行抄表写的，
// v1.7 把矩阵从 17 行扩到 22 行，新增的四个渠道级分支此前没有任何断言。
// 本文件**不改动既有文件**，避免与并行会话对同一批文件的编辑互相覆盖。
//
// 断言分两层，这是测试侧的基本要求：
//   - **对外 errorType**：逐字抄 PRD §7.1 的表格，一个字不改；
//   - **内部 kind**：按 httpx 构造错误时写下的 class 断言，用来给失败分类
//     （parse = 疑似渠道改版、risk_control = 被渠道风控拦了、其余 = 代码/链路问题）。
// 同一个对外 errorType 下面可能藏着不同的内部 kind，只断言对外列会丢信息。
//
// 离线铁律：只注入 httpx.Options.Transport 的假上游，**不发任何真实网络请求**。

// l2StatusUpstream 是注入 httpx.Options.Transport 的假上游：按固定状态码回响应，
// 并记录被调用次数（用来断言「4xx 不重试」与「白名单校验发生在 transport 之前」）。
type l2StatusUpstream struct {
	status int
	body   string
	calls  atomic.Int32
}

func (f *l2StatusUpstream) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return &http.Response{
		StatusCode: f.status,
		Status:     http.StatusText(f.status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Request:    r,
	}, nil
}

// l2StatusClient 造一个注入了假上游的客户端：不限速、白名单只放行 fake.upstream.test。
func l2StatusClient(up *l2StatusUpstream) *httpx.Client {
	cfg := httpx.DefaultConfig()
	cfg.MinInterval = 0
	return httpx.NewWithOptions(cfg, httpx.Options{
		AllowedHosts: []string{"fake.upstream.test"},
		Transport:    up,
		// 假时钟：4xx 不该触发退避，这里注入假时钟是为了「万一触发了也不会真睡」。
		Sleep: func(time.Duration) {},
	})
}

// TestL2_TCAC5_1_PrdV17HTTPStatusRows 覆盖 TC-AC5-1 在 PRD v1.7 新增的 HTTP 状态行。
//
// 每行的期望值逐字抄自 PRD §7.1 的表格（不临场判断）；内部 kind 一列是本测试额外的
// 分类断言（PRD §7.1 表后两条注：403 一律判风控、超时口径）。
func TestL2_TCAC5_1_PrdV17HTTPStatusRows(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		prdRow   string
		wantType string
		wantKind string
	}{
		{
			name:     "HTTP 401 → CredentialExpired",
			status:   http.StatusUnauthorized,
			prdRow:   "HTTP 401 / 407 | 同上（true） | CredentialExpired | 进 channelsFailed",
			wantType: "CredentialExpired",
			wantKind: apperr.KindCredentialInvalid,
		},
		{
			name:     "HTTP 407 → CredentialExpired",
			status:   http.StatusProxyAuthRequired,
			prdRow:   "HTTP 401 / 407 | 同上（true） | CredentialExpired | 进 channelsFailed",
			wantType: "CredentialExpired",
			wantKind: apperr.KindCredentialInvalid,
		},
		{
			// PRD §7.1 表后注：「403 一律判风控」——状态码即判据、不看响应体，
			// 所以这里的响应体刻意给一个**不含任何风控关键词**的普通业务体。
			name:     "HTTP 403 → ChallengeRequired（状态码即判据，不看响应体）",
			status:   http.StatusForbidden,
			body:     `{"ok":true,"data":[]}`,
			prdRow:   "HTTP 403 | 同上（true） | ChallengeRequired（风控） | 进 channelsFailed",
			wantType: "ChallengeRequired",
			wantKind: apperr.KindRiskControl,
		},
		{
			// 对外是 ChannelUnavailable（与 PRD §7.1「其余 4xx（含 404）」一致），
			// 内部 kind 却是 parse —— 这条要单独记住：**疑似渠道改版**，不是代码坏了。
			name:     "HTTP 404 → ChannelUnavailable（内部 kind=parse，疑似渠道改版）",
			status:   http.StatusNotFound,
			prdRow:   "其余 4xx（含 404） | 同上（true） | ChannelUnavailable | 进 channelsFailed",
			wantType: "ChannelUnavailable",
			wantKind: apperr.KindParse,
		},
		{
			name:     "HTTP 418 → ChannelUnavailable（其余 4xx）",
			status:   http.StatusTeapot,
			prdRow:   "其余 4xx（含 404） | 同上（true） | ChannelUnavailable | 进 channelsFailed",
			wantType: "ChannelUnavailable",
			wantKind: apperr.KindHTTPStatus,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == "" {
				body = `{"err":"nope"}`
			}
			up := &l2StatusUpstream{status: tc.status, body: body}
			c := l2StatusClient(up)

			resp, err := c.Do(context.Background(), httpx.Request{URL: "https://fake.upstream.test/api/price"})
			if err == nil {
				t.Fatalf("HTTP %d 时期望报错，得到 nil（PRD §7.1 行：%s）", tc.status, tc.prdRow)
			}
			if resp == nil {
				t.Errorf("收到过响应就必须返回非 nil *Response（HTTP %d）", tc.status)
			}
			if got := apperr.KindCode(err); got != tc.wantType {
				t.Errorf("对外 errorType = %q，期望 %q（PRD §7.1 行：%s）", got, tc.wantType, tc.prdRow)
			}
			if got := apperr.KindOf(err); got != tc.wantKind {
				t.Errorf("内部 kind = %q，期望 %q（PRD §7.1 行：%s）", got, tc.wantKind, tc.prdRow)
			}
			if got := up.calls.Load(); got != 1 {
				t.Errorf("假上游被调用 %d 次，期望恰好 1 次（4xx 一律不重试，PRD §7.2）", got)
			}
			if apperr.IsRetryable(err) {
				t.Errorf("4xx 不得可重试（IsRetryable = true），PRD §7.2「4xx → 不重试」")
			}
		})
	}
}

// TestL2_TCAC13_9_WhitelistBlocksBeforeTransport 覆盖 PRD AC-13-9 与用例集 §1.3 的
// L2 约束：**出站域名白名单校验发生在注入的 transport 之前**，不得被假上游绕过。
//
// 断言方式是「假上游收到的请求数 == 0」——不是看错误文案。
func TestL2_TCAC13_9_WhitelistBlocksBeforeTransport(t *testing.T) {
	up := &l2StatusUpstream{status: http.StatusOK, body: `{"ok":true}`}
	c := l2StatusClient(up)

	// 域名不在白名单里（也不是白名单域名的子域）。
	_, err := c.Do(context.Background(), httpx.Request{URL: "https://not-in-allowlist.test/api/price"})
	if err == nil {
		t.Fatal("白名单外的域名必须报错（PRD AC-13-9）")
	}
	if got := apperr.KindCode(err); got != "InvalidArgument" {
		t.Errorf("对外 errorType = %q，期望 %q（白名单外的请求 → 参数非法）", got, "InvalidArgument")
	}
	if got := up.calls.Load(); got != 0 {
		t.Errorf("白名单校验必须在 transport 之前：假上游被调用 %d 次，期望 0 次", got)
	}
}
