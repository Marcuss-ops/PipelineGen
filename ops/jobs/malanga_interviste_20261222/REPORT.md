# Corrado Malanga — batch interviste `clips.process` (22/12)

## Scope

11 video YouTube di interviste a Corrado Malanga, selezionate tra i canali
autorevoli/tematici e non ancora processate. Sono state escluse 3 fonti senza
trascrizione originale utilizzabile:

- `0tibYn3xXHM` — `TRANSCRIPT_EMPTY`
- `dp-pPcmiWjw` — `YTDLP_BAD_RESPONSE`
- `-TuZQVQ1DR8` — `YTDLP_BAD_RESPONSE`

Nessuna traduzione: le trascrizioni usate sono quelle originali (`it` per 9
video, `en` per `o1lKY-KZegY` e `nSGgTISx3w0`).

Video processati: `LIz2GaZOkgs`, `o1lKY-KZegY`, `Mhk0zdEoJ2s`, `KHAlGKZEaHU`,
`pN-Lj5G8Y2Y`, `xkOdZvrjXjY`, `BtwRqdCMGj4`, `ZfcVfnYPMBo`, `pstZklJDFUo`,
`RKTem1p_gog`, `nSGgTISx3w0`.

## Destinazione

Drive tree canonica A (la tree B resta in quarantena):

- folder: `1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv`
- percorso: `Clips/Saggezza/Corrado Malanga`
- sottocartelle: `20261222-malanga-clips-<video_id>`

## Editoria (regole classiche)

- clip `<= 40 s`, hook `<= 15 s`, micro `<= 10 s`;
- finestre ancorate a cue reali della trascrizione, coppie `(start, end)`
  distinte;
- quantità: 30/5/5 per video oltre 20 min, 20/4/4 per `Mhk0zdEoJ2s`
  (17 min circa).

Totale editoriale: **428 segmenti** (320 clip, 54 hook, 54 micro).
`clips_payload_builder.py --validate-job`: **0 violazioni**.

## Esecuzione

- 11 payload, 11 job sottomessi con chiave
  `malanga-interviste-20261222-<payload>`;
- `clips_wait.py`: `status=OK`, `exit=0`, 11/11 `SUCCEEDED` in 3960 s;
- upload Drive e indice: 428/428, 0 pending, 0 failed.

Durante l'esecuzione si sono verificati diversi `RETRY_WAIT` transitori, tutti
risolti senza fallimenti terminali.

## Verifica e riparazione

Il primo `clips_verify.py --drive --inventory-scope batch_subset` dava
**428 issue**, tutte `copyright_receipt` mancanti; job, cartelle e indice
erano già corretti.

Riparazione applicata con `apply_copyright_receipts.go` tramite
`CanonicalAssetWriter.PatchAsset` (PostgreSQL media SSOT), usando il manifest
`copyright-receipt-repair.json` costruito dai `content_sha256` dei job result:

- 428 ricevute `copyright.v1` scritte come **oggetti strutturati**;
- zoom 5, mirror, old TV audio, `audio_status: applied`, filtri video/audio
  applicati.

Nota: `bin/admin apply-asset-metadata-batch` non è utilizzabile qui perché
usa la via legacy `GetMediaClip` e non vede gli asset presenti solo in
`media_assets`.

## Esito finale

`verify-result.json`: **ok=true, 11/11 job, 428 segmenti, 0 issue**.

- Drive: 11/11 leaf folder, 428/428 asset, `assembly_ready` per tutti;
- indice: 428/428 `INDEXED`;
- copyright: 428/428 `verified`;
- inventario operatore `batch_subset`: 428/428 segmenti attesi ritrovati.
