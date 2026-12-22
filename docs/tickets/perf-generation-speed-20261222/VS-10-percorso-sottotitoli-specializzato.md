# VS-10 · Percorso specializzato clip con sottotitoli

**Stato:** PARZIALE — classificatore pronto, rollout bloccato da VS-09
**Priorità:** P1
**Area:** `Chronon3d/` (plan compiler, layer compositor), `RenderingGen/renderinggen/internal/overlay/`, `internal/capabilities/localization/compiler.go`
**Evidenza:** il campione 10 s / 240 frame ha quattro cue ASS convertiti in layer di testo GPU in un piano da 12 layer; il 98,5% del tempo è nel render per frame. I payload verbatim dominano il carico odierno.

[Indice della wave](00-INDEX.md) · Correlati: [VS-09](VS-09-profiling-chronon-vulkan.md), [VS-11](VS-11-emissione-avcc-canonico.md), [VS-02](VS-02-deduplicazione-preventiva-piano.md)

## Problema ed evidenza verificata

Per i video `clip_only` con sottotitoli bruciati stiamo usando un grafo grafico generale (12 layer, compositing Vulkan, superfici native, effetti) quando il contenuto visivo è: sorgente + testo ASS + al più watermark/background. Se il profiling VS-09 conferma che i layer di testo e i passaggi intermedi dominano, un percorso specializzato può ridurre il costo senza toccare la qualità.

Questo ticket **non** è una richiesta di rendering diverso: gli output devono restare byte-equivalenti o essere certificati con una nuova versione del renderer nel fingerprint (VS-01).

## Soluzione passo per passo

1. **Definire la forma del piano "sottotitoli semplici"** con predicate esplicite sul piano compilato:
   - tipi di layer presenti: `source` + `ass_text` (+ opzionale `watermark`, `background`);
   - zero effetti nativi, zero animazioni, zero entity card, zero mappe/SVG complessi;
   - numero cue ≤ soglia misurata;
   - risoluzione, FPS e profilo invariati.
   Tutto il resto resta sul percorso generale.
2. **Aggiungere la classificazione nel compiler lato producer** (`localization/compiler.go`) e nel compiler lato worker (`RenderingGen/internal/overlay/compiler.go`) leggendo lo **stesso** campo del piano: `plan_shape=subtitle_simple`. Non due euristiche diverse.
3. **Implementare il percorso specializzato in Chronon** solo dopo VS-09:
   - un solo passaggio di compositing per frame: sorgente → overlay testo → output;
   - font atlas e layout ASS calcolati una volta per clip, non per frame (le cue cambiano a rarissime frequenze rispetto a 24 fps);
   - evitare framebuffer intermedi e risoluzioni multiple se il profiler li indica come costosi;
   - riusare le risorse Vulkan per tutta la clip.
4. **Mantenere il contratto di output**: stessa risoluzione, FPS, timebase, profilo, colore, encode P1 e pipe nv12. Il profilo avcC resta soggetto a VS-11.
5. **Certificare l'equivalenza**:
   - per 20 clip reali, render con percorso generale e specializzato;
   - confronto SHA byte per byte quando il renderer dichiara determinismo, altrimenti PSNR/SSIM con soglia approvata e diff visiva delle cue;
   - verifica che i.confine temporali delle cue (start/end US) siano identici;
   - registration della versione renderer nel fingerprint: se i byte cambiano, la versione cambia e la cache vecchia resta intatta.
6. **Rollout graduale**: flag `subtitle_simple_path=off|shadow|on`; in `shadow` si renderizza con entrambi e si confronta senza pubblicare; poi `on` solo per i job con Piano classificato.
7. **Misurare il guadagno** sullo stesso corpus di VS-09: frame/s, tempo per clip, VRAM peak, errori Vulkan. Se il guadagno è <10% sul totale clip, chiudere come WONTFIX con i numeri: non aggiungere un secondo percorso per un beneficio marginale.
8. **Aggiornare VS-02**: il percorso specializzato è una nuova variante? No, se i byte sono identici; sì, se cambia la versione renderer. La chiave di VS-02 deve riflettere la scelta solo quando cambiano i byte.

## Test da aggiungere

- `subtitle_simple_shape_test.go`: classificazione corretta per i piani reali; piano con effetto non classificato speciale.
- `chronon_subtitle_parity_test.go`: output equivalente fra i due percorsi su fixture con 1/4/12 cue.
- Test diatiming: cue ai confini di frame restano sullo stesso frame.
- Test fingerprint: cambio `renderer_version` → chiave nuova.

```bash
cd refactored
go test ./internal/capabilities/localization ./internal/capabilities/scripts/renderunits -run 'Subtitle|Shape|Fingerprint' -count=1
cd ../RenderingGen/renderinggen
go test ./internal/overlay -run 'Subtitle|PlanShape' -count=1
```

## Criteri di chiusura

- [ ] Profiling VS-09 indica il testo/compositing come costo dominante (altrimenti WONTFIX motivato).
- [ ] Equivalenza visiva certificata su 20 clip reali.
- [ ] Flag `shadow` eseguito su almeno un job completo senza differenze.
- [ ] Guadagno misurato e soglia minimo accettata (10%).
- [ ] Fingerprint/certificazione aggiornati se i byte cambiano.

## Non fare

- Non attivare il percorso specializzato su piani con effetti nativi o overlay entità: la classificazione deve essere restrittiva.
- Non cambiare la resa dei sottotitoli ("migliorare" font, stroke, posizione) in questo ticket: è una modifica editoriale e richiede revisione separata.
- Non rilasciare il percorso nuovo senza la fase `shadow`.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Classificatore restrittivo `IsSubtitleSimple` in `internal/capabilities/localization/subtitle_simple.go`: solo clip-only con ASS/avcC noti entra nel percorso specializzato.

**Verifica eseguita:** `go test ./internal/capabilities/localization -run IsSubtitleSimple -count=1` → OK.

**Resta per la chiusura:** Attivare `shadow` su 20 clip, provare equivalenza visiva e ottenere guadagno ≥10% prima di passare a `on`.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PARZIALE — classificatore pronto, rollout bloccato da VS-09 — **non chiuso**.

**Manca per la chiusura:** Attivare `shadow` su 20 clip, provare equivalenza visiva e ottenere guadagno ≥10% prima di passare a `on`.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
