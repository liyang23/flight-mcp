package apperr_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"flight-mcp/internal/apperr"
)

// 本文件是 L1/L2 批次（内部纯函数契约）的 apperr 侧用例。
//
// 覆盖用例：
//   - TC-AC4-11（对外 errorType 只能是 PRD §4.0 枚举；内部 kind 不得出现在 errorType 字段里；无裸异常/堆栈泄漏）；
//   - TC-AC5-17 🔒（风控优先：风控形态 → ChallengeRequired 且显式断言 != CredentialExpired；同时给失效信号仍以风控为准）；
//   - TC-AC5-15（apperr 侧：凭证失效 code=8 / 登录页 HTML → CredentialExpired；签名失败 code=-1 → ChannelUnavailable 细分 signature_failed；均不重试）。
//
// 口径来源（不在用例里另写一份映射）：
//   - PRD §4.0「errorType 枚举（全服务统一）」—— 对外 errorType 的唯一权威；
//   - PRD §7.1「降级矩阵」—— 渠道级降级的期望 errorType；
//   - 用例集 §1.2.3「内部 errorKind ↔ 对外 errorType 映射」—— 分层口径（内部 kind 只活在 Go 侧）；
//   - PRD §7.2「重试策略」—— 不重试的分类。
//
// PM 2026-12-05 口径裁定（李阳-项目经理转达，本文件按此写断言）：
//   ① 渠道请求自身的超时是**渠道级** → 对外 ChannelUnavailable；Timeout 只用于**整体超时**
//      （整个比价流程超时、拿不到任何渠道结果）。内部 kind 仍是 network。
//   ② 凭证格式非法（本地判定、不触网）并入内部 credential_invalid，对外仍是 CredentialExpired，
//      不新增对外 errorType（PRD §4.0 枚举已锁）。
//
// 命名与包约定（与研发同目录并存，函数名与包级标识符互不冲突）：
//   - 本文件用外部测试包 package apperr_test；
//   - L1 一律用 TestL1_ 前缀，文件名 *_l1_test.go。
//
// 上游信号 → 哨兵的映射不在本包（在 internal/httpx 的 detectBusinessCode 里，
// 研发侧已有自己的 step1 测试覆盖）：本文件只守「哨兵 → 对外 errorType」这一层。
//
// 铁律：纯函数，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用 SENTINEL_* 假值，不构造、不读取、不断言任何真实凭证。

// l1PRDErrorTypes 是 PRD §4.0 的 errorType 枚举全集（16 个，逐条抄自 PRD §4.0 的表格）。
// 对外 errorType 只能取这些值之一，取别的值一律视为失败（TC-AC4-11）。
var l1PRDErrorTypes = []string{
	"InvalidArgument",
	"NotFound",
	"ChannelUnavailable",
	"RateLimited",
	"LoginRequired",
	"CredentialRequired",
	"CredentialExpired",
	"ChallengeRequired",
	"browser_unavailable",
	"login_abandoned",
	"login_state_missing",
	"credential_store_unwritable",
	"NoData",
	"AllChannelsUnavailable",
	"Timeout",
	"Internal",
}

// l1InternalKinds 是只活在 Go 侧的内部 kind 全集（抄自 internal/apperr 的 Kind* 常量）。
// 这些字符串**不得**出现在对外 errorType 字段里（TC-AC4-11 ④）。
//
// 「timeout」是第 13 个内部 kind（研发 a2183f8 落地，李阳 2026-12-05 裁定）：
// **整体超时的内部 kind 不再与渠道级超时的 `network` 同值**（边界清单 v3 第 26 行）。
var l1InternalKinds = []string{
	"auth_required",
	"credential_invalid",
	"risk_control",
	"no_data",
	"network",
	"timeout",
	"http_status",
	"parse",
	"upstream",
	"invalid_input",
	"not_found",
	"login_required",
	"internal",
}

// l1LeakMarkers 是「裸异常 / 堆栈泄漏」的判据关键词（TC-AC4-11：无裸异常/堆栈泄漏到响应体）。
var l1LeakMarkers = []string{
	"goroutine ",
	"panic:",
	"runtime.",
	".go:",
	"0x",
	"reflect.",
}

// l1InEnum 判断 v 是否在 PRD §4.0 的 errorType 枚举里。
func l1InEnum(v string) bool {
	for _, e := range l1PRDErrorTypes {
		if v == e {
			return true
		}
	}
	return false
}

// l1IsInternalKind 判断 v 是否是内部 kind（只该活在 Go 侧的值）。
func l1IsInternalKind(v string) bool {
	for _, k := range l1InternalKinds {
		if v == k {
			return true
		}
	}
	return false
}

// l1AssertNoLeak 断言一段面向用户的文案里没有堆栈 / 裸异常痕迹，也没有凭证明文。
func l1AssertNoLeak(t *testing.T, what, msg string) {
	t.Helper()
	for _, marker := range l1LeakMarkers {
		if strings.Contains(msg, marker) {
			t.Errorf("%s 含有疑似堆栈/裸异常痕迹 %q：%q", what, marker, msg)
		}
	}
	for _, secret := range []string{"JSESSIONID", "Cookie", "cookie", "Authorization", "SESSION"} {
		if strings.Contains(msg, secret) {
			t.Errorf("%s 含有疑似凭证明文片段 %q：%q", what, secret, msg)
		}
	}
}

// TestL1_TCAC4_11_ErrorTypeAlwaysInPRDEnum 覆盖 TC-AC4-11 主体：
// 逐一构造 PRD §4.0 枚举里的每一种 errorType，断言对外 errorType 取自枚举、枚举外视为失败。
//
// 注意：AllChannelsUnavailable 由 Step 4 聚合层从 coverage.AllChannelsUnavailable 翻译成
// DTO 里的 errorType 字段（internal/coverage 的包注释写明），apperr 不产生它 —— 见报告「缺失清单」。
func TestL1_TCAC4_11_ErrorTypeAlwaysInPRDEnum(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantType string
	}{
		{"InvalidArgument：入参非法", apperr.ErrInvalidInput, "InvalidArgument"},
		{"NotFound：城市/机场解析不到", apperr.ErrNotFound, "NotFound"},
		{"CredentialRequired：压根没有凭证", apperr.ErrNoCredential, "CredentialRequired"},
		{"NoData：渠道正常但无报价", apperr.ErrNoData, "NoData"},
		{"RateLimited：上游限流", apperr.ErrRateLimited, "RateLimited"},
		{"ChallengeRequired：风控拦截", apperr.ErrRiskControl, "ChallengeRequired"},
		{"CredentialExpired：凭证失效（code=8 / 登录页 HTML）", apperr.ErrAuthRequired, "CredentialExpired"},
		{"LoginRequired：需人工登录", apperr.ErrLoginRequired, "LoginRequired"},
		{"ChannelUnavailable：签名校验失败（code=-1 / 1999）", apperr.ErrSignatureFailed, "ChannelUnavailable"},
		{"ChannelUnavailable：上游参数校验失败（code=-50）", apperr.ErrUpstreamParamError, "ChannelUnavailable"},
		{"ChannelUnavailable：网络不可达 / 侧车未就绪", apperr.ErrChannelUnavailable, "ChannelUnavailable"},
		{"ChannelUnavailable：上游结构变更（parse）", apperr.ErrUpstreamChanged, "ChannelUnavailable"},
		// PM 2026-12-05 裁定 ①：渠道级（单次请求）超时 → 对外 ChannelUnavailable；
		// Timeout 是兜底级的**整体**错误，不描述单个渠道。
		// 哨兵分工（研发 cdcbd69 / f53e035 落地后）：渠道级 = ErrChannelUnavailable，
		// 整体超时的专属哨兵 = ErrTimeout。
		{"ChannelUnavailable：渠道级单次请求超时", apperr.ErrChannelUnavailable, "ChannelUnavailable"},
		{"Timeout：整体超时（整个比价流程超时、未取得任何渠道结果）", apperr.ErrTimeout, "Timeout"},
		{"browser_unavailable：浏览器起不来", apperr.ErrBrowserUnavailable, "browser_unavailable"},
		{"login_abandoned：用户放弃或超时", apperr.ErrLoginAbandoned, "login_abandoned"},
		{"login_state_missing：登录后仍无登录态", apperr.ErrLoginStateMissing, "login_state_missing"},
		{"credential_store_unwritable：凭证目录不可写", apperr.ErrCredentialStoreUnwritable, "credential_store_unwritable"},
		{"Internal：未预期异常的兜底", errors.New("SENTINEL_UNEXPECTED_FAILURE"), "Internal"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := apperr.KindCode(tc.err)
			if got != tc.wantType {
				t.Errorf("KindCode = %q，期望 %q", got, tc.wantType)
			}
			// 枚举外的值视为失败。
			if !l1InEnum(got) {
				t.Errorf("对外 errorType %q 不在 PRD §4.0 枚举 %v 里", got, l1PRDErrorTypes)
			}
			// 内部 kind 不得直接出现在对外 errorType 字段里。
			if l1IsInternalKind(got) {
				t.Errorf("对外 errorType %q 是内部 kind，内部 kind 不得出现在 errorType 字段里", got)
			}
		})
	}

	// 反向穷举：内部 kind 常量里的每一个值，都不得是任何哨兵的外向 errorType。
	sentinels := []error{
		apperr.ErrInvalidInput, apperr.ErrNotFound, apperr.ErrNoCredential, apperr.ErrNoData,
		apperr.ErrRiskControl, apperr.ErrRateLimited, apperr.ErrAuthRequired, apperr.ErrLoginRequired,
		apperr.ErrSignatureFailed, apperr.ErrUpstreamParamError, apperr.ErrChannelUnavailable,
		apperr.ErrTimeout, apperr.ErrUpstreamChanged, apperr.ErrLoginAbandoned, apperr.ErrLoginStateMissing,
		apperr.ErrBrowserUnavailable, apperr.ErrCredentialStoreUnwritable,
		errors.New("SENTINEL_UNEXPECTED_FAILURE"),
	}
	for _, kind := range l1InternalKinds {
		for _, s := range sentinels {
			if got := apperr.KindCode(s); got == kind {
				t.Errorf("哨兵 %v 的对外 errorType 竟是内部 kind %q", s, got)
			}
		}
	}
}

// TestL1_TCAC4_11_ClassIsDiagnosticOnlyNotErrorType 覆盖 TC-AC4-11 的分层口径：
// 内部 kind 只活在诊断用的 class 字段里，不得与 errorType 混用。
func TestL1_TCAC4_11_ClassIsDiagnosticOnlyNotErrorType(t *testing.T) {
	cases := []struct {
		err      error
		wantKind string
	}{
		{apperr.ErrNoCredential, apperr.KindAuthRequired},
		{apperr.ErrAuthRequired, apperr.KindCredentialInvalid},
		{apperr.ErrRiskControl, apperr.KindRiskControl},
		{apperr.ErrNoData, apperr.KindNoData},
		{apperr.ErrChannelUnavailable, apperr.KindNetwork},
		// 整体超时：第 13 个内部 kind `timeout`（研发 a2183f8）——
		// 渠道级超时仍归 `network`，整体超时单独归 `timeout`，两者不再同值。
		{apperr.ErrTimeout, apperr.KindTimeout},
		{apperr.ErrRateLimited, apperr.KindHTTPStatus},
		{apperr.ErrUpstreamChanged, apperr.KindParse},
		{apperr.ErrSignatureFailed, apperr.KindUpstream},
		{apperr.ErrUpstreamParamError, apperr.KindUpstream},
		{apperr.ErrInvalidInput, apperr.KindInvalidInput},
		{apperr.ErrNotFound, apperr.KindNotFound},
		{apperr.ErrLoginRequired, apperr.KindLoginRequired},
		{errors.New("SENTINEL_UNEXPECTED_FAILURE"), apperr.KindInternal},
	}
	for _, tc := range cases {
		kind := apperr.KindOf(tc.err)
		if kind != tc.wantKind {
			t.Errorf("KindOf = %q，期望 %q", kind, tc.wantKind)
		}
		if apperr.ClassOf(tc.err) != kind {
			t.Errorf("ClassOf = %q，期望与 KindOf 一致（%q）", apperr.ClassOf(tc.err), kind)
		}
		// class 是内部 kind，errorType 是对外枚举，两者不得同值。
		if code := apperr.KindCode(tc.err); code == kind {
			t.Errorf("对外 errorType 与内部 kind 同值（%q），违反分层口径", code)
		}
	}
}

// TestL1_TCAC4_11_HumanReadableMessageWithoutStackLeak 覆盖 TC-AC4-11：
// 每个失败都要有「人类可读」的 error 文本，且不得泄漏裸异常 / 堆栈 / 凭证明文。
func TestL1_TCAC4_11_HumanReadableMessageWithoutStackLeak(t *testing.T) {
	sentinels := []error{
		apperr.ErrInvalidInput, apperr.ErrNotFound, apperr.ErrNoCredential, apperr.ErrNoData,
		apperr.ErrRiskControl, apperr.ErrRateLimited, apperr.ErrAuthRequired, apperr.ErrLoginRequired,
		apperr.ErrSignatureFailed, apperr.ErrUpstreamParamError, apperr.ErrChannelUnavailable,
		apperr.ErrTimeout, apperr.ErrUpstreamChanged, apperr.ErrLoginAbandoned, apperr.ErrLoginStateMissing,
		apperr.ErrBrowserUnavailable, apperr.ErrCredentialStoreUnwritable,
	}
	for _, s := range sentinels {
		msg := apperr.UserMessage(s)
		if strings.TrimSpace(msg) == "" {
			t.Errorf("%v 的 UserMessage 为空：失败必须带人类可读的 error 文本", s)
		}
		l1AssertNoLeak(t, "UserMessage("+s.Error()+")", msg)
	}

	// 带底层 cause 时，UserMessage 仍然只给面向用户的一句文案，不把 cause 的原文抛出去。
	withCause := apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork, "qunar_lowprice",
		"qunar_lowprice.get_async_price", "渠道暂时不可用，请稍后重试").
		WithCause(errors.New("SENTINEL_RAW_UPSTREAM_FAILURE"))
	msg := apperr.UserMessage(withCause)
	if msg != "渠道暂时不可用，请稍后重试" {
		t.Errorf("UserMessage = %q，期望只给面向用户的文案（不得带上 cause 原文）", msg)
	}
	l1AssertNoLeak(t, "UserMessage(带 cause)", msg)

	// 没写 Message 时回退到「渠道查询失败：<errorType>」，同样不含 cause 原文。
	noMsg := apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid, "qunar_list",
		"qunar_list.get", "").WithCause(errors.New("SENTINEL_RAW_LOGIN_PAGE_HTML"))
	fallback := apperr.UserMessage(noMsg)
	if !strings.Contains(fallback, "CredentialExpired") {
		t.Errorf("UserMessage 兜底文案 = %q，期望含对外 errorType CredentialExpired", fallback)
	}
	if strings.Contains(fallback, "SENTINEL_RAW_LOGIN_PAGE_HTML") {
		t.Errorf("UserMessage 兜底文案泄漏了 cause 原文：%q", fallback)
	}
	l1AssertNoLeak(t, "UserMessage(兜底)", fallback)
}

// TestL1_TCAC5_17_RiskControlWinsOverCredentialInvalid 覆盖 TC-AC5-17 🔒（风控优先）：
//
//	① 风控形态（code=7 / bstatus.code=10004 / 滑块 / x5）→ errorType == ChallengeRequired，
//	   且**显式断言** errorType != "CredentialExpired"（混判即失败）；
//	② 对照形态（code=8 / 登录页 HTML）→ errorType == CredentialExpired；
//	④ 不重试（apperr.IsRetryable == false）。
//
// 上游信号 → 哨兵的那一步在 internal/httpx；本文件守哨兵 → 对外 errorType 这一层。
func TestL1_TCAC5_17_RiskControlWinsOverCredentialInvalid(t *testing.T) {
	// ① 风控形态。
	riskType := apperr.KindCode(apperr.ErrRiskControl)
	if riskType != "ChallengeRequired" {
		t.Errorf("风控形态的 errorType = %q，期望 ChallengeRequired", riskType)
	}
	if riskType == "CredentialExpired" {
		t.Error("风控形态的 errorType 竟是 CredentialExpired：风控与凭证失效混判即失败")
	}
	if apperr.IsRetryable(apperr.ErrRiskControl) {
		t.Error("风控形态不得重试（PRD §7.2：人机验证一律不重试）")
	}

	// ② 对照形态：凭证失效。
	authType := apperr.KindCode(apperr.ErrAuthRequired)
	if authType != "CredentialExpired" {
		t.Errorf("凭证失效形态的 errorType = %q，期望 CredentialExpired", authType)
	}
	if apperr.IsRetryable(apperr.ErrAuthRequired) {
		t.Error("凭证失效形态不得重试（PRD §7.2：凭证类错误一律不重试）")
	}
	// 兼容别名与主哨兵是同一个值，行为必须一致。
	if apperr.KindCode(apperr.ErrCredentialInvalid) != authType {
		t.Errorf("ErrCredentialInvalid 的 errorType = %q，期望与 ErrAuthRequired 一致（%q）",
			apperr.KindCode(apperr.ErrCredentialInvalid), authType)
	}
	if apperr.KindCode(apperr.ErrHumanChallenge) != riskType {
		t.Errorf("ErrHumanChallenge 的 errorType = %q，期望与 ErrRiskControl 一致（%q）",
			apperr.KindCode(apperr.ErrHumanChallenge), riskType)
	}
}

// TestL1_TCAC5_17_BothSignalsAtOnceResolveToRiskControl 覆盖 TC-AC5-17 ⑤：
// 上游**同时**给出风控信号与失效信号时，以风控为准。
//
// 构造方式：把两个哨兵用 errors.Join 合成一个错误（errors.Is 对两者都成立），
// 模拟「同一个响应里既有风控信号（code=7）又有失效信号（code=8）」的形态。
func TestL1_TCAC5_17_BothSignalsAtOnceResolveToRiskControl(t *testing.T) {
	both := fmt.Errorf("上游同时给出风控与失效信号: %w",
		errors.Join(apperr.ErrRiskControl, apperr.ErrAuthRequired))

	if !errors.Is(both, apperr.ErrRiskControl) || !errors.Is(both, apperr.ErrAuthRequired) {
		t.Fatal("测试前提不成立：合成错误应当同时匹配两个哨兵")
	}

	got := apperr.KindCode(both)
	if got != "ChallengeRequired" {
		t.Errorf("同时给风控与失效信号时 errorType = %q，期望 ChallengeRequired（风控优先）", got)
	}
	if got == "CredentialExpired" {
		t.Error("同时给风控与失效信号时不得判成 CredentialExpired")
	}
	if apperr.IsRetryable(both) {
		t.Error("同时给风控与失效信号时不得重试")
	}
}

// TestL1_TCAC5_15_CredentialInvalidAndSignatureFailureMapping 覆盖 TC-AC5-15 的 apperr 侧：
//
//   - 凭证失效（上游 code=8 / 登录页 HTML）→ 对外 CredentialExpired，不重试；
//   - 签名校验失败（上游 code=-1 / bstatus.code=1999）→ 对外 ChannelUnavailable，
//     内部细分 signature_failed 体现在 class 与错误文案上（不另造 errorType），不重试。
func TestL1_TCAC5_15_CredentialInvalidAndSignatureFailureMapping(t *testing.T) {
	// code=8 / 登录页 HTML → 内部 kind credential_invalid，对外 CredentialExpired。
	if got := apperr.KindOf(apperr.ErrAuthRequired); got != apperr.KindCredentialInvalid {
		t.Errorf("KindOf(ErrAuthRequired) = %q，期望 %q", got, apperr.KindCredentialInvalid)
	}
	if got := apperr.KindCode(apperr.ErrAuthRequired); got != "CredentialExpired" {
		t.Errorf("KindCode(ErrAuthRequired) = %q，期望 CredentialExpired", got)
	}
	if apperr.IsRetryable(apperr.ErrAuthRequired) {
		t.Error("凭证失效不得重试")
	}

	// code=-1 / 1999 → 内部 kind upstream，对外 ChannelUnavailable。
	if got := apperr.KindOf(apperr.ErrSignatureFailed); got != apperr.KindUpstream {
		t.Errorf("KindOf(ErrSignatureFailed) = %q，期望 %q", got, apperr.KindUpstream)
	}
	if got := apperr.KindCode(apperr.ErrSignatureFailed); got != "ChannelUnavailable" {
		t.Errorf("KindCode(ErrSignatureFailed) = %q，期望 ChannelUnavailable", got)
	}
	if apperr.IsRetryable(apperr.ErrSignatureFailed) {
		t.Error("签名校验失败不得重试")
	}

	// 细分 signature_failed：按 apperr 的定案，细分体现在 class 与错误文案上，不另造 errorType。
	sig := apperr.New(apperr.ErrSignatureFailed, apperr.ClassUpstream, "qunar_list",
		"httpx.do", "上游签名校验失败（signature_failed）")
	if got := apperr.KindCode(sig); got != "ChannelUnavailable" {
		t.Errorf("KindCode(签名失败) = %q，期望 ChannelUnavailable（细分不得自造 errorType）", got)
	}
	if got := apperr.ClassOf(sig); got != apperr.KindUpstream {
		t.Errorf("ClassOf(签名失败) = %q，期望 %q", got, apperr.KindUpstream)
	}
	if msg := apperr.UserMessage(sig); !strings.Contains(msg, "signature_failed") {
		t.Errorf("签名失败的用户文案 = %q，期望含细分 signature_failed", msg)
	}
	l1AssertNoLeak(t, "UserMessage(签名失败)", apperr.UserMessage(sig))
}

// TestL1_TCAC5_13_ChannelLevelTimeoutIsChannelUnavailable 覆盖 TC-AC5-13
// （假上游：网络异常 / 5xx / 超时 → 该渠道 errorType == "ChannelUnavailable"，不得被归为 NoData）
// 以及 PM 2026-12-05 口径裁定 ①：
//
//	渠道请求自身的超时 = 渠道级 → 该渠道进 channelsFailed、errorType == "ChannelUnavailable"，
//	其余渠道结果照常、整体 ok == true；
//	整个比价流程超时 = 整体级 → ok == false、errorType == "Timeout"；
//	Timeout 是兜底级的整体错误，**不描述单个渠道**。
//
// 内部 kind 不变：仍是 network（TC-AC4-11：内部 kind 不得出现在对外 errorType 字段里）。
//
// 「整体超时」现在有专属哨兵：apperr.ErrTimeout 就是整体超时的哨兵，
// apperr.ErrChannelUnavailable 承担渠道级（研发 cdcbd69 / f53e035 落地后，
// 原「缺失清单①」已撤回，见 internal/apperr/apperr_l1l2_pending_test.go）。
func TestL1_TCAC5_13_ChannelLevelTimeoutIsChannelUnavailable(t *testing.T) {
	// 渠道级：httpx 侧的单次请求超时就是这个形态（class=network，消息「单次请求超时」）。
	channelTimeout := apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
		"fliggy_intl_calendar", "httpx.do", "单次请求超时")

	got := apperr.KindCode(channelTimeout)
	if got != "ChannelUnavailable" {
		t.Errorf("渠道级超时的对外 errorType = %q，期望 ChannelUnavailable（PM 2026-12-05 裁定 ①；PRD §4.0：ChannelUnavailable 含「超时」）", got)
	}
	if got == "Timeout" {
		t.Error("渠道级超时不得对外给 Timeout：Timeout 是兜底级的整体错误，不描述单个渠道")
	}
	if got == "NoData" {
		t.Error("渠道级超时不得被归为 NoData（TC-AC5-13）")
	}
	if !l1InEnum(got) {
		t.Errorf("对外 errorType %q 不在 PRD §4.0 枚举里", got)
	}

	// 内部 kind 分开：**渠道级**超时仍归 network（PM 裁定 ①：渠道级不因对外口径变化而改动），
	// **整体**超时归第 13 个内部 kind timeout（李阳 2026-12-05 裁定、研发 a2183f8 落地）。
	if kind := apperr.KindOf(channelTimeout); kind != apperr.KindNetwork {
		t.Errorf("渠道级超时的内部 kind = %q，期望 %q（内部 kind 不因对外口径变化而改动）", kind, apperr.KindNetwork)
	}
	if kind := apperr.KindOf(apperr.ErrTimeout); kind != apperr.KindTimeout {
		t.Errorf("KindOf(ErrTimeout) = %q，期望 %q（整体超时的第 13 个内部 kind；渠道级仍是 %q，两者不得同值）",
			kind, apperr.KindTimeout, apperr.KindNetwork)
	}
	// 内部 kind 不得出现在对外 errorType 字段里（TC-AC4-11）。
	if l1IsInternalKind(got) {
		t.Errorf("对外 errorType %q 是内部 kind，违反分层口径", got)
	}
	// 新增的内部 kind timeout 与对外 Timeout 靠大小写分层：对外字段永远不得出现 "timeout"。
	if apperr.KindCode(apperr.ErrTimeout) == apperr.KindTimeout {
		t.Errorf("对外 errorType 与内部 kind %q 同值，违反分层口径（TC-AC4-11）", apperr.KindTimeout)
	}

	// 哨兵分工：渠道级哨兵对外必须是 ChannelUnavailable（httpx 侧就是直接用这个哨兵）。
	if got := apperr.KindCode(apperr.ErrChannelUnavailable); got != "ChannelUnavailable" {
		t.Errorf("KindCode(ErrChannelUnavailable) = %q，期望 ChannelUnavailable（渠道级超时的对外 errorType）", got)
	}
	// 整体超时的哨兵对外必须是 Timeout（PRD §4.0：Timeout 只用于整体超时）。
	if got := apperr.KindCode(apperr.ErrTimeout); got != "Timeout" {
		t.Errorf("KindCode(ErrTimeout) = %q，期望 Timeout（ErrTimeout 现在是整体超时的专属哨兵）", got)
	}

	// PRD §7.2：网络错误 / 超时可退避重试（渠道级超时仍可重试）。
	if !apperr.IsRetryable(channelTimeout) {
		t.Error("渠道级超时应当可退避重试（PRD §7.2：只有 5xx、网络错误、超时可退避重试）")
	}

	// 整体超时**不重试**：工具级 15 秒墙钟预算已经耗尽，再重试没有意义
	// （研发 a2183f8 落地；边界清单 v3 第 26 行「重试」列 = 否）。
	if apperr.IsRetryable(apperr.ErrTimeout) {
		t.Error("整体超时不得可重试：工具级预算已耗尽（边界清单 v3 第 26 行：重试 = 否）")
	}

	// Timeout 仍是 PRD §4.0 的合法枚举值（留给整体超时），但渠道级不得产出它。
	if !l1InEnum("Timeout") {
		t.Error("Timeout 必须是 PRD §4.0 枚举里的值（整体超时的对外 errorType）")
	}
}

// TestL1_TimeoutInternalKindSurvivesWrapping 守第 13 个内部 kind `timeout` 的**构造方式**。
//
// 背景（李阳 2026-12-05 裁定、研发 a2183f8 落地）：`apperr.KindOf` 对**显式带 class 的**
// 错误优先返回它写下的 class，只有裸哨兵才按哨兵映射。所以：
//
//   - 整体超时必须用 `apperr.ClassTimeout` 构造 → 内部 kind 才是 `timeout`
//     （边界清单 v3 第 26 行的内部 kind 列）；
//   - 若用 `apperr.ClassNetwork` 构造，内部 kind 会**退回** `network` —— 那是渠道级超时的 kind，
//     两种语义又混回去了。
//
// 第三批聚合层产出整体超时时用的是哪一种构造方式，正是这条断言要守住的。
func TestL1_TimeoutInternalKindSurvivesWrapping(t *testing.T) {
	// 正确构造：整体级哨兵 + 第 13 个内部 kind。
	wrapped := apperr.New(apperr.ErrTimeout, apperr.ClassTimeout,
		"", "price.compare", "整个比价流程超时，未能取到任何渠道结果")

	if got := apperr.KindOf(wrapped); got != apperr.KindTimeout {
		t.Errorf("显式带 class 的整体超时的内部 kind = %q，期望 %q（边界清单 v3 第 26 行：内部 kind = timeout）",
			got, apperr.KindTimeout)
	}
	if got := apperr.KindCode(wrapped); got != "Timeout" {
		t.Errorf("整体超时的对外 errorType = %q，期望 Timeout（对外一字不变）", got)
	}

	// 反例（把「构造方式陷阱」固化成断言）：显式写 network 的整体超时，内部 kind 就是 network。
	wrongClass := apperr.New(apperr.ErrTimeout, apperr.ClassNetwork,
		"", "price.compare", "整体超时（但 class 写错了）")
	if got := apperr.KindOf(wrongClass); got != apperr.KindNetwork {
		t.Errorf("显式带 class 的错误，KindOf 应优先返回写下的 class，实际 = %q，期望 %q",
			got, apperr.KindNetwork)
	}
	// 即便构造错了 class，对外 errorType 仍必须是 Timeout（哨兵说了算）。
	if got := apperr.KindCode(wrongClass); got != "Timeout" {
		t.Errorf("整体超时的对外 errorType = %q，期望 Timeout（对外由哨兵决定，与 class 无关）", got)
	}
}

// TestL1_TCAC4_11_MalformedCredentialMapsToCredentialExpired 覆盖 PM 2026-12-05 口径裁定 ②：
// 凭证格式非法（本地判定、不触网）**并入内部 credential_invalid**，对外仍是
// CredentialExpired，**不新增对外 errorType**（PRD §4.0 枚举已锁）。
//
// 用例集 §1.2.3 映射表也留了这一行（「凭证格式非法（本地判定、不触网）→ CredentialExpired，
// 进 channelsFailed；owner 2026-12-05 映射」），本文件把它固化成断言。
func TestL1_TCAC4_11_MalformedCredentialMapsToCredentialExpired(t *testing.T) {
	// 凭证格式非法：本地判定，不触网。构造时用内部 kind credential_invalid。
	malformed := apperr.New(apperr.ErrCredentialInvalid, apperr.ClassCredentialInvalid,
		"qunar_list", "credential.load", "凭证格式非法（本地判定，不触网）")

	got := apperr.KindCode(malformed)
	if got != "CredentialExpired" {
		t.Errorf("凭证格式非法的对外 errorType = %q，期望 CredentialExpired（PM 2026-12-05 裁定 ②：对外不新增 errorType）", got)
	}
	if !l1InEnum(got) {
		t.Errorf("对外 errorType %q 不在 PRD §4.0 枚举里", got)
	}
	// 内部 kind 并入 credential_invalid（对外不体现）。
	if kind := apperr.KindOf(malformed); kind != apperr.KindCredentialInvalid {
		t.Errorf("凭证格式非法的内部 kind = %q，期望 %q", kind, apperr.KindCredentialInvalid)
	}
	// 不得归为「压根没凭证」——那是另一个对外取值 CredentialRequired。
	if got == "CredentialRequired" {
		t.Error("凭证格式非法不得归为 CredentialRequired（那是「压根没凭证」的口径）")
	}
	if got == "NoData" {
		t.Error("凭证格式非法不得归为 NoData")
	}
	// 不得自造新的对外 errorType（PRD §4.0 枚举已锁：凭证类只允许 CredentialRequired / CredentialExpired）。
	switch got {
	case "CredentialRequired", "CredentialExpired":
	default:
		t.Errorf("凭证类错误的对外 errorType = %q，只允许 CredentialRequired / CredentialExpired", got)
	}
	// 凭证类错误一律不重试（PRD §7.2）。
	if apperr.IsRetryable(malformed) {
		t.Error("凭证格式非法不得重试（PRD §7.2：凭证类错误一律不重试）")
	}
	// 用户文案非空、不泄漏凭证明文。
	msg := apperr.UserMessage(malformed)
	if strings.TrimSpace(msg) == "" {
		t.Error("凭证格式非法必须带人类可读的 error 文本")
	}
	l1AssertNoLeak(t, "UserMessage(凭证格式非法)", msg)
}
