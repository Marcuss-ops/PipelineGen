# Trilogia: la clip intro fixed-media ignora la finestra di playback

**Status:** RESOLVED — `MaxDurationMS` sulla finestra della clip + clamp della finestra autoriale nel final job; binario ridistribuito
**Priority:** P1
**Area:** Localized render / fixed media / final job
**Observed:** 2026-12-04T17:21Z
**Jobs:** `job_1796403360911876426_ff973d51` (V1), `job_1796404567932656296_28b3cb46` (V3)

## Errore

V1 e V3 hanno completato script, voiceover, render e sono falliti in
`PUBLISHING_DOCUMENTS`:

```text
remote final job: resolve intro clip Ex1UOVTg8jE_main_05_part01:
final_job localized fixed clip "Ex1UOVTg8jE_main_05_part01"
changed the requested 9000ms window to 46000ms;
refusing a trimmed or extended subtitle render
```

V3, sullo stesso punto:

```text
remote final job: resolve intro clip yt_M-_6kuwXKZ4_14_27_v1:
final_job localized fixed clip "yt_M-_6kuwXKZ4_14_27_v1"
changed the requested 9000ms window to 13000ms
```

V2 non ha raggiunto la pubblicazione: è fallito prima, in `RENDERING_VIDEO`,
su un render Chronon che non riportava progressi da 3 minuti (ticket separato).

## Causa

`launchFixedMediaRenders` (e il ramo fixed-media del batch no-audio) inviava il
render localizzato **senza `MaxDurationMS`**. Il gate
`narratedRenderUnitWindowMS` restituisce deliberatamente `0` per la fixed media
(nessuna durata di narrazione da rispettare), quindi il worker renderizzava la
clip intera: 46 s per la intro V1, 13 s per la intro V3, invece dei 9 s
richiesti dalla finestra `source_in_ms/source_out_ms`. Il final job confronta
poi la durata prodotta con la finestra richiesta e rifiuta il render.

La finestra corretta era già disponibile a ogni unità: `clipDurationMS` da
`localizedRenderUnitClipFields` (finestra di playback della clip, o fallback
sulla durata fisica), ma non veniva propagata.

## Correzione

- `runner_fixed_render.go`: `MaxDurationMS: clipDurationMS` su ogni unità del
  fan-out fixed-media, così il worker renderizza esattamente la finestra della
  clip (9 s per le intro V1/V2/V3, 5 s per le sezioni senza finestra
  esplicita).
- Test: `TestLaunchFixedMediaRenders_DispatchesEveryClipPerLanguage` ora
  asserisce `MaxDurationMS == 5000` per ogni unità (la finestra della clip),
  non solo il numero di dispatch.

Nessuna modifica ai payload: la finestra di 9 s era già corretta; mancava solo
il bound al renderer.

## Deploy

- Binario `bin/pipelinegen` ricompilato (SHA-256
  `6d055641e9d04c956ba7cc3248470a3871e2ae40f618f72e51ebbc7aa8595279`),
  commit `7def5eb0e`, `git_dirty=true` (fix non ancora committato).
- Servizio riavviato; `/health` risponde `healthy`; `/proc/<pid>/exe` ha lo
  stesso SHA del binario su disco.
- Reinvio: V1 `job_1796405893153237994_892c1d3c`, V2
  `job_1796405894301490945_fbf6854c`, V3
  `job_1796405895652432103_7a310181`.
- V1 è caduto subito dopo, in `GENERATING_SCENE_TEXT`, per una risposta vuota
  di Ollama (`no segments generated` sul segmento 3) mentre V2/V3 generavano in
  parallelo: errore transitorio, non legato alla finestra intro; da reinviare a
  generazione conclusa.

## Follow-up — il final job usava ancora la durata fisica dell'asset

Il primo fix ha corretto il render, ma il giro successivo è fallito di nuovo in
`PUBLISHING_DOCUMENTS`, questa volta sull'**outro**:

```text
final_job localized fixed clip "yt_THUUsopcG8Q_3074_3088_v1"
changed the requested 14000ms window to 12000ms
final_job localized fixed clip "yt_pR91fQFxIy8_v_2108_2161_v1"
changed the requested 53000ms window to 12000ms
```

La clip fisica dura 14 s (V1) / 53 s (V2) e la timeline silenziosa portava
quella durata intera; `appendFixedSegment` la usava come finestra richiesta,
mentre il render era correttamente limitato ai 12 s autoriali. Il clamp
esistente su `localScene.DurationMS` non bastava perché anche quella durata
arrivava dalla timeline fisica.

**Correzione:** `finalJobFixedPlaybackWindowMS` legge
`FixedPlayback.SourceOutMS - SourceInMS` (fallback sulla finestra della clip) e
la usa per limitare sia la durata canonica della sezione (finestra × numero di
clip) sia la finestra richiesta per ogni clip. Il render viene confrontato con
la finestra autoriale, non con l'asset intero. Test di regressione:
`TestAppendFixedSegmentUsesTheAuthoredPlaybackWindowForASilentOutro`
(timeline 53 s, policy 12 s, render 12 s → un solo scene da 12.000 ms).

Deploy: binario SHA-256
`9f70c0401e6316a7920196e98a9da53d6cac734a27d8a440b42fb16a6437acc8`, commit
`7def5eb0ea5e`, `git_dirty:true`; `/health` riporta la stessa identità.

**Esito finale:** V1 `job_1796411968558849177_aea3a68d` 36:39, V2
`job_1796412624023136280_cf48e287` 35:29, V3
`job_1796411165880532388_8706a69b` 36:05, tutti SUCCEEDED e pubblicati in
`1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`.

## Verifica attesa

Nei log del render intro deve comparire la plan revision della clip intro con
durata prodotta ≈ 9000 ms (tolleranza 50 ms del final job), e il job deve
superare `PUBLISHING_DOCUMENTS`.
