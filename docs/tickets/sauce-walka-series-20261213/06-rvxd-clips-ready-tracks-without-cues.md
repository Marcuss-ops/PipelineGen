# 06 — clip di `rvXDnJoCgn4` indicizzate con tracce `READY` e zero cue

Stato: **CHIUSO** (2026-12-13; la bonifica dei dati resta un'operazione)
Osservato: 2026-12-13 16:41 UTC
Rotta: `POST /api/script/preflight` (payload
`payloads/sauce-walka-snitched-on-himself-20261213.generate.json`)

## Sintomo

Il preflight rifiuta due clip:

```
asset yt_rvXDnJoCgn4_247_257_v1 (intro-clip-03, intro-comment-03):
clip "yt_rvXDnJoCgn4_247_257_v1"/"en": no READY timed "en" subtitles
and no usable source transcript
asset yt_rvXDnJoCgn4_1252_1290_v1 (chapter-02, chapter-clip-02): ...
```

## Cosa dicono i dati

`GET /api/assets/operator/assets/{id}` sulle clip di quella sorgente:

```
yt_rvXDnJoCgn4_247_257_v1   tracks: [('en','READY',0), ('it','READY',0), ...]
yt_rvXDnJoCgn4_1252_1290_v1 tracks: [('en','READY',0), ('it','READY',0), ...]
yt_rvXDnJoCgn4_1252_1262_v1 tracks: [('en','READY',0), ('it','READY',0), ...]
```

Cinque tracce per clip, tutte `READY`, tutte con **zero cue**. Il gate dei
sottotitoli (`internal/app/modules/media/preflight.go:349-351`) chiede una
traccia con cue utilizzabili nella finestra o un transcript sorgente usabile:
zero cue non è "usabile".

## Impatto

- 23 clip di quella sorgente risultano `assembly_ready=true` e `INDEXED`, quindi
  idonee al montaggio, ma non possono essere usate in nessun video con
  sottotitoli bruciati.
- Il difetto si scopre al preflight del payload, non all'ingest: chi prepara
  una scaletta sceglie clip "certificate" e poi deve rifare la lista.
- La causa è a monte: il transcript della sorgente YouTube è vuoto o senza
  timing, ma l'ingest ha scritto righe di traccia come `READY`.

## Criteri di accettazione

1. Una traccia senza cue non è `READY`: stato esplicito (`EMPTY`, `NO_CUES`) o
   `index_state` che segnala il buco.
2. L'inventario espone `has_timed_cues` per clip, così la selezione esclude
   prima le clip inutilizzabili.
3. Il re-index della sorgente riprova il transcript e registra l'esito.
4. Test: clip con traccia `READY` e 0 cue → `has_timed_cues=false` e il gate la
   rifiuta con il motivo corretto.

## Fix proposto

- All'ingest, se il transcript non ha cue, non creare la riga `READY`; creare
  una riga `EMPTY` con `failure_reason`.
- Rieseguire il transcript per `rvXDnJoCgn4` (o escluderla dalla selezione) e
  riverificare `has_speech`.
- Aggiungere `has_timed_cues` all'operatore e usarlo nei filtri di ricerca.

## Evidenza

- Tre asset interrogati il 2026-12-13 alle 16:42Z: 5 tracce `READY`, 0 cue.
- Preflight del payload `snitched-on-himself`: 2 errori, `ok=false`.
- Aggiramento: le clip `rvXDnJoCgn4` sono state sostituite con clip `4C6` e
  `js_daQ`; il payload aggiornato passa il preflight.

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

### Causa esatta

`internal/capabilities/assets/texttracks/backfill_acquire.go:131-152` scrive la
traccia sorgente **sempre** come `Status: detail.TextTrackReady`, e scrive i cue
solo se ci sono:

```go
Status: detail.TextTrackReady,            // riga 144, incondizionato
...
if len(acqResult.Cues) > 0 && s.cues != nil {   // riga 149
    s.cues.ReplaceTranscriptCues(...)
}
```

Una trascrizione senza timing produce quindi una riga `READY` con zero cue. Lo
stato ammette solo `READY`, `PENDING` e `FAILED`
(`internal/kernel/asset/detail/text_track.go:57-62`).

Il gate dei sottotitoli (`internal/app/modules/media/preflight.go:302-351`) salta
le tracce non `READY`; per una traccia `READY` con zero cue il test
`usable(&candidate, sourceCues)` è falso, ma `len(sourceCues) > 0` è falso
troppo, quindi la traccia non entra in `unusable` né in `outOfWindow`. Il
messaggio finale è quello generico (riga 351) e non dice "zero cue".

### Passi

1. `backfill_acquire.go`: registrare il buco. Se `len(acqResult.Cues) == 0`,
   scrivere la traccia come `TextTrackFailed` con il motivo
   `SOURCE_SUBTITLES_NO_CUES` (oppure `TextTrackPending`, se la si vuole
   ritentare). `READY` resta solo per una traccia con almeno un cue.
2. `media/preflight.go`: nuovo ramo prima di `unusable`, con un messaggio che
   nomina il buco:

   ```go
   return fmt.Errorf("clip %q/%q: SOURCE_SUBTITLES_NO_CUES: track(s) %s are READY with zero cues; re-transcribe the source or move the clip window", clipID, language, strings.Join(noCues, ", "))
   ```

3. Inventario: esporre `has_timed_cues` sul dettaglio operatore dell'asset
   (`GET /api/assets/operator/assets/{id}`, accanto a `assembly_ready`), così la
   selezione esclude le clip prima di costruire la scaletta.
4. Bonifica: cercare le tracce `READY` senza cue e ripararle o marcarle. Query
   sul catalogo (adattare i nomi delle tabelle al proprio schema):

   ```sql
   select t.asset_id, t.language_code
   from asset_text_tracks t
   where t.status = 'READY' and t.text_kind = 'transcript'
     and not exists (select 1 from asset_text_track_cues c where c.track_id = t.id);
   ```

5. Per `rvXDnJoCgn4`: rieseguire il transcript con timing, oppure tenere la
   sorgente fuori dalla selezione finché `has_timed_cues` è falso.
6. Test:
   - `internal/capabilities/assets/texttracks/backfill_subtitles_test.go`:
     acquisizione con `Cues` vuoto → nessuna riga `READY`;
   - `internal/capabilities/scripts/media_preflight_subtitles_test.go`: traccia
     `READY` con zero cue → `SOURCE_SUBTITLES_NO_CUES`.

### Verifica

```bash
cd refactored
go test ./internal/capabilities/assets/texttracks/ ./internal/capabilities/scripts/ \
        -run 'Backfill|Subtitle' -count=1
```

### Criterio di chiusura

Una clip senza cue timed non ha nessuna traccia `READY`. Il preflight la rifiuta
con `SOURCE_SUBTITLES_NO_CUES`, e l'inventario mostra `has_timed_cues=false`
prima della selezione.

### Esito (2026-12-13)

`backfill_acquire.go` salva la trascrizione senza cue come `FAILED` e scrive il
motivo `SOURCE_SUBTITLES_NO_CUES` nel log. `media/preflight.go` ha due nuovi
esiti: `SOURCE_SUBTITLES_NO_CUES` (traccia `READY` con zero cue) e
`SOURCE_SUBTITLES_NOT_READY` (traccia `FAILED`). `AssetInspection` e
`TextTrackProjection` espongono `has_timed_cues`. Test:
`TestTryAcquire_DoesNotStoreReadyTranscriptWithoutCues`,
`TestAssetSubtitleProberRejectsReadyTrackWithZeroCues`,
`TestAssetSubtitleProberNamesFailedTranscriptTrack`. La riesecuzione del
transcript per `rvXDnJoCgn4` e la query di bonifica sono operazioni, non test.
