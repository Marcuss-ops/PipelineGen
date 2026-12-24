package scriptgeneration

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// validateBuilderPublishingIntent rejects a social publishing selection this
// run could never honour. The rules are the delivery contract's, not a style
// preference:
//
//   - targets without final_job describe a composite no one renders;
//   - a target needs EITHER the provider's opaque id OR enough of the human
//     selection (workspace, channel) to resolve one;
//   - only platforms the publishing catalog actually serves are accepted;
//   - the same destination twice would publish the file twice;
//   - metadata beyond the provider's limits is rejected before the render.
func validateBuilderPublishingIntent(env *scriptpkg.GenerationEnvelopeV2, item scriptpkg.GenerationItemV2) error {
	if env == nil || len(env.PublishingTargets) == 0 {
		if env != nil && env.PublicationMetadata != nil {
			return fmt.Errorf("scriptgeneration: publication_metadata requires at least one publishing_target")
		}
		return nil
	}
	if !env.FinalJob {
		return fmt.Errorf("scriptgeneration: publishing_targets requires final_job=true, because the Master owns the composite that would be published")
	}
	seen := make(map[string]int, len(env.PublishingTargets))
	for index, target := range env.PublishingTargets {
		platform := strings.ToLower(strings.TrimSpace(target.Platform))
		destinationID := strings.TrimSpace(target.DestinationID)
		channelName := strings.TrimSpace(target.ChannelName)
		if destinationID == "" {
			if channelName == "" || target.WorkspaceID <= 0 {
				return fmt.Errorf("scriptgeneration: publishing_targets[%d] needs destination_id, or workspace_id with channel_name", index)
			}
			if platform == "" {
				platform = "youtube"
			}
		}
		if platform != "" && platform != "youtube" {
			return fmt.Errorf("scriptgeneration: publishing_targets[%d] platform %q is not served by the publishing catalog (supported: youtube)", index, target.Platform)
		}
		key := "dst:" + strings.ToLower(destinationID)
		if destinationID == "" {
			key = fmt.Sprintf("sel:%d:%s:%s", target.WorkspaceID, platform, strings.ToLower(channelName))
		}
		if first, duplicate := seen[key]; duplicate {
			return fmt.Errorf("scriptgeneration: publishing_targets[%d] duplicates publishing_targets[%d]; one destination is delivered once", index, first)
		}
		seen[key] = index
	}
	return validateBuilderPublicationMetadata(env.PublicationMetadata, item)
}

// validateBuilderPublicationMetadata applies the provider's publication limits.
// An omitted title is allowed only when the run itself carries one, because
// YouTube rejects a titleless upload after the whole render has completed.
func validateBuilderPublicationMetadata(metadata *scriptpkg.PublicationMetadata, item scriptpkg.GenerationItemV2) error {
	if metadata == nil {
		if strings.TrimSpace(item.Title) == "" {
			return fmt.Errorf("scriptgeneration: publishing_targets require publication_metadata.title when the run has no title")
		}
		return nil
	}
	title := strings.TrimSpace(metadata.Title)
	if title == "" && strings.TrimSpace(item.Title) == "" {
		return fmt.Errorf("scriptgeneration: publication_metadata.title is required when the run has no title")
	}
	if len([]rune(title)) > 100 {
		return fmt.Errorf("scriptgeneration: publication_metadata.title must be at most 100 characters")
	}
	if len([]rune(metadata.Description)) > 5000 {
		return fmt.Errorf("scriptgeneration: publication_metadata.description must be at most 5000 characters")
	}
	switch strings.ToLower(strings.TrimSpace(metadata.PrivacyStatus)) {
	case "", "private", "unlisted", "public":
	default:
		return fmt.Errorf("scriptgeneration: publication_metadata.privacy_status must be one of private, unlisted, public")
	}
	tagChars := 0
	for _, tag := range metadata.Tags {
		tagChars += len([]rune(strings.TrimSpace(tag)))
	}
	if tagChars > 500 {
		return fmt.Errorf("scriptgeneration: publication_metadata.tags must contain at most 500 characters in total")
	}
	return nil
}
