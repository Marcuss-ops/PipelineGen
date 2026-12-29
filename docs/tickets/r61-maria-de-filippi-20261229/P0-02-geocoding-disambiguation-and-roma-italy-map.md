# P0-02 — Disambiguazione geografica, bug `Roma → intera Italia` ed etichette mappe

**Stato:** APERTO  
**Priorità:** P0 (critico — errore geografico evidente a schermo)  
**Repository:** `refactored/`, `ChrononPlugin/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

1. **`[03:10–03:18]` — `static__pavia__map__01` (`189564–197565 ms`) mostra Pavia, Iloilo (Filippine):**  
   **Chiarimento fattuale:** in questo caso il geocoder **non** ha sbagliato spontaneamente — il testo leaked della scena 2 diceva letteralmente *«Pavia, Iloilo nelle Filippine»* (e `detected_entities` ha estratto `Pavia`, `Iloilo`, `Filippine` nella scena 2). Il problema strutturale è duplice:
   - le note tecniche del canary sono entrate in narrazione e nel pipeline mappe (risolto in [P0-01](P0-01-prompt-leak-and-editorial-separation.md));
   - non esiste un controllo di coerenza geografica a livello documento che segnali quando un pin omonimo salta da un paese all'altro senza giustificazione narrativa reale.

2. **`[08:22–08:28]` — `static__roma__map__02` (`500161–508162 ms`) evidenzia l'intera Italia con l'etichetta «Roma»:**  
   **Questo è un bug reale di codice confermato al 100%!** `Roma` è correttamente risolta come `wd:Q220` (città), ma il producer forza `country_feature = "Italy"` su qualsiasi pin che cada dentro il catalogo ADM3 italiano.

3. **`[01:30–01:36]` — `static__lombardia__map__01` (`88244–96245 ms`) ha etichette miste italiano/inglese e contrasto debole.**

---

## 2. Causa radice nel codice (file per file)

1. **`refactored/internal/capabilities/scripts/overlayplan/overlay_plan_v2_map_items.go` (righe 255–265)**
   ```go
   if len(item.Map.Pins) > 0 {
       pin := item.Map.Pins[0]
       input.TerritoryScope = pin.Scope
       if feature, ok := capabilityoverlay.ResolveMapTerritoryFeature(
           capabilityoverlay.MapTerritoryCatalogDir(), pin.Latitude, pin.Longitude,
       ); ok {
           input.TerritoryFeature = feature
           if input.CountryFeature == "" {
               input.CountryFeature = "Italy"
           }
       }
   }
   ```
   Per qualunque pin italiano (anche `scope: "city"` come **Roma**), imposta automaticamente `input.CountryFeature = "Italy"`!

2. **`refactored/internal/capabilities/scripts/renderqueue/render_queue_map_composition.go` (righe 467–473)**  
   Identica fallback nascosta:
   ```go
   } else if territoryFeature != "" {
       // The shipped ADM3 source contains Italian municipalities only. A
       // successful point-in-polygon match therefore grounds this country.
       countryFeature = "Italy"
   }
   ```
   La stessa promozione indebita `city → country_feature="Italy"` è duplicata in **due** file!

3. **`refactored/internal/capabilities/overlays/map_composition.go` (righe 52–54 e 233–235)**
   ```go
   if (id == "continental_atlas" || id == "historic_location_timeline") && strings.TrimSpace(input.CountryFeature) == "" {
       return fmt.Errorf("map_animation %q requires country_feature in map_presentation or a grounded Italian pin", id)
   }
   ```
   Così composizioni pensate per **nazioni** (`continental_atlas`, `historic_location_timeline`) diventano eleggibili anche per una singola **città** come Roma, evidenziando l'intero poligono dell'Italia al posto del comune/punto di Roma.

4. **`ChrononPlugin/plugins/maps/src/editorial_map_pack_geo.cpp` (righe 215–226 e 230–280)**  
   `normalized_place_key` converte `italia → italy`, `lombardy → lombardia`, ecc. solo per il *matching* interno della geometria, ma le etichette rese sul frame possono ancora derivare dalla proprietà inglese (`ADMIN`/`NAME`) o da `shapeName` senza unificare la lingua a `plan.Language` (`it`).

5. **`refactored/internal/capabilities/overlays/map_territory.go` (righe 29–42)**  
   `MapTerritoryFeatureScopeCompatible` esiste già e limita correttamente `territory_feature` a `city | locality | town | municipality`, ma **non** esiste l'inverso `MapCountryFeatureScopeCompatible(scope)` per impedire che una città/regione popoli `country_feature`.

---

## 3. Soluzione strutturale completa (codice)

### A. Introdurre un solo owner per compatibilità scope → `country_feature`
In `refactored/internal/capabilities/overlays/map_territory.go`:
```go
func MapCountryFeatureScopeCompatible(scope string) bool {
    switch strings.ToLower(strings.TrimSpace(scope)) {
    case "country", "nation", "continent":
        return true
    default:
        return false
    }
}
```

### B. Rimuovere la promozione `city → "Italy"` nei due producer
- In `refactored/internal/capabilities/scripts/overlayplan/overlay_plan_v2_map_items.go` (righe 255–265)
- In `refactored/internal/capabilities/scripts/renderqueue/render_queue_map_composition.go` (righe 467–473)

Popolare `CountryFeature = "Italy"` **solo** quando `capabilityoverlay.MapCountryFeatureScopeCompatible(pin.Scope)` è `true` (oppure quando il caller passa esplicitamente un `country_feature` in una mappa di livello nazione). Per `scope: "city"` (Roma, Venezia, Pavia, Milano), `CountryFeature` resta vuoto e vengono ammesse **solo** composizioni city/pin o ADM3 (`territory_glow_reveal`, base flyover con zoom città e pin etichettato).

### C. Rafforzare `mapCompositionWireDataCompatible` (`map_composition.go:233`)
- Controllare esplicitamente `MapCountryFeatureScopeCompatible(input.TerritoryScope)` per `continental_atlas` e `historic_location_timeline` (e richiedere almeno un poligono di livello `country` o un flag esplicito `scope="country"`).
- Non permettere mai che una mappa `city` riceva uno shading di intera nazione.

### D. Normalizzare la lingua delle etichette mappa
- Propagare la lingua (`it`, `en`, ...) al rendering della mappa in `ChrononPlugin/plugins/maps/src/editorial_map_pack_geo.cpp` (e nel contratto di `render_queue_map_composition.go`): se `language == "it"`, visualizzare sempre i toponimi localizzati (`Italia`, `Lombardia`, `Roma`, `Venezia`) e mai `Italy`/`Lombardy`/`Rome`.
- Uniformare contrasto e tipografia delle etichette mappa allo stesso token system di [P1-03](P1-03-typography-contrast-and-art-direction-coherence.md).

### E. Validatore coerenza geografica di documento (difesa in profondità)
- Nel post-geocoding / pre-render gate ([P0-04](P0-04-pre-render-and-post-render-qa-gates.md)):
  - Verificare per ogni mappa il tripletto `{label, admin_region, country_code}`.
  - Se lo stesso nome città (`Pavia`) compare in più scene con due `country_code` diversi (`it` e `ph`), **bloccare** il pin secondario se non è esplicitamente autorizzato dal payload come comparazione geografica.
  - Eliminare la mappa delle Filippine su R61 alla radice rimuovendo la frase canary da `source_text` ([P0-01](P0-01-prompt-leak-and-editorial-separation.md)).

---

## 4. Test richiesti (fail-before / pass-after)

1. `overlay_plan_v2_map_items_test.go`: pin `Roma` (`41.9028, 12.4964, scope="city"`) **non** deve impostare `CountryFeature="Italy"` e non deve essere ammesso su `continental_atlas` / `historic_location_timeline`.
2. `render_queue_map_composition_test.go`: stesso test sull'altra path duplicata; un pin `Italia` (`scope="country"`) deve continuare a funzionare.
3. `map_composition_test.go`: `AdmitMapComposition("historic_location_timeline", {TerritoryScope:"city", CountryFeature:"Italy"})` deve fallire closed.
4. `ChrononPlugin`: test etichette `it` → `Italia` / `Lombardia`, mai mix `Lombardia` + `Italy`.
5. Test disambiguazione geografica: document context italiano senza `Iloilo`/`Filippine` risolve `Pavia` solo a `45.1847, 9.1582` (`it`).

## 5. Criteri di accettazione

- `Roma` (`08:22`) renderizza zoom città/ADM3 con pin preciso, **mai** il tratteggio sull'intera Italia.
- Zero mappe delle Filippine su documentari ambientati in Italia.
- Zero etichette miste IT/EN sulla stessa mappa.
- Contrasto etichette mappa ≥ 4.5:1 sullo sfondo cartografico.
