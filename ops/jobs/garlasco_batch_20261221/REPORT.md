# Batch Garlasco — video nuovi del 2026-12-21

## Obiettivo
Processare i 15 nuovi video Garlasco trovati con la ricerca del 21/12 (più i 3 del
job test pre-deploy) e verificare che tutto sia consegnato, indicizzato e
ricercabile via API media.

## Risultato

| Job dir | Video | Segmenti | Esito |
|---|---|---|---|
| `garlasco_test_20261221` (test pre-deploy) | 3 | 29 | 3/3 SUCCEEDED, verify ok |
| `garlasco_batch_20261221` | 15 | 132 | 15/15 SUCCEEDED, verify ok |
| **Totale** | **18** | **161** | **verify ok:true, issues:0** |

## Flusso
1. `youtube_search_videos.py` "garlasco interrogatorio sati" (20 risultati, 2
   duplicati Tg1 scartati, 3 già nel test → 15 nuovi)
2. Trascrizioni IT 15/15 (`clips_fetch_transcripts.py --job-dir`)
3. `gen.py` (ereditato da `garlasco_youtube_new_20261219`): editoriale italiano,
   finestre TV ≤15s, cartella `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`)
4. Build con builder patchato: 11 payload coverage OK; 4 skip (2 short senza
   buckets, 2 longform 105-156min) ricostruiti con `--allow-low-coverage
   --override-reason` singolarmente → 15 payload, 132 segmenti
5. Submit con chiavi `garlasco-batch-20261221-*` → 15× HTTP 200
6. Wait: 14/15 SUCCEEDED; `X6caFkueZ_o` FAILED su 1 segmento (yt-dlp "does not
   look like a Netscape format cookies file", transiente — cookie file integro:
   68 righe, riscritto alle 09:48). Resubmit r2 (`-r2-`) → SUCCEEDED in 15s
7. Verify: `ok:true, 15/15, 132 segmenti, 0 issues`

## Indicizzazione e ricercabilità (richiesta esplicita)
- **Postgres**: tutti gli asset presenti in `media_assets`
  (`index_state=INDEXED`, `lifecycle=ACTIVE`) con riga `media_embeddings`
  (`embedding_type=text`, model `intfloat/multilingual-e5-base`)
- **API `/api/media/search` (mode ann)**: test con frasi del trascritto reale →
  **18/18 video ritrovati** (14 su 3 frasi, i restanti 4 con query mirata;
  la maggior parte a rank 1-2). I primi controlli con 1 sola frase davano
  falsi MISS: 18 video sullo stesso caso competono fra loro nel ranking.
- Nota operativa: per cercare clip di un video specifico usare una frase
  distintiva presa DALLE FINESTRE del payload (o dal trascritto della finestra),
  non il nome editoriale parafrasato.

## Fix di pipeline live in questo deploy (commit e6eaad2/e6eaad4)
- `clips_payload_builder.py`: `snap()` mai oltre `safe_eof` (margine 5s), fasce
  coverage per short (<120s) e medio (<300s), `max_gap` soft-failure, build
  per-file con `build-summary.json`
- `clips_wait.py`: `--resume` reconcilia il checkpoint con `jobs.json`
  (niente più falsi FAILED da round vecchi)
- `cmd/velox/gc.go`: skip esplicito di `stock_pipeline_staging` nel GC var-tmp
  (RJ-02 difesa in profondità)
- Binari ricostruiti e `pipelinegen.service` riavviato prima del test

## Pulizia
MP4 locali consegnati eliminati post-verify (`data/media/clips/general`
550 MB → 1,1 MB; disco 50%, 155 GB liberi).

## Coperture override (4 payload, motivo registrato nel build)
`6PeIOwuK87c` (176s, buckets 1), `fAenS4z9HP0` (296s, buckets 1),
`X6caFkueZ_o` (105min, clips 8<30), `BxpA8jKYUKc` (156min, clips 8<30).
