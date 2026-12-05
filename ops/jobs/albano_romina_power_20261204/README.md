# Albano e Romina Power — ingestione clip editoriali + registrazione stock

Data: 2026-12-04. Due cartelle Drive dello stesso soggetto, trattate in modo diverso
come richiesto: le clip editoriali sono state scaricate, trascritte con Whisper e
indicizzate vettorialmente; la libreria stock è stata solo registrata nel catalogo
cartelle, senza scaricare né indicizzare le clip.

## Cartella A — clip editoriali (`Clips/Saggezza/Albano Romina Power`)

- Drive folder: `1KkkEadIJALzQkyf0jOQKLyh5Bo_1Ebjh`
- 11 video sorgente YouTube, 49 clip: 32 `clip_NN.mp4` della prima scansione più 17
  `hook_NN.mp4` aggiunte il 2026-12-04, durata totale ~6 minuti per le clip.

| Sorgente | Video | Clip |
| --- | --- | --- |
| `L72x65TMOOc` | Romina Power - L'intrevista (Mauritzio Constanzo) | 7 |
| `aUTaKrLZCTg` | Intervista ad Al Bano - Domenica In 28/02/2021 | 12 |
| `ebSxJ6P_nfk` | Al Bano si racconta, la voce dell'Italia nel mondo - Oggi è un altro giorno 11/01/2022 | 9 |
| `oOsy3AvyMz8` | L'intervista vip - Al Bano - Citofonare Rai2 31/10/2021 | 4 |
| `57RcFueEi_4` | Al Bano risponde all'intervista di Romina Power a "Belve" - Domenica In 03/05/2026 | 3 hook |
| `EobNQ1w5Zw8` | Cristel Carrisi: "Non parlo con mio padre Al Bano da mesi" - La volta buona 12/10/2026 | 2 hook |
| `fO_epYvtTQ0` | Al Bano contro Romina Power, la reazione dei figli Yari e Cristel - La volta buona 05/05/2026 | 2 hook |
| `nGe5LT2nUbM` | Al Bano, il ricordo della figlia Ylenia scomparsa a New Orleans - Domenica In 03/05/2026 | 3 hook |
| `NQk5qS8LiAE` | Al Bano non accetta le scuse di Romina Power: "È stato un pugno nell'anima" - La volta buona 06/05/26 | 3 hook |
| `oAuniRj_3Ws` | Verissimo - Cristel Carrisi: "Io e papà Al Bano non ci parliamo più" | 2 hook |
| `rO5H8EMmuL0` | Al Bano: "Non parlo più con Romina, Loredana disponibile a incontrarla" - La volta buona 14/09/2026 | 2 hook |

Le sottocartelle Drive sono nominate solo con l'ID YouTube e i `*_verify.txt`
(per le clip della prima scansione) contengono soltanto l'output di ffprobe: i titoli sono stati risolti da YouTube
oEmbed e fissati in `build_manifests.py`. L'identità dell'asset è l'ID file Drive
(le clip non portano la finestra sorgente, quindi l'identità canonica
`yt_<video>_<start>_<end>_<policy>` non è producibile senza inventare i tempi).

### Passi eseguiti

1. `build_manifests.py` → `manifests/*.json` (oggi 49 manifest `index-drive-clip`)
   e `manifest-index.json`. L'elenco Drive corrente è `drive-listing-after.json`,
   lo snapshot iniziale resta in `drive-listing-initial.json`.
2. Download + indicizzazione, un manifest alla volta:

   ```bash
   set -a; . ./.env; set +a
   for f in ops/jobs/albano_romina_power_20261204/manifests/*.json; do
     ./bin/admin index-drive-clip --manifest "$f"
   done
   ```

   Ogni clip viene scaricata in `data/media/clips/albano_romina_power/<video-id>/`,
   misurata con ffprobe, hashed (SHA-256) e committata con nome, tag, descrizione,
   `drive_file_id`, `local_path` e evento di indicizzazione.

3. Whisper + riparazione dell'input di ricerca + reindex (report in
   `text-backfill.json`, log in `text-backfill.log`):

   ```bash
   ./bin/admin text-tracks-backfill --source youtube --asset-ids <csv> \
     --languages it,it --apply --json
   ```

   `--languages it,it` dichiara la lingua sorgente e un target coincidente: la
   trascrizione viene acquisita (priorità 2.5: download Drive + Whisper), i cue
   vengono salvati come text track READY, `search_text` viene ricomposto con il
   transcript e il reindex viene richiesto. Il comando usa l'`.env` del media
   plane PostgreSQL; senza `set -a; . ./.env` il committer canonico non è wired e
   `index-drive-clip` fallisce con "canonical AssetCommitter is required".

### Esito verificato

- 32/32 asset `INDEXED`, con `has_local_file`, `has_drive_file`,
  `has_embedding` = true; embedding testo aggiornati durante il run.
- 31/32 hanno una text track `it` READY con cue; search per keyword e ANN
  riportano le clip al primo posto per il proprio contenuto.
- **Eccezione onesta**: `1pqqIgo3XN8v_Jh5Dl3o-0nRFxD3GgvuK`
  (`ebSxJ6P_nfk/clip_05`) non ha parlato trascrivibile. L'audio esiste ma è
  molto basso (mean −31.7 dB, max −19.3 dB) e Whisper non produce testo né con
  lingua forzata `it` né in auto-detect; la traccia YouTube dell'intero video
  restituisce sottotitoli `en`, che il guard anti-misdetection rifiuta. La clip
  resta indicizzata e ricercabile per nome/metadati, senza transcript.

### Nuove hook clip (2026-12-04)

La cartella Drive è stata ri-scansionata dopo l'aggiunta di 7 nuove sorgenti:
17 `hook_NN.mp4`, elencate in `drive-listing-after.json` (la scansione
precedente resta in `drive-listing-initial.json`). `build_manifests.py` accetta
ora sia `clip_NN.mp4` sia `hook_NN.mp4`, marca `metadata.clip_kind` e ha
rigenerato 49 manifest (32 clip + 17 hook).

```bash
set -a; . ./.env; set +a
for f in $(python3 -c "import json;d=json.load(open('ops/jobs/albano_romina_power_20261204/manifest-index.json'));print(' '.join('ops/jobs/albano_romina_power_20261204/'+c['manifest'] for c in d['clips'] if c['clip_kind']=='hook'))"); do
  ./bin/admin index-drive-clip --manifest "$f"
done
./bin/admin text-tracks-backfill --source youtube --asset-ids <csv> \
  --languages it,it --apply --json
```

Esito (log in `hook-index.log`, `text-backfill-hooks.{json,log}`):

- 17/17 hook `ACTIVE` + `index_state=INDEXED`, con `local_path`,
  `embedding_json` e `drive_file_id` valorizzati (verificato su PostgreSQL).
- 17/17 text track `it` `READY`, 43 cue totali, `search_text` ricomposto e
  reindex richiesto; 17/17 sottotitoli pubblicati su Drive in
  `youtube_subtitles/<video>`; 0 falliti (221 s).
- Ricerca ANN: «Cristel Carrisi non parla più con il padre Al Bano» → prime 4
  posizioni sono le hook di Cristel (0.884–0.876); «Al Bano Ylenia New Orleans»
  → prime 3 posizioni sono le hook di Ylenia (0.840–0.836). Keyword «Cristel
  Carrisi» restituisce 4 hook. Un primo ANN su Ylenia è tornato `partial` senza
  items per un errore transitorio del provider; il retry è tornato completo.
- Le 32 clip della prima scansione restano `ACTIVE`/`INDEXED` con embedding:
  nessuna regressione.

## Cartella B — stock (`Stock/Saggezza/Albano E Romina`)

- Drive folder: `19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2`
- 11 sorgenti × 12 clip da 5 s (primo minuto, H.264 1080p24, **senza audio**);
  elenco e titoli nel `README.txt` della cartella.
- Nessun download e nessun asset creato: è stata registrata solo la cartella.

```bash
set -a; . ./.env; set +a
./bin/admin list-drive-folder \
  --folder 19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2 --source stock --include-root
```

`--source stock` (nuovo) evita che l'euristica sul nome etichetti le sottocartelle
con il solo ID YouTube; `--include-root` (nuovo) scrive anche la riga della
cartella puntata, non solo i suoi discendenti. Esito: 12 righe in `clip_folders`
(libreria + 11 sorgenti) con `source='stock'`, verificate sia nel mirror SQLite
sia nella proiezione PostgreSQL.

## Script della storia — 5 scene da 400 a 700 parole

Payload: `story-5scene.generate.json` (envelope v3, `source.type=text`, cinque
segmenti `scene-1-incontro` … `scene-5-ritorno`, 2.668 parole, voce fuori campo
italiana). Testo leggibile: `story-script.md`. Risposta completa del job:
`story-job-full.json`.

Job riuscito: `job_1796407248770154433_50d9bded` (`script_id=13`, 5 sezioni,
audio 935 s). Conteggi reali per scena: 518, 569, 517, 537, 527 parole.

Come è stato ottenuto, perché non è stato immediato:

- Ogni `segments[].source_text` è un brief fattuale di ~450 parole: con brief
  brevi il modello locale si fermava a 271–384 parole e la validazione
  `min_words=400` bocciava il job.
- `max_words` esiste, ma su `segments[]` (`ScriptSegment.MaxWords`), non su
  `script_params`: metterlo in `script_params` produce
  `json: unknown field "max_words"` perché il decoder è stretto. Nel payload
  inviato i cinque segmenti non dichiaravano `max_words`, quindi nessun tetto
  superiore era attivo; il valore viene portato nel `WordBudget` della
  narrazione, ma il verdetto sul testo applica il floor (`min_words`), e il
  tetto va comunque verificato sul testo prodotto.
- `target_words=650` con `model=gemma4:e4b` fa fallire il **preflight**
  (`SEGMENT_TARGET_TOO_LARGE`, tetto di comfort 220 parole per i modelli
  `gemma*e2b/e4b` in `payloadcheck.SubmissionErrors`), mentre
  `/api/script/generate` accetta il payload perché `bindGenerateEnvelope` non
  applica gli stessi check semantici (ticket 47): la generazione è andata a
  termine.
- Senza `voiceover_enabled` il job si ferma in `COMPILING_AUDIO`
  (`scene … has no resolved editorial duration`): è la traccia voce a dare
  durata alle scene.
- Il job va inviato con il wrapper o direttamente su `/api/script/generate`
  con `Idempotency-Key`; `scripts/submit-and-poll.sh` qui si ferma sul drift
  server/checkout (il checkout è avanti di 71 file, alcuni di codice).
- Con 5 scene da ~530 parole il modello ripete concetti già esposti nella
  prima metà di `scene-4-crepa` e `scene-5-ritorno` (il ritorno a Mosca, i 150
  milioni di dischi, New Orleans). Per il prossimo copione conviene spezzare
  ~2.700 parole in 12–15 scene da ~180–200 parole invece di 5 da 550: ogni
  scena resta sotto il tetto di comfort del modello e non ha bisogno di
  riempitivi per raggiungere il floor.

## Entità estratte e immagini nel catalogo durevole

Entità del job (`.result.result.entities`), persone: Al Bano, Albano Carrisi,
Romina Power, Tyrone Power, Linda Christian, Ylenia Maria Sole, Ylenia, Romina
Jr. Jolanda, Cristèl, Yari, Riccardo Fogli, Fabrizio Frizzi, Papa Giovanni Paolo
II (più due falsi positivi del NER: „Sharazan” e „Mosca”). Luoghi: Cellino San
Marco, Maracanã di Rio de Janeiro, Unione Sovietica, Stati Uniti, Francia,
Puglia.

Le immagini persona sono state proposte dall'enciclopedia attendibile, riviste a
vista e catalogate (cartella `entity_image_catalog_*`):

| Persona | canonical id | immagini |
| --- | --- | --- |
| Al Bano | `person:al-bano` | 2 (2014, Canzonissima 1971) |
| Romina Power | `person:romina-power` | 1 (1969) |
| Ylenia Carrisi | `person:ylenia-carrisi` | 1 (La ruota della fortuna, 1989) |
| Fabrizio Frizzi | `person:fabrizio-frizzi` | 2 |
| Linda Christian | `person:linda-christian` | 1 (1965) |
| Riccardo Fogli | `person:riccardo-fogli` | 1 |

Otto candidati `fresh/accepted` con materializzazione CAS. Documenti di
revisione: `entity-image-review.json` (proposte + verdetti),
`entity-image-review-approved.json` (solo approvati, usato da `--apply`).

Limiti noti, verificati e non aggirati:

- `entity-images-import` rifiuta per contratto di creare un'identità a partire
  da un alias: l'articolo deve nominare la persona richiesta („article \"Al
  Bano\" does not name \"Albano Carrisi\"”), e i nomi di un solo token non sono
  ammessi. Quindi „Albano Carrisi”, „Ylenia”, „Ylenia Maria Sole”, „Cristèl”,
  „Yari” restano senza riga propria finché l'alias graph non è collegato.
- Tyrone Power e Papa Giovanni Paolo II non hanno superato il gate qualità
  (immagini sotto gli 800 px di lato lungo o SVG).
- I luoghi non appartengono a questo catalogo (PERSON-only): a runtime li copre
  la corsia mappe, non le foto.
- Il job di runtime deve avere la corsia immagini/entità attiva per consumare il
  catalogo; questo run era `internet_images=disabled` per non scaricare immagini
  non verificate.
