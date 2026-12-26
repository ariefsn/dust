package browsers

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/ariefsn/dust/internal/cleaner"
)

// All returns every browser cleaner available on the current platform.
func All() []cleaner.Cleaner {
	out := []cleaner.Cleaner{}
	out = append(out, ChromeCleaners()...)
	out = append(out, BraveCleaners()...)
	out = append(out, EdgeCleaners()...)
	out = append(out, ArcCleaners()...)
	out = append(out, OperaCleaners()...)
	out = append(out, ChromiumCleaners()...)
	out = append(out, FirefoxCleaners()...)
	out = append(out, SafariCleaners()...)
	return out
}

// chromiumSubitem cleans a named cache subdir across every profile in a
// Chromium-family profile root. E.g. wipe Cache/Cache_Data under Default,
// Profile 1, Profile 2, ... in one go.
type chromiumSubitem struct {
	id, name, browser string
	profileRoot       func() string // resolves at scan/clean time
	subPath           string        // e.g. "Cache/Cache_Data"
}

func (c chromiumSubitem) ID() string       { return c.id }
func (c chromiumSubitem) Name() string     { return c.name }
func (c chromiumSubitem) Category() string { return "Browsers" }

func (c chromiumSubitem) Available(ctx context.Context) bool {
	for _, root := range c.roots() {
		if cleaner.IsDir(root) {
			return true
		}
	}
	return false
}

// roots returns the profile root plus its twin in the OS cache dir. Chromium
// keeps the HTTP and code caches in the latter: ~/Library/Caches/<browser> on
// macOS, ~/.cache/<browser> on Linux.
func (c chromiumSubitem) roots() []string {
	root := c.profileRoot()
	out := []string{root}
	bases := [][2]string{
		{cleaner.Expand("~/Library/Application Support"), cleaner.Expand("~/Library/Caches")},
		{cleaner.Expand("~/.config"), cleaner.XDGCacheHome()},
	}
	for _, b := range bases {
		if rel, ok := strings.CutPrefix(root, b[0]+string(filepath.Separator)); ok {
			out = append(out, filepath.Join(b[1], rel))
		}
	}
	return out
}

func (c chromiumSubitem) targets() []string {
	// Chromium profiles: Default, Profile 1, Profile 2, Guest Profile, ...
	var patterns []string
	for _, root := range c.roots() {
		for _, profile := range []string{"Default", "Profile *", "Guest Profile", "System Profile"} {
			patterns = append(patterns, filepath.Join(root, profile, c.subPath))
		}
	}
	var out []string
	for _, p := range patterns {
		matches, _ := filepath.Glob(p)
		for _, m := range matches {
			if cleaner.IsDir(m) {
				out = append(out, m)
			}
		}
	}
	return out
}

func (c chromiumSubitem) Scan(ctx context.Context) (cleaner.Result, error) {
	var total int64
	var items int
	targets := c.targets()
	for _, t := range targets {
		b, n, err := cleaner.DirSize(ctx, t)
		if err != nil {
			return cleaner.Result{}, err
		}
		total += b
		items += n
	}
	// Totals are deduped by Path, so it has to differ per cache type. Point at
	// the root where the data actually is.
	root := c.profileRoot()
	if len(targets) > 0 {
		for _, r := range c.roots() {
			if strings.HasPrefix(targets[0], r+string(filepath.Separator)) {
				root = r
			}
		}
	}
	path := filepath.Join(root, "*", c.subPath)
	return cleaner.Result{Bytes: total, Items: items, Path: path}, nil
}

func (c chromiumSubitem) Clean(ctx context.Context, opts cleaner.Options) (cleaner.Result, error) {
	before, _ := c.Scan(ctx)
	if opts.DryRun {
		return before, nil
	}
	for _, t := range c.targets() {
		if err := cleaner.SafeRemoveAll(t, append(c.roots(), cleaner.Home())); err != nil {
			return cleaner.Result{}, err
		}
	}
	return before, nil
}

// chromiumFamily builds the standard 5 cache cleaners for a Chromium-based
// browser given its profile-root resolver and a short ID prefix.
func chromiumFamily(idPrefix, browserLabel string, profileRoot func() string) []cleaner.Cleaner {
	mk := func(suffix, label, sub string) cleaner.Cleaner {
		return chromiumSubitem{
			id:          idPrefix + "/" + suffix,
			name:        browserLabel + " — " + label,
			browser:     browserLabel,
			profileRoot: profileRoot,
			subPath:     sub,
		}
	}
	return []cleaner.Cleaner{
		mk("http-cache", "HTTP cache", filepath.Join("Cache", "Cache_Data")),
		mk("gpu-cache", "GPU cache", "GPUCache"),
		mk("code-cache", "Code cache", "Code Cache"),
		mk("service-workers", "Service workers", filepath.Join("Service Worker", "CacheStorage")),
		mk("indexeddb", "IndexedDB (may sign you out of PWAs)", "IndexedDB"),
	}
}
