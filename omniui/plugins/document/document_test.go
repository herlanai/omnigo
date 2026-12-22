package document

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) string {
	t.Helper()
	value, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(value)
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRevisionSaveAsClose(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "中文.txt")
	d := New("")
	must(t, d.Set("one"))
	must(t, d.Set("one"))
	if st := d.State(); st.Revision != 1 || !st.Dirty || st.SavedRevision != 0 {
		t.Fatal(st)
	}
	if !errors.Is(d.Close(CloseIfClean), ErrDirty) || !errors.Is(d.Close(SaveAndClose), ErrPathRequired) || d.State().Closed {
		t.Fatal(d.State())
	}
	must(t, d.SaveAs(p))
	must(t, d.Set("two"))
	must(t, d.Set("one"))
	if st := d.State(); st.Path != p || st.Dirty || st.SavedRevision != 3 {
		t.Fatal(st)
	}
	must(t, d.Set("three"))
	second := filepath.Join(dir, "second.txt")
	write(t, second, "unrelated")
	before := d.State()
	if err := d.SaveAs(second); !errors.Is(err, fs.ErrExist) || d.State() != before || read(t, second) != "unrelated" {
		t.Fatal(err, d.State())
	}
	if err := d.SaveAs(filepath.Join(dir, "missing", "file")); err == nil || d.State() != before {
		t.Fatal(err, d.State())
	}
	must(t, d.SaveAsReplacing(second))
	if read(t, second) != "three" || read(t, p) != "one" {
		t.Fatal("save as")
	}
	must(t, d.Set("four"))
	must(t, d.Close(SaveAndClose))
	must(t, d.Close(CloseIfClean))
	if read(t, second) != "four" || !d.State().Closed || !errors.Is(d.Set("no"), ErrClosed) || !errors.Is(d.Save(), ErrClosed) {
		t.Fatal(d.State())
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
}

func TestPollConflictAndDeletion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note")
	write(t, path, "one")
	d, err := Open(path)
	must(t, err)
	stat, err := os.Stat(path)
	must(t, err)
	write(t, path, "two")
	must(t, os.Chtimes(path, stat.ModTime(), stat.ModTime()))
	must(t, d.Poll())
	if d.Content() != "two" || d.State().Dirty || d.State().Revision != 1 {
		t.Fatal(d.State())
	}
	must(t, d.Set("unsaved"))
	must(t, d.Poll())
	write(t, path, "external")
	if !errors.Is(d.Save(), ErrConflict) || !errors.Is(d.Poll(), ErrConflict) || !errors.Is(d.Close(SaveAndClose), ErrConflict) {
		t.Fatal("conflict ignored")
	}
	if !d.State().Conflict || d.State().Closed || d.Content() != "unsaved" || read(t, path) != "external" {
		t.Fatal(d.State())
	}
	must(t, d.Revert())
	if d.Content() != "external" || d.State().Conflict || d.State().Dirty {
		t.Fatal(d.State())
	}
	must(t, os.Remove(path))
	if !errors.Is(d.Poll(), ErrConflict) || !d.State().Deleted || !errors.Is(d.Close(CloseIfClean), ErrConflict) {
		t.Fatal(d.State())
	}
	must(t, d.SaveAnyway())
	if d.State().Deleted || read(t, path) != "external" {
		t.Fatal(d.State())
	}
	must(t, d.Set("local"))
	other := path + ".new"
	write(t, other, "external")
	must(t, os.Rename(other, path))
	if !errors.Is(d.Poll(), ErrConflict) {
		t.Fatal("atomic replacement not detected")
	}
	must(t, d.SaveAnyway())
	if d.State().Conflict || read(t, path) != "local" {
		t.Fatal(d.State())
	}
}

func TestSafePublication(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix modes and links")
	}
	path := filepath.Join(t.TempDir(), "note")
	write(t, path, "before")
	must(t, os.Chmod(path, 0640))
	d, err := Open(path)
	must(t, err)
	old, err := os.Stat(path)
	must(t, err)
	must(t, d.Set("after"))
	must(t, d.Save())
	now, err := os.Stat(path)
	must(t, err)
	if os.SameFile(old, now) || now.Mode().Perm() != 0640 {
		t.Fatal("unexpected replacement identity or permissions")
	}
	must(t, d.Set("next"))
	must(t, os.Chmod(path, 0400))
	if !errors.Is(d.Save(), fs.ErrPermission) || read(t, path) != "after" || !d.State().Dirty {
		t.Fatal("read-only overwritten")
	}
	must(t, os.Rename(path, path+".old"))
	must(t, os.Symlink(path+".old", path))
	if !errors.Is(d.SaveAnyway(), ErrNotRegular) || read(t, path+".old") != "after" {
		t.Fatal("symlink followed")
	}
}

func TestSaveKeepsEditsAfterSnapshot(t *testing.T) {
	d := New("captured")
	path := filepath.Join(t.TempDir(), "note")
	d.disk.Lock()
	state, text := d.Snapshot()
	must(t, d.Set("newer"))
	must(t, d.saveRevision(state, text, path, false))
	d.disk.Unlock()
	if read(t, path) != "captured" || d.Content() != "newer" || !d.State().Dirty || d.State().SavedRevision != state.Revision {
		t.Fatal(d.State())
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 0; i < 100; i++ {
			if err := d.Set(fmt.Sprint(i)); err != nil {
				t.Error(err)
			}
		}
	})
	wg.Go(func() {
		for range 10 {
			if err := d.Save(); err != nil {
				t.Error(err)
			}
		}
	})
	wg.Wait()
	must(t, d.Save())
	if read(t, path) != "99" || d.State().Dirty {
		t.Fatal(d.State())
	}
}

func TestRecoveryDetached(t *testing.T) {
	dir := t.TempDir()
	original, path := filepath.Join(dir, "note"), filepath.Join(dir, "draft")
	d := New("before")
	must(t, d.SaveAs(original))
	must(t, d.Set("draft"))
	must(t, d.WriteRecovery(path))
	must(t, d.Set("中文\x00\xff"))
	must(t, d.WriteRecovery(path))
	if !d.State().Dirty || !errors.Is(d.WriteRecovery(original), ErrConflict) || read(t, original) != "before" {
		t.Fatal(d.State())
	}
	must(t, d.Close(DiscardAndClose))
	draft, err := Recover(path)
	must(t, err)
	state, text := draft.Snapshot()
	if text != "中文\x00\xff" || state.RecoveredFrom != original || state.Path != "" || !state.Dirty || !errors.Is(draft.Save(), ErrPathRequired) {
		t.Fatal(state, text)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		must(t, err)
		if info.Mode().Perm() != 0600 {
			t.Fatal(info.Mode())
		}
	}
	data := []byte(read(t, path))
	data[len(data)-5] ^= 1
	write(t, path, string(data))
	if _, err := Recover(path); !errors.Is(err, ErrRecovery) {
		t.Fatal(err)
	}
	if !errors.Is(draft.WriteRecovery(path), ErrConflict) {
		t.Fatal("damaged snapshot replaced")
	}
	must(t, draft.SaveAs(filepath.Join(dir, "restored")))
	if draft.State().Dirty || read(t, original) != "before" {
		t.Fatal(draft.State())
	}
}
