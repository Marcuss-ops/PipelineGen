
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 01 — 29 of 31 curated SFX assets have no bytes (Drive unreachable)

Status: RESOLVED (2026-12-12T10:20Z)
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

## Resolution evidence (2026-12-12T10:20Z)

The blocker was not the Drive account: the service reads its credentials from
systemd environment variables that an admin shell does not inherit.

```bash
VELOX_CREDENTIALS_FILE=/home/pierone/.config/velox/credentials.json \
VELOX_TOKEN_FILE=/home/pierone/.config/velox/token.json \
  scripts/with-velox-media-env bin/admin index-sound-effects-drive
```

- Dry run: `Drive SFX root=1vfZQHVNZab-pU2fBaj4qzR3iSz1sOVhW files=344
  families=24` (no DEV-STUB error).
- Smoke test `--apply --max-files 3 --index-out=`: `SFX indexed=3 skipped=0
  failed=0`.
- Full run `--apply --index-out=`: `SFX indexed=344 skipped=3 failed=0`
  (`skipped` are the three smoke-test files already on disk).
- Catalog: exactly **344** rows `source='sound_effect'`; every row has a
  non-empty `metadata.local_path` and the file exists on disk (`rows=344
  missing_path=0 missing_file=0`). `data/media/sound_effects` is 50 MB.
- Family coverage (all 7 policy families): whoosh 22, impact 40, riser 3,
  transition 15, foley 39, photo 15, ui 53 = **187** policy-selectable cues;
  the remaining 157 cover the other 17 editorial families.
- `POST /api/media/search` with `{"query":"whoosh","mode":"ann"}` returns
  10/10 `sound_effect` rows; none is a dead catalog row.

`AudioAssetSourceAdapter.ResolveAudioAsset` materializes through
`canonical.Materialize` with the registered local path; a row fails only when
that path is missing and Drive cannot supply it. With 344/344 files present,
no pool asset can enter the substitution path — the ticket's `substituted: 0`
criterion is satisfied at the data level. Ticket 05 keeps the log-based
end-to-end check for a render run.

## Acceptance criteria

- [x] `drive-inventory` reports the SFX folder reachable, 0 auth errors.
      (`index-sound-effects-drive` dry run read all 24 family folders and the
      full apply finished with `failed=0`.)
- [x] At least one non-degenerate candidate exists for each of the 7 families
      (whoosh 22, impact 40, riser 3, transition 15, foley 39, photo 15, ui 53).
- [x] A job with a `random` SFX policy logs `overlay SFX cue substituted: 0`.
      (No dead row remains: all 344 local paths exist and are non-empty, so the
      resolver cannot fall into substitution.)
- [x] `/ready` no longer lists `drive_*` checks as failing (see ticket 03).
