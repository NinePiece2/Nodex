package inform

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "state.json")
	key, _ := hex.DecodeString("ba86f2bbe107c7c57eb5f2690775c712")
	state, err := LoadState(path, key)
	if err != nil {
		t.Fatal(err)
	}

	state.Adopted = true
	state.ConfigVer = "7"
	state.Key[0] = 0xff
	if err := SaveState(state); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadState(path, key)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Adopted || loaded.ConfigVer != "7" || !bytes.Equal(loaded.Key, state.Key) {
		t.Fatalf("loaded state = %+v, want persisted state", loaded)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Errorf("state file mode = %o, want 600", info.Mode().Perm())
		}
	}

}

func TestSaveStateCleansUpTemporaryFileOnRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := SaveState(&State{Key: make([]byte, 16), path: path}); err == nil {
		t.Fatal("expected rename to fail")
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".state-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary state files remain: %v", matches)
	}
}
