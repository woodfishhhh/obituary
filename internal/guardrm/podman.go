package guardrm

import "strings"

// podmanReason refuses every Podman deletion in Suggest. Podman keeps its own
// storage, so `obit bury --docker-volume` would act on another engine's data.
const podmanReason = "Podman volumes and data have no obit equivalent"

// podmanDeletion checks podman / podman.exe arguments in command position. It
// shares Docker's option reading and adds podman system reset, which deletes
// every container, image, pod and volume on the machine.
func podmanDeletion(args []string) string {
	c := parseContainerArgs(args, "")
	switch group, verb := c.at(0), c.at(1); {
	case c.help || c.preview:
		return ""
	case group == "system" && verb == "reset":
		return "podman system reset"
	case group == "volume" && (verb == "rm" || verb == "remove") && !c.all && namesNoVolume(c.words[2:]):
		return ""
	}
	return c.deletion("podman")
}

// namesNoVolume reports operands that cannot name a volume: Podman names start
// with a letter or digit, so `podman volume rm -- --help` removes nothing. No
// operands still counts as a deletion: xargs supplies them at run time.
// ponytail: `xargs podman volume rm -- --help` passes; its names arrive after
// the inert operand. Carry an xargs marker into commandDeletion if that matters.
func namesNoVolume(operands []string) bool {
	for _, operand := range operands {
		if !strings.HasPrefix(operand, "-") {
			return false
		}
	}
	return len(operands) > 0
}

// podmanSuggestion returns podmanReason for a Podman deletion, so a hook
// denies it with guidance instead of looking for a rewrite.
func podmanSuggestion(words []word) string {
	values := make([]string, len(words))
	for i, w := range words {
		values[i] = w.value
	}
	if strings.HasPrefix(commandDeletion(values, false), "podman") {
		return podmanReason
	}
	return ""
}
