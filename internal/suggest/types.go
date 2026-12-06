// Package suggest 是行程建议的领域层。
//
// 它是纯函数：不触网、不读时钟、不用随机源、不遍历 map 输出，
// 同一输入两次调用必须输出逐字节相同（不变式 I-3）。
//
// 建议里的价格与日期必须真实命中 PriceIndex（不变式 I-1）：查不到就丢弃，
// 绝不自造价格——自造价格是 skill 的活，这里不做。
package suggest

import (
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// 默认阈值（PRD §5.2）。阈值可配置，未设置的项用这里的默认值。
const (
	// DefaultMinSavingCents 是 R-1 的省额门槛：100 元。
	DefaultMinSavingCents int64 = 10000
	// DefaultMaxDurationDeltaMin 是 R-2 的时长增量上限：180 分钟。
	DefaultMaxDurationDeltaMin = 180
	// DefaultMinLayoverMin 是 R-3 的中转下限：90 分钟。
	DefaultMinLayoverMin = 90
	// DefaultMaxLayoverMin 是 R-4 的中转上限：300 分钟。
	DefaultMaxLayoverMin = 300
	// DefaultMinStayHours 是 R-5 的每城停留下限：12 小时。
	DefaultMinStayHours = 12
	// DefaultMaxDateShiftDays 是 R-9 的日期平移范围：±3 天。
	DefaultMaxDateShiftDays = 3
	// DefaultAbsoluteMaxDateShiftDays 是日期平移的绝对上限：7 天。
	DefaultAbsoluteMaxDateShiftDays = 7
	// DefaultMaxCandidates 是候选总数上限（PRD §4.6 的 maxCandidates）。
	DefaultMaxCandidates = 6
)

// 规则编号（R-1..R-10）。
const (
	RuleMinSaving         = "R-1"
	RuleMaxDurationDelta  = "R-2"
	RuleMinLayover        = "R-3"
	RuleMaxLayover        = "R-4"
	RuleMinStay           = "R-5"
	RuleNoFewerDays       = "R-6"
	RuleSameCountrySet    = "R-7"
	RuleKeepFirstLastCity = "R-8"
	RuleDateShift         = "R-9"
	RuleNoAutoAdopt       = "R-10"
)

// Config 是建议规则阈值与候选生成开关（PRD §4.6 的 constraints / §5.2 的阈值表）。
//
// 阈值的「未设置」与「显式设为 0」必须能分得开：负值表示未设置（用该项的默认阈值），
// 0 表示显式设成 0——这样 minSavingYuan=0（接受任何降价）、maxDateShiftDays=0（禁止平移）
// 这类约束才配得出来（PRD §4.6 constraints 入参）。
//
// 整份配置请从 DefaultConfig() 起步：零值 Config{} 等于「所有阈值都显式设成 0」。
type Config struct {
	// MinSavingCents 是 R-1：相对基线至少省多少分。
	MinSavingCents int64
	// MaxDurationDeltaMin 是 R-2：总时长最多增加多少分钟。
	MaxDurationDeltaMin int
	// MinLayoverMin 是 R-3：中转最短多少分钟。
	MinLayoverMin int
	// MaxLayoverMin 是 R-4：中转最长多少分钟。
	MaxLayoverMin int
	// MinStayHours 是 R-5 的门槛值（小时）。本层拿不到起降时刻、判不了小时口径
	//（PRD §7.6），R-5 实际按夜数口径判定，门槛按 MinStayHours 折算成夜数
	//（见 Config.minStayNights）。
	MinStayHours int
	// MaxDateShiftDays 是 R-9：日期平移最多几天。
	MaxDateShiftDays int
	// AbsoluteMaxDateShiftDays 是日期平移的绝对上限。
	AbsoluteMaxDateShiftDays int
	// MaxCandidates 是候选总数上限（PRD §4.6 的 maxCandidates）；
	// 负值 = 未设置（用默认 DefaultMaxCandidates），0 = 不限个数。
	MaxCandidates int
	// RequireSameCountrySet 是 R-7 开关（PRD §4.6 constraints）；nil = 未设置（默认开启）。
	RequireSameCountrySet *bool
	// KeepFirstLastCity 是 R-8 开关；nil = 未设置（默认开启）。
	KeepFirstLastCity *bool
	// AllowOrderChange 是否生成「调整城市顺序」候选；nil = 未设置（默认开启）。
	AllowOrderChange *bool
	// AllowExtraStopCity 是否生成「加中转站」候选；nil = 未设置（默认开启）。
	AllowExtraStopCity *bool
}

// DefaultConfig 返回默认阈值。
func DefaultConfig() Config {
	return Config{
		MinSavingCents:           DefaultMinSavingCents,
		MaxDurationDeltaMin:      DefaultMaxDurationDeltaMin,
		MinLayoverMin:            DefaultMinLayoverMin,
		MaxLayoverMin:            DefaultMaxLayoverMin,
		MinStayHours:             DefaultMinStayHours,
		MaxDateShiftDays:         DefaultMaxDateShiftDays,
		AbsoluteMaxDateShiftDays: DefaultAbsoluteMaxDateShiftDays,
		MaxCandidates:            DefaultMaxCandidates,
	}
}

// Leg 是行程的一段。
type Leg struct {
	// Dep 是出发城市。
	Dep string `json:"dep"`
	// Arr 是到达城市。
	Arr string `json:"arr"`
	// Date 是出发日期 YYYY-MM-DD。
	Date string `json:"date"`
	// Countries 是该段经过的国家集合（用于 R-7）。
	Countries []string `json:"countries,omitempty"`
	// DurationMin 是该段总时长（分钟）；nil = 拿不到真实时长
	//（不许用 0 顶替未知：PRD §4.5 / §7.6）。
	//
	// 第三批出参映射（internal/mcpserver 的 ItineraryLeg 逐段 durationMin *int）：
	// **直接照抄这个指针**，nil 就是 null；不许用 durationKnown==false 反推一个 0
	//（PRD §7.6 / AC-9.7：判「未知」只认 durationKnown，不认「值是不是 0」）。
	DurationMin *int `json:"durationMin"`
	// TransferCities 是中转城市列表。
	TransferCities []string `json:"transferCities,omitempty"`
	// LayoverMin 是中转停留分钟数；0 表示直飞或中转时长算不出来
	//（算不出来时该段不参与 R-3/R-4 判定，见 price.go 的 transferLayover）。
	LayoverMin int `json:"layoverMin,omitempty"`
}

// IndexEntry 是价格索引里的一条真实价格记录。
type IndexEntry struct {
	// Channel 是报价来源渠道。
	Channel channelid.ID
	// Kind 是报价粒度。
	Kind price.Kind
	// Date 是价格对应的日期 YYYY-MM-DD。
	Date string
	// TotalCents 是总价（分）。
	TotalCents int64
	// LegIndex 是对应的第几段（从 0 开始）。
	LegIndex int
	// DurationMin 是该报价的总时长（分钟）。
	//
	// 0 = 该条报价没有真实时长（**不是**「0 分钟」）：取价时会把这一段的
	// 时长置为未知（Leg.DurationMin = nil），不许把 0 原样带进出参层
	//（PRD §7.6：拿不到时刻出 null 不是 0）。
	// 本字段是**内部取价输入**，不对外序列化。
	//
	// 「有没有真实时刻」由取价结果推导（见 price.go 的 priceLegs），不看本字段
	// 的数值是不是 0（PRD §7.6：判「未知」只认 durationKnown）。
	DurationMin int
	// Dep 是该条报价的出发城市（可选）。
	//
	// 填了 Dep/Arr 的条目按「航线」寻址（(dep, arr, date)），
	// 没填的按「段号」寻址（(LegIndex, date)）。
	// 加中转站候选会把一段拆成两段，拆出来的段在索引里没有自己的段号，
	// 必须靠航线才能命中（PRD §4.6 候选生成规则 ①）。
	Dep string
	// Arr 是该条报价的到达城市（可选），见 Dep。
	Arr string
}

// PriceIndex 是建议层唯一的取价来源。
type PriceIndex struct {
	entries []IndexEntry
}

// Violation 是一条未满足的规则。
type Violation struct {
	// Rule 是规则编号（R-1..R-10）。
	Rule string `json:"rule"`
	// Detail 是人类可读的说明。
	Detail string `json:"detail"`
}

// Cost 是一条代价说明（如「游玩顺序改变，需调整酒店与门票预订」）。
type Cost struct {
	// Kind 是代价的种类（如 order_changed / duration_added / date_shifted）。
	Kind string `json:"kind"`
	// Detail 是人类可读的说明。
	Detail string `json:"detail"`
}

// Suggestion 是一条候选建议。
type Suggestion struct {
	// Label 是候选的标签。
	Label string `json:"label"`
	// Legs 是候选的航段。
	Legs []Leg `json:"legs"`
	// TotalCents 是候选总价（分）。
	TotalCents int64 `json:"totalCents"`
	// DurationMin 是候选总时长（分钟）；拿不到真实时刻时为 nil（对外出 null，
	// PRD §4.5 / §7.6：不许用 0 顶替未知）。
	DurationMin *int `json:"durationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻。它是档位判定的唯一依据
	//（PRD §5.5 / AC-8.14）：false 时 R-10 不通过、needsUserConfirm=true，
	// 不查城市属国、不按金额另设门槛。
	DurationKnown bool `json:"durationKnown"`
	// SavingCents 相对基线省了多少分（正数表示更便宜）。
	SavingCents int64 `json:"savingCents"`
	// DurationDeltaMin 相对基线多花了多少分钟；nil = 未知
	//（候选或基准任一拿不到真实起降时刻，PRD §4.5 / §7.6）。
	//
	// **0 是合法的已知值**：「调顺序不增加总时长」时就是 0（PRD §4.5 示例
	// "delta": {"durationMin": 0}），必须保持 0，不得塌成 nil——
	// 判「未知」只认 DurationKnown，不认「值是不是 0」（PRD §7.6）。
	DurationDeltaMin *int `json:"durationDeltaMin"`
	// MeetsConstraints 表示是否满足全部硬约束。
	MeetsConstraints bool `json:"meetsConstraints"`
	// Violations 是未满足的规则。
	Violations []Violation `json:"violations"`
	// NeedsUserConfirmation 表示需要用户确认才可采纳（R-10：无真实时刻 / 国际线）。
	// 对外字段名按 PRD §5.3 / AC-8.9：needsUserConfirm。
	// Go 字段名保留 NeedsUserConfirmation，与 internal/suggest 现有引用保持一致。
	NeedsUserConfirmation bool `json:"needsUserConfirm"`
	// Costs 是这条建议的代价说明（如「游玩顺序改变，需调整酒店与门票预订」）。
	Costs []Cost `json:"costs"`
	// Origin 是候选由哪条规则生成：add_transfer / reorder / date_shift。
	Origin string `json:"origin"`
	// ChangeSummary 是人话描述。
	ChangeSummary string `json:"changeSummary"`
	// Delta 是候选相对基准的变化量（PRD §4.5 / §4.6 的 delta 字段）：
	// 总天数、是否改变城市顺序、每城停留夜数、时长差。
	Delta Delta `json:"delta"`
}

// Engine 是建议引擎。
type Engine struct {
	cfg Config
}

// Option 是一个候选行程方案：判定（Judge）与取价（PriceOption）的输入。
//
// 它是「一个方案」而不是「一条建议」：还没有经过规则判定，
// 也没有被强制绑定到某条取价口径上。
type Option struct {
	// Label 是候选的标签（如「方案B」）。
	Label string
	// Legs 是候选的航段。
	Legs []Leg
	// TotalCents 是候选总价（分）。
	TotalCents int64
	// DurationMin 是方案总时长（分钟）。
	//
	// 0 = 无时长信息（**不是**「0 分钟」）：取价不可核验时就是 0。
	// 对外一律用 *int 表达未知（Suggestion.DurationMin / Delta.DurationMin 出 nil，
	// PRD §7.6），本字段不直接对外序列化。
	//
	// 「有没有真实时刻」只看 DurationKnown 字段，本字段的 0 只表示「输入没给总时长」；
	// 已知 0 的合法场景是**时长差**（见 Delta.DurationMin：调顺序不增加总时长）。
	DurationMin int
	// DurationKnown 表示是否拿到了真实起降时刻（PRD §5.5 档位判定的唯一依据）。
	//
	// 候选生成时不用它：候选的 durationKnown 由取价结果推导（见 price.go）。
	// 这个字段只用于「基准方案」——基准是调用方给的，它拿没拿到时刻只有调用方知道。
	DurationKnown bool
	// Countries 是候选经过的国家集合（用于 R-7）。
	Countries []string
	// NeedsVisa 表示该候选需要新增签证 / 过境许可（PRD §5.3 / §5.4）。
	NeedsVisa bool
	// Origin 是候选由哪条规则生成：add_transfer / reorder / date_shift。
	Origin string
	// ChangeSummary 是人话描述（如「首尔→釜山 改为 釜山→首尔」）。
	ChangeSummary string
}

// Delta 是候选相对基准方案的变化量。
type Delta struct {
	// TotalDays 是候选的总天数。
	TotalDays int `json:"totalDays"`
	// OrderChanged 表示城市访问顺序是否变化。
	OrderChanged bool `json:"orderChanged"`
	// NightsPerCity 是候选的每城停留夜数。
	NightsPerCity map[string]int `json:"nightsPerCity"`
	// DurationMin 是相对基线的时长差（分钟）；nil = 未知
	//（候选或基准任一拿不到真实起降时刻，PRD §4.5 / §7.6）。
	//
	// **0 是合法的已知值**：「调顺序不增加总时长」时就是 0（PRD §4.5 示例
	// "delta": {"durationMin": 0}），必须保持 0，不得塌成 nil——
	// 判「未知」只认 DurationKnown，不认「值是不是 0」（PRD §7.6）。
	DurationMin *int `json:"durationMin"`
}

// LegMetrics 是行程的行程度量结果。
type LegMetrics struct {
	// NightsPerCity 是每城停留夜数（段间日期差推出的夜数）。
	NightsPerCity map[string]int
	// TotalDays 是行程总天数。
	TotalDays int
}

// OptionPrice 是一个方案的取价结论。
type OptionPrice struct {
	// PriceMode 是取价模式；本包只产出 sum_of_leg_lowest（PRD §4.5）。
	PriceMode string
	// TotalCents 是取价总额（分）。
	TotalCents int64
	// Comparable 表示该总价能否参与跨渠道比价结论。
	// 恒按 PRD §3.2 的公式判定：comparable = (kind == flight_detail && priceBasis == tax_included)；
	// 某段查不到价时恒为 false。
	Comparable bool
}

// PricedOption 是一个已取价的方案。
type PricedOption struct {
	// Option 是被取价的原方案。
	Option
	// Price 是取价结论。
	Price OptionPrice
	// LegsWithoutPrice 是查不到价的航段下标（从 0 开始）。
	LegsWithoutPrice []int
}
