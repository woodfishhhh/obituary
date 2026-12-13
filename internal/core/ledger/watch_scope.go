package ledger

import (
	"fmt"
	"strings"
)

// WatchScopeConfig holds optional scope and recursive guardrail bounds for a
// WatchPolicy. Top-level policies normalize to empty/zero fields so ledgers
// without recursive policies stay on v18/v19 wire format.
type WatchScopeConfig struct {
	Scope          string `json:"scope,omitempty"`
	CleanEmptyDirs bool   `json:"cleanEmptyDirs,omitempty"`
	MaxDepth       int    `json:"maxDepth,omitempty"`
	MaxItems       int    `json:"maxItems,omitempty"`
}

// WatchScopePatch updates only explicitly supplied scope/guardrail fields on an
// existing WatchPolicy. Nil fields preserve their existing values.
type WatchScopePatch struct {
	Scope          *string
	CleanEmptyDirs *bool
	MaxDepth       *int
	MaxItems       *int
}

// EffectiveScope returns the canonical scope name ("top-level" or "recursive").
func (p WatchPolicy) EffectiveScope() string {
	if p.Scope == WatchScopeRecursive {
		return WatchScopeRecursive
	}
	return WatchScopeTopLevel
}

// IsRecursive reports whether the policy scans descendant files recursively.
func (p WatchPolicy) IsRecursive() bool {
	return p.Scope == WatchScopeRecursive
}

// EffectiveMaxDepth returns the active recursive depth limit (0 for top-level).
func (p WatchPolicy) EffectiveMaxDepth() int {
	return p.ScopeConfig().EffectiveMaxDepth()
}

// EffectiveMaxItems returns the active recursive item cap (0 for top-level).
func (p WatchPolicy) EffectiveMaxItems() int {
	return p.ScopeConfig().EffectiveMaxItems()
}

// EffectiveCleanEmptyDirs reports whether recursive empty-directory cleanup is active.
func (p WatchPolicy) EffectiveCleanEmptyDirs() bool {
	return p.IsRecursive() && p.CleanEmptyDirs
}

// ScopeConfig extracts the policy's normalized scope configuration.
func (p WatchPolicy) ScopeConfig() WatchScopeConfig {
	if !p.IsRecursive() {
		return WatchScopeConfig{}
	}
	return WatchScopeConfig{
		Scope:          WatchScopeRecursive,
		CleanEmptyDirs: p.CleanEmptyDirs,
		MaxDepth:       p.MaxDepth,
		MaxItems:       p.MaxItems,
	}
}

// ApplyScope writes normalized scope fields onto the policy.
func (p *WatchPolicy) ApplyScope(cfg WatchScopeConfig) {
	if cfg.EffectiveScope() != WatchScopeRecursive {
		p.Scope = ""
		p.CleanEmptyDirs = false
		p.MaxDepth = 0
		p.MaxItems = 0
		return
	}
	p.Scope = WatchScopeRecursive
	p.CleanEmptyDirs = cfg.CleanEmptyDirs
	p.MaxDepth = cfg.MaxDepth
	p.MaxItems = cfg.MaxItems
}

// EffectiveScope returns the canonical scope name ("top-level" or "recursive").
func (c WatchScopeConfig) EffectiveScope() string {
	if c.Scope == WatchScopeRecursive {
		return WatchScopeRecursive
	}
	return WatchScopeTopLevel
}

// IsRecursive reports whether the scope configuration enables recursive mode.
func (c WatchScopeConfig) IsRecursive() bool {
	return c.Scope == WatchScopeRecursive
}

// EffectiveMaxDepth returns the active recursive depth limit (0 for top-level).
func (c WatchScopeConfig) EffectiveMaxDepth() int {
	if !c.IsRecursive() {
		return 0
	}
	if c.MaxDepth <= 0 {
		return DefaultRecursiveMaxDepth
	}
	return min(c.MaxDepth, HardRecursiveMaxDepth)
}

// EffectiveMaxItems returns the active recursive item cap (0 for top-level).
func (c WatchScopeConfig) EffectiveMaxItems() int {
	if !c.IsRecursive() {
		return 0
	}
	if c.MaxItems <= 0 {
		return DefaultRecursiveMaxItems
	}
	return min(c.MaxItems, HardRecursiveMaxItems)
}

// Equal reports whether two WatchScopeConfig values have the same effective
// scope and recursive guardrail limits.
func (c WatchScopeConfig) Equal(other WatchScopeConfig) bool {
	if c.EffectiveScope() != other.EffectiveScope() {
		return false
	}
	if !c.IsRecursive() {
		return true
	}
	return c.CleanEmptyDirs == other.CleanEmptyDirs &&
		c.EffectiveMaxDepth() == other.EffectiveMaxDepth() &&
		c.EffectiveMaxItems() == other.EffectiveMaxItems()
}

// Validate checks individually supplied scope/guardrail patch fields.
func (p WatchScopePatch) Validate() error {
	if p.Scope != nil {
		if _, err := normalizeWatchScopeName(*p.Scope); err != nil {
			return err
		}
	}
	if p.MaxDepth != nil && (*p.MaxDepth < 0 || *p.MaxDepth > HardRecursiveMaxDepth) {
		return fmt.Errorf("max-depth must be between 1 and %d (or 0 for default %d)", HardRecursiveMaxDepth, DefaultRecursiveMaxDepth)
	}
	if p.MaxItems != nil && (*p.MaxItems < 0 || *p.MaxItems > HardRecursiveMaxItems) {
		return fmt.Errorf("max-items must be between 1 and %d (or 0 for default %d)", HardRecursiveMaxItems, DefaultRecursiveMaxItems)
	}
	return nil
}

// Apply merges non-nil patch fields onto base and normalizes/validates the result.
func (p WatchScopePatch) Apply(base WatchScopeConfig) (WatchScopeConfig, error) {
	if err := p.Validate(); err != nil {
		return WatchScopeConfig{}, err
	}
	merged := base
	switchedToTopLevel := false
	if p.Scope != nil {
		normScope, err := normalizeWatchScopeName(*p.Scope)
		if err != nil {
			return WatchScopeConfig{}, err
		}
		merged.Scope = normScope
		if normScope == "" {
			switchedToTopLevel = true
		}
	}
	if switchedToTopLevel {
		if p.CleanEmptyDirs == nil {
			merged.CleanEmptyDirs = false
		}
		if p.MaxDepth == nil {
			merged.MaxDepth = 0
		}
		if p.MaxItems == nil {
			merged.MaxItems = 0
		}
	}
	if p.CleanEmptyDirs != nil {
		merged.CleanEmptyDirs = *p.CleanEmptyDirs
	}
	if p.MaxDepth != nil {
		merged.MaxDepth = *p.MaxDepth
	}
	if p.MaxItems != nil {
		merged.MaxItems = *p.MaxItems
	}
	return NormalizeWatchScope(merged)
}

// NormalizeWatchScope validates and canonicalizes a policy's scope and recursive
// guardrail limits. Top-level scope canonicalizes to empty/zero fields so
// non-recursive ledgers stay compatible with v18/v19.
func NormalizeWatchScope(cfg WatchScopeConfig) (WatchScopeConfig, error) {
	scope, err := normalizeWatchScopeName(cfg.Scope)
	if err != nil {
		return WatchScopeConfig{}, err
	}
	if cfg.MaxDepth < 0 || cfg.MaxDepth > HardRecursiveMaxDepth {
		return WatchScopeConfig{}, fmt.Errorf("max-depth must be between 1 and %d (or 0 for default %d)", HardRecursiveMaxDepth, DefaultRecursiveMaxDepth)
	}
	if cfg.MaxItems < 0 || cfg.MaxItems > HardRecursiveMaxItems {
		return WatchScopeConfig{}, fmt.Errorf("max-items must be between 1 and %d (or 0 for default %d)", HardRecursiveMaxItems, DefaultRecursiveMaxItems)
	}
	if scope != WatchScopeRecursive {
		if cfg.CleanEmptyDirs {
			return WatchScopeConfig{}, fmt.Errorf("clean-empty-dirs only applies to recursive folder policies")
		}
		if cfg.MaxDepth > 0 || cfg.MaxItems > 0 {
			return WatchScopeConfig{}, fmt.Errorf("max-depth and max-items only apply to recursive folder policies")
		}
		return WatchScopeConfig{}, nil
	}
	return WatchScopeConfig{
		Scope:          WatchScopeRecursive,
		CleanEmptyDirs: cfg.CleanEmptyDirs,
		MaxDepth:       cfg.MaxDepth,
		MaxItems:       cfg.MaxItems,
	}, nil
}

func normalizeWatchScopeName(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", WatchScopeTopLevel:
		return "", nil
	case WatchScopeRecursive:
		return WatchScopeRecursive, nil
	default:
		return "", fmt.Errorf("scope must be %s or %s", WatchScopeTopLevel, WatchScopeRecursive)
	}
}

// WatchScopeTighterOrEqual reports whether next never widens the cleanup scope
// relative to old. Switching between top-level and recursive always changes
// which objects are eligible (nested files vs whole top-level directories) and
// therefore requires explicit approval/confirmation.
func WatchScopeTighterOrEqual(old, next WatchScopeConfig) bool {
	if old.EffectiveScope() != next.EffectiveScope() {
		return false
	}
	if !old.IsRecursive() {
		return true
	}
	if !old.CleanEmptyDirs && next.CleanEmptyDirs {
		return false
	}
	return next.EffectiveMaxDepth() <= old.EffectiveMaxDepth() &&
		next.EffectiveMaxItems() <= old.EffectiveMaxItems()
}
