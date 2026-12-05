package channel

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// factsPath 是渠道事实清单（相对本包目录）。
//
// 注意：reference/* 不在本次改动白名单里，本测试只**读**它。
const factsPath = "../../reference/channel-facts.yaml"

// goIDRe 匹配 yaml 里所有 `go_id: <值>`。
//
// 只取 ASCII 标识符：注释里用的是全角冒号「go_id：」，命中不到；
// 值里若含中文也不会被当成标识符。
var goIDRe = regexp.MustCompile(`go_id:\s*["']?([A-Za-z0-9_]+)`)

// topLevelKeyRe 匹配 yaml 的顶层键（缩进 0）。
var topLevelKeyRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*):`)

// comparableFormulaKeyRe 匹配 meta 块里的 comparable_formula 键。
//
// 只认精确键名：comparable_formula_detail 不会被误匹配（键名后必须紧跟冒号）。
var comparableFormulaKeyRe = regexp.MustCompile(`^\s+comparable_formula:\s*(.*)$`)

// TestChannelFactsGoIDContract 是 yaml go_id ↔ Go 常量的映射锁。
//
// 断言 yaml 里出现的全部 go_id 取值与 Go 侧的五个渠道常量**逐条一致**：
// 不多不少、值相同。yaml 里多一个渠道（或少一个）都会红。
func TestChannelFactsGoIDContract(t *testing.T) {
	raw, err := os.ReadFile(factsPath)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", factsPath, err)
	}
	got := map[string]bool{}
	for _, m := range goIDRe.FindAllStringSubmatch(string(raw), -1) {
		got[m[1]] = true
	}
	if len(got) == 0 {
		t.Fatalf("%s 里没有解析出任何 go_id 取值", factsPath)
	}

	want := map[string]bool{}
	for _, id := range All() {
		want[string(id)] = true
	}

	for id := range want {
		if !got[id] {
			t.Errorf("Go 常量 %q 在 %s 里没有对应的 go_id", id, factsPath)
		}
	}
	for id := range got {
		if !want[id] {
			t.Errorf("%s 里的 go_id %q 没有对应的 Go 常量", id, factsPath)
		}
	}
	if len(got) != len(want) {
		t.Errorf("go_id 取值条数 = %d，Go 常量条数 = %d，必须一一对应", len(got), len(want))
	}
}

// TestChannelConstants 锁住五个权威渠道常量的取值。
func TestChannelConstants(t *testing.T) {
	want := []struct {
		id    channelid.ID
		value string
	}{
		{ChannelQunarLowprice, "qunar_lowprice"},
		{ChannelQunarList, "qunar_list"},
		{ChannelFliggyDomestic, "fliggy_domestic"},
		{ChannelFliggyIntlCalendar, "fliggy_intl_calendar"},
		{ChannelFliggyIntlDetail, "fliggy_intl_detail"},
	}
	if len(All()) != len(want) {
		t.Fatalf("渠道数 = %d，期望 %d", len(All()), len(want))
	}
	for i, w := range want {
		if string(w.id) != w.value {
			t.Errorf("第 %d 个渠道常量 = %q，期望 %q", i+1, w.id, w.value)
		}
		if All()[i] != w.id {
			t.Errorf("All() 第 %d 个 = %q，期望 %q（顺序必须稳定）", i+1, All()[i], w.id)
		}
	}
}

// TestAllMatchesChannelIDAndPriceTable 断言渠道清单与 channelid、price 常量表三方一致。
func TestAllMatchesChannelIDAndPriceTable(t *testing.T) {
	ids := All()
	channelIDs := channelid.All()
	if len(ids) != len(channelIDs) {
		t.Fatalf("渠道数 = %d，channelid.All() = %d", len(ids), len(channelIDs))
	}
	for i := range ids {
		if ids[i] != channelIDs[i] {
			t.Errorf("第 %d 个渠道 = %q，channelid.All() = %q", i+1, ids[i], channelIDs[i])
		}
	}
	bases := price.AllBases()
	if len(bases) != len(ids) {
		t.Fatalf("price 常量表条数 = %d，渠道数 = %d", len(bases), len(ids))
	}
	for i, b := range bases {
		if b.Channel != ids[i] {
			t.Errorf("price 常量表第 %d 个 = %q，渠道清单 = %q", i+1, b.Channel, ids[i])
		}
	}
}

// TestComparableFormulaMatchesFactsYaml 是 comparable 公式的单一事实源契约测试：
// Go 侧公式（internal/price.ComparableFormula）必须与 yaml 的 meta.comparable_formula 一致。
//
//   - yaml 有该字段 → 必须一致；不一致则失败，并提示「yaml 待改」；
//   - yaml 没有该字段 → skip（reference/* 不在白名单里，改不了），不 fail。
func TestComparableFormulaMatchesFactsYaml(t *testing.T) {
	yamlValue, ok := yamlComparableFormula(t)
	if !ok {
		t.Skip("yaml 待补 meta.comparable_formula")
	}
	want := normalizeFormula(price.ComparableFormula)
	got := normalizeFormula(yamlValue)
	if got != want {
		t.Fatalf("yaml 与实现不一致，yaml 待改：yaml = %q，实现 = %q（归一化后 yaml=%q，实现=%q）",
			yamlValue, price.ComparableFormula, got, want)
	}
}

// TestFactsYamlHasComparableFormula 断言 yaml 里确实有 meta.comparable_formula，
// 且它与实现一致。
//
// 这条测试保证「读 yaml 比对公式」的契约测试当前走的是**断言分支**而不是 Skip 分支：
// 字段缺失即失败（而不是静默跳过）。
func TestFactsYamlHasComparableFormula(t *testing.T) {
	value, ok := yamlComparableFormula(t)
	if !ok {
		t.Fatalf("%s 里缺少 meta.comparable_formula，公式契约测试会走 Skip 分支", factsPath)
	}
	want := normalizeFormula(price.ComparableFormula)
	got := normalizeFormula(value)
	if got != want {
		t.Fatalf("yaml 与实现不一致，yaml 待改：yaml = %q，实现 = %q（归一化后 yaml=%q，实现=%q）",
			value, price.ComparableFormula, got, want)
	}
}

// TestPriceNormalizationRulesMatchBasisTable 把 Go 侧的 per-channel 常量表与 yaml 的
// cross_channel.price_normalization.rules 逐条比对：
//
//   - go_id 对上（yaml 的 go_id ↔ Go 渠道常量）；channel 字段必须存在；
//   - kind 对上；
//   - priceBasis 对上；
//   - note 逐字对上（PRD §3.2 是 note 的唯一权威；yaml 的 note_detail 是给人读的，不断言）；
//   - comparable 对上，且**必须等于公式求值结果**（yaml 里的 comparable 值不得手改，公式才是权威）。
//
// 谁改了 Go 侧常量或 yaml，两边都会立刻不一致报错，而不是静默漂移。
func TestPriceNormalizationRulesMatchBasisTable(t *testing.T) {
	rules := yamlPriceNormalizationRules(t)
	bases := price.AllBases()
	if len(rules) != len(bases) {
		t.Fatalf("yaml 规则条数 = %d，Go 侧渠道数 = %d，必须一一对应", len(rules), len(bases))
	}
	byGoID := make(map[string]map[string]string, len(rules))
	for _, r := range rules {
		goID := r["go_id"]
		if goID == "" {
			t.Fatalf("yaml 里有规则没有 go_id：%v", r)
		}
		if _, dup := byGoID[goID]; dup {
			t.Errorf("yaml 里 go_id %s 重复", goID)
		}
		byGoID[goID] = r
	}
	for _, b := range bases {
		rule, ok := byGoID[string(b.Channel)]
		if !ok {
			t.Errorf("yaml 的 rules 里没有 go_id = %s", b.Channel)
			continue
		}
		if rule["channel"] == "" {
			t.Errorf("yaml 里 go_id = %s 的规则缺 channel 字段", b.Channel)
		}
		if rule["kind"] != string(b.Kind) {
			t.Errorf("%s：kind = yaml %q，Go 侧 %q", b.Channel, rule["kind"], b.Kind)
		}
		if rule["priceBasis"] != string(b.PriceBasis) {
			t.Errorf("%s：priceBasis = yaml %q，Go 侧 %q", b.Channel, rule["priceBasis"], b.PriceBasis)
		}
		if rule["note"] != b.Note {
			t.Errorf("%s：note = yaml %q，Go 侧 %q（note 必须逐字相同）", b.Channel, rule["note"], b.Note)
		}
		wantComparable := price.EvaluateComparable(b.Kind, b.PriceBasis)
		if rule["comparable"] != strconv.FormatBool(wantComparable) {
			t.Errorf("%s：yaml 的 comparable = %q，公式求值 = %v（yaml 里的 comparable 不得手改，公式才是权威）",
				b.Channel, rule["comparable"], wantComparable)
		}
	}
}

// yamlPriceNormalizationRules 解析 yaml 的 cross_channel.price_normalization.rules。
//
// 返回每条规则的键值对（键名 → 值）。支持两种写法：
//
//   - 流式映射：- {channel: x, go_id: y, kind: z}
//   - 块式映射：- channel: x / go_id: y / kind: z
//
// 只读 reference/*，不改它。
func yamlPriceNormalizationRules(t *testing.T) []map[string]string {
	t.Helper()
	raw, err := os.ReadFile(factsPath)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", factsPath, err)
	}
	lines := strings.Split(string(raw), "\n")

	// 定位 cross_channel.price_normalization 段里的 rules 列表。
	rulesStart := -1
	for i, line := range lines {
		if !strings.Contains(line, "price_normalization") {
			continue
		}
		for j := i; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "rules:" {
				rulesStart = j + 1
				break
			}
		}
		if rulesStart >= 0 {
			break
		}
	}
	if rulesStart < 0 {
		t.Fatalf("%s 里找不到 cross_channel.price_normalization.rules", factsPath)
	}

	baseIndent := indentOf(lines[rulesStart-1])
	rules := []map[string]string{}
	for i := rulesStart; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "- ") && trimmed != "-" {
			continue
		}
		if indentOf(line) <= baseIndent {
			break
		}
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		rule := map[string]string{}
		if strings.HasPrefix(rest, "{") && strings.HasSuffix(rest, "}") {
			// 流式映射：一行读完。
			for _, pair := range splitFlowPairs(rest[1 : len(rest)-1]) {
				if k, v, ok := parseYAMLKeyValue(pair); ok {
					rule[k] = v
				}
			}
		} else {
			// 块式映射：当前行 + 后续缩进更深的 key: value 行。
			if k, v, ok := parseYAMLKeyValue(rest); ok {
				rule[k] = v
			}
			itemIndent := indentOf(line)
			for j := i + 1; j < len(lines); j++ {
				next := lines[j]
				if strings.TrimSpace(next) == "" {
					continue
				}
				if indentOf(next) <= itemIndent {
					break
				}
				k, v, ok := parseYAMLKeyValue(strings.TrimSpace(next))
				if !ok {
					break
				}
				rule[k] = v
				i = j
			}
		}
		// rules 里每一条都带 go_id；遇到不带 go_id 的列表项说明已经出了 rules 段。
		if _, ok := rule["go_id"]; !ok {
			break
		}
		rules = append(rules, rule)
	}
	return rules
}

// indentOf 返回行首的缩进宽度（空白字符个数）。
func indentOf(line string) int {
	n := 0
	for _, r := range line {
		if r != ' ' && r != '\t' {
			break
		}
		n++
	}
	return n
}

// splitFlowPairs 按逗号切分流式映射的内容，忽略引号内的逗号。
func splitFlowPairs(body string) []string {
	var out []string
	var cur strings.Builder
	var inQuote byte
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case inQuote != 0:
			if c == '\\' && i+1 < len(body) {
				cur.WriteByte(c)
				i++
				cur.WriteByte(body[i])
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			cur.WriteByte(c)
		case c == '"' || c == '\'':
			inQuote = c
			cur.WriteByte(c)
		case c == ',':
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

// parseYAMLKeyValue 解析 "key: value"：引号外的第一个冒号是分隔符。
func parseYAMLKeyValue(s string) (string, string, bool) {
	var inQuote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote != 0:
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
		case c == '"' || c == '\'':
			inQuote = c
		case c == ':':
			return strings.TrimSpace(s[:i]), unquoteYAML(s[i+1:]), true
		}
	}
	return "", "", false
}

// unquoteYAML 去掉标量值外面的引号，并还原转义。
func unquoteYAML(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			inner := v[1 : len(v)-1]
			if v[0] == '"' {
				inner = strings.ReplaceAll(inner, `\"`, `"`)
				inner = strings.ReplaceAll(inner, `\\`, `\`)
			} else {
				inner = strings.ReplaceAll(inner, "''", "'")
			}
			return inner
		}
	}
	return v
}

// normalizeFormula 归一化公式字符串，让两侧写法不同也能对上。
//
// 归一化规则：
//
//  1. 去掉所有空白字符；
//  2. 去掉引号（" 与 '）：yaml 里不带引号的标识符与 Go 侧带引号的写法视为相同；
//  3. "&&" 归一为 "&"，"||" 归一为 "|"；
//  4. "==" 归一为 "="（"=" 与 "==" 视为同一种写法）。
func normalizeFormula(s string) string {
	s = strings.Join(strings.Fields(s), "")
	s = strings.NewReplacer(`"`, "", `'`, "").Replace(s)
	return strings.NewReplacer("&&", "&", "||", "|", "==", "=").Replace(s)
}

// yamlComparableFormula 取出 yaml 的 meta.comparable_formula。
//
// ok=false 表示 yaml 里没有这个字段（按约定 skip，不 fail）。
func yamlComparableFormula(t *testing.T) (string, bool) {
	t.Helper()
	raw, err := os.ReadFile(factsPath)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", factsPath, err)
	}
	lines := strings.Split(string(raw), "\n")
	inMeta := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := topLevelKeyRe.FindStringSubmatch(line); m != nil {
			inMeta = m[1] == "meta"
			continue
		}
		if !inMeta {
			continue
		}
		m := comparableFormulaKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		value := strings.TrimSpace(m[1])
		// 行尾注释在 yaml 语义里不属于值。
		if idx := strings.Index(value, " #"); idx >= 0 {
			value = strings.TrimSpace(value[:idx])
		}
		// 块标量（> / |）：值在下面的缩进块里。
		if value == ">" || value == "|" || value == ">-" || value == "|-" || value == ">+" || value == "|+" {
			var sb strings.Builder
			for j := i + 1; j < len(lines); j++ {
				next := lines[j]
				if strings.TrimSpace(next) == "" {
					continue
				}
				if !strings.HasPrefix(next, " ") && !strings.HasPrefix(next, "\t") {
					break
				}
				sb.WriteString(next)
				sb.WriteString(" ")
			}
			value = strings.TrimSpace(sb.String())
		}
		if value == "" {
			return "", false
		}
		return value, true
	}
	return "", false
}

// stubAdapter 是注册表测试用的桩适配器（不是渠道实现，不含任何请求逻辑）。
type stubAdapter struct {
	id channelid.ID
}

func (s stubAdapter) ID() channelid.ID { return s.id }

// TestRegistryRegisterLookup 断言注册与查询的基本行为。
func TestRegistryRegisterLookup(t *testing.T) {
	r := NewRegistry()
	if len(r.Registered()) != 0 {
		t.Fatalf("新注册表必须是空的，实际已注册 %v", r.Registered())
	}
	stub := stubAdapter{id: ChannelFliggyDomestic}
	if err := r.Register(stub); err != nil {
		t.Fatalf("注册失败：%v", err)
	}
	got, ok := r.Lookup(ChannelFliggyDomestic)
	if !ok {
		t.Fatalf("应当能查到 %s 的适配器", ChannelFliggyDomestic)
	}
	if got.ID() != ChannelFliggyDomestic {
		t.Errorf("查到的适配器渠道 = %q，期望 %q", got.ID(), ChannelFliggyDomestic)
	}
	if ids := r.Registered(); len(ids) != 1 || ids[0] != ChannelFliggyDomestic {
		t.Errorf("已注册渠道 = %v，期望 [%s]", ids, ChannelFliggyDomestic)
	}
}

// TestRegistryRegisterRejectsBadInput 未知渠道、重复登记、空适配器都必须报错。
func TestRegistryRegisterRejectsBadInput(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(stubAdapter{id: ChannelFliggyDomestic}); err != nil {
		t.Fatalf("注册失败：%v", err)
	}
	if err := r.Register(stubAdapter{id: ChannelFliggyDomestic}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("重复登记的错误 = %v，期望 ErrInvalidInput", err)
	}
	if err := r.Register(stubAdapter{id: channelid.ID("not_a_channel")}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("未知渠道的错误 = %v，期望 ErrInvalidInput", err)
	}
	if err := r.Register(nil); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("空适配器的错误 = %v，期望 ErrInvalidInput", err)
	}
}

// TestFliggyIntlDetailHasConstantButNoDirectAdapter 断言：
// fliggy_intl_detail 的常量在（yaml go_id 对齐依赖它），但没有直连适配器实现。
func TestFliggyIntlDetailHasConstantButNoDirectAdapter(t *testing.T) {
	if string(ChannelFliggyIntlDetail) != "fliggy_intl_detail" {
		t.Fatalf("fliggy_intl_detail 常量 = %q，期望 fliggy_intl_detail", ChannelFliggyIntlDetail)
	}
	cap, ok := CapabilityOf(ChannelFliggyIntlDetail)
	if !ok {
		t.Fatalf("fliggy_intl_detail 必须在能力表里")
	}
	if !cap.Experimental {
		t.Errorf("fliggy_intl_detail 必须标记为 experimental")
	}
	r := NewRegistry()
	if _, ok := r.Lookup(ChannelFliggyIntlDetail); ok {
		t.Errorf("fliggy_intl_detail 不得有直连适配器（直连实现属二期 sidecar 范围）")
	}
	if ids := r.Registered(); len(ids) != 0 {
		t.Errorf("注册表初始必须为空（Step 1 没有直连适配器），实际 %v", ids)
	}
}

// TestCapabilities 断言每个渠道都能查到标签与能力描述，且标签与 price 常量表同源。
func TestCapabilities(t *testing.T) {
	caps := Capabilities()
	if len(caps) != len(All()) {
		t.Fatalf("能力条数 = %d，渠道数 = %d", len(caps), len(All()))
	}
	for i, c := range caps {
		if c.ID != All()[i] {
			t.Errorf("第 %d 个能力的渠道 = %q，期望 %q（顺序必须稳定）", i+1, c.ID, All()[i])
		}
		if c.Label == "" {
			t.Errorf("%s：标签不能为空", c.ID)
		}
		if c.Kind == "" || c.PriceBasis == "" {
			t.Errorf("%s：kind / priceBasis 不能为空", c.ID)
		}
		label, ok := LabelOf(c.ID)
		if !ok || label != c.Label {
			t.Errorf("%s：LabelOf = %q（ok=%v），期望 %q", c.ID, label, ok, c.Label)
		}
	}
	// 鉴权类别：只有去哪儿登录态列表需要凭证；国际明细是浏览器人机验证类。
	wantAuth := map[channelid.ID]AuthClass{
		ChannelQunarLowprice:      AuthClassNone,
		ChannelQunarList:          AuthClassCredential,
		ChannelFliggyDomestic:     AuthClassNone,
		ChannelFliggyIntlCalendar: AuthClassNone,
		ChannelFliggyIntlDetail:   AuthClassBrowserChallenge,
	}
	for id, want := range wantAuth {
		c, ok := CapabilityOf(id)
		if !ok {
			t.Errorf("%s：查不到能力描述", id)
			continue
		}
		if c.AuthClass != want {
			t.Errorf("%s：authClass = %q，期望 %q", id, c.AuthClass, want)
		}
	}
}
