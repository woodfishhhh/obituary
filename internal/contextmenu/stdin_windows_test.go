//go:build windows

package contextmenu

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFromStdinHandlesSpecialCharsAndLargeSelections(t *testing.T) {
	t.Setenv("OBIT_LANG", "zh-CN")
	exe := filepath.Join(t.TempDir(), "obit.exe")

	t.Run("special_chars_and_chinese", func(t *testing.T) {
		paths := []string{
			`C:\tmp\报告 & %PATH% ! ' $(echo) 😀.txt`,
			`C:\tmp\two spaces\中文 文件 (1).log`,
			`C:\tmp\a;b|c^d.tmp`,
		}
		// Include leading, repeated and trailing NUL bytes to verify empty-segment filtering.
		payload := "\x00" + strings.Join(paths, "\x00\x00") + "\x00"
		var seen []string
		execFn := func(gotExe string, cmd []string) ([]byte, error) {
			if gotExe != exe {
				t.Fatalf("exe=%q want %q", gotExe, exe)
			}
			if len(cmd) != 4 || cmd[0] != "mark" || cmd[1] != "--" || cmd[3] != "7d" {
				t.Fatalf("unexpected cmd: %q", cmd)
			}
			seen = append(seen, cmd[2])
			return []byte("ok"), nil
		}
		var title, msg string
		notifyFn := func(gotTitle, gotMsg string) error {
			title, msg = gotTitle, gotMsg
			return nil
		}
		if err := RunFromStdin([]string{exe, "7d"}, strings.NewReader(payload), execFn, notifyFn); err != nil {
			t.Fatalf("RunFromStdin: %v", err)
		}
		if len(seen) != len(paths) {
			t.Fatalf("seen %d paths, want %d", len(seen), len(paths))
		}
		for i := range paths {
			if seen[i] != paths[i] {
				t.Fatalf("path[%d]=%q want %q", i, seen[i], paths[i])
			}
		}
		if title != "文件墓碑：操作完成" || !strings.Contains(msg, "3") {
			t.Fatalf("toast=(%q, %q)", title, msg)
		}
	})

	t.Run("large_selection_over_64KB_550_long_paths", func(t *testing.T) {
		var buf bytes.Buffer
		const count = 550
		segment := strings.Repeat("长目录名_segment_", 6)
		want := make([]string, 0, count)
		for i := range count {
			p := fmt.Sprintf(`C:\workspace\%s\file_%04d.txt`, segment, i)
			want = append(want, p)
			buf.WriteString(p)
			buf.WriteByte(0)
		}
		if buf.Len() <= 64<<10 {
			t.Fatalf("payload too small for >64KB test: %d bytes", buf.Len())
		}
		var got []string
		execFn := func(_ string, cmd []string) ([]byte, error) {
			if len(cmd) != 3 || cmd[0] != "bury" || cmd[1] != "--" {
				t.Fatalf("unexpected bury cmd: %q", cmd)
			}
			got = append(got, cmd[2])
			return []byte("buried"), nil
		}
		notified := false
		notifyFn := func(title, _ string) error {
			notified = true
			if title != "文件墓碑：操作完成" {
				t.Fatalf("title=%q", title)
			}
			return nil
		}
		if err := RunFromStdin([]string{exe, "bury"}, &buf, execFn, notifyFn); err != nil {
			t.Fatalf("RunFromStdin large: %v", err)
		}
		if !notified || len(got) != count || got[0] != want[0] || got[count-1] != want[count-1] {
			t.Fatalf("large selection mismatch: count=%d notified=%t", len(got), notified)
		}
	})

	t.Run("spare_via_stdin", func(t *testing.T) {
		var seen []string
		execFn := func(_ string, cmd []string) ([]byte, error) {
			if len(cmd) != 4 || cmd[0] != "context-menu" || cmd[1] != "spare" || cmd[2] != "--" {
				t.Fatalf("unexpected spare cmd: %q", cmd)
			}
			seen = append(seen, cmd[3])
			return []byte("spared"), nil
		}
		var title, msg string
		notifyFn := func(gotTitle, gotMsg string) error {
			title, msg = gotTitle, gotMsg
			return nil
		}
		if err := RunFromStdin([]string{exe, "spare"}, strings.NewReader("C:\\tmp\\keep.txt\x00C:\\tmp\\keep2.txt\x00"), execFn, notifyFn); err != nil {
			t.Fatalf("RunFromStdin spare: %v", err)
		}
		if len(seen) != 2 || title != "文件墓碑：操作完成" || !strings.Contains(msg, "已饶命 2 项：不再自动清理。") {
			t.Fatalf("spare stdin mismatch: seen=%q title=%q msg=%q", seen, title, msg)
		}
	})

	t.Run("resurrect_allows_empty_stdin", func(t *testing.T) {
		called := false
		execFn := func(_ string, cmd []string) ([]byte, error) {
			called = true
			if len(cmd) < 2 || cmd[0] != "context-menu" || cmd[1] != "resurrect" {
				t.Fatalf("unexpected resurrect cmd: %q", cmd)
			}
			return []byte("#1 resurrected"), nil
		}
		if err := RunFromStdin([]string{exe, "resurrect"}, strings.NewReader(""), execFn, func(string, string) error { return nil }); err != nil {
			t.Fatalf("resurrect empty stdin: %v", err)
		}
		if !called {
			t.Fatal("resurrect was not executed")
		}
	})

	t.Run("validation_rejects_bad_action_empty_non_resurrect_and_invalid_utf8", func(t *testing.T) {
		noop := func(string, []string) ([]byte, error) { t.Fatal("should not execute"); return nil, nil }
		notify := func(string, string) error { return nil }
		if err := RunFromStdin([]string{exe, "invalid"}, strings.NewReader("C:\\a.txt\x00"), noop, notify); err == nil {
			t.Fatal("accepted invalid action")
		}
		if err := RunFromStdin([]string{exe, "1h"}, strings.NewReader("C:\\a.txt\x00"), noop, notify); err == nil {
			t.Fatal("accepted non-allowlisted action 1h")
		}
		if err := RunFromStdin([]string{exe, "1d"}, strings.NewReader("\x00\x00"), noop, notify); err == nil {
			t.Fatal("accepted empty selection for 1d")
		}
		if err := RunFromStdin([]string{exe, "policy"}, bytes.NewReader([]byte{0xff, 0xfe, 0x00}), noop, notify); err == nil {
			t.Fatal("accepted invalid UTF-8")
		}
		if err := RunFromStdin([]string{"relative\\obit.exe", "1d"}, strings.NewReader("C:\\a.txt\x00"), noop, notify); err == nil {
			t.Fatal("accepted relative executable")
		}
	})
}
