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

// splitChunksSpec 按**上游的切块规则**把字符串切成「整块数组 + 末尾残段」。
//
// 上游（t1000）原文：`arr = data.match(/[\w\W]{N}/g)` ⇒ 正则只返回**整块**
// （末尾不足 N 的残段**不在数组里**），残段另由 `RegExp["$'"]` 取出、原样接回串尾。
//
// ⚠ 本函数**不复用生产代码的切块**：两边共用同一个实现的话，一起错也能往返通过
// ⇒ 测不出「残段被换位」这个 bug。
func splitChunksSpec(s string, units int) (chunks []string, tail string) {
	if units <= 0 {
		return []string{s}, ""
	}
	var buf strings.Builder
	count := 0
	flush := func() {
		chunks = append(chunks, buf.String())
		buf.Reset()
		count = 0
	}
	for _, r := range s {
		width := 1
		if r > 0xFFFF {
			width = 2
		}
		if buf.Len() > 0 && count+width > units {
			flush()
		}
		buf.WriteRune(r)
		count += width
	}
	if count == units {
		flush() // 刚好一整块 ⇒ 也是整块
		return chunks, ""
	}
	return chunks, buf.String() // 末尾残段（可能为空串）
}

// encodeSample 按上游同一套规则把明文 JSON 编码成 `data` 串。
//
// 编码用的换位与解码用的换位是**同一个变换**（对合）⇒ 测试里可以直接
// 拿解码函数反向生成样本。
//
// 末尾残段**不参与换位**、原样留在串尾（与上游的编码侧一致）。
func encodeSample(plain string, chunk, block int) string {
	chunks, tail := splitChunksSpec(plain, chunk)
	unrotateChunks(chunks, chunk%block)
	return strings.Join(chunks, "") + tail
}

// syntheticPayload 造一份**自造的**解码后载荷（结构仿上游实测形态，取值全是编的）。
func syntheticPayload() string {
	return syntheticPayloadOfLen(3600)
}

// syntheticPayloadOfLen 造一份自造载荷，filler 长度可调 ⇒ 载荷**码元长度**可调。
//
// 用途：把「末尾残段块」的下标摆到指定位置（见 TestDecodeData_末块残段原样接回）。
func syntheticPayloadOfLen(fillerLen int) string {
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
		"filler": strings.Repeat("填", fillerLen),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// fillerForUnits 算出「要把载荷凑到 totalUnits 个码元，filler 该多长」。
//
// filler 用的是「填」（BMP 内单个码元）⇒ 长度可精确控制。
func fillerForUnits(totalUnits int) int {
	return totalUnits - len([]rune(syntheticPayloadOfLen(0)))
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

// TestDecodeData_末块残段原样接回：上游切块用 `data.match(/[\w\W]{N}/g)`
// ⇒ 只取**整块**；末尾不足 N 的**残段**由 `RegExp["$'"]` 取出、**原样接回串尾**。
//
// 若把残段也塞进块数组参与换位，它会被搬走 ⇒ 还原不出原文。
//
// 本用例**刻意**把残段块的下标摆进换位对里 —— 否则这条路径根本走不到，
// 用例会「绿着骗人」。
func TestDecodeData_末块残段原样接回(t *testing.T) {
	const chunk, block = 541, 8
	k := chunk % block // 5
	// 换位对是 (m*(k+1), m*(k+1)+k)；残段块的下标 = 整块数 q，
	// 它被搬走当且仅当 (q-k)%(k+1) == 0 ⇒ 取 q ≡ k (mod k+1)。
	q := k + (k + 1) // 11
	if (q-k)%(k+1) != 0 {
		t.Fatalf("用例前提不成立：q=%d k=%d ⇒ 残段不会被换位，测不到这条路径", q, k)
	}
	// 末尾留 100 个码元的残段（非空 ⇒ 真的走「残段」分支）。
	total := q*chunk + 100
	filler := fillerForUnits(total)
	if filler < 0 {
		t.Fatalf("凑不出 %d 码元的载荷（基础长度已超过）", total)
	}
	plain := syntheticPayloadOfLen(filler)
	if got := len([]rune(plain)); got != total {
		t.Fatalf("载荷码元长度 %d，期望 %d", got, total)
	}

	encoded := encodeSample(plain, chunk, block)
	got, err := decodeData(encoded)
	if err != nil {
		t.Fatalf("decodeData 报错：%v（末尾残段被换位 ⇒ 还原不出原文）", err)
	}
	if string(got) != plain {
		t.Fatal("解码结果与原文不一致（末尾残段没被原样接回）")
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

// TestSplitChunks_按码元切：多字节字符不能被切坏（按字节切会错位）；
// 末尾不足一块的**残段不进块数组**（上游 `match(/[\w\W]{N}/g)` 的行为）。
func TestSplitChunks_按码元切(t *testing.T) {
	got, tail := splitChunks("中文abc", 2)
	want := []string{"中文", "ab"}
	if len(got) != len(want) {
		t.Fatalf("切块数 = %d，期望 %d（实际 %q）", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 块 = %q，期望 %q", i, got[i], want[i])
		}
	}
	if tail != "c" {
		t.Errorf("末尾残段 = %q，期望 %q", tail, "c")
	}
	// 长度正好是整数块 ⇒ 没有残段。
	if got, tail := splitChunks("中文ab", 2); len(got) != 2 || tail != "" {
		t.Errorf("整数块切分 = %q + 残段 %q，期望 2 块且残段为空", got, tail)
	}
	// 代理对（emoji）占 2 个码元，且**不**被切成两半。
	if got, tail := splitChunks("😀中", 2); len(got) != 1 || got[0] != "😀" || tail != "中" {
		t.Errorf("代理对切块 = %q + 残段 %q，期望 [\"😀\"] + \"中\"", got, tail)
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
