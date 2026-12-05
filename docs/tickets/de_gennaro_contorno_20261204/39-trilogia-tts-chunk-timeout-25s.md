# Trilogia 2026-12-04 — timeout TTS da 25 s sui chunk dell'epilogo

**Status:** RESOLVED — default di codice portato a 90 s; la trilogia è stata consegnata con quel budget
**Priority:** P1
**Area:** TTS / voiceover chunking / configurazione runtime
**Observed:** 2026-12-04T17:04Z
**Jobs:** `job_1796403360911876426_ff973d51` (V1),
`job_1796403423209928711_67799fba` (V2),
`job_1796403487681950406_afb1c273` (V3)
**Payloads:** `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v{1,2,3}-*.generate.json`

## Errore

V1 è fallito al primo tentativo in `GENERATING_SCENE_TEXT`:

```text
scene ready downstream failed: stage GENERATING_SCENE_TEXT blocked in
operation "scene_ready_wait" for 3m12s:
TTS ready scene epilogo-finale-09: voiceover scriptgen:
TTS generation for scene epilogo-finale-09 language it failed:
pipeline_error stage=tts retryable=retryable:
voiceover chunk synthesis exceeded 25s:
retryableTTSProvider.Synthesize: all 3 attempts failed:
synthesize request failed: Post "http://127.0.0.1:42677/synthesize":
context deadline exceeded
```

V2 e V3 sono entrati in `scene_ready_wait` e hanno mostrato lo stesso
comportamento (attesa di minuti senza scena pronta). Il job V1 ha attivato il
retry 1/3; gli altri due erano ancora `RUNNING` al momento della diagnosi.

## Causa

`build_voiceover_tts.go` usa `cfg.Voiceover.TTSChunkTimeoutSec` (default 25 s)
come budget per **una** richiesta al provider. Il chunker divide il testo in
blocchi fino a 120 parole: un paragrafo di 120 parole produce circa 45–50 s di
audio e, con la coda TTS osservata (14 s di `tts_queue_ms`), supera i 25 s
anche quando il provider è sano. I paragrafi di 180 parole di V3 vengono
divisi in due chunk da ~90 parole, ma restano esposti alla stessa coda.

Il budget di unità è già 300 s (`VELOX_VOICEOVER_TTS_TIMEOUT_SEC=300`), quindi
il collo di bottiglia è il timeout per chunk, non il budget complessivo.

## Correzione

Drop-in systemd persistente:

```ini
# /etc/systemd/system/pipelinegen.service.d/tts-chunk-timeout.conf
[Service]
Environment=VELOX_VOICEOVER_TTS_CHUNK_TIMEOUT_SEC=90
```

`systemctl daemon-reload` + `systemctl restart pipelinegen.service`. Il valore
90 s lascia 3,6× di margine sul timeout precedente e resta sotto il budget di
unità di 300 s. Verifica: `VELOX_VOICEOVER_TTS_CHUNK_TIMEOUT_SEC=90` nel
`/proc/<pid>/environ` del nuovo processo.

## Rollback

Rimuovere il drop-in e riavviare il servizio; il default torna a 25 s. Non è
stata modificata la configurazione del provider TTS né il chunker.

## Chiusura codice/deploy

Il drop-in systemd non è più l'unica fonte del valore: `TTSChunkTimeoutSec` in
`internal/platform/config/types.go` ha ora `default:"90"` e `config.yaml`
riporta `tts_chunk_timeout_sec: 90`. Il drift fra binario (25 s) e deployment
(90 s) è eliminato; una nuova installazione parte già con il budget corretto.
Il valore resta sotto il budget di unità (300 s) e non cambia il chunker.

## Esito

I tre job hanno superato `GENERATING_SCENE_TEXT`, completato voiceover, final
job e pubblicazione (V1 36:39, V2 35:29, V3 36:05; dettagli nell'indice). Se il
timeout ricompare a 90 s, il passo successivo è ridurre i paragrafi a ~100
parole (come il v2h) e compensare la durata con clip più lunghe.
