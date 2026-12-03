# Igiene Git (push commit locali, payload untracked / `dirty_build`) e root cause `image_neon_trace`

**Data:** 2026-12-02
**Priorità:** P2 — igiene rilascio e prevenzione regressioni GPU
**Stato:** PARZIALE — igiene Git chiusa e verificata il 2026-12-03; resta `image_neon_trace` e il deploy del binario Chronon3d

## Evidenza

1. **Commit locali non ancora pushati su `origin/main`** (conteggio al checkpoint 10:59 UTC):
   - `refactored/` (`PipelineGen`): **20 commit avanti**, `HEAD = aa5a8982f` prima delle modifiche locali correnti.
   - `Chronon3d/`: **1 commit avanti** (`HEAD = c8f1cf63f` — fix `gpu_slot_pool::drain()` su GPU poisoned).
   - `RenderingGen/`: **1 commit avanti** (`HEAD = a0e933a` — timeout 90s su stato `prepared` bloccato).
   - `BrainRust/`: **3 commit avanti**, `HEAD = 07cd124`.
2. **Payload operativi**: circa 38 payload sono stati spostati fuori dal worktree Git nell'archivio `/var/tmp/totti-ilary-payload-archive-20261202`; le nuove prove ID/DE restano anch'esse in `/var/tmp`. Nessun payload `totti-ilary-*.generate.json` è attualmente untracked in `refactored/ops/jobs`.
3. **Chronon3d surfaces**: il working tree contiene il retirement deterministico delle superfici `JobPersistent` unbound e un regression test. Il target test con preset precedente terminava senza trovare il test perché Vulkan era disabilitato; è ora in corso la build mirata con preset `linux-video-test` (Vulkan ON). Fix non ancora committato/deployato.
4. **Root cause `image_neon_trace` non ancora risolta**: nei run EN R7 e nei log di certificazione l'effetto ha provocato `Vulkan device lost during vkQueueSubmit` al frame 2. Il deadlock a valle è protetto da `c8f1cf63f` + `a0e933a`; l'effetto non è ancora stato fixato o messo in quarantena.

## Azioni richieste

- Completare test mirato, build video e deploy del fix surface retirement.
- Chiudere l'eventuale output temporaneo del payload ID/DE fuori dal worktree Git; mantenere il gate clean-tree per build release.
- Verificare i gate e poi rivalutare `git push origin main` sui repository aggiornati. Non aggirare `verify-main`.
- Isolare/fixare (o escludere temporaneamente dal pool automatico) `image_neon_trace` in `Chronon3d`/`RenderingGen` fino a certificazione Vulkan verde.

## Criteri di accettazione

- `git status` pulito su tutti e 4 i repository e `origin/main` allineato ai binari in produzione.
- Nessuna cartella stash residua in `/var/tmp/totti-payload-*`.
- `image_neon_trace` certificato senza `VK_ERROR_DEVICE_LOST` oppure escluso esplicitamente dai pool di produzione.

## Esito igiene Git — verifica 2026-12-03

Misura eseguita sui quattro repository con `git rev-list --left-right --count origin/main...HEAD`:

| Repository | HEAD | File sporchi | Commit dietro / avanti |
| --- | --- | ---: | --- |
| `refactored` (PipelineGen) | `1e2acea39` | 0 | 0 / 0 |
| `Chronon3d` | `ed8ccdb7b` | 0 | 0 / 0 |
| `RenderingGen` | `e899708` | 0 | 0 / 0 |
| `BrainRust` | `78be68d` | 0 | 0 / 0 |

- Il criterio "`git status` pulito su tutti e 4 i repository e `origin/main` allineato" è **soddisfatto**: nessun commit locale residuo e nessuna cartella di payload `totti-ilary-*.generate.json` untracked in `refactored/ops/jobs`.
- Il fix `verify-main` è atterrato in `c3299240c`; i sei finding architetturali sono chiusi senza alzare budget o allowlist (vedi [../2026-12-02-verify-main-architecture-gate-blocks-push.md](../2026-12-02-verify-main-architecture-gate-blocks-push.md)).
- **Restano fuori da questo esito:** (a) `image_neon_trace` non è né certificato né escluso dai pool di produzione; (b) il retirement Vulkan `ed8ccdb7b` non è deployato — `/usr/local/bin/chronon3d_cli` è ancora del 2026-12-01, quindi l'allineamento Git non implica l'allineamento dei binari live.
