// Command benchstage is a temporary staging-only A/B harness.
//
// It reads the same payload.<video>.json used by the YouTube ingest queue,
// merges the requested windows with a chosen tolerance, and stages every
// block through the canonical FilesystemStager + YTDLP downloader. It never
// touches the database, the outbox, or Drive.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"go.uber.org/zap"

	appacq "github.com/Marcuss-ops/PipelineGen/internal/capabilities/acquisition"
	youtubeusecase "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/usecase"
	infacq "github.com/Marcuss-ops/PipelineGen/internal/platform/acquisition"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/downloader"
	"github.com/Marcuss-ops/PipelineGen/pkg/security"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

func main() {
	video := flag.String("video", "", "video id")
	tolerance := flag.Int("tolerance", 15, "merge tolerance in seconds")
	payloadPath := flag.String("payload", "", "payload JSON path")
	stagingRoot := flag.String("staging-root", "", "fresh staging root")
	lanes := flag.Int("lanes", 4, "staging concurrency")
	flag.Parse()

	if *video == "" || *payloadPath == "" || *stagingRoot == "" {
		fmt.Fprintln(os.Stderr, "-video, -payload and -staging-root are required")
		os.Exit(2)
	}
	if *lanes < 1 {
		*lanes = 1
	}

	raw, err := os.ReadFile(*payloadPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read payload: %v\n", err)
		os.Exit(1)
	}
	var p payload
	if err := json.Unmarshal(raw, &p); err != nil {
		fmt.Fprintf(os.Stderr, "parse payload: %v\n", err)
		os.Exit(1)
	}
	blocks := mergeBlocks(p, *tolerance)
	if len(blocks) == 0 {
		fmt.Fprintln(os.Stderr, "no blocks")
		os.Exit(1)
	}

	cfg, err := config.Get()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}
	security.SetAllowedHosts(cfg.Security.AllowedDownloadHosts)
	sectionTimeout := 12 * time.Minute
	if cfg.Jobs.YoutubeSectionDownloadTimeoutSeconds > 0 {
		sectionTimeout = time.Duration(cfg.Jobs.YoutubeSectionDownloadTimeoutSeconds) * time.Second
	}
	log := zap.NewNop()
	dl := downloader.NewYTDLP(cfg)
	fetch := func(ctx context.Context, req appacq.PrepareRequest, dstPath string, _ func(infacq.FetchResult)) error {
		dlReq := &downloader.DownloadRequest{
			URL:        req.Source.URL,
			OutputPath: dstPath + ".%(ext)s",
			Timeout:    req.Timeout,
			UseCookies: true,
		}
		if req.Source.MergeFormat != "" {
			dlReq.MergeFormat = req.Source.MergeFormat
		} else {
			dlReq.MergeFormat = "mp4"
		}
		if req.Source.DownloadSection != "" {
			dlReq.DownloadSections = []string{req.Source.DownloadSection}
			dlReq.ForceKeyframes = req.Source.ForceKeyframes
		}
		if err := dl.Download(ctx, dlReq); err != nil {
			return err
		}
		tmpl := dstPath + ".%(ext)s"
		resolved, err := downloader.ResolveDownloadedSegmentPath(tmpl)
		if err != nil {
			return err
		}
		if resolved != dstPath {
			if err := os.Rename(resolved, dstPath); err != nil {
				return err
			}
		}
		return nil
	}
	stager, err := infacq.NewFilesystemStager(infacq.Options{
		StagingRoot: *stagingRoot,
		Fetch:       fetch,
		Log:         log,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "build stager: %v\n", err)
		os.Exit(1)
	}

	startAll := time.Now()
	results := make([]blockResult, len(blocks))
	sem := make(chan struct{}, *lanes)
	var wg sync.WaitGroup
	for i, b := range blocks {
		i, b := i, b
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			section := fmt.Sprintf("*%s-%s",
				textutil.FormatSecondsToTimestamp(b.Start),
				textutil.FormatSecondsToTimestamp(b.End))
			start := time.Now()
			source := appacq.SourceRef{
				URL:             p.URL,
				DownloadSection: section,
				ForceKeyframes:  true,
				MergeFormat:     "mp4",
				PolicyVersion:   youtubeusecase.ProcessSegmentPolicyVersion,
			}
			pc, prepErr := stager.Prepare(context.Background(), appacq.PrepareRequest{
				Source:         source,
				CallerRef:      "benchstage:" + *video,
				IdempotencyKey: appacq.DeriveIdempotencyKey(source),
				Timeout:        sectionTimeout,
				TTL:            24 * time.Hour,
			})
			elapsed := time.Since(start).Seconds()
			res := blockResult{
				Section: section,
				Start:   b.Start,
				End:     b.End,
				Seconds: b.End - b.Start,
				Elapsed: elapsed,
			}
			if prepErr != nil {
				res.Err = prepErr.Error()
			} else {
				res.Bytes = pc.SizeBytes
				if relErr := stager.Release(context.Background(), pc.CleanupToken); relErr != nil {
					fmt.Fprintf(os.Stderr, "release %s: %v\n", section, relErr)
				}
			}
			results[i] = res
		}()
	}
	wg.Wait()

	out := runResult{
		Video:     *video,
		Tolerance: *tolerance,
		Blocks:    len(blocks),
		Wall:      time.Since(startAll).Seconds(),
		Items:     results,
	}
	for _, r := range results {
		out.SumBlock += r.Elapsed
		out.Bytes += r.Bytes
		out.SourceSecs += r.Seconds
		if r.Err != "" {
			out.Failed++
		} else {
			out.OK++
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(os.Stderr, "encode result: %v\n", err)
		os.Exit(1)
	}
	if out.Failed > 0 {
		os.Exit(1)
	}
}
