package mcpserver_test

// 本文件是第三批「失败包络」与「成功态键齐全」的守门用例（PRD v1.9 §4.0）。
//
// 三条字节级断言（协调者 2026-12-06 邮件 msg_8e2f06309127）：
//
//	① 整体超时 ⇒ ok=false + errorType=Timeout + data 只有 coverage 一个键 +
//	   coverage 四集合都是数组 + 不重试
//	   —— 在 batch3_timeout_test.go（要驱动工具级的 15 秒墙钟预算，故放包内）；
//	② 全部渠道失败 ⇒ ok=false + errorType=AllChannelsUnavailable +
//	   data.coverage.channelsQueried 与 channelsFailed **都列出全部尝试渠道** +
//	   channelsSucceeded / channelsSkipped 为 [] + data 仍只有 coverage；
//	③ 成功时顶层键齐全（表驱动逐个比对：不多不少）。
//
// 另加两条对外响应体验断言（协调者 2026-12-06 邮件 msg_64b71e24e87b）：
//   - 成功态 `"quotes": []` 出现（不是缺席）；
//   - 成功态 `cheapest` 为 null（是 null，不是缺席）；
//   - 失败态 `quotes` 键整个缺席（由上面的失败体用例一并覆盖）。
//
// 铁律：不触网、不读真实凭证、不用随机源；桩渠道 + 假值。

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/config"
	"flight-mcp/internal/geo"
	"flight-mcp/internal/mcpserver"
	"flight-mcp/internal/price"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// —— 断言 ②：全部渠道失败 ——

// TestB3_FailAllChannelsUnavailableEnvelope 覆盖断言 ②：
// 全部尝试的渠道都失败 ⇒ ok=false + errorType=AllChannelsUnavailable；
// data 里只有 coverage 一个键；coverage 的 channelsQueried 与 channelsFailed
// **都列出全部尝试渠道**；channelsSucceeded / channelsSkipped 是空数组。
func TestB3_FailAllChannelsUnavailableEnvelope(t *testing.T) {
	// 三个 A 类（免凭证）渠道全部失败。显式指定 channels ⇒ 没有被跳过的渠道，
	// channelsSkipped 必须是空数组（而不是「有跳过项」）。
	ids := []channelid.ID{channelid.QunarLowprice, channelid.FliggyDomestic, channelid.FliggyIntlCalendar}
	failing := []*guardChannel{}
	for _, id := range ids {
		ch := &guardChannel{id: id}
		ch.err = apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(id), "guard", "桩渠道故意失败")
		failing = append(failing, ch)
	}
	session := newGuardSession(t, failing...)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"qunar_lowprice", "fliggy_domestic", "fliggy_intl_calendar"},
	})

	if ok, _ := env["ok"].(bool); ok {
		t.Errorf("全部渠道失败时 ok 应为 false：%s", raw)
	}
	if got, _ := env["errorType"].(string); got != "AllChannelsUnavailable" {
		t.Errorf("errorType = %q，期望 AllChannelsUnavailable：%s", got, raw)
	}

	data := guardData(t, env)
	if len(data) != 1 {
		t.Errorf("失败体的 data 只应有 coverage 一个键，实际 %d 个：%s", len(data), raw)
	}
	cov := guardObj(t, data["coverage"])

	queried := guardStrings(t, cov["channelsQueried"])
	sort.Strings(queried)
	want := []string{
		string(channelid.FliggyDomestic),
		string(channelid.FliggyIntlCalendar),
		string(channelid.QunarLowprice),
	}
	if !reflect.DeepEqual(queried, want) {
		t.Errorf("channelsQueried = %v，期望列出全部尝试渠道 %v：%s", queried, want, raw)
	}

	failed := []string{}
	for _, item := range guardList(t, cov["channelsFailed"]) {
		failed = append(failed, guardObj(t, item)["channel"].(string))
	}
	sort.Strings(failed)
	if !reflect.DeepEqual(failed, want) {
		t.Errorf("channelsFailed = %v，期望列出全部尝试渠道 %v：%s", failed, want, raw)
	}

	if got := guardList(t, cov["channelsSucceeded"]); len(got) != 0 {
		t.Errorf("channelsSucceeded 应为空数组，实际 %v：%s", got, raw)
	}
	if got := guardList(t, cov["channelsSkipped"]); len(got) != 0 {
		t.Errorf("channelsSkipped 应为空数组，实际 %v：%s", got, raw)
	}
}

// TestB3_FailDataHasOnlyCoverage 覆盖「整体级失败时失败体只装 coverage」：
// 五个会走聚合层的工具在整体失败时，data 的顶层**只有 coverage 一个键**，
// 且 coverage 的四个集合都是数组（空时是 []，不是 null）。
func TestB3_FailDataHasOnlyCoverage(t *testing.T) {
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
		ch := &guardChannel{id: channelid.FliggyDomestic}
		ch.err = apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(channelid.FliggyDomestic), "guard", "桩渠道故意失败")
		session := newGuardSession(t, ch)

		raw, env := guardCall(t, session, c.tool, c.args)
		if ok, _ := env["ok"].(bool); ok {
			t.Errorf("%s：整体失败时 ok 应为 false：%s", c.tool, raw)
		}
		data := guardData(t, env)
		if len(data) != 1 {
			t.Errorf("%s：失败体的 data 只应有 coverage 一个键，实际 %d 个：%s", c.tool, len(data), raw)
			continue
		}
		if _, present := data["coverage"]; !present {
			t.Errorf("%s：失败体的 data 必须装 coverage：%s", c.tool, raw)
			continue
		}
		cov := guardObj(t, data["coverage"])
		for _, key := range []string{"channelsQueried", "channelsSucceeded", "channelsSkipped", "channelsFailed"} {
			value, present := cov[key]
			if !present {
				t.Errorf("%s：coverage.%s 必须存在（空时是 []）：%s", c.tool, key, raw)
				continue
			}
			if _, isArray := value.([]any); !isArray {
				t.Errorf("%s：coverage.%s 必须是数组（不是 null），实际 %v：%s", c.tool, key, value, raw)
			}
		}
	}
}

// —— 断言 ③：成功态顶层键齐全 ——

// TestB3_SuccessTopLevelKeys 覆盖断言 ③：
// 成功时每个工具 data 的顶层键**不多不少**逐字对上（表驱动）。
//
// reauth_channel 首批没有成功路径（恒返回 ok=false + errorType=Internal），
// 所以它的键集用**结构体的 json tag** 断言（唯一可观察的等价物）。
func TestB3_SuccessTopLevelKeys(t *testing.T) {
	// 桩渠道：能取价（每天一条 500 元的报价），也能解析地点。
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	ch.places = []geo.Airport{{
		Code: "BJS", Name: "北京", PlaceType: geo.PlaceCity, City: "北京",
	}}
	session := newGuardSession(t, ch)

	cases := []struct {
		tool string
		args map[string]any
		want []string
	}{
		{
			tool: "search_flights_multi_source",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "date": "2026-12-20",
				"channels": []any{"fliggy_domestic"},
			},
			want: []string{"query", "quotes", "cheapest", "cheapestAny", "priceRange", "coverage", "notes", "dataEmpty"},
		},
		{
			tool: "search_flight_details",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "date": "2026-12-20",
				"channel": "fliggy_domestic",
			},
			want: []string{"quotes", "count", "minPrice", "maxPrice", "coverage"},
		},
		{
			tool: "search_airports",
			args: map[string]any{
				"keyword": "北京",
			},
			want: []string{"keyword", "primary", "airports", "aliases"},
		},
		{
			tool: "search_cheapest_dates",
			args: map[string]any{
				"dep": "北京", "arr": "杭州", "startDate": "2026-12-20", "days": 2,
				"channels": []any{"fliggy_domestic"},
			},
			want: []string{"startDate", "days", "results", "minPrice", "cheapestDate",
				"secondCheapestDate", "deltaVsStartDate", "coveredCount", "totalCount", "coverage", "dataEmpty"},
		},
		{
			tool: "compare_itinerary_options",
			args: map[string]any{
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
				"channels":      []any{"fliggy_domestic"},
			},
			want: []string{"baselineLabel", "options", "recommendation", "notes"},
		},
		{
			tool: "suggest_itinerary_variants",
			args: map[string]any{
				"trip": map[string]any{
					"cities": []any{"北京", "杭州", "广州"},
					"dates":  []any{"2026-12-20", "2026-12-22"},
				},
				"channels": []any{"fliggy_domestic"},
			},
			want: []string{"options", "recommendation", "notes"},
		},
		{
			tool: "check_channel_health",
			args: map[string]any{},
			want: []string{"channels", "supportedChannels", "deferredChannels"},
		},
	}

	for _, c := range cases {
		raw, env := guardCall(t, session, c.tool, c.args)
		if ok, _ := env["ok"].(bool); !ok {
			t.Fatalf("%s：成功路径的 ok 应为 true：%s", c.tool, raw)
		}
		got := sortedKeys(guardData(t, env))
		want := sortedKeysOf(c.want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s：data 的顶层键 = %v，期望 %v：%s", c.tool, got, want, raw)
		}
	}

	// reauth_channel：首批没有成功路径（恒 ok=false + errorType=Internal），
	// 键集改用结构体的 json tag 断言。
	got := sortedKeysOf(jsonTagsOf(reflect.TypeOf(mcpserver.ReauthData{})))
	want := sortedKeysOf([]string{"channel", "credentialPresent", "credentialFingerprint", "credentialExpiresAt", "loggedInAt"})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reauth_channel 的出参键 = %v，期望 %v", got, want)
	}
}

// TestB3_SuccessNoDataKeepsEmptyArrayAndNull 覆盖「成功态的『未知』与『空集合』
// 仍是明确的值」（协调者 2026-12-06 邮件 msg_64b71e24e87b + 李阳 2026-12-06 裁定）：
//
//   - quotes 是**空数组**（键出现，值是 []），不是缺席；
//   - cheapest / cheapestAny 是 **null**（键出现，值是 null），不是缺席；
//   - priceRange 是**零值区间**（键出现，对象，min/max/spread 都是 0），不是 null；
//   - dataEmpty 是 true。
//
// priceRange 里那个 0 的含义是**「本次没有报价」，不是「最低 0 元」**——它由
// quotes=[] 与 dataEmpty=true 共同消歧（李阳 2026-12-06 裁定，见台账 §6.9）。
//
// priceRange 保持**值类型 struct**（不是可空指针）：改成指针就是对外契约变更，
// 需要 PRD 升版本，本批不做（见 internal/mcpserver/types.go 的 PriceRange）。
func TestB3_SuccessNoDataKeepsEmptyArrayAndNull(t *testing.T) {
	// 渠道正常但确实无价（无报价）。
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) { return price.Quote{}, false }
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic"},
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("无价时 ok 应为 true：%s", raw)
	}
	data := guardData(t, env)

	value, present := data["quotes"]
	if !present {
		t.Fatalf("成功态的 quotes 键必须出现（空数组，不是缺席）：%s", raw)
	}
	if quotes := guardList(t, value); len(quotes) != 0 {
		t.Errorf("成功态的 quotes 应为空数组，实际 %v：%s", quotes, raw)
	}
	if !strings.Contains(string(raw), `"quotes":[]`) {
		t.Errorf("成功态必须序列化出 \"quotes\":[]，实际 %s", raw)
	}

	for _, key := range []string{"cheapest", "cheapestAny"} {
		value, present := data[key]
		if !present {
			t.Errorf("成功态的 %s 键必须出现（null，不是缺席）：%s", key, raw)
			continue
		}
		if value != nil {
			t.Errorf("成功态的 %s 应为 null，实际 %v：%s", key, value, raw)
		}
	}

	// priceRange：键必须在位、是对象（不是 null）、min/max/spread 都是 0。
	rangeValue, present := data["priceRange"]
	if !present {
		t.Fatalf("成功态的 priceRange 键必须出现（零值区间，不是缺席）：%s", raw)
	}
	rangeObj, isObject := rangeValue.(map[string]any)
	if !isObject {
		t.Fatalf("成功态的 priceRange 必须是对象（不是 null），实际 %T：%s", rangeValue, raw)
	}
	for _, key := range []string{"min", "max", "spread"} {
		number, present := rangeObj[key]
		if !present {
			t.Errorf("priceRange.%s 必须出现（无报价时是 0）：%s", key, raw)
			continue
		}
		amount, isNumber := number.(float64)
		if !isNumber {
			t.Errorf("priceRange.%s 必须是数字，实际 %T（%v）：%s", key, number, number, raw)
			continue
		}
		if amount != 0 {
			t.Errorf("priceRange.%s = %v，无报价时必须是 0：%s", key, amount, raw)
		}
	}

	// dataEmpty=true 是「本次没有报价」的显式信号。
	if empty, _ := data["dataEmpty"].(bool); !empty {
		t.Errorf("无报价时 dataEmpty 应为 true：%s", raw)
	}
}

// TestB3_SuccessNoDataKeepsFlightDetailsNulls 覆盖 search_flight_details 的成功态
// 「未知」取值（李阳 2026-12-06 裁定，与 TestB3_SuccessNoDataKeepsEmptyArrayAndNull
// 同一条口径）：
//
//   - quotes 是**空数组**（键出现，值是 []），不是缺席；
//   - minPrice / maxPrice 是 **null**（键出现，值是 null），不是缺席。
func TestB3_SuccessNoDataKeepsFlightDetailsNulls(t *testing.T) {
	ch := &guardChannel{id: channelid.FliggyDomestic}
	ch.pricing = func(dep, arr, date string) (price.Quote, bool) { return price.Quote{}, false }
	session := newGuardSession(t, ch)

	raw, env := guardCall(t, session, "search_flight_details", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channel": "fliggy_domestic",
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("无价时 ok 应为 true：%s", raw)
	}
	data := guardData(t, env)

	value, present := data["quotes"]
	if !present {
		t.Fatalf("成功态的 quotes 键必须出现（空数组，不是缺席）：%s", raw)
	}
	if quotes := guardList(t, value); len(quotes) != 0 {
		t.Errorf("成功态的 quotes 应为空数组，实际 %v：%s", quotes, raw)
	}
	if !strings.Contains(string(raw), `"quotes":[]`) {
		t.Errorf("成功态必须序列化出 \"quotes\":[]，实际 %s", raw)
	}

	for _, key := range []string{"minPrice", "maxPrice"} {
		value, present := data[key]
		if !present {
			t.Errorf("成功态的 %s 键必须出现（null，不是缺席）：%s", key, raw)
			continue
		}
		if value != nil {
			t.Errorf("成功态的 %s 应为 null，实际 %v：%s", key, value, raw)
		}
	}
}

// —— 断言：入参非法时整条 data 缺席 ——

// TestB3_InvalidArgumentHasNoData 钉住「入参非法 ⇒ 整条 data 缺席」
// （PRD v1.9 §4.0 第 544 行：InvalidArgument 不带 data）。
//
// 已入库的 tools_test.go:139 只断言了 ok=false 与 errorType=InvalidArgument，
// 没钉「没有 data」这一半 ⇒ 这里补一条字节级断言。
func TestB3_InvalidArgumentHasNoData(t *testing.T) {
	session := newGuardSession(t, &guardChannel{id: channelid.FliggyDomestic})

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026/12/20",
	})
	if ok, _ := env["ok"].(bool); ok {
		t.Fatalf("入参非法时 ok 应为 false：%s", raw)
	}
	if got, _ := env["errorType"].(string); got != "InvalidArgument" {
		t.Fatalf("errorType 应为 InvalidArgument，实际 %q：%s", got, raw)
	}
	if _, present := env["data"]; present {
		t.Errorf("入参非法时 data 整条缺席（不是空对象）：%s", raw)
	}
	if strings.Contains(string(raw), `"data"`) {
		t.Errorf("入参非法的响应体里不得出现 data 键：%s", raw)
	}
}

// —— 断言：城市解析不到（NotFound）——

// notFoundChannel 造一个「城市解析不到」的桩渠道（apperr.ErrNotFound）。
func notFoundChannel(id channelid.ID) *guardChannel {
	ch := &guardChannel{id: id}
	ch.err = apperr.New(apperr.ErrNotFound, apperr.ClassNotFound,
		string(id), "guard", "桩渠道：城市解析不到")
	return ch
}

// TestB3_FailAllChannelsNotFound 覆盖「全部渠道都解析不到城市」：
// ok=false + errorType=NotFound + 失败体的 data 只有 coverage +
// coverage 的四个集合都是**空数组**（NotFound 的渠道不进任何集合，边界清单第 22 行）。
//
// 这条守住的是 aggregate.go 的 NotFound 判定条件：解析不到的渠道**不进 attempted**
// ⇒ 判定必须是「没有真正查过价、且至少有一个渠道解析不到」。
func TestB3_FailAllChannelsNotFound(t *testing.T) {
	session := newGuardSession(t,
		notFoundChannel(channelid.QunarLowprice),
		notFoundChannel(channelid.FliggyDomestic),
		notFoundChannel(channelid.FliggyIntlCalendar),
	)

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"qunar_lowprice", "fliggy_domestic", "fliggy_intl_calendar"},
	})
	if ok, _ := env["ok"].(bool); ok {
		t.Fatalf("全部渠道都解析不到城市时 ok 应为 false：%s", raw)
	}
	if got, _ := env["errorType"].(string); got != "NotFound" {
		t.Fatalf("errorType 应为 NotFound，实际 %q：%s", got, raw)
	}

	data := guardData(t, env)
	if len(data) != 1 {
		t.Errorf("失败体的 data 只应有 coverage 一个键，实际 %d 个：%s", len(data), raw)
	}
	cov := guardObj(t, data["coverage"])
	for _, key := range []string{"channelsQueried", "channelsSucceeded", "channelsSkipped", "channelsFailed"} {
		value, present := cov[key]
		if !present {
			t.Errorf("coverage.%s 必须存在（空时是 []）：%s", key, raw)
			continue
		}
		list, isArray := value.([]any)
		if !isArray {
			t.Errorf("coverage.%s 必须是数组（不是 null），实际 %v：%s", key, value, raw)
			continue
		}
		if len(list) != 0 {
			t.Errorf("全部 NotFound 时 coverage.%s 应为空，实际 %v：%s", key, list, raw)
		}
	}
}

// TestB3_FailPartialNotFoundKeepsQuotes 覆盖「一部分渠道解析不到城市、另一部分成功」：
// ok=true（**不是**整体失败）+ 成功那条渠道的报价必须出现在 quotes 里。
//
// 这条挡住的是「把部分成功误判成整体 NotFound、整包丢掉报价」的那类回归。
func TestB3_FailPartialNotFoundKeepsQuotes(t *testing.T) {
	chOK := &guardChannel{id: channelid.FliggyDomestic}
	chOK.pricing = func(dep, arr, date string) (price.Quote, bool) {
		return guardQuote(t, channelid.FliggyDomestic, dep, arr, date, 50000, guardIntPtr(120)), true
	}
	session := newGuardSession(t, chOK, notFoundChannel(channelid.QunarLowprice))

	raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
		"dep": "北京", "arr": "杭州", "date": "2026-12-20",
		"channels": []any{"fliggy_domestic", "qunar_lowprice"},
	})
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("部分渠道解析不到时 ok 应为 true：%s", raw)
	}
	if got, present := env["errorType"]; present {
		t.Fatalf("部分渠道解析不到时不得有 errorType，实际 %v：%s", got, raw)
	}

	quotes := guardList(t, guardData(t, env)["quotes"])
	if len(quotes) != 1 {
		t.Fatalf("成功那条渠道的报价必须出现在 quotes 里，实际 %d 条：%s", len(quotes), raw)
	}
	quote := guardObj(t, quotes[0])
	if got, _ := quote["channel"].(string); got != string(channelid.FliggyDomestic) {
		t.Errorf("quotes 里应是成功渠道 %s，实际 %q：%s", channelid.FliggyDomestic, got, raw)
	}
}

// TestB3_FailNotFoundMixedScenarios 覆盖 NotFound 与其它结局混在一起的两种情形：
//
//   - 1 个渠道失败（非 NotFound）+ 2 个渠道 NotFound ⇒ ok=false +
//     errorType=AllChannelsUnavailable（**不是** NotFound）；
//   - 2 个渠道成功 + 1 个渠道 NotFound ⇒ ok=true + 两条报价都在 quotes 里
//     （部分成功）。
func TestB3_FailNotFoundMixedScenarios(t *testing.T) {
	t.Run("有别的失败 ⇒ AllChannelsUnavailable", func(t *testing.T) {
		chFailed := &guardChannel{id: channelid.FliggyDomestic}
		chFailed.err = apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
			string(channelid.FliggyDomestic), "guard", "桩渠道故意失败")
		session := newGuardSession(t, chFailed,
			notFoundChannel(channelid.QunarLowprice),
			notFoundChannel(channelid.FliggyIntlCalendar),
		)

		raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
			"dep": "北京", "arr": "杭州", "date": "2026-12-20",
			"channels": []any{"fliggy_domestic", "qunar_lowprice", "fliggy_intl_calendar"},
		})
		if ok, _ := env["ok"].(bool); ok {
			t.Fatalf("实际尝试的渠道全部失败时 ok 应为 false：%s", raw)
		}
		if got, _ := env["errorType"].(string); got != "AllChannelsUnavailable" {
			t.Fatalf("errorType 应为 AllChannelsUnavailable，实际 %q：%s", got, raw)
		}
	})

	t.Run("部分成功 ⇒ ok=true 且报价都在", func(t *testing.T) {
		mk := func(id channelid.ID, cents int64) *guardChannel {
			ch := &guardChannel{id: id}
			ch.pricing = func(dep, arr, date string) (price.Quote, bool) {
				return guardQuote(t, id, dep, arr, date, cents, guardIntPtr(120)), true
			}
			return ch
		}
		session := newGuardSession(t,
			mk(channelid.FliggyDomestic, 50000),
			mk(channelid.FliggyIntlCalendar, 60000),
			notFoundChannel(channelid.QunarLowprice),
		)

		raw, env := guardCall(t, session, "search_flights_multi_source", map[string]any{
			"dep": "北京", "arr": "杭州", "date": "2026-12-20",
			"channels": []any{"fliggy_domestic", "fliggy_intl_calendar", "qunar_lowprice"},
		})
		if ok, _ := env["ok"].(bool); !ok {
			t.Fatalf("部分渠道成功时 ok 应为 true：%s", raw)
		}
		quotes := guardList(t, guardData(t, env)["quotes"])
		if len(quotes) != 2 {
			t.Fatalf("两条成功渠道的报价都应出现，实际 %d 条：%s", len(quotes), raw)
		}
	})
}

// —— 断言：整体超时（走完整 MCP 会话）——

// sessionTimeoutChannel 是会话级超时用例的桩渠道：查询阻塞到 ctx 结束，然后
// 返回 **ctx.Err()**。
//
// 口径要点（李阳 2026-12-06 裁定）：被整体预算掐断的渠道是「**未完成**」——
// 它没给出任何结论（既不是成功、也不是失败结论）⇒ 整体超时的判据
// 「无成功 **且** 无失败结论」成立 ⇒ errorType=Timeout。
//
// 所以本桩返回 ctx.Err()，而不是一个与 ctx 无关的普通渠道错误：普通渠道错误
// 是**失败结论**，那样就轮不到 Timeout（那是 AllChannelsUnavailable，见
// TestB3_FailOverallTimeoutWithFailureConclusionThroughSession）。
type sessionTimeoutChannel struct {
	id channelid.ID
	// calls 记录 Query 的调用次数（用来断言「不重试」）。
	calls atomic.Int32
}

// ID 实现 channel.Adapter。
func (c *sessionTimeoutChannel) ID() channelid.ID { return c.id }

// Query 实现 channel.Querier：阻塞到 ctx 结束，返回 ctx.Err()（没给出任何结论）。
func (c *sessionTimeoutChannel) Query(ctx context.Context, req price.QueryRequest) (price.QueryResult, error) {
	c.calls.Add(1)
	<-ctx.Done()
	return price.QueryResult{}, ctx.Err()
}

// TestB3_FailOverallTimeoutThroughSession 覆盖「整体超时」的**会话级**用例：
// 走完整 MCP 会话（mcp.NewInMemoryTransports）⇒ 经过 SDK 的出参校验
// （applySchema）⇒ 证明整体超时的失败包络（data 只有 coverage）**不会被判成
// 协议级错误**，而是作为一个 ok=false 的正常响应回到调用方。
//
// 断言：ok=false + errorType=Timeout + **data 只有 coverage 一个键** +
// coverage 四集合都是 [] + **调用次数 = 1**（不重试）。
//
// 桩渠道阻塞到 ctx 结束且**没给出任何结论**（返回 ctx.Err()）⇒ 这是
// 「墙钟耗尽 **且未取得任何渠道结论**」，正是 Timeout 的判据
// （李阳 2026-12-06 裁定第 ① 条）。
//
// 为什么这条要等满 15 秒（实测结论，不是取巧）：
//
//   - 客户端的 ctx **不会**传到服务端 handler：jsonrpc2 默认不传播取消
//     （PropagateCancellation=false ⇒ 连接 ctx 被 notDone 包住，Deadline 也没了）
//     ⇒ 客户端 ctx 提前到期只会被 MCP 的 cancelled 通知把**响应丢掉**：
//     实测「客户端 ctx 300ms」时客户端拿到的是 err=context deadline exceeded，
//     拿不到包络；
//   - 服务端会话 ctx 的取消同样传不到 handler：实测「服务端会话 ctx 300ms 失效」
//     之后，工具仍按自己的 15 秒预算跑完，才返回 Timeout 包络。
//
// ⇒ 会话里唯一能到期的截止时间是**工具级墙钟预算（15 秒，PRD §7.2）**，所以这条
// 用例必须等满 15 秒才能触发**同一条**「整体超时」路径。要把它变快只能把生产
// 常量 toolBudget 改成 var 并在测试里覆盖（本批**未做**，等协调者拍板）。
func TestB3_FailOverallTimeoutThroughSession(t *testing.T) {
	ch := &sessionTimeoutChannel{id: channelid.FliggyDomestic}
	session := newAdapterSession(t, ch)

	// 客户端 ctx 必须比工具的 15 秒预算长，否则响应会被丢掉。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "search_flights_multi_source",
		Arguments: map[string]any{
			"dep": "北京", "arr": "杭州", "date": "2026-12-20",
			"channels": []any{"fliggy_domestic"},
		},
	})
	if err != nil {
		t.Fatalf("整体超时不得是协议级错误：%v", err)
	}
	if result.IsError {
		t.Fatalf("整体超时不得报协议级错误：%v", result.Content)
	}
	raw, err := json.Marshal(result.StructuredContent)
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
	queried := guardStrings(t, cov["channelsQueried"])
	if !guardContains(queried, string(channelid.FliggyDomestic)) {
		t.Errorf("coverage.channelsQueried 必须列出被整体预算掐断的渠道 %s，实际 %v：%s",
			channelid.FliggyDomestic, queried, raw)
	}
	failedChannels := []string{}
	for _, item := range guardList(t, cov["channelsFailed"]) {
		obj := guardObj(t, item)
		name, _ := obj["channel"].(string)
		failedChannels = append(failedChannels, name)
	}
	if !guardContains(failedChannels, string(channelid.FliggyDomestic)) {
		t.Errorf("coverage.channelsFailed 必须列出被整体预算掐断的渠道 %s，实际 %v：%s",
			channelid.FliggyDomestic, failedChannels, raw)
	}
	if got := guardStrings(t, cov["channelsSucceeded"]); len(got) != 0 {
		t.Errorf("channelsSucceeded 应为空数组，实际 %v：%s", got, raw)
	}

	if calls := ch.calls.Load(); calls != 1 {
		t.Errorf("整体超时不得重试，实际调用 %d 次", calls)
	}
}

// TestB3_FailOverallTimeoutWithFailureConclusionThroughSession 覆盖「整体预算耗尽
// **但已有渠道结论**」的**会话级**用例（李阳 2026-12-06 裁定第 ② 条）：
//
//   - 一个渠道**已经给出失败结论**（错误与 ctx 无关，立即失败）；
//   - 另一个渠道阻塞到 ctx 结束（未完成、没给出结论）。
//
// ⇒ 整体不是 Timeout（Timeout 只在「无任何渠道结论」时出现），而是
// AllChannelsUnavailable；coverage 里必须列出那个给出失败结论的渠道。
//
// 这条与 TestB3_FailOverallTimeoutThroughSession 一起，把 Timeout 的判据钉死在
// 「无成功 **且** 无失败结论」上。
func TestB3_FailOverallTimeoutWithFailureConclusionThroughSession(t *testing.T) {
	failed := &guardChannel{id: channelid.FliggyDomestic}
	failed.err = apperr.New(apperr.ErrChannelUnavailable, apperr.ClassNetwork,
		string(channelid.FliggyDomestic), "guard", "桩渠道故意失败")
	blocked := &sessionTimeoutChannel{id: channelid.FliggyIntlCalendar}

	session := newAdapterSession(t, failed, blocked)

	// 客户端 ctx 必须比工具的 15 秒预算长，否则响应会被丢掉。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "search_flights_multi_source",
		Arguments: map[string]any{
			"dep": "北京", "arr": "杭州", "date": "2026-12-20",
			"channels": []any{"fliggy_domestic", "fliggy_intl_calendar"},
		},
	})
	if err != nil {
		t.Fatalf("整体失败不得是协议级错误：%v", err)
	}
	if result.IsError {
		t.Fatalf("整体失败不得报协议级错误：%v", result.Content)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("序列化响应体失败：%v", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("解析响应体失败：%v", err)
	}

	if ok, _ := body["ok"].(bool); ok {
		t.Errorf("没有成功渠道时 ok 应为 false：%s", raw)
	}
	if got, _ := body["errorType"].(string); got != "AllChannelsUnavailable" {
		t.Errorf("errorType = %q，期望 AllChannelsUnavailable（已有渠道结论，不是 Timeout）：%s", got, raw)
	}

	data, present := body["data"].(map[string]any)
	if !present {
		t.Fatalf("整体失败时响应体应带 data：%s", raw)
	}
	if len(data) != 1 {
		t.Errorf("失败体的 data 只应有 coverage 一个键，实际 %d 个：%s", len(data), raw)
	}
	cov, ok := data["coverage"].(map[string]any)
	if !ok {
		t.Fatalf("coverage 应是对象，实际 %T：%s", data["coverage"], raw)
	}

	failedChannels := []string{}
	for _, item := range guardList(t, cov["channelsFailed"]) {
		obj := guardObj(t, item)
		name, _ := obj["channel"].(string)
		failedChannels = append(failedChannels, name)
	}
	if !guardContains(failedChannels, string(channelid.FliggyDomestic)) {
		t.Errorf("coverage.channelsFailed 必须列出给出失败结论的渠道 %s，实际 %v：%s",
			channelid.FliggyDomestic, failedChannels, raw)
	}
	// 被整体预算掐断的渠道按渠道级失败进 channelsFailed（边界清单第 26 行注），
	// 但它**没给出结论** ⇒ 不能算进「有渠道结论」那一侧。
	if !guardContains(failedChannels, string(channelid.FliggyIntlCalendar)) {
		t.Errorf("coverage.channelsFailed 必须列出被整体预算掐断的渠道 %s，实际 %v：%s",
			channelid.FliggyIntlCalendar, failedChannels, raw)
	}
	if got := guardStrings(t, cov["channelsSucceeded"]); len(got) != 0 {
		t.Errorf("channelsSucceeded 应为空数组，实际 %v：%s", got, raw)
	}
}

// newAdapterSession 用给定的渠道适配器起一个**完整 MCP 会话**（不发起任何上游请求）。
func newAdapterSession(t *testing.T, adapters ...channel.Adapter) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	reg := channel.NewRegistry()
	for _, a := range adapters {
		if err := reg.Register(a); err != nil {
			t.Fatalf("登记桩渠道失败：%v", err)
		}
	}
	server := mcpserver.NewWithRegistry(config.Default(), reg)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("连接服务端失败：%v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "flight-mcp-session-test", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("连接客户端失败：%v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return clientSession
}

// —— 断言：出参 schema 里不得出现 PRD 没写的字段 ——

// TestB3_OutputSchemaCoverageFollowsPRD 钉住「出参 schema 的 coverage 字段
// 跟着 PRD 走」（协调者 2026-12-06 邮件 msg_0bc08f8de2c0 的处置 ①）：
//
//   - PRD §4.1 / §4.2 / §4.4 的顶层返回字段里**有** coverage
//     （search_flights_multi_source / search_flight_details / search_cheapest_dates）
//     ⇒ 出参 schema 的 data 里必须有 coverage；
//   - PRD §4.5 / §4.6 的顶层返回字段里**没有** coverage
//     （compare_itinerary_options / suggest_itinerary_variants，成功时每个方案
//     自带 coverage）⇒ 出参 schema 的 data 里**不得**出现名为 coverage 的属性
//     —— 那会对外多出一个 PRD 没写的字段。
//
// 失败体（data 只有 coverage）由出参 schema 的 patternProperties 放行
// （见 internal/mcpserver/schema.go），因此「schema 里没有 coverage 属性」与
// 「失败包络能送达调用方」两件事同时成立；后者由
// TestB3_FailDataHasOnlyCoverage 走真实 SDK 路径守住。
func TestB3_OutputSchemaCoverageFollowsPRD(t *testing.T) {
	session := newGuardSession(t, &guardChannel{id: channelid.FliggyDomestic})

	list, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败：%v", err)
	}

	schemas := map[string]map[string]any{}
	for _, tool := range list.Tools {
		obj, ok := tool.OutputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s 的出参 schema 不是 JSON 对象（%T）", tool.Name, tool.OutputSchema)
		}
		schemas[tool.Name] = obj
	}

	cases := []struct {
		tool       string
		wantCovere bool
	}{
		{"search_flights_multi_source", true}, // PRD §4.1
		{"search_flight_details", true},       // PRD §4.2
		{"search_cheapest_dates", true},       // PRD §4.4
		{"compare_itinerary_options", false},  // PRD §4.5
		{"suggest_itinerary_variants", false}, // PRD §4.6
	}
	for _, c := range cases {
		schema, ok := schemas[c.tool]
		if !ok {
			t.Fatalf("tools/list 里没有 %s", c.tool)
		}
		props := guardObj(t, guardObj(t, guardObj(t, schema["properties"])["data"])["properties"])
		_, hasCoverage := props["coverage"]
		if hasCoverage != c.wantCovere {
			t.Errorf("%s 的出参 schema 里 coverage 的有无应为 %v，实际 %v（data 属性集：%v）",
				c.tool, c.wantCovere, hasCoverage, sortedKeys(props))
		}
	}
}

// guardContains 判断字符串列表里有没有某个值。
func guardContains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// sortedKeys 取对象的键并排序。
func sortedKeys(obj map[string]any) []string {
	out := make([]string, 0, len(obj))
	for k := range obj {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sortedKeysOf 复制并排序一个字符串列表。
func sortedKeysOf(list []string) []string {
	out := append([]string{}, list...)
	sort.Strings(out)
	return out
}

// jsonTagsOf 取一个结构体所有**导出**字段的 json tag（名字部分）。
func jsonTagsOf(typ reflect.Type) []string {
	out := []string{}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.PkgPath != "" {
			// 未导出字段（失败态标记 failedOnly）不进 JSON。
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "" || name == "-" {
			continue
		}
		out = append(out, name)
	}
	return out
}
