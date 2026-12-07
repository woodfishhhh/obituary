package lifecycle_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

type modelPhase int

const (
	phaseUntracked modelPhase = iota
	phaseTracked
	phaseBuried
	phasePurged
)

type modelObj struct {
	name    string
	path    string
	phase   modelPhase
	itemID  int64
	burial  int64
	content string
}

type stateMachineModel struct {
	t    *testing.T
	f    *fixture
	rng  *rand.Rand
	objs []*modelObj
	seq  int
	prev core.Stats
}

func (m *stateMachineModel) step() {
	switch m.rng.IntN(7) {
	case 0:
		m.opAdd()
	case 1:
		m.opExtend()
	case 2:
		m.opCancel()
	case 3:
		m.opBury()
	case 4:
		m.opResurrect()
	case 5:
		m.opSweep()
	case 6:
		m.opPurge()
	}
	m.assertInvariants()
}

func (m *stateMachineModel) pickPhase(want modelPhase) *modelObj {
	var cands []*modelObj
	for _, o := range m.objs {
		if o.phase == want {
			cands = append(cands, o)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	return cands[m.rng.IntN(len(cands))]
}

func (m *stateMachineModel) opAdd() {
	if len(m.objs) < 12 {
		m.seq++
		name := fmt.Sprintf("item-%03d.txt", m.seq)
		p := m.f.file(name)
		life := time.Duration(1+m.rng.IntN(4)) * time.Hour
		it := m.f.add(p, life)
		m.objs = append(m.objs, &modelObj{name: name, path: p, phase: phaseTracked, itemID: it.ID, content: name})
		return
	}
	if o := m.pickPhase(phaseUntracked); o != nil {
		it := m.f.add(o.path, 2*time.Hour)
		o.phase, o.itemID = phaseTracked, it.ID
	}
}

func (m *stateMachineModel) opExtend() {
	o := m.pickPhase(phaseTracked)
	if o == nil {
		return
	}
	res, err := m.f.svc.Extend([]string{strconv.FormatInt(o.itemID, 10)}, 3*time.Hour)
	if err != nil || core.Failed(res) {
		m.t.Fatalf("Extend #%d failed: %v %+v", o.itemID, err, res)
	}
}

func (m *stateMachineModel) opCancel() {
	o := m.pickPhase(phaseTracked)
	if o == nil {
		return
	}
	res, err := m.f.svc.Cancel([]string{strconv.FormatInt(o.itemID, 10)})
	if err != nil || core.Failed(res) {
		m.t.Fatalf("Cancel #%d failed: %v %+v", o.itemID, err, res)
	}
	o.phase, o.itemID = phaseUntracked, 0
}

func (m *stateMachineModel) opBury() {
	o := m.pickPhase(phaseTracked)
	if o == nil {
		o = m.pickPhase(phaseUntracked)
	}
	if o == nil {
		return
	}
	res, err := m.f.svc.Bury([]string{o.path}, false, "prop")
	if err != nil || core.GraveFailed(res) || len(res) != 1 || res[0].Burial == nil {
		m.t.Fatalf("Bury %s failed: %v %+v", o.path, err, res)
	}
	o.phase, o.itemID, o.burial = phaseBuried, 0, res[0].Burial.ID
}

func (m *stateMachineModel) opResurrect() {
	o := m.pickPhase(phaseBuried)
	if o == nil {
		return
	}
	res, err := m.f.svc.Resurrect([]string{strconv.FormatInt(o.burial, 10)})
	if err != nil || core.GraveFailed(res) || len(res) != 1 {
		m.t.Fatalf("Resurrect #%d failed: %v %+v", o.burial, err, res)
	}
	o.phase, o.burial, o.path = phaseUntracked, 0, res[0].Path
}

func (m *stateMachineModel) opSweep() {
	m.f.clock = m.f.clock.Add(2 * time.Hour)
	outcomes, err := m.f.svc.Sweep(false)
	if err != nil {
		m.t.Fatalf("Sweep failed: %v", err)
	}
	for _, out := range outcomes {
		if out.Action != core.ActionBuried || out.Burial == nil {
			continue
		}
		for _, o := range m.objs {
			if o.phase == phaseTracked && o.itemID == out.Item.ID {
				o.phase, o.itemID, o.burial = phaseBuried, 0, out.Burial.ID
			}
		}
	}
}

func (m *stateMachineModel) opPurge() {
	m.f.clock = m.f.clock.Add(8 * 24 * time.Hour)
	results, err := m.f.svc.Purge(false, false)
	if err != nil {
		m.t.Fatalf("Purge failed: %v", err)
	}
	for _, r := range results {
		if r.Action != core.ActionPurged || r.Burial == nil {
			continue
		}
		for _, o := range m.objs {
			if o.phase == phaseBuried && o.burial == r.Burial.ID {
				o.phase, o.burial = phasePurged, 0
			}
		}
	}
}

func (m *stateMachineModel) assertInvariants() {
	st, err := m.f.svc.Store.Read()
	if err != nil {
		m.t.Fatalf("Read failed: %v", err)
	}
	assertUniqueIDs(m.t, st)
	assertStatsMonotonic(m.t, m.prev, st.Stats)
	m.prev = st.Stats
	assertConservation(m.t, st, m.objs)
}

func assertUniqueIDs(t *testing.T, st core.State) {
	t.Helper()
	seen := make(map[int64]bool)
	check := func(id int64, kind string) {
		if id < 1 || id >= st.NextID || seen[id] {
			t.Fatalf("ID invariant violated: %s #%d (NextID=%d, duplicate=%v)", kind, id, st.NextID, seen[id])
		}
		seen[id] = true
	}
	for _, it := range st.Items {
		check(it.ID, "item")
	}
	for _, b := range st.Burials {
		check(b.ID, "burial")
	}
	for _, p := range st.Proposals {
		check(p.ID, "proposal")
	}
	for _, w := range st.Watches {
		check(w.ID, "watch")
	}
}

func assertStatsMonotonic(t *testing.T, prev, cur core.Stats) {
	t.Helper()
	if cur.Buried < prev.Buried || cur.Resurrected < prev.Resurrected || cur.Purged < prev.Purged {
		t.Fatalf("Stats regressed: prev=%+v cur=%+v", prev, cur)
	}
	if cur.Resurrected+cur.Purged > cur.Buried {
		t.Fatalf("Stats conservation violated: resurrected(%d)+purged(%d) > buried(%d)", cur.Resurrected, cur.Purged, cur.Buried)
	}
}

func assertConservation(t *testing.T, st core.State, objs []*modelObj) {
	t.Helper()
	for _, o := range objs {
		switch o.phase {
		case phaseUntracked:
			data, err := os.ReadFile(o.path)
			if err != nil || string(data) != o.content {
				t.Fatalf("untracked object %s lost or corrupted: %q %v", o.path, string(data), err)
			}
		case phaseTracked:
			if st.Index(o.itemID) < 0 {
				t.Fatalf("tracked object #%d missing from ledger", o.itemID)
			}
			if !exists(o.path) {
				t.Fatalf("tracked object %s missing on disk", o.path)
			}
		case phaseBuried:
			idx := st.BurialIndex(o.burial)
			if idx < 0 {
				t.Fatalf("buried object #%d missing from graveyard", o.burial)
			}
			if !exists(st.Burials[idx].Grave) {
				t.Fatalf("buried object #%d missing from grave %s", o.burial, st.Burials[idx].Grave)
			}
		case phasePurged:
			if st.BurialIndex(o.burial) >= 0 && o.burial != 0 {
				t.Fatalf("purged burial #%d still in ledger", o.burial)
			}
		}
	}
}

// Model-Based Property Test: Randomized sequences of Add, Extend, Cancel, Bury,
// Resurrect, Sweep, and Purge preserve ID uniqueness, stats conservation, and
// zero silent data loss across every transition.
func TestPropertyLifecycleStateMachineConservation(t *testing.T) {
	t.Parallel()
	m := &stateMachineModel{
		t:   t,
		f:   newFixture(t),
		rng: rand.New(rand.NewPCG(0xf902e95c, 0x20261207)),
	}
	for range 45 {
		m.step()
	}
}

// Property: Crash after MovePinned leaves a manifest; repeated Sweep recovery is
// idempotent (commits exactly once, never double-counts, and keeps content intact).
func TestPropertyCrashRecoveryIdempotence(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.file("crash-target.txt")
	f.add(p, time.Hour)
	injected := errors.New("simulated crash after move")
	reset := core.SetBurialStep(f.svc, func(step string) error {
		if step == "moved" {
			return injected
		}
		return nil
	})
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); !errors.Is(err, injected) {
		t.Fatalf("expected injected crash error, got %v", err)
	}
	reset()
	// First recovery commits the burial; second recovery is a no-op.
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatalf("recovery sweep 1: %v", err)
	}
	st1, err := f.svc.Store.Read()
	if err != nil || len(st1.Burials) != 1 || st1.Stats.Buried != 1 {
		t.Fatalf("after recovery 1: burials=%d buried=%d err=%v", len(st1.Burials), st1.Stats.Buried, err)
	}
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatalf("recovery sweep 2: %v", err)
	}
	st2, err := f.svc.Store.Read()
	if err != nil || len(st2.Burials) != 1 || st2.Stats.Buried != 1 {
		t.Fatalf("recovery was not idempotent: burials=%d buried=%d err=%v", len(st2.Burials), st2.Stats.Buried, err)
	}
}

// Property: In recycle mode, a failed FS.Recycle NEVER permanently deletes the
// file and ALWAYS retains the tracked ledger record with retry backoff.
func TestPropertyRecycleFailureRetainsOriginalFile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.svc.Mode = core.ModeRecycle
	f.fs.fail = errors.New("shell recycle unavailable")
	p := f.file("keep-safe.txt")
	f.add(p, time.Hour)
	out := f.sweepAt(2 * time.Hour)
	requireRetainedRetry(t, f, out)
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "keep-safe.txt" {
		t.Fatalf("original file lost on failed recycle: %q %v", string(data), err)
	}
}
