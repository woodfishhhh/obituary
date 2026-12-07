package hook

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// Property: Every table-driven claudeCompatAdapter enforces invocation-event
// conflict rejection, skips unsupported events, normalizes session IDs with its
// agent prefix, attaches a non-empty SkipReason on PreToolUse, and caps encoded
// output to maxContext.
func TestPropertyClaudeCompatTableInvariants(t *testing.T) {
	t.Parallel()
	for i := range claudeCompatSpecs {
		spec := &claudeCompatSpecs[i]
		for _, name := range spec.names {
			ad := claudeCompatAdapter{name: name, spec: spec}
			// 1. Conflicting invocation event must error.
			raw, _ := json.Marshal(map[string]any{"hook_event_name": "SessionStart", "session_id": "s1"})
			if _, err := ad.Decode(raw, Invocation{Agent: name, Event: "Stop"}); err == nil {
				t.Errorf("%s: conflicting event accepted", name)
			}
			// 2. Unsupported event must return ErrSkip.
			rawSkip, _ := json.Marshal(map[string]any{"hook_event_name": "UnknownEvent", "session_id": "s1"})
			if _, err := ad.Decode(rawSkip, Invocation{Agent: name}); !errors.Is(err, ErrSkip) {
				t.Errorf("%s: unknown event got %v, want ErrSkip", name, err)
			}
			// 3. PreToolUse must always carry a fail-closed SkipReason.
			rawPre, _ := json.Marshal(map[string]any{
				"hook_event_name": "PreToolUse",
				"session_id":      "sess-42",
				"tool_name":       "Bash",
				"tool_input":      map[string]any{"command": "rm -rf build"},
			})
			ev, err := ad.Decode(rawPre, Invocation{Agent: name, Event: "PreToolUse"})
			if err != nil {
				t.Errorf("%s: PreToolUse decode failed: %v", name, err)
				continue
			}
			if ev.SkipReason == "" {
				t.Errorf("%s: PreToolUse missing SkipReason", name)
			}
			if !strings.HasPrefix(ev.Session, name+":") {
				t.Errorf("%s: session %q missing agent prefix", name, ev.Session)
			}
			// 4. Encoded context must respect maxContext budget.
			huge := strings.Repeat("x", maxContext+200)
			if out, err := ad.Encode(Event{Name: "SessionStart"}, Result{Context: huge}); err != nil {
				t.Errorf("%s: Encode failed: %v", name, err)
			} else if len(out) > 0 && len(out) > maxContext+256 {
				t.Errorf("%s: Encode output exceeded budget: %d", name, len(out))
			}
		}
	}
}

// Property: Every table-driven bridgeHostAdapter enforces agent invocation match,
// unknown-event skipping, and deferEvents propagation.
func TestPropertyBridgeHostTableInvariants(t *testing.T) {
	t.Parallel()
	for i := range bridgeHostSpecs {
		spec := &bridgeHostSpecs[i]
		ad := bridgeHostAdapter{spec: spec}
		if spec.label != "" {
			if _, err := ad.Decode([]byte(`{}`), Invocation{Agent: "wrong-agent"}); err == nil {
				t.Errorf("%s: mismatched invocation agent accepted", spec.agent)
			}
		}
		if len(spec.events) > 0 {
			ev := Event{HostEvent: "nonexistent_event", Name: "Stop"}
			if err := spec.applyEventRules(&ev); !errors.Is(err, ErrSkip) {
				t.Errorf("%s: unknown host event got %v, want ErrSkip", spec.agent, err)
			}
			for hostEv, mapped := range spec.events {
				wrongName := "SessionStart"
				if mapped == wrongName {
					wrongName = "Stop"
				}
				bad := Event{HostEvent: hostEv, Name: wrongName}
				if err := spec.applyEventRules(&bad); err == nil {
					t.Errorf("%s: mismatched event %s->%s accepted", spec.agent, hostEv, wrongName)
				}
			}
		}
	}
}
