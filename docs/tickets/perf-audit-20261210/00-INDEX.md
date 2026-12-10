# Audit prestazioni 2026-12-10 — indice

Audit verificato su codice e unit systemd live il 2026-12-10. Ogni ticket
contiene: sintomo misurato, causa con file:riga, fix applicato nel repository,
parte che richiede deploy esterno, verifica e rollback.

| # | Blocco | Esito nel repository | Deploy/live necessario |
|---|--------|----------------------|------------------------|
| 18 | A1 — embedding server su CPU e encode sull'event loop | **fatto** (`asyncio.to_thread`, device per modello, SigLIP nativo `0b4d53353`) | **live verificato**: E5 768d CUDA, SigLIP 1152d CPU |
| 19 | A2 — doppio freno yt-dlp e `--version` per chiamata | **fatto** (guard con cache, gate 6, section concurrency configurabile) | restart Producer (build nuovo) |
| 20 | A3 — freni legacy config/systemd | **fatto** (pool 16, cuts 5, delivery deferred, reranker off, log info, Chronon B) | live: Chronon B sì, manifest disattivato; `SPLIT_PREPARE` tenuto come guardia |
| 21 | A4 — Master shadow 4x I/O, Worker prefetch 2 | **fatto codice** (`4509c8be`): enforce, prefetch 6, chunked, transport pooled | deploy Master/Worker + canary 3 artefatti |
| 22 | B5 — relay Drive pass-by-value | **fatto** (`*Session`) | deploy DataServer |
| 23 | B6 — fetch pubblico Drive prima di OAuth | **fatto** (solo senza OAuth) | deploy DataServer |
| 24 | B7 — overlap render/upload, cooldown 30s, wake READY | **fatto** (`4509c8be` + `f52a42b5`): tick asincrono, cooldown, wake, certify→prefetch, executor versionati | deploy Master + Worker |
| 25 | B8 — Notifier condiviso, SubmitBatch sveglia 1 | **fatto** (state notifier separato, Broadcast) | deploy RenderingGen queue |
| 26 | B9 — L2 fredda, re-hash StagingFinalize, fsync inutile | **fatto** (`a0c414e`): `PutReaderFile`, `PutStagedFile`, finalizer/prescale paralleli | deploy RenderingGen |
| 27 | C10 — sha256sum fork, hwaccel non cachati, `-ss` | **fatto 27.1/27.2** (`6b0409e`, `c1504f4`); 27.3 rinviato con piano | rebuild binari |
| 28 | C11 — verifiche/trasferimenti seriali | **fatto** (`4509c8be`, `a0c414e`): ffmpeg, known SHA, immagini, range | rebuild RenderingGen/Worker |
| 29 | C12 — pausa 60s tra longform | **fatto** (cadenza 5s; handoff esatto documentato) | restart Producer (build nuovo) |
| 30 | SigLIP via SentenceTransformer + sentencepiece assente | **fatto** (`0b4d53353`) | **live verificato**: testo/immagine/batch 1152d |

## Esecuzione 2026-12-10 (sera)

Commit: `refactored` `6f8b4b9d3` (errore identità) + `0b4d53353` (SigLIP);
`VeloxEditiingg` `4509c8be` + `f52a42b5`; `RenderingGen` `a0c414e`; `BrainRust` `6b0409e` +
`c1504f4` (solo indentazione).

Live già applicato: `media-manifest.conf` disattivato, `chronon3d-b` con
session reuse, embedding server con SigLIP nativo e `sentencepiece` di sistema.
Il Producer è stato riavviato alle 17:23 su `452ba2207`, ma alle 17:39 una
sessione Codex concorrente ha distribuito `6bbb83719` (worktree
`/tmp/pipelinegen-stock-dedupe`): stesso messaggio diagnostico, **non** i nostri
commit. Il rebuild mainline va coordinato, non sovrascritto.

Restano: rebuild/deploy del Producer e dei binari Master 51 / Worker 57 /
RenderingGen / BrainRust, canary enforce, riparazione del job Belén/Stefano e
misure live. Il piano dettagliato è in
[31-ESECUZIONE-E-PROSSIMI-PASSI.md](31-ESECUZIONE-E-PROSSIMI-PASSI.md).

## Verifica eseguita il 2026-12-10

```bash
cd refactored && go build ./... && \
  go test ./internal/platform/config/ ./internal/platform/downloader/ \
          ./internal/capabilities/scripts/jobs/
python3 -m py_compile scripts/services/embedding_server/{text,visual,audio}.py
bash -n scripts/yt-dlp-pipeline

cd VeloxEditiingg/DataServer && go build ./... && \
  go test ./internal/grpcserver/ ./internal/deliveries/providers/ ./internal/assets/
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go && go build ./...

cd RenderingGen/queue && go test ./internal/service/
cd RenderingGen/renderinggen && go build ./internal/media/ ./internal/storage/ && \
  go test ./internal/media/ ./internal/storage/

cd BrainRust && cargo check -p pipelinegen-muscles --offline
```

Tutti verdi. Il guard yt-dlp è stato misurato con un finto binario: due
invocazioni del wrapper, **una sola** esecuzione di `--version`.

Aggiunte della sera: `go test ./internal/capabilities/scripts/finaljob/ -run
TestPlanAssets` (errore identità), `go test ./internal/deliveries/ -run
TestTickReturnsWhileDeliveryIsInFlight`, `cargo check -p pipelinegen-muscles
--offline`, e la verifica live degli endpoint embedding.

## Ordine di deploy consigliato

1. Producer (18, 19, 20, 29): rebuild, restart, verificare `/ready`.
2. DataServer + Worker 57 (21, 22, 23, 24): deploy congiunto.
3. RenderingGen queue/worker (25, 26, 28): deploy congiunto.
4. BrainRust (27, 28): rebuild `bin/pipelinegen-muscles`.
