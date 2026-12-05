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

// 默认阈值（PRD §5.2）。阈值可配置，零值表示用默认。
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
)

// 规则编号（R-1..R-10）。
const (
	RuleMinSaving          = "R-1"
	RuleMaxDurationDelta   = "R-2"
	RuleMinLayover         = "R-3"
	RuleMaxLayover         = "R-4"
	RuleMinStay            = "R-5"
	RuleNoFewerDays        = "R-6"
	RuleSameCountrySet     = "R-7"
	RuleKeepFirstLastCity  = "R-8"
	RuleDateShift          = "R-9"
	RuleNoAutoAdopt        = "R-10"
)

// Config 是建议规则阈值。零值表示用默认。
type Config struct {
	// MinSavingCents 是 R-1：相对基线至少省多少分。
	MinSavingCents int64
	// MaxDurationDeltaMin 是 R-2：总时长最多增加多少分钟。
	MaxDurationDeltaMin int
	// MinLayoverMin 是 R-3：中转最短多少分钟。
	MinLayoverMin int
	// MaxLayoverMin 是 R-4：中转最长多少分钟。
	MaxLayoverMin int
	// MinStayHours 是 R-5：每城停留至少多少小时。
	MinStayHours int
	// MaxDateShiftDays 是 R-9：日期平移最多几天。
	MaxDateShiftDays int
	// AbsoluteMaxDateShiftDays 是日期平移的绝对上限。
	AbsoluteMaxDateShiftDays int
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
	// DurationMin 是该段总时长（含中转），拿不到时为 0。
	DurationMin int `json:"durationMin"`
	// TransferCities 是中转城市列表。
	TransferCities []string `json:"transferCities,omitempty"`
	// LayoverMin 是中转停留分钟数，0 表示直飞。
	LayoverMin int `json:"layoverMin,omitempty"`
	// StayHours 是到达后停留小时数（用于 R-5）。
	StayHours float64 `json:"stayHours,omitempty"`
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
	DurationMin int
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
	// DurationMin 是候选总时长（分钟）；DurationKnown 为 false 时这个值无意义（对外出 null）。
	DurationMin int `json:"durationMin"`
	// DurationKnown 表示是否拿到了真实起降时刻。它是档位判定的唯一依据
	// （PRD §5.5 / AC-8.14）：false 时 R-10 不通过、needsUserConfirm=true，
	// 不查城市属国、不按金额另设门槛。
	DurationKnown bool `json:"durationKnown"`
	// SavingCents 相对基线省了多少分（正数表示更便宜）。
	SavingCents int64 `json:"savingCents"`
	// DurationDeltaMin 相对基线多花了多少分钟。
	DurationDeltaMin int `json:"durationDeltaMin"`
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
}

// Engine 是建议引擎。
type Engine struct {
	cfg Config
}
