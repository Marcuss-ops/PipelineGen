# 10 — [P2] `clips_verify` può dare verde con intervalli diversi dal payload

**Data:** 2026-12-17  
**Stato:** RISOLTO (2026-12-17)
**Area:** [`clips_verify.py`](../../../ops/tools/clips_verify.py), riconciliazione della consegna

## Riproduzione locale

La fixture di `test_single_job_green` crea segmenti payload
`00:00–00:20` e asset con altri intervalli. Usando la stessa fixture
con un solo clip, job `SUCCEEDED`, contatori coerenti e un file Drive
simulato, il payload richiede `00:00–00:20` mentre il catalogo restituisce
`yt_VID12345678_0_8_v1`. `verify_batch` restituisce
`ok=True, issues=[]`.

Il verifier confronta quantità, unicità degli ID restituiti e prefisso
del video. Un asset diverso dello stesso video può sostituire
il segmento richiesto conservando quei valori. La riproduzione riguarda
la fixture, quindi gli 82 asset storici richiedono una riconciliazione
per stabilire la corrispondenza degli intervalli.

## Soluzione passo-passo

1. Definire in verifica la chiave `(source_id, start_sec, end_sec)` da
   ogni payload e normalizzarla usando lo stesso contratto temporale
   dell'estrattore. Confrontarla con i segmenti restituiti dal job
   e con l'identità osservata degli asset. Usare i campi effettivi del
   risultato e i dettagli operator. Per forme legacy, interpretare
   solo gli ID del formato documentato in
   [`process_segment_step1.go`](../../../internal/capabilities/youtube/usecase/process_segment_step1.go).
   Gestire ID YouTube contenenti underscore trattandoli come un'unità.
2. Costruire l'insieme atteso per job e cartella risolta.
   Per ogni chiave richiedere una corrispondenza univoca, nello stesso
   folder ID effettivo e con lo stato richiesto. Riferire chiavi
   mancanti, intervalli inattesi e eventuali risoluzioni ambigue.
   Un clip già legittimamente presente deve essere riconosciuto
   tramite un esito esplicito di dedup nel risultato. Il solo
   conteggio non autorizza l'abbinamento. Se il risultato corrente
   non espone un collegamento affidabile per un caso di dedup,
   estenderlo in modo compatibile e dichiarare quel caso non
   verificabile sui report storici incompleti.
3. Per append sulla stessa cartella, unire gli attesi di tutti i job
   verificati. Dichiarare se il controllo inventaria l'intera
   cartella o solo il sottoinsieme del batch. Nel primo caso
   segnalare asset inattesi, nel secondo separare gli extra legittimi
   come inventario circostante. Usare la corrispondenza esatta
   anche nell'inventario indicizzato e passare la mappa al
   [controllo delle trasformazioni](06-P2-copyright-transform-non-tracciato.md).
4. Aggiornare le fixture verdi con segmenti distinti coerenti con
   gli asset. Aggiungere al report JSON gli esiti e le cause per
   segmento, preservando i contatori che usano gli operatori.
   Un mismatch produce exit 1, un errore di lettura API exit 2.
5. Dopo il rilascio, rilanciare la verifica in lettura su
   `ops/jobs/garlasco_youtube_new_20261217` e salvare un nuovo report.
   Confrontare per video, job e cartella effettiva. Se emerge una
   discrepanza, riconciliare i singoli segmenti prima di decidere
   un'eventuale nuova estrazione.

## Verifica che chiude il ticket

Eseguire `python3 -m pytest ops/tools/tests/test_clips_verify.py -q`.
A parità di conteggi, l'intervallo `00:00–00:08` deve risultare
inatteso per il payload `00:00–00:20`, che deve risultare mancante.
Coprire inoltre append valido, duplicati, leaf errata, ID con
underscore, dedup esplicita e asset in più ammesso dal controllo
parziale. Per il batch storico l'esito verde richiede 82 associazioni
univoche confermate e zero discrepanze.

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`.

- `ops/tools/clips_verify.py` riscritto per riconciliazione esatta:
  `parse_asset_id`/`parse_timestamp_sec` trattano l'ID YouTube con underscore
  come unità e normalizzano gli intervalli; `segment_key`/`_item_key`/
  `_payload_expected` confrontano `(video_id,start_sec,end_sec)` tra payload,
  `result.items` e asset; `verify_batch` segnala mancanti, inattesi, ambigui,
  leaf errata, dedup esplicita (`cache_hit`), inventario `INDEXED`/ready e
  Drive; `--inventory-scope batch_subset` separa gli extra circostanti.
- Integrata la verifica ricevuta copyright del ticket 06.
- Test: `ops/tools/tests/test_clips_verify.py` (21 test: verde, mismatch
  intervallo, mancante, inatteso, duplicato, leaf errata, underscore, dedup,
  inventario parziale, ricevute copyright).

Verifica sul batch storico:

```text
$ python3 -m pytest ops/tools/tests/test_clips_verify.py -q
21 passed
$ ./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
    --job-dir ops/jobs/garlasco_youtube_new_20261217 --drive \
    --allow-missing-copyright-receipt \
    --output-json ops/jobs/garlasco_youtube_new_20261217/verify-result.json
TOTAL jobs 10/10 segments=82 issues=0 (82 segmenti univoci, 82 indeterminate solo copyright storico)
```
Report aggiornato: `ops/jobs/garlasco_youtube_new_20261217/verify-result.json`.
