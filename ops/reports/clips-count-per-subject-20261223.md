# Conteggio clip per soggetto — diagnosi e strumento canonico (2026-12-23)

Domanda: "quante clip abbiamo per un soggetto? Gli agenti si confondono tra Drive e database."

## Risposta breve

Sì, ora si può rispondere con **un solo comando** che riconcilia tre fonti che possono
divergere: Drive (file mp4), catalogo (`media_assets`), indice operatore (INDEXED).

```bash
cd refactored
./scripts/with-velox-auth python3 ops/tools/clips_subject_count.py \
  --folder-id <RADICE_DRIVE_DEL_SOGGETTO> --name "<Soggetto>"
```

Esce 0 solo quando le fonti concordano; altrimenti elenca i video/cartelle che non
tornano e il comando di riparazione.

## Risultato su Whack 100 (dopo la riparazione)

| fonte | valore |
|---|---|
| CLIP TOTALI (per video id) | **243** su 19 video |
| in catalogo (collegate a cartella) | 243 |
| su Drive (mp4 ricorsivo) | 243 |
| indicizzate (INDEXED) | 243 |

### Il bug trovato e corretto

`POST /api/media/search` con `filters.folder_id` + `recursive` percorre
`media_folder_edges`. Le 5 sottocartelle nuove del batch 2026-12-23
(`20261223-clips-<vid> - <titolo>`) non avevano l'edge padre→figlio: la ricerca
ricorsiva sulla radice `12Xm2djLK3Tw5ZDuRJ2FEHPHXqQI5qMTn` restituiva **195** clip
invece di 243 (48 nascoste).

Fix: `folderhierarchy --root <radice> --apply` → 1.959 edge upsertati, subtree da 15 a
20 cartelle, ricerca ricorsiva da 195 a **243**.

Corretto anche il bug di `cmd/folderhierarchy` che ignorava i `jobs.json` nel formato
nuovo (`{name: {job_id, ...}}` invece di `{name: "job_id"}`): le aspettative dei job
recenti non venivano caricate (195 → 240).

## Roberto Scarpinato: riparato (261 = 261 = 261 = 261)

| fonte | prima | dopo |
|---|---|---|
| CLIP TOTALI (per video id) | 261 (21 video) | **261** |
| in catalogo (collegate a cartella) | 78 | 261 |
| su Drive | 261 | 261 |
| indicizzate | 261 | 261 |
| via `folder_id` ricorsivo | 78 | 261 |

Le 183 clip del batch `saggezza_scarpinato_20261217` (13 video, 18/12) erano su Drive e
indicizzate ma con `folder_id` NULL: invisibili a ogni ricerca per cartella.

## Backfill globale eseguito

```bash
bin/admin backfill-clip-folder-path --root 1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD --apply
```

`matched=14129 updated=13147 already_aligned=47 failed=935`

- 935 `failed` = file assenti/trashed o catena parent che non risale alla radice Clips
  (non sono clip del catalogo Clips); nessun dato toccato.
- La maggior parte dei 13.147 aggiornamenti sono `folder_path` normalizzati
  (`Rap/Whack 100/20261223-clips-<vid> - <titolo>`); `folder_id` era già giusto per i batch
  recenti ed è stato riempito per i batch vecchi.
- Radice Clips corretta: `1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD`. Il default del comando è la
  radice stock `1ll2RlTaAbhnaLkAjEDBg41lAXUyo-zJ2`, che risponde SKIP su tutto.
- Dopo il backfill gli id cartella cambiano: **rinnovare gli edge** con
  `folderhierarchy --jobs-dir ops/jobs --root <radice> --apply`
  (eseguito: `catalog_leaves=2770 edges=2904 applied=2904`).

## Incidente: un altro agente ha azzerato lavoro non committato

Alle ~13:54 un altro processo sullo stesso repo (`stash` `temp-other-work-ticket07-live`)
ha messo da parte le modifiche tracciate e cancellato i file untracked: sono spariti
`ops/tools/clips_subject_count.py`, i report in `ops/reports/` e la §4b del runbook.
Tutto ripristinato (patch dallo stash, tool ricreato, report ri-scaricati da Agent Drive).
**Attenzione:** file untracked/working-tree non sono al sicuro fino al commit.

## Cosa è stato aggiunto

- `ops/tools/clips_subject_count.py` — contatore canonico (fonti riconciliate, per video,
  per cartella, elenco dei video "fuori dalle cartelle").
- `docs/operations/media-clip-discovery-and-review.md` §4b — la procedura, con le due
  trappole note e i comandi di riparazione.
- `cmd/folderhierarchy` — parsing `jobs.json` in entrambi i formati.

## Regola operativa

1. Mai contare da Drive a occhio né da una query ANN (limitata).
2. La verità è il conteggio per **video id** (assets indicizzati per video sorgente).
3. `folder_id` ricorsivo serve per il browsing, non per il conteggio.
