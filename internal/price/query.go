package price

// 本文件是「渠道报价查询」的入参/出参契约（渠道无关）。
//
// 它住在 internal/price 而不是 internal/channel，原因是包依赖方向：
// internal/channel 的注册表要引用查询能力（Querier），而各渠道子包
// （internal/channel/fliggy、internal/channel/qunar）都要实现它；
// internal/channel 又不能 import 自己的子包（子包的契约测试 import
// internal/channel，反向 import 会形成测试期循环依赖）。
// internal/price 是双方都已经依赖的叶子包 ⇒ 查询契约放这里，两边都能引用。
//
// 口径纪律不变：查询契约**不含任何价格口径**（kind / priceBasis / comparable /
// note 一律由本包的 bases 常量表盖章，见 basis.go）；聚合层不重写口径。

// Segment 是归一化后的航段明细（内部表示）。
//
// DurationMin 为 nil = 该航段拿不到真实起降时刻（**不是**「0 分钟」，
// PRD §7.6）；出参层直接照抄这个指针，nil 序列化成 null。
type Segment struct {
	// FlightNo 是航班号。
	FlightNo string
	// DepAirport 是出发机场三字码。
	DepAirport string
	// DepTerminal 是出发航站楼（可能为空串）。
	DepTerminal string
	// DepTime 是出发时刻原文（上游给什么就存什么）。
	DepTime string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
	// ArrTerminal 是到达航站楼（可能为空串）。
	ArrTerminal string
	// ArrTime 是到达时刻原文。
	ArrTime string
	// DurationMin 是该航段飞行时长（分钟）；nil = 未知。
	DurationMin *int
	// Aircraft 是机型。
	Aircraft string
	// Stops 是该航段的经停次数。
	Stops int
}

// Route 是归一化后的航线信息。
//
// DepCode / ArrCode 是**该渠道自己的**城市码（飞猪城市码 ≠ IATA，
// PRD §4.3 的硬要求）；DepAirport / ArrAirport 是机场三字码。
type Route struct {
	// DepCity 是出发城市名。
	DepCity string
	// DepCode 是出发城市在该渠道的码。
	DepCode string
	// DepAirport 是出发机场三字码。
	DepAirport string
	// ArrCity 是到达城市名。
	ArrCity string
	// ArrCode 是到达城市在该渠道的码。
	ArrCode string
	// ArrAirport 是到达机场三字码。
	ArrAirport string
}

// QueryRequest 是渠道报价查询的入参（渠道无关）。
//
// 聚合层只填这几个字段；渠道自己决定怎么解析城市码、查哪几个上游接口。
type QueryRequest struct {
	// Dep 是出发城市名或三字码（任一平台码均可，渠道内部逐个解析）。
	Dep string
	// Arr 是到达城市名或三字码。
	Arr string
	// Dates 是要查的日期列表（YYYY-MM-DD）。单日查询也用长度为 1 的切片。
	Dates []string
	// AllAirports 为 true 时展开同城多机场的所有组合（PRD §4.1 默认必须 true）。
	AllAirports bool
	// RoundTrip 为 true 时按往返查（首批只实现单程，聚合层不传 true）。
	RoundTrip bool
}

// QueryResult 是渠道报价查询的结果。
//
// Quotes 里只放**有价**的报价（无价条目不出现，PRD §3.2 第 211 行 / §4.1 第 610 行）；
// 渠道正常但整条查询没有价时，Quotes 为空且没有错误。
type QueryResult struct {
	// Quotes 是本次查到的报价（渠道自己的口径已盖章）。
	Quotes []Quote
	// DepAirports 是本次实际查过的出发机场码（用于 coverage.depAirportsQueried）。
	DepAirports []string
	// ArrAirports 是本次实际查过的到达机场码。
	ArrAirports []string
	// Truncated 表示触发了渠道自身的请求数上限，部分组合没查。
	Truncated bool
	// DroppedCombinations 是被上限截掉的机场组合数。
	DroppedCombinations int
}
