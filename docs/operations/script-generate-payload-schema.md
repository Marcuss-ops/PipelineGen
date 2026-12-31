# `POST /api/script/generate` — job payload schema

Operator reference for the request body of the async script-generation
endpoint. The **Go structs are the single source of truth**; this page
documents the JSON nesting that callers get wrong, so a rejected attempt
is fixed on the first try instead of costing a 400 round-trip.

## Source of truth (godlike/06 SSOT)

| Contract | Owner |
|---|---|
| Top-level envelope + item | `internal/kernel/script/generation_envelope.go` (`GenerationEnvelopeV2`, `GenerationItemV2`) |
| `source` | `internal/kernel/script/source_spec.go` (`SourceSpec`) |
| `script_params` | `internal/kernel/script/script_spec.go` (`ScriptSpec`) |
| `output` | `internal/kernel/script/output_spec.go` (`OutputSpec`) |
| Result envelope (`items`) | `internal/kernel/script/generation_result.go` (`GenerationEnvelopeResult`, `GenerationEnvelopeItem`) |
| Request binding + validation | `internal/capabilities/script/handler_generate_request.go` (`bindGenerateEnvelope`), `internal/kernel/script/generation_validation.go` (`GenerationEnvelopeV2.Validate`), `internal/capabilities/scripts/usecase/gencore/payload_validator.go` (`PayloadValidator`) |

Any field rename or move MUST update this page in lockstep.

## Contract versions

`version` selects the wire contract and is no longer decorative:

| version | meaning |
|---|---|
| `2` (retired) | historical payload format. Requests declaring V2 are rejected; convert an archived payload with `velox payload upgrade-v3` before resubmitting it. |
| `3` (canonical) | the only accepted wire, with **one owner per fact**: retired duplicate keys are rejected with a `400` naming the JSON path and the surviving owner. |

Any other value is rejected (`version must be 3 (canonical)`). New payloads
must declare `3`; the drift-free template is
`ops/jobs/canonical/script-generate-reference-v3-20261126.json`.

The offline converter reads a V2 JSON file and writes a separate V3 file. It
preserves unrelated fields, removes retired spellings after moving their
values to canonical owners, and refuses conflicting duplicate values. It
never submits a job or overwrites its input.

Version 3 retires six V2 spellings. Each one carries a fact that another
block already owns authoritatively:

| V2 key | version 3 owner | why |
|---|---|---|
| `items[].script_params.force_refresh` | envelope `force_refresh` | the item-level flag never bypassed the idempotency store; it was silently ignored. |
| `items[].script_params.voiceover_group` | `items[].output.voiceover_group` | the voiceover router resolves only the output value. |
| `items[].output.audio` | `items[].audio` | the same `AudioOutputConfig` shape in two places; the runner reads the item-level block. |
| `items[].map_type` | `items[].map_presentation.style` | one basemap fact; the legacy scalar also accepted a narrower alias vocabulary than the registry. |
| `items[].map_camera_animation` | `items[].map_presentation.camera` | the same camera move, resolved by the presentation contract. |
| `items[].map_label_animation` | — (omit the key) | retained compositions draw their own text; the legacy field was fixed to `none` and only existed to say nothing. |

Everything else is unchanged in version 3: same nesting and validators.

## Social publishing (`publishing_targets`, `publication_metadata`)

Both keys are optional and live at the **envelope** level: one run renders one
composite, so one delivery plan serves every destination. They are owned by
`internal/kernel/script/generation_envelope.go` and reach the handoff through
`GenerateRequest.PublishingTargets` / `.PublicationMetadata`.

```json
{
  "version": 3,
  "final_job": true,
  "publishing_targets": [
    {"workspace_id": 5, "platform": "youtube", "channel_name": "Storie Italiane"},
    {"destination_id": "extdst_01JABC"}
  ],
  "publication_metadata": {
    "title": "La storia di Roma",
    "description": "Documentario completo",
    "privacy_status": "public",
    "tags": ["storia", "roma"]
  }
}
```

| Field | Rules |
|---|---|
| `publishing_targets[]` | Requires `final_job: true`: the Master owns the composite, so without it nothing would be published. |
| `publishing_targets[].destination_id` | The opaque destination id the Master's delivery planner hydrates (`instaedit_…`). Authoritative: no catalog lookup happens. |
| `publishing_targets[].workspace_id` + `.channel_name` | The human selection. Resolved at handoff time through the **Master's** unified social catalog (`GET /api/v1/social/channels`), the same view the direct-publish path uses; a name that is unknown, inactive, not publishable, destination-less or ambiguous fails the handoff instead of guessing. |
| `publishing_targets[].platform` | `youtube` (or omitted). Only the platform the catalog actually serves is accepted. |
| duplicates | Rejected before the run starts, both by destination id and by resolved channel. One destination is delivered once. |
| `publication_metadata.title` | ≤ 100 characters. May be omitted only when `items[0].title` is set; the run title is then used. |
| `publication_metadata.description` | ≤ 5000 characters. |
| `publication_metadata.privacy_status` | `private` (default), `unlisted` or `public`. This is InstaEdit's delivery-contract name; `privacy` is not forwarded. |
| `publication_metadata.tags` | ≤ 500 characters in total, blanks trimmed. |
| orphan metadata | `publication_metadata` without at least one target is rejected. |

What the Master can and cannot forward today — and which M2M endpoints are
missing for inventory, calendar, covers and metadata edits — is mapped in
[`social-publishing-m2m-surface.md`](social-publishing-m2m-surface.md).

The Google Drive copy stays a separate opt-in: `items[].output.publish_final_video_to_drive`.
When both are set, the handoff builds **one** delivery plan (Drive plus one entry
per channel) and the Master delivers each destination independently. The run
result reports a `deliveries[]` entry per destination plus a `publication_status`
of `published`, `partially_published`, `failed` or `pending`.

### Drive delivery contract (`items[].output.delivery.drive`)

`output.publish_final_video_to_drive` and `output.render.drive_folder_id` answer
**where** a Drive copy belongs. `output.delivery.drive` answers **whether the
job waits for it**, i.e. what `SUCCEEDED` means for this run.

| Value | `SUCCEEDED` means | Who uploads | Observed cost |
|---|---|---|---|
| `required` (default, or omitted) | the MP4 is on Drive; the run stays `DELIVERING` until Drive confirms | the Master, inside the job | 18 s typical, up to ~38 s on a large composite |
| `optional` | the MP4 exists; the Master is uploading the copy | the Master, from the delivery plan it already received; the Producer never downloads the composite | 0 s on the critical path; the copy lands while the run finishes |
| `none` | the MP4 exists and no copy was requested | nobody: `render.drive_folder_id` is ignored for the composite | 0 s |

- An unknown value is rejected at ingress (`422`) instead of silently becoming
  one of the three modes.
- `none` together with `publish_final_video_to_drive: true` is rejected: one
  payload cannot both demand and forbid the same upload.
- `required` and `optional` both put the Drive destination in the Master's
  delivery plan: the render host already holds the finished bytes, so the copy
  leaves it once. `optional` differs in the **wait**: the run stops at the
  rendered composite and reports the copy as pending, instead of holding
  `DELIVERING` until Drive confirms. The Master→Producer→Drive double hop of
  ticket 08 cannot happen on this path because the Producer never pulls the
  composite back. A run that also names `publishing_targets` still waits for
  the delivery plan: the channel post is part of the requested result, so only
  the Drive copy's wait is dropped.
- If the deployment has no `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID`, the Master
  has nowhere to deliver: `optional` then falls back to the historical deferred
  Producer outbox, because dropping the copy silently would be worse than the
  extra hop.
- The final-video artifact records the normalized outcome in
  `artifact_metadata.drive_delivery`: `delivered`, `pending`, `failed` or
  `not_required`. `artifact_metadata.delivery_status` keeps the provider's raw
  vocabulary so the two are never confused. A copy the Master is still
  uploading is recorded as `drive_publication: master_pending` with no local
  path, so the local finalizer does not ask for bytes this host never had.

### Catalog source

The name→destination catalog is the Master's, not a second read of the InstaEdit
account list: a render job must only accept a channel the Master's own delivery
planner can route to, otherwise the payload validates and the run fails after the
whole render. The catalog read uses the handoff's M2M credential and therefore
needs the `social.channels.read` scope; a `403` names the missing scope instead
of falling back to another catalog.

`VELOX_FINAL_JOB_SOCIAL_CATALOG` exists only as an escape hatch for a Master that
does not serve `GET /api/v1/social/channels` yet:

| value | behaviour |
|---|---|
| unset, `master` | Resolve names against the Master catalog (default). |
| `instaedit` | Resolve against the legacy InstaEdit `/api/v1/publishing/targets` view. It can accept a channel the Master later blocks; use it only while rolling out. |

Without a Master M2M credential no catalog is wired at all, and every target must
name its `destination_id` explicitly.

### Preflight (`POST /api/script/preflight`)

The preflight resolves every target that names `channel_name` through the same
catalog the handoff delivers with, so a name is judged before a render is paid
for. The two verdicts differ on purpose:

| verdict | reported as | why |
|---|---|---|
| unknown, ambiguous, wrong `workspace_id`, unsupported `platform`, catalog unreadable | **error** (`422`) with the sentence the handoff would refuse with | the target cannot become usable before delivery, so a green preflight would be a lie |
| channel resolves but the Master marks it not publishable (`can_publish=false`, `status` other than `active`, no destination) | **warning** naming the destination and the `block_reason` | the destination is correct and the block is a state that can be lifted; the handoff still refuses the target until it is |
| `destination_id` only | nothing (no lookup) | the opaque id is authoritative — the planner hydrates it directly |
| named target with no catalog wired | `unverified` (no `ok`) | the contract was checked, the catalog was not |

`VELOX_FINAL_JOB_SOCIAL_CATALOG=instaedit` leaves the preflight without a
catalog that can answer publishability: named targets are then reported
`unverified` rather than checked against a different view.

The response also includes `effective_limits`, read from the validator and
shared policy constants active in the answering process. It reports the
per-item segment cap (negative means disabled), regeneration and whole-run
execution budgets, narration and longform word/duration bounds, clip-window
tolerance, and each item's declared segment count, clip placements, languages,
and localized render lower bound. Batch builders must submit their completed
payload to this endpoint and use these returned values; a generator-side
default such as 100 segments does not override the server's active cap.

Final-video duration contracts target 30 to 45 minutes. The
preflight reports each item's active minimum and maximum duration, original
clip-audio share, placement count, and epilogue duration/word bounds. Those
editorial checks scale with the requested range; a short episode no longer
inherits a fixed 25-minute clip-audio floor or a 10-minute epilogue floor.

A `final_job=true` body also carries a `final_job` section. The compiled plan
does not exist yet when this route runs (scene text comes from the generator and
the timeline from certified audio), so the section reports the plan verdict as
**deferred** and splits the checks into two lists: the ones the hand-off executes
on the sealed plan before anything is submitted, and the ones that still need a
fact this route cannot know (overlay bindings, canonical `avcC` byte profile,
certified audio duration). A green preflight therefore means "the body is
admissible and the inputs the payload declares were read", never "the compiled
plan is valid".

`items[].output.render.drive_subfolder_name` is checked before submit: the name
is looked up in this instance's delivery ledger (the stored result payloads of
finished jobs) and a name another job already used is an **error** (`422`) that
names that job, because the renderer creates-or-reuses the child folder and the
new run would write over the previous delivery. The same name twice in one body
is an error for the same reason. Without a ledger the verdict is a **warning**:
the uniqueness is unproven, never a pass. The ledger window is whatever
`job_results` retention keeps (30 days), so a much older folder is not visible
there.

The plan dry-run itself lives at hand-off: it joins the sealed plan with the
runtime asset list that travels beside it, reuses the seal's own validators and
refuses the hand-off with stable codes (`MASTER_ASSET_NOT_FOUND`,
`MASTER_ASSET_LOCATOR_MISSING`, `MASTER_ASSET_SHA_MISMATCH`,
`MASTER_ASSET_SIZE_MISSING`, `SOURCE_WINDOW_BEYOND_ASSET`,
`FRAME_GRID_OVERFLOW`, `MANIFEST_BINDING_NOT_EXACT`) before the payload is
serialized or a job is submitted. Its warnings (for example a declared `copy_eligible=false`) and the
checks it could not run are published in the run's preflight status.

`channel_id` is **not** a publishing selector: it chooses the editorial profile
(fonts, subtitles, watermark, overlay style).

## Narration rate (`output.tts_rate`)

`items[].output.tts_rate` is optional. Accepted spellings are a signed
percentage in `-50%..+100%` (`"+10%"`, `"0%"`, `"-20%"`) or a multiplier in
`0.5x..2.0x` (`"1.1x"`, `"0.8"`). Omitted or blank means the canonical default
`+0%` (natural speed); a slower rate is never applied silently. `/api/script/preflight`
validates the value and reports `effective_tts_rate` plus `tts_rate_source`
(`explicit` or `default`); the same values are recorded in the job result's
`audio_metrics`. An invalid value fails Stage 0 with `output.tts_rate` named.

`script.json` is **local by default** (`delivery_status: "local_only"`): the
full result is already durable in `job_results` (`/api/jobs/{id}/full`) and on
the job filesystem, and no downstream consumer reads it from Google Drive.
`output.publish_script_json_to_drive=true` opts the Drive copy back in. The
legacy `output.skip_script_json_drive_publication` is still honoured for
backward compatibility when it is present: an explicit `false` keeps the old
"publish" behaviour, and `true` keeps it local. Audio, video, and overlay
delivery follow their own settings (`output.publish_final_audio_to_drive` and
`output.publish_final_video_to_drive`, both local-only by default). `script_params.images_per_scene` and
`media_plan.planner.max_images_per_scene` both stay because they are not the
same fact (a cadence and a ceiling); `payloadlint` still reports them when they
disagree. `map_animation` remains accepted as a separate, restricted
composition vocabulary in V3; envelope version 2 itself is retired.

## Model selection and verbatim narration

`items[].model` pins the local text model for that item. The value is preserved
by the normalizer and forwarded to the generation request, so an explicit
`"model": "gemma4:e2b"` or `"gemma4:e4b"` always wins (both are installed on
this host; e2b uses less memory, e4b is the quality choice). When the field is
omitted, the normalizer fills the configured `external.ollama_model` and marks
the item as auto: the canonical plan builder picks `gemma4:e2b` for targets up
to 300 words and `gemma4:e4b` above, while the durable runner uses the
configured `external.ollama_model` (`config.yaml` currently sets
`gemma4:e4b`). Set `model` explicitly when the choice must be deterministic.
Do not mix e2b and e4b across concurrent jobs on a host with
`OLLAMA_MAX_LOADED_MODELS=1`: the model swap pays a cold residency reload.

`script_params.source_text_verbatim: true` makes the authored segment text the
final narration and **skips the text model entirely**: the runner materializes
`script_params.segments[].source_text` directly (no Ollama call, no memory
gate, no auto_beats) and the pipeline continues with translation, voiceover
TTS, audio and render. Requirements and consequences:

- every segment needs a non-empty `id`, `topic` and `source_text`; `source.type`
  must be `text` or `clips`;
- `ValidateAuthoredNarration` enforces each segment's narration floor
  (`segments[].min_words` when present, otherwise the structural 12-word
  minimum) at ingress, so authored copy below an explicit floor is refused;
- budgets and the duration contract must describe the authored words:
  `target_words`/`min_total_words`/`max_total_words` should match the sum of the
  authored text, `segments[].target_words` should match each segment, and
  `min_duration_ms`/`max_duration_ms` must contain the speech-plus-media-plan
  estimate (`payloadlint` and `/api/script/preflight` refuse a shortfall or
  overflow);
- remove `script_params.auto_beats` and any LLM concurrency pin: they do not
  apply to authored prose and only add misleading lint warnings;
- the optional semantic/editorial overlay batch (Rust, not the text model) and
  translations still run when requested.

## Nesting

The body is an **envelope** with an `items` array. Every generation option
lives **inside an item**; there are no top-level shortcut keys.

`preset` is the endpoint variant: `custom`, `with_images`, `full_media`,
`catalog`, `search`, `batch`, or omitted (pass-through). Any other value is
rejected at ingress instead of silently doing nothing.

```json
{
  "version": 3,
  "preset": "custom",
  "correlation_id": "optional-trace-id",
  "force_refresh": false,
  "items": [
    {
      "id": "optional-item-id",
      "title": "My Title",
      "language": "en",
      "source":       { "type": "text", "source_text": "..." },
      "script_params": { "target_words": 1200 },
      "overlay_style": {
        "font_family": "inter",
        "size": { "font_size": 64 },
        "glow_size": 18,
        "glow_color": "#000000",
        "stroke_size": 3
      },
      "map_presentation": {
        "style": "chronon_editorial",
        "camera": "slow_approach",
        "animation": "random"
      },
      "animation_contract_version": 2,
      "animation_directives": [
        {"scope":"element","scene_ref":"scene-1","target":"important_phrase","mode":"exact","motion_id":"phrase_apple_clean_01_blur_soft_reveal"},
        {"scope":"element","scene_ref":"scene-1","target":"image","mode":"prefer","motion_id":"image_focus_reveal"}
      ],
      "random_light_leak_on_clip_start": true,
      "image_motions": ["image_fade_reveal", "image_focus_reveal"],
      "entity_image_motions": ["image_fade_reveal", "image_scale_reveal"],
      "output":       { "...": "opt-in post-generation artifacts" },
      "audio":        { "...": "audio.mode + editorial audio intent" },
      "media_plan":   { "...": "visual media selection" }
    }
  ]
}
```

`overlay_style` is the run-level visual authority for generated **text**.
`font_family` accepts `poppins`, `inter`, `inter_bold`, `dejavu_sans`,
`playfair_display_italic`, `bricolage_grotesque`, `oswald`, or `abril_fatface`; the queue stages the
selected content-addressed font once per family and RenderingGen rejects any
unbundled selection. `size.font_size` sets text size in pixels; `glow_size`
accepts `0..256`; `glow_intensity` accepts `0..1` (65% is `0.65`);
`letter_spacing` accepts `-25..25` as a percentage of resolved font size
(`-3` means tracking at `-3%`); `glow_color` accepts `#RRGGBB`;
`stroke_size` accepts `0..64`; `stroke_color` accepts `#RRGGBB` and overrides
the motion preset's outline color for every text overlay. Omit a field to retain the
preset/role default; explicit zero disables the relevant effect. Run typography
applies to phrase, word, number, quote, entity captions, and captioned image
layers, without changing image geometry or image styles. Precedence for a
caption is run-level `overlay_style`, then explicit item/child runtime style,
then legacy `caption_font_family`, then the language-aware default; entity
composition styles only supply layout, motion, and fallback color.

`overlay_style.transition_in` and `overlay_style.transition_out` set the
entrance and exit window of every overlay item (phrases, images, cards, and
each segment of a fused chain). `duration_frames` is `0..240`; zero keeps the
preset's certified entrance, while an explicit zero on `transition_out`
disables the preset's exit (an in-only overlay). The window is written to the
renderer's `motion_params.enter_frames`/`exit_frames`, and an item that already
named its own window through `animation_directives` keeps it: per-item intent is
more specific than the run-level transition. The planner's certified 8-frame
entrance default is not intent, so it is replaced by the run-level window on
plain items and on every segment of a fused chain. `preset` names the intent
(`fade_in`, `fade_out`, `slide_up`, …); the motion shape still comes from the
item's certified motion.

Either edge may carry `sound_effect`, the same cue declaration as
`overlay_images[].sound_effect` (`asset_id`, optional `gain_db` and
`duration_ms`). The entrance cue fires at the item start; the exit cue is
anchored so it ends with the item. Both are mixed into the master audio plan, so
a chosen effect is actually heard and an unknown `asset_id` fails the run
instead of being dropped. An explicit `overlay_images[].sound_effect` pin stays
the most specific choice for that image.

```json
"overlay_style": {
  "transition_in": {"preset": "fade_in", "duration_frames": 12,
    "sound_effect": {"asset_id": "whoosh1", "gain_db": -10, "duration_ms": 300}},
  "transition_out": {"preset": "fade_out", "duration_frames": 8,
    "sound_effect": {"asset_id": "whop1", "gain_db": -12, "duration_ms": 300}}
}
```

`overlay_style.bullet` is the optional **second font** for bullet-point copy
only. It accepts `font_family` from the same closed family list, `font_size_px`
(`24..240`), `glow_size` (`0..256`), `glow_color` (`#RRGGBB`) and `stroke_size`
(`0..64`). Bullet-point items (`scene_bullet` and `chapter_bullet`, including a
bullet fused into an animation chain) use this block; every other text lane
keeps the run-level typography. An omitted field falls back to the run-level
value, and an omitted block — or an omitted run-level value — keeps the planner
default, so a payload that does not ask for two fonts renders exactly as before.
A per-scene `editorial_bullet_styles` entry stays the most specific choice and
wins on the bullet it names.

```json
"overlay_style": {
  "font_family": "inter",
  "size": {"font_size": 72},
  "bullet": {
    "font_family": "oswald", "font_size_px": 96,
    "glow_size": 8, "glow_color": "#FFD400", "stroke_size": 2
  }
}
```

`overlay_style.card_background` puts an optional coloured rectangle behind any
run-level text, including the context label under an entity name. `color` is
required and accepts `#RRGGBB`; `opacity` is `0..1`, `radius` is `0..512` px,
and `padding` accepts at most `[x,y]` with values `0..512` px. The plate is
opt-in: omitting the block leaves every text lane plate-free, exactly as
before. The plate uses the text's `font_family`, so the label and the rectangle
behind it are selected together. The colour reaches entity captions and
captioned image layers as well as phrases, words, dates and metrics.

`stroke` adds a border (`color` `#RRGGBB`, `width` `0..64` px). `shadow` adds a
native drop shadow (`color` `#RRGGBB`, `opacity` `0..1`, `blur` `0..64` px, and
an `offset` of exactly two values in `-128..128`). `motions` is an optional
closed pool of plate entrances — `fade`, `slide_left`, `slide_right`,
`slide_up`, `scale_in`, `wipe_right` — rotated in plan order so one job with
several captions shows different rectangle animations.The plate entrance starts on
the caption's own start frame. The label starts when the plate settles and
fades in over four frames, so the word (and its shadow/glow) never hangs outside
a half-drawn, half-slid or half-scaled rectangle. A selected motion owns the
card entrance: it replaces the caption's layer-level
opacity/position/scale tracks, while per-glyph text animators keep playing. Omitting `motions` keeps the historical
behaviour: the plate copies the caption entrance. A pool may carry `1..8` ids;
an unknown id fails validation.

```json
"overlay_style": {
  "font_family": "oswald",
  "card_background": {
    "color": "#0B1F33", "opacity": 0.88, "radius": 14,
    "padding": [24, 12],
    "stroke": {"color": "#57D9FF", "width": 2.5},
    "shadow": {"color": "#000000", "opacity": 0.55,
      "blur": 18, "offset": [0, 8]},
    "motions": ["fade", "slide_left", "wipe_right"]
  }
}
```

`overlay_style.image` tunes generated image cards: `width`, `height`,
`position_x`, `position_y`, `radius`, `fit` (`cover`/`contain`/`fill`),
`bounded`, `glow` (`radius` 0..256, `intensity` 0..4, `color` #RRGGBB;
radius 0 disables it), plus `border`, `stroke` and `shadow` (color, opacity,
blur, offset). `shadow.blur` is `0..64` px — the ceiling Chronon's native
drop shadow certifies (`radius > 64` is rejected there); anything above it
fails validation instead of being silently clamped. The block is projected to
every standalone image item at plan seal, even when `overlay_images` declares
no pins; a pin `style` overrides it field by field. The `glow` block is
image-only: it lowers to Chronon's native media glow effect and never changes
caption text. `effects` attaches the same
bounded native effect stack `output.render.effects` accepts (same type
vocabulary, same parameter bounds, max 12 entries; an empty array clears it).
Each entry must supply the parameter that makes it visible —
`amount` for `glitch`, `chromatic_aberration`, `vignette`, `sharpen`;
both `amount` and `wavelength` for `scanlines`; both `amount` and `size` for
`noise`; `radius` for `gaussian_blur`; `block_size` for `mosaic`; both `size`
and `amount` for `halftone`; `intensity` for `banded_grain`; one of
`radius`/`intensity` for `glow` and `bloom`; one of `curvature`/`scale` for
`lens_distortion`. The cinematic set adds `amount` for `retro_tv`, `bulge`,
`echo` and `radial_blur`; `intensity` for `film_halation` and
`anamorphic_streak` (`radius` is the halation radius in px or the streak length
in px); `angle` for `twirl`; `radius` for `ripple`. A type without it would
render nothing, so it is rejected rather than shipped as decoration.

**Units are the renderer's, not a 0–1 scale.** A legal value can be invisible,
so the preflight emits `EFFECT_NEARLY_INVISIBLE` for anything below the floor.
Read the value in the unit of the last column, and start from the certified
looks in `internal/capabilities/cliprender/clip_styles/fx-*.v1.json`:

| Effect | Field | Unit | Invisible below | Certified preset |
|---|---|---|---|---|
| `chromatic_aberration` | `amount` | **pixels** of channel offset | 2 | `fx-chromatic` 6 |
| `glitch` | `amount` | 0–1 factor: wave 2.5% of the frame, ±8 px chromatic, 12% noise | 0.35 | `fx-glitch` 0.45 |
| `bloom` | `radius` / `intensity` | px / factor | 12 / 0.35 | `fx-bloom` 40 / 1.1 |
| `bloom` | `threshold` | luma gate 0–1 (default 0.8) | — | `fx-bloom` 0.7 |
| `glow` | `radius` / `intensity` | px / factor | 8 / 0.15 | `fx-glow` 48 / 1.2 |
| `noise` | `amount` | 0–1 | 0.02 | `fx-noise` 0.35 |
| `vignette` | `amount` | 0–1 | 0.05 | `fx-vignette` 0.35 |
| `gaussian_blur` | `radius` | px | 1 | `fx-blur` 14 |
| `mosaic` | `block_size` | px | 2 | `fx-mosaic` 28 |
| `scanlines` | `amount` / `wavelength` | factor / fraction of frame height | 0.10 / outside 0.010–0.050 | `fx-scanlines` 0.18 / 0.025 |
| `sharpen` | `amount` | factor | 0.2 | `fx-sharpen` 1.5 |
| `halftone` | `size` / `amount` | px / factor | 2 / 0.05 | `fx-halftone` 8 / 0.8 |
| `lens_distortion` | `curvature` / `scale` | factor / ratio | 0.02 / 0.02 from 1.0 | `fx-fisheye` −0.35 / 1.08 |
| `black_and_white` | `amount` | 0–1 | 0.1 | `fx-black-white` 1.0 |
| `banded_grain` | `intensity` | factor | 0.2 | `fx-grain` 0.4 |
| `retro_tv` | `amount` | 0–1 | 0.15 | `fx-crt` 0.6 |
| `film_halation` | `intensity` | factor | 0.3 | — (not native) |
| `anamorphic_streak` | `intensity` | factor | 0.3 | `fx-anamorphic` 1.2 |
| `radial_blur` | `amount` | factor | 0.2 | `fx-radial-blur` 4 |
| `bulge` | `amount` | −1..1 | 0.05 | `fx-bulge` 0.35 |
| `echo` | `amount` | 0–1 | 0.05 | — (not native) |
| `twirl` | `angle` | degrees | 5 | `fx-twirl` 90 |
| `ripple` | `amount` | 0–1 | 0.05 | `fx-ripple` 0.3 |
| `grid` | `opacity` | 0–1 | 0.03 | `grid-lines` 0.18 |

The floors live in `internal/kernel/script/effect_perceptibility.go`; the
certified presets are tested against them, so a preset never warns.

Scanlines also accept a named `preset` instead of explicit numbers —
`crt_subtle` (amount 0.12, wavelength 0.020), `crt_visible` (0.18, 0.025) or
`crt_strong` (0.24, 0.030). The preset is expanded during normalization, so
the renderer sees the same numeric fields; `preset` with `amount` or
`wavelength` is rejected with `EFFECT_PRESET_CONFLICT`. Any legal but
invisible scanline combination (amount < 0.10 or wavelength outside
0.010–0.050) emits an `EFFECT_NEARLY_INVISIBLE` submit warning rather than a
blocking error. Effects decorate the photographic surface
only — never captions or plates — and are honored by standalone images,
composites and entity cards.
`grid` is the image counterpart of `output.render.grid` and needs **no**
backdrop: it draws for the image's lifetime and accepts `scope`
(`full_canvas`/`foreground`). It is one layer per item: on a composite the
grid is emitted once for the whole card, never once per member. The backdrop
grid below accepts the same `scope` (default `full_canvas`, `foreground`
confines it to the card). For a **standalone** image only, `backdrop`
reuses the same asset as a softly blurred full-canvas background and may add a
light canvas grid:

```json
"overlay_style": {"image": {
  "bounded": true, "fit": "contain",
  "effects": [
    {"type": "vignette", "amount": 0.22, "radius": 0.8, "softness": 0.55},
    {"type": "noise", "amount": 0.05, "size": 1.2, "seed": 11, "animated": true}
  ],
  "grid": {"scope": "foreground", "style": "lines", "color": "#7FA8C8",
    "spacing_px": 96, "line_width_px": 1, "opacity": 0.12},
  "backdrop": {"zoom": 1.15, "blur_px": 18,
    "grid": {"style": "lines", "color": "#7FA8C8", "spacing_px": 120,
      "line_width_px": 1, "opacity": 0.1}},
  "glow": {"radius": 24, "intensity": 0.25, "color": "#FFFFFF"},
  "shadow": {"enabled": true, "color": "#000000", "opacity": 0.6,
    "blur": 10, "offset": [0, 6]}
}}
```

Grid geometry is closed: `style` is `lines` or `dots`; use `line_width_px`
(`0.25..32`) for lines or `dot_radius_px` (`0.5..64`) for dots. `spacing_px`
is `4..512`, `opacity` is `0..1`, and `enabled:false` disables the grid while
keeping the blurred backdrop. `backdrop` is ignored for composites and groups,
which keep independent per-layer frames.

The standalone `overlay_style.image.grid` block uses the same closed geometry
but its `enabled:false` is an explicit off switch, and omitted keys keep the
renderer defaults (lines, `#7FA8C8`, 96 px spacing). Use it when you want the
grid without the blurred backdrop treatment.

`overlay_images` pins explicit stills to a scene. Each pin may carry one
chosen cue; it replaces the deterministic random cue for that image and is
resolved through the same audio asset registry as `audio.sound_effects`:

```json
"overlay_images": [{
  "scene_id": "scene-1", "asset_id": "context-portrait-1",
  "local_path": "/cache/context-portrait-1.png", "sha256": "<64 hex>",
  "mime_type": "image/png",
  "sound_effect": {"asset_id": "whoosh", "gain_db": -18, "duration_ms": 250}
}]
```

`asset_id` accepts any effect id from the indexed library (see
`ops/jobs/sfx_index.json`; refresh it with `bin/admin index-sound-effects-drive
-apply`). `gain_db` is `-96..24`; `duration_ms` is optional, capped at 60 s and
clamped to the image's visible window. The cue fires **once at the start of the
clip**: an image chain is one clip, so its internal segment boundaries never
repeat the effect. Within a scene, cues attach to that scene's image items in
declaration order and start-time order; a scene that declares more cues than
image items fails the run rather than dropping a cue.

A pin may also carry `style`, the same image style block as
`overlay_style.image` (border, stroke, shadow, glow, radius, fit, `effects`,
`grid`, `backdrop`). It overrides the run-level style for the image that pin
produces only — every field the pin leaves unset keeps the run-level value,
and a declared `effects` stack replaces the run-level one instead of adding to
it:

```json
"overlay_images": [{
  "scene_id": "scene-1", "asset_id": "context-portrait-1",
  "local_path": "/cache/context-portrait-1.png", "sha256": "<64 hex>",
  "sound_effect": {"asset_id": "whoosh", "gain_db": -18},
  "style": {
    "border": {"width": 4, "color": "#22D3EE", "radius": 18},
    "grid": {"enabled": false},
    "effects": [{"type": "vignette", "amount": 0.3}]
  }
}]
```

The pin style follows the same positional rule as the cue: within a scene the
pins attach to that scene's image items in declaration order and start-time
order, and a scene that declares more styled pins than image items fails the
run. `style` requires `scene_id` (the style is bound to the image that scene
produces).

For source video clips rendered by Chronon, `output.render` accepts the clip
card controls plus native effects and a procedural grid:

```json
"output": {"render": {
  "enabled": true,
  "background": {"mode": "blur_source", "blur_px": 28, "zoom": 1.1},
  "foreground_scale_percent": 75,
  "watermark": {"enabled": true, "text": "VeloxEditing",
    "position": "top_right", "opacity": 0.72, "margin_px": 36,
    "style": {"font": "inter_bold", "font_size_px": 36,
      "color": "#FFFFFF", "stroke": {"color": "#101820", "width": 2},
      "shadow": {"color": "#000000", "opacity": 0.65, "blur_px": 8, "offset_y": 3}}},
  "source_frame": {
    "border": {"width_px": 8, "color": "#EDEDED", "radius_px": 28},
    "shadow": {"color": "#101820", "opacity": 0.8, "blur_px": 24, "offset_y_px": 10},
    "stroke": {"width_px": 2, "color": "#FFFFFF"},
    "clip_radius_px": 20
  },
  "effects": [{"type": "glow", "radius": 18, "intensity": 0.2}],
  "grid": {"scope": "foreground", "style": "lines", "spacing_px": 96, "line_width_px": 1,
    "color": "#7FA8C8", "opacity": 0.08},
  "subtitles": {"enabled": true, "mode": "burn", "style": {
    "font": "inter", "font_size_px": 56, "color": "#FFD400",
    "stroke": {"color": "#000000", "width": 4},
    "shadow": {"color": "#000000", "opacity": 0.8, "blur_px": 10, "offset_y": 4},
    "background": {"color": "#000000", "opacity": 0.65, "radius": 12, "padding": [14, 8]}
  }}
}}
```

`foreground_scale_percent` bounds the foreground clip inside the canvas;
`source_frame` controls its border, shadow, stroke and rounded corners.
`watermark` can be text, an image `asset_id`, or both. `position` accepts
`top_left`, `top_right`, `center`, `bottom_left`, or `bottom_right`; `margin_px`
sets its inset, `opacity` accepts 0..1, and `style` sets font, size, color,
stroke, shadow and transition. Style width/height/scale can set a precise
watermark box. The watermark travels in the same sealed Chronon render plan.
`background.mode` is `none`, `blur_source`, or `asset` (with `asset_id` for an
asset). For `blur_source`, `background.blur_px` sets the gaussian radius of the
derived plate (6–48 px, default 24) and `background.zoom` scales it (1–10×,
default 1 = cover). An omitted (zero) value keeps the renderer default. Both are
rejected on `none`/`asset`, which carry no derived plate, and both participate
in the render fingerprint. They travel all the way into the sealed clip.render
plan (`CompileInput.BackgroundBlurPX/BackgroundZoom`); the mode gate and the
numeric bounds are enforced when the localized render is planned, by
`cliprender.ValidateBackgroundTreatment` — one validator for script.generate and
clip.render alike. `effects` uses the
closed Chronon effect allowlist from
`POST /api/clips/render`; `grid.scope` may be `full_canvas` (the default) or
`foreground`, which confines it to the scaled source clip. Subtitle `font`, `color`, `stroke`, `shadow` and
`background` use the `VideoVisualStyleSpec` contract. `font` selects the burned
caption face from `montserrat`, `poppins`, `inter`, `inter_bold`, `manrope`,
`dm_sans`, `instrument_sans`, `plus_jakarta_sans`, `sora`, `space_grotesk`,
`outfit`, `urbanist`, `bricolage_grotesque`, `playfair_display_italic`,
`google_sans`, `changa_one`, `dm_serif_display`, `dm_serif_display_italic`,
`sf_pro_display`, `dejavu_sans`, `oswald`, `abril_fatface`; `_`, `-` and case
are folded, so `inter_bold` and `Inter Bold` are the same face. An unsupported
family fails before the render instead of silently falling back to Montserrat.
The optional
`background` block paints the classic rounded caption plate behind the text:
`color` defaults to `#000000`, `opacity` to `0.65`, `radius` to `12` px and
`padding` to `[14,8]` px. It hugs each subtitle cue (it does not paint a
full-width bar) and also applies to a text watermark. `opacity` **is** the
strength of the plate: `0.35–0.5` is a light plate that keeps the footage
visible, `0.65` is the default, `0.85–1.0` is a solid plate for maximum
contrast. A red plate with white text of medium strength is
`"background": {"color": "#C81E1E", "opacity": 0.5}`. Any plate change is
render identity on both lanes (`clip.render` and the localized renders), so it
never reuses bytes drawn with the previous plate. Invalid effects, grid
geometry or plate values fail closed before rendering. These values participate
in the render fingerprint, so changed styling cannot reuse stale clip bytes.
Clip-only card, background, effect, grid and watermark settings are omitted
from stock-backed narration renders; stock assets are never updated or
replaced by these clip treatments.

For `script_params.segments[]` entries with `no_voiceover:true`,
`duration_ms` is optional. When omitted, the runner uses the selected clip's
canonical media duration; provide `duration_ms` only when an editorial trim is
intended. The fixed-media intro/outro playback policy still uses an explicit
source window.

`duration_ms` / `start_ms` on every editorial clip (`media_plan.intro`,
`media_plan.post_segments[]`, fixed intro/outro) follow ONE rule, enforced by
`ResolveClipPlaybackWindow` and by `/api/script/preflight`:

- `duration_ms: 0` (or omitted) means **the whole clip**: the catalog duration
  fills the window. No agent has to copy milliseconds by hand.
- `start_ms > 0` + `duration_ms > 0` is an **explicit trim**: it must fit inside
  the catalog duration (overflow of more than 250 ms is refused).
- `start_ms: 0` + `duration_ms > 0` is a **whole-clip window**: the declared
  duration must match the catalog within ±250 ms. A shorter whole clip is
  refused with `CLIP_DURATION_MISMATCH`; use `start_ms > 0` for a real trim.
- `media_plan.post_segments[]` requires a positive `duration_ms`: it becomes its
own audio scene before any asset is resolved, so there is no catalog duration
to borrow.

- `version` must be `3` (canonical) — see
  [Contract versions](#contract-versions). Historical V2 payloads must be
  converted offline before use.
  `items` must contain **at least one** entry.
- `preset` is one of `custom`, `with_images`, `full_media`, `catalog`,
  `search`, `batch`. An omitted/empty preset behaves like `custom`. Anything
  else is rejected at ingress: the earlier `"news"` value that 61 recorded job
  files carried never existed in the runtime and silently applied nothing.
- `docs` is **retired**: `docs.enabled=true` fails closed, and the block is
  omitted from every example. Document publication no longer exists.
- A single-item envelope maps to the unified `/generate` flow; multiple
  items map to batch generation.
- Every per-item block (`source`, `script_params`, `output`,
  `audio`, `media_plan`, `overlay_background`, `overlay_style`,
  `map_type`, `map_camera_animation`, `map_label_animation`,
  `map_presentation`, `map_animation`,
  `short_phrase_motion`,
  `image_motions`, `image_with_text_motions`, `entity_image_motions`,
  `phrase_motion_family`, `date_motion_family`, `animation_contract_version`,
  `animation_directives`, `animation_catalog_digest`,
  `random_light_leak_on_clip_start`, `random_light_leak_on_overlay_start`,
  `random_light_leak_on_overlay_end`,
  `max_phrase_overlays`,
  `video_metadata`, `intro`, `outro`) is optional unless its own
  validator says otherwise (`source` is required).

For documentary phrase highlights, set `phrase_motion_family` to
`documentary_highlighting_v1` (the planner receives its canonical
`documentary` selector). Preflight and the planner use the same registry family
membership, so a family with no compatible candidates is rejected before
generation. The 15 `doc_01`…`doc_15` IDs each keep their
own runtime treatment, including selective marker sweeps, red keyword impact,
mixed-font emphasis, underline, contrast focus, line reveal, scanner and dual
highlight. `documentary_highlighting_v1` selects only that documentary family.
Retired typewriter motions and the whole Brush line-treatment family are not
callable.
Long phrases (six words or more) rotate across Apple, documentary highlights,
and spatial 3D motions. Their family is filtered before the certified phrase
pool is walked, so the rotation does not collapse to the most numerous family.
Phrases shorter than six words always use the Short Phrases lane, including
phrases marked high priority. `animation_counts.short_important_phrase` and
`animation_counts.important_phrase` are UI preview hints, not runtime caps:
the runtime always walks the full compatible phrase pool. Dates, images, maps,
entities and metrics still honor their counts as window sizes. Retries with
the same job identity keep the same selection. Image motions are sampled
independently per image item.

`short_phrase_motion` pins one catalog animation for every 1-5-word phrase in
the run instead of rotating:

```json
"short_phrase_motion": "phrase_apple_clean_01_blur_soft_reveal"
```

A pin bypasses the registry's per-word buckets, `phrase_motion_family`
compatibility is still enforced, and neither the seeded rotation nor the
final duplicate-rotation pass may replace the pinned id. An unknown id, a
long-only id used as a short pin, or a word-count-specific short recipe is
rejected for a lane-wide pin unless every short phrase in the run has that
recipe's exact word count. Otherwise use a general short-phrase entrance.
Leave the field empty to keep the per-word rotation.
`modern_apple` remains available when a payload explicitly wants only that
style family.

### Choosing the animation per category

Every animated lane accepts an optional caller choice. **Omitting the field is
the default**: the runtime walks that lane's certified pool with the seeded
rotation (`motion_seed`, or the job identity when it is absent), so retries of
the same job stay byte-identical. An explicit choice replaces the rotation for
that lane; an unknown or lane-incompatible id fails closed at plan compilation.

| Lane | Payload field | Shape | Omitted means |
|---|---|---|---|
| Short phrases (1–5 words) | `short_phrase_motion` | one id | seeded per-word rotation; `phrase_motion_family` still applies |
| Dates (timeline date cards) | `date_motion_family` | `auto`, `date_v1`, `didone`, `typewriter` | full certified date pool (39 presets), seeded per card |
| Metrics (stat cards) | `metric_motion_family` | `auto`, `classic`, `didone`, `typewriter` | full certified metric pool, seeded per card |
| Single images without caption | `image_motions` | array of ids | certified automatic image pool, seeded per image |
| Images with caption | `image_with_text_motions` | array of ids | certified image-with-text pool, seeded per image |
| Entity images | `entity_image_motions` | array of ids | full certified entity-image catalog, seeded per card |
| Entity captions | `entity_caption_motions` | array of ids | certified automatic caption pool, seeded per card |
| Entity card composition | `entity_style_id` | `random`, a tag selector, or `01`..`25` | `random` (full 25-card registry) |
| Maps | `map_presentation.preset` / `.animation` / `.animation_pool` / `.style` / `.style_pool` | approved preset id, or a registered composition id or `random`; optional arrays restrict the draw; style is `chronon_editorial`, `esri_topo`, `esri_sat`, or `random` | seeded draw from the renderer-certified pools |

A one-element `image_motions`, `entity_image_motions`, or
`entity_caption_motions` array pins that lane to the single id; a longer array
rotates through it. `short_phrase_motion` is a scalar pin and takes precedence
over the seeded short-phrase rotation.
`map_presentation` cannot be mixed with the legacy `map_type`,
`map_camera_animation`, `map_label_animation` or `map_animation` fields: the
mixture fails closed instead of guessing a winner. Version 3 goes further and
rejects `map_type`, `map_camera_animation` and `map_label_animation` outright
(see [Contract versions](#contract-versions)); `map_animation` stays accepted
as the legacy composition lane.

### Map presets

`map_presentation.preset` selects one of the twelve approved Italy map
presets by its stable id. A preset is an alias for a composition + basemap
pair, not a second vocabulary: it is expanded before normalization, so the
resolved plan carries the composition in `animation` and the basemap in
`style`, and the render item carries the same id as `map_preset`.

| preset id | composition | basemap |
|---|---|---|
| `italia_atlante_continentale_turchia` | `continental_atlas` | `esri_sat` |
| `italia_mappa_storica_duisburg` | `historic_location_timeline` | `esri_sat` |
| `italia_scansione_satellitare_pavia` | `satellite_scan_reveal` | `esri_sat` |
| `italia_riempimento_tattico_gerusalemme` | `territory_tactical_fill` | `chronon_editorial` |
| `italia_editoriale_voxel` | `editorial_vox` | `chronon_editorial` |
| `italia_editoriale_paper_cutout` | `editorial_paper_cutout` | `chronon_editorial` |
| `italia_editoriale_radar_scuro` | `editorial_dark_radar` | `chronon_editorial` |
| `italia_editoriale_connessioni_ad_arco` | `editorial_connection_arc` | `chronon_editorial` |
| `italia_editoriale_isola_fluttuante` | `editorial_floating_island` | `chronon_editorial` |
| `italia_basemap_vettoriale_regionale` | `territory_flood_fill` | `chronon_editorial` |
| `italia_basemap_chiara` | `territory_glow_reveal` | `esri_topo` |
| `italia_basemap_regionale_toscana` | `territory_extrusion` | `chronon_editorial` |

```json
{
  "map_presentation": {
    "preset": "italia_basemap_vettoriale_regionale",
    "level": "municipality",
    "camera": "slow_approach"
  }
}
```

A preset composes with `camera`, `level`, `selection_mode`, pin grouping and
the other map knobs. It fails closed when the id is unknown, when `animation`
or `style` name a different treatment, and when an `animation_pool` or
`style_pool` excludes half of the preset pair. Preset ids in `animation`,
`selection_mode: "exact"` and `mode: "manual"` behave like any explicit
composition id. The five editorial presets keep their authored US bounds and
reject Italian pins; the remaining seven cover Italy.

`date_motion_family: "typewriter"` restricts date cards to the ten certified
`date_typewriter_*` presets. With `animation_counts.dates` omitted or set to
`10`, a run with at least ten date cards rotates all ten; a lower count keeps
the lane window that size. `didone` and `date_v1` select the other two date
families. Unknown families fail closed.
`metric_motion_family: "typewriter"` restricts stat cards to certified
`metric_typewriter_*` presets, including when the run contains a single metric.

Entity cards take `entity_image_motions` and `entity_caption_motions` through
the compile-path assignment.

```json
{
  "short_phrase_motion": "phrase_apple_clean_01_blur_soft_reveal",
  "date_motion_family": "typewriter",
  "image_motions": ["image_fade_reveal"],
  "image_with_text_motions": ["image_fade_reveal"],
  "entity_image_motions": ["image_scale_reveal"],
  "entity_style_id": "camera",
  "map_presentation": {
    "animation": "random",
    "animation_pool": ["continental_atlas", "territory_tactical_fill", "radar_location_reveal"],
    "style": "random",
    "style_pool": ["chronon_editorial", "esri_topo", "esri_sat"],
    "camera": "slow_approach",
    "country_feature": "Germany",
    "timeline_label": "AUGUST 2007"
  }
}
```

`animation` chooses the map composition and `style` chooses the underlying
basemap independently. Both pools accept only registered choices certified by
the active native renderer; unknown ids fail before rendering. The current
registry contains the 22 servable ChrononPlugin composition ids. Sixteen can
be drawn automatically. `historic_location_timeline` is exact-only because it
needs extra data. The five authored editorial scenes are also exact-only and
enforce their Indiana/US geography. There are three renderer-backed basemaps.
`country_feature` and `timeline_label` let an exact historical timeline carry
its required data. `continental_atlas` can infer Italy from a grounded Italian
pin; other countries must be named explicitly. Editorial scenes require the
`chronon_editorial` basemap and reject pins outside authored bounds. The
connection-arc scene depicts a fixed Indianapolis–Washington route, so it
cannot be used for unrelated routes.

The `random` literal is accepted only where a field documents it
(`map_presentation`, `entity_style_id`); for the phrase and image fields leave
the field out instead of sending `random`.

Ops payloads can be filled from a uniform CLI:

```bash
python3 ops/tools/apply_animation_choices.py payload.json \
  --short-phrase-motion phrase_apple_clean_01_blur_soft_reveal \
  --long-phrase-motion phrase_apple_clean_26_opacity_depth_push \
  --date-motion-family typewriter \
  --image-motions image_fade_reveal \
  --image-with-text-motions image_fade_reveal \
  --entity-style-id camera \
  --out payload-animations.json
```

Only the flags passed are written; unset categories keep the seeded random
pool.

`script_params.segments[].extract_entities` optionally overrides the
item-wide `output.extract_entities` tri-state for that scene. Omitted or
`"default"` inherits the run value; `"enabled"` explicitly extracts entities
for that segment (including when the run value is disabled), while
`"disabled"` skips its source/translated NLP, provider search, materialization,
and entity overlays. Boolean inputs are accepted for compatibility and are
normalized to the canonical `"enabled"` / `"disabled"` values. Unknown strings
fail validation.

```json
{
  "version": 3,
  "items": [{
    "source": { "type": "text", "topic": "..." },
    "script_params": { "segments": [
      {"id":"scene-1", "topic":"person scene", "extract_entities":"enabled"},
      {"id":"scene-2", "topic":"non-person scene", "extract_entities":"disabled"}
    ]},
    "output": {"extract_entities":"disabled"}
  }]
}
```

The segment toggle is an override rather than a second NLP category selector;
all extractions that run still obey `media_plan.extraction.include` and its
limits. Segment order/IDs remain part of the content fingerprint, including
the override values.

Visual overlay categories can also be selected with the item-level
`overlay_categories` map and overridden per script segment. Supported keys are
`phrases`, `images`, `numbers`, `quotes`, `brand_text`, `maps`, `charts`,
`recaps`, `titles`, and `bullets`; values are `default`, `enabled`, or
`disabled`. Per-scene values inherit the item setting when omitted or
`default`; with no item setting the existing runtime defaults apply. Segment
matching uses an explicit scene ID first, then its position when the segment
has no ID (or the same ID as the generated scene).

`phrases=disabled` disables overlays classified as `phrases`, including
`phrase-chain` items. It does not disable the separate `bullets` and `titles`
categories: a text-shaped overlay with editorial role `scene_bullet` remains
controlled by `bullets`, and one with role `scene_title` remains controlled by
`titles`. Quotes, numbers, entities, maps, charts, recaps, images, and brand
text also follow their own category switches. The visual form of an overlay
does not change its category; the editorial role does.

### Editorial composition opt-in

Planner-generated micro-summary compositions are preserved for audit but are
not sent to the renderer by default. Set `enable_editorial_compositions` on an
item to opt that render into the certified progressive summary group:

```json
{
  "version": 3,
  "items": [{
    "source": { "type": "text", "topic": "..." },
    "enable_editorial_compositions": true
  }]
}
```

When enabled, RenderingGen accepts the current `summary` + `progressive`
composition shape, verifies the scene window and every source point, then
lowers the phrases into `progressive_reveal`. Unsupported composition kinds
fail closed. This flag does not turn on charts, chapters, date attachments, or
map photo callouts; those retain their own explicit selectors and are listed
with their current activation status in
[`editorial-composition-groups.md`](editorial-composition-groups.md).

### Editorial enrichment compute opt-out

`disable_editorial_enrichment` (item-level, default `false`) skips the Rust
editorial enrichment batch for that item: phrase impact, scene highlights and
the semantic production plan.

```json
{
  "version": 3,
  "items": [{
    "source": { "type": "text", "topic": "..." },
    "disable_editorial_enrichment": true
  }]
}
```

It is a **compute** switch, not a projection switch: `disable_editorial_overlays`
still decides whether the automatic scene_title/scene_bullet cards are drawn.
The two are independent, but a run that skips the batch has no scene highlights,
so no editorial card can be projected either.

Measured cost on the De Gennaro/Contorno jobs (2026-12-04): the batch takes 14 s
(Saviano rerun) up to 126 s (5-scene Albano story), and it is the input of the
`semantic search batch` (7-83 s), which is skipped as well because
`semanticplan.ExecuteBatch` exits when there is no `SemanticProductionPlan`.
The skip still seals the certified empty `editorial` section the plan schema
requires, so the job stays valid and the log records the trade.

### Source and intro compatibility

These intro fields have different jobs and are not interchangeable:

| Payload field | Purpose | Compatible source shape |
|---|---|---|
| `items[].intro` | Fixed, non-narrated clip section with `clip_ids` and original-clip or silence playback. | Clip-bearing source (`clips`, `catalog`, `search`, `curate`) or `stock_only`. |
| `items[].media_plan.intro` | Visual timeline slot (`mode`, optional ordered `clips`, duration/candidate limits). Manual clips can precede generated narrative scenes. | Also works with `source.type=text`; it does not turn the source into a clip-only script. |
| `items[].overlay_categories` | Defaults for scene overlays such as images, maps and phrases; segments may override them. | Any source, subject to the scene and final-job constraints below. |

For `source.type=clips`, bind every `kind=narration` segment to its own
`clip_ids`; root `source.clip_ids` does not give a generated narration segment
scene ownership. A clip-only `final_job` cannot fulfill
`overlay_categories.images=enabled`, because final-job image overlays are
compiled only for narrative scenes. Use `source.type=text` with narrative
segments and `media_plan.intro` when the final job needs both intro clips and
image/map overlays.

`map_type` selects one basemap for the run. It is a version-2 spelling:
version 3 rejects it in favour of `map_presentation.style`. The single map
renderer is the
native renderer of ChrononPlugin (the Python renderer is retired), which
draws three renderer-backed basemaps:

- `chronon_editorial` (aliases `chronon`, `editorial`, `classic`) — the
  certified editorial look; `applyMapPresentationToItems` writes it as the
  concrete default when the field is omitted.
- `esri_topo` (aliases `modern`, `modern_map_1`, `modernmap1`, `topo`,
  `terrain`) — the Esri World Topo tile pyramid.
- `esri_sat` (alias `satellite`) — the Esri World Imagery tile pyramid.
- `random` — a seeded draw over the three servable styles; never a decorative
  canvas.

`roadmap` still maps to the retired `esri_light` style and is rejected by name;
unknown styles fail closed.

`map_camera_animation` currently allows only `slow_approach`; omission and
`random` resolve to that deterministic camera move. `map_label_animation` is
fixed to `none` because retained maps draw their own text. The legacy
`map_animation` compatibility vocabulary has ten ids: six Saudi/Middle East
scenes (`ed_saudi_base`, `ed_iran_glow`, `ed_yemen_fill`, `ed_yemen_markers`,
`ed_hormuz_routes`, `ed_mocha_tactical`), three ordinary glow maps
(`region_zoom`, `pulse_marker`, `spotlight`), and `slow_approach`.
`map_animation` accepts those nine compositions as its vocabulary and fails
closed on other IDs — but the native renderer serves the certified **base
flyover only** for that legacy path until each composed family lands its parity
gate. New payloads should use `map_presentation.animation`, whose registry
contains the 22 servable composition ids above. An explicitly
requested composition therefore fails closed with a typed error naming the
unported family (never approximated); omission and `random` resolve to the
base flyover: one anchor, the `slow_approach` dive, every grounded place
presented.

`image_motions` and `entity_image_motions` accept arrays of certified animation
IDs and rotate through the requested pool. Phrase motion is selected by the
planner from the registry's per-word buckets (or a `short_phrase_motion` pin, or
an explicit `motion_id`); the removed `phrase_motions` array is no longer part
of the payload contract. Omit an array to use the existing seeded per-overlay
rotation.

Nearby overlay items in the same scene are fused into one chain overlay when
they overlap or have no more than five seconds of empty timeline between them.
Chains retain each segment's own text/image/map content and selected motion;
`animation_counts.chain_gap_ms` can lower the maximum gap and
`animation_counts.chain_disabled: 1` opts out. The handoff between fused
segments is `animation_counts.chain_handoff_ms` (default `400`, clamped to
`0..2000`); `0` makes the segments abut. An automatic chain carries at
most **ten segments**: `animation_counts.chain_max_segments` lowers that bound
(values below two are floored to two) and can never raise it. RenderingGen
lowers the chain as one overlay render instead of one MP4 per member. A run
that would spill past the scene end is trimmed to the segments that start
inside the scene instead of being dropped whole.

`animation_counts.chain_mode_cumulative: 1` opts into cumulative composition
for compatible same-scene items across different editorial groups. Each item
keeps its authored start time, duration, preset and motion; the settled visual
result of the previous item becomes a transparent PNG backdrop with a 12 px
Gaussian blur, while the new item enters in the foreground. This mode applies
to the existing `image_chain`, `phrase_chain` and `mixed_chain` contracts; it
does not create combined presets or templates. Omission or `0` keeps the
existing sequential handoff behavior. The cumulative chain remains bounded by
`chain_gap_ms` and `chain_max_segments`; a fully opaque captured frame fails
closed so it cannot replace the live video background.

`animation_counts.chain_camera` selects the run-level choreography for
**image** chains: `1` right, `2` left, `3` down, `4` up. It writes the
certified `image_group_camera_pan_*` motion onto the chain's `chain_camera`
parameter, where the images sit on one strip and the camera travels so each
image reaches the centre at its segment start; the per-segment entrance and
the `fly_under_fade` handoff are not applied. `0` or omission keeps the legacy
per-segment `fly_under_fade` handoff. Out-of-range values fall back to the
legacy handoff; the knob never affects text or mixed chains. Cumulative image
chains keep each segment's own motion and ignore this run-level camera knob.

Use `animation_directives` with `animation_contract_version: 2` for the
canonical typed selection contract. Each entry requires `scope`, `scene_ref`
and `target` (`important_phrase`, `entity_image`, `caption`, `image`,
`map_camera`, `map_composition`, `map_label`, `date`, or `metric`); `mode` is
`auto`, `prefer`, or `exact`, and `exact` requires a non-empty `motion_id`.
`family` and `params` are optional. The compile boundary validates the
directives fail-closed and stamps the resolution provenance; an exact choice is
never silently replaced. The legacy `animation_policies` field is retired: a
non-empty value is rejected with an explicit error, so callers must migrate.
Historical plans that already carry the legacy wire remain readable by
RenderingGen.

An exact timeline sequence uses `chain_sequence_id` plus a zero-based,
contiguous `sequence_index` on each `mode: "exact"` member. All members must
name one scene and unique visible content. The planner reserves those members
before proximity coalescing; the final plan seal rejects a missing, reordered,
or substituted member. This requests an ordered chain only for items already
grounded in the plan; it does not invent an event or move a date between scenes.

`random_light_leak_on_clip_start: true` adds a short certified light-leak
overlay centred on each real video cut (synthetic freeze tails are skipped), so
half of it plays over the outgoing clip's last frames and half over the
incoming clip's first frames. The overlay is an insert: the timeline duration
is unchanged, so no spoken frame moves. `random_light_leak_on_overlay_start:
true` adds the same certified accent at each overlay item start, so a phrase or
photo enters on a light leak; `random_light_leak_on_overlay_end: true` adds the
exit twin, anchored so the leak ends with the overlay's last visible frame
(never past the sealed audio). Both accents are capped at **1.0 s** by the
shared `media-constants-v1` light-leak cap, so an exit leak always covers at
most the last second of the clip or overlay. Light leaks on image overlays can be selected with an `image` motion
directive and a `lightleak_*` motion ID. Pair clip-start accents with
`audio.random_sfx_on_clip_start` for a deterministic random cue at every real
clip start, or pin a chosen effect per clip with
`audio.clip_start_sound_effects`. The cue is keyed by `clip_id`, fires once at
that clip's start, and may target body, intro, or outro clips; explicit cues
win over the random lane, which then covers the remaining clips. Omitted
`gain_db` and `duration_ms` use the editorial `-6 dB` and `250 ms` defaults.
Every entrance cue — clip start, overlay entrance/exit and `overlay_group_sfx`
— is capped at **300 ms** (0.3 s), the same length as the default overlay cue;
a longer `duration_ms` fails at ingress instead of running under the spoken
line. A `clip_id` not declared in source, segments,
intro, or outro fails at ingress.

```json
"audio": {
  "clip_start_sound_effects": [
    {"clip_id": "clip-1", "asset_id": "whoosh1", "gain_db": -6, "duration_ms": 250}
  ]
}
```

Image overlay SFX are chosen per image with `overlay_images[].sound_effect`,
while `audio.random_sfx_on_image_overlay` remains the deterministic random
fallback for image and entity-image cards the payload leaves unclaimed. The
image lane does not apply to phrase, map, chart, number, or other overlay
kinds. Random lanes select from the
indexed effect families (`whoosh`, `transition`, `impact`, `riser`, `foley`,
`photo`, `ui`) in `ops/jobs/sfx_index.json`, so a run no longer repeats the
same three whooshes;
the selection is content-addressed, therefore a retry picks the same cue. An
unindexed deployment keeps the built-in whoosh aliases as the fallback.
`audio.random_sfx_on_phrase_overlay` adds one deterministic cue at each phrase
overlay start, including each text segment in a fused phrase chain. It remains
opt-in and uses the same indexed pool and built-in fallback. `random_image_effects: true` is the
visual counterpart: each image overlay gets one deterministic yes/no draw and,
when it says yes, one light EffectsPack-derived treatment (native effect type,
light parameters, per-image grain seed) attached as that image's `effects`
stack. An image that already declares `effects` — through
`overlay_style.image.effects` or a pin `style.effects` — is left untouched, and
re-deriving the same plan replays the same decorations.

For per-animation-group control, use `audio.overlay_group_sfx`. Supported groups
are `images`, `phrases`, `dates`, `numbers`, `maps`, `entities`, `charts`, and
`clips`; `default` supplies the fallback policy for groups omitted from the
object. This list is not restated per reader: it is the single vocabulary in
`internal/kernel/script/sfx_vocabulary.go` (`SFXGroup`), which both the payload
validation and the overlay projection read, so a group cannot be accepted here
and silently dropped there. If no group/default policy is supplied, the existing random image,
phrase, and clip-start flags remain the fallback. An explicit `none` disables
that group. Group policies take precedence over the legacy flags, while an
individual `overlay_images[].sound_effect` or `clip_start_sound_effects` pin
takes precedence over its group policy.

`mode` is `none`, `random`, or `fixed`. Random selection is deterministic and
may be restricted to `whoosh`, `transition`, `impact`, `riser`, `foley`,
`photo`, or `ui` (the `SFXFamily` vocabulary in `internal/kernel/script/sfx_vocabulary.go`).
A family the deployment has not indexed yet does not silence the group: the
cue falls back to the whole indexed editorial pool (and to the built-in whoosh
aliases when that pool is empty), and the run logs a warning naming the family.
Fixed mode requires `asset_id`. `gain_db` and
`duration_ms` are optional; an overlay cue defaults to the canonical SFX level
(-10 dB, the kernel's `SoundEffectGainDB`) and to **300 ms** (the 0.3 s entrance
policy, capped by `MaxEntranceSFXDurationMS`), clamped to the item's visible
window and to the resolved file's own duration; a clip-start cue defaults to
-6 dB / 250 ms.

### Per-cut effects (`items[].clip_effects`)

The optional `clip_effects` block addresses the two cut channels independently.
It is the CF-04 contract implemented in `internal/kernel/script/clip_effects.go`
and selected against the real visual cuts recovered from `resolved_scenes`
(`internal/capabilities/scripts/audio/clip_start_sfx_projection.go`), so an
audio-only master never loses its SFX just because the timeline carries no video
segments. Omitting the block preserves the legacy flags byte-for-byte.

~~~json
{
  "clip_effects": {
    "seed": "episode-02-variant-B",
    "include_first": true,
    "sfx": {
      "enabled": true, "mode": "random", "probability": 1,
      "asset_ids": ["whoosh1", "whoosh2"],
      "min_ms": 100, "max_ms": 1000, "gain_db": -6, "fade_out_ms": 40
    },
    "transition": {
      "enabled": true, "mode": "random", "probability": 1,
      "types": ["light_leak", "flash", "dip_to_black"],
      "motion_ids": ["lightleak_anamorphic_pass", "lightleak_bokeh_pass"],
      "min_ms": 200, "max_ms": 1000
    },
    "overrides": [
      {"scene_id": "intro", "placement_index": 0,
       "sfx": {"enabled": true, "mode": "fixed", "asset_ids": ["whoosh1"], "duration_ms": 400},
       "transition": {"enabled": false}}
    ]
  }
}
~~~

`mode=fixed` requires exactly one certified id, `mode=random` draws only from
the listed ids; a payload id outside the certified catalog is rejected instead
of silently falling back to another effect. `probability=1` covers every real
cut; a lower value draws on which cuts to act. Sound and image use independent
seeds, so changing an SFX never reshuffles the light leaks. A retry with the
same seed replays the same choices, a new seed produces a new variant. SFX
durations are adaptive within 100–1000 ms (never crossing the next cut);
light-leak durations are validated within 200–1000 ms. The supported transition
`types` are the closed set `light_leak`, `flash`, and `dip_to_black`. `flash`
(white peak) and `dip_to_black` (black peak) are asset-less full-canvas
overlays lowered as `CLIP_TRANSITION` shape layers with an opacity envelope;
`motion_ids` applies only to the `light_leak` family. An unknown type is
rejected at ingress. The narrowed motion subset, the independent seed, the
duration window and the family list travel to the overlay compiler in
`light_leak_motions`, `light_leak_seed`, `light_leak_min_ms`,
`light_leak_max_ms` and `clip_transition_types`, e il planner Rust li usa per
una scelta deterministica per taglio entro la finestra 200-1000 ms.

`sfx.fade_out_ms` is optional (0–1000 ms, default 40 ms, explicit 0 disables
it). It is clamped to one third of the cue and compiled as canonical SFX-track
automation (5 ms attack, release up to half the cue), so the release shape is
audible in the decoded master and auditable in the plan. The receipt records
`sfx_fade_out_us` per cut.

At the final-job boundary `clip_effects_receipt` records, per cut, whether the
channel was disabled, excluded, planned, rendered or impossible, and it blocks
delivery when a mandatory cue is absent from the compiled audio plan, when the
overlay plan is empty despite a requested transition, or when the A/V drift
exceeds one 24fps frame. Frame-level A/B proof (decoded PCM and frames with and
without effects) is a separate certification step and is not claimed by the
receipt alone. When the final audio has a local path, `CertifyClipEffectsAudio`
also decodes each SFX window with ffmpeg/astats and compares its RMS against
the pre-cut bed; a mandatory cue that is not above −55 dBFS and at least 2 dB
above the bed blocks delivery. `CertifyClipEffectsVisual` does the same for
light leaks with ffmpeg/signalstats: the decoded frames at the cut must differ
by at least 2 YUV luma units from the neighbouring frames or delivery fails.

`items[].clip_silence_edges` is the optional source-side silence policy
(`off|report|edges`, `threshold_db`, `min_ms`, `margin_ms`, `clip_ids`).
`report` measures edge silence on the original clip channel before BGM and
ducking and attaches a proposal without changing any source window; `edges`
proposes a margin-preserving trim only for leading/trailing silence. Internal
pauses are preserved in both modes.

For `edges`, the caller can supply the already-trimmed asset directly. This is
the supported small-change path: no audio is retimed after the mux, the whole
replacement asset is consumed, and the scene timeline is sealed to its declared
`duration_us`. The replacement must be a certified media asset and its audio
certificate must use the same `asset_id`.

```json
{
  "clip_silence_edges": {
    "mode": "edges",
    "threshold_db": -45,
    "min_ms": 350,
    "margin_ms": 100,
    "trimmed_sources": {
      "original_clip_asset_id": {
        "asset_id": "pretrimmed_clip_asset_id",
        "duration_us": 11250000
      }
    }
  }
}
```

Declarations that do not match a scene clip, that use `off|report`, or that
carry a non-positive duration fail the payload. `applied_trimmed_sources` in the
result records the swap per scene.

```json
"audio": {
  "overlay_group_sfx": {
    "default": {"mode": "none"},
    "images": {"mode": "fixed", "asset_id": "sfx_asset_id", "gain_db": -16, "duration_ms": 400},
    "phrases": {"mode": "random", "family": "transition", "gain_db": -10}
  }
}
```

```json
{
  "animation_contract_version": 2,
  "animation_directives": [
    {"scope":"element", "scene_ref":"scene-1", "target":"important_phrase", "mode":"exact", "motion_id":"phrase_apple_clean_01_blur_soft_reveal"},
    {"scope":"element", "scene_ref":"scene-1", "target":"image", "mode":"prefer", "motion_id":"image_focus_reveal"},
    {"scope":"element", "scene_ref":"scene-1", "target":"caption", "mode":"auto"}
  ]
}
```

`max_phrase_overlays` requests the **run-level ceiling** for grounded phrase
overlays. Zero or omission keeps the certified default of five. Positive values
may lower or raise that default, but the runtime clamps the effective ceiling to
**150 phrases per run** (`overlays.MaxPhraseOverlaysHardLimit`; the old "15" in
this page was stale). Candidates are deduplicated and ranked before admission,
so the highest-ranked 50 survive an oversized request; the effective limit is
reported in `phrase_overlay_budget.requested_phrase_overlays`. A request above
the hard limit is reported by `payloadlint` because the clamp is silent. The
image ceiling is unaffected.

`min_visual_moments_per_scene` is optional. When positive, the editorial gate
counts each plan item and expands every chain into its visible segments; every
scene ID, including scenes with no planned overlays, must meet the threshold.
The gate report includes `visual_moments_per_scene`, and `strict` policy refuses
the render if any scene is below the requested minimum. Zero or omission leaves
the density criterion disabled for jobs without a per-scene target.

`editorial_gate_policy` accepts `warn`, `strict`, or `repair_then_warn` for the
job. `strict` and `repair_then_warn` upgrade the server's warning policy;
`repair_then_warn` runs the same deterministic gap repair as `strict` but
publishes the residual violations instead of aborting the render. A per-job
value can never weaken an operator-enforced `strict` policy. Invalid values fail
closed as strict. The same policy applies to editorial duration, original-clip
audio share, clip placement count, epilogue duration, and declared epilogue or
bridge word budgets: `warn` (the default) reports them in preflight/runtime
warnings and continues, while `strict` blocks the payload or compiled plan.
Technical media checks such as missing files, invalid windows, and failed
certificates remain fail-closed under either policy.

`editorial_acceptance_profile: "documentary.v1"` adds sealed-plan checks for
at least two visible important-phrase leaves, no chapter or bullet leaves, one
font family across visible text, and at least two distinct entity-image
SHA-256 digests. Its report identifies `evidence_stage: "sealed_plan"`; this is
pre-render evidence and does not certify the decoded final MP4 or its Drive
copy. Unknown profile IDs fail closed.

`max_overlays_per_scene` caps selected overlay items in each scene before
composition. For example, `2` retains at most two items per scene. Nearby
survivors can be fused by the animation-chain runtime; set
`animation_counts.chain_max_segments` (2..10) to bound each chain. The chain
hands off with `fly_under_fade`, which dips the framing down before revealing
the next segment; `chain_handoff_ms` sets the gap (default `400`, `0` for
adjacent segments). Omission or zero keeps the existing scene policy.

Entity image cards are admitted one identity at a time: each admitted entity
yields at most one standalone `entity_image` item with one verified asset.
Nearby **captioned** entity cards may be fused into an `image_chain` with one
segment per image; a chain is not a composite and keeps each image's own motion
and asset identity. Plain contextual photos stay standalone (the renderer would
lower chain image segments as a simultaneous deck), and a chain carries at most
ten segments. Multi-layer composites are produced only from explicitly authored
`MultiEntityGroups`, never inferred from nearby mentions. Every entity card's
duration follows the spoken mention dynamically (mention + 0.5 s hold, clamped
to 1–5 s). See `docs/operations/entity-overlay-composition.md` for the full
contract.

```json
{
  "version": 3,
  "items": [{ "source": { "type": "text", "topic": "..." }, "max_phrase_overlays": 12 }]
}
```

```json
{
  "version": 3,
  "items": [{
    "source": { "type": "clips", "clip_ids": ["clip-1"] },
    "phrase_motion_family": "documentary_highlighting_v1"
  }]
}
```

## Fail-closed contract (why a wrong body returns 400)

### Media modes and render placement

`media_mode` is explicit. `clip_only` accepts clip evidence only, `stock_only`
accepts caller-selected stock folders/assets only, and `mixed` requires
`source.type=clips` plus `output.stock_enabled=enabled` and
`output.stock_bindings`. In mixed mode the clip binding and the stock binding
are preserved on the same scene, so one generation job can combine fixed
intro clips with stock-backed body scenes.

`items[].allow_original_source_clip_fallback` is an opt-in for clip-only final
jobs that should use a resolved source clip when a localized clip render is
missing. The Producer still resolves the asset and requires a positive
certified duration; an unresolved or uncertified asset fails the final-job
build. Omit the field to keep the default requirement for a localized render.

Video rendering belongs under `items[].output.render`. A sibling
`items[].render` field is rejected with an error pointing to that canonical
path.

Fixed `intro`/`outro` sections may omit `playback.source_in_ms` and
`playback.source_out_ms`; the runtime uses a deterministic five-second window.
Any other window must specify both endpoints with `source_out_ms >
source_in_ms`.

### Per-clip stock marking (`stock_clip_ids`)

`items[].script_params.segments[].stock_clip_ids` marks individual clips of
that segment as **used-as-stock** (audio-only). A marked clip keeps its
binding and its original audio joins the generated voiceover mix at **full
original volume** — it survives the global `VOICEOVER_ONLY` removal and is
never ducked — while its video is never processed with a localized clip
render and never shown. The scene's visual comes from its stock binding, so
a scene whose clips are ALL stock-marked must also carry
`segments[].stock_folder_id` (expanded into the stock binding); without one
the final-job build fails closed instead of handing the remote worker a
scene it cannot composite.

```json
{
  "version": 3,
  "items": [{
    "source": { "type": "clips" },
    "script_params": { "segments": [{
      "topic": "Body scene",
      "clip_ids": ["clip-a", "clip-b"],
      "stock_clip_ids": ["clip-b"],
      "stock_folder_id": "<drive-folder-id>",
      "stock_folder_link": "https://drive.google.com/drive/folders/<drive-folder-id>"
    }]}
  }]
}
```

Validation is fail-closed (400): every entry must name one of the **same**
segment's `clip_ids` (stock marking never invents clip ownership), entries
must be non-empty and unique. SSOT:
`internal/kernel/script/script_spec.go` (`ScriptSegment.StockClipIDs`),
`internal/kernel/script/generation_source_validation.go`
(`validateSegmentStockClipIDs`). The per-scene entity extraction override is
owned by `ScriptSegment.ExtractEntities` in that same contract and validated
by `GenerationEnvelopeV2.Validate()` in `generation_validation.go`.

`bindGenerateEnvelope` decodes with **`DisallowUnknownFields`** and
additionally rejects removed contract keys against the raw body before
decoding. Therefore a misplaced or retired key is a hard `400`, never a
silently ignored field:

- malformed JSON / wrong top-level shape → `400 {"ok":false,"error":"invalid payload: <gin error>"}`;
- unknown field (e.g. `script_params` at the envelope root, or a removed
  key such as `assemble_final`) → `400 {"ok":false,"error":"invalid payload: json: unknown field ..."}`;
- typed validation failure (limits, empty segments, oversized
  `source_text`, …) → `400 {"ok":false,"error":{code,message,stage,retryable,extra}}`.
- `GenerationEnvelopeV2.Validate()` runs the structural checks; the
  config-aware `PayloadValidator` runs second (structural → semantic →
  config-aware order is intentional).

## Longform story payload (QT-03)

A longform generation payload must tell **one story**, not a list of themes. Build it with
`ops/scripts/build_longform_story_payload.py` (tickets QT-03/04/05) from an `episode.json` that
declares the arc; never hand-assemble `source_text` from templates.

```bash
refactored/scripts/with-velox-auth python3 ops/scripts/build_longform_story_payload.py \
    episode.json -o payload.json
```

The builder fails closed on the story contract:

- the first beat is `kind=cold_open` (human scene + thesis, ≤ 200 words);
- the last beat is `kind=closing` with one direct question to the viewer;
- the arc also carries at least one `context`, `escalation` and `turn` beat;
- `hook`, `thesis`, `stakes`, `closing_question` are required fields of `episode.json`;
- the text needs at least 3 concrete numbers/dates and at least one direct quote;
- no `source_text` may contain editorial/method language (QT-01/QT-02 patterns);
- each beat's `target_words` stays in 180–260 and the total budget is derived from the beats
  (`target_words = Σ beats`, `min_total_words = 0.9×`, `min_words = 0.85×`, `max_total_words = 1.15×`);
- clips are chosen per beat: curated `clips` win, otherwise `--auto-clips` queries
  `POST /api/media/search` in `mode=ann` and keeps 1–2 clips that share a significant token with
  the beat text; clips are never reused across beats and never repeated in consecutive beats.

At preflight, `validateScriptSegmentShape` rejects:

- a `source_text` that repeats its own sentence verbatim (QT-05);
- the same sentence (>50 chars) shared by 3+ segment `source_text`s (QT-01 boilerplate guard);
- a segment repeating the previous segment's `clip_id` (QT-04).

The generated narration is then gated at runtime: a draft whose policy/meta ratio exceeds 0.20
(QT-02) or whose verbatim-sentence repetition ratio exceeds 0.10 (QT-05) is discarded and the
segment is re-generated instead of published.

## Checking a job file before submitting it

`cmd/payloadlint` decodes and validates job files with the same gates as the
endpoint: the strict decoder (`GenerationEnvelopeV2` through
`DecodeGenerationEnvelopeStrict`, unknown keys inside
`output`/`audio`/`media_plan` included) and the same `PayloadValidator`
(`gencore`, so the retired `docs`, segment caps and source_text limits apply),
then adds the contradictions the struct shape cannot express. The rules live in
`internal/capabilities/scripts/payloadcheck` and are shared with the `velox`
preflight:

- `IMAGE_SEARCH_DISABLED_WITH_ENTITY_IMAGES` — `image_search_mode=disabled`
  forbids every image search, but `entity_images.enabled=true` requests
  portraits. (`explicit_only` is **not** a contradiction: it restricts inferred
  contextual queries, not the direct identity lane.)
- `AUDIO_MODE_CONFLICT` — `items[].audio.mode` and
  `items[].output.audio.mode` both appeared in historical V2 payloads; V2 is
  now rejected at decode and the converter refuses conflicting values.
- `PHRASE_BUDGET_CLAMPED` — `max_phrase_overlays` above the hard limit is
  clamped in silence.
- `IMAGES_PER_SCENE_CONFLICT` — `script_params.images_per_scene` disagrees with
  `media_plan.planner.max_images_per_scene` while both are explicit.
- `TARGET_WORDS_MISMATCH` — `script_params.target_words` disagrees with the sum
  of the explicit segment targets.
- `VOICEOVER_GROUP_CONFLICT` — `script_params.voiceover_group` and
  `output.voiceover_group` disagreed in historical V2 payloads; V2 is now
  rejected at decode and the converter refuses conflicting values.
- `FORCE_REFRESH_DUPLICATE` (warning) — `script_params.force_refresh=true` does
  not bypass the idempotency store; only the envelope-level `force_refresh`
  does. The nested spelling is rejected, and the converter moves it only when
  it does not conflict with the envelope value.
- `TARGET_WORDS_WIDE` (warning) — `target_words` is more than twice the words in
  the supplied segments.
- `SEGMENT_BOUNDS_IMPOSSIBLE` — a segment declares `min_words > target_words`
  or `max_words < min_words`: no generated paragraph can satisfy both.
- `SEGMENT_BOUNDS_TOO_TIGHT` — on a small local model (`gemma` e2b/e4b) an
  explicit minimum leaves too little room for the model's ±20–30% length
  variance. `payloadlint` reports it as a warning for the recorded corpus;
  `velox preflight` and `POST /api/script/preflight` refuse a NEW submission
  when `min_words` is more than 75% of `target_words` or
  `max_words - min_words < 25` (segments below 60 words and the contract's
  exempt authored-intro/no-voiceover segments are skipped). The fix is to omit
  `min_words` and let the canonical −40% floor apply, or leave at least a 30%
  margin. A refused but otherwise valid body answers `422`, not `400`.
- `SEGMENT_TARGET_TOO_LARGE` — the same models lose coherence above 220 words
  in one segment; the submit boundary refuses the shape, the archive lint warns.
  Do **not** shorten the video: set `source_text_verbatim=true` with prose
  already written, select a large/cloud model, or set
  `script_params.auto_beats=true`.
- `SCRIPT_LONGFORM_LANE` (runtime policy) — a `script.generate` with ≥20
  scenes or ≥1,500 target words takes a process-wide heavy-job slot
  (`jobs.script_longform_max_concurrent`, env
  `VELOX_SCRIPT_LONGFORM_MAX_CONCURRENT`, default `1`; `0` disables it). When
  the lane is busy the job returns a **deferral** (`RETRY_WAIT`) without
  consuming an attempt and without holding its lease. The current limit is
  per-process; a multi-worker deployment needs the documented `job_lanes` row
  variant. `scripts/submit-and-poll.sh` additionally offers an operator-side
  `VELOX_SERIALIZE_LONGFORM=1` flock for manual batches.
- `SEGMENT_SOFT_FLOOR` (runtime policy, not a submit error) — after every
  bounded repair failed, a scene whose ONLY defect is a 1–3-word (or 10%)
  deficit against its explicit `min_words` may be accepted. The tolerance is
  capped per RUN: `scripts.segment_soft_floor_max` (env
  `VELOX_SCRIPTS_SEGMENT_SOFT_FLOOR_MAX`, default `2`; `0` disables it). The
  third deficit in one run still fails, and the aggregate
  `min_total_words`/total gate still rejects a script whose total is short.
  The acceptance is logged with `word_budget_policy=soft_floor` and
  `soft_floor_used=<n>/<max>`.
- `SEGMENT_CACHE_HIT` (runtime policy) — a scene whose exact contract (model,
  language, prompt layout, source text, budget, clips and evidence) is
  unchanged reuses its validated text from the exact-output store
  (`mode=segment-v1`). The hit is re-validated against the current gates before
  use; `force_refresh` bypasses the cache. This is what lets a one-scene fix
  reuse the other 89 scenes instead of regenerating the whole script.
- **Invalidazione mirata (`invalidation_scope`) vs `force_refresh`.** L'envelope
  accetta `invalidation_scope: ["tts" | "render" | "audio_master" |
  "final_assembly" | "assets"]`. Ogni scope bypassa solo la cache indicata:
  `tts` rigenera la sintesi vocale; `render` bypassa checkpoint e cache di riuso
  dei render localizzati; `audio_master` bypassa checkpoint e cache del master
  audio; `final_assembly` ignora il receipt del final job e forza un nuovo
  submit; `assets` imposta solo `ForceRefreshAssets`. Gli altri checkpoint
  restano validi. `force_refresh` resta l'interruttore globale che invalida
  tutte le cache: usarlo solo per rigenerazione totale. Il runner registra
  `force_refresh` e `invalidation_scope` nella voce `scriptgeneration:
  invalidation policy`.
  Esempio cambio pitch (`-12Hz` → `-18Hz`): il fingerprint V4 cambia, quindi
  `tts` e `audio_master` vanno rigenerati; i render video non dipendono
  dall'audio TTS e restano riusati. Inviare `invalidation_scope: ["tts",
  "audio_master"]`, non `force_refresh: true`.
- `BEATS_PLANNED` (warning) — `script_params.auto_beats=true` accepts a segment
  above 220 words and names the plan the generator will run (for example
  `900 → [220 220 220 240]`). Each beat is one model call with progressive
  context; the beat texts are concatenated into the segment's single scene, so
  the declared duration is kept. A beat failure fails the segment with
  `BEAT_GENERATION_FAILED` and its index — a truncated narration is never
  delivered. It does not apply to `source_text_verbatim` (authored prose) or
  clip-evidence plans (transcript-bound).

```bash
go run ./cmd/payloadlint ../ops/jobs/canonical        # reference payloads
go run ./cmd/payloadlint -strict ../ops/jobs/canonical # warnings fail too
```

A `version: 3` body also runs the canonical-owner gate, the same one the
endpoint applies: a V2-only duplicate key fails with its JSON path (for
example `items[0].output.audio`). Historical V2 bodies fail during strict
decode and must be converted offline before linting or submission. The
archived `ops/jobs/**` corpus deliberately retains those historical payloads;
lint the canonical examples above or a separately converted copy.

Exit code `1` means at least one error. The canonical, drift-free examples are
`ops/jobs/canonical/script-generate-reference-20261126.json` (original) and
`ops/jobs/canonical/script-generate-reference-v3-20261126.json` (canonical);
both are asserted by `cmd/payloadlint`'s test suite when the outer workspace is
present.

## The mistakes that produce the expensive 400s

1. **`script_params` at the wrong level or in the wrong case.** It is a
   key **inside each object of `items[]`** — not at the envelope root,
   and not `scriptParams`. The Go field is `ScriptParams` with json tag
   `script_params`.
2. **A render key on `output` instead of `output.render`.** Render
   delivery is `output.render.drive_subfolder_name`; `output` itself only
   carries the postprocessor toggles, `save_to_db`, `generate_timeline`,
   `languages`, `drive_folder_id`, `publish_script_json_to_drive`,
   `publish_final_audio_to_drive`, `publish_final_video_to_drive`, and the
   legacy `skip_script_json_drive_publication`.
   A key placed one level too high is a
   `400` (unknown field) — never a silent drop. The **result** envelope is
   where `items` reappears (`GenerationEnvelopeResult.items`); there is no
   top-level `output` key in the request or the result.
3. **The retired `docs` block.** `docs` is no longer an artifact selector:
   an item that still sends `docs.enabled=true` is rejected.
4. **`final_job_remote`.** Retired: `final_job=true` already hands the
   complete video to the Master, which owns the final render. Declaring only
   the removed duplicate is a `400`.
5. **A retired duplicate in a version-3 body.** `output.audio`,
   `script_params.force_refresh`, `script_params.voiceover_group`,
   `map_type`, `map_camera_animation` and `map_label_animation` are rejected
   by path in version 3 (see [Contract versions](#contract-versions)); a
   `version: 2` body is rejected before field validation.

## Script overlap authorization and episode revision (tickets 13-14)

These are envelope/item authorization and editorial-identity rules for
script generation. They do not add a service, cache or scheduler.

### Authorized `allow_script_overlap`

- `allow_script_overlap=true` alone is **rejected**. It must carry
  `script_overlap_authorization` with non-empty `operator`, `reference` and
  `reason`. `authorized_at` is optional and must be RFC3339 when present.
- An authorization without `allow_script_overlap=true` is also rejected;
  orphan authorizations are not accepted silently.
- Validation/preflight/payloadcheck fail before submit. With a complete
  authorization, preflight passes as a warning naming
  `authorized_by=<operator> reference=<reference> reason=<reason>`.
- Use this only for a motivated identical remake. Do not use it to bypass
  the overlap gate between distinct episodes.
- The proof is kept in the job payload, `GenerationRun.Request`, and script
  ledger metadata (`allow_script_overlap`, `script_overlap_authorization`).

Valid:

```json
{
  "version": 3,
  "allow_script_overlap": true,
  "script_overlap_authorization": {
    "operator": "marcuss-ops",
    "reference": "garlasco-ep01-canary-pre-ticket13",
    "reason": "Canary stock ep01 identical remake with prior authorization",
    "authorized_at": "2026-12-15T10:00:00Z"
  },
  "items": [{
    "id": "garlasco-ep01",
    "episode_revision": "1",
    "source": {"type": "text", "source_text": "..."}
  }]
}
```

Invalid:

```json
{
  "version": 3,
  "allow_script_overlap": true,
  "items": [{
    "id": "garlasco-ep01",
    "source": {"type": "text", "source_text": "..."}
  }]
}
```

Historical payloads under `ops/jobs/` with `allow_script_overlap=true` but no
authorization will now be rejected. Correct them explicitly before resend;
do not remove the override just to hide the error. The active canary payloads
`garlasco-ep01-metodo-garofano-ris-canary2-stock.generate.json` and
`garlasco-ep01-metodo-garofano-ris-canary3-stockorig.generate.json` already
carry the explicit authorization above.

### Episode identity, revision, attempt and idempotency

- Each item may carry `episode_revision`. It is an explicit editorial
  revision string, default `"1"` when omitted, normalized and bounded.
- The episode identity is derived as `project:generation_item_id`; do not
  invent an arbitrary `episode_id` in the payload.
- A technical retry keeps the same `episode_revision`. A new editorial
  revision must be explicit and is compared by the overlap gate as new
  content. `RecentNarratives` excludes only the same
  `episode_id` + `episode_revision` pair; legacy rows without episode
  identity stay visible and blocking.
- When the caller gives no idempotency key, the derived key uses episode +
  revision + approved-payload hash + attempt kind/number
  (`IdempotencyKeySource="episode"`); an explicit caller key remains
  `IdempotencyKeySource="explicit"`.
- Attempt kind is normalized from the revision context: same revision =
  technical retry; a new revision = editorial revision. A technical retry
  without a new revision can still be ambiguous when run/metadata proof is
  missing; reconciliation leaves ambiguous rows untouched.
- Migrations `312_scripts_episode_id.sql` and
  `313_scripts_episode_revision.sql` add the ledger columns/indexes.
  Legacy reconciliation may use `scripts.metadata_json` and proof from
  `run_observability.workflow_payload_json` (`source=job_run`, run/job ids);
  conflicting identity/revision stays ambiguous. These migrations are in
  the worktree; they are not claimed applied live without an approved deploy.

### Operator flow

Use `scripts/submit-and-poll.sh PAYLOAD.json PROJECT [IDEMPOTENCY_KEY] [TIMEOUT]`
for script jobs. It checks disk/health, calls `/api/script/preflight`,
submits, then polls the same job. Run preflight first for canary payloads;
do not submit while jobs are active or while the canary is not approved.
No job, binary or service was started to verify these local contract changes.

## Related

- `docs/operations/network-exposure.md` §3 — the `curl` invocation for
  `POST /api/script/generate` and the `202 Accepted` + polling contract.
- `docs/operations/job-debug-runbook.md` — diagnosing the resulting job
  row when generation fails after acceptance, including §10 for the
  `final_job=true` remote handoff (`REMOTE_RENDER_PENDING`, the attach-aware
  retry, and the `VELOX_FINAL_JOB_ATTACH_SECONDS` wait budget).
- `docs/api/ACTIVE_API_GENERATED.md` — the generated route manifest.

## QS-04 / QS-05 — epilogo e overlay derivati (2026-12-26)

- Un epilogo di un payload QS deve avere 350–500 parole, almeno 3 date/cifre verificabili e zero massime generiche (`GenericEpilogueFindings` nel preflight).
- `overlay_categories` non deve essere un default globale `disabled`: ogni categoria attiva deve corrispondere a un fatto presente nel `source_text` della stessa scena (`overlay_for_beat` nel contratto Python + validatore Go).
- I campi opzionali `act`, `prev_act`, `next_act` dei segmenti alimentano il prompt di generazione: i payload senza atti mantengono il comportamento storico.
