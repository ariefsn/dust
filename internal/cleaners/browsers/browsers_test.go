package browsers

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ariefsn/dust/internal/cleaner"
)

func TestChromiumCleansProfileAndCacheRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	profile := filepath.Join(home, "Library", "Application Support", "Test")
	cache := filepath.Join(home, "Library", "Caches", "Test")
	inProfile := filepath.Join(profile, "Default", "Cache", "Cache_Data", "f")
	inCache := filepath.Join(cache, "Profile 18", "Cache", "Cache_Data", "f")
	idb := filepath.Join(profile, "Default", "IndexedDB", "f")
	for _, f := range []string{inProfile, inCache, idb} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()
	paths := map[string]bool{}
	for _, c := range chromiumFamily("browsers/test", "Test", func() string { return profile }) {
		res, err := c.Scan(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if paths[res.Path] {
			t.Errorf("%s: duplicate path %q", c.ID(), res.Path)
		}
		paths[res.Path] = true
		if c.ID() != "browsers/test/http-cache" {
			continue
		}
		if res.Bytes != 10 {
			t.Errorf("http cache = %d bytes, want 10", res.Bytes)
		}
		if _, err := c.Clean(ctx, cleaner.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	if cleaner.Exists(inProfile) || cleaner.Exists(inCache) {
		t.Error("HTTP cache was not deleted")
	}
	if !cleaner.Exists(idb) {
		t.Error("IndexedDB must not be touched")
	}
}
