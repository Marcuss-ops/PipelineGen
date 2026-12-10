# Accettazione finale — ticket 2026-12-10

**Origine:** esecuzione della suite di 7 test di accettazione proposta per
certificare la chiusura dei collo di bottiglia della pipeline di estrazione
clip. Ogni ticket nasce da un problema **incontrato durante l'esecuzione**,
non da una lettura del codice.

## Esito della suite

| # | Test | Esito | Evidenza |
|---|---|---|---|
| 1 | Whisper daemon: active, socket, trascrizione reale, 0 miss | **PASS con fix** | 3/3 trascrizioni, 0 errori, mediana 3,94 s. Ha rivelato il ticket 01 |
| 2 | Suite Rust + Go | **PASS** | `cargo test -p pipelinegen-muscles`: 171 lib + 4 + 4 + 8 (1 ignored). Go: media, rustexec, assemblyready, postgres/media, youtube/usecase, stockpipeline tutti `ok` |
| 3 | Probe cut 20 clip | **PASS funzionale** | 20/20 processed, 0 failed, dopo il deploy. Wall 176,1 s (`7b73a8ff…`) e 207,5 s (`42fa109a…`) contro target 120 s: latenza al ticket 10 |
| 4 | E2E delivery + AwaitDelivery | **PASS funzionale** | 18/18 clip, Drive 18/18, indice 54/54, 0 miss ASR, terminale 12:00:30. Post-delivery 41 s contro 25 s → ticket 12 |
| 5 | Stock run | **BLOCCATO (decisione)** | Serve una cartella stock di test: il payload ha `persist=true` (120 asset in libreria). Ticket 02 §7 |
| 6 | Bitstream `ffprobe` | **PASS** | 20/20 clip, un solo `avcC` `7201ce80a2b2b32a…`, profilo High 4.0, bt709/tv, GOP 48, 24/1, timebase 1/90000 |
| 7 | NVENC + assemblaggio | **NON APPLICABILE** | La lane è `libx264`; NVENC resta il ticket `perf-extraction-20261210/05` |
| 7.4 | `preflight-e2e.sh` | **PASS con fix** | 21 check: 16 PASS, 0 FAIL, 5 SKIP, `ENVIRONMENT READY`. Ha rivelato il ticket 03 |

## Ticket

| # | Priorità | Problema | Stato |
|---|---|---|---|
| [01](01-whisper-daemon-cgroup-thread-exhaustion.md) | **P0** | `TasksMax=64` esaurito: il daemon caldo usa 59 thread, FFmpeg non riesce ad aprire l'encoder audio (`exit 245`, `-22`) e ogni trascrizione fallisce | **CHIUSO** — `TasksMax=256` + `-threads 2 -filter_threads 1`, deploy e 3/3 verifiche |
| [02](02-finestra-di-deploy-binary-pre-fix.md) | **P0** | Il binario in esecuzione precede i fix: i test 3/4/5 misurano codice vecchio; restart bloccato da un job attivo | **CHIUSO** — deploy 11:33:02 (`42fa109a…`), disco == processo; test 3 20/20, 4/5 in attesa di destinazione |
| [03](03-preflight-worker-gate-rotto.md) | **P1** | Il preflight interrogava `GET /api/workers`, route mai esistita (il broker è sul prefisso interno): 2 FAIL su host sano | **CHIUSO** — check mode-aware + verità su `worker_nodes`; 16/0/5 |
| [04](04-soglia-latenza-asr-large-v3-turbo.md) | **P3** | La soglia di 2,5 s/clip era tarata su `whisper-small`; `large-v3-turbo` misurato 3,79–5,70 s | **CHIUSO** — soglia 6,0 s (Opzione A), misura 3 run allegata |

## Regola di chiusura

Un ticket si chiude con: fix nel repo, comando di verifica eseguito, output
riportato. Un test bloccato resta **BLOCCATO** con la causa scritta; non si
trasforma in PASS.

## Cosa serve per chiudere il residuo

1. ~~Drenare i job e distribuire il binario~~ Fatto: `42fa109a…` dal
   2026-12-10T11:33:02Z, disco == processo (ticket 02).
2. ~~Test 3~~ Eseguito: 20/20, 0 failed; la latenza (176–207 s) resta nel
   ticket `perf-clips-20261210/10`.
3. Test 5: serve una cartella stock di test (il payload scrive con
   `persist=true`); il Test 4 è stato eseguito, post-delivery al ticket 12.
4. Per NVENC: completare la ricertificazione del ticket
   `perf-extraction-20261210/05` prima di considerare il test 7.
