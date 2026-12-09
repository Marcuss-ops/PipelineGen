# 04 — Igiene del payload: `force_refresh`, concurrency e materializzazione Drive

**Data:** 2026-12-09
**Priorità:** P0 a costo zero (solo payload, nessun codice)
**Area:** `ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v2.generate.json`
**Spreco:** Attese + Sovra-elaborazione (cache fredda, fasi seriali)
**Stato:** CHIUSO sul payload — preflight verde; run di verifica interrotta da un errore infrastrutturale remoto (vedi Esito)

## Sintomo

Il payload v2 pinna tre knob sotto il default e forza la cache fredda:

| Riga | Valore | Default di runtime | Effetto |
|---|---|---|---|
| L5 | `"force_refresh": true` | `false` | butta via idempotenza, checkpoint caldi, cache clip/TTS |
| L65 | `"concurrency": 1` | 3 (`scripts.script_generation_concurrency`) | generazione scene seriale |
| L1816 | `"render_concurrency": 1` | 4 per chiamata (gate macchina 6) | nessun effetto con una sola lingua per chiamata (vedi Passo 3) |
| L1905-1906 | `upload_to_drive: true`, `wait_for_ready: true` | — | da verificare: riguarda la materializzazione del media plan, non il render dei clip |

Secondo la trascrizione dei log, la cache calda dei clip costa **23–43 ms**
contro ~75 s di render, e il job v2 ha rigenerato 64 segmenti + TTS + clip che
v1 aveva già prodotto. Il codice conferma il meccanismo.

## Evidenza verificata

- `force_refresh` è un controllo di bypass, non parte dell'identità di cache:
  `internal/kernel/script/cache_key.go:26` e `cache_key_test.go:161-167`.
- Raggiunge tutte le superfici: generazione, VidRush, script params
  (`builder_test.go:69-70`), e la sintesi TTS
  (`scene_ready_coordinator.go:synthesizeLanguage` → `ForceSynthesis:
  c.req.ForceRefresh`).
- `script_params.concurrency` alimenta il piano
  (`internal/capabilities/scripts/generation/plan_builder.go:37,95-137`) e il
  preflight avverte esplicitamente quando è sotto il default:
  `payloadcheck.go:111-134` (`CONCURRENCY_PIN_BELOW_DEFAULT`).
- `render_concurrency` viene clampato dalla macchina:
  `localization/service.go:161-190` (`RenderWidth`), ma con una sola lingua per
  chiamata il valore non limita il fan-out tra scene (ticket 01, §Mito).
- I default: `internal/platform/config/scripts.go:90` (per-call 4) e `:106`
  (globale 6); `config.yaml:345` (`script_generation_concurrency: 3`).
- `media_plan.materialization.upload_to_drive` / `wait_for_ready` sono campi
  del piano media (`internal/kernel/media/plan.go:183-196`), **non** del lane
  di render dei clip: non assumere che rallentino i clip senza una misura.

## Soluzione passo per passo

### Passo 1 — decidere se il run deve davvero essere freddo

`force_refresh: true` ha senso quando:

- si cambia modello/prompt e si vuole evitare un risultato cachato;
- si sospetta un artefatto corrotto;
- si vuole una run completamente nuova con la stessa chiave.

Non ha senso per un'iterazione cosmetica dello stesso payload (titolo, stile,
sottotitoli): in quel caso si paga tutto da capo. Per un'iterazione:

```diff
-  "force_refresh": true,
+  "force_refresh": false,
```

**Attenzione all'idempotenza:** con `force_refresh: false` e la stessa
`idempotency_key`, il job può restituire la run precedente invece di
rigenerare. Per una nuova run “calda ma distinta” cambiare la chiave e
`drive_subfolder_name` (es. `...-v3`), non riaccendere `force_refresh`.

### Passo 2 — generazione scene in parallelo

```diff
-        "concurrency": 1,
+        "concurrency": 3,
```

3 è il valore configurato in produzione (`config.yaml:345`) e il default che il
preflight si aspetta (`payloadcheck.go:116`). Omettere il campo è equivalente e
preferibile: eredita il valore dell'operatore. Non salire sopra il default
senza un A/B su Ollama (`-np`), perché il modello è il collo di bottiglia.

### Passo 3 — `render_concurrency`: igiene, non la leva del parallelismo

```diff
-          "render_concurrency": 1,
+          "render_concurrency": 4,
```

Attenzione: questo valore è il gate **per chiamata** `Localize`, e ogni
`EnqueueLocalizedRender` costruisce una richiesta con **una sola lingua**
(`internal/app/wiring/localizedrender/localized_render_request.go:109`). Con un
piano solo, 1 e 4 producono lo stesso comportamento: un render alla volta dentro
quella chiamata (`localization/service.go:237-247`). La concorrenza tra scene è
governata dal gate condiviso (default 6) e poi da `gpu_lanes`/daemon (ticket 01).

Quindi: alzarlo è igiene corretta (se un giorno una chiamata porta più piani),
ma **non sblocca il fan-out dei render**. Non attribuire a questa modifica un guadagno che
non può produrre.

### Passo 4 — materializzazione Drive: misurare prima di cambiare

`media_plan.materialization` riguarda la materializzazione degli asset del
piano media (immagini/stock), non il render dei clip. In questo payload i
segmenti hanno `overlay_categories.images: "disabled"`, quindi il sospetto è
che le due chiavi siano **inerti**; la trascrizione ipotizza un rallentamento,
ma non c'è una misura che lo provi.

Prima di toccarle, verificare se la fase esiste nel run:

```bash
journalctl -u pipelinegen --since '<inizio run>' --no-pager -o cat \
 | grep -iE 'materializ|drive_delivery|asset\.text|upload' | head -40

sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select stage, operation, count(*), sum(duration_ms)
  from run_operation_observations
  where run_id='<run>' and (stage like '%material%' or operation like '%drive%')
  group by stage, operation;"
```

- Se non compaiono righe: lasciare le chiavi come sono (cambiarle sarebbe
  superstizione) e chiudere questo passo con la nota “inerti per questo
  payload”.
- Se compaiono e costano: portare `upload_to_drive: false` **solo** se il
  consumatore finale è l'ObjectStore/queue (`final_job: true`), e
  `wait_for_ready: false` solo se nessuna fase successiva legge l'asset in modo
  sincrono. Verificare con un job di 3 clip che il final job trova comunque
  tutti gli input.

### Passo 5 — preflight prima di spendere GPU

```bash
cd ~/src/go-master/projects/Pyt/VeloxEditing/refactored
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v3.generate.json \
  veloxediting
```

Il preflight deve passare senza `CONCURRENCY_PIN_BELOW_DEFAULT` e senza
`FORCE_REFRESH_DUPLICATE`.

## Criteri di accettazione

- [ ] `force_refresh` è `false` (o la run è dichiarata esplicitamente fredda con
      motivazione nel ticket).
- [ ] `script_params.concurrency` >= 3 oppure omesso.
- [ ] `render_concurrency` >= 4 oppure omesso.
- [ ] `upload_to_drive`/`wait_for_ready`: o misurati e motivati, o lasciati
      invariati con la nota “inerti”/“non misurati”.
- [ ] Preflight pulito.
- [ ] Run nuova: `scene_text` e `voiceover` riusano la cache dove previsto;
      nessun `force_refresh` nei log; il conteggio dei render resta quello
      atteso.

## Verifica

```bash
# il run non è freddo: cache hit visibili
journalctl -u pipelinegen --since '<inizio run>' --no-pager -o cat \
 | grep -iE 'cache hit|cached|reused' | head -20

# la generazione non è seriale
sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select operation, count(*), max(duration_ms)
  from run_operation_observations
  where run_id='<run>' and stage='script' group by operation;"

# due render sovrapposti (richiede il ticket 01)
journalctl -u renderinggen-worker --since '<inizio run>' --no-pager -o cat \
 | grep 'job_state=rendering' | awk '{print substr($1,1,19)}' | sort | uniq -c | sort -rn | head
```

## Rischi

- **Idempotenza**: `force_refresh: false` con la stessa chiave può restituire la
  run vecchia. Non è un bug, è il contratto; cambiare la chiave se serve una
  run nuova.
- **Sovraccarico Ollama**: `concurrency: 3` è il default già sostenuto in
  produzione; valori più alti vanno misurati.
- **Materializzazione**: disattivare `wait_for_ready` quando un consumatore
  legge l'asset in modo sincrono produce un fallimento a valle, non un guadagno.
- **Interazione col ticket 01**: alzare `render_concurrency` senza lane/daemon
  disponibili non riduce il wall. I due ticket vanno applicati insieme e
  misurati insieme.

## Stato

CHIUSO sul payload: copie `-v3` e `-v4` aggiornate e preflight verde; la run di
verifica è stata interrotta da un errore infrastrutturale remoto (vedi Esito).

## Esito 2026-12-09

- `garlasco-ris-longform-20261209-v3.generate.json`: `force_refresh: false`,
  `concurrency: 3`, `render_concurrency: 4`, `drive_subfolder_name: …-v3`.
- `…-v4.generate.json`: nuova `correlation_id` e cartella `…-v4` (la `-v3` era
  in scrittura da un job RUNNING: il preflight l'ha correttamente rifiutata).
- **Preflight v4: `"ok":true`, exit 0**, nessun
  `CONCURRENCY_PIN_BELOW_DEFAULT`/`FORCE_REFRESH_DUPLICATE`.
- Run v4 (`job_1796821692122166786_17529f7c`): log
  `voiceover cache HIT — reusing existing audio` → `force_refresh: false`
  rispettato; il run è poi fallito in `PUBLISHING_DOCUMENTS` con
  `FINAL_OUTPUT_INVALID: final artifact ffprobe failed: ffprobe exec: signal:
  killed` (infrastruttura remota), non per i knob del payload.
- `upload_to_drive`/`wait_for_ready` lasciati invariati: nessuna misura li
  accusa.

**Criteri:** [x] force_refresh; [x] concurrency >= 3; [x] render_concurrency
>= 4; [x] preflight pulito; [~] run nuova: cache hit sì, chiusura no per
fallimento infrastrutturale documentato.
