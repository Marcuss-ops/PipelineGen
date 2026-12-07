# 04 — `scene_analysis` ricalcola 171 s a ogni run, senza cache

**Data:** 2026-12-07
**Priorità:** P1 (spreco certo su ogni run riuscita e su ogni retry)
**Area:** `refactored/internal/capabilities/scripts/incremental_coordinator.go`
**Impatto:** 171,2 s per run su r17b (25,1% del wall), 0 cache hit su 6 scene,
anche al sesto run con lo stesso testo verbatim.
**Stato:** COMMITTATO E ATTIVO SUL PRODUCER (`46ff765e1`, 2026-12-07) — cache process-local + persistente cross-process, con `cache_hit`/`cache_status` per scena. Il Producer ricostruito da `main` (`d1b758a65`, avviato 12:04:45Z) ha applicato la migrazione 310 (`schema_migrations` = 310, tabella `semantic_cache_entries` presente) e il log di startup conferma `semantic cache: persistent store wired`. Resta la misura su una run reale (rerun identico con 6/6 `cache_hit`).
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test -count=1 ./internal/capabilities/scripts/vidrush/ ./internal/platform/sqlite/semanticcache/ ./internal/capabilities/scripts/` verdi (incluso `TestRunner_ConcurrentRuns_IsolateVidRushWiring`, che ora pinna 3 chiamate su testo identico); migrazione 310 pinnata da `TestMigrations_307_308...`; `sqlite3 -readonly data/cache/cache.db.sqlite 'select version from schema_migrations'` → 310.

## Sintomo

Dalla run r17b (`run_1796584946625307143_59d208e2e9a5`):

```
STAGE  scene_analysis   19:22:27 → 19:25:18   171.204 ms
OPS    6 × nlp/extract  74.378 / 66.854 / 66.851 / 42.978 / 40.990 / … ms
       cache_hit = 0 su tutte e 6
STAGE  prepare_join     19:23:40 → 19:25:20   100.609 ms  (join_barrier)
```

Le 6 scene sono elaborate in parallelo, ma la somma concorrente è 319,2 s e
il `prepare_join` resta bloccato **100,6 s** dopo che il TTS ha già finito
(72,9 s). Lo stesso testo verbatim era già passato in r12–r16: ~17 minuti di
NLP ripetuti inutilmente nella sola catena r12→r17b.

## Causa

`VidRushIncrementalCoordinator.enrichSegment` (riga 359) chiama
`c.enricher.Enrich(opCtx, c.plan, scene)` alla riga 376 dentro
`MeasureOperation`, ma non esiste alcun livello di cache. L'identità della scena è già disponibile:
`recordResult` scarta i risultati con `TextHash` o `Revision` superati. Quella
stessa identità è la chiave naturale per una cache content-addressed.

## Fix

1. **Chiave di cache**:
   `sha256(TextHash + "|" + plan.Model + "|" + plan.PromptVersion + "|" + language + "|" + enricherVersion)`.
   Non usare `SegmentID` da solo: due scene diverse possono avere lo stesso
   testo e devono condividere il risultato.
2. **Store**: tabella dedicata `scene_analysis_cache` (o
   `job_checkpoints` con `ArtifactCheckpointKind` nuovo, se si vuole
   riusare la retention). Colonne minime: `key`, `text_hash`, `model_version`,
   `result_json`, `created_at`, `last_hit_at`. TTL 30 giorni, `VACUUM` a cura
   del ticket 10.
3. **Lettura**: prima di `c.enricher.Enrich`, lookup; su hit ricostruire
   `VidRushSegmentResult` e validare `SegmentID`/`TextHash` con lo stesso
   controllo di `recordResult`. Su miss, calcolare e scrivere.
4. **Osservabilità**: impostare `cache_status` e `cache_hit` nell'operazione
   `nlp.extract` (i campi esistono già in `run_operation_observations`).
5. **Barriera**: con la cache, `prepare_join` deve partire appena il TTS
   finisce. Misurare il residuo; se resta > 10 s, il collo di bottiglia è
   altrove e va tracciato in un ticket separato.

## Criteri di accettazione

- Rerun identico: 6/6 `cache_hit`, `scene_analysis` < 2 s,
  `prepare_join` < 5 s.
- Primo run a freddo: nessuna regressione (< 5% di overhead).
- Il report della run espone `cache_hit` per ogni scena.

## Implementazione (2026-12-07) — fase 1

`internal/capabilities/scripts/vidrush/semantic_cache.go` aggiunge una cache
process-local, bounded (4096 voci, TTL 24 h), con `singleflight` contro lo
stampede. Si aggancia ai due backend **puri** dell'estrazione, non al
risultato dell'enricher:

- `cachedNERBackend.Extract`: chiave `sha256(language, entityCount, text)`;
- `cachedPhraseSelector.SelectPhrases`: chiave `sha256(JSON(request))`.

Il `SceneIR` e il profilo semantico restano compilati per ogni scena, quindi
identità, posizione e policy non vengono mai riusate da un'altra scena. Il
wiring è in `Runner.beginVidRush`: `WrapNER` e `WrapPhraseSelector` avvolgono
`p.NERPort` e `p.PhraseSelector` prima di `NewSceneIRSegmentEnricher`.

Test verdi: `TestSemanticCacheDeduplicatesNER`,
`TestSemanticCacheDeduplicatesPhraseSelection`,
`TestSemanticCacheNilReceiversStayNil`; il test di concorrenza
`TestRunner_ConcurrentRuns_IsolateVidRushWiring` ora pinna 3 chiamate (testo
identico servito una volta dalla cache condivisa) invece di 6.

### Fase 2 (2026-12-07) — persistenza cross-process

- Migrazione `310_semantic_cache_entries.sql` (piano `cache`): tabella
  `semantic_cache_entries` con `cache_key`, `kind`, `payload`, `schema_version`,
  `stored_at` e indice su `stored_at`.
- `internal/platform/sqlite/semanticcache/store.go`: adapter `Load`/`Save`/
  `DeleteExpired`; `New` verifica la tabella e fallisce chiuso se manca, così
  il wiring degrada a cache process-local invece di fallire la composizione.
- `SemanticCache.SetStore`: su miss in memoria legge dallo store; su calcolo
  scrive in memoria e nello store. La scrittura usa un contesto senza
  cancellazione con timeout di 2 s, così un run annullato non perde il
  risultato appena pagato. Payload > 1 MiB non viene persistito.
- Un errore di lettura/scrittura è un **miss**, non un errore del run;
  `SemanticCacheStats` espone `StoreHits` e `StoreErrors`.
- `CacheProbe` per-call: `enrichSegment` crea il probe, lo passa nel contesto e
  stampa `cache_hit` + `cache_status` (`hit`/`store_hit`/`miss`) su
  `nlp.extract`. Niente contatori globali che mescolano scene concorrenti.
- Wiring: `BuildScriptGenerationRuntime` usa `root.CacheDB`; se il DB cache non
  è disponibile logga un warning e resta sulla cache process-local.
- Test: round-trip/expiry/schema nello store; hit persistente tra due istanze
  della cache (NER e phrase); entry scaduta/corrotta/errore store = miss;
  probe hit memoria vs store; migrazione 310 inclusa nell'allowlist del piano
  cache e nel test `TestMigrations_307_308...`.

## Verifica in produzione (2026-12-07 10:47Z) — feature NON ancora distribuita

Il servizio attivo (`pipelinegen.service`, PID 297457, start 09:19:15Z) esegue
`bin/pipelinegen` con mtime **09:18:19Z**: è un build **precedente** a questo
lavoro (sorgenti `semanticcache/store.go` 10:08Z, `script_generation_runtime.go`
10:36Z). Prova diretta: `strings bin/pipelinegen | grep -c semanticcache` →
`0`, `grep -c semantic_cache_entries` → `0`.

| Controllo | Rilevato |
|---|---|
| `data/cache/cache.db.sqlite` (23,9 MB) — `schema_migrations` | 2 righe, massimo **309** |
| Tabella `semantic_cache_entries` | **assente** |
| Ledger cache dopo un avvio del nuovo build | 310 applicata da `DatabaseSet.Migrate` (`buildbundle/databases.go:166`) |
| `New(store)` sul DB di produzione così com'è | `ErrSchemaMissing` → degrado a cache process-local con warning (comportamento previsto) |

Verifica su **copia** del DB di produzione (nessuna scrittura sul DB vivo):
migrazione 310 applicata, `New` ok, round-trip `Save`/`Load` di 74 byte con
`stored_at` corretto, `DeleteExpired` che rimuove la riga. Lo schema reale della
cache plane accetta la migrazione senza errori.

Conclusione: in produzione **non esiste ancora** cache persistente né la
colonna `cache_hit` popolata dallo store. Il criterio "6/6 `cache_hit`" resta
non verificabile finché il servizio non viene ricostruito e riavviato.

## Verifica

- Test di integrazione: due run con lo stesso testo, contare le chiamate
  all'enricher (la seconda deve farne 0).
- Confronto su `run_operation_observations` tra run a freddo e run ripetuta.
