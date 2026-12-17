package watch

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	folderwatch "github.com/woodfishhhh/obituary/internal/watch"
)

type options struct {
	list, asJSON, noDaemon, applyExisting bool
	remove, age                           string
	minSize, maxSize                      string
	ignoreDirs, ignoreExts, onlyExts      []string
	scope                                 string
	cleanEmptyDirs                        bool
	maxDepth, maxItems                    int
	removeID, policyID, clearExclusion    int64
}

type watchPolicyJSON struct {
	ledger.WatchPolicy
	Reapply        *lifecycle.WatchReapplyResult  `json:"reapply,omitempty"`
	ReapplyPreview *lifecycle.WatchReapplyPreview `json:"reapplyPreview,omitempty"`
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
	cmd.Flags().StringSliceVar(&o.ignoreDirs, "ignore-dir", nil, "protect matching subfolders from cleanup (repeatable or comma-separated, .gitignore syntax, e.g. deps,android/ndk/deps,**/vendor)")
	cmd.Flags().StringSliceVar(&o.ignoreExts, "ignore-ext", nil, "protect matching extensions from cleanup (repeatable or comma-separated, e.g. .pdf,.docx)")
	cmd.Flags().StringSliceVar(&o.onlyExts, "only-ext", nil, "only clean matching extensions; directories are skipped (e.g. .exe,.msi,.zip)")
	cmd.Flags().StringVar(&o.minSize, "min-size", "", "skip files smaller than this size; directories are skipped while a size filter is active (e.g. 10MB, 500KB; 0 clears)")
	cmd.Flags().StringVar(&o.maxSize, "max-size", "", "skip files larger than this size; directories are skipped while a size filter is active (e.g. 500MB, 2GB; 0 clears)")
	cmd.Flags().StringVar(&o.scope, "scope", "", "scan scope: top-level (default) or recursive (manages nested files only; disables Explorer/Finder labels)")
	cmd.Flags().BoolVar(&o.cleanEmptyDirs, "clean-empty-dirs", false, "propose burial of empty leaf subdirectories after staying empty for lifespan (recursive scope only; protects desktop.ini)")
	cmd.Flags().IntVar(&o.maxDepth, "max-depth", 0, "maximum folder depth for recursive policies (1-8, default 8)")
	cmd.Flags().IntVar(&o.maxItems, "max-items", 0, "maximum active tracked items for recursive policies (1-1000, default 500; oldest-mtime sliding window)")
	cmd.Flags().BoolVar(&o.applyExisting, "apply-existing", false, "also recalculate existing active items under this folder policy (takes effect once approved; custom lifespans are preserved)")
	cmd.Flags().BoolVar(&o.asJSON, "json", false, "print JSON")
	cmd.Flags().BoolVar(&o.noDaemon, "no-daemon", false, "do not start the background runner")
	cmd.Flags().Int64Var(&o.removeID, "remove-id", 0, "remove a folder policy by ID, including missing paths")
	cmd.Flags().Int64Var(&o.policyID, "policy", 0, "policy ID whose exclusion should be cleared")
	cmd.Flags().Int64Var(&o.clearExclusion, "clear-exclusion", 0, "explicitly clear this exclusion ID (with --policy)")
	cmd.MarkFlagsMutuallyExclusive("list", "remove", "remove-id", "clear-exclusion", "age")
	for _, flag := range []string{"ignore-dir", "ignore-ext", "only-ext", "min-size", "max-size", "scope", "clean-empty-dirs", "max-depth", "max-items", "apply-existing"} {
		cmd.MarkFlagsMutuallyExclusive("list", "remove", "remove-id", "clear-exclusion", flag)
	}
	cmd.MarkFlagsRequiredTogether("policy", "clear-exclusion")
	cmdutil.SetLocalizedHelp(cmd, func(l *i18n.Localizer, c *cobra.Command) {
		c.Flags().Lookup("ignore-dir").Usage = l.Text("cli.watch.flag_ignore_dir", nil)
		c.Flags().Lookup("ignore-ext").Usage = l.Text("cli.watch.flag_ignore_ext", nil)
		c.Flags().Lookup("only-ext").Usage = l.Text("cli.watch.flag_only_ext", nil)
		c.Flags().Lookup("min-size").Usage = l.Text("cli.watch.flag_min_size", nil)
		c.Flags().Lookup("max-size").Usage = l.Text("cli.watch.flag_max_size", nil)
		c.Flags().Lookup("scope").Usage = l.Text("cli.watch.flag_scope", nil)
		c.Flags().Lookup("clean-empty-dirs").Usage = l.Text("cli.watch.flag_clean_empty_dirs", nil)
		c.Flags().Lookup("max-depth").Usage = l.Text("cli.watch.flag_max_depth", nil)
		c.Flags().Lookup("max-items").Usage = l.Text("cli.watch.flag_max_items", nil)
		c.Flags().Lookup("apply-existing").Usage = l.Text("cli.watch.flag_apply_existing", nil)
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
	reapply, reapplyPreview, err := o.handleApplyExisting(svc, p)
	if err != nil {
		return err
	}
	if !o.noDaemon {
		cmdutil.EnsureDaemon(svc.Store.Home, o.asJSON)
	}
	if err := o.printPolicy(svc, p, reapply, reapplyPreview); err != nil {
		return err
	}
	return folderwatch.Reconcile(svc)
}

func (o *options) handleApplyExisting(svc *lifecycle.Service, p ledger.WatchPolicy) (*lifecycle.WatchReapplyResult, *lifecycle.WatchReapplyPreview, error) {
	if !o.applyExisting {
		return nil, nil, nil
	}
	prev, err := svc.PreviewWatchReapply(p.ID, p.Lifespan, p.Age)
	if err != nil {
		return nil, nil, err
	}
	if ledger.ExplicitlyApproved(p) {
		// Policy only stays approved when zero existing items require recalculation;
		// never mutate existing lifespans from CLI without going through obit approve.
		res := lifecycle.WatchReapplyResult{
			SkippedCustomCount: prev.SkippedCustomCount,
			SkippedErrorCount:  prev.SkippedErrorCount,
		}
		return &res, nil, nil
	}
	return nil, &prev, nil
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
	filters, scope := o.hasFilterFlags(cmd), o.hasScopeFlags(cmd)
	if !filters && !scope {
		return svc.SetWatchWithOptions(path, lifespan, o.age, o.applyExisting)
	}
	opts := lifecycle.WatchSetOptions{ApplyToExisting: o.applyExisting}
	if filters {
		patch, err := o.parseFilterPatch(cmd, svc, path)
		if err != nil {
			return ledger.WatchPolicy{}, err
		}
		opts.Filters = &patch
	}
	if scope {
		patch, err := o.parseScopePatch(cmd)
		if err != nil {
			return ledger.WatchPolicy{}, err
		}
		opts.Scope = &patch
	}
	return svc.SetWatchWithConfig(path, lifespan, o.age, opts)
}

func (o *options) hasScopeFlags(cmd *cobra.Command) bool {
	flags := cmd.Flags()
	return flags.Changed("scope") || flags.Changed("clean-empty-dirs") || flags.Changed("max-depth") || flags.Changed("max-items")
}

func (o *options) parseScopePatch(cmd *cobra.Command) (ledger.WatchScopePatch, error) {
	flags := cmd.Flags()
	var patch ledger.WatchScopePatch
	if flags.Changed("scope") {
		patch.Scope = &o.scope
	}
	if flags.Changed("clean-empty-dirs") {
		patch.CleanEmptyDirs = &o.cleanEmptyDirs
	}
	if flags.Changed("max-depth") {
		patch.MaxDepth = &o.maxDepth
	}
	if flags.Changed("max-items") {
		patch.MaxItems = &o.maxItems
	}
	if err := patch.Validate(); err != nil {
		return ledger.WatchScopePatch{}, fmt.Errorf(cmdutil.Text("cli.watch.invalid_scope"), err)
	}
	return patch, nil
}

func (o *options) hasFilterFlags(cmd *cobra.Command) bool {
	flags := cmd.Flags()
	return flags.Changed("ignore-dir") || flags.Changed("ignore-ext") || flags.Changed("only-ext") || flags.Changed("min-size") || flags.Changed("max-size")
}

func (o *options) parseFilterPatch(cmd *cobra.Command, svc *lifecycle.Service, watchDir string) (ledger.WatchFilterPatch, error) {
	flags := cmd.Flags()
	var patch ledger.WatchFilterPatch
	if flags.Changed("ignore-dir") {
		dirs, err := resolveCLIIgnoreDirs(svc, watchDir, cleanExtSlice(o.ignoreDirs))
		if err != nil {
			return ledger.WatchFilterPatch{}, fmt.Errorf(cmdutil.Text("cli.watch.invalid_ignore_dir"), err)
		}
		patch.IgnoreDirs = &dirs
	}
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

func (o *options) printPolicy(svc *lifecycle.Service, p ledger.WatchPolicy, reapply *lifecycle.WatchReapplyResult, preview *lifecycle.WatchReapplyPreview) error {
	if o.asJSON {
		if reapply == nil && preview == nil {
			return cmdutil.PrintJSON(p)
		}
		return cmdutil.PrintJSON(watchPolicyJSON{WatchPolicy: p, Reapply: reapply, ReapplyPreview: preview})
	}
	fmt.Printf(cmdutil.Text("cli.watch.age"), p.ID, p.Path, p.Lifespan, cmdutil.Localizer().Label(p.Age), cmdutil.Localizer().Label(p.Consent))
	printPolicyFilters(p)
	if reapply != nil {
		fmt.Printf(cmdutil.Text("cli.watch.reapply_done"), reapply.RecalculatedCount, reapply.ShortenedCount, reapply.SkippedCustomCount, reapply.SkippedErrorCount)
	}
	if p.Consent != ledger.ConsentApproved {
		if err := printWatchProposal(svc, p.ID); err != nil {
			return err
		}
		if preview != nil {
			fmt.Printf(cmdutil.Text("cli.watch.reapply_pending"), preview.AffectedCount, preview.ShortenedCount, preview.ImmediateCount, preview.SkippedCustomCount)
		}
	}
	return nil
}

func printPolicyFilters(p ledger.WatchPolicy) {
	if p.IsRecursive() {
		fmt.Printf(cmdutil.Text("cli.watch.scope_recursive"), p.EffectiveMaxDepth(), p.EffectiveMaxItems())
		if p.CleanEmptyDirs {
			fmt.Print(cmdutil.Text("cli.watch.clean_empty_dirs"))
		}
	}
	if len(p.IgnoreDirs) > 0 {
		fmt.Printf(cmdutil.Text("cli.watch.filter_ignore_dir"), strings.Join(p.IgnoreDirs, ", "))
	}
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
	unit := cmdutil.SizeUnit()
	switch {
	case minBytes > 0 && maxBytes > 0:
		return sizeunit.Format(minBytes, unit) + " .. " + sizeunit.Format(maxBytes, unit)
	case minBytes > 0:
		return ">= " + sizeunit.Format(minBytes, unit)
	case maxBytes > 0:
		return "<= " + sizeunit.Format(maxBytes, unit)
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

func resolveCLIIgnoreDirs(svc *lifecycle.Service, watchDir string, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	watchReal := ""
	if svc != nil && svc.FS != nil {
		if r, err := svc.FS.RealPath(watchDir); err == nil {
			watchReal = r
		}
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		expanded, err := expandHome(trimmed)
		if err != nil {
			return nil, err
		}
		if shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, trimmed, expanded, runtime.GOOS, os.Lstat) {
			norm, err := svc.ResolveWatchIgnoreDirAt(watchDir, expanded)
			if err != nil {
				return nil, err
			}
			out = append(out, norm)
			continue
		}
		out = append(out, trimmed)
	}
	return out, nil
}

func shouldResolveAbsIgnoreDirForOS(watchDir, watchReal, raw, expanded, goos string, lstat func(string) (os.FileInfo, error)) bool {
	if raw == "~" || strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`) {
		return true
	}
	if goos == "windows" {
		return isWindowsAbsPath(expanded)
	}
	if !strings.HasPrefix(expanded, "/") {
		return false
	}
	cleanExp := path.Clean(strings.ReplaceAll(expanded, `\`, "/"))
	if cleanExp == "/" {
		return true
	}
	for _, root := range []string{watchDir, watchReal} {
		if posixSameOrInside(cleanExp, root) {
			return true
		}
	}
	// Preserve root-anchored single-segment .gitignore rules (e.g. "/bin",
	// "/tmp", "/var", "/lib", "/deps") even when a same-named directory exists
	// at OS root '/'. Only treat multi-segment existing OS paths outside the
	// watched folder as absolute filesystem paths.
	trimmed := strings.TrimPrefix(cleanExp, "/")
	if !strings.Contains(trimmed, "/") {
		return false
	}
	if lstat != nil {
		if _, err := lstat(cleanExp); err == nil {
			return true
		}
	}
	return false
}

func isWindowsAbsPath(s string) bool {
	if strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//") {
		return true
	}
	return len(s) >= 3 && ((s[0] >= 'a' && s[0] <= 'z') || (s[0] >= 'A' && s[0] <= 'Z')) && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func posixSameOrInside(target, root string) bool {
	if root == "" || !strings.HasPrefix(root, "/") {
		return false
	}
	cleanRoot := path.Clean(strings.ReplaceAll(root, `\`, "/"))
	return target == cleanRoot || strings.HasPrefix(target, cleanRoot+"/")
}
