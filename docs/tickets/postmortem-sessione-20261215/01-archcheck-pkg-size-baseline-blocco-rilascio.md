# Ticket 01 — Gate `cmd/archcheck` rosso su `origin/main` per 4 budget `pkg_size` (blocco di rilascio)

**Stato:** RISOLTO (commit `40ec7fa27`, `56cfeb552`): decomposizione di `internal/app/wiring` (9.469 LOC), `internal/capabilities/scripts` (18.458 LOC), `internal/capabilities/scripts/vidrush` (11.514 LOC), `internal/platform/postgres/media` (12.773 LOC), fix digest SSOT in `episode_identity.go`; `make verify-main` esce `EXIT=0`; push eseguito su `origin/main` (`bbddc7162..fbea8d739`) da checkout pulito con hook `scripts/hooks/pre-push` attivo (verify-main, architecture e gitleaks 0 leaks). Resta solo la verifica CI lato GitHub.
**Priorità:** P0 (blocco immediato di rilascio)
**Area:** Architettura / Governance CI (`cmd/archcheck`, `architecture/package_hotspots.json`, `scripts/hooks/pre-push`)

---

## 1. Sintomo osservato ed evidenze

Alla fine della sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 82347–85311), tutte le suite di test unitari, `go vet ./...`, `go build ./...`, Gitleaks e `check-tickets.sh` passano sul commit `0067bc223` (`codex/garlasco-canary-release2`), ma `make verify-main` fallisce in `verify-architecture` (`cmd/archcheck`) con **4 errori `pkg_size`** riprodotti in modo identico anche su un worktree pulito di `origin/main` (`f3245859f`):

| Package | Owner in `architecture/package_hotspots.json` | Budget `max_loc` | LOC misurati (prod) | Eccedenza |
| --- | --- | ---: | ---: | ---: |
| `internal/app/wiring` | `composition root (wiring)` | 10.204 | 10.210 | +6 LOC |
| `internal/capabilities/scripts` | `scripts capability (root facade)` | 19.487 | 19.819 | +332 LOC |
| `internal/capabilities/scripts/vidrush` | `scripts capability (vidrush)` | 12.465 | 12.516 | +51 LOC |
| `internal/platform/postgres/media` | `postgres media SSOT` | 14.070 | 14.079 | +9 LOC |

Oltre ai 4 `pkg_size`, `cmd/archcheck` segnala:
- `warning_budget`: superato di 250 unità;
- 15+ file oltre la soglia di prevenzione `max_lines_per_file_strict` (800 LOC, verso il cap duro di 1.000 LOC), tra cui `internal/capabilities/scripts/builder.go` (955 LOC), `internal/capabilities/scripts/public_aliases.go` (837 LOC), `internal/platform/postgres/media/media_searcher.go` (865 LOC), `operator_inventory_queries.go` (815 LOC), `media_repository.go` (814 LOC).

**Effetto a cascata:**
1. `scripts/hooks/pre-push` esegue `make verify-main` e vieta `--no-verify`.
2. `scripts/build-release.sh` fallisce se `HEAD != origin/main`.
3. `scripts/deploy/deploy-release.sh` richiede una release costruita da commit pubblicato su `origin/main`.
Risultato: **l'intero canale di rilascio di PipelineGen è paralizzato** anche per fix P0 già verificati.

---

## 2. Causa radice

1. **Saturazione cronica dei 4 monoliti:** negli ultimi cicli di sviluppo, ogni bugfix ha continuato ad aggiungere righe nei package root (`scripts`, `wiring`, `vidrush`, `postgres/media`) invece di spostare responsabilità nei sottopackage owner già dichiarati in `architecture/package_hotspots.json`.
2. **Baseline di `origin/main` degradata senza blocco a monte:** alcuni commit precedenti sono entrati su `origin/main` lasciando il gate `pkg_size` rosso (es. bypass locale o drift fra `verify-agent` che non esegue il gate completo e `verify-main` che lo esegue). Da quel momento, chiunque rispetti le regole del repo si ritrova bloccato da un debito preesistente.
3. **File facade sovraccarichi:** `internal/capabilities/scripts/public_aliases.go` (837 LOC) e `builder.go` (955 LOC) continuano a fare sia da facade sia da logica di business.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Alzare i `max_loc` in `architecture/package_hotspots.json`, abbassare la severità di `pkg_size` o usare `git push --no-verify` sarebbe un palliativo vietato dalla governance del repo e riprodurrebbe lo stesso blocco alla modifica successiva. Servono due interventi strutturali:
1. **Decomposizione reale dei 4 package** con margine di sicurezza (almeno 400–800 LOC sotto il budget per package, non 5 righe sotto), così i prossimi fix non risaturano il cap.
2. **Allineamento dei gate (`verify-agent` / CI branch protection)** affinché nessun commit possa atterrare su `origin/main` con `cmd/archcheck` rosso.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Fotografia deterministica della baseline
1. Su un worktree pulito di `origin/main`, lanciare:
   ```bash
   go run ./cmd/archcheck > /tmp/archcheck-baseline.json
   jq '.findings[] | select(.code=="pkg_size" or .severity=="error")' /tmp/archcheck-baseline.json
   ```
2. Verificare per ciascuno dei 4 package la lista ordinata dei file di produzione (esclusi `*_test.go`) con:
   ```bash
   find <pkg> -maxdepth 1 -name '*.go' ! -name '*_test.go' -exec wc -l {} + | sort -rn
   ```

### Fase B — Estrazione 1: `internal/app/wiring` (target: scendere da 10.210 a ≤ 9.400 LOC, margine ~800 LOC)
File candidati principali già pronti per i moduli verticali dichiarati in `target_packages` (`internal/app/modules/*`):
1. Spostare la logica di costruzione di `assets_register_sourcing.go` (510 LOC) dentro `internal/app/modules/assets` (o `internal/app/modules/clips` per la parte sourcing), lasciando in `wiring` solo il call-site di 15–25 righe che passa le dipendenze del `ComposeRoot`.
2. Spostare i builder/handler di `registry_adminconsole_api.go` (507 LOC) dentro `internal/app/modules/registry` (es. `adminconsole_api.go`), mantenendo in `wiring` la sola registrazione del router.
3. Spostare l'assemblaggio di `wire_stock_pipeline.go` (481 LOC) dentro `internal/app/modules/stock` (es. `pipeline_wiring.go`), in modo che sia **anche riusabile direttamente da `cmd/admin`** (risolvendo alla radice il disallineamento del Ticket 05!).
4. Aggiornare gli import nei chiamanti ed eseguire `go test ./internal/app/wiring/... ./internal/app/modules/...`.

### Fase C — Estrazione 2: `internal/capabilities/scripts` (target: scendere da 19.819 a ≤ 18.200 LOC, margine ~1.200 LOC)
File principali nel root che oggi mescolano orchestrazione e logica di fase:
1. **`builder.go` (955 LOC, oltre anche `max_lines_per_file_strict`):** estrarre la validazione/costruzione di segmenti, identità episodio e opzioni di invalidazione in `internal/capabilities/scripts/generation` (che già contiene `plan_builder.go`), lasciando in `scripts/builder.go` il solo orchestratore compatto (~350–450 LOC).
2. **`runner_phase_audio.go` (746 LOC):** spostare il calcolo fingerprint/manifest e la compilazione audio pura in `internal/capabilities/scripts/audio` (owner già dichiarato nei `target_packages`), lasciando nel root solo la transizione di fase del `Runner` (~200 LOC).
3. **`runner_stage_heartbeat.go` (627 LOC) e `incremental_coordinator.go` (692 LOC):** spostare il motore di heartbeat/coordinazione in `internal/capabilities/scripts/runner` (owner già dichiarato nei `target_packages`), passando porte strette (`ports/exec` e `ports/repository`).
4. **Ridurre `public_aliases.go` (837 LOC):** rimuovere gli alias di transizione che non hanno più chiamanti esterni (verificare con `rg` su tutto il repo) e mantenere solo la superficie realmente importata fuori da `scripts`.
5. Verificare zero cicli d'import (`go test ./internal/capabilities/scripts/...`).

### Fase D — Estrazione 3: `internal/capabilities/scripts/vidrush` (target: scendere da 12.516 a ≤ 11.700 LOC, margine ~750 LOC)
1. Creare due sottopackage con responsabilità chiare (nessun package generico `helpers`/`utils`):
   - `internal/capabilities/scripts/vidrush/entityimages`: spostare `entity_image_filter.go` (615 LOC), `entity_image_resolver.go` (532 LOC) e `media_resolver_entity_binding.go` (625 LOC) con i relativi test.
   - `internal/capabilities/scripts/vidrush/fanout`: spostare `vidrush_fanout_plan.go` (572 LOC) e la pianificazione fan-out pura.
2. Esporre in `vidrush` solo le interfacce/porte richieste dal `processor_vidrush_materialize_run.go`.
3. Aggiornare eventuali manifest di ownership in `architecture/` e lanciare `go test ./internal/capabilities/scripts/vidrush/...`.

### Fase E — Estrazione 4: `internal/platform/postgres/media` (target: scendere da 14.079 a ≤ 13.000 LOC, margine ~1.000 LOC)
1. Separare i tre domini che oggi convivono nello stesso package PostgreSQL:
   - `internal/platform/postgres/media/search`: spostare `media_searcher.go` (865 LOC, oggi oltre `max_lines_per_file_strict`) e `operator_inventory_queries.go` (815 LOC) — solo letture/ricerche read-only, zero scritture su `media_assets` (rispettando `percheck_media_assets_writer_canonical`).
   - `internal/platform/postgres/media/outbox`: spostare `outbox.go` (691 LOC) e `outbox_worker.go` (721 LOC) mantenendo la dipendenza unidirezionale verso il committer canonico.
2. Lasciare nel root `internal/platform/postgres/media` esclusivamente il **writer canonico SSOT** (`committer.go`, `media_committer.go`, `clip_writer.go`, `asset_store.go`, `media_repository.go`) senza introdurre alcun secondo writer.
3. Verificare esplicitamente che `percheck_media_assets_writer_canonical` resti a zero violazioni.

### Fase F — Chiusura `warning_budget` e verifica del gate
1. Dopo ogni singola estrazione (B, C, D, E), eseguire:
   ```bash
   go run ./cmd/archcheck | jq '{passed, error_counts: ([.findings[] | select(.severity=="error") | .code] | group_by(.) | map({key:.[0], count:length}))}'
   ```
2. Controllare che nessun nuovo file superi 800 LOC (riducendo automaticamente anche `max_lines_per_file_strict` e `warning_budget`).
3. Eseguire `go test ./cmd/archcheck/...` e `make verify-main` su worktree pulito.
4. **Prevenzione strutturale in CI:** verificare in `.github/workflows/ci.yml` che `make verify-main` sia un status check obbligatorio per `main`, impedendo futuri push diretti che rompono la baseline.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] `internal/app/wiring` < 10.204 LOC (target ≤ 9.500 LOC). — 9.469 LOC
- [x] `internal/capabilities/scripts` < 19.487 LOC (target ≤ 18.500 LOC). — 18.458 LOC
- [x] `internal/capabilities/scripts/vidrush` < 12.465 LOC (target ≤ 11.800 LOC). — 11.514 LOC
- [x] `internal/platform/postgres/media` < 14.070 LOC (target ≤ 13.200 LOC). — 12.773 LOC
- [x] Zero modifiche ai limiti `max_loc` in `architecture/package_hotspots.json` (solo eventuali aggiunte ai `target_packages` o riduzione dei budget a lavoro finito).
- [x] `go test ./cmd/archcheck/...` verde.
- [x] `make verify-main` esce con `EXIT=0` su checkout pulito di `main`. — verificato in locale (con modifiche T02 non committate di un altro agente); il push resta da fare.
- [x] Push su `origin/main` eseguito con `scripts/hooks/pre-push` attivo (senza `--no-verify`). — `bbddc7162..fbea8d739 main -> main` da clone pulito dello stesso commit; hook canonico eseguito con `make verify-main`, `verify-architecture`, `gitleaks` 0 leaks
