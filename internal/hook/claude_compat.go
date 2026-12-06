package hook

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

type claudeCompatSpec struct {
	names           []string
	events          []string
	promptAsContext bool
	deferContext    bool
	deferSession    bool
	shellTools      []string // empty = always read tool_input.command on PreToolUse
	skipReason      string
	errMissingSess  string
	conflictErr     string
	writeTools      []string // empty = skip PostToolUse
	writeDeferCtx   bool
	encodeContext   bool
	encodePost      bool
	encodePrompt    bool
	capReason       bool
	hostEventName   bool
	capabilities    func(name string) Capabilities
}

type claudeCompatAdapter struct {
	name string
	spec *claudeCompatSpec
}

func (a claudeCompatAdapter) Decode(raw []byte, invocation Invocation) (Event, error) {
	var in claudeInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Event{}, err
	}
	if invocation.Event != "" && invocation.Event != in.Event {
		return Event{}, fmt.Errorf("%s", formatAgentMsg(a.spec.conflictErr, a.name))
	}
	ev := Event{Name: in.Event, HostEvent: in.Event, Tool: in.ToolName, Cwd: in.Cwd, Source: in.Source}
	if in.Event == "UserPromptSubmit" && a.spec.promptAsContext {
		ev.Name = "Context"
	} else if !slices.Contains(a.spec.events, in.Event) {
		return Event{}, ErrSkip
	}
	if in.SessionID != "" {
		ev.Session = lifecycle.NormalizeSession(a.name + ":" + in.SessionID)
	}
	if in.Event == "PreToolUse" {
		if len(a.spec.shellTools) == 0 || slices.Contains(a.spec.shellTools, in.ToolName) {
			ev.Command = firstString(in.ToolInput, "command")
		}
		ev.SkipReason = formatAgentMsg(a.spec.skipReason, a.name)
		return ev, nil
	}
	return a.decodePostOrLifecycle(ev, in)
}

func formatAgentMsg(tmpl, name string) string {
	if strings.Contains(tmpl, "%s") {
		return fmt.Sprintf(tmpl, name)
	}
	return tmpl
}

func (a claudeCompatAdapter) decodePostOrLifecycle(ev Event, in claudeInput) (Event, error) {
	if ev.Session == "" {
		if a.spec.errMissingSess != "" {
			return Event{}, fmt.Errorf("%s", a.spec.errMissingSess)
		}
		return Event{}, ErrSkip
	}
	native, ok := NativePath(in.Cwd)
	if !ok || !filepath.IsAbs(native) {
		return Event{}, ErrSkip
	}
	ev.Cwd = native
	if in.Event == "PostToolUse" {
		if len(a.spec.writeTools) == 0 {
			return ev, ErrSkip
		}
		return a.decodeWrite(ev, in)
	}
	if ev.Name == "Context" && a.spec.deferContext || in.Event == "SessionStart" && a.spec.deferSession {
		ev.DeferContext = true
	}
	return ev, nil
}

func (a claudeCompatAdapter) decodeWrite(ev Event, in claudeInput) (Event, error) {
	if !slices.Contains(a.spec.writeTools, in.ToolName) {
		return Event{}, ErrSkip
	}
	path, ok := NativePath(firstString(in.ToolInput, "file_path"))
	if !ok || !filepath.IsAbs(path) {
		return Event{}, ErrSkip
	}
	path, err := pathutil.Abs(path)
	if err != nil {
		return Event{}, ErrSkip
	}
	ev.Paths = []string{path}
	ev.DeferContext = a.spec.writeDeferCtx
	return ev, nil
}

func encodeClaudeCompat(ev Event, result Result, capReason, hostEventName, allowCtx, allowPost, allowPrompt bool) ([]byte, error) {
	var out claudeOutput
	out.HookSpecificOutput.HookEventName = ev.Name
	if hostEventName && ev.HostEvent != "" {
		out.HookSpecificOutput.HookEventName = ev.HostEvent
	}
	switch ev.Name {
	case "PreToolUse":
		if !result.Deny {
			return nil, nil
		}
		out.HookSpecificOutput.PermissionDecision = "deny"
		reason := result.Reason
		if capReason {
			reason = capContext(reason)
		}
		out.HookSpecificOutput.PermissionDecisionReason = reason
	case "SessionStart":
		if !allowCtx || result.Context == "" || ev.DeferContext {
			return nil, nil
		}
		out.HookSpecificOutput.AdditionalContext = capContext(result.Context)
	case "PostToolUse":
		if !allowPost || result.Context == "" || ev.DeferContext {
			return nil, nil
		}
		out.HookSpecificOutput.AdditionalContext = capContext(result.Context)
	case "Context":
		if !allowPrompt || result.Context == "" || ev.DeferContext {
			return nil, nil
		}
		if ev.HostEvent != "" {
			out.HookSpecificOutput.HookEventName = ev.HostEvent
		}
		out.HookSpecificOutput.AdditionalContext = capContext(result.Context)
	default:
		return nil, nil
	}
	return EncodeJSON(out)
}

func (a claudeCompatAdapter) Encode(ev Event, result Result) ([]byte, error) {
	return encodeClaudeCompat(ev, result, a.spec.capReason, a.spec.hostEventName, a.spec.encodeContext, a.spec.encodePost, a.spec.encodePrompt)
}

func (claudeCompatAdapter) Fallback(Event) []byte { return nil }

func qoderCapabilities() Capabilities {
	return Capabilities{
		DeleteGuard:      Support{Level: Limited, Detail: "Claude JSON deny is documented; Bash/run_in_terminal do not attest shell/backend, so no guard is installed"},
		WriteObservation: Support{Level: Limited, Detail: "Documented successful PostToolUse with file_path for Write/Edit/create_file/search_replace/edit_file; local Windows paths only"},
		SessionStart:     Support{Level: Limited, Detail: "CLI and current 12-event IDE reference; older IDE versions may not emit SessionStart"},
		Stop:             Support{Level: Supported, Detail: "Silent turn finish"},
		SessionEnd:       Support{Level: Limited, Detail: "CLI/current IDE event; best effort on host termination"},
		Context:          Support{Level: Limited, Detail: "Post feedback is deferred to SessionStart/UserPromptSubmit"},
		MCP:              Support{Level: Limited, Detail: "CLI user settings.json and project .mcp.json; IDE/plugin MCP location requires its settings UI"},
		Skill:            Support{Detail: "Skill installation is not implemented for this agent"},
	}
}

var claudeCompatSpecs = []claudeCompatSpec{
	{
		names: []string{"trae", "trae-cn"}, events: []string{"PreToolUse", "PostToolUse", "SessionStart", "Stop"},
		shellTools: []string{"RunCommand"}, skipReason: "trae: tool execution shell is not confirmed",
		errMissingSess: "trae payload lacks a stable session id", conflictErr: "trae event conflicts with invocation",
		encodeContext: true, encodePost: true, capReason: true,
		capabilities: func(string) Capabilities {
			return Capabilities{
				DeleteGuard:      Support{Detail: "RunCommand payload does not identify the execution shell; passed through"},
				WriteObservation: Support{Detail: "Write/Edit success and path schema not documented; PostToolUse skipped"},
				SessionStart:     Support{Level: Supported}, Stop: Support{Level: Supported},
				SessionEnd: Support{Detail: "No documented SessionEnd event"},
				Context:    Support{Level: Limited, Detail: "SessionStart only; write observation is unavailable"},
				MCP:        Support{Level: Limited, Detail: "Project .trae/mcp.json requires project MCP enabled; global configuration requires the settings UI"},
				Skill:      Support{Detail: "Skill installation is not implemented for this agent"},
			}
		},
	},
	{
		names: []string{"droid"}, events: []string{"PreToolUse", "SessionStart", "Stop", "SessionEnd"},
		skipReason: "droid: Execute does not identify the actual shell/backend", conflictErr: "droid: conflicting event names",
		encodeContext: true, encodePost: true, hostEventName: true,
		capabilities: func(string) Capabilities {
			return Capabilities{
				DeleteGuard:      Support{Detail: "Execute does not identify the actual shell/backend; no pre hook should be installed"},
				WriteObservation: Support{Detail: "Official tool_response success shapes for Create/Edit/ApplyPatch are not fixed; PostToolUse skipped"},
				SessionStart:     Support{Level: Supported}, Stop: Support{Level: Supported}, SessionEnd: Support{Level: Supported},
				Context: Support{Level: Limited, Detail: "SessionStart only; PostToolUse skipped"},
				MCP:     Support{Detail: "Installation is a separate phase"}, Skill: Support{Detail: "Installation is a separate phase"},
			}
		},
	},
	{
		names: []string{"kimi"}, events: []string{"PreToolUse", "PostToolUse", "SessionStart", "Stop", "SessionEnd"},
		shellTools: []string{"Shell"}, skipReason: "kimi: tool runtime locality is not confirmed",
		errMissingSess: "kimi payload lacks a stable session id", conflictErr: "kimi event conflicts with invocation",
		deferSession: true, capReason: true,
		capabilities: func(string) Capabilities {
			return Capabilities{
				DeleteGuard:      Support{Detail: "Beta hook payload does not attest the kaos tool runtime locality"},
				WriteObservation: Support{Detail: "kimi-cli 9ab1286b PostToolUse includes ToolError and discards hook output"},
				SessionStart:     Support{Level: Limited, Detail: "Beta event takes a local snapshot without acknowledging notices"},
				Stop:             Support{Level: Limited, Detail: "Beta hook; silent background finish using the session snapshot when available"},
				SessionEnd:       Support{Level: Limited, Detail: "Beta hook schema; silent final finish"},
				Context:          Support{Detail: "Context output is disabled; notices remain unacknowledged"},
				MCP:              Support{Level: Limited, Detail: "kimi-cli ~/.kimi/mcp.json; project configs require an explicit launch flag"},
				Skill:            Support{Level: Limited, Detail: "kimi-cli ~/.kimi/skills, independent of KIMI_SHARE_DIR"},
			}
		},
	},
	{
		names: []string{"qoder", "qoder-cn"}, events: []string{"PreToolUse", "PostToolUse", "Stop", "SessionStart", "SessionEnd"},
		promptAsContext: true, shellTools: []string{"Bash", "run_in_terminal"},
		skipReason: "%s: execution shell and local backend are not confirmed", conflictErr: "%s event conflicts with invocation",
		writeTools: []string{"Write", "Edit", "create_file", "search_replace", "edit_file"}, writeDeferCtx: true,
		encodeContext: true, encodePrompt: true, capReason: true,
		capabilities: func(string) Capabilities { return qoderCapabilities() },
	},
	{
		names: []string{"lingma"}, events: []string{"PreToolUse", "PostToolUse", "Stop"},
		promptAsContext: true, deferContext: true, shellTools: []string{"Bash", "run_in_terminal"},
		skipReason: "%s: execution shell and local backend are not confirmed", conflictErr: "%s event conflicts with invocation",
		writeTools: []string{"Write", "Edit", "create_file", "search_replace"}, writeDeferCtx: true,
		capReason: true,
		capabilities: func(string) Capabilities {
			caps := qoderCapabilities()
			caps.SessionStart = Support{Detail: "No SessionStart in the documented five-event Lingma IDE protocol"}
			caps.SessionEnd = Support{Detail: "No SessionEnd in the documented five-event Lingma IDE protocol"}
			caps.Stop = Support{Level: Limited, Detail: "Silent turn finish; no session-start snapshot"}
			caps.WriteObservation.Detail = "Successful PostToolUse for Write/Edit/create_file/search_replace with file_path"
			caps.Context = Support{Detail: "Post notices remain unacknowledged; UserPromptSubmit context output is disabled; inspect obit proposals manually"}
			caps.MCP = Support{Level: Limited, Detail: "Manual IDE/plugin Settings > MCP Servers > custom JSON configuration"}
			return caps
		},
	},
}

type droidAdapter struct{}

func (droidAdapter) Decode(raw []byte, inv Invocation) (Event, error) {
	return claudeCompatAdapter{name: "droid", spec: &claudeCompatSpecs[1]}.Decode(raw, inv)
}
func (droidAdapter) Encode(ev Event, res Result) ([]byte, error) {
	return claudeCompatAdapter{name: "droid", spec: &claudeCompatSpecs[1]}.Encode(ev, res)
}
func (droidAdapter) Fallback(Event) []byte { return nil }

type kimiAdapter struct{}

func (kimiAdapter) Decode(raw []byte, inv Invocation) (Event, error) {
	return claudeCompatAdapter{name: "kimi", spec: &claudeCompatSpecs[2]}.Decode(raw, inv)
}
func (kimiAdapter) Encode(ev Event, res Result) ([]byte, error) {
	return claudeCompatAdapter{name: "kimi", spec: &claudeCompatSpecs[2]}.Encode(ev, res)
}
func (kimiAdapter) Fallback(Event) []byte { return nil }

func init() {
	for i := range claudeCompatSpecs {
		spec := &claudeCompatSpecs[i]
		for _, name := range spec.names {
			Register(Agent{Name: name, Adapter: claudeCompatAdapter{name: name, spec: spec}, Capabilities: spec.capabilities(name)})
		}
	}
}
