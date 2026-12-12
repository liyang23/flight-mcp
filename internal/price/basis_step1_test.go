package price

import (
	"errors"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
)

// fliggyDomesticUnconfirmedNote 是飞猪国内「口径未确证」状态下的固定文案（PRD §3.2 旧档位文案）。
//
// 口径实测确证后（Step 3 回填）该渠道的固定文案必须随回填切换（PRD AC-2.13 第 4 条），
// 因此这条文案只在未确证状态下逐字断言。
//
// ⚠️ **不要跟着口径回填一起改** —— 它的作用是「口径一旦确证，note 必须换掉、
// 不许继续用这句」。当前档位见 fliggyDomesticConfirmedNote。
const fliggyDomesticUnconfirmedNote = "飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价"

// fliggyDomesticConfirmedNote 是飞猪国内「口径已实测确证为不含税」状态下的固定文案
// （PRD §3.2 当前文案，2026-12-12 起）。
const fliggyDomesticConfirmedNote = "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减"

// TestBasisTableVerbatim 逐字锁住 per-channel 口径常量表（PRD §3.2 / AC-2.8 / AC-2.9 / AC-2.11）。
func TestBasisTableVerbatim(t *testing.T) {
	fixed := []struct {
		channel      channelid.ID
		label        string
		kind         Kind
		priceBasis   PriceBasis
		note         string
		taxConfirmed bool
		detailLevel  DetailLevel
	}{
		{
			channel:      channelid.QunarLowprice,
			label:        "去哪儿低价库",
			kind:         KindRouteMin,
			priceBasis:   PriceBasisTaxExcluded,
			note:         "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高",
			taxConfirmed: true,
			detailLevel:  DetailLevelLowest,
		},
		{
			channel:      channelid.QunarList,
			label:        "去哪儿列表",
			kind:         KindFlightDetail,
			priceBasis:   PriceBasisTaxExcluded,
			note:         "来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低",
			taxConfirmed: true,
			detailLevel:  DetailLevelList,
		},
		{
			channel:      channelid.FliggyIntlCalendar,
			label:        "飞猪国际日历",
			kind:         KindRouteMin,
			priceBasis:   PriceBasisTaxIncluded,
			note:         "日期粒度最低价，无起降时刻，仅供国际线日期级比价",
			taxConfirmed: true,
			detailLevel:  DetailLevelCalendar,
		},
		{
			channel:      channelid.FliggyIntlDetail,
			label:        "飞猪国际明细",
			kind:         KindFlightDetail,
			priceBasis:   PriceBasisTaxIncluded,
			note:         "国际线明细级报价（fixture 回放口径）",
			taxConfirmed: true,
			detailLevel:  DetailLevelList,
		},
	}

	for _, w := range fixed {
		b, ok := BasisOf(w.channel)
		if !ok {
			t.Errorf("%s：常量表里没有这个渠道", w.channel)
			continue
		}
		if b.Label != w.label {
			t.Errorf("%s：渠道标签 = %q，期望 %q", w.channel, b.Label, w.label)
		}
		if b.Kind != w.kind {
			t.Errorf("%s：kind = %q，期望 %q", w.channel, b.Kind, w.kind)
		}
		if b.PriceBasis != w.priceBasis {
			t.Errorf("%s：priceBasis = %q，期望 %q", w.channel, b.PriceBasis, w.priceBasis)
		}
		if b.Note != w.note {
			t.Errorf("%s：note = %q，期望逐字 %q", w.channel, b.Note, w.note)
		}
		if b.TaxConfirmed != w.taxConfirmed {
			t.Errorf("%s：taxConfirmed = %v，期望 %v", w.channel, b.TaxConfirmed, w.taxConfirmed)
		}
		if b.DefaultDetailLevel != w.detailLevel {
			t.Errorf("%s：默认 detailLevel = %q，期望 %q", w.channel, b.DefaultDetailLevel, w.detailLevel)
		}
	}

	// 飞猪国内：priceBasis 是「可切换的期望值」，判定依据是 docs/fliggy-price-basis.md。
	fd, ok := BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}
	if fd.Label == "" {
		t.Errorf("%s：渠道标签不能为空", channelid.FliggyDomestic)
	}
	if fd.Kind != KindFlightDetail {
		t.Errorf("%s：kind = %q，期望 %q", channelid.FliggyDomestic, fd.Kind, KindFlightDetail)
	}
	wantBasis := ExpectedFliggyDomesticPriceBasis()
	if fd.PriceBasis != wantBasis {
		t.Errorf("%s：priceBasis = %q，与推导出的期望值 %q 不一致"+
			"（docs/fliggy-price-basis.md 已回填但常量没改，或常量改了但没回填结论文档）",
			channelid.FliggyDomestic, fd.PriceBasis, wantBasis)
	}
	if fd.TaxConfirmed != (wantBasis != PriceBasisTaxUnknown) {
		t.Errorf("%s：taxConfirmed = %v，与推导出的口径状态（%q）不一致",
			channelid.FliggyDomestic, fd.TaxConfirmed, wantBasis)
	}
	switch wantBasis {
	case PriceBasisTaxUnknown:
		if fd.Note != fliggyDomesticUnconfirmedNote {
			t.Errorf("%s：note = %q，期望逐字 %q", channelid.FliggyDomestic, fd.Note, fliggyDomesticUnconfirmedNote)
		}
	default:
		// 口径已确证：固定文案必须随回填切换，不得继续用「未确证」文案（AC-2.13 第 4 条）。
		if fd.Note == fliggyDomesticUnconfirmedNote {
			t.Errorf("%s：口径已确证为 %q，固定文案必须随回填切换，不能继续用未确证文案",
				channelid.FliggyDomestic, wantBasis)
		}
		if fd.Note != fliggyDomesticConfirmedNote {
			t.Errorf("%s：口径已确证为 %q，note 期望逐字 %q，实际 %q",
				channelid.FliggyDomestic, wantBasis, fliggyDomesticConfirmedNote, fd.Note)
		}
	}
	if fd.DefaultDetailLevel != DetailLevelList {
		t.Errorf("%s：默认 detailLevel = %q，期望 %q", channelid.FliggyDomestic, fd.DefaultDetailLevel, DetailLevelList)
	}
}

// TestBasisTableCoversAllChannels 断言常量表覆盖全部渠道、且没有多余条目。
func TestBasisTableCoversAllChannels(t *testing.T) {
	all := channelid.All()
	bases := AllBases()
	if len(bases) != len(all) {
		t.Fatalf("常量表条数 = %d，期望 %d", len(bases), len(all))
	}
	seen := make(map[channelid.ID]bool, len(bases))
	for _, b := range bases {
		if seen[b.Channel] {
			t.Errorf("常量表里 %s 重复", b.Channel)
		}
		seen[b.Channel] = true
	}
	for _, id := range all {
		if !seen[id] {
			t.Errorf("常量表缺渠道 %s", id)
		}
	}
}

// TestComparableFormula 锁住 PRD v1.3 定稿的 comparable 公式（AC-2.10）。
func TestComparableFormula(t *testing.T) {
	cases := []struct {
		kind   Kind
		basis  PriceBasis
		want   bool
		reason string
	}{
		{KindFlightDetail, PriceBasisTaxIncluded, true, "明细级且已确证含税"},
		{KindFlightDetail, PriceBasisTaxUnknown, false, "口径未确证"},
		{KindFlightDetail, PriceBasisTaxExcluded, true, "口径已确证为不含税（v1.18：口径已确证即可比）"},
		{KindRouteMin, PriceBasisTaxIncluded, false, "航线级聚合价粒度不同"},
		{KindRouteMin, PriceBasisTaxUnknown, false, "航线级聚合价粒度不同"},
		{KindRouteMin, PriceBasisTaxExcluded, false, "航线级聚合价粒度不同"},
		{KindUnknown, PriceBasisTaxIncluded, false, "未归类不参与比较"},
	}
	for _, c := range cases {
		if got := EvaluateComparable(c.kind, c.basis); got != c.want {
			t.Errorf("EvaluateComparable(%q, %q) = %v，期望 %v（%s）", c.kind, c.basis, got, c.want, c.reason)
		}
	}
}

// TestComparableFormulaString 锁住公式字符串本身。
//
// 它是 yaml 契约测试的另一端：internal/channel 的契约测试拿它跟
// reference/channel-facts.yaml 的 meta.comparable_formula 比对。
func TestComparableFormulaString(t *testing.T) {
	const want = "comparable = (kind == flight_detail && priceBasis != tax_unknown)"
	if ComparableFormula != want {
		t.Errorf("公式字符串 = %q，期望 %q", ComparableFormula, want)
	}
}

// TestParsePriceBasisConclusion 锁住「口径实测结论文档 → priceBasis」的解析规则。
//
// 这是飞猪国内 priceBasis 可切换的判定依据：文档不存在 → tax_unknown；
// 文档存在 → 按文档里的结论行推导。
func TestParsePriceBasisConclusion(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want PriceBasis
	}{
		{"结论含税", "# 飞猪国内含税口径实测\n\n- 结论：含税\n", PriceBasisTaxIncluded},
		{"结论不含税", "- 结论：不含税\n", PriceBasisTaxExcluded},
		{"英文冒号", "- 结论: 含税\n", PriceBasisTaxIncluded},
		{"带前缀", "确证结论：含税\n", PriceBasisTaxIncluded},
		{"加粗", "- **结论：含税**\n", PriceBasisTaxIncluded},
		{"结论未知", "- 结论：未知\n", PriceBasisTaxUnknown},
		{"结论无法确证", "- 结论：无法确证\n", PriceBasisTaxUnknown},
		{"没有结论行", "# 抓到了响应\n\n原始样本见下。\n", PriceBasisTaxUnknown},
		{"第一个结论为准", "- 结论：含税\n- 结论：不含税\n", PriceBasisTaxIncluded},
	}
	for _, c := range cases {
		if got := parsePriceBasisConclusion([]byte(c.doc)); got != c.want {
			t.Errorf("%s：解析出 %q，期望 %q", c.name, got, c.want)
		}
	}
}

// TestExpectedFliggyDomesticPriceBasisMatchesTable 断言常量表里的值与推导出的期望值一致。
//
// 当前工作区里 docs/fliggy-price-basis.md 不存在 → 期望 tax_unknown；
// Step 3 回填（写了结论文档 + 改了常量）之后这条断言依然成立。
func TestExpectedFliggyDomesticPriceBasisMatchesTable(t *testing.T) {
	b, ok := BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}
	want := ExpectedFliggyDomesticPriceBasis()
	if b.PriceBasis != want {
		t.Errorf("%s：priceBasis = %q，推导出的期望值 = %q，两者必须一致", channelid.FliggyDomestic, b.PriceBasis, want)
	}
	if got, want := FliggyPriceBasisConfirmed(), want != PriceBasisTaxUnknown; got != want {
		t.Errorf("%s：FliggyPriceBasisConfirmed = %v，期望 %v（结论不为 tax_unknown 即为「已确证」）",
			channelid.FliggyDomestic, got, want)
	}
}

// TestComparablePerChannel 逐渠道锁住 comparable 的取值。
func TestComparablePerChannel(t *testing.T) {
	fixed := []struct {
		channel channelid.ID
		want    bool
		reason  string
	}{
		{channelid.QunarLowprice, false, "route_min 恒不可比，与税口径是否确证无关"},
		{channelid.QunarList, true, "明细级 + 口径已确证为不含税（v1.18：口径已确证即可比）"},
		{channelid.FliggyIntlCalendar, false, "route_min 恒不可比，与税口径是否确证无关"},
		{channelid.FliggyIntlDetail, true, "flight_detail + tax_included，按公式为 true"},
		{channelid.FliggyDomestic, true, "明细级 + 口径已确证为不含税（v1.18：口径已确证即可比）"},
	}
	for _, c := range fixed {
		if got := BasisComparable(c.channel); got != c.want {
			t.Errorf("%s：comparable = %v，期望 %v（%s）", c.channel, got, c.want, c.reason)
		}
	}

	// 飞猪国内：期望值随 docs/fliggy-price-basis.md 切换（未确证 false / 已确证 true）。
	fdWant := EvaluateComparable(KindFlightDetail, ExpectedFliggyDomesticPriceBasis())
	if got := BasisComparable(channelid.FliggyDomestic); got != fdWant {
		t.Errorf("%s：comparable = %v，期望 %v（由公式从推导出的 priceBasis 得出）",
			channelid.FliggyDomestic, got, fdWant)
	}
}

// TestBasisComparableMatchesQuoteComparable 是契约测试：
// 按渠道查表与按报价判定必须走同一套规则、结果必须一致。
func TestBasisComparableMatchesQuoteComparable(t *testing.T) {
	for _, b := range AllBases() {
		want := BasisComparable(b.Channel)

		stamped, err := Stamp(Quote{Passenger: Passenger{Adult: 1}}, b.Channel)
		if err != nil {
			t.Fatalf("%s：盖章失败：%v", b.Channel, err)
		}
		if got := QuoteComparable(stamped); got != want {
			t.Errorf("%s：盖章后 QuoteComparable = %v，与 BasisComparable = %v 不一致", b.Channel, got, want)
		}

		manual := Quote{
			Channel:    b.Channel,
			Kind:       b.Kind,
			PriceBasis: b.PriceBasis,
			Currency:   CurrencyCNY,
			Passenger:  Passenger{Adult: 1},
		}
		if got := QuoteComparable(manual); got != want {
			t.Errorf("%s：手工构造的报价 QuoteComparable = %v，与 BasisComparable = %v 不一致", b.Channel, got, want)
		}
	}
}

// TestQuoteComparableExtraConditions 断言附加条件只会让 comparable 更容易为 false。
func TestQuoteComparableExtraConditions(t *testing.T) {
	base := Quote{
		Channel:    channelid.FliggyIntlDetail,
		Kind:       KindFlightDetail,
		PriceBasis: PriceBasisTaxIncluded,
		Currency:   CurrencyCNY,
		Passenger:  Passenger{Adult: 1},
	}
	if !QuoteComparable(base) {
		t.Fatalf("前提不成立：明细级含税成人单程票应当可比")
	}

	usd := base
	usd.Currency = "USD"
	if QuoteComparable(usd) {
		t.Errorf("币种非 CNY 时 comparable 必须为 false")
	}
	blank := base
	blank.Currency = ""
	if QuoteComparable(blank) {
		t.Errorf("币种为空时 comparable 必须为 false")
	}
	twoAdults := base
	twoAdults.Passenger = Passenger{Adult: 2}
	if QuoteComparable(twoAdults) {
		t.Errorf("成人乘客数大于 1 时 comparable 必须为 false")
	}
	routeMin := base
	routeMin.Kind = KindRouteMin
	if QuoteComparable(routeMin) {
		t.Errorf("route_min 时 comparable 必须为 false")
	}
	oneAdult := base
	oneAdult.Passenger = Passenger{Adult: 1}
	if !QuoteComparable(oneAdult) {
		t.Errorf("成人 1 人、CNY、明细级含税时 comparable 必须为 true")
	}
}

// TestStampUnknownChannel 未知渠道必须报非法入参，且不 panic。
func TestStampUnknownChannel(t *testing.T) {
	_, err := Stamp(Quote{}, channelid.ID("not_a_channel"))
	if err == nil {
		t.Fatalf("未知渠道应当返回错误")
	}
	if !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("错误类型 = %v，期望 ErrInvalidInput", err)
	}
}

// TestStampSetsFixedValues 断言盖章会盖上 kind / priceBasis / note / 标签 / 默认粒度 / 默认币种。
func TestStampSetsFixedValues(t *testing.T) {
	q, err := Stamp(Quote{}, channelid.QunarLowprice)
	if err != nil {
		t.Fatalf("盖章失败：%v", err)
	}
	if q.Channel != channelid.QunarLowprice {
		t.Errorf("channel = %q，期望 %q", q.Channel, channelid.QunarLowprice)
	}
	if q.ChannelLabel != "去哪儿低价库" {
		t.Errorf("channelLabel = %q，期望 %q", q.ChannelLabel, "去哪儿低价库")
	}
	if q.Kind != KindRouteMin {
		t.Errorf("kind = %q，期望 %q", q.Kind, KindRouteMin)
	}
	if q.PriceBasis != PriceBasisTaxExcluded {
		t.Errorf("priceBasis = %q，期望 %q", q.PriceBasis, PriceBasisTaxExcluded)
	}
	if q.Note != "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高" {
		t.Errorf("note = %q，期望逐字 %q", q.Note, "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高")
	}
	if q.DetailLevel != DetailLevelLowest {
		t.Errorf("detailLevel = %q，期望 %q", q.DetailLevel, DetailLevelLowest)
	}
	if q.Currency != CurrencyCNY {
		t.Errorf("currency = %q，期望 %q", q.Currency, CurrencyCNY)
	}
}

// TestNewQuote 断言便捷构造函数自动盖章并填 CNY 与成人 1 人。
func TestNewQuote(t *testing.T) {
	q, err := NewQuote(channelid.FliggyDomestic, "2026-12-20", 28000)
	if err != nil {
		t.Fatalf("构造失败：%v", err)
	}
	if q.TotalCents != 28000 {
		t.Errorf("totalCents = %d，期望 28000", q.TotalCents)
	}
	if q.Date != "2026-12-20" {
		t.Errorf("date = %q，期望 2026-12-20", q.Date)
	}
	if q.Currency != CurrencyCNY {
		t.Errorf("currency = %q，期望 %q", q.Currency, CurrencyCNY)
	}
	if q.Passenger.Adult != 1 {
		t.Errorf("passenger.adult = %d，期望 1", q.Passenger.Adult)
	}
	if q.Kind != KindFlightDetail {
		t.Errorf("kind = %q，期望 %q", q.Kind, KindFlightDetail)
	}
	if q.PriceBasis != ExpectedFliggyDomesticPriceBasis() {
		t.Errorf("priceBasis = %q，期望 %q", q.PriceBasis, ExpectedFliggyDomesticPriceBasis())
	}
	if q.Note == "" {
		t.Errorf("note 不能为空")
	}
	// 票价 + 税 = 总价 必须成立（容差 1 分）。
	if err := CheckTotalConsistent(q.FareCents, q.TaxCents, q.TotalCents); err != nil {
		t.Errorf("票价与税费之和对不上总价：%v", err)
	}
}
