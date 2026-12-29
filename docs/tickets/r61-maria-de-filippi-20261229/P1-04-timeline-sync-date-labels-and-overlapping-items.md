# P1-04 — Bug sovrapposizione `entity_image` allo stesso ms, date nude, sync e blur sotto date

**Stato:** APERTO  
**Priorità:** P1 (bug reale di planning confermato in `BrainRust/coalesce.rs`)  
**Repository:** `BrainRust/`, `refactored/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

Dal dump esatto di `planned_overlays` in R61:

1. **Due `entity_image` esattamente allo stesso millisecondo (`08:15–08:17`):**
   - `image-diagonal-sweep__maurizio-costanzo__entity_image__01`: **`494953–497454 ms`**
   - `image-float-settle__maria-de-filippi__entity_image__01`: **`494953–497454 ms`**  
   *(Stessa scena `scene-06-una-cronologia`, stesso identico `start_ms=494953` e `end_ms=497454`!)*
2. **Immagine sovrapposta a frase (`07:47–07:53`):**
   - `image-glow-ring-expand__scene-05-lavoro-e-sfera-pu`: **`466760–471760 ms`**
   - `short-phrase-web-highlight-marker-fill__raccontare`: **`467780–473519 ms`**
3. **Anno `1989` sopra testo precedente sfocato (`05:46–05:50`):**
   - `static__non-dobbiamo-inventare-la-cerimonia-attrib` (`336396–350613 ms`, `mixed_chain` con `text_phrase` + `1989`).
4. **Date nude senza etichetta evento:**
   - `scene-03`: `1989` (`203976–208977 ms`, `date_typewriter_month_strike`) — pronunciato in anticipo rispetto a quando si parla dell'evento;
   - `scene-06`: `1989` (`481362–486363 ms`) e `1995` (`486762–491763 ms`) senza descrizione (`"Incontro a Venezia"`, `"Matrimonio a Roma"`);
   - `scene-06`: `2023` (`587231–592232 ms`, `date_typewriter_era_carriage`) senza `"Scomparsa di Maurizio Costanzo"`.
5. **Sync fuori tempo:**
   - *Amici* nominato a `04:48`, logo mostrato verso `07:10` (~2 minuti di ritardo!);
   - `1995` mostrato mentre la voce parla ancora di `1989` (anticipo ~18 s prima di `08:18`).

---

## 2. Causa radice nel codice (file per file)

1. **`BrainRust/overlay-compiler/src/editorial_plan_v2/planner/coalesce.rs` (righe 418–432 e 594–615, introdotto da `aff4f45`)**  
   **Bug confermato:**
   ```rust
   let owned = chain_ownership(&items, &dropped); // snapshot STATICO prima del loop!
   ...
   relayout_images_and_dates(&mut items, &owned, &scene_bounds);
   ```
   Dentro `relayout_images_and_dates`:
   - sia `Maurizio Costanzo` (`entity_image`) sia `Maria De Filippi` (`entity_image`) in scena 6 intersecano `static__1989__mixed-chain__02` (`481362–491763 ms`);
   - entrambi vengono spostati da `fit_image_between_chain_segments` usando lo **stesso snapshot statico** `owned.occupied_non_chain` (che non si aggiorna man mano che il loop sposta gli item!);
   - risultato: entrambi trovano **lo stesso primo gap libero** dopo la chain (`494953–497454 ms`) e si sovrappongono al millisecondo!
   - Inoltre `sequence_scene_image_windows` in `BrainRust/overlay-compiler/src/editorial_plan_v2/planner/mod.rs:339` ha già girato **prima** di `resolve_chain_overlaps_with_scene_ends`, quindi nessuno li ri-separa più!

2. **Ordine delle fasi in `BrainRust/overlay-compiler/src/editorial_plan_v2/planner/mod.rs` (righe 330–390)**  
   Non esiste alcuna asserzione `assert_no_image_window_overlap` o `assert_no_image_text_overlap` dopo `resolve_chain_overlaps_with_scene_ends` (esiste solo `assert_no_entity_text_overlap`). Per questo sia `494953 == 494953` sia `image_glow_ring_expand` vs `text_phrase` (`466760–471760` vs `467780–473519`) passano inosservati.

3. **`mixed_chain` con `text_phrase` + `number` (blur cross-fade)**  
   Quando una `mixed_chain` contiene prima un `text_phrase` e poi un `TIMELINE_DATE_CARD` (`1989`, `2023`), il background sfocato della frase precedente resta visibile sotto la data bianca creando l'effetto sporco visto a `05:46`.

4. **Date nude (`TIMELINE_DATE_CARD`)**  
   Lo schema del planner popola solo `item.Text = "1989"` / `"1995"` / `"2023"`, senza allegare un `event_label` sintetico estratto dalla stessa proposizione (`"Incontro a Venezia"`, `"Nozze a Roma"`, `"Morte di Costanzo"`).

5. **Drift temporale dei loghi/menzioni (es. *Amici*)**  
   Quando un'immagine o un logo viene spostato dal resolver o preso dal pool di una scena successiva senza rispettare un `max_anchor_drift_us`, può finire 1–2 minuti dopo la menzione parlata.

---

## 3. Soluzione strutturale completa (codice)

### A. Fix del bug static snapshot in `BrainRust/overlay-compiler/src/editorial_plan_v2/planner/coalesce.rs`
1. In `relayout_images_and_dates`, trasformare `occupied_non_chain` in un vettore **mutabile** (`mut occupied`): ogni volta che `fit_image_between_chain_segments` assegna una nuova finestra `[new_start, new_end]` a un item, rimuovere la sua vecchia entry e inserire subito `[new_start, new_end]` in `occupied` prima di processare l'item successivo!
2. In `planner/mod.rs`, eseguire una passata di validazione/ri-sequenziamento leggero **dopo** `resolve_chain_overlaps_with_scene_ends` (solo se due `entity_image` / `image` risultano sovrapposte) e aggiungere `assert_no_entity_image_overlap(&items)?` fail-closed.
3. Impedire che `fit_image_between_chain_segments` piazzi un'immagine sopra un `text_phrase` centrato (includere le finestre dei `text_phrase` nei blocker, oppure spostare l'immagine in un gap realmente libero e scartarla se non esiste).

### B. Limite di deriva temporale (`max_anchor_drift_us`)
- Per `entity_image`, `logo` (es. *Amici*) e `TIMELINE_DATE_CARD`: consentire shift solo entro `±3s` dal timestamp parlato (es. `MAX_ANCHOR_DRIFT_US = 3_000_000`). Se entro quella finestra non esiste spazio libero, cedere l'item opzionale anziché mostrarlo 18 s o 2 minuti fuori sincrono.
- Re-ancorare sempre ogni `TIMELINE_DATE_CARD` alla menzione word-level esatta prima di formare la `mixed_chain` (mai mostrare `1995` mentre si narra `1989`).

### C. `event_label` obbligatorio sulle date
- Aggiungere campo `event_label` (2–4 parole estratte dalla proposizione della data) su `TIMELINE_DATE_CARD` quando `AcceptanceProfile == documentary.v1`.
- Rimuovere la sfocatura persistente (`chain_background_blur_px`) della frase precedente quando il segmento successivo è una data: transizione netta `opacity 1→0` prima dell'entrata del nuovo segmento.

---

## 4. Test richiesti (fail-before / pass-after)

1. `BrainRust/overlay-compiler/src/editorial_plan_v2/planner/tests/chains.rs`:
   - Due `entity_image` (`Costanzo`, `Maria`) che confliggono entrambe con la stessa `mixed_chain` (`481362–491763`) → dopo `resolve_chain_overlaps_with_scene_ends` **non** si sovrappongono (`costanzo_end <= maria_start`).
   - Immagine spostata in scena con `text_phrase` occupante `[467780, 473519]` → non invade la finestra della frase.
2. Test drift temporale: logo `Amici` ancorato a `288s` non può essere spostato a `420s`.
3. Test `date_card`: `1989` senza `event_label` fallisce `date_has_event_label` in `documentary.v1`.
4. Test `mixed_chain` `[text_phrase, date_card]`: il `text_phrase` esce completamente (opacity 0, nessun blur residuo) prima che appaia la data.

## 5. Criteri di accettazione

- Zero coppie di `entity_image` sovrapposte allo stesso millisecondo (`08:15`).
- Zero immagini sovrapposte a frasi testuali (`07:48`).
- Zero date `1989`/`1995`/`2023` isolate senza etichetta evento o sopra testo sfocato (`05:46`, `08:02`, `09:48`).
- Ogni anno, ritratto e logo appare entro `±3s` da quando la voce lo nomina.
