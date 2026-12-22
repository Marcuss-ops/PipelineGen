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

- [x] Manifest con `active_revision` e `payload_sha256` per ogni episodio.
- [x] Coda pulita: zero v2 per Sauce, zero revisioni duplicate attive.
- [ ] Manifest generato da eventi, non a mano.
- [x] Validatore in CI e submit idempotente per revisione.
- [x] SHA di tutti i payload registrati nel ticket.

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

**Manca per la chiusura:** il manifest deve essere generato dagli eventi del job (`JOB_SUBMITTED`, `FINAL_PLAN_READY`, `DeliveryReceipt`), non riconciliato a mano. Criteri 1, 2, 4 e 5 sono ora soddisfatti; vedi «Aggiornamento 22/12 16:35 UTC».

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.

## Aggiornamento 22/12 16:35 UTC

**Completato:** `scripts/validate-goal-manifest.py` ora valida anche le voci `delivered` (revisione coerente con lo slug, payload esistente e SHA corrispondente), non solo la coda; il self-test sintetico `scripts/tests/validate-goal-manifest_test.sh` è collegato a `make verify-tickets`. `bash scripts/tests/submit-and-poll_test.sh` → PASS per l’idempotenza del submit.

**Comandi verificati:** `bash scripts/tests/validate-goal-manifest_test.sh` → 3 check PASS; `python3 scripts/validate-goal-manifest.py ops/jobs/goal_batch_20261221/GOAL-MANIFEST.json` → OK (12 delivered, 0 queued); `go test ./internal/capabilities/scripts -run 'Manifest|Revision|Idempotency' -count=1` → OK.

**Resta aperto:** il manifest è ancora riconciliato da `scripts/reconcile-goal-manifest.py`, non derivato dagli eventi del job. Serve il generatore event-driven prima di chiudere il ticket.

### Registro SHA payload (criterio 5)

| Slug | Revisione | Payload | SHA-256 |
|---|---|---|---|
| `villa-milano-01-v34` | `v34` | `villa-milano-01-rapina-barbieri-v34-1p1x.generate.json` | `a12de057312178d19f4f6c3919299605b9c8aeb2fd193fb85eb5f27ae7bc0c13` |
| `villa-milano-02-v2` | `v2` | `villa-milano-02-longform-v2.generate.json` | `46bf58ae50057b6997f84bfb0c24a667fed0f82a5f42e797983cbd58dc0dd3d1` |
| `villa-milano-03-v2` | `v2` | `villa-milano-03-indagini-v2.generate.json` | `21415341fad1c27157f7234e278d71c2b8bbd26430dd609daac77a0e64d1a2fe` |
| `argint-01-v20` | `v20` | `argint-01-ricostruzione-indagine-v20.generate.json` | `41367432d6fc32833d8383df54bd2253534a33b5325933f626c63356bacc8a1d` |
| `argint-02-v2` | `v2` | `argint-02-via-dezza-500-euro-v2.generate.json` | `38538e826002ec2a70f8e4525672700ba1fac880e47ca687401e266d4dfae72d` |
| `argint-03-v2` | `v2` | `argint-03-memoriale-bande-punti-aperti-v2.generate.json` | `ff6e6c8bffaab522befc5a3848391ffa3e19a6cee11ae546ff0b6d4f2ef37933` |
| `boosie-fredo-01-v4` | `v4` | `boosie-fredo-01-verbatim-bgm5-1p1x-v4.generate.json` | `e20fdd5eca92bf5ff18ba56abb2dd9881a22dc3b5811f505507d206b41590f0b` |
| `boosie-fredo-02-v4` | `v4` | `boosie-fredo-02-verbatim-bgm2-1p1x-v4.generate.json` | `28f8fb7512d51ebf34a0c28898f260ac283eb3733d423d967a2eecd9785a949e` |
| `sauce-walka-upd-01-v4` | `v4` | `sauce-walka-upd-01-verbatim-bgm1-1p1x-v4.generate.json` | `75279b48f342d23d0d0f2b4455033fcc2ec024a8a8b6e1f993fb1207dada48fe` |
| `sauce-walka-upd-02-v4` | `v4` | `sauce-walka-upd-02-verbatim-bgm3-1p1x-v4.generate.json` | `99950f04cf148c62587d451c78580304eda9839b56abbd1a0158366af877733e` |
| `sauce-walka-upd-03-v4` | `v4` | `sauce-walka-upd-03-verbatim-bgm4-1p1x-v4.generate.json` | `2abaed85728d5522112a85c64b8523ba046657146b8da5a477cfa3302ebadf06` |
| `subway-attack-01-v19-no-subs` | `v19` | `subway-attack-01-jacky-liang-v19.generate.json` | `d013477b0d68b25d56abcc7ef2c69180a6a516ca8f4a93b23b5136bec1307323` |

---

## Completamento offline — 22/12 16:35 UTC

**Completato:** `GOAL-MANIFEST.json` ora ha `active_revision`, `payload` e `payload_sha256` per tutti i 12 episodi consegnati; la coda resta vuota. `scripts/reconcile-goal-manifest.py` è il ponte audit esplicito (slug sconosciuto = hard failure), e `scripts/validate-goal-manifest.py` ora verifica anche i delivered e rifiuta una coda con revisione diversa da quella attiva consegnata. Il validator è agganciato a `make verify-tickets` → `verify-foundation` → `make verify-main`.

**Comandi eseguiti:**

```bash
python3 scripts/reconcile-goal-manifest.py
python3 scripts/validate-goal-manifest.py ops/jobs/goal_batch_20261221/GOAL-MANIFEST.json   # OK 12 delivered, 0 queued
python3 scripts/validate-goal-manifest.py .cache/bad-manifest.json                         # exit 1: SHA mismatch + coda v2 vs attiva v4
make verify-tickets                                                                        # OK 19 file + manifest valido + selftest 3/3
bash scripts/tests/validate-goal-manifest_test.sh                                            # 3 controlli PASS
```

**SHA dei payload canonici registrati:**

| Episodio | Revisione | payload_sha256 |
|---|---|---|
| villa-milano-01 | v34 | `a12de057312178d19f4f6c3919299605b9c8aeb2fd193fb85eb5f27ae7bc0c13` |
| villa-milano-02 | v2 | `46bf58ae50057b6997f84bfb0c24a667fed0f82a5f42e797983cbd58dc0dd3d1` |
| villa-milano-03 | v2 | `21415341fad1c27157f7234e278d71c2b8bbd26430dd609daac77a0e64d1a2fe` |
| argint-01 | v20 | `41367432d6fc32833d8383df54bd2253534a33b5325933f626c63356bacc8a1d` |
| argint-02 | v2 | `38538e826002ec2a70f8e4525672700ba1fac880e47ca687401e266d4dfae72d` |
| argint-03 | v2 | `ff6e6c8bffaab522befc5a3848391ffa3e19a6cee11ae546ff0b6d4f2ef37933` |
| boosie-fredo-01 | v4 | `e20fdd5eca92bf5ff18ba56abb2dd9881a22dc3b5811f505507d206b41590f0b` |
| boosie-fredo-02 | v4 | `28f8fb7512d51ebf34a0c28898f260ac283eb3733d423d967a2eecd9785a949e` |
| sauce-walka-upd-01 | v4 | `75279b48f342d23d0d0f2b4455033fcc2ec024a8a8b6e1f993fb1207dada48fe` |
| sauce-walka-upd-02 | v4 | `99950f04cf148c62587d451c78580304eda9839b56abbd1a0158366af877733e` |
| sauce-walka-upd-03 | v4 | `2abaed85728d5522112a85c64b8523ba046657146b8da5a477cfa3302ebadf06` |
| subway-attack-01 | v19 | `d013477b0d68b25d56abcc7ef2c69180a6a516ca8f4a93b23b5136bec1307323` |

**Resta per la chiusura live:** il generatore event-driven (`JOB_SUBMITTED` → `FINAL_PLAN_READY` → `DeliveryReceipt`) deve scrivere il manifest e usare questo validator prima di ogni scrittura. La riconciliazione manuale qui sopra è audit, non automazione: finché non è sostituita, il ticket resta PRONTO e non CHIUSO.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
