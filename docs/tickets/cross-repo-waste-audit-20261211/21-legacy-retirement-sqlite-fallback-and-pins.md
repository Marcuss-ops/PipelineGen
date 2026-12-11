# 21 — Ritiro codice legacy (V2, fallback SQLite identità, alias/endpoint morti), baseline deadcode/`refactor-metrics` e pin superproject

**Data:** 2026-12-11  
**Priorità:** **P2** (igiene strutturale da eseguire **dopo** le Wave 1–4, basata su telemetria e tool reali, mai refactoring estetico per LOC)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #31 e #32 + audit §13.1, §14)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb` (`scripts/ci/deadcode-baseline.txt` = 211 simboli)
- `VeloxEditiingg`: `HEAD=0f9c77c9c1` (`scripts/metrics/refactor_metrics.py`, `scripts/ci/sql-baseline.txt`)
- `VeloxEditing` (superproject): `HEAD=247da6d780` (9 file dirty)  
**File esatti:**
- `refactored/internal/kernel/script/contract_version.go` (righe 23–90)
- `refactored/internal/app/wiring/media/canonical_identity_adapter.go` (righe 41–55)
- `refactored/scripts/ci/deadcode-baseline.txt`
- `VeloxEditiingg/Makefile` (`refactor-metrics`), `scripts/metrics/refactor_metrics.py`, `scripts/ci/ratchet-sql.sh`
- `/home/pierone/src/go-master/projects/Pyt/VeloxEditing/.gitmodules` & submodule pointers  
**Cross-reference:** [`waste-audit-2026-12-09/08-legacy-v2-contract-retirement.md`](../waste-audit-2026-12-09/08-legacy-v2-contract-retirement.md), [`waste-audit-2026-12-09/09-sqlite-media-resolver-retirement.md`](../waste-audit-2026-12-09/09-sqlite-media-resolver-retirement.md), [`waste-audit-2026-12-09/16-deadcode-deriva-226-vs-211.md`](../waste-audit-2026-12-09/16-deadcode-deriva-226-vs-211.md), [`consolidation-20261211/06-ratchet-sql-assetreconcile.md`](../consolidation-20261211/06-ratchet-sql-assetreconcile.md)  
**Stato:** `APERTO`

---

## 1. Sintomo & spreco misurato

Diverse aree mantengono ancora **due strade operative parallele** che aumentano il costo di manutenzione e il rischio di regressioni ad ogni modifica:

1. **Fallback SQLite residuo di identità media (§13.1 — deadline `2026-12-31` P2-9):** il resolver SQLite di `clip.render` è già stato ritirato (fail-closed), ma `internal/app/wiring/media/canonical_identity_adapter.go:41-55` mantiene ancora il fallback verso `sqlitemediaregistry.NewCanonicalIdentityResolver(legacyDB)` quando `mediaDB == nil` o `NewPostgresCanonicalIdentityResolver` fallisce → rischio silenzioso di due autorità (PostgreSQL vs SQLite) per la stessa identità media!
2. **Contratto payload V2 accanto a V3 (§14):** `internal/kernel/script/contract_version.go:30-32` (`IsSupportedEnvelopeVersion`) accetta ancora `EnvelopeVersionLegacy = 2` e i 6 campi duplicati (`canonicalOnlyRetiredFields`, righe 37–70).
3. **Residuo operativo e igiene cross-repo:**
   - Alias di configurazione obsoleti, helper subprocess duplicati, vecchie varianti cache (es. `PlacementTag` dopo [ticket 05](05-placement-tag-remux-and-worker-on-regression.md)), deploy da checkout detached/worktree sporchi (22 file dirty in `refactored`, 21 in `RenderingGen`, 2 in `VeloxEditiingg`, 2 in `BrainRust`, 9 in `VeloxEditing`).
   - Baseline `deadcode` (`refactored/scripts/ci/deadcode-baseline.txt`, 211 righe) e `refactor-metrics` (`VeloxEditiingg`) da rigenerare **solo dopo** le demolizioni delle Wave 1–4.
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
- **`VeloxEditiingg/scripts/ci/sql-baseline.txt`:** contiene le 12 violazioni baselinate di `assetreconcile` (`0f9c77c9c1`).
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
1. **Endpoint & alias config:** verificare con `git grep` su `VeloxFrontend`, `refactored/scripts/`, `InstaeditLogin`, `VeloxEditiingg` e log access HTTP degli ultimi 14 giorni che i consumatori reali siano **0**. Solo allora rimuovere.
2. **Helper subprocess duplicati:** verificare con `git grep -n "exec.Command" refactored/internal/` dopo il completamento dei ticket 05, 08 e 09, consolidando solo chiamate realmente identiche (senza creare wrapper inutili!).
3. **Checkout puliti e niente deploy detached:** imporre nei wrapper di deploy (`scripts/lib/production-lock.sh` + `VeloxEditiingg/scripts/ci/verify.sh`) che un build di produzione rifiuta `git_dirty=true` o commit non raggiungibili da `origin/main` (chiudendo anche i gap `cliprender-demo-20261210/12,13,14`).
4. **Chiudere debito SQL `assetreconcile` in `VeloxEditiingg` (`consolidation-20261211/06`):** spostare le 12 query inline nello store canonico e azzerare le 12 righe in `VeloxEditiingg/scripts/ci/sql-baseline.txt`.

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
2. **`VeloxEditiingg`:**
   ```bash
   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg
   make refactor-metrics BASE_REF=origin/main
   scripts/ci/ratchet-sql.sh
   make verify BASE_REF=origin/main
   ```
3. **`BrainRust` & `RenderingGen`:**
   ```bash
   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/BrainRust
   python3 tools/dead_code_census.py --check
   python3 tools/structural_budget.py --check

   cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/RenderingGen
   make verify
   make complexity-gate
   ```
4. **Aggiornare i submodule pin del superproject `VeloxEditing` (`247da6d780`):**
   - Verificare che **tutti** i 10 repository figli abbiano working tree pulito (`git status --porcelain` vuoto) e `HEAD == origin/main` con CI verde.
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

# VeloxEditiingg
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/VeloxEditiingg
python3 -m unittest scripts/metrics/test_refactor_metrics.py
make refactor-metrics BASE_REF=origin/main
scripts/ci/ratchet-sql.sh
make verify-fast BASE_REF=origin/main

# Verifica allineamento superproject (dopo i push dei figli)
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing
git submodule status
```

---

## 6. Criteri di accettazione

- [ ] `canonical_identity_adapter.go` è fail-closed su PG (zero fallback silenzioso su SQLite) e ritirato da `sqlitemediaregistry` dopo verifica zero asset orfani.
- [ ] Zero consumatori V2 verificati (frontend + script + log 7 giorni) e V2 ritirato da `IsSupportedEnvelopeVersion`.
- [ ] `make verify-deadcode` (baseline <= 211), `make verify-arch`, `make verify-tickets`, `VeloxEditiingg` `refactor-metrics` + `ratchet-sql`, `BrainRust` `dead_code_census` e `RenderingGen` `verify` tutti verdi.
- [ ] Tutti i repository figli pushati su `origin/main` con working tree pulito; submodule pin del superproject `VeloxEditing` avanzati e verificati.

---

## 7. Rischi e rollback

- **Rischio:** un vecchio script operativo o replay storico invia ancora un payload `version: 2` dopo il ritiro.  
  **Mitigazione:** prima del ritiro, 7 giorni di metrica `script_generate_envelope_version_total{version="2"} == 0` + messaggio 400 esplicito che indica come migrare a V3.
- **Rischio:** un ambiente di sviluppo senza PostgreSQL dipendeva dal fallback SQLite di `canonical_identity_adapter.go`.  
  **Mitigazione:** con `mediaDB == nil`, restituire `search.NewNoopCanonicalIdentityResolver()` (fail-closed documentato) invece di inventare identità da una copia SQLite non autorevole.
- **Rollback:** ogni rimozione (fallback SQLite, V2, singoli alias/endpoint, aggiornamento pin) va in un commit separato e reversibile singolarmente.
