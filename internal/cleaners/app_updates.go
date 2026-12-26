package cleaners

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ariefsn/dust/internal/cleaner"
)

// AppUpdates returns one cleaner per macOS app that left downloaded update
// installers in ~/Library/Caches. Apps re-download an update when needed.
func AppUpdates() []cleaner.Cleaner {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return appUpdatesIn(cleaner.Expand("~/Library/Caches"))
}

func appUpdatesIn(caches string) []cleaner.Cleaner {
	var out []cleaner.Cleaner
	entries, _ := os.ReadDir(caches)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(caches, e.Name())
		if len(updatePaths(dir)) == 0 {
			continue
		}
		out = append(out, multiPath{
			id:       "app-updates/" + e.Name(),
			name:     strings.TrimSuffix(e.Name(), "-updater") + " — downloaded updates",
			category: "App updates",
			paths:    func() []string { return updatePaths(dir) },
		})
	}
	return out
}

// updatePaths returns only the updater-owned paths inside an app's cache dir.
func updatePaths(dir string) []string {
	// electron-updater's default dir holds nothing but updates.
	if strings.HasSuffix(dir, "-updater") && cleaner.IsDir(dir) {
		return []string{dir}
	}
	candidates := []string{"org.sparkle-project.Sparkle"}
	if filepath.Base(dir) == "ai.opencode.desktop" {
		candidates = append(candidates, "Updates")
	}
	// electron-updater with a custom dir name: identified by its marker file.
	if cleaner.Exists(filepath.Join(dir, "pending", "update-info.json")) {
		candidates = append(candidates, "pending", "update.zip")
	}
	var out []string
	for _, c := range candidates {
		if p := filepath.Join(dir, c); cleaner.Exists(p) {
			out = append(out, p)
		}
	}
	return out
}
