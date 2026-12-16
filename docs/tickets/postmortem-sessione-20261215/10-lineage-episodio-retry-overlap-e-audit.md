# Ticket 10 — Identità episodio (`episode_id`), overlap invertito, revisioni editoriali e audit di `allow_script_overlap`

**Stato:** CODICE COMPLETATO E PUSHATO su `main` — query overlap, migration `312_scripts_episode_id.sql` / `313_scripts_episode_revision.sql`, propagazione `episode_id`/`episode_revision` a job/run/script/idempotenza, riconciliazione legacy e audit `allow_script_overlap` implementati e testati; **restano applicazione DB live e retry reale del canarino**.
**Priorità:** P1 (blocca retry tecnici legittimi e rende non auditabili gli override)
**Area:** Script Lineage / SQLite Persistence / Preflight Overlap (`internal/capabilities/script`, `internal/kernel/script`, `internal/platform/sqlite/scripts`, `migrations/sqlite`)

---

## 1. Sintomo osservato ed evidenze

Dalla sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 17877, 18308, e ticket `garlasco-risoluzione-20261215` 07/13/14):
1. **Query overlap invertita (riga 17877):** il controllo `recent_narratives` scartava i copioni degli *altri* progetti e confrontava con quelli dello *stesso* progetto — esattamente al contrario di quanto dovrebbe fare per rilevare duplicazioni tra episodi distinti! Di conseguenza, rilanciare un retry tecnico dello stesso episodio con testo invariato veniva bloccato dall'overlap check, spingendo gli agenti a riscrivere inutilmente il copione o a passare `allow_script_overlap: true`.
2. **Identità incompleta (`episode_id` confinato allo script ledger):** `episode_id` era presente solo nella tabella `scripts`, ma non era propagato in modo uniforme a `jobs`, `script_runs`, chiavi di idempotenza e distinzione tra:
   - **retry tecnico** (stesso `episode_id`, stessa `editorial_revision`, stesso testo — deve riusare/riprovare senza essere trattato come duplicato);
   - **revisione editoriale** (stesso `episode_id`, nuova `editorial_revision` — modifica deliberata del testo/struttura);
   - **episodio distinto** (diverso `episode_id` — deve essere sottoposto al gate anti-overlap).
3. **Override non auditabile:** `allow_script_overlap: true` era un semplice booleano privo di `operator`, `reason` e `reference`, permettendo a qualsiasi script/agente di silenziare il gate senza lasciare traccia verificabile.
4. **Righe legacy prive di `episode_id`:** i record storici nel DB SQLite senza lineage restavano ambigui nei confronti successivi.

---

## 2. Causa radice

Mancava un **modello di dominio di prima classe per il lineage dell'episodio** condiviso fra ingresso API, tabella `jobs`, tabella `script_runs`, tabella `scripts` e gate `preflight_script_overlap.go`. Ogni strato usava euristiche diverse (`project`, `correlation_id`, `idempotency_key`, `video_name`) che non erano isomorfe.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Finché l'identità dell'episodio non è propagata in modo canonico attraverso tutto lo stack (contratto API → preflight → jobs → runs → scripts ledger) con distinzione esplicita tra retry tecnico e revisione editoriale, il sistema continuerà a confondere un retry legittimo con un plagio/duplicato.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Contratto `EpisodeIdentity` nel kernel (`internal/kernel/script/episode_identity.go`)
1. Consolidare nel kernel la struct canonica:
   - `EpisodeID string` (stabile lungo tutti i retry e le revisioni dello stesso episodio, es. `garlasco-ep01-metodo-garofano-ris`);
   - `EditorialRevision int` (o `string` versionata, es. `rev1`, `rev2`, incrementata solo quando cambiano testo/scaletta);
   - `OverlapAuthorization *OverlapAuthorization` (quando `allow_script_overlap` è richiesto: obbligare `Reason`, `Operator`, `Reference`; rifiutare in `payloadcheck` un override vuoto o privo di motivazione).
2. Integrare e committare le migration SQLite `312_scripts_episode_id.sql` e `313_scripts_episode_revision.sql` (oggi presenti come untracked in `refactored/migrations/sqlite/`!) insieme ai relativi indici.

### Fase B — Propagazione end-to-end a `jobs`, `script_runs`, `scripts` e idempotenza
1. **Repository SQLite (`internal/platform/sqlite/scripts/run_repository.go`, `scripts.go`, `recent_narratives.go`):**
   - Persistere `episode_id` e `editorial_revision` sia su `script_runs` sia su `scripts` (e esporli nei metadata del job in `jobs.db.sqlite`).
   - In `recent_narratives.go`:
     - escludere dal controllo overlap tutti i record con lo **stesso `episode_id`** (retry tecnici e revisioni del medesimo episodio non si auto-bloccano);
     - confrontare **tutti i record con `episode_id` diverso** (anche tra progetti della stessa serie) per impedire episodi duplicati!
2. **Idempotenza coerente (`internal/capabilities/scripts/run_starter.go` e `builder.go`):**
   - Se arriva un retry tecnico per lo stesso `(episode_id, editorial_revision)` con payload invariato dopo un fallimento tecnico, permettere la ripresa/retry senza forzare `allow_script_overlap` né riscrivere il testo.
   - Se il testo cambia sullo stesso `episode_id`, richiedere l'incremento esplicito di `editorial_revision` (evitando sovrascritture silenziose).

### Fase C — Riconciliazione deterministica dei record legacy (`episode_reconcile.go` + `velox episodes`)
1. Portare su `main` `internal/platform/sqlite/scripts/episode_reconcile.go` e il comando `cmd/velox/episodes.go` (`velox episodes reconcile --dry-run` / `--apply`):
   - analizza le righe legacy in `scripts` con `episode_id = ''`;
   - assegna un `episode_id` deterministico dai metadata (`video_name` / `correlation_id` / `project`) in modalità idempotente, così il gate overlap non ha più buchi sulle righe storiche.

### Fase D — Audit fail-closed di `allow_script_overlap`
1. In `internal/capabilities/scripts/payloadcheck/payloadcheck.go` e `internal/capabilities/script/preflight_script_overlap.go`:
   - rifiutare `allow_script_overlap: true` privo di `overlap_authorization: {operator, reason, reference}`;
   - loggare e persistere l'autorizzazione nel `run_observability` / `DeliveryManifest` ogni volta che viene usata.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Migration `312_scripts_episode_id.sql` e `313_scripts_episode_revision.sql` applicate e coperte da test (`run_repository_episode_fields_test.go`, `scripts_test.go`). (File presenti in `migrations/sqlite/`; test roundtrip e `TestSaveScriptEpisodeRevisionRoundtrip` verdi. Applicazione sul DB live resta al deploy approvato.)
- [x] Test `recent_narratives_test.go`, `preflight_script_overlap_test.go`, `builder_episode_identity_test.go`, `episode_identity_test.go`, `episode_reconcile_test.go` e `payloadcheck_overlap_authorization_test.go` tutti verdi su `main`. (Tutti i package interessati eseguiti verdi in questo checkout.)
- [ ] Retry reale del canarino Ep.01 con stesso `episode_id` e testo identico passa `/api/script/preflight` **senza** `allow_script_overlap` e senza riscrivere il copione.
- [x] Un secondo episodio con `episode_id` diverso ma testo copiato viene bloccato dal preflight, e un override senza `operator`/`reason`/`reference` viene rifiutato fail-closed. (`TestCollectScriptOverlapRejectsACopiedEpisode`, `TestCollectScriptOverlapRejectsUnauthorizedOverride`, `TestPayloadcheckRejectsUnauthorizedOverlapOverride` verdi.)
