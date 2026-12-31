//go:build linux

package file

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestConfigWatchAfterAtomicReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"value":"initial"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	sourceWatcher, err := NewSource(path).Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sourceWatcher.Stop(); err != nil {
			t.Error(err)
		}
	})
	w := sourceWatcher.(*watcher)

	staged := filepath.Join(dir, "staged.json")
	for _, value := range []string{"first", "second", "third", "fourth"} {
		want := `{"value":"` + value + `"}`
		if err := os.WriteFile(staged, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(staged, path); err != nil {
			t.Fatal(err)
		}

		// Chmod can arrive before Remove. Wait for the actual Remove to be
		// handled and the replacement to be watched before the next rename.
		timer := time.NewTimer(5 * time.Second)
	waitForRemove:
		for {
			select {
			case event := <-w.fw.Events:
				kvs, err := w.handleEvent(event)
				if err != nil {
					timer.Stop()
					t.Fatal(err)
				}
				if event.Name != path || !event.Has(fsnotify.Remove) {
					continue
				}
				timer.Stop()
				if len(kvs) != 1 || string(kvs[0].Value) != want {
					t.Fatalf("unexpected config after replacement: %v; want %q", kvs, want)
				}
				if !slices.Contains(w.fw.WatchList(), path) {
					t.Fatalf("watch not restored after replacement with %q", value)
				}
				break waitForRemove
			case err := <-w.fw.Errors:
				timer.Stop()
				t.Fatal(err)
			case <-timer.C:
				t.Fatalf("watcher did not receive Remove after replacement with %q", value)
			}
		}
	}
}
