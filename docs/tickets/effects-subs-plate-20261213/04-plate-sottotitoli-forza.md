# 04 — Plate sottotitoli: la forza non arriva nel render

**Stato:** RISOLTO nel codice (2026-12-13)
**Priorità:** P1
**Impatto:** cambiare colore o intensità della plate nel payload non cambia il
video: la clip viene riusata con la plate vecchia.

## Il blocco esiste già

`subtitles.style.background` (e `watermark.style.background`) è il contratto
della plate. La "forza" è `opacity`:

```json
"subtitles": {"enabled": true, "mode": "burn", "style": {
  "font": "Poppins", "color": "#FFFFFF",
  "background": {"color": "#D40000", "opacity": 0.45, "radius": 14, "padding": [18, 10]}
}}
```

- `color` = colore della plate (`#RRGGBB`);
- `opacity` = forza della plate, 0 = trasparente, 1 = piena;
- `radius` e `padding` = forma.

Default: nero, `opacity 0.65`, `radius 12`, `padding [14,8]`
(`internal/kernel/script/output_spec_text_background.go`).

Catena completa, già presente:

1. `GenerationOutputSpec.ApplyDefaults` riempie i campi omessi
   (`internal/kernel/script/output_spec.go`).
2. `marshalStyle` trasporta il blocco nel piano `overlay-plan.v1`
   (`internal/platform/renderinggen/clip_plan_mapper.go`).
3. RenderingGen alza la plate a forma nativa dietro ogni cue e applica
   `Opacity` (`renderinggen/internal/overlay/text_background_plate.go`).

## La causa del difetto

La lane di localizzazione riusa una clip già renderizzata quando il piano ha lo
stesso fingerprint (`internal/capabilities/localization/render_reuse.go`). Il
fingerprint del piano è costruito in
`internal/capabilities/localization/fingerprint.go`, e la funzione
`visualStyleFingerprint` elencava font, posizione, color, size, stroke, shadow e
transizione **ma non `Background`**.

Risultato: `background.color`, `background.opacity`, `radius` e `padding`
cambiavano i pixel ma non il digest. Al secondo invio il piano risultava
identico e la clip precedente veniva riusata: il payload nuovo non si vedeva.

La lane `clip.render` diretta non aveva il difetto: il fingerprint di
`RenderRequest` (`internal/capabilities/cliprender/fingerprint.go`) include il
blocco `Subtitles` intero, plate compresa.

## Fix applicato

1. `visualStyleFingerprint` ora accoda un blocco `background` con `color`,
   `opacity`, `radius` e `padding`, formattati come gli altri campi (precisione
   fissa). Un blocco `nil` non aggiunge nulla, quindi i piani senza plate
   mantengono il digest storico.
2. Nuovi casi in `internal/capabilities/localization/fingerprint_test.go`:
   "subtitle plate opacity", "subtitle plate color", "subtitle plate radius",
   "subtitle plate padding". Ognuno deve cambiare il digest.

Conseguenza voluta: un piano con plate cambia digest **una volta**, quindi la
prima clip viene ri-renderizzata con il valore corretto. È il prezzo di un
riuso sbagliato.

## Verifica

```bash
cd refactored
go test ./internal/capabilities/localization/ -run 'Fingerprint' -count=1
```

## Uso operativo

Plate rossa e sottotitoli bianchi, forza media:

```json
"output": {"render": {"subtitles": {"enabled": true, "mode": "burn", "style": {
  "font": "Poppins", "color": "#FFFFFF", "font_size_px": 56,
  "background": {"color": "#C81E1E", "opacity": 0.5}
}}}}
```

- `opacity 0.35–0.5`: plate leggera, la sorgente si vede;
- `opacity 0.65`: default, testo sempre leggibile;
- `opacity 0.85–1.0`: plate piena, massimo contrasto.

## Residui

- Documentare nel paragrafo `background` di
  `docs/operations/script-generate-payload-schema.md` che `opacity` **è** la
  forza della plate, con i tre intervalli sopra. (Fatto in questo ticket.)
- Il watermark usa lo stesso blocco: il fix vale anche per lui.
