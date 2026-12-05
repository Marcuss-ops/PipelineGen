package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/adminconsole"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	module "github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	adminconsolesqlite "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/adminconsole"
	"go.uber.org/zap"
)

// registerAdminConsoleAPI wires the schema-driven admin console API.
// It registers entities backed by the existing application services
// without duplicating business logic.
func registerAdminConsoleAPI(registry *module.Registry, log *zap.Logger, cfg *config.Config, root *ComposeRoot) error {
	if root == nil {
		return fmt.Errorf("wire registry: adminconsole-api: composition root is nil")
	}
	assetStore, err := root.MediaAssetStore()
	if err != nil || assetStore == nil {
		// Skip, do not abort boot: the admin console edits media_assets, and the
		// SQLite-backed store it used to fall back to was retired (MEDIA-SSOT
		// P2-9 — it read admin_version from the operational mirror and wrote
		// media rows through the generic detail.Service seam while the canonical
		// committer owned PostgreSQL). With the media SSOT closed the module is
		// not registered, which is the honest degraded outcome; an error here
		// would make a media-disabled deployment unbootable.
		log.Warn("wire registry: adminconsole-api skipped — media asset store unavailable (media PostgreSQL plane not deployed)", zap.Error(err))
		return nil
	}

	auditStore := adminconsolesqlite.NewAuditStore(root.DB.DB)
	versionStore := root.MediaAssetVersionStore()

	reg := adminconsole.NewRegistry()

	reg.Register(adminConsoleAssetsEntity(assetStore, versionStore, auditStore, log))
	for _, entity := range adminConsoleSimpleEntities() {
		reg.Register(entity)
	}

	svc := adminconsole.NewService(reg, auditStore, versionStore)
	desc := adminconsole.Build(svc, log)

	if err := tryRegisterModuleStrict(registry, log, desc, WithRegistrationPoint("register.AdminConsole")); err != nil {
		return fmt.Errorf("wire registry: adminconsole-api module: %w", err)
	}
	return nil
}

func adminConsoleAssetsEntity(assetStore MediaAssetStore, versionStore adminconsole.EntityVersionStore, auditStore adminconsole.AuditLogger, log *zap.Logger) adminconsole.EntityDescriptor {
	return adminconsole.EntityDescriptor{

		Key:          "assets",
		Label:        "Media Assets",
		Readable:     true,
		Editable:     true,
		BulkEditable: true,
		PrimaryKey:   "id",
		ListFields: []adminconsole.FieldDescriptor{
			// Sortable is deliberately absent on every field: the canonical
			// media read projection has no ORDER BY contract, so advertising
			// it would make the handler accept a parameter the store ignores.
			// Filterable mirrors what assetFilterFromOptions can actually map.
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true},
			{Key: "name", Type: adminconsole.FieldString, Label: "Name", Editable: true},
			{Key: "category", Type: adminconsole.FieldString, Label: "Category", Filterable: true, Editable: true},
			{Key: "group", Type: adminconsole.FieldString, Label: "Group", Filterable: true, Editable: true},
			{Key: "review_status", Type: adminconsole.FieldString, Label: "Review Status", Editable: true},
			{Key: "lifecycle_state", Type: adminconsole.FieldString, Label: "Lifecycle", Filterable: true},
		},
		DetailFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID"},
			{Key: "name", Type: adminconsole.FieldString, Label: "Name", Editable: true},
			{Key: "category", Type: adminconsole.FieldString, Label: "Category", Editable: true},
			{Key: "group", Type: adminconsole.FieldString, Label: "Group", Editable: true},
			{Key: "tags", Type: adminconsole.FieldStringArray, Label: "Tags", Editable: true},
			{Key: "search_terms", Type: adminconsole.FieldStringArray, Label: "Search Terms", Editable: true},
			{Key: "search_text", Type: adminconsole.FieldString, Label: "Search Text", Editable: true},
			{Key: "review_status", Type: adminconsole.FieldString, Label: "Review Status", Editable: true},
			{Key: "description", Type: adminconsole.FieldString, Label: "Description", Editable: true},
			{Key: "language", Type: adminconsole.FieldString, Label: "Language", Editable: true},
		},
		EditableFields: []adminconsole.FieldDescriptor{
			{Key: "name", Type: adminconsole.FieldString, Label: "Name", Required: true},
			{Key: "category", Type: adminconsole.FieldString, Label: "Category"},
			{Key: "group", Type: adminconsole.FieldString, Label: "Group"},
			{Key: "tags", Type: adminconsole.FieldStringArray, Label: "Tags"},
			{Key: "search_terms", Type: adminconsole.FieldStringArray, Label: "Search Terms"},
			{Key: "search_text", Type: adminconsole.FieldString, Label: "Search Text"},
			{Key: "review_status", Type: adminconsole.FieldString, Label: "Review Status"},
			{Key: "description", Type: adminconsole.FieldString, Label: "Description"},
			{Key: "language", Type: adminconsole.FieldString, Label: "Language"},
		},
		Actions: []adminconsole.ActionDescriptor{
			{Key: "reindex", Label: "Reindex"},
			{Key: "verify", Label: "Verify"},
			{Key: "reprocess", Label: "Reprocess"},
			{Key: "archive", Label: "Archive"},
		},
		Repository: &adminconsole.Adapter{
			ListFn: func(ctx context.Context, opts adminconsole.ListOptions) (adminconsole.ListResult, error) {
				filter, err := assetFilterFromOptions(opts)
				if err != nil {
					return adminconsole.ListResult{}, err
				}
				assets, err := assetStore.List(ctx, filter)
				if err != nil {
					return adminconsole.ListResult{}, err
				}
				items := make([]map[string]any, 0, len(assets))
				for _, a := range assets {
					items = append(items, structToMap(a))
				}
				return adminconsole.ListResult{Items: items, Total: len(items)}, nil
			},
			GetFn: func(ctx context.Context, id string) (map[string]any, error) {
				details, err := assetStore.Get(ctx, id)
				if err != nil {
					return nil, err
				}
				item := structToMap(details)
				version, _ := assetStore.AdminVersion(ctx, id)
				item["_version"] = version
				return item, nil
			},
		},
		Mutator: &adminconsole.Adapter{
			PatchFn: func(ctx context.Context, id string, changes map[string]any, expectedVersion int) (map[string]any, error) {
				details, err := assetStore.Get(ctx, id)
				if err != nil {
					return nil, err
				}
				if details.Asset == nil {
					return nil, fmt.Errorf("asset not found")
				}

				previousJSON, _, changedFields := snapshotAsset(details.Asset, changes)

				newVersion, ok, err := versionStore.CheckAndIncrementAssetVersion(ctx, id, expectedVersion)
				if err != nil {
					logAudit(ctx, log, auditStore, "assets", id, "patch", previousJSON, "", changedFields, false, err.Error())
					return nil, err
				}
				if !ok {
					msg := fmt.Sprintf("expected_version=%d does not match current admin_version=%d", expectedVersion, newVersion)
					logAudit(ctx, log, auditStore, "assets", id, "patch", previousJSON, "", changedFields, false, msg)
					return nil, &adminconsole.VersionConflictError{CurrentVersion: newVersion}
				}

				applyAssetChanges(details.Asset, changes)
				if err := assetStore.Save(ctx, details); err != nil {
					logAudit(ctx, log, auditStore, "assets", id, "patch", previousJSON, "", changedFields, false, err.Error())
					return nil, err
				}

				_, nextJSON, _ := snapshotAsset(details.Asset, nil)
				logAudit(ctx, log, auditStore, "assets", id, "patch", previousJSON, nextJSON, changedFields, true, "")
				item := structToMap(details)
				item["_version"] = newVersion
				return item, nil
			},
			ActionFn: func(ctx context.Context, id, action string, payload map[string]any) (map[string]any, error) {
				// Placeholder: actions can be wired to the mutations dispatcher.
				_ = id
				_ = action
				_ = payload
				return nil, fmt.Errorf("action %q not yet implemented", action)
			},
		},
	}
}

func adminConsoleSimpleEntities() []adminconsole.EntityDescriptor {
	entities := []adminconsole.EntityDescriptor{}
	// ── clips ────────────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "clips",
		Label:      "Clips",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "asset_id", Type: adminconsole.FieldString, Label: "Asset ID", Filterable: true},
			{Key: "status", Type: adminconsole.FieldString, Label: "Status", Filterable: true, Sortable: true},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── images ─────────────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "images",
		Label:      "Images",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "url", Type: adminconsole.FieldString, Label: "URL", Filterable: true},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── scripts ────────────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "scripts",
		Label:      "Scripts",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "title", Type: adminconsole.FieldString, Label: "Title", Filterable: true, Sortable: true},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── search_queries ─────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "search_queries",
		Label:      "Search Queries",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "query", Type: adminconsole.FieldString, Label: "Query", Filterable: true, Sortable: true},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── jobs ───────────────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "jobs",
		Label:      "Jobs",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "type", Type: adminconsole.FieldString, Label: "Type", Filterable: true},
			{Key: "status", Type: adminconsole.FieldString, Label: "Status", Filterable: true, Sortable: true},
		},
		Actions: []adminconsole.ActionDescriptor{
			{Key: "retry", Label: "Retry"},
			{Key: "cancel", Label: "Cancel"},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── outbox ─────────────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "outbox",
		Label:      "Outbox",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "event_type", Type: adminconsole.FieldString, Label: "Event Type", Filterable: true},
			{Key: "status", Type: adminconsole.FieldString, Label: "Status", Filterable: true, Sortable: true},
		},
		Actions: []adminconsole.ActionDescriptor{
			{Key: "replay", Label: "Replay"},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── stock_batches ──────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "stock_batches",
		Label:      "Stock Batches",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "status", Type: adminconsole.FieldString, Label: "Status", Filterable: true, Sortable: true},
		},
		Repository: &adminconsole.Adapter{},
	})

	// ── stock_artifacts ────────────────────────────────────────────────────
	entities = append(entities, adminconsole.EntityDescriptor{
		Key:        "stock_artifacts",
		Label:      "Stock Artifacts",
		Readable:   true,
		Editable:   false,
		PrimaryKey: "id",
		ListFields: []adminconsole.FieldDescriptor{
			{Key: "id", Type: adminconsole.FieldString, Label: "ID", Filterable: true, Sortable: true},
			{Key: "batch_id", Type: adminconsole.FieldString, Label: "Batch ID", Filterable: true},
		},
		Repository: &adminconsole.Adapter{},
	})
	return entities
}

// snapshotAsset returns a JSON snapshot of the asset before and after
// applying the requested changes. It also returns the set of changed
// fields so the audit log can store a compact diff.
func snapshotAsset(a *asset.Asset, changes map[string]any) (previousJSON, nextJSON string, changedFields map[string]any) {
	previousJSON = assetToJSON(a)
	changedFields = make(map[string]any, len(changes))
	for k, v := range changes {
		changedFields[k] = v
	}
	after := shallowCloneAsset(a)
	applyAssetChanges(after, changes)
	nextJSON = assetToJSON(after)
	return previousJSON, nextJSON, changedFields
}

// assetToJSON serializes an asset to a compact JSON string.
func assetToJSON(a *asset.Asset) string {
	if a == nil {
		return ""
	}
	b, err := json.Marshal(a)
	if err != nil {
		return ""
	}
	return string(b)
}

// shallowCloneAsset returns a shallow copy of the asset, enough for a
// before/after JSON snapshot without mutating the original.
func shallowCloneAsset(a *asset.Asset) *asset.Asset {
	if a == nil {
		return nil
	}
	clone := *a
	return &clone
}

// logAudit writes an audit entry using the provided audit logger.
// If audit is nil the call is a no-op.
//
// A failed audit write cannot fail the request: the mutation has already
// committed, and rejecting it would leave the caller believing nothing
// happened. The error is therefore never discarded — it is logged and counted
// so the incomplete trail is visible.
func logAudit(ctx context.Context, log *zap.Logger, audit adminconsole.AuditLogger, entityType, entityID, action, previousJSON, nextJSON string, changedFields map[string]any, success bool, errMsg string) {
	if audit == nil {
		return
	}
	actor, requestID, idempotencyKey := adminconsole.RequestMetadataFromContext(ctx)
	if err := audit.Log(ctx, adminconsole.AuditEntry{
		ID:             uuid.New().String(),
		EntityType:     entityType,
		EntityID:       entityID,
		Action:         action,
		PreviousJSON:   previousJSON,
		NextJSON:       nextJSON,
		ChangedFields:  changedFields,
		Actor:          actor,
		RequestID:      requestID,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339),
		Success:        success,
		ErrorMessage:   errMsg,
	}); err != nil {
		observability.AdminAuditWriteFailures.WithLabelValues(entityType, action).Inc()
		if log != nil {
			log.Warn("admin audit write failed",
				zap.String("entity_type", entityType),
				zap.String("entity_id", entityID),
				zap.String("action", action),
				zap.Bool("mutation_success", success),
				zap.Error(err))
		}
	}
}

// assetFilterFromOptions translates admin list options into the asset
// domain filter. Currently only limit/offset are propagated.
// assetFilterFromOptions maps the admin-console list contract onto the
// canonical media filter. Only fields the PostgreSQL read projection can
// actually honor are accepted; unsupported filters and every ordering request
// fail closed instead of returning a page that silently ignores them.
func assetFilterFromOptions(opts adminconsole.ListOptions) (asset.Filter, error) {
	filter := asset.Filter{Limit: opts.Limit, Offset: opts.Offset}
	if opts.OrderBy != "" {
		return filter, &adminconsole.ListOptionError{
			Parameter: "order_by",
			Reason:    "the media asset repository does not support ordering",
		}
	}
	for key, value := range opts.Filters {
		switch key {
		case "id":
			filter.IDs = []string{value}
		case "category":
			filter.Category = value
		case "group":
			filter.Group = value
		case "lifecycle_state":
			filter.States = []string{value}
		default:
			return filter, &adminconsole.ListOptionError{
				Parameter: "filter." + key,
				Reason:    "not supported by the media asset repository",
			}
		}
	}
	return filter, nil
}

// applyAssetChanges updates the mutable fields of an asset from a
// change map. It supports the editable fields declared in the entity
// descriptor.
func applyAssetChanges(a *asset.Asset, changes map[string]any) {
	if a == nil || len(changes) == 0 {
		return
	}
	if v, ok := changes["name"].(string); ok {
		a.Name = v
	}
	if v, ok := changes["category"].(string); ok {
		a.Category = v
	}
	if v, ok := changes["group"].(string); ok {
		a.Group = v
	}
	if v, ok := changes["search_text"].(string); ok {
		a.SearchText = v
	}
	if v, ok := changes["review_status"].(string); ok {
		a.ReviewStatus = asset.ReviewStatus(v)
	}
	if raw, ok := changes["tags"]; ok {
		a.ManualTags = toStringSlice(raw)
		a.RebuildTags()
	}
	if raw, ok := changes["search_terms"]; ok {
		a.SearchTerms = toStringSlice(raw)
	}
	if raw, ok := changes["description"]; ok {
		desc, _ := raw.(string)
		a.SetDescription(desc)
	}
	if raw, ok := changes["language"]; ok {
		lang, _ := raw.(string)
		a.SetLanguage(lang)
	}
}

// toStringSlice coerces a value into a []string. It accepts []string,
// []any, or a single string (split by comma).
func toStringSlice(v any) []string {
	if v == nil {
		return nil
	}
	switch vv := v.(type) {
	case []string:
		return vv
	case []any:
		out := make([]string, 0, len(vv))
		for _, item := range vv {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if vv == "" {
			return nil
		}
		parts := []string{}
		for _, p := range strings.Split(vv, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				parts = append(parts, p)
			}
		}
		return parts
	}
	return nil
}

// structToMap converts a struct (or pointer) to a map[string]any using
// JSON round-tripping. It never returns nil; a nil input returns an
// empty map so callers can safely iterate.
func structToMap(v any) map[string]any {
	if v == nil {
		return map[string]any{}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return m
}
