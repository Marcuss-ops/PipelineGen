# Totti & Ilary — longform glitch (2026-12-09)

Video consegnato: **18 min 42 s**, 2.112 parole di narrazione, 9 clip, effetto
glitch, BGM chill (`bgm4`), sottotitoli burn.

- Job: `job_1796839654608265002_76d9a9f2` (SUCCEEDED, `final_video_delivered=true`)
- Drive: <https://drive.google.com/file/d/1VH1osfAzTk9szwgUV6fzDLedR5XIYOTt/view>
- Cartella Drive: `totti-ilary-20261209-glitch-r6`
- Payload valido: `totti-ilary-20261209-glitch-r6.generate.json`

## Struttura

| Blocco | Contenuto |
|---|---|
| Intro | 5 microclip consecutive, `no_voiceover`, durata piena della clip |
| Descrizione | 5 voci leggere da 55 parole, una per clip |
| Corpo | 12 capitoli narrati da ~110 parole, 4 clip integrali con frase-ponte |
| Epilogo | 10 segmenti narrati da ~80 parole, chiusura senza verdetto |

Ogni scena narrata porta `clip_ids`: senza un visual il final job la tratta
come clip-only e pretende un render certificato che il payload non ha chiesto.

## Vincoli scoperti (per i payload futuri)

1. `duration_ms` di una scena clip deve coincidere con la durata **intera**
   della clip: il final job rifiuta trim ed estensioni.
2. Ogni scena narrata ha bisogno di `clip_ids`, altrimenti
   `final_job clip-only scene ... has no certified rendered clip`.
3. `overlay_background.color` è in [0,1], non 0-255.
4. `min_words` esplicito non può stare sotto il 70% del target; il minimo duro
   del kernel resta il 60%. Il modello locale si ferma intorno alle 90-100
   parole per segmento: target più alti non producono testi più lunghi.
5. `segment_words` è il fallback di target per le scene clip: se resta alto, la
   validazione chiede più parole di quante il modello ne scriva.

## Iterazioni fallite (conservate come prova)

| Payload | Esito |
|---|---|
| `-glitch` | `TEXT_GENERATION_FAILED`: 96 parole su minimo 102 (target 170) |
| `-r2` | `TEXT_GENERATION_FAILED`: 89 parole su minimo 91 |
| `-r3` | `COMPILING_AUDIO_FAILED`: colore overlay fuori da [0,1] |
| `-r4` | `ENQUEUE_FAILED`: finestra clip 18 s su clip da 44 s |
| `-r5` | `ENQUEUE_FAILED`: scena `capitolo-12` senza clip certificata |
| `-r6` | **SUCCEEDED** |
