# Revisione editoriale esplicita e identità del retry

**Stato** — IMPLEMENTATO E TESTATO IN LOCALE — live non verificato: migrazioni 312/313 presenti ma non applicate live; nessun job/binario/servizio avviato
**Priorità** — P1
**Collegati** — [07 · Retry tecnico e overlap](07-retry-tecnico-e-overlap.md), [13 · Autorizzazione allow_script_overlap](13-autorizzazione-allow-script-overlap.md), [08 · Invalidazione selettiva](08-invalidazione-selettiva-cache.md)

## Sintomo

Il ticket 07 ha introdotto `episode_id = project:generation_item_id` su `scripts` e il gate `RecentNarratives` esclude le righe con lo stesso `episode_id`. Restano però tre lacune che impediscono di distinguere in modo dimostrabile un **retry tecnico** da una **nuova revisione editoriale**:

1. `GenerationRun`, il payload del job e la chiave di idempotenza non contengono `episode_id` né una revisione editoriale: un retry usa la `idempotency_key` scelta a mano dal chiamante.
2. Il testo approvato non è legato a una revisione stabile: il preflight può solo escludere lo stesso `episode_id`; una modifica volontaria del copione dentro lo stesso episodio segue la stessa regola di un retry.
3. `ReconcileScriptEpisodeIDs` interroga solo `scripts.metadata_json` (progetto + `generation_item_id`), non collega `script_id` a job/run come richiesto dal ticket 07; le righe senza questi metadati restano ambigue anche quando il job/run potrebbe provare la relazione.

## Cosa è già nel codice

- `internal/kernel/script/episode_identity.go`: `EpisodeID(project, generationItemID)` con fallback validati.
- `migrations/sqlite/312_scripts_episode_id.sql`: colonna `scripts.episode_id` e indice.
- `internal/platform/sqlite/scripts/recent_narratives.go`: esclude solo lo stesso `episode_id` non vuoto e lascia visibili le righe legacy senza `episode_id` (fallback per progetto quando il candidato non ha `episode_id`).
- `internal/capabilities/scripts/adapters/processor/processor_persistence.go`: scrive `episode_id` e metadati `episode_id` in entrambi i percorsi di salvataggio.
- `internal/platform/sqlite/scripts/episode_reconcile.go` e `cmd/velox/episodes.go`: `reconcile` dry-run/apply e `assign` manuale con prova in `metadata_json`.
- `internal/capabilities/scripts/builder.go` e `contract/model.go`: `GenerateRequest` porta `InvalidationScope` e il resto del payload, ma non `episode_id`/`episode_revision`.

## Soluzione completa passo per passo

1. **Definire l'identità editoriale nel contratto** (`internal/kernel/script/generation_envelope.go` e `internal/capabilities/scripts/contract/model.go`):
   - aggiungere a `GenerationItemV2` il campo `EpisodeRevision string json:"episode_revision,omitempty"` (default `"1"` se assente per compatibilità; stringa normalizzata, max 64 caratteri);
   - aggiungere `EpisodeID`/`EpisodeRevision` derivati a `contract.GenerateRequest` in `builder.go` usando l'helper `EpisodeID(item.Project, item.ID)`; non fidarsi di un `episode_id` arbitrario del payload finché non esiste un consenso esplicito; se in futuro si accetta un `episode_id` esplicito, validarlo con lo stesso formato;
   - aggiungere una funzione unica `EpisodeKey(project, itemID, revision)` che restituisca `(episode_id, revision)` normalizzati e usarla in preflight, persistence, job e run.
2. **Persistenza script**:
   - nuova migrazione `migrations/sqlite/313_scripts_episode_revision.sql`: `ALTER TABLE scripts ADD COLUMN episode_revision TEXT NOT NULL DEFAULT '1'` e indice composito `(episode_id, episode_revision)`;
   - aggiornare `internal/platform/sqlite/scripts/repository_types.go`, `scripts.go` (colonne SELECT/INSERT), `ports/repository.go` (`ScriptRecord`, `RecentNarrative` se serve) e `processor_persistence.go` per scrivere `episode_revision` e metadati `episode_revision`;
   - aggiornare i test schema e i test di roundtrip in `scripts_test.go` e `episode_reconcile_test.go`.
3. **Persistenza job/run**:
   - aggiungere a `runstate.GenerationRun` (`internal/capabilities/scripts/runstate/run.go`) i campi `EpisodeID`, `EpisodeRevision`, `AttemptKind` (`technical_retry` | `editorial_revision`) con JSON `omitempty`;
   - popolarli in `run_starter.go` / runner quando la run viene creata dal `GenerateRequest`; il payload job e `GET /full` devono esporli;
   - aggiornare il mapper SQLite/durable del run (stesso file o repository della run) e il relativo test di roundtrip.
4. **Chiave di idempotenza legata all'episodio**:
   - in `builder.go`/`run_starter.go` calcolare la chiave predefinita da `episode_id + episode_revision + hash del payload approvato + attempt_kind + attempt_number` quando il chiamante non fornisce una chiave esplicita; per compatibilità mantenere la chiave esplicita se presente, ma registrare in metadati `episode_id`, `episode_revision`, `attempt_kind` e `idempotency_key_source`;
   - un retry tecnico con stesso `episode_id`, stessa `episode_revision`, stesso payload e stessa revisione di script deve ottenere la stessa chiave/cache del testo già validato e non richiamare il generatore di testo; una nuova revisione editoriale cambia `episode_revision` (o il payload) e ottiene una chiave nuova;
   - verificare che il percorso di cache esatta dei segmenti (`mode=segment-v1`) e il checkpoint del testo riusino il testo senza chiamata LLM; aggiungere un test che conti le chiamate al generatore (fake) e verifichi 0 chiamate su retry tecnico con cache calda.
5. **Gate overlap per revisione**:
   - passare `episodeID` e `episodeRevision` a `RecentNarratives` (query SQL: escludere solo righe con stesso `episode_id` **e** stessa `episode_revision`; confrontare le altre revisioni dello stesso episodio come contenuto nuovo; le righe legacy senza `episode_id` restano visibili e bloccanti);
   - aggiornare la firma del port, il fake dei test, il report preflight (campi `episode_id`, `episode_revision`) e i test: stesso episodio stessa revisione → escluso; stessa episodio revisione diversa → confrontato; altro episodio stesso progetto → confrontato; legacy senza lineage → segnalato e bloccante; progetti/lingue diversi → indipendenti.
6. **Riconciliazione con job/run**:
   - estendere `ReconcileScriptEpisodeIDs` in `episode_reconcile.go` per accettare un lettore delle run/job (o una query sulle tabelle run/job esistenti) e derivare `episode_id`/`episode_revision` solo quando almeno due fonti concordano (metadati script + job/run con stesso progetto e `generation_item_id`, eventualmente stesso `script_id`);
   - ogni riga derivata deve riportare in `metadata_json` la prova usata (`source: "job_run"`, `job_id`, `run_id`, timestamp); se le fonti discordano o mancano, la riga resta in `Ambiguous` e non viene modificata;
   - aggiornare il CLI `velox episodes reconcile` con un flag opzionale `--runs-db`/lettore run se il DB è separato, altrimenti usare lo stesso DB; aggiornare test di riconciliazione con job/run concordi e discordi.
7. **Test e verifica**:
   - eseguire `go test ./internal/capabilities/script/... ./internal/platform/sqlite/scripts/... ./internal/capabilities/scripts/adapters/processor/... ./internal/capabilities/scripts/runstate/... ./cmd/velox/... -count=1`;
   - eseguire `go test ./internal/capabilities/scripts/runstate/... ./internal/capabilities/scripts/usecase/... -count=1` per il roundtrip run;
   - test end-to-end del preflight (senza inviare job): stesso episodio/stessa revisione non viene bloccato dal proprio tentativo fallito; nuova revisione con testo al 96% viene bloccata; `allow_script_overlap` senza autorizzazione (ticket 13) non sblocca.
8. **Verifica reale**: dopo il deploy e con zero job attivi, applicare `velox episodes reconcile --db ... --apply` sul DB di produzione, controllare il report (righe riconciliate e ambigue), poi riprendere l'episodio 03 con lo stesso testo e la stessa revisione. Non avviare gli altri episodi.

## Criteri di accettazione

- [x] `episode_id` ed `episode_revision` sono presenti in payload, job, run, script ledger e script version.
- [x] La chiave di idempotenza predefinita deriva dall'identità dell'episodio e della revisione; un retry tecnico non chiama il generatore di testo quando il testo approvato è già in cache/checkpoint.
- [x] Una nuova `episode_revision` dello stesso episodio è confrontata dal gate overlap come contenuto nuovo.
- [x] Le righe legacy sono riconciliate solo con prova da job/run; le ambigue restano visibili e bloccanti.
- [x] Test unitari, test preflight e test run verdi; verifica reale dell'episodio 03 riportata nel ticket 09 resta aperta.
- [x] Nessun rilascio degli altri nove episodi prima dell'approvazione del canarino. (Nessun payload Ep.02–10 inviato; l'unico tentativo canarino resta Ep.01.)

## Esito verifica (15 dicembre 2026)

- Contratto: `episode_revision` esplicita, default `"1"`; identità episodio derivata da progetto + item; `attempt_kind`/`attempt_number` normalizzati.
- Chiave: senza chiave del chiamante, chiave derivata da episodio + revisione + hash payload + attempt kind/number (`IdempotencyKeySource="episode"`); chiave esplicita resta `"explicit"`.
- Gate: `RecentNarratives` esclude solo la stessa coppia `episode_id` + `episode_revision`; nuova revisione = contenuto nuovo confrontato; righe legacy senza episodio restano visibili/bloccanti.
- Persistenza: campi su payload/run/script; migrazioni `312_scripts_episode_id.sql` e `313_scripts_episode_revision.sql` nel worktree. Non applicate live: serve deploy approvato.
- Riconciliazione: usa `metadata_json` e prova da `run_observability.workflow_payload_json` (`source=job_run`, run/job). Identità o revisioni discordanti restano ambigue e non sono toccate.
- Limite aperto: il ritiro tecnico senza nuova revisione resta ambiguo quando manca prova run/metadata. Non è una chiusura live del ticket.
- Test verdi (locale): `episode_identity_test.go`, `builder_episode_identity_test.go`, `run_starter_test.go` (`TestGenerationRunStarterStampsEpisodeIdentityAndReplays`), `processor_persistence_test.go`, `TestRecentNarrativesExcludesOnlySameEpisodeRevision`, `TestSaveScriptEpisodeRevisionRoundtrip`, `run_repository_episode_fields_test.go`, `episode_reconcile_test.go` (`TestReconcileScriptEpisodeIDsUsesRunLedgerProof`); `go vet ./...`, `go build ./...` e suite mirate verdi, suite migrazioni verde in locale.
- Non verificato: verifica reale episodio 03, deploy, migrazione live, canary. Bloccati da job attivi, divieto di avvio e ticket 09 aperto.

## Rischi e rollback

La migrazione 313 aggiunge una colonna con default: nessuna riscrittura delle righe esistenti. Il default `revision=1` mantiene il comportamento attuale per i payload senza il campo. Il rollback può lasciare la colonna inutilizzata senza rompere i lettori; la chiave di idempotenza esplicita fornita dal chiamante resta l'override di sicurezza finché il flusso automatico non è certificato.
