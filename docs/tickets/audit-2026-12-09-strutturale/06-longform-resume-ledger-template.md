# 06 — Longform: resume per scena, prepare pre-audio, contratto durata, ledger

**Data:** 2026-12-09
**Priorità:** P1 (un longform da 71 scene non deve ripartire da zero)
**Copre:** B2 (resume per scena), B6 (prepare plan-independent), C4 (template e
contratti editoriali), C5 (ledger per deliverable)
**Area:** `internal/app/modules/script/scene_text_generator.go`,
`internal/capabilities/scripts/payloadcheck/`,
`internal/kernel/script/`, `internal/platform/sqlite/jobs/preparation_claim_snapshots.go`,
`internal/platform/observability/`
**Stato:** primitive presenti; il lavoro è comporle, non riscriverle.

---

## 1. B2 — Retry della singola scena

### 1.1 Il fatto misurato

Job da 71 scene: il primo tentativo si è fermato dopo 64 scene perché un
paragrafo dell'epilogo non rispettava il minimo di parole. Il retry ha rifatto
il lavoro delle 64 scene valide.

### 1.2 Cosa esiste già

| Primitive | Dove |
|---|---|
| riparazione di **una** scena nei limiti | `SceneTextGenerator.RepairSceneTextWithinBounds` |
| beat multipli per un segmento lungo | `script_params.auto_beats`, `PlanBeats`, `segmentBeats` |
| checkpoint/resume per fase | `job_checkpoints` (kill-test certificato il 2026-12-07) |
| tetto di 220 parole per i modelli piccoli | `payloadcheck` (`SEGMENT_TARGET_TOO_LARGE`) |

Quindi non serve un nuovo generatore: serve che il fallimento di **una** scena
non invalidi le altre.

### 1.3 Regola di invalidazione

La chiave di una scena deve includere le sue dipendenze semantiche, non solo il
testo:

```text
scene_key = hash(
    scene_id,
    target_words,
    language,
    model_id,
    prompt_template_version,
    upstream_context_hash      # solo il contesto che la scena legge davvero
)
```

- Se cambia una scena **precedente** da cui questa dipende, la scena si
  invalida.
- Se cambia una scena **non correlata**, non si invalida nulla.
- Non si conserva testo incompatibile per ottenere un cache hit: un video
  incoerente costa più di una rigenerazione.

### 1.4 Procedura

1. Al fallimento di una scena, classificare: `too_short`, `too_long`,
   `contract_violation`, `provider_error`.
2. `too_short`/`too_long` → `RepairSceneTextWithinBounds` su **quella** scena,
   con il minimo/massimo già noti.
3. `provider_error` → retry con backoff, senza toccare le altre scene.
4. Solo se la riparazione fallisce N volte, marcare la scena come
   `needs_regeneration` e propagare l'invalidazione ai soli dipendenti.
5. Il resume riparte dalla prima scena non valida, non dall'inizio.

### 1.5 Test

| Test | Atteso |
|---|---|
| 64 valide + 1 corta | 1 sola chiamata LLM, 64 hit |
| scena 10 cambiata, scena 11 dipendente | 10 e 11 rigenerate, 12+ hit |
| scena 10 cambiata, scena 40 indipendente | solo 10 rigenerata |
| provider error su 1 scena | retry della sola scena, nessun `force_refresh` |

---

## 2. B6 — Prepare indipendente dall'audio

### 2.1 Il fatto

L'handoff pre-audio misurato era 86,6 s: diverse preparazioni che non dipendono
dall'audio finale lo aspettano.

### 2.2 Cosa può partire prima

| Unità | Dipende dall'audio? | Può partire prima |
|---|---|---|
| prefetch delle clip già selezionate | no | sì |
| certificazione di asset immutabili | no | sì |
| riscaldamento CAS | no | sì |
| finestre di durata basate sul parlato | **sì** | no |
| burn-in dei sottotitoli narrati | **sì** (testo TTS) | no |
| assemblaggio finale | **sì** | no |

### 2.3 Come, senza un nuovo DAG engine

Lo scheduler esiste già: `preparation_claim_snapshots` ha
`speculative_work_ms`, `queue_wait_ms`, `queue_position_at_plan`. Le unità
indipendenti vanno marcate come `speculative` e ammesse prima del sigillo
dell'audio; il join finale attende solo le dipendenze mancanti.

Criterio: `handoff_pre_audio_ms` misurato su un longform nuovo, con la stessa
definizione del valore 86,6 s. Senza la misura, il ticket non si chiude.

---

## 3. C4 — Contratto durata e template longform

### 3.1 Cosa esiste

`payloadcheck` già rifiuta:

| Codice | Significato |
|---|---|
| `DURATION_CONTRACT_INCOMPLETE` | `min_duration_ms` senza `max_duration_ms` (o viceversa) |
| `DURATION_CONTRACT_IMPOSSIBLE` | `max < min` |
| `DURATION_CONTRACT_MISSING` | segmento narrato con `duration_ms` ma nessun contratto globale |

`duration_estimate.go` stima la durata da testo/rate e finestre fisse, e il
preflight la confronta con il contratto.

### 3.2 Cosa manca

Il contratto deve essere **propagato** dal payload fino alla timeline e al
receipt, senza degradarsi in un retry. Oggi un retry può ricostruire il piano
senza il contratto e produrre un video fuori banda che nessuno confronta.

Procedura:

1. `min_duration_ms`/`max_duration_ms` entrano nel fingerprint del piano.
2. Il receipt finale dichiara `duration_ms` **e** il contratto usato.
3. Un output fuori banda produce `DURATION_BUDGET_SHORTFALL` /
   `DURATION_BUDGET_OVERFLOW` con i due numeri, non un warning.
4. Il retry eredita il contratto dal job, non dal payload rigenerato.

### 3.3 Template longform

Per 5.700 parole non si alza il tetto di 220: si struttura.

```text
outline (budget totale)
  capitolo 1..6 → 950 parole ciascuno
    beat 1..5 → ~190 parole
```

`auto_beats` fa già questo per un segmento; il template aggiunge il piano
editoriale comune e l'ordine delle dipendenze. I capitoli indipendenti possono
procedere in parallelo; quelli con dipendenza narrativa restano in ordine.

Per i raccordi da 15–35 parole (formato Garlasco) il contesto va ridotto: non
serve inviare tutte le trascrizioni a ogni richiesta.

---

## 4. C5 — Ledger per deliverable

Un job può produrre più deliverable (video, audio, sottotitoli, pubblicazione).
Il conteggio per job nasconde i buchi.

| Fatto da registrare | Dove |
|---|---|
| deliverable atteso | piano del job |
| deliverable prodotto | `run_observability.children_json` / artifact record |
| deliverable pubblicato | `delivery_status` + id esterno |
| deliverable mancante | differenza fra atteso e prodotto, con motivo |

Criterio: per un batch di N video, il ledger riporta N righe con stato
`rendered`/`published`/`missing`, e nessun job è "SUCCEEDED" con un deliverable
mancante.

---

## 5. Criteri di accettazione

- [ ] Retry di una scena: una sola chiamata LLM, le altre in cache (test).
- [ ] Invalidazione selettiva dei dipendenti (test).
- [ ] `force_refresh` non usato nei retry (grep sul payload + test).
- [ ] `handoff_pre_audio_ms` misurato e ridotto su un longform reale.
- [ ] Contratto durata nel fingerprint e nel receipt; fuori banda = errore.
- [ ] Template longform con capitoli/beat e budget di parole.
- [ ] Ledger per deliverable con stato per ciascuno.

## 6. Rischi

- **Cache semantica sbagliata**: conservare una scena dopo che il contesto è
  cambiato produce un video incoerente.
- **Parallelismo dei capitoli**: se due capitoli condividono un fatto, l'ordine
  conta; il piano deve dichiararlo.
- **Contratto non propagato**: il retry è il punto in cui si perde.
