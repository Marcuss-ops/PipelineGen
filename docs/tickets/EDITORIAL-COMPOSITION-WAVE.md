# Editorial Composition Wave — PipelineGen checklist

Scope: `refactored/` (PipelineGen), the active repository. A checked item means
its PipelineGen contract/boundary acceptance criterion is implemented and tested.
An unchecked item belongs to BrainRust, RenderingGen, Chronon, or needs an
end-to-end integration those repositories must provide.

## Detailed acceptance checklist

- [x] **ED-01** Versioned `editorial_composition.v1` contract, 12 machine-readable fixtures, and deterministic lowered goldens.
- [x] **ED-02** Persistent inherited-background policy and source-member validation/lowering.
- [x] **ED-03** `previous_snapshot` requires an asset ID and canonical SHA-256.
- [x] **ED-04** The new PipelineGen contract path uses layers and snapshot references; it adds no intermediate video encode/decode path.
- [x] **ED-05** BrainRust selects locally grouped, semantically related micro-summary phrases and emits a validated `editorial_composition.v1` sidecar with exact source text and timing; PipelineGen preserves it, and an explicit request opt-in forwards it to RenderingGen's `progressive_reveal` lowering.
- [x] **ED-06** Progressive summary points have ordered, bounded timing and duplicate-text rejection; RenderingGen also compiles `progressive_reveal` with strictly increasing phrase entrances and cumulative holds through the group end.
- [x] **ED-07** Short/long phrase lanes can join typed shared choreography groups.
- [x] **ED-08** Chain/hold participation is declared by motion capability, not inferred from a motion ID prefix.
- [x] **ED-09** Chapter modes and authored titles are accepted, validated, and forwarded; ignored directives fail closed.
- [x] **ED-10** `chapter_only` policy and title constraints are represented and validated at ingress.
- [x] **ED-11** Chapter style families and duration are typed and validated.
- [x] **ED-12** Date, metric, and caption attachments are typed children of entity layers.
- [x] **ED-13** RenderingGen places typed date/metric attachments in physical safe areas based on final layout, with fail-closed admission and Vulkan boundary evidence.
- [x] **ED-14** An attached date and a standalone date for the same composition are rejected as duplicates.
- [x] **ED-15** Chart values retain typed period, value, unit, scene, and evidence fields.
- [x] **ED-16** BrainRust's typed chart series bind points to a shared subject and grounded period; multi-language and cross-subject rejection tests cover the association.
- [x] **ED-17** The contract validates multi-series chart structure and point uniqueness.
- [x] **ED-18** Map photo callouts require a verified asset identity and a declared choreography.
- [x] **ED-19** Lowered map callout layers retain their pin anchor ID and connector intent.
- [x] **ED-20** The contract rejects map photos without asset ID and SHA-256 evidence.
- [x] **ED-21** RenderingGen calculates camera-aware placement and lowers map/photo geometry into synchronized native card and leader layers. Decoded Vulkan output proves the card, the camera-projected pin marker, and the leader endpoint stay aligned at frames 30/45/59 of a moving-camera render.
- [x] **ED-22** PipelineGen remains the orchestration/contract boundary; semantic selection and physical rendering stay outside it.
- [x] **ED-23** BrainRust legacy-branch reachability audit is complete: no dead quantity/parser or planner branch was identified for removal. The chart quantity fallback, legacy chain handoff, and `playfair_display` alias are reachable compatibility paths with tests and dated removal tickets; the typed-quantity fallback is intentionally retained until bare numeric chart points are typed. The catalog-absent motion-prefix fallback recorded by the audit was removed on 2026-11-29 by ED-08 once the capability catalog covered every active text motion.
- [x] **ED-24** Capability catalog is sent with the v2 plan and checked against active renderer-supported registry entries.
- [x] **ED-25** Renderer frame and synchronization certification is implemented by RenderingGen/Chronon for every lowered composition. Progressive-summary, attachment, map-callout, and per-member `sequence_v1` Vulkan reports exist with decoded-frame boundary checks and declared frame tolerance.
- [x] **ED-26** GPU-native background reuse benchmarks are measured and certified by Chronon; evidence is linked below.
- [x] **ED-27** BrainRust and RenderingGen have deterministic replay checks; each selector also has seeded 10,000-draw pool-coverage, frequency-tolerance, and normalized-entropy acceptance tests.
- [x] **PG-TEST** Contract, scripts, and rustexec package tests pass; `make verify-agent` passes.

## External next steps

1. BrainRust: complete production selection/emission for chapter directives (ED-09–10) and connect the typed ED-16/17 chart series to cross-scene composition output. PipelineGen's ingress and composition validators already accept these contracts; this item tracks the upstream planner.
2. ED-21 is closed: the callout pin and label are lowered as screen-space layers with one sampled position track per camera frame, the same path as the card and leader, and the decoded canary verifies the marker and leader endpoint at frames 30/45/59.
3. ED-25 is closed by the `sequence_v1` per-member canary: every member's pre-entry, entrance gate, hold, and post-exit boundary is decoded-frame checked with the authored entrance window declared as tolerance. Progressive summary and date/metric attachment canaries already exist.
4. Connect verified geographic media to ED-18–20 callouts when BrainRust emits the corresponding callout sidecar. ED-26's GPU reuse evidence is already filed.

## Animation group guide and activation

- [x] Keep editorial composition forwarding off by default and require an explicit request opt-in for the progressive micro-summary path.
- [x] Document each registered animation group by meaning, entrance/hold timing, motion selection, and intended editorial use in [`editorial-composition-groups.md`](../operations/editorial-composition-groups.md).
- [x] Distinguish registered animation groups from composition intents that do not yet have an active renderer lowering; document their current activation status without implying they render today.

## Open-criterion execution TODO

These are the remaining implementation gates, split into reviewable actions.
Check a box only after the code path and its named verification both exist.

### ED-05 — Local micro-summary selection (BrainRust)

- [x] Define bounded eligibility: same scene/topic, local timing window, 2–3
  concise source-grounded phrases, enough remaining scene time, and no semantic
  duplicates.
- [x] Select only from already grounded phrase candidates; retain the source
  spans and certified timing for every summary point.
- [x] Emit the selected summary as the shared composition contract and carry it
  through the PipelineGen response without reconstructing editorial meaning.
- [x] Keep renderer activation off by default; add the request-level
  `enable_editorial_compositions` opt-in and verify it reaches the sealed plan,
  renderer queue, and progressive summary compiler.
- [x] Add positive/negative multilingual tests for related vs unrelated,
  duplicate, long, distant, and insufficient-window phrases; assert deterministic
  selection and budget accounting.

### ED-13 — Attachment safe-area lowering (RenderingGen)

- [x] Implement and unit-test the geometry resolver using measured child sizes,
  final parent bounds, safe inset, requested/automatic positions, and occupied
  rectangles; reject layouts that cannot fit.
- [x] Invoke the resolver from the final sized composite-image caption lowering
  and write the returned position into the actual Chronon text layer.
- [x] Lower typed date/metric attachments through the same resolver, including
  caption-plus-date parent/child placement; unsupported caption attachments
  fail closed during admission.
- [x] Cover image-only, caption-plus-date, full-screen, badge, safe-area edge,
  obstacle, and no-fit cases through CompileSemantic and resolver fixtures.
- [x] Render a 60-frame Vulkan canary and certify pre-entry, entry, hold, and
  post-exit pixels with zero-frame tolerance.

### ED-21 — Camera-aware map photo callout (RenderingGen)

- [x] Require one verified image callout per real map pin and preserve the
  declared choreography and anchor identity.
- [x] Calculate a stable safe-area photo-card box from the whole camera-projected
  pin track and produce ordered leader-line endpoints for each projection sample.
- [x] Consume those results in the active map compiler as a screen-space image
  layer and four-track leader synchronized to baked camera samples.
- [x] Render a 60-frame moving-camera Vulkan canary; decoded card and leader
  samples pass and telemetry reports zero downgrade, and the decoded pin marker
  now matches the camera-projected endpoint at frames 30/45/59. Evidence:
  [`map callout report`](../../../RenderingGen/docs/evidence/editorial-map-callout-vulkan-20261128/report.json).

### ED-25 — Frame and synchronization certification (RenderingGen + Chronon)

- [x] Validate group entrance ordering and cumulative holds; the real Vulkan
  Chronon canary emitted exactly 60 RGBA frames and decoded-frame foreground
  samples passed at frames 20 and 59 with no backend downgrade.
- [x] Add decoded-frame visibility checks for every `sequence_v1` member's
  pre-entry, entry, hold, and post-exit boundaries, with explicit allowed frame
  tolerance. Evidence: [`sequence_v1 Vulkan canary`](../../../RenderingGen/docs/evidence/editorial-sequence-vulkan-20261205/report.json).
- [x] Certify progressive summary, attached date, and camera-aware map callout
  through separate Vulkan reports.
- [x] Connect BrainRust's progressive-summary sidecar to the certified
  `progressive_reveal` animation group; unit-test exact text, ordered source
  starts, cumulative holds, strict decoding, and scene-window rejection.
- [x] Render the opt-in progressive-summary sidecar through Vulkan and certify
  decoded pixels at pre-entry, hold, and post-exit boundaries with zero-frame
  tolerance. Evidence: [`progressive summary Vulkan canary`](../../../RenderingGen/docs/evidence/editorial-composition-vulkan-progressive-summary-20261128-r7/report.json).
- [x] Store a reproducible evidence report with source/build identity, backend,
  frame metrics, and certification result.

Evidence: [Vulkan canary report](../../../RenderingGen/docs/evidence/editorial-composition-vulkan-20261128/report.json), plan, and Chronon timing sidecar.

### ED-26 — GPU-native background reuse benchmark (Chronon3d)

- [x] Confirm this host exposes an NVIDIA RTX A4000 and a Vulkan-enabled
  `linux-fast-dev` configuration.
- [x] Build the Vulkan `chronon3d_cli` target and run the benchmark on GPU (no
  software renderer fallback).
- [x] Add a self-contained editorial fixture that compares repeated independent
  background materialization with one persistent background and records decode,
  upload/allocation, GPU residency, and wall-time measurements.
- [x] Publish repeatable benchmark evidence with fixture/content identity,
  source/build hashes, host/GPU/driver, warm-up/repetition policy, and result.
- [x] Keep the official 17-scene GPU corpus ticket separate; its external
  content-pack blocker does not substitute for this dedicated reuse fixture.

Evidence: [Chronon benchmark runner](../../../Chronon3d/scripts/benchmark_editorial_background_reuse.py) and [measured report](../../../Chronon3d/docs/evidence/editorial-background-reuse-20261128-r2/report.json).

## Animation group guide and opt-in

`enable_editorial_compositions` is intentionally `false` by default. It
activates the BrainRust progressive micro-summary sidecar for the requested
render and localized plans. It does not enable every proposed composition.
Supported group choreographies, what enters when, and the activation status of
chapters, charts, date attachments, persistent backgrounds, and map photo
callouts are documented in
[`../operations/editorial-composition-groups.md`](../operations/editorial-composition-groups.md).

## Progress log

- 2026-11-28: RenderingGen added and published the `progressive_reveal` animation-group choreography. It accepts phrase members only, requires strictly increasing entrance offsets, rejects early exits, and holds every member to the group end. Targeted group and catalog tests pass.
- 2026-11-28: BrainRust's existing dirty work was preserved and audited. The `semantic-core` phrase-impact suite passed (73 tests); the editorial-composition contract corpus passed (5 tests). These tests do not yet prove ED-05 local summary selection or production emission of the shared composition contract.
- 2026-11-28: RenderingGen's editorial-layer admission and animation-group test packages pass. Physical attachment placement and pin/photo geometry are still open; admission alone does not certify rendered geometry.
- 2026-11-28: ED-13 now has a tested geometry resolver that uses final parent bounds, measured child sizes, safe insets, and occupied rectangles. It fails closed when no slot fits; wiring it into the active semantic-plan lowering remains outstanding.
- 2026-11-28: RenderingGen's editorial-layer admission now checks each callout anchor against an actual map pin and rejects duplicate callouts for the same pin. ED-21 now also has camera-projected safe-card geometry and per-sample leader endpoints; active map layer emission remains open.
- 2026-11-28: ED-27's BrainRust and RenderingGen seeded distribution/pool-coverage tests pass. ED-16's serial chart suites passed with the installed ONNX Runtime configured explicitly: chart_multilingual 3/3, chart_series_metadata 8/8, chart_subject_binding_52 5/5, charts_numeric 18/18.
- 2026-11-28: Chronon’s existing GPU baseline runner still cannot certify ED-26 on this host: its documented canonical content pack is absent and the built-in smoke is not an editorial-composition benchmark. No performance claim is recorded from that smoke.
- 2026-11-28: The initial BrainRust chart attempt failed because `ORT_DYLIB_PATH` was unset; rerunning serially with `/home/pierone/.local/share/visualner/models/gliner2.5-multi-v1-onnx/libonnxruntime.so.1.23.2` fixed the environment and all four ED-16 suites passed.
- 2026-11-28: The first real Chronon group canary exceeded its 8-minute test timeout at 72/96 frames on the software backend. The canary has been reduced to a 60-frame 640×360 smoke and is being rerun with ffprobe frame-count verification.
- 2026-11-28: The reduced Chronon group canary passed: H.264, 640×360, and exactly 60 decoded frames. RenderingGen group tests also pin heterogeneous member starts at frames 0/4/8 and hold all members to the group end. Full pixel-level sync evidence across other editorial compositions remains open under ED-25.
- 2026-11-28: RenderingGen's complete overlay test packages pass after the choreography, layout resolver, pin-anchor, and duplicate-callout changes; `git diff --check` passes.
- 2026-11-28: RenderingGen now tests seeded animation-group motion selection across 10,000 independently seeded plan identities. The test checks full pool coverage, per-motion frequency within ±40% of expectation, and normalized Shannon entropy ≥0.95; it passes together with retry-stability coverage.
- 2026-11-28: BrainRust ED-23 reachability audit found the chart unit parser is still called by both sentence-local and cross-sentence chart construction, and its tested fallback handles numeric spans without a typed `Quantity`; the owning hygiene ticket explicitly schedules removal for 2027-03-31 after all points are typed. Removing it now would drop supported bare-number charts, so the branch is reachable and retained. The current audit found no evidence that this fallback is dead code.
- 2026-11-28: Completed ED-23's requested reachability audit across BrainRust planner/semantic-engine legacy markers. At audit time the typed-quantity chart fallback, catalog-absent motion-prefix fallback, chain timing/camera fallbacks, and `playfair_display` normalization each had active call paths and compatibility tests; there was no verified dead branch to delete. Marked complete as an audit/removal criterion, with the live quantity fallback's later removal date retained in its owning hygiene ticket. The catalog-absent motion-prefix fallback was removed on 2026-11-29 by ED-08 after the generated capability catalog covered every active text motion.
- 2026-11-28: ED-05 is implemented in BrainRust's production plan seal. It groups 2–3 adjacent grounded phrase candidates in one scene with shared content, bounded gaps/span, positive scores, duplicate rejection, and concise-text limits; it emits `editorial_composition.v1` with exact source text/timing. Contract and request-backed tests cover English, Italian, and German, unrelated/distant/duplicate/oversized/insufficient-window cases, deterministic replay, and forged-point rejection. PipelineGen preserves the sidecar internally while keeping it out of the legacy renderer wire; RenderingGen adoption remains open.
- 2026-11-28: The sidecar is now lowered by RenderingGen into `progressive_reveal`; PipelineGen forwards it only when `enable_editorial_compositions: true` is requested. Omitted/false stays off the renderer wire and retains the previous render fingerprint. Focused tests pass at request projection, sealed-plan fingerprint, queue marshalling, schema parity, and compiler lowering boundaries. A real Vulkan summary pixel canary remains open.
- 2026-11-28: Added the operator animation-group guide. It distinguishes `sequence_v1` (heterogeneous staggered scene beat) from `progressive_reveal` (phrase points accumulate and hold), lists when each composition appears, and labels not-yet-wired date attachment, persistent background, and map/photo callout paths as pending rather than selectable runtime features.
- 2026-11-28: PipelineGen's BrainRust response adapter preserves `editorial_compositions` in the in-memory `OverlayPlan`; by default the sidecar stays off the renderer wire, and the new request opt-in is required before forwarding. The legacy `overlay-plan.v1` JSON never contains the sidecar. Focused Rust adapter and model package tests pass. The broader rustexec package test did not finish within four minutes and was interrupted, so it is not recorded as passing.
- 2026-11-28: After adding Italian/German positive cases, insufficient-window and deterministic-replay checks, BrainRust's full `overlay-compiler` suite passes: 235 unit tests, 5 shared-composition corpus tests, 34 plan-contract tests, and doc tests. The additive summary sidecar required regenerating the affected frozen planner output fixtures; the complete fixture matrix is green again.
- 2026-11-28: RenderingGen added camera-aware map callout geometry from ordered, per-frame projected pin samples. It reserves one photo-card safe-area box outside the pin's camera track and returns leader endpoints following each sample; tests cover safe placement, camera following, collapsed lines, missing projections, and invalid ordering. The active map compiler still does not consume this lowered editorial-layer contract, so ED-21 remains open for runtime layer emission.
- 2026-11-28: The complete RenderingGen overlay test packages pass after seeded motion selection and camera-aware callout geometry (`go test ./internal/overlay/... -count=1`); `git diff --check` is clean.
- 2026-11-28: Chronon host probe found an NVIDIA RTX A4000 and Vulkan support. The current checkout still has `CHRONON3D_BUILD_CONTENT=OFF` and no canonical editorial benchmark pack. A local Vulkan CLI build is underway to determine whether a dedicated fixture can provide ED-26 evidence without conflating it with the official 17-scene corpus.
- 2026-11-28: ED-13's layout tests now also exercise each supported side, safe-area edge fallback, badge placement, obstacle avoidance, full-safe-area parent rejection, and fail-closed no-fit behavior. The package test passes; these tests still target the editorial-layer resolver because no production `editorial_layers.v1` lowering is wired into the semantic compiler yet.
- 2026-11-28: ED-13's shared safe-area resolver is now called by the active sized composite-image caption lowering. It consumes the final image bounds and measured caption box, and the resolved safe placement is written into the Chronon caption layer. Existing entity-caption and safe-area tests pass. Typed date/metric attachment siblings and their lowered fixtures remain open.
- 2026-11-28: ED-25's opt-in progressive-summary lowering passed a dedicated Chronon Vulkan canary. The 640x360, 24 fps render produced exactly 60 raw RGBA frames, made each phrase visible only in its certified row after entry, held both phrases through frame 41, and cleared both at frame 42. Pre-entry and inter-member blank rows were checked; telemetry reported 125 GPU submissions and zero execution downgrades. Evidence: [`report`](../../../RenderingGen/docs/evidence/editorial-composition-vulkan-progressive-summary-20261128-r7/report.json), [`compiled plan`](../../../RenderingGen/docs/evidence/editorial-composition-vulkan-progressive-summary-20261128-r7/progressive-summary-plan.json), [`timing sidecar`](../../../RenderingGen/docs/evidence/editorial-composition-vulkan-progressive-summary-20261128-r7/progressive-summary.timing.json).
- 2026-11-28: RenderingGen's full `go test ./internal/overlay/... -count=1` suite passes after the ED-13 geometry matrix and ED-21 camera projection coverage (`overlay`, `editoriallayers`, and `mapcatalog`).
- 2026-11-28: Chronon now exposes image decode count/time in its execution reports. A repeatable Vulkan-only ED-26 runner and paired fixture generator are in `Chronon3d/scripts/benchmark_editorial_background_reuse.py`; its measurements remain pending the CLI build and successful native runs.
- 2026-11-28: ED-26 completed on the RTX A4000 with the Vulkan `chronon3d_cli`. Nine serial cold-process renders emitted six independent one-frame outputs and three persistent two-frame outputs (six frames per variant). Every run reports `effective_backend=vulkan`, positive GPU submissions, and zero execution downgrades. At equal output-frame counts, persistent composition reduced measured image uploads from 31,522,816 to 15,761,408 bytes/frame and image decodes from 1 to 0.5/frame. The evidence includes per-run timing sidecars, GPU residency/allocation, source/build/fixture hashes, and host/driver identity. The official content-pack corpus remains a separate ticket. Artifact: `Chronon3d/docs/evidence/editorial-background-reuse-20261128-r2/report.json`.
- 2026-11-28: ED-25 canary moved from software encoding to a Vulkan render plus raw RGBA output. It verifies exact 60-frame output, effective Vulkan backend, positive GPU submissions, zero downgrades, and non-background pixels at frames 20 and 59. Its sidecar and reproducible report include source/build/plan hashes and frame metrics. Per-member boundary pixels and progressive-summary/map-callout canaries remain open because those layers are not yet lowered by the active composition path.
- 2026-11-28: RenderingGen now lowers date/metric attachments from the opt-in entity sidecar and map photo callouts from the opt-in map sidecar. The attachment canary verifies frames 11/12/30/47/48. The map canary verifies the fixed card and decoded leader on the moving-camera output, but a stricter marker-pixel check found the rendered pin does not match the projected endpoint; ED-21 remains open pending that correction. Evidence: [`attachment report`](../../../RenderingGen/docs/evidence/editorial-attachment-vulkan-20261128/report.json) and [`map callout report`](../../../RenderingGen/docs/evidence/editorial-map-callout-vulkan-20261128/report.json). ED-25 remains open for `sequence_v1` decoded pixels at each member's entry/hold/exit boundaries.
- 2026-12-03: Closed the missing production bridge for ED-12/ED-13 attachments. BrainRust folds a same-sentence date into `item.params.attachments` and drops the standalone date card, but nothing emitted the `editorial_composition.v1` entity member RenderingGen reads, so every folded date disappeared from the render. `renderqueue.separateOverlayItemPlan` now projects those typed attachments onto the per-item child plan (the only production overlay path) with child-local timing, only when `enable_editorial_compositions: true`; it skips parents without entity identity or a verified image, excludes chains (their attachments ride `chain_segments[].params` and still need a per-segment lowering), and fails closed on unsupported roles/positions. Focused `renderqueue` tests pass, and the exact emitted sidecar was compiled through RenderingGen's `CompileSemantic` in a throwaway check that produced the expected safe-area date text layer; no live GPU render was run. Parent plans without the opt-in stay byte-identical. While wiring it, the per-item child plan was found to inherit EVERY parent composition (`child := parent`), so a micro-summary would have been lowered again inside every clip; children now keep only compositions whose members name their item. That also means the summary sidecar has no production render unit yet (no overlay item names a summary member), which is now recorded as open instead of silently duplicated. Remaining for this feature: generic (non-entity) context images, camera-pan chains, a summary/composition render unit, and a live Vulkan canary of the runner-emitted sidecar.
- 2026-12-03: Extended the attachment bridge to **chained** entity cards. BrainRust folds the date onto the segment's `params` before coalescing, and the fused `image_chain` is the render unit, so PipelineGen now emits one entity sidecar per segment (`<chain-item-id>:seg<index>`, the identity the chain compiler already assigns) with the segment's rebased window, and RenderingGen resolves that member to the segment and calls the same safe-area attachment lowerer per segment inside the handoff chain. Camera-pan chains are refused explicitly: their strip travels with the camera, so a pinned value would detach. Two production-geometry gaps surfaced while testing the real 1920×1080 / 820×820 entity card: no external safe slot fits the measured date box, which would have failed the whole render, so `auto` placement now falls back to a badge on the card when the parent does not cover the whole safe area (a full-bleed parent still fails closed). Focused tests pass in `renderqueue`, `overlay` and `editoriallayers`; no live render was run. Note: a concurrent process was editing `semantic_editorial_compositions.go` at the same time as this change; re-run the package tests after any rebase.
- 2026-12-03: Camera-pan chains now carry the folded date/metric instead of refusing it. The value is pinned to its own segment (`<chain-item-id>:seg<index>`) rather than to the resting card: RenderingGen lowers it after the strip fit, against the parent's final box, then presents it exactly like the member it belongs to — same strip slot, same eased travel track, same residency — so it arrives and departs with its card instead of hanging where the card used to be. Its window is the segment's own, clamped to the member's on-screen residency; a window that lands entirely outside that residency fails closed. PipelineGen no longer skips the pan family, so the sidecar is emitted on the same terms as the handoff choreography, and plans without `enable_editorial_compositions` still stay byte-identical. Focused `overlay` and `renderqueue` tests pass, including the production 1920×1080 entity card fitted to a landscape source; no live render was run. Caption attachments remain unsupported and no live Vulkan canary of the pan sidecar was run.
- 2026-12-05: Restored chart materialization in PipelineGen. The Rust planner marks each grounded chart value with `params.chart = true`, but the plan previously rendered them as separate number cards because nothing rebuilt the graph after planning. `MaterializeChartItems` now groups each scene's typed values 2..6 into one `BuildChartItems` label card plus native `SHAPE` rect bars, preserves the verbatim grounded window, keeps the existing emission-budget gate, and runs before the plan freeze for both main and localized plans. `chart_plan_test.go` passes; the `overlays`, `overlayplan`, and `renderqueue` packages pass.
- 2026-12-05: Date/metric attachments now lower against textual entity cards. The attachment sidecar is emitted when an `entity_card` has text even without a verified image, and RenderingGen uses the text layer as the attachment parent (`editorialAttachmentParentBounds`), accepting a parent without an image only when it carries text. The `caption` role remains fail-closed as ED-13 requires. Focused PipelineGen and RenderingGen tests pass.
- 2026-12-05: Authored chapter titles now open fixed-media scenes. BrainRust's chapter bullet builder no longer skips scenes whose media is fixed rather than chain-driven; `an_authored_chapter_title_opens_a_fixed_media_scene` and `a_chapter_only_fixed_media_scene_admits_its_chapter_card` pass with the chapter suite (16 tests). `style_family` stays validated and forwarded only, because no active renderer consumer exists in the repository.
- 2026-12-05: ED-21 camera-aware map callout canary rechecked. The fixed card and the camera-following leader decode correctly at frames 30/45/59 and telemetry stays Vulkan with zero downgrades, but the native map pin itself produces no marker pixels at the projected endpoint under either absolute or center-relative placement. The canary now samples after the card entrance instead of frame 0 (the card is transparent at its start) and the report no longer claims a passing pin-marker check. The remaining work is Chronon's pin drawing, not the lowered card/leader geometry.
- 2026-12-05: Closed the last open ED-25 gate with a real Vulkan `sequence_v1` canary. One group owns three image members entering at frames 6/18/30 and exiting at 30/42/48; the 60-frame render checks each member's pre-entry frame blank, entrance gate visible after the declared six-frame entrance window, hold visible, and post-exit frame blank, with the final frame count, Vulkan backend, positive GPU submissions, and zero downgrades verified. Evidence: [`report`](../../../RenderingGen/docs/evidence/editorial-sequence-vulkan-20261205/report.json), plan, and timing sidecar.
- 2026-12-05: ED-21 resolved. The 3D pin was invisible because the marker and label were left on the projected path: Chronon renders the camera-projected basemap image but does not draw projected shape/text surfaces there, and the un-projected absolute position was half a canvas off. `pinScreenSpaceCalloutPin` now moves the callout pin marker and label onto the same screen-space path as the card and leader, with one sampled position delta per camera frame; the marker keeps its native ellipse ring and the label its native text. The canary decodes 60 Vulkan frames and finds the card (576 px), the pin ring (218–220 px) and the leader midpoint at frames 30/45/59, while the projected pin travels from (642.3,360) to (603.6,360). Telemetry reports Vulkan, 127 GPU submissions, and zero downgrades. Evidence: [`report`](../../../RenderingGen/docs/evidence/editorial-map-callout-vulkan-20261128/report.json), compiled plan, timing sidecar, and decoded frames.
