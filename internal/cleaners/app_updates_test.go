package cleaners

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ariefsn/dust/internal/cleaner"
)

func TestAppUpdatesOnlyRemovesInstallers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	caches := filepath.Join(home, "Library", "Caches")
	gone := []string{
		"com.example.App/org.sparkle-project.Sparkle/x",
		"loom-updater/update.zip",
		"Trae/pending/update-info.json",
		"Trae/update.zip",
	}
	kept := []string{
		"com.example.App/Cache.db",
		"Trae/other",
		"unrelated/pending/data", // no updater marker file
	}
	for _, f := range append(append([]string{}, gone...), kept...) {
		writeFile(t, filepath.Join(caches, f))
	}

	cs := appUpdatesIn(caches)
	if len(cs) != 3 {
		t.Fatalf("got %d cleaners, want 3", len(cs))
	}
	for _, c := range cs {
		if _, err := c.Clean(context.Background(), cleaner.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range gone {
		if cleaner.Exists(filepath.Join(caches, f)) {
			t.Errorf("%s should be deleted", f)
		}
	}
	for _, f := range kept {
		if !cleaner.Exists(filepath.Join(caches, f)) {
			t.Errorf("%s should be kept", f)
		}
	}
}
