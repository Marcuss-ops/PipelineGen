# Canonical entity IDs are scene-local, so one person becomes several identities

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-05) — alias multi-token e join key globale `person:<slug>`.
**Evidenza:** `cargo test -p semantic-core --lib stage_name_and_legal_name_link_to_one_seed_identity --offline` → 1 PASS; `go test ./internal/capabilities/scripts/vidrush/ -run 'Canonical|Alias'` → PASS; runtime RT002 PASS (già nel ticket).

**Priority:** P0  
**Area:** Entity extraction, canonical identity, entity image catalog, image reuse  
**Reproduced:** 2026-12-05, RT-001/RT-002 runtime certification (5-scene Al Bano / Romina Power)  
**Evidence:** `ops/jobs/runtime_editorial_certification/results/rt001-final-20261205T144232Z-25032/` (job `job_1796481752916973221_a05f227e`, script `47`); earlier run `rt001-albano-romina-5scene-20261205T143125Z-8817` (job `job_1796481085709764502_de6c1dc8`, script `44`)

## Problem

Every named PERSON in the generated script receives a document/scene-scoped
`canonical_entity_id` of the form `local:<fingerprint>:person_NN`. The same
person therefore has a different canonical ID in every scene, and alias forms
are not folded onto one identity:

| Scene | Entity text | `canonical_entity_id` |
|---|---|---|
| scene-1-incontro | Al Bano | `local:1db7e33083af21bb:person_01` |
| scene-2-matrimonio | Al Bano | `local:1c2702460b7d4981:person_01` |
| scene-3-sanremo | Al Bano | `local:1e26cd413b7ca79b:person_01` |
| scene-5-ritorno | Al Bano | `local:27ae18a231e3243e:person_01` |
| scene-1-incontro | Romina Power | `local:1db7e33083af21bb:person_02` |
| scene-2-matrimonio | Romina Power | `local:1c2702460b7d4981:person_02` |
| scene-3-sanremo | Romina Power | `local:1e26cd413b7ca79b:person_02` |
| scene-4-ylenia | Romina Power | `local:4efcae646c887bdc:person_02` |
| scene-5-ritorno | Romina Power | `local:27ae18a231e3243e:person_02` |
| scene-2-matrimonio | Ylenia Maria Sole | `local:1c2702460b7d4981:person_03` |
| scene-4-ylenia | Ylenia Carrisi | `local:4efcae646c887bdc:person_01` |

This is independent of the surface form: "Al Bano" is written identically in
four scenes and still gets four IDs. Two warm runs also produced
`Albano Carrisi` as a separate identity, and that identity selected a
**different portrait** (`0134dadcd1b2…`) from the one already resolved for
`Al Bano` (`3ff8e9f9d07d…`) in the same job. The certification run
`rt001-cert-20261205T144816Z-22619` shows both portraits side by side (10/11
shared hashes, one new asset, RT-004 FAIL).

The catalog is aware of the problem but excludes its own fix: the image
resolver only treats an identity as catalog-eligible when it is **not** a
`local:` ID (`catalogEligible := … && !strings.HasPrefix(canonicalID, "local:")`).
Locally extracted people are therefore re-searched/re-materialized per scene
instead of joining the canonical entity pool.

The catalog already stores stable identities (`person:al-bano`,
`person:romina-power`, `person:ylenia-carrisi`), and it also stores the alias
as a **separate pool** (`person:albano-carrisi`). The generated annotations
never use either ID; they stay on `local:`. The read-only catalog audit is in
`results/rt001-cert-20261205T144816Z-22619/catalog-query.txt`:

```
Al Bano          person:al-bano
Albano Carrisi   person:albano-carrisi
Romina Power     person:romina-power
Ylenia Carrisi   person:ylenia-carrisi
Ylenia Maria Sole person:ylenia-maria-sole
```

## Root cause / owner

- `internal/platform/media/rustexec/semantic_engine.go` (`projectBundleToVisualEntities`):
  falls back to `"local:" + bundle.Fingerprint + ":" + entity.IdentityID`
  whenever the upstream identity carries no `CanonicalID`.
- `internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go`:
  `canonicalizeScriptPersonAlias` and `hydrateScriptWidePersonAliases` only
  canonicalize **single-token** person names. "Al Bano", "Albano Carrisi",
  "Romina Power", "Ylenia Carrisi" and "Ylenia Maria Sole" never get the
  `person:<slug>` upgrade at annotation level.
- `internal/capabilities/scripts/vidrush/media_resolver_image_segments.go`
  (around the `catalogEligible` line): `local:` IDs are excluded from the
  catalog, so the catalog cannot dedupe them.
- Upstream identity linking (BrainRust semantic worker) leaves
  `CanonicalID` empty for these people; the Go projection cannot invent it
  today without a deterministic fallback.

## Impact

- RT-002 fails: no single canonical identity per person.
- No stable join key for the entity media index, so the same portrait is
  searched, downloaded and uploaded again when the wording or scene changes.
- RT-004 (warm reuse) becomes text-dependent: warm runs shared 7/17, 10/10
  and 10/11 image hashes. The 10/10 run only passed because the model happened
  to use "Al Bano" every time; whenever it wrote "Albano Carrisi", a new
  portrait was downloaded.
- Duplicate identities also duplicate overlay cards and make cross-scene
  entity timing harder to reason about.

## Acceptance criteria

1. In the RT-001 document, every occurrence of Al Bano / Albano Carrisi /
   Al Bano Carrisi has one canonical ID (`person:al-bano`), Romina Power /
   Romina one (`person:romina-power`), Ylenia Carrisi / Ylenia Maria Sole one
   (`person:ylenia-carrisi`), across all five scenes.
2. No named PERSON carries a `local:` ID in `annotations.primary_entities`.
3. `media_resolver_image_segments.go` can use the canonical ID for catalog
   lookup (the `local:` exclusion remains only for genuinely unlinked
   concepts, not for named people).
4. A warm rerun of the same brief reuses every selected hash and Drive link,
   including when the model alternates alias forms.
5. The catalog has one PERSON pool per human, not `person:al-bano` plus
   `person:albano-carrisi` plus `person:ylenia-carrisi` plus
   `person:ylenia-maria-sole`.

## Notes

No code was changed while opening this ticket. The runtime test that produced
the evidence is `tests/operational/editorial_runtime_cert.sh`; the check is
`RT002-CANON-ALIAS`.

## Resolution (2026-12-05)

Named people now receive a script-stable `local:person:<slug>` from the semantic projection, which the resolver and annotations upgrade to the global `person:<slug>` join key; `ResolverCanonicalID`/catalog lookup strip the transport scope, and multi-token surfaces (`Al Bano`, `Romina Power`) are canonicalized instead of being skipped by the old single-token guard. Tests cover multi-token hydration and the local→global upgrade. Cross-surface alias folding now has an explicit source: `BrainRust/lexicon/entity_index_v1.json` gained `wd:Q263621` (Al Bano, aliases `Al Bano` / `Albano Carrisi` / `Al Bano Carrisi`) and `wd:Q2289691` (Ylenia Carrisi, aliases `Ylenia Carrisi` / `Ylenia Maria Sole`). The Rust linker test `stage_name_and_legal_name_link_to_one_seed_identity` and the Go resolver test pin the join key.

Runtime evidence (2026-12-05, run `rt001-maps-on9-20261205T174032Z-7624`): `RT002-CANON-ALIAS` PASS, all alias forms collapse to one canonical id across the five scenes.
