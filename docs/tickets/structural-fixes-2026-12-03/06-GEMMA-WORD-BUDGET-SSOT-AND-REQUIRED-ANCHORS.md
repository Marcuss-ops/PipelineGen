# Ticket 06 — Contratto Word-Budget SSOT & Ancore Fattuali Gemma: rispetto hard di `min_words`/`max_words` espliciti e repair bidirezionale pre-TTS

**Data:** 2026-12-03
**Priorità:** **P1** — garantisce il rispetto deterministico dei limiti di parole e dei fatti chiave prima del TTS
**Stato:** IMPLEMENTATO — bounds hard, repair bidirezionale e required facts coperti da test (vedi [09-IMPLEMENTATION-STATUS-2026-12-03.md](./09-IMPLEMENTATION-STATUS-2026-12-03.md)) *(analisi strutturale e piano di risoluzione unificati per [`../2026-12-03-gemma-clip-intro-word-limit.md`](../archive/2026-12-02-03-05/2026-12-03-gemma-clip-intro-word-limit.md) e [`../2026-12-03-gemma-epilogue-minimum-word-limit.md`](../archive/2026-12-02-03-05/2026-12-03-gemma-epilogue-minimum-word-limit.md))*
**Repository coinvolti:** `refactored/` (PipelineGen)
**Job affetto:** `job_1796308028117439827_e657ec50` (`v6`)

---

## 1. Problema ed Evidenza Misurata (2026-12-03)

Sul job `v6` (`gratteri-de-gennaro-listenability-chromatic-aberration-v6.script.json`), nonostante il payload dichiarasse limiti espliciti per segmento:
1. **Sforamento `max_words` sulle intro clip (`contesto-01..23`):** richiesto `target_words: 18, min_words: 15, max_words: 24`. **10 introduzioni su 23 hanno superato `24` parole** (`25–36` parole, picco esatto a **`36` parole** su `contesto-14`), rallentando l'ingresso delle clip originali.
2. **Sforamento verso il basso `min_words` + omissione fatto chiave sull'epilogo (`epilogo-finale-3`):** richiesto `target_words: 70, min_words: 55, max_words: 85`. `epilogo-finale-3` è stato accettato con **sole `46` parole** e ha omesso la data dell'udienza del **`17 dicembre`** per le altre quattro posizioni indicata nel testo fonte del progetto.

---

## 2. Causa Radice (verificata nel codice)

Non è un semplice capriccio del modello: **il validatore stesso ha disattivato entrambi i limiti espliciti del chiamante** a causa di quattro difetti nel codice:

### Difetto 1 — `clipOnlySegments` sovrascrive `max_words: 24` con `Target * 2 = 36` e salta `min_words`!
In `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go:143-166`:
```go
clipOnlySegments := plan.ClipEvidence != nil
for _, segment := range plan.Segments {
    if len(segment.ClipIDs) == 0 {
        clipOnlySegments = false
        break
    }
}
if clipOnlySegments {
    for i, text := range texts {
        budget := segmentBudgetFor(plan, i, settings.segmentTolerancePercent)
        actual := textutil.CountWords(text)
        maxWords := budget.Max // = 24
        if relaxedMax := budget.Target * 2; relaxedMax > maxWords { // 18 * 2 = 36 > 24!
            maxWords = relaxedMax // <-- SOVRASCRITTO A 36!
        }
        if strings.TrimSpace(text) == "" || actual > maxWords { ... }
    }
    return report // <-- RITORNA SENZA CONTROLLARE budget.Min!
}
```
Poiché in `v6` anche gli epiloghi avevano `clip_ids` associati, `clipOnlySegments` era `true` per l'intero job:
- `max_words: 24` è stato silenziosamente alzato a `18 * 2 = 36` (spiegando perché il massimo osservato in `v6` sia stato **esattamente 36 parole**!);
- il controllo `actual < budget.Min` è stato **completamente saltato** per tutti i segmenti, epiloghi inclusi!

### Difetto 2 — `ResolveWordBudget` abbassa sempre `min_words` esplicito con la tolleranza del `-40%`
In `internal/kernel/script/narration_contract.go:91-120`:
- `ResolveWordBudget(target=70, requestedMin=55, max=85, tolerance=40%)` calcola `ToleranceFloorWords(70, 40%) = 42`. Poiché `42 < 55`, imposta `HardMin = 42`!
- Di conseguenza, anche fuori dal ramo `clipOnlySegments` (e nel verdetto finale del runner `clipSceneValidationError`), `46 >= 42` viene considerato valido nonostante l'utente abbia scritto esplicitamente `"min_words": 55`.

### Difetto 3 — Il runner ripara e valida solo i testi troppo corti, mai quelli oltre `max_words`, e usa un word counter diverso
1. In `internal/capabilities/scripts/runner_phase_script_helpers.go:350-491`, `clipSceneNeedsRepair` e `clipSceneValidationError` verificano unicamente `words < minimumWords` e ignorano `budget.Max`. Inoltre `clipSceneRepairImproves` accetta un candidato solo se `WordCount(candidate) > WordCount(current)` (sola espansione, mai compressione).
2. Esistono **tre conteggi parole diversi**: `scriptpkg.WordCount` (kernel/runner), `textutil.CountWords` (`gencore`) e `len(strings.Fields(...))` (`validateMinimumGeneratedOutput`).

### Difetto 4 — Fatti chiave (`17 dicembre`) assenti dal brief locale e privi di gate
- In `v6`, la data `17 dicembre` compariva in `source.source_text` generale ma **non** in `epilogo-finale-3.source_text`, e il contratto `ScriptSegment` non espone un campo `required_anchors` / `required_facts` per verificare deterministicamente che i dati essenziali compaiano nel testo generato prima del TTS.

---

## 3. Piano di Risoluzione Strutturale Completo

### Passo 1 — Unificare il conteggio parole e rendere hard i bounds espliciti (`min_words` / `max_words`)
1. **Unico contatore SSOT:** far delegare `textutil.CountWords` / tutti i check di `gencore` e `runner` alla stessa funzione canonica di `internal/kernel/script` (`scriptpkg.WordCount`).
2. **Semantica chiara in `internal/kernel/script/narration_contract.go` (`ResolveWordBudget`):**
   - Se il chiamante dichiara esplicitamente `segment.MinWords > 0`, **`HardMin = segment.MinWords`** (un `min_words` esplicito è un contratto del chiamante, non un suggerimento scavalcabile del 40%; la tolleranza `SegmentWordsTolerancePercent` si applica **solo** quando `MinWords == 0` e si deriva il pavimento dal solo `TargetWords`).
   - *Nota di compatibilità:* verificare i test esistenti (es. scene lunghe con `target: 600, min_words: 510`); se per i soli paragrafi documentari lunghi senza `max_words` serve un margine morbido, controllarlo con un flag esplicito o applicare il bound esatto ogni volta che il segmento dichiara un range chiuso `[min_words, max_words]`.
3. **Eliminare l'override `Target * 2` su `max_words` esplicito in `segment_validation_rules.go:150-176`:**
   - `if budget.Max <= 0 { maxWords = budget.Target * 2 }`: `Target * 2` vale **solo** come paracadute quando `max_words` non è specificato; se `budget.Max > 0`, il tetto è tassativamente `budget.Max`.
   - Applicare anche nel ramo `clipOnlySegments` il controllo `actual < budget.Min` ogni volta che `segment.MinWords > 0`.

### Passo 2 — Repair bidirezionale (espansione E compressione) prima di TTS e persistenza
In `internal/capabilities/scripts/usecase/gencore/segment_validation.go` e `internal/capabilities/scripts/runner_phase_script_helpers.go`:
1. Estendere il loop di validazione/repair per segmento (prima che il testo raggiunga `SceneTextReady` / TTS!):
   - **Se `actual < budget.HardMin`:** prompt mirato di espansione (*"Attualmente N parole; riscrivi in [Min..Max] parole includendo i dettagli concreti dal brief senza riempitivi"*).
   - **Se `budget.Max > 0 && actual > budget.Max`:** prompt mirato di compressione (*"Attualmente N parole, oltre il massimo di Max; asciuga in [Min..Max] parole in 1–2 frasi dirette mantenendo attribuzione e fatti"*).
2. Aggiornare `clipSceneRepairImproves` e `clipSceneValidationError` per misurare la distanza dall'intervallo `[HardMin, Max]` (un candidato che rientra in `[HardMin, Max]` batte sempre uno fuori range) e **fallire chiuso prima del TTS** se dopo i tentativi di repair il segmento viola ancora `[HardMin, Max]`.
3. Persistere in `script.json` esattamente il testo validato post-repair che viene inviato al TTS.

### Passo 3 — Supporto `required_anchors` per fatti/date obbligatorie nei segmenti
1. Aggiungere in `ScriptSegment` (`internal/kernel/script/script_spec.go`) il campo opzionale `RequiredAnchors []string` (`json:"required_anchors,omitempty"`, es. `["17 dicembre"]`), validato case-insensitive nel validator di segmento prima del TTS (estendendo `clipNarrationHasEvidence` in `segment_validation.go:621`).
2. Se un'ancora richiesta manca nella bozza di Gemma, il prompt di repair la elenca esplicitamente (*"Includi e attribuisci alla fonte il riferimento obbligatorio: 17 dicembre"*), garantendo sia il range di parole sia la completezza fattuale.

---

## 4. Test e Criteri di Accettazione

1. **Unit Test (`internal/kernel/script/` e `internal/capabilities/scripts/usecase/gencore/`):**
   - Con `target_words: 18, min_words: 15, max_words: 24` su un piano `clipOnlySegments`, bozze da `14` o `25` parole vengono **rifiutate** dal validator e inviate al repair di espansione/compressione; nessuna bozza `> 24` parole può uscire accettata.
   - Con `target_words: 70, min_words: 55, max_words: 85` e `required_anchors: ["17 dicembre"]`, una bozza da `46` parole o priva di `"17 dicembre"` viene rifiutata e riparata fino a rientrare in `55–85` parole con l'ancora presente.
2. **Verifica live su fixture a 23 intro + 3 epiloghi:**
   - 23/23 `contesto-*` tra `15` e `24` parole; 3/3 `epilogo-finale-*` tra `55` e `85` parole con citazione attribuita del `17 dicembre`; identità byte-per-byte tra `script.json` e testo sintetizzato in TTS.
