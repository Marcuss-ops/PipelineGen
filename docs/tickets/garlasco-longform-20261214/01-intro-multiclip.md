# Intro e outro con clip di durate diverse

**Stato** — PARZIALE — builder corretto e collaudato; canarino con consegna non eseguito  
**Priorità** — P0

## Evidenza

Il job `job_1797267109137900615_31b081f1` passa il preflight e fallisce all’85% prima della consegna al Master. Il resolver riceve 45.000 ms per `yt_zldJjKZqbZE_876_946_v1`, che dura 70.000 ms. Lo stesso pattern compare in Impronta r2-r3 (45.000 → 86.000 ms) e nei due tentativi Pedali con 17.000 → 20.000 ms. La v2 aggira il difetto con una sola clip in apertura.

Nel [builder del final job](../../../internal/capabilities/scripts/finaljob/final_job_payload_builder.go), `finalJobFixedPlaybackWindowMS` ricava la finestra da `Scene.FixedPlayback` oppure da `Scene.Clip`. Il ciclo usa questo valore di scena per ogni placement e può anche limitare l’intera sezione con `finestra × numero di clip` o `localScene.DurationMS`. Il limite di 50 ms nel resolver è il controllo che rende visibile il difetto.

## Correzione

1. Ricostruire la sequenza dal canonical timeline e verificare dove la prima finestra entra in `Scene.FixedPlayback` o `Scene.Clip`. Conservare l’informazione sulla provenienza della finestra, distinguendo la modalità clip intera dalla finestra esplicita per placement.
2. Per `use_full_clip: true` usare la durata certificata di ciascuna clip. Per un taglio esplicito preservare l’intervallo sorgente della clip interessata. Definire la durata di sezione come somma dei placement. Applicare un eventuale limite di sezione solo quando il contratto lo prevede esplicitamente.
3. Usare lo stesso calcolo per audio originale o silenzio, render localizzato e handoff. Preservare ordine, offset, cue e identità dell’asset. Verificare copertura e segmenti emessi prima di uscire dal ciclo, così un residuo nullo anticipato segnala le clip omesse.
4. Tenere la verifica fisica di durata del resolver. Portare in preflight le incoerenze già decidibili dagli ingressi pubblicati, tramite il lavoro del [ticket 12](12-preflight-runtime.md).

## Verifica eseguita (2026-12-14)

`finalJobFixedPlacementTotalMS` somma le finestre per placement. Con più di un estratti ogni placement usa la propria durata certificata (`intent.TimelineDurationUS`) e la sezione vale la loro somma. La finestra di scena (`FixedPlayback`/`Clip`) resta l’autorità solo per le sezioni a una clip e per le sezioni silenziose senza finestre per placement. Una sezione che non copre tutti i placement ora fallisce con il numero di clip emesse, invece di uscire dal ciclo con residuo nullo.

Test nuovi in `final_job_fixed_multiclip_window_test.go`:

- `TestAppendFixedSegmentKeepsEachPlacementWindow` — 45, 70, 56, 86, 55 s → cinque scene, 312.000 ms.
- `TestAppendFixedSegmentKeepsPlacementOrderWhenTheLongestComesFirst` — 86, 70, 56, 55, 45 s → stesso totale, ordine conservato.
- `TestAppendFixedSegmentAcceptsASingleExtractIntro` — una clip da 70 s.
- `TestAppendFixedSegmentKeepsThePolicyWindowForASilentMultiClipSection` — due placement senza finestra, policy 12 s → 2 × 12.000 ms.
- `TestAppendFixedSegmentRejectsAWindowMismatch` — timeline 225 s contro 312 s di placement → errore esplicito, nessuna scena appesa.

Verde anche il resto del pacchetto: `go test ./internal/capabilities/scripts/finaljob/... -count=1`. Il preflight respinge già la finestra per clip contro la durata di catalogo (`collectFixedSectionWindows`, test `TestFixedSectionWindowsIncludeMediaPlanIntro`), quindi la guardia anticipata del ticket 12 è attiva su questo ingresso.

Restano da eseguire le prove che richiedono la lane live: integrazione audio/video sui cinque estratti, ripetizione con audio muto e outro multipla, canarino con consegna Drive e misura delle giunzioni.

## Prova di chiusura

Test sul builder e integrazione audio/video con cinque clip da 45, 70, 56, 86 e 55 secondi. Devono comparire tutte, in ordine, per 312 secondi complessivi prima della narrazione, con finestre e cue coerenti. Ripetere con la clip più lunga al primo posto, una sola clip, tagli espliciti diversi, audio muto e outro multipla. Eseguire un canarino con consegna Drive e misurare le giunzioni. Riferimento precedente [fixed media e preflight](../structural-fixes-2026-12-03/05-FIXED-MEDIA-PLAYBACK-DURATION-AND-PREFLIGHT.md).
