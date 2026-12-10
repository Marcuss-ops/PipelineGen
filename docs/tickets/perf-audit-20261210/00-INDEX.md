# Audit prestazioni 2026-12-10 — indice

Audit verificato su codice e unit systemd live il 2026-12-10. Ogni ticket
contiene: sintomo misurato, causa con file:riga, fix applicato nel repository,
parte che richiede deploy esterno, verifica e rollback.

| # | Blocco | Esito nel repository | Deploy/live necessario |
|---|--------|----------------------|------------------------|
| 18 | A1 — embedding server su CPU e encode sull'event loop | **fatto** (`asyncio.to_thread` su text/visual/audio) | unit live su `cuda` + restart |
| 19 | A2 — doppio freno yt-dlp e `--version` per chiamata | **fatto** (guard con cache, gate 6, section concurrency configurabile) | restart Producer |
| 20 | A3 — freni legacy config/systemd | **fatto** (pool 16, cuts 5, delivery deferred, reranker off, log info, Chronon B) | rimuovere drop-in live |
| 21 | A4 — Master shadow 4x I/O, Worker prefetch 2 | **bloccato** (altro repo/deploy) | DataServer + Worker 57 |
| 22 | B5 — relay Drive pass-by-value | **fatto** (`*Session`) | deploy DataServer |
| 23 | B6 — fetch pubblico Drive prima di OAuth | **fatto** (solo senza OAuth) | deploy DataServer |
| 24 | B7 — overlap render/upload, cooldown 30s, wake READY | **parziale** (3 dei 4 fix) | deploy Master + Worker |
| 25 | B8 — Notifier condiviso, SubmitBatch sveglia 1 | **fatto** (state notifier separato, Broadcast) | deploy RenderingGen queue |
| 26 | B9 — L2 fredda, re-hash StagingFinalize, fsync inutile | **parziale** (fsync dopo rename; gli altri due motivati) | deploy RenderingGen |
| 27 | C10 — sha256sum fork, hwaccel non cachati, `-ss` | **parziale** (sha2 in-process, cache hwaccel; `-ss` rinviato) | rebuild binari |
| 28 | C11 — verifiche/trasferimenti seriali | **parziale** (3 ffmpeg paralleli; resto pianificato) | rebuild RenderingGen/Worker |
| 29 | C12 — pausa 60s tra longform | **fatto** (cadenza 5s; handoff esatto documentato) | restart Producer |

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

## Ordine di deploy consigliato

1. Producer (18, 19, 20, 29): rebuild, restart, verificare `/ready`.
2. DataServer + Worker 57 (21, 22, 23, 24): deploy congiunto.
3. RenderingGen queue/worker (25, 26, 28): deploy congiunto.
4. BrainRust (27, 28): rebuild `bin/pipelinegen-muscles`.
