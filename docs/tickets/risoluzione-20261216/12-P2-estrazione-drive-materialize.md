# 12 — [P2] Estrazione clip, upload Drive e `asset.text.materialize`: 25 s/clip, 207 s/job extract, 35 s/job materialize

**Data:** 2026-12-16
**Stato:** APERTO
**Area:** `refactored/internal/capabilities/assets/videomuscles/youtube_pipeline.go`, `internal/capabilities/mediaexec/cut_mode_resolver.go`, `internal/capabilities/youtube/ports/ports.go`, `refactored/internal/app/modules/assets/register_sourcing.go`, publisher Drive `youtube_clip` / `clip_metadata`
**Ticket master:** [perf-max-speed-audit-20261216/07](../perf-max-speed-audit-20261216/07-P1-estrazione-youtube-drive-sync-e-audio-compile-133s.md) (piano completo con righe di codice).

## Evidenza 16/12 (pre-deploy)

- `youtube.cut`: **777 run × 25,0 s** medi = 19.399 s (5,39 h); x264 canonico CPU a ogni taglio.
- `segment_fanout`: 94 × 168,4 s; `section_staging`: 94 × 85,0 s.
- `youtube_clip.extract`: **94 job × 207 s medi**, max **731 s** (totale 19.484 s).
- `asset.text.materialize`: **183 job × 35 s medi**, max **542 s** (totale 6.399 s).
- `youtube.transcript`: 4.678 s totali (1,3 h).
- Drive: **3.079 upload sincroni** oggi (1.544 `youtube_clip` + 1.535 `clip_metadata`) anche con `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`.
- Dedup: 772 finestre uniche su 777, solo 5 duplicate; 5 video su 89 estratti 2 volte; `YouTubeClipExistencePort.FindExistingClipID` dedup solo per URL (`internal/capabilities/youtube/ports/ports.go:218-227`), non per `(video_id, start_ms, end_ms)`.

## Soluzione passo-passo

### Intervento A — Taglio YouTube NVENC per clip destinate a overlay (25 s → 2–4 s/clip)
1. Aggiungi `extraction_target: "overlay" | "publish"` al payload/request (default `"publish"` retrocompatibile) e passalo a `mediaexec/cut_mode_resolver.go`.
2. Per `"overlay"` (Garlasco/Malanga passano sempre da Chronon3d): usa NVENC `-c:v h264_nvenc -preset p1 -cq 19` o `CutCopy` keyframe-aligned; marca l'asset `artifact_role=intermediate` (mai `assembly_ready` diretto).
3. Per `"publish"`: tieni il percorso canonico attuale.
4. Test: 3 clip campione overlay/publish; confronto durata, frame count, PSNR vs sorgente; `go test ./internal/capabilities/mediaexec/...` e test del resolver.

### Intervento B — Upload Drive asincroni (3.079 round-trip → 0 nel tempo parete)
1. Trova dove nascono i log `delivery: file published` (`destination=youtube_clip`, `destination=clip_metadata`) — vedi ticket 07 §Intervento B.
2. Sposta il backup/sync Drive di clip intermedie su outbox worker asincrono (come `VELOX_YOUTUBE_ASYNC_ENRICHMENT=true`) oppure rispetta `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables` saltando l'upload sincrono e caricando in background con rate limit.
3. I byte restano già in CAS locale + ObjectStore + catalogo PostgreSQL: nessuna perdita di dato.
4. Test: un job `youtube_clip.extract` non deve contenere chiamate Drive sincrone; verifica che l'outbox consegni dopo e che il manifest finale abbia l'ID Drive.

### Intervento C — Deduplica per finestra e riuso cache
1. Estendi `YouTubeClipExistencePort` con lookup `(video_id, start_ms, end_ms)` (indice unico su PostgreSQL media catalog) — vedi ticket 07 §Intervento C.
2. In `register_sourcing.go`, prima di creare un `youtube_clip.extract`, cerca l'esistente e riusa `clip_id`/asset.
3. Verifica su un lotto con clip condivise: zero nuovi `youtube.cut` per finestre già presenti.

### Intervento D — `asset.text.materialize` (183 job × 35 s, max 542 s)
1. Prima esamina un job lento: `job_steps`/`run_operation_observations` di un `asset.text.materialize` da > 500 s, per capire se il tempo è rete/yt-dlp, DB o Ollama.
2. Se è fetch/estrazione sottotitoli: applica singleflight per `video_id` (i video condivisi tra episodi materializzano più volte lo stesso testo) e cache su transcript esistente (unifica con `/api/clips/transcript`).
3. Se è persistenza: batch insert e indici; evita 2 chiamate per la stessa clip condivisa tra episodi.
4. Criterio: p95 materialize < 10 s, zero materialize duplicati per lo stesso `(video_id, language)` nella stessa finestra.

## Verifica end-to-end

- Rifai un episodio Garlasco/Malanga con almeno 20 clip: `youtube.cut` medio < 5 s; `youtube_clip.extract` < 90 s; `asset.text.materialize` p95 < 10 s; zero upload Drive sincroni nel tempo del job; manifest su Drive completo dopo il drain outbox.
- Controlla che i video finali siano identici (stesse durate/stream, PSNR/SSIM nella soglia del ticket 04).

## Criteri di chiusura

- [ ] `youtube.cut` medio ≤ 5 s/clip per overlay e baseline publish invariata.
- [ ] Nessun upload Drive sincrono per `youtube_clip`/`clip_metadata`.
- [ ] Dedup per finestra attivo (0 riestrazioni di finestre esistenti su un lotto di prova).
- [ ] `asset.text.materialize`: piano e implementazione con p95 < 10 s.
