package price

import (
	"os"
	"regexp"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
)

// 本文件是全服务唯一的「口径常量表 + 可比性判定」实现处。
//
// PRD v1.3 的硬约束：priceBasis 常量、comparable 判定、cheapest / cheapestAny
// 选取必须共用同一份数据，不得各算一遍。因此：
//
//   - kind / priceBasis / note / 渠道标签 / 默认 detailLevel 只在 bases 里写一次；
//   - comparable 的公式只在 Comparable 里实现一次；
//   - BasisComparable（按渠道查表）与 QuoteComparable（按报价判定）复用同一套规则。
//
// 任何渠道的 comparable 值都不得手改，只能由公式推导（PRD §3.2 / AC-2.10）。

// Basis 是单个渠道的固定口径常量（PRD §3.2「各渠道的四个固定值」）。
type Basis struct {
	// Channel 是渠道标识。
	Channel channelid.ID
	// Label 是渠道中文标签。
	Label string
	// Kind 是报价粒度：flight_detail（明细级）/ route_min（航线级聚合价）。
	Kind Kind
	// PriceBasis 是含税口径。
	PriceBasis PriceBasis
	// Note 是该渠道固定的口径提示文案（逐字断言，不得改写）。
	Note string
	// TaxConfirmed 表示含税口径是否已实测确证；未确证时 PriceBasis 必须是 tax_unknown。
	TaxConfirmed bool
	// DefaultDetailLevel 是该渠道的默认信息粒度。
	DefaultDetailLevel DetailLevel
}

// bases 是 per-channel 口径常量表，顺序稳定（与 channelid.All() 一致）。
//
// 文案与 PRD §3.2 的「各渠道的四个固定值」表逐字一致。
var bases = []Basis{
	{
		Channel:            channelid.QunarLowprice,
		Label:              "去哪儿低价库",
		Kind:               KindRouteMin,
		PriceBasis:         PriceBasisTaxExcluded,
		Note:               "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高",
		TaxConfirmed:       true,
		DefaultDetailLevel: DetailLevelLowest,
	},
	{
		Channel:            channelid.QunarList,
		Label:              "去哪儿列表",
		Kind:               KindFlightDetail,
		PriceBasis:         PriceBasisTaxExcluded,
		Note:               "来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低",
		TaxConfirmed:       true,
		DefaultDetailLevel: DetailLevelList,
	},
	{
		// fliggy_domestic 的含税口径已于 2026-12-12 实测确证为**不含税**：
		// 跨渠道对齐（与已确证是票面价的去哪儿列表价按航班号对齐，85 条样本）
		// ⇒ price 与票面价是同一个量 ⇒ tax_excluded。
		// ⚠️ **v1.18**：公式第二条件改为「口径已确证」后，本渠道 comparable 变 true
		// ⇒ 固定文案里的「不参与最便宜结论」已不成立，逐字切到「与航线级聚合价粒度不同，
		// 不可直接相减」（PRD v1.18 / 规格 v1.15 / `SKILL.md` 三方同步）。
		// ⚠️ **文案里不得出现「同口径」「可直接比较」等宣称等价的措辞**（AC-2.12 的禁词表）
		// ⇒ 「能不能比」不写进固定文案，由 skill 在运行时按实际数据的 `priceBasis` 判断。
		Channel:            channelid.FliggyDomestic,
		Label:              "飞猪国内",
		Kind:               KindFlightDetail,
		PriceBasis:         PriceBasisTaxExcluded,
		Note:               "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减",
		TaxConfirmed:       true,
		DefaultDetailLevel: DetailLevelList,
	},
	{
		// fliggy_intl_calendar 是国际线渠道：延后（不在首批），无直连适配器。
		// 常量表保留它的四个固定值（kind / priceBasis / comparable / note），
		// **取值与文案一字不改** —— 二期接通时直接沿用。
		Channel:            channelid.FliggyIntlCalendar,
		Label:              "飞猪国际日历",
		Kind:               KindRouteMin,
		PriceBasis:         PriceBasisTaxIncluded,
		Note:               "日期粒度最低价，无起降时刻，仅供国际线日期级比价",
		TaxConfirmed:       true,
		DefaultDetailLevel: DetailLevelCalendar,
	},
	{
		Channel:            channelid.FliggyIntlDetail,
		Label:              "飞猪国际明细",
		Kind:               KindFlightDetail,
		PriceBasis:         PriceBasisTaxIncluded,
		Note:               "国际线明细级报价（fixture 回放口径）",
		TaxConfirmed:       true,
		DefaultDetailLevel: DetailLevelList,
	},
}

// basisIndex 是 bases 的索引视图（查表用）。
var basisIndex = func() map[channelid.ID]Basis {
	m := make(map[channelid.ID]Basis, len(bases))
	for _, b := range bases {
		m[b.Channel] = b
	}
	return m
}()

// BasisOf 按渠道标识取该渠道的固定口径常量。
func BasisOf(id channelid.ID) (Basis, bool) {
	b, ok := basisIndex[id]
	return b, ok
}

// AllBases 返回全部渠道的固定口径常量，顺序稳定（返回副本，调用方改不动内部表）。
func AllBases() []Basis {
	out := make([]Basis, len(bases))
	copy(out, bases)
	return out
}

// ComparableFormula 是 comparable 的唯一公式字符串（PRD v1.18 定稿，PRD §3.2 / AC-2.10）。
//
// 它与 reference/channel-facts.yaml 的 meta.comparable_formula 是同一条公式：
// yaml 是事实侧的可读副本，本常量是 Go 侧的事实源，契约测试锁住两者一致。
//
// ⚠️ **v1.18 的口径变更**（owner 2026-12-12 裁「方案 B」）：
// 公式的第二条件由「`priceBasis == tax_included`」改为「**`priceBasis != tax_unknown`**」，
// 判据从「**必须含税**」改成「**口径已实测确证**」。
//
// 为什么要改：首批三条国内渠道的含税口径**现已全部实测确证为「不含税」**
// （`qunar_lowprice` / `qunar_list` / `fliggy_domestic` 全是 `tax_excluded`）⇒
// 旧公式**永不命中** ⇒ 首批的 `cheapest` 结构性为 `null`（**实测结果，不是未完成的缺口**）。
// 而「可比」的真正前提是「**与被比较的报价同口径**」，不是「必须含税」——
// 当所有渠道都是票面价时，它们彼此**本来就是同口径**。
//
// ⚠️ **「同口径」这条约束靠公式表达不出来**（布尔值说不了「相对于谁」）⇒
// 由 `Cheapest` 的**同口径分组**落实（PRD §3.4 前提 2）：只在**同一 `priceBasis`** 的报价里选，
// 不同税口径的报价**不得放进同一个「最便宜」结论**。
const ComparableFormula = "comparable = (kind == flight_detail && priceBasis != tax_unknown)"

// EvaluateComparable 按 ComparableFormula 求值。
//
// 这是全服务唯一一处口径公式实现：按渠道判定、按报价判定、cheapest 与
// cheapestAny 的筛选都走它，不得各写一份。
func EvaluateComparable(kind Kind, priceBasis PriceBasis) bool {
	return kind == KindFlightDetail && priceBasis != PriceBasisTaxUnknown
}

// BasisComparable 按渠道常量表推导该渠道的可比性。
//
// route_min 类渠道（qunar_lowprice、fliggy_intl_calendar）恒 false —— **粒度**不同
// （「某航线当日最低价」与「某条航班价」不是同一个东西），与税口径无关；
// 明细级且口径已确证的渠道（qunar_list、fliggy_domestic 均为 tax_excluded；
// fliggy_intl_detail 为 tax_included）为 true —— 但**是否真的能与别的渠道互比，
// 还要看同一次查询里有没有别的口径组**（见 Cheapest 的同口径分组，PRD §3.4 前提 2）。
func BasisComparable(id channelid.ID) bool {
	b, ok := BasisOf(id)
	if !ok {
		return false
	}
	return EvaluateComparable(b.Kind, b.PriceBasis)
}

// QuoteComparable 判断一条具体报价能否参与跨渠道 cheapest 结论。
//
// 判定只在这里实现一次，与 BasisComparable 共用 EvaluateComparable 的公式；
// 附加条件按 PRD §3.2 的要求「只能让 comparable 更容易为 false，不得更容易为 true」：
//
//   - 币种非 CNY → false；
//   - 成人乘客数 > 1 → false（首批口径是成人 1 人单程价）。
//
// 注意：本函数**不**给 Quote 赋值 comparable，只做判定，避免出现第二处口径。
func QuoteComparable(q Quote) bool {
	if !EvaluateComparable(q.Kind, q.PriceBasis) {
		return false
	}
	if q.Currency != CurrencyCNY {
		return false
	}
	if q.Passenger.Adult > 1 {
		return false
	}
	return true
}

// Stamp 给一条报价盖上渠道的固定口径：kind / priceBasis / note / 渠道标签 /
// 默认 detailLevel / 默认币种（CNY）。
//
// comparable 不在这里赋值：它由 QuoteComparable 从盖好的 kind 与 priceBasis 推导，
// 避免出现第二处口径。未知渠道返回 apperr.ErrInvalidInput。
func Stamp(q Quote, id channelid.ID) (Quote, error) {
	b, ok := BasisOf(id)
	if !ok {
		return Quote{}, apperr.New(
			apperr.ErrInvalidInput,
			apperr.ClassInvalidInput,
			string(id),
			"price.Stamp",
			"未知渠道标识："+string(id),
		)
	}
	q.Channel = id
	q.ChannelLabel = b.Label
	q.Kind = b.Kind
	q.PriceBasis = b.PriceBasis
	q.Note = b.Note
	q.DetailLevel = b.DefaultDetailLevel
	q.Currency = CurrencyCNY
	return q, nil
}

// FliggyPriceBasisDocPath 是飞猪国内含税口径的实测结论文档路径（相对仓库根目录）。
//
// 路径相对 internal/price 目录，因此是 "../../docs/fliggy-price-basis.md"。
const FliggyPriceBasisDocPath = "../../docs/fliggy-price-basis.md"

// priceBasisConclusionRe 识别实测结论文档里的结论行。
//
// 判定规则（明确、可机器判定，Step 3 回填时按此写文档）：
//
//	文档里出现形如「结论：含税」「- 结论: 不含税」「确证结论：含税」的行时，
//	取第一个出现的结论；其后出现的结论行一律忽略。
//
// 取值只有三种：含税 / 不含税 / 未知（无法确证）。
var priceBasisConclusionRe = regexp.MustCompile(`(?m)^[^\n]*结论[：:]\s*\**\s*(含税|不含税|未知|无法确证)`)

// ExpectedFliggyDomesticPriceBasis 推导飞猪国内渠道「应该」取哪个 priceBasis。
//
// 判定依据是仓库根目录的 docs/fliggy-price-basis.md（PRD §3.3 的回填流程 / AC-2.13）：
//
//   - 该文档不存在 → 口径未实测确证 → tax_unknown；
//   - 该文档存在且结论为「含税」 → tax_included；
//   - 该文档存在且结论为「不含税」 → tax_excluded；
//   - 该文档存在但结论写不出来（写的是「未知」/「无法确证」，或压根没有结论行）→ tax_unknown。
//
// 保守取向：判不出来就是 tax_unknown，不得默认猜 tax_excluded（PRD §3.2 priceBasis 行）。
//
// 这个函数是「回填判据」，供契约测试与 Step 3 回填流程使用；
// comparable 仍然由公式自动推出，本函数不参与运行时判定。
func ExpectedFliggyDomesticPriceBasis() PriceBasis {
	raw, err := os.ReadFile(FliggyPriceBasisDocPath)
	if err != nil {
		// 文档不存在（含读不到的情况）：口径未确证。
		return PriceBasisTaxUnknown
	}
	return parsePriceBasisConclusion(raw)
}

// parsePriceBasisConclusion 从实测结论文档的内容里解析出含税口径。
//
// 判定规则（与 priceBasisConclusionRe 的说明一致）：
//
//   - 出现「结论：含税」→ tax_included；
//   - 出现「结论：不含税」→ tax_excluded；
//   - 出现「结论：未知 / 无法确证」→ tax_unknown；
//   - 没有可识别的结论行 → tax_unknown（判不出来就是 tax_unknown，不得默认猜 tax_excluded）。
func parsePriceBasisConclusion(raw []byte) PriceBasis {
	m := priceBasisConclusionRe.FindSubmatch(raw)
	if m == nil {
		return PriceBasisTaxUnknown
	}
	switch string(m[1]) {
	case "含税":
		return PriceBasisTaxIncluded
	case "不含税":
		return PriceBasisTaxExcluded
	default: // 未知 / 无法确证
		return PriceBasisTaxUnknown
	}
}

// FliggyPriceBasisConfirmed 报告飞猪国内的含税口径是否已实测确证。
//
// 「已确证」= 结论文档给出的取值不是 tax_unknown（含税 tax_included 与不含税 tax_excluded 都算确证）；
// 判不出来（tax_unknown）才是未确证。
//
// ⚠️ **语义于 2026-12-12 与同族函数对齐**（此前本函数返回「== tax_included」，
// 与 `QunarListPriceBasisConfirmed` / `QunarLowpricePriceBasisConfirmed` 的
// 「!= tax_unknown」不一致）。对齐的原因是**实测结论是「不含税」**：
// 若仍按「== tax_included」判定，「已确证」会误报成 false，与
// bases 里的 `TaxConfirmed` 字段（口径是否已实测确证）自相矛盾。
//
// 注意：**确证 ≠ 可比** —— 公式只认 tax_included（PRD §3.2 / AC-2.10），
// 所以本渠道确证为 tax_excluded 后 comparable 仍为 false。
func FliggyPriceBasisConfirmed() bool {
	return ExpectedFliggyDomesticPriceBasis() != PriceBasisTaxUnknown
}

// QunarListPriceBasisDocPath 是去哪儿列表含税口径的实测结论文档路径（相对仓库根目录）。
//
// 路径相对 internal/price 目录，因此是 "../../docs/qunar-list-price-basis.md"。
const QunarListPriceBasisDocPath = "../../docs/qunar-list-price-basis.md"

// ExpectedQunarListPriceBasis 推导去哪儿列表渠道「应该」取哪个 priceBasis。
//
// 判定依据与 ExpectedFliggyDomesticPriceBasis 同形：读仓库根目录的
// docs/qunar-list-price-basis.md（PRD §11 Q10 的回填流程 / §3.3 脚注 ② / AC-2.13）：
//
//   - 该文档不存在 → 口径未实测确证 → tax_unknown；
//   - 该文档存在且结论为「含税」 → tax_included；
//   - 该文档存在且结论为「不含税」 → tax_excluded；
//   - 该文档存在但结论写不出来（写的是「未知」/「无法确证」，或压根没有结论行）→ tax_unknown。
//
// 保守取向同前：判不出来就是 tax_unknown，不得默认猜 tax_excluded（PRD §3.2 priceBasis 行）。
//
// 这个函数是「回填判据」，供契约测试与回填流程使用；comparable 仍然由公式自动推出，
// 本函数不参与运行时判定。
func ExpectedQunarListPriceBasis() PriceBasis {
	raw, err := os.ReadFile(QunarListPriceBasisDocPath)
	if err != nil {
		// 文档不存在（含读不到的情况）：口径未确证。
		return PriceBasisTaxUnknown
	}
	return parsePriceBasisConclusion(raw)
}

// QunarListPriceBasisConfirmed 报告去哪儿列表的含税口径是否已实测确证。
//
// 「已确证」= 结论文档给出的取值不是 tax_unknown（含税 tax_included 与不含税 tax_excluded 都算确证）；
// 判不出来（tax_unknown）才是未确证。
//
// 注意：**确证 ≠ 可比** —— 公式只认 tax_included（PRD §3.2 / AC-2.10），
// 所以本渠道确证为 tax_excluded 后 comparable 仍为 false。
func QunarListPriceBasisConfirmed() bool {
	return ExpectedQunarListPriceBasis() != PriceBasisTaxUnknown
}

// QunarLowpricePriceBasisDocPath 是去哪儿低价库含税口径的实测结论文档路径（相对仓库根目录）。
//
// 路径相对 internal/price 目录，因此是 "../../docs/qunar-lowprice-price-basis.md"。
const QunarLowpricePriceBasisDocPath = "../../docs/qunar-lowprice-price-basis.md"

// ExpectedQunarLowpricePriceBasis 推导去哪儿低价库渠道「应该」取哪个 priceBasis。
//
// 判定依据与 ExpectedQunarListPriceBasis 同形：读仓库根目录的
// docs/qunar-lowprice-price-basis.md（PRD §3.2 / §3.3 / §3.4 的回填流程 / AC-2.13）：
//
//   - 该文档不存在 → 口径未实测确证 → tax_unknown；
//   - 该文档存在且结论为「含税」 → tax_included；
//   - 该文档存在且结论为「不含税」 → tax_excluded；
//   - 该文档存在但结论写不出来（写的是「未知」/「无法确证」，或压根没有结论行）→ tax_unknown。
//
// 保守取向同前：判不出来就是 tax_unknown，不得默认猜 tax_excluded（PRD §3.2 priceBasis 行）。
//
// 这个函数是「回填判据」，供契约测试与回填流程使用；comparable 仍然由公式自动推出，
// 本函数不参与运行时判定。
func ExpectedQunarLowpricePriceBasis() PriceBasis {
	raw, err := os.ReadFile(QunarLowpricePriceBasisDocPath)
	if err != nil {
		// 文档不存在（含读不到的情况）：口径未确证。
		return PriceBasisTaxUnknown
	}
	return parsePriceBasisConclusion(raw)
}

// QunarLowpricePriceBasisConfirmed 报告去哪儿低价库的含税口径是否已实测确证。
//
// 「已确证」= 结论文档给出的取值不是 tax_unknown（含税 tax_included 与不含税 tax_excluded 都算确证）；
// 判不出来（tax_unknown）才是未确证。
//
// 注意：**确证 ≠ 可比** —— 低价库是航线级聚合价（kind = route_min），
// 公式只认 flight_detail + tax_included（PRD §3.2 / AC-2.10）⇒ comparable 恒为 false。
func QunarLowpricePriceBasisConfirmed() bool {
	return ExpectedQunarLowpricePriceBasis() != PriceBasisTaxUnknown
}

// NewQuote 按「渠道 + 日期 + 总价（分）」便捷构造一条已盖章的报价。
//
// 自动填 Currency=CNY 与 Passenger{Adult: 1}（首批口径是成人 1 人单程价）；
// 票面与税的拆分未知时按 fare=total、tax=0 处理并置 PriceBreakdownKnown=false，
// 上游确实给得出拆分时由调用方在返回后改写 FareCents / TaxCents / PriceBreakdownKnown。
func NewQuote(id channelid.ID, date string, totalCents int64) (Quote, error) {
	q := Quote{
		TotalCents:          totalCents,
		FareCents:           totalCents,
		TaxCents:            0,
		PriceBreakdownKnown: false,
		Currency:            CurrencyCNY,
		Passenger:           Passenger{Adult: 1},
		Date:                date,
	}
	return Stamp(q, id)
}
