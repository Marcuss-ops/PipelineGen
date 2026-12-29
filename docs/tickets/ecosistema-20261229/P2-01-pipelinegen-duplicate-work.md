# P2-01 · PipelineGen: eliminare lavoro duplicato prima di aggiungere worker

**Stato:** APERTO · **Priorità:** P2 (dopo P0 e P1) · **Repository:** `PipelineGen` (`refactored/`).

Il principio è quello del report: non aumentare i worker finché timeout, retry, ricodifiche, download duplicati e polling non sono misurati. Ogni voce qui sotto parte da un file reale e richiede un confronto prima/dopo sullo stesso payload.

## #139 — Tagli video copy-first, ricodifica solo se necessaria

- **File:** `internal/platform/media/assemblyready/certify.go`, `probe.go`, `facts.go`; `internal/capabilities/script/preflight_report.go:51` (.empty = profilo copy-only soddisfatto); `internal/capabilities/clips/reprocess.go:144` (`normalize=false` => mux/copy); `internal/capabilities/assets/videomuscles/youtube_pipeline.go:130` (acquisizione stream-copy).
- **Modifica strutturale:** in `certify.go`, rendere la decisione `copyOnly` una funzione pura dei fatti certificati (PTS, B-frame, codec, time base) e rifiutare la ricodifica se tutti i fatti sono compatibili. Oggi la scelta è distribuita tra preflight e rielaborazione: due parti possono decidere diversamente.
- **Test:** `assemblyready/certify_test.go` con casi `copy=true`, `copy=false`, `facts incompleti`; il gate deve fallire chiuso quando i fatti mancano.
- **Prova:** lo stesso payload, misurare `encode_ms` prima/dopo; il guadagno è solo se `copyOnly=true` e il checksum del file finale resta verificabile.

## #142 — Raggruppare finestre YouTube della stessa sorgente

- **File:** `internal/capabilities/assets/videomuscles/youtube_pipeline.go`, `internal/capabilities/assets/youtube/*`, `internal/capabilities/assets/clips/bulk_upload_transport.go`.
- **Modifica strutturale:** introdurre una chiave `source_video_id` nel piano di download e raggruppare le richieste prima di invocarle, mantenendo un solo range unito per sorgente. La deduplicazione deve avvenire prima del download, non dopo (scaricare e scartare non è un risparmio).
- **Test:** due finestre della stessa sorgente ⇒ una richiesta, due range derivati localmente, zero byte duplicati.
- **Prova:** conteggio richieste YouTube per job prima/dopo.

## #143 — Sottotitoli solo nella lingua richiesta

- **File:** `internal/capabilities/localization/planbuilder.go:144`, `subtitle_wire.go:205` (rifiuta track in lingua diversa dal piano), `internal/capabilities/assets/texttracks/backfill_subtitles_delivery.go`.
- **Modifica strutturale:** `planbuilder.go` deve derivare l'elenco di lingue dal piano sigillato, non da tutte le tracce disponibili; `backfill_subtitles_delivery.go` deve materializzare solo quelle. `subtitle_wire.go` resta il gate finale.
- **Test:** piano con `it` e sorgente con tracce `it,en,es` ⇒ una sola materializzazione; nessun upload per `en/es`.
- **Prova:** conteggio artifact subtitle per job.

## #146 — Audio e rendering in parallelo quando il piano è congelato

- **File:** `internal/capabilities/scripts/runner/execution.go:403` (`parallelFanOut`), `internal/app/wiring/localizedrender`.
- **Modifica strutturale:** il parallellismo esiste già; il problema è che scatterà solo se il piano è congelato. Aggiungere un `planFrozen` check esplicito in `parallelFanOut` e una metrica che dica se il parallelismo è stato usato. Evitare di parallelizzare prima del seal.
- **Test:** piano non sigillato ⇒ sequenziale; piano sigillato ⇒ branch audio e rendering sovrapposti, con lock già presente (`WithResultLock`).
- **Prova:** `wall_ms` e `active_ms` dal report run, non solo `encode_ms`.

## #141 — Evitare assembly locale quando basta quello remoto

- **File:** `internal/app/modules/script/finalization_mode_submitter.go`, `internal/app/wiring/finalization/split_plane_finalizer.go`, `internal/platform/remotejob/client.go::resultFrom`.
- **Modifica strutturale:** una sola decisione `assemblyOwner` calcolata dal receipt remoto: se `ArtifactURL` + `SHA256` sono certificati e il contratto di consegna non richiede rimontaggio locale, il percorso locale DEVE riusare il risultato. Oggi la scelta è implicita nel modo di finalizzazione.
- **Test:** receipt remoto completo ⇒ zero comandi ffmpeg locali; receipt incompleto ⇒ assembly locale con errore esplicito.
- **Prova:** conteggio assembly per job = 1 (collegato a P0-01).

## #135 — Separare upload Drive dal percorso critico

- **File:** `internal/app/wiring/finalizedrive/finalize_drive_outbox.go`, `internal/capabilities/jobs/delivery_visibility.go`, `SL-20` in P1-02.
- **Modifica strutturale:** se il contratto di consegna è asincrono, il job deve diventare terminale con `publication=pending` e l'outbox deve completare in background; il receipt deve riportare `drive_file_id` quando arriva. Non anticipare `SUCCEEDED` senza upload confermato.
- **Test:** outbox lento ⇒ job non bloccato, delivery `pending`, poi `published` con un solo Drive ID.
- **Prova:** `queue_wait_ms` e `wall_ms` prima/dopo, con consegne invariant.

## #144 — Recuperare un risultato remoto già prodotto

- **File:** `internal/platform/remotejob/client.go::Poll/resultFrom`, `internal/app/modules/script/remote_final_job.go`, `internal/app/modules/script/remote_final_job_split.go`.
- **Modifica strutturale:** prima di ogni nuovo PREPARE, usare l'idempotency key e il `prepare_id` (P0-01) per cercare un risultato esistente con lo stesso envelope digest. Se `SUCCEEDED` con artifact verificato, restituire quel receipt senza rigenerare.
- **Test:** replay identically after success ⇒ zero nuovi PREPARE/FINALIZE, zero render.
- **Prova:** conteggio render per piano = 1.

## #134 — Ridurre handoff e polling `/full`

- **File:** `internal/platform/remotejob/client_longpoll.go`, `internal/capabilities/jobs/handler_get_full.go`/`impl.go`, `internal/capabilities/script/handler_generate_response.go:154`.
- **Modifica strutturale:** usare long-poll con `Retry-After` già presente nel client; il producer non deve ripetere `/full` a intervallo fisso. Aggiungere una metrica `full_polls_per_job`.
- **Test:** simulare un Master che risponde `Retry-After` ⇒ una sola richiesta efficace per cambiamento di stato.
- **Prova:** mediana `full_polls_per_job` prima/dopo.

## #133 — Concorrenza longform 1 contro 2

- **File:** `internal/capabilities/jobs/worker_metrics.go`, `internal/capabilities/scripts/renderqueue/render_queue_submit.go:156`, `repository_claims_scale_bench_test.go`.
- **Modifica strutturale:** non cambiare la concurrency default senza misura. Introdurre una configurazione per esperimento con etichetta `longform_concurrency`, mantenendo il limite per progetto e la capacità L2.
- **Test:** due dataset identici, cold e warm cache; throughput e consegne devono essere uguali o migliori.
- **Prova:** tabella con 1 vs 2, mediana/p95 `queue_wait_ms`, `wall_ms`, throughput, rifiuti L2.

## #145 — Attribuire correttamente i tempi delle fasi

- **File:** `internal/kernel/observability`, `internal/capabilities/jobs/worker_metrics.go:304`, `generation_handler.go`.
- **Modifica strutturale:** ogni fase deve avere un solo owner che scrive `wall_time_ms` e `blocked_ms`; `queue_wait_ms` resta `started_at - created_at` sul clock Master. Divieto di sommare tempo di attesa in coda nel tempo di lavoro.
- **Test:** `worker_observability_test.go` con 5 s di coda e 7 s di lavoro ⇒ `queue_wait=5000`, `wall=7000`, non 12000.
- **Prova:** report di un job reale con le tre colonne coerenti con gli eventi.

## Criteri di chiusura

- [ ] Ogni issue ha un confronto numerico prima/dopo sullo stesso payload.
- [ ] Nessuna modifica ha cambiato il checksum atteso del file finale.
- [ ] `make verify-main` verde e versione distribuita registrata.
- [ ] Il numero di worker non è stato aumentato come sostituto di queste misure.
