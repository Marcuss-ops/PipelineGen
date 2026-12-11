# Gratteri r7 clip locations pass preflight with unresolved catalog warnings

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-03) — la proiezione del preflight usa la stessa identità del catalogo della materializzazione.
**Evidenza:** `go test ./internal/kernel/script/ ./internal/app/wiring/scriptpreflight/ -run 'ClipMediaProblems|Preflight' -count=1` → 13 PASS; resta dichiarato il limite del rerun r7 non eseguito.

**Type:** media catalog location resolution  
**Observed:** 2026-12-02  
**Payload:** `ops/jobs/gratteri_longform_20261202/gratteri-nuovi-video-longform-r7.generate.json`

## Evidence

Online `velox preflight` verifies all 29 clip references and returns `ok`, but reports location warnings for four source clips:

- `Ex1UOVTg8jE_main_03_part01` and `vuqdEtl_gd0_main_02_part01`: Drive locations are available but there is no registered local path.
- `yt_4IpB8dN6p9Y_164_176_v1`: the catalog has a Drive file ID, but preflight sees no `drive_link` and asks for link rehydration.
- `yt_R4cvKf7y3e8_1850_1901_v1`: a local location exists, but preflight cannot resolve it as a registered local path; its Drive location also has no `drive_link`.

The asset detail endpoint returns the Drive locations for all four. The mismatch is between catalog locations and preflight's materialization projection, not missing clip IDs or transcript tracks.

## Required outcome

Before r7 rendering, make sure these assets resolve to a usable local or Drive path through the normal clip materialization flow. Preflight should either report the resolved location or identify a truly missing asset, without a stale `drive_link` warning.

## Esito — CHIUSO (2026-12-03)

La proiezione del preflight ora usa la stessa identità del catalogo che il flusso di
materializzazione legge:

- `operator.AssetInspection` espone `drive_file_id` dalla colonna canonica
  `media_assets.drive_file_id` (query dedicata nel reader di dettaglio). Il gate lo usa
  quando le righe `asset_locations` esistono ma `web_view_link`/`external_id`/`uri` sono
  vuoti; il link viene sintetizzato con `urlutil.DriveFileURL`.
- `resolveInspectionLocations` considera anche `download_url` e un id nudo in `uri`, quindi
  una riga legacy con sola identità Drive produce comunque una location utilizzabile.
- `ClipMediaProblems` non emette più il warning “copia Drive disponibile … solo drive-only”
  quando la location Drive è risolta: la lane Drive è supportata dalla materializzazione.
  Resta un warning solo quando il catalogo dichiara una copia Drive ma nessun link è
  proiettabile (reidratazione necessaria), e un problema fatale quando non esiste né locale
  né Drive.

Test:

```text
go test ./internal/app/wiring/scriptpreflight/ ./internal/kernel/script/ ./internal/capabilities/script/ -count=1
```

Coprono i quattro casi: link dalla colonna canonica, `download_url`, Drive-only senza
warning e clip davvero irraggiungibile. **Limite:** il rerun live r7 non è stato eseguito in
questo checkout; la correzione è verificata sulla proiezione pura e sui test del preflight,
non su una nuova submission.
