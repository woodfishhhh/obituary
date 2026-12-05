package watch

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/textutil"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	folderwatch "github.com/woodfishhhh/obituary/internal/watch"
)

type options struct {
	list, asJSON, noDaemon             bool
	remove, age                        string
	minSize, maxSize                   string
	ignoreExts, onlyExts               []string
	removeID, policyID, clearExclusion int64
}

func NewCmd() *cobra.Command {
	o := &options{}
	cmd := &cobra.Command{
		Use:   "watch <directory> <lifespan> | watch --list | watch --remove <directory>",
		Short: "Give each top-level child of a folder its own lifespan",
		Args: func(cmd *cobra.Command, args []string) error {
			if o.list || o.remove != "" || o.removeID != 0 || o.clearExclusion != 0 {
				return cobra.NoArgs(cmd, args)
			}
			return cobra.ExactArgs(2)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error { return o.run(cmd, args) },
	}
	o.bindFlags(cmd)
	return cmd
}

func (o *options) bindFlags(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&o.list, "list", false, "list folder policies")
	cmd.Flags().StringVar(&o.remove, "remove", "", "remove a policy and cancel its registered lifespans")
	cmd.Flags().StringVar(&o.age, "age", ledger.WatchFirstSeen, "age basis: first-seen or modified (requires approval)")
	cmd.Flags().StringSliceVar(&o.ignoreExts, "ignore-ext", nil, "protect matching extensions from cleanup (repeatable or comma-separated, e.g. .pdf,.docx)")
	cmd.Flags().StringSliceVar(&o.onlyExts, "only-ext", nil, "only clean matching extensions; directories are skipped (e.g. .exe,.msi,.zip)")
	cmd.Flags().StringVar(&o.minSize, "min-size", "", "skip files smaller than this size; directories are skipped while a size filter is active (e.g. 10MB, 500KB; 0 clears)")
	cmd.Flags().StringVar(&o.maxSize, "max-size", "", "skip files larger than this size; directories are skipped while a size filter is active (e.g. 500MB, 2GB; 0 clears)")
	cmd.Flags().BoolVar(&o.asJSON, "json", false, "print JSON")
	cmd.Flags().BoolVar(&o.noDaemon, "no-daemon", false, "do not start the background runner")
	cmd.Flags().Int64Var(&o.removeID, "remove-id", 0, "remove a folder policy by ID, including missing paths")
	cmd.Flags().Int64Var(&o.policyID, "policy", 0, "policy ID whose exclusion should be cleared")
	cmd.Flags().Int64Var(&o.clearExclusion, "clear-exclusion", 0, "explicitly clear this exclusion ID (with --policy)")
	cmd.MarkFlagsMutuallyExclusive("list", "remove", "remove-id", "clear-exclusion", "age")
	for _, flag := range []string{"ignore-ext", "only-ext", "min-size", "max-size"} {
		cmd.MarkFlagsMutuallyExclusive("list", "remove", "remove-id", "clear-exclusion", flag)
	}
	cmd.MarkFlagsRequiredTogether("policy", "clear-exclusion")
	cmdutil.SetLocalizedHelp(cmd, func(l *i18n.Localizer, c *cobra.Command) {
		c.Flags().Lookup("ignore-ext").Usage = l.Text("cli.watch.flag_ignore_ext", nil)
		c.Flags().Lookup("only-ext").Usage = l.Text("cli.watch.flag_only_ext", nil)
		c.Flags().Lookup("min-size").Usage = l.Text("cli.watch.flag_min_size", nil)
		c.Flags().Lookup("max-size").Usage = l.Text("cli.watch.flag_max_size", nil)
	})
}

func (o *options) run(cmd *cobra.Command, args []string) error {
	svc, err := cmdutil.Open()
	if err != nil {
		return err
	}
	if o.list {
		return o.printPolicies(svc)
	}
	if o.removeID != 0 || o.clearExclusion != 0 {
		return o.changePolicy(svc)
	}
	if o.remove != "" {
		return o.removeByPath(svc)
	}
	path, err := expandHome(args[0])
	if err != nil {
		return err
	}
	p, err := o.setPolicy(cmd, svc, path, args[1])
	if err != nil {
		return err
	}
	if !o.noDaemon {
		cmdutil.EnsureDaemon(svc.Store.Home, o.asJSON)
	}
	if err := o.printPolicy(svc, p); err != nil {
		return err
	}
	return folderwatch.Reconcile(svc)
}

func (o *options) removeByPath(svc *lifecycle.Service) error {
	path, err := expandHome(o.remove)
	if err != nil {
		return err
	}
	if err := svc.RemoveWatch(path); err != nil {
		return err
	}
	if o.asJSON {
		return cmdutil.PrintJSON(map[string]string{"removed": path})
	}
	fmt.Println(cmdutil.Text("cli.watch.folder_policy_removed"), path)
	return nil
}

func (o *options) setPolicy(cmd *cobra.Command, svc *lifecycle.Service, path, lifespan string) (ledger.WatchPolicy, error) {
	if !o.hasFilterFlags(cmd) {
		return svc.SetWatch(path, lifespan, o.age)
	}
	patch, err := o.parseFilterPatch(cmd)
	if err != nil {
		return ledger.WatchPolicy{}, err
	}
	return svc.SetWatchWithFilterPatch(path, lifespan, o.age, patch)
}

func (o *options) hasFilterFlags(cmd *cobra.Command) bool {
	flags := cmd.Flags()
	return flags.Changed("ignore-ext") || flags.Changed("only-ext") || flags.Changed("min-size") || flags.Changed("max-size")
}

func (o *options) parseFilterPatch(cmd *cobra.Command) (ledger.WatchFilterPatch, error) {
	flags := cmd.Flags()
	var patch ledger.WatchFilterPatch
	if flags.Changed("ignore-ext") {
		exts := cleanExtSlice(o.ignoreExts)
		patch.IgnoreExts = &exts
	}
	if flags.Changed("only-ext") {
		exts := cleanExtSlice(o.onlyExts)
		patch.OnlyExts = &exts
	}
	if flags.Changed("min-size") {
		minBytes, err := config.ParseByteSize(o.minSize)
		if err != nil {
			return ledger.WatchFilterPatch{}, fmt.Errorf(cmdutil.Text("cli.watch.invalid_min_size"), err)
		}
		patch.MinSizeBytes = &minBytes
	}
	if flags.Changed("max-size") {
		maxBytes, err := config.ParseByteSize(o.maxSize)
		if err != nil {
			return ledger.WatchFilterPatch{}, fmt.Errorf(cmdutil.Text("cli.watch.invalid_max_size"), err)
		}
		patch.MaxSizeBytes = &maxBytes
	}
	return patch, patch.Validate()
}

func cleanExtSlice(raw []string) []string {
	if len(raw) == 1 && strings.TrimSpace(raw[0]) == "" {
		return nil
	}
	return raw
}

func (o *options) printPolicy(svc *lifecycle.Service, p ledger.WatchPolicy) error {
	if o.asJSON {
		return cmdutil.PrintJSON(p)
	}
	fmt.Printf(cmdutil.Text("cli.watch.age"), p.ID, p.Path, p.Lifespan, cmdutil.Localizer().Label(p.Age), cmdutil.Localizer().Label(p.Consent))
	printPolicyFilters(p)
	if p.Consent != ledger.ConsentApproved {
		return printWatchProposal(svc, p.ID)
	}
	return nil
}

func printPolicyFilters(p ledger.WatchPolicy) {
	if len(p.IgnoreExts) > 0 {
		fmt.Printf(cmdutil.Text("cli.watch.filter_ignore_ext"), strings.Join(p.IgnoreExts, ", "))
	}
	if len(p.OnlyExts) > 0 {
		fmt.Printf(cmdutil.Text("cli.watch.filter_only_ext"), strings.Join(p.OnlyExts, ", "))
	}
	if summary := formatSizeFilter(p.MinSizeBytes, p.MaxSizeBytes); summary != "" {
		fmt.Printf(cmdutil.Text("cli.watch.filter_size_range"), summary)
	}
}

func formatSizeFilter(minBytes, maxBytes int64) string {
	switch {
	case minBytes > 0 && maxBytes > 0:
		return textutil.Bytes(minBytes) + " .. " + textutil.Bytes(maxBytes)
	case minBytes > 0:
		return ">= " + textutil.Bytes(minBytes)
	case maxBytes > 0:
		return "<= " + textutil.Bytes(maxBytes)
	default:
		return ""
	}
}

func printWatchProposal(svc *lifecycle.Service, policyID int64) error {
	st, err := svc.Store.Read()
	if err != nil {
		return err
	}
	for _, p := range st.Proposals {
		if p.WatchID == policyID {
			fmt.Printf(cmdutil.Text("cli.watch.proposed"), p.ID)
			break
		}
	}
	return nil
}

func (o *options) changePolicy(svc *lifecycle.Service) error {
	if o.removeID != 0 {
		if err := svc.RemoveWatchID(o.removeID); err != nil {
			return err
		}
		if o.asJSON {
			return cmdutil.PrintJSON(map[string]int64{"removedId": o.removeID})
		}
		fmt.Printf(cmdutil.Text("cli.watch.folder_policy_removed_changepolicy"), o.removeID)
		return nil
	}
	if err := svc.ClearWatchExclusion(o.policyID, o.clearExclusion); err != nil {
		return err
	}
	if o.asJSON {
		return cmdutil.PrintJSON(map[string]int64{"policyId": o.policyID, "clearedExclusion": o.clearExclusion})
	}
	fmt.Printf(cmdutil.Text("cli.watch.folder_policy_exclusion_cleared"), o.policyID, o.clearExclusion)
	return nil
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path, nil
	}
	home, err := userdirs.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, strings.TrimLeft(path[1:], `/\`)), nil
}
