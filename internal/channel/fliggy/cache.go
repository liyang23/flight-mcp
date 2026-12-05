package fliggy

import (
	"sync"
	"time"
)

// CityCache 是城市码解析结果的进程内缓存。
//
// 存在的理由：searchow 必须同时带飞猪城市码与中文城市名，每次查询都要先过一遍
// city_search.do；缓存后同一城市的重复查询不再打上游（yaml 的 implementation_notes：
// 「参照实现用 min_interval=0.3s 的客户端限速」）。
//
// 缓存里只有城市码与中文名，**不含任何凭证**，也不含报价。
//
// 零值不可用，请用 NewCityCache 构造；nil 的 *CityCache 全部方法安全（不缓存）。
type CityCache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]cityEntry
	now     func() time.Time
}

// cityEntry 是缓存里的一条记录。
type cityEntry struct {
	city    City
	savedAt time.Time
}

// NewCityCache 构造城市码缓存。
//
// ttl <= 0 时用 CacheTTL（5 分钟，对齐 PRD §3.5 的渠道 TTL）。
func NewCityCache(ttl time.Duration) *CityCache {
	if ttl <= 0 {
		ttl = CacheTTL
	}
	return &CityCache{
		ttl:     ttl,
		entries: make(map[string]cityEntry),
		now:     time.Now,
	}
}

// Get 取缓存里的城市；没有或已过期时返回 false。
//
// nil 接收者安全（视为没有缓存）。
func (c *CityCache) Get(key string) (City, bool) {
	if c == nil {
		return City{}, false
	}
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return City{}, false
	}
	if c.now().Sub(entry.savedAt) > c.ttl {
		return City{}, false
	}
	return entry.city, true
}

// Put 写入城市。
//
// nil 接收者安全（直接丢弃）。
func (c *CityCache) Put(key string, city City) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = cityEntry{city: city, savedAt: c.now()}
}
