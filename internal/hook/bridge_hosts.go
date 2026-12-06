package hook

import (
	"fmt"
	"slices"
)

type bridgeHostSpec struct {
	agent       string
	label       string
	events      map[string]string
	deferEvents []string
	contextHost string
	shellTool   string
	writeTools  []string
	caps        Capabilities
}

type bridgeHostAdapter struct {
	BridgeAdapter
	spec *bridgeHostSpec
}

func (a bridgeHostAdapter) Decode(raw []byte, invocation Invocation) (Event, error) {
	s := a.spec
	if s.label != "" && invocation.Agent != s.agent {
		return Event{}, fmt.Errorf("%s adapter requires the %s invocation", s.label, s.agent)
	}
	ev, err := a.BridgeAdapter.Decode(raw, invocation)
	if err != nil {
		return Event{}, err
	}
	if s.contextHost != "" && ev.Name == "Context" && ev.HostEvent != s.contextHost {
		return Event{}, fmt.Errorf("%s context requires %s", s.label, s.contextHost)
	}
	if err := s.applyEventRules(&ev); err != nil {
		return Event{}, err
	}
	if slices.Contains(s.deferEvents, ev.Name) {
		ev.DeferContext = true
	}
	return ev, nil
}

func (s *bridgeHostSpec) applyEventRules(ev *Event) error {
	if len(s.events) == 0 {
		return nil
	}
	name, ok := s.events[ev.HostEvent]
	if !ok {
		return ErrSkip
	}
	if ev.Name != name {
		return fmt.Errorf("%s %s requires %s", s.label, ev.HostEvent, name)
	}
	if name == "PreToolUse" && s.shellTool != "" && ev.Tool != s.shellTool {
		ev.SkipReason = s.label + ": unsupported shell tool"
	}
	if name == "PostToolUse" && len(s.writeTools) > 0 && !slices.Contains(s.writeTools, ev.Tool) {
		return ErrSkip
	}
	return nil
}

var unimplementedSkill = Support{Level: Unsupported, Detail: "Skill installation and ownership are not implemented for this agent"}

var bridgeHostSpecs = []bridgeHostSpec{
	{
		agent: "cline", label: "Cline",
		events:     map[string]string{"beforeTool": "PreToolUse", "afterTool": "PostToolUse", "beforeRun": "SessionStart", "afterRun": "Stop", "onDispose": "SessionEnd"},
		shellTool:  "run_commands",
		writeTools: []string{"editor", "edit_file", "apply_patch"},
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "SDK/CLI/Kanban beforeTool skip/reason; OBIT_CLINE_LOCAL_SHELL=bash or powershell requires user-verified local executor"},
			WriteObservation: Support{Level: Limited, Detail: "successful editor/edit_file/apply_patch with local executor assertion; VS Code/JetBrains plugins excluded"},
			SessionStart:     Support{Level: Limited, Detail: "beforeRun snapshot once per stable session; local executor assertion required"},
			Stop:             Support{Level: Limited, Detail: "afterRun maps to silent Stop"},
			SessionEnd:       Support{Level: Limited, Detail: "setup ctx.onDispose maps to silent SessionEnd"},
			Context:          Support{Level: Limited, Detail: "beforeRun/afterTool appendContext"},
			MCP:              Support{Level: Limited, Detail: "user data/settings/cline_mcp_settings.json; project MCP manual configuration"},
			Skill:            unimplementedSkill,
		},
	},
	{
		agent: "hermes", label: "Hermes",
		events:      map[string]string{"pre_tool_call": "PreToolUse", "post_tool_call": "PostToolUse", "on_session_start": "SessionStart", "on_session_end": "Stop", "pre_llm_call": "Context"},
		deferEvents: []string{"PostToolUse", "SessionStart"},
		shellTool:   "terminal",
		writeTools:  []string{"write_file", "patch"},
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "global Python plugin; cached LocalEnvironment proves local Bash; first call without backend evidence is skipped"},
			WriteObservation: Support{Level: Limited, Detail: "post_tool_call observes successful local writes without acknowledging notices; pre_llm_call delivers them"},
			SessionStart:     Support{Level: Limited, Detail: "on_session_start takes a snapshot without acknowledging notices"},
			Stop:             Support{Level: Limited, Detail: "on_session_end maps to silent Stop after each run_conversation; requires local backend evidence"},
			SessionEnd:       Support{Level: Unsupported, Detail: "on_session_end is a turn callback; final teardown is not handled"},
			Context:          Support{Level: Limited, Detail: "pre_llm_call Context bridge delivers pending notices with context_delivery=true"},
			MCP:              Support{Level: Limited, Detail: "global config.yaml mcp_servers; project scope requires global registration"},
			Skill:            unimplementedSkill,
		},
	},
	{
		agent: "kilocode", label: "Kilo",
		events:      map[string]string{"tool.execute.before": "PreToolUse", "tool.execute.after": "PostToolUse", "session.created": "SessionStart", "session.idle": "Stop", "session.deleted": "SessionEnd", "experimental.chat.system.transform": "Context"},
		deferEvents: []string{"PostToolUse", "SessionStart"},
		shellTool:   "bash",
		writeTools:  []string{"write", "edit", "apply_patch"},
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "current PluginModule tool-error veto; OBIT_KILOCODE_LOCAL_SHELL=bash or powershell requires user-verified local executor"},
			WriteObservation: Support{Level: Limited, Detail: "tool.execute.after observes successful official file-tool args without acknowledging notices"},
			SessionStart:     Support{Level: Limited, Detail: "session.created takes a snapshot without acknowledging notices"},
			Stop:             Support{Level: Limited, Detail: "session.idle maps to silent Stop"},
			SessionEnd:       Support{Level: Limited, Detail: "session.deleted handles explicit persistent-session deletion only; ordinary cleanup uses Stop"},
			Context:          Support{Level: Limited, Detail: "experimental.chat.system.transform Context bridge with context_delivery=true"},
			MCP:              Support{Level: Limited, Detail: "current kilo.json[c] local mcp entries; ambiguous layered files require manual consolidation; legacy .kilocode MCP is separate"},
			Skill:            unimplementedSkill,
		},
	},
	{
		agent: "openclaw", label: "OpenClaw",
		contextHost: "before_prompt_build",
		deferEvents: []string{"PostToolUse", "SessionStart"},
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "before_tool_call requires confirmed local shell exec; remote, sandbox and Code Mode are skipped"},
			WriteObservation: Support{Level: Limited, Detail: "after_tool_call observes successful local writes and leaves notices pending"},
			SessionStart:     Support{Level: Limited, Detail: "session_start takes a snapshot without acknowledging notices"},
			Stop:             Support{Level: Limited, Detail: "agent_end maps to silent Stop"},
			SessionEnd:       Support{Level: Limited, Detail: "session_end maps to silent SessionEnd; shutdown shares a 2-second drain budget and requires background handoff"},
			Context:          Support{Level: Limited, Detail: "before_prompt_build requires allowConversationAccess=true and allowPromptModification not false"},
			MCP:              Support{Level: Limited, Detail: "Official mcp.servers stdio entries; Gateway ownership and native/WSL/remote target require phase-two installation checks"},
			Skill:            unimplementedSkill,
		},
	},
	{
		agent: "opencode",
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "Bridge v1 only; V1 tool.execute.before / V2 execute.before require verified local shell metadata; plugin denial uses Tool.Error"},
			WriteObservation: Support{Level: Limited, Detail: "Successful write/edit/apply_patch parameters only; plugin path extraction and context delivery remain to be wired"},
			SessionStart:     Support{Level: Limited, Detail: "session.created snapshots normally; observation-only callbacks leave notices pending"},
			Stop:             Support{Level: Limited, Detail: "session.idle maps to silent Stop; plugin lifecycle wiring pending"},
			SessionEnd:       Support{Level: Limited, Detail: "session.deleted is persistent-session deletion, not process exit; ordinary cleanup uses Stop"},
			Context:          Support{Level: Limited, Detail: "Bridge context_delivery must reflect a model-visible channel; pending notices delivered by the next eligible callback; plugin wiring pending"},
			MCP:              Support{Level: Limited, Detail: "Official local mcp entries in JSON/JSONC; installation belongs to phase two"},
			Skill:            unimplementedSkill,
		},
	},
	{
		agent: "pi",
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "Bridge v1 only; tool_call uses block/reason after confirmed local shell evidence; plugin wiring pending"},
			WriteObservation: Support{Level: Limited, Detail: "Successful tool_result write/edit input.path only; plugin extraction and model-visible result delivery pending"},
			SessionStart:     Support{Level: Limited, Detail: "session_start needs a stable sessionManager id; snapshot taken even when passive context delivery is unavailable"},
			Stop:             Support{Level: Limited, Detail: "agent_settled is final idle; older agent_end is only a run boundary; both require silent Stop"},
			SessionEnd:       Support{Level: Limited, Detail: "session_shutdown maps to silent SessionEnd; plugin background handoff pending"},
			Context:          Support{Level: Limited, Detail: "tool_result content or sendMessage without triggerTurn; callback must explicitly confirm delivery capability"},
			MCP:              Support{Level: Limited, Detail: "Current Pi supports native mcp.json; installation belongs to phase two"},
			Skill:            unimplementedSkill,
		},
	},
	{
		agent: "omp",
		caps: Capabilities{
			DeleteGuard:      Support{Level: Limited, Detail: "Shared Pi bridge v1; tool_call uses block/reason with verified local shell metadata; plugin wiring pending"},
			WriteObservation: Support{Level: Limited, Detail: "Successful tool_result write/edit parameters; plugin must provide normalized edit paths"},
			SessionStart:     Support{Level: Limited, Detail: "session_start requires stable sessionManager identity; snapshot taken even when context delivery is unavailable"},
			Stop:             Support{Level: Limited, Detail: "session_stop is main-session idle; agent_end is observation-only; both map to silent Stop"},
			SessionEnd:       Support{Level: Limited, Detail: "session_shutdown has a 2-second parallel budget; silent bridge result and background handoff required"},
			Context:          Support{Level: Limited, Detail: "tool_result.additionalContext can deliver passive notices; plugin delivery pending"},
			MCP:              Support{Level: Limited, Detail: "Native mcp.json; default profile only in this phase; Pi/OMP shared paths need ownership receipts during installation"},
			Skill:            unimplementedSkill,
		},
	},
}

func init() {
	for i := range bridgeHostSpecs {
		spec := bridgeHostSpecs[i]
		Register(Agent{Name: spec.agent, Adapter: bridgeHostAdapter{spec: &spec}, Capabilities: spec.caps})
	}
}
