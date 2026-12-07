package qunarlist

// 本文件是价格取值的离线用例：顶层两级回退 + 嵌套兜底 + 来源标记。
//
// 夹具全部是**手写的最小 JSON 字面量**（不含任何真实上游响应体）。

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/price"
)

// TestPickPrice_SourceMatrix：价格取值的来源矩阵。
//
// 覆盖派工点名的 5 种情形：
//
//	① 顶层 price 命中；
//	② 顶层无 price、ticketPrice 命中；
//	③ 顶层无、嵌套 cabin.price 命中；
//	④ 嵌套里只有 buildPrice（**不得**被取 ⇒ 仍按无价）；
//	⑤ 顶层与嵌套都无（按既有「无价丢弃」行为）。
//
// 另附：块序（cabin → priceInfo → priceDetail → 其余字典序）、
// 缺失 vs 非法分得开、其它口径价（totalPrice / lowestPrice / salePrice）不得被取。
func TestPickPrice_SourceMatrix(t *testing.T) {
	cases := []struct {
		name       string
		item       string
		wantValue  int64
		wantSource string
	}{
		// ① 顶层 price 命中。
		{"顶层price命中", `{"price":100}`, 100, "top.price"},
		// ② 顶层无 price、ticketPrice 命中。
		{"顶层ticketPrice命中", `{"ticketPrice":200}`, 200, "top.ticketPrice"},
		// 顶层两个都有 ⇒ price 优先（与飞猪同序）。
		{"顶层两级price优先", `{"price":100,"ticketPrice":200}`, 100, "top.price"},
		// 顶层 price 非数字 ⇒ 继续取 ticketPrice。
		{"顶层price非法回退ticketPrice", `{"price":"待定","ticketPrice":200}`, 200, "top.ticketPrice"},
		// ③ 嵌套 cabin.price 命中。
		{"嵌套cabin.price命中", `{"cabin":{"price":300}}`, 300, "nested.cabin.price"},
		{"嵌套cabin.ticketPrice命中", `{"cabin":{"ticketPrice":310}}`, 310, "nested.cabin.ticketPrice"},
		{"嵌套priceInfo.price命中", `{"priceInfo":{"price":320}}`, 320, "nested.priceInfo.price"},
		{"嵌套priceDetail.ticketPrice命中", `{"priceDetail":{"ticketPrice":330}}`, 330, "nested.priceDetail.ticketPrice"},
		// 块序固定：cabin 优先于 priceInfo / priceDetail。
		{"嵌套块序cabin优先", `{"cabin":{"price":300},"priceInfo":{"price":400}}`, 300, "nested.cabin.price"},
		{"嵌套块序priceInfo优先于priceDetail", `{"priceDetail":{"price":330},"priceInfo":{"price":320}}`, 320, "nested.priceInfo.price"},
		// 其余对象型块按字典序。
		{"嵌套其余块字典序", `{"zeta":{"price":20},"alpha":{"price":10}}`, 10, "nested.alpha.price"},
		// ④ buildPrice 一律不得被取（它是舱位基准价，不含附加费）。
		{"嵌套buildPrice不得被取", `{"cabin":{"buildPrice":500}}`, 0, priceSourceMissing},
		{"顶层buildPrice不得被取", `{"buildPrice":500}`, 0, priceSourceMissing},
		{"顶层其它口径价不得被取", `{"totalPrice":500,"lowestPrice":400,"salePrice":300}`, 0, priceSourceMissing},
		{"嵌套其它口径价不得被取", `{"cabin":{"totalPrice":500,"salePrice":300}}`, 0, priceSourceMissing},
		// ⑤ 顶层与嵌套都无 ⇒ 既有「无价丢弃」行为。
		{"顶层与嵌套都无", `{"flightCode":"MU1","cabin":{"specialType":"经济舱"}}`, 0, priceSourceMissing},
		// 键存在但值不是数字 ⇒ invalid（与 missing 分得开）。
		{"顶层price非数字", `{"price":"abc"}`, 0, priceSourceInvalid},
		{"嵌套price非数字", `{"cabin":{"price":"abc"}}`, 0, priceSourceInvalid},
		{"顶层price为null", `{"price":null}`, 0, priceSourceInvalid},
		{"顶层price为0回退到嵌套cabin.price", `{"price":0,"cabin":{"price":300}}`, 300, "nested.cabin.price"},
		{"顶层price为0且无其它候选", `{"price":0}`, 0, priceSourceInvalid},
		// 数字字符串也算数字（沿用既有 jsonNumber 口径）。
		{"顶层price是数字字符串", `{"price":"120"}`, 120, "top.price"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item, err := decodeJSON([]byte(tc.item))
			if err != nil {
				t.Fatalf("夹具不是合法 JSON：%v", err)
			}
			gotValue, gotSource := pickPrice(item)
			if gotValue != tc.wantValue {
				t.Errorf("价格 = %d，期望 %d", gotValue, tc.wantValue)
			}
			if gotSource != tc.wantSource {
				t.Errorf("价格来源 = %q，期望 %q", gotSource, tc.wantSource)
			}
		})
	}
}

// TestParseResponse_PriceFallbackEndToEnd：走完整解析链路，价格与来源都对。
func TestParseResponse_PriceFallbackEndToEnd(t *testing.T) {
	raw := []byte(`{"code":0,"ret":true,"data":{"flights":[
		{"flightCode":"MU1","price":100},
		{"flightCode":"CA2","ticketPrice":200},
		{"flightCode":"CZ3","cabin":{"price":300}},
		{"flightCode":"HU4","cabin":{"buildPrice":400}}
	]}}`)
	flights, err := parseResponse(raw)
	if err != nil {
		t.Fatalf("不应报错：%v", err)
	}
	if len(flights) != 4 {
		t.Fatalf("航班数 = %d，期望 4", len(flights))
	}
	wantSources := []string{"top.price", "top.ticketPrice", "nested.cabin.price", priceSourceMissing}
	wantValues := []int64{100, 200, 300, 0}
	for i, f := range flights {
		if f.Price != wantValues[i] {
			t.Errorf("第 %d 条价格 = %d，期望 %d", i+1, f.Price, wantValues[i])
		}
		if f.PriceSource != wantSources[i] {
			t.Errorf("第 %d 条价格来源 = %q，期望 %q", i+1, f.PriceSource, wantSources[i])
		}
	}
}

// TestQuote_NoPriceDropped：无价条目仍按既有行为丢弃（ErrNoData ⇒ 该条不出现）。
//
// 缺失（missing）与非法（invalid）都属「没价」⇒ 同样丢弃。
func TestQuote_NoPriceDropped(t *testing.T) {
	for _, source := range []string{priceSourceMissing, priceSourceInvalid} {
		f := flight{Price: 0, PriceSource: source}
		_, err := f.quote("2026-12-20", "北京", "上海", time.Now())
		if err == nil {
			t.Fatalf("来源 %q 无价时应当报错", source)
		}
		if !errors.Is(err, apperr.ErrNoData) {
			t.Fatalf("来源 %q 无价时错误应是 apperr.ErrNoData，实际：%v", source, err)
		}
	}
}

// TestQuote_NestedPriceStillQuotes：嵌套兜底取到的价能盖出报价（对外字段集不变）。
func TestQuote_NestedPriceStillQuotes(t *testing.T) {
	f := flight{Price: 300, PriceSource: "nested.cabin.price"}
	q, err := f.quote("2026-12-20", "北京", "上海", time.Now())
	if err != nil {
		t.Fatalf("有价条目不应报错：%v", err)
	}
	if q.TotalCents != 30000 {
		t.Errorf("总价（分）= %d，期望 30000", q.TotalCents)
	}
	if q.PriceBasis != price.PriceBasisTaxExcluded {
		t.Errorf("含税口径 = %q，期望 %q（V2′ 实测确证为不含税）", q.PriceBasis, price.PriceBasisTaxExcluded)
	}
}

// TestPriceSourceStaysInternal：价格来源标记**不得**出现在对外出参里。
//
// 对外出参 JSON 的数据载体是 internal/price.Quote（internal/mcpserver.Quote
// 由它映射而成）⇒ 那里没有来源字段，来源标记就不可能进对外 JSON。
func TestPriceSourceStaysInternal(t *testing.T) {
	field, ok := reflect.TypeOf(flight{}).FieldByName("PriceSource")
	if !ok {
		t.Fatal("flight 结构里应当有 PriceSource 字段（内部可观测量）")
	}
	if got := field.Tag.Get("json"); got != "-" {
		t.Errorf("PriceSource 的 json 标签 = %q，期望 %q（价格来源不得进对外出参）", got, "-")
	}
	quoteType := reflect.TypeOf(price.Quote{})
	for i := 0; i < quoteType.NumField(); i++ {
		name := quoteType.Field(i).Name
		if strings.Contains(strings.ToLower(name), "source") {
			t.Errorf("internal/price.Quote 出现疑似来源字段 %q：价格来源不得进对外出参", name)
		}
	}
}
