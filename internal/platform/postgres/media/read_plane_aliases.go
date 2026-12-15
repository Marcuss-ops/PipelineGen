package media

import (
	"database/sql"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media/search"
	"go.uber.org/zap"
)

// Read-plane aliases: the operator audit readers, the operator inventory
// queries and the timestamp SQL expressions live in the read-only subpackage
// media/search. The parent package re-exports them so existing callers
// (cmd/admin audits, wiring preflight, tests) keep the same API and the
// canonical writer stays the only writer in the root package.

type ClipAuditRow = search.ClipAuditRow
type ClipDriveAuditReader = search.ClipDriveAuditReader
type MediaDriveRef = search.MediaDriveRef
type MediaLocalPathRef = search.MediaLocalPathRef
type MediaReferenceAuditReader = search.MediaReferenceAuditReader
type StructuredAssetIdentityRow = search.StructuredAssetIdentityRow
type StructuredAssetIdentityReader = search.StructuredAssetIdentityReader
type OperatorInventoryReader = search.OperatorInventoryReader

func NewClipDriveAuditReader(db *sql.DB) *search.ClipDriveAuditReader {
	return search.NewClipDriveAuditReader(db)
}

func NewMediaReferenceAuditReader(db *sql.DB) *search.MediaReferenceAuditReader {
	return search.NewMediaReferenceAuditReader(db)
}

func NewStructuredAssetIdentityReader(db *sql.DB) *search.StructuredAssetIdentityReader {
	return search.NewStructuredAssetIdentityReader(db)
}

func NewOperatorInventoryReader(db *sql.DB, log *zap.Logger) *search.OperatorInventoryReader {
	return search.NewOperatorInventoryReader(db, log)
}

func TimestampExpr(column string) string { return search.TimestampExpr(column) }

func tsCastExpr(column string) string { return search.TSCastExpr(column) }
