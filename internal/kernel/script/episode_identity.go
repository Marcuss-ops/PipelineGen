package script

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// DefaultEpisodeRevision is the canonical first editorial revision of an
// episode. Legacy payloads without episode_revision keep this value so the
// behaviour is unchanged.
const DefaultEpisodeRevision = "1"

// AttemptKind values distinguish a technical retry (same approved text) from
// a new editorial revision (new content that must pass the overlap gate).
const (
	AttemptKindTechnicalRetry    = "technical_retry"
	AttemptKindEditorialRevision = "editorial_revision"
)

// EpisodeID returns the stable editorial identity of one episode across
// retries: project + generation item id. A retry of the same payload produces
// the same episode id, while a different episode (different item id or
// project) produces a different one. It is deliberately readable and free of
// timestamps or run ids: those change on every attempt and would defeat the
// duplicate gate.
func EpisodeID(project, generationItemID string) string {
	project = strings.TrimSpace(project)
	itemID := strings.TrimSpace(generationItemID)
	switch {
	case project != "" && itemID != "":
		return project + ":" + itemID
	case itemID != "":
		return itemID
	case project != "":
		return project
	default:
		return ""
	}
}

// NormalizeEpisodeRevision trims the revision and defaults an omitted value
// to DefaultEpisodeRevision. A revision is an editorial identity, not a run
// id: retries keep it stable and a deliberate rewrite bumps it.
func NormalizeEpisodeRevision(revision string) string {
	revision = strings.TrimSpace(revision)
	if revision == "" {
		return DefaultEpisodeRevision
	}
	return revision
}

// ValidEpisodeRevision reports whether a revision is a short, whitespace-free
// token that can be stored on the script ledger and job/run metadata.
func ValidEpisodeRevision(revision string) bool {
	if revision == "" {
		return true
	}
	if len(revision) > 64 {
		return false
	}
	for _, r := range revision {
		if r <= 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// NormalizeAttemptKind maps empty or unknown values to the canonical default.
// An omitted attempt kind on the first revision is a technical retry (the
// existing validated text is reused); a higher revision defaults to a new
// editorial revision.
func NormalizeAttemptKind(kind, revision string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch kind {
	case AttemptKindTechnicalRetry, AttemptKindEditorialRevision:
		return kind
	}
	if NormalizeEpisodeRevision(revision) == DefaultEpisodeRevision {
		return AttemptKindTechnicalRetry
	}
	return AttemptKindEditorialRevision
}

// EpisodeIdempotencyKey derives the default idempotency key from the episode
// identity, its editorial revision, the approved payload digest and the
// attempt coordinates. A technical retry of the same revision/payload returns
// the same key, while a new editorial revision or a different payload gets a
// new key. Callers that explicitly supply an idempotency key keep it.
func EpisodeIdempotencyKey(episodeID, revision, payloadSHA256, attemptKind string, attemptNumber int) string {
	episodeID = strings.TrimSpace(episodeID)
	revision = NormalizeEpisodeRevision(revision)
	payloadSHA256 = strings.TrimSpace(payloadSHA256)
	if episodeID == "" || payloadSHA256 == "" {
		return ""
	}
	if attemptNumber < 1 {
		attemptNumber = 1
	}
	sum := sha256.Sum256([]byte(
		episodeID + "|" + revision + "|" + payloadSHA256 + "|" +
			NormalizeAttemptKind(attemptKind, revision) + "|" + strconv.Itoa(attemptNumber),
	))
	return "ep_" + hex.EncodeToString(sum[:])
}
