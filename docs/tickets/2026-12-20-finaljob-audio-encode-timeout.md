# Final job: evitare il timeout della compilazione audio longform

**Stato:** fix Rust installato; fix Go committato nel branch locale `fix/audio-timeout-20261220` (321d43280) e build pulita pronta. Il restart attende il drain dei job clip attivi, poi si rilancia v22.

## Sintomo

Il preflight passa e le 43 tracce vocali terminano. La generazione locale arriva al render, ma il run persistito fallisce in `COMPILING_AUDIO`; il job esterno resta temporaneamente `RUNNING` mentre finiscono i render paralleli e non consegna un MP4 finale.

Job v20: `job_1797788907089103534_76613d34`.

Step SQLite persistito:

```text
step_name=AUDIO_COMPILE
status=FAILED
error=combined audio render failed: rust media render_audio_plan encode timed out
started_at=2026-12-20T17:48:29Z
completed_at=2026-12-20T17:56:06Z
```

Durante l'osservazione il job aveva `final_video_delivered=false`, `remote_final_job_status=requested`, e nessun errore terminale ancora proiettato sul job padre. La percentuale (85%) non equivale a una consegna riuscita.
Gli eventi del job hanno anche riportato `render 6/5` e `render 7/5`; il contatore render va verificato insieme alla join delle attività parallele e non deve essere usato per dedurre la completezza.

## Causa radice

Il renderer `BrainRust/pipelinegen-muscles` assegna sia al single pass sia al finale segmented la deadline:

```rust
Duration::from_secs(master_secs.max(0.0) as u64 / 10 + 180)
```

Per un programma da circa 40–48 minuti la finestra è circa 7–8 minuti. Il piano reale ha 43 scene narrative, audio clip protetto e un epilogo lungo; il grafo ha molti eventi e sorgenti, e il render AAC segmentato deve completare producer PCM e encode finale entro una sola deadline. La soglia che bastava nei benchmark più piccoli non copre il tempo reale sotto contesa di CPU e con questo grafo. Il timeout uccide FFmpeg e marca `AUDIO_COMPILE` come fallito anche se la branch dei render video continua a produrre eventi.

Questo limite non era raggiunto nei run più brevi o nei job che fallivano prima, durante la certificazione editoriale. La correzione dell'ordine epilogo/coda ha permesso a v20 di arrivare per la prima volta al render audio longform completo.

## Correzione strutturale richiesta

1. Nel renderer Rust separare il budget dei producer PCM dal budget dell'encoder AAC finale. Ogni fase deve avere una deadline derivata dal numero di segmenti, durata campionata, numero di catene audio attive e risorse/parallelismo effettivi; non usare un unico limite fisso basato solo sui secondi del master.
2. Mantenere limiti finiti e diagnostici: il timeout deve indicare fase, durata master, segmenti pianificati/completati, catene attive, tempo trascorso e processo terminato. Un timeout non deve apparire come generico `ENQUEUE_FAILED` nel livello che consuma l'errore.
3. Se un producer di segmento fallisce, fermare e raccogliere tutti gli altri producer e l'encoder, rimuovere PCM temporanei e restituire un errore tipizzato di audio render. Non lasciare il job padre in uno stato ambiguo mentre i render paralleli proseguono.
4. Verificare la pianificazione segmentata per durate 40–48 minuti e topologia reale. Se la deadline corretta resta insufficiente, ridurre il lavoro per segmento o abbassare il parallelismo che satura il nodo; non aumentare soltanto una costante senza misurare la fixture.
5. Nella pipeline Go, propagare il timeout come `AUDIO_COMPILE_TIMEOUT` (o codice dedicato), persistere una sola transizione terminale coerente e cancellare/chiudere i render subordinati che non possono più contribuire al video finale.

## Correzione applicata

- `BrainRust/pipelinegen-muscles` usa ora un budget audio comune a single-pass, segmented e stem fallback: `3 × durata master + 10 minuti`, con limite massimo di 6 ore. Il vecchio budget da 40–48 minuti era di circa 7–8 minuti.
- Build release installata tramite `scripts/ci/build-semantic-engine.sh`; manifest e digest verificati con `--check`. BrainRust HEAD `e4069f3b27380766ed18f879a4943e4c8149e4fd`, worktree dirty solo per questa modifica audio.
- `pipelinegenctl restart-verify`: PASS.
- v21: `job_1797790725106059907_971f1715`, idempotency key `villa-milano-v21-final-video-20261220`. Preflight passato (124 clip, `final_video=true`). Lo step SQLite `AUDIO_COMPILE` è fallito a `2026-12-20T18:28:57Z` dopo circa 10 minuti con `context deadline exceeded`; il parent job è rimasto RUNNING al 85% mentre proseguivano render indipendenti. Il master AAC è stato prodotto localmente a durata completa (2731.684 s), ma la chiamata Go era già scaduta e non ha accettato il risultato. Job annullato; nessun MP4 finale consegnato.
- Causa aggiuntiva: `rustexec.Executor` applicava `defaultRustTimeout = 10 * time.Minute` a ogni richiesta, indipendentemente dal budget Rust del render audio. Fix Go applicato: il solo `render_audio_plan` riceve un override derivato da `max(DurationUS, MasterDurationUS)` con la stessa formula finita del renderer Rust (`3× durata + 10 min`, max 6 h). Le altre operazioni media mantengono il timeout generico.
- Build Go pulita nel worktree isolato, commit `321d43280` basato su runtime `fe8e78138`, con solo il fix di timeout. La prima build marcata dirty ha fatto scattare correttamente `/ready` (`dirty_build`); è stata sostituita con la build pulita. Restano 4 processi `youtube_clip.extract` attivi e job in coda; il riavvio con `--force` ha già riavviato il servizio una volta mentre v21 veniva annullato, quindi per la build pulita si attende il drain prima del restart.
- La deadline resta un budget complessivo finito, non una misura per singolo produttore/segmento. Verifica end-to-end e controllo del terminal state restano aperti fino all’esito di v22.

## Procedura di verifica

1. Aggiungere test Rust con clock/runner controllabili che dimostrino: completamento entro deadline per piano longform, timeout per producer e timeout separato dell'encoder; pulizia di processi e file temporanei su entrambi i fallimenti.
2. Aggiungere un test Go end-to-end del contratto di errore: `AUDIO_COMPILE_TIMEOUT` fa terminare il job, non lascia il master `RUNNING`, non pubblica Drive e mantiene il log del subprocess senza perdere la fase responsabile.
3. Eseguire benchmark su piano sintetico da 40–48 minuti con 43 voiceover, almeno 124 eventi clip audio e un epilogo di 10–15 minuti; registrare segmenti, tempo per fase, CPU e rapporto realtime.
4. Rilanciare il payload v20 con idempotency key nuova. Controllare che l'epilogo superi il budget, che il render audio termini, che `script_run.status` e job status diventino terminali coerenti e che `final_video_delivered=true`.
5. Ispezionare la cartella Drive di destinazione: deve contenere soltanto l'MP4 finale, non gli asset clip intermedi.

## Evidenza operativa

- Preflight v20: `ok=true`, `clips=124`, `final_job=true`, `delivery_mode=final_video`.
- Runtime verificato sul fix dell'ordine: commit `fe8e78138edc152eb7a069bb88a61ea390cc53f0`, SHA runtime uguale al binario su disco.
- Dopo il timeout, il job padre è rimasto `RUNNING` all'85% mentre gli eventi render avanzavano; è stato annullato tramite `POST /api/jobs/{id}/cancel` dopo aver verificato lo step `AUDIO_COMPILE=FAILED`.
- Il job finale mostra `final_video_delivered=false`; la cartella Drive finale verificata è vuota. Non è stato consegnato un MP4 né un lotto di clip.
- Ripetere dopo la correzione con una nuova chiave idempotente e non riusare il job terminale.
