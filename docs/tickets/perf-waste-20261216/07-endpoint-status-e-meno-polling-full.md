# 07 — Endpoint `/status` leggero e attesa notificata invece del polling su `/full`

**Data:** 2026-12-16
**Priorità:** P2 — ~2,2 h di CPU oggi in polling
**Area:** `refactored/internal/capabilities/jobs/handler_get_full.go`,
route `GET /api/jobs/:id/full` e `/api/jobs/:id/status`,
`refactored/scripts/submit-and-poll.sh`, `refactored/scripts/tclip.py`,
`ops/tools/clips_wait.py`, `ops/tools/clips_verify.py`
**Spreco:** Lavoro ripetuto di lettura DB e serializzazione JSON
**Stato:** APERTO

## Sintomo misurato (2026-12-16)

| Voce | Valore |
|---|---:|
| Richieste a `/api/jobs/:id/full` | **22.536** |
| Tempo medio per richiesta | **345 ms** |
| CPU cumulata | **7.787 s ≈ 2,2 h** |

I waiter dei job pollano l'endpoint «full»: risponde con job, tutti gli
eventi, timing (lettura `run_observability.report_json`), stage
(`job_stage_status`), snapshot del run script, campi di consegna. Per
rispondere a «il job è finito?» serve una riga.

## Evidenza nel codice (verificata)

- `internal/capabilities/jobs/handler_get_full.go:21-120`: `GetFull` chiama
  `service.Get`, `ListEvents`, `readTimingBreakdown`, `readStageRows`, e per
  `script.generate` anche `readScriptRunSnapshot` e la consegna finale.
- `internal/capabilities/script/response.go:16` e
  `handler_generate_response.go:149,176`: la risposta asincrona espone
  `status_url: /api/jobs/<uuid>/full`.
- `refactored/scripts/submit-and-poll.sh:451-535`: polla
  `/api/jobs/$job_id/full` in un ciclo con `sleep`.
- `refactored/scripts/tclip.py:315,395`: `_request("GET", f"/api/jobs/{job_id}/full")`
  come poller canonico.
- `ops/tools/clips_wait.py:51` e `ops/tools/clips_verify.py:72`: stessa
  chiamata `/full` in attesa.

## Passo 1 — endpoint leggero `GET /api/jobs/:id/status`

1. Nuovo handler in `internal/capabilities/jobs/` (stessa registrazione di
   `/full`, stesso middleware di autenticazione):
   risposta minima:
   `{id, type, status, progress, current_step, error, retry_count,
   deferred_until, updated_at, revision}`;
   una sola lettura `service.Get` + proiezione, nessuna lista eventi, nessun
   timing, nessuno snapshot.
2. `Cache-Control: no-store`; includere `ETag`/`revision` per il long-poll
   del Passo 2.
3. Test handler: forma della risposta stabile, 404 coerente con `/full`,
   nessuna query oltre a `Get` (stub che fallisce se chiamato altro).
4. Aggiornare `status_url` nelle risposte asincrone dei nuovi client a
   `/api/jobs/<id>/status`; mantenere `/full` come endpoint diagnostico
   completo (dashboard, debug).

## Passo 2 — attesa notificata (long-poll o SSE) sullo stesso endpoint

1. Variante `GET /api/jobs/:id/status?wait=30s&revision=<n>`: se il job non
   è terminale e la revision non è cambiata, bloccare fino a cambio di
   revisione o al timeout (max 25–30 s), poi rispondere 200 con lo stato
   aggiornato (o 304 se nulla è cambiato).
2. Implementazione: riusare il notifier/broadcast del broker già presente
   (usato da `r.queueChanged()` / `Notify` del worker); niente nuovo stato
   persistente, solo un canale in-memory per job con fallback a polling
   breve (es. 1 s).
3. Alternativa SSE `GET /api/jobs/:id/events` solo se il long-poll risulta
   insufficiente per l'interfaccia; non aggiungere due meccanismi insieme.
4. Test: il long-poll si sblocca al cambio di stato; timeout restituisce
   lo stato; la disconnessione del client libera la goroutine.

## Passo 3 — aggiornare i wait script e misurare

1. Sostituire in `refactored/scripts/submit-and-poll.sh`,
   `refactored/scripts/tclip.py`, `ops/tools/clips_wait.py` e
   `ops/tools/clips_verify.py` l'URL `/full` con `/status` (o con `wait=`),
   senza cambiare la logica di attesa.
2. Cercare altri consumatori che pollano `/full` ad alta frequenza:

```bash
grep -rn "/full" refactored/scripts ops/tools \
  --include='*.py' --include='*.sh' | head -40
```

3. Misurare prima/dopo con le metriche delle richieste (o contatore per
   route) e con il tempo medio: obiettivo `/status` p95 < 20 ms e CPU
   cumulata delle attese in calo di almeno un ordine di grandezza.

## Criteri di accettazione

- [ ] `GET /api/jobs/:id/status` risponde con i campi minimi, p95 < 20 ms.
- [ ] Long-poll (o SSE) funzionante con notifica al cambio revisione.
- [ ] I waiter operativi usano `/status`; `/full` resta per dashboard/debug.
- [ ] Test handler e concorrenza verdi; nessuna regressione di forma per i
      client esistenti di `/full`.
- [ ] Misura prima/dopo del numero di richieste e della CPU scritta nel
      ticket.

## Rischi e rollback

- **Long-poll bloccati**: limite massimo 25–30 s e timeout del server;
  contesto del client rispettato.
- **Client legacy**: non cambiare `/full`; l'aggiunta è additiva.
- **Rollback**: gli script tornano a `/full`; l'endpoint nuovo si disattiva
  o resta senza traffico.
