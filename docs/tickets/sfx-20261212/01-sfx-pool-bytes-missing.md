# 01 — 29 of 31 curated SFX assets have no bytes (Drive unreachable)

Status: OPEN
Date: 2026-12-12
Area: media catalog / SFX pool / Drive materialization

## Symptom

A live `/api/media/search` on the sound-effect pool returns 31 candidates, but
only 2 can actually be materialized:

| Asset | Family | Resolvable |
|---|---|---|
| `1joPGUccrhAxJq1-LyFNp27xDuCjPwZhK` | transition | yes (local/CAS) |
| `1k4TaC2LTU3xs5I5mXCEUx_GlOp_hwAU2` | photo | yes (local/CAS) |
| the other 29 | whoosh / impact / riser / foley / ui | **no** |

For the 29 broken rows:

- `metadata.local_path` points at `data/media/sound_effects/...` which does not
  exist on this host and is not present in `data/cas` either.
- The Drive source is a DEV stub: the materializer logs `drive not configured`,
  and the configured `token.json` is not readable by the service user
  (`permission denied`).
- `index-drive-clip` / `ingest-stock-folder` cannot repair them because both
  require a working Drive client.

Because the catalog lists them as valid, the resolver used to fail the whole
overlay lane when one of them was selected. Commit `d454087de` now substitutes
the next deterministic candidate (8 probes, warning logged), so a single dead
row no longer kills a job — but with 29/31 dead the substitution usually lands
on another dead row and the cue is dropped with a warning.

## Why it matters

- Visual moments get no accent: SFX coverage is effectively 2 assets.
- The substitution path masks the data problem instead of fixing it: every run
  burns up to 8 probes per cue on dead rows.
- 0.3 s policy cannot be judged on a pool that never plays.

## Resolution (step by step)

1. Restore read access to Drive credentials for the service user.
   - Find the configured credentials path:
     `grep -R "GOOGLE_APPLICATION_CREDENTIALS\|token.json" /etc/pipelinegen /etc/renderinggen 2>/dev/null`
   - Confirm the file and its ACLs:
     `sudo -u <service-user> test -r <token.json> && echo readable`
   - If the token belongs to a developer account, replace it with a service
     account JSON that has read access to the media folder, or fix ownership
     (`chown <service-user>:<group> <token.json> && chmod 0400 <token.json>`).
2. Re-run the Drive canary and inventory:
   `scripts/with-velox-media-env bin/admin drive-inventory --help` then the
   inventory command used by ops (`docs/operations/media-clip-discovery-and-review.md`).
3. Re-index the SFX folder:
   `scripts/with-velox-media-env bin/admin ingest-stock-folder -folder-id <SFX_FOLDER_ID> -apply`
   (dry run first: same command without `-apply`).
4. For assets that were deleted from Drive, restore the local copies from the
   production host or a backup, place them at the exact `metadata.local_path`,
   then re-run `rehydrate-clip`/the stock indexer so size + SHA-256 are
   recomputed and committed.
5. Verify:
   ```bash
   refactored/scripts/with-velox-auth bash -c '
   curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/media/search" \
     -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H "Content-Type: application/json" \
     --data-binary @- <<JSON
   {"query":"whoosh","mode":"ann","filters":{"media_type":"audio"},"limit":40}
   JSON
   '
   ```
   Every returned row must now resolve to an existing file or a reachable
   Drive id. The resolver logs `overlay SFX cue substituted` only for genuinely
   missing rows.
6. Add a regression guard: a catalog health check that counts SFX rows whose
   bytes are missing and exposes it as a metric/readiness detail, so the pool
   cannot silently rot again.

## Acceptance criteria

- [ ] `drive-inventory` reports the SFX folder reachable, 0 auth errors.
- [ ] At least one non-degenerate candidate exists for each of the 7 families
      (whoosh, impact, riser, transition, foley, photo, ui).
- [ ] A job with a `random` SFX policy logs `overlay SFX cue substituted: 0`.
- [ ] `/ready` no longer lists `drive_*` checks as failing (see ticket 03).
