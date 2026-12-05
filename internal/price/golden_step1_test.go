package price

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"flight-mcp/internal/channelid"
)

const (
	// fixturePath 是合成的多渠道报价夹具。
	fixturePath = "testdata/multi_channel.json"
	// goldenPath 是排序结果的固化期望值。
	goldenPath = "testdata/golden_merged_sorted.json"
)

// fixtureFile 是夹具文件结构。
type fixtureFile struct {
	// Synthetic 必须是 true：夹具是人工合成的，不是真实抓包数据。
	Synthetic bool           `json:"synthetic"`
	Note      string         `json:"note"`
	Quotes    []fixtureQuote `json:"quotes"`
}

// fixtureQuote 是夹具里的一条报价。
type fixtureQuote struct {
	Channel             string           `json:"channel"`
	Date                string           `json:"date"`
	TotalPriceCents     int64            `json:"totalPriceCents"`
	TotalDurationMin    *int             `json:"totalDurationMin"`
	Stops               int              `json:"stops"`
	Cabin               string           `json:"cabin"`
	DetailLevel         string           `json:"detailLevel"`
	Currency            string           `json:"currency"`
	Passenger           fixturePassenger `json:"passenger"`
	PriceBreakdownKnown bool             `json:"priceBreakdownKnown"`
	ObservedAt          string           `json:"observedAt"`
}

// fixturePassenger 是夹具里的乘客构成。
type fixturePassenger struct {
	Adult  int `json:"adult"`
	Child  int `json:"child"`
	Infant int `json:"infant"`
}

// goldenFile 是 golden 文件结构。
type goldenFile struct {
	Synthetic     bool          `json:"synthetic"`
	Source        string        `json:"source"`
	FixtureSha256 string        `json:"fixtureSha256"`
	Sorted        []goldenEntry `json:"sorted"`
	Cheapest      *goldenEntry  `json:"cheapest"`
	CheapestAny   *goldenEntry  `json:"cheapestAny"`
	Notes         []string      `json:"notes"`
}

// goldenEntry 是 golden 里的一条 (channel, totalPrice, kind) 三元组。
type goldenEntry struct {
	Channel         string `json:"channel"`
	TotalPriceCents int64  `json:"totalPriceCents"`
	Kind            string `json:"kind"`
}

// TestGoldenSorted 是 PRD AC-2.6 的跨渠道排序回归（本地 golden 比对，不依赖 CI）。
//
// 跑法：go test ./internal/price/... -run Golden
//
// 流程：读夹具 → 构造 Offer（盖章）→ 排序 → 与 golden 逐条比对 (channel, totalPrice, kind)
// 三元组 → 断言 cheapest / cheapestAny 与 golden 一致。
func TestGoldenSorted(t *testing.T) {
	rawFixture, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("读取夹具 %s 失败：%v", fixturePath, err)
	}
	sum := sha256.Sum256(rawFixture)
	fixtureSha := hex.EncodeToString(sum[:])

	var golden goldenFile
	rawGolden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取 golden %s 失败：%v", goldenPath, err)
	}
	if err := json.Unmarshal(rawGolden, &golden); err != nil {
		t.Fatalf("解析 golden 失败：%v", err)
	}
	if !golden.Synthetic {
		t.Fatalf("golden 必须标记 synthetic=true")
	}
	if golden.FixtureSha256 != fixtureSha {
		t.Fatalf("夹具内容已变但 golden 未同步：夹具 sha256 = %s，golden 里记的是 %s", fixtureSha, golden.FixtureSha256)
	}

	offers := loadFixture(t)

	// 排序结果与 golden 逐条比对。
	sorted := SortOffers(offers)
	if len(sorted) != len(golden.Sorted) {
		t.Fatalf("排序结果条数 = %d，golden 期望 %d", len(sorted), len(golden.Sorted))
	}
	for i := range golden.Sorted {
		want := golden.Sorted[i]
		got := sorted[i]
		gotChannel := string(got.channelOf())
		gotKind := string(got.Quote.Kind)
		if gotChannel != want.Channel || got.Quote.TotalCents != want.TotalPriceCents || gotKind != want.Kind {
			t.Errorf("第 %d 条排序结果不符：实际 (%s, %d, %s)，golden (%s, %d, %s)",
				i+1, gotChannel, got.Quote.TotalCents, gotKind,
				want.Channel, want.TotalPriceCents, want.Kind)
		}
	}

	// cheapest / cheapestAny 与排序结果同源：同一个 offers 切片、同一套 comparability 规则。
	assertGoldenEntry(t, "cheapest", Cheapest(offers), golden.Cheapest)
	assertGoldenEntry(t, "cheapestAny", CheapestAny(offers), golden.CheapestAny)
}

// assertGoldenEntry 比对一条 cheapest / cheapestAny 结果与 golden 的期望。
func assertGoldenEntry(t *testing.T, name string, got *Offer, want *goldenEntry) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s = (%s, %d, %s)，期望 nil", name, got.channelOf(), got.Quote.TotalCents, got.Quote.Kind)
		}
		return
	}
	if got == nil {
		t.Errorf("%s = nil，期望 (%s, %d, %s)", name, want.Channel, want.TotalPriceCents, want.Kind)
		return
	}
	if string(got.channelOf()) != want.Channel || got.Quote.TotalCents != want.TotalPriceCents || string(got.Quote.Kind) != want.Kind {
		t.Errorf("%s = (%s, %d, %s)，期望 (%s, %d, %s)",
			name, got.channelOf(), got.Quote.TotalCents, got.Quote.Kind,
			want.Channel, want.TotalPriceCents, want.Kind)
	}
}

// loadFixture 读夹具并构造 Offer 列表。
func loadFixture(t *testing.T) []Offer {
	t.Helper()
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("读取夹具 %s 失败：%v", fixturePath, err)
	}
	var fx fixtureFile
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("解析夹具失败：%v", err)
	}
	if !fx.Synthetic {
		t.Fatalf("夹具必须标记 synthetic=true：它不是真实抓包数据，不得混入真实响应")
	}
	if len(fx.Quotes) == 0 {
		t.Fatalf("夹具里没有报价")
	}
	offers := make([]Offer, 0, len(fx.Quotes))
	for i, fq := range fx.Quotes {
		q, err := quoteFromFixture(fq)
		if err != nil {
			t.Fatalf("第 %d 条夹具报价构造失败：%v", i+1, err)
		}
		offers = append(offers, Offer{Channel: channelid.ID(fq.Channel), Quote: q})
	}
	return offers
}

// quoteFromFixture 把夹具里的一条报价变成已盖章的 Quote。
//
// kind / priceBasis / note / 渠道标签一律取自渠道常量表（盖章），夹具只提供金额、
// 时长、乘客构成这些「报价内容」。
func quoteFromFixture(fq fixtureQuote) (Quote, error) {
	q := Quote{
		TotalCents:          fq.TotalPriceCents,
		FareCents:           fq.TotalPriceCents,
		TaxCents:            0,
		PriceBreakdownKnown: fq.PriceBreakdownKnown,
		Cabin:               fq.Cabin,
		Date:                fq.Date,
		Stops:               fq.Stops,
		TotalDurationMin:    fq.TotalDurationMin,
		Passenger: Passenger{
			Adult:  fq.Passenger.Adult,
			Child:  fq.Passenger.Child,
			Infant: fq.Passenger.Infant,
		},
	}
	stamped, err := Stamp(q, channelid.ID(fq.Channel))
	if err != nil {
		return Quote{}, err
	}
	if fq.DetailLevel != "" {
		stamped.DetailLevel = DetailLevel(fq.DetailLevel)
	}
	if fq.Currency != "" {
		stamped.Currency = fq.Currency
	}
	if fq.ObservedAt != "" {
		ts, err := time.Parse(time.RFC3339, fq.ObservedAt)
		if err != nil {
			return Quote{}, err
		}
		stamped.ObservedAt = ts
	}
	return stamped, nil
}

// TestGoldenFixtureIsSynthetic 断言夹具是合成数据、不含凭证明文。
func TestGoldenFixtureIsSynthetic(t *testing.T) {
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("读取夹具 %s 失败：%v", fixturePath, err)
	}
	var fx fixtureFile
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("解析夹具失败：%v", err)
	}
	if !fx.Synthetic {
		t.Fatalf("夹具必须标记 synthetic=true")
	}
	// 敏感字段名不得出现：cookie / token / session / password / secret / credential。
	lower := strings.ToLower(string(raw))
	for _, banned := range []string{"cookie", "token", "session", "password", "secret", "credential", "jsessionid"} {
		if strings.Contains(lower, banned) {
			t.Errorf("夹具里出现了敏感字样 %q，夹具不得含任何凭证明文", banned)
		}
	}
}
