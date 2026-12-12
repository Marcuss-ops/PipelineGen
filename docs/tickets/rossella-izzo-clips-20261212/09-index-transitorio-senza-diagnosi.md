# 09 — 3/66 `index-drive-clip` falliscono una volta e passano al retry, senza motivo leggibile

**Data:** 2026-12-12
**Priorità:** P2 (nessun dato perso, ma il batch richiede un retry manuale e non spiega perché)
**Osservato durante:** index delle 23 clip di cronaca (`GufQfs5yiwQ_clip_03`, `_hook_01`, `_micro_01`)
**Area:** `cmd/admin/internal/drive/index_drive_clip.go`,
`platform/postgres/media/outbox.go` (`WaitForAssetIndexOutbox`)
**Stato:** FIXED nel codice (2026-12-12) — `WaitForAssetIndexOutboxAsset` attende solo gli eventi dell'asset (nuova query `CountByEventTypeStatusAndAggregate`), l'errore nomina asset+drive, e la stage `index` ritenta 3× con `index-failures.json`. Resta la prova live su 23 index consecutivi.

---

## 1. Cosa è successo

Dell'index sequenziale di 23 manifest, 20 sono passati al primo colpo. I 3 di
`GufQfs5yiwQ` hanno fallito con exit 1:

```text
FAIL GufQfs5yiwQ_clip_03.json: admin index-drive-clip --manifest ... failed (1):
FAIL GufQfs5yiwQ_hook_01.json: ...
FAIL GufQfs5yiwQ_micro_01.json: ...
```

Rilanciati singolarmente **senza cambiare nulla**, sono passati tutti e tre:
`Drive clip indexed: id=...`. Gli stessi 3 file erano stati già caricati su Drive e
verificati (`--verify-md5`), quindi il problema non è né upload né manifest.

## 2. Perché non ho la causa

Lo stderr completo non è stato catturato: il mio `grep -E "^index:|^FAIL"` ha mostrato solo
la prima riga dell'errore, e il tail del comando era limitato. È l'errore numero uno di
questo batch, e va risolto prima di ogni altra ipotesi: **nessuna diagnosi senza il log
completo**.

## 3. Ipotesi in ordine di probabilità

1. **Dead-letter concorrente.** `index_drive_clip.go` chiama
   `cli.WaitForAssetIndexOutbox(ctx, root, deadLettersBefore)` con una fotografia del
   contatore *prima* del commit. Se un'altra parte del sistema produce un dead-letter
   durante l'attesa (retention, un altro job, il worker pgvector su un asset precedente),
   la funzione vede un delta e abortisce anche se **questo** asset è stato indicizzato: il
   commit è già avvenuto, ma il comando riporta errore. Spiegherebbe sia il fallimento sia
   la riuscita identica al retry (a quel punto il delta non c'è più).
2. **Timeout dell'attesa** con coda lenta (embedding di 20 asset precedenti).
3. Un errore del provider di embedding su quella particolare clip (ma il retry è passato
   subito: improbabile).

## 4. Fix

### 4.1 Legare l'attesa all'asset, non a un contatore globale

È il punto che rende l'ipotesi 1 un bug vero, indipendentemente da cosa è successo oggi:
`WaitForAssetIndexOutbox` deve aspettare la riga `asset.index.requested` **dell'asset
committato** (o un `asset.index.restore_requested`), e riportare il dead-letter solo se è
*quello* l'asset. Il contatore globale trasforma il rumore altrui in un errore locale.

```go
// prima: deadLettersBefore globale
// dopo: attesa su (event_key) dell'asset, con contesto e timeout dedicati
```

### 4.2 Il CLI stampa l'errore intero e lo salva

`index-drive-clip` deve scrivere su stderr il messaggio completo **e** un JSON
`{manifest, asset_id, error, phase}` in un file `--error-out`, così un batch può raccogliere
tutti i fallimenti senza perdere il testo. Nel batch Rossella il phase mancante è
esattamente ciò che ha impedito la diagnosi.

### 4.3 Retry con backoff nello script del batch

In `build_clips.py`, `stage_index`:

```python
for attempt in range(3):
    try:
        out = admin("index-drive-clip", ...)
        break
    except RuntimeError as exc:
        last = exc
        time.sleep(2 ** attempt * 5)
else:
    fails.append((path.name, str(last)))
```

con l'errore completo in `index-failures.json`. Un errore transitorio non deve costare un
intervento manuale; un errore persistente deve arrivare con tutto il contesto.

## 5. Verifica / criteri di accettazione

- [ ] Test: `WaitForAssetIndexOutbox` con un dead-letter su un **altro** asset → nessun
      errore per l'asset in attesa.
- [ ] Test: dead-letter sull'asset atteso → errore con `asset_id` e `event_key` nel
      messaggio.
- [ ] Batch da 23 index consecutivi: `index-failures.json` vuoto, o popolato con messaggi
      completi e phase.
- [ ] Rilancio completo del batch Rossella (23 manifest) senza retry manuale.
