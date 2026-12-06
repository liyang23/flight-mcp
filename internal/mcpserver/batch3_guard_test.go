package mcpserver_test

// 本文件是第三批（batch 3）的**十条守门断言**用例（docs/handoff-batch3.md §4.3）。
//
// 十条断言逐条对应：
//
//	① 拿不到真实起降时刻 ⇒ segments[].durationMin 出 null（不是 0）
//	② option 的 leg 上不得有 durationMin（PRD §7.6）
//	③ durationMin / totalDurationMin / durationKnown / transferDurationMin 不得带 omitempty
//	④ 同价排序：totalPrice → totalDurationMin（null 最后）→ channel 字典序；连续三次一致（AC-1.2）
//	⑤ 整体超时：errorType=Timeout + 四集合全空 + ok=false + 不重试
//	   （在 batch3_timeout_test.go —— 需要直接驱动工具层，故放在包内测试）
//	⑥ 实际尝试的渠道全部失败 ⇒ AllChannelsUnavailable；全部跳过 ⇒ 不得是它
//	⑦ 无价（no_data）⇒ dataEmpty=true + quotes=[] + 响应体里没有 errorType
//	⑧ buildPrice 更低但舱位价更高 ⇒ 排序不变（AC-2.3）
//	⑨ cities.length > 6 ⇒ 不得报 invalid_input，且不生成改序候选（另两类仍生成）
//	⑩ R-5 按**夜数**判定（minStayHours=12 ⇒ 至少 1 夜；0 夜 ⇒ R-5 不适用）
//
// 另外覆盖 PM 2026-12-06 的去哪儿零价裁定：无价条目不得以 totalPrice=0 出现在
// 对外报价里，且无价不是错误（不产生 errorType）。
//
// 铁律：不触网、不读真实凭证、不用随机源；桩渠道 + 假值。

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/mcpserver"
	"flight-mcp/internal/price"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// —— 桩渠道 ——

// guardPricing 是桩渠道的取价函数：按 (dep, arr, date) 给出报价与是否命中。
type guardPricing func(dep, arr, date string) (price.Quote, bool)

// guardChannel 是守门用例的桩渠道：实现 channel.Adapter + channel.Querier
// （顺带实现 channel.PlaceQuerier）。
//
// 桩渠道登记进 channel.Registry 之后，聚合层会真正走完整流程
// （并发查询 → 汇总 → 排序 → 覆盖集合 → 错误翻译），但**不会发出任何上游请求**。
type guardChannel struct {
	// id 是渠道标识（必须是已知渠道）。
	id channelid.ID
	// pricing 是取价函数；nil = 一律无价（渠道成功但没有报价）。
	pricing guardPricing
	// err 非空时 Query 直接返回该错误（渠道级失败）。
	err error
	// blockUntilCancel 为 true 时 Query 阻塞到 ctx 结束（模拟整体预算耗尽）。
	blockUntilCancel bool
	// calls 记录 Query 的调用次数（用来断言「不重试」）。
	calls atomic.Int32
	// places 是 Places 的返回值。
	places []geo.Airport
}

// ID 实现 channel.Adapter。
func (c *guardChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier。
func (c *guardChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	c.calls.Add(1)
	if c.blockUntilCancel {
		<-ctx.Done()
		return price.QueryResult{}, ctx.Err()
	}
	if c.err != nil {
		return price.QueryResult{}, c.err
	}
	out := price.QueryResult{Quotes: []price.Quote{}}
	if c.pricing == nil {
		return out, nil
	}
	for _, date := range req.Dates {
		q, ok := c.pricing(req.Dep, req.Arr, date)
		if !ok {
			continue
		}
		out.Quotes = append(out.Quotes, q)
	}
	return out, nil
}

// Places 实现 channel.PlaceQuerier。
func (c *guardChannel) Places(ctx context.Context, keyword string) ([]geo.Airport, error) {
	return c.places, nil
}

// guardQuote 造一条归一化报价：渠道口径由 price.Stamp 盖上，其余全是假值。
func guardQuote(t *testing.T, id channelid.ID, dep, arr, date string, totalCents int64, durationMin *int) price.Quote {
	t.Helper()
	q, err := price.Stamp(price.Quote{
		TotalCents:       totalCents,
		FareCents:        totalCents,
		Currency:         price.CurrencyCNY,
		Passenger:        price.Passenger{Adult: 1},
		Date:             date,
		TotalDurationMin: durationMin,
		Segments:         []price.Segment{},
		Route:            price.Route{DepCity: dep, ArrCity: arr},
	}, id)
	if err != nil {
		t.Fatalf("构造报价失败：%v", err)
	}
	return q
}

// guardIntPtr 取整数的指针。
func guardIntPtr(v int) *int { return &v }

// —— 会话与调用辅助 ——

// newGuardSession 用给定的桩渠道起一个 MCP 会话（不发起任何上游请求）。
func newGuardSession(t *testing.T, chans ...*guardChannel) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	reg := channel.NewRegistry()
	for _, c := range chans {
		if err := reg.Register(c); err != nil {
			t.Fatalf("登记桩渠道 %s 失败：%v", c.id, err)
		}
	}

	server := mcpserver.NewWithRegistry(config.Default(), reg)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("连接服务端失败：%v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "flight-mcp-guard-test", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("连接客户端失败：%v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

// guardCall 调用一个工具，返回原始 JSON 字节与解析后的通用结构。
func guardCall(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) ([]byte, map[string]any) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("调用 %s 失败：%v", name, err)
	}
	if result.IsError {
		t.Fatalf("调用 %s 报了协议级错误：%v", name, result.Content)
	}
	if result.StructuredContent == nil {
		t.Fatalf("调用 %s 没有结构化返回体", name)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化 %s 的返回体失败：%v", name, err)
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("解析 %s 的返回体失败：%v", name, err)
	}
	return raw, env
}

// guardData 取返回体里的 data。
func guardData(t *testing.T, env map[string]any) map[string]any {
	t.Helper()
	data, ok := env["data"].(map[string]any)
	if !ok {
		t.Fatalf("返回体里没有 data：%v", env)
	}
	return data
}

// guardObj 把任意值当成对象取。
func guardObj(t *testing.T, v any) map[string]any {
	t.Helper()
	obj, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("期望对象，实际 %T（%v）", v, v)
	}
	return obj
}

// guardList 把任意值当成数组取。
func guardList(t *testing.T, v any) []any {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("期望数组，实际 %T（%v）", v, v)
	}
	return list
}

// guardStrings 把任意值当成字符串数组取。
func guardStrings(t *testing.T, v any) []string {
	t.Helper()
	out := []string{}
	for _, item := range guardList(t, v) {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("期望字符串数组元素，实际 %T", item)
		}
		out = append(out, s)
	}
	return out
}

// guardFieldByJSONTag 按对外 json tag 定位字段（Go 字段改名后断言仍然有效）。
func guardFieldByJSONTag(t *testing.T, typ reflect.Type, tag string) reflect.StructField {
	t.Helper()
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if strings.Split(f.Tag.Get("json"), ",")[0] == tag {
			return f
		}
	}
	t.Fatalf("%s 缺少 json tag 为 %q 的字段（PRD 锁定的对外字段名）", typ.Name(), tag)
	return reflect.StructField{}
}

// —— 断言 ① ——

// TestB3_Guard1_UnknownSegmentDurationIsNull 覆盖守门断言 ①：
// 拿不到该航段的真实起降时刻时，segments[].durationMin 必须是 null，不得是 0；
// 「已知 0」与「未知」必须可区分。
func TestB3_Guard1_UnknownSegmentDurationIsNull(t *testing.T) {
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		q := guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, nil)
		// 航段明细存在，但拿不到该航段的飞行时长 ⇒ DurationMin 为 nil。
		q.Segments = []price.Segment{{
			FlightNo:    "FAKE100",
			DepAirport:  "PEK",
			ArrAirport:  "HGH",
			DepTime:     "",
			ArrTime:     "",
			DurationMin: nil,
		}}
		return q, true
	}
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("ok 应为 true：%s", raw)
	}
	quotes := guardList(t, guardData(t, env)["quotes"])
	if len(quotes) != 1 {
		t.Fatalf("应有 1 条报价，实际 %d 条：%s", len(quotes), raw)
	}
	segments := guardList(t, guardObj(t, quotes[0])["segments"])
	if len(segments) != 1 {
		t.Fatalf("应有 1 个航段，实际 %d 个：%s", len(segments), raw)
	}
	seg := guardObj(t, segments[0])
	value, present := seg["durationMin"]
	if !present {
		t.Errorf("segments[].durationMin 字段必须存在（不得因 omitempty 消失）：%s", raw)
	}
	if value != nil {
		t.Errorf("拿不到时刻时 segments[].durationMin 必须是 null，实际 %v：%s", value, raw)
	}
}

// —— 断言 ② ——

// TestB3_Guard2_OptionLegHasNoDurationMin 覆盖守门断言 ②（PRD §7.6）：
// 对外 option 的 leg 上**不得**出现 durationMin —— 逐航段时长已由报价的
// segments[].durationMin 表达。
//
// 结构层的同名守门位见 mcpserver_l2_durationnull_test.go
// （TestL2_OptionLegHasNoDurationField）；这里是**线上字节**层的补充。
func TestB3_Guard2_OptionLegHasNoDurationMin(t *testing.T) {
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "compare_itinerary_options", map[string]any{
		"options": []any{
			map[string]any{
				"label": "A",
				"legs":  []any{map[string]any{"dep": "北京", "arr": "杭州", "date": "2026-12-20"}},
			},
			map[string]any{
				"label": "B",
				"legs":  []any{map[string]any{"dep": "北京", "arr": "杭州", "date": "2026-12-21"}},
			},
		},
		"baselineLabel": "A",
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("ok 应为 true：%s", raw)
	}
	options := guardList(t, guardData(t, env)["options"])
	if len(options) != 2 {
		t.Fatalf("应有 2 个方案，实际 %d 个：%s", len(options), raw)
	}
	for i, opt := range options {
		for j, leg := range guardList(t, guardObj(t, opt)["legs"]) {
			obj := guardObj(t, leg)
			if _, present := obj["durationMin"]; present {
				t.Errorf("方案 %d 的第 %d 段不得带 durationMin 字段：%s", i, j, raw)
			}
		}
	}
}

// —— 断言 ③ ——

// TestB3_Guard3_DurationFieldsHaveNoOmitEmpty 覆盖守门断言 ③：
// durationMin / totalDurationMin / durationKnown / transferDurationMin 一律
// **不得带 omitempty** —— 「未知」要能表达成 null（不许整段消失）。
func TestB3_Guard3_DurationFieldsHaveNoOmitEmpty(t *testing.T) {
	cases := []struct {
		typ    reflect.Type
		fields []string
	}{
		{reflect.TypeOf(mcpserver.Segment{}), []string{"durationMin"}},
		{reflect.TypeOf(mcpserver.Quote{}), []string{"totalDurationMin"}},
		{reflect.TypeOf(mcpserver.ComparedOption{}), []string{"totalDurationMin", "durationKnown", "transferDurationMin"}},
		{reflect.TypeOf(mcpserver.SuggestedVariant{}), []string{"totalDurationMin", "durationKnown", "transferDurationMin"}},
		{reflect.TypeOf(mcpserver.OptionDelta{}), []string{"durationMin"}},
	}
	for _, c := range cases {
		for _, name := range c.fields {
			f := guardFieldByJSONTag(t, c.typ, name)
			if strings.Contains(f.Tag.Get("json"), "omitempty") {
				t.Errorf("%s.%s 的 json tag = %q，不得带 omitempty（未知必须是 null，不是字段消失）",
					c.typ.Name(), f.Name, f.Tag.Get("json"))
			}
		}
	}

	// 序列化层：零值也必须把字段写出来（null / false），不得整段省略。
	raw, err := json.Marshal(mcpserver.ComparedOption{})
	if err != nil {
		t.Fatalf("json.Marshal 报错：%v", err)
	}
	for _, want := range []string{`"totalDurationMin":null`, `"transferDurationMin":null`, `"durationKnown":false`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("零值方案必须序列化出 %s，实际 %s", want, raw)
		}
	}
}

// —— 断言 ④ ——

// TestB3_Guard4_SortByPriceThenDurationThenChannel 覆盖守门断言 ④（AC-1.2）：
// 排序三键 = totalPrice 升序 → totalDurationMin 升序（**null 排最后**）→
// channel 字典序；同一份输入连续三次调用必须得到同一个顺序。
//
// 三条报价同价，时长取 **120 / 300 / 未知（null）**，并且**故意让时长序与
// 渠道字典序互相矛盾**：
//
//	qunar_lowprice      时长 120 ⇒ 期望排第一（字典序最后）
//	fliggy_domestic     时长 300 ⇒ 期望排第二（字典序第一）
//	fliggy_intl_calendar 时长 null ⇒ 期望排最后（字典序居中）
//
// 这样这条断言**有鉴别力**：把第二键整个删掉（只按渠道名字典序排），得到的会是
// fliggy_domestic / fliggy_intl_calendar / qunar_lowprice ⇒ 与期望顺序不符 ⇒
// 用例必红；把 null 当成 0（时长塌成 0 的老 bug）⇒ fliggy_intl_calendar 会排到
// 第一 ⇒ 用例同样必红。
//
// **渠道显式点名**：首批默认渠道集已收敛为国内线（不含 fliggy_intl_calendar，
// 见 TestDefaultChannelsAreDomesticOnly）。本用例验的是**排序三键**（尤其
// null 时长排最后），不是默认渠道集 ⇒ 显式点名三个渠道，让时长 null 的桩渠道
// 仍参与排序，断言强度不降。
func TestB3_Guard4_SortByPriceThenDurationThenChannel(t *testing.T) {
	const total = 50000

	// 三个渠道同价，时长与渠道字典序**故意相反**。
	mk := func(id channelid.ID, dur *int) *guardChannel {
		ch := &guardChannel{id: id}
		ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
			return guardQuote(t, id, dep, arr, date, total, dur), true
		}
		return ch
	}
	chFliggy := mk(channelid.FliggyDomestic, guardIntPtr(300))
	chIntl := mk(channelid.FliggyIntlCalendar, nil)
	chQunar := mk(channelid.QunarLowprice, guardIntPtr(120))

	session := newGuardSession(t, chFliggy, chIntl, chQunar)

	want := []string{
		string(channelid.QunarLowprice),      // 时长 120 ⇒ 同价里最短，排第一（字典序最后）
		string(channelid.FliggyDomestic),     // 时长 300 ⇒ 同价里次短（字典序第一）
		string(channelid.FliggyIntlCalendar), // 时长未知 ⇒ 排最后（不得被当成 0 排前面）
	}
	wantDuration := []any{float64(120), float64(300), nil}
	for round := 1; round <= 3; round++ {
		raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
			"dep": "北京", "arr": "杭州", "date": "2026-12-20",
			"channels": []any{
				string(channelid.QunarLowprice),
				string(channelid.FliggyDomestic),
				string(channelid.FliggyIntlCalendar),
			},
		})
		if ok, _ := env["ok"].(bool); !ok {
			t.Fatalf("ok 应为 true：%s", raw)
		}
		got := []string{}
		gotDuration := []any{}
		for _, q := range guardList(t, guardData(t, env)["quotes"]) {
			obj := guardObj(t, q)
			got = append(got, obj["channel"].(string))
			gotDuration = append(gotDuration, obj["totalDurationMin"])
		}
		if len(got) != len(want) {
			t.Fatalf("第 %d 轮报价数 = %d，期望 %d：%s", round, len(got), len(want), raw)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("第 %d 轮第 %d 条的渠道 = %q，期望 %q：%s", round, i, got[i], want[i], raw)
			}
		}
		// 第二键真的在起作用：120 在 300 前面、null 在最后。
		// 这三个值与渠道字典序**互相矛盾** ⇒ 不可能靠 channel 字典序蒙对。
		for i := range wantDuration {
			if gotDuration[i] != wantDuration[i] {
				t.Errorf("第 %d 轮第 %d 条的 totalDurationMin = %v，期望 %v：%s",
					round, i, gotDuration[i], wantDuration[i], raw)
			}
		}
	}
}

// —— 断言 ⑥ ——

// TestB3_Guard6_AllFailedVsAllSkipped 覆盖守门断言 ⑥：
// 实际尝试的渠道全部失败 ⇒ AllChannelsUnavailable；
// 全部被跳过（本次不参与）⇒ **不得**是 AllChannelsUnavailable。
func TestB3_Guard6_AllFailedVsAllSkipped(t *testing.T) {
	// 情形一：三个免凭证渠道（A 类）全部失败。
	failing := []*guardChannel{}
	for _, id := range []channelid.ID{channelid.QunarLowprice, channelid.FliggyDomestic, channelid.FliggyIntlCalendar} {
		ch := &guardChannel{id: id}
		ch.err = apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(id), "guard", "桩渠道故意失败")
		failing = append(failing, ch)
	}
	session := newGuardSession(t, failing...)
	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	if ok, _ := env["ok"].(bool); ok {
		t.Errorf("全部渠道失败时 ok 应为 false：%s", raw)
	}
	if got, _ := env["errorType"].(string); got != "AllChannelsUnavailable" {
		t.Errorf("全部渠道失败时 errorType = %q，期望 AllChannelsUnavailable：%s", got, raw)
	}
	coverage := guardObj(t, guardData(t, env)["coverage"])
	if len(guardList(t, coverage["channelsFailed"])) == 0 {
		t.Errorf("全部渠道失败时 channelsFailed 应非空：%s", raw)
	}

	// 情形二：一个渠道都没登记 ⇒ 全部被跳过（本次不参与）。
	session2 := newGuardSession(t)
	raw2, env2 := guardCall(t, session2, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	if ok, _ := env2["ok"].(bool); !ok {
		t.Errorf("全部跳过时 ok 应为 true：%s", raw2)
	}
	if got, _ := env2["errorType"].(string); strings.Contains(got, "AllChannelsUnavailable") {
		t.Errorf("全部跳过时不得是 AllChannelsUnavailable，实际 %q：%s", got, raw2)
	}
	if _, present := env2["errorType"]; present {
		t.Errorf("全部跳过时响应体不得带 errorType：%s", raw2)
	}
	coverage2 := guardObj(t, guardData(t, env2)["coverage"])
	if len(guardList(t, coverage2["channelsSkipped"])) == 0 {
		t.Errorf("全部跳过时 channelsSkipped 应非空：%s", raw2)
	}
}

// —— 断言 ⑦ ——

// TestB3_Guard7_NoDataIsNotAnError 覆盖守门断言 ⑦：
// 渠道正常但确实无价 ⇒ dataEmpty=true + quotes=[] + **响应体里没有 errorType**。
func TestB3_Guard7_NoDataIsNotAnError(t *testing.T) {
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) { return price.Quote{}, false }
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Errorf("无价时 ok 应为 true（无价不是错误）：%s", raw)
	}
	if _, present := env["errorType"]; present {
		t.Errorf("无价时响应体不得出现 errorType：%s", raw)
	}
	data := guardData(t, env)
	if empty, _ := data["dataEmpty"].(bool); !empty {
		t.Errorf("无价时 dataEmpty 应为 true：%s", raw)
	}
	if quotes := guardList(t, data["quotes"]); len(quotes) != 0 {
		t.Errorf("无价时 quotes 应为空数组：%s", raw)
	}
}

// TestB3_Guard7b_ZeroPriceQuoteIsNotPublished 覆盖 PM 2026-12-06 的去哪儿零价裁定：
// 无价（HasPrice=false、总价 0）的条目**不是报价** —— 对外不得出现 totalPrice=0 的报价，
// 且无价不是错误（不产生 errorType）；所有日期都无价时 dataEmpty=true + quotes=[]。
func TestB3_Guard7b_ZeroPriceQuoteIsNotPublished(t *testing.T) {
	ch := &guardChannel{id: channelid.QunarLowprice}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		// HasPrice=false 的等价形态：总价 0。
		return guardQuote(t, channelid.QunarLowprice, dep, arr, date, 0, nil), true
	}
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Errorf("无价时 ok 应为 true：%s", raw)
	}
	if _, present := env["errorType"]; present {
		t.Errorf("无价时响应体不得出现 errorType：%s", raw)
	}
	data := guardData(t, env)
	if quotes := guardList(t, data["quotes"]); len(quotes) != 0 {
		t.Errorf("无价时不得出现任何报价（尤其不得出现 totalPrice=0）：%s", raw)
	}
	if empty, _ := data["dataEmpty"].(bool); !empty {
		t.Errorf("所有日期都无价时 dataEmpty 应为 true：%s", raw)
	}
	if strings.Contains(string(raw), `"totalPrice":0`) {
		t.Errorf("响应体里不得出现 totalPrice=0 的报价：%s", raw)
	}
}

// —— 断言 ⑧ ——

// TestB3_Guard8_BuildPriceDoesNotAffectSort 覆盖守门断言 ⑧（AC-2.3）：
// buildPrice（航司舱位基准价）是独立字段，**不作对外 totalPrice、不参与排序**。
// 这里让 buildPrice 更低的那条舱位价更高 ⇒ 排序必须仍按舱位价（totalPrice）。
func TestB3_Guard8_BuildPriceDoesNotAffectSort(t *testing.T) {
	// 飞猪：舱位价 300 元、基准价 100 元（基准价更低）。
	chFliggy := &guardChannel{id: channelid.FliggyDomestic}
	chFliggy.pricing = func(dep, arr, date string) (price.Quote, bool) {
		q := guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 30000, guardIntPtr(120))
		q.HasBuildPrice = true
		q.BuildPriceCents = 10000
		return q, true
	}
	// 去哪儿：舱位价 200 元、基准价 500 元（基准价更高）。
	chQunar := &guardChannel{id: channelid.QunarLowprice}
	chQunar.pricing = func(dep, arr, date string) (price.Quote, bool) {
		q := guardQuote(t, channelid.QunarLowprice, dep, arr, date, 20000, guardIntPtr(120))
		q.HasBuildPrice = true
		q.BuildPriceCents = 50000
		return q, true
	}
	session := newGuardSession(t, chFliggy, chQunar)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	quotes := guardList(t, guardData(t, env)["quotes"])
	if len(quotes) != 2 {
		t.Fatalf("应有 2 条报价，实际 %d 条：%s", len(quotes), raw)
	}
	first := guardObj(t, quotes[0])
	second := guardObj(t, quotes[1])
	if first["channel"] != string(channelid.QunarLowprice) {
		t.Errorf("第一条应是舱位价更低（200 元）的去哪儿报价，实际 %v：%s", first["channel"], raw)
	}
	if second["channel"] != string(channelid.FliggyDomestic) {
		t.Errorf("第二条应是飞猪报价，实际 %v：%s", second["channel"], raw)
	}
	// 排序看的是**舱位价**（totalPrice）本身：不只看顺序，还要看价是 200 / 300
	// （只看顺序的话，buildPrice 参与了排序也未必看得出来）。
	if got, ok := first["totalPrice"].(float64); !ok || got != 200 {
		t.Errorf("第一条的 totalPrice 应为 200，实际 %v：%s", first["totalPrice"], raw)
	}
	if got, ok := second["totalPrice"].(float64); !ok || got != 300 {
		t.Errorf("第二条的 totalPrice 应为 300，实际 %v：%s", second["totalPrice"], raw)
	}
	// buildPrice 仍要作为独立字段给出（但不影响排序）。
	if got, ok := second["buildPrice"].(float64); !ok || got != 100 {
		t.Errorf("buildPrice 应为 100，实际 %v：%s", second["buildPrice"], raw)
	}
}

// —— 断言 ⑨ ——

// TestB3_Guard9_ManyCitiesNoInvalidInput 覆盖守门断言 ⑨：
// cities.length > 6 **不是错误**（不得报 invalid_input），只是不生成
// 「调整城市顺序」候选；另两类候选（加中转站、平移日期）照常生成。
func TestB3_Guard9_ManyCitiesNoInvalidInput(t *testing.T) {
	// 7 个城市（其中 7 个在白名单里 ⇒ 剩下的西安/郑州/武汉可作中转城）。
	cities := []string{"北京", "上海", "广州", "深圳", "成都", "重庆", "昆明"}
	dates := []string{
		"2026-12-20", "2026-12-23", "2026-12-25",
		"2026-12-27", "2026-12-29", "2026-12-31",
	}

	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "suggest_itinerary_variants", map[string]any{
		"trip": map[string]any{
			"cities": cities,
			"dates":  dates,
		},
		// 候选数上限放到 50（默认 6），避免候选池被默认上限截断后看不到某一类。
		"maxCandidates": 50,
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("7 个城市时 ok 应为 true（不得报 invalid_input）：%s", raw)
	}
	if got, _ := env["errorType"].(string); got == "InvalidArgument" {
		t.Fatalf("7 个城市不得报 invalid_input：%s", raw)
	}

	origins := map[string]int{}
	for _, opt := range guardList(t, guardData(t, env)["options"]) {
		origins[guardObj(t, opt)["origin"].(string)]++
	}
	if origins["reorder"] != 0 {
		t.Errorf("7 个城市不得生成改序候选，实际生成 %d 个：%s", origins["reorder"], raw)
	}
	if origins["add_transfer"] == 0 {
		t.Errorf("7 个城市仍应生成加中转站候选：%s", raw)
	}
	if origins["date_shift"] == 0 {
		t.Errorf("7 个城市仍应生成平移日期候选：%s", raw)
	}
}

// —— 断言 ⑩ ——

// TestB3_Guard10_R5JudgedByNights 覆盖守门断言 ⑩：
// R-5 一律按**夜数**判定（门槛由 minStayHours 折算成夜数）：
//   - minStayHours=12 ⇒ 门槛 1 夜；
//   - 候选某城 0 夜而基准 > 0 夜 ⇒ 违反；
//   - 两边都是 0 夜（过境不过夜）⇒ R-5 不适用。
func TestB3_Guard10_R5JudgedByNights(t *testing.T) {
	// 情形一：门槛按夜数折算（48 小时 ⇒ 2 夜），候选只停 1 夜 ⇒ 违反 R-5。
	//
	// 必须有两段（段间日期差才有「夜」）：单段行程没有过夜城市，R-5 不适用。
	ch1 := &guardChannel{id: channelid.FliggyDomestic}
	ch1.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session1 := newGuardSession(t, ch1)
	raw1, env1 := guardCall(t, session1, "suggest_itinerary_variants", map[string]any{
		"trip": map[string]any{
			"cities": []string{"北京", "上海", "广州"},
			"dates":  []string{"2026-12-20", "2026-12-21"},
		},
		"constraints":   map[string]any{"minStayHours": 48},
		"maxCandidates": 50,
	})
	if ok, _ := env1["ok"].(bool); !ok {
		t.Fatalf("ok 应为 true：%s", raw1)
	}
	thresholdHit := false
	for _, opt := range guardList(t, guardData(t, env1)["options"]) {
		for _, v := range guardList(t, guardObj(t, opt)["violations"]) {
			text := v.(string)
			if strings.HasPrefix(text, "R-5:") && strings.Contains(text, "夜") {
				thresholdHit = true
			}
		}
	}
	if !thresholdHit {
		t.Errorf("minStayHours=48（折 2 夜）时，停留 1 夜的候选必须报 R-5：%s", raw1)
	}

	// 情形二：改序候选把某城的夜数降到 0 ⇒ 违反 R-5；
	// 加中转站候选里的中转城两边都是 0 夜 ⇒ R-5 不适用（不得报）。
	ch2 := &guardChannel{id: channelid.FliggyDomestic}
	ch2.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session2 := newGuardSession(t, ch2)
	raw2, env2 := guardCall(t, session2, "suggest_itinerary_variants", map[string]any{
		"trip": map[string]any{
			"cities": []string{"北京", "上海", "广州", "深圳"},
			"dates":  []string{"2026-12-20", "2026-12-23", "2026-12-25"},
		},
		"constraints":   map[string]any{"minStayHours": 12},
		"maxCandidates": 50,
	})
	if ok, _ := env2["ok"].(bool); !ok {
		t.Fatalf("ok 应为 true：%s", raw2)
	}
	reorderR5 := false
	addTransferR5 := false
	sawAddTransfer := false
	for _, opt := range guardList(t, guardData(t, env2)["options"]) {
		obj := guardObj(t, opt)
		origin := obj["origin"].(string)
		hasR5 := false
		for _, v := range guardList(t, obj["violations"]) {
			text := v.(string)
			if strings.HasPrefix(text, "R-5:") {
				hasR5 = true
				if !strings.Contains(text, "夜") {
					t.Errorf("R-5 的说明必须按夜数表述，实际 %q", text)
				}
			}
		}
		switch origin {
		case "reorder":
			reorderR5 = reorderR5 || hasR5
		case "add_transfer":
			sawAddTransfer = true
			addTransferR5 = addTransferR5 || hasR5
		}
	}
	if !reorderR5 {
		t.Errorf("改序候选把停留夜数降到 0 时必须报 R-5：%s", raw2)
	}
	if !sawAddTransfer {
		t.Errorf("本次应生成加中转站候选：%s", raw2)
	}
	if addTransferR5 {
		t.Errorf("加中转站候选的中转城两边都是 0 夜 ⇒ R-5 不适用，不得报 R-5：%s", raw2)
	}
}

// —— 断言 ① 的反向断言 ——

// TestB3_Guard1b_KnownZeroDurationStaysZero 覆盖守门断言 ① 的**反向**：
// 「已知的 0」必须保持 0，**不得**被改写成 null（也不得整段消失）。
//
// 「未知 ⇒ null」与「已知 0 ⇒ 0」必须可区分（PRD §7.6 / AC-9.7）：
// 若实现把 0 一律当成「未知」写成 null，AC-9.7 的「调顺序不增加总时长」就说不清了。
func TestB3_Guard1b_KnownZeroDurationStaysZero(t *testing.T) {
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		q := guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, nil)
		// 该航段的飞行时长**已知为 0**（不是未知）。
		q.Segments = []price.Segment{{
			FlightNo:    "FAKE200",
			DepAirport:  "PEK",
			ArrAirport:  "HGH",
			DurationMin: guardIntPtr(0),
		}}
		return q, true
	}
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("ok 应为 true：%s", raw)
	}
	quotes := guardList(t, guardData(t, env)["quotes"])
	if len(quotes) != 1 {
		t.Fatalf("应有 1 条报价，实际 %d 条：%s", len(quotes), raw)
	}
	segments := guardList(t, guardObj(t, quotes[0])["segments"])
	if len(segments) != 1 {
		t.Fatalf("应有 1 个航段，实际 %d 个：%s", len(segments), raw)
	}
	value, present := guardObj(t, segments[0])["durationMin"]
	if !present {
		t.Fatalf("segments[].durationMin 字段必须存在：%s", raw)
	}
	if value != float64(0) {
		t.Errorf("已知的 0 必须保持 0（不得改写成 null），实际 %v：%s", value, raw)
	}
}

// —— 断言 ⑦ 的端到端补齐（ErrNoData 分支）——

// TestB3_Guard7c_NoDataIsNotAnErrorEndToEnd 补齐守门断言 ⑦ 的端到端缺口：
// aggregate.go 里 `errors.Is(err, apperr.ErrNoData)` 那条分支此前**零覆盖**。
//
// 三个场景：
//   - 场景 a：渠道返回 ErrNoData ⇒ ok=true + 响应体里没有 errorType +
//     dataEmpty=true + quotes=[]；
//   - 场景 b：**混合渠道** —— 一个渠道返回 ErrNoData（无价）、另一个渠道有报价 ⇒
//     有价那条必须出现在 quotes 里，且不得出现 totalPrice=0 的条目；
//   - 场景 c：**混合日期** —— 窗口里一天有价、一天无价 ⇒ 有价那天必须有价，
//     无价那天是 null（不是 0），整体不得出现 totalPrice=0。
func TestB3_Guard7c_NoDataIsNotAnErrorEndToEnd(t *testing.T) {
	// 场景 a：唯一渠道返回 ErrNoData（渠道正常但确实无价）。
	noData := &guardChannel{id: channelid.FliggyDomestic}
	noData.err = apperr.New(apperr.ErrNoData, apperr.ClassNoData,
		string(channelid.FliggyDomestic), "guard", "桩渠道：确实无价")
	session := newGuardSession(t, noData)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic"},
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Errorf("ErrNoData 时 ok 应为 true（无价不是错误）：%s", raw)
	}
	if _, present := env["errorType"]; present {
		t.Errorf("ErrNoData 时响应体不得出现 errorType：%s", raw)
	}
	data := guardData(t, env)
	if empty, _ := data["dataEmpty"].(bool); !empty {
		t.Errorf("ErrNoData 时 dataEmpty 应为 true：%s", raw)
	}
	if quotes := guardList(t, data["quotes"]); len(quotes) != 0 {
		t.Errorf("ErrNoData 时 quotes 应为空数组：%s", raw)
	}

	// 场景 b：一个渠道无价（ErrNoData）、另一个渠道有报价 ⇒ 有价那条必须出现。
	noData2 := &guardChannel{id: channelid.FliggyDomestic}
	noData2.err = apperr.New(apperr.ErrNoData, apperr.ClassNoData,
		string(channelid.FliggyDomestic), "guard", "桩渠道：确实无价")
	priced := &guardChannel{id: channelid.QunarLowprice}
	priced.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.QunarLowprice, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session2 := newGuardSession(t, noData2, priced)

	raw2, env2 := guardCall(t, session2, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic", "qunar_lowprice"},
	})
	if ok, _ := env2["ok"].(bool); !ok {
		t.Errorf("混合渠道时 ok 应为 true：%s", raw2)
	}
	if _, present := env2["errorType"]; present {
		t.Errorf("混合渠道时响应体不得出现 errorType：%s", raw2)
	}
	quotes2 := guardList(t, guardData(t, env2)["quotes"])
	if len(quotes2) != 1 {
		t.Fatalf("有价那条报价必须出现，实际 %d 条：%s", len(quotes2), raw2)
	}
	if got := guardObj(t, quotes2[0])["channel"]; got != string(channelid.QunarLowprice) {
		t.Errorf("报价应来自有价渠道，实际 %v：%s", got, raw2)
	}
	if strings.Contains(string(raw2), `"totalPrice":0`) {
		t.Errorf("响应体里不得出现 totalPrice=0 的条目：%s", raw2)
	}

	// 场景 c：混合日期 —— 一天有价、一天无价。
	mixed := &guardChannel{id: channelid.FliggyDomestic}
	mixed.pricing = func(dep, arr, date string) (price.Quote, bool) {
		if date == "2026-12-20" {
			return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
		}
		return price.Quote{}, false
	}
	session3 := newGuardSession(t, mixed)

	raw3, env3 := guardCall(t, session3, "search_cheapest_dates", map[string]any{
		"dep": "北京", "arr": "杭州", "startDate": "2026-12-20", "days": 2,
		"channels": []any{"fliggy_domestic"},
	})
	if ok, _ := env3["ok"].(bool); !ok {
		t.Errorf("混合日期时 ok 应为 true：%s", raw3)
	}
	if _, present := env3["errorType"]; present {
		t.Errorf("混合日期时响应体不得出现 errorType：%s", raw3)
	}
	results := guardList(t, guardData(t, env3)["results"])
	if len(results) != 2 {
		t.Fatalf("窗口里两天都要出现在 results 里，实际 %d 天：%s", len(results), raw3)
	}
	pricedDay := guardObj(t, results[0])
	if value, ok := pricedDay["totalPrice"].(float64); !ok || value != 500 {
		t.Errorf("有价那天的 totalPrice 应为 500，实际 %v：%s", pricedDay["totalPrice"], raw3)
	}
	unpricedDay := guardObj(t, results[1])
	value, present := unpricedDay["totalPrice"]
	if !present {
		t.Fatalf("无价那天的 totalPrice 键必须存在（null，不是缺席）：%s", raw3)
	}
	if value != nil {
		t.Errorf("无价那天的 totalPrice 应为 null（不是 0），实际 %v：%s", value, raw3)
	}
	if strings.Contains(string(raw3), `"totalPrice":0`) {
		t.Errorf("响应体里不得出现 totalPrice=0：%s", raw3)
	}
}

// —— 断言 ⑨ 的边界补齐（6 城仍生成改序候选）——

// TestB3_Guard9b_SixCitiesStillGenerateReorder 补齐守门断言 ⑨ 的边界：
// **6 个城市（整条行程的城市序列长度 = 6）仍要生成「调整城市顺序」候选**
// （PRD §4.6 候选生成规则②：cities.length ≤ 6 ⇒ 中间城市 ≤ 4 ⇒ 允许全排列）。
//
// 7 城不生成改序候选（已有用例）；6 城必须生成 —— 两边一起把边界钉住。
//
// 工具层与领域层各有一份「中间城市上限」（工具层 maxPermutationCitiesTool、
// 领域层 suggest.maxPermutationCities），两份不同步 ⇒ 改序航线不会被查 ⇒
// 改序候选凭空消失。本用例正是那道守门位（第四批统一这两个常量）。
func TestB3_Guard9b_SixCitiesStillGenerateReorder(t *testing.T) {
	cities := []string{"北京", "上海", "广州", "深圳", "成都", "重庆"}
	dates := []string{
		"2026-12-20", "2026-12-22", "2026-12-24",
		"2026-12-26", "2026-12-28",
	}

	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "suggest_itinerary_variants", map[string]any{
		"trip": map[string]any{
			"cities": cities,
			"dates":  dates,
		},
		"maxCandidates": 50,
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("6 个城市时 ok 应为 true：%s", raw)
	}
	if got, _ := env["errorType"].(string); got == "InvalidArgument" {
		t.Fatalf("6 个城市不得报 invalid_input：%s", raw)
	}

	origins := map[string]int{}
	for _, opt := range guardList(t, guardData(t, env)["options"]) {
		origins[guardObj(t, opt)["origin"].(string)]++
	}
	if origins["reorder"] == 0 {
		t.Errorf("6 个城市仍应生成改序候选（中间城市 4 个 ≤ 上限 4）：%s", raw)
	}
}
