package qunar

import (
	"sync"
	"time"

	"flight-mcp/internal/geo"
)

// Cache 是机场码枚举（suggest 结果）的进程内缓存。
//
// 存在的理由：all_airports 会把「出发城市 × 到达城市」的机场组合两两展开，
// 每次都重新解析会让上游请求数放大成平方级（yaml 的 implementation_notes：
// 「all_airports 语义会让请求数平方级放大，要设上限并复用机场枚举缓存」）。
//
// 缓存里只有机场码与展示名，**不含任何凭证**，也不含报价。
//
// 零值不可用，请用 NewCache 构造；nil 的 *Cache 全部方法安全（不缓存）。
type Cache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]cacheEntry
	now     func() time.Time
}

// cacheEntry 是缓存里的一条记录。
type cacheEntry struct {
	airports []geo.Airport
	// savedAt 是写入时刻。
	savedAt time.Time
}

// NewCache 构造机场码枚举缓存。
//
// ttl <= 0 时用 CacheTTL（15 分钟，对齐 PRD §3.5 的渠道 TTL）。
func NewCache(ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = CacheTTL
	}
	return &Cache{
		ttl:     ttl,
		entries: make(map[string]cacheEntry),
		now:     time.Now,
	}
}

// Get 取缓存里的机场码列表；没有或已过期时返回 false。
//
// nil 接收者安全（视为没有缓存）。
func (c *Cache) Get(key string) ([]geo.Airport, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if c.now().Sub(entry.savedAt) > c.ttl {
		return nil, false
	}
	// 返回副本：调用方改不动缓存里的内容。
	out := make([]geo.Airport, len(entry.airports))
	copy(out, entry.airports)
	return out, true
}

// Put 写入机场码列表。
//
// nil 接收者安全（直接丢弃）。
func (c *Cache) Put(key string, airports []geo.Airport) {
	if c == nil {
		return
	}
	stored := make([]geo.Airport, len(airports))
	copy(stored, airports)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = cacheEntry{airports: stored, savedAt: c.now()}
}
