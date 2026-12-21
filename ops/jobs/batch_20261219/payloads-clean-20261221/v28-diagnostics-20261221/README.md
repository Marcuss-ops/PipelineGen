# Villa Milano v28 — diagnosi V28-03 (2026-12-21)

## Stato locale V28

- Job: `job_1797858758222284327_65742a52`
- Run durevole: `run_b6760836-a376-4cc6-a9b6-e328fb8a6408`
- Stato job: `FAILED` in `PUBLISHING_DOCUMENTS` (retry_count 0, max_retries 3)
- Errore: `segment-0211` chiede 336 frame (14 s) all'asset `5ffef3ae...`, che nel vecchio piano risultava di 168 frame (7 s).
- Checkpoint durevole: 171 render localizzati + audio finale certificato.
- `final_audio_sha256`: `b7843899dbd8d31afbd3dcad3cc254174fd2209157f9fb0322a3331d4a808122`.
- File audio e 171 oggetti dei render esistono ancora nell'object store; 47 percorsi locali storici erano condivisi tra varianti diverse.

## Revisioni richieste

Trovate nel checkpoint durevole e nei manifest cache di RenderingGen:

| Revisione | Scena | Clip | Frame | Durata | SHA-256 completo |
| --- | --- | --- | ---: | ---: | --- |
| `8222b77cd4e3f2a1` | `finaljob-post-segment-clip-description-001` | `yt_NvN20PiwvMo_44_58_v1` | 168 | 7 s | `f04bab8b8ed82ecd193de11457ec9cedd90906b37b7b0dfd0a3ed3a4c6e5e9e1` |
| `e7f0b38d7f89d1ed` | `finaljob-post-segment-epilogo-finale` | `yt_NvN20PiwvMo_44_58_v1` | 336 | 14 s | `5ffef3ae70d136bef041fc2525a82d8929d336fc1fd4245c27957ea2aa537367` |

La verifica fisica è in `sha256sums.txt`, `ffprobe-*.json` e `variant-revisions.json`.
Entrambe le varianti sono copiate in `variants/` e sono presenti come oggetti immutabili nell'object store.

## Ricompilazione offline

Comando eseguito con il codice V28-01/V28-02 corretto, senza inviare nulla al Master:

- Piano compilato: `v28_offline_compiled_plan.json`
- SHA-256 piano: `e294e8d4f9d7da151afebfe4437e08e763a6a25990820a8ece349af0c405f39c`
- 309 segmenti, 172 asset, durata `2669174000` us
- `segment-0211`: 336 frame, `source_duration_us=14000000`, asset `5ffef3ae70d136bef041fc2525a82d8929d336fc1fd4245c27957ea2aa537367` (336 frame/14 s/24 fps)
- `clip-description-001` (segmento `segment-0005`): asset `f04bab8b...` (168 frame/7 s, italiano)
- `epilogo-finale` (segmento `segment-0211`): asset `5ffef3ae...` (336 frame/14 s, italiano)
- Asset fisici e posizioni della timeline sono distinti; il validatore non trova finestre o tuple frame/durata incoerenti.

Dettaglio in `offline-rebuild-validation.json` e `v28_offline_rebuild_meta.json`.

## Stato remoto e chiusura (2026-12-21)

- v33 (`job_d4f34bddfa020fc6` sul Master) è stato annullato dal job owner il 2026-12-21 14:41:49 UTC; non ha prodotto artifact né consegna Drive.
- Per il job V28 non esiste un `remote_final_job_id`: il fallimento è avvenuto prima del PREPARE.
- Non risulta alcun MP4 finale v28 consegnato su Drive.

## Correzioni e deploy

- V28-01/V28-02: commit `f9c20c111` (`fix(v28): isolate localized MP4 variants and reject incoherent final-job assets`).
- Gate statico `os.TempDir()` della cache yt-dlp: commit `30817ada8` (`fix(downloader): put yt-dlp info cache under configured temp path`).
- `go test ./... -count=1`: passato su tutto il repository dopo entrambi i commit.
- Servizio live: `pipelinegen.service` gira con `858a02bee` (discendente dei commit sopra), `binary_sha256=1eb774c3ba9ab65b71c1942470feb8ba0b41c06285b8431e2d49e98dbac2051e`, `git_dirty=false`, PID 789508, avviato alle 15:42:51 UTC. L'hash di `/proc/789508/exe` coincide con `bin/pipelinegen` e `/health` conferma l'identità.

## Decisione operativa

Su richiesta esplicita dell'utente **il job V28 non è stato rilanciato**: `job_1797858758222284327_65742a52` resta `FAILED` con `retry_count=0`, nessun nuovo PREPARE e nessuna consegna Drive. Il ticket V28-03 resta aperto perché la chiusura live richiederebbe replay, verifica Master/Worker e un MP4 finale su Drive.

Se in futuro verrà richiesto il replay, ripartire dal piano offline qui conservato (`e294e8d4f9d7da151afebfe4437e08e763a6a25990820a8ece349af0c405f39c`) e confrontarne l'identità con il Master prima di qualsiasi invio. Non usare `858a02bee`/`30817ada8` come prova che il job sia stato recuperato: attestano solo che il codice corretto è deployato.
