package price

import (
	"math"
	"strconv"
	"strings"

	"flight-mcp/internal/apperr"
)

// 本文件只做金额换算，方向固定：
//
//	对外（协议层）：元，可带两位小数（见 mcpserver.Money）
//	内部（本包）：整数分，一律用 int64 存储与运算
//
// 内部一律用分，避免浮点累加误差；换算只在这一处发生。

// maxYuanAmount 是可解析的最大「元」金额（十亿元）。
//
// 超过它一律按非法输入处理：机票价格不可能到这个量级，而浮点数在这个量级
// 已经无法精确表示到分，硬转会静默丢精度。
const maxYuanAmount = 1e9

// YuanToCents 把「元」换算成整数分（四舍五入到分）。
//
// 负数、NaN、Inf、超出上限的金额一律返回 apperr.ErrInvalidInput。
func YuanToCents(yuan float64) (int64, error) {
	if math.IsNaN(yuan) || math.IsInf(yuan, 0) {
		return 0, invalidAmount("price.YuanToCents", "金额不是有限数")
	}
	if yuan < 0 {
		return 0, invalidAmount("price.YuanToCents", "金额为负数")
	}
	if yuan > maxYuanAmount {
		return 0, invalidAmount("price.YuanToCents", "金额超出可表示范围")
	}
	return int64(math.Round(yuan * 100)), nil
}

// CentsToYuan 把整数分换算回「元」。
func CentsToYuan(cents int64) float64 {
	return float64(cents) / 100
}

// ParseYuanToCents 解析上游给的「元」字符串并换算成整数分。
//
// 去哪儿低价库的 price 字段就是字符串（如 "329"、"329.5"），解析失败必须报错，
// 不允许 panic，也不允许静默当成 0。
func ParseYuanToCents(s string) (int64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, invalidAmount("price.ParseYuanToCents", "金额为空")
	}
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0, invalidAmount("price.ParseYuanToCents", "金额不是合法数字："+trimmed)
	}
	return YuanToCents(f)
}

// TotalConsistent 判断「票价 + 税 = 总价」是否成立，允许误差不超过 1 分。
func TotalConsistent(fareCents, taxCents, totalCents int64) bool {
	return CheckTotalConsistent(fareCents, taxCents, totalCents) == nil
}

// CheckTotalConsistent 校验「票价 + 税 = 总价」的一致性（PRD §3.2：两者之和必须等于
// totalPrice，误差 ≤ 0.01 元）。
//
// 内部用分比较，容差 1 分。不一致时返回 apperr.ErrInvalidInput。
func CheckTotalConsistent(fareCents, taxCents, totalCents int64) error {
	if fareCents < 0 || taxCents < 0 || totalCents < 0 {
		return invalidAmount("price.CheckTotalConsistent", "金额为负数")
	}
	if fareCents > math.MaxInt64-taxCents {
		return invalidAmount("price.CheckTotalConsistent", "金额超出可表示范围")
	}
	diff := fareCents + taxCents - totalCents
	if diff < 0 {
		diff = -diff
	}
	if diff > 1 {
		return invalidAmount("price.CheckTotalConsistent",
			"票价与税费之和对不上总价："+strconv.FormatInt(fareCents, 10)+
				" + "+strconv.FormatInt(taxCents, 10)+" ≠ "+strconv.FormatInt(totalCents, 10))
	}
	return nil
}

// invalidAmount 构造金额类的非法入参错误。
func invalidAmount(op, msg string) error {
	return apperr.New(apperr.ErrInvalidInput, apperr.ClassInvalidInput, "", op, msg)
}
