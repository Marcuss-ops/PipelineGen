# Canary di serie, circuit breaker e deploy drenato

Riferimento operativo per il ticket 13 del postmortem 2026-12-15.

## 1. Regola un canarino per serie

Dopo un deploy di codice o per una nuova serie si invia **un solo episodio
canarino** (Ep.01). Gli episodi 02..N si sbloccano solo dopo aver salvato la
certificazione del canarino.

Usare `scripts/submit-series-batch.sh`:

```bash
# Solo il canarino (nessuna certificazione richiesta)
scripts/submit-series-batch.sh ops/jobs/<serie>/payloads <project> --canary-only

# Dopo la certificazione: invia canarino + episodi 02..N
scripts/submit-series-batch.sh ops/jobs/<serie>/payloads <project> \
  --certification ops/jobs/<serie>/canary-certification.json
```

Comportamento:

- il canary è il primo payload con `ep01`/`episode-01`/`canary` nel nome,
  altrimenti il primo in ordine alfabetico;
- con più payload e senza `--certification`, dopo il canary il comando esce con
  codice 3 e blocca gli episodi 02..N;
- `--certification` viene validato **prima** di qualsiasi submit e deve
  contenere:
  - `job_id` non vuoto;
  - `manifest_sha256` e `final_mp4_sha256` (SHA-256 esadecimali, 64 caratteri);
  - `ffprobe.duration_video_s` e `ffprobe.duration_audio_s` numerici > 0;
  - `av_delta_frames` assente oppure con valore assoluto <= 1;
  - `voice_check` uguale a `"passed"` (o `voice_check.passed=true` /
    `voice_profile_check="passed"`);
  - `user_approved: true`.
- Ogni payload viene inviato con
  `scripts/submit-and-poll.sh`, quindi eredita preflight obbligatorio,
  manifest locale e `VELOX_PREFLIGHT_ONLY=1`.

Esempio di certificazione:

```json
{
  "job_id": "job_...",
  "episode_id": "ep01",
  "manifest_sha256": "<64 hex>",
  "final_mp4_sha256": "<64 hex>",
  "ffprobe": {"duration_video_s": 2380.0, "duration_audio_s": 2380.0},
  "av_delta_frames": 0,
  "voice_check": "passed",
  "user_approved": true
}
```

## 2. Circuit breaker e riepilogo certificato

`scripts/submit-and-poll.sh`:

- esegue sempre `/api/script/preflight` e rifiuta un server con
  `git_dirty: true` o revisione non attribuibile;
- registra i fallimenti terminali deterministici (`error.class` deterministico
  o codici noti come `DURATION_SHORTFALL_AT_RUNTIME`,
  `SOURCE_WINDOW_BEYOND_ASSET`, `COMPILING_AUDIO_FAILED`) in un ledger JSON per
  `project:episode_id` (default
  `${XDG_STATE_HOME:-$HOME/.local/state}/pipelinegen/submit-circuit-breaker.json`,
  override `VELOX_GUARD_STATE_FILE`);
- al submit successivo per lo stesso `project:episode_id` esce con codice 1 e
  messaggio `CIRCUIT_BREAKER` finché non si passa
  `--ack-previous-failure "<motivo-fix>"` (motivo non vuoto obbligatorio);
- a un job `SUCCEEDED` cancella la riga del ledger e stampa
  `CERTIFIED_SUMMARY` con `duration_video_s`, `duration_audio_s`,
  `av_delta_frames`, `original_clips_s`, `epilogue_tts_s`,
  `unique_voice_profiles` (conteggio + lista JSON), `manifest_sha256` e
  `final_mp4_sha256`. I valori vengono dal `DeliveryManifest` del job
  (estensione in `internal/capabilities/scripts/contract/delivery_manifest.go`)
  con fallback conservativo sui campi del risultato per job storici.

## 3. Deploy drenato

Non usare `systemctl restart` o `--force` con job lunghi attivi. Il percorso è:

```bash
scripts/build-release.sh
scripts/deploy/deploy-release.sh <sha> --drain
```

`deploy-release.sh`:

- rifiuta il deploy se il DB job è illeggibile o se ci sono job `RUNNING` senza
  `--drain`;
- con `--drain` attende fino a `DEPLOY_DRAIN_TIMEOUT_SEC` (default 3600) che
  `running_jobs` scenda a zero; in questa finestra l'operatore non deve
  avviare nuovi submit;
- verifica `VERSION`, `GitCommit` embeddato in `pipelinegen` e appartenenza del
  commit a `origin/main`;
- fa lo switch atomico del symlink `/opt/pipelinegen/current`, riavvia il
  servizio e attende `/health` con `release_sha=<sha>`, `ok=true`,
  `git_dirty=false` **e** `/ready` HTTP 200;
- su timeout/errore ripristina il symlink precedente e riavvia il servizio.

`scripts/submit-and-poll.sh` rifiuta inoltre il submit contro un server che
risponde `git_dirty=true`, evitando job attribuiti a un albero sporco.

## Verifica rapida

```bash
bash scripts/tests/submit-and-poll_test.sh
bash scripts/tests/submit-series-batch_test.sh
bash -n scripts/deploy/deploy-release.sh
```
