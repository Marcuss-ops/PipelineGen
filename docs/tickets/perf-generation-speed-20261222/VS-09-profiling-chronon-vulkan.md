# VS-09 · Profiling Chronon Vulkan per passaggio

**Stato:** BLOCCATO — serve binary strumentato e canary
**Priorità:** P1
**Area:** `Chronon3d/` (renderer Vulkan, compositor, subtitle/text layers, resources), `ChrononPlugin/`, `RenderingGen/renderinggen/internal/chronon/`
**Evidenza:** clip reale da 240 frame (10 s @ 24 fps) durante Sauce 02: render 11.486 ms, encode 75,50 ms, writer encode 265,65 ms, wall 11.661 ms, attesa coda FFmpeg 5,94 ms, backpressure 3,92 ms, startup 106,92 ms. Velocità ~20,6 fps. Quattro cue ASS → layer di testo GPU, piano con 12 layer.

[Indice della wave](00-INDEX.md) · Correlati: [VS-07](VS-07-benchmark-lane-gpu.md), [VS-10](VS-10-percorso-sottotitoli-specializzato.md), [VS-11](VS-11-emissione-avcc-canonico.md)

## Problema ed evidenza verificata

Il 98,5% del tempo è nel render dei frame, non nell'encode (75 ms), non nella coda FFmpeg (5,94 ms), non nello startup (107 ms). Ottimizzare preset NVENC, bitrate, avvio processo, hash finale o polling HTTP non tocca il collo.

Il profiling per passaggio non esiste ancora: sappiamo solo il totale `render`. Per decidere cosa riscrivere serve una scomposizione dentro Vulkan.

## Soluzione passo per passo

1. **Fissare il corpus di profiling**: 10 clip reali Sauce Walka (5 con sottotitoli bruciati, 5 senza), 240 frame ciascuna, 1920×1080 @ 24 fps, Vulkan H.264 NVENC preset P1, native surface, lo stesso piano 12 layer del campione. Salvare i piani in `Chronon3d/tools/profiling/corpus-20261222/` con hash.
2. **Strumentare i confini di passaggio** con timer CPU/GPU separati (non un unico `render_ms`):
   - decode → upload texture/surface;
   - compositing per layer (testo ASS, immagini, effects, background blur, clip card);
   - sincronizzazioni CPU/GPU (`vkQueueSubmit`, fence/wait, semaphore);
   - presentazione superficie nativa / handoff NVENC;
   - framebuffer e passaggi intermedi (allocazioni, clear, resolve, blit);
   - riutilizzo risorse (cache pipeline, descriptor set, shader, font atlas).
   Usare timestamp query Vulkan dove disponibile; altrimenti `QueryPerformanceCounter` attorno a ogni fase con `CALIPER`/macro equivalente, disattivabile in produzione.
3. **Aggregare per frame e per layer**: output JSON con `phase`, `p50_us`, `p95_us`, `max_us`, `layer_kind`, `layer_count`. Il confronto tra 4 cue e 12 layer deve mostrare quanto costa ogni layer di testo GPU.
4. **Separare il costo dei sottotitoli**:
   - misurare lo stesso clip con burn-in disattivato;
   - misurare con 1, 4, 12 cue;
   - misurare con font atlas caldo e freddo.
   È il dato che sblocca VS-10: se il testo domina, un percorso specializzato ha senso; se domina il blit generico, no.
5. **Misurare il riutilizzo risorse** tra frame consecutivi: quante pipeline/descriptor vengono ricreati per frame? Un costo costante per frame su 240 frame spiega molto più di uno startup di 107 ms.
6. **Analizzare il rapporto CPU/GPU**: se i timer GPU mostrano attesa su fence, il problema è sincronizzazione; se la CPU è occupata a comporre il command buffer, il problema è overhead di submission. Le due soluzioni sono diverse e non vanno mischiate.
7. **Produrre una decisione scritta**, non un refactoring automatico: `Chronon3d/docs/tickets/TICKET-PROFILING-20261222-VS09.md` con classifica dei cinque passi più costosi e una raccomandazione per ciascuno (riscrivere / ottimizzare / lasciare stare). Collegare VS-10 e VS-11 a questa decisione.
8. **Verificare che il profiler non alteri i byte**: render con e senza strumentazione → stesso SHA. Il profiling non può diventare una variazione di profilo.

## Test da aggiungere

- `phase_timer_fixture_test.go`: timer per fase su un frame sintetico → somma dei tempi coerente con il wall complessivo.
- `profiling_byte_parity_test.go`: render con e senza strumentazione → stesso SHA.
- `subtitle_cost_test.go`: 0/1/4/12 cue → costo per layer cresciuto in modo monotono e registrato nel report.

## Comandi

```bash
cd Chronon3d
# comandi esatti da definire con il team Chronon; il punto di ingresso è il daemon ipc
# usato dal worker: profile gpu-vulkan-native, encode_preset p1, pipe_pixfmt nv12.
ls tools | head -50
cd ../RenderingGen/renderinggen
grep -n 'encode_preset\|no_dirty_rects\|mode:' config.yaml | head -20
```

## Criteri di chiusura

- [ ] Corpus congelato e hash registrati.
- [ ] Timer per passaggio attivi e disattivabili senza cambiare SHA.
- [ ] Report con p50/p95 per fase, layer e cue.
- [ ] Decisione esplicita su cosa ottimizzare; VS-10/VS-11 aggiornati di conseguenza.
- [ ] Nessuna modifica a preset/bitrate giudicati non colpevoli.

## Non fare

- Non partire da NVENC preset P1: l'encode è lo 0,65% del tempo misurato.
- Non ottimizzare la coda FFmpeg (5,94 ms) o lo startup (107 ms su 11,6 s): guadagni marginali.
- Non sostituire il grafo grafico "perché sembra generico": servono i numeri per passaggio prima di riscrivere.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Domande di profiling e passaggi da misurare già definite nel ticket; nessun codice di produzione toccato.

**Verifica eseguita:** Nessun test eseguibile: il target richiede Chronon3D instrumentato, non un’unit test..

**Resta per la chiusura:** Raccogliere timer Vulkan per passaggio su 20 clip reali e decidere se il collo è encode, overlay o canonicalizzazione.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** BLOCCATO — serve binary strumentato e canary — **non chiuso**.

**Manca per la chiusura:** Raccogliere timer Vulkan per passaggio su 20 clip reali e decidere se il collo è encode, overlay o canonicalizzazione.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
