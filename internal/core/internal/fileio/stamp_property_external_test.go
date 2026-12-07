package fileio_test

import (
	"bytes"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/internal/fileio"
)

// Property: Across arbitrary sequences of atomic replacements, same-size
// preserved-mtime replacements, appends, truncations, and in-place rewrites,
// FileStamp never yields an identical stamp for a replaced object or changed size.
func TestPropertyFileStampAntiStaleness(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("initial-payload-0000"), 0o600); err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(0x7a6d11ba, 0xa609e8a4))
	prev, err := fileio.StatStamp(path)
	if err != nil || !prev.Valid {
		t.Fatalf("initial StatStamp failed: %+v %v", prev, err)
	}
	for step := range 40 {
		switch rng.IntN(4) {
		case 0: // atomic replace with identical length and preserved ModTime
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			tmp := filepath.Join(dir, "replace.tmp")
			payload := bytes.Repeat([]byte{byte('a' + step%26)}, int(info.Size()))
			if err := os.WriteFile(tmp, payload, 0o600); err != nil {
				t.Fatal(err)
			}
			_ = os.Chtimes(tmp, info.ModTime(), info.ModTime())
			if err := os.Rename(tmp, path); err != nil {
				t.Fatal(err)
			}
		case 1: // atomic replace with different size
			tmp := filepath.Join(dir, "replace.tmp")
			payload := bytes.Repeat([]byte("x"), 1+rng.IntN(256))
			if err := os.WriteFile(tmp, payload, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(tmp, path); err != nil {
				t.Fatal(err)
			}
		case 2: // in-place size change (append)
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			_, werr := f.Write([]byte("!"))
			cerr := f.Close()
			if werr != nil || cerr != nil {
				t.Fatalf("append: %v %v", werr, cerr)
			}
		case 3: // in-place content + mtime change
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			_, werr := f.Write(bytes.Repeat([]byte("z"), int(prev.Size)+1+(step%7)))
			cerr := f.Close()
			if werr != nil || cerr != nil {
				t.Fatalf("rewrite: %v %v", werr, cerr)
			}
			_ = os.Chtimes(path, time.Now().Add(time.Duration(step+1)*time.Second), time.Now().Add(time.Duration(step+1)*time.Second))
		}
		cur, err := fileio.StatStamp(path)
		if err != nil || !cur.Valid {
			t.Fatalf("step %d StatStamp failed: %+v %v", step, cur, err)
		}
		if cur == prev {
			t.Fatalf("step %d returned stale identical stamp after mutation: %+v", step, cur)
		}
		data, readStamp, err := fileio.ReadSharedWithStamp(path)
		if err != nil || !readStamp.Valid || readStamp != cur {
			t.Fatalf("step %d ReadSharedWithStamp mismatch: read=%+v stat=%+v err=%v", step, readStamp, cur, err)
		}
		if int64(len(data)) != cur.Size {
			t.Fatalf("step %d read len=%d != stamp.Size=%d", step, len(data), cur.Size)
		}
		prev = cur
	}
}
