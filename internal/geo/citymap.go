// 本文件是「城市 → 机场码集合」的映射表（渠道无关，PRD §4.3 建议的城市/机场模型）。
//
// # 为什么需要它
//
// **一个城市常有多个机场，而城市码只等于其中一个机场码**：
//
//	上海：城市码 SHA，机场 PVG（浦东）+ SHA（虹桥）
//	北京：城市码 PEK，机场 PEK（首都）+ PKX（大兴）
//	成都：城市码 CTU，机场 CTU（双流）+ TFU（天府）
//
// 所以「机场码 == 城市码」这条判据只能覆盖**一个**机场，其余机场会被误判为外来航班
// （2026-12-13 实测：上海→南宁 43 条里 PVG 出发的 20 条被误杀，只剩 SHA 出发的 9 条）。
//
// # 为什么 key 用中文名
//
// 飞猪的城市码与 IATA 不同源（西安：飞猪 **SIA** / IATA **XIY**；飞猪用城市聚合码
// 如 BJS/SHA，IATA 用机场码 PEK/PVG）⇒ 用码做 key 会踩码制差异。
// 中文名是两边都稳定的标识（`ResolveCity` 会给出中文名）。
//
// # 边界
//
// 表里没有的城市 ⇒ 调用方 fallback 到「机场码 == 城市码」，再不行就 **fail open**
// （宁可放过，也不能把本航线航班误杀成「无数据」）。
//
// # 维护
//
// 新增城市时在这里加一行即可（key = 中文名，value = 该城市全部机场码）。
// 数据源可用去哪儿 suggest（`type:1` 城市 + `type:7` 包含的机场）核对。

package geo

import "strings"

// cityAirports 是「城市中文名 → 该城市全部机场码」。
//
// 只收录**多机场**或**城市码与机场码不同**的城市（单机场且码同的城市靠
// 「机场码 == 城市码」判据即可，不必登记）。
var cityAirports = map[string][]string{
	// —— 多机场 ——
	"上海":   {"PVG", "SHA"},
	"北京":   {"PEK", "PKX"},
	"成都":   {"CTU", "TFU"},
	"天津":   {"TSN"},
	"重庆":   {"CKG"},
	"广州":   {"CAN"},
	"深圳":   {"SZX"},
	"杭州":   {"HGH"},
	"西安":   {"SIA", "XIY"}, // 飞猪 SIA / IATA XIY
	"武汉":   {"WUH"},
	"南京":   {"NKG"},
	"青岛":   {"TAO"},
	"厦门":   {"XMN"},
	"长沙":   {"CSX"},
	"郑州":   {"CGO"},
	"沈阳":   {"SHE"},
	"大连":   {"DLC"},
	"哈尔滨":  {"HRB"},
	"济南":   {"TNA"},
	"福州":   {"FOC"},
	"合肥":   {"HFE"},
	"南昌":   {"KHN"},
	"南宁":   {"NNG"},
	"贵阳":   {"KWE"},
	"昆明":   {"KMG"},
	"兰州":   {"LHW"},
	"乌鲁木齐": {"URC"},
	"呼和浩特": {"HET"},
	"太原":   {"TYN"},
	"石家庄":  {"SJW"},
	"长春":   {"CGQ"},
	"温州":   {"WNZ"},
	"宁波":   {"NGB"},
	"无锡":   {"WUX"},
	"珠海":   {"ZUH"},
	"三亚":   {"SYX"},
	"海口":   {"HAK"},
	"桂林":   {"KWL"},
	"丽江":   {"LJG"},
	"烟台":   {"YNT"},
	"威海":   {"WEH"},
	"常州":   {"CZX"},
	"徐州":   {"XUZ"},
	"泉州":   {"JJN"},
	"惠州":   {"HUZ"},
	"澳门":   {"MFM"},
	"香港":   {"HKG"},
	"台北":   {"TPE"},
	"高雄":   {"KHH"},
}

// AirportsOf 返回某个城市（中文名）的全部机场码。
//
// 匹配规则：先精确匹配；再尝试去掉结尾的「市」；都取不到 ⇒ 返回 (nil, false)。
//
// 返回 false 时调用方应 fallback 到「机场码 == 城市码」判据，再不行就 fail open。
func AirportsOf(cityName string) ([]string, bool) {
	name := trimCitySuffix(cityName)
	if name == "" {
		return nil, false
	}
	if codes, ok := cityAirports[name]; ok {
		out := make([]string, len(codes))
		copy(out, codes)
		return out, true
	}
	return nil, false
}

// trimCitySuffix 去掉城市名结尾的「市」（如「上海市」→「上海」）。
//
// 用 rune 切片而不是 byte 切片 —— 「市」是 3 字节 UTF-8，按 byte 判会越界。
func trimCitySuffix(name string) string {
	n := strings.TrimSpace(name)
	r := []rune(n)
	if len(r) > 1 && r[len(r)-1] == '市' {
		return string(r[:len(r)-1])
	}
	return n
}
