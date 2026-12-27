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

**Residuo operativo:** eseguire il job canarino reale (4 clip, un riuso,
`clip_effects` attivo, final audio/video locali) e allegare i valori RMS/YAVG
misurati; produrre gli asset pre-tagliati per i tre silenzi reali citati sopra
e rieseguire il job CF-03; distribuire il binary overlay-compiler con il commit
BrainRust `8d2faa7`.
