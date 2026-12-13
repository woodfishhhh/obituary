//go:build linux || darwin

package explorer

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/winfs"
	"golang.org/x/sys/unix"
)

type tagWrite struct {
	key, path, owned, want string
	before, encoded        []byte
	mutateXattr            bool
	removeAttr             bool
	r                      directory
}

func projectLabels(svc *lifecycle.Service, index string, state ledger.State, receipts map[string]directory, options Options) error {
	lastPersisted, hasBaseline := persistedBytes(receipts)
	if receipts == nil {
		receipts = map[string]directory{}
	}
	wanted := map[string]string{}
	if options.Enabled {
		if err := collectWanted(svc, state, receipts, options, wanted); err != nil {
			return err
		}
	}
	writes, updates, failures := collectTagPlans(state, receipts, wanted)
	nextPersisted, nextHasBaseline, err := persistTagWrites(index, receipts, writes, lastPersisted, hasBaseline)
	if err != nil {
		return err
	}
	lastPersisted, hasBaseline = nextPersisted, nextHasBaseline
	failures = applyTagWrites(writes, receipts, failures)
	applyTagUpdates(updates, receipts)
	if final := persistedDirectories(receipts, lastPersisted); shouldPersist(final, lastPersisted, hasBaseline) {
		if err := persistDirectories(index, receipts); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func applyTagUpdates(updates []tagUpdate, receipts map[string]directory) {
	for _, u := range updates {
		if u.want == "" {
			delete(receipts, u.key)
		} else {
			receipts[u.key] = u.r
		}
	}
}

func collectTagPlans(state ledger.State, receipts map[string]directory, wanted map[string]string) ([]tagWrite, []tagUpdate, []error) {
	keys := make([]string, 0, len(receipts))
	for key := range receipts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var writes []tagWrite
	var updates []tagUpdate
	var failures []error
	for _, key := range keys {
		write, update, changed, err := planTagWrite(state, key, receipts[key], wanted[key])
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if changed {
			writes = append(writes, write)
		} else if update != nil {
			updates = append(updates, *update)
		}
	}
	return writes, updates, failures
}

type tagUpdate struct {
	key, want string
	r         directory
}

func planTagWrite(state ledger.State, key string, r directory, want string) (tagWrite, *tagUpdate, bool, error) {
	path := r.Path
	if want == "" {
		path = relocated(state, r)
	}
	write, err := readTagWrite(key, path, r, want)
	if err != nil {
		return tagWrite{}, nil, false, fmt.Errorf("%s: %w", path, err)
	}
	if write == nil {
		return tagWrite{}, nil, false, nil
	}
	if write.mutateXattr {
		return *write, nil, true, nil
	}
	if r.Tag == write.want && r.PreviousTag == "" && !r.Candidate && r.Path == path {
		return tagWrite{}, nil, false, nil
	}
	r.Candidate = false
	r.Tag = write.want
	r.PreviousTag = ""
	r.Path = path
	update := tagUpdate{key: key, want: write.want, r: r}
	return tagWrite{}, &update, false, nil
}

func readTagWrite(key, path string, r directory, want string) (*tagWrite, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	id, err := winfs.IdentifyHandle(fd, path)
	if err != nil {
		return nil, err
	}
	if id != r.Identity {
		return nil, errors.New("file identity changed; tags left untouched")
	}
	before, err := readTagAttr(fd)
	if err != nil {
		return nil, err
	}
	tags, err := decodeTags(before)
	if err != nil {
		return nil, err
	}
	raw := slices.Clone(tags)
	tags, owned, want, done := planTags(tags, r, want)
	if done {
		return nil, nil
	}
	write := &tagWrite{key: key, path: path, owned: owned, want: want, r: r}
	if slices.Equal(raw, tags) {
		return write, nil
	}
	encoded, err := encodeTags(tags)
	if err != nil {
		return nil, err
	}
	write.before, write.encoded, write.mutateXattr, write.removeAttr = before, encoded, true, len(tags) == 0
	return write, nil
}

func persistTagWrites(index string, receipts map[string]directory, writes []tagWrite, lastPersisted []byte, hasBaseline bool) ([]byte, bool, error) {
	if len(writes) == 0 {
		return lastPersisted, hasBaseline, nil
	}
	for _, w := range writes {
		r := w.r
		r.Candidate, r.Tag, r.PreviousTag, r.Path = false, w.want, w.owned, w.path
		receipts[w.key] = r
	}
	current := persistedDirectories(receipts, lastPersisted)
	if !shouldPersist(current, lastPersisted, hasBaseline) {
		return lastPersisted, hasBaseline, nil
	}
	if err := persistDirectories(index, receipts); err != nil {
		return lastPersisted, hasBaseline, err
	}
	return current, true, nil
}

func applyTagWrites(writes []tagWrite, receipts map[string]directory, failures []error) []error {
	for _, w := range writes {
		if err := applyTagWrite(w); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", w.path, err))
			continue
		}
		if w.want == "" {
			delete(receipts, w.key)
		} else {
			r := receipts[w.key]
			r.PreviousTag = ""
			receipts[w.key] = r
		}
	}
	return failures
}

func applyTagWrite(w tagWrite) error {
	fd, err := unix.Open(w.path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	id, err := winfs.IdentifyHandle(fd, w.path)
	if err != nil {
		return err
	}
	if id != w.r.Identity {
		return errors.New("file identity changed; tags left untouched")
	}
	current, err := readTagAttr(fd)
	if err != nil {
		return err
	}
	if !bytes.Equal(w.before, current) {
		return errors.New("user tags changed; retry")
	}
	if w.removeAttr {
		return unix.Fremovexattr(fd, tagAttr)
	}
	return unix.Fsetxattr(fd, tagAttr, w.encoded, 0)
}

// collectWanted records, for every tracked item that should carry a date tag, the tag it wants.
func collectWanted(svc *lifecycle.Service, state ledger.State, receipts map[string]directory, options Options, wanted map[string]string) error {
	recursiveWatches := recursiveWatchIDSet(state.Watches)
	for _, it := range state.Items {
		if it.Identity == nil {
			continue
		}
		if it.WatchID != 0 && recursiveWatches[it.WatchID] {
			continue
		}
		ok, err := taggable(svc, it, options)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		key := directoryKey(*it.Identity)
		r := receipts[key]
		r.Candidate = r.Tag == "" && r.PreviousTag == ""
		r.Path = it.Path
		r.Identity = *it.Identity
		receipts[key] = r
		datePart := it.ExpiresAt.In(time.Local).Format("01-02")
		tag := datePart + " burial"
		switch options.Language {
		case i18n.Chinese, i18n.TraditionalChinese:
			tag = datePart + " 下葬"
		case i18n.Japanese:
			tag = datePart + " 埋葬"
		}
		wanted[key] = tag
	}
	return nil
}

// taggable reports whether the scope, Git and Guard rules allow a tag on the item.
// Recursive watch policies do not receive xattr labels.
func taggable(svc *lifecycle.Service, it ledger.Item, options Options) (bool, error) {
	inScope, err := inFolders(svc.FS, filepath.Dir(it.Path), options.Folders)
	if err != nil {
		return false, err
	}
	if !options.Everywhere && !inScope && it.WatchID == 0 && it.Source != "watch" {
		return false, nil
	}
	if !options.InGit {
		_, found, err := findProject(svc.Store.Context(), filepath.Dir(it.Path))
		if err != nil || found {
			return false, err
		}
	}
	err = svc.Guard.CheckContext(svc.Store.Context(), it.Path, true)
	var refused *guard.RefusedError
	if errors.As(err, &refused) {
		return false, nil
	}
	return err == nil, err
}

// relocated follows a receipt's file into the graveyard once it has been buried.
func relocated(state ledger.State, r directory) string {
	for _, b := range state.Burials {
		if b.Identity != nil && *b.Identity == r.Identity {
			return b.Grave
		}
		if b.IsDir && slices.ContainsFunc(b.Children, func(c ledger.BuriedChild) bool { return c.Identity != nil && *c.Identity == r.Identity }) {
			rel, err := filepath.Rel(b.Path, r.Path)
			if err == nil && filepath.IsLocal(rel) {
				return filepath.Join(b.Grave, rel)
			}
			return r.Path
		}
	}
	return r.Path
}

// planTags drops the tag Obituary owns when it changes and adds the wanted one; done means nothing is left to do.
func planTags(tags []string, r directory, want string) (next []string, owned, wanted string, done bool) {
	for _, tag := range []string{r.Tag, r.PreviousTag} {
		if tag != "" && slices.Contains(tags, tag) {
			owned = tag
			break
		}
	}
	if want != "" && slices.ContainsFunc(tags, func(s string) bool { return strings.SplitN(s, "\n", 2)[0] == want }) {
		if owned == want && r.PreviousTag == "" {
			return tags, owned, want, true
		}
		if owned != want {
			want = ""
		}
	}
	if owned != "" && owned != want {
		idx := slices.Index(tags, owned)
		tags = slices.Delete(tags, idx, idx+1)
	}
	if want != "" && !slices.Contains(tags, want) {
		tags = append(tags, want)
	}
	return tags, owned, want, false
}

func readTagAttr(fd int) ([]byte, error) {
	n, err := unix.Fgetxattr(fd, tagAttr, nil)
	if errors.Is(err, noTagAttr) {
		return nil, nil
	}
	if err != nil || n == 0 {
		return nil, err
	}
	buf := make([]byte, n)
	n, err = unix.Fgetxattr(fd, tagAttr, buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}
