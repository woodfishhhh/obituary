package podman

import (
	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	podmanres "github.com/woodfishhhh/obituary/internal/podman"
)

func NewCmd() *cobra.Command {
	return cmdutil.NewContainerCmd(cmdutil.ContainerCmdSpec{
		Use:        "podman",
		Short:      "Give standalone Podman containers a lifespan",
		Long:       "Track standalone non-Pod Podman containers by immutable full ID and creation time. Expiry stops the container and retains its writable layer. Resurrection starts it. After [graveyard] retention_days, purge removes stopped containers without removing volumes or images. Pod members and --rm containers are refused.",
		AddShort:   "Register one standalone Podman container; expiry stops it",
		ListShort:  "List registered standalone Podman containers",
		Kind:       podmanres.KindContainer,
		ExpiresKey: "cli.podman.expires",
		EmptyKey:   "cli.podman.no_containers_are_tracked",
	})
}
