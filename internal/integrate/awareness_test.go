package integrate

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Installed OBIT.md files are recognised by the hashes of shipped versions.
// A changed Awareness must be listed too, so the next change can still
// refresh the files this version writes.
func TestAwarenessChangeKeepsOwnership(t *testing.T) {
	sum := sha256.Sum256([]byte(Awareness))
	if current := hex.EncodeToString(sum[:]); !shippedAwareness[current] {
		t.Fatalf("Awareness changed: add %q to shippedAwareness, keeping the earlier hashes", current)
	}
	// Verify the 1.8.0 OBIT.md hash remains trusted for seamless v1.8 -> v2.0 upgrades.
	const hash180 = "4fe3886374072113421ab8540709ab15ce92e20af8a0a4e5c40e09f0cd0de984"
	if !shippedAwareness[hash180] {
		t.Fatalf("missing 1.8.0 Awareness hash %q in shippedAwareness", hash180)
	}
	v180 := ownedMarker + `

# Obituary (讣告) — the trash bin for AI agents

Obituary gives files a lifespan. When it runs out they are buried in a
graveyard, restorable with ` + "`obit resurrect <id>`" + ` until they are purged
(after 7 days by default; the user's config may change this). When the user has
configured recycle mode, recover ordinary files from the system Recycle Bin.
Directories still go to the graveyard. Restore them with ` + "`obit resurrect <id>`" + `.

When the delete guard is enabled, deletion commands are denied with an equivalent obit command as a suggestion.

Nothing goes into Obituary by itself; what does is your decision:

- Scratch space that should clean itself up: ` + "`dir=$(obit mktemp 1d)`" + `.
- A debug script, log, screenshot or other artefact of yours, and a backup you
  make before editing a file (*.bak and the like):
  ` + "`obit mark <path> <lifespan>`" + ` (lifespans like 2h, 3d, 1w).
- Deleting something: ` + "`obit bury <path>`" + ` instead of ` + "`rm -rf`" + `; it stays restorable.
- A file or folder you need is missing: it may be in the graveyard. Obituary
  tells you when a tool call touches a buried path; otherwise check
  ` + "`obit graveyard --here`" + `, and ` + "`obit resurrect <id>`" + ` puts it back.
- ` + "`obit list`" + `, ` + "`obit graveyard`" + `, ` + "`obit extend <id> <lifespan>`" + `, ` + "`obit spare <id>`" + `.

On Windows the user can also give files a lifespan or bury them from the
Explorer context menu. Files tracked by Git, and dependencies, build output and
caches (node_modules, dist, __pycache__ and the like), are never registered
automatically. If the user has turned automatic registration on, files you
create in a session (the hook sees the write) and containers the session starts
for the project may get a lifespan by themselves; Obituary says so afterwards,
and ` + "`obit spare <id>`" + ` undoes one. Anything else it finds becomes a proposal
that only the user decides on (` + "`obit approve <id>`" + ` / ` + "`obit reject <id>`" + `). The
same applies to ` + "`obit trust`" + `, which enables a project's .obitrules after the
user has reviewed it.

Once per session, when you stop, Obituary may list the files you created that
still have no lifespan and that Git does not track: scratch among them gets
` + "`obit mark <path> <lifespan>`" + ` or ` + "`obit bury <path>`" + `; deliverables stay.
`
	if got := sha256.Sum256([]byte(v180)); hex.EncodeToString(got[:]) != hash180 {
		t.Fatalf("v1.8.0 fixture hash mismatch: got %x", got)
	}
	path := filepath.Join(t.TempDir(), "OBIT.md")
	if err := os.WriteFile(path, []byte(v180), 0o600); err != nil {
		t.Fatal(err)
	}
	ch, err := planFile(Scope{Global: true}, path, []byte(Awareness), shippedAwareness, false)
	if err != nil {
		t.Fatalf("v1.8.0 OBIT.md was not recognised as owned: %v", err)
	}
	if ch.Action != "update" || !strings.Contains(string(ch.data), "FileTomb (文件墓碑)") {
		t.Fatalf("unexpected upgrade plan: action=%q detail=%q", ch.Action, ch.Detail)
	}
}
