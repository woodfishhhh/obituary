//go:build darwin

package fileio

import "syscall"

func statChangeNano(st *syscall.Stat_t) int64 { return st.Ctimespec.Nano() }
