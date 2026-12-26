package cleaners

import (
	"path/filepath"
	"runtime"

	"github.com/ariefsn/dust/internal/cleaner"
)

// userCacheDir is the per-user cache root these tools follow:
// ~/Library/Caches on macOS, $XDG_CACHE_HOME (or ~/.cache) elsewhere.
func userCacheDir() string {
	if runtime.GOOS == "darwin" {
		return cleaner.Expand("~/Library/Caches")
	}
	return cleaner.XDGCacheHome()
}

// UserCacheCleaners covers dev tools that keep one regenerable directory in
// the user cache root and have no clean command of their own.
func UserCacheCleaners() []cleaner.Cleaner {
	mk := func(id, name, category, dir string) cleaner.Cleaner {
		return pathBased{
			id:       id,
			name:     name,
			category: category,
			resolvePath: func() string {
				return filepath.Join(userCacheDir(), dir)
			},
		}
	}
	out := []cleaner.Cleaner{
		mk("go/goimports", "goimports — module index", "Go", "goimports"),
		mk("go/gopls", "gopls — cache", "Go", "gopls"),
		mk("js/pnpm/metadata", "pnpm — metadata cache", "JS", "pnpm"),
		mk("js/node-gyp", "node-gyp — Node headers", "JS", "node-gyp"),
		mk("js/typescript", "TypeScript — automatic type downloads", "JS", "typescript"),
		mk("e2e/playwright-go/wipe", "Playwright for Go — wipe driver cache", "E2E", "ms-playwright-go"),
	}
	if runtime.GOOS == "darwin" {
		// Separate from `bun pm cache`, which only covers ~/.bun/install/cache.
		out = append(out, mk("js/bun/transpiler", "Bun — transpiler cache", "JS", "bun"))
	}
	return out
}
