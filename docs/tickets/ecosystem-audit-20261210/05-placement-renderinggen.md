# 05 — Placement remux e residui RenderingGen

**Priorità:** P1
**Stato:** relay Drive già corretto; notifier e warm L2 committati localmente ma
non pubblicati; placement ancora da certificare prima della rimozione.

## Parte A — Drive stream relay (chiuso nel codice)

Il sorgente pubblicato esaminato dall'audit passava `deliveryrelay.Session` per
valore, quindi `session.NextOffset` aggiornato in `sendChunk` non arrivava al
chiamante e il chunk successivo ripartiva dall'offset vecchio.

Nel repository attivo:

```go
func (r *DriveStreamRelay) sendChunk(
    ctx context.Context,
    session *deliveryrelay.Session,
    chunk repository.ChunkRecord,
    chunkStart, total int64,
    final bool,
) error
```

Il chiamante passa `&session`; `SaveProgress` persiste l'offset prima
dell'aggiornamento in memoria. Commit: `59bbdd19`.

**Test decisivo da eseguire sul deploy:** upload di almeno tre chunk,
interruzione, recupero dell'offset persistito, completamento senza reinviare
l'intero MP4. Il test unitario non sostituisce questa prova.

## Parte B — Placement: un artifact, molti riferimenti

### Problema

PipelineGen mantiene `PlacementTag`, `ReuseFromSHA256`, `ReuseFromURI`: lo
stesso frammento viene remuxato in file diversi per poter essere referenziato in
più punti. Il Worker supporta già le placement ripetute (`6a39deac`).

### Procedura di rimozione

1. **Canary cross-repo, senza rimuovere codice.** Costruire un piano con 10
   placement dello stesso frammento e un solo artifact immutabile.
2. Verificare sul risultato:
   - durata totale;
   - ordine dei segmenti;
   - numero di frame;
   - SHA dei byte serviti;
   - nessun artifact duplicato con lo stesso contenuto.
3. Se il piano è accettato ma il video differisce, il contratto non è pronto:
   fermarsi e aprire un ticket sul Worker, non allentare il confronto.
4. Solo dopo il verde, eliminare in questo ordine:
   - `derivePlacement()`;
   - `remuxTaggedFragment()`;
   - `PlacementTag`, `ReuseFromSHA256`, `ReuseFromURI` quando non hanno più
     chiamanti legittimi.
5. Rieseguire il canary sul binario senza il workaround.

### Criterio di chiusura

- [ ] 10 placement dello stesso frammento, un solo artifact.
- [ ] Durata, ordine e frame identici al piano.
- [ ] Nessun remux artificiale nel log.
- [ ] Il codice rimosso non ha chiamanti residui (`rg` pulito).
- [ ] Master e Worker distribuiti accettano il contratto.

## Parte C — RenderingGen

### C1. Notifier: separare i destinatari, non duplicare l'implementazione

Problema: una FIFO condivisa può svegliare un Producer in attesa di stato
terminale invece di un worker disponibile.

Fix locale (`4c52768`): `Service` usa due notifier separati, `notify` per il
claim e `stateNotify` per lo stato; `Broadcast` per il batch multi-job; il
bounded re-poll resta come fallback.

Tabella destinatari:

| Evento | Destinatario |
| --- | --- |
| Nuovo job | Worker |
| Batch di nuovi job | Tutti i worker disponibili |
| Job terminale | Producer in attesa dello stato |
| Lease scaduta e job riaccodato | Worker |

Verifica: `go test ./queue/internal/service/`; poi un job con N submit
concorrenti e un Producer in `WaitState` — il Producer non deve consumare il
wake del claim.

### C2. Warm L2

Fix locali:

- `PutReaderFile` e `warmL2File` (`a0c414e`) riscaldano L2 dal file sorgente
  già verificato, senza una seconda lettura di rete;
- `ce607a6` scalda i sidecar di timing;
- il prescale publish è parallelo (`a0c414e`).

Restano i percorsi generici `PutReader`/`PutStaged`: vanno convertiti solo se
esiste un file sorgente verificato. Il trasferimento e il controllo
dell'identità devono restare atomici.

Misura: `l2_hit_ratio` prima/dopo su un job con ≥ 4 chunk; nessun file
`staging` orfano.

### C3. Decode validation

Obiettivo: **meno decodifiche**, non più decodifiche contemporanee.

- `317eea62` evita una doppia verifica finale.
- `4c52768` parallelizza la verifica dove serve.
- Prima di aggiungere un terzo ffmpeg, misurare quante finestre possono essere
  verificate con una sola apertura del file e senza saturare CPU/storage.
- Registrare: numero di processi ffmpeg, CPU, iowait, wall time.

### Criterio di chiusura RenderingGen

- [ ] Notifier separati nel binario distribuito.
- [ ] Producer in `WaitState` non consuma wake di claim.
- [ ] `l2_hit_ratio` in salita e nessuno staging orfano.
- [ ] Numero di decodifiche finali non aumentato.
- [ ] I commit locali sono pubblicati e i pin del superproject aggiornati.
