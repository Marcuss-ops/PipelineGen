# Stato dell'albero Clips — inventario completo e riconciliazione (2026-12-23)

Domanda: "quante clip abbiamo per soggetto in tutte le cartelle dentro `Clips`?"
Tabella completa: `ops/reports/clips-fleet-count-20261223.md` (265 soggetti).
Questo file è la lettura d'insieme, cosa è stato riparato e cosa resta fuori perimetro.

## Stato finale — tutto allineato

| | |
|---|---:|
| radice `Clips` | `1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD` |
| soggetti (`Categoria/Soggetto`) | **265** |
| clip in catalogo (`yt_*`) | **13.419** |
| video sorgente distinti | **1.325** |
| cartelle foglia | **1.093** |
| indicizzate (INDEXED) | **13.419** (100%) |
| clip `.mp4` su Drive | **13.419** |
| soggetti allineati (catalogo = indice = Drive) | **265/265** (exit 0) |

Fuori perimetro, contati a parte:

- **2.026 `.mp4` manuali/legacy** su Drive (`clip_001.mp4` ecc., 91 cartelle): materiale
  editoriale messo a mano, mai passato dalla pipeline clip. Non sono clip indicizzate e
  non entrano nel confronto. Es.: Gigi D'Alessio 447, Briatore 168, Bonolis 168,
  De Gennaro 161 (vedi `ops/jobs/de_gennaro_contorno_20261130/CLIP-LOCATIONS.md`).
- **49 asset non-clip** dentro l'albero (render `script.localized_render`, `clip.render`,
  ingest `clip_drive`, stub QA `qa-20261209`): indicizzati ma non sono clip YouTube.

Comando (una passata, non uno per soggetto):

```bash
cd refactored
./scripts/with-velox-auth python3 ops/tools/clips_fleet_count.py \
  --json-out /var/tmp/clipsfleet/fleet.json \
  --markdown-out ops/reports/clips-fleet-count-20261223.md
```

Tempi reali: **~6 min** a freddo (catalogo 30 s, inventario indicizzati 2 min 20 s,
listing Drive 4 min su 12 categorie in parallelo), **~30 s** con le cache.

## Cosa è stato riparato (in ordine)

1. **`folder_id`/`folder_path` di tutte le clip YouTube** — `backfill-clip-folder-path`
   con la radice `Clips` (non la stock di default): `matched=14129 updated=13147`.
2. **Edge di gerarchia** rinnovati dopo il backfill: `catalog_leaves=2770 edges=2904`.
3. **282 `folder_path` stantii** dei batch 20-21/12 (mancava la categoria):
   `folder-path-backfill`, 17 gruppi / 240 asset, 0 errori.
4. **Bug in `walkDriveTree`** (`cmd/admin/internal/audit/clip_drive_audit.go`): la BFS
   riusava l'array della coda (`next := queue[:0]`) mentre iterava, quindi seguiva ID
   sbagliati e visitava 26 cartelle su 1.100 → `clip-drive-orphan-cleanup` dichiarava
   "0 orfani". Corretto (`next := make(...)`) + test di regressione
   (`TestWalkDriveTreeVisitsEveryBranch`).
5. **340 clip `.mp4` orfane su Drive** (non referenziate da nessuna riga) spostate nel
   trash Drive con `clip-drive-orphan-cleanup --root <Clips> --apply`: `trashed=340
   failed=0` (reversibile).
6. **225 clip il cui file Drive era nel trash** (batch `lil_baby_news_20261220`: 221,
   più 4 di `Saggezza/Andrea Ruscica…`) ripristinate con il nuovo comando canonico
   `bin/admin restore-drive-files <file-id,…>` (inverso di `trash-drive-files`):
   `restored=225 failed=0`. Nota: `Files.Update{Trashed:false}` senza
   `ForceSendFields: ["Trashed"]` è un no-op (omitempty), il comando lo gestisce.
7. **`clip-drive-orphan-cleanup`/`clip-drive-audit`** ora visitano tutto l'albero.

## Trappole dello strumento (documentate in `docs/operations/media-clip-discovery-and-review.md` §4b)

- `bin/admin drive-ls -recursive` ha un **timeout fisso di 5 minuti** e salta in silenzio
  le cartelle non raggiunte (exit ≠ 0): per l'intero albero si elenca **per categoria**
  e si unisce.
- Il conteggio "per video id" va bene per un soggetto singolo; per l'albero si conta
  per `folder_path` + verifica per **id file Drive** (i file rinominati a mano
  `<video> - <titolo>.mp4` esistono in 3 soggetti e il nome non basta).
- Il confronto "indicizzate" va fatto sull'inventario completo: gli asset non-YouTube
  (`clip.render`, `clip_drive`) non compaiono in `source=youtube` e sembravano non
  indicizzati.

## Secondo giro (verifica col binario nuovo)

- `clip-drive-audit` con il walk corretto: **1.627 cartelle, 15.617 file**, `orphan_clip_files=0`,
  `untracked_uploads=0`, `folder_id_mismatch=0`, `folder_path_mismatch=0`, `link_file_id_mismatch=0`.
- **41 clip fantasma** (nessun file Drive, nessun file locale, solo una cartella e un `.txt` su
  Drive) eliminate con `bin/admin delete-clip-by-drive-file --asset-id` (41/41, 0 errori).
- L'audit contava anche le righe `lifecycle_state='DELETED'`: filtro aggiunto
  (`audit_readers.go`), ora `no_drive_file_id=0`.
- Contatore per soggetto: `VELOX_BASE_URL` vuoto in `.env` faceva fallire i tool
  (`unknown url type`); ora fallback a `http://127.0.0.1:8000` in
  `clips_subject_count.py` e `clips_verify.py`.
- Verifica puntuale sui casi che erano rotti: Whack 100 243, Scarpinato 261, Lil Baby 224,
  Ruscica 300, Galimbe 118 — tutti `exit 0` (catalogo = indice = Drive).

### Cosa resta fuori dall'albero Clips

L'audit su `Clips` riporta `clips_total=14.073` contro `aligned=13.419`: le **654** clip in più
stanno in altre radici Drive (`Stock/Crime/Brazil/...`, `Interviste_20261124`, `vannacci`,
`michelle obama`, cartelle non più esistenti) — sono un'altra libreria, non un
disallineamento di `Clips`. Per contarle va lanciato lo stesso audit sulla radice Stock
(`1HiznfBK9OZr_CcvcJRzkBw12_3rL3x7_`).

## Regola

- Un soggetto: `ops/tools/clips_subject_count.py --folder-id <radice> --name`.
- Tutto l'albero: `ops/tools/clips_fleet_count.py`.
- Entrambi escono **0** solo se catalogo, indice e Drive concordano.
