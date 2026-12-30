# Ticket — 50 calciatori leggendari: cartelle Drive + estrazione clip da interviste

Data: 2026-12-29. Repository attivo: `refactored/`.

## Obiettivo

- Creare 50 sottocartelle nella cartella Google Drive `Calcio`
  (`1SI0aPsTd2lLASlEJQyqesCI4ciK3ajwm`, link utente
  `https://drive.google.com/drive/u/1/folders/1SI0aPsTd2lLASlEJQyqesCI4ciK3ajwm`),
  una per cadauno dei 50 calciatori italiani più leggendari.
- Per ogni giocatore: trovare interviste YouTube/emittenti TV, trascriverle,
  estrarre momenti salienti in `clips` (≤40 s), `hooks` (≤15 s) e `micro`
  (≤15 s, 1–5 frasi), con `vector_description` ≥30 parole e attribuzione
  esplicita della fonte. Produrre ED ESCLUSIVAMENTE JSON strutturato.
- Processare tutto con copyright (`zoom_percent=5`, `mirror=true`,
  `old_tv_audio=true`).

## Stato

| Voce | Stato | Prova |
|---|---|---|
| 50 cartelle Drive | FATTO | `ops/jobs/calciatori_leggende_50_20261229/folders.json` (50 ID); `bin/admin drive-ls` riporta `folders=50` |
| Analisi job YouTube recenti | FATTO | vedi sotto |
| Discovery 2 interviste/giocatore (99 video) | FATTO | `ops/jobs/calciatori_leggende_interviste_20261229/sources.json`, `discovery/raw.json` |
| Trascrizioni originali IT | FATTO (83+1 Cassano) | `transcripts/`, `transcripts-index.json`; 16 URL senza trascrizione IT utilizzabile |
| Estrazione JSON (50/50 giocatori) | FATTO | `results/all.json`: 84 video, 1674 segmenti (1154 clip, 260 hook, 260 micro); min 44 parole/vector_description; 0 violazioni di durata/fonte |
| Job di estrazione clip | LANCIATI (84) | `jobs.json` (84 job), `submit*.log`, `wait*.log`; in esecuzione sul server |
| Verifica consegna | PARZIALE | 1 job verificato: 16/16 MP4 su Drive ma `assembly_ready=0`, `INDEXED=0`: media PostgreSQL disabilitato nel server (`POSTGRES-MEDIA-CUTOVER`), serve ripristino indicizzazione |

## Analisi dei job YouTube recenti (2026-12-29)

`youtube_jobs_index.json` (generato 2026-12-29T15:44Z): 791 clip totali nei 5 batch
recenti — guerra 244, cubamore 192, verissimo 189, bocchi_garlasco 86, attaccocuba 80.
Job editoriali recenti con conteggi medi: cronacanera 57 video / 196 clip / 91 hook /
90 micro; verissimo 34 / 90 / 66 / 33; guerra 33 / 146 / 64 / 34; mayweather 27 /
128 / 29 / 29; bocchi 14 / 47 / 26 / 13. Il formato consolidato è il JSON
`{video_url, title, clips, hooks, micro}` con descrizione vettoriale arricchita
(prima del submit) e ricevuta `copyright.v1`.

## Comandi dell'onda 1

```bash
cd refactored
python3 ops/jobs/calciatori_leggende_interviste_20261229/discover.py 2
./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py \
  --job-dir ops/jobs/calciatori_leggende_interviste_20261229
python3 ops/jobs/calciatori_leggende_interviste_20261229/make_editorials.py
python3 ops/tools/clips_enrich_editorial.py \
  --job-dir ops/jobs/calciatori_leggende_interviste_20261229
python3 ops/tools/clips_payload_builder.py \
  --job-dir ops/jobs/calciatori_leggende_interviste_20261229 \
  --allow-low-coverage --override-reason 'soglia coverage non raggiungibile (bucket 10/15min > durata video); segmenti reali da trascrizione'
./scripts/with-velox-auth python3 ops/tools/clips_submit.py \
  --job-dir ops/jobs/calciatori_leggende_interviste_20261229 --apply
```

Avanzamento: 6 onde (20 + 16 + 12 + 10 + 12 + 13 + 1 Cassano = 84 job). Antonio Cassano è stato coperto con una seconda ricerca (intervista BSMT, `jSYan_8W7lM`, trascrizione originale IT) perché le prime 2 interviste non avevano trascrizione utilizzabile.

Nota operativa: `clips_submit.py` scrive `jobs.json` come
`nome -> {idempotency_key, job_id, ...}`, mentre `clips_wait.py` si aspetta
`nome -> job_id`. Per il polling è stato derivato `jobs-wait.json`. Da correggere
nel canonicale per evitare l'`InvalidURL` su `/api/jobs/{dict}/status`.

## Verifica destinazione

```bash
./scripts/with-velox-auth scripts/validate-clips-destination.sh \
  --root 1SI0aPsTd2lLASlEJQyqesCI4ciK3ajwm 14sSekb42VpwXGT73cJowEevNyKln0iJO
# OK exit 0
```
