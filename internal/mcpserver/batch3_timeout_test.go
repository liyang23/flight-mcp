package mcpserver

// 本文件是第三批守门断言 ⑤ 的用例：整体超时。
//
// 为什么放在**包内测试**（package mcpserver）：工具级墙钟预算（toolBudget）是
// 15 秒常量，端到端跑一次要干等 15 秒；包内测试可以给调用方一个 100 毫秒的
// deadline，让聚合层在预算内被取消，从而在毫秒级触发**同一条**「整体超时」路径
// （聚合层只看 ctx 状态，不从渠道错误反推 —— 边界清单第 26 行）。
//
// 口径（PRD §7.2 / 边界清单第 26 行 / PRD v1.9 §4.0 / 李阳 2026-12-06 裁定）：
//
//   - errorType=Timeout（聚合层是整体超时的唯一产生者）；
//   - Timeout **只在**「墙钟耗尽 **且未取得任何渠道结论**」时出现
//     （既无成功结论、也无失败结论）⇒ ok=false；
//   - 已有渠道结论但没有成功渠道 ⇒ AllChannelsUnavailable（**不是** Timeout）；
//   - 已有成功渠道 ⇒ ok=true 返回部分结果，**不得**用 Timeout 覆盖已有结果；
//   - **失败体带 data，但 data 里只有 coverage 一个键**（PRD v1.9 §4.0 第 540/
//     542/543 行）：报价等数据字段整体缺席（不是空数组、不是 null 占位）；
//   - coverage 的四个渠道集合必须存在且都是数组（空时是 []，不是 null）；
//   - **整体超时的 coverage 不是字面的「四集合全空」**：被整体预算掐断的渠道
//     进 channelsFailed、同时在 channelsQueried（不变式①）；本次压根没参与的
//     渠道进 channelsSkipped（不变式②）—— PRD v1.9 澄清 ① / PRD §7.1
//     「整体超时」行 + 表下注；
//   - 不重试（聚合层只查一次，不做渠道级重试）。
//
// 「渠道结论」= 渠道**完成**了并给出了结果（成功，或失败但不是被整体预算掐断）。
// 被整体预算掐断的渠道是「**未完成**」：它没给出结论，但仍按渠道级失败进
// coverage.channelsFailed（PRD v1.9 澄清 ① / 边界清单第 26 行）。
//
// 断言一律走**序列化层**（json.Marshal 后的响应体字节），不只看 Go 结构体字段：
// 结构体字段看不出「集合是 null 还是 []」，也看不出「data 里多了一个键」。
//
// 铁律：不触网、不读真实凭证、不用随机源；桩渠道 + 假值。

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/price"
)

// —— 桩渠道 ——

// timeoutChannel 是超时用例的桩渠道：查询阻塞到 ctx 结束（模拟上游迟迟不回），
// 随后返回 **ctx.Err()**。
//
// 口径要点（李阳 2026-12-06 裁定）：被整体预算掐断的渠道是「**未完成**」——
// 它没给出任何结论（既不是成功、也不是失败结论）⇒ 整体超时的判据
// 「无成功 **且** 无失败结论」成立 ⇒ errorType=Timeout。
//
// 所以本桩返回 ctx.Err()，而不是一个与 ctx 无关的普通渠道错误：普通渠道错误
// 是**失败结论**，那样就轮不到 Timeout（那是 AllChannelsUnavailable）。
type timeoutChannel struct {
	// id 是渠道标识。
	id channelid.ID
	// calls 记录 Query 的调用次数（用来断言「不重试」）。
	calls atomic.Int32
}

// ID 实现 channel.Adapter。
func (c *timeoutChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier：阻塞到 ctx 结束，返回 ctx.Err()（没给出任何结论）。
func (c *timeoutChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	c.calls.Add(1)
	<-ctx.Done()
	return price.QueryResult{}, ctx.Err()
}

// channelBudgetChannel 是「渠道**自己**的请求预算耗尽」的桩渠道：立刻返回一个
// 上下文类错误（context.DeadlineExceeded），而**整体 ctx 还活着**。
//
// 它给出的是一条**失败结论**（不是「未完成」）⇒ 整体不得报 Timeout，
// 只能是 AllChannelsUnavailable（李阳 2026-12-06 裁定的第 ② 条）。
type channelBudgetChannel struct {
	// id 是渠道标识。
	id channelid.ID
	// calls 记录 Query 的调用次数。
	calls atomic.Int32
}

// ID 实现 channel.Adapter。
func (c *channelBudgetChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier：立刻返回上下文类错误（模拟渠道自己的预算耗尽）。
func (c *channelBudgetChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	c.calls.Add(1)
	return price.QueryResult{}, context.DeadlineExceeded
}

// failedChannel 是「立刻给出一条失败结论」的桩渠道（错误与 ctx 无关）。
type failedChannel struct {
	// id 是渠道标识。
	id channelid.ID
	// calls 记录 Query 的调用次数。
	calls atomic.Int32
}

// ID 实现 channel.Adapter。
func (c *failedChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier：立刻返回一条与 ctx 无关的渠道级失败结论。
func (c *failedChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	c.calls.Add(1)
	return price.QueryResult{}, apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
		string(c.id), "guard.failed", "桩渠道：查询失败")
}

// successChannel 是「立刻给出一条报价」的桩渠道。
type successChannel struct {
	// id 是渠道标识。
	id channelid.ID
	// quote 是要返回的报价（调用方预先盖好口径章）。
	quote price.Quote
	// calls 记录 Query 的调用次数。
	calls atomic.Int32
}

// ID 实现 channel.Adapter。
func (c *successChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier：立刻返回一条报价。
func (c *successChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	c.calls.Add(1)
	return price.QueryResult{Quotes: []price.Quote{c.quote}}, nil
}

// —— 用例 ——

// TestB3_Guard5_OverallTimeout 覆盖守门断言 ⑤：
// 整体墙钟预算耗尽**且未取得任何渠道结论** ⇒ errorType=Timeout + 失败体的 data
// 只有 coverage + coverage 的四个集合都是空数组 + ok=false + 不重试。
func TestB3_Guard5_OverallTimeout(t *testing.T) {
	ch := &timeoutChannel{id: channelid.FliggyDomestic}
	reg := channel.NewRegistry()
	if err := reg.Register(ch); err != nil {
		t.Fatalf("登记桩渠道失败：%v", err)
	}

	// 100 毫秒后 ctx 失效 ⇒ 聚合层看到「预算耗尽」。
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, env, err := handleMultiSource(config.Default(), reg)(ctx, nil, MultiSourceInput{
		Dep:  "北京",
		Arr:  "杭州",
		Date: "2026-12-20",
	})
	if err != nil {
		t.Fatalf("整体超时应是结构化包络，不得是协议级错误：%v", err)
	}

	// —— 序列化层断言 ——
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("序列化响应体失败：%v", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("解析响应体失败：%v", err)
	}

	if ok, _ := body["ok"].(bool); ok {
		t.Errorf("整体超时时 ok 应为 false：%s", raw)
	}
	if got, _ := body["errorType"].(string); got != "Timeout" {
		t.Errorf("errorType = %q，期望 Timeout：%s", got, raw)
	}

	data, present := body["data"].(map[string]any)
	if !present {
		t.Fatalf("整体超时时响应体应带 data（覆盖集合要能被观察到）：%s", raw)
	}
	if len(data) != 1 {
		t.Errorf("失败体的 data 只应有 coverage 一个键，实际 %d 个：%s", len(data), raw)
	}
	if _, present := data["coverage"]; !present {
		t.Fatalf("失败体的 data 必须装 coverage：%s", raw)
	}

	cov, ok := data["coverage"].(map[string]any)
	if !ok {
		t.Fatalf("coverage 应是对象，实际 %T：%s", data["coverage"], raw)
	}
	for _, key := range []string{"channelsQueried", "channelsSucceeded", "channelsSkipped", "channelsFailed"} {
		value, present := cov[key]
		if !present {
			t.Errorf("coverage.%s 必须存在（空时是 []）：%s", key, raw)
			continue
		}
		if _, isArray := value.([]any); !isArray {
			t.Errorf("coverage.%s 必须是数组（不是 null），实际 %v：%s", key, value, raw)
		}
	}

	// 被整体预算掐断的渠道属「未完成」：它没给出结论，但**按渠道级失败进
	// channelsFailed**，且同时在 channelsQueried（不变式①）——
	// PRD v1.9 澄清 ① / PRD §7.1「整体超时」行 + 表下注。
	queried := stringList(cov["channelsQueried"])
	if !containsString(queried, string(channelid.FliggyDomestic)) {
		t.Errorf("coverage.channelsQueried 必须列出被整体预算掐断的渠道 %s，实际 %v：%s",
			channelid.FliggyDomestic, queried, raw)
	}
	failedChannels := failedChannelNames(cov["channelsFailed"])
	if !containsString(failedChannels, string(channelid.FliggyDomestic)) {
		t.Errorf("coverage.channelsFailed 必须列出被整体预算掐断的渠道 %s，实际 %v：%s",
			channelid.FliggyDomestic, failedChannels, raw)
	}
	// 没有任何渠道给出结论 ⇒ 成功集合是空数组。
	if got := stringList(cov["channelsSucceeded"]); len(got) != 0 {
		t.Errorf("channelsSucceeded 应为空数组，实际 %v：%s", got, raw)
	}
	// 被跳过的渠道（本次没发起请求）只进 channelsSkipped，不进 queried/failed
	// （不变式②：channelsSkipped ∩ channelsQueried == ∅）。
	for _, name := range failedChannelNames(cov["channelsSkipped"]) {
		if containsString(queried, name) {
			t.Errorf("被跳过的渠道 %s 不得出现在 channelsQueried（不变式②）：%s", name, raw)
		}
		if containsString(failedChannels, name) {
			t.Errorf("被跳过的渠道 %s 不得出现在 channelsFailed（不变式②）：%s", name, raw)
		}
	}

	if calls := ch.calls.Load(); calls != 1 {
		t.Errorf("整体超时不得重试，实际调用 %d 次", calls)
	}
}

// TestB3_TimeoutNeedsNoChannelConclusion 钉住「Timeout 的判据是『无任何渠道结论』」
// （李阳 2026-12-06 裁定的第 ① / ② 条）：
//
// 渠道**自己**的请求预算耗尽（返回一个上下文类错误），而**整体 ctx 还活着**
// ⇒ 这个渠道给出的是一条**失败结论** ⇒ 不得报 Timeout，只能是
// AllChannelsUnavailable。
//
// 这条同时挡住「从渠道错误反推超时」的实现（渠道错误里就带着超时信息，
// 但整体预算没耗尽 ⇒ 不是 Timeout）。
func TestB3_TimeoutNeedsNoChannelConclusion(t *testing.T) {
	ch := &channelBudgetChannel{id: channelid.FliggyDomestic}
	reg := channel.NewRegistry()
	if err := reg.Register(ch); err != nil {
		t.Fatalf("登记桩渠道失败：%v", err)
	}

	// 整体 ctx 还有 5 秒才到期 ⇒ 一定不是「整体预算耗尽」。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, env, err := handleMultiSource(config.Default(), reg)(ctx, nil, MultiSourceInput{
		Dep:      "北京",
		Arr:      "杭州",
		Date:     "2026-12-20",
		Channels: []string{string(channelid.FliggyDomestic)},
	})
	if err != nil {
		t.Fatalf("渠道级失败应是结构化包络，不得是协议级错误：%v", err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("序列化响应体失败：%v", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("解析响应体失败：%v", err)
	}

	if got, _ := body["errorType"].(string); got != "AllChannelsUnavailable" {
		t.Errorf("errorType = %q，期望 AllChannelsUnavailable（渠道给出了失败结论，不是 Timeout）：%s", got, raw)
	}
	if ok, _ := body["ok"].(bool); ok {
		t.Errorf("全部渠道失败时 ok 应为 false：%s", raw)
	}
}

// TestB3_TimeoutNeedsNoConclusionNotSuccess 钉住「有失败结论 ⇒ 即使整体预算耗尽
// 也不是 Timeout」（李阳 2026-12-06 裁定的第 ② 条）：
//
// 一个渠道**已经给出失败结论**（错误与 ctx 无关），另一个渠道阻塞到整体预算耗尽
// （未完成、没给出结论）⇒ 整体必须是 AllChannelsUnavailable（**不是** Timeout），
// 且 coverage 里必须列出那个失败渠道。
//
// 这条正是「Timeout 判据从『无成功』改成『无成功**且**无失败结论』」的守门用例：
// 旧判据（isTimedOut && 没有成功渠道）在这里会误报 Timeout。
func TestB3_TimeoutNeedsNoConclusionNotSuccess(t *testing.T) {
	reg := channel.NewRegistry()
	if err := reg.Register(&failedChannel{id: channelid.FliggyDomestic}); err != nil {
		t.Fatalf("登记失败桩渠道失败：%v", err)
	}
	if err := reg.Register(&timeoutChannel{id: channelid.FliggyIntlCalendar}); err != nil {
		t.Fatalf("登记超时桩渠道失败：%v", err)
	}

	// 整体 ctx 100 毫秒后耗尽 ⇒ 被掐断的渠道确实「未完成」。
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, env, err := handleMultiSource(config.Default(), reg)(ctx, nil, MultiSourceInput{
		Dep:      "北京",
		Arr:      "杭州",
		Date:     "2026-12-20",
		Channels: []string{string(channelid.FliggyDomestic), string(channelid.FliggyIntlCalendar)},
	})
	if err != nil {
		t.Fatalf("整体失败应是结构化包络，不得是协议级错误：%v", err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("序列化响应体失败：%v", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("解析响应体失败：%v", err)
	}

	if got, _ := body["errorType"].(string); got != "AllChannelsUnavailable" {
		t.Errorf("errorType = %q，期望 AllChannelsUnavailable（已有失败结论，不是 Timeout）：%s", got, raw)
	}
	if ok, _ := body["ok"].(bool); ok {
		t.Errorf("没有成功渠道时 ok 应为 false：%s", raw)
	}

	data, _ := body["data"].(map[string]any)
	cov, _ := data["coverage"].(map[string]any)
	failed, _ := cov["channelsFailed"].([]any)
	channels := []string{}
	for _, item := range failed {
		obj, _ := item.(map[string]any)
		name, _ := obj["channel"].(string)
		channels = append(channels, name)
	}
	if !containsString(channels, string(channelid.FliggyDomestic)) {
		t.Errorf("coverage.channelsFailed 必须列出给出失败结论的渠道 %s，实际 %v：%s",
			channelid.FliggyDomestic, channels, raw)
	}
}

// containsString 判断字符串列表里有没有某个值。
func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// stringList 从 coverage 的字符串数组里取值（空时是 []，不是 null）。
//
// 本文件在**内部包**（package mcpserver）里 ⇒ 用不了外部测试包
// （package mcpserver_test）里的 guardStrings 助手。
func stringList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, _ := item.(string)
		out = append(out, s)
	}
	return out
}

// failedChannelNames 从 coverage 的 channelsFailed / channelsSkipped 数组里
// 取出渠道名（条目形如 {"channel":"…", …}）。
func failedChannelNames(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		obj, _ := item.(map[string]any)
		name, _ := obj["channel"].(string)
		out = append(out, name)
	}
	return out
}

// TestB3_TimeoutKeepsExistingSuccess 钉住「已有成功渠道 ⇒ ok=true 返回部分结果，
// 不得用 Timeout 覆盖已有结果」（李阳 2026-12-06 裁定的第 ③ 条）：
//
// 一个渠道成功给出报价，另一个渠道阻塞到整体预算耗尽（未完成、没给出结论）
// ⇒ 整体必须 ok=true，成功那条报价必须出现在 quotes 里。
func TestB3_TimeoutKeepsExistingSuccess(t *testing.T) {
	quote, err := price.Stamp(price.Quote{
		TotalCents: 50000,
		FareCents:  50000,
		Currency:   price.CurrencyCNY,
		Passenger:  price.Passenger{Adult: 1},
		Date:       "2026-12-20",
		Route:      price.Route{DepCity: "北京", ArrCity: "杭州"},
	}, channelid.FliggyDomestic)
	if err != nil {
		t.Fatalf("构造报价失败：%v", err)
	}

	reg := channel.NewRegistry()
	if err := reg.Register(&successChannel{id: channelid.FliggyDomestic, quote: quote}); err != nil {
		t.Fatalf("登记成功桩渠道失败：%v", err)
	}
	if err := reg.Register(&timeoutChannel{id: channelid.FliggyIntlCalendar}); err != nil {
		t.Fatalf("登记超时桩渠道失败：%v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, env, err := handleMultiSource(config.Default(), reg)(ctx, nil, MultiSourceInput{
		Dep:      "北京",
		Arr:      "杭州",
		Date:     "2026-12-20",
		Channels: []string{string(channelid.FliggyDomestic), string(channelid.FliggyIntlCalendar)},
	})
	if err != nil {
		t.Fatalf("部分成功应是结构化包络，不得是协议级错误：%v", err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("序列化响应体失败：%v", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("解析响应体失败：%v", err)
	}

	if ok, _ := body["ok"].(bool); !ok {
		t.Fatalf("已有成功渠道时 ok 应为 true（不得用 Timeout 覆盖已有结果）：%s", raw)
	}
	if got, present := body["errorType"]; present {
		t.Errorf("已有成功渠道时不得有 errorType，实际 %v：%s", got, raw)
	}
	data, _ := body["data"].(map[string]any)
	quotes, _ := data["quotes"].([]any)
	if len(quotes) != 1 {
		t.Fatalf("成功那条渠道的报价必须出现在 quotes 里，实际 %d 条：%s", len(quotes), raw)
	}
}
