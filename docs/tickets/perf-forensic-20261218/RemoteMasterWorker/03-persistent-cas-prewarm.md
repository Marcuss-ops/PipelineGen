# 03 — [P0] CAS persistente e prewarm incrementale completato (Master ↔ Producer)

**Server:** Master 51 + Producer 77. **Priorità:** P0. **Data:** 2026-12-18. **Correlati:** PipelineGen #134 (spec Producer, integra e non sostituisce), RenderingGen #5 (avcC target).

**Stato 2026-12-18:** lato Producer IMPLEMENTATO — client CAS in `remotejob/cas.go` (`MissingBlobs` → `POST /api/v1/cas/missing`, `PutBlob` → `PUT /api/v1/cas/blobs/{sha256}` con verifica SHA-256 prima dell'invio e latch `ErrCASUnsupported` su 404/405/501) e wiring best-effort nel batcher di prewarm esistente (`prewarm_batcher.go: pushCAS`, solo item con source HTTPS, prima del worker prewarm). Test: `cas_test.go`, `prewarm_batcher_cas_test.go` (push dei soli mancanti; 404 → degradazione silenziosa, prewarm worker intatto). Resta lato Master: endpoint, storage `cas/sha256/ab/`, promozione atomica, GC.

## Problema

Il Master riceve il grosso del materiale al submit finale: preparation media 98,6 s. Il Producer ha già un prewarm parziale (stock/intro/outro/overlay via `prewarm_batcher`), ma i frammenti Chronon prodotti durante il rendering non vengono trasferiti progressivamente, e non c'è dedup cross-run: contenuti identici possono essere scaricati più volte. Il ticket #134 copre la parte Producer; questo ticket definisce la controparte Master che manca.

## Flusso target

1. Producer termina un segmento → calcola SHA-256 e dimensione.
2. Chiede al Master cosa manca: `POST /api/v1/cas/missing` con il manifest (o delta) → risposta: elenco SHA assenti.
3. Trasferisce **solo** gli asset mancanti: `PUT /api/v1/cas/blobs/{sha256}` (streaming, Content-Length noto).
4. Master verifica checksum e dimensione → **promozione atomica** nel CAS.
5. Al submit finale confronta il manifest congelato con il CAS e recupera esclusivamente ciò che manca ancora.

## Layout CAS (per contenuto, non per episodio)

```
cas/
  sha256/
    ab/
      abcdef123456...        # file finale, immutabile
      abcdef123456...tmp-*   # staging, mai servito come blob
```

Organizzare per episodio duplicherebbe gli stessi contenuti e le stesse liability di download.

## Implementazione per filo e per segno

1. **API missing:** `POST /api/v1/cas/missing` body = lista `{sha256, size_bytes}`; risposta = sottoinsieme assente (o incompleto). Idempotente, paginata sopra 500 elementi.
2. **Upload:** `PUT /api/v1/cas/blobs/{sha256}` scrive in staging, verifica SHA-256 in streaming e rinomina atomicamente nel path finale (stesso filesystem: `rename(2)`, nessuna copia). Conflitto con blob esistente = no-op successo (identità per contenuto).
3. **Producer — estensione del prewarm esistente:** dopo ogni scene/fragment certificato, offrire l'item al batcher già esistente (`prewarm_batcher.go`) chetoday parla con `asset.prewarm.v1`: aggiungere la via CAS (missing-check + PUT) mantenendo il batch/coalescing e il rate-limit condiviso esistenti. Il prewarm speculativo stock resta com'è; si aggiunge il **prewarm obbligatoratorio** dei frammenti del piano.
4. **Trasferimenti:** connessioni HTTP riutilizzabili (client con connection pool già presente: verificare `MaxIdleConnsPerHost`), concorrenza configurabile e limitata, resume dei download dove supportato. **Testare concorrenza 1/2/4/8/12 su dati reali prima di fissarla; non impostare 12 a caso.**
5. **GC:** gli asset referenziati da job attivi (lease vivo) sono protetti dalla garbage collection; `cas/` sweep solo per blob senza referenze oltre TTL.
6. **`VELOX_PROMOTE_MODE=enforce`:** verificare che la modalità enforce sia effettivamente attiva e che la promozione fallisca chiaramente su checksum mismatch (oggi il test di enforce è richiesto, non dimostrato).
7. **Metriche:** riuso del ticket #134 punto 1 (offered/fetched/used/unused per SHA) più lato Master: hit-rate CAS, byte evitati, P50/P95 missing-check.

## Test obbligatori

- Stesso episodio risottomesso (piano invariato): preparation entro 1–3 s con CAS caldo, zero byte riscaricati.
- Checksum corrotto in staging: blob scartato, mai promosso, job segnala l'asset come mancante.
- Concurrenza di upload concorrenti dello stesso SHA: una sola copia finale, no race su rename.
- GC durante job attivo: blob referenziato non rimosso.

## Accettazione

- Preparation P50 ≤ 3 s con CAS caldo (target da validare con benchmark end-to-end, non risultato già misurato).
- `PrewarmWastedBytes` → ~0 sul piano frozen (metrica già presente lato Producer).
- Rollback: flag per disattivare il percorso CAS e tornare al download-at-prepare; il CAS può restare popolato senza essere letto.

## Tracciamento

Ticket locale; da aprire sul repo del Master. Producer-side: #134 (spec originale, resta fonte di verità per la parte Producer).
