# 07 — Deadlock Postgres al bootstrap di più `admin` concorrenti

## Sintomo

Durante il repair dei 90 clip, lanciando 4 processi `admin` in parallelo
(normalize → upload → reindex), uno su quattro falliva all'avvio:

```
Error running command upload-drive-file: initialize composition:
failed to build composition root: compose media postgres:
media PostgreSQL: ensure clip_folders schema:
ERROR: deadlock detected (SQLSTATE 40P01)
```

Clip coinvolto: `planner:3334323432623362:3` (indice 75). Il retry singolo è
andato a buon fine.

## Causa radice

Ogni invocazione di `admin` esegue il composition root, che a sua volta
esegue `ensure clip_folders schema` (DDL idempotente ma non serializzato).
Quattro processi che partono insieme eseguono la stessa DDL sulle stesse
tabelle: Postgres rileva un deadlock tra le lock e abortisce una transazione.

Non c'è un advisory lock di bootstrap né un retry automatico su `40P01`; il
comando muore e l'operatore deve riprovare.

## Impatto

- Un repair parallelo può perdere 1/N item senza una ragione di contenuto.
- In automazione, un singolo deadlock fa fallire l'intero comando (exit != 0).
- Non è un problema del clip né del catalogo: è solo contesa di bootstrap.

## Fix completo

### Passo 1 — Serializzare il bootstrap

All'inizio di `ensure clip_folders schema` (e di ogni ensure/migrazione
equivalente), prendere un advisory lock a livello di database:

```sql
SELECT pg_advisory_lock(hashtext('pipelinegen:media:bootstrap'));
-- ensure/migrate
SELECT pg_advisory_unlock(hashtext('pipelinegen:media:bootstrap'));
```

Il lock va preso in una connessione dedicata e rilasciato in `defer`, anche in
caso di errore.

### Passo 2 — Retry mirato

Nel wrapper che esegue l'ensure:

```go
for attempt := 0; attempt < 5; attempt++ {
    err := ensure(ctx)
    if err == nil { return nil }
    var pgErr *pgconn.PgError
    if errors.As(err, &pgErr) && pgErr.Code == "40P01" {
        time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
        continue
    }
    return err
}
```

Retry solo su `40P01`/`40001`, con jitter; mai su errori di schema reali.

### Passo 3 — Evitare il DDL quando il server è attivo

Aggiungere ad `admin` un flag `--no-migrate` (default: migra) e usarlo nei
comandi di repair quando il server gira già e ha applicato lo schema. Lo script
di repair può passare `--no-migrate` e ridurre la contesa.

### Passo 4 — Test

Test di integrazione: lanciare N=4 comandi `admin` che toccano lo schema in
parallelo su un Postgres di test; asserire 0 deadlock e 4 exit 0.

## Mitigazione operativa

- Eseguire i repair `admin` in sequenza (P=1), oppure
- in parallelo con retry: se il log contiene `deadlock detected`, rilanciare
  lo stesso item; è idempotente (normalize/upload target/reindex).
- Non aumentare P oltre 2 finché il bootstrap non è serializzato.

## Verifica

```bash
grep -c 'deadlock detected' /tmp/up_*.log
# 0 dopo il fix, con 4 admin concorrenti
```

## Prevenzione

- Un solo bootstrap per database, non uno per processo.
- I repair massivi devono avere un retry per-item e un report dei falliti,
  invece di dipendere dalla fortuna del lock.

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`; advisory lock e retry limitato a `40P01/40001` sono implementati. Per chiuderlo del tutto: (1) fornire `TEST_POSTGRES_DSN` solo a un database disposable `_test`; (2) lanciare il test con quattro connessioni concorrenti e verificare una sola migrazione/schema ensure senza deadlock; (3) dopo il deploy pulito, ripetere un drill limitato di quattro bootstrap admin e archiviare log/tempi; (4) controllare che errori permanenti non siano ritentati. Se il DSN non è disponibile, il codice resta chiuso ma il criterio d'integrazione è `BLOCCATO-ENV`, non simulato.
