# 03 — Eliminare i container MP4 artificiali per una posizione ripetuta

**Priorità:** P0 (processi, byte, upload e cache sprecati)
**Stato:** APERTO — bloccato dalla certificazione Master + worker deployed
**Repository:** PipelineGen (Producer) + VeloxEditiingg (worker) + Master
**File chiave:**
- `internal/capabilities/scripts/finaljob/final_job_plan_prepare.go:129-151`
- `internal/platform/media/finaljob/placement.go:28`
- `internal/platform/media/finaljob/fragment_pipeline.go:262`
- `internal/platform/media/finaljob/fragment_io.go:90`
- `internal/platform/media/finaljob/segment_prepare.go:345,385`

## 1. Cosa succede oggi

Quando due segmenti del piano usano gli stessi fotogrammi (stessa sorgente,
stessa finestra, stesso frame count), il Producer:

1. prepara il primo frammento e lo pubblica come oggetto content-addressed;
2. incontra lo stesso SHA per la seconda posizione;
3. imposta `PlacementTag = segment.SegmentID` e `ReuseFromSHA256`;
4. esegue `derivePlacement`, che fa un **remux** del bitstream in un container
   distinto con il tag `chronon_placement`;
5. ricalcola SHA e size, pubblica un secondo oggetto, riempie la cache.

Il commento nel codice è esplicito: il remux esiste perché l'assemblatore
legava ogni placement al manifest del proprio asset e il piano rifiutava due
asset con la stessa identità canonica. Il risultato è: più file, più processi
FFmpeg, più hash, più upload, più spazio, più possibilità di fallimento, con
gli stessi identici fotogrammi.

## 2. Perché il workaround può essere rimosso (ma non ancora)

Il worker `VeloxEditiingg` **ha già** la modifica che consente a un frammento
content-addressed di essere usato in più posizioni:

```go
// validateCopyOnlyPlan, dopo la correzione del ticket 02
// Il manifest registra la placement usata alla certificazione; ogni segmento
// porta la propria. Richiedi che la placement del manifest sia una di quelle
// che referenziano l'asset, consentendo alle altre di condividerlo.
```

Il test `TestValidateCopyOnlyPlan_AllowsSamePreparedAssetAtMultiplePlacements`
(ticket 02) prova **10 posizioni** con lo stesso asset. Quindi il vincolo che
ha generato il remux non esiste più nel worker attuale.

Restano due incognite che impediscono la rimozione unilaterale:

1. **Master**: il servizio remoto che materializza gli asset può ancora
   rifiutare due segmenti con lo stesso `asset_id` o due asset con lo stesso
   SHA. Il repository del Master non è in questo workspace.
2. **Versioni deployed**: un worker più vecchio del fix rifiuterebbe il piano
   condiviso. Il Producer non può sapere quale versione risponderà.

## 3. Soluzione completa (cross-repo)

### Fase A — Certificare il contratto (worker + Master)

1. Nel worker, mantenere il test a 10 placement e aggiungere un test che
   verifichi il percorso **completo** `validateCopyOnlyPlan` +
   `validateBoundAssetPaths` con un solo binding per asset e 10 segmenti.
2. Nel Master, aggiungere un test di contratto che compili un piano con:
   - un asset `prepared_video_fragment`;
   - 10 segmenti che lo referenziano a `TimelineStartFrame` diversi;
   - un manifest con `TimelineStartFrame` uguale a una delle 10 posizioni.
   Il test deve passare la validazione e la materializzazione (o il dry-run
   equivalente).
3. Eseguire una run reale con un payload che ripete la stessa clip 10 volte
   (es. una clip di 5 s usata in 10 scene). Criterio: `SUCCEEDED`, un solo
   oggetto nel CAS per quei fotogrammi, 10 segmenti nel piano.

### Fase B — Producer: rimuovere il ramo di derivazione

Solo dopo A verde su Master e worker deployed.

In `final_job_plan_prepare.go`, il blocco `if _, exists := usedSHA[asset.SHA256]`
diventa:

```go
// Un frammento content-addressed può occupare più posizioni: il worker
// valida la placement del manifest contro l'insieme delle posizioni usate.
// Non derivare un container nuovo per una posizione ripetuta.
```

Punti da aggiornare insieme:

| Elemento | Modifica |
|---|---|
| `finalJobPreparedAssetID` | togliere `PlacementTag` dal materiale dell'id |
| `finalJobPreparedRef` | `timeline_start_frame` resta la placement di certificazione, non quella del segmento |
| `finalJobPreparedSegmentAsset` | accettare `timeline_start_frame` del manifest se è una delle posizioni del piano, non solo quella richiesta |
| `usedSHA` / `usedURI` | non più necessari per la derivazione; mantenerli solo come diagnostica |
| `derivePlacement` | eliminare se non ha altri chiamanti |
| `remuxTaggedFragment` | eliminare con `derivePlacement` |
| `PlacementTag` in `fragment_io.go` | rimuovere dalla chiave di cache |
| cache dei frammenti derivati | rimuovere le entry `derived` dal conteggio, o lasciarle a 0 |

Attenzione: `finalJobPreparedSegmentAsset` oggi rifiuta un ref il cui
`timeline_start_frame` non coincide con la richiesta. Va rilassato **solo**
per i frammenti condivisi, mantenendo il controllo per le sorgenti dirette.

### Fase C — Pulizia

- Rimuovere `PlacementTag` dal contratto `kernel/media/finaljob/contract.go`
  quando nessun payload lo usa.
- Rimuovere i test che costruiscono container taggati.
- Aggiornare `docs/operations/canonical-video-profile.md` e il ticket
  `2026-12-07-render-packet-copy-avcc-asset-condiviso.md` con la nuova regola.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| Piano con 10 posizioni dello stesso asset | accettato dal worker |
| Stesso piano sul Master | accettato e materializzato |
| Run reale con clip ripetuta 10 volte | `SUCCEEDED`, 1 oggetto CAS |
| Conteggio `derived` nel receipt | 0 |
| Processi FFmpeg per la run | nessun remux di placement |
| Due asset con lo stesso SHA ma finestre diverse | ancora rifiutati se il manifest non è esatto |

## 5. Comandi di verifica

```bash
# worker
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go
go test ./internal/taskrunner/executors/ -run 'TestValidateCopyOnlyPlan' -count=1 -v

# Producer
cd refactored
go test ./internal/capabilities/scripts/finaljob/ ./internal/platform/media/finaljob/ -count=1

# run reale (dopo il deploy)
scripts/submit-and-poll.sh ops/jobs/<payload-con-clip-ripetuta>.json <project> <key> 3600
```

## 6. Rischi e rollback

- **Rischio:** un worker vecchio rifiuta il piano condiviso. Mitigazione:
  introdurre il comportamento solo dopo che la versione minima del worker è
  certificata e registrata nel payload/contratto; in caso di dubbio, il
  Producer può mantenere la derivazione dietro una capability negoziata.
- **Rischio:** il Master lega la placement al manifest in modo più stretto del
  worker. Mitigazione: Fase A prima di toccare il Producer.
- **Rollback:** ripristinare il ramo `usedSHA` e `derivePlacement`; i byte
  derivati sono oggetti separati, quindi il rollback non richiede migrazioni.

## 7. Dipendenze

- Ticket 02 (fatto): prova worker.
- Accesso al repository/host del Master per il test di contratto.
- Deploy del worker aggiornato sull'host 57.
