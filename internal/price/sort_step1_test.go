package price

import (
	"testing"

	"flight-mcp/internal/channelid"
)

// makeOffer 造一条用于排序测试的报价（不盖章，排序只关心金额、时长与渠道）。
func makeOffer(ch channelid.ID, totalCents int64, durationMin *int) Offer {
	return Offer{
		Channel: ch,
		Quote: Quote{
			Channel:          ch,
			TotalCents:       totalCents,
			TotalDurationMin: durationMin,
		},
	}
}

// stampedOffer 造一条已盖章的报价（kind / priceBasis / 币种 / 乘客构成都来自渠道常量表）。
func stampedOffer(t *testing.T, ch channelid.ID, totalCents int64) Offer {
	t.Helper()
	q, err := NewQuote(ch, "2026-12-20", totalCents)
	if err != nil {
		t.Fatalf("%s：构造报价失败：%v", ch, err)
	}
	return Offer{Channel: ch, Quote: q}
}

func intPtr(v int) *int { return &v }

// TestSortThreeKeys 锁住 PRD §4.1 的三键排序：价格 → 时长（nil 排最后）→ 渠道字典序。
func TestSortThreeKeys(t *testing.T) {
	d100 := intPtr(100)
	d150 := intPtr(150)

	offers := []Offer{
		makeOffer(channelid.QunarList, 31000, d150),
		makeOffer(channelid.FliggyDomestic, 31000, nil),
		makeOffer(channelid.QunarLowprice, 28000, nil),
		makeOffer(channelid.FliggyDomestic, 31000, d100),
		makeOffer(channelid.QunarList, 28000, nil),
		makeOffer(channelid.FliggyDomestic, 28000, nil),
	}

	want := []struct {
		channel channelid.ID
		cents   int64
	}{
		{channelid.FliggyDomestic, 28000}, // 同价 280：都没时长 → 渠道字典序
		{channelid.QunarList, 28000},
		{channelid.QunarLowprice, 28000},
		{channelid.FliggyDomestic, 31000}, // 同价 310：100 分钟在前
		{channelid.QunarList, 31000},      // 同价 310：150 分钟
		{channelid.FliggyDomestic, 31000}, // 同价 310：时长缺失排最后
	}

	got := SortOffers(offers)
	if len(got) != len(want) {
		t.Fatalf("排序结果条数 = %d，期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i].channelOf() != want[i].channel || got[i].Quote.TotalCents != want[i].cents {
			t.Errorf("第 %d 条 = (%s, %d)，期望 (%s, %d)",
				i+1, got[i].channelOf(), got[i].Quote.TotalCents, want[i].channel, want[i].cents)
		}
	}
}

// TestSortIsStableAndReproducible 同键同价同渠道时保持原有相对顺序，且多次调用结果一致（AC-1.2）。
func TestSortIsStableAndReproducible(t *testing.T) {
	offers := []Offer{
		makeOffer(channelid.FliggyDomestic, 30000, nil),
		makeOffer(channelid.FliggyDomestic, 30000, nil),
		makeOffer(channelid.FliggyDomestic, 30000, nil),
	}
	first := SortOffers(offers)
	for round := 0; round < 3; round++ {
		got := SortOffers(offers)
		for i := range first {
			if got[i].Quote.TotalCents != first[i].Quote.TotalCents || got[i].channelOf() != first[i].channelOf() {
				t.Fatalf("第 %d 轮排序结果不一致", round+1)
			}
		}
	}
}

// TestSortDoesNotMutateInput 排序不得改动入参切片。
func TestSortDoesNotMutateInput(t *testing.T) {
	offers := []Offer{
		makeOffer(channelid.QunarLowprice, 38000, nil),
		makeOffer(channelid.FliggyDomestic, 28000, nil),
	}
	before := make([]Offer, len(offers))
	copy(before, offers)
	SortOffers(offers)
	for i := range offers {
		if offers[i].channelOf() != before[i].channelOf() || offers[i].Quote.TotalCents != before[i].Quote.TotalCents {
			t.Fatalf("排序改动了入参切片")
		}
	}
}

// TestCheapestOnlyComparable 锁住 AC-1.6：cheapest 只从 comparable == true 的报价里选。
//
// 构造 280（不可比）/ 310（不可比）/ 500（可比）三条：cheapest 必须是 500，
// 280 与 310 不得出现在 cheapest 里（它们仍然照常列在 quotes 里）。
//
// ⚠️ **v1.18**：公式第二条件改成「口径已确证」⇒ 飞猪（tax_excluded）与去哪儿列表（tax_excluded）
// 现在都可比 ⇒ 这三条报价分属**两个口径组**（tax_excluded 两条 / tax_included 一条）
// ⇒ cheapest 落在**条数最多的那组**（tax_excluded）内 = 28000 那条，
// **不是** tax_included 组的 50000 ⇒ 这正是「同口径分组」的验证点。
// 「某个渠道是否参与线上 cheapest 结论」是聚合层的准入问题（PRD §3.2 的边界说明），
// 不由本包的函数决定。
func TestCheapestOnlyComparable(t *testing.T) {
	offers := []Offer{
		stampedOffer(t, channelid.FliggyDomestic, 28000),
		stampedOffer(t, channelid.QunarList, 31000),
		stampedOffer(t, channelid.FliggyIntlDetail, 50000),
	}

	cheapest := Cheapest(offers)
	if cheapest == nil {
		t.Fatalf("cheapest 不应是 nil")
	}
	if cheapest.Quote.TotalCents != 28000 {
		t.Errorf("cheapest.totalPrice = %d，期望 28000（同口径分组：tax_excluded 组 2 条 > tax_included 组 1 条）",
			cheapest.Quote.TotalCents)
	}
	if cheapest.channelOf() != channelid.FliggyDomestic {
		t.Errorf("cheapest.channel = %q，期望 %q", cheapest.channelOf(), channelid.FliggyDomestic)
	}
	if !QuoteComparable(cheapest.Quote) {
		t.Errorf("cheapest 必须是 comparable == true 的报价")
	}
}

// TestCheapestNilWhenNoneComparable 全部不可比时 cheapest == nil（AC-1.6 后半句）。
func TestCheapestNilWhenNoneComparable(t *testing.T) {
	// ⚠️ **v1.18**：明细级且口径已确证的渠道现在**可比** ⇒ 「全都不可比」只能用
	// **粒度不同**的渠道（route_min）构造。
	offers := []Offer{
		stampedOffer(t, channelid.QunarLowprice, 28000),
		stampedOffer(t, channelid.FliggyIntlCalendar, 31000),
	}
	for _, o := range offers {
		if QuoteComparable(o.Quote) {
			t.Fatalf("%s 不应可比，测试前提不成立", o.channelOf())
		}
	}
	if got := Cheapest(offers); got != nil {
		t.Errorf("cheapest = (%s, %d)，期望 nil", got.channelOf(), got.Quote.TotalCents)
	}
}

// TestCheapestAnyTakesLowestRegardless 锁住 AC-1.7：cheapestAny 是列表里价格最低的一条
// （任何 kind 都算），不受 comparable 约束，但必须带 kind 与 note。
func TestCheapestAnyTakesLowestRegardless(t *testing.T) {
	offers := []Offer{
		stampedOffer(t, channelid.FliggyDomestic, 28000),
		stampedOffer(t, channelid.QunarList, 31000),
		stampedOffer(t, channelid.FliggyIntlDetail, 50000),
	}

	any := CheapestAny(offers)
	if any == nil {
		t.Fatalf("cheapestAny 不应是 nil")
	}
	if any.Quote.TotalCents != 28000 {
		t.Errorf("cheapestAny.totalPrice = %d，期望 28000", any.Quote.TotalCents)
	}
	if any.Quote.Kind == KindUnknown {
		t.Errorf("cheapestAny 必须带 kind")
	}
	if any.Quote.Note == "" {
		t.Errorf("cheapestAny 必须带 note")
	}
	// cheapest 与 cheapestAny 必须出自同一份报价数据：cheapestAny 是全局最低价，
	// 因此它不会比 cheapest（可比集里的最低价）更贵。
	if c := Cheapest(offers); c != nil && any.Quote.TotalCents > c.Quote.TotalCents {
		t.Errorf("cheapestAny（%d）不该比 cheapest（%d）贵", any.Quote.TotalCents, c.Quote.TotalCents)
	}
}

// TestCheapestAnyTieUsesSameThreeKeys 最低价相同时，cheapestAny 按同样的三键定序。
func TestCheapestAnyTieUsesSameThreeKeys(t *testing.T) {
	offers := []Offer{
		makeOffer(channelid.QunarList, 28000, nil),
		makeOffer(channelid.FliggyDomestic, 28000, nil),
	}
	any := CheapestAny(offers)
	if any == nil {
		t.Fatalf("cheapestAny 不应是 nil")
	}
	if any.channelOf() != channelid.FliggyDomestic {
		t.Errorf("cheapestAny.channel = %q，期望 %q（渠道字典序）", any.channelOf(), channelid.FliggyDomestic)
	}
}

// TestCompareOfferNilDurationBothDirections 断言时长缺失排在有时长的后面（两个方向都要成立）。
func TestCompareOfferNilDurationBothDirections(t *testing.T) {
	d100 := intPtr(100)
	withDuration := makeOffer(channelid.FliggyDomestic, 30000, d100)
	withoutDuration := makeOffer(channelid.FliggyDomestic, 30000, nil)

	if got := CompareOffer(withDuration, withoutDuration); got >= 0 {
		t.Errorf("有时长的应排在时长缺失的前面，实际比较结果 = %d", got)
	}
	if got := CompareOffer(withoutDuration, withDuration); got <= 0 {
		t.Errorf("时长缺失的应排在有时长的后面，实际比较结果 = %d", got)
	}
}

// TestOfferChannelFallsBackToQuote 断言 Offer.Channel 为空时回退到 Quote.Channel。
func TestOfferChannelFallsBackToQuote(t *testing.T) {
	o := Offer{Quote: Quote{Channel: channelid.FliggyDomestic}}
	if got := o.channelOf(); got != channelid.FliggyDomestic {
		t.Errorf("channelOf = %q，期望 %q", got, channelid.FliggyDomestic)
	}
}

// TestComparableQuotesShareKind 断言 comparable == true 的报价必然同 kind（AC-2.10）。
func TestComparableQuotesShareKind(t *testing.T) {
	offers := []Offer{
		stampedOffer(t, channelid.FliggyIntlDetail, 50000),
		stampedOffer(t, channelid.FliggyDomestic, 28000),
		stampedOffer(t, channelid.QunarLowprice, 36000),
	}
	for _, o := range offers {
		if QuoteComparable(o.Quote) && o.Quote.Kind != KindFlightDetail {
			t.Errorf("%s 可比但 kind = %q，可比集必须同 kind", o.channelOf(), o.Quote.Kind)
		}
	}
}
