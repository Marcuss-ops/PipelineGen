# 05 — Cache overlay disallineata dall'Objectstore: `asset not found (source=master_asset_bridge)`

**Data:** 2026-12-09
**Priorità:** P0 (il job muore dopo overlay e voiceover; l'agente disattiva gli overlay per aggirare)
**Area:** `refactored/internal/capabilities/scripts/finaljob/final_job_objectstore.go`,
`internal/platform/sqlite/overlayrendercache/`
**Stato:** RISOLTO NEL WORKING TREE — census di disponibilità unico e deduplicato prima del submit (`VerifyFinalJobRuntimeAssetAvailability`), fast-path senza HEAD preservato per gli artifact freschi. Residuo: replay del job con overlay riusati.
**Evidenza:** `job_1796805092921884083_5c3ed2fc`: l'overlay `bdb8f17d…`
esiste in `data/final-job-fragments/a8/…mp4` ma non più sull'Objectstore;
`job_1796803616384734118_a2852c3d`: overlay cancellato da un riavvio
concorrente del servizio.

---

## 1. Causa esatta

`signCertifiedFinalJobObject` firma un riferimento senza verificare che
l'oggetto esista:

```go
// refactored/internal/capabilities/scripts/finaljob/final_job_objectstore.go:75-87
// ... performs NO availability HEAD: re-checking an object the renderer just
// certified is the duplicate round-trip this path exists to remove.
func signCertifiedFinalJobObject(storageKey, sha string, sizeBytes int64) (map[string]any, error) {
    if sizeBytes <= 0 {
        return nil, fmt.Errorf("certified objectstore asset requires a positive size")
    }
    return signStoredFinalJobObject("", storageKey, sha, sizeBytes)
}
```

e `finalJobRenderArtifactRef` salta il controllo ogni volta che `StorageKey`
è valorizzato:

```go
// final_job_objectstore.go:344-366
storageKey := strings.ToLower(strings.TrimSpace(artifact.StorageKey))
if strings.TrimSpace(artifact.StorageKey) == "" {
    if err := ensureFinalJobObjectStored(ctx, ...); err != nil { return nil, err }
}
ref, err = signCertifiedFinalJobObject(storageKey, artifact.SHA256, artifact.SizeBytes)
```

L'assunzione "il renderer l'ha appena certificato" è vera per un artifact
**appena prodotto**; è falsa per un artifact **riusato dalla cache overlay**,
che può essere vecchio di giorni. Lo sweeper remoto ha rimosso i byte, la
riga `overlay_render_cache_entries` è rimasta `status=valid`, e il Master
riceve un URL che risponde 404: `asset not found (source=master_asset_bridge)`.

Il secondo incidente ha la stessa radice: il GC/riavvio cancella la copia
locale mentre un run la sta usando.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Distinguere "fresco" da "riusato"

Il fast-path senza HEAD è legittimo solo per un artifact prodotto **in questa
esecuzione**. Aggiungere al contratto `RenderArtifact` un campo esplicito:

```go
// RenderArtifact (internal/capabilities/scripts/contract/render.go)
ReusedFromCache bool   `json:"reused_from_cache,omitempty"`
CacheKey        string `json:"cache_key,omitempty"`
```

Il produttore dell'overlay cache (il consumer che fa `Lookup` e restituisce
l'artifact) deve impostare `ReusedFromCache=true` e `CacheKey=<digest>`.
Un artifact appena renderizzato lascia i campi vuoti.

### Passo 2 — Verifica prima della firma, con riparazione

Aggiungere in `final_job_objectstore.go`:

```go
var ErrFinalJobObjectMissing = errors.New("final-job objectstore object is missing")

// verifyOrRepublishFinalJobObject turns a cached locator into a proven one.
// A fresh artifact (ReusedFromCache=false) keeps the no-HEAD fast path: the
// renderer just uploaded it. A reused artifact is re-checked because the
// remote sweeper may have removed the bytes after the cache row was written.
func verifyOrRepublishFinalJobObject(ctx context.Context, artifact *contract.RenderArtifact, localPath string) error {
    if artifact == nil {
        return fmt.Errorf("render artifact is missing")
    }
    if !artifact.ReusedFromCache {
        return nil
    }
    sha := strings.ToLower(strings.TrimSpace(artifact.SHA256))
    if err := ensureFinalJobObjectStored(ctx, sha, artifact.SizeBytes); err == nil {
        return nil
    }
    // The object is gone. Republish from the local fragment cache if it is
    // still there; otherwise the caller must invalidate and re-render this
    // single overlay.
    if strings.TrimSpace(localPath) != "" {
        if err := publishFinalJobLocalObject(ctx, localPath, sha, artifact.SizeBytes); err == nil {
            return nil
        }
    }
    return fmt.Errorf("%w: %s", ErrFinalJobObjectMissing, sha)
}
```

Regole:

- `ensureFinalJobObjectStored` è già fail-closed (status != 200 → errore; size
  mismatch → errore). Non allentarlo.
- `publishFinalJobLocalObject` riverifica SHA e size prima del PUT: un file
  locale corrotto non viene ripubblicato.
- Se il file locale non c'è, **non** si firma: l'errore deve essere tipizzato.

### Passo 3 — Invalidare la singola entry e rigenerare solo quell'overlay

Nel chiamante che legge la cache (`renderqueue/overlay_render_cache.go`), al
ritorno di `ErrFinalJobObjectMissing`:

1. `cache.Invalidate(ctx, key, "objectstore_missing")`
   (`internal/platform/sqlite/overlayrendercache/cache.go:150`).
2. Riaccodare **solo** quell'overlay con `force=true`, senza toccare gli altri.
3. Registrare la metrica `finaljob_overlay_cache_objectstore_miss_total`.
4. Se il re-render fallisce, il job fallisce con
   `OVERLAY_CACHE_OBJECTSTORE_MISS` (chiaro), non con un 404 del Master.

### Passo 4 — HEAD paralleli e bounded

Al momento della costruzione del payload final job, gli asset riusati sono
noti. Eseguire i controlli in parallelo con un limite (es. 8) e un ctx comune:

```go
g, gctx := errgroup.WithContext(ctx)
g.SetLimit(8)
for _, a := range reused {
    a := a
    g.Go(func() error {
        if err := verifyOrRepublishFinalJobObject(gctx, a.Artifact, a.LocalPath); err != nil {
            return fmt.Errorf("overlay %s: %w", a.CacheKey, err)
        }
        return nil
    })
}
if err := g.Wait(); err != nil { return nil, err }
```

Questo evita sia il 404 sia la serializzazione di decine di HEAD.

### Passo 5 — GC che non cancella un run vivo

Per l'incidente da riavvio concorrente:

1. La directory `data/final-job-fragments/` non va svuotata all'avvio.
2. Il GC deve richiedere due condizioni: età > TTL **e** nessun run attivo che
   referenzia la chiave (stesso principio del GC CAS già in `cmd/velox/gc.go`:
   `gc_cas_protection.go`).
3. Un lock per-run (`data/final-job-fragments/.lock`) impedisce a due processi
   di potare la stessa cache.
4. I file parziali (`.tmp`) più vecchi di 24 h possono essere rimossi sempre:
   non sono referenziabili.

### Passo 6 — Test

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob -run 'ObjectStore|OverlayCache' -count=1
go test ./internal/platform/sqlite/overlayrendercache -count=1
go test ./internal/capabilities/scripts/renderqueue -run 'Cache' -count=1
```

Casi minimi:

- artifact fresco (`ReusedFromCache=false`): **nessun** HEAD (contatore
  chiamate = 0).
- artifact riusato + oggetto presente: 1 HEAD, nessun PUT.
- artifact riusato + 404 + file locale valido: 1 HEAD + 1 PUT, firma ok.
- artifact riusato + 404 + file assente: `ErrFinalJobObjectMissing`,
  `Invalidate` chiamato, nessuna firma.
- file locale con SHA sbagliato: nessun PUT, errore.

---

## 3. Criteri di accettazione

- [ ] Nessun payload final job contiene un URL Objectstore non verificato per
      un asset riusato.
- [ ] Un 404 remoto su un overlay riusato produce ripubblicazione automatica
      o invalidazione + rigenerazione del solo overlay.
- [ ] Il fast-path senza HEAD resta attivo per gli artifact appena prodotti
      (nessuna regressione di latenza misurabile).
- [ ] Il riavvio del servizio non cancella frammenti usati da un run attivo.
- [ ] Replay di `job_1796805092921884083_5c3ed2fc` senza disattivare gli
      overlay.

## 4. Rischi e rollback

- **Rischio:** i HEAD paralleli aggiungono latenza al payload. **Mitigazione:**
  solo per gli asset riusati, concorrenza 8, timeout per HEAD già presente
  (`finalJobObjectStoreHeadClient`).
- **Rischio:** ripubblicare un oggetto che lo sweeper vuole rimuovere.
  **Mitigazione:** il PUT è idempotente e content-addressed; il GC remoto deve
  rispettare il TTL, non cancellare oggetti referenziati da run attivi.
- **Rollback:** ripristinare il fast-path senza HEAD; il codice di
  invalidazione resta innocuo.
