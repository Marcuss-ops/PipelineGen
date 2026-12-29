# P0-03 — Watermark commerciali, qualità asset, pertinenza e `gap_repair`

**Stato:** APERTO  
**Priorità:** P0 (critico — watermark Alamy sul volto di Costanzo e immagini fuori contesto)  
**Repository:** `refactored/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

- **`[00:08]` — Watermark Alamy su Maurizio Costanzo (`entity-image-3511`):** è stato riusato dal catalogo persistito/Drive tra R44, R47, R56 e R61 (`scene-01` `6318–8819 ms`, `scene-06` `494953–497454 ms`) con watermark commerciali visibili!
- **`[00:44–00:48]` — Copertina SPY** (`scene-01-venezia-1989-image-1`, `43592–48592 ms`): copertina scandalistica con titoli e volti potenzialmente estranei.
- **`[01:24–01:26]` — Ritaglio giornalistico minuscolo** (`scene-01-venezia-1989-image-2`, `82184–87184 ms`): testo illeggibile senza data né fonte.
- **`[08:48–08:50]` — Grafico ascolti TV illeggibile:** **nota fattuale importante:** in R61 **non esiste alcun overlay `chart`**! A quel timestamp (`526509–531509 ms`) c'è `scene-06-una-cronologia:gap-repair:01` (`image`, asset `4960a6f1…`), cioè **una immagine scaricata dal web inserita da `gap_repair`**. È un difetto di **asset discovery/gating**, non del chart generator.
- **`[10:24–10:26]` — Foto uomo senza contesto** (`image-soft-yaw-glow__scene-06-una-cronologia-image`, `622688–627688 ms`, asset `0ff18be9…`).
- **`[03:20–03:28]` e `[06:30–06:34]` — Foto bassa risoluzione ingrandite eccessivamente** (`web_rect_stack_fan`, `web_card_flip_y`).

---

## 2. Causa radice nel codice (file per file)

1. **`refactored/internal/capabilities/scripts/vidrush/entity_image_filter.go` (righe 173–187)**  
   `personImageCandidateHasWatermarkSignal` cerca **solo** le stringhe letterali `"watermark"`, `"watermarked"` e `"agency-preview"`. **Non** blocca i domini delle agenzie stock commerciali (`alamy.com`, `c7.alamy.com`, `c8.alamy.com`, `gettyimages.`, `shutterstock.`, `istockphoto.`, `dreamstime.`, `123rf.`, `depositphotos.`, `corbis`, `agefotostock.`, `bridgemanimages.`, `rexfeatures.`, `splashnews.`, `backgrid.`, `imago-images.`, `panoramic-images`, `mauritius-images`, `abacausa`, `sipa`, `keystones`, `age-foto`, `akg-images`). Un URL `c8.alamy.com/comp/...jpg` passa pulito!

2. **`refactored/internal/capabilities/scripts/vidrush/image_semantic_gate.go` (righe 178–285)**  
   - `filterInternetImageCandidates` (righe 178–198) **non** chiama `personImageCandidateHasWatermarkSignal` né alcun controllo sui domini stock per le immagini contestuali generiche.
   - `filterContextImageCandidates` (righe 205–227, introdotto in `acff1a685`) usa una soglia lessicale minima (`termSetsOverlap` = **1 solo termine ≥ 4 caratteri in comune** tra query e URL). Una singola parola come `"maria"` o `"roma"` o `"ascolti"` o `"televisione"` basta ad ammettere una copertina di SPY, un grafico TV illeggibile o uno screenshot qualsiasi.
   - Non esiste nessun controllo pixel-level / metadata su:
     - watermark testuali/pattern ripetuti (se il VLM è `optional`/off, il catalogo persistito resta accettato per sempre);
     - fattore di upscale (`rendered_w / source_w` > 1.5);
     - densità di testo/UI/grafici (screenshot, PDF, pagine di giornale minuscole, infografiche non richieste).

3. **Catalogo persistito (`entity_image_catalog_candidates` / `entity_image_catalog_materializations`)**  
   Una volta che `entity-image-3511` è stato materializzato su Drive e salvato nel catalogo come riusabile, ogni run successivo (R44, R47, R49, R50, R56, R61) continua a servirlo automaticamente senza ri-verificare il dominio sorgente o i watermark!

4. **`refactored/internal/capabilities/scripts/overlayplan/gap_repair.go`**  
   Seleziona immagini residui dal pool per chiudere il gap di `max_gap` (`25000 ms`) senza imporre una barra di qualità/pertinenza più stretta (motivo per cui è finito un grafico TV illeggibile a `08:48` pur di riempire il buco).

---

## 3. Soluzione strutturale completa (codice)

### A. Unico owner watermark/stock-domain per **tutte** le immagini
Estrarre in `refactored/internal/capabilities/scripts/vidrush/image_semantic_gate.go` (o `adapters/imagegate`) la funzione condivisa:
```go
func HasCommercialWatermarkSignal(candidate scriptpkg.SegmentAssetCandidate) (bool, string)
```
che controlla:
1. Host/subdomain/path di `SourceURL`, `PreviewURL`, `SourcePageURL` contro la denylist stock (es. `alamy`, `gettyimages`, `shutterstock`, `istockphoto`, `dreamstime`, `123rf`, `depositphotos`, `imago-images`, `agefotostock`, `bridgemanimages`, `rexfeatures`, `splashnews`, `backgrid`, `akg-images`, `corbis`).
2. Segnali espliciti esistenti (`watermark`, `watermarked`, `agency-preview`, `comp/`, `_wm`, `-preview`, `stock-photo`).
3. Verdict VLM quando disponibile (prompt esplicito: *"rispondi `watermark=true` se compaiono loghi/testi semitrasparenti ripetuti di agenzie come Alamy, Getty, Shutterstock, iStock"*).

Applicare `HasCommercialWatermarkSignal` in **tre** punti obbligatori:
1. `evaluatePersonImageCandidate` (`entity_image_filter.go:105`);
2. `filterInternetImageCandidates` (`image_semantic_gate.go:178`) → copre automaticamente **tutte** le foto contestuali e `gap_repair`;
3. **Lookup/reuse del catalogo** (`entity_image_resolver.go`): anche un asset già materializzato viene escluso/ritirato (`status='retired'`) se la sua provenance viola la denylist stock.

### B. Ritirare subito `entity-image-3511` dal catalogo
Eseguire una migrazione/audit idempotente (o script CLI in `refactored/cmd/maintenance/`) che:
- scansiona `entity_image_catalog_candidates` e `entity_image_catalog_materializations` contro `HasCommercialWatermarkSignal`;
- marca `status='retired'` e `quality_reason='commercial_watermark_source'` per `entity-image-3511` (e ogni altro hit stock), forzando la ri-selezione di un ritratto pulito (es. Wikimedia Commons / fonte editoriale verificata senza watermark).

### C. Rafforzare `filterContextImageCandidates` (`image_semantic_gate.go:205`)
- Richiedere almeno **2 termini distinti** della query (oppure 1 termine entità esatta + verifica VLM) quando `len(queryTerms) >= 2`.
- Escludere copertine tabloid/scandalistiche e keyword non documentaristiche quando non richieste (`gossip`, `spy`, `copertina`, `locandina`, `ascolti-tv`, `tabella`, `grafico`, `chart`, `infografica`).
- Bloccare immagini che falliscono il floor tecnico/risoluzione **rispetto alla dimensione di render**: se una foto è `width < 640 || height < 480` o se il fattore di ingrandimento supera `1.5x`, scartarla (o limitarla a un riquadro coerente con la risoluzione nativa, mai fullscreen).
- Per `gap_repair.go`: ammettere solo asset già marcati `verified` + `accepted` con punteggio minimo di pertinenza e **nessun** riutilizzo di immagini già rifiutate per bassa qualità/testo illeggibile. Se il buco non può essere chiuso da un'immagine pulita, chiuderlo con una `text_phrase` sobria (o lasciare respirare la scena) invece di un grafico illeggibile.

---

## 4. Test richiesti (fail-before / pass-after)

1. `image_semantic_gate_test.go`:
   - URL `https://c8.alamy.com/comp/ABC123/maurizio-costanzo.jpg` → rifiutato sia come `PERSON` sia come `contextCandidate`.
   - URL con solo parola `"maria"` in comune e nessun altro match → rifiutato quando `len(queryTerms) >= 2`.
   - Immagine `320x240` per slot `1340x760` → rifiutata per `upscale_exceeded`.
   - Immagine `https://upload.wikimedia.org/wikipedia/commons/.../Maria_De_Filippi_a_Sanremo_2009.jpg` → accettata.
2. `entity_image_resolver_test.go`:
   - Asset già cached/materializzato con `source_url` Alamy → non riusato e segnato non idoneo.
3. Audit catalogo live: verifica zero `status='active'` con domini stock.

## 5. Criteri di accettazione

- Zero watermark Alamy/Getty/Shutterstock/iStock sul video (in particolare su Costanzo a `00:08`).
- Nessun grafico illeggibile inserito da `gap_repair` (`08:48`).
- Nessuna copertina scandalistica estranea (`00:44`) né foto bassa risoluzione ingrandita (`03:20`, `06:30`).
- Eventuali grafici reali usano **solo** il vero renderer `chart` con dati strutturati e ≤ 2–3 serie leggibili su smartphone (mai screenshot web).

## Aggiornamento R73

R73 ha confermato che il catalogo può reintrodurre asset accettati con la vecchia regola VLM-off: `candidate_id=3511`, `person:maurizio-costanzo`, URL `c8.alamy.com`, SHA `dc363da01011090a53ed80ab9e64b3f9d520a4d9ec4a9b76931221a93ca2f3ef`, `semantic_status=accepted`, `quality_reason="deterministic identity verification confirmed (vlm disabled)"`.

Nel working tree è stato aggiunto un rifiuto dei domini stock commerciali in `evaluatePersonImageCandidate` (`entity_image_filter.go`) e nel replay delle righe catalogo (`projectEntityImageCatalogCandidate` in `entity_image_catalog.go`). Il test mirato Alamy passa localmente. Il fix non è ancora deployato e la migrazione/ritiro live dell’asset resta aperta; ticket non chiudibile finché il piano runtime non mostra zero asset provenienti da tali domini e viene controllato visivamente.
