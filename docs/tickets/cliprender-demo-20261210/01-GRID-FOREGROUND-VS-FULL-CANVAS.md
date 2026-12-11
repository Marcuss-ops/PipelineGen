# 01 — `grid.scope=foreground` copre solo il box della clip, non tutto il video

**Data:** 2026-12-10
**Priorità:** P2 (difetto di resa, non blocca il render)
**Area:** `internal/kernel/script/output_spec.go`,
`internal/capabilities/cliprender/request_validate.go`,
`internal/capabilities/cliprender/plan_compile.go`,
`RenderingGen/renderinggen/internal/overlay/semantic_effects.go`,
`RenderingGen/renderinggen/internal/overlay/semantic_plan_pipeline.go`
**Stato:** RISOLTO nel payload demo con `scope: full_canvas`; da decidere se
cambiare il default di prodotto.

---

## 1. Sintomo

Con `output.grid.scope = "foreground"` e
`output.foreground_scale_percent = 85`, la griglia copre solo il rettangolo
della clip (85% del canvas) e lascia scoperti i bordi esterni e l'area del
card. L'utente la vede occupare circa 3/4 del video.

Evidenza nella sessione:

- payload iniziale
  `ops/jobs/albano-romina-demo-20261210/albano-romina-sub-bg-grid-demo.json`;
- render `cliprender_3e3c5c8dae7358596cf99467`;
- frame a 1,5 s e 6,5 s: le linee partono dal bordo della clip, non da
  (0,0) del frame.

## 2. Causa

`scope` non è un dettaglio grafico: è il dominio geometrico della griglia.

In `RenderingGen/renderinggen/internal/overlay/semantic_effects.go`
(`compileClipGrid`) e in `image_backdrop.go`
(`compileBackdropGridWithScale`):

```go
canvasWidth, canvasHeight := width, height
if grid.Scope == "foreground" && foregroundScale > 0 && foregroundScale < 100 {
    width = width * foregroundScale / 100
    height = height * foregroundScale / 100
}
```

La griglia viene quindi ridotta alla stessa percentuale del foreground e
centrata:

```go
"position": []float64{
    float64(canvasWidth-width) / 2,
    float64(canvasHeight-height) / 2,
}
```

`scope` vuoto o `full_canvas` usa invece `canvasWidth/Height` interi. Il
contratto ammette solo `full_canvas` o `foreground`
(`internal/kernel/script/output_spec.go`, `output_spec.go:685` in
`overlay_style_spec.go`).

Nota storica: per le griglie a linee il percorso `full_canvas` non usa il
generated `grid` shape (centrato sull'origine e clippato al quadrante
positivo), ma `compileBackdropGridWithScale`, che emette path espliciti
0..width. Senza quel percorso una griglia full-canvas dipingeva solo il
quarto in basso a destra.

## 3. Soluzione applicata (payload)

```json
"grid": {
  "color": "#FFFFFF",
  "line_width_px": 1,
  "opacity": 0.12,
  "scope": "full_canvas",
  "spacing_px": 96,
  "style": "lines"
}
```

Verifica: render `cliprender_7d7e4c6bb651a1c0a5cee095`, frame a 1,5 s e 6,5 s
con linee che raggiungono i quattro bordi del frame 1920×1080, incluse le zone
fuori dal card. Job `job_1796919742607390035_502cbac5` → child
`job_1796919743614294967_c6f9a7fb`, esito `SUCCEEDED`.

## 4. Soluzione definitiva (se si vuole evitare il footgun)

Obiettivo: un payload che omette `scope` non deve poter produrre una griglia
“a metà video” senza che l'operatore lo sappia.

1. **Default esplicito in `Normalize`** —
   `internal/capabilities/cliprender/request.go`, dentro `Normalize`:
   ```go
   if r.Output != nil && r.Output.Grid != nil && r.Output.Grid.Scope == "" {
       r.Output.Grid.Scope = "full_canvas"
   }
   ```
   Il valore entra nel fingerprint e nel piano sigillato: due richieste che
   differiscono solo per lo scope non possono più collassare sulla stessa
   cache entry.
2. **Documentazione del contratto** — aggiornare il commento di
   `VideoClipGridSpec` in `internal/kernel/script/output_spec.go` spiegando
   che `foreground` è un ritaglio volontario e che `full_canvas` è il default
   operativo per i video con card.
3. **Template di produzione** — i batch Albano
   (`ops/jobs/albano-romina-cliprender-r4a*.json`) usano `foreground`; se la
   resa richiesta è “griglia su tutto il video”, vanno rigenerati con
   `full_canvas`. Non riscrivere i payload storici già eseguiti: creare la
   nuova revisione (r4al+) e conservare traccia del cambio.
4. **Test di regressione**:
   - unit su `Normalize`: scope assente ⇒ `full_canvas`; scope esplicito
     `foreground` preservato;
   - test RenderingGen che compila un piano 1920×1080 con
     `clip_grid.scope=full_canvas` e verifica che il layer grid abbia
     `Size = [1920,1080]` e `Position = [0,0]`;
   - test pixel opzionale (come `source_frame_runtime_test.go`) che campiona
     un punto a 8 px dal bordo e uno al centro: entrambi devono appartenere
     alla griglia.
5. **Verifica manuale**:
   ```bash
   ffmpeg -ss 1.5 -i out.mp4 -frames:v 1 frame.png
   # i pixel sui bordi esterni devono mostrare la linea della griglia
   ```
6. **Criterio di accettazione**: con `foreground_scale_percent=85` e
   `scope=full_canvas`, una riga orizzontale della griglia attraversa x=0..1919
   e una verticale y=0..1079; con `scope=foreground` resta confinata al box
   della clip. Il payload demo deve continuare a produrre
   `cliprender_7d7e4c6bb651a1c0a5cee095`.
