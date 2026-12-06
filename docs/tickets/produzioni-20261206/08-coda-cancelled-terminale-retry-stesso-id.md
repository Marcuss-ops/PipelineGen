# RenderingGen: una riga `cancelled` è terminale e il retry del padre ripete sempre lo stesso ID morto

**Status:** RESOLVED (2026-12-06) — il client rinnova l’identità, la coda resta terminale
**Priority:** P1 (la scena non può più essere renderizzata con quel piano)
**Area:** Localization / RenderingGen queue / retry del job padre
**Observed:** 2026-12-06, riavvio host durante il job
**Job padre:** rerun «Contorno 1989» della tornata Remy (scena `contesto-22`)
**Riga coda:** `yt_pR91fQFxIy8_2108_2161_v1:it:overlay-v6:341ebf212bd26031:ass:618de400133b84d9`

## Problema

Dopo un riavvio del server, un render di scena è stato marcato `cancelled`
nella coda RenderingGen. Ogni retry del job padre ha riusato la stessa
identità, quindi la stessa riga terminale:

```text
$ curl http://127.0.0.1:8081/jobs/<id>
{
  "state": "cancelled",
  "attempts": 1,
  "created_at": "0001-01-01T00:00:00Z",
  "error": null,
  "artifact": null
}
```

La scena `contesto-22` veniva cancellata subito anche dopo retry espliciti del
job padre. Non è un errore transitorio: la riga è un tombstone e non può essere
riavviata.

## Causa

L'identità del render è `<clip>:<lingua>:overlay-vN:<fingerprint>:ass:<hash>`
e coincide con l'ID di coda. Il contratto di `overlay-v6` prevedeva solo che
una riga *completata* non venisse riusata; **una riga cancellata era trattata
come riavviabile**, ma la coda la considera terminale. Il padre non aveva modo
di distinguere "cancellata per shutdown" da "rifiutata".

## Correzione applicata

- `a91e15a26` — `fix(renderinggen): renew identity after cancelled renders`:
  bump dell'identità a `overlay-v7` in
  `internal/capabilities/localization/compiler.go`, con commento che documenta
  il caso e test di contratto aggiornato
  (`internal/platform/renderinggen/localized_job_id_contract_test.go`).
- Il piano visivo resta invariato: cambia solo l'identità, così la coda riceve
  una richiesta nuova.

La patch ha funzionato: `contesto-22` è stato committato come asset
localizzato e il job è arrivato alla composizione audio.

## Residuo aperto

Il bump manuale di versione è un cache-busting, non una correzione del
contratto. Il prossimo caso identico richiederà un altro `overlay-v8`.

## Correzione richiesta

1. Il client RenderingGen deve riconoscere `cancelled` come stato terminale e
   **rigenerare l'identità** (nuovo job id) invece di rispedire la stessa.
2. Distinguere nella coda la cancellazione per shutdown/riavvio (riavviabile)
   dalla cancellazione esplicita (terminale).
3. Test: padre che ritenta dopo una riga `cancelled` non deve riusare lo
   stesso ID.

## Criteri di accettazione

- [x] Dopo il bump a `overlay-v7` la scena bloccata viene renderizzata.
- [x] Un riavvio durante il render non richiede un intervento manuale sul codice:
      `resolveRenderJobID`/`SubmitResolved` trovano il primo slot `:retry-N`
      libero e non riusano un `cancelled`
      (`TestClipRenderExecutorSubmitRenewsCancelledIdentity`).
- [x] Il job padre espone il nuovo ID remoto e il vecchio tombstone non viene
      più interrogato: `RenderFacts.RenderJobID` registra l'id risolto e
      `Settle` interroga quello; il test verifica che il tombstone non venga
      mutato in stato eseguibile.

## Correzione strutturale applicata (Producer)

La coda RenderingGen non deve cambiare: `cancelled` resta un tombstone
terminale. È il Producer che ora riconosce lo stato e non lo ripete.

- `internal/platform/renderinggen/clip_render_identity.go`:
  `resolveRenderJobID` scandisce `<base>`, `<base>:retry-2`, `<base>:retry-3`…
  e restituisce il primo slot libero o già vivo; un id cancellato viene
  saltato. Max 8 rinnovi per piano, poi errore fail-closed.
- `ClipRenderExecutor.Submit`: se la coda risponde `ErrJobExists` (o conflitto)
  e la riga esistente è `cancelled`, rispedisce sotto l'identità successiva.
- `SubmitResolved` restituisce l'id remoto effettivo; `Settle` risolve lo stesso
  slot in modo stateless, quindi il retry dopo un riavvio non interroga più il
  tombstone.
- `internal/capabilities/localization/adapters/render.go`: usa
  `SubmitResolved`/`SettleWithJobID` e registra in `RenderFacts.RenderJobID` il
  nuovo id, non quello di `plan.RunID`.

Nessun bump manuale `overlay-v8`: il criterio 2 (riavvio senza intervento sul
codice) è soddisfatto dal rinnovo automatico.

Test: `clip_render_renewal_test.go` (submit dopo tombstone, idempotenza del
retry, tombstone mai mutato) e `clip_render_identity_test.go` (scansione,
limite, errore di trasporto).
