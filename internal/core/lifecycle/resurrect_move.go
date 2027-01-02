package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

// EmptyGraveMergedDetail is audited and returned when a buried empty watch
// directory collides with an existing ordinary directory and its empty grave
// shell is cleanly merged instead of creating a "(resurrected)" copy.
const EmptyGraveMergedDetail = "original directory already exists; empty grave merged"

// From the first filesystem write through ledger commit, finish the transaction
// despite client cancellation. Preparation/move errors stay on the item; commit
// errors escape to the batch. Roll back only newly created parents before a move.
func (s *Service) restoreBurial(result *GraveResult, b Burial, state State) error {
	tx := s.WithContext(context.WithoutCancel(s.Store.Context()))
	if err := tx.cleanRecordedManifest(b, state); err != nil {
		result.Error = err.Error()
		return nil
	}
	chain, err := tx.prepareRestoreParent(b, b.Path)
	if err != nil {
		if chain != nil {
			result.Warning = errorText(chain.Rollback())
		}
		result.Err = restorePreparationError(filepath.Dir(b.Path), err)
		result.Error = result.Err.Error()
		return nil
	}
	parent := chain.RestoreParent
	moved := false
	defer func() {
		if !moved {
			result.Warning = errorText(chain.Rollback())
		}
		chain.Close()
	}()
	dest, pathUnavailable, mergedEmpty, err := s.renameResurrection(b, parent)
	if err != nil {
		result.Err, result.Error = err, err.Error()
		return tx.retainRestoreMismatch(b, err)
	}
	moved = true
	result.Action, result.Burial, result.Path = ActionResurrected, &b, dest
	if mergedEmpty {
		result.Detail = EmptyGraveMergedDetail
		return tx.commitMergedEmptyDirResurrection(result, b)
	}
	detail := resurrectionDetail(b.Path, dest, pathUnavailable)
	r, err := tx.commitResurrection(b, dest, detail, &restoreIntent{Parent: parent.Identity(), Name: filepath.Base(dest)})
	result.Warning = errorText(r.Warning)
	return err
}

// The handle-relative rename is the collision authority. Every name passes
// Guard and gets a durable intent; only name collisions retry, up to 1000 suffixes.
func (s *Service) renameResurrection(b Burial, parent RestoreParent) (string, bool, bool, error) {
	for n := 0; ; n++ {
		dest := resurrectName(b.Path, n)
		if err := s.checkResurrectionTarget(dest, parent); err != nil {
			return "", false, false, err
		}
		if err := writeRestoreIntent(b, parent, filepath.Base(dest)); err != nil {
			return "", false, false, err
		}
		actual, err := s.FS.MovePinnedInto(b.Grave, *b.Identity, parent, filepath.Base(dest))
		if err == nil {
			if actual != "" {
				return actual, false, false, nil
			}
			return dest, true, false, nil
		}
		if n == 0 && errors.Is(err, os.ErrExist) && s.canMergeExistingEmptyDirGrave(b, parent) {
			return b.Path, false, true, nil
		}
		if !errors.Is(err, os.ErrExist) || n == 1000 {
			return "", false, false, fmt.Errorf("#%d: %w", b.ID, err)
		}
	}
}

func (s *Service) canMergeExistingEmptyDirGrave(b Burial, parent RestoreParent) bool {
	if !b.IsDir || b.WatchID == 0 || b.Identity == nil || b.GraveID == nil {
		return false
	}
	target := filepath.Join(parent.Path(), filepath.Base(b.Path))
	info, err := os.Lstat(target)
	if err != nil || !info.IsDir() || isLink(info) || isReparse(info) {
		return false
	}
	got, err := s.FS.Identify(target)
	if err != nil || !corefs.SameVolume(got.Serial, parent.Identity().Serial) {
		return false
	}
	if _, err := s.verifyGrave(b); err != nil {
		return false
	}
	_, err = s.scanCleanableEmptyEntries(nil, b.WatchID, b.Grave, *b.Identity)
	return err == nil
}

func (s *Service) commitMergedEmptyDirResurrection(result *GraveResult, b Burial) error {
	manifest := filepath.Dir(b.Grave) + ".json"
	if err := os.Remove(manifest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	committed := false
	err := s.Store.UpdateGraveyard(func(st *State) error {
		if j := st.BurialIndex(b.ID); j >= 0 {
			if !sameBurial(st.Burials[j], b) {
				return fmt.Errorf("burial changed during resurrection: %w", ErrUnsafe)
			}
			st.Stats.Resurrected++
			st.Stats.ResurrectedBytes += st.Burials[j].Size
			st.Burials = append(st.Burials[:j], st.Burials[j+1:]...)
			committed = true
		}
		return nil
	})
	if commitFailed(err) {
		return fmt.Errorf("empty directory merge for %s failed ledger commit: %w", b.Path, err)
	}
	if committed {
		err = errors.Join(err, s.Store.RecordCommitted(Event{
			Time:   s.now(),
			Action: ActionResurrected,
			ID:     b.ID,
			Path:   b.Path,
			Detail: EmptyGraveMergedDetail,
		}))
	}
	if purgeErr := s.purgeVerified(b); purgeErr != nil {
		result.Warning = errorText(purgeErr)
	}
	return err
}

func (s *Service) checkResurrectionTarget(dest string, parent RestoreParent) error {
	for _, path := range []string{dest, filepath.Join(parent.Path(), filepath.Base(dest))} {
		if reason := s.Guard.ProtectedReason(path); reason != "" {
			return &RefusedError{Path: path, Reason: reason}
		}
	}
	return nil
}

func resurrectionDetail(original, dest string, pathUnavailable bool) string {
	detail := ""
	if !samePath(dest, original) {
		detail = "restored from " + original
	}
	if pathUnavailable {
		detail = strings.TrimSpace(detail + " actual restored path unavailable; expected path used")
	}
	return detail
}

func resurrectName(path string, n int) string {
	if n == 0 {
		return path
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	suffix := " (resurrected)"
	if n > 1 {
		suffix = fmt.Sprintf(" (resurrected %d)", n)
	}
	// If the extension consumes the suffix budget, shorten the whole name.
	// Keep ordinary extensions, but never sacrifice a legal collision suffix.
	if filenameUnits(suffix+ext) >= 255 {
		ext = ""
	}
	stem := strings.TrimSuffix(base, ext)
	budget := 255 - filenameUnits(suffix+ext)
	units := 0
	for i, r := range stem {
		units += filenameRuneUnits(r)
		if units > budget {
			stem = stem[:i]
			break
		}
	}
	return filepath.Join(filepath.Dir(path), stem+suffix+ext)
}

func filenameUnits(name string) int {
	if runtime.GOOS != "windows" {
		return len(name)
	}
	return len(utf16.Encode([]rune(name)))
}

func filenameRuneUnits(r rune) int {
	if runtime.GOOS != "windows" {
		return utf8.RuneLen(r)
	}
	return utf16.RuneLen(r)
}
