# P0-01 — Prompt leak, meta-narrazione ripetitiva, date incomplete ed entità generiche

**Stato:** APERTO  
**Priorità:** P0 (critico — distrugge la credibilità del video)  
**Repository:** `refactored/`

---

## 1. Evidenza fattuale in R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`)

Nel payload live del job `maria-r61-join-20261229`, le note di disambiguazione tecnica e i vincoli di fact-checking sono stati passati direttamente in `source.source_text` e `source.guidelines` con istruzione esplicita di conservarli:

- `source.source_text`:
  - `«Non aggiungere dialoghi, cause private, dettagli non pubblici o citazioni testuali. Distingui sempre i fatti pubblici dalle interpretazioni editoriali. Canary tecnico di disambiguazione: Pavia, Italia è distinta da Pavia, Iloilo nelle Filippine; Uomini e donne e C’è posta per te sono titoli di programmi; Amici compare sia con il contesto esplicito di programma sia senza contesto sufficiente; Milano è un toponimo anche quando compare accanto a un titolo televisivo.»`
- `source.guidelines`:
  - `«conserva nel testo della scena i termini di disambiguazione geografica senza presentarli come fatti biografici su Maria.»`
- `media_plan.extraction.important_phrases`: contiene direttamente frasi meta-editoriali (`«La prudenza lascia visibile la differenza tra un fatto riportato, una memoria televisiva e una lettura successiva»`, `«Basta registrare l’incontro e la proposta...»`, `«È possibile invece riconoscere un fatto...»`), finite poi verbatim negli overlay!

**Difetti visibili/udibili in R61:**
- `[01:26–01:32]` *«Per il controllo geografico, Pavia in Lombardia, Italia, va risolta come città lombarda.»*
- `[03:02–03:11]` *«I titoli Uomini e Donne e C'è posta per te restano programmi, non luoghi. Un caso separato nomina Pavia. Il Lilo nelle Filippine.»*
- `[04:48–04:53]` *«Amici con il contesto della trasmissione è un programma. Senza contesto resta ambiguo.»*
- `[05:38–05:44]` overlay `mixed_chain` `static__non-dobbiamo-inventare-la-cerimonia-attrib` (`336396–350613 ms`): *«non dobbiamo inventare la cerimonia, attribuire pensieri ai presenti o aggiungere particolari familiari non necessari»*.
- `[06:19–06:24]` *«Milano resta un luogo anche quando è nominata accanto al titolo Uomini e Donne.»*
- `[06:36–06:38]` `static__societa__mixed-chain__01` (`395800–398301 ms`): `detected_entities` ha `ORG 'società'` (`local:5617466856362994:org_170`, confidenza `0.30`).
- `[05:12]` / scena 4: `detected_entities` estrae `DATE '28 agosto'` senza anno (`local:fe468fccee9be6c9:date_104`), anche se nei fatti esiste `28 agosto 1995`.
- Meta-narrazione su 10:32: solo 4–5 fatti reali spalmati su 6 scene con loop di istruzioni redazionali.

---

## 2. Causa radice nel codice (file per file)

1. **`refactored/internal/kernel/script/editorialdirective.go` (righe 29–43)**  
   `editorialDirectiveRE` intercetta solo verbi imperativi ristretti (`ricostruisci`, `apri con`, `chiudi con`, `non leggere`, `evita di`, `scrivi`, `inserisci`, `descrivi`, `narra`, `parti da`, `concludi con`). **Non** intercetta:
   - regole meta-redazionali in prima persona plurale o modale (`non dobbiamo inventare`, `non aggiungere`, `va risolta come`, `devono restare`, `il documentario deve`, `le fonti vanno`);
   - note tecniche di disambiguazione (`per il controllo geografico`, `canary tecnico`, `senza contesto resta ambiguo`, `resta un luogo`, `restano programmi`);
   - riferimenti di policy/verifica (`distingui sempre i fatti`, `la prudenza lascia visibile`).

2. **`refactored/internal/capabilities/scripts/editorialgate/editorial_gate.go` (righe 247–256, 749–757)**  
   `sourceDirectives` scansiona solo `cfg.SourceTexts` usando `scriptpkg.FindEditorialDirectives(text)`. Non scansiona `important_phrases` / `overlay_items[].text` né rifiuta testi ad alta densità meta-editoriale / basso rapporto fatti-durata.

3. **`refactored/internal/capabilities/scripts/overlayplan/entity_annotations.go` (righe 176–184)**  
   `blockedEntitySurface` delega a `profiles.EntityBlocklist(language)`. Sostantivi comuni italiani come `"società"`, `"azienda"`, `"programma"`, `"trasmissione"`, `"rete"`, `"coppia"`, `"storia"` non vengono filtrati e arrivano a `EntityTimeline` e `mixed_chain` come `ORG` (`org_170`, confidenza `0.30`).

4. **`refactored/internal/capabilities/scripts/payloadcheck/payloadcheck.go`**  
   Nessun errore preflight quando un payload marcato come produzione (non `canary_debug`) inserisce istruzioni di disambiguazione o direttive meta-editoriali dentro `source_text` o `important_phrases`.

---

## 3. Soluzione strutturale completa (codice)

### A. Separare il contratto del payload (`source_text` vs vincoli tecnici)
- Non mettere **mai** note di disambiguazione in `source.source_text` o `guidelines` per la voce narrante.
- Introdurre un campo non narrabile (es. `entity_disambiguation_hints` / `editorial_constraints`, letto solo da linker/geocoder/test harness e mai passato al prompt di prosa del TTS o a `important_phrases`).
- Per i test tecnici di disambiguazione (`Pavia, Iloilo`), eseguirli come **unit/integration test** del geocoder o come run con flag esplicito `allow_technical_canary_narration: true`, **mai** nel flusso standard `documentary.v1`.

### B. Estendere `FindEditorialDirectives` in `refactored/internal/kernel/script/editorialdirective.go`
Aggiungere una seconda espressione regolare ad alta precisione (`metaEditorialLeakRE`) mantenendo `editorialDirectiveRE` per compatibilità:
- Clausole di controllo/disambiguazione: `per il controllo geografico`, `canary tecnico`, `va risolt[oa] come`, `senza contesto (?:resta|risulta) ambigu[oa]`, `restano? (?:programmi|luoghi|toponimi), non (?:luoghi|persone|programmi)`, `non dobbiamo inventare`, `attribuire pensieri ai presenti`, `non aggiungere (?:dialoghi|dettagli|particolari|citazioni)`.
- Esporre anche `Kind` (`"imperative"` | `"disambiguation_leak"` | `"production_rule"`) su `EditorialDirective` così il report indica esattamente quale regola ha scattato.

### C. Estendere `editorial_gate.go`
- In `sourceDirectives` (righe 749–757) e in un nuovo controllo `overlayTextDirectives(cfg.Items)`: scansionare **sia** il testo narrato **sia** ogni `item.Text` / `segment.Text` di `text_phrase`, `phrase_chain`, `mixed_chain` prima del render.
- Con `AcceptanceProfile == ProfileDocumentaryV1` e `Policy == PolicyStrict`, **fail closed** su qualunque match `"disambiguation_leak"` o `"production_rule"`.
- Aggiungere controllo densità/ripetizione (`meta_narration_ratio` / `fact_density`): segnalare o rifiutare scene che contengono solo frasi metodologiche senza date/entità/eventi concreti, così 4–5 fatti generano uno script asciutto da ~3–4 minuti invece di 10:32 ripetitivi.

### D. Bloccare i sostantivi generici come `ORG` (`entity_annotations.go` + profilo `linguistics`)
- Aggiungere nella blocklist italiana (`profiles.EntityBlocklist("it")`) i sostantivi generici: `società`, `azienda`, `impresa`, `rete`, `emittente`, `programma`, `trasmissione`, `fonte`, `fonti`, `coppia`, `evento`, `storia`, `racconto`.
- In `entity_annotations.go`, rifiutare qualsiasi `ORG` unlinked (`link_status == "unlinked"`) con `confidence <= 0.35` e una sola parola minuscola.

### E. Coerenza date complete in scena
- Quando `script_params` / `source_text` contiene una data completa (`28 agosto 1995`), un controllo pre-render (`incomplete_date_mention`) segnala se la frase chiave cita `"28 agosto"` senza anno nello stesso blocco narrativo (senza inventare l'anno se la fonte non lo contiene).

---

## 4. Test richiesti (fail-before / pass-after)

1. `refactored/internal/kernel/script/editorialdirective_test.go`:
   - Tutte e 5 le frasi reali di R61 (`01:26`, `03:02`, `04:48`, `05:38`, `06:19`) devono essere rilevate da `FindEditorialDirectives`.
   - Frasi documentaristiche legittime in italiano (es. *«Nel 1989 si incontrarono a Venezia durante un convegno»*) devono restituire `0` match.
2. `refactored/internal/capabilities/scripts/editorialgate/editorial_gate_test.go`:
   - Un overlay `mixed_chain` contenente *«non dobbiamo inventare la cerimonia»* deve far fallire `documentary.v1` strict.
3. `refactored/internal/capabilities/scripts/overlayplan/entity_annotations_test.go`:
   - `"società"` con `type=ORG, link_status=unlinked, confidence=0.30` deve essere scartata.
4. `payloadcheck`:
   - Un payload `documentary.v1` con note di disambiguazione in `source_text` viene rifiutato prima di TTS.

## 5. Criteri di accettazione

- Zero occorrenze di note di controllo/disambiguazione o regole redazionali nello script narrato, nell'audio TTS e in qualsiasi overlay.
- Zero `ORG` basati su nomi comuni (`società`, `programma`, ecc.).
- Data di nozze completa (`28 agosto 1995`) coerente nella frase chiave.
- Test sopra verdi + nuovo run canary senza frasi meta-editoriali.
