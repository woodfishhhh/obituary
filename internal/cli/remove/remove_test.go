package remove_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	rmcmd "github.com/woodfishhhh/obituary/internal/cli/rm"
	rmdircmd "github.com/woodfishhhh/obituary/internal/cli/rmdir"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestRemoveBatchPreservesOperandOrder(t *testing.T) {
	clitest.IsolateRunner(t)
	root, store := clitest.CommandDir(t)
	for _, name := range []string{"first", "last"} {
		clitest.WriteFixture(t, filepath.Join(root, name), name)
	}
	out, stderr, err := clitest.Execute(t, rmcmd.NewCmd(), "-v", "missing-a", "first", "first", "missing-b", "last")
	wantOut := "rm: buried 'first'\nrm: buried 'last'\n"
	wantErr := "rm: cannot remove 'missing-a': No such file or directory\nrm: cannot remove 'first': No such file or directory\nrm: cannot remove 'missing-b': No such file or directory\n"
	if err == nil || out != wantOut || stderr != wantErr {
		t.Fatalf("operand order changed: out=%q stderr=%q err=%v", out, stderr, err)
	}
	st, readErr := store.ReadSnapshot()
	if readErr != nil || len(st.Burials) != 2 {
		t.Fatalf("duplicate operand produced duplicate grave: %+v %v", st, readErr)
	}
}

func TestRemoveBatchChecksParentAfterChild(t *testing.T) {
	clitest.IsolateRunner(t)
	root, store := clitest.CommandDir(t)
	if err := os.MkdirAll(filepath.Join(root, "parent", "child"), 0700); err != nil {
		t.Fatal(err)
	}
	out, stderr, err := clitest.Execute(t, rmdircmd.NewCmd(), "-v", "parent/child", "parent")
	if err != nil || stderr != "" || out != "rmdir: buried 'parent/child'\nrmdir: buried 'parent'\n" {
		t.Fatalf("parent was checked before child moved: %q %q %v", out, stderr, err)
	}
	st, err := store.ReadSnapshot()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("parent/child receipts: %+v %v", st, err)
	}
}

// Go overlays compile each mutation without editing the working tree. Only
// an assertion failure counts: a compiler error or timeout is not evidence.
func TestDeleteGuardMutations(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository or child process")
	}
	// Targets are checked on every full run so a refactor that moves one
	// fails CI at once; OBIT_TEST_DELETE_MUTATIONS=1 also compiles them.
	compile := os.Getenv("OBIT_TEST_DELETE_MUTATIONS") == "1"
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	var goEnv []string
	if compile {
		goEnv = testenv.MutantGoEnv(t)
	}
	for i, mutation := range []struct{ name, file, from, to, pkg, test string }{
		{"bury-batch-disabled", "internal/core/lifecycle/bury.go",
			"if !s.recycleMode() {\n\t\treturn results, errors.Join(auditErr, s.buryBatches", "if false && !s.recycleMode() {\n\t\treturn results, errors.Join(auditErr, s.buryBatches",
			"./internal/core/lifecycle", "TestBuryBatchInterruptedMovesRecoverOnce"},
		{"bury-batch-revision", "internal/core/lifecycle/bury_move.go",
			"if _, err := s.burialRevision(st, out.Item, reason); err != nil {", "if err := error(nil); err != nil {",
			"./internal/core/lifecycle", "TestBuryBatchRechecksEachRevision"},
		{"suggest-glob-ambiguity", "internal/guardrm/rewrite.go",
			`if ambiguousGlobLocation {`, `if false && ambiguousGlobLocation {`,
			"./internal/guardrm", "TestSuggestSummaryAndGlobDecisions"},
		{"detect-indirect-deletion", "internal/guardrm/detect.go",
			"found = bashCommandDeletion(bashWords(call.Args))", "found = commandDeletion(bashWords(call.Args), false)",
			"./internal/hook", "TestDeleteGuardDiscoveredPaths"},
		{"suggest-glob-check", "internal/guardrm/rewrite.go",
			`if why := checkLeadingGlob(context.Cwd); why != "" {`, `if why := checkLeadingGlob(context.Cwd); false && why != "" {`,
			"./internal/guardrm", "TestSuggestSummaryAndGlobDecisions"},
		{"suggest-wsl-shell", "internal/guardrm/translate.go",
			`if context.WSL && context.Shell != Bash {`, `if false && context.WSL && context.Shell != Bash {`,
			"./internal/guardrm", "TestSuggestDecisionBoundaries/powershell-wsl"},
		{"suggest-wsl-git", "internal/guardrm/translate.go",
			`if context.WSL {`, `if false && context.WSL {`,
			"./internal/guardrm", "TestSuggestDecisionBoundaries/wsl-git"},
		{"suggest-wsl-literal", "internal/guardrm/translate.go",
			`if context.WSL && (!w.literal || strings.ContainsAny(command[w.start:w.end], "\\,'\"")) {`, `if false && context.WSL && (!w.literal || strings.ContainsAny(command[w.start:w.end], "\\,'\"")) {`,
			"./internal/guardrm", "TestSuggestDecisionBoundaries/(wsl-quoted|wsl-comma)"},
		{"suggest-git-preview", "internal/guardrm/translate.go",
			`if o.DryRun {`, `if false && o.DryRun {`,
			"./internal/guardrm", "TestSuggestDecisionBoundaries/git-preview"},
		{"suggest-remove-help", "internal/guardrm/translate.go",
			`if opts.Help {`, `if false && opts.Help {`,
			"./internal/guardrm", "TestSuggestDecisionBoundaries/(rm-help|rmdir-help)"},
		{"hook-path-same-file", "internal/hook/delete_guard.go",
			`os.SameFile(candidateInfo, selfInfo)`, `(os.SameFile(candidateInfo, selfInfo) || true)`,
			"./internal/hook", "TestDeleteGuardExecutablePATH"},
		{"hook-path-bare-command", "internal/hook/delete_guard.go",
			`if obitOnPATHIsSelf(self) {`, `if false && obitOnPATHIsSelf(self) {`,
			"./internal/hook", "TestDeleteGuardExecutablePATH"},
		{"suggest-executable", "internal/guardrm/rewrite.go",
			`executable := context.Executable`, `executable := ""`,
			"./internal/guardrm", "TestSuggestDecisionBoundaries/explicit-executable"},
		{"suggest-summary-command", "internal/guardrm/rewrite.go",
			`original := name`, `original := "ignored"`,
			"./internal/guardrm", "TestSuggestSummaryAndGlobDecisions"},
		{"declared-shell-conservative-syntax", "internal/guardrm/rewrite.go",
			`if why := powerShellSyntax(command, psWords); why != "" {`, `if why := powerShellSyntax(command, psWords); false && why != "" {`,
			"./internal/guardrm", "TestSuggestDeclaredShellConservativeSyntax/bash"},
		{"declared-shell-carriage-return", "internal/guardrm/rewrite.go",
			`if strings.ContainsRune(command, '\r') {`, `if false && strings.ContainsRune(command, '\r') {`,
			"./internal/guardrm", "TestSuggestDeclaredShellConservativeSyntax/powershell"},
		{"powershell-parameter-prefixes", "internal/guardrm/translate.go",
			`opts, err := ParseRemoveItem(args)`,
			`for _, arg := range args { if strings.HasPrefix(arg, "-") { switch strings.ToLower(arg) { case "-path", "-literalpath", "-recurse", "-force": default: return nil, false, "unsupported PowerShell parameter" } } }; opts, err := ParseRemoveItem(args)`,
			"./internal/hook", "TestDeletePowerShellStaticCommands/(claude|codex)/(prefixes|alias-prefixes)"},
		{"powershell-git-clean", "internal/guardrm/translate.go",
			`if context.Shell == PowerShell && !ps && first.value != "git" {`, `if context.Shell == PowerShell && !ps {`,
			"./internal/hook", "TestDeletePowerShellStaticCommands/(claude|codex)/(git-clean|git-exclude)"},
		{"powershell-git-native-arguments", "internal/guardrm/translate.go",
			`if context.Shell == PowerShell && d.name == "git-clean" &&`, `if false && context.Shell == PowerShell && d.name == "git-clean" &&`,
			"./internal/guardrm", "TestSuggestPowerShellGitClean"},
		{"claude-native-powershell", "internal/hook/claude.go",
			`case "PowerShell":`, `case "PowerShell-disabled":`,
			"./internal/hook", "TestClaudePowerShellPayload/literal"},
		{"claude-powershell-parser", "internal/hook/claude.go",
			"ev.Shell = guardrm.PowerShell", "ev.Shell = guardrm.Bash",
			"./internal/hook", "TestClaudePowerShellPayload/rm-alias"},
		{"claude-powershell-matcher", "internal/integrate/claude.go",
			`Event: "PreToolUse", Matcher: ".*"`, `Event: "PreToolUse", Matcher: "Bash"`,
			"./internal/integrate", "TestClaudePowerShellGuardRefresh"},
		{"claude-powershell-coverage", "internal/integrate/hooks.go",
			`tools := []string{"Bash", "PowerShell"}`, `tools := []string{"Bash"}`,
			"./internal/integrate", "TestGuardRMMatcherCoverage/claude/Bash"},
		{"codex-shell-declaration", "internal/hook/agent_shell.go",
			`if shell := cfg.WindowsShell(agent); shell != "" {`, `if shell := cfg.WindowsShell(agent); false && shell != "" {`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/(bash|powershell)$"},
		{"codex-shell-selection", "internal/hook/agent_shell.go",
			`ev.Shell = guardrm.Shell(shell)`, `ev.Shell = guardrm.Bash`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/powershell"},
		{"codex-undeclared-shell", "internal/hook/agent_shell.go",
			`if shell := cfg.WindowsShell(agent); shell != "" {`, `if cfg.WindowsShell(agent) == "" { ev.Shell = guardrm.Bash }; if shell := cfg.WindowsShell(agent); shell != "" {`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/unset"},
		{"codex-declared-shell-path", "internal/guardrm/translate.go",
			`if context.DeclaredShell && (strings.EqualFold(base, "rm") || strings.EqualFold(base, "rmdir") || base == "git") && !sameDeclaredShellWords(command, context.Shell, segments) {`,
			`if false && context.DeclaredShell && (strings.EqualFold(base, "rm") || strings.EqualFold(base, "rmdir") || base == "git") && !sameDeclaredShellWords(command, context.Shell, segments) {`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/(bash-declared-ps-path|ps-declared-bash-path)"},
		{"codex-declared-shell-git", "internal/guardrm/translate.go",
			`strings.EqualFold(base, "rmdir") || base == "git"`, `strings.EqualFold(base, "rmdir")`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/bash-declared-ps-git-quote"},
		{"codex-declared-shell-array", "internal/guardrm/rewrite.go",
			"if strings.ContainsAny(command, `\\,*?[]`) {", "if strings.ContainsAny(command, `\\*?[]`) {",
			"./internal/hook", "TestCodexWindowsShellDeclaration/bash-declared-ps-array"},
		{"codex-declared-shell-quotes", "internal/guardrm/rewrite.go",
			`if w.value != o.value || w.expands || o.expands || w.doubledQuote || o.doubledQuote {`,
			`if w.expands || o.expands {`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/bash-declared-ps-quote"},
		{"codex-declared-shell-evidence", "internal/hook/agent_shell.go",
			`ev.ShellDeclared = true`, `ev.ShellDeclared = false`,
			"./internal/hook", "TestCodexWindowsShellDeclaration/ps-declared-bash-path"},
		{"codebuddy-shell-declaration", "internal/hook/codebuddy.go",
			`in.declareShell(&ev)`, `ev.SkipReason = "declaration ignored"`,
			"./internal/hook", "TestCodeBuddyShellDeclaration/(codebuddy|codebuddy-ide)/Bash/(bash|powershell)"},
		{"minimax-shell-declaration", "internal/hook/minimax.go",
			`in.declareShell(&ev)`, `ev.SkipReason = "declaration ignored"`,
			"./internal/hook", "TestMiniMaxShellDeclaration/(bash|PowerShell)/(bash|powershell)"},
		{"agent-shell-remote-cwd", "internal/hook/agent_shell.go",
			`if !windowsCwd(ev.Cwd) {`, `if false && !windowsCwd(ev.Cwd) {`,
			"./internal/hook", "TestAgentShellDeclarationRejectsRemote/(codebuddy|codebuddy-ide|minimax-code)/mounted-cwd"},
		{"codex-shell-config-values", "internal/config/config.go",
			`if c.CodexWindowsShell != "" && c.CodexWindowsShell != "bash" && c.CodexWindowsShell != "powershell" {`,
			`if false && c.CodexWindowsShell != "" && c.CodexWindowsShell != "bash" && c.CodexWindowsShell != "powershell" {`,
			"./internal/config", "TestCodexWindowsShellConfig/cmd"},
		{"codex-shell-preserves-declaration", "internal/integrate/codex_shell.go",
			`if _, exists := keys["codex_windows_shell"]; exists {`, `if _, exists := keys["codex_windows_shell"]; false && exists {`,
			"./internal/integrate", "TestCodexWindowsShellPlan/preserve-bash"},
		{"codex-shell-uncertain-desktop", "internal/integrate/codex_shell.go",
			`if desktop, ok := cfg["desktop"].(map[string]any); ok && len(desktop) > 0 {`, `if desktop, ok := cfg["desktop"].(map[string]any); false && ok && len(desktop) > 0 {`,
			"./internal/integrate", "TestCodexWindowsShellPlan/opaque-desktop"},
		{"suggest-preserves-operands", "internal/guardrm/rewrite.go",
			"out.WriteString(command[last:])", "out.WriteString(strings.TrimSpace(command[last:]))",
			"./internal/guardrm", "FuzzSuggest/rm-unicode"},
		{"suggest-command-position", "internal/guardrm/rewrite.go",
			"out.WriteString(command[last:change.start])", "out.WriteString(strings.Replace(command[last:change.start], \"rm\", \"obit rm\", 1))",
			"./internal/guardrm", "FuzzSuggest/cd-command-operand"},
		{"suggest-denial-reason", "internal/guardrm/rewrite.go",
			`return out.String(), ""`, `return out.String(), "spurious refusal"`,
			"./internal/guardrm", "FuzzSuggest/rm-recursive"},
		{"suggest-pass-reason", "internal/guardrm/rewrite.go",
			`return command, "no supported deletion command"`, `return command, ""`,
			"./internal/guardrm", "FuzzSuggest/non-delete"},
		{"suggest-determinism", "internal/guardrm/rewrite.go",
			"func Suggest(command string, context Context) (string, string) {\n\treturn suggest(command, context, nil)\n}",
			"var suggestMutationCalls int\nfunc Suggest(command string, context Context) (string, string) { got, why := suggest(command, context, nil); suggestMutationCalls++; if suggestMutationCalls%2 == 0 { got += \" \" }; return got, why }",
			"./internal/guardrm", "FuzzSuggest/rm-recursive"},
		{"suggest-summary-determinism", "internal/guardrm/rewrite.go",
			"func SuggestWithSummary(command string, context Context) (equivalent, summary, why string) {",
			"var summaryMutationCalls int\nfunc SuggestWithSummary(command string, context Context) (equivalent, summary, why string) { summaryMutationCalls++; defer func() { summary += fmt.Sprint(summaryMutationCalls) }()",
			"./internal/guardrm", "FuzzSuggest/rm-recursive"},
		{"suggest-summary-equivalence", "internal/guardrm/rewrite.go",
			"equivalent, why = suggest(command, context, &summary)", "equivalent, why = suggest(command, context, &summary); equivalent += \" \"",
			"./internal/guardrm", "FuzzSuggest/rm-recursive"},
		{"bash-residual-continuation", "internal/guardrm/lex_bash.go",
			`if p.Value[i] == '\n' {`, `if false && p.Value[i] == '\n' {`,
			"./internal/guardrm", "TestBashResidualContinuationsPassThrough"},
		{"suggest-bash-residual-continuation", "internal/guardrm/lex_bash.go",
			`if p.Value[i] == '\n' {`, `if false && p.Value[i] == '\n' {`,
			"./internal/guardrm", "FuzzSuggest/rm-odd-continuation"},
		{"suggest-bash-nul", "internal/guardrm/lex_bash.go",
			"if strings.ContainsRune(s, 0) {", "if false && strings.ContainsRune(s, 0) {",
			"./internal/guardrm", "FuzzSuggest/rm-null"},
		{"suggest-bash-cr", "internal/guardrm/translate.go",
			`if context.Shell == Bash && strings.ContainsRune(command, '\r') {`, `if false && context.Shell == Bash && strings.ContainsRune(command, '\r') {`,
			"./internal/guardrm", "FuzzSuggest/rm-cr"},
		{"suggest-bash-backtick", "internal/guardrm/lex_bash.go",
			"if strings.ContainsRune(s, '`') {", "if false && strings.ContainsRune(s, '`') {",
			"./internal/guardrm", "FuzzSuggest/rm-backtick"},
		{"suggest-bash-parse", "internal/guardrm/rewrite.go",
			"segments, why := parseSuggestion(command, context)", "if context.Shell == Bash && strings.HasPrefix(command, \"rm \") { if summary != nil { *summary = \"mutation\" }; return \"obit \" + command, \"\" }; segments, why := parseSuggestion(command, context)",
			"./internal/guardrm", "FuzzSuggest/rm-unterminated"},
		{"msys-root", "internal/cli/remove/remove.go",
			"if info.IsDir() {\n\t\troot, err := isMSYSRoot(path)",
			"if false && info.IsDir() {\n\t\troot, err := isMSYSRoot(path)",
			"./internal/cli/remove", "TestRemovePreservesMSYSRoots"},
		{"audit-command-limit", "internal/guardrm/audit.go",
			"event.Command = auditCommand(event.Command)\n\tevent.Equivalent = auditCommand(event.Equivalent)", "",
			"./internal/cli/stats", "TestDeleteStatsWithLongCommand"},
		{"long-denial", "internal/hook/delete_guard.go",
			"return deleteReason(equivalent, summary), nil",
			`full := fmt.Sprintf("FileTomb's delete guard is on: ` + "`%s`" + ` provides restorable deletion; ` + "`obit resurrect`" + ` restores graveyard entries.", equivalent); if len(full) > maxContext { return "", nil }; return deleteReason(equivalent, summary), nil`,
			"./internal/hook", "TestPreToolUseLongCommandStillDenies"},
		{"unsupported-rm-options", "internal/guardrm/options.go",
			`case "--preserve-root":`, `case "--preserve-root", "--preserve-root=all", "--one-file-system":`,
			"./internal/cli/rm", "TestRmRejectsUnsupportedOptionsBeforeAnyBurial/(--one-file-system|--preserve-root=all)"},
		{"git-clean-missing-exclude-value", "internal/cli/gitclean/git-clean.go",
			`opts, err := guardrm.ParseClean(args)`,
			`opts, err := guardrm.ParseClean(args); if err != nil && strings.Contains(err.Error(), "requires a value") { err = nil }`,
			"./internal/cli/gitclean", "TestGitCleanRejectsOptionsBeforeAnyBurial/(-e|--exclude)"},
		{"glob-entry-before-budget", "internal/guardrm/glob.go",
			"for _, entry := range entries {\n\t\t\tif strings.HasPrefix(entry.Name(), \"-\") {",
			"if elapsed() >= 50*time.Millisecond || checked+len(entries) > maxEntries { return \"\" }; for _, entry := range entries {\n\t\t\tif strings.HasPrefix(entry.Name(), \"-\") {",
			"./internal/guardrm", "TestLeadingGlobChecksReturnedEntriesBeforeBudget"},
		// Review 8: restore each fail-open path independently. Audit fixtures
		// prove append failure; scan tests separate count, time and I/O; hook
		// scenarios require the complete preserved PowerShell source in deny.
		{"review8-audit-denial", "internal/hook/delete_guard.go",
			`Logf(home, "delete guard audit: %v", err)`, `return "", err`,
			"./internal/hook", "TestPreToolUseAuditFailureStillDenies"},
		{"review8-scan-count-denial", "internal/guardrm/glob.go",
			"if checked+len(entries) > maxEntries {\n\t\t\treturn \"\"", "if checked+len(entries) > maxEntries {\n\t\t\treturn \"scan count mutation\"",
			"./internal/guardrm", "TestLeadingGlobScanBudgets/over-limit"},
		{"review8-scan-time-denial", "internal/guardrm/glob.go",
			"if elapsed() >= 50*time.Millisecond {\n\t\t\treturn \"\"", "if elapsed() >= 50*time.Millisecond {\n\t\t\treturn \"scan time mutation\"",
			"./internal/guardrm", "TestLeadingGlobScanBudgets/slow-read"},
		{"review8-scan-read-denial", "internal/guardrm/glob.go",
			"if err != nil {\n\t\t\treturn \"\"", "if err != nil {\n\t\t\treturn \"scan read mutation\"",
			"./internal/guardrm", "TestLeadingGlobReadFailureStillDenies"},
		{"review8-powershell-leading-lines", "internal/guardrm/translate.go",
			"segments, why := lex(command, context.Shell)",
			"if context.Shell == PowerShell && strings.ContainsAny(strings.TrimSuffix(strings.TrimRight(command, \" \\t\\r\\n\"), \";\"), \";&|\\r\\n\") { return nil, \"raw statement mutation\" }; segments, why := lex(command, context.Shell)",
			"./internal/hook", "TestDeleteReview5MainScenarios/codex-powershell-(leading-lf|leading-comment|block-comment)"},
		{"review8-powershell-block-comment", "internal/guardrm/lex.go",
			`if strings.HasPrefix(s[i:], "<#") {`, `if false && strings.HasPrefix(s[i:], "<#") {`,
			"./internal/hook", "TestDeleteReview5MainScenarios/codex-powershell-block-comment"},
		{"review8-rm-help", "internal/cli/remove/remove.go",
			"if opts.Help {", "if false && opts.Help {",
			"./internal/e2e", "TestRmHelpDoesNotBuryEarlierOperands"},
		// Review 7: decoding is checked independently of the suggestion gate;
		// the single-quote operand cannot hit the double-quote path rejection.
		// Budget tests isolate count from elapsed time. The CLI wildcard mutant
		// reaches existing, deletable bracket-named files (no missing-path mask).
		{"review7-double-decode", "internal/guardrm/lex.go",
			`if i < len(s) && s[i] == '"' {`, `if false && i < len(s) && s[i] == '"' {`,
			"./internal/guardrm", "TestPowerShellDoubledQuotes/double"},
		{"review7-single-decode", "internal/guardrm/lex.go",
			`value.WriteByte('\'')`, `value.WriteString("")`,
			"./internal/guardrm", "TestPowerShellDoubledQuotes/single"},
		{"review7-doubled-quotes", "internal/guardrm/translate.go",
			"if d.ps && w.doubledQuote {", "if false && d.ps && w.doubledQuote {",
			"./internal/guardrm", "TestPowerShellDoubledQuotes/single"},
		{"review7-trailing-newlines", "internal/guardrm/rewrite.go",
			"if len(segments) != 1 {", "if len(segments) != 1 || strings.ContainsAny(command, \"\\r\\n\") {",
			"./internal/hook", "TestDeleteReview5MainScenarios/codex-powershell-(lf|crlf|semicolon-newline)"},
		{"review7-drive-slash", "internal/guardrm/rewrite.go",
			`p[2] != '\\' && p[2] != '/'`, `p[2] != '\\'`,
			"./internal/hook", "TestDeleteReview5MainScenarios/codex-powershell-drive-slash"},
		{"review7-scan-order", "internal/guardrm/translate.go",
			"glob.needed = true", "glob.needed = true; if why := checkLeadingGlob(context.Cwd); why != \"\" { return nil, glob, why }",
			"./internal/guardrm", "TestLeadingGlobChecksAfterSyntax"},
		{"review7-scan-count", "internal/guardrm/glob.go",
			"const maxEntries = 5000", "const maxEntries = 10000",
			"./internal/guardrm", "TestLeadingGlobScanBudgets/over-limit"},
		{"review7-scan-time", "internal/guardrm/glob.go",
			"if elapsed() >= 50*time.Millisecond {", "if false && elapsed() >= 50*time.Millisecond {",
			"./internal/guardrm", "TestLeadingGlobScanBudgets/slow-read"},
		{"review7-wildcard-refusal", "internal/guardrm/powershell.go",
			`if !o.Literal && strings.ContainsAny(path, "*?[]") {`, `if false && !o.Literal && strings.ContainsAny(path, "*?[]") {`,
			"./internal/cli/removeitem", "TestRemoveItemWildcardRefusalKeepsFiles"},
		// Review 6: restore the availability regressions, then independently
		// remove the shared argv gates. Parser assertions precede OS/Git errors,
		// and hook assertions require a complete deny suggestion.
		{"review6-glob-restore", "internal/guardrm/rewrite.go",
			`if why := checkLeadingGlob(context.Cwd); why != "" {`, `if why := "glob unavailable"; why != "" {`,
			"./internal/hook", "TestDeleteReview5MainScenarios/claude-rm-glob"},
		{"review6-glob-quotes", "internal/guardrm/translate.go",
			`if context.Shell == Bash && beforeDoubleDash && w.leadingGlob {`, `if context.Shell == Bash && beforeDoubleDash && w.value != "" && strings.ContainsRune("*?[", rune(w.value[0])) {`,
			"./internal/hook", "TestDeleteReview6GlobScope/dash-file"},
		{"review6-newline", "internal/guardrm/lex_bash.go",
			"for _, stmt := range f.Stmts {", "if strings.ContainsRune(s, '\\n') { return nil, \"newline mutation\" }; for _, stmt := range f.Stmts {",
			"./internal/guardrm", "TestSuggestReview6Terminators"},
		{"review6-powershell-terminator", "internal/guardrm/rewrite.go",
			"if len(segments) != 1 {", "if len(segments) != 1 || strings.ContainsRune(command, ';') {",
			"./internal/hook", "TestDeleteReview5MainScenarios/codex-powershell-semicolon"},
		{"review6-parent", "internal/guardrm/translate.go",
			"for _, arg := range paths {", "for _, arg := range paths { if context.Shell == Bash && hasParentSegment(arg) { return \"parent traversal mutation\" }",
			"./internal/guardrm", "TestSuggestParentTraversal"},
		{"review6-double-quote-hook", "internal/guardrm/powershell.go",
			`if strings.ContainsRune(path, '"') {`, `if false && strings.ContainsRune(path, '"') {`,
			"./internal/hook", "TestDeleteReview6UnsafePaths"},
		{"review6-double-quote-cli", "internal/guardrm/powershell.go",
			`if strings.ContainsRune(path, '"') {`, `if false && strings.ContainsRune(path, '"') {`,
			"./internal/cli/removeitem", "TestRemoveItemRejectsDoubleQuotes"},
		{"review6-posix-path", "internal/guardrm/options.go",
			`return strings.HasPrefix(path, "/")`, `return false && strings.HasPrefix(path, "/")`,
			"./internal/guardrm", "TestDeleteReview6PathParsing"},
		{"review6-posix-hook", "internal/guardrm/options.go",
			`return strings.HasPrefix(path, "/")`, `return false && strings.HasPrefix(path, "/")`,
			"./internal/hook", "TestDeleteReview6UnsafePaths"},
		{"review6-posix-cli", "internal/guardrm/options.go",
			`return strings.HasPrefix(path, "/")`, `return false && strings.HasPrefix(path, "/")`,
			"./internal/cli/remove", "TestDeleteRejectsPOSIXAbsolutePaths"},
		{"review6-wsl-executable", "internal/hook/delete_guard_test.go",
			`want = WSLExecutable(self) + " rm -rf build"`, `want = WSLExecutable(filepath.FromSlash(strings.Trim(expectedGuardExecutable(t, guardrm.Bash), "'"))) + " rm -rf build"`,
			"./internal/hook", "TestDeleteWSLExecutableWithApostrophe"},
		// Review 5 isolates the namespace resolution, terminal separator,
		// pre-normalization lookup, native parameter parser and glob gate.
		// The parent-traversal target really is buried if its check is removed;
		// drive-relative parsing is tested before any other filesystem gate.
		{"review5-workdir", "internal/hook/codex.go",
			`ev.Cwd = codexWorkdir(input.Cwd, firstString(input.ToolInput, "workdir", "cwd"))`, `ev.Cwd = firstString(input.ToolInput, "workdir", "cwd")`,
			"./internal/hook", "TestDeleteReview5MainScenarios/codex-.*-relative"},
		{"review5-semicolon", "internal/guardrm/lex_bash.go",
			"if stmt.Negated || stmt.Background || stmt.Coprocess || len(stmt.Redirs) != 0 {", "if stmt.Negated || stmt.Background || stmt.Coprocess || len(stmt.Redirs) != 0 || stmt.Semicolon.IsValid() {",
			"./internal/guardrm", "TestSuggestTrailingSemicolon"},
		{"review5-parent-traversal", "internal/cli/remove/paths.go",
			"if err != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {", "if false && (err != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0) {",
			"./internal/cli/remove", "TestRmMissingParentKeepsFile"},
		{"review5-drive-relative", "internal/guardrm/powershell.go",
			"if driveRelativePath(path) {", "if false && driveRelativePath(path) {",
			"./internal/guardrm", "TestDeleteDriveRelativeOperands/remove-item"},
		{"review5-glob-options", "internal/guardrm/translate.go",
			`if context.Shell == Bash && beforeDoubleDash && w.leadingGlob {`, `if false && context.Shell == Bash && beforeDoubleDash && w.leadingGlob {`,
			"./internal/e2e", "TestSuggestGlobOptionsRealGit"},
		// Each selected input reaches only the changed gate: a recognized hash
		// prefix, a standalone variable, a CR between git/clean, or two existing
		// ordinary files. Other refusal paths cannot mask these mutations.
		{"review4-prefix", "internal/guardrm/translate.go",
			"if !literalCD(prefix) {", "if false && !literalCD(prefix) {",
			"./internal/guardrm", "TestSuggestOnlyLiteralCDPrefixes/hash_-p_/usr/bin/printf_rm;_rm_keep.txt"},
		{"review4-dynamic-options", "internal/guardrm/translate.go",
			"if context.Shell == Bash && beforeDoubleDash && w.expands {", "if false && context.Shell == Bash && beforeDoubleDash && w.expands {",
			"./internal/guardrm", `TestSuggestDynamicOptionsBeforeDoubleDash/git_clean_\$PREVIEW`},
		{"review4-cr", "internal/guardrm/translate.go",
			`if context.Shell == Bash && strings.ContainsRune(command, '\r') {`, `if false && context.Shell == Bash && strings.ContainsRune(command, '\r') {`,
			// Include literal-operand/comment cases: git\rclean alone is also
			// rejected by the lexer, masking a disabled CR check.
			"./internal/guardrm", "TestSuggestBashCRPassesThrough"},
		{"review4-single-item", "internal/guardrm/powershell.go",
			"if len(o.Paths) != 1 {", "if false && len(o.Paths) != 1 {",
			"./internal/cli/removeitem", "TestRemoveItemRejectsMultiplePaths/a_b"},
		{"review4-codex-disabled", "internal/hook/delete_guard.go",
			`os.Getenv("OBIT_GUARD_RM") == "0"`, `os.Getenv("OBIT_GUARD_RM") == "disabled-mutation"`,
			"./internal/hook", "TestPreToolUseDisabled/OBIT_GUARD_RM/codex"},
		{"review3-terminal-deletion", "internal/guardrm/translate.go",
			"if segment != len(segments)-1 {", "if false && segment != len(segments)-1 {",
			"./internal/guardrm", "TestSuggestExitStatusIsolation"},
		{"review3-connectors", "internal/guardrm/lex_bash.go",
			"if cmd.Op != syntax.AndStmt {", "if false && cmd.Op != syntax.AndStmt {",
			"./internal/guardrm", "TestSuggestExitStatusIsolation"},
		{"review3-unknown-shell", "internal/guardrm/translate.go",
			"if context.Shell != Bash && context.Shell != PowerShell {", "if context.Shell != Bash && context.Shell != PowerShell && context.Shell != Uncertain {",
			"./internal/hook", "TestDeleteUnknownShellAudit"},
		{"review3-trailing-names", "internal/guardrm/options.go",
			`if part != "." && part != ".." &&`, `if false && part != "." && part != ".." &&`,
			"./internal/cli/remove", "TestRmMissingDottedNameKeepsUndottedFile"},
		{"review3-option-order", "internal/guardrm/translate.go",
			"if optionsAfterOperand(args) {", "if false && optionsAfterOperand(args) {",
			"./internal/guardrm", "TestSuggestOptionOrdering"},
		{"review3-posix-env", "internal/guardrm/options.go",
			"if posix {", "if false && posix {",
			"./internal/cli/remove", "TestRmPOSIXLYCorrect"},
		{"review3-powershell-statements", "internal/guardrm/rewrite.go",
			`if strings.ContainsAny(raw, ";&|\r\n") || strings.Contains(raw, "--%") {`, `if strings.Contains(raw, "--%") {`,
			"./internal/guardrm", "TestSuggestPowerShellSingleStatement"},
		{"m2a-safe-wsl-relative", "internal/guardrm/translate.go",
			"if context.WSL && !safeWSLRelative(arg) {", "if false && context.WSL && !safeWSLRelative(arg) {",
			"./internal/hook", "TestDeleteWSLSafeRelativeOnly"},
		{"m2a-uncertain-syntax", "internal/guardrm/translate.go",
			"if context.Shell != Bash && context.Shell != PowerShell {", "if context.Shell != Bash && context.Shell != PowerShell && context.Shell != Uncertain {",
			"./internal/hook", "TestDeleteUncertainSyntax"},
		{"m2a-provider-scope", "internal/guardrm/powershell.go",
			"if c == ':' &&", "if false && c == ':' &&",
			"./internal/guardrm", "TestPowerShellDriveSlashes"},
		{"m2a-location-scope", "internal/guardrm/translate.go",
			"if (context.Shell != Bash || context.WSL) && changesLocation(base) {", "if false && (context.Shell != Bash || context.WSL) && changesLocation(base) {",
			"./internal/hook", "TestDeleteWSLSafeRelativeOnly"},
		{"m2a-git-worktree", "internal/cli/gitclean/git-clean.go",
			"root, prefix, err := cleanWorktree()", "root, err := os.Getwd(); prefix := \"\"",
			"./internal/e2e", "TestGitCleanRejectsForeignWorktree"},
		{"m2a-shell-context", "internal/guardrm/translate.go",
			"ps := context.Shell == PowerShell && removeItemAlias(first.value)", "ps := removeItemAlias(first.value)",
			"./internal/hook", "TestDeleteShellContext"},
		{"m2a-powershell-binding", "internal/guardrm/powershell.go",
			`o.Paths = append(o.Paths, args[i])`, `o.Paths = append(o.Paths, strings.Split(args[i], ",")...)`,
			"./internal/cli/removeitem", "TestRemoveItemLiteralComma"},
		{"m2a-wsl-context", "internal/hook/delete_guard.go",
			"if context.WSL {", "if false && context.WSL {",
			"./internal/hook", "TestDeleteWSLContext"},
		{"m2a-recovery-count", "internal/core/lifecycle/bury.go",
			"st.Stats.DeleteBuried++", "st.Stats.DeleteBuried += 0",
			"./internal/cli/stats", "TestDeleteStatsAfterRecovery"},
		{"quoted-string", "internal/guardrm/rewrite.go",
			"segments, why := parseSuggestion(command, context)",
			"if strings.Contains(command, \"rm \") { return strings.Replace(command, \"rm \", \"obit rm \", 1), \"\" }; segments, why := parseSuggestion(command, context)",
			"./internal/guardrm", "TestSuggestLeavesStringsAlone"},
		{"complex-structure", "internal/guardrm/rewrite.go",
			"return command, why", "return \"obit \" + command, \"\"",
			"./internal/guardrm", "TestSuggestComplexCommandsPassThrough"},
		{"delete-on-refusal", "internal/cli/removeitem/remove-item.go",
			"itemError(result.Ref, errors.New(result.Error))", "_ = os.Remove(result.Ref); itemError(result.Ref, errors.New(result.Error))",
			"./internal/cli/removeitem", "TestRemoveItemRefusals"},
		// A literal deletion without an exact equivalent is still denied: each
		// gate restores one way such a command used to pass.
		{"deny-without-equivalent", "internal/hook/delete_guard.go",
			"guidance = deletionGuidance(ev, why, context.ResolveExecutable)", `guidance = ""`,
			"./internal/hook", "TestDeleteGuardDeniesDeletionWithoutEquivalent"},
		{"codex-windows-embedded-deletion", "internal/hook/delete_guard.go",
			"why = codexWindowsEmbeddedDeletion(ev)", `why = ""`,
			"./internal/hook", "TestCodexWindowsEmbeddedDeletionDecision"},
		{"codex-windows-embedded-scope", "internal/hook/delete_guard.go",
			`if ev.Host != "codex" || runtime.GOOS != "windows" || guardrm.EmbeddedDeletion`, `if runtime.GOOS != "windows" || guardrm.EmbeddedDeletion`,
			"./internal/hook", "TestCodexEmbeddedDeletionGuardScope"},
		{"deny-declared-both-shells", "internal/hook/delete_guard.go",
			"if ev.ShellDeclared {", "if false && ev.ShellDeclared {",
			"./internal/hook", "TestDeleteDeclaredShellCommands"},
		{"detect-substitutions", "internal/guardrm/detect.go",
			`if call, ok := node.(*syntax.CallExpr); ok && found == "" {`,
			"if _, sub := node.(*syntax.CmdSubst); sub {\n\t\t\treturn false\n\t\t}\n\t\tif call, ok := node.(*syntax.CallExpr); ok && found == \"\" {",
			"./internal/guardrm", "TestDeletionFindsEveryCommandPosition"},
		{"detect-embedded-deletion", "internal/guardrm/detect.go",
			"if found := cmp.Or(Deletion(fragment, Bash), Deletion(fragment, PowerShell)); found != \"\" {", "if found := \"\"; found != \"\" {",
			"./internal/guardrm", "TestEmbeddedDeletion/backtick"},
		{"detect-embedded-powershell", "internal/guardrm/detect.go",
			"Deletion(fragment, PowerShell)", `""`,
			"./internal/guardrm", "TestEmbeddedDeletion/dollar-remove-item"},
		{"detect-embedded-nested", "internal/guardrm/detect.go",
			"if found := embeddedDeletion(fragment, depth+1); found != \"\" {", "if found := \"\"; found != \"\" {",
			"./internal/guardrm", "TestEmbeddedDeletion/nested"},
		{"detect-comment-continuation", "internal/guardrm/detect.go",
			`found == "" && split != s && strings.Contains(s, "#")`, `false && found == "" && split != s && strings.Contains(s, "#")`,
			"./internal/guardrm", "TestDeletionFindsEveryCommandPosition"},
		{"detect-parse-error", "internal/guardrm/detect.go",
			"syntax Bash accepts: check every word instead.\n\t\treturn wordDeletion(s, false)", "syntax Bash accepts: check every word instead.\n\t\treturn \"\"",
			"./internal/guardrm", "TestDeletionFindsEveryCommandPosition"},
		{"detect-powershell-statements", "internal/guardrm/detect.go",
			"flush(table && c == '=')", "_ = table",
			"./internal/guardrm", "TestDeletionFindsEveryCommandPosition"},
		{"detect-powershell-strings", "internal/guardrm/detect.go",
			"if q, n := psQuote(p.s[p.i:]); n > 0 {", "if q, n := psQuote(p.s[p.i:]); false && n > 0 {",
			"./internal/guardrm", "TestDeletionIgnoresTextAndArguments"},
		{"detect-git-preview", "internal/guardrm/detect.go",
			"if cleanPreview(args[i+1:]) {", "if false && cleanPreview(args[i+1:]) {",
			"./internal/guardrm", "TestDeletionIgnoresTextAndArguments"},
		{"detect-whatif-preview", "internal/guardrm/detect.go",
			`arg == "-wi" ||`, `false && arg == "-wi" ||`,
			"./internal/hook", "TestRemoveItemBinding"},
		{"detect-wsl-unregister", "internal/guardrm/detect.go",
			`case name == "wsl":`, `case name == "wsl-disabled":`,
			"./internal/guardrm", "TestWSLUnregisterDeletion"},
		{"hook-wsl-unregister-guidance", "internal/hook/delete_guard.go",
			`if _, after, ok := strings.Cut(deletion, "wsl --unregister"); ok {`, `if _, after, ok := strings.Cut(deletion, "wsl --unregister"); false && ok {`,
			"./internal/hook", "TestWSLUnregisterGuidance"},
		{"detect-podman", "internal/guardrm/detect.go",
			`case name == "podman":`, `case name == "podman-disabled":`,
			"./internal/guardrm", "TestPodmanDeletion"},
		{"detect-prefilter-nonascii", "internal/guardrm/detect.go",
			`if c >= 0x80 || c == '^' ||`, `if false || c == '^' ||`,
			"./internal/guardrm", "TestDeletionPrefilterDoesNotBypassQuotesOrCarets"},
		{"detect-prefilter-cmd-caret", "internal/guardrm/detect.go",
			`if c >= 0x80 || c == '^' ||`, `if c >= 0x80 || false ||`,
			"./internal/guardrm", "TestDeletionPrefilterDoesNotBypassQuotesOrCarets"},
		{"detect-container-short-cluster", "internal/guardrm/docker.go",
			"for j := 0; j < len(cluster); j++ {", "for j := 0; j < min(len(cluster), 1); j++ {",
			"./internal/guardrm", "TestDockerContainerVolumeDeletion"},
		{"suggest-podman-refusal", "internal/guardrm/translate.go",
			`if why := podmanSuggestion(words); why != "" {`, `if why := podmanSuggestion(words); false && why != "" {`,
			"./internal/guardrm", "TestSuggestRefusesPodman"},
		{"hook-container-guidance", "internal/hook/delete_guard.go",
			`if guidance := containerGuidance(deletion); guidance != "" {`, `if guidance := containerGuidance(deletion); false && guidance != "" {`,
			"./internal/hook", "TestContainerVolumeGuidance"},
		// Purging a selection skips retention, so the user confirms it.
		{"purge-confirmation", "internal/cli/purge/purge.go",
			"if (all || len(args) > 0) && !dryRun && !yes {", "if false && (all || len(args) > 0) && !dryRun && !yes {",
			"./internal/cli/purge", "TestPurgeRequiresConfirmation"},
		{"purge-terminal", "internal/cli/purge/purge.go",
			"if !isTerminal() {", "if false && !isTerminal() {",
			"./internal/cli/purge", "TestPurgeRequiresConfirmation"},
		{"guard-notice-decoded-arguments", "internal/integrate/hooks.go",
			`if guardHook(raw, agent) {`, `if !strings.Contains(string(raw), "--notice-only") {`,
			"./internal/integrate", "TestGuardRMStatusDecodedArguments"},
		{"grave-notice-never-deny", "internal/hook/claude.go",
			`if ev.Name == "PreToolUse" && result.Deny {`, `if ev.Name == "PreToolUse" {`,
			"./internal/hook", "TestGraveNoticeReadDirectoryAndDedup"},
		{"deny-format", "internal/hook/claude.go",
			`json:"permissionDecision,omitempty"`, `json:"wrongDecision,omitempty"`,
			"./internal/hook", "TestPreToolUseDeny"},
		{"disabled-switch", "internal/hook/delete_guard.go",
			`os.Getenv("OBIT_GUARD_RM") == "0"`, `os.Getenv("OBIT_GUARD_RM") == "disabled-mutation"`,
			"./internal/hook", "TestPreToolUseDisabled"},
		{"native-posix-watch-permissions", "internal/winfs/watch_unix.go", `owner == current && mode&0022 == 0`, `owner == current`, "./internal/winfs", "TestWatchInventoryDecision"},
		{"native-posix-watch-approved-open", "internal/winfs/watch_unix.go", `approved && !errors.Is(err, errWatchFileOpen)`, `approved`, "./internal/winfs", "TestWatchInventoryDecision"},
		{"native-posix-watch-open", "internal/core/lifecycle/watch_observation.go",
			`err = s.FS.CheckWatchClosed(path, *it.Identity, s.approvedWatch != nil)`, `err = nil`,
			"./internal/core/lifecycle", "TestPOSIXWatchFileQuietAfterExpiry"},
		{"native-posix-watch-delay", "internal/core/lifecycle/watch_observation.go",
			`now.Before(stableAt)`, `false`,
			"./internal/core/lifecycle", "TestPOSIXWatchFileQuietAfterExpiry"},
		{"native-posix-watch-proposal", "internal/core/lifecycle/settle.go",
			`posixWatchFile(item) && s.WatchFileProposals`, `false`,
			"./internal/core/lifecycle", "TestWatchFileExpiryProposal"},
		{"native-posix-shell", "internal/hook/delete_guard.go",
			`runtime.GOOS == "windows" && (strings.HasPrefix(ev.Cwd, "/")`, `runtime.GOOS != "plan9" && (strings.HasPrefix(ev.Cwd, "/")`,
			"./internal/hook", "TestPOSIXNativeShellDeletionGuard"},
		{"native-posix-registration", "internal/core/lifecycle/register.go",
			`current, err := s.LocateKnown(it.Path, *it.Identity)`, `current, err := s.FS.Locate(*it.Identity)`,
			"./internal/core/lifecycle", "TestPOSIXRegistrationChecksKnownTrackedPaths"},
		{"native-posix-observation", "internal/auto/auto.go",
			`got.path, got.err = svc.LocateKnown(it.Path, id)`, `got.path, got.err = svc.FS.Locate(id)`,
			"./internal/auto", "TestPOSIXObservationChecksKnownTrackedPaths"},
		{"native-posix-uri", "internal/hook/codex.go",
			`runtime.GOOS != "windows" && strings.Contains(p, "://")`, `runtime.GOOS == "plan9" && strings.Contains(p, "://")`,
			"./internal/hook", "TestPOSIXNativePathRejectsRemoteURIs"},
		{"native-posix-deepseek", "internal/hook/deepseek.go",
			`if runtime.GOOS != "windows" {`, `if runtime.GOOS == "plan9" {`,
			"./internal/hook", "TestPOSIXDeepSeekLocalWrite"},
		{"native-posix-restore-name", "internal/core/lifecycle/restore_intent.go",
			`if runtime.GOOS != "windows" {`, `if runtime.GOOS == "plan9" {`,
			"./internal/core/lifecycle", "TestPOSIXColonNameDoesNotSelectNeighbor"},
	} {
		if !testenv.InMutationShard(t, i) {
			continue
		}
		t.Run(mutation.name, func(t *testing.T) {
			if strings.HasPrefix(mutation.name, "native-posix-") && runtime.GOOS == "windows" {
				t.Skip("native POSIX executable namespace")
			}
			original := filepath.Join(root, mutation.file)
			source, err := os.ReadFile(original)
			if err != nil || !strings.Contains(string(source), mutation.from) {
				t.Fatalf("mutation target changed: %v", err)
			}
			if !compile {
				return
			}
			scratch := t.TempDir()
			altered := filepath.Join(scratch, "mutant.go")
			if err := os.WriteFile(altered, []byte(strings.ReplaceAll(string(source), mutation.from, mutation.to)), 0o600); err != nil {
				t.Fatal(err)
			}
			overlay := filepath.Join(scratch, "overlay.json")
			data, _ := json.Marshal(map[string]any{"Replace": map[string]string{original: altered}})
			if err := os.WriteFile(overlay, data, 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("go", "test", "-overlay", overlay, mutation.pkg, "-run", "^"+mutation.test+"$", "-count=1")
			cmd.Dir = root
			cmd.Env = append(append(os.Environ(), goEnv...), "OBIT_E2E_OVERLAY="+overlay)
			out, err := cmd.CombinedOutput()
			testName, _, _ := strings.Cut(mutation.test, "/")
			if err == nil || strings.Contains(string(out), "build failed") || !strings.Contains(string(out), "--- FAIL: "+testName) {
				t.Fatalf("mutation did not produce a compiled behavioral failure: %s %v", out, err)
			}
			t.Logf("compiled mutation caught by %s", mutation.test)
		})
	}
}
