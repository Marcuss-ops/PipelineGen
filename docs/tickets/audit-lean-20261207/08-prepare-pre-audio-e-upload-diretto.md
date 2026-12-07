# 08 — Handoff: `PREPARE` aspetta l'audio e i byte passano due volte

**Data:** 2026-12-07
**Priorità:** P1 (68,5 s di handoff per run corta; ~130 s sui longform)
**Area:** `final_job` prepare, Master 51, Worker 57, consegna Drive
**Impatto:** r17b: `handoff_ms` 68,5 s, di cui 40,1 s di attesa e 17,4 s di
resolve; Worker: 37,4 s di download per 20,1 s di wall. Longform:
`handoff_ms` 86,6 s, `wait_ms` 43,1 s.
**Stato:** APERTO — non eseguito: richiede modifiche a Master/Worker e una run longform reale.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Sintomo

Dalla run r17b:

```
handoff_ms:          68471
handoff_resolve_ms:  17438
payload_ms:          67186
prepare_ms:            812
wait_ms:             40062
queue_ms:             1000
execution_ms:        38000
worker.download_ms:  37440
worker.encode_ms:        0
```

Il `remote_final_job` parte **dopo** `overlay_render` (115 s) e in serie
rispetto a `audio_compile` (36,6 s). La preparazione delle finestre clip non
dipende dall'audio finale, ma aspetta `FinalAudio`. Poi il Worker scarica
37,4 s di byte e il Master li ricarica su Drive (~18 s): due hop per lo
stesso file.

Nei longform lo stesso schema costa 86,6 s di handoff e 43,1 s di attesa,
con `wait_ms` che cresce al crescere del numero di segmenti.

## Causa

1. **`PREPARE` monolitico**: il piano viene preparato in un unico momento,
   dopo che tutte le dipendenze (incluso l'audio) sono pronte. Le finestre
   clip/overlay sono plan-independent e potrebbero partire molto prima.
2. **Doppio hop dei byte**: Worker 57 → Master 51 → Google Drive. Il Master
   possiede le credenziali Drive, quindi il Worker non può caricare
   direttamente su Drive, e il file viene riscritto due volte.
3. **Specchiatura difensiva degli URL**: `remote_final_job.go:335-355` scrive
   lo stesso valore in `source_uri`, `url` e `uri` per compatibilità con
   versioni diverse del resolver. È debito che tiene in vita tre percorsi.

## Fix

1. **Dividere `PREPARE` in due fasi**:
   - `prepare.plan_independent`: finestre clip, overlay, font, piani immagine,
     avviabile appena il piano compilato è disponibile;
   - `prepare.audio_dependent`: solo ciò che richiede `FinalAudio`.
   Il `join_barrier` attende entrambe, ma la prima ha già lavorato durante
   TTS/overlay.
2. **Upload diretto**: Worker → object store condiviso (S3/MinIO) con URL
   pre-firmato emesso dal Master; il Master certifica il receipt e fa la
   copia su Drive **una sola volta**, oppure delega il trasferimento a un
   job di consegna asincrono. Obiettivo: un solo passaggio dei 399 MB.
3. **Ritirare la specchiatura** dopo un deploy di transizione: tutti i
   resolver leggono `source_uri`; `url`/`uri` restano solo in lettura per una
   finestra documentata, poi si rimuovono.
4. **Misura**: separare nel report `prepare_plan_independent_ms`,
   `prepare_audio_dependent_ms`, `transfer_ms`, `drive_copy_ms`.

## Criteri di accettazione

- Longform: `handoff_ms` ≤ 40 s (da 86,6 s), `wait_ms` ≤ 15 s.
- Nessun doppio upload dello stesso SHA: un solo trasferimento verso Drive.
- r17b-like: wall ≤ 5 min (da 6m41s), a parità di output.

## Verifica

- Confronto `remote_final_job.timing` prima/dopo su un payload longform.
- Contatore degli oggetti scritti su Drive per job: deve essere 1 per
  artefatto finale.
