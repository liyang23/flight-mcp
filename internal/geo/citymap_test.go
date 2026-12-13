package geo

import (
	"regexp"
	"testing"
)

// TestAirportsOfMultiAirportCity 守「一个城市多个机场」的核心事实。
//
// 背景（真实 bug，2026-12-13 上海→南宁 2026-12-31 实测）：
// 上游 airportMap 里机场名是「浦东国际机场」「虹桥国际机场」，**都不含「上海」**
// ⇒ 只靠「机场码 == 城市码」只能覆盖 SHA（虹桥），PVG（浦东）出发的 20 条本航线
// 航班被误杀，43 条只剩 9 条。
func TestAirportsOfMultiAirportCity(t *testing.T) {
	cases := []struct {
		city string
		want []string
	}{
		{"上海", []string{"PVG", "SHA"}},
		{"上海市", []string{"PVG", "SHA"}}, // 带「市」后缀也要命中
		{"北京", []string{"PEK", "PKX"}},
		{"成都", []string{"CTU", "TFU"}},
		{"西安", []string{"SIA", "XIY"}}, // 飞猪码 + IATA 码
	}
	for _, c := range cases {
		got, ok := AirportsOf(c.city)
		if !ok {
			t.Errorf("AirportsOf(%q) 未命中，期望 %v", c.city, c.want)
			continue
		}
		if len(got) != len(c.want) {
			t.Errorf("AirportsOf(%q) = %v，期望 %v", c.city, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("AirportsOf(%q)[%d] = %q，期望 %q", c.city, i, got[i], c.want[i])
			}
		}
	}
}

// TestAirportsOfUnknownCity 守边界：表里没有的城市 ⇒ 返回 false（调用方 fallback）。
func TestAirportsOfUnknownCity(t *testing.T) {
	for _, city := range []string{"", "   ", "不存在的城市", "南宁"} {
		if city == "南宁" {
			// 南宁在表里（单机场），应命中
			if _, ok := AirportsOf(city); !ok {
				t.Errorf("AirportsOf(%q) 应命中", city)
			}
			continue
		}
		if got, ok := AirportsOf(city); ok {
			t.Errorf("AirportsOf(%q) = %v, true；期望未命中", city, got)
		}
	}
}

// TestAirportsOfReturnsCopy 守：返回的是副本（调用方改不动内部表）。
func TestAirportsOfReturnsCopy(t *testing.T) {
	got, ok := AirportsOf("上海")
	if !ok {
		t.Fatal("AirportsOf(上海) 未命中")
	}
	got[0] = "XXX"
	again, _ := AirportsOf("上海")
	if again[0] != "PVG" {
		t.Errorf("内部表被调用方改坏：再次取到 %v，期望 [PVG SHA]", again)
	}
}

// TestCityAirportsFormat 守映射表的**格式**：机场码必须是 3 位大写字母。
//
// 为什么重要：`belongsToCity` 的判据 2 是「机场码 ∈ 该城市机场集合」，
// 表里登记了该城市但码写错（小写/位数不对/拼写错）⇒ 本航线航班会被**误杀**
// （比未登记更危险 —— 未登记会 fail open 保留，登记错会丢）。
func TestCityAirportsFormat(t *testing.T) {
	re := regexp.MustCompile(`^[A-Z]{3}$`)
	for city, codes := range cityAirports {
		if len(codes) == 0 {
			t.Errorf("城市 %q 的机场码集合为空", city)
			continue
		}
		for _, c := range codes {
			if !re.MatchString(c) {
				t.Errorf("城市 %q 的机场码 %q 不是 3 位大写字母", city, c)
			}
		}
	}
}

// TestCityAirportsNoDuplicate 守：同一城市的机场码不重复。
func TestCityAirportsNoDuplicate(t *testing.T) {
	for city, codes := range cityAirports {
		seen := map[string]bool{}
		for _, c := range codes {
			if seen[c] {
				t.Errorf("城市 %q 的机场码 %q 重复", city, c)
			}
			seen[c] = true
		}
	}
}
