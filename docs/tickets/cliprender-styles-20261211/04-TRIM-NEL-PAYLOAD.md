# 04 — Trim nel payload

**Stato:** RISOLTO nel codice (2026-12-11), con una generazione intermedia
**Priorità:** P0

## Problema

Una clip lunga doveva essere tagliata a monte, fuori dalla pipeline. Il
payload non poteva dichiarare una finestra: durata, sottotitoli, overlay, SFX e
light leak erano tutti riferiti alla sorgente intera, e il chiamante non aveva
modo di chiedere "i 10 secondi da 12,5 a 22,5".

## Contratto

```json
{
  "source_asset_id": "clip:albano-romina",
  "trim": {"start_ms": 12500, "end_ms": 22500}
}
```

Regole:

- `start_ms >= 0`, `end_ms > start_ms`, durata ≥ 100 ms;
- `end_ms` oltre la durata sorgente (+50 ms di tolleranza container) è un
  errore, mai un clamp silenzioso;
- tutti i campi timeline della richiesta (overlay, SFX) sono espressi sulla
  timeline **tagliata**;
- i sottotitoli sono intersecati con la finestra e riportati a zero;
- il light leak resta ancorato alla nuova coda (il piano usa `DurationMS`).

Esempio di rebase dei cue:

| Cue originale | Cue dopo trim |
|---|---|
| 11–14 s | 0–1,5 s |
| 15–18 s | 2,5–5,5 s |
| 21–24 s | 8,5–10 s |
| 25–27 s | eliminato |

## Implementazione

`trim.go::applyTrim` viene chiamato in `preparePlan` subito dopo il probe della
durata e **prima** di SFX, sottotitoli, overlay e compilazione del piano:

1. valida la finestra contro la durata reale;
2. `cutSourceWindow` produce un MP4 tagliato (video+audio, high quality);
3. hash + upload nell'object store;
4. `MaterializedAsset` aggiornato (path, SHA, size, duration);
5. `rebaseCues` filtra e trasla i cue.

Il piano porta `trim: {start_ms, end_ms}` e `source.sha256` del file tagliato:
il piano è autodescrittivo e il renderer non deve conoscere il trim.

## Perché una generazione intermedia

RenderingGen sa già renderizzare un intervallo di frame (`frame_range` →
`--start-frame/--end-frame`), ma il mux nativo di Chronon copia **tutto** lo
stream audio della sorgente. Usare solo il range produrrebbe:

- video di 10 s;
- audio dell'intera sorgente.

Il taglio intermedio è quindi l'unica soluzione completa senza modificare il
motore. È **una** generazione in più (non due): l'encoder usa la lane canonica
H.264 dichiarata in `kernel/media/canonical_video.go`, non un literal Locale.
Il ticket 05 descrive la rimozione di questo passaggio.

## File

- `internal/capabilities/cliprender/trim.go` (nuovo)
- `internal/capabilities/cliprender/request.go` / `request_specs.go` (`TrimSpec`)
- `internal/capabilities/cliprender/request_validate.go` (`validateTrimSpec`)
- `internal/capabilities/cliprender/fingerprint.go` (`Trim` in identità)
- `internal/capabilities/cliprender/plan.go` / `plan_compile.go`
- `internal/capabilities/cliprender/async_worker.go`

## Verifica

```bash
go test ./internal/capabilities/cliprender/ -run 'RebaseCues' -count=1
go test ./internal/capabilities/cliprender/... -count=1
```

`TestRebaseCuesClipsAndShiftsTheTrimWindow` pinna la tabella qui sopra.

## Residui

- Test end-to-end con un MP4 reale: verificare durata video **e** audio con
  `ffprobe` dopo il render.
- Il taglio intermedio è una generazione lossy (CRF della lane canonica). Per
  un taglio senza perdita serve il ticket 05.
- `trim` non è ancora nel preflight dell'API pubblica: il gate è la validazione
  della richiesta.
