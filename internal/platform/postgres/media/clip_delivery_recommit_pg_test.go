package media_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

const recommitDeliveryPayload = `{"schema_version":"youtube.clip.drive_delivery.v1","clip_id":"yt_vLRjqTIiMjc_39_90_v1","folder_id":"folder-a","filename":"clip.mp4"}`

func TestClipDeliveryRecommitPreservesDeliveredDriveIdentityPG(t *testing.T) {
	committer := newClipIdentityCommitter(t)
	ctx := context.Background()

	cmd := clipIdentityCommand()
	cmd.DriveDeliveryJSON = recommitDeliveryPayload
	require.NoError(t, committer.CommitClipTextAndIndexEvent(ctx, cmd))

	driveLink := "https://drive.example/file/drive-preserved/view"
	require.NoError(t, committer.ReconcileDriveLocations(ctx, []persistence.DriveLocationPatch{{
		AssetID:       identityAssetID,
		DriveFileID:   "drive-preserved",
		DriveLink:     driveLink,
		DownloadURL:   "https://drive.example/download/drive-preserved",
		ContentSHA256: strings.Repeat("ab", 32),
		FileSizeBytes: 123456,
		MimeType:      "video/mp4",
	}}))
	patch := `{"delivery_status":"completed","drive_file_id":"drive-preserved","drive_link":"` + driveLink + `"}`
	require.NoError(t, committer.PatchMetadataJSON(ctx, identityAssetID, patch, ""))

	db := committer.DB()
	_, err := db.Exec(`UPDATE outbox_events SET status='completed' WHERE event_type=$1 AND aggregate_id=$2`,
		pgmedia.EventClipDriveDeliveryRequested, identityAssetID)
	require.NoError(t, err)

	// Same bytes + same destination + already-delivered outbox row: the
	// re-commit must not erase the Drive projection nor insert a new event.
	second := clipIdentityCommand()
	second.DriveDeliveryJSON = recommitDeliveryPayload
	require.NoError(t, committer.CommitClipTextAndIndexEvent(ctx, second))

	var driveFileID, deliveryStatus string
	require.NoError(t, db.QueryRow(`
		SELECT COALESCE(drive_file_id, ''), COALESCE(metadata_json::jsonb->>'delivery_status', '')
		FROM media_assets WHERE id = $1
	`, identityAssetID).Scan(&driveFileID, &deliveryStatus))
	require.Equal(t, "drive-preserved", driveFileID)
	require.Equal(t, "completed", deliveryStatus)

	var driveLocationID, driveLocationSHA string
	require.NoError(t, db.QueryRow(`
		SELECT COALESCE(external_id, ''), COALESCE(content_sha256, '')
		FROM asset_locations WHERE asset_id = $1 AND location_kind = 'drive'
	`, identityAssetID).Scan(&driveLocationID, &driveLocationSHA))
	require.Equal(t, "drive-preserved", driveLocationID)
	require.Equal(t, strings.Repeat("ab", 32), driveLocationSHA)

	var deliveryEvents int
	require.NoError(t, db.QueryRow(`
		SELECT COUNT(*) FROM outbox_events
		WHERE event_type = $1 AND aggregate_id = $2
	`, pgmedia.EventClipDriveDeliveryRequested, identityAssetID).Scan(&deliveryEvents))
	require.Equal(t, 1, deliveryEvents, "preserved delivery must reuse the canonical completed event")
}

func TestClipDeliveryRecommitRekeysCompletedRowWhenDeliveryMissingPG(t *testing.T) {
	committer := newClipIdentityCommitter(t)
	ctx := context.Background()

	cmd := clipIdentityCommand()
	cmd.DriveDeliveryJSON = recommitDeliveryPayload
	require.NoError(t, committer.CommitClipTextAndIndexEvent(ctx, cmd))

	db := committer.DB()
	_, err := db.Exec(`UPDATE outbox_events SET status='completed' WHERE event_type=$1 AND aggregate_id=$2`,
		pgmedia.EventClipDriveDeliveryRequested, identityAssetID)
	require.NoError(t, err)

	// Legacy bad state: the canonical event is completed but the asset row has
	// no Drive identity. The re-commit must issue a fresh redelivery event
	// instead of being suppressed by the completed row.
	second := clipIdentityCommand()
	second.DriveDeliveryJSON = recommitDeliveryPayload
	require.NoError(t, committer.CommitClipTextAndIndexEvent(ctx, second))

	var total, redelivery int
	require.NoError(t, db.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE TRUE),
		       COUNT(*) FILTER (WHERE event_key LIKE '%:redeliver:%')
		FROM outbox_events
		WHERE event_type = $1 AND aggregate_id = $2
	`, pgmedia.EventClipDriveDeliveryRequested, identityAssetID).Scan(&total, &redelivery))
	require.Equal(t, 2, total)
	require.Equal(t, 1, redelivery)
}
