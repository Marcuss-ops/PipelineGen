package script

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/instaeditpublishing"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/veloxsocial"
	"go.uber.org/zap"
)

// finalJobSocialCatalogKnob forces a catalog source. Unset (or "master") reads
// the Master's unified social catalog; "instaedit" is the escape hatch for a
// Master that does not serve GET /api/v1/social/channels yet.
const finalJobSocialCatalogKnob = "VELOX_FINAL_JOB_SOCIAL_CATALOG"

// PublishingCatalog returns the catalog this handoff resolves a payload's
// channel_name with, or nil when name resolution is not configured (payloads
// that name destination ids explicitly keep working).
//
// The Master's unified catalog is the default. A Master-orchestrated render is
// delivered by the Master's own planner, so its catalog is the only view that
// answers "may this run publish to that channel": resolving names against
// InstaEdit instead let a run pick a channel the Master blocks, fail after the
// whole render, and gave the render path and the direct-publish path two
// different answers for the same account. InstaEdit stays available as an
// explicit fallback rather than a silent one — a fallback chosen per request
// would hide exactly the divergence this selector removes.
//
// The Master credentials are the ones the handoff already carries: reading them
// a second time from the environment is how a deployment ends up listing the
// catalog with a token that cannot submit, or the reverse.
func (a *RemoteFinalJobAdapter) PublishingCatalog(log *zap.Logger) (PublishingCatalog, error) {
	switch mode := finalJobSocialCatalogSource(); mode {
	case "", "master":
		if a == nil || a.client == nil || strings.TrimSpace(a.client.BaseURL) == "" || strings.TrimSpace(a.client.Token) == "" {
			return nil, fmt.Errorf("Master social catalog requires the configured final-job handoff client")
		}
		return newMasterSocialCatalog(a.client.BaseURL, a.client.Token, log)
	case "instaedit":
		if log != nil {
			log.Warn("final_job social catalog forced to InstaEdit; channel names are resolved against a view the Master's delivery planner does not own", zap.String("knob", finalJobSocialCatalogKnob))
		}
		client, err := newInstaEditPublishingCatalog(log)
		if err != nil || client == nil {
			return nil, err
		}
		return client, nil
	default:
		return nil, fmt.Errorf("%s must be master or instaedit, got %q", finalJobSocialCatalogKnob, mode)
	}
}

// finalJobSocialCatalogSource is the normalized knob value every catalog
// selector reads, so the handoff and the preflight cannot disagree about which
// catalog is active.
func finalJobSocialCatalogSource() string {
	return strings.ToLower(strings.TrimSpace(knobs.String(finalJobSocialCatalogKnob)))
}

// MasterSocialCatalogFromEnvironment builds the Master catalog from the handoff
// credential in the environment, so POST /api/script/preflight can answer
// "would this channel publish?" with the same catalog and the same token the
// delivery plan uses.
//
// It returns nil — not an error — when this deployment resolves names with
// another catalog: the InstaEdit escape hatch cannot report publishability, and
// a preflight that silently consulted a different view is exactly the
// divergence the Master catalog was adopted to remove.
func MasterSocialCatalogFromEnvironment(log *zap.Logger) (*veloxsocial.Client, error) {
	if source := finalJobSocialCatalogSource(); source != "" && source != "master" {
		return nil, nil
	}
	baseURL, token, err := masterHandoffCredential()
	if err != nil {
		return nil, err
	}
	return newMasterSocialCatalog(baseURL, token, log)
}

// newMasterSocialCatalog is the single constructor of the Master catalog
// reader: the handoff passes its configured client's credential, the preflight
// passes the same credential read from the environment.
func newMasterSocialCatalog(baseURL, token string, log *zap.Logger) (*veloxsocial.Client, error) {
	client, err := veloxsocial.NewClient(baseURL, token)
	if err != nil {
		return nil, fmt.Errorf("final_job social catalog: %w", err)
	}
	if log != nil {
		log.Info("final_job social catalog wired to the Master", zap.String("master_url", baseURL))
	}
	return client, nil
}

// newInstaEditPublishingCatalog builds the legacy workspace-scoped InstaEdit
// catalog reader, or nil when the publishing credentials are not configured.
func newInstaEditPublishingCatalog(log *zap.Logger) (*instaeditpublishing.Client, error) {
	cfg, err := instaeditpublishing.LoadConfig()
	if err != nil {
		if log != nil {
			log.Info("final_job publishing catalog unavailable: InstaEdit publishing credentials are not configured; payloads must name destination ids explicitly", zap.Error(err))
		}
		return nil, nil
	}
	client, err := instaeditpublishing.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("final_job publishing catalog: %w", err)
	}
	return client, nil
}
