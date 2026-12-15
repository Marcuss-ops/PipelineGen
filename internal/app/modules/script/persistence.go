package script

import (
	"context"
	"fmt"
	"sort"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	documentadapters "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters"
	processor "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/processor"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// GenerationPersistence adapts the durable script generation persistence port
// to the canonical PersistenceProcessor.
type GenerationPersistence struct {
	processor *processor.PersistenceProcessor
}

// NewGenerationPersistence constructs the canonical script persistence adapter.
func NewGenerationPersistence(repo scriptports.ScriptRepository, log *zap.Logger) *GenerationPersistence {
	if repo == nil {
		return nil
	}
	return &GenerationPersistence{processor: processor.NewPersistenceProcessor(repo, log)}
}

// Persist implements scriptgen.ScriptPersistence.
func (p *GenerationPersistence) Persist(ctx context.Context, input scriptgen.ScriptPersistenceInput) (int64, error) {
	if p == nil || p.processor == nil {
		return 0, fmt.Errorf("script generation persistence adapter is not configured")
	}
	if input.Result == nil {
		return 0, fmt.Errorf("script generation persistence result is nil")
	}

	language := input.Request.SourceLanguage
	parts := make([]string, 0, len(input.Result.Scenes))
	scenes := make([]scriptpkg.SpecScene, 0, len(input.Result.Scenes))
	wordCount := 0
	for _, scene := range input.Result.Scenes {
		text := strings.TrimSpace(scene.Text[language])
		if text == "" {
			langs := make([]string, 0, len(scene.Text))
			for lang := range scene.Text {
				langs = append(langs, string(lang))
			}
			sort.Strings(langs)
			if len(langs) > 0 {
				text = strings.TrimSpace(scene.Text[scriptgen.Language(langs[0])])
			}
		}
		if text == "" {
			continue
		}
		parts = append(parts, text)
		wordCount += len(strings.Fields(text))
		scenes = append(scenes, scriptpkg.SpecScene{
			ID:    scene.ID,
			Index: len(scenes),
			Text:  text,
			Kind:  scriptpkg.SceneNarration,
		})
	}
	text := strings.TrimSpace(strings.Join(parts, "\n\n"))
	if text == "" {
		return 0, fmt.Errorf("script generation persistence has no scene text")
	}
	if input.Result.WordCount > 0 {
		wordCount = input.Result.WordCount
	}

	episodeID := strings.TrimSpace(input.Request.EpisodeID)
	if episodeID == "" {
		itemID := strings.TrimSpace(input.Request.GenerationItemID)
		if itemID == "" {
			itemID = strings.TrimSpace(input.Request.IdempotencyKey)
		}
		episodeID = scriptpkg.EpisodeID(input.Request.Project, itemID)
	}
	plan := &scriptpkg.ResolvedGenerationPlan{
		ID:                         input.Request.IdempotencyKey,
		Title:                      input.Request.Title,
		Topic:                      input.Request.Source.Topic,
		Language:                   string(language),
		Project:                    input.Request.Project,
		GenerationItemID:           input.Request.GenerationItemID,
		EpisodeID:                  episodeID,
		EpisodeRevision:            scriptpkg.NormalizeEpisodeRevision(input.Request.EpisodeRevision),
		AllowScriptOverlap:         input.Request.AllowScriptOverlap,
		ScriptOverlapAuthorization: input.Request.ScriptOverlapAuthorization,
		Mode:                       string(input.Request.Source.Type),
		TargetWords:                input.Request.ScriptParams.TargetWords,
		PromptVersion:              input.Request.ScriptParams.PromptVersion,
		SaveToDB:                   true,
	}
	post, err := p.processor.Process(ctx, plan, documentadapters.ProcessInput{
		Text:              text,
		WordCount:         wordCount,
		SpecScene:         scriptpkg.SpecSceneOutput{Version: 1, Scenes: scenes},
		CacheStatus:       "generated",
		EffectiveLanguage: string(language),
	})
	if err != nil {
		return 0, err
	}
	if post == nil || post.ScriptID <= 0 {
		return 0, fmt.Errorf("canonical persistence returned invalid script_id")
	}
	return post.ScriptID, nil
}

var _ scriptgen.ScriptPersistence = (*GenerationPersistence)(nil)
