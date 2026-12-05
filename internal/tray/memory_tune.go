package tray

import (
	"context"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	// Gentle resident defaults applied only when the user did not set GOGC or
	// GOMEMLIMIT explicitly. 50 keeps idle tray heap compact without thrashing.
	defaultIdleGCPercent        = 50
	defaultIdleMemoryLimit      = 32 << 20
	defaultFreeOSInterval       = 5 * time.Minute
	defaultIdleReleaseThreshold = 4 << 20
)

// TuneResult reports which runtime defaults were applied.
type TuneResult struct {
	GCPercentApplied   bool
	MemoryLimitApplied bool
}

// MemoryTuner applies conservative Go runtime defaults and throttled idle OS
// memory release for the resident tray process without ever overriding explicit
// user GOGC/GOMEMLIMIT settings or disrupting scheduled daemon ticks.
type MemoryTuner struct {
	mu               sync.Mutex
	minInterval      time.Duration
	releaseThreshold uint64
	lastFree         time.Time

	now            func() time.Time
	lookupEnv      func(string) (string, bool)
	readMemStats   func(*runtime.MemStats)
	freeOSMemory   func()
	setGCPercent   func(int) int
	setMemoryLimit func(int64) int64
}

// NewMemoryTuner returns a tuner configured for the resident tray process.
func NewMemoryTuner() *MemoryTuner {
	return &MemoryTuner{
		minInterval:      defaultFreeOSInterval,
		releaseThreshold: defaultIdleReleaseThreshold,
		now:              time.Now,
		lookupEnv:        os.LookupEnv,
		readMemStats:     runtime.ReadMemStats,
		freeOSMemory:     debug.FreeOSMemory,
		setGCPercent:     debug.SetGCPercent,
		setMemoryLimit:   debug.SetMemoryLimit,
	}
}

// ApplyDefaults configures gentle GC and soft memory defaults when neither the
// user environment nor an existing tighter/dynamic limit has already set them.
func (t *MemoryTuner) ApplyDefaults() TuneResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	var res TuneResult
	if !t.hasEnv("GOGC") {
		t.setGCPercent(defaultIdleGCPercent)
		res.GCPercentApplied = true
	}
	if !t.hasEnv("GOMEMLIMIT") && t.setMemoryLimit(-1) == math.MaxInt64 {
		t.setMemoryLimit(defaultIdleMemoryLimit)
		res.MemoryLimitApplied = true
	}
	return res
}

// MaybeFreeOSMemory returns idle heap spans to the OS when the cooldown has
// elapsed and unreleased idle heap exceeds the configured threshold.
func (t *MemoryTuner) MaybeFreeOSMemory() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if !t.lastFree.IsZero() && now.Sub(t.lastFree) < t.minInterval {
		return false
	}
	var ms runtime.MemStats
	t.readMemStats(&ms)
	if idleUnreleasedBytes(ms) < t.releaseThreshold {
		return false
	}
	t.freeOSMemory()
	t.lastFree = now
	return true
}

// StartIdleLoop periodically evaluates MaybeFreeOSMemory until ctx is canceled.
// The returned channel closes once the background goroutine has exited cleanly.
func (t *MemoryTuner) StartIdleLoop(ctx context.Context, period time.Duration) <-chan struct{} {
	done := make(chan struct{})
	if period <= 0 {
		period = defaultFreeOSInterval
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				t.MaybeFreeOSMemory()
			}
		}
	}()
	return done
}

func (t *MemoryTuner) hasEnv(key string) bool {
	val, ok := t.lookupEnv(key)
	return ok && strings.TrimSpace(val) != ""
}

func idleUnreleasedBytes(ms runtime.MemStats) uint64 {
	if ms.HeapIdle <= ms.HeapReleased {
		return 0
	}
	return ms.HeapIdle - ms.HeapReleased
}
