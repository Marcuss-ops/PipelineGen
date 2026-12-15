package ports

import (
	"context"
	"time"
)

// RecentNarrative is one delivered episode's spoken text, as the duplicate
// gate needs it. It carries no timeline or bindings: the gate compares the
// words the voice will say, nothing else.
type RecentNarrative struct {
	ScriptID        int64
	Topic           string
	Project         string
	EpisodeID       string
	EpisodeRevision string
	Text            string
	Language        string
	CreatedAt       time.Time
}

// RecentNarrativeReader answers "which other episodes already said something
// close to this text?". The candidate episode_id AND episode_revision are
// excluded together (technical retries of the same approved text); a different
// revision of the same episode is compared as new content. Rows without
// episode_id remain visible and blocking until reconciled. When the candidate
// has no episode_id the reader falls back to excluding the same project
// (legacy behaviour). It is a narrow read port so the preflight does not depend
// on the whole script repository, and so the gate can be unverified (never
// silently green) when the reader is absent.
type RecentNarrativeReader interface {
	RecentNarratives(ctx context.Context, project, episodeID, episodeRevision, language string, limit int) ([]RecentNarrative, error)
}
