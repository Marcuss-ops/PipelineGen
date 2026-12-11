# 01 — PTS iniziale ≠ 0 e VideoFacts assenti sui clip stock

**Data:** 2026-12-11
**Priorità:** P0 (blocca il packet-copy e brucia il render in pubblicazione)
**Area:** stock pipeline (`cut_batch` → `stock.extract_clips` → indicizzazione),
`internal/platform/media/assemblyready`
**Stato:** `CHIUSO-CODICE/TEST` in `ec003941c` + certificazione all'estrazione (2026-12-11); backfill e verifica live `BLOCCATI`
(ticket `consolidation-20261211/03` e `/07`).

## Aggiornamento 2026-12-11 — cosa è cambiato

- `MetaVideoFirstPacketPTSKnown` in `facts.go` distingue "PTS ignoto" da
  "PTS = 0". Il campo viene scritto solo se misurato.
- `FromMetadata` usa il marker: un metadata legacy senza marker non viene più
  interpretato come "PTS 0 valido".
- `facts_test.go` copre known/unknown/zero e il clip legacy: 5 test verdi.
- La certificazione post-cut (`video_processor_cut_certify.go`) misura il clip,
  ripara a `NormalizeVerified` e ricalcola SHA/size prima della pubblicazione.

Residuo: il backfill dei 6.965 asset richiede il DB media. Nessun UPDATE di
massa è stato eseguito. La procedura è in `consolidation-20261211/03`.

## 1. Sintomo

I clip stock prodotti dalla sessione avevano `start_pts = +0.021 s` e metadata
video incompleti. Il certificatore del Master li ha rifiutati con:

```text
SOURCE_CERTIFICATION_INCOMPATIBLE: ... timestamp_origin is not verified zero
(seconds=0.021 ticks=1890 verified=true)
```

Tre job della wave sono morti in `PUBLISHING_DOCUMENTS` per questa classe
(`run_5320fd03…`, `run_2176633a…`, `run_1af8bfa8…`). Il costo è l'intero
render, non il probe.

## 2. Evidenza verificata

- DB Producer: 3 job falliti con `SOURCE_CERTIFICATION_INCOMPATIBLE` e
  `timestamp_origin 0.021`.
- Catalogo: **6.965** righe `clip`/`video` senza `video_probe` (misura del
  2026-12-10, riportata anche in `ecosystem-audit-20261210/03-stock-lease.md`).
- `assemblyready.Probe` popola `FirstPacketPTSTime`/`FirstPacketPTSKnown` dal
  primo packet ffprobe (`internal/platform/media/assemblyready/probe.go`).
- `AssemblyProblems` rifiuta sia `known=false` sia un valore diverso da zero
  (`internal/platform/media/assemblyready/facts.go:235-239`).

## 3. Causa

1. `cut_batch` produce un timestamp iniziale non zero sul primo packet.
2. `stock.extract_clips` non rieseguiva `assemblyready.ProbeVideo` sui byte
   tagliati, quindi il clip entrava nel pool senza una certificazione.
3. L'indicizzazione usava la durata del container, non quella dello stream
   video (vedi ticket 04).
4. Il backfill dei 6.965 asset storici non è mai stato eseguito: il catalogo
   mescola righe certificate e righe pre-audit.

Nota di correttezza: `VideoFacts.Metadata()` scrive
`video_first_packet_pts_time` **sempre**, anche quando `FirstPacketPTSKnown`
è falso; `FromMetadata` considera "known" la sola presenza della chiave. Una
riga probe-failed può quindi sembrare certificata a zero. Va corretto prima
del backfill.

## 4. Procedura completa

### Passo 1 — Correggere la rappresentazione del fatto

File: `internal/platform/media/assemblyready/facts.go`.

- Aggiungere `MetaVideoFirstPacketPTSKnown = "video_first_packet_pts_known"`.
- In `Metadata()` scrivere la chiave PTS **solo** se `FirstPacketPTSKnown`;
  scrivere sempre il marker `video_probe`.
- In `FromMetadata()` impostare `FirstPacketPTSKnown` dalla nuova chiave, con
  fallback alla presenza della vecchia chiave solo per le righe già scritte
  dal 2026-12-11.
- Test: facts con `Known=false` → metadata senza PTS e `known=false`; facts
  con `Known=true, PTS=0` → metadata con `0.000000` e `known=true`.

### Passo 2 — Certificare all'estrazione, non dopo

File: `internal/capabilities/assets/providers/stock/stockpipeline/step_extract_clips.go`.

Dopo ogni cut e prima del commit:

```go
facts, err := assemblyready.ProbeVideo(ctx, ffprobePath, producedPath)
if err != nil {
    return fmt.Errorf("certify stock clip %s: %w", clipID, err)
}
if !facts.FirstPacketPTSKnown || facts.FirstPacketPTSTime != 0 {
    if err := assemblyready.NormalizeVerified(ctx, ffmpegPath, ffprobePath, producedPath, tempPath); err != nil {
        return fmt.Errorf("normalize stock clip %s: %w", clipID, err)
    }
    facts, err = assemblyready.ProbeVideo(ctx, ffprobePath, producedPath)
    if err != nil || !facts.FirstPacketPTSKnown || facts.FirstPacketPTSTime != 0 {
        return fmt.Errorf("stock clip %s is not packet-copy compatible after normalize", clipID)
    }
}
```

Regole:

- il clip non viene pubblicato se il probe fallisce;
- `NormalizeVerified` è l'unico percorso di riparazione, non un `-ss` manuale;
- la stessa funzione che produce i byte scrive i fatti nella stessa
  transazione (`video_probe`, `video_first_packet_pts_*`,
  `video_stream_duration_ms`).

### Passo 3 — Backfill selettivo dei 6.965 asset

Non ricodificare in massa. Il probe certifica i byte esistenti.

```sql
-- elenco di lavoro, mai un UPDATE manuale
SELECT id, drive_file_id, name
FROM media_assets
WHERE COALESCE(lifecycle_state,'') <> 'DELETED'
  AND COALESCE(metadata_json,'') NOT LIKE '%"video_probe"%'
  AND media_type IN ('clip','video')
ORDER BY created_at
LIMIT 200;
```

Per ogni blocco da 200:

```bash
cd refactored
go run ./cmd/admin index-drive-clip --asset-id <id>
```

`--asset-id` riusa il Drive ID e il manifest della riga esistente; non
riscrivere il metadata a mano. Per un asset senza Drive ID serve il percorso
`rehydrate-clip` o un nuovo ingest.

Se il file è su Drive e serve un giro completo:

```bash
go run ./cmd/admin ingest-stock-folder --folder-id <folder> --dry-run
go run ./cmd/admin ingest-stock-folder --folder-id <folder>
```

Misurare prima/dopo:

```sql
SELECT COUNT(*) FROM media_assets
WHERE COALESCE(lifecycle_state,'') <> 'DELETED'
  AND metadata_json LIKE '%"video_probe"%'
  AND media_type IN ('clip','video');
```

### Passo 4 — Policy per i legacy

- **Nuovo ingest:** `FirstPacketPTSKnown=true` e PTS 0 obbligatori.
- **Righe storiche:** `assembly_ready_known=false` finché non misurate; non
  impostare zero per default.
- **Preflight:** un asset `known=false` non deve diventare `false` senza
  motivo: esporre `assembly_ready_known=false` e il motivo
  `timestamp iniziale video non misurato`.
- **Render:** un asset legacy non certificato può essere usato solo con una
  decisione esplicita dell'operatore; il default resta fail-closed.

### Passo 5 — Ripubblicare i clip già corrotti

I 3 job falliti citano asset con PTS 0.021. Per ciascuno:

1. Risalire al Drive file ID e allo SHA dal messaggio del Master.
2. Estrarre di nuovo la sezione dalla sorgente con il fix del Passo 2.
3. Pubblicare il nuovo SHA; **non** sovrascrivere in place lo stesso Drive ID
   senza una nuova riga canonica.
4. Marcare la riga vecchia `superseded_drive_file_id` con
   `admin reconcile-drive-identities --apply`.
5. Aggiornare il payload con il nuovo asset ID/SHA e rifare il preflight.

## 5. Verifica

```bash
cd refactored
go test ./internal/platform/media/assemblyready/ -count=1
go test ./internal/capabilities/assets/providers/stock/stockpipeline/... -count=1
```

Sul catalogo:

```sql
SELECT id, metadata_json->>'video_first_packet_pts_time' AS pts,
       metadata_json->>'video_stream_duration_ms' AS stream_ms,
       metadata_json->>'container_duration_ms' AS container_ms
FROM media_assets
WHERE id = '<asset>';
-- atteso: pts 0.000000, stream_ms coerente con i frame, container_ms separato
```

Job di controllo: un payload con 3 clip certificate deve arrivare a
`SUCCEEDED` senza `SOURCE_CERTIFICATION_INCOMPATIBLE`.

## 6. Criteri di accettazione

- [ ] `AssemblyProblems` non può essere ingannato da una chiave PTS scritta
      senza `known=true`.
- [ ] Ogni clip nuovo passa `ProbeVideo` prima del commit.
- [ ] Il backfill misura i 6.965 asset (o il sottoinsieme approvato) e il
      conteggio `video_probe` cresce dello stesso numero.
- [ ] Un pool backfillato passa preflight e packet-copy.
- [ ] Zero `timestamp_origin` nei job della wave di verifica.
- [ ] La prova live è incollata nel ticket.

## 7. Rollback e rischi

- Il backfill è read-only finché non si esegue `index-drive-clip`; ogni riga
  può essere ripristinata dal backup del catalogo.
- Non usare `NormalizeVerified` su asset referenziati da artifact immutabili:
  creare una nuova identità e mantenere la vecchia come provenienza.
- Il probe è CPU-bound: eseguirlo a blocchi fuori dalle finestre di render
  longform (vedi ticket 09).
