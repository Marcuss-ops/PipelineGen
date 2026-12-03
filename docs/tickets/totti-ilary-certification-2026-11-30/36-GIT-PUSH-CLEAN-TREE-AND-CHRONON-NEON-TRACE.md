# Igiene Git (push commit locali, payload untracked / `dirty_build`) e root cause `image_neon_trace`

**Data:** 2026-12-02
**Priorità:** P2 — igiene rilascio e prevenzione regressioni GPU
**Stato:** PARZIALE — igiene Git chiusa, `image_neon_trace` quarantenato e Chronon3d `ed8ccdb7b` deployato il 2026-12-03; resta la certificazione VRAM live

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

- Il criterio "`git status` pulito su tutti e 4 i repository e `origin/main` allineato" era **soddisfatto alla misura** (2026-12-03, HEAD `refactored` `1e2acea39`); il successivo riallineamento documentale `59c395650` è ancora locale e va pushato, quindi il criterio torna vero solo dopo quel push. Alla misura non restavano commit locali né cartelle di payload `totti-ilary-*.generate.json` untracked in `refactored/ops/jobs`.
- Il fix `verify-main` è atterrato in `c3299240c`; i sei finding architetturali sono chiusi senza alzare budget o allowlist (vedi [../2026-12-02-verify-main-architecture-gate-blocks-push.md](../2026-12-02-verify-main-architecture-gate-blocks-push.md)).
- **Restano fuori da questo esito:** (a) ~~retirement Vulkan non deployato~~ **deployato il 2026-12-03 sul Producer 77** (`YOutube`, `77.93.152.122`): `ed8ccdb7b` ricostruito con `build-fast.sh video-dev`, `strip --strip-debug` (231.531.552 byte), installato in `/usr/local/bin/chronon3d_cli` (sha256 `639d7464…`), backup in `chronon3d_cli.pre-20261201-1741`, `systemctl restart chronon3d` → unit `active`, probe GPU `NVIDIA RTX A4000` verde, socket in ascolto; (b) la certificazione VRAM (5 run sequenziali senza `CompositeNode`/framebuffer errors) resta lavoro live.

## Quarantena `image_neon_trace` — 2026-12-03

La scelta è la quarantena, non la certificazione: il fix richiede il daemon Vulkan e 5 run live, mentre l'esclusione è verificabile nel repository e arresta il danno (`VK_ERROR_DEVICE_LOST` al frame 2 fa fallire l'intero job).

- `internal/capabilities/animreg/animation_registry.go`: `image_neon_trace` entra in `retiredAutomaticMotions`, quindi `AnimationAutomaticallySelectable` restituisce `false`. Resta `status: active` e `renderer_supported: true`, e resta risolvibile: una `ChannelProfile` o un piano salvato che lo nomina continua a renderizzarlo.
- `internal/capabilities/overlays/preset_image_selection.go`: nuova `AutomaticSingleImageMotions()`, cioè l'inventario certificato meno i motion quarantenati. `CertifiedSingleImageMotions()` resta completo perché è anche l'allowlist degli override espliciti (`channelprofile/validate.go`).
- `internal/capabilities/scripts/overlayplan/overlay_plan_v2_envelope.go`: il pool di default inviato al planner usa la variante automatica, quindi un piano generato non può più sceglierlo.
- Test: `TestImageNeonTraceIsQuarantinedFromAutomaticImagePools` verifica che il motion resti renderer-supported e selezionabile esplicitamente, che compaia nell'inventario certificato e che **non** compaia nel pool automatico. `go test ./internal/capabilities/overlays/ ./internal/capabilities/animreg/ ./internal/capabilities/scripts/overlayplan/` verde.

Il criterio di accettazione ammetteva entrambe le strade ("certificato senza `VK_ERROR_DEVICE_LOST` **oppure** escluso esplicitamente dai pool di produzione"): la seconda è ora soddisfatta e registrata qui.
