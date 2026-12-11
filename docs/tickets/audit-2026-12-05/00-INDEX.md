# Audit tecnico read-only — wave del 2026-12-05

> **ARCHIVIATO 2026-12-10** — wave chiusa: i ticket sono in [`archive/`](archive/). Restano come prova storica e non contano come lavoro aperto.

**Data:** 2026-12-05
**Base:** `main` @ `7ea0cb45e527a9bf1a43ae231b97be7841b4d91a` + albero di lavoro con 63 file modificati e 32 non tracciati (snapshot dell'audit).
**Natura:** audit **read-only**. La wave di audit non ha modificato file di produzione; ha prodotto solo i ticket sotto `docs/tickets/audit-2026-12-05/`. I ticket sono stati **chiusi il 2026-12-05** in una wave successiva: ogni ticket porta in fondo la sezione `## Esito` con il criterio di verifica realmente eseguito.
**Ambito richiesto:** dead code e disallineamento, contratti/validazione, concorrenza e colli di bottiglia, hot path e allocazioni, utility/duplicazioni, gestione errori; più le tre lenti SSOT/governance (duplicazione semantica, allowlist stale, literal di identità, piani di controllo paralleli).

## Metodo (oracoli eseguiti, non grep-only)

| Oracolo | Comando | Esito |
|---|---|---|
| Build repo-wide | `go build ./...` | **exit 1 nel worktree** (ticket 01, file `ops/` non tracciato; un checkout pulito non lo contiene) |
| Vet repo-wide | `go vet ./...` | **exit 1** (stessa causa) |
| Gate architetturale | `go run ./cmd/archcheck --strict` | **exit 1**, `passed=false`, 2 violazioni `error`, 31 warning (= `max_warnings`) |
| Dead code (oracolo del repo) | `deadcode -test=false $(go list ./internal/... ./cmd/...)` filtrato con `git ls-files` | **230** funzioni irraggiungibili, ratchet `MAX=214` |
| Dead-code guard ufficiale | `bash scripts/ci/check-deadcode-baseline.sh` | **non misurabile**: `go list ./...` fallisce |
| Complessità ciclomatica | `go run ./cmd/cyclo-budget -check` | **exit 1**, 5 regressioni |
| Analisi statica mirata | `staticcheck -checks 'U1000,SA4006,SA9003,SA4017,SA4023' ./internal/... ./cmd/...` | 3 finding (2 produzione, 1 test) |
| Duplicazione testuale | `dupl -t 100 internal cmd pkg` | **150 gruppi**, di cui **50 con codice di produzione** |
| Config non consumata | estrazione campi `yaml:` + conteggio riferimenti fuori dal package | 350 campi unici, **81** senza riferimento esterno, 4 verificati a mano come realmente inerti |
| Hot path allocazioni | `go test ./internal/capabilities/scripts/ -bench BenchmarkFinalJobDemolition -benchtime=3x -benchmem` + `pprof -sample_index=alloc_objects` | `PayloadBuild`: 11,96 ms/op, 387.405 B/op, **4.646 allocs/op**; 61% delle allocazioni in `encoding/json` decode |

## Ticket

| # | Pri | Titolo | Area | Stato |
|---|---|---|---|---|
| 01 | **P1** | [Un file Go non tracciato in `ops/` rende `go build ./...` non eseguibile nel worktree e disattiva la guardia dead-code](archive/01-ops-unbuildable-file-breaks-repo-tooling.md) | dead code / governance | CLOSED |
| 02 | **P0** | [`percheck_metadata_key_registry` protegge un whitelist fantasma (`["X"]`) e il registry non ha funzioni](archive/02-metadata-key-registry-ghost-whitelist.md) | SSOT / governance | CLOSED |
| 03 | **P1** | [Ratchet dead-code regredito: 230 > 214 (guardia non misurabile nel worktree)](archive/03-deadcode-ratchet-regression.md) | dead code | CLOSED |
| 04 | **P1** | [Budget ciclomatico rosso: 5 regressioni](archive/04-cyclo-budget-red.md) | complessità | CLOSED |
| 05 | **P1** | [Gate archcheck rosso su due budget di package](archive/05-archcheck-package-budgets-red.md) | governance | CLOSED |
| 06 | **P1** | [`jobs.new_jobs_paused` accettato e mai letto: la pausa operativa è un no-op](archive/06-new-jobs-paused-no-consumer.md) | contratti | CLOSED |
| 07 | **P1** | [`features.drive_enabled` (default `false`) non ha consumer](archive/07-drive-enabled-flag-dead.md) | contratti | CLOSED |
| 08 | **P1** | [`security.webhook_secret` validato al boot ma nessun receiver lo legge](archive/08-webhook-secret-never-read.md) | contratti / sicurezza | CLOSED |
| 09 | **P1** | [Estrazione Drive file ID duplicata con regex bare in path distruttivi](archive/09-drive-file-id-semantic-drift.md) | utility / duplicazione semantica | CLOSED |
| 10 | **P1** | [Nove implementazioni locali di hash file/SHA-256 fuori da `kernel/digest`](archive/10-file-hash-duplication.md) | utility / SSOT | CLOSED |
| 11 | **P2** | [Il sidecar di staging confronta `SizeBytes` del payload con la lunghezza del JSON](archive/11-stager-meta-size-check-wrong.md) | error handling / dead logic | CLOSED |
| 12 | **P2** | [`legacyTaxonomy` accetta `filename` e lo scarta (`_ = filename`)](archive/12-legacy-taxonomy-dead-parameter.md) | dead code | CLOSED |
| 13 | **P2** | [Nomi dei provider immagini come literal fuori dalla tassonomia canonica](archive/13-image-provider-literals.md) | literal di identità | CLOSED |
| 14 | **P2** | [Digest overlay: round-trip JSON generico per item, misurato sul payload build](archive/14-overlay-digest-json-roundtrip.md) | hot path / allocazioni | CLOSED |
| 15 | **P2** | [`delivery_replay_window_seconds` validato ma non applicato](archive/15-delivery-replay-window-unenforced.md) | contratti | CLOSED |
| 16 | **P3** | [Residui puntuali di codice morto (`containsMetaCommentary`, sort scartato)](archive/16-micro-dead-code-residue.md) | dead code | CLOSED |

## Stato: chiuso

Tutti i 16 ticket sono chiusi. La tabella "Metodo" qui sopra resta lo **snapshot pre-fix** (è la fotografia che ha motivato i ticket, non lo stato attuale); gli oracoli rieseguiti dopo le correzioni sono nella sezione D.

## A. Top 10 fixes by leverage (payoff/rischio)

| # | Fix | Payoff | Rischio |
|---|---|---|---|
| 1 | Ticket 01: togliere/marcare il file `ops/**` non compilabile | ripristina `go build/vet ./...` nel worktree e rende di nuovo misurabile **ogni** gate repo-wide (dead-code incluso) | Basso |
| 2 | Ticket 02: rendere il registry metadata eseguibile (funzioni + parser che ignora i commenti) | chiude un falso senso di sicurezza su un gate `error`-severity | Medio |
| 3 | Ticket 09: un solo parser Drive ID nei path di delete | evita cancellazioni sull'ID sbagliato; rimuove 3 copie | Medio |
| 4 | Ticket 06: cablare o rimuovere `new_jobs_paused` | una leva operativa documentata torna reale (o sparisce) | Basso |
| 5 | Ticket 10: delegare gli hash a `kernel/digest` | una sola autorità memoizzata, semantica errori uniforme | Basso |
| 6 | Ticket 07: decidere il gate Drive e correggere il default | elimina un flag che promette un default `false` non vero | Alto (cambia comportamento) |
| 7 | Ticket 03: sweep dead-code fino a ≤214 e sblocco della guardia | riporta il ratchet a verde con numeri riproducibili | Medio |
| 8 | Ticket 05: rientrare nei due budget package | `archcheck --strict` torna verde, `verify-main` non si ferma lì | Basso |
| 9 | Ticket 04: rientrare nelle 5 funzioni over-budget | ratchet complessità verde, meno branch nei path LLM | Basso |
| 10 | Ticket 13: sostituire i literal provider con le costanti | rename sicuro e change amplification misurata | Basso |

## B. Canonical ownership map (raccomandata)

| Fatto | Owner canonico | Duplicati live oggi |
|---|---|---|
| Eventi outbox e schema version | `internal/kernel/event` | nessuno (gate `percheck_identity_ssot` verde) |
| Model ID / revision / dimensioni | `internal/kernel/models` | nessuno (gate `percheck_embedding_constants_ssot` verde) |
| Tassonomia provider immagine | `internal/kernel/asset/provider_taxonomy.go` | literal in ≥9 file (ticket 13) |
| Alias/canonicalizzazione source | `internal/kernel/asset/detail/source_catalog.go` | switch legacy in `sqlite/mediaregistry` (accettabile solo per backfill) |
| Hash file e verifica content-address | `internal/kernel/digest` | 9 reimplementazioni (ticket 10) |
| Parsing URL/ID Google Drive | `pkg/urlutil` (riesportato da `kernel/driveurl`) | 3 regex bare + 2 estrattori ad-hoc (ticket 09) |
| Chiavi `Asset.Metadata` namespaced | `internal/kernel/asset/detail/metadata_registry.go` | registry non eseguibile + whitelist `["X"]` (ticket 02) |
| Feature flag runtime | `internal/platform/config` + closure nel composition root | `DriveEnabled` senza consumer (ticket 07) |
| Pausa nuovi job | `internal/capabilities/jobs` (enqueue) | knob orfano (ticket 06) |
| Media lifecycle / write | PostgreSQL `pgmedia` | nessuna violazione rilevata in questa passata |
| Job operativi | SQLite jobs plane | nessuna violazione rilevata in questa passata |

## C. Dead code demolition list (evidenza forte: `deadcode -test=false`)

Nessuno di questi ha un caller di produzione secondo l'oracolo usato dal repo; verificare il singolo simbolo prima della rimozione (alcuni sono API usate solo dai test, che l'oracolo per costruzione non conta).

| Simbolo | File:linea |
|---|---|
| `archcheck/gate.Walk` | `cmd/archcheck/gate/gate.go:76` |
| `digest.ValidateSHA256` | `internal/kernel/digest/validate.go:52` |
| `models.Model.Identity` | `internal/kernel/models/registry.go:188` |
| `overlays.MapPresets` | `internal/capabilities/overlays/map_presets.go:48` |
| `entitytype.Families` / `AliasSpellings` | `internal/kernel/entitytype/entitytype.go:303,310` |
| `entitycatalog.LoadVerifiedAssetRegistry` | `internal/capabilities/images/entitycatalog/verified_asset_registry.go:65` |
| `cliprender.ParseRenderPhase` | `internal/capabilities/cliprender/continuation.go:114` |
| `jobs.PreparationUnitFingerprint` | `internal/capabilities/jobs/extracted_compat.go:100` |
| `entitycatalog.TransitionCandidateStatus` | `internal/capabilities/images/entitycatalog/state_policy.go:96` |
| `containsMetaCommentary` | `internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go:81` |

Distribuzione dei 230: `scripts` 56, `platform/sqlite` 20, `platform/postgres` 11, `voiceover` 11, `images` 11, `platform/httpserver` 10, `kernel/script` 9, `assets` 9, `kernel/observability` 7.

## D. Governance simplification

1. **Un solo punto di ingresso per il tooling repo-wide.** Nel worktree condiviso `go list ./...` è rotto da un file **non tracciato** in `ops/` (ticket 01), quindi *tutti* i gate che iterano `./...` (dead-code, vet, alcuni script) possono solo fallire o auto-disattivarsi; in un checkout pulito lo stesso punto è esposto a qualunque `git add -A`. Spostare i programmi una-tantum sotto `cmd/` o dietro build tag, e aggiungere un check che fallisca se `go list ./...` non risolve l'intero modulo.
2. **I gate non devono parsare la propria sorgente con regex.** `percheck_metadata_key_registry` legge `metadata_registry.go` riga per riga e il risultato dipende da un esempio in un commento (ticket 02). La conoscenza va esportata come funzione Go e consumata dallo scanner, oppure generata in un artefatto macchina-leggibile.
3. **Fondere i tre ratchet di dimensione.** `max_files_per_package`, `package_line_budget_growth` e `cmd_main_max_lines` producono oggi tre rossi distinti (ticket 05) sullo stesso tema "package troppo grande". Un unico scanner data-driven con una sola allowlist evita tre verità sullo stesso budget.
4. **Un solo oracolo per il dead code.** `deadcode` (esterno) + `MAX` hardcoded nello script + baseline citata nei ticket sono tre copie dello stesso numero. Il conteggio dovrebbe essere prodotto da un comando unico e consumato sia dallo script sia dalla documentazione.
5. **Rimuovere le duplicazioni nel `policy.yaml`.** `kernel_subzones` (`architecture/policy.yaml:110`) elenca 25 voci di cui 23 uniche: `outbox` e `driveurl` compaiono due volte. Una lista canonica mantenuta a mano che non viene deduplicata è una seconda verità sulla stessa regola.

## Limiti dell'audit

- Nessuna esecuzione live: niente job LLM/TTS/render, niente Drive, niente PostgreSQL remoto. Le conclusioni di performance sono misure locali su benchmark esistenti.
- L'albero è sporco (63 file modificati + 32 non tracciati): i ticket 03/04/05 fotografano HEAD+worktree. Alcune regressioni di complessità sono introdotte da file in corso di modifica (`scene_text_generator.go`, `gencore`), quindi vanno ri-verificate dopo il commit di quel lavoro.
- `golangci-lint` non è stato eseguito per intero: `staticcheck` mirato ha coperto solo le classi U1000/SA4004/SA4006/SA9003/SA4017/SA4023. Il resto delle classi non è certificato.
- Il conteggio "81 campi config senza riferimento esterno" (su 350) è un segnale, non una prova: solo i 4 casi citati in 06/07/08/15 sono stati tracciati fino all'assenza di consumer.

## D. Esito della chiusura (2026-12-05)

Ogni correzione vive nel ticket che la descrive (`## Esito`); qui solo gli oracoli finali, rieseguiti sul worktree chiuso.

| Oracolo | Comando | Esito |
|---|---|---|
| Build | `go build ./...` | exit 0 |
| Vet | `go vet ./...` | exit 0 |
| Gate architetturale | `go run ./cmd/archcheck --strict` | exit 0 — `passed=true`, 0 violazioni, 30 warning |
| Hotspot registry | `python3 scripts/regen_hotspots.py --check` | exit 0 — "OK: hotspots fresh" |
| Ratchet complessità | `go run ./cmd/cyclo-budget -check` | exit 0 — 26 funzioni sopra 40, 26 entry di baseline |
| Ratchet dead code | `bash scripts/ci/check-deadcode-baseline.sh` | exit 0 — 211 = `MAX` (base 212; il 204 era un artefatto di misura, vedi ticket 03) |
| Analisi statica | `staticcheck -checks 'U1000,SA4006,SA9003,SA4017,SA4023' ./internal/... ./cmd/...` | 0 finding |
| Gate agent | `make verify-agent` | verde |

**Limiti dichiarati.** Nessun `make verify-main` né push sono stati eseguiti in questa wave (vincolo AGENTS.md: il gate completo si esegue una sola volta prima del push), e nessun commit è stato creato. `make verify-pipeline-e2e-live` e le altre superfici live non sono state toccate: i ticket chiusi non cambiano contratti osservabili all'esterno.
