# Al Bano e Romina Power — 5 scene + epilogo (20261206)

Run di produzione per un documentario su Al Bano e Romina Power: intro con 5 clip
sottotitolate, 5 scene di narrazione ed epilogo, corpo interamente su stock della
libreria Drive `Stock/Saggezza/Albano E Romina`.

## Deliverable

- Video: Drive `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS/albano-romina-20261206/`
  — `Al Bano e Romina Power — la storia che nessuno ha mai smesso di cantare.mp4`
- File ID: `18vn2DeIjAqonIxYZDSxen3lpkJGjz94Y`
- 1920×1080 24/1, H.264 High 4.0 / bf=0, AAC 48 kHz stereo
- Durata: 1.059,958 s (17:40), 367.507.928 byte, 2,77 Mbps
- Job: `job_1796567384989843940_80a37ebd` (SUCCEEDED), Master `job_a42580a122767bcf`
- Run r5 con overlay immagine: Job `job_1796572773696900716_ee779767` (SUCCEEDED),
  file Drive `1CgTiXYmzS5S-ebYKgEOS6rOw1WaGo3N2`, 1.052,76 s, 43 overlay di cui
  10 immagini con asset verificati (8 persone, inclusi Al Bano e Romina Power).
- Run r9 con font unico: Job `job_1796575900463181362_f38c1977` (SUCCEEDED),
  file Drive `10a5tU7qFGMDFH4-Hf4R_pLuYioUZ8iz6`, 1.068,07 s; tutto il testo
  (overlay, caption delle immagini, sottotitoli intro) in Poppins.
- Run r11 con sfondo Drive + code post-scena: Job
  `job_1796579431375576985_43028d46` (SUCCEEDED), file Drive
  `1rs6Kmb_-2IZlg8f08Rdj_DMc8BVtUMRu`, 1.047,216 s, 360.154.426 byte,
  SHA-256 `7cca7c6f2f63a5b2513695bbffdbbf86662c837cc18001f70eb013542d3ff010`.
  5 localized render; lo sfondo si vede nell'intro ma non nelle scene stock,
  perché il composite remoto usava ancora il canvas nero a piena scala.
- Run r17b con canvas plate sulle card immagine: Job
  `job_1796584946542547978_b89578bf` (SUCCEEDED), Master
  `job_77777a86fa8455b4`, file Drive
  `1gs556zXbMHgzVEkiizY_wtLxCaz5BFYG`, 1.050,124896 s, 399.235.162 byte,
  SHA-256 `fff9ed43551c55cb8074486b6d3521f79e08650925094fbb75d978bd575aa700`.
  43/43 overlay resi, 6 item immagine (10 asset) sul plate; 12 clip di coda
  (2 per ciascuna delle 6 scene) e BGM `bgm6`.

## Contenuto

| Blocco | Durata | Parole |
|---|---|---|
| Intro (5 hook, 6 s ciascuna, sottotitoli burn) | 30,000 s | — |
| `scene-1-incontro` | 168,336 s | 478 |
| `scene-2-duo` | 158,352 s | 451 |
| `scene-3-sanremo` | 177,576 s | 487 |
| `scene-4-crepa` | 177,768 s | 475 |
| `scene-5-ritorno` | 178,608 s | 488 |
| `epilogo-finale` | 159,480 s | 465 |

Overlay: 43 elementi resi e compositati nell'ultimo run (6 item immagine,
10 asset immagine; cap 15 per scena). Voce: Velox Max 0.95×, burn sottotitoli
solo su intro. Corpo: `media_mode=stock_only`, stock caption-free per progetto.

## Pipeline

1. `build_payload.py` → `albano-romina-20261206-5scene-epilogo.generate.json`
   (scene riusate verbatim dal job `job_1796407248770154433_50d9bded`, epilogo
   inedito, `stock_folder_id` per segmento).
2. `build_stock_manifests.py` → `manifests-stock/` (132 manifest) e
   `stock-manifest-index.json` a partire da `stock-drive-listing.json`.
3. `normalize_stock_library.sh` → ricodifica canonica della libreria
   (132/132 level 4.0, bf 0, avcC `7201ce80…`, vedi ticket 20).
4. `upload_normalized_stock.sh` → sostituzione in place su Drive, stessi file ID.
5. `run_reindex.sh` → ri-indicizzazione catalogo dai byte pubblicati.
6. `bash scripts/submit-and-poll.sh <payload> produzioni-20261206 albano-romina-20261206-r4 5400`

## Storia delle run

| Run | Job | Esito | Causa |
|---|---|---|---|
| r1 | `job_1796563001763706539_cac2682a` | FAILED `COMPILING_AUDIO` | finestra intro 9.000 ms > 6.486 ms della hook (ticket 16) |
| r2 | `job_1796563267645781886_d01a355c` | FAILED `PUBLISHING_DOCUMENTS` | `stockpool:…: asset not found` (ticket 19) |
| r3 | `job_1796564810741910631_dd3a1181` | FAILED `PUBLISHING_DOCUMENTS` | `SOURCE_CERTIFICATION_INCOMPATIBLE`, libreria 132/132 non canonica (ticket 20) |
| r4 | `job_1796567384989843940_80a37ebd` | SUCCEEDED | — |
| r5 `-images` | `job_1796572773696900716_ee779767` | SUCCEEDED | — (overlay immagine attivi) |
| r6 `-fonts` | `job_1796573728601211661_07310aba` | FAILED `RENDERING_VIDEO` | daemon chronon3d: render abortito ma job ancora `running` → retry respinto come duplicato (ticket 21) |
| r7 `-fonts` | `job_1796574697243189201_3bfa4fc0` | SUCCEEDED | overlay e sottotitoli Poppins; caption ancora Playfair (ticket 24) |
| r8 `-fonts` | `job_1796575276821088076_45fd0803` | SUCCEEDED | caption visibili Poppins; contenitori di catena ancora Playfair |
| r9 `-fonts` | `job_1796575900463181362_f38c1977` | SUCCEEDED | una sola famiglia: `poppins` su 190 testi, 32 caption e 3 sottotitoli |
| r10 `-postscene-bg` | `job_1796578482903592192_8becfe83` | FAILED `LOCALIZED_RENDER_FAILED` | ghost job chronon3d (`duplicate active job_id`); daemon riavviato (ticket 21) |
| r11 `-postscene-bg` | `job_1796579431375576985_43028d46` | SUCCEEDED | sfondo + 12 clip di coda + BGM; sfondo visibile solo su intro/clip localizzate |
| r12 `-overlay-bg` | `job_1796580843322177430_824084d6` | FAILED `ENQUEUE_FAILED` | il canvas overlay eredita il plate, ma il Master non trova un asset clip (`1ab722…`) nel bridge; ticket 26 |
| r13 `-targeted` | `job_1796581751753282761_a335dac3` | FAILED `PROVIDER_UNAVAILABLE` | socket `chronon3d` caduto durante l'overlay render (item 038, ticket 21); daemon riavviato |
| r14 `-targeted` | `job_1796582417288404551_7f3b09bb` | FAILED `PUBLISHING_DOCUMENTS_FAILED` | coda post-scena 5 s = 120 frame ma il piano ne chiede 121 a 24 fps (ticket 27) |
| r15 `-stocktail` | `job_1796583365632551776_80f62ea0` | FAILED `PUBLISHING_DOCUMENTS_FAILED` | coda marcata stock ma gli asset fissi sono nel media bridge, non su Drive (r15) |
| r16 `-stocktail` | `job_1796584099478799277_4c7110d0` | FAILED `PUBLISHING_DOCUMENTS_FAILED` | il Master rifiuta il manifest copy di un segmento stock non preparato (r16) |
| r17b `-cliptail` | `job_1796584946542547978_b89578bf` | SUCCEEDED | master pubblicato; plate dietro intro/card immagine, 12 clip di coda, BGM |

## Stato finale (2026-12-06)

- Ultimo master **certificato**: r17b, Job
  `job_1796584946542547978_b89578bf`, Master `job_77777a86fa8455b4`, Drive
  `1gs556zXbMHgzVEkiizY_wtLxCaz5BFYG`, 1.050,124896 s, 399.235.162 byte,
  SHA-256 `fff9ed43551c55cb8074486b6d3521f79e08650925094fbb75d978bd575aa700`.
  Il download diretto `drive.usercontent…&confirm=t` è stato usato e lo SHA
  coincide con il `remote_final_job`; `velox download-final` resta il ticket 25.
- Overlay: 43/43 resi; il canvas usa il plate video `1n4AR…` (SHA `8c631988…`)
  come sfondo. Le 6 card immagine (10 asset immagine) mostrano il plate dietro
  (frame `frames-r17/frame-52.5s.jpg`, `frame-601.5s.jpg`); l'intro è a 75%.
  Le scene stock e le code post-scena restano a piena scala quando non c'è una
  card overlay: il plate è il canvas dell'overlay, non un ridimensionamento
  globale del video base.
- Code post-scena: 12 clip totali, 2 per ciascuna delle 6 scene; il final job
  ne ha preparate/copiate 12 e i frame 190/196 s e 1042/1047 s mostrano le
  coppie. `segment-0063` è il tail clip da 1 frame del fix (ticket 27).
  Alcune clip sono footage TV/logo (es. seconda clip di `scene-4-crepa` e
  seconda dell'epilogo): la rilevanza tematica non è garantita per tutte; è la
  selezione del payload r12 e va rivista se serve una coda tutta Al Bano/Romina.
- BGM: `bgm6` in `background_music` con gain `-30`, duck `-34`, loop fino a
  `video_end`.
- Il fix strutturale è in `final_job_compiled_plan.go`: un clip non-stock che
  sfora la sorgente di 1 frame viene spezzato in passata piena + tail
  frame-exact, senza chiedere un manifest copy stock non preparato. Test:
  `TestFinalJobClipTailSplitsOverrun`. Ticket 27 chiuso; ticket 26 resta aperto
  per la regressione del checkout `ce943d8` (r17 gira sul 47daecd mirato).
- r13 è fallito per il socket `chronon3d` (ticket 21); il daemon è stato
  riavviato ed è attivo.

## Sfondo visivo e BGM

- Asset sfondo: Drive `1n4ARj8yw1xTie201EQJq4w3TFTTLm54u`, indicizzato in
  `manifests-background/gopssipbackgoun.json` (`category: backgrounds`,
  `local_subdir: backgrounds/gossip`). Il file originale è 1920×1080, 24 fps,
  60 s, H.264 + AAC; il render localizzato lo normalizza/loopa.
- `output.render.background` usa l'asset; `foreground_scale_percent` è 75, così
  le card (intro e overlay immagine) restano sul plate invece di coprirlo.
  Il video base stock e le code post-scena non sono ridimensionati: il plate
  è visibile dove il layer overlay è scoperto.
- BGM: `bgm6` ("Chill Beat 2", Drive `1OmVstjygP2SsX7748ylyzGDmYxcrE8C`),
  indicizzata con `PIPELINEGEN_INDEX_PROVIDED_ONLY=bgm6 ./bin/admin
  index-provided-sound-effects`; gain `-30`, duck `-34`.
- Le code `media_plan.post_segments` mettono 2 clip da 5 s alla fine di ogni
  scena (12 clip totali), senza spostare audio o timeline: la scena perde gli
  ultimi 10 s di visuale e le clip occupano quella coda.

## Overlay immagini (r5)

Il payload r4 aveva `overlay_categories.images: "disabled"` e nessun
`max_image_overlays`: `finalJobImageRequested` risultava spento, quindi le
entità venivano estratte ma nessuna veniva associata a un'immagine (0 overlay
immagine su 39).

`albano-romina-20261206-5scene-epilogo-images.generate.json` cambia solo questo:

- `overlay_categories.images: "enabled"` e `max_image_overlays: 12`;
- `media_plan.provider_policy.internet_images: "enabled"` (catalogo persone);
- `entity_images.scope: "per_scene"`, richiesto dall'isolamento stock per
  ammettere i candidati immagine su scene con binding stock.

`media_mode` resta `stock_only` e le finestre stock del Producer non cambiano.
Esito r5: 10 overlay immagine con asset verificati (sha256 + Drive) su 8
persone. Nessuna immagine generica senza entità: in `stock_only` il kernel
azzera comunque `ImageFanout` (`ResolveMediaRequirements`), quindi la lane
delle immagini di scena resta a zero per contratto.

## File

- `albano-romina-20261206-5scene-epilogo-postscene-bg-r12.generate.json` —
  payload r12: sfondo asset, code post-scena e BGM; nessun `overlay_background`
  esplicito, così il canvas overlay eredita il plate dal render background.
- `manifests-background/gopssipbackgoun.json` — manifest del plate indicizzato.
- `docs/tickets/produzioni-20261206/25-velox-download-final-sha-mismatch.md` —
  bug del download artifact Drive.
- `docs/tickets/produzioni-20261206/26-final-job-asset-bridge-clip-non-trovato.md` —
  regressione asset bridge emersa con il checkout `ce943d8`; r17 gira sul
  47daecd mirato e ha risolto il caso di produzione, ma il ticket resta aperto
  per la regressione del checkout.
- `docs/tickets/produzioni-20261206/27-final-job-coda-post-scena-non-allineata-alla-griglia-frame.md` —
  chiuso: split clip non-stock in passata piena + tail frame-exact (r17).
- `final-r17.mp4`, `frames-r17/`, `submit-r17.log` — master r17b, frame di
  verifica e log del run.
- `albano-romina-20261206-5scene-epilogo.generate.json` — payload inviato.
- `manifests-stock/`, `stock-manifest-index.json`, `stock-drive-listing.json` — libreria e indicizzazione.
- `normalization.json` — SHA-256, byte e profilo canonico di ognuna delle 132 clip.
- `normalize_stock_library.sh`, `upload_normalized_stock.sh`, `run_reindex.sh` — passi riproducibili.
- `upload-normalized.log`, `reindex.log`, `reindex-progress.log`, `submit-r4.log` — evidenze.

## Nota sulla durata

La richiesta indicava 200–500 parole per scena con 5 scene + epilogo e un
obiettivo di 35–50 minuti: i due numeri non sono compatibili (6 × 500 parole ≈
17–18 minuti di parlato, che è il video consegnato). Per arrivare a 35–50 minuti
serve circa il doppio del testo per scena (≈1.000 parole) oppure 12–15 scene.
