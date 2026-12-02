# Ticket 05 — Tempesta di richieste HTTP sequenziali a Nominatim (1 req/s) su sostantivi maiuscoli in `prepare_join`

**Data:** 2026-12-02  
**Priorità:** P1 — blocca `prepare_join` per 33s–144s e introduce pin geografici falsi  
**Stato:** PASSO 1 RISOLTO NEL CODICE (sostantivi tedeschi non geocodificati senza entità semantica o regione nota; budget 5 lookup/run e osservabilità dell'operazione); verifica live su `de-r8` e `pt-BR` ancora da fare *(collega i ticket [`21-GEOCODING-ROMA-AMBIGUOUS-HALL-OF-FAME-FALSE-PIN.md`](../totti-ilary-certification-2026-11-30/21-GEOCODING-ROMA-AMBIGUOUS-HALL-OF-FAME-FALSE-PIN.md), [`23-LA-ROMA-AND-UNGROUNDED-GEOCODING-CANDIDATES.md`](../totti-ilary-certification-2026-11-30/23-LA-ROMA-AND-UNGROUNDED-GEOCODING-CANDIDATES.md) e [`32-MULTILANG-MAPS-PL-FALSE-PINS-AND-RU-TR-ID-DISABLED.md`](../totti-ilary-certification-2026-11-30/32-MULTILANG-MAPS-PL-FALSE-PINS-AND-RU-TR-ID-DISABLED.md))*  
**Impatto stimato:** **-33s** su `de-r8-final`, fino a **-60s / -100s** su `pt-BR`, `es`, `it`, `fr`, `de` (e azzeramento falsi positivi).

---

## 1. Problema ed Evidenza Reale

Su **`de-r8-final-20261202`** (`job_1796214734393528033_5dd1ef99`), dopo la fine di `scene_analysis` alle `12:36:21.2`, la pipeline resta bloccata in `prepare_join` fino alle `12:36:54.1` (**32.9 secondi di silenzio completo** nei log applicativi).

Ispezionando `refactored/data/geocoding-cache/` tra le `12:36:21` e le `12:36:53`, emergono **33 file scritti a cadenza fissa di ~1 al secondo** (rate-limit pubblico di OpenStreetMap Nominatim):
- **31 su 33** sono `{"latitude":0,"longitude":0,"no_result":true}`!
- **2 su 33** sono falsi positivi geografici su normali sostantivi tedeschi (che in tedesco iniziano sempre con la maiuscola!):
  - `"Erscheinung"` → `54.5123, 9.5407` (*"Erscheinung, Schlossallee, Lollfuß, Schleswig"*)
  - `"Programme"` → `44.6553, 12.2454` (*"programme, 67, Via delle Acacie..."*)

Su tutta la directory `refactored/data/geocoding-cache/` (**1.430 file** totali):
- **1.136 su 1.430 (79.4%!)** sono `no_result: true` — quasi 4 richieste Nominatim su 5 sono spazzatura pagata 1.1s ciascuna sul critical path!

Nei job `pt-BR` / `de` / `es` / `it` / `fr`, `prepare_join` pesa regolarmente **63s–144s** (`totti-ilary-ptbr-cert-final-r3`: **143.8s**; `ptbr-cert-r6`: **120.6s**; `de-r7-final`: **97.0s**; `es-r2`: **95.8s**).

---

## 2. Causa Radice (verificata nel codice)

1. In [`internal/capabilities/scripts/runner_overlay_prepare.go:134-143`](../../../internal/capabilities/scripts/runner_overlay_prepare.go):
   ```go
   wantMaps := requestWantsMaps(req)
   if err := r.geocodePlaceAnnotations(ctx, geocoded, language, geocodeOptions{
       SceneTexts:                   sceneTexts,
       DocumentText:                 req.Source.SourceText,
       MapsOnly:                     wantMaps,
       MapLevel:                     requestedMapLevel(req),
       AllowSentenceInitialFallback: requestHasPositiveMapBudget(req),
   }); err != nil { ... }
   ```
2. Quando `MapsOnly == true`, [`internal/capabilities/scripts/geography/enrichment.go:189-193`](../../../internal/capabilities/scripts/geography/enrichment.go) chiama [`geocodeGroundedPlaceNames`](../../../internal/capabilities/scripts/geography/grounded_names.go) (`grounded_names.go:163-258`) su **tutte e 5 le scene**.
3. `geocodeGroundedPlaceNames` usa una regex generica su tutte le sequenze maiuscole del testo (`grounded_names.go:153`):
   ```go
   var capitalizedNameRE = regexp.MustCompile(`(?:\p{Lu}[\p{L}\p{M}'’’-]*)(?:[ \t]+\p{Lu}[\p{L}\p{M}'’’-]*){0,3}`)
   ```
   - In tedesco (`de`), **ogni singolo sostantivo** matcha `capitalizedNameRE`.
   - Qualsiasi sostantivo preceduto da una preposizione locativa generica (`in`, `aus`, `nach`, `bei`, `von`, `zu`, `an`...) o all'inizio frase supera i filtri e finisce in `queries` (fino a **8 query × 5 scene = 40 chiamate Nominatim** per job!).
   - Inoltre, in `enrichment.go:178-188`, ogni entità non risolta viene **ritentata più volte** su ogni frame paese (`retryEntities`), moltiplicando ulteriormente le chiamate HTTP sequenziali a 1 req/s!
4. Nessuna di queste chiamate è tracciata come operazione in `run_operation_observations`, rendendo i 33s–100s invisibili se non guardando `prepare_join`!

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Eliminare la scansione regex cieca verso Nominatim (`geocodeGroundedPlaceNames`)
1. **Usare come unica fonte i luoghi già estratti dal motore semantico / gazetteer locale (`BrainRust/semantic-engine/src/places.rs`):**
   - `semantic-engine` ha già un modulo dedicato `places.rs` (`place_index.v3.multilingual_labels`) con analisi sintattica/lessicale e disambiguazione.
   - In [`geography/grounded_names.go:163-257`](../../../internal/capabilities/scripts/geography/grounded_names.go):
     - **Disabilitare la scansione libera di `capitalizedNameRE` per le lingue con maiuscola sui sostantivi (`de`)** e in generale rimuovere il fallback `AllowSentenceInitialFallback` verso Nominatim per token che non siano presenti né in `annotation` come `LOCATION`/`GPE` né in un gazetteer offline locale!
     - Se serve recuperare un luogo mancato dal NER, fare prima un **lookup O(1) nel gazetteer locale offline** (città/regioni/stati/stadi noti in `BrainRust` o file statico JSON/SQLite locale) e inviare a Nominatim **solo** candidati già validati come potenziali toponimi (o addirittura risolvere direttamente lat/lon/scope dal gazetteer offline con **0 chiamate HTTP**!).

### Passo 2 — Risolvere città/stati/regioni comuni 100% offline (zero HTTP, < 1ms)
- Costruire / integrare una tabella locale compatta (es. GeoNames `cities15000` + stati/regioni + alias multilingua in SQLite o mappa in memoria, ~15–20 MB totali) come **Tier 1** del `Geocoder` prima di Nominatim:
  - `Roma / Rom / Rome / Rzym / Рим / Roma` → hit locale istantaneo in **< 0.1ms** per tutte le 10 lingue, con `scope` e `country_code` esatti e **zero falsi positivi** su sostantivi comuni.
  - Nominatim rimane solo come fallback opzionale (disattivabile con `VELOX_GEOCODER_OFFLINE_ONLY=true`) e comunque **mai** alimentato da regex su parole maiuscole generiche.

### Passo 3 — Limitare il budget di chiamate esterne e strumentare l'osservabilità
1. **Hard cap per run e per scena:** se il fallback Nominatim è attivo, imporre un tetto stretto (es. max **3–5 chiamate HTTP uncached** per run, o budget di **5s** totali) invece di 40+ chiamate sequenziali da 1.1s ciascuna.
2. **Stop anticipato sul budget mappe:** se la scena o il run ha già raccolto abbastanza luoghi geocodificati per soddisfare `max_map_overlays` (es. 3 mappe), **non continuare** a geocodificare decine di altri candidati nelle scene rimanenti!
3. **Cache normalizzata case/diacritici + negative cache con TTL** (già presente su disco, ma da allineare tra forme flesse tipo `Rzymie`/`Rzym`, `Rom`/`Roma`, evitando retry multipli con `countrycodes` diversi per un termine già chiaramente non-geografico).
4. **Strumentazione observability:** wrappare `r.geocodePlaceAnnotations` in [`runner_overlay_prepare.go:135`](../../../internal/capabilities/scripts/runner_overlay_prepare.go) con `kernobs.MeasureOperation` (`stage=prepare_join, component=geocoder, operation=resolve`) registrando `cache_hits`, `network_calls`, `no_result_count` così ogni regressione futura è visibile in `run_operation_observations`.

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/scripts/geography/`):**
   - Passare un testo tedesco realistico (500 parole con ~60 sostantivi maiuscoli + `Rom` e `Italien`): verificare che il geocoder riceva **al massimo 2–3 query** (`Rom`, `Italien`, eventuali luoghi certificati) e **0 query** su sostantivi generici (`Erscheinung`, `Programme`, `Karriere`, `Öffentlichkeit`, ecc.).
   - Verificare lo stop anticipato quando il budget `max_map_overlays` è già coperto da luoghi certificati.
2. **Verifica live:**
   - Su un job tedesco (`de-r8`) e portoghese (`pt-BR`), `prepare_join` (coda post-`scene_analysis`) scende da **33s–100s** a **< 2s** (con gazetteer offline: **< 100ms**).
   - `no_result` su nuove scritture in `data/geocoding-cache` scende dal **79.4%** a **< 5%**.
