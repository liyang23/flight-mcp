package apperr_test

import (
	"testing"

	"flight-mcp/internal/apperr"
)

// 本文件是 L1/L2 批次（内部纯函数契约）里**曾被隔离的缺失符号断言**。
//
// # 隔离与放行记录
//
// 本文件当初带 `//go:build l1l2_pending`（不参与常规构建与运行），原因是落断言时
// 发现两个符号在实现侧缺失，按任务书要求「不造桩、不改实现」把断言隔离起来。
// **两个符号现均已落地，故本文件已删除 build tag、并入常规构建**（2026-12-05）。
//
//	① ~~整体超时的专属哨兵~~ —— **已撤回（2026-12-05）**：研发已把两个语义彻底分开
//	   （commit cdcbd69 / f53e035）：**apperr.ErrTimeout 现在就是整体超时的专属哨兵**
//	   （对外 "Timeout"），**apperr.ErrChannelUnavailable 承担渠道级超时**（对外 "ChannelUnavailable"）。
//	   **不需要新符号**，原建议的 apperr.ErrOverallTimeout 取消。
//
//	② 对外 errorType "AllChannelsUnavailable" 的字符串常量 —— **已落地（2026-12-05）**：
//	   研发 `2e785e2` 补上了 `apperr.ErrorTypeAllChannelsUnavailable`
//	   （const ErrorTypeAllChannelsUnavailable = "AllChannelsUnavailable"），
//	   本文件里原先的隔离断言已转成**常规断言**。
//
// # 放行方法（当时约定的三步，现已走完）
//
//	1. 研发落地上述符号（名字若不同，先同步改本文件里的引用）；—— 已完成
//	2. 跑：go test -tags l1l2_pending ./internal/apperr/... -v -count=1 —— 已全绿
//	3. 全部通过后删除 build tag 并入常规构建 —— **已完成**
//
// 铁律：纯函数，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用 SENTINEL_* 假值，不构造、不读取、不断言任何真实凭证。

// TestL1L2Pending_OverallTimeoutIsTimeoutErrorType 覆盖缺失符号 ①（**该缺失已撤回**）：
// 整体超时（整个比价流程超时、拿不到任何渠道结果）的对外 errorType 必须是 "Timeout"，
// 且与渠道级超时的 "ChannelUnavailable" 区分得开。
// 哨兵分工（研发 cdcbd69 / f53e035 落地后）：整体超时 = apperr.ErrTimeout，
// 渠道级超时 = apperr.ErrChannelUnavailable。
// 内部 kind 也要分开（研发 a2183f8 起）：整体超时 = 第 13 个内部 kind `timeout`，
// 渠道级超时 = `network` —— 两者**不得**同值，否则内部诊断又分不开。
func TestL1_OverallTimeoutIsTimeoutErrorType(t *testing.T) {
	overall := apperr.New(apperr.ErrTimeout, apperr.ClassTimeout, "", "price.compare",
		"整个比价流程超时，未能取到任何渠道结果")

	got := apperr.KindCode(overall)
	if got != "Timeout" {
		t.Errorf("整体超时的对外 errorType = %q，期望 Timeout（Timeout 只用于整体超时）", got)
	}
	if got == "ChannelUnavailable" {
		t.Error("整体超时的对外 errorType 不得是 ChannelUnavailable（那是渠道级口径）")
	}

	// 内部 kind：整体超时 = timeout（不是渠道级超时的 network）。
	if kind := apperr.KindOf(overall); kind != apperr.KindTimeout {
		t.Errorf("整体超时的内部 kind = %q，期望 %q（第 13 个内部 kind，研发 a2183f8）", kind, apperr.KindTimeout)
	}

	// 渠道级超时与整体超时必须能分别表达：两者都不该给出同一个对外 errorType。
	channelTimeout := apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork, "fliggy_intl_calendar",
		"httpx.do", "单次请求超时")
	if apperr.KindCode(channelTimeout) == got {
		t.Errorf("渠道级超时与整体超时的对外 errorType 相同（都是 %q），两个语义必须区分得开", got)
	}
	// 渠道级超时的内部 kind 仍是 network（裁定①）；与整体超时的 timeout 不得同值。
	if kind := apperr.KindOf(channelTimeout); kind != apperr.KindNetwork {
		t.Errorf("渠道级超时的内部 kind = %q，期望 %q（裁定①：渠道级超时仍归 network）", kind, apperr.KindNetwork)
	}
}

// TestL1_AllChannelsUnavailableErrorTypeConstant 覆盖缺失符号 ②（**该缺失已闭合**，研发 `2e785e2` 落地）：
// "AllChannelsUnavailable" 必须是 PRD §4.0 枚举里的一个对外 errorType 取值，
// 且与内部 kind 严格分层（内部 kind 不得出现在对外 errorType 字段里）——
// **内部 kind 现为 13 个**，逐个比对都不得与该对外常量同值。
func TestL1_AllChannelsUnavailableErrorTypeConstant(t *testing.T) {
	const want = "AllChannelsUnavailable"
	if apperr.ErrorTypeAllChannelsUnavailable != want {
		t.Errorf("apperr.ErrorTypeAllChannelsUnavailable = %q，期望 %q",
			apperr.ErrorTypeAllChannelsUnavailable, want)
	}
	// 内部 kind 不得与对外 errorType 同值。
	for _, kind := range []string{
		apperr.KindAuthRequired, apperr.KindCredentialInvalid, apperr.KindRiskControl,
		apperr.KindNetwork, apperr.KindHTTPStatus, apperr.KindParse, apperr.KindUpstream,
		apperr.KindNoData, apperr.KindInvalidInput, apperr.KindNotFound,
		apperr.KindLoginRequired, apperr.KindInternal,
		apperr.KindTimeout, // 第 13 个内部 kind（研发 a2183f8）
	} {
		if kind == apperr.ErrorTypeAllChannelsUnavailable {
			t.Errorf("对外 errorType 常量与内部 kind %q 同值，违反分层口径（TC-AC4-11）", kind)
		}
	}
}
