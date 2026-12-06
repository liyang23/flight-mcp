package suggest

import "time"

// dateLayout 是行程日期的格式（YYYY-MM-DD）。
const dateLayout = "2006-01-02"

// MeasureLegs 度量一段行程的每城停留夜数与总天数（PRD §5.1）。
//
// 口径：
//   - 每城停留夜数 = 抵达该城的日期 → 离开该城的日期 的天数差（段间日期差）；
//     同一城市被多次停留时夜数累加（该城全程共待几晚）。
//   - 总天数 = 最后一段的日期 − 第一段的日期 + 1。
//
// 日期解析不出来的段不计入夜数；首尾日期都解析不出来时总天数为 0。
// 本函数是纯函数：不读时钟、不遍历 map 输出，同一输入两次调用结果一致。
func MeasureLegs(legs []Leg) LegMetrics {
	m := LegMetrics{NightsPerCity: map[string]int{}}
	if len(legs) == 0 {
		return m
	}
	for i := 0; i+1 < len(legs); i++ {
		nights, ok := nightsBetween(legs[i].Date, legs[i+1].Date)
		if !ok {
			continue
		}
		m.NightsPerCity[legs[i].Arr] += nights
	}
	first, okFirst := parseDate(legs[0].Date)
	last, okLast := parseDate(legs[len(legs)-1].Date)
	if okFirst && okLast {
		m.TotalDays = int(last.Sub(first).Hours()/24) + 1
	}
	return m
}

// nightsBetween 返回两个日期之间的天数差（b − a）；任一日期解析不出来时返回 false。
func nightsBetween(a, b string) (int, bool) {
	ta, okA := parseDate(a)
	tb, okB := parseDate(b)
	if !okA || !okB {
		return 0, false
	}
	return int(tb.Sub(ta).Hours() / 24), true
}

// parseDate 解析 YYYY-MM-DD 日期。
func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// shiftDate 把 YYYY-MM-DD 日期平移若干天；日期非法时返回 false。
func shiftDate(date string, days int) (string, bool) {
	t, ok := parseDate(date)
	if !ok {
		return "", false
	}
	return t.AddDate(0, 0, days).Format(dateLayout), true
}
