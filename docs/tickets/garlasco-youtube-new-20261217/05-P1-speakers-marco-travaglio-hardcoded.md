# 05 — [P1] Metadati: `speakers` contiene `Marco Travaglio` hardcoded su tutti i 10 video (82 clip)

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `ops/jobs/garlasco_youtube_new_20261217/gen.py:416`, editoriale/payload del batch, `ops/tools/clips_payload_builder.py`, ingest metadata (`speakers`), dedup per `(video_id, start_sec, end_sec)`

## Evidenza misurata

`gen.py` del batch è stato derivato da
`garlasco_interviste_rovelli_travaglio_20261216/gen.py` (batch Travaglio).
La riga 416 dell'originale — e quindi del derivato — è:

```python
"speakers": [x for x in [speaker, "Marco Travaglio"] if x],
```

Risultato: tutti i 7 set di speakers nei payload del batch (10 video, 82
segmenti) includono `Marco Travaglio`, compresi Tg1, TG La7, La Repubblica,
Il Mattino, Rai Storie italiane, Canale 122, Telecittà, Agenzia Italia News:

```text
$ python3 - <<'PY'
import json,glob
sp=set()
for f in glob.glob('ops/jobs/garlasco_youtube_new_20261217/payloads/*.json'):
    for s in json.load(open(f))['segments']:
        sp.add(tuple(s.get('speakers') or []))
print(len(sp)); [print(x) for x in sp]
PY
7
('Giletti Garofano', 'Marco Travaglio')
('De Stefano Capra', 'Marco Travaglio')
('errori RIS 2007', 'Marco Travaglio')
('perito De Stefano', 'Marco Travaglio')
('prove RIS', 'Marco Travaglio')
('Garlasco / Luciano Garofano', 'Marco Travaglio')
('RIS Palmegiani Taormina', 'Marco Travaglio')
```

Verifica su un asset consegnato (`velox clips get yt_TXHrtibkGfs_0_9_v1 --json`):
`metadata.speakers = ["Luciano Garofano", "Marco Travaglio"]` — il secondo è
falso; il video è un servizio Tg1 su Garofano in Procura.

## Impatto

- Metadati pubblicati errati su 82 asset (e quindi su ricerca/descrizioni e
  indici embedding): "Marco Travaglio" compare come speaker di servizi Tg1/Rai.
- Il difetto non è correggibile con un nuovo submit dello stesso payload: il
  server deduplica gli asset per `(video_id, start_sec, end_sec)` ignorando
  categoria/nome/metadata (già documentato nel README 2026-12-16). Serve un
  percorso di enrichment/reprocess dei metadata.

## Causa di processo

Non esiste un generatore editoriale condiviso: ogni batch copia e adatta un
`gen.py` di un batch precedente. Le costanti specifiche del batch (speakers,
persone, tag) viaggiano di copia in copia senza validazione contro il
`sources.json`/`requested_for`.

## Soluzione passo-passo

1. Congelare l'identità della consegna partendo da
   [`jobs.json`](../../../ops/jobs/garlasco_youtube_new_20261217/jobs.json),
   `payloads/` e [`verify-result.json`](../../../ops/jobs/garlasco_youtube_new_20261217/verify-result.json).
   Leggere i job completi e risolvere ogni riga per ID video e intervallo
   effettivo di taglio. Controllare l'ID asset completo e la leaf del job
   con `velox clips get <asset_id> --json`. Salvare 82 righe uniche con
   job, intervallo, asset, cartella, checksum, riferimenti Drive,
   speakers prima/dopo e motivazione. Un ID mancante, ambiguo o in un
   altro batch blocca l'applicazione di quella riga.
2. Verificare speaker per segmento usando traccia audio, cue e, quando
   disponibili, identificazioni nel video. Le label `requested_for`
   comprendono anche argomenti come `errori RIS 2007`: mantenerli nel
   modello editoriale come argomenti. Usare una lista vuota per uno
   speaker non identificato, separando persone citate e persone che
   parlano. Per il campione Tg1, verificare Garofano sul segmento
   prima di conservarlo. Annotare i casi che richiedono revisione umana.
3. In [`gen.py`](../../../ops/jobs/garlasco_youtube_new_20261217/gen.py)
   rimuovere l'iniezione del nome hardcoded e il fallback da etichetta a
   speaker. Introdurre `speakers` per item da dati editoriali espliciti
   associati a video e intervallo, con contratto verificato dal
   [builder](../../../ops/tools/clips_payload_builder.py). Consentire il
   campo legacy a livello di video per chi lo usa, con precedenza
   dell'item quando presente anche se vuoto. Distinguere `[]` esplicito
   da campo assente lungo DTO e
   [`service_enrich.go`](../../../internal/capabilities/youtube/metadata/service_enrich.go),
   oggi incline a riempirlo quando la lista ha lunghezza zero. Estendere
   il generatore condiviso per la composizione dei metadati comuni. Mantenere le decisioni editoriali nei dati di ogni batch.
4. In una copia del job generare gli artefatti locali e lanciare il
   builder canonico con `--validate-job`. Confrontare per chiave
   `(video_id,start,end)` con la consegna originale. La riparazione
   riguarda gli 82 intervalli consegnati. Se rigenerazione o snap
   cambiano gli intervalli, applicare le sole correzioni della mappa
   revisionata agli artefatti basati sui payload consegnati.
5. Implementare una riparazione amministrativa mirata usando il writer
   metadata canonico
   [`PostgresMediaCommitter`](../../../internal/platform/postgres/media/clip_writer.go)
   e il confine `AssetCommitter`. Il generico
   [`UpdateClip`](../../../internal/capabilities/assets/clips/ingest_update.go)
   oggi ignora `speakers`. Il resubmit percorre la dedup dei clip.
   Prevedere anteprima dry-run, confronto del valore/revisione atteso
   sotto lock, patch limitata ai campi confermati, esito per asset e
   report riprendibile. Se un enrichment pendente può ripristinare gli
   input vecchi, attendere il completamento o escludere le revisioni
   superate prima di applicare. Fare un canarino sul campione Tg1,
   rileggerlo e poi processare le altre 81 righe. Le righe già applicate
   devono risultare idempotenti. Riesaminare le modifiche concorrenti.
6. Ricomporre `people` e i campi derivati dagli speaker corretti,
   preservando le menzioni indipendentemente verificate. Il writer
   metadata attuale riusa il `search_text` precedente: usare la logica
   di [`SearchTextRebuilder`](../../../internal/platform/postgres/media/search_text_rebuilder.go)
   per produrre il documento corretto e accoppiare patch, nuova
   identità semantica e richiesta all'outbox PG. La chiave di reindex deve
   distinguere la nuova revisione testuale pur preservando il content
   hash dei byte. Attendere `INDEXED` per quella revisione. Un ritorno
   alla versione precedente usa la stessa procedura con i valori salvati
   nella preview, controllando la revisione applicata.

## Verifica che chiude il ticket

- Regressioni su due batch diversi, label tematica, speaker assente,
  lista esplicita vuota e due speaker revisionati nel medesimo segmento.
  Testare writer, indice, ripresa, conflitto e rollback del canarino.
- Rileggere tutti gli 82 asset per ID e comparare con la mappa
  revisionata. Verificare la rimozione dell'attribuzione a Travaglio
  dove non documentata, inclusi i derivati contaminati, e la
  corrispondenza di ID, intervalli, checksum, locazioni e conteggi Drive
  con il baseline. Controllare che l'indice cerchi la nuova revisione
  testuale e che una seconda applicazione non generi altri eventi.

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`.

- `gen.py` non inietta più `Marco Travaglio`: carica
  `speaker-review-map.json` (82 entry per `(video,start,end)`, con motivazione
  e `review_required`), usa `speakers` per-item anche quando è `[]`, e
  preserva il topic editoriale separatamente dalle persone.
- Payload rigenerati/validati con la mappa revisionata; `build_payloads.py
  --validate-job` → 0 violazioni.
- Riparazione amministrativa: `RepairClipSpeakers` sul
  `PostgresMediaCommitter` (lock `FOR UPDATE`, conflitto su revisione attesa,
  idempotente, patch `speakers`/`people` + `speakers_reviewed_at`, rebuild
  `search_text`, nuova `semantic_document_hash`/`index_revision` con
  `content_hash` byte invariato, evento outbox `asset.index.requested`),
  CLI `cmd/repairspeakers` (dry-run default, report riprendibile).
- Canary `yt_TXHrtibkGfs_0_9_v1` applicato e riletto; apply completo:
  report `speaker-repair-report.json` → `applied=81, unchanged=1, errors=0`
  (82 righe). Seconda applicazione: `unchanged=82`, `outbox_before=outbox_after=67924`.

Verifica di rilettura (`speaker-verification.json`):

```text
total=82 found=82 issues=0 index_state=INDEXED 82/82
folder_id + edge parent + content_hash + drive_file_id + index_revision +
semantic_document_hash + speakers_reviewed_at: tutti coerenti con la mappa;
Marco Travaglio assente da speakers/people/search_text su tutti gli 82 asset.
```
