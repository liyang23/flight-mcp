package coverage_test

import (
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/coverage"
)

// 本文件是测试侧（老大-测试）的 L2 用例：覆盖 PRD v1.7（commit c328638）§7.1 降级矩阵
// **新增的四行渠道级分支**在 coverage 层的归属：
//
// （PRD v1.8（commit 2f23f2b）已闭合 §4.1 第 614 行 `channelsSkipped.reason` 的枚举缺口：
// 补上第四个值 `malformed_credential`，**只补列举、未改口径** → 下面第 10 行的断言成立。）
//
//   - HTTP 401 / 407 → 对外 CredentialExpired，进 channelsFailed；
//   - HTTP 403 → 对外 ChallengeRequired（风控），进 channelsFailed；
//   - 其余 4xx（含 404）→ 对外 ChannelUnavailable，进 channelsFailed；
//   - 鉴权渠道**凭证格式非法**（本地判定、不触网）→ 对外 CredentialExpired，
//     进 channelsSkipped（reason="malformed_credential"），**不进 channelsQueried、
//     不进 channelsFailed**。
//
// 为什么单独成文件：internal/coverage/coverage_l2_test.go 里的 §7.1 矩阵是逐行抄表写的，
// v1.7 把矩阵从 17 行扩到 22 行，新增的四行此前没有任何断言。本文件**不改动既有文件**，
// 避免与并行会话对同一批文件的编辑互相覆盖。
//
// **第 22 行「整体超时（工具级 15 秒墙钟耗尽，未取得任何渠道结果）」本文件不收**：
// 它是**整体级**判定（ok=false、errorType=Timeout、四集合全空），由第三批聚合层产出；
// httpx 现在不再产出 ErrTimeout（研发 f53e035），coverage 层表达不了这一行——
// 等第三批聚合层落地后再补断言。
//
// 期望值逐字抄自 PRD §7.1 的表格，不临场判断。

// l2v17Failed 造一条「渠道失败」的结果（实际发起过请求 → 进 queried + failed）。
func l2v17Failed(ch channelid.ID, err error) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusFailed, Err: err}
}

// l2v17Succeeded 造一条「渠道成功」的结果。
func l2v17Succeeded(ch channelid.ID) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusSucceeded}
}

// TestL2_TCAC5_1_PrdV17CoverageRows 覆盖 TC-AC5-1（PRD v1.7 起共 22 行）里
// 此前没有断言的四行渠道级分支。
func TestL2_TCAC5_1_PrdV17CoverageRows(t *testing.T) {
	credentialExpired := apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid,
		channelid.QunarList.String(), "httpx.do", "上游要求登录（HTTP 401）")
	riskControl := apperr.New(apperr.ErrRiskControl, apperr.ClassRiskControl,
		channelid.QunarList.String(), "httpx.do", "上游风控拦截（HTTP 403）")
	notFound := apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
		channelid.QunarList.String(), "httpx.do", "上游接口不存在（HTTP 404），上游结构可能已变")
	other4xx := apperr.New(apperr.ErrUpstreamParamError, apperr.ClassHTTPStatus,
		channelid.FliggyIntlCalendar.String(), "httpx.do", "上游拒绝请求（HTTP 418）")

	cases := []struct {
		name string
		// prdRow 是 PRD §7.1 的行（逐行抄表）。
		prdRow       string
		outcomes     []coverage.Outcome
		wantType     string
		wantClass    string
		wantQueried  []string
		wantFailed   []string
		wantSkipped  []string
		wantSkippedR string
	}{
		{
			name:   "HTTP 401 / 407 → CredentialExpired（进 channelsFailed）",
			prdRow: "HTTP 401 / 407 | 同上（true） | CredentialExpired | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2v17Succeeded(channelid.FliggyDomestic),
				l2v17Failed(channelid.QunarList, credentialExpired),
			},
			wantType:    "CredentialExpired",
			wantClass:   apperr.KindCredentialInvalid,
			wantQueried: []string{"fliggy_domestic", "qunar_list"},
			wantFailed:  []string{"qunar_list"},
			wantSkipped: []string{},
		},
		{
			name:   "HTTP 403 → ChallengeRequired（进 channelsFailed）",
			prdRow: "HTTP 403 | 同上（true） | ChallengeRequired（风控） | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2v17Succeeded(channelid.FliggyDomestic),
				l2v17Failed(channelid.QunarList, riskControl),
			},
			wantType:    "ChallengeRequired",
			wantClass:   apperr.KindRiskControl,
			wantQueried: []string{"fliggy_domestic", "qunar_list"},
			wantFailed:  []string{"qunar_list"},
			wantSkipped: []string{},
		},
		{
			// 404：对外 ChannelUnavailable（与 §7.1「其余 4xx（含 404）」一致），
			// 内部 class 是 parse —— **疑似渠道改版**，不是代码坏了。
			name:   "HTTP 404 → ChannelUnavailable（进 channelsFailed，内部 class=parse）",
			prdRow: "其余 4xx（含 404） | 同上（true） | ChannelUnavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2v17Succeeded(channelid.FliggyDomestic),
				l2v17Failed(channelid.QunarList, notFound),
			},
			wantType:    "ChannelUnavailable",
			wantClass:   apperr.KindParse,
			wantQueried: []string{"fliggy_domestic", "qunar_list"},
			wantFailed:  []string{"qunar_list"},
			wantSkipped: []string{},
		},
		{
			name:   "其余 4xx → ChannelUnavailable（进 channelsFailed）",
			prdRow: "其余 4xx（含 404） | 同上（true） | ChannelUnavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2v17Succeeded(channelid.FliggyDomestic),
				l2v17Failed(channelid.FliggyIntlCalendar, other4xx),
			},
			wantType:    "ChannelUnavailable",
			wantClass:   apperr.KindHTTPStatus,
			wantQueried: []string{"fliggy_domestic", "fliggy_intl_calendar"},
			wantFailed:  []string{"fliggy_intl_calendar"},
			wantSkipped: []string{},
		},
		{
			// 凭证格式非法：本地判定、**不触网** → 只进 channelsSkipped，
			// 既不在 queried 也不在 failed（AC-5.9 不变式一：凡在 failed 的必然在 queried）。
			name:   "鉴权渠道凭证格式非法 → CredentialExpired（进 channelsSkipped，不触网）",
			prdRow: "鉴权渠道凭证格式非法（本地判定，不触网） | 同上（true） | CredentialExpired（诊断用） | 进 channelsSkipped（reason=malformed_credential），不进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2v17Succeeded(channelid.FliggyDomestic),
				{
					Channel: channelid.QunarList,
					Status:  coverage.StatusSkipped,
					Reason:  coverage.ReasonMalformedCredential,
				},
			},
			wantType:     "CredentialExpired",
			wantClass:    "",
			wantQueried:  []string{"fliggy_domestic"},
			wantFailed:   []string{},
			wantSkipped:  []string{"qunar_list"},
			wantSkippedR: coverage.ReasonMalformedCredential,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := coverage.Build(tc.outcomes)
			if err != nil {
				t.Fatalf("coverage.Build 失败：%v（PRD §7.1 行：%s）", err, tc.prdRow)
			}
			if err := coverage.Validate(c); err != nil {
				t.Fatalf("三条不变式被破坏：%v", err)
			}
			if !c.OK() {
				t.Errorf("ok = false，期望 true（其余渠道成功则整体 ok=true；PRD §7.1 行：%s）", tc.prdRow)
			}
			if c.AllChannelsUnavailable {
				t.Errorf("allChannelsUnavailable = true，期望 false（被跳过的渠道不参与该判定）")
			}
			l2v17AssertSame(t, "channelsQueried", c.ChannelsQueried, tc.wantQueried)
			l2v17AssertSame(t, "channelsFailed", l2v17FailedChannels(c), tc.wantFailed)
			l2v17AssertSame(t, "channelsSkipped", l2v17SkippedChannels(c), tc.wantSkipped)

			if len(tc.wantFailed) == 1 {
				f := c.ChannelsFailed[0]
				if f.ErrorType != tc.wantType {
					t.Errorf("channelsFailed 的 errorType = %q，期望 %q（PRD §7.1 行：%s）", f.ErrorType, tc.wantType, tc.prdRow)
				}
				if f.Class != tc.wantClass {
					t.Errorf("channelsFailed 的 class = %q，期望 %q（内部 kind；PRD §7.1 行：%s）", f.Class, tc.wantClass, tc.prdRow)
				}
			}
			if len(tc.wantSkipped) == 1 {
				s := c.ChannelsSkipped[0]
				if s.Reason != tc.wantSkippedR {
					t.Errorf("channelsSkipped 的 reason = %q，期望 %q（PRD §7.1 行：%s）", s.Reason, tc.wantSkippedR, tc.prdRow)
				}
				if s.ErrorType != tc.wantType {
					t.Errorf("channelsSkipped 的诊断 errorType = %q，期望 %q（PRD §7.1 行：%s）", s.ErrorType, tc.wantType, tc.prdRow)
				}
			}
		})
	}
}

// l2v17FailedChannels 取 channelsFailed 里的渠道名（保持顺序）。
func l2v17FailedChannels(c coverage.Coverage) []string {
	out := []string{}
	for _, f := range c.ChannelsFailed {
		out = append(out, f.Channel)
	}
	return out
}

// l2v17SkippedChannels 取 channelsSkipped 里的渠道名（保持顺序）。
func l2v17SkippedChannels(c coverage.Coverage) []string {
	out := []string{}
	for _, s := range c.ChannelsSkipped {
		out = append(out, s.Channel)
	}
	return out
}

// l2v17AssertSame 比较两个渠道名列表（顺序敏感）。
func l2v17AssertSame(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s = %v，期望 %v", what, got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s = %v，期望 %v", what, got, want)
			return
		}
	}
}
