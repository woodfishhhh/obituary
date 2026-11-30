package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

func sampleExternalCred() *extres.Credential {
	return &extres.Credential{
		Kind:    "podman-container",
		Key:     "podman:local:///iso/local|h|rootless=true|/iso/" + strings.Repeat("a", 64),
		Display: "podman:web (aaaaaaaaaaaa)",
		Payload: json.RawMessage(`{"id":"` + strings.Repeat("a", 64) + `"}`),
	}
}

func TestExternalCredentialsAndIntentsRoundTripWithoutBumpingVersion(t *testing.T) {
	store := Store{Home: t.TempDir()}
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	cred := sampleExternalCred()
	item := Item{
		Kind:      cred.Kind,
		External:  cred,
		ID:        1,
		Rev:       1,
		Path:      cred.Display,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Hour),
	}
	if err := store.UpdateHot(func(st *State) error {
		st.Items = append(st.Items, item)
		st.NextID = 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	active, err := store.ReadActive()
	if err != nil || active.Version != stateVersion || len(active.Items) != 1 || active.Items[0].External == nil || active.Items[0].External.Key != cred.Key {
		t.Fatalf("ReadActive lost external item: %+v err=%v", active, err)
	}
	// ExternalIntents cannot be mutated inside UpdateHot.
	err = store.UpdateHot(func(st *State) error {
		st.ExternalIntents = []ExternalIntent{{Token: "tok", Kind: cred.Kind, Operation: "stop", At: now, Item: &item}}
		return nil
	})
	if err == nil {
		t.Fatal("UpdateHot allowed ExternalIntents mutation")
	}
	// Persist via UpdateGraveyard and check PendingAuditCount and NextDue.
	if err := store.UpdateGraveyard(func(st *State) error {
		st.ExternalIntents = []ExternalIntent{{Token: "tok", Kind: cred.Kind, Operation: "stop", Phase: "sent", At: now.Add(-time.Minute), Item: &item}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	snap, err := store.ReadSnapshot()
	if err != nil || len(snap.ExternalIntents) != 1 || PendingAuditCount(&snap) != 2 {
		t.Fatalf("unexpected intent snapshot=%+v pending=%d err=%v", snap, PendingAuditCount(&snap), err)
	}
	due, ok := snap.NextDue()
	if !ok || !due.Equal(now.Add(-time.Minute)) {
		t.Fatalf("NextDue did not include ExternalIntent: due=%v ok=%v", due, ok)
	}

	// Move to burial and verify ReadSummary falls back cleanly.
	if err := store.UpdateGraveyard(func(st *State) error {
		st.Items = nil
		st.ExternalIntents = nil
		st.Burials = []Burial{{Kind: cred.Kind, External: cred, ID: 1, Path: cred.Display, BuriedAt: now, PurgeAt: now.Add(24 * time.Hour), Reason: ReasonExpired}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	full, summary, err := store.ReadSummary()
	if err != nil || summary.Count != 1 || len(full.Burials) != 1 || full.Burials[0].External == nil || full.Burials[0].External.Key != cred.Key {
		t.Fatalf("ReadSummary lost external burial: full=%+v summary=%+v err=%v", full, summary, err)
	}
}

func TestExternalObjectValidationRejectsMalformedState(t *testing.T) {
	store := Store{Home: t.TempDir()}
	bad := State{
		Version: stateVersion,
		NextID:  2,
		Items:   []Item{{ID: 1, Kind: "podman-container", Path: "podman:bad"}}, // missing External credential
	}
	data, err := json.Marshal(bad)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Home, "store.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadSnapshot(); err == nil {
		t.Fatal("store accepted external kind without External credential")
	}
}
