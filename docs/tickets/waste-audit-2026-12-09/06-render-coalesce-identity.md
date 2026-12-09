# 06 — Coalescing render: contenuto, esecuzione e consegna

**Priorità:** — (nessun lavoro da fare)
**Stato:** **CHIUSO** (2026-12-09) — la premessa dell'audit è falsa: la cache
fisica content-addressed esiste già, anche per i render localizzati
**File:** `internal/capabilities/scripts/runner_localized_render_coalesce.go:427`
**Cache persistente:** `clip_render_cache` (`fingerprint` + `render_fingerprint`)
**Verificato:** 2026-12-09

## 1. Cosa diceva l'audit

> La funzione `localizedRenderCoalesceKey()` include nella chiave `RunID`,
> `ClipID`, `ClipAssetID`, `ClipSHA256`, `ClipDurationMS`, `Language`,
> `SourceLanguage`, `FinalJob`, `SkipDrivePublication`. […] Per la cache fisica
> dei byte, diversi di questi campi potrebbero non cambiare affatto il
> risultato. […] Cambiare destinazione Drive non dovrebbe causare un nuovo
> render.

La chiave è descritta correttamente. La conclusione — che quella chiave sia
l'identità **fisica** dei byte — è falsa.

## 2. Verifica nel codice (2026-12-09)

### 2.1 Dove viene usata la chiave

Un solo chiamante di produzione:

```go
// runner_localized_render_coalesce.go:124
key, ok := localizedRenderCoalesceKey(in)
...
group := c.groups[key]        // mappa in memoria del processo
```

`c.groups` è una `map[string]*localizedRenderCoalesceGroup` in
`newLocalizedRenderCoalescer`. Non è una tabella, non è un artifact store, non
sopravvive al processo. La chiave serve a raggruppare le scene **dello stesso
run** che chiedono lo stesso clip, nella stessa lingua, senza sottotitoli
bruciati, entro la finestra di coalescing. `RunID` è lì perché due run
concorrenti non devono condividere un gruppo in memoria: è isolamento, non
cache.

### 2.2 Dove vive davvero l'identità fisica

`clip_render_cache` (DDL in
`internal/platform/postgres/cliprender/render_cache.go:40-69`) ha **due**
chiavi:

| Colonna | Significato | Chi la usa |
|---|---|---|
| `fingerprint` | identità **delivery-aware**: stessi byte + stessa destinazione | `Get` |
| `render_fingerprint` | identità **destination-independent**: stessi byte, qualunque destinazione | `GetByRender` |

Il contratto è scritto nel kernel:

```go
// internal/kernel/media/render_cache.go:33-37
// RenderFingerprint is the DESTINATION-INDEPENDENT identity of the same
// render. It lets a different destination reuse the certified artifact
// (one GPU render, N deliveries) without letting a cache hit return the
// wrong folder's locator: Fingerprint stays the delivery-aware key.
```

E il percorso lo usa davvero:

```go
// internal/capabilities/cliprender/worker_phases.go:307-311
renderFP, err := req.RenderFingerprint()
...
rec, err := byRender.GetByRender(ctx, renderFP)
```

La scrittura avviene in `worker_completion.go:292-298`, che calcola
`req.RenderFingerprint()` e lo persiste nel record.

**Quindi l'obiettivo del ticket — "cambiare destinazione non rifà il render" —
è già implementato nel percorso clip.render.** Non serve una seconda cache.

### 2.3 Il percorso localized ha una PROPRIA cache content-addressed

L'audit concludeva che la chiave del coalescer era l'identità fisica. In
realtà il percorso localized ha una seconda cache, distinta dal coalescer:

```go
// internal/app/wiring/localization_build.go:88-105
var renderReuse localization.RenderReuseCache
if ensureErr := localizationreuse.EnsureLocalizedRenderReuseTable(ctx, root.MediaPostgres); ensureErr != nil {
    log.Warn("localization service: render reuse cache unavailable; every plan will render", ...)
} else {
    renderReuse = localizationreuse.NewLocalizedRenderReuse(root.MediaPostgres, log)
}
...
RenderReuse: renderReuse,
```

Il renderer la applica esplicitamente:

```go
// internal/app/wiring/localizedrender/localization_service.go:106-111
if deps.RenderReuse != nil {
    renderer = renderer.WithRenderReuseCache(deps.RenderReuse)
    renderer = renderer.WithRenderReuseDir(filepath.Join(cfg.WorkDir, "render-reuse"))
}
```

La chiave è il fingerprint del piano più il digest dell'ASS generato:

```go
// internal/capabilities/localization/renderer.go:332-341
func RenderReuseKey(plan LocalizedClipPlan, ass *SubtitleAsset) string {
    key := strings.TrimSpace(plan.Fingerprint)
    if ass == nil || strings.TrimSpace(ass.SHA256) == "" {
        return key
    }
    return key + ":ass:" + strings.ToLower(strings.TrimSpace(ass.SHA256))
}
```

Quindi:

- **`localized_render_reuse`** è la cache fisica: sopravvive alla run, idrata i
  byte dall'object store se il file locale è sparito (`WithRenderReuseDir`,
  CR-14), e registra l'identità Drive per non ricaricare 400 MB.
- **`localizedRenderCoalesceKey`** è solo la chiave della `map` in-process che
  raggruppa le scene della stessa run.

Non sono la stessa cosa e non vanno unificate.

### 2.4 L'unica domanda residua (misura, non codice)

`RenderReuseKey` include il fingerprint del piano. Se il fingerprint include la
lingua anche quando i sottotitoli non sono bruciati, due lingue rifarebbero lo
stesso render. Non è un difetto della chiave del coalescer: è una proprietà di
`LocalizedClipPlan.Fingerprint`. Va misurata, non dedotta:

```bash
cd refactored
# dopo due run della stessa clip in due lingue senza burn-in:
docker exec pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media \
  -c "SELECT fingerprint, local_path, created_at
      FROM localized_render_reuse ORDER BY created_at DESC LIMIT 10;"
```

Se compaiono due fingerprint per lo stesso contenuto senza sottotitoli, il
fingerprint del piano contiene la lingua; è una ottimizzazione futura,
separata, con la sua misura. Se ne compare uno, non c'è nulla da fare.

## 3. Cosa NON fare

- **Non** aggiungere una seconda cache cross-run. Esiste già
  `clip_render_cache`; una seconda tabella sarebbe la duplicazione che l'audit
  vuole eliminare.
- **Non** togliere `RunID` dalla chiave del coalescer: i gruppi vivono in
  memoria e due run concorrenti possono avere la stessa clip nella stessa
  lingua. Toglierlo rischia di far attendere una scena su un render di un'altra
  run, con callback e checkpoint sbagliati.
- **Non** rendere globale la cache senza autorizzazione per workspace:
  `media_assets` è per workspace e `Get`/`GetByRender` fanno join su
  `media_assets` con `lifecycle_state = 'ACTIVE'`; un accesso cross-tenant non è
  un problema di chiave, è un problema di autorizzazione e va risolto a monte.
- **Non** eliminare `SkipDrivePublication` dalla chiave senza prima dimostrare
  che due membri con valori diversi ricevono lo stesso artifact: quella flag
  decide se il render viene pubblicato su Drive, e il coalescer fa fan-out di
  **un** risultato a tutti i membri.

## 4. Test di accettazione (rivisti)

| Test | Risultato richiesto | Stato |
|---|---|---|
| `localizedRenderCoalesceKey` non è usata da nessuna cache persistente | `rg` mostra un solo call site (mappa in-process) | **PASS** |
| `clip_render_cache` ha una chiave destination-independent | DDL con `render_fingerprint` + indice | **PASS** |
| `GetByRender` è chiamata dal percorso di render | `worker_phases.go:311` | **PASS** |
| Esiste una cache fisica per i render localizzati | `localized_render_reuse` + `WithRenderReuseCache` | **PASS** |
| La cache idrata i byte quando il file locale manca | `WithRenderReuseDir` (CR-14) | **PASS** |
| Destinazione diversa, stessi byte | records Drive riusati senza upload | **PASS per costruzione** (`RecordDriveIdentity`) |
| Lingua senza sottotitoli non duplica il render | query su `localized_render_reuse` | **DA MISURARE** (ottimizzazione separata) |
| Run diversa, stesso contenuto | nessuna collisione di callback | coperto da `RunID` nella chiave in-process |

## 5. Comandi di verifica

```bash
cd refactored

# La chiave resta in-process
rg -n 'localizedRenderCoalesceKey' internal --glob '*.go'

# La cache ha due identità
rg -n 'render_fingerprint|GetByRender' \
  internal/platform/postgres/cliprender/render_cache.go \
  internal/capabilities/cliprender/worker_phases.go \
  internal/capabilities/cliprender/worker_completion.go

# Test esistenti del riuso
go test ./internal/capabilities/cliprender/ -run 'Test.*Reuse|Test.*RenderFingerprint|Test.*LightLeak' -count=1 -v
go test ./internal/capabilities/scripts/ -run 'Test.*Coalesce' -count=1 -v
```

## 6. Rischi e rollback

- **Rischio:** si assume che `Localize` passi dal worker e si chiude il ticket
  senza la query di §2.3. Mitigazione: la query è il criterio, non il codice.
- **Rischio:** si aggiunge una cache "cross-run" che duplica
  `clip_render_cache`. Mitigazione: questo ticket non autorizza nuove tabelle.
- **Rollback:** nessuna modifica di codice prevista; se in futuro si tocca
  l'adapter, il rollback è il ripristino dell'adapter precedente.

## 7. Dipendenze

- Nessuna: il ticket si chiude senza modifiche.
- La domanda residua del §2.4 (lingua nel fingerprint senza sottotitoli)
  appartiene a una misura futura, non a questo ticket.

## 8. Conclusione

L'audit proponeva di separare tre identità. Il codice le ha già separate:

| Identità | Dove vive |
|---|---|
| Contenuto (piano + ASS) | `localized_render_reuse.fingerprint`, `clip_render_cache.render_fingerprint` |
| Esecuzione (run, scena) | `localizedRenderCoalesceKey` + `RunID` nella `map` in-process |
| Consegna (Drive, destinazione) | `RenderDriveIdentity`, `clip_render_cache.fingerprint` |

Nessuna riga di codice da cambiare. Il rischio di una "seconda cache" era
reale: sarebbe stata la duplicazione che l'audit voleva eliminare.
