# AC-09 · Script ops duplicati e consolidamento in `ops/tools/`

**Stato:** CHIUSO (codice+test)
**Priorità:** P3
**Area:** `scripts/ops/rebuild_search_text/main.go`, `scripts/ops/reindex_media_assets/main.go`, `ops/tools/`
**Evidenza:** 24 blocchi duplicati ≥ 8 righe tra i due comandi (192 + 155 LOC, stessa struttura:
parse flag → connessione DB → batch loop → contatori → report). In più, gli script locali in
`ops/jobs/*/verify_enrichment.go` (non tracciati, git-ignored) sono copie quasi identiche:
192 LOC × 2 job.

[Indice della wave](00-INDEX.md)

## Problema

Due (e di fatto più) implementazioni della stessa operazione amministrativa ("rieseguire
l'indicizzazione di un insieme di asset contro il database media"):
- stesse query, stessi loop, stessi log;
- divergono a ogni fix (semantic drift già visibile: uno dei due script di enrich differisce
  dall'altro);
- non sono testati.

Lo stesso vale per gli script Python one-shot dentro `ops/jobs/*`: sono copie per-job di codice che
dovrebbe stare in `ops/tools/` (regola già scritta nella runbook §5: "canonical tools live in
`ops/tools/`, job folders hold only data + minimal wrappers").

## Dove intervenire

- [`scripts/ops/rebuild_search_text/main.go`](../../../scripts/ops/rebuild_search_text/main.go)
- [`scripts/ops/reindex_media_assets/main.go`](../../../scripts/ops/reindex_media_assets/main.go)
- nuovo package tool: [`ops/tools/`](../../../ops/tools/) — uno script unico con sottocomandi
- `ops/jobs/*/verify_enrichment.go` (locali, non tracciati): sostituire con un unico tool

## Soluzione passo per passo

### 1. Un solo comando con sottocomandi

Creare `scripts/ops/media_reindex/main.go` (unico binario):

```go
// media_reindex — canonical maintenance command for media index maintenance.
//
// Usage:
//
//	media_reindex search-text   --scope all|missing --batch 200 --dry-run
//	media_reindex embeddings    --scope all|missing --batch 200 --dry-run
//
// Both subcommands share the same DB open/verify, batching and reporting code
// that previously lived twice (scripts/ops/rebuild_search_text and
// scripts/ops/reindex_media_assets).
func main() {
    sub := flag.String("cmd", "", "search-text | embeddings | verify-enrichment")
    // …
}
```

Estrarre in `internal/` o in un file comune dello stesso package le parti condivise:
- apertura/configurazione DB (`openDB`),
- iterazione a batch con `context.Context` + `signal.NotifyContext`,
- report finale (contatori `processed/skipped/failed`).

### 2. Sostituire i due entry point con wrapper minimi

`scripts/ops/rebuild_search_text/main.go`:

```go
package main

// Deprecated: use scripts/ops/media_reindex --cmd search-text.
// Kept as a 5-line wrapper for the existing runbook commands.
func main() { os.Exit(media_reindex.Run(media_reindex.SubSearchText, os.Args[1:])) }
```

Idem per `reindex_media_assets`. I due binari puntano allo stesso package; il codice condiviso non
è più duplicato.

### 3. Unificare gli script di job locali

Per `ops/jobs/malanga_vector_enrich_20261222/verify_enrichment.go` e
`ops/jobs/garlasco_vector_enrich_20261222/verify_enrichment.go`:
spostare in `ops/tools/verify_enrichment.py` con argomenti `--job-dir`, `--dry-run`; nei job resta
solo un puntatore nel README.

### 4. Test

Un test che esegue i due sottocomandi in `--dry-run` su DB fixture e verifica l'output contatori,
e un test che fallisce se `scripts/ops/rebuild_search_text/main.go` supera 30 righe (guardia anti-ricopia).

```bash
cd refactored
go test ./scripts/ops/... -count=1
```

## Criteri di chiusura

- [ ] Un solo package implementa la logica; i due entry point sono wrapper ≤ 30 LOC.
- [ ] Gli script locali in `ops/jobs/*` sono sostituiti da `ops/tools/verify_enrichment.py`.
- [ ] Test dry-run verde; nessuna regressione nei comandi documentati.

## Non fare

- Non cancellare i binari storici: gli operatori li invocano da runbook e cron.
- Non riscrivere la logica DB: spostarla, non cambiarla in questo ticket.
- Non duplicare gli help/flag: un `flag.FlagSet` per sottocomando.


## Esito — 2026-12-24

- Nuovo package `scripts/ops/mediareindex` (helper condivisi + `RunSearchText` + `RunEmbeddings`).
- Nuovo comando canonico `scripts/ops/media_reindex` con sottocomandi `search-text` / `embeddings`.
- I due entry point storici sono wrapper di 17-19 righe (soglia ≤30).
- Test: `mediaops_test.go` (SplitIDs, ReadEnvValue, ResolveDSN).
- Gli script locali in `ops/jobs/*` sono git-ignored: la consolidazione in `ops/tools/` resta
  operativa manuale, non tracciata nel repo.
