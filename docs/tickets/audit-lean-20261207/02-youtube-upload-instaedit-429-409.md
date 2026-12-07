# 02 — `youtube.upload`: 60 fallimenti su 67 per 429/409 InstaEdit

**Data:** 2026-12-07
**Priorità:** P0 (perdita di 89,6% delle pubblicazioni)
**Area:** `refactored/internal/platform/instaeditpublishing/` + job
`youtube.upload`
**Impatto:** 1 successo, 60 falliti, 6 cancellati tra il 2026-12-06 14:01 e
15:34 UTC. Nessun ticket precedente copriva questa classe.
**Stato:** COMMITTATO, NON ANCORA DISTRIBUITO SU MASTER/WORKER (`62106c09d`,
2026-12-07) — cache del catalogo con TTL, retry con `Retry-After` e recupero
409 con 4 test nuovi (`client_test.go` da 7 a 11 casi); `client.go` +306 righe,
`catalog.go`, `wire.go` e `RecoveredFromConflict` in
`capabilities/youtube/ports/upload.go`. Il Producer ricostruito da `main`
(`d1b758a65`, riavvio 12:04:45Z, `git_dirty=false`) esegue il fix; restano il
deploy di Master 51/Worker 57 e il replay dei 60 `youtube.upload` falliti.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test -count=1 ./internal/platform/instaeditpublishing/`
verde; `grep -c 'func Test'` = 11 in `HEAD` (`62106c09d`) contro 7 nel commit
precedente.

## Sintomo

Su 67 job `youtube.upload` nelle ultime 72 h:

| Esito | Numero |
|---|---:|
| SUCCEEDED | 1 |
| FAILED | 60 |
| CANCELLED | 6 |
| **Yield** | **1,5%** |

Classificazione degli errori:

- **38** risposte HTTP 429, di cui **23** su
  `read InstaEdit publishing targets` e **6** su `presign InstaEdit media`;
- **21** risposte HTTP 409 `{"error":"idempotency_key_conflict"}` su
  `create InstaEdit post`;
- 1 errore locale `video_path is not readable` (payload di test, non
  rappresentativo).

Esempi reali:

```
youtube.upload: read InstaEdit publishing targets:
  InstaEdit returned HTTP 429: {"error":"rate limit exceeded"}
youtube.upload: create InstaEdit post:
  InstaEdit returned HTTP 409: {"error":"idempotency_key_conflict"}
```

## Causa

Il client InstaEdit non ha né cache né backoff:

1. **Nessuna cache dei target.** `resolveTarget` (e
   `ResolveDestinationID` in `catalog.go`) esegue
   `GET /api/v1/publishing/targets` a ogni pubblicazione. Con più job in
   sequenza, il catalogo viene riletto ogni volta e contribuisce ai 429.
2. **Nessun retry.** `do()` (`client.go:541`) e `doJSON()` (`client.go:520`)
   trasformano qualunque non-2xx in `HTTPError` e la restituiscono subito.
   Un 429 transitorio diventa un job fallito.
3. **409 trattato come terminale.** `createPost` manda una chiave di
   idempotenza, ma se InstaEdit risponde `idempotency_key_conflict` il client
   fallisce invece di recuperare il post già creato.
4. **Nessun rate limit lato client.** I retry dei job martellano lo stesso
   workspace senza token bucket, producendo nuovi 429 (loop autoinflitto).

## Fix

1. **Cache TTL dei target** in `instaeditpublishing`: `map[workspaceID]catalog`
   con TTL 60 s, invalidazione su 401/403. Riusarla sia in `resolveTarget` sia
   in `ResolveDestinationID`.
2. **Retry centralizzato** in `do()`: su 429 e 5xx, backoff esponenziale
   1→2→4→8→16 s con jitter, rispetto di `Retry-After` quando presente,
   massimo 5 tentativi, sempre nel `ctx` della richiesta.
3. **409 corretto (semantica reale)**: il server InstaEdit risponde
   `idempotency_key_conflict` quando la **stessa chiave** arriva con un
   **corpo diverso** (semantica Stripe; `InstaeditLogin/pkg/api/idempotency.go`).
   Adottare il post esistente alla cieca pubblicherebbe il video sbagliato:
   il `presign` crea un nuovo `asset_id` a ogni tentativo, quindi il corpo
   cambia sempre. Il recupero è ammesso solo se esiste **un** post recente
   (≤ 6 h) con **titolo esatto** e un target con lo stesso
   `platform_account_id`; altrimenti si restituisce
   `IdempotencyConflictError` e non si pubblica due volte. La chiave resta
   `jobID` (stabile per job): il retry dello stesso corpo è un replay
   idempotente, il retry con corpo diverso non viene mai adottato alla cieca.
4. **Token bucket per workspace**: 1 richiesta/s, burst 3, condiviso tra i job
   dello stesso processo. Evita i 429 che il client stesso genera.
5. **Chiave persistita**: salvare la chiave di idempotenza nel job, così i
   retry riusano la stessa e non creano duplicati.

## Implementazione (2026-12-07)

- **Cache target** (`fetchChannels`, TTL 60 s) usata da `resolveTarget` e
  `ResolveDestinationID`: una lettura del catalogo per workspace invece di
  una per upload.
- **Retry** in `do()` su 429/5xx: 5 tentativi, backoff esponenziale da
  `RetryBase`, rispetto di `Retry-After`, jitter, stop su 4xx non
  ritentabili.
- **409** recuperato solo con titolo esatto + target corrispondente + post
  recente; altrimenti `IdempotencyConflictError`. Il risultato espone
  `recovered_from_conflict` quando il post è stato adottato.
- **Test**: `TestTargetsCatalogIsCached`, `TestPublishRetriesRateLimit`,
  `TestPublishRecoversIdempotencyConflict`,
  `TestPublishIdempotencyConflictWithoutMatchingPostFails` (package
  `internal/platform/instaeditpublishing`, tutti verdi).

## Criteri di accettazione

- Test di caos: 429 poi 200 → successo senza fallire il job; 409 con post
  recente, titolo esatto e target corrispondente → successo con lo stesso
  `post_id`.
- Replay dei 60 job falliti (i 6 cancellati solo se il payload è valido):
  > 95% di successo.
- Con 10 upload consecutivi, zero 429 generati dal client (token bucket).

## Verifica

- Unit test in `internal/platform/instaeditpublishing/client_test.go` con
  `httptest.Server` che risponde 429/409.
- Rieseguire un payload reale con `scripts/submit-and-poll.sh` e controllare
  che `youtube.upload` arrivi a `SUCCEEDED` e che il video sia sul canale.
