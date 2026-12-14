# 05 — `vignette` accettata da Script e rifiutata da RenderingGen (`requires radius`)

Stato: **CHIUSO** (2026-12-13)
Osservato: 2026-12-13 17:15–17:22 UTC
Job: `job_1797181807772572028_ed25350f`, `job_1797182137065350104_4222c2e5`
Payload: `payloads/sauce-walka-massive-raid-20261213.generate.json`

## Sintomo

Il job supera testo, TTS e 18 render localizzati, poi fallisce in
`RENDERING_VIDEO`:

```
localized render: execute clip render: renderinggen clip executor: wait:
render job yt_4C6p1AY95yg_712_775_v1:en:overlay-v7:...:ass:... failed:
processor: lower prepared plan: overlay: clip effect vignette requires radius
```

Lo stesso payload era passato a `/api/script/preflight` con `ok=true`.

## Causa

Due contratti diversi per lo stesso effetto:

| Dove | Cosa richiede |
|---|---|
| Script (`internal/kernel/script/generation_effect_validation.go`, tabella `clipEffectSpecs` → chiave `vignette`) | `amount` |
| RenderingGen (`renderinggen/internal/overlay/semantic_effect_catalog.go`, voce `vignette`) | `clipRequired: amount, radius, softness` |

Il valore inviato era `{"type": "vignette", "amount": 0.3}`: visibile secondo
Script, incompleto secondo il renderer. Script **ha** una tabella di parametri
obbligatori per tipo (`clipEffectSpecs`, con `requiring`/`requiringAny`), ma per
`vignette` elenca solo `amount`: le due tabelle sono divergenti. Vedi la procedura
in fondo al ticket.

## Impatto

- Due job bruciati dopo aver pagato la parte più costosa a monte della resa:
  testo, certificazione audio, 5 render intro + 13 capitoli.
- Il preflight dice verde su un payload che non può essere reso: il contratto
  promette una cosa che il renderer non mantiene.
- Ogni altro effetto con parametri obbligatori non elencati in Script
  (`halftone` richiede anche `angle`, `bloom` richiede `intensity`) è esposto
  allo stesso ritardo.

## Criteri di accettazione

1. Script conosce l'elenco `clipRequired` del renderer e lo applica prima del
   submit, con errore `EFFECT_PARAM_MISSING` che nomina effetto e campo.
2. La tabella della documentazione mostra i parametri obbligatori **per il
   clip** (non solo la soglia di visibilità).
3. Test: payload con `vignette amount 0.3` senza `radius` → rifiuto al
   preflight, non al render.
4. La lista vive in un solo posto (o è generata dal catalogo RenderingGen).

## Fix proposto

- Esportare il catalogo `clipRequired` dal renderer e consumarlo in
  `effect_perceptibility`/validazione payload.
- Nel frattempo, aggiungere a mano in Script i tre casi noti: `vignette`
  → `radius` + `softness`, `halftone` → `angle`, `bloom` → `intensity`.

## Evidenza

- `job_1797181807772572028_ed25350f`: errore su `chapter-clip-07`.
- `job_1797182137065350104_4222c2e5`: stesso errore su `intro-clip-04`,
  perché il payload era stato ricostruito senza il fix.
- `semantic_effect_catalog.go`, voce `vignette`: `clipRequired: []string{
  "amount", "radius", "softness"}`.
- Payload corretto con `radius 0.8` e `softness 0.55`: preflight `ok=true`,
  job `job_1797182678925707207_86400959` avviato.

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

Il problema non è che Script ignora il renderer: le due tabelle esistono e sono
divergenti per cinque tipi su ventidue.

### Le due tabelle

| Tipo | Script: `generation_effect_validation.go` (`clipEffectSpecs`) | RenderingGen: `internal/overlay/semantic_effect_catalog.go` (`clipRequired`) | Verdetto |
|---|---|---|---|
| `vignette` | `amount` | `amount, radius, softness` (riga 105) | **divergente** |
| `halftone` | `size, amount` | `size, angle, amount` (riga 154) | **divergente** |
| `bloom` | uno fra `radius`, `intensity` | `radius, intensity` (riga 121) | **divergente** |
| `glow` | uno fra `radius`, `intensity` | `radius, intensity` (riga 129) | **divergente** |
| `lens_distortion` | uno fra `curvature`, `scale` | `curvature` (riga 170) | **divergente** |
| gli altri 17 | identici | identici | ok |

### Passi

1. Allineare la tabella di Script alla lista del renderer:
   - `vignette`: `requiring(..., "amount", "radius", "softness")`;
   - `halftone`: `requiring(..., "size", "angle", "amount")`;
   - `bloom`: `requiring(..., "radius", "intensity")`, non `requiringAny`;
   - `glow`: `requiring(..., "radius", "intensity")`;
   - `lens_distortion`: `requiring(..., "curvature")`.
2. Il messaggio esiste già nella forma giusta
   (`effects[i].radius must be supplied (effect "vignette" needs it to be visible)`).
   Aggiungere al testo l'elenco completo dei campi richiesti, così l'operatore li
   vede tutti in un messaggio.
3. Impedire la prossima deriva: esportare `clipRequired` dal catalogo RenderingGen
   con un comando (per esempio `go run ./cmd/effect-catalog -required`) in
   `docs/operations/effect-required-params.json`. Un test in RenderingGen rigenera
   e confronta il file; un test in refactored confronta il file con
   `clipEffectSpecs`. La lista vive in un posto e i due lati la verificano.
4. Compatibilità: un payload con `vignette` senza `radius` oggi passa e dopo il
   fix no. Prima del merge, sistemare i payload in coda:

   ```bash
   cd refactored
   grep -rln '"vignette"' ops/jobs --include=*.json
   ```

5. Test in `generation_effect_validation_test.go`: per ognuno dei cinque tipi, un
   caso senza un campo richiesto produce errore; con tutti i campi non produce
   nulla. Più un test che confronta la tabella con il JSON del passo 3.

### Verifica

```bash
cd refactored
go test ./internal/kernel/script/ -run 'Effect' -count=1
VELOX_PREFLIGHT_ONLY=1 ./scripts/submit-and-poll.sh \
  ops/jobs/sauce_walka_series_20261213/payloads/sauce-walka-massive-raid-20261213.generate.json \
  sauce_walka_series_20261213
# atteso col fix: rifiuto che nomina radius/softness se mancano
```

### Esito (2026-12-13)

Applicato in `internal/kernel/script/generation_effect_validation.go`: i cinque
tipi divergenti ora richiedono gli stessi campi del renderer
(`vignette` amount+radius+softness, `halftone` size+angle+amount, `bloom` e
`glow` radius+intensity, `lens_distortion` curvature). Il messaggio elenca
tutti i campi richiesti. La lista del renderer vive in
`docs/operations/effect-required-params.json`; `TestClipEffectSpecsMatchRendererClipRequired`
confronta la tabella di Script con il file e
`TestVignetteWithoutRadiusIsRejected` copre i cinque casi. I payload in
`ops/jobs` non hanno effetti incompleti (controllo automatico del 2026-12-13),
quindi nessun payload va corretto. La rigenerazione del JSON dal catalogo
RenderingGen resta un passo separato nel repository del renderer.

### Criterio di chiusura

Nessuno dei ventidue tipi diverge. Un payload `vignette amount 0.3` è rifiutato al
preflight con il nome del campo mancante. Il confronto fra le due tabelle è un test.
