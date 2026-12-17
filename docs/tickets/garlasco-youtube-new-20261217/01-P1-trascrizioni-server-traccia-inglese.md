# 01 — [P1] Trascrizioni: il server restituisce la traccia inglese per video italiani e ignora `language=it`

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `internal/capabilities/assets/youtube/youtube_transcript.go`, `youtube_asset_transcript.go` (endpoint `GET /api/clips/transcript`), `ops/tools/clips_fetch_transcripts.py`

## Evidenza misurata

Primo fetch canonico sul batch `ops/jobs/garlasco_youtube_new_20261217`:

```text
$ ./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py \
    --job-dir ops/jobs/garlasco_youtube_new_20261217 --fallback-audio
OK  garlasco     TXHrtibkGfs  lang=en orig=True translated=False cues=41
OK  garlasco     ZC-FebEjcL4  lang=it orig=True translated=False cues=18
OK  garlasco     VY-2RNagvJM  lang=en orig=True translated=False cues=29
OK  garlasco     hgT-uhf1iNM  lang=en orig=True translated=False cues=32
OK  garlasco     g3Rft3UMqP4  lang=en orig=True translated=False cues=49
OK  garlasco     GZwkAV_1u7Q  lang=en orig=True translated=False cues=49
OK  garlasco     Gz_gebKfn4Q  lang=en orig=True translated=False cues=58
OK  garlasco     QtQ2n5_QjL0  lang=en orig=True translated=False cues=241
OK  garlasco     09OQepWLPwA  lang=en orig=True translated=False cues=183
OK  garlasco     NnaoioJ0yIc  lang=en orig=True translated=False cues=87
totale 10 | ok 10 | falliti 0
```

9/10 trascritti in **inglese** (`source_type=youtube_subtitle`,
`is_original=true`, `translated=false`) nonostante i video siano in italiano.
Il contenuto era una traduzione automatica YouTube (es. `TXHrtibkGfs`:
"Former ROS commander Luciano Garofano made a surprise appearance…";
`VY-2RNagvJM`: "He's talking. He ca n't. n't. When we finish Wait.").

Il fetch iniziale del tool usa `client.fetch(url, None)`. Separatamente,
la richiesta diretta con `language=it` e anche con `prefer_original=1` continua
a restituire l'inglese:

```text
$ GET /api/clips/transcript?url=https://www.youtube.com/watch?v=TXHrtibkGfs&language=it
200 {'ok': True, 'language': 'en', 'source_language': 'en',
     'source_type': 'youtube_subtitle', 'is_original': True, 'translated': False,
     'cues': 41, 'text': 'Former ROS commander Luciano Garofano ...'}

$ GET ...&language=it&prefer_original=1  → identico (language=en)
```

`yt-dlp --list-subs` su `VY-2RNagvJM` mostra solo *automatic captions* in
molte lingue. L'elenco indica le lingue disponibili, mentre l'origine di
ogni traccia va determinata dai metadati della traccia. Il server ha
restituito la traccia `en` marcandola come originale. Il tool
`clips_fetch_transcripts` la accetta e salta il fallback Whisper
(`--fallback-audio`).

## Impatto

- Selezione clip e metadata (topic/summary/embedding) da testo inglese per
  video italiani: embeddings e ricerca semantica sporcati, qualità editoriale
  compromessa.
- Il contratto "mai selezionare clip da una traduzione se esiste l'originale"
  viene aggirato perché la traduzione è etichettata `is_original: true`.

## Workaround usato nel batch

`ops/jobs/garlasco_youtube_new_20261217/refetch_it.py` riscrive con la
funzione canonica `whisper_transcript(url, vid, language="it")` i 9 file
`language != it`, e aggiorna `transcripts-index.json`.

```text
$ python3 ops/jobs/garlasco_youtube_new_20261217/refetch_it.py
WHISPER TXHrtibkGfs was en → OK TXHrtibkGfs it 11 cues
... (9 video) ...
SKIP already it ZC-FebEjcL4

$ python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_youtube_new_20261217
TOTAL 10 | translated/original-missing 0   (10/10 whisper_asr, lang=it)
```

Il workaround costa: download audio + Whisper per ~29 min di video (~3 min
GPU nel batch), ed è per-job (non automatico nel tool canonico).

## Soluzione passo-passo

1. In [`SubtitleFetcherAdapter`](../../../internal/platform/youtube/subtitles.go)
   e [`fetchVTTPath`](../../../internal/platform/youtube/subtitles_fetch.go),
   trasportare la provenienza della traccia selezionata insieme a lingua,
   percorso e provider. Oggi il fallback per glob può scegliere qualunque VTT
   presente in cache e il bundle viene costruito con `IsOriginal: true`.
   Distinguere traccia originale manuale, ASR nativa, traduzione e provenienza
   sconosciuta usando i metadati del provider. Il suffisso del VTT identifica
   la lingua effettiva del testo. Il solo fatto che la traccia sia automatica
   dà informazioni sul metodo di generazione, senza stabilire se sia tradotta.
2. Registrare insieme al VTT un record di provenienza versionato. Scrivere
   VTT e record come una sola unità utilizzabile dai lettori e rigenerare o
   riclassificare le voci legacy prive di provenienza. Per richieste esplicite
   normalizzare i codici lingua, definire il match di varianti regionali
   (es. `it-IT` per la richiesta `it`) e limitare il lookup cache e il fallback
   ai candidati compatibili. Conservare gli errori di acquisizione classificati
   (cookie, rate limit, rete) quando manca una traccia utilizzabile.
3. In [`GetTranscript`](../../../internal/capabilities/assets/youtube/youtube_transcript.go)
   applicare lo stesso vincolo anche al secondo tentativo avviato da
   `prefer_original`. Con `language=it&prefer_original=1`, restituire `200`
   con originale verificato in italiano oppure il `404` strutturato già
   previsto per traccia mancante, con lingua richiesta e motivo. Se il
   chiamante accetta traduzioni, una traduzione nella lingua richiesta
   mantiene `is_original=false`, `translated=true` e la lingua di partenza
   quando nota. Senza lingua esplicita, preservare la ricerca dell'originale
   in qualunque lingua. Il ramo `asset_id` usa un resolver separato e richiede
   un test di compatibilità.
4. In [`clips_fetch_transcripts.py`](../../../ops/tools/clips_fetch_transcripts.py)
   leggere un `expected_language` opzionale per gruppo in `sources.json`
   e propagarlo da `load_sources` a `fetch_one`, al client HTTP, a
   `usable` e al fallback Whisper. Applicare la stessa validazione ai JSON
   già presenti e alle risposte ASR. Tentare prima l'originale conforme, poi
   l'ASR se richiesto e infine una traduzione etichettata se ammessa. Per
   gruppi senza lingua attesa mantenere la selezione originale e il
   riconoscimento automatico in Whisper. Registrare
   `requested_language`, lingua effettiva, provenienza e motivo del fallback
   nell'indice. Se nessun risultato è accettabile, lasciare un record
   `ok:false` con `error_class`. Una vecchia trascrizione incompatibile va
   esclusa anche dai consumer che leggono direttamente i file.
5. Verificare che la ripresa includa sia i record già falliti sia le cache
   incompatibili e i file mancanti leggendo i target da `sources.json`.
   Per Garlasco aggiungere `expected_language: "it"` alla copia di lavoro
   e usare una directory temporanea con il solo `sources.json` per verificare
   il ramo a cache fredda. Conservare le trascrizioni italiane già
   sostituite nel batch consegnato.

## Verifica che chiude il ticket

- Test Go su traccia manuale italiana, ASR nativa italiana, automatica
  tradotta con stessa lingua di destinazione, sola traccia inglese, VTT
  inglese in cache, cache legacy senza provenienza e guasti del downloader.
  Eseguire `go test ./internal/platform/youtube ./internal/capabilities/assets/youtube -count=1`.
- Test Python su italiano atteso con risposta inglese etichettata come
  originale, cache inglese con indice verde, ASR conforme o in lingua
  errata, gruppi multilingua senza vincolo e `--allow-translated`.
  Eseguire `python3 -m pytest ops/tools/tests/test_clips_fetch_transcripts.py ops/tools/tests/test_audit_transcripts.py -q`.
- Dopo il deploy, ripetere la GET documentata sopra per `TXHrtibkGfs` e
  `VY-2RNagvJM`, poi eseguire `clips_fetch_transcripts.py --fallback-audio`
  sotto `scripts/with-velox-auth` sulla copia di lavoro. L'endpoint
  sottotitoli restituisce l'originale italiano o il 404 strutturato. Il
  fetch del batch, con Whisper operativo, salva 10/10 originali italiani
  con cue e indice coerenti. Ripetere a cache calda e confrontare l'audit
  con i file effettivi.

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`.

- Python `ops/tools/clips_fetch_transcripts.py`: `normalize_lang`,
  `language_matches`, `compatible_with_expected`, `usable`; le tracce di lingua
  diversa da `expected_language` non vengono usate come originali e finiscono in
  quarantena `.incompatible.json`; rifiuto esplicito di traduzioni solo-testo
  (`TRANSLATION_ONLY` / `ASR_LANGUAGE_MISMATCH`). `audit_transcripts.py` espone
  `incompatible_language`.
- Go: `internal/platform/youtube/subtitles_provenance.go` (sidecar
  `.provenance.json`, `subtitleLanguageCompatible`, `filterCompatibleLangs`),
  `subtitles_fetch.go` (riuso cache compatibile, fallback esplicito),
  `subtitles.go` (bundle nil verso fallback Whisper se la lingua non è
  compatibile), `text_track_resolved_bundle.go` e `youtube_transcript.go`
  (provenance + `requested_language_missing` 404).
- `sources.json` del batch dichiara `expected_language: "it"` per tutti i 10
  video; la trascrizione Whisper IT resta l'originale usato dal batch.

Verifica:

```text
$ python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_youtube_new_20261217 --json
total=10 translated=0 flagged=[]
rows: 10/10 language=it source_language=it is_original=true translated=false incompatible_language=false

$ python3 -m pytest ops/tools/tests/test_clips_fetch_transcripts.py ops/tools/tests/test_audit_transcripts.py -q
18 passed
$ go test ./internal/platform/youtube ./internal/capabilities/assets/youtube -count=1
ok
```
