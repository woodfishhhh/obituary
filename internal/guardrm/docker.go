package guardrm

import (
	"regexp"
	"strconv"
	"strings"
)

var dockerVolumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`)

func dockerReplacement(words []word, context Context, segments [][]word, segment int) (replacement, string) {
	if len(words) < 3 || words[1].value != "volume" || words[2].value != "rm" {
		return replacement{}, ""
	}
	if context.WSL || context.DeclaredShell || !words[1].literal || !words[2].literal {
		return replacement{}, "Docker client or shell cannot be verified"
	}
	if why := deletionPosition(segments, segment); why != "" {
		return replacement{}, why
	}
	names := words[3:]
	if len(names) > 0 && names[0].value == "--" {
		names = names[1:]
	}
	if len(names) == 0 {
		return replacement{}, "no explicit volume names"
	}
	for _, w := range names {
		if w.expands || w.leadingGlob || !dockerVolumeName.MatchString(w.value) {
			return replacement{}, "Docker volume names must be explicit"
		}
	}
	return replacement{start: words[0].start, end: words[2].end, name: "bury --docker-volume"}, ""
}

func dockerDeletion(args []string) string {
	return parseContainerArgs(args, "").deletion("docker")
}

// composeDeletion reads a standalone Compose binary (docker-compose,
// podman-compose), whose own options are the compose level of docker compose.
func composeDeletion(tool string, args []string) string {
	if parseContainerArgs(args, "compose").deletion(tool) == "" {
		return ""
	}
	return tool + " down --volumes"
}

// containerValueFlags are the Docker, Podman and Compose long options that take
// a separate value, so that value is never read as a subcommand. Booleans such
// as podman --remote stay out: one here would swallow the subcommand after it.
var containerValueFlags = map[string]bool{
	"--context": true, "--host": true, "--config": true, "--log-level": true,
	"--tlscacert": true, "--tlscert": true, "--tlskey": true,
	"--connection": true, "--url": true, "--identity": true, "--root": true,
	"--runroot": true, "--runtime": true, "--runtime-flag": true, "--storage-driver": true,
	"--storage-opt": true, "--tmpdir": true, "--volumepath": true, "--cgroup-manager": true,
	"--conmon": true, "--events-backend": true, "--hooks-dir": true, "--imagestore": true,
	"--module": true, "--network-config-dir": true, "--network-cmd-path": true, "--db-backend": true,
	"--cdi-spec-dir": true, "--ssh": true, "--out": true, "--tls-ca": true,
	"--tls-cert": true, "--tls-details": true, "--tls-key": true,
	"--file": true, "--project-name": true, "--project-directory": true, "--env-file": true,
	"--profile": true, "--parallel": true, "--ansi": true, "--progress": true,
	"--pod-args": true, "--in-pod": true,
	"--filter": true, "--timeout": true, "--time": true, "--cidfile": true,
}

// containerArgs is a Docker or Podman command line read the way their option
// parser (pflag) reads it: words holds the subcommand path, then operands.
type containerArgs struct {
	words                       []string
	help, preview, volumes, all bool
}

func (c containerArgs) at(i int) string {
	if i < len(c.words) {
		return c.words[i]
	}
	return ""
}

// parseContainerArgs reads the arguments after the program name; group is
// "compose" for a standalone Compose binary. Words after -- are operands.
func parseContainerArgs(args []string, group string) containerArgs {
	var c containerArgs
	if group != "" {
		c.words = []string{group}
	}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--":
			c.words = append(c.words, args[i+1:]...)
			return c
		case strings.HasPrefix(arg, "--"):
			i += c.long(arg, args[i+1:])
		case len(arg) > 1 && arg[0] == '-':
			i += c.short(arg[1:], args[i+1:])
		default:
			c.words = append(c.words, arg)
		}
	}
	return c
}

// long reads --name or --name=value and returns how many words it consumed.
func (c *containerArgs) long(arg string, rest []string) int {
	key, value, assigned := strings.Cut(arg, "=")
	switch key {
	case "--help":
		c.help = optionOn(value, assigned)
	case "--dry-run":
		c.preview = optionOn(value, assigned)
	case "--volumes":
		c.volumes = optionNotOff(value, assigned)
	case "--all":
		c.all = optionNotOff(value, assigned)
	case "--rmi":
		// podman-compose's value is optional: never swallow the next option.
		if !assigned && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			return 1
		}
	default:
		if !assigned && len(rest) > 0 && (containerValueFlags[key] || strings.HasPrefix(key, "--podman-")) {
			return 1 // podman-compose's --podman-path and --podman-*-args
		}
	}
	return 0
}

// short reads a cluster such as -fv the way pflag does: an option that takes a
// value ends the cluster, and the rest of the word, or the next word, is it.
func (c *containerArgs) short(cluster string, rest []string) int {
	for j := 0; j < len(cluster); j++ {
		if strings.HasPrefix(cluster[j+1:], "=") {
			c.shortOption(cluster[j], cluster[j+2:], true)
			return 0
		}
		if c.shortTakesValue(cluster[j]) {
			if j+1 == len(cluster) && len(rest) > 0 {
				return 1
			}
			return 0
		}
		c.shortOption(cluster[j], "", false)
	}
	return 0
}

func (c *containerArgs) shortOption(letter byte, value string, assigned bool) {
	switch letter {
	case 'h':
		c.help = optionOn(value, assigned)
	case 'a':
		c.all = optionNotOff(value, assigned)
	case 'v':
		// Before any subcommand -v is --version; compose, rm and container
		// rm spell --volumes as -v.
		if group := c.at(0); group == "compose" || group == "rm" || group == "container" {
			c.volumes = optionNotOff(value, assigned)
		}
	}
}

// shortTakesValue reports whether a one-letter option takes a value where it
// appears: compose -f names a file only before the compose verb, and rm -l
// (--link, --latest) is a boolean.
func (c *containerArgs) shortTakesValue(letter byte) bool {
	values := "cHlpt" // --context/--connection, --host, --log-level, -p, -t
	switch group := c.at(0); {
	case group == "compose" && len(c.words) == 1:
		values = "cHlpft"
	case group == "rm" || group == "container":
		values = "t"
	}
	return strings.IndexByte(values, letter) >= 0
}

// deletion names the data deletions Docker and Podman spell alike.
func (c containerArgs) deletion(tool string) string {
	group, verb := c.at(0), c.at(1)
	switch {
	case c.help || c.preview:
		return ""
	case group == "volume" && (verb == "rm" || verb == "remove"):
		return tool + " volume rm"
	case group == "volume" && verb == "prune":
		return tool + " volume prune"
	case !c.volumes:
		return ""
	case group == "compose" && verb == "down", group == "system" && verb == "prune":
		return tool + " " + group + " " + verb + " --volumes"
	case group == "container" && (verb == "rm" || verb == "remove"):
		return tool + " container rm --volumes"
	case group == "rm":
		return tool + " rm --volumes"
	}
	return ""
}

// optionOn is true only for an option that is explicitly on: a malformed
// --help=x or --dry-run=x previews nothing.
func optionOn(value string, assigned bool) bool {
	on, err := strconv.ParseBool(value)
	return !assigned || err == nil && on
}

// optionNotOff is true unless the option is explicitly false.
func optionNotOff(value string, assigned bool) bool {
	return !assigned || !dockerFalse(value)
}

func dockerFalse(s string) bool {
	b, err := strconv.ParseBool(s)
	return err == nil && !b
}
