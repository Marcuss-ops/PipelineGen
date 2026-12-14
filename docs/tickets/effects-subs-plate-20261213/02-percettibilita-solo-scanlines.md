# 02 — Avviso di percettibilità solo per `scanlines`

**Stato:** RISOLTO in `2fcfeb105`
**Priorità:** P1
**Impatto:** payload con effetti invisibili passano il preflight senza avviso.

## Sintomo

Il preflight accetta `chromatic_aberration amount 0.18`, `glitch 0.22` e
`bloom radius 18, intensity 0.28` senza dire nulla. Il render finisce SUCCEEDED
e l'effetto non si vede.

## Causa

`internal/kernel/script/effect_perceptibility.go`:

```go
func EffectPerceptibilityWarnings(e VideoClipEffectSpec) []string {
	if !strings.EqualFold(strings.TrimSpace(e.Type), "scanlines") {
		return nil
	}
	...
}
```

Ogni tipo diverso da `scanlines` esce subito. Il controllo è nato per il caso
scanlines (ticket 16, run bruciate) e non è stato esteso.

Il chiamante è già pronto: `internal/capabilities/scripts/payloadcheck/payloadcheck.go`
(`effectPerceptibilityWarnings`) raccoglie i warning di ogni effetto e li
allega al riferimento del payload, espandendo prima i preset.

## Soluzione — procedura

1. In `effect_perceptibility.go` aggiungere una tabella di soglie per tipo,
   nello stesso stile di `ScanlinePresets`:

   | Tipo | Soglia "non visibile" | Unità |
   |---|---|---|
   | `chromatic_aberration` | `abs(amount) < 2` | px |
   | `glitch` | `amount < 0.35` | 0–1 |
   | `bloom` | `radius < 12` o `intensity < 0.35` | px / fattore |
   | `glow` | `radius < 8` o `intensity < 0.15` | px / fattore |
   | `noise` | `amount < 0.02` | 0–1 |
   | `vignette` | `amount < 0.05` | 0–1 |
   | `gaussian_blur` | `radius < 1` | px |
   | `mosaic` | `block_size < 2` | px |
   | `grid` | `opacity < 0.03` | 0–1 |

2. Restituire un warning per ogni soglia violata, con lo stesso prefisso e lo
   stesso stile del caso scanlines:

   ```
   EFFECT_NEARLY_INVISIBLE: glitch amount=0.220 is below the visible floor 0.40 on 1080p
   EFFECT_NEARLY_INVISIBLE: chromatic_aberration amount=0.18 px is a sub-pixel offset; visible from 2 px
   ```

3. Non bloccare: restano warning, come per scanlines. L'operatore può volere
   una texture subliminale, ma deve vederla **prima** del render.
4. Estendere `internal/kernel/script/effect_perceptibility_test.go`:
   - un caso per tipo sotto soglia (warning presente, prefisso corretto);
   - un caso per tipo sopra soglia (nessun warning);
   - un caso che verifica che i valori di `clip_styles/fx-*.v1.json` non
     producano warning: se un preset certificato avvisa, la soglia è sbagliata.
5. Verificare che `payloadcheck` raccolga i nuovi warning senza modifiche: il
   loop è generico.

## Verifica

```bash
cd refactored
go test ./internal/kernel/script/ -run EffectPerceptibility -count=1
go test ./internal/capabilities/scripts/payloadcheck/ -run Perceptibility -count=1
VELOX_PREFLIGHT_ONLY=1 ./scripts/submit-and-poll.sh ops/jobs/rossella_izzo_media_20261212/rossella-izzo-compilation-estesa-r25-v4-final-structure.generate.json produzioni-20261213
# atteso: un EFFECT_NEARLY_INVISIBLE per chromatic_aberration amount 0.18
```

## Criterio di chiusura

- Ogni tipo di effetto del catalogo ha una soglia e un test.
- Il preflight su un payload con valori sub-pixel stampa il warning.
- I preset `fx-*` certificati non producono warning.

## Cosa NON fare

- Non trasformare il warning in errore: romperebbe payload storici e job in
  coda.
- Non mettere le soglie nel renderer: il renderer riceve solo numeri validi;
  la percettibilità è un fatto di payload.

## Esito (2026-12-13)

**Stato:** RISOLTO in `2fcfeb105`.

### Fatto

1. `internal/kernel/script/effect_perceptibility.go`: tabella
   `effectVisibilityFloors` con una soglia per ogni tipo del catalogo (solo
   `lens_distortion` ha due campi con la guardia sulla presenza), più
   `GridVisibilityFloor = 0.03` e `GridPerceptibilityWarnings`. I messaggi
   storici di `scanlines` sono invariati.
2. `internal/capabilities/scripts/payloadcheck/payloadcheck.go`: i warning
   della grid sono raccolti nello stesso elenco semantico.
3. Test:
   - `TestEffectPerceptibilityWarningsCoverEveryType` — nessun tipo può restare
     senza soglia;
   - `TestEffectPerceptibilityWarningsBelowFloorIsInvisible` — 23 casi, uno per
     tipo, con i valori reali R24/R25/R26;
   - `TestEffectPerceptibilityWarningsVisibleValuesStaySilent` — i valori dei
     preset certificati non avvisano mai;
   - `TestGridPerceptibilityWarnings`;
   - `internal/capabilities/cliprender/style_catalog_test.go`:
     `TestStyleCatalogPresetsAreVisible` — tutti i 43 stili del catalogo passano
     senza warning;
   - `payloadcheck`: `TestSemanticWarningsFlagsSubPixelEffects` e
     `TestSemanticWarningsFlagsHazyGrid`.

### Prova sul corpus reale

`go run ./cmd/payloadlint -dir ops/jobs/rossella_izzo_media_20261212` (gli
stessi controlli del preflight):

```
rossella-…-r24-v4-…: warning: …: EFFECT_NEARLY_INVISIBLE: glitch amount=0.220 is below the visible floor 0.350 on 1080p
rossella-…-r25-v4-…: warning: …: EFFECT_NEARLY_INVISIBLE: chromatic_aberration amount=0.180 is below the visible floor 2.000 on 1080p
rossella-…-r26-v4-…: warning: …: EFFECT_NEARLY_INVISIBLE: bloom intensity=0.280 is below the visible floor 0.350 on 1080p
```

Anche le varianti `v3` degli stessi payload producono il warning.

Nota: lo stesso comando riporta per quei payload un errore preesistente e non
correlato, `TOO_MANY_SEGMENTS` (`script_params.segments` oltre 50). Non nasce
da questo ticket e non è stato toccato.

### Verifica

```bash
go test ./internal/kernel/script/ ./internal/capabilities/scripts/payloadcheck/ \
        ./internal/capabilities/cliprender/ -count=1   # tutti ok
```

### Chiusura (2026-12-13)

Rieseguita la prova sopra su `HEAD` (`61fdbe67a`, con `2fcfeb105` dentro): 3/3
pacchetti ok. `go run ./cmd/payloadlint -dir ops/jobs/rossella_izzo_media_20261212`
stampa 6 warning `EFFECT_NEARLY_INVISIBLE` (r24 `glitch 0.220`, r25
`chromatic_aberration 0.180`, r26 `bloom intensity 0.280`, più le varianti v3).
Il comando chiude con `FAIL` per `TOO_MANY_SEGMENTS`, errore preesistente e non
correlato: i warning sono su stdout e sono la prova del ticket.
