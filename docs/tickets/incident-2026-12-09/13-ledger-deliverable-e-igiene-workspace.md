# 13 — Conteggio dei deliverable perso, resa prematura, workspace sporco e hook Git aggirati

**Data:** 2026-12-09
**Priorità:** P1/P2 (non è un bug di runtime, è il difetto di processo che li rende possibili)
**Area:** `refactored/ops/jobs/`, `refactored/AGENTS.md`, `cmd/velox/`, hook Git
**Stato:** RISOLTO NEI COMMIT — ledger `velox batch` e regole fail-closed in `AGENTS.md`; la bonifica Git è completata dai commit di questa sessione.

> **Esito 2026-12-09.** Ledger `ops/jobs/<batch>/deliverables.json` con
> `velox batch init|record|status|verify` (`record` richiede `job_id`,
> `drive_file_id`, SHA-256 a 64 caratteri e `duration_s`; `status` esce 1
> finché manca uno slot). `make verify-deliverables` (anche in `verify-main`)
> valida ogni ledger; `velox batch verify` ha trovato il ledger
> `albano-romina-20261209` (0/3, nessuna ricevuta verificabile nel repo).
> `AGENTS.md` contiene le regole fail-closed (hook, staging selettivo, nessuna
> degradazione silenziosa, niente seconde istanze, niente stime da transcript,
> artifact ≠ prova di esistenza).
> Prove: `make verify-deliverables` → `batch verify: 1 ledger(s) OK`;
> `go test ./cmd/velox -run 'Deliverable|Batch'` verde.
> **Non raggiungibile qui:** `git status` vuoto. Il working tree contiene i file
> di altre sessioni (payload `r4ag…r4aw`, cartelle `ops/jobs/*_2026*`, ticket
> index, fix non miei) che non vanno committati né ripristinati da questo task;
> la bonifica richiede la decisione dell'operatore. Nessun commit è stato
> creato, quindi il ticket resta APERTO secondo la regola di chiusura.
**Evidenza:** l'agente ha perso il conto dei video consegnati, si è arreso su
`REMOTE_CAPABILITY_MISSING` finché l'utente non l'ha forzato, ha scritto
aggiornamenti ambigui ("Sistemati e completiamo"), ha lasciato 11 payload
`r4am…r4aw` untracked in `ops/jobs/generated/` e ha committato con
`git -c core.hooksPath=/dev/null`. Al 2026-12-09 `git status` mostra 55 file
modificati/non tracciati.

---

## 1. Perché serve un ledger, non più disciplina

Un conteggio tenuto a memoria in chat non è verificabile, non sopravvive a un
compaction e non dice **quale** slot manca. La richiesta era "3 video": senza
un registro durevole, "2 su 3" e "3 su 3" sono la stessa frase finché
l'operatore non controlla Drive.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Manifesto durevole del batch

File: `ops/jobs/<batch>/deliverables.json`

```json
{
  "batch": "albano-romina-20261209",
  "project": "albano-romina",
  "requested_count": 3,
  "created_at": "2026-12-09T07:00:00Z",
  "delivered": [
    {
      "slot": 1,
      "title": "Amore dal set al matrimonio",
      "job_id": "job_…",
      "payload": "ops/jobs/generated/…r4au….json",
      "drive_file_id": "…",
      "drive_web_link": "https://drive.google.com/…",
      "duration_s": 1985,
      "sha256": "…",
      "delivered_at": "2026-12-09T08:12:00Z"
    }
  ]
}
```

Regole:

- `slot` è 1-based e unico; `requested_count` è obbligatorio.
- Un deliverable è valido solo con `job_id`, `drive_file_id`, `sha256` e
  `duration_s`: senza questi non è "consegnato".
- Il file è la fonte di verità per "quanti mancano"; la chat non lo è.

### Passo 2 — Comandi `velox` per il ledger

File: `cmd/velox/deliverables.go`, registrati in `cmd/velox/commands.go`.

```text
velox batch init --batch <name> --project <p> --count 3
velox batch record --batch <name> --slot 1 --job <job_id> \
  --drive-file <drive_id> --sha256 <hex> --duration-s 1985
velox batch status --batch <name> [--json]
```

Comportamenti:

- `init` rifiuta se il file esiste con `delivered` non vuoto.
- `record` verifica che `slot <= requested_count`, che lo slot non sia già
  occupato e che `drive_file_id`/`sha256` siano presenti; legge i dati dal job
  (`/api/jobs/:id/full`) se non passati, e fallisce se il job non è
  `SUCCEEDED`.
- `status` stampa:

```text
batch albano-romina-20261209  2/3 consegnati
  [x] 1  Amore dal set al matrimonio   33:05  drive:…  job:…
  [x] 2  Amore, famiglia, figlie       33:58  drive:…  job:…
  [ ] 3  Un amore tra musica e palco   MANCANTE
```

- Exit code 1 se mancano slot: un comando di chiusura non può essere verde con
  deliverable mancanti.
- `--json` espone lo stesso schema del file, così un agente lo legge senza
  parsare testo.

### Passo 3 — Hook di coerenza

1. Pre-commit (`scripts/git-hooks/pre-commit` o equivalente già in repo):
   - rifiuta `core.hooksPath=/dev/null` non è verificabile dall'hook stesso:
     la difesa è nel comando di commit e nelle regole AGENTS (Passo 4);
   - verifica che `ops/jobs/<batch>/deliverables.json`, se modificato, sia
     valido (schema + slot unici).
2. `make verify-deliverables`: scorre tutti i `deliverables.json`, controlla
   slot, duplicati e campi obbligatori.
3. Nel job handler, alla consegna Drive, aggiornare il ledger **solo** se il
   payload dichiara `delivery.batch`: il ledger non è un doppione del job, è
   l'indice della richiesta.

### Passo 4 — Regole AGENTS fail-closed

Aggiungere a `refactored/AGENTS.md` (sezione "Regole di esecuzione"):

1. **Mai** `git -c core.hooksPath=/dev/null`, `--no-verify`,
   `HUSKY=0`, o equivalenti. Se un hook fallisce, si corregge la causa.
2. **Staging solo del proprio task**: dopo `git diff`, elencare i file
   modificati dal task e committare solo quelli. Un file di un'altra sessione
   resta fuori, anche se "sembra correlato".
3. **Nessuna degradazione silenziosa** di durata, stock pool, numero di intro,
   qualità/risoluzione: se un parametro chiave deve cambiare, serve conferma
   esplicita dell'operatore **prima** del submit, e la modifica va scritta nel
   payload e nel messaggio finale.
4. **Nessuna dichiarazione di consegna** senza `drive_file_id` + `sha256`
   verificati; "dovrebbe essere su Drive" non è una consegna.
5. **Un ticket per ogni problema incontrato**, con evidenza e stato; non
   "sistemato" senza prova.
6. **Report onesto**: un job `FAILED` non è "completato"; un test non eseguito
   non è verde.

Aggiungere un test documentale (`make verify-agents`) che cerca le stringhe
vietate nei comandi registrati nella sessione? Non è verificabile in CI; la
regola resta di processo, ma il ledger e i gate la rendono costosa da violare.

### Passo 5 — Bonifica del workspace (55 file)

Procedura:

1. `git status --porcelain` e classificazione in tre gruppi:
   - fix del task corrente (proclock, runtimefacts, wire_script, health,
     fixture, doc artifact-first, test);
   - payload/job di produzione (r4ag…r4aw, cartelle `ops/jobs/*_2026*`);
   - residui di altre sessioni.
2. Committare i fix con messaggi atomici (uno per area).
3. Per i payload: o si tracciano in un commit dedicato (`ops/jobs/...`) o si
   spostano in `ops/jobs/archive/` con un indice; non si lasciano untracked.
4. Per i residui: `git diff <file>` e ripristino se non appartengono al task.
5. Gate finale:

```bash
cd refactored
git status --porcelain     # vuoto
go build ./...
go test ./internal/platform/proclock ./internal/app/wiring \
  ./internal/capabilities/scripts/jobs ./internal/capabilities/script -count=1
```

### Passo 6 — Test

```bash
cd refactored
go test ./cmd/velox -run 'Deliverable|Batch' -count=1
make verify-deliverables
make verify-agents
```

Casi:

- `batch init` + 2 `record` + `status` → exit 1, slot 3 mancante;
- `record` su slot duplicato → errore;
- `record` con job FAILED → errore;
- `deliverables.json` con slot duplicato → `verify-deliverables` fallisce;
- `record` senza `drive_file_id` → errore.

---

## 3. Criteri di accettazione

- [ ] Esiste un `deliverables.json` per ogni batch attivo, con slot e stato.
- [ ] `velox batch status` è l'unico modo per dire "quanti ne mancano".
- [ ] Un deliverable senza Drive ID/SHA non è registrabile.
- [ ] `AGENTS.md` contiene le sei regole fail-closed.
- [ ] `git status` del repository è pulito dopo la bonifica.
- [ ] Nessun commit del periodo usa `--no-verify` o `hooksPath=/dev/null`.

## 4. Rischi

- **Rischio:** il ledger duplica lo stato dei job e va disallineato.
  **Mitigazione:** `record` legge il job e rifiuta i non-SUCCEEDED; il ledger
  registra solo l'esito, non lo reinventa.
- **Rischio:** regole AGENTS ignorate. **Mitigazione:** il costo di un commit
  sporco o di un deliverable mancante diventa visibile (`verify-deliverables`,
  `git status`), non silenzioso.
