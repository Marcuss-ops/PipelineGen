# Demo ClipRender — Albano/Romina (2026-12-10)

Payload dimostrativo per `clip.render`: clip reale presa dal catalogo media,
sottotitoli bianchi con stroke nero e plate colorato, griglia a pieno canvas,
**clip con angoli realmente arrotondati e tagliati** sopra una lastra sfocata,
nessun bordo disegnato, output 1920×1080 e durata sotto i 10 secondi.
Il risultato finale è pubblicato sulla cartella Drive
`1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`.

> **Stato: risolto in modo nativo (2026-12-10).** Il renderer di produzione
> (`clip.render` → Chronon, lane GPU native) applica ora `clip_radius_px`
> **sul device**, senza readback e senza post-process. Il file consegnato è
> l'artefatto certificato `cliprender_aa61cefe1482fb56df6bfe8e`. Causa, fix e
> misure nel
> [ticket 07](../../../docs/tickets/cliprender-demo-20261210/07-ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE.md).

## Sorgente

| Campo | Valore |
|---|---|
| Asset ID | `128795TMCnsXpL_Y4-sYbQUyYOaZETrKj` |
| Nome | `clip 09` |
| Durata | 8.041 s |
| Sorgente | *Belve 4 – Al Bano – 07032023 – Video – RaiPlay.mp4* |
| Argomento | “Romina cantava sotto la doccia” |
| Transcript | READY, italiano, 2 cue |
| Assembly-ready | sì |

La durata è sotto i 10 s richiesti: `clip.render` non ha un campo di trim
(vedi ticket 04), quindi la sorgente va scelta già corta.

## Payload

`albano-romina-sub-bg-grid-demo.json`

| Blocco | Scelta |
|---|---|
| `transcript` | `reuse` / `it` / `persist:false` |
| `subtitles.style` | Poppins 58 px, `#FFFFFF`, stroke `#000000` 3 px, shadow nera |
| `subtitles.style.background` | plate `#0E1A2B`, opacità 0.72, radius 12, padding `[22,10]` |
| `output` | 1920×1080, 24/1, foreground 85% |
| `output.background` | `blur_source`, blur 28 px, zoom 1.06 |
| `output.source_frame` | **solo `clip_radius_px: 30`**, nessun border, nessuna shadow, nessuno stroke |
| `output.grid` | linee bianche 1 px, opacità 0.12, spacing 96, **`scope: full_canvas`** |
| `audio` | `copy_if_compatible` + 1 cue SFX 250 ms a 0 ms, −6 dB |
| `destination` | `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS` |

Il cue SFX non è decorativo: la sorgente è mono e il contratto
`VELOX_ASSEMBLY_READY_V1` richiede AAC stereo. Il mix forza
`channel_layouts=stereo`. Vedi ticket 02.

## Comandi

Submit (admin token caricato da `with-velox-auth`, mai stampato):

```bash
cd refactored
scripts/with-velox-auth bash -c '
curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/render" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @ops/jobs/albano-romina-demo-20261210/albano-romina-sub-bg-grid-demo.json
'
# {"job_id":"...","status":"QUEUED"}
```

Il job padre fa solo submit e accoda un child `settle`: attendere il child.

```bash
JOB=job_...        # job_id della risposta
curl -sS "http://127.0.0.1:8000/api/jobs/$JOB/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq '.result.child_job_id'
CHILD=job_...
curl -sS "http://127.0.0.1:8000/api/jobs/$CHILD/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq '{status,error,result}'
```

Scarica l'artefatto certificato dall'ObjectStore. La rotta M2M
`/api/v1/media/assets/{id}/content` richiede un bearer M2M (non l'admin
token); l'ObjectStore è content-addressed, quindi basta il `content_hash`
dell'asset:

```bash
ASSET=cliprender_aa61cefe1482fb56df6bfe8e
HASH=$(scripts/with-velox-auth bash -c "
  curl -sS \"http://127.0.0.1:8000/api/assets/operator/assets/$ASSET\" \
    -H \"X-Velox-Admin-Token: \$VELOX_ADMIN_TOKEN\"" | jq -r '.content_hash')
TOK=$(sudo cat /etc/renderinggen/objectstore.token)
curl -fsS -H "Authorization: Bearer $TOK" \
  "http://localhost:9000/objects/$HASH" -o /tmp/clip.mp4
sha256sum /tmp/clip.mp4   # deve stampare $HASH
```

Carica su Drive (`token.json` è root-only: il comando va eseguito con
`sudo`):

```bash
SHA=$(sha256sum /tmp/clip.mp4 | awk '{print $1}')
sudo ./bin/admin upload-drive-file \
  --file /tmp/clip.mp4 \
  --parent 1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS \
  --name "Albano e Romina - clip 09 - FULL GRID rounded transparent 1920x1080.mp4" \
  --sha256 "$SHA" --verify-md5 --json
```

## Risultato finale

### Render ClipRender di partenza (pre-fix, superato)

| Campo | Valore |
|---|---|
| Asset | `cliprender_52769cdda131fe0bef8d5328` |
| Job child (settle) | `job_1796920650705774688_161b25ed` |
| Formato | H.264 1920×1080 24 fps, AAC stereo |
| Durata | 8.041 s |
| Byte | 2.367.969 |
| SHA-256 | `4f0ce16b1192e13434f407bca1a3abe20fdbde1b7d9f382c08e5cb7ec79db0a9` |

Questo render ha la lastra sfocata e la griglia corrette, ma gli angoli della
clip sono **quadrati**: è il difetto del ticket 07, ora risolto.

### Render nativo (consegnato)

| Campo | Valore |
|---|---|
| Asset | `cliprender_aa61cefe1482fb56df6bfe8e` |
| Parent job | `job_1796929118200221353_99eca1fd` |
| Job child (settle) | `job_1796929119286179803_e167b4c9` |
| `plan_sha256` | `b2b9671bc1db0982f878dff26894e0d84714db7eecd0f418c1f1c515a1d18957` |
| Formato | H.264 1920×1080 24 fps, AAC stereo |
| Durata | 8.041667 s |
| Byte | 2.362.418 |
| SHA-256 | `943d63032f08a1e9ab8f627a66af2b81cc8c0caa0bd3ad57a5674fd564fc14a2` |
| MD5 | `59763e8244b46b4052c363fc56f7391b` |
| `gpu_readback_bytes` | 0 |
| Drive file | `1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU` |
| Drive link | <https://drive.google.com/file/d/1z6m2q2_h6bNXssuA1OQ3feZo6TjZDISU/view> |

La maschera arrotondata è applicata **sul device** da Chronon
(`mask_rounded_rect_surface`: coverage poligonale analitica + `matte`), in
coordinate della surface sorgente: `radius 30 / 0.85 = 35.294` px di sorgente,
feather 1.176. Nessun readback, nessun post-process.

Verifica sui pixel del frame a 1,5 s: il bordo sharp del lato sinistro segue
l'arco `x = 174 − √(900 − (111−y)²)` con scarto ≤ 1 px (y=84 → 159,
y=92 → 150, y=100 → 145, y=104 → 144, y=111 → 143), poi resta a `x=143`.
Il pixel `(144,81)` è lastra sfocata, `(174,81)` è video. Controllo visivo su
ritaglio 6×: angolo arrotondato e antialiasato, nessun bordo disegnato.

> Nota sulla cache: il payload è stato inviato con
> `subtitles.style.background.opacity: 0.7200001` (invece di `0.72`) per
> forzare un `plan_sha256` nuovo dopo l'installazione del binario corretto.
> Il valore quantizza allo stesso byte ASS (alpha 71 = `0x47`) e l'artefatto
> del sottotitolo ha lo **stesso** SHA-256 del payload originale
> (`f2fe7695c493e596211a0853aa3c5431b185febcab8fe4017442e3a38b9d2c77`): il
> render consegnato è quindi quello del payload documentato. Il problema della
> cache è nel ticket 11.

## Varianti testate per il card

| Variante | `source_frame` | Render | Esito |
|---|---|---|---|
| Card scuro | border `#121214` 10 px, radius 28 | `cliprender_9ff1a4ed979f46ed2c2a032b` | si confonde col canvas nero |
| Frame bianca | border `#FFFFFF` 6 px, radius 24, shadow, clip radius 18 | `cliprender_c0f66c8822a310a0d172bf31` | **superata**: il bordo era una plate, non un taglio reale |
| Clip flottante | nessun border, shadow 0.75/48/20, clip radius 22 | `cliprender_950e75c6b601b71e4b04c2cf` | ombra e radius spariti sul nero |
| **Rounded blur** | solo `clip_radius_px: 30`, background `blur_source` | `cliprender_52769cdda131fe0bef8d5328` | **base scelta**: lastra visibile, ma angoli quadrati lato GPU |
| Rounded blur + shadow | come sopra + shadow soft | `cliprender_221835f9f1cca4322eee840f` | scartata: la shadow non aggiunge nulla alla lastra |
| Rounded black | solo `clip_radius_px: 30`, background `none` | `cliprender_950e75c6b601b71e4b04c2cf` | angoli invisibili sul nero; stesso hash della clip flottante |

## Cronologia dei render

| # | Asset | Modifica | Esito |
|---|---|---|---|
| 1 | `cliprender_3e3c5c8dae7358596cf99467` | grid `foreground` | griglia solo sul box clip |
| 2 | `cliprender_7d7e4c6bb651a1c0a5cee095` | grid `full_canvas` | stroke nero duro sulla clip |
| 3 | `cliprender_57d18dd9d27497bfb2c971bc` | stroke rimosso | bordo crema letto come senape |
| 4 | `cliprender_9ff1a4ed979f46ed2c2a032b` / `cliprender_950e75c6b601b71e4b04c2cf` | card scuro / clip flottante | scartate |
| 5 | `cliprender_c0f66c8822a310a0d172bf31` | frame bianca | scartata dopo la richiesta di un taglio reale |
| 6 | `cliprender_52769cdda131fe0bef8d5328` | blur + `clip_radius_px: 30` | base scelta; radius ignorato dal lane GPU |
| 7 | post-process | maschera arrotondata 30 px + riempimento sfocato | superato: era un derivato non certificato |
| 8 | `cliprender_aa61cefe1482fb56df6bfe8e` | fix nativo Chronon (`mask_rounded_rect_surface`) | **file finale**, 0 readback |

## Problemi e ticket

- [01 — grid foreground vs full canvas](../../../docs/tickets/cliprender-demo-20261210/01-GRID-FOREGROUND-VS-FULL-CANVAS.md)
- [02 — mono vs contratto stereo](../../../docs/tickets/cliprender-demo-20261210/02-AUDIO-MONO-VS-CONTRACT-STEREO.md)
- [03 — delivery Drive non automatica](../../../docs/tickets/cliprender-demo-20261210/03-DELIVERY-DRIVE-NON-AUTOMATICA.md)
- [04 — nessun trim nel payload](../../../docs/tickets/cliprender-demo-20261210/04-NESSUN-TRIM-NEL-PAYLOAD.md)
- [05 — stroke del bounded box](../../../docs/tickets/cliprender-demo-20261210/05-BOUNDED-BOX-STROKE.md)
- [06 — bordo senape vs frame bianca](../../../docs/tickets/cliprender-demo-20261210/06-CARD-SENAPE-VS-WHITE-FRAME.md) — superato
- [07 — maschera arrotondata persa sul lane GPU native](../../../docs/tickets/cliprender-demo-20261210/07-ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE.md)

## Attenzione

- Non reintrodurre `source_frame.border` per “far vedere” gli angoli: il bordo
  disegna una plate, non taglia il video. Il taglio vero è
  `source_frame.clip_radius_px` con `background.mode: blur_source`.
- Il post-process ffmpeg è stato **rimosso**: il renderer nativo applica la
  maschera. Vedi ticket 07 §0.
- `destination.drive_folder_id` non attiva la consegna Drive: con
  `jobs.clip_render_delivery_mode: object_store` il worker pubblica solo
  sull'ObjectStore. Il file finale è stato caricato con `bin/admin`.
- Su canvas nero evitare bordi crema/avorio/oro: dopo compressione e ombra
  appaiono senape. Usare bianco o grigio neutro freddo.
- Non mettere `source_frame.border` e `source_frame.stroke` insieme: si
  sommano e il card sembra bordato due volte.
- `grid.scope` assente significa `full_canvas` nel renderer, ma il payload
  demo lo dichiara esplicitamente per rendere l'intento leggibile e stabile
  nel fingerprint.
- Il file consegnato **è** l'artefatto certificato
  (`cliprender_aa61cefe1482fb56df6bfe8e`, `VELOX_ASSEMBLY_READY_V1`), non un
  derivato.
- Dopo un upgrade del renderer non serve più perturbare il payload: o il deploy
  esporta `CHRONON3D_BUILD_SHA256` (l'epoch entra nella fingerprint e il payload
  identico ri-renderizza da solo), oppure si invia
  `"execution": {"force": true}` per saltare la cache una volta. Il job
  dichiara `force_render: true`. Dettagli in ticket 11 §0 e in
  `docs/operations/renderinggen-worker.md`.
- La maschera nativa lascia una riga `[mask-native] applied on device` per
  processo e tre contatori nel job (`mask_native_applied_frames`,
  `mask_native_failed_frames`, `mask_cpu_fallback_frames`): non serve più
  `CHRONON3D_NATIVE_SURFACE_PROMOTION_DIAG` per sapere se è stata applicata
  (ticket 10 §0).
