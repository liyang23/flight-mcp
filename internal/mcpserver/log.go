// 本文件是**诊断日志**（stderr），用于排查「为什么只查到 N 条」这类问题。
//
// # 红线（与凭证同一条）
//
// **绝不记**：token、cookie、凭证文件内容、请求/响应正文、**报价金额**、航班号、
// 上游错误原文（可能含上游响应片段）。
//
// **只记**：工具名 / 渠道 ID / 航线（城市+日期，用户输入但不含凭证）/
// 结局（succeeded/failed/skipped + reason）/ **条数** / 对外 errorType / 耗时。
//
// # 为什么记条数
//
// 排查「只查到 9 条」这类问题，必须知道**每个渠道各自给了几条**、
// 是**成功/失败/跳过**、以及**被什么截断**（limit / maxPrice / 渠道自身上限）。
// 只看最终条数无法定位是哪一环丢的。
//
// # 为什么默认关闭
//
// 日志面越小越安全（与 stdio 传输同一条纪律）。所以默认**不记**，由
// `FLIGHT_MCP_LOG=1` 显式开启 —— 排查完关掉即可，不影响生产面。

package mcpserver

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
)

// EnvLog 是诊断日志开关（默认关闭）。
const EnvLog = "FLIGHT_MCP_LOG"

var (
	logOnce    sync.Once
	logEnabled bool
)

// logOn 惰性读取开关（只读一次，避免每次调用都查环境变量）。
func logOn() bool {
	logOnce.Do(func() {
		v := strings.TrimSpace(os.Getenv(EnvLog))
		logEnabled = v == "1" || strings.EqualFold(v, "true")
	})
	return logEnabled
}

// logf 记一行诊断日志到 stderr（关闭时是空操作）。
func logf(format string, args ...any) {
	if !logOn() {
		return
	}
	fmt.Fprintf(os.Stderr, "[flightmcp] "+format+"\n", args...)
}

// logChannel 记一行渠道级结果。
//
// **不记**金额、航班号、错误原文；错误只记对外 errorType（apperr.KindCode）。
func logChannel(tool string, id channelid.ID, dep, arr, date string, status, reason string,
	quotes int, err error, truncated bool, dropped int, dur time.Duration) {
	if !logOn() {
		return
	}
	line := fmt.Sprintf("channel=%s route=%s->%s@%s status=%s",
		id, dep, arr, date, status)
	if tool != "" {
		line = "tool=" + tool + " " + line
	}
	if reason != "" {
		line += " reason=" + reason
	}
	line += fmt.Sprintf(" quotes=%d", quotes)
	if truncated {
		line += " truncated=true"
	}
	if dropped > 0 {
		line += fmt.Sprintf(" droppedCombos=%d", dropped)
	}
	if err != nil {
		line += " errorType=" + apperr.KindCode(err)
	}
	line += fmt.Sprintf(" dur=%dms", dur.Milliseconds())
	logf("%s", line)
}

// logFiltered 记一行「筛选前后」的条数对比 —— 排查「为什么只查到 N 条」的关键：
// 渠道给了多少条（raw）vs 筛完剩多少条（kept），以及是哪些筛选项生效。
func logFiltered(tool, dep, arr, date string, raw, kept int, limit int,
	maxPrice bool, cabin string, allAirports bool, channels []string, dur time.Duration) {
	if !logOn() {
		return
	}
	line := fmt.Sprintf("tool=%s route=%s->%s@%s rawQuotes=%d keptQuotes=%d",
		tool, dep, arr, date, raw, kept)
	if len(channels) > 0 {
		line += " channels=" + strings.Join(channels, ",")
	}
	line += fmt.Sprintf(" limit=%d maxPrice=%v cabin=%q allAirports=%v",
		limit, maxPrice, cabin, allAirports)
	line += fmt.Sprintf(" dur=%dms", dur.Milliseconds())
	logf("%s", line)
}

// logTool 记一行工具级结果（入参里的筛选条件会决定条数，故只记**筛选项**不记原文）。
func logTool(tool, dep, arr, date string, limit int, maxPrice string, allAirports bool,
	channels []string, ok bool, errorType string, quotes int, cheapest string, dur time.Duration) {
	if !logOn() {
		return
	}
	line := fmt.Sprintf("tool=%s route=%s->%s@%s ok=%v", tool, dep, arr, date, ok)
	if len(channels) > 0 {
		line += " channels=" + strings.Join(channels, ",")
	}
	if limit > 0 {
		line += fmt.Sprintf(" limit=%d", limit)
	}
	if maxPrice != "" {
		line += " maxPrice=set"
	}
	line += fmt.Sprintf(" allAirports=%v", allAirports)
	if !ok {
		line += " errorType=" + errorType
	}
	line += fmt.Sprintf(" quotes=%d", quotes)
	if cheapest != "" {
		line += " cheapest=" + cheapest
	}
	line += fmt.Sprintf(" dur=%dms", dur.Milliseconds())
	logf("%s", line)
}
