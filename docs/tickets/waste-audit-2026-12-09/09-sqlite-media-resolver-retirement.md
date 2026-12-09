# 09 — Ritirare il resolver SQLite del media plane

**Priorità:** P1 (doppia proprietà dello stesso fatto)
**Stato:** **FATTO per clip.render**; **APERTO per il resolver di identità**
(verificato 2026-12-09)
**File:** `internal/app/modules/clips/runtime.go:115-121`
**Wiring:** `internal/app/wiring/localized_render_wire.go:31`,
`internal/app/wiring/registry_internal_modules_render.go:114`,
`internal/app/wiring/localization_build.go:50`

## 0. Esito della verifica (2026-12-09)

Il ticket descriveva un resolver SQLite ancora selezionato come graceful-degrade.
Il codice a HEAD lo ha già rimosso:

- `NewClipRenderMediaResolver` (`internal/app/modules/clips/runtime.go:116`)
  restituisce **errore tipizzato** quando `mediaDB == nil`:
  `clip.render: media PostgreSQL SSOT is required (no second media catalog: ...)`;
  non esiste alcun ramo che costruisca un resolver SQLite.
- `internal/capabilities/cliprender/adapters/cliprender_adapters.go:11`
  documenta la rimozione: "SQLite `ClipRenderAssetResolver` was removed with the
  graceful-degrade".
- I tre siti di wiring gestiscono l'errore senza degradare: due falliscono
  (`registerClipRender`, `localization service`), uno lascia il fan-out
  localizzato non montato con un `Warn` (`wireScriptFlow`).

Prove eseguite:

| Comando | Esito |
|---|---|
| `rg -n 'NewClipRenderSQLite\|SQLiteAssetResolver' --glob '*.go'` | nessun match |
| `go test ./internal/app/modules/clips/ -count=1` | `ok` (include `TestNewClipRenderMediaResolver_PrefersPostgres` e `_RequiresPostgres`) |
| `go test ./cmd/archcheck/scan/boundaries/ -run 'SQLiteMediaReader' -count=1` | `ok` (`percheck_sqlite_media_reader_ban` verde) |

**Cosa resta, e non appartiene a questo ticket:** la decisione se il deployment
"media plane spento" sia ancora supportato riguarda l'intero media plane
(reader degrade-only in `artifacts/clips_adapter.go`,
`youtube/adapters/youtube_adapters_store.go`,
`canonical_media_committer.go::sqliteMediaAssetStore`) ed è già tracciata in
`architecture/catalog.yaml` (P2-9). Il resolver di clip.render non ne fa più
parte: fallisce chiuso in ogni caso.

## 0.1 Correzione di scope (2026-12-09)

L'indice della prima stesura diceva "nessun resolver SQLite". È vero **solo per
clip.render**. Nel repository resta un secondo resolver SQLite, in un dominio
diverso:

```go
// internal/app/wiring/media/canonical_identity_adapter.go:41-55
func NewCanonicalIdentityResolver(mediaDB, legacyDB *sql.DB) search.CanonicalIdentityResolver {
    if mediaDB != nil { ... PostgreSQL ... }
    if legacyDB == nil { return search.NewNoopCanonicalIdentityResolver() }
    inner, err := sqlitemediaregistry.NewCanonicalIdentityResolver(legacyDB)
    ...
}
```

Il fallback è documentato come "graceful-degrade path where the media plane is
intentionally disabled" ed è **pinned da un test**:

```go
// canonical_identity_adapter_test.go:26
func TestNewCanonicalIdentityResolver_LegacyFallback(t *testing.T) {
    resolver := NewCanonicalIdentityResolver(nil, &sql.DB{})
    ... // vuole l'adapter SQLite
}
```

Quindi:

| Dominio | SQLite ancora possibile? |
|---|---|
| `clip.render` asset resolver | **no** — fail-closed, verificato |
| Identità canonica (provider → asset id) | **sì**, solo con media plane spento e `legacyDB` presente |

Questo non riapre il ticket di clip.render: il criterio "nessun resolver SQLite
per clip.render" resta **PASS**. Apre invece una decisione separata: se il
deployment "media plane spento" non è più supportato, il fallback di identità
va rimosso con il suo test; se è supportato, va descritto in config e
monitorato. La decisione è tracciata in `architecture/catalog.yaml` (P2-9).

## 0.2 Verdetto sulla parte di identità (2026-12-09)

**Non si rimuove adesso.** La prova è nel registro di architettura, non in una
opinione:

```yaml
# architecture/current.yaml:83-86
status: "in_progress"
owner: "media-postgres-cutover"
deadline: "2026-12-31T00:00:00Z"
rationale: "Demolition debt from the PostgreSQL + pgvector media cutover ..."
```

Lo stesso registro dichiara che `percheck_sqlite_media_reader_ban` mantiene un
"grandfather set" che "ratchets to zero as the P2-9 Phase 2 consumers migrate"
(`architecture/policy.yaml:409-416`). Quindi il deployment con media plane
spento è **ancora supportato fino alla scadenza del 2026-12-31**; rimuovere il
fallback di identità prima di quella data romperebbe un percorso dichiarato.

Criterio di chiusura della parte residua:

| Passo | Come si verifica |
|---|---|
| P2-9 chiuso nel registro | `architecture/current.yaml` non ha più `in_progress` per il cutover |
| Nessun consumatore legacy nel grandfather set | `percheck_sqlite_media_reader_ban` senza eccezioni |
| Boot senza media plane non supportato | la documentazione lo dice e il wiring fallisce chiuso |
| Rimozione | `NewCanonicalIdentityResolver` perde il ramo `legacyDB` e il test `TestNewCanonicalIdentityResolver_LegacyFallback` viene sostituito da un test fail-closed |

Fino ad allora questo ticket resta **APERTO solo per la parte di identità**; il
criterio clip.render è **PASS** e non si riapre.

## 1. Stato al momento dell'audit

Il resolver PostgreSQL è la fonte canonica. Il resolver SQLite resta come
"graceful-degrade" quando il media plane è disabilitato. La convivenza può
essere legittima, ma deve avere una motivazione operativa reale: oggi non è
scritto quale deployment supportato richieda il media plane spento.

Il rischio non è il costo CPU: è che due letture dello stesso fatto possano
restituire informazioni diverse, e che ogni fix vada applicato due volte.

## 2. Prima di decidere

Rispondere con evidenza, non con intenzione:

```bash
cd refactored
rg -n "media.?plane|MediaPlane|media_plane" config*.yaml internal/app | head -40
rg -n "NewClipRenderSQLite|SQLiteAssetResolver|legacy.*resolver" internal --glob '*.go'
rg -n "media plane disabled|media-plane disabled" docs config --glob '*.md' --glob '*.yaml'
```

Se nessuna modalità supportata richiede il media plane spento, il resolver
SQLite non ha chiamanti legittimi.

## 3. Soluzione completa

### Fase A — Gate di decisione

- Se il media plane è sempre acceso nei deployment supportati → ritirare.
- Se esiste un deployment documentato con media plane spento → mantenere, ma
  scrivere nel codice e nella config:
  - quale modalità;
  - quali domini restano su SQLite;
  - quali letture sono vietate;
  - come si esce da quella modalità.

### Fase B — Ritiro (se A lo consente)

1. Eliminare il costruttore SQLite del resolver e il ramo di selezione in
   `runtime.go`.
2. Far fallire il wiring con un errore tipizzato se il media plane non è
   disponibile, invece di degradare.
3. Rimuovere i test che coprono il fallback.
4. Aggiornare `percheck_sqlite_media_reader_ban` se il file era in un registro
   di eccezione.
5. Aggiornare la documentazione di architettura (SSOT media = PostgreSQL).

### Fase C — Se il fallback resta

- Aggiungere un test di parità fra i due resolver su un corpus di asset.
- Aggiungere un log/metrica `cliprender_asset_resolver_total{backend=pg|sqlite}`
  per sapere se il fallback viene davvero usato.
- Scrivere la condizione di uscita e una data di review.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| Wiring senza media plane | errore tipizzato, non resolver SQLite silenzioso |
| Asset risolto via PG | stesso risultato di prima |
| Nessun riferimento al resolver SQLite | `rg` vuoto |
| `percheck_sqlite_media_reader_ban` | verde |

## 5. Comandi di verifica

```bash
cd refactored
go test ./internal/app/modules/clips/ ./internal/capabilities/cliprender/... -count=1
go run ./cmd/archcheck --strict
```

## 6. Rischi e rollback

- **Rischio:** un deployment reale usa il media plane spento. Mitigazione: la
  Fase A lo deve dimostrare; in assenza di prova, non ritirare.
- **Rollback:** ripristinare il costruttore e il ramo di selezione; nessuna
  migrazione dati.

## 7. Dipendenze

- Decisione operativa sul supporto del media plane spento.
- Ticket 08 per la parte di contratto, se il resolver legge campi legacy.
