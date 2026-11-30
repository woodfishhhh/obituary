//go:build windows

package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/guardrm"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"golang.org/x/sys/windows"
)

func TestDeleteGuardExecutableResolution(t *testing.T) {
	resolve := resolveDeleteExecutable
	t.Cleanup(func() { resolveDeleteExecutable = resolve })
	calls := 0
	resolveDeleteExecutable = func(context guardrm.Context) (string, string) {
		calls++
		return resolve(context)
	}
	t.Setenv("OBIT_DISABLED", "0")
	for _, tc := range []struct {
		command, enabled string
		wantCalls        int
	}{
		{"git status --short", "1", 0},
		{"git clean -n", "1", 0},
		{"rm -rf build", "0", 0},
		{"rm -rf build", "1", 1},
		{"rm -rf build && npm run build", "1", 1},
	} {
		t.Run(tc.command+"/guard="+tc.enabled, func(t *testing.T) {
			t.Setenv("OBIT_GUARD_RM", tc.enabled)
			calls = 0
			dir := t.TempDir()
			got, err := guardDelete(dir, Event{Shell: guardrm.Bash, Cwd: dir, Command: tc.command})
			if err != nil || calls != tc.wantCalls || (got != "") != (tc.wantCalls == 1) {
				t.Fatalf("resolver calls=%d, want %d; decision=%q, err=%v", calls, tc.wantCalls, got, err)
			}
		})
	}
}

func TestDeleteGuardWSLInaccessibleExecutable(t *testing.T) {
	resolve := resolveDeleteExecutable
	t.Cleanup(func() { resolveDeleteExecutable = resolve })
	calls := 0
	resolveDeleteExecutable = func(context guardrm.Context) (string, string) {
		calls++
		return deleteGuardPath(context, filepath.FromSlash("//server/share/obit.exe"))
	}
	t.Setenv("OBIT_GUARD_RM", "1")
	t.Setenv("OBIT_DISABLED", "0")
	t.Setenv("OBIT_HOOK_AUDIT", "1")
	for _, cmd := range []string{"rm -rf build", "rm -rf build && npm run build"} {
		home := t.TempDir()
		calls = 0
		got, err := guardDelete(home, Event{Shell: guardrm.Bash, Cwd: "/mnt/c/repo", Command: cmd})
		if err != nil || got != "" || calls != 1 {
			t.Fatalf("%q: decision=%q err=%v calls=%d", cmd, got, err, calls)
		}
		data, err := os.ReadFile(filepath.Join(home, "delete-guard.jsonl"))
		var event guardrm.AuditEvent
		if err != nil || json.Unmarshal(data, &event) != nil || event.Kind != "skipped" || event.Reason != "executable is not accessible through WSL interop" {
			t.Fatalf("%q: receipt=%s err=%v", cmd, data, err)
		}
	}
}

func TestDeleteGuardExecutablePATH(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the hook test binary under the obit executable name")
	}
	if os.Getenv("OBIT_TEST_GUARD_EXECUTABLE") != "1" {
		runGuardExecutableTest(t)
		return
	}
	t.Chdir(t.TempDir())
	t.Setenv("PATHEXT", ".EXE")
	t.Setenv("OBIT_GUARD_RM", "1")
	t.Setenv("OBIT_DISABLED", "0")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	selfDir := filepath.Dir(self)
	otherDir, emptyDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(otherDir, "obit.exe"), []byte("another executable"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		bare       bool
	}{
		{"same", selfDir + string(os.PathListSeparator) + otherDir, true},
		{"case", strings.ToUpper(selfDir), true},
		{"different", otherDir + string(os.PathListSeparator) + selfDir, false},
		{"missing", emptyDir, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", tc.path)
			assertGuardPATHSuggestion(t, tc.bare)
		})
	}
	t.Run("short-name", func(t *testing.T) {
		t.Setenv("PATH", guardShortPath(t, selfDir))
		assertGuardPATHSuggestion(t, true)
	})
	t.Run("wsl", func(t *testing.T) {
		t.Setenv("PATH", selfDir)
		real, err := filepath.EvalSymlinks(self)
		if err != nil {
			t.Fatal(err)
		}
		want := deleteReason(WSLExecutable(real)+" rm -rf build", "")
		got, err := guardDelete(t.TempDir(), Event{Shell: guardrm.Bash, Cwd: "/mnt/c/repo", Command: "rm -rf build"})
		if err != nil || got != want {
			t.Fatalf("WSL executable changed: got %q, %v; want %q", got, err, want)
		}
	})
}

func TestDeleteGuardPATHIdentity(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATHEXT", ".EXE")
	selfDir, otherDir := t.TempDir(), t.TempDir()
	self := filepath.Join(selfDir, "obit.exe")
	for _, path := range []string{self, filepath.Join(otherDir, "obit.exe")} {
		if err := os.WriteFile(path, []byte("same contents, distinct files"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, path, self string
		want             bool
	}{
		{"same", selfDir, self, true},
		{"case", strings.ToUpper(selfDir), strings.ToLower(self), true},
		{"different", otherDir + string(os.PathListSeparator) + selfDir, self, false},
		{"missing", t.TempDir(), self, false},
		{"self-missing", selfDir, filepath.Join(selfDir, "missing.exe"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", tc.path)
			if got := obitOnPATHIsSelf(tc.self); got != tc.want {
				t.Fatalf("PATH identity: got %v, want %v", got, tc.want)
			}
		})
	}
	t.Run("short-name", func(t *testing.T) {
		t.Setenv("PATH", guardShortPath(t, selfDir))
		if !obitOnPATHIsSelf(self) {
			t.Fatal("short PATH did not resolve to the same executable")
		}
	})
	t.Run("relative", func(t *testing.T) {
		t.Chdir(selfDir)
		t.Setenv("PATH", ".")
		if obitOnPATHIsSelf(self) {
			t.Fatal("relative executable lookup accepted")
		}
	})
}

func guardShortPath(t *testing.T, path string) string {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 32768)
	n, err := windows.GetShortPathName(name, &buf[0], uint32(len(buf)))
	if err != nil || n >= uint32(len(buf)) {
		t.Fatalf("short path: size=%d, error=%v", n, err)
	}
	short := windows.UTF16ToString(buf[:n])
	if strings.EqualFold(short, path) {
		t.Skip("volume does not provide an 8.3 alias")
	}
	return short
}

func runGuardExecutableTest(t *testing.T) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "obit.exe")
	testenv.WriteExecutable(t, binary, data)
	cmd := exec.Command(binary, "-test.run=^TestDeleteGuardExecutablePATH$", "-test.v")
	cmd.Env = append(os.Environ(), "OBIT_TEST_GUARD_EXECUTABLE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("executable PATH subprocess: %s %v", out, err)
	}
}

func assertGuardPATHSuggestion(t *testing.T, bare bool) {
	t.Helper()
	for _, tc := range []struct {
		shell         guardrm.Shell
		command, want string
	}{
		{guardrm.Bash, "rm -rf build", "rm -rf build"},
		{guardrm.PowerShell, "rm -Recurse -Force build", "remove-item -Recurse -Force build"},
	} {
		t.Run(string(tc.shell), func(t *testing.T) {
			executable := expectedGuardExecutable(t, tc.shell)
			if bare {
				executable = "obit"
			}
			want := "Obituary's delete guard is on: `" + executable + " " + tc.want + "` provides restorable deletion; `obit resurrect` restores graveyard entries."
			got, err := guardDelete(t.TempDir(), Event{Shell: tc.shell, Cwd: t.TempDir(), Command: tc.command})
			if err != nil || got != want {
				t.Fatalf("PATH executable denial: got %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestPreToolUseDeny(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		for _, source := range []string{"rm -rf build", "rm -f *.log"} {
			t.Run(agent+"/"+source, func(t *testing.T) {
				home := t.TempDir()
				// A broken ledger and no Git on PATH must not affect PreToolUse.
				os.WriteFile(filepath.Join(home, "store.json"), []byte("broken"), 0o600)
				t.Setenv("PATH", "")
				t.Setenv("OBIT_GUARD_RM", "1")
				e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}
				tool, key, run := "Bash", "command", Claude
				if agent == "codex" {
					tool, key, run = "local_shell", "command", Codex
				}
				var command any = source
				if agent == "codex" {
					command = []string{"bash", "-c", source}
				}
				data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": t.TempDir(), "tool_name": tool, "tool_input": map[string]any{key: command}})
				var out bytes.Buffer
				run(e, bytes.NewReader(data), &out, nil)
				var got map[string]map[string]string
				if err := json.Unmarshal(out.Bytes(), &got); err != nil {
					t.Fatalf("deny JSON: %q %v", out.String(), err)
				}
				h := got["hookSpecificOutput"]
				want := "Obituary's delete guard is on: `" + expectedGuardExecutable(t, guardrm.Bash) + " " + source + "` provides restorable deletion; `obit resurrect` restores graveyard entries."
				if len(got) != 1 || len(h) != 3 || h["hookEventName"] != "PreToolUse" || h["permissionDecision"] != "deny" || h["permissionDecisionReason"] != want {
					t.Fatalf("deny contract: %s", out.String())
				}
			})
		}
	}
}

func TestDeletePowerShellStaticCommands(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		for _, tc := range []struct{ name, command, want string }{
			{"prefixes", `Remove-Item build -r -fo`, `remove-item build -r -fo`},
			{"alias-prefixes", `rm -li 'build dir' -rec -for`, `remove-item -li 'build dir' -rec -for`},
			{"ambiguous-prefix", `Remove-Item build -f`, noEquivalent},
			{"preview-prefix", `Remove-Item build -what`, ""},
			{"git-clean", `git clean -fdx`, `git-clean -fdx`},
			{"git-exclude", `git clean -fd -e '*.log' -- 'build dir'`, `git-clean -fd -e '*.log' -- 'build dir'`},
			{"git-preview", `git clean -ndx`, ""},
			{"git-dynamic", `git clean -fd -- "$target"`, noEquivalent},
			{"git-quotes", `git clean -fd -- 'a''b'`, noEquivalent},
		} {
			t.Run(agent+"/"+tc.name, func(t *testing.T) {
				// PreToolUse must still work without Git on PATH.
				t.Setenv("PATH", "")
				tool := "PowerShell"
				input := map[string]any{"command": tc.command}
				if agent == "codex" {
					tool = "exec_command"
					input = map[string]any{"cmd": tc.command, "shell": "pwsh"}
				}
				want := tc.want
				if want != "" && want != noEquivalent {
					want = expectedGuardExecutable(t, guardrm.PowerShell) + " " + want
				}
				if got := guardSuggestion(t, agent, `C:\repo`, tool, input); got != want {
					t.Fatalf("PowerShell deny contract: got %q, want %q", got, want)
				}
			})
		}
	}
}

func TestDeleteDeclaredShellCommands(t *testing.T) {
	t.Setenv("PATH", "")
	for _, tc := range []struct {
		shell         guardrm.Shell
		command, want string
	}{
		{guardrm.Bash, `rm -- “a b”`, noEquivalent},
		{guardrm.Bash, `rm -- ‘a b’`, noEquivalent},
		{guardrm.Bash, `git clean -fd -- “a b”`, noEquivalent},
		{guardrm.PowerShell, `git clean -fdx`, `git-clean -fdx`},
		{guardrm.PowerShell, `git clean -ndx`, ""},
		{guardrm.PowerShell, `git clean -fd -- .\build`, noEquivalent},
		{guardrm.PowerShell, `rm build -r -fo`, `remove-item build -r -fo`},
		// A declaration may name the wrong shell: both readings count.
		{guardrm.Bash, `Remove-Item -LiteralPath build`, noEquivalent},
		{guardrm.PowerShell, `echo 'rm -rf build'`, ""},
	} {
		t.Run(string(tc.shell)+"/"+tc.command, func(t *testing.T) {
			got, err := guardDelete(t.TempDir(), Event{Shell: tc.shell, ShellDeclared: true, Cwd: `C:\repo`, Command: tc.command})
			want := tc.want
			if want == noEquivalent && strings.Contains(got, "no exact obit equivalent applies") {
				want = got
			} else if want != "" && want != noEquivalent {
				want = deleteReason(expectedGuardExecutable(t, tc.shell)+" "+want, "")
			}
			if err != nil || got != want {
				t.Fatalf("declared shell denial: %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestCodexShellInputs(t *testing.T) {
	t.Parallel()
	// Native tool shapes from upstream ExecCommandArgs / LocalShellExecAction;
	// these are protocol fixtures, not an authenticated-agent capture.
	for _, name := range []string{"codex-exec-command.json", "codex-local-shell.json"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}}
		var out bytes.Buffer
		Codex(e, bytes.NewReader(data), &out, nil)
		want := "`" + expectedGuardExecutable(t, guardrm.Bash) + " rm -rf build`"
		if name == "codex-exec-command.json" {
			want = "`" + expectedGuardExecutable(t, guardrm.PowerShell) + " remove-item -Recurse -Force build`"
		}
		var response claudeOutput
		if json.Unmarshal(out.Bytes(), &response) != nil || response.HookSpecificOutput.PermissionDecision != "deny" || !strings.Contains(response.HookSpecificOutput.PermissionDecisionReason, want) {
			t.Fatalf("%s: %s", name, out.String())
		}
	}
	for _, tc := range []struct {
		tool  string
		input map[string]any
		want  string
	}{
		{"Bash", map[string]any{"command": "Remove-Item -Recurse -Force build", "shell": "bash"}, ""},
		{"shell_command", map[string]any{"command": "rm -rf build"}, ""},
		{"shell_command", map[string]any{"command": "rm -rf build", "shell": "bash"}, expectedGuardExecutable(t, guardrm.Bash) + " rm -rf build"},
		{"local_shell", map[string]any{"command": []string{"pwsh.exe", "-NoProfile", "-Command", "ri -LiteralPath 'a[1]'"}}, noEquivalent},
		{"local_shell", map[string]any{"command": []string{"rm", "-rf", "build"}}, ""},
		{"local_shell", map[string]any{"command": []string{"bash", "-c", "rm x", "extra"}}, ""},
		{"local_shell", map[string]any{"command": []string{"cmd.exe", "/c", "del /s /q build"}}, ""},
		{"exec_command", map[string]any{"cmd": "echo 'rm -rf build'", "shell": "bash"}, ""},
		{"exec_command", map[string]any{"cmd": "rm -rf build", "tty": true, "shell": "bash"}, ""},
		{"exec_command", map[string]any{"cmd": "rm x; git -C somewhere clean -fd", "shell": "bash"}, noEquivalent},
		{"exec_command", map[string]any{"cmd": "rm x; echo $(rm y)", "shell": "bash"}, noEquivalent},
		{"apply_patch", map[string]any{"command": "rm -rf build", "shell": "bash"}, ""},
	} {
		if got := guardSuggestion(t, "codex", `C:\repo`, tc.tool, tc.input); got != tc.want {
			t.Errorf("%s %v: got %q, want %q", tc.tool, tc.input, got, tc.want)
		}
	}
}

func BenchmarkPreToolUse(b *testing.B) {
	b.Setenv("OBIT_HOOK_AUDIT", "0")
	b.Setenv("OBIT_GUARD_RM", "1")
	b.Setenv("OBIT_DISABLED", "0")
	for _, agent := range []string{"claude", "codex"} {
		for _, command := range []string{"git status --short", "rm -rf build", "rm -f *.log"} {
			b.Run(agent+"/"+command, func(b *testing.B) {
				e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: b.TempDir()}}}
				tool, key, run := "Bash", "command", Claude
				if agent == "codex" {
					tool, key, run = "exec_command", "cmd", Codex
				}
				data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": b.TempDir(), "tool_name": tool, "tool_input": map[string]string{key: command, "shell": "bash"}})
				b.ReportAllocs()
				for b.Loop() {
					run(e, bytes.NewReader(data), io.Discard, nil)
				}
			})
		}
	}
}

// Commands outside the equivalent subset are still literal deletions.
func TestDeleteUnsupportedBashDenied(t *testing.T) {
	t.Parallel()
	for _, agent := range []string{"claude", "codex"} {
		tool, key := "Bash", "command"
		if agent == "codex" {
			tool, key = "exec_command", "cmd"
		}
		for _, command := range []string{
			`hash -p /usr/bin/printf rm; rm keep.txt`,
			`trap '/usr/bin/rm -rf backup' ERR; rm -r repo`,
			`npm run build && rm -rf dist`, `cd "$DIR" && rm keep`,
			`PREVIEW=-ndx; git clean $PREVIEW`, `git clean $PREVIEW`, `rm "$HELP"`,
			"git\rclean -fdx", `rmdir empty/.`, `rmdir empty/..`,
		} {
			t.Run(agent+"/"+command, func(t *testing.T) {
				if got := guardSuggestion(t, agent, `C:\work`, tool, map[string]any{key: command, "shell": "bash"}); got != noEquivalent {
					t.Fatalf("unsupported Bash deletion: got %q, want a denial without equivalent", got)
				}
			})
		}
	}
}

func TestDeleteReview5MainScenarios(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, command string }{
		{"claude-rm", "rm -rf build"},
		{"claude-rm-semicolon", "rm -rf build;"},
		{"claude-cd-rm", "cd x && rm -rf dist"},
		{"claude-cd-rm-semicolon", "cd x && rm -rf dist;"},
		{"claude-multiple", "rm -rf node_modules dist"},
		{"claude-git-clean", "git clean -fdx"},
		{"claude-rm-glob", "rm -f *.log"},
		{"claude-rm-glob-5001", "rm -f *.log"},
		{"claude-rm-quoted-glob", `rm -f '*.log'`},
		{"claude-rm-double-quoted-glob", `rm -f "*.log"`},
		{"claude-git-clean-exclude", `git clean -fdx -e '*.log'`},
		{"claude-rm-newline", "rm -rf build\n"},
		{"claude-cd-newline-rm", "cd x &&\nrm -rf dist"},
		{"claude-rm-parent", "rm -rf ../dist"},
		{"claude-rm-inner-parent", "rm -rf ./build/../dist"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if testing.Short() && tc.name == "claude-rm-glob-5001" {
				t.Skip("creates thousands of real glob candidates")
			}
			t.Parallel()
			cwd := t.TempDir()
			if tc.name == "claude-rm-glob-5001" {
				for i := range 5001 {
					if err := os.WriteFile(filepath.Join(cwd, fmt.Sprintf("file-%05d.log", i)), nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			want := strings.Replace(tc.command, "rm ", expectedGuardExecutable(t, guardrm.Bash)+" rm ", 1)
			if strings.HasPrefix(tc.command, "git clean") {
				want = strings.Replace(tc.command, "git clean", expectedGuardExecutable(t, guardrm.Bash)+" git-clean", 1)
			}
			if got := guardSuggestion(t, "claude", cwd, "Bash", map[string]any{"command": tc.command}); got != want {
				t.Fatalf("main scenario: got %q, want %q", got, want)
			}
		})
	}
	for _, tc := range []struct{ name, cwd, workdir, command, shell string }{
		{"codex-wsl", "/mnt/c/repo", "", "rm -rf build", ""},
		{"codex-wsl-relative", "/mnt/c/repo", ".", "rm -rf build", ""},
		{"codex-powershell", `C:\repo`, "", `Remove-Item -Recurse -Force .\build`, "powershell.exe"},
		{"codex-powershell-relative", `C:\repo`, ".", `Remove-Item -Recurse -Force .\build`, "powershell.exe"},
		{"codex-powershell-semicolon", `C:\repo`, "", `Remove-Item -Recurse -Force .\build;`, "powershell.exe"},
		{"codex-powershell-lf", `C:\repo`, "", "Remove-Item -Recurse -Force .\\build\n", "powershell.exe"},
		{"codex-powershell-leading-lf", `C:\repo`, "", "\nRemove-Item -Recurse -Force .\\build", "powershell.exe"},
		{"codex-powershell-leading-comment", `C:\repo`, "", "# cleanup\nRemove-Item -Recurse -Force .\\build", "powershell.exe"},
		{"codex-powershell-block-comment", `C:\repo`, "", "<# cleanup\n #>\nRemove-Item -Recurse -Force .\\build", "powershell.exe"},
		{"codex-powershell-crlf", `C:\repo`, "", "Remove-Item -Recurse -Force .\\build\r\n", "powershell.exe"},
		{"codex-powershell-semicolon-newline", `C:\repo`, "", "Remove-Item -Recurse -Force .\\build;\n", "powershell.exe"},
		{"codex-powershell-drive-slash", `C:\repo`, "", `Remove-Item -Recurse -Force 'D:/repo/build'`, "powershell.exe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want := strings.Replace(tc.command, "Remove-Item", expectedGuardExecutable(t, guardrm.PowerShell)+" remove-item", 1)
			if strings.HasPrefix(tc.cwd, "/") {
				// The executable must use WSL interop spelling, even for workdir=".".
				self, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				self, err = filepath.EvalSymlinks(self)
				if err != nil {
					t.Fatal(err)
				}
				want = WSLExecutable(self) + " rm -rf build"
			}
			got := guardSuggestion(t, "codex", tc.cwd, "exec_command", map[string]any{"cmd": tc.command, "workdir": tc.workdir, "shell": tc.shell})
			if got != want {
				t.Fatalf("main scenario: got %q, want %q", got, want)
			}
		})
	}
	for _, tc := range []struct{ name, command string }{
		{"codex-powershell-double-quote", `Remove-Item -LiteralPath "keep"".txt"`},
		{"codex-powershell-single-quote", `Remove-Item -LiteralPath 'keep''.txt'`},
		{"codex-powershell-middle-newline", "Remove-Item build\nWrite-Output done"},
		{"codex-powershell-wildcard", `Remove-Item -Path '*.log'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := guardSuggestion(t, "codex", `C:\repo`, "exec_command", map[string]any{"cmd": tc.command, "shell": "powershell.exe"}); got != noEquivalent {
				t.Fatalf("unsupported main scenario must be denied without an equivalent: %s", got)
			}
		})
	}
}

func TestDeleteUncertainSyntax(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		`rm a,b`, `rm 'a'`, `rm "a b"`, `rm a\b`, `rm a?`, `rm a*`, `rm a[1]`,
		`rm $a`, `rm ../keep`, `rm a/../keep`, `rm /tmp/keep`, `rm -Path a`,
		`rm -Recurse a`, `rm -d a`, `rm -v a`, `rm -- a`, `rmdir -v a`,
		`del a`, `ri a`, `rd a`, `erase a`, `git clean -fd`, `FOO=1 rm a`,
		`Write-Output “说明; rm x;结束”`,
	} {
		t.Run(command, func(t *testing.T) {
			if got := guardSuggestion(t, "codex", `C:\work`, "exec_command", map[string]any{"cmd": command}); got != "" {
				t.Fatalf("ambiguous command denied as %q", got)
			}
		})
	}
	for _, command := range []string{`rm build`, `rm -r build`, `rm -f build`, `rm -rf build`, `rm -fr build`, `rm -R build`, `rm --recursive --force ./build`, `rmdir empty`, `Remove-Item build`} {
		if got := guardSuggestion(t, "codex", `C:\work`, "exec_command", map[string]any{"cmd": command}); got != "" {
			t.Errorf("unknown shell must pass through: %q -> %q", command, got)
		}
	}
}

func TestGitRmPassesThrough(t *testing.T) {
	t.Parallel()
	for _, agent := range []string{"claude", "codex"} {
		for _, command := range []string{"git rm x", "git rm --cached x", "git rm -rf x"} {
			if got := guardSuggestion(t, agent, `C:\repo`, "Bash", map[string]any{"command": command, "shell": "bash"}); got != "" {
				t.Errorf("git index operation denied: %s", got)
			}
		}
	}
}

func TestPreToolUseAuditAndFailures(t *testing.T) {
	home := t.TempDir()
	e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}
	run := func(command string) string {
		data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]string{"command": command}})
		var out bytes.Buffer
		Claude(e, bytes.NewReader(data), &out, nil)
		return out.String()
	}
	if run("rm -- '中文 空格'") == "" {
		t.Fatal("expected denial")
	}
	counts, err := guardrm.ReadCounts(home)
	if err != nil || counts.Denied != 1 {
		t.Fatalf("denial not counted: %+v %v", counts, err)
	}
	t.Setenv("OBIT_HOOK_AUDIT", "1")
	if run("sudo rm x") != "" {
		t.Fatal("complex command denied")
	}
	data, err := os.ReadFile(filepath.Join(home, "delete-guard.jsonl"))
	if err != nil || !bytes.Contains(data, []byte(`"kind":"skipped"`)) || !bytes.Contains(data, []byte(expectedGuardExecutable(t, guardrm.Bash)+" rm -- '中文 空格'")) {
		t.Fatalf("audit: %s %v", data, err)
	}
	if got := run("rm " + strings.Repeat("x", 2100)); !strings.Contains(got, `"permissionDecision":"deny"`) {
		t.Fatal("long explanation revoked denial")
	}
	// Neither the audit nor hook.log can be written here; denial must survive.
	bad := filepath.Join(home, "not-a-directory")
	if err := os.WriteFile(bad, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.Svc.Store.Home = bad
	if got := run("rm x"); !strings.Contains(got, `"permissionDecision":"deny"`) {
		t.Fatalf("audit/log failure revoked denial: %s", got)
	}
}

func TestPreToolUseAuditFailureStillDenies(t *testing.T) {
	t.Parallel()
	for _, agent := range []string{"claude", "codex"} {
		for _, failure := range []string{"read-only", "exclusive-open"} {
			t.Run(agent+"/"+failure, func(t *testing.T) {
				t.Parallel()
				home := t.TempDir()
				audit := filepath.Join(home, "delete-guard.jsonl")
				if err := os.WriteFile(audit, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				if failure == "read-only" {
					if err := os.Chmod(audit, 0o400); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := os.Chmod(audit, 0o600); err != nil {
							t.Error(err)
						}
					})
				} else {
					path, err := windows.UTF16PtrFromString(audit)
					if err != nil {
						t.Fatal(err)
					}
					handle, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { windows.CloseHandle(handle) })
				}
				// Prove the real append fails, rather than relying on permissions
				// that the current Windows account might be able to bypass.
				if err := guardrm.Record(home, guardrm.AuditEvent{Kind: "denied"}); err == nil {
					t.Fatal("fixture did not prevent audit append")
				}
				e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}
				tool, key, run := "Bash", "command", Claude
				if agent == "codex" {
					tool, key, run = "exec_command", "cmd", Codex
				}
				data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": t.TempDir(), "tool_name": tool, "tool_input": map[string]string{key: "rm -f keep.log", "shell": "bash"}})
				var out bytes.Buffer
				run(e, bytes.NewReader(data), &out, nil)
				var response claudeOutput
				want := "`" + expectedGuardExecutable(t, guardrm.Bash) + " rm -f keep.log`"
				if json.Unmarshal(out.Bytes(), &response) != nil || response.HookSpecificOutput.PermissionDecision != "deny" || !strings.Contains(response.HookSpecificOutput.PermissionDecisionReason, want) {
					t.Errorf("audit failure revoked complete deny: %s", out.String())
				}
				if log, err := os.ReadFile(filepath.Join(home, "hook.log")); err != nil || !bytes.Contains(log, []byte("delete-guard.jsonl")) {
					t.Errorf("audit failure was not logged: %s %v", log, err)
				}
			})
		}
	}
}

func TestPreToolUseDisabled(t *testing.T) {
	for _, setting := range []struct{ key, value string }{{"OBIT_GUARD_RM", "0"}, {"OBIT_DISABLED", "1"}} {
		t.Run(setting.key, func(t *testing.T) {
			for _, agent := range []string{"claude", "codex"} {
				t.Run(agent, func(t *testing.T) {
					t.Setenv("OBIT_GUARD_RM", "1")
					t.Setenv("OBIT_DISABLED", "0")
					e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}}
					tool, key, run := "Bash", "command", Claude
					if agent == "codex" {
						tool, key, run = "exec_command", "cmd", Codex
					}
					data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": `C:\repo`, "tool_name": tool, "tool_input": map[string]string{key: "rm -rf build", "shell": "bash"}})
					var out bytes.Buffer
					run(e, bytes.NewReader(data), &out, nil)
					var response claudeOutput
					if json.Unmarshal(out.Bytes(), &response) != nil || response.HookSpecificOutput.PermissionDecision != "deny" {
						t.Fatalf("enabled control must deny the same payload: %s", out.String())
					}
					t.Setenv(setting.key, setting.value)
					out.Reset()
					run(e, bytes.NewReader(data), &out, nil)
					if out.Len() != 0 {
						t.Fatalf("disabled guard: %s", out.String())
					}
				})
			}
		})
	}
}

func TestDeleteSkippedScopeAudited(t *testing.T) {
	t.Setenv("OBIT_HOOK_AUDIT", "1")
	for _, tc := range []struct{ cwd, command, shell string }{
		{"/home/me/work", "rm build", "bash"},
		{"/mnt/c/work", "rm a,b", "pwsh"},
		{`C:\work`, "rm a,b", ""},
		{`C:\work`, "rm build", "cmd.exe"},
		{`C:\work`, "echo rm -rf build", "bash"},
	} {
		t.Run(tc.cwd+tc.command, func(t *testing.T) {
			home := t.TempDir()
			e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}
			data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": tc.cwd, "tool_name": "exec_command", "tool_input": map[string]string{"cmd": tc.command, "shell": tc.shell}})
			var out bytes.Buffer
			Codex(e, bytes.NewReader(data), &out, nil)
			if out.Len() != 0 {
				t.Fatalf("skipped command denied: %s", out.String())
			}
			data, err := os.ReadFile(filepath.Join(home, "delete-guard.jsonl"))
			var event guardrm.AuditEvent
			if err != nil || json.Unmarshal(data, &event) != nil || event.Kind != "skipped" || event.Command != tc.command || event.Reason == "" {
				t.Fatalf("missing skip receipt: %s %v", data, err)
			}
		})
	}
}

func TestDeleteUnknownShellAudit(t *testing.T) {
	t.Setenv("OBIT_HOOK_AUDIT", "1")
	for _, command := range []string{"rm -rf build", "rmdir empty", `Remove-Item -Recurse -Force .\build`} {
		home := t.TempDir()
		e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}
		payload, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": `C:\work`, "tool_name": "exec_command", "tool_input": map[string]string{"cmd": command}})
		var out bytes.Buffer
		Codex(e, bytes.NewReader(payload), &out, nil)
		data, err := os.ReadFile(filepath.Join(home, "delete-guard.jsonl"))
		var event guardrm.AuditEvent
		if err != nil || json.Unmarshal(data, &event) != nil || out.Len() != 0 || event.Kind != "skipped" || event.Reason != "unknown shell" {
			t.Errorf("unknown shell not passed through with an audit reason: %s %s %v", out.String(), data, err)
		}
	}
}

func TestPreToolUseGlobScanDeadline(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository or child process")
	}
	if os.Getenv("OBIT_TEST_GLOB_DEADLINE") != "1" {
		// Compile a slow ReadDir boundary, leaving the actual scan and hook
		// decisions intact. No wall-clock race or production test switch.
		root, err := filepath.Abs("../..")
		if err != nil {
			t.Fatal(err)
		}
		original := filepath.Join(root, "internal/guardrm/glob.go")
		source, err := os.ReadFile(original)
		from := "scanLeadingGlob(f.ReadDir, func() time.Duration { return time.Since(started) })"
		to := `scanLeadingGlob(func(n int) ([]os.DirEntry, error) {
			entries, err := f.ReadDir(n)
			started = 50 * time.Millisecond
			return entries, err
		}, func() time.Duration { return started })`
		if err != nil || strings.Count(string(source), from) != 1 {
			t.Fatalf("scan clock fixture target: %v", err)
		}
		scratch := t.TempDir()
		altered := filepath.Join(scratch, "slow_scan.go")
		slow := strings.Replace(string(source), "started := time.Now()", "started := time.Duration(0)", 1)
		if err := os.WriteFile(altered, []byte(strings.Replace(slow, from, to, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(map[string]any{"Replace": map[string]string{original: altered}})
		overlay := filepath.Join(scratch, "overlay.json")
		if err := os.WriteFile(overlay, data, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("go", "test", "-overlay", overlay, "./internal/hook", "-run", "^TestPreToolUseGlobScanDeadline$", "-count=1")
		cmd.Dir = root
		cmd.Env = append(append(os.Environ(), testenv.MutantGoEnv(t)...), "OBIT_TEST_GLOB_DEADLINE=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("hook with expired scan deadline: %s %v", out, err)
		}
		return
	}
	for _, dash := range []bool{false, true} {
		t.Run(fmt.Sprint(dash), func(t *testing.T) {
			cwd := t.TempDir()
			name := "keep.log"
			if dash {
				name = "-i"
			}
			if err := os.WriteFile(filepath.Join(cwd, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			for _, agent := range []string{"claude", "codex"} {
				tool, key := "Bash", "command"
				if agent == "codex" {
					tool, key = "exec_command", "cmd"
				}
				for _, command := range []string{"rm -rf *", "rmdir *", "git clean -fdx *"} {
					got := guardSuggestion(t, agent, cwd, tool, map[string]any{key: command, "shell": "bash"})
					if got == "" || (got == noEquivalent) != dash {
						t.Errorf("%s %s: dash=%v, suggestion=%q", agent, command, dash, got)
					}
				}
			}
		})
	}
}

func TestDeleteReview6GlobScope(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"clean", "dash-file", "dash-directory", "missing", "not-directory"} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			cwd := t.TempDir()
			switch state {
			case "dash-file":
				if err := os.WriteFile(filepath.Join(cwd, "-n"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			case "dash-directory":
				if err := os.Mkdir(filepath.Join(cwd, "-i"), 0o700); err != nil {
					t.Fatal(err)
				}
			case "missing", "not-directory":
				cwd = filepath.Join(cwd, "absent")
				if state == "not-directory" {
					if err := os.WriteFile(cwd, nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, command := range []string{"rm -f *.log", "rm * ?n [-a]*", "rmdir *", "git clean -fdx *"} {
				want := noEquivalent
				if state != "dash-file" && state != "dash-directory" {
					want = expectedGuardExecutable(t, guardrm.Bash) + " " + strings.Replace(command, "git clean", "git-clean", 1)
				}
				if got := guardSuggestion(t, "claude", cwd, "Bash", map[string]any{"command": command}); got != want {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}
			for _, command := range []string{`rm -f '*.log'`, `rm -f "*.log"`, `rm -f \*.log`, `git clean -fdx -e '*.log'`, `rm -- *.log`} {
				want := expectedGuardExecutable(t, guardrm.Bash) + " " + strings.Replace(command, "git clean", "git-clean", 1)
				if got := guardSuggestion(t, "claude", cwd, "Bash", map[string]any{"command": command}); got != want {
					t.Errorf("literal/option-terminated glob %s: got %q, want %q", command, got, want)
				}
			}
			for _, command := range []string{`rm -rf */build`, `rm -rf ?/build`, `rm -rf [ab]/build`, `cd x && rm *`} {
				if got := guardSuggestion(t, "claude", cwd, "Bash", map[string]any{"command": command}); got != noEquivalent {
					t.Errorf("uninspected glob location: %s -> %s", command, got)
				}
			}
		})
	}
}

func TestDeleteReview6UnsafePaths(t *testing.T) {
	t.Parallel()
	for _, command := range []string{`rm -rf /tmp/build`, `rmdir /c/empty`, `git clean -fdx /c/build`, `rm -rf -- '/c/build'`, `rm -rf //server/share/build`} {
		if got := guardSuggestion(t, "claude", t.TempDir(), "Bash", map[string]any{"command": command}); got != noEquivalent {
			t.Errorf("ambiguous POSIX path: %s -> %s", command, got)
		}
	}
	for _, command := range []string{`Remove-Item -LiteralPath 'keep"".txt'`, `Remove-Item 'keep".txt'`, `Remove-Item -Path 'keep"".txt'`} {
		if got := guardSuggestion(t, "codex", t.TempDir(), "exec_command", map[string]any{"cmd": command, "shell": "powershell.exe"}); got != noEquivalent {
			t.Errorf("PowerShell native quoting changes path: %s -> %s", command, got)
		}
	}
}

func TestPreToolUseLongCommandStillDenies(t *testing.T) {
	if testing.Short() {
		t.Skip("exercises shell parsing and audit output with a very large command")
	}
	t.Parallel()
	paths := make([]string, 400)
	for i := range paths {
		paths[i] = fmt.Sprintf("out%04d", i)
	}
	for _, agent := range []string{"claude", "codex"} {
		for _, name := range []string{"rm", "rmdir", "git clean"} {
			t.Run(agent+"/"+name, func(t *testing.T) {
				cwd, home := t.TempDir(), t.TempDir()
				for _, path := range paths {
					if err := os.Mkdir(filepath.Join(cwd, path), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				command := name + " " + strings.Join(paths, " ")
				if name == "rm" {
					command = "rm -rf " + strings.Join(paths, " ")
				}
				tool, key, run := "Bash", "command", Claude
				if agent == "codex" {
					tool, key, run = "exec_command", "cmd", Codex
				}
				data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": cwd, "tool_name": tool, "tool_input": map[string]string{key: command, "shell": "bash"}})
				var out bytes.Buffer
				run(&auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}, bytes.NewReader(data), &out, nil)
				var response claudeOutput
				if err := json.Unmarshal(out.Bytes(), &response); err != nil {
					t.Fatalf("long command lost deny: %q %v", out.String(), err)
				}
				h := response.HookSpecificOutput
				replacement := "obit " + strings.ReplaceAll(name, " ", "-")
				want := "Obituary's delete guard is on: the same command with `" + name + "` replaced by `" + replacement + "` via the installed executable (all other arguments unchanged) provides restorable deletion."
				if h.PermissionDecision != "deny" || h.PermissionDecisionReason != want || len(h.PermissionDecisionReason) > maxContext {
					t.Fatalf("long command deny contract: %s", out.String())
				}
				data, err := os.ReadFile(filepath.Join(home, "delete-guard.jsonl"))
				var receipt guardrm.AuditEvent
				if err != nil || json.Unmarshal(data, &receipt) != nil || receipt.Kind != "denied" || receipt.Command != command || !strings.HasSuffix(receipt.Equivalent, strings.Join(paths, " ")) {
					t.Fatalf("long denial receipt lost: %s %v", data, err)
				}
			})
		}
	}
	command := "# " + strings.Repeat("说明", 400) + "\nri -Recurse build"
	home := t.TempDir()
	reason, err := guardDelete(home, Event{Command: command, Cwd: t.TempDir(), Shell: guardrm.PowerShell})
	want := "Obituary's delete guard is on: the same command with `Remove-Item` replaced by `obit remove-item` via the installed executable (all other arguments unchanged) provides restorable deletion."
	if err != nil || reason != want || len(reason) > maxContext {
		t.Fatalf("long PowerShell denial: %q %v", reason, err)
	}
}

func TestPreToolUseSummaryNormalizesCommandNames(t *testing.T) {
	t.Parallel()
	padding := strings.Repeat(" ", 2000)
	for _, tc := range []struct {
		command, original, replacement, shell string
	}{
		{"rm" + padding + "-rf build", "rm", "rm", "bash"},
		{"rmdir" + padding + "build", "rmdir", "rmdir", "bash"},
		{"git" + padding + "clean -fdx " + strings.Repeat("x", 2000), "git clean", "git-clean", "bash"},
		{"ri" + padding + "-Recurse build", "Remove-Item", "remove-item", "pwsh"},
	} {
		for _, agent := range []string{"claude", "codex"} {
			if tc.shell == "pwsh" && agent == "claude" {
				continue // Claude's Bash tool does not run PowerShell source.
			}
			t.Run(agent+"/"+tc.original, func(t *testing.T) {
				home := t.TempDir()
				tool, key, run := "Bash", "command", Claude
				if agent == "codex" {
					tool, key, run = "exec_command", "cmd", Codex
				}
				data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": t.TempDir(), "tool_name": tool, "tool_input": map[string]string{key: tc.command, "shell": tc.shell}})
				var out bytes.Buffer
				run(&auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}, bytes.NewReader(data), &out, nil)
				var reply claudeOutput
				if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
					t.Fatalf("missing denial: %q %v", out.String(), err)
				}
				h := reply.HookSpecificOutput
				if h.PermissionDecision != "deny" || len(h.PermissionDecisionReason) > maxContext || !strings.Contains(h.PermissionDecisionReason, "`"+tc.original+"` replaced by `obit "+tc.replacement+"`") || !strings.Contains(h.PermissionDecisionReason, "all other arguments unchanged") {
					t.Errorf("normalized command mapping lost: %s", out.String())
				}
			})
		}
	}
}

func TestDeleteReasonStaysWithinByteBudget(t *testing.T) {
	t.Parallel()
	for _, size := range []int{maxContext - 1, maxContext, maxContext + 1} {
		reason := deleteReason(strings.Repeat("x", size), "the same command with `rm` replaced by `obit rm`")
		if len(reason) > maxContext || !strings.Contains(reason, "`obit rm`") {
			t.Errorf("oversized equivalent: %q", reason)
		}
	}
	reason := deleteReason(strings.Repeat("字", maxContext), strings.Repeat("字", maxContext))
	if len(reason) > maxContext || !strings.Contains(reason, "delete guard is on") {
		t.Fatalf("oversized executable revoked bounded reason: %q", reason)
	}
	ev := Event{Shell: guardrm.Bash, Command: "rm -rf /" + strings.Repeat("x", maxContext)}
	for _, tc := range []struct{ why, executable string }{
		{strings.Repeat("字", maxContext), "obit"},
		{"short", "'" + strings.Repeat("字", maxContext) + "'"},
	} {
		reason := deletionGuidance(ev, tc.why, func() string { return tc.executable })
		if len(reason) > maxContext || !strings.Contains(reason, "`rm` deletes permanently") || !strings.Contains(reason, "bury") {
			t.Errorf("oversized guidance: %q", reason)
		}
	}
}

func TestDeleteGuardDeniesDeletionWithoutEquivalent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ agent, tool, shell, command, deletion string }{
		{"claude", "Bash", "", "rm -rf build && npm run build", "rm"},
		{"claude", "Bash", "", "rm -rf node_modules package-lock.json && npm install", "rm"},
		{"claude", "Bash", "", `rm -rf "$OUT"/*`, "rm"},
		{"claude", "Bash", "", "rm -rf ~/scratch", "rm"},
		{"claude", "Bash", "", "rm -rf /c/Users/me/proj/build", "rm"},
		{"claude", "Bash", "", "rm -rf /tmp/x", "rm"},
		{"claude", "Bash", "", "rm -rf build 2>/dev/null", "rm"},
		{"claude", "Bash", "", "rm -rf build || true", "rm"},
		{"codex", "exec_command", "bash", "git clean -fdx && npm ci", "git clean"},
		{"claude", "PowerShell", "", "Remove-Item -Recurse -Force build; npm run build", "Remove-Item"},
		{"codex", "exec_command", "pwsh", "Remove-Item -Recurse -Force build -ErrorAction SilentlyContinue", "Remove-Item"},
	} {
		t.Run(tc.agent+"/"+tc.command, func(t *testing.T) {
			t.Parallel()
			cwd, home := t.TempDir(), t.TempDir()
			kept := filepath.Join(cwd, "build", "keep.txt")
			if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(kept, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			input := map[string]any{"command": tc.command}
			if tc.agent == "codex" {
				input = map[string]any{"cmd": tc.command, "shell": tc.shell}
			}
			data, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": cwd, "tool_name": tc.tool, "tool_input": input})
			var out bytes.Buffer
			Run(tc.agent, &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}, bytes.NewReader(data), &out, nil)
			var response claudeOutput
			if err := json.Unmarshal(out.Bytes(), &response); err != nil {
				t.Fatalf("no denial: %q %v", out.String(), err)
			}
			shell := guardrm.Bash
			if tc.tool == "PowerShell" || tc.shell == "pwsh" {
				shell = guardrm.PowerShell
			}
			executable := expectedGuardExecutable(t, shell)
			reason := response.HookSpecificOutput.PermissionDecisionReason
			if response.HookSpecificOutput.PermissionDecision != "deny" || len(reason) > maxContext ||
				!strings.Contains(reason, "`"+tc.deletion+"` deletes permanently and no exact obit equivalent applies") ||
				!strings.Contains(reason, "`"+executable+" bury <path>...`") || !strings.Contains(reason, "`"+executable+" git-clean`") {
				t.Fatalf("denial without equivalent: %s", out.String())
			}
			receipt, err := os.ReadFile(filepath.Join(home, "delete-guard.jsonl"))
			var event guardrm.AuditEvent
			if err != nil || json.Unmarshal(receipt, &event) != nil || event.Kind != "denied" || event.Command != tc.command || event.Equivalent != "" || event.Reason == "" {
				t.Fatalf("denial receipt: %s %v", receipt, err)
			}
			// Denying runs nothing: the operand is untouched.
			if data, err := os.ReadFile(kept); err != nil || string(data) != "keep" {
				t.Fatalf("operand changed: %q %v", data, err)
			}
		})
	}
	// Text, comments, arguments, previews and obit itself are not deletions.
	for _, tc := range []struct{ tool, command string }{
		{"Bash", `echo "rm -rf build"`}, {"Bash", "echo rm -rf build"}, {"Bash", "# rm -rf build"},
		{"Bash", `grep -rn "rm -rf" . && git log --grep clean`}, {"Bash", "cat <<'EOF'\nrm -rf build\nEOF"},
		{"Bash", "obit rm -rf build && npm run build"}, {"Bash", "git clean -n && npm ci"},
		{"PowerShell", "Write-Output 'Remove-Item build'; npm run build"}, {"PowerShell", "# Remove-Item build"},
	} {
		if got := guardSuggestion(t, "claude", t.TempDir(), tc.tool, map[string]any{"command": tc.command}); got != "" {
			t.Errorf("%s %q denied: %q", tc.tool, tc.command, got)
		}
	}
}

func TestDeleteGuardDiscoveredPaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool, command string
		deny          bool
	}{
		{"Bash", `find . -name x -delete`, true},
		{"Bash", `find . -exec rm -rf {} +`, true},
		{"Bash", `find . -exec rm {} \;`, true},
		{"Bash", `find . -print0 | xargs rm -rf`, true},
		{"Bash", `xargs -0 rm`, true},
		{"PowerShell", `Get-ChildItem *.log | Remove-Item`, true},
		{"Bash", `find . -name '*.go'`, false},
		{"Bash", `find . -type f -print`, false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			got := guardSuggestion(t, "claude", t.TempDir(), tc.tool, map[string]any{"command": tc.command})
			want := ""
			if tc.deny {
				want = noEquivalent
			}
			if got != want {
				t.Errorf("guard reply = %q, want %q", got, want)
			}
		})
	}
}

func TestDeleteWSLSafeRelativeOnly(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		`rm -f /mnt/c/work/missing/../keep.txt`, `rm -rf ../../d/data`,
		`rm build /mnt/c/keep.txt`, `rm ../keep`, `rm x/../keep`, `rm ~/keep`,
		`rm $file`, `rm build/*`, `rm prod?`, `rm a[1]`, `rm a\b`, `rm a,b`,
		`rm 'build'`, `rm "build"`, `rm C:/keep`, `rm ~name`,
		`FOO=1 rm build`, `GIT_DIR=/mnt/d/repo/.git git clean -fd`, `git clean -fd`,
		`cd /home/me; rm build`, `pushd /tmp; rm build`,
		`cd /mnt/d/work; rm build`, `cd x && rm build`, `cd; rmdir empty`,
	} {
		t.Run(command, func(t *testing.T) {
			if got := guardSuggestion(t, "codex", "/mnt/c/work", "exec_command", map[string]any{"cmd": command}); got != noEquivalent {
				t.Fatalf("WSL unsafe operand: got %q, want a denial without equivalent", got)
			}
		})
	}
	for _, command := range []string{`rm -rf build node_modules`, `rm ./build`, `rmdir empty`} {
		got := guardSuggestion(t, "codex", "/mnt/c/work", "exec_command", map[string]any{"cmd": command})
		if !strings.HasPrefix(got, "'/mnt/") || !strings.HasSuffix(got, " "+command) {
			t.Errorf("safe WSL arguments changed: %q -> %q", command, got)
		}
	}
	for _, cwd := range []string{"/mnt/c/work", "/home/me/work", "", "relative"} {
		for _, input := range []map[string]any{
			{"cmd": "rm a,b", "shell": "pwsh"},
			{"command": []string{"pwsh", "-Command", "rm a,b"}},
			{"cmd": "Remove-Item build", "shell": "pwsh"},
		} {
			if got := guardSuggestion(t, "codex", cwd, "local_shell", input); got != "" {
				t.Errorf("Linux PowerShell denied as %q", got)
			}
		}
	}
}

func TestDeletePowerShellLiteralScope(t *testing.T) {
	if testing.Short() {
		t.Skip("too slow for testing.Short")
	}

	t.Parallel()
	// Without an equivalent these are still denied in PowerShell; an unknown
	// shell passes everything.
	denied := []string{
		`Set-Location HKCU:\Software; Remove-Item -Recurse Demo`,
		`Remove-Item -Recurse -Path 'prod?'`, `Remove-Item -LiteralPath 'a,b'`,
		`Remove-Item a,b`, `Remove-Item a b`, `Remove-Item -Path a b`,
		`Remove-Item -Path 'build/*'`, `Remove-Item -LiteralPath 'a[1]'`,
		`Remove-Item -Path $path`, "Remove-Item -Path a`b", `Remove-Item -p a`,
		`Remove-Item -Force:$true a`, `Remove-Item -LiteralPath /mnt/c/keep.txt`,
		`Write-Output 'x' & Remove-Item a`,
		`. script.ps1; Remove-Item a`, `& script.ps1; Remove-Item a`,
	}
	passed := []string{`Write-Output “说明; rm x;结束”`, `Remove-Item -WhatIf a`}
	for _, provider := range []string{`HKCU:\Software\Demo`, `Env:Demo`, `function:Demo`, `Variable:Demo`, `Cert:Demo`, `X:Demo`, `FileSystem::C:\Demo`} {
		denied = append(denied, "Remove-Item -Recurse "+provider)
	}
	for _, location := range []string{"Set-Location", "sl", "cd", "chdir", "Push-Location", "pushd", "Pop-Location", "popd", "New-PSDrive", "SET-LOCATION"} {
		denied = append(denied, location+` HKCU:\Software; Remove-Item Demo`, `Remove-Item Demo; `+location+` HKCU:\Software`)
	}
	// PowerShell's own typographic quotes enclose a string; the rest do not.
	for _, quote := range []string{"“", "”", "‘", "’", "„", "‚"} {
		passed = append(passed, "Write-Output "+quote+"说明; rm x;结束"+quote)
	}
	for _, quote := range []string{"«", "»", "＂"} {
		denied = append(denied, "Write-Output "+quote+"说明; rm x;结束"+quote)
	}
	for _, shell := range []string{"", "pwsh"} {
		for _, command := range append(slices.Clone(denied), passed...) {
			t.Run(shell+"/"+command, func(t *testing.T) {
				want := ""
				if shell == "pwsh" && slices.Contains(denied, command) {
					want = noEquivalent
				}
				if got := guardSuggestion(t, "codex", `C:\work`, "exec_command", map[string]any{"cmd": command, "shell": shell}); got != want {
					t.Fatalf("unsupported PowerShell command: got %q, want %q", got, want)
				}
			})
		}
	}
	for _, alias := range []string{"Remove-Item", "ri", "del", "erase", "rd", "rmdir", "rm"} {
		command := alias + ` -Recurse -Force .\build`
		if got := guardSuggestion(t, "codex", `C:\work`, "exec_command", map[string]any{"cmd": command, "shell": "pwsh"}); got != expectedGuardExecutable(t, guardrm.PowerShell)+` remove-item -Recurse -Force .\build` {
			t.Errorf("explicit PowerShell: %q -> %q", command, got)
		}
	}
	for _, path := range []string{`'build dir'`, `C:\work\build`, `X:/Demo`} {
		command := "Remove-Item -LiteralPath " + path
		if got := guardSuggestion(t, "codex", `C:\work`, "exec_command", map[string]any{"cmd": command, "shell": "pwsh"}); got != expectedGuardExecutable(t, guardrm.PowerShell)+" remove-item -LiteralPath "+path {
			t.Errorf("literal path changed: %q -> %q", command, got)
		}
	}
	for _, command := range []string{`rm -rf build`, `cd x && rm -rf dist`} {
		want := strings.Replace(command, "rm ", expectedGuardExecutable(t, guardrm.Bash)+" rm ", 1)
		if got := guardSuggestion(t, "claude", `C:\work`, "Bash", map[string]any{"command": command}); got != want {
			t.Errorf("Claude Bash: %q -> %q", command, got)
		}
	}
}

func TestDeleteShellContext(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"ri x", "Remove-Item x", "del x", "rd x", "erase x"} {
		if got := guardSuggestion(t, "claude", `C:\repo`, "Bash", map[string]any{"command": command}); got != "" {
			t.Errorf("Bash non-deletion %q denied as %q", command, got)
		}
	}
	if got := guardSuggestion(t, "claude", `C:\repo`, "Bash", map[string]any{"command": "rm -Path x"}); got != noEquivalent {
		t.Errorf("Bash rm with PowerShell parameters: %q", got)
	}
	for _, alias := range []string{"rm", "del", "ri", "rd", "rmdir", "erase", "Remove-Item", "RM"} {
		if got := guardSuggestion(t, "codex", `C:\repo`, "exec_command", map[string]any{"cmd": alias + " x", "shell": "pwsh"}); got != expectedGuardExecutable(t, guardrm.PowerShell)+" remove-item x" {
			t.Errorf("PowerShell %s: %q", alias, got)
		}
	}
	for _, cwd := range []string{"", "relative"} {
		if got := guardSuggestion(t, "codex", cwd, "exec_command", map[string]any{"cmd": "rm -rf x"}); got != "" {
			t.Errorf("invalid or unknown shell (%s) denied: %s", cwd, got)
		}
	}
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"bash", "-lc", "rm -rf x"}, expectedGuardExecutable(t, guardrm.Bash) + " rm -rf x"},
		{[]string{"pwsh.exe", "-NoProfile", "-Command", "rm x"}, expectedGuardExecutable(t, guardrm.PowerShell) + " remove-item x"},
		{[]string{"powershell", "-Command", "rm -rf x"}, noEquivalent},
	} {
		if got := guardSuggestion(t, "codex", `C:\repo`, "local_shell", map[string]any{"command": tc.argv}); got != tc.want {
			t.Errorf("explicit shell %v: %q, want %q", tc.argv, got, tc.want)
		}
	}
}

func TestDeleteWSLContext(t *testing.T) {
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	wsl := "/mnt/" + strings.ToLower(self[:1]) + filepath.ToSlash(self[2:])
	for _, command := range []string{"rm x", "rmdir empty", "rm -rf build node_modules"} {
		got := guardSuggestion(t, "codex", "/mnt/c/repo", "exec_command", map[string]any{"cmd": command})
		if !strings.Contains(got, wsl) || !strings.Contains(got, strings.Replace(command, "git clean", "git-clean", 1)) {
			t.Errorf("WSL suggestion lacks interop executable: %q", got)
		}
	}
	for _, cwd := range []string{"/home/me/repo", "/tmp/repo", "~/repo"} {
		if got := guardSuggestion(t, "codex", cwd, "local_shell", map[string]any{"command": []string{"bash", "-c", "rm x"}}); got != "" {
			t.Errorf("WSL filesystem cwd denied: %s -> %s", cwd, got)
		}
	}
	for _, command := range []string{"rm /home/me/x", "rm /tmp/x", "rm ~/x", "rm '~name'", "rm /mnt/c/x /home/me/y", "git clean -f -- /tmp/x", "rmdir /var/tmp/x", "rm /mnt/c/../../home/x"} {
		if got := guardSuggestion(t, "codex", "/mnt/c/repo", "exec_command", map[string]any{"cmd": command}); got != noEquivalent {
			t.Errorf("WSL filesystem operand: %s -> %s, want a denial without equivalent", command, got)
		}
	}
	got := guardSuggestion(t, "codex", "/mnt/c/repo", "local_shell", map[string]any{"command": []string{"pwsh", "-Command", "rm x"}})
	if got != "" {
		t.Errorf("Linux PowerShell must pass through: %s", got)
	}
	got = guardSuggestion(t, "codex", "/mnt/c/repo", "local_shell", map[string]any{"command": []string{"pwsh", "-Command", "rm /mnt/c/x,/tmp/y"}})
	if got != "" {
		t.Errorf("WSL filesystem array member denied: %s", got)
	}
}

func TestRemoveItemBinding(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"Remove-Item a b", "rm -Path a b", "ri -LiteralPath a b", "rm -f x", "rm -Unknown x", "rm -Filter '*.log' x", "rm -Include x y", "rm -Exclude x y", "rm -Confirm x", "rm 'a,b'", "rm a,,b", "rm a,", "rm '-Recurse' x", "rm '-Force' x", "rm '-Path' x", "Remove-Item a,b", "Remove-Item a, b", "Remove-Item -Path a,b", "Remove-Item -LiteralPath 'a b', 'c' -Recurse", "Remove-Item -Rec -f x"} {
		if got := guardSuggestion(t, "codex", `C:\repo`, "exec_command", map[string]any{"cmd": command, "shell": "pwsh"}); got != noEquivalent {
			t.Errorf("invalid/unsupported binding: %s -> %s, want a denial without equivalent", command, got)
		}
	}
	for _, command := range []string{"rm -WhatIf x", "Remove-Item x -wi", "ri x -wh"} {
		if got := guardSuggestion(t, "codex", `C:\repo`, "exec_command", map[string]any{"cmd": command, "shell": "pwsh"}); got != "" {
			t.Errorf("preview denied: %s -> %s", command, got)
		}
	}
	for _, command := range []string{"Remove-Item -Path build", "Remove-Item -LiteralPath 'a b' -Recurse", "Remove-Item -Recurse -Force x", "Remove-Item -Rec a", "Remove-Item -Rec -Force x"} {
		want := strings.Replace(command, "Remove-Item", expectedGuardExecutable(t, guardrm.PowerShell)+" remove-item", 1)
		if got := guardSuggestion(t, "codex", `C:\repo`, "exec_command", map[string]any{"cmd": command, "shell": "pwsh"}); got != want {
			t.Errorf("valid literal path: %s -> %s", command, got)
		}
	}
}

func TestCodexWindowsEmbeddedDeletionDecision(t *testing.T) {
	command := "echo " + string(rune(96)) + "rm -rf build" + string(rune(96))
	t.Setenv("OBIT_GUARD_RM", "1")
	t.Setenv("OBIT_DISABLED", "0")
	got, err := guardDelete(t.TempDir(), Event{Host: "codex", Cwd: "C:/repo", Command: command})
	if err != nil || !strings.Contains(got, "Codex on Windows passes commands through another shell") {
		t.Fatalf("embedded deletion decision: %q, %v", got, err)
	}
}
func TestDockerVolumePruneGuidance(t *testing.T) {
	command := "docker volume prune --force"
	got := deletionGuidance(Event{Command: command, Shell: guardrm.Bash}, "no exact equivalent", func() string { return "obit" })
	if !strings.Contains(got, "explicit volume names") || strings.Contains(got, "<path>") || strings.Contains(got, "git-clean") {
		t.Fatalf("Docker deletion received file guidance: %q", got)
	}
}

func TestWSLUnregisterGuidance(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		shell      guardrm.Shell
		command    string
		wantExport string
	}{
		{"named-bash", guardrm.Bash, "wsl --unregister Ubuntu-24.04", "wsl --export Ubuntu-24.04 <backup.tar>"},
		{"named-ps", guardrm.PowerShell, `C:\Windows\System32\WSL.EXE --Unregister=Debian`, "wsl --export Debian <backup.tar>"},
		{"named-cmd", guardrm.CMD, `wsl.exe --unregister Ubuntu`, "wsl --export Ubuntu <backup.tar>"},
		{"bare", guardrm.Bash, "wsl --unregister", "wsl --export <distro> <backup.tar>"},
		{"dynamic", guardrm.Bash, "wsl --unregister $DISTRO", "wsl --export <distro> <backup.tar>"},
		{"podman-machine-distro", guardrm.Bash, "wsl --unregister podman-machine-default", "wsl --export podman-machine-default <backup.tar>"},
		{"docker-desktop-distro", guardrm.PowerShell, "wsl.exe --unregister docker-desktop", "wsl --export docker-desktop <backup.tar>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := deletionGuidance(Event{Command: tc.command, Shell: tc.shell}, "unsupported command structure: wsl", func() string {
				t.Fatal("wsl --unregister guidance must not resolve obit executable")
				return ""
			})
			for _, phrase := range []string{
				"Obituary's delete guard is on:",
				"wsl --unregister",
				"ext4.vhdx",
				tc.wantExport,
			} {
				if !strings.Contains(got, phrase) {
					t.Errorf("guidance lacks %q: %q", phrase, got)
				}
			}
			for _, forbidden := range []string{"<path>", "git-clean", "obit bury", "podman volume export", "docker run"} {
				if strings.Contains(got, forbidden) {
					t.Errorf("guidance should not contain %q: %q", forbidden, got)
				}
			}
		})
	}
}

func TestWSLUnregisterHookDecisions(t *testing.T) {
	t.Setenv("OBIT_GUARD_RM", "1")
	t.Setenv("OBIT_DISABLED", "0")
	for _, tc := range []struct {
		name       string
		agent      string
		cwd        string
		tool       string
		input      map[string]any
		wantDeny   bool
		wantExport string
	}{
		{"claude-bash", "claude", `C:\repo`, "Bash", map[string]any{"command": "wsl --unregister Ubuntu-24.04"}, true, "wsl --export Ubuntu-24.04 <backup.tar>"},
		{"claude-ps", "claude", `C:\repo`, "PowerShell", map[string]any{"command": `WSL.EXE --Unregister Ubuntu`}, true, "wsl --export Ubuntu <backup.tar>"},
		{"claude-bash-cmd-c", "claude", `C:\repo`, "Bash", map[string]any{"command": `cmd /c "wsl --unregister Debian"`}, true, "wsl --export Debian <backup.tar>"},
		{"claude-bash-ps-cmd", "claude", `C:\repo`, "Bash", map[string]any{"command": `powershell -Command "wsl --unregister Ubuntu"`}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-shell", "codex", `C:\repo`, "exec_command", map[string]any{"cmd": "wsl --unregister Ubuntu", "shell": "cmd.exe"}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-argv", "codex", `C:\repo`, "local_shell", map[string]any{"command": []string{"cmd.exe", "/c", "wsl --unregister Ubuntu"}}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-argv-outer-quotes", "codex", `C:\repo`, "local_shell", map[string]any{"command": []string{"cmd.exe", "/c", `""C:\Program Files\WSL\wsl.exe" --unregister Ubuntu"`}}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-argv-quoted-redir", "codex", `C:\repo`, "local_shell", map[string]any{"command": []string{"cmd.exe", "/c", `"wsl --unregister Ubuntu" 2>nul`}}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-argv-outer-quotes-redir", "codex", `C:\repo`, "local_shell", map[string]any{"command": []string{"cmd.exe", "/c", `""C:\Program Files\WSL\wsl.exe" --unregister Ubuntu" 2>&1`}}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-argv-quoted-chain-trail", "codex", `C:\repo`, "local_shell", map[string]any{"command": []string{"cmd.exe", "/c", `"echo ok && wsl --unregister Ubuntu" && echo done`}}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-ps-cmd-c-redir", "codex", `C:\repo`, "exec_command", map[string]any{"cmd": `cmd /c "wsl --unregister Ubuntu" 2>&1`, "shell": "pwsh"}, true, "wsl --export Ubuntu <backup.tar>"},
		{"claude-ps-cmd-c-redir", "claude", `C:\repo`, "PowerShell", map[string]any{"command": `cmd /c "wsl --unregister Ubuntu" 2>$null`}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-cmd-at-space", "codex", `C:\repo`, "exec_command", map[string]any{"cmd": `@ wsl --unregister Ubuntu`, "shell": "cmd.exe"}, true, "wsl --export Ubuntu <backup.tar>"},
		{"claude-ps-cmd-c-at-space", "claude", `C:\repo`, "PowerShell", map[string]any{"command": `cmd /c "@ wsl --unregister Ubuntu"`}, true, "wsl --export Ubuntu <backup.tar>"},
		{"codex-pwsh-argv", "codex", `C:\repo`, "local_shell", map[string]any{"command": []string{"pwsh.exe", "-NoProfile", "-Command", "wsl --unregister Ubuntu"}}, true, "wsl --export Ubuntu <backup.tar>"},
		{"claude-bash-safe-list", "claude", `C:\repo`, "Bash", map[string]any{"command": "wsl --list -v"}, false, ""},
		{"claude-bash-safe-export", "claude", `C:\repo`, "Bash", map[string]any{"command": "wsl --export Ubuntu backup.tar"}, false, ""},
		{"claude-bash-safe-echo", "claude", `C:\repo`, "Bash", map[string]any{"command": "wsl -d Ubuntu -- echo --unregister"}, false, ""},
		{"codex-cmd-safe-list", "codex", `C:\repo`, "exec_command", map[string]any{"cmd": "wsl --status", "shell": "cmd.exe"}, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: home}}}
			payload, _ := json.Marshal(map[string]any{
				"hook_event_name": "PreToolUse",
				"cwd":             tc.cwd,
				"tool_name":       tc.tool,
				"tool_input":      tc.input,
			})
			var out bytes.Buffer
			Run(tc.agent, e, bytes.NewReader(payload), &out, nil)
			denied := bytes.Contains(out.Bytes(), []byte(`"permissionDecision":"deny"`))
			if denied != tc.wantDeny {
				t.Fatalf("denied=%v, want %v; output=%s", denied, tc.wantDeny, out.String())
			}
			if tc.wantExport != "" && !strings.Contains(out.String(), tc.wantExport) {
				t.Fatalf("output lacks %q: %s", tc.wantExport, out.String())
			}
		})
	}
}

func TestContainerVolumeGuidance(t *testing.T) {
	t.Parallel()
	const podmanExport = "podman volume export <name> -o <backup.tar>"
	const dockerBackup = "docker run --rm -v <volume>:/data -v <backup-dir>:/backup busybox tar cf /backup/<volume>.tar -C /data ."
	for _, tc := range []struct {
		name    string
		shell   guardrm.Shell
		command string
		want    []string
	}{
		{"podman-volume-rm", guardrm.Bash, "podman --url ssh://admin:hunter2@host/sock volume rm secretvol",
			[]string{"`podman volume rm` permanently destroys Podman volume data", "cannot bury or resurrect", podmanExport}},
		{"podman-volume-prune-ps", guardrm.PowerShell, `& 'C:\Program Files\RedHat\Podman\podman.exe' volume prune -f`,
			[]string{"`podman volume prune`", podmanExport}},
		{"podman-compose-down", guardrm.Bash, "podman compose down -fv", []string{"`podman compose down --volumes`", podmanExport}},
		{"podman-compose-binary-cmd", guardrm.CMD, "podman-compose.exe down -v", []string{"`podman-compose down --volumes`", podmanExport}},
		{"podman-system-prune", guardrm.Bash, "podman system prune -af --volumes", []string{"`podman system prune --volumes`", podmanExport}},
		{"podman-rm", guardrm.PowerShell, "podman rm -fvl", []string{"`podman rm --volumes`", podmanExport}},
		{"podman-xargs", guardrm.Bash, "podman volume ls -q | xargs podman volume rm", []string{"`xargs podman volume rm`", podmanExport}},
		{"podman-system-reset", guardrm.Bash, "podman --connection prod system reset -f",
			[]string{"`podman system reset` permanently deletes every Podman container, image, pod and volume", podmanExport, "user confirms it manually"}},
		{"podman-system-reset-cmd", guardrm.CMD, `cmd /c "podman system reset"`, []string{"`podman system reset`", podmanExport}},
		{"docker-rm", guardrm.Bash, "docker rm -fv secretapp", []string{"`docker rm --volumes`", "without `-v`/`--volumes` keeps the volumes", dockerBackup}},
		{"docker-container-rm-ps", guardrm.PowerShell, "docker container rm --volumes=true app", []string{"`docker container rm --volumes`", dockerBackup}},
		{"docker-compose-binary", guardrm.Bash, "docker-compose -f compose.yml down -v", []string{"`docker-compose down --volumes`", dockerBackup}},
		{"docker-compose-cmd", guardrm.CMD, `"C:\Program Files\Docker\docker-compose.exe" down --volumes`, []string{"`docker-compose down --volumes`", dockerBackup}},
		{"docker-compose-plugin", guardrm.Bash, "docker compose down -vf", []string{"`docker compose down --volumes`", dockerBackup}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := deletionGuidance(Event{Command: tc.command, Shell: tc.shell}, "no supported deletion command", func() string {
				t.Error("container guidance must not resolve the obit executable")
				return "obit"
			})
			for _, phrase := range append([]string{"Obituary's delete guard is on:", "No "}, tc.want...) {
				if !strings.Contains(got, phrase) {
					t.Errorf("guidance lacks %q: %q", phrase, got)
				}
			}
			// Operands and connection details are never echoed back.
			for _, forbidden := range []string{"obit bury", "docker-volume", "<path>", "git-clean", "hunter2", "secretvol", "secretapp"} {
				if strings.Contains(got, forbidden) {
					t.Errorf("guidance contains %q: %q", forbidden, got)
				}
			}
			if len(got) > maxContext {
				t.Errorf("guidance exceeds maxContext: %d", len(got))
			}
		})
	}
}

func TestContainerVolumeHookDecisions(t *testing.T) {
	t.Setenv("OBIT_GUARD_RM", "1")
	t.Setenv("OBIT_DISABLED", "0")
	const podmanExport = "podman volume export <name> -o <backup.tar>"
	const dockerKeep = "without `-v`/`--volumes` keeps the volumes"
	for _, tc := range []struct {
		name, agent, tool string
		input             map[string]any
		want              string // "" allows the command
	}{
		{"claude-bash-podman-volume", "claude", "Bash", map[string]any{"command": "podman volume rm db"}, podmanExport},
		{"claude-bash-podman-reset", "claude", "Bash", map[string]any{"command": "podman ps && podman system reset -f"}, "podman system reset"},
		{"claude-ps-podman-path", "claude", "PowerShell", map[string]any{"command": `& 'C:\Program Files\RedHat\Podman\podman.exe' rm -fv app`}, podmanExport},
		{"claude-bash-podman-compose", "claude", "Bash", map[string]any{"command": "podman-compose -f compose.yml down --volumes"}, podmanExport},
		{"claude-bash-cmd-c-podman", "claude", "Bash", map[string]any{"command": `cmd /c "podman volume prune -f"`}, podmanExport},
		{"codex-cmd-podman", "codex", "exec_command", map[string]any{"cmd": "podman system prune --volumes", "shell": "cmd.exe"}, podmanExport},
		{"codex-cmd-argv-podman", "codex", "local_shell", map[string]any{"command": []string{"cmd.exe", "/c", `"C:\Program Files\RedHat\Podman\podman.exe" system reset`}}, "podman system reset"},
		{"codex-pwsh-argv-podman", "codex", "local_shell", map[string]any{"command": []string{"pwsh.exe", "-NoProfile", "-Command", "podman compose down -v"}}, podmanExport},
		{"claude-bash-docker-rm", "claude", "Bash", map[string]any{"command": "docker rm -fv app"}, dockerKeep},
		{"claude-ps-docker-compose", "claude", "PowerShell", map[string]any{"command": "docker-compose.exe down --volumes=true"}, dockerKeep},
		{"codex-cmd-docker-container-rm", "codex", "exec_command", map[string]any{"cmd": "docker container rm -vf app", "shell": "cmd.exe"}, dockerKeep},
		{"claude-bash-docker-volume-rewrite", "claude", "Bash", map[string]any{"command": "docker volume rm cache"}, "bury --docker-volume cache"},
		{"claude-bash-podman-ls", "claude", "Bash", map[string]any{"command": "podman volume ls"}, ""},
		{"claude-bash-podman-version", "claude", "Bash", map[string]any{"command": "podman --version"}, ""},
		{"claude-bash-podman-help", "claude", "Bash", map[string]any{"command": "podman volume rm -- --help"}, ""},
		{"claude-bash-podman-rm", "claude", "Bash", map[string]any{"command": "podman rm app"}, ""},
		{"claude-bash-echo", "claude", "Bash", map[string]any{"command": `echo "podman volume rm db"`}, ""},
		{"claude-ps-compose-file", "claude", "PowerShell", map[string]any{"command": "podman compose -f v.yml down"}, ""},
		{"claude-bash-docker-compose-plain", "claude", "Bash", map[string]any{"command": "docker-compose down"}, ""},
		{"claude-bash-docker-rm-false", "claude", "Bash", map[string]any{"command": "docker rm -v=false app"}, ""},
		{"codex-cmd-rem", "codex", "exec_command", map[string]any{"cmd": "rem podman system reset", "shell": "cmd.exe"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &auto.Engine{Svc: &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}}
			payload, _ := json.Marshal(map[string]any{
				"hook_event_name": "PreToolUse",
				"cwd":             `C:\repo`,
				"tool_name":       tc.tool,
				"tool_input":      tc.input,
			})
			var out bytes.Buffer
			Run(tc.agent, e, bytes.NewReader(payload), &out, nil)
			denied := bytes.Contains(out.Bytes(), []byte(`"permissionDecision":"deny"`))
			if denied != (tc.want != "") || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("denied=%v, want %q; output=%s", denied, tc.want, out.String())
			}
		})
	}
}
