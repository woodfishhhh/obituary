package docker

import (
	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func NewCmd() *cobra.Command {
	return cmdutil.NewContainerCmd(cmdutil.ContainerCmdSpec{
		Use:        "docker",
		Short:      "Give Docker containers a lifespan",
		Long:       "Track Docker containers by immutable full ID and creation time. Expiry stops the container and retains its writable layer. Resurrection starts it. After [graveyard] retention_days, purge removes stopped containers without removing volumes. This also applies in recycle mode. Images, volumes and networks are preserved.",
		AddShort:   "Register one Docker container; expiry stops it",
		ListShort:  "List registered Docker containers",
		Kind:       ledger.KindContainer,
		ExpiresKey: "cli.docker.expires",
		EmptyKey:   "cli.docker.no_containers_are_tracked",
		AddWithName: func(svc *lifecycle.Service, name string, opts lifecycle.AddOptions) (ledger.Item, error) {
			return svc.AddContainer(name, opts)
		},
	})
}
