package containercli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

var terminalEscape = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// ErrorSummary cleans stderr from an exec.ExitError into a single bounded line.
func ErrorSummary(err error) string {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return ""
	}
	text := terminalEscape.ReplaceAllString(string(exit.Stderr), "")
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) > 512 {
		runes = append(runes[:512], []rune("…")...)
	}
	if len(runes) == 0 {
		return ""
	}
	return ": " + string(runes)
}

// DiagnosticHints holds per-runtime actionable messages for Diagnostic.
type DiagnosticHints struct {
	Default    string
	NotFound   string
	Timeout    string
	Permission string
}

// Diagnostic formats a bounded runtime error with an actionable hint.
func Diagnostic(err error, hints DiagnosticHints) string {
	hint := hints.Default
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		hint = hints.NotFound
	case errors.Is(err, context.DeadlineExceeded):
		hint = hints.Timeout
	case strings.Contains(text, "permission"), strings.Contains(text, "access is denied"), strings.Contains(text, "access denied"):
		hint = hints.Permission
	}
	return err.Error() + "; " + hint
}

// Reclaimed compares engine-reported StartedAt timestamps, never local clocks.
func Reclaimed(running bool, currentStartedAt, stoppedStartedAt, runtimeName string) (bool, error) {
	if running {
		return true, nil
	}
	if stoppedStartedAt == "" {
		return currentStartedAt != "", nil
	}
	if currentStartedAt == "" {
		return false, fmt.Errorf("cannot verify %s container start time at burial; container kept; use obit resurrect to reclaim it", runtimeName)
	}
	return currentStartedAt != stoppedStartedAt, nil
}

// StopWait bounds how long a container stop call may run before timeout recovery.
func StopWait(osType string, stopTimeout *int, baseTimeout time.Duration) time.Duration {
	seconds := 10
	if osType != "" && !strings.EqualFold(osType, "linux") {
		seconds = 30
	}
	if stopTimeout != nil {
		seconds = *stopTimeout
	}
	if seconds < 0 {
		return 24 * time.Hour
	}
	maxSeconds := int64((time.Duration(1<<63-1) - baseTimeout) / time.Second)
	if int64(seconds) > maxSeconds {
		return time.Duration(1<<63 - 1)
	}
	return time.Duration(seconds)*time.Second + baseTimeout
}

// CheckRemoval detects collateral disappearance across pre- and post-rm inventories.
func CheckRemoval(before, after []string, target string, errAmbiguous error) error {
	present := make(map[string]bool, len(after))
	for _, id := range after {
		present[id] = true
	}
	for _, id := range before {
		if id != target && !present[id] {
			return fmt.Errorf("%w: another container disappeared during rm: %s", errAmbiguous, id)
		}
	}
	return nil
}

// EncodeCredential marshals an identity payload into an extres.Credential.
func EncodeCredential(kind, key, display string, id any) extres.Credential {
	payload, _ := json.Marshal(id)
	return extres.Credential{Kind: kind, Key: key, Display: display, Payload: payload}
}

// DecodeCredential validates kind/payload and unmarshals cred into T.
func DecodeCredential[T any](cred extres.Credential, kind string, errIdentity error) (T, error) {
	var id T
	if cred.Kind != "" && cred.Kind != kind || len(cred.Payload) == 0 {
		return id, errIdentity
	}
	if err := json.Unmarshal(cred.Payload, &id); err != nil {
		return id, fmt.Errorf("%w: %w", errIdentity, err)
	}
	return id, nil
}

// ClassifyError maps runtime errors into extres.Observation verdicts.
func ClassifyError(err, errNotFound, errIdentity error) (extres.Observation, error) {
	if errors.Is(err, errNotFound) {
		return extres.Observation{Verdict: extres.VerdictNotFound, Detail: err.Error()}, nil
	}
	if errors.Is(err, errIdentity) {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: err.Error()}, err
	}
	return extres.Observation{Verdict: extres.VerdictUnavailable, Detail: err.Error()}, err
}

// EmitStopEvidence marshals extres.StopEvidence and invokes hooks.BeforeSend.
func EmitStopEvidence(startedAt string, running bool, stopTimeout *int, stopWait time.Duration, updated extres.Credential, beforeSend func(string, json.RawMessage) error) error {
	raw, err := json.Marshal(extres.StopEvidence{
		StartedAt:   startedAt,
		Running:     running,
		StopTimeout: stopTimeout,
		StopWait:    stopWait,
		Updated:     &updated,
	})
	if err != nil {
		return err
	}
	return beforeSend("stop", raw)
}

// RemovalBeforeSend wraps hooks.BeforeSend("rm", ...) for container removal.
func RemovalBeforeSend(hooks extres.MutateHooks) func([]string) error {
	if hooks.BeforeSend == nil {
		return nil
	}
	return func(ids []string) error {
		raw, err := json.Marshal(extres.RemovalEvidence{IDs: ids})
		if err != nil {
			return err
		}
		return hooks.BeforeSend("rm", raw)
	}
}

// WithinSessionWindow reports whether created falls inside window.
func WithinSessionWindow(created time.Time, window extres.SessionWindow, requireNonZero bool) bool {
	if requireNonZero && created.IsZero() {
		return false
	}
	if !window.Started.IsZero() && created.Before(window.Started) {
		return false
	}
	if !window.Ended.IsZero() && created.After(window.Ended) {
		return false
	}
	return true
}

// AttributeComposeOrBinds resolves project ownership from compose labels or bind mounts.
func AttributeComposeOrBinds(labels map[string]string, labelKeys []string, binds []string, resolvePath func(string) (string, error), findProject func(string) (string, bool, error)) (string, string, error) {
	for _, key := range labelKeys {
		if dir := labels[key]; dir != "" {
			if !filepath.IsAbs(dir) {
				return "", "", nil
			}
			if resolvePath != nil {
				root, err := resolvePath(dir)
				return root, "compose working_dir", err
			}
			return filepath.Clean(dir), "compose working_dir", nil
		}
	}
	return AttributeBinds(binds, findProject)
}

// AttributeBinds attributes a container to a single project via bind mounts.
func AttributeBinds(binds []string, findProject func(string) (string, bool, error)) (string, string, error) {
	if findProject == nil {
		return "", "", nil
	}
	var root string
	for _, bind := range binds {
		if !filepath.IsAbs(bind) {
			continue
		}
		foundRoot, found, err := findProject(bind)
		if err != nil || !found {
			if err != nil {
				return "", "", err
			}
			continue
		}
		if root != "" && !strings.EqualFold(filepath.Clean(root), filepath.Clean(foundRoot)) {
			return "", "", nil
		}
		root = foundRoot
	}
	if root == "" {
		return "", "", nil
	}
	return root, "bind mount in project", nil
}

// TargetDiagSpec configures DiagnoseTargets for a container runtime provider.
type TargetDiagSpec struct {
	Kind        string
	Code        string
	MissingSum  string
	MissingFmt  string
	OKSummary   string
	OKDetail    string
	HasValidTgt func(extres.Credential) bool
}

// DiagnoseTargets checks whether every record of spec.Kind has a valid pinned target.
func DiagnoseTargets(records []extres.ResourceRecord, spec TargetDiagSpec) (extres.DoctorCheck, bool) {
	total, unpinned := 0, 0
	for _, rec := range records {
		if rec.Kind != spec.Kind {
			continue
		}
		total++
		if !spec.HasValidTgt(rec.Credential) {
			unpinned++
		}
	}
	if total == 0 {
		return extres.DoctorCheck{}, false
	}
	if unpinned > 0 {
		return extres.DoctorCheck{
			Code: spec.Code, Status: "WARN", Summary: spec.MissingSum,
			Detail: fmt.Sprintf(spec.MissingFmt, unpinned),
			Data:   map[string]string{"count": strconv.Itoa(unpinned)},
		}, true
	}
	return extres.DoctorCheck{Code: spec.Code, Status: "PASS", Summary: spec.OKSummary, Detail: spec.OKDetail}, true
}

// DiagnoseEngine runs an availability probe and returns the standard DoctorCheck.
func DiagnoseEngine(err error, code, unavailSum, unavailPrefix, availSum, availDetail string, diag func(error) string) extres.DoctorCheck {
	if err != nil {
		d := diag(err)
		return extres.DoctorCheck{
			Code: code, Status: "INFO", Summary: unavailSum,
			Detail: unavailPrefix + d,
			Data:   map[string]string{"diagnostic": d},
		}
	}
	return extres.DoctorCheck{Code: code, Status: "PASS", Summary: availSum, Detail: availDetail}
}
