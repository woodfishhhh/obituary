package guardrm

import (
	"strings"
	"testing"
)

// Standalone docker-compose, docker rm -v and short option clusters. Every
// command here reads the same in Bash, PowerShell and CMD.
func TestDockerContainerVolumeDeletion(t *testing.T) {
	t.Parallel()
	for command, want := range map[string]string{
		"docker rm -v app":                       "docker rm --volumes",
		"docker rm --volumes app":                "docker rm --volumes",
		"docker rm --volumes=true app":           "docker rm --volumes",
		"docker rm -fv app":                      "docker rm --volumes",
		"docker rm -vf app":                      "docker rm --volumes",
		"docker rm -l -v app":                    "docker rm --volumes",
		"docker.exe rm -fv app":                  "docker rm --volumes",
		"DOCKER.EXE rm -fv app":                  "docker rm --volumes",
		"/usr/bin/docker rm -v app":              "docker rm --volumes",
		"docker --context prod rm -fv app":       "docker rm --volumes",
		"docker -H tcp://host:2375 rm -v app":    "docker rm --volumes",
		"docker container rm -v app":             "docker container rm --volumes",
		"docker container rm --volumes app":      "docker container rm --volumes",
		"docker container rm --volumes=true app": "docker container rm --volumes",
		"docker container rm -fv app":            "docker container rm --volumes",
		"docker container remove -vf app":        "docker container rm --volumes",

		"docker-compose down -v":                                        "docker-compose down --volumes",
		"docker-compose down --volumes":                                 "docker-compose down --volumes",
		"docker-compose down --volumes=true":                            "docker-compose down --volumes",
		"docker-compose.exe down -v":                                    "docker-compose down --volumes",
		"DOCKER-COMPOSE.EXE down -v":                                    "docker-compose down --volumes",
		"/usr/local/bin/docker-compose down -v":                         "docker-compose down --volumes",
		"docker-compose -f compose.yml -p proj --env-file .env down -v": "docker-compose down --volumes",
		"docker-compose -f v.yml down -fv":                              "docker-compose down --volumes",
		"docker-compose down -vf":                                       "docker-compose down --volumes",
		"docker-compose --project-directory app down -t 5 -v":           "docker-compose down --volumes",

		"docker compose down -fv":                  "docker compose down --volumes",
		"docker compose down -vf":                  "docker compose down --volumes",
		"docker compose -f compose.yml down -fv":   "docker compose down --volumes",
		"docker compose -p proj down --rmi all -v": "docker compose down --volumes",
		"docker ps && docker rm -fv app":           "docker rm --volumes",

		// Help, previews and explicit false.
		"docker rm -v --help app": "", "docker rm -h": "", "docker rm -v=false app": "",
		"docker rm --volumes=false app": "", "docker container rm -v=false app": "",
		"docker-compose --dry-run down -v": "", "docker-compose down -v --help": "",
		"docker-compose down -v=false": "", "docker-compose down --volumes=false": "",
		"docker-compose -v": "", "docker-compose --version": "",

		// Commands that keep volumes, and values that only contain a v.
		"docker rm app": "", "docker rm -f app": "", "docker container rm app": "",
		"docker container ls -v": "", "docker-compose down": "", "docker-compose -f v.yml down": "",
		"docker-compose -fv.yml down": "", "docker compose -f v.yml down": "",
		"docker compose -fv.yml down": "", "docker compose -fv down": "",
		"docker compose down -t 10": "", "docker compose down -tv": "",
		"docker compose -pv down": "", "docker-compose -f down config -v": "",

		// Text, not commands.
		`echo "docker rm -fv app"`: "", "echo docker-compose down -v": "",
	} {
		for _, shell := range allShells {
			if got := Deletion(command, shell); got != want {
				t.Errorf("%s: %q = %q, want %q", shell, command, got, want)
			}
		}
	}
}

func TestDockerDeletionShellForms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		shell   Shell
		command string
		want    string
	}{
		{Bash, `'C:\Program Files\Docker\Docker\resources\bin\docker-compose.exe' down -v`, "docker-compose down --volumes"},
		{Bash, "echo $(docker rm -fv app)", "docker rm --volumes"},
		{Bash, "docker ps; docker rm -fv app", "docker rm --volumes"},
		{Bash, "docker-compose down -v | cat", "docker-compose down --volumes"},
		{PowerShell, "docker ps; docker-compose down -vf", "docker-compose down --volumes"},
		{CMD, "docker ps & docker container rm -fv app", "docker container rm --volumes"},
		{CMD, "docker-compose down -v | more", "docker-compose down --volumes"},
		{Bash, `cmd /c "docker-compose down -v"`, "docker-compose down --volumes"},
		{Bash, `powershell -Command "docker rm -fv app"`, "docker rm --volumes"},
		{PowerShell, `& 'C:\Program Files\Docker\Docker\resources\bin\docker.exe' container rm -fv app`, "docker container rm --volumes"},
		{PowerShell, `Write-Output "$(docker-compose down --volumes)"`, "docker-compose down --volumes"},
		{PowerShell, `Write-Output "docker rm -fv app"`, ""},
		{CMD, `"C:\Program Files\Docker\Docker\resources\bin\docker-compose.exe" down -v`, "docker-compose down --volumes"},
		{CMD, "docker volume rm cache", "docker volume rm"},
		{CMD, `cmd /c "docker rm -fv app"`, "docker rm --volumes"},
		{CMD, "rem docker rm -fv app", ""},
	} {
		t.Run(string(tc.shell)+"/"+tc.command, func(t *testing.T) {
			t.Parallel()
			if got := Deletion(tc.command, tc.shell); got != tc.want {
				t.Fatalf("Deletion = %q, want %q", got, tc.want)
			}
		})
	}
}

// Only an explicit docker volume rm becomes obit bury --docker-volume.
func TestSuggestKeepsDockerRewriteNarrow(t *testing.T) {
	t.Parallel()
	if got, why := Suggest("docker volume rm cache", Context{Shell: Bash}); why != "" || got != "obit bury --docker-volume cache" {
		t.Fatalf("docker volume rm rewrite changed: %q, %q", got, why)
	}
	for _, command := range []string{
		"docker rm -v app", "docker container rm -fv app", "docker-compose down -v",
		"docker compose down -fv", "docker-compose.exe down --volumes",
	} {
		got, why := Suggest(command, Context{Shell: Bash})
		if why == "" || got != command || strings.Contains(got, "docker-volume") {
			t.Errorf("Suggest(%q) = %q, %q", command, got, why)
		}
	}
}
