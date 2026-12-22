# Wave VS — Velocità di generazione video · 2026-12-22

**Stato:** 21 PRONTI (codice+test) · 1 PARZIALE · 4 BLOCCATI (live) · 26 ticket (15 P0, 9 P1, 2 P2) · nessuna modifica a servizi, config o job in esecuzione
**Scopo:** eliminare il lavoro GPU ripetuto, certificare il parallelismo, spostare i fallimenti prima del fan-out e sostituire la finalizzazione artigianale con un percorso ufficiale.
**Fonti:** audit del 22/12 sui sette video consegnati, sui log PipelineGen/RenderingGen/Chronon3D e su Sauce Walka 02 in esecuzione. I numeri sono evidenze, non benchmark post-fix.

[Indice generale](../00-INDEX.md) · [Payload/schema](../../operations/script-generate-payload-schema.md) · [SG-41](../script-generate-20261220/41-render-progress-denominator.md) · [JF wave](../job-failures-20261222/00-INDEX.md) · [CP wave](../clip-persistence-20261222/00-INDEX.md)

## Si legga prima: stato del repository rispetto all'audit

L'audit è stato campionato alle 13:35:50 UTC. Il repository è cambiato **dopo** quel campionamento:

| Commit | Ora UTC | Impatto sui ticket della wave |
|---|---|---|
| `3dc96533b` | 13:23:03 | SG-41: progresso `render` a quattro contatori (`Completed/Reused/Failed/Total`) e fail-safe `Terminal <= Total`. Il servizio attivo alle 13:35 era però avviato alle 07:58: il formato vecchio `58/5` era atteso. → **VS-25 è solo verifica di deployment**, non un nuovo refactoring. |
| `3ff228b71` | 13:43:43 | VS-01: `fingerprint.go` ora serializza una proiezione (`framegateRenderFacts`) che esclude `PlanRevision` e `SceneID` dalla ricevuta. Il meccanismo segnalato dall'audit è **già mitigato in HEAD**. → VS-01 diventa "certificare e completare", non riscrivere da zero. |
| `c14b6c7bc` | 13:23:26 | CP wave: certificazioni e upsert preservati. Rilevante per VS-05 e VS-19 (riutilizzo artefatti dopo failure). |

Regola di chiusura di questa wave: ogni ticket riporta (1) il commit o il file che contiene la modifica, (2) il comando che la verifica, (3) l'evidenza live (job ID e metrica). Un ticket resta APERTO finché manca uno dei tre.

## Aggiornamento stato — 22/12 15:10 UTC

21 ticket sono **PRONTI**: codice e test sono nel repository e le verifiche sono state eseguite; manca solo l’evidenza live (deploy, job ID, metriche) richiesta dalla regola qui sopra. VS-10 è **PARZIALE** (classificatore pronto, rollout `shadow` da approvare). VS-07, VS-09, VS-11 e VS-25 sono **BLOCCATI** da finestre GPU, binary strumentato, whitelist certificata o deploy.

Nessun ticket è stato chiuso solo perché un test verde: la chiusura resta subordinata a `/health` ≥ `3dc96533b`/`3ff228b71` e a un canary reale. Dettagli per ticket nel paragrafo «Stato operativo aggiornato» e in [GOAL.md](GOAL.md).

## Pulizia del codice doppio — 22/12 15:25 UTC

Rimosse duplicazioni reali emerse durante la wave: (1) `digest.CanonicalJSONSHA256` è l’unica primitiva di hashing per `VariantKey` e per la chiave del coalescer; (2) `itoa` locale sostituito da `strconv.FormatInt`; (3) `mediapreflight.StableCodes`/`StableCodeIn` sono l’unica lista di codici preflight usata sia da `deriveErrorCode` sia da `classifyRunFailure`; (4) `FetchPlanFromEvent` riutilizza `FinalPlanEvent.AssetSHAs()`. Nessun hash, ordine editoriale o classificazione è cambiato. Ticket toccati: VS-02, VS-03, VS-06, VS-13, VS-16, VS-21. Report: [code-dedup-20261222.md](../../operations/code-dedup-20261222.md).

## Evidenze quantitative di partenza

| Fenomeno | Misura | Dove |
|---|---:|---|
| Render duplicati nello stesso episodio | 319/840 → 81m 17s GPU | §3 dell'audit |
| Render duplicati rispetto a job/tentativi precedenti | 172/840 → 38m 50s GPU | §5 dell'audit |
| Totale lavoro ripetuto | 491/840 (58,5%) → 120m 07s GPU | §5 dell'audit |
| Sauce Walka 02 durante il campionamento | 56/58 render già visti → 13m 19s GPU | §5 dell'audit |
| Sauce Walka 01 | 112 render richiesti, 38 varianti uniche | §3, §15 dell'audit |
| Tempo GPU sul totale | 216m 41s / 256m 29s (84,5%) | §2 dell'audit |
| Lane effettive | 1 attiva, 6 daemon healthy | §6 dell'audit |
| Lane occupata | 99,6% della finestra rendering su Sauce 01 | §7 dell'audit |
| Tempo chronon su clip da 10 s | 11.486 ms render / 11.661 ms wall | §8 dell'audit |
| Canonicalizzazione post-NVENC | 3,2–5,6 s per clip | §9 dell'audit |
| Fredo 01 | fallimento dopo 26m 26s per Argos assente | §10 dell'audit |
| Chiusura Sauce 01 | 3m 51s tra ultimo render e cancel | §12 dell'audit |

## Mappa dei ticket

### Wave A — eliminare il lavoro duplicato (VS-01…VS-06)

| ID | Ticket | Priorità | Stato | Dipendenze |
|---|---|---|---|---|
| [VS-01](VS-01-fingerprint-framegate-identita-artefatto.md) | Separare identità visiva e ricevuta FrameGate | P0 | PRONTO (codice+test; live da certificare) | — |
| [VS-02](VS-02-deduplicazione-preventiva-piano.md) | Deduplicazione preventiva delle varianti render | P0 | PRONTO (codice+test; live da certificare) | VS-01 |
| [VS-03](VS-03-singleflight-render-equivalenti.md) | Singleflight dei render equivalenti in volo | P0 | PRONTO (codice+test; live da certificare) | VS-01, VS-02 |
| [VS-04](VS-04-cache-persistente-cross-run.md) | Cache persistente cross-run e cross-episodio | P0 | PRONTO (codice+test; live da certificare) | VS-01, VS-02 |
| [VS-05](VS-05-recupero-artefatti-post-failure.md) | Recupero artefatti certificati dopo failure | P0 | PRONTO (codice+test; live da certificare) | VS-04 |
| [VS-06](VS-06-telemetria-cache-miss.md) | Telemetria dei motivi di cache miss e delle varianti | P0 | PRONTO (codice+test; live da certificare) | VS-01 |

### Wave B — sfruttare meglio la GPU (VS-07…VS-12)

| ID | Ticket | Priorità | Stato | Dipendenze |
|---|---|---|---|---|
| [VS-07](VS-07-benchmark-lane-gpu.md) | Benchmark certificato lane 1/2/3 | P0 | BLOCCATO (live) | VS-02 (misurare dopo dedup) |
| [VS-08](VS-08-allineamento-admission-worker-socket.md) | Allineamento admission, worker e socket effettivi | P0 | PRONTO (codice+test; live da certificare) | VS-07 |
| [VS-09](VS-09-profiling-chronon-vulkan.md) | Profiling Chronon Vulkan per passaggio | P1 | BLOCCATO (live) | VS-07 |
| [VS-10](VS-10-percorso-sottotitoli-specializzato.md) | Percorso specializzato clip con sottotitoli | P1 | PARZIALE (classificatore pronto) | VS-09 |
| [VS-11](VS-11-emissione-avcc-canonico.md) | Emissione diretta del profilo avcC canonico | P1 | BLOCCATO (live) | VS-09 |
| [VS-12](VS-12-metriche-gpu-per-lane.md) | Misurazione delle risorse GPU per singola lane | P1 | PRONTO (codice+test; live da certificare) | VS-07 |

### Wave C — evitare fallimenti tardivi (VS-13…VS-16)

| ID | Ticket | Priorità | Stato | Dipendenze |
|---|---|---|---|---|
| [VS-13](VS-13-preflight-transcript-subtitle-translator.md) | Preflight transcript, sottotitoli e traduttori | P0 | PRONTO (codice+test; live da certificare) | — |
| [VS-14](VS-14-finestre-fisiche-e-durata.md) | Certificazione finestre fisiche e durata | P0 | PRONTO (codice+test; live da certificare) | VS-13 |
| [VS-15](VS-15-ammissione-asset-remoto.md) | Verifica preventiva asset admission remoto | P0 | PRONTO (codice+test; live da certificare) | VS-13 |
| [VS-16](VS-16-gate-preflight-unico-fan-out.md) | Validazione durata e requisiti prima del fan-out | P0 | PRONTO (codice+test; live da certificare) | VS-13, VS-14, VS-15 |

### Wave D — eliminare il lavoro manuale (VS-17…VS-24)

| ID | Ticket | Priorità | Stato | Dipendenze |
|---|---|---|---|---|
| [VS-17](VS-17-finalizzatore-locale-ufficiale.md) | Finalizzatore locale ufficiale | P0 | PRONTO (codice+test; live da certificare) | VS-18, VS-19 |
| [VS-18](VS-18-piano-finale-strutturato.md) | Piano finale strutturato e vincolato al run | P0 | PRONTO (codice+test; live da certificare) | — |
| [VS-19](VS-19-consegna-drive-ricevuta.md) | Consegna Drive con ricevuta persistente | P0 | PRONTO (codice+test; live da certificare) | VS-18 |
| [VS-20](VS-20-attesa-90-secondi.md) | Eliminazione attesa artificiale dei 90 secondi | P1 | PRONTO (codice+test; live da certificare) | VS-17, VS-18 |
| [VS-21](VS-21-download-concorrente-asset.md) | Recupero locale e download concorrente degli asset | P1 | PRONTO (codice+test; live da certificare) | VS-18 |
| [VS-22](VS-22-verifiche-audio-integrita.md) | Consolidamento verifiche audio e integrità | P1 | PRONTO (codice+test; live da certificare) | VS-21 |
| [VS-23](VS-23-scheduler-longform-sovrapposizione.md) | Scheduler longform con sovrapposizione delle fasi | P1 | PRONTO (codice+test; live da certificare) | VS-17, VS-02 |
| [VS-24](VS-24-manifest-revisioni-automatiche.md) | Manifest automatico e gestione revisioni | P1 | PRONTO (codice+test; live da certificare) | VS-17, VS-19 |

### Wave E — verifiche e qualità editoriale (VS-25…VS-26)

| ID | Ticket | Priorità | Stato | Dipendenze |
|---|---|---|---|---|
| [VS-25](VS-25-verifica-deploy-progresso-varianti.md) | Verifica deploy SG-41 e contatori varianti | P2 | BLOCCATO (live) | deploy `3dc96533b` |
| [VS-26](VS-26-varieta-editoriale.md) | Controllo varietà visiva e distanza riutilizzi | P2 | PRONTO (codice+test; live da certificare) | VS-02 |

## Ordine operativo consigliato

1. **Non toccare il job in esecuzione.** Nessun restart, nessun `gpu_lanes`, nessun cancel: l'audit non ha modificato nulla e la wave eredita questa regola.
2. **VS-01 → VS-06 → VS-04/VS-05**: prima si stabilizza l'identità, poi si deduplica, poi si misura. Senza VS-01 una cache cross-episodio è un rischio di riutilizzo sbagliato; senza VS-06 non si dimostra il risparmio.
3. **VS-13…VS-16** in parallelo sulla sola fase preflight: sono interventi a basso rischio GPU e impediscono il fallimento da 26 minuti.
4. **VS-18 → VS-17 → VS-19 → VS-20/21/22**: il watcher non va sostituito finché non esiste un piano finale strutturato e un proprietario unico della consegna.
5. **VS-07/08/12** solo in finestra senza job attivi o su host di benchmark; misurare prima e dopo la deduplicazione, altrimenti si benchmarka il lavoro ripetuto.
6. **VS-23/24/26** dopo che la finalizzazione è ufficiale: prima di allora il scheduler many-job amplifica la contaminazione degli asset tra job.

## Regole di sicurezza condivise

- Ogni riutilizzo deve verificare SHA-256, dimensione, avcC/estradata, finestra frame e profilo; un hit non verificato è un MISS.
- La validazione FrameGate resta **per ogni utilizzo**: si separa l'identità dell'artefatto dalla certificazione, non si rimuove il gate.
- L'ordine editoriale e le ripetizioni intenzionali della timeline sono invarianti: la deduplicazione agisce sulle richieste GPU, non sui placement.
- Un solo responsabile della pubblicazione per output (locale **oppure** remoto): mai entrambi.
- Nessun `assert` Python come controllo di produzione: errori espliciti e fail-closed.
- Ogni ticket che propone un cambio di configurazione deve includere rollback e prova di stabilità dei daemon.

## Collegamenti trasversali

- I contatori SG-41 non vanno duplicati: [VS-25](VS-25-verifica-deploy-progresso-varianti.md) verifica solo che la versione distribuita sia `3dc96533b` e che la telemetria mostri `varianti uniche < render richiesti`.
- I fallimenti già classificati nella wave JF non vanno riaperti: [JF-01](../job-failures-20261222/01-visual-source-duration-unverified.md) e [JF-04](../job-failures-20261222/04-frame-grid-mismatch.md) sono risolti; VS-13/VS-16 estendono il preflight, non riscrivono la classificazione.
- La preservazione delle certificazioni dopo upsert è di competenza [CP-01](../clip-persistence-20261222/01-P0-upsert-preservazione-certificazioni.md); VS-05 si limita al recupero GPU post-failure.

---

## Verifica chiusura — 22/12 16:20 UTC

- **26 ticket:** 21 `PRONTI`, 1 `PARZIALE` (VS-10), 4 `BLOCCATI` live (VS-07/09/11/25). Nessuno chiuso: servono codice + test + evidenza live con job ID e metriche reali.
- **Comandi eseguiti:** 40 comandi `go test` univoci tratti dai ticket, inizialmente lanciati dalla root `refactored` senza rispettare i `cd` dei blocchi → 35 OK; 4 fallivano per directory errata (VS-08, VS-11, VS-12, VS-22) e 1 per un percorso davvero obsoleto (VS-23). Rieseguiti nei checkout corretti: VS-08, VS-11 e VS-12 → OK; VS-23 usa `go test ./internal/capabilities/scripts/phasescheduler -count=1` → OK.
- **Manca trasversalmente:** deploy ≥ `3dc96533b`/`3ff228b71` (`/health` a `77ee35eeb`) e canary/GPU reali. Il dettaglio per ticket è nella sezione «Verifica chiusura» aggiunta a ogni file.
- **Gate:** `make verify-architecture` → PASS (16 warning, 0 errori hard) dopo i commit `cd148038a` (16:08Z, budget LOC) e `4a36c384a` (16:17Z, SSOT digest per VS-22 e allowlist delle due chiavi `copyright_receipt`). `make verify-main` completo non è stato rieseguito dopo quei commit.
- **Nota:** i commit della wave (`2d8d5ab95`, `cd148038a`, `4a36c384a`) sono ora su `origin/main` (`main` allineato, 0 commit di distanza).

---

## Completamento offline — 22/12 16:40 UTC

- **Igiene:** le 47 modifiche arrivate dopo il push (sezioni 16:20 sui wave VS/JF/CP) sono state committate come `abe8fa616`. `attempts.jsonl`, `enrichclips` e `submit.py` restano fuori: rispettivamente effetto collaterale dei test, binario di build e file con una costante rilevata da gitleaks.
- **VS-24:** `GOAL-MANIFEST.json` ha `active_revision`/`payload`/`payload_sha256` per 12 episodi; `scripts/reconcile-goal-manifest.py` registra gli SHA, `scripts/validate-goal-manifest.py` verifica delivered + coda e `make verify-tickets` lo esegue in CI. Resta il generatore event-driven (`JOB_SUBMITTED` → `FINAL_PLAN_READY` → `DeliveryReceipt`).
- **VS-12:** `scripts/collect-gpu-baseline.py` raccoglie 24 h di serie per-lane e calcola p50/p95 dagli istogrammi; lo smoke test riporta correttamente `NO_SAMPLES` finché `ObserveGPUSample` non è chiamato da un render reale.
- **Wiring:** `internal/app/wiring/vscomposition` è il punto unico di costruzione di `renderdedupe`, `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`, con test del package. I siti di produzione non sono ancora stati modificati: nessun rendering, hash o ordine editoriale è cambiato in questa tornata.
- **Stato ticket invariato:** nessun ticket è stato chiuso. `/health` resta a `77ee35eeb` e un job è `RUNNING`: PRONTO non diventa CHIUSO senza deploy, job ID e metriche reali.

## Aggiornamento fix e prove — 22/12

- **VS-13:** aggiunto il controllo Argos al wiring API e runner in `ac52a8923`; test `internal/app/modules/media` e `internal/app/wiring` verdi. Resta aperto il replay live Fredo 01 con zero lavoro TTS/GPU prima del rifiuto.
- **VS-08:** `4349fbc32` fa leggere al controllo operativo i valori dei servizi attivi. La prova rileva correttamente `PipelineGen=6` / `RenderingGen=1` (`DIVERGED`, exit 2); l'allineamento runtime resta da fare in una finestra senza job.
- **Chiusure già registrate oggi:** CP-13 è RISOLTO; JF-01, JF-02 e JF-04 hanno fix implementati e attendono la prova live prevista dalla wave, JF-03 è PARZIALE. Nessun ticket VS viene promosso a CHIUSO senza la verifica live richiesta.

## Deploy e canary live — 22/12 19:50 UTC

- **Deploy eseguito:** dopo la verifica `RUNNING=0`, `RUST_FETCH_FORCE=1 make rust-fetch` ha ripristinato i binari BrainRust v0.3.8 (il `pipelinegen-muscles` installato era divergente dal manifest) e `make build-server` ha ricostruito `bin/pipelinegen` da `c3d320e6e` con worktree pulito. `systemctl restart pipelinegen` → `/health` `release_sha=c3d320e6e`, `ok=true`, `git_dirty=false`, `started_at=2026-12-22T19:03:53Z`; `/ready` → 200.
- **Canary reale:** `submit-and-poll.sh ops/jobs/goal_batch_20261221/payloads/argint-02-via-dezza-500-euro-v2.generate.json vs-canary-c3d320e6e vs-canary-c3d320e6e-argint02` → preflight OK (68 clip, `final_job=true`), job `job_1797966384286149173_4350216e` avviato alle 19:06:24Z, `retry_count=0`; nessun retry identico. Worker RenderingGen ha completato gli artefatti Vulkan/NVENC entro 19:07:38Z (`software_fallback_frames_delta=0`, `gpu_upload_bytes_delta=0`), ma il job è rimasto a `progress=70` con `remote_final_job_status=requested`, senza `remote_final_job_id` né ricevuta finale per ~43 minuti.
- **Esito canary:** il tentativo di re-poll è stato correttamente rifiutato dal preflight perché la cartella Drive era ancora in scrittura dal job attivo (`exit 1`, nessun submit duplicato). Il job è stato cancellato tramite `POST /api/jobs/{id}/cancel` alle 19:49:43Z per evitare un job attivo indefinito; stato finale `CANCELLED`, `retry_count=0`, `error=""`. **Nessun ticket VS/JF viene chiuso su questo canary:** non c'è MP4 finale, receipt, timing breakdown né metriche complete.
- **Verifica gate dopo il deploy:** `make verify-main` → PASS (`EXIT=0`) con `TMPDIR=/home/pierone/.gotmp-freepi`; la corsa con `TMPDIR=/tmp` era fallita solo per la soglia CAS di 2 GB su tmpfs, non per codice. `check-tickets` → 19 file OK, `git diff --check` → pulito.
- **Blocco residuo identificato:** il passaggio `render → remote_final_job` non ha prodotto alcun log applicativo dopo le 19:07Z e nessun job Master (`velox jobs --json` → `[]`, Master `/health` healthy). Serve diagnosi del handoff final-job prima di un nuovo canary; le soglie GPU/editoriali e i 24 h di baseline restano invariati.

## Canary rapido senza final job — 22/12 20:07 UTC

- **Payload nuovo, non storico:** `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json` = copia di `argint-02-via-dezza-500-euro-v2` con `final_job=false`, `overlay_categories.entities` rimosso ricorsivamente, `min_duration_ms=900000`, cartella Drive e `correlation_id` dedicati. I payload storici non sono stati modificati.
- **Job:** `job_1797970021225456422_11033cdf` → **SUCCEEDED** alle 20:07:02Z, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`. Tre tentativi intermedi sono falliti in modo deterministico e sono stati riavviati con `--ack-previous-failure`: categoria overlay `entities` sconosciuta (due volte) e `DURATION_SHORTFALL_AT_RUNTIME` (900,9s < 1800s).
- **Perché non chiude i 21 PRONTI:** `delivery_mode=scene_assets_only`, `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta Drive. Nessun replay mirato (Sauce/Fredo), nessun conteggio cache/inflight/download unici, nessun `FINAL_PLAN_READY` verificato, nessun canary a due job e nessuna baseline 24 h. Il canary prova solo deploy + assenza di retry identici + phase timing.
- **Verdetto:** i 21 ticket VS `PRONTI` restano **PRONTI, non chiusi**. La sezione standard è stata aggiunta a ciascun file; chiudere senza questi criteri significherebbe certificare prove inesistenti.
