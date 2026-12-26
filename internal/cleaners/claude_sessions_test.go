package cleaners

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ariefsn/dust/internal/cleaner"
)

const (
	idleID = "11111111-1111-4111-8111-111111111111"
	busyID = "22222222-2222-4222-8222-222222222222"
	linkID = "33333333-3333-4333-8333-333333333333"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeProcesses(t *testing.T, out string, err error) {
	t.Helper()
	orig := processSnapshot
	processSnapshot = func() (string, error) { return out, err }
	t.Cleanup(func() { processSnapshot = orig })
}

// setupSessions returns the project dir holding the fake sessions.
func setupSessions(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CODE_TMPDIR", base)
	proj := filepath.Join(base, "claude-"+strconv.Itoa(os.Getuid()), "-work-app")
	writeFile(t, filepath.Join(proj, idleID, "scratchpad", "a"))
	writeFile(t, filepath.Join(proj, busyID, "scratchpad", "a"))
	writeFile(t, filepath.Join(proj, "not-a-session", "a"))
	target := t.TempDir()
	writeFile(t, filepath.Join(target, "keep"))
	if err := os.Symlink(target, filepath.Join(proj, linkID)); err != nil {
		t.Fatal(err)
	}
	return proj
}

func sessionsByID(t *testing.T) map[string]cleaner.Cleaner {
	t.Helper()
	out := map[string]cleaner.Cleaner{}
	for _, c := range ClaudeSessions() {
		out[strings.TrimPrefix(c.ID(), claudeSessionIDPrefix)] = c
	}
	return out
}

func TestClaudeSessionsOnlyListsRealSessionDirs(t *testing.T) {
	setupSessions(t)
	fakeProcesses(t, "", nil)
	got := sessionsByID(t)
	if len(got) != 2 || got[idleID] == nil || got[busyID] == nil {
		t.Fatalf("unexpected sessions: %v", got)
	}
	if !cleaner.IsManualOnly(got[idleID]) {
		t.Error("sessions must be manual-only")
	}
}

func TestClaudeSessionClean(t *testing.T) {
	proj := setupSessions(t)
	fakeProcesses(t, "node /tmp/x/"+busyID+"/scratchpad/server.js", nil)
	got := sessionsByID(t)
	ctx := context.Background()

	if _, err := got[busyID].Clean(ctx, cleaner.Options{}); !errors.Is(err, errSessionInUse) {
		t.Errorf("busy session: got %v, want errSessionInUse", err)
	}
	if res, _ := got[busyID].Scan(ctx); res.Bytes != 0 {
		t.Errorf("busy session reports %d bytes, want 0", res.Bytes)
	}
	if !strings.Contains(got[busyID].Name(), "in use") {
		t.Errorf("busy session name = %q", got[busyID].Name())
	}

	if _, err := got[idleID].Clean(ctx, cleaner.Options{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if !cleaner.IsDir(filepath.Join(proj, idleID)) {
		t.Fatal("dry run deleted the session")
	}

	// Read-only directory, as left by a Go module cache.
	if err := os.Chmod(filepath.Join(proj, idleID, "scratchpad"), 0o555); err != nil {
		t.Fatal(err)
	}
	res, err := got[idleID].Clean(ctx, cleaner.Options{})
	if err != nil || res.Bytes != 5 {
		t.Fatalf("clean = %+v, %v", res, err)
	}
	if cleaner.Exists(filepath.Join(proj, idleID)) {
		t.Error("idle session still exists")
	}
	if !cleaner.IsDir(filepath.Join(proj, busyID)) {
		t.Error("busy session was deleted")
	}
}

func TestClaudeSessionFailsClosed(t *testing.T) {
	setupSessions(t)
	fakeProcesses(t, "", errors.New("no ps"))
	if _, err := sessionsByID(t)[idleID].Clean(context.Background(), cleaner.Options{}); !errors.Is(err, errSessionInUse) {
		t.Errorf("got %v, want errSessionInUse", err)
	}
}

func TestStripSessionIDs(t *testing.T) {
	got := stripSessionIDs("dust clean --item=claude/session/" + idleID + "\nnode /tmp/" + busyID)
	if strings.Contains(got, idleID) || !strings.Contains(got, busyID) {
		t.Errorf("got %q", got)
	}
}
