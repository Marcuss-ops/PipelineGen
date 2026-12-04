# Compilation carte v2d: timeout TTS di 25 s sui chunk dell’epilogo

**Status:** MITIGATED + ROOT-CAUSE FIX IN CODE — detect_language su campione decodificato di 10 s
**Priority:** P1
**Area:** TTS / voiceover chunking / bridge queue
**Observed:** 2026-12-04T14:28Z
**Job:** `job_1796394344080124190_f18524f0`
**Payload:** `contorno-compilation-carte-de-gennaro-v2d-20261204.generate.json`

## Errore

Durante il voiceover del job “carte”, cinque chunk dell’epilogo hanno superato
il budget di 25 secondi per la sintesi:

```text
voiceover chunk synthesis exceeded 25s:
retryableTTSProvider.Synthesize: all 3 attempts failed:
synthesize request failed: Post "http://127.0.0.1:41865/synthesize":
context deadline exceeded: audioasset: synthesize request failed
```

Scene coinvolte nei log: `epilogo-finale-06`, `07`, `09`, `10`, `11`.
Il provider ha classificato l’errore come `retryable` e ha avviato il retry 2;
il job è ancora `RUNNING` (progress 25, `scene_ready_wait`), quindi non è
ancora un fallimento terminale.

## Causa probabile

Con `dda5ea95b` il percorso Remy non restituisce più 503, ma la sintesi passa
dal bridge persistente, che serializza le richieste. I log TTS mostrano
`tts_queue_ms` intorno a 14 s e `stream_ms` di 2–3 s: su un chunk lungo il
budget di 25 s viene consumato in gran parte dall’attesa in coda, non dalla
sintesi. I retry aumentano la coda e possono propagare il timeout.

## Esito (2026-12-04 14:43)

Il job è fallito: il timeout TTS di `epilogo-finale-06` ha bloccato
`scene_ready_wait` per 13m59s. Il job è stato rimandato, ma i retry sono
falliti con `scene ready coordinator missing scene 0` (ticket 30) e il job è
finito in dead letter. La causa root resta il timeout del chunk; il retry non
ha potuto ritentarlo.

## Recidiva job v2e (2026-12-04 14:46)

Il nuovo job `job_1796395466480460823_bf0f301d` ha riprodotto lo stesso timeout
su `contesto-15` ed `epilogo-finale-01/02/03` (retry 1). Il job usa le cache
testuali e audio già prodotte dal v2d, ma il carico TTS resta saturo. Il nuovo
run evita il checkpoint difettoso del v2d; per il mismatch lingua vedere il
ticket 31.

## Esito v2e (2026-12-04 14:49)

Il job `job_1796395466480460823_bf0f301d` ha superato `scene_ready_wait` e
completato il voiceover dopo i retry; i timeout non hanno più bloccato la
fase. Il job è poi fallito in `COMPILING_AUDIO` per la finestra della clip 13
(ticket 32), non per il TTS. La correzione del retry del coordinator resta
necessaria (ticket 30).

## Prossimi passi

- Correggere il retry del coordinator (ticket 30) prima di rilanciare.
- Ridurre la concorrenza TTS, spezzare ulteriormente i chunk dell’epilogo o
  alzare il budget per tentativo.

## Follow-up (2026-12-04 15:25)

I retry v2d non hanno recuperato la scena mancante; i job v2e/v2g hanno avuto ulteriori timeout. Nel v2h l’epilogo è stato suddiviso in 18 paragrafi da circa 100 parole: la fase voiceover è terminata e il video è stato pubblicato. Job riuscito: `job_1796397244239700472_0b90bfa2`.
