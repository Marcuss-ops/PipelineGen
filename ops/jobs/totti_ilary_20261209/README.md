# Totti & Ilary — longform glitch (2026-12-09)

## Consegna corrente — r7 (27 min 25 s)

Video consegnato: **27 min 25 s**, 16 clip, effetto glitch, BGM chill (`bgm4`),
sottotitoli burn.

- Job: `job_1796843354143101602_5d8e8770` (SUCCEEDED, `final_video_delivered=true`)
- Drive: <https://drive.google.com/file/d/1b2qTWyaGpT9kl9Fa16AbaM62cPj5WV6M/view>
- Cartella Drive: `totti-ilary-20261209-glitch-r7`
- Payload valido: `totti-ilary-20261209-glitch-r7.generate.json`
- Rendering: 50/50 scene, 0 fallite, wall 808 s; durata master 1.644.792 ms

Rispetto alla r6 (18:42) il video è più lungo di 8 min 43 s: 6 microclip in
apertura invece di 5, 10 clip integrali nel corpo invece di 4, epilogo in 18
passaggi invece di 10.

### Struttura r7

| Blocco | Contenuto | Segmenti |
|---|---|---|
| Intro | 6 microclip consecutive, `no_voiceover`, durata piena della clip (44 + 51 + 55 + 13 + 52 + 59 s) | 6 |
| Descrizione | 6 voci leggere da 55 parole, una per clip | 6 |
| Corpo | 10 capitoli narrati da ~110 parole, ciascuno seguito da una clip integrale con audio originale (55–60 s) | 20 |
| Epilogo | 18 segmenti narrati da ~80 parole, chiusura senza verdetto | 18 |

Totale 50 segmenti, il tetto di `script_params.segments`
(`VELOX_SCRIPTS_MAX_SEGMENTS_CAP=50`). Per stare nel cap la r7 ha rinunciato
alle frasi-ponte separate: il capitolo introduce la clip e la clip parte subito
dopo. Ogni scena narrata porta comunque `clip_ids`, altrimenti il final job la
tratta come clip-only e pretende un render certificato.

Durata stimata dal testo: 2.870 parole target (2.473 generate) ≈ 19 min di
voce, più 13 min 39 s di audio clip.

## Consegna precedente — r6 (18 min 42 s)

- Job: `job_1796839654608265002_76d9a9f2` (SUCCEEDED)
- Drive: <https://drive.google.com/file/d/1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt/view>
- Cartella Drive: `totti-ilary-20261209-glitch-r6`
- Payload: `totti-ilary-20261209-glitch-r6.generate.json` (40 segmenti, 5+5+12+4+4+10)

## Vincoli scoperti (per i payload futuri)

1. `duration_ms` di una scena clip deve coincidere con la durata **intera**
   della clip: il final job rifiuta trim ed estensioni. Il valore va letto dal
   catalogo (`GET /api/assets/operator/assets/{id}` → `duration_ms`).
2. Ogni scena narrata ha bisogno di `clip_ids`, altrimenti
   `final_job clip-only scene ... has no certified rendered clip`.
3. `overlay_background.color` è in [0,1], non 0-255.
4. `min_words` esplicito non può stare sotto il 70% del target; il minimo duro
   del kernel resta il 60%. Il modello locale si ferma intorno alle 90-100
   parole per segmento: per allungare un video si aggiungono segmenti, non
   target più alti.
5. `segment_words` è il fallback di target per le scene clip: se resta alto, la
   validazione chiede più parole di quante il modello ne scriva.
6. Il payload è limitato a **50** `script_params.segments`: clip, descrizioni,
   capitoli ed epilogo condividono lo stesso budget.
7. Un clip va scelto solo se `assembly_ready=true` nel dettaglio asset. La
   search ANN non riporta i fatti di montaggio (ticket
   [09](../../docs/tickets/audit-2026-12-09-strutturale/09-fatti-di-montaggio-assenti-dalla-search.md)),
   quindi la verifica per-asset è obbligatoria prima del submit.

## Iterazioni fallite (conservate come prova)

| Payload | Esito |
|---|---|
| `-glitch` | `TEXT_GENERATION_FAILED`: 96 parole su minimo 102 (target 170) |
| `-r2` | `TEXT_GENERATION_FAILED`: 89 parole su minimo 91 |
| `-r3` | `COMPILING_AUDIO_FAILED`: colore overlay fuori da [0,1] |
| `-r4` | `ENQUEUE_FAILED`: finestra clip 18 s su clip da 44 s |
| `-r5` | `ENQUEUE_FAILED`: scena `capitolo-12` senza clip certificata |
| `-r6` | **SUCCEEDED** (18:42) |
| `-r7` | **SUCCEEDED** (27:25); un clip dell'intro sostituito prima del submit perché `assembly_ready=false` |
