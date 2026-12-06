# Libreria stock registrata ma mai ingerita: il pool non è certificabile

**Status:** RESOLVED (2026-12-06) — resta aperto solo il comando bulk
**Priority:** P2 (blocca ogni payload che usa la libreria come pool)
**Area:** Catalogo media / `clip_folders` / stock pool / preflight
**Observed:** 2026-12-06, preflight del payload Albano/Romina
**Cartella:** `Stock/Saggezza/Albano E Romina` (`19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2`)

## Errore

```json
"stock": [{
  "kind": "pool",
  "reference": "folder:19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2",
  "resolved": false,
  "certified": false,
  "pool_drive_files": 132,
  "problems": ["la cartella stock 19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2 non
    contiene asset indicizzati nel catalogo (132 file video, 0 certificati):
    il pool shuffle del Master fallirebbe in PUBLISHING_DOCUMENTS"]
}]
```

Lo stesso blocco su tutti e sei i segmenti narrati: nessun pool verde.

## Perché è successo

Il 2026-12-04 la libreria è stata **registrata** come cartella
(`list-drive-folder --source stock --include-root` → righe in `clip_folders`,
11 sorgenti + libreria) e deliberatamente **non ingerita**: nessun download,
nessun asset, nessun embedding. La registrazione serve a classificare la
cartella, non a popolare il catalogo.

Il gate introdotto dal ticket 03 chiede esattamente la seconda cosa: ogni file
che il Master può estrarre dal pool deve essere risolvibile nel catalogo del
Producer. Con 0/132 certificati il verdetto — corretto — è «pool non
certificabile». Il difetto non è nel gate: è che mancava il passo di
ingestione, e il messaggio d'errore non diceva come colmarlo.

## Impatto

- Un payload che chiede «usa tutta la directory Drive Al Bano» non può essere
  inviato, anche se la cartella è registrata da due giorni.
- Senza ingestione il pool shuffle del Master fallirebbe a valle, dopo TTS e
  render (ticket 03).

## Criteri di accettazione

1. La cartella è certificabile: ogni file video elencato ha una riga
   `media_assets` con `drive_file_id`, durata misurata, hash e embedding.
2. Il preflight riporta il pool come `resolved=true, certified=true`.
3. Il messaggio d'errore nomina la causa (asset mancanti) e il conteggio, come
   già fa oggi.

## Implementazione

- `build_stock_manifests.py` (nel job) legge l'elenco Drive registrato
  (`stock-drive-listing.json`, 133 file: 132 video + `README.txt`) e scrive un
  manifest `index-drive-clip` per clip, con titolo, canale e contesto risolti da
  YouTube oEmbed una volta sola e fissati nel file.
- `admin index-drive-clip` per ognuno dei 132 manifest: download, `ffprobe`
  (5.000 s misurati per tutte, `duration_source=measured`), SHA-256, riga
  `media_assets` con `source=stock`, `group=albano_romina_power_stock`,
  `metadata.audio_policy=silent`, embedding del `search_text`.
- Esito: 132/132 indicizzate in ~12 minuti (~5 s per clip, sequenziale), 0
  errori; il preflight successivo riporta `ok:true` senza problemi di stock.

## Residuo aperto

Non esiste un comando che ingerisca una **cartella** intera: si passa da un
manifest per file, e il builder di quei manifest è codice di job
(`ops/jobs/albano_romina_20261206/build_stock_manifests.py`), non una capacità
del CLI. Per una libreria nuova l'operatore deve ricostruire l'elenco e
riscrivere i metadati. Il comando naturale sarebbe
`admin index-drive-folder --folder <id> --group <g> --source stock`, che pagina
`drive-ls`, genera il manifest minimo (nome, group, local_subdir, tags) e chiama
`index-drive-clip` per ogni file, riportando i falliti.

## Note

Collegati: [`03-stock-pool-preflight-verde-master-fallisce.md`](03-stock-pool-preflight-verde-master-fallisce.md)
(il gate che ha reso visibile il buco), [`12-stock-folder-senza-pool-slot-accettato-da-preflight.md`](12-stock-folder-senza-pool-slot-accettato-da-preflight.md)
(la forma folder-only del binding).
