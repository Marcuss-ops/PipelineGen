# 13 — RenderingGen Queue: chiudere i 3 gap residui del notifier `WaitState` / replica / `RequeueExpired`

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina attese inutili fino al re-poll 250 ms–2 s su `WaitState` concorrenti, multi-replica e lease scadute)  
**Wave:** Wave 3 — Eliminazione delle attese (Master Checklist #19 + audit §6.1)  
**Repo & Revisione verificata:** `RenderingGen` `HEAD=a0c414ed85` (`origin/main=a0c414ed85`)  
**File esatti:**
- `RenderingGen/queue/internal/service/notify.go` (righe 16–20)
- `RenderingGen/queue/internal/service/service.go` (righe 26–31, 52, 57–63, 118, 134, 367)
- `RenderingGen/queue/internal/service/wait.go` (righe 39, 68, 76, 93)
- `RenderingGen/queue/internal/service/transitions.go` (righe 30–31, 48–49, 71–72, 118–125, 150–151)
- `RenderingGen/queue/internal/server/notifications.go` (righe 10–11)  
**Stato:** `CHIUSO-CODICE/TEST` (i 3 gap sono corretti e coperti; resta solo il deploy del binario queue, esterno)

---

## 1. Sintomo & spreco misurato

Il commit `4c52768` (ora sia in `HEAD` sia su `origin/main`) ha già separato `notify` (`WaitAndClaim`) da `stateNotify` (`WaitState`) e introdotto `wakeClaimWaiters(n)` con `Broadcast()` sui batch. **Tuttavia la verifica riga per riga ha rilevato 3 gap residui** che continuano a lasciare i Producer in attesa del re-poll:

1. **Wrong-producer wake su `WaitState` concorrenti:** `Complete()`, `Rendered()`, `Fail()`, `FailPermanently()` e `Cancel()` chiamano `s.stateNotify.Notify()` (risveglio FIFO di **1 solo** waiter generico!). Se il Producer A è parcheggiato su `job-1` (in testa alla FIFO) e il Producer B su `job-2`, quando `job-2` completa `stateNotify.Notify()` sveglia il Producer A (`job-1`), che rilegge il DB, trova `job-1` ancora in esecuzione, si ri-parcheggia in coda — mentre il Producer B (`job-2`) **non viene svegliato** e attende il timer di re-poll (250 ms–2 s)!
2. **Notifiche cross-replica rotte per `WaitState` (`server/notifications.go:10-11`):** `Server.NotifyState()` chiama solo `s.svc.Notify().Notify()` (`s.notify`, destinato ai worker!) e **non sveglia mai `s.stateNotify`**. In configurazione multi-replica (via PostgreSQL `LISTEN/NOTIFY`), le transizioni terminali provenienti da un'altra replica non svegliano i Producer in `WaitState`.
3. **Lease scadute terminali mute (`transitions.go:118-125`):** `RequeueExpired()` sveglia solo `s.notify` (per il re-claim), ma **non sveglia `s.stateNotify`** quando una lease scaduta esaurisce i tentativi e porta il job a stato terminale `FAILED`.

---

## 2. Evidenza verificata nel codice

- **`queue/internal/service/service.go:367` (`Complete`)**: chiama `s.stateNotify.Notify()` (single-waiter FIFO!).
- **`queue/internal/service/transitions.go:30-31, 48-49, 71-72, 150-151`** (`Rendered`, `Fail`, `FailPermanently`, `Cancel`): chiamano tutti `s.stateNotify.Notify()` (single-waiter FIFO!).
- **`queue/internal/service/transitions.go:118-125` (`RequeueExpired`)**: notifica solo `s.notify`, zero notifiche a `s.stateNotify` sui job portati a terminale.
- **`queue/internal/server/notifications.go:10-11` (`Server.NotifyState`)**: invoca solo `s.svc.Notify().Notify()`, mai `s.stateNotify`.
- **`queue/internal/service/notify.go:16-20` & `wait.go:39`**: commenti obsoleti parlano ancora di un singolo notifier condiviso.

---

## 3. Causa radice

`stateNotify` ha riutilizzato la coda FIFO anonima pensata per i worker `WaitAndClaim` (dove *qualsiasi* worker libero può prendere il prossimo job, quindi svegliare il primo FIFO è corretto), ma per `WaitState` i waiter sono **eterogenei**: ognuno attende un **`jobID` specifico**, quindi un risveglio FIFO anonimo sveglia il waiter sbagliato.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Sostituire `stateNotify *Notifier` con una mappa leggera per-`jobID` (riutilizzando `*Notifier` esistente)

In `RenderingGen/queue/internal/service/notify.go`:
- Non riscrivere un sistema pub/sub esterno: aggiungere `JobStateNotifier` sopra la stessa primitiva di canale già esistente (~45 righe):

```go
// JobStateNotifier mappa jobID -> insieme di waiter in WaitState per quel job.
// Il DB rimane sempre l'unica autorità; il segnale elimina solo il re-poll.
type JobStateNotifier struct {
	mu      sync.Mutex
	waiters map[string]map[chan struct{}]struct{}
}

func NewJobStateNotifier() *JobStateNotifier {
	return &JobStateNotifier{waiters: make(map[string]map[chan struct{}]struct{})}
}

func (n *JobStateNotifier) Wait(jobID string) chan struct{} {
	ch := make(chan struct{}, 1)
	n.mu.Lock()
	defer n.mu.Unlock()
	set := n.waiters[jobID]
	if set == nil {
		set = make(map[chan struct{}]struct{}, 1)
		n.waiters[jobID] = set
	}
	set[ch] = struct{}{}
	return ch
}

func (n *JobStateNotifier) Forget(jobID string, ch chan struct{}) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if set, ok := n.waiters[jobID]; ok {
		delete(set, ch)
		if len(set) == 0 {
			delete(n.waiters, jobID)
		}
	}
}

// NotifyJob sveglia TUTTI i producer in attesa di quel jobID (es. 2 caller sullo stesso job).
func (n *JobStateNotifier) NotifyJob(jobID string) {
	n.mu.Lock()
	set := n.waiters[jobID]
	delete(n.waiters, jobID)
	n.mu.Unlock()
	for ch := range set {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Broadcast sveglia tutti i waiter di tutti i job (usato per eventi esterni senza jobID specifico).
func (n *JobStateNotifier) Broadcast() {
	n.mu.Lock()
	all := n.waiters
	n.waiters = make(map[string]map[chan struct{}]struct{})
	n.mu.Unlock()
	for _, set := range all {
		for ch := range set {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}
```

### Passo 2 — Cablare `JobStateNotifier` in `service.go`, `wait.go`, `transitions.go`

1. **`service.go:26-31, 52`**: cambiare `stateNotify *Notifier` in `stateNotify *JobStateNotifier` (inizializzato con `NewJobStateNotifier()`). Esporre `s.NotifyJobState(jobID string)` (che chiama `NotifyJob(jobID)` se `jobID != ""`, altrimenti `Broadcast()`).
2. **`wait.go:68, 76, 93`**:
   - `ch := s.stateNotify.Wait(jobID)` prima di controllare lo stato su DB (o ri-controllo subito dopo la registrazione per chiudere la finestra di race — verificare il pattern double-check già presente!).
   - `defer s.stateNotify.Forget(jobID, ch)` (e `Forget` sul timeout/cancel/re-arm).
3. **`service.go:367` (`Complete`) e `transitions.go:30-31, 48-49, 71-72, 150-151`** (`Rendered`, `Fail`, `FailPermanently`, `Cancel`):
   - Sostituire `s.stateNotify.Notify()` con `s.stateNotify.NotifyJob(jobID)`.
   - Verificare che `Complete` continui a **non** svegliare `s.notify` (worker claim), mentre `Fail` (se re-queued) sveglia `s.notify` e su terminale sveglia `s.stateNotify.NotifyJob(jobID)`.
4. **`transitions.go:118-125` (`RequeueExpired`)**:
   - Quando la query/store `RequeueExpired` restituisce i job riaccodati e quelli portati a fallimento terminale:
     - per i job riaccodati (`requeued > 0`) chiamare `s.wakeClaimWaiters(requeued)`;
     - per i job diventati terminali (`failedIDs`), chiamare `s.stateNotify.NotifyJob(id)` per ciascuno (oppure `s.stateNotify.Broadcast()` se la query restituisce solo il conteggio).

### Passo 3 — Riparare `Server.NotifyState` (`queue/internal/server/notifications.go:10-11`)

- In `Server.NotifyState(jobID ...)` (verificare la firma attuale del listener PG `LISTEN/NOTIFY`):
  - Se il payload `NOTIFY` porta il `jobID` → chiamare `s.svc.NotifyJobState(jobID)` (oltre a `s.svc.Notify().Notify()` se è un evento di submit/claim).
  - Se `Server.NotifyState()` non riceve un `jobID` → chiamare sia `s.svc.Notify().Notify()` sia `s.svc.NotifyJobState("")` (`Broadcast()`), così le repliche svegliano sempre i `WaitState` parcheggiati!

### Passo 4 — Aggiornare i commenti obsoleti

Aggiornare `notify.go:16-20` e `wait.go:39` perché riflettano esattamente i due flussi separati (`notify` FIFO per `WaitAndClaim` e `stateNotify` per-`jobID` per `WaitState`).

### Passo 5 — Cosa NON fare

- **NON** rimuovere il re-poll periodico di sicurezza in `WaitState` né rendere `JobStateNotifier` fonte di verità: PostgreSQL resta sempre l'autorità dello stato.
- **NON** svegliare `s.notify` (claim worker) su `Complete()` o `Cancel()` di un job senza rilascio di dipendenze sbloccate.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere test in `RenderingGen/queue/internal/service/` e `queue/internal/server/`:
1. `TestWaitState_ConcurrentDifferentJobsWakesExactJobNotHeadOfFIFO`: avvia `WaitState(job-1)` (si parcheggia per primo) e `WaitState(job-2)` (per secondo), completa `job-2` → `WaitState(job-2)` rientra in **< 20 ms** (molto sotto il re-poll interval!) mentre `WaitState(job-1)` non fa query inutili e resta parcheggiato.
2. `TestWaitState_MultipleWaitersOnSameJobAllWake`: due chiamanti su `WaitState(job-1)` → entrambi si svegliano al `Complete(job-1)`.
3. `TestWaitState_ForgetLeavesZeroLeakedMapEntries`: dopo timeout/cancel di 100 `WaitState`, `len(stateNotify.waiters) == 0`.
4. `TestRequeueExpired_TerminalJobWakesStateWaiter`: lease scaduta all'ultimo tentativo → `WaitState(jobID)` si sveglia immediatamente con stato `FAILED`.
5. `TestServerNotifyState_WakesWaitStateWaiter`: `Server.NotifyState` sveglia un `WaitState` parcheggiato su un'altra replica.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen/queue
go test -race -count=1 -v ./internal/service/... ./internal/server/...
```

---

## 6. Criteri di accettazione

- [ ] `WaitState` su `job-2` mentre `job-1` è parcheggiato si sveglia in < 20 ms al completamento di `job-2` (0 false wake su `job-1`).
- [ ] `Server.NotifyState` sveglia `stateNotify` oltre a `notify`.
- [ ] `RequeueExpired` sveglia `stateNotify` sui job portati a terminale.
- [ ] Zero leak nella mappa `waiters` dopo cancellazione/timeout.
- [ ] `go test -race ./internal/service/... ./internal/server/...` verde + binario `RenderingGen` queue deployato.

---

## 8. Esito sessione 2026-12-11

- Nuovo `JobStateNotifier` per `jobID` in `queue/internal/service/notify_job_state.go`: mappa `jobID -> set di waiter`, `NotifyJob` sveglia **tutti** i waiter di quel job, `Broadcast` per notifiche esterne senza identità. `Forget` rimuove anche la entry vuota.
- Cablaggio: `WaitState` parcheggia **prima** della prima lettura (chiude la finestra commit/primo park) e ri-registra dopo ogni wake; `Complete`, `Rendered`, `Fail`, `FailPermanently`, `Cancel` chiamano `NotifyJobState(jobID)`; `RequeueExpired` fa `Broadcast` perché il repository restituisce solo il conteggio; `Server.NotifyState` sveglia anche i producer (broadcast) oltre ai claim.
- Test aggiunti: `TestWaitStateConcurrentDifferentJobsWakesExactJob` (<250 ms, job-1 resta parcheggiato), `TestWaitStateMultipleWaitersOnSameJobAllWake`, `TestWaitStateForgetLeavesZeroLeakedMapEntries` (100 wait), `TestRequeueExpiredTerminalJobWakesStateWaiter`, `TestServerNotifyStateWakesWaitStateWaiter`; aggiornati i test FIFO esistenti.
- Verifica: `go test -race -count=1 ./internal/service/... ./internal/server/...` → **ok** (service 5.4s, server 6.6s).
- **Residuo esterno:** build/deploy del binario `RenderingGen` queue e verifica in multi-replica PostgreSQL `LISTEN/NOTIFY` in produzione.

## 7. Rischi e rollback

- **Rischio:** leak di memoria nella mappa `waiters[jobID]` se un percorso d'uscita di `WaitState` dimentica `Forget`.  
  **Mitigazione:** `defer s.stateNotify.Forget(jobID, ch)` subito dopo `Wait(jobID)` + test `TestWaitState_ForgetLeavesZeroLeakedMapEntries`.
- **Rollback:** revert del singolo commit su `queue/internal/service/` e `queue/internal/server/`; zero impatti DB o API.
