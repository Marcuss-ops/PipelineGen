# RJ-05 — Certificare la consegna cumulativa dopo retry e submit parziali

**Stato:** PARZIALE — MANIFEST APPEND-ONLY E SCOPE BATCH CORRETTI; PROVENIENZA DRIVE APERTA  
**Priorità:** P1  
**Area:** tool operativi, manifest di batch e verifica asset  
**Collegamenti:** [SG-12](../script-generate-20261220/12-ripresa.md), [SG-14](../script-generate-20261220/14-consegna.md), [RJ-01](01-partial-success-retry.md)

## Evidenza

I report del 20 dicembre dicono che alcuni tentativi parziali avevano già consegnato asset prima del fallimento. Chicago ha eseguito r1/r2/r3; Lil Durk ha trovato due segmenti r1 nella cartella prima di inviare r3; Whack 100 ha avuto partial success al primo tentativo e poi una revisione del residuo. Chicago è stato verificato con `--inventory-scope batch_subset`; il report menziona asset di fallback inattesi nei folder TN8/VW1, ma riporta `ok=true` sul sottoinsieme.

Questo non prova che la consegna finale contenga duplicati. Prova che la verifica del solo insieme atteso dalla revisione corrente non mostra la provenienza completa degli asset già presenti.

## File da controllare

- `ops/tools/clips_verify.py`: scope inventario e collisioni tra revisioni.
- `ops/tools/clips_wait.py`: resume e registrazione upload completati.
- Manifest e script in `ops/jobs/*20261220*/`: revisione, job ID e segmenti per tentativo.

## Modifica richiesta, passo per passo

1. Salvare un manifest append-only per batch: batch ID, revisione, chiave idempotenza, job ID, source video, segmento, start/end, SHA, Drive file/folder ID, esito estrazione/upload e relazione `supersedes`.

2. Collegare ogni retry alla revisione precedente e al sottoinsieme preciso di item. Se aggiunge residui, registrarlo come append; se sostituisce l’insieme, marcare quali file sono superati e la procedura di quarantena.

3. Far produrre a `clips_verify.py` due esiti distinti: completezza dei segmenti previsti e inventario già presente. `batch_subset` può ignorare asset storici solo se distingue anche extra generati da tentativi precedenti, duplicati e collisioni.

4. Per ogni chiave `(video_id,start,end,policy)` verificare un unico asset canonico attivo. Con più ID, confrontare SHA e receipt: identici sono duplicati idempotenti; diversi sono conflitti da rivedere.

5. Associare i file Drive di ciascun job ai segmenti nel report. Un job `FAILED` con upload parziali deve restare nel manifest anche dopo che una revisione successiva ha completato il batch.

6. Aggiungere una modalità read-only di riconciliazione che riporti attesi, presenti, mancanti, duplicati, extra, revisioni proprietarie e file orfani. Tenere cleanup/quarantena separati dall’audit.

## Test richiesti

- r1 consegna 2/3 e fallisce; r2 consegna il residuo: 3/3, nessun duplicato.
- r1 e r3 producono stessa identità con SHA diversi: verify segnala conflitto.
- Folder con asset storici e extra dello stesso batch: `batch_subset` non nasconde gli extra propri del batch.
- Crash dopo upload Drive prima del manifest: riconciliare il file con chiave canonica senza nuovo upload.

## Criteri di chiusura

- [ ] Revisioni e upload parziali hanno provenienza nel manifest.
- [ ] Verify separa asset circostanti da residui e duplicati del batch.
- [ ] Verde prova conteggio, identità, SHA, cartella e indice della revisione finale.
- [ ] Audit read-only non cancella né modifica file.
