# 01 — Cue esistenti ma fuori dalla finestra resa: il falso verde che resta

**Data:** 2026-12-09
**Priorità:** P0 (un job muore all'83% dopo 25,3 minuti di LLM/TTS/render)
**Area:** `internal/kernel/asset/detail/subtitle_source.go`,
`internal/capabilities/scripts/media_preflight.go`,
`internal/app/modules/media/preflight.go`,
`internal/app/wiring/localizedrender/localized_render_enqueuer.go`,
`internal/app/wiring/localizedrender/localized_render_request.go`
**Stato:** RISOLTO (codice + test). Residuo: replay del payload reale.

## 1. Sintomo misurato

Job `job_1796817193511570337_bdbe47cf` (Garlasco v2), scena `hook-ris-02`,
clip `yt_gM_7UnW1YZw_220_228_v1`:

```text
localized render failed fixed-media localized render scene hook-ris-02
clip yt_gM_7UnW1YZw_220_228_v1 language it failed:
localized render: original subtitle track ... has no usable timed cues
```

Il preflight era verde. La track era `READY`, con cue temporizzate, senza testo
"prompt". Quindi il predicato condiviso del 2026-12-09
(`UsableSubtitleSource`, ticket `incident-2026-12-09/15`) **non bastava**: è
verde su una track valida, ma il render disegna solo i cue che cadono dentro la
finestra che sta effettivamente renderizzando.

## 2. Causa verificata

Tre regole diverse per la stessa domanda:

| Punto | Regola applicata prima |
|---|---|
| Preflight (`ProbeClipSubtitle`) | track autoritativa + cue non vuoti + testo non-prompt; **nessuna finestra** |
| Identity del render (`resolveExistingSubtitleLanguage`) | la stessa, **senza finestra** |
| Compilazione ASS (`cliprender/adapters`, `localization/adapters`) | `trimClipRenderCues`: butta i cue con `StartMs >= durationMS`, clampa `EndMs`, e se resta vuoto fallisce `no cues remain inside clip duration` |

Il preflight non riceveva la finestra: `probeClipSubtitles` iterava
`in.ClipIDs` chiamando `ProbeClipSubtitle(ctx, id, language)`. Ma la finestra
esiste già nel contratto del payload: `internal/app/modules/media/preflight.go`
proietta `duration_ms` di ogni segmento su ogni clip come
`FixedClipPreflight{ClipID, SourceInMS: 0, SourceOutMS: segment.DurationMS}`
(è lo stesso `duration_ms` che diventa `MaxDurationMS` del render). Il dato
c'era, semplicemente non veniva usato per i sottotitoli.

Perché capita proprio sui ponti: una clip di 60 s usata per un beat di 6,9 s ha
i cue a 20–24 s (la clip viene tagliata dove c'è parlato, ma il beat rende solo
la testa). Tutti i controlli "il file ha sottotitoli?" dicono sì; la finestra
resa è vuota.

## 3. Soluzione applicata

### 3.1 Una sola regola di finestra nel dominio

`internal/kernel/asset/detail/subtitle_source.go`:

```go
func CuesWithinWindow(cues []TimedCue, startMS, endMS int64) []TimedCue
func UsableCuesWithinWindow(cues []TimedCue, startMS, endMS int64) bool
func UsableSubtitleSourceInWindow(track *TextTrack, cues []TimedCue, startMS, endMS int64) bool
```

Semantica identica ai trimmer del render: clamp nel window, scarto di
`StartMs >= endMS`, scarto di cue che collassano, `endMS <= startMS` = nessun
limite. È documentato nel sorgente che questa è **la** regola canonica, così un
quarto chiamante non ne inventa una diversa.

### 3.2 Il preflight riceve la finestra dichiarata

`internal/capabilities/scripts/media_preflight.go`:

- nuova porta opzionale `ClipWindowSubtitleProber`
  (`ProbeClipSubtitleWindow(ctx, clipID, language, sourceInMS, sourceOutMS)`);
- `probeClipSubtitles` costruisce la mappa `clipID → finestra` da
  `FixedClips`, tenendo la **più ampia** quando la stessa clip compare in più
  segmenti (una clip usata sia per un beat corto sia per il corpo è utilizzabile
  se una delle due finestre contiene parlato);
- se il prober è window-aware usa la nuova porta, altrimenti ricade su quella
  vecchia (nessuna rottura per implementazioni e stub esistenti);
- il messaggio di fallimento include la finestra: `no burnable "it" subtitles in
  the 0–6917 ms window: …`.

### 3.3 Il prober classifica il difetto

`internal/app/modules/media/preflight.go`:

- `ProbeClipSubtitle` delega a `probeClipSubtitle(ctx, clipID, language, 0, 0)`;
- `ProbeClipSubtitleWindow` passa la finestra;
- `usable()` compone `UsableSubtitleSource` + `UsableCuesWithinWindow`;
- quando la track e il testo sono validi ma la finestra è vuota il preflight
  fallisce con
  `SOURCE_SUBTITLES_OUT_OF_WINDOW: no cue inside the rendered window 0–6917 ms
  (track(s) it(cover 20000–24000 ms))`, cioè dice **dove** è il parlato;
- il caso "testo prompt" resta `SOURCE_SUBTITLES_UNUSABLE`, distinto.

### 3.4 Il render rifiuta prima, non dopo

`localized_render_enqueuer.go` / `localized_render_request.go`:

- `resolveExistingSubtitleLanguage` accetta `windowMS` e applica la stessa
  regola; i candidati fuori finestra finiscono in `windowMiss`;
- `resolveRenderIdentity` passa `in.MaxDurationMS`, **tranne** per `FixedMedia`,
  dove una finestra senza parlato può essere legittima (montaggio muto) e
  lasciare la tolleranza esistente al compilatore ASS;
- l'errore è `SOURCE_SUBTITLES_OUT_OF_WINDOW` con la finestra in millisecondi.

Risultato: lo stesso difetto diventa un 422 al submit (o un errore prima del
render) invece di un fallimento dopo TTS e overlay.

## 4. Test aggiunti

| Test | Cosa pinna |
|---|---|
| `TestCuesWithinWindowMatchesTheRenderTrim` (detail) | clamp, scarto oltre la finestra, finestra offset, finestra illimitata |
| `TestUsableSubtitleSourceInWindowRejectsCuesOutsideTheRenderedWindow` (detail) | la track è valida, la finestra no |
| `TestAssetSubtitleProberRejectsCuesOutsideTheRenderedWindow` (media) | `SOURCE_SUBTITLES_OUT_OF_WINDOW` + copertura `20000–24000 ms` |
| `TestRunMediaPreflightForwardsTheDeclaredMediaWindowToTheSubtitleProbe` (scripts) | la finestra `[0,6917]` arriva al prober e il messaggio la nomina |
| `TestRunMediaPreflightUsesTheWidestDeclaredWindow` (scripts) | clip in due segmenti → vince la finestra più ampia |
| `TestLocalizedRenderEnqueuer_FailsEarlyWhenNoCueFallsInsideTheSealedWindow` | render: 6,9 s → errore con `6917 ms render window`; 24 s → ok |

## 5. Criteri di accettazione

- [x] Preflight e render usano la stessa funzione di finestra
      (`detail.UsableCuesWithinWindow`), non due copie.
- [x] La finestra dichiarata dal payload arriva al probe dei sottotitoli.
- [x] Un cue set valido ma tutto fuori finestra produce
      `SOURCE_SUBTITLES_OUT_OF_WINDOW` e nomina clip, finestra e copertura.
- [x] Il render fallisce prima di dispatchare il lavoro quando conosce la
      finestra sigillata e non è fixed media.
- [x] I test esistenti passano senza modifiche di semantica.
- [ ] Replay del payload Garlasco v2 (`hook-ris-02`) rifiutato **prima** del
      submit. Serve il payload e la clip reali sull'host:
      ```bash
      cd refactored
      VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
        ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v2.generate.json \
        garlasco_gM_7UnW1YZw_20261209 preflight-window-01
      ```
      Atteso: exit ≠ 0 con `clip_subtitles` e
      `SOURCE_SUBTITLES_OUT_OF_WINDOW`, nessun job creato.

## 6. Verifica

```bash
cd refactored
export GOCACHE=$(pwd)/.gocache-verify
go build ./internal/...
go test ./internal/kernel/asset/detail ./internal/app/modules/media \
        ./internal/capabilities/scripts ./internal/app/wiring/localizedrender -count=1
gofmt -l internal/kernel/asset/detail internal/app/modules/media \
          internal/capabilities/scripts internal/app/wiring/localizedrender
```

## 7. Rischi e limiti dichiarati

- **Finestra ignota**: per una clip senza `duration_ms` né source in/out il
  preflight resta illimitato. Non si inventa una finestra: meglio un verde con
  un limite noto che un rifiuto su un dato assente.
- **Fixed media**: la regola non viene anticipata nel render, perché un
  montaggio muto è legittimo; se in futuro si vuole fail-closed anche lì serve
  una dichiarazione esplicita nel payload (`subtitle_burn: required`).
- **Doppia implementazione del trim**: `cliprender/adapters` e
  `localization/adapters` hanno ancora il loro loop. La semantica è pinnata dal
  test di equivalenza in `detail`; unificarle è un refactor separato, senza
  effetto funzionale, e non è stato fatto qui per non toccare due pacchetti
  maturi nello stesso cambiamento.
