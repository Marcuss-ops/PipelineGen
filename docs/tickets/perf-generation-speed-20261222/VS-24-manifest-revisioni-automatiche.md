# VS-24 · Manifest automatico e gestione revisioni

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P1
**Area:** `refactored/ops/jobs/goal_batch_20261221/GOAL-MANIFEST.json`, `payloads/*.generate.json`, `refactored/scripts/submit-and-poll.sh`, `finalization/DeliveryReceipt` (VS-19)
**Evidenza:** il manifest delle consegne riporta Sauce Walka 01 v4, mentre `queue_ready_preflight_ok_1p1x` contiene ancora le v2 dei tre Sauce Walka. La directory ha payload originali, v2, v3 clip-only e v4 verbatim: facile rilanciare una versione vecchia o certificare quella sbagliata.

[Indice della wave](00-INDEX.md) · Correlati: [VS-17](VS-17-finalizzatore-locale-ufficiale.md), [VS-19](VS-19-consegna-drive-ricevuta.md), [VS-16](VS-16-gate-preflight-unico-fan-out.md)

## Problema ed evidenza verificata

`GOAL-MANIFEST.json` è scritto a mano (`updated_at: 2026-12-22T13:21:40Z`) e mescola:

- `delivered` con slug `v4` per Sauce 01;
- `queue_ready_preflight_ok_1p1x` con slug `v2` per Sauce 01/02/03;
- quattro generazioni di payload per episodio.

Non esiste un concetto di "revisione attiva": il manifest dice cosa è stato consegnato, ma non quale payload è autorizzato a essere rilanciato.

## Soluzione passo per passo

1. **Introdurre lo schema per episodio** nel manifest, senza eliminare lo storico:
   ```json
   {
     "episode": "sauce-walka-upd-02",
     "active_revision": "v4",
     "payload_sha256": "...",
     "status": "RENDERING",
     "job_id": "job_1797945702701652401_5f2ffecc",
     "delivery_status": "PENDING"
   }
   ```
   `payload_sha256` è calcolato sul file canonicale, non sul nome. Le revisioni storiche restano in `revisions[]` con `superseded_by`.
2. **Una sola revisione attiva per episodio**: il preflight (VS-16) rifiuta il submit se il payload passato non corrisponde ad `active_revision.payload_sha256`. Non basta un controllo di naming.
3. **Generare il manifest dagli eventi del job**:
   - `JOB_SUBMITTED` → `status=RUNNING`, `job_id`;
   - `FINAL_PLAN_READY` (VS-18) → `plan_sha256`;
   - `DeliveryReceipt` (VS-19) → `delivery_status=DELIVERED` e ID Drive.
   Nessuna scrittura manuale: il file è un derivato dei fatti, non una fonte.
4. **Riconciliare lo stato attuale** prima di attivare l'automazione:
   - aggiornare `queue_ready_preflight_ok_1p1x` alle revisioni veramente attive (v4 per Fredo/Sauce, v2 per Argint/Villa);
   - spostare i payload v2/v3 in `payloads/archive/` o `revisions/` con indice;
   - registrare SHA di tutti i payload in questo ticket per l'audit.
5. **Aggiungere un validatore** `scripts/validate-manifest.sh` (o Go equivalente) che verifica: una sola revisione attiva, SHA del file esistente, coerenza `delivered` ↔ ricevuta, nessun job con `delivery_status=PENDING` oltre il budget. Integrarlo in `make verify-tickets`/CI esistente.
6. **Idempotenza del submit**: `submit-and-poll.sh` deve usare una chiave deterministica derivata da `(episode, active_revision, payload_sha256)` (il pattern `idempotency_key` già in uso). Un rilancio della stessa revisione non crea un secondo job.
7. **Separare coda operativa e archivio**: `queue_ready_preflight_ok_1p1x` contiene solo revisioni attive e preflight-passate; le storiche sono consultabili ma non submit-tabili. Il validatore applica la regola.
8. **Aggiornare i report** `REPORT_*.md` per citare la revisione attiva e il payload SHA invece del solo slug: è la prova che il video consegnato corrisponde al piano certificato.

## Test da aggiungere

- `manifest_active_revision_test.go`: due revisioni per episodio → una sola attiva; SHA diverso → rifiuto.
- `manifest_event_feed_test.go`: eventi job → manifest derivato identico a quello atteso.
- `manifest_validator_test.go`: coda con v2 mentre attiva è v4 → errore.
- `submit_idempotency_test.go`: due submit stessa revisione → un job.

```bash
cd refactored
python3 -m json.tool ops/jobs/goal_batch_20261221/GOAL-MANIFEST.json >/dev/null
go test ./internal/capabilities/scripts -run 'Manifest|Revision|Idempotency' -count=1
bash scripts/ci/check-tickets.sh
```

## Criteri di chiusura

- [ ] Manifest con `active_revision` e `payload_sha256` per ogni episodio.
- [ ] Coda pulita: zero v2 per Sauce, zero revisioni duplicate attive.
- [ ] Manifest generato da eventi, non a mano.
- [ ] Validatore in CI e submit idempotente per revisione.
- [ ] SHA di tutti i payload registrati nel ticket.

## Non fare

- Non cancellare i payload storici: servono per audit e per recuperare artefatti (VS-05).
- Non usare il nome file come chiave di revisione: il contenuto può cambiare con lo stesso nome.
- Non far aggiornare il manifest dal watcher legacy: deve farlo il finalizzatore ufficiale tramite ricevuta.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `scripts/validate-goal-manifest.py` rifiuta slug duplicati, revisioni attive multiple, COMPLETED con coda non vuota e payload mancanti; manifest attuale già pulito (12 delivered, 0 queued).

**Verifica eseguita:** `python3 scripts/validate-goal-manifest.py ops/jobs/goal_batch_20261221/GOAL-MANIFEST.json` → OK; manifest sintetico difettoso → exit 1.

**Resta per la chiusura:** Il generatore di revisioni usa il validator a ogni nuovo manifest, non solo una verifica manuale a posteriori.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Il generatore di revisioni usa il validator a ogni nuovo manifest, non solo una verifica manuale a posteriori.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
