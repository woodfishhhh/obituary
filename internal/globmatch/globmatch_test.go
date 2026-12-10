package globmatch_test

import (
	"runtime"
	"testing"

	"github.com/woodfishhhh/obituary/internal/globmatch"
)

func TestCompileGitignoreSemantics(t *testing.T) {
	cases := []struct {
		pattern string
		match   []string
		noMatch []string
	}{
		{"deps", []string{"deps", "a/deps", "a/b/deps"}, []string{"deps2", "mydeps"}},
		{"/deps", []string{"deps"}, []string{"a/deps", "a/b/deps"}},
		{"android/ndk/deps", []string{"android/ndk/deps"}, []string{"android/ndk", "x/android/ndk/deps"}},
		{"cache/*/deps", []string{"cache/v1/deps", "cache/v2/deps"}, []string{"cache/deps", "cache/v1/v2/deps"}},
		{"**/vendor", []string{"vendor", "a/vendor", "a/b/vendor"}, []string{"vendor2"}},
		{"a/[0-9]/b", []string{"a/5/b"}, []string{"a/x/b", "a///b"}},
		{"a/[!a-z]/b", []string{"a/5/b"}, []string{"a/c/b", "a///b"}},
	}
	for _, tc := range cases {
		re, err := globmatch.Compile(tc.pattern)
		if err != nil {
			t.Fatalf("Compile(%q): %v", tc.pattern, err)
		}
		for _, p := range tc.match {
			if !re.MatchString(p) {
				t.Errorf("Compile(%q) did not match %q", tc.pattern, p)
			}
		}
		for _, p := range tc.noMatch {
			if re.MatchString(p) {
				t.Errorf("Compile(%q) unexpectedly matched %q", tc.pattern, p)
			}
		}
	}

	if _, err := globmatch.Compile("unclosed[abc"); err == nil {
		t.Fatal("Compile accepted unclosed bracket")
	}

	re, err := globmatch.Compile("Deps")
	if err != nil {
		t.Fatal(err)
	}
	wantFold := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	if got := re.MatchString("deps"); got != wantFold {
		t.Fatalf("case-fold match = %v, want %v on %s", got, wantFold, runtime.GOOS)
	}
}

func TestHasPrefixFoldUnicodeSafe(t *testing.T) {
	// Kelvin sign U+212A folds to 'k' under Unicode SimpleFold (INV-04).
	if !globmatch.HasPrefixFold("\u212aeep/sub", "keep/") {
		t.Fatal("expected Kelvin sign to fold with k")
	}
	if globmatch.HasPrefixFold("a/b", "a/bc") {
		t.Fatal("shorter string must not match longer prefix")
	}
	// Turkish dotted capital I (U+0130, 2 UTF-8 bytes) expands to 3 bytes under
	// strings.ToLower; rune-by-rune TrimPathPrefix must never misalign slices.
	if rest, ok := globmatch.TrimPathPrefix("\u0130sdk/android/deps", "\u0130sdk", true); !ok || rest != "/android/deps" {
		t.Fatalf("TrimPathPrefix dotted-I = (%q, %v), want (/android/deps, true)", rest, ok)
	}
	if rest, ok := globmatch.TrimPathPrefix("\u212aeep/sub/file", "keep", true); !ok || rest != "/sub/file" {
		t.Fatalf("TrimPathPrefix Kelvin = (%q, %v), want (/sub/file, true)", rest, ok)
	}
	if _, ok := globmatch.TrimPathPrefix("Keep/sub", "keep", false); ok {
		t.Fatal("exact TrimPathPrefix must not fold case")
	}
}
