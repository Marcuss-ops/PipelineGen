# 06 — `remote_final_job` 12.198 s con 0 operation nell'86% dei run; `scene_analysis` al 63% non attribuita

**Data:** 2026-12-07 (UTC)
**Priorità:** P2 — l'audit Lean non può misurare ciò che non è registrato
**Area:** `refactored/internal/capabilities/scripts/runner/execution.go:501`
(handoff), `stage_timing.go` (`scene_analysis`),
`internal/platform/ollama/generate.go:365` (operation `generate`)
**Spreco:** Potenziale inutilizzato (telemetria) + Attese non attribuite
**Stato:** FIX DISTRIBUITO — verifica live pendente (richiede una run nuova)
**Impatto misurato:** 105 run `remote_final_job` = 12.198 s cumulati, **90 run
senza una sola operation**; in una run, 92 s su 146 s di `scene_analysis` non
hanno una operation che li spieghi.

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Potenziale inutilizzato + Attese non attribuite |
| Frequenza | `remote_final_job`: 90 run su 105 senza operation; `scene_analysis`: 63% non attribuita |
| Tempo cumulato | 12.198 s di handoff (105 run); 92 s per run non attribuiti in `scene_analysis` |
| Impatto critical path | è il secondo contributo della run e non si può scomporre |
| Eliminabile completamente? | no, ma il buco di misura sì |
| Riutilizzabile? | sì: i tempi esistono già nel receipt del final job |
| Parallelizzabile? | n/a (misura) |
| Dipendenze | receipt final job, client Ollama, RunReport |
| Sforzo | M (proiezione operation + propagazione recorder + test di copertura) |
| Risparmio atteso | contabilità LLM/token e handoff; abilita le ottimizzazioni delle domande 1–50 |

## Sintomo

Le due fasi più costose dopo il voiceover sono opache:

| Stage | Run | Somma durata | Run con 0 operation |
|---|---|---|---|
| `remote_final_job` | 105 | **12.198 s** | **90 (85,7%)** |
| `scene_analysis` | 80 | 7.287 s | 0 (ma parzialmente attribuita) |
| `overlay_render` | 139 | 3.797 s | 98 (probabilmente run storiche; nella run del 15:14 è coperta) |

Esempio, run `ccfa656e` (`run_1796656448716963482_6891ce483341`, 492 s):

```
stage remote_final_job : 105.173 ms   operations: 0
stage scene_analysis   : 146.646 ms   operations: resolve 54.356 + extract 13 ms
stage overlay_render   : 108.284 ms   operations: 535.061 ms (43 render in parallelo)
```

Nella stessa run **non esiste alcuna operation `ollama/generate`**, benché
`OperationGenerate` sia registrata in `internal/platform/ollama/generate.go:365`
e la generazione del testo sia la fase che precede il TTS.

## Evidenza misurata

```sql
-- remote_final_job: 90 run su 105 non hanno operation
select count(*), sum(duration_ms)/1000,
       sum(case when (select count(*) from run_operation_observations o
                       where o.run_id=s.run_id and o.stage=s.name)=0
                then 1 else 0 end)
  from run_stage_observations s where s.name='remote_final_job';
-- 105 | 12198 | 90

-- scene_analysis non attribuita
select s.duration_ms, (select coalesce(sum(o.duration_ms),0)
                         from run_operation_observations o
                        where o.run_id=s.run_id and o.stage=s.name)
  from run_stage_observations s
 where s.run_id='run_1796656448716963482_6891ce483341' and s.name='scene_analysis';
-- 146646 | 54369
```

Il 63% (92 s) della fase non è spiegato da nessuna operation; in un'altra run
(`3386dd6535e2`) la quota non attribuita è 55.423 ms su 108.632 ms (51%).

## Perché conta

- **Domanda 21–30 dell'audit** (“quante chiamate LLM per video, quanti token,
  quanto tempo in prompt evaluation”): senza una operation per chiamata LLM la
  risposta non esiste. Oggi si può solo dire che `scene_analysis` impiega 108–266 s.
- **Domanda 4** (“qual è il critical path”): 105 s di handoff remoto non
  attribuiti sono il secondo contributo della run e non si possono scomporre in
  preparazione/upload/attesa/download.
- **Domanda 137/139** (“quanto lavoro si perde in un retry”): la fase remota non
  espone dove si trovava il lavoro quando è caduta.

## Causa radice (ipotesi verificate sul codice)

1. **Il final job remoto riporta i tempi nel receipt, non nelle operation.**
   `execution.go:501` registra solo la `join_barrier`; il dettaglio handoff,
   attesa, download e finalize vive nel `timing` del risultato del final job
   (visibile in r17b) e non viene proiettato in `run_operation_observations`.
2. **La generazione scena è misurata come stage, non come chiamata.** Il client
   Ollama misura `generate` solo se il `ctx` che riceve porta il recorder della
   run; le chiamate della generazione scena partono da un contesto di fan-out che
   non lo porta (nella run non c'è traccia di `component=ollama`).
3. **Nessun test di copertura**: niente verifica che la somma delle operation di
   una stage sia ≥ una soglia della durata della stage, quindi il buco è
   invisibile.

## Soluzione

1. **Proiettare il receipt del final job** in operation tipizzate già esistenti
   (`prepare`, `upload`, `wait`, `download`, `finalize`) sotto
   `remote_final_job`, usando lo stesso `run_id` del job. r17b dimostra che i
   dati esistono: il problema è solo dove finiscono.
2. **Propagare il recorder alle chiamate LLM** di generazione scena, così ogni
   chiamata produce `ollama/generate` con modello, token e durata.
3. **Test di copertura per stage**: per le stage del critical path
   (`scene_analysis`, `voiceover`, `overlay_render`, `remote_final_job`),
   fallire il test se la somma delle operation è < 50% della durata (esclusi i
   casi di attesa pura, che vanno comunque registrati come `join_barrier`).
4. **Report**: aggiungere al RunReport la quota “non attribuita per stage”, così
   il buco si vede invece di essere implicito.

## Criteri di accettazione

- Una run nuova: `remote_final_job` ha ≥ 4 operation tipizzate e la loro somma
  copre ≥ 80% della stage.
- `scene_analysis`: presenti `ollama/generate` (o il provider effettivo) con
  numero di chiamate e token; quota non attribuita < 20%.
- Il RunReport espone `unattributed_ms` per stage.

## Verifica

```bash
sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select s.name, s.duration_ms,
         (select coalesce(sum(o.duration_ms),0) from run_operation_observations o
           where o.run_id=s.run_id and o.stage=s.name) ops_ms
    from run_stage_observations s where s.run_id='<run nuovo>'
   order by s.duration_ms desc limit 8;"
```

## Rischi

- L'instrumentazione aggiunge righe SQLite per chiamata LLM: va misurato il
  volume (6 scene × N chunk) e campionato se necessario.
- La proiezione del receipt non deve duplicare le operation già registrate dal
  worker remoto: deduplicare per nome.

## Esecuzione (2026-12-07 18:40–18:52 UTC)

Implementata la proiezione del receipt in operation, il pezzo che rendeva
`remote_final_job` opaco:

- `recordFinalJobTimingOperations` (`internal/capabilities/scripts/runner_lifecycle.go`)
  emette, sotto lo stage canonico `remote_final_job`, una operation per ogni fase
  **misurata** (> 0): `handoff`, `payload`, `prepare`, `queue`, `execution`,
  `wait`, `artifact_download` (con `bytes`). Le fasi non riportate dal Master non
  vengono inventate.
- la proiezione avviene solo su receipt terminale, dentro `settleFinalJob`, e non
  ri-temporizza nulla: usa i millisecondi già presenti nel receipt.
- test `TestRecordFinalJobTimingOperations` + `…NilTiming`
  (`final_job_timing_observability_test.go`): 5 operation per 5 fasi misurate,
  0 per le fasi assenti. → **ok**.
- distribuito con il riavvio delle 18:52.

## Prova live (2026-12-07 19:12–19:18 UTC)

Run `job_1796670757384889684_62f35900`, stage `remote_final_job` terminale (il job
è poi fallito sul renderer remoto con `PACKET_COPY_FAILED`):

| Operation | Durata |
|---|---|
| `final_job.handoff` | 81.805 ms |
| `final_job.payload` | 80.070 ms |
| `final_job.wait` | 40.756 ms |
| `final_job.queue` | 23.000 ms |
| `final_job.prepare` | 980 ms |
| **stage** | **123.944 ms** |

**5 operation** (criterio ≥ 4) e somma 226.611 ms sulla stage da 123.944 ms:
quota nominale **183%**. Le fasi `handoff` e `payload` sono annidate (l'handoff
include il tempo di caricamento del payload), quindi la somma supera la stage: la
copertura richiesta (≥ 80%) è soddisfatta, ma il dato va letto come fasi
sovrapposte, non additive.

## Stato

**PARZIALE — `remote_final_job` CHIUSO**: 5 operation tipizzate su una run reale,
copertura ≥ 80%, nessuna fase inventata. Restano aperti, come dichiarato sopra:
la contabilità `ollama/generate` in `scene_analysis` (richiede di propagare il
recorder al fan-out della generazione scena) e `unattributed_ms` nel RunReport.
