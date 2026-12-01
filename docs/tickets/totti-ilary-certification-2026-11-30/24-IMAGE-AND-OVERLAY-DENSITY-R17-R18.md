# Densità immagini e overlay sotto il minimo di 10 per scena

**Data:** 2026-12-01  
**Priorità:** P1 — richiesta editoriale non raggiunta  
**Stato:** APERTO — R18 fallisce il gate densità in scene-04; R19 preparato

## Evidenza R17

Job `job_1796118418033239710_0b2e4cd3`, master pubblicato su Drive. Il piano sigillato contiene 42 elementi: 14 immagini generiche, 9 immagini/card di entità, 3 mappe, 1 location card e 15 frasi.

| Scena | Immagini generiche | Immagini entità | Mappe/location | Frasi | Overlay totali |
| --- | ---: | ---: | ---: | ---: | ---: |
| scene-01 | 2 | 2 | 1 | 4 | 9 |
| scene-02 | 7 | 1 | 2 | 2 | 12 |
| scene-03 | 3 | 2 | 1 | 3 | 9 |
| scene-04 | 2 | 2 | 0 | 3 | 7 |
| scene-05 | 0 | 2 | 0 | 3 | 5 |

Il cap frasi richiesto è rispettato: massimo 4 per scena, al massimo 2 long e 2 short. La distribuzione delle immagini è irregolare; quattro scene restano sotto 10 overlay e la scena 5 non ha immagini generiche.

## Esito piano sealed R18 — 2026-12-01

Il job `job_1796119866950837209_8a58fe3b` ha sigillato 55 elementi: 27 immagini generiche, 9 entity image, 3 mappe e 16 frasi. Gli overlay totali per scena sono `13/14/10/7/11`; `scene-04` resta sotto la soglia minima 10 richiesta. Il quality gate in warn segnala anche `max_gap=73.504s` (soglia 25s) e `visual_moments_per_scene` sotto la soglia 8 in scene-04.

La richiesta R18 era già stata alzata a 8 immagini target/scena, cap overlay 16 e cap immagini 40; non basta come garanzia quando i candidati reperiti sono pochi. La revisione dei frame di scene-04 ha inoltre trovato almeno tre immagini non pertinenti alla separazione Totti–Ilary (soggetti storici/religiosi). R19 alza target immagini a 10, query per scena a 12 e cap overlay a 20, mantenendo invariato il tetto frasi; usa inoltre `image_search_mode=explicit_only` e query contestuali distinte per ciascuna delle cinque scene. Attendere il terminale e verificare conteggi e pertinenza dei frame prima di chiudere.

## Lavoro richiesto

- Aumentare immagini generiche pertinenti e distribuite per scena, mantenendo una sola immagine per elemento visivo e senza duplicare card/caption nel conteggio.
- Alzare la quota di ricerca/materializzazione per scena; registrare candidati, motivi di esclusione e risultati non trovati per ogni scena.
- Applicare un gate editoriale che segnali/fallisca ogni scena sotto 10 overlay effettivi, senza trasformare i massimi di payload in minimi presunti.
- Rivedere il master frame per frame e verificare la pertinenza delle immagini, soprattutto scene 4–5.
- Vedere anche Ticket 27 per il difetto specifico di rilevanza della ricerca immagini.


## Esito R19 — densità renderizzata

R19 (`job_1796121602295500744_3064f0aa`) è `SUCCEEDED` e pubblicato su Drive. Il piano sealed contiene 67 overlay e `overlay_render` riporta 67 elementi `COMPLETED`. Per scena il totale è 13/15/14/12/13; le immagini contestuali generiche sono 6/8/8/7/8 e i tre pin mappa puntano a Roma e Curva Sud/Stadio Olimpico. Quindi il minimo di 10 elementi per scena è raggiunto senza superare il massimo di 4 frasi per scena.

La revisione del contact sheet conferma che le immagini contestuali generiche sono pertinenti alla rispettiva scena e che la scena-04 non contiene i risultati storici/religiosi di R18. È stata però individuata una foto di Hillary Clinton selezionata per l'entità `Ilary`; il difetto d'identità è separato nel ticket 28. Il master R19 resta un output di verifica, non la consegna da usare finché non viene sostituito dalla correzione.

Drive R19: https://drive.google.com/file/d/1izfr1RbyGI7HjaAXUVfZ_AJrsIO57LzB/view?usp=drivesdk  
SHA-256: `2759f63b0e4af65ca58d902fc1dad8ca069862cb5936f2e3dfaf9056dca7f910`; 168,293,344 byte; durata 860.46 s; H.264/AAC 1920×1080.
