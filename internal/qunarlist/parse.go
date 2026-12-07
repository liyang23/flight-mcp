package qunarlist

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"flight-mcp/internal/apperr"
	"flight-mcp/internal/channelid"
	"flight-mcp/internal/price"
)

// htmlHeadBytes 是判定「是不是 HTML 页」时只看正文开头多少字节。
const htmlHeadBytes = 4096

// flight 是归一化后的上游航班条目（只做字段归一，不做价格换算）。
type flight struct {
	// FlightNo 是航班号。
	FlightNo string
	// Airline 是航司名。
	Airline string
	// DepAirport 是出发机场（上游给的是名称，**不是**三字码 —— 未实测）。
	DepAirport string
	// DepTerminal 是出发航站楼。
	DepTerminal string
	// DepTime 是出发时刻原文。
	DepTime string
	// ArrAirport 是到达机场（上游给的是名称，**不是**三字码 —— 未实测）。
	ArrAirport string
	// ArrTerminal 是到达航站楼。
	ArrTerminal string
	// ArrTime 是到达时刻原文。
	ArrTime string
	// Duration 是航程时长原文。
	Duration string
	// Stops 是经停次数原文。
	Stops string
	// Aircraft 是机型。
	Aircraft string
	// Price 是成人 1 人单程价（**元**）。
	Price int64
	// PriceSource 说明 Price 取自哪个键（**内部可观测量，不进对外出参**）。
	//
	// 取值：top.price / top.ticketPrice / nested.<块名>.price /
	// nested.<块名>.ticketPrice / missing（候选键都不存在） /
	// invalid（候选键存在但值都不是数字）。
	//
	// json 标签是 "-"：**永不**随 flight 结构序列化出去。
	PriceSource string `json:"-"`
}

// parseResponse 解析上游响应正文。
//
// 返回值语义：
//   - 正常：归一化后的航班列表（可能为空 —— 渠道正常但这一程没航班）；
//   - 失败：apperr 分类错误（登录态失效 / 风控 / 签名失败 / 上游结构变更 …）。
func parseResponse(raw []byte) ([]flight, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
			channelid.QunarList.String(), opParse, "上游响应为空，结构可能已变")
	}
	// 登录态失效时上游直接下发登录页 HTML（yaml errors 段）。
	if looksLikeHTML(trimmed) {
		return nil, apperr.New(apperr.ErrAuthRequired, apperr.ClassCredentialInvalid,
			channelid.QunarList.String(), opParse, "上游返回登录页，登录态可能已失效").
			WithAction(apperr.ActionReauth)
	}

	payload, err := decodeJSON(trimmed)
	if err != nil {
		return nil, apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
			channelid.QunarList.String(), opParse, "上游响应不是合法 JSON，结构可能已变").WithCause(err)
	}

	if e := classifyUpstream(payload); e != nil {
		return nil, e
	}

	return normalizeFlights(extractFlights(payload)), nil
}

// decodeJSON 解析上游 JSON（用 json.Number 保留整数精度）。
func decodeJSON(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var payload map[string]any
	if err := decoder.Decode(&payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// extractFlights 从响应里取出航班数组（上游路径：data.flights[]；兼容 data.flight[]）。
//
// 取不到 ⇒ 空列表（**不**当错误：渠道正常但这一程没航班）。
func extractFlights(payload map[string]any) []map[string]any {
	data, ok := payload["data"].(map[string]any)
	if !ok {
		return nil
	}
	for _, key := range []string{"flights", "flight"} {
		raw, ok := data[key].([]any)
		if !ok {
			continue
		}
		out := make([]map[string]any, 0, len(raw))
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// normalizeFlights 把上游航班结构压成归一化条目。
//
// 字段名有多套，按上游的 fallback 顺序取（yaml normalization_fallback）。
func normalizeFlights(raw []map[string]any) []flight {
	out := make([]flight, 0, len(raw))
	for _, item := range raw {
		priceValue, priceSource := pickPrice(item)
		out = append(out, flight{
			FlightNo:    pickString(item, "flightCode", "flightNo", "flightNumber"),
			Airline:     pickString(item, "airlineName", "airline"),
			DepAirport:  pickString(item, "depAirportName", "depAirport"),
			DepTerminal: pickString(item, "depTerminal", "depTerm"),
			DepTime:     pickString(item, "depTime"),
			ArrAirport:  pickString(item, "arrAirportName", "arrAirport"),
			ArrTerminal: pickString(item, "arrTerminal", "arrTerm"),
			ArrTime:     pickString(item, "arrTime"),
			Duration:    pickString(item, "duration", "flyTime"),
			Stops:       pickString(item, "stop", "stops"),
			Aircraft:    pickString(item, "planeType", "aircraft"),
			Price:       priceValue,
			PriceSource: priceSource,
		})
	}
	return out
}

// 价格取值口径（顶层两级回退 + 嵌套兜底）。
//
// **只精确匹配 price / ticketPrice 两个键名**：
//
//   - buildPrice 是航司舱位基准价（不含附加费），当对外价会让用户看到的价低于真实到手价；
//   - totalPrice / lowestPrice / salePrice 是含税 / 其它口径价，与到手价不是一个口径。
//
// 这几个键名**一律不取**（与 internal/channel/fliggy 的口径同形）。
const (
	// priceSourceMissing 表示候选键一个都不存在（没价）。
	priceSourceMissing = "missing"
	// priceSourceInvalid 表示候选键存在，但值不可用作价格
	// （非数字 / null / 非正，同样没价）。
	priceSourceInvalid = "invalid"
)

// priceKeys 是价格候选键名；顺序即回退顺序（price → ticketPrice）。
var priceKeys = []string{"price", "ticketPrice"}

// priceBlockOrder 是嵌套兜底时块名的优先顺序（固定；其余块按字典序）。
var priceBlockOrder = []string{"cabin", "priceInfo", "priceDetail"}

// pickPrice 取这一程的价格（元）与来源标记。
//
// 取值顺序（与 internal/channel/fliggy 的 fallbackPrice 同形）：
//
//  1. 顶层两级回退：price → ticketPrice，取第一个**能解析成正数**的
//     （值非正视为不可用，继续回退）；
//  2. 嵌套兜底：条目**一级子键**里的对象型子键，块序固定
//     cabin → priceInfo → priceDetail → 其余对象型子键（字典序），
//     块内再按 price → ticketPrice 取。
//
// 拿不到价时，来源区分两种：**候选键不存在**（missing）/ **候选键存在但值不是数字**
// （invalid）—— 旧实现把两者混成同一个「没价」。
//
// ⚠️ 选中的价若非正（0 / 负数）⇒ 仍由 quote() 按「无价即该条目不出现」丢弃
// （既有行为，本次未改）。
func pickPrice(item map[string]any) (int64, string) {
	sawCandidate := false
	// ① 顶层两级回退。
	for _, key := range priceKeys {
		raw, ok := item[key]
		if !ok {
			continue
		}
		sawCandidate = true
		// 值非正（0 / 负）视为不可用：**继续回退**。
		// 理由：上游用顶层 price=0 占位时，若在此返回，就会挡住 ticketPrice
		// 与嵌套兜底（真实价可能在 cabin.price 里）——那等于修复失效。
		if value, ok := jsonNumber(raw); ok && value > 0 {
			return value, "top." + key
		}
	}
	// ② 嵌套兜底（固定块序）。
	for _, block := range priceBlocks(item) {
		for _, key := range priceKeys {
			raw, ok := block.value[key]
			if !ok {
				continue
			}
			sawCandidate = true
			if value, ok := jsonNumber(raw); ok && value > 0 {
				return value, "nested." + block.name + "." + key
			}
		}
	}
	if sawCandidate {
		return 0, priceSourceInvalid
	}
	return 0, priceSourceMissing
}

// priceBlock 是一个候选价格块（条目一级子键里的对象型子键）。
type priceBlock struct {
	// name 是块名（一级子键名）。
	name string
	// value 是块内容。
	value map[string]any
}

// priceBlocks 列出条目一级子键里的对象型子键，顺序固定：
// cabin → priceInfo → priceDetail → 其余对象型子键按字典序。
//
// **只看一级**：块里再往下的层级不参与（真实载荷形态未定，本轮不猜）。
func priceBlocks(item map[string]any) []priceBlock {
	objects := make(map[string]map[string]any)
	for name, raw := range item {
		value, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		objects[name] = value
	}
	out := make([]priceBlock, 0, len(objects))
	for _, name := range priceBlockOrder {
		value, ok := objects[name]
		if !ok {
			continue
		}
		out = append(out, priceBlock{name: name, value: value})
		delete(objects, name)
	}
	rest := make([]string, 0, len(objects))
	for name := range objects {
		rest = append(rest, name)
	}
	sort.Strings(rest)
	for _, name := range rest {
		out = append(out, priceBlock{name: name, value: objects[name]})
	}
	return out
}

// quote 把归一化条目转成明细级 price.Quote。
//
// 口径纪律：kind / priceBasis / note / 渠道标签一律由 internal/price 的常量表盖章
// （price.Stamp），本包**不**另写一套，也**不改**那张表。
//
// 去哪儿列表的含税口径**未实测确证** ⇒ PriceBasis 恒为 tax_unknown（常量表已定）。
func (f flight) quote(date, dep, arr string, observedAt time.Time) (price.Quote, error) {
	if f.Price <= 0 {
		return price.Quote{}, apperr.New(apperr.ErrNoData, apperr.ClassNoData,
			channelid.QunarList.String(), opParse, "该航班没有可用价格")
	}
	totalCents := f.Price * 100
	durationMin := parseDurationMinutes(f.Duration)
	stops := parseStops(f.Stops)

	q := price.Quote{
		TotalCents: totalCents,
		// 上游只给一个到手价，票面 / 税费拆分拿不到 ⇒ fare = total、tax = 0。
		FareCents:           totalCents,
		TaxCents:            0,
		PriceBreakdownKnown: false,
		Passenger:           price.Passenger{Adult: 1},
		Date:                date,
		Stops:               stops,
		TotalDurationMin:    durationMin,
		FlightNo:            f.FlightNo,
		// 明细级报价：航段明细非空（PRD §3.2：仅 detailLevel=list 时非空）。
		// 上游没给分航段的经停明细 ⇒ 一段（经停次数体现在 Stops 上）。
		Segments: []price.Segment{{
			FlightNo:    f.FlightNo,
			DepAirport:  f.DepAirport,
			DepTerminal: f.DepTerminal,
			DepTime:     f.DepTime,
			ArrAirport:  f.ArrAirport,
			ArrTerminal: f.ArrTerminal,
			ArrTime:     f.ArrTime,
			DurationMin: durationMin,
			Aircraft:    f.Aircraft,
			Stops:       stops,
		}},
		Route: price.Route{
			DepCity:    dep,
			DepCode:    dep,
			DepAirport: f.DepAirport,
			ArrCity:    arr,
			ArrCode:    arr,
			ArrAirport: f.ArrAirport,
		},
		ObservedAt: observedAt,
		// 首批全部 bookable=false（PRD §3.2）。
		Bookable: false,
	}
	return price.Stamp(q, channelid.QunarList)
}

// looksLikeHTML 判断正文是不是 HTML 页面（只看开头若干字节）。
func looksLikeHTML(body []byte) bool {
	head := body
	if len(head) > htmlHeadBytes {
		head = head[:htmlHeadBytes]
	}
	lower := strings.ToLower(string(head))
	return strings.Contains(lower, "<html") ||
		strings.Contains(lower, "<!doctype html") ||
		strings.Contains(lower, "<body")
}

// parseDurationMinutes 解析航程时长（分钟）；解析不出返回 nil（**不是** 0）。
//
// 兼容 "2h20m" / "1小时20分" / "80分钟" / "80"。
func parseDurationMinutes(raw string) *int {
	text := strings.TrimSpace(strings.ToLower(raw))
	if text == "" {
		return nil
	}
	var total int
	matched := false
	// 形如 2h20m / 2小时20分 的组合：反复剥掉「数字 + 单位」。
	for _, unit := range []struct {
		suffix string
		scale  int
	}{
		{"小时", 60}, {"时", 60}, {"h", 60},
		{"分钟", 1}, {"分", 1}, {"m", 1},
	} {
		for {
			idx := strings.Index(text, unit.suffix)
			if idx < 0 {
				break
			}
			head := strings.TrimSpace(text[:idx])
			numText := head
			// 取 head 末尾的数字。
			i := len(numText)
			for i > 0 && numText[i-1] >= '0' && numText[i-1] <= '9' {
				i--
			}
			if i == len(numText) {
				break
			}
			n, err := strconv.Atoi(numText[i:])
			if err != nil {
				break
			}
			total += n * unit.scale
			matched = true
			// 剥掉「数字 + 单位」这一段，**保留后面的内容**（"2h20m" 要留下 "20m"）。
			text = strings.TrimSpace(numText[:i] + text[idx+len(unit.suffix):])
		}
	}
	if matched {
		if total <= 0 {
			return nil
		}
		return &total
	}
	// 纯数字（分钟）。
	if n, err := strconv.Atoi(text); err == nil && n > 0 {
		return &n
	}
	return nil
}

// parseStops 解析经停次数；解析不出按 0 处理。
//
// ⚠️ Stops 是普通 int、**没有「未知」表示位**（与 internal/channel/fliggy 同口径）：
// 解析不出与「真的是 0（直飞）」在这个字段上无法区分。
func parseStops(raw string) int {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0
	}
	if n, err := strconv.Atoi(text); err == nil && n >= 0 {
		return n
	}
	return 0
}
