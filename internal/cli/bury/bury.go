package bury

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

func NewCmd() *cobra.Command {
	var (
		force, asJSON, dockerVolume bool
		note                        string
	)
	cmd := &cobra.Command{
		Use:   "bury <path>...",
		Short: "Move paths using the configured deletion mode; recovery depends on that mode",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			svc, err := cmdutil.Open()
			if err != nil {
				return err
			}
			svc, err = cmdutil.BeginBurial(svc.WithContext(cmd.Context()))
			if err != nil {
				return err
			}
			var results []lifecycle.GraveResult
			if dockerVolume {
				results, err = svc.BuryDockerVolumes(args, note)
			} else {
				results, err = svc.Bury(args, force, note)
			}
			for _, r := range results {
				if r.Action == ledger.ActionBuried || r.Action == ledger.ActionRecoveryPending {
					cmdutil.EnsureDaemon(svc.Store.Home, asJSON)
					break
				}
			}
			language := cmdutil.Localizer()
			unit := cmdutil.SizeUnit()
			reportErr := cmdutil.ReportBury(results, asJSON, func(r lifecycle.GraveResult) string {
				if r.Action == ledger.ActionRecycled {
					return language.Text("cli.bury.recycled", map[string]any{"Action": language.Label(r.Action), "Ref": r.Ref})
				}
				if r.Action == ledger.ActionResurrected && r.Burial != nil {
					return language.Text("cli.bury.resurrected", map[string]any{"ID": r.Burial.ID, "Path": r.Path})
				}
				if r.Burial == nil {
					return fmt.Sprintf("%-8s %s", cmdutil.Column(language, language.Label(r.Action)), r.Ref)
				}
				return language.Text("cli.bury.buried", map[string]any{
					"ID": r.Burial.ID, "Path": r.Burial.Path, "Size": sizeunit.Format(r.Burial.Size, unit),
					"PurgeAt": r.Burial.PurgeAt.Local().Format(cmdutil.TimeLayout),
				})
			})
			if err := cmdutil.Committed(err); err != nil {
				return err
			}
			return reportErr
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "allow folders that contain a .git repository")
	cmd.Flags().BoolVar(&dockerVolume, "docker-volume", false, "treat operands as Docker volume names")
	cmd.Flags().StringVar(&note, "note", "", "free-text note kept with the burial")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	cmdutil.SetBurialHelp(cmd)
	return cmd
}
