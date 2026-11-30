package ledger

import (
	"encoding/json"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

// ExternalIntent records a durable in-flight external-resource action for any
// non-Docker extres provider so interrupted stops, starts and removals recover
// safely without holding store.lock during external calls.
type ExternalIntent struct {
	Token        string        `json:"token"`
	Kind         string        `json:"kind"`
	Operation    string        `json:"operation"`
	Reason       string        `json:"reason,omitempty"`
	At           time.Time     `json:"at"`
	Item         *Item         `json:"item,omitempty"`
	Burial       *Burial       `json:"burial,omitempty"`
	Phase        string        `json:"phase,omitempty"`
	WasRunning   *bool         `json:"wasRunning,omitempty"`
	StoppedByUs  bool          `json:"stoppedByUs,omitempty"`
	StopTimeout  *int          `json:"stopTimeout,omitempty"`
	StopWait     time.Duration `json:"stopWait,omitempty"`
	Diagnostic   string        `json:"diagnostic,omitempty"`
	RunningSince *time.Time    `json:"runningSince,omitempty"`
	RemovalIDs   []string      `json:"removalIds,omitempty"`
}

// ValidExternalCredential checks the provider-agnostic structural invariants of
// a persisted non-Docker external credential without importing any provider.
func ValidExternalCredential(kind string, cred extres.Credential) bool {
	return kind != "" && kind != KindContainer && kind != KindDockerVolume &&
		cred.Kind == kind && cred.Key != "" && cred.Display != "" &&
		len(cred.Payload) > 0 && json.Valid(cred.Payload)
}

func ExternalIntentCredential(p ExternalIntent) *extres.Credential {
	if p.Item != nil {
		return p.Item.External
	}
	if p.Burial != nil {
		return p.Burial.External
	}
	return nil
}

func ExternalIntentID(p ExternalIntent) int64 {
	if p.Item != nil {
		return p.Item.ID
	}
	if p.Burial != nil {
		return p.Burial.ID
	}
	return 0
}

func FindExternalIntent(st *State, id int64) *ExternalIntent {
	for i := range st.ExternalIntents {
		if ExternalIntentID(st.ExternalIntents[i]) == id {
			return &st.ExternalIntents[i]
		}
	}
	return nil
}

func validateExternalIntents(st State) error {
	seen := map[int64]bool{}
	for _, p := range st.ExternalIntents {
		if err := validateExternalIntent(p, seen); err != nil {
			return err
		}
	}
	return nil
}

func validateExternalIntent(p ExternalIntent, seen map[int64]bool) error {
	id := ExternalIntentID(p)
	cred := ExternalIntentCredential(p)
	if p.Token == "" || p.At.IsZero() || id <= 0 || seen[id] || cred == nil || !ValidExternalCredential(p.Kind, *cred) {
		return extres.ErrIdentity
	}
	seen[id] = true
	if !validIntentPhase(p.Phase) || !validIntentReason(p.Reason) {
		return extres.ErrIdentity
	}
	if p.StoppedByUs && (p.WasRunning == nil || !*p.WasRunning) {
		return extres.ErrIdentity
	}
	return validateExternalIntentOperation(p)
}

func validIntentPhase(phase string) bool {
	switch phase {
	case "", "prepared", "sent", "confirmed":
		return true
	}
	return false
}

func validIntentReason(reason string) bool {
	switch reason {
	case "", ReasonExpired, ReasonBury:
		return true
	}
	return false
}

func validateExternalIntentOperation(p ExternalIntent) error {
	switch p.Operation {
	case "stop", "resume":
		if p.Item == nil || p.Burial != nil || p.Item.Kind != p.Kind {
			return extres.ErrIdentity
		}
	case "start", "rm":
		if p.Burial == nil || p.Item != nil || p.Burial.Kind != p.Kind {
			return extres.ErrIdentity
		}
	default:
		return extres.ErrIdentity
	}
	return nil
}
