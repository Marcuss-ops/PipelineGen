# 11 — Il job remoto sparisce durante `PUBLISHING_DOCUMENTS` e il run viene marcato FAILED

**Data:** 2026-12-09
**Priorità:** P1 (brucia un render completo e richiede un submit manuale nuovo)
**Osservato durante:** payload `totti-ilary-20261209-glitch-r8`
**Area:** final job remoto / forwarding del Master, classificazione degli errori
di polling (`internal/capabilities/scripts`, lane final job)
**Stato:** PARZIALE — classificazione Producer corretta nel working tree (2026-12-10); restano il forwarding persistito lato Master e la prova live

---

## 1. Cosa è successo

Il primo submit della r8 (`job_1796846219055070354_b3ef89ea`, chiave
`totti-ilary-glitch-r8-20261209`) ha completato testo, voiceover, 96/96 scene e
il render locale. Poi è fallito in `PUBLISHING_DOCUMENTS`:

```text
generate job handler: durable run failed: run=run_dab9fce5-… status=FAILED
stage=PUBLISHING_DOCUMENTS run attempt 1/3 code=PUBLISHING_DOCUMENTS_FAILED
message=remote final job: poll remote job job_7470ab38b28afb3a:
HTTP 404: {"error":"job_not_found","message":"job_id does not match any known
creator forwarding","ok":false} (class=unknown stage=PUBLISHING_DOCUMENTS)
```

Timeline (UTC):

| Ora | Evento |
|---|---|
| 20:11:24 | `render running` (96/96 scene pronte) |
| 20:16:57 | job remoto reclamato dal worker `YOutube_2455166_2` |
| 20:19:45 | poll del job remoto → 404 `job_not_found`; run FAILED |
| 20:32–20:41 | resubmit con chiave nuova → 96/96 scene, 49:52, consegna Drive |

Il job remoto `job_7470ab38b28afb3a` non è mai stato pubblicato: la cartella
Drive `totti-ilary-20261209-glitch-r8` non esisteva prima del resubmit. Non è
un errore di payload: lo stesso JSON, con una chiave di idempotenza nuova, è
passato al primo colpo.

## 2. Impatto

- Un render completo (96 scene, voiceover, 5.680 parole) e ~24 minuti di wall
  bruciati; il resubmit ha rifatto testo, TTS e render da zero.
- Il run resta `FAILED` con `attempt 1/3`: la semantica del ledger suggerisce
  tre tentativi, ma il 404 è stato trattato come terminale.
- La diagnosi è opaca: `class=unknown`, nessun riferimento al forwarding
  registrato né al perché il Master non conosca più il job.

## 3. Ipotesi

1. Il forwarding vive in memoria nel Master: un restart o una scadenza del
   lease tra il submit e il poll cancella la mappa `job_id → creator`.
2. Il worker ha reclamato il job (`worker YOutube_2455166_2`) ma il Master è
   stato riavviato prima che il poll successivo leggesse lo stato.
3. La risposta 404 è classificata `unknown`, quindi il retry del ledger non
   parte: un errore transitorio diventa un fallimento definitivo.

## 4. Cosa proporre (senza aggiungere uno strato)

1. **Persistere il forwarding** (`remote_job_id`, chiave di idempotenza,
   creator, attempt) prima del submit remoto, così il poll può riconciliare
   dopo un restart del Master.
2. **Trattare `job_not_found` in `PUBLISHING_DOCUMENTS` come retryable**: backoff
   breve e, se il job non esiste più, ri-submit con la STESSA chiave di
   idempotenza dell'attempt, non con una nuova.
3. **Classificare l'errore** (`class=remote_not_found`) invece di `unknown`,
   così il ledger e la telemetria non lo confondono con un errore di payload.

## 5. Criteri di accettazione

- [ ] Un 404 `job_not_found` durante il polling di un job remoto non marca il
      run come `FAILED` al primo attempt.
- [ ] Dopo un restart del Master, il poll ritrova il job dal forwarding
      persistito (o lo ri-sottomette con la stessa chiave).
- [ ] Il ledger espone `remote_job_id` e `remote_attempt` nel run report.
- [ ] Test: poll 404 → retry; poll 404 permanente → `FAILED` con
      `class=remote_not_found`, non `unknown`.

## 6. Verifica

```bash
cd refactored
curl -sS "http://127.0.0.1:8000/api/jobs/job_1796846219055070354_b3ef89ea/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '{status, error, events: [.events[-4:][] | .message]}'
```

Atteso dopo il fix: il run non si chiude con `attempt 1/3` su un 404 di
forwarding; il resubmit manuale non è più necessario.

## 6-bis. Implementazione Producer (2026-12-10)

Il 404 di forwarding non è più `class=unknown`. `classifyRunFailure`
(`internal/capabilities/scripts/jobs/failure_class.go`) riconosce il messaggio
reale della r8 (`job_not_found`, "does not match any known creator forwarding")
e restituisce la nuova classe `job.FailureRemoteNotFound`
(`internal/kernel/job/failure.go`), che è retryable per costruzione: il run
deferisce l'attempt invece di chiudersi `FAILED` al primo tentativo.

Test: `go test ./internal/capabilities/scripts/jobs/ ./internal/kernel/job/`
→ `ok` (il caso è nel corpus `TestClassifyRunFailure_MeasuredMessages` con il
messaggio r8 copiato da produzione).

Residuo (lato Master, `VeloxEditiingg/DataServer`): il forwarding è già
persistito in `creator_forwardings`, quindi l'ipotesi "mappa in memoria" del
§3.1 è smentita; va capita la scadenza/lease che produce il 404 e va aggiunto
il ri-submit con la STESSA chiave di idempotenza. Prova live: replay r8.

## 7. Evidenza

- `ops/jobs/totti_ilary_20261209/submit-r8.log` — primo submit fallito.
- `ops/jobs/totti_ilary_20261209/submit-r8b.log` — resubmit riuscito.
- Job riuscito: `job_1796847994659842627_49c06725`, durata 2.992.666 ms.
