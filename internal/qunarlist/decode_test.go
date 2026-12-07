package qunarlist

// 本文件是 `data` 编码串解码器的离线用例。
//
// ⚠️ 夹具**全部是自造的合成样本**（按同一套编码规则自己造的小字符串）
// —— **真实上游载荷不得进任何 _test.go / 夹具 / 报告**。

import (
	"encoding/json"
	"strings"
	"testing"
)

// encodeSample 按上游同一套规则把明文 JSON 编码成 `data` 串。
//
// 编码用的换位与解码用的换位是**同一个变换**（对合）⇒ 测试里可以直接
// 拿解码函数反向生成样本。
func encodeSample(plain string, chunk, block int) string {
	chunks := splitChunks(plain, chunk)
	unrotateChunks(chunks, chunk%block)
	return strings.Join(chunks, "")
}

// syntheticPayload 造一份**自造的**解码后载荷（结构仿上游实测形态，取值全是编的）。
func syntheticPayload() string {
	direct := map[string]any{
		"binfo": map[string]any{
			"airCode":       []any{"ZZ0001"},
			"name":          []any{"自造航司ZZ0001", "自造机型320(自造)"},
			"depAirport":    "自造出发场",
			"arrAirport":    "自造到达场",
			"depTerminal":   "T1",
			"arrTerminal":   "T2",
			"depTime":       "08:00",
			"arrTime":       "10:10",
			"totalDuration": "2时10分",
			"transCity":     "",
		},
		"flightMark": map[string]any{
			"carrier":    "ZZ",
			"planeType":  "",
			"cabinTypes": []any{"1"},
		},
		"totalPrice": "1234",
		"minPrice":   "1234",
	}
	trans := map[string]any{
		"binfo1": map[string]any{
			"airCode":       []any{"YY0001", "YY0002"},
			"names":         []any{"自造航司YY0001", "自造航司YY0002"},
			"depCity":       "自造出发城",
			"arrCity":       "自造经停城",
			"depAirport":    "自造出发场",
			"arrAirport":    "AAA",
			"depTerminal":   "T3",
			"arrTerminal":   "T4",
			"depTime":       "14:30",
			"arrTime":       "17:10",
			"arrDate":       "2027-01-07",
			"totalDuration": "26h40m",
			"transCity":     "自造经停城",
			"stop":          false,
			"stops":         false,
		},
		"binfo2": map[string]any{
			"depCity":       "自造经停城",
			"arrCity":       "自造到达城",
			"depAirport":    "BBB",
			"arrAirport":    "自造到达场",
			"depTerminal":   "T3",
			"arrTerminal":   "T4",
			"depTime":       "14:30",
			"arrTime":       "17:10",
			"arrDate":       "2027-01-07",
			"totalDuration": "26h40m",
			"transCity":     "自造经停城",
		},
		"flightMark": map[string]any{
			"carrier":    "YY/ZZ",
			"planeType":  "",
			"cabinTypes": []any{"1", "2"},
		},
		"totalPrice": "2345",
		"minPrice":   "2345",
	}
	payload := map[string]any{
		"flights":       []any{direct, trans},
		"directFlights": []any{direct},
		"transFlights":  []any{trans},
		"flightTime":    1700000000,
		"traceId":       "synthetic-trace-id",
		// 填充字段：保证样本长度超过 6 个分块（换位要动到第 k 块才有效果）。
		"filler": strings.Repeat("填", 3600),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// TestDecodeData_正常解码：按实测参数编码的样本能原样解回来。
func TestDecodeData_正常解码(t *testing.T) {
	plain := syntheticPayload()
	encoded := encodeSample(plain, decodeChunkSize, decodeBlockSize)
	if encoded == plain {
		t.Fatal("样本没被编码，测不到解码路径")
	}
	if len(plain) <= decodeChunkSize {
		t.Fatalf("样本长度 %d 不超过分块长度 %d，测不到分块路径", len(plain), decodeChunkSize)
	}
	got, err := decodeData(encoded)
	if err != nil {
		t.Fatalf("decodeData 报错：%v", err)
	}
	if string(got) != plain {
		t.Fatal("解码结果与原文不一致")
	}
}

// TestDecodeData_明文与短输入：整串已经是合法 JSON 时原样返回（上游未编码的老形态）。
func TestDecodeData_明文与短输入(t *testing.T) {
	plain := `{"flights":[]}`
	got, err := decodeData(plain)
	if err != nil {
		t.Fatalf("decodeData 报错：%v", err)
	}
	if string(got) != plain {
		t.Errorf("明文输入应原样返回，实际 %q", string(got))
	}
}

// TestDecodeData_空输入报错：空串 / 纯空白 ⇒ 报错（不静默吞掉）。
func TestDecodeData_空输入报错(t *testing.T) {
	for _, in := range []string{"", "   ", "\n\t "} {
		if _, err := decodeData(in); err == nil {
			t.Errorf("空输入 %q 应当报错", in)
		}
	}
}

// TestDecodeData_非法输入报错：解不出合法 JSON ⇒ 报错（不静默吞掉）。
func TestDecodeData_非法输入报错(t *testing.T) {
	cases := map[string]string{
		"非JSON文本": "这不是 JSON，也不是编码串",
		"半截JSON":  `{"flights":[{"binfo":`,
		"只有括号":    "{",
		"随机字符":    "",
		"数字文本":    "12345",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeData(in); err == nil {
				t.Errorf("非法输入 %q 应当报错", in)
			}
		})
	}
}

// TestDecodeData_参数变化仍能解出：上游换了分块长度 / 块基数时，
// 解码器应按「解出来必须是合法 JSON」反推参数，而不是直接失败。
func TestDecodeData_参数变化仍能解出(t *testing.T) {
	plain := syntheticPayload()
	encoded := encodeSample(plain, 100, 3)
	got, err := decodeData(encoded)
	if err != nil {
		t.Fatalf("换参数后 decodeData 报错：%v", err)
	}
	if string(got) != plain {
		t.Fatal("换参数后解码结果与原文不一致")
	}
}

// TestDecodeDataWith_参数非法报错：分块参数不合法 ⇒ 报错。
func TestDecodeDataWith_参数非法报错(t *testing.T) {
	for _, tc := range []struct{ chunk, block int }{{0, 8}, {541, 0}, {-1, 8}} {
		if _, err := decodeDataWith("{}", tc.chunk, tc.block); err == nil {
			t.Errorf("参数 chunk=%d block=%d 应当报错", tc.chunk, tc.block)
		}
	}
}

// TestSplitChunks_按码元切：多字节字符不能被切坏（按字节切会错位）。
func TestSplitChunks_按码元切(t *testing.T) {
	got := splitChunks("中文abc", 2)
	want := []string{"中文", "ab", "c"}
	if len(got) != len(want) {
		t.Fatalf("切块数 = %d，期望 %d（实际 %q）", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 块 = %q，期望 %q", i, got[i], want[i])
		}
	}
	// 代理对（emoji）占 2 个码元，且**不**被切成两半。
	if got := splitChunks("😀中", 2); len(got) != 2 || got[0] != "😀" || got[1] != "中" {
		t.Errorf("代理对切块 = %q，期望 [\"😀\" \"中\"]", got)
	}
}

// TestUnrotateChunks_对合：换位是互不相交的交换 ⇒ 施加两次回到原样。
func TestUnrotateChunks_对合(t *testing.T) {
	chunks := []string{"0", "1", "2", "3", "4", "5", "6", "7"}
	before := append([]string(nil), chunks...)
	unrotateChunks(chunks, 5)
	if equalStrings(chunks, before) {
		t.Fatal("换位没生效，测不到换位路径")
	}
	unrotateChunks(chunks, 5)
	if !equalStrings(chunks, before) {
		t.Errorf("换位两次没回到原样：%q", chunks)
	}
}

// equalStrings 比较两个字符串切片。
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestParseResponse_解码形态：`data` 是编码串时，先解码再取航班数组与价格。
func TestParseResponse_解码形态(t *testing.T) {
	plain := syntheticPayload()
	encoded := encodeSample(plain, decodeChunkSize, decodeBlockSize)
	raw := marshalResponse(t, encoded)

	flights, err := parseResponse(raw)
	if err != nil {
		t.Fatalf("不应报错：%v", err)
	}
	if len(flights) != 2 {
		t.Fatalf("航班数 = %d，期望 2", len(flights))
	}

	direct := flights[0]
	if direct.FlightNo != "ZZ0001" {
		t.Errorf("直飞航班号 = %q，期望 %q", direct.FlightNo, "ZZ0001")
	}
	if direct.Airline != "ZZ" {
		t.Errorf("直飞航司 = %q，期望 %q", direct.Airline, "ZZ")
	}
	if direct.DepAirport != "自造出发场" || direct.ArrAirport != "自造到达场" {
		t.Errorf("直飞机场 = %q / %q，期望 自造出发场 / 自造到达场", direct.DepAirport, direct.ArrAirport)
	}
	if direct.DepTerminal != "T1" || direct.ArrTerminal != "T2" {
		t.Errorf("直飞航站楼 = %q / %q，期望 T1 / T2", direct.DepTerminal, direct.ArrTerminal)
	}
	if direct.DepTime != "08:00" || direct.ArrTime != "10:10" {
		t.Errorf("直飞时刻 = %q / %q，期望 08:00 / 10:10", direct.DepTime, direct.ArrTime)
	}
	if direct.Duration != "2时10分" {
		t.Errorf("直飞时长 = %q，期望 %q", direct.Duration, "2时10分")
	}
	if direct.Stops != "0" {
		t.Errorf("直飞经停 = %q，期望 %q", direct.Stops, "0")
	}
	if direct.Aircraft != "自造机型320(自造)" {
		t.Errorf("直飞机型 = %q，期望 %q", direct.Aircraft, "自造机型320(自造)")
	}
	if direct.Price != 1234 || direct.PriceSource != "top.totalPrice" {
		t.Errorf("直飞价格 = %d（来源 %q），期望 1234（来源 top.totalPrice）", direct.Price, direct.PriceSource)
	}

	trans := flights[1]
	if trans.FlightNo != "YY0001/YY0002" {
		t.Errorf("中转航班号 = %q，期望 %q", trans.FlightNo, "YY0001/YY0002")
	}
	if trans.Airline != "YY/ZZ" {
		t.Errorf("中转航司 = %q，期望 %q", trans.Airline, "YY/ZZ")
	}
	// 出发侧取 binfo1（名称），到达侧取 binfo2（名称）。
	if trans.DepAirport != "自造出发场" {
		t.Errorf("中转出发场 = %q，期望 %q", trans.DepAirport, "自造出发场")
	}
	if trans.ArrAirport != "自造到达场" {
		t.Errorf("中转到达场 = %q，期望 %q", trans.ArrAirport, "自造到达场")
	}
	if trans.DepTime != "14:30" || trans.ArrTime != "17:10" {
		t.Errorf("中转时刻 = %q / %q，期望 14:30 / 17:10", trans.DepTime, trans.ArrTime)
	}
	if trans.Duration != "26h40m" {
		t.Errorf("中转时长 = %q，期望 %q", trans.Duration, "26h40m")
	}
	if trans.Stops != "1" {
		t.Errorf("中转经停 = %q，期望 %q", trans.Stops, "1")
	}
	if trans.Aircraft != "" {
		t.Errorf("中转机型 = %q，期望空（上游没给）", trans.Aircraft)
	}
	if trans.Price != 2345 || trans.PriceSource != "top.totalPrice" {
		t.Errorf("中转价格 = %d（来源 %q），期望 2345（来源 top.totalPrice）", trans.Price, trans.PriceSource)
	}
}

// TestParseResponse_解码失败报错：`data` 是解不开的字符串 ⇒ 报错，**不**静默 0 条。
func TestParseResponse_解码失败报错(t *testing.T) {
	raw := marshalResponse(t, "这不是编码串")
	flights, err := parseResponse(raw)
	if err == nil {
		t.Fatalf("解不开时应当报错，实际返回 %d 条", len(flights))
	}
	if flights != nil {
		t.Errorf("解不开时不应返回航班，实际返回 %d 条", len(flights))
	}
}

// marshalResponse 把 `data` 装进上游那种响应外壳（data 是字符串）。
func marshalResponse(t *testing.T, encoded string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"code": 0,
		"ret":  true,
		"msg":  "OK",
		"data": encoded,
	})
	if err != nil {
		t.Fatalf("拼响应体失败：%v", err)
	}
	return raw
}
