# P1-03 — Contrasto WCAG, lane `short_phrase` su frasi lunghe, tipografia e palette unica

**Stato:** APERTO  
**Priorità:** P1 (leggibilità e coerenza estetica del documentario)  
**Repository:** `BrainRust/`, `ChrononTemplate/`, `refactored/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

- **`[02:22–02:24]`** — `short-phrase-web-highlight-emphasis-settle__quello` (`139986–144021 ms`): testo **bianco su fondo quasi bianco** + frase che inizia in **minuscolo** (`«quello di De Filippi si afferma progressivamente...»`)!
- **`[07:48–07:52]`** — `short-phrase-web-highlight-marker-fill__raccontare` (`467780–473519 ms`): altro problema di **contrasto insufficiente** + preset `short_phrase_*` usato su una frase di **16+ parole**!
- **`[05:46]`, `[08:02]` (`1995`), `[09:48]` (`2023`)** — testo bianco con ombra grigia su sfondo chiaro, mentre le altre slide usano testo nero nitido.
- **Blocchi troppo lunghi (4–5 righe)**: `[02:42–02:50]`, `[04:32–04:42]`, `[07:32–07:40]` (es. *«È possibile invece riconoscere un fatto: entrambi hanno mantenuto una presenza pubblica importante...»* = 22 parole).
- **Frasi troncate / minuscole**: `[04:12–04:16]` e `[02:22]` (`"quello di De Filippi..."`, `"il collegamento resta però..."`).
- **Palette incoerente**: alternanza arbitraria di rosso, arancione, giallo evidenziatore, azzurro e nero tra slide adiacenti.

---

## 2. Causa radice nel codice (file per file)

1. **`ChrononTemplate/catalog/short_phrase_motion.v1.json` (righe 4545–4630)**  
   `short_phrase_web_highlight_marker_fill` (e `short_phrase_web_highlight_emphasis_settle`) dichiarano `word_count: 3` e `targets: ["short_phrase", "caption", "important_phrase"]`. Inoltre animano esplicitamente **`fill_blue`** (`0.0 → 0.85 → 0.45`) e `opacity: 0.5 → 1.0`, sovrascrivendo il colore del testo senza conoscere il colore dello sfondo canvas!

2. **`BrainRust/overlay-compiler/src/editorial_plan_v2/planner/candidates/editorial.rs` (righe 439–505)** e **`presentation/split_text.rs`**  
   La presenza di `"important_phrase"` nei target permette a motion pensate per 3–5 parole (`short_phrase_web_highlight_*`) di finire assegnate a frasi intere di 11–18 parole (`139986 ms`, `467780 ms`).

3. **`refactored/internal/capabilities/scripts/overlayplan/overlay_plan_finalize.go` (righe 183–230)** e **`refactored/internal/capabilities/overlays/style.go` (righe 47, 312, 423)**  
   Il payload R61 passa solo `overlay_style: {"font_family": "inter"}` (nessun `fill` né `background_luminance`). Non esiste una proiezione che calcoli la luminanza effettiva dello sfondo (bianco/crema vs scuro) e forzi un colore testo/ombra/highlight con **contrasto WCAG ≥ 4.5:1**. In assenza di `fill` esplicito, i template `date_typewriter_*` e alcuni `short_phrase_*` mantengono il loro default chiaro `#FFFFFF` con ombra grigia anche su sfondo bianco!

4. **Assenza di limite editoriale righe/parole e capitalizzazione**  
   Nessun gate limita le `text_phrase` a ≤ 2–3 righe (~14–16 parole) o scarta estratti dipendenti dalla frase precedente (che iniziano con minuscola dopo `;` / `,`).

---

## 3. Soluzione strutturale completa (codice)

### A. Palette unica & WCAG Contrast Resolver (`overlays/style.go` + `overlay_plan_finalize.go`)
- Derivare un `ThemePalette` coerente per il run partendo dallo sfondo dichiarato (`light` vs `dark`, con luminanza calcolata dal frame campionato o dal preset `background_kind`):
  - **Light documentary theme (sfondo chiaro/bianco/crema):**
    - `text_primary`: `#0F172A` (contrasto > 15:1 su `#FFFFFF` / crema)
    - `text_secondary`: `#334155` (> 9:1)
    - `accent_highlight`: un solo colore di accento per tutto il video (es. `#F5C542` con testo `#0F172A`, oppure `#1D4ED8` — mai mix rosso/arancione/giallo/azzurro casuali)
    - `date_card_fill`: `#0F172A` (non `#FFFFFF` con ombra grigia!)
    - `shadow_opacity`: `0` o minima (`<= 0.12`) su sfondo chiaro
  - **Dark documentary theme:** speculare (`#F8FAFC` su scrim scuro).
- Implementare `EnsureTextContrast(fg, bg string, minRatio float64) string`: calcola la luminanza relativa sRGB (WCAG 2.1) e sovrascrive **anche** eventuali tracce `fill_*` animate dei preset che violano `minRatio` (`4.5` per body, `3.0` per display/date grandi).

### B. Separazione rigida `short_phrase` vs `long_phrase` (`BrainRust/` + `ChrononTemplate/`)
- Rimuovere `"important_phrase"` da `targets` dei motion `short_phrase_*` destinati a ≤ 5 parole (o aggiungere vincolo esplicito `max_words: 5` in `animation_registry.v1.json`).
- In `BrainRust` (`assign_short_phrase_motions` / `assign_long_phrase_motions` / `split_text.rs`): asserire `word_count <= 5` prima di scegliere qualsiasi preset `short_phrase_*`. Per `word_count > 5`, pescare **solo** dal pool `long_phrase` / `phrase.documentary`.

### C. Lunghezza massima, wrapping e normalizzazione frasi
- In `BrainRust` (`candidates/editorial.rs`):
  - rifiutare/troncare cleanly le frasi > 16 parole (o dividerle in due segmenti coerenti ≤ 2–3 righe ciascuno, mai un muro da 5 righe!).
  - scartare (o capitalizzare solo se sintatticamente autonoma) ogni frase estratta che inizia con lettera minuscola o pronome anaforico dipendente (`"quello di..."`, `"il collegamento resta però..."`, `"è il primo..."`).

---

## 4. Test richiesti (fail-before / pass-after)

1. `style_contrast_test.go`: `EnsureTextContrast("#FFFFFF", "#FAF9F6", 4.5)` forza `#0F172A`; su `#0F172A` mantiene `#F8FAFC`.
2. `overlay_plan_finalize_test.go`: `date_typewriter_era_carriage` e `short_phrase_web_highlight_marker_fill` su canvas chiaro emettono `fill: "#0F172A"` e rimuovono/neutralizzano i keyframe `fill_blue` a basso contrasto.
3. `BrainRust` test in `candidates.rs`: frase da 16 parole non può mai ricevere `short_phrase_web_highlight_marker_fill`.
4. Test frasi minuscole: `"quello di De Filippi si afferma..."` viene scartata o normalizzata prima della creazione dell'overlay.

## 5. Criteri di accettazione

- Zero testo bianco/grigio chiaro su sfondo bianco/crema (`02:22`, `05:46`, `07:48`, `08:02`, `09:48`).
- Tutte le slide di testo e date condividono la stessa palette (`Inter` + `#0F172A` + un solo accento).
- Zero blocchi da 4–5 righe.
- Zero frasi orfane che iniziano in minuscolo (`02:22`, `04:12`).


## Evidenza aggiuntiva R62 e difetto riproducibile

Il primo R62 con 10 frasi selezionate ha passato copertura (`78,031/254,088 ms`), frasi importanti (`10`) e font family aggregata `[inter]`, ma è stato rifiutato perché `uniform_text_font: missing=1`. Il report `/var/tmp/pipelinegen/pipelinegen-overlay-gate-run_e27e4d92-d1e0-57d4-af01-3345e4962ebc.json` individua l'unica foglia: `static__maria-de-filippi-giornalista__lower-third__01` (`kind=lower_third`, testo `Maria De Filippi\ngiornalista`), il cui `params` non include `font_family`. Quindi il solo font di run non viene proiettato su tutti i lower-third generati.

### File e correzione completa

- `internal/capabilities/scripts/overlayplan/overlay_plan_finalize.go`: applicare la famiglia scelta a tutte le foglie editoriali testuali, incluso `lower_third`, non solo agli item con `EntityCaption` o phrase items. Mantenere separato l'owner della famiglia tipografica dal colore e dalla geometria del card.
- `internal/capabilities/scripts/editorialgate/editorial_gate.go`: mantenere `lower_third` nel contratto di testo e includere in `fontDetail` l'ID dell'item/segmento senza famiglia; l'attuale `missing=1` non indica quale leaf correggere.
- `internal/capabilities/scripts/overlayplan/overlay_plan_finalize_test.go`: fixture con phrase + entity image caption + lower-third + lower-third dentro una chain; un run-level `inter` deve raggiungere ciascuna foglia.
- `internal/capabilities/scripts/editorialgate/editorial_gate_test.go`: la fixture deve fallire prima del fix, passare dopo con una sola famiglia e continuare a rifiutare un lower-third non stilizzato.

La ripetizione R62 non va fatta finché il piano sigillato non dimostra `families=[inter] missing=0`. Il risultato del gate deve mantenere l'ID delle foglie, così non si torna a diagnosticare il problema solo tramite il contatore aggregato.
