package nerdctl

import (
	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	nerdctlres "github.com/woodfishhhh/obituary/internal/nerdctl"
)

func NewCmd() *cobra.Command {
	return cmdutil.NewContainerCmd(cmdutil.ContainerCmdSpec{
		Use:        "nerdctl",
		Short:      "Give standalone nerdctl containers a lifespan",
		Long:       "Track standalone non-Compose, non-Kubernetes nerdctl containers (containerd / Rancher Desktop) by immutable full ID, namespace and creation time. Expiry stops the container and retains its writable layer. Resurrection starts it. After [graveyard] retention_days, purge removes stopped containers without removing volumes or images. Kubernetes (k8s.io), Compose, service and --rm containers are refused.",
		AddShort:   "Register one standalone nerdctl container; expiry stops it",
		ListShort:  "List registered standalone nerdctl containers",
		Kind:       nerdctlres.KindContainer,
		ExpiresKey: "cli.nerdctl.expires",
		EmptyKey:   "cli.nerdctl.no_containers_are_tracked",
	})
}
