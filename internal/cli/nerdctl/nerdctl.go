package nerdctl

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/core/lifespan"
	nerdctlres "github.com/woodfishhhh/obituary/internal/nerdctl"
)

func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "nerdctl",
		Short: "Give standalone nerdctl containers a lifespan",
		Long:  "Track standalone non-Compose, non-Kubernetes nerdctl containers (containerd / Rancher Desktop) by immutable full ID, namespace and creation time. Expiry stops the container and retains its writable layer. Resurrection starts it. After [graveyard] retention_days, purge removes stopped containers without removing volumes or images. Kubernetes (k8s.io), Compose, service and --rm containers are refused.",
	}
	cmd.AddCommand(newAdd(), newList())
	return cmd
}

func newAdd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "add <container name|ID> <lifespan>",
		Short: "Register one standalone nerdctl container; expiry stops it",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := lifespan.ParseDuration(args[1])
			if err != nil {
				return err
			}
			svc, err := cmdutil.Open()
			if err != nil {
				return err
			}
			item, err := svc.WithContext(cmd.Context()).AddExternal(nerdctlres.KindContainer, args[0], lifecycle.AddOptions{ExpiresAt: time.Now().Add(d)})
			if err := cmdutil.Committed(err); err != nil {
				return err
			}
			cmdutil.EnsureDaemon(svc.Store.Home, asJSON)
			if asJSON {
				return cmdutil.PrintJSON(item)
			}
			fmt.Printf(cmdutil.Text("cli.nerdctl.expires"), item.ID, item.Path, cmdutil.When(item.ExpiresAt))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func newList() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List registered standalone nerdctl containers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			svc, err := cmdutil.Open()
			if err != nil {
				return err
			}
			st, err := svc.Store.Read()
			if err != nil {
				return err
			}
			items := []ledger.Item{}
			for _, it := range st.Items {
				if it.Kind == nerdctlres.KindContainer {
					items = append(items, it)
				}
			}
			if asJSON {
				return cmdutil.PrintJSON(items)
			}
			if len(items) == 0 {
				fmt.Println(cmdutil.Text("cli.nerdctl.no_containers_are_tracked"))
			}
			for _, it := range items {
				fmt.Printf(cmdutil.Text("cli.nerdctl.expires"), it.ID, it.Path, cmdutil.When(it.ExpiresAt))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}
