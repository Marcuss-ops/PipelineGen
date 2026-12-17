# 06 — [P2] Copyright transform senza prova per asset e senza controllo in `clips_verify`

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `internal/capabilities/youtube/usecase/process_segment_step3to5.go` (`resolveSegmentCutMode`), `metadata` writer asset, `ops/tools/clips_verify.py`

## Evidenza misurata

Tutti i 10 payload del batch hanno il blocco copyright completo:

```json
"copyright": {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}
```

e l'endpoint lo valida e lo inoltra
tramite `youtube_extract.go` e `jobs/job_handler.go`.
`resolveSegmentCutMode` forza `CutModeNormalize` quando
`cmd.Copyright.Active()` e il bridge inoltra i tre parametri all'executor.

L'asset ispezionato non conserva una ricevuta dell'esecuzione:

```text
$ ./scripts/with-velox-auth ./scripts/velox clips get yt_TXHrtibkGfs_0_9_v1 --json
metadata keys: clip_duration_sec, clip_end_sec, content_hash, delivery_status,
drive_file_id, ..., summary, tags, title, topics, ...   # nessuna chiave copyright/transform
```

(keywords cercate: `copy`, `treat`, `zoom`, `mirror` → 0 risultati).

`clips_verify.py` chiude verde (`TOTAL jobs 10/10 segments=82 issues=0`) senza
controllare che il trattamento copyright sia stato applicato: un payload
senza `copyright` o con transform inerti verrebbe verificato esattamente allo
stesso modo.

## Impatto

- Non c'è prova per-asset che il requisito "copyright yes" sia stato applicato
  dopo il cut; l'unica evidenza è il payload (input), non l'output.
- Una regressione nel forwarding/executor (es. campo perso o trasformazione
  disattivata) non verrebbe rilevata da verifica né da audit.

## Soluzione passo-passo

1. In [`process_segment_step3to5.go`](../../../internal/capabilities/youtube/usecase/process_segment_step3to5.go)
   individuare l'output finale che ha superato taglio, eventuale retry,
   verifica e calcolo dell'hash. Distinguere nel contratto la policy
   richiesta dalle operazioni confermate dall'executor. Salvare per il
   file finale zoom effettivo, mirror effettivo, trattamento audio,
   revisione del profilo e digest del file secondo il formato canonico.
2. Estendere il risultato del taglio
   [`mediaexec.v2`](../../../internal/platform/media/rustexec/video_processor.go)
   con una ricevuta emessa dopo l'esecuzione del piano filtri. Il bridge Go
   verifica che la ricevuta corrisponda al file finale e alle operazioni
   richieste. Un audio assente o scartato deve avere un esito esplicito
   secondo la policy (es. requisito insoddisfatto quando
   `old_tv_audio=true`). Un tentativo ripetuto eredita la ricevuta
   esclusivamente dal tentativo vincente. Il successo del cut o i soli
   dati in input non provano ogni operazione.
3. Passare la ricevuta alla costruzione dell'asset in
   [`process_segment_helpers.go`](../../../internal/capabilities/youtube/usecase/process_segment_helpers.go)
   e salvarla via [writer canonico](../../../internal/platform/postgres/media/clip_writer.go)
   prima che l'asset possa risultare consegnato. Preservare il campo nei
   patch di enrichment successivi. Versionare il contratto e fare il
   rollout con il worker compatibile prima di attivare il gate per i
   nuovi job. Se la dedup trova un asset con ricevuta assente o diversa,
   rendere visibile il conflitto rispetto al requisito di trasformazione.
4. In [`clips_verify.py`](../../../ops/tools/clips_verify.py) risolvere
   ogni segmento per identità esatta (dipendenza dal [ticket 10](10-P2-clips-verify-segmenti-sbagliati.md))
   e leggere i dettagli dell'asset tramite l'endpoint operator.
   Confrontare policy e ricevuta, incluse tutte le operazioni attive e
   il digest dell'output. Il report indica asset, richiesta, ricevuta e
   motivo del mismatch. Per asset legacy senza prova, riportare esito
   indeterminato e codice 1 quando la trasformazione era richiesta.
   Mantenere codice 2 per errori API. Per job senza trasformazione
   richiesta, usare la verifica di consegna normale.
5. Per gli 82 asset storici cercare una ricevuta affidabile legata
   allo stesso checksum. Registrarla solo se ricostruibile con prova
   per asset. Se l'evidenza manca, lasciare il report storico come
   verifica di consegna e riportare la trasformazione come indeterminata.
   Una nuova consegna trattata, se decisa, richiede un percorso
   esplicito di nuova versione compatibile con la dedup.

## Verifica che chiude il ticket

- Testare il bridge Go con `go test ./internal/platform/media/rustexec ./internal/capabilities/youtube/usecase -count=1`.
  Usare inoltre un campione sintetico asimmetrico e con tono noto
  per verificare su output del worker i filtri video e audio, inclusi
  retry e sorgente priva di audio. Il test di forwarding esistente
  dimostra il passaggio dei campi sul wire.
- Eseguire `python3 -m pytest ops/tools/tests/test_clips_verify.py -q`
  con casi di ricevuta corrispondente, mancante, campo diverso,
  checksum diverso, dedup con ricevuta incompatibile e payload senza
  trattamento. Verificare in staging un nuovo job breve con trattamento
  e `clips_verify.py --drive --output-json`, approfondendo ogni asset
  tramite `velox clips get`.

## Chiusura (2026-12-17) — RISOLTO

Commit VeloxEditing: `90890c8cf`. Commit BrainRust: `8d8895b6b89c4cc6496e9f52a998ecaccae9fed5`
(`worktree_dirty=false`; manifest `bin/BRAINRUST_RELEASE.json`).

- BrainRust (`pipelinegen-muscles`): `TransformReceipt` in
  `protocol/response.rs` e schema `contract/mediaexec.v2/response.schema.json`;
  `COPYRIGHT_PROFILE_REVISION = copyright.v1`; `cut.rs`,
  `transform_operations.rs`, `probe.rs` emettono la ricevuta solo dopo
  l'applicazione reale dei filtri e il calcolo SHA dell'output (cache hit senza
  ricevuta; audio assente/scartato esplicito; `normalize` con copyright fail-closed).
- Go: `TransformReceipt.ValidateFor` in `internal/kernel/media/exec_types.go`;
  `rustexec.VideoProcessor.CutAndNormalizeWithReceipt` verifica ricevuta,
  policy e SHA del file finale (rimuove l'output e fallisce closed su mismatch);
  forwarding da usecase → `CanonicalClipMetadata.CopyrightReceipt` →
  `TypedMetadata.ToMap` (chiave `metadata.copyright_receipt`) e patch enrichment
  (`metadataPatchFromCanonical`, preservando la chiave nel merge JSONB). Il
  controllo fail-closed in `process_segment_step3to5.go` rifiuta un job con
  copyright attivo senza ricevuta.
- `ops/tools/clips_verify.py`: verifica la ricevuta contro policy
  (zoom/mirror/old_tv_audio, `video_filter_applied`, `audio_filter_applied`,
  `audio_status`) e `output_sha256 == content_hash`; `--allow-missing-copyright-receipt`
  riporta gli asset legacy come `indeterminate` (non verde). Nuovo test writer.

Verifica:

```text
$ cargo test -p pipelinegen-muscles --lib
test result: ok. 180 passed; 0 failed
$ go test ./internal/platform/media/rustexec ./internal/capabilities/youtube/usecase \
    ./internal/platform/postgres/media -count=1
ok
$ python3 -m pytest ops/tools/tests/test_clips_verify.py -q
21 passed
```

Staging nuovo job breve (1 segmento 00:63–00:68, copyright completo,
destinazione `20261217-clips-copyright-smoke2`), verificato con
`clips_verify.py --drive --inventory-scope batch_subset --output-json`:

```text
OK staging-copyright SUCCEEDED exp=1 up=1 idx=1
TOTAL jobs 1/1 segments=1 issues=0
copyright outcome=verified
metadata.copyright_receipt = {
  "profile_revision":"copyright.v1","zoom_percent":5,"mirror":true,
  "old_tv_audio":true,"video_filter_applied":true,"audio_filter_applied":true,
  "audio_status":"applied","output_sha256":"f2d1c019...f0779"
} == content_hash
```

Gli 82 asset storici non hanno ricevuta ricostruibile: il report storico
`verify-result.json` è una verifica di consegna valida (`ok=true,
jobs_total=10, jobs_ok=10, segments_total=82, issues=0`) con 82/82
`copyright_indeterminate`; per una nuova consegna trattata serve un nuovo job
(non il resubmit deduplicato). Evidenza staging in
`ops/jobs/garlasco_youtube_new_20261217/copyright-staging/`.
