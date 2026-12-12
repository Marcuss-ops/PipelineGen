// semantic-extract runs BrainRust's semantic engine on a text file without
// creating a video job or writing to the media catalog. It writes a versioned
// extraction and production-plan report to stdout or to --output.

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
	"go.uber.org/zap"
)

func main() {
	inputPath := flag.String("input", "", "text or transcript file to analyze, or - for stdin (required unless --request)")
	requestPath := flag.String("request", "", "replay a semantic request JSON (operation, language, scenes) instead of chunking a text")
	outputPath := flag.String("output", "-", "JSON output path, or - for stdout")
	language := flag.String("language", "en", "BCP-47 language code")
	enginePath := flag.String("engine", defaultEnginePath(), "path to the BrainRust semantic-engine binary")
	sceneWords := flag.Int("scene-words", 320, "target maximum words per scene chunk")
	flag.Parse()

	if strings.TrimSpace(*inputPath) == "" && strings.TrimSpace(*requestPath) == "" {
		fatal("--input or --request is required")
	}
	if *inputPath != "" && *requestPath != "" {
		fatal("--input and --request are mutually exclusive")
	}
	if strings.TrimSpace(*language) == "" {
		fatal("--language cannot be empty")
	}
	if *sceneWords < 20 {
		fatal("--scene-words must be at least 20")
	}

	var req request
	var text, sourcePath string
	if *requestPath != "" {
		// A request replay keeps the exact scene boundaries the job used, so the
		// report can be compared with the production result scene by scene.
		raw, readErr := readInput(*requestPath)
		if readErr != nil {
			fatal("read request: %v", readErr)
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			fatal("decode request: %v", err)
		}
		if len(req.Scenes) == 0 {
			fatal("request has no scenes")
		}
		if strings.TrimSpace(req.Language) == "" {
			req.Language = strings.TrimSpace(*language)
		}
		texts := make([]string, 0, len(req.Scenes))
		for _, item := range req.Scenes {
			texts = append(texts, item.Text)
		}
		text = strings.TrimSpace(strings.Join(texts, "\n"))
		sourcePath = *requestPath
	} else {
		data, err := readInput(*inputPath)
		if err != nil {
			fatal("read input: %v", err)
		}
		text = strings.TrimSpace(string(data))
		sourcePath = *inputPath
		req = request{Operation: "analyze_script", Language: strings.TrimSpace(*language)}
		for i, chunk := range splitIntoScenes(text, *sceneWords) {
			req.Scenes = append(req.Scenes, scene{SceneID: fmt.Sprintf("scene_%03d", i+1), Text: chunk})
		}
	}
	if text == "" {
		fatal("input text is empty")
	}
	semanticScenes := make([]scriptgen.SemanticSceneInput, 0, len(req.Scenes))
	for _, item := range req.Scenes {
		semanticScenes = append(semanticScenes, scriptgen.SemanticSceneInput{SceneID: item.SceneID, Text: item.Text})
	}
	executor := rustexec.NewSemanticEngineExecutor(*enginePath, "", zap.NewNop())
	defer executor.Close()
	adapter, err := rustexec.NewSemanticEngineAdapter(executor)
	if err != nil {
		fatal("create semantic engine adapter: %v", err)
	}
	semanticScript, err := adapter.SemanticScript(context.Background(), req.Language, semanticScenes)
	if err != nil {
		fatal("run semantic engine: %v", err)
	}
	consolidation, plan, _, err := scriptgen.PlanScriptProduction(semanticScript)
	if err != nil {
		fatal("build production plan: %v", err)
	}
	report := buildReport(sourcePath, req.Operation, req.Language, text, *sceneWords, semanticScenes, semanticScript.Scenes, semanticScript.Identities, consolidation, plan)
	result, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fatal("encode output JSON: %v", err)
	}
	result = append(result, '\n')
	if *outputPath == "-" {
		if _, err := os.Stdout.Write(result); err != nil {
			fatal("write stdout: %v", err)
		}
		return
	}
	if err := atomicwrite.WriteFile(*outputPath, result, 0o644); err != nil {
		fatal("write output: %v", err)
	}
}
