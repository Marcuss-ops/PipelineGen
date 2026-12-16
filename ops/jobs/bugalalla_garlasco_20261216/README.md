# Bugalalla Crime / Garlasco — ultimi 3 video, 2026-12-16

Canale: `https://www.youtube.com/@Bugalalla/videos` (Bugalalla Crime).
Ultimi 3 video caricati al 16/12/2026, tutti processati per `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`).
Sottocartelle create dai job: `20261216-clips-<video_id> - <titolo breve>`.

Formato: clip principali max 40s, hook e micro max 15s; copyright `{zoom_percent:5, mirror:true, old_tv_audio:true}`.
Trascrizioni: `transcripts/bugalalla/`; digest: `digests/`; editoriali: `editorial/bugalalla-<id>.json`; output: `output/bugalalla-<id>.json`; payload: `payloads/bugalalla-<id>.json`.

| Video | Titolo | Segmenti | Job | Stato | Cartella Drive |
|---|---|---|---|---|---|
| SEe2YzbubDQ | Garlasco Speciale: Oltre 200 foto inedite, che permettono una nuova ricostruzione del 13 Agosto 2007 | 16 (10 clip, 3 hook, 3 micro) | job_1797410804423010337_42128f31 | SUCCEEDED | `18DLowyx68lpuPNxAjSDeXRM4rTh0TM8S` |
| GNxDNM72Hk4 | Speciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - Le prove che fermano Bruzzone e Soci | 19 (13 clip, 3 hook, 3 micro) | job_1797410804449490297_6d6916c3 | SUCCEEDED | `1BTR1w1rgf6AEQ79FU0kmXhTgPYPqWZHB` |
| KY2REyCqGBI | Garlasco News: La Casta dei Consulenti chiamata a rispondere di fronte alla Procura di Pavia | 30 (24 clip, 3 hook, 3 micro) | job_1797410804500434420_dd5f3ba6 | SUCCEEDED | `1UCtBwAKflQ0AnJ-IV7TmS-p4URbCoERB` |

Totale: **65/65 segmenti** caricati su Drive e indicizzati (`verify.py` 3/3 OK; `verify_indexed.py` 65/65 searchable, `assembly_ready=true`, `index_state=INDEXED`).

## Note
- Ordine video dal più recente: `SEe2YzbubDQ` (16/12), `KY2REyCqGBI` (15/12), `GNxDNM72Hk4` (14/12).
- Nessun commit/push eseguito.

## Strumenti canonici (2026-12-16)

- Builder: `python3 ops/tools/clips_payload_builder.py --job-dir <job> [--dry-run] [--validate-job]` (wrapper `build_payloads.py`).
- Verifica: `./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir <job> --drive --output-json verify-result.json` (wrapper `verify.py`/`verify_indexed.py`); esito salvato in `verify-result.json`.
- Monitor: `./scripts/with-velox-auth python3 ops/tools/clips_wait.py --job-dir <job> --resume` (wrapper `wait_all.py`/`wait_job.py`); exit 2 = timeout, riprendere con `--resume`.
- Trascrizioni: `./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py --job-dir <job> [--retry-failed] [--fallback-audio]`; audit `python3 ops/tools/audit_transcripts.py --job-dir <job>`.
- Cue: `python3 ops/tools/clip_cues.py --transcript <file> range MM:SS-MM:SS` / `find` / `validate-editorial`.
- Append Yaya: `python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/clips_20261216 --video-id eaAHXmTPJEA --append --editorial editorial/yaya-eaAHXmTPJEA-more.json --dry-run` (esistenti 10 + nuovi 48 = 58, 0 sovrapposizioni).
- Copertura: `python3 ops/tools/clips_audit_coverage.py --job-dir <job> --video-id <vid> --editorial <file>`; soglie e override documentati in `docs/operations/media-clip-discovery-and-review.md` §5.
