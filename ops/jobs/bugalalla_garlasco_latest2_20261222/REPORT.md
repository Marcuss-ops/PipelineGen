# Bugalalla Crime — ultimo video Garlasco (2026-12-22)

## Scope

Gli ultimi 2 video del canale `https://www.youtube.com/@Bugalalla/videos` sono:

| video | data | titolo | stato |
|---|---|---|---|
| `RcxlPOdvvXY` | 22/12 | Garlasco News: Luigi Grimaldi - Un sasso nel bagno dei Poggi mai repertato o analizzato - Lesione N7 | **processato in questo job** |
| `wXCyNzsPrHo` | 21/12 | Speciale Garlasco: Ghizzoni svela la storia di quando Testi andò dalla Bocellari… | già processato il 21/12 (40 clip, `garlasco_new_20261221_wave2`) |

Su indicazione dell'operatore è stato processato **solo il video nuovo**, per
evitare duplicati su Drive. La cartella di destinazione è la canonica
`Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`), verificata
con `validate-clips-destination.sh --root 1N-Y9… 1N-Y9…`. La vecchia cartella
`Garlasco Bugalalla` (`1nWWcHi…`) è fuori dal root canonico e non è stata usata.

La sottocartella creata dal job porta il titolo del video:
`20261222-clips-RcxlPOdvvXY - Garlasco News: Luigi Grimaldi - Un sasso nel bagno dei Poggi mai repertato o analizzato - Lesione N7`
(id Drive `1OEwt173l5lhUcZvhS-O_oWV6HEpOYQ0i`).

## Esecuzione

- Trascrizione: 1569 cue `it`, traccia ORIGINAL auto_caption, 0 fallimenti.
- Editoriale: 40 segmenti (30 clip ≤40 s, 5 hook ≤15 s, 5 micro ≤10 s),
  coverage OK, ancorati a cue reali.
- Copyright: profilo `{zoom_percent:5, mirror:true, old_tv_audio:true}`.
- Job: `job_1797946585875671864_6bcda1a6`, chiave idempotenza
  `bugalalla-latest2-20261222-bugalalla-RcxlPOdvvXY`.
- Esito: `SUCCEEDED`, 40/40 file su Drive, 40/40 `INDEXED`, 0 retry terminali
  (un `RETRY_WAIT` transitorio risolto).
- Ricevute `copyright.v1` applicate alle 40 clip con
  `apply_copyright_receipts.go` (Canvas SSOT) perché il worker non le scrive
  ancora in fase di commit.
- Arricchimento vettoriale finale: 40 descrizioni dense con attribuzione
  `In questo video del canale YouTube Bugalalla Crime (…)`, riassunto,
  citazione reale dalla trascrizione e temi/persone; min 89 / media 119,2 /
  max 145 parole.

## Verifica

- `verify-result.json` finale: **ok=true, 1/1 job, 40 segmenti, 0 issue**
  (Drive 40/40, indice 40/40 `assembly_ready`, copyright 40/40 `verified`,
  inventario `batch_subset` 40/40).
- `enrich/verify-enrich.json`: 40/40 `INDEXED`, hash fresco, descrizione ≥30
  parole, attribuzione fonte, citazione, canale, topics, ricevuta copyright.

## Tempi (wall clock, `timing.jsonl`)

| Fase | t+ | Delta | Nota |
|---|---:|---:|---|
| discovery + gate destinazione | 24 s | 24 s | 2 tentativi per il root sbagliato |
| trascrizione | 43 s | 19 s | captions dirette, nessun ASR |
| editoriale | 139 s | 96 s | include 2 correzioni del generatore |
| payload builder | 241 s | 102 s | include re-build dopo fix hook |
| submit | 267 s | 26 s | preflight script-generated non applicabile |
| job extraction/upload/index | 887 s | **620 s** | fase prevalente |
| ricevute copyright | 1047 s | 160 s | riparazione post-hoc evitabile |
| verify (prima) | 1076 s | 29 s | 40 issue copyright |
| arricchimento + reindex | 1131 s | 55 s | 40 clip |
| verify finale | 1172 s | 41 s | 0 issue |

**Totale 19 minuti e 32 secondi** dall'individuazione del video alla verifica
finale. Il controllo ANN con la frase esatta
`Le intercettazioni tra gli ex avvocati di Andrea Sempio Grassi e Soldani`
porta 4 clip del nuovo video nei primi 100 risultati (migliore: posizione 7,
score 0,860): l'indicizzazione vettoriale è attiva e retrieve-able.

## Dove risparmiare tempo / velocizzare

1. **Ricevute copyright al commit (≈160 s + 1 verify).** Il worker dovrebbe
   scrivere `copyright_receipt` usando il blocco `copyright` del payload e lo
   SHA del segmento, invece di richiedere una patch per asset dopo il job.
2. **Descrizione densa già nel builder editoriale (≈85 s + un reindex).**
   Oggi la produciamo dopo la consegna; con titolo, canale e trascrizione
   disponibili prima del submit, la si può generare in `gen.py` e includere nel
   payload, eliminando il secondo ciclo `enrichclips` + indicizzazione.
3. **Meno segmenti o più concorrenza nel job (fino a ≈200 s).** 40 segmenti
   per un video da 67 min costano ~620 s; 25–30 segmenti ben scelti, o
   `concurrency` 4→8 previa certificazione su un batch piccolo, riducono il
   tempo prevalente senza perdere qualità editoriale.
4. **Template generator corretto (≈100 s).** Hook già limitati a 15 s e
   `subfolder_name` con titolo impostati prima del primo build evitano le due
   rigenerazioni che qui hanno consumato ~2 minuti.
5. **Un solo verify (≈60 s).** Se ricevute e descrizioni sono corrette al
   commit, basta la verifica finale; qui ne sono servite tre.
6. **Gate destinazione e strumento giusto (≈60 s).** Partire da `sources.json`
   con la cartella canonica e usare `submit.py` + `clips_wait.py` per
   `/api/clips/process` (non `submit-and-poll.sh`, che è per `script.generate`
   e rifiuta il campo `url`).

## Strumenti canonicali adottati

Questo batch è il primo validato end-to-end con la toolchain unificata:
`batch.json` + `clips_generate.py` (piano e limiti), nuovi step
`clips_enrich_editorial.py` (descrizione densa prima del payload), `clips_submit.py` (chiave idempotenza deterministica) e `clips_finalize.py`
(ricevute). Dry-run finali: generate `sources=1`, submit chiave
`bugalalla-garlasco-latest2-20261222-r1-RcxlPOdvvXY-05ad5cbd93b4f86b`,
finalize `jobs=1 checked=40 changed=0 anomalies=0`. Le responsabili dei
problemi di tempo sono documentate in `docs/changelog/2026-12-22.md` e nei
ticket CP-07/CP-08.

## File

`batch.json`, `sources.json`, `timing.jsonl`, `transcripts/`, `editorial/`, `payloads/`,
`output/`, `jobs.json`, `ack-*.json`, `job-result.json`, `wait-result.json`,
`copyright-receipt-repair.json`, `apply_copyright_receipts.go`,
`verify-result.json`, `verify-final.log`, `gen.py`, `submit.py`,
`prepare_enrichment.py`, `enrich/`, `verify_enrich.py`.

Nessun commit/push eseguito.
