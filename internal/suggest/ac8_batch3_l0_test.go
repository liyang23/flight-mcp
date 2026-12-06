// 本文件是第三批 spec（`docs/handoff-batch3.md`，研发 `58bc4eb`）新增的两条
// 实现层硬约束的**守门位**，守 PRD `bedf027` 的两处澄清：
//
//	⑧ 城市数超限不是错误（PRD §4.6 排列读法）：
//	   `cities` 指整条行程的城市序列（含首末两端）；`cities.length > 6` 时
//	   **不报错**、**不生成顺序调整候选**（加中转站、平移日期两类候选照常生成）。
//	   —— 「不报错」那一半落在第三批聚合层（入参校验不许把「城市太多」
//	   当 `invalid_input`），本文件只守**候选生成侧**已落地的那一半。
//	⑨ R-5 按夜数判定（PRD §5.2 R-5 判定口径）：
//	   本层只有日期粒度、拿不到起降时刻（PRD §7.6），小时口径判不了 ⇒ R-5 一律
//	   按**夜数**判；`minStayHours` 按「1 夜 = 24 小时」向上取整折算成夜数
//	   （12 ⇒ 至少 1 夜）；**过境不过夜（0 夜）不适用 R-5**；每城停留夜数不得
//	   少于基准方案（顺序调整时须与基准逐一相等，PRD §5.3）。
//
// 本文件**不实现任何生产逻辑**，只提供断言；不触网、不读时钟、不用随机源。
// 实现侧现状（`internal/suggest`）：`Config.minStayNights()` 按 `hoursPerNight`
// 向上取整折算；`reorderCandidates` 在中间城市数 > `maxPermutationCities` 时
// 直接返回空。

package suggest_test

import (
	"testing"
	"time"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/suggest"
)

// b3Cities 是守门用例用的城市集合：6 个行程城市 + 中转白名单里剩下的 4 个。
//
// 白名单（`transferCityWhitelist`）里的城市必须全在集合内，否则「加中转站」
// 候选拆出来的那两段在价格索引里查不到价、整条候选会被淘汰（见
// `priceCandidate`）—— 那样「另两类候选照常生成」就验不成了。
var b3Cities = []string{
	"上海", "北京", "广州", "深圳", "成都", "重庆",
	"西安", "昆明", "郑州", "武汉",
}

// b3Dates 覆盖行程日期及其 ±3 天（日期平移候选的日期要落在索引里）。
var b3Dates = []string{
	"2026-12-17", "2026-12-18", "2026-12-19", "2026-12-20", "2026-12-21",
	"2026-12-22", "2026-12-23", "2026-12-24", "2026-12-25", "2026-12-26",
	"2026-12-27", "2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31",
}

// b3RouteIndex 造一份**航线级**价格索引：填了 Dep/Arr 的条目按 (dep, arr, date)
// 寻址（`PriceIndex.lowestForLeg` 的第一路），这样任何一段（含加中转站拆出来的
// 两段）都查得到价。全部是假值：单价固定、时长固定 600 分钟。
//
// 中转停留时长由取价推出（拆分两段之和 − 直飞那段的时长 = 600 + 600 − 600），
// 恒为正 ⇒ 中转候选不会被「算不出停留时长」淘汰。
func b3RouteIndex(totalCents int64) suggest.PriceIndex {
	entries := make([]suggest.IndexEntry, 0, len(b3Cities)*len(b3Cities)*len(b3Dates))
	for _, dep := range b3Cities {
		for _, arr := range b3Cities {
			if dep == arr {
				continue
			}
			for _, date := range b3Dates {
				entries = append(entries, suggest.IndexEntry{
					Channel:     channelid.FliggyDomestic,
					Kind:        "flight_detail",
					Date:        date,
					TotalCents:  totalCents,
					DurationMin: 600,
					Dep:         dep,
					Arr:         arr,
				})
			}
		}
	}
	return suggest.NewPriceIndex(entries)
}

// b3Trip 造一条国内线行程：cities 是城市序列（含首末两端），dates 是每段的出发日期。
//
// 城市序列长度 = len(legs) + 1（首末两端各多一个城市），日期每段 +2 天。
func b3Trip(cities []string, startDate string, totalCents int64) suggest.Option {
	legs := make([]suggest.Leg, 0, len(cities)-1)
	for i := 0; i+1 < len(cities); i++ {
		legs = append(legs, suggest.Leg{
			Dep:  cities[i],
			Arr:  cities[i+1],
			Date: b3ShiftDate(startDate, i*2),
		})
	}
	return suggest.Option{
		Label:         "基准方案",
		Legs:          legs,
		TotalCents:    totalCents,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
}

// b3ShiftDate 把 YYYY-MM-DD 平移若干天（只用于造夹具，不读时钟）。
func b3ShiftDate(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

// b3CountsByOrigin 统计候选按来源的条数。
func b3CountsByOrigin(sugs []suggest.Suggestion) map[string]int {
	out := map[string]int{}
	for _, s := range sugs {
		out[s.Origin]++
	}
	return out
}

// TestL0_TCB3_01_MoreThanSixCitiesNoReorderCandidates 守第三批约束⑧（候选生成侧）。
//
// 行程有 7 个城市（cities.length = 7 > 6）⇒ 中间城市 5 个 > `maxPermutationCities`
// ⇒ **不生成任何「调整城市顺序」候选**；另两类候选（加中转站、平移日期）**照常生成**。
//
// 这一条同时兜住「城市太多被当成入参非法」的前半段：候选生成侧不因城市多而报错、
// 不因此少给别的候选。
func TestL0_TCB3_01_MoreThanSixCitiesNoReorderCandidates(t *testing.T) {
	cfg := suggest.DefaultConfig()
	// MaxCandidates = 0 = 不限个数（默认 6 会把加中转站候选整批截掉，验不了「照常生成」）。
	cfg.MaxCandidates = 0

	baseline := b3Trip([]string{"上海", "北京", "广州", "深圳", "成都", "重庆", "上海"},
		"2026-12-20", 700000)

	sugs := suggest.GenerateCandidates(cfg, baseline, b3RouteIndex(100000))

	if len(sugs) == 0 {
		t.Fatalf("候选生成结果为空：本用例的前提不成立（价格索引或日期窗口没兜住）")
	}

	counts := b3CountsByOrigin(sugs)
	if counts[l0OriginReorder] != 0 {
		t.Errorf("7 个城市（cities.length > 6）时生成了 %d 条 %q 候选，期望 0 条",
			counts[l0OriginReorder], l0OriginReorder)
	}
	if counts[l0OriginDateShift] == 0 {
		t.Errorf("7 个城市时没有 %q 候选，期望照常生成（约束⑧：城市多只影响顺序调整候选）",
			l0OriginDateShift)
	}
	if counts[l0OriginAddTransfer] == 0 {
		t.Errorf("7 个城市时没有 %q 候选，期望照常生成（约束⑧：城市多只影响顺序调整候选）",
			l0OriginAddTransfer)
	}
}

// TestL0_TCB3_02_SixCitiesStillGeneratesReorderCandidates 守约束⑧的**边界另一侧**。
//
// 行程有 6 个城市（cities.length = 6）⇒ 中间城市 4 个 ≤ 上限 ⇒ **照常生成**
// 「调整城市顺序」候选。
//
// 这一条是上一条的对照：证明上限卡在 6（而不是「顺序调整候选根本 never 生成」）。
func TestL0_TCB3_02_SixCitiesStillGeneratesReorderCandidates(t *testing.T) {
	cfg := suggest.DefaultConfig()
	cfg.MaxCandidates = 0

	baseline := b3Trip([]string{"上海", "北京", "广州", "深圳", "成都", "上海"},
		"2026-12-20", 700000)

	sugs := suggest.GenerateCandidates(cfg, baseline, b3RouteIndex(100000))

	counts := b3CountsByOrigin(sugs)
	if counts[l0OriginReorder] == 0 {
		t.Errorf("6 个城市（cities.length = 6）时没有 %q 候选，期望照常生成（中间城市 4 个 = 上限）",
			l0OriginReorder)
	}
}

// TestL0_TCB3_03_MinStayJudgedByNights 守第三批约束⑨（R-5 按夜数判定）。
//
// 四个子情形，逐个说明判据：
//
//	(a) 基准 0 夜 / 候选 0 夜（过境不过夜）⇒ **不适用 R-5**（无 R-5 违例）。
//	    —— 按「小时」口径判会误报「0 夜 < 12 小时」，这是这一条的核心。
//	(b) 基准 1 夜 / 候选 1 夜、`minStayHours = 12` ⇒ **无 R-5 违例**
//	    （门槛按「1 夜 = 24 小时」向上取整折成 1 夜，1 ≥ 1 通过；
//	      若实现把 `minStayHours` 直接当夜数用，12 夜会把 1 夜判成不达标）。
//	(c) 基准 1 夜 / 候选 1 夜、`minStayHours = 48` ⇒ **有 R-5 违例**
//	    （48 小时折成 2 夜，1 夜不足 2 夜 ⇒ 门槛真的按夜数生效）。
//	(d) 基准 2 夜 / 候选 1 夜 ⇒ **有 R-5 违例**（停留夜数缩水）。
func TestL0_TCB3_03_MinStayJudgedByNights(t *testing.T) {
	zeroNight := suggest.Option{
		Label: "过境不过夜",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "首尔", Date: "2026-12-20"},
			{Dep: "首尔", Arr: "上海", Date: "2026-12-20"},
		},
		TotalCents:    300000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
	oneNight := suggest.Option{
		Label: "住一晚",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "首尔", Date: "2026-12-20"},
			{Dep: "首尔", Arr: "上海", Date: "2026-12-21"},
		},
		TotalCents:    300000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}
	twoNights := suggest.Option{
		Label: "住两晚",
		Legs: []suggest.Leg{
			{Dep: "上海", Arr: "首尔", Date: "2026-12-20"},
			{Dep: "首尔", Arr: "上海", Date: "2026-12-22"},
		},
		TotalCents:    300000,
		DurationMin:   1440,
		DurationKnown: true,
		Countries:     []string{"CN"},
	}

	// (a) 0 夜 / 0 夜 ⇒ 过境不过夜，R-5 不适用。
	cfg := suggest.DefaultConfig()
	sugg, _ := suggest.Judge(cfg, zeroNight, zeroNight)
	if l0HasRule(sugg.Violations, suggest.RuleMinStay) {
		t.Errorf("(a) 基准与候选都过境不过夜（0 夜）时 violations = %+v，期望**不含** R-5"+
			"（约束⑨：0 夜不适用 R-5；按小时口径判会在这里误报）", sugg.Violations)
	}

	// (b) 1 夜 / 1 夜、门槛 12 小时 ⇒ 折成 1 夜 ⇒ 通过。
	sugg, _ = suggest.Judge(cfg, oneNight, oneNight)
	if l0HasRule(sugg.Violations, suggest.RuleMinStay) {
		t.Errorf("(b) 每城停留 1 夜、minStayHours=12（折 1 夜）时 violations = %+v，期望**不含** R-5",
			sugg.Violations)
	}

	// (c) 1 夜 / 1 夜、门槛 48 小时 ⇒ 折成 2 夜 ⇒ 不达标。
	cfg48 := suggest.DefaultConfig()
	cfg48.MinStayHours = 48
	sugg, _ = suggest.Judge(cfg48, oneNight, oneNight)
	if !l0HasRule(sugg.Violations, suggest.RuleMinStay) {
		t.Errorf("(c) 每城停留 1 夜、minStayHours=48（折 2 夜）时 violations = %+v，期望**含** R-5",
			sugg.Violations)
	}

	// (d) 2 夜 → 1 夜 ⇒ 停留缩水 ⇒ R-5。
	sugg, _ = suggest.Judge(cfg, twoNights, oneNight)
	if !l0HasRule(sugg.Violations, suggest.RuleMinStay) {
		t.Errorf("(d) 停留由 2 夜缩到 1 夜时 violations = %+v，期望**含** R-5", sugg.Violations)
	}
}
