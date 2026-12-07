# 07 — Nessun fail-fast: 34 fallimenti a fine pipeline costano 353,6 minuti

**Data:** 2026-12-07
**Priorità:** P1 (46,6% di tutto il tempo fallito)
**Area:** preflight `/api/script/preflight` + compilatore `final_job`
**Impatto:** 34 job falliti in `PUBLISHING_DOCUMENTS` su 106 (353,6 min);
altri 46 in `GENERATING_SCENE_TEXT` (213,4 min) e 12 in `RENDERING_VIDEO`
(133,9 min).
**Stato:** PARZIALE — il dry-run del piano compilato esiste e gira all'hand-off
prima della serializzazione e di ogni submit; non è eseguibile dentro
`POST /api/script/preflight`, che non ha ancora un piano. Manca la suite di
replay r12–r16. Il codice è committato e pushato su `origin/main`
(`622e0a873`, 2026-12-07).
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test ./internal/capabilities/scripts/finaljob/ -run DryRun -count=1` e `go test ./internal/capabilities/script/ -run FinalJob -count=1` verdi; `DryRunFinalJobPlan` è chiamato da `BuildFinalJobPayload` prima della serializzazione.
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
- [ ] Replay di r12–r16: 5/5 rifiutati al preflight, nessun TTS avviato.
- Nessun falso positivo sui payload r17b/v30 che devono passare.
- Tempo del dry-run < 10 s su 6 scene.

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

## Cosa manca

1. **Replay r12–r16**: serve la suite che ricostruisce i payload e li spinge
   attraverso l'hand-off; il dry-run rifiuterà i casi con asset non
   localizzabile o finestra fuori asset, ma la prova 5/5 non è eseguita qui.
2. **Dry-run nella rotta**: richiederebbe di compilare il piano da dati
   dichiarati (scene text e audio sintetici). Oggi la rotta dichiara il rinvio
   invece di fingere un verdetto; farlo davvero è un lavoro a sé e va deciso se
   il piano "dichiarato" debba essere una seconda verità da mantenere.
3. **`avcC` byte-level** (ticket 05) e **sottocartella Drive** (ticket 12):
   restano i due controlli che il piano non può decidere.
