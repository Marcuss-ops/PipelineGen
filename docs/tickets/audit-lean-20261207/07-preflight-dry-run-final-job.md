# 07 — Nessun fail-fast: 34 fallimenti a fine pipeline costano 353,6 minuti

**Data:** 2026-12-07
**Priorità:** P1 (46,6% di tutto il tempo fallito)
**Area:** preflight `/api/script/preflight` + compilatore `final_job`
**Impatto:** 34 job falliti in `PUBLISHING_DOCUMENTS` su 106 (353,6 min);
altri 46 in `GENERATING_SCENE_TEXT` (213,4 min) e 12 in `RENDERING_VIDEO`
(133,9 min).
**Stato:** PARZIALE — il dry-run del piano compilato esiste e gira all'hand-off
prima della serializzazione e di ogni submit; non è eseguibile dentro
`POST /api/script/preflight`, che non ha ancora un piano. Il replay r12–r16 è
stato eseguito il 2026-12-07 (`final_job_plan_replay_r12_r16_test.go`): **3 dei
5 run sono rifiutati**, r14 resta un buco dichiarato (serve un fatto sul wire
stock/preparato) e r13 non è un difetto di piano (guasto Chronon3D). Il codice è
committato e pushato su `origin/main` (`622e0a873`, 2026-12-07).
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test ./internal/capabilities/scripts/finaljob/ -run DryRun -count=1` e `go test ./internal/capabilities/script/ -run FinalJob -count=1` verdi; `DryRunFinalJobPlan` è chiamato da `BuildFinalJobPayload` prima della serializzazione. Replay: `go test -count=1 -run TestFinalJobPlanReplay -v ./internal/capabilities/scripts/finaljob/` → 6 test, 6 PASS.
**Altri parziali:** il gate di pubblicabilità dei canali è atterrato a parte
([ticket 16](16-preflight-canali-non-pubblicabili.md)): ferma un errore
deterministico noto prima del render, ma non è il dry-run del compilatore.

## Sintomo

Distribuzione dei fallimenti `script.generate` per stage:

| Stage | Job | Minuti bruciati | Min/job |
|---|---:|---:|---:|
| PUBLISHING_DOCUMENTS | 34 | 353,6 | 10,4 |
| GENERATING_SCENE_TEXT | 46 | 213,4 | 4,6 |
| RENDERING_VIDEO | 12 | 133,9 | 11,2 |
| COMPILING_AUDIO | 14 | 58,0 | 4,1 |

Le cause dei 34 fallimenti tardivi sono tutte verificabili **prima** di
partire: locatore asset mancante (`master_asset_bridge`), binding manifest
non esatto, griglia frame, `avcC` non copy-compatibile, `stockpool:`,
sottocartella Drive duplicata. Due job sono morti per **10 ms** e **17 ms** di
scarto dopo 14,9 e 14,5 minuti.

La catena r12→r17b è l'esempio: 31,5 minuti di compute fallito per errori
deterministici, scoperti solo alla fine.

## Causa

Il preflight attuale valida payload, stock pool e durate, ma **non esegue il
compilatore del final job**. Le classi di errore che vivono nel compilatore
(unicità del binding, compatibilità copy, griglia frame, risoluzione asset)
non hanno un gate anticipato. Ogni fix dei ticket #16–#27 ha aggiunto un
controllo, ma in punti diversi e senza un dry-run unico.

## Fix

1. **Aggiungere uno step `final_job.dry_run`** a `/api/script/preflight`:
   compilare il piano completo **senza renderizzare** e senza chiamare TTS.
2. **Riusare lo stesso codice del runtime**: eseguire
   `CompileFinalJobPlan` (o l'entrypoint equivalente) con un renderer no-op e
   un resolver che fa `HEAD` sugli asset. Non una seconda implementazione.
3. **Verifiche minime nel dry-run**:
   - ogni asset `role=clip`/`overlay` risolvibile (HEAD 2xx) e SHA coerente;
   - unicità del binding manifest per placement;
   - `avcC`/profilo copy-eligibile (collega il ticket 05);
   - griglia frame esatta per ogni finestra;
   - `drive_subfolder_name` unico e non già usato (ticket 12);
   - spazio disco e disponibilità voce TTS.
4. **Errori strutturati**: stessa classe del runtime (`MASTER_ASSET_NOT_FOUND`,
   `MANIFEST_BINDING_NOT_EXACT`, `FRAME_GRID_OVERFLOW`, …) con il campo che
   nomina l'asset/scena.
5. **Regressione**: un test per ciascun payload r12–r16 che deve essere
   rifiutato dal preflight con la causa reale, in < 5 s.

## Cosa è atterrato il 2026-12-07: il dry-run del piano

Il compilatore non può girare nella rotta: il piano nasce dal testo delle scene
(generatore) e dalla timeline audio certificata (TTS), che avvengono **dopo** il
preflight. Il dry-run gira quindi nel punto in cui i due documenti che il Master
riceve esistono entrambi e nulla è ancora stato inviato: dentro
`finalJobFinalizeEnvelope`, dopo la seal e dopo la preparazione dei frammenti,
prima della serializzazione e del submit.

`DryRunFinalJobPlan(plan, runtimeAssets)`
(`internal/capabilities/scripts/finaljob/final_job_plan_dry_run.go`):

- riusa i validatori della seal (`FinalJobValidateVideoCoverage`,
  `ValidateFinalJobPlanBindingRules`) invece di riscriverne le regole;
- aggiunge il fatto che la seal non può vedere: per **ogni asset del piano**
  esiste il runtime asset corrispondente, con Drive id/URL/`source_uri`, SHA-256
  uguale, dimensione positiva;
- controlla che ogni finestra sorgente stia dentro la durata dichiarata
  dell'asset (la classe dei 10–17 ms di scarto);
- emette codici stabili: `MASTER_ASSET_NOT_FOUND`,
  `MASTER_ASSET_LOCATOR_MISSING`, `MASTER_ASSET_SHA_MISMATCH`,
  `MASTER_ASSET_SIZE_MISSING`, `SOURCE_WINDOW_BEYOND_ASSET`,
  `FRAME_GRID_OVERFLOW`, `MANIFEST_BINDING_NOT_EXACT`;
- non blocca su ciò che non può provare: `copy_eligible=false` dichiarato è un
  warning, una durata non dichiarata è `unverified`, non un verde.

Il verdetto viene rifiutato come `final_job plan dry-run refused the hand-off: …`
prima di qualsiasi submit; warning e controlli non eseguibili finiscono nel
preflight status della run (`overlaystatus`).

Nella rotta `POST /api/script/preflight` il corpo di un payload `final_job=true`
riporta `final_job.plan_dry_run = "deferred"` con l'elenco dei controlli che
gireranno all'hand-off e di quelli che richiedono ancora una fonte esterna
(overlay, `avcC` byte-level del ticket 05, sottocartella Drive del ticket 12,
durata audio certificata). Così un preflight verde non può più essere letto come
"piano valido".

## Criteri di accettazione

- [x] Primo controllo deterministico al preflight (ticket 16): un canale non
  pubblicabile produce un warning con la destinazione, prima del render.
- [x] Dry-run del piano compilato prima di ogni submit: asset locabile e
  coerente, finestra dentro l'asset, griglia frame, binding esatto
  (`final_job_plan_dry_run_test.go`, 9 casi).
- [x] La rotta preflight dichiara il dry-run del piano come `deferred` invece di
  lasciare un verde ambiguo (`handler_preflight_final_job_test.go`).
- [x] Replay di r12–r16 eseguito sul dry-run del piano: **3/5 rifiutati con la
  causa reale** (r12, r15, r16), r13 non decidibile dal piano, r14 buco
  dichiarato. Nessun TTS avviato: il dry-run legge due documenti in memoria.
- [x] Nessun falso positivo: le forme r17b/v30 restano verdi (5 replay di
  controllo), e il test pinna che il dry-run non si arroghi controlli che non sa
  fare (overlay/provider).
- [x] Tempo: l'intera matrice r12–r16 + 5 replay di controllo costa ~40 ms
  (budget 10 s).
- [ ] Il criterio originale "5/5 rifiutati" non è raggiungibile: vedi l'esito
  sotto. Va deciso se il buco r14 si chiude con un fatto sul wire o se resta
  accettato con warning.

## Verifica

```bash
VELOX_PREFLIGHT_ONLY=1 refactored/scripts/submit-and-poll.sh \
  refactored/ops/jobs/produzioni-20261206/contorno-inchiesta-2026.v30-remy-it-20261206.generate.json \
  produzioni-20261206
```

Confrontare il verdetto con l'errore storico del job corrispondente.

```bash
# il dry-run del piano, in isolamento
cd refactored && go test -count=1 -run DryRun ./internal/capabilities/scripts/finaljob/
```

## Replay r12–r16: esito reale (2026-12-07)

Suite: `internal/capabilities/scripts/finaljob/final_job_plan_replay_r12_r16_test.go`.
Ogni caso ricostruisce la forma consegnata alla produzione con i **valori
registrati** in `jobs.error` (SHA, `segment_id`, `frame_count`,
`source_duration_us`), non con numeri inventati.

| Run | Job | Causa storica (ledger) | Dry-run | Codice | Tempo |
|---|---|---|---|---|---|
| r12 | `job_1796580843322177430_824084d6` | asset 17 non trovato dal `master_asset_bridge` (nessun locator) | **rifiutato** | `MASTER_ASSET_LOCATOR_MISSING` | 28 µs |
| r13 | `job_1796581751753282761_a335dac3` | `ipc dial /run/chronon3d/chronon.sock: connection refused` in `COMPILING_AUDIO` | **non decidibile** (guasto provider, non difetto di piano) | — | — |
| r14 | `job_1796582417288404551_7f3b09bb` | `source_duration_us=5000000` vs `frame_count=121` a 24/1 (atteso 5.041.666) | **NON rifiutato: buco** | — | — |
| r15 | `job_1796583365632551776_80f62ea0` | runtime asset `d90175…8614` senza Drive identity | **rifiutato** | `MASTER_ASSET_LOCATOR_MISSING` | 48 µs |
| r16 | `job_1796584099478799277_4c7110d0` | `segment-0005` manifest binding non esatto | **rifiutato** | `MANIFEST_BINDING_NOT_EXACT` | 31 µs |

**Perché r14 non è rifiutato.** `frameDurationViolation`
(`internal/kernel/script/finaljob/binding_rules.go`) ammette "un frame sorgente
clonato" per **ogni** placement, perché il preparer misurа i byte e copia solo
il frame mancante. Per un placement stock il Master packet-copia il file intero e
rifiuta la stessa forma: la tolleranza esiste dal 2026-11-29 (`8b76ddf5a`),
prima di r14, quindi non è una regressione ma una divergenza fra i due lati.
Chiuderla richiede un fatto che il piano non porta: `PlanSegment` non dice
stock o preparato, e `PlanAsset` porta solo `kind: "video"`. Stringere la regola
senza quel marcatore rifiuterebbe i clip preparati per cui la tolleranza esiste.
Il test
`TestFinalJobPlanReplayR14FrameGridGapIsStillOpen` pinna il buco e fallirà nel
momento in cui il dry-run diventerà capace di deciderlo, chiedendo di aggiornare
la matrice.

**r13** non è materia di questo ticket: il socket Chronon3D era chiuso. Un
dry-run che lo rifiutasse starebbe indovinando lo stato di un demone; il test
verifica anche che le `Checks` dichiarate non millantino un controllo overlay.

## Cosa manca

1. **Buco r14**: aggiungere al wire il fatto stock/preparato (o
   `clone_allowed`) e stringere `frameDurationViolation` di conseguenza; poi il
   replay passa a 4/5 e r13 resta fuori per costruzione.
2. **Dry-run nella rotta**: richiederebbe di compilare il piano da dati
   dichiarati (scene text e audio sintetici). Oggi la rotta dichiara il rinvio
   invece di fingere un verdetto; farlo davvero è un lavoro a sé e va deciso se
   il piano "dichiarato" debba essere una seconda verità da mantenere.
3. **`avcC` byte-level** (ticket 05) e **sottocartella Drive** (ticket 12):
   restano i due controlli che il piano non può decidere.
