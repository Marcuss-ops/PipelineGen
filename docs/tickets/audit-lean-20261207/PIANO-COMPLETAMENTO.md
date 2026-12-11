# Piano di completamento — audit Lean 2026-12-07

**Scopo:** per ogni problema aperto, dire in modo operativo **come si risolve**
e **come si considera completato**. I ticket 01–15 restano la specifica
dettagliata; questo file è l'ordine di esecuzione e la definition of done.

**Legenda stato**

- `FATTO` — codice/test nel repo, verificato.
- `DA DEPLOY` — codice pronto, manca la distribuzione.
- `APERTO` — lavoro non iniziato o parziale.
- `BLOCKED` — serve un accesso, un'autorizzazione o una decisione che non
  posso prendere da qui.
- `WONTFIX` — decisione di prodotto: non si fa.

**Regola:** un ticket passa a `FATTO` solo con SHA (o output di comando) nel
ticket. Un deploy senza SHA registrato resta `DA DEPLOY`.

---

## Ordine consigliato

| Ondata | Ticket | Perché ora |
|---|---|---|
| 0 — sblocco | 03 | senza commit/push ogni altro fix resta a rischio. L'indice unico (13) è chiuso e archiviato: `make verify-tickets` gira in CI |
| 1 — P0 | 01, 02, 16 | contention, upload e canali non pubblicabili |
| 2 — P1 codice | 05, 06, 07, 08 | riducono il lavoro rifatto e i fallimenti tardivi |
| 3 — P1 ops | 10, 11, 12, 14 | retention, disco, payload, immagini |
| 4 — verifica | 15 | sola lettura, chiude un claim dell'audit |
| 5 — fase 2 | 04 | fatta nel codice: cache persistente + `cache_hit`; resta la misura in produzione |

---

## 01 — Build contention sul nodo di produzione

**Problema:** otto `cc1plus` e il TTS saturano 24 vCPU e 4 GiB di swap; un
voiceover da 73 s diventa 528 s e i servizi vengono riavviati.

**Come risolverlo**

1. Installare la slice (una volta):
   ```bash
   sudo install -m 0644 ops/systemd/velox-build.slice /etc/systemd/system/velox-build.slice
   sudo systemctl daemon-reload
   systemctl cat velox-build.slice
   ```
2. In finestra di manutenzione, installare il drop-in di protezione nei
   quattro servizi e riavviarli **uno alla volta**:
   ```bash
   for u in pipelinegen renderinggen-queue renderinggen-worker chronon3d; do
     sudo install -d "/etc/systemd/system/${u}.service.d"
     sudo install -m 0644 ops/systemd/10-protect-production.conf \
       "/etc/systemd/system/${u}.service.d/10-protect-production.conf"
   done
   sudo systemctl daemon-reload
   ```
3. Usare sempre `scripts/build-isolated.sh <comando>` per le build; il
   fallback `nice -n 19` è già attivo e verificato.
4. Misurare con `systemd-cgtop --order=cpu` e con
   `run_stage_observations` (`voiceover`).

**Come completarlo**

- [x] `systemctl cat velox-build.slice` mostra la slice.
- [x] Una build compare in `systemd-cgtop` sotto `velox-build.slice`
      (`run-…scope`, `exit=0` in 17,69 s).
- [ ] Con la build attiva, un payload da 6 scene ha `voiceover` ≤ 90 s.
- [ ] Swap < 1 GiB durante la prova: oggi resta 4,0/4,0 GiB (pieno prima
      dell'intervento); serve il punto 3 del ticket (swap su NVMe o zram).
- [ ] Nessun riavvio di `renderinggen-worker`/`chronon3d` nelle 24 h.

**Uso:** le build entrano nella slice solo con privilegi, quindi
`sudo scripts/build-isolated.sh <comando>`. Lo script esegue il comando come
utente che ha invocato sudo e risolve la toolchain dentro lo scope. Senza
sudo ripiega su `nice -n 19` e lo dichiara. I drop-in dei quattro servizi sono
installati ma diventano effettivi al prossimo restart (non eseguito).

**Verifica**
```bash
systemd-run --quiet --scope --slice=velox-build.slice -- true && echo slice-ok
systemd-cgtop --order=cpu
df -h /; free -h
```

**Dipendenze:** `sudo`, finestra di manutenzione. **Stima:** 30 min + 24 h di
osservazione. **Rollback:** rimuovere il drop-in e `systemctl daemon-reload`;
riavviare solo il servizio interessato.

---

## 02 — InstaEdit 429/409 e upload YouTube

**Problema:** 64 fallimenti `script.generate` su 106; 60 fallimenti
`youtube.upload` su 67 (1 successo, 6 cancellati); errori 429 e 409 gestiti in
modo fragile.

**Come risolverlo**

1. Distribuire il client corretto (dopo il ticket 03) su Master 51.
2. Fare il replay dei **60 job falliti** (i 6 cancellati solo se il payload è
   ancora valido) **uno per job**, con la stessa `idempotency_key` del job
   originale:
   ```bash
   refactored/scripts/submit-and-poll.sh PAYLOAD.json PROJECT JOB_ID
   ```
3. Controllare i log per `recovered_from_conflict` e per i retry 429.
4. Se arriva un 409 senza post corrispondente, **non forzare**: il client
   restituisce `IdempotencyConflictError`; ispezionare il catalogo e decidere
   caso per caso.
5. Verificare che non ci siano due post con lo stesso titolo/target.

**Come completarlo**

- [ ] SHA del client distribuito registrato nel ticket.
- [ ] Replay: > 95% dei 60 job falliti chiude `SUCCEEDED`.
- [ ] 10 upload consecutivi: zero 429 generati dal client.
- [ ] Zero pubblicazioni duplicate nel catalogo.
- [ ] `recovered_from_conflict` contato e motivato per ogni caso.

**Verifica**
```bash
curl -sS "$MASTER/health" | jq '.build.git_commit'
# conteggio esiti replay
sqlite3 data/jobs/jobs.db.sqlite \
  "select status, count(*) from jobs where id in (select id from replay_set) group by 1;"
```

**Dipendenze:** 03. **Stima:** 1 giorno. **Rischio:** un 409 con corpo diverso
non va mai adottato alla cieca: meglio un job fallito che un video sbagliato.

---

## 03 — Wave committata; Producer su `HEAD`, Master/Worker da distribuire

**Problema (risolto l'11:31 UTC):** i fix Master/Worker erano già in `HEAD` di
VeloxEditiingg (`dd6d82b4`, pushato) e RenderingGen era pulito, ma la wave di
oggi in `refactored/` e `BrainRust/` era locale e il Producer girava su un
binario anteriore agli ultimi commit.

**Fatto (2026-12-07 11:15–11:31 UTC)**

1. Commit atomici in `refactored/`: `46ff765e1` (cache scene_analysis),
   `62106c09d` (InstaEdit 429/409), `22ee66ac2` (metrica audio segmentata),
   `5c222e0b0` (knob `VELOX_FINAL_JOB_SOCIAL_CATALOG`), `f8a209bfe` (systemd
   slice), `52960b43c` (db-growth), `d46c1da5d` (payload di validazione).
2. `BrainRust/`: `1a590d9` (corsia audio segmentata) e `9177f42` (indice),
   dopo `cargo test -p pipelinegen-muscles --test render_audio_plan -- --skip
   benchmark` (8 passed in 12,95 s).
3. Verifica pre-commit: `go build ./cmd/server`, test di
   `instaeditpublishing`, `vidrush`, `semanticcache`, `scripts` e `knobs`
   verdi, `make verify-tickets` → 19 file OK.
4. Producer ricostruito in worktree pulito da `7bcf421c7` con
   `scripts/ci/build-server-from-sha.sh` e riavviato: `/health` →
   `git_commit 7bcf421c7`, `git_dirty false`, avviato 11:31:20Z.
   `pipelinegen-muscles` ricostruito da BrainRust `9177f42` con
   `make build-rust-local` (`worktree_dirty=false`).
5. Migrazione 310 applicata (`schema_migrations` = 310) e log
   `semantic cache: persistent store wired`.

**Cosa resta**

1. Deploy Master 51 e Worker 57 a un digest ≥ `38b16ad8`; registrare SHA e una
   run reale. Da questo host i due servizi non rispondono (timeout): serve
   l'operatore.
2. Replay dei 60 `youtube.upload` falliti.
3. Riavviare il daemon chronon3d su un binario che include `9d3db8485`
   (ticket 21).
4. Push dei commit, non eseguito in questa sessione.

**Come completarlo**

- [ ] `git status --porcelain` vuoto in `refactored/` e `BrainRust/`
      (BrainRust sì; `refactored` ha la wave retention-cache esterna).
- [ ] `git rev-list --left-right --count origin/main...HEAD` = `0 0` per tutti
      e cinque i repository (oggi `refactored` è avanti di 9 commit locali).
- [x] Producer `/health`: `git_commit` = commit costruito, `git_dirty=false`
      (`7bcf421c7`, all'atto del build).
- [ ] `/health` di Master e Worker espone il `git_commit` distribuito.
- [ ] Una run di produzione completa con consegna Drive.
- [ ] Daemon chronon3d riavviato su `9d3db8485` o successivo.

**Verifica**
```bash
git -C VeloxEditiingg status --porcelain
git -C VeloxEditiingg log origin/main..HEAD --oneline
git -C RenderingGen log origin/main..HEAD --oneline
curl -sS "$MASTER/health" | jq '.build.git_commit'
curl -sS "$WORKER/health" | jq '.build.git_commit'
```

**Dipendenze:** autorizzazione a push/deploy. **Stima:** 2 h + deploy.
**Rischio:** non mischiare telemetria e fix in un unico commit.

---

## 04 — Cache `scene_analysis` (fase 2 persistente) — COMMITTATA E ATTIVA SUL PRODUCER

**Problema:** la cache NER/phrase era process-local: un riavvio la svuotava e
due processi non la condividevano.

**Come è stato risolto (2026-12-07)**

1. Tabella `semantic_cache_entries` nel piano `cache` (migrazione 310), con
   `cache_key`, `kind`, `payload`, `schema_version`, `stored_at` e indice su
   `stored_at`.
2. Adapter `internal/platform/sqlite/semanticcache`: `Load`/`Save`/
   `DeleteExpired`; `New` verifica la tabella e fallisce chiuso se manca.
3. `SemanticCache.SetStore`: read-through su miss, write-back dopo il calcolo,
   `singleflight` invariato; errori e payload corrotti sono miss.
4. `CacheProbe` per-call: `nlp.extract` riporta `cache_hit` e `cache_status`
   (`hit`/`store_hit`/`miss`) senza contatori condivisi tra scene.
5. Wiring in `BuildScriptGenerationRuntime` da `root.CacheDB`, con degrado
   esplicito a cache process-local se il DB non è disponibile.

**Come completarlo (resta solo la produzione)**

- [x] Tabella e adapter con test di round-trip/expiry/schema.
- [x] Hit persistente tra due istanze della cache (NER e phrase).
- [x] `cache_hit` per scena nell'osservazione `nlp.extract`.
- [x] Migrazione 310 nell'allowlist del piano cache, committata in
      `46ff765e1` (`migrations/sqlite/310_semantic_cache_entries.sql` e
      `internal/platform/sqlite/semanticcache/`).
- [ ] Deploy e run reale: rerun identico con 6/6 `cache_hit`,
      `scene_analysis` < 2 s, `prepare_join` < 5 s.
- [x] Retention della tabella secondo il ticket 10:
      `semantic_cache_entries` a 30 giorni su `stored_at`, piano `cache` tra i
      repository di manutenzione (`TestDefaultRetentionOpsPrunesSemanticCache`).

**Verifica in produzione (2026-12-07 11:31Z): feature distribuita.** Il Producer
è stato ricostruito da `7bcf421c7` e riavviato; `DatabaseSet.Migrate` ha portato
il piano `cache` al ledger **310**, la tabella `semantic_cache_entries` esiste e
il wiring logga `semantic cache: persistent store wired`. La verifica delle
10:47Z (binario 09:18Z, ledger 309, `ErrSchemaMissing` sul DB reale) resta come
prova del difetto precedente. Manca solo la misura su una run reale.

**Verifica**
```bash
go test ./internal/capabilities/scripts/vidrush/ -count=1
go test ./internal/platform/sqlite/semanticcache/ -count=1
go test ./internal/capabilities/scripts/ -count=1
sqlite3 data/cache/cache.db.sqlite "select kind, count(*) from semantic_cache_entries group by 1;"
```

**Dipendenze:** deploy (03). **Stima residua:** mezza giornata di misura.

---

## 05 — Profilo `avcC` canonico unico

**Problema:** 35 segmenti su 74 ri-encodati a fine pipeline per
`source_decoder_configuration` (175,3 s di CPU).

**Come risolverlo**

1. Definire e documentare il profilo canonico: profile/level, `avcC`
   extradata, closed GOP, keyframe al frame 0, policy B-frame.
2. Applicarlo alla fonte:
   - export Chronon3d;
   - canonicalizer RenderingGen;
   - `admin ingest-stock-folder` (normalizza e re-indicizza).
3. Preflight fail-closed: clip non compatibile → rifiuto **prima** del render,
   con nome file e comando di rimedio (si aggancia al ticket 07).
4. Metrica `finaljob_encode_reason_total{reason}` e alert se > 5% delle
   finestre.
5. Test con fixture non canonica.

**Come completarlo**

- [ ] Run tipo r17b: `encode=0`, `encode_ms=0`, `cache+copy=74/74`.
- [ ] `ingest-stock-folder` normalizza senza passi manuali.
- [ ] Nessun fallimento manifest/copy per profilo.
- [ ] Alert attivo sulla percentuale di re-encode.

**Verifica**
```bash
# sui clip sorgente
ffprobe -v error -show_streams -select_streams v:0 CLIP.mp4 | grep -E 'profile|level|extradata'
# sul report
jq '.remote_final_job.timing.segment_prep' REPORT.json
```

**Dipendenze:** accesso a Chronon3d/RenderingGen e asset reali. **Stima:**
3–5 giorni. **Rischio:** normalizzare a valle senza rifare l'ingest lascia
clip vecchi non coperti.

---

## 06 — Checkpoint/resume per fase

**Problema:** i checkpoint sono spenti; un fallimento tardivo rifà TTS, NLP e
render (34 fallimenti, 353,6 min).

**Stato (2026-12-07): CHIUSO** — flag dual-write/resume attivi sul Producer
(`ops/systemd/40-artifact-checkpoints.conf`, restart 12:04 UTC);
`job_checkpoints` ha 105 righe `stage=audio` in `data/media/media.db.sqlite`;
il kill a `PUBLISHING_DOCUMENTS` è certificato da
`TestDeferredRemoteRenderResumesThroughTheFullLadder` (0 nuove chiamate
testo/TTS/traduzione, < 60 s). I quattro kind non richiedono righe aggiuntive:
hanno già un'autorità di resume dedicata (dettaglio nel ticket archiviato).

**Come risolverlo**

1. ~~Attivare i flag in `pipelinegen.service`~~ — fatto: dual-write/resume in
   `ops/systemd/40-artifact-checkpoints.conf`.
2. ~~Estendere il dual-write a `SceneText`, `Voiceover`, `FinalJobPlan`,
   `FinalJobReceipt`~~ — non necessario: ognuno ha già la sua autorità di
   resume (snapshot pre-TTS, `job_checkpoints` audio, piano deterministico,
   receipt `RemoteFinalJob` + `AttachFinalJob`). Aggiungere righe duplicate
   creerebbe due verità.
3. Resume per fase — fatto per translation/localized_render; gli altri stage
   saltano per indice di resume e checkpoint per unità.
4. Retention secondo il ticket 10.
5. Test di kill in `PUBLISHING_DOCUMENTS` — fatto (test end-to-end).

**Come completarlo**

- [x] `job_checkpoints` > 0 dopo una run riuscita (105 righe audio in `data/media/media.db.sqlite`).
- [x] Kill in `PUBLISHING_DOCUMENTS`: il retry arriva all'handoff in < 60 s.
- [x] Nessuna nuova chiamata `tts/synthesize` o `nlp/extract` nel retry.
- [x] Overhead: nessuna scrittura nuova nel percorso caldo (i flag attivano un
  dual-write già esistente).

**Verifica**
```bash
sqlite3 data/jobs/jobs.db.sqlite "select kind, count(*) from job_checkpoints group by 1;"
# confronto operazioni tra primo tentativo e retry
```

**Dipendenze:** deploy/restart. **Stima:** 3–4 giorni.

---

## 07 — Preflight dry-run del final job

**Problema:** 34 fallimenti a fine pipeline (353,6 min) per errori
deterministici scoperti solo dopo TTS, NLP e render.

**Come risolverlo**

1. Aggiungere `final_job.dry_run` a `/api/script/preflight`.
2. Riusare `CompileFinalJobPlan` con renderer no-op e resolver che fa `HEAD`
   sugli asset: nessuna seconda implementazione.
3. Verificare: asset risolvibili e SHA coerenti, unicità binding, `avcC`
   copy-eligibile, griglia frame, sottocartella Drive unica, spazio e voce.
4. Errori strutturati con la stessa classe del runtime e il campo che nomina
   asset/scena.
5. Replay r12–r16: ogni payload deve essere rifiutato con la causa reale in
   < 5 s.

**Come completarlo**

- [x] Primo controllo deterministico al preflight: canali non pubblicabili
  ([ticket 16](16-preflight-canali-non-pubblicabili.md), warning con
  `block_reason`). Non è il dry-run: non copre asset, binding, griglia, `avcC`.
- [x] Dry-run del piano compilato all'hand-off, prima di ogni submit:
  asset locabile/SHA/dimensione, finestra dentro l'asset, griglia frame, binding
  esatto, codici stabili (`final_job_plan_dry_run.go`). La rotta preflight
  dichiara il dry-run del piano come `deferred`.
- [x] Replay r12–r16 eseguito: **4/5 rifiutati** (r12, r14, r15, r16), r13
  guasto provider. r14 è stato chiuso senza toccare il wire: la provenienza
  stock/preparato è già nei runtime asset (`role=stock` /
  `stock_pool_member`), e il dry-run nega la tolleranza del frame clonato ai
  segmenti che il Master copia interi (`STOCK_SEGMENT_FRAME_SHORTFALL`, vedi la
  [matrice del ticket](07-preflight-dry-run-final-job.md)). Il criterio "5/5 al
  preflight" resta non raggiungibile: la rotta non ha il piano e i payload
  r12–r16 non nominano gli asset scelti a runtime.
- [x] Nessun falso positivo su r17b/v30 (forme verdi, 5 replay di controllo).
- [x] Dry-run < 10 s: la matrice completa costa ~40 ms.
- [x] Errori con gli stessi codici del runtime (`MASTER_ASSET_LOCATOR_MISSING`,
  `MANIFEST_BINDING_NOT_EXACT`).
- [x] Buco r14: chiuso. Non serve un marcatore sul piano — basta leggere la
  provenienza sul runtime asset, che il dry-run già riceve. La tolleranza "un
  frame clonato" ora si applica solo ai clip preparati, con il test
  `TestFinalJobPlanReplayR14PreparedCloneTailStaysGreen` a pinna del non-falso
  positivo.
- [ ] Fail-fast per la classe "asset scelto a runtime": richiederebbe un piano
  costruito da timeline sintetica, cioè una seconda verità da mantenere. È una
  decisione di prodotto, non un bug; oggi la rotta dichiara la parte che non
  può provare.

**Verifica**
```bash
VELOX_PREFLIGHT_ONLY=1 refactored/scripts/submit-and-poll.sh \
  refactored/ops/jobs/produzioni-20261206/contorno-inchiesta-2026.v30-remy-it-20261206.generate.json \
  produzioni-20261206
```

**Dipendenze:** 05 e 12 per i controlli. **Stima:** 4–5 giorni.

---

## 08 — Handoff: PREPARE pre-audio e upload diretto

**Problema:** `PREPARE` aspetta l'audio; i byte passano Worker → Master →
Drive (68,5 s di handoff, 37,4 s di download per 20,1 s di wall).

**Come risolverlo**

1. Dividere `PREPARE` in `plan_independent` e `audio_dependent`, con
   `join_barrier` che attende entrambe.
2. Upload diretto Worker → object store condiviso (S3/MinIO) con URL
   pre-firmato del Master; il Master certifica il receipt e copia su Drive
   **una volta**, o delega a un job asincrono.
3. Ritirare la specchiatura `source_uri`/`url`/`uri` dopo un deploy di
   transizione.
4. Misurare `prepare_plan_independent_ms`, `prepare_audio_dependent_ms`,
   `transfer_ms`, `drive_copy_ms`.

**Come completarlo**

- [ ] Longform: `handoff_ms` ≤ 40 s (da 86,6 s), `wait_ms` ≤ 15 s.
- [ ] Un solo trasferimento Drive per SHA.
- [ ] r17b-like: wall ≤ 5 min, output identico.
- [ ] Nessun resolver rotto dopo la rimozione dei campi duplicati.

**Verifica**
```bash
jq '.remote_final_job.timing' REPORT.json
# contatore oggetti Drive per job: 1 per artefatto
```

**Dipendenze:** modifiche Master/Worker e object store. **Stima:** 1
settimana.

---

## 09 — Voce italiana nativa (WONTFIX) — archiviato in `archive/`

**Problema:** la voce `it` è `fr-FR-RemyMultilingualNeural`; il gate lingua
costa CPU.

**Decisione:** la voce **resta francese** per scelta dell'operatore. Non si
cambiano i 4 config né il pin test. Il gate resta necessario.

**Se un giorno la decisione cambia (come si completerebbe)**

1. Scegliere una voce `it-IT` e misurarne la qualità su 2 scene.
2. Aggiornare i 4 config e il pin `multilingual_voice_defaults_test.go`.
3. Rimuovere o ridurre il gate solo dopo aver verificato che non serva più.
4. Test: `result.voiceovers[].voice` e `.language` corretti.

**Come completarlo ora:** niente da fare; il ticket è chiuso come WONTFIX.

---

## 10 — Retention e TTL del database — FATTO (codice)

**Problema:** 580 MB in 3 giorni, 687 dead letter, 18 tabelle vuote, eventi
duplicati.

**Come è stato risolto (2026-12-07)**

1. `storage.DefaultRetentionOps` definisce il piano unico: dead letter 14 g,
   outbox completate 7 g, `job_events` 30 g solo `progress`, `job_steps` 30 g,
   `job_results` 30 g con ultima riga per job, `run_*` e telemetria media 7 g.
2. `system.cleanup` lo applica a ogni piano SQLite (primario, jobs,
   observability, cache), anche in dry-run; le tabelle di un altro piano sono
   saltate, non errore.
3. `ApplyRetentionPlan` supporta predicato fisso e `KeepLatestPerJob`.
4. `api_requests` resta sul percorso storico `DeleteOldAPIRequests`.

**Come completarlo (resta)**

- [x] Retention di dead letter, outbox, eventi, risultati, step e run.
- [x] Piano applicato da `system.cleanup` su tutti i piani disponibili.
- [x] Test del piano, del filtro outbox, del progress-only e dell'ultimo
      risultato per job.
- [x] Coalescenza degli eventi `still working` entro 1 s
      (`ProgressCoalescer`, `coalesced_updates`).
- [x] Telemetria dei resource report e del monitor YouTube nel piano
      (`run_resource_*`, `monitor_enqueue_outbox`, `replay_bundles`).
- [x] Cache persistente nel piano: `semantic_cache_entries` a 30 giorni su
      `stored_at` e piano `cache` tra i repository di manutenzione
      (`TestDefaultRetentionOpsPrunesSemanticCache`,
      `TestRunRetentionAppliesUnionPlanToCachePlane` e la variante dry-run
      `TestRunRetentionDryRunCountsWithoutDeleting`; commit `1b66c0b99` e
      `69f982039`).
- [x] Le 18 tabelle vuote sono **motivate**: hanno tutte un writer vivo, un
      `DROP` romperebbe il primo run che attraversa quel percorso (o i ticket
      06/08). Vedi la tabella nel ticket 10.
- [ ] Deploy e attivazione del cleanup giornaliero (verifica conteggi).
- [x] Piano `VACUUM` offline e metriche di crescita: runbook con procedura,
      verifica e rollback
      ([db-offline-vacuum-and-growth.md](../../operations/db-offline-vacuum-and-growth.md))
      e strumento `scripts/ops/db-growth.sh` (dimensione, WAL, freelist, righe,
      età, MB/giorno; `--record`/`--check` per il timer giornaliero).
- [ ] Esecuzione: timer di campionamento attivo e `VACUUM` in finestra quando
      `reclaimable ≥ 10%` (oggi 0: non c'è spazio da reclamare).

**Verifica in produzione (2026-12-07 10:47Z): piano nuovo non attivo, buco
chiuso.** Il build attivo (09:18Z) non contiene `retention_db_*`; l'ultimo
`system.cleanup` riporta solo `api_requests_deleted`/`orphan_files_deleted`/
`temp_files_deleted`. Dry-run in sola lettura del piano nuovo sui tre piani:
primary 0, observability 0, jobs **10.588** righe — tutte su
`job_registry_metrics`, che `DefaultRetentionOps` **non** includeva: il cleanup
runtime non l'avrebbe mai potata, restando appesa al solo timer legacy del CLI.
Corretto aggiungendo al piano runtime `job_registry_metrics` (7 g),
`job_registry_events` (30 g) e `job_payloads` (30 g, solo job terminali);
`go test ./internal/platform/sqlite/` verde. Le altre tabelle sono a 0 perché
il deployment ha dati di al più 3 giorni: il controllo con finestra di 1 giorno
trova 13.184 `job_events`, 21.160 `job_steps`, 917 `job_results`, 812
`outbox_events`, quindi le predicate funzionano e lo zero è solo età dei dati.

**Rilevato durante la stesura del piano VACUUM:** tutti i piani hanno
`auto_vacuum=0`, quindi `PRAGMA incremental_vacuum(500)` nel cleanup online è un
no-op che ritorna successo: oggi l'unico percorso che restituisce spazio al
filesystem è il full `VACUUM` del timer legacy (03:30). Il runbook lo copre e
propone `auto_vacuum=INCREMENTAL` come opzione una-tantum in finestra. Il buco
sulla cache persistente — `semantic_cache_entries` fuori dal piano e piano
`cache` fuori dai repository di manutenzione — è stato chiuso: il piano unione
gira sui quattro piani e pota l'entry più vecchia di 30 giorni (runbook §7).

**Verifica**
```bash
go test ./internal/platform/sqlite/ -run 'TestApplyRetentionPlan|TestDefaultRetentionOps' -count=1
go test ./internal/capabilities/assets/maintenance/ -count=1
sqlite3 data/jobs/jobs.db.sqlite "pragma freelist_count;"
scripts/ops/db-growth.sh --check
```

**Dipendenze:** deploy (03), finestra offline per lo swap/VACUUM.
**Stima residua:** 1 giorno + deploy.

---

## 11 — Pulizia disco e artefatti — PARZIALE

**Problema:** binari di test, DB orfani, build dir e MP4 in `/var/tmp`.

**Fatto:** rimossi 84 MB di test binary; quarantena di `media.db` e
`pipelinegen.db.sqlite`; `.gitignore` copre `*.test`, `*.db` e `*.db.sqlite`;
`make verify-artifacts` (`scripts/ci/check-artifacts.sh`) blocca test binary
> 1 MB e DB SQLite orfani nella root.

**Come completarlo (resta)**

- [x] Nessun `*.test` > 1 MB nella root, con check periodico.
- [x] `.gitignore` aggiornato.
- [ ] Decidere su `.r15-build`, `.pg-fixbuild`, `.trash-cleanup-20261205`
      dopo aver verificato che non contengano lavoro non committato.
- [ ] Per i MP4 in `/var/tmp`: caricare su Drive o archiviare, poi rimuovere.
- [ ] `/var/tmp` sotto la soglia concordata (es. 5 GB) e spazio libero > 100 GB
      (richiede conferma dell'operatore).

**Verifica**
```bash
make verify-artifacts
find . -maxdepth 1 -type f -perm -u+x -size +1M -ls
du -sh /var/tmp/* | sort -hr | head
df -h /
```

**Dipendenze:** conferma dell'operatore. **Stima residua:** 1 h + backup.

---

## 12 — Template payload e cartella Drive unica — PARZIALE (unicità al preflight)

**Problema:** payload copiati a mano (v1…v31); una run ha scritto nella
cartella di un'altra all'85%.

**Come risolverlo**

1. Creare `payload.template.json` con segnaposto e un generatore
   (`velox payload render` o script) che produca il payload finale.
2. Preflight:
   - rifiutare `drive_subfolder_name` duplicato sotto lo stesso parent;
   - rifiutare se la cartella contiene già un MP4 finale di un altro job;
   - includere `job_id`/run nel nome per costruzione.
3. `payloadlint`: campi obbligatori, versione, coerenza durata/parole,
   divieto di `vN` manuale.
4. Payload generati content-addressed (SHA nel nome); `ops/jobs` conserva
   solo quello inviato.

**Come completarlo**

- [ ] Un video = un payload generato da template, con SHA.
- [x] Riuso di una cartella esistente → rifiuto al preflight (422) con il job
      precedente nominato. Il ledger è `job_results.result_payload`: nessuna
      lettura di Drive, e la finestra è quella della retention (ticket 10).
- [ ] Crescita di `ops/jobs` limitata ai payload inviati.

**Verifica**
```bash
# due payload con la stessa cartella: il secondo deve fallire
VELOX_PREFLIGHT_ONLY=1 refactored/scripts/submit-and-poll.sh DUP.json PROJECT
```

**Dipendenze:** per il preflight nessuna (fatto). Per il template serve una
decisione di flusso con l'operatore: quali campi sono parametri e dove vivono i
testi. **Stima residua:** 1 giorno.

---

## 13 — Fonte unica dei ticket — archiviato in `archive/`

**Fatto:** `refactored/docs/tickets/00-INDEX.md`.

**Come completarlo**

1. Aggiungere un check CI che verifichi: link locali risolvibili, ogni ticket
   con `Stato`, `Priorità`, `Area`, e prova (SHA/comando) se `FATTO`.
2. Script `scripts/check-tickets.sh` (o test Go) eseguito in CI.
3. Aggiornare l'indice a ogni chiusura; niente ticket duplicati.

**Come completarlo**

- [x] La CI fallisce su link rotto o stato mancante (`make verify-tickets`).
- [x] Ogni ticket `FATTO` ha SHA/output.
- [x] Gli snapshot (`.r15-build/`, `.pg-fixbuild/`, `.trash-cleanup-*/`) sono
      fuori da `rg`/`git grep` via `.gitignore` di root.
- [ ] Nessun ticket duplicato tra aree.

**Verifica**
```bash
scripts/check-tickets.sh
```

**Stima:** 1 giorno.

---

## 14 — Verifica immagini con VLM spento

**Problema:** immagini accettate a 0,75 fisso quando il VLM è off; nessuna
verifica visiva e nessun flag nell'output.

**Stato (2026-12-07): RINVIATO — decisione prodotto/ML, non task di codice.**
Il 0,75 è un comportamento dichiarato e pinnato (`entity_image_optional_vlm_test.go`),
non un bug nascosto. Un fix corretto richiede un modello di embedding e
immagini di riferimento per entità, una coda offline `image.verify` e un
contratto di output `image_verification`, nessuno dei quali esiste o è deciso.
Senza quelle scelte, cambiare la soglia o il default `unverified`
modificherebbe la selezione immagini di tutti i video senza misura. Vedi
“Perché resta com'è” nel ticket.

**Come risolverlo**

1. Aggiungere `image_verification: verified|unverified|rejected` e la
   motivazione al risultato, senza cambiare il punteggio in silenzio.
2. Coda offline `image.verify`: face-count, OCR del nome, embedding (ArcFace
   o simile) contro il riferimento dell'entità.
3. Report giornaliero delle immagini non verificate per entità/video.
4. 0,75 solo per fonti `trusted`; per le altre default `unverified`.
5. Test: persona diversa con nome nel filename → non `verified`.

**Come completarlo** (tutti bloccati dalla decisione su modello/reference/coda)

- [ ] Ogni video `SUCCEEDED` ha lo stato immagine per scena.
- [ ] Immagine volutamente errata → `rejected`/`unverified`.
- [ ] Report giornaliero con conteggi.
- [ ] Nessun `0,75` come unico segnale di qualità.

**Verifica**
```bash
# payload con immagine errata
jq '.scenes[].image_verification' REPORT.json
```

**Dipendenze:** modello di embedding, immagini di riferimento per entità e
coda offline — tutte da decidere. **Stima:** 1 settimana dopo la decisione.

---

## 15 — Verifica Master 51 (sola lettura)

**Problema:** i numeri dell'audit (8,39 GB, 676 quarantena, 1.406 FK) non
sono verificati.

**Stato del blocco (2026-12-07 12:15Z):** il Master è raggiungibile da questo
host (`https://veloxmanager.duckdns.org/health` → 200; porta 22 aperta su
`51.91.11.36`; `77.93.152.122` è il Producer 77 locale). Il blocco non è la
rete: è la credenziale (`Permission denied (publickey,password)` su
`root@51.91.11.36`). Serve una
chiave SSH o un altro accesso con cui copiare il DB.

**Come risolverlo**

1. Sul Master, lavorare su una **copia** o snapshot, non sul DB live.
2. Eseguire:
   ```bash
   sqlite3 master.db "PRAGMA integrity_check;"
   sqlite3 master.db "PRAGMA foreign_key_check;" | wc -l
   sqlite3 master.db "SELECT status, count(*) FROM assets GROUP BY 1;"
   sqlite3 master.db "VACUUM INTO '/tmp/master-compact.db';"
   ```
3. Raccogliere età/motivo delle quarantene, blob ancora referenziati, tabelle
   coinvolte nelle FK, spazio recuperabile.
4. Allegare il report al ticket.

**Come completarlo**

- [ ] Report con i numeri reali allegato.
- [ ] Se confermati: ticket di remediation separato con priorità.
- [ ] Se non confermati: ticket chiuso come "claim non riprodotto" e indice
      corretto.

**Verifica:** output dei comandi sopra, con data e host.

**Dipendenze:** accesso al Master. **Stima:** 1 h. **Rischio:** non toccare
asset in quarantena senza piano di ripristino.

---

## 16 — Preflight dei canali non pubblicabili

**Problema:** un `channel_name` che risolve su un canale bloccato/inattivo
passa il preflight e fallisce solo alla consegna, dopo TTS, NLP e render.

**Come risolverlo (implementato e committato in `622e0a873`)**

1. Il catalogo Master espone `Publishable` e `BlockReason`
   (`internal/platform/veloxsocial/client.go`).
2. Il preflight ha una porta stretta
   (`PublishingTargetPreflightReader`) e un gate di processo
   (`scriptpreflight.PublishingChannelReader`).
3. Un solo catalogo scelto dal knob `VELOX_FINAL_JOB_SOCIAL_CATALOG` (default
   Master), con la stessa credenziale M2M dell'handoff.
4. Verdetti: unknown/ambiguo → 422; risolto ma non pubblicabile → warning con
   `block_reason`; solo `destination_id` → nessun lookup; catalogo assente o
   `instaedit` → `unverified`.

**Come completarlo**

- [x] Commit in `refactored/` e push su `origin/main` (`622e0a873`).
- [x] Deploy del binario con lo SHA registrato (`d1b758a65`, avvio 12:04:45Z,
      identity check del deploy superato).
- [ ] Verifica live dello scope `social.channels.read` (403 = scope mancante,
      non canale assente). **Eseguita e FALLITA il 2026-12-07 12:12Z:** il
      Master risponde `403 m2m_scope_rejected` a ogni lettura del catalogo,
      quindi ogni payload con `publishing_targets` prende 422 senza verificare
      niente. Il gate non è sbagliato: manca lo scope alla chiave M2M. La
      stessa `m2m_scope_rejected` è sul submit del Master
      (`job_submit_core.go:151`), quindi oggi anche un submit reale con
      `publishing_targets` viene rifiutato.
- [ ] Concedere `social.channels.read` alla chiave M2M del Producer sul Master
      (operazione fuori da questo repo), poi ripetere la prova live: canale
      reale → verdetto, nome inesistente → errore esplicito su quel nome.
- [ ] Prova end-to-end del warning con un payload che nomina un canale
      bloccato, senza render né submit.

**Verifica**
```bash
go test -count=1 ./internal/platform/veloxsocial \
  ./internal/capabilities/script ./internal/app/wiring/scriptpreflight \
  ./internal/app/modules/script
VELOX_PREFLIGHT_ONLY=1 refactored/scripts/submit-and-poll.sh PAYLOAD.json PROGETTO
```

**Dipendenze:** 03 (commit/push), 07 (dry-run più ampio). **Stima:** 0,5
giorno + deploy. **Nota:** il ticket copre solo la pubblicabilità, non asset,
binding, griglia frame, `avcC` o sottocartella Drive.

## Problemi incontrati e già risolti

| Problema | Come è stato risolto | Come è completato |
|---|---|---|
| 409 InstaEdit interpretato come "stessa chiave, stesso corpo" | Semantica corretta: stessa chiave + corpo diverso; recupero solo con titolo esatto, target e post recente | 4 test verdi; resta il deploy (ticket 02) |
| Cache NER condivisa: due run concorrenti facevano stampede (4 chiamate) | `singleflight` + double-check nella cache | Test di concorrenza pinna 3 chiamate; suite `scripts` verde |
| Test di concorrenza assumeva 6 chiamate | Aggiornato a 3; isolamento per-run ancora verificato | Test dedicato verde |
| `build-isolated.sh` usava `$@` della funzione di fallback | Array `CMD` catturato prima | `bash -n` + fallback con exit 0 |
| `media.db` 0 B e `pipelinegen.db.sqlite` orfani | Quarantena in `/tmp/velox-audit-orphans-20261207/` e rimozione | Verificato che nessun servizio li usi |
| Voce italiana francese | WONTFIX: decisione dell'operatore | Nessuna modifica a config/pin test |
| `TasksMax=64` nella slice faceva abortire il linker (`ld … signal 6`, `std::__throw_system_error`) con `cargo -j24` | Portato a 256; la stessa build completa in 17,69 s | Slice reinstallata e provata |
| `sudo scripts/build-isolated.sh` compilava come root: 8 artefatti root-owned e `Permission denied` al build successivo | Lo script entra nella slice come root ma esegue come `SUDO_UID`/`SUDO_GID` con `HOME`/`PATH` dell'utente; eseguibile risolto dentro lo scope | Build reale verde, `find target -user root` = 0 |

---

## Quando un ticket è davvero chiuso

1. Il fix è nel codice committato, non solo nel working tree.
2. Il ticket riporta SHA e il comando che lo verifica.
3. Se serve un deploy, il ticket resta `DA DEPLOY` finché lo SHA distribuito
   non è registrato su `/health`.
4. L'indice `00-INDEX.md` e la tabella di questo piano sono aggiornati.
5. Se il problema era un claim dell'audit, il verdetto claim-per-claim è
   corretto.
