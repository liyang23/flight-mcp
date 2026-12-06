// Package channelid 定义全服务唯一的渠道标识。
//
// 标识口径来自 reference/channel-facts.yaml 的 meta.go_id_map：
// 事实标识 name → Go 侧 go_id（常量名 / JSON 输出字段 / 夹具目录 ID）。
// 唯一 name 与 go_id 不同的是 fliggy_intl_poller → fliggy_intl_detail。
//
// 本包是叶子包：不允许 import 其他 internal 包，避免包间循环依赖。
package channelid

// ID 是渠道标识。
type ID string

const (
	// QunarLowprice 去哪儿免签名低价库（航线级聚合价）。
	QunarLowprice ID = "qunar_lowprice"
	// QunarList 去哪儿登录态列表接口（需凭证，Bella 签名走 sidecar）。
	QunarList ID = "qunar_list"
	// FliggyDomestic 飞猪国内列表（免签名免登录）。
	FliggyDomestic ID = "fliggy_domestic"
	// FliggyIntlCalendar 飞猪国际低价日历（延后，不在首批；无直连适配器）。
	//
	// 常量只声明渠道身份，不代表有直连实现、有没有直连适配器看注册表
	// （同 internal/channel/registry.go 的注释口径）；首批只做国内线，
	// 本渠道不在默认渠道集里。
	FliggyIntlCalendar ID = "fliggy_intl_calendar"
	// FliggyIntlDetail 飞猪国际明细 poller（x5 人机验证，二期 experimental）。
	FliggyIntlDetail ID = "fliggy_intl_detail"
)

// AirportSuggestSource 是机场码解析的来源名。
//
// 它**不是比价渠道**：落在 internal/geo 与 search_airports，
// 不进 channelsQueried / channelsSucceeded / channelsSkipped / channelsFailed，也没有渠道 ID。
const AirportSuggestSource = "qunar_airport_suggest"

// All 返回全部比价渠道标识，顺序稳定（国内渠道在前，国际渠道在后）。
func All() []ID {
	return []ID{
		QunarLowprice,
		QunarList,
		FliggyDomestic,
		FliggyIntlCalendar,
		FliggyIntlDetail,
	}
}

// Valid 判断 id 是否是已登记的比价渠道。
func Valid(id ID) bool {
	for _, v := range All() {
		if v == id {
			return true
		}
	}
	return false
}

// String 返回标识的字面量。
func (id ID) String() string { return string(id) }
