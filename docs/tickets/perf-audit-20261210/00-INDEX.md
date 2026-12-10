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
| 32 | BrainRust `HEAD` non compila da checkout pulito (simboli solo nel working tree) | **fatto** (`07caec1`): config/cut/encoder completati, build pulita + 171 test | set completo installato e verificato |
| 34 | Master 51 / Worker 57: deploy e canary bloccati | **aperto**: manca una credenziale SSH per `51.91.11.36` | fornire SSH; poi deploy `f52a42b5`, canary 3 artefatti, log incidente 03 |

## Esecuzione 2026-12-10 (sera)

Commit: `refactored` `6f8b4b9d3` (errore identità) + `0b4d53353` (SigLIP);
`VeloxEditiingg` `4509c8be` + `f52a42b5`; `RenderingGen` `a0c414e`; `BrainRust` `6b0409e` +
`c1504f4` + `07caec1` (quest'ultimo rende compilabile un checkout pulito, ticket 32).
Merge con i fix asset della sessione Codex: `integration/20261210` = `f7cdd82ac`
(include `2ce20dc0b`, `6bbb83719`, `7c8998e03`, `e39122d62`); build Producer
`3220388458eb19050e073f70648bf811e4ae919e968a262a5c520c38540ecef5`, `go build ./...`
e `TestPlanAssets` verdi.

Live già applicato: `media-manifest.conf` disattivato, `chronon3d-b` con
session reuse, embedding server con SigLIP nativo e `sentencepiece` di sistema.
Il Producer live è `1d0a19ff9` (ramo `deploy/20261210`, deploy 19:59Z, PID
1238676, sha256 `e697d591…`): contiene `6f8b4b9d3`, `0b4d53353`, i fix asset
Codex `f7cdd82ac`, la mainline `223e7f119`/`4c30233b6` e `e3eed6f3c`;
`/ready` è `ready` con `running_jobs=0`. Sono installati RenderingGen
`a0c414e` (queue+worker) e il set BrainRust completo da `07caec1`
(`semantic-engine d19c0b23…`, `pipelinegen-muscles 0057e6a9…`, manifest
`worktree_dirty=false`); `make verify-rust-binary` è verde.
Il retry `job_1796926146287952447_0021e023` è stato dead-letterato alle 19:11;
il successivo `job_1796930241306232240_b41784ce` è fallito alle 19:34 con un
**secondo** remote job `job_5c5f58e00c4f4d49` `CANCELLED` e un asset diverso
ancora `DOWNLOADING` (`assets_failed=0`). Non è un asset corrotto: la
cancellazione avviene durante `asset_preparation` sul Worker 57. Vedi
[incidente 03](../incident-2026-12-10/03-remote-final-job-cancelled-asset.md).

Restano: deploy di Master 51 / Worker 57, canary enforce e misure live; il
blocco SSH e la procedura di sblocco sono nel ticket
[34](34-master51-worker57-deploy-ssh.md). Producer, RenderingGen e il set
BrainRust completo sono installati e attivi; il job Belén/Stefano resta aperto
perché il Worker 57 cancella i remote job durante la preparazione asset
(incidente 03). Il piano dettagliato è in
[31-ESECUZIONE-E-PROSSIMI-PASSI.md](31-ESECUZIONE-E-PROSSIMI-PASSI.md).

## Audit ecosistema del 10 dicembre (sera)

Le 24 attività del nuovo audit esterno sono registrate in
[`../ecosystem-audit-20261210/00-INDEX.md`](../ecosystem-audit-20261210/00-INDEX.md).
Due fix chiusi in quella sessione: l'ordinal deterministico delle scene in
streaming e il rifiuto delle identità Drive ambigue nel consumer final job.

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
