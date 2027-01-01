# Indice unico dei ticket — `refactored`

**Aggiornato** 2027-01-01

## Garlasco · invii del 31 dicembre e 1 gennaio

[12 ticket GAR aperti](garlasco/00-INDEX.md) · 32 job, 26 fallimenti e prove per scena su durata della voce e copertura dei frame.

## Maria De Filippi · 28 dicembre 2026

[13 ticket MD aperti](maria-de-filippi-20261228/00-INDEX.md) · 5 P0 e 8 P1 su geografia, testi, font, immagini, date e verifica del risultato finale.

## Job del 27–28 dicembre 2026

[19 ticket RJ aperti](jobs-20261228/00-INDEX.md) · 7 P0 e 12 P1 con ID dei job, riferimenti al codice e prove di chiusura.

## Problemi script.generate · 27 dicembre 2026

[15 ticket SG aperti](scriptgenerate-problemi-20261227/00-INDEX.md) — audit di problemi e soluzioni strutturali file-per-file su submit atomico, gate condiviso, N+1 preflight, cache semantica, duplicati e retry.

## SFX, transizioni e silenzi delle clip · 27 dicembre 2026

[7 ticket aperti](clip-fx-20261227/00-INDEX.md) · [Audit di 14 job e 2 MP4](clip-fx-20261227/VERIFICA.md) · [Proposta di payload per taglio](clip-fx-20261227/PAYLOAD.md)

## Producer 77 e RenderingGen locale · 27 dicembre 2026

[12 attività operative P77](producer77-20261227/00-INDEX.md) derivate dai ticket TR, FX e OPS: P77-01/02/03 chiusi, P77-04…12 chiusi nel codice; restano le certificazioni remote sul Master 51 e l’episodio con overlay reali.

## Trilogie del 26–27 dicembre 2026

[18 ticket TR](trilogie-20261227/00-INDEX.md) · criteri raggiungibili nel repository chiusi · e [registro dei 51 invii](trilogie-20261227/VERIFICA.md). Le priorità riguardano staging, spazio sul worker, riuso dei render, finalizzazione remota e protezione degli oggetti. [TR-01](trilogie-20261227/TR-01.md) include la prova del difetto del GC e la modifica sperimentale.

## Effetti render troppo forti — 2026-12-27

[Wave fx-light-20261227](fx-light-20261227/00-INDEX.md) — 3 ticket chiusi nel codice e da certificare sui due video finali del 26/12 (Mayweather EP02 e Jake Paul EP03) prodotti con effetti troppo invasivi: profilo `light` e budget di distorsione nel contratto effetti (FX-01), drift tra `build_payloads.py` e payload renderizzati (FX-02), `submit-and-poll.sh` che perde il manifest se la cartella padre non esiste (OPS-01). I due rilanci LIGHT `job_1798360007845103747_310dcae8` e `job_1798360008799979449_7b2ca844` sono `SUCCEEDED`.

## Latenza e fallimenti di script.generate — 2026-12-26

[21 ticket SL aperti](script-latenza-20261226/00-INDEX.md) con [verifica sui 100 job e sul journal](script-latenza-20261226/VERIFICA.md). Primo intervento sul vuoto di heartbeat durante l’attesa GPU. Distinti gli stalli IPC, i cinque errori di pubblicazione e i due guasti di finalizzazione ricostruiti dagli eventi.

## Audit prestazioni — 2026-12-26 (wave PA)

[Wave perf-audit-20261226](perf-audit-20261226/00-INDEX.md) — verifica riga per riga dell'audit prestazioni consegnato il 26/12 contro codice e metriche live, con soluzioni strutturali file-per-file. Tre voci risultano già implementate (cache ffprobe TP-15, code separate, finalizzazione `auto`), due richiedono decisioni (budget CPU globale, breaker render in stallo), una è in contrasto con una decisione già presa (assemblaggio locale totale, #141). Dettaglio in [AUDIT-20261226-soluzioni-strutturali.md](perf-audit-20261226/AUDIT-20261226-soluzioni-strutturali.md); attuazione parziale in repository (budget CPU, breaker render, filtro BrainRust, metriche) registrata nel §15.

## Regressione qualità testi — 2026-12-26 (wave QT-REG)

[Wave qualita-testi-20261226](qualita-testi-20261226/00-INDEX.md) — 1 ticket P0 APERTO: i longform del 25/12 (Garlasco v8, Mafia v8, Malanga) sono tornati alla narrazione template-driven con topic e citazioni troncati dall'ASR, nonostante la wave QT del 24/12 fosse chiusa 5/5. Dettaglio in [QT-REG-01](qualita-testi-20261226/QT-REG-01-regressione-narrazione-template-e-asr-troncato.md); soluzione strutturale file-per-file verificata e attuata (tranne la rigenerazione Garlasco) in [QT-REG-01-SOLUZIONE-STRUTTURALE](qualita-testi-20261226/QT-REG-01-SOLUZIONE-STRUTTURALE.md).

## Qualità delle scene prodotte — 2026-12-26 (wave QS)

[Wave qualita-scene-20261226](qualita-scene-20261226/00-INDEX.md) — 5 ticket (2 P0, 2 P1, 1 P2) dal riesame dei 15 job `script.generate` `SUCCEEDED` del 25–26/12: template openers/closers ancora nei builder come codice morto, ASR grezzo/troncato e duplicato nel voiceover (180/240 segmenti Mafia con `…`), narrazione che annuncia la clip (190/240 finiscono con `Lo racconta…`), epiloghi con 0 numeri e massime generiche, overlay 100% disabilitati. Soluzione SSOT e file-per-file in [SOLUZIONI-STRUTTURALI.md](qualita-scene-20261226/SOLUZIONI-STRUTTURALI.md); misure e comandi in [VERIFICA.md](qualita-scene-20261226/VERIFICA.md).

## Tempo di render dei longform — 2026-12-24 (wave RP)

[Wave perf-render-20261224](perf-render-20261224/00-INDEX.md) — 1 ticket P0: un longform di 24 minuti costa 45 minuti di wall, 97,9% in `localized_render` (49 clip, `libx264` software, `render_concurrency=2`). Benchmark su clip reale: `h264_nvenc` 3,50 s vs `libx264` 9,23 s (2,6×). Passo 1 applicato: `render_concurrency` 2→6 nei builder geopolitica e wack100; passo 2 NVENC da provare. Postille e misure in [RP-01](perf-render-20261224/RP-01-render-localizzato-cpu-nvenc-concurrency.md).

## Qualità dei testi `script.generate` — 2026-12-24 (wave QT)

[Wave qualita-testi-20261224](qualita-testi-20261224/00-INDEX.md) — 5/5 RISOLTI il 2026-12-24 (3 P0, 2 P1) con evidenza riproducibile e soluzione codice file-per-file: 33 payload longform con lo stesso boilerplate metodologico in 18/19 segmenti (29 SRT lo rileggono nel voiceover), 24 payload whack100 con istruzioni redazionali dentro `source_text`, filtri anti-meta IT/EN insufficienti (`segment_meta_commentary.go`), nessuna struttura narrativa nei payload, clip assegnate a rotazione, budget parole gonfiato col padding ed epilogo ripetuto. Riferimento di qualità: canale *Rap Savage* (Keefe D, 5.501 parole, 13 domande, 67 citazioni). Ordine: QT-01 → QT-02 → QT-03 → QT-05 → QT-04.

## Audit architetturale — 2026-12-24 (wave ARCH)

[Wave arch-audit-20261224](arch-audit-20261224/00-INDEX.md) — 12 ticket (4 P0, 6 P1, 2 P2) con evidenza riproducibile e soluzione file-per-file: 115 edge `platform → capabilities`, 157 import `capabilities → platform`, cyclo budget rosso (32 regressioni, hotspot cc 104), 4 semafori globali di package, 1.379 `map[string]any`, 93 `context.Background/TODO` di codice, 81 goroutine non strutturate, 211 funzioni dead-code, SSOT duplicata (`channels.Channel` vs `asset.CategoryChannel`, doppio `CommitIndexRequestTx`), 257 package con ≤2 file, 7 GB di artefatti untracked nel worktree.

## Lean time audit — 2026-12-24 (wave LF)

[Wave lean-audit-20261224](lean-audit-20261224/00-INDEX.md) — 9 ticket (4 P0, 5 P1) con soluzione codice file-per-file sui problemi misurati il 24/12: `remote_final_job` all'88–94% del wall, prewarm `source_uri_rejected`, `final-fragment` non trovato dal Master, finestra localized render oltre clip, timeout Ollama, ammissione asset, render set, coda p90 94 min, payload duplicati.

## Stato wave 2026-12-23 al 2026-12-24 (deploy `6ad4d0278`)

- **Database audit 2026-12-23**: 15/15 CHIUSI (`docs/tickets/database-audit-20261223/00-INDEX.md`).
- **JOBWASTE 2026-12-23**: 16/16 CHIUSI in `ops/tickets/TICKET-JOBWASTE-20261223-INDEX.md` (il deploy del daemon Chronon3d resta da fare).
- **Wave ST (strutturali-20261223)**: 3/5 CHIUSI con evidenza live — ST-01 (batch 3 job verbatim heavy `SUCCEEDED`, lane verbatim capacity 4), ST-02 (job `job_1798052783051134933_6d5b72ca` assemblato localmente e consegnato su Drive), ST-03 (preflight v18 → 422 `PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`). Aperti: ST-04 (coalescing da misurare), ST-05 (prewarm live: `source_uri_rejected` lato Master).
- **Wave TP (tempo-pipeline-20261223)**: codice deployato su Producer `6ad4d0278` (`git_dirty=false`, `/ready` OK). TP-04: 0 errori outbox fino al 24/12 08:00Z (finestra 24h completa alle 20:06Z). TP-08: long-poll attivo ma 11–15 richieste/job (soglia ≤3 non raggiunta). TP-09/10/12 restano parziali (Master/Worker fuori repo). TP-13: fix `drive_file_id` committato ma prewarm ancora 400 `source_uri_rejected` per asset objectstore senza drive id. TP-15: contatori ffprobe a 0 dopo il riavvio, misura wave da fare.
- Canary post-deploy: `job_1798099075371201718_66d6ac98` `SUCCEEDED`, final video Drive `1d8DXRPQ3GkzIpKabHkDmdRm7aTKvQsR7`.

## Tempo perso e bonifiche strutturali — 2026-12-23 (wave TP)

[Wave tempo-pipeline-20261223](tempo-pipeline-20261223/00-INDEX.md) — **15 ticket (10 P0, 4 P1, 1 P2)** dall'analisi della sessione del 23/12 e dell'[audit API](../../ops/reports/pipeline-api-time-audit-20261223.md): 55 job `script.generate`, 3.737 minuti di job-tempo, **84% in coda longform** e **63% in job falliti**, 55 submit per 15 video, 12 job morti in 0 s dopo 72 min di coda, 27 fallimenti a `PUBLISHING_DOCUMENTS` (1.350 min) per errori anticipabili in preflight, 385 GET sul final job, 15.290 errori/giorno dall'outbox, 18 `ffprobe` concorrenti con load 22–31 su 24 core. I fix P0/P1 sono **committati** (`eb13b53e9`, `76d0d6ae3`+`ab35e32c1`, `84c1516ea`+`6e7115900`, `006e00008`+`1d7d3812e`, `758c3bbbb`, `7dc4dde78`+`907a68445`+`a2b64265e`+`1d7d3812e`): 12 ticket PRONTO codice/test (10 attendono deploy e prova live), 3 PARZIALI perché la parte Master/Worker è fuori `refactored/` (TP-09, TP-10, TP-12). Suite completa verde a `aab78a866` (382 pacchetti ok); dopo TP-15 pacchetti impattati e `-race` verdi; il working tree principale del 23/12 contiene modifiche non committate di un'altra sessione (`cmd/admin`, `internal/platform/sqlite`, `internal/platform/postgres/media`, `migrations/postgres`) da non toccare. Prossimo passo: [TP-14](tempo-pipeline-20261223/TP-14-chiusura-commit-e-verifica.md) deploy/live, poi preflight reale e submit Whack100 al segnale dell'operatore. Dettaglio e ordine operativo nel 00-INDEX della wave.

**Riepilogo aggiornato 22/12:** CP-13 è chiuso; JF-01/02/04 hanno fix
implementati e restano in attesa della prova live prevista dalla wave, JF-03 è
parziale. Nella wave VS, VS-13 ora include il probe Argos nei percorsi API e
runner (`ac52a8923`); VS-08 legge i valori GPU dai servizi effettivi e rileva
la divergenza 6/1 (`4349fbc32`). Questi due ticket restano aperti per canary o
allineamento live.

## Velocità di generazione — 2026-12-22 (wave VS)

[Wave perf-generation-speed](perf-generation-speed-20261222/00-INDEX.md) — **26 ticket: 21 PRONTI (codice+test eseguiti), 1 PARZIALE, 4 BLOCCATI live** (15 P0, 9 P1, 2 P2) dall'audit dei sette longform consegnati e di Sauce Walka 02 in esecuzione: 491/840 render (58,5%, 120m 07s GPU) avevano già prodotto byte osservati, una sola lane GPU effettiva su sei daemon, quattro fallimenti evitabili di Fredo 01 e una finalizzazione affidata a uno script watcher fuori repo. Le prime cinque azioni sono [VS-01](perf-generation-speed-20261222/VS-01-fingerprint-framegate-identita-artefatto.md) (fingerprint FrameGate: mitigazione già in `3ff228b71`, resta attribuzione), [VS-02](perf-generation-speed-20261222/VS-02-deduplicazione-preventiva-piano.md), [VS-13](perf-generation-speed-20261222/VS-13-preflight-transcript-subtitle-translator.md), [VS-17](perf-generation-speed-20261222/VS-17-finalizzatore-locale-ufficiale.md) e [VS-07](perf-generation-speed-20261222/VS-07-benchmark-lane-gpu.md). La wave non tocca servizi/config in corso; [VS-25](perf-generation-speed-20261222/VS-25-verifica-deploy-progresso-varianti.md) verifica solo il deploy di SG-41 (`3dc96533b`) senza duplicare il refactoring. Ordine operativo, prove e criteri di chiusura nel 00-INDEX della wave. Nessun ticket è stato chiuso con un test verde: i 21 ticket PRONTI attendono deploy ≥ `3dc96533b`/`3ff228b71`, job ID e metriche reali; VS-07/09/11/25 restano bloccati da benchmark GPU, binary strumentato, whitelist avcC e deploy.

## Chiusure del 22/12 — batch Ballando e Sibaldi

[Ballando con le stelle](../../ops/jobs/ballando_stelle_20261221/REPORT.md) —
15 video, 122 clip, 15/15 job SUCCEEDED, copyright 122/122 e verify
`issues=0` con `--inventory-scope batch_subset` (cartella padre condivisa).

[Igor Sibaldi — saggezza](../../ops/jobs/sibaldi_saggezza_20261221/REPORT.md) —
10 video, 137 clip, 10/10 job SUCCEEDED, copyright 137/137 e verify
`issues=0` con lo stesso scope. Ricevute riscritte come oggetti `copyright.v1`
via `PatchAssetTx`, folder patched dai job result e gerarchia ricostruita
(1.897 edge). Completano l'inventario YouTube del 21/12: 93 video, 1.399
segmenti.

## Job failures — 2026-12-22

[Wave job-failures](job-failures-20261222/00-INDEX.md) — 4 ticket
(2 P0, 2 P1) dallo sweep dei 41 job non terminali del 21–22/12: **JF-01,
JF-02 e JF-04 RISOLTI**, **JF-03 PARZIALE** (Producer allineato, prova live
Master 51 ancora esterna). Le cause sono ora codici typed e classi
deterministiche in `runner_stable_failures.go`/`runner_retry.go`; JF-01 ha
certificazione pre-TTS, JF-02 controlla il ciclo di vita della ricevuta
congelata, JF-04 valida la griglia frame nel preflight `final_job`. Le evidenze
già coperte sono state chiuse in [SG-11](script-generate-20261220/11-errori-terminali.md)
(fail-fast tipizzato e propagazione al padre) e aggiornate in
[SG-41](script-generate-20261220/41-render-progress-denominator.md)
(fail-safe `completed <= total`; refactoring del denominatore resta aperto).

## Clip persistence — 2026-12-22

[Wave clip-persistence](clip-persistence-20261222/00-INDEX.md) — **13 ticket IMPLEMENTATI +
CP-14 PARZIALE; wave APERTA** (8 P0, 4 P1, 2 P2) sui sei batch YouTube del 21–22/12: 80/80 job
`SUCCEEDED`, 1.614 clip uniche, 1.613 ricevute riparate a mano e 225
`job_deferred`. Blocco iniziale: [CP-01](clip-persistence-20261222/01-P0-upsert-preservazione-certificazioni.md)
(UPSERT che sovrascrive `metadata_json`/cartelle), [CP-02](clip-persistence-20261222/02-P0-resume-consegna-senza-riestrazione.md)
(checkpoint `EXTRACTION_COMPLETED`), [CP-03](clip-persistence-20261222/03-P0-deduplicazione-risultati.md)
(241 `result.items` duplicati) e [CP-04](clip-persistence-20261222/04-P0-certificazione-prima-di-succeded.md)
(`SUCCEEDED` solo dopo certificazione). La diagnosi del secondo commit resta
**da confermare** con [CP-14](clip-persistence-20261222/14-P0-test-e2e-regressione.md):
nessun batch chiuso viene modificato. Codice e test mirati sono verdi;
restano la trace PostgreSQL isolata, il canary reale 5–10 clip, le prove
operative CP-05…CP-12 e lo sblocco di due gate architetturali concorrenti
in `make verify-main`. Ordine operativo, evidenze, hash dei batch chiusi e
prove di chiusura nel 00-INDEX della wave.

## Rai / Garlasco — 2026-12-21

[Rai/Garlasco batch](rai-garlasco-20261221/00-INDEX.md) — 6 video nuovi, 52 clip
riconsegnati e verificati (`issues=0`, copyright 52/52 verified); ticket 5/5 chiusi, replace con canary live. Vedi anche il
[changelog del 21/12](../changelog/2026-12-21.md), il [ticket staging/mirror](youtube-section-staging-20261221.md)
(mirror attivo, matrice knob 9/9) e il [benchmark NVENC](perf_recent_jobs_20261205/05-youtube-ingest-latency.md)
(decisione: mantenere `p6`) e la [risoluzione canary](../../ops/jobs/rai_garlasco_20261221/CANARY-RESOLUTION.md) (8 job chiusi, 3 risottomessi con successo).

[Garlasco — prima onda nuovi video](../../ops/jobs/garlasco_new_20261221_late/REPORT.md) — 20 video nuovi, 158 clip via `clips.process`, 20/20 job SUCCEEDED, Drive/indice/copyright 158/158 verificati; restano 20 video della seconda onda.

[Rapina Villa Milano — chiusura batch](../../ops/jobs/rapina_villa_milano_20261221/REPORT.md) — 4 job, 63 clip, 0 issue dopo deduplica payload/result, pulizia 6 file Drive in eccesso e ripristino ricevute/cartelle.

[Garlasco — seconda onda](../../ops/jobs/garlasco_new_20261221_wave2/REPORT.md) — 20 video longform, 706 clip via `clips.process`, 20/20 job SUCCEEDED, Drive/indice/copyright 706/706 verificati. Chiude la discovery del 21/12.

## Script Generate — 2026-12-20

[Blocchi dei video finali, diagnosi e verifiche di chiusura](script-generate-20261220/00-INDEX.md)
— **18 aperti** (9 P0, 8 P1, 1 P2). Prima di riattivare il batch verificare
[i payload ancora in coda](script-generate-20261220/13-coda.md). Per Villa Milano
partire dalla [durata delle intro](script-generate-20261220/01-durata-sorgente.md).
La serie copre anche fonti, stock, preflight, TTS, ripresa, release e consegna Drive.

## Riconciliazione degli stati — 2026-12-19

Questa sezione prevale sugli snapshot storici più sotto; gli stati di chiusura
richiedono comunque la prova indicata nel ticket.

### Chiusi e rimossi dal lavoro attivo

Questi ticket hanno evidenza di completamento. Sono chiusi nel registro locale;
i documenti restano conservati come storico, non cancellati.

| Wave / ticket | Esito | Evidenza |
|---|---|---|
| [Garlasco YouTube 2026-12-17](garlasco-youtube-new-20261217/00-INDEX.md) | **10/10 CHIUSI** | `90890c8cf`; batch 10/10, 82 segmenti, `issues=0` |
| [Postmortem clip 2026-12-16](postmortem-sessione-20261216/00-INDEX.md) | **9/9 CHIUSI** | test tool/API e verifica Drive 181/181 + 65/65 |
| [Audit sprechi 2026-12-09](waste-audit-2026-12-09/00-INDEX.md) | **#06, #08, #10, #14, #15 CHIUSI** | premessa falsa già verificata, contratto V2 ritirato, backoff presente, matrice audit e lavoro in HEAD |
| [Risoluzione 2026-12-16](risoluzione-20261216/00-INDEX.md) | **#09 e #13 CHIUSI** | deploy retention verificato; deliverable `garlasco_only_08` v1 `SUCCEEDED` |
| [ClipRender](cliprender-subtitles-20261218/00-INDEX.md) | **#05, #07, #09 CHIUSI lato codice/contratto** | fix e test Producer/audio; certificazione GPU combinata resta nel #10 |

Le chiusure sopra rimuovono i ticket dal lavoro attivo, ma mantengono gli
snapshot per audit e provenienza. Le issue GitHub umbrella restano aperte
quando includono residui fuori da queste chiusure.

| Wave / ticket | Stato verificato | Residuo |
|---|---|---|
| [Garlasco latest longform 2026-12-31 — retry infrastrutturali](garlasco-latest-longform-20261231/14-infrastructure-failures-do-not-spend-payload-retry-budget.md) | Fix in source, test mirati verdi | Deploy e rilancio Stasi/Sempio dopo la chiusura dei job attivi |
| [Ritiro contratto V2](waste-audit-2026-12-09/08-legacy-v2-contract-retirement.md) | **COMPLETATO** in `d12c782d1`; convertitore offline, rifiuto runtime V2 e test pubblicati su `main` | Nessuno per questo ticket. Il ticket umbrella #8 resta aperto per sicurezza/history e altri workstream. |
| [Risoluzione 2026-12-16](risoluzione-20261216/00-INDEX.md) | **#09 e #13 CHIUSI; #08 guardrail chiuso**; #02 infrastruttura 3/3 attiva, #14 implementato/testato su `main` | Restano #01, misure sotto carico #02, #03–07, residui follow-up #08, #10–12, deploy #14, #15 e certificazioni/live acceptance #16–21. |
| [Rossella Izzo clips](rossella-izzo-clips-20261212/00-INDEX.md) | #01 **PARZIALE**: dal 19/12 la retention salta i file tracciati e mette gli altri in quarantena | Le due perdite del 12/12 non hanno ancora causa; #02, #03, #06, #07 e #09 restano aperti. |
| [ClipRender — sottotitoli/font/SFX/GPU](cliprender-subtitles-20261218/00-INDEX.md) | #05/#07/#09 risolti in codice; #06 gate Chronon compilato e testato; #08 parziale | #06 richiede certificazione GPU; #08 build/deploy; #10 batch GPU combinato non ancora eseguito. |
| [Perf max-speed](perf-max-speed-audit-20261216/00-INDEX.md) | #02/#05/#06/#08 hanno fix/deploy; #01 e #04 parziali | Mancano canary e misure post-deploy; #03/#07/#09 e le consegne operative restano aperti. |
| [Ticket prestazioni del 18/12](perf-forensic-20261218/README.md) | #24 implementato e testato lato Producer; #121 cablato localmente; parte dei fix #134–#146 è implementata | Canarie, benchmark, acceptance lato Master/Worker e verifiche sui subrepo restano aperti; #141 è escluso per decisione esplicita. Vedere lo stato per ticket nella README e nei file collegati. |
| [Throughput Garlasco — parità slot](perf-garlasco-longform-20261209/07-pipelinegen-renderinggen-slot-parity.md) | **APERTO**: PipelineGen 3/3, RenderingGen 6 lane/6 socket sane | Allineare a 6/6 dopo il job Ep.04 attivo; verificare il canary Ep.05 e confrontare throughput/lane-wait |

I cinque issue GitHub del progetto `Marcuss-ops/VeloxEditiingg` restano aperti:
gli aggiornamenti del 19/12 sono nei rispettivi commenti. Sono issue umbrella;
non sostituiscono i ticket operativi locali elencati qui.

**Aggiornamento del 2026-12-18 — wave ClipRender (sottotitoli, font, SFX, GPU):**
[cliprender-subtitles-20261218/00-INDEX.md](cliprender-subtitles-20261218/00-INDEX.md)
— CR-05/#150 (segmentazione a pixel reali, max 2 righe, bottom-center, cache
v3), CR-06/RenderingGen #7 (gate pre-NVENC), CR-07/#151 (contratto unico
stroke 3px + shadow 60%), #147 (registry font con SHA-256 e glifi, fine
sostituzioni silenziose), #148 (SFX sincronizzati col light leak, padding
audio corto, sorgenti mute), RenderingGen #6 (certificazione GPU combinata,
bloccata da Vulkan `VK_ERROR_INCOMPATIBLE_DRIVER -9`). Dettaglio problemi e
fix per filo e per segno nel 00-INDEX della wave.

**Aggiornamento del 2026-12-17 10:45Z — batch Garlasco ricerca YouTube:**
[garlasco-youtube-new-20261217/00-INDEX.md](garlasco-youtube-new-20261217/00-INDEX.md)
— 10 video nuovi dalla ricerca YouTube `garlasco` (82 segmenti <=14 s,
trattamento copyright richiesto, 10/10 job `SUCCEEDED`, `verify` 10/10
segments=82 issues=0, job dir `ops/jobs/garlasco_youtube_new_20261217/`) e
**10/10 ticket risolti** (commit `90890c8cf`; BrainRust `8d8895b6b`).
Chiusi: trascrizioni con provenance/lingua attesa (01), builder `max_clip`
fail-closed anche hook/micro (02), gate destinazione con ID e ramo Rap B
escluso (03), gerarchia `media_folder_edges` + ricerca ricorsiva paginata e
backfill (04), speakers rimossi/riparati su 82 asset (05), ricevuta copyright
end-to-end e verifica asset (06), buffering/resume `clips_wait` (07/09),
ricerca YouTube testuale canonica (08), riconciliazione esatta segmenti e
verifica trasformazioni `clips_verify` (10). Staging nuovo job copyright
verde; 82 asset storici: consegna verde, copyright `indeterminate` (nessuna
ricevuta ricostruibile). Runbook aggiornato §0/§2c/§5.
**Fonte di verità:** questo file per lo stato; il ticket per l'evidenza.

**Aggiornamento del 2026-12-16 19:20Z:**
[perf-max-speed-audit-20261216/10-stato-live-e-analisi-job-garlasco-malanga-20261216.md](perf-max-speed-audit-20261216/10-stato-live-e-analisi-job-garlasco-malanga-20261216.md)
— stato live dopo il deploy delle 18:43–19:00 (`pipelinegen` `164648f30`,
`chronon3d_cli` Release, `renderinggen` con `chronon.report: false` e
`native_avcc_sha256` attivo), nessun render post-deploy, e analisi misurata
dei job Garlasco/Malanga del 15–16/12: 34 `script.generate` del 16/12
(15 riusciti, 6 falliti, 13 annullati), 547 min di attesa lane su 363 min di
esecuzione, `VOICEOVER` 83–91% del wall (render GPU + canonico x264), code
finali `remote_final_job` 150–326 s e `audio_compile` 100–262 s. Da consegnare:
`malanga_01`, `garlasco_only_06`, 9 episodi `garlasco_garofano` del 15/12.
Residui aperti: `script_longform_max_concurrent` default 1, `gpu_lanes` 2,
TTL `/ready` 15 s, ticket 03 bloccato da `vcpkg_installed`, ticket 07 aperto.
**Aggiornamento del 2026-12-16 19:40Z — nuova wave di risoluzione:**
[risoluzione-20261216/00-INDEX.md](risoluzione-20261216/00-INDEX.md) — un
ticket `.md` per ogni problema ancora aperto, con causa, passi esatti, verifica
e rollback: 01 lane longform (A/B a 2 corsie), 02 GPU a 3 corsie (daemon C
attivo, mancano commit/restart/parità), 03 TTL `/ready` 15 s, 04 cache per-pass
Chronon (vcpkg ripristinato alle 19:09Z), 05 consegna `malanga_01`, 06 canary
`garlasco_only_06`, 07 consegna 9 episodi `garlasco_garofano`, 08 guardrail
ri-esecuzioni dopo `SUCCEEDED`, 09 retention/VACUUM DB e bug
`incremental_vacuum`, 10 canary e misure di chiusura, 11 `audio_compile` e
`remote_final_job`, 12 estrazione/Drive/materialize, 13 payload v4
`garlasco_only_08`.
**Aggiornamento del 17/12 — velocità render:** stato live, blocco dei
canarini e sequenza per completare in
[risoluzione-20261216/10-P1-canary-post-deploy-e-misure-chiusura.md](risoluzione-20261216/10-P1-canary-post-deploy-e-misure-chiusura.md).
**Aggiornamento del 17/12 — profilo video e assemblaggio:** i
[ticket 16–20](risoluzione-20261216/00-INDEX.md#ticket-sul-profilo-video-aggiunti-il-1712)
coprono rifiuti avcC, doppia codifica degli overlay, riuso, stock e misure
distinte di remux e ricodifica. Il
[ticket 21](risoluzione-20261216/21-P2-verify-agent-tmpfs-saturo.md)
documenta il blocco del gate su `/tmp` e il rilancio su un altro volume.
**Regola di chiusura:** un ticket `RISOLTO` deve contenere uno SHA (o un
comando con output) che lo dimostri. Un ticket senza prova resta `APERTO`.

Gli snapshot (`.r15-build/`, `.pg-fixbuild/`, `.cache/`) non sono fonti:
contengono copie di ticket e non vanno citati.

**Cosa manca a ogni ticket aperto (2026-12-12 19:41Z):**
[APERTI-20261212-COSA-MANCA.md](APERTI-20261212-COSA-MANCA.md) — per ogni
wave: stato, cosa manca esattamente, prova che chiude, e i cinque blocchi
esterni (SSH 51/57, scope M2M, cartella stock, PostgreSQL media, GPU).

**Aggiornamento del 2026-12-13 07:45Z:**
[APERTI-20261213-COSA-MANCA.md](APERTI-20261213-COSA-MANCA.md) — differenze
rispetto al 12-12, **causa della terza svuotata di `ops/jobs`** (cron
`retention_ops_jobs.sh --apply` delle 04:15), i cinque ticket chiudibili senza
accessi esterni e l'ordine di lavoro aggiornato.

**Archivio e piano di chiusura:** [CHIUSURA-20261210.md](CHIUSURA-20261210.md)
— 74 ticket archiviati il 2026-12-10: 56 in quattro wave chiuse
(`cleanup-2026-11-24`, `refactor-p0-2026-11-26`, `refactor-audit-2026-11-21`,
`audit-2026-12-05`) e 18 del 2–5 dicembre in
[`archive/2026-12-02-03-05/`](archive/2026-12-02-03-05/). Per ogni ticket
ancora aperto elenca cosa manca, come si chiude e quale prova lo chiude. I
ticket archiviati non contano come lavoro aperto.

## Ticket del 2026-12-16

- [Audit forense velocità massima e sprechi — verdetto su `perf-waste-20261216` e piano completo](perf-max-speed-audit-20261216/00-INDEX.md)
  — **9 ticket APERTI** verificati su DB SQLite live, ELF `/usr/local/bin/chronon3d_cli`, `nvidia-smi`, systemd, journald e codice sorgente:
  binario `chronon3d_cli` in produzione compilato **`Debug` (`-O0`, 2,71 GB)** + leak `+9 registry_live_handles/frame` + `chronon.report: true` (P0),
  attivazione fast-path `pipeline.native_avcc_sha256` (`remuxCanonicalV3` già nel codice vs 1,81 h/giorno di x264, avg 6.445 ms/clip) (P0),
  cache GPU layer statici/testo/ombre/SDF mask Chronon post-Release (P0),
  fix drift `chronon3d-b.service` + VRAM Whisper (2,24 GB)/Ollama + **675 re-render duplicati** cross-episodio + scaling a 3–4 corsie GPU (P0),
  massima velocità su **tutti** gli endpoint (`/status` + long-poll, `/script/preflight` 7,2s, `/script/generate` 3,1s, `/ready` 3,1s, `/clips/transcript` 2,9s, `/assets/:id/assets` 682ms) (P0),
  fix atomico race `Retry` (`QUEUED` + **11.362 `RUNNING`**) + notifica `LongformLane` + stop bomba DB **1,04 GB `JOB_CLAIMED`** (`worker_metrics.go:104`) + retention `jobs.db` (2,45 GB) e `api_requests.db` (755 MB) (P1),
  `audio_compile` / `rust audio_render` **133,8 s → <10 s** + **3.079 upload Drive asincroni** + YouTube NVENC/single-pass + `asset.text.materialize` (P1),
  fix reale dei 3 bug sui 6 job falliti (`media_preflight.go:565-570`, `LOCAL_ENCODE_FORBIDDEN (window_past_source)`, timeout `veloxmanager.duckdns.org` mal classificato `REMOTE_CAPABILITY_MISSING`) (P1),
  valutazione architetturale render per capitoli vs cache cross-episodio (P2).
- [Sprechi misurati nei job del 16 dicembre — piano velocità](perf-waste-20261216/00-INDEX.md)
  — **8 ticket APERTI** con numeri dai job reali: cache layer statici/testo
  Chronon (P0, 11,93 ore-corsia di render), più corsie GPU (P0, coda p90
  2.301 s), lane longform + deferral + race `Retry` (P1, 16.869 deferral e
  250.745 warning), render unico per episodio (P1, 83 render→1), estrazione
  clip single-pass e riuso tra episodi (P1, 3 transcode/clip, 20–38 clip
  comuni), preflight errori a fine corsa, endpoint `/status` leggero
  (P2, 2,2 h CPU di polling su `/full`), log e retention DB.
- [Postmortem sessione clip del 16 dicembre](postmortem-sessione-20261216/00-INDEX.md) — **Stato chiusura 2026-12-16: 9/9 RISOLTI**
  — 9 ticket su tutti i problemi della sessione clip (batch 15 job, extra Yaya
  e 3 video Bugalalla): builder duplicato e hook da 16 s oltre il limite 15 s,
  metadati canale YouTube troncati con `--flat-playlist`, trascrizioni HTTP 502
  senza retry/fallback, aggiunta clip a video già processato senza flusso
  append/dedupe, interviste lunghe senza soglia di copertura, monitoraggio batch
  con timeout 540 s ed exit 0 su job running, helper cue ad hoc e quoting
  annidato, verifica Drive/indice duplicata e fragile per job split, trascrizioni
  auto-tradotte preferite all'originale.

## Ticket del 2026-12-15

- [Postmortem completo sessione Codex del 15 dicembre](postmortem-sessione-20261215/00-INDEX.md)
  — 13 ticket dettagliati (causa radice, piano passo-passo e cambiamenti
  strutturali) su tutti i problemi emersi nella sessione
  `codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`: gate
  `cmd/archcheck` rosso su `origin/main` (4 `pkg_size`), proiezione
  `ResolvedScenes` obsoleta in `FinalJobAudioInput`, provenienza byte TTS /
  pitch / invalidazione selettiva, epilogo 724s su clip 62s scoperto al 98%,
  onboarding stock rotto (`canonical AssetCommitter`) e pool Drive misti
  (24/240), 2–3 frame mancanti in coda al final job, debito
  `percheck_media_identity_no_location_fields`, identità multi-placement e
  `master_asset_bridge`, mix audio / budget editoriale reale, lineage episodio /
  `allow_script_overlap`, frammentazione git/worktree / disco 99% / `overlayjoin`
  / `gitleaks`, flakiness test concorrente YouTube, e guardrail operativi
  anti-spreco.
- [Garlasco risoluzione canarino del 15 dicembre](garlasco-risoluzione-20261215/00-INDEX.md)
  — ticket operativi 01–14 aperti durante la sessione sul canarino Ep.01.

## Ticket del 2026-12-13

Tutti chiusi nel codice il 2026-12-13; restano solo le verifiche su job reali.

- [sauce-walka-series-20261213/00](sauce-walka-series-20261213/00-INDEX.md)
  — nove ticket dai blocchi della serie Sauce Walka: `index` di
  `stock_bindings` incoerente fra preflight e runtime, binding ambiguo
  asset+cartella, minimo parole che chiude il job per una parola, generazione
  segmento vuota, `vignette` accettata da Script e rifiutata dal renderer,
  clip con tracce `READY` e zero cue (questi sei **CHIUSI nel codice**), più
  tre aperti: tetto di 50 segmenti che impedisce di allungare il video,
  submit rifiutato con "server non pronto" mentre `/ready` risponde 200, e
  stima di durata del builder che sbaglia di 2-5 minuti (3 su 4 cut consegnati
  sotto il minimo di 35 minuti).
- [stock-db-locked-20261213/01](stock-db-locked-20261213/01-database-locked-chunk-publish.md)
  — `database is locked` su `MarkArtifactPublished` di un chunk stock
  (`job_1797177606264359454_6901ba8c`): il job fallisce dopo upload riuscito.
  **CHIUSO nel codice**: retry su `SQLITE_BUSY` (`internal/platform/sqlite/busy.go`).
- [effects-subs-plate-20261213/00](effects-subs-plate-20261213/00-INDEX.md)
  — effetti sotto la soglia visibile, `clips/process` senza effetti, plate dei
  sottotitoli nel fingerprint. **Tutti RISOLTO in `2fcfeb105`**: test e
  `payloadlint` rieseguiti il 13/12 (dettaglio in §"Chiusure del 2026-12-13").

## Ticket del 2026-12-14

- [Garlasco longform del 14 dicembre](garlasco-longform-20261214/00-INDEX.md)
  — 14 ticket con evidenza, piano di correzione e prove di chiusura.

Aperti: sprechi e misure cieche trovate leggendo il codice dopo l'analisi dei
job del 10–14 dicembre. I fix nel repository sono completati e testati; restano
le misure post-deploy e la configurazione Prometheus esterna. Dettaglio e
checklist: [indice della wave](perf-waste-20261214/00-INDEX.md).

- [perf-waste-20261214/00](perf-waste-20261214/00-INDEX.md) — otto ticket:
  il report degli sprechi non vede i render doppi (identità del render mai
  valorizzata), i byte dei trasferimenti per clip non sono registrati, l'hash
  della sorgente viene rifatto a ogni materializzazione, il resume conta due
  volte le metriche TTS, l'hit rate della cache render non è raccolto,
  `audio_post` lancia un ffmpeg per segmento, `admin performance-report` non
  trova i job (handle del database sbagliato), e `script_gemma` somma chiamate
  parallele e appare come il 98% del wall.
- [Piano esecutivo prestazioni](perf-waste-20261214/12-piano-esecuzione-completo.md)
  — checklist di completamento per le ottimizzazioni emerse dal report del
  14/12; include misure, verifiche e dipendenze esterne.
- [Cache parziale YouTube](perf-waste-20261214/09-youtube-cache-parziale.md)
  — implementata e testata; resta la misura live 10 hit + 2 miss.
- [Fallback YouTube](perf-waste-20261214/10-youtube-fallback-errori-e-budget.md)
  — fallback duplicato soppresso dopo staging fallito; classificazione yt-dlp
  completa e misure tentativi/byte restano aperte.
- [Fanout YouTube incrementale](perf-waste-20261214/11-youtube-fanout-incrementale.md)
  — overlap staging/taglio implementato e testato; resta misura live.
- [Preflight permessi CAS](perf-waste-20261214/13-preflight-cas-permessi.md)
  — host e UID locale verificati; il preflight ora prova `open` sotto l'UID
  Producer prima del render. Restano replay live e Worker remoto.
- [BrainRust: regressioni rilevate dalla suite](perf-waste-20261214/14-brainrust-test-regressions.md)
  — fixture H.264 non compatibili, binding chart e UD corretti; test mirati
  verdi, suite completa ferma sulla fixture indipendente del ticket 15.
- [BrainRust: fixture entità Italia](perf-waste-20261214/15-brainrust-fixture-entity-italia.md)
  — mismatch riprodotto con e senza GLiNER; riallineare contratto MEDIA_OUTLET
  e recupero della mention Italia dentro una span WORK.
- [PipelineGen: build e drain deploy](perf-waste-20261214/16-deploy-clean-build-e-drain.md)
  — deploy completato dopo drain; `/health`, `/ready`, SHA live e manifest
  BrainRust verificati. Restano benchmark pre/post e verifiche su host remoti.

### Chiusure del 2026-12-13

Verificate in questa passata su `HEAD` `61fdbe67a`; il codice di ogni chiusura è
un antenato di `HEAD`.

| Wave | Ticket | Commit | Prova rieseguita il 13/12 |
|---|---|---|---|
| effects-subs-plate | 01, 02, 03, 04 | `2fcfeb105` | `go test` su `kernel/script`, `payloadcheck`, `cliprender`, `localization`, `cmd/payloadlint` (5/5 ok); `payloadlint` su R24/R25/R26 → 6 warning `EFFECT_NEARLY_INVISIBLE` |
| rossella-izzo-clips | 04 copyright | `f6900628d` | `reprocessed.tsv` 23 righe; `go test ./internal/platform/media/rustexec/ -run 'Copyright\|CutAndNormalize'` ok |
| rossella-izzo-clips | 05 admin cwd/CAS | `f6900628d` | `go test ./internal/platform/config/ -run 'DataDir\|ResolveDefaultConfigPath'` + `go test ./cmd/admin/internal/drive/ -run TestGuardCASPath` ok |
| rossella-izzo-clips | 08 cue duplicati | `f6900628d` | `go test ./internal/platform/youtube/ -run TestParseVTT` → 18 test ok |
| cliprender-demo | 04 trim | `8f75ef013` | superato da `cliprender-styles/04` (`trim` in `request.go`, `trim.go`); `go test ./internal/capabilities/cliprender/` ok |
| consolidation | 09 `1.1x` | `ec003941c` | `go test ./internal/capabilities/scripts/ -run TestEstimateAppliesThePayloadRateMultiplier` ok |

Correzione trovata in questa passata: `go test ./internal/capabilities/cliprender/`
era **rosso** in `HEAD`. `effects_test.go` pinna la vecchia tabella dei campi
obbligatori (`halftone` senza `angle`, `glow`/`bloom` con un solo campo,
`lens_distortion` senza `curvature`). Il test è stato allineato al contratto del
renderer; nessuna soglia è stata allentata.

## Passata del 2026-12-12

**Archiviati oggi: 18 ticket in 6 wave** (file in `<wave>/archive/`, banner
`ARCHIVIATO 2026-12-12`, link aggiornati nell'indice della wave).

| Wave | Archiviati | Prova |
|---|---|---|
| [semantic-benchmark-20261212](semantic-benchmark-20261212/00-INDEX.md) | 01, 02, 08, 09, 11 | preflight 12/12 `ok=true` con fallback `boxe`; `report_test.go`; 6 test dello scorer; `RejectedScenes` + probe |
| [sfx-20261212](sfx-20261212/00-INDEX.md) | 01, 02, 03, 05 | 344/344 SFX con path locali; proiezione `READY`; `/ready` 200; ricetta endpoint |
| [belen-live-20261212](belen-live-20261212/00-INDEX.md) | 01 | deploy `b059f17d1`, `/ready` 200 `git_dirty=false`, preflight exit 0 |
| [audit-lean-180-20261207](audit-lean-180-20261207/00-INDEX.md) | 01, 03, 04, 05 | misure live del 2026-12-07: 0 CHECK, 268 righe chiuse, 0 dead letter, 12.810 vettori potati |
| [crime-today-reruns-2026-11-30](crime-today-reruns-2026-11-30/00-INDEX.md) | 04 | retention ObjectStore + scratch GC del 2026-12-02, 87 GiB liberi |
| [audit-lean-20261207](audit-lean-20261207/00-INDEX.md) | 05, 10, 11 | run `encode=0` con 61/61 segmenti copy; timer retention 03:30:55Z con `freelist_count=0`; 120 MB in quarantena e 1,7 GB di parziali rimossi |

**Nessuna wave è stata spostata in blocco.** Le wave chiuse, o con il solo
residuo dichiarato fuori wave,
(`produzioni-20261206`, `stock-belen-stefano-20261210`,
`de_gennaro_contorno_20261204`, `drive-and-objectstore-cleanup-2026-12-02`,
`ops-hardening-2026-11-26`) restano in sede perché `ops/`, i payload o altri
ticket le usano come riferimento (regola §5.4 di CHIUSURA). Sono
`CHIUSO-IN-SEDE` e non contano come lavoro aperto.

### Aperti reali al 2026-12-12

| Wave | Aperti | Prossimo passo che sblocca |
|---|---|---|
| [2026-12-07 packet-copy](2026-12-07-render-packet-copy-avcc-asset-condiviso.md) | 1 (P0) | eviction della cache `cb391896…` sul Worker 57 e replay r4e |
| [incident-2026-12-09](incident-2026-12-09/00-INDEX.md) | 01–15 (deploy), 16, 17 | deploy 51/57, scope M2M, split PREPARE |
| [incident-2026-12-10](incident-2026-12-10/00-INDEX.md) | 03 (P0) | lease/sessione del Worker 57, poi retry del payload |
| [audit-lean-20261207](audit-lean-20261207/00-INDEX.md) | 01–04, 07, 08, 12, 14, 15, 16 | replay live 01/02/03, handoff pre-audio 08, scope `social.channels.read` 16 |
| [audit-lean-180-20261207](audit-lean-180-20261207/00-INDEX.md) | 02, 06, 07 | fallback whole-scene TTS, `ollama/generate`, 482 file Drive |
| [bonifica-wave2-2026-11-27](bonifica-wave2-2026-11-27/00-INDEX.md) | 4 OPEN, 4 PARTIAL, 1 BLOCKED | cyclo budget, alias legacy, raggiungibilità planner |
| [2026-12-03-baseline](2026-12-03-baseline-audit-closure/00-INDEX.md) | CI (A), 4 non misurati | push autorizzata; `golangci-lint` assente sull'host |
| [2026-12-04-speed-wave](2026-12-04-speed-wave/00-INDEX.md) | 01, 07 BLOCCATI; 02–04 da misurare | protocollo Master v2; patch in `DataServer` |
| [structural-fixes-2026-12-03](structural-fixes-2026-12-03/00-INDEX.md) | prove live | longform su Master 51 e upload Drive |
| [drive-locale-20261207](drive-locale-20261207/00-INDEX.md) | 05 live | misure su run nuove |
| [crime-today-reruns-2026-11-30](crime-today-reruns-2026-11-30/00-INDEX.md) | 01–03 | causa radice rotazione clip, ASS localizzato, conteggi |
| [totti-ilary-certification](totti-ilary-certification-2026-11-30/00-INDEX.md) | 25, 26; 31, 35, 36 PARZIALI | timing pin mappe, preflight worker-fetch, VRAM |
| [mike-tyson-10lang](mike-tyson-10lang-2026-11-28/00-INDEX.md) | 01, 02, 06, 08 | certificazione progressiva e smoke positivo |
| [final-acceptance-20261210](final-acceptance-20261210/00-INDEX.md) | 05 BLOCCATO | cartella stock di test |
| [audit-2026-12-09-strutturale](audit-2026-12-09-strutturale/00-INDEX.md) | B3–B5, C2–C3, D2–D5 | misure sugli host 77/51/57 |
| [perf-clips-20261210](perf-clips-20261210/00-INDEX.md) | 05, 09, 10, 13 | lease renew, deploy, probe a host idle |
| [perf-extraction-20261210](perf-extraction-20261210/00-INDEX.md) | misure live | daemon Whisper, outbox, NVENC |
| [perf-garlasco-longform](perf-garlasco-longform-20261209/00-INDEX.md) | 6 | lane GPU, doppia codifica, coalescing |
| [cliprender-demo-20261210](cliprender-demo-20261210/00-INDEX.md) | 02, 03, 04, 08, 09 | audio mono, delivery, trim, build tree |
| [cliprender-styles-20261211](cliprender-styles-20261211/00-INDEX.md) | 05, 07, 08, 09, 10, 11 | trim nativo, maschera Chronon, build-id, golden, blur |
| [asset-prewarm-20261210](asset-prewarm-20261210/00-INDEX.md) | 06 | deploy e verifica sul Worker 57 |
| [consolidation-20261211](consolidation-20261211/00-INDEX.md) | 9 | push, deploy, DB media, selftest |
| [cross-repo-waste-audit](cross-repo-waste-audit-20261211/00-INDEX.md) | 17, 18 PARZIALI + misure | fix GPU nel WIP, mappe |
| [entity-image-runtime](entity-image-runtime-20261211/00-INDEX.md) | 07, 10, 11, 12 (06/08/09 chiusi dopo) | linking, finalità doppia, gate, canary |
| [semantic-benchmark](semantic-benchmark-20261212/00-INDEX.md) | 03–07, 10, 12 | motore BrainRust; runner reale; lint live |
| [belen-live-20261212](belen-live-20261212/00-INDEX.md) | 02–06 | prefetch Drive ID, word budget, guardrail intro, fixture, SFX canary |
| [belen-stefano-postmortem](belen-stefano-postmortem-20261211/00-INDEX.md) | 01–14 CHIUSO-CODICE | push, deploy 51/57, canary 3/3, misure live |
| [2026-12-11-saucedat-stock](2026-12-11-saucedat-stock/00-INDEX.md) | 01–07 rollout | push `main`, build pulita, `/ready`, preflight e job controllato |
| [sfx-20261212](sfx-20261212/00-INDEX.md) | 04, 06 | rebuild `chronon3d_cli`; guardia di deploy completa |
| [rossella-izzo-clips-20261212](rossella-izzo-clips-20261212/00-INDEX.md) | 01 parziale al 19/12; 02, 03, 06, 07, 09 aperti (04, 05, 08 chiusi il 2026-12-13) | guardia retention su file tracciati corretta; due perdite del 12/12 ancora senza causa, più soft-cancel YouTube, `folder_path`, admin env, reindex ed errori transitori |
| [effects-subs-plate-20261213](effects-subs-plate-20261213/00-INDEX.md) | tutti risolti (01–04) | soglie di percettibilità per ogni tipo, guardrail `EXTRACTION_HAS_NO_EFFECTS`, plate nel fingerprint; SSIM 0.9112 vs 1.0000 |

### Stato live al 2026-12-12 19:41Z (misurato)

| Componente | Stato |
|---|---|
| Producer 77 | release **`8317b62b7`**, build 18:23:55Z, avvio 18:27:13Z, PID 288282, `git_dirty=false`, `/ready` **200**, binario `8bb49979c7…` |
| Checkout `refactored` | HEAD **`8ea41e9a5`** (19:40:19Z), `origin/main` `8e23c8164`: **1 commit di scarto** (0 alle 19:39Z), **14 file sporchi**, tutti in `semantic-benchmark-20261212/` (docs e `results/`) |
| Fix in produzione | `ec003941c`, `059cb69aa`, `207195c7a`, `e61ad3498`, `bcf329e9a`, `52320b2ac`, `f796185a5`, `d1b758a65`, `cbd857251`, `dea7ff943`, `38df7e741`, `6738fb956`, `d177b02c1`, `f92d4ac3a` sono antenati di `8317b62b7`; **`14e44879f` non lo è** |
| Deploy | Il Producer è 5 commit dietro `HEAD`: i fix più recenti non sono distribuiti |
| Job Belén | ultimo run 10:07Z morto al 40% (`ASSET_CONTENT_MISMATCH`, ticket 02); il canary non è ancora ripartito |

**Wave ClipRender stili 2026-12-11:** nuovo indice
[`cliprender-styles-20261211/00-INDEX.md`](cliprender-styles-20261211/00-INDEX.md).
Implementati catalogo stili JSON versionato, override con presenza esplicita,
registro unico dei preset sottotitoli (burn + ASS), endpoint read-only
`GET /api/clips/render/styles`, trim nel payload, normalizzazione audio mono
senza SFX artificiale e policy `destination.drive`
(`none|optional|required`). Restano aperti, con procedura dettagliata, il trim
nativo RenderingGen/Chronon (ticket 05), la matrice maschera Chronon (07),
build-id/archivio prove (08), galleria golden (09), blur/ordine effetti (10) e
il test preesistente del routing immagini (11).

**Aggiornamento 2026-12-11:** tre commit chiudono lavoro che era rimasto nel
working tree: `d177b02c1` (identità Drive e upload in place, durata misurata
dallo stream video, riconciliazione delle durate all'handoff), `6738fb956`
(prewarm cache-only a t=0, split `PREPARE` `on` con fallback seriale) e
`f92d4ac3a` (epoca del renderer nella fingerprint, `execution.force`,
contatori della maschera nel sidecar). Sono commit locali: `main` è 19 commit
avanti a `origin/main`. Restano push, deploy, canary e misure live.

**Aggiornamento 2026-12-12 19:41Z:** il push è stato fatto (0 commit di scarto
fino alle 19:39Z) e il Producer gira `8317b62b7` con quei commit dentro. Restano
**solo** canary e misure live: dettaglio in
[APERTI-20261212-COSA-MANCA.md](APERTI-20261212-COSA-MANCA.md).

### Stato live al 2026-12-13 07:45Z (misurato)

| Componente | Stato |
|---|---|
| Producer 77 | release **`e308476e5`** = **HEAD**: build 2026-12-12T19:53:15Z, avvio 2026-12-13T07:25:05Z, PID 2912, `git_dirty=false`, `/ready` **200**. **Il debito di deploy del Producer è chiuso.** |
| Checkout `refactored` | HEAD `e308476e5`, `origin/main` `8e23c8164`: **2 commit di scarto** (`8ea41e9a5`, `e308476e5`). `git status`: 2234 voci = **2205 `D`** (8 directory di `ops/jobs/`), 21 `M` (`docs/tickets/`), 8 `??` (payload rossella) |
| `ops/jobs` | **8 directory cancellate** dal cron `retention_ops_jobs.sh --apply` delle 04:15 (2205 file tracciati, 34 MiB, tutti recuperabili da `HEAD`). Ripristino: `git checkout -- ops/jobs`. Dettaglio e fix: [APERTI-20261213](APERTI-20261213-COSA-MANCA.md) §3 |
| Fix in produzione | `14e44879f` (probe TTS pre-fan-out) **non è antenato** di `e308476e5`: `audit-lean-180/02` invariato |
| Blocchi esterni | B1–B5 **tutti aperti**, nessun cambiamento rispetto al 12-12 |
| Push | 2 commit non pubblicati: `consolidation-20261211/02` riapre per il Producer |

## Aree

| Area | Indice | Stato |
|---|---|---|
| Audit Lean 2026-12-07 | [audit-lean-20261207/00-INDEX.md](audit-lean-20261207/00-INDEX.md) | **05, 10, 11 RISOLTI e ARCHIVIATI** (2026-12-12, banner e link aggiornati; riferimenti in `docs/operations/` riscritti); 01–04 committati e attivi sul Producer (`f8a209bfe`, `62106c09d`, `46ff765e1`, speed-wave 08 `22ee66ac2`/BrainRust `1a590d9`); 16 deployato (`d1b758a65`) ma bloccato dallo scope M2M; 07/12 parziali; 08 aperto; 14 decisione di prodotto; 15 credenziale SSH. Restano 01–04, 07, 08, 12, 14–16 |
| Audit Lean 180 domande 2026-12-07 | [audit-lean-180-20261207/00-INDEX.md](audit-lean-180-20261207/00-INDEX.md) | 7 ticket da misure live del 7/12. **CHIUSI E ARCHIVIATI 2026-12-12**: **01** P0 `location_kind` (155 immagini, 524 eventi Drive, 0 CHECK su run nuove), **03** (268 righe terminali chiuse, fallimento live con `finished_at`), **04** (450 dead letter replay + 217 immagini riparate + 85 indicizzate), **05** (12.810 embedding `DELETED` potati). **06 PARZIALE**: `remote_final_job` chiuso (5 operation, 183% nominale su run live), resta aperto `ollama/generate`. Restano **02** parziale (probe pre-fan-out fatto, resta il fallback whole-scene) e **07** (482 file Drive, decisione operativa irreversibile) |
| Produzioni 2026-12-06 | [produzioni-20261206/00-INDEX.md](produzioni-20261206/00-INDEX.md) | **01–27 chiusi e in sede** (`CHIUSO-IN-SEDE`: referenziati da `ops/jobs/`); 03 e 05–27 distribuiti su Master 51 / Worker 57 (`71e2936b`, `1f39a3f5`); 21 verificato live sul binario `9d3db8485` (11:51Z) |
| Drive → locale 2026-12-07 | [drive-locale-20261207/00-INDEX.md](drive-locale-20261207/00-INDEX.md) | 01–04 implementati in `cbd857251` (non distribuiti): policy autorevole sulle immagini entità, indice `drive_id → sha256` per le clip, snapshot TTL del pool stock con marker cross-process, clip VidRush intermedie, GC che tiene le cache mentre un run è vivo. 05 implementato in `c4fe57a93` e completato in `dea7ff943`: `output.delivery.drive: required\|optional\|none` (default `required`; `optional` consegna dal Master senza attesa e senza far rientrare il composito sul Producer, `none` non consegna). Verifiche: `make verify-main` verde; restano le misure live |
| ClipRender stili 2026-12-11 | [cliprender-styles-20261211/00-INDEX.md](cliprender-styles-20261211/00-INDEX.md) | **nuovo**: catalogo stili versionato, preset sottotitoli unificati, trim, audio mono, delivery per richiesta. 6 ticket chiusi nel codice; 5 aperti con procedura (trim nativo, maschera Chronon, build-id/archivio, golden, blur/ordine). Un test preesistente del routing immagini resta rosso (ticket 11) |
| Incidente 2026-12-09 (15 ticket) | [incident-2026-12-09/00-INDEX.md](incident-2026-12-09/00-INDEX.md) | **nuovo**: 5 P0 (probe ffprobe, split-brain di processo, build pulita, GOP grid, cache overlay), 9 P1/P2 (preflight, long-form, release tree, Drive/M2M, catalogo, durata, duplicazione testo, ledger, telemetria tempi). Legge `38a9a640f` con 55 file non committati: la bonifica è il primo passo |
| Audit strutturale 2026-12-09 (7 ticket) | [audit-2026-12-09-strutturale/00-INDEX.md](audit-2026-12-09-strutturale/00-INDEX.md) | **nuovo**: piano a 22 attività mappato su codice e ticket esistenti. **A4 chiuso qui**: il preflight ora valuta i cue nella finestra resa (`SOURCE_SUBTITLES_OUT_OF_WINDOW`) e il render fallisce prima del lavoro costoso. A1/A2/A3/A5/A6/C1 verificati nel repo con residuo esterno (deploy, submodule, property test, release); B3/B4/B5/C2/C3/D2/D4/D5 hanno procedura completa e misure da eseguire sugli host |
| Perf longform Garlasco 2026-12-09 | [perf-garlasco-longform-20261209/00-INDEX.md](perf-garlasco-longform-20261209/00-INDEX.md) | **nuovo**: 2 P0 di throughput (lane GPU, doppia codifica NVENC→x264), 1 P0 solo payload (`force_refresh`/concurrency), 1 P1 di decisione editoriale (65 unità di render, coalescing), 1 P2 di osservabilità (`scene_ready_wait`), 1 P2 (blur/CPU). Misure live del job v2 + verifica nel codice; nessuna modifica applicata |
| Perf estrazione 2026-12-10 | [perf-extraction-20261210/00-INDEX.md](perf-extraction-20261210/00-INDEX.md) | **nuovo**: 9 ticket su daemon Whisper, outbox seriale, pin di concorrenza, filtri FFmpeg, NVENC, pipelining stock, staging, identità ASR e `write_summary`. Misure del 2026-12-10: riordino `fps` provato byte-identico; hash NVENC `d188d02a…` misurato e diverso sia da `fee62853…` sia dal `35a3a19f…` del benchmark |
| Perf audit 2026-12-10 (18–30, 32) | [perf-audit-20261210/00-INDEX.md](perf-audit-20261210/00-INDEX.md) | **codice completo**: 18–30 in `HEAD` (`refactored` `6f8b4b9d3`/`0b4d53353`, `VeloxEditiingg` `4509c8be` + `f52a42b5`, `RenderingGen` `a0c414e`, `BrainRust` `6b0409e` + `07caec1`); merge con i fix asset Codex in `integration/20261210` (`f7cdd82ac`, build `3220388458…`). Live: embedding text CUDA + SigLIP 1152d, Chronon B session reuse, manifest globale disattivato; Producer `1d0a19ff9` (mainline `223e7f119` + fix asset Codex, deploy 19:59Z, `/ready` ok, 0 job), RenderingGen `a0c414e` e set BrainRust completo `07caec1` installati e verificati. Restano Master 51/Worker 57 (SSH), manifest BrainRust completo, canary enforce e misure. Il job Belén/Stefano resta aperto: due remote job `CANCELLED` durante `asset_preparation` sul Worker 57, con asset diversi ([incidente 03](incident-2026-12-10/03-remote-final-job-cancelled-asset.md)). `SPLIT_PREPARE` è `on` di default con fallback seriale (`6738fb956`); `-ss` resta una guardia motivata |
| Perf clip/stock 2026-12-10 | [perf-clips-20261210/00-INDEX.md](perf-clips-20261210/00-INDEX.md) | **nuovo**: 7 ticket su Whisper, outbox, concorrenza payload, filtri, stock publish, NVENC e `write_summary`. 01–05 e 07 risolti nel codice (05 da distribuire e misurare su job reale); 06 **chiuso non attivabile**: NVENC produce `3bfc8edd…`/`02dd5a97…`, non `fee62853…`; 08 corregge il metodo di hash `avcC` |
| Accettazione finale 2026-12-10 | [final-acceptance-20261210/00-INDEX.md](final-acceptance-20261210/00-INDEX.md) | **nuovo**: esito dei 7 test finali. **02 PASS** (Rust 187 test, Go tutti i package), **06 PASS** (20/20 clip, un solo `avcC` `7201ce80…`), **01 PASS con fix** (trovato e corretto l'esaurimento cgroup: `TasksMax=64` → 256 e `ffmpeg -threads 2`), **7.4 PASS con fix** (preflight interrogava `/api/workers`, route inesistente: ora 16 PASS / 0 FAIL / 5 SKIP). **03 PASS funzionale** (20/20, 0 failed; latenza 176–207 s al ticket perf-clips 10). **04 PASS funzionale** (18/18, Drive 18/18, indice 54/54; post-delivery 41 s al ticket 12). **05 BLOCCATO**: serve una cartella stock di test (ticket 02 §7). **NVENC**: non applicabile (ticket perf-extraction 05). Soglia ASR portata a 6,0 s (ticket 04, Opzione A) |
| Postmortem Belén/Stefano 2026-12-11 (14 ticket) | [belen-stefano-postmortem-20261211/00-INDEX.md](belen-stefano-postmortem-20261211/00-INDEX.md) | **codice chiuso in `ec003941c`**: PTS marker, certificazione clip, gate entity-images, WPM per lingua + `1.1x`, lock deploy/restart, env CLI e GC marker, size stock catalogo-first. 01/03/07/08/09/10/11/12/13/14 `CHIUSO-CODICE`; 05/06 `RISOLTO-CODICE` da upstream. Restano push, deploy, canary 3/3 e misure live |
| Consolidamento 2026-12-11 (9 ticket) | [consolidation-20261211/00-INDEX.md](consolidation-20261211/00-INDEX.md) | **nuovo**: i problemi incontrati durante l'esecuzione — sessioni concorrenti, `main` non pubblicato, DB media non raggiungibile, binari non tracciati, selftest deploy, ratchet SQL `assetreconcile`, misure live bloccate, merge Velox, `1.1x` ignorato. Ogni ticket: causa, procedura passo-passo, verifica, criteri e rollback |
| Audit trasversale sprechi 2026-12-11 | [cross-repo-waste-audit-20261211/00-INDEX.md](cross-repo-waste-audit-20261211/00-INDEX.md) | verifica delle 32 voci/4 wave sui repository mantenuti (checkout rimossi e publisher sociale su altra macchina esclusi). **Aggiornamento 2026-12-11:** 01/04/08/22 `CHIUSI` nel codice e testati; 02/03 già risolti; 16 Parti A+B+C chiuse; 17 `PARZIALE` (fix GPU solo nel WIP); 18 `PARZIALE` (Parte B rig chiusa con `7b0901c`, resta la Parte A mappe). Restano misure, deploy e canary esterni. |
| Entity-image runtime 2026-12-11 (12 ticket) | [entity-image-runtime-20261211/00-INDEX.md](entity-image-runtime-20261211/00-INDEX.md) | **wave 1 (01–05)**: **01** cache vuota che azzerava le entità (fix + 3 test); **02** cascata PERSON Commons/SearXNG; **03** filtro di riuso allineato e **3 falsi positivi Belén ritirati** (backup 521 MB, `integrity ok`); **04** decisione registrata, 312 non eseguita; **05** payload applicato. **wave 2 (06–12, analisi del 2026-12-11)**: **06 CHIUSO** (`207195c7a`), **07** linking prima del ritratto (niente `Domenica In portrait`), **08 CHIUSO** (`e61ad3498`, ritratti per scena + `runSeed`), **09 CHIUSO** (`059cb69aa`, CAS immutabile), **10** due finalità ritratto/contestuale, **11** gate di copertura e contatori, **12** runbook canary. Preflight ancora bloccato dai **21 errori PTS** dei clip stock: restano deploy, normalizzazione stock e canary |
| Semantic benchmark 2026-12-12 (12 ticket) | [semantic-benchmark-20261212/00-INDEX.md](semantic-benchmark-20261212/00-INDEX.md) | **05/12 archiviati**: 01 preflight plate (12/12 verdi), 02 fallback pool, 08 report adapter, 09 scorer gold, 11 scene rifiutate. Motore 12/12 sul contratto, ma **persons 21/22, alias 44/77, falsi PERSON 4**; restano 03–07 sul motore BrainRust, 10 runner (job reale non eseguito) e 12 lint (codice chiuso, live da rifare). Verificate chiuse su `059cb69aa`: `required:false`, seed delle foto, immutabilità CAS |
| SFX overlay 2026-12-12 | [sfx-20261212/00-INDEX.md](sfx-20261212/00-INDEX.md) | **01/02/03/05 archiviati**: 344/344 SFX con path locali, proiezione `READY`, `/ready` 200. Restano 04 (fix in Chronon3d, rebuild `chronon3d_cli` mancante) e 06 (stash di sessione, guardia di deploy parziale) |
| Rossella Izzo clip 2026-12-12 | [rossella-izzo-clips-20261212/00-INDEX.md](rossella-izzo-clips-20261212/00-INDEX.md) | **01 parziale**: guardia retention su tracciati provata il 19/12, restano senza causa due perdite del 12/12. **02, 03, 06, 07, 09 aperti**. **04** (`copyright`), **05** (`admin` cwd/CAS) e **08** (cue duplicati) chiusi il 2026-12-13 |
| Effetti clip e plate sottotitoli 2026-12-13 | [effects-subs-plate-20261213/00-INDEX.md](effects-subs-plate-20261213/00-INDEX.md) | **tutti e 4 risolti nel codice**: **04** plate nel fingerprint di localizzazione (`internal/capabilities/localization/fingerprint.go`); **02** soglie `EFFECT_NEARLY_INVISIBLE` per ogni tipo + grid, con warning sui payload reali R24/R25/R26; **01** unità documentate e provate (SSIM 0.9112 con `fx-chromatic` amount 6; `amount 0.18` produce lo **stesso** asset del render senza effetto, `cliprender_89c1fd8afd31a539e5077b8c`); **03** confine `clips/process` documentato nei 6 README + guardrail `EXTRACTION_HAS_NO_EFFECTS` in `cmd/payloadlint`. Test rieseguiti il 2026-12-13 (5/5 ok). Restano le misure live sugli host: il deploy è registrato nella wave |
| Stock SauceDatTV 2026-12-11 | [2026-12-11-saucedat-stock/00-INDEX.md](2026-12-11-saucedat-stock/00-INDEX.md) | 90 clip su Drive, 01–07 `CHIUSO-CODICE/TEST`; rollout aperto: push `main`, build pulita, `/ready`, preflight e job controllato |
| Incidente 2026-12-10 | [incident-2026-12-10/00-INDEX.md](incident-2026-12-10/00-INDEX.md) | 01 e 02 chiusi; 03 aperto: il Worker 57 cancella i remote job in `asset_preparation` |
| Belén live 2026-12-12 (6 ticket) | [belen-live-20261212/00-INDEX.md](belen-live-20261212/00-INDEX.md) | **01 RISOLTO e archiviato**: deploy `b059f17d1` alle 11:53Z, `/ready` 200, `git_dirty=false`, preflight exit 0. L'ultimo job Belén (10:07Z) è morto a 40% per `ASSET_CONTENT_MISMATCH` su un'immagine entità con Drive ID stantio (`d21f7ff…`: materializzazione `1I9G…`, prefetch `1Iu-b…`) → ticket 02; restano calibrazione parole/durata (03), guardrail intro (04), fixture negative del planlint dai 5 video reali (05) e prova SFX overlay sul canary (06). Non riapre CAS (`059cb69aa`), scope (`207195c7a`), ritratti per scena (`e61ad3498`) né il motion delle card-anno (`38df7e741`) |
| RenderingGen latenza | `../../../RenderingGen/docs/tickets/pipeline-latency-2026-12-05/` | RG-LAT-01 chiuso (`8c1d5b9` + benchmark di crossover); RG-LAT-02/03 implementati offline, replay live aperto |
| RenderingGen audit 2026-12-05 | `../../../RenderingGen/docs/tickets/audit-2026-12-05/` | tracciato in RenderingGen |
| BrainRust / Chronon3d / VeloxEditiingg | `../../../BrainRust/docs/tickets/`, `../../../Chronon3d/docs/tickets/`, `../../../VeloxEditiingg/docs/tickets/` | VeloxEditiingg pulito e pushato; BrainRust pulito, audio a segmenti committato (`1a590d9`); BR-NEW-07 aperto |

**Piano operativo:** [audit-lean-20261207/PIANO-COMPLETAMENTO.md](audit-lean-20261207/PIANO-COMPLETAMENTO.md)
— per ogni ticket: come risolverlo, come completarlo, verifica, dipendenze e stima.

**Audit a 180 domande (7/12):** [audit-lean-180-20261207/00-INDEX.md](audit-lean-180-20261207/00-INDEX.md)
— nuovo giro *evidence-based* dopo l'audit a 8 categorie: ogni ticket nasce da una misura
sui DB live o dal codice citato, non da una lettura dei ticket precedenti. Il **01** (perdita
attiva di immagini) è corretto e distribuito; la prova end-to-end richiede una run nuova.
**04** e **05** sono chiusi con verifica live sui DB.


## Aperti il 2026-12-07 (produzione Albano)

| Ticket | Priorità | Stato | Prossimo passo |
|---|---|---|---|
| [render long-form bloccato: `PACKET_COPY_FAILED` su asset condiviso `cb391896…`](2026-12-07-render-packet-copy-avcc-asset-condiviso.md) | **P0** | APERTO — 4 job falliti sullo stesso hash con mix e BGM diversi; r4d in `audio_finalize` senza codice; `bgm6.mp3` è un MP4 | normalizzare la copia del Master all'avcC canonico, eviction della cache `cb391896…`, replay r4e |

## Aperti e parziali (audit 2026-12-07)

| # | Ticket | Priorità | Stato | Prossimo passo |
|---|---|---|---|---|
| 01 | [build contention](audit-lean-20261207/01-build-contention-nodo-produzione.md) | P0 | installato sull'host e committato (`f8a209bfe`) | build sempre via `sudo scripts/build-isolated.sh`; resta la prova con payload live |
| 02 | [InstaEdit 429/409](audit-lean-20261207/02-youtube-upload-instaedit-429-409.md) | P0 | committato (`62106c09d`), attivo sul Producer | deploy Master/Worker + replay dei 60 job falliti |
| 03 | [fix non distribuiti](audit-lean-20261207/03-fix-non-committati-non-distribuiti.md) | P0 | wave committata; Producer `f4ca73c961c6` pulito (12:09Z), Master 51 / Worker 57 su `71e2936b` / `1f39a3f5` (9dbb274a), chronon3d `9d3db8485` live (11:51Z) | replay dei job falliti e verifiche live remote |
| 04 | [cache scene_analysis](audit-lean-20261207/04-cache-scene-analysis.md) | P1 | committato e attivo (`46ff765e1`; migrazione 310 applicata) | run reale con 6/6 `cache_hit` |
| 05 | [avcC canonico](audit-lean-20261207/archive/05-avcc-profilo-canonico-unico.md) | P1 | **risolto (2026-12-08)**: rifiuto delle incompatibilità misurate, warning sulle righe non misurate, metrica/alert copy-miss; run `encode=0` con 61/61 segmenti copy e output Drive reale | — |
| 06 | [checkpoint/resume](audit-lean-20261207/archive/06-checkpoint-resume-per-fase.md) | P1 | **chiuso, archiviato**: flag attivi; 105 checkpoint audio; kill-test certificato (retry senza nuove chiamate testo/TTS/traduzione, < 60 s) | — |
| 07 | [preflight dry-run](audit-lean-20261207/07-preflight-dry-run-final-job.md) | P1 | parziale; replay r12–r16: **4/5 rifiutati** (r14 chiuso in `67e3a7088`); r13 è un guasto di provider | sottocartella Drive (12); la rotta non può compilare il piano (l'asset di r12 non è nel payload). Il formato `avcC` è risolto e archiviato (05) |
| 08 | [handoff pre-audio](audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md) | P1 | aperto | separare PREPARE e trasferire una volta |
| 09 | [voce italiana](audit-lean-20261207/archive/09-voce-italiana-nativa.md) | P1 | WONTFIX, **archiviato** | voce fr-FR confermata; gate lingua resta |
| 10 | [retention/TTL](audit-lean-20261207/archive/10-retention-ttl-database.md) | P1 | **risolto (2026-12-08)**: timer osservato alle 03:30:55Z (5 righe, VACUUM `jobs`, `freelist_count=0`), `db-growth.sh --check` ok; resta il trend a 30 giorni | — (monitoraggio) |
| 11 | [pulizia disco](audit-lean-20261207/archive/11-pulizia-disco-artefatti.md) | P2 | **risolto (2026-12-08)**: 120 MB di binari in quarantena, 1,7 GB di parziali rimossi, worktree potato, 65 GB liberi; `/var/tmp/pipelinegen` è staging vivo | — (spool dei job attivi) |
| 12 | [payload/cartella Drive](audit-lean-20261207/12-template-payload-e-cartella-drive-unica.md) | P2 | parziale, committato (`622e0a873`); regola claim applicata: in corso 422, terminale warning (5/5 v30 warn); template + `velox payload render` + nome per SHA (`fda7134ac`) | adozione: rigenerare i 31 payload esistenti dal template |
| 13 | [fonte unica ticket](audit-lean-20261207/archive/13-fonte-unica-ticket.md) | P2 | fatto (`9ef3f0231`), **archiviato** | `make verify-tickets` attivo; snapshot fuori dalle ricerche |
| 14 | [immagini VLM off](audit-lean-20261207/14-verifica-immagini-vlm-off.md) | P2 | rinviato di proposito: decisione prodotto/ML (modello embedding, reference, coda); 0,75 è pinnato e documentato | decidere modello/reference e contratto `image_verification`; nessuna modifica alla selezione senza misura |
| 15 | [Master 51](audit-lean-20261207/15-verifica-master51-remoto.md) | P3 | verifica: il Master è raggiungibile (health 200, :22 aperta), manca la chiave SSH | credenziale SSH, copia del DB, controlli read-only |
| 16 | [canali non pubblicabili](audit-lean-20261207/16-preflight-canali-non-pubblicabili.md) | P1 | deployato (`d1b758a65`) ma **bloccato**: il Master risponde 403 `m2m_scope_rejected`, manca lo scope `social.channels.read` alla chiave M2M | concedere lo scope al Producer sul Master, poi ripetere la prova live |

## Chiusi il 2026-12-07

I ticket chiusi si spostano in [`audit-lean-20261207/archive/`](audit-lean-20261207/archive/):
restano come prova e smettono di contare come lavoro aperto.

| # | Ticket | Prova |
|---|---|---|
| 05 | avcC canonico unico | run `job_1796760179697284029_6a086c6e` SUCCEEDED con `encode_ms=0`, 61/61 segmenti dalla lane copy, output 718 MB su Drive; test copy-miss e preflight verdi |
| 06 | checkpoint/resume per fase | `go test -run TestDeferredRemoteRenderResumesThroughTheFullLadder ./internal/capabilities/scripts`; `job_checkpoints` 105 righe `stage=audio` |
| 09 | voce italiana (WONTFIX) | decisione di prodotto: voce `fr-FR-RemyMultilingualNeural` confermata; il gate lingua resta |
| 10 | retention/TTL database | timer del 2026-12-08 03:30:55Z: 5 righe rimosse, VACUUM `jobs`, `freelist_count=0`; `db-growth.sh --check` → `check: ok` |
| 11 | pulizia disco | 120 MB di binari in quarantena, 1,7 GB di parziali rimossi, worktree potato; 65 GB liberi, nessun eseguibile > 1 MB nella root |
| 13 | fonte unica ticket | `make verify-tickets` → 19 file OK; script in `verify-foundation`; `.gitignore` di root esclude `.r15-build/`, `.pg-fixbuild/`, `.trash-cleanup-*/` (`git check-ignore -v`) |

Il ticket 02 era elencato qui: i 4 test nuovi e `client.go` (+306 righe) sono
ora committati (`62106c09d`), quindi per la regola di chiusura esce dai non
committati; resta aperto solo per il deploy e il replay.

I ticket 05, 10 e 11 sono stati archiviati il 2026-12-12: i riferimenti in
`docs/operations/`, negli altri ticket e nei commenti di codice puntano ora a
`archive/`.

## Parziali e WONTFIX

| # | Ticket | Stato | Prova |
|---|---|---|---|
| 12 | payload/cartella Drive | parziale | unicità al preflight con la regola claim in corso/terminale; manca il template parametrico |
| 09 | voce italiana | WONTFIX, **archiviato** | decisione di prodotto: voce `fr-FR` invariata, l'operatore la trova migliore dell'italiana nativa; il gate lingua resta |

## Committati e pushati, non distribuiti (2026-12-07)

Il codice è su `origin/main`, quindi non è più a rischio di `git clean`, ma il
binario in esecuzione è ancora quello precedente: il ticket resta aperto finché
lo SHA distribuito non è registrato su `/health`. La tabella degli aperti sopra
resta la fonte dello stato; qui c'è solo la prova del commit.

| # | Ticket | Commit | Prova |
|---|---|---|---|
| 07 | preflight dry-run | `622e0a873` + `67e3a7088` | `go test ./internal/capabilities/scripts/finaljob/ -run DryRun -count=1` e `-run TestFinalJobPlanReplay -v` verdi (7 test: r12/r14/r15/r16 rifiutati, forma preparata verde, r13 fuori scope, forme r17b/v30 verdi; matrice ~44 ms). La chiusura di r14 (`STOCK_SEGMENT_FRAME_SHORTFALL`) è **nel working tree, non committata**: commit `622e0a873` copre solo il dry-run all'hand-off |
| 10 | retention/TTL completo | `f23690b83` | `go test -count=1 ./internal/platform/sqlite/ ./internal/platform/jobs/local/ ./internal/capabilities/assets/maintenance/` verde; retention su `run_resource_*`/`monitor_enqueue_outbox`/`replay_bundles`, dedupe `coalesced_updates`, 18 tabelle vuote motivate senza `DROP` |
| 12 | payload/cartella Drive | `622e0a873` + `5387378fd` | `go test -count=1 -run 'DriveSubfolder\|PreflightReal' ./internal/capabilities/script` verde (in-flight 422, terminal warning, unknown 422, 5/5 v30 warn) e `-run TestClaimedDriveSubfolder ./internal/platform/sqlite/jobs` verde (il job RUNNING è visibile dal payload) |
| 16 | preflight canali non pubblicabili | `622e0a873` | `go test -count=1 ./internal/platform/veloxsocial ./internal/capabilities/script ./internal/app/wiring/scriptpreflight ./internal/app/modules/script` verde; 5 test sul preflight, 3 sul gate, 7 sul selettore |

Commit di riferimento: `622e0a873` (preflight/final_job), `f23690b83` (jobs),
`9ef3f0231` (indice + gate). Push verificato: `bb1ca5d45..9ef3f0231` su
`origin/main`, hook `verify-main` verde.

## Committati il 2026-12-07, attivi sul Producer (non ancora chiusi)

Il codice è in `HEAD` e il Producer è stato ricostruito da `7bcf421c7`; i
ticket restano aperti solo per la verifica live o per il deploy remoto.

| # | Ticket | Commit e prova |
|---|---|---|
| 01 | build contention | `f8a209bfe`: slice installata e provata (build in `/velox.slice/velox-build.slice/run-…scope`, `exit=0` in 17,69 s), drop-in caricati; restano payload live e prova 24 h |
| 02 | InstaEdit 429/409 | `62106c09d`: `client.go`, `catalog.go`, `wire.go`, `client_test.go` (7 → 11 test) e `RecoveredFromConflict`; `go test ./internal/platform/instaeditpublishing/` verde |
| 04 | cache NER/phrase persistente | `46ff765e1`: migrazione 310 applicata (`schema_migrations` = 310), `semantic cache: persistent store wired`; test `vidrush`, `semanticcache` e `scripts` verdi |
| speed-wave 08 | audio a segmenti | Go `22ee66ac2`, BrainRust `1a590d9`; `audio_encode_segments` in `kernel/audio` e `rustexec`; `pipelinegen-muscles` da BrainRust `9177f42`; 6,87 s su 19m10s |

## Stato live al 2026-12-07 12:30 UTC

| Componente | Stato |
|---|---|
| Producer 77 | `/health` su `f4ca73c961c6`, `git_dirty=false`, build 12:06:12Z, avviato 12:09:16Z (PID 1040444). Include cache NER persistente, InstaEdit, retention e checkpoint. |
| Daemon chronon3d | binario installato 2026-12-07 11:51:02Z (`9d3db8485`), servizio attivo: due render warm consecutivi riusciti (prova nel ticket produzioni 21). |
| Worker RenderingGen | binario installato 2026-12-07 12:25:01Z, servizio attivo: contiene RG-LAT-01/03 e il pin del backend; il replay live delle lane resta aperto. |
| Master 51 / Worker 57 | deploy registrato in VeloxEditiingg `9dbb274a`: Master `1.4.56` / `71e2936b` (digest `e4cbe03e…61c9`), Worker `1f39a3f5` (digest `1f39a3f5…75c4e`), Level-D smoke 11:24Z. Non raggiungibili direttamente da 77 (ticket 15). |
| Disco | 235/319 GB (77%, 71 GB liberi); era 67% alle 08:00. |
| Job di oggi | 1 `script.generate` SUCCEEDED (32,6 min) e 1 FAILED (45,6 min, `PROVIDER_TIMEOUT` in `GENERATING_VOICEOVERS`): entrambi precedono i fix. |

## Problemi incontrati durante l'esecuzione (2026-12-07)

| Problema | Risoluzione | Dove |
|---|---|---|
| Il 409 InstaEdit era descritto come "stessa chiave, stesso corpo" | Semantica corretta: stessa chiave + **corpo diverso**; recupero solo con titolo esatto, target corrispondente e post recente | ticket 02 |
| Due run concorrenti con lo stesso testo facevano stampede sulla cache (4 chiamate su 3 testi) | `singleflight` + double-check nella cache; il test pinna 3 chiamate | ticket 04 |
| Il test di concorrenza assumeva 6 chiamate all'enricher | Aggiornato a 3; l'isolamento per-run resta verificato dal test dedicato e dal completamento di entrambe le run | ticket 04 |
| `build-isolated.sh` usava `$@` della funzione di fallback | Array `CMD` catturato prima; fallback verificato con exit 0 | ticket 01 |
| `media.db` (0 B) e `pipelinegen.db.sqlite` (16 KB, fermo al 18/11) orfani | Quarantena in `/tmp/velox-audit-orphans-20261207/` e rimozione dal repo | ticket 11 |
| La voce italiana è `fr-FR-RemyMultilingualNeural` | WONTFIX: decisione dell'operatore (suona meglio della voce italiana), voce invariata | ticket 09 |

## Come si chiude un ticket

1. Il fix è nel codice committato, non solo nel working tree (il ticket 02 è
   il caso residuo: file modificati e non committati).
2. Il ticket riporta lo SHA del commit e il comando che lo verifica.
3. La stessa chiusura è riportata qui e, se esiste, sulla issue GitHub.
4. Se il fix richiede un deploy, il ticket resta `APERTO` finché lo SHA
   distribuito non è registrato.
5. Una wave chiusa si archivia in `<wave>/archive/` aggiornando i link
dell'indice e aggiungendo il banner `ARCHIVIATO <data>`; la procedura e il
controllo link sono in [CHIUSURA-20261210.md](CHIUSURA-20261210.md) §5.
