package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ariefsn/dust/internal/cleaner"
)

func TestAllSkipsManualOnlyCleaners(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CODE_TMPDIR", base)
	id := "11111111-1111-4111-8111-111111111111"
	if err := os.MkdirAll(filepath.Join(base, "claude-"+strconv.Itoa(os.Getuid()), "p", id), 0o755); err != nil {
		t.Fatal(err)
	}

	all, err := selectCleaners(true, nil, nil)
	if err != nil || len(all) == 0 {
		t.Fatalf("--all: %d cleaners, %v", len(all), err)
	}
	for _, c := range all {
		if cleaner.IsManualOnly(c) {
			t.Errorf("--all selected %s", c.ID())
		}
	}
	for name, sel := range map[string][2][]string{
		"category": {{"claude"}, nil},
		"item":     {nil, {"claude/session/" + id}},
	} {
		got, err := selectCleaners(false, sel[0], sel[1])
		if err != nil || len(got) != 1 {
			t.Errorf("%s: %d cleaners, %v", name, len(got), err)
		}
	}
}
