// Package monitor — extraction enqueue port and payloads.
package monitor

import (
	"context"

	channels "github.com/Marcuss-ops/PipelineGen/internal/capabilities/channels"
)

// ActiveKeyPrefix is the canonical job.ActiveKey prefix for channel-sync extraction jobs.
const ActiveKeyPrefix = "channel_sync_"

// JobEnqueuer emits a youtube_clip.extract job for an analyzed video.
type JobEnqueuer interface {
	EnqueueExtract(ctx context.Context, req EnqueueExtractRequest) error
}

// ExtractionSegment is the monitor-owned segment DTO. It mirrors the canonical
// youtube/dto.Segment wire shape field by field; the monitoradapter translates
// at the boundary, so this capability does not import the youtube package.
type ExtractionSegment struct {
	Start            string              `json:"start"`
	End              string              `json:"end"`
	Name             string              `json:"name"`
	Category         string              `json:"category,omitempty"`
	SourceTitle      string              `json:"source_title,omitempty"`
	SourceChannel    string              `json:"source_channel,omitempty"`
	Tags             []string            `json:"tags,omitempty"`
	Summary          string              `json:"summary,omitempty"`
	Topics           []string            `json:"topics,omitempty"`
	Speakers         []string            `json:"speakers,omitempty"`
	MentionedPeople  []string            `json:"mentioned_people,omitempty"`
	Hook             string              `json:"hook,omitempty"`
	QualityScore     float64             `json:"quality_score,omitempty"`
	SearchVisibility string              `json:"search_visibility,omitempty"`
	Texts            []LocalizedClipText `json:"texts,omitempty"`
}

// LocalizedClipText mirrors youtube/dto.LocalizedClipText for the monitor's
// typed surface; monitoradapter owns the translation to the canonical type.
type LocalizedClipText struct {
	LanguageCode       string  `json:"language_code"`
	SourceLanguageCode string  `json:"source_language_code,omitempty"`
	Transcript         string  `json:"transcript,omitempty"`
	Description        string  `json:"description,omitempty"`
	Summary            string  `json:"summary,omitempty"`
	Title              string  `json:"title,omitempty"`
	SourceType         string  `json:"source_type"`
	IsOriginal         bool    `json:"is_original,omitempty"`
	ModelName          string  `json:"model_name,omitempty"`
	ModelVersion       string  `json:"model_version,omitempty"`
	Confidence         float64 `json:"confidence,omitempty"`
}

// ExtractionIntent is the canonical extraction-enqueue intent payload.
type ExtractionIntent struct {
	VideoID       string              `json:"video_id"`
	Title         string              `json:"title"`
	URL           string              `json:"url"`
	Group         string              `json:"group"`
	DriveFolderID string              `json:"drive_folder_id"`
	Segments      []ExtractionSegment `json:"segments"`
	Channel       channels.Channel    `json:"-"`
}

// EnqueueExtractRequest preserves the pre-Fase-8 caller name while resolving to ExtractionIntent.
type EnqueueExtractRequest = ExtractionIntent
