# 21 — Ritiro codice legacy (V2, fallback SQLite identità, alias/endpoint morti), baseline deadcode/`refactor-metrics` e pin superproject

**Data:** 2026-12-11  
**Priorità:** **P2** (igiene strutturale da eseguire **dopo** le Wave 1–4, basata su telemetria e tool reali, mai refactoring estetico per LOC)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #31 e #32 + audit §13.1, §14)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb` (`scripts/ci/deadcode-baseline.txt` = 211 simboli)
- `VeloxEditing` (superproject): `HEAD=247da6d780` (9 file dirty)  
**File esatti:**
- `refactored/internal/kernel/script/contract_version.go` (righe 23–90)
- `refactored/internal/app/wiring/media/canonical_identity_adapter.go` (righe 41–55)
- `refactored/scripts/ci/deadcode-baseline.txt`
- `/home/pierone/src/go-master/projects/Pyt/VeloxEditing/.gitmodules` & submodule pointers  
**Cross-reference:** [`waste-audit-2026-12-09/08-legacy-v2-contract-retirement.md`](../waste-audit-2026-12-09/08-legacy-v2-contract-retirement.md), [`waste-audit-2026-12-09/09-sqlite-media-resolver-retirement.md`](../waste-audit-2026-12-09/09-sqlite-media-resolver-retirement.md), [`waste-audit-2026-12-09/16-deadcode-deriva-226-vs-211.md`](../waste-audit-2026-12-09/16-deadcode-deriva-226-vs-211.md), [`consolidation-20261211/06-ratchet-sql-assetreconcile.md`](../consolidation-20261211/06-ratchet-sql-assetreconcile.md)  
**Stato:** `CHIUSO-CODICE` (2026-12-11 14:00) — V2 e fallback SQLite ritirati nel codice; restano push/deploy, metrica 7 giorni, migrazione dei payload storici e baseline/pin (voce #32).

**Esito 2026-12-11 14:00:**
- `IsSupportedEnvelopeVersion` accetta solo `EnvelopeVersionCanonical` (3); la costante `EnvelopeVersionLegacy` è rimossa. Un payload V2 risponde 400 con `envelope version 2 is retired; migrate to version 3 (canonical); got 2`.
- Il fallback SQLite di identità è rimosso: `NewCanonicalIdentityResolver(mediaDB *sql.DB)` non accetta più `legacyDB`, non importa `internal/platform/sqlite/mediaregistry` e torna `NoopCanonicalIdentityResolver` quando PostgreSQL manca o non si cabla.
- Nuovo hard gate `percheck_media_identity_sqlite_ban` (scanner + test) vieta il reingresso dell'import nel wiring media.
- Test verdi: `./internal/kernel/script/...`, `./internal/capabilities/script/...`, `./internal/capabilities/scripts/...`, `./internal/app/wiring/media/...`, `./cmd/archcheck/scan/boundaries/...`.
- **Prerequisito non soddisfatto:** la metrica `script_generate_envelope_version_total{version="2"}` non esiste nel codice e non è stata osservata per 7 giorni. Il ritiro è stato eseguito su richiesta esplicita; i 169 payload JSON storici in `ops/`/`scripts/` restano V2 e falliscono chiusi finché non vengono migrati (i risultati di benchmark sono evidenza storica, non input attivi).
- **Residuo:** push dei commit PipelineGen, deploy Producer e pin del superproject (voce #32).

**Esito voce #32 (2026-12-11, `961592d47`):**
- **Gate deadcode riparato e verde:** `scripts/ci/check-deadcode-baseline.sh` confrontava con la collation di default due file ordinati con `LC_ALL=C` e falliva in ogni locale UTF-8 (`comm: file 1 is not in sorted order`); ora `comm` gira con `LC_ALL=C`. `make verify-deadcode` → `211 unreachable production functions, all in the frozen baseline (max 211)`.
- **Deriva di 16 voci azzerata alla radice** (non baselinate, mai alzato il tetto): rimosse `preferStockPoolAsset` e `stockpool.Prefer` (sostituiti da `stockpool.SelectCanonical`), i tre `keyPresent` di `cliprender` (sostituiti da `blockKeyPresent`), `EstimateRequestDuration` (unico ingresso `...ForLanguage`), `CanonicalSubtitlePresets` (registro unico del ticket 16), `CurrentRendererIdentity`/`RendererBuildSHA256`/`renderinfo.Current` e `WithForegroundPriority` (override mai usato), i due setter di test di `maintenance.Service` senza chiamanti, e il resolver SQLite `ResolveSource`/`ResolveContent`/`AuditIdentity` con `identity_audit.go`: erano diventati irraggiungibili proprio col ritiro del fallback in questo ticket. La copertura della classificazione condivisa resta in `capabilities/mediaregistry/canonical_resolution_test.go`.
- Test verdi su `sqlite/mediaregistry`, `cliprender`, `kernel/renderinfo`, `kernel/script`, `media/stockpool`, `ollama/client`, `assets/maintenance`, `wiring/scriptpreflight`, `cmd/velox` (test payload) e sui test del duration estimator.
- **Non eseguibile qui:** i test VidRush di `internal/capabilities/scripts` falliscono per il WIP non committato di un'altra sessione in `incremental_coordinator.go` (`SegmentEnricher not configured`), non per questa modifica; e i pin dei submodule restano da avanzare dopo i push.

**Perimetro aggiornato:** il publisher sociale esterno è fuori dal piano attivo perché il servizio live è su un'altra macchina; non accedere né modificare i suoi checkout. Anche il checkout locale VeloxEditiingg è stato rimosso dal workspace e non va ricreato per questo ticket. I vecchi riferimenti a metriche/script di checkout rimossi sotto sono contesto storico, escluso dai criteri di chiusura qui.

---

## 1. Sintomo & spreco misurato

Diverse aree mantengono ancora **due strade operative parallele** che aumentano il costo di manutenzione e il rischio di regressioni ad ogni modifica:

1. **Fallback SQLite residuo di identità media (§13.1 — deadline `2026-12-31` P2-9):** il resolver SQLite di `clip.render` è già stato ritirato (fail-closed), ma `internal/app/wiring/media/canonical_identity_adapter.go:41-55` mantiene ancora il fallback verso `sqlitemediaregistry.NewCanonicalIdentityResolver(legacyDB)` quando `mediaDB == nil` o `NewPostgresCanonicalIdentityResolver` fallisce → rischio silenzioso di due autorità (PostgreSQL vs SQLite) per la stessa identità media!
2. **Contratto payload V2 accanto a V3 (§14):** `internal/kernel/script/contract_version.go:30-32` (`IsSupportedEnvelopeVersion`) accetta ancora `EnvelopeVersionLegacy = 2` e i 6 campi duplicati (`canonicalOnlyRetiredFields`, righe 37–70).
3. **Residuo operativo e igiene cross-repo:**
   - Alias di configurazione obsoleti, helper subprocess duplicati, vecchie varianti cache (es. `PlacementTag` dopo [ticket 05](05-placement-tag-remux-and-worker-on-regression.md)) e deploy da checkout detached/worktree sporchi. La verifica vale per i checkout mantenuti nel perimetro corrente.
   - Baseline `deadcode` (`refactored/scripts/ci/deadcode-baseline.txt`, 211 righe) da rigenerare **solo dopo** le demolizioni delle Wave 1–4.
   - Submodule pin di `VeloxEditing` (`247da6d780`) indietro rispetto a tutti i fix delle Wave 1–4.

---

## 2. Evidenza verificata nel codice

- **`canonical_identity_adapter.go:41-55`:**
  ```go
  func NewCanonicalIdentityResolver(mediaDB, legacyDB *sql.DB) search.CanonicalIdentityResolver {
      if mediaDB != nil {
          if inner, err := pgmedia.NewPostgresCanonicalIdentityResolver(mediaDB); err == nil {
              return &canonicalIdentityAdapter{inner: inner}
          }
      }
      if legacyDB == nil {
          return search.NewNoopCanonicalIdentityResolver()
      }
      inner, err := sqlitemediaregistry.NewCanonicalIdentityResolver(legacyDB) // <-- fallback SQLite residuo!
  ```
  Nota di sicurezza: se `mediaDB != nil` ma `NewPostgresCanonicalIdentityResolver(mediaDB)` restituisce un errore, cade silenziosamente su SQLite invece di fallire chiuso!
- **`contract_version.go:30-32`:** `return version == EnvelopeVersionLegacy || version == EnvelopeVersionCanonical`.
- **`refactored/scripts/ci/deadcode-baseline.txt`:** 211 righe.
- **Nota critica sull'audit storico:** i numeri "149 gruppi duplicati" e "39 funzioni complessità > 40" risalgono al **26 novembre** e non sono misure correnti — vanno rimisurati con gli strumenti esistenti, mai usati come target cieco.

---

## 3. Causa radice

Le migrazioni P2-9 (PostgreSQL SSOT) e V2→V3 sono state portate fino al 90% lasciando aperti i ponti di retrocompatibilità in attesa della verifica di zero consumatori attivi; inoltre il superproject `VeloxEditing` avanza i pin solo a fine ciclo.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Ritirare il fallback SQLite di identità media (`canonical_identity_adapter.go`, §13.1)

**Prerequisito obbligatorio (verifica zero dipendenze):**
1. Sul DB di produzione `pipelinegen_media` (PG) e sul DB operativo SQLite, verificare che **nessun** asset attivo referenziato da job recenti esista solo in SQLite e manchi in PostgreSQL `media_asset_sources` / `media_assets`.
2. Verificare con `git grep -n NewCanonicalIdentityResolver` tutti i chiamanti in `refactored/` (incluso `cmd/pipelinegen`, `cmd/admin`, test).
3. In `internal/app/wiring/media/canonical_identity_adapter.go:41-55`:
   - **Step immediato (fail-closed su errore PG):** se `mediaDB != nil` e `pgmedia.NewPostgresCanonicalIdentityResolver(mediaDB)` fallisce, **NON** cadere mai su `legacyDB` — restituire errore o `NoopCanonicalIdentityResolver` fail-closed con log `Error`!
   - **Step finale P2-9 (prima del 2026-12-31):** rimuovere il parametro `legacyDB` e l'import `sqlitemediaregistry` da `canonical_identity_adapter.go`, rimuovere il test `LegacyFallback` e aggiungere un check `archcheck` che vieti nuovi import di `sqlitemediaregistry` nel wiring media.
   - **NON eliminare SQLite nel complesso:** il job ledger locale (`jobs`, `job_checkpoints`, `run_observability`) resta legittimamente su SQLite!

### Passo 2 — Ritirare il contratto payload V2 (`contract_version.go`, §14)

**Prerequisito obbligatorio (zero consumatori vivi):**
1. Audit di tutti i consumatori reali **prima** di rimuovere V2:
   - `VeloxFrontend` (controllare `version: 2` nei client API),
   - script operativi in `refactored/ops/jobs/**/*.json` e `refactored/scripts/`,
   - agenti / template CLI (`velox payload render`),
   - metrica/log HTTP `script_generate_envelope_version_total{version="2"|"3"}` per almeno 7 giorni di produzione con `version=2` pari a `0`.
2. Migrare ogni payload/template ancora su `version: 2` verso `version: 3` (rimuovendo i 6 campi duplicati elencati in `canonicalOnlyRetiredFields`).
3. Solo a contatore `version=2 == 0`:
   - in `internal/kernel/script/contract_version.go`: far restituire a `IsSupportedEnvelopeVersion(v)` solo `v == EnvelopeVersionCanonical` (3), con messaggio 400 chiaro `"envelope version 2 is retired; migrate to version 3"`;
   - rimuovere la logica di riconciliazione/lint duplicata V2 nel parser (tenendo il messaggio di errore azionabile per chi invia vecchi payload storici).

### Passo 3 — Audit zero-consumatori per alias config, endpoint legacy, cache variants e `assetreconcile` SQL

Prima di rimuovere qualsiasi endpoint, alias o helper:
1. **Endpoint & alias config:** verificare con `git grep` su `VeloxFrontend`, `refactored/scripts/` e log access HTTP degli ultimi 14 giorni che i consumatori reali siano **0**. Non interrogare repository esclusi dal perimetro. Solo allora rimuovere.
2. **Helper subprocess duplicati:** verificare con `git grep -n "exec.Command" refactored/internal/` dopo il completamento dei ticket 05, 08 e 09, consolidando solo chiamate realmente identiche (senza creare wrapper inutili!).
3. **Checkout puliti e niente deploy detached:** imporre nel wrapper attivo PipelineGen (`scripts/lib/production-lock.sh`) che un build di produzione rifiuti `git_dirty=true` o commit non raggiungibili da `origin/main`; verificare i gap `cliprender-demo-20261210/12,13,14` solo se il relativo codice è nel checkout mantenuto.
4. **Debito SQL di repository rimossi:** escluso. Non ricreare il checkout né migrare il suo baseline SQL in PipelineGen; riaprire come ticket separato solo se il repository torna esplicitamente nel perimetro.

### Passo 4 — Rieseguire baseline `deadcode` e `refactor-metrics` e aggiornare i pin del superproject (Master Checklist #32)

Da eseguire **SOLO dopo** le demolizioni delle Wave 1–4 (mai prima, per non rifattorizzare codice destinato a sparire):

1. **`PipelineGen` (`refactored/`):**
   ```bash
   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
   make verify-deadcode
   make verify-arch
   make verify-tickets
   make verify-rust-binary
   ```
   Aggiornare `scripts/ci/deadcode-baseline.txt` rigorosamente al ribasso (mai al rialzo!) dopo aver eliminato `derivePlacement`, `parseFloatOrZero`, fallback SQLite e codice V2.
2. **`BrainRust` & `RenderingGen` (solo checkout mantenuti e disponibili):**
   ```bash
   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/BrainRust
   python3 tools/dead_code_census.py --check
   python3 tools/structural_budget.py --check

   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen
   make verify
   make complexity-gate
   ```
3. **Aggiornare i pin del superproject `VeloxEditing`:**
   - Verificare che ogni submodule mantenuto e disponibile abbia working tree pulito (`git status --porcelain` vuoto), `HEAD == origin/main` e CI verde. Saltare quelli rimossi dal workspace; non ricrearli per soddisfare la checklist.
   - Nel superproject `/home/pierone/src/go-master/projects/Pyt/VeloxEditing`: aggiornare i puntatori submodule ai commit pubblicati certificati e fare un unico commit `chore(release): advance submodule pins after cross-repo waste audit waves 1-4`.

### Passo 5 — Cosa NON fare

- **NON** eliminare SQLite dal job ledger locale (`jobs`, `job_checkpoints`, `run_observability`).
- **NON** eliminare un endpoint o il supporto V2 senza aver prima verificato 0 consumatori vivi in frontend, script, agenti e log HTTP.
- **NON** fare refactoring puramente estetici per abbassare LOC o spezzare una funzione in 10 wrapper con identiche allocazioni e dipendenze.
- **NON** rimuovere massivamente asset storici dal catalogo/Drive.

---

## 5. Piano di test e comandi di verifica esatti

```bash
# PipelineGen
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 ./internal/app/wiring/media/... ./internal/kernel/script/...
make verify-deadcode
make verify-arch
make verify-tickets

# Verifica allineamento superproject (dopo i push dei figli)
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing
git submodule status
```

---

## 6. Criteri di accettazione

- [ ] `canonical_identity_adapter.go` è fail-closed su PG (zero fallback silenzioso su SQLite) e ritirato da `sqlitemediaregistry` dopo verifica zero asset orfani.
- [ ] Zero consumatori V2 verificati (frontend + script + log 7 giorni) e V2 ritirato da `IsSupportedEnvelopeVersion`.
- [ ] `make verify-deadcode` (baseline <= 211), `make verify-arch`, `make verify-tickets`, `BrainRust` `dead_code_census` e `RenderingGen` `verify` tutti verdi sui checkout mantenuti; nessun gate richiede di ricreare repository rimossi.
- [ ] Tutti i repository figli pushati su `origin/main` con working tree pulito; submodule pin del superproject `VeloxEditing` avanzati e verificati.

---

## 7. Rischi e rollback

- **Rischio:** un vecchio script operativo o replay storico invia ancora un payload `version: 2` dopo il ritiro.  
  **Mitigazione:** prima del ritiro, 7 giorni di metrica `script_generate_envelope_version_total{version="2"} == 0` + messaggio 400 esplicito che indica come migrare a V3.
- **Rischio:** un ambiente di sviluppo senza PostgreSQL dipendeva dal fallback SQLite di `canonical_identity_adapter.go`.  
  **Mitigazione:** con `mediaDB == nil`, restituire `search.NewNoopCanonicalIdentityResolver()` (fail-closed documentato) invece di inventare identità da una copia SQLite non autorevole.
- **Rollback:** ogni rimozione (fallback SQLite, V2, singoli alias/endpoint, aggiornamento pin) va in un commit separato e reversibile singolarmente.

## 8. Sequenza operativa aggiornata

1. Eseguire prima l'audit dei consumatori V2 e del fallback SQLite con query/log read-only; salvare output e periodo osservato. Non disattivare V2 finché la telemetria non mostra sette giorni consecutivi a zero.
2. Fare il resolver fail-closed su PostgreSQL e aggiungere test per DB assente, errore di connessione, errore di costruzione PG e resolver funzionante. Un errore non deve mai ripiegare silenziosamente su SQLite.
3. Solo dopo la soglia zero, ritirare V2 in commit separato, migrare fixture/template/script in-scope e verificare che il client riceva un errore 400 esplicito per V2.
4. Rimuovere alias/helper/endpoint solo dopo prova zero-consumer per ciascun simbolo; aggiornare baseline deadcode strettamente al ribasso e allegare report.
5. Fare il controllo release sui checkout mantenuti; committare e pushare ciascun repository con il suo gate verde. Aggiornare i submodule del superproject soltanto dopo che tutti i figli inclusi hanno release verificata.

**Definition of done aggiornata:** i punti SQLite/V2/deadcode del checkout PipelineGen sono verificati e rilasciati; i pin riguardano solo submodule mantenuti. Non ricreare o modificare checkout esclusi dal workspace.
