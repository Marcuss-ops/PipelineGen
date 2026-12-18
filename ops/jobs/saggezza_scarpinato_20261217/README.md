# Batch Roberto Scarpinato — interviste TV/YouTube (17/12/2026)

Interviste e dichiarazioni pubbliche di **Roberto Scarpinato** (ex Procuratore
generale di Palermo, senatore M5S), raccolte da YouTube e processate con la
pipeline clip standard.

- **Job dir**: `ops/jobs/saggezza_scarpinato_20261217`
- **Group**: `scarpinato`
- **Drive**: `Clips/Saggezza/Roberto Scarpinato`
  (`1x42uafyiZvK2eC8eRNS8AkFoLJj6yMUQ`)
- **Video**: 13
- **Segmenti**: 183 = **107 clip intervista** (max 40 s) + **33 hook clip**
  (max 15 s) + **43 microclip** (1–5 frasi, max 10 s)
- **Copyright**: `{"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`
  su tutti i payload
- **Trascrizioni**: 13/13 originali in italiano (9 `auto_caption`,
  1 `youtube_subtitle`, 3 `whisper_asr`; 0 traduzioni)
- **Esito**: 13/13 job `SUCCEEDED`, 183/183 segmenti caricati su Drive e
  indicizzati; `clips_verify.py` → `ok: true`, `issues: []`

## Video processati

| Video ID | Canale | Durata | Clip/Hook/Micro | Titolo | Job ID | Drive folder |
|---|---|---:|---:|---|---|---|
| XvcQvxim-Sg | Pupia News | 1338 s | 10 / 3 / 4 | Roberto Scarpinato - Nella nuova relazione della Commissione Antimafia ... (16.12.26) | job_1797519014465715174_6ac23d61 | 16JppkauuLVPmBhwXRUMwrRyy5Sr885Ob |
| efJkOuBhWOo | Il Fatto Quotidiano | 402 s | 6 / 2 / 3 | Scarpinato: “La Commissione Antimafia è morta”. Il M5S abbandona i lavori | job_1797519017631773301_22dd4ae1 | 1-Cdh7-1kdDWyK51Gx-Eh80XQe2fND23z |
| krX6yjOR0NY | AGENZIA ITALIA NEWS | 315 s | 5 / 2 / 2 | «FASCISTI, SCIACQUATEVI LA BOCCA» - SCONTRO TRA SCARPINATO E GASPARRI SULLA COMMISSIONE ANTIMAFIA | job_1797519019644260016_86e91e15 | 1uDMqDKDREBOVFCBsHoFeOfBOCkgtZP5Q |
| Nu6lcFP4eWk | Vista Agenzia Televisiva Nazionale | 196 s | 5 / 2 / 2 | Scarpinato: "Meloni perde le staffe perché su Ciavardini colpite le corde del cuore" | job_1797519010438323149_ba302b91 | 1DfRHA21N1WHnYhYS_LwlSb1GEoJdZnCx |
| F1kF03C-MP8 | La7 Attualità | 1744 s | 10 / 3 / 4 | “Questo è un Paese che ha bisogno di libertà” - L’intervista al Senatore Roberto Scarpinato | job_1797519002365013937_d9d3ae26 | 1CkWsNoiFejj4wEqPw2QTK13qALtkMC3l |
| JCPQDH-dz4o | 884C25 | 1731 s | 10 / 3 / 4 | La drammatica testimonianza di Roberto Scarpinato: È in gioco la storia delle stragi. (integrale) | job_1797519006410183517_788e1755 | 1kZOsKfirLKSoUct_VVQEh3cUXEUsSyZe |
| wDfnHWsScWA | MoVimento 5 Stelle | 2021 s | 10 / 3 / 4 | Roberto Scarpinato intervistato a "Piazza Pulita" La7 3/12/2026 | job_1797519027693176206_5263b0a3 | 1-o3t9ooVxI7_nLilQupUy80xeLJ0nta_ |
| pe6bkHZNY9M | Rai | 284 s | 5 / 2 / 2 | Roberto Scarpinato respinge le accuse e difende il suo ruolo - Agorà 08/10/2026 | job_1797519021657082554_dd3a220b | 1zDHQAR_aBsgwpSHvyYHVcU7plfCSG-8W |
| Icd9oLWF6bk | Malgradotutto | 1197 s | 8 / 2 / 3 | SCONTRO COLOSIMO - SCARPINATO IN COMMISSIONE ANTIMAFIA, PER UNA DOMANDA A DELMASTRO | job_1797519004398835319_f54967db | 1RH3tzp9hT33novBS_5wzQaOuS1mqjxwk |
| MO4SvonfbPQ | MoVimento 5 Stelle | 1330 s | 10 / 3 / 4 | Roberto Scarpinato - "La vera posta in gioco" - Episodio 1 | job_1797519008427307795_a2ee68e2 | 1JmByQoewplkl0QVTqailroMKCvXVxCuT |
| tY6Jrig36d4 | Il Fatto Quotidiano | 832 s | 8 / 2 / 3 | Scarpinato racconta la piramide di potere del governo: "C'è un super conflitto di interessi" | job_1797519023669780478_b3135ce2 | 1D8P1rDxO3Q9MXu9Dah4_-qH9S5HNt8Hf |
| vy7HVFYxKmo | ANTIMAFIADuemila TV | 1244 s | 10 / 3 / 4 | Scarpinato: “Gli uomini che stanno dietro le stragi si sono riciclati nel potere di oggi” | job_1797519025681862531_8c544c38 | 1QqczbxMpkaL1CeM7gTILsc6azX-YRXLT |
| V-5QfP1Rrok | MoVimento 5 Stelle | 1655 s | 10 / 3 / 4 | Roberto Scarpinato ospite a "Lo Stato delle cose" - 29/9/2025 | job_1797519012451648443_56cb65ae | 17CBirMbhiIDKOT40JE9DNiKxxPAtVkvD |

## File e comandi

- Ricerca: `ops/jobs/saggezza_scarpinato_20261217/search-1/2/3.json`
- Sorgenti validate: `sources.json` (`latest_channel_videos.py --check` → OK,
  `expected_language=it`)
- Trascrizioni: `transcripts/scarpinato/<video>.json`,
  `transcripts-index.json`; `audit_transcripts.py` → 13/13 `ORIGINAL` in `it`
- Editoriali: `editorial/scarpinato-<video>.json` generati da `gen.py`
  (`MAX_CLIP=40`, `MAX_HOOK=15`, `MAX_MICRO=10`)
- Payload: `payloads/scarpinato-<video>.json`; `build_payloads.py` →
  13 payload, 183 segmenti, 0 violazioni.
  Tre override di copertura registrati in
  `output/*.coverage-override.json` per `Icd9oLWF6bk`, `MO4SvonfbPQ`,
  `vy7HVFYxKmo`: gate bucket da 10 minuti non applicabile a video da ~20 minuti
  (2–3 bucket effettivi) con clip distribuite su tutta la durata.
- Submission: `submit.py` (idempotency key
  `saggezza-scarpinato-20261217-<video>`), `jobs.json`, `ack-<video>.json`
- Attesa consegna: `wait_all.py` → `wait.log`: `ALL DONE elapsed 1473.8s;
  jobs=13`; tutti `SUCCEEDED` con `drive.pending=0`, `index.pending=0`
- Verifica canonica:
  `TMPDIR=/var/tmp ./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir ops/jobs/saggezza_scarpinato_20261217 --sources ops/jobs/saggezza_scarpinato_20261217/sources.json --drive --output-json ops/jobs/saggezza_scarpinato_20261217/verify-result.json`
  → `{"ok": true, "jobs_total": 13, "jobs_ok": 13, "segments_total": 183, "issues": []}`
- JSON strutturato per output utente: `structured-clips.json` (completo),
  `structured-clips-compact.json`, `structured-clips-slim10.json`

Nessun commit/push eseguito.
