# FX-01 · Effetti render troppo forti: profilo `light` e budget di distorsione

**Stato:** CHIUSO-CODICE (da distribuire e certificare live)
**Priorità:** P0
**Area:** rendering / validazione payload / effetti visivi
**Origine:** 2026-12-27

## Evidenza

I due video finali richiesti dall'operatore sono stati renderizzati con questi
effetti (payload salvato in `job_payloads`, verificato con `sqlite3` sul DB
`data/jobs/jobs.db.sqlite`):

| Job | Progetto | Effetti applicati |
|---|---|---|
| `job_1798320749869660179_aae0ccdc` | `mayweather_ep02_50cent_passport_lawsuit_20261226` | `glitch amount=0.35 seed=7`, `chromatic_aberration amount=2.4`, `gaussian_blur radius=1.0` |
| `job_1798338567443333712_21ec0142` | `jakepaul_ep03_ksi_ring_storm_wembley_20261226` | `bloom radius=15 intensity=0.37 threshold=0.87`, `glitch amount=0.35 seed=29`, `chromatic_aberration amount=2.1` |

Configurazione completa del render (stesso DB):

- `foreground_scale_percent`: 83 / 82
- `background`: `{"mode":"blur_source","blur_px":18,"zoom":1.08}` / `{"blur_px":13,"zoom":1.06}`
- `effects`: stack sopra descritto
- `source_frame`: bordo 4–5 px, stroke 1.5–2 px, shadow 14–16 px

Il risultato è un video poco leggibile: il glitch a 0.35 è al limite della
soglia di percezione minima, la aberrazione cromatica a 2.4 px sposta i canali
colore sull'intero frame, il blur a 1 px ammorbidisce ogni clip e il bloom
alza ulteriormente l'alone. L'operatore ha chiesto di rifare i due job con
effetti più leggeri.

### Cause nel codice

1. **`internal/kernel/script/effect_perceptibility.go`** definisce solo un
   *floor* di visibilità (`glitch 0.35`, `chromatic_aberration 2`,
   `bloom 12 / 0.35`, `gaussian_blur 1`). Non esiste alcun tetto, né un
   punteggio di distorsione complessiva, né un modo per dichiarare "effetto
   leggero". I valori usati sono esattamente al floor o poco sopra, quindi
   il preflight non segnala nulla e il payload passa.
2. **`internal/kernel/script/generation_effect_validation.go:210`** accetta
   range larghi: `glitch amount in [0,1]`, `chromatic_aberration amount in
   [-128,128]`, `gaussian_blur radius in [0,256]`, `bloom intensity in [0,4]`.
   Un payload può legalmente chiedere effetti che rendono il video illeggibile.
3. **`internal/capabilities/scripts/payloadcheck/payloadcheck.go:253`**
   `effectPerceptibilityWarnings` emette solo warning di invisibilità (sotto
   il floor), mai warning di "troppo forte" o di sommatoria di effetti.
4. **`internal/kernel/script/output_spec.go:209-223`** `VideoRenderSpec` non
   contiene un campo `effect_profile` né un budget. Il payload non può
   dichiarare l'intensità globale richiesta.

## Soluzione strutturale file per file

### 1. `internal/kernel/script/output_spec.go`

Aggiungere a `VideoRenderSpec` (dopo `Effects`, riga ~223) il campo che
seleziona il profilo di intensità:

```go
// EffectProfile is the requested intensity envelope for Effects:
// "clean" (no effect), "light" (default for longform documentary),
// "standard", "strong". Empty keeps backward-compatible legacy validation.
EffectProfile string `json:"effect_profile,omitempty"`
```

Aggiungere il metodo di normalizzazione/validazione del vocabolario
(`"" | clean | light | standard | strong`).

### 2. `internal/kernel/script/effect_perceptibility.go`

Aggiungere i tetti del profilo `light` e una funzione di severità. Non
sostituire il floor: il floor serve a evitare effetti invisibili, il tetto
serve a evitare effetti che distruggono la leggibilità.

```go
type effectCap struct {
    field string
    max   float64
    value func(VideoClipEffectSpec) float64
}

// effectLightCaps: valori massimi del profilo "light". Il profilo strong
// resta senza tetto (solo range del contratto).
var effectLightCaps = map[string][]effectCap{
    "glitch":               {{field: "amount", max: 0.10, value: amount}},
    "chromatic_aberration": {{field: "amount", max: 1.0, value: absAmount}},
    "gaussian_blur":        {{field: "radius", max: 0.40, value: radius}},
    "bloom":                {{field: "radius", max: 12, value: radius}, {field: "intensity", max: 0.20, value: intensity}},
    "scanlines":            {{field: "amount", max: 0.10, value: amount}},
}

func EffectProfileWarnings(profile string, effects []VideoClipEffectSpec) []string {
    if profile != "light" {
        return nil
    }
    var out []string
    for i, e := range effects {
        for _, cap := range effectLightCaps[e.Type] {
            if v := cap.value(e); v > cap.max {
                out = append(out, fmt.Sprintf(
                    "EFFECT_TOO_HEAVY: effects[%d] %s.%s=%.3f supera il tetto light %.3f",
                    i, e.Type, cap.field, v, cap.max))
            }
        }
    }
    return out
}
```

Aggiungere anche una somma dei pesi (es. `glitch 0.35` + `chromatic 2.4` +
`blur 1.0` = 3 effetti contemporanei) e bloccare nel profilo `light` più di
un effetto pesante; nel payload LIGHT della sessione è stato usato solo
`vignette` con `amount=0.10` (sotto il tetto) e nessun effetto di
distorsione.

### 3. `internal/kernel/script/generation_effect_validation.go`

Aggiungere la validazione del profilo e collegarla al punto di ingresso già
esistente:

```go
func ValidateVideoClipEffectProfile(profile string, effects []VideoClipEffectSpec) error {
    switch profile {
    case "", "clean", "light", "standard", "strong":
    default:
        return fmt.Errorf("effect_profile %q non valido", profile)
    }
    if profile == "light" || profile == "clean" {
        for i, e := range effects {
            if profile == "clean" && e.Type != "" {
                return fmt.Errorf("effects[%d] dichiarato con profile clean", i)
            }
            for _, w := range EffectProfileWarnings(profile, []VideoClipEffectSpec{e}) {
                return fmt.Errorf("effects[%d]: %s", i, w)
            }
        }
    }
    return nil
}
```

Chiamarla in **`internal/kernel/script/generation_validation.go:157`** accanto
a `ValidateVideoClipEffects`:

```go
if err := ValidateVideoClipEffects(item.Output.Render.Effects, item.Output.Render.Grid); err != nil {
    return err
}
if err := ValidateVideoClipEffectProfile(item.Output.Render.EffectProfile, item.Output.Render.Effects); err != nil {
    return err
}
```

In questo modo il gate è unico: `script.generate`, `clip.render` (che delega a
`ValidateClipEffects` in `internal/capabilities/cliprender/effects.go:10`) e
preflight condividono lo stesso contratto.

### 4. `internal/capabilities/scripts/payloadcheck/payloadcheck.go`

In `effectPerceptibilityWarnings` (riga ~253) aggiungere i warning di
severità, così l'operatore li vede prima del render:

```go
for _, warning := range scriptpkg.EffectProfileWarnings(
    item.Output.Render.EffectProfile, item.Output.Render.Effects) {
    out = append(out, ref+": "+warning)
}
```

### 5. `internal/app/wiring/localizedrender/localized_render_request.go`

`validateLocalizedRenderEffects` (riga 439) chiama già
`cliprender.ValidateClipEffects`; non serve un secondo catalogo. Aggiungere
solo la proiezione del profilo se il payload `clip.render` lo supporta, oppure
lasciare il gate a monte su `script.generate`. Non duplicare la tabella.

### 6. Test

Aggiungere in `internal/kernel/script/effect_perceptibility_test.go`:

```go
func TestEffectProfileLightRejectsHeavyDocumentaryStack(t *testing.T) {
    err := ValidateVideoClipEffectProfile("light", []VideoClipEffectSpec{
        {Type: "glitch", Amount: 0.35},
        {Type: "chromatic_aberration", Amount: 2.4},
        {Type: "gaussian_blur", Radius: 1},
    })
    require.ErrorContains(t, err, "EFFECT_TOO_HEAVY")
    require.NoError(t, ValidateVideoClipEffectProfile("light", []VideoClipEffectSpec{
        {Type: "vignette", Amount: 0.1, Radius: 0.9, Softness: 0.7},
    }))
}
```

E in `internal/capabilities/cliprender/effects_test.go` un caso che conferma
che lo stesso payload viene rifiutato anche dal boundary cliprender.

## Prova di chiusura

Eseguita il 2026-12-27 sul checkout locale (server di produzione ancora su `d168ba015`, quindi la prova live richiede deploy):

```text
go test ./internal/kernel/script ./internal/capabilities/scripts/payloadcheck ./internal/capabilities/cliprender -count=1
ok  github.com/Marcuss-ops/PipelineGen/internal/kernel/script
ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck
ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender
```

Implementazione: `output_spec.go` ha `EffectProfile`; `effect_perceptibility.go` ha `effectLightCaps` ed `EffectProfileWarnings`; `generation_effect_validation.go` ha `ValidateVideoClipEffectProfile`; `generation_validation.go:157` e `payloadcheck.go:253` sono collegati; test `TestEffectProfileLightRejectsHeavyDocumentaryStack` e `TestEffectProfileWarningsCoverHeavyStackWithoutBlocking` verdi.


1. `cd refactored && go test ./internal/kernel/script ./internal/capabilities/cliprender ./internal/capabilities/scripts/payloadcheck -count=1` verde.
2. `VELOX_PREFLIGHT_ONLY=1 scripts/with-velox-auth scripts/submit-and-poll.sh <payload-heavy> <project> --allow-server-revision`
   deve rispondere con errore `EFFECT_TOO_HEAVY` (o warning bloccante con
   `--strict`).
3. I payload LIGHT già preparati devono passare il preflight senza warning di
   effetto e i due job LIGHT devono completare con `SUCCEEDED`.


## Correzione dopo verifica completa (2026-12-27)

- `EffectProfileWarnings` ora emette `EFFECT_TOO_HEAVY` solo per profili ESPLICITI `light`/`clean`. I payload archiviati senza `effect_profile`, inclusa la reference canonicale di compilazione, restano puliti: il warning non cambiava il modo in cui quei byte furono prodotti e faceva fallire `cmd/payloadlint`.
- Test aggiornato: heavy stack con `light` produce ancora gli warning; profilo vuoto e profilo `strong` non ne producono.
