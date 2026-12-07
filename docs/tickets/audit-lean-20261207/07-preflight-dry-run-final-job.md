# 07 — Nessun fail-fast: 34 fallimenti a fine pipeline costano 353,6 minuti

**Data:** 2026-12-07
**Priorità:** P1 (46,6% di tutto il tempo fallito)
**Area:** preflight `/api/script/preflight` + compilatore `final_job`
**Impatto:** 34 job falliti in `PUBLISHING_DOCUMENTS` su 106 (353,6 min);
altri 46 in `GENERATING_SCENE_TEXT` (213,4 min) e 12 in `RENDERING_VIDEO`
(133,9 min).
**Stato:** PARZIALE, CON REPLAY CHIUSO A 4/5 — il dry-run del piano compilato
esiste e gira all'hand-off prima della serializzazione e di ogni submit; il
replay r12–r16 (`final_job_plan_replay_r12_r16_test.go`) rifiuta ora **4 dei 5
run** (r12, r14, r15, r16); r13 non è un difetto di piano (guasto Chronon3D) e
resta fuori per costruzione. Il dry-run **non** è eseguibile dentro
`POST /api/script/preflight`: la rotta non ha un piano, e il payload non lo
contiene (vedi «Perché la rotta non può compilare il piano» qui sotto).
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test ./internal/capabilities/scripts/finaljob/ -run DryRun -count=1` e `go test ./internal/capabilities/script/ -run FinalJob -count=1` verdi; `DryRunFinalJobPlan` è chiamato da `BuildFinalJobPayload` prima della serializzazione. Replay: `go test -count=1 -run TestFinalJobPlanReplay -v ./internal/capabilities/scripts/finaljob/` → 7 test, 7 PASS (4 rifiuti r12/r14/r15/r16, 1 forma preparata verde, r13 fuori scope, forme r17b/v30 verdi). La chiusura di r14 (provenienza stock nei runtime asset → `STOCK_SEGMENT_FRAME_SHORTFALL`) è committata su `main` (`67e3a7088`), non più solo nel working tree.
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
  `FRAME_GRID_OVERFLOW`, `MANIFEST_BINDING_NOT_EXACT`,
  `STOCK_SEGMENT_FRAME_SHORTFALL` (aggiunto il 2026-12-07: griglia frame
  esatta per un segmento che il Master copia intero come stock);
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
- [x] Replay di r12–r16 eseguito sul dry-run del piano: **4/5 rifiutati con la
  causa reale** (r12, r14, r15, r16); r13 non è decidibile dal piano (guasto
  provider). Nessun TTS avviato: il dry-run legge due documenti in memoria.
- [x] Nessun falso positivo: le forme r17b/v30 restano verdi (5 replay di
  controllo), e il test pinna che il dry-run non si arroghi controlli che non sa
  fare (overlay/provider).
- [x] Tempo: l'intera matrice r12–r16 + 5 replay di controllo costa ~40 ms
  (budget 10 s).
- [x] Il buco r14 è chiuso senza toccare il wire: la provenienza stock/preparato
  che serviva e' gia' nei runtime asset (`role=stock` / `stock_pool_member`),
  quindi il dry-run la usa per negare la tolleranza del frame clonato
  (`STOCK_SEGMENT_FRAME_SHORTFALL`). Replay: 4/5 rifiutati; il quinto (r13) e'
  un guasto di provider, non un difetto di piano.
- [ ] "5/5 rifiutati al preflight" resta non raggiungibile per costruzione: la
  rotta non ha il piano e i payload r12–r16 non lo dichiarano. Vedi la sezione
  dedicata; la decisione residua e' se il piano "dichiarato" (timeline
  sintetica) debba esistere come seconda verita'.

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
| r14 | `job_1796582417288404551_7f3b09bb` | `source_duration_us=5000000` vs `frame_count=121` a 24/1 (atteso 5.041.666) | **rifiutato** | `STOCK_SEGMENT_FRAME_SHORTFALL` | 140 µs |
| r15 | `job_1796583365632551776_80f62ea0` | runtime asset `d90175…8614` senza Drive identity | **rifiutato** | `MASTER_ASSET_LOCATOR_MISSING` | 48 µs |
| r16 | `job_1796584099478799277_4c7110d0` | `segment-0005` manifest binding non esatto | **rifiutato** | `MANIFEST_BINDING_NOT_EXACT` | 31 µs |

**Perché r14 non era rifiutato (chiuso il 2026-12-07, vedi sotto).**
`frameDurationViolation`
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

## r14 chiuso: la provenienza era già sul documento giusto (2026-12-07)

La diagnosi del ticket precedente chiedeva un fatto **nuovo sul wire**
(`stock` vs `preparato`, o `clone_allowed`). Non serve: il fatto esiste già, ma
sul documento complementare. `DryRunFinalJobPlan` riceve la lista dei runtime
asset, e ogni asset dice come il Master lo trasporta (`role: "stock"`, oppure
`stock_pool_member: true`). Il piano non lo dice, la coppia piano+asset sì.

- `kernel/script/finaljob.FrameDurationViolation(..., cloneAllowed bool)`:
  la tolleranza del frame clonato vale **solo** per un placement preparato. Lo
  stesso predicato resta unico; il seal continua a chiamarlo con
  `cloneAllowed=true` (non ha la provenienza), il dry-run lo chiama con
  `false` per gli asset trasportati come stock.
- Codice dedicato `STOCK_SEGMENT_FRAME_SHORTFALL`, emesso **solo** per lo
  scarto che la regola permissiva lasciava passare: un difetto non viene
  stampato due volte.
- Controllo aggiunto alle `Checks` del dry-run (`stock_frame_grid`) e valutato
  prima della lettura della durata dell'asset: la griglia frame dipende dagli
  fps, non dalla durata, quindi un asset senza durata dichiarata non lo nasconde.

Esito: **4/5 rifiutati** (r12, r14, r15, r16). r13 resta fuori perché il socket
Chronon3D era chiuso: rifiutarlo sarebbe indovinare lo stato di un demone.
Nessun falso positivo: `TestFinalJobPlanReplayR14PreparedCloneTailStaysGreen`
pinna che lo stesso scarto di griglia resta verde quando l'asset è preparato,
perché lì il preparer clona davvero il frame mancante.

## Perché la rotta non può compilare il piano (verificato sui payload reali)

Richiesta: eseguire il dry-run dentro `POST /api/script/preflight`. Non è
realizzabile senza inventare una seconda verità, e ora c'è la prova sul dato:

```bash
grep -c '1ab722c570ce0cdddf4cedf2c88a751d3ce866011f5f5a0e6a171f6dadbf307b' \
  ops/jobs/albano_romina_20261206/albano-romina-20261206-5scene-epilogo-postscene-bg-r12.generate.json
# → 0
```

Il payload r12 non nomina l'asset che è fallito: l'asset lo sceglie la run
(`media_mode=stock_only`, pool stock, `stock_bindings: null`). Lo stesso vale per
r15. Il payload dichiara `script_params.segments` con `topic`/`source_text` ma
**nessuna durata**: le durate nascono dal TTS, e la griglia frame e la timeline
dal mix certificato. Un piano costruito alla rotta avrebbe durate sintetiche,
cioè un secondo piano da mantenere, che può divergere da quello vero —
esattamente il rischio che questo ticket doveva togliere.

La rotta quindi continua a dichiarare il rinvio, ma con la ragione misurata
invece che generica, e il verdetto vero resta all'hand-off: su r12–r16 vale 4/5,
deciso in microsecondi e prima di ogni submit.

## Cosa manca

1. **`avcC` byte-level** (ticket 05) e **sottocartella Drive** (ticket 12):
   restano i due controlli che il piano non può decidere.
2. **Decisione sul piano dichiarato**: se si vuole un fail-fast anche per la
   classe "asset scelto a runtime", serve compilare un piano da timeline
   sintetica e mantenerlo allineato al compilatore vero. È una scelta di
   prodotto, non un fix: oggi la rotta dichiara la parte che non può provare
   invece di fingere un verde.
