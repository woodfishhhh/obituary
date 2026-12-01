package contextmenu

import (
	"runtime"
	"testing"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWinRTHStringPreservesUTF16(t *testing.T) {
	getBuffer := combase.NewProc("WindowsGetStringRawBuffer")
	compare := windows.NewLazySystemDLL("kernel32.dll").NewProc("CompareStringOrdinal")
	for _, value := range []string{"", "中文", "😀.txt", "trailing 😀"} {
		if err := withHString(value, func(handle uintptr) error {
			var size uint32
			buffer, _, _ := getBuffer.Call(handle, uintptr(unsafe.Pointer(&size)))
			if size != uint32(len(utf16.Encode([]rune(value)))) {
				t.Fatalf("length: %d %q", size, value)
			}
			expected, err := windows.UTF16FromString(value)
			if err != nil {
				return err
			}
			if equal, _, err := compare.Call(buffer, uintptr(size), uintptr(unsafe.Pointer(&expected[0])), uintptr(size), 0); equal != 2 {
				t.Fatalf("HSTRING differs from %q: %v", value, err)
			}
			if got := hstringToString(handle); got != value {
				t.Fatalf("hstringToString = %q, want %q", got, value)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := winrtError(1, "S_FALSE"); err != nil {
		t.Fatal(err)
	}
	if err := winrtError(0x80004005, "failure"); err == nil {
		t.Fatal("swallowed HRESULT")
	}
}

func TestWinRTNilReleaseIsNoOp(t *testing.T) {
	var obj *runtimeObject
	obj.release()
}

func TestFilePathToURINormalizesExtendedPrefixes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "standard_drive_path",
			in:   `C:\Users\demo\My Folder\AppxManifest.xml`,
			want: "file:///C:/Users/demo/My%20Folder/AppxManifest.xml",
		},
		{
			name: "extended_drive_path",
			in:   `\\?\C:\Users\demo\My Folder\AppxManifest.xml`,
			want: "file:///C:/Users/demo/My%20Folder/AppxManifest.xml",
		},
		{
			name: "standard_unc_path",
			in:   `\\server\share\My Dir\AppxManifest.xml`,
			want: "file://server/share/My%20Dir/AppxManifest.xml",
		},
		{
			name: "extended_unc_path",
			in:   `\\?\UNC\server\share\My Dir\AppxManifest.xml`,
			want: "file://server/share/My%20Dir/AppxManifest.xml",
		},
		{
			name: "extended_unc_lowercase",
			in:   `\\?\unc\server\share\dir`,
			want: "file://server/share/dir",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := filePathToURI(tc.in)
			if err != nil {
				t.Fatalf("filePathToURI(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("filePathToURI(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestWithWinRTFallsBackFromSTAThread(t *testing.T) {
	type result struct {
		staTID uint32
		mtaTID uint32
		err    error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
			done <- result{err: err}
			return
		}
		defer windows.CoUninitialize()
		staTID := windows.GetCurrentThreadId()
		var mtaTID uint32
		err := withWinRT(func() error {
			mtaTID = windows.GetCurrentThreadId()
			_, err := winrtFindPackages(SparsePackageName, SparsePackagePublisher)
			return err
		})
		done <- result{staTID: staTID, mtaTID: mtaTID, err: err}
	}()
	res := <-done
	if res.err != nil {
		t.Fatalf("withWinRT on STA thread failed: %v", res.err)
	}
	if res.mtaTID == 0 || res.mtaTID == res.staTID {
		t.Fatalf("expected withWinRT to run on a fresh MTA thread; staTID=%d mtaTID=%d", res.staTID, res.mtaTID)
	}
}
