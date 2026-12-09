# Totti & Ilary — longform glitch (2026-12-09)

## Consegna corrente — r8 (49 min 52 s)

Video consegnato: **49 min 52 s** (2.992.666 ms), 24 clip distinte, effetto
glitch, BGM chill (`bgm4`), sottotitoli burn.

- Job: `job_1796847994659842627_49c06725` (SUCCEEDED, `final_video_delivered=true`)
- Drive: <https://drive.google.com/file/d/1gd4G5suzkWV2KkxsdYmR8rc93-oRcgiA/view>
- Cartella Drive: `totti-ilary-20261209-glitch-r8`
  (`1f8IxwnlD0srIRiltpTZ_f5wQGVfRTVL4`), master 1.317.440.866 byte
- Payload valido: `totti-ilary-20261209-glitch-r8.generate.json`
- Rendering: 96/96 scene, 0 fallite, wall 907 s

Rispetto alla r7 (27:25) è quasi il doppio: 8 microclip in apertura, **due
descrizioni per ogni clip**, 16 capitoli con clip integrale e descrizione, ed
epilogo in 24 passaggi invece di 18.

### Struttura r8

| Blocco | Contenuto | Segmenti |
|---|---|---|
| Intro | 8 microclip consecutive, `no_voiceover`, durata piena (44+51+55+13+52+59+52+58 s) | 8 |
| Descrizione intro | 2 voci leggere da 55 parole per clip | 16 |
| Corpo | 16 capitoli narrati da ~110 parole, 16 clip integrali (47–60 s), 16 descrizioni da 70 parole | 48 |
| Epilogo | 24 segmenti narrati da ~80 parole, chiusura senza verdetto | 24 |

Totale 96 segmenti su un tetto reale di 100 (`config.yaml` → `max_segments_cap:
100`; la r7 si era fermata a 50 per un limite allora più basso). 5.680 parole
target, minimo 3.976 (70%). Ogni scena narrata porta `clip_ids`, altrimenti il
final job la tratta come clip-only e pretende un render certificato.

## Consegna precedente — r7 (27 min 25 s)

- Job: `job_1796843354143101602_5d8e8770` (SUCCEEDED)
- Drive: <https://drive.google.com/file/d/1b2qTWyaGpT9kl9Fa16AbaM62cPj5WV6M/view>
- Payload: `totti-ilary-20261209-glitch-r7.generate.json` (50 segmenti, 16 clip)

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
6. Il payload è limitato a `VELOX_SCRIPTS_MAX_SEGMENTS_CAP`: clip, descrizioni,
   capitoli ed epilogo condividono lo stesso budget. Il valore deployato è
   **100** (`config.yaml`); la r8 ne usa 96.
7. Un clip va scelto solo se `assembly_ready=true` nel dettaglio asset. Dal
   commit `7e8f0c08a` la search ANN porta i fatti di montaggio (ticket
   [09](../../docs/tickets/audit-2026-12-09-strutturale/09-fatti-di-montaggio-assenti-dalla-search.md)),
   ma finché il server non viene redeployato la verifica per-asset resta la
   prova operativa.

## Libreria clip — canonica al 2026-12-09

Tutte le clip usate e la libreria Drive sono state riprocessate senza mai
ricodificare: erano già H.264 High 4.0, 1920x1080, 24 fps, 0 B-frame, avcC
`7201ce80a2b2…`, GOP 48 allineato e chiuso.

- 36 clip Totti/Ilary non misurate: `index-drive-clip --asset-id`, 36/36 OK
  (`reindex-clips.log`).
- Cartella Drive `Ilary Blasi` (`1J_O6…`, 92 video): 92/92 già assembly-ready,
  92 indicizzati, 0 ricodifiche (`ingest-ilary-folder.log`).
- Cartella Drive `totti_ilary_corona_20261130` (`1PcRR…`, 58 video): 58/58 già
  assembly-ready, 0 normalizzate, 58 indicizzate, 0 fallite
  (`ingest-corona-folder.log`).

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
| `-r8` (primo submit) | `PUBLISHING_DOCUMENTS_FAILED`: il Master risponde 404 sul job remoto `job_7470ab38b28afb3a` (`job_id does not match any known creator forwarding`); render e artifact locali completati, nessuna consegna Drive. Ticket [11](../../docs/tickets/audit-2026-12-09-strutturale/11-remote-final-job-404.md) |
| `-r8b` | **SUCCEEDED** (49:52), stesso payload con chiave di idempotenza nuova |
