package apperr_test

import (
	"testing"

	"flight-mcp/internal/apperr"
)

// TestStep1_ErrorTypeAllChannelsUnavailableConstant 覆盖「全部渠道失败」的对外
// errorType 常量：它必须与 PRD §4.0 枚举逐字一致，且与内部 kind 严格分层
// （内部 kind 不得与对外 errorType 同值，TC-AC4-11）。
//
// 为什么要具名常量：它是**整体级**判定（实际尝试的渠道非空且全部失败），
// 由聚合层翻译，不由 KindCode 产生；不具名的话聚合层只能到处硬写字面量。
func TestStep1_ErrorTypeAllChannelsUnavailableConstant(t *testing.T) {
	const want = "AllChannelsUnavailable"
	if apperr.ErrorTypeAllChannelsUnavailable != want {
		t.Errorf("apperr.ErrorTypeAllChannelsUnavailable = %q，期望 %q",
			apperr.ErrorTypeAllChannelsUnavailable, want)
	}
	for _, kind := range []string{
		apperr.KindAuthRequired, apperr.KindCredentialInvalid, apperr.KindRiskControl,
		apperr.KindNetwork, apperr.KindTimeout, apperr.KindHTTPStatus, apperr.KindParse,
		apperr.KindUpstream, apperr.KindNoData, apperr.KindInvalidInput,
		apperr.KindNotFound, apperr.KindLoginRequired, apperr.KindInternal,
	} {
		if kind == apperr.ErrorTypeAllChannelsUnavailable {
			t.Errorf("对外 errorType 常量与内部 kind %q 同值，违反分层口径（TC-AC4-11）", kind)
		}
	}
}

// TestStep1_OverallTimeoutHasItsOwnInternalKind 覆盖「整体超时」与「渠道级超时」
// 在内部 kind 上严格分开（李阳裁定 2026-12-05）。
//
// 背景：`ErrTimeout` 是**整体超时**的专属哨兵（工具级墙钟耗尽、未取得任何渠道结果，
// 对外 `Timeout`）；渠道级任何超时（单次请求超时、该渠道连同重试与退避超过自身预算）
// 都归 `ErrChannelUnavailable` → 内部 kind `network`。两者若共用一个内部 kind，
// 同一个值就同时描述两种含义，诊断时分不开。
//
// 三条硬要求：
//  1. 对外 errorType 不变：KindCode(ErrTimeout) 仍返回 "Timeout"；
//  2. 新的内部 kind 绝不出现在响应体的 errorType 字段；
//  3. 内部 kind 共 13 个（多出的是整体超时的 timeout）。
func TestStep1_OverallTimeoutHasItsOwnInternalKind(t *testing.T) {
	// ① 对外 errorType 不变。
	if got := apperr.KindCode(apperr.ErrTimeout); got != "Timeout" {
		t.Errorf("KindCode(ErrTimeout) = %q，期望 %q（对外 errorType 不变）", got, "Timeout")
	}

	// ② 内部 kind 单独一个值，且与渠道级超时的 network 不同。
	if got := apperr.KindOf(apperr.ErrTimeout); got != apperr.KindTimeout {
		t.Errorf("KindOf(ErrTimeout) = %q，期望 %q（整体超时的内部 kind 独立）", got, apperr.KindTimeout)
	}
	if got := apperr.KindOf(apperr.ErrChannelUnavailable); got != apperr.KindNetwork {
		t.Errorf("KindOf(ErrChannelUnavailable) = %q，期望 %q（渠道级超时仍归 network）",
			got, apperr.KindNetwork)
	}
	if apperr.KindTimeout == apperr.KindNetwork {
		t.Errorf("整体超时与渠道级超时共用内部 kind %q，诊断时分不开", apperr.KindNetwork)
	}

	// ③ 内部 kind 绝不出现在响应的 errorType 字段（TC-AC4-11）。
	for _, err := range []error{
		apperr.ErrTimeout, apperr.ErrChannelUnavailable, apperr.ErrRateLimited,
		apperr.ErrNoData, apperr.ErrRiskControl, apperr.ErrAuthRequired,
		apperr.ErrNoCredential, apperr.ErrInvalidInput, apperr.ErrNotFound,
		apperr.ErrLoginRequired, apperr.ErrUpstreamChanged,
	} {
		if code := apperr.KindCode(err); code == apperr.KindTimeout {
			t.Errorf("KindCode(%v) = %q —— 内部 kind 不得出现在对外 errorType 字段", err, code)
		}
	}
}
