package price

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"flight-mcp/internal/channelid"
)

// 本文件是 **Step 3（飞猪国内）** 的口径契约测试：把「飞猪国内含税口径」这条唯一判据
// 锁死 —— 结论文档（docs/fliggy-price-basis.md）与常量表（internal/price/basis.go）
// 必须一致，comparable 必须且只能由唯一公式推导。
//
// 铁律：
//   - comparable 的公式只在 EvaluateComparable 一处实现（PRD §3.2 / AC-2.10），
//     本文件只断言它，不重新实现它；
//   - 口径未实测确证 ⇒ priceBasis = tax_unknown 且 comparable = false；
//     确证为含税 ⇒ priceBasis = tax_included 且 comparable 由公式自动变 true
//     （AC-2.13 的可切换契约）。

// fliggyDomesticStep3UnconfirmedNote 是飞猪国内「口径未实测确证」状态下的固定文案。
//
// 与 basis_step1_test.go 里的同名常量一致（PRD §3.2 逐字文案）。
//
// ⚠️ **这是「未确证档位」的基准文案，不要跟着口径回填一起改** ——
// 它的作用是「口径一旦确证，note 必须换掉、不许继续用这句」。
const fliggyDomesticStep3UnconfirmedNote = "飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价"

// fliggyDomesticStep3ConfirmedNote 是飞猪国内「口径已实测确证为不含税」状态下的固定文案。
//
// 与 basis_step1_test.go 里的同名常量一致（PRD §3.2 逐字文案）。
const fliggyDomesticStep3ConfirmedNote = "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减"

// TestFliggyDomesticBasisDocIsTheBackfillTarget 断言结论文档存在、可被机器解析，
// 且解析结果与常量表一致（文档改了、常量没改，或反过来，测试都会红）。
func TestFliggyDomesticBasisDocIsTheBackfillTarget(t *testing.T) {
	raw, err := os.ReadFile(FliggyPriceBasisDocPath)
	if err != nil {
		t.Fatalf("读取结论文档 %s 失败：%v（Step 3 必须落这个文件）", FliggyPriceBasisDocPath, err)
	}
	b, ok := BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}
	derived := parsePriceBasisConclusion(raw)
	if derived != b.PriceBasis {
		t.Errorf("%s：文档推导出的 priceBasis = %q，常量表里是 %q，两者必须一致"+
			"（改了结论文档就要同步改常量表，反之亦然）",
			channelid.FliggyDomestic, derived, b.PriceBasis)
	}
	if derived != ExpectedFliggyDomesticPriceBasis() {
		t.Errorf("%s：文档推导值 = %q，公开的推导函数返回 %q，两者必须一致",
			channelid.FliggyDomestic, derived, ExpectedFliggyDomesticPriceBasis())
	}
	if got, want := FliggyPriceBasisConfirmed(), derived != PriceBasisTaxUnknown; got != want {
		t.Errorf("%s：FliggyPriceBasisConfirmed = %v，期望 %v（结论不为 tax_unknown 即为「已确证」）",
			channelid.FliggyDomestic, got, want)
	}
}

// TestFliggyDomesticBasisDocDeclaresEverything 断言结论文档把该讲的都讲了：
// 三个价格字段的关系、对外取值、跨渠道比价规则、未确证项与验证方法、唯一公式。
//
// 目的是防止文档被写成「含税」这种含糊说法（PRD §3.3 脚注 ① / 调度硬要求）。
func TestFliggyDomesticBasisDocDeclaresEverything(t *testing.T) {
	raw, err := os.ReadFile(FliggyPriceBasisDocPath)
	if err != nil {
		t.Fatalf("读取结论文档失败：%v", err)
	}
	text := string(raw)
	required := []struct {
		marker string
		why    string
	}{
		{"price", "必须说明 price 字段的含义与含税与否"},
		{"ticketPrice", "必须说明 ticketPrice 字段的含义与含税与否"},
		{"buildPrice", "必须说明 buildPrice 字段的含义（航司舱位基准价、不含附加费）"},
		{"tax_unknown", "必须写出对外的 priceBasis 取值"},
		{"未确证", "未实测确证的部分必须逐条写「未确证」"},
		{"验证方法", "未确证项必须给出验证方法"},
		{"comparable", "必须写清跨渠道比价规则"},
		{ComparableFormula, "文档里的公式必须与代码里的唯一公式逐字一致"},
	}
	for _, r := range required {
		if !strings.Contains(text, r.marker) {
			t.Errorf("结论文档里没有 %q —— %s", r.marker, r.why)
		}
	}
}

// TestFliggyDomesticBasisConclusionIsExplicit 断言结论行是可机器判定的写法。
//
// 判定规则：文档里第一个「结论 + 冒号 + 取值」的行即为准；该行必须落在
// 「含税 / 不含税 / 未知 / 无法确证」之一，不允许含糊表述。
func TestFliggyDomesticBasisConclusionIsExplicit(t *testing.T) {
	raw, err := os.ReadFile(FliggyPriceBasisDocPath)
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
}

// TestFliggyDomesticBasisCurrentStateIsConfirmedTaxExcluded 锁住**当前**状态：
// 口径已实测确证为「不含税」。
//
// 这条是「可切换契约」的当前档位：2026-12-12 之前是「未确证」档位；
// 实测确证后，**改文档结论行 + 改常量表 + 改这一条**，三处必须一起改；
// 任何一处漏改，契约测试都会红。
func TestFliggyDomesticBasisCurrentStateIsConfirmedTaxExcluded(t *testing.T) {
	b, ok := BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}
	if b.PriceBasis != PriceBasisTaxExcluded {
		t.Errorf("%s：当前 priceBasis = %q，期望 %q（2026-12-12 实测确证为不含税）",
			channelid.FliggyDomestic, b.PriceBasis, PriceBasisTaxExcluded)
	}
	if !b.TaxConfirmed {
		t.Errorf("%s：当前 taxConfirmed = false，但口径已实测确证", channelid.FliggyDomestic)
	}
	if b.Note != fliggyDomesticStep3ConfirmedNote {
		t.Errorf("%s：note = %q，期望逐字 %q", channelid.FliggyDomestic, b.Note, fliggyDomesticStep3ConfirmedNote)
	}
	if b.Note == fliggyDomesticStep3UnconfirmedNote {
		t.Errorf("%s：口径已确证，note 不得继续用「未实测确证」档位的文案", channelid.FliggyDomestic)
	}
	if b.Kind != KindFlightDetail {
		t.Errorf("%s：kind = %q，期望 %q", channelid.FliggyDomestic, b.Kind, KindFlightDetail)
	}
	// comparable 当前必须为 false（由公式推出，见下一条）——
	// **确证 ≠ 可比**：公式只认 tax_included，tax_excluded 一律不可比。
	if !BasisComparable(channelid.FliggyDomestic) {
		t.Errorf("%s：当前 comparable 必须是 true（明细级 + 口径已确证；v1.18 起公式第二条件是「口径已确证」）",
			channelid.FliggyDomestic)
	}
}

// TestFliggyDomesticComparableComesFromFormulaOnly 断言 comparable 只有一处实现：
//
//   - 公式只在 EvaluateComparable 里（PRD §3.2 / AC-2.10），本文件不重写它；
//   - BasisComparable 与 QuoteComparable 都走它，三者结果必须一致；
//   - Quote 结构体里**没有** comparable 字段 ⇒ 不可能被手写赋值（只能推导）。
//
// 同时锁住「可切换」的行为：口径切成 tax_included 后，comparable 由公式自动变 true。
func TestFliggyDomesticComparableComesFromFormulaOnly(t *testing.T) {
	b, ok := BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}

	// 公式唯一性：按渠道查表 == 按公式求值。
	if got, want := BasisComparable(channelid.FliggyDomestic),
		EvaluateComparable(b.Kind, b.PriceBasis); got != want {
		t.Errorf("%s：BasisComparable = %v，与公式求值 %v 不一致", channelid.FliggyDomestic, got, want)
	}

	// 按报价判定也必须走同一套规则。
	stamped, err := Stamp(Quote{Passenger: Passenger{Adult: 1}}, channelid.FliggyDomestic)
	if err != nil {
		t.Fatalf("盖章失败：%v", err)
	}
	if got, want := QuoteComparable(stamped), BasisComparable(channelid.FliggyDomestic); got != want {
		t.Errorf("%s：QuoteComparable = %v，与 BasisComparable = %v 不一致",
			channelid.FliggyDomestic, got, want)
	}

	// Quote 里不得存在 comparable 字段：可比性只能推导，不能赋值。
	if field, ok := comparableFieldOfQuote(); ok {
		t.Errorf("price.Quote 上存在字段 %q：可比性必须只能由公式推导，不允许手写赋值", field)
	}

	// 可切换：确证为含税后（只改常量表的 priceBasis），comparable 必须由公式自动变 true。
	confirmed := b
	confirmed.PriceBasis = PriceBasisTaxIncluded
	if !EvaluateComparable(confirmed.Kind, confirmed.PriceBasis) {
		t.Errorf("口径切到 %q 后，公式必须推出 comparable = true（AC-2.13）", PriceBasisTaxIncluded)
	}
	if !EvaluateComparable(confirmed.Kind, PriceBasisTaxExcluded) {
		t.Errorf("口径为 %q 时 comparable 必须为 true（v1.18：公式第二条件是「口径已确证」）", PriceBasisTaxExcluded)
	}
}

// TestFliggyDomesticQuoteCarriesTheBasis 断言盖章后的报价带着该渠道的固定口径值，
// 且 note 是 PRD §3.2 的逐字文案（不得自造措辞）。
func TestFliggyDomesticQuoteCarriesTheBasis(t *testing.T) {
	q, err := NewQuote(channelid.FliggyDomestic, "2026-12-21", 33000)
	if err != nil {
		t.Fatalf("构造报价失败：%v", err)
	}
	if q.PriceBasis != ExpectedFliggyDomesticPriceBasis() {
		t.Errorf("priceBasis = %q，期望 %q（随结论文档切换）",
			q.PriceBasis, ExpectedFliggyDomesticPriceBasis())
	}
	if q.Note != fliggyDomesticStep3ConfirmedNote {
		t.Errorf("note = %q，期望逐字 %q", q.Note, fliggyDomesticStep3ConfirmedNote)
	}
	if q.Kind != KindFlightDetail {
		t.Errorf("kind = %q，期望 %q", q.Kind, KindFlightDetail)
	}
	if q.Currency != CurrencyCNY {
		t.Errorf("currency = %q，期望 CNY", q.Currency)
	}
	if q.Passenger.Adult != 1 {
		t.Errorf("adult = %d，期望 1", q.Passenger.Adult)
	}
	if !QuoteComparable(q) {
		t.Errorf("口径已确证为不含税时报价必须可比（v1.18：公式第二条件是「口径已确证」）")
	}
}

// comparableFieldOfQuote 探查 price.Quote 上有没有可比性字段。
//
// 返回字段名与是否存在；这是「comparable 只有一处实现」这条约束的机械兜底：
// 一旦有人给 Quote 加了 comparable 字段，这条测试立刻红。
func comparableFieldOfQuote() (string, bool) {
	t := reflect.TypeOf(Quote{})
	for i := 0; i < t.NumField(); i++ {
		name := t.Field(i).Name
		if strings.Contains(strings.ToLower(name), "comparable") {
			return name, true
		}
	}
	return "", false
}
