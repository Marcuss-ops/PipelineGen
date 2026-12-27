# Evidenze del 27 dicembre

[Indice](00-INDEX.md) · [14 invii riusciti](jobs.csv) · [118 intervalli sotto soglia](pause.csv)

## Come sono stati prodotti

In data/jobs/jobs.db.sqlite aperto in sola lettura, selezionati jobs di tipo script.generate con status SUCCEEDED e project LIKE '%20261226'. Per ogni ID letti job_payloads.payload e il risultato più lungo contenente result.audio_plan in job_results.result_payload. I 14 invii sono 12 episodi e due varianti LIGHT. Tutti riportano finalizzazione locale, zero elementi nel piano overlay, zero segmenti della timeline audio con video valorizzato e zero eventi nella traccia SFX. I payload richiedono tutti audio.random_sfx_on_clip_start=true e overlay_group_sfx.clips con mode=random, family=transition, gain_db=-12, duration_ms=260. Nessuno attiva random_light_leak_on_clip_start. Lo zero riguarda gli effetti aggiunti dal piano, non i rumori già presenti nelle sorgenti.

Le due varianti LIGHT usano vignette 0,10 e audio COMBINED_TIMELINE con VOICEOVER_DUCKED_CLIP. Ognuna contiene 38 eventi CLIP_AUDIO e 34 VOICEOVER. Gli eventi BGM sono 6 per Jake e 12 per Mayweather. Gli eventi audio non equivalgono al numero di tagli visivi. Il test Go temporaneo con go test -overlay ha rigiocato ClipStartGroupSFXIntents con la policy di gruppo random/transition sulle timeline persistite. Ha generato zero cue. AssembleClipPlan ha restituito 67 posizionamenti su Jake con fine a 16 ms dalla durata audio. Per Mayweather mancava un intermedio locale. Non si deduce da questo il punto in cui si perdono i frame.

## MP4 finali LIGHT

I due final_video.mp4 locali sotto /var/tmp/pipelinegen/pipelinegen-local-final sono stati confrontati con SHA-256 di remote_final_job. Entrambi coincidono. Nessuna nuova verifica della copia Drive. Gli altri dodici sono stati analizzati nei dati del job.

| Misura | Jake Paul EP03 | Mayweather EP02 |
|---|---:|---:|
| Durata video H.264 a 24 fps | 1939,208333 s | 1983,708333 s |
| Frame video | 46541 | 47609 |
| Durata audio AAC | 1941,208 s | 1985,728 s |
| Audio oltre il video | 1,999667 s | 2,019667 s |
| Picco audio negli ultimi 1,9 s | −8,0 dB | −9,8 dB |
| Pause ≥350 ms a −45 dB | 74 | 44 |
| Pause ≥1 s | 2 | 1 |
| Pause entro 100 ms da un inizio evento audio principale | 11 | 8 |

Entrambi i flussi partono a zero. La coda ha segnale e non va eliminata alla cieca. La differenza fra durate non prova uno sfasamento costante. Nel campione Jake a 00:12 si passa dall’intervista alla conferenza senza light leak evidente. Fra 12,051 e 13,059 s il segnale è sotto soglia. Controllare anche Jake 19:49,440–19:50,805 e Mayweather 26:28,325–26:29,360. Queste ultime due pause sono interne a CLIP_AUDIO, rispettivamente a 4,499 e 7,496 s dall’inizio evento più vicino.

Nel CSV la distanza è il minimo fra gli inizi CLIP_AUDIO/VOICEOVER e l’intervallo, zero se lo intersecano. Le tracce indicano sovrapposizione temporale. La misura è sul mix, dove la musica può mascherare una pausa. Per decidere il trim servono le tracce separate.

~~~sh
sha256sum "$file"
ffprobe -v error -show_entries stream=codec_name,start_time,duration,avg_frame_rate,nb_frames -of csv "$file"
ffmpeg -nostdin -hide_banner -i "$file" -vn -af silencedetect=n=-45dB:d=0.35 -f null -
ffmpeg -hide_banner -sseof -1.9 -i "$file" -vn -af volumedetect -f null -
~~~

## Aggiornamento del 27 dicembre — prove del codice

Tutti i ticket CF-01…CF-07 sono RISOLTI-CODICE. Rispetto alla sezione storica
sopra, sono cambiati i gate di consegna: la ricevuta `clip_effects_receipt`
verifica SFX materializzati, dissolvenza, transizioni e drift A/V entro un
frame; `CertifyClipEffectsAudio` misura il RMS del PCM decodificato (cue
> −55 dBFS e ≥ +2 dB sopra il letto pre-taglio); `CertifyClipEffectsVisual`
misura lo scarto YAVG dei frame decodificati (≥ 2 unità). Un lampo invisibile
oppure un cue inudibile blocca la consegna. La revisione estetica umana resta
fuori dal gate automatico.

Prove eseguite:

~~~sh
go build ./...
go test ./internal/kernel/script/... ./internal/capabilities/scripts/... -count=1
go test ./internal/capabilities/audio/ ./internal/capabilities/scripts/audio/ ./internal/capabilities/scripts/finaljob/ -count=1
go test ./internal/capabilities/scripts/workunits/ -run TrimmedSources -count=1
cargo check -p overlay-compiler   # in BrainRust
~~~

I cinque AAC della cartella `New Sounds` sono stati indicizzati nel catalogo
SFX canonico con `index-provided-sound-effects` e verificati su PostgreSQL
media SSOT come `sfx`/`sound_effect`/`file`/`ACTIVE`, idonei al pool di
`clip_effects.sfx.asset_ids`. Vedi
[`ops/reports/new-sounds-sfx-catalog-20261227.md`](../../../ops/reports/new-sounds-sfx-catalog-20261227.md).

### Canarino del 27 dicembre — difetti trovati e corretti

Le prime esecuzioni reali del canarino (payload `clip_effects` con i cinque
asset Artlist) hanno fatto emergere tre difetti che i test unitari non
coprivano, tutti corretti e coperti da test:

1. `finalJobInputFor` copiava timeline e overlay ma **non l'`AudioPlan`**: il
   gate CF-07 vedeva zero eventi SFX anche quando il master li conteneva.
   Correzione in `internal/capabilities/scripts/finaljob/final_job_payload.go`
   con test `TestFinalJobInputKeepsCertificationArtifacts`.
2. `compiler.go` sostituiva il `GainDB` del layer SFX con il default di
   politica (-10 dB): `clip_effects.sfx.gain_db` non arrivava al master.
   Correzione: l'evento usa `layer.GainDB`; test
   `TestSFXLayerGainIsPreservedInPlan`.
3. Gli asset di transizione indicizzati hanno ~90 ms di silenzio iniziale: una
   finestra casuale di 132 ms leggeva solo pre-roll e falliva il gate di
   udibilità. Aggiunto lo skip del lead-in (`clipEffectSourceWindow`) con
   clamp alla durata della sorgente; test
   `TestCF04SkipsSilentLeadInOfCatalogTransition` e
   `TestCF04ClampsWindowWhenCatalogLeadInIsSkipped`.

Misure reali sul master del canarino v6 (prima delle correzioni 2 e 3): taglio
a 26,976 s, finestra 132 ms `-40,33 dBFS` contro baseline `-30,31 dBFS`
(`-10,02 dB`); gli altri tre tagli erano già sopra il letto (`+15,35 dB` e
`+21,88 dB`; il primo taglio a 0 s è misurato con la sola soglia assoluta).
Il gate ha quindi rifiutato correttamente un cue non udibile. Dopo lo skip del
lead-in e il gain onorato il cue a 26,976 s parte dal transiente (90 ms
saltati) invece che dal silenzio.

Un quinto difetto riguardava i retry del Master: quando un `PREPARE` tornava
terminale (`FAILED`/`STALE`) il client riusava la stessa chiave di
idempotenza, ripetendo all'infinito il job morto. Ora `StartFinalJob` ruota la
chiave di `PREPARE` e `FINALIZE` una volta dopo una risposta terminale
(`rotateTerminalPrepareKeys`, commit `75d524364`, test
`TestRotateTerminalPrepareKeysMintsFreshIdentity`).

Un quarto difetto riguardava il finalizzatore locale: l'assemblaggio
clip-only non eseguiva i gate CF-07. Ora `LocalClipSubmitter.SubmitFinalJob`
chiama `BuildAndValidateClipEffectsReceipt`, `CertifyClipEffectsAudio` e
`CertifyClipEffectsVisual` prima di dichiarare `SUCCEEDED` (commit `bc67898e5`).

#### Canarino locale riuscito (4 clip, 1 riuso, SFX attivi, transizioni off)

Job `job_1798384064960585592_cd1b521b` — `SUCCEEDED`, durata A/V 93,432 s
con `av_delta_frames=0`, final MP4
`e84f88a9dcb36d9471703f6ff7cbb84c0c9d274969676e27a487a781fddf742e`.
La ricevuta `clip_effects_receipt` persistita riporta:

- `sfx_requested=4`, `sfx_materialized=4`, `sfx_verified=4`,
  `sfx_fades_verified=4`, `sfx_audible_verified=4`
- taglio 0 s (`1RS6…`): 343 ms, fade 40 ms, RMS `-11,92 dBFS` (baseline
  `-11,92 dBFS`, prima clip: soglia assoluta)
- taglio 26,976 s (`1xRx…`): 773 ms, fade 40 ms, RMS `-17,44 dBFS` contro
  baseline `-30,18 dBFS` (`+12,74 dB`)
- taglio 51,264 s (`1RS6…`): 343 ms, fade 40 ms, RMS `-12,33 dBFS` contro
  baseline `-40,66 dBFS` (`+28,33 dB`)
- taglio 72,792 s (`1xRx…`): 705 ms, fade 40 ms, RMS `-16,53 dBFS` contro
  baseline `-45,41 dBFS` (`+28,89 dB`)

Ricevuta completa salvata in
[`ops/reports/clip-fx-canary-20261227-local-receipt.json`](../../../ops/reports/clip-fx-canary-20261227-local-receipt.json).

La prova visiva (YAVG) richiede il canarino con `light_leak` attivo (il
finalizzatore locale non assembla overlay). Il tentativo remoto v10
(`job_1798384577635608173_387f43be`) è fermo di nuovo su ricevute PREPARE
scadute dopo 10 minuti: il Master risponde ma non mette in esecuzione il job.
La sonda YAVG ffmpeg sul video sintetico resta verde
(`TestFFmpegFrameLumaProbeOnGeneratedVideo`).
Restano da produrre gli asset pre-tagliati per i tre silenzi reali del CF-03.
Il binary `overlay-compiler` distribuito include BrainRust `8d2faa7`
(merge-base verificato, manifest `f110784`).
