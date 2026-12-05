package tray

import (
	"context"
	"math"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryTunerRespectsExplicitEnvVars(t *testing.T) {
	gcCalls := 0
	limitCalls := 0
	tuner := &MemoryTuner{
		lookupEnv: func(key string) (string, bool) {
			if key == "GOGC" {
				return "200", true
			}
			if key == "GOMEMLIMIT" {
				return "256MiB", true
			}
			return "", false
		},
		setGCPercent: func(p int) int {
			gcCalls++
			return p
		},
		setMemoryLimit: func(limit int64) int64 {
			if limit >= 0 {
				limitCalls++
			}
			return math.MaxInt64
		},
	}

	res := tuner.ApplyDefaults()
	if res.GCPercentApplied || res.MemoryLimitApplied || gcCalls != 0 || limitCalls != 0 {
		t.Fatalf("explicit env vars must never be overridden: res=%+v gcCalls=%d limitCalls=%d", res, gcCalls, limitCalls)
	}
}

func TestMemoryTunerAppliesDefaultsWhenUnsetAndPreservesExistingLimit(t *testing.T) {
	var appliedGC int
	var currentLimit int64 = math.MaxInt64
	tuner := &MemoryTuner{
		lookupEnv: func(string) (string, bool) { return "", false },
		setGCPercent: func(p int) int {
			appliedGC = p
			return 100
		},
		setMemoryLimit: func(limit int64) int64 {
			prev := currentLimit
			if limit >= 0 {
				currentLimit = limit
			}
			return prev
		},
	}

	res := tuner.ApplyDefaults()
	if !res.GCPercentApplied || !res.MemoryLimitApplied {
		t.Fatalf("expected both defaults applied when unset: %+v", res)
	}
	if appliedGC != defaultIdleGCPercent || currentLimit != defaultIdleMemoryLimit {
		t.Fatalf("unexpected defaults: gc=%d limit=%d", appliedGC, currentLimit)
	}

	// If app.fitMemoryLimit already applied a larger ledger-scaled limit, do not clobber it.
	currentLimit = 128 << 20
	res2 := tuner.ApplyDefaults()
	if res2.MemoryLimitApplied || currentLimit != 128<<20 {
		t.Fatalf("must preserve existing finite memory limit: res=%+v limit=%d", res2, currentLimit)
	}
}

func TestMemoryTunerThrottlesFreeOSMemory(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	var idle, released uint64
	freeCount := 0
	tuner := &MemoryTuner{
		minInterval:      5 * time.Minute,
		releaseThreshold: 4 << 20,
		now:              func() time.Time { return now },
		readMemStats: func(ms *runtime.MemStats) {
			ms.HeapIdle = idle
			ms.HeapReleased = released
		},
		freeOSMemory: func() { freeCount++ },
	}

	// Below threshold: skip.
	idle, released = 3<<20, 0
	if tuner.MaybeFreeOSMemory() || freeCount != 0 {
		t.Fatalf("should skip release below threshold, freeCount=%d", freeCount)
	}

	// Above threshold: release once.
	idle, released = 10<<20, 2<<20
	if !tuner.MaybeFreeOSMemory() || freeCount != 1 {
		t.Fatalf("expected first release, freeCount=%d", freeCount)
	}

	// Within cooldown interval: throttled.
	now = now.Add(2 * time.Minute)
	if tuner.MaybeFreeOSMemory() || freeCount != 1 {
		t.Fatalf("should be throttled within cooldown, freeCount=%d", freeCount)
	}

	// Past cooldown: release again.
	now = now.Add(4 * time.Minute)
	if !tuner.MaybeFreeOSMemory() || freeCount != 2 {
		t.Fatalf("expected second release after cooldown, freeCount=%d", freeCount)
	}
}

func TestMemoryTunerIdleLoopExitsCleanlyOnCancel(t *testing.T) {
	var ticks atomic.Int32
	tuner := &MemoryTuner{
		minInterval:      time.Nanosecond,
		releaseThreshold: 1,
		now:              time.Now,
		readMemStats: func(ms *runtime.MemStats) {
			ms.HeapIdle = 8 << 20
			ms.HeapReleased = 0
		},
		freeOSMemory: func() { ticks.Add(1) },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := tuner.StartIdleLoop(ctx, 5*time.Millisecond)

	deadline := time.Now().Add(500 * time.Millisecond)
	for ticks.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("idle memory loop did not exit after context cancellation")
	}
	if ticks.Load() == 0 {
		t.Fatal("expected at least one idle trim evaluation")
	}
}
