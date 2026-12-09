# 05 — Objectstore: un receipt autorevole al posto dei HEAD ridondanti

**Priorità:** P0 (round trip e I/O per ogni artifact)
**Stato:** **PARZIALMENTE FATTO** — Fase D fatta (commit `0d21c73cf`); Fasi A-C
richiedono il servizio Objectstore (fuori repo)
**File:** `internal/capabilities/scripts/finaljob/final_job_objectstore.go`
**Funzioni:** `ensureFinalJobObjectStored` (106), `publishFinalJobVerifiedObject`
(160), `publishFinalJobVerifiedObjectAfterMiss` (172),
`VerifyFinalJobRuntimeAssetAvailability` (318)

## 1. Cosa succede oggi

Per un oggetto **nuovo** il percorso può emettere:

1. `HEAD /objects/<sha>` — esiste già? (`publishFinalJobVerifiedObject`)
2. `PUT /objects/<sha>` — carica i byte
3. `HEAD /objects/<sha>` — verifica dopo il PUT
   (`publishFinalJobVerifiedObjectAfterMiss`)
4. `HEAD /objects/<sha>` — rivalidazione prima del FINALIZE
   (`VerifyFinalJobRuntimeAssetAvailability`)

Il quarto controllo è deliberato: `AGENTS.md` §"Fail-closed operational
rules" dice che un artifact renderizzato non è prova di esistenza e che la
rivalidazione prima del handoff non va disattivata per risparmiare un round
trip. Il ticket **non** propone di rimuoverla.

Il costo è reale ma va misurato, non stimato: l'audit usa 65 oggetti nuovi ×
40 ms × 3 HEAD ≈ 7,8 s come esempio, non come misura.

## 2. Principio

Se l'Objectstore, dopo aver verificato e committato i byte sotto il loro
indirizzo SHA-256, restituisce un **receipt** firmato che lega
`(sha256, size, committed_at, store_id)`, quel receipt sostituisce il HEAD
immediatamente successivo al PUT: il server ha già fatto la verifica che il
client starebbe rifacendo.

La disponibilità **fino al consumo remoto** non è garantita dal receipt: va
garantita con retention o lease. Sono due proprietà diverse e vanno separate.

## 3. Soluzione completa

### Fase A — Contratto del receipt (Objectstore)

Il servizio Objectstore (non in questo repository) deve:

1. Sul `PUT /objects/<sha>` completato, calcolare/verificare lo SHA dei byte
   ricevuti e rispondere `201 Created` con header o body:
   ```json
   {"sha256":"<64hex>","size_bytes":123,"committed_at":"RFC3339","store_id":"...","receipt":"<firma>"}
   ```
2. Garantire che un `GET /objects/<sha>` successivo restituisca esattamente
   quei byte finché il lease/retention è valido.
3. Restituire `409 Conflict` se lo SHA esiste con byte diversi (non
   sovrascrivere silenziosamente).

### Fase B — Client Producer

In `publishFinalJobVerifiedObjectAfterMiss`:

```go
resp, err := client.Do(req)
...
receipt, err := decodeObjectStoreReceipt(resp)
if err != nil {
    // Vecchio Objectstore: mantieni il HEAD di verifica.
    return ensureFinalJobObjectStored(ctx, sha, sizeBytes)
}
if !receipt.Matches(sha, sizeBytes) {
    return fmt.Errorf("objectstore receipt does not match the uploaded object")
}
return nil // il receipt sostituisce il HEAD post-PUT
```

Il primo HEAD (esiste già?) resta: evita un upload inutile.
La rivalidazione prima del FINALIZE resta: è l'unica prova che l'oggetto è
ancora disponibile quando il worker lo chiederà.

### Fase C — Retention/lease

Aggiungere al contratto un TTL minimo (es. 24 h) e un endpoint
`POST /objects/<sha>/lease` se il worker può consumare l'oggetto più tardi.
Il Producer deve richiedere il lease per gli artifact che superano il TTL.

### Fase D — Concorrenza limitata per le verifiche

`VerifyFinalJobRuntimeAssetAvailability` deduplica per SHA ma esegue i HEAD in
sequenza. Con molti asset, eseguire i controlli con un semaforo (es. 8
concorrenti) riduce la latenza senza aumentare il carico oltre un limite
noto. Non eliminare i controlli.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| PUT con receipt valido | nessun HEAD post-PUT |
| PUT con receipt assente (server vecchio) | HEAD post-PUT, comportamento attuale |
| PUT con receipt che non corrisponde | errore fail-closed |
| Oggetto eliminato dopo il receipt | HEAD pre-FINALIZE fallisce e nomina l'oggetto |
| 65 oggetti nuovi | 65 PUT + 65 HEAD iniziali, non 195 HEAD |
| Verifica di disponibilità con 65 asset | ≤ 8 richieste concorrenti |

## 5. Comandi di verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob/ -run 'Test.*Objectstore|Test.*Publish|Test.*Availability' -count=1 -v
```

Aggiungere un test con un `httptest.Server` che:
- risponde al PUT con un receipt;
- conta i HEAD ricevuti;
- fallisce se il client emette il HEAD post-PUT.

## 6. Rischi e rollback

- **Rischio:** il receipt è firmato male o non lega la size. Mitigazione:
  verificare `sha256` e `size_bytes` nel client; fail-closed su mismatch.
- **Rischio:** il receipt viene interpretato come garanzia di disponibilità
  futura. Mitigazione: il lease/retention è un campo separato e la
  rivalidazione pre-FINALIZE resta.
- **Rollback:** il client continua a funzionare con un Objectstore che non
  restituisce receipt (percorso HEAD).

## 7. Dipendenze

- Modifica e deploy del servizio Objectstore.
- Misura live: contatore `objectstore_head_total{phase=post_put|pre_finalize}`
  e latenza p50/p95, prima e dopo.

## 8. Esito della Fase D (2026-12-09)

Commit `0d21c73cf`.

`VerifyFinalJobRuntimeAssetAvailability` deduplicava per SHA ma eseguiva i
HEAD in sequenza. Ora:

- costruisce la lista dei controlli unici **nell'ordine di input**;
- li esegue con un semaforo di `finalJobAvailabilityCheckConcurrency = 8`;
- raccoglie gli errori in un slice indicizzato e restituisce il **primo in
  ordine di input**, non il primo completato.

Quest'ultimo punto è deliberato: senza di esso due oggetti mancanti
produrrebbero un messaggio diverso a ogni retry, e la diagnosi diventerebbe
una corsa. Il test lo esegue 20 volte e richiede sempre lo stesso asset.

### 8.1 Test

`final_job_objectstore_concurrency_test.go`:

| Test | Cosa prova |
|---|---|
| `TestVerifyFinalJobRuntimeAssetAvailabilityIsBounded` | 40 SHA unici + un alias + uno stock → 40 HEAD, concorrenza max ≤ 8 e ≥ 2 |
| `TestVerifyFinalJobRuntimeAssetAvailabilityReportsTheFirstMissingInInputOrder` | 2 oggetti mancanti, 20 tentativi → sempre il primo del piano |

Output: `ok .../finaljob 0.154s` (test mirati), `ok` sull'intero package.

### 8.2 Cosa resta (Fasi A-C)

- Il receipt autorevole dopo il PUT richiede il servizio Objectstore: senza
  di esso il client non può distinguere "bytes committed" da "HEAD riuscito".
- Il lease/retention è un campo del contratto del servizio, non del Producer.
- Il numero esatto di HEAD risparmiati va misurato con il contatore, non
  stimato: la stima dell'audit (65 × 40 ms × 3) è un esempio, non una misura.
