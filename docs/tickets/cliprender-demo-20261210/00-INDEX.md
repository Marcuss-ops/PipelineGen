# ClipRender demo Albano/Romina — 2026-12-10

**Obiettivo:** dimostrare un render `clip.render` completo con sottotitoli
bianchi, stroke nero, plate colorato dietro i sottotitoli, griglia a pieno
canvas e **clip davvero arrotondata e tagliata** sopra una lastra sfocata,
senza bordo disegnato, a 1920×1080 e con durata ≤ 10 s, poi pubblicarlo sulla
cartella Drive richiesta.

**Payload:** `ops/jobs/albano-romina-demo-20261210/albano-romina-sub-bg-grid-demo.json`

**Sorgente:** `128795TMCnsXpL_Y4-sYbQUyYOaZETrKj` — “clip 09”, 8.041 s, da
*Belve 4 – Al Bano – 07032023*.

**Render ClipRender di partenza (pre-fix):** `cliprender_52769cdda131fe0bef8d5328`
(H.264 1920×1080 24 fps, AAC stereo, 2.367.969 byte, SHA-256
`4f0ce16b1192e13434f407bca1a3abe20fdbde1b7d9f382c08e5cb7ec79db0a9`).
Il piano contiene `source_frame.clip_radius_px: 30`, ma il lane GPU native
produceva angoli quadrati (ticket 07, **risolto**).

**Render finale nativo:** `cliprender_aa61cefe1482fb56df6bfe8e`
(H.264 1920×1080 24 fps, AAC stereo, 2.362.418 byte, SHA-256
`943d63032f08a1e9ab8f627a66af2b81cc8c0caa0bd3ad57a5674fd564fc14a2`,
`plan_sha256 b2b9671b…`, `gpu_readback_bytes 0`). Angoli arrotondati
applicati **sul device** da Chronon, nessun post-process.

**File finale consegnato:** “FULL GRID rounded transparent 1920×1080”,
2.362.418 byte, SHA-256
`943d63032f08a1e9ab8f627a66af2b81cc8c0caa0bd3ad57a5674fd564fc14a2`,
MD5 `59763e8244b46b4052c363fc56f7391b`, Drive
`1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU` nella cartella
`1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`
(<https://drive.google.com/file/d/1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU/view>).
È l'artefatto certificato, non un derivato: il vecchio file post-processato
(`12q4PiYWWcx…`, SHA `c417d8f1…`) è stato rimosso.

## Ticket aperti da questa sessione

| # | Ticket | Stato | Priorità |
|---|---|---|---|
| 01 | [GRID-FOREGROUND-VS-FULL-CANVAS](01-GRID-FOREGROUND-VS-FULL-CANVAS.md) | Risolto nel payload demo; default di prodotto ancora da decidere | P2 |
| 02 | [AUDIO-MONO-VS-CONTRACT-STEREO](02-AUDIO-MONO-VS-CONTRACT-STEREO.md) | Workaround di produzione attivo; fix definitivo aperto | P1 |
| 03 | [DELIVERY-DRIVE-NON-AUTOMATICA](03-DELIVERY-DRIVE-NON-AUTOMATICA.md) | Upload manuale eseguito; modalità automatica aperta | P2 |
| 04 | [NESSUN-TRIM-NEL-PAYLOAD](04-NESSUN-TRIM-NEL-PAYLOAD.md) | **Risolto** (2026-12-13): superato da `cliprender-styles/04`, campo `trim` | P2 |
| 05 | [BOUNDED-BOX-STROKE](05-BOUNDED-BOX-STROKE.md) | Risolto nel payload demo (stroke rimosso) | P3 |
| 06 | [CARD-SENAPE-VS-WHITE-FRAME](06-CARD-SENAPE-VS-WHITE-FRAME.md) | Superato: il bordo è stato rimosso, la clip è tagliata con `clip_radius_px` | P3 |
| 07 | [ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE](07-ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE.md) | **Risolto**: maschera applicata sul device (`mask_rounded_rect_surface`), fail-closed, 0 readback | P1 |
| 08 | [BUILD-TREE-VUOTO-E-DEPLOY-NON-RIPRODUCIBILE](08-BUILD-TREE-VUOTO-E-DEPLOY-NON-RIPRODUCIBILE.md) | Aperto: il build tree dichiarato non esiste, il deploy non è riproducibile | P2 |
| 09 | [WORKSPACE-TMP-E-PIANO-COMPILATO-PERSO](09-WORKSPACE-TMP-E-PIANO-COMPILATO-PERSO.md) | Aperto: il workspace `/tmp/renderinggen/jobs` viene cancellato a fine job | P2 |
| 10 | [MASK-APPLY-LOG-CELATO-DIETRO-DIAG](10-MASK-APPLY-LOG-CELATO-DIETRO-DIAG.md) | **Risolto**: log di successo sempre attivo (una riga per processo) + contatori `mask_*_frames` nel sidecar e nel job | P2 |
| 11 | [CACHE-PLAN-SHA-BLOCCA-RERENDER](11-CACHE-PLAN-SHA-BLOCCA-RERENDER.md) | **Risolto**: epoch del renderer nella fingerprint (`CHRONON3D_BUILD_SHA256`), `execution.force`, epoch in `/api/health` | P1 |
| 12 | [MASK-FIX-NON-COMMITTATO](12-MASK-FIX-NON-COMMITTATO.md) | **Risolto**: fix committato e pushato in Chronon3d `41b605b00` | P1 |
| 13 | [PRODUCER-SHA-FUORI-MAIN](13-PRODUCER-SHA-FUORI-MAIN.md) | **Risolto**: rebuild da `027a1a03b` e restart; `/health` attribuibile a `main` | P1 |
| 14 | [RECORD-BUILD-STALE](14-RECORD-BUILD-STALE.md) | **Risolto**: il ticket 07 distingue build, binario installato e commit | P3 |

## Cronologia della sessione

1. Primo render con `grid.scope=foreground`: la griglia copriva solo il box
   sorgente (85%), non tutto il frame. Asset
   `cliprender_3e3c5c8dae7358596cf99467`.
2. Secondo render con `grid.scope=full_canvas`: griglia sui 1920×1080 interi,
   ma lo `source_frame.stroke` nero creava una linea dura attorno alla clip.
   Asset `cliprender_7d7e4c6bb651a1c0a5cee095`.
3. Terzo render: full canvas + stroke rimosso, bordo crema. Asset
   `cliprender_57d18dd9d27497bfb2c971bc`.
4. Il bordo crema, con ombra e compressione, appariva **senape**. Testate tre
   varianti: card scuro (`cliprender_9ff1a4ed979f46ed2c2a032b`), frame bianca
   (`cliprender_c0f66c8822a310a0d172bf31`), clip flottante
   (`cliprender_950e75c6b601b71e4b04c2cf`). Scelta la **frame bianca**.
5. Il primo render della sessione (payload senza SFX) è fallito in settle con
   `channels 1 != 2`: la sorgente è mono e il contratto richiede stereo.
   Aggiunto il cue SFX da 250 ms già usato dai batch Albano; i render
   successivi sono passati.
6. Richiesta successiva: **niente bordo visibile**, il video deve essere
   davvero tagliato e arrotondato. Rimosso `source_frame.border`, aggiunto
   `background.mode=blur_source` e `clip_radius_px: 30`; tre varianti:
   `cliprender_52769cdda131fe0bef8d5328` (blur),
   `cliprender_221835f9f1cca4322eee840f` (blur + shadow),
   `cliprender_950e75c6b601b71e4b04c2cf` (nero). Il blur è la base scelta,
   ma gli angoli escono quadrati.
7. Diagnosi: il piano sigillato e il piano Chronon hanno `radius: 30`; il
   render di produzione usa `full_graph_native` /
   `surface_handoff_path=direct` e perde la maschera (ticket 07). Il render
   software/vulkan non-native arrotonda correttamente. Applicata la maschera
   in post-produzione e caricato il file finale su Drive.
8. Fix nativo: `MaskNode` non restituisce più la surface non mascherata quando
   il download fallisce (fail-closed) e la maschera viene applicata sul device
   con il nuovo op `mask_rounded_rect_surface` (coverage poligonale analitica
   in `fill_rect.comp` + `matte`, nessun readback). Build `video-dev` 745/745,
   binario installato e daemon riavviati (ticket 07 §0).
9. Verifica end-to-end: nuovo render `cliprender_aa61cefe1482fb56df6bfe8e`
   (`plan_sha256 b2b9671b…`, `gpu_readback_bytes 0`), arco da 30 px misurato
   con scarto ≤ 1 px, `(144,81)` = lastra e `(174,81)` = video. File nativo
   caricato su Drive al posto del post-processato; workaround ffmpeg rimosso.
   Scoperti e aperti i ticket 10 (log dietro la diagnostica) e 11 (cache per
   piano che blocca il re-render).
10. Ticket 10 risolto: `MaskNode` logga il successo una volta per processo
    senza env e incrementa `mask_native_applied_frames` /
    `mask_native_failed_frames` / `mask_cpu_fallback_frames`; i tre valori
    arrivano nel `summary` del sidecar e nel metadata del job.
11. Ticket 11 risolto: `RendererEpoch()` (lowering + ABI + digest del binario
    da `CHRONON3D_BUILD_SHA256`) entra nella fingerprint, `execution.force`
    bypassa i riusi dichiarandolo nel result, e `/api/health` espone
    `renderer_epoch`.

## File su Drive nella cartella demo

| File | Stato |
|---|---|
| `1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU` — “FULL GRID rounded transparent” (nativo, SHA `943d6303…`) | **finale** |
| `12q4PiYWWcx_-pG7PBWcVAN_cm5Pk6NWR` — “FULL GRID rounded transparent” (post-process, SHA `c417d8f1…`) | rimosso: era un derivato non certificato |
| `1OyTUm3S7WabF5LJOIGPpmvf3jMIn0ymB` — “FULL GRID white frame” | superato |
| `1zl8VEv_0WW-8CMcgYV7Qj49WcZcYrJZP` — “FULL GRID no-stroke” (bordo crema) | superato |
| `1xAGllAkJAdQRS_Ber8Bv68lHZM_dzNpZ` — “FULL GRID” (con stroke) | superato |
| `17E75GmPKGScYlcfMUb-eB89ALY-ZAFdX` — “subs plate grid” (foreground) | superato |

> Al momento della consegna nativa la cartella conteneva **zero** file:
> `bin/admin drive-ls --folder 1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS --files-only`
> riportava `files: 0`. I file elencati sopra come “superati” non sono più
> presenti; l'unico file della cartella è il render nativo.
