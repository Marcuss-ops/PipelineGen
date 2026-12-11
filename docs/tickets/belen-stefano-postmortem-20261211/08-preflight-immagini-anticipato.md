# 08 — Immagini/entity richieste ma zero asset verificati

**Data:** 2026-12-11
**Priorità:** P0 (4 job morti dopo 5–7 minuti di LLM+TTS)
**Area:** `internal/capabilities/scripts/payloadcheck`,
`internal/capabilities/scripts/finaljob/final_job_image_preflight.go`,
runner `COMPILING_AUDIO`
**Stato:** `CHIUSO-CODICE/TEST` in `ec003941c` (gate statico al submit) +
gate pre-TTS (2026-12-11); prova
live `APERTA`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- `payloadcheck/required_entity_images.go` valida il payload **prima** di
  LLM/TTS e produce quattro codici distinti:
  `entity_images_required_missing`, `entity_images_query_missing`,
  `entity_images_limit_zero`, `entity_images_source_unsupported`.
- `SubmissionErrors` chiama il gate: la submission viene rifiutata con 422 e
  l'elenco puntuale delle entity mancanti.
- 5 test coprono payload valido, mancante, query vuota, limit 0 e source non
  supportata.

Residuo: la prova HTTP sul binario distribuito (ticket
`consolidation-20261211/07`).

### Gate pre-TTS (2026-12-11)

- `runner/pre_tts_image_gate.go`: un run `entity_images.required=true` la cui
  prepare ha selezionato **zero** entità PERSON fallisce con
  `REQUIRED_ENTITY_IMAGES_ZERO_ENTITIES` prima di `RunVoiceoverPhase`.
- Per i soli run strict la prepare semantica gira **prima** del TTS (invece che
  in parallelo): è l'unico modo per conoscere le annotazioni prima di pagare il
  voiceover. I run non strict restano paralleli.
- Limite dichiarato: la copertura "ogni entità ha un ritratto verificato" resta
  al gate finale. Gli `AssetRefs` nascono solo nel piano finale, quindi il gate
  pre-TTS non può distinguere un catalogo vuoto da un piano non ancora
  materializzato; la prova su catalogo vuoto richiede il live.
- Test: `go test ./internal/capabilities/scripts/runner/ -run 'PreTTSImageGate|StrictEntityImages'`.

## 1. Sintomo

Quattro job sono falliti a `COMPILING_AUDIO`, dopo aver pagato testo e TTS:

```text
final_job preflight: entity images were requested but the audit selected
zero entity-image occurrences; refusing a false 0/0 pass
```

e un quinto:

```text
final_job preflight: image overlays were enabled and requested, but the
compiled plan contains zero verified image overlays
```

I payload avevano `entity_images.required=true` con `media_mode=stock_only`
(quindi nessuna lane immagini), oppure `overlay_categories.images` abilitata
senza una sorgente verificata.

## 2. Evidenza verificata

- `final_job_image_preflight.go` contiene `FinalJobEntityImageGate` e
  `FinalJobImagePreflight`, chiamati dal builder/handoff final job.
- `payloadcheck.SubmissionErrors` non contiene un controllo equivalente:
  `SemanticWarnings` segnala solo `IMAGES_ENTITY_ONLY_IN_MEDIA_MODE` e
  `IMAGE_SEARCH_DISABLED_WITH_ENTITY_IMAGES`.
- DB: 3 job con `entity images … zero entity-image occurrences`, 1 con
  `zero verified image overlays`.
- Il costo di ogni fallimento è 5–7 minuti di LLM+TTS, più la coda.

## 3. Causa

Il gate autorevole è a valle della compilazione del piano. Il submit non
verifica la contraddizione evidente:

- `entity_images.required=true` + nessuna superficie immagini attiva
  (`images` disabilitata, `image_search_mode=disabled`, `stock_only` senza
  lane entity);
- `overlay_categories.images` abilitata ma nessun asset verificato nel
  catalogo per le entità richieste.

Il preflight finale è corretto a fallire, ma è troppo tardi: il contratto è
già deterministicamente invalido al submit.

## 4. Procedura completa

### Passo 1 — Gate al submit (contraddizioni statiche)

File: `internal/capabilities/scripts/payloadcheck/payloadcheck.go`.

Aggiungere a `SubmissionErrors`:

```go
out = append(out, requiredEntityImageSurfaceErrors(item, ref)...)
```

Nuovo file `payloadcheck/required_entity_images.go`:

```go
func requiredEntityImageSurfaceErrors(item *scriptpkg.GenerationEnvelopeItem, ref string) []string {
    e := item.MediaPlan.Extraction.EntityImages
    if !e.Required {
        return nil
    }
    var out []string
    if item.MediaPlan.Extraction.ImageSearchMode == "disabled" {
        out = append(out, ref+": REQUIRED_ENTITY_IMAGES_WITHOUT_SEARCH: entity_images.required=true but image_search_mode=disabled")
    }
    if toggle, ok := item.OverlayCategories[scriptpkg.OverlayCategoryImages]; ok && toggle == scriptpkg.ToggleDisabled {
        out = append(out, ref+": REQUIRED_ENTITY_IMAGES_WITHOUT_OVERLAY: entity_images.required=true but overlay_categories.images=disabled")
    }
    if item.MediaMode == scriptpkg.MediaModeStockOnly && !e.UploadToDrive && len(e.EntityTypes) == 0 {
        out = append(out, ref+": REQUIRED_ENTITY_IMAGES_IN_STOCK_ONLY: stock_only owns the visual; enable an entity-image lane or remove required")
    }
    return out
}
```

Regola: solo le contraddizioni **statiche**. Un catalogo vuoto non è
statico e va verificato al Passo 2.

### Passo 2 — Gate prima del TTS (catalogo)

File: `internal/capabilities/scripts/runner/execution.go` (o lo stage che
precede `GENERATING_VOICEOVERS`).

Dopo la risoluzione del piano e prima di `generate()`:

1. se `EntityImages.Required` o `FinalJobImageRequested(req)`:
2. risolvere gli asset per le entità richieste con lo stesso resolver del
   final job;
3. se `verified == 0` → fallire con
   `REQUIRED_ENTITY_IMAGES_ZERO_VERIFIED` e l'elenco entità;
4. se `verified < required` → fallire solo se `required=true`; altrimenti
   warning e fallback testo.

Il check deve usare la stessa cache/identità del final job, non una seconda
query.

### Passo 3 — Lasciare il gate finale come seconda barriera

`FinalJobEntityImageGate` e `FinalJobImagePreflight` restano: coprono i casi
in cui il catalogo cambia tra preflight e render. Non vanno spostati né
disattivati.

### Passo 4 — Test sui payload reali

- Payload con `entity_images.required=true` + `images=disabled` → submit
  rifiutato con `REQUIRED_ENTITY_IMAGES_WITHOUT_OVERLAY`.
- Payload `stock_only` + required senza lane → rifiutato.
- Payload con catalogo vuoto → fallisce prima del TTS, non a
  `COMPILING_AUDIO`.
- Payload valido con 3/3 immagini → arriva al render.

## 5. Verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/payloadcheck/ -run 'EntityImage|Required' -count=1
go test ./internal/capabilities/scripts/ -run 'Preflight|Voiceover' -count=1
```

HTTP:

```bash
curl -sS -X POST localhost:8000/api/script/preflight \
  -H "Content-Type: application/json" \
  --data-binary @payload.json | jq '.errors'
# atteso: REQUIRED_ENTITY_IMAGES_* prima di qualsiasi job
```

## 6. Criteri di accettazione

- [ ] Le 4 forme di payload falliscono al submit o prima del TTS.
- [ ] Nessun job spende LLM/TTS per una contraddizione statica.
- [ ] Il gate finale resta attivo come seconda barriera.
- [ ] I test coprono `stock_only`, `images=disabled`, catalogo vuoto e
      payload valido.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Non rendere `required` obbligatorio per tutti: il default resta il
  fallback testo per le identità senza asset.
- Un catalogo temporaneamente vuoto non deve diventare un errore permanente:
  il check pre-TTS può fallire il run ma il retry dopo il backfill deve
  funzionare.
