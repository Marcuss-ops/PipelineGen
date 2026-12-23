# Whack 100 arrest — batch clip succose 2026-12-23

## Esito

**5/5 job SUCCEEDED, 48/48 segmenti verificati (0 issues).**
Verifica canonica `clips_verify.py --drive --inventory-scope batch_subset`:
per ogni video search=unique=ready=expected=drive e inventory `matched=expected`.

| Video | Canale | Durata | Clip | Hook | Micro | Totale |
|---|---|---|---|---|---|---|
| cvh8XHZ0yr8 — It Keeps Getting Worse For Wack 100 | Poetik Flakko | 913s | 8 | 2 | 2 | 12 |
| K_815CNPKno — Arrested & Possible Murder Charges Pending!? | Poetik Flakko | 962s | 8 | 2 | 2 | 12 |
| U8WZamejAnI — Arrested For Putting Hit On Aaron The Plumber… | Crank Lucas | 536s | 4 | 1 | 1 | 6 |
| hxx2gFKDf6I — The Truth About What Really Happened! FAKE NEWS | Al Profit | 678s | 4 | 1 | 1 | 6 |
| SDp9XMjQVWg — Charleston White REACTS To Wack 100 Getting Arrested | STINGY KAY | 953s | 8 | 2 | 2 | 12 |
| **Totale** | | | **32** | **8** | **8** | **48** |

Nessuno dei 5 video era già in catalogo (verificato via `/api/media/search` per source_id).

## Regole applicate

- **Max 40 s per segmento**: tutti i clip 24–40 s (builder fail-closed), hook ≤15 s, micro ≤10 s.
- **Blocchi logici/impatto**: finestre selezionate a mano dalle trascrizioni (timeline
  dell'arresto, telefonata incriminata "you cost 1500", murder conspiracy charges,
  Tasha K three-finger/hacking, Charleston White su Bali/customs, "it was a play",
  teoria spoof call). Boundary agganciati alle cue reali (`snap_window`).
- **Minimo 30 parole per segmento indicizzato**: `clips_enrich_editorial.py --min-words 30`
  prima del builder; vector_description 30–167 parole.
- **Fonte indicata correttamente**: template dell'enricher "In questo video del canale
  YouTube <canale> («titolo»), dedicato a Wack 100, si parla di …" + citazione reale della
  trascrizione + persone nominate; payload con campo `source_channel` dedicato
  (Poetik Flakko / Crank Lucas / Al Profit / STINGY KAY).

## Indicizzazione

- enrichment eseguito **prima** del payload builder: il testo denso entra nel flusso
  di commit e viene indicizzato subito, senza secondo ciclo enrich+reindex.
- Ogni asset: upload Drive + `index.indexed` completo, `assembly_ready` misurato,
  ricevuta copyright (`copyright.v1`) al commit.
- Drive: cartelle separate per video sotto `Clips/Rap/Whack 100` (canonico `12Xm2djLK3…`):
  `20261223-clips-<video_id> - <titolo>`.

## Note di pipeline

- Il builder esigeva `duration_s` nell'editoriale: aggiunto con le durate misurate
  via `/api/clips/info` (913/962/536/678/953).
- Gate di copertura: conteggi clip/hook/micro soddisfatti legittimamente; override
  registrato solo per i **bucket da 10 min** (matematicamente impossibili su video
  9–16 min: `ceil(durata/600) < min_buckets`) con `--allow-low-coverage`.
- Fix `ops/tools/clips_verify.py`: accetta sia l'entry dict di `jobs.json`
  (`clips_submit.py` ≥ r2: idempotency_key/job_id/name/payload_sha256) sia il
  job_id stringa storico. Prima del fix la verifica falliva con `InvalidURL`.

## Comandi

```bash
./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py --job-dir ops/jobs/whack100_succose_20261223
python3 ops/jobs/whack100_succose_20261223/make_editorial.py
python3 ops/tools/clips_enrich_editorial.py --job-dir ops/jobs/whack100_succose_20261223 --min-words 30
python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/whack100_succose_20261223 --validate-job
./scripts/with-velox-auth python3 ops/tools/clips_submit.py --job-dir ops/jobs/whack100_succose_20261223 --apply
./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir ops/jobs/whack100_succose_20261223 --drive --output-json verify-result.json --inventory-scope batch_subset
```
