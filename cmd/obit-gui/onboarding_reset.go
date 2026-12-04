//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"errors"
	"fmt"
	"os"
)

// Reset clears the persisted onboarding completion/skip record and re-arms the
// wizard for the current window session without changing policies or ledger data.
func (o *Onboarding) Reset() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.configDir != "" {
		if err := removeRegularOnboardingFile(o.recordPath()); err != nil {
			return err
		}
	}
	o.forced = true
	return nil
}

func removeRegularOnboardingFile(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("onboarding state path is not a regular file")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
