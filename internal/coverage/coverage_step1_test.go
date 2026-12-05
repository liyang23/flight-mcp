package coverage_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/coverage"
)

// succeeded / failed / skipped 是构造 Outcome 的小助手，减少测试噪音。
func succeeded(ch channelid.ID) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusSucceeded}
}

func failed(ch channelid.ID, err error) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusFailed, Err: err}
}

func skipped(ch channelid.ID, reason string) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusSkipped, Reason: reason}
}

// buildOK 是「必须构造成功」的断言助手。
func buildOK(t *testing.T, outcomes []coverage.Outcome) coverage.Coverage {
	t.Helper()
	c, err := coverage.Build(outcomes)
	if err != nil {
		t.Fatalf("Build 应当成功，实际报错：%v", err)
	}
	return c
}

// assertInvariantsOne 断言不变式一：queried == succeeded ⊎ failed，且 succeeded ∩ failed == ∅。
func assertInvariantsOne(t *testing.T, c coverage.Coverage) {
	t.Helper()

	succeededSet := toSet(c.ChannelsSucceeded)
	failedSet := failedChannelSet(c)
	queriedSet := toSet(c.ChannelsQueried)

	// 两两互斥。
	for ch := range succeededSet {
		if _, ok := failedSet[ch]; ok {
			t.Errorf("不变式一被破坏：渠道 %q 同时在 channelsSucceeded 与 channelsFailed", ch)
		}
	}
	// 并集相等（集合语义，不看顺序）。
	union := toSet(append(append([]string{}, c.ChannelsSucceeded...), failedChannelNames(c)...))
	if !reflect.DeepEqual(queriedSet, union) {
		t.Errorf("不变式一被破坏：channelsQueried=%v，succeeded ⊎ failed=%v", c.ChannelsQueried, union)
	}
	// 构造出来的 Coverage 必须自洽。
	if err := coverage.Validate(c); err != nil {
		t.Errorf("Validate 对自造结果应当通过，实际报错：%v", err)
	}
}

func toSet(list []string) map[string]struct{} {
	set := make(map[string]struct{}, len(list))
	for _, ch := range list {
		set[ch] = struct{}{}
	}
	return set
}

// failedChannelNames 取出 failed 条目里的渠道名（保持顺序）。
func failedChannelNames(c coverage.Coverage) []string {
	out := make([]string, 0, len(c.ChannelsFailed))
	for _, f := range c.ChannelsFailed {
		out = append(out, f.Channel)
	}
	return out
}

// failedChannelSet 取出 failed 条目里的渠道名集合。
func failedChannelSet(c coverage.Coverage) map[string]struct{} {
	set := make(map[string]struct{}, len(c.ChannelsFailed))
	for _, f := range c.ChannelsFailed {
		set[f.Channel] = struct{}{}
	}
	return set
}

// TestBuildInvariantOne_QueriedEqualsSucceededUnionFailed 覆盖不变式一：
// 三个渠道分别 succeeded / failed / skipped，queried 必须恰好等于 succeeded ⊎ failed。
func TestBuildInvariantOne_QueriedEqualsSucceededUnionFailed(t *testing.T) {
	c := buildOK(t, []coverage.Outcome{
		succeeded(channelid.QunarLowprice),
		failed(channelid.QunarList, apperr.ErrAuthRequired),
		skipped(channelid.FliggyIntlDetail, coverage.ReasonNoCredential),
	})

	wantQueried := []string{"qunar_lowprice", "qunar_list"}
	wantSucceeded := []string{"qunar_lowprice"}
	wantFailed := []string{"qunar_list"}
	wantSkipped := []string{"fliggy_intl_detail"}

	if !reflect.DeepEqual(c.ChannelsQueried, wantQueried) {
		t.Errorf("channelsQueried = %v，期望 %v", c.ChannelsQueried, wantQueried)
	}
	if !reflect.DeepEqual(c.ChannelsSucceeded, wantSucceeded) {
		t.Errorf("channelsSucceeded = %v，期望 %v", c.ChannelsSucceeded, wantSucceeded)
	}
	if len(c.ChannelsFailed) != len(wantFailed) || c.ChannelsFailed[0].Channel != wantFailed[0] {
		t.Errorf("channelsFailed = %v，期望 %v", c.ChannelsFailed, wantFailed)
	}
	if len(c.ChannelsSkipped) != 1 || c.ChannelsSkipped[0].Channel != wantSkipped[0] {
		t.Errorf("channelsSkipped = %v，期望 %v", c.ChannelsSkipped, wantSkipped)
	}

	assertInvariantsOne(t, c)
}

// TestBuildInvariantTwo_SkippedNeverQueried 覆盖不变式二：
// 无凭证的鉴权渠道只出现在 channelsSkipped，不在 queried、不在 failed。
func TestBuildInvariantTwo_SkippedNeverQueried(t *testing.T) {
	c := buildOK(t, []coverage.Outcome{
		succeeded(channelid.FliggyDomestic),
		skipped(channelid.QunarList, ""), // reason 留空 → 按 no_credential 处理
	})

	if len(c.ChannelsQueried) != 1 || c.ChannelsQueried[0] != "fliggy_domestic" {
		t.Errorf("channelsQueried = %v，skipped 的渠道不得出现", c.ChannelsQueried)
	}
	for _, ch := range c.ChannelsQueried {
		if ch == "qunar_list" {
			t.Error("不变式二被破坏：qunar_list 被跳过，却出现在 channelsQueried")
		}
	}
	if len(c.ChannelsFailed) != 0 {
		t.Errorf("channelsFailed = %v，被跳过的渠道不算失败", c.ChannelsFailed)
	}
	if len(c.ChannelsSkipped) != 1 {
		t.Fatalf("channelsSkipped = %v，期望 1 条", c.ChannelsSkipped)
	}
	got := c.ChannelsSkipped[0]
	if got.Channel != "qunar_list" {
		t.Errorf("skipped.channel = %q，期望 qunar_list", got.Channel)
	}
	if got.Reason != coverage.ReasonNoCredential {
		t.Errorf("skipped.reason = %q，期望 %q", got.Reason, coverage.ReasonNoCredential)
	}
	if got.ErrorType != "CredentialRequired" {
		t.Errorf("skipped.errorType = %q，期望 CredentialRequired", got.ErrorType)
	}
	// skipped 的 errorType 必须走 apperr（不硬编码）。
	if want := apperr.KindCode(apperr.ErrNoCredential); got.ErrorType != want {
		t.Errorf("skipped.errorType = %q，期望等于 apperr.KindCode(apperr.ErrNoCredential) 的 %q", got.ErrorType, want)
	}
	if strings.Contains(got.Message, "JSESSIONID") || strings.Contains(got.Message, "cookie") {
		t.Errorf("skipped.message 不得含凭证明文：%q", got.Message)
	}
}

// TestBuildMalformedCredentialSkipped：凭证格式非法（本地判定、不触网）
// → channelsSkipped，reason=malformed_credential，诊断 errorType=CredentialExpired；
// 既不在 channelsQueried、也不在 channelsFailed（不变式一：凡在 failed 的必然在 queried）。
func TestBuildMalformedCredentialSkipped(t *testing.T) {
	c := buildOK(t, []coverage.Outcome{
		skipped(channelid.QunarList, coverage.ReasonMalformedCredential),
	})
	if len(c.ChannelsSkipped) != 1 {
		t.Fatalf("channelsSkipped = %v，期望 1 条", c.ChannelsSkipped)
	}
	got := c.ChannelsSkipped[0]
	if got.Reason != coverage.ReasonMalformedCredential {
		t.Errorf("skipped.reason = %q，期望 %q", got.Reason, coverage.ReasonMalformedCredential)
	}
	if want := apperr.KindCode(apperr.ErrAuthRequired); got.ErrorType != want {
		t.Errorf("skipped.errorType = %q，期望 %q", got.ErrorType, want)
	}
	if got.ErrorType != "CredentialExpired" {
		t.Errorf("skipped.errorType = %q，期望 CredentialExpired", got.ErrorType)
	}
	if len(c.ChannelsQueried) != 0 {
		t.Errorf("channelsQueried = %v，凭证格式非法时不该有渠道被查询", c.ChannelsQueried)
	}
	if len(c.ChannelsFailed) != 0 {
		t.Errorf("channelsFailed = %v，凭证格式非法时不该进失败集合", c.ChannelsFailed)
	}
}

// TestBuildInvariantTwo_SkipReasonOtherThanNoCredential 覆盖：用户显式关闭等跳过原因
// 不是凭证问题，errorType 留空（其余不变式照旧成立）。
func TestBuildInvariantTwo_SkipReasonOtherThanNoCredential(t *testing.T) {
	c := buildOK(t, []coverage.Outcome{
		succeeded(channelid.FliggyDomestic),
		skipped(channelid.FliggyIntlDetail, coverage.ReasonDisabledByUser),
	})

	if len(c.ChannelsSkipped) != 1 {
		t.Fatalf("channelsSkipped = %v，期望 1 条", c.ChannelsSkipped)
	}
	got := c.ChannelsSkipped[0]
	if got.Reason != coverage.ReasonDisabledByUser {
		t.Errorf("skipped.reason = %q，期望 %q", got.Reason, coverage.ReasonDisabledByUser)
	}
	if got.ErrorType != "" {
		t.Errorf("skipped.errorType = %q，非凭证类跳过原因应当留空", got.ErrorType)
	}
	for _, ch := range c.ChannelsQueried {
		if ch == "fliggy_intl_detail" {
			t.Error("不变式二被破坏：被跳过的渠道出现在 channelsQueried")
		}
	}
}

// TestBuildInvariantThree_AllChannelsUnavailable 覆盖不变式三的四种情形。
func TestBuildInvariantThree_AllChannelsUnavailable(t *testing.T) {
	cases := []struct {
		name     string
		outcomes []coverage.Outcome
		wantAll  bool
		wantFail int
	}{
		{
			name: "实际尝试的渠道全部失败 → AllChannelsUnavailable=true",
			// 注：渠道级失败只能注入**渠道级**哨兵（ErrChannelUnavailable 等）。
			// apperr.ErrTimeout 是**整体级**哨兵（对外 Timeout、ok=false、不描述单个渠道），
			// 拿它构造渠道级失败会得到 "Timeout" 的 errorType —— 那是错用，不是实现缺陷。
			outcomes: []coverage.Outcome{
				failed(channelid.QunarLowprice, apperr.ErrChannelUnavailable),
				failed(channelid.FliggyDomestic, apperr.ErrRateLimited),
			},
			wantAll:  true,
			wantFail: 2,
		},
		{
			name: "一个 skipped + 一个 succeeded → false",
			outcomes: []coverage.Outcome{
				skipped(channelid.QunarList, coverage.ReasonNoCredential),
				succeeded(channelid.FliggyDomestic),
			},
			wantAll:  false,
			wantFail: 0,
		},
		{
			name: "全部 skipped（没有任何实际尝试）→ false 且 channelsFailed 为空",
			outcomes: []coverage.Outcome{
				skipped(channelid.QunarList, coverage.ReasonNoCredential),
				skipped(channelid.FliggyIntlDetail, coverage.ReasonNoCredential),
			},
			wantAll:  false,
			wantFail: 0,
		},
		{
			name: "部分失败部分成功 → false",
			outcomes: []coverage.Outcome{
				succeeded(channelid.FliggyDomestic),
				failed(channelid.FliggyIntlCalendar, apperr.ErrRateLimited),
			},
			wantAll:  false,
			wantFail: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := buildOK(t, tc.outcomes)

			if c.AllChannelsUnavailable != tc.wantAll {
				t.Errorf("AllChannelsUnavailable = %v，期望 %v", c.AllChannelsUnavailable, tc.wantAll)
			}
			if c.AllFailed() != tc.wantAll {
				t.Errorf("AllFailed() = %v，期望 %v", c.AllFailed(), tc.wantAll)
			}
			if len(c.ChannelsFailed) != tc.wantFail {
				t.Errorf("len(channelsFailed) = %d，期望 %d", len(c.ChannelsFailed), tc.wantFail)
			}
			// 全部 skipped 的情形：queried 必须为空，且 channelsFailed 为空。
			if tc.wantAll == false && tc.wantFail == 0 {
				for _, ch := range c.ChannelsQueried {
					if ch == "qunar_list" || ch == "fliggy_intl_detail" {
						t.Errorf("被跳过的渠道 %q 不得出现在 channelsQueried", ch)
					}
				}
			}
			assertInvariantsOne(t, c)
		})
	}
}

// TestValidateNegative 覆盖 Validate 的负向用例：手工构造破坏不变式的 Coverage。
func TestValidateNegative(t *testing.T) {
	cases := []struct {
		name    string
		cov     coverage.Coverage
		wantInv string // 期望被指出的不变式
	}{
		{
			name: "同一渠道既 succeeded 又 failed（破坏不变式一的互斥）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{"qunar_list"},
				ChannelsSucceeded: []string{"qunar_list"},
				ChannelsSkipped:   []coverage.Skipped{},
				ChannelsFailed:    []coverage.Failed{{Channel: "qunar_list", ErrorType: "CredentialExpired"}},
			},
			wantInv: "不变式一",
		},
		{
			name: "queried 少了 failed 里的渠道（破坏不变式一的相等）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{},
				ChannelsSucceeded: []string{},
				ChannelsSkipped:   []coverage.Skipped{},
				ChannelsFailed:    []coverage.Failed{{Channel: "qunar_list", ErrorType: "CredentialExpired"}},
			},
			wantInv: "不变式一",
		},
		{
			name: "queried 多了 succeeded/failed 之外的渠道（破坏不变式一的相等）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{"qunar_lowprice", "qunar_list"},
				ChannelsSucceeded: []string{"qunar_lowprice"},
				ChannelsSkipped:   []coverage.Skipped{},
				ChannelsFailed:    []coverage.Failed{},
			},
			wantInv: "不变式一",
		},
		{
			name: "skipped 的渠道出现在 queried（破坏不变式二）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{"qunar_list"},
				ChannelsSucceeded: []string{"qunar_list"},
				ChannelsSkipped:   []coverage.Skipped{{Channel: "qunar_list", Reason: coverage.ReasonNoCredential}},
				ChannelsFailed:    []coverage.Failed{},
			},
			wantInv: "不变式二",
		},
		{
			name: "skipped 的渠道出现在 failed（破坏不变式二）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{"qunar_list"},
				ChannelsSucceeded: []string{},
				ChannelsSkipped:   []coverage.Skipped{{Channel: "qunar_list", Reason: coverage.ReasonNoCredential}},
				ChannelsFailed:    []coverage.Failed{{Channel: "qunar_list", ErrorType: "CredentialExpired"}},
			},
			wantInv: "不变式二",
		},
		{
			name: "allChannelsUnavailable 与实际判定不一致（破坏不变式三）",
			cov: coverage.Coverage{
				ChannelsQueried:        []string{"qunar_lowprice"},
				ChannelsSucceeded:      []string{"qunar_lowprice"},
				ChannelsSkipped:        []coverage.Skipped{},
				ChannelsFailed:         []coverage.Failed{},
				AllChannelsUnavailable: true,
			},
			wantInv: "不变式三",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := coverage.Validate(tc.cov)
			if err == nil {
				t.Fatal("Validate 应当报错，实际通过")
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.wantInv) {
				t.Errorf("错误信息应指出 %s 被破坏，实际：%q", tc.wantInv, msg)
			}
			if !strings.Contains(msg, "coverage") {
				t.Errorf("错误信息应以 coverage 开头，实际：%q", msg)
			}
		})
	}
}

// TestValidatePositive 覆盖 Validate 的正向用例（含集合语义：顺序无关）。
func TestValidatePositive(t *testing.T) {
	c := coverage.Coverage{
		ChannelsQueried:   []string{"qunar_list", "qunar_lowprice"},
		ChannelsSucceeded: []string{"qunar_lowprice", "qunar_list"},
		ChannelsSkipped:   []coverage.Skipped{},
		ChannelsFailed:    []coverage.Failed{},
	}
	if err := coverage.Validate(c); err != nil {
		t.Fatalf("顺序不同但集合相同，Validate 应当通过：%v", err)
	}
}

// TestBuildOrderStable 覆盖顺序稳定：输出顺序与输入顺序一致。
func TestBuildOrderStable(t *testing.T) {
	outcomesA := []coverage.Outcome{
		succeeded(channelid.QunarLowprice),
		failed(channelid.QunarList, apperr.ErrAuthRequired),
		skipped(channelid.FliggyIntlDetail, coverage.ReasonNoCredential),
		succeeded(channelid.FliggyDomestic),
	}
	outcomesB := []coverage.Outcome{
		succeeded(channelid.FliggyDomestic),
		skipped(channelid.FliggyIntlDetail, coverage.ReasonNoCredential),
		failed(channelid.QunarList, apperr.ErrAuthRequired),
		succeeded(channelid.QunarLowprice),
	}

	a := buildOK(t, outcomesA)
	b := buildOK(t, outcomesB)

	wantAQueried := []string{"qunar_lowprice", "qunar_list", "fliggy_domestic"}
	wantBQueried := []string{"fliggy_domestic", "qunar_list", "qunar_lowprice"}
	if !reflect.DeepEqual(a.ChannelsQueried, wantAQueried) {
		t.Errorf("A.channelsQueried = %v，期望 %v", a.ChannelsQueried, wantAQueried)
	}
	if !reflect.DeepEqual(b.ChannelsQueried, wantBQueried) {
		t.Errorf("B.channelsQueried = %v，期望 %v", b.ChannelsQueried, wantBQueried)
	}
	wantASucceeded := []string{"qunar_lowprice", "fliggy_domestic"}
	if !reflect.DeepEqual(a.ChannelsSucceeded, wantASucceeded) {
		t.Errorf("A.channelsSucceeded = %v，期望 %v", a.ChannelsSucceeded, wantASucceeded)
	}
	if len(a.ChannelsFailed) != 1 || a.ChannelsFailed[0].Channel != "qunar_list" {
		t.Errorf("A.channelsFailed = %v，期望 qunar_list", a.ChannelsFailed)
	}
	if len(b.ChannelsFailed) != 1 || b.ChannelsFailed[0].Channel != "qunar_list" {
		t.Errorf("B.channelsFailed = %v，期望 qunar_list", b.ChannelsFailed)
	}
	if len(a.ChannelsSkipped) != 1 || a.ChannelsSkipped[0].Channel != "fliggy_intl_detail" {
		t.Errorf("A.channelsSkipped = %v，期望 fliggy_intl_detail", a.ChannelsSkipped)
	}
	if len(b.ChannelsSkipped) != 1 || b.ChannelsSkipped[0].Channel != "fliggy_intl_detail" {
		t.Errorf("B.channelsSkipped = %v，期望 fliggy_intl_detail", b.ChannelsSkipped)
	}
}

// TestBuildEmpty 覆盖空输入：四个集合都是空数组（非 nil），AllChannelsUnavailable=false。
func TestBuildEmpty(t *testing.T) {
	c := buildOK(t, nil)

	if c.ChannelsQueried == nil || len(c.ChannelsQueried) != 0 {
		t.Errorf("channelsQueried = %#v，期望非 nil 的空切片", c.ChannelsQueried)
	}
	if c.ChannelsSucceeded == nil || len(c.ChannelsSucceeded) != 0 {
		t.Errorf("channelsSucceeded = %#v，期望非 nil 的空切片", c.ChannelsSucceeded)
	}
	if c.ChannelsSkipped == nil || len(c.ChannelsSkipped) != 0 {
		t.Errorf("channelsSkipped = %#v，期望非 nil 的空切片", c.ChannelsSkipped)
	}
	if c.ChannelsFailed == nil || len(c.ChannelsFailed) != 0 {
		t.Errorf("channelsFailed = %#v，期望非 nil 的空切片", c.ChannelsFailed)
	}
	if c.AllChannelsUnavailable {
		t.Error("空输入时 AllChannelsUnavailable 必须是 false")
	}
	if c.AllFailed() {
		t.Error("空输入时 AllFailed() 必须是 false")
	}
	if !c.OK() {
		t.Error("空输入时整体应当 ok=true")
	}

	// 直接 JSON 化应当得到 [] 而不是 null。
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("JSON 化失败：%v", err)
	}
	got := string(raw)
	for _, key := range []string{
		`"channelsQueried":[]`, `"channelsSucceeded":[]`,
		`"channelsSkipped":[]`, `"channelsFailed":[]`,
	} {
		if !strings.Contains(got, key) {
			t.Errorf("JSON %s 里缺少 %s", got, key)
		}
	}
	if strings.Contains(got, "null") {
		t.Errorf("JSON 里不应出现 null：%s", got)
	}
}

// TestFailedErrorTypeMapping 覆盖 failed 条目的 errorType / class / retryAfterSec 映射。
// 映射全部来自 internal/apperr，本包不另写一套。
func TestFailedErrorTypeMapping(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantType    string
		wantClass   string
		wantRetry   int
		wantNoRetry bool
	}{
		{
			name:      "本地有凭证但上游会话失效 → CredentialExpired",
			err:       apperr.ErrAuthRequired,
			wantType:  "CredentialExpired",
			wantClass: apperr.ClassCredentialInvalid,
		},
		{
			name:      "压根没有凭证（即便被误标成 failed）→ 仍按哨兵映射 CredentialRequired",
			err:       apperr.ErrNoCredential,
			wantType:  "CredentialRequired",
			wantClass: apperr.ClassAuthRequired,
		},
		{
			name:      "渠道网络异常 → ChannelUnavailable",
			err:       apperr.ErrChannelUnavailable,
			wantType:  "ChannelUnavailable",
			wantClass: apperr.ClassNetwork,
		},
		{
			name:      "风控拦截 → ChallengeRequired（风控优先，不得归成 CredentialExpired）",
			err:       apperr.ErrRiskControl,
			wantType:  "ChallengeRequired",
			wantClass: apperr.ClassRiskControl,
		},
		{
			name:      "需人工登录 → LoginRequired",
			err:       apperr.ErrLoginRequired,
			wantType:  "LoginRequired",
			wantClass: apperr.ClassLoginRequired,
		},
		{
			name:      "签名校验失败（code=-1 / 1999）→ ChannelUnavailable，细分 signature_failed",
			err:       apperr.ErrSignatureFailed,
			wantType:  "ChannelUnavailable",
			wantClass: apperr.ClassUpstream,
		},
		{
			name:      "上游参数校验失败（bstatus.code=-50）→ ChannelUnavailable，细分 upstream_param_error",
			err:       apperr.ErrUpstreamParamError,
			wantType:  "ChannelUnavailable",
			wantClass: apperr.ClassUpstream,
		},
		{
			name: "限流 → RateLimited 且带 retryAfterSec",
			err: apperr.New(apperr.ErrRateLimited, apperr.ClassRiskControl,
				"fliggy_intl_calendar", "fliggy_intl_calendar.get", "国际日历渠道被限流").
				WithRetryAfter(5 * time.Minute),
			wantType:  "RateLimited",
			wantClass: apperr.ClassRiskControl,
			wantRetry: 300,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := buildOK(t, []coverage.Outcome{failed(channelid.FliggyIntlCalendar, tc.err)})

			if len(c.ChannelsFailed) != 1 {
				t.Fatalf("channelsFailed = %v，期望 1 条", c.ChannelsFailed)
			}
			got := c.ChannelsFailed[0]
			if got.Channel != "fliggy_intl_calendar" {
				t.Errorf("failed.channel = %q，期望 fliggy_intl_calendar", got.Channel)
			}
			if got.ErrorType != tc.wantType {
				t.Errorf("failed.errorType = %q，期望 %q", got.ErrorType, tc.wantType)
			}
			// 映射必须来自 apperr（改动 apperr 即改动本包口径），本包不另写映射表。
			if want := apperr.KindCode(tc.err); got.ErrorType != want {
				t.Errorf("failed.errorType = %q，期望等于 apperr.KindCode 的 %q（映射必须来自 apperr）", got.ErrorType, want)
			}
			if want := apperr.ClassOf(tc.err); got.Class != want {
				t.Errorf("failed.class = %q，期望等于 apperr.ClassOf 的 %q", got.Class, want)
			}
			if got.Class != tc.wantClass {
				t.Errorf("failed.class = %q，期望 %q", got.Class, tc.wantClass)
			}
			if got.RetryAfterSec != tc.wantRetry {
				t.Errorf("failed.retryAfterSec = %d，期望 %d", got.RetryAfterSec, tc.wantRetry)
			}
			if got.Message == "" {
				t.Error("failed.message 不应为空")
			}
		})
	}
}

// TestFailedMessageHasNoCredentialPlaintext 覆盖：failed.message 不得含凭证明文。
func TestFailedMessageHasNoCredentialPlaintext(t *testing.T) {
	err := apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, "qunar_list",
		"qunar_list.get", "去哪儿列表渠道的登录态已失效，请重新登录一次")
	c := buildOK(t, []coverage.Outcome{failed(channelid.QunarList, err)})

	msg := c.ChannelsFailed[0].Message
	if !strings.Contains(msg, "重新登录") {
		t.Errorf("failed.message 应当保留 apperr 的用户文案，实际：%q", msg)
	}
	for _, secret := range []string{"JSESSIONID", "cookie", "Cookie", "session"} {
		if strings.Contains(msg, secret) {
			t.Errorf("failed.message 含有疑似凭证明文片段 %q：%q", secret, msg)
		}
	}
}

// TestBuildRejectsInvalidOutcome 覆盖 Build 对非法输入的拒绝。
func TestBuildRejectsInvalidOutcome(t *testing.T) {
	cases := []struct {
		name     string
		outcomes []coverage.Outcome
		wantMsg  string
	}{
		{
			name:     "渠道标识为空",
			outcomes: []coverage.Outcome{{Channel: "", Status: coverage.StatusSucceeded}},
			wantMsg:  "缺渠道标识",
		},
		{
			name:     "渠道未登记",
			outcomes: []coverage.Outcome{{Channel: channelid.ID("not_a_channel"), Status: coverage.StatusSucceeded}},
			wantMsg:  "未登记",
		},
		{
			name: "机场码解析来源不是比价渠道",
			outcomes: []coverage.Outcome{
				{Channel: channelid.ID(channelid.AirportSuggestSource), Status: coverage.StatusSucceeded},
			},
			wantMsg: "未登记",
		},
		{
			name: "同一渠道出现两次且状态不同",
			outcomes: []coverage.Outcome{
				succeeded(channelid.QunarList),
				failed(channelid.QunarList, apperr.ErrAuthRequired),
			},
			wantMsg: "出现两次且状态不同",
		},
		{
			name: "failed 但没有错误信息",
			outcomes: []coverage.Outcome{
				{Channel: channelid.QunarList, Status: coverage.StatusFailed},
			},
			wantMsg: "没有错误信息",
		},
		{
			name: "状态值非法",
			outcomes: []coverage.Outcome{
				{Channel: channelid.QunarList, Status: coverage.Status("timeout")},
			},
			wantMsg: "状态",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := coverage.Build(tc.outcomes)
			if err == nil {
				t.Fatal("Build 应当报错，实际通过")
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("错误信息应包含 %q，实际：%v", tc.wantMsg, err)
			}
		})
	}
}

// TestBuildDuplicateSameStatusIsIdempotent 覆盖：同一渠道同一状态重复出现时幂等。
func TestBuildDuplicateSameStatusIsIdempotent(t *testing.T) {
	c := buildOK(t, []coverage.Outcome{
		succeeded(channelid.FliggyDomestic),
		succeeded(channelid.FliggyDomestic),
	})

	if !reflect.DeepEqual(c.ChannelsQueried, []string{"fliggy_domestic"}) {
		t.Errorf("channelsQueried = %v，期望只出现一次", c.ChannelsQueried)
	}
	if !reflect.DeepEqual(c.ChannelsSucceeded, []string{"fliggy_domestic"}) {
		t.Errorf("channelsSucceeded = %v，期望只出现一次", c.ChannelsSucceeded)
	}
	assertInvariantsOne(t, c)
}

// TestBuildNoDataStillSucceeded 覆盖：渠道成功但无价（Err = ErrNoData）仍算 succeeded。
func TestBuildNoDataStillSucceeded(t *testing.T) {
	c := buildOK(t, []coverage.Outcome{
		{Channel: channelid.FliggyDomestic, Status: coverage.StatusSucceeded, Err: apperr.ErrNoData},
	})

	if !reflect.DeepEqual(c.ChannelsSucceeded, []string{"fliggy_domestic"}) {
		t.Errorf("channelsSucceeded = %v，成功但无价也算 succeeded", c.ChannelsSucceeded)
	}
	if len(c.ChannelsFailed) != 0 {
		t.Errorf("channelsFailed = %v，期望为空", c.ChannelsFailed)
	}
	if c.AllChannelsUnavailable {
		t.Error("全部成功但无价时不得触发 AllChannelsUnavailable")
	}
}

// TestCoverageHasNoDataEmpty 覆盖包边界：dataEmpty 由上层按「A 类渠道正常但无报价」判定，
// 本包不判定它——领域层结构里不得出现 DataEmpty 字段。
func TestCoverageHasNoDataEmpty(t *testing.T) {
	if _, ok := reflect.TypeOf(coverage.Coverage{}).FieldByName("DataEmpty"); ok {
		t.Error("coverage.Coverage 不得有 DataEmpty 字段：dataEmpty 由上层判定（本包只管四集合）")
	}
	if _, ok := reflect.TypeOf(coverage.Outcome{}).FieldByName("DataEmpty"); ok {
		t.Error("coverage.Outcome 不得有 DataEmpty 字段：dataEmpty 由上层判定")
	}
}

// TestCoverageJSONFieldNames 覆盖：JSON 字段名与 mcpserver 的 DTO 对齐。
func TestCoverageJSONFieldNames(t *testing.T) {
	rateLimited := apperr.New(apperr.ErrRateLimited, apperr.ClassRiskControl,
		"fliggy_intl_calendar", "fliggy_intl_calendar.get", "国际日历渠道被限流").
		WithRetryAfter(5 * time.Minute)

	c := buildOK(t, []coverage.Outcome{
		succeeded(channelid.FliggyDomestic),
		skipped(channelid.QunarList, coverage.ReasonNoCredential),
		failed(channelid.FliggyIntlCalendar, rateLimited),
	})

	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("JSON 化失败：%v", err)
	}
	got := string(raw)

	for _, key := range []string{
		`"channelsQueried"`, `"channelsSucceeded"`, `"channelsSkipped"`, `"channelsFailed"`,
		`"allChannelsUnavailable"`,
		`"channel"`, `"reason"`, `"errorType"`, `"class"`, `"retryAfterSec"`,
	} {
		if !strings.Contains(got, key) {
			t.Errorf("JSON %s 里缺少字段 %s", got, key)
		}
	}
}

// TestOKSemantics 覆盖整体 ok 语义（Step 4 聚合层据此决定 ok 与 errorType）。
func TestOKSemantics(t *testing.T) {
	cases := []struct {
		name     string
		outcomes []coverage.Outcome
		wantOK   bool
	}{
		{
			name: "部分渠道失败 → ok=true",
			outcomes: []coverage.Outcome{
				succeeded(channelid.FliggyDomestic),
				failed(channelid.FliggyIntlCalendar, apperr.ErrRateLimited),
			},
			wantOK: true,
		},
		{
			name: "全部渠道失败 → ok=false",
			outcomes: []coverage.Outcome{
				failed(channelid.FliggyDomestic, apperr.ErrChannelUnavailable),
				failed(channelid.FliggyIntlCalendar, apperr.ErrRateLimited),
			},
			wantOK: false,
		},
		{
			name: "全部 skipped → ok=true",
			outcomes: []coverage.Outcome{
				skipped(channelid.QunarList, coverage.ReasonNoCredential),
			},
			wantOK: true,
		},
		{
			name:     "空输入 → ok=true",
			outcomes: nil,
			wantOK:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := buildOK(t, tc.outcomes)
			if c.OK() != tc.wantOK {
				t.Errorf("OK() = %v，期望 %v", c.OK(), tc.wantOK)
			}
			if c.AllChannelsUnavailable == tc.wantOK {
				t.Errorf("AllChannelsUnavailable = %v 与 ok=%v 应当相反", c.AllChannelsUnavailable, tc.wantOK)
			}
		})
	}
}

// TestBuildWithAllChannels 覆盖：按 channelid.All() 顺序全量传入时的整体表现。
func TestBuildWithAllChannels(t *testing.T) {
	outcomes := make([]coverage.Outcome, 0, len(channelid.All()))
	for _, id := range channelid.All() {
		switch id {
		case channelid.QunarList:
			// 鉴权渠道还没登录过 → 被跳过。
			outcomes = append(outcomes, skipped(id, coverage.ReasonNoCredential))
		case channelid.FliggyIntlCalendar:
			// 上游限流 → 失败。
			outcomes = append(outcomes, failed(id, apperr.ErrRateLimited))
		default:
			outcomes = append(outcomes, succeeded(id))
		}
	}

	c := buildOK(t, outcomes)

	wantQueried := []string{"qunar_lowprice", "fliggy_domestic", "fliggy_intl_calendar", "fliggy_intl_detail"}
	if !reflect.DeepEqual(c.ChannelsQueried, wantQueried) {
		t.Errorf("channelsQueried = %v，期望 %v", c.ChannelsQueried, wantQueried)
	}
	if c.AllChannelsUnavailable {
		t.Error("有渠道成功时不得触发 AllChannelsUnavailable")
	}
	assertInvariantsOne(t, c)
}

// TestErrorsIsMappingConsistency 覆盖：映射来自 apperr 的哨兵，包装后依然成立。
func TestErrorsIsMappingConsistency(t *testing.T) {
	wrapped := fmt.Errorf("上游返回登录页 HTML: %w", apperr.ErrAuthRequired)
	if !errors.Is(wrapped, apperr.ErrAuthRequired) {
		t.Fatal("测试前提不成立：errors.Is 对包装后的哨兵不成立")
	}
	c := buildOK(t, []coverage.Outcome{failed(channelid.QunarList, wrapped)})
	if c.ChannelsFailed[0].ErrorType != "CredentialExpired" {
		t.Errorf("failed.errorType = %q，期望 CredentialExpired", c.ChannelsFailed[0].ErrorType)
	}
	// 上游 code=8 / 登录页 HTML 属「本地有凭证但会话失效」→ 内部 kind 是 credential_invalid，
	// 对外 errorType 是 CredentialExpired；「压根没凭证」才是 auth_required / CredentialRequired。
	if c.ChannelsFailed[0].Class != apperr.ClassCredentialInvalid {
		t.Errorf("failed.class = %q，期望 %q", c.ChannelsFailed[0].Class, apperr.ClassCredentialInvalid)
	}
}
