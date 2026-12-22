# CP-05 · Bootstrap canonico PostgreSQL per gli strumenti admin

**Stato:** APERTO · P0 · proposto il 2026-12-22
**Area:** `scripts/with-velox-media-env`, `cmd/admin/internal/cli/`, `cmd/admin/internal/maintenance/`, `docs/operations/`
**Evidenza:** `scripts/with-velox-media-env` richiede già `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` + DSN; `apply_asset_metadata_batch.go` usa `wiring.InitComposition` senza un controllo esplicito a livello Go.

[Indice della wave](00-INDEX.md) · Correlati: [CP-06](06-P0-patch-bulk-strutturato.md), [CP-07](07-P0-finalizzatore-automatico.md)

## Problema

Gli helper one-off (Malanga `apply_copyright_receipts.go`) funzionano perché
vanno direttamente a `root.CanonicalAssetWriter` su PostgreSQL. Il comando
`bin/admin apply-asset-metadata-batch`, invece, passa da
`root.GetMediaClip(...)`: quella via non vede gli asset che esistono solo in
`media_assets`. Se la configurazione media non è quella del deployment, il
comando può leggere uno store diverso da quello del server e scrivere nel posto
sbagliato.

Esiste già `scripts/with-velox-media-env`, che blocca l'esecuzione se mancano
`PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` o `PIPELINEGEN_MEDIA_POSTGRES_DSN`.
Però è una protezione di shell: chi chiama `bin/admin` direttamente la aggira.

## Causa radice

Non c'è un gate a livello applicativo che dica: “questo comando richiede il
dominio media PostgreSQL; se non è attivo, fallisci”. La configurazione è
silenziosamente accettata e la lettura avviene tramite un’astrazione legacy.

## Soluzione passo per passo

### 1. Aggiungere un gate Go riusabile

In `cmd/admin/internal/cli/media_guard.go`:

```go
func RequireMediaPostgres(cfg *config.Config) error {
    if cfg == nil || !cfg.Media.Postgres.Enabled {
        return ErrMediaPostgresDisabled
    }
    if strings.TrimSpace(cfg.Media.Postgres.DSN) == "" {
        return ErrMediaPostgresDSNMissing
    }
    return nil
}
```

Usare i nomi reali del config struct esistenti; se il campo si chiama
diversamente, adattare il gate e aggiungere un test che fallisce se il nome
cambia di nuovo.

### 2. Chiamare il gate prima di `InitComposition`

In ogni comando admin che tocca asset media:

```go
cfg, log, cleanup, err := cli.AppLogger()
if err != nil { return err }
if err := cli.RequireMediaPostgres(cfg); err != nil { return err }
root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
```

Il controllo deve avvenire **prima** di aprire transazioni o code.

### 3. Aggiungere un comando diagnostico senza segreti

`bin/admin media-backend-status`:

```text
media backend: postgres
DSN host: db.internal:5432        (schema/porta; nessuna password)
enabled: true
canonical writer: postgres.MediaCommitter
legacy GetMediaClip: not used for maintenance
```

Se il backend è SQLite, stampare `media backend: sqlite — maintenance refuses to run`
e uscire con codice 2. Non stampare DSN completo, token o credenziali.

### 4. Allineare wrapper e documentazione

- Mantenere `scripts/with-velox-media-env` come preflight operativo.
- Aggiungere un target `make admin-media` che lo usi.
- Aggiornare `docs/operations/media-clip-discovery-and-review.md` e
  `docs/operations/stock-pool-mixed-and-derived-normalization.md` con la regola:
  **ogni patch di asset usa il wrapper**.
- Vietare esplicitamente `bin/admin apply-asset-metadata-batch` senza wrapper.

### 5. Eliminare la dipendenza da `GetMediaClip` nel percorso di patch

Questo punto è attuato da CP-06: il nuovo comando userà
`persistence.AssetMutator.PatchAssetTx`. CP-05 garantisce che il writer scelto
sia PostgreSQL e che non ci sia un fallback silenzioso.

### 6. Test

`cmd/admin/internal/cli/media_guard_test.go`:

1. Config con PostgreSQL disabilitato → `ErrMediaPostgresDisabled`.
2. Config abilitato ma DSN vuoto → `ErrMediaPostgresDSNMissing`.
3. Config valido → `nil`.
4. `media-backend-status` con backend SQLite → exit 2 e messaggio senza segreti.
5. Comando admin che usa il gate: nessuna connessione aperta se il gate fallisce.

```bash
go test ./cmd/admin/internal/cli -run 'MediaPostgres|BackendStatus' -count=1
make verify-main
```

## Criteri di chiusura

- [ ] Fallback SQLite impossibile per i comandi media admin.
- [ ] Backend usato stampato senza credenziali.
- [ ] Wrapper e documentazione aggiornati.
- [ ] Nessun asset, job o payload storico modificato.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Serve la prova operativa sull'host
amministrativo.

- `cmd/admin/internal/cli/media_guard.go` espone `media-backend-status` e il
  gate fail-closed, riusato da `apply-asset-metadata-batch`.
- `cmd/admin/internal/maintenance/media_backend_status.go` stampa solo il
  backend attivo, senza credenziali.
- `docs/operations/media-clip-discovery-and-review.md` allinea wrapper e
  procedura a `PIPELINEGEN_MEDIA_POSTGRES_ENABLED` / DSN.
- Verifica: `go test ./cmd/admin/... -count=1` → **OK**; gitleaks globale
  nella sessione → **no leaks found**.

**Rimane da fare:** eseguire `media-backend-status` con l'ambiente reale e
confermare che non sia possibile il fallback SQLite per i comandi media.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Serve la prova operativa sull'host amministrativo.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
