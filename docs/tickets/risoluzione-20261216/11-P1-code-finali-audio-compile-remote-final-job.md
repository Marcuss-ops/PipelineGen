# 11 — [P1] Code finali: `audio_compile` 100–262 s/ep e `remote_final_job` 150–326 s/ep

**Data:** 2026-12-16
**Stato:** APERTO
**Area:** `BrainRust/pipelinegen-muscles/src/render_audio_execution.rs` (+ `internal/capabilities/scripts/runner_phase_audio.go`, `internal/capabilities/scripts/runner_lifecycle.go`)
**Ticket master:** [perf-max-speed-audit-20261216/07](../perf-max-speed-audit-20261216/07-P1-estrazione-youtube-drive-sync-e-audio-compile-133s.md) — qui i passi di build/test/chiusura per le due voci.

## Evidenza 16/12 (pre-deploy)

- Sui 6 episodi Garlasco/Malanga riusciti: `audio_compile` **100–262 s/episodio**; 17 run totali, media 132 s (max 262 s); dentro `audio_render`: `mix` ~132,6 s e `aac_encode` ~132,6 s medi.
- `remote_final_job` **150–326 s/episodio**; 21 run totali, media 136 s; decomposition tipica dal log "remote final job completed": `queue_ms` ~2.000, `execution_ms` ~40.000, `handoff_ms` ~18.394, `wait_ms` ~41.669, `polls` **36**; il resto è download artefatti.
- Causa `audio_compile` (già individuata nel ticket 07, riga 121–151 di `render_audio_execution.rs`): `linear_plan()` restituisce `false` appena c'è una traccia BGM sovrapposta alle clip; il fallback `STEM_FANOUT=4` crea 4 `adelay` da 40 minuti di PCM f32le su altrettante FIFO e un 5° ffmpeg ricodifica AAC.
- Causa `remote_final_job`: il worker attende il risultato del final job remoto con polling a intervalli brevi (36 poll in 42 s di attesa); `handoff_ms` e attesa di coda si sommano al wall dell'episodio.

## Soluzione passo-passo — A: `audio_compile` da 133 s a < 10 s

1. Leggi `BrainRust/pipelinegen-muscles/src/render_audio_execution.rs:100-200` e conferma il piano: partiziona `chains` in `foreground_chains` (voiceover + audio clip, non sovrapposte) e `background_chains` (BGM/bed).
2. Implementa:
   - foreground: sequenza lineare con `concat=n=K:v=0:a=1` e gap `anullsrc=d=<gap>` tra segmenti (niente `adelay` da 40 min);
   - background: singolo `amix=inputs=2:duration=first:normalize=0` (+ ducking/limiter esistenti) e una sola codifica AAC;
   - scegli il ramo in `linear_plan`/`render` senza cambiare il contratto output (stesso sample rate, canali, durata campione, loudness target).
3. Test parity prima/dopo su una configurazione reale (2–3 clip + voiceover + BGM):
   - `ffprobe` durata/sample rate/canali identici;
   - loudness `ffmpeg -af loudnorm=print_format=json` entro ±0,1 LU;
   - hash/durata del file AAC allineati (se l'encoder è deterministico) o confronto RMS;
   - `cargo test -p pipelinegen-muscles` (o nome crate effettivo in `BrainRust/Cargo.toml`).
4. Build e deploy:
   ```bash
   cd BrainRust
   cargo build --release -p pipelinegen-muscles
   # installa il binario dove lo usa il worker (vedi check-media-deploy.sh / scripts/systemd)
   scripts/check-media-deploy.sh 2>/dev/null || true
   ```
   Riavvia il worker/processo che usa `pipelinegen-muscles` a coda vuota (vedi `Makefile`/systemd del servizio media). Verifica `ps aux | grep pipelinegen-muscles` (erano 15 processi residenti: controlla pool size/idle reaper).
5. Verifica su un episodio reale: `run_operation_observations` `audio_render` da ~133 s a **< 15 s**; `audio_compile` stage < 30 s (incluso probe/hash); nessuna regressione `COMPILING_AUDIO_FAILED` o `DURATION_SHORTFALL_AT_RUNTIME`.

## Soluzione passo-passo — B: `remote_final_job` da 150–326 s a < 120 s

1. Prima misura la decomposizione esatta dall'ultimo episodio:
   ```bash
   sqlite3 -readonly data/observability/api_requests.db.sqlite <<'SQL'
   select o.operation, count(*), round(avg(o.duration_ms)), round(max(o.duration_ms))
   from run_operation_observations o join run_observability r on r.run_id=o.run_id
   where r.job_id='job_1797437384822760420_30ad5425' and o.stage='remote_final_job'
   group by o.operation;
   SQL
   grep -h "remote final job completed" <journal pipelinegen> | tail -3
   ```
   Isola quanto pesa ognuno: `queue_ms`, `execution_ms`, `handoff_ms`, `wait_ms`, `polls`, `artifact_download_ms`.
2. Interventi in ordine di impatto:
   - **Polling → long-poll/notifica:** sostituire i 36 poll ravvicinati con long-poll `/status` o callback dal Master al worker (stessa soluzione del ticket 05 `GET /api/jobs/:id/status`), così `wait_ms` si riduce al solo tempo di esecuzione reale; in alternativa alza l'intervallo di poll con backoff (2 s → 5 s) e riduci `polls`.
   - **Handoff (18 s):** verificare se il pacchetto passato al Master (JSON + artefatti) è serializzato su disco/HTTP in un colpo unico; spostare il trasferimento su upload diretto/content-addressed o riusare il CAS già presente.
   - **Coda (2 s) e execution (40 s):** se `execution_ms` include l'attesa della GPU, senza render 3 corsie (ticket 02) il final job parte dopo; verifica che il final job abbia priorità nella coda worker o riservi uno slot.
3. Aggiungi test sul calcolo del timing (unità) e un test di integrazione col fake Master per il nuovo meccanismo di attesa.
4. Verifica dopo il deploy: `polls` ≤ 5, `wait_ms` < 10.000, `remote_final_job` < 120 s sullo stesso episodio; nessun timeout/lease scaduto.

## Rollback

- Rust: tieni il binario precedente e ripristinalo se `cargo test`/parity fallisce o se compare un errore audio su canary; riavvia il worker.
- Go: revert del commit e deploy pulito; il final job torna al polling precedente.

## Criteri di chiusura

- [ ] `audio_render` < 15 s sull'episodio reale con parity ffprobe/LUFS documentata.
- [ ] `remote_final_job` con `wait_ms`/`polls` ridotti e decomposizione misurata prima/dopo.
- [ ] Nessun nuovo errore `COMPILING_AUDIO_FAILED`, `DURATION_SHORTFALL_AT_RUNTIME` o timeout final job.
