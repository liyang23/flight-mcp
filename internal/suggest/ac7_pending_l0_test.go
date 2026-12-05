//go:build l0_pending

// 本文件是 AC-7 日期区间找便宜日期的 L0 纯函数用例（第一批）。
//
// # 为什么带 build tag
//
// 研发的 Step 1 还没实现日期窗口比价：internal/suggest 目前只有类型，没有逐日比价
// 与窗口构造的函数。本文件**不实现任何生产逻辑**（那是研发的活），只把用例写成
// 可执行断言，等研发按下面的「期望签名」实现后解除 tag 直接跑。
//
// 解除方式：删掉文件头的 //go:build l0_pending，或用
//
//	go test -tags l0_pending ./internal/suggest/...
//
// # 覆盖用例
//
//	TC-AC7-01（窗口 7 天、逐条有 date）
//	TC-AC7-02（最便宜日 / 次优日）
//	TC-AC7-03（deltaVsStartDate）
//	TC-AC7-04（限流当天仍须出现、not_covered、原因非空、覆盖计数守恒）
//	TC-AC7-05（L0 部分：全部无价 ⇒ cheapestDate == null）
//	TC-AC7-07（L0 部分：有价带 quote 明细、无价 quote == nil）
//
// TC-AC7-05 / TC-AC7-06 的渠道级部分与 TC-AC7-04 的上游限流构造属 L1/L2（要假上游），
// 不在本批次（本批次是 L0 纯函数，不触网）。
//
// # 期望签名（internal/suggest 包；由研发实现，测试侧不写生产逻辑）
//
//	const DayStatusCovered = "covered"
//	const DayStatusNotCovered = "not_covered"
//
//	type DayQuote struct {
//		Date       string
//		TotalCents int64
//		HasPrice   bool
//		Status     string
//		Reason     string
//		Channel    channelid.ID
//		Quote      *price.Quote
//	}
//
//	type DateWindowResult struct {
//		Days               []DayQuote
//		CheapestDate       *string
//		SecondCheapestDate *string
//		MinCents           int64
//		DeltaVsStartCents  int64
//		CoveredCount       int
//		TotalCount         int
//	}
//
//	func WindowDates(startDate string, days int) ([]string, error)
//	func PickCheapestDates(days []DayQuote) DateWindowResult
//
// # 命名与包约定（与研发同目录并存，函数名互不冲突）
//
//   - 本文件用外部测试包 package suggest_test；研发的内包测试 package suggest 同目录并存，
//     两边的 Test 函数名与包级标识符互不冲突，研发不用改任何东西。
//   - L0 一律用 TestL0_ 前缀，文件名 *_l0_test.go；研发侧用 TestStep1_ / *_step1_test.go。
//   - 上面「期望签名」里的符号一律要求研发**导出**（外部测试包只能引用导出符号）。
package suggest_test

import (
	"fmt"
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
	"flight-mcp/internal/suggest"
)

// l0DayQuote 造一条逐日价格记录。
func l0DayQuote(date string, totalCents int64, withQuote bool) suggest.DayQuote {
	d := suggest.DayQuote{
		Date:       date,
		TotalCents: totalCents,
		HasPrice:   true,
		Status:     suggest.DayStatusCovered,
	}
	if withQuote {
		q, err := price.NewQuote(channelid.FliggyDomestic, date, totalCents)
		if err == nil {
			d.Quote = &q
			d.Channel = channelid.FliggyDomestic
		}
	}
	return d
}

// l0NotCoveredDay 造一条未覆盖（限流）的逐日记录。
func l0NotCoveredDay(date string, reason string) suggest.DayQuote {
	return suggest.DayQuote{
		Date:     date,
		HasPrice: false,
		Status:   suggest.DayStatusNotCovered,
		Reason:   reason,
	}
}

// TestTCAC7_01_WindowHasSevenDays 守 TC-AC7-01。
//
// 断言：窗口 7 天时 results 长度 == 7；每条都有 date 字段。
func TestL0_TCAC7_01_WindowHasSevenDays(t *testing.T) {
	dates, err := suggest.WindowDates("2026-12-20", 7)
	if err != nil {
		t.Fatalf("构造 7 天窗口失败：%v", err)
	}
	if len(dates) != 7 {
		t.Fatalf("窗口天数 = %d，期望 7", len(dates))
	}
	for i, d := range dates {
		if d == "" {
			t.Errorf("第 %d 天的 date 为空", i+1)
		}
	}

	days := make([]suggest.DayQuote, 0, len(dates))
	for i, d := range dates {
		days = append(days, l0DayQuote(d, int64(33000-i*1000), true))
	}
	result := suggest.PickCheapestDates(days)
	if len(result.Days) != 7 {
		t.Errorf("results 条数 = %d，期望 7", len(result.Days))
	}
	for i, d := range result.Days {
		if d.Date == "" {
			t.Errorf("results 第 %d 条缺 date 字段", i+1)
		}
	}
	if result.TotalCount != 7 {
		t.Errorf("totalCount = %d，期望 7", result.TotalCount)
	}
}

// TestTCAC7_02_CheapestAndSecondCheapest 守 TC-AC7-02。
//
// 断言：cheapestDate == 最低价那天；secondCheapestDate == 次低价那天；两者日期不同。
func TestL0_TCAC7_02_CheapestAndSecondCheapest(t *testing.T) {
	prices := []int64{33000, 28000, 25000, 30000, 31000, 29000, 32000}
	days := make([]suggest.DayQuote, 0, len(prices))
	for i, p := range prices {
		days = append(days, l0DayQuote(l0DateAt(i), p, true))
	}

	result := suggest.PickCheapestDates(days)

	if result.CheapestDate == nil {
		t.Fatalf("cheapestDate = null，期望有值")
	}
	if *result.CheapestDate != l0DateAt(2) {
		t.Errorf("cheapestDate = %q，期望 %q（250 元那天）", *result.CheapestDate, l0DateAt(2))
	}
	if result.SecondCheapestDate == nil {
		t.Fatalf("secondCheapestDate = null，期望有值")
	}
	if *result.SecondCheapestDate != l0DateAt(1) {
		t.Errorf("secondCheapestDate = %q，期望 %q（280 元那天）", *result.SecondCheapestDate, l0DateAt(1))
	}
	if *result.CheapestDate == *result.SecondCheapestDate {
		t.Errorf("cheapestDate 与 secondCheapestDate 不得是同一天（都是 %q）", *result.CheapestDate)
	}
	if result.MinCents != 25000 {
		t.Errorf("minPrice = %d 分，期望 25000", result.MinCents)
	}
}

// TestTCAC7_03_DeltaVsStartDate 守 TC-AC7-03。
//
// 首日 330、最低价 250 → deltaVsStartDate == minPrice - 首日价格 == -80 元。
func TestL0_TCAC7_03_DeltaVsStartDate(t *testing.T) {
	days := []suggest.DayQuote{
		l0DayQuote(l0DateAt(0), 33000, true),
		l0DayQuote(l0DateAt(1), 30000, true),
		l0DayQuote(l0DateAt(2), 25000, true),
		l0DayQuote(l0DateAt(3), 32000, true),
	}

	result := suggest.PickCheapestDates(days)

	// -80.00 元 == -8000 分。
	if result.DeltaVsStartCents != -8000 {
		t.Errorf("deltaVsStartDate = %d 分，期望 -8000（= 最低价 250 元 - 首日 330 元）",
			result.DeltaVsStartCents)
	}
}

// TestTCAC7_04_ThrottledDayStillAppears 守 TC-AC7-04。
//
// 某一天被限流：① 该天仍在 results[] 里（不得省略）；② 该条 totalPrice == null；
// ③ status == "not_covered"；④ reason 非空；⑤ coveredCount + 未覆盖天数 == 7。
//
// 这是 🔒 锁死边界第 3 条。构造侧（假上游返回 success=false）属 L1/L2，
// 本用例守的是「结果组装」这一层。
func TestL0_TCAC7_04_ThrottledDayStillAppears(t *testing.T) {
	days := []suggest.DayQuote{
		l0DayQuote(l0DateAt(0), 33000, true),
		l0NotCoveredDay(l0DateAt(1), "RateLimited"),
		l0DayQuote(l0DateAt(2), 25000, true),
		l0DayQuote(l0DateAt(3), 31000, true),
		l0DayQuote(l0DateAt(4), 30000, true),
		l0DayQuote(l0DateAt(5), 29000, true),
		l0DayQuote(l0DateAt(6), 32000, true),
	}

	result := suggest.PickCheapestDates(days)

	if len(result.Days) != 7 {
		t.Fatalf("results 条数 = %d，期望 7（未覆盖的天不得省略）", len(result.Days))
	}
	var notCovered int
	for _, d := range result.Days {
		if d.Status == suggest.DayStatusNotCovered {
			notCovered++
			if d.HasPrice {
				t.Errorf("%s：未覆盖天的 totalPrice 必须是 null（HasPrice 必须为 false）", d.Date)
			}
			if d.Reason == "" {
				t.Errorf("%s：未覆盖天的 reason 必须非空", d.Date)
			}
		}
	}
	if notCovered != 1 {
		t.Errorf("未覆盖天数 = %d，期望 1", notCovered)
	}
	if result.CoveredCount != 6 {
		t.Errorf("coveredCount = %d，期望 6", result.CoveredCount)
	}
	if result.CoveredCount+notCovered != 7 {
		t.Errorf("coveredCount(%d) + 未覆盖天数(%d) = %d，期望 7",
			result.CoveredCount, notCovered, result.CoveredCount+notCovered)
	}
}

// TestTCAC7_05_NoPriceAnywhere 守 TC-AC7-05 的 L0 部分。
//
// 全部无价 → cheapestDate == null。
func TestL0_TCAC7_05_NoPriceAnywhere(t *testing.T) {
	days := make([]suggest.DayQuote, 0, 7)
	for i := 0; i < 7; i++ {
		days = append(days, l0NotCoveredDay(l0DateAt(i), "NoData"))
	}

	result := suggest.PickCheapestDates(days)

	if result.CheapestDate != nil {
		t.Errorf("cheapestDate = %q，期望 null（全部无价）", *result.CheapestDate)
	}
	if result.SecondCheapestDate != nil {
		t.Errorf("secondCheapestDate = %q，期望 null（全部无价）", *result.SecondCheapestDate)
	}
	if result.CoveredCount != 0 {
		t.Errorf("coveredCount = %d，期望 0", result.CoveredCount)
	}
}

// TestTCAC7_07_QuoteDetailOnlyWhenPriced 守 TC-AC7-07 的 L0 部分。
//
// returnQuotes=true → 每条 totalPrice 非空的记录带 quote 明细；
// totalPrice == null 的记录 quote == nil。
func TestL0_TCAC7_07_QuoteDetailOnlyWhenPriced(t *testing.T) {
	days := []suggest.DayQuote{
		l0DayQuote(l0DateAt(0), 33000, true),
		l0NotCoveredDay(l0DateAt(1), "RateLimited"),
		l0DayQuote(l0DateAt(2), 25000, true),
	}

	result := suggest.PickCheapestDates(days)

	for _, d := range result.Days {
		if d.HasPrice && d.Quote == nil {
			t.Errorf("%s：有价的记录必须带 quote 明细", d.Date)
		}
		if !d.HasPrice && d.Quote != nil {
			t.Errorf("%s：无价（null）的记录 quote 必须是 nil", d.Date)
		}
	}
}

// l0DateAt 返回窗口第 i 天的日期（起点 2026-12-20）。
func l0DateAt(i int) string {
	return fmt.Sprintf("2026-12-%02d", 20+i)
}
