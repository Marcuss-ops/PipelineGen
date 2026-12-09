# 06 — Preflight "falsi verdi": cinque classi d'errore scoperte solo dopo voiceover e overlay

**Data:** 2026-12-09
**Priorità:** P1 (ogni falso verde costa un render completo)
**Area:** `refactored/internal/capabilities/script/handler_preflight.go`,
`internal/capabilities/scripts/payloadcheck/payloadcheck.go`,
`internal/capabilities/scripts/finaljob/`
**Stato:** RISOLTO NEL WORKING TREE — 5/5 classi: binding stock solo su fragment preparato, frase ambigua, extradata non misurata fail-closed, capability probe con 422. Residuo: deploy.
**Evidenza:** `/api/script/preflight` ha risposto `ok: true` su payload poi
morti in `PUBLISHING_DOCUMENTS`:
`job_1796801609362458124_f53eadf1`,
`job_1796802234035220405_be5919a9`,
`job_1796802626196562381_2990fb25`.

---

## 1. Le cinque classi, una per una

| # | Classe | Stato oggi | Dove |
|---|---|---|---|
| 1 | Scena phrase-only con più visual phrase renderizzati | **APERTA**: errore solo a runtime | `final_job_phrase_clip.go:40-45` |
| 2 | `cliprender_*` passato in `stock_bindings` | **APERTA**: nessun controllo | `payloadcheck.go` (assente) |
| 3 | `SOURCE_CERTIFICATION_INCOMPATIBLE` (b_frame/extradata) | **PARZIALE**: il mismatch misurato è rifiuto, il non misurato è warning | `handler_preflight_extradata.go:30-44` |
| 4 | `REMOTE_CAPABILITY_MISSING` non verificato nel preflight | **APERTA**: `CheckFinalJobCapabilities` non è chiamato dalla rotta | `handler_preflight.go` |
| 5 | `stock_only` + `subtitles.enabled=true` che spegne i sottotitoli | **COPERTA**: warning esplicito | `handler_preflight.go`, test `TestScriptPreflightWarnsStockScenesAreCaptionFree` |

---

## 2. Classe 1 — phrase-only con più visual

Oggi il difetto emerge nel compilatore del final job:

```go
// refactored/internal/capabilities/scripts/finaljob/final_job_phrase_clip.go:40-45
if phrase != nil {
    return nil, 0, "", false, fmt.Errorf(
        "final_job phrase-only scene %q has multiple rendered phrase visuals", SceneID)
}
```

### Fix

1. Estrarre la selezione in una funzione pura e riusarla nel preflight:
   `func PhraseClipCandidate(items []capmodel.OverlayItem) (*capmodel.OverlayItem, error)`.
2. Nel preflight, quando `env.FinalJob` e una scena è phrase-only (nessun
   `stock_bindings`, nessun video base, `phrase_chain` presente), eseguire la
   stessa selezione e restituire **errore 422**:

```text
PHRASE_VISUAL_AMBIGUOUS: la scena "s3" è phrase-only ma ha 2 visual phrase
renderizzati (phrase-a, phrase-b). Tieni un solo phrase per scena oppure
aggiungi un video base (stock_bindings / folder_id pool).
```

3. Il preflight non deve richiedere il render: la lista degli overlay
   renderizzati è già nel payload/run plan (`rendered[]`). Se non è
   disponibile, il controllo va eseguito nel dry-run del piano, che vede gli
   stessi dati, e il suo errore va promosso nel report.

### Test

`TestPreflightRejectsAmbiguousPhraseOnlyScene` con due `rendered` phrase e
`final_job=true`; atteso 422 con `PHRASE_VISUAL_AMBIGUOUS`.

---

## 3. Classe 2 — `cliprender_*` dentro `stock_bindings`

Un asset `cliprender_*` è un frammento già preparato dal renderer: non è uno
stock sorgente. Metterlo in `stock_bindings` produce un errore tardi (o un
asset sbagliato).

### Fix

In `payloadcheck.itemErrors` (`payloadcheck.go:221` e seguenti), per ogni
`stock_bindings`:

```go
for _, bound := range item.Output.StockBindings {
    id := strings.TrimSpace(bound.AssetID)
    if strings.HasPrefix(strings.ToLower(id), "cliprender_") ||
        strings.EqualFold(strings.TrimSpace(bound.Kind), "prepared_video_fragment") {
        out = append(out, fmt.Sprintf(
            "%s: STOCK_BINDING_IS_PREPARED_FRAGMENT: %q è un frammento già preparato, "+
                "non uno stock sorgente. Usa un asset clip del catalogo o un folder_id di pool.",
            ref, id))
    }
}
```

Verificare che il campo `Kind` esista nel tipo di binding; se non esiste,
il prefisso `cliprender_` è sufficiente e va centralizzato in una costante
(`kernel/media.PreparedFragmentIDPrefix`) per non duplicare la stringa.

### Test

`TestPayloadcheckRejectsPreparedFragmentInStockBindings` con
`asset_id="cliprender_abc"`; atteso errore con il codice.

---

## 4. Classe 3 — extradata misurato vs non misurato

Il comportamento attuale è deliberato:

- `extradata_sha256` **misurato e diverso** dal canonico → rifiuto;
- `extradata_sha256` **assente** → warning, perché il final job misura i byte
  prima dell'assembly.

Il falso verde nasce quando il payload è `final_job=true` e il file è
realmente incompatibile: il warning non ferma nulla e l'errore arriva dopo il
render.

### Fix

1. In `stockExtradataVerdict`, aggiungere un parametro
   `strict bool` (vero per `final_job=true`):
   - assente + `strict` → **errore** `SOURCE_CERTIFICATION_UNMEASURED`, con la
     remedy già scritta (`admin ingest-stock-folder` / `index-drive-clip`).
2. Alternativa preferibile quando il media plane è raggiungibile: probe
   on-demand del file (via `media.ProbeFileWithKnownFrameCount`) e cache del
   risultato per `sha256`; se il probe conferma il canonico → verde, se
   differisce → rifiuto. Il probe va fatto **una volta per file**, non per
   scena.
3. La decisione va presa **prima** del submit: il preflight è l'unico punto in
   cui l'operatore può ancora correggere il payload senza perdere il render.

### Test

- misurato canonico → nessun errore;
- misurato diverso → errore (già coperto);
- assente + `final_job=false` → warning;
- assente + `final_job=true` → errore (nuovo).

---

## 5. Classe 4 — capability remota non verificata

`CheckFinalJobCapabilities` esiste
(`internal/app/modules/script/remote_final_job.go:83`) ed è chiamata dal
runner a inizio pipeline (`runner/execution.go:224`), ma **non** da
`/api/script/preflight`.

### Fix

1. Aggiungere a `scriptapi.PreflightDeps` un campo
   `FinalJobCapability FinalJobCapabilityPreflighter` con l'interfaccia:

```go
type FinalJobCapabilityPreflighter interface {
    CheckFinalJobCapabilities(ctx context.Context, req GenerateRequest) error
}
```

2. In `wire_script.go`, passare `remoteFinalJob.CheckFinalJobCapabilities`
   (nil se il handoff non è cablato: in quel caso il preflight usa il
   fail-fast di #02).
3. In `buildPreflightReport`, se `env.FinalJob`, chiamare il checker e
   aggiungere l'errore al report con codice
   `REMOTE_CAPABILITY_MISSING` (lo stesso che l'operatore vedrebbe a metà
   pipeline).
4. Timeout breve (3 s) e degrado esplicito: se il Master non risponde, il
   preflight deve dire `unverified=true`, non verde.

### Test

`TestPreflightCallsFinalJobCapabilityChecker` con un fake che restituisce
errore; atteso 422 e codice identico a quello del runner.

---

## 6. Classe 5 — stock_only e sottotitoli

Già coperta da un warning. Due rifiniture:

1. Il warning deve comparire anche nel riepilogo finale di
   `submit-and-poll.sh` (oggi è nel corpo JSON, ma l'operatore vede solo il
   riassunto).
2. Se `subtitles.enabled=true` e **tutte** le scene sono stock, il warning va
   promosso a errore solo su richiesta esplicita
   (`output.render.subtitles.require_on_stock=true`), perché il renderer non
   può bruciare testo su stock: è una promessa impossibile, non un difetto.

---

## 7. Ordine di implementazione e verifica

1. Classe 2 (payloadcheck, nessuna dipendenza) — 1 giorno.
2. Classe 1 (estrazione funzione pura + preflight) — 1 giorno.
3. Classe 4 (port + wiring + test) — 1 giorno.
4. Classe 3 (strict + probe cache) — 2 giorni.
5. Classe 5 (solo rifiniture) — mezza giornata.

```bash
cd refactored
go test ./internal/capabilities/scripts/payloadcheck -count=1
go test ./internal/capabilities/script -run 'Preflight' -count=1
go test ./internal/capabilities/scripts/finaljob -run 'Phrase' -count=1
go test ./internal/app/wiring -run 'FinalJob' -count=1
```

Replay dei tre payload che hanno fallito: tutti devono essere rifiutati con il
codice specifico **prima** del submit.

---

## 8. Criteri di accettazione

- [ ] `ok:true` implica che nessuna delle 5 classi è presente.
- [ ] Ogni rifiuto nomina il campo, la scena e la remedy.
- [ ] Il codice d'errore del preflight è lo stesso del runtime.
- [ ] Nessun controllo richiede un render per essere eseguito.
- [ ] I tre job di evidenza vengono rifiutati al submit, non a metà pipeline.

## 9. Rischi

- **Rischio:** troppi rifiuti su payload legacy. **Mitigazione:** il nuovo
  `strict` si applica solo a `final_job=true`; i payload non-final restano
  invariati.
- **Rischio:** il probe on-demand rallenta il preflight. **Mitigazione:**
  cache per SHA-256 e timeout per file; in assenza di cache si torna al
  rifiuto esplicito, mai al verde.
