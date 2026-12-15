package scriptgeneration

import "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/duration"

func parseSpeechRateMultiplier(raw string) float64 { return duration.ParseSpeechRateMultiplier(raw) }
