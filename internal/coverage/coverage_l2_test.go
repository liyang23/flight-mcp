package coverage_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/coverage"
)

// 本文件是 L1/L2 批次（内部纯函数契约）的 coverage 侧用例。
//
// 覆盖用例：
//   - TC-AC5-16 🔒（AC-5.9：coverage 四集合的三条不变式，四种组合各跑一遍）；
//   - TC-AC5-14（AC-5.6：鉴权渠道无凭证 → channelsSkipped，不是 failed，不触发 AllChannelsUnavailable）；
//   - TC-AC5-15（AC-5.7：code=8 → CredentialExpired；code=-1 → ChannelUnavailable 细分 signature_failed，且不得记为无数据）；
//   - TC-AC5-1（PRD §7.1 降级矩阵里 coverage/apperr 能判的行：表驱动逐行断言 ok / errorType / 四集合 / dataEmpty）。
//
// 口径来源：
//   - PRD §4.1「coverage 四集合」与用例集 §1.2.2「渠道集合口径（四集合定义）」—— 三条不变式的唯一权威；
//   - PRD §7.1「降级矩阵」—— 每一行的期望 ok / errorType / coverage 集合 / 数据，**逐行抄表，不临场判断**；
//   - PRD v1.4 裁定：dataEmpty **只由 A 类（免凭证）渠道决定**，鉴权渠道的缺席不得置 dataEmpty=true；
//   - PM 2026-12-05 口径裁定 ①：渠道级（单次请求）超时 → 对外 ChannelUnavailable；
//     Timeout 只用于**整体**超时（整个比价流程超时、拿不到任何渠道结果）。内部 kind 仍是 network。
//
// 命名与包约定（与研发同目录并存，函数名与包级标识符互不冲突）：
//   - 本文件用外部测试包 package coverage_test；研发同目录也用外部测试包，但助手函数一律加 l2_ 前缀避免重名；
//   - L2 一律用 TestL2_ 前缀，文件名 *_l2_test.go。
//
// 铁律：纯函数，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用 SENTINEL_* 假值，不构造、不读取、不断言任何真实凭证。

// l2Succeeded / l2Failed / l2Skipped 是构造 Outcome 的小助手（前缀 l2_ 以避开研发 step1 测试里的同名助手）。
func l2Succeeded(ch channelid.ID) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusSucceeded}
}

func l2Failed(ch channelid.ID, err error) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusFailed, Err: err}
}

func l2Skipped(ch channelid.ID, reason string) coverage.Outcome {
	return coverage.Outcome{Channel: ch, Status: coverage.StatusSkipped, Reason: reason}
}

// l2Build 构造 coverage，构造失败即测试失败。
func l2Build(t *testing.T, outcomes []coverage.Outcome) coverage.Coverage {
	t.Helper()
	c, err := coverage.Build(outcomes)
	if err != nil {
		t.Fatalf("coverage.Build 应当成功，实际报错：%v", err)
	}
	return c
}

// l2Set 把渠道列表转成集合（去掉重复）。
func l2Set(list []string) map[string]struct{} {
	set := make(map[string]struct{}, len(list))
	for _, ch := range list {
		set[ch] = struct{}{}
	}
	return set
}

// l2FailedNames 取出 failed 条目里的渠道名（保持顺序）。
func l2FailedNames(c coverage.Coverage) []string {
	out := make([]string, 0, len(c.ChannelsFailed))
	for _, f := range c.ChannelsFailed {
		out = append(out, f.Channel)
	}
	return out
}

// l2DeriveDataEmpty 按 PRD v1.4 裁定机械实现 dataEmpty 的判定：
//
//	dataEmpty = true ⟺ 存在「实际发起过请求且成功」的 A 类（免凭证）渠道，
//	              且这些 A 类渠道的报价条数合计为 0。
//
// 鉴权渠道（B/C 类）的缺席（无论 channelsSkipped 还是 channelsFailed）一律不得把它置 true。
// 覆盖层（internal/coverage）不判定 dataEmpty —— 由上层聚合层按「A 类渠道的报价条数 + 渠道类别」决定，
// 所以本文件把 A 类渠道的报价条数作为显式输入喂进来，而不是在覆盖层里另立一个口径。
func l2DeriveDataEmpty(c coverage.Coverage, aClassQuotes map[string]int) bool {
	total := 0
	hasAClass := false
	for _, ch := range c.ChannelsSucceeded {
		capability, ok := channel.CapabilityOf(channelid.ID(ch))
		if !ok || capability.AuthClass != channel.AuthClassNone {
			// 非 A 类渠道不参与 dataEmpty 判定。
			continue
		}
		hasAClass = true
		total += aClassQuotes[ch]
	}
	return hasAClass && total == 0
}

// l2AssertInvariants 逐条断言 AC-5.9 的三条不变式（用例集 §1.2.2 写死的同一套定义）。
func l2AssertInvariants(t *testing.T, c coverage.Coverage) {
	t.Helper()

	queried := l2Set(c.ChannelsQueried)
	succeeded := l2Set(c.ChannelsSucceeded)
	failed := l2Set(l2FailedNames(c))

	// ① 并集相等 + 两两互斥：channelsQueried == channelsSucceeded ⊎ channelsFailed。
	for ch := range succeeded {
		if _, ok := failed[ch]; ok {
			t.Errorf("不变式一（互斥）被破坏：渠道 %q 同时出现在 channelsSucceeded 与 channelsFailed", ch)
		}
	}
	union := make(map[string]struct{}, len(succeeded)+len(failed))
	for ch := range succeeded {
		union[ch] = struct{}{}
	}
	for ch := range failed {
		union[ch] = struct{}{}
	}
	if !reflect.DeepEqual(queried, union) {
		t.Errorf("不变式一（并集相等）被破坏：channelsQueried=%v，channelsSucceeded ⊎ channelsFailed=%v",
			c.ChannelsQueried, union)
	}

	// ② channelsSkipped ∩ channelsQueried == ∅（被跳过的渠道压根没发起过请求）。
	for _, s := range c.ChannelsSkipped {
		if _, ok := queried[s.Channel]; ok {
			t.Errorf("不变式二被破坏：被跳过的渠道 %q 出现在 channelsQueried", s.Channel)
		}
		if _, ok := succeeded[s.Channel]; ok {
			t.Errorf("不变式二被破坏：被跳过的渠道 %q 出现在 channelsSucceeded", s.Channel)
		}
		if _, ok := failed[s.Channel]; ok {
			t.Errorf("不变式二被破坏：被跳过的渠道 %q 出现在 channelsFailed", s.Channel)
		}
	}

	// ③ AllChannelsUnavailable 只在「实际尝试的渠道非空且全部失败」时为 true（被跳过的渠道不参与）。
	wantAll := len(c.ChannelsQueried) > 0 && len(c.ChannelsSucceeded) == 0
	if c.AllChannelsUnavailable != wantAll {
		t.Errorf("不变式三被破坏：AllChannelsUnavailable=%v，实际判定=%v", c.AllChannelsUnavailable, wantAll)
	}
	if c.AllFailed() != wantAll {
		t.Errorf("不变式三被破坏：AllFailed()=%v，实际判定=%v", c.AllFailed(), wantAll)
	}
	if c.OK() == wantAll {
		t.Errorf("OK()=%v 与「实际尝试的渠道非空且全部失败」=%v 应当相反", c.OK(), wantAll)
	}

	// 覆盖层自带的自校验也必须通过。
	if err := coverage.Validate(c); err != nil {
		t.Errorf("coverage.Validate 应当通过，实际报错：%v", err)
	}
}

// TestL2_TCAC5_16_ThreeInvariantsAcrossFourCombinations 覆盖 TC-AC5-16 🔒（AC-5.9）：
// 三种渠道各返回一个结果（其中 qunar_list 无凭证），四种组合各跑一遍：
// ① 全成功；② 一个失败、其余成功；③ 全失败；④ qunar_list 无凭证、其余成功。
//
// 断言：AC-5.9 的三条不变式逐条成立 + 四集合的取值 + ok / AllChannelsUnavailable。
func TestL2_TCAC5_16_ThreeInvariantsAcrossFourCombinations(t *testing.T) {
	cases := []struct {
		name          string
		outcomes      []coverage.Outcome
		wantOK        bool
		wantAllFailed bool
		wantQueried   []string
		wantSucceeded []string
		wantSkipped   []string
		wantFailed    []string
	}{
		{
			name: "① 全成功",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.QunarLowprice),
				l2Succeeded(channelid.FliggyDomestic),
				l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
			},
			wantOK:        true,
			wantAllFailed: false,
			wantQueried:   []string{"qunar_lowprice", "fliggy_domestic"},
			wantSucceeded: []string{"qunar_lowprice", "fliggy_domestic"},
			wantSkipped:   []string{"qunar_list"},
			wantFailed:    []string{},
		},
		{
			name: "② 一个失败、其余成功",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.QunarLowprice),
				l2Failed(channelid.FliggyDomestic, apperr.ErrChannelUnavailable),
				l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
			},
			wantOK:        true,
			wantAllFailed: false,
			wantQueried:   []string{"qunar_lowprice", "fliggy_domestic"},
			wantSucceeded: []string{"qunar_lowprice"},
			wantSkipped:   []string{"qunar_list"},
			wantFailed:    []string{"fliggy_domestic"},
		},
		{
			name: "③ 全失败",
			outcomes: []coverage.Outcome{
				l2Failed(channelid.QunarLowprice, apperr.ErrChannelUnavailable),
				l2Failed(channelid.FliggyDomestic, apperr.ErrChannelUnavailable),
				l2Failed(channelid.QunarList, apperr.ErrAuthRequired),
			},
			wantOK:        false,
			wantAllFailed: true,
			wantQueried:   []string{"qunar_lowprice", "fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_lowprice", "fliggy_domestic", "qunar_list"},
		},
		{
			name: "④ qunar_list 无凭证、其余成功（被跳过的渠道不参与 AllChannelsUnavailable 判定）",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.QunarLowprice),
				l2Succeeded(channelid.FliggyDomestic),
				l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
			},
			wantOK:        true,
			wantAllFailed: false,
			wantQueried:   []string{"qunar_lowprice", "fliggy_domestic"},
			wantSucceeded: []string{"qunar_lowprice", "fliggy_domestic"},
			wantSkipped:   []string{"qunar_list"},
			wantFailed:    []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := l2Build(t, tc.outcomes)

			if !reflect.DeepEqual(c.ChannelsQueried, tc.wantQueried) {
				t.Errorf("channelsQueried = %v，期望 %v", c.ChannelsQueried, tc.wantQueried)
			}
			if !reflect.DeepEqual(c.ChannelsSucceeded, tc.wantSucceeded) {
				t.Errorf("channelsSucceeded = %v，期望 %v", c.ChannelsSucceeded, tc.wantSucceeded)
			}
			if !reflect.DeepEqual(l2FailedNames(c), tc.wantFailed) {
				t.Errorf("channelsFailed 的渠道 = %v，期望 %v", l2FailedNames(c), tc.wantFailed)
			}
			gotSkipped := make([]string, 0, len(c.ChannelsSkipped))
			for _, s := range c.ChannelsSkipped {
				gotSkipped = append(gotSkipped, s.Channel)
			}
			if !reflect.DeepEqual(gotSkipped, tc.wantSkipped) {
				t.Errorf("channelsSkipped 的渠道 = %v，期望 %v", gotSkipped, tc.wantSkipped)
			}
			if c.AllChannelsUnavailable != tc.wantAllFailed {
				t.Errorf("AllChannelsUnavailable = %v，期望 %v", c.AllChannelsUnavailable, tc.wantAllFailed)
			}
			if c.OK() != tc.wantOK {
				t.Errorf("OK() = %v，期望 %v", c.OK(), tc.wantOK)
			}

			// 三条不变式逐条成立。
			l2AssertInvariants(t, c)
		})
	}
}

// TestL2_TCAC5_16_ValidateRejectsBrokenInvariants 覆盖 TC-AC5-16 的另一半：
// 不变式是「构造保证」的，但 Validate 必须能识别出被破坏的 Coverage（防止上层手填集合时漏检）。
func TestL2_TCAC5_16_ValidateRejectsBrokenInvariants(t *testing.T) {
	cases := []struct {
		name     string
		cov      coverage.Coverage
		wantHint string
	}{
		{
			name: "同一渠道既 succeeded 又 failed（破坏不变式一的互斥）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{"qunar_list"},
				ChannelsSucceeded: []string{"qunar_list"},
				ChannelsSkipped:   []coverage.Skipped{},
				ChannelsFailed:    []coverage.Failed{{Channel: "qunar_list", ErrorType: "CredentialExpired"}},
			},
			wantHint: "不变式一",
		},
		{
			// 只破坏不变式二：queried 里带 qunar_list，succeeded 里也带它（保持不变式一成立），
			// 同时它又出现在 channelsSkipped 里。
			name: "skipped 的渠道出现在 queried（破坏不变式二）",
			cov: coverage.Coverage{
				ChannelsQueried:   []string{"qunar_list"},
				ChannelsSucceeded: []string{"qunar_list"},
				ChannelsSkipped:   []coverage.Skipped{{Channel: "qunar_list", Reason: coverage.ReasonNoCredential}},
				ChannelsFailed:    []coverage.Failed{},
			},
			wantHint: "不变式二",
		},
		{
			name: "AllChannelsUnavailable 与实际判定不一致（破坏不变式三）",
			cov: coverage.Coverage{
				ChannelsQueried:        []string{"qunar_lowprice"},
				ChannelsSucceeded:      []string{"qunar_lowprice"},
				ChannelsSkipped:        []coverage.Skipped{},
				ChannelsFailed:         []coverage.Failed{},
				AllChannelsUnavailable: true,
			},
			wantHint: "不变式三",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := coverage.Validate(tc.cov)
			if err == nil {
				t.Fatal("Validate 应当报错，实际通过")
			}
			if !strings.Contains(err.Error(), tc.wantHint) {
				t.Errorf("错误信息应指出 %s 被破坏，实际：%q", tc.wantHint, err.Error())
			}
		})
	}
}

// TestL2_TCAC5_14_NoCredentialIsSkippedNotFailed 覆盖 TC-AC5-14（AC-5.6）：
// 鉴权渠道压根没凭证 → 进 channelsSkipped（reason=no_credential，诊断 errorType=CredentialRequired），
// 不进 channelsFailed、不在 channelsQueried、不触发 AllChannelsUnavailable，整体 ok=true。
func TestL2_TCAC5_14_NoCredentialIsSkippedNotFailed(t *testing.T) {
	c := l2Build(t, []coverage.Outcome{
		l2Succeeded(channelid.QunarLowprice),
		l2Succeeded(channelid.FliggyDomestic),
		l2Succeeded(channelid.FliggyIntlCalendar),
		l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
	})

	// 该渠道只在 channelsSkipped 里。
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
	// 渠道级诊断 errorType 语义是 CredentialRequired（诊断用，整体不算错误）。
	if got.ErrorType != "CredentialRequired" {
		t.Errorf("skipped.errorType = %q，期望 CredentialRequired", got.ErrorType)
	}
	if want := apperr.KindCode(apperr.ErrNoCredential); got.ErrorType != want {
		t.Errorf("skipped.errorType = %q，期望等于 apperr.KindCode(ErrNoCredential) 的 %q", got.ErrorType, want)
	}

	// 不在 queried、不在 failed。
	for _, ch := range c.ChannelsQueried {
		if ch == "qunar_list" {
			t.Error("qunar_list 无凭证时压根没发起过请求，不得出现在 channelsQueried")
		}
	}
	for _, f := range c.ChannelsFailed {
		if f.Channel == "qunar_list" {
			t.Error("qunar_list 无凭证是「跳过」不是「失败」，不得出现在 channelsFailed")
		}
	}
	if len(c.ChannelsFailed) != 0 {
		t.Errorf("channelsFailed = %v，期望为空", c.ChannelsFailed)
	}

	// 不触发 AllChannelsUnavailable，整体 ok=true。
	if c.AllChannelsUnavailable {
		t.Error("无凭证的鉴权渠道被跳过，不得触发 AllChannelsUnavailable")
	}
	if c.AllFailed() {
		t.Error("AllFailed() 必须是 false")
	}
	if !c.OK() {
		t.Error("整体 ok 必须是 true（鉴权渠道无凭证是正常状态，不是故障）")
	}

	// A 类渠道报价完整（其余渠道照常成功）。
	if len(c.ChannelsSucceeded) != 3 {
		t.Errorf("channelsSucceeded = %v，期望 3 条（A 类渠道报价完整）", c.ChannelsSucceeded)
	}

	l2AssertInvariants(t, c)
}

// TestL2_TCAC5_15_Code8IsCredentialExpiredAndCodeMinus1IsSignatureFailure 覆盖 TC-AC5-15（AC-5.7）：
//
//   - 凭证失效（上游 code=8 / 登录页 HTML）→ 进 channelsFailed，errorType=CredentialExpired，不重试；
//   - 签名校验失败（上游 code=-1 / bstatus.code=1999）→ 进 channelsFailed，errorType=ChannelUnavailable
//     （内部细分 signature_failed），**不得**记为 dataEmpty（不是「查不到价」）。
//
// 上游信号 → 哨兵的那一步在 internal/httpx；本文件守哨兵 → 对外 errorType 与四集合归属。
func TestL2_TCAC5_15_Code8IsCredentialExpiredAndCodeMinus1IsSignatureFailure(t *testing.T) {
	t.Run("code=8 / 登录页 HTML → CredentialExpired，不重试", func(t *testing.T) {
		c := l2Build(t, []coverage.Outcome{
			l2Succeeded(channelid.FliggyDomestic),
			l2Failed(channelid.QunarList, apperr.ErrAuthRequired),
		})

		if len(c.ChannelsFailed) != 1 {
			t.Fatalf("channelsFailed = %v，期望 1 条", c.ChannelsFailed)
		}
		f := c.ChannelsFailed[0]
		if f.Channel != "qunar_list" {
			t.Errorf("failed.channel = %q，期望 qunar_list", f.Channel)
		}
		if f.ErrorType != "CredentialExpired" {
			t.Errorf("failed.errorType = %q，期望 CredentialExpired", f.ErrorType)
		}
		if f.Class != apperr.ClassCredentialInvalid {
			t.Errorf("failed.class = %q，期望 %q", f.Class, apperr.ClassCredentialInvalid)
		}
		if apperr.IsRetryable(apperr.ErrAuthRequired) {
			t.Error("凭证失效不得重试（PRD §7.2）")
		}
		// 其余渠道结果照常返回：整体 ok=true，A 类渠道报价完整。
		if !c.OK() {
			t.Error("部分渠道失败时整体 ok 必须是 true")
		}
		if c.AllChannelsUnavailable {
			t.Error("只有一个渠道失败，不得触发 AllChannelsUnavailable")
		}
		if len(c.ChannelsSucceeded) != 1 || c.ChannelsSucceeded[0] != "fliggy_domestic" {
			t.Errorf("channelsSucceeded = %v，期望 [fliggy_domestic]", c.ChannelsSucceeded)
		}
		l2AssertInvariants(t, c)
	})

	t.Run("code=-1 / 1999 → ChannelUnavailable（细分 signature_failed），不得记为无数据", func(t *testing.T) {
		sig := apperr.New(apperr.ErrSignatureFailed, apperr.ClassUpstream, "qunar_list",
			"httpx.do", "上游签名校验失败（signature_failed）")

		c := l2Build(t, []coverage.Outcome{
			l2Succeeded(channelid.FliggyDomestic),
			l2Failed(channelid.QunarList, sig),
		})

		if len(c.ChannelsFailed) != 1 {
			t.Fatalf("channelsFailed = %v，期望 1 条", c.ChannelsFailed)
		}
		f := c.ChannelsFailed[0]
		if f.ErrorType != "ChannelUnavailable" {
			t.Errorf("failed.errorType = %q，期望 ChannelUnavailable", f.ErrorType)
		}
		if f.Class != apperr.KindUpstream {
			t.Errorf("failed.class = %q，期望 %q（细分体现在 class 与文案上，不另造 errorType）", f.Class, apperr.KindUpstream)
		}
		if !strings.Contains(f.Message, "signature_failed") {
			t.Errorf("failed.message = %q，期望含细分 signature_failed", f.Message)
		}
		if apperr.IsRetryable(sig) {
			t.Error("签名校验失败不得重试（PRD §7.2）")
		}
		// 不得记为「无数据」：该渠道进 failed，不进 succeeded；A 类渠道有报价 → dataEmpty=false。
		for _, ch := range c.ChannelsSucceeded {
			if ch == "qunar_list" {
				t.Error("签名失败的渠道不得出现在 channelsSucceeded（不是「成功但无价」）")
			}
		}
		if got := l2DeriveDataEmpty(c, map[string]int{"fliggy_domestic": 1}); got {
			t.Error("签名失败不得记为 dataEmpty（不是「查不到价」）")
		}
		l2AssertInvariants(t, c)
	})
}

// TestL2_TCAC5_1_DegradationMatrix 覆盖 TC-AC5-1：按 PRD §7.1 降级矩阵里
// **coverage / apperr 能判的行**逐行断言 ok / errorType / 四集合 / dataEmpty。
//
// 期望值逐行抄自 PRD §7.1 的表格，不临场判断。
// 矩阵里「参数非法」（整体级 InvalidArgument）与「国际线只有日期级数据」（报价级 durationKnown）
// 两行不由 coverage 层判定，分别在 TC-AC4-11（apperr 层）与报价层用例里覆盖，本文件不收。
//
// dataEmpty 的口径：PRD v1.4 裁定「只由 A 类（免凭证）渠道决定」——
// 鉴权渠道的缺席（无论 skipped 还是 failed）不得置 dataEmpty=true。
// 覆盖层不判定 dataEmpty，故这里把 A 类渠道的报价条数作为显式输入喂进 l2DeriveDataEmpty。
func TestL2_TCAC5_1_DegradationMatrix(t *testing.T) {
	rateLimited := apperr.New(apperr.ErrRateLimited, apperr.ClassRiskControl,
		"fliggy_intl_calendar", "httpx.do", "上游限流（HTTP 429）").WithRetryAfter(5 * time.Minute)
	serverError := apperr.New(apperr.ErrChannelUnavailable, apperr.ClassHTTPStatus,
		"fliggy_intl_calendar", "httpx.do", "上游返回 5xx（HTTP 503），渠道暂时不可用")
	signatureFailed := apperr.New(apperr.ErrSignatureFailed, apperr.ClassUpstream,
		"qunar_list", "httpx.do", "上游签名校验失败（signature_failed）")

	cases := []struct {
		name string
		// PRD §7.1 的行（逐行抄表）
		prdRow   string
		outcomes []coverage.Outcome
		wantOK   bool
		// wantTopType 是顶层 errorType；ok=true 的行没有顶层错误。
		wantTopType string
		// wantTypes 是渠道级 errorType（渠道 → errorType）。
		wantTypes     map[string]string
		wantQueried   []string
		wantSucceeded []string
		wantSkipped   []string
		wantFailed    []string
		wantDataEmpty bool
		aClassQuotes  map[string]int
	}{
		{
			name:   "渠道网络异常",
			prdRow: "渠道网络异常 / 5xx / 超时 | 其他渠道成功则 true | ChannelUnavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.FliggyIntlCalendar, apperr.ErrChannelUnavailable),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"fliggy_intl_calendar": "ChannelUnavailable"},
			wantQueried:   []string{"fliggy_domestic", "fliggy_intl_calendar"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"fliggy_intl_calendar"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "渠道 5xx",
			prdRow: "渠道网络异常 / 5xx / 超时 | 其他渠道成功则 true | ChannelUnavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.FliggyIntlCalendar, serverError),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"fliggy_intl_calendar": "ChannelUnavailable"},
			wantQueried:   []string{"fliggy_domestic", "fliggy_intl_calendar"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"fliggy_intl_calendar"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			// 本行是 PRD §7.1（v1.7 起共 22 行）的「渠道网络异常 / 5xx / 超时」行：渠道级超时的
			// errorType 按表就是 ChannelUnavailable（PRD §4.0 里 Timeout 是「整体超时」）。
			// PM 2026-12-05 裁定 ① 已确认这条口径（渠道级超时 → ChannelUnavailable；Timeout 只用于整体超时；
			// 内部 kind 仍是 network），与用例集 TC-AC5-13 一致。
			// 哨兵分工（研发 cdcbd69 / f53e035 落地后）：渠道级用 apperr.ErrChannelUnavailable，
			// 整体超时的专属哨兵是 apperr.ErrTimeout —— 拿 ErrTimeout 造渠道级场景会得到
			// "Timeout"，那是**输入用错**、不是实现错（本批三条红的根因）。
			name:   "渠道级超时（PM 裁定：对外 ChannelUnavailable）",
			prdRow: "渠道网络异常 / 5xx / 超时 | 其他渠道成功则 true | ChannelUnavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.FliggyIntlCalendar, apperr.ErrChannelUnavailable),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"fliggy_intl_calendar": "ChannelUnavailable"},
			wantQueried:   []string{"fliggy_domestic", "fliggy_intl_calendar"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"fliggy_intl_calendar"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "渠道被限流（国际日历令牌桶）",
			prdRow: "渠道被限流 | 同上 | RateLimited + retryAfterSec≈300 | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.FliggyIntlCalendar, rateLimited),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"fliggy_intl_calendar": "RateLimited"},
			wantQueried:   []string{"fliggy_domestic", "fliggy_intl_calendar"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"fliggy_intl_calendar"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "需要人工登录",
			prdRow: "需要人工登录 | 同上 | LoginRequired | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.ErrLoginRequired),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "LoginRequired"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "人机验证",
			prdRow: "人机验证（国际 poller） | 同上 | ChallengeRequired | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.ErrRiskControl),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "ChallengeRequired"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "鉴权渠道缺凭证",
			prdRow: "鉴权渠道缺凭证 | 同上（true） | CredentialRequired（诊断用） | 进 channelsSkipped（reason=no_credential），不进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
			},
			wantOK:        true,
			wantTypes:     map[string]string{},
			wantQueried:   []string{"fliggy_domestic"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{"qunar_list"},
			wantFailed:    []string{},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "鉴权渠道凭证失效",
			prdRow: "鉴权渠道凭证失效（上游 code=8 或返回登录页 HTML） | 同上 | CredentialExpired | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.ErrAuthRequired),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "CredentialExpired"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "CDP 登录：浏览器起不来",
			prdRow: "CDP 登录：浏览器起不来 | 同上 | browser_unavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.New(apperr.ErrBrowserUnavailable, apperr.ClassLoginRequired,
					"qunar_list", "reauth_channel", "没能拉起本地浏览器，无法完成去哪儿登录")),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "browser_unavailable"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "CDP 登录：用户中途放弃/超时",
			prdRow: "CDP 登录：用户中途放弃/超时 | 同上 | login_abandoned | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.New(apperr.ErrLoginAbandoned, apperr.ClassLoginRequired,
					"qunar_list", "reauth_channel", "去哪儿登录没有完成，本次比价未包含去哪儿列表渠道")),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "login_abandoned"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "CDP 登录：登录后仍无登录态",
			prdRow: "CDP 登录：登录后仍无登录态（缺 JSESSIONID） | 同上 | login_state_missing | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.New(apperr.ErrLoginStateMissing, apperr.ClassLoginRequired,
					"qunar_list", "reauth_channel", "去哪儿登录看起来成功了，但没拿到登录态")),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "login_state_missing"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "CDP 登录：凭证目录不可写",
			prdRow: "CDP 登录：凭证目录不可写 | 同上 | credential_store_unwritable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.New(apperr.ErrCredentialStoreUnwritable, apperr.ClassLoginRequired,
					"qunar_list", "reauth_channel", "登录成功了，但凭证没能保存到本地")),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "credential_store_unwritable"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "鉴权渠道签名校验失败",
			prdRow: "鉴权渠道签名校验失败（上游 code=-1/1999） | 同上 | ChannelUnavailable（细分 signature_failed） | 进 channelsFailed | 不得记为无数据",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, signatureFailed),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "ChannelUnavailable"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "鉴权渠道侧车不可用",
			prdRow: "鉴权渠道侧车不可用（未就绪 / 启动失败 / 超时） | 同上 | ChannelUnavailable | 进 channelsFailed",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Failed(channelid.QunarList, apperr.ErrChannelUnavailable),
			},
			wantOK:        true,
			wantTypes:     map[string]string{"qunar_list": "ChannelUnavailable"},
			wantQueried:   []string{"fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{"fliggy_domestic"},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{"fliggy_domestic": 1},
		},
		{
			name:   "渠道正常但无报价",
			prdRow: "渠道正常但无报价 | true | 无 | 空 | dataEmpty=true，quotes=[]",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.FliggyDomestic),
				l2Succeeded(channelid.QunarLowprice),
				l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
			},
			wantOK:        true,
			wantTypes:     map[string]string{},
			wantQueried:   []string{"fliggy_domestic", "qunar_lowprice"},
			wantSucceeded: []string{"fliggy_domestic", "qunar_lowprice"},
			wantSkipped:   []string{"qunar_list"},
			wantFailed:    []string{},
			wantDataEmpty: true,
			aClassQuotes:  map[string]int{"fliggy_domestic": 0, "qunar_lowprice": 0},
		},
		{
			name:   "全部渠道失败",
			prdRow: "全部渠道失败 | false | AllChannelsUnavailable | 全部 | 空",
			outcomes: []coverage.Outcome{
				l2Failed(channelid.QunarLowprice, apperr.ErrChannelUnavailable),
				l2Failed(channelid.FliggyDomestic, apperr.ErrChannelUnavailable),
				l2Failed(channelid.QunarList, apperr.ErrAuthRequired),
			},
			wantOK:        false,
			wantTopType:   "AllChannelsUnavailable",
			wantTypes:     map[string]string{"qunar_lowprice": "ChannelUnavailable", "fliggy_domestic": "ChannelUnavailable", "qunar_list": "CredentialExpired"},
			wantQueried:   []string{"qunar_lowprice", "fliggy_domestic", "qunar_list"},
			wantSucceeded: []string{},
			wantSkipped:   []string{},
			wantFailed:    []string{"qunar_lowprice", "fliggy_domestic", "qunar_list"},
			wantDataEmpty: false,
			aClassQuotes:  map[string]int{},
		},
		{
			name:   "全部渠道无数据",
			prdRow: "全部渠道无数据 | true | 无 | 空 | dataEmpty=true",
			outcomes: []coverage.Outcome{
				l2Succeeded(channelid.QunarLowprice),
				l2Succeeded(channelid.FliggyDomestic),
				l2Succeeded(channelid.FliggyIntlCalendar),
				l2Skipped(channelid.QunarList, coverage.ReasonNoCredential),
				l2Skipped(channelid.FliggyIntlDetail, coverage.ReasonNoCredential),
			},
			wantOK:        true,
			wantTypes:     map[string]string{},
			wantQueried:   []string{"qunar_lowprice", "fliggy_domestic", "fliggy_intl_calendar"},
			wantSucceeded: []string{"qunar_lowprice", "fliggy_domestic", "fliggy_intl_calendar"},
			wantSkipped:   []string{"qunar_list", "fliggy_intl_detail"},
			wantFailed:    []string{},
			wantDataEmpty: true,
			aClassQuotes:  map[string]int{"qunar_lowprice": 0, "fliggy_domestic": 0, "fliggy_intl_calendar": 0},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := l2Build(t, tc.outcomes)

			// 整体 ok。
			if c.OK() != tc.wantOK {
				t.Errorf("OK() = %v，期望 %v（PRD §7.1 行：%s）", c.OK(), tc.wantOK, tc.prdRow)
			}

			// 顶层 errorType：ok=true 的行没有顶层错误；「全部渠道失败」行的顶层
			// errorType=AllChannelsUnavailable 由 Step 4 聚合层从 AllChannelsUnavailable 翻译，
			// 覆盖层只能断言这个领域层判定。
			switch tc.wantTopType {
			case "":
				if c.AllChannelsUnavailable {
					t.Error("顶层不得有 AllChannelsUnavailable")
				}
			case "AllChannelsUnavailable":
				if !c.AllChannelsUnavailable {
					t.Error("全部渠道失败时 AllChannelsUnavailable 必须是 true")
				}
				if c.OK() {
					t.Error("全部渠道失败时整体 ok 必须是 false")
				}
			default:
				t.Fatalf("未知的顶层 errorType 期望：%q", tc.wantTopType)
			}

			// 渠道级 errorType。
			gotTypes := make(map[string]string, len(c.ChannelsFailed))
			for _, f := range c.ChannelsFailed {
				gotTypes[f.Channel] = f.ErrorType
			}
			if !reflect.DeepEqual(gotTypes, tc.wantTypes) {
				t.Errorf("channelsFailed 的 errorType = %v，期望 %v（PRD §7.1 行：%s）", gotTypes, tc.wantTypes, tc.prdRow)
			}

			// 四集合。
			if !reflect.DeepEqual(c.ChannelsQueried, tc.wantQueried) {
				t.Errorf("channelsQueried = %v，期望 %v", c.ChannelsQueried, tc.wantQueried)
			}
			if !reflect.DeepEqual(c.ChannelsSucceeded, tc.wantSucceeded) {
				t.Errorf("channelsSucceeded = %v，期望 %v", c.ChannelsSucceeded, tc.wantSucceeded)
			}
			gotSkipped := make([]string, 0, len(c.ChannelsSkipped))
			for _, s := range c.ChannelsSkipped {
				gotSkipped = append(gotSkipped, s.Channel)
			}
			if !reflect.DeepEqual(gotSkipped, tc.wantSkipped) {
				t.Errorf("channelsSkipped 的渠道 = %v，期望 %v", gotSkipped, tc.wantSkipped)
			}
			if !reflect.DeepEqual(l2FailedNames(c), tc.wantFailed) {
				t.Errorf("channelsFailed 的渠道 = %v，期望 %v", l2FailedNames(c), tc.wantFailed)
			}

			// dataEmpty（按 PRD v1.4 裁定机械推导）。
			if got := l2DeriveDataEmpty(c, tc.aClassQuotes); got != tc.wantDataEmpty {
				t.Errorf("dataEmpty = %v，期望 %v（PRD §7.1 行：%s）", got, tc.wantDataEmpty, tc.prdRow)
			}

			// 三条不变式逐条成立。
			l2AssertInvariants(t, c)
		})
	}
}
