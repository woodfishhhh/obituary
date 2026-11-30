package lifecycle_test

import (
	"fmt"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestExternalPodmanBeforeSendSkipsConcurrentLifespanChange(t *testing.T) {
	t.Run("concurrent-extend-before-send-zero-stop-calls", func(t *testing.T) {
		f, stub, it := podmanFixture(t)
		stub.beforeAction = func(verb string) {
			if verb == "stop" {
				if _, err := f.svc.Extend([]string{fmt.Sprint(it.ID)}, 24*time.Hour); err != nil {
					t.Errorf("concurrent extend before send: %v", err)
				}
			}
		}
		f.clock = f.clock.Add(2 * time.Hour)
		rows, err := f.svc.Sweep(false)
		if err != nil || len(rows) != 1 || rows[0].Action != core.ActionSkipped || len(stub.calls) != 0 || !stub.row.Running {
			t.Fatalf("expected zero stop calls on pre-send extend: rows=%+v calls=%v running=%v err=%v", rows, stub.calls, stub.row.Running, err)
		}
		st, err := f.svc.Store.Read()
		if err != nil || len(st.ExternalIntents) != 0 || len(st.Items) != 1 || len(st.Burials) != 0 {
			t.Fatalf("unexpected ledger after pre-send extend: intents=%+v items=%d burials=%d err=%v", st.ExternalIntents, len(st.Items), len(st.Burials), err)
		}
	})

	t.Run("concurrent-cancel-before-send-zero-stop-calls", func(t *testing.T) {
		f, stub, it := podmanFixture(t)
		stub.beforeAction = func(verb string) {
			if verb == "stop" {
				if _, err := f.svc.Cancel([]string{fmt.Sprint(it.ID)}); err != nil {
					t.Errorf("concurrent cancel before send: %v", err)
				}
			}
		}
		f.clock = f.clock.Add(2 * time.Hour)
		rows, err := f.svc.Sweep(false)
		if err != nil || len(rows) != 1 || rows[0].Action != core.ActionSkipped || len(stub.calls) != 0 || !stub.row.Running {
			t.Fatalf("expected zero stop calls on pre-send cancel: rows=%+v calls=%v running=%v err=%v", rows, stub.calls, stub.row.Running, err)
		}
		st, err := f.svc.Store.Read()
		if err != nil || len(st.ExternalIntents) != 0 || len(st.Items) != 0 || len(st.Burials) != 0 {
			t.Fatalf("unexpected ledger after pre-send cancel: intents=%+v items=%d burials=%d err=%v", st.ExternalIntents, len(st.Items), len(st.Burials), err)
		}
	})
}
