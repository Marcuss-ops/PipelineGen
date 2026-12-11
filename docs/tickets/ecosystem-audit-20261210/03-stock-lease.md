# 03 — Stock certificato all'ingest e autorità della lease

**Priorità:** P0
**Stato:** certificazione VideoFacts/PTS committata in `d177b02c1` (2026-12-11,
locale: `main` è 19 commit avanti a `origin/main`); lease già dotata di primitiva
e test, manca la prova live oltre il TTL. Il backfill delle 6.965 righe storiche
resta da eseguire.

## Parte A — Il primo PTS non può essere riparato a ogni produzione

### Sintomo

Clip stock con `start_pts = 0.021s` e metadata video mancanti. Il packet-copy
del final job richiede un'origine temporale verificata; una clip non
certificata fallisce tardi, dopo il render.

### Regola

La certificazione non è un comando manuale da eseguire dopo aver prodotto 255
clip. È parte del commit dell'asset:

```text
download sezione richiesta
        ↓
cut + normalizzazione
        ↓
probe e certificazione dei byte prodotti
        ↓
commit immutabile PostgreSQL
        ↓
pubblicazione Drive e indicizzazione
```

Se l'encoder conosce già un fatto affidabile, lo trasferisce tramite receipt.
I fatti non dimostrati dal receipt vengono misurati una volta con il prober
canonico.

### Stato nel repository

Il commit `d177b02c1` porta in `main` il lavoro che era nel working tree.
`internal/platform/media/assemblyready/facts.go` e `probe.go` contengono:

- `MetaVideoFirstPacketPTS = "video_first_packet_pts_time"`;
- `Facts.FirstPacketPTSTime` e `FirstPacketPTSKnown`;
- `Probe` che imposta il fatto dal primo packet del report ffprobe;
- `AssemblyProblems` che rifiuta sia `known=false` sia un valore diverso da 0;
- `MetaVideoProbe = "video_probe"` come marcatore di "misurato davvero": una
  riga precedente all'audit è `UNKNOWN`, non zero per default;
- `StreamDuration` misurata sullo stream video (non sul container) e scritta
  come `video_stream_duration_ms`; `index-drive-clip` registra anche
  `container_duration_ms` e `video_duration_mismatch` (`d177b02c1`).

`cmd/admin/internal/drive/ingest_stock_folder.go` (working tree) usa lo stesso
percorso `index-drive-clip`, quindi la riga di catalogo e il pool preflight
leggono un solo produttore di fatti.

Il commit è locale e non ancora pushato: va pushato e distribuito prima della
prova live.

### Rollout compatibile con il catalogo storico

1. **Nuove clip:** contratto rigoroso. `FirstPacketPTSKnown` deve essere vero e
   il valore 0 prima del commit.
2. **Clip esistenti:** stato `unknown` finché non misurate. Non impostare zero
   per default.
3. **Backfill selettivo:** solo asset usati o mancanti. Elenco:

   ```sql
   SELECT id, drive_file_id, name
   FROM media_assets
   WHERE COALESCE(lifecycle_state,'') <> 'DELETED'
     AND COALESCE(metadata_json,'') NOT LIKE '%"video_probe"%'
     AND media_type IN ('clip','video')
   ORDER BY created_at
   LIMIT 200;
   ```

   Misura live del 2026-12-10: **6.965** righe `clip`/`video` senza
   `video_probe`. È la dimensione del backfill selettivo, non un numero di
   ricodifiche: il probe certifica i byte esistenti.

4. **Re-index della singola riga** con il percorso canonico:

   ```bash
   cd refactored
   go run ./cmd/admin index-drive-clip --help
   # usare gli stessi flag del percorso di ingest; non riscrivere metadata a mano
   ```

   Il comando riscarica i byte serviti, rifà l'audit e scrive il fatto. Per una
   libreria intera:

   ```bash
   go run ./cmd/admin ingest-stock-folder --folder-id <Drive folder> --dry-run
   go run ./cmd/admin ingest-stock-folder --folder-id <Drive folder>
   ```

5. **Nessuna ricodifica in massa** se i byte sono già conformi: il probe
   certifica, non trasforma.
6. **Verifica** che il preflight stock non elenchi la clip in
   `NotAssemblyReady` con "timestamp iniziale video non misurato".

### Criterio di chiusura

- [ ] Una clip nuova senza `video_first_packet_pts_time` non entra nel catalogo.
- [ ] `AssemblyProblems` rifiuta `known=false` e `!= 0`.
- [ ] Il backfill misura solo gli asset selezionati e non ricodifica.
- [ ] Un pool con clip backfillate passa il preflight e il packet-copy.
- [ ] Il commit dei file `assemblyready` è nel binario distribuito.

Stato al 2026-12-11: il codice che introduce i fatti è committato; restano
backfill, distribuzione e prova live.

## Parte B — Lease: rinnova solo chi la possiede

### Cosa esiste già

- `DataServer/internal/store/sqlite_task_lease_renew.go`: `RenewLease(ctx,
  taskID, workerID, leaseID, expiry, revision)`.
- `DataServer/internal/taskgraph/lifecycle.go`: validazione dell'identità
  (`task`, `worker`, `lease`) e expiry non vuota.
- `DataServer/internal/grpcserver/handler_renewal.go`: il messaggio gRPC chiama
  `RenewLease` con la revisione ricevuta.
- `internal/store/sqlite_task_renew_test.go`: happy path, revisione stale,
  lease ID sbagliata, identità vuota.

La primitiva non va reinventata e non va aggiunto un endpoint `/touch`.

### Autorità per fase

| Fase | Chi possiede la scadenza |
| --- | --- |
| `PREPARED`, attesa del Producer | Master / protocollo di preparazione |
| Task assegnato | Master e worker titolare della lease |
| Rendering | Worker con lease e revisione valide |
| Upload in corso | Worker o delivery proprietario |
| Job terminale | Nessuno: nessun rinnovo |

Il Producer **non** rinnova una lease di proprietà del worker per tenere vivo un
job. Se il `PREPARE` assegna troppo presto una lease di esecuzione mentre il
Producer genera ancora overlay, si separa la prenotazione dalla lease di
esecuzione; non si estende il TTL a tutta la preparazione.

### Test d'integrazione obbligatorio

1. Creare un task, `PREPARE`, attendere oltre il TTL con un clock controllato.
2. `FINALIZE` con lo stesso job ID: deve completare usando la lease rinnovata
   dal proprietario autorizzato.
3. Ripetere perdendo la connessione dopo il rinnovo: una lease obsoleta non
   deve poter consegnare un secondo artifact.
4. Tentare il rinnovo con `worker_id` o `lease_id` diversi: `ErrTransitionConflict`,
   nessuna riga mutata.
5. Verificare che un job terminale non rinnovi e che la scadenza non venga
   estesa da un chiamante non proprietario.

### Criterio di chiusura

- [ ] Il test con clock controllato è verde.
- [ ] Il log del rinnovo riporta `task_id`, `worker_id`, `lease_id`, `revision`.
- [ ] Un job terminale non produce rinnovi.
- [ ] Il deploy Master/Worker è fatto e il comportamento è osservato live.
