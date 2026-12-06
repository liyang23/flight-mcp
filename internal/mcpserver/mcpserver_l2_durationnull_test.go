package mcpserver_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"flight-mcp/internal/mcpserver"
)

// 本文件是 L2（出参层字段契约）的时长「未知」守门位。
//
// 覆盖口径：PRD v1.8 澄清（`d1a8193` / `35edfca`，版本号未动）三处里的两处 ——
//
//	① §3.2：`segments[].durationMin` 拿不到该航段的真实起降时刻 ⇒ 出 `null`（**不写 0**）；
//	   判「未知」只认 `durationKnown`，不认「数值是不是 0」。
//	② §7.6：**对外响应不得在 option 的 leg 上另加 `durationMin`** —— option 的 leg 只有
//	   出发/到达/日期与该段的 `totalPrice` / `quote` / `priced`；逐航段时长已由报价的
//	   `segments[].durationMin` 表达。
//
// 为什么单独守 ②：领域层 `internal/suggest/types.go` 的 `Leg.DurationMin` 注释里写着
// 「第三批出参映射（internal/mcpserver 的 ItineraryLeg 逐段 durationMin *int）」——
// 那条注释与 PRD §7.6 的新禁令冲突，第三批若照着它实现就会把逐段时长搬到对外 leg 上。
// 本文件用反射把这条禁令钉死，注释与实现哪边动都会立刻报红。
//
// 为什么用反射按 json tag 定位字段：
//   本包是研发在途文件所在目录，Go 字段名可能被调整；按对外字段名（PRD 锁死）定位
//   可以做到 Go 字段改名时断言仍然有效，且**新增/删除对外字段**都能被抓到。
//
// 铁律：纯反射 + 纯序列化，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用假值，不构造、不读取、不断言任何真实凭证。

// l2SegmentDurationField 按对外 json tag 定位 Segment 里代表该航段时长的字段。
func l2SegmentDurationField(t *testing.T) reflect.StructField {
	t.Helper()
	ty := reflect.TypeOf(mcpserver.Segment{})
	for i := 0; i < ty.NumField(); i++ {
		f := ty.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "durationMin" {
			return f
		}
	}
	t.Fatalf("mcpserver.Segment 缺少 json tag 为 \"durationMin\" 的字段（PRD §3.2 锁定的对外字段名）")
	return reflect.StructField{}
}

// l2ItineraryLegType 返回对外 option 逐段用的类型（mcpserver.ItineraryLeg）。
func l2ItineraryLegType() reflect.Type {
	return reflect.TypeOf(mcpserver.ItineraryLeg{})
}

// TestL2_SegmentDurationMinIsNullWhenUnknown 覆盖 PRD §3.2 + §7.6：
// 拿不到该航段的真实起降时刻时，`segments[].durationMin` 必须是 null，不得是 0；
// 反过来，**已知 0 是合法值**（0 分钟的真实航段虽然现实中不会发生，但语义上
// 「值是 0」与「未知」必须可区分），不得被改写成 null。
func TestL2_SegmentDurationMinIsNullWhenUnknown(t *testing.T) {
	f := l2SegmentDurationField(t)

	// 字段类型必须是 *int：拿不到时刻时才能表达「未知」（nil），而不是用 0 顶替。
	if f.Type.Kind() != reflect.Ptr || f.Type.Elem().Kind() != reflect.Int {
		t.Fatalf("segments[].durationMin 字段类型 = %v，期望 *int（拿不到时必须是 nil，不能是 0）", f.Type)
	}

	// 情形一：拿不到该航段的时刻 → 字段保持 nil → 对外必须是 null，且不得是 0。
	var s mcpserver.Segment
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("json.Marshal 报错：%v", err)
	}
	if !strings.Contains(string(raw), `"durationMin":null`) {
		t.Errorf("拿不到该航段时刻时 segments[].durationMin 必须序列化成 null，实际 %s", raw)
	}
	if strings.Contains(string(raw), `"durationMin":0`) {
		t.Errorf("拿不到该航段时刻时 segments[].durationMin 不得是 0（0 与「未知」必须可区分），实际 %s", raw)
	}

	// 情形二：拿到了时刻、该段时长就是 0 分钟 → 对外必须是 0，不是 null。
	// 这一条保证「null ⇔ 拿不到时刻」是双向可判的（PRD §7.6：已知 0 是合法值）。
	zero := 0
	v := reflect.ValueOf(&s).Elem()
	v.FieldByIndex(f.Index).Set(reflect.ValueOf(&zero))
	rawWithZero, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("json.Marshal 报错：%v", err)
	}
	if !strings.Contains(string(rawWithZero), `"durationMin":0`) {
		t.Errorf("拿到时刻且该段时长为 0 分钟时 segments[].durationMin 必须序列化成 0，实际 %s", rawWithZero)
	}
	if strings.Contains(string(rawWithZero), `"durationMin":null`) {
		t.Errorf("拿到时刻且该段时长为 0 分钟时 segments[].durationMin 不得是 null，实际 %s", rawWithZero)
	}
}

// TestL2_OptionLegHasNoDurationField 覆盖 PRD §7.6 的新禁令：
// **对外响应不得在 option 的 leg 上另加 `durationMin`** —— 逐航段时长已由报价的
// `segments[].durationMin` 表达（且只在明细级报价时才有），option 级的时长只用
// `totalDurationMin` / `transferDurationMin` / `durationKnown`。
//
// 断言方式：对外 option 逐段统一用 mcpserver.ItineraryLeg，该类型里不得存在
// `durationMin`（对外字段名）或 `DurationMin`（Go 字段名）字段；同时三个对外结构
// （方案入参 / 比价结果 / 候选变体）的 legs 字段都必须用这个类型 —— 否则另起一个
// 带时长的 leg 类型就能绕过这条禁令。
func TestL2_OptionLegHasNoDurationField(t *testing.T) {
	legType := l2ItineraryLegType()

	// 一、ItineraryLeg 本身不得带任何时长字段。
	for i := 0; i < legType.NumField(); i++ {
		f := legType.Field(i)
		jsonName := strings.Split(f.Tag.Get("json"), ",")[0]
		if jsonName == "durationMin" {
			t.Errorf("对外 option 的 leg 上不得有 durationMin 字段（PRD §7.6）：mcpserver.ItineraryLeg.%s 的 json tag = %q",
				f.Name, f.Tag.Get("json"))
		}
		if f.Name == "DurationMin" {
			t.Errorf("对外 option 的 leg 上不得有时长字段（PRD §7.6）：mcpserver.ItineraryLeg.%s 不得存在", f.Name)
		}
	}

	// 二、三个对外结构的 legs 字段都必须用 ItineraryLeg —— 另起类型就绕过了禁令。
	cases := []struct {
		name string
		typ  reflect.Type
	}{
		{"ItineraryOption", reflect.TypeOf(mcpserver.ItineraryOption{})},
		{"ComparedOption", reflect.TypeOf(mcpserver.ComparedOption{})},
		{"SuggestedVariant", reflect.TypeOf(mcpserver.SuggestedVariant{})},
	}
	for _, c := range cases {
		f, ok := c.typ.FieldByName("Legs")
		if !ok {
			t.Errorf("mcpserver.%s 缺少 Legs 字段（PRD §4.5 / §4.6 的 options[].legs）", c.name)
			continue
		}
		if f.Type != reflect.SliceOf(legType) {
			t.Errorf("mcpserver.%s.Legs 的类型 = %v，期望 []mcpserver.ItineraryLeg（对外 option 逐段必须统一类型，否则时长禁令会被绕过）",
				c.name, f.Type)
		}
	}
}
