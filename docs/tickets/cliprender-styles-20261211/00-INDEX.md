# ClipRender — sistema stili unificato (2026-12-11)

**Obiettivo:** trasformare ClipRender in un sistema dove uno stile è una
**configurazione versionata**, non un nuovo percorso di esecuzione. Aggiungere
uno stile composto da primitive esistenti deve essere una modifica JSON; il
motore grafico (Chronon3d) non deve conoscere i nomi degli stili.

**Principio strutturale:** PipelineGen resta il proprietario delle scelte
stilistiche. RenderingGen esegue, Chronon3d disegna. Nessun secondo renderer,
nessuna seconda coda, nessun DSL parallelo ai tipi già esistenti.

## Cosa è stato implementato in questa wave

| Area | Stato | Dove |
|---|---|---|
| Registro unico dei preset sottotitoli (generazione + ASS) | **RISOLTO** | `internal/kernel/script/subtitle_presets.go` |
| Proiezione ASS dello stile risolto (font, size, colore, outline, shadow) | **RISOLTO** | `capabilities/assets/texttracks/ass_materializer.go` |
| Gate font: famiglia non spedita rifiutata prima del render | **PARZIALE** — vocabolario sì, esistenza del file no (ticket 02) | `kernel/script/output_spec_fonts.go` |
| Catalogo stili JSON versionato, embedded, validato al load | **RISOLTO** | `capabilities/cliprender/style_catalog.go` + `clip_styles/*.json` |
| Override con presenza esplicita (`false`, `0`, `[]`, `null`) | **RISOLTO** | `capabilities/cliprender/style_resolver.go` |
| Snapshot dello stile nel payload e nel piano sigillato | **RISOLTO** | `StyleRef` in `RenderRequest`/`ClipRenderPlanV1` |
| Endpoint read-only `GET /api/clips/render/styles` | **RISOLTO** | `handler.go::ListStyles` |
| Sei stili iniziali | **RISOLTO** | `clip_styles/{clean-blur,white-card,dark-card,retro-grain,editorial,minimal}.v1.json` |
| Settimo stile `albano-red-box` (bounded box + plate rossa, 2026-12-11) | **RISOLTO** | `clip_styles/albano-red-box.v1.json` — [job live](../../../ops/jobs/albano-romina-bounded-box-20261211/README.md) |
| Varianti bounded box `albano-{black,blue,white,yellow}-box` (stessa geometria, plate diversa, 2026-12-11) | **RISOLTO** | `clip_styles/albano-*-box.v1.json` — [tabella varianti](../../../ops/jobs/albano-romina-bounded-box-20261211/README.md#varianti-disponibili-stessa-composizione-plate-diversa) |
| Famiglia full frame `full-frame`, `fx-*`, `grid-*`, `light-leak-*` (2026-12-11) | **RISOLTO** — 43 stili totali, 32/32 render verificati | `clip_styles/` — [catalogo e verifica](../../../ops/jobs/cliprender-style-catalog-20261211/README.md) |
| `output.light_leak` nel preset di catalogo | **RISOLTO** | `style_catalog.go` (`ClipStyleOutput.LightLeak`) + `style_resolver.go` |
| `film_halation` / `echo` nel catalogo | **ESCLUSI**: kernel Vulkan strict non disponibile nella lane clip | vedi [README del job](../../../ops/jobs/cliprender-style-catalog-20261211/README.md#cosa-non-è-stato-incluso-e-perché) |
| Trim nel payload, taglio certificato e rebase dei cue | **RISOLTO** (una generazione intermedia) | `capabilities/cliprender/trim.go` |
| Audio mono senza SFX artificiale | **RISOLTO** | `capabilities/cliprender/worker_audio.go` |
| Policy delivery Drive per richiesta (`none/optional/required`) | **RISOLTO** | `DestinationSpec.Drive` + publisher |
| Cache: lo stile risolto è identità, il nome dello stile no | **RISOLTO** | `fingerprint.go` |

## Esecuzione live 2026-12-11

Tre stili sulla stessa sorgente, 1920×1080, 8,04 s, audio stereo 48 kHz,
caricati nella cartella Drive `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`:
[dettaglio con job/asset/hash/file id](../../../ops/jobs/cliprender-styles-20261211/RESULT.md).
In sintesi `clean-blur`, `white-card` e `retro-grain` hanno prodotto rispettivamente
`cliprender_a434860c74466c4e689e4542`, `cliprender_fab8faac4b1d90cc2ac1e5df` e
`cliprender_5082a63dc2249d9dde0cfd3b`; il delivery Drive end-to-end non è
attivo (`clip_render_delivery_mode: object_store`) e l'upload è stato fatto
con l'admin uploader. Poppins/Playfair non sono in fontconfig, ma il burn usa
il `font_ref` bundled (`assets/fonts/Poppins-Bold.ttf`): nessun fallback nel
render. Resta aperto il manifest/hash dei font (ticket 02).

## Ticket di questa wave

| # | Ticket | Stato | Priorità |
|---|---|---|---|
| 01 | [CATALOGO-STILI-E-OVERRIDE](01-CATALOGO-STILI-E-OVERRIDE.md) | Chiuso nel codice | P1 |
| 02 | [PRESET-SOTTOTITOLI-UNIFICATI](02-PRESET-SOTTOTITOLI-UNIFICATI.md) | Chiuso nel codice; resta il manifest font | P1 |
| 03 | [AUDIO-MONO-SENZA-SFX](03-AUDIO-MONO-SENZA-SFX.md) | Chiuso nel codice | P0 |
| 04 | [TRIM-NEL-PAYLOAD](04-TRIM-NEL-PAYLOAD.md) | Chiuso nel codice (1 generazione intermedia) | P0 |
| 05 | [TRIM-NATIVO-RENDERINGGEN](05-TRIM-NATIVO-RENDERINGGEN.md) | **Aperto** | P2 |
| 06 | [DELIVERY-DRIVE-POLICY](06-DELIVERY-DRIVE-POLICY.md) | Chiuso nel codice; resta test outbox live | P1 |
| 07 | [CHRONON-COMBINAZIONI-MASCHERA](07-CHRONON-COMBINAZIONI-MASCHERA.md) | **Aperto** | P2 |
| 08 | [BUILD-ID-E-ARCHIVIO-PROVE](08-BUILD-ID-E-ARCHIVIO-PROVE.md) | **Aperto** | P2 |
| 09 | [GOLDEN-FRAME-E-GALLERIA](09-GOLDEN-FRAME-E-GALLERIA.md) | **Aperto** | P2 |
| 10 | [BLUR-RIDOTTO-E-ORDINE-EFFETTI](10-BLUR-RIDOTTO-E-ORDINE-EFFETTI.md) | **Aperto** | P3 |
| 11 | [WIRING-IMAGE-SEARCH-COMMONS](11-WIRING-IMAGE-SEARCH-COMMONS.md) | **Aperto, preesistente e non correlato** | P3 |

## Precedenza di risoluzione (tassativa)

1. default del contratto (`Normalize`);
2. preset versionato del catalogo;
3. campi **esplicitamente** presenti nella richiesta;
4. normalizzazione e validazione;
5. fingerprint e piano immutabile.

La presenza è registrata da `UnmarshalJSON` su `BackgroundSpec`, `OutputSpec`
e `SubtitlesSpec`. Un documento JSON con `"grid": null` rimuove la griglia del
preset; `"enabled": false` disattiva i sottotitoli del preset;
`"effects": []` sostituisce integralmente gli effetti (mai accodati).

## Uso

```json
{
  "source_asset_id": "clip:albano-romina",
  "style_id": "clean-blur",
  "style_version": 1,
  "transcript": {"mode": "reuse", "language": "it"},
  "output": {"foreground_scale_percent": 90}
}
```

Il risultato conserva `style: {id, version, digest}` nel payload e nel piano,
così un aggiornamento futuro del catalogo non cambia un job già accodato.

## Verifiche eseguite

```bash
cd refactored
go build ./...
go test ./internal/capabilities/cliprender/... \
        ./internal/capabilities/assets/texttracks/... \
        ./internal/kernel/script/... \
        ./internal/platform/renderinggen/...
go test ./cmd/archcheck/scan/governance/...   # encoder policy verde
```

Esito: tutto verde tranne `TestInternetImageSearchRoutesPeopleAwayFromCommons`
(`internal/app/wiring`), preesistente e non toccato da questa wave: vedere il
ticket 11.

## Cosa NON è stato fatto (e perché)

- **Trim a costo zero**: Chronon conta già i frame, ma il mux audio copia
  l'intero stream. Senza una finestra audio nativa il taglio produrrebbe video
  tagliato e audio intero. Il ticket 05 descrive la modifica esatta.
- **Test combinati della maschera**: richiedono la build GPU e un harness di
  golden frame; il ticket 07 elenca matrice e punti di aggancio.
- **Galleria preview**: richiede una sorgente certificata e sei render reali;
  il ticket 09 descrive il flusso che riusa il batch esistente.
- **Frontend**: nessun selettore è stato aggiunto; l'endpoint read-only è la
  base per costruirlo senza un secondo registro.
