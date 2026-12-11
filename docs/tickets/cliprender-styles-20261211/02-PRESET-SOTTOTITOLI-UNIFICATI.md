# 02 — Preset sottotitoli unificati (burn + ASS)

**Stato:** RISOLTO nel codice; resta aperto il manifest dei font
**Priorità:** P1

## Problema

Esistevano due registri:

| Font | `canonicalSubtitlePresets` (piano) | `defaultFontPresets` (ASS) |
|---|---|---|
| Impact | 58 px | 62 px |
| Anton | 56 px | 60 px |
| Bebas Neue | 60 px | 64 px |
| Roboto | 52 px | 56 px |
| Montserrat | 54 px | 58 px |

Inoltre `ResolveFontPreset` usava `strings.Contains` e restituiva Montserrat per
qualsiasi id sconosciuto: un refuso produceva un render "riuscito" con la
tipografia sbagliata.

## Soluzione

`internal/kernel/script/subtitle_presets.go` è l'unico proprietario. Ogni voce
contiene entrambe le proiezioni:

```go
type SubtitlePreset struct {
    ID, Aliases, Font string
    SizePX, ASSSizePX float64 // piano / glifo bruciato
    Bold              int
    Outline           float64
    ASSShadow, MarginV int
    Color, Position   string
    Stroke, Shadow, Background *...
}
```

Da lì derivano:

- `CanonicalSubtitlePresets()` → tabella usata da `VideoRenderSpec.Normalize`;
- `SubtitlePresetStyle(id)` → stile del piano;
- `ASSFontPresetFor(id)` → proiezione ASS.

Nessuna seconda mappa. Aggiungere un preset = una voce nel registro.

## Risoluzione

- `LookupSubtitlePreset` è **esatto** (id o alias); niente substring.
- `ValidateSubtitlePresetID` è il gate dell'API: un `style_id` sconosciuto è
  `400 INVALID_PAYLOAD` prima del render.
- Il lane long-form conserva il default documentato
  `DefaultASSSubtitlePresetID = "montserrat"` per id storici liberi; il default
  è una costante nominata, non l'ultimo ramo di una catena.
- Gli id generati da `SubtitleStyleHash` (`vidrush-default-<font>`) sono
  riconosciuti da una **lista chiusa** di suffissi (`assFamilySuffixes`), non da
  un substring generico.

Alias storici inclusi: `shorts-v1`, `shorts-v2`, `vidrush-default`,
`matt-damon-benchmark-v1-poppins`, `bebas_neue`, `roboto_bold`.

## Burn e sidecar ora concordano

`SubtitleCompileInput` porta anche `Style` (lo stile risolto).
`CompileASSContentWithStyle` applica:

- font, size, colore fill, colore/width outline, shadow, allineamento;
- `#RRGGBB → &HAABBGGRR` con `assColor`;
- centratura da `style.Position` (o da `…-center` nello style id storico).

La cache ASS include `style_digest`: cambiare colore/outline senza cambiare lo
stile id non può più riusare l'ASS precedente.

**Limite dichiarato:** ASS non rappresenta nativamente la plate arrotondata,
il blur o le animazioni del renderer. Per quelle proprietà il sidecar è una
proiezione parziale; il burn GPU resta la fonte visiva. Non promettiamo parità
pixel-per-pixel dove il formato non la consente.

## Font

`ValidateSubtitleFontResolvable` rifiuta una famiglia non spedita. Le famiglie
"storiche" (Impact, Anton, Bebas, Roboto) restano accettate perché il renderer
le proietta su Montserrat; il test di copertura dei glifi verifica i file reali.

## Residuo aperto: manifest font

Oggi il deploy non certifica che il file `.ttf` usato dal motore sia quello
atteso. Passi per chiuderlo:

1. generare `assets/fonts/manifest.v1.json` con
   `font_family`, `font_weight`, `font_file`, `font_sha256`;
2. aggiungere un comando `pipelinegen-admin fonts verify --root assets/fonts`
   che fallisce se un file manca o il digest non corrisponde;
3. chiamarlo nel `deploy_selftest.sh` e in `/readyz` (solo presence, non hash a
   ogni probe);
4. aggiungere un test che confronti il manifest con i file reali (stesso
   pattern di `subtitle_font_coverage_test.go`).

### Evidenza live 2026-12-11

Il gate controlla il **vocabolario** delle famiglie. In fontconfig (`fc-list`)
ci sono solo Anton, Bebas Neue, Montserrat e Roboto; Poppins e Playfair
mancano. **Questo non ha causato un fallback nel burn**: il plan mapper
(`internal/platform/renderinggen/clip_plan_mapper.go::fontAssetID`) traduce la
famiglia in un `font_ref` content-addressed (`font-poppins-bold` →
`assets/fonts/Poppins-Bold.ttf`) e il worker rasterizza con quel file. Il render
live di `clean-blur` e `retro-grain` è riuscito con Poppins; se il file mancasse,
`ResolveFontAsset` farebbe fallire il render prima della GPU.

Restano quindi due gap più stretti di quanto sembrasse:

1. **manifest/hash**: nessun comando verifica che i file in `assets/fonts`
   siano quelli attesi (un file sostituito cambierebbe i pixel senza warning);
2. **sidecar**: senza `font_ref` nel piano, chi consuma l'ASS deve risolvere la
   famiglia da sé; lì il fallback silenzioso resta possibile.

Il criterio resta: famiglia senza file → errore al preflight per il burn,
manifest o `font_ref` obbligatorio per il sidecar.

## Verifica

```bash
go test ./internal/kernel/script/... \
        ./internal/capabilities/assets/texttracks/... \
        ./internal/capabilities/cliprender/... -count=1
```

Test nuovi: `ass_style_override_test.go` (stile esplicito cambia i byte ASS;
style nil = adapter storico).
