# Contesa VRAM GPU (Ollama + Chronon3d), timeout Gemma 3m e violazione budget 400–700 parole/scena

**Data:** 2026-12-02
**Priorità:** P0 — causa timeout in generazione, crash Vulkan e violazione del requisito 400–700 parole su 5 lingue
**Stato:** APERTO — mitigazione parziale (`1e081c4de`) insufficiente

## Evidenza

1. **Esaurimento/ritenzione VRAM su Chronon3d**: nel run `pt-BR` r2 (`job_1796158641122677728_f8bb43a4`, `2026-12-01T21:04:44Z`) il renderer GPU ha fallito su `item:048` (`static__ansa__organization__01`) e `item:054` (`image-fade-reveal__scene-04-image-6`):
   ```text
   [error] [executor] frame 1 failed: node 'CompositeNode' error [ExecutionFailure] failed to acquire composite destination framebuffer
   [warning] [vulkan] transient cleanup retained bindings=25 surfaces.physical_surfaces=357 unplanned=6 job_persistent=351
   ```
2. **Mitigazione parziale (`1e081c4de`) e nuovi timeout Ollama**: il commit `1e081c4de` ha ridotto `PIPELINEGEN_OLLAMA_KEEP_ALIVE` da `24h` a `2m` in `scripts/systemd/pipelinegen.service.d/ollama-keepalive.conf`. Tuttavia:
   - `pt-BR` r4 (`job_1796159794630550415_778d1c79`) ha impiegato **35m 17s**.
   - I job `job_1796159433297257188_23017d57` (`pt-BR` r3), `job_1796162985917067372_6d77d50e` (`pl` r2) e `job_1796167341472441018_58d685a7` (`de` r2) sono falliti in `GENERATING_SCENE_TEXT` con `PROVIDER_TIMEOUT` dopo `3m0s`.
3. **Violazione del requisito editoriale 400–700 parole/scena**: per evitare il timeout da 3 minuti, nei payload `pl-r5`, `ru-r2`, `tr-r1`, `id-r2` e `de-r3` sono stati ridotti `segment_words` a `400–490` e `min_words` a `1500`. Complici la formula `effective_min = min(explicit_min, target * 0.60)` in `segment_validation_rules.go:105`, i master prodotti risultano fuori specifica:
   - **PL r5** (`1a786249`): `291 / 287 / 336 / 284 / 410` (4/5 scene < 400)
   - **RU r2** (`11dfab7c`): `279 / 284 / 309 / 281 / 286` (5/5 scene < 400)
   - **TR r1** (`1ce85f2b`): `273 / 304 / 319 / 310 / 291` (5/5 scene < 400)
   - **ID r2** (`ebed47f0`): `334 / 340 / 327 / 456 / 391` (4/5 scene < 400)
   - **DE r3** (`e71005e7`): `319 / 316 / 292 / 386 / 404` (4/5 scene < 400; `DE r1` `9c9cb91f` era invece `543/594/487/536/519`).

## Correzione richiesta

- **Handoff VRAM esplicito**: invece di affidarsi solo al timer passivo `keep_alive=2m`, scaricare esplicitamente il modello Ollama (`keep_alive: 0`) al termine della fase `GENERATING_SCENE_TEXT` (o immediatamente prima di avviare il render GPU degli overlay) e mantenerlo caldo durante tutte e 5 le scene del job.
- **Analisi ritenzione superfici Vulkan in Chronon3d**: investigare perché `surfaces.physical_surfaces=357` (`job_persistent=351`) rimangono allocati tra job consecutivi sulla RTX A4000 e assicurare rilascio deterministico tra run.
- **Rispetto rigoroso del budget 400–700 parole**: ripristinare `segment_words: 600–670` (o correggere il floor silenzioso `target * 0.60` in `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go:105` quando `min_words` è esplicito) e tarare il timeout per segmento per lingue non-latine (`ru`, `tr`, `pl`) senza tagliare la lunghezza narrativa.

## Criteri di accettazione

- Zero errori `CompositeNode` framebuffer / VRAM durante 5+ run sequenziali consecutivi.
- Zero `PROVIDER_TIMEOUT` su `gemma4:e4b` con 5 scene × 400–700 parole.
- Tutte e 10 le lingue certificate hanno **ogni scena narrata compresa tra 400 e 700 parole**.
