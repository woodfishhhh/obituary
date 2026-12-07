package guardrm

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func fullDetectWithoutPrefilter(command string, shell Shell) string {
	switch shell {
	case Bash:
		return bashDeletion(command)
	case PowerShell:
		return powerShellDeletion(command)
	case CMD:
		return cmdLineWSLDeletion(command, 0)
	}
	return ""
}

func randomShellCommand(rng *rand.Rand) string {
	atoms := []string{
		"echo", "ls", "git", "status", "clean", "-fd", "-ndx", "rm", "rmdir", "del", "erase", "ri", "rd",
		"Remove-Item", "docker", "podman", "compose", "volume", "system", "prune", "down", "reset",
		"wsl", "--unregister", "Ubuntu", "cmd", "/c", "/k", "powershell", "pwsh", "-Command",
		"find", "-delete", "-exec", "xargs", "npm", "run", "build", "foo", "bar", "alpha", "beta",
		" ", "\t", "\n", "\r\n", ";", "&&", "||", "|", "&", "(", ")", "{", "}", "<", ">",
		"'", `"`, "`", `\`, "^", "%", "$", "$x", "$(", ")", "@", "=", "--", "-v", "-r", "-f",
		"\u201c", "\u201d", "\u2018", "\u2019", "\u201a", "\u201b", "\u201e", "\u00a0",
		"RM", "Del", "Clean", "WSL", "CMD", "DO", "PO", "FI", "XA", "UN", "PR", "RE", "ER",
	}
	n := 1 + rng.IntN(10)
	var b strings.Builder
	for range n {
		tok := atoms[rng.IntN(len(atoms))]
		if rng.IntN(4) == 0 {
			tok = randomizeASCIICase(rng, tok)
		}
		b.WriteString(tok)
		if rng.IntN(3) != 0 {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func randomizeASCIICase(rng *rand.Rand, s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' && rng.IntN(2) == 0 {
			b[i] = c - ('a' - 'A')
		} else if c >= 'A' && c <= 'Z' && rng.IntN(2) == 0 {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func randomPlainText(rng *rand.Rand) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 _-./:@~"
	n := rng.IntN(40)
	b := make([]byte, n)
	for i := range n {
		b[i] = alphabet[rng.IntN(len(alphabet))]
	}
	return string(b)
}

// Property: maybeDeletionText(cmd) == false ==> fullDetect(cmd, shell) == ""
// across Bash, PowerShell and CMD for both structured and arbitrary ASCII/Unicode commands.
func TestPropertyPrefilterSoundness(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x5eed1234, 0x9e3779b9))
	shells := []Shell{Bash, PowerShell, CMD}
	for i := range 2000 {
		var cmd string
		if i%2 == 0 {
			cmd = randomShellCommand(rng)
		} else {
			cmd = randomPlainText(rng)
		}
		assertPrefilterSound(t, cmd, shells)
	}
}

func assertPrefilterSound(t *testing.T, cmd string, shells []Shell) {
	t.Helper()
	prefilter := maybeDeletionText(cmd)
	for _, sh := range shells {
		full := fullDetectWithoutPrefilter(cmd, sh)
		got := Deletion(cmd, sh)
		if !prefilter && full != "" {
			t.Fatalf("prefilter false negative on %s: cmd=%q full=%q", sh, cmd, full)
		}
		if got != full {
			t.Fatalf("Deletion(%q, %s) = %q, full = %q", cmd, sh, got, full)
		}
	}
	if !prefilter && EmbeddedDeletion(cmd) != "" {
		t.Fatalf("prefilter skipped embedded deletion: cmd=%q", cmd)
	}
}

// Property: isPlainSafeNonDeletion(cmd) == true ==> Suggest never rewrites and Deletion is empty.
func TestPropertyPlainSafeNonDeletionSoundness(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x11223344, 0x55667788))
	for range 1500 {
		cmd := randomPlainText(rng)
		if !isPlainSafeNonDeletion(cmd) {
			continue
		}
		for _, sh := range []Shell{Bash, PowerShell} {
			if got := Deletion(cmd, sh); got != "" {
				t.Fatalf("isPlainSafeNonDeletion true but Deletion(%q, %s)=%q", cmd, sh, got)
			}
			got, why := Suggest(cmd, Context{Shell: sh})
			if got != cmd || why == "" {
				t.Fatalf("isPlainSafeNonDeletion rewrote %q on %s -> (%q, %q)", cmd, sh, got, why)
			}
		}
	}
}

// Property / Counterexample #1: In PowerShell, native key=value operands (including
// leading $var=val tokens) on git/docker/podman/wsl must never split the command
// and bypass Deletion.
func TestPropertyPowerShellEqualsArgumentsNeverBypassDeletion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cmd  string
		want string
	}{
		{"git -c $k=false clean -fd", "git clean"},
		{"git -c clean.requireForce=false clean -fd", "git clean"},
		{"git --git-dir=$d clean -fd", "git clean"},
		{"git -c $k=$v=1 clean -fd", "git clean"},
		{"$out = git -c $k=false clean -fd", "git clean"},
		{"@{ a = git -c $k=false clean -fd }", "git clean"},
		{"docker compose -f $f=b.yml down -v", "docker compose down --volumes"},
		{"docker compose --env-file $e=1 down --volumes", "docker compose down --volumes"},
		{"docker --context $c=prod volume rm cache", "docker volume rm"},
		{"podman --storage-opt $k=nodev volume rm cache", "podman volume rm"},
		{"wsl --cd $d=sub --unregister Ubuntu", "wsl --unregister Ubuntu"},
		{"wsl.exe -d $d=1 --unregister Arch", "wsl --unregister Arch"},
	}
	for _, tc := range cases {
		if got := Deletion(tc.cmd, PowerShell); got != tc.want {
			t.Errorf("Deletion(%q, PowerShell) = %q, want %q", tc.cmd, got, tc.want)
		}
	}
}

// Property: Adding arbitrary valid option-value flags with = or $var=val before a
// deletion verb never hides the deletion on Bash or PowerShell.
func TestPropertyNativeFlagEqualsPreservesDetection(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0xa1b2c3d4, 0x0f1e2d3c))
	vals := []string{"foo=bar", "$k=v", "$a=b=c", "x=1", "dir/a=b"}
	for range 200 {
		v := vals[rng.IntN(len(vals))]
		checks := []struct {
			cmd  string
			want string
		}{
			{"git -c " + v + " clean -fd", "git clean"},
			{"docker compose -f " + v + " down -v", "docker compose down --volumes"},
			{"podman --storage-opt " + v + " volume rm data", "podman volume rm"},
			{"wsl --cd " + v + " --unregister Ubuntu", "wsl --unregister Ubuntu"},
		}
		for _, tc := range checks {
			for _, sh := range []Shell{Bash, PowerShell} {
				if got := Deletion(tc.cmd, sh); got != tc.want {
					t.Fatalf("%s: Deletion(%q) = %q, want %q", sh, tc.cmd, got, tc.want)
				}
			}
		}
	}
}

// Property: CMD /c outer-quote stripping, caret escapes, and spaced-@ prefixes
// preserve detection of nested wsl/docker/podman deletions.
func TestPropertyCMDWrapperVariantsPreserveDeletion(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0xdeadbeef, 0x1337c0de))
	targets := []struct {
		cmd  string
		want string
	}{
		{"wsl --unregister Ubuntu", "wsl --unregister Ubuntu"},
		{"docker volume rm db", "docker volume rm"},
		{"podman volume prune -f", "podman volume prune"},
		{"docker compose down -v", "docker compose down --volumes"},
	}
	for range 200 {
		tc := targets[rng.IntN(len(targets))]
		inner := maybeCaretEscape(rng, tc.cmd)
		prefix := strings.Repeat("@ ", rng.IntN(3))
		wrapped := prefix + inner
		if rng.IntN(2) == 0 {
			wrapped = `"` + wrapped + `"`
		}
		if got := Deletion(wrapped, CMD); got != tc.want {
			t.Fatalf("CMD Deletion(%q) = %q, want %q", wrapped, got, tc.want)
		}
	}
}

func maybeCaretEscape(rng *rand.Rand, s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) && rng.IntN(3) == 0 {
			b.WriteByte('^')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Property: Docker/Podman flag equivalence — --dry-run / --help / --volumes=false
// never falsely trigger, while -v / --volumes=true / -fv always trigger.
func TestPropertyContainerFlagInvariants(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x7777, 0x8888))
	tools := []string{"docker", "podman"}
	for range 200 {
		tool := tools[rng.IntN(len(tools))]
		safe := []string{
			tool + " compose --dry-run down -v",
			tool + " compose down --volumes=false",
			tool + " system prune --volumes=false",
			tool + " volume rm --help data",
		}
		for _, cmd := range safe {
			if got := Deletion(cmd, Bash); got != "" {
				t.Fatalf("safe container command flagged: %q -> %q", cmd, got)
			}
		}
		unsafe := []struct {
			cmd  string
			want string
		}{
			{tool + " compose down -v", tool + " compose down --volumes"},
			{tool + " compose down --volumes=true", tool + " compose down --volumes"},
			{tool + " rm -fv cid", tool + " rm --volumes"},
			{tool + " container rm -vf cid", tool + " container rm --volumes"},
		}
		for _, tc := range unsafe {
			if got := Deletion(tc.cmd, Bash); got != tc.want {
				t.Fatalf("unsafe container command missed: %q -> %q, want %q", tc.cmd, got, tc.want)
			}
		}
	}
}
