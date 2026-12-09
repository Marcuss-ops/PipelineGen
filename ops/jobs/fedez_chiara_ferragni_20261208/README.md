# Fedez e Chiara Ferragni — nuove clip YouTube + libreria stock (2026-12-08)

**Cartella clip (Drive):** `Clips/Saggezza/Fedez e Chiara Ferragni`
(`1RdI5-zd9KDVsGaiKPfKBRwDAVPAqML0q`)
**Cartella stock (Drive):** `Stock/Saggezza/Fedez e Chiara Ferragni`
(`14FbolfeT7fku8EUSXM93K_jPypK5qPKg`)
**Categoria clip:** `clip` · **Catalogo:** `folder_path = Saggezza/Fedez e Chiara Ferragni`

## Cosa è stato fatto

### 1. Nuove clip da YouTube → `Clips/Saggezza/Fedez e Chiara Ferragni`

Tre video recenti su Chiara Ferragni, ognuno con una spec editoriale costruita
sulla trascrizione italiana reale (sottotitoli `it` scaricati con il wrapper
`scripts/yt-dlp-pipeline`). Un video = un job `POST /api/clips/process`, in
sequenza, con `destination.folder_id` esplicito e `create_subfolder: false`
(destinazione piatta, come i batch Garlasco).

| Video | Titolo | Canale | Durata | Segmenti | Job | Esito |
|---|---|---|---:|---:|---|---|
| `-AK3V8nkUps` | CHIARA FERRAGNI commenta alcune scene dal suo DOCUMENTARIO | Netflix Italia | 5:35 | 11 | `job_1796761537001860163_3b74b5ca` | 11/11 |
| `nyrPr5nrP0g` | Da Fedez a Josè: Chiara Ferragni racconta la sua nuova vita | Rai | 2:21 | 6 | `job_1796761439614972338_1344fab5` | 6/6 |
| `H19BMa8DkRw` | Il documentario Netflix su Chiara Ferragni è la fine? | NON SOLO CULT | 7:00 | 8 | `job_1796761633253960271_1193e4b5` | 8/8 |

- **25/25 clip elaborate**, `failed=0`, `skipped=0` in tutti e tre i job.
- **25 file nella cartella Drive** (verificato con `admin drive-ls`: 25 file,
  0 sottocartelle), 25 righe `media_assets` `ACTIVE` + `INDEXED`, 25
  `drive_file_id`, 25 embedding `intfloat/multilingual-e5-base`.
- `folder_path` riportato a `Saggezza/Fedez e Chiara Ferragni` con
  `admin folder-path-backfill` (il job YouTube nasce con il folder id come
  path, come i batch precedenti).
- I byte locali restano nello staging canonico della pipeline YouTube,
  `data/media/clips/general/yt_<video_id>/` (lo stesso layout dei job Garlasco;
  `data/media/clips/saggezza/` è riservato alle clip indicizzate da Drive).

Verifica ANN (`POST /api/media/search`, query «Chiara Ferragni documentario
Netflix», `mode: ann`, `source=youtube`, `media_type=video`): le clip nuove sono
ai primi posti con score 0.883, 0.852, 0.837, 0.833.

### 2. Libreria stock → `Stock/Saggezza/Fedez e Chiara Ferragni`

I 20 file `foto_01..20.mp4` della libreria erano registrati su Drive ma **non
erano nel catalogo** (0 righe `asset_locations`). Sono stati indicizzati con 20
manifest `index-drive-clip` (stessa forma del ticket Albano):

- `source=stock`, `category=stock`, `local_subdir=stock/saggezza/fedez-e-chiara-ferragni`,
  tag `stock`, `saggezza`, `fedez_e_chiara_ferragni`, `audio_policy=silent`.
- **20/20 `ACTIVE` + `INDEXED`**, 0 fallimenti, durata 5.000 s misurata per
  tutte, profilo bitstream misurato (`video_*`), location Drive presente.
- `folder_path = Saggezza/Fedez e Chiara Ferragni/stock`.
- Non è stata usata `ingest-stock-folder`: avrebbe richiesto `normalize=true` e
  quindi la riscrittura in place dei 20 MP4 su Drive (tutti non
  assembly-ready). L'indicizzazione per manifest non tocca i file originali.

## File

| File | Ruolo |
|---|---|
| `spec.<video>.json` | Spec editoriale (titolo, canale, durata, finestre, topic, sintesi, vettore) |
| `build_payload.py` | Spec → payload `POST /api/clips/process` (riuso del builder Garlasco) |
| `payload.<video>.json` | Payload inviato |
| `submit_clip.sh` | Invio + poll su `/api/jobs/{id}/full`, salva job id, poll log e result |
| `job.<video>.id`, `poll.<video>.log`, `result.<video>.json` | Stato e prove dei tre job |
| `build_stock_manifests.py` | Genera i 20 manifest stock dallo snapshot `ops/drive_inventory/latest/stock.json` |
| `manifests-stock/*.json` | Manifest `index-drive-clip` della libreria stock |
| `run_stock_index.sh` | Loop idempotente con marker `indexed-stock/*.ok` |
| `stock-index.log`, `stock-progress.log`, `stock-fail.log`, `stock-done.marker` | Log e chiusura del run stock |

## Riavvio

```bash
cd refactored
# clip (riusa job.<id>.id se presente; per rifare un video rimuoverlo)
bash ops/jobs/fedez_chiara_ferragni_20261208/submit_clip.sh ops/jobs/fedez_chiara_ferragni_20261208/payload.-AK3V8nkUps.json

# stock (salta i marker già presenti)
bash ops/jobs/fedez_chiara_ferragni_20261208/run_stock_index.sh
```

## Note

- Le clip sono state estratte con finestre editoriali esplicite: `selection.mode=important`
  non è usato perché il resolver fallisce chiuso senza analyzer LLM.
- Il job YouTube scrive `category=clip` (singolare), come i batch Garlasco; le
  630 clip del 2026-12-05 usano `clips` (plurale) perché passano da
  `index-drive-clip`. Il filtro di ricerca per soggetto non dipende dalla
  categoria.
- Trascrizioni italiane usate per scegliere le finestre: cache locale in
  `/tmp/ferragni-subs/` (non versionata).

## Batch 2026-12-08 — Fabio D'Amato pt.1 + Storie Oltre le Stories

| Video | Titolo | Durata | Clip | Job | Esito |
|---|---|---|---:|---|---|
| `86bZE_HwGn8` | Fabio Damato: la favola Ferragni ha chiesto il conto - PARTE 1 | 2:05:00 | 40 | `job_1796762663533332786_30670365` | 40/40 |
| `ZOn-lIJ9Dic` | (S1:EP3) Chiara Ferragni e Francesca Ferragni: essere fragili è ok! | 54:23 | 36 | `job_1796762671765053666_34349410` | 36/36 |
| `yb2SMVgbs1g` | geo-block Italia | — | 0 | — | non scaricabile |

- Tre livelli per video: 20 clip + 11 hook + 9 micro (`86bZE_HwGn8`),
  15 clip + 12 hook + 9 micro (`ZOn-lIJ9Dic`). Spec in
  `spec.<video>.json`, payload in `payload.<video>.json`, JSON editoriale in
  `clips-20261208.json`.
- Entrambi i job `SUCCEEDED`, `requested=processed`, `failed=0`, `skipped=0`.
- 76/76 asset `ACTIVE` + `INDEXED`, 76 `drive_file_id`, 76 embedding,
  `folder_path = Saggezza/Fedez e Chiara Ferragni`
  (`admin folder-path-backfill`). Cartella Drive
  `1RdI5-zd9KDVsGaiKPfKBRwDAVPAqML0q`: 101 file (25 precedenti + 76 nuovi).
- `yb2SMVgbs1g`: YouTube risponde «available in Italy»; nessuna clip prodotta.
