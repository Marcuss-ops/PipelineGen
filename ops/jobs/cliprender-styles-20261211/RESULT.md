# Render live stili ClipRender — 2026-12-11

Sorgente: `128795TMCnsXpL_Y4-sYbQUyYOaZETrKj` (Albano/Romina, 8,041667 s).
Output: 1920×1080, 24 fps, H.264 yuv420p, AAC stereo 48 kHz.
Richiesta: `style_id` top-level + `source_frame`/`background`/`subtitles`
risolti dal catalogo, transcript `reuse` in italiano (2 cue), nessun SFX.

| Stile | Job padre (submit) | Job figlio (render) | Asset | SHA-256 | Byte | Drive file |
|---|---|---|---|---|---|---|
| clean-blur | `job_1796984513013041009_1e38ca03` | `job_1796984515030023374_0e259e3a` | `cliprender_a434860c74466c4e689e4542` | `aab1eff7c8c2c08c2d5447ba3e5059a7796e63991c907ce3453b45d69142c86a` | 2.323.003 | `1dTGpA8qQ994L_IJSSF7iLiybEFTFEGyG` |
| white-card | `job_1796984518869844345_7e6ff930` | `job_1796984521206281064_63ccfda4` | `cliprender_fab8faac4b1d90cc2ac1e5df` | `049b85562445c15878c63dcdf8f395679ca3ae797ba4f6447041ef235f5a7405` | 1.876.508 | `1TV8VhEWkkRPvqVieZf5OK4ggv6CSD1br` |
| retro-grain | `job_1796984518915414242_99745a0b` | `job_1796984521004194205_25f9de72` | `cliprender_5082a63dc2249d9dde0cfd3b` | `19f2ab485a46cee851f8e9775a69eeae7b4306cbb35b3e7f277fa8a16579aacc` | 7.224.316 | `1_pumzs8B1uJVZ8ic-o8Tz2lapmHMTdHX` |

Cartella Drive: `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS` ("Overlay Chronon").
Verifica: `drive-ls` elenca 3 file `video/mp4` con le stesse dimensioni; i tre
MP4 sono stati scaricati dall'object store e i loro SHA-256 coincidono con
`storage_key`/`sha256` della riga `clip_render_cache`.

## Comandi

```bash
# submit (endpoint clip, NON /api/script/preflight: quello valida script.generate)
curl -sS -X POST http://127.0.0.1:8000/api/clips/render \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" -H "Idempotency-Key: ..." \
  --data-binary @clean-blur.1080p.json

# upload (servono ENTRAMBE le variabili: token.json del repo è root-only)
VELOX_CREDENTIALS_FILE=/home/pierone/.config/velox/credentials.json \
VELOX_TOKEN_FILE=/home/pierone/.config/velox/token.json \
bin/pipelinegen-admin upload-drive-file \
  -input /tmp/clip_clean_blur.mp4 \
  -folder-id 1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS \
  -filename albano_clean_blur_1920x1080_8s.mp4
```

## Osservazioni

1. `jobs.clip_render_delivery_mode` è `object_store` in `config.yaml`: la
   policy `destination.drive=required` viene correttamente RIFIUTATA prima
   del render ("Drive delivery is not wired"). Il `drive_folder_id` non attiva
   Drive in questa modalità. Per l'upload è stato usato l'admin uploader.
   Se si vuole la delivery Drive end-to-end per clip.render serve
   `VELOX_CLIP_RENDER_DELIVERY_MODE=drive|both` (ticket 06).
2. Poppins e Playfair non sono in fontconfig (`fc-list` trova Anton, Bebas
   Neue, Montserrat, Roboto), ma il burn cliprender **non usa fontconfig**: il
   plan mapper risolve un `font_ref` content-addressed
   (`font-poppins-bold` → `assets/fonts/Poppins-Bold.ttf`) e il worker
   rasterizza con quel file. Il file esiste (155.996 B) e il render è
   riuscito, quindi `clean-blur`/`retro-grain` hanno usato Poppins, non un
   fallback. Resta aperto il manifest/hash della flotta font e la risoluzione
   lato consumatore per il modo `sidecar` (ticket 02).
3. `bin/pipelinegen-admin upload-drive-file` costruisce il client Drive solo
   con `VELOX_CREDENTIALS_FILE` + `VELOX_TOKEN_FILE` espliciti; senza il
   secondo inietta `driveStubPublisher` e fallisce con "drive not configured".
