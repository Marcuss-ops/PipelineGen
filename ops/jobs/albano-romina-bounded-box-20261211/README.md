# Albano/Romina — bounded box con plate rosso (2026-12-11)

Clip reale di Albano/Romina in **bounded box** (clip arrotondata) sopra la
**stessa clip sfocata** come sfondo, sottotitoli **bianchi in una plate rossa**
bounded (una box per cue, non una barra a piena larghezza), **stroke nero**,
**nessuna griglia**. Output 1920×1080, 24 fps, 8,04 s, audio AAC stereo 48 kHz.
Consegnata sulla cartella Drive
`1T5pJ9rk47qkdAJtPJ-ztL0XTdpKx-49_` (*Clip Effects All 20261124 1080p 10s*).

Lo stile è nel catalogo versionato come **`albano-red-box` v1**, quindi per le
prossime clip basta cambiare `source_asset_id`: non si ricopiano più i blocchi
`background`/`output`/`subtitles`.

## Sorgente

| Campo | Valore |
|---|---|
| Asset ID | `128795TMCnsXpL_Y4-sYbQUyYOaZETrKj` |
| Nome | `clip 09` |
| Durata | 8,041667 s |
| Sorgente | *Belve 4 – Al Bano – 07032023 – Video – RaiPlay.mp4* |
| Transcript | riuso, italiano, 4 cue |

## Lo stile

`internal/capabilities/cliprender/clip_styles/albano-red-box.v1.json`

| Blocco | Valore |
|---|---|
| `background` | `blur_source`, blur 28 px, zoom 1.06 (la stessa clip, sfocata) |
| `output.foreground_scale_percent` | 85 |
| `output.source_frame.clip_radius_px` | 30 (angoli tagliati sul device) |
| `output.grid` | **assente** — nessuna griglia |
| `subtitles.style_id` | `poppins` |
| `subtitles.style` | 58 px, `#FFFFFF`, stroke `#000000` 3 px, shadow nera 0.6/6 px |
| `subtitles.style.background` | plate `#FF0000`, opacità 0.95, radius 10, padding `[22,10]` |

La plate segue ogni cue (bounded box), non il canvas: è il blocco
`VideoTextBackgroundSpec`, lo stesso che usa `script.generate` per i sottotitoli
bruciati.

## Varianti disponibili (stessa composizione, plate diversa)

La geometria è identica per tutte: `blur_source` 28/1.06, foreground 85%,
`clip_radius_px` 30, Poppins 58 px, nessuna griglia. Cambia solo il colore della
plate e, dove serve, il colore del testo per mantenere il contrasto. In runtime
si sceglie con `style_id`; nessun altro campo del payload cambia.

| `style_id` | Plate | Testo | Job (parent → child) | Asset | Drive file |
|---|---|---|---|---|---|
| `albano-red-box` | `#FF0000` 0.95 | bianco, stroke nero 3 | `job_1796986247109889983_4d97c650` → `job_1796986249176182342_df70088b` | `cliprender_34e9dc24f13a14b4abf937d9` | `1Sl-RqVYELYCGFaG5nUv7Mvz9xYzUoed1` |
| `albano-black-box` | `#0E0E0E` 0.92 | bianco, stroke nero 3 | `job_1796987167458855426_50de3a3d` → `job_1796987169628924473_f39487d8` | `cliprender_ba75df043a0e463cfffd9e08` | `12YqlBbqgKjciHD4-oGjiUGLknbAvxhbh` |
| `albano-blue-box` | `#0B57D0` 0.95 | bianco, stroke nero 3 | `job_1796987167489694941_5eb4a837` → `job_1796987169622805656_93963555` | `cliprender_26b44532f3b6f379d6f536c5` | `1ptWWYLFdNER6fUTvsbB0Oj0lIRqV4_p0` |
| `albano-white-box` | `#FFFFFF` 0.95 | nero `#101010`, stroke nero 2 | `job_1796987167532723811_28656c91` → `job_1796987169690355946_b5d7859b` | `cliprender_0aafcfbadcc3cdf6e1fdac2e` | `1TVd0MXbBCLYrVubBpL0bhFmMW8JxsnR9` |
| `albano-yellow-box` | `#FFD400` 0.95 | nero `#101010`, stroke nero 2 | `job_1796987167561313839_339d4b29` → `job_1796987169600824515_e187a52b` | `cliprender_b22104bce467e1a46be32b89` | `1hwyelUvt8MlE867xm7_zQSwLtHQCtdtY` |

Le quattro varianti nuove sono state renderizzate sulla stessa sorgente
(`128795TMCnsXpL_Y4-sYbQUyYOaZETrKj`) e caricate nella cartella Drive
`1T5pJ9rk47qkdAJtPJ-ztL0XTdpKx-49_` il 2026-12-11, con verifica SHA-256 + MD5.
Per usarne una in runtime basta il payload qui sotto con il `style_id` scelto.
Le altre sei famiglie già in catalogo (`clean-blur`, `white-card`, `dark-card`,
`retro-grain`, `editorial`, `minimal`) restano disponibili per look diversi.

## Payload consegnato

`albano-romina-bounded-box-1080p.json` (e i gemelli `albano-{black,blue,white,yellow}-box-1080p.json`,
identici tranne il `style_id`) — tre soli campi oltre al resto:

```json
{
  "source_asset_id": "128795TMCnsXpL_Y4-sYbQUyYOaZETrKj",
  "style_id": "albano-red-box",
  "style_version": 1,
  "transcript": {"mode": "reuse", "language": "it", "persist": false},
  "destination": {"drive_folder_id": "1T5pJ9rk47qkdAJtPJ-ztL0XTdpKx-49_"}
}
```

Submit:

```bash
cd refactored
scripts/with-velox-auth bash -c '
curl -sS -X POST "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/clips/render" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: albano-red-box-1080p-$(date +%Y%m%d-%H%M%S)" \
  --data-binary @ops/jobs/albano-romina-bounded-box-20261211/albano-romina-bounded-box-1080p.json
'
```

Il job padre fa solo submit: attendere il `result.child_job_id`.

## Riuso — prossime clip in runtime

### `clip.render`

Cambia solo la sorgente (e la destinazione se serve):

```json
{"source_asset_id": "<NUOVO_ASSET_ID>", "style_id": "albano-red-box"}
```

`GET /api/clips/render/styles` elenca il catalogo (`catalog_version:
clip-style.v1`) con digest e parametri risolti.

### `script.generate`

`script_params.output.render` accetta le stesse primitive (stesso validatore
`cliprender.ValidateBackgroundTreatment`), quindi per un job runtime che
renderizza clip sorgente il blocco equivalente è:

```json
"output": {
  "render": {
    "enabled": true,
    "background": {"mode": "blur_source", "blur_px": 28, "zoom": 1.06},
    "foreground_scale_percent": 85,
    "source_frame": {"clip_radius_px": 30},
    "subtitles": {
      "enabled": true,
      "mode": "burn",
      "style": {
        "font": "poppins",
        "font_size_px": 58,
        "position": "bottom_center",
        "color": "#FFFFFF",
        "stroke": {"color": "#000000", "width": 3},
        "shadow": {"color": "#000000", "opacity": 0.6, "blur_px": 6, "offset_y": 2},
        "background": {"color": "#FF0000", "opacity": 0.95, "radius": 10, "padding": [22, 10]}
      }
    }
  }
}
```

Nessun `grid` nel blocco: la griglia è opt-in e qui non deve comparire.

### Cambiare i colori

Modificare il JSON dello stile e **alzare la versione** (`albano-red-box.v2.json`,
`"version": 2`): i job già accodati restano su v1 perché il payload porta
`StyleRef{id,version,digest}`. Poi rebuild + restart del Producer (il catalogo è
`go:embed`).

## Risultato

| Campo | Valore |
|---|---|
| Parent job | `job_1796986247109889983_4d97c650` |
| Child job (settle) | `job_1796986249176182342_df70088b` |
| Asset | `cliprender_34e9dc24f13a14b4abf937d9` |
| `plan_sha256` | `5efcf6a66e1ae04a2b9d9f124e77c180782b2524b36a256c2736d7adf985fdf1` |
| Formato | H.264 1920×1080 24/1 fps, AAC stereo 48 kHz |
| Durata | 8,041667 s |
| Byte | 2.072.613 |
| SHA-256 | `dd5a40ef9d46c66b797384bcb3805c3c62f8f241ddb8057590ac6e0ae4e9dbf8` |
| `gpu_readback_bytes` | 0 |
| Drive file | `1Sl-RqVYELYCGFaG5nUv7Mvz9xYzUoed1` |
| Drive link | <https://drive.google.com/file/d/1Sl-RqVYELYCGFaG5nUv7Mvz9xYzUoed1/view> |

Verifica visiva su frame a 1,2 / 3,0 / 5,0 / 7,0 s: bounded box arrotondata
sulla clip sfocata della stessa scena, plate rossa piena che abbraccia il testo,
glifi bianchi con bordo nero, nessuna linea di griglia sul canvas.

## Note operative

- Il catalogo è embedded: dopo aver aggiunto/modificato uno stile serve
  `make -o check-clean-tree build-server` (o un deploy pulito) e il restart del
  servizio; `GET /api/clips/render/styles` è la prova che il binario attivo lo
  conosce.
- `destination.drive_folder_id` non attiva la consegna automatica con
  `jobs.clip_render_delivery_mode: object_store`: il file è stato caricato con
  `bin/admin upload-drive-file` (verifica SHA-256 + MD5).
- Il plate rosso resta leggibile perché è pieno al 95%: sotto ~0,85 su scene
  chiare il bianco perde contrasto.
- Non reintrodurre `source_frame.border`: il taglio vero è `clip_radius_px`.
