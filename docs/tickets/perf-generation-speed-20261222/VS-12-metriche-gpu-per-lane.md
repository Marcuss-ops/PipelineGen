# VS-12 · Misurazione delle risorse GPU per singola lane

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P1
**Area:** `RenderingGen/renderinggen/internal/workermetrics/metrics.go`, `RenderingGen/renderinggen/internal/metricnames/`, `refactored/tests/operational/measure_gpu_admission.sh`, dashboard/alerting
**Evidenza:** campione breve su RTX A4000: SM 30–37%, encoder 3–6%, decoder 2–5%, ~48 W su 140 W, VRAM 5,6–5,8 GB su 16.376 MiB. Nessuna serie Store temporale per lane; la decisione sulle lane poggia su `nvidia-smi` manuale.

[Indice della wave](00-INDEX.md) · Correlati: [VS-07](VS-07-benchmark-lane-gpu.md), [VS-08](VS-08-allineamento-admission-worker-socket.md)

## Problema ed evidenza verificata

Il worker espone già metriche utili:

- `renderinggen_worker_lane_wait_seconds` (prep→GPU);
- `renderinggen_worker_phase_duration_seconds{phase="render"}`;
- `gpu_lanes_effective` e il conteggio dei socket daemon;
- `gpu_lane_wait_ms/us` sugli artefatti.

Manca la dimensione "quanta GPU consuma una lane": VRAM, SM, encoder, decoder, potenza. È la metà della decisione VS-07: senza peak VRAM non si può certificare 3 lane, senza SM/encoder non si capisce se la lane è compute-bound o encoding-bound.

## Soluzione passo per passo

1. **Definire il set minimo di metriche per lane**, con etichette a bassa cardinalità (`lane_index`, `job_kind`, non `clip_id`):
   - `renderinggen_gpu_memory_used_bytes{lane_index}` (campionata all'inizio/fine render e al peak);
   - `renderinggen_gpu_sm_utilization_ratio`, `..._encoder_utilization_ratio`, `..._decoder_utilization_ratio`;
   - `renderinggen_gpu_power_watts`;
   - `renderinggen_gpu_lane_render_seconds{lane_index}` istogramma;
   - `renderinggen_gpu_lane_wait_seconds{lane_index}`.
   Usare NVML (via dependency esistente o `nvidia-smi --query-gpu` come fallback) con sampling a 200 ms; **non** lanciare un processo per frame.
2. **Correlare la metrica al render**, non solo al processo: all'inizio di `RunGPU` registrare `start_ts` e `lane_index`; alla fine allegare all'artefatto `gpu_peak_vram_bytes`, `sm_util_p50/p95`, `power_p50` e `lane_wait_ms`. Il DB dei job diventa la fonte storica per il benchmark.
3. **Esporre il picco per job** nel progresso e nel report: `VRAM peak 6,1 GB / 16,4 GB` con confronto alla soglia certificata. Non mostrare solo l'attuale `memory.used`, che sottostima il peak.
4. **Alerting**:
   - VRAM peak > 80% della capacità → bloccare l'aumento di lane (VS-07);
   - errori Vulkan/CUDA in due render consecutivi → fail-fast del job e segnalazione;
   - `lane_wait p50 >= render p50` → warning "too many lanes per socket" secondo `LaneParityGuidance`;
   - potenza costante a 48 W con SM basso → sospettare che il lavoro sia altrove (CPU/compositing, VS-09).
5. **Dashboard** con tre pannelli: (a) lane occupate vs render completati/minuto, (b) VRAM peak per lane, (c) SM/encoder/decoder/potenza. Aggiungere il link al ticket VS-07.
6. **Raccogliere un baseline di 24 h** prima di qualsiasi modifica di configurazione: distribuzioni, non medie. La media di un campione di 30 secondi ha portato all'ipotesi "48 W = margine"; serve il p95.
7. **Verificare l'impatto di TTS/Whisper**: etichettare anche i processi non-render nel pannello potenza; se l'aumento delle lane degrada la sintesi vocale, il guadagno video/ora può essere negativo.

## Test da aggiungere

- `workermetrics_gpu_test.go`: la registrazione di due render su lane diverse produce due serie distinte e peak corretti.
- `gpu_sample_test.go`: sample sintetici con SM/VRAM noti → percentili corretti.
- Test di assenza di label ad alta cardinalità: campione su 100 job → numero di serie costante.

```bash
cd RenderingGen/renderinggen
go test ./internal/workermetrics ./internal/metricnames -run 'GPU|Lane' -count=1
curl -sS http://127.0.0.1:8080/metrics | grep -E 'renderinggen_gpu_|gpu_lanes_effective'
nvidia-smi --query-gpu=name,memory.total,memory.used,utilization.gpu,utilization.encoder,utilization.decoder,power.draw,power.limit --format=csv -lms 200 -c 30
```

## Criteri di chiusura

- [ ] Metriche per lane esposte in `/metrics` e allegate all'artefatto.
- [ ] Baseline 24 h con p50/p95 salvata in `ops/benchmarks/gpu-lanes-20261222/gpu-baseline.json`.
- [ ] Alert VRAM/lane-wait attivi e provati con un test sintetico.
- [ ] Vs-07 aggiornato con la baseline prima della decisione finale.

## Non fare

- Non usare `nvidia-smi` in un loop dentro il per-corso di rendering: troppo costoso e non correlato alla lane.
- Non mettere `clip_id` o `job_id` come label Prometheus: cardinality esplosiva con 840 render/giorno.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Gauge e istogrammi per lane in `RenderingGen/internal/workermetrics/metrics.go` con `ObserveGPUSample`; test dedicati.

**Verifica eseguita:** `go test ./internal/workermetrics -count=1` → OK (anche `internal/config`, `internal/chronon` OK).

**Resta per la chiusura:** Campionamento reale su `/metrics`: una serie per lane, VRAM e frame/s coerenti con il benchmark VS-07.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Campionamento reale su `/metrics`: una serie per lane, VRAM e frame/s coerenti con il benchmark VS-07.

**Nota di verifica:** il comando va eseguito in `RenderingGen/renderinggen`: `go test ./internal/workermetrics ./internal/metricnames -run 'GPU|Lane' -count=1` → OK. Non è riproducibile dalla root `refactored`. Resta il campionamento reale su `/metrics` con una serie per lane.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.

---

## Completamento offline — 22/12 16:30 UTC

**Completato:** `scripts/collect-gpu-baseline.py` raccoglie le serie per-lane dal worker `:8085/metrics`, calcola p50/p95 dagli istogrammi (non da gauge) e scrive `ops/benchmarks/gpu-lanes-20261222/gpu-baseline.json`. Una corsa da 24 h senza campioni per-lane esce 1 con `status=NO_SAMPLES`: la baseline non può essere inventata.

**Comandi eseguiti:**

```bash
python3 scripts/collect-gpu-baseline.py --once --out .cache/gpu-baseline-smoke.json
# NO_SAMPLES 1 scrape, 0 lane — corretto finché ObserveGPUSample non è chiamato da un render reale
```

**Resta per la chiusura live:** (1) chiamare `ObserveGPUSample(lane, sample)` nel percorso di render RenderingGen; (2) eseguire la raccolta per 24 h con almeno un job reale; (3) configurare e provare gli alert VRAM/lane-wait con un test sintetico; (4) aggiornare VS-07 con la baseline prima della decisione finale.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
