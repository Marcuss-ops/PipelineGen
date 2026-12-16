# Sprechi misurati nei job del 2026-12-16 — piano per la massima velocità

**Data:** 2026-12-16
**Fonte numeri:** `data/jobs/jobs.db.sqlite` (lette in sola lettura),
`data/observability/api_requests.db.sqlite` (`run_operation_observations`),
log `journalctl -u pipelinegen` / `renderinggen-worker`, payload
`ops/jobs/malanga_serie5_20261216/`, configurazione live.
**Perimetro:** job creati o eseguiti il 2026-12-16 fino alle ~16:20 UTC
(315 job, 974 render RenderingGen, 12 `script.generate` riusciti).
**Stato (2026-12-16 19:20Z):** wave **superata** dall'audit forense
[`../perf-max-speed-audit-20261216/00-INDEX.md`](../perf-max-speed-audit-20261216/00-INDEX.md)
(che corregge numeri e diagnosi dei ticket 01–08 e ha 9 ticket operativi):
02, 05, 06, 08 di quella wave sono deployati; 01/04 parziali; 03, 07, 09
ancora aperti. I ticket di questo file restano come misure originali; usare
il documento 10 dell'altra wave per lo stato live e l'analisi dei job
Garlasco/Malanga. Originale: tutti i ticket erano APERTI, nessuna modifica
di codice applicata da questo file.

## Come leggere i numeri

- **corsia** = secondo di render su una lane GPU. Due corsie attive oggi
  (`chronon3d` e `chronon3d-b`).
- **wall** = tempo di orologio del job.
- **queue wait** = tempo tra richiesta di render e inizio del render; è
  distinto dal tempo di render.
- I conteggi per data evento possono superare i 315 job creati oggi perché
  i deferral toccano anche job creati ieri.

## Ticket

| # | Priorità | Problema | Spreco misurato oggi | Guadagno atteso | Dipende da |
|---|---|---|---|---|---|
| [01](01-render-per-frame-cache-layer-statici-testo.md) | **P0** | Chronon ricostruisce ogni frame testi, ombre, maschere e layer statici | 974 render, 51.961 frame, 42.965 s-corsia = **11,93 ore-corsia** (~6 h wall su 2 corsie), 44,1 s per render, 40–77 ms/frame; 80–90% del wall | –30–50% del tempo frame sui piani reali | misura per-pass in 01 |
| [02](02-corsie-gpu-e-concorrenza-render.md) | **P0** | Solo 2 corsie GPU e gate a 2, con GPU al 40% e host 72% idle | coda render: 970 richieste, p50 **496 s**, p90 **2.301 s**, max **3.423 s** | +50–100% di render concorrenti (3–4 corsie), coda –50–67% | VRAM con Ollama carico |
| [03](03-longform-lane-deferral-e-retry-bug.md) | **P1** | Lane longform = 1, deferral ogni 5 s e race sul `Retry` | 16.869 `job_deferred` su 32 job; **250.745 warning** (67,1 MB = 54% del log); ~17.370 step `worker.execution` + 17.354 `post_writer_finalize` | lane 2, notifica alla liberazione, zero warning: elimina ~54% del log e l'attesa tra longform | 02 per la capacità GPU |
| [04](04-render-unico-episodio-invece-di-clip.md) | **P1** | 83 render per episodio (40 narrazione + 44 clip − 1), 83 passate x264 canoniche e concat | 83 render × 44,1 s = ~1 h-corsia per episodio; x264 canonico ~3.050 ms per clip (~254 s CPU/episodio) | 1 render per episodio+lingua, 1 passata canonica, niente concat; azzera 83 overhead di piano/receipt | 01 e 02 |
| [05](05-estrazione-clip-single-pass-e-riuso-cross-episodio.md) | **P1** | 3 transcode per clip; clip identiche riestratte tra episodi | 771 `youtube.cut` × 24,9 s = **19.225 s**; 93 fan-out × 168,5 s; 5 video su 89 doppi; 20–38 clip comuni tra episodi | –1 transcode per clip, 0 riestrazioni delle finestre già in catalogo | 04 per togliere il canonico iniziale |
| [06](06-preflight-errori-a-fine-corsa.md) | **P2** | Errori deterministici scoperti dopo TTS/render o in pubblicazione | falliti dopo 220 s, 390 s, 33 s, 1.157 s; 2 dopo 5 s per capability | fallire in preflight a costo ~0; pubblicazione idempotente | — |
| [07](07-endpoint-status-e-meno-polling-full.md) | **P2** | I wait script pollano `/api/jobs/:id/full` (pesante) | 22.536 richieste oggi × 345 ms medi = **7.787 s CPU** (~2,2 h) | endpoint `/status` <20 ms + attesa notificata; CPU quasi zero | — |
| [08](08-log-rumorosi-retention-e-db.md) | **P2** | Log ripetitivi e crescita DB | journal 124 MB/giorno (~418k righe); 54% warning di 03; `jobs.db.sqlite` 2,45 GB | log <30 MB/giorno; crescita DB ridotta | 03 |

## Ordine di esecuzione consigliato

1. **03** — fix piccolo e sicuro: toglie 250k warning e il rumore che
   nasconde i guasti veri. Il test del `Retry` è una singola funzione.
2. **01** — prima la misura per-pass su un `clip.render` reale (Passo 0);
   poi la cache dei layer statici. È la quota più grande del wall.
3. **02** — alzare le corsie dopo l'A/B VRAM con Ollama carico. Va fatto con
   la parità `RENDERINGGEN_GPU_SLOTS` / `worker.gpu_lanes`.
4. **04** — cambio di paradigma: piano unico per episodio. Parte solo dopo
   che 01 e 02 hanno reso il render per-frame più economico e parallelo.
5. **05** — estrazione a passaggio singolo e riuso per `(video, start, end)`.
   Il taglio del canonico intermedio si appoggia a 04.
6. **06 + 07 + 08** — igiene: preflight, endpoint leggero, log e retention.

## Guardrail comuni

- **Misurare prima di cambiare.** Ogni ticket ha un Passo 0 con il comando
  di misura. Senza il numero "prima" il ticket resta aperto.
- **Nessun `avcC` nuovo senza ricertificazione.** Vale il registro chiuso
  `internal/kernel/media/certified_video_identity.go` e il pacchetto
  `../perf-garlasco-longform-20261209/02-AVCC-RECERTIFICATION-PACKAGE.md`.
- **Un solo `avcC` per assemblaggio.** Un piano misto NVENC + x264 ricade
  sulla lane canonica; non allargare i gate senza test.
- **Nessun fallback silenzioso.** Flag di kill-switch documentati e
  reversibili; un errore nuovo è tipizzato e visibile.
- **Determinismo prima della concorrenza.** Alzare lane o fondere render
  richiede parità visiva e di bitstream provata, non solo più velocità.

## Collegamenti

- Ticket esistenti con la stessa causa: [`../cross-repo-waste-audit-20261211/17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md`](../cross-repo-waste-audit-20261211/17-chronon3d-gpu-decode-blur-static-layers-and-shader-fusion.md),
  [`../perf-garlasco-longform-20261209/01-gpu-lanes-serializzati-producer-renderinggen-chronon.md`](../perf-garlasco-longform-20261209/01-gpu-lanes-serializzati-producer-renderinggen-chronon.md),
  [`../perf-garlasco-longform-20261209/02-canonical-x264-dopo-nvenc.md`](../perf-garlasco-longform-20261209/02-canonical-x264-dopo-nvenc.md),
  [`../perf-extraction-20261210/00-INDEX.md`](../perf-extraction-20261210/00-INDEX.md).
- Architettura overlay: [`../../operations/TICKET-MAX-THROUGHPUT-OVERLAY-ARCHITECTURE.md`](../../operations/TICKET-MAX-THROUGHPUT-OVERLAY-ARCHITECTURE.md).
- Crescita DB e vacuum: [`../../operations/db-offline-vacuum-and-growth.md`](../../operations/db-offline-vacuum-and-growth.md).
