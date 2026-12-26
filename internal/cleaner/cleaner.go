package cleaner

import "context"

type Result struct {
	Bytes int64
	Items int
	Path  string
}

type Options struct {
	DryRun bool
	Yes    bool
}

type Cleaner interface {
	ID() string
	Name() string
	Category() string
	Available(ctx context.Context) bool
	Scan(ctx context.Context) (Result, error)
	Clean(ctx context.Context, opts Options) (Result, error)
}

// ManualOnly is an optional interface for cleaners that must be selected
// explicitly (by category, by ID, or in the TUI) and are skipped by --all.
type ManualOnly interface {
	ManualOnly() bool
}

// IsManualOnly reports whether c opted out of bulk selection.
func IsManualOnly(c Cleaner) bool {
	m, ok := c.(ManualOnly)
	return ok && m.ManualOnly()
}
