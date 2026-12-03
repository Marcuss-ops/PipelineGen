# Editorial composition and animation groups

This page separates **what the composition means** from **how its members
animate**. A composition is an editorial unit; an animation group is its shared
timeline and choreography. The request-level opt-in is explicit, so adding a
planner sidecar does not silently change ordinary renders.

## Activation

Micro-summary compositions are off by default. Add this item-level setting to
`POST /api/script/generate` to pass BrainRust's grounded summary sidecar to
RenderingGen:

```json
{
  "version": 3,
  "items": [{
    "source": { "type": "text", "topic": "..." },
    "enable_editorial_compositions": true
  }]
}
```

The setting is carried through the generation request and sealed overlay plan.
It changes the render fingerprint and is applied to every localized overlay
plan for that item. When omitted or `false`, the sidecar stays internal and is
not sent to the renderer. Explicitly forwarded `summary`/`progressive`, entity
attachment, and map callout members use their renderer admission checks;
unsupported or incomplete members fail closed.

## Animation groups available in RenderingGen

| Group ID | What the group represents | When members appear | Motion selection | Use it for |
| --- | --- | --- | --- | --- |
| `sequence_v1` | One scene made from coordinated roles: image, phrase, caption, date, or metric. | Members enter in declared order, separated by `stagger_frames`; each holds to its declared end offset or the group end. | Deterministic selection per role from that role's certified pool. | A photo with a headline and date/metric, or another mixed editorial beat that should read as one event. |
| `progressive_reveal` | A compact list of connected phrases, such as a local micro-summary. | Phrase entrances must be strictly increasing. Each phrase remains visible after entering and holds through the shared group end. | Fixed certified soft-reveal phrase motion, so every row uses a compatible, restrained entrance. | Build a short takeaway one line at a time without replacing the previous line. |

These are different choreographies: `sequence_v1` staggers unlike layer roles;
`progressive_reveal` accumulates phrase members. RenderingGen's runtime catalog
is the authority for supported roles, motion pools, and deterministic motion
selection. BrainRust owns the semantic choice and timing; it does not choose
physical layout or render assets.

These two IDs are the animation groups currently present in the renderer
catalog. A chart, chapter opening, map callout, or persistent background is an
editorial composition intent, not a third group: it may use a group only after
its payload has a supported lowering. This keeps the picker and request options
from promising a composition that would otherwise be rejected or omitted.

## Composition intents and current activation surface

| Intent | What it represents | Display window | Activation today |
| --- | --- | --- | --- |
| Micro-summary | Two or three nearby, related, source-grounded phrases. | Phrase points enter at their certified source times and hold together to the summary group's end. | The sidecar is preserved and lowered by RenderingGen, but the per-item runtime schedules a clip per overlay item and no item names a summary member, so it needs a dedicated composition render unit before it can appear in a production render. |
| Chapter opening | A scene title/card that introduces the next section. | At the start of its scene, using the chapter policy's duration. | `chapter_overlay` (`auto`, `explicit`, or `chapter_only`) is a separate request policy. |
| Chart | A metric series or comparison with typed periods and values. | At the planner-certified scene/series window. | `enable_charts: true`, subject to `disable_chart_overlays` and chart validation. |
| Entity image + date/metric attachment | One entity visual with attached supporting text. | Together over the parent image's declared window; on a fused chain, over that segment's own window. | With `enable_editorial_compositions: true`, PipelineGen projects the planner's folded date/metric attachments into the per-item entity sidecar (child-local timing) and RenderingGen lowers them. A chained card is addressed per segment as `<chain-item-id>:seg<index>`; on a camera-pan chain the value is pinned to that segment (its strip slot, its travel track, its own window), and caption attachments fail closed. |
| Persistent background | The previous image/background retained beneath new content. | From its source member through the declared composition window. | Contract and Chronon primitives exist; composition-wide activation is not wired to the normal request path yet. |
| Map photo callout | A verified place image connected to a geographic pin. | Leader samples use baked camera projections during the map window. | A verified callout sidecar lowers to a safe-area photo card and native leader tracks only when explicitly forwarded with `enable_editorial_compositions: true`; decoded pin-to-leader alignment is still being certified. |

“Activation today” describes a selectable path, not an automatic editorial
choice. The renderer accepts only capabilities explicitly present in the
semantic plan, and missing/unsupported payloads fail closed.

## Timing and responsibility

- BrainRust selects the related content and certifies scene membership, source
  evidence, and timing.
- PipelineGen carries the plan and applies request-level opt-ins; it does not
  infer new editorial meaning.
- RenderingGen validates group capabilities and lowers supported groups to
  physical layers and motion tracks.
- Chronon renders those layers. A group does not imply an intermediate video
  encode/decode or a separate job.

The shared implementation checklist is
[`EDITORIAL-COMPOSITION-WAVE.md`](../tickets/EDITORIAL-COMPOSITION-WAVE.md).
