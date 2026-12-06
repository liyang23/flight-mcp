package mcpserver_test

// 本文件是**外部包络层守门用例**（测试侧自写，PRD v1.9 §4.0 / §4.1 / §4.3）。
//
// 与研发自己那份 batch3_failure_test.go 的分工：研发那份断的是「实现自己声明的行为」，
// 本文件断的是**对外契约本身**（PRD 逐字）——两边独立，实现方改坏时至少有一边会红。
//
// 六组断言（全部断**原始 JSON / 字节级**，不是 Go 结构体）：
//
//	① 顶层包络键集（PRD §4.0）：成功态 = {ok, data}；整体级失败态 =
//	   {ok, error, errorType, data}；参数非法态 = {ok, error, errorType}
//	   （**data 整体缺席**）。
//	② 失败体的 data **只装 coverage 一个键**；coverage 的四个渠道集合必须存在且
//	   都是数组（空时是 []，不许 null、不许缺字段）（PRD §4.0）。
//	③ 成功但无报价：**键都在、值诚实**（C43）—— quotes=[]、cheapest/cheapestAny=null、
//	   priceRange={min:0,max:0,spread:0}、dataEmpty=true；search_flight_details 同口径
//   （minPrice/maxPrice=null、count=0）（PRD v1.9 澄清③）。
//	④ coverage 的三条不变式在**对外 JSON** 上成立（PRD §4.1）：① queried ==
//	   succeeded ⊎ failed（并集相等、两两互斥）② skipped ∩ queried == ∅
//	   ③ AllChannelsUnavailable ⟺（queried 非空且 succeeded 为空）。
//	⑤ 对外 errorType 必须在 PRD §4.0 的 16 个枚举值之内（枚举外即失败）。
//	⑥ 非聚合层工具（search_airports）的失败体**不带 data**（PRD v1.9 澄清④）。
//
// 铁律：不触网、不读真实凭证、不用随机源；桩渠道 + 假值。

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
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

// envgChannel 是外部包络层守门用的桩渠道：只实现接口，不触网。
type envgChannel struct {
	id       channelid.ID
	err      error // 非 nil ⇒ Query 失败（渠道级失败）
	quotes   []price.Quote
	placeErr error // 非 nil ⇒ Places 失败（地点解析渠道失败）
	places   []geo.Airport
}

// ID 实现 channel.Adapter。
func (c *envgChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier。
func (c *envgChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	if c.err != nil {
		return price.QueryResult{}, c.err
	}
	return price.QueryResult{Quotes: c.quotes}, nil
}

// Places 实现 channel.PlaceQuerier。
func (c *envgChannel) Places(ctx context.Context, keyword string) ([]geo.Airport, error) {
	if c.placeErr != nil {
		return nil, c.placeErr
	}
	return c.places, nil
}

// envgQuote 造一条假报价：渠道口径由 price.Stamp 盖上，其余全是假值。
func envgQuote(t *testing.T, id channelid.ID, date string, totalCents int64) price.Quote {
	t.Helper()
	q, err := price.Stamp(price.Quote{
		TotalCents: totalCents,
		FareCents:  totalCents,
		Currency:   price.CurrencyCNY,
		Passenger:  price.Passenger{Adult: 1},
		Date:       date,
		Segments:   []price.Segment{},
		Route:      price.Route{DepCity: "北京", ArrCity: "杭州"},
	}, id)
	if err != nil {
		t.Fatalf("构造假报价失败：%v", err)
	}
	return q
}

// envgFailingChannel 造一个「渠道级失败」的桩渠道。
func envgFailingChannel(id channelid.ID) *envgChannel {
	return &envgChannel{
		id: id,
		err: apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(id), "envelope_guard", "桩渠道故意失败"),
	}
}

// —— 会话与调用辅助 ——

// envgSession 用给定的桩渠道起一个 MCP 会话（不发起任何上游请求）。
func envgSession(t *testing.T, chans ...*envgChannel) *mcp.ClientSession {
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

	client := mcp.NewClient(&mcp.Implementation{Name: "flight-mcp-envelope-guard", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("连接客户端失败：%v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

// envgCall 调用一个工具，返回**原始 JSON 字节**与解析后的通用结构。
func envgCall(t *testing.T, session *mcp.ClientSession, tool string, args map[string]any) ([]byte, map[string]any) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      tool,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("调用 %s 失败：%v", tool, err)
	}
	if result.IsError {
		t.Fatalf("调用 %s 报了协议级错误：%v", tool, result.Content)
	}
	raw := envgRawJSON(t, result)
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("解析 %s 的返回体失败：%v", tool, err)
	}
	return raw, env
}

// envgRawJSON 取原始 JSON 字节（线上格式）：优先取 TextContent 块里的那份
// （SDK 把出参 JSON 原样放进 TextContent），没有才退回结构化内容再序列化。
func envgRawJSON(t *testing.T, result *mcp.CallToolResult) []byte {
	t.Helper()
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			return []byte(tc.Text)
		}
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化返回体失败：%v", err)
	}
	return raw
}

// —— 断言辅助 ——

// envgKeys 返回对象的顶层键（排序后）。
func envgKeys(obj map[string]any) []string {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// envgAssertKeys 断言对象的顶层键集合**不多不少**恰为 want（排序后逐字比对）。
func envgAssertKeys(t *testing.T, label string, obj map[string]any, want ...string) {
	t.Helper()
	got := envgKeys(obj)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s 的键集不对：期望 [%s]，实际 [%s]", label, strings.Join(want, ","), strings.Join(got, ","))
	}
}

// envgObj 把任意值当成对象取。
func envgObj(t *testing.T, v any) map[string]any {
	t.Helper()
	obj, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("期望对象，实际 %T（%v）", v, v)
	}
	return obj
}

// envgList 把任意值当成数组取。
func envgList(t *testing.T, v any) []any {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("期望数组，实际 %T（%v）", v, v)
	}
	return list
}

// envgStringList 取一个字符串数组（键必须存在、值必须是数组）。
func envgStringList(t *testing.T, obj map[string]any, key string) []string {
	t.Helper()
	raw, present := obj[key]
	if !present {
		t.Fatalf("%s 缺失（必须存在，空时是 []）", key)
	}
	out := []string{}
	for _, item := range envgList(t, raw) {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("%s 的元素必须是字符串，实际 %T", key, item)
		}
		out = append(out, s)
	}
	return out
}

// envgObjectList 取一个对象数组（键必须存在、值必须是数组）。
func envgObjectList(t *testing.T, obj map[string]any, key string) []map[string]any {
	t.Helper()
	raw, present := obj[key]
	if !present {
		t.Fatalf("%s 缺失（必须存在，空时是 []）", key)
	}
	out := []map[string]any{}
	for _, item := range envgList(t, raw) {
		out = append(out, envgObj(t, item))
	}
	return out
}

// envgField 取对象里的字符串字段。
func envgField(t *testing.T, obj map[string]any, key string) string {
	t.Helper()
	raw, present := obj[key]
	if !present {
		t.Fatalf("%s 缺失", key)
	}
	s, ok := raw.(string)
	if !ok {
		t.Fatalf("%s 必须是字符串，实际 %T", key, raw)
	}
	return s
}

// envgData 取返回体里的 data（失败时它可能整体缺席）。
func envgData(t *testing.T, env map[string]any) map[string]any {
	t.Helper()
	raw, present := env["data"]
	if !present {
		t.Fatalf("返回体里没有 data 键：%v", env)
	}
	return envgObj(t, raw)
}

// envgAssertCoverageInvariants 断言 coverage 的前两条不变式在**对外 JSON** 上成立
// （PRD §4.1；internal/coverage 断的是领域层，这里断的是它落到线上的样子）。
func envgAssertCoverageInvariants(t *testing.T, label string, cov map[string]any) {
	t.Helper()
	queried := envgStringList(t, cov, "channelsQueried")
	succeeded := envgStringList(t, cov, "channelsSucceeded")
	skipped := envgObjectList(t, cov, "channelsSkipped")
	failed := envgObjectList(t, cov, "channelsFailed")

	queriedSet := map[string]bool{}
	for _, c := range queried {
		if queriedSet[c] {
			t.Errorf("%s：channelsQueried 里渠道 %s 重复", label, c)
		}
		queriedSet[c] = true
	}

	// 不变式一：channelsQueried == channelsSucceeded ⊎ channelsFailed（并集相等、两两互斥）。
	union := map[string]bool{}
	for _, c := range succeeded {
		union[c] = true
	}
	for _, f := range failed {
		ch := envgField(t, f, "channel")
		if union[ch] {
			t.Errorf("%s：渠道 %s 同时出现在 channelsSucceeded 与 channelsFailed（两个集合必须互斥）", label, ch)
		}
		union[ch] = true
	}
	if len(union) != len(queriedSet) {
		t.Errorf("%s：不变式一被破坏：channelsQueried（%v）与 channelsSucceeded ⊎ channelsFailed（%v）不相等",
			label, queried, envgSortedKeys(union))
		return
	}
	for ch := range union {
		if !queriedSet[ch] {
			t.Errorf("%s：不变式一被破坏：渠道 %s 在成功/失败集合里但不在 channelsQueried 里", label, ch)
		}
	}

	// 不变式二：channelsSkipped ∩ channelsQueried == ∅。
	for _, s := range skipped {
		ch := envgField(t, s, "channel")
		if queriedSet[ch] {
			t.Errorf("%s：不变式二被破坏：渠道 %s 同时出现在 channelsSkipped 与 channelsQueried", label, ch)
		}
	}
}

// envgSortedKeys 返回集合的键（排序后）。
func envgSortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// —— 断言 ①：顶层包络键集 ——

// TestEnvG_01_TopLevelEnvelopeKeySets 覆盖断言 ①（PRD §4.0）：
// 成功态顶层只有 ok 与 data；整体级失败态是 ok + error + errorType + data；
// 参数非法态是 ok + error + errorType（**data 整体缺席**）。
func TestEnvG_01_TopLevelEnvelopeKeySets(t *testing.T) {
	// —— 成功态 ——
	okCh := &envgChannel{id: channelid.FliggyDomestic}
	okCh.quotes = []price.Quote{envgQuote(t, channelid.FliggyDomestic, "2026-12-20", 50000)}
	raw, env := envgCall(t, envgSession(t, okCh), "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic"},
	})
	envgAssertKeys(t, "成功态顶层", env, "data", "ok")
	if v, _ := env["ok"].(bool); !v {
		t.Errorf("成功态 ok 必须是 true：%s", raw)
	}

	// —— 整体级失败态（全部渠道失败）——
	failCh := envgFailingChannel(channelid.FliggyDomestic)
	raw, env = envgCall(t, envgSession(t, failCh), "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic"},
	})
	envgAssertKeys(t, "整体级失败态顶层", env, "data", "error", "errorType", "ok")
	if v, _ := env["ok"].(bool); v {
		t.Errorf("整体级失败态 ok 必须是 false：%s", raw)
	}
	if envgField(t, env, "errorType") != "AllChannelsUnavailable" {
		t.Errorf("整体级失败态 errorType 必须是 AllChannelsUnavailable：%s", raw)
	}
	if envgField(t, env, "error") == "" {
		t.Errorf("整体级失败态 error 不得为空：%s", raw)
	}

	// —— 参数非法态（date 格式错）——
	raw, env = envgCall(t, envgSession(t, okCh), "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026/12/20",
		"channels": []any{"fliggy_domestic"},
	})
	envgAssertKeys(t, "参数非法态顶层", env, "error", "errorType", "ok")
	if envgField(t, env, "errorType") != "InvalidArgument" {
		t.Errorf("参数非法态 errorType 必须是 InvalidArgument：%s", raw)
	}
	if _, present := env["data"]; present {
		t.Errorf("参数非法态不得带 data 键（PRD §4.0）：%s", raw)
	}
}

// —— 断言 ②：失败体只装 coverage ——

// TestEnvG_02_FailureBodyHasOnlyCoverage 覆盖断言 ②（PRD §4.0）：
// 五个聚合层工具的失败体里，data **只装 coverage 一个键**；coverage 的四个渠道集合
// 必须存在且都是数组（空时是 []，不许 null、不许缺字段）。
func TestEnvG_02_FailureBodyHasOnlyCoverage(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
	}{
		{
			tool: "search_flights_multi_source",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "date": "2026-12-20",
				"channels": []any{"fliggy_domestic"},
			},
		},
		{
			tool: "search_flight_details",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "date": "2026-12-20",
				"channel": "fliggy_domestic",
			},
		},
		{
			tool: "search_cheapest_dates",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "startDate": "2026-12-20", "days": 2,
				"channels": []any{"fliggy_domestic"},
			},
		},
		{
			tool: "compare_itinerary_options",
			args: map[string]any{
				"options": []any{
					map[string]any{
						"label": "A",
						"legs":  []any{map[string]any{"dep": "北京", "arr": "杭州", "date": "2026-12-20"}},
					},
				},
				"baselineLabel": "A",
				"channels":      []any{"fliggy_domestic"},
			},
		},
		{
			tool: "suggest_itinerary_variants",
			args: map[string]any{
				"trip": map[string]any{
					"cities": []any{"北京", "杭州"},
					"dates":  []any{"2026-12-20"},
				},
				"channels": []any{"fliggy_domestic"},
			},
		},
	}

	for _, c := range cases {
		session := envgSession(t, envgFailingChannel(channelid.FliggyDomestic))
		raw, env := envgCall(t, session, c.tool, c.args)
		if v, _ := env["ok"].(bool); v {
			t.Errorf("%s：整体级失败时 ok 必须是 false：%s", c.tool, raw)
		}
		data := envgData(t, env)
		envgAssertKeys(t, c.tool+" 失败体的 data", data, "coverage")
		cov := envgObj(t, data["coverage"])
		for _, key := range []string{"channelsQueried", "channelsSucceeded", "channelsSkipped", "channelsFailed"} {
			rawValue, present := cov[key]
			if !present {
				t.Errorf("%s：coverage.%s 必须存在（空时是 []）：%s", c.tool, key, raw)
				continue
			}
			if _, isArray := rawValue.([]any); !isArray {
				t.Errorf("%s：coverage.%s 必须是数组（不是 null），实际 %v：%s", c.tool, key, rawValue, raw)
			}
		}
	}
}

// —— 断言 ③：成功但无报价，键都在、值诚实 ——

// TestEnvG_03_SuccessNoDataKeepsKeysHonest 覆盖断言 ③（C43 / PRD v1.9 澄清③）：
// 成功但无报价时，键都在、值诚实 ——
//
//   - search_flights_multi_source：quotes=[]、cheapest=null、cheapestAny=null、
//     priceRange={"min":0,"max":0,"spread":0}、dataEmpty=true；
//   - search_flight_details：quotes=[]、count=0、minPrice=null、maxPrice=null。
//
// 再断一条自洽性：**cheapest 的存在性必须与报价的 comparable 标志一致**
// （PRD §3.2：cheapest 只在可比集里选；可比集为空则 null；cheapestAny 是列表最低）。
func TestEnvG_03_SuccessNoDataKeepsKeysHonest(t *testing.T) {
	// —— 多源比价：成功但无报价 ——
	emptyCh := &envgChannel{id: channelid.FliggyDomestic}
	raw, env := envgCall(t, envgSession(t, emptyCh), "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic"},
	})
	data := envgData(t, env)
	envgAssertKeys(t, "多源比价成功态 data", data,
		"cheapest", "cheapestAny", "coverage", "dataEmpty", "notes", "priceRange", "query", "quotes")
	if got := envgList(t, data["quotes"]); len(got) != 0 {
		t.Errorf("成功但无报价时 quotes 必须是空数组，实际 %d 条：%s", len(got), raw)
	}
	if data["cheapest"] != nil {
		t.Errorf("成功但无报价时 cheapest 必须是 null（键在位）：%s", raw)
	}
	if data["cheapestAny"] != nil {
		t.Errorf("成功但无报价时 cheapestAny 必须是 null（键在位）：%s", raw)
	}
	if v, _ := data["dataEmpty"].(bool); !v {
		t.Errorf("成功但无报价时 dataEmpty 必须是 true：%s", raw)
	}
	priceRange := envgObj(t, data["priceRange"])
	envgAssertKeys(t, "priceRange", priceRange, "max", "min", "spread")
	for _, key := range []string{"min", "max", "spread"} {
		if v, _ := priceRange[key].(float64); v != 0 {
			t.Errorf("成功但无报价时 priceRange.%s 必须是 0（零值区间，不是 null）：%s", key, raw)
		}
	}

	// —— 明细查询：成功但无报价 ——
	raw, env = envgCall(t, envgSession(t, emptyCh), "search_flight_details", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channel": "fliggy_domestic",
	})
	data = envgData(t, env)
	envgAssertKeys(t, "明细查询成功态 data", data, "count", "coverage", "maxPrice", "minPrice", "quotes")
	if got := envgList(t, data["quotes"]); len(got) != 0 {
		t.Errorf("成功但无报价时 quotes 必须是空数组，实际 %d 条：%s", len(got), raw)
	}
	if v, _ := data["count"].(float64); v != 0 {
		t.Errorf("成功但无报价时 count 必须是 0：%s", raw)
	}
	if data["minPrice"] != nil {
		t.Errorf("成功但无报价时 minPrice 必须是 null（键在位）：%s", raw)
	}
	if data["maxPrice"] != nil {
		t.Errorf("成功但无报价时 maxPrice 必须是 null（键在位）：%s", raw)
	}

	// —— 多源比价：成功且有一条报价（键齐全 + cheapest 与 comparable 自洽）——
	priceCh := &envgChannel{id: channelid.FliggyDomestic}
	priceCh.quotes = []price.Quote{envgQuote(t, channelid.FliggyDomestic, "2026-12-20", 50000)}
	raw, env = envgCall(t, envgSession(t, priceCh), "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic"},
	})
	data = envgData(t, env)
	quotes := envgList(t, data["quotes"])
	if len(quotes) != 1 {
		t.Fatalf("成功且有报价时 quotes 必须有一条，实际 %d 条：%s", len(quotes), raw)
	}
	if v, _ := data["dataEmpty"].(bool); v {
		t.Errorf("有报价时 dataEmpty 必须是 false：%s", raw)
	}
	quote := envgObj(t, quotes[0])
	comparable, _ := quote["comparable"].(bool)
	if comparable && data["cheapest"] == nil {
		t.Errorf("报价可比时 cheapest 不得为 null（PRD §3.2）：%s", raw)
	}
	if !comparable && data["cheapest"] != nil {
		t.Errorf("报价不可比时 cheapest 必须是 null（可比集为空）：%s", raw)
	}
	if data["cheapestAny"] == nil {
		t.Errorf("有报价时 cheapestAny 不得为 null（列表最低，任何 kind 都算）：%s", raw)
	}
	priceRange = envgObj(t, data["priceRange"])
	total, _ := quote["totalPrice"].(float64)
	for _, key := range []string{"min", "max"} {
		if v, _ := priceRange[key].(float64); v != total {
			t.Errorf("priceRange.%s = %v，与唯一一条报价的 totalPrice = %v 不一致：%s", key, v, total, raw)
		}
	}
}

// —— 断言 ④：coverage 三条不变式 ——

// TestEnvG_04_CoverageInvariantsHoldInEnvelope 覆盖断言 ④（PRD §4.1）：
// 三条不变式在**对外 JSON** 上成立：① queried == succeeded ⊎ failed（并集相等、
// 两两互斥）② skipped ∩ queried == ∅ ③ AllChannelsUnavailable ⟺（queried 非空且
// succeeded 为空）。
func TestEnvG_04_CoverageInvariantsHoldInEnvelope(t *testing.T) {
	// —— 场景一：部分失败（一个成功、一个失败）——
	okCh := &envgChannel{id: channelid.FliggyDomestic}
	failCh := envgFailingChannel(channelid.QunarLowprice)
	raw, env := envgCall(t, envgSession(t, okCh, failCh), "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic", "qunar_lowprice"},
	})
	if v, _ := env["ok"].(bool); !v {
		t.Fatalf("部分渠道失败时整体 ok 仍应是 true（PRD §4.0）：%s", raw)
	}
	data := envgData(t, env)
	cov := envgObj(t, data["coverage"])
	envgAssertCoverageInvariants(t, "部分失败", cov)
	queried := envgStringList(t, cov, "channelsQueried")
	succeeded := envgStringList(t, cov, "channelsSucceeded")
	failed := envgObjectList(t, cov, "channelsFailed")
	if len(queried) != 2 || len(succeeded) != 1 || len(failed) != 1 {
		t.Errorf("部分失败场景的集合规模不对：queried=%v succeeded=%v failed=%v：%s",
			queried, succeeded, failed, raw)
	}
	if envgField(t, failed[0], "channel") != string(channelid.QunarLowprice) {
		t.Errorf("失败集合里必须是 qunar_lowprice：%s", raw)
	}
	if envgField(t, failed[0], "errorType") != "ChannelUnavailable" {
		t.Errorf("失败渠道的 errorType 必须是 ChannelUnavailable：%s", raw)
	}

	// —— 场景二：全部失败（不变式三：AllChannelsUnavailable ⟺ queried 非空且 succeeded 为空）——
	raw, env = envgCall(t, envgSession(t, envgFailingChannel(channelid.FliggyDomestic)),
		"search_flights_multi_source", map[string]any{
			"dep": "北京", "arr": "杭州", "date": "2026-12-20",
			"channels": []any{"fliggy_domestic"},
		})
	data = envgData(t, env)
	cov = envgObj(t, data["coverage"])
	envgAssertCoverageInvariants(t, "全部失败", cov)
	queried = envgStringList(t, cov, "channelsQueried")
	succeeded = envgStringList(t, cov, "channelsSucceeded")
	unavailable := envgField(t, env, "errorType") == "AllChannelsUnavailable"
	expectUnavailable := len(queried) > 0 && len(succeeded) == 0
	if unavailable != expectUnavailable {
		t.Errorf("不变式三被破坏：errorType=AllChannelsUnavailable 应为 %v（queried=%v succeeded=%v）：%s",
			expectUnavailable, queried, succeeded, raw)
	}
	if len(queried) != 1 {
		t.Errorf("全部失败时 channelsQueried 必须列出尝试过的渠道：%s", raw)
	}
}

// —— 断言 ⑤：errorType 白名单 ——

// envgPRDErrorTypes 是 PRD §4.0 的 errorType 枚举（全服务统一，16 个值，逐字抄）。
var envgPRDErrorTypes = []string{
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

// TestEnvG_05_ErrorTypeIsInPRDWhitelist 覆盖断言 ⑤：
// 对外 errorType 必须在 PRD §4.0 的枚举之内（枚举外即失败）。
func TestEnvG_05_ErrorTypeIsInPRDWhitelist(t *testing.T) {
	whitelist := map[string]bool{}
	for _, v := range envgPRDErrorTypes {
		whitelist[v] = true
	}

	cases := []struct {
		label string
		tool  string
		args  map[string]any
		chans []*envgChannel
	}{
		{
			label: "参数非法",
			tool:  "search_flights_multi_source",
			args:  map[string]any{"dep": "", "arr": "杭州", "date": "2026-12-20"},
			chans: []*envgChannel{{id: channelid.FliggyDomestic}},
		},
		{
			label: "全部渠道失败",
			tool:  "search_flights_multi_source",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "date": "2026-12-20",
				"channels": []any{"fliggy_domestic"},
			},
			chans: []*envgChannel{envgFailingChannel(channelid.FliggyDomestic)},
		},
		{
			label: "地点解析渠道全部失败",
			tool:  "search_airports",
			args:  map[string]any{"keyword": "北京"},
			chans: []*envgChannel{envgPlaceFailingChannel(channelid.FliggyDomestic)},
		},
	}

	for _, c := range cases {
		raw, env := envgCall(t, envgSession(t, c.chans...), c.tool, c.args)
		if v, _ := env["ok"].(bool); v {
			t.Errorf("%s：应是失败态（ok=false）：%s", c.label, raw)
			continue
		}
		errorType := envgField(t, env, "errorType")
		if !whitelist[errorType] {
			t.Errorf("%s：errorType=%q 不在 PRD §4.0 的枚举之内：%s", c.label, errorType, raw)
		}
	}
}

// envgPlaceFailingChannel 造一个「地点解析失败」的桩渠道。
func envgPlaceFailingChannel(id channelid.ID) *envgChannel {
	return &envgChannel{
		id: id,
		placeErr: apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(id), "envelope_guard", "桩渠道的地点解析故意失败"),
	}
}

// —— 断言 ⑥：非聚合层工具的失败体不带 data ——

// TestEnvG_06_NonAggregateToolFailureHasNoData 覆盖断言 ⑥（PRD v1.9 澄清④）：
// search_airports 不产出渠道级事实 ⇒ 它的失败体**不带 data**（与 InvalidArgument 同形）。
func TestEnvG_06_NonAggregateToolFailureHasNoData(t *testing.T) {
	session := envgSession(t, envgPlaceFailingChannel(channelid.FliggyDomestic))
	raw, env := envgCall(t, session, "search_airports", map[string]any{"keyword": "北京"})
	envgAssertKeys(t, "search_airports 失败态顶层", env, "error", "errorType", "ok")
	if _, present := env["data"]; present {
		t.Errorf("search_airports 的失败体不得带 data（PRD v1.9 澄清④）：%s", raw)
	}
	if envgField(t, env, "errorType") != "AllChannelsUnavailable" {
		t.Errorf("search_airports 全部解析失败时 errorType 必须是 AllChannelsUnavailable：%s", raw)
	}
}
