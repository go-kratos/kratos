//go:build linux

package file

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/config"
)

func TestConfigWatchAfterAtomicReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"value":"initial"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	c := config.New(config.WithSource(NewSource(path)))
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := c.Load(); err != nil {
		t.Fatal(err)
	}

	updates := make(chan any, 1)
	if err := c.Watch("value", func(_ string, value config.Value) {
		updates <- value.Load()
	}); err != nil {
		t.Fatal(err)
	}

	staged := filepath.Join(dir, "staged.json")
	for _, want := range []string{"first", "second", "third", "fourth"} {
		if err := os.WriteFile(staged, []byte(`{"value":"`+want+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(staged, path); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-updates:
			if got != want {
				t.Fatalf("observed %v; want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("watcher did not observe replacement with value %q", want)
		}
	}
}
