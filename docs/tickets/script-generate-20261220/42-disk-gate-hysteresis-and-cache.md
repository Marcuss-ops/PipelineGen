# SG-42 · Gate disco (`stop_threshold` / `stop_hysteresis`), reset in memoria al restart e cache Go

**Stato:** Aperto  
**Priorità:** P1  
**Area:** `internal/platform/diskbudget/gate.go`, `internal/app/wiring/wire_script_usecases.go`, `internal/capabilities/scripts/jobs/generation_handler.go`  
**Correlati:** SG-13 (coda), RJ-02 (staging root lifecycle)

## Problema ed evidenza verificata

Nel job `job_1797783008981661092_29247790` (righe 40460–40923 della sessione):

1. Il worker ha differito il job in `RETRY_WAIT` (`current_stage=job_deferred`) per soglia disco:
   ```text
   disk admission denied on ./data: stop_threshold (used=90.6% free=32148647936B effective=32148647936B estimate=1073741824B inodes_free=19731634) (retry after 30s)
   ```
2. Dopo aver liberato **5,9 GB** di cache Go (`go clean -cache`), il disco è sceso a **88,7%** (38,4 GB liberi), ma il job è rimasto bloccato in isteresi:
   ```text
   disk admission denied on ./data: stop_hysteresis (used=88.7% free=38430183424B effective=38430183424B estimate=1073741824B inodes_free=19802295) (retry after 30s)
   ```
   perché `DefaultStopPercent = 90.0` (in `internal/platform/diskbudget/gate.go:23`) con fascia di isteresi fino all'85%.
3. Conseguenze operative dannose:
   - Eliminare la cache Go ha rallentato *tutte* le suite di test e build successive della sessione (righe 44490–44492).
   - Poiché il latch di isteresi (`latched`) è **in memoria**, riavviare il worker lo ha azzerato facendo ripartire il job all'88,7% senza aver davvero risolto la pressione disco.

## Causa radice

1. `diskbudget.Gate` usa solo una percentuale globale (`StopPercent = 90.0` − `HysteresisPercent = 5.0`), anche quando ci sono >38 GB liberi effettivi e l'operazione stima 1 GB.
2. Lo stato `latched` è effimero (solo RAM del processo): un restart di `pipelinegen.service` resetta silenziosamente la protezione creando comportamento incoerente tra processo continuo e processo riavviato.
3. Non esiste un controllo di pre-ammissione sul batch / `submit-and-poll.sh` che segnali *prima* dello submit lo spazio necessario **e** quali directory *sicure* (staging di job terminali, non la Go build cache) possano essere pulite.

## Soluzione passo per passo

1. **Rendere la soglia e l'isteresi configurabili ed esplicite in `/ready` e nei log**:
   - Esporre nel payload `/ready` (o `/api/health/disk`) i campi: `used_percent`, `free_bytes`, `effective_free_bytes`, `stop_percent`, `resume_below_percent`, `latched`, `reserved_bytes`.
   - In questo modo `submit-and-poll.sh` verifica in anticipo se il job verrebbe subito differito in `RETRY_WAIT`.
2. **Aggiungere una regola di sicurezza sui byte liberi assoluti (opzionale e esplicita via config)**:
   - Se `config` definisce una soglia percentuale (`90%`), mantenerla come default; documentare esplicitamente se su volumi grandi si vuole riaprire l'isteresi con un doppio vincolo (`used < resume_percent` oppure `free_bytes >= min_absolute_free_bytes` con isteresi dedicata), **senza** mai disattivare la protezione `ReserveBytes` + `estimateBytes`.
3. **Eliminare la dipendenza implicita dalla cancellazione della cache Go**:
   - Documentare nel runbook operativo l'ordine di pulizia sicuro:
     1. directory staging di job già terminali (`FAILED`/`CANCELLED`/`SUCCEEDED`) senza lease attiva;
     2. output temporanei obsoleti di `renderqueue` / `tmp`;
     3. log/artefatti diagnostici vecchi;
     4. **ultima risorsa**: cache Go (spiegando l'impatto sui tempi di `go test`/`go build`).
4. **Rendere esplicito il comportamento al restart**:
   - Al boot del server, loggare una riga chiara `diskbudget: initial mount snapshot` con `used_percent`, `free_bytes`, `latched=false|true`, e valutare se inizializzare `latched = used_percent >= stop_percent - hysteresis_percent`? Attenzione: solo se si vuole evitare flip-flop dopo restart. Se invece si mantiene `latched = used_percent >= stop_percent`, documentarlo nel commento di `gate.go` e in `wire_script_usecases.go` in modo che un operatore non creda di dover "riavviare per sbloccare".
5. **Integrare con il preflight**:
   - In `/api/script/preflight` includere un blocco `disk` con `ok`, `used_percent`, `free_bytes`, `latched`, `resume_below_percent`, `estimated_bytes` stimato per quel payload (longform vs clip).

## Test da aggiungere

1. `internal/platform/diskbudget/gate_test.go`:
   - Testare transizione `normal -> stop_threshold (90.6%) -> stop_hysteresis (88.7%) -> resumed (<85%)`.
   - Testare che lo snapshot diagnostico riporti esattamente `resume_below_percent` e `latched`.
2. Test su `scripts/tests/submit-and-poll_test.sh`:
   - Verificare che con `latched=true` il preflight/check locale avvisi l'operatore e non lasci fallire/differire silenziosamente il job.

## Criteri di chiusura

- [ ] `/ready` (o endpoint disk health) espone stato completo del gate disco (`used_percent`, `free_bytes`, `latched`, `stop_percent`, `resume_below_percent`).
- [ ] Runbook operativo distingue pulizia staging sicura dalla cache Go.
- [ ] Comportamento di `latched` al restart documentato e coerente (nessuna scorciatoia "riavvia per aggirare l'isteresi").
- [ ] `go test ./internal/platform/diskbudget/...` verde.
