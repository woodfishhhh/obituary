package contextmenu

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/core/lifespan"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

func NewCmd() *cobra.Command {
	var notify bool
	cmd := &cobra.Command{
		Use: "context-menu <1d|7d|30d|bury|resurrect|policy|spare> [path]...", Hidden: true, Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			okCount, failCount, err := dispatchMenuAction(cmd, args[0], args[1:])
			if notify {
				deliverActionNotification(args[0], okCount, failCount, err)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&notify, "notify", false, "show a desensitized desktop notification summary")
	return cmd
}

func dispatchMenuAction(cmd *cobra.Command, action string, paths []string) (int, int, error) {
	switch action {
	case "1d", "7d", "30d":
		if len(paths) == 0 {
			return 0, 1, errors.New(cmdutil.Text("cli.add.give_a_duration_after_the_paths_for"))
		}
		return markSelection(action, paths)
	case "bury":
		if len(paths) == 0 {
			return 0, 1, errors.New(cmdutil.Text("cli.context_menu.spare_requires_path"))
		}
		return burySelection(cmd, paths)
	case "policy":
		if len(paths) == 0 {
			return 0, 1, errors.New(cmdutil.Text("cli.context_menu.policy_requires_path"))
		}
		return proposePolicies(cmd, paths)
	case "spare":
		if len(paths) == 0 {
			return 0, 1, errors.New(cmdutil.Text("cli.context_menu.spare_requires_path"))
		}
		return spareSelection(cmd, paths)
	case "resurrect":
		if err := resurrectLatest(cmd); err != nil {
			return 0, 1, err
		}
		return 1, 0, nil
	default:
		return 0, 1, fmt.Errorf(cmdutil.Text("cli.context_menu.unknown_context_menu_action"), action)
	}
}

func markSelection(duration string, paths []string) (int, int, error) {
	d, err := lifespan.ParseDuration(duration)
	if err != nil {
		return 0, len(paths), err
	}
	svc, err := cmdutil.Open()
	if err != nil {
		return 0, len(paths), err
	}
	results, err := svc.Add(paths, lifecycle.AddOptions{ExpiresAt: time.Now().Add(d)})
	if err := cmdutil.Committed(err); err != nil {
		return 0, len(paths), err
	}
	reportErr := cmdutil.Report(results, false)
	if cmdutil.AnyOK(results) {
		_ = cmdutil.EnsureDaemon(svc.Store.Home, false)
	}
	okCount, failCount := countResults(results)
	return okCount, failCount, reportErr
}

func burySelection(cmd *cobra.Command, paths []string) (int, int, error) {
	svc, err := cmdutil.Open()
	if err != nil {
		return 0, len(paths), err
	}
	svc, err = cmdutil.BeginBurial(svc.WithContext(cmd.Context()))
	if err != nil {
		return 0, len(paths), err
	}
	results, err := svc.Bury(paths, false, "")
	for _, r := range results {
		if r.Action == ledger.ActionBuried || r.Action == ledger.ActionRecoveryPending {
			_ = cmdutil.EnsureDaemon(svc.Store.Home, false)
			break
		}
	}
	reportErr := reportMenuBurials(results)
	okCount, failCount := countGraveResults(results)
	if err := cmdutil.Committed(err); err != nil {
		if failCount == 0 {
			failCount = max(1, len(paths)-okCount)
		}
		return okCount, failCount, err
	}
	return okCount, failCount, reportErr
}

func reportMenuBurials(results []lifecycle.GraveResult) error {
	language := cmdutil.Localizer()
	unit := cmdutil.SizeUnit()
	return cmdutil.ReportBury(results, false, func(r lifecycle.GraveResult) string {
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
}

func proposePolicies(cmd *cobra.Command, paths []string) (int, int, error) {
	svc, err := cmdutil.Open()
	if err != nil {
		return 0, len(paths), err
	}
	svc = svc.WithContext(cmd.Context())
	okCount, failCount := 0, 0
	var failures []error
	for _, path := range paths {
		p, err := svc.SetWatch(path, "30d", ledger.WatchFirstSeen)
		if err != nil {
			failCount++
			failures = append(failures, err)
			continue
		}
		st, err := svc.Store.Read()
		if err != nil {
			failCount++
			failures = append(failures, err)
			continue
		}
		okCount++
		fmt.Fprintf(cmd.OutOrStdout(), cmdutil.Text("cli.context_menu.folder_policy"), p.ID, p.Path, p.Lifespan, p.Age, p.Consent)
		for _, proposal := range st.Proposals {
			if proposal.WatchID == p.ID {
				fmt.Fprintf(cmd.OutOrStdout(), cmdutil.Text("cli.watch.proposed"), proposal.ID)
			}
		}
	}
	return okCount, failCount, errors.Join(failures...)
}

func spareSelection(cmd *cobra.Command, paths []string) (int, int, error) {
	svc, err := cmdutil.Open()
	if err != nil {
		return 0, len(paths), err
	}
	svc = svc.WithContext(cmd.Context())
	results, err := svc.SparePaths(paths)
	if err := cmdutil.Committed(err); err != nil {
		return 0, len(paths), err
	}
	for _, r := range results {
		switch {
		case r.Error != "":
			fmt.Fprintln(cmd.ErrOrStderr(), cmdutil.Text("cli.error_prefix"), cmdutil.ReferenceText(cmdutil.Localizer(), r.Err, r.Error))
		case r.Action == ledger.ActionCanceled && r.Item != nil:
			fmt.Fprintf(cmd.OutOrStdout(), cmdutil.Text("cli.context_menu.spared"), r.Item.ID, r.Item.Path)
		default:
			path := r.Ref
			if r.Item != nil && r.Item.Path != "" {
				path = r.Item.Path
			}
			fmt.Fprintf(cmd.OutOrStdout(), cmdutil.Text("cli.context_menu.spared_untracked"), path)
		}
	}
	okCount, failCount := countResults(results)
	if lifecycle.Failed(results) {
		return okCount, failCount, cmdutil.ErrReported
	}
	return okCount, failCount, nil
}

func resurrectLatest(cmd *cobra.Command) error {
	svc, err := cmdutil.Open()
	if err != nil {
		return err
	}
	svc = svc.WithContext(cmd.Context())
	view, err := svc.ReadGraveyard()
	if err := cmdutil.Committed(err); err != nil {
		return err
	}
	ref, restored, err := latest(view)
	if err != nil {
		return err
	}
	if restored != nil {
		return cmdutil.ReportGraves([]lifecycle.GraveResult{*restored}, false, restoredText)
	}
	rows, err := svc.Resurrect([]string{ref})
	reportErr := cmdutil.ReportGraves(rows, false, restoredText)
	return errors.Join(cmdutil.Committed(err), reportErr)
}

func restoredText(r lifecycle.GraveResult) string {
	return fmt.Sprintf(cmdutil.Text("cli.context_menu.resurrected"), r.Burial.ID, r.Path)
}

func latest(view *lifecycle.GraveyardView) (string, *lifecycle.GraveResult, error) {
	// A scan/recovery problem must not silently select an older deletion.
	for _, pending := range view.Pending {
		if pending.Burial == nil || !slices.ContainsFunc(view.Restored, func(r lifecycle.GraveResult) bool { return r.Burial.ID == pending.Burial.ID }) {
			return "", nil, errors.New(cmdutil.Text("cli.context_menu.recovery_needed"))
		}
	}
	var best *ledger.Burial
	var receipt *lifecycle.GraveResult
	for _, b := range view.Burials {
		if newer(b, best) {
			copy := b
			best, receipt = &copy, nil
		}
	}
	for _, r := range view.Restored {
		if newer(*r.Burial, best) {
			copy := r
			best, receipt = r.Burial, &copy
		}
	}
	if best == nil {
		return "", nil, errors.New(cmdutil.Text("cli.context_menu.empty"))
	}
	return strconv.FormatInt(best.ID, 10), receipt, nil
}

func newer(b ledger.Burial, best *ledger.Burial) bool {
	return best == nil || b.BuriedAt.After(best.BuriedAt) || b.BuriedAt.Equal(best.BuriedAt) && b.ID > best.ID
}
