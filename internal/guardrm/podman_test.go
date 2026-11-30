package guardrm

import (
	"strings"
	"testing"
)

var allShells = []Shell{Bash, PowerShell, CMD}

// Every command here reads the same in Bash, PowerShell and CMD.
func TestPodmanDeletion(t *testing.T) {
	t.Parallel()
	for command, want := range map[string]string{
		"podman volume rm db":                   "podman volume rm",
		"podman volume remove db":               "podman volume rm",
		"podman.exe volume rm db":               "podman volume rm",
		"PODMAN.EXE volume rm db":               "podman volume rm",
		"/usr/bin/podman volume rm db":          "podman volume rm",
		"podman volume rm -f db cache":          "podman volume rm",
		"podman volume rm -t 5 -f db":           "podman volume rm",
		"podman volume rm -a":                   "podman volume rm",
		"podman volume rm --all":                "podman volume rm",
		"podman volume rm -fa":                  "podman volume rm",
		"podman volume rm -- db":                "podman volume rm",
		"podman volume rm -- --help db":         "podman volume rm",
		"podman volume rm":                      "podman volume rm",
		"podman volume rm $VOL":                 "podman volume rm",
		"podman volume rm --help=false db":      "podman volume rm",
		"podman --connection prod volume rm db": "podman volume rm",
		"podman -c prod volume rm db":           "podman volume rm",
		"podman --url ssh://core@host/run/podman/podman.sock volume rm db": "podman volume rm",
		"podman --remote volume rm db":                                     "podman volume rm",
		"podman -r volume rm db":                                           "podman volume rm",
		"podman --root /var/lib/c --runroot /run/c volume rm db":           "podman volume rm",
		"podman --log-level debug volume prune -f":                         "podman volume prune",
		"podman --log-level=debug volume prune":                            "podman volume prune",
		"podman volume prune --filter label=tmp":                           "podman volume prune",
		// -v before a subcommand is --version and never hides the subcommand.
		"podman -v volume rm db": "podman volume rm",

		"podman compose down -v":                                                      "podman compose down --volumes",
		"podman compose down --volumes":                                               "podman compose down --volumes",
		"podman compose down --volumes=true":                                          "podman compose down --volumes",
		"podman compose down -fv":                                                     "podman compose down --volumes",
		"podman compose down -vf":                                                     "podman compose down --volumes",
		"podman compose -f compose.yml -p proj down -v":                               "podman compose down --volumes",
		"podman compose --env-file .env down --remove-orphans -v":                     "podman compose down --volumes",
		"podman-compose down -v":                                                      "podman-compose down --volumes",
		"podman-compose.exe down --volumes":                                           "podman-compose down --volumes",
		"PODMAN-COMPOSE down -vf":                                                     "podman-compose down --volumes",
		"podman-compose -f compose.yml -p proj --podman-path /usr/bin/podman down -v": "podman-compose down --volumes",
		"podman-compose --podman-run-args=--quiet --in-pod false down -v":             "podman-compose down --volumes",
		"podman-compose down --rmi -v":                                                "podman-compose down --volumes",
		"podman-compose down --rmi local -v":                                          "podman-compose down --volumes",

		"podman system prune --volumes":                    "podman system prune --volumes",
		"podman system prune -af --volumes":                "podman system prune --volumes",
		"podman system prune --volumes=true":               "podman system prune --volumes",
		"podman system prune --filter until=24h --volumes": "podman system prune --volumes",
		"podman system reset":                              "podman system reset",
		"podman system reset -f":                           "podman system reset",
		"podman --connection prod system reset --force":    "podman system reset",
		"podman rm -v app":                                 "podman rm --volumes",
		"podman rm --volumes app":                          "podman rm --volumes",
		"podman rm --volumes=true app":                     "podman rm --volumes",
		"podman rm -fv app":                                "podman rm --volumes",
		"podman rm -vf app":                                "podman rm --volumes",
		"podman rm -fvl":                                   "podman rm --volumes",
		"podman rm -t 10 -v app":                           "podman rm --volumes",
		"podman rm --time 10 -fv app":                      "podman rm --volumes",
		"podman container rm -v app":                       "podman container rm --volumes",
		"podman container rm --volumes app":                "podman container rm --volumes",
		"podman container rm -fv app":                      "podman container rm --volumes",
		"podman ps && podman volume rm db":                 "podman volume rm",
		"podman ps || podman system reset -f":              "podman system reset",

		// Help, previews and explicit false.
		"podman --version": "", "podman -v": "", "podman -v rm app": "", "podman --help": "", "podman -h": "",
		"podman volume rm --help": "", "podman volume rm -h": "", "podman volume rm -- --help": "",
		"podman system reset --help": "", "podman system reset -h": "",
		"podman system prune --volumes --help": "", "podman compose down -v --help": "",
		"podman compose --dry-run down -v": "", "podman-compose --dry-run down -v": "",
		"podman system prune --volumes=false": "", "podman compose down --volumes=false": "",
		"podman compose down -v=false": "", "podman rm -v=false app": "", "podman rm --volumes=false app": "",
		"podman-compose down -v=false": "",

		// Read-only commands and commands that keep volumes.
		"podman volume ls": "", "podman volume inspect db": "", "podman volume export db -o db.tar": "",
		"podman compose down": "", "podman-compose down": "", "podman-compose -v": "",
		"podman rm app": "", "podman rm -f app": "", "podman container rm app": "",
		"podman system prune -a": "", "podman system prune -af": "", "podman system df -v": "",
		"podman compose -f v.yml down": "", "podman compose -fv.yml down": "", "podman-compose -f v.yml down": "",
		"podman compose down -t 5": "", "podman compose down -tv": "", "podman compose -f down config -v": "",
		"podman --log-level=debug volume ls": "",

		// Text, not commands.
		`echo "podman volume rm db"`: "", "echo podman system reset": "", `echo "docker rm -fv app"`: "",
	} {
		for _, shell := range allShells {
			if got := Deletion(command, shell); got != want {
				t.Errorf("%s: %q = %q, want %q", shell, command, got, want)
			}
		}
	}
}

func TestPodmanDeletionShellForms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		shell   Shell
		command string
		want    string
	}{
		{Bash, `'C:\Program Files\RedHat\Podman\podman.exe' volume rm db`, "podman volume rm"},
		{Bash, "/mnt/c/Program\\ Files/RedHat/Podman/podman.exe system reset -f", "podman system reset"},
		{Bash, "echo $(podman system reset -f)", "podman system reset"},
		{Bash, "podman ps; podman volume rm db", "podman volume rm"},
		{Bash, "podman rm -fv app | cat", "podman rm --volumes"},
		{PowerShell, "podman ps; podman system reset -f", "podman system reset"},
		{PowerShell, "podman rm -fv app | Out-Null", "podman rm --volumes"},
		{CMD, "podman ps & podman volume prune -f", "podman volume prune"},
		{CMD, "podman rm -fv app | more", "podman rm --volumes"},
		// ; separates nothing in CMD: podman receives "ps;" as its subcommand.
		{CMD, "podman ps; podman volume rm db", ""},
		{Bash, "echo `podman volume prune -f`", "podman volume prune"},
		{Bash, "podman volume ls -q | xargs podman volume rm", "xargs podman volume rm"},
		{Bash, `cmd /c "podman system reset -f"`, "podman system reset"},
		{Bash, `cmd.exe /C "echo hi && podman rm -fv app"`, "podman rm --volumes"},
		{Bash, `powershell -Command "podman volume rm db"`, "podman volume rm"},
		{Bash, `pwsh -NoProfile -Command 'podman-compose down -v'`, "podman-compose down --volumes"},
		{Bash, "# podman system reset", ""},
		{Bash, `grep "podman rm -fv" notes.txt`, ""},
		{PowerShell, `& 'C:\Program Files\RedHat\Podman\podman.exe' volume rm db`, "podman volume rm"},
		{PowerShell, `& "C:\Program Files\RedHat\Podman\PODMAN.EXE" system prune -af --volumes`, "podman system prune --volumes"},
		{PowerShell, `C:\tools\podman.exe rm -fv app`, "podman rm --volumes"},
		{PowerShell, `Write-Output "$(podman system reset -f)"`, "podman system reset"},
		{PowerShell, "if ($true) { podman volume prune -f }", "podman volume prune"},
		{PowerShell, "po`dman volume rm db", "podman volume rm"},
		{PowerShell, `cmd /c "podman volume rm db"`, "podman volume rm"},
		{PowerShell, `Write-Output "podman volume rm db"`, ""},
		{PowerShell, "# podman system reset", ""},
		{CMD, `"C:\Program Files\RedHat\Podman\podman.exe" volume rm db`, "podman volume rm"},
		{CMD, `""C:\Program Files\RedHat\Podman\podman.exe" system reset -f"`, "podman system reset"},
		{CMD, `po^dman volume rm db`, "podman volume rm"},
		{CMD, `cmd /c "podman-compose down -v"`, "podman-compose down --volumes"},
		{CMD, `powershell -NoProfile -Command "podman volume prune -f"`, "podman volume prune"},
		{CMD, "rem podman system reset", ""},
		{CMD, ":: podman system reset", ""},
		{CMD, "echo podman volume rm db", ""},
	} {
		t.Run(string(tc.shell)+"/"+tc.command, func(t *testing.T) {
			t.Parallel()
			if got := Deletion(tc.command, tc.shell); got != tc.want {
				t.Fatalf("Deletion = %q, want %q", got, tc.want)
			}
		})
	}
}

// Podman has no obit equivalent: Suggest refuses it with a reason and never
// rewrites it to Docker's volume store.
func TestSuggestRefusesPodman(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"podman volume rm db", "podman volume prune -f", "podman system reset -f",
		"podman compose down -v", "podman-compose down --volumes", "podman rm -fv app",
		"podman system prune -af --volumes", "PODMAN.EXE volume rm db",
	} {
		for _, shell := range []Shell{Bash, PowerShell} {
			got, why := Suggest(command, Context{Shell: shell})
			if why != podmanReason || got != command || strings.Contains(got, "docker-volume") {
				t.Errorf("%s: Suggest(%q) = %q, %q", shell, command, got, why)
			}
		}
	}
	if _, why := Suggest("podman volume ls", Context{Shell: Bash}); why != "no supported deletion command" {
		t.Fatalf("read-only Podman command: %q", why)
	}
}
