package script

import (
	"sort"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// stockSummaryThresholdAssets is the documented minimum when no Drive pool is
// declared. It matches STOCK_DIVERSITY_TOO_LOW: two clips repeated over a long
// video is a degradation, not a stylistic choice.
const stockSummaryThresholdAssets = 4

// stockSummaryReport makes the visual source an operator can see BEFORE the
// submit. Ticket 12: a 30-minute video was built from two ClipRender assets and
// only the rendered result revealed it.
type stockSummaryReport struct {
	Source         string   `json:"source"` // pool | bindings | mixed | none
	DistinctAssets int      `json:"distinct_assets"`
	PoolFolderID   string   `json:"pool_folder_id,omitempty"`
	PoolFolderIDs  []string `json:"pool_folder_ids,omitempty"`
	IntroClips     int      `json:"intro_clips"`
	Threshold      int      `json:"threshold_assets"`
}

// collectStockSummary is a pure projection of the payload. It never reads the
// catalog: it answers "what did the caller declare?", which is the fact that
// was missing when the pool was replaced by two fixed clips.
func collectStockSummary(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	assets := map[string]struct{}{}
	pools := map[string]struct{}{}
	introClips := 0
	declared := false
	for index := range env.Items {
		item := &env.Items[index]
		for _, binding := range item.Output.StockBindings {
			declared = true
			if binding.IsPool() || strings.TrimSpace(binding.FolderID) != "" {
				if folder := strings.TrimSpace(binding.FolderID); folder != "" {
					pools[folder] = struct{}{}
				}
				continue
			}
			id := strings.ToLower(strings.TrimSpace(binding.AssetID))
			if id == "" {
				id = strings.ToLower(strings.TrimSpace(binding.DriveLink))
			}
			if id != "" {
				assets[id] = struct{}{}
			}
		}
		// Intro and coda clips are part of the perceived variety even when
		// they are ClipRender fragments rather than stock files.
		if item.Intro != nil {
			introClips += len(item.Intro.ClipIDs)
			for _, id := range item.Intro.ClipIDs {
				if trimmed := strings.ToLower(strings.TrimSpace(id)); trimmed != "" {
					assets[trimmed] = struct{}{}
				}
			}
		}
		if item.Outro != nil {
			introClips += len(item.Outro.ClipIDs)
			for _, id := range item.Outro.ClipIDs {
				if trimmed := strings.ToLower(strings.TrimSpace(id)); trimmed != "" {
					assets[trimmed] = struct{}{}
				}
			}
		}
	}
	if !declared {
		report.StockSummary = nil
		return
	}
	source := "bindings"
	switch {
	case len(pools) > 0 && len(assets) > 0:
		source = "mixed"
	case len(pools) > 0:
		source = "pool"
	case len(assets) == 0:
		source = "none"
	}
	poolsList := make([]string, 0, len(pools))
	for folder := range pools {
		poolsList = append(poolsList, folder)
	}
	sort.Strings(poolsList)
	report.StockSummary = &stockSummaryReport{
		Source:         source,
		DistinctAssets: len(assets),
		PoolFolderID:   strings.Join(poolsList, ","),
		PoolFolderIDs:  poolsList,
		IntroClips:     introClips,
		Threshold:      stockSummaryThresholdAssets,
	}
}
