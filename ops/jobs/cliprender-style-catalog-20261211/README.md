# ClipRender — catalogo completo effetti, grid e light leak (2026-12-11)

Estensione del catalogo stili versionato con le famiglie **full frame** (`fx-*`,
`grid-*`, `light-leak-*`, `full-frame`): nessun box, `background: none`,
`foreground_scale_percent: 100`, sottotitoli **spenti** nel preset (il chiamante
può riaccenderli con `"subtitles": {"enabled": true}`).

Il catalogo passa da 11 a **43 stili**. Tutti usano primitive già presenti nel
contratto `clip.render`: nessun nuovo percorso di esecuzione, solo JSON.

## Famiglie aggiunte

| Famiglia | `style_id` | Cosa fa |
|---|---|---|
| Base | `full-frame` | Clip a tutto schermo, nessun effetto, nessun box |
| Effetti singoli | `fx-glitch`, `fx-scanlines`, `fx-mosaic`, `fx-chromatic`, `fx-halftone`, `fx-vignette`, `fx-blur`, `fx-noise`, `fx-glow`, `fx-bloom`, `fx-fisheye`, `fx-sharpen`, `fx-black-white`, `fx-grain`, `fx-retro-tv`, `fx-anamorphic`, `fx-radial-blur`, `fx-bulge`, `fx-twirl`, `fx-ripple` | Un solo effetto per stile (glitch, scanline CRT, mosaico, aberrazione cromatica, retino, vignetta, blur, rumore, glow, bloom, fisheye, sharpen, bianco e nero, grana, retro TV, streak anamorfico, blur radiale, bulge, twirl, ripple) |
| Stack | `fx-vhs`, `fx-crt`, `fx-film-look`, `fx-datamosh`, `fx-dream`, `fx-distort` | Combinazioni native: VHS, CRT, pellicola, datamosh, onirico, distorsione liquida |
| Griglia | `grid-lines`, `grid-dots` | Griglia procedurale full canvas (linee bianche / punti ambra) |
| Light leak | `light-leak-warm`, `light-leak-anamorphic`, `light-leak-film` | Leak in coda (900 ms) sui motion `lightleak_edge_warm`, `lightleak_horizontal_sweep`, `lightleak_film_burn` |

Il blocco `output.light_leak` è nuovo nel catalogo (`ClipStyleOutput.LightLeak`,
validato con lo stesso `ValidateLightLeakSpec` della richiesta). Il
`light_leak` esplicito del chiamante vince sempre sul preset.

## Cosa non è stato incluso (e perché)

| Effetto | Motivo |
|---|---|
| `film_halation` | Il kernel Vulkan strict della lane non è disponibile: il job fallisce con `UnsupportedCapability` (già noto dal batch 2026-12-06). `fx-film-look` usa bloom + glow + grana, tutti nativi. |
| `echo` | Richiede history frame-addressed (`JobSession history` + weighted source-over) che il compositing clip non fornisce: fallisce in `EffectStackNode`. `fx-datamosh` usa glitch + mosaico. |
| `scanlines: {preset}` | Il `preset` nominale non viene espanso nel piano semantico di `clip.render` (`json: unknown field "preset"`): gli stili scrivono `amount`/`wavelength` espliciti (equivalente `crt_subtle/crt_visible/crt_strong`). |

## Verifica live

Sorgente di prova: `cliprender_7ebbfb9e9ccca82d4564fe0c` (12,375 s, 1080p24).
Batch `f9f16addd1a438cf490f47f53ae0c185ad3f345e4a5567a43772594249c5cdbf`
(29 item) + 3 render singoli: **32/32 SUCCEEDED**. Nessun job fallito.

| Controllo | Esito |
|---|---|
| `GET /api/clips/render/styles` | 43 stili, `catalog_version: clip-style.v1` |
| `fx-vhs` / `fx-glitch` (frame a 3 s) | rumore/scanline e glitch visibili sul composito |
| `grid-dots` vs `full-frame` a 3 s | SSIM 0,982 → la griglia è effettivamente disegnata |
| `light-leak-film` a 12 s | frame di coda bianco (film burn) → leak ancorato alla fine |

Nota sulla sorgente: è un clip già renderizzato con box e sottotitoli bruciati,
quindi il frame mostra quel composito; gli stili aggiungono solo i loro effetti
sopra. Per una resa full-frame pulita serve una sorgente grezza.

## Uso in runtime

```json
{
  "source_asset_id": "<ASSET_ID>",
  "style_id": "fx-vhs",
  "style_version": 1,
  "transcript": {"mode": "auto", "language": "it", "persist": false}
}
```

Sottotitoli nel preset sono spenti; per riattivarli:

```json
{"style_id": "grid-lines", "subtitles": {"enabled": true, "mode": "burn", "style_id": "poppins"}}
```

`grid-lines` è stato renderizzato proprio con questo override (job
`job_1796988314885990092_c4c63200` → child `job_1796988338036906008_03d7f311`).

Payload di prova: `batch-probe.json` (29 item) e i singoli
`fx-vhs.json`, `fx-datamosh.json`, `light-leak-warm.json`, `grid-lines.json`,
`full-frame.json`.

## Consegna Drive (2026-12-11)

Le 32 clip sono nella cartella
[**Clip Effects All 20261124 1080p 10s**](https://drive.google.com/drive/folders/1T5pJ9rk47qkdAJtPJ-ztL0XTdpKx-49_)
come `style_<style_id>_1080p.mp4`, caricate con `bin/admin upload-drive-file`
(`--sha256` + `--verify-md5`, tutti `verified: true`). Il README della cartella
(file Drive `1g5xSSUODlBQ_Tt_Nz7ZtCECqP9ZcO-oa`) è stato aggiornato in place con
la tabella dei nuovi stili e la sezione storico del pack 2026-11-24.

Manifest locale con ID Drive, SHA-256, MD5, byte e job/asset di origine:
[`upload-manifest.json`](upload-manifest.json).

Stato cartella dopo l'upload: 33 file = 32 MP4 + `README.md`, con dimensioni
Drive identiche ai byte locali.
