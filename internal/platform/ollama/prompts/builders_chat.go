package prompts

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/ollama/types"
)

func resolvedNarrationLength(req *types.TextGenerationRequest) (seconds, minutes, words int) {
	wpm := resolvedWordsPerMinute(req.WordsPerMinute)
	words = req.MinWords
	seconds = req.Duration
	minutes = req.DurationMinutes
	if seconds <= 0 && minutes > 0 {
		seconds = minutes * 60
	}
	if words > 0 {
		seconds = (words*60 + wpm - 1) / wpm
		minutes = (seconds + 59) / 60
		return seconds, minutes, words
	}
	if seconds <= 0 {
		seconds = 60
	}
	if minutes <= 0 {
		minutes = (seconds + 59) / 60
	}
	words = minutes * wpm
	return seconds, minutes, words
}

// BuildChatMessages builds the message list for the chat API.
// If req.WebContext is non-empty, it is prepended as RAG context.
func BuildChatMessages(req *types.TextGenerationRequest) []types.Message {
	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = 0 // unlimited
	}
	// MaxChars is also used by the canonical plain-text pipeline as a
	// per-scene character budget. It must not switch the prompt to the
	// legacy JSON contract: that contract conflicts with the plain-text
	// instruction appended below and can make Gemma return no content.
	isStructured := maxChars > 0 && req.OutputMode == types.OutputModeScriptV1

	durationSeconds, durationMinutes, targetWords := resolvedNarrationLength(req)

	sanitizedSource := types.SanitizeInput(req.SourceText)
	sanitizedTitle := types.SanitizeInput(req.Title)

	var userContent string
	if !isStructured {
		userContent = fmt.Sprintf(`TASK: Write a spoken narrative documentary scene of about %d words (%d seconds, about %d minutes).

VIDEO TITLE: %s
NARRATIVE STYLE: %s

REFERENCE INPUT / INSTRUCTIONS:
"%s"

WRITING REQUIREMENTS:
1. LENGTH: Aim for about %d words. Meet the requested minimum without adding padding; keep close to the target.
2. VOICE: Write for a human narrator speaking to a curious viewer. Be direct, vivid, conversational, and brisk. Vary sentence length. Use concrete details and active verbs.
3. MOMENTUM: Open on the strongest specific, evidence-backed detail. Make clear why it matters, then move the story forward. Each sentence should add a fact, a consequence, or a useful connection.
4. FACTS: Attribute disputed claims naturally and precisely. Keep allegations, opinions, and established facts distinct. Do not inflate the title's promise or invent motives, events, or certainty.
5. EDITING: Cut filler, repeated setup, abstract commentary, stacked caveats, and bureaucratic phrases such as "it is important to note" or "this demonstrates". Do not force a cliffhanger or a moral.
6. FORMAT: Write as straight continuous prose only.
7. NO META-TEXT: Write ONLY the spoken script.
8. NO TIMESTAMPS: Do not include ANY time markers like [0:00], (0:15), [INIZIO], or ranges.
9. NO SPEAKER LABELS: Do NOT write "Narrator:", "Narratore:", "Voice:", "Voce:", or any other label. Start directly with the story.
10. NO STAGE DIRECTIONS: Do not include descriptions of shots, music, or tone in brackets.

SCRIPT:`, targetWords, durationSeconds, durationMinutes, sanitizedTitle, req.Tone, sanitizedSource, targetWords)
	}
	if isStructured {
		// Build per-clip JSON prompt with actual clip IDs
		clipIDsList := "clip_ids: " + strings.Join(req.ClipIDs, ", ")
		if req.ClipIDs == nil {
			clipIDsList = ""
		}
		userContent = fmt.Sprintf(`For each clip below, write a VERY CONCISE %d-character description.

Reference input:
"%s"

Title: %s
Style: %s
%s

You MUST respond ONLY with a raw JSON array — no markdown, no code fences, no explanation.
Use this exact structure:
[
  {"clip_id": "CLIP_ID_HERE", "text": "max %d chars of concise description"}
]

Rules:
- Each "clip_id" must be one of the clip_ids listed above.
- Each "text" value must be at most %d characters.
- Be factual and concise. No intros, no conclusions, no meta-commentary.
- Return ONLY the JSON array, no other text.`,
			maxChars, sanitizedSource, sanitizedTitle, req.Tone, clipIDsList, maxChars, maxChars)
	}

	if req.Prompt != "" && req.Prompt != req.SourceText {
		userContent = prependOverriding(req.Prompt) + userContent
	}

	// Shared-prefix layout (B3, TODO-pipeline-100x-velocita): when the caller
	// carries a SharedPrefix, it replaces the Prompt prepend as the FIRST
	// user-message block (all per-segment calls of one job share it, so
	// Ollama's KV prefix cache stays warm across the fan-out), and the
	// per-segment assignment is appended LAST as the absolute-priority
	// instruction. An empty SharedPrefix keeps the legacy layout untouched.
	if req.SharedPrefix != "" {
		userContent = prependOverriding(req.SharedPrefix) + userContent
		if assignment := strings.TrimSpace(req.SegmentAssignment); assignment != "" {
			userContent += "\n\n" + segmentAssignmentBlock(assignment)
		}
	}

	if req.WebContext != "" {
		userContent = req.WebContext + "\n" + userContent
	}

	userContent = applyGroundingPolicy(req.GroundingPolicy, userContent)

	return []types.Message{
		{Role: "system", Content: BuildSystemPrompt(req.Language, req.Tone)},
		{Role: "user", Content: userContent},
	}
}

// BuildRegenerationChatMessages builds the message list for script regeneration.

// BuildTextPrompt builds the prompt for text generation (no chat messages wrapper).
func BuildTextPrompt(req *types.TextGenerationRequest) string {
	durationSeconds, durationMinutes, targetWords := resolvedNarrationLength(req)

	sanitizedSource := types.SanitizeInput(req.SourceText)
	sanitizedTitle := types.SanitizeInput(req.Title)

	taskBody := fmt.Sprintf(`TASK: Write a spoken narrative documentary scene of about %d words (%d seconds, about %d minutes).

VIDEO TITLE: %s
NARRATIVE STYLE: %s

REFERENCE INPUT / INSTRUCTIONS:
"%s"

WRITING REQUIREMENTS:
1. LENGTH: Aim for about %d words. Meet the requested minimum without adding padding; keep close to the target.
2. VOICE: Write for a human narrator speaking to a curious viewer. Be direct, vivid, conversational, and brisk. Vary sentence length. Use concrete details and active verbs.
3. MOMENTUM: Open on the strongest specific, evidence-backed detail. Make clear why it matters, then move the story forward. Each sentence should add a fact, a consequence, or a useful connection.
4. FACTS: Attribute disputed claims naturally and precisely. Keep allegations, opinions, and established facts distinct. Do not inflate the title's promise or invent motives, events, or certainty.
5. EDITING: Cut filler, repeated setup, abstract commentary, stacked caveats, and bureaucratic phrases such as "it is important to note" or "this demonstrates". Do not force a cliffhanger or a moral.
6. FORMAT: Write as straight continuous prose only.
7. NO META-TEXT: Write ONLY the spoken script.
8. NO TIMESTAMPS: Do not include ANY time markers like [0:00], (0:15), [INIZIO], or ranges.
9. NO SPEAKER LABELS: Do NOT write "Narrator:", "Narratore:", "Voice:", "Voce:", or any other label. Start directly with the story.
10. NO STAGE DIRECTIONS: Do not include descriptions of shots, music, or tone in brackets.

SCRIPT:`,
		targetWords, durationSeconds, durationMinutes, sanitizedTitle, req.Tone,
		sanitizedSource, targetWords,
	)

	// Apply grounding policy to the task body so it sits after the
	// system prompt once that is prepended.
	taskBody = applyGroundingPolicy(req.GroundingPolicy, taskBody)

	if req.Prompt != "" && req.Prompt != req.SourceText {
		taskBody = prependOverriding(req.Prompt) + taskBody
	}

	return BuildSystemPrompt(req.Language, req.Tone) + "\n\n" + taskBody
}

// applyGroundingPolicy prepends policy-specific grounding instructions
// to the user prompt when a policy is set. It controls how the model
// weights source_text against clip evidence.
func applyGroundingPolicy(policy string, content string) string {
	var instruction string
	switch policy {
	case scriptpkg.GroundingPolicyClipsPrimary:
		instruction = "GROUNDING POLICY — CLIPS PRIMARY: The supplied clip evidence is the MAIN source of information. The reference input (source_text) is only supporting context. Anchor the narrative primarily on what is visible or described in the clips. Do not invent scenes, dialogue, or events not supported by the clip evidence."
	case scriptpkg.GroundingPolicySourcePrimary:
		instruction = "GROUNDING POLICY — SOURCE PRIMARY: The reference input (source_text) is the MAIN source of information. The supplied clips are only visual support. Anchor the narrative primarily on the written source text. Clips may illustrate the text but must not contradict it."
	case scriptpkg.GroundingPolicyBalanced:
		instruction = "GROUNDING POLICY — BALANCED: Give equal weight to the reference input (source_text) and the supplied clip evidence. The final narrative must represent both sources fairly and must not ignore either. Reconcile any contradiction in favor of the source_text."
	}
	if instruction == "" {
		return content
	}
	return instruction + "\n\n" + content
}

// prependOverriding builds the overriding instructions block around the
// operator-supplied prompt.
func prependOverriding(rawPrompt string) string {
	promptBlock := types.SanitizeInput(rawPrompt)
	return "## OVERRIDING WRITING INSTRUCTIONS — THESE TAKE ABSOLUTE PRIORITY ##\n" +
		promptBlock +
		"\n\n## END OF OVERRIDING INSTRUCTIONS ##\n\n" +
		"IMPORTANT: The task below is a FORMATTING TEMPLATE only. " +
		"Follow the OVERRIDING INSTRUCTIONS above for CONTENT, STYLE, STRUCTURE, and LENGTH. " +
		"Do NOT write a video script. Write according to the instructions above.\n\n"
}

// segmentAssignmentBlock frames the per-segment assignment of the
// shared-prefix layout. It is the LAST block of the user message, so the
// framing must re-anchor the model: the task template above is boilerplate,
// and THIS assignment is the actual request (priority follows position for
// small models). Pure function so the framing is pinnable without a client.
func segmentAssignmentBlock(assignment string) string {
	return "## CURRENT SEGMENT ASSIGNMENT — THESE INSTRUCTIONS TAKE ABSOLUTE PRIORITY OVER EVERYTHING ABOVE ##\n" +
		assignment +
		"\n\n## END OF CURRENT SEGMENT ASSIGNMENT ##\n\n" +
		"Write ONLY the single segment described by the CURRENT SEGMENT ASSIGNMENT above. " +
		"Ignore any other segment count or multi-paragraph requirement stated in the template."
}
