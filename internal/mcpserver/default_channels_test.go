package mcpserver

import (
	"testing"

	"flight-mcp/internal/channelid"
)

// TestDefaultChannelsAreDomesticOnly 锁住首批默认渠道集。
//
// 口径（PRD v1.10 §3.1 / §4.1）：owner 2026-12-06 拍板「首批只做国内线」，
// 默认参与比价的渠道 = 去哪儿低价 + 去哪儿列表 + 飞猪国内三个。
// fliggy_intl_calendar（飞猪国际日历）是国际线渠道，**延后（不在首批）**，
// 不得出现在默认渠道集里。
//
// 常量 `channelid.FliggyIntlCalendar` 与 `channel.ChannelFliggyIntlCalendar`
// 仍保留（常量只声明渠道身份，不代表有直连实现），本用例只锁**默认渠道集**。
func TestDefaultChannelsAreDomesticOnly(t *testing.T) {
	got := make(map[channelid.ID]bool, len(defaultChannels))
	for _, id := range defaultChannels {
		if got[id] {
			t.Errorf("默认渠道集里 %q 重复", id)
		}
		got[id] = true
	}

	want := []channelid.ID{
		channelid.QunarLowprice,
		channelid.QunarList,
		channelid.FliggyDomestic,
	}
	for _, id := range want {
		if !got[id] {
			t.Errorf("默认渠道集应含 %q，实际 = %v", id, defaultChannels)
		}
	}
	if got[channelid.FliggyIntlCalendar] {
		t.Errorf("默认渠道集不应含 %q（国际线，延后不在首批），实际 = %v",
			channelid.FliggyIntlCalendar, defaultChannels)
	}
	if len(defaultChannels) != len(want) {
		t.Errorf("默认渠道集应恰为 %d 个（%v），实际 = %d 个（%v）",
			len(want), want, len(defaultChannels), defaultChannels)
	}
}

// TestExplicitIntlCalendarChannelStillLegal 锁住「显式点名仍合法」这条口径：
//
//	channels 入参传 fliggy_intl_calendar 仍合法（channelid.Valid == true），
//	但它没有直连适配器 ⇒ 按既有 not_applicable 分支**诚实缺席**，
//	不得改成报错、也不得从渠道清单里删掉这个常量。
func TestExplicitIntlCalendarChannelStillLegal(t *testing.T) {
	if !channelid.Valid(channelid.FliggyIntlCalendar) {
		t.Errorf("%q 仍是已登记的渠道标识，显式点名应合法", channelid.FliggyIntlCalendar)
	}
}
