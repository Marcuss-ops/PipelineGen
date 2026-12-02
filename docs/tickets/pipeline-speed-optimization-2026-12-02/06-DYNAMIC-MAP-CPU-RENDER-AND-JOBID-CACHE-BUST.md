# Ticket 06 — Mappe dinamiche renderizzate su CPU (42–78s/mappa) con cache invalidata da `seed=job_id`

**Data:** 2026-12-02  
**Priorità:** P1 — operazione singola più lenta della pipeline (`bottleneck_operation: "chronon.encode"`)  
**Stato:** PARZIALMENTE RISOLTO NEL CODICE — seed e cache cross-lingua  
**Impatto stimato:** **-40s / -100s** (cache hit istantaneo ~0.03s per luogo tra revisioni e tra le 10 lingue, o eliminazione del render CPU).

---

## 1. Problema ed Evidenza Reale

In `run_observability.report_json` di **`de-r8-final-20261202`** (`job_1796214734393528033_5dd1ef99`), il sistema stesso identifica `chronon.encode` come **`bottleneck_operation`**. Dai map decision report (`refactored/data/map-reports/run_dfb88446*/*`):

| Mappa (`de-r8-final`) | Composizione | Luogo | Durata video | `plate_compose_ms` | `render_encode_wall_s` |
|---|---|---|---:|---:|---:|
| `static__curva-sud__map__01` | `territory_flood_fill` | Rom | 25.9s *(pin 0.39s)* | 11.65s | **78.20s** |
| `static__roma__map__01` | `territory_glow_reveal` | Roma | 8.0s | 5.96s | **44.96s** *(cache hit)* |
| `scene-02-map-...` | `area_glow_pulse` | Curva Sud | 8.0s *(pin 0.68s)* | 4.80s | **21.65s** |

Su `pl-r7-final-20261202`:
- `static__rzymie__map__01` (`territory_tactical_fill`, 8s, stesse coordinate di Roma `41.8933, 12.4829`!): `plate_compose_ms = 29.5s`, `render_encode_wall_s = 40.94s`.
- `static__curva-sud__map__01` (`radar_location_reveal`, 8s, stesse coordinate di Curva Sud `41.9330, 12.4550`!): `render_encode_wall_s = 26.2s` (`map_render exit elapsed=27s`).

Anche se tutti i 25 job Totti mostrano **le stesse 2 identiche coordinate** (Roma `41.8933, 12.4829` e Curva Sud `41.9330, 12.4550`), quasi ogni singolo job ri-renderizza da zero su CPU per **42s–79s**!

---

## 2. Causa Radice (verificata nel codice e nella configurazione)

1. **`mapRunSeed` usa `ResultJobID` / `DriveJobID` (unico per ogni submit!) invece del `motion_seed` / progetto:**
   In [`internal/capabilities/scripts/renderqueue/render_queue_map_composition.go:54-64`](../../../internal/capabilities/scripts/renderqueue/render_queue_map_composition.go):
   ```go
   func mapRunSeed(plan capmodel.OverlayPlan) string {
       for _, candidate := range []string{plan.ResultJobID, plan.DriveJobID, plan.Fingerprint, plan.PlanID, plan.VideoID} {
           if seed := strings.TrimSpace(candidate); seed != "" {
               return seed
           }
       }
       return "map"
   }
   ```
   Nei log di `de-r8-final` e `pl-r7-final`:
   - `seed=job_1796214734393528033_5dd1ef99` → sceglie `territory_flood_fill`
   - `seed=job_1796213118825707318_4c99b86c` → sceglie `territory_tactical_fill`
   Nonostante i payload specifichino esplicitamente `"motion_seed": "totti-ilary-images-maps-4phrases-r14-20261201"`, `mapRunSeed` lo ignora e pesca `plan.ResultJobID`! Ogni submit cambia animazione/camera → cambia il JSON `encoded` in [`render_queue_map_once.go:480`](../../../internal/capabilities/scripts/renderqueue/render_queue_map_once.go) → **invalida al 100% `dynamic-map-video-cache`** sia tra revisioni (`de-r4..r8`) sia tra lingue (`de`, `pl`, `es`, `it`, `en`)!
2. **Label localizzata dentro la chiave della mappa anche con `label=none`:**
   I log mostrano `label=none`, ma il campo `places[].label` (`"Rom"` vs `"Roma"` vs `"Rzymie"`) entra nel payload JSON `encoded` usato per calcolare `dynamicMapVideoCacheKey`, causando cache miss cross-lingua anche quando la mappa **non disegna alcuna etichetta testuale**!
3. **Durate anomale delle mappe (es. 25.9s = 622 frame CPU!) e raster/encoding 100% software (`libx264`):**
   - In `/etc/systemd/system/pipelinegen.service.d/map-native.conf`: `maps_dynamic_map_render` gira in software (`libx264/veryfast/CRF23`) e fallisce closed con `h264_nvenc` finché il sampler OpenCL non è portato.
   - Una mappa da 25.9s (622 frame 1920×1080) richiede **78.2s** di CPU (`~7.9 fps` effettivi)!

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Rendere stabile `mapRunSeed` per progetto / `motion_seed` (`-40s / -100s` su rerun e lingue #2..#10)
1. In [`internal/capabilities/scripts/renderqueue/render_queue_map_composition.go:54-64`](../../../internal/capabilities/scripts/renderqueue/render_queue_map_composition.go):
   - Prioritizzare **`plan.MotionSeed`** (se presente nel payload) e **`plan.Project`** (identità creativa stabile, identica alla policy documentata in `builder.go:631-640`!) **prima** di `ResultJobID` / `DriveJobID` / `PlanID`:
     ```go
     for _, candidate := range []string{
         plan.MotionSeed,
         plan.Project,
         plan.Fingerprint,
         plan.ResultJobID,
         plan.DriveJobID,
         plan.PlanID,
         plan.VideoID,
     } { ... }
     ```
   - Propagare `req.MotionSeed` e `req.Project` fino a `capmodel.OverlayPlan` nel compiler di `runner_overlay_plan_branch.go`.
2. **Normalizzare il payload di cache quando `label=none`:**
   - In `render_queue_map_once.go:468-480`, quando `resolved.Label == "none"` (nessun testo renderizzato sulla mappa), canonizzare `places[].label` a `""` (o coordinate arrotondate a 4 decimali) nel payload che alimenta `dynamicMapVideoCacheKey`, così `"Rom"`, `"Roma"`, `"Rome"` e `"Rzymie"` condividono **la stessa identica clip mappa in cache** (0.03s invece di 41–78s!).

### Passo 2 — Limitare durata e costo delle composizioni CPU pesanti (`-30s / -55s` anche a cache fredda)
1. **Cap della durata delle mappe dinamiche (es. `max_map_duration_ms = 8000`):**
   - Su `de-r8-final`, `static__curva-sud__map__01` è durata **25.9 secondi** (622 frame, **78.2s** di render CPU!) pur avendo un singolo pin (`Rom`). Portare il cap massimo di una singola clip mappa a **8s–10s** (192–240 frame) taglia del **65–70%** il tempo di render a freddo (da 78s a ~22s) e migliora anche il ritmo visivo.
2. **Escludere o rendere opt-in le composizioni più lente su CPU (`territory_flood_fill`, `territory_tactical_fill`):**
   - Dai dati reali: `area_glow_pulse` / `radar_location_reveal` impiegano **14–22s** (`plate_compose 3.5–4.8s`), mentre `territory_tactical_fill` impiega **41s** (`plate_compose 29.5s`) e `territory_flood_fill` **78s**.
   - Introdurre un profilo veloce configurabile (`map_presentation.performance_profile: "fast"` o `VELOX_MAP_FAST_COMPOSITIONS=true`) che seleziona solo composizioni leggere (`radar_location_reveal`, `area_glow_pulse`, `pulse_marker`) o `static_ken_burns` via Chronon3D Vulkan (render in **~2.5s GPU** invece di 40–78s CPU!).

### Passo 3 — Modalità "Massima Velocità" (Zero mappe CPU)
- Per i job dove la priorità è la velocità massima:
  - Opzione 1 (immediata da payload): impostare `"overlay_categories": {..., "maps": "disabled"}` e `"max_map_overlays": 0` (risparmia subito 40–100s + azzera il geocoding del Ticket 05).
  - Opzione 2 (strutturale in `ChrononPlugin/plugins/maps`): completare il porting del sampler GPU/OpenCL + `h264_nvenc` (citato in `map-native.conf`) così anche i render cold scendono da 40–78s a **< 5s**.

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/scripts/renderqueue/`):**
   - Due `OverlayPlan` con `ResultJobID` diverso ma stesso `MotionSeed` (`"totti-ilary-..."`) e stesse coordinate devono produrre lo **stesso `seed`**, la **stessa `composition`** e lo **stesso `cacheKey`** (anche se `label` è `"Rom"` vs `"Rzymie"` quando `resolved.Label == "none"`).
   - Verificare che nessuna mappa superi `max_map_duration_ms` (es. 10.000ms).
2. **Verifica live:**
   - Run 1 (`de`, cold) renderizza le mappe in ≤ 25s (con cap 8s / composizioni fast).
   - Run 2 (`de` revisione successiva) e Run 3 (`pl` / `es` / `it` stesso progetto): **`Chronon dynamic map cache hit`** al 100% su Roma e Curva Sud, tempo `chronon.encode` = **< 0.1s** (vs **99.9s** su `de-r8-final`).

## Stato implementazione (2026-12-02)

- Le mappe usano prima `motion_seed`, poi `project_id`; gli ID della submission sono fallback e non cambiano più lo stile a ogni retry.
- Con `label_animation=none`, le etichette localizzate non entrano nel payload cacheabile perché non vengono renderizzate.
- Restano aperti il limite di durata, il profilo di composizione veloce e la verifica live dei cache hit.
