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
		apperr.KindNetwork, apperr.KindHTTPStatus, apperr.KindParse, apperr.KindUpstream,
		apperr.KindNoData, apperr.KindInvalidInput, apperr.KindNotFound,
		apperr.KindLoginRequired, apperr.KindInternal,
	} {
		if kind == apperr.ErrorTypeAllChannelsUnavailable {
			t.Errorf("对外 errorType 常量与内部 kind %q 同值，违反分层口径（TC-AC4-11）", kind)
		}
	}
}
