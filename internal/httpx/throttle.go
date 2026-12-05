package httpx

import (
	"context"
	"sync"
	"time"
)

// throttle 是最小间隔令牌桶：保证同一客户端相邻两次出站请求的间隔不小于 interval。
//
// 记账用**虚拟时钟**：只有节流器自己睡出去的时长才推进虚拟时间，
// 因此注入假 Sleep（测试用假时钟）时等待序列完全确定、可断言。
// 真实等待模式下再用真实耗时校正虚拟时钟，避免上游响应慢时额外空等。
type throttle struct {
	mu       sync.Mutex
	interval time.Duration
	now      time.Time // 虚拟当前时刻
	next     time.Time // 下一次允许发起请求的最早虚拟时刻
	started  bool
	sleep    func(time.Duration)
	realTime bool // 是否用真实耗时校正虚拟时钟
}

// newThrottle 构造节流器；sleep 为 nil 时用真实定时器。
func newThrottle(interval time.Duration, sleep func(time.Duration), realTime bool) *throttle {
	return &throttle{interval: interval, sleep: sleep, realTime: realTime}
}

// acquire 阻塞到允许发起下一次请求为止。
//
// interval 为零表示不限速，直接返回（不 sleep、不 busy-loop）。
func (t *throttle) acquire(ctx context.Context) error {
	if t == nil || t.interval <= 0 {
		return nil
	}
	t.mu.Lock()
	if !t.started {
		t.started = true
		t.now = time.Now()
		t.next = t.now
	}
	now := t.now
	if t.next.Before(now) {
		t.next = now
	}
	wait := t.next.Sub(now)
	t.next = t.next.Add(t.interval)
	t.now = t.now.Add(wait)
	t.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	return t.doSleep(ctx, wait)
}

// advance 用真实耗时校正虚拟时钟（只在真实等待模式生效）。
func (t *throttle) advance(d time.Duration) {
	if t == nil || !t.realTime || d <= 0 {
		return
	}
	t.mu.Lock()
	t.now = t.now.Add(d)
	t.mu.Unlock()
}

// doSleep 执行等待：注入的假时钟优先，否则用可被 ctx 打断的定时器。
func (t *throttle) doSleep(ctx context.Context, d time.Duration) error {
	if t.sleep != nil {
		t.sleep(d)
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
