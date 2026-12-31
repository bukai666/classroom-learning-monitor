// Package vclock 提供可配置的虚拟时钟，用于测试与截图演示：
// 把「现在」固定到某个真实课表时段（如周二 14:05），
// 即可让当堂课/签到/测验等按真实课表数据运转，无需伪造全天假课。
// 仅影响业务墙钟判定（上课窗口、周次、签到期限等），
// 不影响 JWT 签发、WS 心跳等基础设施时间。重启后自动恢复真实时钟。
package vclock

import (
	"sync"
	"time"
)

var (
	mu       sync.RWMutex
	override *time.Time
)

// Set 固定「现在」（保留 t 的时区）；零值等效 Clear。
func Set(t time.Time) {
	mu.Lock()
	defer mu.Unlock()
	if t.IsZero() {
		override = nil
		return
	}
	copied := t
	override = &copied
}

// Clear 恢复真实时钟。
func Clear() { Set(time.Time{}) }

// Now 返回当前生效的墙钟：已固定则返回虚拟值，否则返回真实时间。
func Now() time.Time {
	mu.RLock()
	defer mu.RUnlock()
	if override != nil {
		return *override
	}
	return time.Now()
}

// Configured 返回虚拟时间与是否启用。
func Configured() (time.Time, bool) {
	mu.RLock()
	defer mu.RUnlock()
	if override == nil {
		return time.Time{}, false
	}
	return *override, true
}
