# 01 — Catalogo stili e risoluzione override

**Stato:** RISOLTO nel codice (2026-12-11)
**Priorità:** P1

## Problema

ClipRender non aveva un catalogo: ogni look richiedeva un payload completo, e
due payload che descrivevano lo stesso stile potevano divergere. Non esisteva
un modo per dire "applica clean-blur e cambia solo la scala del foreground".

## Soluzione

`style_catalog.go` carica da `go:embed` i file `clip_styles/*.json` e li valida
al primo uso. Ogni voce è una configurazione, non un percorso di esecuzione:

```json
{
  "id": "clean-blur",
  "version": 1,
  "description": "…",
  "background": {"mode": "blur_source", "blur_px": 28, "zoom": 1.06},
  "output": {
    "foreground_scale_percent": 85,
    "source_frame": {"clip_radius_px": 30},
    "grid": {"style": "lines", "scope": "full_canvas", "spacing_px": 96,
             "line_width_px": 1, "color": "#FFFFFF", "opacity": 0.12}
  },
  "subtitles": {"enabled": true, "mode": "burn", "style_id": "poppins"}
}
```

Regole di validazione (falliscono al load, non al render):

- nome file = `<id>.v<version>.json`, id kebab-case, versione ≥ 1;
- niente `(id, version)` duplicate;
- `background` validato con lo stesso validatore della richiesta;
- `output.source_frame` validato con `ValidatePlanSourceFrame`;
- `effects`/`grid` validati con `ValidateVideoClipEffects`;
- `subtitles.style_id` deve esistere; il font deve essere spedito.

## Override con presenza

Il punto critico è distinguere "assente" da "esplicitamente zero". I tre blocchi
interessati registrano le chiavi decodificate:

- `BackgroundSpec.present`
- `OutputSpec.present`
- `SubtitlesSpec.present`

`UnmarshalJSON` registra la presenza e **mantiene** il gate
`DisallowUnknownFields` all'interno del blocco (un decoder esterno non entra in
un tipo con unmarshaler custom).

Semantica:

| Richiesta | Risultato |
|---|---|
| chiave assente | valore del preset |
| `false`, `0`, `""` | valore del chiamante |
| `[]` | lista vuota (il preset non viene accodato) |
| `null` | blocco rimosso (es. `"grid": null`) |
| oggetto `source_frame` | sostituzione integrale, nessun merge parziale |
| `effects` | sostituzione integrale, mai append |

Per i costruttori Go (test, wiring) che non passano da JSON, un valore non-zero
conta come esplicito: un preset non può sovrascrivere un campo impostato in
codice.

## Snapshot e versioning

`ResolveRequestStyle`:

1. risolve `style_id` + `style_version` (0 = ultima);
2. applica il preset **sotto** i campi espliciti;
3. risolve anche la tipografia del preset sottotitoli (vedi ticket 02);
4. scrive `req.Style = {id, version, digest}`.

Il digest è lo SHA-256 dei byte del file di preset. Il payload espanso viene
accodato: modificare il catalogo non cambia un job in coda.

## Fingerprint

Il fingerprint non include `style_id`, `style_version` né `StyleRef`. Include i
parametri **risolti**. Di conseguenza:

- stesso stile + stessi input → cache hit;
- due preset che producono gli stessi pixel → un solo artifact;
- cambiare `style_id` senza cambiare i pixel non forza un re-render.

`Subtitles.StyleID` è escluso dal fingerprint per lo stesso motivo: dopo la
risoluzione la tipografia concreta vive in `Subtitles.Style`, e il nome della
riga ASS non cambia i frame.

## Endpoint

`GET /api/clips/render/styles` restituisce:

```json
{
  "catalog_version": "clip-style.v1",
  "styles": [{"id": "clean-blur", "version": 1, "digest": "…", "output": {…}}],
  "subtitle_presets": ["anton", "bebas", "…"]
}
```

È read-only e non espone percorsi o segreti. Il frontend può costruire il
selettore senza un secondo registro.

## File

- `internal/capabilities/cliprender/style_catalog.go`
- `internal/capabilities/cliprender/style_resolver.go`
- `internal/capabilities/cliprender/clip_styles/*.json`
- `internal/capabilities/cliprender/style_catalog_test.go`
- `internal/capabilities/cliprender/style_resolver_test.go` (nello stesso file
  di test del catalogo)

## Verifica

```bash
go test ./internal/capabilities/cliprender/ -run 'StyleCatalog|ResolveRequestStyle|RebaseCues' -count=1
```

## Residui

- Nessun endpoint di scrittura: il catalogo si modifica nel repository, come
  previsto ("solo modifica JSON"). Se in futuro servirà un editor runtime,
  dovrà scrivere gli stessi file e bumpare `version`.
- La policy `destination.drive` non è ancora esposta nell'endpoint catalogo
  (non è uno stile).
