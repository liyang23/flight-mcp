package mcpserver_test

// 本文件覆盖 AC-5.6：B 类鉴权渠道（qunar_list）在**本地没有可用凭证**时的
// 聚合层口径。
//
// 口径（PRD §4.1 + internal/channel 的 skipped/failed 分界）：
//
//   - 「压根没有凭证」⇒ channelsSkipped[]，reason=no_credential，
//     诊断 errorType=CredentialRequired；**不进** channelsFailed，
//     **不触发** AllChannelsUnavailable；
//   - 「凭证文件在但本地判定不可用」（格式非法 / 权限宽于 0600）
//     ⇒ channelsSkipped[]，reason=malformed_credential，诊断 errorType=CredentialExpired；
//   - 两种情况整体 ok=true（无数据不是错误）。
//
// 铁律：不触网、不读真实凭证；桩渠道 + 假值。

import (
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/credential"
	"flight-mcp/internal/price"
)

// TestAC56_QunarListNoCredentialSkipped：本地没有凭证 ⇒ 安静缺席，不是失败。
func TestAC56_QunarListNoCredentialSkipped(t *testing.T) {
	stub := &guardChannel{id: channelid.QunarList}
	stub.err = apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
		string(channelid.QunarList), "test", "本地没有去哪儿登录凭证")
	session := newGuardSession(t, stub)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"qunar_list"},
	})

	if ok, _ := env["ok"].(bool); !ok {
		t.Errorf("没有凭证时 ok 应为 true：%s", raw)
	}
	if _, has := env["errorType"]; has {
		t.Errorf("没有凭证不是错误，不应出现 errorType：%s", raw)
	}

	cov := guardObj(t, guardData(t, env)["coverage"])

	if got := guardList(t, cov["channelsQueried"]); len(got) != 0 {
		t.Errorf("被跳过的渠道不该进 channelsQueried，实际 %v：%s", got, raw)
	}
	if got := guardList(t, cov["channelsFailed"]); len(got) != 0 {
		t.Errorf("被跳过的渠道不该进 channelsFailed，实际 %v：%s", got, raw)
	}
	if got := guardList(t, cov["channelsSucceeded"]); len(got) != 0 {
		t.Errorf("被跳过的渠道不该进 channelsSucceeded，实际 %v：%s", got, raw)
	}

	skipped := guardList(t, cov["channelsSkipped"])
	if len(skipped) != 1 {
		t.Fatalf("channelsSkipped 应有 1 条，实际 %d 条：%s", len(skipped), raw)
	}
	entry := guardObj(t, skipped[0])
	if got, _ := entry["channel"].(string); got != "qunar_list" {
		t.Errorf("channel = %q，期望 qunar_list：%s", got, raw)
	}
	if got, _ := entry["reason"].(string); got != "no_credential" {
		t.Errorf("reason = %q，期望 no_credential：%s", got, raw)
	}
	if got, _ := entry["errorType"].(string); got != "CredentialRequired" {
		t.Errorf("errorType = %q，期望 CredentialRequired：%s", got, raw)
	}
}

// TestAC56_QunarListMalformedCredentialSkipped：凭证在但不可用 ⇒ 同样安静缺席。
func TestAC56_QunarListMalformedCredentialSkipped(t *testing.T) {
	stub := &guardChannel{id: channelid.QunarList}
	stub.err = apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid,
		string(channelid.QunarList), "test", "本地凭证不可用").
		WithCause(credential.ErrMalformed)
	session := newGuardSession(t, stub)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"qunar_list"},
	})

	if ok, _ := env["ok"].(bool); !ok {
		t.Errorf("凭证不可用时 ok 应为 true：%s", raw)
	}
	cov := guardObj(t, guardData(t, env)["coverage"])
	if got := guardList(t, cov["channelsFailed"]); len(got) != 0 {
		t.Errorf("凭证不可用不该进 channelsFailed，实际 %v：%s", got, raw)
	}

	skipped := guardList(t, cov["channelsSkipped"])
	if len(skipped) != 1 {
		t.Fatalf("channelsSkipped 应有 1 条，实际 %d 条：%s", len(skipped), raw)
	}
	entry := guardObj(t, skipped[0])
	if got, _ := entry["reason"].(string); got != "malformed_credential" {
		t.Errorf("reason = %q，期望 malformed_credential：%s", got, raw)
	}
	if got, _ := entry["errorType"].(string); got != "CredentialExpired" {
		t.Errorf("errorType = %q，期望 CredentialExpired：%s", got, raw)
	}
}

// TestAC56_QunarListNoCredentialWithOtherChannel：没有凭证的去哪儿列表 +
// 一个成功的免凭证渠道 ⇒ 整体 ok=true，成功渠道的报价照常返回。
func TestAC56_QunarListNoCredentialWithOtherChannel(t *testing.T) {
	noCred := &guardChannel{id: channelid.QunarList}
	noCred.err = apperr.New(apperr.ErrNoCredential, apperr.ClassAuthRequired,
		string(channelid.QunarList), "test", "本地没有去哪儿登录凭证")

	other := &guardChannel{id: channelid.FliggyDomestic}
	other.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 12345, guardIntPtr(120)), true
	}

	session := newGuardSession(t, noCred, other)
	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"qunar_list", "fliggy_domestic"},
	})

	if ok, _ := env["ok"].(bool); !ok {
		t.Errorf("有渠道成功时 ok 应为 true：%s", raw)
	}
	cov := guardObj(t, guardData(t, env)["coverage"])
	if got := guardStrings(t, cov["channelsSucceeded"]); len(got) != 1 || got[0] != "fliggy_domestic" {
		t.Errorf("channelsSucceeded = %v，期望只有 fliggy_domestic：%s", got, raw)
	}
	skipped := guardList(t, cov["channelsSkipped"])
	if len(skipped) != 1 {
		t.Fatalf("channelsSkipped 应有 1 条，实际 %d 条：%s", len(skipped), raw)
	}
	if got, _ := guardObj(t, skipped[0])["reason"].(string); got != "no_credential" {
		t.Errorf("reason = %q，期望 no_credential：%s", got, raw)
	}
}
