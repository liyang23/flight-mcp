package price

import (
	"os"
	"strings"
	"testing"

	"flight-mcp/internal/channelid"
)

// 本文件是 **去哪儿低价库（qunar_lowprice）** 的口径契约测试：把「去哪儿低价库含税口径」这条唯一判据
// 锁死 —— 结论文档（docs/qunar-lowprice-price-basis.md）与常量表（internal/price/basis.go）
// 必须一致，comparable 必须且只能由唯一公式推导。
//
// 与去哪儿列表那份（basis_qunarlist_step3_test.go）、飞猪国内那份（basis_fliggy_step3_test.go）
// 同形，但**不可互相替代**：三个渠道各有各的落点（文档路径 / 结论行 / 未确证项），
// 任一边漏改，本文件都会红。
//
// 铁律：
//   - comparable 的公式只在 EvaluateComparable 一处实现（PRD §3.2 / AC-2.10），
//     本文件只断言它，不重新实现它；
//   - 口径未实测确证 ⇒ priceBasis = tax_unknown 且 comparable = false；
//   - 确证为含税 ⇒ priceBasis = tax_included 且 comparable 仍由公式决定
//     （AC-2.13 的可切换契约）。
//
// **当前档位（2026-12-08 建落点时）**：结论行写「含税」，与常量表现值 `tax_included` 一致
// ⇒ **建落点这一步对外口径零变化**。但「含税」这一取值的**证据强度是未确证**
// （F6 开放中，见 docs/qunar-lowprice-price-basis.md 的「结论」段与未确证清单）；
// 本文件锁的是「文档 ↔ 常量表」的**一致性**，不是「证据强度」—— 后者由文档正文承载。
//
// **确证 ≠ 可比**：低价库是航线级聚合价（kind = route_min），公式只认
// `flight_detail` + `tax_included` ⇒ 即便 priceBasis 是 tax_included，comparable 仍恒为 false。

// qunarLowpriceStep3Note 是去哪儿低价库的固定口径文案（**逐字断言，不得改写**）。
//
// 与 PRD §3.2 表 `qunar_lowprice` 行逐字一致。
const qunarLowpriceStep3Note = "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高"

// TestQunarLowpriceBasisDocIsTheBackfillTarget 断言结论文档存在、可被机器解析，
// 且解析结果与常量表一致（文档改了、常量没改，或反过来，测试都会红）。
func TestQunarLowpriceBasisDocIsTheBackfillTarget(t *testing.T) {
	raw, err := os.ReadFile(QunarLowpricePriceBasisDocPath)
	if err != nil {
		t.Fatalf("读取结论文档 %s 失败：%v（建落点后必须落这个文件）", QunarLowpricePriceBasisDocPath, err)
	}
	b, ok := BasisOf(channelid.QunarLowprice)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.QunarLowprice)
	}
	derived := parsePriceBasisConclusion(raw)
	if derived != b.PriceBasis {
		t.Errorf("%s：文档推导出的 priceBasis = %q，常量表里是 %q，两者必须一致"+
			"（改了结论文档就要同步改常量表，反之亦然）",
			channelid.QunarLowprice, derived, b.PriceBasis)
	}
	if derived != ExpectedQunarLowpricePriceBasis() {
		t.Errorf("%s：文档推导值 = %q，公开的推导函数返回 %q，两者必须一致",
			channelid.QunarLowprice, derived, ExpectedQunarLowpricePriceBasis())
	}
	if got, want := QunarLowpricePriceBasisConfirmed(), derived != PriceBasisTaxUnknown; got != want {
		t.Errorf("%s：QunarLowpricePriceBasisConfirmed = %v，期望 %v（判不出来（tax_unknown）才是未确证；"+
			"确证为含税或不含税都算已确证）",
			channelid.QunarLowprice, got, want)
	}
}

// TestQunarLowpriceBasisDocDeclaresEverything 断言结论文档把该讲的都讲了：
// 价格来源、对外取值、跨渠道比价规则、未确证项与验证方法、唯一公式。
//
// 目的是防止文档被写成「含税」这种含糊说法（PRD §3.3 的调度硬要求）。
func TestQunarLowpriceBasisDocDeclaresEverything(t *testing.T) {
	raw, err := os.ReadFile(QunarLowpricePriceBasisDocPath)
	if err != nil {
		t.Fatalf("读取结论文档失败：%v", err)
	}
	text := string(raw)
	required := []struct {
		marker string
		why    string
	}{
		{"asyncResultMap", "必须说明对外总价取自上游响应的哪个键"},
		{"flightCode", "必须说明请求/响应的主键形态"},
		{"tax_included", "必须写出对外的 priceBasis 取值"},
		{"未确证", "未实测确证的部分必须逐条写「未确证」"},
		{"验证方法", "未确证项必须给出验证方法"},
		{"comparable", "必须写清跨渠道比价规则"},
		{"priceBreakdownKnown", "必须写清拿不到票面/税拆分时的对外约定"},
		{ComparableFormula, "文档里的公式必须与代码里的唯一公式逐字一致"},
	}
	for _, r := range required {
		if !strings.Contains(text, r.marker) {
			t.Errorf("结论文档里没有 %q —— %s", r.marker, r.why)
		}
	}
}

// TestQunarLowpriceBasisConclusionIsExplicit 断言结论行是可机器判定的写法。
//
// 判定规则：文档里第一个「结论 + 冒号 + 取值」的行即为准；该行必须落在
// 「含税 / 不含税 / 未知 / 无法确证」之一，不允许含糊表述。
func TestQunarLowpriceBasisConclusionIsExplicit(t *testing.T) {
	raw, err := os.ReadFile(QunarLowpricePriceBasisDocPath)
	if err != nil {
		t.Fatalf("读取结论文档失败：%v", err)
	}
	m := priceBasisConclusionRe.FindSubmatch(raw)
	if m == nil {
		t.Fatalf("结论文档里没有可识别的结论行" +
			"（必须形如「结论：含税 / 结论：不含税 / 结论：未知 / 结论：无法确证」）")
	}
	got := string(m[1])
	switch got {
	case "含税", "不含税", "未知", "无法确证":
	default:
		t.Errorf("结论行取值 = %q，不是四种允许值之一", got)
	}
	// 当前档位：结论行与常量表现值一致（**tax_excluded** —— 2026-12-09 三轮取证后
	// 由 owner 拍板判「不含税」），且「结论」必须是**第一个**匹配行 ——
	// 否则文档里靠前的说明文字会顶掉结论行。
	if got != "不含税" {
		t.Errorf("结论行取值 = %q，期望 %q（当前档位：结论行与常量表现值 tax_excluded 一致）",
			got, "不含税")
	}
}

// TestQunarLowpriceBasisCurrentStateIsTaxExcluded 锁住**当前**状态：
// 结论行「不含税」⇒ 常量表 priceBasis = tax_excluded、taxConfirmed = true、kind = route_min。
//
// 这条是「可切换契约」的当前档位：实测判定出分支后，改文档结论行 + 改常量表 + 改这一条，
// 三处必须一起改；任何一处漏改，契约测试都会红。
func TestQunarLowpriceBasisCurrentStateIsTaxExcluded(t *testing.T) {
	b, ok := BasisOf(channelid.QunarLowprice)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.QunarLowprice)
	}
	if b.PriceBasis != PriceBasisTaxExcluded {
		t.Errorf("%s：当前 priceBasis = %q，期望 %q（2026-12-09 三轮取证后判「不含税」）",
			channelid.QunarLowprice, b.PriceBasis, PriceBasisTaxExcluded)
	}
	if !b.TaxConfirmed {
		t.Errorf("%s：当前 taxConfirmed = false，但结论行给出的是「不含税」", channelid.QunarLowprice)
	}
	if b.Note != qunarLowpriceStep3Note {
		t.Errorf("%s：note = %q，期望逐字 %q", channelid.QunarLowprice, b.Note, qunarLowpriceStep3Note)
	}
	if b.Kind != KindRouteMin {
		t.Errorf("%s：kind = %q，期望 %q", channelid.QunarLowprice, b.Kind, KindRouteMin)
	}
	// comparable 当前必须为 false（由公式推出，见下一条）——**确证 ≠ 可比**：
	// 低价库是航线级聚合价（route_min），公式只认 flight_detail ⇒ 即便含税也不可比。
	if BasisComparable(channelid.QunarLowprice) {
		t.Errorf("%s：当前 comparable 必须是 false（kind = route_min，公式只认 flight_detail + tax_included）",
			channelid.QunarLowprice)
	}
}

// TestQunarLowpriceComparableComesFromFormulaOnly 断言 comparable 只有一处实现：
//
//   - 公式只在 EvaluateComparable 里（PRD §3.2 / AC-2.10），本文件不重写它；
//   - BasisComparable 与 QuoteComparable 都走它，三者结果必须一致；
//   - Quote 结构体里**没有** comparable 字段 ⇒ 不可能被手写赋值（只能推导）。
//
// 同时锁住「可切换」的行为：只有 flight_detail + tax_included 才推出 true。
func TestQunarLowpriceComparableComesFromFormulaOnly(t *testing.T) {
	b, ok := BasisOf(channelid.QunarLowprice)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.QunarLowprice)
	}

	// 公式唯一性：按渠道查表 == 按公式求值。
	if got, want := BasisComparable(channelid.QunarLowprice),
		EvaluateComparable(b.Kind, b.PriceBasis); got != want {
		t.Errorf("%s：BasisComparable = %v，与公式求值 %v 不一致", channelid.QunarLowprice, got, want)
	}

	// 按报价判定也必须走同一套规则。
	stamped, err := Stamp(Quote{Passenger: Passenger{Adult: 1}}, channelid.QunarLowprice)
	if err != nil {
		t.Fatalf("盖章失败：%v", err)
	}
	if got, want := QuoteComparable(stamped), BasisComparable(channelid.QunarLowprice); got != want {
		t.Errorf("%s：QuoteComparable = %v，与 BasisComparable = %v 不一致",
			channelid.QunarLowprice, got, want)
	}

	// Quote 里不得存在 comparable 字段：可比性只能推导，不能赋值。
	// （探查函数 comparableFieldOfQuote 定义在 basis_fliggy_step3_test.go，同包共用。）
	if field, ok := comparableFieldOfQuote(); ok {
		t.Errorf("price.Quote 上存在字段 %q：可比性必须只能由公式推导，不允许手写赋值", field)
	}

	// 粒度差异是结构性的：route_min 无论口径如何都不可比。
	if EvaluateComparable(KindRouteMin, PriceBasisTaxIncluded) {
		t.Errorf("kind = %q 且 priceBasis = %q 时 comparable 必须为 false（公式要求 flight_detail —— **因粒度**，与税口径无关）",
			KindRouteMin, PriceBasisTaxIncluded)
	}
	// 可比的那一格必须是 flight_detail + tax_included。
	if !EvaluateComparable(KindFlightDetail, PriceBasisTaxIncluded) {
		t.Errorf("flight_detail + %q 时公式必须推出 comparable = true（AC-2.13）", PriceBasisTaxIncluded)
	}
	// ⚠️ **v1.18**：公式第二条件改成「口径已确证」⇒ flight_detail + tax_excluded **也可比**。
	// 低价库之所以仍不可比，靠的是 **kind = route_min**（粒度），不是税口径。
	if !EvaluateComparable(KindFlightDetail, PriceBasisTaxExcluded) {
		t.Errorf("flight_detail + %q 时公式必须推出 comparable = true（口径已确证即可比）", PriceBasisTaxExcluded)
	}
}

// TestQunarLowpriceQuoteCarriesTheBasis 断言盖章后的报价带着该渠道的固定口径值，
// 且 note 是 PRD §3.2 的逐字文案（不得自造措辞）。
func TestQunarLowpriceQuoteCarriesTheBasis(t *testing.T) {
	q, err := NewQuote(channelid.QunarLowprice, "2026-12-21", 33000)
	if err != nil {
		t.Fatalf("构造报价失败：%v", err)
	}
	if q.PriceBasis != ExpectedQunarLowpricePriceBasis() {
		t.Errorf("priceBasis = %q，期望 %q（随结论文档切换）",
			q.PriceBasis, ExpectedQunarLowpricePriceBasis())
	}
	if q.Note != qunarLowpriceStep3Note {
		t.Errorf("note = %q，期望逐字 %q", q.Note, qunarLowpriceStep3Note)
	}
	if q.Kind != KindRouteMin {
		t.Errorf("kind = %q，期望 %q", q.Kind, KindRouteMin)
	}
	if q.Currency != CurrencyCNY {
		t.Errorf("currency = %q，期望 CNY", q.Currency)
	}
	if q.Passenger.Adult != 1 {
		t.Errorf("adult = %d，期望 1", q.Passenger.Adult)
	}
	if QuoteComparable(q) {
		t.Errorf("航线级聚合价的报价不得可比（kind = route_min ⇒ comparable 必须为 false）")
	}
}
