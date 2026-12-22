# CP-14 · Test end-to-end di regressione sui sei batch

**Stato:** PARZIALE · P0 · proposto il 2026-12-22
**Area:** `ops/jobs/*`, isolated test env, `internal/platform/postgres/media`, `ops/tools/`
**Evidenza:** 80/80 job riusciti, 1.614 clip, 1.613 ricevute riparate, 225 deferral, 241 result duplicati.

[Indice della wave](00-INDEX.md) · Blocca la chiusura di: [CP-01](01-P0-upsert-preservazione-certificazioni.md), [CP-02](02-P0-resume-consegna-senza-riestrazione.md), [CP-03](03-P0-deduplicazione-risultati.md), [CP-04](04-P0-certificazione-prima-di-succeded.md)

## Problema

L'ipotesi “secondo commit con metadati parziali sovrascrive la ricevuta” è
supportata dalla forma del codice e dai sintomi, ma non è ancora dimostrata con
una traccia di singola scrittura PostgreSQL. Senza quella prova rischiamo di
automatizzare una riparazione invece di eliminare la causa.

## Obiettivo

Riproduce in ambiente isolato i sei batch reali, con gli stessi payload e le
stesse identità, e misurare:

1. quante volte `h.svc.Extract` viene chiamato dopo il primo deferral;
2. quante volte `metadata_json` perde `copyright_receipt`;
3. quante volte una patch tecnica cambia `folder_id`/`folder_path`;
4. quanti `result.items` duplicati vengono prodotti;
5. se il verifier interno (CP-04) avrebbe bloccatto il `SUCCEEDED`.

## Ambiente di test — regole

- Database e media store **clonati**, mai production.
- Drive simulato o sandbox; nessun upload reale.
- Token di test, non quelli operativi.
- I job dei sei batch restano intatti: la riproduzione crea nuovi job con
  suffisso `-regression-20261222`.
- Ogni scrittura PostgreSQL di `media_assets` viene registrata con:
  `asset_id`, SHA prima/dopo, campi cambiati, ricevuta presente prima/dopo,
  provenienza del commit.

## Sequenza di riproduzione

### 1. Preparare i manifest di input

Per ogni batch usare solo i file già presenti:

- `ops/jobs/malanga_interviste_20261222/payloads/*`
- `ops/jobs/garlasco_new_20261221_late/payloads/*`
- `ops/jobs/garlasco_new_20261221_wave2/payloads/*`
- `ops/jobs/ballando_stelle_20261221/payloads/*`
- `ops/jobs/sibaldi_saggezza_20261221/payloads/*`
- `ops/jobs/rapina_villa_milano_20261221/*`

Non modificare i payload originali.

### 2. Baseline “prima del fix”

Eseguire il codice attuale con strumentazione minima:

- log di ogni `CommitTxRaw` con SHA e ricevuta;
- contatore `extract.calls`;
- dump di `result.items` prima della persistenza.

Verificare di riuscire a riprodurre almeno un caso di ricevuta mancante dopo un
deferral. Se non si riproduce, il ticket CP-01 cambia diagnosi: va riscritto con
l'evidenza reale prima di ulteriori fix.

### 3. Baseline dopo i fix

Rieseguire con CP-01/02/03/04 attivi. Risultati attesi:

| Metrica | Prima | Dopo |
|---|---:|---:|
| Job terminali `SUCCEEDED` | 80 | 80 |
| Ricevute presenti senza repair | 1/1.614 | 1.614/1.614 |
| `extract.calls` dopo deferral | da misurare | 0 |
| `result.items` duplicati | 241 | 0 |
| Job `SUCCEEDED` con issue certificazione | centinaia | 0 |
| Patch manuali necessarie | 1.613 | 0 |

### 4. Test di stress mirati

Oltre ai sei batch:

- 10 commit ripetuti dello stesso asset (CP-01);
- 10 deferral consecutivi (CP-02);
- restart del worker durante l'attesa Drive (CP-02);
- ricevuta come stringa vs oggetto (CP-04/06);
- SHA diverso per la stessa identità (CP-01/03);
- cartella vuota in un commit successivo (CP-01/06).

### 5. Canarino reale

Solo dopo i test isolati:

1. Un batch piccolo reale (5–10 clip) con policy copyright attiva.
2. Nessun helper one-off, nessuna patch manuale.
3. `clips_finalize.py --dry-run` (CP-07) riporta `changed=0`.
4. `clips_verify.py --inventory-scope batch_subset` riporta `issues=0`.
5. `batch-state.json` (CP-11) riporta tutte le fasi `done`.

## Comandi di verifica

```bash
# unit/integration dei quattro fix bloccanti
go test ./internal/platform/postgres/media -run 'Certification' -count=1
go test ./internal/capabilities/youtube/jobs -run 'Resume|ResultDedupe|CertificationBarrier' -count=1
go test ./internal/capabilities/youtube/usecase -run 'CertificationVerifier' -count=1
make verify-main

# regressione Python
python3 -m pytest ops/tools/tests -q

# verifica finale del canarino
scripts/with-velox-auth \
  scripts/with-velox-media-env \
  python3 ops/tools/clips_verify.py --job-dir <canarino> \
  --inventory-scope batch_subset --output-json <canarino>/verify-result.json
```

**Aggiornamento 22/12 — riproduzione deterministica parziale:** `cp14_certification_replay_test.go` riproduce la perdita della ricevuta con la semantica legacy (metadata sostituiti + folder vuoti) e verifica che 10 replay parziali con la correzione conservino la ricevuta; copre anche il rifiuto di byte nuovi senza prova quando `RequireCertification` è attivo. Comando verde: `go test ./internal/platform/postgres/media -run CP14 -count=1`. I sei batch in ambiente isolato e il canary reale non sono stati eseguiti: i criteri di chiusura restano parziali.
## Criteri di chiusura

- [ ] Sequenza dannosa riprodotta o diagnosi CP-01 riscritta con evidenza.
- [ ] Sei batch riprodotti con 0 ricevute mancanti e 0 duplicati.
- [ ] Canary reale completato senza riparazioni manuali.
- [ ] Seconda esecuzione del finalizzatore con `changed=0`.
- [ ] Tutti i job storici e i verify-result chiusi intatti.

## Nota finale

Questo ticket è la condizione di uscita della wave: anche se i singoli ticket
sono implementati, la wave resta APERTA finché il canarino reale non passa
senza interventi manuali.

## Aggiornamento implementativo — 22/12/2026

**Stato: PARZIALE — wave ancora APERTA.**

- `ops/tools/clips_regression.py` è read-only: `--apply` viene rifiutato senza
  `VELOX_REGRESSION_ENV=isolated`; anche in isolated stampa solo il replay
  plan e non invia job.
- `canary_gate` richiede `changed=0`, `verify.ok`, `issues=0`,
  `scope=batch_subset` e assenza di flag permissivi.
- `cp14_certification_replay_test.go` riproduce la perdita con semantica
  legacy e verifica 10 replay senza perdita con la correzione.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_regression.py -q`
  → **4 passed**; test Go mirati → **OK**.

**Rimane da fare (fuori dal repository):**
1. ambiente isolato con PostgreSQL strumentato e trace delle scritture
   `CommitTxRaw` / `metadata_json`;
2. replay dei sei batch con confronto tra prove originali e ricostruite;
3. canary reale 5–10 clip: `extract.calls` costante ai deferral, zero
   `result.items` duplicati, nessuna ricevuta cancellata;
4. `clips_finalize.py --dry-run` con `changed=0` e
   `clips_verify.py --inventory-scope batch_subset` con `issues=0`.

Solo dopo questi passi la wave può passare a `RISOLTA`. Nessun job storico è
stato toccato.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PARZIALE · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Ambiente isolato con PostgreSQL strumentato e trace `CommitTxRaw`/`metadata_json`; replay dei sei batch; canary reale 5–10 clip con `extract.calls` costante e zero duplicati; `clips_finalize.py --dry-run` con `changed=0` e `clips_verify.py --inventory-scope batch_subset` con `issues=0`.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
