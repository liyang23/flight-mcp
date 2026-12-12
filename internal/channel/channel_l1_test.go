package channel_test

import (
	"reflect"
	"testing"

	"flight-mcp/internal/channel"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// 本文件是 L1/L2 批次（内部纯函数契约）的 L1 新增用例：
// **渠道能力表 ↔ docs/step1-symbol-inventory.md §3 口径对照表逐条对齐**。
//
// 覆盖用例：L1 新增「渠道能力表 ↔ 清单 §3」（用例集里暂无对应 TC，故本条在报告里单列为 L1 新增）。
//
// 断言的五组口径：
//   ① `comparable` 与常量 price.ComparableFormula（comparable = (kind == flight_detail && priceBasis != tax_unknown)）求值一致；
//   ② route_min 类渠道的 comparable 恒 false；
//   ③ fliggy_intl_detail 的 comparable == true 且标记 experimental；
//   ④ kind 无 unknown、priceBasis 无第四种取值；
//   ⑤ AuthClass 与渠道鉴权档位一致（qunar_list=credential、三个免凭证渠道=none、fliggy_intl_detail=browser_challenge）。
//
// 口径来源：
//   - docs/step1-symbol-inventory.md §3「渠道 → kind / priceBasis / comparable 对照表」—— 本文件的期望值表；
//   - PRD §3.2「各渠道的四个固定值」—— note 逐字文案的权威（yaml 与 PRD 同源，见 commit 2c08c90）；
//   - PRD §3.1「准入判据」—— A/B/C 三类与 AuthClass 的对应。
//
// 命名与包约定（与研发同目录并存，函数名与包级标识符互不冲突）：
//   - 本文件用外部测试包 package channel_test；研发同目录的内包测试 package channel 并存；
//   - L1 一律用 TestL1_ 前缀，文件名 *_l1_test.go。
//
// 铁律：纯函数，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用 SENTINEL_* 假值，不构造、不读取、不断言任何真实凭证。

// l1ChannelRow 是「清单 §3 的一个渠道行」的期望值（逐字抄自 §3 表 + PRD §3.1 的鉴权档位）。
type l1ChannelRow struct {
	id           channelid.ID
	label        string
	kind         price.Kind
	basis        price.PriceBasis
	comparable   bool
	detail       price.DetailLevel
	note         string
	auth         channel.AuthClass
	experimental bool
}

// l1Rows 是清单 §3 的五行期望值（顺序与 channelid.All() 一致）。
var l1Rows = []l1ChannelRow{
	{
		id:           channelid.QunarLowprice,
		label:        "去哪儿低价库",
		kind:         price.KindRouteMin,
		basis:        price.PriceBasisTaxExcluded,
		comparable:   false,
		detail:       price.DetailLevelLowest,
		note:         "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高",
		auth:         channel.AuthClassNone,
		experimental: false,
	},
	{
		id:           channelid.QunarList,
		label:        "去哪儿列表",
		kind:         price.KindFlightDetail,
		basis:        price.PriceBasisTaxExcluded,
		comparable:   true,
		detail:       price.DetailLevelList,
		note:         "来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低",
		auth:         channel.AuthClassCredential,
		experimental: false,
	},
	{
		id:           channelid.FliggyDomestic,
		label:        "飞猪国内",
		kind:         price.KindFlightDetail,
		basis:        price.PriceBasisTaxExcluded,
		comparable:   true,
		detail:       price.DetailLevelList,
		note:         "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减",
		auth:         channel.AuthClassNone,
		experimental: false,
	},
	{
		id:           channelid.FliggyIntlCalendar,
		label:        "飞猪国际日历",
		kind:         price.KindRouteMin,
		basis:        price.PriceBasisTaxIncluded,
		comparable:   false,
		detail:       price.DetailLevelCalendar,
		note:         "日期粒度最低价，无起降时刻，仅供国际线日期级比价",
		auth:         channel.AuthClassNone,
		experimental: false,
	},
	{
		id:           channelid.FliggyIntlDetail,
		label:        "飞猪国际明细",
		kind:         price.KindFlightDetail,
		basis:        price.PriceBasisTaxIncluded,
		comparable:   true,
		detail:       price.DetailLevelList,
		note:         "国际线明细级报价（fixture 回放口径）",
		auth:         channel.AuthClassBrowserChallenge,
		experimental: true,
	},
}

// TestL1_ChannelCapabilitiesMatchInventoryS3 覆盖 L1 新增「渠道能力表 ↔ 清单 §3」：
// channel.Capabilities() / channel.CapabilityOf() 的逐渠道取值必须与 §3 表逐字一致。
func TestL1_ChannelCapabilitiesMatchInventoryS3(t *testing.T) {
	// 能力表覆盖全部五个渠道，顺序与 channelid.All() 一致。
	caps := channel.Capabilities()
	if len(caps) != len(l1Rows) {
		t.Fatalf("Capabilities() 返回 %d 条，期望 %d 条", len(caps), len(l1Rows))
	}
	wantOrder := make([]channelid.ID, 0, len(l1Rows))
	for _, row := range l1Rows {
		wantOrder = append(wantOrder, row.id)
	}
	gotOrder := make([]channelid.ID, 0, len(caps))
	for _, c := range caps {
		gotOrder = append(gotOrder, c.ID)
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Errorf("Capabilities() 的渠道顺序 = %v，期望 %v", gotOrder, wantOrder)
	}

	for _, row := range l1Rows {
		t.Run(row.id.String(), func(t *testing.T) {
			capability, ok := channel.CapabilityOf(row.id)
			if !ok {
				t.Fatalf("CapabilityOf(%q) 没有取到能力描述", row.id)
			}
			if capability.ID != row.id {
				t.Errorf("capability.ID = %q，期望 %q", capability.ID, row.id)
			}
			if capability.Label != row.label {
				t.Errorf("capability.Label = %q，期望 %q（§3 表）", capability.Label, row.label)
			}
			if capability.Kind != row.kind {
				t.Errorf("capability.Kind = %q，期望 %q（§3 表）", capability.Kind, row.kind)
			}
			if capability.PriceBasis != row.basis {
				t.Errorf("capability.PriceBasis = %q，期望 %q（§3 表）", capability.PriceBasis, row.basis)
			}
			if capability.AuthClass != row.auth {
				t.Errorf("capability.AuthClass = %q，期望 %q（§3 表 / PRD §3.1 鉴权档位）", capability.AuthClass, row.auth)
			}
			if capability.Experimental != row.experimental {
				t.Errorf("capability.Experimental = %v，期望 %v（§3 表：fliggy_intl_detail 是 experimental）",
					capability.Experimental, row.experimental)
			}

			// 能力表与 price 包的唯一常量表必须一致（口径只写一处）。
			basis, ok := price.BasisOf(row.id)
			if !ok {
				t.Fatalf("price.BasisOf(%q) 没有取到口径常量", row.id)
			}
			if basis.Kind != capability.Kind || basis.PriceBasis != capability.PriceBasis ||
				basis.Label != capability.Label {
				t.Errorf("渠道能力表与 price 常量表不一致：channel=%+v price=%+v", capability, basis)
			}

			// ⑤ AuthClass 与渠道鉴权档位一致。
			switch row.id {
			case channelid.QunarList:
				if capability.AuthClass != channel.AuthClassCredential {
					t.Errorf("qunar_list 的 AuthClass = %q，期望 %q", capability.AuthClass, channel.AuthClassCredential)
				}
			case channelid.FliggyIntlDetail:
				if capability.AuthClass != channel.AuthClassBrowserChallenge {
					t.Errorf("fliggy_intl_detail 的 AuthClass = %q，期望 %q", capability.AuthClass, channel.AuthClassBrowserChallenge)
				}
			default:
				if capability.AuthClass != channel.AuthClassNone {
					t.Errorf("%s 的 AuthClass = %q，期望 %q（免凭证渠道）", row.id, capability.AuthClass, channel.AuthClassNone)
				}
			}
		})
	}
}

// TestL1_ChannelComparableMatchesFormula 覆盖 L1 新增 ①：
// 每个渠道的 comparable 必须等于 price.EvaluateComparable(kind, priceBasis) 的求值结果，
// 且与 price.BasisComparable 的按渠道查表结果一致。
func TestL1_ChannelComparableMatchesFormula(t *testing.T) {
	for _, row := range l1Rows {
		t.Run(row.id.String(), func(t *testing.T) {
			capability, ok := channel.CapabilityOf(row.id)
			if !ok {
				t.Fatalf("CapabilityOf(%q) 没有取到能力描述", row.id)
			}

			// ① 公式求值一致。
			byFormula := price.EvaluateComparable(capability.Kind, capability.PriceBasis)
			if byFormula != row.comparable {
				t.Errorf("EvaluateComparable(%q, %q) = %v，期望 %v（§3 表）",
					capability.Kind, capability.PriceBasis, byFormula, row.comparable)
			}
			// 按渠道查表也得是同一个值。
			if got := price.BasisComparable(row.id); got != row.comparable {
				t.Errorf("price.BasisComparable(%q) = %v，期望 %v（§3 表）", row.id, got, row.comparable)
			}
			if byFormula != price.BasisComparable(row.id) {
				t.Errorf("公式求值 %v 与按渠道查表 %v 不一致（口径只写一处）",
					byFormula, price.BasisComparable(row.id))
			}
		})
	}
}

// TestL1_ChannelRouteMinNeverComparable 覆盖 L1 新增 ②：
// route_min 类渠道（qunar_lowprice、fliggy_intl_calendar）的 comparable 恒为 false，
// 与其含税口径是否确证无关。
func TestL1_ChannelRouteMinNeverComparable(t *testing.T) {
	for _, row := range l1Rows {
		if row.kind != price.KindRouteMin {
			continue
		}
		t.Run(row.id.String(), func(t *testing.T) {
			if row.comparable {
				t.Errorf("%s 是 route_min 类渠道，comparable 必须恒为 false", row.id)
			}
			if got := price.BasisComparable(row.id); got {
				t.Errorf("price.BasisComparable(%q) = true，route_min 类渠道恒不可比", row.id)
			}
			// route_min 类渠道的 comparable **与税口径无关**，恒为 false：
			// 因此无论该渠道的 priceBasis 是 tax_included 还是 tax_excluded，都必须不可比。
			// （qunar_lowprice 自 2026-12-09 F6 销账后为 tax_excluded —— 这恰好强化了本条：
			//  口径既不满足条件二（tax_included），粒度也不满足条件一。）
			if row.basis != price.PriceBasisTaxIncluded && row.basis != price.PriceBasisTaxExcluded {
				t.Errorf("%s 的 priceBasis = %q，期望 tax_included 或 tax_excluded", row.id, row.basis)
			}
			if row.basis == price.PriceBasisTaxExcluded {
				// 口径为不含税 ⇒ 公式的条件二必然不满足 ⇒ 必须不可比。
				if price.BasisComparable(row.id) {
					t.Errorf("%s 的 priceBasis 为 tax_excluded，comparable 必须为 false", row.id)
				}
			}
		})
	}
}

// TestL1_ChannelIntlDetailComparableAndExperimental 覆盖 L1 新增 ③：
// fliggy_intl_detail 的 comparable == true 且标记 experimental。
func TestL1_ChannelIntlDetailComparableAndExperimental(t *testing.T) {
	capability, ok := channel.CapabilityOf(channelid.FliggyIntlDetail)
	if !ok {
		t.Fatal("CapabilityOf(fliggy_intl_detail) 没有取到能力描述")
	}
	if !price.BasisComparable(channelid.FliggyIntlDetail) {
		t.Error("fliggy_intl_detail 的 comparable 必须是 true（flight_detail + tax_included）")
	}
	if capability.Kind != price.KindFlightDetail {
		t.Errorf("fliggy_intl_detail 的 Kind = %q，期望 %q", capability.Kind, price.KindFlightDetail)
	}
	if capability.PriceBasis != price.PriceBasisTaxIncluded {
		t.Errorf("fliggy_intl_detail 的 PriceBasis = %q，期望 %q", capability.PriceBasis, price.PriceBasisTaxIncluded)
	}
	if !capability.Experimental {
		t.Error("fliggy_intl_detail 必须标记 experimental")
	}
	// experimental 渠道不进自动化验收，也不参与 cheapest 结论（PRD §3.2 的边界注）。
	// 这里只断言「它是唯一的 experimental 渠道」，不越界断言 cheapest。
	experimental := []channelid.ID{}
	for _, c := range channel.Capabilities() {
		if c.Experimental {
			experimental = append(experimental, c.ID)
		}
	}
	if !reflect.DeepEqual(experimental, []channelid.ID{channelid.FliggyIntlDetail}) {
		t.Errorf("experimental 渠道 = %v，期望只有 fliggy_intl_detail", experimental)
	}
}

// TestL1_ChannelKindAndPriceBasisEnumsAreClosed 覆盖 L1 新增 ④：
// kind 不得出现 unknown，priceBasis 不得出现第四种取值。
func TestL1_ChannelKindAndPriceBasisEnumsAreClosed(t *testing.T) {
	allowedKind := map[price.Kind]bool{
		price.KindFlightDetail: true,
		price.KindRouteMin:     true,
		price.KindUnknown:      true, // 枚举里有，但任何渠道都不许落到它（出现即视为 bug）。
	}
	allowedBasis := map[price.PriceBasis]bool{
		price.PriceBasisTaxIncluded: true,
		price.PriceBasisTaxExcluded: true,
		price.PriceBasisTaxUnknown:  true,
	}

	for _, row := range l1Rows {
		t.Run(row.id.String(), func(t *testing.T) {
			if !allowedKind[row.kind] {
				t.Errorf("%s 的 kind = %q，不在枚举 {flight_detail, route_min, unknown} 里", row.id, row.kind)
			}
			if row.kind == price.KindUnknown {
				t.Errorf("%s 的 kind = unknown，出现即视为 bug", row.id)
			}
			if !allowedBasis[row.basis] {
				t.Errorf("%s 的 priceBasis = %q，不在枚举 {tax_included, tax_excluded, tax_unknown} 里", row.id, row.basis)
			}
			// 实现侧取回来的值也必须在同一套枚举里。
			capability, ok := channel.CapabilityOf(row.id)
			if !ok {
				t.Fatalf("CapabilityOf(%q) 没有取到能力描述", row.id)
			}
			if !allowedKind[capability.Kind] {
				t.Errorf("%s 实现侧 Kind = %q，不在枚举里", row.id, capability.Kind)
			}
			if capability.Kind == price.KindUnknown {
				t.Errorf("%s 实现侧 Kind = unknown，出现即视为 bug", row.id)
			}
			if !allowedBasis[capability.PriceBasis] {
				t.Errorf("%s 实现侧 PriceBasis = %q，不在枚举里", row.id, capability.PriceBasis)
			}
		})
	}
}

// TestL1_ChannelNoteVerbatimMatchesPRD 覆盖 L1 新增（note 逐字）：
// 渠道能力表背后的固定文案必须与 PRD §3.2 逐字一致（yaml 与 PRD 已同源，见 commit 2c08c90）。
// 断言「PRD 原文」与「实现返回」两边一致。
func TestL1_ChannelNoteVerbatimMatchesPRD(t *testing.T) {
	for _, row := range l1Rows {
		t.Run(row.id.String(), func(t *testing.T) {
			basis, ok := price.BasisOf(row.id)
			if !ok {
				t.Fatalf("price.BasisOf(%q) 没有取到口径常量", row.id)
			}
			if basis.Note != row.note {
				t.Errorf("note = %q，期望 PRD §3.2 原文 %q", basis.Note, row.note)
			}
			// comparable=false 或 kind=route_min 时 note 必须非空（PRD §3.2 的 note 约束）。
			if (!row.comparable || row.kind == price.KindRouteMin) && basis.Note == "" {
				t.Error("note 在 comparable=false 或 kind=route_min 时必须非空")
			}
			// Stamp 是 note 进报价的路径：盖出来的报价必须带同一份文案。
			q, err := price.Stamp(price.Quote{}, row.id)
			if err != nil {
				t.Fatalf("price.Stamp(%q) 报错：%v", row.id, err)
			}
			if q.Note != row.note {
				t.Errorf("Stamp 后的 Quote.Note = %q，期望 PRD §3.2 原文 %q", q.Note, row.note)
			}
			if q.DetailLevel != row.detail {
				t.Errorf("Stamp 后的 Quote.DetailLevel = %q，期望 §3 表的 %q", q.DetailLevel, row.detail)
			}
		})
	}
}

// TestL1_ChannelAllMatchesChannelIDRegistry 覆盖：渠道常量表与 internal/channelid 的登记一致
// （清单 §1 的五个渠道常量必须逐条对齐 internal/channelid）。
func TestL1_ChannelAllMatchesChannelIDRegistry(t *testing.T) {
	got := channel.All()
	want := channelid.All()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("channel.All() = %v，期望与 channelid.All() 一致 %v", got, want)
	}
	pairs := map[channelid.ID]channelid.ID{
		channel.ChannelQunarLowprice:      channelid.QunarLowprice,
		channel.ChannelQunarList:          channelid.QunarList,
		channel.ChannelFliggyDomestic:     channelid.FliggyDomestic,
		channel.ChannelFliggyIntlCalendar: channelid.FliggyIntlCalendar,
		channel.ChannelFliggyIntlDetail:   channelid.FliggyIntlDetail,
	}
	for got, want := range pairs {
		if got != want {
			t.Errorf("渠道常量 %q 与 channelid 的 %q 不一致", got, want)
		}
	}
}
