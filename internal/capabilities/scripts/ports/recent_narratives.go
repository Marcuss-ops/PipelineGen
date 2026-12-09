package ports

import (
	"context"
	"time"
)

// RecentNarrative is one delivered episode's spoken text, as the duplicate
// gate needs it. It carries no timeline or bindings: the gate compares the
// words the voice will say, nothing else.
type RecentNarrative struct {
	ScriptID  int64
	Topic     string
	Project   string
	Text      string
	Language  string
	CreatedAt time.Time
}

// RecentNarrativeReader answers "which episodes of this project already said
// something close to this text?". It is a narrow read port so the preflight
// does not depend on the whole script repository, and so the gate can be
// unverified (never silently green) when the reader is absent.
type RecentNarrativeReader interface {
	RecentNarratives(ctx context.Context, project, language string, limit int) ([]RecentNarrative, error)
}
