# Ticket — Batch YouTube "Garlasco universo" (clips_youtube_garlasco_universo_20261229)

Data: 2026-12-29
Stato: **in corso** (trascrizioni in corso, stop-and-go per rate limit YouTube)

## Obiettivo

Chiudere il batch clip "Garlasco universo": scoperta video YouTube, trascrizioni,
editoriali, generazione clip, submit, elaborazione e verifica finale (indice + Drive).

- Job dir: `ops/jobs/clips_youtube_garlasco_universo_20261229/`
- Group: `garlasco-universo`
- Cartella Drive: `Clips/Saggezza/Garlasco` (ID `1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`)
- Prefisso sottocartelle: `20261229-clips-garlasco-universo-`
- Copyright: zoom 5%, mirror, old_tv_audio (come da `batch.json`)

## Fatto

- **Discovery**: 30/30 query completate (`discovery/progress.txt` = `ALLDONE`, 30 file JSON).
- **`sources.json`**: 1 group, 173 URL unici (canali principali: Bugalalla Crime 17,
  Tag24 11, Tg1 9, Alex Munzone 9, DarkSide 7, ...).
- **Pulizia locale**: rimossi 2584 file clip già indicizzati e su Drive (19.8 GB liberati).
  `data/media/clips` ora 2.8 GB.
- **Batch cronaca nera** (`clips_youtube_cronacanera_20261229`): 57/57 job SUCCEEDED,
  377 segmenti, verifica canonica con 0 issue (indice + Drive).
- **Script pronti** nella job dir: `build_sources.py`, `fetch_parallel.py`, `fetch_seq.py`,
  `make_editorials.py`.

## Cosa manca da fare

### 1. Finire le trascrizioni (in corso)

Stato al momento del ticket: **173/173 record nell'indice, 28 ok, 145 falliti**
(rate limit YouTube: `YTDLP_BAD_RESPONSE`; alcuni `SUBTITLES_UNAVAILABLE`).

In esecuzione: `fetch_seq.py` (sequenziale, salva l'indice a ogni video, PID in
`/tmp/fetch_garlasco4.log`). Se muore, rilanciare (riprende solo i mancanti):

```bash
cd refactored
./scripts/with-velox-auth python3 ops/jobs/clips_youtube_garlasco_universo_20261229/fetch_seq.py
```

Per i video senza sottotitoli (`SUBTITLES_UNAVAILABLE`) si può usare il fallback audio
(Whisper locale, più lento):

```bash
./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py \
  --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229 --retry-failed --fallback-audio
```

Nota: il rate limit YouTube è temporaneo. Con troppe richieste ravvicinate (es. 6 worker)
YouTube risponde "Sign in to confirm you're not a bot". La modalità sequenziale con pausa
è la più affidabile.

Accettazione: tutti i video utilizzabili hanno trascrizione originale italiana in
`transcripts/garlasco-universo/<vid>.json` (`ok`, `is_original`, `language=it`, `cues`).

### 2. Generare gli editoriali e i payload

```bash
cd refactored
python3 ops/jobs/clips_youtube_garlasco_universo_20261229/make_editorials.py
./scripts/with-velox-auth python3 ops/tools/clips_generate.py --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229
# (opzionale: clips_enrich_editorial.py)
./scripts/with-velox-auth python3 ops/tools/clips_payload_builder.py \
  --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229 --no-coverage-gate --validate-job
```

Accettazione: `clips_payload_builder.py --validate-job` passa senza errori; i job sono
generati solo dai trascritti originali italiani (stesso filtro del batch cronaca).
Il numero di editorial dipende da quanti video avranno trascrizione ok.

### 3. Submit e attesa completamento

```bash
cd refactored
./scripts/with-velox-auth python3 ops/tools/clips_submit.py --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229            # dry-run
./scripts/with-velox-auth python3 ops/tools/clips_submit.py --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229 --apply
./scripts/with-velox-auth python3 ops/tools/clips_wait.py --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229 --jobs-json jobs-simple.json
```

Accettazione: tutti i job `SUCCEEDED` (0 `FAILED`).

### 4. Verifica finale canonica

```bash
cd refactored
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/clips_youtube_garlasco_universo_20261229 \
  --drive --inventory-scope batch_subset \
  --output-json ops/jobs/clips_youtube_garlasco_universo_20261229/verify-result.json
```

Accettazione: `ok: true`, `issues: []`, tutti i job verificati su indice e Drive.

### 5. Chiusura

- Aggiornare questo ticket con numeri finali: job, segmenti, issue, spazio disco.
- Segnalare i video scartati (senza sottotitoli o trascrizione non italiana).

## Rischi / blocchi noti

- **Rate limit YouTube**: rallenta o blocca le trascrizioni a tratti. Non è un errore del
  codice; si riprova più tardi sugli stessi video.
- **Tempo**: con 173 video il batch è molto più grande del cronaca (57 job). La fase di
  elaborazione clip può durare ore.
