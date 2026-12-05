package mcpserver_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"flight-mcp/internal/mcpserver"
)

// 本文件是 L1/L2 批次（内部纯函数契约）的 mcpserver 侧 L2 用例。
//
// 覆盖口径：PM 2026-12-05 裁定 ③ —— **durationKnown == false 时，对外的 totalDurationMin
// 必须是 null，不是 0**（PRD §7.5 / §7.6 诚实性要求：拿不到真实起降时刻时，
// 「不知道总时长」和「总时长是 0 分钟」必须可区分）。
//
// 代码侧落点：internal/mcpserver/types.go 的 Quote.TotalDurationMin 是 *int，
// nil → 序列化成 null；非 nil → 序列化成数字。
//
// 为什么用反射按 json tag 定位字段：
//   本包是研发在途文件所在目录，字段名可能被调整；按 json tag（对外字段名，
//   PRD §7.5 锁死）定位可以在 Go 字段改名时不至于编译失败，断言仍然有效。
//
// 命名与包约定：与同目录的 tools_test.go 并存（同为外部测试包 mcpserver_test），
// 包级标识符一律加 l2_ 前缀避免重名；L2 一律用 TestL2_ 前缀，文件名 *_l2_test.go。
//
// 铁律：纯序列化，不触网、不读时钟、不用随机源、不引入任何外部依赖；
// 全程只用 SENTINEL_* 假值，不构造、不读取、不断言任何真实凭证。

// l2DurationField 按对外 json tag 定位 Quote 里代表总时长的字段。
func l2DurationField(t *testing.T) reflect.StructField {
	t.Helper()
	ty := reflect.TypeOf(mcpserver.Quote{})
	for i := 0; i < ty.NumField(); i++ {
		f := ty.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "totalDurationMin" {
			return f
		}
	}
	t.Fatalf("mcpserver.Quote 缺少 json tag 为 \"totalDurationMin\" 的字段（PRD §7.5 锁定的对外字段名）")
	return reflect.StructField{}
}

// TestL2_TotalDurationMinIsNullWhenDurationUnknown 覆盖 PM 2026-12-05 裁定 ③：
// 拿不到真实起降时刻（durationKnown == false）时，对外 totalDurationMin 必须是 null，不得是 0。
func TestL2_TotalDurationMinIsNullWhenDurationUnknown(t *testing.T) {
	f := l2DurationField(t)

	// 字段类型必须是 *int：拿不到时刻时才能表达「未知」（nil），而不是用 0 顶替。
	if f.Type.Kind() != reflect.Ptr || f.Type.Elem().Kind() != reflect.Int {
		t.Fatalf("totalDurationMin 字段类型 = %v，期望 *int（拿不到时必须是 nil，不能是 0）", f.Type)
	}

	// 情形一：拿不到时刻 → 字段保持 nil → 对外必须是 null。
	var q mcpserver.Quote
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatalf("json.Marshal 报错：%v", err)
	}
	if !strings.Contains(string(raw), `"totalDurationMin":null`) {
		t.Errorf("拿不到真实时刻时 totalDurationMin 必须序列化成 null，实际 %s", raw)
	}
	if strings.Contains(string(raw), `"totalDurationMin":0`) {
		t.Errorf("拿不到真实时刻时 totalDurationMin 不得是 0（0 与「未知」必须可区分），实际 %s", raw)
	}

	// 情形二：确实拿到了时刻、总时长就是 0 分钟 → 对外必须是 0，不是 null。
	// 这一条是为了保证「null ⇔ 拿不到时刻」这个语义是双向可判的。
	zero := 0
	v := reflect.ValueOf(&q).Elem()
	v.FieldByIndex(f.Index).Set(reflect.ValueOf(&zero))
	rawWithZero, err := json.Marshal(q)
	if err != nil {
		t.Fatalf("json.Marshal 报错：%v", err)
	}
	if !strings.Contains(string(rawWithZero), `"totalDurationMin":0`) {
		t.Errorf("拿到时刻且总时长为 0 分钟时 totalDurationMin 必须序列化成 0，实际 %s", rawWithZero)
	}
	if strings.Contains(string(rawWithZero), `"totalDurationMin":null`) {
		t.Errorf("拿到时刻且总时长为 0 分钟时 totalDurationMin 不得是 null，实际 %s", rawWithZero)
	}
}
