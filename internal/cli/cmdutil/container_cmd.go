package cmdutil

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/core/lifespan"
)

// ContainerCmdSpec configures a container runtime CLI command group (`add`/`list`).
type ContainerCmdSpec struct {
	Use         string
	Short       string
	Long        string
	AddShort    string
	ListShort   string
	Kind        string
	ExpiresKey  string
	EmptyKey    string
	AddWithName func(*lifecycle.Service, string, lifecycle.AddOptions) (ledger.Item, error)
}

// NewContainerCmd builds the standard `<runtime> add|list` cobra command group.
func NewContainerCmd(spec ContainerCmdSpec) *cobra.Command {
	cmd := &cobra.Command{Use: spec.Use, Short: spec.Short, Long: spec.Long}
	cmd.AddCommand(newContainerAddCmd(spec), newContainerListCmd(spec))
	return cmd
}

func newContainerAddCmd(spec ContainerCmdSpec) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "add <container name|ID> <lifespan>",
		Short: spec.AddShort,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := lifespan.ParseDuration(args[1])
			if err != nil {
				return err
			}
			svc, err := Open()
			if err != nil {
				return err
			}
			svcCtx := svc.WithContext(cmd.Context())
			opts := lifecycle.AddOptions{ExpiresAt: time.Now().Add(d)}
			var item ledger.Item
			if spec.AddWithName != nil {
				item, err = spec.AddWithName(svcCtx, args[0], opts)
			} else {
				item, err = svcCtx.AddExternal(spec.Kind, args[0], opts)
			}
			if err := Committed(err); err != nil {
				return err
			}
			EnsureDaemon(svc.Store.Home, asJSON)
			if asJSON {
				return PrintJSON(item)
			}
			fmt.Printf(Text(spec.ExpiresKey), item.ID, item.Path, When(item.ExpiresAt))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func newContainerListCmd(spec ContainerCmdSpec) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: spec.ListShort,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			svc, err := Open()
			if err != nil {
				return err
			}
			st, err := svc.Store.Read()
			if err != nil {
				return err
			}
			items := []ledger.Item{}
			for _, it := range st.Items {
				if it.Kind == spec.Kind {
					items = append(items, it)
				}
			}
			if asJSON {
				return PrintJSON(items)
			}
			if len(items) == 0 {
				fmt.Println(Text(spec.EmptyKey))
			}
			for _, it := range items {
				fmt.Printf(Text(spec.ExpiresKey), it.ID, it.Path, When(it.ExpiresAt))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}
