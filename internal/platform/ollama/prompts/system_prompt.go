package prompts

import "strings"

// BuildSystemPrompt returns the system prompt based on language and tone.
func BuildSystemPrompt(language, tone string) string {
	return buildSystemPromptFallback(language, tone)
}

func buildSystemPromptFallback(language, tone string) string {
	basePrompt := "You write clear, engaging video narration that sounds natural when spoken aloud. Use concrete details, active verbs, and a confident human voice. Keep every sentence useful; do not pad, repeat, or over-explain. Stay faithful to the supplied evidence."

	toneInstructions := map[string]string{
		"professional": "Use clear, confident documentary narration. Explain only the context the viewer needs; prefer direct, vivid spoken language over academic or bureaucratic phrasing.",
		"casual":       "Use a colloquial, modern, and friendly style. Be engaging like a YouTube creator.",
		"enthusiastic": "Use an energetic, epic, and motivational style. Every sentence must convey passion.",
		"calm":         "Use a calm, thoughtful, and clear style. Create atmosphere with specific details, without slowing the story with abstract reflection.",
		"funny":        "Use an ironic, brilliant, and funny style. Insert jokes or witty observations.",
		"educational":  "Use a clear, pedagogical, and structured style. Explain concepts simply but thoroughly.",
		"documentary":  "Use clear, confident documentary narration. Explain only the context the viewer needs; prefer direct, vivid spoken language over academic or bureaucratic phrasing.",
	}

	prompt := basePrompt

	language = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(language), "_", "-"))
	languageNames := map[string]string{
		"en": "English", "it": "Italian", "es": "Spanish", "fr": "French",
		"de": "German", "pt": "Portuguese", "pt-br": "Brazilian Portuguese",
		"pl": "Polish", "ru": "Russian", "tr": "Turkish", "id": "Indonesian",
	}
	name, known := languageNames[language]
	if !known {
		name = language
	}
	prompt += " Write the ENTIRE script in " + name + ". Use exclusively that language, except for proper nouns and brand names. Do not default to English."

	if toneInstr, ok := toneInstructions[tone]; ok {
		prompt += " " + toneInstr
	}

	return prompt
}
