# 06 — Due run nella stessa cartella: 120 nomi `clip_NNN.mp4` duplicati e nessun metadata su Drive

**Data:** 2026-12-10
**Priorità:** P2 (la cartella consegnata all'editor non è auto-consistente)
**Osservato durante:** consegna dei due run nella subdir
`20261210-belen-stefano-stock`
**Area:** `internal/capabilities/assets/providers/stock/stockpipeline/publish`,
`internal/capabilities/assets/providers/stock/stockpipeline/finalize`

**Stato:** FIXED (2026-12-10, vedi §6)

---

## 1. Cosa è successo

Destinazione: cartella Drive `Belén Rodríguez e Stefano De Martino`
(`1TQT3K3fZwM1Fy6k4LhQe47mWGVRY0tuj`) → subdir
`20261210-belen-stefano-stock` (`1hqb3MCsWJxkm_HbWg6S7RKmsbtWtYCBQ`).

Dopo i due run (135 + 120 clip) la cartella contiene:

```text
count: 255
unique names: 135
duplicati: clip_001.mp4 … clip_120.mp4 (2 copie ciascuno)
metadata su Drive: 0 file
```

Il job Belén riporta `metadata_artifact_id=stock:…:metadata` ma
`metadata_remote_file_id=""`; l'artefatto `metadata.json` resta in
`/var/tmp/pipelinegen/pipelinegen-stock-metadata-*.json`.

## 2. Causa

- Il nome del file è `clip_%03d.mp4` con indice **per run**, e la destinazione
  risolta è la radice passata in `drive_folder_id`: quando `folder_name` è
  vuoto il publish non crea una sottocartella per run/sorgente. Due run nella
  stessa cartella ripartono da `clip_001`.
- La consegna del metadata non è richiesta in questo percorso
  (`metadata_remote_file_id` vuoto): la mappa sorgente→clip esiste solo nel job
  result e nel file temporaneo dell'host.

## 3. Impatto

- 120 file hanno un nome ambiguo nella stessa cartella: un editor che ordina
  per nome non sa quale `clip_042.mp4` appartenga a quale intervista.
- Senza `metadata.json` la provenienza (URL sorgente, `start_sec`/`end_sec`,
  titolo) non è ricostruibile dalla cartella.
- Un upload successivo con lo stesso nome non sovrascrive (Drive permette
  duplicati) ma moltiplica i file, quindi il problema peggiora a ogni run.

## 4. Criterio di accettazione

1. I nomi dei file includono un identificatore stabile del run o della
   sorgente (es. `clip_001__IJo4-GdYRt0.mp4` oppure una sottocartella per
   sorgente), così due run nella stessa destinazione non collidono.
2. `metadata.json` (mappa clip → sorgente, finestre, titoli) è pubblicato nella
   stessa cartella delle clip, oppure il job result espone un link scaricabile.
3. Test: due run con la stessa `drive_folder_id` producono 0 collisioni di nome
   e 2 metadata distinti.

## 5. Evidenza

- `GET /api/drive/files?folder_id=1hqb3MCsWJxkm_HbWg6S7RKmsbtWtYCBQ` →
  `count=255`, 135 nomi unici, 0 file `metadata`.
- Job `job_1796887455296982462_acccafa2` → `stock.publish: SUCCEEDED
  chunk_count=135 metadata_remote_file_id=""`.
- Job `job_1796888125119430982_202a848a` → `chunk_count=120`.

---

## 6. Chiusura (2026-12-10)

**Stato: FIXED per i nomi clip e per la pubblicazione del metadata.**

- `publish/naming` (`ClipSegmentFilename`) aggiunge l'ID sorgente:
  `clip_001__IJo4-GdYRt0.mp4`. Due run con sorgenti diverse nella stessa
  cartella non collidono più; il fallback storico resta per sorgenti senza ID.
- `SkipMetadataUpload` è tornato `false`: il run-level `metadata.json` è
  pubblicato nella cartella delle clip. Il sidecar per-gruppo non si chiama più
  `metadata.json` ma `metadata_group__<run_fp12>.json`, quindi non duplica il
  manifest nello stesso run; il per-chunk (quando usato) è
  `metadata_clip_<i>.json`.
- Test: `naming/clip_filename_test.go` (token sorgente, fallback URL, due
  sorgenti ⇒ nomi diversi). Passa.
- Prova live (cartella scratch `20261210-ticket-verification`): consegnati
  `clip_001__jNQXAC9IVRw.mp4`, `metadata.json` e
  `metadata_group__<fp>.json`; job `SUCCEEDED`.
- Limite onesto: due run della STESSA sorgente riusano lo stesso nome clip
  (l'upload è content-addressed e riusa il file); per sorgenti distinte la
  collisione è eliminata.
