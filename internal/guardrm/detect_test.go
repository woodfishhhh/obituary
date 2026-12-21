package guardrm

import (
	"strings"
	"testing"
)

func TestDeletionFindsEveryCommandPosition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		shell         Shell
		command, want string
	}{
		// Forms that previously passed because no exact equivalent applies.
		{Bash, "rm -rf build && npm run build", "rm"},
		{Bash, "rm -rf node_modules package-lock.json && npm install", "rm"},
		{Bash, `rm -rf "$OUT"/*`, "rm"},
		{Bash, "rm -rf ~/scratch", "rm"},
		{Bash, "rm -rf /c/Users/me/proj/build", "rm"},
		{Bash, "rm -rf /tmp/x", "rm"},
		{Bash, "rm -rf build 2>/dev/null", "rm"},
		{Bash, "rm -rf build || true", "rm"},
		{Bash, "git clean -fdx && npm ci", "git clean"},
		{PowerShell, "Remove-Item -Recurse -Force build; npm run build", "Remove-Item"},
		{PowerShell, "Remove-Item -Recurse -Force build -ErrorAction SilentlyContinue", "Remove-Item"},
		// Every other command position the shells run.
		{Bash, "npm run build && rm -rf dist", "rm"},
		{Bash, "false || rmdir empty", "rmdir"},
		{Bash, "rm x | cat", "rm"},
		{Bash, "echo ready & rm x", "rm"},
		{Bash, "(rm x)", "rm"},
		{Bash, "{ rm x; }", "rm"},
		{Bash, "echo $(rm x)", "rm"},
		{Bash, "echo `rm x`", "rm"},
		{Bash, "cat <(rm x)", "rm"},
		{Bash, "cat <<EOF\n$(rm x)\nEOF", "rm"},
		{Bash, "if true; then rm x; fi", "rm"},
		{Bash, `for f in *.log; do rm "$f"; done`, "rm"},
		{Bash, "cleanup() { rm -rf build; }", "rm"},
		{Bash, "! rm x", "rm"},
		{Bash, "time rm x", "rm"},
		{Bash, "FOO=1 rm x", "rm"},
		{Bash, "export X=$(rm y)", "rm"},
		{Bash, "case x in a) rm y;; esac", "rm"},
		{Bash, `\rm x`, "rm"},
		{Bash, `'rm' x`, "rm"},
		{Bash, `"rm" x`, "rm"},
		{Bash, `r\m x`, "rm"},
		{Bash, `r''m x`, "rm"},
		{Bash, "/usr/bin/rm -rf x", "rm"},
		{Bash, `'C:\Program Files\Git\usr\bin\rm.exe' -rf x`, "rm"},
		{Bash, `"$HOME"/bin/rm x`, "rm"},
		{Bash, "git -C repo clean -fd", "git clean"},
		{Bash, "git --git-dir .git -c core.x=y clean -f", "git clean"},
		{Bash, `git "clean" -fd`, "git clean"},
		{Bash, "git clean $PREVIEW", "git clean"},
		{Bash, "git clean -ifd", "git clean"},
		{Bash, "rm x\nfi", "rm"},
		{Bash, "rm x\necho 'unterminated", "rm"},
		{Bash, "echo 'unterminated && rm x", "rm"},
		{Bash, "echo a # comment \\\nrm x", "rm"},
		{Bash, "echo a # comment \\\r\nrm x", "rm"},
		{Bash, "echo a #\\\nrm x", "rm"},
		{Bash, "rm keep\r", "rm"},
		{PowerShell, "npm run build; Remove-Item build", "Remove-Item"},
		{PowerShell, "Get-ChildItem *.log | Remove-Item", "Remove-Item"},
		{PowerShell, "npm ci && rm -r -fo build", "Remove-Item"},
		{PowerShell, "if (Test-Path build) { Remove-Item build -Recurse }", "Remove-Item"},
		{PowerShell, "foreach ($f in $files) { del $f }", "Remove-Item"},
		{PowerShell, "$files | ForEach-Object { ri $_ }", "Remove-Item"},
		{PowerShell, "try { rd build } catch { }", "Remove-Item"},
		{PowerShell, "$out = erase build", "Remove-Item"},
		{PowerShell, "& 'Remove-Item' build", "Remove-Item"},
		{PowerShell, ". rmdir build", "Remove-Item"},
		{PowerShell, `Write-Output "$(Remove-Item build)"`, "Remove-Item"},
		{PowerShell, "@{ a = (Remove-Item build) }", "Remove-Item"},
		{PowerShell, `Microsoft.PowerShell.Management\Remove-Item build`, "Remove-Item"},
		{PowerShell, "Re`move-Item build", "Remove-Item"},
		{PowerShell, "Remove-Item `\n  -Recurse build", "Remove-Item"},
		{PowerShell, "<# cleanup #> Remove-Item build # done", "Remove-Item"},
		{PowerShell, "Write-Output «说明; rm x;结束»", "Remove-Item"},
		{PowerShell, "Write-Output done\u00a0;\u00a0rm x", "Remove-Item"},
		{PowerShell, `& 'C:\Program Files\Git\usr\bin\rm.exe' -rf build`, "rm"},
		{PowerShell, "git clean -fdx; npm ci", "git clean"},
		{PowerShell, "git `\r\n  clean -fdx", "git clean"},
		{PowerShell, "git -C repo clean -fd", "git clean"},
		{PowerShell, "@\"\n$(git clean -fdx)\n\"@", "git clean"},
	} {
		t.Run(string(tc.shell)+"/"+tc.command, func(t *testing.T) {
			t.Parallel()
			if got := Deletion(tc.command, tc.shell); got != tc.want {
				t.Fatalf("Deletion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDockerVolumeDeletion(t *testing.T) {
	for command, want := range map[string]string{
		"docker volume rm cache":                               "docker volume rm",
		"docker volume remove cache":                           "docker volume rm",
		"docker volume prune -f":                               "docker volume prune",
		"docker --context demo compose -f project.yml down -v": "docker compose down --volumes",
		"docker compose down --volumes":                        "docker compose down --volumes",
		"docker.exe system prune --volumes":                    "docker system prune --volumes",
		"docker compose down --volumes=true":                   "docker compose down --volumes",
		"docker compose --dry-run=false down -v":               "docker compose down --volumes",
		"docker system prune --volumes=false":                  "", "docker compose down -v=false": "",
		"docker compose down --file=other-v.yml": "", "docker volume rm -- --help": "docker volume rm",
		"docker volume rm --help=false cache": "docker volume rm",
		"docker volume ls":                    "", "docker compose down": "", "docker system prune -a": "",
		"docker compose --dry-run down -v": "", "docker compose down -- --volumes": "",
		"docker compose -f down config -v": "", "docker volume rm --help": "",
		"docker system prune --filter label=volumes": "", "echo docker volume rm cache": "",
	} {
		for _, shell := range []Shell{Bash, PowerShell} {
			if got := Deletion(command, shell); got != want {
				t.Errorf("%s: %q = %q, want %q", shell, command, got, want)
			}
		}
	}
}

// Strings, comments, arguments, other programs and previews never count.
func TestDeletionIgnoresTextAndArguments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		shell   Shell
		command string
	}{
		{Bash, `echo "rm -rf build"`},
		{Bash, "echo rm -rf build"},
		{Bash, `printf '%s\n' 'git clean -fdx'`},
		{Bash, "# rm -rf build"},
		{Bash, "ls # && rm -rf build"},
		{Bash, "# header\necho a \\\nrm x"},
		{Bash, `grep -rn "rm -rf" .`},
		{Bash, "cat <<'EOF'\nrm -rf build\nEOF"},
		{Bash, "git rm --cached x"},
		{Bash, "git commit -m clean && git log --grep clean"},
		{Bash, "obit rm -rf build && npm run build"},
		{Bash, "'/c/Program Files/obit.exe' git-clean -fdx && npm ci"},
		{Bash, "npm run rm && man rm && which rmdir"},
		{Bash, "rm --help"},
		{Bash, "git clean -ndx"},
		{Bash, "git --help clean"},
		{Bash, "$RM -rf x"},
		{Bash, "r* -rf x"},
		{Bash, "myrm -rf x; git-clean -fd; rm.sh x"},
		{Bash, "Remove-Item build; del x; rd y"},
		{Bash, "rm() { echo; }"},
		{Bash, ""},
		{PowerShell, "Write-Output 'Remove-Item build; rm x'"},
		{PowerShell, `Write-Output "rm x; del y"`},
		{PowerShell, "Write-Output “说明; rm x;结束”"},
		{PowerShell, "Write-Output ‘rm x; del y’"},
		{PowerShell, "# Remove-Item build"},
		{PowerShell, "<# rm x\n del y #>"},
		{PowerShell, "Get-ChildItem rm, del | Write-Output"},
		{PowerShell, "Get-Help Remove-Item"},
		{PowerShell, "obit remove-item build; npm run build"},
		{PowerShell, "@{ rm = 1; del = 'x' }"},
		{PowerShell, "@'\nRemove-Item build\n'@"},
		{PowerShell, "git clean -n; git status"},
		{PowerShell, "function rm { }"},
		{PowerShell, "$rm = 'x'"},
	} {
		t.Run(string(tc.shell)+"/"+tc.command, func(t *testing.T) {
			t.Parallel()
			if got := Deletion(tc.command, tc.shell); got != "" {
				t.Fatalf("Deletion = %q, want none", got)
			}
		})
	}
	for _, shell := range []Shell{Uncertain, ""} {
		if got := Deletion("rm -rf build", shell); got != "" {
			t.Errorf("unknown shell %q: Deletion = %q", shell, got)
		}
	}
}

// A hook's input can be 4 MiB; deep nesting must neither overflow the stack
// nor hide the deletion.
func TestDeletionDeepNesting(t *testing.T) {
	t.Parallel()
	for _, shell := range []Shell{Bash, PowerShell} {
		for _, open := range []string{"(", "$(", "{ ", "\"$("} {
			command := strings.Repeat(open, (4<<20)/len(open)) + "rm x"
			if got := Deletion(command, shell); got == "" {
				t.Errorf("%s %q nesting hid the deletion", shell, open)
			}
		}
	}
	if got, why := Suggest(strings.Repeat("(", 4<<20)+"rm x", Context{Shell: Bash}); why != "nesting is too deep" {
		t.Errorf("deep Bash nesting: %q (%s)", got, why)
	}
}

func TestEmbeddedDeletion(t *testing.T) {
	for _, tc := range []struct {
		name, command, want string
	}{
		{"backtick", "echo `rm -rf build`", "rm"},
		{"dollar-find", "echo '$(find . -delete)'", "find -delete"},
		{"heredoc-xargs", "cat <<'EOF'\n`xargs rm`\nEOF", "xargs rm"},
		{"dollar-remove-item", "Write-Output '$(Remove-Item -Recurse build)'", "Remove-Item"},
		{"nested", "echo \"$(echo '`rm x`')\"", "rm"}, // literal to both parsers inside $(…)
		{"text", "echo `ordinary text` '$(go test ./...)'", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EmbeddedDeletion(tc.command); got != tc.want {
				t.Fatalf("EmbeddedDeletion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEmbeddedDeletionReadsQuotedHeredoc(t *testing.T) {
	command := "codex --codex-run-as-apply-patch \"$(cat <<'PATCH'\n- Fix: the guard denies `find -delete`.\nPATCH\n)\""
	if got := Deletion(command, Bash); got != "" {
		t.Fatalf("Bash reading = %q; a quoted heredoc keeps backticks literal", got)
	}
	if got := EmbeddedDeletion(command); got != "find -delete" {
		t.Fatalf("EmbeddedDeletion = %q, want find -delete", got)
	}
}

func TestDeletionPrefilterDoesNotBypassQuotesOrCarets(t *testing.T) {
	for _, tc := range []struct {
		name    string
		shell   Shell
		command string
		want    string
	}{
		{"ps-curly-double-rm", PowerShell, "r\u201c\u201dm foo.txt", "Remove-Item"},
		{"ps-curly-single-del", PowerShell, "d\u2018\u2019e\u2018\u2019l foo.txt", "Remove-Item"},
		{"ps-curly-double-ri", PowerShell, "r\u201c\u201di foo.txt", "Remove-Item"},
		{"ps-curly-remove-item", PowerShell, "R\u201c\u201demove-Item foo.txt", "Remove-Item"},
		{"cmd-caret-wsl-unregister", CMD, "w^s^l.exe --u^n^r^e^g^i^s^t^e^r Arch", "wsl --unregister Arch"},
		{"cmd-caret-docker-volume-rm", CMD, "d^o^c^k^e^r v^o^l^u^m^e r^m db", "docker volume rm"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Deletion(tc.command, tc.shell); got != tc.want {
				t.Fatalf("Deletion(%q, %s) = %q, want %q", tc.command, tc.shell, got, tc.want)
			}
		})
	}
}
