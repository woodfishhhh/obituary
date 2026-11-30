// Package extres defines the external-resource provider contract used by
// Obituary's lifecycle engine. It depends only on the Go standard library so
// resource adapters and core packages share one acyclic vocabulary.
package extres

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// Canonical provider errors shared across extres adapters and lifecycle so
// core orchestration stays decoupled from provider-specific packages.
var (
	// ErrNotFound reports that the pinned engine confirmed the resource is gone.
	ErrNotFound = errors.New("external resource not found")
	// ErrIdentity reports that a saved or observed resource identity is invalid or changed.
	ErrIdentity = errors.New("external resource identity changed or is invalid")
	// ErrUnavailable reports that the external engine or CLI could not be reached.
	ErrUnavailable = errors.New("external resource unavailable")
	// ErrNotSent proves that a destructive external subprocess never started.
	ErrNotSent = errors.New("external action was not sent")
	// ErrAmbiguousAction reports that an external command may have affected another resource.
	ErrAmbiguousAction = errors.New("external action may have affected another resource; verify before retrying")
	// ErrReclaimed reports that a buried resource was restarted or taken over outside Obituary.
	ErrReclaimed = errors.New("external resource was restarted since burial; kept")
	// ErrUnsupported reports that a resource is outside the provider's safety admission boundary.
	ErrUnsupported = errors.New("external resource operation unsupported")
)

// Verdict classifies a live verification check of a pinned external resource.
type Verdict uint8

const (
	// VerdictPresent means the pinned object exists with matching identity.
	VerdictPresent Verdict = iota
	// VerdictNotFound means the pinned origin definitively reported the object absent.
	VerdictNotFound
	// VerdictIdentity means the object's immutable identity changed or is invalid.
	VerdictIdentity
	// VerdictReclaimed means the object was restarted or taken over outside Obituary.
	VerdictReclaimed
	// VerdictBusy means the object is actively referenced and cannot be safely buried.
	VerdictBusy
	// VerdictUnavailable means the external engine could not be reached or verified.
	VerdictUnavailable
)

// String returns the canonical lowercase label for a verdict.
func (v Verdict) String() string {
	switch v {
	case VerdictPresent:
		return "present"
	case VerdictNotFound:
		return "not-found"
	case VerdictIdentity:
		return "identity"
	case VerdictReclaimed:
		return "reclaimed"
	case VerdictBusy:
		return "busy"
	case VerdictUnavailable:
		return "unavailable"
	default:
		return "unknown"
	}
}

// Credential is the immutable, serializable identity of an external resource.
type Credential struct {
	Kind    string          `json:"kind"`
	Key     string          `json:"key"`
	Display string          `json:"display"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Observation describes the live state of a saved external resource.
type Observation struct {
	Verdict Verdict
	Active  bool
	Detail  string
	Updated *Credential
}

// GraveArtifact describes local recovery material produced when burying an
// external resource (for example a verified Docker volume archive).
type GraveArtifact struct {
	Path         string          `json:"path,omitempty"`
	Digest       string          `json:"digest,omitempty"`
	Size         int64           `json:"size,omitempty"`
	HolderID     string          `json:"holderId,omitempty"`
	EventStarted string          `json:"eventStarted,omitempty"`
	Metadata     json.RawMessage `json:"metadata,omitempty"`
}

// StopEvidence is passed to MutateHooks.BeforeSend("stop", ...) immediately
// before stopping a live resource so lifecycle can persist recovery state.
type StopEvidence struct {
	StartedAt   string        `json:"startedAt,omitempty"`
	Running     bool          `json:"running"`
	StopTimeout *int          `json:"stopTimeout,omitempty"`
	StopWait    time.Duration `json:"stopWait,omitempty"`
	Updated     *Credential   `json:"updated,omitempty"`
}

// RemovalEvidence is passed to MutateHooks.BeforeSend("rm", ...) immediately
// before removing a buried resource so lifecycle can persist pre-removal IDs.
type RemovalEvidence struct {
	IDs []string `json:"ids"`
}

// MutateHooks bridges external provider mutations with lifecycle's durable
// intents and local grave storage without coupling providers to store locks.
type MutateHooks struct {
	BeforeSend      func(phase string, evidence json.RawMessage) error
	PrepareGraveDir func() (dir string, cleanup func(), err error)
	OpenGrave       func() (io.ReadSeekCloser, error)
}

// Provider is the minimal external resource lifecycle contract.
type Provider interface {
	Kind() string
	// Validate checks that cred is structurally valid for this provider.
	// Lifecycle invokes Validate inside a store.lock transaction, so
	// implementations MUST perform pure in-memory checks only and MUST NOT
	// contact external engines or perform blocking I/O.
	Validate(cred Credential) error
	Inspect(ctx context.Context, ref string) (Credential, error)
	Verify(ctx context.Context, saved Credential) (Observation, error)
	Bury(ctx context.Context, saved Credential, hooks MutateHooks) (GraveArtifact, error)
	Resurrect(ctx context.Context, saved Credential, grave GraveArtifact, hooks MutateHooks) error
	Purge(ctx context.Context, saved Credential, grave GraveArtifact, hooks MutateHooks) error
}

// RetentionPolicy is an optional provider capability declaring burial retention
// and recycle-mode rules for a resource kind.
type RetentionPolicy interface {
	RequireElapsedRetention() bool
	ExcludeFromRecycleMode() bool
}

// IdentityMatcher is an optional provider capability for comparing immutable
// resource identities across credentials whose mutable runtime fields differ.
type IdentityMatcher interface {
	SameIdentity(a, b Credential) bool
}

// RemovalVerifier is an optional provider capability for verifying after a
// removal or crash recovery that no unrelated resources disappeared.
type RemovalVerifier interface {
	CheckRemoval(ctx context.Context, saved Credential, beforeIDs []string) error
}

// AvailabilityScoper is an optional provider capability that returns a cache
// key scoping Doctor.Available probes (for example by pinned engine target).
type AvailabilityScoper interface {
	AvailabilityScope(cred Credential) string
}

type credentialContextKey struct{}

// WithCredential attaches cred to ctx so Doctor.Available can probe the target
// pinned by that credential without coupling callers to provider types.
func WithCredential(ctx context.Context, cred Credential) context.Context {
	return context.WithValue(ctx, credentialContextKey{}, cred)
}

// CredentialFromContext retrieves the credential attached by WithCredential.
func CredentialFromContext(ctx context.Context) (Credential, bool) {
	if ctx == nil {
		return Credential{}, false
	}
	cred, ok := ctx.Value(credentialContextKey{}).(Credential)
	return cred, ok
}

// ResourceRecord is a read-only snapshot of one persisted external-resource
// reference passed to Doctor.Diagnose without coupling providers to ledger.
type ResourceRecord struct {
	Scope      string
	ID         int64
	Kind       string
	Grave      string
	Credential Credential
}

// DiagnoseRequest scopes a provider health or recovery check.
type DiagnoseRequest struct {
	Home       string
	HomeError  string
	StoreError string
	VolumeDir  string
	Now        time.Time
	Records    []ResourceRecord
}

// DoctorCheck is one diagnostic finding returned by a Doctor provider.
type DoctorCheck struct {
	Code    string
	Status  string
	Summary string
	Detail  string
	Data    map[string]string
}

// Doctor is an optional provider capability for availability and diagnostics.
type Doctor interface {
	Available(ctx context.Context) (blockedCode string, err error)
	Diagnose(ctx context.Context, req DiagnoseRequest) []DoctorCheck
}

// SessionWindow bounds automatic external-resource discovery for one session.
type SessionWindow struct {
	Project     string
	Session     string
	Started     time.Time
	Ended       time.Time
	ResolvePath func(path string) (string, error)
	FindProject func(path string) (root string, found bool, err error)
}

// Candidate is an external resource proposed for lifespan registration.
type Candidate struct {
	Credential Credential
	Project    string
	Reason     string
	Lifespan   string
	CreatedAt  time.Time
}

// Discoverer is an optional provider capability for session-scoped discovery.
type Discoverer interface {
	Discover(ctx context.Context, window SessionWindow) ([]Candidate, error)
}
