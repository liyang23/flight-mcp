//go:build l0_pending

// 本文件是 AC-10 无日期策略的 L0 纯函数用例（第一批）。
//
// # 为什么带 build tag
//
// 研发的 Step 1 还没实现无日期窗口：internal/suggest 目前只有类型，没有「锚点 ±3 天」
// 的窗口构造函数。本文件**不实现任何生产逻辑**（那是研发的活），只把用例写成
// 可执行断言，等研发按下面的「期望签名」实现后解除 tag 直接跑。
//
// 解除方式：删掉文件头的 //go:build l0_pending，或用
//
//	go test -tags l0_pending ./internal/suggest/...
//
// # 覆盖用例
//
//	TC-AC10-01（实际试算日期数 == 7，锚点 ±3 天）
//	TC-AC10-03（给出最便宜日期 + 次优日期两个）
//
// TC-AC10-02（逐个列出 7 个日期）是 L4 层（skill 输出文本），TC-AC10-04（「约 X 元」
// 表述 / 价格时效说明）也是 L4 层，都不在本批次（本批次是 L0 纯函数）。
//
// # 期望签名（internal/suggest 包；由研发实现，测试侧不写生产逻辑）
//
//	// AnchorWindow 返回无明确日期时的试算窗口（锚点 ±3 天，共 7 天，PRD §6.1）。
//	// 锚点由调用方传入（建议层不读时钟：同一输入两次调用必须输出逐字节相同）。
//	func AnchorWindow(anchor time.Time) []string
//
// 其余用到的 DayQuote / PickCheapestDates 见 ac7_pending_l0_test.go 的期望签名。
//
// # 命名与包约定（与研发同目录并存，函数名互不冲突）
//
//   - 本文件用外部测试包 package suggest_test；研发的内包测试 package suggest 同目录并存，
//     两边的 Test 函数名与包级标识符互不冲突，研发不用改任何东西。
//   - L0 一律用 TestL0_ 前缀，文件名 *_l0_test.go；研发侧用 TestStep1_ / *_step1_test.go。
//   - 上面「期望签名」里的符号一律要求研发**导出**（外部测试包只能引用导出符号）。
package suggest_test

import (
	"testing"
	"time"

	"flight-mcp/internal/suggest"
)

// TestTCAC10_01_AnchorWindowIsSevenDays 守 TC-AC10-01。
//
// 断言：实际试算日期数 == 7（锚点 ±3 天）；窗口里的日期正好是锚点前后各 3 天。
func TestL0_TCAC10_01_AnchorWindowIsSevenDays(t *testing.T) {
	anchor := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

	window := suggest.AnchorWindow(anchor)

	if len(window) != 7 {
		t.Fatalf("实际试算日期数 = %d，期望 7（锚点 ±3 天）", len(window))
	}
	want := []string{
		"2026-12-17", "2026-12-18", "2026-12-19", "2026-12-20",
		"2026-12-21", "2026-12-22", "2026-12-23",
	}
	for i, d := range window {
		if i >= len(want) {
			break
		}
		if d != want[i] {
			t.Errorf("窗口第 %d 天 = %q，期望 %q", i+1, d, want[i])
		}
	}
}

// TestTCAC10_03_CheapestAndSecondCheapestDates 守 TC-AC10-03。
//
// 断言：给出最便宜日期 + 次优日期两个；两者都非空且日期不同；最便宜的那天
// 确实是整条价格曲线里的最低价。
func TestL0_TCAC10_03_CheapestAndSecondCheapestDates(t *testing.T) {
	anchor := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	window := suggest.AnchorWindow(anchor)
	if len(window) == 0 {
		t.Fatalf("窗口为空，前提不成立")
	}

	// 构造一条逐日价格曲线：最低价在第 4 天，次低价在第 2 天。
	prices := []int64{33000, 28000, 31000, 30000, 25000, 29000, 32000}
	days := make([]suggest.DayQuote, 0, len(window))
	for i, d := range window {
		days = append(days, l0DayQuote(d, prices[i%len(prices)], true))
	}

	result := suggest.PickCheapestDates(days)

	if result.CheapestDate == nil {
		t.Fatalf("cheapestDate = null，期望给出最便宜日期")
	}
	if result.SecondCheapestDate == nil {
		t.Fatalf("secondCheapestDate = null，期望给出次优日期")
	}
	if *result.CheapestDate == *result.SecondCheapestDate {
		t.Errorf("最便宜日期与次优日期不得是同一天（都是 %q）", *result.CheapestDate)
	}

	// 最便宜的那天必须确实是曲线上的最低价。
	var minCents int64 = -1
	var minDate string
	for _, d := range result.Days {
		if !d.HasPrice {
			continue
		}
		if minCents < 0 || d.TotalCents < minCents {
			minCents = d.TotalCents
			minDate = d.Date
		}
	}
	if *result.CheapestDate != minDate {
		t.Errorf("cheapestDate = %q，曲线最低价那天是 %q", *result.CheapestDate, minDate)
	}
}
