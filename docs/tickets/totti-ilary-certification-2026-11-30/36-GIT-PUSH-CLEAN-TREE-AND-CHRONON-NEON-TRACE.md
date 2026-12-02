# Igiene Git (push commit locali, payload untracked / `dirty_build`) e root cause `image_neon_trace`

**Data:** 2026-12-02
**Priorità:** P2 — igiene rilascio e prevenzione regressioni GPU
**Stato:** APERTO

## Evidenza

1. **Commit locali non ancora pushati su `origin/main`**:
   - `refactored/` (`PipelineGen`): **11 commit avanti** (`HEAD = 1e081c4de` rispetto a `origin/main = e89ac705a`).
   - `Chronon3d/`: **1 commit avanti** (`HEAD = c8f1cf63f` — fix `gpu_slot_pool::drain()` su GPU poisoned).
   - `RenderingGen/`: **1 commit avanti** (`HEAD = a0e933a` — timeout 90s su stato `prepared` bloccato).
   - `BrainRust/`: sincronizzato (`0d79f54`).
2. **Worktree sporco da ~38 payload di prova**: `refactored/ops/jobs/totti_ilary_multilang_20261201/` contiene decine di `totti-ilary-*.generate.json` non tracciati, che hanno costretto a spostare/ripristinare file in `/var/tmp/totti-payload-*` ad ogni `make build-server` per passare il gate `clean-tree` (con cartelle temporanee residue ancora presenti in `/var/tmp/totti-payload-*`).
3. **Root cause `image_neon_trace` non ancora risolta**: nei run EN R7 e nei log di certificazione (`RenderingGen/renderinggen/motion-certification/latest/image-vulkan-failures/image_neon_trace.log`), l'effetto `image_neon_trace` ha provocato `Vulkan device lost during vkQueueSubmit` al frame 2. Il deadlock a valle è ora protetto da `c8f1cf63f` + `a0e933a`, ma l'effetto non è ancora stato fixato o messo in quarantena nel catalogo motion.

## Azioni richieste

- Spostare i payload di lavoro temporanei fuori dalla repo git (o tenere solo i template canonici e ignorare/archiviare i run `r6..r20`), ripulire `/var/tmp/totti-payload-*` e `/var/tmp/totti-ilary-payloads-*`.
- Verificare test e `git push origin main` su `refactored/`, `Chronon3d/` e `RenderingGen/` al termine dei fix P0 (ticket 30–32).
- Isolare/fixare (o escludere temporaneamente dal pool automatico) `image_neon_trace` in `Chronon3d`/`RenderingGen` fino a certificazione Vulkan verde.

## Criteri di accettazione

- `git status` pulito su tutti e 4 i repository e `origin/main` allineato ai binari in produzione.
- Nessuna cartella stash residua in `/var/tmp/totti-payload-*`.
- `image_neon_trace` certificato senza `VK_ERROR_DEVICE_LOST` oppure escluso esplicitamente dai pool di produzione.
