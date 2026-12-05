package price

import (
	"errors"
	"math"
	"testing"

	"flight-mcp/internal/apperr"
)

// TestYuanToCents 元 → 分 的换算。
func TestYuanToCents(t *testing.T) {
	cases := []struct {
		yuan float64
		want int64
	}{
		{0, 0},
		{1, 100},
		{329, 32900},
		{329.5, 32950},
		{0.29, 29},
		{0.07, 7},
		{1096.00, 109600},
		{12.345, 1235}, // 四舍五入到分
	}
	for _, c := range cases {
		got, err := YuanToCents(c.yuan)
		if err != nil {
			t.Errorf("YuanToCents(%v) 报错：%v", c.yuan, err)
			continue
		}
		if got != c.want {
			t.Errorf("YuanToCents(%v) = %d，期望 %d", c.yuan, got, c.want)
		}
	}
}

// TestYuanToCentsInvalid 非法金额必须报错，不许 panic、不许静默当成 0。
func TestYuanToCentsInvalid(t *testing.T) {
	cases := []float64{-1, -0.01, math.NaN(), math.Inf(1), math.Inf(-1), 1e12}
	for _, yuan := range cases {
		got, err := YuanToCents(yuan)
		if err == nil {
			t.Errorf("YuanToCents(%v) 应当报错，实际返回 %d", yuan, got)
			continue
		}
		if !errors.Is(err, apperr.ErrInvalidInput) {
			t.Errorf("YuanToCents(%v) 的错误类型 = %v，期望 ErrInvalidInput", yuan, err)
		}
	}
}

// TestCentsToYuan 分 → 元 的换算。
func TestCentsToYuan(t *testing.T) {
	cases := []struct {
		cents int64
		want  float64
	}{
		{0, 0},
		{32900, 329},
		{32950, 329.5},
		{109600, 1096},
		{-100, -1},
	}
	for _, c := range cases {
		if got := CentsToYuan(c.cents); got != c.want {
			t.Errorf("CentsToYuan(%d) = %v，期望 %v", c.cents, got, c.want)
		}
	}
}

// TestCentsRoundTrip 分 ↔ 元 往返必须无损（分是精确单位）。
func TestCentsRoundTrip(t *testing.T) {
	for _, cents := range []int64{0, 1, 99, 100, 32900, 32901, 109600} {
		got, err := YuanToCents(CentsToYuan(cents))
		if err != nil {
			t.Fatalf("往返失败：%v", err)
		}
		if got != cents {
			t.Errorf("往返 %d 分得到 %d 分", cents, got)
		}
	}
}

// TestParseYuanToCents 解析上游的元字符串（去哪儿低价库的 price 就是字符串）。
func TestParseYuanToCents(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"329", 32900},
		{"329.5", 32950},
		{"329.50", 32950},
		{" 329 ", 32900},
		{"0.29", 29},
		{"1096.00", 109600},
	}
	for _, c := range cases {
		got, err := ParseYuanToCents(c.in)
		if err != nil {
			t.Errorf("ParseYuanToCents(%q) 报错：%v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseYuanToCents(%q) = %d，期望 %d", c.in, got, c.want)
		}
	}
}

// TestParseYuanToCentsInvalid 非法字符串必须报错。
func TestParseYuanToCentsInvalid(t *testing.T) {
	for _, s := range []string{"", "   ", "abc", "329.5abc", "1,299", "--1", "NaN", "Inf"} {
		got, err := ParseYuanToCents(s)
		if err == nil {
			t.Errorf("ParseYuanToCents(%q) 应当报错，实际返回 %d", s, got)
			continue
		}
		if !errors.Is(err, apperr.ErrInvalidInput) {
			t.Errorf("ParseYuanToCents(%q) 的错误类型 = %v，期望 ErrInvalidInput", s, err)
		}
	}
}

// TestCheckTotalConsistent 票价 + 税 = 总价 的校验（容差 1 分）。
func TestCheckTotalConsistent(t *testing.T) {
	cases := []struct {
		fare  int64
		tax   int64
		total int64
		ok    bool
	}{
		{28000, 0, 28000, true},
		{28000, 2000, 30000, true},
		{28000, 2000, 30001, true},  // 误差 1 分：容差内
		{28000, 2000, 29999, true},  // 误差 1 分：容差内
		{28000, 2000, 30002, false}, // 误差 2 分：超容差
		{28000, 2000, 27000, false},
		{-1, 0, -1, false},
	}
	for _, c := range cases {
		err := CheckTotalConsistent(c.fare, c.tax, c.total)
		if c.ok && err != nil {
			t.Errorf("CheckTotalConsistent(%d, %d, %d) 应当通过，实际报错：%v", c.fare, c.tax, c.total, err)
		}
		if !c.ok {
			if err == nil {
				t.Errorf("CheckTotalConsistent(%d, %d, %d) 应当报错", c.fare, c.tax, c.total)
				continue
			}
			if !errors.Is(err, apperr.ErrInvalidInput) {
				t.Errorf("CheckTotalConsistent(%d, %d, %d) 的错误类型 = %v，期望 ErrInvalidInput", c.fare, c.tax, c.total, err)
			}
		}
	}
}
