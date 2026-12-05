# Step 1 导出符号清单与口径对照表（测试侧引用基准）

> **这份文档是谁写的**：李阳-项目经理**汇编**（研发那份「导出符号清单」迟迟未回，为了不让测试侧 L1/L2 空等，PM 先按代码现状机械生成）。
> **研发已核对通过并认领**（2026-12-05）：用 `go doc -all` 逐包机器比对，**符号名无错项**（代码有清单缺的 0 条、清单多列的 0 条），抽查 `suggest.IndexEntry` / `suggest.Leg` / `suggest.Suggestion` 与代码逐字段一致，§2 对照表与 `apperr.KindCode` 逐条一致，§3 与 `price.bases` 一致。核对时补出 **7 个首版漏列的符号**（见 §1.1），已补入本文档。
> 研发提交相关实现后，PM 会按新 commit 更新这份文档。
> **它是什么**：**实现现状**的清单，不是口径。**口径一律以 `docs/spec/prd-flight-mcp.md`（PRD）为准**；本文只回答「现在代码里有什么、签名是什么、内部 kind 对外表现成什么」。
> **快照基线**：commit `1076a5b`（HEAD）；§1 由 `go doc -all` 机械生成。生成时间：2026-12-05 晚。

## 0. 用法

- **测试侧 L1（渠道契约）/ L2（集成）**以 §1 的签名与 §2/§3 的对照表作引用基准——写用例时**照抄签名**，不要凭印象写参数名。
- §1 由 `go doc -all ./internal/<包>` 机械生成，**结构体字段一并列出**；每包标注「该包非测试文件的最近改动 commit」。
- 标注了「**在途改动**」的包，符号清单会在研发提交后变化；**以研发最终提交的 commit 为准**，本清单在研发提交前只作参考。

---

## 1. 按包分组的导出符号清单

<!-- 由 go doc -all 生成；生成脚本见 §5 -->

### `internal/apperr`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- **const**：`KindAuthRequired`、`KindCredentialInvalid`、`KindRiskControl`、`KindNetwork`、`KindHTTPStatus`、`KindParse`、`KindUpstream`、`KindNoData`、`KindInvalidInput`、`KindNotFound`、`KindLoginRequired`、`KindInternal` —— KindAuthRequired 是「压根没有凭证」（凭证文件不存在、尚未 CDP 登录过）。
- **const**：`ClassAuthRequired`、`ClassCredentialInvalid`、`ClassRiskControl`、`ClassNetwork`、`ClassHTTPStatus`、`ClassParse`、`ClassUpstream`、`ClassNoData`、`ClassInvalidInput`、`ClassNotFound`、`ClassLoginRequired`、`ClassInternal` —— ClassAuthRequired      = KindAuthRequired
- **const**：`ActionNone`、`ActionReauth`、`ActionManualVerify`、`ActionRetryLater`、`ActionFixInput` —— ActionNone         = "none"
- **var**：`ErrInvalidInput`、`ErrNotFound`、`ErrNoCredential`、`ErrNoData`、`ErrRiskControl`、`ErrRateLimited`、`ErrAuthRequired`、`ErrLoginRequired`、`ErrSignatureFailed`、`ErrUpstreamParamError`、`ErrChannelUnavailable`、`ErrTimeout`、`ErrUpstreamChanged`、`ErrLoginAbandoned`、`ErrLoginStateMissing`、`ErrBrowserUnavailable`、`ErrCredentialStoreUnwritable` —— ErrInvalidInput 入参非法（日期格式、缺字段、参数越界）。
- **var**：`ErrCredentialInvalid`、`ErrHumanChallenge`、`ErrSignatureInvalid`、`ErrUpstreamUnavailable`、`ErrUpstreamParamInvalid`、`ErrEmptyResult` —— ErrCredentialInvalid    = ErrAuthRequired
- `func ClassOf(err error) string`
- `func IsRetryable(err error) bool`
- `func KindCode(err error) string`
- `func KindOf(err error) string`
- `func RetryAfterOf(err error) time.Duration`
- `func UserMessage(err error) string`
- `type Error struct {` —— Sentinel 是分类哨兵，供 errors.Is 判定。
  - 字段：`Sentinel error`、`Class string`、`Channel string`、`Op string`、`Message string`、`Action string`、`RetryAfter time.Duration`、`Cause error`
- `func New(sentinel error, class, channel, op, message string) *Error`
- `func (e *Error) Error() string`
- `func (e *Error) Unwrap() []error`
- `func (e *Error) WithAction(action string) *Error`
- `func (e *Error) WithCause(err error) *Error`
- `func (e *Error) WithRetryAfter(d time.Duration) *Error`

### `internal/channel`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- **const**：`ChannelQunarLowprice`、`ChannelQunarList`、`ChannelFliggyDomestic`、`ChannelFliggyIntlCalendar`、`ChannelFliggyIntlDetail` —— ChannelQunarLowprice 去哪儿免签名低价库（航线级聚合价）。
- `func All() []channelid.ID`
- `func LabelOf(id channelid.ID) (string, bool)`
- `type Adapter interface {` —— ID 返回该适配器负责的渠道标识。
- `type AuthClass string`
- **const**：`AuthClassNone`、`AuthClassCredential`、`AuthClassBrowserChallenge` —— AuthClassNone 免凭证渠道：免签名、免登录，默认全开。
- `type Capability struct {` —— ID 是渠道标识。
  - 字段：`ID channelid.ID`、`Label string`、`AuthClass AuthClass`、`Experimental bool`、`Kind price.Kind`、`PriceBasis price.PriceBasis`
- `func Capabilities() []Capability`
- `func CapabilityOf(id channelid.ID) (Capability, bool)`
- `type Registry struct {` —— Has unexported fields.
- `func NewRegistry() *Registry`
- `func (r *Registry) Lookup(id channelid.ID) (Adapter, bool)`
- `func (r *Registry) Register(a Adapter) error`
- `func (r *Registry) Registered() []channelid.ID`

### `internal/channelid`

来源 commit（该包非测试文件的最近改动）：`345f8df`

- `func Valid(id ID) bool`
- `type ID string`
- **const**：`QunarLowprice`、`QunarList`、`FliggyDomestic`、`FliggyIntlCalendar`、`FliggyIntlDetail` —— QunarLowprice 去哪儿免签名低价库（航线级聚合价）。
- `func All() []ID`
- `func (id ID) String() string`

### `internal/config`

来源 commit（该包非测试文件的最近改动）：`345f8df`

- **const**：`EnvCredentialDir`、`EnvCredentialFile`、`EnvQunarCredentialsPath`、`EnvStateDir`、`EnvChromeProfileDir`、`EnvCDPDebugPort`、`EnvAllowToolCredential`、`EnvSmoke`、`EnvLive` —— EnvCredentialDir 凭证目录，默认 ~/.config/flight-mcp（权限 0700）。
- **const**：`DefaultCredentialFile`、`DefaultCDPDebugPort` —— DefaultCredentialFile = "credentials.json"
- `type Config struct {` —— CredentialDir 是凭证目录。
  - 字段：`CredentialDir string`、`CredentialFile string`、`StateDir string`、`ChromeProfileDir string`、`CDPDebugPort int`、`AllowToolCredential bool`、`Smoke bool`、`Live bool`
- `func Default() Config`
- `func Load() Config`
- `func (c Config) CredentialPath() string`
- `func (c Config) CredentialPathFor(channel channelid.ID) string`

### `internal/coverage`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- **const**：`ReasonNoCredential`、`ReasonDisabledByUser`、`ReasonNotApplicable` —— ReasonNoCredential 是「压根没有凭证」的跳过原因。
- `func Validate(c Coverage) error`
- `type Coverage struct {` —— ChannelsQueried 是本次实际发起请求的渠道。
  - 字段：`ChannelsQueried []string`、`ChannelsSucceeded []string`、`ChannelsSkipped []Skipped`、`ChannelsFailed []Failed`、`AllChannelsUnavailable bool`
- `func Build(outcomes []Outcome) (Coverage, error)`
- `func (c Coverage) AllFailed() bool`
- `func (c Coverage) OK() bool`
- `type Failed struct {` —— Channel 是渠道 go_id。
  - 字段：`Channel string`、`ErrorType string`、`Class string`、`Message string`、`RetryAfterSec int`
- `type Outcome struct {` —— Channel 是渠道标识。
  - 字段：`Channel channelid.ID`、`Status Status`、`Reason string`、`Err error`
- `type Skipped struct {` —— Channel 是渠道 go_id。
  - 字段：`Channel string`、`Reason string`、`ErrorType string`、`Message string`
- `type Status string`
- **const**：`StatusSucceeded`、`StatusFailed`、`StatusSkipped` —— StatusSucceeded 渠道查询成功返回（含成功但无价——无价不是错误）。

### `internal/credential`

来源 commit（该包非测试文件的最近改动）：`345f8df`

- **const**：`RequiredFileMode`、`RequiredDirMode` —— RequiredFileMode 是凭证文件必须满足的权限（0600）。
- `type CookiePair struct {` —— Name 是 cookie 名。
  - 字段：`Name string`、`Value string`、`Domain string`、`Path string`、`Secure bool`、`HTTPOnly bool`、`Expires int64`
- `type Credential struct {` —— Channel 是渠道 go_id。
  - 字段：`Channel string`、`Cookies []CookiePair`、`Fingerprint string`、`LoadedAt time.Time`、`ExpiresAt time.Time`
- `func (c *Credential) Expired(now time.Time) bool`
- `func (c *Credential) HasSession() bool`
- `type Store struct {` —— Has unexported fields.

### `internal/geo`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- `func IATACodes(airports []Airport) []string`
- `type Airport struct {` —— Code 是该渠道可用的码（去哪儿给城市聚合码或机场三字码）。
  - 字段：`Code string`、`Name string`、`PlaceType PlaceType`、`City string`
- `func ParseFliggyCities(data []byte) ([]Airport, error)`
- `func ParseQunarSuggest(data []byte) ([]Airport, error)`
- `func Primary(airports []Airport) *Airport`
- `type Aliases struct {` —— IATA 是国际标准三字码。
  - 字段：`IATA []string`、`Qunar []string`、`Fliggy []string`、`FliggyNote string`
- `type PlaceType string`
- **const**：`PlaceCity`、`PlaceAirport`、`PlaceOther` —— PlaceCity 城市聚合码（去哪儿约定等于主机场码）。

### `internal/httpx`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- **const**：`DefaultUserAgent`、`DefaultTimeout`、`DefaultTotalTimeout`、`DefaultRetries`、`DefaultMinInterval`、`DefaultMaxConcurrency` —— DefaultUserAgent 是固定 UA（Chrome/131），各渠道共用。
- `func ParseJSONP(body []byte) ([]byte, error)`
- `type Client struct {` —— Has unexported fields.
- `func New(cfg Config) *Client`
- `func NewWithOptions(cfg Config, opts Options) *Client`
- `func (c *Client) Config() Config`
- `func (c *Client) Do(ctx context.Context, req Request) (*Response, error)`
- `func (c *Client) GetJSON(ctx context.Context, req Request, out any) error`
- `func (c *Client) PostJSON(ctx context.Context, req Request, out any) error`
- `type Config struct {` —— Timeout 是单次请求超时。
  - 字段：`Timeout time.Duration`、`TotalTimeout time.Duration`、`Retries int`、`Backoff func`、`MinInterval time.Duration`、`MaxConcurrency int`、`UserAgent string`、`Headers map[string]string`
- `func DefaultConfig() Config`
- `type Options struct {` —— AllowedHosts 是出站域名白名单；为空表示不限制。
  - 字段：`AllowedHosts []string`、`Sleep func`
- `type Request struct {` —— Method 是 HTTP 方法，默认 GET。
  - 字段：`Method string`、`URL string`、`Query url.Values`、`Headers map[string]string`、`Body any`、`Form url.Values`
- `type Response struct {` —— StatusCode 是 HTTP 状态码。
  - 字段：`StatusCode int`、`Header http.Header`、`Body []byte`、`RetryAfter time.Duration`

### `internal/mcpserver`

来源 commit（该包非测试文件的最近改动）：`420999b`

- **const**：`ServerName`、`ServerTitle`、`ServerVersion` —— ServerName 是 MCP 服务名。
- **const**：`ToolSearchFlightsMultiSource`、`ToolSearchFlightDetails`、`ToolSearchAirports`、`ToolSearchCheapestDates`、`ToolCompareItineraryOptions`、`ToolSuggestItineraryVariants`、`ToolCheckChannelHealth`、`ToolReauthChannel` —— ToolSearchFlightsMultiSource = "search_flights_multi_source"
- `func New(cfg config.Config) *mcp.Server`
- `type AirportEntry struct {` —— Code      string `json:"code"`
  - 字段：`Code string`、`Name string`、`PlaceType string`、`City string`
- `type AirportsData struct {` —— Keyword  string         `json:"keyword"`
  - 字段：`Keyword string`、`Primary *AirportEntry`、`Airports []AirportEntry`、`Aliases AliasesData`
- `type AirportsInput struct {` —— Keyword string `json:"keyword" jsonschema:"城市名或三字码"`
  - 字段：`Keyword string`
- `type AliasesData struct {` —— IATA       []string `json:"iata"`
  - 字段：`IATA []string`、`Qunar []string`、`Fliggy []string`、`FliggyNote string`
- `type ChannelFailed struct {` —— Channel       string `json:"channel"`
  - 字段：`Channel string`、`ErrorType string`、`Class string`、`Message string`、`RetryAfterSec int`
- `type ChannelHealth struct {` —— Channel               string  `json:"channel"`
  - 字段：`Channel string`、`Status string`、`LastCheckedAt string`、`LastError *string`、`CooldownRemainingSec int`、`ConsecutiveFailures int`、`CredentialPresent *bool`、`CredentialFingerprint *string`、`CredentialExpiresAt *string`
- `type ChannelHealthData struct {` —— Channels          []ChannelHealth   `json:"channels"`
  - 字段：`Channels []ChannelHealth`、`SupportedChannels []string`、`DeferredChannels []DeferredChannel`
- `type ChannelSkipped struct {` —— Channel   string `json:"channel"`
  - 字段：`Channel string`、`Reason string`、`ErrorType string`、`Message string`
- `type CheapestDateResult struct {` —— Date       string `json:"date"`
  - 字段：`Date string`、`TotalPrice *Money`、`Channel string`、`Quote *Quote`、`Status string`、`Reason string`
- `type CheapestDatesData struct {` —— StartDate          string               `json:"startDate"`
  - 字段：`StartDate string`、`Days int`、`Results []CheapestDateResult`、`MinPrice *Money`、`CheapestDate string`、`SecondCheapestDate string`、`DeltaVsStartDate *Money`、`CoveredCount int`、`TotalCount int`、`Coverage Coverage`
- `type CheapestDatesInput struct {` —— Dep       string `json:"dep" jsonschema:"出发城市名或三字码"`
  - 字段：`Dep string`、`Arr string`、`StartDate string`
- `type CompareInput struct {` —— Options []ItineraryOption `json:"options" jsonschema:"待比价的行程方案"`
  - 字段：`Options []ItineraryOption`
- `type CompareOptionsData struct {` —— BaselineLabel string           `json:"baselineLabel"`
  - 字段：`BaselineLabel string`、`Options []ComparedOption`
- `type ComparedOption struct {` —— Label            string         `json:"label"`
  - 字段：`Label string`、`Legs []ItineraryLeg`、`TotalPrice *Money`、`TotalDurationMin *int`、`DurationKnown bool`、`TransferCount int`、`TransferCities []string`、`Saving *Money`、`MeetsConstraints bool`、`Violations []string`、`Quotes []Quote`、`NeedsUserConfirmation bool`
- `type Coverage struct {` —— ChannelsQueried    []string         `json:"channelsQueried"`
  - 字段：`ChannelsQueried []string`、`ChannelsSucceeded []string`、`ChannelsSkipped []ChannelSkipped`、`ChannelsFailed []ChannelFailed`、`DepAirportsQueried []string`、`ArrAirportsQueried []string`、`Partial bool`、`Note string`
- `type DeferredChannel struct {` —— Channel string `json:"channel"`
  - 字段：`Channel string`、`Reason string`
- `type Envelope[T any] struct {` —— OK 表示整体是否成功。部分渠道失败不影响整体成功。
  - 字段：`OK bool`、`Data *T`、`Error string`、`ErrorType string`
- `type FlightDetailsData struct {` —— Quotes   []Quote  `json:"quotes"`
  - 字段：`Quotes []Quote`、`Count int`、`MinPrice *Money`、`MaxPrice *Money`、`Coverage Coverage`
- `type FlightDetailsInput struct {` —— Dep  string `json:"dep" jsonschema:"出发城市名或三字码"`
  - 字段：`Dep string`、`Arr string`、`Date string`
- `type HealthInput struct{}`
- `type ItineraryLeg struct {` —— Dep  string `json:"dep"`
  - 字段：`Dep string`、`Arr string`、`Date string`
- `type ItineraryOption struct {` —— Label string         `json:"label"`
  - 字段：`Label string`、`Legs []ItineraryLeg`
- `type Money float64`
- `func (m Money) MarshalJSON() ([]byte, error)`
- `func (m *Money) UnmarshalJSON(data []byte) error`
- `type MultiSourceData struct {` —— Query       QueryEcho  `json:"query"`
  - 字段：`Query QueryEcho`、`Quotes []Quote`、`Cheapest *Quote`、`CheapestAny *Quote`、`PriceRange PriceRange`、`Coverage Coverage`、`Notes []string`、`DataEmpty bool`
- `type MultiSourceInput struct {` —— Dep  string `json:"dep" jsonschema:"出发城市名或三字码"`
  - 字段：`Dep string`、`Arr string`、`Date string`
- `type Passenger struct {` —— Adult  int `json:"adult"`
  - 字段：`Adult int`、`Child int`、`Infant int`
- `type PriceRange struct {` —— Min    Money `json:"min"`
  - 字段：`Min Money`、`Max Money`、`Spread Money`
- `type QueryEcho struct {` —— Dep        string    `json:"dep"`
  - 字段：`Dep string`、`Arr string`、`Date string`、`TripType string`、`Passengers Passenger`
- `type Quote struct {` —— Channel             string    `json:"channel"`
  - 字段：`Channel string`、`ChannelLabel string`、`Kind string`、`DetailLevel string`、`PriceBasis string`、`Comparable bool`、`Note string`、`Route Route`、`Date string`、`TotalPrice Money`、`Price Money`、`Tax Money`、`PriceBreakdownKnown bool`、`Currency string`、`Passenger Passenger`、`Cabin *string`、`FlightNo string`、`Segments []Segment`、`Stops int`、`TotalDurationMin *int`、`TransferCities []string`、`BuildPrice *Money`、`Discount *float64`、`Bookable bool`、`Stale bool`、`ObservedAt string`、`Raw any`
- `type ReauthData struct {` —— Channel               string `json:"channel"`
  - 字段：`Channel string`、`CredentialPresent bool`、`CredentialFingerprint string`、`CredentialExpiresAt string`、`LoggedInAt string`
- `type ReauthInput struct {` —— Channel string `json:"channel" jsonschema:"要刷新凭证的渠道，首批只支持 qunar_list"`
  - 字段：`Channel string`
- `type Route struct {` —— DepCity    string `json:"depCity"`
  - 字段：`DepCity string`、`DepCode string`、`DepAirport string`、`ArrCity string`、`ArrCode string`、`ArrAirport string`
- `type Segment struct {` —— FlightNo    string `json:"flightNo"`
  - 字段：`FlightNo string`、`DepAirport string`、`DepTerminal string`、`DepTime string`、`ArrAirport string`、`ArrTerminal string`、`ArrTime string`、`DurationMin *int`、`Aircraft string`、`Stops int`
- `type SuggestInput struct {` —— Trip TripInput `json:"trip" jsonschema:"行程骨架：城市序列与日期序列"`
  - 字段：`Trip TripInput`
- `type SuggestVariantsData struct {` —— Options []SuggestedVariant `json:"options"`
  - 字段：`Options []SuggestedVariant`
- `type SuggestedVariant struct {` —— Label            string         `json:"label"`
  - 字段：`Label string`、`Origin string`、`ChangeSummary string`、`Legs []ItineraryLeg`、`TotalPrice *Money`、`TotalDurationMin *int`、`DurationKnown bool`、`Saving *Money`、`MeetsConstraints bool`、`Violations []string`、`NeedsUserConfirmation bool`
- `type TripInput struct {` —— Cities      []string `json:"cities"`
  - 字段：`Cities []string`、`Dates []string`、`AnchorLabel string`

### `internal/price`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- `func BasisComparable(id channelid.ID) bool`
- `func CentsToYuan(cents int64) float64`
- `func CheckTotalConsistent(fareCents, taxCents, totalCents int64) error`
- `func CompareOffer(a, b Offer) int`
- `func EvaluateComparable(kind Kind, priceBasis PriceBasis) bool`
- `func FliggyPriceBasisConfirmed() bool`
- `func ParseYuanToCents(s string) (int64, error)`
- `func QuoteComparable(q Quote) bool`
- `func TotalConsistent(fareCents, taxCents, totalCents int64) bool`
- `func YuanToCents(yuan float64) (int64, error)`
- `type Basis struct {` —— Channel 是渠道标识。
  - 字段：`Channel channelid.ID`、`Label string`、`Kind Kind`、`PriceBasis PriceBasis`、`Note string`、`TaxConfirmed bool`、`DefaultDetailLevel DetailLevel`
- `func AllBases() []Basis`
- `func BasisOf(id channelid.ID) (Basis, bool)`
- `type DetailLevel string`
- **const**：`DetailLevelList`、`DetailLevelLowest`、`DetailLevelCalendar` —— DetailLevelList 有明细与时刻。
- `type Kind string`
- **const**：`KindFlightDetail`、`KindRouteMin`、`KindUnknown` —— KindFlightDetail 明细级报价：有航班号、时刻、舱位。
- `type Offer struct {` —— Channel 是报价来源渠道；为空时回退到 Quote.Channel。
  - 字段：`Channel channelid.ID`、`Quote Quote`
- `func Cheapest(offers []Offer) *Offer`
- `func CheapestAny(offers []Offer) *Offer`
- `func SortOffers(offers []Offer) []Offer`
- `type Passenger struct {` —— Adult  int `json:"adult"`
  - 字段：`Adult int`、`Child int`、`Infant int`
- `type PriceBasis string`
- **const**：`PriceBasisTaxIncluded`、`PriceBasisTaxExcluded`、`PriceBasisTaxUnknown` —— PriceBasisTaxIncluded 渠道直接给一个已含税的价。
- `func ExpectedFliggyDomesticPriceBasis() PriceBasis`
- `type Quote struct {` —— Channel 是报价来源渠道。
  - 字段：`Channel channelid.ID`、`ChannelLabel string`、`Kind Kind`、`PriceBasis PriceBasis`、`Note string`、`TotalCents int64`、`FareCents int64`、`TaxCents int64`、`PriceBreakdownKnown bool`、`Currency string`、`Passenger Passenger`、`Cabin string`、`DetailLevel DetailLevel`、`Date string`、`Stops int`、`TotalDurationMin *int`、`ObservedAt time.Time`、`Stale bool`、`Bookable bool`
- `func NewQuote(id channelid.ID, date string, totalCents int64) (Quote, error)`
- `func Stamp(q Quote, id channelid.ID) (Quote, error)`

### `internal/redact`

来源 commit（该包非测试文件的最近改动）：`c0bcc93`

- **const**：`Redacted`、`SignaturePrefixLength` —— Redacted 是整体脱敏后的占位串（Cookie / Set-Cookie / Authorization 头、URL 敏感键的值）。
- **const**：`DefaultMaxBodyBytes`、`DefaultHTMLHeadBytes`、`FingerprintLength` —— DefaultMaxBodyBytes 是响应体默认上限：2KB。
- `func Fingerprint(s string) string`
- `type Options struct {` —— MaxBodyBytes 是响应体脱敏后保留的最大字节数，默认 2048。
  - 字段：`MaxBodyBytes int`、`HTMLHeadBytes int`
- `func DefaultOptions() Options`
- `type Redactor struct {` —— Has unexported fields.
- `func New(opts Options) *Redactor`
- `func (r *Redactor) Body(body []byte) string`
- `func (r *Redactor) CookieValue(name, value string) string`
- `func (r *Redactor) HTML(body []byte) string`
- `func (r *Redactor) Header(key, value string) string`
- `func (r *Redactor) Headers(h http.Header) map[string]string`
- `func (r *Redactor) Signature(value string) string`
- `func (r *Redactor) URL(rawURL string) string`

### `internal/suggest`

来源 commit（该包非测试文件的最近改动）：`420999b`

- **const**：`DefaultMinSavingCents`、`DefaultMaxDurationDeltaMin`、`DefaultMinLayoverMin`、`DefaultMaxLayoverMin`、`DefaultMinStayHours`、`DefaultMaxDateShiftDays`、`DefaultAbsoluteMaxDateShiftDays` —— DefaultMinSavingCents 是 R-1 的省额门槛：100 元。
- **const**：`RuleMinSaving`、`RuleMaxDurationDelta`、`RuleMinLayover`、`RuleMaxLayover`、`RuleMinStay`、`RuleNoFewerDays`、`RuleSameCountrySet`、`RuleKeepFirstLastCity`、`RuleDateShift`、`RuleNoAutoAdopt` —— RuleMinSaving         = "R-1"
- `type Config struct {` —— MinSavingCents 是 R-1：相对基线至少省多少分。
  - 字段：`MinSavingCents int64`、`MaxDurationDeltaMin int`、`MinLayoverMin int`、`MaxLayoverMin int`、`MinStayHours int`、`MaxDateShiftDays int`、`AbsoluteMaxDateShiftDays int`
- `func DefaultConfig() Config`
- `type Cost struct {` —— Kind 是代价的种类（如 order_changed / duration_added / date_shifted）。
  - 字段：`Kind string`、`Detail string`
- `type Engine struct {` —— Has unexported fields.
- `type IndexEntry struct {` —— Channel 是报价来源渠道。
  - 字段：`Channel channelid.ID`、`Kind price.Kind`、`Date string`、`TotalCents int64`、`LegIndex int`、`DurationMin int`
- `type Leg struct {` —— Dep 是出发城市。
  - 字段：`Dep string`、`Arr string`、`Date string`、`Countries []string`、`DurationMin int`、`TransferCities []string`、`LayoverMin int`、`StayHours float64`
- `type PriceIndex struct {` —— Has unexported fields.
- `type Suggestion struct {` —— Label 是候选的标签。
  - 字段：`Label string`、`Legs []Leg`、`TotalCents int64`、`DurationMin int`、`DurationKnown bool`、`SavingCents int64`、`DurationDeltaMin int`、`MeetsConstraints bool`、`Violations []Violation`、`NeedsUserConfirmation bool`、`Costs []Cost`、`Origin string`、`ChangeSummary string`
- `type Violation struct {` —— Rule 是规则编号（R-1..R-10）。
  - 字段：`Rule string`、`Detail string`


### §1.1 补充：首版生成时漏列的 7 个符号（研发核对时补出）

| 包 | 符号 | 语义 |
|---|---|---|
| `internal/price` | `ComparableFormula` | comparable 的唯一公式字符串（`comparable = (kind == flight_detail && priceBasis == tax_included)`） |
| `internal/price` | `CurrencyCNY` | 唯一支持的币种 |
| `internal/price` | `FliggyPriceBasisDocPath` | 飞猪国内含税口径的实测结论文档路径（Step 3 产出，文件现在还不存在） |
| `internal/channelid` | `AirportSuggestSource` | 机场码解析的来源名（`qunar_airport_suggest`） |
| `internal/redact`、`internal/credential` | `FingerprintLength` | 指纹长度（sha256 前 8 位）——**两个包各有一份同名同值的常量**（`go doc` 把 redact 的 const 块折叠成省略号，故首版未列出） |
| `internal/credential` | `SessionCookieName` | 去哪儿会话 cookie 名（`JSESSIONID`，登录是否完成的判据） |
| `internal/mcpserver` | `Instructions` | 服务说明（随 `tools/list` 出去的 instructions 字段） |

> 这 7 个是首版脚本的抽取盲区（**不是**代码缺失），研发已核对确认存在。

---

## 2. 内部 kind → 对外 errorType → coverage 集合对照表

**权威在 `internal/apperr`**（该包的包注释即这张表，**别处不写第二套映射**）。内部 kind 字符串**只活在 Go 侧**，绝不进响应的 `errorType` 字段（TC-AC4-11）。

| 内部 kind | 对外 errorType（PRD §4.0 枚举） | 落哪个集合 | 是否重试 |
|---|---|---|---|
| `auth_required` | `CredentialRequired`（诊断用） | `channelsSkipped`（`reason=no_credential`） | — |
| `credential_invalid` | `CredentialExpired` | `channelsFailed` | 不重试 |
| `risk_control` | `ChallengeRequired` | `channelsFailed` | 不重试 |
| `network` | `ChannelUnavailable`（整体超时→`Timeout`） | `channelsFailed` | 可退避重试 |
| `http_status` | `ChannelUnavailable`（429→`RateLimited`） | `channelsFailed` | 429 不重试 |
| `parse` | `ChannelUnavailable` | `channelsFailed` | 不重试（结构变更） |
| `upstream` | `ChannelUnavailable` | `channelsFailed` | 不重试 |
| `no_data` | `NoData`（**不是错误**） | 不进失败集合 → `dataEmpty=true` | — |
| `invalid_input` | `InvalidArgument` | 整体 `ok=false` | — |
| `not_found` | `NotFound` | 整体 `ok=false` | — |
| `login_required` | `LoginRequired` | `channelsFailed` | 不重试 |
| `internal` | `Internal` | 兜底 | — |

**分类优先级（风控优先，顺序不可调换）**：`risk_control`（验证页 / 403 / 滑块 / `code=7` / `bstatus.code=10004`）→ `credential_invalid`（`code=8` 或登录页 HTML）→ `upstream`（`code=-1` / `bstatus.code=1999` / `bstatus.code=-50`）→ `parse` → `http_status`（429 单独给 `RateLimited`）→ `network`。**上游同时给出风控信号与失效信号时按风控算。**

**重试策略**：4xx、429、限流、人机验证**一律不重试**；只有 5xx、网络错误、超时可退避重试（恰好 2 次）。

**coverage 三条不变式**（`internal/coverage` 的包注释，PRD §4.1）：

1. `channelsQueried == channelsSucceeded ⊎ channelsFailed`（并集相等、两两互斥）；
2. `channelsSkipped ∩ channelsQueried == ∅`——无凭证的鉴权渠道**只在** `channelsSkipped`（`reason="no_credential"`，诊断 `errorType="CredentialRequired"`），既不在 `channelsQueried`、也不在 `channelsFailed`；
3. `AllChannelsUnavailable` **只在「实际尝试的渠道非空且全部失败」**时触发——**被跳过的渠道不参与**。

**`dataEmpty` 口径**：`dataEmpty` **只由 A 类（免凭证）渠道决定**——鉴权渠道的缺席（`channelsSkipped` 或 `channelsFailed`）**不得**置 `dataEmpty=true`；只有「渠道正常但无报价」才置 `true`。

---

## 3. 渠道 → `kind` / `priceBasis` / `comparable` 对照表

**权威在 `internal/price` 的 `bases` 表**（`BasisOf(channelid.ID)` / `AllBases()`），`reference/channel-facts.yaml` 与 `PRD §3.2` 与之对齐。

| 渠道 `go_id` | 渠道标签 | `kind` | `priceBasis` | `comparable` | 默认 `detailLevel` | `note`（固定文案，逐字） |
|---|---|---|---|---|---|---|
| `qunar_lowprice` | 去哪儿低价库 | `route_min` | `tax_included` | **false** | `lowest` | 去哪儿为航线级聚合参考价，新机场可能偏高 |
| `qunar_list` | 去哪儿列表 | `flight_detail` | `tax_unknown` | **false** | `list` | 来自登录态渠道，口径待实测确证；与航线级聚合价口径不同，可能更低 |
| `fliggy_domestic` | 飞猪国内 | `flight_detail` | `tax_unknown` | **false** | `list` | 飞猪价格含税口径待实测确证，跨渠道报价不得宣称语义等价 |
| `fliggy_intl_calendar` | 飞猪国际日历 | `route_min` | `tax_included` | **false** | `calendar` | 日期粒度最低价，无起降时刻，仅供国际线日期级比价 |
| `fliggy_intl_detail` | 飞猪国际明细 | `flight_detail` | `tax_included` | **true** | `list` | 国际线明细级报价（fixture 回放口径） |

**可比性判据（唯一公式，yaml 与 Go 侧共用一份）**：

```
comparable = (kind == flight_detail && priceBasis == tax_included)
```

**枚举固定三值**（不得出现第四种写法）：`kind ∈ {flight_detail, route_min, unknown}`（`unknown` 出现即视为 bug）；`priceBasis ∈ {tax_included, tax_excluded, tax_unknown}`（判不出来填 `tax_unknown`，**不用 `tax_excluded` 兜底**）。

> ⚠️ `fliggy_intl_detail` 是 **experimental**，**不做跨渠道结论**（F-6 / SP-17）；其 `note` 里的「fixture 回放口径」**不得**被改写成「实时价」。

---

## 4. `internal/suggest` 现状与缺口

### 4.1 已存在

`Config` / `DefaultConfig()` / `Default*` 阈值常量 / `Rule*` 规则编号常量 / `Leg` / `IndexEntry` / `PriceIndex` / `Violation` / `Suggestion`（除 `Costs`）。

### 4.2 已落地的契约对齐（commit `420999b`）

研发已按 PM 裁定把对外字段名与档位字段落成：

| 改动 | 内容 | 依据 |
|---|---|---|
| `Suggestion.DurationKnown bool`（`json:"durationKnown"`） | **新增**字段。档位判定的**唯一依据**；`false` 时 `DurationMin` 无意义（对外出 `null`） | PRD §5.5 拍板注、AC-8.14 |
| `Suggestion.NeedsUserConfirmation` 的 JSON tag | 由 `needsUserConfirmation` 改为 **`needsUserConfirm`**（Go 字段名保留） | PRD §5.3 / AC-8.9 / AC-8.13、规格 §5.2、SP-13 |
| `Suggestion.Costs []Cost` + `type Cost struct{ Kind, Detail string }` | **新增**代价说明列表 | SP-16、规格 §3.5 |
| `internal/mcpserver/types.go` | 同步上面对外字段名（`durationKnown` 与 `needsUserConfirm`） | 同上 |

> ⚠️ **尚未看到的是「出参侧」的完整形状**：`durationKnown` 已在 DTO 上出现，但 `totalDurationMin` 拿不到时对外要出 **`null`** 而不是 `0`（PRD §7.5）——请研发确认映射层按 `DurationKnown=false → totalDurationMin=null` 处理。

### 4.3 仍缺（Step 2 待实现，21 个符号；归属 `internal/suggest`，一律导出）

| 类别 | 符号 |
|---|---|
| 类型 | `Option`、`Delta`、`Cost`（已在途）、`LegMetrics`、`OptionPrice`、`PricedOption`、`DayQuote`、`DateWindowResult` |
| 已有类型补字段 | `Suggestion.Costs []Cost`（已在途） |
| 函数 | `MeasureLegs(legs []Leg) LegMetrics`、`PriceOption(idx PriceIndex, opt Option) PricedOption`、`Judge(cfg Config, baseline, candidate Option) (Suggestion, Delta)`、`GenerateCandidates(cfg Config, baseline Option, idx PriceIndex) []Suggestion`、`NewPriceIndex(entries []IndexEntry) PriceIndex`、`WindowDates(startDate string, days int) ([]string, error)`、`PickCheapestDates(days []DayQuote) DateWindowResult`、`AnchorWindow(anchor time.Time) []string` |
| 常量 | `PriceModeSumOfLegLowest = "sum_of_leg_lowest"`、`DayStatusCovered = "covered"`、`DayStatusNotCovered = "not_covered"` |
| 导出访问器 | `func (p PriceIndex) Entries() []IndexEntry`（`entries` 目前是未导出字段，外部测试包取不到） |

> **签名以测试侧 L0 用例为准**（`internal/suggest/*_pending_l0_test.go` 里写死了调用形态），研发照此实现即可对齐。

---

## 5. 生成方式与复核

- §1 由 `go doc -all ./internal/<包>` 机械生成（结构体字段一并展开），生成器是 PM 的临时脚本、不入库；研发可随时用 `go doc` 复核。
- §2 / §3 的表格内容**逐字取自** `internal/apperr` 与 `internal/price` 的包注释与 `bases` 表，**不是 PM 另写的口径**。
- **发现不一致请报 PM**，由 PM 决定改代码还是改文档——**不要在本文里改口径**。
