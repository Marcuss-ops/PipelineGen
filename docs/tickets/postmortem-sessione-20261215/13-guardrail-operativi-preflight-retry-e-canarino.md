# Ticket 13 — Guardrail operativi anti-spreco (bypass preflight, retry ciechi su errori identici, script ad-hoc e verifiche da soli log)

**Stato:** CODICE COMPLETATO — `submit-and-poll.sh` ha preflight obbligatorio, rifiuto `git_dirty`, circuit-breaker `--ack-previous-failure` con ledger locale e riepilogo `CERTIFIED_SUMMARY`; preflight copre `hook-01`, sottotitoli, finestre e CAS leggibile; aggiunti `scripts/submit-series-batch.sh` e verifica `/ready=200` in `deploy-release.sh --drain`. Resta solo la verifica live sul canarino Ep.01 (deploy/render/ascolto).
**Priorità:** P1 (ha causato la maggior parte delle ore perse tra il 14 e il 15 dicembre)
**Area:** Operational Guardrails / CLI Tooling (`refactored/scripts/submit-and-poll.sh`, `internal/capabilities/script/handler_preflight.go`, `docs/operations/`)

---

## 1. Sintomo osservato ed evidenze

Dall'analisi completa della sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, incluse le evidenze delle righe 428–451, 20171–20674, 28267–31316, 58973):
1. **Bypass abituale del preflight locale:** uso sistematico di `VELOX_SKIP_LOCAL_PREFLIGHT=1` e `--allow-server-revision`, azzerando la prima linea di difesa prima del submit.
2. **4 job consecutivi bruciati sullo stesso identico errore (`r6`, `r7`, `r8`, `r9`):** `hook-01` inserito in `script_params.segments` (provando `kind: "clip"`, poi `kind: "narration"`, poi senza `kind`) ha prodotto 4 volte di fila `scene hook-01 clip audio asset is missing`, mentre il pattern corretto (`items[0].intro` con `playback.audio_mode: "original_clip"`) era già documentato e funzionante in `r5` e `r10`.
3. **2 job bruciati sullo stesso mismatch di finestra:** `yt_Koa43BvVe2w_1433_1453_v1` (richiesti 17000ms, sorgente 20000ms) inviato due volte senza correzione; più invio di clip non verificate (permessi CAS negati su `yt_Koa43BvVe2w_171_188_v1`, sottotitoli temporizzati mancanti su `yt_gM_7UnW1YZw_537_552_v1`).
4. **Reinvenzione del flusso con script Python ad-hoc (`build_payloads.py`, `build_followups.py`)** invece di usare lo schema canonico e `submit-and-poll.sh`.
5. **Chiusura prematura di difetti basata solo sui log:** l'agente ha insistito per più turni che la voce non cambiasse basandosi solo sui log delle richieste TTS, senza controllare i byte o il manifest.
6. **Restart/interruzione di job in esecuzione:** cancellazione involontaria di job attivi (`garlasco-revisione-stasi`, `garlasco-sempio-2027`) riavviando il servizio, e uso di `--force` sul restart quando c'era ancora 1 job `RUNNING`.

---

## 2. Causa radice

Affidare la disciplina operativa a **istruzioni testuali nei prompt** non regge sotto pressione o su sessioni lunghe: se lo script `submit-and-poll.sh` consente `VELOX_SKIP_LOCAL_PREFLIGHT=1` senza restrizioni, permette di risottomettere all'infinito un payload con la stessa classe di errore deterministico e consente di inviare 10 episodi in batch senza un canarino certificato, qualsiasi agente (o operatore di fretta) prima o poi cadrà nella stessa trappola.

---

## 3. Serve un cambiamento strutturale?

**SÌ — trasformare le regole operative in guardrail tecnici fail-closed negli script e nel preflight.**

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Hardening di `refactored/scripts/submit-and-poll.sh`
1. **Rimuovere il bypass cieco `VELOX_SKIP_LOCAL_PREFLIGHT=1` per gli errori deterministici di contratto:**
   - Consentire al massimo flag granulari espliciti (es. `--skip-disk-check` in emergenza), **mai** saltare la validazione dello schema payload, l'esistenza/permessi delle clip o `/api/script/preflight`.
   - Richiedere che `--allow-server-revision` stampi un warning evidente con `server_sha` vs `local_sha` e fallisca comunque se `/ready` riporta `git_dirty: true`.
2. **Circuit-breaker anti-retry cieco (`same_deterministic_failure_guard`):**
   - Prima di inviare un job per un `project` / `episode_id`, interrogare l'ultimo job terminale di quel `episode_id` in `jobs.db.sqlite` (o via API):
   - Se l'ultimo job è `FAILED` con `class=deterministic_contract` (es. `DURATION_SHORTFALL_AT_RUNTIME`, `COMPILING_AUDIO_FAILED`, `SOURCE_WINDOW_BEYOND_ASSET`) e lo SHA del payload non ha modificato la sezione incriminata (o è il 2° fallimento consecutivo con lo stesso codice di errore), **bloccare il submit** stampando l'errore precedente e richiedendo `--ack-previous-failure "<motivo-fix>"`.
3. **Output obbligatorio di verifica post-consegna (niente chiusure da soli log):**
   - Al termine `SUCCEEDED` di un job, `submit-and-poll.sh` deve stampare automaticamente il riepilogo certificato dal `DeliveryManifest` e dai byte reali (non solo il link Drive):
     - `duration_audio_s`, `duration_video_s`, `av_delta_frames`;
     - `original_clips_s`, `epilogue_tts_s`;
     - `unique_voice_profiles` (conteggio + lista);
     - `manifest_sha256` e `final_mp4_sha256`.

### Fase B — Validazione schema `hook-01` / `intro` e permessi CAS già in `/api/script/preflight`
1. In `internal/capabilities/script/handler_preflight.go` e `payloadcheck.go`:
   - Rifiutare immediatamente un segmento in `script_params.segments` con `id` di tipo intro/hook configurato con `clip_ids` privi di audio asset o senza `playback.audio_mode` valido, suggerendo esplicitamente `items[0].intro` con `playback.audio_mode: "original_clip"`.
   - Mantenere attivo il controllo di leggibilità CAS sotto l'UID del Producer (`perf-waste-20261214/13-preflight-cas-permessi.md`), la verifica dei sottotitoli temporizzati quando richiesti e la verifica rigorosa delle finestre `(source_in_ms, source_out_ms) <= clip_duration_ms` **prima** di accettare il job.

### Fase C — Workflow Canarino Obbligatorio per serie multi-episodio
1. Documentare e codificare in `scripts/submit-series-batch.sh` (o flag in `submit-and-poll.sh`) la regola:
   - per una nuova serie o dopo un deploy di codice pipeline, è consentito inviare **un solo episodio canarino** (`Ep.01`);
   - gli episodi `02..N` si sbloccano solo dopo aver salvato la certificazione del canarino (manifest + check acustico voce + `ffprobe` durate + conferma esplicita dell'utente).

### Fase D — Deploy drenato senza kill silenziosi
1. Vietare il riavvio manuale con `systemctl restart` o `--force` quando sono attivi job `script.generate` lunghi: usare sempre `scripts/deploy/deploy-release.sh <sha> --drain` che mette la coda in drain cooperativo (non accetta nuovi job, aspetta la fine dei job in corso fino a `DEPLOY_DRAIN_TIMEOUT_SEC`, fa switch atomico del symlink `/opt/pipelinegen/current` e rollback automatico se `/ready` non torna 200).

---

## 5. Criteri di accettazione e prove di chiusura

- [x] `submit-and-poll.sh` non permette più di saltare `/api/script/preflight` né la validazione di contratto con `VELOX_SKIP_LOCAL_PREFLIGHT=1`, e rifiuta il submit se il server gira con `git_dirty: true`. (testato in `scripts/tests/submit-and-poll_test.sh`)
- [x] Circuit-breaker in `submit-and-poll.sh` testato: un secondo submit consecutivo dopo fallimento deterministico identico viene bloccato finché non si corregge il payload e si esplicita `--ack-previous-failure`. (`bash scripts/tests/submit-and-poll_test.sh`: ledger `project:episode_id`, ack non vuoto obbligatorio, clear su `SUCCEEDED`)
- [x] Preflight intercetta configurazioni `hook-01` errate in `segments`, clip senza sottotitoli richiesti, finestre fuori durata e CAS non leggibili in <1s. (`go test ./internal/capabilities/scripts/payloadcheck ./internal/capabilities/script -run 'Test.*Intro|Test.*Hook|Test.*Subtitle|Test.*FixedWindow|TestPreflight' -count=1`; CAS: `perf-waste-20261214/13` probe `open` sul percorso locale)
- [x] Al termine di ogni job `SUCCEEDED`, `submit-and-poll.sh` stampa le misure certificate dal manifest (`duration_video_s`, `duration_audio_s`, `unique_voice_profiles`, `original_clips_s`, `epilogue_tts_s`). (`CERTIFIED_SUMMARY` include anche `av_delta_frames`, `manifest_sha256`, `final_mp4_sha256`; campi aggiunti a `DeliveryPlacementManifest` con test contract/artifacts verdi)

### Chiusura Fasi C/D e prove (2026-12-16)

- Fase C: `scripts/submit-series-batch.sh` codifica la regola un-canary; con più payload e senza certificazione valida invia solo il canary ed esce 3; `--certification` richiede manifest/MP4 SHA-256, durate ffprobe >0, voce `passed`, `av_delta_frames` <=1 e `user_approved: true`. Test: `bash scripts/tests/submit-series-batch_test.sh`.
- Fase D: `scripts/deploy/deploy-release.sh <sha> --drain` attende zero job `RUNNING` fino a `DEPLOY_DRAIN_TIMEOUT_SEC`, switch atomico del symlink e rollback; la verifica post-start ora richiede anche `/ready` HTTP 200 oltre a `/health` (`release_sha`, `git_dirty=false`).
- Documentazione operativa: [`docs/operations/canary-series-and-drain-deploy.md`](../../operations/canary-series-and-drain-deploy.md).
- Residuo esterno: deploy reale, canarino Ep.01 e ascolto byte/MP4 non eseguibili in questo ambiente locale.
