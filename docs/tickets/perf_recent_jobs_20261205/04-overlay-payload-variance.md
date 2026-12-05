# Payload/encode overlay: il render lungo è encode, bounded a 2 lane

**Status:** ACCEPTED (misurato; richiede A/B live per cambiare)
**Priority:** P1 (fase più grande: 43–57% del wall)
**Area:** Render / overlay / Chronon
**Observed:** 2026-12-04

## Evidenza

Receipt `result.remote_final_job.timing` (tutti i campi sono misurati, non stimati):

| Job | unità | cache | `payload_ms` | `encode_ms` (somma) | `handoff_ms` | `wait_ms` | `master.execution_ms` |
|---|---:|---:|---:|---:|---:|---:|---:|
| `5e7290f1` Saviano | 38 | 21 (55%) | 58.837 | 126.166 | 59.363 | 62.688 | 51.000 |
| `cf48e287` v10 | 159 | 76 (48%) | 249.297 | 582.066 | 250.258 | 66.811 | 65.000 |
| `aea3a68d` v9 | 169 | 58 (34%) | 629.471 | 1.966.148 | 630.124 | 79.313 | 80.000 |

`handoff_ms ≈ payload_ms` in tutti e tre: il tempo non è attesa del Master, è la
costruzione del payload (encode delle finestre overlay) prima del PREPARE.
`master.execution_ms` è 51–80 s e `wait_ms` 62–79 s: il renderer remoto non è il
collo.

La correlazione con la cache è diretta: 55% di hit → 58 s di payload; 34% di hit
→ 629 s. Ogni punto di hit rate evita una finestra da encodare.

## Perché non è un fix di codice

1. **Il fan-out è a 2 lane per contratto.** `overlay_render_concurrency: 2` in
   `config.yaml` "stays inside RenderingGen's `worker.gpu_lanes=2` domain and
   must be validated for byte-determinism before being raised". Alzare solo il
   valore pipeline non produce più encode: accoda su 2 lane.
2. **Il numero di finestre dipende dal chaining**, che vive in
   `internal/capabilities/overlays/model/chain_coalesce.go` e `planner_input.go`
   — file con modifiche esterne in corso nel working tree. Toccare lì dentro
   significherebbe mescolare due cambi e non poter attribuire il guadagno.
3. **La cache è content-addressed** (`internal/platform/postgres/cliprender/render_cache.go`,
   hit dipende dal contenuto della finestra, quindi un testo riscritto è un miss
   legittimo, non un bug.

## A/B proposto (quando si autorizza un rerun)

Stesso payload, stessa macchina, tre run:

1. baseline (config attuale);
2. `worker.gpu_lanes` 2 → 3 su RenderingGen **e** `overlay_render_concurrency`
   3, con verifica di byte-determinismo (l'hash della finestra deve restare
   identico);
3. chaining più aggressivo (meno finestre), senza toccare le lane.

Metriche da confrontare, già presenti nel receipt: `payload_ms`, `encode_ms`,
`segment_prep.cached/derived`, `execution_ms`. L'esito atteso dal punto 2 è un
calo di `payload_ms` proporzionale solo se la GPU ha headroom (A4000 16 GB,
6,2 GB occupati a host inattivo).

## Vincolo registrato

Nessuna modifica a `config.yaml` in questa wave: cambiare lane senza misura
sposterebbe solo l'attesa, e il ticket richiede un numero prima/dopo.

## Criterio di chiusura (2026-12-05)

**Stato: ACCEPTED — non chiudibile in questa sede.** Il ticket è una leva
misurata, non un difetto di codice: chiuderlo richiede l'A/B autorizzato qui
sotto (stesso payload, stessa macchina, `payload_ms`/`encode_ms` prima e dopo,
byte-determinismo delle finestre). Nessun rerun live è autorizzato in questa
wave, quindi non viene dichiarato né eseguito: un ticket "chiuso" senza il
numero prima/dopo sarebbe una regressione di metodo, non un progresso.

Premesse verificate staticamente sul worktree attuale:

| Premessa | Verifica |
|---|---|
| `overlay_render_concurrency: 2` come limite di contratto | `config.yaml:349` (+ commento che cita `worker.gpu_lanes=2`) |
| Il chaining vive nell'owner del modello overlay | `internal/capabilities/overlays/model/chain_coalesce.go` + `chain_coalesce_helpers.go` (`planner_input.go` non esiste più: riferimento corretto) |
| La cache overlay è content-addressed, oggi in PostgreSQL | `internal/platform/postgres/cliprender/render_cache.go` (non più `renderqueue/overlay_render_cache.go`) |

Correzione applicata: le due citazioni di path nel corpo del ticket puntavano a
file non più esistenti (`renderqueue/overlay_render_cache.go`, `planner_input.go`).
