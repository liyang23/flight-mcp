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
	// DepAirport 是出发机场（实测 2026-12-07：上游给的是**名称**，如「首都」/「北京大兴」；
	// 中转条目另有一侧给的是三字码，本字段一律取名称侧）。
	DepAirport string
	// DepTerminal 是出发航站楼。
	DepTerminal string
	// DepTime 是出发时刻原文。
	DepTime string
	// ArrAirport 是到达机场（实测 2026-12-07：上游给的是**名称**，如「萧山」）。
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
	// nested.<块名>.ticketPrice / top.totalPrice / top.minPrice（解码形态专用，
	// 见 pickDecodedPrice）/ missing（候选键都不存在） /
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

	// 上游实测（2026-12-07 登录态列表）：`data` **不是对象，是被编码过的字符串**
	// ⇒ 先解开再取航班数组（解码规则见 internal/qunarlist/decode.go）。
	//
	// 解不开 ⇒ 报「上游结构变更」（**不静默吞掉**：老实现是断言失败后 return nil，
	// 对外还显示 ok=true / dataEmpty=true —— 那条由 PM 单独裁，本轮不动）。
	if err := expandEncodedData(payload); err != nil {
		return nil, apperr.New(apperr.ErrUpstreamChanged, apperr.ClassParse,
			channelid.QunarList.String(), opParse, "上游 data 字段解码失败，结构可能已变").WithCause(err)
	}

	return normalizeFlights(extractFlights(payload)), nil
}

// expandEncodedData 把 `data` 字段里的编码串解开，原地换成解码后的对象。
//
// 实测（2026-12-07 登录态列表）：上游响应的 `data` 是**字符串**（3MB 量级的编码串），
// 不是对象 ⇒ 老实现 `payload["data"].(map[string]any)` 断言失败 ⇒ 静默 0 条。
//
// `data` 已经是对象（兼容分支）⇒ 原样不动。
func expandEncodedData(payload map[string]any) error {
	encoded, ok := payload["data"].(string)
	if !ok {
		return nil
	}
	decoded, err := decodeData(encoded)
	if err != nil {
		return err
	}
	obj, err := decodeJSON(decoded)
	if err != nil {
		return err
	}
	payload["data"] = obj
	return nil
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
		view, decoded := decodedFlightView(item)
		priceValue, priceSource := pickPrice(view)
		if decoded && priceSource == priceSourceMissing {
			// 解码形态：上游条目上**只有** totalPrice / minPrice（实测），
			// 老口径的 price / ticketPrice 在本渠道根本不存在 ⇒ 走解码形态的取价。
			priceValue, priceSource = pickDecodedPrice(view)
		}
		out = append(out, flight{
			FlightNo:    pickString(view, "flightCode", "flightNo", "flightNumber"),
			Airline:     pickString(view, "airlineName", "airline"),
			DepAirport:  pickString(view, "depAirportName", "depAirport"),
			DepTerminal: pickString(view, "depTerminal", "depTerm"),
			DepTime:     pickString(view, "depTime"),
			ArrAirport:  pickString(view, "arrAirportName", "arrAirport"),
			ArrTerminal: pickString(view, "arrTerminal", "arrTerm"),
			ArrTime:     pickString(view, "arrTime"),
			Duration:    pickString(view, "duration", "flyTime"),
			Stops:       pickString(view, "stop", "stops"),
			Aircraft:    pickString(view, "planeType", "aircraft"),
			Price:       priceValue,
			PriceSource: priceSource,
		})
	}
	return out
}

// decodedFlightView 把**解码形态**的上游条目摊平成既有口径的键。
//
// 实测结构（2026-12-07 登录态列表，151 条）：
//
//	直飞（125 条）：binfo（航段信息）+ flightMark（标记）+ 顶层价格
//	中转（26 条）：binfo1（首段）+ binfo2（末段）+ 顶层价格
//
// 键的对应关系（实测口径）：
//
//	航班号   binfo.airCode[]（**数组**：中转两段）⇒ 用「/」连接
//	航司     flightMark.carrier（直飞两字码 / 中转「CA/HO」形式）
//	出发场   binfo.depAirport（**名称**，如「首都」；另一侧 binfo2 给的是代码）
//	到达场   binfo2.arrAirport（**名称**，如「萧山」）
//	航站楼   binfo.depTerminal / binfo2.arrTerminal
//	时刻     binfo.depTime / binfo2.arrTime
//	时长     binfo.totalDuration（「2时5分」/「26h40m」两种写法）
//	机型     binfo.name[1]（直飞实测 125/125 非空；中转条目没有机型）
//	经停     binfo.transCity 非空 ⇒ 中转一次
//
// 返回 (视图, 是否解码形态)。非解码形态（老的「data 是对象」分支）⇒ 原样返回，
// 既有行为一点不变。
func decodedFlightView(item map[string]any) (map[string]any, bool) {
	first, ok := item["binfo"].(map[string]any)
	if !ok {
		first, ok = item["binfo1"].(map[string]any)
	}
	if !ok {
		return item, false
	}
	view := make(map[string]any, len(item)+len(first))
	for k, v := range item {
		view[k] = v
	}
	for k, v := range first {
		if _, exists := view[k]; !exists {
			view[k] = v
		}
	}
	// 中转条目：到达侧取末段（binfo2）。
	//
	// 实测 binfo1 / binfo2 的时刻、日期、航站楼**完全一致**（26/26），
	// 差别在机场表示（binfo1 出发侧给名称、到达侧给代码；binfo2 反过来）
	// 与城市归属（binfo1.arrCity 是经停城市，binfo2.arrCity 是目的城市）。
	// ⇒ 出发侧用 binfo1（名称），到达侧用 binfo2（名称）。
	if second, ok := item["binfo2"].(map[string]any); ok {
		for _, key := range []string{"arrAirport", "arrCity", "arrTerminal", "arrTime"} {
			if value, exists := second[key]; exists {
				view[key] = value
			}
		}
	}
	// 航班号：airCode 是**数组**（中转条目两段）⇒ 用「/」连接。
	view["flightCode"] = strings.Join(stringList(first["airCode"]), "/")
	// 航司：flightMark.carrier 是航司标识（直飞两字码，中转是「CA/HO」这种多段形式）。
	if mark, ok := item["flightMark"].(map[string]any); ok {
		if carrier := pickString(mark, "carrier"); carrier != "" {
			view["airlineName"] = carrier
		}
	}
	// 机型：直飞条目的 binfo.name[1] 是机型描述（实测 125/125 非空）；
	// 中转条目的 binfo1.names 是两段的「航司+航班号」，没有机型 ⇒ 留空。
	if codes := stringList(first["airCode"]); len(codes) == 1 {
		if names := stringList(first["name"]); len(names) >= 2 {
			view["planeType"] = names[1]
		}
	}
	// 航程时长：上游键名是 totalDuration（「2时5分」/「26h40m」）。
	view["duration"] = pickString(first, "totalDuration")
	// 经停次数：上游给的是**经停城市名**（transCity），空 = 直飞、非空 = 中转一次。
	// （binfo1 里的 stop / stops 是布尔值，不能直接当次数用。）
	if pickString(first, "transCity") != "" {
		view["stop"] = "1"
	} else {
		view["stop"] = "0"
	}
	return view, true
}

// stringList 把上游的字符串数组取出来（忽略非字符串元素与空串）。
func stringList(raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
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

// decodedPriceKeys 是**解码形态**下的价格候选键名（顺序即回退顺序）。
//
// ⚠️ 口径偏离（**PM 已追认**，见台账 docs/progress-log.md §6.29「二十二、第 5 轮段 1
// 收工」第 4 条「PM 裁定（追认 worker 报的口径偏离）」）：既有 pickPrice 把 totalPrice
// 归为「含税 / 其它口径价，一律不取」—— 那是**照飞猪口径**写的（飞猪的 totalPrice
// 是合成价）。去哪儿登录态列表的实测形态里，条目上**只有** totalPrice 与 minPrice
// 两个价格键（153/153 条上两者取值完全相同、纯数字串），**没有** price /
// ticketPrice / buildPrice / lowestPrice / salePrice，binfo 里也没有任何价格键
// ⇒ 不取它就永远没价（老实现正是这样 0 条的）。
//
// 本轮**不改** pickPrice（老形态兼容分支与它的单测保持原样），
// 只在解码形态上取 totalPrice ⇒ priceBasis 恒为 tax_excluded
// （口径已于 2026-12-07 V2′ 实测确证为「不含税」：列表价 == 同航班同 vendor 的票面价，
// 上游下单页明细明示「以下价格不含机建燃油」；结论文档见 docs/qunar-list-price-basis.md）。
// 对外取值与 note 一律由 internal/price 的常量表盖章，本包不另写一套。
var decodedPriceKeys = []string{"totalPrice", "minPrice"}

// pickDecodedPrice 取解码形态下的价格（元）与来源标记。
//
// 取值顺序：totalPrice → minPrice，取第一个**能解析成正数**的。
// 候选键都不存在 ⇒ missing；存在但值不可用 ⇒ invalid（与 pickPrice 同口径）。
func pickDecodedPrice(item map[string]any) (int64, string) {
	sawCandidate := false
	for _, key := range decodedPriceKeys {
		raw, ok := item[key]
		if !ok {
			continue
		}
		sawCandidate = true
		if value, ok := jsonNumber(raw); ok && value > 0 {
			return value, "top." + key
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
// 去哪儿列表的含税口径**已实测确证为「不含税」**（V2′ 实测，2026-12-07）
// ⇒ PriceBasis 恒为 tax_excluded（常量表已定；结论文档见 docs/qunar-list-price-basis.md）。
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
