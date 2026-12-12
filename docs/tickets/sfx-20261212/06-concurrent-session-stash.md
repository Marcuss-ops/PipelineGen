# 06 — Concurrent sessions stash/revert uncommitted work in the shared tree

Status: OPEN (process/tooling)
Date: 2026-12-12
Area: developer workflow

## Symptom

While this session was editing `cmd/admin/internal/drive/rehydrate_clip.go`
(uncommitted `--keep-drive-binding` flag), another agent/session running against
the same checkout ran `git stash` with the message
`preserve concurrent user work before canonical Belen release 20261212`.
The working file was reverted to `HEAD` and the edit only survived inside
`stash@{1}`. The build then silently used a stale `bin/admin` that still had the
flag, producing confusing results (`--keep-drive-binding but the catalog row has
no Drive file id` from an older binary revision).

Recovery used here:

```bash
git show 'stash@{1}:cmd/admin/internal/drive/rehydrate_clip.go' > /tmp/recovered.go
# reviewed the diff against HEAD, then copied it back and committed immediately
```

Nothing was lost, but any edit made between the stash and the recovery was at
risk, and the pre-commit gate ran against a tree that no longer contained the
change.

## Why it matters

- Two agents sharing one worktree can silently revert each other's edits.
- Binary artifacts (`refactored/bin/*`) are not rebuilt automatically after a
  revert, so a test can exercise code that no longer exists on disk.
- `git stash` of "everything" also captures other sessions' scratch files.

## Resolution (step by step)

1. Give each agent its own `git worktree`:
   ```bash
   git worktree add ../wt-<session> -b <session-branch> main
   ```
   Build and test inside that worktree; merge/rebase explicitly.
2. If a shared tree is unavoidable:
   - never `git stash` without `-- <paths>` limited to your own files;
   - never `git checkout -- .` / `git restore .` while another session is live;
   - prefer committing small changes immediately on a scratch branch.
3. Add a guard to the pre-commit/deploy scripts: refuse to deploy a binary
   whose embedded revision does not match the working tree, and rebuild
   `bin/admin` when `cmd/admin` sources changed.
4. After recovering from a stash, always rebuild and run the focused package
   test before claiming a result; the log evidence from a stale binary is not
   evidence.

## Acceptance criteria

- [ ] Each concurrent session works in its own worktree/branch.
- [ ] Deploy scripts refuse stale binaries (build revision ≠ tree revision).
- [ ] No `git stash` of the whole tree in shared checkouts.
