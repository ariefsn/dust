package cleaners

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ariefsn/dust/internal/cleaner"
)

// Claude Code keeps per-session temp files (scratchpad, task output, pasted
// images) under <tmp>/claude-<uid>/<encoded project path>/<session uuid>/.
// These grow to gigabytes when a session clones a repo or installs
// node_modules there. Chat transcripts live in ~/.claude/projects and are
// never touched.

const claudeSessionIDPrefix = "claude/session/"

var (
	sessionUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

	errSessionInUse = errors.New("session is in use by a running process — skipped")
)

// ClaudeSessions returns one cleaner per session temp dir, so sessions can be
// picked individually.
func ClaudeSessions() []cleaner.Cleaner {
	root := claudeTmpRoot()
	if !ownedDir(root) {
		return nil
	}
	// All sessions from one enumeration share a single process snapshot. It is
	// taken lazily, on first use.
	snapshot := sync.OnceValues(processSnapshot)

	var out []cleaner.Cleaner
	projects, _ := os.ReadDir(root)
	for _, p := range projects {
		if !p.IsDir() { // false for symlinks too
			continue
		}
		sessions, _ := os.ReadDir(filepath.Join(root, p.Name()))
		for _, s := range sessions {
			if !s.IsDir() || !sessionUUID.MatchString(s.Name()) {
				continue
			}
			cs := claudeSession{
				root:     root,
				project:  p.Name(),
				uuid:     s.Name(),
				snapshot: snapshot,
			}
			cs.name = sync.OnceValue(cs.buildName)
			out = append(out, cs)
		}
	}
	return out
}

func claudeTmpRoot() string {
	base := os.Getenv("CLAUDE_CODE_TMPDIR")
	if base == "" {
		base = "/tmp"
		if runtime.GOOS == "darwin" {
			base = "/private/tmp"
		}
	}
	return filepath.Join(base, "claude-"+strconv.Itoa(os.Getuid()))
}

// ownedDir reports whether p is a real directory (not a symlink) owned by the
// current user. The temp dir is world-writable, so the name alone proves nothing.
func ownedDir(p string) bool {
	fi, err := os.Lstat(p)
	if err != nil || !fi.IsDir() {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

type claudeSession struct {
	root, project, uuid string
	snapshot            func() (string, error)
	// name is computed once: the TUI asks for it on every render.
	name func() string
}

func (s claudeSession) ID() string       { return claudeSessionIDPrefix + s.uuid }
func (s claudeSession) Category() string { return "Claude" }

// ManualOnly keeps sessions out of `dust clean --all`: a scratchpad may hold
// work the user still wants, so each deletion has to be asked for.
func (s claudeSession) ManualOnly() bool { return true }

func (s claudeSession) path() string { return filepath.Join(s.root, s.project, s.uuid) }

func (s claudeSession) Name() string { return s.name() }

func (s claudeSession) buildName() string {
	state := formatAge(time.Since(s.lastActive()))
	if s.inUse(s.snapshot) {
		state = "in use"
	}
	// State and short ID come first so they survive truncation in the TUI.
	return fmt.Sprintf("%s · %s · %s", state, s.uuid[:8], shortProjectName(s.project))
}

func (s claudeSession) Available(ctx context.Context) bool { return cleaner.IsDir(s.path()) }

// Scan reports 0 bytes for a session in use: nothing there is reclaimable now.
func (s claudeSession) Scan(ctx context.Context) (cleaner.Result, error) {
	if s.inUse(s.snapshot) {
		return cleaner.Result{Path: s.path()}, nil
	}
	b, n, err := cleaner.DirSize(ctx, s.path())
	return cleaner.Result{Bytes: b, Items: n, Path: s.path()}, err
}

func (s claudeSession) Clean(ctx context.Context, opts cleaner.Options) (cleaner.Result, error) {
	// Take a fresh snapshot: the session may have been resumed since the scan.
	if s.inUse(processSnapshot) {
		return cleaner.Result{}, errSessionInUse
	}
	b, n, _ := cleaner.DirSize(ctx, s.path())
	res := cleaner.Result{Bytes: b, Items: n, Path: s.path()}
	if opts.DryRun {
		return res, nil
	}
	roots := []string{s.root}
	err := cleaner.SafeRemoveAll(s.path(), roots)
	if errors.Is(err, fs.ErrPermission) {
		// Go module caches inside a scratchpad have read-only directories.
		makeDirsWritable(s.path())
		err = cleaner.SafeRemoveAll(s.path(), roots)
	}
	if err != nil {
		return cleaner.Result{}, err
	}
	return res, nil
}

// inUse fails closed: if processes can't be inspected, assume the session is live.
func (s claudeSession) inUse(snapshot func() (string, error)) bool {
	out, err := snapshot()
	return err != nil || strings.Contains(out, s.uuid)
}

// lastActive is the newest mtime among the transcript and everything in the
// session dir, down to a few levels: a parent's mtime doesn't change when a
// file deeper down is rewritten, and a full walk would be slow.
func (s claudeSession) lastActive() time.Time {
	var latest time.Time
	note := func(fi fs.FileInfo, err error) {
		if err == nil && fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
	}
	const maxDepth = 4
	base := strings.Count(s.path(), string(filepath.Separator))
	_ = filepath.WalkDir(s.path(), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		note(d.Info())
		if d.IsDir() && (d.Name() == "node_modules" ||
			strings.Count(p, string(filepath.Separator))-base >= maxDepth) {
			return fs.SkipDir
		}
		return nil
	})
	transcripts, _ := filepath.Glob(filepath.Join(cleaner.Home(), ".claude", "projects", "*", s.uuid+".jsonl"))
	for _, p := range transcripts {
		note(os.Stat(p))
	}
	return latest
}

// processSnapshot returns the command lines and open paths of running
// processes as one searchable string. It is a variable so tests can replace it.
var processSnapshot = func() (string, error) {
	cmds, err := exec.Command("ps", "-axww", "-o", "command=").Output()
	if err != nil {
		return "", fmt.Errorf("ps: %w", err)
	}
	// `dust clean --item=claude/session/<uuid>` names the session itself; that
	// must not count as the session being in use.
	text := stripSessionIDs(string(cmds))

	open, err := openPaths()
	if err != nil {
		return "", err
	}
	return text + "\n" + open, nil
}

var sessionItemID = regexp.MustCompile(`(?i)` + claudeSessionIDPrefix + `[0-9a-f-]{36}`)

func stripSessionIDs(s string) string { return sessionItemID.ReplaceAllString(s, "") }

func openPaths() (string, error) {
	if runtime.GOOS == "linux" {
		var b strings.Builder
		for _, pattern := range []string{"/proc/[0-9]*/cwd", "/proc/[0-9]*/fd/*"} {
			links, _ := filepath.Glob(pattern)
			for _, l := range links {
				if target, err := os.Readlink(l); err == nil {
					b.WriteString(target + "\n")
				}
			}
		}
		if b.Len() == 0 {
			return "", errors.New("cannot read /proc")
		}
		return b.String(), nil
	}
	lsof := "/usr/sbin/lsof" // not always on $PATH
	if !cleaner.Exists(lsof) {
		lsof = "lsof"
	}
	var out bytes.Buffer
	cmd := exec.Command(lsof, "-w", "-n", "-P", "-u", strconv.Itoa(os.Getuid()), "-Fn")
	cmd.Stdout = &out
	// lsof exits non-zero for files it can't stat; the listing is still usable.
	if err := cmd.Run(); err != nil && out.Len() == 0 {
		return "", fmt.Errorf("lsof: %w", err)
	}
	return out.String(), nil
}

func makeDirsWritable(root string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
}

// shortProjectName drops the encoded home prefix: Claude encodes
// /Users/me/Work/app as -Users-me-Work-app.
func shortProjectName(encoded string) string {
	home := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(cleaner.Home(), "-")
	if name := strings.TrimPrefix(encoded, home+"-"); name != "" {
		return name
	}
	return encoded
}

func formatAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", max(0, int(d.Minutes())))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
