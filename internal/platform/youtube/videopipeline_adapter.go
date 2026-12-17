// Package youtube — infrastructure-level adapter that converts the concrete
// `videomuscles.YouTubeCutRequest`/`videomuscles.YouTubeCutResult` (the only
// pair the existing transcoder pipeline understands) into the canonical
// app-layer `youtubeapp.VideoCutRequest`/`youtubeapp.VideoCutResult` DTOs.
//
// Per PR2 followup (June 2026): the metadata inside `VideoCutResult` is
// the canonical `*youtubeapp.DownloaderMetadata` DTO. The infra
// `videomuscles.YouTubeMetadata`
// struct is converted to `*youtubeapp.DownloaderMetadata` here at the seam
// (no leakage to caller beyond the canonical DTO).
package youtube

import (
	"context"

	// DTOs (VideoCutRequest/Result, DownloaderMetadata, VideoChapter) live in ports/.
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/videomuscles"
	youtubeapp "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// VideoPipelineAdapter wraps videomuscles.Pipeline and converts between
// application-layer DTOs (VideoCutRequest/VideoCutResult) and the concrete
// infrastructure types (videomuscles.YouTubeCutRequest/YouTubeCutResult).
type VideoPipelineAdapter struct {
	inner *videomuscles.Pipeline
}

// NewVideoPipelineAdapter creates a new adapter.
func NewVideoPipelineAdapter(p *videomuscles.Pipeline) *VideoPipelineAdapter {
	return &VideoPipelineAdapter{inner: p}
}

// copyrightTransform converts the application-layer treatment DTO into the
// kernel media-execution shape the pipeline and the wire transport consume.
// nil in, nil out: an untreated request must reach the executor exactly as
// before (no `copyright` key on the wire).
func copyrightTransform(in *youtubeapp.CopyrightTransform) *kernelmedia.CopyrightTransform {
	if in == nil {
		return nil
	}
	return &kernelmedia.CopyrightTransform{
		ZoomPercent: in.ZoomPercent,
		Mirror:      in.Mirror,
		OldTVAudio:  in.OldTVAudio,
	}
}

// DownloadAndCutYouTubeVideo implements youtube.VideoPipeline.
func (a *VideoPipelineAdapter) DownloadAndCutYouTubeVideo(ctx context.Context, req youtubeapp.VideoCutRequest) (*youtubeapp.VideoCutResult, error) {
	infraReq := videomuscles.YouTubeCutRequest{
		URL:               req.URL,
		VideoID:           req.VideoID,
		Start:             req.Start,
		Duration:          req.Duration,
		OutputName:        req.OutputName,
		ForceKeyframes:    req.ForceKeyframes,
		KeepAudio:         req.KeepAudio,
		CutMode:           req.CutMode,
		Strategy:          req.Strategy,
		OutputDir:         req.OutputDir,
		PreDownloadedPath: req.PreDownloadedPath,
		SourceOffsetSec:   req.SourceOffsetSec,
		SkipMetadataFetch: req.SkipMetadataFetch,
		Copyright:         copyrightTransform(req.Copyright),
	}

	infraResult, err := a.inner.DownloadAndCutYouTubeVideo(ctx, infraReq)
	if err != nil {
		return nil, err
	}

	var meta *youtubeapp.DownloaderMetadata
	if infraResult != nil && infraResult.Metadata != nil {
		ym := infraResult.Metadata
		meta = &youtubeapp.DownloaderMetadata{
			ID:           ym.ID,
			Title:        ym.Title,
			Description:  ym.Description,
			Language:     ym.Language,
			Uploader:     ym.Uploader,
			UploadDate:   ym.UploadDate,
			ViewCount:    ym.ViewCount,
			Duration:     ym.Duration,
			ThumbnailURL: ym.ThumbnailURL,
			Categories:   ym.Categories,
			Tags:         ym.Tags,
			// T1.2 probe propagation: the infra dump derived these from the
			// subtitles/automatic_captions dictionaries; carry them across
			// so the cut result reports caption availability too.
			HasCaptions:      ym.HasCaptions,
			CaptionLanguages: append([]string(nil), ym.CaptionLanguages...),
		}
		for _, ch := range ym.Chapters {
			meta.Chapters = append(meta.Chapters, youtubeapp.VideoChapter{
				Title:     ch.Title,
				StartTime: ch.StartTime,
				EndTime:   ch.EndTime,
			})
		}
	}

	var localPath string
	var receipt *youtubeapp.TransformReceipt
	if infraResult != nil {
		localPath = infraResult.LocalPath
		receipt = infraResult.CopyrightReceipt
	}

	return &youtubeapp.VideoCutResult{
		LocalPath:        localPath,
		Metadata:         meta,
		CopyrightReceipt: receipt,
	}, nil
}
