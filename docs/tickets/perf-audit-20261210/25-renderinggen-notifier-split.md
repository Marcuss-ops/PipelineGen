# 25 — B8: Notifier condiviso e `SubmitBatch` che sveglia un solo worker

**Stato:** fatto; richiede deploy della queue RenderingGen.

## Sintomo

1. Un nuovo `Submit` poteva svegliare un producer in `WaitState` invece di un
   worker idle; il worker dormiva fino a 10 s.
2. `complete()` non svegliava mai `WaitState`: fino a 2 s di attesa per job
   anche quando lo stato terminal era già nel database.
3. `SubmitBatchIdempotent` chiamava `Notify()` (un solo waiter) anche con N
   chunk in coda: N-1 worker restavano parcheggiati fino al re-poll.

## Causa

`RenderingGen/queue/internal/service/notify.go` descrive un **unico** Notifier
per due popolazioni con esigenze opposte (claim waiters e producer in attesa
di stato). `Notify` sveglia esattamente un waiter FIFO, quindi il segnale
poteva essere consumato dalla popolazione sbagliata. `SubmitBatch` usava
`Notify` invece di `Broadcast`.

## Fix applicato

- `Service.stateNotify *Notifier`, inizializzato in `New`.
- `WaitState` usa `stateNotify` per `Done`/`Forget`/ri-park.
- Le transizioni che possono cambiare lo stato (`Complete`, `Rendered`,
  `Fail`, `FailPermanently`, `Cancel`) notificano **anche** `stateNotify`.
  `Rendered` non è terminale ma il producer deve rileggere: costa un wake.
- `wakeClaimWaiters(n)`: `Broadcast()` se `n > 1`, altrimenti `Notify()`.
  Usato in entrambi i rami di `SubmitBatchIdempotent`.
- Test `wait_forget_test.go` aggiornati a `svc.stateNotify` (il waiter ora è
  parcheggiato lì; l'invariante “nessun waiter orfano” è la stessa).

## Verifica

```bash
cd RenderingGen/queue && go test ./internal/service/ -race
```

Aggiungere due test:
- `Submit` con un producer parkato in `WaitState` **non** deve consumare il suo
  wake (il worker claim si sveglia al suo posto).
- `SubmitBatch` con 3 job e 3 claim waiter deve portare a 3 claim entro il
  floor di re-poll, non a 1.

## Deploy

Queue RenderingGen: rebuild + restart. I producer HTTP vedranno il terminale
senza attendere il ceiling da 2 s; i worker con N job ricevono N wake.

## Rollback

Rimettere `WaitState` su `s.notify` e `Notify()` in `SubmitBatch`. Il fix è
isolato al package `service`.
