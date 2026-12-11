# 16 — ClipRender: unificare registri sottotitoli, riuso bundle video+sidecar in delivery e confini stili cross-repo

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina divergenze tipografiche reali, elimina ri-render GPU inutili in modalità `sidecar` e chiude sovrapposizioni stili/template)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #23, #25, #26 + audit §5, §5.1, §9)  
**Repo & Revisioni verificate:**
- `PipelineGen` (`refactored/`): `027a1a03bb`
- `ChrononPlugin`: `6d9c98ecc3`
- `ChrononTemplate`: `3fb00bad81`  
**File esatti:**
- `refactored/internal/capabilities/assets/texttracks/ass_materializer.go` (righe 70–143)
- `refactored/internal/kernel/script/output_spec.go` (righe 452–600)
- `refactored/internal/capabilities/cliprender/request.go` (riga 227)
- `refactored/internal/kernel/media/render_cache.go` (righe 30–65)
- `refactored/internal/capabilities/cliprender/worker_phases.go` (righe 284–433)
- `refactored/internal/capabilities/cliprender/worker_completion.go` (righe 284–322)
- `ChrononPlugin/plugins/socials/`, `ChrononPlugin/plugins/maps/`
- `ChrononTemplate/include/chronontemplate/web/`, `ChrononTemplate/catalog/`  
**Stato:** `APERTO`

---

## 1. Sintomo & spreco misurato

### Parte A — Doppio registro preset sottotitoli GIÀ DIVERGENTE nei numeri (§5)
In `PipelineGen` esistono **due tabelle preset separate** per gli stessi nomi di stile sottotitoli, e **i valori in pixel già non coincidono** tra ASS bruciati (`texttracks`) e proiezione/validazione (`kernel/script`):

| Preset | `texttracks/ass_materializer.go:79-99` (`defaultFontPresets`) | `kernel/script/output_spec.go:456-472` (`canonicalSubtitlePresets`) |
|---|---|---|
| `montserrat` | FontSize **58**, Bold 1, Outline 4.0, Shadow 3, MarginV 36 | FontSizePX **54** |
| `impact` | FontSize **62**, Bold 0, Outline 4.0, Shadow 3, MarginV 36 | FontSizePX **58** |
| `anton` | FontSize **60**, Bold 0, Outline 4.0, Shadow 3, MarginV 36 | FontSizePX **56** |
| `bebas` | FontSize **64**, Bold 0, Outline 4.0, Shadow 3, MarginV 36 | FontSizePX **60** |
| `roboto` | FontSize **56**, Bold 1, Outline 3.5, Shadow 3, MarginV 36 | FontSizePX **52** |
| `oswald` | FontSize **58** | **ASSENTE** |
| `poppins` | FontSize **58**, Shadow 6 | **ASSENTE** |
| `subs-young*` | matching per substring (`strings.Contains`) | chiave esatta di mappa |

Inoltre `cliprender/request.go:227` ha una terza costante hardcoded (`58 px`).

### Parte B — Ri-render GPU completo per consegnare un video con sottotitoli `sidecar` (§5.1)
In `worker_phases.go:300-302`, `tryRenderReuse()` rifiuta esplicitamente tutte le richieste con `SubtitlesModeSidecar`:
```go
if req.Subtitles != nil && req.Subtitles.Enabled && req.Subtitles.Mode == SubtitlesModeSidecar {
    return nil, false, nil
}
```
Se lo stesso video certificato deve essere consegnato a una **seconda destinazione** con sottotitoli sidecar (`.ass`), il sistema non riusa il render GPU già certificato e **rifà l'intero render GPU Chronon3d da zero** solo per ripubblicare MP4 + ASS nella nuova cartella!

### Parte C — Confini stili e duplicazione pack tra `PipelineGen`, `ChrononPlugin` e `ChrononTemplate` (§9)
1. **3 copie fisiche del catalogo motion** (`ChrononTemplate/catalog/motion_catalog.v1.json` → `chronontemplate_catalog.v1.json` → `RenderingGen/.../chronontemplate_catalog.v1.json` + proiezioni `PipelineGen`).
2. **Sovrapposizione pack mappe e social tra `ChrononTemplate` e `ChrononPlugin`**: entrambi implementano `territory_tactical_fill`, i 6 `editorial_*` map styles (e duplicano 7,6 MB di GeoJSON in `ChrononTemplate/catalog/italy_admin/`), e entrambi implementano card social X/Reddit/YouTube (`ChrononPlugin/plugins/socials/` vs `ChrononTemplate/WebElements.hpp` + `DocumentaryEvidence.hpp`).
3. **Monoliti C++ in `ChrononTemplate`** (`BackgroundPack.cpp` 1.324 LOC, `EditorialMapPack.cpp` 1.212 LOC, `MultiImagePack.cpp` 1.106 LOC, `WebShotsRebuildPack.cpp` 1.023 LOC) con parser hex/colore duplicati.

---

## 2. Evidenza verificata nel codice

- **Registri sottotitoli:** `internal/capabilities/assets/texttracks/ass_materializer.go:79-143` vs `internal/kernel/script/output_spec.go:456-505` vs `internal/capabilities/cliprender/request.go:227`.
- **Esclusione `sidecar` in `tryRenderReuse`:** `internal/capabilities/cliprender/worker_phases.go:296-302`; `RenderCacheRecord` in `internal/kernel/media/render_cache.go:31-64` non ha campi per gli artifact sidecar (`SubtitleAssetID`, `SubtitleSHA256`, `SubtitleStorageKey`, `SubtitleArtifactURL`, `SubtitleStyleID`, `Sidecars`), e `cacheCompletedRender` (`worker_completion.go:284-322`) non riceve né salva `subtitles *SubtitleArtifact`!
- **Cataloghi & pack cross-repo:** `ChrononTemplate/catalog/` (24 file JSON + 7,6 MB GeoJSON); `ChrononPlugin/plugins/socials/include/chrononplugin/socials/social_showcase.hpp:32-108` vs `ChrononTemplate/include/chronontemplate/web/WebElements.hpp`; `ChrononTemplate/TICKET-CT-CLEANUP-2026-11-22.md`.

---

## 3. Causa radice

1. Il registro tipografico dei sottotitoli è stato duplicato tra `kernel/script` e `capabilities/assets/texttracks` invece di avere un unico SSOT nel kernel.
2. `RenderCacheRecord` è stato modellato solo attorno al singolo artifact video MP4, dimenticando che un output `sidecar` è un **bundle certificato** `{video MP4, subtitle ASS, eventuali altri sidecar}`.
3. L'evoluzione incrementale di `ChrononPlugin` e `ChrononTemplate` ha generato due implementazioni parallele per mappe editoriali/tattiche e card social.

---

## 4. Procedura completa di risoluzione passo per passo

### Parte A — Unificare i registri sottotitoli in un solo SSOT nel kernel (`PipelineGen`)

1. Creare `internal/kernel/media/subtitle_presets.go` (accessibile sia da `internal/kernel/script` sia da `internal/capabilities/assets/texttracks` e `internal/capabilities/cliprender` senza violare `archcheck`):
   ```go
   package media

   type CanonicalSubtitlePreset struct {
       ID         string
       Aliases    []string
       FontName   string
       FontSizePX int
       Bold       int
       Outline    float64
       Shadow     int
       MarginV    int
       Alignment  int    // ASS alignment (2=bottom_center, 5=middle_center)
       Position   string // "bottom_center" | "middle_center"
   }
   ```
2. **Riconciliare esplicitamente le divergenze** (`58` vs `54`, `62` vs `58`, `60` vs `56`, `64` vs `60`, `56` vs `52`) decidendo **una sola cifra** per preset (verificare i golden test in `ass_content_test.go` e `subtitle_presets_test.go` — preservare i valori `subs-young*` già allineati: `54/58/52/54`, e aggiungere `oswald` e `poppins` al catalogo unificato).
3. Sostituire:
   - `defaultFontPresets` + `ResolveFontPreset` in `ass_materializer.go:79-143` con un wrapper sottile sopra `kernelmedia.ResolveSubtitlePreset(styleID)` (mantenendo il matching deterministico most-specific-first per `young-pop`, `young-clean`, `young-center`, `young` e alias legacy);
   - `canonicalSubtitlePresets` + `IsValidSubtitlePreset` + `ResolveSubtitleStyle` in `kernel/script/output_spec.go:456-505` con lookup diretto su `kernelmedia.LookupCanonicalSubtitlePreset(id)`;
   - la costante `58` in `cliprender/request.go:227` con `kernelmedia.DefaultSubtitlePreset().FontSizePX`.
4. Aggiungere un test di parità che assicuri che **ogni** preset canonico risolva esattamente lo stesso `FontName`, `FontSizePX` e `Position`/`Alignment` in `kernel/script`, `texttracks` e `cliprender`.

### Parte B — Rendere riutilizzabile il bundle `{video MP4, subtitle ASS, sidecars}` in `tryRenderReuse` (`PipelineGen`)

**Attenzione:** NON basta rimuovere l'`if` alle righe 300–302 di `worker_phases.go` (si perderebbe l'ASS nella nuova destinazione!). Seguire tutti e 5 gli step:

1. **Estendere `RenderCacheRecord` (`internal/kernel/media/render_cache.go:31-64`)** e la relativa tabella/colonna JSON nel repository cache PostgreSQL/SQLite (migrazione additiva nullable `sidecars_json TEXT DEFAULT ''`):
   ```go
   type CachedSidecarArtifact struct {
       Kind        string `json:"kind"`         // es. "subtitle_ass"
       Format      string `json:"format"`       // es. "ass"
       Language    string `json:"language"`
       StyleID     string `json:"style_id"`
       SHA256      string `json:"sha256"`
       SizeBytes   int64  `json:"size_bytes"`
       StorageKey  string `json:"storage_key,omitempty"`
       ArtifactURL string `json:"artifact_url,omitempty"`
       LocalPath   string `json:"local_path,omitempty"` // solo fallback; preferire StorageKey/Objectstore!
   }
   ```
   Aggiungere `Sidecars []CachedSidecarArtifact` a `RenderCacheRecord`.
2. **Garantire durabilità dell'ASS in Objectstore al momento della pubblicazione (`cliprender_publisher_async.go` / `worker_completion.go`):**
   - Quando `req.Subtitles != nil && req.Subtitles.Enabled && req.Subtitles.Mode == SubtitlesModeSidecar`, caricare i byte dell'ASS certificato nell'Objectstore (o conservare `StorageKey`/`ArtifactURL` + `SHA256` + `SizeBytes` + `StyleID` + `Language`).
   - Passare `subtitles *SubtitleArtifact` a `cacheCompletedRender` (`worker_completion.go:284`) e popolare `rec.Sidecars`.
3. **Abilitare `tryRenderReuse` per `sidecar` (`worker_phases.go:296-402`):**
   - Rimuovere il blocco `if req.Subtitles.Mode == SubtitlesModeSidecar { return nil, false, nil }`.
   - Se la richiesta vuole `SubtitlesModeSidecar`:
     - verificare che `rec.Sidecars` contenga un entry `subtitle_ass` con `Language == req.Subtitles.Language`, `StyleID == req.Subtitles.StyleID`, `SHA256 != ""` e un locator recuperabile (`StorageKey`/`ArtifactURL` o `LocalPath` verificato con `ReadValidateAndHashASS` del [ticket 04](04-subtitle-ass-cache-invalidation-and-single-read.md)).
     - Se manca o i byte non sono più disponibili → **fallback sicuro** a render/materializzazione (non pubblicare un video senza il suo ASS!).
     - Se il bundle è completo e integro → passare **sia** l'artifact video **sia** il `SubtitleArtifact` certificato a `w.publisher.Publish(ctx, RenderPublishInput{..., Subtitles: reusedSubtitles})` così la nuova cartella Drive/destinazione riceve **sia MP4 sia ASS** senza toccare la GPU!
     - Salvare `recB.Sidecars = rec.Sidecars` nella nuova entry di cache per la destinazione B.

### Parte C — Compattare la proiezione degli stili e i confini cross-repo (§9)

Applicare la divisione netta dei proprietari (senza creare un nuovo microservizio per gli stili!):
| Responsabilità | Unico proprietario |
|---|---|
| Scelta dello stile editoriale e validazione payload | `PipelineGen` (catalogo Go + JSON generati) |
| Ricette grafiche specialistiche (mappe native, social, evidence, effects) | `ChrononPlugin` / `ChrononTemplate` (senza duplicare tra i due!) |
| Movimento e curve | `ChrononMotion3D` |
| Lowering del piano runtime | `RenderingGen` |
| Rasterizzazione e composizione GPU | `Chronon3d` |

Azioni concrete:
1. **Un solo proprietario per mappe tattiche/editoriali:** mantenere il renderer dinamico nativo ufficiale in `ChrononPlugin/plugins/maps`, ritirando i duplicati GeoJSON (`7,6 MB`) e i pack mappe obsoleti da `ChrononTemplate` solo dopo verifica che nessun consumer C++/Go importi `ChrononTemplate/EditorialMapPack` o `TacticalFillPack` come percorso live.
2. **Un solo proprietario per social cards:** scegliere `ChrononTemplate` (`WebElements.hpp` + `DocumentaryEvidence.hpp`, già integrato con `chronon3d::resolve_text_range_geometry`) oppure `ChrononPlugin/plugins/socials` come unico autore di RenderPlan V3 social e deprecare l'altro.
3. **Catalogo motion 3-copy:** automatizzare la sincronizzazione con un solo generatore (`make sync-motion-catalog`) mantenendo il gate `percheck_overlay_catalog_parity` fail-closed.
4. **De-duplicare gli helper colore/hex nei 4 monoliti di `ChrononTemplate`** (`TICKET-CT-PACKS-HELPER-DEDUP-2026-11-22.md`) estraendo un solo `ColorParse.hpp` in `chronontemplate/core/`.

### Passo 5 — Cosa NON fare

- **NON** creare un microservizio separato per gli stili.
- **NON** rimuovere il guard `sidecar` in `tryRenderReuse` prima che `RenderCacheRecord` e `w.publisher.Publish` trasportino e certifichino davvero l'ASS sidecar!
- **NON** duplicare in Go template grafici C++ già presenti in `ChrononTemplate` / `ChrononPlugin`.

---

## 5. Piano di test e comandi di verifica esatti

### Test da aggiungere (`PipelineGen`)
1. `internal/kernel/media/subtitle_presets_test.go`: parità 100% tra `kernel/media`, `kernel/script.ResolveSubtitleStyle` e `texttracks.ResolveFontPreset` per ogni preset canonico.
2. `internal/capabilities/cliprender/render_reuse_test.go`:
   - `TestTryRenderReuse_SidecarRepublishesVideoAndASSWithoutGPU`: destinazione A renderizza e popola `RenderCacheRecord.Sidecars`; destinazione B chiama `tryRenderReuse` → `renderer.Submit` chiamato **0 volte**, `publisher.Publish` riceve sia MP4 (stesso SHA) sia ASS (stesso SHA), nuova cache row B contiene `Sidecars`.
   - `TestTryRenderReuse_SidecarFallsBackWhenASSMissingFromCacheRecord`: record legacy con `Sidecars` vuoto su richiesta `sidecar` → ritorna `(nil, false, nil)` (fallback sicuro, mai video senza ASS).

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v \
  ./internal/kernel/media/... \
  ./internal/kernel/script/... \
  ./internal/capabilities/assets/texttracks/... \
  ./internal/capabilities/cliprender/...
make verify-arch

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/ChrononTemplate
cmake --preset release-fast && cmake --build --preset release-fast && ctest --preset release-fast
```

---

## 6. Criteri di accettazione

- [ ] Esiste **un solo** registro canonico dei preset sottotitoli in `internal/kernel/media/subtitle_presets.go`; zero tabelle duplicate divergenti in `texttracks` e `kernel/script`.
- [ ] `tryRenderReuse` riutilizza il bundle `{video MP4, subtitle ASS}` in modalità `sidecar` con **0 chiamate GPU** e ripubblica entrambi gli artifact certificati nella nuova destinazione.
- [ ] Record cache legacy privi di `Sidecars` degradano in modo sicuro senza perdere l'ASS.
- [ ] Piano di proprietà unica mappe/social tra `ChrononPlugin` e `ChrononTemplate` applicato + `percheck_overlay_catalog_parity` verde.

---

## 7. Rischi e rollback

- **Rischio:** unificare le dimensioni font (`58` vs `54` px) può variare leggermente il wrapping di qualche golden test ASS.  
  **Mitigazione:** confrontare i golden test esistenti (`ass_content_test.go`, `subtitle_presets_test.go`, `manifest_matt_damon_render_contract_test.go`) prima di scegliere il numero unico e verificare 1 clip visivo per preset.
- **Rollback:** i 3 blocchi (Parte A registri, Parte B sidecar reuse, Parte C confini C++) sono commit indipendenti e reversibili singolarmente; la migrazione `sidecars_json` è additiva nullable.
