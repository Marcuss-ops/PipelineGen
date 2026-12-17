# 08 — [P3] Manca uno strumento canonico per la ricerca YouTube testuale (solo discovery per canale)

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `ops/tools/` (esiste solo `latest_channel_videos.py`), runbook §5

## Evidenza misurata

Per il batch 2026-12-17 serviva la ricerca YouTube `garlasco` (URL utente
`https://www.youtube.com/results?search_query=garlasco`) e filtrare i video non
già nel catalogo. In `ops/tools/` non esiste uno strumento per la ricerca
testuale: solo `latest_channel_videos.py` (ultimi N video di un canale).
Passi manuali eseguiti:

```bash
yt-dlp --flat-playlist --print "%(id)s\t%(title)s\t%(channel)s\t%(duration)s" \
  "https://www.youtube.com/results?search_query=garlasco" > /tmp/ytsearch/url_search.tsv
# 679 righe
yt-dlp --flat-playlist --print ... \
  "https://www.youtube.com/results?search_query=garlasco&sp=CAI%253D" > url_search_recent.tsv
# 696 righe
# poi: dedup su 404 id noti (sources.json job precedenti + 83 id da /api/assets/operator/assets?search=garlasco)
# poi: metadata completi per 159 candidati (yt-dlp --print upload_date/duration/title/channel)
```

Problemi collaterali incontrati:

- `yt-dlp "ytsearchdate80:garlasco"` non è supportato in questa build
  (`Unsupported url scheme: "ytsearchdate80"`), `ytsearch5:` sì ma ordina per
  rilevanza, non per data; la data si ottiene solo con `&sp=CAI%3D` sull'URL
  di ricerca o con metadata per-video.
- I titoli della ricerca escono in inglese (traduzione automatica) finché non
  si passa `--extractor-args "youtube:lang=it"`.
- Il filtro "già nel database" non è banale: gli id dei sorgenti non stanno
  in una tabella unica; servono `sources.json` dei job + asset `yt_<id>_`
  dall'operator API (635 asset → 83 video id per `search=garlasco`), e poi
  `velox clips search --source-id <vid>` per il controllo esatto (10/10
  `total=0` per i candidati scelti).

## Impatto

- Discovery non riproducibile: ogni batch YouTube testuale reinventa script
  temporanei e dedup manuale; rischio di riprocessare video già in catalogo
  (il server deduplica i segmenti ma si perde tempo e si creano job a vuoto).
- Errori di ordinamento per data/lingua se non si conoscono i flag yt-dlp.

## Soluzione passo-passo

1. Aggiungere `ops/tools/youtube_search_videos.py` con `--query`,
   `--sort relevance|date`, `--lang`, `--limit` (massimo di output),
   `--candidate-limit` (massimo di candidati da analizzare),
   `--exclude-known`, `--group`, `--folder-id` e `--out`.
   Validare query, lingua e limiti. Passare gli argomenti a `subprocess`
   come lista e costruire l'URL con un solo livello di encoding.
2. Nella build osservata usare l'URL di ricerca per `date`, con il
   parametro di ordinamento verificato in uno smoke test nella stessa
   installazione. Usare output strutturato e `--flat-playlist` per
   raccogliere soltanto gli ID. Deduplicare per ID valido, ignorare
   entità diverse dai video e preservare l'ordine della ricerca.
3. Riutilizzare fetch/validator di
   [`latest_channel_videos.py`](../../../ops/tools/latest_channel_videos.py),
   aggiungendo il passaggio della lingua richiesta anche al recupero
   dettagliato. Controllare corrispondenza ID, titolo completo, data reale
   `YYYYMMDD`, durata positiva e canale di ogni video. Documentare che
   `--lang it` richiede la localizzazione dei metadati e non certifica
   la lingua dell'audio. In modalità data, ordinare per upload decrescente
   nel pool analizzato con il rank come spareggio. In modalità relevance
   conservare il rank. Applicare `--limit` dopo i filtri.
4. In `--exclude-known` usare i manifest locali disponibili come
   filtro veloce e confermare i candidati residui via
   `POST /api/media/search` con query vuota e filtro YouTube
   `source_id` esatto, come in `velox clips search --source-id`.
   Definire quali stati del catalogo occupano un ID e controllare con
   test se la ricerca esatta copre anche asset ancora non indicizzati.
   Per gli stati esclusi, aggiungere la lettura operator richiesta,
   paginando e confrontando l'ID esatto. Un errore del catalogo durante
   il controllo deve bloccare la classificazione di quel candidato
   come nuovo. Contabilizzare manifest, catalogo e errori a parte.
5. Emettere `{ "<group>": { "urls": [...], "titles": [...],
   "durations": [...], "upload_dates": [...], "channels": [...],
   "folder_id": "..." } }`, con eventuali altri campi del contratto
   gruppo richiesti dal consumer. Con più canali mantenere il canale
   per video. Aggiornare il validator condiviso affinché richieda
   l'ordinamento per data solo quando selezionato. Scrivere
   contatori e scarti su stderr o in un report separato. Pubblicare
   il file atomicamente quando è valido. Se il pool è esaurito con
   meno candidati del limite, rendere esplicito il risultato parziale
   e distinguere l'assenza di risultati da un guasto del provider.
6. Documentare comando, significato dei limiti e controllo contro il
   catalogo nel runbook §5. Conservare il tool per canale e i relativi
   default.

## Verifica che chiude il ticket

- Fixture offline con ID duplicati, rank distinto dalla data, più
  canali, titoli lunghi, video privato, manifest noto, asset in
  indicizzazione e guasto o paginazione del catalogo. Validare il
  `sources.json` con il consumer transcript e ripetere la fixture
  ottenendo lo stesso ordine e contatori. Verificare anche i batch
  legacy prodotti da `latest_channel_videos.py`.
- Smoke test dal repository con
  `scripts/with-velox-auth python3 ops/tools/youtube_search_videos.py --query garlasco --group garlasco --limit 10 --candidate-limit 160 --sort date --lang it --exclude-known --out /tmp/garlasco-search.json`.
  Confermare gli ID rimasti con la ricerca esatta. La riproduzione
  dell'insieme del 17/12 richiede la fixture storica dei risultati e
  del catalogo precedente alla consegna, perché quegli ID oggi
  appartengono al batch già processato.

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`. Runbook aggiornato: `docs/operations/media-clip-discovery-and-review.md` §5.

- Nuovo `ops/tools/youtube_search_videos.py`: ricerca testuale YouTube via
  yt-dlp (fallback API), `--lang`, `--sort`, `--exclude-known`, dedup contro
  manifest dei job e catalogo tramite `velox clips search --source-id`, output
  manifest compatibile con `sources.json`, statistiche e `rejected` espliciti;
  exit code 0/1/2/3.
- `latest_channel_videos.py` esteso con `--lang` e `--require-date-order`.
- Test: `ops/tools/tests/test_youtube_search_videos.py` (6 test).
- Esecuzione reale sul batch: `/tmp/garlasco-search.json`, log
  `/tmp/garlasco-search.log` → `returned=10, candidates_analyzed=160,
  candidates_available=668, known_manifest=16, known_catalog=3, duplicates=4,
  ignored_entities=12, catalog_errors=0, partial=false`.

Verifica:

```text
$ python3 -m pytest ops/tools/tests/test_youtube_search_videos.py -q
6 passed
```
