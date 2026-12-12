package price_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// 本文件是 L1/L2 批次（内部纯函数契约）的 L1 新增用例（price 侧）：
// **price 的口径常量表 ↔ docs/step1-symbol-inventory.md §3 口径对照表逐条对齐**。
//
// 覆盖用例：L1 新增「渠道能力表 ↔ 清单 §3」（用例集里暂无对应 TC，故本条在报告里单列为 L1 新增）。
//
// 与 L0（internal/price/ac2_l0_test.go）的分工：
//   - L0 守的是「reference/channel-facts.yaml ↔ price 包」的逐字一致性（事实侧 ↔ 实现侧）；
//   - 本文件守的是「清单 §3 / PRD §3.2 ↔ price 包 + channel 包」的口径一致性（口径侧 ↔ 实现侧）。
//
// 口径来源：
//   - docs/step1-symbol-inventory.md §3「渠道 → kind / priceBasis / comparable 对照表」—— 期望值表；
//   - PRD §3.2「各渠道的四个固定值」—— note 逐字文案的权威；
//   - PRD §3.2 / AC-2.10 —— comparable 的唯一公式。
//
// 命名与包约定（与研发同目录并存，函数名与包级标识符互不冲突）：
//   - 本文件用外部测试包 package price_test（同目录的 ac2_l0_test.go 也是外部测试包，
//     包级标识符一律加 l1 前缀避免重名）；研发的内包测试 package price 并存；
//   - L1 一律用 TestL1_ 前缀，文件名 *_l1_test.go。
//
// 铁律：纯函数，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用 SENTINEL_* 假值，不构造、不读取、不断言任何真实凭证。

// l1PriceRow 是「清单 §3 的一个渠道行」的期望值（逐字抄自 §3 表）。
type l1PriceRow struct {
	id           channelid.ID
	label        string
	kind         price.Kind
	basis        price.PriceBasis
	comparable   bool
	detail       price.DetailLevel
	note         string
	taxConfirmed bool
}

// l1PriceRows 是清单 §3 的五行期望值（顺序与 channelid.All() 一致）。
var l1PriceRows = []l1PriceRow{
	{
		id:           channelid.QunarLowprice,
		label:        "去哪儿低价库",
		kind:         price.KindRouteMin,
		basis:        price.PriceBasisTaxExcluded,
		comparable:   false,
		detail:       price.DetailLevelLowest,
		note:         "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高",
		taxConfirmed: true,
	},
	{
		id:           channelid.QunarList,
		label:        "去哪儿列表",
		kind:         price.KindFlightDetail,
		basis:        price.PriceBasisTaxExcluded,
		comparable:   true,
		detail:       price.DetailLevelList,
		note:         "来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低",
		taxConfirmed: true,
	},
	{
		id:           channelid.FliggyDomestic,
		label:        "飞猪国内",
		kind:         price.KindFlightDetail,
		basis:        price.PriceBasisTaxExcluded,
		comparable:   true,
		detail:       price.DetailLevelList,
		note:         "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减",
		taxConfirmed: true,
	},
	{
		id:           channelid.FliggyIntlCalendar,
		label:        "飞猪国际日历",
		kind:         price.KindRouteMin,
		basis:        price.PriceBasisTaxIncluded,
		comparable:   false,
		detail:       price.DetailLevelCalendar,
		note:         "日期粒度最低价，无起降时刻，仅供国际线日期级比价",
		taxConfirmed: true,
	},
	{
		id:           channelid.FliggyIntlDetail,
		label:        "飞猪国际明细",
		kind:         price.KindFlightDetail,
		basis:        price.PriceBasisTaxIncluded,
		comparable:   true,
		detail:       price.DetailLevelList,
		note:         "国际线明细级报价（fixture 回放口径）",
		taxConfirmed: true,
	},
}

// l1FormulaRe 解析 price.ComparableFormula 的受限语法：
//
//	comparable = (kind == flight_detail && priceBasis != tax_unknown)
//
// ⚠️ **v1.18**：第二条件既可能是 `==` 也可能是 `!=`（公式的第二条件由
// 「必须含税」改成「口径已确证」）⇒ 正则与求值器都要认这两种写法。
var l1FormulaRe = regexp.MustCompile(`^comparable\s*=\s*\(\s*(\w+)\s*==\s*(\w+)\s*&&\s*(\w+)\s*(==|!=)\s*(\w+)\s*\)$`)

// l1EvalFormula 按公式字符串本身求值 comparable（不依赖实现侧的 EvaluateComparable，
// 这样才能证明「常量字符串」与「实现行为」说的是同一件事）。
func l1EvalFormula(formula string, kind price.Kind, basis price.PriceBasis) (bool, error) {
	m := l1FormulaRe.FindStringSubmatch(strings.TrimSpace(formula))
	if m == nil {
		return false, fmt.Errorf("公式 %q 不符合受限语法", formula)
	}
	kindVar, kindVal, basisVar, op, basisVal := m[1], m[2], m[3], m[4], m[5]
	if kindVar != "kind" || basisVar != "priceBasis" {
		return false, fmt.Errorf("公式 %q 的变量名不是 kind / priceBasis", formula)
	}
	basisOK := string(basis) == basisVal
	if op == "!=" {
		basisOK = !basisOK
	}
	return string(kind) == kindVal && basisOK, nil
}

// TestL1_PriceBasisTableMatchesInventoryS3 覆盖 L1 新增「渠道能力表 ↔ 清单 §3」（price 侧）：
// price.BasisOf() / price.AllBases() 的逐渠道取值必须与 §3 表逐字一致。
func TestL1_PriceBasisTableMatchesInventoryS3(t *testing.T) {
	for _, row := range l1PriceRows {
		t.Run(row.id.String(), func(t *testing.T) {
			basis, ok := price.BasisOf(row.id)
			if !ok {
				t.Fatalf("price.BasisOf(%q) 没有取到口径常量", row.id)
			}
			if basis.Channel != row.id {
				t.Errorf("basis.Channel = %q，期望 %q", basis.Channel, row.id)
			}
			if basis.Label != row.label {
				t.Errorf("basis.Label = %q，期望 %q（§3 表）", basis.Label, row.label)
			}
			if basis.Kind != row.kind {
				t.Errorf("basis.Kind = %q，期望 %q（§3 表）", basis.Kind, row.kind)
			}
			if basis.PriceBasis != row.basis {
				t.Errorf("basis.PriceBasis = %q，期望 %q（§3 表）", basis.PriceBasis, row.basis)
			}
			if basis.DefaultDetailLevel != row.detail {
				t.Errorf("basis.DefaultDetailLevel = %q，期望 %q（§3 表）", basis.DefaultDetailLevel, row.detail)
			}
			if basis.Note != row.note {
				t.Errorf("basis.Note = %q，期望 PRD §3.2 原文 %q", basis.Note, row.note)
			}
			if basis.TaxConfirmed != row.taxConfirmed {
				t.Errorf("basis.TaxConfirmed = %v，期望 %v（§3 表：未确证时 priceBasis 必须是 tax_unknown）",
					basis.TaxConfirmed, row.taxConfirmed)
			}
			// 未确证含税口径时，priceBasis 必须是 tax_unknown（不得用 tax_excluded 兜底）。
			if !basis.TaxConfirmed && basis.PriceBasis != price.PriceBasisTaxUnknown {
				t.Errorf("%s 的含税口径未确证，priceBasis 必须是 tax_unknown，实际 %q", row.id, basis.PriceBasis)
			}
		})
	}
}

// TestL1_PriceAllBasesCoversAllChannelsInStableOrder 覆盖：AllBases() 覆盖全部五个渠道，
// 顺序稳定（与 channelid.All() 一致），且返回副本（调用方改不动内部表）。
func TestL1_PriceAllBasesCoversAllChannelsInStableOrder(t *testing.T) {
	bases := price.AllBases()
	if len(bases) != len(l1PriceRows) {
		t.Fatalf("AllBases() 返回 %d 条，期望 %d 条", len(bases), len(l1PriceRows))
	}
	for i, row := range l1PriceRows {
		if bases[i].Channel != row.id {
			t.Errorf("AllBases()[%d].Channel = %q，期望 %q（顺序必须与 channelid.All() 一致）", i, bases[i].Channel, row.id)
		}
	}
	if !reflect.DeepEqual(channelid.All(), []channelid.ID{
		channelid.QunarLowprice, channelid.QunarList, channelid.FliggyDomestic,
		channelid.FliggyIntlCalendar, channelid.FliggyIntlDetail,
	}) {
		t.Error("channelid.All() 的登记顺序变了，用例里的顺序期望需要同步更新（先确认这是有意改动）")
	}

	// 返回副本：改副本不得影响内部表。
	mutated := price.AllBases()
	mutated[0].Label = "SENTINEL_MUTATED_LABEL"
	mutated[0].Kind = price.KindUnknown
	again := price.AllBases()
	if again[0].Label == "SENTINEL_MUTATED_LABEL" {
		t.Error("AllBases() 返回的必须是副本：改副本不得污染内部常量表")
	}
	if again[0].Kind == price.KindUnknown {
		t.Error("AllBases() 返回的必须是副本：改副本不得污染内部常量表")
	}
}

// TestL1_PriceComparableFormulaConstantIsTheOnlySource 覆盖 L1 新增 ①：
// 常量 price.ComparableFormula 的字符串按其字面求值，必须与 price.EvaluateComparable
// 与 price.BasisComparable 三者完全一致。
func TestL1_PriceComparableFormulaConstantIsTheOnlySource(t *testing.T) {
	const wantFormula = "comparable = (kind == flight_detail && priceBasis != tax_unknown)"
	if price.ComparableFormula != wantFormula {
		t.Errorf("price.ComparableFormula = %q，期望 PRD §3.2 / AC-2.10 的 %q", price.ComparableFormula, wantFormula)
	}

	for _, row := range l1PriceRows {
		t.Run(row.id.String(), func(t *testing.T) {
			byConstant, err := l1EvalFormula(price.ComparableFormula, row.kind, row.basis)
			if err != nil {
				t.Fatalf("公式求值失败：%v", err)
			}
			byFunc := price.EvaluateComparable(row.kind, row.basis)
			if byConstant != byFunc {
				t.Errorf("公式字符串求值 %v 与 EvaluateComparable %v 不一致", byConstant, byFunc)
			}
			if byFunc != row.comparable {
				t.Errorf("EvaluateComparable(%q, %q) = %v，期望 §3 表的 %v", row.kind, row.basis, byFunc, row.comparable)
			}
			if got := price.BasisComparable(row.id); got != row.comparable {
				t.Errorf("price.BasisComparable(%q) = %v，期望 §3 表的 %v", row.id, got, row.comparable)
			}
			if got := price.BasisComparable(row.id); got != byFunc {
				t.Errorf("按渠道查表 %v 与公式求值 %v 不一致（口径只写一处）", got, byFunc)
			}
		})
	}
}

// TestL1_PriceEnumsAreClosed 覆盖 L1 新增 ④：
// kind / priceBasis / detailLevel 的取值集合封闭，不得出现第四种写法。
func TestL1_PriceEnumsAreClosed(t *testing.T) {
	allowedKind := map[price.Kind]bool{
		price.KindFlightDetail: true,
		price.KindRouteMin:     true,
		price.KindUnknown:      true,
	}
	allowedBasis := map[price.PriceBasis]bool{
		price.PriceBasisTaxIncluded: true,
		price.PriceBasisTaxExcluded: true,
		price.PriceBasisTaxUnknown:  true,
	}
	allowedDetail := map[price.DetailLevel]bool{
		price.DetailLevelList:     true,
		price.DetailLevelLowest:   true,
		price.DetailLevelCalendar: true,
	}

	for _, row := range l1PriceRows {
		t.Run(row.id.String(), func(t *testing.T) {
			if !allowedKind[row.kind] {
				t.Errorf("%s 的 kind = %q，不在枚举 {flight_detail, route_min, unknown} 里", row.id, row.kind)
			}
			if row.kind == price.KindUnknown {
				t.Errorf("%s 的 kind = unknown，出现即视为 bug", row.id)
			}
			if !allowedBasis[row.basis] {
				t.Errorf("%s 的 priceBasis = %q，不在枚举 {tax_included, tax_excluded, tax_unknown} 里", row.id, row.basis)
			}
			if !allowedDetail[row.detail] {
				t.Errorf("%s 的 detailLevel = %q，不在枚举 {list, lowest, calendar} 里", row.id, row.detail)
			}
		})
	}
}

// TestL1_PriceFliggyDomesticBasisMatchesBackfillCriterion 覆盖：飞猪国内的含税口径
// 「回填判据」（ExpectedFliggyDomesticPriceBasis）与常量表必须一致；
// 实测结论文档不存在时按保守取向取 tax_unknown（不得默认猜 tax_excluded）。
func TestL1_PriceFliggyDomesticBasisMatchesBackfillCriterion(t *testing.T) {
	got := price.ExpectedFliggyDomesticPriceBasis()
	basis, ok := price.BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatal("price.BasisOf(fliggy_domestic) 没有取到口径常量")
	}
	if got != basis.PriceBasis {
		t.Errorf("ExpectedFliggyDomesticPriceBasis() = %q，与常量表的 %q 不一致（回填流程要求两者一致）",
			got, basis.PriceBasis)
	}
	if _, err := os.Stat(price.FliggyPriceBasisDocPath); errors.Is(err, fs.ErrNotExist) {
		if got != price.PriceBasisTaxUnknown {
			t.Errorf("实测结论文档 %s 不存在时应当取 tax_unknown（保守取向），实际 %q",
				price.FliggyPriceBasisDocPath, got)
		}
		if price.FliggyPriceBasisConfirmed() {
			t.Error("实测结论文档不存在时不得报告「含税口径已确证」")
		}
	}
	// price.CurrencyCNY 是唯一支持的币种（清单 §1.1 补列的符号）。
	if price.CurrencyCNY != "CNY" {
		t.Errorf("price.CurrencyCNY = %q，期望 CNY", price.CurrencyCNY)
	}
}

// TestL1_PriceTotalDurationMinIsNullable 覆盖 PM 2026-12-05 裁定 ③ 的领域侧：
// 拿不到真实起降时刻（durationKnown == false）时，总时长必须是 nil（未知），
// 不得用 0 顶替——「0 分钟」与「不知道」必须可区分。
//
// 对外的序列化断言在 internal/mcpserver/mcpserver_l2_test.go（null ⇔ nil）。
func TestL1_PriceTotalDurationMinIsNullable(t *testing.T) {
	var q price.Quote
	if q.TotalDurationMin != nil {
		t.Errorf("零值 price.Quote.TotalDurationMin = %v，期望 nil（拿不到时刻时不得用 0 顶替）", q.TotalDurationMin)
	}
	// 编译期保证字段是可空指针（不是 int）。
	var p *int = q.TotalDurationMin
	zero := 0
	q.TotalDurationMin = &zero
	if q.TotalDurationMin == nil || *q.TotalDurationMin != 0 {
		t.Errorf("总时长确实是 0 分钟时必须与 nil（未知）区分得开，实际 %v", q.TotalDurationMin)
	}
	_ = p
}
