# Retry tecnico, identità dell'episodio e overlap

**Stato** — PARZIALE — lineage e revisione implementati e testati in locale (ticket 13-14); verifica live del retry episodio 03 resta aperta (ticket 09)
**Priorità** — P1
**Collegati** — [10 · Retry dello stesso episodio bloccato dallo script del tentativo fallito](../garlasco-longform-20261214/10-overlap-e-retry.md), [13 · Autorizzazione allow_script_overlap](13-autorizzazione-allow-script-overlap.md), [14 · Revisione editoriale e identità del retry](14-revisione-editoriale-e-identita-retry.md)

## Sintomo

L'episodio 03 fallisce durante l'handoff. Il tentativo successivo viene respinto dal controllo overlap (96% con script 347, `legacy_rows: 10`). L'agente riscrive il copione fino all'1,6% di overlap: lavoro inutile e perdita dell'epilogo. Anche `force_refresh: true` non sblocca.

## Cosa è già nel codice

- Commit `c2a6551fe`: il controllo overlap (`internal/capabilities/script/preflight_script_overlap.go`, `RecentNarratives`) è stato corretto: esclude le righe dello stesso progetto (retry) e confronta gli altri progetti della stessa lingua; conserva le righe legacy senza progetto. Il writer canonico registra in `metadata_json`: `project`, `generation_item_id`, `language`, `idempotency_key`.
- `allow_script_overlap` esiste a livello envelope con warning `ALLOWED`.
- `internal/capabilities/scripts/builder_force_refresh_test.go`: `force_refresh` si propaga a source cache, script memory cache, extraction cache e asset cache.

## Distinzione necessaria

| Operazione | Comportamento |
| --- | --- |
| Retry tecnico | Stesso testo, riuso artifact validi, nessun controllo di duplicazione verso l'episodio stesso |
| Correzione audio | Stesso testo, invalidazione solo degli audio interessati (vedi ticket 08) |
| Correzione del montaggio | Stesso testo, nuova timeline |
| Nuovo episodio | Controllo antiduplicazione attivo contro gli altri episodi |

Un retry tecnico non è un nuovo episodio.

## Correzione completa

1. **Identità editoriale esplicita.** Aggiungere un `episode_id` stabile (es. `project` + `generation_item_id` + titolo/serie) persistito su: payload/operation, job, run, script ledger e versione dello script. Il retry dello stesso `episode_id` esclude automaticamente dal gate le righe di quello stesso episodio; gli altri episodi restano confrontati.
2. **Retry senza riscrittura.** Nel flusso di retry, riusare il payload approvato e il testo già validato (stessa revisione di script). Non chiamare il generatore di testo per un retry tecnico. Se l'operatore vuole cambiare il copione, è una nuova revisione editoriale: crea un nuovo `episode_revision` e passa dal controllo overlap come contenuto nuovo.
3. **Riconciliare le righe legacy.** Per gli script storici (es. 347, 348, 353):
   - interrogare il DB dei job/run per collegare `script_id` a job e progetto/`generation_item_id`;
   - scrivere una migrazione o uno script di riconciliazione che aggiunga `episode_id`/metadati solo quando la relazione è dimostrabile (stesso progetto, stesso job o stessa operation);
   - le righe ambigue restano visibili e bloccanti: non escluderle automaticamente per titolo o somiglianza.
   Aggiungere un comando operativo per associare manualmente una riga a un episodio con prova registrata (job ID, script ID, operatore).
4. **Uso di `allow_script_overlap` solo autorizzato.** Documentare che serve per riprendere un remake identico motivato; registrare nel job chi lo ha autorizzato e il riferimento al job/script precedente. Non usarlo per aggirare un controllo fra episodi distinti.
5. **Separare chiavi e invalidazioni.** `force_refresh` non è il meccanismo per sbloccare l'overlap: va lasciato al ticket 08. La chiave di idempotenza del retry deve restare legata all'identità dell'episodio e del tentativo.
6. **Test.**
   - retry di un job fallito con stesso `episode_id` e stesso testo → passa;
   - retry di un job consegnato autorizzato → passa con warning;
   - due episodi distinti con testo al 96% → bloccato;
   - riga legacy senza lineage → segnalata e bloccante;
   - riga legacy riconciliata con prova → esclusa solo per l'episodio corrispondente;
   - progetti o lingue diversi → indipendenti.
   Eseguire `go test ./internal/capabilities/script/... ./internal/platform/sqlite/scripts/... ./internal/capabilities/scripts/adapters/processor/... -count=1`.
7. **Prova reale.** Riprendere Impronta (o l'episodio 03) con il testo approvato invariato e verificare che il preflight non lo blocchi più per overlap con il proprio tentativo fallito.

## Prova di chiusura

Il retry dell'episodio 03 viene accettato con il copione originale, senza riscrittura; il controllo continua a bloccare un testo copiato da un altro episodio. Le righe legacy sono riconciliate o esplicitamente marcate come ambigue con un percorso operativo registrato.

## Esito verifica (15 dicembre 2026)

- Il filtro `RecentNarratives` esclude righe dello stesso progetto noto, confronta altri progetti e conserva le righe legacy senza progetto; `allow_script_overlap` registra il warning `ALLOWED`.
- Copertura test verificata: `internal/capabilities/script/preflight_script_overlap_test.go` e `internal/platform/sqlite/scripts/recent_narratives_test.go` (verdi).
- Implementato `episode_id` esplicito (`project:generation_item_id`) con helper `kernel/script.EpisodeID`, migrazione `312_scripts_episode_id.sql`, colonna in `ScriptRecord`/`RecentNarrative`, scrittura in `processor_persistence.go` e metadati lineage.
- Il gate `RecentNarratives` ora esclude solo le righe con lo stesso `episode_id` non vuoto; altri episodi dello stesso progetto restano confrontati; le righe legacy senza `episode_id` restano visibili e bloccanti (fallback storico per progetto solo quando il candidato non ha `episode_id`).
- Aggiunti `ReconcileScriptEpisodeIDs` (dry-run/apply solo con lineage dimostrabile progetto+`generation_item_id`; righe ambigue segnalate e non toccate) e `AssignScriptEpisodeID` (prova registrata: job ID, script ID, operatore, riferimento) in `internal/platform/sqlite/scripts/episode_reconcile.go`, esposti da `velox episodes reconcile|assign --db ...`.
- Test: `preflight_script_overlap_test.go`, `recent_narratives_test.go`, `episode_reconcile_test.go`; `go test ./internal/capabilities/script/... ./internal/platform/sqlite/scripts/... ./cmd/velox/... -count=1` verde.
- Residuo tecnico ticket 13: autorizzazione tracciata di `allow_script_overlap` implementata e testata in locale; il solo booleano ora è rifiutato.
- Residuo tecnico ticket 14: `episode_revision` esplicita, identità su job/run/script, chiave derivata episodio/revisione/attempt e riconciliazione con prova run implementati e testati in locale.
- Migrazioni 312/313 presenti nel worktree, non applicate live. Serve deploy approvato.
- Residuo operativo: applicare `reconcile --apply` (o `assign`) sul DB di produzione e verificare il retry reale dell'episodio 03 (ticket 09). Nessun job/binario/servizio avviato in locale.
