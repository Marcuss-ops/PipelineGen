# 07 — [P1] `garlasco_garofano_serie10`: 9 episodi su 10 annullati il 15/12 e mai reinviati

**Data:** 2026-12-16
**Stato:** APERTO
**Payload:** `ops/jobs/garlasco_garofano_serie10_20261215/payloads/garlasco-garofano-0N-*.generate.json`
**Manifest:** `ops/jobs/garlasco_garofano_serie10_20261215/manifest.json`

## Evidenza

- Il 15/12 tra 20:03Z e 20:08Z sono stati annullati 9 episodi (01, 03–10); **ep02** è `SUCCEEDED` in 1534,8 s (`garlasco_garofano_02_saviano_sistema_camorra_media`).
- Nessun altro job per questi 9 progetti risulta creato il 16/12; quindi 9 video mancano alla serie.
- I payload sono v13 (26 clip originali, 21+5) e passano la validazione locale; il preflight HTTP non è stato rifatto dopo il deploy `164648f30`.

## Elenco progetti da consegnare

| Ep | Payload | Project | Idempotency key proposta |
|---|---|---|---|
| 01 | `garlasco-garofano-01-corona-registrazioni-garlasco.generate.json` | `garlasco_garofano_01_corona_registrazioni_garlasco` | `garlasco-garofano-01-corona-registrazioni-garlasco-20261216-v3` |
| 03 | `garlasco-garofano-03-garofano-ris-contatti-2026.generate.json` | `garlasco_garofano_03_garofano_ris_contatti_2026` | `...-20261216-v3` |
| 04 | `garlasco-garofano-04-accademia-forense-consulenze.generate.json` | `garlasco_garofano_04_accademia_forense_consulenze` | `...-20261216-v3` |
| 05 | `garlasco-garofano-05-sempio-impronta-33-dna.generate.json` | `garlasco_garofano_05_sempio_impronta_33_dna` | `...-20261216-v3` |
| 06 | `garlasco-garofano-06-stasi-revisione-brescia.generate.json` | `garlasco_garofano_06_stasi_revisione_brescia` | `...-20261216-v3` |
| 07 | `garlasco-garofano-07-marco-poggi-intercettazioni.generate.json` | `garlasco_garofano_07_marco_poggi_intercettazioni` | `...-20261216-v3` |
| 08 | `garlasco-garofano-08-archiviazione-2017-sei-indagati.generate.json` | `garlasco_garofano_08_archiviazione_2017_sei_indagati` | `...-20261216-v3` |
| 09 | `garlasco-garofano-09-lovati-difese-tribunale.generate.json` | `garlasco_garofano_09_lovati_difese_tribunale` | `...-20261216-v3` |
| 10 | `garlasco-garofano-10-verita-processuale-2007-2027.generate.json` | `garlasco_garofano_10_verita_processuale_2007_2027` | `...-20261216-v3` |

Verifica gli idempotency key effettivi già usati nello `submitted_jobs.jsonl` (il file è JSON indentato, non JSONL riga-per-riga): non riusare una chiave esistente.

## Soluzione passo-passo

### Passo 1 — Verifica che non ci siano già job riusciti (guardrail ri-esecuzioni, ticket 08)
```bash
cd refactored
for p in $(python3 - <<'EOF'
import json
for e in json.load(open('ops/jobs/garlasco_garofano_serie10_20261215/manifest.json')):
    print(e['project'])
EOF
); do
  echo "== $p"
  sqlite3 -readonly data/jobs/jobs.db.sqlite \
    "select id,status,substr(completed_at,1,16),idempotency_key from jobs where project='$p' order by created_at;"
done
```
Atteso: ep02 `SUCCEEDED` (saltarlo); gli altri nessun job o solo `CANCELLED`.

### Passo 2 — Preflight HTTP dell'episodio canary (ep01)
```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_garofano_serie10_20261215/payloads/garlasco-garofano-01-corona-registrazioni-garlasco.generate.json \
  garlasco_garofano_01_corona_registrazioni_garlasco \
  garlasco-garofano-01-corona-registrazioni-garlasco-20261216-v3 0 \
  --allow-server-revision
```
Se il preflight rifiuta (durata, finestre, copertura): correggi il payload col builder (`build_10_jobs.py`) prima di procedere, non forzare.

### Passo 3 — Canary ep01 e certificazione
```bash
scripts/submit-and-poll.sh \
  ops/jobs/garlasco_garofano_serie10_20261215/payloads/garlasco-garofano-01-corona-registrazioni-garlasco.generate.json \
  garlasco_garofano_01_corona_registrazioni_garlasco \
  garlasco-garofano-01-corona-registrazioni-garlasco-20261216-v3 4200 \
  --allow-server-revision | tee ops/jobs/garlasco_garofano_serie10_20261215/logs/ep01-v3.log
```
Solo dopo `SUCCEEDED` + verifica `/full` (manifest, Drive ID, durate, `CERTIFIED_SUMMARY`), salva la certificazione JSON come previsto da `scripts/submit-series-batch.sh --certification FILE` (vedi `docs/operations/canary-series-and-drain-deploy.md`).

### Passo 4 — Restanti 8 episodi
Usa lo script batch con la certificazione, oppure loop controllato uno alla volta (con lane 1 max 1 in coda; con lane 2 max 2):
```bash
scripts/submit-series-batch.sh ops/jobs/garlasco_garofano_serie10_20261215/payloads \
  garlasco_garofano_01_corona_registrazioni_garlasco \
  --certification ops/jobs/garlasco_garofano_serie10_20261215/canary-certification.json \
  --timeout 4200 \
  -- --allow-server-revision
```
Prima di ogni submit verifica col query del Passo 1 che il progetto non abbia già un `SUCCEEDED` (evita il problema del ticket 08). Non superare 2 longform in parallelo finché il ticket 01 non è chiuso con numeri.

### Passo 5 — Chiusura serie
Per ogni episodio: `/full` `SUCCEEDED`, Drive ID, durata video/audio, `manifest_sha256`, `final_mp4_sha256`. Aggiorna `manifest.json` (stato + job_id) e `submitted_jobs.jsonl`.

## Rischi e rollback

- Rollback non applicabile a un job consegnato; un episodio FAILED deterministico va corretto nel payload/codice e reinviato con `--ack-previous-failure`.
- Non cancellare job `RUNNING` per fare posto: con lane 1/2 la coda è il meccanismo previsto.

## Criteri di chiusura

- [ ] 9 episodi `SUCCEEDED` verificati in `/full` e su Drive (ep02 già fatto).
- [ ] `manifest.json` e `submitted_jobs.jsonl` aggiornati per tutti.
- [ ] Nessun episodio ri-eseguito dopo un `SUCCEEDED`.
