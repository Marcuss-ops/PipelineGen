# 24 — [P0] Precedenza della classificazione errori remoti in `poll()`: stale prima di permanent-plan

**Stato:** IMPLEMENTATO 2026-12-18 (lato Producer) — fix + 5 test di intersezione in `client_classification_precedence_test.go`; resta solo il canary su episodi reali. Issue GitHub: https://github.com/Marcuss-ops/PipelineGen/issues/152. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. **Rilevato staticamente** su `internal/platform/remotejob/client.go` (ramo main, commit a5732619); nessuna occorrenza live ancora correlata.

> Fix applicato: in `poll()` il controllo `remotePermanentPreparationFailure` precede la finestra stale; la finestra stale applica `remoteTransientPreparationError` (filtro hint condiviso in `errors.go`). Test: `TestPollClassificationPrecedence` (5 casi: codice permanente in posture stale → InvalidPlanError; token in prosa → InvalidPlanError; testo transitorio → pending; errore generico → stale; codice permanente con render started → pending).

## Evidenza (codice, non telemetria)

In `Client.poll()` (`internal/platform/remotejob/client.go`, blocco ~551–572) l'ordine dei controlli su uno stato `RUNNING` è:

1. **Primo:** finestra stretta stale — `status=RUNNING && DispatchStatus=waiting_runtime_assets && FinalizationStatus=WAITING_PREPARATION && RuntimeAssetsPending && Error != ""` → ritorna `StaleJobError` (l'identità va sostituita, l'attempt ruota).
2. **Secondo:** `remotePermanentPreparationFailure(state)` → `InvalidPlanError` (piano definitivamente invalido, NON ruotare: rientrare significherebbe risottomettere lo stesso piano e riprodurre lo stesso 422).

`remotePermanentPreparationFailure` (`internal/platform/remotejob/errors.go:328`) è deliberatamente conservativa: allowlist di codici strutturati, transient-hint filter sul testo, token diagnostico. Ma il controllo stale la **precede**: due modalità di errore concreto ne derivano.

**Difetto A — errore permanente mascherato da stale.** Uno stato `RUNNING` in posture di preparation con `ErrorCode` permanente (es. `WINDOW_EXTRADATA_IDENTITY_MISMATCH`, stesso codice citato nel commento del secondo ramo) soddisfa *anche* la finestra stale (dispatch waiting_runtime_assets, runtime assets pending, Error non vuoto). Il primo ramo vince: il Producer riceve `StaleJobError`, ruota l'attempt, risottomette **lo stesso piano** e riproduce lo stesso rifiuto — esattamente il ciclo che `InvalidPlanError` esiste per rompere. Ogni rotazione ripaga PREPARE/FINALIZE e il trasferimento degli asset prima di rincasare nello stesso muro.

**Difetto B — errore transitorio trattato come stale.** La finestra stale richiede solo `Error != ""`, senza il filtro transient-hint che `remotePermanentPreparationFailure` applica. Un testo di errore transitorio registrato dal Master (es. un timeout di fetch asset) nello stesso posture produce `StaleJobError` e la rotazione di un job che, per il commento del secondo ramo, "può ancora finire". Il commento del primo ramo dichiara l'intento opposto ("a transient error on an otherwise progressing render remains observable as RUNNING") ma il codice non lo implementea: qualsiasi testo non vuoto scatta stale.

## Precedenza corretta (contratto target)

1. Piano definitivamente invalido (`remotePermanentPreparationFailure` = true) → `InvalidPlanError`, blocco senza retry identico.
2. Errore transitorio riconosciuto (transient-hint) o stato senza errore → attesa continua (`ErrRemotePending`).
3. Preparation ancora attiva senza errore → continuare l'attesa.
4. Lease realmente scaduta (stale senza codice permanente, con hint transitori esclusi) → `StaleJobError`, riconciliazione con il Master (ticket #144).
5. Nuovo job remoto soltanto quando il precedente non è recuperabile.

## Implementazione

1. In `poll()` spostare il controllo `remotePermanentPreparationFailure` **prima** della finestra stale; oppure, in modo equivalente e più prudente, aggiungere alla condizione stale l'esclusione dei codici permanenti (`if _, permanent := remotePermanentPreparationFailure(state); permanent { skip stale branch }`).
2. Applicare alla finestra stale lo stesso filtro transient-hint di `remotePermanentPreparationFailure`: un errore il cui testo contiene un hint transitorio noto NON apre la rotazione. Estrarre il filtro in un predicato condiviso (`remoteTransientPreparationError(state) bool`) così i due rami non divergono di nuovo.
3. Non toccare la semantica degli altri rami: terminal success/failed, `deliveryPending`, `ErrRemotePending` restano invariati. La modifica è confinata all'ordine e ai predicati dei due rami `RUNNING`.
4. Registrare nei counter/log (già proiettati in `Timing.Polls`/cause) quale ramo ha classificato ogni stato non terminale, così il canary (accettazione) può distinguere stale-by-cause da invalid-plan-by-cause.
5. Aggiornare i test esistenti che fissano l'ordine attuale (`client_stale_test.go`, `client_permanent_test.go`): quelli che coprono il comportamento corretto restano verdi perché i loro stati non stanno in entrambe le finestre; aggiungere i casi di intersezione.

## Test obbligatori

| Caso | Stato sintetico | Atteso |
| --- | --- | --- |
| Codice permanente in posture stale (`ErrorCode=WINDOW_EXTRADATA_IDENTITY_MISMATCH`, waiting_runtime_assets, pending) | intersezione | `InvalidPlanError`, nessuna rotazione |
| Testo transitorio in posture stale (hint "timeout"/"connection reset" nello stato) | intersezione | `ErrRemotePending`, attesa continua |
| Errore non riconosciuto in posture stale | solo finestra stale | `StaleJobError` (comportamento attuale invariato) |
| Codice permanente con render già started (`StartedAt` valorizzato) | nessuna posture | `ErrRemotePending` (posture gate invariato) |
| Job healthy RUNNING senza errore | nessun ramo | `ErrRemotePending` |

## Accettazione

- Tutti i casi della tabella verdi in `go test ./internal/platform/remotejob/...`; i test esistenti di stale e permanent non regrediscono.
- Canary (≥12 episodi, come da #144): zero rotazioni tracciate su codici permanenti; ogni `InvalidPlanError` termina l'attempt senza PREPARE successivo con lo stesso plan SHA.
- Nessun cambio di wire format: la modifica è lato client, deploy indipendente dal Master.

## Rollback

Revert del singolo commit; i due rami tornano all'ordine attuale. Nessuna migrazione, nessuno stato persistente toccato.

## Tracciamento

Ticket originato in questo checkout, aperto su GitHub come https://github.com/Marcuss-ops/PipelineGen/issues/152 il 2026-12-18 con il testo di questa specifica. Correlati: #144 (riconciliazione lease/idempotenza), #140 (dry-run: riduce le occorrenze di errore permanente a valle, non sostituisce questa classificazione).
