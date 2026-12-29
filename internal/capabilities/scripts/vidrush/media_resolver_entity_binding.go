// Package adapters — media_resolver_entity_binding.go: the entity-image
// projection half of the media resolver image stage.
//
// It answers one question: given a scene's certified PrimaryEntities and the
// materialized segment candidates, which provider candidate (if any) may be
// bound as that entity's card image? Generic scene candidates are never
// promoted to an entity image, and only internet-images candidates may bind.
//
// Extracted 2026-09-12 from media_resolver_image_stage.go to keep both halves
// under max_lines_per_file_strict=600 (godlike/08 forward-prevention cap).
package vidrush

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters/imagegate"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/entitytype"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// isPersonOrgOrPlace is the query-building subset of the imageable kinds:
// people, organisations and places. The spellings come from
// kernel/entitytype, so GPE, LOC, CITY and LOCATION all agree.
func isPersonOrgOrPlace(raw string) bool {
	switch entitytype.Fold(raw) {
	case entitytype.Person, entitytype.Org, entitytype.Place:
		return true
	}
	return false
}

// projectEntityImageBindings attaches only provider candidates that are
// explicitly relevant to the primary entity. Generic scene candidates are
// never promoted to an entity image, preventing unrelated images from being
// presented as a person/org/place match.
func projectEntityImageBindings(spec scriptpkg.SpecSceneOutput, segments []scriptpkg.VidRushSegmentResult, policy mediadomain.EntityImagePolicy) scriptpkg.SpecSceneOutput {
	return projectEntityImageBindingsForRun(spec, segments, policy, "")
}

func projectEntityImageBindingsForRun(spec scriptpkg.SpecSceneOutput, segments []scriptpkg.VidRushSegmentResult, policy mediadomain.EntityImagePolicy, runSeed string) scriptpkg.SpecSceneOutput {
	if !policy.Enabled || len(spec.Scenes) == 0 {
		return spec
	}
	out := cloneSpecSceneOutput(spec)
	// The default imageable set IS the kernel taxonomy registry
	// (script.AnnotationEntityKinds): PERSON/ORG/GPE entity cards plus the
	// PRODUCT/LOGO media kinds. An explicit policy replaces the set.
	allowed := make(map[string]bool, 5)
	for _, kind := range scriptpkg.AnnotationEntityKinds() {
		allowed[kind] = true
	}
	if len(policy.EntityTypes) > 0 {
		allowed = make(map[string]bool, len(policy.EntityTypes))
		for _, raw := range policy.EntityTypes {
			allowed[normalizeAnnotationType(raw)] = true
		}
	}
	// Pre-index segments by SegmentID and SceneID (first occurrence wins, so
	// the min-index semantics of the old linear scan are preserved). The
	// per-scene lookup then becomes O(1) instead of a full O(segments) scan
	// for every scene.
	bySegmentID := make(map[string]int, len(segments))
	bySceneID := make(map[string]int, len(segments))
	for i := range segments {
		if segments[i].SegmentID != "" {
			if _, ok := bySegmentID[segments[i].SegmentID]; !ok {
				bySegmentID[segments[i].SegmentID] = i
			}
		}
		if segments[i].SceneID != "" {
			if _, ok := bySceneID[segments[i].SceneID]; !ok {
				bySceneID[segments[i].SceneID] = i
			}
		}
	}
	imageLimit := policy.MaxImageOverlays
	if imageLimit <= 0 {
		imageLimit = capabilityoverlay.MaxEntityImageOverlaysPerRun
	}
	resolvedEntityAssets := make(map[string]struct{}, imageLimit)
	// usedCandidates is the run-scoped distribution ledger. The entity image
	// library is SHARED across runs on purpose (published once per entity,
	// reused for cost). Within one run each occurrence still PREFERS an unused
	// variant, but a person with only one verified portrait must be able to
	// reuse it in every scene: per_scene controls overlay placement, not the
	// obligation to find N distinct photos of one face.
	usedCandidates := make(map[string]struct{})
	// The discovery pool is run-scoped: a verified portrait discovered for
	// scene 1 must remain available to scene 12 even when that later segment
	// did not receive its own provider hit. The pool only widens the candidate
	// set; findEntityImageCandidateFrom still filters by canonical identity and
	// the usedCandidates ledger still spreads variants across scenes.
	runPool := runScopedEntityImageCandidates(segments)
	personNames := scriptWidePersonNames(spec, segments)
	for i := range out.Scenes {
		if out.Scenes[i].Annotations == nil {
			continue
		}
		seg := findSegmentForScene(out.Scenes[i], segments, bySegmentID, bySceneID)
		bindEntity := func(entity *scriptpkg.AnnotatedEntity) {
			if !allowed[normalizeAnnotationType(entity.Type)] {
				return
			}
			// A content-addressed binding written by the semantic production
			// plan is a fallback the media stage must not erase when it has no
			// candidate of its own: the hit was verified, it simply was not
			// discovered by this segment's fan-out.
			previousImage := entity.Image
			entity.Image = &scriptpkg.EntityImageBinding{Status: "not_found"}
			if seg == nil {
				entity.Image = missingEntityImageBinding(previousImage, "SEGMENT_MISSING")
				return
			}
			surface := strings.TrimSpace(entity.CanonicalName)
			if surface == "" {
				surface = strings.TrimSpace(entity.Text)
			}
			// Check the linked identity before the script-wide PERSON alias
			// upgrade: canonicalizeScriptPersonAlias must not turn a linked
			// work ("Domenica In") into a local person just because NER called
			// the surface PERSON.
			if kind := canonicalImageEntityKindForSurface(*seg, surface, entity.CanonicalEntityID, entity.EditorialType, entity.EditorialDecision); kind != "" && kind != "PERSON" && kind != "WD" {
				entity.Image = missingEntityImageBinding(previousImage, "IDENTITY_TYPE_MISMATCH", entityImageSearchQuery(*entity, *seg, personNames...))
				return
			}
			canonicalizeScriptPersonAlias(entity, personNames)
			variantSeed := strings.TrimSpace(runSeed) + "|" + strings.TrimSpace(out.Scenes[i].ID) + "|" + entityImageIdentity(*entity)
			// Prefer this segment's own candidates so a scene keeps the image it
			// actually discovered. The run-scoped pool is a fallback for later
			// scenes whose provider pass returned nothing, not a replacement for
			// per-scene selection.
			candidate, ok := findEntityImageCandidateFrom(*entity, *seg, variantSeed, usedCandidates)
			poolSegment := *seg
			if !ok && len(runPool) > 0 {
				poolSegment.Assets.Candidates = AppendProviderCandidatesUnique(poolSegment.Assets.Candidates, runPool)
				candidate, ok = findEntityImageCandidateFrom(*entity, poolSegment, variantSeed, usedCandidates)
			}
			if !ok {
				// Semantic catalog binding runs before this media projection and
				// may already have distributed distinct, verified catalog variants
				// across scene occurrences. When the media pool cannot supply an
				// unused candidate for this scene, keep that assignment instead of
				// falling through to the first shared portrait again.
				if previous := preservedPlanImageBinding(previousImage); previous != nil && previous.Status != "not_found" {
					previousSHA := asset.ResolveContentAddress(previous.SHA256)
					previousKey := ""
					if previousSHA != "" {
						previousKey = "sha256:" + previousSHA
					}
					_, alreadyUsed := usedCandidates[previousKey]
					if previousKey != "" && !alreadyUsed {
						if _, alreadyAdmitted := resolvedEntityAssets[previousKey]; !alreadyAdmitted && len(resolvedEntityAssets) >= imageLimit {
							entity.Image = missingEntityImageBinding(previousImage, "BUDGET_EXHAUSTED", previous.Query, previous.AssetID, previous.SelectionReason)
							return
						}
						usedCandidates[previousKey] = struct{}{}
						resolvedEntityAssets[previousKey] = struct{}{}
						entity.Image = previous
						return
					}
				}
				// The unused-variant pass is a preference, not a requirement.
				// Reusing one verified portrait across scenes is correct when the
				// entity pool has a single usable image.
				if len(runPool) > 0 {
					candidate, ok = findEntityImageCandidateFrom(*entity, poolSegment, variantSeed)
				}
				if !ok {
					candidate, ok = findEntityImageCandidateFrom(*entity, *seg, variantSeed)
				}
			}
			if ok {
				candidate = withStableImageAssetID(candidate)
				assetKey := entityImageDiversityKey(candidate)
				if assetKey == "" {
					assetKey = strings.TrimSpace(candidate.AssetID)
				}
				if assetKey != "" {
					usedCandidates[assetKey] = struct{}{}
					if _, alreadyBound := resolvedEntityAssets[assetKey]; !alreadyBound {
						if len(resolvedEntityAssets) >= imageLimit {
							// Keep the entity in the semantic result, but do not bind
							// another distinct asset once the run-level render budget is
							// full. Reusing an already-admitted asset stays free: the budget
							// counts unique images, not scene occurrences.
							entity.Image = missingEntityImageBinding(previousImage, "BUDGET_EXHAUSTED", candidate.Query, candidate.AssetID, candidate.SelectionReason)
							return
						}
						resolvedEntityAssets[assetKey] = struct{}{}
					}
				}
				entity.Image = &scriptpkg.EntityImageBinding{
					Status: "resolved", AssetID: candidate.AssetID,
					Query: candidate.Query, CandidateID: firstNonEmptyImageValue(candidate.AssetID, vidRushCandidateIdentity(candidate)),
					SelectionReason: candidate.SelectionReason,
					DriveLink:       candidate.DriveLink, DriveFileID: entityImageDriveFileID(candidate), Source: candidate.Provider,
					LocalPath:  candidate.LocalPath,
					MediaType:  candidate.MIMEType,
					License:    candidate.RightsBasis,
					PreviewURL: entityImagePreviewURL(candidate),
					// The verified content address is what lets the binding be
					// promoted into the content-addressed EntityMediaIndex for
					// the entity card asset (bindings without it stay plain
					// references).
					//
					// MEDIA-IDENTITY (Sept 2026): the candidate field is named
					// ContentSHA256 for historical reasons, so it is RESOLVED through
					// the canonical rule rather than forwarded verbatim — only a 64-hex
					// SHA-256 is a content address, and a legacy MD5 becomes "" so the
					// binding stays a plain reference instead of claiming an identity
					// it cannot prove.
					SHA256: asset.ResolveContentAddress(candidate.ContentSHA256),
				}
			} else {
				entity.Image = missingEntityImageBinding(previousImage, entityImageFailureReason(*entity, *seg), entityImageSearchQuery(*entity, *seg, personNames...))
			}
		}
		for entityIndex := range out.Scenes[i].Annotations.PrimaryEntities {
			bindEntity(&out.Scenes[i].Annotations.PrimaryEntities[entityIndex])
		}
		for entityIndex := range out.Scenes[i].Annotations.SecondaryEntities {
			bindEntity(&out.Scenes[i].Annotations.SecondaryEntities[entityIndex])
		}
	}
	return out
}

// entityImageDriveFileID resolves the canonical Drive file id from the
// candidate's public link. The finalizer stores only DriveLink on a
// SegmentAssetCandidate, but the plan/audit contract requires the id to prove
// that an uploaded entity image is drive-addressable; deriving it here keeps
// the projection lossless without widening the candidate schema.
func runScopedEntityImageCandidates(segments []scriptpkg.VidRushSegmentResult) []scriptpkg.SegmentAssetCandidate {
	seen := make(map[string]struct{})
	var out []scriptpkg.SegmentAssetCandidate
	for _, segment := range segments {
		for _, candidate := range append(append([]scriptpkg.SegmentAssetCandidate(nil), segment.Assets.Candidates...), segment.Assets.SecondaryImages...) {
			if !scriptpkg.IsInternetImageSourceProvider(candidate.Provider) {
				continue
			}
			key := vidRushCandidateIdentity(candidate)
			if key == "" {
				key = strings.TrimSpace(candidate.AssetID)
			}
			if key == "" {
				continue
			}
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, candidate)
		}
	}
	return out
}

func entityImageDriveFileID(candidate scriptpkg.SegmentAssetCandidate) string {
	return driveFileIDFromLink(candidate.DriveLink)
}

// entityImageDiversityKey identifies image bytes, not provider/catalog rows.
// Separate candidate IDs can refer to the same portrait; counting those as
// unused variants caused visually identical photos to repeat across a run.
func entityImageDiversityKey(candidate scriptpkg.SegmentAssetCandidate) string {
	if sha := asset.ResolveContentAddress(candidate.ContentSHA256); sha != "" {
		return "sha256:" + sha
	}
	return vidRushCandidateIdentity(candidate)
}

// driveFileIDFromLink derives the stable Drive file id from a link. Empty or
// non-Drive links yield "", so a caller never stores a guessed id.
func driveFileIDFromLink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	id, err := urlutil.FileIDFromDriveLink(link)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(id)
}

// preservedPlanImageBinding keeps a verified binding that the planner wrote
// when the media stage has nothing to replace it with. Only a bound, hashed
// image qualifies: an unhashed reference cannot become a card asset, and a
// media-stage "resolved" binding follows its own re-projection rules.
func preservedPlanImageBinding(binding *scriptpkg.EntityImageBinding) *scriptpkg.EntityImageBinding {
	if binding != nil && strings.EqualFold(strings.TrimSpace(binding.Status), "bound") && strings.TrimSpace(binding.SHA256) != "" {
		return binding
	}
	return &scriptpkg.EntityImageBinding{Status: "not_found"}
}

func missingEntityImageBinding(previous *scriptpkg.EntityImageBinding, reason string, provenance ...string) *scriptpkg.EntityImageBinding {
	if preserved := preservedPlanImageBinding(previous); preserved != nil && preserved.Status != "not_found" {
		return preserved
	}
	binding := &scriptpkg.EntityImageBinding{Status: "not_found", FailureReason: reason}
	if len(provenance) > 0 {
		binding.Query = provenance[0]
	}
	if len(provenance) > 1 {
		binding.CandidateID = provenance[1]
	}
	if len(provenance) > 2 {
		binding.SelectionReason = provenance[2]
	}
	return binding
}

func entityImageSearchQuery(entity scriptpkg.AnnotatedEntity, seg scriptpkg.VidRushSegmentResult, scriptWideNames ...string) string {
	surface := strings.TrimSpace(entity.CanonicalName)
	if surface == "" {
		surface = strings.TrimSpace(entity.Text)
	}
	// A canonical non-person identity is not a portrait, regardless of the
	// NER type. The fan-out uses the same rule; this guard keeps provenance
	// and failure reasons from reintroducing a portrait query for a work.
	if kind := canonicalImageEntityKindForSurface(seg, surface, entity.CanonicalEntityID, entity.EditorialType, entity.EditorialDecision); kind != "" && kind != "PERSON" {
		return ""
	}
	want := normalizeEntityMatch(entity.CanonicalName)
	if want == "" {
		want = normalizeEntityMatch(entity.Text)
	}
	for query, canonicalID := range seg.Insights.ImageEntityCanonicalIDs {
		if normalizeEntityMatch(query) == want && canonicalID != "" &&
			(len(strings.Fields(query)) > 1 || strings.HasPrefix(strings.ToLower(strings.TrimSpace(canonicalID)), "wd:")) {
			return strings.TrimSpace(query)
		}
	}
	query := strings.TrimSpace(entity.CanonicalName)
	if query == "" {
		query = strings.TrimSpace(entity.Text)
	}
	// A single-token PERSON without a linked canonical identity is ambiguous:
	// "Natalia" alone matches Natalia Oreiro as easily as Natalia Augias. Use
	// a full PERSON name from the same segment that contains the token when one
	// exists; otherwise refuse to issue an unqualified image query. Returning
	// empty makes the caller record NO_QUERY instead of binding an omonym.
	if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") || len(strings.Fields(query)) != 1 {
		return query
	}
	canonicalID := strings.ToLower(strings.TrimSpace(entity.CanonicalEntityID))
	if strings.HasPrefix(canonicalID, "wd:") {
		return query
	}
	token := normalizeEntityMatch(query)
	var fullNames []string
	seenNames := make(map[string]struct{})
	addName := func(value string) {
		value = strings.TrimSpace(value)
		if len(strings.Fields(value)) < 2 || !entityQueryContainsToken(value, token) {
			return
		}
		key := normalizeEntityMatch(value)
		if _, ok := seenNames[key]; ok {
			return
		}
		seenNames[key] = struct{}{}
		fullNames = append(fullNames, value)
	}
	for _, other := range seg.Insights.Entities {
		if !strings.EqualFold(strings.TrimSpace(other.Type), "PERSON") {
			continue
		}
		addName(other.Value)
	}
	for candidateQuery := range seg.Insights.ImageEntityCanonicalIDs {
		addName(candidateQuery)
	}
	for _, name := range scriptWideNames {
		addName(name)
	}
	if len(fullNames) != 1 {
		return ""
	}
	return fullNames[0]
}

func scriptWidePersonNames(spec scriptpkg.SpecSceneOutput, segments []scriptpkg.VidRushSegmentResult) []string {
	seen := make(map[string]struct{})
	var names []string
	add := func(value, kind, canonicalID string) {
		value = strings.TrimSpace(value)
		if !strings.EqualFold(strings.TrimSpace(kind), "PERSON") || len(strings.Fields(value)) < 2 {
			return
		}
		// A locally derived "person:<slug>" is not evidence that a NER
		// surface is a person; AnnotationCanonicalEntityID can mint that
		// shape from type + text alone. Alias hydration must start from an
		// explicit linked identity carried by the scene or semantic extractor.
		linkedKind := canonicalImageEntityKindFromID(canonicalID)
		if linkedKind != "PERSON" && linkedKind != "WD" {
			return
		}
		key := normalizeEntityMatch(value)
		if key == "" {
			return
		}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		names = append(names, value)
	}
	for _, scene := range spec.Scenes {
		if scene.Annotations == nil {
			continue
		}
		for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), scene.Annotations.PrimaryEntities...), scene.Annotations.SecondaryEntities...) {
			name := entity.CanonicalName
			if strings.TrimSpace(name) == "" {
				name = entity.Text
			}
			add(name, entity.Type, entity.CanonicalEntityID)
		}
	}
	for _, segment := range segments {
		for _, entity := range segment.Insights.Entities {
			add(entity.Value, entity.Type, entity.CanonicalID)
		}
	}
	return names
}

// hydrateScriptWidePersonAliases restores a full PERSON identity discovered
// elsewhere in the script before per-scene image discovery and cataloging.
// Scene-local semantic extraction can emit a local:... id for a short alias
// even though the script-wide plan already resolved that alias to one full
// name. Only a unique full-name match is propagated.
func hydrateScriptWidePersonAliases(spec scriptpkg.SpecSceneOutput, segment *scriptpkg.VidRushSegmentResult) {
	if segment == nil {
		return
	}
	names := scriptWidePersonNames(spec, nil)
	if segment.Insights.ImageEntityCanonicalIDs == nil {
		segment.Insights.ImageEntityCanonicalIDs = make(map[string]string)
	}
	if segment.Insights.ImageEntityCanonicalNames == nil {
		segment.Insights.ImageEntityCanonicalNames = make(map[string]string)
	}
	for index := range segment.Insights.Entities {
		entity := &segment.Insights.Entities[index]
		if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
			continue
		}
		if status := strings.TrimSpace(entity.LinkStatus); status != "" && !strings.EqualFold(status, "linked") {
			continue
		}
		alias := strings.TrimSpace(entity.Value)
		matches := exactScriptPersonNameMatches(alias, names)
		if len(matches) == 0 && len(strings.Fields(alias)) == 1 {
			// A bare first name or surname is an alias only when it identifies
			// exactly one full script-wide PERSON ("Romina" -> "Romina Power").
			token := normalizeEntityMatch(alias)
			for _, full := range names {
				if entityQueryContainsToken(full, token) {
					matches = append(matches, full)
				}
			}
		}
		if len(matches) != 1 {
			continue
		}
		identity, err := entitycatalog.CanonicalizePersonName(matches[0])
		if err != nil {
			continue
		}
		segment.Insights.ImageEntityCanonicalIDs[alias] = identity.CanonicalEntityID
		segment.Insights.ImageEntityCanonicalNames[alias] = matches[0]
		segment.Insights.ImageEntityCanonicalIDs[matches[0]] = identity.CanonicalEntityID
		segment.Insights.ImageEntityCanonicalNames[matches[0]] = matches[0]
		entity.Value = matches[0]
		entity.CanonicalID = identity.CanonicalEntityID
		entity.SearchIntents = []string{matches[0]}
		present := false
		for _, candidate := range segment.Insights.Entities {
			if strings.EqualFold(strings.TrimSpace(candidate.Type), "PERSON") && normalizeEntityMatch(candidate.Value) == normalizeEntityMatch(matches[0]) {
				present = true
				break
			}
		}
		if !present {
			segment.Insights.Entities = append(segment.Insights.Entities, scriptpkg.ExtractedEntity{
				Value: matches[0], Type: "PERSON", CanonicalID: identity.CanonicalEntityID, LinkStatus: "linked",
				SearchIntents: []string{matches[0]},
			})
		}
	}
}

func canonicalizeScriptPersonAlias(entity *scriptpkg.AnnotatedEntity, names []string) {
	if entity == nil || !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
		return
	}
	if status := strings.TrimSpace(entity.LinkStatus); status != "" && !strings.EqualFold(status, "linked") {
		return
	}
	name := strings.TrimSpace(entity.CanonicalName)
	if name == "" {
		name = strings.TrimSpace(entity.Text)
	}
	matches := exactScriptPersonNameMatches(name, names)
	if len(matches) == 0 && len(strings.Fields(name)) == 1 {
		token := normalizeEntityMatch(name)
		for _, full := range names {
			if entityQueryContainsToken(full, token) {
				matches = append(matches, full)
			}
		}
	}
	if len(matches) != 1 {
		return
	}
	identity, err := entitycatalog.CanonicalizePersonName(matches[0])
	if err != nil {
		return
	}
	entity.CanonicalName = matches[0]
	entity.CanonicalEntityID = identity.CanonicalEntityID
}

// exactScriptPersonNameMatches resolves a full surface against the script-wide
// PERSON names. Multi-token names ("Al Bano", "Romina Power") need this exact
// path: the old single-token guard silently left every one of them on a
// scene-local id. A bare token never matches here, because it would collide
// with unrelated people who share a first name or surname.
func exactScriptPersonNameMatches(name string, names []string) []string {
	key := normalizeEntityMatch(strings.Join(strings.Fields(name), " "))
	if key == "" {
		return nil
	}
	var matches []string
	for _, full := range names {
		if normalizeEntityMatch(strings.Join(strings.Fields(full), " ")) == key {
			matches = append(matches, full)
		}
	}
	return matches
}

// entityQueryContainsToken compares whole normalized tokens, so "Natalia"
// matches "Natalia Augias" but never "Natalia Oreiro"'s "Oreiro" or a substring.
func entityQueryContainsToken(value, token string) bool {
	if token == "" {
		return false
	}
	for _, field := range strings.Fields(normalizeEntityMatch(value)) {
		if field == token {
			return true
		}
	}
	return false
}

// entityImageFailureReason distinguishes why an entity image could not bind.
// NO_QUERY, PROVIDER_EMPTY, IDENTITY_MISMATCH, UNVERIFIED and NOT_MATERIALIZED
// are different operational problems; collapsing them into SEARCH_EMPTY made
// a provider outage look like a missing plan query.
func entityImageFailureReason(entity scriptpkg.AnnotatedEntity, seg scriptpkg.VidRushSegmentResult) string {
	want := normalizeEntityMatch(entity.CanonicalName)
	if want == "" {
		want = normalizeEntityMatch(entity.Text)
	}
	want = strings.TrimSpace(strings.TrimPrefix(want, "describe "))
	candidates := append(append([]scriptpkg.SegmentAssetCandidate(nil), seg.Assets.Candidates...), seg.Assets.SecondaryImages...)
	matching := 0
	internetCandidates := 0
	unverified := false
	unmaterialized := false
	for _, candidate := range candidates {
		if !scriptpkg.IsInternetImageSourceProvider(candidate.Provider) {
			continue
		}
		internetCandidates++
		identity := normalizeEntityMatch(candidate.Entity)
		query := normalizeEntityMatch(candidate.Query)
		if want != "" && identity != want && !strings.Contains(query, want) {
			continue
		}
		matching++
		switch strings.ToLower(strings.TrimSpace(candidate.LifecycleFailureStage)) {
		case scriptpkg.VidRushLifecycleStageAcquire:
			return "DOWNLOAD_FAILED"
		case scriptpkg.VidRushLifecycleStageVerify:
			return "UNVERIFIED_IMAGE"
		case scriptpkg.VidRushLifecycleStageFinalize:
			return "UPLOAD_FAILED"
		}
		if strings.EqualFold(candidate.AcquisitionStatus, "failed") {
			return "DOWNLOAD_FAILED"
		}
		if strings.EqualFold(candidate.VerificationStatus, "failed") {
			return "UNVERIFIED_IMAGE"
		}
		if strings.EqualFold(candidate.PersistenceStatus, "failed") {
			return "UPLOAD_FAILED"
		}
		if !validVidRushCandidate(candidate) || !imagegate.CandidateEligibleForSlot(candidate, false) {
			unverified = true
			continue
		}
		if !readyVidRushCandidate(candidate) && !verifiedImageCandidateWithoutDrive(candidate) {
			unmaterialized = true
		}
	}
	if matching == 0 {
		if strings.EqualFold(strings.TrimSpace(seg.Cache.InternetImages), "BYPASSED") {
			return "SEARCH_DISABLED"
		}
		if internetCandidates > 0 {
			return "IDENTITY_MISMATCH"
		}
		if len(seg.Insights.ImageQueries) == 0 {
			return "SEARCH_NOT_EXECUTED"
		}
		if seg.Cache.InternetImagesProviderSearches == 0 {
			return "SEARCH_NOT_EXECUTED"
		}
		return "PROVIDER_EMPTY"
	}
	if unverified {
		return "UNVERIFIED"
	}
	if unmaterialized {
		return "NOT_MATERIALIZED"
	}
	return "IDENTITY_MISMATCH"
}

func firstNonEmptyImageValue(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func entityImageIdentity(entity scriptpkg.AnnotatedEntity) string {
	name := normalizeEntityMatch(entity.CanonicalName)
	if name == "" {
		name = normalizeEntityMatch(entity.Text)
	}
	return strings.ToUpper(strings.TrimSpace(entity.Type)) + "|" + name
}

// ProjectEntityImageBindings reapplies the canonical identity-image
// projection to a final scene envelope. It is intentionally exported for the
// persistence boundary: later postprocessors may rebuild annotations while
// retaining the already materialized segment candidates.
func ProjectEntityImageBindings(spec scriptpkg.SpecSceneOutput, segments []scriptpkg.VidRushSegmentResult, policy mediadomain.EntityImagePolicy) scriptpkg.SpecSceneOutput {
	return projectEntityImageBindings(spec, segments, policy)
}

// sceneIdentityIndex pre-indexes spec.Scenes by SegmentID and ID so the
// per-segment scene lookup is O(1) instead of a full O(scenes) scan for
// every segment. firstNoID records the first scene carrying neither
// identity key (the "matches any segment" fallback).
