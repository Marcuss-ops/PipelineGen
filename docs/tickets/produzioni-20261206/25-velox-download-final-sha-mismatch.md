# 25 — `velox download-final` verifica lo SHA sbagliato sugli artifact Drive

**Data:** 2026-12-06
**Area:** `cmd/velox/download_final.go`
**Impatto:** medio — il download del master pubblicato fallisce con SHA mismatch
anche quando il file Drive è corretto; l'unico workaround è costruire a mano
l'URL `drive.usercontent.google.com/download?...&confirm=t`
**Stato:** APERTO — workaround verificato sul master r17b; il CLI non è corretto.

## Sintomo

Con il job r11 `job_1796579431375576985_43028d46`:

- `bin/velox download-final ...` (path admin, artifact bearer) scarica il file
  ma termina con SHA mismatch: dichiarato `58506049…`, calcolato `7cca7c…`.
- Lo stesso file scaricato dall'URL diretto
  `https://drive.usercontent.google.com/download?id=1rs6Kmb…&export=download&confirm=t`
  ha SHA `7cca7c6f2f63a5b2513695bbffdbbf86662c837cc18001f70eb013542d3ff010`,
  esattamente quello nel `remote_final_job` del job.
- Il file è leggibile e riproducibile: il master r11 è valido; il problema è
  nel percorso di download/verifica del CLI.

## Causa probabile

Il percorso admin usa `artifact_url` nel formato Drive “view” con il bearer
token; Drive restituisce una pagina/redirect (o un contenuto diverso dal
binario), quindi l'hash calcolato non è quello del master. Il percorso M2M
(`downloadFinalArtifactM2M`) e il download diretto `drive.usercontent` con
`confirm=t` funzionano.

## Fix proposto

1. Nel path admin, convertire gli URL Drive `file/d/<id>/view` in un download
   diretto (`drive.usercontent.google.com/download?id=<id>&export=download&confirm=t`)
   prima di applicare il bearer, oppure usare il percorso M2M anche per
   l'admin.
2. Non verificare lo SHA sul corpo di una pagina di errore/redirect: fallire
   con un errore di download esplicito, non con “sha256 mismatch”.
3. Aggiungere un test con un artifact_url Drive “view” e un corpo binario
   servito dal download diretto, così il contratto non regredisce.

## Evidenza

- Job r11: `job_1796579431375576985_43028d46`, final Drive
  `1rs6Kmb_-2IZlg8f08Rdj_DMc8BVtUMRu`, SHA
  `7cca7c6f2f63a5b2513695bbffdbbf86662c837cc18001f70eb013542d3ff010`.
- Log: `ops/jobs/albano_romina_20261206/download-r11.log`.
- r17b: Job `job_1796584946542547978_b89578bf`, Drive
  `1gs556zXbMHgzVEkiizY_wtLxCaz5BFYG`, SHA job
  `fff9ed43551c55cb8074486b6d3521f79e08650925094fbb75d978bd575aa700`.
  Download diretto `drive.usercontent…&confirm=t` → SHA identico, 399.235.162
  byte. Il lavoro è stato chiuso col download diretto, non col CLI.
