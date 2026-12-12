package price_test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// 本文件是第一批 L0 纯函数用例：AC-2 价格口径一致。
//
// 覆盖用例：TC-AC2-1、TC-AC2-7、TC-AC2-8、TC-AC2-9、TC-AC2-10、TC-AC2-11、
// TC-AC2-12、TC-AC2-13、TC-AC2-15。
//
// 跑法：go test ./internal/price/... -run 'TCAC2'
//
// 命名与包约定（与研发同目录并存，函数名互不冲突）：
//   - 本文件用外部测试包 package price_test；研发的内包测试 package price 同目录并存，
//     两边的 Test 函数名与包级标识符互不冲突，研发不用改任何东西。
//   - L0 一律用 TestL0_ 前缀，文件名 *_l0_test.go；研发侧用 TestStep1_ / *_step1_test.go。
//
// 口径来源（断言直接引用，不在用例里另写一份公式）：
//   - reference/channel-facts.yaml 的 meta.comparable_formula —— comparable 判定的唯一权威；
//   - 同文件 cross_channel.price_normalization.rules —— 逐渠道 kind / priceBasis / comparable / note；
//   - 同文件 meta.comparable_kind_enum 与 meta.comparable_price_basis_enum —— 两个枚举的取值集合；
//   - PRD §3.2「各渠道的四个固定值」表 —— 固定文案逐字断言的权威（文案是产品口径，不自拟）。
//
// 铁律：本文件是 L0 纯函数，不触网、不读时钟、不用随机源、不新增外部依赖。

// l0FactsYAMLPath 是接口事实 yaml 相对 internal/price 的路径（仓库根下的 reference/channel-facts.yaml）。
const l0FactsYAMLPath = "../../reference/channel-facts.yaml"

// PRD §3.2 的固定文案（逐字断言用；产品口径，测试侧不另拟）。
const (
	l0NoteQunarLowprice    = "去哪儿为航线级聚合参考价，票面价不含机建与燃油；新机场可能偏高"
	l0NoteFliggyIntlCal    = "日期粒度最低价，无起降时刻，仅供国际线日期级比价"
	l0NoteFliggyDomestic   = "飞猪为票面价口径，不含机建与燃油；与航线级聚合价粒度不同，不可直接相减"
	l0NoteQunarList        = "来自登录态渠道，票面价不含机建与燃油；与航线级聚合价口径不同，可能更低"
	l0NoteFliggyIntlDetail = "国际线明细级报价（fixture 回放口径）"
)

// l0ChannelRule 是 yaml cross_channel.price_normalization.rules 里的一条渠道规则。
type l0ChannelRule struct {
	// GoID 是权威渠道标识（yaml 里用 go_id 登记；只有国际明细与事实标识 name 不同）。
	GoID string
	// Kind 是报价粒度。
	Kind string
	// PriceBasis 是含税口径。
	PriceBasis string
	// Comparable 是 yaml 登记的可比性取值。
	Comparable bool
	// Note 是 yaml 登记的固定文案。
	Note string
}

// l0Facts 是从 yaml 里扫出来的可比性事实。
type l0Facts struct {
	// Formula 是 meta.comparable_formula 的原文。
	Formula string
	// Kinds 是 meta.comparable_kind_enum 的键集合。
	Kinds []string
	// PriceBases 是 meta.comparable_price_basis_enum 的键集合。
	PriceBases []string
	// Rules 是逐渠道规则，键为 go_id。
	Rules map[string]l0ChannelRule
	// GoIDs 是 meta.go_id_map 登记的全部 go_id（顺序按 yaml 出现顺序）。
	GoIDs []string
}

// l0ReadFacts 读接口事实 yaml 并扫出本批次要用的几项事实。
//
// 用标准库最小文本扫描（不引 yaml 库）：AC-12.1 要求除 MCP SDK 外无外部依赖。
func l0ReadFacts(t *testing.T) l0Facts {
	t.Helper()
	raw, err := os.ReadFile(l0FactsYAMLPath)
	if err != nil {
		t.Fatalf("读取接口事实 yaml %s 失败：%v", l0FactsYAMLPath, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")

	facts := l0Facts{Rules: map[string]l0ChannelRule{}}

	// meta.comparable_formula：comparable 判定的唯一权威来源。
	for _, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		// 精确键名匹配：comparable_formula_detail 是说明块，不是公式字段。
		if !strings.HasPrefix(trimmed, "comparable_formula:") {
			continue
		}
		facts.Formula = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "comparable_formula:")), `"`)
		break
	}
	if facts.Formula == "" {
		t.Fatalf("yaml %s 里没找到 meta.comparable_formula", l0FactsYAMLPath)
	}

	facts.Kinds = l0BlockKeys(lines, "comparable_kind_enum:")
	facts.PriceBases = l0BlockKeys(lines, "comparable_price_basis_enum:")

	// meta.go_id_map：事实标识 name → go_id。
	for _, name := range l0BlockKeyOrder(lines, "go_id_map:") {
		goID := l0BlockMap(lines, "go_id_map:")[name]
		if goID == "" {
			continue
		}
		facts.GoIDs = append(facts.GoIDs, goID)
	}

	facts.Rules = l0ParseRules(lines)
	return facts
}

// l0BlockKeys 扫出一个 yaml 块里的键（如 meta.comparable_kind_enum 的三个取值）。
func l0BlockKeys(lines []string, header string) []string {
	keys := []string{}
	for i, ln := range lines {
		if strings.TrimSpace(ln) != header {
			continue
		}
		base := len(ln) - len(strings.TrimLeft(ln, " \t"))
		for _, follow := range lines[i+1:] {
			if strings.TrimSpace(follow) == "" {
				continue
			}
			indent := len(follow) - len(strings.TrimLeft(follow, " \t"))
			if indent <= base {
				break
			}
			name := strings.TrimSpace(follow)
			if strings.HasPrefix(name, "#") {
				continue
			}
			if idx := strings.Index(name, ":"); idx > 0 {
				keys = append(keys, strings.TrimSpace(name[:idx]))
			}
		}
		break
	}
	return keys
}

// l0BlockMap 扫出一个 yaml 块里的键值对（如 meta.go_id_map）。
func l0BlockMap(lines []string, header string) map[string]string {
	out := map[string]string{}
	for i, ln := range lines {
		if strings.TrimSpace(ln) != header {
			continue
		}
		base := len(ln) - len(strings.TrimLeft(ln, " \t"))
		for _, follow := range lines[i+1:] {
			if strings.TrimSpace(follow) == "" {
				continue
			}
			indent := len(follow) - len(strings.TrimLeft(follow, " \t"))
			if indent <= base {
				break
			}
			name := strings.TrimSpace(follow)
			if strings.HasPrefix(name, "#") {
				continue
			}
			idx := strings.Index(name, ":")
			if idx <= 0 {
				continue
			}
			val := strings.Trim(strings.TrimSpace(name[idx+1:]), `"`)
			out[strings.TrimSpace(name[:idx])] = val
		}
		break
	}
	return out
}

// l0BlockKeyOrder 扫出一个 yaml 块里的键，保持 yaml 里的出现顺序。
func l0BlockKeyOrder(lines []string, header string) []string {
	order := []string{}
	for i, ln := range lines {
		if strings.TrimSpace(ln) != header {
			continue
		}
		base := len(ln) - len(strings.TrimLeft(ln, " \t"))
		for _, follow := range lines[i+1:] {
			if strings.TrimSpace(follow) == "" {
				continue
			}
			indent := len(follow) - len(strings.TrimLeft(follow, " \t"))
			if indent <= base {
				break
			}
			name := strings.TrimSpace(follow)
			if strings.HasPrefix(name, "#") {
				continue
			}
			if idx := strings.Index(name, ":"); idx > 0 {
				order = append(order, strings.TrimSpace(name[:idx]))
			}
		}
		break
	}
	return order
}

// l0ParseRules 扫出 cross_channel.price_normalization.rules 里的逐渠道规则。
//
// 规则是 yaml 的流式映射写法：- {channel: X, go_id: Y, kind: Z, ...}。
func l0ParseRules(lines []string) map[string]l0ChannelRule {
	rules := map[string]l0ChannelRule{}

	start := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "price_normalization:" {
			start = i
			break
		}
	}
	if start < 0 {
		return rules
	}
	rulesAt := -1
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "rules:" {
			rulesAt = i
			break
		}
	}
	if rulesAt < 0 {
		return rules
	}
	for i := rulesAt + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "- {") {
			break
		}
		body := strings.TrimSuffix(strings.TrimPrefix(trimmed, "- {"), "}")
		pairs := l0ParseFlowMap(body)
		ch, ok := pairs["channel"]
		if !ok {
			continue
		}
		goID := pairs["go_id"]
		if goID == "" {
			goID = ch
		}
		comparable := false
		if raw, ok := pairs["comparable"]; ok {
			parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
			if err != nil {
				parsed = false
			}
			comparable = parsed
		}
		rules[goID] = l0ChannelRule{
			GoID:       goID,
			Kind:       pairs["kind"],
			PriceBasis: pairs["priceBasis"],
			Comparable: comparable,
			Note:       pairs["note"],
		}
	}
	return rules
}

// l0ParseFlowMap 解析 yaml 流式映射的键值对。
//
// 手工逐段扫而不是用正则一把梭：规则里的 note_detail / after_confirmation 字段值内部
// 含有「priceBasis: tax_included」这样的冒号，正则会把它们误认成外层键。
func l0ParseFlowMap(body string) map[string]string {
	out := map[string]string{}
	isIdent := func(c byte) bool {
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	i := 0
	for i < len(body) {
		for i < len(body) && (body[i] == ' ' || body[i] == '\t') {
			i++
		}
		start := i
		for i < len(body) && isIdent(body[i]) {
			i++
		}
		if start == i {
			// 不是键：跳到下一个逗号。
			for i < len(body) && body[i] != ',' {
				i++
			}
			if i < len(body) {
				i++
			}
			continue
		}
		key := body[start:i]
		for i < len(body) && (body[i] == ' ' || body[i] == '\t') {
			i++
		}
		if i < len(body) && body[i] == ':' {
			i++
		}
		for i < len(body) && (body[i] == ' ' || body[i] == '\t') {
			i++
		}
		val := ""
		if i < len(body) && body[i] == '"' {
			i++
			vs := i
			for i < len(body) && body[i] != '"' {
				i++
			}
			val = body[vs:i]
			if i < len(body) {
				i++
			}
		} else {
			vs := i
			for i < len(body) && body[i] != ',' {
				i++
			}
			val = strings.TrimSpace(body[vs:i])
		}
		out[key] = val
		for i < len(body) && body[i] != ',' {
			i++
		}
		if i < len(body) {
			i++
		}
	}
	return out
}

// l0EvalFormula 按 yaml 里的公式字符串求值 comparable。
//
// 公式形如 "comparable = (kind == flight_detail && priceBasis != tax_unknown)"：
// 左侧是待判定字段，右侧是字面量，条件之间是 &&。
//
// 解析失败一律返回错误，不做「猜一个公式」的兜底——公式变了必须让用例失败并人工复核。
// 这样断言就直接引用 yaml 的公式字段，用例里不再另写一份公式。
func l0EvalFormula(formula string, kind string, priceBasis string) (bool, error) {
	body := strings.TrimSpace(formula)
	eq := strings.Index(body, "=")
	if eq < 0 {
		return false, fmt.Errorf("公式里没有 '=': %q", formula)
	}
	if left := strings.TrimSpace(body[:eq]); left != "comparable" {
		return false, fmt.Errorf("公式左侧不是 comparable: %q", left)
	}
	right := strings.TrimSpace(body[eq+1:])
	right = strings.TrimSpace(strings.Trim(right, "()"))
	result := true
	for _, part := range strings.Split(right, "&&") {
		cond := strings.TrimSpace(part)
		// ⚠️ **v1.18**：第二条件可能是 `==` 也可能是 `!=`（公式的第二条件由
		// 「必须含税」改成「口径已确证」）⇒ 两种写法都要认。
		sep := strings.Index(cond, "==")
		op := "=="
		if sep < 0 {
			sep = strings.Index(cond, "!=")
			op = "!="
		}
		if sep < 0 {
			return false, fmt.Errorf("条件里既没有 '==' 也没有 '!=': %q", cond)
		}
		field := strings.TrimSpace(cond[:sep])
		want := strings.Trim(strings.TrimSpace(cond[sep+2:]), `"`)
		var got string
		switch field {
		case "kind":
			got = kind
		case "priceBasis":
			got = priceBasis
		default:
			return false, fmt.Errorf("公式里出现未知字段 %q", field)
		}
		hit := got == want
		if op == "!=" {
			hit = !hit
		}
		if !hit {
			result = false
		}
	}
	return result, nil
}

// l0NoteHasCategoryA 判断 note 是否命中理由类别 A（粒度不同）。
//
// 标记词取自用例集 §1.2.1「理由类别」表：航线级 / 日期级 / 无航班明细 / 无起降时刻。
func l0NoteHasCategoryA(note string) bool {
	for _, word := range []string{"航线级", "日期级", "无航班明细", "无起降时刻"} {
		if strings.Contains(note, word) {
			return true
		}
	}
	return false
}

// l0NoteHasCategoryB 判断 note 是否命中理由类别 B（新机场覆盖缺口偏高）。
//
// 类别 B 要求「新机场」与「偏高」同时出现。
func l0NoteHasCategoryB(note string) bool {
	return strings.Contains(note, "新机场") && strings.Contains(note, "偏高")
}

// l0NoteHasCategoryC 判断 note 是否命中理由类别 C（口径未确证）。
func l0NoteHasCategoryC(note string) bool {
	return strings.Contains(note, "待实测确证") || strings.Contains(note, "未端到端打通")
}

// l0NoteHasCategoryD 判断 note 是否命中理由类别 D（口径已实测确证为不含税）。
//
// 类别 D 要求明确声明该报价**不含机建与燃油**（「不含机建」与「燃油」同时出现）。
// 该类别的存在意义：口径一旦从「未确证」切到「已确证为不含税」，note 必须随之
// 换成明确的不含税声明，不得继续用「口径未确证」的措辞（AC-2.13 第 4 条）。
func l0NoteHasCategoryD(note string) bool {
	return strings.Contains(note, "不含机建") && strings.Contains(note, "燃油")
}

// l0QuoteFor 造一条已盖章的报价（金额单位：分）。
func l0QuoteFor(t *testing.T, id channelid.ID, totalCents int64) price.Quote {
	t.Helper()
	q, err := price.NewQuote(id, "2026-12-20", totalCents)
	if err != nil {
		t.Fatalf("%s：构造报价失败：%v", id, err)
	}
	return q
}

// TestTCAC2_01_TotalPriceEqualsPricePlusTax 守 TC-AC2-1。
//
// 断言：全部报价满足 abs(totalPrice - (price + tax)) <= 0.01。
// 内部一律用整数分，容差 1 分即 0.01 元；边界成对测：差 1 分算一致、差 2 分算不一致。
func TestL0_TCAC2_01_TotalPriceEqualsPricePlusTax(t *testing.T) {
	for _, id := range channelid.All() {
		for _, total := range []int64{28000, 31000, 89400, 109600} {
			q := l0QuoteFor(t, id, total)
			if !price.TotalConsistent(q.FareCents, q.TaxCents, q.TotalCents) {
				t.Errorf("%s：报价 %d 分的票价与税费之和对不上总价（%d + %d ≠ %d）",
					id, total, q.FareCents, q.TaxCents, q.TotalCents)
			}
		}
	}

	// 票面与税分开给时也要成立：飞猪国际日历的 price + tax 形态。
	fare, tax := int64(34400), int64(55000)
	if !price.TotalConsistent(fare, tax, fare+tax) {
		t.Errorf("票面 %d + 税 %d 应当等于总价 %d", fare, tax, fare+tax)
	}
	// 容差边界：差 1 分（0.01 元）仍算一致。
	if !price.TotalConsistent(fare, tax, fare+tax+1) {
		t.Errorf("票价与税费之和与总价差 1 分时应当仍然一致（容差 0.01 元）")
	}
	// 差 2 分（0.02 元）超容差。
	if price.TotalConsistent(fare, tax, fare+tax+2) {
		t.Errorf("票价与税费之和与总价差 2 分时必须判不一致（容差 0.01 元）")
	}
}

// TestTCAC2_07_KindEnumAndRouteMinNeverComparable 守 TC-AC2-7。
//
// 断言：kind 取值 ∈ {route_min, flight_detail, unknown}，unknown 出现即失败；
// route_min 的报价必然 comparable == false，且其 note 必须命中理由类别 A。
func TestL0_TCAC2_07_KindEnumAndRouteMinNeverComparable(t *testing.T) {
	facts := l0ReadFacts(t)

	// 枚举取值集合与 yaml 登记的一致（yaml 是唯一权威）。
	wantKinds := map[string]bool{}
	for _, k := range facts.Kinds {
		wantKinds[k] = true
	}
	for _, k := range []string{string(price.KindRouteMin), string(price.KindFlightDetail), string(price.KindUnknown)} {
		if !wantKinds[k] {
			t.Errorf("Go 侧的 kind 取值 %q 不在 yaml 的 meta.comparable_kind_enum（%v）里", k, facts.Kinds)
		}
	}
	if len(facts.Kinds) != 3 {
		t.Errorf("yaml 的 kind 枚举条数 = %d（%v），期望 3", len(facts.Kinds), facts.Kinds)
	}

	for _, b := range price.AllBases() {
		if b.Kind != price.KindRouteMin && b.Kind != price.KindFlightDetail && b.Kind != price.KindUnknown {
			t.Errorf("%s：kind = %q，不在枚举 {route_min, flight_detail, unknown} 里", b.Channel, b.Kind)
		}
		if b.Kind == price.KindUnknown {
			t.Errorf("%s：kind = unknown，实现产出 unknown 即视为 bug", b.Channel)
		}
		if b.Kind != price.KindRouteMin {
			continue
		}
		if price.BasisComparable(b.Channel) {
			t.Errorf("%s：kind == route_min，comparable 必须恒为 false（与税口径是否确证无关）", b.Channel)
		}
		if !l0NoteHasCategoryA(b.Note) {
			t.Errorf("%s：kind == route_min，note 必须命中理由类别 A（粒度不同），实际 %q", b.Channel, b.Note)
		}
	}
}

// TestTCAC2_08_ChannelKindMappingIsFixed 守 TC-AC2-8。
//
// 断言：渠道 → kind 固定映射成立，且映射不随报价内容变化；
// 两个 route_min 渠道的 comparable 恒为 false。
func TestL0_TCAC2_08_ChannelKindMappingIsFixed(t *testing.T) {
	facts := l0ReadFacts(t)

	// 用例集 §1.2.1 的映射表逐条断言。
	fixed := map[channelid.ID]price.Kind{
		channelid.QunarLowprice:      price.KindRouteMin,
		channelid.FliggyIntlCalendar: price.KindRouteMin,
		channelid.FliggyDomestic:     price.KindFlightDetail,
		channelid.QunarList:          price.KindFlightDetail,
		channelid.FliggyIntlDetail:   price.KindFlightDetail,
	}

	for id, wantKind := range fixed {
		b, ok := price.BasisOf(id)
		if !ok {
			t.Errorf("%s：常量表里没有这个渠道", id)
			continue
		}
		if b.Kind != wantKind {
			t.Errorf("%s：kind = %q，期望 %q", id, b.Kind, wantKind)
		}
		// 与 yaml 登记的 kind 一致（yaml 是唯一权威）。
		rule, ok := facts.Rules[string(id)]
		if !ok {
			t.Errorf("%s：yaml 的 price_normalization.rules 里没有这个渠道", id)
			continue
		}
		if rule.Kind != string(wantKind) {
			t.Errorf("%s：yaml 登记的 kind = %q，期望 %q（yaml 与用例集映射表打架）", id, rule.Kind, wantKind)
		}
	}

	// 映射不随报价内容变化：同渠道换金额、换日期，kind 仍相同。
	for _, id := range channelid.All() {
		b, ok := price.BasisOf(id)
		if !ok {
			t.Fatalf("%s：常量表里没有这个渠道", id)
		}
		for _, total := range []int64{100, 28000, 999999} {
			q := l0QuoteFor(t, id, total)
			if q.Kind != b.Kind {
				t.Errorf("%s：金额 %d 分的报价 kind = %q，与常量表的 %q 不一致（映射不得随报价内容变化）",
					id, total, q.Kind, b.Kind)
			}
		}
	}

	// 两个 route_min 渠道的 comparable 恒为 false。
	for _, id := range []channelid.ID{channelid.QunarLowprice, channelid.FliggyIntlCalendar} {
		if price.BasisComparable(id) {
			t.Errorf("%s：route_min 渠道的 comparable 必须恒为 false", id)
		}
	}
}

// TestTCAC2_09_PriceBasisEnumAndPerChannelConstant 守 TC-AC2-9。
//
// 断言：priceBasis 取值 ∈ {tax_included, tax_excluded, tax_unknown}；同一渠道的所有报价
// priceBasis 相同（每渠道一个常量）；逐渠道取值与 yaml / PRD 一致；落在 tax_excluded 的渠道
// 必有实测结论文档支撑（不得把 tax_excluded 当默认猜测）。
func TestL0_TCAC2_09_PriceBasisEnumAndPerChannelConstant(t *testing.T) {
	facts := l0ReadFacts(t)

	// 枚举取值集合与 yaml 登记的一致。
	wantBases := map[string]bool{}
	for _, b := range facts.PriceBases {
		wantBases[b] = true
	}
	for _, b := range []string{string(price.PriceBasisTaxIncluded), string(price.PriceBasisTaxExcluded), string(price.PriceBasisTaxUnknown)} {
		if !wantBases[b] {
			t.Errorf("Go 侧的 priceBasis 取值 %q 不在 yaml 的 meta.comparable_price_basis_enum（%v）里", b, facts.PriceBases)
		}
	}
	if len(facts.PriceBases) != 3 {
		t.Errorf("yaml 的 priceBasis 枚举条数 = %d（%v），期望 3（tax_included / tax_excluded / tax_unknown）",
			len(facts.PriceBases), facts.PriceBases)
	}

	// 同一渠道的所有报价 priceBasis 相同。
	for _, id := range channelid.All() {
		b, ok := price.BasisOf(id)
		if !ok {
			t.Fatalf("%s：常量表里没有这个渠道", id)
		}
		for _, total := range []int64{100, 28000, 89400} {
			q := l0QuoteFor(t, id, total)
			if q.PriceBasis != b.PriceBasis {
				t.Errorf("%s：金额 %d 分的报价 priceBasis = %q，与常量表的 %q 不一致（每渠道一个常量）",
					id, total, q.PriceBasis, b.PriceBasis)
			}
		}
	}

	// 逐渠道期望值：以 yaml 登记为准。
	for id, rule := range facts.Rules {
		b, ok := price.BasisOf(channelid.ID(id))
		if !ok {
			t.Errorf("yaml 登记的渠道 %s 在 Go 常量表里没有", id)
			continue
		}
		if string(b.PriceBasis) != rule.PriceBasis {
			t.Errorf("%s：priceBasis = %q，yaml 登记的是 %q", id, b.PriceBasis, rule.PriceBasis)
		}
	}

	// 用例集 §1.2.1 的逐渠道断言（产品口径，不从 yaml 推导）。
	explicit := []struct {
		id    channelid.ID
		basis price.PriceBasis
	}{
		{channelid.QunarLowprice, price.PriceBasisTaxExcluded},
		{channelid.FliggyIntlCalendar, price.PriceBasisTaxIncluded},
		{channelid.QunarList, price.PriceBasisTaxExcluded},
		{channelid.FliggyIntlDetail, price.PriceBasisTaxIncluded},
	}
	for _, c := range explicit {
		b, ok := price.BasisOf(c.id)
		if !ok {
			t.Errorf("%s：常量表里没有这个渠道", c.id)
			continue
		}
		if b.PriceBasis != c.basis {
			t.Errorf("%s：priceBasis = %q，期望 %q", c.id, b.PriceBasis, c.basis)
		}
	}

	// 飞猪国内：口径未实测确证前 == tax_unknown；确证后按 docs/fliggy-price-basis.md 的结论取值。
	fd, ok := price.BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}
	want := price.ExpectedFliggyDomesticPriceBasis()
	if fd.PriceBasis != want {
		t.Errorf("%s：priceBasis = %q，与 docs/fliggy-price-basis.md 推导出的期望值 %q 不一致",
			channelid.FliggyDomestic, fd.PriceBasis, want)
	}
	// 结论文档不存在 ⇒ 未确证 ⇒ tax_unknown（不得默认猜 tax_excluded）。
	if _, err := os.Stat(price.FliggyPriceBasisDocPath); os.IsNotExist(err) && fd.PriceBasis != price.PriceBasisTaxUnknown {
		t.Errorf("%s：结论文档不存在（口径未实测确证），priceBasis 必须是 %q，实际 %q",
			channelid.FliggyDomestic, price.PriceBasisTaxUnknown, fd.PriceBasis)
	}

	// 去哪儿列表：口径已实测确证（V2′）⇒ priceBasis 取「结论文档推导出的期望值」。
	ql, ok := price.BasisOf(channelid.QunarList)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.QunarList)
	}
	qlWant := price.ExpectedQunarListPriceBasis()
	if ql.PriceBasis != qlWant {
		t.Errorf("%s：priceBasis = %q，与 docs/qunar-list-price-basis.md 推导出的期望值 %q 不一致",
			channelid.QunarList, ql.PriceBasis, qlWant)
	}
	if ql.TaxConfirmed != (qlWant != price.PriceBasisTaxUnknown) {
		t.Errorf("%s：taxConfirmed = %v，与推导出的口径状态（%q）不一致",
			channelid.QunarList, ql.TaxConfirmed, qlWant)
	}
	// 结论文档不存在 ⇒ 未确证 ⇒ tax_unknown（不得默认猜 tax_excluded）。
	if _, err := os.Stat(price.QunarListPriceBasisDocPath); os.IsNotExist(err) && ql.PriceBasis != price.PriceBasisTaxUnknown {
		t.Errorf("%s：结论文档不存在（口径未实测确证），priceBasis 必须是 %q，实际 %q",
			channelid.QunarList, price.PriceBasisTaxUnknown, ql.PriceBasis)
	}

	// 去哪儿低价库：口径**已实测确证**（2026-12-09 三轮取证，owner 拍板判「不含税」）
	// ⇒ priceBasis 取「结论文档推导出的期望值」。
	//
	// **绑定关系**与 qunar_list 同形：常量表必须跟着结论文档的结论行走。
	qlp, ok := price.BasisOf(channelid.QunarLowprice)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.QunarLowprice)
	}
	qlpWant := price.ExpectedQunarLowpricePriceBasis()
	if qlp.PriceBasis != qlpWant {
		t.Errorf("%s：priceBasis = %q，与 docs/qunar-lowprice-price-basis.md 推导出的期望值 %q 不一致",
			channelid.QunarLowprice, qlp.PriceBasis, qlpWant)
	}
	if qlp.TaxConfirmed != (qlpWant != price.PriceBasisTaxUnknown) {
		t.Errorf("%s：taxConfirmed = %v，与推导出的口径状态（%q）不一致",
			channelid.QunarLowprice, qlp.TaxConfirmed, qlpWant)
	}
	// 结论文档不存在 ⇒ 未确证 ⇒ tax_unknown（不得默认猜 tax_excluded）。
	if _, err := os.Stat(price.QunarLowpricePriceBasisDocPath); os.IsNotExist(err) && qlp.PriceBasis != price.PriceBasisTaxUnknown {
		t.Errorf("%s：结论文档不存在（口径未实测确证），priceBasis 必须是 %q，实际 %q",
			channelid.QunarLowprice, price.PriceBasisTaxUnknown, qlp.PriceBasis)
	}

	// tax_excluded 不得作为默认猜测：落这个值的渠道必须有实测结论支撑
	// （有结论文档 ⇒ 文档结论行推出的就是 tax_excluded；无结论文档 ⇒ 不许落到 tax_excluded）。
	for _, b := range price.AllBases() {
		if b.PriceBasis != price.PriceBasisTaxExcluded {
			continue
		}
		docPath := map[channelid.ID]string{
			channelid.QunarList:      price.QunarListPriceBasisDocPath,
			channelid.QunarLowprice:  price.QunarLowpricePriceBasisDocPath,
			channelid.FliggyDomestic: price.FliggyPriceBasisDocPath,
		}[b.Channel]
		if docPath == "" {
			t.Errorf("%s：priceBasis == tax_excluded，但该渠道没有实测结论文档 ⇒ 不得落到 tax_excluded", b.Channel)
			continue
		}
		if _, err := os.Stat(docPath); err != nil {
			t.Errorf("%s：priceBasis == tax_excluded，但结论文档 %s 不可读 ⇒ 不得落到 tax_excluded",
				b.Channel, docPath)
		}
	}
}

// TestTCAC2_10_ComparableFormulaComesFromYAML 守 TC-AC2-10。
//
// 断言：comparable 的公式取自 yaml 的 meta.comparable_formula（实现与用例都从 yaml 取，
// 不各自推导）；逐渠道取值与 yaml 登记一致；comparable == true 的报价必须同 kind、
// 且 priceBasis 必须是 tax_included；构造 flight_detail + tax_included 的报价时
// comparable == true（证明公式不是恒 false）。
func TestL0_TCAC2_10_ComparableFormulaComesFromYAML(t *testing.T) {
	facts := l0ReadFacts(t)

	// ① 公式字符串：Go 侧常量必须与 yaml 的 meta.comparable_formula 逐字一致。
	if price.ComparableFormula != facts.Formula {
		t.Errorf("公式字符串不一致：Go 侧 %q，yaml meta.comparable_formula %q", price.ComparableFormula, facts.Formula)
	}

	// yaml 的规则自身必须与 yaml 的公式自洽（按公式求值 == 登记值）。
	for goID, rule := range facts.Rules {
		got, err := l0EvalFormula(facts.Formula, rule.Kind, rule.PriceBasis)
		if err != nil {
			t.Fatalf("按 yaml 公式求值失败（%s）：%v", goID, err)
		}
		if got != rule.Comparable {
			t.Errorf("%s：yaml 规则登记的 comparable = %v，但按 yaml 公式求值得到 %v（yaml 自身不自洽）",
				goID, rule.Comparable, got)
		}
	}

	// ② 逐渠道取值：实现的 comparable 必须等于 yaml 登记的值。
	for goID, rule := range facts.Rules {
		id := channelid.ID(goID)
		if got := price.BasisComparable(id); got != rule.Comparable {
			t.Errorf("%s：comparable = %v，yaml 登记的是 %v", goID, got, rule.Comparable)
		}
	}

	// yaml 的 go_id_map 登记的渠道集合必须与 Go 侧的渠道集合一致。
	if len(facts.GoIDs) != len(channelid.All()) {
		t.Errorf("yaml 的 meta.go_id_map 登记了 %d 个渠道（%v），Go 侧有 %d 个（%v）",
			len(facts.GoIDs), facts.GoIDs, len(channelid.All()), channelid.All())
	}
	for _, goID := range facts.GoIDs {
		if !channelid.Valid(channelid.ID(goID)) {
			t.Errorf("yaml 登记的 go_id %q 在 Go 侧的渠道集合里没有", goID)
		}
	}

	// ③ comparable == true 的报价必须同 kind；④ 且 priceBasis 必须是 tax_included。
	var comparableKinds []string
	var comparableBases []string
	for _, b := range price.AllBases() {
		if !price.BasisComparable(b.Channel) {
			continue
		}
		comparableKinds = append(comparableKinds, string(b.Kind))
		comparableBases = append(comparableBases, string(b.PriceBasis))
	}
	for _, k := range comparableKinds {
		if k != string(price.KindFlightDetail) {
			t.Errorf("comparable == true 的报价出现 kind = %q；必须全部同 kind（不得把 route_min 与 flight_detail 混进同一个结论）", k)
		}
	}
	for _, p := range comparableBases {
		// ⚠️ **v1.18**：公式第二条件由「必须含税」改成「口径已确证」⇒ comparable == true 的
		// 报价**可以**是 tax_excluded（首批两条明细级渠道都是）⇒ 这里只要求「口径已确证」。
		// ⚠️ **但这不代表它们互相可比** —— 不同税口径的报价不得放进同一个「最便宜」结论，
		// 那由 `Cheapest` 的**同口径分组**保证（PRD §3.4 前提 2）。
		if p == string(price.PriceBasisTaxUnknown) {
			t.Errorf("comparable == true 的报价出现 priceBasis = %q；口径未确证的报价不得可比", p)
		}
	}
	if len(comparableKinds) == 0 {
		t.Errorf("没有任何渠道的 comparable 为 true：公式被实现成恒 false 了")
	}

	// ⑤ 构造 kind == flight_detail && priceBasis == tax_included 的报价 → comparable == true。
	// 取值来自 yaml 的枚举，不在用例里另写一份。
	kindFlightDetail := ""
	for _, k := range facts.Kinds {
		if k == string(price.KindFlightDetail) {
			kindFlightDetail = k
		}
	}
	basisTaxIncluded := ""
	for _, p := range facts.PriceBases {
		if p == string(price.PriceBasisTaxIncluded) {
			basisTaxIncluded = p
		}
	}
	if kindFlightDetail == "" || basisTaxIncluded == "" {
		t.Fatalf("yaml 的枚举里没有 flight_detail / tax_included，无法构造正例")
	}
	probe := price.Quote{
		Channel:    channelid.FliggyIntlDetail,
		Kind:       price.Kind(kindFlightDetail),
		PriceBasis: price.PriceBasis(basisTaxIncluded),
		Currency:   price.CurrencyCNY,
		Passenger:  price.Passenger{Adult: 1},
	}
	if !price.QuoteComparable(probe) {
		t.Errorf("构造的 kind == %s && priceBasis == %s 的报价，comparable 必须是 true（公式不能恒为 false）",
			kindFlightDetail, basisTaxIncluded)
	}
	// 按 yaml 公式对同一组取值求值，结果必须与实现一致。
	byFormula, err := l0EvalFormula(facts.Formula, kindFlightDetail, basisTaxIncluded)
	if err != nil {
		t.Fatalf("按 yaml 公式求值失败：%v", err)
	}
	if byFormula != price.QuoteComparable(probe) {
		t.Errorf("实现的判定 = %v，yaml 公式求值 = %v，两者必须一致", price.QuoteComparable(probe), byFormula)
	}
}

// TestTCAC2_11_NoteVerbatimAndReasonCategory 守 TC-AC2-11。
//
// 断言：四个渠道的固定文案逐字等于 PRD §3.2 的文案（并与 yaml 登记一致）；
// comparable == false 的报价其 note 必须命中该渠道的理由类别（不只断言 false）；
// comparable == false 或 kind == route_min 时 note 必须非空。
func TestL0_TCAC2_11_NoteVerbatimAndReasonCategory(t *testing.T) {
	facts := l0ReadFacts(t)

	fixed := []struct {
		id       channelid.ID
		note     string
		category string
	}{
		{channelid.QunarLowprice, l0NoteQunarLowprice, "A+B+D"},
		{channelid.FliggyIntlCalendar, l0NoteFliggyIntlCal, "A"},
		{channelid.FliggyDomestic, l0NoteFliggyDomestic, "A+D"},
		{channelid.QunarList, l0NoteQunarList, "A+D"},
		{channelid.FliggyIntlDetail, l0NoteFliggyIntlDetail, "-"},
	}

	for _, c := range fixed {
		b, ok := price.BasisOf(c.id)
		if !ok {
			t.Errorf("%s：常量表里没有这个渠道", c.id)
			continue
		}
		// ① 逐字文案。
		if b.Note != c.note {
			t.Errorf("%s：note = %q，期望逐字 %q", c.id, b.Note, c.note)
		}
		// yaml 登记的文案也要一致（yaml 是共用的一份，别各写一套）。
		if rule, ok := facts.Rules[string(c.id)]; ok && rule.Note != c.note {
			t.Errorf("%s：yaml 登记的 note = %q，PRD §3.2 的文案是 %q", c.id, rule.Note, c.note)
		}

		// ② 理由类别必须命中（不只断言 comparable == false）。
		switch c.category {
		case "A+B":
			if !l0NoteHasCategoryA(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 A（粒度不同）", c.id, b.Note)
			}
			if !l0NoteHasCategoryB(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 B（新机场覆盖缺口偏高：「新机场」且「偏高」）", c.id, b.Note)
			}
		case "A+B+D":
			// 去哪儿低价库：粒度不同（A）+ 新机场覆盖缺口偏高（B）+
			// **已确证为不含税（D）** —— 2026-12-12 起 note 必须明确声明「不含机建与燃油」
			// （口径已确证为不含税，就不能再只写「聚合参考价」而不提税口径）。
			if !l0NoteHasCategoryA(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 A（粒度不同）", c.id, b.Note)
			}
			if !l0NoteHasCategoryB(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 B（新机场覆盖缺口偏高：「新机场」且「偏高」）", c.id, b.Note)
			}
			if !l0NoteHasCategoryD(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 D（已确证为不含税：明确写「不含机建」与「燃油」）", c.id, b.Note)
			}
			if l0NoteHasCategoryC(b.Note) {
				t.Errorf("%s：note %q 落成了类别 C（口径未确证），但该渠道口径已实测确证为不含税", c.id, b.Note)
			}
		case "A":
			if !l0NoteHasCategoryA(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 A（粒度不同）", c.id, b.Note)
			}
		case "C":
			if !l0NoteHasCategoryC(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 C（口径未确证：「待实测确证」或「未端到端打通」）", c.id, b.Note)
			}
		case "A+D":
			if !l0NoteHasCategoryA(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 A（粒度不同）", c.id, b.Note)
			}
			if !l0NoteHasCategoryD(b.Note) {
				t.Errorf("%s：note %q 必须命中理由类别 D（已确证为不含税：明确写「不含机建」与「燃油」）", c.id, b.Note)
			}
		}

		// ③ comparable == false 或 kind == route_min 时 note 必须非空。
		if (!price.BasisComparable(c.id) || b.Kind == price.KindRouteMin) && b.Note == "" {
			t.Errorf("%s：comparable == false 或 kind == route_min 时 note 必须非空", c.id)
		}
	}
}

// TestTCAC2_12_NoSemanticEquivalenceClaimAcrossChannels 守 TC-AC2-12。
//
// 断言：跨渠道比较不得宣称语义等价——固定文案里不得出现宣称等价的措辞；
// 去哪儿那条落 A+B、飞猪国内那条落 C；飞猪国内的 priceBasis 不得是 tax_included。
func TestL0_TCAC2_12_NoSemanticEquivalenceClaimAcrossChannels(t *testing.T) {
	// 宣称语义等价的措辞：固定文案里一律不得出现。
	claims := []string{"同口径", "可直接比较", "可以直接比较", "口径相同", "口径一致可比较"}

	for _, b := range price.AllBases() {
		for _, claim := range claims {
			if strings.Contains(b.Note, claim) {
				t.Errorf("%s：note %q 里出现了宣称语义等价的措辞 %q", b.Channel, b.Note, claim)
			}
		}
	}

	// 「等价」只允许以否定句出现（v1.18：飞猪国内的新文案已不含「等价」
	// ⇒ 实际效果是「任何渠道的固定文案都不得出现『等价』」）。
	for _, b := range price.AllBases() {
		if !strings.Contains(b.Note, "等价") {
			continue
		}
		if b.Channel != channelid.FliggyDomestic || b.Note != l0NoteFliggyDomestic {
			t.Errorf("%s：note %q 里的「等价」只允许出现在飞猪国内的否定句文案里", b.Channel, b.Note)
		}
		if !strings.Contains(b.Note, "不得宣称语义等价") {
			t.Errorf("%s：note %q 里的「等价」必须是否定句", b.Channel, b.Note)
		}
	}

	// 去哪儿（route_min）落 A+B；飞猪国内落 D（2026-12-12 起口径已实测确证为不含税）。
	ql, ok := price.BasisOf(channelid.QunarLowprice)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.QunarLowprice)
	}
	fd, ok := price.BasisOf(channelid.FliggyDomestic)
	if !ok {
		t.Fatalf("%s：常量表里没有这个渠道", channelid.FliggyDomestic)
	}
	if !l0NoteHasCategoryA(ql.Note) || !l0NoteHasCategoryB(ql.Note) {
		t.Errorf("%s：note %q 必须同时命中 A 与 B", channelid.QunarLowprice, ql.Note)
	}
	if !l0NoteHasCategoryD(fd.Note) {
		t.Errorf("%s：note %q 必须命中 D（已确证为不含税：明确写「不含机建」与「燃油」）", channelid.FliggyDomestic, fd.Note)
	}
	if l0NoteHasCategoryC(fd.Note) {
		t.Errorf("%s：note %q 落成了类别 C（口径未确证），但该渠道口径已实测确证为不含税", channelid.FliggyDomestic, fd.Note)
	}

	// 两条的 comparable 都必须是 false。
	if price.BasisComparable(channelid.QunarLowprice) {
		t.Errorf("%s：comparable 必须为 false", channelid.QunarLowprice)
	}
	if !price.BasisComparable(channelid.FliggyDomestic) {
		t.Errorf("%s：comparable 必须为 true（明细级 + 口径已确证为 tax_excluded）", channelid.FliggyDomestic)
	}

	// 飞猪国内未确证不得断言含税。
	if fd.PriceBasis == price.PriceBasisTaxIncluded {
		t.Errorf("%s：priceBasis = tax_included；未实测确证不得断言含税", channelid.FliggyDomestic)
	}
}

// TestTCAC2_13_ReasonAndFieldsAreSelfConsistent 守 TC-AC2-13。
//
// 断言：comparable == false 的每条报价其 note 必须命中它所属渠道的理由类别（不得张冠李戴）；
// 理由类别与字段不得自相矛盾——kind == route_min 的 note 必含粒度词；
// priceBasis == tax_unknown 的 note 必含「待实测确证」类措辞。
func TestL0_TCAC2_13_ReasonAndFieldsAreSelfConsistent(t *testing.T) {
	for _, b := range price.AllBases() {
		if price.BasisComparable(b.Channel) {
			// comparable == true 的报价 note 允许为空，本用例不对它做断言。
			continue
		}

		// ① 不得张冠李戴：按渠道各自应命中的类别判定。
		switch b.Channel {
		case channelid.QunarLowprice:
			// 去哪儿那条不许只写「口径未确证」——它落 A+B。
			if l0NoteHasCategoryC(b.Note) {
				t.Errorf("%s：note %q 落成了类别 C，但该渠道应当落 A+B（粒度不同 + 新机场覆盖缺口偏高）",
					b.Channel, b.Note)
			}
			if !l0NoteHasCategoryA(b.Note) || !l0NoteHasCategoryB(b.Note) {
				t.Errorf("%s：note %q 必须同时命中 A 与 B", b.Channel, b.Note)
			}
		case channelid.FliggyIntlCalendar:
			if !l0NoteHasCategoryA(b.Note) {
				t.Errorf("%s：note %q 必须命中 A", b.Channel, b.Note)
			}
		case channelid.FliggyDomestic:
			// 飞猪国内：2026-12-12 起口径已实测确证为不含税 ⇒ 落 D（明确声明不含机建与燃油），
			// 且**不得**再落 C（那是「口径未确证」的措辞）。
			if !l0NoteHasCategoryD(b.Note) {
				t.Errorf("%s：note %q 必须命中 D（已确证为不含税：明确写「不含机建」与「燃油」）",
					b.Channel, b.Note)
			}
			if l0NoteHasCategoryC(b.Note) {
				t.Errorf("%s：note %q 落成了类别 C（口径未确证），但该渠道口径已实测确证为不含税",
					b.Channel, b.Note)
			}
		case channelid.QunarList:
			// 去哪儿列表：口径已实测确证为不含税（V2′）⇒ 落 D（明确声明不含机建与燃油），
			// 且**不得**再落 C（那是「口径未确证」的措辞）。
			if !l0NoteHasCategoryD(b.Note) {
				t.Errorf("%s：note %q 必须命中 D（已确证为不含税：明确写「不含机建」与「燃油」）",
					b.Channel, b.Note)
			}
			if l0NoteHasCategoryC(b.Note) {
				t.Errorf("%s：note %q 落成了类别 C（口径未确证），但该渠道口径已实测确证为不含税",
					b.Channel, b.Note)
			}
		}

		// ② 理由与字段自洽。
		if b.Kind == price.KindRouteMin && !l0NoteHasCategoryA(b.Note) {
			t.Errorf("%s：kind == route_min，note %q 必含粒度词（航线级 / 日期级）", b.Channel, b.Note)
		}
		if b.PriceBasis == price.PriceBasisTaxUnknown && !l0NoteHasCategoryC(b.Note) {
			t.Errorf("%s：priceBasis == tax_unknown，note %q 必含「待实测确证」类措辞", b.Channel, b.Note)
		}
	}
}

// TestTCAC2_15_PriceBasisComparableAndCheapestShareOneSource 守 TC-AC2-15。
//
// 断言：priceBasis 常量、comparable 判定、cheapest 与 cheapestAny 的选取必须共用同一份
// 数据，不得各算一遍——按渠道查表与按报价判定必须一致；cheapest 与 cheapestAny 取自
// 同一份报价数据；把某条报价的 priceBasis 从 tax_unknown 改成 tax_included 时，
// comparable / cheapest / cheapestAny / note 同步变化，反向改回也同步回退。
func TestL0_TCAC2_15_PriceBasisComparableAndCheapestShareOneSource(t *testing.T) {
	// ① comparable 由同一张常量表 + 同一个公式推导，不得手写。
	for _, b := range price.AllBases() {
		want := price.EvaluateComparable(b.Kind, b.PriceBasis)
		if got := price.BasisComparable(b.Channel); got != want {
			t.Errorf("%s：BasisComparable = %v，但按同表的 (kind=%q, priceBasis=%q) 求值得 %v",
				b.Channel, got, b.Kind, b.PriceBasis, want)
		}
		stamped := l0QuoteFor(t, b.Channel, 10000)
		if got := price.QuoteComparable(stamped); got != want {
			t.Errorf("%s：QuoteComparable = %v，但 BasisComparable = %v（两处判定必须同源）", b.Channel, got, want)
		}
	}

	// ② 真实渠道表上的自洽：priceBasis == tax_unknown ⟺ note 含「待实测确证」。
	for _, b := range price.AllBases() {
		hasConfirm := strings.Contains(b.Note, "待实测确证")
		switch b.PriceBasis {
		case price.PriceBasisTaxUnknown:
			if !hasConfirm {
				t.Errorf("%s：priceBasis == tax_unknown，note %q 必须含「待实测确证」", b.Channel, b.Note)
			}
		default:
			if hasConfirm {
				t.Errorf("%s：priceBasis == %q，note %q 不应再含「待实测确证」", b.Channel, b.PriceBasis, b.Note)
			}
		}
	}

	// ③ cheapest 与 cheapestAny 取自同一份报价数据。
	// ⚠️ **v1.18**：飞猪（tax_excluded）与国际明细（tax_included）现在**都可比**，
	// 且分属**两个口径组** ⇒ 用来验「cheapest 只在同口径组内选、不与列表最低混排」。
	offers := []price.Offer{
		{Channel: channelid.FliggyDomestic, Quote: l0QuoteFor(t, channelid.FliggyDomestic, 28000)},
		{Channel: channelid.QunarLowprice, Quote: l0QuoteFor(t, channelid.QunarLowprice, 31000)},
		{Channel: channelid.FliggyIntlDetail, Quote: l0QuoteFor(t, channelid.FliggyIntlDetail, 20000)},
	}
	cheapest := price.Cheapest(offers)
	cheapestAny := price.CheapestAny(offers)
	if cheapest == nil {
		t.Fatalf("存在 comparable == true 的报价（fliggy_intl_detail），cheapest 不得为 nil")
	}
	if cheapestAny == nil {
		t.Fatalf("报价列表非空，cheapestAny 不得为 nil")
	}
	// 两个口径组各 1 条 ⇒ 并列 ⇒ 取 priceBasis 字典序小的（tax_excluded < tax_included）
	// ⇒ cheapest 落在飞猪那条（28000），**不是**列表最低的 20000（那是 tax_included 组）。
	if cheapest.Quote.TotalCents != 28000 {
		t.Errorf("cheapest.totalPrice = %d 分，期望 28000（同口径分组：主导组 tax_excluded 内最低）",
			cheapest.Quote.TotalCents)
	}
	if cheapest.Quote.PriceBasis != price.PriceBasisTaxExcluded {
		t.Errorf("cheapest.priceBasis = %q，期望 %q（cheapest 必须落在单一口径组内）",
			cheapest.Quote.PriceBasis, price.PriceBasisTaxExcluded)
	}
	if cheapestAny.Quote.TotalCents != 20000 {
		t.Errorf("cheapestAny.totalPrice = %d 分，期望 20000（列表里最低的那条，任何 kind 都算）",
			cheapestAny.Quote.TotalCents)
	}
	if cheapestAny.Quote.TotalCents > cheapest.Quote.TotalCents {
		t.Errorf("cheapestAny（%d 分）不得高于 cheapest（%d 分）：前者是列表最低，后者是主导口径组内最低",
			cheapestAny.Quote.TotalCents, cheapest.Quote.TotalCents)
	}
	// 两条都必须仍出现在完整升序列表里（不可比 ≠ 可以藏起来）。
	sorted := price.SortOffers(offers)
	if len(sorted) != 3 {
		t.Fatalf("排序结果条数 = %d，期望 3", len(sorted))
	}
	if sorted[0].Quote.TotalCents != 20000 {
		t.Errorf("排序结果首条 = %d 分，期望 20000", sorted[0].Quote.TotalCents)
	}
	if !l0ListContains(sorted, cheapestAny.Quote.TotalCents) {
		t.Errorf("cheapestAny 那条（%d 分）必须仍在排序后的完整列表里", cheapestAny.Quote.TotalCents)
	}

	// 可比子集为空 ⇒ cheapest == nil（不是空对象、不是最低价那条）。
	// ⚠️ **v1.18**：明细级且口径已确证的渠道（飞猪 / 去哪儿列表）**现在可比**
	// ⇒ 「可比子集为空」只能用**粒度不同**的渠道（route_min）构造。
	allIncomparable := []price.Offer{
		{Channel: channelid.QunarLowprice, Quote: l0QuoteFor(t, channelid.QunarLowprice, 31000)},
		{Channel: channelid.FliggyIntlCalendar, Quote: l0QuoteFor(t, channelid.FliggyIntlCalendar, 29000)},
	}
	if got := price.Cheapest(allIncomparable); got != nil {
		t.Errorf("可比子集为空时 cheapest 必须是 nil，实际 = %d 分", got.Quote.TotalCents)
	}
	if got := price.CheapestAny(allIncomparable); got == nil {
		t.Errorf("可比子集为空时 cheapestAny 仍必须给出列表最低那条")
	} else if got.Quote.TotalCents != 29000 {
		t.Errorf("cheapestAny.totalPrice = %d 分，期望 29000", got.Quote.TotalCents)
	}

	// ④ 回填模拟：把某条报价的 priceBasis 从 tax_unknown 改成 tax_excluded（口径已确证），
	// comparable / cheapest / cheapestAny 必须同步变化；改回也同步回退。
	//
	// ⚠️ **v1.18**：公式第二条件是「口径已确证」⇒ 确证为**不含税**也变可比
	// （不再只有确证为含税才可比）。
	base := price.Offer{Channel: channelid.FliggyDomestic, Quote: l0QuoteFor(t, channelid.FliggyDomestic, 28000)}
	base.Quote.PriceBasis = price.PriceBasisTaxUnknown
	confirmed := base
	confirmed.Quote.PriceBasis = price.PriceBasisTaxExcluded
	confirmed.Quote.Note = "飞猪口径已实测确证为不含税"

	if price.QuoteComparable(base.Quote) {
		t.Fatalf("前提不成立：priceBasis == tax_unknown 的报价不应可比")
	}
	if !price.QuoteComparable(confirmed.Quote) {
		t.Fatalf("前提不成立：priceBasis == tax_excluded 的 flight_detail 报价应当可比")
	}
	mixed := []price.Offer{confirmed}
	if got := price.Cheapest(mixed); got == nil {
		t.Errorf("回填后该报价可比，必须能进 cheapest")
	}
	mixed = []price.Offer{base}
	if got := price.Cheapest(mixed); got != nil {
		t.Errorf("改回 tax_unknown 后该报价不可比，不得进 cheapest")
	}
	// 反向同步：cheapestAny 不受 comparable 影响，始终是列表最低。
	if got := price.CheapestAny([]price.Offer{base, confirmed}); got == nil || got.Quote.TotalCents != 28000 {
		t.Errorf("cheapestAny 必须仍是列表最低的那条（28000 分）")
	}
	// note 与 priceBasis 不得自相矛盾：note 说确证了但 priceBasis 仍是未确证的组合不存在。
	if strings.Contains(base.Quote.Note, "已实测确证") {
		t.Errorf("%s：note %q 说确证了，但 priceBasis 仍是 tax_unknown", base.Channel, base.Quote.Note)
	}
}

// l0ListContains 判断排序结果里是否存在指定金额的报价。
func l0ListContains(offers []price.Offer, totalCents int64) bool {
	for _, o := range offers {
		if o.Quote.TotalCents == totalCents {
			return true
		}
	}
	return false
}
