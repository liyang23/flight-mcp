package qunarlist

import (
	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
)

// 上游业务码 → apperr 分类的映射（PRD §3.6.4 判定表 + 缺口报告 §2.5）。
//
//	上游信号                      内部哨兵                 对外 errorType
//	code=7 / bstatus.code=10004  ErrRiskControl            ChallengeRequired
//	code=8                       ErrAuthRequired           CredentialExpired
//	code=-1 / bstatus.code=1999  ErrSignatureFailed        ChannelUnavailable
//	bstatus.code=-50             ErrUpstreamParamError     ChannelUnavailable
//	code=0 且 ret=true            ——（成功）                ——
//
// 两条硬规矩：
//
//  1. **风控优先**：上游同时给出风控信号与登录态失效信号时按风控算
//     （code=7 / bstatus.code=10004 **不得**落到 CredentialExpired）。
//  2. **code=-1 是签名失败**：上游用它掩盖真实原因（表面上写「没有查询到符合条件的航班」），
//     **不得**当「无数据」处理。
//
// 对外的 errorType 一律由 apperr.KindCode 决定，本包只产出哨兵与 class。
func classifyUpstream(payload map[string]any) *apperr.Error {
	code, hasCode := jsonNumber(payload["code"])
	bcode, hasBStatus := bstatusCode(payload)

	switch {
	case hasCode && code == 7, hasBStatus && bcode == 10004:
		return apperr.New(apperr.ErrRiskControl, apperr.ClassRiskControl,
			channelid.QunarList.String(), opUpstre, "上游风控拦截（要求人机验证）").
			WithAction(apperr.ActionManualVerify)
	case hasCode && code == 8:
		return apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid,
			channelid.QunarList.String(), opUpstre, "上游要求登录或登录态已失效").
			WithAction(apperr.ActionReauth)
	case hasCode && code == -1, hasBStatus && bcode == 1999:
		return apperr.New(apperr.ErrSignatureFailed, apperr.ClassUpstream,
			channelid.QunarList.String(), opUpstre, "上游签名校验失败（signature_failed）")
	case hasBStatus && bcode == -50:
		return apperr.New(apperr.ErrUpstreamParamError, apperr.ClassUpstream,
			channelid.QunarList.String(), opUpstre, "上游参数校验失败（upstream_param_error）").
			WithAction(apperr.ActionFixInput)
	case hasCode && code == 0:
		// 成功：ret 明确为 false 时按上游异常处理（渠道正常但没给结论）。
		if ret, ok := payload["ret"].(bool); ok && !ret {
			return apperr.New(apperr.ErrChannelUnavailable, apperr.ClassUpstream,
				channelid.QunarList.String(), opUpstre, "上游返回了未预期的结果状态")
		}
		return nil
	default:
		return apperr.New(apperr.ErrChannelUnavailable, apperr.ClassUpstream,
			channelid.QunarList.String(), opUpstre, "上游返回了未预期的业务码")
	}
}

// bstatusCode 取上游的 bstatus 业务码（顶层或 data 下）。
//
// 取不到时返回 (0, false) —— **0 与「没有这个字段」不是一回事**。
func bstatusCode(payload map[string]any) (int64, bool) {
	raw, ok := payload["bstatus"]
	if !ok {
		if data, okData := payload["data"].(map[string]any); okData {
			raw, ok = data["bstatus"]
		}
	}
	if !ok {
		return 0, false
	}
	status, ok := raw.(map[string]any)
	if !ok {
		return 0, false
	}
	return jsonNumber(status["code"])
}
