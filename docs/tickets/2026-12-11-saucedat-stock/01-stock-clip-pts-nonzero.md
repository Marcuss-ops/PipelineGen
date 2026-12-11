# 01 — Clip stock non assembly-ready: PTS iniziale 0.021 s e gate di certificazione non vincolante

## Sintomo

Il job stock `job_1796983281291822737_4addc807` termina `SUCCEEDED` e pubblica
90 MP4 su Drive, ma in catalogo ogni clip risulta:

```json
{
  "assembly_ready": false,
  "assembly_ready_reason": "timestamp iniziale video 0.021000 s (atteso 0)",
  "index_state": "INDEXED",
  "duration_ms": 5000
}
```

Esempio: `planner:3030316537663739:3`
(`clip_070__0YQ9CHAxiO8.mp4`).

`ffprobe` conferma che il primo packet video ha `pts_time=0.021000`, cioè metà
frame a 24 fps. Il worker di montaggio fa packet-copy del video e richiede che
il primo PTS sia esattamente `0`: con 21 ms di offset il clip viene rifiutato o
montato con un frame nero/slittato.

## Evidenza

```bash
ffprobe -v error -select_streams v:0 -show_entries packet=pts_time \
  -of csv=p=0 data/cas/sha256/60/60d74fc0....mp4 | head -1
# 0.021000
```

La normalizzazione canonica sullo stesso file produce un output pronto:

```bash
/tmp/tmpnorm -input <clip> -output /tmp/norm.mp4
# {"ready":true,"pts":0,"pts_known":true,
#  "extradata":"7201ce80...","gop_aligned":true,"level":"4.0","ok":true}
```

L'extradata resta lo stesso (`7201ce80a2b2…`), quindi il profilo H.264 è già
quello certificato: cambia solo il timestamp iniziale.

## Causa radice

Due difetti si sommano.

### 1. Il gate non controlla le deficienze

`internal/capabilities/assets/providers/stock/stockpipeline/extract/step_extract_clips_certify.go:32`

```go
facts, err := certifier.CertifyClip(ctx, clipPath)
if err != nil { return false, facts, err }
return true, facts, nil   // ← "certified" significa solo "il probe è riuscito"
```

`certified=true` non implica `facts.AssemblyReady()`. Il chiamante
`step_extract_clips_publish.go:129-146` controlla solo `certErr != nil`, quindi
un clip con `Deficiencies()` non vuote viene hashato, caricato e committato.

### 2. Nessuna normalizzazione nel percorso stock

Il commento del gate dice "not packet-copy compatible after the canonical
normalize", ma nel percorso `extract_clips` non esiste alcuna chiamata a
`assemblyready.Normalize`/`NormalizeVerified`. Il cutter produce il file con
l'offset della sezione sorgente; il certifier lo misura e lo lascia passare.
Il percorso che normalizza davvero è solo `admin ingest-stock-folder`
(`ingest_stock_folder.go:383`), che però crea nuovi ID (vedi ticket 02).

## Impatto

- 90/90 clip non montabili dal `final_job`.
- Il preflight stock non intercetta il PTS: segnala solo l'extradata mancante
  (ticket 02). Il problema reste quindi silenzioso fino al montaggio.
- Un rerun del job non risolve: il cutter è deterministico e riprodurrà
  l'offset.

## Fix completo

### Passo 1 — Rendere il gate vincolante

In `step_extract_clips_publish.go`, subito dopo `certifyCut`:

```go
if len(facts.Deficiencies()) > 0 {
    // il clip non è montabile: prova la ricetta canonica una volta sola
    normPath := item.OutputPath + ".norm.mp4"
    facts, err = assemblyready.NormalizeVerified(
        ctx, runner.FFmpegPath(), runner.FFprobePath(),
        item.OutputPath, normPath)
    if err != nil {
        // fail closed: niente hash, niente upload, niente commit
        _ = os.Remove(normPath)
        if batchRepo != nil {
            _ = batchRepo.MarkArtifactFailed(ctx, artifactID,
                core.ArtifactStateFailedPermanent, "clip non assembly-ready: "+err.Error())
        }
        return publishScan{}, fmt.Errorf(
            "orchestrator: stock.extract_clips: clip %d non montabile: %w", clipIdx, err)
    }
    if err := os.Rename(normPath, item.OutputPath); err != nil {
        return publishScan{}, fmt.Errorf("replace normalized clip: %w", err)
    }
    // il file è cambiato: ricalcola hash, size e durata PRIMA di pubblicare
    hash, item.SizeBytes, err = rehashClip(item.OutputPath)
    if err != nil { return publishScan{}, err }
    item.DurationSec = 5
}
```

Punti obbligatori:

1. `NormalizeVerified` verifica l'output con un secondo probe e cancella il
   file se non è pronto: non si può caricare un "normalized" non pronto.
2. L'hash va ricalcolato **dopo** il rename, altrimenti il commit porta l'hash
   dei byte vecchi.
3. `item.SizeBytes` e la durata devono venire dal file normalizzato.
4. Su errore l'artefatto va marcato `FAILED_PERMANENT`: il job non deve
   dichiarare `SUCCEEDED` con clip inutilizzabili.

Se il runner non espone i path di ffmpeg/ffprobe, aggiungere il metodo
all'interfaccia del runner o passare i path da `RunInput` (sono già usati da
`ingest_stock_folder.go`).

### Passo 2 — Test di regressione

Aggiungere in `step_extract_clips_publish_test.go` (o file dedicato):

1. Fixture con primo PTS `0.021` (si genera con
   `ffmpeg -i in.mp4 -c copy -output_ts_offset 0.021 out.mp4`).
2. `certifier` reale (o fake che restituisce `Deficiencies` non vuote).
3. Asserzioni:
   - il file pubblicato ha PTS `0`;
   - l'hash committato corrisponde ai byte normalizzati;
   - `facts.AssemblyReady()==true` e i facts sono nel metadata dell'asset;
   - se la normalizzazione fallisce, `writer.calls == 0` e l'artefatto è
     `FAILED_PERMANENT`.

### Passo 3 — Preflight

Aggiungere al preflight stock il controllo `assembly_ready` (e `video_*`
presenti) come errore bloccante, così un clip rotto non arriva al montaggio.
Il controllo esiste già per l'extradata (`handler_preflight_stock.go`): va
esteso, non duplicato.

## Mitigazione operativa già eseguita

Per ogni clip:

```bash
# 1. normalizza in un file temporaneo (ricetta canonica)
/tmp/tmpnorm -input <clip.mp4> -output /tmp/stock_norm/<n>.mp4

# 2. sostituisci i byte sullo STESSO file Drive (l'ID non cambia)
scripts/with-velox-media-env ./bin/admin upload-drive-file \
  --input /tmp/stock_norm/<n>.mp4 \
  --folder-id 1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb \
  --target-file-id <drive_file_id> \
  --filename <clip_###__videoId.mp4> --json

# 3. reindex dell'asset planner: aggiorna hash, size, facts
scripts/with-velox-media-env ./bin/admin index-drive-clip \
  --asset-id planner:<...>:<idx>
```

Verifica:

```bash
curl -sS -G "$BASE/api/assets/operator/assets/planner:<...>:<idx>" \
  -H "X-Velox-Admin-Token: $TOKEN" | jq \
  '.assembly_ready, .metadata.video_first_packet_pts_time, .duration_ms'
# true, "0.000000", 5000
```

Nota: `upload-drive-file --target-file-id` valida che il file sia nella
cartella e abbia il filename richiesto; non crea duplicati.

## Rollback

- I byte originali restano nel CAS (`data/cas/sha256/<old_hash>...`) e nella
  workspace del job finché non viene pulita.
- Per ripristinare: `upload-drive-file --target-file-id` dal file originale,
  poi `index-drive-clip --asset-id`.
- In alternativa, rilanciare il job stock in una cartella nuova: il job è
  idempotente per fingerprint ma non sovrascrive una cartella esistente.

## Prevenzione

- Il gate deve essere "fail closed": nessun clip parte senza
  `AssemblyReady()`.
- Il commento del gate va allineato al codice (oggi promette una normalizzazione
  che non c'è).
- Test end-to-end su un clip reale con offset di 1 frame: è il caso che ha
  bucato la certificazione.

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`; verifica operativa già documentata per i 90 asset (`assembly_ready=true`, PTS zero, durata 5 s) e preflight stock senza errori. Per passare a `RISOLTO` secondo la regola dell'indice: (1) rendere pushabile `main` senza bypass del gate globale; (2) distribuire un build pulito contenente il certifier; (3) ripetere una probe/preflight su un campione stock e conservare ID job, asset e risposta. Non normalizzare nuovamente gli asset se hash e probe certificati sono già correnti. Vedi [RUN-20261211](RUN-20261211.md) per il blocco gate/deploy attuale.
